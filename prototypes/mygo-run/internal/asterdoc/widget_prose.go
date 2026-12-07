package asterdoc

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
)

// renderUnifiedModuleShell enforces one consistent visual anatomy across all structured
// scientific modules (group_table, plate, param_table, data_table, calculator, embed_card, etc.):
//   - Top-level (v.StepID == ""): elevated paper card (Surface + 1px Border + PanelRadius + 12/16px padding)
//     so structured scientific blocks are unmistakably distinguished from plain Markdown prose.
//   - Nested inside a Step card (v.StepID != ""): clean hairline section without nested box cages.
//   - Unified Header Row: [16px Accent Icon] [Editable Title] [Spacer] [Right Meta (tnum)] [Extra Actions]
//     followed by a 1px hairline divider and consistent Spacing12 body rhythm.
func renderUnifiedModuleShell(
	v *View,

	icon *ui.SVG,
	moduleID string,
	title string,
	metaText string,
	editableTitle bool,
	extraRight func(),
	content func(),
) {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	isTopLevel := v == nil || v.StepID == ""
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing12)))
	if v != nil && v.inPairedRow && isTopLevel {
		// TODO(mygo 1.0): .FillHeight is an attribute now: put s.FillHeight(…) in the element's Style, given a signal or a function of the state
		box.FillHeight()
	}
	if isTopLevel {
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		box.Padding(float32(tok.Spacing12), float32(tok.Spacing16))
		kit.ApplyElevation(box, tok, kit.ElevationCard)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if box.Hovered() {
			// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
			box.Border(1, box.AnimateColor("mcbd", tok.Border, theme.MotionInstant))
		}
	} else {
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		box.Padding(float32(tok.Spacing4), 0)
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	cardHover := box.Hovered() || (v != nil && v.MobileCompact)
	box.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if title != "" || metaText != "" || icon != nil || extraRight != nil {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					if icon != nil {
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(icon).Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(style.TextColor(tok.TextMuted), style.NoShrink(true))
					}
					if title != "" {
						ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center)).Children(func() {
							renderInlineEditableTitleHover(v, moduleID, title, editableTitle, cardHover)
						})
					} else {
						ui.Spacer()
					}
					if metaText != "" {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(metaText).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true)).ContentTransition(theme.NumericRoll(false))
					}
					if extraRight != nil {
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							extraRight()
						})
					}
				})
				// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
			})
		}
		content()
	})
}

func moduleCardFrame(v *View, icon *ui.SVG, title, badgeText string, accentBar *style.Color, content func()) {
	c := ui.Current()
	t := c.Theme()
	tok := theme.GetTokens(t)
	editableTitle := v != nil && v.Mode == ModeDesign && !v.ReadOnly && v.Can(PermDocumentEdit) && v.currentModuleID != ""
	if v != nil && v.UnifiedLive {
		modID := ""
		if v != nil {
			modID = v.currentModuleID
		}
		renderUnifiedModuleShell(v, icon, modID, title, badgeText, editableTitle, nil, content)
		return
	}
	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Border.Alpha(0.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border.Alpha(0.7))).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if accentBar != nil {
			// TODO(mygo 1.0): .Width(t.Space(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(*accentBar) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(t.Space(0.75)), style.Height(style.Fill), style.Background(*accentBar))
		}
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Padding(float32(tok.Spacing12))).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if title != "" || badgeText != "" || icon != nil {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					if icon != nil {
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(icon).Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(style.TextColor(tok.TextMuted))
					}
					if title != "" {
						modID := ""
						if v != nil {
							modID = v.currentModuleID
						}
						renderInlineEditableTitle(v, modID, title, editableTitle)
					}
					ui.Spacer()
					if badgeText != "" {
						components.Badge(badgeText)
					}
				})
			}
			content()
		})
	})
}

func renderInlineEditableTitle(v *View, moduleID, title string, editable bool) {
	renderInlineEditableTitleHover(v, moduleID, title, editable, true)
}

