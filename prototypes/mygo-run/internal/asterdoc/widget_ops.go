package asterdoc

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"

	"asterlab-mygo-prototype/internal/theme"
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

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if v.UnifiedLive {
		interactiveLive := !v.ReadOnly && (v.Mode == ModeDesign || v.Mode == ModeProtocol || v.Mode == ModeRun)
		hasRequired := false
		for _, it := range items {
			r1, _ := it["required"].(bool)
			r2, _ := it["blocking"].(bool)
			if r1 || r2 {
				hasRequired = true
				break
			}
		}
		stripeCol := tok.Accent.Alpha(0.55)
		calloutBg := tok.Elevated.Alpha(0.55)
		calloutBd := tok.Border.Alpha(0.65)
		if hasRequired {
			stripeCol = tok.Warning.Alpha(0.75)
			calloutBg = tok.Warning.Alpha(0.05)
			calloutBd = tok.Warning.Alpha(0.28)
		}
		// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(calloutBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(calloutBd) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Key("live-chk-callout:"+moduleID).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(calloutBg), mygostyle.BorderWidth(1), mygostyle.BorderColor(calloutBd), mygostyle.Overflow(mygostyle.Clip), mygostyle.Align(mygostyle.Stretch)).Children(func() {
			// TODO(mygo 1.0): .Background(stripeCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(mygostyle.Width(3), mygostyle.Height(mygostyle.Fill), mygostyle.Background(stripeCol), mygostyle.NoShrink(true))
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
				if title != "" && title != "操作检查清单" {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
						ico := lucide.ListChecks()
						icoCol := tok.Accent
						if hasRequired {
							ico = lucide.ShieldCheck()
							icoCol = tok.Warning
						}
						// TODO(mygo 1.0): .TextColor(icoCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(ico).Size(float32(tok.Spacing12)+1, float32(tok.Spacing12)+1).Style(mygostyle.TextColor(icoCol))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(title).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Text))
					})
				}
				for idx, it := range items {
					idx, it := idx, it
					cid := firstNonEmpty(textValue(it, "id"), fmt.Sprintf("chk-%d", idx+1))
					label := textValue(it, "label")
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
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.75) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
						row := ui.Row().Key(fmt.Sprintf("live-chk:%s:%d:%s", moduleID, idx, cid)).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing4)*0.75, float32(tok.Spacing4)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).
							Transition(theme.AccordionTransition())
						if v.MobileCompact {
							// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
							row.MinHeight(float32(tok.Spacing48)).Padding(float32(tok.Spacing8), float32(tok.Spacing8)).
								Label("检查项：" + label)
						}
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						rowHover := row.Hovered()
						targetRowBg := mygostyle.Transparent
						if isLabSwipe {
							targetRowBg = tok.Surface
						}
						if v.isSwipeFlashActive(flashKey) {
							targetRowBg = tok.SuccessBg
						} else if rowHover {
							targetRowBg = tok.Surface.Alpha(0.7)
						}
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
						row.Background(row.AnimateColor("chk-rbg", targetRowBg, theme.MotionMicroFade))
						targetTxtCol := tok.Text
						if *chkPtr {
							targetTxtCol = tok.TextMuted
						}
						animTxtCol := row.AnimateColor("chk-fg", targetTxtCol, theme.MotionMicroFade)
						row.Children(func() {
							if interactiveLive {
								if components.Checkbox(chkPtr, "").Changed() {
									v.applyChecklistItemState(moduleID, items, idx, cid, *chkPtr)
								}
							} else {
								mark := "☐"
								if *chkPtr {
									mark = "☑"
								}
								// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(mark).Style(mygostyle.FontSize(float32(tok.TextBody)), mygostyle.TextColor(tok.TextMuted))
							}

							if editableDesign {
								lblDraft := v.ensureWidgetDraft("chk_lbl:"+moduleID+":"+cid, label)
								ui.Box().Style(mygostyle.Grow(1), mygostyle.MinWidth(0)).Children(func() {
									// TODO(mygo 1.0): .TextColor(animTxtCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ti := BorderlessTextInput(tok, lblDraft, float32(tok.TextBody), false, "输入检查项内容，按 Enter 新增下一项…").
										Style(mygostyle.TextColor(animTxtCol))
									ti.OnTextKey(func(k ui.TextKey) bool {
										if k.Key == ui.KeyBackspace && strings.TrimSpace(k.Text()) == "" && len(items) > 1 {
											next := removeSliceIndex(items, idx)
											v.emitAnyModuleEdit(moduleID, map[string]any{"items": next})
											return true
										}
										return false
									})
									// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
									if ti.Submitted() {
										next := cloneRowsSlice(items)
										if idx < len(next) {
											next[idx]["label"] = strings.TrimSpace(*lblDraft)
										}
										newItem := map[string]any{
											"id":    fmt.Sprintf("chk-%d", len(next)+1),
											"label": "",
											"done":  false,
										}
										if idx+1 <= len(next) {
											tail := append([]map[string]any{newItem}, next[idx+1:]...)
											next = append(next[:idx+1], tail...)
										} else {
											next = append(next, newItem)
										}
										v.emitAnyModuleEdit(moduleID, map[string]any{"items": next})
									} else if !ti.Focused() && strings.TrimSpace(*lblDraft) != strings.TrimSpace(label) {
										next := cloneRowsSlice(items)
										if idx < len(next) {
											next[idx]["label"] = strings.TrimSpace(*lblDraft)
											v.emitAnyModuleEdit(moduleID, map[string]any{"items": next})
										}
									}
								})
							} else {
								ui.Box().Style(mygostyle.Grow(1), mygostyle.MinWidth(0)).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(animTxtCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(label).Style(mygostyle.FontSize(float32(tok.TextBody)), mygostyle.TextColor(animTxtCol))
								})
							}

							if req {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("必检").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Warning), mygostyle.NoShrink(true))
							}
							if editableDesign {
								actOp := float32(0)
								if rowHover || v.MobileCompact {
									actOp = 1
								}
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								actWrap := ui.Row().Key("chk-acts:"+moduleID+":"+cid).Style(mygostyle.NoShrink(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4)))
								// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
								// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
								actWrap.Style(ui.LiveOpacity(actWrap.AnimateTo("caop", actOp, theme.MotionMicroFade))).Children(func() {
									reqTip := map[bool]string{true: "取消必检", false: "设为必检"}[req]
									if components.IconButton(lucide.ShieldCheck(), reqTip, components.IconButtonCompact).Clicked() {
										next := cloneRowsSlice(items)
										if idx < len(next) {
											next[idx]["required"] = !req
											next[idx]["blocking"] = !req
											v.emitAnyModuleEdit(moduleID, map[string]any{"items": next})
										}
									}
									if len(items) > 1 {
										if components.IconButton(lucide.X(), "删除检查项", components.IconButtonCompact).Clicked() {
											next := removeSliceIndex(items, idx)
											v.emitAnyModuleEdit(moduleID, map[string]any{"items": next})
										}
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
						// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
						mobile.SwipeRow(c.Key(swipeKey), v.ensureSwipeState(swipeKey), mobile.SwipeOptions{
							Leading: []mobile.SwipeAction{{
								Label: doneLbl,
								Color: &tok.Success,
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
								Color: &tok.Accent,
								OnTap: func() {
									v.ToggleStepTimerForStep(v.StepID)
									mygo.Haptics.Medium()
								},
							}},
						}, renderRowContent)
					} else {
						renderRowContent()
					}
				}
				if editableDesign {
					ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Justify(mygostyle.Start)).Children(func() {
						if components.Button("+ 添加检查项", components.ButtonGhost).Clicked() {
							next := cloneRowsSlice(items)
							next = append(next, map[string]any{
								"id":    fmt.Sprintf("chk-%d", len(next)+1),
								"label": "新检查项",
								"done":  false,
							})
							v.emitAnyModuleEdit(moduleID, map[string]any{"items": next})
						}
					})
				}
			})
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
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for idx, it := range items {
				idx := idx
				cid := textValue(it, "id")
				label := textValue(it, "label")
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
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(rowBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					chkRow := ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing8), float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(rowBg), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Border), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8)))
					if v.MobileCompact {
						// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
						chkRow.MinHeight(float32(tok.Spacing48))
					}
					chkRow.Children(func() {
						if interactiveRun && skipReason == "" {
							if components.Checkbox(chkPtr, label).Changed() {
								v.applyChecklistItemState(moduleID, items, idx, cid, *chkPtr)
							}
						} else {
							mark := "○ "
							if *chkPtr {
								mark = "✓ "
							}
							// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(mark+label).Style(mygostyle.FontSize(float32(tok.TextBody)), mygostyle.TextColor(tok.Text))
						}
						ui.Spacer()
						if required {
							components.Badge("必检", components.BadgeOptions{Tone: components.BadgeWarning})
						}
						if skipReason != "" {
							components.Badge("已豁免 · "+skipReason, components.BadgeOptions{Tone: components.BadgeAccent})
						} else if allowSkip && interactiveRun && !*chkPtr {
							btnLabel := "按规则跳过"
							if skipRule != "" {
								btnLabel = "按规则跳过（" + skipRule + "）"
							}
							if components.Button(btnLabel, components.ButtonOutline).Clicked() && v.OnRuleSkip != nil {
								v.OnRuleSkip(v.StepID, cid, firstNonEmpty(skipRule, "rule_skip"))
							}
						} else if allowSkip && !interactiveRun {
							components.Badge(firstNonEmpty(skipRule, "可规则豁免"))
						}
						if editableDesign && len(items) > 1 {
							if components.IconButton(lucide.Trash(), "删除检查项", components.IconButtonCompact).Clicked() {
								next := removeSliceIndex(items, idx)
								v.emitAnyModuleEdit(moduleID, map[string]any{"items": next})
							}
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
					mobile.SwipeRow(c.Key(swipeKey), v.ensureSwipeState(swipeKey), mobile.SwipeOptions{
						Leading: []mobile.SwipeAction{{
							Label: doneLbl,
							Color: &tok.Success,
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
							Color: &tok.Accent,
							OnTap: func() {
								v.ToggleStepTimerForStep(v.StepID)
								mygo.Haptics.Medium()
							},
						}},
					}, renderLegacyRow)
				} else {
					renderLegacyRow()
				}
			}

			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if editableDesign {
				newLabel := v.ensureWidgetDraft("chk:"+moduleID+":new", "")
				reqBool := v.ensureWidgetBool("chk:" + moduleID + ":req")
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(float32(tok.Spacing8)), mygostyle.Align(mygostyle.Center)).Children(func() {
					ui.Box().Style(mygostyle.Width(mygostyle.Fill)).Children(func() {
						components.TextBox(newLabel, components.TextBoxOptions{}).Placeholder("新增检查项描述…")
					})
					components.Checkbox(reqBool, "必检")
					if components.Button("添加项", components.ButtonSecondary).Clicked() && strings.TrimSpace(*newLabel) != "" {
						next := append([]map[string]any{}, items...)
						next = append(next, map[string]any{
							"id":       fmt.Sprintf("chk-%s-%d", sanitizeIDFrag(*newLabel), len(items)+1),
							"label":    strings.TrimSpace(*newLabel),
							"required": *reqBool,
						})
						v.emitAnyModuleEdit(moduleID, map[string]any{"items": next})
						*newLabel = ""
					}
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
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if editableDesign {
				modeDraft := v.ensureWidgetDraft("calc_mode:"+moduleID, mode)
				if *modeDraft != mode && mode != "" {
					*modeDraft = mode
				}
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("计算模式").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
					mSel := components.Select(modeDraft)
					mSel.Trigger.Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(calcModeLabel(*modeDraft)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text))
					})
					mSel.Popup(func(panel ui.Element) {
						for _, opt := range []string{"dilution", "serial_dilution", "group_mastermix", "sample_normalize", "formula"} {
							opt := opt
							mSel.Item(opt).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(calcModeLabel(opt)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text))
							})
						}
					})
					if mSel.Trigger.Changed() && *modeDraft != "" && *modeDraft != mode {
						v.emitAnyModuleEdit(moduleID, map[string]any{"mode": *modeDraft})
					}
					ui.Spacer()
					if components.Button("保存计算设定", components.ButtonSecondary).Clicked() {
						props := map[string]any{"mode": *modeDraft}
						switch *modeDraft {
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
					}
				})
			}

			// Interactive scratchpad inputs row
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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

			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(res.UsedActuals) > 0 {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
					components.Badge("已按实测值换算 · "+strings.Join(res.UsedActuals, ", "), components.BadgeOptions{Tone: components.BadgeSuccess})
				})
			}

			if res.Err != nil {
				v.moduleError(res.Err)
				return
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if res.Summary != "" {
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.AccentSoftBg)).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(res.Summary).Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Accent), mygostyle.FontFeatures("tnum"))
				})
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(res.Rows) > 0 {
				if isMobileAsterdocViewport(v) {
					// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Radius(float32(tok.PanelRadius)), mygostyle.Background(tok.Surface), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Border), mygostyle.Overflow(mygostyle.Clip)).Children(func() {
						for rIdx, row := range res.Rows {
							if rIdx > 0 {
								// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(1), mygostyle.Background(tok.BorderSubtle))
							}
							amtStr := formatNumber(row.Amount)
							if row.Unit != "" {
								amtStr += " " + row.Unit
							}
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(row.Label).Style(mygostyle.FontSize(float32(tok.TextBody)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Text), mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
									// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(amtStr).Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Accent), mygostyle.FontFeatures("tnum"), mygostyle.NoShrink(true), mygostyle.SingleLine(true))
								})
								if strings.TrimSpace(row.Note) != "" {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
					components.Table(nil, calcCols, func() {
						for rIdx, row := range res.Rows {
							rIdx, row := rIdx, row
							amtStr := formatNumber(row.Amount)
							if row.Unit != "" {
								amtStr += " " + row.Unit
							}
							components.TableRow(rIdx, row.Label, false, func(col int) {
								switch col {
								case 0:
									// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(row.Label).Style(mygostyle.FontSize(float32(tok.TextBody)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Text))
								case 1:
									// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(amtStr).Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Text), mygostyle.FontFeatures("tnum"))
								case 2:
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(firstNonEmpty(row.Note, "—")).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
								}
							})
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
func (v *View) syncDraftInput(draftKey, orig string, tb ui.Element, buf *string) (string, bool) {
	focPtr := v.ensureWidgetBool("foc:" + draftKey)
	wasFocused := *focPtr
	focusedNow := tb.Focused()
	*focPtr = focusedNow

	if tb.Submitted() || (wasFocused && !focusedNow) {
		val := strings.TrimSpace(*buf)
		if val != strings.TrimSpace(orig) {
			return val, true
		}
		return "", false
	}
	if !focusedNow && *buf != orig {
		*buf = orig
	}
	return "", false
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
			// TODO(mygo 1.0): .Height(calcPillH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.Border.Alpha(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			tplBtn := ui.ButtonBase().Key("calc-tpl-menu:"+moduleID).
				Style(mygostyle.Height(calcPillH), mygostyle.Padding(0, float32(tok.Spacing8)), mygostyle.Align(mygostyle.Center), mygostyle.AlignSelf(mygostyle.Center), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Border.Alpha(0.75))).
				Label("切换计算场景")
			targetBg := tok.Elevated
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if tplBtn.Hovered() {
				targetBg = tok.Text.Alpha(0.06)
			}
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
			tplBtn.Background(tplBtn.AnimateColor("ctpl-bg", targetBg, theme.MotionSnappy))
			tplBtn.Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("计算场景").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.TextMuted), mygostyle.SingleLine(true))
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(lucide.ChevronDown()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(mygostyle.TextColor(tok.TextMuted))
				})
			})
			components.MenuButton(tplBtn, func(m *components.Menu) {
				scenarios := []struct {
					id    string
					label string
				}{
					{"dilution", "溶液稀释（C₁V₁ = C₂V₂）"},
					{"weighing", "固体称量配母液（m = C·V·MW）"},
					{"serial_dilution", "倍比梯度稀释（离心管 / 96 孔板）"},
					{"mastermix", "孔板铺板 / Master Mix 预混液"},
				}
				for _, sc := range scenarios {
					if m.Item(sc.label).Chosen() {
						if sc.id == "serial_dilution" {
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
						} else {
							applyCalcPreset(sc.id)
						}
					}
				}
				m.Separator()
				customLbl := "自定义 LaTeX 公式"
				if *customOpen {
					customLbl = "收起自定义公式编辑"
				}
				if m.Item(customLbl).Chosen() {
					*customOpen = !*customOpen
					if len(formulaIdxs) == 0 {
						applyCalcPreset("custom")
					}
				}
			})
		}
	}, func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(float32(tok.Spacing12))).Children(func() {
			// UI-04 & UI-05: Horizontal 1.5 mL microcentrifuge tube schematic with transfer arrows
			// and native scientific notation for serial_dilution mode!
			if mode == "serial_dilution" && len(rows) == 0 {
				v.renderSerialDilutionTubeSchematic(tok, moduleID, data, res)
				return
			}

			// Fallback for other legacy non-row modes (dilution / group_mastermix / sample_normalize)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(rows) == 0 {
				if res.Err != nil {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(friendlyCalcError(res.Err)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Warning))
				}
				for _, r := range res.Rows {
					r := r
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Elevated), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing4), 0), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing12))).Children(func() {
				if activeRowIdx >= 0 {
					rm := rows[activeRowIdx]
					rkey := firstNonEmpty(textValue(rm, "key"), "y")
					runit := textValue(rm, "unit")
					formulaStr := strings.TrimSpace(textValue(rm, "formula"))

					// Layer 1: Frameless Output Summary + Copy/Edit icons
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Start), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Wrap(true), mygostyle.Align(mygostyle.End), mygostyle.Gap(float32(tok.Spacing16))).Children(func() {
							singleOutput := len(formulaIdxs) == 1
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
								// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								tile := ui.ButtonBase().Key(fmt.Sprintf("calc-ftab:%s:%d", moduleID, fPos)).
									Style(mygostyle.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(mygostyle.Transparent)).
									Label("查看公式：" + fLbl)
								// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
								if tile.Hovered() {
									// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
									tile.Background(tok.GhostHover)
								}
								valFont := float32(tok.TextData)
								if singleOutput || isSel {
									valFont = float32(tok.TextSection)
								}
								tile.Children(func() {
									// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Column().Style(mygostyle.Gap(float32(tok.Spacing4) * 0.5)).Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(fLbl).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
										// TODO(mygo 1.0): .FontSize(valFont) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(vTxt).Style(mygostyle.FontSize(valFont), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Text), mygostyle.FontFeatures("tnum"), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
										if !singleOutput {
											barCol := mygostyle.Transparent
											if isSel {
												barCol = tok.Accent
											}
											// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(2), mygostyle.Radius(float32(tok.PillRadius)), mygostyle.Background(barCol))
										}
									})
								})
								// TODO(mygo 1.0): this handler changes *activeFormulaIdxStr, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
								tile.OnClick(func() {
									*activeFormulaIdxStr = strconv.Itoa(fPos)
								})
							}
						})
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(mygostyle.NoShrink(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
							if formulaStr != "" {
								copyBtn := components.IconButton(lucide.Copy(), "复制公式", components.IconButtonPlain)
								theme.ApplyTactilePress(copyBtn)
								components.Tooltip(copyBtn, "复制公式")
								if copyBtn.Clicked() {
									// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
									c.Services().WriteClipboard(formulaStr)
								}
							}
							if editableDesign {
								edTip := "编辑公式"
								if *customOpen {
									edTip = "收起公式编辑栏"
								}
								toggleBtn := components.IconButton(lucide.Pencil(), edTip, components.IconButtonPlain)
								theme.ApplyTactilePress(toggleBtn)
								if *customOpen {
									toggleBtn.Background(tok.AccentSoftBg)
								}
								components.Tooltip(toggleBtn, edTip)
								if toggleBtn.Clicked() {
									*customOpen = !*customOpen
								}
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
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Justify(mygostyle.Center), mygostyle.Align(mygostyle.Center), mygostyle.Wrap(true), mygostyle.Padding(float32(tok.Spacing4), 0), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
						// LHS symbol (e.g. V₁)
						lhsNode := makeIdentNode(rkey)
						RenderMathNode(tok, lhsNode, float32(tok.TextSection)+2, tok.Text)
						// TODO(mygo 1.0): .FontSize(float32(tok.TextSection) + 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("=").Style(mygostyle.FontSize(float32(tok.TextSection)+2), mygostyle.TextColor(tok.TextMuted), mygostyle.SingleLine(true))
						// 2D Rendered LaTeX Math AST (clickable in Design mode to toggle editor!)
						render2D := func() {
							if ast, parseErr := CachedLatexAST(formulaStr); parseErr == nil {
								RenderMathNode(tok, ast, float32(tok.TextSection)+2, tok.Text)
							} else {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(formulaStr).Style(mygostyle.Font("monospace"), mygostyle.FontSize(float32(tok.TextBody)), mygostyle.TextColor(tok.TextMuted))
							}
						}
						if editableDesign {
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							eqBtn := ui.ButtonBase().Key("calc-2d-edit:"+moduleID).
								Style(mygostyle.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius))).Label("点击编辑公式")
							// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
							if eqBtn.Hovered() {
								// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
								eqBtn.Background(tok.AccentSoftBg.Alpha(0.55))
							}
							eqBtn.Children(render2D)
							components.Tooltip(eqBtn, "点击展开/收起公式编辑栏")
							// TODO(mygo 1.0): this handler changes *customOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
							eqBtn.OnClick(func() {
								*customOpen = !*customOpen
							})
						} else {
							render2D()
						}
						// TODO(mygo 1.0): .FontSize(float32(tok.TextSection) + 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("=").Style(mygostyle.FontSize(float32(tok.TextSection)+2), mygostyle.TextColor(tok.TextMuted), mygostyle.SingleLine(true))
						// Highlighted Computed Result Pill (UI-05: native scientific notation when >= 1000 or <= 0.001)
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 1.2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Accent.Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(mygostyle.Padding(float32(tok.Spacing4)*1.2, float32(tok.Spacing12)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.AccentSoftBg), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Accent.Alpha(0.35)), mygostyle.Align(mygostyle.Center)).Children(func() {
							// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
							if activeRowIdx < len(res.Rows) && res.Err == nil {
								renderSciNumber(tok, res.Rows[activeRowIdx].Amount, runit, float32(tok.TextSection)+2, tok.Accent, true)
							} else {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextSection) + 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(dispAmt).Style(mygostyle.FontSize(float32(tok.TextSection)+2), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Accent), mygostyle.FontFeatures("tnum"), mygostyle.SingleLine(true)).
									ContentTransition(theme.NumericRoll(false))
							}
						})
					})

					// When only 1 formula output exists, keep a single concise readout hint if non-trivial;
					// multi-output formulas already display live clickable value chips at the top without '+' concatenation (UI-01).
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if res.Err == nil && len(formulaIdxs) == 1 && activeRowIdx < len(res.Rows) {
						fl := firstNonEmpty(textValue(rows[activeRowIdx], "label"), textValue(rows[activeRowIdx], "key"))
						fu := textValue(rows[activeRowIdx], "unit")
						valTxt := formatNumber(res.Rows[activeRowIdx].Amount)
						if fu != "" {
							valTxt += " " + DisplayUnit(fu)
						}
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Border.Alpha(0.65)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Surface), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Border.Alpha(0.65)), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
							// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Icon(lucide.FlaskConical()).Size(float32(tok.Spacing12)+2, float32(tok.Spacing12)+2).Style(mygostyle.TextColor(tok.Accent))
							// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Textf("%s：%s", fl, valTxt).
								Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Text), mygostyle.FontFeatures("tnum"))
						})
					}
				}
			})

			// 3. WORD-STYLE LATEX FORMULA EDITOR TOOLBAR & LINEAR INPUT (strictly controlled by *customOpen!)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if editableDesign && activeRowIdx >= 0 && *customOpen {
				rm := rows[activeRowIdx]
				formulaStr := strings.TrimSpace(textValue(rm, "formula"))
				outLbl := firstNonEmpty(textValue(rm, "label"), "计算结果")
				outUnit := textValue(rm, "unit")
				fKey := fmt.Sprintf("calc_f:%s:%d", moduleID, activeRowIdx)
				fBuf := v.ensureWidgetDraft(fKey, formulaStr)

				// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing12)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Surface), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Border), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
					// Word-style quick LaTeX structure buttons
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
							// TODO(mygo 1.0): .Height(calcPillH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							sBtn := ui.ButtonBase().Key("calc-sym:"+moduleID+":"+sn.label).
								Style(mygostyle.Height(calcPillH), mygostyle.Padding(0, float32(tok.Spacing8)), mygostyle.Align(mygostyle.Center), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Elevated), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Border)).Label(sn.tip)
							// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
							if sBtn.Hovered() {
								// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
								// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
								sBtn.Background(tok.AccentSoftBg).Border(1, tok.Accent.Alpha(0.35))
							}
							sBtn.Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(sn.label).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Text), mygostyle.SingleLine(true))
							})
							components.Tooltip(sBtn, sn.tip+" ("+sn.code+")")
							sBtn.OnClick(func() {
								appendToActiveFormula(sn.code)
							})
						}
					})

					// Linear LaTeX Formula Input + Output Name & Unit
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.BorderStrong.Alpha(0.65)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(mygostyle.Grow(1), mygostyle.MinWidth(float32(tok.Spacing48)*3), mygostyle.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Elevated), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.BorderStrong.Alpha(0.65))).Children(func() {
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							tb := BorderlessTextInput(tok, fBuf, float32(tok.TextData), false, `输入 LaTeX 公式，如 \frac{C_{2} \times V_{2}}{C_{1}}，点击下方变量即可插入`).
								Style(mygostyle.Font("monospace"), mygostyle.TextColor(tok.Text))
							if val, ok := v.syncDraftInput(fKey, formulaStr, tb, fBuf); ok && val != "" {
								next := cloneRowsSlice(rows)
								next[activeRowIdx]["formula"] = val
								v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
							}
						})
						// Output label & unit quick inputs
						// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 2.0) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(mygostyle.Width(float32(tok.Spacing48)*2.0), mygostyle.NoShrink(true), mygostyle.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Elevated), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Border)).Children(func() {
							olKey := fmt.Sprintf("calc_olbl:%s:%d", moduleID, activeRowIdx)
							olBuf := v.ensureWidgetDraft(olKey, outLbl)
							olt := BorderlessTextInput(tok, olBuf, float32(tok.TextMeta), false, "结果名称")
							if val, ok := v.syncDraftInput(olKey, outLbl, olt, olBuf); ok {
								next := cloneRowsSlice(rows)
								next[activeRowIdx]["label"] = firstNonEmpty(val, outLbl)
								v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
							}
						})
						// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(mygostyle.Width(float32(tok.Spacing48)*1.3), mygostyle.NoShrink(true), mygostyle.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Elevated), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Border)).Children(func() {
							ouKey := fmt.Sprintf("calc_ou:%s:%d", moduleID, activeRowIdx)
							ouBuf := v.ensureWidgetDraft(ouKey, outUnit)
							out := BorderlessTextInput(tok, ouBuf, float32(tok.TextMeta), false, "结果单位")
							if val, ok := v.syncDraftInput(ouKey, outUnit, out, ouBuf); ok {
								next := cloneRowsSlice(rows)
								next[activeRowIdx]["unit"] = val
								v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
							}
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
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("联想：").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
								for _, m := range matched {
									m := m
									// TODO(mygo 1.0): .Height(calcPillH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Border(tok.Accent.Alpha(0.3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									cBtn := ui.ButtonBase().Key("calc-ac:"+moduleID+":"+m.cmd).
										Style(mygostyle.Height(calcPillH), mygostyle.Padding(0, float32(tok.Spacing8)), mygostyle.Align(mygostyle.Center), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.AccentSoftBg), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Accent.Alpha(0.3))).Label("补全 " + m.cmd)
									cBtn.Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(m.cmd+" · "+m.desc).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Accent), mygostyle.SingleLine(true))
									})
									// TODO(mygo 1.0): this handler changes *fBuf, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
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
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if len(missingVars) > 0 {
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Warning.Alpha(0.10)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Warning.Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Warning.Alpha(0.10)), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Warning.Alpha(0.45)), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .TextColor(tok.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(lucide.Sparkles()).Size(float32(tok.Spacing12)+2, float32(tok.Spacing12)+2).Style(mygostyle.TextColor(tok.Warning))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("检测到公式中的新变量，一键添加输入框：").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Warning))
						for _, mv := range missingVars {
							mv := mv
							// TODO(mygo 1.0): .Height(calcPillH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Border(tok.Warning.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							addV := ui.ButtonBase().Key("calc-addmv:"+moduleID+":"+mv).
								Style(mygostyle.Height(calcPillH), mygostyle.Padding(0, float32(tok.Spacing8)), mygostyle.Align(mygostyle.Center), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Surface), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Warning.Alpha(0.55))).Label("添加变量 " + mv)
							addV.Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Warning.Alpha(0.10)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Warning.Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Warning.Alpha(0.10)), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Warning.Alpha(0.45)), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .TextColor(tok.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(lucide.TriangleAlert()).Size(float32(tok.Spacing12)+2, float32(tok.Spacing12)+2).Style(mygostyle.TextColor(tok.Warning))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(friendlyCalcError(res.Err)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Warning))
					})
				}
			}

			// 5. BOTTOM INPUT VARIABLES ZONE (Progressive disclosure: >=5 inputs default collapsed, 2-col grid on desktop)
			varsOpenPtr := v.ensureWidgetBool("calc_vars_open:" + moduleID)
			varsExpanded := len(inputIdxs) < 5 || *customOpen || *varsOpenPtr
			mobileCalc := isMobileAsterdocViewport(v)
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("变量").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.TextMuted))
					if len(inputIdxs) >= 5 && !*customOpen {
						toggleLbl := fmt.Sprintf("展开 %d 项参数 ▾", len(inputIdxs))
						if varsExpanded {
							toggleLbl = "收起参数 ▴"
						}
						if components.Button(toggleLbl, components.ButtonGhost).Clicked() {
							*varsOpenPtr = !*varsOpenPtr
						}
					}
					ui.Spacer()
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if editableDesign && varsExpanded {
						// TODO(mygo 1.0): .Height(calcPillH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						addVarBtn := ui.ButtonBase().Key("calc-addvar-menu:"+moduleID).
							Style(mygostyle.Height(calcPillH), mygostyle.Padding(0, float32(tok.Spacing8)), mygostyle.Align(mygostyle.Center), mygostyle.Radius(float32(tok.ControlRadius))).Label("添加或引用变量")
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						if addVarBtn.Hovered() {
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							addVarBtn.Background(tok.Text.Alpha(0.05))
						}
						addVarBtn.Children(func() {
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Icon(lucide.Plus()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(mygostyle.TextColor(tok.TextMuted))
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("添加变量").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted), mygostyle.SingleLine(true))
								if hasPlate || len(upstreamCalcs) > 0 {
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Icon(lucide.ChevronDown()).Size(float32(tok.Spacing12)-1, float32(tok.Spacing12)-1).Style(mygostyle.TextColor(tok.TextMuted))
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
							components.MenuButton(addVarBtn, func(m *components.Menu) {
								if m.Item("自定义输入变量").Chosen() {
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
								}
								if hasPlate {
									m.Separator()
									if m.Item("引用孔板有效孔数 (@plate)").Chosen() {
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
									}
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
										if m.Item(itemLbl).Chosen() {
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
										}
									}
								}
							})
						}
					}
				})

				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Elevated.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					sumBtn := ui.ButtonBase().Key("calc-vars-sum:"+moduleID).
						Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Elevated.Alpha(0.55))).
						Label("展开参数")
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if sumBtn.Hovered() {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						sumBtn.Background(tok.Elevated)
					}
					sumBtn.Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(strings.Join(summaryParts, " · ")).
							Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted), mygostyle.FontFeatures("tnum"), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
					})
					// TODO(mygo 1.0): this handler changes *varsOpenPtr, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					sumBtn.OnClick(func() {
						*varsOpenPtr = true
					})
				} else {
					cols := 1
					if !mobileCalc && !v.inPairedRow && len(inputIdxs) > 1 {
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
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						rowBox := ui.Row().Key(fmt.Sprintf("calc-in:%s:%d", moduleID, idx)).
							Style(mygostyle.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4)))
						if cols == 2 {
							// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
							rowBox.Grow(1).MinWidth(0)
						} else {
							// TODO(mygo 1.0): .FillWidth is an attribute now: put s.FillWidth(…) in the element's Style, given a signal or a function of the state
							rowBox.FillWidth()
						}
						if mobileCalc {
							// TODO(mygo 1.0): .Wrap is an attribute now: put s.Wrap(…) in the element's Style, given a signal or a function of the state
							rowBox.Wrap()
						}
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						rowHover := rowBox.Hovered()
						rowBg := mygostyle.Transparent
						if rowHover {
							rowBg = tok.Text.Alpha(0.03)
						}
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						rowBox.Background(rowBox.AnimateColor("calc-inbg", rowBg, theme.MotionMicroFade))
						rowBox.Children(func() {
							// Quiet monochrome Math Symbol Pill -> inserts `C_{1}` into active formula on click!
							// TODO(mygo 1.0): .Height(calcPillH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							symPill := ui.ButtonBase().Key(fmt.Sprintf("calc-ins:%s:%d", moduleID, idx)).
								Style(mygostyle.Height(calcPillH), mygostyle.MinWidth(float32(tok.Spacing32)), mygostyle.Padding(0, float32(tok.Spacing4)), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Elevated), mygostyle.NoShrink(true)).Label("插入变量 " + rkey)
							// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
							if symPill.Hovered() {
								// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
								symPill.Background(tok.AccentSoftBg)
							}
							symPill.Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(FormatVarSymbolPretty(rkey)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.Italic(true), mygostyle.TextColor(tok.TextMuted), mygostyle.SingleLine(true))
							})
							components.Tooltip(symPill, "点击插入 "+FormatVarLatexInsert(rkey)+" 到上方公式")
							// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
							if symPill.Clicked() && editableDesign {
								*customOpen = true
								appendToActiveFormula(FormatVarLatexInsert(rkey))
							}

							// Human Label
							ui.Box().Style(mygostyle.Grow(1), mygostyle.MinWidth(0)).Children(func() {
								if editableDesign {
									lblKey := fmt.Sprintf("calc_lbl:%s:%d", moduleID, idx)
									lblBuf := v.ensureWidgetDraft(lblKey, rlbl)
									ti := BorderlessTextInput(tok, lblBuf, float32(tok.TextMeta), false, "变量名称")
									if val, ok := v.syncDraftInput(lblKey, rlbl, ti, lblBuf); ok {
										next := cloneRowsSlice(rows)
										next[idx]["label"] = firstNonEmpty(val, rlbl)
										v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
									}
								} else {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
										if docGraph != nil && strings.Count(ref, ".") == 2 {
											parts := strings.Split(ref, ".")
											if named := docGraph.ContainerByID(parts[1]); named != nil {
												targetPl = named
											}
										}
										if targetPl != nil && targetPl.Assigned {
											dispVal = fmt.Sprintf("%d 有效孔", targetPl.SampleWells)
											linkTip = fmt.Sprintf("联动「%s」有效实验孔（自动剔除空白与异常孔）", firstNonEmpty(targetPl.Title, "孔板"))
										} else {
											dispVal = "待分配孔板"
											linkTip = "请先在孔板中框选分配实验分组"
										}
									} else if strings.HasSuffix(ref, ".blank_wells") && primaryPlate != nil {
										dispVal = fmt.Sprintf("%d 空白孔", primaryPlate.BlankWells)
										linkTip = "联动孔板空白孔数"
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
									linkTip = fmt.Sprintf("联动实验参数 %s（点击 × 可解除联动）", ref)
								}
							}

							if isLinkedRef {
								// TODO(mygo 1.0): .Width(valBoxW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.6) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Border(tok.Accent.Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								chipRow := ui.Row().Key(fmt.Sprintf("calc-link:%s:%d", moduleID, idx)).
									Style(mygostyle.Width(valBoxW), mygostyle.NoShrink(true), mygostyle.Padding(float32(tok.Spacing4)*0.6, float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.AccentSoftBg), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Accent.Alpha(0.35)), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4)))
								chipRow.Children(func() {
									// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Icon(lucide.Link2()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(mygostyle.TextColor(tok.Accent), mygostyle.NoShrink(true))
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(dispVal).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Accent), mygostyle.FontFeatures("tnum"), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"), mygostyle.Grow(1), mygostyle.MinWidth(0))
									if !v.ReadOnly {
										unlinkSz := float32(tok.Spacing16)
										if mobileCalc {
											unlinkSz = float32(tok.Spacing24) + float32(tok.Spacing4)
										}
										// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										unlinkBtn := ui.ButtonBase().Key(fmt.Sprintf("calc-unlink:%s:%d", moduleID, idx)).
											Size(unlinkSz, unlinkSz).Style(mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(float32(tok.ControlRadius))).Label("解除联动改手动输入")
										// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
										if unlinkBtn.Hovered() {
											// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
											unlinkBtn.Background(tok.Accent.Alpha(0.15))
										}
										unlinkBtn.Children(func() {
											// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Icon(lucide.X()).Size(float32(tok.Spacing12)-2, float32(tok.Spacing12)-2).Style(mygostyle.TextColor(tok.Accent))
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
								// TODO(mygo 1.0): .Width(valBoxW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.6) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Border(tok.BorderStrong.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(mygostyle.Width(valBoxW), mygostyle.NoShrink(true), mygostyle.Padding(float32(tok.Spacing4)*0.6, float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Surface), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.BorderStrong.Alpha(0.55))).Children(func() {
									if !v.ReadOnly {
										vKey := fmt.Sprintf("calc_v:%s:%d", moduleID, idx)
										vBuf := v.ensureWidgetDraft(vKey, valStr)
										tb := BorderlessTextInput(tok, vBuf, float32(tok.TextData), true, "输入数值").Style(mygostyle.FontFeatures("tnum")).Keyboard(ui.KeyboardDecimal)
										if val, ok := v.syncDraftInput(vKey, valStr, tb, vBuf); ok {
											next := cloneRowsSlice(rows)
											if num, err := strconv.ParseFloat(val, 64); err == nil {
												next[idx]["value"] = num
											} else {
												next[idx]["value"] = val
											}
											v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
										}
									} else {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(dispVal).Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Text), mygostyle.FontFeatures("tnum"), mygostyle.SingleLine(true))
									}
								})
							}

							// Unit pill / input
							// TODO(mygo 1.0): .Width(unitBoxW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(mygostyle.Width(unitBoxW), mygostyle.NoShrink(true)).Children(func() {
								if editableDesign {
									// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.6) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Border(tok.Border.Alpha(0.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing4)*0.6, float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Elevated), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Border.Alpha(0.7))).Children(func() {
										uKey := fmt.Sprintf("calc_u:%s:%d", moduleID, idx)
										uBuf := v.ensureWidgetDraft(uKey, runit)
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ut := BorderlessTextInput(tok, uBuf, float32(tok.TextMeta), false, "单位").Style(mygostyle.TextColor(tok.TextMuted))
										if val, ok := v.syncDraftInput(uKey, runit, ut, uBuf); ok {
											next := cloneRowsSlice(rows)
											next[idx]["unit"] = val
											v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
										}
									})
								} else {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(DisplayUnit(runit)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted), mygostyle.SingleLine(true))
								}
							})

							if editableDesign && len(inputIdxs) > 1 {
								delOp := float32(0)
								if rowHover || v.MobileCompact {
									delOp = 1
								}
								// TODO(mygo 1.0): .Width(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								delWrap := ui.Box().Key(fmt.Sprintf("calc-del:%s:%d", moduleID, idx)).Style(mygostyle.Width(float32(tok.Spacing24)), mygostyle.NoShrink(true))
								// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
								// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
								delWrap.Style(ui.LiveOpacity(delWrap.AnimateTo("cdop", delOp, theme.MotionMicroFade))).Children(func() {
									if components.IconButton(lucide.X(), "删除变量", components.IconButtonCompact).Clicked() {
										next := removeSliceIndex(rows, idx)
										v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
									}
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
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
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
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	col := ui.Column().Style(mygostyle.Gap(float32(tok.Spacing4)))
	if isMobileAsterdocViewport(v) {
		// TODO(mygo 1.0): .FillWidth is an attribute now: put s.FillWidth(…) in the element's Style, given a signal or a function of the state
		col.FillWidth()
	} else {
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		col.Width(float32(tok.Spacing48) * 2.5)
	}
	col.Children(func() {
		// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label+" ("+qu+")").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
		components.TextBox(buf, components.TextBoxOptions{}).Keyboard(ui.KeyboardDecimal).FillWidth()
	})
}

func (v *View) renderCalcNumInput(moduleID, field, label string, raw any) {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	n, _ := numericValue(raw)
	buf := v.ensureCalcScratch(moduleID, field, formatNumber(n))
	kb := ui.KeyboardDecimal
	if field == "steps_count" {
		kb = ui.KeyboardNumber
	}
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	col := ui.Column().Style(mygostyle.Gap(float32(tok.Spacing4)))
	if isMobileAsterdocViewport(v) {
		// TODO(mygo 1.0): .FillWidth is an attribute now: put s.FillWidth(…) in the element's Style, given a signal or a function of the state
		col.FillWidth()
	} else {
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		col.Width(float32(tok.Spacing48) * 2.2)
	}
	col.Children(func() {
		// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
		components.TextBox(buf, components.TextBoxOptions{}).Keyboard(kb).FillWidth()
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
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	col := ui.Column().Style(mygostyle.Gap(float32(tok.Spacing4)))
	if isMobileAsterdocViewport(v) {
		// TODO(mygo 1.0): .FillWidth is an attribute now: put s.FillWidth(…) in the element's Style, given a signal or a function of the state
		col.FillWidth()
	} else {
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		col.Width(width)
	}
	col.Children(func() {
		// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
		components.TextBox(buf, components.TextBoxOptions{}).FillWidth()
	})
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
	default:
		return mode
	}
}

func (v *View) renderTimer(data map[string]any) {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	moduleID := textValue(data, "id")
	title := firstNonEmpty(textValue(data, "title"), "实验计时与周期")
	mode := textValue(data, "mode")
	editableDesign := v.Mode == ModeDesign && !v.ReadOnly && v.Can(PermDocumentEdit)
	interactiveRun := v.Mode == ModeRun && !v.ReadOnly && v.OnTimerAction != nil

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
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing12))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextPage)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(formatClockHMS(displaySec)).Style(mygostyle.FontSize(float32(tok.TextPage)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Text), mygostyle.FontFeatures("tnum"))
				components.Badge(statusText)
				if mode == "cycle" {
					rounds := int(numOrZero(data["rounds"]))
					if rounds < 1 {
						rounds = 1
					}
					curRound := 1
					if hasRT && rt.RoundIndex > 0 {
						curRound = rt.RoundIndex + 1
					}
					components.Badge(fmt.Sprintf("第 %d / %d 轮", curRound, rounds), components.BadgeOptions{Tone: components.BadgeAccent})
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if mode == "window" {
					if anchor := textValue(data, "anchor"); anchor != "" {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("相对锚点 · "+anchor).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
					} else if win := textValue(data, "schedule_window"); win != "" {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("时间窗 · "+win).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
					}
				}
			})

			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if mode == "cycle" {
				phases := mapSlice(data["phases"])
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(mygostyle.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(bg), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Border), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(pname).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(fg))
							if psec > 0 {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(formatClockHMS(psec)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(fg), mygostyle.FontFeatures("tnum"))
							} else {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("手动推进").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(fg))
							}
						})
					}
				})
			}

			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8)), mygostyle.Padding(float32(tok.Spacing4), 0, 0, 0)).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("模式").Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.TextColor(tok.TextMuted))
					tSel := components.Select(tmMode)
					tSel.Trigger.Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(timerModeLabel(*tmMode)).Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.TextColor(tok.Text))
					})
					tSel.Popup(func(panel ui.Element) {
						for _, opt := range []string{"countdown", "stopwatch", "cycle", "window"} {
							opt := opt
							tSel.Item(opt).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(timerModeLabel(opt)).Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.TextColor(tok.Text))
							})
						}
					})
					if tSel.Trigger.Changed() && *tmMode != mode {
						v.emitAnyModuleEdit(moduleID, map[string]any{"mode": *tmMode})
					}
					if *tmMode != "stopwatch" && *tmMode != "cycle" {
						// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(mygostyle.Width(float32(tok.Spacing48) * 1.5)).Children(func() {
							components.TextBox(tmVal, components.TextBoxOptions{}).Placeholder("数值").Keyboard(ui.KeyboardDecimal)
						})
						uSel := components.Select(tmUnit)
						uSel.Trigger.Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(*tmUnit).Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.TextColor(tok.Text))
						})
						uSel.Popup(func(panel ui.Element) {
							for _, opt := range []string{"s", "min", "h", "d"} {
								opt := opt
								uSel.Item(opt).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(opt).Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.TextColor(tok.Text))
								})
							}
						})
					}
					if *tmMode == "cycle" {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("轮数").Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.TextColor(tok.TextMuted))
						// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(mygostyle.Width(float32(tok.Spacing48) * 1.2)).Children(func() {
							components.TextBox(tmRounds, components.TextBoxOptions{}).Placeholder("轮数").Keyboard(ui.KeyboardNumber)
						})
					}
					ui.Spacer()
					if components.Button("保存计时设定", components.ButtonSecondary).Clicked() {
						props := map[string]any{"mode": *tmMode}
						numVal, err := strconv.ParseFloat(strings.TrimSpace(*tmVal), 64)
						if err != nil || numVal <= 0 {
							numVal = 10
						}
						switch *tmMode {
						case "window":
							props["offset"] = map[string]any{"value": numVal, "unit": *tmUnit}
						case "cycle":
							rCnt, _ := strconv.Atoi(strings.TrimSpace(*tmRounds))
							if rCnt < 1 {
								rCnt = 1
							}
							props["rounds"] = rCnt
						case "countdown":
							props["duration"] = map[string]any{"value": numVal, "unit": *tmUnit}
						}
						v.emitAnyModuleEdit(moduleID, props)
					}
				})
			}

			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if interactiveRun {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
	liveElapsed := baseElapsed
	if inlineStatus == "running" {
		if tStart, err := time.Parse(time.RFC3339, textValue(data, "started_at")); err == nil {
			delta := int(time.Since(tStart).Seconds())
			if delta > 0 {
				liveElapsed += delta
			}
		}
	}

	isCountdown := mode != "stopwatch" && plannedSec > 0
	displaySec := liveElapsed
	if isCountdown {
		displaySec = plannedSec - liveElapsed
		if displaySec < 0 {
			displaySec = 0
		}
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if inlineStatus == "running" && v.OnAsyncInvalidate != nil {
		// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
		lastWake := ui.Local(c.Root(), "tm-wake:"+moduleID, func() time.Time { return time.Time{} })
		if time.Since(*lastWake) >= 240*time.Millisecond {
			*lastWake = time.Now()
			inv := v.OnAsyncInvalidate
			time.AfterFunc(250*time.Millisecond, inv)
		}
	}

	// UI-04b: Minimalist Apple Clock / Linear / Raycast timer strip:
	// Resting state shows ONLY [Play] [08:00] [Title], hiding mode/value/unit/status form noise
	// inside a lightweight click-on-clock Popover.
	cfgOpen := ui.Local(c.Root(), "tm-cfg:"+moduleID, func() bool { return false })
	isLabTimerSwipe := v.MobileCompact && !v.ReadOnly && (v.LabMode || v.Mode == ModeRun)
	renderTimerBody := func() {
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) + 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		timerWrap := ui.Column().Key("live-tm:"+moduleID).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing4)+2, float32(tok.Spacing12)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Surface), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Border), mygostyle.Gap(float32(tok.Spacing4)))
		if v.MobileCompact {
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
			timerWrap.MinHeight(float32(tok.Spacing48)).Padding(float32(tok.Spacing8), float32(tok.Spacing12)).
				Label("计时行：" + title)
		}
		targetClockCol := tok.Text
		if inlineStatus == "running" {
			targetClockCol = tok.Accent
			// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			timerWrap.Background(tok.AccentSoftBg.Alpha(0.55)).Border(1, tok.Accent.Alpha(0.45))
		} else if inlineStatus == "completed" {
			targetClockCol = tok.Success
			// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
			timerWrap.Border(1, tok.Success.Alpha(0.45))
		}
		// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
		clockCol := timerWrap.AnimateColor("tm-col", targetClockCol, theme.MotionSnappy)
		phases := mapSlice(data["phases"])
		rounds := int(numOrZero(data["rounds"]))
		if rounds < 1 {
			rounds = 1
		}
		anchorVal := textValue(data, "anchor")
		schedWin := textValue(data, "schedule_window")
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		rowHover := timerWrap.Hovered()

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
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("计时设置").Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Text))
				tmMode := v.ensureWidgetDraft("tm:"+moduleID+":mode", mode)
				*tmMode = mode
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Width(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("模式").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted), mygostyle.Width(float32(tok.Spacing48)))
					mSel := components.Select(tmMode)
					StyleSelectQuiet(tok, mSel)
					mSel.Trigger.Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(timerModeLabel(*tmMode)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text))
					})
					mSel.Popup(func(p ui.Element) {
						for _, opt := range []string{"countdown", "stopwatch", "cycle", "window"} {
							opt := opt
							mSel.Item(opt).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(timerModeLabel(opt)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text))
							})
						}
					})
					if mSel.Trigger.Changed() && *tmMode != mode {
						patch := map[string]any{"mode": *tmMode}
						switch *tmMode {
						case "countdown":
							if qv <= 0 {
								qv, qu = 10, "min"
							}
							patch["duration"] = map[string]any{"value": qv, "unit": qu}
						case "cycle":
							patch["rounds"] = max(1, rounds)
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
						}
						v.emitAnyModuleEdit(moduleID, patch)
					}
				})
				if mode != "stopwatch" && mode != "cycle" {
					tmVal := v.ensureWidgetDraft("tm:"+moduleID+":val", formatNumber(qv))
					tmUnit := v.ensureWidgetDraft("tm:"+moduleID+":unit", qu)
					if mobileTimer {
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
							for _, preset := range []struct {
								lbl  string
								val  float64
								unit string
							}{
								{"5m", 5, "min"}, {"10m", 10, "min"}, {"15m", 15, "min"}, {"30m", 30, "min"}, {"1h", 1, "h"},
							} {
								preset := preset
								// TODO(mygo 1.0): .Height(float32(tok.Spacing32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								btn := ui.ButtonBase().Key("tm-pre:"+moduleID+":"+preset.lbl).
									Style(mygostyle.Height(float32(tok.Spacing32)), mygostyle.Padding(0, float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Elevated), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Border), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).Label("设置 " + preset.lbl)
								btn.Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(preset.lbl).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Text), mygostyle.SingleLine(true))
								})
								// TODO(mygo 1.0): this handler changes *tmVal, *tmUnit, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
								btn.OnClick(func() {
									*tmVal = formatNumber(preset.val)
									*tmUnit = preset.unit
									field := "duration"
									if mode == "window" {
										field = "offset"
									}
									v.emitAnyModuleEdit(moduleID, map[string]any{field: map[string]any{"value": preset.val, "unit": preset.unit}})
								})
							}
						})
					}
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Width(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("时长").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted), mygostyle.Width(float32(tok.Spacing48)))
						ui.Box().Style(mygostyle.Grow(1)).Children(func() {
							tb := BorderlessTextInput(tok, tmVal, float32(tok.TextBody), false, "时长").Style(mygostyle.FontFeatures("tnum")).Keyboard(ui.KeyboardDecimal)
							// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
							if tb.Submitted() || (!tb.Focused() && strings.TrimSpace(*tmVal) != formatNumber(qv)) {
								if nv, err := strconv.ParseFloat(strings.TrimSpace(*tmVal), 64); err == nil && (nv > 0 || (mode == "window" && nv >= 0)) {
									field := "duration"
									if mode == "window" {
										field = "offset"
									}
									v.emitAnyModuleEdit(moduleID, map[string]any{field: map[string]any{"value": nv, "unit": *tmUnit}})
								}
							}
						})
						uSel := components.Select(tmUnit)
						StyleSelectQuiet(tok, uSel)
						uSel.Trigger.Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(*tmUnit).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
						})
						uSel.Popup(func(p ui.Element) {
							for _, opt := range []string{"s", "min", "h", "d"} {
								opt := opt
								uSel.Item(opt).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(opt).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text))
								})
							}
						})
						if uSel.Trigger.Changed() && *tmUnit != qu {
							if nv, err := strconv.ParseFloat(strings.TrimSpace(*tmVal), 64); err == nil && (nv > 0 || (mode == "window" && nv >= 0)) {
								field := "duration"
								if mode == "window" {
									field = "offset"
								}
								v.emitAnyModuleEdit(moduleID, map[string]any{field: map[string]any{"value": nv, "unit": *tmUnit}})
							}
						}
					})
				}
			}

			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
				// 1. Tactile Play / Pause pill on the left
				playBtnSz := float32(tok.Spacing24) + 2
				if v.MobileCompact {
					playBtnSz = float32(tok.Spacing48) - float32(tok.Spacing8)
				}
				if !v.ReadOnly {
					if inlineStatus != "running" {
						// TODO(mygo 1.0): .Radius(playBtnSz / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						playBtn := ui.ButtonBase().Key("tm-play:"+moduleID).
							Size(playBtnSz, playBtnSz).
							Style(mygostyle.Radius(playBtnSz/2), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Background(tok.Elevated), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Border)).
							Label("启动计时")
						theme.ApplyTactilePress(playBtn)
						playIconCol := tok.Text
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						if playBtn.Hovered() {
							// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							playBtn.Background(tok.AccentSoftBg).Border(1, tok.Accent.Alpha(0.35))
							playIconCol = tok.Accent
						}
						playBtn.Children(func() {
							// TODO(mygo 1.0): .TextColor(playIconCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Icon(lucide.Play()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(mygostyle.TextColor(playIconCol))
						})
						components.Tooltip(playBtn, "启动计时")
						// TODO(mygo 1.0): this handler changes *cfgOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						playBtn.OnClick(func() {
							*cfgOpen = false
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
						// TODO(mygo 1.0): .Radius(playBtnSz / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						pauseBtn := ui.ButtonBase().Key("tm-pause:"+moduleID).
							Size(playBtnSz, playBtnSz).
							Style(mygostyle.Radius(playBtnSz/2), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Background(tok.Accent)).Label("暂停计时")
						pauseBtn.Children(func() {
							// TODO(mygo 1.0): .TextColor(tok.AccentText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Icon(lucide.Pause()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(mygostyle.TextColor(tok.AccentText))
						})
						components.Tooltip(pauseBtn, "暂停计时")
						pauseBtn.OnClick(func() {
							v.emitAnyModuleEdit(moduleID, map[string]any{
								"status":      "paused",
								"elapsed_sec": liveElapsed,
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
					// TODO(mygo 1.0): .TextColor(clockCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(lucide.Timer()).Size(float32(tok.Spacing12)+2, float32(tok.Spacing12)+2).Style(mygostyle.TextColor(clockCol))
				}

				// 2. Crisp tabular readout (clicking opens lightweight configuration Popover when idle & editable)
				var clockAnchor ui.Element
				if editableDesign && inlineStatus == "idle" {
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					clkBtn := ui.ButtonBase().Key("tm-clk-btn:"+moduleID).
						Style(mygostyle.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(mygostyle.Transparent)).Label("设置计时参数")
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if *cfgOpen {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						clkBtn.Background(tok.AccentSoftBg)
					} else if clkBtn.Hovered() {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						clkBtn.Background(tok.Elevated)
					}
					clkBtn.Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(clockCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(formatClockHMS(displaySec)).Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(clockCol), mygostyle.FontFeatures("tnum")).
							ContentTransition(theme.NumericRoll(isCountdown))
					})
					components.Tooltip(clkBtn, "点击设置计时模式与时长")
					clkBtn.OnClick(func() {
						*cfgOpen = !*cfgOpen
					})
					clockAnchor = clkBtn
					hasClockAnchor = true
				} else {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(clockCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(formatClockHMS(displaySec)).Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(clockCol), mygostyle.FontFeatures("tnum")).
						ContentTransition(theme.NumericRoll(isCountdown))
				}

				// 3. Subordinate concise title
				if editableDesign {
					renderCompactEditableTitleHover(v, moduleID, title, true, rowHover || v.MobileCompact)
				} else {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(FormatDisplayText(title)).Style(mygostyle.FontSize(float32(tok.TextData)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Text), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
				}

				ui.Spacer()

				// 4. Right side: silent at rest (hover reveals tune icon); show active controls only once started
				if editableDesign && inlineStatus == "idle" && hasClockAnchor {
					tuneOp := float32(0)
					if rowHover || *cfgOpen || v.MobileCompact {
						tuneOp = 1
					}
					tuneWrap := ui.Box().Key("tm-tune-wrap:" + moduleID).Style(mygostyle.NoShrink(true))
					// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
					tuneWrap.Style(ui.LiveOpacity(tuneWrap.AnimateTo("tmtop", tuneOp, theme.MotionMicroFade))).Children(func() {
						tBtn := components.IconButton(lucide.SlidersHorizontal(), "调整计时时长", components.IconButtonCompact)
						if tBtn.Clicked() {
							*cfgOpen = !*cfgOpen
						}
					})
					if !mobileTimer {
						// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
						components.Popover(c.Key("tm-pop:"+moduleID), clockAnchor, cfgOpen, func(panel ui.Element) {
							panel.Width(float32(tok.Spacing48)*5.6).Padding(float32(tok.Spacing12)).
								Background(tok.Surface).Border(1, tok.Border).Radius(float32(tok.PanelRadius)).
								Gap(float32(tok.Spacing8)).Children(renderTimerConfigFields)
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
					inlineBadge(timerStatusLabel(inlineStatus), components.BadgeOptions{Tone: badgeTone})
				}
				if !v.ReadOnly {
					if inlineStatus == "running" || inlineStatus == "paused" {
						iconButton(lucide.Check(), "完成计时", components.ButtonOutline).OnClick(func() {
							v.emitAnyModuleEdit(moduleID, map[string]any{
								"status":       "completed",
								"elapsed_sec":  liveElapsed,
								"started_at":   "",
								"completed_at": time.Now().UTC().Format(time.RFC3339),
							})
							if v.OnTimerAction != nil {
								v.OnTimerAction(v.StepID, moduleID, "complete")
							}
						})
					}
					if inlineStatus != "idle" {
						if components.IconButton(lucide.RotateCcw(), "重置计时", components.IconButtonCompact).Clicked() {
							v.emitAnyModuleEdit(moduleID, map[string]any{
								"status":       "idle",
								"elapsed_sec":  0,
								"started_at":   "",
								"completed_at": "",
							})
						}
					}
				}
			})
			if editableDesign && inlineStatus == "idle" && hasClockAnchor && mobileTimer && *cfgOpen {
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Key("tm-inline-cfg:"+moduleID).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Elevated), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Border), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
					renderTimerConfigFields()
					ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Justify(mygostyle.End)).Children(func() {
						if components.Button("完成", components.ButtonGhost).Clicked() {
							*cfgOpen = false
						}
					})
				})
			}

			// Multi-stage cycle editor & summary (supports e.g. 80°C 5min -> Ice 10min x 3)
			if mode == "cycle" {
				if editableDesign && inlineStatus == "idle" {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Key("tm-cycle-ed:"+moduleID).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(float32(tok.Spacing4)), mygostyle.Padding(float32(tok.Spacing4), 0, 0, float32(tok.Spacing24))).Children(func() {
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("循环轮数").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
							rBuf := v.ensureWidgetDraft("tm:"+moduleID+":rounds", strconv.Itoa(rounds))
							// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(mygostyle.Width(float32(tok.Spacing48) * 1.1)).Children(func() {
								tb := BorderlessTextInput(tok, rBuf, float32(tok.TextMeta), true, "轮数").Style(mygostyle.FontFeatures("tnum")).Keyboard(ui.KeyboardNumber)
								// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
								if tb.Submitted() || (!tb.Focused() && strings.TrimSpace(*rBuf) != strconv.Itoa(rounds)) {
									if rn, err := strconv.Atoi(strings.TrimSpace(*rBuf)); err == nil && rn >= 1 {
										v.emitAnyModuleEdit(moduleID, map[string]any{"rounds": rn})
									}
								}
							})
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("轮").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
							ui.Spacer()
							if components.Button("+ 添加阶段", components.ButtonGhost).Clicked() {
								nextPh := cloneRowsSlice(phases)
								nextPh = append(nextPh, map[string]any{
									"name":     fmt.Sprintf("阶段 %d", len(nextPh)+1),
									"mode":     "fixed",
									"duration": map[string]any{"value": 5, "unit": "min"},
								})
								v.emitAnyModuleEdit(moduleID, map[string]any{"phases": nextPh})
							}
						})
						for pIdx, ph := range phases {
							pIdx, ph := pIdx, ph
							pName := firstNonEmpty(textValue(ph, "name"), fmt.Sprintf("阶段 %d", pIdx+1))
							pv, pu, _ := quantityParts(ph["duration"])
							if pu == "" {
								pv, pu = 5, "min"
							}
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Key(fmt.Sprintf("tm-ph:%s:%d", moduleID, pIdx)).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Textf("%d.", pIdx+1).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted), mygostyle.FontFeatures("tnum"))
								// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 2.0) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(mygostyle.Grow(1), mygostyle.MinWidth(float32(tok.Spacing48)*2.0)).Children(func() {
									nBuf := v.ensureWidgetDraft(fmt.Sprintf("tm:%s:ph:%d:n", moduleID, pIdx), pName)
									tb := BorderlessTextInput(tok, nBuf, float32(tok.TextMeta), false, "阶段名称（如 80°C 水浴）").Label(fmt.Sprintf("阶段 %d 名称", pIdx+1))
									if !tb.Focused() && *nBuf != pName {
										*nBuf = pName
									}
									// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
									if tb.Submitted() || (!tb.Focused() && strings.TrimSpace(*nBuf) != pName) {
										if trimmed := strings.TrimSpace(*nBuf); trimmed != "" {
											nextPh := cloneRowsSlice(phases)
											if pIdx < len(nextPh) {
												nextPh[pIdx]["name"] = trimmed
												v.emitAnyModuleEdit(moduleID, map[string]any{"phases": nextPh})
											}
										}
									}
								})
								// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.0) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(mygostyle.Width(float32(tok.Spacing48) * 1.0)).Children(func() {
									vBuf := v.ensureWidgetDraft(fmt.Sprintf("tm:%s:ph:%d:v", moduleID, pIdx), formatNumber(pv))
									tb := BorderlessTextInput(tok, vBuf, float32(tok.TextMeta), false, "时长").Style(mygostyle.FontFeatures("tnum")).Label(fmt.Sprintf("阶段 %d 时长", pIdx+1)).Keyboard(ui.KeyboardDecimal)
									if !tb.Focused() && *vBuf != formatNumber(pv) {
										*vBuf = formatNumber(pv)
									}
									// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
									if tb.Submitted() || (!tb.Focused() && strings.TrimSpace(*vBuf) != formatNumber(pv)) {
										if nv, err := strconv.ParseFloat(strings.TrimSpace(*vBuf), 64); err == nil && nv > 0 {
											nextPh := cloneRowsSlice(phases)
											if pIdx < len(nextPh) {
												nextPh[pIdx]["duration"] = map[string]any{"value": nv, "unit": pu}
												v.emitAnyModuleEdit(moduleID, map[string]any{"phases": nextPh})
											}
										}
									}
								})
								pUnit := v.ensureWidgetDraft(fmt.Sprintf("tm:%s:ph:%d:u", moduleID, pIdx), pu)
								*pUnit = pu
								puSel := components.Select(pUnit)
								StyleSelectQuiet(tok, puSel)
								puSel.Trigger.Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(*pUnit).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
								})
								puSel.Popup(func(panel ui.Element) {
									for _, uOpt := range []string{"s", "min", "h"} {
										uOpt := uOpt
										puSel.Item(uOpt).Children(func() {
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text(uOpt).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text))
										})
									}
								})
								if puSel.Trigger.Changed() && *pUnit != pu {
									nextPh := cloneRowsSlice(phases)
									if pIdx < len(nextPh) {
										nextPh[pIdx]["duration"] = map[string]any{"value": max(1.0, pv), "unit": *pUnit}
										v.emitAnyModuleEdit(moduleID, map[string]any{"phases": nextPh})
									}
								}
								if len(phases) > 1 {
									if components.IconButton(lucide.X(), "删除阶段", components.IconButtonCompact).Clicked() {
										nextPh := removeSliceIndex(phases, pIdx)
										v.emitAnyModuleEdit(moduleID, map[string]any{"phases": nextPh})
									}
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
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Key("tm-win-live:"+moduleID).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8)), mygostyle.Padding(0, 0, 0, float32(tok.Spacing24))).Children(func() {
					if !anchorTS.IsZero() {
						offSec := plannedSec
						if offSec <= 0 {
							if ov, ou, err := quantityParts(data["offset"]); err == nil && ov > 0 {
								offSec = durationToSec(ov, normDurationUnit(ou))
							}
						}
						targetTS := anchorTS.Add(time.Duration(offSec) * time.Second)
						nowTS := time.Now()
						remSec := int(targetTS.Sub(nowTS).Seconds())
						bg := tok.AccentSoftBg
						fg := tok.Accent
						statusMsg := fmt.Sprintf("已锚定 %s (%s) → 目标 %s",
							ancKey, anchorTS.Local().Format("15:04"), targetTS.Local().Format("15:04"))
						if remSec > 0 {
							statusMsg += fmt.Sprintf("（剩余 %s）", formatClockHMS(remSec))
							// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
							c.After(time.Second)
						} else {
							bg = tok.SuccessBg
							fg = tok.Success
							statusMsg = fmt.Sprintf("已到窗口时刻！%s (%s) → 目标 %s（已超 %s）",
								ancKey, anchorTS.Local().Format("15:04"), targetTS.Local().Format("15:04"), formatClockHMS(-remSec))
						}
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(fg.Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(mygostyle.Padding(float32(tok.Spacing4)*0.8, float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(bg), mygostyle.BorderWidth(1), mygostyle.BorderColor(fg.Alpha(0.35)), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
							// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Icon(lucide.BellRing()).Size(float32(tok.Spacing12)+1, float32(tok.Spacing12)+1).Style(mygostyle.TextColor(fg))
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(statusMsg).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(fg), mygostyle.FontFeatures("tnum"))
							if !v.ReadOnly {
								// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								resetBtn := ui.ButtonBase().Key("tm-reset-anc:"+moduleID).
									Style(mygostyle.Padding(0, float32(tok.Spacing4)), mygostyle.Radius(float32(tok.ControlRadius))).Label("重设时间起点")
								resetBtn.Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta) - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(fg.Alpha(0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text("重设").Style(mygostyle.FontSize(float32(tok.TextMeta)-1), mygostyle.TextColor(fg.Alpha(0.8)))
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
						// TODO(mygo 1.0): .Height(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Accent.Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						stampBtn := ui.ButtonBase().Key("tm-stamp:"+moduleID).
							Style(mygostyle.Height(float32(tok.Spacing24)), mygostyle.Padding(0, float32(tok.Spacing8)), mygostyle.Align(mygostyle.Center), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.AccentSoftBg), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Accent.Alpha(0.35))).
							Label("标记此刻为 " + ancKey)
						stampBtn.Children(func() {
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
								// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Icon(lucide.Clock()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(mygostyle.TextColor(tok.Accent))
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("标记此刻为 "+ancKey).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Accent), mygostyle.SingleLine(true))
							})
						})
						// TODO(mygo 1.0): this handler changes v.anchorClock, v.anchorClock[ancKey], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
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
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Key("tm-win-ed:"+moduleID).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8)), mygostyle.Padding(0, 0, 0, float32(tok.Spacing24))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
						ancSel := components.Select(c.Key("tm-anc-sel:"+moduleID), aBuf)
						StyleSelectQuiet(tok, ancSel)
						curAncLbl := *aBuf
						for _, opt := range ancOpts {
							if opt.id == *aBuf {
								curAncLbl = opt.lbl
								break
							}
						}
						ancSel.Trigger.Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(firstNonEmpty(curAncLbl, "选择起点")).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text), mygostyle.SingleLine(true))
						})
						ancSel.Popup(func(p ui.Element) {
							for _, opt := range ancOpts {
								opt := opt
								ancSel.Item(opt.id).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(opt.lbl).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text))
								})
							}
						})
						if strings.TrimSpace(*aBuf) != "" && strings.TrimSpace(*aBuf) != anchorVal {
							v.emitAnyModuleEdit(moduleID, map[string]any{"anchor": strings.TrimSpace(*aBuf)})
						}
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("窗口说明").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
						wBuf := v.ensureWidgetDraft("tm:"+moduleID+":win", schedWin)
						// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 2.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(mygostyle.Grow(1), mygostyle.MinWidth(float32(tok.Spacing48)*2.5)).Children(func() {
							tb := BorderlessTextInput(tok, wBuf, float32(tok.TextMeta), false, "如 ≥ 2h 或 6h / 12h / 24h")
							// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
							if tb.Submitted() || (!tb.Focused() && strings.TrimSpace(*wBuf) != schedWin) {
								v.emitAnyModuleEdit(moduleID, map[string]any{"schedule_window": strings.TrimSpace(*wBuf)})
							}
						})
					})
				} else if anchorVal != "" || schedWin != "" {
					desc := "时间锚点 " + firstNonEmpty(anchorVal, "t0")
					if schedWin != "" {
						desc += " · " + schedWin
					}
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
		mobile.SwipeRow(c.Key(swipeKey), v.ensureSwipeState(swipeKey), mobile.SwipeOptions{
			Leading: []mobile.SwipeAction{{
				Label: "完成",
				Color: &tok.Success,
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
				Color: &tok.Accent,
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
		}, renderTimerBody)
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

	editableDesign := v.Mode == ModeDesign && !v.ReadOnly && v.Can(PermDocumentEdit)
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
		// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("采图模式").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
		scopeVal := firstNonEmpty(scope, "step_evidence")
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		sSel := components.Select(c.Key("att-scope:"+moduleID), &scopeVal)
		StyleSelectQuiet(tok, sSel)
		sSel.Trigger.Label("切换采图模式")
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
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(scopeLabelFn(scopeVal)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text))
		})
		sSel.Popup(func(panel ui.Element) {
			for _, opt := range []string{"step_evidence", "container_grid", "design_ref"} {
				opt := opt
				sSel.Item(opt).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(scopeLabelFn(opt)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text))
				})
			}
		})
		if sSel.Trigger.Changed() && scopeVal != scope {
			patch := map[string]any{"scope": scopeVal}
			if scopeVal == "container_grid" {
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

		if scope == "container_grid" {
			if len(docPlates) > 0 {
				refVal := containerRef
				pSel := components.Select(c.Key("att-plate:"+moduleID), &refVal)
				StyleSelectQuiet(tok, pSel)
				pSel.Trigger.Label("选择关联孔板")
				plateNameFor := func(id string) string {
					for _, dp := range docPlates {
						if dp.ID == id {
							return firstNonEmpty(dp.Title, fmt.Sprintf("%d 孔板", dp.Format))
						}
					}
					return "选择孔板"
				}
				pSel.Trigger.Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(plateNameFor(refVal)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text))
				})
				pSel.Popup(func(panel ui.Element) {
					for _, dp := range docPlates {
						dp := dp
						pSel.Item(dp.ID).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(firstNonEmpty(dp.Title, fmt.Sprintf("%d 孔板", dp.Format))).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text))
						})
					}
				})
				if pSel.Trigger.Changed() && refVal != containerRef {
					v.emitAnyModuleEdit(moduleID, map[string]any{"container_ref": refVal})
				}
			}
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("每孔视野").Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
				sBuf := v.ensureWidgetDraft("att:"+moduleID+":slots", strconv.Itoa(slots))
				// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.0) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(mygostyle.Width(float32(tok.Spacing48) * 1.0)).Children(func() {
					tb := BorderlessTextInput(tok, sBuf, float32(tok.TextMeta), true, "槽位数").Style(mygostyle.FontFeatures("tnum")).Keyboard(ui.KeyboardNumber)
					// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
					if tb.Submitted() || (!tb.Focused() && strings.TrimSpace(*sBuf) != strconv.Itoa(slots)) {
						if sn, err := strconv.Atoi(strings.TrimSpace(*sBuf)); err == nil && sn >= 1 {
							v.emitAnyModuleEdit(moduleID, map[string]any{"slots_per_cell": sn})
						}
					}
				})
			})
		}
	}

	renderBody := func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
			if editableDesign && !v.UnifiedLive {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Key("att-cfg:"+moduleID).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(renderConfigControls)
			}
			if containerSubtitle != "" {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(containerSubtitle).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
			}
			if mediaHint != "" {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Textf("有效实验孔 %d 孔（已自动排除 %s）", len(previewWells), strings.Join(exclParts, "、")).
								Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
						}
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
									// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Border(borderCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									pill := ui.ButtonBase().Key("att-well:"+moduleID+":"+wID).
										Style(mygostyle.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(bg), mygostyle.BorderWidth(1), mygostyle.BorderColor(borderCol)).Label("挂载照片到 " + wID)
									// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
									// TODO(mygo 1.0): FileDragOver() is gone: use .OnFileDragOver(func(over bool) { … })
									if pill.Hovered() || pill.FileDragOver() {
										// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
										// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
										pill.Background(tok.AccentSoftBg).Border(1, tok.Accent)
										fg = tok.Accent
									}
									pill.Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(label).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(fg), mygostyle.FontFeatures("tnum"))
									})
									tip := "点击选择或拖入图片绑定到 " + wID
									if sampleName != "" {
										tip = fmt.Sprintf("点击选择或拖入图片到 %s（%s）", wID, sampleName)
									}
									components.Tooltip(pill, tip)
									// TODO(mygo 1.0): DroppedFiles() is gone: use .OnFileDrop(func(files []string) { … })
									// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
									if dropped := pill.DroppedFiles(); len(dropped) > 0 && v.OnAttachFilesForWell != nil {
										v.OnAttachFilesForWell(v.StepID, moduleID, wID, dropped)
									} else if pill.Clicked() {
										if canRunBind {
											v.OnLinkAsset(v.StepID, moduleID, wID)
										} else if v.OnPickAttachmentForWell != nil {
											v.OnPickAttachmentForWell(v.StepID, moduleID, wID)
										} else if v.OnPickAttachmentFile != nil {
											v.OnPickAttachmentFile(v.StepID, moduleID)
										}
									}
								} else {
									// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Border(borderCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(mygostyle.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(bg), mygostyle.BorderWidth(1), mygostyle.BorderColor(borderCol)).Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(label).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(fg), mygostyle.FontFeatures("tnum"))
									})
								}
							}
						})
					}
				}
			}
			if len(thumbs) > 0 {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
					for _, th := range thumbs {
						th := th
						resolvedPath := resolveFigurePath(v.BaseDir, th.FilePath)
						// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 2.7) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						thumbBtn := ui.ButtonBase().Style(mygostyle.Width(float32(tok.Spacing48)*2.7), mygostyle.Padding(float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Elevated), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Border)).Children(func() {
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
								if resolvedPath != "" {
									if imgSrc, errText := v.cachedImageFile(resolvedPath); errText == "" && imgSrc != nil {
										// TODO(mygo 1.0): .Height(float32(tok.Spacing48) * 1.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Image(imgSrc).Style(mygostyle.Height(float32(tok.Spacing48) * 1.5))
									} else {
										// TODO(mygo 1.0): .Height(float32(tok.Spacing48) * 1.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(float32(tok.Spacing48)*1.5), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Surface)).Children(func() {
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text(firstNonEmpty(errText, "图片不可用")).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
										})
									}
								}
								lbl := firstNonEmpty(th.Label, th.AssetID)
								if th.WellID != "" {
									lbl = fmt.Sprintf("%s #%d · %s", th.WellID, th.FovIndex, lbl)
								}
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(lbl).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.Text), mygostyle.FontFeatures("tnum"))
							})
						})
						// TODO(mygo 1.0): this handler changes v.ExpandedAsset, v.AssetZoom, v.assetOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						thumbBtn.OnClick(func() {
							cp := th
							v.ExpandedAsset = &cp
							v.AssetZoom = 1
							v.assetOpen = true
						})
					}
				})
			} else {
				emptyMsg := "暂无关联图片或文件"
				if scope == "container_grid" {
					emptyMsg = fmt.Sprintf("计划每孔 %d 视野 · 当前 0 个已关联", slots)
				}
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(emptyMsg).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted), mygostyle.FontFeatures("tnum"))
			}
			if !v.ReadOnly && v.UnifiedLive && v.OnPickAttachmentFile != nil {
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Justify(mygostyle.Start)).Children(func() {
					if components.Button("+ 挂载图片 / 文件", components.ButtonGhost).Clicked() {
						v.OnPickAttachmentFile(v.StepID, moduleID)
					}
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
					}, func() {
						if exp.WellID != "" {
							components.Badge(fmt.Sprintf("%s #%d", exp.WellID, exp.FovIndex))
						}
						for _, z := range []float32{1.0, 1.5, 2.0} {
							z := z
							style := components.ButtonOutline
							if v.AssetZoom == z {
								style = components.ButtonSecondary
							}
							if components.Button(fmt.Sprintf("%d%%", int(z*100)), style).Clicked() {
								v.AssetZoom = z
							}
						}
						if v.OnOpenExternalAsset != nil {
							if components.Button("系统打开", components.ButtonOutline).Clicked() {
								v.OnOpenExternalAsset(exp)
							}
						}
					}, func(maxCanvasH float32) {
						if resolvedExp := resolveFigurePath(v.BaseDir, exp.FilePath); resolvedExp != "" {
							imgSrc, errText := v.cachedImageFile(resolvedExp)
							if errText == "" && imgSrc != nil {
								ui.ScrollView().Style(mygostyle.Overflow(mygostyle.ScrollBoth), mygostyle.Width(mygostyle.Fill), mygostyle.MaxHeight(maxCanvasH)).Children(func() {
									// TODO(mygo 1.0): .Height(260 * v.AssetZoom) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Image(imgSrc).Style(mygostyle.Height(260 * v.AssetZoom))
								})
							} else {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("文件预览不可用："+firstNonEmpty(errText, resolvedExp)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
							}
						}
					}, func() {
						if exp.AssetID != "" {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Textf("资产 ID: %s · 路径: %s", exp.AssetID, exp.FilePath).
								Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
						}
					})
				} else {
					ui.Box().Key("asset-dlg:" + moduleID).Children(func() {
						components.Dialog(&v.assetOpen, components.DialogOptions{Label: firstNonEmpty(exp.Label, exp.AssetID)}, func(panel ui.Element) {
							panel.Width(float32(tok.Spacing48) * 14).Gap(float32(tok.Spacing12)).Children(func() {
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(firstNonEmpty(exp.Label, exp.AssetID)).Style(mygostyle.FontSize(float32(tok.TextSection)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Text))
									if exp.WellID != "" {
										components.Badge(fmt.Sprintf("%s #%d", exp.WellID, exp.FovIndex))
									}
									ui.Spacer()
									for _, z := range []float32{1.0, 1.5, 2.0} {
										z := z
										style := components.ButtonOutline
										if v.AssetZoom == z {
											style = components.ButtonSecondary
										}
										if components.Button(fmt.Sprintf("%d%%", int(z*100)), style).Clicked() {
											v.AssetZoom = z
										}
									}
									if v.OnOpenExternalAsset != nil {
										if components.Button("系统打开", components.ButtonOutline).Clicked() {
											v.OnOpenExternalAsset(exp)
										}
									}
									if components.Button("关闭", components.ButtonOutline).Clicked() {
										v.assetOpen = false
									}
								})
								if resolvedExp := resolveFigurePath(v.BaseDir, exp.FilePath); resolvedExp != "" {
									imgSrc, errText := v.cachedImageFile(resolvedExp)
									if errText == "" && imgSrc != nil {
										ui.ScrollView().Style(mygostyle.Overflow(mygostyle.ScrollBoth), mygostyle.Width(mygostyle.Fill), mygostyle.MaxHeight(460)).Children(func() {
											// TODO(mygo 1.0): .Height(300 * v.AssetZoom) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Image(imgSrc).Style(mygostyle.Height(300 * v.AssetZoom))
										})
									} else {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text("文件预览不可用："+firstNonEmpty(errText, resolvedExp)).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
									}
								}
								if exp.AssetID != "" {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Textf("资产 ID: %s · 路径: %s", exp.AssetID, exp.FilePath).
										Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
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
				cfgBtn := components.IconButton(lucide.SlidersHorizontal(), "采图设置", components.IconButtonCompact)
				components.Tooltip(cfgBtn, "采图模式与关联设置")
				if cfgBtn.Clicked() {
					*cfgOpen = !*cfgOpen
				}
				components.Popover(c.Key("att-cfg-pop:"+moduleID), cfgBtn, cfgOpen, func(panel ui.Element) {
					panel.Width(float32(tok.Spacing48)*5.4).Padding(float32(tok.Spacing12)).
						Background(tok.Surface).Border(1, tok.Border).Radius(float32(tok.PanelRadius)).
						Gap(float32(tok.Spacing8)).Children(renderConfigControls)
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

	moduleCardFrame(v, lucide.GitBranch(), title, fmt.Sprintf("%d 项", len(items)), nil, func() {
		components.Collapsible(fmt.Sprintf("展开子步骤明细（%d）", len(items)), openPtr, components.CollapsibleOptions{}, func() {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(float32(tok.Spacing4)), mygostyle.Padding(float32(tok.Spacing4), 0, 0, 0)).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if len(items) == 0 {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("暂无子步骤，可在下方填写后按回车或点击添加").
						Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
				}
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
					flashKey := fmt.Sprintf("sf-flash:%s:%s", moduleID, sid)
					swipeKey := fmt.Sprintf("sf-swipe:%s:%d:%s", moduleID, idx, sid)
					isLabSubSwipe := v.MobileCompact && !v.ReadOnly && (v.LabMode || v.Mode == ModeRun)
					sfBg := tok.Elevated
					if v.isSwipeFlashActive(flashKey) {
						sfBg = tok.SuccessBg
					}
					renderSubRow := func() {
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(sfBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
						sfRow := ui.Row().Key("sf-row:"+moduleID+":"+sid).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing8), float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(sfBg), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Border), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Transition(theme.AccordionTransition())
						if v.MobileCompact {
							// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
							sfRow.MinHeight(float32(tok.Spacing48))
						}
						sfRow.Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Textf("%d.", idx+1).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(tok.Accent), mygostyle.FontFeatures("tnum"))
							if (v.UnifiedLive || v.Mode == ModeRun) && !v.ReadOnly {
								if components.Checkbox(donePtr, stitle).Changed() {
									if v.UnifiedLive {
										next := cloneRowsSlice(items)
										if idx < len(next) {
											next[idx]["done"] = *donePtr
											v.emitAnyModuleEdit(moduleID, map[string]any{"items": next})
										}
									}
									if v.OnToggleCheck != nil {
										v.OnToggleCheck(v.StepID, sid, *donePtr)
									}
								}
							} else {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(stitle).Style(mygostyle.FontSize(float32(tok.TextBody)), mygostyle.TextColor(tok.Text))
							}
							if snote != "" {
								ui.Spacer()
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(snote).Style(mygostyle.FontSize(float32(tok.TextMeta)), mygostyle.TextColor(tok.TextMuted))
							} else if editableDesign {
								ui.Spacer()
							}
							if editableDesign {
								if components.IconButton(lucide.Trash(), "删除子步骤", components.IconButtonCompact).Clicked() {
									next := removeSliceIndex(items, idx)
									v.emitAnyModuleEdit(moduleID, map[string]any{"items": next})
								}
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
						// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
						mobile.SwipeRow(c.Key(swipeKey), v.ensureSwipeState(swipeKey), mobile.SwipeOptions{
							Leading: []mobile.SwipeAction{{
								Label: doneLbl,
								Color: &tok.Success,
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
								Color: &tok.Accent,
								OnTap: func() {
									v.ToggleStepTimerForStep(v.StepID)
									mygo.Haptics.Medium()
								},
							}},
						}, renderSubRow)
					} else {
						renderSubRow()
					}
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if editableDesign {
					newTitle := v.ensureWidgetDraft("sf:"+moduleID+":new_title", "")
					newNote := v.ensureWidgetDraft("sf:"+moduleID+":new_note", "")
					addSub := func() {
						if strings.TrimSpace(*newTitle) == "" {
							return
						}
						next := append([]map[string]any{}, items...)
						entry := map[string]any{
							"id":    fmt.Sprintf("sf-%s-%d", sanitizeIDFrag(*newTitle), len(items)+1),
							"title": strings.TrimSpace(*newTitle),
						}
						if strings.TrimSpace(*newNote) != "" {
							entry["note"] = strings.TrimSpace(*newNote)
						}
						next = append(next, entry)
						v.emitAnyModuleEdit(moduleID, map[string]any{"items": next})
						*newTitle = ""
						*newNote = ""
					}
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(float32(tok.Spacing8)), mygostyle.Padding(float32(tok.Spacing4), 0, 0, 0), mygostyle.Align(mygostyle.Center)).Children(func() {
						ui.Box().Style(mygostyle.Grow(1), mygostyle.MinWidth(0)).Children(func() {
							tb := components.TextBox(newTitle, components.TextBoxOptions{}).Placeholder("新增子步骤描述…")
							if tb.Submitted() {
								addSub()
							}
						})
						// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 2.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(mygostyle.Width(float32(tok.Spacing48)*2.5), mygostyle.NoShrink(true)).Children(func() {
							tbNote := components.TextBox(newNote, components.TextBoxOptions{}).Placeholder("备注（可选）")
							if tbNote.Submitted() {
								addSub()
							}
						})
						if components.Button("添加子步", components.ButtonSecondary).Shrink(0).Clicked() {
							addSub()
						}
					})
				}
			})
		})
	})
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
	c := ui.Current()
	if v.swipeFlashTimers == nil {
		return false
	}
	ts, ok := v.swipeFlashTimers[key]
	if !ok || ts.IsZero() {
		return false
	}
	rem := 550*time.Millisecond - time.Since(ts)
	if rem > 0 {
		if c != nil {
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(rem)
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
