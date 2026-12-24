package asterdoc

import (
	"strings"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
	box := ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(float32(tok.Spacing12)))
	if isTopLevel {
		box.Style(style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Overflow(style.Clip))
		kit.ApplyElevation(box, tok, kit.ElevationCard)
	} else {
		box.Style(style.Padding(float32(tok.Spacing4), 0))
	}
	box.Group()
	box.Children(func() {
		if title != "" || metaText != "" || icon != nil || extraRight != nil {
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Row().Style(style.Grow(1), style.MinWidth(120), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						if icon != nil {
							ui.Icon(icon).Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.TextColor(tok.TextMuted), style.NoShrink(true))
						}
						if title != "" {
							ui.Row().Style(style.Grow(1), style.MinWidth(96), style.Align(style.Center)).Children(func() {
								renderInlineEditableTitleGroupHover(v, moduleID, title, editableTitle)
							})
						}
					})
					if metaText != "" || extraRight != nil {
						ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4)), style.MinWidth(0)).Children(func() {
							if metaText != "" {
								ui.Text(metaText).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true)).ContentTransition(theme.NumericRoll(false))
							}
							if extraRight != nil {
								extraRight()
							}
						})
					}
				})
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
	ui.Column().Style(style.Width(style.Fill), style.Radius(float32(tok.ControlRadius)), style.Overflow(style.Clip), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border.Alpha(0.7)), style.Gap(float32(tok.Spacing8)), style.Padding(float32(tok.Spacing12))).Children(func() {
		if title != "" || badgeText != "" || icon != nil {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				if icon != nil {
					ui.Icon(icon).Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.TextColor(tok.TextMuted))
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
					inlineBadge(badgeText)
				}
			})
		}
		content()
	})
}

func renderInlineEditableTitle(v *View, moduleID, title string, editable bool) {
	renderInlineEditableTitleHover(v, moduleID, title, editable, true)
}

func renderInlineEditableTitleGroupHover(v *View, moduleID, title string, editable bool) {
	renderInlineEditableTitleHover(v, moduleID, title, editable, false)
}

func renderInlineEditableTitleHover(v *View, moduleID, title string, editable bool, alwaysReveal bool) {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	displayTitle := FormatDisplayText(title)
	if v == nil || !editable || moduleID == "" {
		ui.Text(displayTitle).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.MinWidth(96), style.SingleLine(true), style.Ellipsis("…")).TooltipTruncated()
		return
	}
	if v.titleEditID == moduleID {
		ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
			titleSig := ui.NewSignal(v.titleEditBuf)
			ui.Effect(func() { v.titleEditBuf = titleSig.Get() })
			ui.Box().Style(style.Width(float32(tok.Spacing48) * 4)).Children(func() {
				tb := components.TextBox(titleSig, components.TextBoxOptions{Placeholder: "模块标题"})
				tb.OnTextKey(func(k ui.TextKey) bool {
					if k.Key == ui.KeyEnter && k.Mods == 0 {
						next := strings.TrimSpace(titleSig.Peek())
						if next != "" && next != title {
							v.emitAnyModuleEdit(moduleID, map[string]any{"title": next})
						}
						v.titleEditID = ""
						v.invalidate()
						return true
					}
					return false
				})
			})
			components.Button("确定", components.ButtonSecondary).OnClick(func() {
				next := strings.TrimSpace(titleSig.Peek())
				if next != "" && next != title {
					v.emitAnyModuleEdit(moduleID, map[string]any{"title": next})
				}
				v.titleEditID = ""
				v.invalidate()
			})
			compactIconButton(lucide.X(), "取消改名", components.ButtonGhost).OnClick(func() {
				v.titleEditID = ""
				v.invalidate()
			})
		})
		return
	}
	ui.Row().Style(style.MinWidth(96), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Text(displayTitle).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0)).TooltipTruncated()
		penAttrs := []style.Attr{
			style.NoShrink(true),
			ui.Animate(&ui.Transition{Animation: theme.MotionMicroFade, Opacity: true}),
		}
		if alwaysReveal || v.MobileCompact {
			penAttrs = append(penAttrs, style.Opacity(1))
		} else {
			penAttrs = append(penAttrs,
				style.Opacity(0),
				style.GroupHover(style.Opacity(1)),
				style.GroupFocusWithin(style.Opacity(1)),
			)
		}
		penWrap := ui.Box().Key("title-pen:" + moduleID).Style(penAttrs...)
		penWrap.Children(func() {
			editBtn := compactIconButton(lucide.Pencil(), "修改标题", components.ButtonGhost)
			components.Tooltip(editBtn, "自定义模块标题")
			editBtn.OnClick(func() {
				v.titleEditID = moduleID
				v.titleEditBuf = title
				v.invalidate()
			})
		})
	})
}

