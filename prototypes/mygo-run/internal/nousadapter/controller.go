package nousadapter

import (
	"github.com/LLLin000/AsterNous/pkg/control"
	"github.com/LLLin000/AsterNous/pkg/host"
	nousui "github.com/LLLin000/AsterNous/ui"
)

// LiveController binds a ChatStore to the AsterLab-backed host. It is the
// AsterLab-side counterpart of upstream's demo wiring: Send currently
// answers in preview mode because ChatStore keys are write-only (no getter
// is exposed for building a live asternous.Session model). Host is retained
// for tool/approval flows driven through the store's event bus.
type LiveController struct {
	Host  *host.Host
	Store *nousui.ChatStore
}

func NewLiveController(p DocProvider, store *nousui.ChatStore) *LiveController {
	return &LiveController{Host: NewHost(p), Store: store}
}

func (c *LiveController) Send(prompt string) {
	if c == nil || c.Store == nil {
		return
	}
	t := c.Store.BeginUserTurn(prompt, "")
	c.Store.ApplyEvent(control.HarnessEvent{
		Kind:   control.EventTextDelta,
		TurnID: t.ID,
		Text:   "Preview mode: configure a live model in **Settings -> Models** or embed via `asternous.OpenSession`.",
	})
	c.Store.ApplyEvent(control.HarnessEvent{Kind: control.EventTurnCompleted, TurnID: t.ID})
}

func (c *LiveController) Approve(interruptID string, approved bool) {
	if c == nil || c.Store == nil {
		return
	}
	_ = approved
	c.Store.ClearApproval(interruptID)
}
