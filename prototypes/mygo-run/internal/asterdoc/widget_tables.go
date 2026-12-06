package asterdoc

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"

	"asterlab-mygo-prototype/internal/theme"
	plateui "asterlab-mygo-prototype/internal/uikit/plate"
)

func (v *View) renderGroupTable(c *ui.Context, data map[string]any) {
	t := c.Theme()
	tok := theme.GetTokens(t)
	dark := t != nil && t.Dark
	moduleID := textValue(data, "id")
	title := firstNonEmpty(textValue(data, "title"), "实验分组表")
	editable := v.Mode == ModeDesign && !v.ReadOnly && v.Can(PermDocumentEdit)

	rows := mapSlice(data["rows"])
	idxMap := plateGroupPaletteMap(v.Doc, nil)
	for i, rm := range rows {
		if gid := textValue(rm, "id"); gid != "" {
			if _, seen := idxMap[gid]; !seen {
				idxMap[gid] = i
			}
		}
	}
	if v.UnifiedLive {
		factorCols := extractGroupTableFactors(data, rows)
		v.renderUnifiedGroupTable(c, tok, dark, moduleID, title, rows, factorCols, idxMap, editable)
		return
	}
	moduleCardFrame(v, c, lucide.Table2(), title, fmt.Sprintf("%d 组", len(rows)), nil, func() {
		vw, _ := c.Size()
		compactCards := v.MobileCompact || (vw > 0 && vw < 520)
		ui.Column(c).FillWidth().Gap(float32(tok.Spacing8)).Children(func() {
			if len(rows) == 0 {
				ui.Text(c, "暂无实验分组，请在下方添加组别（支持不填独立 n 或仅填写技术复孔）。").
					FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
			} else if compactCards {
				for idx, rm := range rows {
					idx, rm := idx, rm
					gid := textValue(rm, "id")
					gname := firstNonEmpty(textValue(rm, "name"), gid)
					role := textValue(rm, "role")
					cond := textValue(rm, "condition")
					indN, _ := numericValue(rm["independent_n"])
					techR, _ := numericValue(rm["technical_repeats"])
					if techR == 0 {
						techR, _ = numericValue(rm["replicate_count"])
					}
					nLabel := "—"
					if indN > 0 && techR > 0 {
						nLabel = fmt.Sprintf("n=%d × %d 复孔", int(indN), int(techR))
					} else if indN > 0 {
						nLabel = fmt.Sprintf("n=%d", int(indN))
					} else if techR > 0 {
						nLabel = fmt.Sprintf("%d 复孔", int(techR))
					}
					ui.Row(c.Key("gt-mob-row:"+moduleID+":"+gid)).FillWidth().
						Padding(float32(tok.Spacing12), float32(tok.Spacing16)).
						Radius(float32(tok.PanelRadius)).
						Background(tok.Elevated).
						AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
						ui.Box(c).Size(float32(tok.Spacing8), float32(tok.Spacing8)).
							Radius(float32(tok.ControlRadius)).Shrink(0).
							Background(plateui.GroupColorIndexed(gid, idxMap, dark))
						ui.Column(c).Grow(1).MinWidth(0).Gap(float32(tok.Spacing4)*0.5).Children(func() {
							ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
								ui.Text(c, gname).FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text)
								if role != "" {
									groupRoleBadge(c, role)
								}
							})
							metaParts := []string{}
							if strings.TrimSpace(cond) != "" {
								metaParts = append(metaParts, cond)
							}
							metaParts = append(metaParts, nLabel)
							ui.Text(c, strings.Join(metaParts, " · ")).
								FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).FontFeatures("tnum")
						})
						if editable {
							if components.IconButton(c, lucide.Trash(), "删除组别", components.IconButtonCompact).Clicked() {
								next := removeSliceIndex(rows, idx)
								v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
							}
						}
					})
				}
			} else {
				cols := []ui.TableColumn{
					{ID: "name", Title: "组别名称"},
					{ID: "role", Title: "角色", Width: float32(tok.Spacing48) * 1.65},
					{ID: "cond", Title: "处理条件"},
					{ID: "rep", Title: "样本量", Width: float32(tok.Spacing48) * 1.9, Align: ui.End},
				}
				if editable {
					cols = append(cols, ui.TableColumn{ID: "act", Title: "", Width: float32(tok.Spacing32), Fixed: true})
				}
				components.Table(c, nil, cols, func() {
					for idx, rm := range rows {
						idx, rm := idx, rm
						gid := textValue(rm, "id")
						gname := firstNonEmpty(textValue(rm, "name"), gid)
						role := textValue(rm, "role")
						cond := textValue(rm, "condition")
						indN, _ := numericValue(rm["independent_n"])
						techR, _ := numericValue(rm["technical_repeats"])
						if techR == 0 {
							techR, _ = numericValue(rm["replicate_count"])
						}
						components.TableRow(c, idx, gname, false, func(col int) {
							switch col {
							case 0:
								ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
									ui.Box(c).Size(float32(tok.Spacing8), float32(tok.Spacing8)).
										Radius(float32(tok.ControlRadius)).Shrink(0).
										Background(plateui.GroupColorIndexed(gid, idxMap, dark))
									ui.Text(c, gname).FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text).
										SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
								})
							case 1:
								if role != "" {
									groupRoleBadge(c, role)
								} else {
									ui.Text(c, "—").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
								}
							case 2:
								ui.Text(c, firstNonEmpty(cond, "—")).FontSize(float32(tok.TextBody)).TextColor(tok.TextMuted).
									SingleLine().Ellipsis("…")
							case 3:
								nLabel := "—"
								if indN > 0 && techR > 0 {
									nLabel = fmt.Sprintf("n=%d × %d 复孔", int(indN), int(techR))
								} else if indN > 0 {
									nLabel = fmt.Sprintf("n=%d", int(indN))
								} else if techR > 0 {
									nLabel = fmt.Sprintf("%d 复孔", int(techR))
								}
								ui.Text(c, nLabel).FontSize(float32(tok.TextMeta)).TextColor(tok.Text).
									FontFeatures("tnum").SingleLine().Ellipsis("…")
							case 4:
								delBtn := components.IconButton(c, lucide.Trash(), "删除组别", components.IconButtonCompact)
								components.Tooltip(c, delBtn, "删除该分组")
								if delBtn.Clicked() {
									next := removeSliceIndex(rows, idx)
									v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
								}
							}
						})
					}
				})
			}

			if editable {
				newName := v.ensureWidgetDraft("gt:"+moduleID+":name", "")
				newRole := v.ensureWidgetDraft("gt:"+moduleID+":role", "treatment")
				newCond := v.ensureWidgetDraft("gt:"+moduleID+":cond", "")
				newN := v.ensureWidgetDraft("gt:"+moduleID+":n", "")
				newTechR := v.ensureWidgetDraft("gt:"+moduleID+":rep", "")
				submitGroup := func() {
					if strings.TrimSpace(*newName) == "" {
						return
					}
					next := append([]map[string]any{}, rows...)
					gid := fmt.Sprintf("g-%s-%d", sanitizeIDFrag(*newName), len(rows)+1)
					rowObj := map[string]any{
						"id":        gid,
						"name":      strings.TrimSpace(*newName),
						"role":      *newRole,
						"condition": strings.TrimSpace(*newCond),
					}
					if nVal, err := strconv.Atoi(strings.TrimSpace(*newN)); err == nil && nVal > 0 {
						rowObj["independent_n"] = nVal
					}
					if repVal, err := strconv.Atoi(strings.TrimSpace(*newTechR)); err == nil && repVal > 0 {
						rowObj["technical_repeats"] = repVal
					}
					next = append(next, rowObj)
					v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
					*newName = ""
					*newCond = ""
					*newN = ""
					*newTechR = ""
				}
				rolePicker := func() {
					sel := components.Select(c, newRole)
					StyleSelectQuiet(c, tok, sel)
					sel.Trigger.Children(func() {
						ui.Text(c, groupRoleLabel(*newRole)).FontSize(float32(tok.TextMeta)).TextColor(tok.Text)
					})
					sel.Popup(func(panel ui.Element) {
						for _, opt := range []string{"control", "treatment", "comparator", "reference"} {
							opt := opt
							sel.Item(opt).Children(func() {
								ui.Text(c, groupRoleLabel(opt)).FontSize(float32(tok.TextMeta)).TextColor(tok.Text)
							})
						}
					})
				}
				if compactCards {
					ui.Column(c).FillWidth().Gap(float32(tok.Spacing8)).Padding(float32(tok.Spacing4), 0, 0, 0).Children(func() {
						ui.Row(c).FillWidth().Gap(float32(tok.Spacing8)).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Grow(1).MinWidth(0).Children(func() {
								components.TextBox(c, newName, components.TextBoxOptions{}).Placeholder("新组别名称")
							})
							rolePicker()
						})
						ui.Row(c).FillWidth().Gap(float32(tok.Spacing8)).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Grow(1).MinWidth(0).Children(func() {
								components.TextBox(c, newCond, components.TextBoxOptions{}).Placeholder("处理/浓度条件")
							})
							ui.Box(c).Width(float32(tok.Spacing48)*1.1).Shrink(0).Children(func() {
								components.TextBox(c, newN, components.TextBoxOptions{}).Placeholder("n")
							})
							ui.Box(c).Width(float32(tok.Spacing48)*1.2).Shrink(0).Children(func() {
								components.TextBox(c, newTechR, components.TextBoxOptions{}).Placeholder("复孔")
							})
							if components.Button(c, "+ 添加", components.ButtonGhost).Clicked() {
								submitGroup()
							}
						})
					})
				} else {
					ui.Row(c).FillWidth().Wrap().Gap(float32(tok.Spacing8)).Padding(float32(tok.Spacing8), 0, 0, 0).
						AlignItems(ui.Center).Children(func() {
						ui.Box(c).Grow(1).MinWidth(float32(tok.Spacing48)*2.0).Children(func() {
							components.TextBox(c, newName, components.TextBoxOptions{}).Placeholder("新组别名称")
						})
						rolePicker()
						ui.Box(c).Grow(1).MinWidth(float32(tok.Spacing48)*2.0).Children(func() {
							components.TextBox(c, newCond, components.TextBoxOptions{}).Placeholder("处理/浓度条件")
						})
						ui.Box(c).Width(float32(tok.Spacing48)*1.25).Shrink(0).Children(func() {
							components.TextBox(c, newN, components.TextBoxOptions{}).Placeholder("独立 n")
						})
						ui.Box(c).Width(float32(tok.Spacing48)*1.55).Shrink(0).Children(func() {
							components.TextBox(c, newTechR, components.TextBoxOptions{}).Placeholder("技术复孔")
						})
						if components.Button(c, "+ 添加组", components.ButtonGhost).Clicked() {
							submitGroup()
						}
					})
				}
			}
		})
	})
}

