// Package nousadapter implements asternous.Host (DocumentHost, ComputeHost,
// VizHost) for AsterLab: scientific semantics come from AsterCore
// (asterdoc, scimath, asterviz) via AsterNous's astercore host, while the
// document itself is reached through a live DocProvider so the editor's
// current buffer/path/mode are honoured on every call.
package nousadapter

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"asterlab-mygo-prototype/internal/vault"
	"github.com/LLLin000/AsterNous/pkg/aci"
	"github.com/LLLin000/AsterNous/pkg/host"
	astercorehost "github.com/LLLin000/AsterNous/pkg/host/astercore"
	"github.com/LLLin000/AsterNous/pkg/tx"
)

// CalendarEntry is a lightweight projection of a scheduled event from AsterLab Shell.
type CalendarEntry struct {
	ID         string `json:"id"`
	Domain     string `json:"domain"`
	Kind       string `json:"kind"`
	DateYMD    string `json:"date_ymd"`
	Title      string `json:"title"`
	Subtitle   string `json:"subtitle,omitempty"`
	Severity   string `json:"severity,omitempty"`
	SourceID   string `json:"source_id,omitempty"`
	SourceType string `json:"source_type,omitempty"`
	Done       bool   `json:"done,omitempty"`
}

// PantryEntry is a lightweight projection of a pantry reagent from AsterLab Shell.
type PantryEntry struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Location      string `json:"location,omitempty"`
	Status        string `json:"status,omitempty"`
	ExpiresOn     string `json:"expires_on,omitempty"`
	Vendor        string `json:"vendor,omitempty"`
	LotNumber     string `json:"lot_number,omitempty"`
	CatalogNumber string `json:"catalog_number,omitempty"`
}

// TimerPlanStep describes a single segmented phase (hands_on vs incubation/wait)
// passed by timer_plan cards or timer.start actions without blending durations.
type TimerPlanStep struct {
	Title       string `json:"title"`
	DurationSec int    `json:"duration_sec"`
	Mode        string `json:"mode,omitempty"` // "hands_on" | "incubation" | "wait"
	Temp        string `json:"temp,omitempty"`
}

// TimerEntry is a lightweight projection of an active bench/run/vault timer.
type TimerEntry struct {
	Source        string          `json:"source"`
	ID            string          `json:"id"`
	Title         string          `json:"title"`
	Status        string          `json:"status"`
	Mode          string          `json:"mode,omitempty"`
	ElapsedSec    int             `json:"elapsed_sec"`
	RemainingSec  int             `json:"remaining_sec,omitempty"`
	RelPath       string          `json:"rel_path,omitempty"`
	Steps         []TimerPlanStep `json:"steps,omitempty"`
	ActiveStepIdx int             `json:"active_step_idx,omitempty"`
}

// VaultFileEntry is a lightweight projection of an indexed vault `.md` file.
type VaultFileEntry struct {
	RelPath string `json:"rel_path"`
	Title   string `json:"title"`
	Folder  string `json:"folder,omitempty"`
	Date    string `json:"date,omitempty"`
}

// DocProvider is a live accessor for the document currently shown in the
// AsterLab editor. Every func may be nil (treated as the zero value), and
// funcs are re-evaluated on each host call so tab switches, saves and mode
// changes are picked up without rebuilding the host.
type DocProvider struct {
	Path               func() string
	Source             func() string
	Dirty              func() bool
	ModeLab            func() bool
	VaultRoot          func() string
	LiveDoc            func() *vault.LiveDocument
	IsTemplate         func(relPath string) bool
	IsSealed           func(relPath string) bool
	FlushDraft         func() error
	AlwaysAskEdit      func() bool
	OnCommitted        func(newSource string)
	OnInsertAsterML    func(asterml string) error
	CalendarEvents     func() []CalendarEntry
	PantryItems        func() []PantryEntry
	MatchedReagents    func() []PantryEntry
	ActiveTimers       func() []TimerEntry
	VaultFiles         func() []VaultFileEntry
	ActiveSelection    func() string
	OnTimerAction      func(action, id string, seconds int, title string) error
	OnTimerPlanAction  func(action, id string, seconds int, title string, steps []TimerPlanStep) error
	OnAppAction        func(action, target string, props map[string]any) error
	OnWorkspaceMutated func(scheme, id string)
	OnPluginReadURI    func(ctx context.Context, rawURI string) (string, bool, error)
	Bridge             WorkspaceBridge
}

