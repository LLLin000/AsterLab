package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

// ListItemOptions configures a standardized Zed-style row with StartSlot, main labels,
// persistent EndSlot, and zero-jitter HoverEndSlot swap.
type ListItemOptions struct {
	Label        string
	Title        string
	Subtitle     string
	IndentLevel  int
	Selected     bool
	Active       bool
	Disabled     bool
	Compact      bool
	StartSlot    func()
	EndSlot      func()
	HoverEndSlot func()
	OnClick      func()
}

// ListItem renders a unified selectable list row across file trees, command palettes,
// outline panels, and completion popups with consistent density, hover, and focus ring.
func ListItem(key any, tok theme.Tokens, opts ListItemOptions) ui.Element {
	// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	rowBtn := ui.ButtonBase().Key(key).
		Style(s.Width(s.Fill), s.MinWidth(0), s.Justify(s.Start), s.Align(s.Center), s.Radius(float32(tok.ControlRadius))).
		Disabled(opts.Disabled)
	if opts.Label != "" {
		rowBtn.Label(opts.Label)
	} else if opts.Title != "" {
		rowBtn.Label(opts.Title)
	}
	if opts.Compact {
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		rowBtn.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8))
	} else {
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		rowBtn.Padding(float32(tok.Spacing4), float32(tok.Spacing8))
	}

	targetBg := s.Transparent
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if opts.Selected || opts.Active {
		targetBg = tok.GhostSelected
	} else if !opts.Disabled && rowBtn.Pressed() {
		targetBg = tok.GhostActive
	} else if !opts.Disabled && rowBtn.Hovered() {
		targetBg = tok.GhostHover
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	rowBtn.Background(rowBtn.AnimateColor("kit-li-bg", targetBg, theme.MotionInstant))
	ApplyFocusRing(rowBtn, tok)
	theme.ApplyTactilePress(rowBtn)

	indentPx := float32(opts.IndentLevel) * float32(tok.Spacing12)
	rowBtn.Children(func() {
		// TODO(mygo 1.0): .Padding(indentPx) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(0, 0, 0, indentPx), s.Gap(float32(tok.Spacing8))).Children(func() {
			if opts.Selected {
				// TODO(mygo 1.0): .Height(float32(tok.Spacing16) - 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Width(2), s.Height(float32(tok.Spacing16)-2), s.Radius(float32(tok.PillRadius)), s.Background(tok.Accent), s.NoShrink(true))
			}
			if opts.StartSlot != nil {
				ui.Row().Style(s.NoShrink(true), s.Align(s.Center)).Children(opts.StartSlot)
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
				titleCol := tok.Text
				if opts.Disabled {
					titleCol = tok.TextDisabled
				} else if opts.Selected {
					titleCol = tok.Accent
				}
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(titleCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				titleTxt := ui.Text(opts.Title).
					Style(s.FontSize(float32(tok.TextData)), s.TextColor(titleCol), s.SingleLine(true), s.Ellipsis("…"))
				if opts.Selected || opts.Active {
					// TODO(mygo 1.0): .Bold is an attribute now: put s.Bold(…) in the element's Style, given a signal or a function of the state
					titleTxt.Bold()
				}
				if opts.Subtitle != "" {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(opts.Subtitle).
						Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
				}
			})
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			showHover := rowBtn.Hovered() && !opts.Disabled && opts.HoverEndSlot != nil
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if showHover {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(opts.HoverEndSlot)
			} else if opts.EndSlot != nil {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(opts.EndSlot)
			}
		})
	})

	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if !opts.Disabled && rowBtn.Clicked() && opts.OnClick != nil {
		opts.OnClick()
	}
	return rowBtn
}