func extractGroupTableFactors(data map[string]any, rows []map[string]any) []string {
	seen := map[string]bool{}
	var out []string
	if data != nil {
		for _, f := range stringList(data, "factors") {
			f = strings.TrimSpace(f)
			if f != "" && !seen[f] {
				seen[f] = true
				out = append(out, f)
			}
		}
	}
	var extra []string
	for _, rm := range rows {
		if fm, ok := rm["factors"].(map[string]any); ok {
			for k := range fm {
				k = strings.TrimSpace(k)
				if k != "" && !seen[k] {
					seen[k] = true
					extra = append(extra, k)
				}
			}
		}
	}
	if len(extra) > 0 {
		sort.Strings(extra)
		out = append(out, extra...)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func isGroupQCRow(rm map[string]any, factorCols []string) bool {
	if len(factorCols) == 0 {
		return false
	}
	fm, ok := rm["factors"].(map[string]any)
	return !ok || len(fm) == 0
}

func classifyFactorValue(raw any) (state string, display string) {
	if raw == nil {
		return "absent", "—"
	}
	switch v := raw.(type) {
	case bool:
		if v {
			return "present", "●"
		}
		return "absent", "—"
	case string:
		s := strings.TrimSpace(v)
		if s == "" || s == "-" || s == "—" || strings.EqualFold(s, "false") {
			return "absent", "—"
		}
		if strings.EqualFold(s, "true") {
			return "present", "●"
		}
		return "value", s
	default:
		s := strings.TrimSpace(fmt.Sprint(v))
		if s == "" || s == "-" || s == "—" {
			return "absent", "—"
		}
		return "value", s
	}
}

func groupTableHasTechRepeats(rows []map[string]any) bool {
	for _, rm := range rows {
		if tr, _ := numericValue(rm["technical_repeats"]); tr > 0 {
			return true
		}
		if rc, _ := numericValue(rm["replicate_count"]); rc > 0 {
			return true
		}
	}
	return false
}

func cloneRowFactorsMap(rm map[string]any) map[string]any {
	out := map[string]any{}
	if fm, ok := rm["factors"].(map[string]any); ok {
		for k, v := range fm {
			out[k] = v
		}
	}
	return out
}

func (v *View) renderUnifiedGroupTable(
	c *ui.Context, tok theme.Tokens, dark bool, moduleID, title string,
	rows []map[string]any, factorCols []string, idxMap map[string]int, editable bool,
) {
	renderUnifiedModuleShell(v, c, lucide.Table2(), moduleID, title, fmt.Sprintf("%d 组", len(rows)), editable, nil, func() {
		compact := v.MobileCompact || v.inPairedRow
		if vw, _ := c.Size(); vw > 0 && vw < 520 {
			compact = true
		}
		hasFactors := len(factorCols) > 0
		hasTechRep := groupTableHasTechRepeats(rows)
		matrixMode := hasFactors && !compact && len(factorCols) <= 5
		touchMode := compact || v.MobileCompact || isMobileAsterdocViewport(c, v)

		// Helper closures shared across matrix, compact, and legacy layouts.
		renderNameField := func(idx int, gid, gname string) {
			if editable {
				nBuf := v.ensureWidgetDraft(fmt.Sprintf("gt_name:%s:%d:%s", moduleID, idx, gid), gname)
				tb := BorderlessTextInput(c, tok, nBuf, float32(tok.TextBody), false, "组别名称").Bold()
				if tb.Submitted() || (!tb.Focused() && strings.TrimSpace(*nBuf) != gname && strings.TrimSpace(*nBuf) != "") {
					next := cloneRowsSlice(rows)
					if idx < len(next) {
						next[idx]["name"] = strings.TrimSpace(*nBuf)
						v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
					}
				}
			} else {
				ui.Text(c, gname).FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text).SingleLine().Ellipsis("…")
			}
		}

		renderRoleField := func(idx int, gid, role string) {
			if editable {
				rVal := firstNonEmpty(role, "treatment")
				sel := components.Select(c.Key(fmt.Sprintf("gt-role:%s:%d:%s", moduleID, idx, gid)), &rVal)
				StyleSelectQuiet(c, tok, sel)
				sel.Trigger.Children(func() {
					ui.Text(c, groupRoleLabel(rVal)).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).SingleLine()
				})
				sel.Popup(func(panel ui.Element) {
					for _, opt := range []string{"control", "treatment", "comparator", "reference", "vehicle", "positive_control", "blank"} {
						opt := opt
						sel.Item(opt).Children(func() {
							ui.Text(c, groupRoleLabel(opt)).FontSize(float32(tok.TextMeta)).TextColor(tok.Text)
						})
					}
				})
				if sel.Trigger.Changed() && rVal != role {
					next := cloneRowsSlice(rows)
					if idx < len(next) {
						next[idx]["role"] = rVal
						v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
					}
				}
			} else if role != "" {
				groupRoleBadge(c, role)
			} else {
				ui.Text(c, "—").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
			}
		}

		renderCondField := func(idx int, gid, cond string, rowHover bool) {
			if editable {
				cBuf := v.ensureWidgetDraft(fmt.Sprintf("gt_c:%s:%d:%s", moduleID, idx, gid), cond)
				cPh := "—"
				if rowHover || touchMode || cond != "" {
					cPh = "处理条件"
				}
				tb := BorderlessTextInput(c, tok, cBuf, float32(tok.TextMeta), false, cPh).TextColor(tok.TextMuted)
				if tb.Submitted() || (!tb.Focused() && strings.TrimSpace(*cBuf) != strings.TrimSpace(cond)) {
					next := cloneRowsSlice(rows)
					if idx < len(next) {
						next[idx]["condition"] = strings.TrimSpace(*cBuf)
						v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
					}
				}
			} else {
				ui.Text(c, firstNonEmpty(cond, "—")).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).SingleLine().Ellipsis("…")
			}
		}

		renderIntField := func(idx int, gid, draftSuffix, fieldKey, initStr, ph string, width float32, rowHover bool) {
			if editable {
				buf := v.ensureWidgetDraft(fmt.Sprintf("gt_%s:%s:%d:%s", draftSuffix, moduleID, idx, gid), initStr)
				dispPh := "—"
				if rowHover || touchMode || initStr != "" {
					dispPh = ph
				}
				ui.Box(c).Width(width).Shrink(0).Children(func() {
					tb := BorderlessTextInput(c, tok, buf, float32(tok.TextMeta), false, dispPh).FontFeatures("tnum")
					if tb.Submitted() || (!tb.Focused() && strings.TrimSpace(*buf) != initStr) {
						next := cloneRowsSlice(rows)
						if idx < len(next) {
							raw := strings.TrimSpace(*buf)
							if raw == "" {
								delete(next[idx], fieldKey)
							} else if nv, err := strconv.Atoi(raw); err == nil && nv > 0 {
								next[idx][fieldKey] = nv
							}
							v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
						}
					}
				})
			} else {
				ui.Box(c).Width(width).Shrink(0).Children(func() {
					ui.Text(c, firstNonEmpty(initStr, "—")).FontSize(float32(tok.TextMeta)).TextColor(tok.Text).FontFeatures("tnum").SingleLine()
				})
			}
		}

		renderDeleteBtn := func(idx int, gid string, rowHover bool) {
			if !editable {
				return
			}
			delOp := float32(0)
			if rowHover || v.MobileCompact {
				delOp = 1
			}
			delWrap := ui.Box(c.Key(fmt.Sprintf("gt-del:%s:%d:%s", moduleID, idx, gid))).Width(float32(tok.Spacing24)).Shrink(0)
			delWrap.Opacity(delWrap.AnimateTo("gtdel", delOp, theme.MotionMicroFade)).Children(func() {
				if components.IconButton(c, lucide.X(), "删除组别", components.IconButtonCompact).Clicked() {
					next := removeSliceIndex(rows, idx)
					v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
				}
			})
		}

		rowMeta := func(idx int, rm map[string]any) (gid, gname, role, cond, indStr, repStr string, indN, techR float64) {
			gid = firstNonEmpty(textValue(rm, "id"), fmt.Sprintf("g-%d", idx+1))
			gname = firstNonEmpty(textValue(rm, "name"), gid)
			role = textValue(rm, "role")
			cond = textValue(rm, "condition")
			indN, _ = numericValue(rm["independent_n"])
			techR, _ = numericValue(rm["technical_repeats"])
			if techR == 0 {
				techR, _ = numericValue(rm["replicate_count"])
			}
			if indN > 0 {
				indStr = strconv.Itoa(int(indN))
			}
			if techR > 0 {
				repStr = strconv.Itoa(int(techR))
			}
			return
		}

		ui.Column(c).FillWidth().Gap(float32(tok.Spacing4)).Children(func() {
			if len(rows) == 0 {
				ui.Text(c, "暂无实验分组").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
			} else if hasFactors {
				var coreIndices, qcIndices []int
				for idx, rm := range rows {
					if isGroupQCRow(rm, factorCols) {
						qcIndices = append(qcIndices, idx)
					} else {
						coreIndices = append(coreIndices, idx)
					}
				}

				if matrixMode && len(coreIndices) > 0 {
					// Desktop Factor Matrix Header
					ui.Row(c).FillWidth().Padding(0, float32(tok.Spacing4), float32(tok.Spacing4)*0.5, float32(tok.Spacing4)).
						AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
						ui.Box(c).Width(float32(tok.Spacing8)).Shrink(0)
						ui.Text(c, "组别").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).Grow(2).MinWidth(float32(tok.Spacing48) * 1.8)
						for _, f := range factorCols {
							ui.Row(c).Grow(1).MinWidth(float32(tok.Spacing48)).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
								ui.Text(c, f).FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted).SingleLine().Ellipsis("…")
							})
						}
						ui.Box(c).Width(float32(tok.Spacing48)).Shrink(0).Children(func() {
							ui.Text(c, "n").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).SingleLine()
						})
						if hasTechRep {
							ui.Box(c).Width(float32(tok.Spacing48)*1.05).Shrink(0).Children(func() {
								ui.Text(c, "复孔").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).SingleLine()
							})
						}
						if editable {
							ui.Box(c).Width(float32(tok.Spacing24)).Shrink(0)
						}
					})

					for _, idx := range coreIndices {
						idx := idx
						rm := rows[idx]
						gid, gname, role, _, indStr, repStr, _, _ := rowMeta(idx, rm)
						fm, _ := rm["factors"].(map[string]any)
						row := ui.Row(c.Key(fmt.Sprintf("ugt-mrow:%s:%d:%s", moduleID, idx, gid))).FillWidth().
							Padding(float32(tok.Spacing4), float32(tok.Spacing4)).
							Radius(float32(tok.ControlRadius)).
							AlignItems(ui.Center).Gap(float32(tok.Spacing8))
						if touchMode {
							row.MinHeight(float32(tok.Spacing32) + float32(tok.Spacing8))
						}
						rowHover := row.Hovered()
						if rowHover {
							row.Background(tok.Text.Alpha(0.03))
						}
						row.Children(func() {
							dotColor := plateui.GroupColorIndexed(gid, idxMap, dark)
							ui.Box(c).Size(float32(tok.Spacing8), float32(tok.Spacing8)).
								Radius(float32(tok.ControlRadius)).Shrink(0).Background(dotColor)
							ui.Row(c).Grow(2).MinWidth(float32(tok.Spacing48)*1.8).AlignItems(ui.Center).Gap(float32(tok.Spacing4)).Children(func() {
								ui.Box(c).Grow(1).MinWidth(0).Children(func() {
									renderNameField(idx, gid, gname)
								})
								if role == "control" || role == "vehicle" {
									ui.Text(c, groupRoleLabel(role)).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).Shrink(0).SingleLine()
								}
							})
							for _, f := range factorCols {
								f := f
								var raw any
								if fm != nil {
									raw = fm[f]
								}
								state, disp := classifyFactorValue(raw)
								cell := ui.Row(c.Key(fmt.Sprintf("ugt-fcell:%s:%d:%s:%s", moduleID, idx, gid, f))).
									Grow(1).MinWidth(float32(tok.Spacing48)).
									Justify(ui.Center).AlignItems(ui.Center)
								cell.Children(func() {
									if editable && (state == "present" || state == "absent") {
										btn := ui.ButtonBase(c.Key(fmt.Sprintf("ugt-ftog:%s:%d:%s:%s", moduleID, idx, gid, f))).
											Padding(float32(tok.Spacing4), float32(tok.Spacing8)).
											Radius(float32(tok.ControlRadius)).
											Label(fmt.Sprintf("%s %s", gname, f))
										if btn.Hovered() {
											btn.Background(tok.Elevated)
										}
										btn.Children(func() {
											if state == "present" {
												ui.Box(c).Size(float32(tok.Spacing8), float32(tok.Spacing8)).
													Radius(float32(tok.PillRadius)).Background(tok.Accent)
											} else {
												ui.Text(c, "—").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted.Alpha(0.55)).SingleLine()
											}
										})
										if btn.Clicked() {
											next := cloneRowsSlice(rows)
											if idx < len(next) {
												nf := cloneRowFactorsMap(next[idx])
												nf[f] = state == "absent"
												next[idx]["factors"] = nf
												v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
											}
										}
									} else {
										switch state {
										case "present":
											ui.Box(c).Size(float32(tok.Spacing8), float32(tok.Spacing8)).
												Radius(float32(tok.PillRadius)).Background(tok.Accent)
										case "value":
											ui.Row(c).Padding(0, float32(tok.Spacing8)).
												Radius(float32(tok.ControlRadius)).
												Background(tok.Elevated).
												Border(1, tok.Border.Alpha(0.75)).
												AlignItems(ui.Center).Children(func() {
												ui.Text(c, disp).FontSize(float32(tok.TextMeta)).TextColor(tok.Text).FontFeatures("tnum").SingleLine()
											})
										default:
											ui.Text(c, "—").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted.Alpha(0.55)).SingleLine()
										}
									}
								})
							}
							renderIntField(idx, gid, "n", "independent_n", indStr, "n", float32(tok.Spacing48), rowHover)
							if hasTechRep {
								renderIntField(idx, gid, "rep", "technical_repeats", repStr, "复孔", float32(tok.Spacing48)*1.05, rowHover)
							}
							renderDeleteBtn(idx, gid, rowHover)
						})
					}
				} else if len(coreIndices) > 0 {
					// Compact or >5 factors: clean 2-line factor chip rows
					for _, idx := range coreIndices {
						idx := idx
						rm := rows[idx]
						gid, gname, role, cond, indStr, repStr, indN, techR := rowMeta(idx, rm)
						fm, _ := rm["factors"].(map[string]any)
						row := ui.Row(c.Key(fmt.Sprintf("ugt-crow:%s:%d:%s", moduleID, idx, gid))).FillWidth().
							Padding(float32(tok.Spacing4), float32(tok.Spacing4)).
							Radius(float32(tok.ControlRadius)).
							AlignItems(ui.Center).Gap(float32(tok.Spacing8))
						if touchMode {
							row.MinHeight(float32(tok.Spacing32) + float32(tok.Spacing8))
						}
						rowHover := row.Hovered()
						if rowHover {
							row.Background(tok.Text.Alpha(0.03))
						}
						row.Children(func() {
							dotColor := plateui.GroupColorIndexed(gid, idxMap, dark)
							ui.Box(c).Size(float32(tok.Spacing8), float32(tok.Spacing8)).
								Radius(float32(tok.ControlRadius)).Shrink(0).Background(dotColor)
							ui.Column(c).Grow(1).MinWidth(0).Gap(float32(tok.Spacing4)*0.5).Children(func() {
								ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(float32(tok.Spacing4)).Children(func() {
									ui.Box(c).Grow(1).MinWidth(0).Children(func() {
										renderNameField(idx, gid, gname)
									})
									if role == "control" || role == "vehicle" {
										ui.Text(c, groupRoleLabel(role)).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).Shrink(0).SingleLine()
									}
									nBadge := "—"
									if indN > 0 && techR > 0 {
										nBadge = fmt.Sprintf("n=%d×%d", int(indN), int(techR))
									} else if indN > 0 {
										nBadge = fmt.Sprintf("n=%d", int(indN))
									} else if techR > 0 {
										nBadge = fmt.Sprintf("%d复孔", int(techR))
									}
									if editable {
										ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(float32(tok.Spacing4) * 0.5).Children(func() {
											if indStr != "" || rowHover || touchMode {
												ui.Text(c, "n=").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).FontFeatures("tnum")
											}
											renderIntField(idx, gid, "n", "independent_n", indStr, "n", float32(tok.Spacing24)+float32(tok.Spacing4), rowHover)
										})
									} else {
										ui.Text(c, nBadge).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).FontFeatures("tnum").Shrink(0).SingleLine()
									}
								})
								// Active factor chips
								var activeChips []string
								for _, f := range factorCols {
									var raw any
									if fm != nil {
										raw = fm[f]
									}
									state, disp := classifyFactorValue(raw)
									switch state {
									case "present":
										activeChips = append(activeChips, f)
									case "value":
										activeChips = append(activeChips, f+" "+disp)
									}
								}
								ui.Row(c).FillWidth().Wrap().Gap(float32(tok.Spacing4)).Children(func() {
									if len(activeChips) == 0 {
										fallback := firstNonEmpty(cond, "基准 / 无添加")
										ui.Text(c, fallback).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).SingleLine().Ellipsis("…")
									} else {
										for _, chip := range activeChips {
											ui.Row(c).Padding(0, float32(tok.Spacing8)).
												Radius(float32(tok.ControlRadius)).
												Background(tok.Elevated).
												Border(1, tok.Border.Alpha(0.7)).Children(func() {
												ui.Text(c, chip).FontSize(float32(tok.TextMeta)).TextColor(tok.Text).FontFeatures("tnum").SingleLine()
											})
										}
									}
								})
							})
							_ = repStr
							renderDeleteBtn(idx, gid, rowHover)
						})
					}
				}

				// Hairline-separated QC & Calibration Footer
				if len(qcIndices) > 0 {
					ui.Box(c).FillWidth().Padding(float32(tok.Spacing4), 0).Children(func() {
						ui.Box(c).FillWidth().Height(1).Background(tok.Border.Alpha(0.55))
					})
					ui.Row(c).FillWidth().Padding(0, float32(tok.Spacing4)).AlignItems(ui.Center).Children(func() {
						ui.Text(c, fmt.Sprintf("质控与校准（%d）", len(qcIndices))).
							FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted)
					})
					for _, idx := range qcIndices {
						idx := idx
						rm := rows[idx]
						gid, gname, role, cond, indStr, _, indN, _ := rowMeta(idx, rm)
						row := ui.Row(c.Key(fmt.Sprintf("ugt-qrow:%s:%d:%s", moduleID, idx, gid))).FillWidth().
							Padding(float32(tok.Spacing4), float32(tok.Spacing4)).
							Radius(float32(tok.ControlRadius)).
							AlignItems(ui.Center).Gap(float32(tok.Spacing8))
						if touchMode {
							row.MinHeight(float32(tok.Spacing32) + float32(tok.Spacing8))
						}
						rowHover := row.Hovered()
						if rowHover {
							row.Background(tok.Text.Alpha(0.03))
						}
						row.Children(func() {
							dotColor := plateui.GroupColorIndexed(gid, idxMap, dark)
							ui.Box(c).Size(float32(tok.Spacing8), float32(tok.Spacing8)).
								Radius(float32(tok.ControlRadius)).Shrink(0).Background(dotColor)
							if compact {
								ui.Column(c).Grow(1).MinWidth(0).Gap(float32(tok.Spacing4)*0.5).Children(func() {
									ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(float32(tok.Spacing4)).Children(func() {
										ui.Box(c).Grow(1).MinWidth(0).Children(func() {
											renderNameField(idx, gid, gname)
										})
										ui.Box(c).Shrink(0).Children(func() {
											renderRoleField(idx, gid, role)
										})
										if indN > 0 || editable {
											ui.Text(c, fmt.Sprintf("n=%s", firstNonEmpty(indStr, "—"))).
												FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).FontFeatures("tnum").Shrink(0)
										}
									})
									if cond != "" || rowHover {
										ui.Box(c).FillWidth().Children(func() {
											renderCondField(idx, gid, cond, rowHover)
										})
									}
								})
							} else {
								ui.Box(c).Grow(2).MinWidth(float32(tok.Spacing48) * 1.6).Children(func() {
									renderNameField(idx, gid, gname)
								})
								ui.Box(c).Width(float32(tok.Spacing48) * 1.8).Shrink(0).Children(func() {
									renderRoleField(idx, gid, role)
								})
								ui.Box(c).Grow(2).MinWidth(float32(tok.Spacing48) * 1.6).Children(func() {
									renderCondField(idx, gid, cond, rowHover)
								})
								if indN > 0 || editable {
									renderIntField(idx, gid, "n", "independent_n", indStr, "n", float32(tok.Spacing48), rowHover)
								} else {
									ui.Box(c).Width(float32(tok.Spacing48)).Shrink(0)
								}
							}
							renderDeleteBtn(idx, gid, rowHover)
						})
					}
				}
			} else {
				// Legacy condition-only group_table (auto-hides empty 复孔 column)
				if !compact {
					ui.Row(c).FillWidth().Padding(0, float32(tok.Spacing4), float32(tok.Spacing4)*0.5, float32(tok.Spacing4)).
						AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
						ui.Box(c).Width(float32(tok.Spacing8)).Shrink(0)
						ui.Text(c, "组别").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).Grow(2).MinWidth(float32(tok.Spacing48) * 1.6)
						ui.Text(c, "角色").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).Width(float32(tok.Spacing48) * 1.8).Shrink(0)
						ui.Text(c, "处理条件").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).Grow(2).MinWidth(float32(tok.Spacing48) * 1.6)
						ui.Text(c, "n").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).Width(float32(tok.Spacing48) * 0.95).Shrink(0)
						if hasTechRep {
							ui.Text(c, "复孔").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).Width(float32(tok.Spacing48) * 1.05).Shrink(0)
						}
						if editable {
							ui.Box(c).Width(float32(tok.Spacing24)).Shrink(0)
						}
					})
				}

				for idx, rm := range rows {
					idx, rm := idx, rm
					gid, gname, role, cond, indStr, repStr, indN, techR := rowMeta(idx, rm)
					row := ui.Row(c.Key(fmt.Sprintf("ugt-row:%s:%d:%s", moduleID, idx, gid))).FillWidth().
						Padding(float32(tok.Spacing4), float32(tok.Spacing4)).
						Radius(float32(tok.ControlRadius)).
						AlignItems(ui.Center).Gap(float32(tok.Spacing8))
					if touchMode {
						row.MinHeight(float32(tok.Spacing32) + float32(tok.Spacing8))
					}
					rowHover := row.Hovered()
					if rowHover {
						row.Background(tok.Text.Alpha(0.03))
					}
					row.Children(func() {
						dotColor := plateui.GroupColorIndexed(gid, idxMap, dark)
						ui.Box(c).Size(float32(tok.Spacing8), float32(tok.Spacing8)).
							Radius(float32(tok.ControlRadius)).Shrink(0).Background(dotColor)
						if compact {
							ui.Column(c).Grow(1).MinWidth(0).Gap(float32(tok.Spacing4)*0.5).Children(func() {
								ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(float32(tok.Spacing4)).Children(func() {
									ui.Box(c).Grow(1).MinWidth(0).Children(func() {
										renderNameField(idx, gid, gname)
									})
									ui.Box(c).Shrink(0).Children(func() {
										renderRoleField(idx, gid, role)
									})
									nBadge := "—"
									if indN > 0 && techR > 0 {
										nBadge = fmt.Sprintf("n=%d×%d", int(indN), int(techR))
									} else if indN > 0 {
										nBadge = fmt.Sprintf("n=%d", int(indN))
									} else if techR > 0 {
										nBadge = fmt.Sprintf("%d复孔", int(techR))
									}
									if editable {
										ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(float32(tok.Spacing4) * 0.5).Children(func() {
											if indStr != "" || rowHover || touchMode {
												ui.Text(c, "n=").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).FontFeatures("tnum")
											}
											renderIntField(idx, gid, "n", "independent_n", indStr, "n", float32(tok.Spacing24)+float32(tok.Spacing4), rowHover)
										})
									} else {
										ui.Text(c, nBadge).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).FontFeatures("tnum").Shrink(0).SingleLine()
									}
								})
								if cond != "" || rowHover || (editable && touchMode) {
									ui.Box(c).FillWidth().Children(func() {
										renderCondField(idx, gid, cond, rowHover)
									})
								}
							})
						} else {
							ui.Box(c).Grow(2).MinWidth(float32(tok.Spacing48) * 1.6).Children(func() {
								renderNameField(idx, gid, gname)
							})
							ui.Box(c).Width(float32(tok.Spacing48) * 1.8).Shrink(0).Children(func() {
								renderRoleField(idx, gid, role)
							})
							ui.Box(c).Grow(2).MinWidth(float32(tok.Spacing48) * 1.6).Children(func() {
								renderCondField(idx, gid, cond, rowHover)
							})
							renderIntField(idx, gid, "n", "independent_n", indStr, "n", float32(tok.Spacing48)*0.95, rowHover)
							if hasTechRep {
								renderIntField(idx, gid, "rep", "technical_repeats", repStr, "复孔", float32(tok.Spacing48)*1.05, rowHover)
							}
						}
						renderDeleteBtn(idx, gid, rowHover)
					})
				}
			}

			if editable {
				ui.Row(c).FillWidth().Justify(ui.Start).Padding(float32(tok.Spacing4)*0.5, 0, 0, 0).Children(func() {
					if components.Button(c, "+ 添加组", components.ButtonGhost).Clicked() {
						next := cloneRowsSlice(rows)
						n := len(next) + 1
						newRow := map[string]any{
							"id":   fmt.Sprintf("g-%d", n),
							"name": fmt.Sprintf("分组 %d", n),
							"role": "treatment",
						}
						if len(factorCols) > 0 {
							fm := map[string]any{}
							for _, f := range factorCols {
								fm[f] = false
							}
							newRow["factors"] = fm
						}
						next = append(next, newRow)
						v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
					}
				})
			}
		})
	})
}

