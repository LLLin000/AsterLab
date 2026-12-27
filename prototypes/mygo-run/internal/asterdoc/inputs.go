package asterdoc

import (
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
)

func freshFocusSignal(v *View) *ui.Signal[string] {
	sig := ui.NewSignal(v.FocusedTableCell)
	ui.Watch(sig.Get, func(next, prev string) {
		if next != prev {
			v.FocusedTableCell = next
		}
	})
	return sig
}

// BorderlessTextInput builds a clean Notion/Obsidian-style inline text input on raw
// ui.TextInputBase: transparent and borderless at rest, with only a subtle animated
// surface wash on hover or focus so documents never look like boxed XP forms.
func BorderlessTextInput(tok theme.Tokens, value *string, fontSize float32, bold bool, placeholder string) *ui.TextInputElement {
	initial := ""
	if value != nil {
		initial = *value
	}
	sig := ui.NewSignal(initial)
	if value != nil {
		ui.Effect(func() {
			*value = sig.Get()
		})
	}
	attrs := []s.Attr{
		s.Width(s.Fill),
		s.FontSize(fontSize),
		s.TextColor(tok.Text),
		s.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing4)),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(s.Transparent),
		s.Hover(s.Background(tok.Text.Alpha(0.04))),
		s.Focused(s.Background(tok.Accent.Alpha(0.07))),
		ui.Animate(&ui.Transition{Animation: theme.MotionMicroFade, Colors: true}),
	}
	if bold {
		attrs = append(attrs, s.FontWeight(s.Bold))
	}
	ti := ui.TextInputBase(sig).Placeholder(placeholder)
	ti.Style(attrs...)
	return ti
}

// StyleSelectQuiet transforms a standard bordered ui.SelectBase trigger into an
// unboxed inline property chip whose surface tint appears smoothly on hover/focus.
func StyleSelectQuiet[T comparable](tok theme.Tokens, sel *ui.SelectParts[T]) {
	if sel == nil {
		return
	}
	sel.Trigger.Style(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Start),
		s.AlignSelf(s.Center),
		s.Gap(float32(tok.Spacing4)),
		s.Cursor(s.CursorPointer),
		s.NoShrink(true),
		s.Background(s.Transparent),
		s.BorderWidth(0),
		s.Radius(float32(tok.ControlRadius)),
		s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
		s.Hover(s.Background(tok.Text.Alpha(0.045))),
		s.Focused(s.Background(tok.Text.Alpha(0.045))),
		s.Pressed(s.Background(tok.Text.Alpha(0.08))),
		ui.Animate(&ui.Transition{Animation: theme.MotionMicroFade, Colors: true}),
	)
}

// renderSelectChevron renders a compact rotating chevron affordance inside a
// quiet ui.SelectBase trigger.
func renderSelectChevron[T comparable](tok theme.Tokens, sel *ui.SelectParts[T]) {
	attrs := []s.Attr{
		s.Width(float32(tok.IconSm)),
		s.Height(float32(tok.IconSm)),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
		ui.Animate(&ui.Transition{Animation: theme.MotionSnappy, Pose: true}),
	}
	if sel != nil {
		attrs = append(attrs, s.When(sel.Open, s.Rotate(180)))
	}
	ui.Box().Style(attrs...).Children(func() {
		ui.Icon(lucide.ChevronDown()).Style(
			s.Width(float32(tok.Spacing12)),
			s.Height(float32(tok.Spacing12)),
			s.TextColor(tok.TextMuted),
		)
	})
}

// StyleSelectPopupPanel styles a ui.SelectBase popup panel with an opaque
// elevated surface, crisp border, shadow, PanelRadius, and 4px-grid padding.
func StyleSelectPopupPanel(tok theme.Tokens, panel ui.Element) {
	if !panel.Valid() {
		return
	}
	kit.ApplyElevation(panel, tok, kit.ElevationFloating)
	panel.Style(
		s.Background(tok.Surface),
		s.BorderWidth(1),
		s.BorderColor(tok.Border),
		s.Radius(float32(tok.PanelRadius)),
		s.Padding(float32(tok.Spacing4)),
		s.Gap(float32(tok.Spacing4)*0.5),
		s.MinWidth(float32(tok.Spacing48)*2.5),
	)
}

