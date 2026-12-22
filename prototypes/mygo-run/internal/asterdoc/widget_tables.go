package asterdoc

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	plateui "asterlab-mygo-prototype/internal/uikit/plate"
	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
)

func geoRoleForGroup(role string) geo.DotRole {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "control", "vehicle":
		return geo.DotControl
	case "blank":
		return geo.DotBlank
	default:
		return geo.DotTreatment
	}
}

func renderGroupDotMatrix(tok theme.Tokens, role string, indN, techR int, dotColor style.Color) {
	if techR <= 0 || strings.EqualFold(strings.TrimSpace(role), "blank") {
		return
	}
	dotRole := geoRoleForGroup(role)
	if indN <= 0 {
		ui.Row().
			Style(
				style.Align(style.Center),
				style.MaxWidth(style.Fill),
			).
			Tooltip("未设独立样本 n；拖拽或填写 n 列补充").
			Children(func() {
				geo.DotMatrix(tok.Tokens, 1, techR, geo.WithRole(geo.DotBlank), geo.WithDotColor(tok.TextMuted))
			})
		return
	}
	opts := []geo.DotMatrixOption{geo.WithRole(dotRole)}
	// Omit explicit color override for pseudoreplication so geo.DotMatrix applies tok.Warning.
	if !(indN == 1 && techR >= 4) {
		opts = append(opts, geo.WithDotColor(dotColor))
	}
	geo.DotMatrix(tok.Tokens, indN, techR, opts...)
}

func paramDeviationDisplay(plannedStr, actualStr, unit string) (text string, isMatch bool) {
	trimmedAct := strings.TrimSpace(actualStr)
	if trimmedAct == "" {
		return "", true
	}
	trimmedPlan := strings.TrimSpace(plannedStr)
	unitSuffix := ""
	if dispU := DisplayUnit(unit); dispU != "" {
		unitSuffix = " " + dispU
	}
	if actVal, errA := strconv.ParseFloat(trimmedAct, 64); errA == nil {
		if planVal, errP := strconv.ParseFloat(trimmedPlan, 64); errP == nil {
			if math.Abs(actVal-planVal) < 1e-9 {
				return "实测一致", true
			}
			delta := actVal - planVal
			sign := "+"
			if delta < 0 {
				sign = ""
			}
			return fmt.Sprintf("实测 %s%s (%s%s%s)", trimmedAct, unitSuffix, sign, formatNumber(delta), unitSuffix), false
		}
	}
	if trimmedPlan != "" && strings.EqualFold(trimmedPlan, trimmedAct) {
		return "实测一致", true
	}
	return fmt.Sprintf("实测 %s%s", trimmedAct, unitSuffix), false
}

