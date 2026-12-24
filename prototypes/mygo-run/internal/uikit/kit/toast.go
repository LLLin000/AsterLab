package kit

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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

// ToastQueue manages thread-safe, deduplicated non-blocking top-right dark pill notifications.
type ToastQueue struct {
	mu    sync.Mutex
	items []Toast
	seq   int
}

// NewToastQueue creates an empty ToastQueue.
func NewToastQueue() *ToastQueue {
	return &ToastQueue{}
}

// Push appends a toast notification, defaulting Duration to 3.5s, deduplicating
// identical active non-undo messages, and capping queue length at 6.
func (q *ToastQueue) Push(t Toast) string {
	if q == nil {
		return ""
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if t.Duration <= 0 {
		t.Duration = 3500 * time.Millisecond
	}
	if t.createdAt.IsZero() {
		t.createdAt = time.Now()
	}
	if t.UndoLabel == "" && t.OnUndo != nil {
		t.UndoLabel = "撤销"
	}
	msgTrim := strings.TrimSpace(t.Message)
	for i := range q.items {
		if strings.TrimSpace(q.items[i].Message) == msgTrim && msgTrim != "" && q.items[i].OnUndo == nil && t.OnUndo == nil {
			q.items[i].createdAt = t.createdAt
			q.items[i].Duration = t.Duration
			q.items[i].Tone = t.Tone
			return q.items[i].ID
		}
	}
	q.seq++
	if t.ID == "" {
		t.ID = fmt.Sprintf("toast-%d", q.seq)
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
	q.mu.Lock()
	defer q.mu.Unlock()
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
	if q == nil {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.items) == 0 {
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
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.items)
}

// Items returns a copy of queued toasts (for tests or inspection).
func (q *ToastQueue) Items() []Toast {
	if q == nil {
		return nil
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]Toast, len(q.items))
	copy(out, q.items)
	return out
}

// Render paints up to 3 active toasts stacked at the top-right corner as sleek dark floating capsules.
func (q *ToastQueue) Render(tok theme.Tokens) {
	c := ui.Current()
	if q == nil || c == nil {
		return
	}
	now := time.Now()
	q.Prune(now)
	visible := q.Items()
	if len(visible) == 0 {
		return
	}
	if len(visible) > 3 {
		visible = visible[len(visible)-3:]
	}
	bg := tok.Text
	fg := tok.Surface
	fgMuted := tok.Surface.Alpha(0.74)
	borderAttr := s.BorderWidth(0)
	if tok.Dark {
		bg = tok.Elevated
		fg = tok.Text
		fgMuted = tok.TextMuted
		borderAttr = s.Of(s.BorderWidth(1), s.BorderColor(tok.Line2))
	}
	stack := ui.Column().Key("kit-toast-stack").
		Style(s.Position(s.Absolute), s.Top(float32(tok.Spacing48)+float32(tok.Spacing8)), s.Right(float32(tok.Spacing16)), s.Width(float32(tok.Spacing48)*7.2), s.Gap(float32(tok.Spacing8)))
	stack.Children(func() {
		for _, it := range visible {
			it := it
			icon := lucide.Info()
			switch it.Tone {
			case ToastSuccess:
				icon = lucide.Check()
			case ToastWarning:
				icon = lucide.TriangleAlert()
			case ToastDanger:
				icon = lucide.CircleAlert()
			}
			card := ui.Column().Key("toast-" + it.ID).
				Style(
					s.Width(s.Fill),
					s.Radius(float32(tok.PanelRadius)),
					s.Background(bg),
					borderAttr,
					s.Shadow(s.BoxShadow{Y: 6, Blur: 20, Color: tok.ShadowColor}),
					theme.AnchoredPopoverTransition(),
				)
			innerRad := tok.InnerPanelRadius(tok.Spacing8)
			card.Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Icon(icon).Style(s.Width(float32(tok.IconSm)), s.Height(float32(tok.IconSm)), s.TextColor(fgMuted), s.NoShrink(true))
					ui.Text(it.Message).Style(s.FontSize(float32(tok.TextData)), s.TextColor(fg), s.Grow(1), s.MinWidth(0))
					if it.OnUndo != nil {
						lbl := it.UndoLabel
						if lbl == "" {
							lbl = "撤销"
						}
						components.Button(lbl, components.ButtonGhost).
							Style(s.Radius(innerRad), s.TextColor(fg)).
							OnClick(func() {
								fn := it.OnUndo
								id := it.ID
								q.Dismiss(id)
								fn()
							})
					}
					components.IconButton(lucide.X(), "关闭提示", components.ButtonGhost).
						Style(s.Radius(innerRad), s.TextColor(fgMuted)).
						OnClick(func() {
							q.Dismiss(it.ID)
						})
				})
			})
		}
	})
}