// StyleSelectOptionItem styles an individual ui.SelectBase option item with
// concentric inner radius, 4px-grid padding, hover highlight, and selected state.
func StyleSelectOptionItem(tok theme.Tokens, item ui.Element, selected bool) {
	if !item.Valid() {
		return
	}
	attrs := []s.Attr{
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Width(s.Fill),
		s.Cursor(s.CursorPointer),
		s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
		s.Radius(tok.InnerPanelRadius(tok.Spacing4)),
		s.FontSize(float32(tok.TextData)),
		s.TextColor(tok.Text),
		s.Gap(float32(tok.Spacing8)),
		s.Hover(s.Background(tok.GhostHover)),
		s.Focused(s.Background(tok.GhostHover)),
		s.Pressed(s.Background(tok.ElementActive)),
		s.Checked(s.Background(tok.SelectedRow), s.FontWeight(s.Medium)),
	}
	if selected {
		attrs = append(attrs, s.Background(tok.SelectedRow), s.FontWeight(s.Medium))
	}
	item.Style(attrs...)
}

func compactIconButton(icon *ui.SVG, label string, variant ...components.ButtonVariant) ui.Element {
	v := components.ButtonGhost
	if len(variant) > 0 {
		v = variant[0]
	}
	var sz float32 = 24
	if c := ui.Current(); c != nil {
		sz = float32(theme.GetTokens(ui.Untrack(c.Theme)).Spacing24)
	}
	return components.IconButton(icon, label, v).Style(
		s.Width(sz),
		s.Height(sz),
		s.MinHeight(sz),
		s.Padding(0),
	)
}

func renderInlineTable(tok theme.Tokens, cols []ui.TableColumn, rowCount int, renderCell func(row, col int)) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(tok.Surface),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Radius(float32(tok.PanelRadius)),
	).Dividers(s.Rule{Width: 1, Color: tok.BorderSubtle}).Children(func() {
		// Header row
		ui.Row().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			for _, col := range cols {
				align := s.Start
				if col.Align == s.End {
					align = s.End
				} else if col.Align == s.Center {
					align = s.Center
				}
				cellAttrs := []s.Attr{s.Align(align)}
				if col.Width > 0 {
					cellAttrs = append(cellAttrs, s.Width(col.Width), s.NoShrink(true))
				} else {
					cellAttrs = append(cellAttrs, s.Grow(1), s.MinWidth(col.MinWidth))
				}
				ui.Row().Style(cellAttrs...).Children(func() {
					ui.Text(col.Title).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontWeight(s.Semibold),
						s.TextColor(tok.TextMuted),
						s.SingleLine(true),
					)
				})
			}
		})
		for r := 0; r < rowCount; r++ {
			r := r
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				s.Gap(float32(tok.Spacing8)),
			).Children(func() {
				for cIdx, col := range cols {
					cIdx := cIdx
					align := s.Start
					if col.Align == s.End {
						align = s.End
					} else if col.Align == s.Center {
						align = s.Center
					}
					cellAttrs := []s.Attr{s.Align(align)}
					if col.Width > 0 {
						cellAttrs = append(cellAttrs, s.Width(col.Width), s.NoShrink(true))
					} else {
						cellAttrs = append(cellAttrs, s.Grow(1), s.MinWidth(col.MinWidth))
					}
					ui.Row().Style(cellAttrs...).Children(func() {
						renderCell(r, cIdx)
					})
				}
			})
		}
	})
}

func boolSignalFromPtr(v *View, key string, ptr *bool) *ui.Signal[bool] {
	if v != nil {
		_, pool := v.ensureUI()
		return pool.Bool(key, ptr)
	}
	val := false
	if ptr != nil {
		val = *ptr
	}
	sig := ui.NewSignal(val)
	if ptr != nil {
		ui.Effect(func() {
			*ptr = sig.Get()
		})
	}
	return sig
}

func stringSignalFromPtr(v *View, key string, ptr *string) *ui.Signal[string] {
	if v != nil {
		_, pool := v.ensureUI()
		return pool.String(key, ptr)
	}
	val := ""
	if ptr != nil {
		val = *ptr
	}
	sig := ui.NewSignal(val)
	if ptr != nil {
		ui.Effect(func() {
			*ptr = sig.Get()
		})
	}
	return sig
}

func floatSignalFromPtr(v *View, key string, ptr *float64) *ui.Signal[float64] {
	if v != nil {
		_, pool := v.ensureUI()
		return pool.Float(key, ptr)
	}
	val := 0.0
	if ptr != nil {
		val = *ptr
	}
	sig := ui.NewSignal(val)
	if ptr != nil {
		ui.Effect(func() {
			*ptr = sig.Get()
		})
	}
	return sig
}