func (v *View) renderGroupTable(data map[string]any) {
	c := ui.Current()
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
		v.renderUnifiedGroupTable(tok, dark, moduleID, title, rows, factorCols, idxMap, editable)
		return
	}
	moduleCardFrame(v, lucide.Table2(), title, fmt.Sprintf("%d 组", len(rows)), nil, func() {
		cw := v.effectiveContainerWidth()
		compactCards := v.MobileCompact || (cw > 0 && cw < 560)
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
			if len(rows) == 0 {
				ui.Text("暂无实验分组，请在下方添加组别（支持不填独立 n 或仅填写技术复孔）。").
					Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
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
					if strings.EqualFold(role, "blank") {
						nLabel = fmt.Sprintf("%d 个空白孔", v.blankWellCountForGroup(gid, role, indN, techR))
					} else if indN > 0 && techR > 0 {
						nLabel = fmt.Sprintf("n=%d × %d 复孔", int(indN), int(techR))
					} else if indN > 0 {
						nLabel = fmt.Sprintf("n=%d", int(indN))
					} else if techR > 0 {
						nLabel = fmt.Sprintf("%d 复孔", int(techR))
					}
					ui.Row().Key("gt-mob-row:"+moduleID+":"+gid).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Elevated), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Box().
							Style(style.Width(float32(tok.Spacing8)), style.Height(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.NoShrink(true), style.Background(plateui.GroupColorIndexed(gid, idxMap, dark)))
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
							ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
								ui.Text(gname).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
								if role != "" {
									groupRoleBadge(role)
								}
							})
							metaParts := []string{}
							if strings.TrimSpace(cond) != "" {
								metaParts = append(metaParts, cond)
							}
							metaParts = append(metaParts, nLabel)
							ui.Text(strings.Join(metaParts, " · ")).
								Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
						})
						if editable {
							compactIconButton(lucide.Trash(), "删除组别").OnClick(func() {
								next := removeSliceIndex(rows, idx)
								v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
								v.invalidate()
							})
						}
					})
				}
			} else {
				cols := []ui.TableColumn{
					{ID: "name", Title: "组别名称"},
					{ID: "role", Title: "角色", Width: float32(tok.Spacing48) * 1.65},
					{ID: "cond", Title: "处理条件"},
					{ID: "rep", Title: "样本量", Width: float32(tok.Spacing48) * 1.9, Align: style.End},
				}
				if editable {
					cols = append(cols, ui.TableColumn{ID: "act", Title: "", Width: float32(tok.Spacing32), Fixed: true})
				}
				renderInlineTable(tok, cols, len(rows), func(idx, col int) {
					rm := rows[idx]
					gid := textValue(rm, "id")
					gname := firstNonEmpty(textValue(rm, "name"), gid)
					role := textValue(rm, "role")
					cond := textValue(rm, "condition")
					indN, _ := numericValue(rm["independent_n"])
					techR, _ := numericValue(rm["technical_repeats"])
					if techR == 0 {
						techR, _ = numericValue(rm["replicate_count"])
					}
					switch col {
					case 0:
						ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Box().
								Style(style.Width(float32(tok.Spacing8)), style.Height(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.NoShrink(true), style.Background(plateui.GroupColorIndexed(gid, idxMap, dark)))
							ui.Text(gname).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
						})
					case 1:
						if role != "" {
							groupRoleBadge(role)
						} else {
							ui.Text("—").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						}
					case 2:
						ui.Text(firstNonEmpty(cond, "—")).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
					case 3:
						nLabel := "—"
						if strings.EqualFold(role, "blank") {
							nLabel = fmt.Sprintf("%d 个空白孔", v.blankWellCountForGroup(gid, role, indN, techR))
						} else if indN > 0 && techR > 0 {
							nLabel = fmt.Sprintf("n=%d × %d 复孔", int(indN), int(techR))
						} else if indN > 0 {
							nLabel = fmt.Sprintf("n=%d", int(indN))
						} else if techR > 0 {
							nLabel = fmt.Sprintf("%d 复孔", int(techR))
						}
						ui.Text(nLabel).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
					case 4:
						delBtn := compactIconButton(lucide.Trash(), "删除组别").OnClick(func() {
							next := removeSliceIndex(rows, idx)
							v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
							v.invalidate()
						})
						components.Tooltip(delBtn, "删除该分组")
					}
				})
			}

			if editable {
				newName := v.ensureWidgetDraft("gt:"+moduleID+":name", "")
				newRole := v.ensureWidgetDraft("gt:"+moduleID+":role", "treatment")
				newCond := v.ensureWidgetDraft("gt:"+moduleID+":cond", "")
				newN := v.ensureWidgetDraft("gt:"+moduleID+":n", "")
				newTechR := v.ensureWidgetDraft("gt:"+moduleID+":rep", "")
				nameSig := stringSignalFromPtr(v, "gt:"+moduleID+":name", newName)
				roleSig := stringSignalFromPtr(v, "gt:"+moduleID+":role", newRole)
				condSig := stringSignalFromPtr(v, "gt:"+moduleID+":cond", newCond)
				nSig := stringSignalFromPtr(v, "gt:"+moduleID+":n", newN)
				techRSig := stringSignalFromPtr(v, "gt:"+moduleID+":rep", newTechR)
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
					nameSig.Set("")
					condSig.Set("")
					nSig.Set("")
					techRSig.Set("")
					v.invalidate()
				}
				rolePicker := func() {
					sel := ui.SelectBase(roleSig)
					StyleSelectQuiet(tok, sel)
					sel.Trigger.Children(func() {
						ui.Text(func() string { return groupRoleLabel(roleSig.Get()) }).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
						renderSelectChevron(tok, sel)
					})
					sel.Popup(func(panel ui.Element) {
						StyleSelectPopupPanel(tok, panel)
						curRole := roleSig.Peek()
						for _, opt := range canonicalGroupRoleOptions {
							opt := opt
							item := sel.Item(opt)
							StyleSelectOptionItem(tok, item, curRole == opt || (opt == "positive_control" && curRole == "comparator"))
							item.Children(func() {
								ui.Text(groupRoleLabel(opt)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
							})
						}
					})
				}
				if compactCards {
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Padding(float32(tok.Spacing4), 0, 0, 0)).Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
							ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
								components.TextBox(nameSig, components.TextBoxOptions{Placeholder: "新组别名称"}).Style(style.Width(style.Fill))
							})
							rolePicker()
						})
						ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
							ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
								components.TextBox(condSig, components.TextBoxOptions{Placeholder: "处理/浓度条件"}).Style(style.Width(style.Fill))
							})
							ui.Box().Style(style.Width(float32(tok.Spacing48)*1.1), style.NoShrink(true)).Children(func() {
								components.TextBox(nSig, components.TextBoxOptions{Placeholder: "n"}).Style(style.Width(style.Fill))
							})
							ui.Box().Style(style.Width(float32(tok.Spacing48)*1.2), style.NoShrink(true)).Children(func() {
								components.TextBox(techRSig, components.TextBoxOptions{Placeholder: "复孔"}).Style(style.Width(style.Fill))
							})
							components.Button("+ 添加", components.ButtonGhost).OnClick(func() {
								submitGroup()
							})
						})
					})
				} else {
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8)), style.Padding(float32(tok.Spacing8), 0, 0, 0), style.Align(style.Center)).Children(func() {
						ui.Box().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*2.0)).Children(func() {
							components.TextBox(nameSig, components.TextBoxOptions{Placeholder: "新组别名称"}).Style(style.Width(style.Fill))
						})
						rolePicker()
						ui.Box().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*2.0)).Children(func() {
							components.TextBox(condSig, components.TextBoxOptions{Placeholder: "处理/浓度条件"}).Style(style.Width(style.Fill))
						})
						ui.Box().Style(style.Width(float32(tok.Spacing48)*1.25), style.NoShrink(true)).Children(func() {
							components.TextBox(nSig, components.TextBoxOptions{Placeholder: "独立 n"}).Style(style.Width(style.Fill))
						})
						ui.Box().Style(style.Width(float32(tok.Spacing48)*1.55), style.NoShrink(true)).Children(func() {
							components.TextBox(techRSig, components.TextBoxOptions{Placeholder: "技术复孔"}).Style(style.Width(style.Fill))
						})
						components.Button("+ 添加组", components.ButtonGhost).OnClick(func() {
							submitGroup()
						})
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
	tok theme.Tokens, dark bool, moduleID, title string,
	rows []map[string]any, factorCols []string, idxMap map[string]int, editable bool,
) {
	modDensity := ""
	if mod := findModuleByID(v.Doc, moduleID); mod != nil {
		modDensity = ReadModuleDensityDirective(mod.Body)
	}
	if modDensity == "micro" {
		renderUnifiedModuleShell(v, lucide.Table2(), moduleID, title, fmt.Sprintf("%d 组", len(rows)), editable, nil, func() {
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				for idx, rm := range rows {
					gid := firstNonEmpty(textValue(rm, "id"), fmt.Sprintf("g-%d", idx+1))
					gname := firstNonEmpty(textValue(rm, "name"), gid)
					indN, _ := numericValue(rm["independent_n"])
					techR, _ := numericValue(rm["technical_repeats"])
					if techR == 0 {
						techR, _ = numericValue(rm["replicate_count"])
					}
					dotColor := plateui.GroupColorIndexed(gid, idxMap, dark)
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Box().Style(style.Width(float32(tok.Spacing8)), style.Height(float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Background(dotColor))
						lbl := gname
						if indN > 0 && techR > 0 {
							lbl = fmt.Sprintf("%s (%d×%d)", gname, int(indN), int(techR))
						}
						ui.Text(lbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.Text))
					})
				}
			})
		})
		return
	}
	if modDensity == "small" {
		renderUnifiedModuleShell(v, lucide.Table2(), moduleID, title, fmt.Sprintf("%d 组", len(rows)), editable, nil, func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
				for idx, rm := range rows {
					gid := firstNonEmpty(textValue(rm, "id"), fmt.Sprintf("g-%d", idx+1))
					gname := firstNonEmpty(textValue(rm, "name"), gid)
					indN, _ := numericValue(rm["independent_n"])
					techR, _ := numericValue(rm["technical_repeats"])
					if techR == 0 {
						techR, _ = numericValue(rm["replicate_count"])
					}
					dotColor := plateui.GroupColorIndexed(gid, idxMap, dark)
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Box().Style(style.Width(float32(tok.Spacing8)), style.Height(float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Background(dotColor), style.NoShrink(true))
						ui.Text(gname).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.Grow(1))
						if techR > 0 {
							renderGroupDotMatrix(tok, textValue(rm, "role"), int(indN), int(techR), dotColor)
							if indN > 0 {
								ui.Textf("%d 孔", int(indN)*int(techR)).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
							}
						}
					})
				}
			})
		})
		return
	}
	renderUnifiedModuleShell(v, lucide.Table2(), moduleID, title, fmt.Sprintf("%d 组", len(rows)), editable, nil, func() {
		cw := v.effectiveContainerWidth()
		compact := v.MobileCompact || (cw > 0 && cw < 560) || (v.inPairedRow && (cw <= 0 || cw < 380))
		hasFactors := len(factorCols) > 0
		hasTechRep := groupTableHasTechRepeats(rows)
		techRepToggle := v.ensureWidgetBool("gt_show_rep:" + moduleID)
		showTechRepCol := hasTechRep || *techRepToggle
		matrixMode := hasFactors && !compact && len(factorCols) <= 5
		touchMode := compact || v.MobileCompact || isMobileAsterdocViewport(v)

		// Helper closures shared across matrix, compact, and legacy layouts.
		renderNameField := func(idx int, gid, gname string) {
			if editable {
				nBuf := v.ensureWidgetDraft(fmt.Sprintf("gt_name:%s:%d:%s", moduleID, idx, gid), gname)
				commitName := func() {
					if strings.TrimSpace(*nBuf) != gname && strings.TrimSpace(*nBuf) != "" {
						next := cloneRowsSlice(rows)
						if idx < len(next) {
							next[idx]["name"] = strings.TrimSpace(*nBuf)
							v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
							v.invalidate()
						}
					}
				}
				tb := BorderlessTextInput(tok, nBuf, float32(tok.TextData), false, "组别名称")
				tb.Key(fmt.Sprintf("gt-name:%s:%d", moduleID, idx))
				tb.Label(fmt.Sprintf("组别 %d 名称", idx+1))
				tb.Style(style.FontWeight(style.Semibold))
				tb.OnSubmit(commitName).
					OnFocus(func(focused bool) {
						if !focused {
							commitName()
						}
					})
			} else {
				ui.Text(gname).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…")).TooltipTruncated()
			}
		}

		renderRoleField := func(idx int, gid, role string) {
			if editable {
				rVal := firstNonEmpty(role, "treatment")
				rSig := ui.NewSignal(rVal)
				initialized := false
				ui.Watch(rSig.Get, func(cur, _ string) {
					if !initialized {
						initialized = true
						return
					}
					if cur != role {
						next := cloneRowsSlice(rows)
						if idx < len(next) {
							next[idx]["role"] = cur
							v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
							v.invalidate()
						}
					}
				})
				sel := ui.SelectBase(rSig)
				sel.Trigger.Key(fmt.Sprintf("gt-role:%s:%d:%s", moduleID, idx, gid))
				sel.Trigger.Label(fmt.Sprintf("组别 %d 角色", idx+1))
				StyleSelectQuiet(tok, sel)
				sel.Trigger.Children(func() {
					ui.Text(func() string { return groupRoleLabel(rSig.Get()) }).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted), style.SingleLine(true))
					renderSelectChevron(tok, sel)
				})
				sel.Popup(func(panel ui.Element) {
					StyleSelectPopupPanel(tok, panel)
					curRole := rSig.Peek()
					for _, opt := range canonicalGroupRoleOptions {
						opt := opt
						item := sel.Item(opt)
						StyleSelectOptionItem(tok, item, curRole == opt || (opt == "positive_control" && curRole == "comparator"))
						item.Children(func() {
							ui.Text(groupRoleLabel(opt)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
						})
					}
				})
			} else if role != "" {
				groupRoleBadge(role)
			} else {
				ui.Text("—").Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted))
			}
		}

		renderCondField := func(idx int, gid, cond string, rowHover *ui.Signal[bool]) {
			if editable {
				cBuf := v.ensureWidgetDraft(fmt.Sprintf("gt_c:%s:%d:%s", moduleID, idx, gid), cond)
				commitCond := func() {
					if strings.TrimSpace(*cBuf) != strings.TrimSpace(cond) {
						next := cloneRowsSlice(rows)
						if idx < len(next) {
							next[idx]["condition"] = strings.TrimSpace(*cBuf)
							v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
							v.invalidate()
						}
					}
				}
				tb := BorderlessTextInput(tok, cBuf, float32(tok.TextData), false, "")
				tb.Placeholder(func() string {
					if rowHover.Get() || touchMode || cond != "" {
						return "处理条件"
					}
					return "—"
				})
				tb.Style(style.TextColor(tok.TextMuted))
				tb.OnSubmit(commitCond).
					OnFocus(func(focused bool) {
						if !focused {
							commitCond()
						}
					})
			} else {
				ui.Text(firstNonEmpty(cond, "—")).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…")).TooltipTruncated()
			}
		}

		renderIntField := func(idx int, gid, draftSuffix, fieldKey, initStr, ph string, width float32, rowHover *ui.Signal[bool]) {
			if editable {
				buf := v.ensureWidgetDraft(fmt.Sprintf("gt_%s:%s:%d:%s", draftSuffix, moduleID, idx, gid), initStr)
				commitInt := func() {
					if strings.TrimSpace(*buf) != initStr {
						next := cloneRowsSlice(rows)
						if idx < len(next) {
							raw := strings.TrimSpace(*buf)
							if raw == "" {
								delete(next[idx], fieldKey)
							} else if nv, err := strconv.Atoi(raw); err == nil && nv > 0 {
								next[idx][fieldKey] = nv
							}
							v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
							v.invalidate()
						}
					}
				}
				ui.Box().Style(style.Width(width), style.NoShrink(true)).Children(func() {
					tb := BorderlessTextInput(tok, buf, float32(tok.TextData), false, "")
					tb.Placeholder(func() string {
						if rowHover.Get() || touchMode || initStr != "" {
							return ph
						}
						return "—"
					}).Keyboard(ui.KeyboardNumber)
					tb.Key(fmt.Sprintf("gt-%s:%s:%d", draftSuffix, moduleID, idx))
					tb.Label(fmt.Sprintf("组别 %d %s", idx+1, ph))
					tb.Style(style.FontFeatures("tnum"))
					tb.OnSubmit(commitInt).
						OnFocus(func(focused bool) {
							if !focused {
								commitInt()
							}
						})
				})
			} else {
				ui.Box().Style(style.Width(width), style.NoShrink(true)).Children(func() {
					ui.Text(firstNonEmpty(initStr, "—")).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true))
				})
			}
		}

		renderDeleteBtn := func(idx int, gid string) {
			if !editable {
				return
			}
			delAttrs := []style.Attr{
				style.Width(float32(tok.Spacing24)),
				style.NoShrink(true),
				ui.Animate(&ui.Transition{Animation: theme.MotionMicroFade, Opacity: true}),
			}
			if v.MobileCompact {
				delAttrs = append(delAttrs, style.Opacity(1))
			} else {
				delAttrs = append(delAttrs,
					style.Opacity(0),
					style.GroupHover(style.Opacity(1)),
					style.GroupFocusWithin(style.Opacity(1)),
				)
			}
			delWrap := ui.Box().Key(fmt.Sprintf("gt-del:%s:%d:%s", moduleID, idx, gid)).Style(delAttrs...)
			delWrap.Children(func() {
				delIcon := lucide.X()
				if v.MobileCompact {
					delIcon = lucide.Trash()
				}
				compactIconButton(delIcon, "删除组别").OnClick(func() {
					next := removeSliceIndex(rows, idx)
					v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
					v.invalidate()
				})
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

		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
			if len(rows) == 0 {
				ui.Text("暂无实验分组").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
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
					dotsColW := float32(tok.Spacing48) * 1.15
					showDotCol := false
					for _, rIdx := range coreIndices {
						_, _, rRole, _, _, _, _, rTechR := rowMeta(rIdx, rows[rIdx])
						if !strings.EqualFold(rRole, "blank") && rTechR > 0 {
							showDotCol = true
							break
						}
					}
					ui.ScrollView().Key("ugt-mscroll:"+moduleID).Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill), style.MinWidth(0)).Children(func() {
						ui.Column().Style(style.MinWidth(style.Fill)).Children(func() {
					// Desktop Factor Matrix Header
					ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Box().Style(style.Width(float32(tok.Spacing8)), style.NoShrink(true))
						ui.Text("组别").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted), style.Grow(2), style.MinWidth(float32(tok.Spacing48)*1.8))
						for _, f := range factorCols {
							ui.Row().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
								ui.Text(f).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…")).TooltipTruncated()
							})
						}
						ui.Box().Style(style.Width(float32(tok.Spacing48)), style.NoShrink(true)).Children(func() {
							ui.Text("n").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted), style.SingleLine(true))
						})
						if showTechRepCol {
							ui.Box().Style(style.Width(float32(tok.Spacing48)*1.05), style.NoShrink(true)).Children(func() {
								ui.Text("复孔").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted), style.SingleLine(true))
							})
						}
						if showDotCol {
							ui.Box().Style(style.Width(dotsColW), style.NoShrink(true)).Children(func() {
								ui.Text("排布").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted), style.SingleLine(true))
							})
						}
						if editable {
							ui.Box().Style(style.Width(float32(tok.Spacing24)), style.NoShrink(true))
						}
					})

					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Line1))
					ui.Column().Style(
						style.Width(style.Fill),
					).Dividers(style.Rule{Width: 1, Color: tok.Line1}).Children(func() {
					for _, idx := range coreIndices {
						idx := idx
						rm := rows[idx]
						gid, gname, role, _, indStr, repStr, indN, techR := rowMeta(idx, rm)
						fm, _ := rm["factors"].(map[string]any)
						rowHover := ui.NewSignal(false)
						rowAttrs := []style.Attr{
							style.Width(style.Fill),
							style.MinHeight(float32(tok.Spacing32)),
							style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
							style.Background(style.Transparent),
							style.Align(style.Center),
							style.Gap(float32(tok.Spacing8)),
							style.Hover(style.Background(tok.Fill1)),
							ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
						}
						if touchMode {
							rowAttrs = append(rowAttrs, style.MinHeight(float32(tok.Spacing32)+float32(tok.Spacing8)))
						}
						row := ui.Row().Key(fmt.Sprintf("ugt-mrow:%s:%d:%s", moduleID, idx, gid)).Style(rowAttrs...).Group().OnHover(rowHover.Set)
						row.Children(func() {
							dotColor := plateui.GroupColorIndexed(gid, idxMap, dark)
							ui.Box().
								Style(style.Width(float32(tok.Spacing8)), style.Height(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.NoShrink(true), style.Background(dotColor))
							ui.Row().Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*1.8), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
									renderNameField(idx, gid, gname)
								})
								if role == "control" || role == "vehicle" {
									ui.Text(groupRoleLabel(role)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.NoShrink(true), style.SingleLine(true))
								}
							})
							for _, f := range factorCols {
								f := f
								var raw any
								if fm != nil {
									raw = fm[f]
								}
								state, disp := classifyFactorValue(raw)
								cell := ui.Row().Key(fmt.Sprintf("ugt-fcell:%s:%d:%s:%s", moduleID, idx, gid, f)).
									Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)), style.Justify(style.Center), style.Align(style.Center))
								cell.Children(func() {
									if editable && (state == "present" || state == "absent") {
										btn := ui.ButtonBase().Key(fmt.Sprintf("ugt-ftog:%s:%d:%s:%s", moduleID, idx, gid, f)).
											Style(
												style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
												style.Radius(float32(tok.ControlRadius)),
												style.Hover(style.Background(tok.Elevated)),
												ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
											).
											Label(fmt.Sprintf("%s %s", gname, f))
										btn.Children(func() {
											if state == "present" {
												ui.Box().
													Style(style.Width(float32(tok.Spacing8)), style.Height(float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Background(tok.Accent))
											} else {
												ui.Text("—").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted.Alpha(0.55)), style.SingleLine(true))
											}
										})
										btn.OnClick(func() {
											next := cloneRowsSlice(rows)
											if idx < len(next) {
												nf := cloneRowFactorsMap(next[idx])
												nf[f] = state == "absent"
												next[idx]["factors"] = nf
												v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
												v.invalidate()
											}
										})
									} else {
										switch state {
										case "present":
											ui.Box().
												Style(style.Width(float32(tok.Spacing8)), style.Height(float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Background(tok.Accent))
										case "value":
											ui.Row().Style(style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(0), style.Align(style.Center)).Children(func() {
												ui.Text(disp).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true))
											})
										default:
											ui.Text("—").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted.Alpha(0.55)), style.SingleLine(true))
										}
									}
								})
							}
							if strings.EqualFold(role, "blank") {
								ui.Box().Style(style.Width(float32(tok.Spacing48)), style.NoShrink(true)).Children(func() {
									ui.Text(fmt.Sprintf("%d 孔", v.blankWellCountForGroup(gid, role, indN, techR))).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.NoShrink(true), style.SingleLine(true))
								})
							} else {
								renderIntField(idx, gid, "n", "independent_n", indStr, "n", float32(tok.Spacing48), rowHover)
							}
							if showTechRepCol {
								if strings.EqualFold(role, "blank") {
									ui.Box().Style(style.Width(float32(tok.Spacing48)*1.05), style.NoShrink(true)).Children(func() {
										ui.Text("—").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
									})
								} else {
									renderIntField(idx, gid, "rep", "technical_repeats", repStr, "复孔", float32(tok.Spacing48)*1.05, rowHover)
								}
							}
							if showDotCol {
								ui.Row().Style(style.Width(dotsColW), style.Align(style.Center), style.NoShrink(true)).Children(func() {
									if !strings.EqualFold(role, "blank") && techR > 0 {
										if editable {
											v.renderEditableGroupDotMatrix(tok, moduleID, rows, idx, gid, role, int(indN), int(techR), dotColor)
										} else {
											renderGroupDotMatrix(tok, role, int(indN), int(techR), dotColor)
										}
									}
								})
							}
							renderDeleteBtn(idx, gid)
						})
					}
					})
						})
					})
				} else if len(coreIndices) > 0 {
					// Compact or >5 factors: clean multi-row cards (full-width name row 1, wrapping role+n row 2, chips row 3)
					for _, idx := range coreIndices {
						idx := idx
						rm := rows[idx]
						gid, gname, role, cond, indStr, repStr, indN, techR := rowMeta(idx, rm)
						fm, _ := rm["factors"].(map[string]any)
						rowHover := ui.NewSignal(false)
						rowAttrs := []style.Attr{
							style.Width(style.Fill),
							style.Padding(float32(tok.Spacing4), float32(tok.Spacing4)),
							style.Radius(float32(tok.ControlRadius)),
							style.Align(style.Start),
							style.Gap(float32(tok.Spacing8)),
							style.Hover(style.Background(tok.SelectedRow)),
							ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
						}
						if touchMode {
							rowAttrs = append(rowAttrs, style.MinHeight(float32(tok.Spacing32)+float32(tok.Spacing8)))
						}
						row := ui.Row().Key(fmt.Sprintf("ugt-crow:%s:%d:%s", moduleID, idx, gid)).Style(rowAttrs...).Group().OnHover(rowHover.Set)
						row.Children(func() {
							dotColor := plateui.GroupColorIndexed(gid, idxMap, dark)
							ui.Box().
								Style(style.Width(float32(tok.Spacing8)), style.Height(float32(tok.Spacing8)), style.Margin(float32(tok.Spacing8), 0, 0, 0), style.Radius(float32(tok.ControlRadius)), style.NoShrink(true), style.Background(dotColor))
							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
								// Row 1: full-width group name (never crushed beside role/n)
								ui.Box().Style(style.Width(style.Fill)).Children(func() {
									renderNameField(idx, gid, gname)
								})
								// Row 2: wrapping role + n / replicates
								ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
									if role == "control" || role == "vehicle" {
										ui.Text(groupRoleLabel(role)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.NoShrink(true), style.SingleLine(true))
									}
									nBadge := "—"
									if strings.EqualFold(role, "blank") {
										nBadge = fmt.Sprintf("%d 个空白孔", v.blankWellCountForGroup(gid, role, indN, techR))
									} else if indN > 0 && techR > 0 {
										nBadge = fmt.Sprintf("n=%d×%d", int(indN), int(techR))
									} else if indN > 0 {
										nBadge = fmt.Sprintf("n=%d", int(indN))
									} else if techR > 0 {
										nBadge = fmt.Sprintf("%d复孔", int(techR))
									}
									if editable {
										if strings.EqualFold(role, "blank") {
											ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
												renderIntField(idx, gid, "rep", "technical_repeats", repStr, "复孔", float32(tok.Spacing24)+float32(tok.Spacing8), rowHover)
												ui.Text("个空白孔").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.NoShrink(true))
											})
										} else {
											ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
												if indStr != "" {
													ui.Text("n=").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
												}
												renderIntField(idx, gid, "n", "independent_n", indStr, "n", float32(tok.Spacing24)+float32(tok.Spacing4), rowHover)
											})
										}
									} else {
										ui.Text(nBadge).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.NoShrink(true), style.SingleLine(true))
									}
								})
								// Row 3: active factor chips or condition fallback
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
								ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing4))).Children(func() {
									if len(activeChips) == 0 {
										fallback := firstNonEmpty(cond, "基准 / 无添加")
										ui.Text(fallback).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…")).TooltipTruncated()
									} else {
										for _, chip := range activeChips {
											ui.Row().Style(style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(0)).Children(func() {
												ui.Text(chip).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true))
											})
										}
									}
								})
							})
							_ = repStr
							renderDeleteBtn(idx, gid)
						})
					}
				}

				// Hairline-separated QC & Calibration Footer
				if len(qcIndices) > 0 {
					ui.Box().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), 0)).Children(func() {
						ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
					})
					ui.Row().Style(style.Width(style.Fill), style.Padding(0, float32(tok.Spacing4)), style.Align(style.Center)).Children(func() {
						ui.Textf("质控与校准（%d）", len(qcIndices)).
							Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted))
					})
					for _, idx := range qcIndices {
						idx := idx
						rm := rows[idx]
						gid, gname, role, cond, indStr, _, indN, _ := rowMeta(idx, rm)
						rowHover := ui.NewSignal(false)
						rowAttrs := []style.Attr{
							style.Width(style.Fill),
							style.Padding(float32(tok.Spacing4), float32(tok.Spacing4)),
							style.Radius(float32(tok.ControlRadius)),
							style.Align(style.Center),
							style.Gap(float32(tok.Spacing8)),
							style.Hover(style.Background(tok.SelectedRow)),
							ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
						}
						if touchMode {
							rowAttrs = append(rowAttrs, style.MinHeight(float32(tok.Spacing32)+float32(tok.Spacing8)))
						}
						row := ui.Row().Key(fmt.Sprintf("ugt-qrow:%s:%d:%s", moduleID, idx, gid)).Style(rowAttrs...).Group().OnHover(rowHover.Set)
						row.Children(func() {
							dotColor := plateui.GroupColorIndexed(gid, idxMap, dark)
							ui.Box().
								Style(style.Width(float32(tok.Spacing8)), style.Height(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.NoShrink(true), style.Background(dotColor))
							if compact {
								ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
									// Row 1: full-width group name
									ui.Box().Style(style.Width(style.Fill)).Children(func() {
										renderNameField(idx, gid, gname)
									})
									// Row 2: wrapping role + n
									ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
										ui.Box().Style(style.NoShrink(true)).Children(func() {
											renderRoleField(idx, gid, role)
										})
										if strings.EqualFold(role, "blank") {
											ui.Text(fmt.Sprintf("%d 个空白孔", v.blankWellCountForGroup(gid, role, indN, 0))).
												Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.NoShrink(true))
										} else if indN > 0 || editable {
											ui.Textf("n=%s", firstNonEmpty(indStr, "—")).
												Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.NoShrink(true))
										}
									})
									// Row 3: full-width condition
									if cond != "" || editable {
										ui.Box().Style(style.Width(style.Fill)).Children(func() {
											renderCondField(idx, gid, cond, rowHover)
										})
									}
								})
							} else {
								ui.Box().Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*1.6)).Children(func() {
									renderNameField(idx, gid, gname)
								})
								ui.Box().Style(style.Width(float32(tok.Spacing48)*1.8), style.NoShrink(true)).Children(func() {
									renderRoleField(idx, gid, role)
								})
								ui.Box().Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*1.6)).Children(func() {
									renderCondField(idx, gid, cond, rowHover)
								})
								if strings.EqualFold(role, "blank") {
									ui.Text(fmt.Sprintf("%d 个空白孔", v.blankWellCountForGroup(gid, role, indN, 0))).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.NoShrink(true), style.SingleLine(true))
								} else if indN > 0 || editable {
									renderIntField(idx, gid, "n", "independent_n", indStr, "n", float32(tok.Spacing48), rowHover)
								} else {
									ui.Box().Style(style.Width(float32(tok.Spacing48)), style.NoShrink(true))
								}
							}
							renderDeleteBtn(idx, gid)
						})
					}
				}
			} else {
				// Legacy condition-only group_table (auto-hides empty 复孔 column until data exists or user toggles + 复孔)
				nColW := float32(tok.Spacing48) * 0.95
				repColW := float32(tok.Spacing48) * 1.05
				dotsColW := float32(tok.Spacing48) * 1.15
				hasAnyDots := false
				for idx, rm := range rows {
					_, _, _, _, _, _, _, rTechR := rowMeta(idx, rm)
					if rTechR > 0 {
						hasAnyDots = true
						break
					}
				}
				renderLegacyRows := func() {
				if !compact {
					ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Box().Style(style.Width(float32(tok.Spacing8)), style.NoShrink(true))
						ui.Text("组别").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted), style.Grow(2), style.MinWidth(float32(tok.Spacing48)*1.6))
						ui.Text("角色").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted), style.Width(float32(tok.Spacing48)*1.8), style.NoShrink(true))
						ui.Text("处理条件").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted), style.Grow(2), style.MinWidth(float32(tok.Spacing48)*1.6))
						ui.Text("n").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted), style.Width(nColW), style.NoShrink(true))
						if showTechRepCol {
							ui.Text("复孔").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted), style.Width(repColW), style.NoShrink(true))
						}
						if hasAnyDots {
							ui.Text("排布").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted), style.Width(dotsColW), style.NoShrink(true))
						}
						if editable {
							ui.Box().Style(style.Width(float32(tok.Spacing24)), style.NoShrink(true))
						}
					})
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Line1))
				}

				ui.Column().Style(
					style.Width(style.Fill),
				).Dividers(style.Rule{Width: 1, Color: tok.Line1}).Children(func() {
				for idx, rm := range rows {
					idx, rm := idx, rm
					gid, gname, role, cond, indStr, repStr, indN, techR := rowMeta(idx, rm)
					rowHover := ui.NewSignal(false)
					rowAttrs := []style.Attr{
						style.Width(style.Fill),
						style.MinHeight(float32(tok.Spacing32)),
						style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						style.Background(style.Transparent),
						style.Align(style.Center),
						style.Gap(float32(tok.Spacing8)),
						style.Hover(style.Background(tok.Fill1)),
						ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
					}
					if touchMode {
						rowAttrs = append(rowAttrs, style.MinHeight(float32(tok.Spacing32)+float32(tok.Spacing8)))
					}
					row := ui.Row().Key(fmt.Sprintf("ugt-row:%s:%d:%s", moduleID, idx, gid)).Style(rowAttrs...).Group().OnHover(rowHover.Set)
					row.Children(func() {
						dotColor := plateui.GroupColorIndexed(gid, idxMap, dark)
						ui.Box().
							Style(style.Width(float32(tok.Spacing8)), style.Height(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.NoShrink(true), style.Background(dotColor))
						if compact {
							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
								// Row 1: full-width group name (never crushed beside role dropdown)
								ui.Box().Style(style.Width(style.Fill)).Children(func() {
									renderNameField(idx, gid, gname)
								})
								// Row 2: wrapping role selector + n + 复孔 + optional replicate dots
								ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
									ui.Box().Style(style.NoShrink(true)).Children(func() {
										renderRoleField(idx, gid, role)
									})
									nBadge := "—"
									if strings.EqualFold(role, "blank") {
										nBadge = fmt.Sprintf("%d 个空白孔", v.blankWellCountForGroup(gid, role, indN, techR))
									} else if indN > 0 && techR > 0 {
										nBadge = fmt.Sprintf("n=%d×%d", int(indN), int(techR))
									} else if indN > 0 {
										nBadge = fmt.Sprintf("n=%d", int(indN))
									} else if techR > 0 {
										nBadge = fmt.Sprintf("%d复孔", int(techR))
									}
									if editable {
										if strings.EqualFold(role, "blank") {
											ui.Row().Style(
												style.NoShrink(true),
												style.Align(style.Center),
												style.Gap(float32(tok.Spacing4)*0.5),
											).Children(func() {
												renderIntField(idx, gid, "rep", "technical_repeats", repStr, "复孔", float32(tok.Spacing24)+float32(tok.Spacing8), rowHover)
												ui.Text("个空白孔").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.NoShrink(true))
											})
										} else {
											ui.Row().Style(
												style.NoShrink(true),
												style.Align(style.Center),
												style.Gap(float32(tok.Spacing4)*0.5),
											).Children(func() {
												if indStr != "" {
													ui.Text("n=").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
												}
												renderIntField(idx, gid, "n", "independent_n", indStr, "n", float32(tok.Spacing24)+float32(tok.Spacing4), rowHover)
												if repStr != "" || rowHover.Get() || v.MobileCompact {
													ui.Text("×").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
													renderIntField(idx, gid, "rep", "technical_repeats", repStr, "复孔", float32(tok.Spacing24)+float32(tok.Spacing8), rowHover)
												}
											})
										}
									} else {
										ui.Text(nBadge).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.NoShrink(true), style.SingleLine(true))
									}
									if !strings.EqualFold(role, "blank") && techR > 0 {
										if editable {
											v.renderEditableGroupDotMatrix(tok, moduleID, rows, idx, gid, role, int(indN), int(techR), dotColor)
										} else {
											renderGroupDotMatrix(tok, role, int(indN), int(techR), dotColor)
										}
									}
								})
								// Row 3: full-width treatment condition
								if cond != "" || editable {
									ui.Box().Style(style.Width(style.Fill)).Children(func() {
										renderCondField(idx, gid, cond, rowHover)
									})
								}
							})
						} else {
							ui.Box().Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*1.6)).Children(func() {
								renderNameField(idx, gid, gname)
							})
							ui.Box().Style(style.Width(float32(tok.Spacing48)*1.8), style.NoShrink(true)).Children(func() {
								renderRoleField(idx, gid, role)
							})
							ui.Box().Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*1.6)).Children(func() {
								renderCondField(idx, gid, cond, rowHover)
							})
							if strings.EqualFold(role, "blank") {
								blankCnt := v.blankWellCountForGroup(gid, role, indN, techR)
								if showTechRepCol {
									ui.Box().Style(style.Width(nColW), style.NoShrink(true)).Children(func() {
										ui.Text("—").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
									})
									if editable {
										renderIntField(idx, gid, "rep", "technical_repeats", repStr, "复孔", repColW, rowHover)
									} else {
										ui.Box().Style(style.Width(repColW), style.NoShrink(true)).Children(func() {
											ui.Text(fmt.Sprintf("%d 孔", blankCnt)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
										})
									}
								} else {
									ui.Box().Style(style.Width(nColW), style.NoShrink(true)).Children(func() {
										ui.Text(fmt.Sprintf("%d 孔", blankCnt)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
									})
								}
							} else {
								renderIntField(idx, gid, "n", "independent_n", indStr, "n", nColW, rowHover)
								if showTechRepCol {
									renderIntField(idx, gid, "rep", "technical_repeats", repStr, "复孔", repColW, rowHover)
								}
							}
							if hasAnyDots {
								ui.Row().Style(style.Width(dotsColW), style.Align(style.Center), style.NoShrink(true)).Children(func() {
									if strings.EqualFold(role, "blank") {
										ui.Text(fmt.Sprintf("%d 个空白孔", v.blankWellCountForGroup(gid, role, indN, techR))).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
									} else if techR > 0 {
										if editable {
											v.renderEditableGroupDotMatrix(tok, moduleID, rows, idx, gid, role, int(indN), int(techR), dotColor)
										} else {
											renderGroupDotMatrix(tok, role, int(indN), int(techR), dotColor)
										}
									}
								})
							}
						}
						renderDeleteBtn(idx, gid)
					})
				}
				})
				}
				if compact {
					renderLegacyRows()
				} else {
					ui.ScrollView().Key("ugt-lscroll:"+moduleID).Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill), style.MinWidth(0)).Children(func() {
						ui.Column().Style(style.MinWidth(style.Fill)).Children(renderLegacyRows)
					})
				}
			}

			if editable {
				addFacOpen := v.ensureWidgetBool("gt_add_fac_open:" + moduleID)
				addFacDraft := v.ensureWidgetDraft("gt_add_fac_name:"+moduleID, "")
				commitAddFactor := func() {
					colName := strings.TrimSpace(*addFacDraft)
					if colName == "" {
						return
					}
					nextFactors := make([]any, 0, len(factorCols)+1)
					exists := false
					for _, f := range factorCols {
						nextFactors = append(nextFactors, f)
						if strings.EqualFold(f, colName) {
							exists = true
						}
					}
					if !exists {
						nextFactors = append(nextFactors, colName)
					}
					nextRows := cloneRowsSlice(rows)
					for idx := range nextRows {
						fm := cloneRowFactorsMap(nextRows[idx])
						if _, ok := fm[colName]; !ok {
							fm[colName] = false
						}
						nextRows[idx]["factors"] = fm
					}
					*addFacDraft = ""
					*addFacOpen = false
					v.emitAnyModuleEdit(moduleID, map[string]any{
						"factors": nextFactors,
						"rows":    nextRows,
					})
					v.invalidate()
				}

				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Justify(style.Start), style.Gap(float32(tok.Spacing8)), style.Padding(float32(tok.Spacing4)*0.5, 0, 0, 0)).Children(func() {
					components.Button("+ 添加组", components.ButtonGhost).OnClick(func() {
						next := cloneRowsSlice(rows)
						usedIDs := make(map[string]bool, len(next))
						maxN := 0
						for _, rm := range next {
							id := strings.TrimSpace(textValue(rm, "id"))
							if id != "" {
								usedIDs[id] = true
								if strings.HasPrefix(id, "g-") {
									if num, err := strconv.Atoi(strings.TrimPrefix(id, "g-")); err == nil && num > maxN {
										maxN = num
									}
								}
							}
						}
						n := maxN + 1
						if n < 1 {
							n = 1
						}
						for usedIDs[fmt.Sprintf("g-%d", n)] {
							n++
						}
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
						v.invalidate()
					})

					if !compact && !showTechRepCol {
						addRepBtn := components.Button("+ 复孔", components.ButtonGhost)
						addRepBtn.Key("gt-add-rep-btn:" + moduleID)
						addRepBtn.OnClick(func() {
							*techRepToggle = true
							v.invalidate()
						})
					}

					if !*addFacOpen {
						addFacBtn := components.Button("+ 因子列", components.ButtonGhost)
						addFacBtn.Key("gt-add-fac-btn:" + moduleID)
						addFacBtn.OnClick(func() {
							*addFacOpen = true
							v.invalidate()
						})
					} else {
						ui.Box().Style(style.Width(float32(tok.Spacing48) * 3.2)).Children(func() {
							tb := BorderlessTextInput(tok, addFacDraft, float32(tok.TextMeta), false, "因子名（如 Van / 浓度）")
							tb.OnSubmit(commitAddFactor)
						})
						okBtn := components.Button("添加因子", components.ButtonSecondary)
						okBtn.Key("gt-add-fac-confirm:" + moduleID)
						okBtn.OnClick(commitAddFactor)
						cancelBtn := components.Button("取消", components.ButtonGhost)
						cancelBtn.OnClick(func() {
							*addFacDraft = ""
							*addFacOpen = false
							v.invalidate()
						})
					}
				})
			}
		})
	})
}