func groupRoleBadge(c *ui.Context, role string) {
	switch role {
	case "treatment":
		components.Badge(c, groupRoleLabel(role), components.BadgeOptions{Tone: components.BadgeAccent})
	default:
		components.Badge(c, groupRoleLabel(role))
	}
}

func groupRoleLabel(role string) string {
	switch role {
	case "control":
		return "对照组"
	case "treatment":
		return "处理组"
	case "comparator", "positive_control":
		return "阳性对照"
	case "negative_control":
		return "阴性对照"
	case "blank":
		return "空白组"
	case "vehicle":
		return "溶剂对照"
	case "reference":
		return "参照组"
	case "standard":
		return "标准品"
	case "ntc":
		return "无模板对照"
	default:
		return role
	}
}

func (v *View) renderParamTable(c *ui.Context, data map[string]any) {
	t := c.Theme()
	tok := theme.GetTokens(t)
	moduleID := textValue(data, "id")
	title := firstNonEmpty(textValue(data, "title"), "实验条件")
	editableDesign := v.Mode == ModeDesign && !v.ReadOnly && v.Can(PermDocumentEdit)
	interactiveRun := v.Mode == ModeRun && !v.ReadOnly
	rows := mapSlice(data["rows"])

	if v.UnifiedLive {
		v.renderUnifiedParamTable(c, tok, moduleID, title, rows, editableDesign)
		return
	}

	moduleCardFrame(v, c, lucide.SlidersHorizontal(), title, fmt.Sprintf("%d 项参数", len(rows)), nil, func() {
		ui.Column(c).FillWidth().Gap(float32(tok.Spacing8)).Children(func() {
			pCols := []ui.TableColumn{
				{ID: "param", Title: "参数", MinWidth: 160},
				{ID: "planned", Title: "计划值", Width: float32(tok.Spacing48) * 2.5, Align: ui.End},
			}
			if v.Mode == ModeRun {
				pCols = append(pCols, ui.TableColumn{ID: "actual", Title: "实测 / 记录", Width: float32(tok.Spacing48) * 3.8})
			} else if editableDesign {
				pCols = append(pCols, ui.TableColumn{ID: "act", Title: "", Width: float32(tok.Spacing32) + float32(tok.Spacing8), Fixed: true})
			}
			components.Table(c, nil, pCols, func() {
				for idx, rm := range rows {
					idx, rm := idx, rm
					key := firstNonEmpty(textValue(rm, "key"), fmt.Sprintf("p-%d", idx))
					label := firstNonEmpty(textValue(rm, "label"), key)
					unit := textValue(rm, "unit")
					note := textValue(rm, "note")
					valStr := formatAnyValue(rm["value"])
					recActual, hasRA := rm["record_actual"].(bool)
					allowActual := !hasRA || recActual

					components.TableRow(c, idx, label, false, func(col int) {
						switch col {
						case 0:
							ui.Column(c).FillWidth().Gap(float32(tok.Spacing4)*0.5).Children(func() {
								ui.Text(c, label).FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text)
								if note != "" {
									ui.Text(c, note).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
								}
							})
						case 1:
							plannedDisplay := valStr
							if unit != "" {
								plannedDisplay += " " + unit
							}
							ui.Text(c, plannedDisplay).FontSize(float32(tok.TextData)).Bold().TextColor(tok.Text).FontFeatures("tnum")
						case 2:
							if v.Mode == ModeRun {
								stateKey := v.StepID + ":" + moduleID + ":" + key
								recorded := v.ActualParams[stateKey]
								if recorded == "" {
									recorded = v.ActualParams[key]
								}
								if allowActual && interactiveRun {
									buf := v.ensureWidgetDraft("pt:"+stateKey, recorded)
									ui.Row(c).FillWidth().Gap(float32(tok.Spacing4)).AlignItems(ui.Center).Children(func() {
										ui.Box(c).FillWidth().Children(func() {
											components.TextBox(c, buf, components.TextBoxOptions{}).Placeholder(firstNonEmpty(unit, "实测值"))
										})
										if components.Button(c, "记录", components.ButtonSecondary).Clicked() && strings.TrimSpace(*buf) != "" {
											if v.OnRecordActualParam != nil {
												v.OnRecordActualParam(v.StepID, moduleID, key, strings.TrimSpace(*buf), unit)
											}
										}
									})
								} else if recorded != "" {
									disp := strings.TrimSpace(recorded)
									if unit != "" && !strings.HasSuffix(disp, unit) {
										disp += " " + unit
									}
									components.Badge(c, "实测 "+disp, components.BadgeOptions{Tone: components.BadgeSuccess})
								} else {
									ui.Text(c, "—").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
								}
							} else if editableDesign {
								delBtn := components.IconButton(c, lucide.Trash(), "删除参数", components.IconButtonCompact)
								components.Tooltip(c, delBtn, "删除此参数项")
								if delBtn.Clicked() {
									next := removeSliceIndex(rows, idx)
									v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
								}
							}
						}
					})
				}
			})

			if editableDesign {
				newLabel := v.ensureWidgetDraft("pt:"+moduleID+":label", "")
				newVal := v.ensureWidgetDraft("pt:"+moduleID+":val", "")
				newUnit := v.ensureWidgetDraft("pt:"+moduleID+":unit", "")
				if isMobileAsterdocViewport(c, v) {
					ui.Column(c).FillWidth().Gap(float32(tok.Spacing8)).Padding(float32(tok.Spacing8), 0, 0, 0).Children(func() {
						components.TextBox(c, newLabel, components.TextBoxOptions{}).Placeholder("新参数名（如 OD600）").FillWidth()
						ui.Row(c).FillWidth().Gap(float32(tok.Spacing8)).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Grow(1).MinWidth(0).Children(func() {
								components.TextBox(c, newVal, components.TextBoxOptions{}).Placeholder("计划值").FillWidth()
							})
							ui.Box(c).Width(float32(tok.Spacing48)*1.5).Children(func() {
								components.TextBox(c, newUnit, components.TextBoxOptions{}).Placeholder("单位").FillWidth()
							})
							if components.Button(c, "添加参数", components.ButtonSecondary).Shrink(0).Clicked() &&
								strings.TrimSpace(*newLabel) != "" && strings.TrimSpace(*newVal) != "" {
								next := append([]map[string]any{}, rows...)
								var typedVal any = strings.TrimSpace(*newVal)
								if f, err := strconv.ParseFloat(strings.TrimSpace(*newVal), 64); err == nil {
									typedVal = f
								}
								rowObj := map[string]any{
									"key":           sanitizeIDFrag(*newLabel),
									"label":         strings.TrimSpace(*newLabel),
									"value":         typedVal,
									"record_actual": true,
								}
								if strings.TrimSpace(*newUnit) != "" {
									rowObj["unit"] = strings.TrimSpace(*newUnit)
								}
								next = append(next, rowObj)
								v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
								*newLabel = ""
								*newVal = ""
								*newUnit = ""
							}
						})
					})
				} else {
					ui.Row(c).FillWidth().Gap(float32(tok.Spacing8)).Padding(float32(tok.Spacing8), 0, 0, 0).
						AlignItems(ui.Center).Children(func() {
						ui.Box(c).FillWidth().Children(func() {
							components.TextBox(c, newLabel, components.TextBoxOptions{}).Placeholder("新参数名（如 OD600）")
						})
						ui.Box(c).Width(float32(tok.Spacing48)*2).Children(func() {
							components.TextBox(c, newVal, components.TextBoxOptions{}).Placeholder("计划值")
						})
						ui.Box(c).Width(float32(tok.Spacing48)*1.5).Children(func() {
							components.TextBox(c, newUnit, components.TextBoxOptions{}).Placeholder("单位")
						})
						if components.Button(c, "添加参数", components.ButtonSecondary).Clicked() &&
							strings.TrimSpace(*newLabel) != "" && strings.TrimSpace(*newVal) != "" {
							next := append([]map[string]any{}, rows...)
							var typedVal any = strings.TrimSpace(*newVal)
							if f, err := strconv.ParseFloat(strings.TrimSpace(*newVal), 64); err == nil {
								typedVal = f
							}
							rowObj := map[string]any{
								"key":           sanitizeIDFrag(*newLabel),
								"label":         strings.TrimSpace(*newLabel),
								"value":         typedVal,
								"record_actual": true,
							}
							if strings.TrimSpace(*newUnit) != "" {
								rowObj["unit"] = strings.TrimSpace(*newUnit)
							}
							next = append(next, rowObj)
							v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
							*newLabel = ""
							*newVal = ""
							*newUnit = ""
						}
					})
				}
			}
		})
	})
}

