package asterdoc

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/geo/interact"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	coreanalysis "github.com/LLLin000/AsterCore/analysis"
	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/docengine"
	corescimath "github.com/LLLin000/AsterCore/scimath"
	"github.com/LLLin000/AsterCore/vizui"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
)

// TimerRuntimeState passes live timer execution status from RunWorkspace into asterdoc.View.
type TimerRuntimeState struct {
	TimerID      string
	Status       string // "idle" | "running" | "paused" | "completed"
	PlannedS     int
	RemainingS   int
	AccumulatedS int
	PhaseIndex   int
	RoundIndex   int
}

// AssetThumb describes a linked experimental file/image for attachment@1 in Run mode.
type AssetThumb struct {
	AssetID  string
	Label    string
	FilePath string
	WellID   string
	FovIndex int
}

func (v *View) renderChecklist(data map[string]any) {
	c := ui.Current()
	t := c.Theme()
	tok := theme.GetTokens(t)
	moduleID := textValue(data, "id")
	title := firstNonEmpty(textValue(data, "title"), "操作检查清单")
	items := mapSlice(data["items"])
	editableDesign := v.Mode == ModeDesign && !v.ReadOnly && v.Can(PermDocumentEdit)
	interactiveRun := v.Mode == ModeRun && !v.ReadOnly

	if coreasterdoc.IsQCGateChecklist(data) {
		v.renderQCGate(tok, data, editableDesign)
		return
	}

	if v.UnifiedLive {
		interactiveLive := !v.ReadOnly && (v.Mode == ModeDesign || v.Mode == ModeProtocol || v.Mode == ModeRun)
		isNested := v.StepID != ""
		hasBlocking := false
		doneCount := 0
		for _, it := range items {
			if b, _ := it["blocking"].(bool); b {
				hasBlocking = true
			}
			cid := textValue(it, "id")
			doneInline, _ := it["done"].(bool)
			if doneInline || (cid != "" && (v.CheckedItems[cid] || v.CheckedItems[v.StepID+":"+cid] || v.SkippedItems[cid] != "")) {
				doneCount++
			}
		}

		renderItemsBody := func() {
			if len(items) > 0 || (title != "" && title != "操作检查清单") {
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8)), mygostyle.Padding(float32(tok.Spacing4), 0)).Children(func() {
					if title != "" && title != "操作检查清单" {
						ico := lucide.ListChecks()
						icoCol := tok.TextMuted
						if hasBlocking {
							ico = lucide.ShieldCheck()
							icoCol = tok.Warning
						}
						ui.Icon(ico).Style(mygostyle.Width(float32(tok.IconSm)), mygostyle.Height(float32(tok.IconSm)), mygostyle.TextColor(icoCol))
						ui.Text(title).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Semibold), mygostyle.TextColor(tok.Text))
					}
					ui.Spacer()
					if len(items) > 0 {
						ui.Row().Style(mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4)), mygostyle.NoShrink(true)).Children(func() {
							renderChecklistProgressIndicator(tok, doneCount, len(items))
							ui.Textf("%d/%d", doneCount, len(items)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted), mygostyle.FontFeatures("tnum"), mygostyle.SingleLine(true))
						})
					}
				})
			}
			itemsCol := ui.Column().Style(mygostyle.Width(mygostyle.Fill))
			if isNested {
				itemsCol.Dividers(mygostyle.Rule{Width: 1, Color: tok.HairlineDivider})
			} else {
				itemsCol.Style(mygostyle.Gap(float32(tok.Spacing4)))
			}
			itemsCol.Children(func() {
				for idx, it := range items {
					idx, it := idx, it
					cid := firstNonEmpty(textValue(it, "id"), fmt.Sprintf("chk-%d", idx+1))
					label := stripRawTaskListPrefix(textValue(it, "label"))
					required, _ := it["required"].(bool)
					blocking, _ := it["blocking"].(bool)
					req := required || blocking
					doneInline, _ := it["done"].(bool)
					checkedVal := doneInline || v.CheckedItems[cid] || v.CheckedItems[v.StepID+":"+cid]

					chkPtr := v.ensureWidgetBool("chk:" + moduleID + ":" + cid)
					*chkPtr = checkedVal
					flashKey := fmt.Sprintf("chk-flash:%s:%s", moduleID, cid)
					swipeKey := fmt.Sprintf("chk-swipe:%s:%d:%s", moduleID, idx, cid)
					isLabSwipe := v.MobileCompact && interactiveLive && (v.LabMode || v.Mode == ModeRun)

					renderRowContent := func() {
						rowBg := mygostyle.Transparent
						if v.isSwipeFlashActive(flashKey) {
							rowBg = tok.SuccessBg
						} else if isLabSwipe {
							rowBg = tok.Surface
						}
						rowAttrs := []mygostyle.Attr{
							mygostyle.Width(mygostyle.Fill),
							mygostyle.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
							mygostyle.Radius(float32(tok.ControlRadius)),
							mygostyle.Align(mygostyle.Start),
							mygostyle.Gap(float32(tok.Spacing8)),
							theme.AccordionTransition(),
							ui.Animate(&ui.Transition{Animation: theme.MotionMicroFade, Colors: true}),
							mygostyle.Background(rowBg),
							mygostyle.Hover(mygostyle.Background(tok.GhostHover)),
						}
						if v.MobileCompact {
							rowAttrs = append(rowAttrs, mygostyle.MinHeight(float32(tok.Spacing48)), mygostyle.Padding(float32(tok.Spacing8), float32(tok.Spacing8)))
						}
						row := ui.Row().Key(fmt.Sprintf("live-chk:%s:%d:%s", moduleID, idx, cid)).Style(rowAttrs...).Group()
						if v.MobileCompact {
							row.Label("检查项：" + label)
						}
						targetTxtCol := tok.Text
						if *chkPtr {
							targetTxtCol = tok.TextMuted
						}
						row.Children(func() {
							ui.Box().Style(mygostyle.Padding(float32(tok.Spacing4)*0.5, 0, 0, 0), mygostyle.NoShrink(true)).Children(func() {
								if interactiveLive {
									chkSig := ui.NewSignal(checkedVal)
									ui.Watch(chkSig.Get, func(cur, _ bool) {
										if cur != checkedVal {
											*chkPtr = cur
											v.applyChecklistItemState(moduleID, items, idx, cid, cur)
										}
									})
									components.Checkbox(chkSig, "")
								} else {
									mark := "☐"
									if *chkPtr {
										mark = "☑"
									}
									ui.Text(mark).Style(mygostyle.FontSize(float32(tok.TextBody)), mygostyle.TextColor(tok.TextMuted))
								}
							})

							if editableDesign {
								itemEditKey := moduleID + ":" + cid
								lblDraft := v.ensureWidgetDraft("chk_lbl:"+itemEditKey, label)
								isEditingItem := v.editingChecklistItemKey == itemEditKey || strings.TrimSpace(label) == ""
								ui.Box().Style(mygostyle.Grow(1), mygostyle.MinWidth(0)).Children(func() {
									if isEditingItem {
										ti := BorderlessTextInput(tok, lblDraft, float32(tok.TextBody), false, "输入检查项内容，按 Enter 新增下一项…")
										ti.Style(mygostyle.TextColor(targetTxtCol))
										if v.editingChecklistItemKey == itemEditKey {
											ti.AutoFocus(ui.FocusOptions{PreventScroll: true})
										}
										ti.OnTextKey(func(k ui.TextKey) bool {
											if k.Key == ui.KeyEscape {
												v.editingChecklistItemKey = ""
												v.invalidate()
												return true
											}
											if k.Key == ui.KeyBackspace && strings.TrimSpace(*lblDraft) == "" && len(items) > 1 {
												v.editingChecklistItemKey = ""
												next := removeSliceIndex(items, idx)
												v.emitAnyModuleEdit(moduleID, map[string]any{"items": next})
												return true
											}
											return false
										})
										ti.OnSubmit(func() {
											next := cloneRowsSlice(items)
											if idx < len(next) {
												next[idx]["label"] = strings.TrimSpace(*lblDraft)
											}
											newID := nextUniqueChecklistID(next)
											newItem := map[string]any{
												"id":    newID,
												"label": "",
												"done":  false,
											}
											if idx+1 <= len(next) {
												tail := append([]map[string]any{newItem}, next[idx+1:]...)
												next = append(next[:idx+1], tail...)
											} else {
												next = append(next, newItem)
											}
											v.editingChecklistItemKey = moduleID + ":" + newID
											v.emitAnyModuleEdit(moduleID, map[string]any{"items": next})
										})
										ti.OnFocus(func(focused bool) {
											if !focused {
												if v.editingChecklistItemKey == itemEditKey {
													v.editingChecklistItemKey = ""
												}
												if strings.TrimSpace(*lblDraft) != strings.TrimSpace(label) {
													next := cloneRowsSlice(items)
													if idx < len(next) {
														next[idx]["label"] = strings.TrimSpace(*lblDraft)
														v.emitAnyModuleEdit(moduleID, map[string]any{"items": next})
													}
												} else {
													v.invalidate()
												}
											}
										})
									} else {
										editTrigger := ui.ButtonBase().Key("chk-lbl-btn:"+itemEditKey).
											Label("编辑检查项："+label).
											Style(
												mygostyle.Width(mygostyle.Fill),
												mygostyle.MinWidth(0),
												mygostyle.Justify(mygostyle.Start),
												mygostyle.Align(mygostyle.Start),
												mygostyle.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing4)),
												mygostyle.Radius(float32(tok.ControlRadius)),
												mygostyle.Background(mygostyle.Transparent),
												mygostyle.Hover(mygostyle.Background(tok.Text.Alpha(0.04))),
												mygostyle.Cursor(mygostyle.CursorText),
											).
											OnClick(func() {
												*lblDraft = label
												v.editingChecklistItemKey = itemEditKey
												v.invalidate()
											})
										editTrigger.Children(func() {
											ui.Text(label).Style(
												mygostyle.FontSize(float32(tok.TextBody)),
												mygostyle.TextColor(targetTxtCol),
												mygostyle.Grow(1),
												mygostyle.MinWidth(0),
											)
										})
									}
								})
							} else {
								ui.Box().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Padding(float32(tok.Spacing4)*0.5, 0)).Children(func() {
									ui.Text(label).Style(mygostyle.FontSize(float32(tok.TextBody)), mygostyle.TextColor(targetTxtCol))
								})
							}

							if blocking {
								ui.Text("必检").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Medium), mygostyle.TextColor(tok.WarningText), mygostyle.SingleLine(true), mygostyle.NoShrink(true))
							}
							if editableDesign {
								actAttrs := []mygostyle.Attr{
									mygostyle.NoShrink(true),
									mygostyle.Align(mygostyle.Center),
									mygostyle.Gap(float32(tok.Spacing4)),
									ui.Animate(&ui.Transition{Animation: theme.MotionMicroFade, Opacity: true}),
								}
								if v.MobileCompact {
									actAttrs = append(actAttrs, mygostyle.Opacity(1))
								} else {
									actAttrs = append(actAttrs,
										mygostyle.Opacity(0),
										mygostyle.GroupHover(mygostyle.Opacity(1)),
										mygostyle.GroupFocusWithin(mygostyle.Opacity(1)),
									)
								}
								actWrap := ui.Row().Key("chk-acts:"+moduleID+":"+cid).Style(actAttrs...)
								actWrap.Children(func() {
									reqTip := map[bool]string{true: "取消必检", false: "设为必检"}[req]
									compactIconButton(lucide.ShieldCheck(), reqTip, components.ButtonGhost).OnClick(func() {
										next := cloneRowsSlice(items)
										if idx < len(next) {
											next[idx]["required"] = !req
											next[idx]["blocking"] = !req
											v.emitAnyModuleEdit(moduleID, map[string]any{"items": next})
										}
									})
									if len(items) > 1 {
										compactIconButton(lucide.X(), "删除检查项", components.ButtonGhost).OnClick(func() {
											next := removeSliceIndex(items, idx)
											v.emitAnyModuleEdit(moduleID, map[string]any{"items": next})
										})
									}
								})
							}
						})
					}

					if isLabSwipe {
						doneLbl := "完成"
						if *chkPtr {
							doneLbl = "撤销"
						}
						timerLbl := "计时"
						if _, tmData, ok := v.findStepTimerForStep(v.StepID); ok && strings.EqualFold(textValue(tmData, "status"), "running") {
							timerLbl = "暂停"
						}
						mobile.SwipeRow(v.ensureSwipeState(swipeKey), mobile.SwipeOptions{
							Leading: []mobile.SwipeAction{{
								Label: doneLbl,
								Color: tok.Success,
								OnTap: func() {
									nextDone := !*chkPtr
									*chkPtr = nextDone
									v.applyChecklistItemState(moduleID, items, idx, cid, nextDone)
									v.recordSwipeFlash(flashKey)
									mygo.Haptics.Success()
								},
							}},
							Trailing: []mobile.SwipeAction{{
								Label: timerLbl,
								Color: tok.Accent,
								OnTap: func() {
									v.ToggleStepTimerForStep(v.StepID)
									mygo.Haptics.Medium()
								},
							}},
						}, renderRowContent).Key(swipeKey)
					} else {
						renderRowContent()
					}
				}
			})
			if editableDesign {
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Justify(mygostyle.Start)).Children(func() {
					components.Button("+ 添加检查项", components.ButtonGhost).OnClick(func() {
						next := cloneRowsSlice(items)
						next = append(next, map[string]any{
							"id":    nextUniqueChecklistID(next),
							"label": "新检查项",
							"done":  false,
						})
						v.emitAnyModuleEdit(moduleID, map[string]any{"items": next})
					})
				})
			}
		}

		if isNested {
			ui.Column().Key("live-chk-callout:"+moduleID).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing4), 0), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(1), mygostyle.Background(tok.HairlineDivider))
				renderItemsBody()
			})
			return
		}

		stripeCol := tok.Accent.Alpha(0.55)
		calloutBg := tok.Elevated.Alpha(0.55)
		calloutBd := tok.BorderSubtle
		if hasBlocking {
			stripeCol = tok.Warning.Alpha(0.75)
			calloutBg = tok.WarningBg
		}
		ui.Row().Key("live-chk-callout:"+moduleID).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(calloutBg), mygostyle.BorderWidth(1), mygostyle.BorderColor(calloutBd), mygostyle.Overflow(mygostyle.Clip), mygostyle.Align(mygostyle.Stretch)).Children(func() {
			ui.Box().Style(mygostyle.Width(float32(tok.Spacing4)), mygostyle.Height(mygostyle.Fill), mygostyle.Background(stripeCol), mygostyle.NoShrink(true))
			ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), mygostyle.Gap(float32(tok.Spacing4))).Children(renderItemsBody)
		})
		return
	}

	doneCount := 0
	for _, it := range items {
		cid := textValue(it, "id")
		if v.CheckedItems[cid] || v.CheckedItems[v.StepID+":"+cid] || v.SkippedItems[cid] != "" {
			doneCount++
		}
	}

	moduleCardFrame(v, lucide.SquareCheck(), title, fmt.Sprintf("%d / %d", doneCount, len(items)), nil, func() {
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
			if len(items) > 0 {
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
					renderChecklistProgressIndicator(tok, doneCount, len(items))
					ui.Textf("%d/%d", doneCount, len(items)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted), mygostyle.FontFeatures("tnum"))
				})
			}
			for idx, it := range items {
				idx := idx
				cid := textValue(it, "id")
				label := stripRawTaskListPrefix(textValue(it, "label"))
				required, _ := it["required"].(bool)
				allowSkip, _ := it["allow_rule_skip"].(bool)
				skipRule := textValue(it, "skip_rule")
				skipReason := v.SkippedItems[cid]

				key := cid
				if v.CheckedItems[v.StepID+":"+cid] {
					key = v.StepID + ":" + cid
				}
				checkedVal := v.CheckedItems[key]
				chkPtr := v.ensureWidgetBool("chk:" + moduleID + ":" + cid)
				if v.CheckedItems != nil {
					*chkPtr = checkedVal
				}

				flashKey := fmt.Sprintf("chk-run-flash:%s:%s", moduleID, cid)
				swipeKey := fmt.Sprintf("chk-run-swipe:%s:%d:%s", moduleID, idx, cid)
				isLabSwipe := v.MobileCompact && interactiveRun && skipReason == ""
				rowBg := tok.Elevated
				if v.isSwipeFlashActive(flashKey) {
					rowBg = tok.SuccessBg
				}
				renderLegacyRow := func() {
					chkAttrs := []mygostyle.Attr{
						mygostyle.Width(mygostyle.Fill),
						mygostyle.Padding(float32(tok.Spacing8), float32(tok.Spacing8)),
						mygostyle.Radius(float32(tok.ControlRadius)),
						mygostyle.Background(rowBg),
						mygostyle.BorderWidth(1),
						mygostyle.BorderColor(tok.Border),
						mygostyle.Align(mygostyle.Center),
						mygostyle.Gap(float32(tok.Spacing8)),
					}
					if v.MobileCompact {
						chkAttrs = append(chkAttrs, mygostyle.MinHeight(float32(tok.Spacing48)))
					}
					chkRow := ui.Row().Style(chkAttrs...)
					chkRow.Children(func() {
						if interactiveRun && skipReason == "" {
							chkSig := ui.NewSignal(checkedVal)
							ui.Watch(chkSig.Get, func(cur, _ bool) {
								if cur != checkedVal {
									*chkPtr = cur
									v.applyChecklistItemState(moduleID, items, idx, cid, cur)
								}
							})
							components.Checkbox(chkSig, label)
						} else {
							mark := "○ "
							if *chkPtr {
								mark = "✓ "
							}
							ui.Text(mark+label).Style(mygostyle.FontSize(float32(tok.TextBody)), mygostyle.TextColor(tok.Text))
						}
						ui.Spacer()
						if required {
							inlineBadge("必检", components.BadgeWarning)
						}
						if skipReason != "" {
							inlineBadge("已豁免 · "+skipReason, components.BadgeAccent)
						} else if allowSkip && interactiveRun && !*chkPtr {
							btnLabel := "按规则跳过"
							if skipRule != "" {
								btnLabel = "按规则跳过（" + skipRule + "）"
							}
							components.Button(btnLabel, components.ButtonOutline).OnClick(func() {
								if v.OnRuleSkip != nil {
									v.OnRuleSkip(v.StepID, cid, firstNonEmpty(skipRule, "rule_skip"))
								}
							})
						} else if allowSkip && !interactiveRun {
							inlineBadge(firstNonEmpty(skipRule, "可规则豁免"))
						}
						if editableDesign && len(items) > 1 {
							compactIconButton(lucide.Trash(), "删除检查项", components.ButtonGhost).OnClick(func() {
								next := removeSliceIndex(items, idx)
								v.emitAnyModuleEdit(moduleID, map[string]any{"items": next})
							})
						}
					})
				}
				if isLabSwipe {
					doneLbl := "完成"
					if *chkPtr {
						doneLbl = "撤销"
					}
					timerLbl := "计时"
					if _, tmData, ok := v.findStepTimerForStep(v.StepID); ok && strings.EqualFold(textValue(tmData, "status"), "running") {
						timerLbl = "暂停"
					}
					mobile.SwipeRow(v.ensureSwipeState(swipeKey), mobile.SwipeOptions{
						Leading: []mobile.SwipeAction{{
							Label: doneLbl,
							Color: tok.Success,
							OnTap: func() {
								nextDone := !*chkPtr
								*chkPtr = nextDone
								v.applyChecklistItemState(moduleID, items, idx, cid, nextDone)
								v.recordSwipeFlash(flashKey)
								mygo.Haptics.Success()
							},
						}},
						Trailing: []mobile.SwipeAction{{
							Label: timerLbl,
							Color: tok.Accent,
							OnTap: func() {
								v.ToggleStepTimerForStep(v.StepID)
								mygo.Haptics.Medium()
							},
						}},
					}, renderLegacyRow).Key(swipeKey)
				} else {
					renderLegacyRow()
				}
			}

			if editableDesign {
				newLabel := v.ensureWidgetDraft("chk:"+moduleID+":new", "")
				reqBool := v.ensureWidgetBool("chk:" + moduleID + ":req")
				newLblSig := stringSignalFromPtr(v, "chk:"+moduleID+":new", newLabel)
				reqSig := boolSignalFromPtr(v, "chk:"+moduleID+":req", reqBool)
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(float32(tok.Spacing8)), mygostyle.Align(mygostyle.Center)).Children(func() {
					ui.Box().Style(mygostyle.Width(mygostyle.Fill)).Children(func() {
						components.TextBox(newLblSig, components.TextBoxOptions{Placeholder: "新增检查项描述…"})
					})
					components.Checkbox(reqSig, "必检")
					components.Button("添加项", components.ButtonSecondary).OnClick(func() {
						if strings.TrimSpace(newLblSig.Peek()) == "" {
							return
						}
						next := append([]map[string]any{}, items...)
						next = append(next, map[string]any{
							"id":       fmt.Sprintf("chk-%s-%d", sanitizeIDFrag(newLblSig.Peek()), len(items)+1),
							"label":    strings.TrimSpace(newLblSig.Peek()),
							"required": reqSig.Peek(),
						})
						v.emitAnyModuleEdit(moduleID, map[string]any{"items": next})
						newLblSig.Set("")
						*newLabel = ""
					})
				})
			}
		})
	})
}

func cloneRowsSlice(in []map[string]any) []map[string]any {
	out := make([]map[string]any, len(in))
	for i, m := range in {
		cp := make(map[string]any, len(m))
		for k, val := range m {
			cp[k] = val
		}
		out[i] = cp
	}
	return out
}

func (v *View) renderCalculator(data map[string]any) {
	c := ui.Current()
	t := c.Theme()
	tok := theme.GetTokens(t)
	moduleID := textValue(data, "id")
	title := firstNonEmpty(textValue(data, "title"), "科学计算器")
	mode := textValue(data, "mode")
	editableDesign := v.Mode == ModeDesign && !v.ReadOnly && v.Can(PermDocumentEdit)
	if coreasterdoc.IsCentrifugeCalculator(data) {
		v.renderCentrifuge(tok, data, editableDesign)
		return
	}
	if coreasterdoc.IsMolarityCalculator(data) {
		v.renderMolarity(tok, data, editableDesign)
		return
	}
	if mode == "standard_curve" || mode == "dose_response" || mode == "serial_dilution" {
		moduleCardFrame(v, lucide.Calculator(), title, calcModeLabel(mode), nil, func() {
			switch mode {
			case "serial_dilution":
				v.renderWave2SerialDilutionCalculator(tok, moduleID, title, data)
			case "standard_curve":
				v.renderWave2StandardCurveCalculator(tok, moduleID, title, data)
			case "dose_response":
				v.renderWave2DoseResponseCalculator(tok, moduleID, title, data)
			}
		})
		return
	}
	if v.UnifiedLive {
		v.renderUnifiedCalculator(tok, moduleID, title, mode, data, editableDesign)
		return
	}

	// Apply interactive scratch overrides cleanly without mutating frozen source
	evalData := make(map[string]any, len(data))
	for k, val := range data {
		evalData[k] = val
	}
	switch mode {
	case "dilution":
		v.applyQuantityScratch(moduleID, evalData, "stock")
		v.applyQuantityScratch(moduleID, evalData, "target")
		v.applyQuantityScratch(moduleID, evalData, "final_volume")
	case "serial_dilution":
		if fStr, ok := v.calcScratchFloat(moduleID, "dilution_factor"); ok && fStr > 1 {
			evalData["dilution_factor"] = fStr
		}
		if sStr, ok := v.calcScratchFloat(moduleID, "steps_count"); ok && sStr >= 1 {
			evalData["steps_count"] = int(sStr)
		}
	case "group_mastermix":
		v.applyQuantityScratch(moduleID, evalData, "volume_per_unit")
		if ex, ok := v.calcScratchFloat(moduleID, "excess_ratio"); ok && ex >= 0 {
			evalData["excess_ratio"] = ex
		}
	case "sample_normalize":
		v.applyQuantityScratch(moduleID, evalData, "target_mass")
		v.applyQuantityScratch(moduleID, evalData, "volume_per_unit")
	case "formula":
		if s, ok := v.calcScratchString(moduleID, "formula"); ok {
			evalData["formula"] = s
		}
		if s, ok := v.calcScratchString(moduleID, "unit"); ok {
			evalData["unit"] = s
		}
	}

	res := EvalCalculatorWithActuals(v.Doc, evalData, v.CalcActuals)
	moduleCardFrame(v, lucide.Calculator(), title, calcModeLabel(mode), nil, func() {
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
			if editableDesign {
				modeDraft := v.ensureWidgetDraft("calc_mode:"+moduleID, mode)
				if *modeDraft != mode && mode != "" {
					*modeDraft = mode
				}
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text("计算模式").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
					modeSig := stringSignalFromPtr(v, "calc_mode:"+moduleID, modeDraft)
					ui.Watch(modeSig.Get, func(cur, _ string) {
						if cur != "" && cur != mode {
							*modeDraft = cur
							v.emitAnyModuleEdit(moduleID, map[string]any{"mode": cur})
						}
					})
					mSel := ui.SelectBase(modeSig)
					StyleSelectQuiet(tok, mSel)
					mSel.Trigger.Children(func() {
						ui.Text(func() string { return calcModeLabel(modeSig.Get()) }).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text))
						renderSelectChevron(tok, mSel)
					})
					mSel.Popup(func(panel ui.Element) {
						StyleSelectPopupPanel(tok, panel)
						curMode := modeSig.Peek()
						for _, opt := range []string{"dilution", "serial_dilution", "group_mastermix", "sample_normalize", "formula"} {
							opt := opt
							item := mSel.Item(opt)
							StyleSelectOptionItem(tok, item, curMode == opt)
							item.Children(func() {
								ui.Text(calcModeLabel(opt)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text))
							})
						}
					})
					ui.Spacer()
					components.Button("保存计算设定", components.ButtonSecondary).OnClick(func() {
						props := map[string]any{"mode": modeSig.Peek()}
						switch modeSig.Peek() {
						case "dilution":
							props["stock"] = evalData["stock"]
							props["target"] = evalData["target"]
							props["final_volume"] = evalData["final_volume"]
						case "serial_dilution":
							props["dilution_factor"] = evalData["dilution_factor"]
							props["steps_count"] = evalData["steps_count"]
						case "group_mastermix":
							props["volume_per_unit"] = evalData["volume_per_unit"]
							props["excess_ratio"] = evalData["excess_ratio"]
						case "sample_normalize":
							props["target_mass"] = evalData["target_mass"]
							props["volume_per_unit"] = evalData["volume_per_unit"]
						case "formula":
							if s := textValue(evalData, "formula"); s != "" {
								props["formula"] = s
							}
							if u := textValue(evalData, "unit"); u != "" {
								props["unit"] = u
							}
						}
						v.emitAnyModuleEdit(moduleID, props)
					})
				})
			}

			// Interactive scratchpad inputs row
			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
				switch mode {
				case "dilution":
					v.renderCalcQtyInput(moduleID, evalData, "stock", "母液")
					v.renderCalcQtyInput(moduleID, evalData, "target", "目标")
					v.renderCalcQtyInput(moduleID, evalData, "final_volume", "终体积")
				case "serial_dilution":
					v.renderCalcNumInput(moduleID, "dilution_factor", "稀释倍数", evalData["dilution_factor"])
					v.renderCalcNumInput(moduleID, "steps_count", "级数", evalData["steps_count"])
				case "group_mastermix":
					v.renderCalcQtyInput(moduleID, evalData, "volume_per_unit", "单孔/单份体积")
					v.renderCalcNumInput(moduleID, "excess_ratio", "余量比例", evalData["excess_ratio"])
				case "sample_normalize":
					v.renderCalcQtyInput(moduleID, evalData, "target_mass", "目标上样量")
					v.renderCalcQtyInput(moduleID, evalData, "volume_per_unit", "终体积")
				case "formula":
					v.renderCalcTextInput(moduleID, "formula", "计算公式", textValue(evalData, "formula"), float32(tok.Spacing48)*4.5)
					v.renderCalcTextInput(moduleID, "unit", "结果单位", textValue(evalData, "unit"), float32(tok.Spacing48)*2.0)
				}
			})

			if len(res.UsedActuals) > 0 {
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
					inlineBadge("已按实测值换算 · "+strings.Join(res.UsedActuals, ", "), components.BadgeSuccess)
				})
			}

			if res.Err != nil {
				v.moduleError(res.Err)
				return
			}
			if res.Summary != "" {
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.AccentSoftBg)).Children(func() {
					ui.Text(res.Summary).Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Accent), mygostyle.FontFeatures("tnum"))
				})
			}
			if mode == "dilution" || mode == "group_mastermix" {
				exRatio := 0.0
				if mode == "group_mastermix" {
					exRatio, _ = numericValue(evalData["excess_ratio"])
				}
				renderCalcMixRatioBar(tok, res.Rows, exRatio, mode)
			}
			if len(res.Rows) > 0 {
				if isMobileAsterdocViewport(v) {
					ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Radius(float32(tok.PanelRadius)), mygostyle.Background(tok.Surface), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Border), mygostyle.Overflow(mygostyle.Clip)).Children(func() {
						for rIdx, row := range res.Rows {
							if rIdx > 0 {
								ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(1), mygostyle.Background(tok.BorderSubtle))
							}
							amtStr := formatNumber(row.Amount)
							if row.Unit != "" {
								amtStr += " " + row.Unit
							}
							ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
									ui.Text(row.Label).Style(mygostyle.FontSize(float32(tok.TextBody)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Text), mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
									ui.Text(amtStr).Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Accent), mygostyle.FontFeatures("tnum"), mygostyle.NoShrink(true), mygostyle.SingleLine(true))
								})
								if strings.TrimSpace(row.Note) != "" {
									ui.Text(row.Note).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
								}
							})
						}
					})
				} else {
					calcCols := []ui.TableColumn{
						{ID: "item", Title: "分项", MinWidth: 140},
						{ID: "amount", Title: "计算值", Width: float32(tok.Spacing48) * 2.5, Align: mygostyle.End},
						{ID: "note", Title: "计算说明", MinWidth: 160},
					}
					components.Table(res.Rows, func(r CalcRow) string { return r.Label }, calcCols, func(row CalcRow, col int) {
						amtStr := formatNumber(row.Amount)
						if row.Unit != "" {
							amtStr += " " + row.Unit
						}
						switch col {
						case 0:
							ui.Text(row.Label).Style(mygostyle.FontSize(float32(tok.TextBody)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Text))
						case 1:
							ui.Text(amtStr).Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Text), mygostyle.FontFeatures("tnum"))
						case 2:
							ui.Text(firstNonEmpty(row.Note, "—")).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
						}
					})
				}
			}
		})
	})
}