func (v *View) blankWellCountForGroup(gid, role string, indN, techR float64) int {
	if !strings.EqualFold(strings.TrimSpace(role), "blank") {
		return 0
	}
	if v != nil && v.Doc != nil {
		flat, _ := flattenModules(v.Doc.Modules)
		for _, m := range flat {
			if m.Kind == "plate" && m.Plate != nil {
				if ws, ok := m.Plate.Groups[gid]; ok && len(ws) > 0 {
					return len(ws)
				}
			}
		}
	}
	if indN > 0 && techR > 0 {
		return int(indN * techR)
	}
	if techR > 0 {
		return int(techR)
	}
	if indN > 0 {
		return int(indN)
	}
	return 0
}

// canonicalGroupRoleOptions is the single source of truth for group role
// dropdowns; every option maps to a strictly unique display label.
var canonicalGroupRoleOptions = []string{
	"control",
	"treatment",
	"positive_control",
	"negative_control",
	"vehicle",
	"reference",
	"blank",
}

func groupRoleBadge(role string) {
	switch role {
	case "treatment":
		inlineBadge(groupRoleLabel(role), components.BadgeAccent)
	default:
		inlineBadge(groupRoleLabel(role))
	}
}

func groupRoleLabel(role string) string {
	switch role {
	case "control":
		return "对照组"
	case "treatment":
		return "处理组"
	case "synergy", "synergistic":
		return "联合处理组"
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

func (v *View) renderParamTable(data map[string]any) {
	c := ui.Current()
	t := c.Theme()
	tok := theme.GetTokens(t)
	moduleID := textValue(data, "id")
	title := firstNonEmpty(textValue(data, "title"), "实验条件")
	editableDesign := v.Mode == ModeDesign && !v.ReadOnly && v.Can(PermDocumentEdit)
	interactiveRun := v.Mode == ModeRun && !v.ReadOnly
	rows := mapSlice(data["rows"])

	if v.UnifiedLive {
		v.renderUnifiedParamTable(tok, moduleID, title, rows, editableDesign)
		return
	}

	moduleCardFrame(v, lucide.SlidersHorizontal(), title, fmt.Sprintf("%d 项参数", len(rows)), nil, func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
			pCols := []ui.TableColumn{
				{ID: "param", Title: "参数", MinWidth: 160},
				{ID: "planned", Title: "计划值", Width: float32(tok.Spacing48) * 2.5, Align: style.End},
			}
			if v.Mode == ModeRun {
				pCols = append(pCols, ui.TableColumn{ID: "actual", Title: "实测 / 记录", Width: float32(tok.Spacing48) * 3.8})
			} else if editableDesign {
				pCols = append(pCols, ui.TableColumn{ID: "act", Title: "", Width: float32(tok.Spacing32) + float32(tok.Spacing8), Fixed: true})
			}
			renderInlineTable(tok, pCols, len(rows), func(idx, col int) {
				rm := rows[idx]
				key := firstNonEmpty(textValue(rm, "key"), fmt.Sprintf("p-%d", idx))
				label := firstNonEmpty(textValue(rm, "label"), key)
				unit := textValue(rm, "unit")
				note := textValue(rm, "note")
				valStr := formatAnyValue(rm["value"])
				recActual, hasRA := rm["record_actual"].(bool)
				allowActual := !hasRA || recActual
				switch col {
				case 0:
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
						ui.Text(label).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
						if note != "" {
							ui.Text(note).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						}
					})
				case 1:
					plannedDisplay := valStr
					if unit != "" {
						plannedDisplay += " " + unit
					}
					ui.Text(plannedDisplay).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"))
				case 2:
					if v.Mode == ModeRun {
						stateKey := v.StepID + ":" + moduleID + ":" + key
						recorded := v.ActualParams[stateKey]
						if recorded == "" {
							recorded = v.ActualParams[key]
						}
						if allowActual && interactiveRun {
							buf := v.ensureWidgetDraft("pt:"+stateKey, recorded)
							bufSig := stringSignalFromPtr(v, "pt:"+stateKey, buf)
							ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)), style.Align(style.Center)).Children(func() {
								ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
									components.TextBox(bufSig, components.TextBoxOptions{Placeholder: firstNonEmpty(unit, "实测值")}).Style(style.Width(style.Fill))
								})
								components.Button("记录", components.ButtonSecondary).OnClick(func() {
									if strings.TrimSpace(*buf) != "" && v.OnRecordActualParam != nil {
										v.OnRecordActualParam(v.StepID, moduleID, key, strings.TrimSpace(*buf), unit)
										v.invalidate()
									}
								})
							})
						} else if recorded != "" {
							disp := strings.TrimSpace(recorded)
							if unit != "" && !strings.HasSuffix(disp, unit) {
								disp += " " + unit
							}
							inlineBadge("实测 "+disp, components.BadgeSuccess)
						} else {
							ui.Text("—").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						}
					} else if editableDesign {
						delBtn := compactIconButton(lucide.Trash(), "删除参数").OnClick(func() {
							next := removeSliceIndex(rows, idx)
							v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
							v.invalidate()
						})
						components.Tooltip(delBtn, "删除此参数项")
					}
				}
			})

			if editableDesign {
				newLabel := v.ensureWidgetDraft("pt:"+moduleID+":label", "")
				newVal := v.ensureWidgetDraft("pt:"+moduleID+":val", "")
				newUnit := v.ensureWidgetDraft("pt:"+moduleID+":unit", "")
				lblSig := stringSignalFromPtr(v, "pt:"+moduleID+":label", newLabel)
				valSig := stringSignalFromPtr(v, "pt:"+moduleID+":val", newVal)
				unitSig := stringSignalFromPtr(v, "pt:"+moduleID+":unit", newUnit)
				addParam := func() {
					if strings.TrimSpace(*newLabel) == "" || strings.TrimSpace(*newVal) == "" {
						return
					}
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
					lblSig.Set("")
					valSig.Set("")
					unitSig.Set("")
					v.invalidate()
				}
				if isMobileAsterdocViewport(v) {
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Padding(float32(tok.Spacing8), 0, 0, 0)).Children(func() {
						components.TextBox(lblSig, components.TextBoxOptions{Placeholder: "新参数名（如 OD600）"}).Style(style.Width(style.Fill))
						ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
							ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
								components.TextBox(valSig, components.TextBoxOptions{Placeholder: "计划值"}).Style(style.Width(style.Fill))
							})
							ui.Box().Style(style.Width(float32(tok.Spacing48) * 1.5)).Children(func() {
								components.TextBox(unitSig, components.TextBoxOptions{Placeholder: "单位"}).Style(style.Width(style.Fill))
							})
							components.Button("添加参数", components.ButtonSecondary).Style(style.NoShrink(true)).OnClick(addParam)
						})
					})
				} else {
					ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Padding(float32(tok.Spacing8), 0, 0, 0), style.Align(style.Center)).Children(func() {
						ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
							components.TextBox(lblSig, components.TextBoxOptions{Placeholder: "新参数名（如 OD600）"}).Style(style.Width(style.Fill))
						})
						ui.Box().Style(style.Width(float32(tok.Spacing48) * 2)).Children(func() {
							components.TextBox(valSig, components.TextBoxOptions{Placeholder: "计划值"}).Style(style.Width(style.Fill))
						})
						ui.Box().Style(style.Width(float32(tok.Spacing48) * 1.5)).Children(func() {
							components.TextBox(unitSig, components.TextBoxOptions{Placeholder: "单位"}).Style(style.Width(style.Fill))
						})
						components.Button("添加参数", components.ButtonSecondary).OnClick(addParam)
					})
				}
			}
		})
	})
}