func (v *View) renderUnifiedParamTable(c *ui.Context, tok theme.Tokens, moduleID, title string, rows []map[string]any, editableDesign bool) {
	// Compact Instrument Spec Grid: muted labels on top, tight bold value+unit below,
	// with click-to-edit inline tiles and full-width rows for long optical/instrument specs.
	renderUnifiedModuleShell(v, c, lucide.SlidersHorizontal(), moduleID, title, fmt.Sprintf("%d 项", len(rows)), editableDesign, nil, func() {
		editingKeyPtr := v.ensureWidgetDraft("pt_editing:"+moduleID, "")
		touchMode := v.MobileCompact || isMobileAsterdocViewport(c, v)
		vw, _ := c.Size()
		colsPerRow := 3
		if v.inPairedRow || touchMode || (vw > 0 && vw < 640) {
			colsPerRow = 2
		}
		if vw > 0 && vw < 340 {
			colsPerRow = 1
		}

		var shortIdxs, longIdxs []int
		for idx, rm := range rows {
			valStr := formatAnyValue(rm["value"])
			if len([]rune(valStr)) > 14 {
				longIdxs = append(longIdxs, idx)
			} else {
				shortIdxs = append(shortIdxs, idx)
			}
		}

		renderTile := func(idx int) {
			rm := rows[idx]
			key := firstNonEmpty(textValue(rm, "key"), fmt.Sprintf("p-%d", idx))
			label := firstNonEmpty(textValue(rm, "label"), key)
			unit := textValue(rm, "unit")
			valStr := formatAnyValue(rm["value"])
			actualStr := formatAnyValue(rm["actual"])
			if actualStr == "" && v.ActualParams != nil {
				actualStr = v.ActualParams[key]
			}
			pantryCode := firstNonEmpty(textValue(rm, "pantry_code"), textValue(rm, "reagent_code"), textValue(rm, "location_code"))
			locText := ""
			if pantryCode != "" && v.PantryLocationMap != nil {
				locText = v.PantryLocationMap[pantryCode]
			}
			devOpenPtr := v.ensureWidgetBool(fmt.Sprintf("pt_dev:%s:%s", moduleID, key))
			if actualStr != "" {
				*devOpenPtr = true
			}
			isEditingTile := editableDesign && *editingKeyPtr == key

			tile := ui.Column(c.Key(fmt.Sprintf("live-pt:%s:%d:%s", moduleID, idx, key))).
				Grow(1).MinWidth(0).
				Padding(float32(tok.Spacing8), float32(tok.Spacing4)).
				Radius(float32(tok.ControlRadius)).
				Background(ui.Transparent).
				Gap(float32(tok.Spacing4))
			if isEditingTile {
				tile.Background(tok.Surface).Border(1, tok.Accent.Alpha(0.45)).
					Padding(float32(tok.Spacing8), float32(tok.Spacing8))
			}
			tileHover := tile.Hovered()
			if tileHover && !isEditingTile {
				tile.Background(tok.GhostHover)
			}

			tile.Children(func() {
				// Top row: muted label + optional pantry + hover/active actions
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(float32(tok.Spacing4)).Children(func() {
					ui.Text(c, label).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).
						SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
					if locText != "" {
						locBtn := ui.ButtonBase(c).Padding(0, float32(tok.Spacing4)).
							Radius(float32(tok.ControlRadius)).Background(tok.AccentSoftBg).Shrink(0)
						locBtn.Children(func() {
							ui.Text(c, locText).FontSize(float32(tok.TextMeta)).TextColor(tok.Accent).SingleLine()
						})
						if locBtn.Clicked() && v.OnLocatePantryCode != nil {
							v.OnLocatePantryCode(pantryCode)
						}
					}
					if !*devOpenPtr && !v.ReadOnly && (tileHover || touchMode || v.Mode == ModeProtocol) {
						if components.Button(c, "记偏离", components.ButtonGhost).Clicked() {
							*devOpenPtr = true
						}
					}
					if editableDesign && len(rows) > 1 && (tileHover || isEditingTile || touchMode) {
						if components.IconButton(c, lucide.X(), "删除参数", components.IconButtonCompact).Clicked() {
							if *editingKeyPtr == key {
								*editingKeyPtr = ""
							}
							next := removeSliceIndex(rows, idx)
							v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
						}
					}
				})

				// Main value + unit (hero) OR compact inline editor when clicked
				if isEditingTile {
					ui.Column(c).FillWidth().Gap(float32(tok.Spacing4)).Children(func() {
						lblBuf := v.ensureWidgetDraft(fmt.Sprintf("pt_lbl:%s:%d:%s", moduleID, idx, key), label)
						ti := BorderlessTextInput(c, tok, lblBuf, float32(tok.TextMeta), false, "参数名")
						if ti.Submitted() || (!ti.Focused() && strings.TrimSpace(*lblBuf) != label && strings.TrimSpace(*lblBuf) != "") {
							next := cloneRowsSlice(rows)
							if idx < len(next) {
								next[idx]["label"] = strings.TrimSpace(*lblBuf)
								v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
							}
						}
						ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(float32(tok.Spacing4)).Children(func() {
							valBuf := v.ensureWidgetDraft(fmt.Sprintf("pt_v:%s:%d:%s", moduleID, idx, key), valStr)
							ui.Box(c).Grow(1).MinWidth(0).Children(func() {
								tb := BorderlessTextInput(c, tok, valBuf, float32(tok.TextData), true, "设定值").FontFeatures("tnum")
								if tb.Submitted() || (!tb.Focused() && strings.TrimSpace(*valBuf) != valStr) {
									next := cloneRowsSlice(rows)
									if idx < len(next) {
										raw := strings.TrimSpace(*valBuf)
										if num, err := strconv.ParseFloat(raw, 64); err == nil {
											next[idx]["value"] = num
										} else {
											next[idx]["value"] = raw
										}
										v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
									}
								}
							})
							dispUnit := DisplayUnit(unit)
							unitBuf := v.ensureWidgetDraft(fmt.Sprintf("pt_u:%s:%d:%s", moduleID, idx, key), dispUnit)
							ui.Box(c).Width(float32(tok.Spacing48)*1.25).Shrink(0).Children(func() {
								tb := BorderlessTextInput(c, tok, unitBuf, float32(tok.TextMeta), false, "单位").TextColor(tok.TextMuted)
								if !tb.Focused() && *unitBuf != dispUnit {
									*unitBuf = dispUnit
								}
								if tb.Submitted() || (!tb.Focused() && strings.TrimSpace(*unitBuf) != dispUnit) {
									next := cloneRowsSlice(rows)
									if idx < len(next) {
										next[idx]["unit"] = normalizeUnitSymbol(strings.TrimSpace(*unitBuf))
										v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
									}
								}
							})
							if components.IconButton(c, lucide.Check(), "完成编辑", components.IconButtonCompact).Clicked() {
								*editingKeyPtr = ""
							}
						})
					})
				} else {
					disp := firstNonEmpty(valStr, "—")
					if unit != "" && valStr != "" {
						disp += " " + DisplayUnit(unit)
					}
					if editableDesign {
						valBtn := ui.ButtonBase(c.Key(fmt.Sprintf("pt-val-btn:%s:%d:%s", moduleID, idx, key))).
							FillWidth().AlignItems(ui.Start).Label(label + " " + disp)
						valBtn.Children(func() {
							ui.Text(c, disp).FontSize(float32(tok.TextSection)).Bold().TextColor(tok.Text).
								FontFeatures("tnum").SingleLine().Ellipsis("…")
						})
						if valBtn.Clicked() {
							*editingKeyPtr = key
						}
					} else {
						ui.Text(c, disp).FontSize(float32(tok.TextSection)).Bold().TextColor(tok.Text).
							FontFeatures("tnum").SingleLine().Ellipsis("…")
					}
				}

				// Deviation row (shown only when opened or already recorded)
				if *devOpenPtr {
					actBuf := v.ensureWidgetDraft(fmt.Sprintf("pt_act:%s:%d:%s", moduleID, idx, key), actualStr)
					if !v.ReadOnly {
						ui.Row(c.Key("pt-dev-box:"+moduleID+":"+key)).FillWidth().AlignItems(ui.Center).Gap(float32(tok.Spacing4)).
							Padding(0, float32(tok.Spacing4)).Radius(float32(tok.ControlRadius)).Background(tok.WarningBg).Children(func() {
							ui.Text(c, "实测").FontSize(float32(tok.TextMeta)).TextColor(tok.WarningText).Shrink(0)
							ui.Box(c).Grow(1).MinWidth(0).Children(func() {
								tb := BorderlessTextInput(c, tok, actBuf, float32(tok.TextMeta), false, "偏离值").FontFeatures("tnum")
								if tb.Submitted() || (!tb.Focused() && strings.TrimSpace(*actBuf) != actualStr) {
									next := cloneRowsSlice(rows)
									if idx < len(next) {
										trimmed := strings.TrimSpace(*actBuf)
										if trimmed == "" {
											delete(next[idx], "actual")
											*devOpenPtr = false
										} else if num, err := strconv.ParseFloat(trimmed, 64); err == nil {
											next[idx]["actual"] = num
										} else {
											next[idx]["actual"] = trimmed
										}
										v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
										if v.OnRecordActualParam != nil && trimmed != "" {
											v.OnRecordActualParam(v.StepID, moduleID, key, trimmed, unit)
										}
									}
								}
							})
						})
					} else if actualStr != "" {
						ui.Row(c).Padding(0, float32(tok.Spacing4)).Radius(float32(tok.ControlRadius)).Background(tok.WarningBg).Children(func() {
							ui.Text(c, "实测 "+actualStr+" "+DisplayUnit(unit)).FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.WarningText).FontFeatures("tnum").SingleLine()
						})
					}
				}
			})
		}

		ui.Column(c).FillWidth().Gap(float32(tok.Spacing4)).Children(func() {
			for i := 0; i < len(shortIdxs); i += colsPerRow {
				if i > 0 {
					ui.Box(c).FillWidth().Height(1).Background(tok.BorderSubtle)
				}
				end := i + colsPerRow
				if end > len(shortIdxs) {
					end = len(shortIdxs)
				}
				ui.Row(c).FillWidth().AlignItems(ui.Stretch).Gap(float32(tok.Spacing12)).Children(func() {
					for j := i; j < end; j++ {
						renderTile(shortIdxs[j])
					}
					for pad := end - i; pad < colsPerRow; pad++ {
						ui.Box(c).Grow(1).MinWidth(0)
					}
				})
			}

			for li, idx := range longIdxs {
				if li > 0 || len(shortIdxs) > 0 {
					ui.Box(c).FillWidth().Height(1).Background(tok.BorderSubtle)
				}
				rm := rows[idx]
				key := firstNonEmpty(textValue(rm, "key"), fmt.Sprintf("p-%d", idx))
				label := firstNonEmpty(textValue(rm, "label"), key)
				unit := textValue(rm, "unit")
				valStr := formatAnyValue(rm["value"])
				disp := firstNonEmpty(valStr, "—")
				if unit != "" && valStr != "" {
					disp += " " + DisplayUnit(unit)
				}
				isEditing := editableDesign && *editingKeyPtr == key
				ui.Row(c.Key(fmt.Sprintf("live-pt-long:%s:%d:%s", moduleID, idx, key))).FillWidth().
					Padding(float32(tok.Spacing4), float32(tok.Spacing4)).AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
					ui.Text(c, label).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).
						SingleLine().Ellipsis("…").Grow(1).MinWidth(float32(tok.Spacing48) * 1.8)
					if isEditing {
						valBuf := v.ensureWidgetDraft(fmt.Sprintf("pt_v:%s:%d:%s", moduleID, idx, key), valStr)
						ui.Box(c).Grow(2).MinWidth(0).Children(func() {
							tb := BorderlessTextInput(c, tok, valBuf, float32(tok.TextData), true, "设定值").FontFeatures("tnum")
							if tb.Submitted() || (!tb.Focused() && strings.TrimSpace(*valBuf) != valStr) {
								next := cloneRowsSlice(rows)
								if idx < len(next) {
									next[idx]["value"] = strings.TrimSpace(*valBuf)
									v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
								}
							}
						})
						if components.IconButton(c, lucide.Check(), "完成编辑", components.IconButtonCompact).Clicked() {
							*editingKeyPtr = ""
						}
					} else if editableDesign {
						valBtn := ui.ButtonBase(c.Key(fmt.Sprintf("pt-lval-btn:%s:%d:%s", moduleID, idx, key))).
							Shrink(0).Label(disp)
						valBtn.Children(func() {
							ui.Text(c, disp).FontSize(float32(tok.TextData)).Bold().TextColor(tok.Text).FontFeatures("tnum").SingleLine().Ellipsis("…")
						})
						if valBtn.Clicked() {
							*editingKeyPtr = key
						}
					} else {
						ui.Text(c, disp).FontSize(float32(tok.TextData)).Bold().TextColor(tok.Text).FontFeatures("tnum").SingleLine().Ellipsis("…")
					}
				})
			}

			if editableDesign {
				ui.Row(c).FillWidth().Justify(ui.Start).Children(func() {
					if components.Button(c, "+ 添加参数", components.ButtonGhost).Clicked() {
						next := cloneRowsSlice(rows)
						n := len(next) + 1
						newKey := fmt.Sprintf("param_%d", n)
						next = append(next, map[string]any{
							"key":           newKey,
							"label":         fmt.Sprintf("参数 %d", n),
							"value":         "",
							"unit":          "",
							"record_actual": true,
						})
						*editingKeyPtr = newKey
						v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
					}
				})
			}
		})
	})
}