func (p DocProvider) path() string {
	if p.Path == nil {
		return ""
	}
	return p.Path()
}

func (p DocProvider) source() string {
	if p.Source == nil {
		return ""
	}
	return p.Source()
}

func (p DocProvider) dirty() bool { return p.Dirty != nil && p.Dirty() }

func (p DocProvider) modeLab() bool { return p.ModeLab != nil && p.ModeLab() }

func (p DocProvider) liveDoc() *vault.LiveDocument {
	if p.LiveDoc == nil {
		return nil
	}
	return p.LiveDoc()
}

func (p DocProvider) vaultRoot() string {
	if p.VaultRoot != nil {
		if r := p.VaultRoot(); r != "" {
			return r
		}
	}
	if d := filepath.Dir(p.path()); d != "" && d != "." {
		return d
	}
	return "."
}

type adapter struct {
	p    DocProvider
	mu   sync.Mutex
	doc  *tx.LiveDocument
	gate *tx.HarnessGate
	host *host.Host
	bus  *WorkspaceBus

	modeMu          sync.RWMutex
	modeOverrideSet bool
	modeOverrideVal bool

	selMu      sync.Mutex
	selViv     []string
	selPantry  []string
	selGallery []string
}

func (a *adapter) setModeLabOverride(lab bool) {
	if a == nil {
		return
	}
	a.modeMu.Lock()
	a.modeOverrideSet = true
	a.modeOverrideVal = lab
	a.modeMu.Unlock()
}

func (a *adapter) modeLab() bool {
	if a == nil {
		return false
	}
	providerVal := a.p.modeLab()
	a.modeMu.RLock()
	overSet := a.modeOverrideSet
	overVal := a.modeOverrideVal
	a.modeMu.RUnlock()
	if !overSet {
		return providerVal
	}
	// Once a live UI provider catches up to the requested mode (e.g. after async UI post),
	// clear the override so subsequent manual UI mode switches take effect immediately.
	if a.p.ModeLab != nil && providerVal == overVal {
		a.modeMu.Lock()
		if a.modeOverrideSet && a.modeOverrideVal == providerVal {
			a.modeOverrideSet = false
		}
		a.modeMu.Unlock()
		return providerVal
	}
	return overVal
}

var (
	_ host.DocumentHost        = (*adapter)(nil)
	_ host.ComputeHost         = (*adapter)(nil)
	_ host.VizHost             = (*adapter)(nil)
	_ host.StateVizHost        = (*adapter)(nil)
	_ host.SceneStoreHost      = (*adapter)(nil)
	_ host.SceneMutateHost     = (*adapter)(nil)
	_ host.SceneIRHost         = (*adapter)(nil)
	_ host.WorkspaceHost       = (*adapter)(nil)
	_ host.WorkspaceMutateHost = (*adapter)(nil)
	_ host.WorkspaceActionHost = (*adapter)(nil)
)

// NewHost returns an asternous.Host backed by AsterCore semantics, the live
// document described by p, and the unified WorkspaceBus + DomainAdapters.
func NewHost(p DocProvider) *host.Host {
	h, _ := NewHostWithBus(p)
	return h
}

// NewHostWithBus constructs both the asternous.Host and exposes its backing
// WorkspaceBus for inspection and parity contract verification.
func NewHostWithBus(p DocProvider) (*host.Host, *WorkspaceBus) {
	a := &adapter{p: p, doc: &tx.LiveDocument{}, gate: tx.NewHarnessGate(p.vaultRoot(), nil)}
	a.host = astercorehost.NewHost(a.doc, a.gate)
	if a.host == nil {
		a.host = &host.Host{}
	}
	a.bus = BuildDefaultWorkspaceBus(a)
	return &host.Host{Docs: a, Compute: a, Viz: a, Workspace: a}, a.bus
}