func (v *View) renderUnifiedParamTable(tok theme.Tokens, moduleID, title string, rows []map[string]any, editableDesign bool) {
	// Compact Instrument Spec Grid: muted labels on top, tight bold value+unit below,
	// with click-to-edit inline tiles and full-width rows for long optical/instrument specs.
	renderUnifiedModuleShell(v, lucide.SlidersHorizontal(), moduleID, title, fmt.Sprintf("%d 项", len(rows)), editableDesign, nil, func() {
		editingKeyPtr := v.ensureWidgetDraft("pt_editing:"+moduleID, "")
		touchMode := v.MobileCompact || isMobileAsterdocViewport(v)
		cw := v.effectiveContainerWidth()
		colsPerRow := 3
		if v.inPairedRow || touchMode || (cw > 0 && cw < 640) {
			colsPerRow = 2
		}
		if cw > 0 && cw < 340 {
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

			tileHoverSig := ui.NewSignal(false)
			tileAttrs := []style.Attr{
				style.Grow(1),
				style.MinWidth(0),
				style.Padding(float32(tok.Spacing8), float32(tok.Spacing4)),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(style.Transparent),
				style.Gap(float32(tok.Spacing4)),
			}
			if isEditingTile {
					tileAttrs = append(tileAttrs,
						style.Background(tok.Surface),
						style.BorderWidth(1),
						style.BorderColor(tok.BorderFocused),
						style.Padding(float32(tok.Spacing8), float32(tok.Spacing8)),
					)
			} else {
				tileAttrs = append(tileAttrs, style.Hover(style.Background(tok.GhostHover)), ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}))
			}
			tile := ui.Column().Key(fmt.Sprintf("live-pt:%s:%d:%s", moduleID, idx, key)).
				Style(tileAttrs...).
				OnHover(tileHoverSig.Set)

			tile.Children(func() {
				// Top row: muted label + optional pantry + hover/active actions
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0)).TooltipTruncated()
					if locText != "" {
						ui.ButtonBase().Style(style.Padding(0, float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Hover(style.Background(tok.GhostHover)), style.NoShrink(true)).
							Children(func() {
								ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
									ui.Icon(lucide.MapPin()).Style(style.Width(float32(tok.Spacing12)), style.Height(float32(tok.Spacing12)), style.TextColor(tok.TextMuted))
									ui.Text(locText).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
								})
							}).
							OnClick(func() {
								if v.OnLocatePantryCode != nil {
									v.OnLocatePantryCode(pantryCode)
								}
							})
					}
					if !*devOpenPtr && !v.ReadOnly && (touchMode || v.Mode == ModeProtocol) {
						ui.Show(func() bool { return tileHoverSig.Get() || touchMode }, func() {
							components.Button("记偏离", components.ButtonGhost).OnClick(func() {
								*devOpenPtr = true
								v.invalidate()
							})
						})
					}
					if editableDesign && len(rows) > 1 && (isEditingTile || touchMode) {
						compactIconButton(lucide.X(), "删除参数").OnClick(func() {
							if *editingKeyPtr == key {
								*editingKeyPtr = ""
							}
							next := removeSliceIndex(rows, idx)
							v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
							v.invalidate()
						})
					}
				})

				// Main value + unit (hero) OR compact inline editor when clicked
				if isEditingTile {
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
						lblBuf := v.ensureWidgetDraft(fmt.Sprintf("pt_lbl:%s:%d:%s", moduleID, idx, key), label)
						commitLbl := func() {
							if strings.TrimSpace(*lblBuf) != label && strings.TrimSpace(*lblBuf) != "" {
								next := cloneRowsSlice(rows)
								if idx < len(next) {
									next[idx]["label"] = strings.TrimSpace(*lblBuf)
									v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
									v.invalidate()
								}
							}
						}
						BorderlessTextInput(tok, lblBuf, float32(tok.TextMeta), false, "参数名").
							OnSubmit(commitLbl).
							OnFocus(func(focused bool) {
								if !focused {
									commitLbl()
								}
							})
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							valBuf := v.ensureWidgetDraft(fmt.Sprintf("pt_v:%s:%d:%s", moduleID, idx, key), valStr)
							ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
								commitVal := func() {
									if strings.TrimSpace(*valBuf) != valStr {
										next := cloneRowsSlice(rows)
										if idx < len(next) {
											raw := strings.TrimSpace(*valBuf)
											if num, err := strconv.ParseFloat(raw, 64); err == nil {
												next[idx]["value"] = num
											} else {
												next[idx]["value"] = raw
											}
											v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
											v.invalidate()
										}
									}
								}
								tbVal := BorderlessTextInput(tok, valBuf, float32(tok.TextData), true, "设定值")
								tbVal.Style(style.FontFeatures("tnum"))
								tbVal.OnSubmit(commitVal).
									OnFocus(func(focused bool) {
										if !focused {
											commitVal()
										}
									})
							})
							dispUnit := DisplayUnit(unit)
							unitBuf := v.ensureWidgetDraft(fmt.Sprintf("pt_u:%s:%d:%s", moduleID, idx, key), dispUnit)
							ui.Box().Style(style.Width(float32(tok.Spacing48)*1.25), style.NoShrink(true)).Children(func() {
								commitUnit := func() {
									if strings.TrimSpace(*unitBuf) != dispUnit {
										next := cloneRowsSlice(rows)
										if idx < len(next) {
											next[idx]["unit"] = normalizeUnitSymbol(strings.TrimSpace(*unitBuf))
											v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
											v.invalidate()
										}
									}
								}
								tb := BorderlessTextInput(tok, unitBuf, float32(tok.TextMeta), false, "单位")
								tb.Style(style.TextColor(tok.TextMuted))
								tb.OnSubmit(commitUnit).
									OnFocus(func(focused bool) {
										if !focused {
											commitUnit()
										}
									})
							})
							compactIconButton(lucide.Check(), "完成编辑").OnClick(func() {
								*editingKeyPtr = ""
								v.invalidate()
							})
						})
					})
				} else {
					disp := firstNonEmpty(valStr, "—")
					if unit != "" && valStr != "" {
						disp += " " + DisplayUnit(unit)
					}
					if editableDesign {
						valBtn := ui.ButtonBase().Key(fmt.Sprintf("pt-val-btn:%s:%d:%s", moduleID, idx, key)).
							Style(style.Width(style.Fill), style.Align(style.Start), style.Justify(style.Start)).Label(label + " " + disp)
						valBtn.Children(func() {
							ui.Text(disp).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
						})
						valBtn.OnClick(func() {
							*editingKeyPtr = key
							v.invalidate()
						})
					} else {
						ui.Text(disp).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
					}
				}

				// Deviation row (shown only when opened or already recorded)
				if *devOpenPtr {
					actBuf := v.ensureWidgetDraft(fmt.Sprintf("pt_act:%s:%d:%s", moduleID, idx, key), actualStr)
					devText, devMatch := paramDeviationDisplay(valStr, actualStr, unit)
					devBg := tok.WarningBg
					devFg := tok.WarningText
					if actualStr != "" && devMatch {
						devBg = tok.SuccessBg
						devFg = tok.SuccessText
					} else if actualStr == "" {
						devBg = tok.RecessedWell
						devFg = tok.TextMuted
					}
					if !v.ReadOnly {
						ui.Row().Key("pt-dev-box:"+moduleID+":"+key).Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4)), style.Padding(0, float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(devBg)).Children(func() {
							lblTxt := "实测"
							if actualStr != "" && devMatch {
								lblTxt = "实测一致"
							} else if actualStr != "" && devText != "" {
								lblTxt = devText
							}
							ui.Text(lblTxt).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(devFg), style.FontFeatures("tnum"), style.NoShrink(true), style.SingleLine(true))
							ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
								commitAct := func() {
									if strings.TrimSpace(*actBuf) != actualStr {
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
											v.invalidate()
										}
									}
								}
								tbAct := BorderlessTextInput(tok, actBuf, float32(tok.TextMeta), false, "实测值")
								tbAct.Style(style.FontFeatures("tnum"))
								tbAct.OnSubmit(commitAct).
									OnFocus(func(focused bool) {
										if !focused {
											commitAct()
										}
									})
							})
						})
					} else if actualStr != "" {
						ui.Row().Style(style.Padding(0, float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(devBg)).Children(func() {
							ui.Text(devText).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(devFg), style.FontFeatures("tnum"), style.SingleLine(true))
						})
					}
				}
			})
		}

		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
			for i := 0; i < len(shortIdxs); i += colsPerRow {
				if i > 0 {
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
				}
				end := i + colsPerRow
				if end > len(shortIdxs) {
					end = len(shortIdxs)
				}
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Stretch), style.Gap(float32(tok.Spacing12))).Children(func() {
					for j := i; j < end; j++ {
						renderTile(shortIdxs[j])
					}
					for pad := end - i; pad < colsPerRow; pad++ {
						ui.Box().Style(style.Grow(1), style.MinWidth(0))
					}
				})
			}

			for li, idx := range longIdxs {
				if li > 0 || len(shortIdxs) > 0 {
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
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
				ui.Row().Key(fmt.Sprintf("live-pt-long:%s:%d:%s", moduleID, idx, key)).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing4)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(float32(tok.Spacing48)*1.8))
					if isEditing {
						valBuf := v.ensureWidgetDraft(fmt.Sprintf("pt_v:%s:%d:%s", moduleID, idx, key), valStr)
						ui.Box().Style(style.Grow(2), style.MinWidth(0)).Children(func() {
							commitVal := func() {
								if strings.TrimSpace(*valBuf) != valStr {
									next := cloneRowsSlice(rows)
									if idx < len(next) {
										next[idx]["value"] = strings.TrimSpace(*valBuf)
										v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
										v.invalidate()
									}
								}
							}
							tbVal := BorderlessTextInput(tok, valBuf, float32(tok.TextData), true, "设定值")
							tbVal.Style(style.FontFeatures("tnum"))
							tbVal.OnSubmit(commitVal).
								OnFocus(func(focused bool) {
									if !focused {
										commitVal()
									}
								})
						})
						compactIconButton(lucide.Check(), "完成编辑").OnClick(func() {
							*editingKeyPtr = ""
							v.invalidate()
						})
					} else if editableDesign {
						valBtn := ui.ButtonBase().Key(fmt.Sprintf("pt-lval-btn:%s:%d:%s", moduleID, idx, key)).
							Style(style.NoShrink(true)).Label(disp)
						valBtn.Children(func() {
							ui.Text(disp).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
						})
						valBtn.OnClick(func() {
							*editingKeyPtr = key
							v.invalidate()
						})
					} else {
						ui.Text(disp).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
					}
				})
			}

			if editableDesign {
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.Start)).Children(func() {
					components.Button("+ 添加参数", components.ButtonGhost).OnClick(func() {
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
						v.invalidate()
					})
				})
			}
		})
	})
}