func sanitizeCalcVarKey(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range raw {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_':
			b.WriteRune(r)
		case r == '-' || r == ' ':
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out != "" && out[0] >= '0' && out[0] <= '9' {
		out = "v_" + out
	}
	return out
}

func renameFormulaIdentifier(expr, oldKey, newKey string) string {
	if oldKey == "" || newKey == "" || oldKey == newKey || expr == "" {
		return expr
	}
	re, err := regexp.Compile(`\b` + regexp.QuoteMeta(oldKey) + `\b`)
	if err != nil {
		return expr
	}
	return re.ReplaceAllString(expr, newKey)
}

func friendlyCalcError(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if idx := strings.Index(msg, `missing variable "`); idx >= 0 {
		rest := msg[idx+len(`missing variable "`):]
		if end := strings.IndexByte(rest, '"'); end > 0 {
			return fmt.Sprintf("公式引用了未定义代号「%s」，请检查上方「代号」列", rest[:end])
		}
	}
	return "公式计算待修正：" + msg
}

// syncDraftInput coordinates a borderless text input draft buffer with external module state.
// Unlike naive `!focused` syncs that wipe edits on blur, it tracks previous focus state so
// clicking away (blur) or pressing Enter commits user edits before external state syncs back.
func (v *View) bindDraftInput(tb *ui.TextInputElement, buf *string, orig string, onCommit func(string)) {
	commit := func() {
		val := strings.TrimSpace(*buf)
		if val != strings.TrimSpace(orig) {
			onCommit(val)
		}
	}
	tb.OnSubmit(commit)
	tb.OnFocus(func(focused bool) {
		if !focused {
			commit()
		}
	})
}

func (v *View) renderUnifiedCalculator(tok theme.Tokens, moduleID, title, mode string, data map[string]any, editableDesign bool) {
	c := ui.Current()
	rows := mapSlice(data["rows"])
	res := EvalCalculatorWithActuals(v.Doc, data, v.CalcActuals)

	// Separate input variable rows from formula output rows cleanly
	var inputIdxs []int
	var formulaIdxs []int
	definedNormVars := map[string]bool{}
	for idx, rm := range rows {
		if strings.TrimSpace(textValue(rm, "formula")) != "" {
			formulaIdxs = append(formulaIdxs, idx)
		} else {
			inputIdxs = append(inputIdxs, idx)
			if k := textValue(rm, "key"); k != "" {
				definedNormVars[normalizeVarLookup(k)] = true
			}
		}
	}

	customOpen := v.ensureWidgetBool("calc_custom_open:" + moduleID)
	activeFormulaIdxStr := v.ensureWidgetDraft("calc_active_fidx:"+moduleID, "0")
	activeFPos, _ := strconv.Atoi(*activeFormulaIdxStr)
	if activeFPos < 0 || activeFPos >= len(formulaIdxs) {
		activeFPos = 0
	}

	var primaryPlate *SciContainer
	var upstreamCalcs []SciCalcOutput
	var docGraph *SciGraph
	if v.Doc != nil {
		if g := BuildSciGraph(v.Doc); g != nil {
			docGraph = g
			primaryPlate = g.PrimaryPlate()
			upstreamCalcs = g.UpstreamCalcOutputs(moduleID)
		}
	}
	hasPlate := primaryPlate != nil

	applyCalcPreset := func(presetID string) {
		*customOpen = presetID == "custom"
		tpl := DefaultCalculatorPreset(v.Doc, v.StepID, presetID)
		if presetID == "seeding" || presetID == "ratio_dilution" {
			patch := map[string]any{"rows": []any{}}
			for k, val := range tpl {
				if k != "kind" && k != "id" && k != "schema" {
					patch[k] = val
				}
			}
			v.emitAnyModuleEdit(moduleID, patch)
			return
		}
		v.emitAnyModuleEdit(moduleID, map[string]any{
			"title": tpl["title"],
			"mode":  tpl["mode"],
			"rows":  tpl["rows"],
		})
	}

	mobileCalc := isMobileAsterdocViewport(v)
	calcPillH := float32(tok.Spacing24)
	if mobileCalc {
		calcPillH = float32(tok.Spacing32) + float32(tok.Spacing4)
	}
	renderUnifiedModuleShell(v, lucide.Calculator(), moduleID, title, "", editableDesign, func() {
		// UI-06 & UI-07: Do NOT repeat the bench summary pill in the header (it already appears
		// cleanly once below the 2D equation). Replace the bloated 9-formula dictionary menu
		// with a focused 4+1 wet-lab scenario switcher.
		if editableDesign {
			tplBtn := ui.ButtonBase().Key("calc-tpl-menu:"+moduleID).
				Style(
					mygostyle.Height(calcPillH),
					mygostyle.Padding(0, float32(tok.Spacing8)),
					mygostyle.Align(mygostyle.Center),
					mygostyle.AlignSelf(mygostyle.Center),
					mygostyle.Radius(float32(tok.ControlRadius)),
					mygostyle.Background(tok.Elevated),
					mygostyle.BorderWidth(1),
					mygostyle.BorderColor(tok.Border.Alpha(0.75)),
					mygostyle.Hover(mygostyle.Background(tok.Text.Alpha(0.06))),
					ui.Animate(&ui.Transition{Animation: theme.MotionSnappy, Colors: true}),
				).
				Label("切换计算场景")
			tplBtn.Children(func() {
				ui.Row().Style(mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text("计算场景").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.TextMuted), mygostyle.SingleLine(true))
					ui.Icon(lucide.ChevronDown()).Style(mygostyle.Width(float32(tok.Spacing12)), mygostyle.Height(float32(tok.Spacing12)), mygostyle.TextColor(tok.TextMuted))
				})
			})
			kit.PopoverMenuButton(tplBtn, func(m *ui.Menu) {
				scenarios := []struct {
					id    string
					label string
				}{
					{"seeding", "细胞计数与接种（关联孔板）"},
					{"ratio_dilution", "比例工作液配制 (1:N)"},
					{"dilution", "溶液稀释（C₁V₁ = C₂V₂）"},
					{"weighing", "固体称量配母液（m = C·V·MW）"},
					{"serial_dilution", "倍比梯度稀释（离心管 / 96 孔板）"},
					{"group_mastermix_bound", "组分配液（关联容器）"},
					{"mastermix", "孔板铺板 / Master Mix 预混液"},
				}
				for _, sc := range scenarios {
					sc := sc
					m.Item(sc.label).OnClick(func() {
						switch sc.id {
						case "serial_dilution":
							*customOpen = false
							v.emitAnyModuleEdit(moduleID, map[string]any{
								"title":           "10 倍系列稀释梯度计算",
								"mode":            "serial_dilution",
								"dilution_factor": 10,
								"steps_count":     6,
								"stock":           map[string]any{"value": 1000, "unit": "ug/mL"},
								"volume_per_unit": map[string]any{"value": 1, "unit": "mL"},
								"rows":            []any{},
							})
						case "group_mastermix_bound":
							*customOpen = false
							pref := ""
							sampleCnt := 12
							if primaryPlate != nil {
								pref = primaryPlate.ID
								if primaryPlate.TotalWells > 0 {
									sampleCnt = primaryPlate.TotalWells
								}
							}
							patch := map[string]any{
								"title":           "孔板组分配液计算",
								"mode":            "group_mastermix",
								"sample_count":    sampleCnt,
								"volume_per_unit": map[string]any{"value": 100, "unit": "uL"},
								"excess_ratio":    0.2,
								"components": []any{
									map[string]any{"name": "基础缓冲液", "volume_per_unit": map[string]any{"value": 95, "unit": "uL"}, "role": "solvent"},
									map[string]any{"name": "工作母液", "volume_per_unit": map[string]any{"value": 5, "unit": "uL"}, "role": "reagent"},
								},
								"rows": []any{},
							}
							if pref != "" {
								patch["plate_ref"] = pref
							}
							v.emitAnyModuleEdit(moduleID, patch)
						default:
							applyCalcPreset(sc.id)
						}
					})
				}
				m.Separator()
				customLbl := "自定义 LaTeX 公式"
				if *customOpen {
					customLbl = "收起自定义公式编辑"
				}
				m.Item(customLbl).OnClick(func() {
					*customOpen = !*customOpen
					if len(formulaIdxs) == 0 {
						applyCalcPreset("custom")
					}
					v.invalidate()
				})
			})
		}
	}, func() {
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(float32(tok.Spacing12))).Children(func() {
			// Wave 1 Production Scientific Blocks: seeding (SC-14) & ratio_dilution (SC-11)
			if mode == "seeding" && len(rows) == 0 {
				v.renderWave1SeedingCalculator(tok, moduleID, title, data, editableDesign)
				return
			}
			if mode == "ratio_dilution" && len(rows) == 0 {
				v.renderWave1RatioCalculator(tok, moduleID, title, data, editableDesign)
				return
			}

			// All serial_dilution calculators route through the canonical AsterCore/vizui
			// SerialDilutionBlock (adapting legacy top-level fields seamlessly).
			if mode == "serial_dilution" && len(rows) == 0 {
				v.renderWave2SerialDilutionCalculator(tok, moduleID, title, data)
				return
			}

			if mode == "group_mastermix" && len(rows) == 0 {
				if coreasterdoc.IsWave4MasterMixCalculator(data) {
					v.renderWave4MasterMix(tok, moduleID, data, editableDesign)
					return
				}
				v.renderMastermixVisualEditor(tok, moduleID, data, res, docGraph, editableDesign)
				return
			}

			// Fallback for other legacy non-row modes (dilution / sample_normalize)
			if len(rows) == 0 {
				if res.Err != nil {
					ui.Text(friendlyCalcError(res.Err)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Warning))
				}
				for _, r := range res.Rows {
					r := r
					ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Elevated), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Text(r.Label).Style(mygostyle.FontSize(float32(tok.TextBody)), mygostyle.TextColor(tok.Text))
						ui.Spacer()
						renderSciNumber(tok, r.Amount, r.Unit, float32(tok.TextData), tok.Accent, true)
					})
				}
				return
			}

			// Helper: mutate the active formula expression cleanly
			activeRowIdx := -1
			if len(formulaIdxs) > 0 {
				activeRowIdx = formulaIdxs[activeFPos]
			}
			appendToActiveFormula := func(snippet string) {
				if activeRowIdx < 0 || activeRowIdx >= len(rows) {
					return
				}
				cur := strings.TrimSpace(textValue(rows[activeRowIdx], "formula"))
				nextExpr := cur
				if nextExpr == "" {
					nextExpr = snippet
				} else if strings.HasSuffix(nextExpr, "{}") {
					// Smart insertion into empty braces like \frac{}{} -> \frac{snippet}{}
					pos := strings.LastIndex(nextExpr, "{}")
					nextExpr = nextExpr[:pos+1] + snippet + nextExpr[pos+1:]
				} else if strings.Contains(nextExpr, "{}") {
					pos := strings.Index(nextExpr, "{}")
					nextExpr = nextExpr[:pos+1] + snippet + nextExpr[pos+1:]
				} else {
					nextExpr = nextExpr + " " + snippet
				}
				next := cloneRowsSlice(rows)
				next[activeRowIdx]["formula"] = nextExpr
				fBuf := v.ensureWidgetDraft(fmt.Sprintf("calc_f:%s:%d", moduleID, activeRowIdx), nextExpr)
				*fBuf = nextExpr
				v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
			}

			// 2. QUIET OUTPUT SUMMARY + 2D LATEX STAGE (无嵌套外框，单主结果 vs 多输出紧凑规格条)
			ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing4), 0), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing12))).Children(func() {
				if activeRowIdx >= 0 {
					rm := rows[activeRowIdx]
					rkey := firstNonEmpty(textValue(rm, "key"), "y")
					runit := textValue(rm, "unit")
					formulaStr := strings.TrimSpace(textValue(rm, "formula"))

					// Layer 1: Frameless Output Summary (multi-output switcher tabs; single-output shows label only so result isn't repeated 3×) + Copy/Edit icons
					ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Row().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Wrap(true), mygostyle.Align(mygostyle.End), mygostyle.Gap(float32(tok.Spacing16))).Children(func() {
							if len(formulaIdxs) == 1 {
								fLbl := firstNonEmpty(textValue(rows[activeRowIdx], "label"), textValue(rows[activeRowIdx], "key"))
								ui.Text(fLbl).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Medium), mygostyle.TextColor(tok.TextMuted), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
							} else {
								for fPos, rIdx := range formulaIdxs {
									fPos, rIdx := fPos, rIdx
									fLbl := firstNonEmpty(textValue(rows[rIdx], "label"), fmt.Sprintf("结果 %d", fPos+1))
									vTxt := "—"
									if res.Err == nil && rIdx < len(res.Rows) {
										fu := textValue(rows[rIdx], "unit")
										vTxt = formatNumber(res.Rows[rIdx].Amount)
										if fu != "" {
											vTxt += " " + DisplayUnit(fu)
										}
									}
									isSel := fPos == activeFPos
									tile := ui.ButtonBase().Key(fmt.Sprintf("calc-ftab:%s:%d", moduleID, fPos)).
										Style(mygostyle.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(mygostyle.Transparent), mygostyle.Hover(mygostyle.Background(tok.GhostHover))).
										Label("查看公式：" + fLbl)
									valFont := float32(tok.TextData)
									if isSel {
										valFont = float32(tok.TextSection)
									}
									tile.Children(func() {
										ui.Column().Style(mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
											ui.Text(fLbl).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
											ui.Text(vTxt).Style(mygostyle.FontSize(valFont), mygostyle.FontWeight(mygostyle.Semibold), mygostyle.TextColor(tok.Text), mygostyle.FontFeatures("tnum"), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
											barCol := mygostyle.Transparent
											if isSel {
												barCol = tok.Accent
											}
											ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(2), mygostyle.Radius(float32(tok.PillRadius)), mygostyle.Background(barCol))
										})
									})
									tile.OnClick(func() {
										*activeFormulaIdxStr = strconv.Itoa(fPos)
										v.invalidate()
									})
								}
							}
						})
						ui.Row().Style(mygostyle.NoShrink(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
							if formulaStr != "" {
								copyBtn := compactIconButton(lucide.Copy(), "复制公式", components.ButtonGhost)
								theme.ApplyTactilePress(copyBtn)
								components.Tooltip(copyBtn, "复制公式")
								copyBtn.OnClick(func() {
									c.WriteClipboard(formulaStr)
								})
							}
							if editableDesign {
								edTip := "编辑公式"
								if *customOpen {
									edTip = "收起公式编辑栏"
								}
								toggleBtn := compactIconButton(lucide.Pencil(), edTip, components.ButtonGhost)
								theme.ApplyTactilePress(toggleBtn)
								if *customOpen {
									toggleBtn.Style(mygostyle.Background(tok.AccentSoftBg))
								}
								components.Tooltip(toggleBtn, edTip)
								toggleBtn.OnClick(func() {
									*customOpen = !*customOpen
									v.invalidate()
								})
							}
						})
					})

					// Layer 2: Compact 2D Math Verification Line:  LHS = [Clickable 2D LaTeX AST] = [Result]
					dispAmt := "—"
					if activeRowIdx < len(res.Rows) && res.Err == nil {
						dispAmt = formatNumber(res.Rows[activeRowIdx].Amount)
						if runit != "" {
							dispAmt += " " + DisplayUnit(runit)
						}
					}
					renderFormulaBody := func(mathSize float32, resultPadH float32) {
						// LHS symbol (e.g. V₁)
						lhsNode := makeIdentNode(rkey)
						RenderMathNode(tok, lhsNode, mathSize, tok.Text)
						ui.Text("=").Style(mygostyle.FontSize(mathSize), mygostyle.TextColor(tok.TextMuted), mygostyle.SingleLine(true))
						// 2D Rendered LaTeX Math AST (clickable in Design mode to toggle editor!)
						render2D := func() {
							if ast, parseErr := CachedLatexAST(formulaStr); parseErr == nil {
								RenderMathNode(tok, ast, mathSize, tok.Text)
							} else {
								ui.Text(formulaStr).Style(mygostyle.Font("monospace"), mygostyle.FontSize(float32(tok.TextBody)), mygostyle.TextColor(tok.TextMuted))
							}
						}
						if editableDesign {
							eqBtn := ui.ButtonBase().Key("calc-2d-edit:"+moduleID).
								Style(mygostyle.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Hover(mygostyle.Background(tok.AccentSoftBg.Alpha(0.55)))).Label("编辑公式")
							eqBtn.Children(render2D)
							components.Tooltip(eqBtn, "展开/收起公式编辑栏")
							eqBtn.OnClick(func() {
								*customOpen = !*customOpen
								v.invalidate()
							})
						} else {
							render2D()
						}
						ui.Text("=").Style(mygostyle.FontSize(mathSize), mygostyle.TextColor(tok.TextMuted), mygostyle.SingleLine(true))
						// Highlighted Computed Result Pill (UI-05: native scientific notation when >= 1000 or <= 0.001)
						ui.Row().Style(mygostyle.Padding(float32(tok.Spacing4), resultPadH), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.AccentSoftBg), mygostyle.BorderWidth(0), mygostyle.Align(mygostyle.Center)).Children(func() {
							if activeRowIdx < len(res.Rows) && res.Err == nil {
								renderSciNumber(tok, res.Rows[activeRowIdx].Amount, runit, mathSize, tok.Accent, true)
							} else {
								ui.Text(dispAmt).Style(mygostyle.FontSize(mathSize), mygostyle.FontWeight(mygostyle.Semibold), mygostyle.TextColor(tok.Accent), mygostyle.FontFeatures("tnum"), mygostyle.SingleLine(true)).
									ContentTransition(theme.NumericRoll(false))
							}
						})
					}
					if v.MobileCompact || isMobileAsterdocViewport(v) {
						ui.ScrollView().Key("calc-2d-scroll:" + moduleID).Style(
							mygostyle.Direction(mygostyle.Horizontal),
							mygostyle.Overflow(mygostyle.ScrollX),
							mygostyle.Width(mygostyle.Fill),
						).Children(func() {
							ui.Row().Style(mygostyle.Align(mygostyle.Center), mygostyle.Padding(float32(tok.Spacing4), 0), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
								renderFormulaBody(float32(tok.TextBody), float32(tok.Spacing8))
							})
						})
					} else {
						ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Justify(mygostyle.Center), mygostyle.Align(mygostyle.Center), mygostyle.Wrap(true), mygostyle.Padding(float32(tok.Spacing4), 0), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
							renderFormulaBody(float32(tok.TextSection), float32(tok.Spacing12))
						})
					}
				}
			})

			// 3. WORD-STYLE LATEX FORMULA EDITOR TOOLBAR & LINEAR INPUT (strictly controlled by *customOpen!)
			if editableDesign && activeRowIdx >= 0 && *customOpen {
				rm := rows[activeRowIdx]
				formulaStr := strings.TrimSpace(textValue(rm, "formula"))
				outLbl := firstNonEmpty(textValue(rm, "label"), "计算结果")
				outUnit := textValue(rm, "unit")
				fKey := fmt.Sprintf("calc_f:%s:%d", moduleID, activeRowIdx)
				fBuf := v.ensureWidgetDraft(fKey, formulaStr)

				ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing12)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Surface), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Border), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
					// Word-style quick LaTeX structure buttons
					ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("插入符号").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.TextMuted), mygostyle.Padding(0, float32(tok.Spacing4), 0, 0))
						snippets := []struct {
							label string
							code  string
							tip   string
						}{
							{"a/b", `\frac{}{}`, "插入分数"},
							{"x²", `^{2}`, "插入平方/上标"},
							{"xᵢ", `_{}`, "插入下标"},
							{"√x", `\sqrt{}`, "插入平方根"},
							{"×", `\times`, "插入乘号"},
							{"÷", `\div`, "插入除号"},
							{"log₁₀", `\log_{10}()`, "插入常用对数"},
							{"10ⁿ", `10^{}`, "插入科学计数幂"},
							{"( )", `()`, "插入括号"},
						}
						for _, sn := range snippets {
							sn := sn
							sBtn := ui.ButtonBase().Key("calc-sym:"+moduleID+":"+sn.label).
								Style(
									mygostyle.Height(calcPillH),
									mygostyle.Padding(0, float32(tok.Spacing8)),
									mygostyle.Align(mygostyle.Center),
									mygostyle.Radius(float32(tok.ControlRadius)),
									mygostyle.Background(tok.Elevated),
									mygostyle.BorderWidth(1),
									mygostyle.BorderColor(tok.Border),
									mygostyle.Hover(mygostyle.Background(tok.AccentSoftBg), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Accent.Alpha(0.35))),
								).Label(sn.tip)
							sBtn.Children(func() {
								ui.Text(sn.label).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Text), mygostyle.SingleLine(true))
							})
							components.Tooltip(sBtn, sn.tip+" ("+sn.code+")")
							sBtn.OnClick(func() {
								appendToActiveFormula(sn.code)
							})
						}
					})

					// Linear LaTeX Formula Input + Output Name & Unit
					ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Box().Style(mygostyle.Grow(1), mygostyle.MinWidth(float32(tok.Spacing48)*3), mygostyle.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Elevated), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.BorderStrong.Alpha(0.65))).Children(func() {
							tb := BorderlessTextInput(tok, fBuf, float32(tok.TextData), false, `输入 LaTeX 公式，如 \frac{C_{2} \times V_{2}}{C_{1}}`)
							tb.Style(mygostyle.Font("monospace"), mygostyle.TextColor(tok.Text))
							v.bindDraftInput(tb, fBuf, formulaStr, func(val string) {
								if val != "" {
									next := cloneRowsSlice(rows)
									next[activeRowIdx]["formula"] = val
									v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
								}
							})
						})
						// Output label & unit quick inputs
						ui.Box().Style(mygostyle.Width(float32(tok.Spacing48)*2.0), mygostyle.NoShrink(true), mygostyle.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Elevated), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Border)).Children(func() {
							olKey := fmt.Sprintf("calc_olbl:%s:%d", moduleID, activeRowIdx)
							olBuf := v.ensureWidgetDraft(olKey, outLbl)
							olt := BorderlessTextInput(tok, olBuf, float32(tok.TextMeta), false, "结果名称")
							v.bindDraftInput(olt, olBuf, outLbl, func(val string) {
								next := cloneRowsSlice(rows)
								next[activeRowIdx]["label"] = firstNonEmpty(val, outLbl)
								v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
							})
						})
						ui.Box().Style(mygostyle.Width(float32(tok.Spacing48)*1.3), mygostyle.NoShrink(true), mygostyle.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Elevated), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Border)).Children(func() {
							ouKey := fmt.Sprintf("calc_ou:%s:%d", moduleID, activeRowIdx)
							ouBuf := v.ensureWidgetDraft(ouKey, outUnit)
							out := BorderlessTextInput(tok, ouBuf, float32(tok.TextMeta), false, "结果单位")
							v.bindDraftInput(out, ouBuf, outUnit, func(val string) {
								next := cloneRowsSlice(rows)
								next[activeRowIdx]["unit"] = val
								v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
							})
						})
					})

					// Inline LaTeX command / variable autocomplete suggestion strip when user types `\`
					curDraft := *fBuf
					if bs := strings.LastIndexByte(curDraft, '\\'); bs >= 0 && !strings.ContainsAny(curDraft[bs:], " {}()") {
						prefix := strings.ToLower(curDraft[bs:])
						cmds := []struct {
							cmd  string
							ins  string
							desc string
						}{
							{`\frac`, `\frac{}{}`, "分数"},
							{`\sqrt`, `\sqrt{}`, "根号"},
							{`\times`, `\times`, "乘号 ×"},
							{`\cdot`, `\cdot`, "点乘 ·"},
							{`\div`, `\div`, "除号 ÷"},
							{`\log`, `\log_{10}()`, "对数 log₁₀"},
							{`\ln`, `\ln()`, "自然对数 ln"},
							{`\mu`, `\mu`, "希腊字母 µ"},
							{`\Delta`, `\Delta`, "增量 Δ"},
							{`\pi`, `\pi`, "圆周率 π"},
						}
						var matched []struct{ cmd, ins, desc string }
						for _, cm := range cmds {
							if strings.HasPrefix(strings.ToLower(cm.cmd), prefix) {
								matched = append(matched, cm)
							}
						}
						if len(matched) > 0 {
							ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Text("联想：").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
								for _, m := range matched {
									m := m
									cBtn := ui.ButtonBase().Key("calc-ac:"+moduleID+":"+m.cmd).
										Style(mygostyle.Height(calcPillH), mygostyle.Padding(0, float32(tok.Spacing8)), mygostyle.Align(mygostyle.Center), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.AccentSoftBg), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Accent.Alpha(0.3))).Label("补全 " + m.cmd)
									cBtn.Children(func() {
										ui.Text(m.cmd+" · "+m.desc).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Accent), mygostyle.SingleLine(true))
									})
									cBtn.OnClick(func() {
										replaced := curDraft[:bs] + m.ins
										*fBuf = replaced
										next := cloneRowsSlice(rows)
										next[activeRowIdx]["formula"] = replaced
										v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
									})
								}
							})
						}
					}
				})
			}

			// 4. Auto-detect undefined variables in formula -> gentle 1-click [+ 添加变量] pills (zero scary red English!)
			if editableDesign && activeRowIdx >= 0 {
				var missingVars []string
				for _, vName := range ExtractLatexVars(textValue(rows[activeRowIdx], "formula")) {
					if !definedNormVars[normalizeVarLookup(vName)] {
						missingVars = append(missingVars, vName)
					}
				}
				if len(missingVars) > 0 {
					ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Warning.Alpha(0.10)), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Warning.Alpha(0.45)), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Icon(lucide.Sparkles()).Style(mygostyle.Width(float32(tok.IconSm)), mygostyle.Height(float32(tok.IconSm)), mygostyle.TextColor(tok.Warning))
						ui.Text("检测到公式中的新变量，一键添加输入框：").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Warning))
						for _, mv := range missingVars {
							mv := mv
							addV := ui.ButtonBase().Key("calc-addmv:"+moduleID+":"+mv).
								Style(mygostyle.Height(calcPillH), mygostyle.Padding(0, float32(tok.Spacing8)), mygostyle.Align(mygostyle.Center), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Surface), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Warning.Alpha(0.55))).Label("添加变量 " + mv)
							addV.Children(func() {
								ui.Text("+ "+FormatVarSymbolPretty(mv)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Warning), mygostyle.SingleLine(true))
							})
							addV.OnClick(func() {
								next := cloneRowsSlice(rows)
								// Insert new input variable BEFORE formula rows
								insertPos := len(inputIdxs)
								newRow := map[string]any{
									"key":   mv,
									"label": "变量 " + FormatVarSymbolPretty(mv),
									"kind":  "input",
									"value": 1,
									"unit":  "",
								}
								head := append([]map[string]any{}, next[:insertPos]...)
								head = append(head, newRow)
								next = append(head, next[insertPos:]...)
								v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
							})
						}
					})
				} else if res.Err != nil {
					ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Warning.Alpha(0.10)), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Warning.Alpha(0.45)), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Icon(lucide.TriangleAlert()).Style(mygostyle.Width(float32(tok.IconSm)), mygostyle.Height(float32(tok.IconSm)), mygostyle.TextColor(tok.Warning))
						ui.Text(friendlyCalcError(res.Err)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Warning))
					})
				}
			}

			// 5. BOTTOM INPUT VARIABLES ZONE (Progressive disclosure: >=5 inputs default collapsed, 2-col grid on desktop)
			varsOpenPtr := v.ensureWidgetBool("calc_vars_open:" + moduleID)
			varsExpanded := len(inputIdxs) < 5 || *customOpen || *varsOpenPtr
			mobileCalc := isMobileAsterdocViewport(v)
			ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text("变量").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.TextMuted))
					if len(inputIdxs) >= 5 && !*customOpen {
						toggleLbl := fmt.Sprintf("展开 %d 项参数 ▾", len(inputIdxs))
						if varsExpanded {
							toggleLbl = "收起参数 ▴"
						}
						components.Button(toggleLbl, components.ButtonGhost).OnClick(func() {
							*varsOpenPtr = !*varsOpenPtr
							v.invalidate()
						})
					}
					ui.Spacer()
					if editableDesign && varsExpanded {
						addVarBtn := ui.ButtonBase().Key("calc-addvar-menu:"+moduleID).
							Style(mygostyle.Height(calcPillH), mygostyle.Padding(0, float32(tok.Spacing8)), mygostyle.Align(mygostyle.Center), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Hover(mygostyle.Background(tok.Text.Alpha(0.05)))).Label("添加或引用变量")
						addVarBtn.Children(func() {
							ui.Row().Style(mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Icon(lucide.Plus()).Style(mygostyle.Width(float32(tok.Spacing12)), mygostyle.Height(float32(tok.Spacing12)), mygostyle.TextColor(tok.TextMuted))
								ui.Text("添加变量").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted), mygostyle.SingleLine(true))
								if hasPlate || len(upstreamCalcs) > 0 {
									ui.Icon(lucide.ChevronDown()).Style(mygostyle.Width(float32(tok.Spacing12)), mygostyle.Height(float32(tok.Spacing12)), mygostyle.TextColor(tok.TextMuted))
								}
							})
						})
						if !hasPlate && len(upstreamCalcs) == 0 {
							addVarBtn.OnClick(func() {
								next := cloneRowsSlice(rows)
								n := len(inputIdxs) + 1
								insertPos := len(inputIdxs)
								newRow := map[string]any{
									"key":   fmt.Sprintf("x_%d", n),
									"label": fmt.Sprintf("参数 %d", n),
									"kind":  "input",
									"value": 1,
									"unit":  "",
								}
								head := append([]map[string]any{}, next[:insertPos]...)
								head = append(head, newRow)
								next = append(head, next[insertPos:]...)
								v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
							})
						} else {
							kit.PopoverMenuButton(addVarBtn, func(m *ui.Menu) {
								m.Item("自定义输入变量").OnClick(func() {
									next := cloneRowsSlice(rows)
									n := len(inputIdxs) + 1
									insertPos := len(inputIdxs)
									newRow := map[string]any{
										"key":   fmt.Sprintf("x_%d", n),
										"label": fmt.Sprintf("参数 %d", n),
										"kind":  "input",
										"value": 1,
										"unit":  "",
									}
									head := append([]map[string]any{}, next[:insertPos]...)
									head = append(head, newRow)
									next = append(head, next[insertPos:]...)
									v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
								})
								if hasPlate {
									m.Separator()
									m.Item("引用孔板有效孔数 (@plate)").OnClick(func() {
										next := cloneRowsSlice(rows)
										insertPos := len(inputIdxs)
										refVal := "@plate.sample_wells"
										refLbl := "有效实验孔数"
										if primaryPlate != nil && primaryPlate.BlankWells == 0 {
											refVal = "@plate.wells"
											refLbl = "孔板已分配孔数"
										}
										newRow := map[string]any{
											"key":   "N",
											"label": refLbl,
											"kind":  "input",
											"value": refVal,
											"unit":  "孔",
										}
										head := append([]map[string]any{}, next[:insertPos]...)
										head = append(head, newRow)
										next = append(head, next[insertPos:]...)
										v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
									})
								}
								if len(upstreamCalcs) > 0 {
									m.Separator()
									for _, uco := range upstreamCalcs {
										uco := uco
										uStr := formatNumber(uco.Amount)
										if uco.Unit != "" {
											uStr += " " + DisplayUnit(uco.Unit)
										}
										itemLbl := fmt.Sprintf("引用 %s · %s (%s)", uco.Title, uco.Label, uStr)
										m.Item(itemLbl).OnClick(func() {
											next := cloneRowsSlice(rows)
											insertPos := len(inputIdxs)
											newKey := sanitizeCalcVar(uco.Key)
											if definedNormVars[normalizeVarLookup(newKey)] {
												newKey = fmt.Sprintf("%s_%d", newKey, len(inputIdxs)+1)
											}
											newRow := map[string]any{
												"key":   newKey,
												"label": uco.Label + "（联动）",
												"kind":  "input",
												"value": fmt.Sprintf("@calc.%s.%s", uco.ModuleID, uco.Key),
												"unit":  uco.Unit,
											}
											head := append([]map[string]any{}, next[:insertPos]...)
											head = append(head, newRow)
											next = append(head, next[insertPos:]...)
											v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
										})
									}
								}
							})
						}
					}
				})

				if !varsExpanded {
					var summaryParts []string
					for _, idx := range inputIdxs {
						rm := rows[idx]
						rkey := firstNonEmpty(textValue(rm, "key"), fmt.Sprintf("x_%d", idx+1))
						rlbl := firstNonEmpty(textValue(rm, "label"), rkey)
						runit := textValue(rm, "unit")
						vStr := formatAnyValue(rm["value"])
						if strings.HasPrefix(strings.TrimSpace(vStr), "@") && idx < len(res.Rows) {
							vStr = formatNumber(res.Rows[idx].Amount)
						}
						if u := DisplayUnit(runit); u != "" && u != "1" {
							vStr += " " + u
						}
						summaryParts = append(summaryParts, rlbl+" "+vStr)
					}
					sumBtn := ui.ButtonBase().Key("calc-vars-sum:"+moduleID).
						Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Elevated.Alpha(0.55)), mygostyle.Hover(mygostyle.Background(tok.Elevated))).
						Label("展开参数")
					sumBtn.Children(func() {
						ui.Text(strings.Join(summaryParts, " · ")).
							Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted), mygostyle.FontFeatures("tnum"), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
					})
					sumBtn.OnClick(func() {
						*varsOpenPtr = true
						v.invalidate()
					})
				} else {
					cw := v.effectiveContainerWidth()
					cols := 1
					if !mobileCalc && !v.inPairedRow && (cw <= 0 || cw >= 560) && len(inputIdxs) > 1 {
						cols = 2
					}
					renderInputRow := func(idx int) {
						rm := rows[idx]
						rkey := firstNonEmpty(textValue(rm, "key"), fmt.Sprintf("x_%d", idx+1))
						rlbl := firstNonEmpty(textValue(rm, "label"), rkey)
						runit := textValue(rm, "unit")
						valStr := formatAnyValue(rm["value"])

						valBoxW := float32(tok.Spacing48) * 2.1
						unitBoxW := float32(tok.Spacing48) * 1.35
						if cols == 2 {
							valBoxW = float32(tok.Spacing48) * 1.75
							unitBoxW = float32(tok.Spacing48) * 1.2
						} else if mobileCalc {
							valBoxW = float32(tok.Spacing48) * 1.9
							unitBoxW = float32(tok.Spacing48) * 1.25
						}
						rowAttrs := []mygostyle.Attr{
							mygostyle.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
							mygostyle.Radius(float32(tok.ControlRadius)),
							mygostyle.Align(mygostyle.Center),
							mygostyle.Gap(float32(tok.Spacing4)),
							ui.Animate(&ui.Transition{Animation: theme.MotionMicroFade, Colors: true}),
							mygostyle.Background(mygostyle.Transparent),
							mygostyle.Hover(mygostyle.Background(tok.Text.Alpha(0.03))),
						}
						if cols == 2 {
							rowAttrs = append(rowAttrs, mygostyle.Grow(1), mygostyle.MinWidth(0))
						} else {
							rowAttrs = append(rowAttrs, mygostyle.Width(mygostyle.Fill))
						}
						if mobileCalc {
							rowAttrs = append(rowAttrs, mygostyle.Wrap(true))
						}
						rowBox := ui.Row().Key(fmt.Sprintf("calc-in:%s:%d", moduleID, idx)).Style(rowAttrs...).Group()
						rowBox.Children(func() {
							// Quiet monochrome Math Symbol Pill -> inserts `C_{1}` into active formula on click!
							symPill := ui.ButtonBase().Key(fmt.Sprintf("calc-ins:%s:%d", moduleID, idx)).
								Style(mygostyle.Height(calcPillH), mygostyle.MinWidth(float32(tok.Spacing32)), mygostyle.Padding(0, float32(tok.Spacing4)), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Elevated), mygostyle.Hover(mygostyle.Background(tok.AccentSoftBg)), mygostyle.NoShrink(true)).Label("插入变量 " + rkey)
							symPill.Children(func() {
								ui.Text(FormatVarSymbolPretty(rkey)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.Italic(true), mygostyle.TextColor(tok.TextMuted), mygostyle.SingleLine(true))
							})
							components.Tooltip(symPill, "插入 "+FormatVarLatexInsert(rkey))
							symPill.OnClick(func() {
								if editableDesign {
									*customOpen = true
									appendToActiveFormula(FormatVarLatexInsert(rkey))
								}
							})

							// Human Label
							ui.Box().Style(mygostyle.Grow(1), mygostyle.MinWidth(0)).Children(func() {
								if editableDesign {
									lblKey := fmt.Sprintf("calc_lbl:%s:%d", moduleID, idx)
									lblBuf := v.ensureWidgetDraft(lblKey, rlbl)
									ti := BorderlessTextInput(tok, lblBuf, float32(tok.TextMeta), false, "变量名称")
									v.bindDraftInput(ti, lblBuf, rlbl, func(val string) {
										next := cloneRowsSlice(rows)
										next[idx]["label"] = firstNonEmpty(val, rlbl)
										v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
									})
								} else {
									ui.Text(rlbl).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
								}
							})

							// Notion-style Live Mention Chip for @plate / @calc / @param bindings (NEVER leak raw @syntax into input!)
							isLinkedRef := strings.HasPrefix(strings.TrimSpace(valStr), "@")
							dispVal := valStr
							linkTip := ""
							if isLinkedRef {
								ref := strings.TrimSpace(valStr)
								if strings.HasPrefix(ref, "@plate") {
									if ref == "@plate.all_sample_wells" && docGraph != nil {
										dispVal = fmt.Sprintf("%d 有效孔", docGraph.AllSampleWells())
										linkTip = "自动汇总文档全部孔板有效孔"
									} else if strings.HasSuffix(ref, ".sample_wells") {
										targetPl := primaryPlate
										missingExplicit := false
										missingID := ""
										if strings.Count(ref, ".") == 2 {
											parts := strings.Split(ref, ".")
											missingID = parts[1]
											targetPl = nil
											if docGraph != nil {
												targetPl = docGraph.ContainerByID(parts[1])
											}
											if targetPl == nil {
												missingExplicit = true
											}
										}
										if missingExplicit {
											dispVal = "未找到孔板"
											linkTip = fmt.Sprintf("未找到 ID 为「%s」的孔板", missingID)
										} else if targetPl != nil && targetPl.Assigned {
											if targetPl.BlankWells > 0 {
												dispVal = fmt.Sprintf("%d 有效孔 (不含 %d 空白)", targetPl.SampleWells, targetPl.BlankWells)
											} else {
												dispVal = fmt.Sprintf("%d 有效孔", targetPl.SampleWells)
											}
											linkTip = fmt.Sprintf("联动「%s」有效实验孔（自动剔除空白与异常孔）", firstNonEmpty(targetPl.Title, "孔板"))
										} else {
											dispVal = "待分配孔板"
											linkTip = "请先在孔板中框选分配实验分组"
										}
									} else if strings.HasSuffix(ref, ".blank_wells") {
										targetPl := primaryPlate
										missingExplicit := false
										missingID := ""
										if strings.Count(ref, ".") == 2 {
											parts := strings.Split(ref, ".")
											missingID = parts[1]
											targetPl = nil
											if docGraph != nil {
												targetPl = docGraph.ContainerByID(parts[1])
											}
											if targetPl == nil {
												missingExplicit = true
											}
										}
										if missingExplicit {
											dispVal = "未找到孔板"
											linkTip = fmt.Sprintf("未找到 ID 为「%s」的孔板", missingID)
										} else if targetPl != nil {
											dispVal = fmt.Sprintf("%d 空白孔", targetPl.BlankWells)
											linkTip = "联动孔板空白孔数"
										} else {
											dispVal = "待分配孔板"
											linkTip = "请先在孔板中框选分配实验分组"
										}
									} else if primaryPlate != nil && primaryPlate.Assigned {
										dispVal = fmt.Sprintf("%d 孔", primaryPlate.TotalWells)
										linkTip = fmt.Sprintf("联动「%s」已分配孔数", firstNonEmpty(primaryPlate.Title, "孔板"))
									} else {
										dispVal = "联动孔数"
										linkTip = "自动同步孔板孔数"
									}
								} else if strings.HasPrefix(ref, "@calc.") && docGraph != nil {
									matched := false
									for _, co := range docGraph.CalcOutputs {
										if fmt.Sprintf("@calc.%s.%s", co.ModuleID, co.Key) == ref {
											amt := co.Amount
											if conv, ok, _ := ConvertScientificUnit(amt, co.Unit, runit); ok {
												amt = conv
											}
											dispVal = formatNumber(round4(amt))
											if runit != "" {
												dispVal += " " + DisplayUnit(runit)
											} else if co.Unit != "" {
												dispVal += " " + DisplayUnit(co.Unit)
											}
											linkTip = fmt.Sprintf("联动「%s · %s」(%s %s)", co.Title, co.Label, formatNumber(co.Amount), DisplayUnit(co.Unit))
											matched = true
											break
										}
									}
									if !matched {
										dispVal = "上游计算"
										linkTip = "联动上游计算结果"
									}
								} else if strings.HasPrefix(ref, "@group.") {
									dispVal = "分组孔数"
									linkTip = "联动实验分组孔数"
								} else if strings.HasPrefix(ref, "@param.") {
									pKey := strings.TrimSpace(strings.TrimPrefix(ref, "@param."))
									if pVal, pUnit, okP := docPlannedParamFloat(v.Doc, pKey); okP {
										dispVal = formatNumber(pVal)
										if pUnit != "" {
											dispVal += " " + DisplayUnit(pUnit)
										}
									} else if idx < len(res.Rows) && res.Err == nil {
										dispVal = formatNumber(res.Rows[idx].Amount)
										if runit != "" {
											dispVal += " " + DisplayUnit(runit)
										}
									} else {
										dispVal = "实验参数"
									}
									linkTip = fmt.Sprintf("联动实验参数 %s（× 解除联动）", ref)
								}
							}

							if isLinkedRef {
								ref := strings.TrimSpace(valStr)
								if strings.HasPrefix(ref, "@plate") || strings.HasPrefix(ref, "@group") {
									arcTargetSig := ui.NewSignal(moduleID)
									arcSrcLabel := strings.TrimSpace(dispVal)
									if arcSrcLabel == "" {
										arcSrcLabel = "关联孔板"
									}
									interact.ArcConnect(
										tok.Tokens,
										arcTargetSig,
										interact.WithArcLabel("溯源连线 "+arcSrcLabel),
										interact.WithArcSource(arcSrcLabel, 6, 10),
										interact.WithArcCanvas(40, 20),
										interact.WithArcTargets([]interact.ArcTarget{
											{ID: moduleID, Label: title, X: 34, Y: 10, Valid: true},
										}),
										interact.WithArcLocked(true),
										interact.WithArcController(v.ensureInteractController()),
									)
								}
								chipRow := ui.Row().Key(fmt.Sprintf("calc-link:%s:%d", moduleID, idx)).
									Style(mygostyle.Width(valBoxW), mygostyle.NoShrink(true), mygostyle.Padding(float32(tok.Spacing4)*0.6, float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.AccentSoftBg), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Accent.Alpha(0.35)), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4)))
								chipRow.Children(func() {
									ui.Icon(lucide.Link2()).Style(mygostyle.Width(float32(tok.Spacing12)), mygostyle.Height(float32(tok.Spacing12)), mygostyle.TextColor(tok.Accent), mygostyle.NoShrink(true))
									ui.Text(dispVal).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Accent), mygostyle.FontFeatures("tnum"), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"), mygostyle.Grow(1), mygostyle.MinWidth(0))
									if !v.ReadOnly {
										unlinkSz := float32(tok.Spacing16)
										if mobileCalc {
											unlinkSz = float32(tok.Spacing24) + float32(tok.Spacing4)
										}
										unlinkBtn := ui.ButtonBase().Key(fmt.Sprintf("calc-unlink:%s:%d", moduleID, idx)).
											Style(mygostyle.Width(unlinkSz), mygostyle.Height(unlinkSz), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Hover(mygostyle.Background(tok.Accent.Alpha(0.15)))).Label("解除联动")
										unlinkBtn.Children(func() {
											ui.Icon(lucide.X()).Style(mygostyle.Width(float32(tok.Spacing12)), mygostyle.Height(float32(tok.Spacing12)), mygostyle.TextColor(tok.Accent))
										})
										unlinkBtn.OnClick(func() {
											next := cloneRowsSlice(rows)
											// Unlink cleanly to current resolved numeric value so user never loses the number!
											fallbackNum := 0.0
											if idx < len(res.Rows) {
												fallbackNum = res.Rows[idx].Amount
											}
											next[idx]["value"] = round4(fallbackNum)
											v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
										})
									}
								})
								if linkTip != "" {
									components.Tooltip(chipRow, linkTip)
								}
							} else {
								ui.Box().Style(mygostyle.Width(valBoxW), mygostyle.NoShrink(true), mygostyle.Padding(float32(tok.Spacing4)*0.6, float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Surface), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.BorderStrong.Alpha(0.55))).Children(func() {
									if !v.ReadOnly {
										vKey := fmt.Sprintf("calc_v:%s:%d", moduleID, idx)
										vBuf := v.ensureWidgetDraft(vKey, valStr)
										tb := BorderlessTextInput(tok, vBuf, float32(tok.TextData), true, "输入数值").Keyboard(ui.KeyboardDecimal)
										tb.Style(mygostyle.FontFeatures("tnum"))
										v.bindDraftInput(tb, vBuf, valStr, func(val string) {
											next := cloneRowsSlice(rows)
											if num, err := strconv.ParseFloat(val, 64); err == nil {
												next[idx]["value"] = num
											} else {
												next[idx]["value"] = val
											}
											v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
										})
									} else {
										ui.Text(dispVal).Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Text), mygostyle.FontFeatures("tnum"), mygostyle.SingleLine(true))
									}
								})
							}

							// Unit pill / input
							ui.Box().Style(mygostyle.Width(unitBoxW), mygostyle.NoShrink(true)).Children(func() {
								if editableDesign {
									ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing4)*0.6, float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Elevated), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Border.Alpha(0.7))).Children(func() {
										uKey := fmt.Sprintf("calc_u:%s:%d", moduleID, idx)
										uBuf := v.ensureWidgetDraft(uKey, runit)
										ut := BorderlessTextInput(tok, uBuf, float32(tok.TextMeta), false, "单位")
										ut.Style(mygostyle.TextColor(tok.TextMuted))
										v.bindDraftInput(ut, uBuf, runit, func(val string) {
											next := cloneRowsSlice(rows)
											next[idx]["unit"] = val
											v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
										})
									})
								} else {
									ui.Text(DisplayUnit(runit)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted), mygostyle.SingleLine(true))
								}
							})

							if editableDesign && len(inputIdxs) > 1 {
								delAttrs := []mygostyle.Attr{
									mygostyle.Width(float32(tok.Spacing24)),
									mygostyle.NoShrink(true),
									ui.Animate(&ui.Transition{Animation: theme.MotionMicroFade, Opacity: true}),
								}
								if v.MobileCompact {
									delAttrs = append(delAttrs, mygostyle.Opacity(1))
								} else {
									delAttrs = append(delAttrs,
										mygostyle.Opacity(0),
										mygostyle.GroupHover(mygostyle.Opacity(1)),
										mygostyle.GroupFocusWithin(mygostyle.Opacity(1)),
									)
								}
								delWrap := ui.Box().Key(fmt.Sprintf("calc-del:%s:%d", moduleID, idx)).Style(delAttrs...)
								delWrap.Children(func() {
									compactIconButton(lucide.X(), "删除变量", components.ButtonGhost).OnClick(func() {
										next := removeSliceIndex(rows, idx)
										v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
									})
								})
							}
						})
					}
					if cols == 2 {
						for i := 0; i < len(inputIdxs); i += 2 {
							end := i + 2
							if end > len(inputIdxs) {
								end = len(inputIdxs)
							}
							ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
								for j := i; j < end; j++ {
									renderInputRow(inputIdxs[j])
								}
								if end-i == 1 {
									ui.Box().Style(mygostyle.Grow(1), mygostyle.MinWidth(0))
								}
							})
						}
					} else {
						for _, idx := range inputIdxs {
							renderInputRow(idx)
						}
					}
				}
			})
		})
	})
}