func (v *View) renderUnifiedDataTable(c *ui.Context, tok theme.Tokens, dark bool, data map[string]any, editableDesign bool) {
	moduleID := textValue(data, "id")
	title := firstNonEmpty(textValue(data, "title"), "数据表")
	cols := mapSlice(data["columns"])
	authoredRows := mapSlice(data["rows"])
	containerRef := textValue(data, "container_ref")
	sourceRef := textValue(data, "source_ref")

	pl, _ := v.findPlate(containerRef)
	if pl == nil && sourceRef != "" && strings.HasPrefix(sourceRef, "@plate.") {
		pl, _ = v.findPlate(strings.TrimPrefix(sourceRef, "@plate."))
	}
	if pl == nil && v.Doc != nil {
		// Fall back to first plate in doc when matrix layout requested
		for _, m := range flattenAllDocModules(v.Doc) {
			if m.Kind == "plate" && m.Plate != nil {
				pl = m.Plate
				break
			}
		}
	}
	var geom Geometry
	hasGeom := false
	if pl != nil {
		geom, hasGeom = geometryForPlate(pl.Format, pl.Topology, pl.Rows, pl.Columns)
	}
	layoutDraft := v.ensureWidgetDraft("dt_layout:"+moduleID, firstNonEmpty(textValue(data, "layout"), "rows"))
	if !hasGeom {
		*layoutDraft = "rows"
	}

	var numericCols []map[string]any
	for _, cm := range cols {
		if textValue(cm, "value_kind") == "number" {
			numericCols = append(numericCols, cm)
		}
	}
	defaultValCol := ""
	if len(numericCols) > 0 {
		defaultValCol = textValue(numericCols[0], "key")
	} else if len(cols) > 0 {
		defaultValCol = textValue(cols[0], "key")
	}
	valColDraft := v.ensureWidgetDraft("dt_mcol:"+moduleID, defaultValCol)

	syncRowEdit := func(rIdx int, colKey, val string) {
		next := cloneRowsSlice(authoredRows)
		for len(next) <= rIdx {
			next = append(next, map[string]any{})
		}
		if f, err := strconv.ParseFloat(strings.TrimSpace(val), 64); err == nil && strings.TrimSpace(val) != "" {
			next[rIdx][colKey] = f
		} else {
			next[rIdx][colKey] = strings.TrimSpace(val)
		}
		v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
	}

	dtMeta := fmt.Sprintf("%d 列", len(cols))
	if strings.HasPrefix(sourceRef, "@groups") {
		dtMeta = "已关联分组 · " + dtMeta
	} else if strings.HasPrefix(sourceRef, "@plate") || containerRef != "" {
		dtMeta = "已关联孔板 · " + dtMeta
	}
	batches := mapSlice(data["import_batches"])
	overwrites := mapSlice(data["overwrite_history"])
	if len(batches) > 1 {
		dtMeta += fmt.Sprintf(" · %d 批次导入", len(batches))
		if srcName := textValue(data, "source_name"); srcName != "" {
			dtMeta += " (最新 " + srcName + ")"
		}
	} else if srcName := textValue(data, "source_name"); srcName != "" {
		dtMeta += " · 来源 " + srcName
	}
	if len(overwrites) > 0 {
		dtMeta += fmt.Sprintf(" · %d 条覆盖记录", len(overwrites))
	}
	renderUnifiedModuleShell(v, c, lucide.TableProperties(), moduleID, title, dtMeta, editableDesign, func() {
			if hasGeom && *layoutDraft == "matrix" && len(numericCols) > 1 {
				for _, ncm := range numericCols {
					nKey := textValue(ncm, "key")
					nLbl := firstNonEmpty(textValue(ncm, "label"), nKey)
					vBtn := components.ButtonOutline
					if *valColDraft == nKey {
						vBtn = components.ButtonSecondary
					}
					if components.Button(c, nLbl, vBtn).Clicked() {
						*valColDraft = nKey
					}
				}
			}
			if !v.ReadOnly || v.OnExportTidyCSV != nil {
				moreBtn := components.IconButton(c, lucide.Ellipsis(), "表格选项与数据源绑定", components.IconButtonCompact)
				components.MenuButton(c, moreBtn, func(m *components.Menu) {
					if !v.ReadOnly {
						if m.Item("添加行").Chosen() {
							next := cloneRowsSlice(authoredRows)
							next = append(next, map[string]any{})
							v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
						}
						if m.Item("添加列").Chosen() {
							nextCols := cloneRowsSlice(cols)
							n := len(nextCols) + 1
							nextCols = append(nextCols, map[string]any{
								"key":        fmt.Sprintf("c%d", n),
								"label":      fmt.Sprintf("列 %d", n),
								"value_kind": "number",
							})
							v.emitAnyModuleEdit(moduleID, map[string]any{"columns": nextCols})
						}
						if m.Item("从剪贴板粘贴表格数据").Chosen() {
							clip := c.Services().ReadClipboard()
							if strings.TrimSpace(clip) != "" {
								v.applyClipboardToDataTableAt(moduleID, cols, len(authoredRows), 0, 0, clip)
								// Also flush parsed cells into inline rows
								v.flushTableCellsToSource(moduleID, cols, authoredRows)
							}
						}
						m.Separator()
						if hasGeom {
							lbl := map[bool]string{true: "切换为普通列表", false: "切换为孔板矩阵视图"}[*layoutDraft == "matrix"]
							if m.Item(lbl).Chosen() {
								nextLayout := map[bool]string{true: "rows", false: "matrix"}[*layoutDraft == "matrix"]
								*layoutDraft = nextLayout
								v.emitAnyModuleEdit(moduleID, map[string]any{"layout": nextLayout})
							}
						}
						m.Separator()
						if m.Item("行来源：自由表格").Checked(sourceRef == "").Chosen() {
							v.emitAnyModuleEdit(moduleID, map[string]any{"source_ref": ""})
						}
						if m.Item("行来源：关联实验分组").Checked(strings.HasPrefix(sourceRef, "@groups")).Chosen() {
							nextRows := cloneRowsSlice(authoredRows)
							if v.Doc != nil && len(nextRows) == 0 {
								for _, g := range v.Doc.GroupList() {
									nextRows = append(nextRows, map[string]any{"group": firstNonEmpty(g.Name, g.ID)})
								}
							}
							v.emitAnyModuleEdit(moduleID, map[string]any{"source_ref": "@groups", "rows": nextRows})
						}
						if pl != nil && m.Item("行来源：关联孔板孔位").Checked(strings.HasPrefix(sourceRef, "@plate")).Chosen() {
							v.emitAnyModuleEdit(moduleID, map[string]any{"source_ref": "@plate." + pl.ID, "container_ref": pl.ID})
						}
					}
					if (!v.ReadOnly && v.OnImportPlateMatrixFile != nil) || v.OnExportTidyCSV != nil {
						if !v.ReadOnly {
							m.Separator()
						}
						if !v.ReadOnly && v.OnImportPlateMatrixFile != nil && m.Item("导入仪器数据 (CSV / TSV / XLSX)…").Chosen() {
							v.OnImportPlateMatrixFile(moduleID)
						}
						if v.OnExportTidyCSV != nil && m.Item("导出本表 Tidy CSV…").Chosen() {
							v.OnExportTidyCSV(moduleID)
						}
					}
				})
			}
	}, func() {
		ui.Column(c).FillWidth().Gap(float32(tok.Spacing8)).Children(func() {

		if hasGeom && *layoutDraft == "matrix" && *valColDraft != "" {
			v.renderDataTableMatrix(c, tok, dark, moduleID, pl, geom, cols, authoredRows, *valColDraft, !v.ReadOnly)
			return
		}

		// Column headers (whisper hairline band + Popover for column config)
		ui.Row(c).FillWidth().Padding(float32(tok.Spacing4), float32(tok.Spacing8)).
			Radius(float32(tok.ControlRadius)).Background(tok.Text.Alpha(0.03)).Gap(float32(tok.Spacing8)).Children(func() {
			for cIdx, cm := range cols {
				cIdx, cm := cIdx, cm
				ckey := textValue(cm, "key")
				clbl := firstNonEmpty(textValue(cm, "label"), ckey)
				cunit := textValue(cm, "unit")
				vkind := firstNonEmpty(textValue(cm, "value_kind"), "text")
				cformula := textValue(cm, "formula")
				hdrText := clbl
				if cunit != "" {
					hdrText += " (" + cunit + ")"
				}
				if vkind == "formula" {
					hdrText = "fx " + hdrText
				}

				colAnchor := ui.ButtonBase(c.Key(fmt.Sprintf("dt-col:%s:%d:%s", moduleID, cIdx, ckey))).
					Grow(1).MinWidth(0).Padding(float32(tok.Spacing4), float32(tok.Spacing4)).
					Radius(float32(tok.ControlRadius))
				colAnchor.Children(func() {
					ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(float32(tok.Spacing4)).Children(func() {
						ui.Text(c, hdrText).FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted).
							SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
					})
				})
				popKey := moduleID + ":" + ckey
				if editableDesign && colAnchor.Clicked() {
					if v.openColPopover == popKey {
						v.openColPopover = ""
					} else {
						v.openColPopover = popKey
					}
				}
				popOpen := editableDesign && v.openColPopover == popKey
				components.Popover(c.Key("col-pop:"+popKey), colAnchor, &popOpen, func(panel ui.Element) {
					panel.Width(float32(tok.Spacing48)*5.5).Padding(float32(tok.Spacing12)).Gap(float32(tok.Spacing8)).Children(func() {
						lblBuf := v.ensureWidgetDraft("col_lbl:"+popKey, clbl)
						kindBuf := v.ensureWidgetDraft("col_kind:"+popKey, vkind)
						unitBuf := v.ensureWidgetDraft("col_unit:"+popKey, cunit)
						formBuf := v.ensureWidgetDraft("col_f:"+popKey, cformula)

						ui.Text(c, "列设置").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.Text)
						components.TextBox(c, lblBuf, components.TextBoxOptions{}).Placeholder("列名")
						kSel := components.Select(c, kindBuf)
						kSel.Trigger.Children(func() {
							ui.Text(c, valueKindLabel(*kindBuf)).FontSize(float32(tok.TextMeta)).TextColor(tok.Text)
						})
						kSel.Popup(func(p ui.Element) {
							for _, opt := range []string{"number", "text", "categorical", "formula"} {
								opt := opt
								kSel.Item(opt).Children(func() {
									ui.Text(c, valueKindLabel(opt)).FontSize(float32(tok.TextMeta)).TextColor(tok.Text)
								})
							}
						})
						components.TextBox(c, unitBuf, components.TextBoxOptions{}).Placeholder("单位（如 OD450、uL）")
						if *kindBuf == "formula" {
							components.TextBox(c, formBuf, components.TextBoxOptions{}).Placeholder("列公式，如 (c1+c2)/2")
							ui.Row(c).FillWidth().Wrap().Gap(float32(tok.Spacing4)).Children(func() {
								for _, other := range cols {
									okKey := textValue(other, "key")
									if okKey == "" || okKey == ckey || textValue(other, "value_kind") == "formula" {
										continue
									}
									okLbl := firstNonEmpty(textValue(other, "label"), okKey)
									if components.Button(c, okLbl, components.ButtonGhost).Clicked() {
										if strings.TrimSpace(*formBuf) == "" {
											*formBuf = okKey
										} else {
											*formBuf = strings.TrimSpace(*formBuf) + " + " + okKey
										}
									}
								}
							})
						}
						ui.Row(c).FillWidth().Gap(float32(tok.Spacing8)).Children(func() {
							if components.Button(c, "应用", components.ButtonPrimary).Clicked() {
								nextCols := cloneRowsSlice(cols)
								if cIdx < len(nextCols) {
									nextCols[cIdx]["label"] = firstNonEmpty(strings.TrimSpace(*lblBuf), clbl)
									nextCols[cIdx]["value_kind"] = *kindBuf
									nextCols[cIdx]["unit"] = strings.TrimSpace(*unitBuf)
									if *kindBuf == "formula" {
										nextCols[cIdx]["formula"] = strings.TrimSpace(*formBuf)
									} else {
										delete(nextCols[cIdx], "formula")
									}
									v.emitAnyModuleEdit(moduleID, map[string]any{"columns": nextCols})
								}
								v.openColPopover = ""
							}
							if len(cols) > 1 && components.Button(c, "删除列", components.ButtonGhost).Clicked() {
								nextCols := removeSliceIndex(cols, cIdx)
								v.emitAnyModuleEdit(moduleID, map[string]any{"columns": nextCols})
								v.openColPopover = ""
							}
						})
					})
				})
				if !popOpen && v.openColPopover == popKey {
					v.openColPopover = ""
				}
			}
		})

		// Rows
		rowCnt := len(authoredRows)
		if rowCnt == 0 {
			rowCnt = 1
		}
		for rIdx := 0; rIdx < rowCnt; rIdx++ {
			rIdx := rIdx
			var pre map[string]any
			if rIdx < len(authoredRows) {
				pre = authoredRows[rIdx]
			}
			rowVars := map[string]float64{}
			for _, cm := range cols {
				ck := textValue(cm, "key")
				if textValue(cm, "value_kind") == "formula" || pre == nil {
					continue
				}
				if f, ok := numericValue(pre[ck]); ok {
					rowVars[ck] = f
				}
			}
			rowElem := ui.Row(c.Key(fmt.Sprintf("live-dt-row:%s:%d", moduleID, rIdx))).FillWidth().
				Padding(float32(tok.Spacing4)*1.2, float32(tok.Spacing8)).
				Radius(float32(tok.ControlRadius)).
				AlignItems(ui.Center).Gap(float32(tok.Spacing8)).
				Transition(theme.AccordionTransition())
			if isMobileAsterdocViewport(c, v) {
				rowElem.MinHeight(float32(tok.Spacing32) + float32(tok.Spacing8))
			}
			if rowElem.Hovered() {
				rowElem.Background(tok.Text.Alpha(0.025))
			}
			rowElem.Children(func() {
				for cIdx, cm := range cols {
					cIdx := cIdx
					ckey := textValue(cm, "key")
					vkind := textValue(cm, "value_kind")
					cunit := textValue(cm, "unit")
					minV, hasMin := numericValue(cm["min"])
					maxV, hasMax := numericValue(cm["max"])

					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						if vkind == "formula" {
							res, err := EvalFormula(textValue(cm, "formula"), rowVars)
							if err != nil {
								ui.Text(c, "—").FontSize(float32(tok.TextData)).TextColor(tok.TextMuted).FontFeatures("tnum")
							} else {
								// UI-07: Always format qualifying numbers (>= 1000 or <= 0.001) in native scientific notation.
								renderSciNumber(c, tok, res, cunit, float32(tok.TextData), tok.Accent, true)
							}
							return
						}
						initStr := ""
						if pre != nil && pre[ckey] != nil {
							initStr = formatAnyValue(pre[ckey])
						}
						cellKey := v.cellDraftKey(moduleID, rIdx, ckey)
						buf := v.ensureWidgetDraft(cellKey, initStr)
						if !v.ReadOnly {
							isFocused := v.FocusedTableCell == cellKey
							if vkind == "number" && !isFocused && strings.TrimSpace(*buf) != "" {
								if numVal, parseErr := strconv.ParseFloat(strings.TrimSpace(*buf), 64); parseErr == nil {
									if _, _, isSci := formatSciParts(numVal); isSci {
										// UI-07: Display scientific notation cleanly when unfocused; click focuses raw input!
										sciBtn := ui.ButtonBase(c.Key("sci-cell:"+cellKey)).FillWidth().Justify(ui.Start).
											Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing4)).
											Radius(float32(tok.ControlRadius)).Label("编辑数值 " + *buf)
										if sciBtn.Hovered() {
											sciBtn.Background(tok.Text.Alpha(0.04))
										}
										sciBtn.Children(func() {
											renderSciNumber(c, tok, numVal, "", float32(tok.TextData), tok.Text, false)
										})
										if sciBtn.Clicked() {
											v.FocusedTableCell = cellKey
										}
										goto rangeCheck
									}
								}
							}
							{
								tb := BorderlessTextInput(c, tok, buf, float32(tok.TextData), false, "—").FontFeatures("tnum")
								tb.FocusBind(&v.FocusedTableCell, cellKey)
								tb.OnPaste(func(text string) bool {
									if !strings.ContainsAny(text, "\t\n\r") {
										return false
									}
									v.applyClipboardToDataTableAt(moduleID, cols, len(authoredRows), rIdx, cIdx, text)
									v.flushTableCellsToSource(moduleID, cols, authoredRows)
									return true
								})
								if tb.Submitted() || (!tb.Focused() && strings.TrimSpace(*buf) != strings.TrimSpace(initStr)) {
									syncRowEdit(rIdx, ckey, *buf)
								}
							}
						} else {
							if vkind == "number" && strings.TrimSpace(*buf) != "" {
								if numVal, parseErr := strconv.ParseFloat(strings.TrimSpace(*buf), 64); parseErr == nil {
									renderSciNumber(c, tok, numVal, "", float32(tok.TextData), tok.Text, false)
									goto rangeCheck
								}
							}
							ui.Text(c, firstNonEmpty(*buf, "—")).FontSize(float32(tok.TextData)).TextColor(tok.Text).
								FontFeatures("tnum").SingleLine().Ellipsis("…")
						}
					rangeCheck:
						if vkind == "number" && strings.TrimSpace(*buf) != "" {
							if numVal, err := strconv.ParseFloat(strings.TrimSpace(*buf), 64); err == nil {
								if (hasMin && numVal < minV) || (hasMax && numVal > maxV) {
									components.Badge(c, rangeWarningText(hasMin, minV, hasMax, maxV, cunit), components.BadgeOptions{Tone: components.BadgeWarning})
								}
							}
						}
					})
				}
			})
			if !v.ReadOnly {
				asterContextMenu(c, rowElem, func(m *asterMenu) {
					if m.Item("在上方插入行").Chosen() {
						next := cloneRowsSlice(authoredRows)
						if rIdx <= len(next) {
							next = append(next[:rIdx], append([]map[string]any{{}}, next[rIdx:]...)...)
							v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
						}
					}
					if m.Item("在下方插入行").Chosen() {
						next := cloneRowsSlice(authoredRows)
						pos := rIdx + 1
						if pos > len(next) {
							pos = len(next)
						}
						next = append(next[:pos], append([]map[string]any{{}}, next[pos:]...)...)
						v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
					}
					if len(authoredRows) > 1 && rIdx < len(authoredRows) && m.Item("删除此行").Chosen() {
						next := removeSliceIndex(authoredRows, rIdx)
						v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
					}
				})
			}
		}

		if !v.ReadOnly && editableDesign {
			ui.Row(c).FillWidth().Justify(ui.Start).Children(func() {
				if components.Button(c, "+ 添加行", components.ButtonGhost).Clicked() {
					next := cloneRowsSlice(authoredRows)
					next = append(next, map[string]any{})
					v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
				}
			})
		}
		})
	})
}

func flattenAllDocModules(doc *Document) []Module {
	if doc == nil {
		return nil
	}
	flat, _ := flattenModules(doc.Modules)
	return flat
}

func (v *View) flushTableCellsToSource(moduleID string, cols, authoredRows []map[string]any) {
	if v.TableCells == nil || v.TableCells[moduleID] == nil {
		return
	}
	next := cloneRowsSlice(authoredRows)
	maxIdx := len(next) - 1
	for k := range v.TableCells[moduleID] {
		parts := strings.Split(k, ":")
		if len(parts) >= 3 {
			if r, err := strconv.Atoi(parts[len(parts)-2]); err == nil && r > maxIdx {
				maxIdx = r
			}
		}
	}
	for len(next) <= maxIdx {
		next = append(next, map[string]any{})
	}
	for r := 0; r <= maxIdx; r++ {
		for _, cm := range cols {
			ck := textValue(cm, "key")
			if textValue(cm, "value_kind") == "formula" {
				continue
			}
			cellKey := v.cellDraftKey(moduleID, r, ck)
			if raw, ok := v.TableCells[moduleID][cellKey]; ok && strings.TrimSpace(raw) != "" {
				if f, err := strconv.ParseFloat(strings.TrimSpace(raw), 64); err == nil {
					next[r][ck] = f
				} else {
					next[r][ck] = strings.TrimSpace(raw)
				}
			}
		}
	}
	v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
}