// renderCompactEditableTitle renders a subordinate inline title at tok.TextData size
// (for compact rows like timers so they never compete visually with H2/Step headings).
func renderCompactEditableTitle(v *View, moduleID, title string, editable bool) {
	renderCompactEditableTitleGroupHover(v, moduleID, title, editable, false)
}

func renderCompactEditableTitleGroupHover(v *View, moduleID, title string, editable bool, ownGroup bool) {
	c := ui.Current()
	tok := theme.GetTokens(ui.Untrack(c.Theme))
	displayTitle := FormatDisplayText(title)
	if v == nil || !editable || moduleID == "" {
		ui.Text(displayTitle).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…")).TooltipTruncated()
		return
	}
	if v.titleEditID == moduleID {
		ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
			titleSig := ui.NewSignal(v.titleEditBuf)
			ui.Effect(func() { v.titleEditBuf = titleSig.Get() })
			ui.Box().Style(style.Width(float32(tok.Spacing48) * 3.5)).Children(func() {
				tb := components.TextBox(titleSig, components.TextBoxOptions{Placeholder: "计时器名称"})
				tb.OnTextKey(func(k ui.TextKey) bool {
					if k.Key == ui.KeyEnter && k.Mods == 0 {
						next := strings.TrimSpace(titleSig.Peek())
						if next != "" && next != title {
							v.emitAnyModuleEdit(moduleID, map[string]any{"title": next})
						}
						v.titleEditID = ""
						v.invalidate()
						return true
					}
					return false
				})
			})
			components.Button("确定", components.ButtonSecondary).OnClick(func() {
				next := strings.TrimSpace(titleSig.Peek())
				if next != "" && next != title {
					v.emitAnyModuleEdit(moduleID, map[string]any{"title": next})
				}
				v.titleEditID = ""
				v.invalidate()
			})
			compactIconButton(lucide.X(), "取消改名", components.ButtonGhost).OnClick(func() {
				v.titleEditID = ""
				v.invalidate()
			})
		})
		return
	}
	row := ui.Row().Style(style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing4)))
	if ownGroup {
		row.Group()
	}
	row.Children(func() {
		ui.Text(displayTitle).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0)).TooltipTruncated()
		penAttrs := []style.Attr{
			style.NoShrink(true),
			ui.Animate(&ui.Transition{Animation: theme.MotionMicroFade, Opacity: true}),
		}
		if v.MobileCompact {
			penAttrs = append(penAttrs, style.Opacity(1))
		} else {
			penAttrs = append(penAttrs,
				style.Opacity(0),
				style.GroupHover(style.Opacity(1)),
				style.GroupFocusWithin(style.Opacity(1)),
			)
		}
		penWrap := ui.Box().Key("ctitle-pen:" + moduleID).Style(penAttrs...)
		penWrap.Children(func() {
			editBtn := compactIconButton(lucide.Pencil(), "修改标题", components.ButtonGhost)
			components.Tooltip(editBtn, "修改名称")
			editBtn.OnClick(func() {
				v.titleEditID = moduleID
				v.titleEditBuf = title
				v.invalidate()
			})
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
		badgeLabel = "提示"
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

	if v.UnifiedLive {
		proseReadOnly := !editable
		var wrapper ui.Element
		if barColor != nil {
			wrapper = ui.Column().Key("prose-ed:"+moduleID).Style(style.Width(style.Fill), style.Radius(float32(tok.ControlRadius)), style.Background(bgColor), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Gap(float32(tok.Spacing4)))
		} else {
			wrapper = ui.Column().Key("prose-ed:"+moduleID).Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)))
		}
		wrapper.Group()
		renderToneBar := func() {
			if !editable {
				return
			}
			barAttrs := []style.Attr{
				style.Width(style.Fill),
				style.Align(style.Center),
				style.Gap(float32(tok.Spacing4)),
				ui.Animate(&ui.Transition{Animation: theme.MotionMicroFade, Opacity: true}),
			}
			if tone != "plain" || v.MobileCompact {
				barAttrs = append(barAttrs, style.Opacity(1))
			} else {
				barAttrs = append(barAttrs,
					style.Opacity(0),
					style.GroupHover(style.Opacity(1)),
					style.GroupFocusWithin(style.Opacity(1)),
				)
			}
			bar := ui.Row().Key("prose-tone:" + moduleID).Style(barAttrs...)
			bar.Children(func() {
				toneSig := ui.NewSignal(tone)
				sel := ui.SelectBase(toneSig)
				StyleSelectQuiet(tok, sel)
				sel.Trigger.Children(func() {
					ui.Text(func() string { return proseToneLabel(toneSig.Get()) }).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					renderSelectChevron(tok, sel)
				})
				sel.Popup(func(panel ui.Element) {
					StyleSelectPopupPanel(tok, panel)
					curTone := toneSig.Peek()
					for _, opt := range []string{"plain", "note", "tip", "warning"} {
						opt := opt
						item := sel.Item(opt)
						StyleSelectOptionItem(tok, item, curTone == opt)
						item.Children(func() {
							ui.Text(proseToneLabel(opt)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
						})
					}
				})
				ui.Watch(toneSig.Get, func(next, _ string) {
					if next != tone {
						v.emitAnyModuleEdit(moduleID, map[string]any{"tone": next})
					}
				})
			})
		}
		proseDocOffset := 0
		if v.Doc != nil {
			if mod := findModuleByID(v.Doc, moduleID); mod != nil {
				proseDocOffset = mod.Start
			} else if v.StepID != "" {
				if sm := findModuleByID(v.Doc, v.StepID); sm != nil {
					proseDocOffset = sm.Start
					if moduleID != "" {
						if rel := strings.Index(sm.Body, moduleID); rel >= 0 {
							proseDocOffset = sm.Start + rel
						}
					}
				}
			}
		}
		renderBody := func() {
			v.renderLiveMarkdownSegment(
				"step-prose:"+moduleID,
				body,
				proseDocOffset,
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
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Icon(icon).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(*barColor), style.NoShrink(true), style.Padding(float32(tok.Spacing4)*0.5, 0, 0, 0))
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
						renderToneBar()
						renderBody()
					})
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

	if editable {
		moduleCardFrame(v, icon, firstNonEmpty(title, "文本 / 注意事项"), badgeLabel, barColor, func() {
			titleBuf := v.ensureWidgetDraft("prose:"+moduleID+":title", title)
			bodyBuf := v.ensureWidgetDraft("prose:"+moduleID+":body", body)
			titleSig := stringSignalFromPtr(v, "prose:"+moduleID+":title", titleBuf)
			bodySig := stringSignalFromPtr(v, "prose:"+moduleID+":body", bodyBuf)
			toneSig := ui.NewSignal(tone)
			ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
				ui.Box().Style(style.Width(style.Fill)).Children(func() {
					components.TextBox(titleSig, components.TextBoxOptions{Placeholder: "标题（可选）"})
				})
				sel := ui.SelectBase(toneSig)
				StyleSelectQuiet(tok, sel)
				sel.Trigger.Children(func() {
					ui.Text(func() string { return proseToneLabel(toneSig.Get()) }).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
					renderSelectChevron(tok, sel)
				})
				sel.Popup(func(panel ui.Element) {
					StyleSelectPopupPanel(tok, panel)
					curTone := toneSig.Peek()
					for _, opt := range []string{"plain", "note", "tip", "warning"} {
						opt := opt
						item := sel.Item(opt)
						StyleSelectOptionItem(tok, item, curTone == opt)
						item.Children(func() {
							ui.Text(proseToneLabel(opt)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
						})
					}
				})
				ui.Watch(toneSig.Get, func(next, _ string) {
					if next != tone {
						v.emitAnyModuleEdit(moduleID, map[string]any{"tone": next})
					}
				})
			})
			components.TextArea(bodySig).
				Placeholder("输入操作说明、注意事项或 SOP 片段…").Lines(3, 8)
			ui.Show(func() bool {
				b := bodySig.Get()
				tVal := titleSig.Get()
				return strings.TrimSpace(b) != "" && (b != body || tVal != title)
			}, func() {
				components.Button("应用文本", components.ButtonSecondary).OnClick(func() {
					props := map[string]any{"body": bodySig.Peek()}
					if strings.TrimSpace(titleSig.Peek()) != "" {
						props["title"] = strings.TrimSpace(titleSig.Peek())
					}
					v.emitAnyModuleEdit(moduleID, props)
				})
			})
		})
		return
	}

	ui.Column().Style(style.Width(style.Fill), style.Radius(float32(tok.ControlRadius)), style.Background(bgColor), style.Gap(float32(tok.Spacing4)), style.Padding(float32(tok.Spacing12))).Children(func() {
		if title != "" || tone != "plain" {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				iconCol := tok.TextMuted
				if barColor != nil {
					iconCol = *barColor
				}
				ui.Icon(icon).Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.TextColor(iconCol))
				if title != "" {
					ui.Text(title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
				} else {
					ui.Text(badgeLabel).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(iconCol))
				}
				ui.Spacer()
				if tone != "plain" {
					toneBadge(tone, badgeLabel)
				}
			})
		}
		for _, para := range strings.Split(body, "\n") {
			line := strings.TrimSpace(para)
			if line == "" {
				continue
			}
			if strings.HasPrefix(line, "- ") {
				line = "• " + strings.TrimSpace(strings.TrimPrefix(line, "- "))
			}
			ui.Text(line).Style(style.FontSize(float32(tok.TextProse)), style.TextColor(tok.Text))
		}
	})
}