func (v *View) applyQuantityScratch(moduleID string, data map[string]any, field string) {
	if val, ok := v.calcScratchFloat(moduleID, field); ok && val > 0 {
		if qm, ok := data[field].(map[string]any); ok {
			copyMap := make(map[string]any, len(qm))
			for k, mv := range qm {
				copyMap[k] = mv
			}
			copyMap["value"] = val
			data[field] = copyMap
		}
	}
}

func (v *View) calcScratchFloat(moduleID, field string) (float64, bool) {
	if v.calcScratch == nil || v.calcScratch[moduleID] == nil {
		return 0, false
	}
	ptr := v.calcScratch[moduleID][field]
	if ptr == nil || strings.TrimSpace(*ptr) == "" {
		return 0, false
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(*ptr), 64)
	return f, err == nil
}

func (v *View) ensureCalcScratch(moduleID, field, initVal string) *string {
	if v.calcScratch == nil {
		v.calcScratch = map[string]map[string]*string{}
	}
	if v.calcScratch[moduleID] == nil {
		v.calcScratch[moduleID] = map[string]*string{}
	}
	if v.calcScratch[moduleID][field] == nil {
		s := initVal
		v.calcScratch[moduleID][field] = &s
	}
	return v.calcScratch[moduleID][field]
}

func (v *View) renderCalcQtyInput(moduleID string, data map[string]any, field, label string) {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	qv, qu, _ := quantityParts(data[field])
	buf := v.ensureCalcScratch(moduleID, field, formatNumber(qv))
	sig := stringSignalFromPtr(v, "calc_sc:"+moduleID+":"+field, buf)
	colAttrs := []mygostyle.Attr{mygostyle.Gap(float32(tok.Spacing4))}
	if isMobileAsterdocViewport(v) {
		colAttrs = append(colAttrs, mygostyle.Width(mygostyle.Fill))
	} else {
		colAttrs = append(colAttrs, mygostyle.Width(float32(tok.Spacing48)*2.5))
	}
	ui.Column().Style(colAttrs...).Children(func() {
		ui.Text(label+" ("+qu+")").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
		tb := components.TextBox(sig, components.TextBoxOptions{}).Keyboard(ui.KeyboardDecimal)
		tb.Style(mygostyle.Width(mygostyle.Fill))
	})
}

func (v *View) renderCalcNumInput(moduleID, field, label string, raw any) {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	n, _ := numericValue(raw)
	buf := v.ensureCalcScratch(moduleID, field, formatNumber(n))
	sig := stringSignalFromPtr(v, "calc_sc:"+moduleID+":"+field, buf)
	kb := ui.KeyboardDecimal
	if field == "steps_count" {
		kb = ui.KeyboardNumber
	}
	colAttrs := []mygostyle.Attr{mygostyle.Gap(float32(tok.Spacing4))}
	if isMobileAsterdocViewport(v) {
		colAttrs = append(colAttrs, mygostyle.Width(mygostyle.Fill))
	} else {
		colAttrs = append(colAttrs, mygostyle.Width(float32(tok.Spacing48)*2.2))
	}
	ui.Column().Style(colAttrs...).Children(func() {
		ui.Text(label).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
		tb := components.TextBox(sig, components.TextBoxOptions{}).Keyboard(kb)
		tb.Style(mygostyle.Width(mygostyle.Fill))
	})
}

func (v *View) calcScratchString(moduleID, field string) (string, bool) {
	if v.calcScratch == nil || v.calcScratch[moduleID] == nil {
		return "", false
	}
	ptr := v.calcScratch[moduleID][field]
	if ptr == nil {
		return "", false
	}
	return strings.TrimSpace(*ptr), true
}

func (v *View) renderCalcTextInput(moduleID, field, label, initVal string, width float32) {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	buf := v.ensureCalcScratch(moduleID, field, initVal)
	sig := stringSignalFromPtr(v, "calc_sc:"+moduleID+":"+field, buf)
	colAttrs := []mygostyle.Attr{mygostyle.Gap(float32(tok.Spacing4))}
	if isMobileAsterdocViewport(v) {
		colAttrs = append(colAttrs, mygostyle.Width(mygostyle.Fill))
	} else {
		colAttrs = append(colAttrs, mygostyle.Width(width))
	}
	ui.Column().Style(colAttrs...).Children(func() {
		ui.Text(label).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
		tb := components.TextBox(sig, components.TextBoxOptions{})
		tb.Style(mygostyle.Width(mygostyle.Fill))
	})
}

func wave2SerialHasTopConc(data map[string]any) bool {
	inMap, _ := data["inputs"].(map[string]any)
	if inMap == nil {
		return false
	}
	_, ok := inMap["top_conc"]
	return ok
}
func wave2SerialSig(inMap map[string]any) string {
	return fmt.Sprintf("%v|%v|%v|%v|%v|%v|%s|%s|%v", inMap["top_conc"], inMap["dilution_factor"], inMap["steps_count"], inMap["step_volume_ul"], inMap["dead_volume_ul"], inMap["include_zero"], textValue(inMap, "conc_unit"), textValue(inMap, "mode"), inMap["stock_conc"])
}
func serialDilutionVolumeUL(raw any) (float64, bool) {
	val, unit, err := quantityParts(raw)
	if err != nil || val <= 0 {
		return 0, false
	}
	if conv, ok, _ := corescimath.Convert(val, unit, "uL"); ok && conv > 0 {
		return conv, true
	}
	return val, true
}

