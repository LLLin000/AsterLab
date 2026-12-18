package asterdoc

import (
	"github.com/LLLin000/AsterUI/components"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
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
		s.Background(s.Transparent),
		s.BorderWidth(0),
		s.Justify(s.Start),
		s.AlignSelf(s.Start),
		s.Radius(float32(tok.ControlRadius)),
		s.Padding(float32(tok.Spacing4), float32(tok.Spacing20)+float32(tok.Spacing4)*0.5, float32(tok.Spacing4), float32(tok.Spacing4)*1.5),
		s.Hover(s.Background(tok.Text.Alpha(0.045))),
		s.Focused(s.Background(tok.Text.Alpha(0.045))),
		s.Pressed(s.Background(tok.Text.Alpha(0.08))),
		ui.Animate(&ui.Transition{Animation: theme.MotionMicroFade, Colors: true}),
	)
}

func compactIconButton(icon *ui.SVG, label string, variant ...components.ButtonVariant) ui.Element {
	v := components.ButtonGhost
	if len(variant) > 0 {
		v = variant[0]
	}
	var sz float32 = 24
	if c := ui.Current(); c != nil {
		sz = float32(theme.GetTokens(c.Theme()).Spacing24)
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
