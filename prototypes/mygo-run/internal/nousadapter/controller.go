package nousadapter

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"asterlab-mygo-prototype/internal/nlengine"
	asternous "github.com/LLLin000/AsterNous"
	"github.com/LLLin000/AsterNous/pkg/host"
	"github.com/LLLin000/AsterNous/pkg/source"
	"github.com/LLLin000/AsterNous/pkg/tx"
	nousui "github.com/LLLin000/AsterNous/ui"
	"github.com/egoist/mygo/ui"
)

// LiveController binds a nousui.ChatStore to a real *nousui.LiveController
// backed by the AsterLab live-document host.
type LiveController struct {
	Host            *host.Host
	Store           *nousui.ChatStore
	p               DocProvider
	cfg             nousui.ControllerConfig
	inner           *nousui.LiveController
	ownedAdvisor    *nlengine.SemanticAdvisor
	activeSelection string
	onTurnSent      func()
}

// LiveControllerOptions configures optional Scientific ACI & semantic assist
// settings on LiveController without breaking existing NewLiveController callers.
type LiveControllerOptions struct {
	ACIMode         asternous.ACIMode
	Advisor         asternous.SemanticAdvisor
	AlwaysAskEdit   *bool
	ReagentLookup   *source.ReagentLookupService
	EvalMobileMode  bool
	EnableAutoTitle bool
}

func NewLiveController(p DocProvider, store *nousui.ChatStore) *LiveController {
	return NewLiveControllerWithPost(p, store, nil)
}

func NewLiveControllerWithPost(p DocProvider, store *nousui.ChatStore, postFn func(func())) *LiveController {
	return NewLiveControllerWithOptions(p, store, postFn, LiveControllerOptions{})
}

func NewLiveControllerWithOptions(p DocProvider, store *nousui.ChatStore, postFn func(func()), opts LiveControllerOptions) *LiveController {
	if store == nil {
		store = nousui.NewChatStore()
	}
	h := NewHost(p)
	vaultRoot := p.vaultRoot()
	// Initialize Settings and SelectedModel with fresh signals before returning
	// the store so lazy initialization during render never triggers owned writes.
	initSettings := store.Settings.Peek()
	initModel := store.SelectedModel.Peek()
	hasInitOverride := false
	if st, err := nousui.LoadSettingsFile(vaultRoot); err == nil {
		if st.ApprovalMode == "" {
			st.ApprovalMode = asternous.ApprovalAutoEdit
		}
		initSettings = st
		initModel = st.ModelID
		hasInitOverride = true
	} else if initSettings.ApprovalMode == "" {
		initSettings.ApprovalMode = asternous.ApprovalAutoEdit
		hasInitOverride = true
	}
	if opts.AlwaysAskEdit != nil {
		initSettings.AlwaysAskEdit = *opts.AlwaysAskEdit
		hasInitOverride = true
	} else if p.AlwaysAskEdit != nil {
		initSettings.AlwaysAskEdit = p.AlwaysAskEdit()
		hasInitOverride = true
	}
	if hasInitOverride {
		store.Settings = ui.NewSignal(initSettings)
		store.SelectedModel = ui.NewSignal(initModel)
	}
	aciMode := opts.ACIMode
	if aciMode == "" {
		aciMode = asternous.ACINLRouter
	}
	advisor := opts.Advisor
	var ownedAdv *nlengine.SemanticAdvisor
	if aciMode == asternous.ACINLRouter && advisor == nil {
		ownedAdv = nlengine.OpenDefaultSemanticAdvisor()
		advisor = ownedAdv
	}
	activeSel := ""
	if p.ActiveSelection != nil {
		activeSel = strings.TrimSpace(p.ActiveSelection())
	}
	baseCfg := nousui.ControllerConfig{
		VaultRoot:       vaultRoot,
		DocID:           docIDFromProvider(p),
		DocPath:         p.path(),
		Host:            h,
		PostFn:          postFn,
		ACIMode:         aciMode,
		Advisor:         advisor,
		ActiveSelection: activeSel,
		ReagentLookup:   opts.ReagentLookup,
		EvalMobileMode:  opts.EvalMobileMode,
		EnableAutoTitle: opts.EnableAutoTitle,
	}
	inner := nousui.NewLiveController(store, baseCfg)
	ctrl := &LiveController{
		Host:            h,
		Store:           store,
		p:               p,
		cfg:             baseCfg,
		inner:           inner,
		ownedAdvisor:    ownedAdv,
		activeSelection: activeSel,
	}
	store.OnInsertAsterML = func(aml string) {
		_ = ctrl.InsertAsterML(aml)
	}
	store.OnInsertAsterMLChecked = func(aml string) bool {
		return ctrl.InsertAsterML(aml) == nil
	}
	return ctrl
}