func normalizeSerialDilutionInputs(data map[string]any) map[string]any {
	inMap := cloneStringAnyMap(calcInputsMap(data))
	factor := numOrDefault(inMap["dilution_factor"], numOrDefault(data["dilution_factor"], 2))
	if factor <= 1 {
		factor = 2
	}
	if !wave2SerialHasTopConc(data) {
		if stockVal, stockUnit, err := quantityParts(data["stock"]); err == nil && stockVal > 0 {
			inMap["top_conc"] = stockVal
			if textValue(inMap, "conc_unit") == "" && stockUnit != "" {
				inMap["conc_unit"] = stockUnit
			}
		} else {
			inMap["top_conc"] = numOrDefault(data["top_conc"], 100)
		}
	}
	if textValue(inMap, "conc_unit") == "" {
		inMap["conc_unit"] = firstNonEmpty(textValue(data, "conc_unit"), "µM")
	}
	if _, ok := inMap["dilution_factor"]; !ok {
		inMap["dilution_factor"] = factor
	}
	if _, ok := inMap["steps_count"]; !ok {
		if sc, ok2 := inMap["step_count"]; ok2 {
			inMap["steps_count"] = sc
		} else if sc, ok3 := data["steps_count"]; ok3 {
			inMap["steps_count"] = sc
		} else if sc, ok4 := data["step_count"]; ok4 {
			inMap["steps_count"] = sc
		} else {
			inMap["steps_count"] = 6
		}
	}
	if _, ok := inMap["step_volume_ul"]; !ok {
		if vpuUL, okV := serialDilutionVolumeUL(data["volume_per_unit"]); okV {
			inMap["step_volume_ul"] = vpuUL
		} else if trUL, okT := serialDilutionVolumeUL(data["transfer_volume"]); okT {
			inMap["step_volume_ul"] = trUL * factor
		} else {
			inMap["step_volume_ul"] = numOrDefault(data["step_volume_ul"], 200)
		}
	}
	if _, ok := inMap["dead_volume_ul"]; !ok {
		inMap["dead_volume_ul"] = numOrDefault(data["dead_volume_ul"], 0)
	}
	if _, ok := inMap["include_zero"]; !ok {
		inMap["include_zero"] = boolValue(data, "include_zero")
	}
	if strings.TrimSpace(textValue(inMap, "mode")) == "" {
		dm := strings.TrimSpace(textValue(data, "mode"))
		if dm == "equal_volume_discard" || dm == "minimal_waste" {
			inMap["mode"] = dm
		} else {
			inMap["mode"] = "equal_volume_discard"
		}
	}
	if _, ok := inMap["stock_conc"]; !ok {
		if sc, okS := data["stock_conc"]; okS {
			inMap["stock_conc"] = sc
		}
	}
	return inMap
}

func localizeSerialDilutionError(msg string) string {
	m := strings.TrimSpace(msg)
	if m == "" {
		return ""
	}
	switch {
	case strings.Contains(m, "TopConc must be > 0"):
		return "起始最高浓度必须大于 0"
	case strings.Contains(m, "DilutionFactor must be > 1"):
		return "梯度稀释倍数必须大于 1"
	case strings.Contains(m, "Steps must be >= 2"):
		return "稀释级数至少为 2 级"
	case strings.Contains(m, "TargetStepVolumeUL must be > 0"):
		return "每级目标可用体积必须大于 0 µL"
	case strings.Contains(m, "DeadVolumeUL must be >= 0"):
		return "死体积不能为负数"
	case strings.Contains(m, "Replicates must be >= 1"):
		return "复孔数至少为 1"
	case strings.Contains(m, "must be finite"):
		return "梯度稀释参数必须为有效有限数值"
	case strings.Contains(m, "unsupported serial dilution mode"):
		return "不支持的梯度稀释计算模式"
	default:
		return "梯度稀释参数待修正，请检查浓度、稀释倍数与体积输入"
	}
}

func (v *View) renderWave2SerialDilutionCalculator(tok theme.Tokens, moduleID, title string, data map[string]any) {
	inMap := normalizeSerialDilutionInputs(data)
	topConc := numOrDefault(inMap["top_conc"], 100)
	factor := numOrDefault(inMap["dilution_factor"], 2)
	stepsVal := numOrDefault(inMap["steps_count"], 6)
	if _, has := inMap["steps_count"]; !has {
		stepsVal = numOrDefault(inMap["step_count"], stepsVal)
	}
	vol := numOrDefault(inMap["step_volume_ul"], 200)
	dead := numOrDefault(inMap["dead_volume_ul"], 0)
	unit := firstNonEmpty(textValue(inMap, "conc_unit"), "µM")
	mode := textValue(inMap, "mode")
	if mode != "equal_volume_discard" && mode != "minimal_waste" {
		mode = "equal_volume_discard"
	}
	stockConc := numOrDefault(inMap["stock_conc"], 0)
	incZero := boolValue(inMap, "include_zero")
	sdCheck := corescimath.ComputeSerialDilution(corescimath.SerialDilutionInput{TopConc: topConc, ConcUnit: unit, StockConc: stockConc, Mode: mode, DilutionFactor: factor, Steps: int(stepsVal), IncludeZero: incZero, TargetStepVolumeUL: vol, DeadVolumeUL: dead, Replicates: 1})
	editableDesign := v.Mode == ModeDesign && !v.ReadOnly && v.Can(PermDocumentEdit)
	if v.vizSerialStates == nil {
		v.vizSerialStates = map[string]*vizui.SerialDilutionBlockState{}
		v.vizSerialSigs = map[string]string{}
	}
	sig := wave2SerialSig(inMap)
	st := v.vizSerialStates[moduleID]
	if st == nil {
		st = vizui.NewSerialDilutionBlockState(title, topConc, factor, int(stepsVal), vol)
		st.ID = moduleID
		st.ConcUnit = unit
		st.Mode = mode
		st.StockConc = stockConc
		st.DeadVolumeUL = dead
		st.IncludeZero = incZero
		st.SyncDraftsFromModel()
		v.vizSerialStates[moduleID] = st
		v.vizSerialSigs[moduleID] = sig
	} else if v.vizSerialSigs[moduleID] != sig {
		st.ID = moduleID
		st.ConcUnit = unit
		st.Mode = mode
		st.StockConc = stockConc
		st.SyncFromExternal(topConc, factor, int(stepsVal), vol, dead, incZero)
		v.vizSerialSigs[moduleID] = sig
	}
	st.ID = moduleID
	if !sdCheck.Valid {
		st.ValidationErr = localizeSerialDilutionError(sdCheck.ErrorMsg)
	} else {
		st.ValidationErr = ""
	}
	st.Title = title
	st.ReadOnly = v.ReadOnly || !editableDesign
	st.OnChange = func() {
		nextInputs := cloneStringAnyMap(inMap)
		nextInputs["top_conc"] = st.TopConc
		nextInputs["conc_unit"] = st.ConcUnit
		nextInputs["mode"] = st.Mode
		if st.StockConc > 0 {
			nextInputs["stock_conc"] = st.StockConc
		} else {
			delete(nextInputs, "stock_conc")
		}
		nextInputs["dilution_factor"] = st.DilutionFactor
		nextInputs["steps_count"] = st.StepCount
		nextInputs["step_volume_ul"] = st.StepVolumeUL
		nextInputs["dead_volume_ul"] = st.DeadVolumeUL
		nextInputs["include_zero"] = st.IncludeZero
		v.vizSerialSigs[moduleID] = wave2SerialSig(nextInputs)
		v.emitModuleSelfEdit(moduleID, map[string]any{"inputs": nextInputs})
	}
	vizui.RenderSerialDilutionBlock(tok.Tokens, st, isMobileAsterdocViewport(v))
}
func (v *View) renderWave2StandardCurveCalculator(tok theme.Tokens, moduleID, title string, data map[string]any) {
	inMap := calcInputsMap(data)
	model := normalizeStdModel(firstNonEmpty(textValue(inMap, "model"), "ols"))
	canonModel := string(model)
	stdPts := parseStandardPoints(inMap)
	fit := coreanalysis.FitStandardCurve(stdPts, model)
	var specs []vizui.StandardPointSpec
	var validIdx []int
	for i, praw := range mapSlice(inMap["points"]) {
		x, y, ok := pointXY(praw)
		if !ok {
			continue
		}
		excl := boolValue(praw, "excluded")
		if _, hasInc := praw["included"]; hasInc && !boolValue(praw, "included") {
			excl = true
		}
		lbl := firstNonEmpty(textValue(praw, "label"), fmt.Sprintf("P%d", i+1))
		specs = append(specs, vizui.StandardPointSpec{Label: lbl, X: x, Y: y, Included: !excl, Excluded: excl})
		validIdx = append(validIdx, i)
	}
	var unkSpecs []vizui.UnknownReadoutSpec
	for _, u := range coreanalysis.BackCalculateUnknowns(fit, parseUnknownInputs(inMap)) {
		unkSpecs = append(unkSpecs, vizui.UnknownReadoutSpec{Label: u.SampleID, Signal: u.Signal, Conc: u.UndilutedConc, Flag: u.RangeFlag})
	}
	eqText := ""
	if fit.Converged {
		if model == coreanalysis.StandardCurve4PL {
			eqText = fmt.Sprintf("4PL: Top=%s · Bot=%s · EC50=%s · h=%s",
				formatNumber(round4(fit.Top)), formatNumber(round4(fit.Bottom)),
				formatNumber(round4(fit.EC50)), formatNumber(round4(fit.HillSlope)))
		} else {
			eqText = fmt.Sprintf("y = %s·x + %s", formatNumber(round4(fit.Slope)), formatNumber(round4(fit.Intercept)))
		}
	}
	var curveSamples []vizui.CurvePlotPoint
	for _, cs := range fit.CurveSamples {
		curveSamples = append(curveSamples, vizui.CurvePlotPoint{X: cs.X, Y: cs.Y})
	}
	hasAccepted := fit.HasAcceptedRange
	st := &vizui.StandardCurveBlockState{
		Title: title, Metric: textValue(inMap, "metric"), Unit: textValue(inMap, "x_unit"),
		Model: canonModel, Converged: fit.Converged, ConvergenceErr: fit.ErrorMsg,
		R2: fit.R2, RMSE: fit.RMSE, CalibrationMin: fit.CalibrationMin, CalibrationMax: fit.CalibrationMax,
		HasAcceptedRange: &hasAccepted, LLOQ: fit.LLOQ, ULOQ: fit.ULOQ, EquationText: eqText,
		Points: specs, Unknowns: unkSpecs, ReadOnly: v.ReadOnly,
		CurveSamples: curveSamples, Residuals: fit.ResidualsAligned(stdPts), RelativeErrorsPct: fit.RelativeErrorsPct,
		Top: fit.Top, Bottom: fit.Bottom, EC50: fit.EC50, HillSlope: fit.HillSlope,
		AmbiguousFit: fit.AmbiguousFit, FitWarnings: fit.FitWarnings,
	}
	st.OnModelChange = func(m string) {
		nextInputs := cloneStringAnyMap(inMap)
		nextInputs["model"] = string(normalizeStdModel(m))
		v.emitAnyModuleEdit(moduleID, map[string]any{"inputs": nextInputs})
	}
	st.OnTogglePoint = func(idx int) {
		if idx >= 0 && len(validIdx) > idx {
			nextInputs := cloneStringAnyMap(inMap)
			pts := mapSlice(nextInputs["points"])
			rawIdx := validIdx[idx]
			if rawIdx >= 0 && len(pts) > rawIdx {
				pm := cloneStringAnyMap(pts[rawIdx])
				pm["excluded"] = st.Points[idx].Excluded
				pm["included"] = st.Points[idx].Included
				pts[rawIdx] = pm
				nextInputs["points"] = pts
				v.emitAnyModuleEdit(moduleID, map[string]any{"inputs": nextInputs})
			}
		}
	}
	vizui.RenderStandardCurveBlock(tok.Tokens, st, isMobileAsterdocViewport(v))
}
func (v *View) renderWave2DoseResponseCalculator(tok theme.Tokens, moduleID, title string, data map[string]any) {
	inMap := calcInputsMap(data)
	curveMode := firstNonEmpty(textValue(inMap, "curve_mode"), "dose_response")
	st := &vizui.DoseResponseBlockState{Title: title, Mode: curveMode, XLabel: firstNonEmpty(textValue(inMap, "x_label"), "浓度"), YLabel: firstNonEmpty(textValue(inMap, "y_label"), "响应"), ReadOnly: v.ReadOnly, Arms: nil}
	st.OnToggleMode = func(m string) {
		nextInputs := cloneStringAnyMap(inMap)
		nextInputs["curve_mode"] = m
		v.emitAnyModuleEdit(moduleID, map[string]any{"inputs": nextInputs})
	}
	if curveMode == "kinetic" {
		var tsPts []coreanalysis.TimeSeriesPoint
		var groupOrder []string
		seenG := map[string]bool{}
		for _, arm := range mapSlice(inMap["arms"]) {
			gname := firstNonEmpty(textValue(arm, "group_name"), textValue(arm, "group"), "组")
			if !seenG[gname] {
				seenG[gname] = true
				groupOrder = append(groupOrder, gname)
			}
			for _, praw := range mapSlice(arm["points"]) {
				xv, yv, ok := pointXY(praw)
				if ok {
					tsPts = append(tsPts, coreanalysis.TimeSeriesPoint{Group: gname, Time: xv, TimeUnit: textValue(praw, "time_unit"), Value: yv, Excluded: boolValue(praw, "excluded")})
				}
			}
		}
		byGroup := map[string][]vizui.DoseSummarySpec{}
		for _, sp := range coreanalysis.AggregateTimeSeries(tsPts) {
			xl := formatNumber(round4(sp.Time))
			if u := strings.TrimSpace(sp.TimeUnit); u != "" {
				xl += " " + u
			}
			byGroup[sp.Group] = append(byGroup[sp.Group], vizui.DoseSummarySpec{XLabel: xl, XVal: sp.Time, N: sp.N, Mean: sp.Mean, SD: sp.SD, SEM: sp.SEM})
		}
		for gi, gname := range groupOrder {
			st.Arms = append(st.Arms, vizui.DoseResponseArm{GroupName: gname, ColorIdx: gi, Converged: true, IC50Text: "动力学聚合", Points: byGroup[gname]})
		}
	} else {
		for ai, arm := range mapSlice(inMap["arms"]) {
			gname := firstNonEmpty(textValue(arm, "group_name"), textValue(arm, "group"), fmt.Sprintf("臂%d", ai+1))
			var dpts []coreanalysis.DosePoint
			for _, praw := range mapSlice(arm["points"]) {
				xv, yv, ok := pointXY(praw)
				if ok {
					dpts = append(dpts, coreanalysis.DosePoint{Dose: xv, Response: yv, Group: gname, Excluded: boolValue(praw, "excluded")})
				}
			}
			dr := coreanalysis.AnalyzeDoseResponse(dpts, gname)
			wa := vizui.DoseResponseArm{GroupName: gname, ColorIdx: ai, Converged: dr.Converged, ConvergenceErr: dr.ConvergenceError, R2: dr.R2}
			if dr.IC50 != nil {
				wa.IC50Text = formatNumber(round4(*dr.IC50))
			}
			for _, sp := range dr.Summary {
				wa.Points = append(wa.Points, vizui.DoseSummarySpec{XLabel: formatNumber(round4(sp.Dose)), XVal: sp.Dose, N: sp.N, Mean: sp.Mean, SD: sp.SD, SEM: sp.SEM, FittedY: sp.FittedResponse})
			}
			for _, cs := range dr.CurveSamples {
				wa.CurveSamples = append(wa.CurveSamples, vizui.CurvePlotPoint{X: cs.X, Y: cs.Y})
			}
			wa.Bottom = dr.Bottom
			wa.Top = dr.Top
			wa.HillSlope = dr.HillSlope
			wa.HasParams = dr.Converged
			wa.IC50Type = dr.IC50Type
			wa.ExtrapolatedIC50 = dr.ExtrapolatedIC50
			wa.IncompletePlateau = dr.IncompletePlateau
			wa.AmbiguousFit = dr.AmbiguousFit
			if ai == 0 {
				st.CurveSamples = append(st.CurveSamples, wa.CurveSamples...)
				st.Bottom = dr.Bottom
				st.Top = dr.Top
				st.HillSlope = dr.HillSlope
				st.HasParams = dr.Converged
				st.IC50Type = dr.IC50Type
				st.ExtrapolatedIC50 = dr.ExtrapolatedIC50
				st.IncompletePlateau = dr.IncompletePlateau
				st.AmbiguousFit = dr.AmbiguousFit
			}
			st.Arms = append(st.Arms, wa)
		}
	}
	vizui.RenderDoseResponseBlock(tok.Tokens, st, isMobileAsterdocViewport(v))
}
func calcModeLabel(mode string) string {
	switch mode {
	case "dilution":
		return "稀释 C1V1=C2V2"
	case "group_mastermix":
		return "分组母液混配"
	case "serial_dilution":
		return "梯度稀释"
	case "sample_normalize":
		return "样本归一化"
	case "formula":
		return "自由公式"
	case "seeding":
		return "细胞计数与接种"
	case "ratio_dilution":
		return "比例工作液配制"
	case "standard_curve":
		return "标准曲线拟合与反算"
	case "dose_response":
		return "剂量响应 / IC50 曲线"
	default:
		return mode
	}
}

func (v *View) renderTimer(data map[string]any) {
	c := ui.Current()
	tok := theme.GetTokens(ui.Untrack(c.Theme))
	moduleID := textValue(data, "id")
	title := firstNonEmpty(textValue(data, "title"), "实验计时与周期")
	mode := textValue(data, "mode")
	editableDesign := v.Mode == ModeDesign && !v.ReadOnly && v.Can(PermDocumentEdit)
	interactiveRun := v.Mode == ModeRun && !v.ReadOnly && v.OnTimerAction != nil

	if coreasterdoc.IsProportionalTimelineTimer(data) {
		v.renderProportionalTimeline(tok, data, editableDesign)
		return
	}
	if coreasterdoc.IsThermocyclerTimer(data) {
		v.renderThermocycler(tok, data, editableDesign)
		return
	}
	if coreasterdoc.IsScheduleCalendarTimer(data) {
		v.renderScheduleCalendar(tok, data, editableDesign)
		return
	}
	if v.UnifiedLive {
		v.renderUnifiedTimer(tok, moduleID, title, mode, data, editableDesign)
		return
	}

	plannedSec, spanSec, _ := timerBudgetSec(data)
	rt, hasRT := v.TimerStates[moduleID]
	displaySec := plannedSec
	if displaySec == 0 {
		displaySec = spanSec
	}
	statusText := "待启动"
	if hasRT {
		if rt.RemainingS > 0 {
			displaySec = rt.RemainingS
		} else if rt.AccumulatedS > 0 {
			displaySec = rt.AccumulatedS
		}
		if rt.Status != "" {
			statusText = timerStatusLabel(rt.Status)
		}
	}

	moduleCardFrame(v, lucide.Timer(), title, timerModeLabel(mode), nil, func() {
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing12))).Children(func() {
				if hasRT && (rt.Status == "running" || rt.Status == "paused") {
					var frac float32
					if plannedSec > 0 {
						el := plannedSec - rt.RemainingS
						if rt.AccumulatedS > el {
							el = rt.AccumulatedS
						}
						frac = float32(el) / float32(plannedSec)
					} else if rt.AccumulatedS > 0 {
						frac = float32(rt.AccumulatedS%60) / 60.0
					}
					geo.ProgressRing(
						tok.Tokens,
						frac,
						geo.WithProgressStyle(geo.StyleRing),
						geo.WithProgressSize(16),
						geo.WithCountdownWarn(rt.Status == "paused" || (plannedSec > 0 && frac >= 0.85)),
						geo.WithProgressLabel("计时进度"),
					)
				}
				ui.Text(formatClockHMS(displaySec)).Style(mygostyle.FontSize(float32(tok.TextPage)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Text), mygostyle.FontFeatures("tnum"))
				inlineBadge(statusText)
				if mode == "cycle" {
					rounds := int(numOrZero(data["rounds"]))
					if rounds < 1 {
						rounds = 1
					}
					curRound := 1
					if hasRT && rt.RoundIndex > 0 {
						curRound = rt.RoundIndex + 1
					}
					inlineBadge(fmt.Sprintf("第 %d / %d 轮", curRound, rounds), components.BadgeAccent)
				}
				if mode == "window" {
					if anchor := textValue(data, "anchor"); anchor != "" {
						ui.Text("相对锚点 · "+anchor).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
					} else if win := textValue(data, "schedule_window"); win != "" {
						ui.Text("时间窗 · "+win).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
					}
				}
			})

			if mode == "cycle" {
				phases := mapSlice(data["phases"])
				ui.Row().Style(mygostyle.Wrap(true), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
					for pIdx, ph := range phases {
						pname := textValue(ph, "name")
						psec := quantitySeconds(ph["duration"])
						active := hasRT && rt.PhaseIndex == pIdx
						bg := tok.Elevated
						fg := tok.TextMuted
						if active {
							bg = tok.AccentSoftBg
							fg = tok.Accent
						}
						ui.Row().Style(mygostyle.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(bg), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Border), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Text(pname).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(fg))
							if psec > 0 {
								ui.Text(formatClockHMS(psec)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(fg), mygostyle.FontFeatures("tnum"))
							} else {
								ui.Text("手动推进").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(fg))
							}
						})
					}
				})
			}

			if editableDesign {
				qRaw := data["duration"]
				if mode == "window" && data["offset"] != nil {
					qRaw = data["offset"]
				}
				qv, qu, qErr := quantityParts(qRaw)
				if qErr != nil || qu == "" {
					qv, qu = 10, "min"
				}
				roundsInit := int(numOrZero(data["rounds"]))
				if roundsInit < 1 {
					roundsInit = 1
				}
				tmMode := v.ensureWidgetDraft("tm:"+moduleID+":mode", firstNonEmpty(mode, "countdown"))
				if *tmMode != mode && mode != "" {
					*tmMode = mode
				}
				tmVal := v.ensureWidgetDraft("tm:"+moduleID+":val", formatNumber(qv))
				tmUnit := v.ensureWidgetDraft("tm:"+moduleID+":unit", qu)
				tmRounds := v.ensureWidgetDraft("tm:"+moduleID+":rounds", strconv.Itoa(roundsInit))
				tmModeSig := stringSignalFromPtr(v, "tm:"+moduleID+":mode", tmMode)
				ui.Watch(tmModeSig.Get, func(cur, _ string) {
					if cur != mode {
						*tmMode = cur
						v.emitAnyModuleEdit(moduleID, map[string]any{"mode": cur})
					}
				})
				tmValSig := stringSignalFromPtr(v, "tm:"+moduleID+":val", tmVal)
				tmUnitSig := stringSignalFromPtr(v, "tm:"+moduleID+":unit", tmUnit)
				tmRoundsSig := stringSignalFromPtr(v, "tm:"+moduleID+":rounds", tmRounds)
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8)), mygostyle.Padding(float32(tok.Spacing4), 0, 0, 0)).Children(func() {
					ui.Text("模式").Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.TextColor(tok.TextMuted))
					tSel := ui.SelectBase(tmModeSig)
					StyleSelectQuiet(tok, tSel)
					tSel.Trigger.Children(func() {
						ui.Text(func() string { return timerModeLabel(tmModeSig.Get()) }).Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.TextColor(tok.Text))
						renderSelectChevron(tok, tSel)
					})
					tSel.Popup(func(panel ui.Element) {
						StyleSelectPopupPanel(tok, panel)
						curTmMode := tmModeSig.Peek()
						for _, opt := range []string{"countdown", "stopwatch", "cycle", "window"} {
							opt := opt
							item := tSel.Item(opt)
							StyleSelectOptionItem(tok, item, curTmMode == opt)
							item.Children(func() {
								ui.Text(timerModeLabel(opt)).Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.TextColor(tok.Text))
							})
						}
					})
					ui.DynamicOn(tmModeSig.Get, func(curMode string) {
						if curMode != "stopwatch" && curMode != "cycle" {
							ui.Box().Style(mygostyle.Width(float32(tok.Spacing48) * 1.5)).Children(func() {
								components.TextBox(tmValSig, components.TextBoxOptions{Placeholder: "数值"}).Keyboard(ui.KeyboardDecimal)
							})
							uSel := ui.SelectBase(tmUnitSig)
							StyleSelectQuiet(tok, uSel)
							uSel.Trigger.Children(func() {
								ui.Text(tmUnitSig.Get).Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.TextColor(tok.Text))
								renderSelectChevron(tok, uSel)
							})
							uSel.Popup(func(panel ui.Element) {
								StyleSelectPopupPanel(tok, panel)
								curUnit := tmUnitSig.Peek()
								for _, opt := range []string{"s", "min", "h", "d"} {
									opt := opt
									item := uSel.Item(opt)
									StyleSelectOptionItem(tok, item, curUnit == opt)
									item.Children(func() {
										ui.Text(opt).Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.TextColor(tok.Text))
									})
								}
							})
						}
						if curMode == "cycle" {
							ui.Text("轮数").Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.TextColor(tok.TextMuted))
							ui.Box().Style(mygostyle.Width(float32(tok.Spacing48) * 1.2)).Children(func() {
								components.TextBox(tmRoundsSig, components.TextBoxOptions{Placeholder: "轮数"}).Keyboard(ui.KeyboardNumber)
							})
						}
					})
					ui.Spacer()
					components.Button("保存计时设定", components.ButtonSecondary).OnClick(func() {
						curMode := tmModeSig.Peek()
						props := map[string]any{"mode": curMode}
						numVal, err := strconv.ParseFloat(strings.TrimSpace(tmValSig.Peek()), 64)
						if err != nil || numVal <= 0 {
							numVal = 10
						}
						switch curMode {
						case "window":
							props["offset"] = map[string]any{"value": numVal, "unit": tmUnitSig.Peek()}
						case "cycle":
							rCnt, _ := strconv.Atoi(strings.TrimSpace(tmRoundsSig.Peek()))
							if rCnt < 1 {
								rCnt = 1
							}
							props["rounds"] = rCnt
						case "countdown":
							props["duration"] = map[string]any{"value": numVal, "unit": tmUnitSig.Peek()}
						}
						v.emitAnyModuleEdit(moduleID, props)
					})
				})
			}

			if interactiveRun {
				ui.Row().Style(mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
					iconButton(lucide.Play(), "开始", components.ButtonSecondary).OnClick(func() {
						v.OnTimerAction(v.StepID, moduleID, "start")
					})
					iconButton(lucide.Pause(), "暂停", components.ButtonOutline).OnClick(func() {
						v.OnTimerAction(v.StepID, moduleID, "pause")
					})
					if mode == "cycle" {
						iconButton(lucide.SkipForward(), "下一阶段", components.ButtonOutline).OnClick(func() {
							v.OnTimerAction(v.StepID, moduleID, "advance")
						})
					}
					iconButton(lucide.Check(), "完成", components.ButtonOutline).OnClick(func() {
						v.OnTimerAction(v.StepID, moduleID, "complete")
					})
				})
			}
		})
	})
}