func (v *View) renderDataTable(c *ui.Context, data map[string]any) {
	t := c.Theme()
	tok := theme.GetTokens(t)
	dark := t != nil && t.Dark
	moduleID := textValue(data, "id")
	title := firstNonEmpty(textValue(data, "title"), "数据记录表")
	schemaID := textValue(data, "schema_id")
	endpoint := textValue(data, "endpoint")
	containerRef := textValue(data, "container_ref")
	cols := mapSlice(data["columns"])
	authoredRows := mapSlice(data["rows"])
	editableDesign := v.Mode == ModeDesign && !v.ReadOnly && v.Can(PermDocumentEdit)
	interactiveRun := v.Mode == ModeRun && !v.ReadOnly

	if v.UnifiedLive {
		v.renderUnifiedDataTable(c, tok, dark, data, editableDesign)
		return
	}

	pl, _ := v.findPlate(containerRef)
	var geom Geometry
	hasGeom := false
	if pl != nil {
		geom, hasGeom = geometryForPlate(pl.Format, pl.Topology, pl.Rows, pl.Columns)
	}
	layoutDraft := v.ensureWidgetDraft("dt_layout:"+moduleID, firstNonEmpty(textValue(data, "layout"), "rows"))
	if !hasGeom {
		*layoutDraft = "rows"
	}

	var numericCols []map[string]any
	for _, cm := range cols {
		if textValue(cm, "value_kind") == "number" {
			numericCols = append(numericCols, cm)
		}
	}
	defaultValCol := ""
	if len(numericCols) > 0 {
		defaultValCol = textValue(numericCols[0], "key")
	} else {
		for _, cm := range cols {
			ck := textValue(cm, "key")
			if textValue(cm, "value_kind") != "formula" && ck != "well" && ck != "well_id" && ck != "sample_id" {
				defaultValCol = ck
				break
			}
		}
		if defaultValCol == "" && len(cols) > 0 {
			defaultValCol = textValue(cols[0], "key")
		}
	}
	valColDraft := v.ensureWidgetDraft("dt_mcol:"+moduleID, defaultValCol)

	extraRowsKey := "dt_extra_rows:" + moduleID
	extraRowsStr := v.ensureWidgetDraft(extraRowsKey, "0")
	extraRows, _ := strconv.Atoi(*extraRowsStr)
	rowCount := len(authoredRows) + extraRows
	if rowCount == 0 && len(authoredRows) == 0 {
		rowCount = 2
	}
	submitRowCount := rowCount
	if hasGeom && *layoutDraft == "matrix" && geom.Rows*geom.Columns > submitRowCount {
		submitRowCount = geom.Rows * geom.Columns
	}
	var editableColKeys []string
	editableColPos := map[string]int{}
	for _, cm := range cols {
		if textValue(cm, "value_kind") == "formula" {
			continue
		}
		ck := textValue(cm, "key")
		editableColPos[ck] = len(editableColKeys)
		editableColKeys = append(editableColKeys, ck)
	}

	badge := fmt.Sprintf("%d 列记录", len(cols))
	if ep := firstNonEmpty(endpoint, schemaID); ep != "" && !IsRawIdentifier(ep) {
		badge = ep
	}
	if batches := mapSlice(data["import_batches"]); len(batches) > 1 {
		badge += fmt.Sprintf(" · %d 批次", len(batches))
	}
	if overwrites := mapSlice(data["overwrite_history"]); len(overwrites) > 0 {
		badge += fmt.Sprintf(" · %d 覆盖", len(overwrites))
	}
	moduleCardFrame(v, c, lucide.Table2(), title, badge, nil, func() {
		ui.Column(c).FillWidth().Gap(float32(tok.Spacing8)).Children(func() {
			if interactiveRun || hasGeom || (!v.ReadOnly && v.OnImportPlateMatrixFile != nil) || v.OnExportTidyCSV != nil {
				ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
					if hasGeom {
						rowVar := map[bool]components.ButtonVariant{true: components.ButtonSecondary, false: components.ButtonOutline}[*layoutDraft != "matrix"]
						matVar := map[bool]components.ButtonVariant{true: components.ButtonSecondary, false: components.ButtonOutline}[*layoutDraft == "matrix"]
						if components.Button(c, "列表", rowVar).Clicked() && *layoutDraft != "rows" {
							*layoutDraft = "rows"
							if editableDesign {
								v.emitAnyModuleEdit(moduleID, map[string]any{"layout": "rows"})
							}
						}
						if components.Button(c, "孔板矩阵", matVar).Clicked() && *layoutDraft != "matrix" {
							*layoutDraft = "matrix"
							if editableDesign {
								v.emitAnyModuleEdit(moduleID, map[string]any{"layout": "matrix"})
							}
						}
						if *layoutDraft == "matrix" && len(numericCols) > 1 {
							for _, ncm := range numericCols {
								nKey := textValue(ncm, "key")
								nLbl := firstNonEmpty(textValue(ncm, "label"), nKey)
								cv := map[bool]components.ButtonVariant{true: components.ButtonSecondary, false: components.ButtonGhost}[*valColDraft == nKey]
								if components.Button(c, nLbl, cv).Clicked() {
									*valColDraft = nKey
								}
							}
						}
					}
					if interactiveRun {
						if hasGeom && *layoutDraft == "matrix" {
							if iconButton(c, lucide.Grid3x3(), "粘贴整板矩阵", components.ButtonOutline).Clicked() {
								clip := c.Services().ReadClipboard()
								if strings.TrimSpace(clip) != "" {
									v.ApplyMatrixClipboardToDataTable(moduleID, pl, cols, authoredRows, *valColDraft, clip)
								}
							}
						} else {
							if iconButton(c, lucide.ClipboardPaste(), "粘贴 CSV/TSV", components.ButtonOutline).Clicked() {
								clip := c.Services().ReadClipboard()
								if strings.TrimSpace(clip) != "" {
									v.applyClipboardToDataTableAt(moduleID, cols, len(authoredRows), 0, 0, clip)
								}
							}
							if iconButton(c, lucide.Plus(), "新增行", components.ButtonOutline).Clicked() {
								*extraRowsStr = strconv.Itoa(extraRows + 1)
							}
						}
					}
					ui.Spacer(c)
					if !v.ReadOnly && v.OnImportPlateMatrixFile != nil {
						if iconButton(c, lucide.Upload(), "导入仪器数据", components.ButtonOutline).Clicked() {
							v.OnImportPlateMatrixFile(moduleID)
						}
					}
					if v.OnExportTidyCSV != nil {
						if iconButton(c, lucide.Download(), "导出本表 Tidy CSV", components.ButtonOutline).Clicked() {
							v.OnExportTidyCSV(moduleID)
						}
					}
					if interactiveRun {
						if st := v.TableSubmitStatus[moduleID]; st != "" {
							ui.Row(c.Key("tbl-status:" + moduleID)).AlignItems(ui.Center).Children(func() {
								components.Badge(c, st, components.BadgeOptions{Tone: components.BadgeSuccess})
							})
						}
						if iconButton(c, lucide.Check(), "保存本表数据", components.ButtonSecondary).Clicked() {
							payload, buildErr := v.buildDataTableSubmission(moduleID, schemaID, endpoint, cols, authoredRows, submitRowCount)
							if v.TableSubmitErrors == nil {
								v.TableSubmitErrors = map[string]string{}
							}
							if v.TableSubmitStatus == nil {
								v.TableSubmitStatus = map[string]string{}
							}
							if buildErr != nil {
								v.TableSubmitStatus[moduleID] = ""
								v.TableSubmitErrors[moduleID] = buildErr.Error()
							} else if v.OnSubmitTableReadout != nil {
								if subErr := v.OnSubmitTableReadout(v.StepID, moduleID, payload); subErr != nil {
									v.TableSubmitStatus[moduleID] = ""
									v.TableSubmitErrors[moduleID] = subErr.Error()
								} else {
									v.TableSubmitErrors[moduleID] = ""
									v.TableSubmitStatus[moduleID] = "数据已记录"
								}
							}
						}
					}
				})
				if subErr := v.TableSubmitErrors[moduleID]; subErr != "" {
					ui.Row(c).FillWidth().Padding(float32(tok.Spacing8), float32(tok.Spacing12)).
						Radius(float32(tok.ControlRadius)).Background(tok.Danger.Alpha(.08)).Border(1, tok.Danger).
						AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
						ui.Text(c, "提交失败："+subErr).FontSize(float32(tok.TextMeta)).TextColor(tok.Danger)
					})
				}
			}

			if hasGeom && *layoutDraft == "matrix" && *valColDraft != "" {
				v.renderDataTableMatrix(c, tok, dark, moduleID, pl, geom, cols, authoredRows, *valColDraft, interactiveRun)
				if editableDesign {
					v.renderDataTableAddColBar(c, tok, moduleID, cols)
				}
				return
			}

			if isMobileAsterdocViewport(c, v) {
				v.renderMobileDataTableCards(c, tok, moduleID, cols, authoredRows, rowCount, extraRowsStr, extraRows, editableColPos, editableColKeys, interactiveRun)
				if editableDesign {
					v.renderDataTableAddColBar(c, tok, moduleID, cols)
				}
				return
			}

			// Column headers with unit & threshold pills
			ui.Row(c).FillWidth().Padding(float32(tok.Spacing4), float32(tok.Spacing8)).
				Radius(float32(tok.ControlRadius)).Background(tok.Elevated).Gap(float32(tok.Spacing8)).Children(func() {
				for cIdx, cm := range cols {
					cIdx, cm := cIdx, cm
					clabel := textValue(cm, "label")
					cunit := textValue(cm, "unit")
					vkind := textValue(cm, "value_kind")
					minV, hasMin := numericValue(cm["min"])
					maxV, hasMax := numericValue(cm["max"])
					ui.Column(c).FillWidth().Gap(2).Children(func() {
						hdr := clabel
						if cunit != "" {
							hdr += " (" + cunit + ")"
						}
						if vkind == "formula" {
							hdr = "fx " + hdr
						}
						ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(float32(tok.Spacing4)).Children(func() {
							ui.Box(c).Grow(1).MinWidth(0).Children(func() {
								ui.Text(c, hdr).FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted)
							})
							if editableDesign && len(cols) > 1 {
								delCol := components.IconButton(c, lucide.Trash(), "删除列 "+clabel, components.IconButtonCompact)
								components.Tooltip(c, delCol, "删除列 "+clabel)
								if delCol.Clicked() {
									nextCols := removeSliceIndex(cols, cIdx)
									v.emitAnyModuleEdit(moduleID, map[string]any{"columns": nextCols})
								}
							}
						})
						if hasMin || hasMax {
							rng := "["
							if hasMin {
								rng += formatNumber(minV)
							}
							rng += "–"
							if hasMax {
								rng += formatNumber(maxV)
							}
							rng += "]"
							ui.Text(c, rng).FontSize(float32(tok.TextMeta)).TextColor(tok.Accent).FontFeatures("tnum")
						}
					})
				}
				if v.Mode == ModeRun {
					ui.Box(c).Width(float32(tok.Spacing48)*2.9).Children(func() {
						ui.Text(c, "修饰 / 样本状态").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted)
					})
				}
			})

			for rIdx := 0; rIdx < rowCount; rIdx++ {
				rIdx := rIdx
				var pre map[string]any
				if rIdx < len(authoredRows) {
					pre = authoredRows[rIdx]
				}
				// Collect numeric variables across columns for formula evaluation
				rowVars := map[string]float64{}
				for _, cm := range cols {
					ckey := textValue(cm, "key")
					if textValue(cm, "value_kind") == "formula" {
						continue
					}
					rawCell := v.dataTableCellVal(moduleID, rIdx, ckey, pre)
					if f, err := strconv.ParseFloat(strings.TrimSpace(rawCell), 64); err == nil {
						rowVars[ckey] = f
					}
				}
				sampleID := firstNonEmpty(v.dataTableCellVal(moduleID, rIdx, "sample_id", pre), fmt.Sprintf("row-%d", rIdx+1))

				ui.Row(c).FillWidth().Padding(float32(tok.Spacing8), float32(tok.Spacing8)).
					Radius(float32(tok.ControlRadius)).Border(1, tok.Border).
					AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
					for _, cm := range cols {
						ckey := textValue(cm, "key")
						vkind := textValue(cm, "value_kind")
						cunit := textValue(cm, "unit")
						minV, hasMin := numericValue(cm["min"])
						maxV, hasMax := numericValue(cm["max"])

						ui.Column(c).FillWidth().Gap(float32(tok.Spacing4)).Children(func() {
							if vkind == "formula" {
								expr := textValue(cm, "formula")
								res, err := EvalFormula(expr, rowVars)
								if err != nil {
									ui.Text(c, "—").FontSize(float32(tok.TextData)).TextColor(tok.TextMuted).FontFeatures("tnum")
								} else {
									txt := formatNumber(round4(res))
									if cunit != "" {
										txt += " " + cunit
									}
									ui.Text(c, txt).FontSize(float32(tok.TextData)).Bold().TextColor(tok.Accent).FontFeatures("tnum")
									if (hasMin && res < minV) || (hasMax && res > maxV) {
										components.Badge(c, rangeWarningText(hasMin, minV, hasMax, maxV, cunit), components.BadgeOptions{Tone: components.BadgeWarning})
									}
								}
								return
							}

							initStr := formatAnyValue(nil)
							if pre != nil && pre[ckey] != nil {
								initStr = formatAnyValue(pre[ckey])
							}
							cellKey := v.cellDraftKey(moduleID, rIdx, ckey)
							buf := v.ensureWidgetDraft(cellKey, initStr)
							if v.TableCells != nil && v.TableCells[moduleID] != nil {
								if saved, exists := v.TableCells[moduleID][cellKey]; exists {
									*buf = saved
								}
							}
							if interactiveRun {
								tb := components.TextBox(c, buf, components.TextBoxOptions{}).Placeholder("输入")
								tb.FocusBind(&v.FocusedTableCell, cellKey)
								eColIdx := editableColPos[ckey]
								rowIdxSnap := rIdx
								colKeySnap := ckey
								tb.OnPaste(func(text string) bool {
									if !strings.ContainsAny(text, "\t\n\r") {
										return false
									}
									v.applyClipboardToDataTableAt(moduleID, cols, len(authoredRows), rowIdxSnap, eColIdx, text)
									return true
								})
								tb.OnTextKey(func(k ui.TextKey) bool {
									switch k.Key {
									case ui.KeyDown:
										if rowIdxSnap+1 < rowCount {
											*buf = k.Text()
											v.setTableCell(moduleID, v.cellDraftKey(moduleID, rowIdxSnap, colKeySnap), *buf)
											v.FocusedTableCell = v.cellDraftKey(moduleID, rowIdxSnap+1, colKeySnap)
											return true
										}
									case ui.KeyUp:
										if rowIdxSnap > 0 {
											*buf = k.Text()
											v.setTableCell(moduleID, v.cellDraftKey(moduleID, rowIdxSnap, colKeySnap), *buf)
											v.FocusedTableCell = v.cellDraftKey(moduleID, rowIdxSnap-1, colKeySnap)
											return true
										}
									case ui.KeyEnter:
										if k.Mods == 0 {
											*buf = k.Text()
											v.setTableCell(moduleID, v.cellDraftKey(moduleID, rowIdxSnap, colKeySnap), *buf)
											if rowIdxSnap+1 >= rowCount {
												*extraRowsStr = strconv.Itoa(extraRows + 1)
											}
											v.FocusedTableCell = v.cellDraftKey(moduleID, rowIdxSnap+1, colKeySnap)
											return true
										}
									case ui.KeyTab:
										*buf = k.Text()
										v.setTableCell(moduleID, v.cellDraftKey(moduleID, rowIdxSnap, colKeySnap), *buf)
										if len(editableColKeys) == 0 {
											return false
										}
										if k.Mods&ui.Shift != 0 {
											if eColIdx > 0 {
												v.FocusedTableCell = v.cellDraftKey(moduleID, rowIdxSnap, editableColKeys[eColIdx-1])
												return true
											} else if rowIdxSnap > 0 {
												v.FocusedTableCell = v.cellDraftKey(moduleID, rowIdxSnap-1, editableColKeys[len(editableColKeys)-1])
												return true
											}
										} else {
											if eColIdx+1 < len(editableColKeys) {
												v.FocusedTableCell = v.cellDraftKey(moduleID, rowIdxSnap, editableColKeys[eColIdx+1])
												return true
											} else if rowIdxSnap+1 < rowCount {
												v.FocusedTableCell = v.cellDraftKey(moduleID, rowIdxSnap+1, editableColKeys[0])
												return true
											}
										}
									}
									return false
								})
								v.setTableCell(moduleID, cellKey, *buf)
							} else {
								ui.Text(c, firstNonEmpty(*buf, "—")).FontSize(float32(tok.TextData)).TextColor(tok.Text).FontFeatures("tnum")
							}
							if vkind == "number" && strings.TrimSpace(*buf) != "" {
								if numVal, err := strconv.ParseFloat(strings.TrimSpace(*buf), 64); err == nil {
									if (hasMin && numVal < minV) || (hasMax && numVal > maxV) {
										components.Badge(c, rangeWarningText(hasMin, minV, hasMax, maxV, cunit), components.BadgeOptions{Tone: components.BadgeWarning})
									}
								}
							}
						})
					}

					if v.Mode == ModeRun {
						ui.Column(c).Width(float32(tok.Spacing48)*2.9).Gap(float32(tok.Spacing4)).Children(func() {
							qKey := fmt.Sprintf("dt_qual:%s:%d", moduleID, rIdx)
							qDraft := v.ensureWidgetDraft(qKey, "正常")
							if interactiveRun {
								qSel := components.Select(c, qDraft)
								qSel.Trigger.Children(func() {
									ui.Text(c, "读数: "+*qDraft).FontSize(float32(tok.TextMeta)).TextColor(tok.Text)
								})
								qSel.Popup(func(panel ui.Element) {
									for _, opt := range []string{"正常", "<LOD", ">ULOQ", "未检出"} {
										opt := opt
										qSel.Item(opt).Children(func() {
											ui.Text(c, opt).FontSize(float32(tok.TextMeta)).TextColor(tok.Text)
										})
									}
								})
							}
							sStatus := v.SampleStatuses[sampleID]
							if sStatus == "" {
								sStatus = "正常"
							}
							sDraft := v.ensureWidgetDraft("dt_stat:"+moduleID+":"+sampleID, sStatus)
							if interactiveRun {
								sSel := components.Select(c, sDraft)
								sSel.Trigger.Children(func() {
									ui.Text(c, "样本: "+*sDraft).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
								})
								sSel.Popup(func(panel ui.Element) {
									for _, opt := range []string{"正常", "QC剔除", "删失", "重做"} {
										opt := opt
										sSel.Item(opt).Children(func() {
											ui.Text(c, opt).FontSize(float32(tok.TextMeta)).TextColor(tok.Text)
										})
									}
								})
								if sSel.Trigger.Changed() && v.OnExcludeSample != nil {
									v.OnExcludeSample(sampleID, *sDraft)
								}
							} else if sStatus != "正常" {
								components.Badge(c, sStatus, components.BadgeOptions{Tone: components.BadgeWarning})
							}
						})
					}
				})
			}

			if editableDesign {
				v.renderDataTableAddColBar(c, tok, moduleID, cols)
			}
		})
	})
}

func valueKindLabel(kind string) string {
	switch kind {
	case "number":
		return "数值"
	case "text":
		return "文本"
	case "categorical":
		return "分类"
	case "formula":
		return "自动公式"
	default:
		return kind
	}
}

