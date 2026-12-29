package vault

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
)

const (
	maxUndoStack            = 100
	sourceUndoCoalesceDelay = 800 * time.Millisecond
	draftWriteDebounceDelay = 300 * time.Millisecond
)

// LiveDocument represents one in-memory `.md` file shared across any number
// of open split panes/tabs. All visual edits and raw source edits mutate this single
// source of truth and participate in the unified 100-step Undo/Redo ring.
type LiveDocument struct {
	mu          sync.Mutex
	RelPath     string
	AbsPath     string
	Source      string
	Parsed      *asterdoc.Document
	BlockErrors []asterdoc.BlockParseError
	ParseErr    error
	Generation  uint64
	LastSave    time.Time
	DiskMtime   time.Time
	Dirty       bool
	evicted     bool

	undoStack      []string
	redoStack      []string
	lastSourceEdit time.Time
	draftTimer     *time.Timer
}

// DocStore caches shared *LiveDocument instances keyed by normalized RelPath.
type DocStore struct {
	mu    sync.Mutex
	Vault *Vault
	Docs  map[string]*LiveDocument
}

// NewDocStore creates a shared document store backed by v.
func NewDocStore(v *Vault) *DocStore {
	return &DocStore{
		Vault: v,
		Docs:  map[string]*LiveDocument{},
	}
}

// Open loads (or returns the already-open shared instance for) relPath.
func (s *DocStore) Open(relPath string) (*LiveDocument, error) {
	if s == nil || s.Vault == nil {
		return nil, os.ErrInvalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if doc, ok := s.Docs[relPath]; ok {
		return doc, nil
	}
	abs := s.Vault.AbsPath(relPath)
	rawBytes, err := os.ReadFile(abs)
	if err != nil {
		return nil, err
	}
	raw := string(rawBytes)
	// Transparently normalize legacy 3-part envelopes on load without discarding data.
	if env, eErr := asterdoc.ParseEnvelope(raw); eErr == nil && (env.Execution != nil || env.Record != nil) {
		if flat, fErr := asterdoc.FlattenEnvelopeToSingleSource(raw); fErr == nil {
			raw = flat
		}
	}
	var mtime time.Time
	if info, stErr := os.Stat(abs); stErr == nil {
		mtime = info.ModTime()
	}
	parsed, blkErrs := asterdoc.ParseResilient(raw)
	ld := &LiveDocument{
		RelPath:     relPath,
		AbsPath:     abs,
		Source:      raw,
		Parsed:      parsed,
		BlockErrors: blkErrs,
		ParseErr:    firstBlockParseErr(blkErrs),
		Generation:  1,
		DiskMtime:   mtime,
	}
	s.Docs[relPath] = ld
	return ld, nil
}

func firstBlockParseErr(blkErrs []asterdoc.BlockParseError) error {
	if len(blkErrs) == 0 {
		return nil
	}
	return errors.New(blkErrs[0].Message)
}

func normalizeDocRelKey(rel string) string {
	return strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(rel)), "./")
}

func docKeyMatchesOrUnder(key, target string) bool {
	nk := normalizeDocRelKey(key)
	nt := normalizeDocRelKey(target)
	if nk == "" || nt == "" {
		return false
	}
	return nk == nt || strings.HasPrefix(nk, nt+"/")
}

func remapDocKeyPrefix(key, oldRel, newRel string) (string, bool) {
	nk := normalizeDocRelKey(key)
	no := normalizeDocRelKey(oldRel)
	nn := normalizeDocRelKey(newRel)
	if nk == "" || no == "" || nn == "" {
		return key, false
	}
	if nk == no {
		return nn, true
	}
	if strings.HasPrefix(nk, no+"/") {
		return nn + nk[len(no):], true
	}
	return key, false
}