func (v *View) renderUnifiedTimer(tok theme.Tokens, moduleID, title, mode string, data map[string]any, editableDesign bool) {
	c := ui.Current()
	mode = firstNonEmpty(mode, "countdown")
	plannedSec, spanSec, _ := timerBudgetSec(data)
	if plannedSec == 0 {
		plannedSec = spanSec
	}

	inlineStatus := strings.ToLower(strings.TrimSpace(textValue(data, "status")))
	if inlineStatus == "" {
		if rt, ok := v.TimerStates[moduleID]; ok && rt.Status != "" {
			inlineStatus = strings.ToLower(strings.TrimSpace(rt.Status))
		} else {
			inlineStatus = "idle"
		}
	}
	baseElapsed := int(numOrZero(data["elapsed_sec"]))
	startedAt, startedAtErr := time.Parse(time.RFC3339, textValue(data, "started_at"))
	elapsedAt := func(now time.Time) int {
		el := baseElapsed
		if inlineStatus == "running" && startedAtErr == nil {
			delta := int(now.Sub(startedAt).Seconds())
			if delta > 0 {
				el += delta
			}
		}
		return el
	}
	liveElapsed := elapsedAt(time.Now())

	isCountdown := mode != "stopwatch" && plannedSec > 0
	displaySecAt := func(now time.Time) int {
		el := elapsedAt(now)
		if isCountdown {
			rem := plannedSec - el
			if rem < 0 {
				return 0
			}
			return rem
		}
		return el
	}
	displaySec := displaySecAt(time.Now())
	var timerTickSig *ui.Signal[time.Time]
	if inlineStatus == "running" {
		timerTickSig = ui.NewSignal(time.Now())
		stopped := false
		ui.OnCleanup(func() { stopped = true })
		var scheduleTimerTick func()
		scheduleTimerTick = func() {
			if stopped {
				return
			}
			c.After(time.Second, func() {
				if stopped {
					return
				}
				timerTickSig.Set(time.Now())
				scheduleTimerTick()
			})
		}
		scheduleTimerTick()
	}

	// UI-04b: Minimalist Apple Clock / Linear / Raycast timer strip:
	// Resting state shows ONLY [Play] [08:00] [Title], hiding mode/value/unit/status form noise
	// inside a lightweight click-on-clock Popover.
	cfgOpen := v.ensureWidgetBool("tm-cfg:" + moduleID)
	cfgOpenSig := boolSignalFromPtr(v, "tm-cfg:"+moduleID, cfgOpen)
	isLabTimerSwipe := v.MobileCompact && !v.ReadOnly && (v.LabMode || v.Mode == ModeRun)
	renderTimerBody := func() {
		isNested := v.StepID != ""
		wrapBg := tok.Surface
		wrapBorder := tok.Border
		targetClockCol := tok.Text
		if isNested {
			wrapBg = mygostyle.Transparent
		}
		if inlineStatus == "running" {
			targetClockCol = tok.Accent
			wrapBg = tok.AccentSoftBg.Alpha(0.55)
			wrapBorder = tok.Accent.Alpha(0.45)
		} else if inlineStatus == "completed" {
			targetClockCol = tok.Success
			wrapBorder = tok.Success.Alpha(0.45)
		}
		var wrapAttrs []mygostyle.Attr
		if isNested {
			padX := float32(0)
			if inlineStatus == "running" {
				padX = float32(tok.Spacing8)
			}
			wrapAttrs = []mygostyle.Attr{
				mygostyle.Width(mygostyle.Fill),
				mygostyle.Padding(float32(tok.Spacing8), padX),
				mygostyle.Radius(float32(tok.ControlRadius)),
				mygostyle.Background(wrapBg),
				mygostyle.Gap(float32(tok.Spacing4)),
			}
		} else {
			wrapAttrs = []mygostyle.Attr{
				mygostyle.Width(mygostyle.Fill),
				mygostyle.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				mygostyle.Radius(float32(tok.ControlRadius)),
				mygostyle.Background(wrapBg),
				mygostyle.BorderWidth(1),
				mygostyle.BorderColor(wrapBorder),
				mygostyle.Gap(float32(tok.Spacing4)),
			}
		}
		if v.MobileCompact {
			wrapAttrs = append(wrapAttrs, mygostyle.MinHeight(float32(tok.Spacing48)), mygostyle.Padding(float32(tok.Spacing8), float32(tok.Spacing12)))
		}
		if isNested {
			ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(1), mygostyle.Background(tok.HairlineDivider))
		}
		timerWrap := ui.Column().Key("live-tm:" + moduleID).Style(wrapAttrs...).Group()
		if isNested {
			timerWrap.Dividers(mygostyle.Rule{Width: 1, Color: tok.HairlineDivider})
		}
		if v.MobileCompact {
			timerWrap.Label("计时行：" + title)
		}
		phases := mapSlice(data["phases"])
		rounds := int(numOrZero(data["rounds"]))
		if rounds < 1 {
			rounds = 1
		}
		anchorVal := textValue(data, "anchor")
		schedWin := textValue(data, "schedule_window")

		timerWrap.Children(func() {
			mobileTimer := isMobileAsterdocViewport(v)
			hasClockAnchor := false
			renderTimerConfigFields := func() {
				qRaw := data["duration"]
				if mode == "window" && data["offset"] != nil {
					qRaw = data["offset"]
				}
				qv, qu, qErr := quantityParts(qRaw)
				if qErr != nil || qu == "" {
					qv, qu = 10, "min"
				}
				ui.Text("计时设置").Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Text))
				tmMode := v.ensureWidgetDraft("tm:"+moduleID+":mode", mode)
				*tmMode = mode
				tmModeSig := ui.NewSignal(mode)
				ui.Watch(tmModeSig.Get, func(cur, _ string) {
					if cur != mode && cur != "" {
						*tmMode = cur
						patch := map[string]any{"mode": cur}
						switch cur {
						case "countdown":
							if qv <= 0 {
								qv, qu = 10, "min"
							}
							patch["duration"] = map[string]any{"value": qv, "unit": qu}
							patch["rounds"] = 1
							patch["round_index"] = 0
							patch["phase_index"] = 0
							patch["anchor"] = ""
							patch["schedule_window"] = ""
							patch["phases"] = []any{}
						case "stopwatch":
							patch["rounds"] = 1
							patch["round_index"] = 0
							patch["phase_index"] = 0
							patch["anchor"] = ""
							patch["schedule_window"] = ""
							patch["phases"] = []any{}
						case "cycle":
							patch["rounds"] = max(1, rounds)
							patch["anchor"] = ""
							patch["schedule_window"] = ""
							if len(phases) == 0 {
								patch["phases"] = []any{
									map[string]any{"name": "阶段 1", "mode": "fixed", "duration": map[string]any{"value": 5, "unit": "min"}},
									map[string]any{"name": "阶段 2", "mode": "fixed", "duration": map[string]any{"value": 10, "unit": "min"}},
								}
							}
						case "window":
							patch["anchor"] = firstNonEmpty(anchorVal, "t0")
							if qv < 0 {
								qv = 0
							}
							patch["offset"] = map[string]any{"value": qv, "unit": firstNonEmpty(qu, "h")}
							patch["rounds"] = 1
							patch["round_index"] = 0
							patch["phase_index"] = 0
							patch["phases"] = []any{}
						}
						v.emitAnyModuleEdit(moduleID, patch)
					}
				})
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text("模式").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted), mygostyle.Width(float32(tok.Spacing48)))
					mSel := ui.SelectBase(tmModeSig)
					StyleSelectQuiet(tok, mSel)
					mSel.Trigger.Children(func() {
						ui.Text(func() string { return timerModeLabel(tmModeSig.Get()) }).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text))
						renderSelectChevron(tok, mSel)
					})
					mSel.Popup(func(p ui.Element) {
						StyleSelectPopupPanel(tok, p)
						curTmMode := tmModeSig.Peek()
						for _, opt := range []string{"countdown", "stopwatch", "cycle", "window"} {
							opt := opt
							item := mSel.Item(opt)
							StyleSelectOptionItem(tok, item, curTmMode == opt)
							item.Children(func() {
								ui.Text(timerModeLabel(opt)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text))
							})
						}
					})
				})
				if mode != "stopwatch" && mode != "cycle" {
					tmVal := v.ensureWidgetDraft("tm:"+moduleID+":val", formatNumber(qv))
					tmUnit := v.ensureWidgetDraft("tm:"+moduleID+":unit", qu)
					tmUnitSig := stringSignalFromPtr(v, "tm:"+moduleID+":unit", tmUnit)
					ui.Watch(tmUnitSig.Get, func(cur, _ string) {
						if cur != qu && cur != "" {
							*tmUnit = cur
							if nv, err := strconv.ParseFloat(strings.TrimSpace(*tmVal), 64); err == nil && (nv > 0 || (mode == "window" && nv >= 0)) {
								field := "duration"
								if mode == "window" {
									field = "offset"
								}
								v.emitAnyModuleEdit(moduleID, map[string]any{field: map[string]any{"value": nv, "unit": cur}})
							}
						}
					})
					if mobileTimer {
						ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
							for _, preset := range []struct {
								lbl  string
								val  float64
								unit string
							}{
								{"5m", 5, "min"}, {"10m", 10, "min"}, {"15m", 15, "min"}, {"30m", 30, "min"}, {"1h", 1, "h"},
							} {
								preset := preset
								btn := ui.ButtonBase().Key("tm-pre:"+moduleID+":"+preset.lbl).
									Style(mygostyle.Height(float32(tok.Spacing32)), mygostyle.Padding(0, float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Elevated), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Border), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).Label("设置 " + preset.lbl)
								btn.Children(func() {
									ui.Text(preset.lbl).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Text), mygostyle.SingleLine(true))
								})
								btn.OnClick(func() {
									*tmVal = formatNumber(preset.val)
									*tmUnit = preset.unit
									tmUnitSig.Set(preset.unit)
									field := "duration"
									if mode == "window" {
										field = "offset"
									}
									v.emitAnyModuleEdit(moduleID, map[string]any{field: map[string]any{"value": preset.val, "unit": preset.unit}})
								})
							}
						})
					}
					ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Text("时长").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted), mygostyle.Width(float32(tok.Spacing48)))
						ui.Box().Style(mygostyle.Grow(1)).Children(func() {
							tb := BorderlessTextInput(tok, tmVal, float32(tok.TextBody), false, "时长").Keyboard(ui.KeyboardDecimal)
							tb.Style(mygostyle.FontFeatures("tnum"))
							v.bindDraftInput(tb, tmVal, formatNumber(qv), func(val string) {
								if nv, err := strconv.ParseFloat(val, 64); err == nil && (nv > 0 || (mode == "window" && nv >= 0)) {
									field := "duration"
									if mode == "window" {
										field = "offset"
									}
									v.emitAnyModuleEdit(moduleID, map[string]any{field: map[string]any{"value": nv, "unit": tmUnitSig.Peek()}})
								}
							})
						})
						uSel := ui.SelectBase(tmUnitSig)
						StyleSelectQuiet(tok, uSel)
						uSel.Trigger.Children(func() {
							ui.Text(tmUnitSig.Get).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
							renderSelectChevron(tok, uSel)
						})
						uSel.Popup(func(p ui.Element) {
							StyleSelectPopupPanel(tok, p)
							curUnit := tmUnitSig.Peek()
							for _, opt := range []string{"s", "min", "h", "d"} {
								opt := opt
								item := uSel.Item(opt)
								StyleSelectOptionItem(tok, item, curUnit == opt)
								item.Children(func() {
									ui.Text(opt).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text))
								})
							}
						})
					})
				}
			}

			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
				// 1. Tactile Play / Pause pill on the left
				playBtnSz := float32(tok.Spacing24)
				if v.MobileCompact {
					playBtnSz = float32(tok.Spacing48) - float32(tok.Spacing8)
				}
				if !v.ReadOnly {
					if inlineStatus != "running" {
						playHov := ui.NewSignal(false)
						playBtn := ui.ButtonBase().Key("tm-play:"+moduleID).
							Style(
								mygostyle.Width(playBtnSz),
								mygostyle.Height(playBtnSz),
								mygostyle.Radius(playBtnSz/2),
								mygostyle.Align(mygostyle.Center),
								mygostyle.Justify(mygostyle.Center),
								mygostyle.Background(func() mygostyle.Color {
									if playHov.Get() {
										return tok.AccentSoftBg
									}
									return tok.Elevated
								}),
								mygostyle.BorderWidth(1),
								mygostyle.BorderColor(func() mygostyle.Color {
									if playHov.Get() {
										return tok.Accent.Alpha(0.35)
									}
									return tok.Border
								}),
							).
							OnHover(playHov.Set).
							Label("启动计时")
						theme.ApplyTactilePress(playBtn)
						playBtn.Children(func() {
							ui.Icon(lucide.Play()).Style(mygostyle.Width(float32(tok.Spacing12)), mygostyle.Height(float32(tok.Spacing12)), mygostyle.TextColor(func() mygostyle.Color {
								if playHov.Get() {
									return tok.Accent
								}
								return tok.Text
							}))
						})
						components.Tooltip(playBtn, "启动计时")
						playBtn.OnClick(func() {
							*cfgOpen = false
							cfgOpenSig.Set(false)
							v.emitAnyModuleEdit(moduleID, map[string]any{
								"status":     "running",
								"started_at": time.Now().UTC().Format(time.RFC3339),
							})
							if v.OnTimerAction != nil {
								v.OnTimerAction(v.StepID, moduleID, "start")
							}
							if v.MobileCompact {
								mygo.Haptics.Medium()
							}
						})
					} else {
						pauseBtn := ui.ButtonBase().Key("tm-pause:"+moduleID).
							Style(mygostyle.Width(playBtnSz), mygostyle.Height(playBtnSz), mygostyle.Radius(playBtnSz/2), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Background(tok.Accent)).Label("暂停计时")
						pauseBtn.Children(func() {
							ui.Icon(lucide.Pause()).Style(mygostyle.Width(float32(tok.Spacing12)), mygostyle.Height(float32(tok.Spacing12)), mygostyle.TextColor(tok.AccentText))
						})
						components.Tooltip(pauseBtn, "暂停计时")
						pauseBtn.OnClick(func() {
							curElapsed := elapsedAt(time.Now())
							v.emitAnyModuleEdit(moduleID, map[string]any{
								"status":      "paused",
								"elapsed_sec": curElapsed,
								"started_at":  "",
							})
							if v.OnTimerAction != nil {
								v.OnTimerAction(v.StepID, moduleID, "pause")
							}
							if v.MobileCompact {
								mygo.Haptics.Medium()
							}
						})
					}
				} else {
					ui.Icon(lucide.Timer()).Style(mygostyle.Width(float32(tok.IconSm)), mygostyle.Height(float32(tok.IconSm)), mygostyle.TextColor(targetClockCol))
				}

				// 1b. Live progress ring for running/paused timers, or calm RadialDial when idle & editable
				if editableDesign && inlineStatus == "idle" && mode != "stopwatch" && mode != "cycle" {
					initMin := float64(plannedSec) / 60.0
					if initMin < 1 {
						initMin = 1
					}
					if initMin > 120 {
						initMin = 120
					}
					dialSig := ui.NewSignal(initMin)
					var dialDragSess *docengine.DragSession
					durField := "duration"
					if mode == "window" {
						durField = "offset"
					}
					interact.RadialDial(
						tok.Tokens,
						dialSig,
						interact.WithRadialLabel("计时旋钮 "+title),
						interact.WithRadialSize(float32(tok.Spacing32)),
						interact.WithRadialValueLabel(false),
						interact.WithRadialConstraint(interact.Constraint{
							Min:          1,
							Max:          120,
							HardMin:      1,
							HardMax:      120,
							HasHardMin:   true,
							HasHardMax:   true,
							Step:         1,
							FineScale:    interact.DefaultFineScale,
							Detents:      []float64{5, 10, 15, 30, 60},
							DetentSnapPx: 6,
							MaxRubberPx:  interact.DefaultMaxRubberPx,
							Unit:         "min",
						}),
						interact.WithRadialController(v.ensureInteractController()),
						interact.WithRadialHooks(interact.DragHooks[float64]{
							OnBegin: func(_ float64) {
								if v.OnUpdateStepBlock == nil && v.OnUpdateModule == nil && v.Can(PermDocumentEdit) {
									if sess, err := v.BeginGeometricDrag("timer:" + moduleID); err == nil {
										dialDragSess = sess
									}
								}
							},
							OnPreview: func(cur float64) {
								if dialDragSess != nil {
									_, _ = dialDragSess.Preview(docengine.UpdateModuleCmd{
										ModuleID: moduleID,
										Patch: map[string]any{
											durField: map[string]any{"value": math.Round(cur), "unit": "min"},
										},
									})
								}
							},
							OnCancel: func(_ float64) {
								if dialDragSess != nil {
									dialDragSess.Cancel()
									dialDragSess = nil
								}
							},
							OnCommit: func(_, final float64) {
								mins := math.Round(final)
								if mins < 1 {
									mins = 1
								}
								patch := map[string]any{
									durField: map[string]any{"value": mins, "unit": "min"},
								}
								if dialDragSess != nil {
									sess := dialDragSess
									dialDragSess = nil
									_, _ = sess.Preview(docengine.UpdateModuleCmd{
										ModuleID: moduleID,
										Patch:    patch,
									})
									if res, txErr := sess.Commit("human", v.docEngineMode()); txErr == nil && res != nil && res.Applied && res.Source != "" {
										v.syncSourceFromDocEngine(res.Source, v.DocEngine().Document())
										v.invalidate()
										return
									}
								}
								v.emitAnyModuleEdit(moduleID, patch)
								v.invalidate()
							},
						}),
					)
				} else if inlineStatus == "running" || inlineStatus == "paused" {
					progressFracAt := func(now time.Time) float32 {
						el := elapsedAt(now)
						if isCountdown && plannedSec > 0 {
							return float32(el) / float32(plannedSec)
						}
						return float32(el%60) / 60.0
					}
					if timerTickSig != nil {
						ui.Dynamic(func() {
							f := progressFracAt(timerTickSig.Get())
							geo.ProgressRing(
								tok.Tokens,
								f,
								geo.WithProgressStyle(geo.StyleRing),
								geo.WithProgressSize(16),
								geo.WithCountdownWarn(isCountdown && f >= 0.85),
								geo.WithProgressLabel("计时进度"),
							)
						})
					} else {
						f := progressFracAt(time.Now())
						geo.ProgressRing(
							tok.Tokens,
							f,
							geo.WithProgressStyle(geo.StyleRing),
							geo.WithProgressSize(16),
							geo.WithCountdownWarn(inlineStatus == "paused" || (isCountdown && f >= 0.85)),
							geo.WithProgressLabel("计时进度"),
						)
					}
				}

				// 2. Crisp tabular readout (clicking opens lightweight configuration Popover when idle & editable)
				var clockAnchor ui.Element
				if editableDesign && inlineStatus == "idle" {
					clkHov := ui.NewSignal(false)
					clkBtn := ui.ButtonBase().Key("tm-clk-btn:"+moduleID).
						Style(
							mygostyle.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
							mygostyle.Radius(float32(tok.ControlRadius)),
							mygostyle.Background(func() mygostyle.Color {
								if cfgOpenSig.Get() {
									return tok.AccentSoftBg
								}
								if clkHov.Get() {
									return tok.Elevated
								}
								return mygostyle.Transparent
							}),
						).OnHover(clkHov.Set).Label("设置计时参数")
					clkBtn.Children(func() {
						ui.Text(formatClockHMS(displaySec)).Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(targetClockCol), mygostyle.FontFeatures("tnum")).
							ContentTransition(theme.NumericRoll(isCountdown))
					})
					components.Tooltip(clkBtn, "设置时长")
					clkBtn.OnClick(func() {
						next := !cfgOpenSig.Peek()
						*cfgOpen = next
						cfgOpenSig.Set(next)
						v.invalidate()
					})
					clockAnchor = clkBtn
					hasClockAnchor = true
				} else if timerTickSig != nil {
					ui.Text(func() string { return formatClockHMS(displaySecAt(timerTickSig.Get())) }).Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(targetClockCol), mygostyle.FontFeatures("tnum")).
						ContentTransition(theme.NumericRoll(isCountdown))
				} else {
					ui.Text(formatClockHMS(displaySec)).Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(targetClockCol), mygostyle.FontFeatures("tnum")).
						ContentTransition(theme.NumericRoll(isCountdown))
				}

				// 3. Subordinate concise title
				ui.Box().Style(mygostyle.Grow(1), mygostyle.Shrink(1), mygostyle.MinWidth(0)).Children(func() {
					if editableDesign {
						renderCompactEditableTitleGroupHover(v, moduleID, title, true, false)
					} else {
						ui.Text(FormatDisplayText(title)).Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.FontWeight(mygostyle.Semibold), mygostyle.TextColor(tok.Text), mygostyle.SingleLine(true), mygostyle.Ellipsis("…")).TooltipTruncated()
					}
				})

				// 4. Right side: silent at rest (hover reveals tune icon); show active controls only once started
				if editableDesign && inlineStatus == "idle" && hasClockAnchor {
					tuneAttrs := []mygostyle.Attr{
						mygostyle.NoShrink(true),
						ui.Animate(&ui.Transition{Animation: theme.MotionMicroFade, Opacity: true}),
					}
					if v.MobileCompact || cfgOpenSig.Peek() {
						tuneAttrs = append(tuneAttrs, mygostyle.Opacity(1))
					} else {
						tuneAttrs = append(tuneAttrs,
							mygostyle.Opacity(0),
							mygostyle.GroupHover(mygostyle.Opacity(1)),
							mygostyle.GroupFocusWithin(mygostyle.Opacity(1)),
						)
					}
					tuneWrap := ui.Box().Key("tm-tune-wrap:" + moduleID).Style(tuneAttrs...)
					tuneWrap.Children(func() {
						compactIconButton(lucide.SlidersHorizontal(), "调整计时时长", components.ButtonGhost).OnClick(func() {
							next := !cfgOpenSig.Peek()
							*cfgOpen = next
							cfgOpenSig.Set(next)
							v.invalidate()
						})
					})
					if !mobileTimer {
						components.Popover(clockAnchor, cfgOpenSig, func(panel ui.Element) {
							panel.Style(
								mygostyle.Width(float32(tok.Spacing48)*5.6),
								mygostyle.Padding(float32(tok.Spacing12)),
								mygostyle.Background(tok.Surface),
								mygostyle.BorderWidth(1),
								mygostyle.BorderColor(tok.Border),
								mygostyle.Radius(float32(tok.PanelRadius)),
								mygostyle.Gap(float32(tok.Spacing8)),
							).Children(renderTimerConfigFields)
						})
					}
				}

				if inlineStatus != "idle" {
					badgeTone := components.BadgeNeutral
					if inlineStatus == "running" {
						badgeTone = components.BadgeAccent
					} else if inlineStatus == "completed" {
						badgeTone = components.BadgeSuccess
					}
					inlineBadge(timerStatusLabel(inlineStatus), badgeTone)
				}
				if !v.ReadOnly {
					if inlineStatus == "running" || inlineStatus == "paused" {
						iconButton(lucide.Check(), "完成计时", components.ButtonOutline).OnClick(func() {
							curElapsed := elapsedAt(time.Now())
							v.emitAnyModuleEdit(moduleID, map[string]any{
								"status":       "completed",
								"elapsed_sec":  curElapsed,
								"started_at":   "",
								"completed_at": time.Now().UTC().Format(time.RFC3339),
							})
							if v.OnTimerAction != nil {
								v.OnTimerAction(v.StepID, moduleID, "complete")
							}
						})
					}
					if inlineStatus != "idle" {
						compactIconButton(lucide.RotateCcw(), "重置计时", components.ButtonGhost).OnClick(func() {
							v.emitAnyModuleEdit(moduleID, map[string]any{
								"status":       "idle",
								"elapsed_sec":  0,
								"started_at":   "",
								"completed_at": "",
							})
							if v.OnTimerAction != nil {
								v.OnTimerAction(v.StepID, moduleID, "reset")
							}
						})
					}
				}
			})
			if editableDesign && inlineStatus == "idle" && hasClockAnchor && mobileTimer && *cfgOpen {
				ui.Column().Key("tm-inline-cfg:"+moduleID).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Elevated), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Border), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
					renderTimerConfigFields()
					ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Justify(mygostyle.End)).Children(func() {
						components.Button("完成", components.ButtonGhost).OnClick(func() {
							*cfgOpen = false
							cfgOpenSig.Set(false)
							v.invalidate()
						})
					})
				})
			}

			// Multi-stage cycle editor & summary (supports e.g. 80°C 5min -> Ice 10min x 3)
			if mode == "cycle" {
				if editableDesign && inlineStatus == "idle" {
					ui.Column().Key("tm-cycle-ed:"+moduleID).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(float32(tok.Spacing4)), mygostyle.Padding(float32(tok.Spacing4), 0, 0, float32(tok.Spacing24))).Children(func() {
						ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Text("循环轮数").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
							rBuf := v.ensureWidgetDraft("tm:"+moduleID+":rounds", strconv.Itoa(rounds))
							ui.Box().Style(mygostyle.Width(float32(tok.Spacing48) * 1.1)).Children(func() {
								tb := BorderlessTextInput(tok, rBuf, float32(tok.TextMeta), true, "轮数").Keyboard(ui.KeyboardNumber)
								tb.Style(mygostyle.FontFeatures("tnum"))
								v.bindDraftInput(tb, rBuf, strconv.Itoa(rounds), func(val string) {
									if rn, err := strconv.Atoi(val); err == nil && rn >= 1 {
										v.emitAnyModuleEdit(moduleID, map[string]any{"rounds": rn})
									}
								})
							})
							ui.Text("轮").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
							ui.Spacer()
							components.Button("+ 添加阶段", components.ButtonGhost).OnClick(func() {
								nextPh := cloneRowsSlice(phases)
								nextPh = append(nextPh, map[string]any{
									"name":     fmt.Sprintf("阶段 %d", len(nextPh)+1),
									"mode":     "fixed",
									"duration": map[string]any{"value": 5, "unit": "min"},
								})
								v.emitAnyModuleEdit(moduleID, map[string]any{"phases": nextPh})
							})
						})
						for pIdx, ph := range phases {
							pIdx, ph := pIdx, ph
							pName := firstNonEmpty(textValue(ph, "name"), fmt.Sprintf("阶段 %d", pIdx+1))
							pv, pu, _ := quantityParts(ph["duration"])
							if pu == "" {
								pv, pu = 5, "min"
							}
							ui.Row().Key(fmt.Sprintf("tm-ph:%s:%d", moduleID, pIdx)).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
								ui.Textf("%d.", pIdx+1).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted), mygostyle.FontFeatures("tnum"))
								ui.Box().Style(mygostyle.Grow(1), mygostyle.MinWidth(float32(tok.Spacing48)*2.0)).Children(func() {
									nBuf := v.ensureWidgetDraft(fmt.Sprintf("tm:%s:ph:%d:n", moduleID, pIdx), pName)
									tb := BorderlessTextInput(tok, nBuf, float32(tok.TextMeta), false, "阶段名称（如 80°C 水浴）")
									tb.Label(fmt.Sprintf("阶段 %d 名称", pIdx+1))
									v.bindDraftInput(tb, nBuf, pName, func(trimmed string) {
										if trimmed != "" {
											nextPh := cloneRowsSlice(phases)
											if pIdx < len(nextPh) {
												nextPh[pIdx]["name"] = trimmed
												v.emitAnyModuleEdit(moduleID, map[string]any{"phases": nextPh})
											}
										}
									})
								})
								ui.Box().Style(mygostyle.Width(float32(tok.Spacing48) * 1.0)).Children(func() {
									vBuf := v.ensureWidgetDraft(fmt.Sprintf("tm:%s:ph:%d:v", moduleID, pIdx), formatNumber(pv))
									tb := BorderlessTextInput(tok, vBuf, float32(tok.TextMeta), false, "时长").Keyboard(ui.KeyboardDecimal)
									tb.Style(mygostyle.FontFeatures("tnum")).Label(fmt.Sprintf("阶段 %d 时长", pIdx+1))
									v.bindDraftInput(tb, vBuf, formatNumber(pv), func(val string) {
										if nv, err := strconv.ParseFloat(val, 64); err == nil && nv > 0 {
											nextPh := cloneRowsSlice(phases)
											if pIdx < len(nextPh) {
												nextPh[pIdx]["duration"] = map[string]any{"value": nv, "unit": pu}
												v.emitAnyModuleEdit(moduleID, map[string]any{"phases": nextPh})
											}
										}
									})
								})
								pUnit := v.ensureWidgetDraft(fmt.Sprintf("tm:%s:ph:%d:u", moduleID, pIdx), pu)
								*pUnit = pu
								pUnitSig := ui.NewSignal(pu)
								ui.Watch(pUnitSig.Get, func(cur, _ string) {
									if cur != pu && cur != "" {
										*pUnit = cur
										nextPh := cloneRowsSlice(phases)
										if pIdx < len(nextPh) {
											nextPh[pIdx]["duration"] = map[string]any{"value": max(1.0, pv), "unit": cur}
											v.emitAnyModuleEdit(moduleID, map[string]any{"phases": nextPh})
										}
									}
								})
								puSel := ui.SelectBase(pUnitSig)
								StyleSelectQuiet(tok, puSel)
								puSel.Trigger.Children(func() {
									ui.Text(pUnitSig.Get).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
									renderSelectChevron(tok, puSel)
								})
								puSel.Popup(func(panel ui.Element) {
									StyleSelectPopupPanel(tok, panel)
									curU := pUnitSig.Peek()
									for _, uOpt := range []string{"s", "min", "h"} {
										uOpt := uOpt
										item := puSel.Item(uOpt)
										StyleSelectOptionItem(tok, item, curU == uOpt)
										item.Children(func() {
											ui.Text(uOpt).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text))
										})
									}
								})
								if len(phases) > 1 {
									compactIconButton(lucide.X(), "删除阶段", components.ButtonGhost).OnClick(func() {
										nextPh := removeSliceIndex(phases, pIdx)
										v.emitAnyModuleEdit(moduleID, map[string]any{"phases": nextPh})
									})
								}
							})
						}
					})
				} else if len(phases) > 0 {
					var parts []string
					for _, ph := range phases {
						pv, pu, _ := quantityParts(ph["duration"])
						parts = append(parts, fmt.Sprintf("%s %s %s", textValue(ph, "name"), formatNumber(pv), pu))
					}
					ui.Textf("循环 %d 轮：%s", rounds, strings.Join(parts, " → ")).
						Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted), mygostyle.FontFeatures("tnum"))
				}
			}

			// Time-window anchor & schedule window note + live {#t0} wake-up propagation within the same document!
			if mode == "window" {
				ancKey := firstNonEmpty(anchorVal, "t0")
				var anchorTS time.Time
				if v.anchorClock != nil {
					if ts, ok := v.anchorClock[ancKey]; ok {
						anchorTS = ts
					}
				}
				if anchorTS.IsZero() && v.Doc != nil {
					if g := BuildSciGraph(v.Doc); g != nil {
						if anc := g.AnchorByID(ancKey); anc != nil && !anc.RecordedAt.IsZero() {
							anchorTS = anc.RecordedAt
						}
					}
				}
				// Render live wake-up schedule banner when anchor is stamped, or 1-click stamp button!
				ui.Row().Key("tm-win-live:"+moduleID).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8)), mygostyle.Padding(0, 0, 0, float32(tok.Spacing24))).Children(func() {
					if !anchorTS.IsZero() {
						offSec := plannedSec
						if offSec <= 0 {
							if ov, ou, err := quantityParts(data["offset"]); err == nil && ov > 0 {
								offSec = durationToSec(ov, normDurationUnit(ou))
							}
						}
						targetTS := anchorTS.Add(time.Duration(offSec) * time.Second)
						tickSig := ui.NewSignal(time.Now())
						stopped := false
						ui.OnCleanup(func() { stopped = true })
						var scheduleTick func()
						scheduleTick = func() {
							if stopped {
								return
							}
							c.After(time.Second, func() {
								if stopped {
									return
								}
								tickSig.Set(time.Now())
								scheduleTick()
							})
						}
						scheduleTick()
						bgFn := func() mygostyle.Color {
							if int(targetTS.Sub(tickSig.Get()).Seconds()) > 0 {
								return tok.AccentSoftBg
							}
							return tok.SuccessBg
						}
						fgFn := func() mygostyle.Color {
							if int(targetTS.Sub(tickSig.Get()).Seconds()) > 0 {
								return tok.Accent
							}
							return tok.Success
						}
						borderFn := func() mygostyle.Color {
							return fgFn().Alpha(0.35)
						}
						statusFn := func() string {
							remSec := int(targetTS.Sub(tickSig.Get()).Seconds())
							if remSec > 0 {
								return fmt.Sprintf("已锚定 %s (%s) → 目标 %s（剩余 %s）",
									ancKey, anchorTS.Local().Format("15:04"), targetTS.Local().Format("15:04"), formatClockHMS(remSec))
							}
							return fmt.Sprintf("已到窗口时刻！%s (%s) → 目标 %s（已超 %s）",
								ancKey, anchorTS.Local().Format("15:04"), targetTS.Local().Format("15:04"), formatClockHMS(-remSec))
						}
						ui.Row().Style(mygostyle.Padding(float32(tok.Spacing4)*0.8, float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(bgFn), mygostyle.BorderWidth(1), mygostyle.BorderColor(borderFn), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Icon(lucide.BellRing()).Style(mygostyle.Width(float32(tok.IconSm)), mygostyle.Height(float32(tok.IconSm)), mygostyle.TextColor(fgFn))
							ui.Text(statusFn).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(fgFn), mygostyle.FontFeatures("tnum"))
							if !v.ReadOnly {
								resetBtn := ui.ButtonBase().Key("tm-reset-anc:"+moduleID).
									Style(mygostyle.Padding(0, float32(tok.Spacing4)), mygostyle.Radius(float32(tok.ControlRadius))).Label("重设时间起点")
								resetBtn.Children(func() {
									ui.Text("重设").Style(mygostyle.FontSize(float32(tok.TextMeta)-1), mygostyle.TextColor(func() mygostyle.Color { return fgFn().Alpha(0.8) }))
								})
								resetBtn.OnClick(func() {
									if v.anchorClock != nil {
										delete(v.anchorClock, ancKey)
									}
									v.emitAnyModuleEdit(moduleID, map[string]any{"started_at": ""})
								})
							}
						})
					} else if !v.ReadOnly {
						stampBtn := ui.ButtonBase().Key("tm-stamp:"+moduleID).
							Style(mygostyle.Height(float32(tok.Spacing24)), mygostyle.Padding(0, float32(tok.Spacing8)), mygostyle.Align(mygostyle.Center), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.AccentSoftBg), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Accent.Alpha(0.35))).
							Label("标记此刻为 " + ancKey)
						stampBtn.Children(func() {
							ui.Row().Style(mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Icon(lucide.Clock()).Style(mygostyle.Width(float32(tok.Spacing12)), mygostyle.Height(float32(tok.Spacing12)), mygostyle.TextColor(tok.Accent))
								ui.Text("标记此刻为 "+ancKey).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Accent), mygostyle.SingleLine(true))
							})
						})
						stampBtn.OnClick(func() {
							if v.anchorClock == nil {
								v.anchorClock = map[string]time.Time{}
							}
							now := time.Now().UTC()
							v.anchorClock[ancKey] = now
							v.emitAnyModuleEdit(moduleID, map[string]any{"started_at": now.Format(time.RFC3339)})
						})
					}
				})

				if editableDesign && inlineStatus == "idle" {
					ui.Row().Key("tm-win-ed:"+moduleID).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8)), mygostyle.Padding(0, 0, 0, float32(tok.Spacing24))).Children(func() {
						ui.Text("时间起点").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
						aBuf := v.ensureWidgetDraft("tm:"+moduleID+":anchor", firstNonEmpty(anchorVal, "t0"))
						var ancOpts []struct{ id, lbl string }
						seenAnc := map[string]bool{}
						if v.Doc != nil {
							for _, a := range BuildSciGraph(v.Doc).Anchors {
								if a.ID != "" && !seenAnc[a.ID] {
									seenAnc[a.ID] = true
									lbl := a.ID
									if a.StepTitle != "" {
										lbl = fmt.Sprintf("%s（%s）", a.StepTitle, a.ID)
									}
									ancOpts = append(ancOpts, struct{ id, lbl string }{a.ID, lbl})
								}
							}
						}
						if !seenAnc["t0"] {
							ancOpts = append(ancOpts, struct{ id, lbl string }{"t0", "t0（默认起点）"})
						}
						if *aBuf != "" && !seenAnc[*aBuf] && *aBuf != "t0" {
							ancOpts = append(ancOpts, struct{ id, lbl string }{*aBuf, *aBuf})
						}
						aSig := stringSignalFromPtr(v, "tm:"+moduleID+":anchor", aBuf)
						ui.Watch(aSig.Get, func(cur, _ string) {
							if strings.TrimSpace(cur) != "" && strings.TrimSpace(cur) != anchorVal {
								*aBuf = cur
								v.emitAnyModuleEdit(moduleID, map[string]any{"anchor": strings.TrimSpace(cur)})
							}
						})
						ancSel := ui.SelectBase(aSig)
						ancSel.Trigger.Key("tm-anc-sel:" + moduleID)
						StyleSelectQuiet(tok, ancSel)
						ancSel.Trigger.Children(func() {
							curAncLbl := func() string {
								v := aSig.Get()
								for _, opt := range ancOpts {
									if opt.id == v {
										return opt.lbl
									}
								}
								return firstNonEmpty(v, "选择起点")
							}
							ui.Text(curAncLbl).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text), mygostyle.SingleLine(true))
							renderSelectChevron(tok, ancSel)
						})
						ancSel.Popup(func(p ui.Element) {
							StyleSelectPopupPanel(tok, p)
							curAnc := aSig.Peek()
							for _, opt := range ancOpts {
								opt := opt
								item := ancSel.Item(opt.id)
								StyleSelectOptionItem(tok, item, curAnc == opt.id)
								item.Children(func() {
									ui.Text(opt.lbl).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text))
								})
							}
						})
						ui.Text("窗口说明").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
						wBuf := v.ensureWidgetDraft("tm:"+moduleID+":win", schedWin)
						ui.Box().Style(mygostyle.Grow(1), mygostyle.MinWidth(float32(tok.Spacing48)*2.5)).Children(func() {
							tb := BorderlessTextInput(tok, wBuf, float32(tok.TextMeta), false, "如 ≥ 2h 或 6h / 12h / 24h")
							v.bindDraftInput(tb, wBuf, schedWin, func(val string) {
								v.emitAnyModuleEdit(moduleID, map[string]any{"schedule_window": val})
							})
						})
					})
				} else if anchorVal != "" || schedWin != "" {
					desc := "时间锚点 " + firstNonEmpty(anchorVal, "t0")
					if schedWin != "" {
						desc += " · " + schedWin
					}
					ui.Text(desc).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted), mygostyle.FontFeatures("tnum"))
				}
			}
		})
	}
	if isLabTimerSwipe {
		swipeKey := "tm-swipe:" + moduleID
		trailLbl := "开始"
		if inlineStatus == "running" {
			trailLbl = "暂停"
		}
		mobile.SwipeRow(v.ensureSwipeState(swipeKey), mobile.SwipeOptions{
			Leading: []mobile.SwipeAction{{
				Label: "完成",
				Color: tok.Success,
				OnTap: func() {
					v.emitAnyModuleEdit(moduleID, map[string]any{
						"status":       "completed",
						"elapsed_sec":  liveElapsed,
						"started_at":   "",
						"completed_at": time.Now().UTC().Format(time.RFC3339),
					})
					if v.OnTimerAction != nil {
						v.OnTimerAction(v.StepID, moduleID, "complete")
					}
					mygo.Haptics.Success()
				},
			}},
			Trailing: []mobile.SwipeAction{{
				Label: trailLbl,
				Color: tok.Accent,
				OnTap: func() {
					if inlineStatus == "running" {
						v.emitAnyModuleEdit(moduleID, map[string]any{
							"status":      "paused",
							"elapsed_sec": liveElapsed,
							"started_at":  "",
						})
						if v.OnTimerAction != nil {
							v.OnTimerAction(v.StepID, moduleID, "pause")
						}
					} else {
						v.emitAnyModuleEdit(moduleID, map[string]any{
							"status":     "running",
							"started_at": time.Now().UTC().Format(time.RFC3339),
						})
						if v.OnTimerAction != nil {
							v.OnTimerAction(v.StepID, moduleID, "start")
						}
					}
					mygo.Haptics.Medium()
				},
			}},
		}, renderTimerBody).Key(swipeKey)
	} else {
		renderTimerBody()
	}
}