func (v *View) renderUnifiedDataTable(tok theme.Tokens, dark bool, data map[string]any, editableDesign bool) {
	_ = ui.Current()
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
		// Only implicitly bind when the document has exactly one plate;
		// never silently grab plate #0 when >= 2 plates exist without explicit container_ref/source_ref.
		var singlePlate *Plate
		plateCount := 0
		for _, m := range flattenAllDocModules(v.Doc) {
			if m.Kind == "plate" && m.Plate != nil {
				plateCount++
				singlePlate = m.Plate
				if plateCount > 1 {
					singlePlate = nil
					break
				}
			}
		}
		if plateCount == 1 {
			pl = singlePlate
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
	renderUnifiedModuleShell(v, lucide.TableProperties(), moduleID, title, dtMeta, editableDesign, func() {
		if hasGeom && *layoutDraft == "matrix" && len(numericCols) > 1 {
			var colOpts []asterdocSegOpt
			for _, ncm := range numericCols {
				nKey := textValue(ncm, "key")
				nLbl := firstNonEmpty(textValue(ncm, "label"), nKey)
				colOpts = append(colOpts, asterdocSegOpt{ID: nKey, Label: nLbl})
			}
			renderAsterdocSegmentedTrack(tok, "udt-mcol:"+moduleID, colOpts, *valColDraft, func(id string) {
				*valColDraft = id
				v.invalidate()
			})
		}
		if !v.ReadOnly || v.OnExportTidyCSV != nil {
			kit.PopoverMenuButton(compactIconButton(lucide.Ellipsis(), "表格选项与数据源绑定"), func(m *ui.Menu) {
				if !v.ReadOnly {
					m.Item("添加行").OnClick(func() {
						next := cloneRowsSlice(authoredRows)
						next = append(next, map[string]any{})
						v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
					})
					m.Item("添加列").OnClick(func() {
						nextCols := cloneRowsSlice(cols)
						n := len(nextCols) + 1
						nextCols = append(nextCols, map[string]any{
							"key":        fmt.Sprintf("c%d", n),
							"label":      fmt.Sprintf("列 %d", n),
							"value_kind": "number",
						})
						v.emitAnyModuleEdit(moduleID, map[string]any{"columns": nextCols})
					})
					m.Item("从剪贴板粘贴表格数据").OnClick(func() {
						clip := ui.Current().Clipboard().Text()
						if strings.TrimSpace(clip) != "" {
							v.applyClipboardToDataTableAt(moduleID, cols, len(authoredRows), 0, 0, clip)
							// Also flush parsed cells into inline rows
							v.flushTableCellsToSource(moduleID, cols, authoredRows)
						}
					})
					m.Separator()
					if hasGeom {
						lbl := map[bool]string{true: "切换为普通列表", false: "切换为孔板矩阵视图"}[*layoutDraft == "matrix"]
						m.Item(lbl).OnClick(func() {
							nextLayout := map[bool]string{true: "rows", false: "matrix"}[*layoutDraft == "matrix"]
							*layoutDraft = nextLayout
							v.emitAnyModuleEdit(moduleID, map[string]any{"layout": nextLayout})
						})
					}
					m.Separator()
					m.Item("行来源：自由表格").Checked(sourceRef == "").OnClick(func() {
						v.emitAnyModuleEdit(moduleID, map[string]any{"source_ref": ""})
					})
					m.Item("行来源：关联实验分组").Checked(strings.HasPrefix(sourceRef, "@groups")).OnClick(func() {
						nextRows := cloneRowsSlice(authoredRows)
						if v.Doc != nil && len(nextRows) == 0 {
							for _, g := range v.Doc.GroupList() {
								nextRows = append(nextRows, map[string]any{"group": firstNonEmpty(g.Name, g.ID)})
							}
						}
						v.emitAnyModuleEdit(moduleID, map[string]any{"source_ref": "@groups", "rows": nextRows})
					})
					if pl != nil {
						m.Item("行来源：关联孔板孔位").Checked(strings.HasPrefix(sourceRef, "@plate")).OnClick(func() {
							v.emitAnyModuleEdit(moduleID, map[string]any{"source_ref": "@plate." + pl.ID, "container_ref": pl.ID})
						})
					}
				}
				if (!v.ReadOnly && v.OnImportPlateMatrixFile != nil) || v.OnExportTidyCSV != nil {
					if !v.ReadOnly {
						m.Separator()
					}
					if !v.ReadOnly && v.OnImportPlateMatrixFile != nil {
						m.Item("导入仪器数据 (CSV / TSV / XLSX)…").OnClick(func() {
							v.OnImportPlateMatrixFile(moduleID)
						})
					}
					if v.OnExportTidyCSV != nil {
						m.Item("导出本表 Tidy CSV…").OnClick(func() {
							v.OnExportTidyCSV(moduleID)
						})
					}
				}
			})
		}
	}, func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
			if hasGeom && *layoutDraft == "matrix" && *valColDraft != "" {
				v.renderDataTableMatrix(tok, dark, moduleID, pl, geom, cols, authoredRows, *valColDraft, !v.ReadOnly)
				return
			}

			stateFilterDraft := v.ensureWidgetDraft("dt:"+moduleID+":state_filter", "all")
			missingCount, abnormalCount := 0, 0
			for rIdx, pre := range authoredRows {
				switch v.dataTableRowQualifier(moduleID, rIdx, pre, cols).Category {
				case "missing":
					missingCount++
				case "abnormal":
					abnormalCount++
				}
			}
			if missingCount > 0 || abnormalCount > 0 || (*stateFilterDraft != "" && *stateFilterDraft != "all") {
				v.renderDataTableStateFilterPills(tok, moduleID)
			}

			// Column headers (whisper hairline band + Popover for column config)
			ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.Gap(float32(tok.Spacing8))).Children(func() {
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

					colAnchor := ui.ButtonBase().Key(fmt.Sprintf("dt-col:%s:%d:%s", moduleID, cIdx, ckey)).
						Style(style.Grow(1), style.MinWidth(0), style.Padding(float32(tok.Spacing4), float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)))
					colAnchor.Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Text(hdrText).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
						})
					})
					popKey := moduleID + ":" + ckey
					colPopSig := ui.NewSignal(editableDesign && v.openColPopover == popKey)
					if editableDesign {
						colAnchor.OnClick(func() {
							if v.openColPopover == popKey {
								v.openColPopover = ""
							} else {
								v.openColPopover = popKey
							}
							colPopSig.Set(v.openColPopover == popKey)
							v.invalidate()
						})
					}
					ui.Watch(colPopSig.Get, func(open, _ bool) {
						if !open && v.openColPopover == popKey {
							v.openColPopover = ""
						}
					})
					components.Popover(colAnchor, colPopSig, func(panel ui.Element) {
						panel.Key("col-pop:"+popKey).Style(
							style.Width(float32(tok.Spacing48)*5.5),
							style.Padding(float32(tok.Spacing12)),
							style.Gap(float32(tok.Spacing8)),
						).Children(func() {
							lblBuf := v.ensureWidgetDraft("col_lbl:"+popKey, clbl)
							kindBuf := v.ensureWidgetDraft("col_kind:"+popKey, vkind)
							unitBuf := v.ensureWidgetDraft("col_unit:"+popKey, cunit)
							formBuf := v.ensureWidgetDraft("col_f:"+popKey, cformula)

							lblSig := stringSignalFromPtr(v, "col_lbl:"+popKey, lblBuf)
							kindSig := stringSignalFromPtr(v, "col_kind:"+popKey, kindBuf)
							unitSig := stringSignalFromPtr(v, "col_unit:"+popKey, unitBuf)
							formSig := stringSignalFromPtr(v, "col_f:"+popKey, formBuf)

							ui.Text("列设置").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
							components.TextBox(lblSig, components.TextBoxOptions{Placeholder: "列名"})
							kSel := ui.SelectBase(kindSig)
							StyleSelectQuiet(tok, kSel)
							kSel.Trigger.Children(func() {
								ui.Text(func() string { return valueKindLabel(kindSig.Get()) }).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
								renderSelectChevron(tok, kSel)
							})
							kSel.Popup(func(p ui.Element) {
								StyleSelectPopupPanel(tok, p)
								curKind := kindSig.Peek()
								for _, opt := range []string{"number", "text", "categorical", "formula"} {
									opt := opt
									item := kSel.Item(opt)
									StyleSelectOptionItem(tok, item, curKind == opt)
									item.Children(func() {
										ui.Text(valueKindLabel(opt)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
									})
								}
							})
							components.TextBox(unitSig, components.TextBoxOptions{Placeholder: "单位（如 OD450、uL）"})
							ui.Dynamic(func() {
								if kindSig.Get() != "formula" {
									return
								}
								components.TextBox(formSig, components.TextBoxOptions{Placeholder: "列公式，如 (c1+c2)/2"})
								ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing4))).Children(func() {
									for _, other := range cols {
										okKey := textValue(other, "key")
										if okKey == "" || okKey == ckey || textValue(other, "value_kind") == "formula" {
											continue
										}
										okLbl := firstNonEmpty(textValue(other, "label"), okKey)
										components.Button(okLbl, components.ButtonGhost).OnClick(func() {
											if strings.TrimSpace(*formBuf) == "" {
												*formBuf = okKey
											} else {
												*formBuf = strings.TrimSpace(*formBuf) + " + " + okKey
											}
											formSig.Set(*formBuf)
										})
									}
								})
							})
							ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
								components.Button("应用", components.ButtonPrimary).OnClick(func() {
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
									colPopSig.Set(false)
									v.invalidate()
								})
								if len(cols) > 1 {
									components.Button("删除列", components.ButtonGhost).OnClick(func() {
										nextCols := removeSliceIndex(cols, cIdx)
										v.emitAnyModuleEdit(moduleID, map[string]any{"columns": nextCols})
										v.openColPopover = ""
										colPopSig.Set(false)
										v.invalidate()
									})
								}
							})
						})
					})
				}
			})

			focusedCellSig := freshFocusSignal(v)

			// Rows (alternating TableStripe + crisp HairlineDivider rows, subtle hover tint)
			rowCnt := len(authoredRows)
			if rowCnt == 0 {
				rowCnt = 1
			}
			visRowIdx := 0
			ui.Column().Style(
				style.Width(style.Fill),
				style.Radius(float32(tok.ControlRadius)),
				style.BorderWidth(1),
				style.BorderColor(tok.HairlineDivider),
				style.Overflow(style.Clip),
			).Dividers(style.Rule{Width: 1, Color: tok.HairlineDivider}).Children(func() {
			for rIdx := 0; rIdx < rowCnt; rIdx++ {
				rIdx := rIdx
				var pre map[string]any
				if rIdx < len(authoredRows) {
					pre = authoredRows[rIdx]
				}
				rowQual := v.dataTableRowQualifier(moduleID, rIdx, pre, cols)
				if len(authoredRows) > 0 && !dtRowMatchesFilter(rowQual.Category, *stateFilterDraft) {
					continue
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
				rowBg := style.Transparent
				if visRowIdx%2 == 1 {
					rowBg = tok.TableStripe
				}
				visRowIdx++
				rowAttrs := []style.Attr{
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing4)*1.2, float32(tok.Spacing8)),
					style.Background(rowBg),
					style.Align(style.Center),
					style.Gap(float32(tok.Spacing8)),
					style.Hover(style.Background(tok.SelectedRow)),
					ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
					theme.AccordionTransition(),
				}
				if isMobileAsterdocViewport(v) {
					rowAttrs = append(rowAttrs, style.MinHeight(float32(tok.Spacing32)+float32(tok.Spacing8)))
				}
				rowElem := ui.Row().Key(fmt.Sprintf("live-dt-row:%s:%d", moduleID, rIdx)).Style(rowAttrs...)
				rowElem.Children(func() {
					for cIdx, cm := range cols {
						cIdx := cIdx
						ckey := textValue(cm, "key")
						vkind := textValue(cm, "value_kind")
						cunit := textValue(cm, "unit")
						minV, hasMin := numericValue(cm["min"])
						maxV, hasMax := numericValue(cm["max"])

						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
							if vkind == "formula" {
								res, err := EvalFormula(textValue(cm, "formula"), rowVars)
								if err != nil {
									ui.Text("—").Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
								} else {
									// UI-07: Always format qualifying numbers (>= 1000 or <= 0.001) in native scientific notation.
									renderSciNumber(tok, res, cunit, float32(tok.TextData), tok.Accent, true)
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
											sciBtn := ui.ButtonBase().Key("sci-cell:"+cellKey).Style(
												style.Width(style.Fill),
												style.Justify(style.Start),
												style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing4)),
												style.Radius(float32(tok.ControlRadius)),
												style.Hover(style.Background(tok.SelectedRow)),
												ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
											).Label("编辑数值 " + *buf)
											sciBtn.Children(func() {
												renderSciNumber(tok, numVal, "", float32(tok.TextData), tok.Text, false)
											})
											sciBtn.OnClick(func() {
												v.FocusedTableCell = cellKey
												focusedCellSig.Set(cellKey)
												v.invalidate()
											})
											goto rangeCheck
										}
									}
								}
								{
									tb := BorderlessTextInput(tok, buf, float32(tok.TextData), false, "—")
									tb.Style(style.FontFeatures("tnum"))
									commit := func() {
										if strings.TrimSpace(*buf) != strings.TrimSpace(initStr) {
											syncRowEdit(rIdx, ckey, *buf)
										}
									}
									tb.OnPaste(func(text string) bool {
										if !strings.ContainsAny(text, "\t\n\r") {
											return false
										}
										v.applyClipboardToDataTableAt(moduleID, cols, len(authoredRows), rIdx, cIdx, text)
										v.flushTableCellsToSource(moduleID, cols, authoredRows)
										return true
									})
									tb.OnSubmit(commit)
									tb.OnFocus(func(focused bool) {
										if !focused {
											commit()
										}
									})
									tb.FocusBind(focusedCellSig, cellKey)
								}
							} else {
								if vkind == "number" && strings.TrimSpace(*buf) != "" {
									if numVal, parseErr := strconv.ParseFloat(strings.TrimSpace(*buf), 64); parseErr == nil {
										renderSciNumber(tok, numVal, "", float32(tok.TextData), tok.Text, false)
										goto rangeCheck
									}
								}
								ui.Text(firstNonEmpty(*buf, "—")).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
							}
						rangeCheck:
							if q, qOK := classifyDataTableToken(strings.TrimSpace(initStr)); qOK && q.Category != "ok" {
								bv := components.BadgeNeutral
								if q.Category == "abnormal" {
									bv = components.BadgeWarning
								}
								ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
									dtQualifierGlyph(tok, q.Category, q.Key, 12)
									inlineBadge(q.Label, bv)
								})
							}
							if vkind == "number" && strings.TrimSpace(*buf) != "" {
								if numVal, err := strconv.ParseFloat(strings.TrimSpace(*buf), 64); err == nil {
									if (hasMin && numVal < minV) || (hasMax && numVal > maxV) {
										components.Badge(rangeWarningText(hasMin, minV, hasMax, maxV, cunit), components.BadgeWarning)
									}
								}
							}
						})
					}
					if rowQual.Category != "ok" {
						hasCellToken := false
						for _, cm := range cols {
							ck := textValue(cm, "key")
							if pre != nil && pre[ck] != nil {
								if q, ok := classifyDataTableToken(formatAnyValue(pre[ck])); ok && q.Category != "ok" {
									hasCellToken = true
									break
								}
							}
						}
						if !hasCellToken {
							bv := components.BadgeNeutral
							if rowQual.Category == "abnormal" {
								bv = components.BadgeWarning
							}
							ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)), style.NoShrink(true)).Children(func() {
								dtQualifierGlyph(tok, rowQual.Category, rowQual.Key, 12)
								inlineBadge(rowQual.Label, bv)
							})
						}
					}
				})
				if !v.ReadOnly {
					asterContextMenu(rowElem, func(m *asterMenu) {
						m.Item("在上方插入行").OnClick(func() {
							next := cloneRowsSlice(authoredRows)
							if rIdx <= len(next) {
								next = append(next[:rIdx], append([]map[string]any{{}}, next[rIdx:]...)...)
								v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
							}
						})
						m.Item("在下方插入行").OnClick(func() {
							next := cloneRowsSlice(authoredRows)
							pos := rIdx + 1
							if pos > len(next) {
								pos = len(next)
							}
							next = append(next[:pos], append([]map[string]any{{}}, next[pos:]...)...)
							v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
						})
						if len(authoredRows) > 1 && rIdx < len(authoredRows) {
							m.Item("删除此行").OnClick(func() {
								next := removeSliceIndex(authoredRows, rIdx)
								v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
							})
						}
					})
				}
			}
			})

			if !v.ReadOnly && editableDesign {
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.Start)).Children(func() {
					components.Button("+ 添加行", components.ButtonGhost).OnClick(func() {
						next := cloneRowsSlice(authoredRows)
						next = append(next, map[string]any{})
						v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
					})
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

type dtQualifier struct {
	Key      string
	Label    string
	Category string
}

func classifyDataTableToken(s string) (dtQualifier, bool) {
	t := strings.ToLower(strings.TrimSpace(s))
	switch t {
	case "below_lod", "\u003clod":
		return dtQualifier{Key: "below_lod", Label: "\u003cLOD", Category: "missing"}, true
	case "no_amplification", "未扩增":
		return dtQualifier{Key: "no_amplification", Label: "未扩增", Category: "missing"}, true
	case "above_uloq", ">uloq":
		return dtQualifier{Key: "above_uloq", Label: ">ULOQ", Category: "abnormal"}, true
	case "overflow", "溢出":
		return dtQualifier{Key: "overflow", Label: "溢出", Category: "abnormal"}, true
	case "missing", "not_detected", "未检出", "缺失":
		return dtQualifier{Key: "missing", Label: "缺失", Category: "missing"}, true
	case "excluded", "invalid", "已排除", "排除", "qc剔除":
		return dtQualifier{Key: "excluded", Label: "已排除", Category: "abnormal"}, true
	case "ok", "normal", "正常":
		return dtQualifier{Key: "ok", Label: "正常", Category: "ok"}, true
	}
	return dtQualifier{}, false
}
func dtCategoryRank(c string) int {
	if c == "abnormal" {
		return 3
	}
	if c == "missing" {
		return 2
	}
	return 1
}
func (v *View) dataTableRowQualifier(moduleID string, rIdx int, pre map[string]any, cols []map[string]any) dtQualifier {
	best := dtQualifier{Key: "ok", Label: "正常", Category: "ok"}
	consider := func(s string) {
		if q, ok := classifyDataTableToken(s); ok && dtCategoryRank(q.Category) > dtCategoryRank(best.Category) {
			best = q
		}
	}
	if pre == nil {
		if v != nil && v.TableQualifiers != nil {
			if m := v.TableQualifiers[moduleID]; m != nil {
				consider(m[moduleID+":"+strconv.Itoa(rIdx)])
			}
		}
		if best.Category == "ok" {
			return dtQualifier{Key: "missing", Label: "缺失", Category: "missing"}
		}
		return best
	}
	for _, f := range []string{"status", "qualifier", "state", "missing_reason", "sample_status"} {
		consider(textValue(pre, f))
	}
	for _, cm := range cols {
		ckey := textValue(cm, "key")
		if pre[ckey] != nil {
			consider(formatAnyValue(pre[ckey]))
		}
	}
	if v != nil {
		sampleID := firstNonEmpty(v.dataTableCellVal(moduleID, rIdx, "sample_id", pre), fmt.Sprintf("row-%d", rIdx+1))
		if v.SampleStatuses != nil {
			consider(v.SampleStatuses[sampleID])
		}
		if v.TableQualifiers != nil {
			if m := v.TableQualifiers[moduleID]; m != nil {
				consider(m[moduleID+":"+strconv.Itoa(rIdx)])
				consider(m["dt_qual:"+moduleID+":"+strconv.Itoa(rIdx)])
			}
		}
	}
	return best
}
func dtRowMatchesFilter(category, filter string) bool {
	if filter == "" || filter == "all" {
		return true
	}
	return category == filter
}
type asterdocSegOpt struct {
	ID    string
	Label string
	Glyph func(theme.Tokens) ui.Element
}

func dtQualifierGlyph(tok theme.Tokens, category, key string, size float32) ui.Element {
	switch {
	case key == "excluded":
		return geo.StatusGlyph(tok.Tokens, geo.StatusExcluded, geo.WithStatusSize(size), geo.WithStatusLabel("已排除"))
	case category == "abnormal":
		return geo.StatusGlyph(tok.Tokens, geo.StatusBlocked, geo.WithStatusSize(size), geo.WithStatusLabel("异常"))
	case category == "missing":
		return geo.StatusGlyph(tok.Tokens, geo.StatusDraft, geo.WithStatusSize(size), geo.WithStatusLabel("缺失"))
	default:
		return geo.StatusGlyph(tok.Tokens, geo.StatusDone, geo.WithStatusSize(size), geo.WithStatusLabel("正常"))
	}
}

func renderAsterdocSegmentedTrack(tok theme.Tokens, key string, opts []asterdocSegOpt, activeID string, onSelect func(string)) {
	if len(opts) == 0 {
		return
	}
	track := ui.Row().Key(key).Style(
		style.Wrap(true),
		style.Align(style.Center),
		style.Padding(float32(tok.Spacing4)),
		style.Gap(float32(tok.Spacing4)),
		style.Radius(float32(tok.PanelRadius)),
		style.BorderWidth(0),
	)
	theme.ApplyRecessedWell(track, tok)
	track.Children(func() {
		innerR := tok.InnerPanelRadius(tok.Spacing4)
		pillShadow := style.Shadow(style.BoxShadow{Y: 1, Blur: 3, Color: tok.ShadowAmbient})
		if tok.Dark {
			pillShadow = style.Shadow(
				style.BoxShadow{Y: 1, Color: tok.SpecularRimTop, Inset: true},
				style.BoxShadow{Y: 1, Blur: 3, Color: tok.ShadowAmbient},
			)
		}
		pillMatchKey := key + "-pill"
		for _, opt := range opts {
			opt := opt
			isActive := opt.ID == activeID
			attrs := []style.Attr{
				style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
				style.Radius(innerR),
				style.BorderWidth(0),
				style.Background(style.Transparent),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.Cursor(style.CursorPointer),
				ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
			}
			if !isActive {
				attrs = append(attrs, style.Hover(style.Background(tok.GhostHover)))
			}
			btn := ui.ButtonBase().Key(key + ":" + opt.ID).Label(opt.Label).Style(attrs...)
			theme.ApplyTactilePress(btn)
			btn.Children(func() {
				ui.Box().IgnoreInput(true).Style(
					style.Position(style.Absolute),
					style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
				).Children(func() {
					if isActive {
						ui.Box().IgnoreInput(true).Style(
							style.Position(style.Absolute),
							style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
							style.Radius(innerR),
							style.Background(tok.Surface),
							style.BorderWidth(0),
							pillShadow,
							theme.SharedPillTransition(pillMatchKey),
						)
					}
				})
				fw := style.Medium
				fg := tok.TextMuted
				if isActive {
					fw = style.Semibold
					fg = tok.Text
				}
				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					if opt.Glyph != nil {
						opt.Glyph(tok)
					}
					ui.Text(opt.Label).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.FontWeight(fw),
						style.TextColor(fg),
						style.SingleLine(true),
					)
				})
			})
			btn.OnClick(func() {
				if onSelect != nil {
					onSelect(opt.ID)
				}
			})
		}
	})
}