// RenameKey updates a cached LiveDocument's path key after rename or move.
func (s *DocStore) RenameKey(oldRel, newRel string) {
	if s == nil || s.Vault == nil || oldRel == newRel {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if ld, ok := s.Docs[oldRel]; ok {
		delete(s.Docs, oldRel)
		ld.mu.Lock()
		if ld.draftTimer != nil {
			ld.draftTimer.Stop()
			ld.draftTimer = nil
		}
		ld.RelPath = newRel
		ld.AbsPath = s.Vault.AbsPath(newRel)
		ld.mu.Unlock()
		s.Docs[newRel] = ld
	}
}

// RenamePrefix atomically updates all cached LiveDocuments matching oldRel or any
// descendant under oldRel+"/" to newRel, canceling any pending debounce timers
// that could otherwise race against the old path. Returns all old keys migrated.
func (s *DocStore) RenamePrefix(oldRel, newRel string) []string {
	if s == nil || s.Vault == nil {
		return nil
	}
	no := normalizeDocRelKey(oldRel)
	nn := normalizeDocRelKey(newRel)
	if no == "" || nn == "" || no == nn {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	type moveEntry struct {
		oldKey string
		newKey string
		ld     *LiveDocument
	}
	var moves []moveEntry
	for k, ld := range s.Docs {
		if nk, ok := remapDocKeyPrefix(k, no, nn); ok {
			moves = append(moves, moveEntry{oldKey: k, newKey: nk, ld: ld})
		}
	}
	migrated := make([]string, 0, len(moves))
	for _, mv := range moves {
		delete(s.Docs, mv.oldKey)
		if mv.ld != nil {
			mv.ld.mu.Lock()
			if mv.ld.draftTimer != nil {
				mv.ld.draftTimer.Stop()
				mv.ld.draftTimer = nil
			}
			mv.ld.RelPath = mv.newKey
			mv.ld.AbsPath = s.Vault.AbsPath(mv.newKey)
			mv.ld.mu.Unlock()
			s.Docs[mv.newKey] = mv.ld
		}
		migrated = append(migrated, mv.oldKey)
	}
	return migrated
}

// FlushUnder cancels pending debounce timers and flushes every dirty LiveDocument
// matching relPath or any child under relPath+"/". Call BEFORE disk rename/move.
func (s *DocStore) FlushUnder(relPath string) {
	if s == nil || strings.TrimSpace(relPath) == "" {
		return
	}
	s.mu.Lock()
	var targets []*LiveDocument
	for k, ld := range s.Docs {
		if ld != nil && docKeyMatchesOrUnder(k, relPath) {
			targets = append(targets, ld)
		}
	}
	s.mu.Unlock()
	for _, ld := range targets {
		_ = ld.Flush()
	}
}

// CancelDraftTimersUnder stops any pending background debounce write timers for
// relPath and all descendants without flushing or evicting yet.
func (s *DocStore) CancelDraftTimersUnder(relPath string) {
	if s == nil || strings.TrimSpace(relPath) == "" {
		return
	}
	s.mu.Lock()
	var targets []*LiveDocument
	for k, ld := range s.Docs {
		if ld != nil && docKeyMatchesOrUnder(k, relPath) {
			targets = append(targets, ld)
		}
	}
	s.mu.Unlock()
	for _, ld := range targets {
		ld.CancelDraftTimer()
	}
}

// CancelAndEvictUnder atomically stops debounce timers, detaches, and evicts all
// LiveDocuments matching relPath or any child under relPath+"/", preventing any
// zombie timer from resurrecting a trashed file or folder.
func (s *DocStore) CancelAndEvictUnder(relPath string) []string {
	if s == nil || strings.TrimSpace(relPath) == "" {
		return nil
	}
	s.mu.Lock()
	var keys []string
	var targets []*LiveDocument
	for k, ld := range s.Docs {
		if docKeyMatchesOrUnder(k, relPath) {
			keys = append(keys, k)
			if ld != nil {
				targets = append(targets, ld)
			}
			delete(s.Docs, k)
		}
	}
	s.mu.Unlock()
	for _, ld := range targets {
		ld.Detach()
	}
	return keys
}

// Evict removes a document from cache (e.g., on delete) and detaches it so no
// pending debounce timer can ever write back to its former disk location.
func (s *DocStore) Evict(relPath string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	ld := s.Docs[relPath]
	delete(s.Docs, relPath)
	s.mu.Unlock()
	if ld != nil {
		ld.Detach()
	}
}

// ReloadAllExternalChanged checks every cached LiveDocument against disk and
// reloads any file modified externally (e.g., by an AI Agent or external editor).
func (s *DocStore) ReloadAllExternalChanged() []string {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	snapshot := make([]*LiveDocument, 0, len(s.Docs))
	for _, ld := range s.Docs {
		snapshot = append(snapshot, ld)
	}
	s.mu.Unlock()

	var changedPaths []string
	for _, ld := range snapshot {
		if changed, _ := ld.ReloadIfExternalChanged(); changed {
			changedPaths = append(changedPaths, ld.RelPath)
		}
	}
	return changedPaths
}

// ReloadAllExternalChangedRespectingDirty reloads externally modified cached documents
// ONLY when their in-memory buffer is NOT dirty, ensuring unsaved edits are never overwritten.
func (s *DocStore) ReloadAllExternalChangedRespectingDirty() []string {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	snapshot := make([]*LiveDocument, 0, len(s.Docs))
	for _, ld := range s.Docs {
		snapshot = append(snapshot, ld)
	}
	s.mu.Unlock()

	var changedPaths []string
	for _, ld := range snapshot {
		if changed, _ := ld.ReloadIfExternalChangedSafe(); changed {
			changedPaths = append(changedPaths, ld.RelPath)
		}
	}
	return changedPaths
}

// ApplyEdit replaces Source (pushing previous Source onto the Undo stack),
// re-parses the document, and writes atomically to disk. If disk write fails,
// all in-memory fields and undo/redo stacks are rolled back so memory never diverges from disk.
func (ld *LiveDocument) ApplyEdit(nextSource string) error {
	ld.mu.Lock()
	defer ld.mu.Unlock()
	if ld.evicted {
		return os.ErrNotExist
	}
	if nextSource == ld.Source {
		return nil
	}
	prevSource := ld.Source
	prevParsed := ld.Parsed
	prevBlockErrs := ld.BlockErrors
	prevParseErr := ld.ParseErr
	prevDirty := ld.Dirty
	prevGen := ld.Generation
	prevUndoLen := len(ld.undoStack)
	prevRedo := ld.redoStack

	ld.pushUndoLocked(ld.Source)
	ld.lastSourceEdit = time.Time{}
	ld.Source = nextSource
	ld.Parsed, ld.BlockErrors = asterdoc.ParseResilient(nextSource)
	ld.ParseErr = firstBlockParseErr(ld.BlockErrors)
	ld.Generation++
	ld.Dirty = true
	if err := ld.writeLocked(); err != nil {
		ld.Source = prevSource
		ld.Parsed = prevParsed
		ld.BlockErrors = prevBlockErrs
		ld.ParseErr = prevParseErr
		ld.Dirty = prevDirty
		ld.Generation = prevGen
		if len(ld.undoStack) > prevUndoLen {
			ld.undoStack = ld.undoStack[:prevUndoLen]
		}
		ld.redoStack = prevRedo
		return err
	}
	return nil
}

// ApplyLiveProseFast updates Source in memory on the UI keystroke path with ZERO
// disk syscalls and ZERO full-document ParseResilient overhead (safe when callers
// already verified no frontmatter/fence/module/footnote structural changes occurred).
// Callers pair this with an asynchronous coalesced FlushDisk + debounced ReparseFromSource.
func (ld *LiveDocument) ApplyLiveProseFast(nextSource string) error {
	ld.mu.Lock()
	defer ld.mu.Unlock()
	if ld.evicted {
		return os.ErrNotExist
	}
	if nextSource == ld.Source {
		return nil
	}
	now := time.Now()
	if ld.lastSourceEdit.IsZero() || now.Sub(ld.lastSourceEdit) > sourceUndoCoalesceDelay {
		ld.pushUndoLocked(ld.Source)
	}
	ld.lastSourceEdit = now
	ld.Source = nextSource
	if ld.Parsed != nil {
		ld.Parsed.Source = nextSource
	}
	ld.Generation++
	ld.Dirty = true
	return nil
}

// FlushDisk atomically persists the current in-memory Source to disk if Dirty.
// Safe to call from a background disk-flusher goroutine or synchronously on Ctrl+S/shutdown.
func (ld *LiveDocument) FlushDisk() error {
	ld.mu.Lock()
	defer ld.mu.Unlock()
	if ld.evicted || !ld.Dirty {
		return nil
	}
	return ld.writeLocked()
}

// ReparseFromSource refreshes Parsed and BlockErrors from the current Source without
// touching undo history or disk. Called during debounced prose sync after typing pauses.
func (ld *LiveDocument) ReparseFromSource() {
	ld.mu.Lock()
	defer ld.mu.Unlock()
	if ld.evicted {
		return
	}
	ld.Parsed, ld.BlockErrors = asterdoc.ParseResilient(ld.Source)
	ld.ParseErr = firstBlockParseErr(ld.BlockErrors)
}

// ApplySourceDraft updates Source from raw text editor without failing if intermediate
// syntax is temporarily incomplete; debounces disk writes via a 300ms trailing timer
// so typing keystrokes never synchronously fsync disk.
// Rapid keystrokes within sourceUndoCoalesceDelay are coalesced into a single undo
// snapshot so continuous typing never exhausts the 100-step undo history.
func (ld *LiveDocument) ApplySourceDraft(nextSource string) {
	ld.mu.Lock()
	defer ld.mu.Unlock()
	if ld.evicted {
		return
	}
	if nextSource == ld.Source {
		return
	}
	now := time.Now()
	if ld.lastSourceEdit.IsZero() || now.Sub(ld.lastSourceEdit) > sourceUndoCoalesceDelay {
		ld.pushUndoLocked(ld.Source)
	}
	ld.lastSourceEdit = now
	ld.Source = nextSource
	ld.Parsed, ld.BlockErrors = asterdoc.ParseResilient(nextSource)
	ld.ParseErr = firstBlockParseErr(ld.BlockErrors)
	ld.Generation++
	ld.Dirty = true
	if ld.ParseErr == nil && len(ld.BlockErrors) == 0 {
		ld.scheduleDraftFlushLocked()
	} else if ld.draftTimer != nil {
		ld.draftTimer.Stop()
		ld.draftTimer = nil
	}
}

func (ld *LiveDocument) scheduleDraftFlushLocked() {
	if ld.evicted {
		return
	}
	if ld.draftTimer == nil {
		ld.draftTimer = time.AfterFunc(draftWriteDebounceDelay, func() {
			ld.mu.Lock()
			defer ld.mu.Unlock()
			ld.draftTimer = nil
			if ld.evicted || !ld.Dirty || ld.ParseErr != nil || len(ld.BlockErrors) > 0 {
				return
			}
			_ = ld.writeLocked()
		})
		return
	}
	ld.draftTimer.Reset(draftWriteDebounceDelay)
}

// CancelDraftTimer stops any pending background debounce write timer without flushing.
func (ld *LiveDocument) CancelDraftTimer() {
	if ld == nil {
		return
	}
	ld.mu.Lock()
	defer ld.mu.Unlock()
	if ld.draftTimer != nil {
		ld.draftTimer.Stop()
		ld.draftTimer = nil
	}
}

// Detach permanently disconnects this LiveDocument from disk after deletion/eviction
// so no lingering timer or stale closure can resurrect the removed file or directory.
func (ld *LiveDocument) Detach() {
	if ld == nil {
		return
	}
	ld.mu.Lock()
	defer ld.mu.Unlock()
	if ld.draftTimer != nil {
		ld.draftTimer.Stop()
		ld.draftTimer = nil
	}
	ld.evicted = true
	ld.Dirty = false
	ld.AbsPath = ""
}

// ApplySourceDraftFromHistory syncs a history-restored source snapshot without
// pushing onto undoStack or clearing redoStack, preventing double-stack ping-pong.
func (ld *LiveDocument) ApplySourceDraftFromHistory(nextSource string) {
	ld.mu.Lock()
	defer ld.mu.Unlock()
	if ld.evicted {
		return
	}
	ld.lastSourceEdit = time.Time{}
	if nextSource == ld.Source {
		return
	}
	ld.Source = nextSource
	ld.Parsed, ld.BlockErrors = asterdoc.ParseResilient(nextSource)
	ld.ParseErr = firstBlockParseErr(ld.BlockErrors)
	ld.Generation++
	ld.Dirty = true
	if ld.ParseErr == nil && len(ld.BlockErrors) == 0 {
		_ = ld.writeLocked()
	}
}

// CanUndo reports whether undo snapshots exist.
func (ld *LiveDocument) CanUndo() bool {
	ld.mu.Lock()
	defer ld.mu.Unlock()
	return len(ld.undoStack) > 0
}

// CanRedo reports whether redo snapshots exist.
func (ld *LiveDocument) CanRedo() bool {
	ld.mu.Lock()
	defer ld.mu.Unlock()
	return len(ld.redoStack) > 0
}

// Undo restores the previous source snapshot and writes to disk.
func (ld *LiveDocument) Undo() bool {
	ld.mu.Lock()
	defer ld.mu.Unlock()
	if ld.evicted || len(ld.undoStack) == 0 {
		return false
	}
	prev := ld.undoStack[len(ld.undoStack)-1]
	ld.undoStack = ld.undoStack[:len(ld.undoStack)-1]
	ld.redoStack = append(ld.redoStack, ld.Source)
	ld.lastSourceEdit = time.Time{}
	ld.Source = prev
	ld.Parsed, ld.BlockErrors = asterdoc.ParseResilient(prev)
	ld.ParseErr = firstBlockParseErr(ld.BlockErrors)
	ld.Generation++
	ld.Dirty = true
	_ = ld.writeLocked()
	return true
}

// Redo reapplies a previously undone snapshot and writes to disk.
func (ld *LiveDocument) Redo() bool {
	ld.mu.Lock()
	defer ld.mu.Unlock()
	if ld.evicted || len(ld.redoStack) == 0 {
		return false
	}
	next := ld.redoStack[len(ld.redoStack)-1]
	ld.redoStack = ld.redoStack[:len(ld.redoStack)-1]
	ld.undoStack = append(ld.undoStack, ld.Source)
	ld.lastSourceEdit = time.Time{}
	ld.Source = next
	ld.Parsed, ld.BlockErrors = asterdoc.ParseResilient(next)
	ld.ParseErr = firstBlockParseErr(ld.BlockErrors)
	ld.Generation++
	ld.Dirty = true
	_ = ld.writeLocked()
	return true
}

// ReloadIfExternalChanged reloads disk content if another tool (Agent/editor) modified the file.
func (ld *LiveDocument) ReloadIfExternalChanged() (bool, error) {
	return ld.reloadIfExternalChanged(false)
}

// IsDirty reports whether the in-memory document currently holds unsaved draft edits.
func (ld *LiveDocument) IsDirty() bool {
	if ld == nil {
		return false
	}
	ld.mu.Lock()
	defer ld.mu.Unlock()
	return ld.Dirty
}

// ReloadIfExternalChangedSafe reloads disk content if externally modified,
// EXCEPT when the document has unsaved local edits (Dirty == true), preventing
// external watchers from ever clobbering active typing buffers.
func (ld *LiveDocument) ReloadIfExternalChangedSafe() (bool, error) {
	return ld.reloadIfExternalChanged(true)
}

func (ld *LiveDocument) reloadIfExternalChanged(skipWhenDirty bool) (bool, error) {
	ld.mu.Lock()
	defer ld.mu.Unlock()
	if ld.evicted || ld.AbsPath == "" {
		return false, os.ErrNotExist
	}
	if skipWhenDirty && ld.Dirty {
		return false, nil
	}
	info, err := os.Stat(ld.AbsPath)
	if err != nil {
		return false, err
	}
	if !info.ModTime().After(ld.DiskMtime) {
		return false, nil
	}
	rawBytes, err := os.ReadFile(ld.AbsPath)
	if err != nil {
		return false, err
	}
	raw := string(rawBytes)
	if strings.ReplaceAll(raw, "\r\n", "\n") == strings.ReplaceAll(ld.Source, "\r\n", "\n") {
		ld.DiskMtime = info.ModTime()
		return false, nil
	}
	ld.pushUndoLocked(ld.Source)
	ld.lastSourceEdit = time.Time{}
	ld.Source = raw
	ld.Parsed, ld.BlockErrors = asterdoc.ParseResilient(raw)
	ld.ParseErr = firstBlockParseErr(ld.BlockErrors)
	ld.Generation++
	if ld.draftTimer != nil {
		ld.draftTimer.Stop()
		ld.draftTimer = nil
	}
	ld.DiskMtime = info.ModTime()
	ld.Dirty = false
	return true, nil
}

// Flush writes any pending source changes to disk immediately.
func (ld *LiveDocument) Flush() error {
	ld.mu.Lock()
	defer ld.mu.Unlock()
	if ld.draftTimer != nil {
		ld.draftTimer.Stop()
		ld.draftTimer = nil
	}
	if ld.evicted {
		return nil
	}
	if !ld.Dirty {
		return nil
	}
	return ld.writeLocked()
}

func (ld *LiveDocument) pushUndoLocked(snapshot string) {
	if len(ld.undoStack) > 0 && ld.undoStack[len(ld.undoStack)-1] == snapshot {
		return
	}
	ld.undoStack = append(ld.undoStack, snapshot)
	if len(ld.undoStack) > maxUndoStack {
		ld.undoStack = ld.undoStack[len(ld.undoStack)-maxUndoStack:]
	}
	ld.redoStack = nil
}

func (ld *LiveDocument) writeLocked() error {
	if ld.draftTimer != nil {
		ld.draftTimer.Stop()
		ld.draftTimer = nil
	}
	if ld.evicted || ld.AbsPath == "" {
		return os.ErrNotExist
	}
	// Never resurrect a parent directory that was renamed or deleted on disk.
	parentDir := filepath.Dir(ld.AbsPath)
	if info, err := os.Stat(parentDir); err != nil || !info.IsDir() {
		return os.ErrNotExist
	}
	if err := asterdoc.WriteFileAtomic(ld.AbsPath, []byte(ld.Source)); err != nil {
		return err
	}
	if info, err := os.Stat(ld.AbsPath); err == nil {
		ld.DiskMtime = info.ModTime()
	}
	ld.LastSave = time.Now()
	ld.Dirty = false
	return nil
}

// WriteWithVaultSnapshot persists via writeLocked and optionally records a throttled
// recovery snapshot plus Vault EventBus notification.
func (ld *LiveDocument) NotifySaved(v *Vault, forceSnapshot bool) {
	if ld == nil || v == nil {
		return
	}
	_ = v.RecordSnapshot(ld.RelPath, ld.Source, forceSnapshot)
	if v.Events != nil {
		v.Events.Emit(VaultEvent{Kind: EventModify, RelPath: ld.RelPath})
	}
}
