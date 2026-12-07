package asterdoc

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/LLLin000/asterui/components"
	"github.com/LLLin000/asterui/icons/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	plateui "asterlab-mygo-prototype/internal/uikit/plate"
)

// renderEmbedCard renders a standalone image embed segment `![[assets/x.png]]{@plate-1:A1 6h fov=1}`
// with: (1) crisp image preview + zoom dialog, (2) interactive relation chips driven by the
// single InlineRelation AST, (3) unified Hover Card showing plate/well group & factors,
// (4) `+ 关联` popover (works in both ModeEdit and ModeLab), and (5) inline source reveal toggle.
func (v *View) renderEmbedCard(seg DocSegment, resolvedBySpan map[int]ResolvedRelation, canEditSource, canEditRelation bool) {
	c := ui.Current()
	if seg.Embed == nil {
		return
	}
	t := c.Theme()
	tok := theme.GetTokens(t)
	dark := t != nil && t.Dark
	emb := *seg.Embed
	cardKey := fmt.Sprintf("embed-%d-%s", seg.Start, emb.Asset)
	srcEditOpen := v.ensureWidgetBool("emb_src:" + cardKey)
	linkPopOpen := v.ensureWidgetBool("emb_link:" + cardKey)

	rr, hasResolved := resolvedBySpan[emb.SpanStart]
	if !hasResolved {
		rr = ResolvedRelation{InlineRelation: emb, SourceKind: "inline"}
	}

	// If user toggled raw inline syntax edit on this embed line, show single-line LiveMarkdownEditor
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if *srcEditOpen && canEditSource {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("emb-raw-wrap:"+cardKey).Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
			v.renderLiveMarkdownSegment("emb-raw:"+cardKey, strings.TrimRight(seg.Text, "\r\n"), seg.Start, false, false, "![[./assets/image.png]]{@plate-1:A1}", "", func(nextLine string) {
				if v.Doc == nil || v.OnChange == nil {
					return
				}
				suffix := ""
				if strings.HasSuffix(seg.Text, "\n") {
					suffix = "\n"
				}
				if nextSrc, err := ReplaceByteRange(v.Doc.Source, seg.Start, seg.End, nextLine+suffix); err == nil {
					v.OnChange(nextSrc)
				}
			})
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
				components.Button("完成编辑", components.ButtonGhost).OnClick(func() {
					*srcEditOpen = false
					v.invalidate()
				})
			})
		})
		return
	}

	idxMap := plateGroupPaletteMap(v.Doc, nil)
	metaSummary := "普通插图"
	if len(rr.Contexts) > 0 {
		metaSummary = fmt.Sprintf("已关联 %d 处对象", len(rr.Contexts))
	}
	card := ui.Column().Key("emb-card:"+cardKey).Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), s.Gap(float32(tok.Spacing12)))
	kit.ApplyElevation(card, tok, kit.ElevationCard)

	cardHover := ui.NewSignal(false)
	card.OnHover(cardHover.Set)
	openFig := v.figureOpen && v.ExpandedFigureID == cardKey
	openLightbox := func() {
		v.ExpandedFigureID = cardKey
		v.FigureZoom = 1
		v.figureOpen = true
		v.invalidate()
	}
	card.Children(func() {
		// Unified Module Header Row (matches group_table / plate / param_table)
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Icon(lucide.Image()).Style(s.Width(float32(tok.Spacing16)), s.Height(float32(tok.Spacing16)), s.TextColor(tok.Accent), s.NoShrink(true))
				hdrTitle := formatFigureDisplayName(v, firstNonEmpty(emb.Label, filepath.Base(emb.Asset)))
				ui.Text(hdrTitle).
					Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
				ui.Text(metaSummary).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"), s.SingleLine(true), s.NoShrink(true)).ContentTransition(theme.NumericRoll(false))
				if canEditSource {
					ui.Show(func() bool { return cardHover.Get() || v.MobileCompact }, func() {
						compactIconButton(lucide.Code(), "编辑行内关联语法", components.ButtonGhost).Key("emb-src-btn:" + cardKey).OnClick(func() {
							*srcEditOpen = true
							v.invalidate()
						})
					})
				}
				compactIconButton(lucide.Maximize2(), "放大查看", components.ButtonGhost).Key("emb-zoom-btn:" + cardKey).OnClick(openLightbox)
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
		})

		// 1. Image canvas (reuses unified async figure loader & darkroom hero transition)
		maxH := float32(260)
		if wInt, err := strconv.Atoi(emb.Width); err == nil && wInt >= 80 && wInt <= 600 {
			maxH = float32(wInt) * 0.75
		}
		heroBox := ui.Column().Key("emb-inline-hero:" + cardKey).Style(s.Width(s.Fill))
		if !openFig {
			heroBox.Style(theme.HeroFlyTransition(figureHeroMatch{ID: cardKey}))
		}
		heroBox.Children(func() {
			v.drawFigureCanvasInteractive(cardKey, emb.Asset, "", nil, maxH, 1, openLightbox)
		})

		// 2. Interactive relation chips strip + unified hover card + `+ 关联` editor
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			chipScroll := ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Grow(1), s.MinWidth(0)).Key("emb-rel-scroll:" + cardKey)
			chipScrollSt := ui.NewScrollState()
			chipScroll.TrackScroll(chipScrollSt)
			theme.ApplyEdgeFadeX(chipScroll, tok, chipScrollSt.X() > 2, chipScrollSt.MaxX() > 2 && chipScrollSt.X() < chipScrollSt.MaxX()-2)
			chipScroll.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					if len(rr.Contexts) > 0 {
						for ci, tc := range rr.Contexts {
							ci, tc := ci, tc
							chipKey := fmt.Sprintf("emb-chip:%s:%d", cardKey, ci)
							chipHoverOpen := boolSignalFromPtr(v, "emb_hov:"+chipKey, v.ensureWidgetBool("emb_hov:"+chipKey))
							lbl := firstNonEmpty(tc.ObjectTitle, tc.ObjectID)
							if tc.SubTarget != "" {
								lbl = firstNonEmpty(tc.ObjectTitle, tc.ObjectID) + " · " + tc.SubTarget
							}
							if tc.GroupName != "" {
								lbl += " (" + tc.GroupName + ")"
							}
							bg := tok.AccentSoftBg
							fg := tok.Accent
							bd := tok.Accent.Alpha(0.35)
							if !tc.Valid {
								bg = tok.Warning.Alpha(0.14)
								fg = tok.Warning
								bd = tok.Warning.Alpha(0.55)
								lbl = "⚠ " + lbl
							}
							chip := ui.ButtonBase().Key(chipKey).
								Style(s.Height(float32(tok.Spacing24)), s.Padding(0, float32(tok.Spacing8)), s.Align(s.Center), s.AlignSelf(s.Center), s.Radius(float32(tok.ControlRadius)), s.Background(bg), s.BorderWidth(1), s.BorderColor(bd)).Label(lbl)
							chip.Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
									if tc.GroupID != "" && tc.Valid {
										ui.Box().
											Style(s.Width(float32(tok.Spacing8)), s.Height(float32(tok.Spacing8)), s.Radius(float32(tok.PillRadius)), s.Background(plateui.GroupColorIndexed(tc.GroupID, idxMap, dark)))
									}
									ui.Text(lbl).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.FontFeatures("tnum"), s.TextColor(fg), s.SingleLine(true))
								})
							})
							chip.OnClick(func() {
								if tc.Valid {
									v.focusRelationTarget(tc.ObjectID, tc.SubTarget)
								}
								chipHoverOpen.Set(!chipHoverOpen.Peek())
							})
							components.Popover(chip, chipHoverOpen, func(panel ui.Element) {
								panel.Key("emb-hov-pop:" + chipKey).Style(s.Padding(float32(tok.Spacing12))).Children(func() {
									v.renderRelationHoverContent(tok, rr)
								})
							})
						}
					} else if !emb.HasRelation() {
						ui.Text("普通插图（未建立科学关联）").
							Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.AlignSelf(s.Center), s.SingleLine(true))
					}

					if emb.Timepoint != "" {
						inlineBadge(emb.Timepoint).Style(s.FontFeatures("tnum"))
					}
					if emb.FOV > 0 {
						inlineBadge(fmt.Sprintf("FOV %d", emb.FOV)).Style(s.FontFeatures("tnum"))
					}
					if emb.Role != "" {
						inlineBadge(relationRoleLabel(emb.Role))
					}
				})
			})

			if canEditRelation {
				linkBtn := ui.ButtonBase().Key("emb-link-btn:"+cardKey).
					Style(s.Height(float32(tok.Spacing24)), s.Padding(0, float32(tok.Spacing8)), s.Align(s.Center), s.AlignSelf(s.Center), s.Radius(float32(tok.ControlRadius)), s.NoShrink(true), s.Hover(s.Background(tok.Text.Alpha(0.05)))).
					Label("+ 关联")
				linkBtn.Children(func() {
					ui.Text("+ 关联").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted), s.SingleLine(true))
				})
				linkSig := boolSignalFromPtr(v, "emb_link:"+cardKey, linkPopOpen)
				linkBtn.OnClick(func() {
					linkSig.Set(!linkSig.Peek())
				})
				v.renderRelationEditorPopover(tok, cardKey, linkBtn, linkSig, emb)
			}
		})
	})

	// Unified Darkroom Lightbox
	var extraActions []kit.DarkroomLightboxAction
	if len(rr.Contexts) > 0 && rr.Contexts[0].Valid {
		target := rr.Contexts[0]
		extraActions = append(extraActions, kit.DarkroomLightboxAction{
			ID:    "focus-relation",
			Label: "定位对象",
			Icon:  lucide.Crosshair(),
			OnClick: func() {
				v.figureOpen = false
				v.focusRelationTarget(target.ObjectID, target.SubTarget)
			},
		})
	}
	v.renderDarkroomFigureLightbox(tok, figureLightboxOptions{
		Key:          "emb-darkroom-lb:" + cardKey,
		ModuleID:     cardKey,
		Title:        formatFigureDisplayName(v, firstNonEmpty(emb.Label, filepath.Base(emb.Asset), "插图预览")),
		Src:          emb.Asset,
		MetaSummary:  v.buildEmbedMetaSummary(emb, rr),
		Caption:      emb.Note,
		HeroMatchKey: figureHeroMatch{ID: cardKey},
		ExtraActions: extraActions,
	})
}

