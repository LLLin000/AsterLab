// Package nousadapter implements asternous.Host (DocumentHost, ComputeHost,
// VizHost) for AsterLab: scientific semantics come from AsterCore
// (asterdoc, scimath, asterviz) via AsterNous's astercore host, while the
// document itself is reached through a live DocProvider so the editor's
// current buffer/path/mode are honoured on every call.
package nousadapter

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/LLLin000/AsterNous/pkg/host"
	astercorehost "github.com/LLLin000/AsterNous/pkg/host/astercore"
	"github.com/LLLin000/AsterNous/pkg/tx"
)

// DocProvider is a live accessor for the document currently shown in the
// AsterLab editor. Every func may be nil (treated as the zero value), and
// funcs are re-evaluated on each host call so tab switches, saves and mode
// changes are picked up without rebuilding the host.
type DocProvider struct {
	Path        func() string
	Source      func() string
	Dirty       func() bool
	ModeLab     func() bool
	VaultRoot   func() string
	OnCommitted func(newSource string)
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
	_ host.DocumentHost = (*adapter)(nil)
	_ host.ComputeHost  = (*adapter)(nil)
	_ host.VizHost      = (*adapter)(nil)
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
	return &host.Host{Docs: a, Compute: a, Viz: a}
}

// refresh points the inner astercore host's LiveDocument at the provider's
// current path/source. Caller must hold a.mu (Viz scene state lives in the
// inner host, so the same inner host is reused for the adapter's lifetime).
func (a *adapter) refresh() {
	src := a.p.source()
	a.doc.Path = a.p.path()
	a.doc.Buffer = src
	a.doc.Dirty = a.p.dirty()
	a.doc.DiskHash = tx.SHA256Hex([]byte(src))
	a.gate.ModeLab = a.p.modeLab()
	a.gate.WALPath = filepath.Join(a.p.vaultRoot(), ".asterlab", "tx", "wal.jsonl")
}

func (a *adapter) Path() string { return a.p.path() }

func (a *adapter) DiskHash() string { return tx.SHA256Hex([]byte(a.p.source())) }

func (a *adapter) Dirty() bool { return a.p.dirty() }

func (a *adapter) ModeLab() bool { return a.p.modeLab() }

func (a *adapter) RefreshContext() (tx.ContextNotice, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	if a.p.dirty() {
		return tx.ContextNotice{UnsavedDraft: true, Message: "editor buffer has unsaved changes"}, nil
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
	src := a.p.source()
	if expectedHash != "" {
		if cur := tx.SHA256Hex([]byte(src)); cur != expectedHash {
			return "", fmt.Errorf("%w: disk=%s expected=%s", tx.ErrConflict, cur[:8], expectedHash[:min(8, len(expectedHash))])
		}
	}
	next, err := tx.ApplyHybridEdit(src, ops)
	if err != nil {
		return "", err
	}
	return tx.UnifiedDiff(src, next, a.p.path()), nil
}

// CommitEdit applies ops through tx.HarnessGate against the on-disk file
// (opened fresh via tx.OpenLiveDocument). Approval is forced for this call
// only: EditTool already obtained user approval before invoking the host.
// On success (including idempotent dedup) OnCommitted receives the new
// source so the AsterLab editor reloads from disk.
func (a *adapter) CommitEdit(expectedHash, idempotencyKey string, ops []tx.EditOp) (tx.CommitResult, error) {
	path := a.p.path()
	if path == "" {
		return tx.CommitResult{}, fmt.Errorf("nousadapter: no document path")
	}
	if a.p.dirty() {
		return tx.CommitResult{}, fmt.Errorf("%w: save editor buffer before AI commit", tx.ErrUnsavedDraft)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	doc, err := tx.OpenLiveDocument(path)
	if err != nil {
		return tx.CommitResult{}, err
	}
	prev := a.gate.ApproveFn
	a.gate.ApproveFn = func(string) bool { return true }
	defer func() { a.gate.ApproveFn = prev }()
	res, err := a.gate.ExecuteEdit(doc, expectedHash, idempotencyKey, ops)
	if err != nil {
		return tx.CommitResult{}, err
	}
	nextSource, err := os.ReadFile(path)
	if err != nil {
		return tx.CommitResult{}, err
	}
	if a.p.OnCommitted != nil {
		a.p.OnCommitted(string(nextSource))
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
