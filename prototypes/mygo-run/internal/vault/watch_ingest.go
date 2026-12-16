package vault

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/labio"
)

const watchIngestStateFile = "watch_ingest_state.json"

// WatchIngestConfig configures the Pure-Go instrument watch-folder poller.
type WatchIngestConfig struct {
	WatchDirs    []string
	Extensions   []string      // defaults to [".csv", ".tsv", ".xlsx"]
	PollInterval time.Duration // defaults to 500ms
	StableDelay  time.Duration // optional minimum age since last modTime before ingesting
	OnIngest     func(IngestedInstrumentFile)
	OnError      func(path string, err error)
}

// IngestedInstrumentFile describes a newly detected and archived raw instrument readout
// along with parsed preview metadata for 1-click plate readout binding.
type IngestedInstrumentFile struct {
	SourcePath   string                    `json:"sourcePath"`
	FileName     string                    `json:"fileName"`
	AssetPath    string                    `json:"assetPath"`
	SHA256       string                    `json:"sha256"`
	SizeBytes    int64                     `json:"sizeBytes"`
	Deduplicated bool                      `json:"deduplicated"`
	IngestedAt   time.Time                 `json:"ingestedAt"`
	Preview      *labio.PlateImportPreview `json:"preview,omitempty"`
	Plate        *labio.PlateImportResult  `json:"-"`
	Tabular      *labio.TabularData        `json:"-"`
}

type watchIngestPersistedState struct {
	SeenHashes map[string]string `json:"seenHashes"` // sha256 -> assetPath
}

// InstrumentWatcher polls configured instrument export directories for new
// `.csv`, `.tsv`, and `.xlsx` files, archives raw immutable copies into `<Vault>/assets/`
// with SHA-256 deduplication, and emits parsed preview metadata for 1-click binding.
type InstrumentWatcher struct {
	vault      *Vault
	cfg        WatchIngestConfig
	extSet     map[string]bool
	mu         sync.Mutex
	seenHashes map[string]string // sha256 -> assetPath
	seenPaths  map[string]string // absPath -> sha256
	wg         sync.WaitGroup
	cancel     context.CancelFunc
}

// NewInstrumentWatcher creates a configured directory poller bound to v.
func NewInstrumentWatcher(v *Vault, cfg WatchIngestConfig) (*InstrumentWatcher, error) {
	if v == nil || strings.TrimSpace(v.Root) == "" {
		return nil, errors.New("vault: uninitialized vault for instrument watcher")
	}
	exts := cfg.Extensions
	if len(exts) == 0 {
		exts = []string{".csv", ".tsv", ".xlsx"}
	}
	extSet := make(map[string]bool, len(exts))
	for _, e := range exts {
		ne := strings.ToLower(strings.TrimSpace(e))
		if ne == "" {
			continue
		}
		if !strings.HasPrefix(ne, ".") {
			ne = "." + ne
		}
		extSet[ne] = true
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 500 * time.Millisecond
	}

	w := &InstrumentWatcher{
		vault:      v,
		cfg:        cfg,
		extSet:     extSet,
		seenHashes: map[string]string{},
		seenPaths:  map[string]string{},
	}
	w.loadState()
	return w, nil
}

// Start launches the background polling loop until ctx is canceled or Stop is called.
func (w *InstrumentWatcher) Start(ctx context.Context) error {
	w.mu.Lock()
	if w.cancel != nil {
		w.mu.Unlock()
		return errors.New("vault: instrument watcher already running")
	}
	runCtx, cancel := context.WithCancel(ctx)
	w.cancel = cancel
	w.mu.Unlock()

	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		_, _ = w.ScanOnce(runCtx)
		ticker := time.NewTicker(w.cfg.PollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				_, _ = w.ScanOnce(runCtx)
			}
		}
	}()
	return nil
}

// Stop cancels the background poller and waits for it to exit cleanly.
func (w *InstrumentWatcher) Stop() {
	w.mu.Lock()
	cancel := w.cancel
	w.cancel = nil
	w.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	w.wg.Wait()
}

// ScanOnce performs one deterministic pass across all configured WatchDirs,
// archiving any new `.csv`/`.tsv`/`.xlsx` files into `<Vault>/assets/` with SHA-256 dedup
// and invoking OnIngest for newly ingested files.
func (w *InstrumentWatcher) ScanOnce(ctx context.Context) ([]IngestedInstrumentFile, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	var candidates []string
	for _, dir := range w.cfg.WatchDirs {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			if !os.IsNotExist(err) && w.cfg.OnError != nil {
				w.cfg.OnError(dir, err)
			}
			continue
		}
		for _, ent := range entries {
			if ent.IsDir() || isTempWatchFile(ent.Name()) {
				continue
			}
			ext := strings.ToLower(filepath.Ext(ent.Name()))
			if !w.extSet[ext] {
				continue
			}
			full := filepath.Join(dir, ent.Name())
			if w.cfg.StableDelay > 0 {
				if info, iErr := ent.Info(); iErr == nil {
					if time.Since(info.ModTime()) < w.cfg.StableDelay {
						continue
					}
				}
			}
			candidates = append(candidates, full)
		}
	}
	sort.Strings(candidates)

	var ingested []IngestedInstrumentFile
	for _, path := range candidates {
		if ctx.Err() != nil {
			break
		}
		rec, newlyProcessed, err := w.processFile(path)
		if err != nil {
			if w.cfg.OnError != nil {
				w.cfg.OnError(path, err)
			}
			continue
		}
		if !newlyProcessed {
			continue
		}
		ingested = append(ingested, rec)
		if w.cfg.OnIngest != nil {
			w.cfg.OnIngest(rec)
		}
	}
	return ingested, nil
}

