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
	"github.com/LLLin000/AsterNous/pkg/tx"
	nousui "github.com/LLLin000/AsterNous/ui"
)

// LiveController binds a nousui.ChatStore to a real *nousui.LiveController
// backed by the AsterLab live-document host.
type LiveController struct {
	Host            *host.Host
	Store           *nousui.ChatStore
	p               DocProvider
	inner           *nousui.LiveController
	ownedAdvisor    *nlengine.SemanticAdvisor
	activeSelection string
}

// LiveControllerOptions configures optional Scientific ACI & semantic assist
// settings on LiveController without breaking existing NewLiveController callers.
type LiveControllerOptions struct {
	ACIMode       asternous.ACIMode
	Advisor       asternous.SemanticAdvisor
	AlwaysAskEdit *bool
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
	if st, err := nousui.LoadSettingsFile(vaultRoot); err == nil {
		store.Settings.Set(st)
		store.SelectedModel.Set(st.ModelID)
	}
	if opts.AlwaysAskEdit != nil {
		st := store.Settings.Peek()
		st.AlwaysAskEdit = *opts.AlwaysAskEdit
		store.Settings.Set(st)
	} else if p.AlwaysAskEdit != nil {
		st := store.Settings.Peek()
		st.AlwaysAskEdit = p.AlwaysAskEdit()
		store.Settings.Set(st)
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
	inner := nousui.NewLiveController(store, nousui.ControllerConfig{
		VaultRoot:       vaultRoot,
		DocID:           docIDFromProvider(p),
		DocPath:         p.path(),
		Host:            h,
		PostFn:          postFn,
		ACIMode:         aciMode,
		Advisor:         advisor,
		ActiveSelection: activeSel,
	})
	ctrl := &LiveController{
		Host:            h,
		Store:           store,
		p:               p,
		inner:           inner,
		ownedAdvisor:    ownedAdv,
		activeSelection: activeSel,
	}
	store.OnInsertAsterML = func(aml string) {
		_ = ctrl.InsertAsterML(aml)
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

func (c *LiveController) Wait() {
	if c == nil || c.inner == nil {
		return
	}
	c.inner.Wait()
}

// SetActiveSelection updates the focused scientific object ID tracked for ACI disambiguation.
func (c *LiveController) SetActiveSelection(id string) {
	if c == nil {
		return
	}
	c.activeSelection = strings.TrimSpace(id)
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
	if c.p.AlwaysAskEdit != nil && c.Store != nil {
		st := c.Store.Settings.Peek()
		want := c.p.AlwaysAskEdit()
		if st.AlwaysAskEdit != want {
			st.AlwaysAskEdit = want
			c.Store.Settings.Set(st)
		}
	}
	c.inner.Send(prompt, nil)
}

func (c *LiveController) Approve(interruptID string, approved bool) {
	if c == nil || c.inner == nil {
		return
	}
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
// .asterml document via HarnessGate.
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
	return c.inner.SwitchSession(context.Background(), id)
}

func (c *LiveController) NewSession() {
	if c == nil || c.Store == nil {
		return
	}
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
		return fmt.Errorf("%w: 实验模式下禁止直接插入结构化 AsterML", tx.ErrModeLabShield)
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
	path := c.p.path()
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