func renderInlineEditableTitleHover(v *View, moduleID, title string, editable bool, revealPencil bool) {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	displayTitle := FormatDisplayText(title)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if v == nil || !editable || moduleID == "" {
		// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(displayTitle).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if v.titleEditID == moduleID {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
			// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(float32(tok.Spacing48) * 4)).Children(func() {
				tb := components.TextBox(&v.titleEditBuf, components.TextBoxOptions{}).Placeholder("模块标题")
				tb.OnTextKey(func(k ui.TextKey) bool {
					if k.Key == ui.KeyEnter && k.Mods == 0 {
						next := strings.TrimSpace(v.titleEditBuf)
						if next != "" && next != title {
							v.emitAnyModuleEdit(moduleID, map[string]any{"title": next})
						}
						v.titleEditID = ""
						return true
					}
					return false
				})
			})
			if components.Button("确定", components.ButtonSecondary).Clicked() {
				next := strings.TrimSpace(v.titleEditBuf)
				if next != "" && next != title {
					v.emitAnyModuleEdit(moduleID, map[string]any{"title": next})
				}
				v.titleEditID = ""
			}
			if components.IconButton(lucide.X(), "取消改名", components.IconButtonCompact).Clicked() {
				v.titleEditID = ""
			}
		})
		return
	}
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
		// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(displayTitle).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
		penOp := float32(0)
		if revealPencil {
			penOp = 1
		}
		penWrap := ui.Box().Key("title-pen:" + moduleID).Style(style.NoShrink(true))
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		penWrap.Style(ui.LiveOpacity(penWrap.AnimateTo("tpop", penOp, theme.MotionMicroFade))).Children(func() {
			editBtn := components.IconButton(lucide.Pencil(), "修改标题", components.IconButtonCompact)
			components.Tooltip(editBtn, "自定义模块标题")
			if editBtn.Clicked() {
				v.titleEditID = moduleID
				v.titleEditBuf = title
			}
		})
	})
}

// renderCompactEditableTitle renders a subordinate inline title at tok.TextData size
// (for compact rows like timers so they never compete visually with H2/Step headings).
func renderCompactEditableTitle(v *View, moduleID, title string, editable bool) {
	renderCompactEditableTitleHover(v, moduleID, title, editable, false)
}

func renderCompactEditableTitleHover(v *View, moduleID, title string, editable bool, revealPencil bool) {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	displayTitle := FormatDisplayText(title)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if v == nil || !editable || moduleID == "" {
		// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(displayTitle).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if v.titleEditID == moduleID {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
			// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 3.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(float32(tok.Spacing48) * 3.5)).Children(func() {
				tb := components.TextBox(&v.titleEditBuf, components.TextBoxOptions{}).Placeholder("计时器名称")
				tb.OnTextKey(func(k ui.TextKey) bool {
					if k.Key == ui.KeyEnter && k.Mods == 0 {
						next := strings.TrimSpace(v.titleEditBuf)
						if next != "" && next != title {
							v.emitAnyModuleEdit(moduleID, map[string]any{"title": next})
						}
						v.titleEditID = ""
						return true
					}
					return false
				})
			})
			if components.Button("确定", components.ButtonSecondary).Clicked() {
				next := strings.TrimSpace(v.titleEditBuf)
				if next != "" && next != title {
					v.emitAnyModuleEdit(moduleID, map[string]any{"title": next})
				}
				v.titleEditID = ""
			}
			if components.IconButton(lucide.X(), "取消改名", components.IconButtonCompact).Clicked() {
				v.titleEditID = ""
			}
		})
		return
	}
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Row().Style(style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing4)))
	row.Children(func() {
		// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(displayTitle).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
		penOp := float32(0)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if revealPencil || row.Hovered() || v.MobileCompact {
			penOp = 1
		}
		penWrap := ui.Box().Key("ctitle-pen:" + moduleID).Style(style.NoShrink(true))
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		penWrap.Style(ui.LiveOpacity(penWrap.AnimateTo("ctpop", penOp, theme.MotionMicroFade))).Children(func() {
			editBtn := components.IconButton(lucide.Pencil(), "修改标题", components.IconButtonCompact)
			components.Tooltip(editBtn, "修改名称")
			if editBtn.Clicked() {
				v.titleEditID = moduleID
				v.titleEditBuf = title
			}
		})
	})
}

