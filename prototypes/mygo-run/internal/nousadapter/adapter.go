// Package nousadapter implements asternous.Host (DocumentHost, ComputeHost,
// VizHost) for AsterLab: scientific semantics come from AsterCore
// (asterdoc, scimath, asterviz) via AsterNous's astercore host, while the
// document itself is reached through a live DocProvider so the editor's
// current buffer/path/mode are honoured on every call.
package nousadapter

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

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
	LotNumber     string `json:"lot_number,omitempty"`
	CatalogNumber string `json:"catalog_number,omitempty"`
}

// TimerEntry is a lightweight projection of an active bench/run/vault timer.
type TimerEntry struct {
	Source       string `json:"source"`
	ID           string `json:"id"`
	Title        string `json:"title"`
	Status       string `json:"status"`
	Mode         string `json:"mode,omitempty"`
	ElapsedSec   int    `json:"elapsed_sec"`
	RemainingSec int    `json:"remaining_sec,omitempty"`
	RelPath      string `json:"rel_path,omitempty"`
}

// VaultFileEntry is a lightweight projection of an indexed vault `.asterml` file.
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
	Path            func() string
	Source          func() string
	Dirty           func() bool
	ModeLab         func() bool
	VaultRoot       func() string
	LiveDoc         func() *vault.LiveDocument
	AlwaysAskEdit   func() bool
	OnCommitted     func(newSource string)
	OnInsertAsterML func(asterml string) error
	CalendarEvents  func() []CalendarEntry
	PantryItems     func() []PantryEntry
	MatchedReagents func() []PantryEntry
	ActiveTimers    func() []TimerEntry
	VaultFiles         func() []VaultFileEntry
	ActiveSelection    func() string
	OnTimerAction      func(action, id string, seconds int, title string) error
	OnAppAction        func(action, target string, props map[string]any) error
	OnWorkspaceMutated func(scheme, id string)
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
}

var (
	_ host.DocumentHost    = (*adapter)(nil)
	_ host.ComputeHost     = (*adapter)(nil)
	_ host.VizHost         = (*adapter)(nil)
	_ host.StateVizHost    = (*adapter)(nil)
	_ host.SceneStoreHost  = (*adapter)(nil)
	_ host.SceneMutateHost = (*adapter)(nil)
	_ host.SceneIRHost     = (*adapter)(nil)
	_ host.WorkspaceHost   = (*adapter)(nil)
)

// NewHost returns an asternous.Host backed by AsterCore semantics and the
// live document described by p.
func NewHost(p DocProvider) *host.Host {
	a := &adapter{p: p, doc: &tx.LiveDocument{}, gate: tx.NewHarnessGate(p.vaultRoot(), nil)}
	a.host = astercorehost.NewHost(a.doc, a.gate)
	if a.host == nil {
		// astercorehost.NewHost never returns nil; keep a.host non-nil guard simple.
		a.host = &host.Host{}
	}
	return &host.Host{Docs: a, Compute: a, Viz: a, Workspace: a}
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
	a.gate.ModeLab = a.p.modeLab()
	a.gate.WALPath = filepath.Join(a.p.vaultRoot(), ".asterlab", "tx", "wal.jsonl")
}

func (a *adapter) Path() string { return a.p.path() }

func (a *adapter) DiskHash() string {
	_, hash, _ := a.diskBytesAndHash()
	return hash
}

func (a *adapter) Dirty() bool { return a.hasUnsavedDraft() }

func (a *adapter) ModeLab() bool { return a.p.modeLab() }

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

func (a *adapter) PreviewEdit(expectedHash string, ops []tx.EditOp) (string, error) {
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
	next, err := astercorehost.ApplyOps(src, ops, a.p.modeLab())
	if err != nil {
		return "", err
	}
	return tx.UnifiedDiff(src, next, a.p.path()), nil
}