func (v *View) renderDataTableStateFilterPills(tok theme.Tokens, moduleID string) {
	stateFilter := v.ensureWidgetDraft("dt:"+moduleID+":state_filter", "all")
	renderAsterdocSegmentedTrack(tok, "dt-state-filter:"+moduleID, []asterdocSegOpt{
		{ID: "all", Label: "全部"},
		{ID: "ok", Label: "正常", Glyph: func(t theme.Tokens) ui.Element { return dtQualifierGlyph(t, "ok", "ok", 11) }},
		{ID: "missing", Label: "缺失·\u003cLOD", Glyph: func(t theme.Tokens) ui.Element { return dtQualifierGlyph(t, "missing", "missing", 11) }},
		{ID: "abnormal", Label: "异常·排除", Glyph: func(t theme.Tokens) ui.Element { return dtQualifierGlyph(t, "abnormal", "abnormal", 11) }},
	}, *stateFilter, func(id string) {
		*stateFilter = id
		v.invalidate()
	})
}
func (v *View) renderDataTable(data map[string]any) {
	c := ui.Current()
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

	if coreasterdoc.IsAllocationMatrixModule(data) {
		v.renderAllocationMatrix(tok, data, editableDesign)
		return
	}
	if coreasterdoc.IsFactorialMatrixModule(data) {
		v.renderFactorialMatrix(tok, data, editableDesign)
		return
	}
	if coreasterdoc.IsAliquotTransferModule(data) {
		v.renderAliquotTransfer(tok, data, editableDesign)
		return
	}
	if coreasterdoc.IsGroupCompareModule(data) {
		v.renderGroupCompare(tok, data, editableDesign)
		return
	}
	if coreasterdoc.IsRandomizationModule(data) {
		v.renderRandomization(tok, data, editableDesign)
		return
	}
	if coreasterdoc.IsReagentBudgetModule(data) {
		v.renderReagentBudget(tok, data, editableDesign)
		return
	}
	if coreasterdoc.IsMultilayerStackModule(data) {
		v.renderMultilayerStack(tok, data, editableDesign)
		return
	}
	if v.UnifiedLive {
		v.renderUnifiedDataTable(tok, dark, data, editableDesign)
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
	focusedCellSig := freshFocusSignal(v)
	moduleCardFrame(v, lucide.Table2(), title, badge, nil, func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
			if interactiveRun || hasGeom || (!v.ReadOnly && v.OnImportPlateMatrixFile != nil) || v.OnExportTidyCSV != nil {
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					if hasGeom {
						curLay := "rows"
						if *layoutDraft == "matrix" {
							curLay = "matrix"
						}
						renderAsterdocSegmentedTrack(tok, "dt-layout-seg:"+moduleID, []asterdocSegOpt{
							{ID: "rows", Label: "列表"},
							{ID: "matrix", Label: "孔板矩阵"},
						}, curLay, func(id string) {
							if *layoutDraft == id {
								return
							}
							*layoutDraft = id
							if editableDesign {
								v.emitAnyModuleEdit(moduleID, map[string]any{"layout": id})
							}
							v.invalidate()
						})
						if *layoutDraft == "matrix" && len(numericCols) > 1 {
							var cOpts []asterdocSegOpt
							for _, ncm := range numericCols {
								nKey := textValue(ncm, "key")
								nLbl := firstNonEmpty(textValue(ncm, "label"), nKey)
								cOpts = append(cOpts, asterdocSegOpt{ID: nKey, Label: nLbl})
							}
							renderAsterdocSegmentedTrack(tok, "dt-mcol-seg:"+moduleID, cOpts, *valColDraft, func(id string) {
								*valColDraft = id
								v.invalidate()
							})
						}
					}
					if interactiveRun {
						if hasGeom && *layoutDraft == "matrix" {
							iconButton(lucide.Grid3x3(), "粘贴整板矩阵", components.ButtonOutline).OnClick(func() {
								clip := ui.Current().Clipboard().Text()
								if strings.TrimSpace(clip) != "" {
									v.ApplyMatrixClipboardToDataTable(moduleID, pl, cols, authoredRows, *valColDraft, clip)
								}
							})
						} else {
							iconButton(lucide.ClipboardPaste(), "粘贴 CSV/TSV", components.ButtonOutline).OnClick(func() {
								clip := ui.Current().Clipboard().Text()
								if strings.TrimSpace(clip) != "" {
									v.applyClipboardToDataTableAt(moduleID, cols, len(authoredRows), 0, 0, clip)
								}
							})
							iconButton(lucide.Plus(), "新增行", components.ButtonOutline).OnClick(func() {
								*extraRowsStr = strconv.Itoa(extraRows + 1)
								v.invalidate()
							})
						}
					}
					ui.Spacer()
					if !v.ReadOnly && v.OnImportPlateMatrixFile != nil {
						iconButton(lucide.Upload(), "导入仪器数据", components.ButtonOutline).OnClick(func() {
							v.OnImportPlateMatrixFile(moduleID)
						})
					}
					if v.OnExportTidyCSV != nil {
						iconButton(lucide.Download(), "导出本表 Tidy CSV", components.ButtonOutline).OnClick(func() {
							v.OnExportTidyCSV(moduleID)
						})
					}
					if interactiveRun {
						if st := v.TableSubmitStatus[moduleID]; st != "" {
							ui.Row().Key("tbl-status:" + moduleID).Style(style.Align(style.Center)).Children(func() {
								inlineBadge(st, components.BadgeSuccess)
							})
						}
						iconButton(lucide.Check(), "保存本表数据", components.ButtonSecondary).OnClick(func() {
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
							v.invalidate()
						})
					}
				})
				if subErr := v.TableSubmitErrors[moduleID]; subErr != "" {
					ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Danger.Alpha(.08)), style.BorderWidth(1), style.BorderColor(tok.Danger), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Text("提交失败："+subErr).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Danger))
					})
				}
			}

			stateFilterDraft := v.ensureWidgetDraft("dt:"+moduleID+":state_filter", "all")
			_ = stateFilterDraft
			v.renderDataTableStateFilterPills(tok, moduleID)
			if hasGeom && *layoutDraft == "matrix" && *valColDraft != "" {
				v.renderDataTableMatrix(tok, dark, moduleID, pl, geom, cols, authoredRows, *valColDraft, interactiveRun)
				if editableDesign {
					v.renderDataTableAddColBar(tok, moduleID, cols)
				}
				return
			}

			if isMobileAsterdocViewport(v) {
				v.renderMobileDataTableCards(tok, moduleID, cols, authoredRows, rowCount, extraRowsStr, extraRows, editableColPos, editableColKeys, interactiveRun)
				if editableDesign {
					v.renderDataTableAddColBar(tok, moduleID, cols)
				}
				return
			}

			// Column headers with unit & threshold pills
			ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.Gap(float32(tok.Spacing8))).Children(func() {
				for cIdx, cm := range cols {
					cIdx, cm := cIdx, cm
					clabel := textValue(cm, "label")
					cunit := textValue(cm, "unit")
					vkind := textValue(cm, "value_kind")
					minV, hasMin := numericValue(cm["min"])
					maxV, hasMax := numericValue(cm["max"])
					ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
						hdr := clabel
						if cunit != "" {
							hdr += " (" + cunit + ")"
						}
						if vkind == "formula" {
							hdr = "fx " + hdr
						}
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
								ui.Text(hdr).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
							})
							if editableDesign && len(cols) > 1 {
								delCol := compactIconButton(lucide.Trash(), "删除列 "+clabel).OnClick(func() {
									nextCols := removeSliceIndex(cols, cIdx)
									v.emitAnyModuleEdit(moduleID, map[string]any{"columns": nextCols})
								})
								components.Tooltip(delCol, "删除列 "+clabel)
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
							ui.Text(rng).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
						}
					})
				}
				if v.Mode == ModeRun {
					ui.Box().Style(style.Width(float32(tok.Spacing48) * 2.9)).Children(func() {
						ui.Text("修饰 / 样本状态").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted))
					})
				}
			})

			visLegacyRow := 0
			ui.Column().Style(
				style.Width(style.Fill),
				style.Radius(float32(tok.ControlRadius)),
				style.BorderWidth(1),
				style.BorderColor(tok.HairlineDivider),
				style.Overflow(style.Clip),
			).Dividers(style.Rule{Width: 1, Color: tok.HairlineDivider}).Children(func() {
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
				if !dtRowMatchesFilter(v.dataTableRowQualifier(moduleID, rIdx, pre, cols).Category, *stateFilterDraft) {
					continue
				}

				rowBg := style.Transparent
				if visLegacyRow%2 == 1 {
					rowBg = tok.TableStripe
				}
				visLegacyRow++
				ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing8)), style.Background(rowBg), style.Hover(style.Background(tok.SelectedRow)), ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					for _, cm := range cols {
						ckey := textValue(cm, "key")
						vkind := textValue(cm, "value_kind")
						cunit := textValue(cm, "unit")
						minV, hasMin := numericValue(cm["min"])
						maxV, hasMax := numericValue(cm["max"])

						ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
							if vkind == "formula" {
								expr := textValue(cm, "formula")
								res, err := EvalFormula(expr, rowVars)
								if err != nil {
									ui.Text("—").Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
								} else {
									txt := formatNumber(round4(res))
									if cunit != "" {
										txt += " " + cunit
									}
									ui.Text(txt).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
									if (hasMin && res < minV) || (hasMax && res > maxV) {
										components.Badge(rangeWarningText(hasMin, minV, hasMax, maxV, cunit), components.BadgeWarning)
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
								bufSig := stringSignalFromPtr(v, "dt_cell_sig:"+cellKey, buf)
								tb := components.TextBox(bufSig, components.TextBoxOptions{Placeholder: "输入"})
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
											bufSig.Set(*buf)
											v.setTableCell(moduleID, v.cellDraftKey(moduleID, rowIdxSnap, colKeySnap), *buf)
											nextFocus := v.cellDraftKey(moduleID, rowIdxSnap+1, colKeySnap)
											v.FocusedTableCell = nextFocus
											focusedCellSig.Set(nextFocus)
											return true
										}
									case ui.KeyUp:
										if rowIdxSnap > 0 {
											*buf = k.Text()
											bufSig.Set(*buf)
											v.setTableCell(moduleID, v.cellDraftKey(moduleID, rowIdxSnap, colKeySnap), *buf)
											nextFocus := v.cellDraftKey(moduleID, rowIdxSnap-1, colKeySnap)
											v.FocusedTableCell = nextFocus
											focusedCellSig.Set(nextFocus)
											return true
										}
									case ui.KeyEnter:
										if k.Mods == 0 {
											*buf = k.Text()
											bufSig.Set(*buf)
											v.setTableCell(moduleID, v.cellDraftKey(moduleID, rowIdxSnap, colKeySnap), *buf)
											if rowIdxSnap+1 >= rowCount {
												*extraRowsStr = strconv.Itoa(extraRows + 1)
												v.invalidate()
											}
											nextFocus := v.cellDraftKey(moduleID, rowIdxSnap+1, colKeySnap)
											v.FocusedTableCell = nextFocus
											focusedCellSig.Set(nextFocus)
											return true
										}
									case ui.KeyTab:
										*buf = k.Text()
										bufSig.Set(*buf)
										v.setTableCell(moduleID, v.cellDraftKey(moduleID, rowIdxSnap, colKeySnap), *buf)
										if len(editableColKeys) == 0 {
											return false
										}
										if k.Mods&ui.Shift != 0 {
											if eColIdx > 0 {
												nextFocus := v.cellDraftKey(moduleID, rowIdxSnap, editableColKeys[eColIdx-1])
												v.FocusedTableCell = nextFocus
												focusedCellSig.Set(nextFocus)
												return true
											} else if rowIdxSnap > 0 {
												nextFocus := v.cellDraftKey(moduleID, rowIdxSnap-1, editableColKeys[len(editableColKeys)-1])
												v.FocusedTableCell = nextFocus
												focusedCellSig.Set(nextFocus)
												return true
											}
										} else {
											if eColIdx+1 < len(editableColKeys) {
												nextFocus := v.cellDraftKey(moduleID, rowIdxSnap, editableColKeys[eColIdx+1])
												v.FocusedTableCell = nextFocus
												focusedCellSig.Set(nextFocus)
												return true
											} else if rowIdxSnap+1 < rowCount {
												nextFocus := v.cellDraftKey(moduleID, rowIdxSnap+1, editableColKeys[0])
												v.FocusedTableCell = nextFocus
												focusedCellSig.Set(nextFocus)
												return true
											}
										}
									}
									return false
								})
								tb.FocusBind(focusedCellSig, cellKey)
								v.setTableCell(moduleID, cellKey, *buf)
							} else {
								ui.Text(firstNonEmpty(*buf, "—")).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.FontFeatures("tnum"))
							}
							if qBadge, qOK := classifyDataTableToken(*buf); qOK && qBadge.Category != "ok" {
								bv := components.BadgeWarning
								if qBadge.Key == "no_amplification" || qBadge.Key == "missing" {
									bv = components.BadgeNeutral
								}
								ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
									dtQualifierGlyph(tok, qBadge.Category, qBadge.Key, 12)
									inlineBadge(qBadge.Label, bv)
								})
							}
							if vkind == "number" && strings.TrimSpace(*buf) != "" {
								if numVal, err := strconv.ParseFloat(strings.TrimSpace(*buf), 64); err == nil {
									if (hasMin && numVal < minV) || (hasMax && numVal > maxV) {
										components.Badge(rangeWarningText(hasMin, minV, hasMax, maxV, cunit), components.BadgeWarning)
									}
								}
							}
						})
					}

					if v.Mode == ModeRun {
						ui.Column().Style(style.Width(float32(tok.Spacing48)*2.9), style.Gap(float32(tok.Spacing4))).Children(func() {
							qKey := fmt.Sprintf("dt_qual:%s:%d", moduleID, rIdx)
							qDraft := v.ensureWidgetDraft(qKey, "正常")
							if interactiveRun {
								qSig := stringSignalFromPtr(v, qKey, qDraft)
								qSel := ui.SelectBase(qSig)
								StyleSelectQuiet(tok, qSel)
								qSel.Trigger.Children(func() {
									ui.Text(func() string { return "读数: " + qSig.Get() }).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
									renderSelectChevron(tok, qSel)
								})
								qSel.Popup(func(panel ui.Element) {
									StyleSelectPopupPanel(tok, panel)
									curQ := qSig.Peek()
									for _, opt := range []string{"正常", "<LOD", ">ULOQ", "未检出"} {
										opt := opt
										item := qSel.Item(opt)
										StyleSelectOptionItem(tok, item, curQ == opt)
										item.Children(func() {
											ui.Text(opt).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
										})
									}
								})
							}
							sStatus := v.SampleStatuses[sampleID]
							if sStatus == "" {
								sStatus = "正常"
							}
							sDraftKey := "dt_stat:" + moduleID + ":" + sampleID
							sDraft := v.ensureWidgetDraft(sDraftKey, sStatus)
							if interactiveRun {
								sSig := stringSignalFromPtr(v, sDraftKey, sDraft)
								sSel := ui.SelectBase(sSig)
								StyleSelectQuiet(tok, sSel)
								sSel.Trigger.Children(func() {
									ui.Text(func() string { return "样本: " + sSig.Get() }).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
									renderSelectChevron(tok, sSel)
								})
								sSel.Popup(func(panel ui.Element) {
									StyleSelectPopupPanel(tok, panel)
									curS := sSig.Peek()
									for _, opt := range []string{"正常", "QC剔除", "删失", "重做"} {
										opt := opt
										item := sSel.Item(opt)
										StyleSelectOptionItem(tok, item, curS == opt)
										item.Children(func() {
											ui.Text(opt).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
										})
									}
								})
								ui.Watch(sSig.Get, func(cur, _ string) {
									if v.OnExcludeSample != nil {
										v.OnExcludeSample(sampleID, cur)
									}
								})
							} else if sStatus != "正常" {
								components.Badge(sStatus, components.BadgeWarning)
							}
						})
					}
				})
			}
			})

			if editableDesign {
				v.renderDataTableAddColBar(tok, moduleID, cols)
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
	c := ui.Current()
	stateFilterDraft := v.ensureWidgetDraft("dt:"+moduleID+":state_filter", "all")
	_ = stateFilterDraft
	t := c.Theme()
	ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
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
			if !dtRowMatchesFilter(v.dataTableRowQualifier(moduleID, rIdx, pre, cols).Category, *stateFilterDraft) {
				continue
			}

			ui.Column().Key(fmt.Sprintf("mb-dt-card:%s:%d", moduleID, rIdx)).Style(style.Width(style.Fill), style.Padding(t.Space(3)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(t.Space(2))).Children(func() {
				focusedCellSig := freshFocusSignal(v)
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
					inlineBadge(fmt.Sprintf("#%d", rIdx+1), components.BadgeNeutral)
					ui.Text(sampleID).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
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

					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
						ui.Text(hdr).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.Width(float32(tok.Spacing48)*2.0), style.NoShrink(true), style.SingleLine(true), style.Ellipsis("…"))
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
							if vkind == "formula" {
								expr := textValue(cm, "formula")
								res, err := EvalFormula(expr, rowVars)
								if err != nil {
									ui.Text("—").Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
								} else {
									txt := formatNumber(round4(res))
									if cunit != "" {
										txt += " " + cunit
									}
									ui.Text(txt).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
									if (hasMin && res < minV) || (hasMax && res > maxV) {
										components.Badge(rangeWarningText(hasMin, minV, hasMax, maxV, cunit), components.BadgeWarning)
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
								bufSig := stringSignalFromPtr(v, "dt_mb_cell_sig:"+cellKey, buf)
								tb := components.TextBox(bufSig, components.TextBoxOptions{Placeholder: "输入"}).Style(style.Width(style.Fill))
								tb.FocusBind(focusedCellSig, cellKey)
								_ = extraRowsStr
								_ = extraRows
								_ = editableColPos
								_ = editableColKeys
								v.setTableCell(moduleID, cellKey, *buf)
							} else {
								ui.Text(firstNonEmpty(*buf, "—")).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
							}
							if qBadge, qOK := classifyDataTableToken(*buf); qOK && qBadge.Category != "ok" {
								bv := components.BadgeWarning
								if qBadge.Key == "no_amplification" || qBadge.Key == "missing" {
									bv = components.BadgeNeutral
								}
								ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
									dtQualifierGlyph(tok, qBadge.Category, qBadge.Key, 12)
									inlineBadge(qBadge.Label, bv)
								})
							}
							if vkind == "number" && strings.TrimSpace(*buf) != "" {
								if numVal, err := strconv.ParseFloat(strings.TrimSpace(*buf), 64); err == nil {
									if (hasMin && numVal < minV) || (hasMax && numVal > maxV) {
										components.Badge(rangeWarningText(hasMin, minV, hasMax, maxV, cunit), components.BadgeWarning)
									}
								}
							}
						})
					})
				}

				if v.Mode == ModeRun {
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(t.Space(2)), style.Align(style.Center)).Children(func() {
						qKey := fmt.Sprintf("dt_qual:%s:%d", moduleID, rIdx)
						qDraft := v.ensureWidgetDraft(qKey, "正常")
						if interactiveRun {
							qSig := stringSignalFromPtr(v, qKey, qDraft)
							qSel := ui.SelectBase(qSig)
							StyleSelectQuiet(tok, qSel)
							qSel.Trigger.Children(func() {
								ui.Text(func() string { return "读数: " + qSig.Get() }).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
								renderSelectChevron(tok, qSel)
							})
							qSel.Popup(func(panel ui.Element) {
								StyleSelectPopupPanel(tok, panel)
								curQ := qSig.Peek()
								for _, opt := range []string{"正常", "<LOD", ">ULOQ", "未检出"} {
									opt := opt
									item := qSel.Item(opt)
									StyleSelectOptionItem(tok, item, curQ == opt)
									item.Children(func() {
										ui.Text(opt).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
									})
								}
							})
						}
						sStatus := v.SampleStatuses[sampleID]
						if sStatus == "" {
							sStatus = "正常"
						}
						sDraftKey := "dt_stat:" + moduleID + ":" + sampleID
						sDraft := v.ensureWidgetDraft(sDraftKey, sStatus)
						if interactiveRun {
							sSig := stringSignalFromPtr(v, sDraftKey, sDraft)
							sSel := ui.SelectBase(sSig)
							StyleSelectQuiet(tok, sSel)
							sSel.Trigger.Children(func() {
								ui.Text(func() string { return "样本: " + sSig.Get() }).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								renderSelectChevron(tok, sSel)
							})
							sSel.Popup(func(panel ui.Element) {
								StyleSelectPopupPanel(tok, panel)
								curS := sSig.Peek()
								for _, opt := range []string{"正常", "QC剔除", "删失", "重做"} {
									opt := opt
									item := sSel.Item(opt)
									StyleSelectOptionItem(tok, item, curS == opt)
									item.Children(func() {
										ui.Text(opt).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
									})
								}
							})
							ui.Watch(sSig.Get, func(cur, _ string) {
								if v.OnExcludeSample != nil {
									v.OnExcludeSample(sampleID, cur)
								}
							})
						} else if sStatus != "正常" {
							inlineBadge(sStatus, components.BadgeWarning)
						}
					})
				}
			})
		}
	})
}