func (v *View) renderProse(data map[string]any) {
	c := ui.Current()
	t := c.Theme()
	tok := theme.GetTokens(t)
	moduleID := textValue(data, "id")
	title := textValue(data, "title")
	tone := textValue(data, "tone")
	if tone == "" {
		tone = "plain"
	}
	body := textValue(data, "body")
	editable := v.Mode == ModeDesign && !v.ReadOnly && v.Can(PermDocumentEdit)

	var icon *ui.SVG
	var badgeLabel string
	var barColor *style.Color
	bgColor := tok.Surface
	switch tone {
	case "warning":
		icon = lucide.TriangleAlert()
		badgeLabel = "关键警示"
		col := tok.Warning
		barColor = &col
		bgColor = tok.Warning.Alpha(.07)
	case "tip":
		icon = lucide.Lightbulb()
		badgeLabel = "操作提示"
		col := tok.Accent
		barColor = &col
		bgColor = tok.AccentSoftBg
	case "note":
		icon = lucide.Info()
		badgeLabel = "备注"
		col := tok.InfoText
		barColor = &col
		bgColor = tok.Elevated
	default:
		icon = lucide.FileText()
		badgeLabel = "说明"
	}

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if v.UnifiedLive {
		proseReadOnly := !editable
		var wrapper ui.Element
		if barColor != nil {
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(bgColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			wrapper = ui.Row().Key("prose-ed:"+moduleID).Style(style.Width(style.Fill), style.Radius(float32(tok.ControlRadius)), style.Background(bgColor))
		} else {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			wrapper = ui.Column().Key("prose-ed:"+moduleID).Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)))
		}
		hovered := wrapper.Hovered()
		renderToneBar := func() {
			if !editable {
				return
			}
			toneOp := float32(0)
			if hovered || tone != "plain" || v.MobileCompact {
				toneOp = 1
			}
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			bar := ui.Row().Key("prose-tone:"+moduleID).Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4)))
			// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
			if bar.AnimateTo("pt-op", toneOp, theme.MotionMicroFade) > 0.05 {
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				bar.Style(ui.LiveOpacity(bar.AnimateTo("pt-op", toneOp, theme.MotionMicroFade))).Children(func() {
					toneChoice := tone
					sel := components.Select(&toneChoice)
					StyleSelectQuiet(tok, sel)
					sel.Trigger.Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(proseToneLabel(toneChoice)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					})
					sel.Popup(func(panel ui.Element) {
						for _, opt := range []string{"plain", "note", "tip", "warning"} {
							opt := opt
							sel.Item(opt).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(proseToneLabel(opt)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
							})
						}
					})
					if sel.Trigger.Changed() && toneChoice != tone {
						v.emitAnyModuleEdit(moduleID, map[string]any{"tone": toneChoice})
					}
				})
			}
		}
		renderBody := func() {
			v.renderLiveMarkdownSegment(

				"step-prose:"+moduleID,
				body,
				0,
				proseReadOnly,
				!v.ReadOnly,
				"输入操作步骤说明或注意事项（空行首输入 / 插入组件）…",
				v.StepID,
				func(nextBody string) {
					if nextBody != body {
						v.emitAnyModuleEdit(moduleID, map[string]any{"body": nextBody})
					}
				},
			)
		}
		if barColor != nil {
			wrapper.Children(func() {
				// TODO(mygo 1.0): .Width(t.Space(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(*barColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(t.Space(0.75)), style.Height(style.Fill), style.Background(*barColor))
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Padding(float32(tok.Spacing8)), style.Gap(float32(tok.Spacing4))).Children(func() {
					renderToneBar()
					renderBody()
				})
			})
		} else {
			wrapper.Children(func() {
				renderToneBar()
				renderBody()
			})
		}
		return
	}

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if editable {
		moduleCardFrame(v, icon, firstNonEmpty(title, "文本 / 注意事项"), badgeLabel, barColor, func() {
			titleBuf := v.ensureWidgetDraft("prose:"+moduleID+":title", title)
			bodyBuf := v.ensureWidgetDraft("prose:"+moduleID+":body", body)
			toneChoice := tone
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
				ui.Box().Style(style.Width(style.Fill)).Children(func() {
					components.TextBox(titleBuf, components.TextBoxOptions{}).Placeholder("标题（可选）")
				})
				sel := components.Select(&toneChoice)
				sel.Trigger.Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(proseToneLabel(toneChoice)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
				})
				sel.Popup(func(panel ui.Element) {
					for _, opt := range []string{"plain", "note", "tip", "warning"} {
						opt := opt
						sel.Item(opt).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(proseToneLabel(opt)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
						})
					}
				})
				if sel.Trigger.Changed() {
					v.emitAnyModuleEdit(moduleID, map[string]any{"tone": toneChoice})
				}
			})
			components.TextBox(bodyBuf, components.TextBoxOptions{Multiline: true}).
				Placeholder("输入操作说明、注意事项或 SOP 片段…").Lines(3, 8)
			if strings.TrimSpace(*bodyBuf) != "" && (*bodyBuf != body || *titleBuf != title) {
				if components.Button("应用文本", components.ButtonSecondary).Clicked() {
					props := map[string]any{"body": *bodyBuf}
					if strings.TrimSpace(*titleBuf) != "" {
						props["title"] = strings.TrimSpace(*titleBuf)
					}
					v.emitAnyModuleEdit(moduleID, props)
				}
			}
		})
		return
	}

	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(bgColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Radius(float32(tok.PanelRadius)), style.Background(bgColor), style.BorderWidth(1), style.BorderColor(tok.Border)).Children(func() {
		if barColor != nil {
			// TODO(mygo 1.0): .Width(t.Space(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(*barColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(t.Space(0.75)), style.Height(style.Fill), style.Background(*barColor))
		}
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)), style.Padding(float32(tok.Spacing12))).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if title != "" || tone != "plain" {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(icon).Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(style.TextColor(tok.TextMuted))
					if title != "" {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
					} else {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(badgeLabel).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
					}
					ui.Spacer()
					if tone != "plain" {
						toneBadge(tone, badgeLabel)
					}
				})
			}
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, para := range strings.Split(body, "\n") {
				line := strings.TrimSpace(para)
				if line == "" {
					continue
				}
				if strings.HasPrefix(line, "- ") {
					line = "• " + strings.TrimSpace(strings.TrimPrefix(line, "- "))
				}
				// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(line).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text))
			}
		})
	})
}