func (v *View) openSlashMenuForBlock(anchor ui.Element, moduleID string) {
	_, pool := v.ensureUI()
	b := v.ensureWidgetBool("slash-menu-step:" + v.StepID + ":" + moduleID)
	sig := pool.Bool("slash-menu-step:"+v.StepID+":"+moduleID, b)
	sig.Set(true)
	v.invalidate()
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
		return "提示"
	case "warning":
		return "关键警示"
	default:
		return "普通段落"
	}
}

func toneBadge(tone, label string) {
	tok := theme.GetTokens(ui.Current().Theme())
	glyphState := geo.StatusDraft
	bg := tok.Elevated
	fg := tok.TextMuted
	switch tone {
	case "warning":
		glyphState = geo.StatusBlocked
		bg = tok.WarningBg
		fg = tok.WarningText
	case "tip":
		glyphState = geo.StatusActive
		bg = tok.AccentSoftBg
		fg = tok.Accent
	case "note":
		glyphState = geo.StatusPlanned
		bg = tok.Elevated
		fg = tok.TextMuted
	}
	opts := []geo.StatusOption{geo.WithStatusSize(12), geo.WithStatusLabel(label)}
	if glyphState == geo.StatusActive {
		opts = append(opts, geo.WithStatusProgress(1.0))
	}
	ui.Row().Style(
		style.Height(float32(tok.Spacing24)),
		style.Padding(0, float32(tok.Spacing8)),
		style.Radius(float32(tok.ControlRadius)),
		style.Background(bg),
		style.Align(style.Center),
		style.AlignSelf(style.Center),
		style.Gap(float32(tok.Spacing4)),
		style.NoShrink(true),
	).Children(func() {
		geo.StatusGlyph(tok.Tokens, glyphState, opts...)
		ui.Text(label).Style(
			style.FontSize(float32(tok.TextMeta)),
			style.FontWeight(style.Medium),
			style.TextColor(fg),
			style.SingleLine(true),
		)
	})
}

func firstNonEmpty(values ...string) string {
	for _, s := range values {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

// inlineBadge wraps components.Badge with AlignSelf(style.Center) and ControlRadius
// so inline badges inside horizontally-centered chip strips, headers, and action bars
// never float to the top edge or introduce pill bloat.
func inlineBadge(text string, variants ...components.BadgeVariant) ui.Element {
	tok := theme.GetTokens(ui.Current().Theme())
	return components.Badge(text, variants...).Style(
		style.AlignSelf(style.Center),
		style.Radius(float32(tok.ControlRadius)),
	)
}