func timerStatusLabel(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "", "idle":
		return "待启动"
	case "running":
		return "计时中"
	case "paused":
		return "已暂停"
	case "completed":
		return "已完成"
	default:
		return status
	}
}

func timerModeLabel(mode string) string {
	switch mode {
	case "countdown":
		return "倒计时"
	case "stopwatch":
		return "正计时"
	case "cycle":
		return "多阶段循环"
	case "window":
		return "时间窗提醒"
	default:
		return mode
	}
}

func formatClockHMS(sec int) string {
	if sec < 0 {
		sec = 0
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	if h > 0 {
		return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

func (v *View) renderAttachment(data map[string]any) {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	moduleID := textValue(data, "id")
	title := firstNonEmpty(textValue(data, "title"), "附件与现场拍摄")
	scope := textValue(data, "scope")
	containerRef := textValue(data, "container_ref")
	slots := int(numOrZero(data["slots_per_cell"]))
	if slots < 1 {
		slots = 1
	}
	mediaHint := textValue(data, "media_hint")
	editableDesign := v.Mode == ModeDesign && !v.ReadOnly && v.Can(PermDocumentEdit)
	if coreasterdoc.IsImageCompareAttachment(data) {
		v.renderImageCompare(tok, data, editableDesign)
		return
	}
	if coreasterdoc.IsWBMembraneAttachment(data) {
		ui.Column().Key("wb-membrane-clip:"+moduleID).Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Overflow(mygostyle.Clip)).Children(func() {
			v.renderWBMembrane(tok, data, editableDesign)
		})
		return
	}
	if coreasterdoc.IsQuantCanvasAttachment(data) {
		v.renderQuantCanvas(tok, data, editableDesign)
		return
	}
	thumbs := v.LinkedAssets[moduleID]
	if len(thumbs) == 0 && v.StepID != "" {
		thumbs = v.LinkedAssets[v.StepID]
	}
	if v.UnifiedLive {
		inlineItems := mapSlice(data["items"])
		for i, it := range inlineItems {
			fp := textValue(it, "src")
			if fp == "" {
				fp = textValue(it, "file_path")
			}
			if fp == "" {
				continue
			}
			thumbs = append(thumbs, AssetThumb{
				AssetID:  firstNonEmpty(textValue(it, "id"), fmt.Sprintf("att-%d", i+1)),
				Label:    firstNonEmpty(textValue(it, "label"), fp),
				FilePath: fp,
				WellID:   textValue(it, "well_id"),
				FovIndex: int(numOrZero(it["fov_index"])),
			})
		}
	}

	scopeBadge := "步骤证据"
	var containerSubtitle string
	switch scope {
	case "design_ref":
		scopeBadge = "设计参考"
	case "container_grid":
		plateLabel := containerRef
		if pl, _ := v.findPlate(containerRef); pl != nil && strings.TrimSpace(pl.Title) != "" {
			plateLabel = pl.Title
		}
		scopeBadge = fmt.Sprintf("按格归档 · ×%d 视野", slots)
		if plateLabel != "" {
			containerSubtitle = "关联容器：" + plateLabel
		}
	}

	var docPlates []*Plate
	if editableDesign && v.UnifiedLive && v.Doc != nil {
		for _, fm := range flattenAllDocModules(v.Doc) {
			if fm.Kind == "plate" && fm.Plate != nil {
				docPlates = append(docPlates, fm.Plate)
			}
		}
	}

	renderConfigControls := func() {
		ui.Text("归档方式").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
		scopeVal := firstNonEmpty(scope, "step_evidence")
		scopeSig := ui.NewSignal(scopeVal)
		ui.Watch(scopeSig.Get, func(cur, _ string) {
			if cur != scope && cur != "" {
				patch := map[string]any{"scope": cur}
				if cur == "container_grid" {
					ref := containerRef
					if ref == "" && len(docPlates) > 0 {
						ref = docPlates[0].ID
					}
					if ref != "" {
						patch["container_ref"] = ref
					}
					if slots < 1 {
						patch["slots_per_cell"] = 1
					}
				}
				v.emitAnyModuleEdit(moduleID, patch)
			}
		})
		sSel := ui.SelectBase(scopeSig)
		StyleSelectQuiet(tok, sSel)
		sSel.Trigger.Key("att-scope:" + moduleID).Label("切换归档方式")
		scopeLabelFn := func(s string) string {
			switch s {
			case "design_ref":
				return "设计参考"
			case "container_grid":
				return "孔板网格采图"
			default:
				return "步骤证据"
			}
		}
		sSel.Trigger.Children(func() {
			ui.Text(func() string { return scopeLabelFn(scopeSig.Get()) }).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text))
			renderSelectChevron(tok, sSel)
		})
		sSel.Popup(func(panel ui.Element) {
			StyleSelectPopupPanel(tok, panel)
			curScope := scopeSig.Peek()
			for _, opt := range []string{"step_evidence", "container_grid", "design_ref"} {
				opt := opt
				item := sSel.Item(opt)
				StyleSelectOptionItem(tok, item, curScope == opt)
				item.Children(func() {
					ui.Text(scopeLabelFn(opt)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text))
				})
			}
		})

		if scope == "container_grid" {
			if len(docPlates) > 0 {
				refSig := ui.NewSignal(containerRef)
				ui.Watch(refSig.Get, func(cur, _ string) {
					if cur != containerRef && cur != "" {
						v.emitAnyModuleEdit(moduleID, map[string]any{"container_ref": cur})
					}
				})
				pSel := ui.SelectBase(refSig)
				StyleSelectQuiet(tok, pSel)
				pSel.Trigger.Key("att-plate:" + moduleID).Label("选择关联孔板")
				plateNameFor := func(id string) string {
					for _, dp := range docPlates {
						if dp.ID == id {
							return firstNonEmpty(dp.Title, fmt.Sprintf("%d 孔板", dp.Format))
						}
					}
					return "选择孔板"
				}
				pSel.Trigger.Children(func() {
					ui.Text(func() string { return plateNameFor(refSig.Get()) }).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text))
					renderSelectChevron(tok, pSel)
				})
				pSel.Popup(func(panel ui.Element) {
					StyleSelectPopupPanel(tok, panel)
					curRef := refSig.Peek()
					for _, dp := range docPlates {
						dp := dp
						item := pSel.Item(dp.ID)
						StyleSelectOptionItem(tok, item, curRef == dp.ID)
						item.Children(func() {
							ui.Text(firstNonEmpty(dp.Title, fmt.Sprintf("%d 孔板", dp.Format))).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text))
						})
					}
				})
			}
			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("每孔视野").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
				sBuf := v.ensureWidgetDraft("att:"+moduleID+":slots", strconv.Itoa(slots))
				ui.Box().Style(mygostyle.Width(float32(tok.Spacing48) * 1.0)).Children(func() {
					tb := BorderlessTextInput(tok, sBuf, float32(tok.TextMeta), true, "槽位数").Keyboard(ui.KeyboardNumber)
					tb.Style(mygostyle.FontFeatures("tnum"))
					v.bindDraftInput(tb, sBuf, strconv.Itoa(slots), func(val string) {
						if sn, err := strconv.Atoi(val); err == nil && sn >= 1 {
							v.emitAnyModuleEdit(moduleID, map[string]any{"slots_per_cell": sn})
						}
					})
				})
			})
		}
	}

	renderBody := func() {
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
			if editableDesign && !v.UnifiedLive {
				ui.Row().Key("att-cfg:"+moduleID).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(renderConfigControls)
			}
			if containerSubtitle != "" {
				ui.Row().Style(mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
					geo.StatusGlyph(tok.Tokens, geo.StatusActive, geo.WithStatusSize(12), geo.WithStatusProgress(1.0), geo.WithStatusLabel("已关联容器"))
					ui.Text(containerSubtitle).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
				})
			}
			if mediaHint != "" {
				ui.Text("采集要求："+mediaHint).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
			}
			if scope == "container_grid" {
				if pl, _ := v.findPlate(containerRef); pl != nil {
					if geom, ok := geometryForPlate(pl.Format, pl.Topology, pl.Rows, pl.Columns); ok {
						countsByWell := map[string]int{}
						for _, th := range thumbs {
							if th.WellID != "" {
								countsByWell[strings.ToUpper(th.WellID)]++
							}
						}
						wellGroups := pl.WellGroups()
						var blankSet, excludedSet map[string]bool
						blankCount, exclCount := 0, 0
						if v.Doc != nil {
							if g := BuildSciGraph(v.Doc); g != nil {
								if sc := g.ContainerByID(containerRef); sc != nil {
									blankSet = sc.BlankSet
									blankCount = sc.BlankWells
									excludedSet = sc.ExcludedSet
									exclCount = sc.ExcludedWells
								}
							}
						}
						var previewWells []string
						for r := 0; r < geom.Rows; r++ {
							for col := 0; col < geom.Columns; col++ {
								wID := fmt.Sprintf("%s%d", rowLabel(r), col+1)
								if ((blankSet != nil && blankSet[wID]) || (excludedSet != nil && excludedSet[wID])) && countsByWell[wID] == 0 {
									continue
								}
								if wellGroups[wID] != "" || countsByWell[wID] > 0 {
									previewWells = append(previewWells, wID)
								}
							}
						}
						if len(previewWells) == 0 {
							for r := 0; r < geom.Rows && len(previewWells) < 8; r++ {
								for col := 0; col < geom.Columns && len(previewWells) < 8; col++ {
									previewWells = append(previewWells, fmt.Sprintf("%s%d", rowLabel(r), col+1))
								}
							}
						}
						if len(previewWells) > 12 {
							previewWells = previewWells[:12]
						}
						if blankCount > 0 || exclCount > 0 {
							var exclParts []string
							if blankCount > 0 {
								exclParts = append(exclParts, fmt.Sprintf("%d 个空白/PBS 边缘孔", blankCount))
							}
							if exclCount > 0 {
								exclParts = append(exclParts, fmt.Sprintf("%d 个异常孔", exclCount))
							}
							ui.Textf("有效实验孔 %d 孔（已自动排除 %s）", len(previewWells), strings.Join(exclParts, "、")).
								Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
						}
						ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
							for _, wID := range previewWells {
								wID := wID
								nCnt := countsByWell[wID]
								label := fmt.Sprintf("%s %d/%d", wID, nCnt, slots)
								bg := tok.Elevated
								fg := tok.TextMuted
								borderCol := tok.Border
								if nCnt >= slots {
									bg = tok.SuccessBg
									fg = tok.Success
								} else if nCnt > 0 {
									bg = tok.AccentSoftBg
									fg = tok.Accent
								}
								sampleName := strings.TrimSpace(pl.Samples[wID])
								canLiveBind := !v.ReadOnly && v.UnifiedLive && (v.OnPickAttachmentForWell != nil || v.OnPickAttachmentFile != nil)
								canRunBind := v.Mode == ModeRun && !v.ReadOnly && v.OnLinkAsset != nil
								if canLiveBind || canRunBind {
									pillHov := ui.NewSignal(false)
									dragOv := ui.NewSignal(false)
									pill := ui.ButtonBase().Key("att-well:"+moduleID+":"+wID).
										Style(
											mygostyle.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
											mygostyle.Radius(float32(tok.ControlRadius)),
											mygostyle.Background(func() mygostyle.Color {
												if pillHov.Get() || dragOv.Get() {
													return tok.AccentSoftBg
												}
												return bg
											}),
											mygostyle.BorderWidth(1),
											mygostyle.BorderColor(func() mygostyle.Color {
												if pillHov.Get() || dragOv.Get() {
													return tok.Accent
												}
												return borderCol
											}),
										).OnHover(pillHov.Set).Label("挂载照片到 " + wID)
									pill.Children(func() {
										ui.Row().Style(mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
											glyph := geo.StatusPlanned
											gOpts := []geo.StatusOption{geo.WithStatusSize(11)}
											if nCnt >= slots {
												glyph = geo.StatusDone
												gOpts = append(gOpts, geo.WithStatusLabel("已完成"))
											} else if nCnt > 0 {
												glyph = geo.StatusActive
												gOpts = append(gOpts, geo.WithStatusProgress(float32(nCnt)/float32(slots)), geo.WithStatusLabel("部分关联"))
											}
											geo.StatusGlyph(tok.Tokens, glyph, gOpts...)
											ui.Text(label).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(func() mygostyle.Color {
												if pillHov.Get() || dragOv.Get() {
													return tok.Accent
												}
												return fg
											}), mygostyle.FontFeatures("tnum"))
										})
									})
									tip := "选择或拖入图片到 " + wID
									if sampleName != "" {
										tip = fmt.Sprintf("选择或拖入图片到 %s（%s）", wID, sampleName)
									}
									components.Tooltip(pill, tip)
									pill.OnFileDragOver(dragOv.Set)
									pill.OnFileDrop(func(dropped []string) {
										if len(dropped) > 0 && v.OnAttachFilesForWell != nil {
											v.OnAttachFilesForWell(v.StepID, moduleID, wID, dropped)
										}
									})
									pill.OnClick(func() {
										if canRunBind {
											v.OnLinkAsset(v.StepID, moduleID, wID)
										} else if v.OnPickAttachmentForWell != nil {
											v.OnPickAttachmentForWell(v.StepID, moduleID, wID)
										} else if v.OnPickAttachmentFile != nil {
											v.OnPickAttachmentFile(v.StepID, moduleID)
										}
									})
								} else {
									ui.Row().Style(mygostyle.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(bg), mygostyle.BorderWidth(1), mygostyle.BorderColor(borderCol), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
										glyph := geo.StatusPlanned
										gOpts := []geo.StatusOption{geo.WithStatusSize(11)}
										if nCnt >= slots {
											glyph = geo.StatusDone
											gOpts = append(gOpts, geo.WithStatusLabel("已完成"))
										} else if nCnt > 0 {
											glyph = geo.StatusActive
											gOpts = append(gOpts, geo.WithStatusProgress(float32(nCnt)/float32(slots)), geo.WithStatusLabel("部分关联"))
										}
										geo.StatusGlyph(tok.Tokens, glyph, gOpts...)
										ui.Text(label).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(fg), mygostyle.FontFeatures("tnum"))
									})
								}
							}
						})
					}
				}
			}
			if len(thumbs) > 0 {
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
					for _, th := range thumbs {
						th := th
						resolvedPath := resolveFigurePath(v.BaseDir, th.FilePath)
						thumbBtn := ui.ButtonBase().Style(mygostyle.Width(float32(tok.Spacing48)*2.7), mygostyle.Padding(float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Elevated), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Border)).Children(func() {
							ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
								if resolvedPath != "" {
									if imgSrc, errText := v.cachedImageFile(resolvedPath); errText == "" && imgSrc != nil {
										ui.Image(func() ui.ImageSource { return imgSrc }).Style(mygostyle.Height(float32(tok.Spacing48) * 1.5))
									} else {
										ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(float32(tok.Spacing48)*1.5), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Surface)).Children(func() {
											ui.Text(firstNonEmpty(errText, "图片不可用")).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
										})
									}
								}
								lbl := firstNonEmpty(th.Label, th.AssetID)
								if th.WellID != "" {
									lbl = fmt.Sprintf("%s #%d · %s", th.WellID, th.FovIndex, lbl)
								}
								ui.Text(lbl).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text), mygostyle.FontFeatures("tnum"))
							})
						})
						thumbBtn.OnClick(func() {
							cp := th
							v.ExpandedAsset = &cp
							v.AssetZoom = 1
							v.assetOpen = true
							v.invalidate()
						})
					}
				})
			} else {
				emptyMsg := "暂无关联图片或文件"
				if scope == "container_grid" {
					emptyMsg = fmt.Sprintf("计划每孔 %d 视野 · 当前 0 个已关联", slots)
				}
				ui.Row().Style(mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
					geo.StatusGlyph(tok.Tokens, geo.StatusDraft, geo.WithStatusSize(12), geo.WithStatusLabel("待关联"))
					ui.Text(emptyMsg).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted), mygostyle.FontFeatures("tnum"))
				})
			}
			if !v.ReadOnly && v.UnifiedLive && v.OnPickAttachmentFile != nil {
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Justify(mygostyle.Start)).Children(func() {
					components.Button("+ 挂载图片 / 文件", components.ButtonGhost).OnClick(func() {
						v.OnPickAttachmentFile(v.StepID, moduleID)
					})
				})
			} else if v.Mode == ModeRun && !v.ReadOnly && v.OnLinkAsset != nil {
				iconButton(lucide.Paperclip(), "关联图片 / 文件", components.ButtonSecondary).OnClick(func() {
					v.OnLinkAsset(v.StepID, moduleID, "")
				})
			}
			if v.assetOpen && v.ExpandedAsset != nil {
				exp := *v.ExpandedAsset
				if v.AssetZoom <= 0 {
					v.AssetZoom = 1
				}
				if isMobileAsterdocViewport(v) {
					assetTitle := firstNonEmpty(exp.Label, exp.AssetID)
					renderResponsiveLightboxPage("mb-asset-dlg:"+moduleID, tok, assetTitle, func() {
						v.assetOpen = false
						v.invalidate()
					}, func() {
						if exp.WellID != "" {
							inlineBadge(fmt.Sprintf("%s #%d", exp.WellID, exp.FovIndex))
						}
						for _, z := range []float32{1.0, 1.5, 2.0} {
							z := z
							btnStyle := components.ButtonOutline
							if v.AssetZoom == z {
								btnStyle = components.ButtonSecondary
							}
							components.Button(fmt.Sprintf("%d%%", int(z*100)), btnStyle).OnClick(func() {
								v.AssetZoom = z
								v.invalidate()
							})
						}
						if v.OnOpenExternalAsset != nil {
							components.Button("系统打开", components.ButtonOutline).OnClick(func() {
								v.OnOpenExternalAsset(exp)
							})
						}
					}, func(maxCanvasH float32) {
						if resolvedExp := resolveFigurePath(v.BaseDir, exp.FilePath); resolvedExp != "" {
							imgSrc, errText := v.cachedImageFile(resolvedExp)
							if errText == "" && imgSrc != nil {
								ui.ScrollView().Style(mygostyle.Overflow(mygostyle.ScrollBoth), mygostyle.Width(mygostyle.Fill), mygostyle.MaxHeight(maxCanvasH)).Children(func() {
									ui.Image(func() ui.ImageSource { return imgSrc }).Style(mygostyle.Height(260 * v.AssetZoom))
								})
							} else {
								ui.Text("文件预览不可用："+firstNonEmpty(errText, resolvedExp)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
							}
						}
					}, nil)
				} else {
					assetOpenSig := boolSignalFromPtr(v, "att_open:"+moduleID, &v.assetOpen)
					ui.Box().Key("asset-dlg:" + moduleID).Children(func() {
						components.Dialog(assetOpenSig, func(panel ui.Element) {
							panel.Style(mygostyle.Width(float32(tok.Spacing48)*14), mygostyle.Gap(float32(tok.Spacing12))).Children(func() {
								ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
									ui.Text(firstNonEmpty(exp.Label, exp.AssetID)).Style(mygostyle.FontSize(float32(tok.TextSection)), mygostyle.FontWeight(mygostyle.Semibold), mygostyle.TextColor(tok.Text))
									if exp.WellID != "" {
										inlineBadge(fmt.Sprintf("%s #%d", exp.WellID, exp.FovIndex))
									}
									ui.Spacer()
									for _, z := range []float32{1.0, 1.5, 2.0} {
										z := z
										btnStyle := components.ButtonOutline
										if v.AssetZoom == z {
											btnStyle = components.ButtonSecondary
										}
										components.Button(fmt.Sprintf("%d%%", int(z*100)), btnStyle).OnClick(func() {
											v.AssetZoom = z
											v.invalidate()
										})
									}
									if v.OnOpenExternalAsset != nil {
										components.Button("系统打开", components.ButtonOutline).OnClick(func() {
											v.OnOpenExternalAsset(exp)
										})
									}
									components.Button("关闭", components.ButtonOutline).OnClick(func() {
										v.assetOpen = false
										assetOpenSig.Set(false)
										v.invalidate()
									})
								})
								if resolvedExp := resolveFigurePath(v.BaseDir, exp.FilePath); resolvedExp != "" {
									imgSrc, errText := v.cachedImageFile(resolvedExp)
									if errText == "" && imgSrc != nil {
										ui.ScrollView().Style(mygostyle.Overflow(mygostyle.ScrollBoth), mygostyle.Width(mygostyle.Fill), mygostyle.MaxHeight(460)).Children(func() {
											ui.Image(func() ui.ImageSource { return imgSrc }).Style(mygostyle.Height(300 * v.AssetZoom))
										})
									} else {
										ui.Text("文件预览不可用："+firstNonEmpty(errText, resolvedExp)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
									}
								}
							})
						})
					})
				}
			}
		})
	}
	if v.UnifiedLive {
		renderUnifiedModuleShell(v, lucide.Paperclip(), moduleID, title, scopeBadge, editableDesign, func() {
			if editableDesign {
				cfgOpen := v.ensureWidgetBool("att_cfg_open:" + moduleID)
				cfgOpenSig := boolSignalFromPtr(v, "att_cfg_open:"+moduleID, cfgOpen)
				cfgBtn := compactIconButton(lucide.SlidersHorizontal(), "归档设置", components.ButtonGhost)
				components.Tooltip(cfgBtn, "归档方式与关联设置")
				cfgBtn.OnClick(func() {
					next := !cfgOpenSig.Peek()
					*cfgOpen = next
					cfgOpenSig.Set(next)
					v.invalidate()
				})
				components.Popover(cfgBtn, cfgOpenSig, func(panel ui.Element) {
					panel.Style(
						mygostyle.Width(float32(tok.Spacing48)*5.4),
						mygostyle.Padding(float32(tok.Spacing12)),
						mygostyle.Background(tok.Surface),
						mygostyle.BorderWidth(1),
						mygostyle.BorderColor(tok.Border),
						mygostyle.Radius(float32(tok.PanelRadius)),
						mygostyle.Gap(float32(tok.Spacing8)),
					).Children(renderConfigControls)
				})
			}
		}, renderBody)
		return
	}
	moduleCardFrame(v, lucide.Paperclip(), title, scopeBadge, nil, renderBody)
}