func (v *View) renderDataTableAddColBar(tok theme.Tokens, moduleID string, cols []map[string]any) {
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
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Padding(float32(tok.Spacing8), 0, 0, 0)).Children(func() {
		if isMobileAsterdocViewport(v) {
			lblSig := stringSignalFromPtr(v, "dt_newcol_lbl:"+moduleID, newLbl)
			kindSig := stringSignalFromPtr(v, "dt_newcol_kind:"+moduleID, newKind)
			unitSig := stringSignalFromPtr(v, "dt_newcol_unit:"+moduleID, newUnit)
			formSig := stringSignalFromPtr(v, "dt_newcol_formula:"+moduleID, newFormula)
			keySig := stringSignalFromPtr(v, "dt_newcol_key:"+moduleID, newKey)
			components.TextBox(lblSig, components.TextBoxOptions{Placeholder: "列名（如菌落数）"}).Style(style.Width(style.Fill))
			ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
				kSel := ui.SelectBase(kindSig)
				StyleSelectQuiet(tok, kSel)
				kSel.Trigger.Children(func() {
					ui.Text(func() string { return valueKindLabel(kindSig.Get()) }).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
					renderSelectChevron(tok, kSel)
				})
				kSel.Popup(func(panel ui.Element) {
					StyleSelectPopupPanel(tok, panel)
					curKind := kindSig.Peek()
					for _, opt := range []string{"number", "text", "categorical", "formula"} {
						opt := opt
						item := kSel.Item(opt)
						StyleSelectOptionItem(tok, item, curKind == opt)
						item.Children(func() {
							ui.Text(valueKindLabel(opt)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
						})
					}
				})
				ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					components.TextBox(unitSig, components.TextBoxOptions{Placeholder: "单位"}).Style(style.Width(style.Fill))
				})
			})
			ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
				ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					ui.Dynamic(func() {
						if kindSig.Get() == "formula" {
							components.TextBox(formSig, components.TextBoxOptions{Placeholder: "公式，如 (d1+d2)/2"}).Style(style.Width(style.Fill))
						} else {
							components.TextBox(keySig, components.TextBoxOptions{Placeholder: "变量代号（可选）"}).Style(style.Width(style.Fill))
						}
					})
				})
				components.Button("添加列", components.ButtonSecondary).Style(style.NoShrink(true)).OnClick(func() {
					addColAction()
					lblSig.Set(*newLbl)
					unitSig.Set(*newUnit)
					formSig.Set(*newFormula)
					keySig.Set(*newKey)
					v.invalidate()
				})
			})
		} else {
			lblSig := stringSignalFromPtr(v, "dt_newcol_lbl:"+moduleID, newLbl)
			kindSig := stringSignalFromPtr(v, "dt_newcol_kind:"+moduleID, newKind)
			unitSig := stringSignalFromPtr(v, "dt_newcol_unit:"+moduleID, newUnit)
			formSig := stringSignalFromPtr(v, "dt_newcol_formula:"+moduleID, newFormula)
			keySig := stringSignalFromPtr(v, "dt_newcol_key:"+moduleID, newKey)
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
				ui.Box().Style(style.Width(float32(tok.Spacing48) * 3)).Children(func() {
					components.TextBox(lblSig, components.TextBoxOptions{Placeholder: "列名（如菌落数）"})
				})
				kSel := ui.SelectBase(kindSig)
				StyleSelectQuiet(tok, kSel)
				kSel.Trigger.Children(func() {
					ui.Text(func() string { return valueKindLabel(kindSig.Get()) }).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
					renderSelectChevron(tok, kSel)
				})
				kSel.Popup(func(panel ui.Element) {
					StyleSelectPopupPanel(tok, panel)
					curKind := kindSig.Peek()
					for _, opt := range []string{"number", "text", "categorical", "formula"} {
						opt := opt
						item := kSel.Item(opt)
						StyleSelectOptionItem(tok, item, curKind == opt)
						item.Children(func() {
							ui.Text(valueKindLabel(opt)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
						})
					}
				})
				ui.Box().Style(style.Width(float32(tok.Spacing48) * 1.5)).Children(func() {
					components.TextBox(unitSig, components.TextBoxOptions{Placeholder: "单位"})
				})
				ui.Dynamic(func() {
					if kindSig.Get() == "formula" {
						ui.Box().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3)).Children(func() {
							components.TextBox(formSig, components.TextBoxOptions{Placeholder: "点下方列名或输公式，如 (d1+d2)/2"})
						})
					} else {
						ui.Box().Style(style.Width(float32(tok.Spacing48) * 2)).Children(func() {
							components.TextBox(keySig, components.TextBoxOptions{Placeholder: "变量代号（可选）"})
						})
					}
				})
				components.Button("添加列", components.ButtonSecondary).OnClick(func() {
					addColAction()
					lblSig.Set(*newLbl)
					unitSig.Set(*newUnit)
					formSig.Set(*newFormula)
					keySig.Set(*newKey)
					v.invalidate()
				})
			})
		}
		if len(cols) > 0 {
			kindSig := stringSignalFromPtr(v, "dt_newcol_kind:"+moduleID, newKind)
			formSig := stringSignalFromPtr(v, "dt_newcol_formula:"+moduleID, newFormula)
			ui.Dynamic(func() {
				if kindSig.Get() != "formula" {
					return
				}
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text("点选列插入：").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					for _, cm := range cols {
						if textValue(cm, "value_kind") == "formula" {
							continue
						}
						ckey := textValue(cm, "key")
						if ckey == "" {
							continue
						}
						clbl := firstNonEmpty(textValue(cm, "label"), ckey)
						components.Button(clbl, components.ButtonGhost).OnClick(func() {
							cur := strings.TrimSpace(*newFormula)
							if cur == "" {
								*newFormula = ckey
							} else if strings.HasSuffix(cur, "+") || strings.HasSuffix(cur, "-") || strings.HasSuffix(cur, "*") || strings.HasSuffix(cur, "/") || strings.HasSuffix(cur, "(") {
								*newFormula = cur + " " + ckey
							} else {
								*newFormula = cur + " + " + ckey
							}
							formSig.Set(*newFormula)
						})
					}
				})
			})
		}
	})
}