// CommitEdit applies ops through tx.HarnessGate against the on-disk file,
// preserving LastCommittedHash, syncing *vault.LiveDocument's undo stack
// without redundant disk writes, and firing OnCommitted only when writes occur.
func (a *adapter) CommitEdit(expectedHash, idempotencyKey string, ops []tx.EditOp) (tx.CommitResult, error) {
	path := a.p.path()
	if path == "" {
		return tx.CommitResult{}, fmt.Errorf("nousadapter: no document path")
	}
	if a.hasUnsavedDraft() {
		return tx.CommitResult{}, fmt.Errorf("%w: save editor buffer before AI commit", tx.ErrUnsavedDraft)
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
	scheme := strings.ToLower(u.Scheme)
	hostPart := strings.ToLower(u.Host)
	pathPart := strings.TrimPrefix(u.Path, "/")
	qParam := strings.TrimSpace(query)
	if qParam == "" {
		qParam = strings.TrimSpace(u.Query().Get("q"))
	}
	qLower := strings.ToLower(qParam)

	switch scheme {
	case "calendar":
		if a.p.CalendarEvents != nil {
			events := a.p.CalendarEvents()
			today := time.Now().Format("2006-01-02")
			var filtered []CalendarEntry
			for _, ev := range events {
				if qLower != "" {
					hay := strings.ToLower(ev.Title + " " + ev.Subtitle + " " + ev.Kind + " " + ev.Domain)
					if !strings.Contains(hay, qLower) {
						continue
					}
				}
				switch hostPart {
				case "", "today":
					if ev.DateYMD != today {
						continue
					}
				case "upcoming":
					days := 7
					if dStr := u.Query().Get("days"); dStr != "" {
						if d, cerr := strconv.Atoi(dStr); cerr == nil && d > 0 {
							days = d
						}
					}
					cutoff := time.Now().AddDate(0, 0, days).Format("2006-01-02")
					if ev.DateYMD < today || ev.DateYMD > cutoff {
						continue
					}
				case "date":
					target := strings.TrimSpace(pathPart)
					if target == "" {
						target = today
					}
					if ev.DateYMD != target {
						continue
					}
				case "range":
					from := strings.TrimSpace(u.Query().Get("from"))
					to := strings.TrimSpace(u.Query().Get("to"))
					if (from != "" && ev.DateYMD < from) || (to != "" && ev.DateYMD > to) {
						continue
					}
				case "all":
				default:
					return "", fmt.Errorf("unsupported calendar:// view %q", hostPart)
				}
				filtered = append(filtered, ev)
			}
			return marshalJSON(map[string]any{
				"engine": "asterlab-live",
				"today":  today,
				"view":   hostPart,
				"total":  len(filtered),
				"events": sliceAny(filtered, offset, limit),
			})
		}
	case "pantry":
		if hostPart == "matched" && a.p.MatchedReagents != nil {
			items := a.p.MatchedReagents()
			return marshalJSON(map[string]any{
				"engine": "asterlab-live",
				"view":   "matched",
				"total":  len(items),
				"items":  sliceAny(items, offset, limit),
			})
		}
		if a.p.PantryItems != nil && hostPart != "boxes" && hostPart != "item" {
			items := a.p.PantryItems()
			var filtered []PantryEntry
			for _, it := range items {
				st := strings.ToLower(strings.TrimSpace(it.Status))
				switch hostPart {
				case "low":
					if st != "low" && st != "exhausted" {
						continue
					}
				case "expired":
					if st != "expired" {
						continue
					}
				case "expiring":
					if st != "near_expiry" && st != "expired" {
						continue
					}
				case "", "all", "search", "matched":
				default:
					return "", fmt.Errorf("unsupported pantry:// view %q", hostPart)
				}
				if qLower != "" {
					hay := strings.ToLower(it.ID + " " + it.Name + " " + it.Location + " " + it.LotNumber + " " + it.CatalogNumber + " " + it.Status)
					if !strings.Contains(hay, qLower) {
						continue
					}
				}
				filtered = append(filtered, it)
			}
			return marshalJSON(map[string]any{
				"engine": "asterlab-live",
				"view":   hostPart,
				"total":  len(filtered),
				"items":  sliceAny(filtered, offset, limit),
			})
		}
	case "timer":
		if a.p.ActiveTimers != nil {
			timers := a.p.ActiveTimers()
			return marshalJSON(map[string]any{
				"engine": "asterlab-live",
				"total":  len(timers),
				"timers": sliceAny(timers, offset, limit),
			})
		}
	case "vault":
		if hostPart == "index" && a.p.VaultFiles != nil {
			files := a.p.VaultFiles()
			var filtered []VaultFileEntry
			for _, f := range files {
				if qLower != "" {
					hay := strings.ToLower(f.RelPath + " " + f.Title + " " + f.Date + " " + f.Folder)
					if !strings.Contains(hay, qLower) {
						continue
					}
				}
				filtered = append(filtered, f)
			}
			return marshalJSON(map[string]any{
				"engine": "asterlab-live",
				"total":  len(filtered),
				"files":  sliceAny(filtered, offset, limit),
			})
		}
	}

	if extraOut, handled, extraErr := a.readExtraWorkspaceSchemes(scheme, hostPart, pathPart, qLower, offset, limit); handled {
		return extraOut, extraErr
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	if a.host.Workspace != nil {
		return a.host.Workspace.ReadWorkspace(uri, query, offset, limit)
	}
	return astercorehost.ReadBuiltinWorkspace(a.p.vaultRoot(), uri, query, offset, limit)
}

func sliceAny[T any](items []T, offset, limit int) []T {
	if offset < 0 {
		offset = 0
	}
	if offset >= len(items) {
		return []T{}
	}
	end := len(items)
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	return items[offset:end]
}

func marshalJSON(v any) (string, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b), nil
}