func (v *View) buildEmbedMetaSummary(emb InlineRelation, rr ResolvedRelation) string {
	var parts []string
	if len(rr.Contexts) > 0 {
		for _, tc := range rr.Contexts {
			tLbl := firstNonEmpty(tc.ObjectTitle, tc.ObjectID)
			if tc.SubTarget != "" {
				tLbl += " · " + tc.SubTarget
			}
			if tc.GroupName != "" {
				tLbl += " (" + tc.GroupName + ")"
			}
			parts = append(parts, tLbl)
		}
	} else {
		for _, tg := range emb.Targets {
			tLbl := tg.ObjectID
			if v.Doc != nil {
				for _, m := range v.Doc.Modules {
					if m.ID == tg.ObjectID {
						tLbl = firstNonEmpty(textValue(m.Data, "title"), tg.ObjectID)
						break
					}
				}
			}
			if len(tg.SubTargets) > 0 {
				tLbl += " · " + strings.Join(tg.SubTargets, ", ")
			}
			parts = append(parts, tLbl)
		}
	}
	if emb.Timepoint != "" {
		parts = append(parts, emb.Timepoint)
	}
	if emb.FOV > 0 {
		parts = append(parts, fmt.Sprintf("FOV %d", emb.FOV))
	}
	if emb.Role != "" {
		parts = append(parts, relationRoleLabel(emb.Role))
	}
	if len(parts) == 0 {
		if base := filepath.Base(strings.TrimSpace(emb.Asset)); base != "" && base != "." {
			parts = append(parts, formatFigureDisplayName(v, base))
		} else {
			parts = append(parts, "普通插图")
		}
	}
	return strings.Join(parts, " · ")
}