func (w *InstrumentWatcher) processFile(srcPath string) (IngestedInstrumentFile, bool, error) {
	absPath, err := filepath.Abs(srcPath)
	if err != nil {
		return IngestedInstrumentFile{}, false, err
	}
	raw, err := os.ReadFile(absPath)
	if err != nil {
		return IngestedInstrumentFile{}, false, err
	}
	if len(raw) == 0 {
		return IngestedInstrumentFile{}, false, nil
	}

	sum := sha256.Sum256(raw)
	shaHex := hex.EncodeToString(sum[:])

	w.mu.Lock()
	if prevHash, ok := w.seenPaths[absPath]; ok && prevHash == shaHex {
		w.mu.Unlock()
		return IngestedInstrumentFile{}, false, nil
	}
	existingAsset, hashKnown := w.seenHashes[shaHex]
	w.mu.Unlock()

	var assetRef string
	deduped := false
	if hashKnown && existingAsset != "" {
		if _, statErr := os.Stat(w.vault.AbsPath(existingAsset)); statErr == nil {
			assetRef = existingAsset
			deduped = true
		}
	}
	if assetRef == "" {
		// Check whether an identical blob already exists in <Vault>/assets/ via ImportAssetBytes.
		beforeExisted := w.assetWithHashExists(shaHex)
		ref, impErr := w.vault.ImportAssetBytes(raw, filepath.Base(absPath))
		if impErr != nil {
			return IngestedInstrumentFile{}, false, impErr
		}
		assetRef = ref
		deduped = beforeExisted
	}

	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(absPath), "."))
	tabular, tabErr := labio.ParseTabularData(raw, labio.TabularOptions{Format: ext})
	if tabErr != nil {
		return IngestedInstrumentFile{}, false, fmt.Errorf("parse instrument file %s: %w", filepath.Base(absPath), tabErr)
	}

	var plateRes *labio.PlateImportResult
	var preview *labio.PlateImportPreview
	if pr, pErr := labio.ImportPlateMatrix(raw, labio.PlateImportOptions{
		TabularOptions: labio.TabularOptions{Format: ext},
	}); pErr == nil && pr != nil {
		plateRes = pr
		pv := labio.SummarizePlateImport(pr)
		preview = &pv
	} else {
		var cols []string
		if len(tabular.Rows) > 0 {
			cols = append([]string(nil), tabular.Rows[0]...)
		}
		preview = &labio.PlateImportPreview{
			Format:   tabular.Format,
			Sheet:    tabular.Sheet,
			RowCount: len(tabular.Rows),
			Columns:  cols,
		}
	}

	rec := IngestedInstrumentFile{
		SourcePath:   absPath,
		FileName:     filepath.Base(absPath),
		AssetPath:    assetRef,
		SHA256:       shaHex,
		SizeBytes:    int64(len(raw)),
		Deduplicated: deduped,
		IngestedAt:   time.Now().UTC(),
		Preview:      preview,
		Plate:        plateRes,
		Tabular:      tabular,
	}

	w.mu.Lock()
	w.seenPaths[absPath] = shaHex
	w.seenHashes[shaHex] = assetRef
	w.saveStateLocked()
	w.mu.Unlock()

	if w.vault.Events != nil {
		w.vault.Events.Emit(VaultEvent{
			Kind:    EventCreate,
			RelPath: strings.TrimPrefix(assetRef, "./"),
			At:      rec.IngestedAt,
		})
	}
	return rec, true, nil
}

func (w *InstrumentWatcher) assetWithHashExists(shaHex string) bool {
	entries, err := os.ReadDir(w.vault.AssetsDir())
	if err != nil {
		return false
	}
	short := shaHex
	if len(short) > 16 {
		short = short[:16]
	}
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		if strings.Contains(ent.Name(), "_"+short) || strings.Contains(ent.Name(), "_"+shaHex) {
			if raw, rErr := os.ReadFile(filepath.Join(w.vault.AssetsDir(), ent.Name())); rErr == nil {
				s := sha256.Sum256(raw)
				if hex.EncodeToString(s[:]) == shaHex {
					return true
				}
			}
		}
	}
	return false
}

func (w *InstrumentWatcher) statePath() string {
	return w.vault.systemPath(watchIngestStateFile)
}

func (w *InstrumentWatcher) loadState() {
	raw, err := os.ReadFile(w.statePath())
	if err != nil {
		return
	}
	var st watchIngestPersistedState
	if json.Unmarshal(raw, &st) == nil && len(st.SeenHashes) > 0 {
		for k, v := range st.SeenHashes {
			w.seenHashes[k] = v
		}
	}
}

func (w *InstrumentWatcher) saveStateLocked() {
	st := watchIngestPersistedState{SeenHashes: w.seenHashes}
	if raw, err := json.MarshalIndent(st, "", "  "); err == nil {
		_ = asterdoc.WriteFileAtomic(w.statePath(), raw)
	}
}

func isTempWatchFile(name string) bool {
	low := strings.ToLower(strings.TrimSpace(name))
	if low == "" || strings.HasPrefix(low, ".") || strings.HasPrefix(low, "~$") {
		return true
	}
	return strings.HasSuffix(low, ".tmp") || strings.HasSuffix(low, ".part") || strings.HasSuffix(low, ".crdownload")
}