func (v *View) renderSubflow(data map[string]any) {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	moduleID := textValue(data, "id")
	title := firstNonEmpty(textValue(data, "title"), "子流程")
	items := mapSlice(data["items"])
	collapsedDefault, _ := data["collapsed"].(bool)
	openPtr := v.ensureWidgetBoolInit("sf:"+moduleID, !collapsedDefault)
	editableDesign := v.Mode == ModeDesign && !v.ReadOnly && v.Can(PermDocumentEdit)

	if coreasterdoc.IsWorkflowDAGSubflow(data) {
		v.renderWorkflowDAG(tok, data, editableDesign)
		return
	}

	openSig := boolSignalFromPtr(v, "sf:"+moduleID, openPtr)
	renderSubflowBody := func() {
		components.Collapsible(fmt.Sprintf("展开子步骤明细（%d）", len(items)), openSig, func() {
			itemsCol := ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing4), 0, 0, 0))
			itemsCol.Dividers(mygostyle.Rule{Width: 1, Color: tok.HairlineDivider})
			itemsCol.Children(func() {
				if len(items) == 0 {
					ui.Text("暂无子步骤").
						Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
				}
				for idx, it := range items {
					idx := idx
					sid := textValue(it, "id")
					stitle := textValue(it, "title")
					snote := textValue(it, "note")
					doneInline, _ := it["done"].(bool)
					donePtr := v.ensureWidgetBool("sf_chk:" + moduleID + ":" + sid)
					if v.UnifiedLive {
						*donePtr = doneInline || v.CheckedItems[sid] || v.CheckedItems[v.StepID+":"+sid]
					}
					initDone := *donePtr
					flashKey := fmt.Sprintf("sf-flash:%s:%s", moduleID, sid)
					swipeKey := fmt.Sprintf("sf-swipe:%s:%d:%s", moduleID, idx, sid)
					isLabSubSwipe := v.MobileCompact && !v.ReadOnly && (v.LabMode || v.Mode == ModeRun)
					sfBg := mygostyle.Transparent
					if v.isSwipeFlashActive(flashKey) {
						sfBg = tok.SuccessBg
					}
					renderSubRow := func() {
						sfAttrs := []mygostyle.Attr{
							mygostyle.Width(mygostyle.Fill),
							mygostyle.Padding(float32(tok.Spacing8), float32(tok.Spacing4)),
							mygostyle.Radius(float32(tok.ControlRadius)),
							mygostyle.Background(sfBg),
							mygostyle.Hover(mygostyle.Background(tok.GhostHover)),
							mygostyle.Align(mygostyle.Center),
							mygostyle.Gap(float32(tok.Spacing8)),
							theme.AccordionTransition(),
						}
						if v.MobileCompact {
							sfAttrs = append(sfAttrs, mygostyle.MinHeight(float32(tok.Spacing48)))
						}
						sfRow := ui.Row().Key("sf-row:" + moduleID + ":" + sid).Style(sfAttrs...)
						sfRow.Children(func() {
							ui.Textf("%d.", idx+1).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Accent), mygostyle.FontFeatures("tnum"), mygostyle.NoShrink(true))
							if (v.UnifiedLive || v.Mode == ModeRun) && !v.ReadOnly {
								doneSig := ui.NewSignal(initDone)
								ui.Watch(doneSig.Get, func(cur, _ bool) {
									if cur != initDone {
										*donePtr = cur
										if v.UnifiedLive {
											next := cloneRowsSlice(items)
											if idx < len(next) {
												next[idx]["done"] = cur
												v.emitAnyModuleEdit(moduleID, map[string]any{"items": next})
											}
										}
										if v.OnToggleCheck != nil {
											v.OnToggleCheck(v.StepID, sid, cur)
										}
									}
								})
								components.Checkbox(doneSig, "").Label(stitle)
								lblBtn := ui.ButtonBase().Key("sf-lbl:"+moduleID+":"+sid).Label(stitle).Style(
									mygostyle.Grow(1),
									mygostyle.MinWidth(0),
									mygostyle.Padding(0),
									mygostyle.Background(mygostyle.Transparent),
									mygostyle.BorderWidth(0),
									mygostyle.Justify(mygostyle.Start),
									mygostyle.Cursor(mygostyle.CursorPointer),
								)
								lblBtn.Children(func() {
									ui.Text(stitle).Style(
										mygostyle.Width(mygostyle.Fill),
										mygostyle.FontSize(float32(tok.TextBody)),
										mygostyle.TextColor(tok.Text),
										mygostyle.LineHeight(1.4),
									)
								})
								lblBtn.OnClick(func() {
									doneSig.Set(!doneSig.Peek())
								})
							} else {
								st := geo.StatusPlanned
								if initDone {
									st = geo.StatusDone
								}
								geo.StatusGlyph(tok.Tokens, st, geo.WithStatusSize(13))
								ui.Box().Style(mygostyle.Grow(1), mygostyle.MinWidth(0)).Children(func() {
									ui.Text(stitle).Style(
										mygostyle.Width(mygostyle.Fill),
										mygostyle.FontSize(float32(tok.TextBody)),
										mygostyle.TextColor(tok.Text),
										mygostyle.LineHeight(1.4),
									)
								})
							}
							if snote != "" {
								ui.Text(snote).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted), mygostyle.NoShrink(true))
							}
							if editableDesign {
								delBtn := compactIconButton(lucide.Trash(), "删除子步骤", components.ButtonGhost)
								delBtn.Style(mygostyle.NoShrink(true))
								delBtn.OnClick(func() {
									next := removeSliceIndex(items, idx)
									v.emitAnyModuleEdit(moduleID, map[string]any{"items": next})
								})
							}
						})
					}
					if isLabSubSwipe {
						doneLbl := "完成"
						if *donePtr {
							doneLbl = "撤销"
						}
						timerLbl := "计时"
						if _, tmData, ok := v.findStepTimerForStep(v.StepID); ok && strings.EqualFold(textValue(tmData, "status"), "running") {
							timerLbl = "暂停"
						}
						mobile.SwipeRow(v.ensureSwipeState(swipeKey), mobile.SwipeOptions{
							Leading: []mobile.SwipeAction{{
								Label: doneLbl,
								Color: tok.Success,
								OnTap: func() {
									nextDone := !*donePtr
									*donePtr = nextDone
									if v.UnifiedLive {
										next := cloneRowsSlice(items)
										if idx < len(next) {
											next[idx]["done"] = nextDone
											v.emitAnyModuleEdit(moduleID, map[string]any{"items": next})
										}
									}
									if v.CheckedItems == nil {
										v.CheckedItems = map[string]bool{}
									}
									v.CheckedItems[sid] = nextDone
									if v.OnToggleCheck != nil {
										v.OnToggleCheck(v.StepID, sid, nextDone)
									}
									v.recordSwipeFlash(flashKey)
									mygo.Haptics.Success()
								},
							}},
							Trailing: []mobile.SwipeAction{{
								Label: timerLbl,
								Color: tok.Accent,
								OnTap: func() {
									v.ToggleStepTimerForStep(v.StepID)
									mygo.Haptics.Medium()
								},
							}},
						}, renderSubRow).Key(swipeKey)
					} else {
						renderSubRow()
					}
				}
				if editableDesign {
					newTitle := v.ensureWidgetDraft("sf:"+moduleID+":new_title", "")
					newNote := v.ensureWidgetDraft("sf:"+moduleID+":new_note", "")
					newTitleSig := stringSignalFromPtr(v, "sf:"+moduleID+":new_title", newTitle)
					newNoteSig := stringSignalFromPtr(v, "sf:"+moduleID+":new_note", newNote)
					addSub := func() {
						titleVal := strings.TrimSpace(firstNonEmpty(newTitleSig.Peek(), *newTitle))
						noteVal := strings.TrimSpace(firstNonEmpty(newNoteSig.Peek(), *newNote))
						if titleVal == "" {
							return
						}
						next := append([]map[string]any{}, items...)
						entry := map[string]any{
							"id":    fmt.Sprintf("sf-%s-%d", sanitizeIDFrag(titleVal), len(items)+1),
							"title": titleVal,
						}
						if noteVal != "" {
							entry["note"] = noteVal
						}
						next = append(next, entry)
						v.emitAnyModuleEdit(moduleID, map[string]any{"items": next})
						newTitleSig.Set("")
						newNoteSig.Set("")
						*newTitle = ""
						*newNote = ""
					}
					ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(float32(tok.Spacing8)), mygostyle.Padding(float32(tok.Spacing4), 0, 0, 0), mygostyle.Align(mygostyle.Center)).Children(func() {
						ui.Box().Style(mygostyle.Grow(1), mygostyle.MinWidth(0)).Children(func() {
							tb := components.TextBox(newTitleSig, components.TextBoxOptions{Placeholder: "新增子步骤描述…"})
							tb.OnSubmit(addSub)
						})
						ui.Box().Style(mygostyle.Width(float32(tok.Spacing48)*2.5), mygostyle.NoShrink(true)).Children(func() {
							tbNote := components.TextBox(newNoteSig, components.TextBoxOptions{Placeholder: "备注（可选）"})
							tbNote.OnSubmit(addSub)
						})
						components.Button("添加子步", components.ButtonSecondary).Style(mygostyle.Shrink(0)).OnClick(addSub)
					})
				}
			})
		})
	}
	isNested := v.StepID != ""
	if isNested && !v.UnifiedLive {
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing4), 0), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(1), mygostyle.Background(tok.HairlineDivider))
			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Icon(lucide.GitBranch()).Style(mygostyle.Width(float32(tok.IconSm)), mygostyle.Height(float32(tok.IconSm)), mygostyle.TextColor(tok.TextMuted))
				ui.Text(title).Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.FontWeight(mygostyle.Semibold), mygostyle.TextColor(tok.Text))
				ui.Spacer()
				sfDone := 0
				for _, it := range items {
					sid := textValue(it, "id")
					doneInline, _ := it["done"].(bool)
					if doneInline || (sid != "" && (v.CheckedItems[sid] || v.CheckedItems[v.StepID+":"+sid])) {
						sfDone++
					}
				}
				if len(items) > 0 {
					renderChecklistProgressIndicator(tok, sfDone, len(items))
				}
				ui.Textf("%d 项", len(items)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted), mygostyle.FontFeatures("tnum"))
			})
			renderSubflowBody()
		})
		return
	}
	moduleCardFrame(v, lucide.GitBranch(), title, fmt.Sprintf("%d 项", len(items)), nil, renderSubflowBody)
}

func (v *View) ensureSwipeState(key string) *mobile.SwipeState {
	if v.swipeStates == nil {
		v.swipeStates = map[string]*mobile.SwipeState{}
	}
	st, ok := v.swipeStates[key]
	if !ok || st == nil {
		st = &mobile.SwipeState{}
		v.swipeStates[key] = st
	}
	return st
}

func (v *View) recordSwipeFlash(key string) {
	if v.swipeFlashTimers == nil {
		v.swipeFlashTimers = map[string]time.Time{}
	}
	v.swipeFlashTimers[key] = time.Now()
}

func (v *View) isSwipeFlashActive(key string) bool {
	if v.swipeFlashTimers == nil {
		return false
	}
	ts, ok := v.swipeFlashTimers[key]
	if !ok || ts.IsZero() {
		return false
	}
	rem := 550*time.Millisecond - time.Since(ts)
	if rem > 0 {
		if v.inHostRender {
			if c := ui.Current(); c != nil {
				c.After(rem, v.invalidate)
			}
		}
		return true
	}
	delete(v.swipeFlashTimers, key)
	return false
}

func (v *View) applyChecklistItemState(moduleID string, items []map[string]any, idx int, cid string, checked bool) {
	if v.CheckedItems == nil {
		v.CheckedItems = map[string]bool{}
	}
	v.CheckedItems[cid] = checked
	if idx >= 0 && idx < len(items) {
		next := cloneRowsSlice(items)
		next[idx]["done"] = checked
		v.emitAnyModuleEdit(moduleID, map[string]any{"items": next})
	}
	if v.OnToggleCheck != nil {
		v.OnToggleCheck(v.StepID, cid, checked)
	}
}

// ToggleChecklistSwipeDone toggles checklist item idx in checklist module moduleID
// (used by ModeLab right-swipe action and tests).
func (v *View) ToggleChecklistSwipeDone(moduleID string, itemIdx int) bool {
	if v == nil || v.Doc == nil || v.ReadOnly {
		return false
	}
	var chkData map[string]any
	ownerStepID := v.StepID
	if m := findModuleByID(v.Doc, moduleID); m != nil && m.Kind == "checklist" {
		chkData = m.Data
	} else {
		for _, sm := range v.Doc.Modules {
			if sm.Kind != "step" {
				continue
			}
			for _, bm := range mapSlice(sm.Data["blocks"]) {
				if textValue(bm, "kind") == "checklist" && textValue(bm, "id") == moduleID {
					chkData = bm
					ownerStepID = sm.ID
					break
				}
			}
			if chkData != nil {
				break
			}
		}
	}
	if chkData == nil {
		return false
	}
	items := mapSlice(chkData["items"])
	if itemIdx < 0 || itemIdx >= len(items) {
		return false
	}
	cid := firstNonEmpty(textValue(items[itemIdx], "id"), fmt.Sprintf("chk-%d", itemIdx+1))
	doneInline, _ := items[itemIdx]["done"].(bool)
	curDone := doneInline || v.CheckedItems[cid] || v.CheckedItems[ownerStepID+":"+cid]
	nextDone := !curDone
	if chkPtr := v.ensureWidgetBool("chk:" + moduleID + ":" + cid); chkPtr != nil {
		*chkPtr = nextDone
	}
	prevStep := v.StepID
	v.StepID = ownerStepID
	v.applyChecklistItemState(moduleID, items, itemIdx, cid, nextDone)
	v.StepID = prevStep
	v.recordSwipeFlash(fmt.Sprintf("chk-flash:%s:%s", moduleID, cid))
	if v.MobileCompact {
		mygo.Haptics.Success()
	}
	return true
}

func (v *View) findStepTimerForStep(stepID string) (moduleID string, data map[string]any, found bool) {
	if v == nil || v.Doc == nil {
		return "", nil, false
	}
	if stepID != "" {
		if sm := findModuleByID(v.Doc, stepID); sm != nil && sm.Kind == "step" {
			for _, bm := range mapSlice(sm.Data["blocks"]) {
				if textValue(bm, "kind") == "timer" {
					return textValue(bm, "id"), bm, true
				}
			}
		}
		if stTree := ParseStepTree(v.Doc.Source, v.Doc); stTree != nil {
			if sn := stTree.ByID[stepID]; sn != nil {
				for _, oid := range sn.OwnedModuleIDs {
					if om := findModuleByID(v.Doc, oid); om != nil && om.Kind == "timer" {
						return om.ID, om.Data, true
					}
				}
			}
		}
	}
	for _, fm := range flattenAllDocModules(v.Doc) {
		if fm.Kind == "timer" {
			return fm.ID, fm.Data, true
		}
	}
	return "", nil, false
}

// ToggleStepTimerForStep starts or pauses the timer associated with stepID (or the first
// timer in the document). If no timer exists and OnMobileOpenTimer is set, opens the timer drawer.
func (v *View) ToggleStepTimerForStep(stepID string) (moduleID, nextStatus string, ok bool) {
	if v == nil || v.ReadOnly {
		return "", "", false
	}
	tmID, tmData, found := v.findStepTimerForStep(stepID)
	if !found || tmID == "" {
		if v.OnMobileOpenTimer != nil {
			v.OnMobileOpenTimer()
			return "", "open_drawer", true
		}
		return "", "", false
	}
	ownerStepID := stepID
	if ownerStepID == "" && v.Doc != nil {
		for _, sm := range v.Doc.Modules {
			if sm.Kind != "step" {
				continue
			}
			for _, bm := range mapSlice(sm.Data["blocks"]) {
				if textValue(bm, "kind") == "timer" && textValue(bm, "id") == tmID {
					ownerStepID = sm.ID
					break
				}
			}
			if ownerStepID != "" {
				break
			}
		}
	}
	curStatus := strings.ToLower(strings.TrimSpace(textValue(tmData, "status")))
	if curStatus == "" {
		if rt, hasRT := v.TimerStates[tmID]; hasRT && rt.Status != "" {
			curStatus = strings.ToLower(strings.TrimSpace(rt.Status))
		} else {
			curStatus = "idle"
		}
	}
	prevStep := v.StepID
	if ownerStepID != "" {
		v.StepID = ownerStepID
	}
	defer func() { v.StepID = prevStep }()

	if curStatus == "running" {
		baseElapsed := int(numOrZero(tmData["elapsed_sec"]))
		if tStart, err := time.Parse(time.RFC3339, textValue(tmData, "started_at")); err == nil {
			if delta := int(time.Since(tStart).Seconds()); delta > 0 {
				baseElapsed += delta
			}
		}
		v.emitAnyModuleEdit(tmID, map[string]any{
			"status":      "paused",
			"elapsed_sec": baseElapsed,
			"started_at":  "",
		})
		if v.OnTimerAction != nil {
			v.OnTimerAction(ownerStepID, tmID, "pause")
		}
		if v.MobileCompact {
			mygo.Haptics.Medium()
		}
		return tmID, "paused", true
	}
	v.emitAnyModuleEdit(tmID, map[string]any{
		"status":     "running",
		"started_at": time.Now().UTC().Format(time.RFC3339),
	})
	if v.OnTimerAction != nil {
		v.OnTimerAction(ownerStepID, tmID, "start")
	}
	if v.MobileCompact {
		mygo.Haptics.Medium()
	}
	return tmID, "running", true
}

func (v *View) docPlateWellResolver(data map[string]any) func() []coreasterdoc.PlateWellState {
	if v == nil || v.Doc == nil {
		return nil
	}
	plateID := firstNonEmpty(textValue(data, "plate_ref"), textValue(data, "container_ref"))
	var target *Plate
	flat, _ := flattenModules(v.Doc.Modules)
	for _, m := range flat {
		if m.Kind == "plate" && m.Plate != nil {
			if plateID == "" || m.ID == plateID {
				target = m.Plate
				break
			}
		}
	}
	if target == nil {
		return nil
	}
	wells := PlateToCoreWellStates(target)
	return func() []coreasterdoc.PlateWellState {
		return wells
	}
}