func relationRoleLabel(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "obs", "observation", "experimental_observation":
		return "观察图"
	case "raw", "raw_data":
		return "原始数据"
	case "ref", "reference":
		return "参考图"
	default:
		return role
	}
}

func (v *View) renderRelationEditorPopover(tok theme.Tokens, key string, anchor ui.Element, open *ui.Signal[bool], emb InlineRelation) {
	components.Popover(anchor, open, func(panel ui.Element) {
		panel.Key("rel-ed-pop:"+key).Style(s.Width(float32(tok.Spacing48)*6.5), s.Padding(float32(tok.Spacing12)), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text("关联到科学对象").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.Text))

			// Gather candidate plates / steps / groups in current doc
			var objOptions []string
			var objLabels = map[string]string{}
			if v.Doc != nil {
				flat, _ := flattenModules(v.Doc.Modules)
				for _, m := range flat {
					if m.Kind == "plate" || m.Kind == "step" {
						objOptions = append(objOptions, m.ID)
						objLabels[m.ID] = firstNonEmpty(textValue(m.Data, "title"), m.ID)
					}
				}
				for _, g := range v.Doc.GroupList() {
					objOptions = append(objOptions, g.ID)
					objLabels[g.ID] = "组别: " + firstNonEmpty(g.Name, g.ID)
				}
			}
			initObj := ""
			initWells := ""
			if len(emb.Targets) > 0 {
				initObj = emb.Targets[0].ObjectID
				initWells = strings.Join(emb.Targets[0].SubTargets, ",")
			} else if len(objOptions) > 0 {
				initObj = objOptions[0]
			}
			objBuf := v.ensureWidgetDraft("rel_obj:"+key, initObj)
			wellBuf := v.ensureWidgetDraft("rel_well:"+key, initWells)
			tpBuf := v.ensureWidgetDraft("rel_tp:"+key, emb.Timepoint)
			fovStr := ""
			if emb.FOV > 0 {
				fovStr = strconv.Itoa(emb.FOV)
			}
			fovBuf := v.ensureWidgetDraft("rel_fov:"+key, fovStr)
			roleBuf := v.ensureWidgetDraft("rel_role:"+key, firstNonEmpty(emb.Role, "obs"))

			objSig := stringSignalFromPtr(v, "rel_obj:"+key, objBuf)
			wellSig := stringSignalFromPtr(v, "rel_well:"+key, wellBuf)
			tpSig := stringSignalFromPtr(v, "rel_tp:"+key, tpBuf)
			fovSig := stringSignalFromPtr(v, "rel_fov:"+key, fovBuf)
			roleSig := stringSignalFromPtr(v, "rel_role:"+key, roleBuf)

			if len(objOptions) > 0 {
				sel := ui.SelectBase(objSig)
				StyleSelectQuiet(tok, sel)
				sel.Trigger.Children(func() {
					ui.Text(func() string {
						cur := objSig.Get()
						return firstNonEmpty(objLabels[cur], cur, "选择孔板 / 步骤 / 组别")
					}).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Text))
				})
				sel.Popup(func(p ui.Element) {
					for _, oid := range objOptions {
						oid := oid
						sel.Item(oid).Children(func() {
							ui.Text(objLabels[oid]).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Text))
						})
					}
				})
			} else {
				components.TextBox(objSig, components.TextBoxOptions{Placeholder: "目标对象 ID（如 plate-1）"})
			}

			ui.Row().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					components.TextBox(wellSig, components.TextBoxOptions{Placeholder: "孔位（如 A1 或 A1,A2）"})
				})
				ui.Box().Style(s.Width(float32(tok.Spacing48)*1.6)).Children(func() {
					components.TextBox(tpSig, components.TextBoxOptions{Placeholder: "时间点 6h"})
				})
			})
			ui.Row().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					components.TextBox(fovSig, components.TextBoxOptions{Placeholder: "视野 FOV（如 1）"})
				})
				ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					roleSel := ui.SelectBase(roleSig)
					StyleSelectQuiet(tok, roleSel)
					roleSel.Trigger.Children(func() {
						ui.Text(func() string {
							return firstNonEmpty(relationRoleLabel(roleSig.Get()), "选择角色")
						}).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Text))
					})
					roleSel.Popup(func(p ui.Element) {
						for _, opt := range []struct{ key, lbl string }{
							{"obs", "观察图"},
							{"raw", "原始数据"},
							{"ref", "参考图"},
						} {
							opt := opt
							roleSel.Item(opt.key).Children(func() {
								ui.Text(opt.lbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Text))
							})
						}
					})
				})
			})

			ui.Row().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8)), s.Align(s.Center)).Children(func() {
				if emb.HasRelation() {
					components.Button("移除关联", components.ButtonGhost).OnClick(func() {
						if v.Doc != nil && v.OnChange != nil {
							if next, err := SetInlineRelationAtSpan(v.Doc.Source, emb.SpanStart, emb.SpanEnd, InlineRelation{}); err == nil {
								v.OnChange(next)
							}
						}
						open.Set(false)
						v.invalidate()
					})
				}
				ui.Spacer()
				components.Button("保存关联", components.ButtonPrimary).OnClick(func() {
					nextRel := InlineRelation{
						Timepoint: strings.TrimSpace(tpSig.Peek()),
						Role:      strings.TrimSpace(roleSig.Peek()),
					}
					if f, err := strconv.Atoi(strings.TrimSpace(fovSig.Peek())); err == nil && f > 0 {
						nextRel.FOV = f
					}
					if oid := strings.TrimSpace(objSig.Peek()); oid != "" {
						var subs []string
						for _, w := range strings.Split(wellSig.Peek(), ",") {
							w = strings.TrimSpace(w)
							if w != "" {
								subs = append(subs, strings.ToUpper(w))
							}
						}
						nextRel.Targets = []RelationTarget{{ObjectID: oid, SubTargets: subs}}
					}
					if v.Doc != nil && v.OnChange != nil {
						if next, err := SetInlineRelationAtSpan(v.Doc.Source, emb.SpanStart, emb.SpanEnd, nextRel); err == nil {
							v.OnChange(next)
						}
					}
					open.Set(false)
					v.invalidate()
				})
			})
		})
	})
}