func (v *View) renderMobileDataTableCards(
	c *ui.Context,
	tok theme.Tokens,
	moduleID string,
	cols []map[string]any,
	authoredRows []map[string]any,
	rowCount int,
	extraRowsStr *string,
	extraRows int,
	editableColPos map[string]int,
	editableColKeys []string,
	interactiveRun bool,
) {
	t := c.Theme()
	ui.Column(c).FillWidth().Gap(t.Space(2)).Children(func() {
		for rIdx := 0; rIdx < rowCount; rIdx++ {
			rIdx := rIdx
			var pre map[string]any
			if rIdx < len(authoredRows) {
				pre = authoredRows[rIdx]
			}
			rowVars := map[string]float64{}
			for _, cm := range cols {
				ckey := textValue(cm, "key")
				if textValue(cm, "value_kind") == "formula" {
					continue
				}
				rawCell := v.dataTableCellVal(moduleID, rIdx, ckey, pre)
				if f, err := strconv.ParseFloat(strings.TrimSpace(rawCell), 64); err == nil {
					rowVars[ckey] = f
				}
			}
			sampleID := firstNonEmpty(v.dataTableCellVal(moduleID, rIdx, "sample_id", pre), fmt.Sprintf("row-%d", rIdx+1))

			ui.Column(c.Key(fmt.Sprintf("mb-dt-card:%s:%d", moduleID, rIdx))).FillWidth().
				Padding(t.Space(3)).
				Radius(float32(tok.PanelRadius)).
				Background(tok.Surface).Border(1, tok.Border).
				Gap(t.Space(2)).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
					components.Badge(c, fmt.Sprintf("#%d", rIdx+1), components.BadgeOptions{Tone: components.BadgeNeutral})
					ui.Text(c, sampleID).FontSize(float32(tok.TextData)).Bold().TextColor(tok.Text).
						Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
				})
				for _, cm := range cols {
					ckey := textValue(cm, "key")
					clabel := firstNonEmpty(textValue(cm, "label"), ckey)
					cunit := textValue(cm, "unit")
					vkind := textValue(cm, "value_kind")
					minV, hasMin := numericValue(cm["min"])
					maxV, hasMax := numericValue(cm["max"])
					hdr := clabel
					if cunit != "" {
						hdr += " (" + cunit + ")"
					}
					if vkind == "formula" {
						hdr = "fx " + hdr
					}

					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
						ui.Text(c, hdr).FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted).
							Width(float32(tok.Spacing48)*2.0).Shrink(0).SingleLine().Ellipsis("…")
						ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
							if vkind == "formula" {
								expr := textValue(cm, "formula")
								res, err := EvalFormula(expr, rowVars)
								if err != nil {
									ui.Text(c, "—").FontSize(float32(tok.TextData)).TextColor(tok.TextMuted).FontFeatures("tnum")
								} else {
									txt := formatNumber(round4(res))
									if cunit != "" {
										txt += " " + cunit
									}
									ui.Text(c, txt).FontSize(float32(tok.TextData)).Bold().TextColor(tok.Accent).FontFeatures("tnum")
									if (hasMin && res < minV) || (hasMax && res > maxV) {
										components.Badge(c, rangeWarningText(hasMin, minV, hasMax, maxV, cunit), components.BadgeOptions{Tone: components.BadgeWarning})
									}
								}
								return
							}

							initStr := ""
							if pre != nil && pre[ckey] != nil {
								initStr = formatAnyValue(pre[ckey])
							}
							cellKey := v.cellDraftKey(moduleID, rIdx, ckey)
							buf := v.ensureWidgetDraft(cellKey, initStr)
							if v.TableCells != nil && v.TableCells[moduleID] != nil {
								if saved, exists := v.TableCells[moduleID][cellKey]; exists {
									*buf = saved
								}
							}
							if interactiveRun {
								tb := components.TextBox(c, buf, components.TextBoxOptions{}).Placeholder("输入").FillWidth()
								tb.FocusBind(&v.FocusedTableCell, cellKey)
								_ = extraRowsStr
								_ = extraRows
								_ = editableColPos
								_ = editableColKeys
								v.setTableCell(moduleID, cellKey, *buf)
							} else {
								ui.Text(c, firstNonEmpty(*buf, "—")).FontSize(float32(tok.TextData)).TextColor(tok.Text).FontFeatures("tnum").SingleLine().Ellipsis("…")
							}
							if vkind == "number" && strings.TrimSpace(*buf) != "" {
								if numVal, err := strconv.ParseFloat(strings.TrimSpace(*buf), 64); err == nil {
									if (hasMin && numVal < minV) || (hasMax && numVal > maxV) {
										components.Badge(c, rangeWarningText(hasMin, minV, hasMax, maxV, cunit), components.BadgeOptions{Tone: components.BadgeWarning})
									}
								}
							}
						})
					})
				}

				if v.Mode == ModeRun {
					ui.Row(c).FillWidth().Wrap().Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
						qKey := fmt.Sprintf("dt_qual:%s:%d", moduleID, rIdx)
						qDraft := v.ensureWidgetDraft(qKey, "正常")
						if interactiveRun {
							qSel := components.Select(c, qDraft)
							qSel.Trigger.Children(func() {
								ui.Text(c, "读数: "+*qDraft).FontSize(float32(tok.TextMeta)).TextColor(tok.Text)
							})
							qSel.Popup(func(panel ui.Element) {
								for _, opt := range []string{"正常", "<LOD", ">ULOQ", "未检出"} {
									opt := opt
									qSel.Item(opt).Children(func() {
										ui.Text(c, opt).FontSize(float32(tok.TextMeta)).TextColor(tok.Text)
									})
								}
							})
						}
						sStatus := v.SampleStatuses[sampleID]
						if sStatus == "" {
							sStatus = "正常"
						}
						sDraft := v.ensureWidgetDraft("dt_stat:"+moduleID+":"+sampleID, sStatus)
						if interactiveRun {
							sSel := components.Select(c, sDraft)
							sSel.Trigger.Children(func() {
								ui.Text(c, "样本: "+*sDraft).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
							})
							sSel.Popup(func(panel ui.Element) {
								for _, opt := range []string{"正常", "QC剔除", "删失", "重做"} {
									opt := opt
									sSel.Item(opt).Children(func() {
										ui.Text(c, opt).FontSize(float32(tok.TextMeta)).TextColor(tok.Text)
									})
								}
							})
							if sSel.Trigger.Changed() && v.OnExcludeSample != nil {
								v.OnExcludeSample(sampleID, *sDraft)
							}
						} else if sStatus != "正常" {
							components.Badge(c, sStatus, components.BadgeOptions{Tone: components.BadgeWarning})
						}
					})
				}
			})
		}
	})
}

func (v *View) renderDataTableAddColBar(c *ui.Context, tok theme.Tokens, moduleID string, cols []map[string]any) {
	newKey := v.ensureWidgetDraft("dt:"+moduleID+":ckey", "")
	newLbl := v.ensureWidgetDraft("dt:"+moduleID+":clbl", "")
	newKind := v.ensureWidgetDraft("dt:"+moduleID+":ckind", "number")
	newUnit := v.ensureWidgetDraft("dt:"+moduleID+":cunit", "")
	newFormula := v.ensureWidgetDraft("dt:"+moduleID+":cform", "")
	addColAction := func() {
		if strings.TrimSpace(*newLbl) == "" {
			return
		}
		next := append([]map[string]any{}, cols...)
		keyVal := strings.TrimSpace(*newKey)
		if keyVal == "" {
			keyVal = sanitizeIDFrag(*newLbl)
		}
		colObj := map[string]any{
			"key":        keyVal,
			"label":      strings.TrimSpace(*newLbl),
			"value_kind": *newKind,
		}
		if strings.TrimSpace(*newUnit) != "" {
			colObj["unit"] = strings.TrimSpace(*newUnit)
		}
		if *newKind == "formula" {
			colObj["formula"] = strings.TrimSpace(*newFormula)
		}
		next = append(next, colObj)
		v.emitAnyModuleEdit(moduleID, map[string]any{"columns": next})
		*newLbl = ""
		*newKey = ""
		*newUnit = ""
		*newFormula = ""
	}
	ui.Column(c).FillWidth().Gap(float32(tok.Spacing8)).Padding(float32(tok.Spacing8), 0, 0, 0).Children(func() {
		if isMobileAsterdocViewport(c, v) {
			components.TextBox(c, newLbl, components.TextBoxOptions{}).Placeholder("列名（如菌落数）").FillWidth()
			ui.Row(c).FillWidth().Gap(float32(tok.Spacing8)).AlignItems(ui.Center).Children(func() {
				kSel := components.Select(c, newKind)
				kSel.Trigger.Children(func() {
					ui.Text(c, valueKindLabel(*newKind)).FontSize(float32(tok.TextMeta)).TextColor(tok.Text)
				})
				kSel.Popup(func(panel ui.Element) {
					for _, opt := range []string{"number", "text", "categorical", "formula"} {
						opt := opt
						kSel.Item(opt).Children(func() {
							ui.Text(c, valueKindLabel(opt)).FontSize(float32(tok.TextMeta)).TextColor(tok.Text)
						})
					}
				})
				ui.Box(c).Grow(1).MinWidth(0).Children(func() {
					components.TextBox(c, newUnit, components.TextBoxOptions{}).Placeholder("单位").FillWidth()
				})
			})
			ui.Row(c).FillWidth().Gap(float32(tok.Spacing8)).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Grow(1).MinWidth(0).Children(func() {
					if *newKind == "formula" {
						components.TextBox(c, newFormula, components.TextBoxOptions{}).Placeholder("公式，如 (d1+d2)/2").FillWidth()
					} else {
						components.TextBox(c, newKey, components.TextBoxOptions{}).Placeholder("变量代号（可选）").FillWidth()
					}
				})
				if components.Button(c, "添加列", components.ButtonSecondary).Shrink(0).Clicked() {
					addColAction()
				}
			})
		} else {
			ui.Row(c).FillWidth().Wrap().Gap(float32(tok.Spacing8)).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Width(float32(tok.Spacing48)*3).Children(func() {
					components.TextBox(c, newLbl, components.TextBoxOptions{}).Placeholder("列名（如菌落数）")
				})
				kSel := components.Select(c, newKind)
				kSel.Trigger.Children(func() {
					ui.Text(c, valueKindLabel(*newKind)).FontSize(float32(tok.TextMeta)).TextColor(tok.Text)
				})
				kSel.Popup(func(panel ui.Element) {
					for _, opt := range []string{"number", "text", "categorical", "formula"} {
						opt := opt
						kSel.Item(opt).Children(func() {
							ui.Text(c, valueKindLabel(opt)).FontSize(float32(tok.TextMeta)).TextColor(tok.Text)
						})
					}
				})
				ui.Box(c).Width(float32(tok.Spacing48)*1.5).Children(func() {
					components.TextBox(c, newUnit, components.TextBoxOptions{}).Placeholder("单位")
				})
				if *newKind == "formula" {
					ui.Box(c).Grow(1).MinWidth(float32(tok.Spacing48)*3).Children(func() {
						components.TextBox(c, newFormula, components.TextBoxOptions{}).Placeholder("点下方列名或输公式，如 (d1+d2)/2")
					})
				} else {
					ui.Box(c).Width(float32(tok.Spacing48)*2).Children(func() {
						components.TextBox(c, newKey, components.TextBoxOptions{}).Placeholder("变量代号（可选）")
					})
				}
				if components.Button(c, "添加列", components.ButtonSecondary).Clicked() {
					addColAction()
				}
			})
		}
		if *newKind == "formula" && len(cols) > 0 {
			ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(float32(tok.Spacing4)).Children(func() {
				ui.Text(c, "点选列插入：").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
				for _, cm := range cols {
					if textValue(cm, "value_kind") == "formula" {
						continue
					}
					ckey := textValue(cm, "key")
					if ckey == "" {
						continue
					}
					clbl := firstNonEmpty(textValue(cm, "label"), ckey)
					if components.Button(c, clbl, components.ButtonGhost).Clicked() {
						cur := strings.TrimSpace(*newFormula)
						if cur == "" {
							*newFormula = ckey
						} else if strings.HasSuffix(cur, "+") || strings.HasSuffix(cur, "-") || strings.HasSuffix(cur, "*") || strings.HasSuffix(cur, "/") || strings.HasSuffix(cur, "(") {
							*newFormula = cur + " " + ckey
						} else {
							*newFormula = cur + " + " + ckey
						}
					}
				}
			})
		}
	})
}

func (v *View) renderDataTableMatrix(
	c *ui.Context,
	tok theme.Tokens,
	dark bool,
	moduleID string,
	pl *Plate,
	geom Geometry,
	cols, authoredRows []map[string]any,
	valColKey string,
	interactiveRun bool,
) {
	wellGroups := pl.WellGroups()
	idxMap := plateGroupPaletteMap(v.Doc, pl)
	wellToRow, wellColKey, sampleColKey := dataTableWellRowMap(cols, authoredRows, geom)

	var colMeta map[string]any
	for _, cm := range cols {
		if textValue(cm, "key") == valColKey {
			colMeta = cm
			break
		}
	}
	minV, hasMin := numericValue(colMeta["min"])
	maxV, hasMax := numericValue(colMeta["max"])
	colUnit := textValue(colMeta, "unit")

	cellW := float32(66)
	if geom.Columns <= 6 {
		cellW = 92
	} else if geom.Columns > 12 {
		cellW = 54
	}
	rowHdrW := float32(tok.Spacing24)

	drawGrid := func() {
		ui.Column(c).Gap(float32(tok.Spacing4)).Children(func() {
			ui.Row(c).Gap(float32(tok.Spacing4)).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Width(rowHdrW)
				for col := 0; col < geom.Columns; col++ {
					ui.Box(c).Width(cellW).Center().Children(func() {
						ui.Text(c, fmt.Sprintf("%d", col+1)).FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted).FontFeatures("tnum")
					})
				}
			})
			for r := 0; r < geom.Rows; r++ {
				r := r
				ui.Row(c).Gap(float32(tok.Spacing4)).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Width(rowHdrW).Center().Children(func() {
						ui.Text(c, rowLabel(r)).FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted)
					})
					for col := 0; col < geom.Columns; col++ {
						col := col
						wID := fmt.Sprintf("%s%d", rowLabel(r), col+1)
						rIdx := wellToRow[wID]
						var pre map[string]any
						if rIdx < len(authoredRows) {
							pre = authoredRows[rIdx]
						}
						cellKey := v.cellDraftKey(moduleID, rIdx, valColKey)
						initStr := ""
						if pre != nil && pre[valColKey] != nil {
							initStr = formatAnyValue(pre[valColKey])
						}
						buf := v.ensureWidgetDraft(cellKey, initStr)
						if v.TableCells != nil && v.TableCells[moduleID] != nil {
							if saved, exists := v.TableCells[moduleID][cellKey]; exists {
								*buf = saved
							}
						}
						if wellColKey != "" && strings.TrimSpace(v.dataTableCellVal(moduleID, rIdx, wellColKey, pre)) == "" {
							v.setTableCell(moduleID, v.cellDraftKey(moduleID, rIdx, wellColKey), wID)
						}
						if sampleColKey != "" && pl.Samples[wID] != "" && strings.TrimSpace(v.dataTableCellVal(moduleID, rIdx, sampleColKey, pre)) == "" {
							v.setTableCell(moduleID, v.cellDraftKey(moduleID, rIdx, sampleColKey), pl.Samples[wID])
						}

						outOfRange := false
						if strings.TrimSpace(*buf) != "" {
							if nv, err := strconv.ParseFloat(strings.TrimSpace(*buf), 64); err == nil {
								outOfRange = (hasMin && nv < minV) || (hasMax && nv > maxV)
							}
						}
						gid := wellGroups[wID]
						dotCol := plateui.GroupColorIndexed(gid, idxMap, dark)
						if gid == "" {
							dotCol = tok.Border
						}
						borderCol := tok.Border
						cellBg := tok.Elevated
						if strings.TrimSpace(*buf) != "" {
							cellBg = tok.Surface
						}
						if outOfRange {
							borderCol = tok.Warning
						}
						ui.Column(c).Width(cellW).Padding(float32(tok.Spacing4)).
							Radius(float32(tok.ControlRadius)).Background(cellBg).Border(1, borderCol).
							Gap(2).Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(float32(tok.Spacing4)).Children(func() {
								ui.Box(c).Size(6, 6).Radius(float32(tok.PillRadius)).Background(dotCol)
								lbl := wID
								if sid := pl.Samples[wID]; sid != "" && geom.Columns <= 12 {
									rs := []rune(sid)
									if len(rs) > 4 {
										sid = string(rs[:4])
									}
									lbl = wID + " " + sid
								}
								ui.Text(c, lbl).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).SingleLine()
							})
							if interactiveRun {
								tb := components.TextBox(c, buf, components.TextBoxOptions{}).Placeholder("—")
								tb.FocusBind(&v.FocusedTableCell, cellKey)
								tb.OnPaste(func(text string) bool {
									if !strings.ContainsAny(text, "\t\n\r") {
										return false
									}
									v.ApplyMatrixClipboardToDataTable(moduleID, pl, cols, authoredRows, valColKey, text)
									v.flushTableCellsToSource(moduleID, cols, authoredRows)
									return true
								})
								v.setTableCell(moduleID, cellKey, *buf)
								if tb.Submitted() || (!tb.Focused() && strings.TrimSpace(*buf) != strings.TrimSpace(initStr)) {
									v.flushTableCellsToSource(moduleID, cols, authoredRows)
								}
							} else {
								disp := firstNonEmpty(*buf, "—")
								ui.Text(c, disp).FontSize(float32(tok.TextData)).Bold().TextColor(tok.Text).FontFeatures("tnum").SingleLine()
							}
						})
					}
				})
			}
			if colUnit != "" || hasMin || hasMax {
				meta := firstNonEmpty(textValue(colMeta, "label"), valColKey)
				if colUnit != "" {
					meta += " (" + colUnit + ")"
				}
				if hasMin || hasMax {
					meta += " · " + rangeWarningText(hasMin, minV, hasMax, maxV, colUnit)
				}
				ui.Text(c, meta).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
			}
		})
	}
	if geom.Columns > 8 {
		ui.ScrollHorizontal(c).FillWidth().Children(drawGrid)
	} else {
		drawGrid()
	}
}