func sameIntSlice(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (v *View) docCalcBindingOptions() ([]vizui.ContainerBindingOption, []vizui.GroupBindingOption) {
	if v == nil || v.Doc == nil {
		return nil, nil
	}
	flat, _ := flattenModules(v.Doc.Modules)
	var containers []vizui.ContainerBindingOption
	for _, m := range flat {
		if m.Kind == "plate" && m.Plate != nil {
			title := strings.TrimSpace(m.Plate.Title)
			if title == "" {
				title = firstNonEmpty(textValue(m.Data, "title"), m.ID)
			}
			var layerVals map[string][]string
			if sp := uniqueSortedLayerValues(m.Plate, "stain_panel"); len(sp) > 0 {
				layerVals = map[string][]string{"stain_panel": sp}
			}
			wellN := len(m.Plate.WellGroups())
			if wellN == 0 && len(m.Plate.Roles) > 0 {
				wellN = len(m.Plate.Roles)
			}
			containers = append(containers, vizui.ContainerBindingOption{
				ID:          m.ID,
				Title:       title,
				WellCount:   wellN,
				Topology:    m.Plate.Topology,
				LayerValues: layerVals,
			})
		}
	}
	var groups []vizui.GroupBindingOption
	for _, g := range v.Doc.GroupList() {
		groups = append(groups, vizui.GroupBindingOption{
			ID:   g.ID,
			Name: g.Name,
			Role: g.Role,
		})
	}
	return containers, groups
}

func cloneStringAnyMap(src map[string]any) map[string]any {
	out := make(map[string]any, len(src))
	for k, val := range src {
		out[k] = val
	}
	return out
}

func optionalNumSig(raw any) string {
	if raw == nil {
		return ""
	}
	if v, ok := numericValue(raw); ok {
		return fmt.Sprintf("%.6g", v)
	}
	return fmt.Sprint(raw)
}

func wave1SeedingDataSig(data map[string]any, inMap map[string]any) string {
	return fmt.Sprintf("p=%s|c=%s|sm=%s|sc=%s|g=%v|w=%v|tc=%.4f|vw=%.4f|ov=%.4f|df=%.4f|sq=%v|dc=%v|mc=%.0f|as=%s|av=%s|cv=%s|mv=%s|mp=%s",
		textValue(data, "plate_ref"), textValue(data, "container_ref"),
		textValue(inMap, "source_mode"), textValue(inMap, "target_scope"),
		inMap["group_ids"], inMap["explicit_wells"],
		numOrDefault(inMap["target_cells_per_well"], 5000),
		numOrDefault(inMap["volume_per_well_ul"], 100),
		numOrDefault(inMap["overage_pct"], 10),
		numOrDefault(inMap["dilution_factor"], 1),
		inMap["square_counts"], inMap["dead_counts"],
		numOrDefault(inMap["target_well_count"], 0),
		optionalNumSig(inMap["actual_stock_cells_per_ml"]),
		optionalNumSig(inMap["available_stock_volume_ul"]),
		optionalNumSig(inMap["chamber_volume_ml"]),
		optionalNumSig(inMap["min_viability_warn_pct"]),
		optionalNumSig(inMap["min_pipette_warn_ul"]),
	)
}

func wave1RatioDataSig(data map[string]any, inMap map[string]any) string {
	return fmt.Sprintf("p=%s|c=%s|sm=%s|sc=%s|g=%v|w=%v|lf=%v|er=%v|rd=%.4f|vt=%.4f|ov=%.4f|mc=%.0f|sl=%s|dl=%s",
		textValue(data, "plate_ref"), textValue(data, "container_ref"),
		textValue(inMap, "source_mode"), textValue(inMap, "target_scope"),
		inMap["group_ids"], inMap["explicit_wells"],
		inMap["layer_filter"], inMap["exclude_roles"],
		numOrDefault(inMap["ratio_denom"], 10),
		numOrDefault(inMap["volume_per_target_ul"], 100),
		numOrDefault(inMap["overage_pct"], 10),
		numOrDefault(inMap["target_well_count"], 0),
		textValue(inMap, "stock_label"), textValue(inMap, "diluent_label"),
	)
}

func (v *View) renderWave1SeedingCalculator(tok theme.Tokens, moduleID, title string, data map[string]any, editable bool) {
	inMap := calcInputsMap(data)
	inputs, buildErr := buildWave1CellSeedingInputs(v.Doc, data, v.CalcActuals)
	if buildErr != nil {
		// G-005A-3: Preserve existing design parameters when linked plate temporarily has 0 wells or target lookup fails.
		if inputs.Seed.TargetCellsPerWell <= 0 {
			inputs.Seed.TargetCellsPerWell = numOrDefault(inMap["target_cells_per_well"], 5000)
		}
		if inputs.Seed.VolumePerWellUL <= 0 {
			inputs.Seed.VolumePerWellUL = numOrDefault(inMap["volume_per_well_ul"], 100)
		}
		if inputs.Seed.OveragePct == 0 {
			inputs.Seed.OveragePct = numOrDefault(inMap["overage_pct"], 10)
		}
		if inputs.Seed.TargetWellCount == 0 {
			inputs.Seed.TargetWellCount = int(numOrDefault(inMap["target_well_count"], 0))
		}
		if inputs.Count.DilutionFactor <= 0 {
			inputs.Count.DilutionFactor = numOrDefault(inMap["dilution_factor"], 1)
		}
		if inputs.Count.ChamberVolumeML <= 0 {
			inputs.Count.ChamberVolumeML = numOrDefault(inMap["chamber_volume_ml"], 1e-4)
		}
		if inputs.Count.MinViabilityWarnPct <= 0 {
			inputs.Count.MinViabilityWarnPct = numOrDefault(inMap["min_viability_warn_pct"], 90)
		}
		if inputs.Seed.ActualStockCellsPerML == nil {
			if val, ok := numericValue(inMap["actual_stock_cells_per_ml"]); ok && val > 0 {
				inputs.Seed.ActualStockCellsPerML = &val
			}
		}
		if inputs.Seed.AvailableStockVolumeUL == nil {
			if val, ok := numericValue(inMap["available_stock_volume_ul"]); ok && val >= 0 {
				inputs.Seed.AvailableStockVolumeUL = &val
			}
		}
		if inputs.Seed.MinPipetteWarnUL <= 0 {
			if val, ok := numericValue(inMap["min_pipette_warn_ul"]); ok && val > 0 {
				inputs.Seed.MinPipetteWarnUL = val
			}
		}
	}
	sig := wave1SeedingDataSig(data, inMap)
	if v.vizSeedingStates == nil {
		v.vizSeedingStates = map[string]*cachedSeedingState{}
	}
	plateID := firstNonEmpty(textValue(data, "plate_ref"), textValue(data, "container_ref"), textValue(inMap, "plate_ref"))
	scopeStr := firstNonEmpty(textValue(inMap, "target_scope"), string(coreasterdoc.ScopeCellSeededWells))
	srcMode := strings.ToLower(strings.TrimSpace(firstNonEmpty(textValue(inMap, "source_mode"), textValue(data, "source_mode"))))
	if srcMode == "" {
		if plateID == "" && inputs.Seed.TargetWellCount > 0 {
			srcMode = "manual"
		} else {
			srcMode = "bound"
		}
	}
	layerFilter := map[string]string{}
	if rawLF, ok := inMap["layer_filter"].(map[string]any); ok {
		for k, lv := range rawLF {
			ks := strings.TrimSpace(k)
			vs := strings.TrimSpace(fmt.Sprint(lv))
			if ks != "" && vs != "" && vs != "<nil>" {
				layerFilter[ks] = vs
			}
		}
	}
	if len(layerFilter) == 0 {
		layerFilter = nil
	}
	ref := coreasterdoc.OperationTargetRef{
		ContainerID:   plateID,
		OperationID:   firstNonEmpty(textValue(data, "operation_id"), textValue(inMap, "operation_id")),
		Scope:         coreasterdoc.OperationTargetScope(scopeStr),
		GroupIDs:      calcStringSlice(inMap["group_ids"]),
		ExplicitWells: calcStringSlice(inMap["explicit_wells"]),
		LayerFilter:   layerFilter,
		ExcludeRoles:  calcStringSlice(inMap["exclude_roles"]),
	}
	cached := v.vizSeedingStates[moduleID]
	if cached == nil {
		st := vizui.NewCellSeedingBlockState(title, inputs.Count, inputs.Seed)
		st.SourceMode = srcMode
		st.TargetRef = ref
		cached = &cachedSeedingState{sig: sig, state: st}
		v.vizSeedingStates[moduleID] = cached
	} else if cached.sig != sig {
		cached.state.SourceMode = srcMode
		cached.state.TargetRef = ref
		cached.state.SyncFromExternal(inputs.Count, inputs.Seed)
		cached.sig = sig
	}
	st := cached.state
	st.ID = moduleID
	st.Title = title
	st.Embedded = true
	if mod := findModuleByID(v.Doc, moduleID); mod != nil {
		st.Density = ReadModuleDensityDirective(mod.Body)
	}
	containerOpts, groupOpts := v.docCalcBindingOptions()
	st.ContainerOptions = containerOpts
	st.GroupOptions = groupOpts
	opCtx := BuildDocPlateOperationContext(v.Doc)
	st.OpContext = &opCtx
	st.ResolveWells = v.docPlateWellResolver(data)

	st.ValidationErr = ""
	if buildErr != nil && srcMode != "manual" && (plateID != "" || ref.OperationID != "") {
		st.ValidationErr = buildErr.Error()
	} else if buildErr != nil && (strings.Contains(buildErr.Error(), "稀释倍数") || strings.Contains(buildErr.Error(), "计数") || strings.Contains(buildErr.Error(), "每孔") || strings.Contains(buildErr.Error(), "余量")) {
		st.ValidationErr = buildErr.Error()
	}
	st.ReadOnly = v.ReadOnly || (!editable && !v.LabMode)
	st.OnChange = func() {
		nextInputs := cloneStringAnyMap(inMap)
		nextInputs["square_counts"] = append([]int(nil), st.CountInput.SquareCounts...)
		nextInputs["dead_counts"] = append([]int(nil), st.CountInput.DeadCounts...)
		nextInputs["dilution_factor"] = st.CountInput.DilutionFactor
		if st.CountInput.ChamberVolumeML > 0 {
			nextInputs["chamber_volume_ml"] = st.CountInput.ChamberVolumeML
		}
		if st.CountInput.MinViabilityWarnPct > 0 {
			nextInputs["min_viability_warn_pct"] = st.CountInput.MinViabilityWarnPct
		}
		nextInputs["target_cells_per_well"] = st.SeedingInput.TargetCellsPerWell
		nextInputs["volume_per_well_ul"] = st.SeedingInput.VolumePerWellUL
		nextInputs["overage_pct"] = st.SeedingInput.OveragePct
		if st.SeedingInput.MinPipetteWarnUL > 0 {
			nextInputs["min_pipette_warn_ul"] = st.SeedingInput.MinPipetteWarnUL
		}
		if st.SeedingInput.ActualStockCellsPerML != nil && *st.SeedingInput.ActualStockCellsPerML > 0 {
			nextInputs["actual_stock_cells_per_ml"] = *st.SeedingInput.ActualStockCellsPerML
		} else {
			delete(nextInputs, "actual_stock_cells_per_ml")
		}
		if st.SeedingInput.AvailableStockVolumeUL != nil && *st.SeedingInput.AvailableStockVolumeUL >= 0 {
			nextInputs["available_stock_volume_ul"] = *st.SeedingInput.AvailableStockVolumeUL
		} else {
			delete(nextInputs, "available_stock_volume_ul")
		}
		modeOut := st.SourceMode
		if modeOut == "" {
			modeOut = "bound"
		}
		nextInputs["source_mode"] = modeOut
		if st.TargetRef.Scope != "" {
			nextInputs["target_scope"] = string(st.TargetRef.Scope)
		}
		if len(st.TargetRef.GroupIDs) > 0 {
			nextInputs["group_ids"] = append([]string(nil), st.TargetRef.GroupIDs...)
		} else {
			delete(nextInputs, "group_ids")
		}
		if len(st.TargetRef.ExplicitWells) > 0 {
			nextInputs["explicit_wells"] = append([]string(nil), st.TargetRef.ExplicitWells...)
		} else {
			delete(nextInputs, "explicit_wells")
		}
		if st.TargetRef.OperationID != "" {
			nextInputs["operation_id"] = st.TargetRef.OperationID
		}
		if len(st.TargetRef.LayerFilter) > 0 {
			lfOut := map[string]any{}
			for k, lv := range st.TargetRef.LayerFilter {
				if strings.TrimSpace(k) != "" && strings.TrimSpace(lv) != "" {
					lfOut[k] = lv
				}
			}
			if len(lfOut) > 0 {
				nextInputs["layer_filter"] = lfOut
			} else {
				delete(nextInputs, "layer_filter")
			}
		} else {
			delete(nextInputs, "layer_filter")
		}
		if len(st.TargetRef.ExcludeRoles) > 0 {
			nextInputs["exclude_roles"] = append([]string(nil), st.TargetRef.ExcludeRoles...)
		} else {
			delete(nextInputs, "exclude_roles")
		}
		patch := map[string]any{"inputs": nextInputs}
		if modeOut == "manual" {
			if st.SeedingInput.TargetWellCount > 0 {
				nextInputs["target_well_count"] = st.SeedingInput.TargetWellCount
			}
			patch["plate_ref"] = nil
			patch["container_ref"] = nil
		} else if st.TargetRef.ContainerID != "" {
			patch["plate_ref"] = st.TargetRef.ContainerID
		} else {
			patch["plate_ref"] = nil
		}
		synth := cloneStringAnyMap(data)
		if pr, ok := patch["plate_ref"].(string); ok {
			synth["plate_ref"] = pr
		} else {
			delete(synth, "plate_ref")
		}
		cached.sig = wave1SeedingDataSig(synth, nextInputs)
		v.emitModuleSelfEdit(moduleID, patch)
	}
	vizui.RenderCellSeedingContent(tok.Tokens, st, isMobileAsterdocViewport(v))
}

func (v *View) renderWave1RatioCalculator(tok theme.Tokens, moduleID, title string, data map[string]any, editable bool) {
	inMap := calcInputsMap(data)
	in, buildErr := buildWave1RatioInput(v.Doc, data)
	if buildErr != nil {
		// Preserve editable numeric inputs from data even when target plate has 0 wells or is unbound
		in = corescimath.RatioDilutionInput{
			RatioDenom:        numOrDefault(inMap["ratio_denom"], 10),
			VolumePerTargetUL: numOrDefault(inMap["volume_per_target_ul"], 100),
			TargetCount:       int(numOrDefault(inMap["target_well_count"], 0)),
			OveragePct:        numOrDefault(inMap["overage_pct"], 10),
			Mode:              "simple_dilution",
		}
	}
	stockLbl := firstNonEmpty(textValue(inMap, "stock_label"), "工作母液")
	dilLbl := firstNonEmpty(textValue(inMap, "diluent_label"), "稀释液")
	sig := wave1RatioDataSig(data, inMap)
	if v.vizRatioStates == nil {
		v.vizRatioStates = map[string]*cachedRatioState{}
	}
	plateID := firstNonEmpty(textValue(data, "plate_ref"), textValue(data, "container_ref"), textValue(inMap, "plate_ref"))
	scopeStr := firstNonEmpty(textValue(inMap, "target_scope"), string(coreasterdoc.ScopeAllOccupiedWells))
	srcMode := strings.ToLower(strings.TrimSpace(firstNonEmpty(textValue(inMap, "source_mode"), textValue(data, "source_mode"))))
	if srcMode == "" {
		if plateID == "" && in.TargetCount > 0 {
			srcMode = "manual"
		} else {
			srcMode = "bound"
		}
	}
	layerFilter := map[string]string{}
	if rawLF, ok := inMap["layer_filter"].(map[string]any); ok {
		for k, lv := range rawLF {
			ks := strings.TrimSpace(k)
			vs := strings.TrimSpace(fmt.Sprint(lv))
			if ks != "" && vs != "" && vs != "<nil>" {
				layerFilter[ks] = vs
			}
		}
	}
	if len(layerFilter) == 0 {
		layerFilter = nil
	}
	ref := coreasterdoc.OperationTargetRef{
		ContainerID:   plateID,
		OperationID:   firstNonEmpty(textValue(data, "operation_id"), textValue(inMap, "operation_id")),
		Scope:         coreasterdoc.OperationTargetScope(scopeStr),
		GroupIDs:      calcStringSlice(inMap["group_ids"]),
		ExplicitWells: calcStringSlice(inMap["explicit_wells"]),
		LayerFilter:   layerFilter,
		ExcludeRoles:  calcStringSlice(inMap["exclude_roles"]),
	}
	cached := v.vizRatioStates[moduleID]
	if cached == nil {
		st := vizui.NewRatioPrepBlockState(title, stockLbl, dilLbl, in)
		st.SourceMode = srcMode
		st.TargetRef = ref
		cached = &cachedRatioState{sig: sig, state: st}
		v.vizRatioStates[moduleID] = cached
	} else if cached.sig != sig {
		cached.state.SourceMode = srcMode
		cached.state.TargetRef = ref
		cached.state.SyncFromExternal(in)
		cached.sig = sig
	}
	st := cached.state
	st.ID = moduleID
	st.Title = title
	st.StockLabel = stockLbl
	st.DiluentLabel = dilLbl
	st.Embedded = true
	if mod := findModuleByID(v.Doc, moduleID); mod != nil {
		st.Density = ReadModuleDensityDirective(mod.Body)
	}
	containerOpts, groupOpts := v.docCalcBindingOptions()
	st.ContainerOptions = containerOpts
	st.GroupOptions = groupOpts
	opCtx := BuildDocPlateOperationContext(v.Doc)
	st.OpContext = &opCtx
	st.ResolveWells = v.docPlateWellResolver(data)

	st.ValidationErr = ""
	if buildErr != nil && (srcMode != "manual" && (plateID != "" || ref.OperationID != "") ||
		strings.Contains(buildErr.Error(), "稀释比例") || strings.Contains(buildErr.Error(), "单孔") || strings.Contains(buildErr.Error(), "余量")) {
		st.ValidationErr = buildErr.Error()
	}
	st.ReadOnly = v.ReadOnly || (!editable && !v.LabMode)
	st.OnChange = func() {
		nextInputs := cloneStringAnyMap(inMap)
		nextInputs["ratio_denom"] = st.Input.RatioDenom
		nextInputs["volume_per_target_ul"] = st.Input.VolumePerTargetUL
		nextInputs["overage_pct"] = st.Input.OveragePct
		if st.Input.MinPipetteWarnUL > 0 {
			nextInputs["min_pipette_warn_ul"] = st.Input.MinPipetteWarnUL
		}
		if strings.TrimSpace(st.StockLabel) != "" {
			nextInputs["stock_label"] = st.StockLabel
		}
		if strings.TrimSpace(st.DiluentLabel) != "" {
			nextInputs["diluent_label"] = st.DiluentLabel
		}
		modeOut := st.SourceMode
		if modeOut == "" {
			modeOut = "bound"
		}
		nextInputs["source_mode"] = modeOut
		if st.TargetRef.Scope != "" {
			nextInputs["target_scope"] = string(st.TargetRef.Scope)
		}
		if len(st.TargetRef.GroupIDs) > 0 {
			nextInputs["group_ids"] = append([]string(nil), st.TargetRef.GroupIDs...)
		} else {
			delete(nextInputs, "group_ids")
		}
		if len(st.TargetRef.ExplicitWells) > 0 {
			nextInputs["explicit_wells"] = append([]string(nil), st.TargetRef.ExplicitWells...)
		} else {
			delete(nextInputs, "explicit_wells")
		}
		if st.TargetRef.OperationID != "" {
			nextInputs["operation_id"] = st.TargetRef.OperationID
		}
		if len(st.TargetRef.LayerFilter) > 0 {
			lfOut := map[string]any{}
			for k, lv := range st.TargetRef.LayerFilter {
				if strings.TrimSpace(k) != "" && strings.TrimSpace(lv) != "" {
					lfOut[k] = lv
				}
			}
			if len(lfOut) > 0 {
				nextInputs["layer_filter"] = lfOut
			} else {
				delete(nextInputs, "layer_filter")
			}
		} else {
			delete(nextInputs, "layer_filter")
		}
		if len(st.TargetRef.ExcludeRoles) > 0 {
			nextInputs["exclude_roles"] = append([]string(nil), st.TargetRef.ExcludeRoles...)
		} else {
			delete(nextInputs, "exclude_roles")
		}
		patch := map[string]any{"inputs": nextInputs}
		if modeOut == "manual" {
			if st.Input.TargetCount > 0 {
				nextInputs["target_well_count"] = st.Input.TargetCount
			}
			patch["plate_ref"] = nil
			patch["container_ref"] = nil
		} else if st.TargetRef.ContainerID != "" {
			patch["plate_ref"] = st.TargetRef.ContainerID
		} else {
			patch["plate_ref"] = nil
		}
		synth := cloneStringAnyMap(data)
		if pr, ok := patch["plate_ref"].(string); ok {
			synth["plate_ref"] = pr
		} else {
			delete(synth, "plate_ref")
		}
		cached.sig = wave1RatioDataSig(synth, nextInputs)
		v.emitModuleSelfEdit(moduleID, patch)
	}
	vizui.RenderRatioPrepContent(tok.Tokens, st, isMobileAsterdocViewport(v))
}

// renderMastermixVisualEditor renders visual container binding (plate_ref), excess ratio selector,
// component list editing (+ 添加组分), and authoritative CalcResult outputs without hand-editing YAML.
func (v *View) renderMastermixVisualEditor(
	tok theme.Tokens,
	moduleID string,
	data map[string]any,
	res CalcResult,
	docGraph *SciGraph,
	editable bool,
) {
	curPref := firstNonEmpty(textValue(data, "plate_ref"), textValue(data, "container_ref"))
	excessVal, _ := numericValue(data["excess_ratio"])
	comps := mapSlice(data["components"])

	var containers []SciContainer
	if docGraph != nil {
		containers = docGraph.Containers
	}
	prefLabel := "未绑定容器（按样本数）"
	for _, cs := range containers {
		if cs.ID == curPref {
			prefLabel = cs.Title
			break
		}
	}

	ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
		if curPref != "" {
			arcTargetSig := ui.NewSignal(moduleID)
			interact.ArcConnect(
				tok.Tokens,
				arcTargetSig,
				interact.WithArcLabel("容器溯源 "+prefLabel),
				interact.WithArcSource(prefLabel, 6, 10),
				interact.WithArcCanvas(40, 20),
				interact.WithArcTargets([]interact.ArcTarget{
					{ID: moduleID, Label: "配液计算", X: 34, Y: 10, Valid: true},
				}),
				interact.WithArcLocked(true),
				interact.WithArcController(v.ensureInteractController()),
			)
		}
		ui.Text("关联容器").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
		if editable {
			prefSig := ui.NewSignal(curPref)
			ui.Watch(prefSig.Get, func(cur, _ string) {
				if cur != curPref {
					patch := map[string]any{"plate_ref": cur}
					for _, cs := range containers {
						if cs.ID == cur && cs.TotalWells > 0 {
							patch["sample_count"] = cs.TotalWells
							break
						}
					}
					v.emitAnyModuleEdit(moduleID, patch)
					v.invalidate()
				}
			})
			pSel := ui.SelectBase(prefSig)
			pSel.Trigger.Key("calc-pref:" + moduleID)
			StyleSelectQuiet(tok, pSel)
			pSel.Trigger.Children(func() {
				ui.Text(func() string {
					cur := prefSig.Get()
					for _, cs := range containers {
						if cs.ID == cur {
							return cs.Title
						}
					}
					return "未绑定容器（按样本数）"
				}).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text), mygostyle.SingleLine(true))
				renderSelectChevron(tok, pSel)
			})
			pSel.Popup(func(panel ui.Element) {
				StyleSelectPopupPanel(tok, panel)
				curPrefVal := prefSig.Peek()
				noneItem := pSel.Item("")
				StyleSelectOptionItem(tok, noneItem, curPrefVal == "")
				noneItem.Children(func() {
					ui.Text("未绑定容器（按样本数）").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
				})
				for _, cs := range containers {
					cs := cs
					item := pSel.Item(cs.ID)
					StyleSelectOptionItem(tok, item, curPrefVal == cs.ID)
					item.Children(func() {
						ui.Text(fmt.Sprintf("%s (%d 孔/位)", cs.Title, cs.TotalWells)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text), mygostyle.FontFeatures("tnum"))
					})
				}
			})
		} else {
			ui.Text(prefLabel).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Text))
		}

		ui.Spacer()
		ui.Text("余量").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
		for _, opt := range []struct {
			ratio float64
			label string
		}{
			{0, "0%"},
			{0.1, "10%"},
			{0.2, "20%"},
		} {
			opt := opt
			active := mathAbs(excessVal-opt.ratio) < 0.01
			if editable {
				variant := components.ButtonGhost
				if active {
					variant = components.ButtonSecondary
				}
				btn := components.Button(opt.label, variant)
				btn.Key(fmt.Sprintf("calc-ex:%s:%s", moduleID, opt.label))
				btn.OnClick(func() {
					v.emitAnyModuleEdit(moduleID, map[string]any{"excess_ratio": opt.ratio})
					v.invalidate()
				})
			} else if active {
				ui.Text(opt.label).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Text), mygostyle.FontFeatures("tnum"))
			}
		}
	})

	cloneComps := func() []map[string]any {
		out := make([]map[string]any, len(comps))
		for i, cMap := range comps {
			cp := make(map[string]any, len(cMap))
			for k, val := range cMap {
				cp[k] = val
			}
			out[i] = cp
		}
		return out
	}

	ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(1), mygostyle.Background(tok.BorderSubtle))
		for idx, cm := range comps {
			idx, cm := idx, cm
			cName := textValue(cm, "name")
			vVal, vUnit, vErr := quantityParts(cm["volume_per_unit"])
			if vErr != nil {
				vVal, _ = numericValue(cm["volume"])
				vUnit = textValue(cm, "unit")
			}
			if vUnit == "" {
				vUnit = "uL"
			}
			valStr := formatNumber(vVal)
			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8)), mygostyle.Padding(float32(tok.Spacing4), 0)).Children(func() {
				if editable {
					nBuf := v.ensureWidgetDraft(fmt.Sprintf("calc_cname:%s:%d:%s", moduleID, idx, cName), cName)
					ui.Box().Style(mygostyle.Grow(1), mygostyle.MinWidth(0)).Children(func() {
						tb := BorderlessTextInput(tok, nBuf, float32(tok.TextData), false, "组分名称")
						v.bindDraftInput(tb, nBuf, cName, func(nextName string) {
							if nextName == "" {
								return
							}
							next := cloneComps()
							next[idx]["name"] = nextName
							v.emitAnyModuleEdit(moduleID, map[string]any{"components": next})
							v.invalidate()
						})
					})
					vBuf := v.ensureWidgetDraft(fmt.Sprintf("calc_cvol:%s:%d:%s", moduleID, idx, valStr), valStr)
					ui.Box().Style(mygostyle.Width(float32(tok.Spacing48) * 1.4)).Children(func() {
						vb := BorderlessTextInput(tok, vBuf, float32(tok.TextData), false, "单份量")
						vb.Style(mygostyle.FontFeatures("tnum"))
						v.bindDraftInput(vb, vBuf, valStr, func(nextTxt string) {
							if parsed, err := strconv.ParseFloat(nextTxt, 64); err == nil && parsed > 0 {
								next := cloneComps()
								next[idx]["volume_per_unit"] = map[string]any{"value": parsed, "unit": vUnit}
								v.emitAnyModuleEdit(moduleID, map[string]any{"components": next})
								v.invalidate()
							}
						})
					})
					ui.Text(DisplayUnit(vUnit)+"/孔").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted), mygostyle.NoShrink(true))
					if len(comps) > 1 {
						compactIconButton(lucide.Trash(), "删除组分", components.ButtonGhost).OnClick(func() {
							next := cloneComps()
							next = append(next[:idx], next[idx+1:]...)
							v.emitAnyModuleEdit(moduleID, map[string]any{"components": next})
							v.invalidate()
						})
					}
				} else {
					ui.Text(cName).Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.TextColor(tok.Text), mygostyle.Grow(1), mygostyle.MinWidth(0))
					ui.Text(fmt.Sprintf("%s %s/孔", valStr, DisplayUnit(vUnit))).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted), mygostyle.FontFeatures("tnum"))
				}
			})
		}
		if editable {
			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Justify(mygostyle.Start)).Children(func() {
				addCompBtn := components.Button("+ 添加组分", components.ButtonGhost)
				addCompBtn.Key("calc-add-comp:" + moduleID)
				addCompBtn.OnClick(func() {
					next := cloneComps()
					next = append(next, map[string]any{
						"name":            fmt.Sprintf("组分 %d", len(next)+1),
						"volume_per_unit": map[string]any{"value": 5.0, "unit": "uL"},
						"role":            "reagent",
					})
					v.emitAnyModuleEdit(moduleID, map[string]any{"components": next})
					v.invalidate()
				})
			})
		}
		ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(1), mygostyle.Background(tok.BorderStrong))
	})

	if res.Err != nil {
		ui.Text(friendlyCalcError(res.Err)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Warning))
		return
	}
	renderCalcMixRatioBar(tok, res.Rows, excessVal, "group_mastermix")
	for _, r := range res.Rows {
		r := r
		ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing4), 0), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text(r.Label).Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.TextColor(tok.Text), mygostyle.Grow(1), mygostyle.MinWidth(0))
			if r.Note != "" {
				ui.Text(r.Note).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
			}
			renderSciNumber(tok, r.Amount, r.Unit, float32(tok.TextData), tok.Accent, true)
		})
	}
}

func mathAbs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// renderChecklistProgressIndicator renders a quiet monochrome check when complete
// (Decision 2.A) or a compact Things-style pie ProgressRing otherwise.
func renderChecklistProgressIndicator(tok theme.Tokens, doneCount, total int) {
	if total <= 0 {
		return
	}
	if doneCount >= total {
		geo.StatusGlyph(tok.Tokens, geo.StatusDone, geo.WithStatusSize(14), geo.WithStatusLabel("检查项已完成"))
		return
	}
	geo.ProgressRing(tok.Tokens, float32(doneCount)/float32(total), geo.WithProgressSize(14), geo.WithProgressLabel("检查项进度"))
}

// calcMixVolumeUL converts common liquid volume units to uL purely for RatioBar display proportions.
func calcMixVolumeUL(amount float64, unit string) (float64, bool) {
	if amount <= 0 {
		return 0, false
	}
	u := strings.ToLower(strings.TrimSpace(unit))
	switch u {
	case "nl":
		return amount * 0.001, true
	case "ul", "µl", "μl":
		return amount, true
	case "ml":
		return amount * 1000, true
	case "l":
		return amount * 1e6, true
	default:
		return 0, false
	}
}

// renderCalcMixRatioBar embeds a compact inline geo.RatioBar summarizing stock vs diluent
// proportions (+ dashed overfill cap when excessRatio > 0) alongside tabular volumes.
func renderCalcMixRatioBar(tok theme.Tokens, rows []CalcRow, excessRatio float64, mode string) {
	type volItem struct {
		label string
		ul    float64
	}
	var items []volItem
	totalUL := 0.0
	for _, r := range rows {
		lbl := strings.TrimSpace(r.Label)
		if strings.Contains(lbl, "总体积") || strings.Contains(lbl, "V2") || strings.Contains(lbl, "体系 (") {
			continue
		}
		if ul, ok := calcMixVolumeUL(r.Amount, r.Unit); ok && ul > 0 {
			items = append(items, volItem{label: lbl, ul: ul})
			totalUL += ul
		}
	}
	if len(items) < 2 || totalUL <= 0 {
		return
	}
	palette := []mygostyle.Color{
		tok.Accent,
		tok.InfoText.Alpha(0.65),
		tok.TextMuted.Alpha(0.55),
		tok.BorderStrong,
	}
	segs := make([]geo.RatioSegment, 0, len(items))
	for i, it := range items {
		col := palette[i%len(palette)]
		if mode == "dilution" {
			if strings.Contains(it.label, "母液") || strings.Contains(strings.ToLower(it.label), "stock") {
				col = tok.Accent
			} else {
				col = tok.InfoText.Alpha(0.55)
			}
		}
		segs = append(segs, geo.RatioSegment{
			Fraction: float32(it.ul / totalUL),
			Color:    col,
			Label:    it.label,
		})
	}
	opts := []geo.RatioOption{
		geo.WithRatioHeight(6),
		geo.WithRatioLabel("配液比例条"),
	}
	if excessRatio > 0 {
		opts = append(opts, geo.WithOverfill(float32(excessRatio)))
	}
	ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8)), mygostyle.Padding(float32(tok.Spacing4), 0)).Children(func() {
		ui.Box().Style(mygostyle.Grow(1), mygostyle.MinWidth(0)).Children(func() {
			geo.RatioBar(tok.Tokens, segs, opts...)
		})
		if excessRatio > 0 {
			ui.Textf("+%d%% 余量", int(excessRatio*100+0.5)).Style(
				mygostyle.FontSize(float32(tok.TextMeta)),
				mygostyle.TextColor(tok.TextMuted),
				mygostyle.FontFeatures("tnum"),
				mygostyle.SingleLine(true),
				mygostyle.NoShrink(true),
			)
		}
	})
}

// stripRawTaskListPrefix removes accidental leading raw markdown checkbox syntax
// (e.g. "- [ ] ", "- [x] ", "* [ ] ") from checklist item labels so users always see
// an interactive native checkbox rather than duplicate literal brackets.
func stripRawTaskListPrefix(raw string) string {
	s := strings.TrimSpace(raw)
	if m := reMDTask.FindStringIndex(s); m != nil {
		return strings.TrimSpace(s[m[1]:])
	}
	return raw
}

// nextUniqueChecklistID returns a monotonically increasing "chk-<N>" ID that
// never collides with any existing item ID in items even after deletions.
func nextUniqueChecklistID(items []map[string]any) string {
	used := make(map[string]bool, len(items))
	maxN := 0
	for _, it := range items {
		id := strings.TrimSpace(textValue(it, "id"))
		if id == "" {
			continue
		}
		used[id] = true
		if strings.HasPrefix(id, "chk-") {
			if n, err := strconv.Atoi(strings.TrimPrefix(id, "chk-")); err == nil && n > maxN {
				maxN = n
			}
		}
	}
	cand := maxN + 1
	if cand < len(items)+1 {
		cand = len(items) + 1
	}
	for {
		id := fmt.Sprintf("chk-%d", cand)
		if !used[id] {
			return id
		}
		cand++
	}
}