func (v *View) openSlashMenuForBlock(anchor ui.Element, moduleID string) {
	c := ui.Current()
	// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
	st := ui.Local(c.Root(), "slash-menu-step:"+v.StepID+":"+moduleID, func() bool { return false })
	*st = true
}

func stripStandaloneSlashLine(raw string) (string, bool) {
	if strings.TrimSpace(raw) == "/" {
		return "", true
	}
	lines := strings.Split(raw, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.TrimSpace(lines[i]) == "/" {
			kept := append(lines[:i], lines[i+1:]...)
			return strings.Join(kept, "\n"), true
		}
	}
	return raw, false
}

func proseToneLabel(tone string) string {
	switch tone {
	case "note":
		return "备注"
	case "tip":
		return "操作提示"
	case "warning":
		return "关键警示"
	default:
		return "普通段落"
	}
}

func toneBadge(tone, label string) {
	switch tone {
	case "warning":
		components.Badge(label, components.BadgeOptions{Tone: components.BadgeWarning})
	case "tip":
		components.Badge(label, components.BadgeOptions{Tone: components.BadgeAccent})
	default:
		components.Badge(label)
	}
}

func firstNonEmpty(values ...string) string {
	for _, s := range values {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

// inlineBadge wraps components.Badge with AlignSelf(ui.Center) so badges inside
// horizontally-centered chip strips, headers, and action bars never float to the
// top edge (overriding onevra Badge's default AlignSelf(ui.Start)).
func inlineBadge(text string, options ...components.BadgeOptions) ui.Element {
	return components.Badge(text, options...).AlignSelf(style.Center)
}