func docIDFromProvider(p DocProvider) string {
	path := p.path()
	if path == "" {
		return ""
	}
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

func (c *LiveController) Inner() *nousui.LiveController {
	if c == nil {
		return nil
	}
	return c.inner
}

// ControllerConfig returns a copy of the base nousui.ControllerConfig wired to
// this adapter's live Host, PostFn, Advisor, AuthStore, and ReagentLookup so
// nousui.SessionManager spawns peer sessions sharing the exact same workspace host.
func (c *LiveController) ControllerConfig() nousui.ControllerConfig {
	if c == nil {
		return nousui.ControllerConfig{}
	}
	cfg := c.cfg
	cfg.VaultRoot = c.p.vaultRoot()
	cfg.DocID = docIDFromProvider(c.p)
	cfg.DocPath = c.p.path()
	cfg.ActiveSelection = c.ActiveSelection()
	if c.Store != nil {
		if cfg.AuthStore == nil {
			cfg.AuthStore = c.Store.AuthStore()
		}
		if cfg.SkillsRegistry == nil {
			cfg.SkillsRegistry = c.Store.SkillsRegistry()
		}
		if cfg.MCPRegistry == nil {
			cfg.MCPRegistry = c.Store.MCPRegistry()
		}
	}
	return cfg
}

// SetActivePageContext propagates the active AsterLab page context to the
// underlying AsterNous LiveController (KV-cache-safe append-only reminder).
func (c *LiveController) SetActivePageContext(page asternous.ActivePageContext) {
	if c == nil {
		return
	}
	if c.inner != nil {
		c.inner.SetActivePageContext(page)
		return
	}
	if c.Store != nil {
		c.Store.SetActivePageContext(page)
	}
}

func (c *LiveController) Wait() {
	if c == nil || c.inner == nil {
		return
	}
	c.inner.Wait()
}

// SetOnTurnSent registers a callback invoked right after Send dispatches a turn
// (after SyncContext has pushed the turn's live context into the session).
func (c *LiveController) SetOnTurnSent(fn func()) {
	if c == nil {
		return
	}
	c.onTurnSent = fn
}

// SetReagentLookup updates the shared ReagentLookupService on the underlying
// AsterNous controller and any active session Router.
func (c *LiveController) SetReagentLookup(svc *source.ReagentLookupService) {
	if c == nil {
		return
	}
	c.cfg.ReagentLookup = svc
	if c.inner == nil {
		return
	}
	c.inner.SetReagentLookup(svc)
}

// SyncContext dynamically refreshes VaultRoot, DocID, DocPath, and ActiveSelection
// from DocProvider onto the underlying AsterNous controller so tab switches,
// vault changes, and Inspector selections are never frozen at construction time.
func (c *LiveController) SyncContext() nousui.LiveContext {
	if c == nil {
		return nousui.LiveContext{}
	}
	ctx := nousui.LiveContext{
		VaultRoot:       c.p.vaultRoot(),
		DocID:           docIDFromProvider(c.p),
		DocPath:         c.p.path(),
		ActiveSelection: c.ActiveSelection(),
	}
	if c.inner != nil {
		c.inner.UpdateContext(ctx)
	}
	if c.Store != nil && c.Store.ModeLab != nil {
		ml := c.p.modeLab()
		if c.Store.ModeLab.Peek() != ml {
			c.Store.ModeLab.Set(ml)
		}
	}
	return ctx
}

// SetActiveSelection updates the focused scientific object ID tracked for ACI disambiguation.
func (c *LiveController) SetActiveSelection(id string) {
	if c == nil {
		return
	}
	c.activeSelection = strings.TrimSpace(id)
	c.SyncContext()
}

// ActiveSelection returns the current active scientific object ID from DocProvider or cached state.
func (c *LiveController) ActiveSelection() string {
	if c == nil {
		return ""
	}
	if c.p.ActiveSelection != nil {
		if sel := strings.TrimSpace(c.p.ActiveSelection()); sel != "" {
			return sel
		}
	}
	return c.activeSelection
}

func (c *LiveController) Send(prompt string) {
	if c == nil || c.inner == nil {
		return
	}
	c.SyncContext()
	if c.p.AlwaysAskEdit != nil && c.Store != nil {
		st := c.Store.Settings.Peek()
		want := c.p.AlwaysAskEdit()
		if st.AlwaysAskEdit != want {
			st.AlwaysAskEdit = want
			c.Store.Settings.Set(st)
		}
	}
	c.inner.Send(prompt, nil)
	if c.onTurnSent != nil {
		c.onTurnSent()
	}
}

func (c *LiveController) Approve(interruptID string, approved bool) {
	if c == nil || c.inner == nil {
		return
	}
	c.SyncContext()
	c.inner.RespondApproval(interruptID, approved)
}

func (c *LiveController) Steer(msg string) {
	if c == nil || c.inner == nil {
		return
	}
	c.inner.Steer(msg)
}

func (c *LiveController) Cancel() {
	if c == nil || c.inner == nil {
		return
	}
	c.inner.Cancel()
}

// PatchDraftWidget updates a session-scoped Chat trial widget (0 LLM calls).
func (c *LiveController) PatchDraftWidget(draftID string, patch map[string]any) (*asternous.DraftWidget, error) {
	if c == nil || c.inner == nil {
		return nil, fmt.Errorf("nousadapter: nil controller")
	}
	return c.inner.PatchDraftWidget(draftID, patch)
}

// ConfirmDraftWidget explicitly commits a Chat trial widget to the formal
// .md document via HarnessGate.
func (c *LiveController) ConfirmDraftWidget(ctx context.Context, draftID string) (asternous.ACIResponse, error) {
	if c == nil || c.inner == nil {
		return asternous.ACIResponse{}, fmt.Errorf("nousadapter: nil controller")
	}
	return c.inner.CommitDraftWidget(ctx, draftID)
}

func (c *LiveController) SaveSettings(st nousui.SettingsState) error {
	if c == nil || c.inner == nil {
		return nil
	}
	c.SyncContext()
	if err := c.inner.ApplySettings(context.Background(), st); err != nil {
		_ = nousui.SaveSettingsFile(c.p.vaultRoot(), st)
		return err
	}
	return nil
}

func (c *LiveController) SwitchSession(id string) error {
	if c == nil || c.inner == nil {
		return nil
	}
	c.SyncContext()
	return c.inner.SwitchSession(context.Background(), id)
}

func (c *LiveController) NewSession() {
	if c == nil || c.Store == nil {
		return
	}
	c.SyncContext()
	id := c.Store.NewSession("", docIDFromProvider(c.p))
	if c.inner != nil {
		_ = c.inner.SwitchSession(context.Background(), id)
	}
}

func (c *LiveController) InsertAsterML(aml string) error {
	if c == nil {
		return nil
	}
	if strings.TrimSpace(aml) == "" {
		return nil
	}
	if c.p.modeLab() {
		return fmt.Errorf("%w: 实验模式下禁止直接插入结构化实验笔记内容", tx.ErrModeLabShield)
	}
	path := c.p.path()
	if path != "" && !isEditableMarkdownNotePath(path) {
		return fmt.Errorf("%w (%s)", ErrReadOnlyNonNoteTarget, filepath.Base(path))
	}
	if c.p.Path != nil && strings.TrimSpace(path) == "" {
		return ErrReadOnlyNonNoteTarget
	}
	if c.p.OnInsertAsterML != nil {
		return c.p.OnInsertAsterML(aml)
	}
	if ld := c.p.liveDoc(); ld != nil {
		next := appendAsterMLBlock(ld.Source, aml)
		if err := ld.ApplyEdit(next); err != nil {
			return err
		}
		if c.p.OnCommitted != nil {
			c.p.OnCommitted(next)
		}
		return nil
	}
	if path == "" {
		return fmt.Errorf("nousadapter: no active document path")
	}
	existing := c.p.source()
	if existing == "" {
		if b, err := os.ReadFile(path); err == nil {
			existing = string(b)
		}
	}
	next := appendAsterMLBlock(existing, aml)
	if err := os.WriteFile(path, []byte(next), 0o644); err != nil {
		return err
	}
	if c.p.OnCommitted != nil {
		c.p.OnCommitted(next)
	}
	return nil
}

func appendAsterMLBlock(existing, aml string) string {
	block := strings.TrimSpace(aml)
	if block == "" {
		return existing
	}
	base := strings.TrimRight(existing, "\r\n")
	if base == "" {
		return block + "\n"
	}
	return base + "\n\n" + block + "\n"
}

func (c *LiveController) Close() error {
	if c == nil {
		return nil
	}
	var err error
	if c.inner != nil {
		err = c.inner.Close()
	}
	if c.ownedAdvisor != nil {
		_ = c.ownedAdvisor.Close()
		c.ownedAdvisor = nil
	}
	return err
}
