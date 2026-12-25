package labguide

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

// AnnotLevel defines the unified 4-level calm visual annotation hierarchy:
//   - AnnotFact (L0): pure muted text (no dot, no box, no border)
//   - AnnotNotice (L1): 4px solid soft Warning dot + muted text (no background box)
//   - AnnotAction (L2): hairline pill + subtle icon (hover / conditional only)
//   - AnnotCritical (L3): soft-tinted dismissible 1-line bar (reserved for hard safety/integrity lines)
type AnnotLevel uint8

const (
	AnnotFact AnnotLevel = iota
	AnnotNotice
	AnnotAction
	AnnotCritical
)

// RenderNoticeInline renders an L1 calm inline notice: a 4px solid soft warning dot
// followed by muted fine text, with zero background box, zero border, and zero alarm icons.
func RenderNoticeInline(tok theme.Tokens, text string) {
	msg := strings.TrimSpace(text)
	if msg == "" {
		return
	}
	ui.Row().Style(
		s.Align(s.Center),
		s.Gap(float32(tok.Spacing4)),
		s.MinWidth(0),
	).Children(func() {
		ui.Row().Style(
			s.Width(float32(tok.Spacing4)),
			s.Height(float32(tok.Spacing4)),
			s.Radius(float32(tok.PillRadius)),
			s.Background(tok.Warning),
			s.NoShrink(true),
		)
		ui.Text(msg).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.TextColor(tok.TextMuted),
			s.MinWidth(0),
		)
	})
}

// RenderCriticalBanner renders a whisper-quiet, dismissible single-line safety hint
// using theme tokens exclusively — zero background box, zero border, zero visual push.
func RenderCriticalBanner(tok theme.Tokens, text string, onDismiss func()) {
	msg := strings.TrimSpace(text)
	if msg == "" {
		return
	}
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing4)*0.5, 0),
		s.Align(s.Center),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		ui.Row().Style(
			s.Width(float32(tok.Spacing4)),
			s.Height(float32(tok.Spacing4)),
			s.Radius(float32(tok.PillRadius)),
			s.Background(tok.Warning),
			s.NoShrink(true),
		)
		ui.Text(msg).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.TextColor(tok.TextMuted),
			s.Grow(1),
			s.MinWidth(0),
		)
		if onDismiss != nil {
			ui.ButtonBase().Label("关闭").
				Style(
					s.Padding(0, float32(tok.Spacing4)),
					s.Radius(float32(tok.ControlRadius)),
					s.Background(s.Transparent),
					s.Hover(s.Background(tok.GhostHover)),
					s.NoShrink(true),
				).
				OnClick(onDismiss).
				Children(func() {
					ui.Text("忽略").Style(
						s.FontSize(float32(tok.TextMeta)),
						s.TextColor(tok.TextMuted),
						s.SingleLine(true),
					)
				})
		}
	})
}