func dataTableWellRowMap(cols, authoredRows []map[string]any, geom Geometry) (wellToRow map[string]int, wellColKey, sampleColKey string) {
	wellToRow = make(map[string]int, geom.Rows*geom.Columns)
	for _, cm := range cols {
		k := textValue(cm, "key")
		switch k {
		case "well", "well_id":
			if wellColKey == "" {
				wellColKey = k
			}
		case "sample_id":
			if sampleColKey == "" {
				sampleColKey = k
			}
		}
	}
	usedRow := map[int]bool{}
	for idx, rm := range authoredRows {
		w := strings.ToUpper(strings.TrimSpace(firstNonEmpty(textValue(rm, "well"), textValue(rm, "well_id"))))
		if w != "" {
			wellToRow[w] = idx
			usedRow[idx] = true
		}
	}
	nextIdx := len(authoredRows)
	for r := 0; r < geom.Rows; r++ {
		for col := 0; col < geom.Columns; col++ {
			wID := fmt.Sprintf("%s%d", rowLabel(r), col+1)
			if _, ok := wellToRow[wID]; ok {
				continue
			}
			if len(authoredRows) == 0 {
				wellToRow[wID] = r*geom.Columns + col
			} else {
				for usedRow[nextIdx] {
					nextIdx++
				}
				wellToRow[wID] = nextIdx
				usedRow[nextIdx] = true
				nextIdx++
			}
		}
	}
	return wellToRow, wellColKey, sampleColKey
}

// ApplyMatrixClipboardToDataTable parses an R×C TSV/CSV plate matrix (optionally
// including a 1..C column header row and A..P row header column) into well rows.
func (v *View) ApplyMatrixClipboardToDataTable(moduleID string, pl *Plate, cols, authoredRows []map[string]any, valColKey, raw string) int {
	if pl == nil || valColKey == "" {
		return 0
	}
	geom, ok := geometryForPlate(pl.Format, pl.Topology, pl.Rows, pl.Columns)
	if !ok {
		return 0
	}
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	var parsed [][]string
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		sep := ","
		if strings.Contains(line, "\t") {
			sep = "\t"
		}
		parts := strings.Split(line, sep)
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		parsed = append(parsed, parts)
	}
	if len(parsed) == 0 {
		return 0
	}
	// Strip optional column header row ("1\t2\t3" or "<corner>\t1\t2\t3" from SoftMax/Bio-Rad/Excel)
	isSeq1ToN := func(cells []string) bool {
		if len(cells) < 2 {
			return false
		}
		for idx, cell := range cells {
			if cell != strconv.Itoa(idx+1) {
				return false
			}
		}
		return true
	}
	if len(parsed) > 1 {
		if isSeq1ToN(parsed[0]) {
			parsed = parsed[1:]
		} else if len(parsed[0]) > 2 && isSeq1ToN(parsed[0][1:]) {
			if _, err := strconv.ParseFloat(parsed[0][0], 64); err != nil {
				parsed = parsed[1:]
			}
		}
	}
	// Strip optional A..P row label first column when consistent
	if len(parsed) > 0 && len(parsed[0]) > 1 {
		allRowHdr := true
		for r, parts := range parsed {
			if len(parts) < 2 || !strings.EqualFold(parts[0], rowLabel(r)) {
				allRowHdr = false
				break
			}
		}
		if allRowHdr {
			for r := range parsed {
				parsed[r] = parsed[r][1:]
			}
		}
	}

	wellToRow, wellColKey, sampleColKey := dataTableWellRowMap(cols, authoredRows, geom)
	var docGraph *SciGraph
	if v.Doc != nil {
		docGraph = BuildSciGraph(v.Doc)
	}
	filled := 0
	maxRowReached := -1
	for r, parts := range parsed {
		if r >= geom.Rows {
			break
		}
		for col, val := range parts {
			if col >= geom.Columns || val == "" {
				continue
			}
			wID := fmt.Sprintf("%s%d", rowLabel(r), col+1)
			// Consume unified SciUnit: skip excluded wells cleanly and auto-label sample/group!
			unit, hasUnit := SciUnit{}, false
			if docGraph != nil {
				unit, hasUnit = docGraph.UnitForWell(pl.ID, wID)
				if hasUnit && unit.Excluded {
					continue
				}
			}
			rIdx := wellToRow[wID]
			ck := v.cellDraftKey(moduleID, rIdx, valColKey)
			v.setTableCell(moduleID, ck, val)
			buf := v.ensureWidgetDraft(ck, val)
			*buf = val
			if wellColKey != "" {
				wck := v.cellDraftKey(moduleID, rIdx, wellColKey)
				v.setTableCell(moduleID, wck, wID)
				wbuf := v.ensureWidgetDraft(wck, wID)
				*wbuf = wID
			}
			if sampleColKey != "" {
				var pre map[string]any
				if rIdx < len(authoredRows) {
					pre = authoredRows[rIdx]
				}
				if strings.TrimSpace(v.dataTableCellVal(moduleID, rIdx, sampleColKey, pre)) == "" {
					sid := firstNonEmpty(pl.Samples[wID], wID)
					if pl.Samples[wID] == "" && hasUnit && unit.GroupName != "" {
						if unit.Blank {
							sid = unit.GroupName + " (Blank)"
						} else if unit.RepIndex > 0 {
							sid = fmt.Sprintf("%s #%d", unit.GroupName, unit.RepIndex)
						} else {
							sid = unit.GroupName
						}
					}
					sck := v.cellDraftKey(moduleID, rIdx, sampleColKey)
					v.setTableCell(moduleID, sck, sid)
					sbuf := v.ensureWidgetDraft(sck, sid)
					*sbuf = sid
				}
			}
			filled++
			if rIdx > maxRowReached {
				maxRowReached = rIdx
			}
		}
	}
	if maxRowReached >= 0 {
		extraPtr := v.ensureWidgetDraft("dt_extra_rows:"+moduleID, "0")
		curExtra, _ := strconv.Atoi(*extraPtr)
		curTotal := len(authoredRows) + curExtra
		if curTotal == 0 {
			curTotal = 2
		}
		if maxRowReached+1 > curTotal {
			needed := maxRowReached + 1 - len(authoredRows)
			if needed < 0 {
				needed = 0
			}
			*extraPtr = strconv.Itoa(needed)
		}
	}
	return filled
}

func (v *View) cellDraftKey(moduleID string, rowIdx int, colKey string) string {
	return fmt.Sprintf("dt:%s:%d:%s", moduleID, rowIdx, colKey)
}

func (v *View) dataTableCellVal(moduleID string, rowIdx int, colKey string, pre map[string]any) string {
	ck := v.cellDraftKey(moduleID, rowIdx, colKey)
	if v.TableCells != nil && v.TableCells[moduleID] != nil {
		if saved, ok := v.TableCells[moduleID][ck]; ok {
			return saved
		}
	}
	if d, ok := v.widgetTextDrafts[ck]; ok && d != nil {
		return *d
	}
	if pre != nil && pre[colKey] != nil {
		return formatAnyValue(pre[colKey])
	}
	return ""
}

func (v *View) setTableCell(moduleID, cellKey, val string) {
	if v.TableCells == nil {
		v.TableCells = map[string]map[string]string{}
	}
	if v.TableCells[moduleID] == nil {
		v.TableCells[moduleID] = map[string]string{}
	}
	v.TableCells[moduleID][cellKey] = val
}

func (v *View) applyClipboardToDataTable(moduleID string, cols []map[string]any, raw string) {
	v.applyClipboardToDataTableAt(moduleID, cols, 0, 0, 0, raw)
}

func (v *View) applyClipboardToDataTableAt(moduleID string, cols []map[string]any, authoredRowCount, startRow, startEditableCol int, raw string) int {
	var editableCols []map[string]any
	for _, cm := range cols {
		if textValue(cm, "value_kind") == "formula" {
			continue
		}
		editableCols = append(editableCols, cm)
	}
	if len(editableCols) == 0 {
		return 0
	}
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	var parsedLines [][]string
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		sep := ","
		if strings.Contains(line, "\t") {
			sep = "\t"
		}
		parts := strings.Split(line, sep)
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		parsedLines = append(parsedLines, parts)
	}
	if len(parsedLines) == 0 {
		return 0
	}
	// Auto-skip header row when pasted from Excel/CSV starting at first editable column
	if startEditableCol == 0 && len(parsedLines) > 1 {
		hdrMatches := 0
		for i, cm := range editableCols {
			if i >= len(parsedLines[0]) {
				break
			}
			cell := parsedLines[0][i]
			key := textValue(cm, "key")
			lbl := textValue(cm, "label")
			if strings.EqualFold(cell, key) || (lbl != "" && strings.EqualFold(cell, lbl)) {
				hdrMatches++
			}
		}
		if hdrMatches >= 2 || (len(editableCols) == 1 && hdrMatches == 1) {
			parsedLines = parsedLines[1:]
		}
	}
	filledRows := 0
	maxRowReached := startRow - 1
	for rowOff, parts := range parsedLines {
		rIdx := startRow + rowOff
		wrote := false
		for cOff, val := range parts {
			colIdx := startEditableCol + cOff
			if colIdx >= len(editableCols) {
				break
			}
			ckey := textValue(editableCols[colIdx], "key")
			ck := v.cellDraftKey(moduleID, rIdx, ckey)
			v.setTableCell(moduleID, ck, val)
			buf := v.ensureWidgetDraft(ck, val)
			*buf = val
			wrote = true
		}
		if wrote {
			filledRows++
			if rIdx > maxRowReached {
				maxRowReached = rIdx
			}
		}
	}
	if maxRowReached >= 0 {
		extraPtr := v.ensureWidgetDraft("dt_extra_rows:"+moduleID, "0")
		curExtra, _ := strconv.Atoi(*extraPtr)
		curTotal := authoredRowCount + curExtra
		if curTotal == 0 {
			curTotal = 2
		}
		if maxRowReached+1 > curTotal {
			neededExtra := maxRowReached + 1 - authoredRowCount
			if neededExtra < 0 {
				neededExtra = 0
			}
			*extraPtr = strconv.Itoa(neededExtra)
		}
	}
	return filledRows
}

// ValidateUCUMUnit reports whether unit is empty or a valid symbol in the shared UCUM subset.
func ValidateUCUMUnit(unit string) error {
	u := strings.TrimSpace(unit)
	if u == "" {
		return nil
	}
	if _, ok := unitFor(u); !ok {
		return fmt.Errorf("unit %q is not in UCUM subset", u)
	}
	return nil
}

func resolveSafeTableSchemaID(moduleID, schemaID string) string {
	id := strings.TrimSpace(schemaID)
	switch id {
	case "":
		return "data_table." + sanitizeIDFrag(moduleID) + ".v1"
	case "cck8_od450", "rna_concentration", "rna_purity", "cfu_count":
		return id + ".table"
	default:
		return id
	}
}

func (v *View) buildDataTableSubmission(moduleID, schemaID, endpoint string, cols, authoredRows []map[string]any, rowCount int) (map[string]any, error) {
	if len(cols) == 0 {
		return nil, fmt.Errorf("数据表未定义任何列")
	}
	colKeys := make([]string, 0, len(cols))
	schemaCols := make([]map[string]any, 0, len(cols))
	seenCols := map[string]bool{}
	for _, cm := range cols {
		ckey := textValue(cm, "key")
		if ckey == "" {
			return nil, fmt.Errorf("数据表存在缺少 key 的列")
		}
		if seenCols[ckey] {
			return nil, fmt.Errorf("数据表列名重复：%s", ckey)
		}
		seenCols[ckey] = true
		colKeys = append(colKeys, ckey)

		clabel := firstNonEmpty(textValue(cm, "label"), ckey)
		vkind := textValue(cm, "value_kind")
		schemaKind := "categorical"
		if vkind == "number" || vkind == "formula" {
			schemaKind = "numeric"
		}
		sc := map[string]any{
			"key":        ckey,
			"label":      clabel,
			"value_kind": schemaKind,
		}
		if unit := textValue(cm, "unit"); unit != "" {
			sc["unit"] = unit
		}
		schemaCols = append(schemaCols, sc)
	}

	resolvedSchemaID := resolveSafeTableSchemaID(moduleID, schemaID)
	resolvedEndpoint := firstNonEmpty(endpoint, "measurement")
	schemaDef := map[string]any{
		"schema_id":      resolvedSchemaID,
		"schema_version": 1,
		"endpoint":       resolvedEndpoint,
		"value_kind":     "table",
		"unit":           map[string]any{"required": false},
		"missing": map[string]any{
			"allowed":      []string{"not_detected", "below_lod", "above_uloq", "invalid", "other"},
			"null_allowed": true,
		},
		"source": map[string]any{"raw": true, "derived": false},
		"link":   map[string]any{"timepoint_required": false, "sample_required": false},
		"table":  map[string]any{"columns": schemaCols},
	}
	schemaBytes, err := json.Marshal(schemaDef)
	if err != nil {
		return nil, fmt.Errorf("整理表格结构失败：%w", err)
	}

	var rowsOut [][]any
	for rIdx := 0; rIdx < rowCount; rIdx++ {
		var pre map[string]any
		if rIdx < len(authoredRows) {
			pre = authoredRows[rIdx]
		}
		rowVars := map[string]float64{}
		for _, cm := range cols {
			if textValue(cm, "value_kind") == "formula" {
				continue
			}
			ckey := textValue(cm, "key")
			raw := strings.TrimSpace(v.dataTableCellVal(moduleID, rIdx, ckey, pre))
			if f, err := strconv.ParseFloat(raw, 64); err == nil {
				rowVars[ckey] = f
			}
		}
		rowVals := make([]any, len(cols))
		anyNonNil := false
		for cIdx, cm := range cols {
			ckey := textValue(cm, "key")
			clabel := firstNonEmpty(textValue(cm, "label"), ckey)
			vkind := textValue(cm, "value_kind")
			if vkind == "formula" {
				if val, err := EvalFormula(textValue(cm, "formula"), rowVars); err == nil {
					rowVals[cIdx] = round4(val)
					anyNonNil = true
				}
				continue
			}
			raw := strings.TrimSpace(v.dataTableCellVal(moduleID, rIdx, ckey, pre))
			if raw == "" {
				rowVals[cIdx] = nil
				continue
			}
			if vkind == "number" {
				f, err := strconv.ParseFloat(raw, 64)
				if err != nil {
					return nil, fmt.Errorf("第 %d 行列 %s 需要数值（当前为 %q）", rIdx+1, clabel, raw)
				}
				rowVals[cIdx] = f
			} else {
				// Categorical/text cells must stay JSON string (even if text looks like "1")
				rowVals[cIdx] = raw
			}
			anyNonNil = true
		}
		if anyNonNil {
			rowsOut = append(rowsOut, rowVals)
		}
	}
	if len(rowsOut) == 0 {
		return nil, fmt.Errorf("请至少填写一行数据再提交")
	}
	return map[string]any{
		"module_id":       moduleID,
		"schema_id":       resolvedSchemaID,
		"schema_def_json": string(schemaBytes),
		"endpoint":        resolvedEndpoint,
		"columns":         colKeys,
		"rows":            rowsOut,
	}, nil
}

func rangeWarningText(hasMin bool, minV float64, hasMax bool, maxV float64, unit string) string {
	switch {
	case hasMin && hasMax:
		return fmt.Sprintf("超出质控 %s–%s %s", formatNumber(minV), formatNumber(maxV), unit)
	case hasMin:
		return fmt.Sprintf("低于下限 %s %s", formatNumber(minV), unit)
	default:
		return fmt.Sprintf("高于上限 %s %s", formatNumber(maxV), unit)
	}
}

func mapSlice(raw any) []map[string]any {
	items, _ := raw.([]any)
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		if m, ok := it.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func removeSliceIndex(rows []map[string]any, idx int) []map[string]any {
	out := make([]map[string]any, 0, len(rows))
	for i, r := range rows {
		if i != idx {
			out = append(out, r)
		}
	}
	return out
}

func formatAnyValue(v any) string {
	if v == nil {
		return ""
	}
	if n, ok := numericValue(v); ok {
		return formatNumber(n)
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func sanitizeIDFrag(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if r == ' ' || r == '-' || r == '_' {
			b.WriteByte('-')
		}
	}
	res := strings.Trim(b.String(), "-")
	if res == "" {
		return "item"
	}
	return res
}

// IsRawIdentifier reports whether s is a raw technical ASCII identifier or path
// (containing '_', '-', or '.') rather than human-readable prose or unit text.
func IsRawIdentifier(s string) bool {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return false
	}
	hasSep := false
	for _, r := range trimmed {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '/':
		case r == '_' || r == '-' || r == '.':
			hasSep = true
		default:
			return false
		}
	}
	return hasSep
}