func dedupeSortedIDs(ids []string) []string {
	seen := make(map[string]bool, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if t := strings.TrimSpace(id); t != "" && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	sort.Strings(out)
	return out
}

func (a *adapter) headlessSelectedVivariumIDs() []string {
	a.selMu.Lock()
	defer a.selMu.Unlock()
	return append([]string(nil), a.selViv...)
}

func (a *adapter) setHeadlessSelectedVivariumIDs(ids []string, appendMode bool) {
	a.selMu.Lock()
	defer a.selMu.Unlock()
	if appendMode {
		a.selViv = dedupeSortedIDs(append(a.selViv, ids...))
	} else {
		a.selViv = dedupeSortedIDs(ids)
	}
}

func (a *adapter) headlessSelectedPantryIDs() []string {
	a.selMu.Lock()
	defer a.selMu.Unlock()
	return append([]string(nil), a.selPantry...)
}

func (a *adapter) setHeadlessSelectedPantryIDs(ids []string, appendMode bool) {
	a.selMu.Lock()
	defer a.selMu.Unlock()
	if appendMode {
		a.selPantry = dedupeSortedIDs(append(a.selPantry, ids...))
	} else {
		a.selPantry = dedupeSortedIDs(ids)
	}
}

func (a *adapter) headlessSelectedGalleryIDs() []string {
	a.selMu.Lock()
	defer a.selMu.Unlock()
	return append([]string(nil), a.selGallery...)
}

func (a *adapter) setHeadlessSelectedGalleryIDs(ids []string, appendMode bool) {
	a.selMu.Lock()
	defer a.selMu.Unlock()
	if appendMode {
		a.selGallery = dedupeSortedIDs(append(a.selGallery, ids...))
	} else {
		a.selGallery = dedupeSortedIDs(ids)
	}
}

// refresh points the inner astercore host's LiveDocument at the provider's
// current path/source. Caller must hold a.mu (Viz scene state lives in the
// inner host, so the same inner host is reused for the adapter's lifetime).
func shortHashLen(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// NewACIService constructs an in-process Scientific ACI Service backed by this
// live AsterLab Host and isolated DraftStore for direct human/AI equivalence testing.
func NewACIService(p DocProvider, sessionID string, advisor aci.SemanticAdvisor) *aci.Service {
	h := NewHost(p)
	drafts, _ := aci.OpenDraftStore(p.vaultRoot(), sessionID)
	sel := ""
	if p.ActiveSelection != nil {
		sel = p.ActiveSelection()
	}
	return aci.NewService(aci.Config{
		Host:            h,
		Drafts:          drafts,
		Advisor:         advisor,
		ActiveSelection: sel,
		SessionID:       sessionID,
	})
}

func (a *adapter) diskBytesAndHash() ([]byte, string, bool) {
	if path := strings.TrimSpace(a.p.path()); path != "" {
		if b, err := os.ReadFile(path); err == nil {
			return b, tx.SHA256Hex(b), true
		}
	}
	b := []byte(a.p.source())
	return b, tx.SHA256Hex(b), false
}

func (a *adapter) hasUnsavedDraft() bool {
	if ld := a.p.liveDoc(); ld != nil {
		if !ld.Dirty {
			return false
		}
		if diskBytes, _, ok := a.diskBytesAndHash(); ok {
			normDisk := strings.ReplaceAll(string(diskBytes), "\r\n", "\n")
			normBuf := strings.ReplaceAll(ld.Source, "\r\n", "\n")
			return normDisk != normBuf
		}
		return true
	}
	if a.p.Dirty != nil {
		return a.p.Dirty()
	}
	return false
}

func (a *adapter) refresh() {
	src := a.p.source()
	diskBytes, diskHash, hasDisk := a.diskBytesAndHash()
	dirty := a.hasUnsavedDraft()
	if hasDisk && !dirty {
		src = string(diskBytes)
	}
	a.doc.Path = a.p.path()
	a.doc.Buffer = src
	a.doc.Dirty = dirty
	a.doc.DiskHash = diskHash
	a.gate.ModeLab = a.modeLab()
	a.gate.WALPath = filepath.Join(a.p.vaultRoot(), ".asterlab", "tx", "wal.jsonl")
}

func (a *adapter) Path() string { return a.p.path() }

func (a *adapter) DiskHash() string {
	_, hash, _ := a.diskBytesAndHash()
	return hash
}

func (a *adapter) Dirty() bool { return a.hasUnsavedDraft() }

func (a *adapter) ModeLab() bool { return a.modeLab() }

func (a *adapter) RefreshContext() (tx.ContextNotice, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	if a.doc.Dirty {
		return tx.ContextNotice{UnsavedDraft: true, Message: "editor buffer has unsaved changes"}, nil
	}
	if a.doc.LastCommittedHash != "" && tx.NormalizeHash(a.doc.DiskHash) != tx.NormalizeHash(a.doc.LastCommittedHash) {
		return tx.ContextNotice{
			UserUndidAI: true,
			Message:     fmt.Sprintf("document changed after AI commit (%s -> %s)", shortHashLen(a.doc.LastCommittedHash, 8), shortHashLen(a.doc.DiskHash, 8)),
		}, nil
	}
	return tx.ContextNotice{}, nil
}

func (a *adapter) Inspect(uri string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	return a.host.Docs.Inspect(uri)
}

// ErrReadOnlyNonNoteTarget is returned when an insert/edit targets a read-only
// non-Markdown file (e.g. .csv/.tsv/.pdf/.png) or when no editable .md note is active.
var ErrReadOnlyNonNoteTarget = fmt.Errorf("当前页为只读文件，请先切换到实验笔记再插入")

// ErrReadOnlyTemplateTarget is returned when an AI edit targets a read-only template note.
var ErrReadOnlyTemplateTarget = fmt.Errorf("模板文件为只读，请基于模板新建实验笔记后再写入")

// ErrSealedDocumentTarget is returned when an AI edit targets a sealed (21 CFR Part 11) note.
var ErrSealedDocumentTarget = fmt.Errorf("当前实验笔记已封存锁定，无法由 AI 修改")

// isEditableMarkdownNotePath reports whether path points to an editable .md note.
func isEditableMarkdownNotePath(path string) bool {
	p := strings.TrimSpace(path)
	if p == "" {
		return false
	}
	return strings.EqualFold(filepath.Ext(p), ".md")
}

func (a *adapter) relPathForGuard(path string) string {
	p := strings.TrimSpace(path)
	if p == "" {
		return ""
	}
	if root := strings.TrimSpace(a.p.vaultRoot()); root != "" && root != "." && filepath.IsAbs(p) {
		if rel, err := filepath.Rel(root, p); err == nil && !strings.HasPrefix(rel, "..") {
			return normSlashRel(rel)
		}
	}
	return normSlashRel(p)
}

func (a *adapter) checkWriteGuards(path string) error {
	if !isEditableMarkdownNotePath(path) {
		return fmt.Errorf("%w (%s)", ErrReadOnlyNonNoteTarget, filepath.Base(path))
	}
	rel := a.relPathForGuard(path)
	if a.p.IsTemplate != nil && a.p.IsTemplate(rel) {
		return fmt.Errorf("%w (%s)", ErrReadOnlyTemplateTarget, filepath.Base(path))
	}
	if a.p.IsTemplate == nil && isDefaultTemplatePath(rel) {
		return fmt.Errorf("%w (%s)", ErrReadOnlyTemplateTarget, filepath.Base(path))
	}
	if a.p.IsSealed != nil && a.p.IsSealed(rel) {
		return fmt.Errorf("%w (%s)", ErrSealedDocumentTarget, filepath.Base(path))
	}
	return nil
}

// checkpointUnsavedDraft silently flushes an unsaved editor draft via DocProvider.FlushDraft
// (preserving the draft as its own Undo step) and returns the refreshed disk hash.
// If expectedHash already diverged from the pre-flush disk hash, ErrConflict is returned
// so external modifications are never clobbered.
func (a *adapter) checkpointUnsavedDraft(expectedHash string) (string, error) {
	if !a.hasUnsavedDraft() || a.p.FlushDraft == nil {
		return expectedHash, nil
	}
	_, preFlushHash, _ := a.diskBytesAndHash()
	if expectedHash != "" && tx.NormalizeHash(preFlushHash) != tx.NormalizeHash(expectedHash) {
		return "", fmt.Errorf("%w: disk=%s expected=%s", tx.ErrConflict, shortHashLen(preFlushHash, 8), shortHashLen(expectedHash, 8))
	}
	if err := a.p.FlushDraft(); err != nil {
		return "", fmt.Errorf("checkpoint unsaved draft: %w", err)
	}
	_, freshHash, _ := a.diskBytesAndHash()
	if expectedHash != "" {
		return freshHash, nil
	}
	return freshHash, nil
}

func (a *adapter) PreviewEdit(expectedHash string, ops []tx.EditOp) (string, error) {
	if path := a.p.path(); path != "" {
		if err := a.checkWriteGuards(path); err != nil {
			return "", err
		}
	}
	diskBytes, curHash, hasDisk := a.diskBytesAndHash()
	if expectedHash != "" {
		if tx.NormalizeHash(curHash) != tx.NormalizeHash(expectedHash) {
			return "", fmt.Errorf("%w: disk=%s expected=%s", tx.ErrConflict, shortHashLen(curHash, 8), shortHashLen(expectedHash, 8))
		}
	}
	src := a.p.source()
	if hasDisk && !a.hasUnsavedDraft() {
		src = string(diskBytes)
	}
	next, err := astercorehost.ApplyOps(src, ops, a.modeLab())
	if err != nil {
		return "", err
	}
	return tx.UnifiedDiff(src, next, a.p.path()), nil
}

// CommitEdit applies ops through tx.HarnessGate against the on-disk file,
// preserving LastCommittedHash, syncing *vault.LiveDocument's undo stack
// without redundant disk writes, and firing OnCommitted only when writes occur.
// When FlushDraft is wired and the editor has an unsaved draft, it silently
// checkpoints the draft as an independent Undo step before re-hashing and committing.
func (a *adapter) CommitEdit(expectedHash, idempotencyKey string, ops []tx.EditOp) (tx.CommitResult, error) {
	path := a.p.path()
	if path == "" {
		return tx.CommitResult{}, fmt.Errorf("nousadapter: no document path")
	}
	if err := a.checkWriteGuards(path); err != nil {
		return tx.CommitResult{}, err
	}
	if a.hasUnsavedDraft() {
		if a.p.FlushDraft != nil {
			var err error
			expectedHash, err = a.checkpointUnsavedDraft(expectedHash)
			if err != nil {
				return tx.CommitResult{}, err
			}
		}
		if a.hasUnsavedDraft() {
			return tx.CommitResult{}, fmt.Errorf("%w: save editor buffer before AI commit", tx.ErrUnsavedDraft)
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	diskDoc, err := tx.OpenLiveDocument(path)
	if err != nil {
		return tx.CommitResult{}, err
	}
	a.doc.Path = diskDoc.Path
	a.doc.DiskHash = diskDoc.DiskHash
	a.doc.Buffer = diskDoc.Buffer
	a.doc.Dirty = false

	prev := a.gate.ApproveFn
	a.gate.ApproveFn = func(string) bool { return true }
	defer func() { a.gate.ApproveFn = prev }()
	res, err := a.gate.ExecuteEdit(a.doc, expectedHash, idempotencyKey, ops)
	if err != nil {
		return tx.CommitResult{}, err
	}
	if res.WritesCount == 0 {
		return res, nil
	}
	nextSource := a.doc.Buffer
	if nextSource == "" {
		raw, rErr := os.ReadFile(path)
		if rErr != nil {
			return tx.CommitResult{}, rErr
		}
		nextSource = string(raw)
	}
	if ld := a.p.liveDoc(); ld != nil {
		// Reload directly if disk mtime advanced; otherwise reconcile committed bytes cleanly
		// into ld without falsifying filesystem timestamps.
		if reloaded, _ := ld.ReloadIfExternalChanged(); !reloaded && ld.Source != nextSource {
			_ = ld.ApplyEdit(nextSource)
		}
	}
	if a.p.OnCommitted != nil {
		a.p.OnCommitted(nextSource)
	}
	return res, nil
}

func (a *adapter) Recover() (int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	return a.gate.Recover()
}

func (a *adapter) Eval(expr string, vars map[string]host.QuantityInput, displayUnit string) (host.ComputeResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	return a.host.Compute.Eval(expr, vars, displayUnit)
}

func (a *adapter) Catalog() (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	return a.host.Viz.Catalog()
}

func (a *adapter) Schema(component string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	return a.host.Viz.Schema(component)
}

func (a *adapter) Compose(sceneID string, specJSON json.RawMessage) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	return a.host.Viz.Compose(sceneID, specJSON)
}

func (a *adapter) Patch(sceneID, inputID string, value float64) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	return a.host.Viz.Patch(sceneID, inputID, value)
}

func (a *adapter) CompileToAsterML(sceneID string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	return a.host.Viz.CompileToAsterML(sceneID)
}

func (a *adapter) PatchState(sceneID, stateID string, value any) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	if sv, ok := a.host.Viz.(host.StateVizHost); ok {
		return sv.PatchState(sceneID, stateID, value)
	}
	return "", fmt.Errorf("nousadapter: viz host does not implement StateVizHost")
}

func (a *adapter) SnapshotScenes() ([]byte, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	if ss, ok := a.host.Viz.(host.SceneStoreHost); ok {
		return ss.SnapshotScenes()
	}
	return nil, fmt.Errorf("nousadapter: viz host does not implement SceneStoreHost")
}

func (a *adapter) RestoreScenes(raw []byte) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	if ss, ok := a.host.Viz.(host.SceneStoreHost); ok {
		return ss.RestoreScenes(raw)
	}
	return fmt.Errorf("nousadapter: viz host does not implement SceneStoreHost")
}

