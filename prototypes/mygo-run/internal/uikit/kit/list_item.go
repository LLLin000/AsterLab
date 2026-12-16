package kit

import (
	"github.com/LLLin000/AsterUI/craft"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

// ListItemOptions configures a standardized Zed-style row with StartSlot, main labels,
// persistent EndSlot, and zero-jitter HoverEndSlot swap.
type ListItemOptions = craft.ListItemOptions

// ListItem renders a unified selectable list row across file trees, command palettes,
// outline panels, and completion popups with consistent density, hover, and focus ring.
func ListItem(key any, tok theme.Tokens, opts ListItemOptions) ui.Element {
	return craft.ListItem(tok.Tokens, opts).Key(key)
}

// InsetListItem renders a calm Things 3 / iOS 26 inset-grouped list row with
// Medium CJK title weight, generous touch-friendly padding, zero outer border,
// smooth hover feedback, and progressive-disclosure HoverEndSlot.
func InsetListItem(key any, tok theme.Tokens, opts ListItemOptions) ui.Element {
	hovered := ui.NewSignal(false)
	isSelected := func() bool {
		if opts.Selected || opts.Active {
			return true
		}
		if opts.SelectedWhen != nil {
			return opts.SelectedWhen()
		}
		return false
	}

	padY := float32(tok.Spacing8)
	if opts.Compact {
		padY = float32(tok.Spacing4)
	}
	padX := float32(tok.Spacing12)
	rowH := float32(tok.Spacing48) - 2
	if rowH < float32(tok.RowHeight) {
		rowH = float32(tok.RowHeight)
	}

	rowBase := []s.Attr{
		ui.Animate(&ui.Transition{
			Animation: theme.MotionInstant,
			Colors:    true,
		}),
		s.Width(s.Fill),
		s.MinWidth(0),
		s.MinHeight(rowH),
		s.Padding(padY, padX),
		s.Radius(tok.InnerPanelRadius(tok.Spacing4)),
		s.Justify(s.Start),
		s.Align(s.Center),
		s.Background(s.Transparent),
		s.FocusVisible(s.BorderWidth(2), s.BorderColor(tok.BorderFocused)),
		s.Disabled(s.Opacity(0.5)),
	}
	if !opts.Disabled {
		rowBase = append(rowBase,
			s.Hover(s.Background(tok.GhostHover)),
			s.Pressed(s.Background(tok.GhostActive)),
		)
	}

	rowBtn := ui.ButtonBase().
		Key(key).
		Role(ui.RoleListItem).
		Selected(isSelected).
		Disabled(opts.Disabled).
		OnHover(func(in bool) { hovered.Set(in) }).
		BaseStyle(rowBase...).
		Style(s.When(isSelected, s.Background(tok.GhostSelected)))
	theme.ApplyTactilePress(rowBtn)

	if opts.Label != "" {
		rowBtn.Label(opts.Label)
	} else if opts.Title != "" {
		rowBtn.Label(opts.Title)
	}
	if !opts.Disabled && opts.OnClick != nil {
		rowBtn.OnClick(opts.OnClick)
	}

	indentPx := float32(opts.IndentLevel) * float32(tok.Spacing12)
	rowBtn.Children(func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Padding(0, 0, 0, indentPx),
			s.Gap(float32(tok.Spacing12)),
		).Children(func() {
			if opts.StartSlot != nil {
				ui.Row().Style(s.NoShrink(true), s.Align(s.Center)).Children(opts.StartSlot)
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				titleColor := func() s.Color {
					if opts.Disabled {
						return tok.TextDisabled
					}
					return tok.Text
				}
				titleWeight := func() s.Weight {
					if isSelected() {
						return s.Semibold
					}
					return s.Medium
				}
				ui.Text(opts.Title).Style(
					s.FontSize(float32(tok.TextData)),
					s.FontWeight(titleWeight),
					s.TextColor(titleColor),
					s.SingleLine(true),
					s.Ellipsis("…"),
				)
				if opts.Subtitle != "" {
					ui.Text(opts.Subtitle).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.TextColor(tok.TextMuted),
						s.SingleLine(true),
						s.Ellipsis("…"),
					)
				}
			})

			switch {
			case opts.HoverEndSlot != nil && opts.EndSlot != nil:
				ui.Show(func() bool { return hovered.Get() && !opts.Disabled }, func() {
					ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(opts.HoverEndSlot)
				}, func() {
					ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(opts.EndSlot)
				})
			case opts.HoverEndSlot != nil:
				ui.Show(func() bool { return hovered.Get() && !opts.Disabled }, func() {
					ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(opts.HoverEndSlot)
				})
			case opts.EndSlot != nil:
				ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(opts.EndSlot)
			}
		})
	})

	return rowBtn
}
