package vault

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	defaultVaultWatchPollInterval = 400 * time.Millisecond
	defaultVaultWatchDebounce     = 120 * time.Millisecond
)

// VaultWatcherOptions configures the lightweight, stdlib-only, debounced Vault filesystem watcher.
type VaultWatcherOptions struct {
	PollInterval time.Duration      // defaults to 400ms
	Debounce     time.Duration      // defaults to 120ms; coalesces rapid bursts
	OnChange     func([]VaultEvent) // invoked after debounce with deduplicated events
}

type watchedEntrySig struct {
	size      int64
	modTimeNS int64
	isDir     bool
}

// VaultWatcher monitors a Vault root directory for external file creates, deletes,
// and modifications across all supported polyglot files (`.md`, `.asterml`, `.csv`,
// `.tsv`, `.xlsx`, images, `.pdf`, `.txt`) and user folders without external dependencies or CGO.
// It is safe for concurrent use, debounces rapid write bursts, and guarantees zero
// callbacks after Stop() returns.
type VaultWatcher struct {
	vault *Vault
	opts  VaultWatcherOptions

	mu       sync.Mutex
	snapshot map[string]watchedEntrySig
	pending  map[string]VaultEvent
	running  bool
	stopped  bool
	cancel   context.CancelFunc
	debTimer *time.Timer
	wg       sync.WaitGroup
}

// NewVaultWatcher initializes a VaultWatcher primed with the current filesystem snapshot.
func NewVaultWatcher(v *Vault, opts VaultWatcherOptions) (*VaultWatcher, error) {
	if v == nil || strings.TrimSpace(v.Root) == "" {
		return nil, errors.New("vault: uninitialized vault for watcher")
	}
	if opts.PollInterval <= 0 {
		opts.PollInterval = defaultVaultWatchPollInterval
	}
	if opts.Debounce < 0 {
		opts.Debounce = 0
	} else if opts.Debounce == 0 {
		opts.Debounce = defaultVaultWatchDebounce
	}
	w := &VaultWatcher{
		vault:    v,
		opts:     opts,
		snapshot: scanVaultWatchSnapshot(v.Root),
		pending:  make(map[string]VaultEvent),
	}
	return w, nil
}

// Start launches the background polling loop until ctx is canceled or Stop() is called.
func (w *VaultWatcher) Start(ctx context.Context) error {
	if w == nil {
		return errors.New("vault: nil watcher")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	w.mu.Lock()
	if w.running {
		w.mu.Unlock()
		return errors.New("vault: watcher already running")
	}
	runCtx, cancel := context.WithCancel(ctx)
	w.cancel = cancel
	w.running = true
	w.stopped = false
	w.snapshot = scanVaultWatchSnapshot(w.vault.Root)
	w.mu.Unlock()

	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		ticker := time.NewTicker(w.opts.PollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				events := w.ScanOnce()
				if len(events) > 0 {
					w.enqueueDebounced(events)
				}
			}
		}
	}()
	return nil
}

// Stop terminates background polling, cancels any pending debounce timer, and waits
// for all goroutines and callbacks to drain cleanly.
func (w *VaultWatcher) Stop() {
	if w == nil {
		return
	}
	w.mu.Lock()
	cancel := w.cancel
	w.cancel = nil
	w.running = false
	w.stopped = true
	if w.debTimer != nil {
		w.debTimer.Stop()
		w.debTimer = nil
	}
	w.pending = make(map[string]VaultEvent)
	w.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	w.wg.Wait()
}

// ScanOnce compares the current filesystem state against the last observed snapshot,
// advances the snapshot, and returns any newly detected creates, modifies, or deletes.
func (w *VaultWatcher) ScanOnce() []VaultEvent {
	if w == nil || w.vault == nil || strings.TrimSpace(w.vault.Root) == "" {
		return nil
	}
	next := scanVaultWatchSnapshot(w.vault.Root)
	now := time.Now()

	w.mu.Lock()
	prev := w.snapshot
	w.snapshot = next
	w.mu.Unlock()

	var events []VaultEvent
	for rel, ns := range next {
		ps, ok := prev[rel]
		if !ok {
			events = append(events, VaultEvent{Kind: EventCreate, RelPath: rel, At: now})
			continue
		}
		if ps.size != ns.size || ps.modTimeNS != ns.modTimeNS || ps.isDir != ns.isDir {
			events = append(events, VaultEvent{Kind: EventModify, RelPath: rel, At: now})
		}
	}
	for rel := range prev {
		if _, ok := next[rel]; !ok {
			events = append(events, VaultEvent{Kind: EventDelete, RelPath: rel, At: now})
		}
	}
	sort.Slice(events, func(i, j int) bool {
		if events[i].RelPath != events[j].RelPath {
			return events[i].RelPath < events[j].RelPath
		}
		return events[i].Kind < events[j].Kind
	})
	return events
}

// SyncSnapshot refreshes the watcher's baseline snapshot without emitting events
// (useful immediately after an internal app write so internal saves don't re-trigger).
func (w *VaultWatcher) SyncSnapshot() {
	if w == nil || w.vault == nil {
		return
	}
	snap := scanVaultWatchSnapshot(w.vault.Root)
	w.mu.Lock()
	w.snapshot = snap
	w.mu.Unlock()
}

func (w *VaultWatcher) enqueueDebounced(events []VaultEvent) {
	w.mu.Lock()
	if w.stopped || !w.running {
		w.mu.Unlock()
		return
	}
	for _, ev := range events {
		w.pending[ev.RelPath] = ev
	}
	if w.debTimer == nil {
		w.debTimer = time.AfterFunc(w.opts.Debounce, w.flushPending)
	} else {
		w.debTimer.Reset(w.opts.Debounce)
	}
	w.mu.Unlock()
}

func (w *VaultWatcher) flushPending() {
	w.mu.Lock()
	if w.stopped || len(w.pending) == 0 {
		w.debTimer = nil
		w.mu.Unlock()
		return
	}
	batch := make([]VaultEvent, 0, len(w.pending))
	for _, ev := range w.pending {
		batch = append(batch, ev)
	}
	w.pending = make(map[string]VaultEvent)
	w.debTimer = nil
	cb := w.opts.OnChange
	w.wg.Add(1)
	w.mu.Unlock()

	defer w.wg.Done()
	sort.Slice(batch, func(i, j int) bool {
		return batch[i].RelPath < batch[j].RelPath
	})
	if cb != nil {
		cb(batch)
	}
}

func scanVaultWatchSnapshot(vaultRoot string) map[string]watchedEntrySig {
	out := make(map[string]watchedEntrySig)
	if strings.TrimSpace(vaultRoot) == "" {
		return out
	}
	_ = filepath.WalkDir(vaultRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if path == vaultRoot {
			return nil
		}
		name := d.Name()
		if IsHiddenVaultFileName(name) || isTempWatchFile(name) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, rErr := filepath.Rel(vaultRoot, path)
		if rErr != nil {
			return nil
		}
		slash := filepath.ToSlash(rel)
		if d.IsDir() {
			out[slash] = watchedEntrySig{isDir: true}
			return nil
		}
		// Track all polyglot files anywhere in the vault plus any non-hidden files inside assets/.
		inAssets := slash == AssetsDirName || strings.HasPrefix(slash, AssetsDirName+"/")
		if !inAssets && ClassifyFileKind(name) == "" {
			return nil
		}
		info, iErr := d.Info()
		if iErr != nil {
			return nil
		}
		out[slash] = watchedEntrySig{
			size:      info.Size(),
			modTimeNS: info.ModTime().UnixNano(),
			isDir:     false,
		}
		return nil
	})
	return out
}