func (a *adapter) ReplaceSceneSnapshot(sceneID string, snapshotJSON []byte) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	if sm, ok := a.host.Viz.(host.SceneMutateHost); ok {
		return sm.ReplaceSceneSnapshot(sceneID, snapshotJSON)
	}
	return "", fmt.Errorf("nousadapter: viz host does not implement SceneMutateHost")
}

func (a *adapter) GetSceneIR(sceneID string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	if irHost, ok := a.host.Viz.(host.SceneIRHost); ok {
		return irHost.GetSceneIR(sceneID)
	}
	return "", fmt.Errorf("nousadapter: viz host does not implement SceneIRHost")
}

func (a *adapter) ApplyScenePatch(sceneID, patchBatchJSON string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	if irHost, ok := a.host.Viz.(host.SceneIRHost); ok {
		return irHost.ApplyScenePatch(sceneID, patchBatchJSON)
	}
	return "", fmt.Errorf("nousadapter: viz host does not implement SceneIRHost")
}

func (a *adapter) ReadWorkspace(uri, query string, offset, limit int) (string, error) {
	u, err := url.Parse(strings.TrimSpace(uri))
	if err != nil {
		return "", fmt.Errorf("invalid workspace URI %q: %w", uri, err)
	}
	scheme := strings.ToLower(strings.TrimSpace(u.Scheme))
	if a.bus != nil && a.bus.HasScheme(scheme) {
		return a.bus.ReadURI(context.Background(), uri, query, offset, limit)
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	if a.host.Workspace != nil {
		return a.host.Workspace.ReadWorkspace(uri, query, offset, limit)
	}
	return astercorehost.ReadBuiltinWorkspace(a.p.vaultRoot(), uri, query, offset, limit)
}

// PrepareWorkspaceAction implements host.WorkspaceActionHost via WorkspaceBus.
func (a *adapter) PrepareWorkspaceAction(ctx context.Context, req host.ActionRequest) (*host.WorkspaceEditPrepared, error) {
	if a.bus == nil {
		return nil, fmt.Errorf("[ACTION_HOST_UNAVAILABLE] workspace bus not initialized")
	}
	return a.bus.PrepareWorkspaceAction(ctx, req)
}

// CommitWorkspaceAction implements host.WorkspaceActionHost via WorkspaceBus.
func (a *adapter) CommitWorkspaceAction(ctx context.Context, prepared *host.WorkspaceEditPrepared) (*host.WorkspaceEditResult, error) {
	if a.bus == nil {
		return nil, fmt.Errorf("[ACTION_HOST_UNAVAILABLE] workspace bus not initialized")
	}
	return a.bus.CommitWorkspaceAction(ctx, prepared)
}

func marshalJSON(v any) (string, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b), nil
}