func (v *View) renderDataTableMatrix(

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
		ui.Column().Style(style.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Row().Style(style.Gap(float32(tok.Spacing4)), style.Align(style.Center)).Children(func() {
				ui.Box().Style(style.Width(rowHdrW))
				for col := 0; col < geom.Columns; col++ {
					ui.Box().Style(style.Width(cellW), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						ui.Textf("%d", col+1).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
					})
				}
			})
			for r := 0; r < geom.Rows; r++ {
				r := r
				ui.Row().Style(style.Gap(float32(tok.Spacing4)), style.Align(style.Center)).Children(func() {
					ui.Box().Style(style.Width(rowHdrW), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						ui.Text(rowLabel(r)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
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
						borderCol := tok.HairlineDivider
						cellBg := tok.Elevated
						if strings.TrimSpace(*buf) != "" {
							cellBg = tok.Surface
						}
						if outOfRange {
							borderCol = tok.Warning
						}
						ui.Column().Style(style.Width(cellW), style.Padding(float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(cellBg), style.BorderWidth(1), style.BorderColor(borderCol), style.Gap(2)).Children(func() {
							ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Box().Style(style.Width(6), style.Height(6), style.Radius(float32(tok.PillRadius)), style.Background(dotCol))
								lbl := wID
								if sid := pl.Samples[wID]; sid != "" && geom.Columns <= 12 {
									rs := []rune(sid)
									if len(rs) > 4 {
										sid = string(rs[:4])
									}
									lbl = wID + " " + sid
								}
								ui.Text(lbl).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
							})
							if interactiveRun {
								focusedCellSig := freshFocusSignal(v)
								bufSig := stringSignalFromPtr(v, "dt_mat_cell_sig:"+cellKey, buf)
								tb := components.TextBox(bufSig, components.TextBoxOptions{Placeholder: "—"})
								commit := func() {
									if strings.TrimSpace(*buf) != strings.TrimSpace(initStr) {
										v.flushTableCellsToSource(moduleID, cols, authoredRows)
									}
								}
								tb.OnPaste(func(text string) bool {
									if !strings.ContainsAny(text, "\t\n\r") {
										return false
									}
									v.ApplyMatrixClipboardToDataTable(moduleID, pl, cols, authoredRows, valColKey, text)
									v.flushTableCellsToSource(moduleID, cols, authoredRows)
									return true
								})
								tb.OnSubmit(commit)
								tb.OnFocus(func(focused bool) {
									if !focused {
										commit()
									}
								})
								tb.FocusBind(focusedCellSig, cellKey)
								v.setTableCell(moduleID, cellKey, *buf)
							} else {
								disp := firstNonEmpty(*buf, "—")
								ui.Text(disp).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true))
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
				ui.Text(meta).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			}
		})
	}
	if geom.Columns > 8 {
		ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill)).Children(drawGrid)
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
			"allowed":      []string{"not_detected", "below_lod", "above_uloq", "no_amplification", "invalid", "other"},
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
