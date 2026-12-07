package asterdoc

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"

	"asterlab-mygo-prototype/internal/theme"
)

// BorderlessTextInput builds a clean Notion/Obsidian-style inline text input on raw
// ui.TextInputBase: transparent and borderless at rest, with only a subtle animated
// surface wash on hover or focus so documents never look like boxed XP forms.
func BorderlessTextInput(tok theme.Tokens, value *string, fontSize float32, bold bool, placeholder string) ui.Element {
	// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ti := ui.TextInputBase(value).
		Placeholder(placeholder).Style(s.Width(s.Fill), s.FontSize(fontSize), s.TextColor(tok.Text), s.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing4)), s.Radius(float32(tok.ControlRadius)))

	if bold {
		// TODO(mygo 1.0): .Bold is an attribute now: put s.Bold(…) in the element's Style, given a signal or a function of the state
		ti.Bold()
	}
	targetBg := s.Transparent
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if ti.Focused() {
		targetBg = tok.Accent.Alpha(0.07)
	} else if ti.Hovered() {
		targetBg = tok.Text.Alpha(0.04)
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	ti.Background(ti.AnimateColor("bt-bg", targetBg, theme.MotionMicroFade))
	return ti
}

// StyleSelectQuiet transforms a standard bordered components.Select trigger into an
// unboxed inline property chip whose surface tint appears smoothly on hover/focus.
func StyleSelectQuiet[T comparable](tok theme.Tokens, sel *components.SelectParts[T]) {
	c := ui.Current()
	if sel == nil {
		return
	}
	b := sel.Trigger
	t := c.Theme()
	targetBg := s.Transparent
	if b.Pressed() {
		targetBg = tok.Text.Alpha(0.08)
	} else if b.Hovered() || b.Focused() {
		targetBg = tok.Text.Alpha(0.045)
	}
	b.Background(b.AnimateColor("sq-bg", targetBg, theme.MotionMicroFade)).
		Border(0, s.Transparent).
		Radius(float32(tok.ControlRadius)).
		Padding(t.Space(1), t.Space(5.5), t.Space(1), t.Space(1.5))
}