// renderPlateWellRelationsStrip displays reverse-linked images/attachments for the selected
// well(s) on plate p (grouped by Timepoint × FOV), plus a one-click `+ 为所选孔关联照片` trigger
// that works in both Edit Mode and Lab Mode.
func (v *View) renderPlateWellRelationsStrip(tok theme.Tokens, p *Plate, selected []string, allowAttach bool) {
	if v.Doc == nil || p == nil || len(selected) == 0 {
		return
	}
	allRels := ResolveRelations(v.Doc)
	var matched []ResolvedRelation
	seen := map[string]bool{}
	for _, w := range selected {
		for _, r := range RelationsForTarget(allRels, p.ID, w) {
			key := fmt.Sprintf("%s:%d:%s:%d", r.Asset, r.SpanStart, r.Timepoint, r.FOV)
			if !seen[key] {
				seen[key] = true
				matched = append(matched, r)
			}
		}
	}
	if len(matched) == 0 && !allowAttach {
		return
	}
	sort.Slice(matched, func(i, j int) bool {
		if matched[i].Timepoint != matched[j].Timepoint {
			return matched[i].Timepoint < matched[j].Timepoint
		}
		if matched[i].FOV != matched[j].FOV {
			return matched[i].FOV < matched[j].FOV
		}
		return matched[i].Asset < matched[j].Asset
	})

	wellSummary := strings.Join(selected, ", ")
	if len(selected) > 4 {
		wellSummary = fmt.Sprintf("%s 等 %d 孔", strings.Join(selected[:3], ", "), len(selected))
	}

	stripRad := tok.InnerPanelRadius(tok.Spacing8)
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(stripRad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	strip := ui.Column().Key("pl-well-rels:"+p.ID).Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Radius(stripRad), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle), s.Gap(float32(tok.Spacing8)))
	applyDarkSpecularRim(strip, tok, stripRad)
	strip.Children(func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(lucide.Images()).Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(s.TextColor(tok.Accent))
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("孔位 %s 关联图像 (%d)", wellSummary, len(matched)).
				Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.FontFeatures("tnum")).
				ContentTransition(theme.NumericRoll(false))
			ui.Spacer()
			if allowAttach && v.OnAttachPhotoToWell != nil {
				components.Button("+ 拍照 / 关联图片", components.ButtonSecondary).OnClick(func() {
					v.OnAttachPhotoToWell(p.ID, append([]string(nil), selected...))
				})
			}
		})
		if len(matched) > 0 {
			chipRad := tok.InnerControlRadius(tok.Spacing4)
			relStrip := ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Width(s.Fill)).Key("pl-rel-strip:" + p.ID)
			relScrollSt := ui.NewScrollState()
			relStrip.TrackScroll(relScrollSt)
			theme.ApplyEdgeFadeX(relStrip, tok, relScrollSt.X() > 2, relScrollSt.MaxX() > 2 && relScrollSt.X() < relScrollSt.MaxX()-2)
			relStrip.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					for mi, r := range matched {
						mi, r := mi, r
						itemKey := fmt.Sprintf("pl-rel-%s-%d", p.ID, mi)
						metaParts := []string{}
						if r.Timepoint != "" {
							metaParts = append(metaParts, r.Timepoint)
						}
						if r.FOV > 0 {
							metaParts = append(metaParts, fmt.Sprintf("FOV %d", r.FOV))
						}
						baseName := formatFigureDisplayName(v, filepath.Base(r.Asset))
						lbl := baseName
						if len(metaParts) > 0 {
							lbl = strings.Join(metaParts, " · ") + " · " + baseName
						}
						btn := ui.ButtonBase().Key(itemKey).
							Style(s.Height(float32(tok.Spacing24)), s.Padding(0, float32(tok.Spacing8)), s.Align(s.Center), s.AlignSelf(s.Center), s.Radius(chipRad), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle)).Label(lbl)
						btn.Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Icon(lucide.Image()).Style(s.Width(float32(tok.Spacing12)), s.Height(float32(tok.Spacing12)), s.TextColor(tok.Accent))
								ui.Text(lbl).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.Text), s.SingleLine(true))
							})
						})
						btn.OnClick(func() {
							v.ExpandedFigureID = itemKey
							v.FigureZoom = 1
							v.figureOpen = true
							v.invalidate()
						})
						v.renderDarkroomFigureLightbox(tok, figureLightboxOptions{
							Key:         "pl-rel-darkroom-lb:" + itemKey,
							ModuleID:    itemKey,
							Title:       firstNonEmpty(baseName, lbl),
							Src:         r.Asset,
							MetaSummary: v.buildEmbedMetaSummary(r.InlineRelation, r),
							Caption:     r.Note,
						})
					}
				})
			})
		}
	})
}
