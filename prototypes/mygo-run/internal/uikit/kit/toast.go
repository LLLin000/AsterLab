package kit

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"

	"asterlab-mygo-prototype/internal/theme"
)

// ToastTone classifies toast severity semantics.
type ToastTone uint8

const (
	ToastInfo ToastTone = iota
	ToastSuccess
	ToastWarning
	ToastDanger
)

// Toast describes one optimistic non-blocking feedback item with optional undo callback.
type Toast struct {
	ID               string
	Tone             ToastTone
	Message          string
	UndoLabel        string
	OnUndo           func()
	Duration         time.Duration
	ProgressOverride float32 // <= 0: auto from elapsed/Duration; (0, 1]: deterministic remaining ratio
	createdAt        time.Time
}

func toastRemainingRatio(it Toast, now time.Time) float32 {
	if it.ProgressOverride > 0 {
		if it.ProgressOverride > 1 {
			return 1
		}
		return it.ProgressOverride
	}
	if it.Duration <= 0 {
		return 1
	}
	elapsed := float32(now.Sub(it.createdAt)) / float32(it.Duration)
	if elapsed < 0 {
		elapsed = 0
	} else if elapsed > 1 {
		elapsed = 1
	}
	return 1 - elapsed
}

// ToastQueue manages Linear-style stacked optimistic notifications & undo snackbars.
type ToastQueue struct {
	items []Toast
	seq   int
}

// NewToastQueue creates an empty ToastQueue.
func NewToastQueue() *ToastQueue {
	return &ToastQueue{}
}

// Push appends a toast notification, defaulting Duration to 5s, and caps queue length at 6.
func (q *ToastQueue) Push(t Toast) string {
	if q == nil {
		return ""
	}
	q.seq++
	if t.ID == "" {
		t.ID = fmt.Sprintf("toast-%d", q.seq)
	}
	if t.Duration <= 0 {
		t.Duration = 5 * time.Second
	}
	if t.createdAt.IsZero() {
		t.createdAt = time.Now()
	}
	if t.UndoLabel == "" && t.OnUndo != nil {
		t.UndoLabel = "撤销"
	}
	q.items = append(q.items, t)
	if len(q.items) > 6 {
		q.items = q.items[len(q.items)-6:]
	}
	return t.ID
}

// Dismiss removes a toast by ID immediately.
func (q *ToastQueue) Dismiss(id string) {
	if q == nil {
		return
	}
	kept := q.items[:0]
	for _, it := range q.items {
		if it.ID != id {
			kept = append(kept, it)
		}
	}
	q.items = kept
}

// Prune drops expired toasts whose createdAt + Duration <= now.
func (q *ToastQueue) Prune(now time.Time) {
	if q == nil || len(q.items) == 0 {
		return
	}
	kept := q.items[:0]
	for _, it := range q.items {
		if now.Sub(it.createdAt) < it.Duration {
			kept = append(kept, it)
		}
	}
	q.items = kept
}

// Len returns the count of active queued toasts.
func (q *ToastQueue) Len() int {
	if q == nil {
		return 0
	}
	return len(q.items)
}

// Items returns a copy of queued toasts (for tests or inspection).
func (q *ToastQueue) Items() []Toast {
	if q == nil {
		return nil
	}
	out := make([]Toast, len(q.items))
	copy(out, q.items)
	return out
}

// Render paints up to 3 active toasts stacked at the bottom-right corner without blocking background input.
func (q *ToastQueue) Render(tok theme.Tokens) {
	c := ui.Current()
	if q == nil || c == nil {
		return
	}
	now := time.Now()
	q.Prune(now)
	if len(q.items) == 0 {
		return
	}
	visible := q.items
	if len(visible) > 3 {
		visible = visible[len(visible)-3:]
	}
	// TODO(mygo 1.0): .Bottom(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Bottom(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Right(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Right(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 7.6) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	stack := ui.Column().Key("kit-toast-stack").
		Style(s.Position(s.Absolute), s.Bottom(float32(tok.Spacing24)), s.Right(float32(tok.Spacing24)), s.Width(float32(tok.Spacing48)*7.6), s.Gap(float32(tok.Spacing8)))
	stack.Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, it := range visible {
			it := it
			fg, icon := tok.Accent, lucide.Info()
			switch it.Tone {
			case ToastSuccess:
				fg, icon = tok.Success, lucide.CircleCheck()
			case ToastWarning:
				fg, icon = tok.Warning, lucide.TriangleAlert()
			case ToastDanger:
				fg, icon = tok.Danger, lucide.CircleAlert()
			}
			// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
			card := ui.Column().Key("toast-" + it.ID).
				Style(s.Width(s.Fill)).
				Transition(theme.AnchoredPopoverTransition())
			ApplyElevation(card, tok, ElevationFloating)
			if !tok.Dark && tok.SpecularRim.A > 0 {
				rim := tok.SpecularRim
				rad := float32(tok.PanelRadius)
				card.DrawOver(func(p *ui.Painter, r ui.Rect) {
					if r.W > 4 && r.H > 4 {
						p.Border(ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}, rim, 1, theme.ConcentricRadius(rad, 1))
					}
				})
			}
			innerRad := tok.InnerPanelRadius(tok.Spacing8)
			remaining := toastRemainingRatio(it, now)
			elapsedPct := 1 - remaining
			if elapsedPct < 0 {
				elapsedPct = 0
			} else if elapsedPct > 1 {
				elapsedPct = 1
			}
			card.Children(func() {
				// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(s.Width(s.Fill), s.Radius(float32(tok.PanelRadius)), s.Overflow(s.Clip)).Children(func() {
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(icon).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(s.TextColor(fg), s.NoShrink(true))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(it.Message).Style(s.FontSize(float32(tok.TextData)), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0))
						if it.OnUndo != nil {
							lbl := it.UndoLabel
							if lbl == "" {
								lbl = "撤销"
							}
							undoBtn := components.Button(lbl, components.ButtonSecondary).Radius(innerRad)
							if undoBtn.Clicked() {
								fn := it.OnUndo
								id := it.ID
								q.Dismiss(id)
								fn()
							}
						}
						closeBtn := components.IconButton(lucide.X(), "关闭提示", components.IconButtonCompact).Radius(innerRad)
						if closeBtn.Clicked() {
							q.Dismiss(it.ID)
						}
					})
					// TODO(mygo 1.0): .Background(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(s.Width(s.Fill), s.Height(2), s.Background(tok.HairlineDivider)).Children(func() {
						// TODO(mygo 1.0): .Background(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): ClipInset is an attribute now: s.ClipInset(s.Inset{…, Percent: true})
						ui.Box().Key("toast-prog-"+it.ID).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(fg)).
							ClipInsetPercent(0, elapsedPct*100, 0, 0, 0)
					})
				})
			})
		}
	})
}
