package asterdoc

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/labio"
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
					nextIdx := len(rows) + 1
					for _, existing := range rows {
						exID := textValue(existing, "id")
						if pos := strings.LastIndex(exID, "-"); pos >= 0 && pos+1 < len(exID) {
							if n, err := strconv.Atoi(exID[pos+1:]); err == nil && n >= nextIdx {
								nextIdx = n + 1
							}
						}
					}
					gid := fmt.Sprintf("g-%s-%d", sanitizeIDFrag(*newName), nextIdx)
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
				editFlag := v.ensureWidgetBool(fmt.Sprintf("gt_ed_name:%s:%d:%s", moduleID, idx, gid))
				commitName := func() {
					changed := false
					if strings.TrimSpace(*nBuf) != gname && strings.TrimSpace(*nBuf) != "" {
						next := cloneRowsSlice(rows)
						if idx < len(next) {
							next[idx]["name"] = strings.TrimSpace(*nBuf)
							v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
							changed = true
						}
					}
					if touchMode && *editFlag {
						*editFlag = false
						changed = true
					}
					if changed {
						v.invalidate()
					}
				}
				if touchMode && !*editFlag {
					display := firstNonEmpty(strings.TrimSpace(*nBuf), gname, "组别名称")
					col := tok.Text
					if strings.TrimSpace(*nBuf) == "" && strings.TrimSpace(gname) == "" {
						col = tok.TextMuted
					}
					btn := ui.ButtonBase().
						Key(fmt.Sprintf("gt-name:%s:%d", moduleID, idx)).
						Label(fmt.Sprintf("组别 %d 名称 %s", idx+1, display)).
						Style(
							style.Width(style.Fill),
							style.MinWidth(0),
							style.Justify(style.Start),
							style.Align(style.Start),
							style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing4)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(style.Transparent),
							style.Hover(style.Background(tok.GhostHover)),
						).
						OnClick(func() {
							*editFlag = true
							v.invalidate()
						})
					btn.Children(func() {
						ui.Text(display).Style(
							style.Width(style.Fill),
							style.FontSize(float32(tok.TextData)),
							style.FontWeight(style.Semibold),
							style.TextColor(col),
						)
					})
					return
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
			} else if touchMode {
				ui.Text(gname).Style(style.Width(style.Fill), style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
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
				editFlag := v.ensureWidgetBool(fmt.Sprintf("gt_ed_c:%s:%d:%s", moduleID, idx, gid))
				commitCond := func() {
					changed := false
					if strings.TrimSpace(*cBuf) != strings.TrimSpace(cond) {
						next := cloneRowsSlice(rows)
						if idx < len(next) {
							next[idx]["condition"] = strings.TrimSpace(*cBuf)
							v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
							changed = true
						}
					}
					if touchMode && *editFlag {
						*editFlag = false
						changed = true
					}
					if changed {
						v.invalidate()
					}
				}
				if touchMode && !*editFlag {
					display := strings.TrimSpace(*cBuf)
					if display == "" {
						display = strings.TrimSpace(cond)
					}
					isPlaceholder := display == ""
					if isPlaceholder {
						display = "添加处理条件…"
					}
					col := tok.TextMuted
					if isPlaceholder {
						col = tok.TextMuted.Alpha(0.65)
					}
					btn := ui.ButtonBase().
						Key(fmt.Sprintf("gt-cond:%s:%d", moduleID, idx)).
						Label(fmt.Sprintf("组别 %d 处理条件 %s", idx+1, display)).
						Style(
							style.Width(style.Fill),
							style.MinWidth(0),
							style.Justify(style.Start),
							style.Align(style.Start),
							style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing4)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(style.Transparent),
							style.Hover(style.Background(tok.GhostHover)),
						).
						OnClick(func() {
							*editFlag = true
							v.invalidate()
						})
					btn.Children(func() {
						ui.Text(display).Style(
							style.Width(style.Fill),
							style.FontSize(float32(tok.TextData)),
							style.TextColor(col),
						)
					})
					return
				}
				tb := BorderlessTextInput(tok, cBuf, float32(tok.TextData), false, "")
				tb.Key(fmt.Sprintf("gt-cond:%s:%d", moduleID, idx))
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
			} else if touchMode {
				ui.Text(firstNonEmpty(cond, "—")).Style(style.Width(style.Fill), style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted))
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
					renderMatrixTable := func() {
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
					}
					minMatrixW := float32(tok.Spacing8) + float32(tok.Spacing48)*1.8 + float32(len(factorCols))*float32(tok.Spacing48) + float32(tok.Spacing48) + float32(tok.Spacing8)*float32(len(factorCols)+3)
					if showTechRepCol {
						minMatrixW += float32(tok.Spacing48)*1.05 + float32(tok.Spacing8)
					}
					if showDotCol {
						minMatrixW += dotsColW + float32(tok.Spacing8)
					}
					if editable {
						minMatrixW += float32(tok.Spacing24) + float32(tok.Spacing8)
					}
					if cw > 0 && cw < minMatrixW {
						ui.ScrollView().Key("ugt-mscroll:"+moduleID).ScrollbarAxes(true, false).KeepScrollbars(true).Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill), style.MinWidth(0)).Children(func() {
							ui.Column().Style(style.MinWidth(minMatrixW), style.Padding(0, 0, float32(tok.Spacing8), 0)).Children(renderMatrixTable)
						})
					} else {
						ui.Column().Style(style.Width(style.Fill), style.MinWidth(0)).Children(renderMatrixTable)
					}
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
												ui.Show(func() bool {
													return repStr != "" || rowHover.Get() || v.MobileCompact
												}, func() {
													ui.Text("×").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
													renderIntField(idx, gid, "rep", "technical_repeats", repStr, "复孔", float32(tok.Spacing24)+float32(tok.Spacing8), rowHover)
												})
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
					minLegacyW := float32(tok.Spacing8) + float32(tok.Spacing48)*1.6 + float32(tok.Spacing48)*1.8 + float32(tok.Spacing48)*1.6 + nColW + float32(tok.Spacing8)*5
					if showTechRepCol {
						minLegacyW += repColW + float32(tok.Spacing8)
					}
					if hasAnyDots {
						minLegacyW += dotsColW + float32(tok.Spacing8)
					}
					if editable {
						minLegacyW += float32(tok.Spacing24) + float32(tok.Spacing8)
					}
					if cw > 0 && cw < minLegacyW {
						ui.ScrollView().Key("ugt-lscroll:"+moduleID).Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill), style.MinWidth(0)).Children(func() {
							ui.Column().Style(style.MinWidth(minLegacyW)).Children(renderLegacyRows)
						})
					} else {
						ui.Column().Style(style.Width(style.Fill), style.MinWidth(0)).Children(renderLegacyRows)
					}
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
	var numericCols []map[string]any
	for _, cm := range cols {
		if xyIsNumericCol(cm, authoredRows) {
			numericCols = append(numericCols, cm)
		}
	}
	rawLayout := textValue(data, "layout")
	hasCurveSupport := rawLayout == "xy_curve" || len(numericCols) >= 2
	layoutDraft := v.ensureWidgetDraft("dt_layout:"+moduleID, firstNonEmpty(rawLayout, "rows"))
	if !hasGeom && *layoutDraft == "matrix" {
		*layoutDraft = "rows"
	}
	if !hasCurveSupport && *layoutDraft == "xy_curve" {
		*layoutDraft = "rows"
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
		if hasGeom || hasCurveSupport {
			var layOpts []asterdocSegOpt
			if hasGeom {
				layOpts = append(layOpts,
					asterdocSegOpt{ID: "rows", Label: "列表"},
					asterdocSegOpt{ID: "matrix", Label: "矩阵"},
				)
			} else {
				layOpts = append(layOpts, asterdocSegOpt{ID: "rows", Label: "表格"})
			}
			if hasCurveSupport {
				layOpts = append(layOpts, asterdocSegOpt{ID: "xy_curve", Label: "曲线"})
			}
			curLay := firstNonEmpty(*layoutDraft, "rows")
			renderAsterdocSegmentedTrack(tok, "udt-layout:"+moduleID, layOpts, curLay, func(id string) {
				if *layoutDraft == id {
					return
				}
				*layoutDraft = id
				if editableDesign {
					v.emitAnyModuleEdit(moduleID, map[string]any{"layout": id})
				}
				v.invalidate()
			})
		}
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
		// Sprint 2 Panel C: Compact geometric 8×12 raw import & raw-only export buttons
		setDTStatus := func(msg string, isErr bool) {
			sBuf := v.ensureWidgetDraft("dt_export_status:"+moduleID, "")
			eBuf := v.ensureWidgetDraft("dt_export_is_err:"+moduleID, "")
			*sBuf = msg
			if isErr {
				*eBuf = "1"
			} else {
				*eBuf = ""
			}
		}
		if !v.ReadOnly && (hasGeom || v.OnImportPlateMatrixFile != nil) {
			impBtn := ui.ButtonBase().Key("dt-import-8x12:"+moduleID).Label("粘贴/导入 8×12").
				Style(
					style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.Surface),
					style.BorderWidth(1),
					style.BorderColor(tok.Border),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.NoShrink(true),
					style.Hover(style.Background(tok.GhostHover)),
				).OnClick(func() {
				clip := ui.Current().Clipboard().Text()
				if strings.TrimSpace(clip) == "" {
					setDTStatus("剪贴板未检测到 8×12 矩阵，请先复制酶标仪数据或点击「选择文件…」", true)
					v.invalidate()
					return
				}
				if pl == nil {
					setDTStatus("未找到关联孔板模块，请先关联孔板或点击「选择文件…」", true)
					v.invalidate()
					return
				}
				prev, n, err := v.ImportPlateReaderTolerant(moduleID, pl, cols, authoredRows, *valColDraft, []byte(clip))
				if err != nil {
					setDTStatus("剪贴板未检测到有效孔板矩阵，请先复制酶标仪数据或点击「选择文件…」", true)
					v.invalidate()
					return
				}
				if prev != nil && prev.NeedsConfirm {
					setDTStatus("", false)
					v.invalidate()
					return
				}
				if n == 0 {
					setDTStatus("剪贴板未检测到 8×12 矩阵，请先复制酶标仪数据或点击「选择文件…」", true)
					v.invalidate()
					return
				}
				setDTStatus(fmt.Sprintf("已从剪贴板导入 %d 孔 8×12 原始读数", n), false)
				v.invalidate()
			})
			impBtn.Children(func() {
				ui.Text("↓ 粘贴/导入 8×12").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.SingleLine(true))
			})
			if v.OnImportPlateMatrixFile != nil {
				pickBtn := ui.ButtonBase().Key("dt-import-file:"+moduleID).Label("选择文件…").
					Style(
						style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(tok.Surface),
						style.BorderWidth(1),
						style.BorderColor(tok.Border),
						style.Align(style.Center),
						style.Justify(style.Center),
						style.NoShrink(true),
					).OnClick(func() {
					v.OnImportPlateMatrixFile(moduleID)
				})
				pickBtn.Children(func() {
					ui.Text("选择文件…").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.SingleLine(true))
				})
			}
		}
		exportBtn := ui.ButtonBase().Key("dt-export-raw:"+moduleID).Label("导出原始数据").
			Style(
				style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(tok.Surface),
				style.BorderWidth(1),
				style.BorderColor(tok.Border),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.NoShrink(true),
			)
		exportBtn.Children(func() {
			ui.Text("↗ 导出 .pzfx / .xlsx / .csv").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.SingleLine(true))
		})
		kit.PopoverMenuButton(exportBtn, func(m *ui.Menu) {
			m.Item("GraphPad Prism (.pzfx 原始数据)").OnClick(func() {
				_, _ = v.saveDataTableRawExport(moduleID, pl, cols, authoredRows, *valColDraft, "pzfx")
			})
			m.Item("Excel (.xlsx 原始数据 + 8×12 矩阵)").OnClick(func() {
				_, _ = v.saveDataTableRawExport(moduleID, pl, cols, authoredRows, *valColDraft, "xlsx")
			})
			m.Item("Tidy CSV (.csv 含 excluded 标记)").OnClick(func() {
				if v.OnSaveExportFile == nil && strings.TrimSpace(v.ExportDir) == "" && v.OnExportTidyCSV != nil {
					v.OnExportTidyCSV(moduleID)
					return
				}
				_, _ = v.saveDataTableRawExport(moduleID, pl, cols, authoredRows, *valColDraft, "csv")
			})
			m.Separator()
			m.Item("复制 .pzfx 到剪贴板").OnClick(func() {
				raw, _, err := v.ExportDataTableRaw(moduleID, pl, cols, authoredRows, *valColDraft, "pzfx")
				if err != nil {
					setDTStatus("复制失败："+err.Error(), true)
					v.invalidate()
					return
				}
				ui.Current().Clipboard().SetText(string(raw))
				setDTStatus("已复制 GraphPad Prism (.pzfx) 原始数据到剪贴板", false)
				v.invalidate()
			})
			m.Item("复制 CSV 到剪贴板").OnClick(func() {
				raw, _, err := v.ExportDataTableRaw(moduleID, pl, cols, authoredRows, *valColDraft, "csv")
				if err != nil {
					setDTStatus("复制失败："+err.Error(), true)
					v.invalidate()
					return
				}
				ui.Current().Clipboard().SetText(string(raw))
				setDTStatus("已复制 Tidy CSV 原始数据到剪贴板", false)
				v.invalidate()
			})
		})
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
					if hasCurveSupport {
						lbl := map[bool]string{true: "切换为表格视图", false: "切换为 XY 曲线视图"}[*layoutDraft == "xy_curve"]
						m.Item(lbl).OnClick(func() {
							nextLayout := map[bool]string{true: "rows", false: "xy_curve"}[*layoutDraft == "xy_curve"]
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
			dtRevSig := v.ensureDTStatusRev()
			ui.DynamicOn(func() int { return dtRevSig.Get() }, func(_ int) {
				if prev := v.getPendingDirtyMatrix(moduleID); prev != nil {
					summary := formatDirtyMatrixPreviewText(prev)
					ui.Row().Key("dt-dirty-preview-bar:"+moduleID).Style(
						style.Width(style.Fill),
						style.Wrap(true),
						style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(tok.WarningBg),
						style.BorderWidth(1),
						style.BorderColor(tok.Warning.Alpha(0.45)),
						style.Align(style.Center),
						style.Gap(float32(tok.Spacing8)),
					).Children(func() {
						ui.Text(summary).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.FontFeatures("tnum"),
							style.TextColor(tok.WarningText),
							style.Grow(1),
							style.MinWidth(0),
						)
						confirmBtn := ui.ButtonBase().Key("dt-dirty-confirm:"+moduleID).Label("确认写入原始数据").
							Style(
								style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
								style.Radius(float32(tok.ControlRadius)),
								style.Background(tok.Text),
								style.Align(style.Center),
								style.Justify(style.Center),
								style.NoShrink(true),
							)
						confirmBtn.OnClick(func() {
							dtStatusBuf := v.ensureWidgetDraft("dt_export_status:"+moduleID, "")
							dtErrBuf := v.ensureWidgetDraft("dt_export_is_err:"+moduleID, "")
							n, abn, err := v.CommitDirtyMatrixPreview(moduleID, pl, cols, authoredRows, *valColDraft, prev)
							if err != nil {
								*dtStatusBuf = "写入失败：" + err.Error()
								*dtErrBuf = "1"
							} else if abn > 0 {
								*dtStatusBuf = fmt.Sprintf("已写入 %d 个有效原始读数，并标记 %d 个异常孔 (%s)", n, abn, strings.Join(prev.AbnormalTokens, "/"))
								*dtErrBuf = ""
							} else {
								*dtStatusBuf = fmt.Sprintf("已写入 %d 个原始读数", n)
								*dtErrBuf = ""
							}
							v.invalidate()
						})
						confirmBtn.Children(func() {
							ui.Text("确认写入原始数据").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.Canvas), style.SingleLine(true))
						})
						cancelBtn := ui.ButtonBase().Key("dt-dirty-cancel:"+moduleID).Label("取消").
							Style(
								style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
								style.Radius(float32(tok.ControlRadius)),
								style.Background(tok.Surface),
								style.BorderWidth(1),
								style.BorderColor(tok.Border),
								style.Align(style.Center),
								style.Justify(style.Center),
								style.NoShrink(true),
							).OnClick(func() {
							v.clearPendingDirtyMatrix(moduleID)
							v.invalidate()
						})
						cancelBtn.Children(func() {
							ui.Text("取消").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.SingleLine(true))
						})
					})
				}
				dtStatusBuf := v.ensureWidgetDraft("dt_export_status:"+moduleID, "")
				dtErrBuf := v.ensureWidgetDraft("dt_export_is_err:"+moduleID, "")
				if strings.TrimSpace(*dtStatusBuf) != "" {
					isErr := *dtErrBuf == "1"
					bg := tok.SuccessBg
					fg := tok.SuccessText
					bd := tok.Success
					if isErr {
						bg = tok.DangerBg
						fg = tok.DangerText
						bd = tok.Danger
					}
					ui.Row().Key("dt-status-banner:"+moduleID).Style(
						style.Width(style.Fill),
						style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(bg),
						style.BorderWidth(1),
						style.BorderColor(bd.Alpha(0.35)),
						style.Align(style.Center),
						style.Gap(float32(tok.Spacing8)),
					).Children(func() {
						ui.Text(*dtStatusBuf).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.TextColor(fg),
							style.Grow(1),
							style.MinWidth(0),
						)
						dismissBtn := ui.ButtonBase().Key("dt-status-dismiss:"+moduleID).Label("关闭提示").
							Style(style.Padding(0, float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.NoShrink(true)).
							OnClick(func() {
								*dtStatusBuf = ""
								*dtErrBuf = ""
								v.invalidate()
							})
						dismissBtn.Children(func() {
							ui.Text("×").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(fg))
						})
					})
				}
			})
			if hasGeom && *layoutDraft == "matrix" && *valColDraft != "" {
				v.renderDataTableMatrix(tok, dark, moduleID, pl, geom, cols, authoredRows, *valColDraft, !v.ReadOnly)
				return
			}
			if hasCurveSupport && *layoutDraft == "xy_curve" {
				v.renderDataTableXYCurve(tok, dark, moduleID, cols, authoredRows, data["curve_config"])
				return
			}

			stateFilterDraft := v.ensureWidgetDraft("dt:"+moduleID+":state_filter", "all")
			dupMap := computeDataTableUniqueDuplicates(cols, authoredRows)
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
					if cunit != "" && !columnLabelAlreadyHasUnit(clbl, cunit) {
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
									components.Button("ng/µL → nM", components.ButtonGhost).OnClick(func() {
										*formBuf = defaultNgULToNMFormula(cols)
										formSig.Set(*formBuf)
									})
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
			rowExcludedSet := map[string]bool{}
			if pl != nil {
				for _, ew := range pl.ExcludedWells {
					if uw := strings.ToUpper(strings.TrimSpace(ew)); uw != "" {
						rowExcludedSet[uw] = true
					}
				}
			}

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
				rowWellID := ""
				if pre != nil {
					rowWellID = strings.ToUpper(strings.TrimSpace(firstNonEmpty(textValue(pre, "well"), textValue(pre, "well_id"))))
				}
				rowWellExcluded := rowWellID != "" && rowExcludedSet[rowWellID]
				rowQual := v.dataTableRowQualifier(moduleID, rIdx, pre, cols)
				if rowWellExcluded && dtCategoryRank("abnormal") > dtCategoryRank(rowQual.Category) {
					rowQual = dtQualifier{Key: "excluded", Label: "已剔除孔", Category: "abnormal"}
				}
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
									renderFormulaErrorCell(tok, err)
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
							dupFirstRow, hasDup := lookupUniqueDuplicate(dupMap, ckey, rIdx)
							if rowWellExcluded && vkind == "number" && strings.TrimSpace(*buf) != "" {
								renderStrikethroughExcludedReading(tok, *buf)
								goto rangeCheck
							}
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
									renderInput := func() {
										tb := BorderlessTextInput(tok, buf, float32(tok.TextData), false, "—")
										tb.Style(style.FontFeatures("tnum"))
										if hasDup {
											tb.Style(style.Grow(1), style.MinWidth(0))
										}
										commit := func() {
											if strings.TrimSpace(*buf) != strings.TrimSpace(initStr) {
												syncRowEdit(rIdx, ckey, *buf)
											}
										}
										tb.OnShortcut(ui.Ctrl, ui.KeyD, func() {
											if val, ok := fillDownCellValue(authoredRows, rIdx, ckey); ok {
												*buf = val
												syncRowEdit(rIdx, ckey, val)
												v.invalidate()
											}
										})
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
									if hasDup {
										dupWrap := ui.Row().Key(fmt.Sprintf("dt-dup:%s:%s:%d", moduleID, ckey, rIdx)).Style(
											style.Width(style.Fill),
											style.Align(style.Center),
											style.Gap(float32(tok.Spacing4)),
											style.Padding(0, float32(tok.Spacing4)),
											style.Radius(float32(tok.ControlRadius)),
											style.BorderWidth(1),
											style.BorderColor(tok.Danger),
										)
										dupWrap.Children(func() {
											renderInput()
											ui.Text("⚠").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Danger), style.NoShrink(true))
										})
										components.Tooltip(dupWrap, fmt.Sprintf("重复值：与第 %d 行冲突", dupFirstRow+1))
									} else {
										renderInput()
									}
								}
							} else {
								if vkind == "number" && strings.TrimSpace(*buf) != "" {
									if numVal, parseErr := strconv.ParseFloat(strings.TrimSpace(*buf), 64); parseErr == nil {
										renderSciNumber(tok, numVal, "", float32(tok.TextData), tok.Text, false)
										goto rangeCheck
									}
								}
								dispText := firstNonEmpty(*buf, "—")
								if dispText != "—" {
									dispText = resolveDataTableCellGroupLabel(ckey, dispText, PlateGroupLabelMap(v.Doc))
								}
								if hasDup {
									dupWrap := ui.Row().Key(fmt.Sprintf("dt-dup-ro:%s:%s:%d", moduleID, ckey, rIdx)).Style(
										style.Width(style.Fill),
										style.Align(style.Center),
										style.Gap(float32(tok.Spacing4)),
										style.Padding(0, float32(tok.Spacing4)),
										style.Radius(float32(tok.ControlRadius)),
										style.BorderWidth(1),
										style.BorderColor(tok.Danger),
									)
									dupWrap.Children(func() {
										ui.Text(dispText).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
										ui.Text("⚠").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Danger), style.NoShrink(true))
									})
									components.Tooltip(dupWrap, fmt.Sprintf("重复值：与第 %d 行冲突", dupFirstRow+1))
								} else {
									ui.Text(dispText).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
								}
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
	case "excluded", "invalid", "已排除", "排除", "qc剔除", "已剔除孔", "排除单元":
		return dtQualifier{Key: "excluded", Label: "已剔除孔", Category: "abnormal"}, true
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
		return geo.StatusGlyph(tok.Tokens, geo.StatusExcluded, geo.WithStatusSize(size), geo.WithStatusLabel("已剔除孔"))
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
	var numericCols []map[string]any
	for _, cm := range cols {
		if xyIsNumericCol(cm, authoredRows) {
			numericCols = append(numericCols, cm)
		}
	}
	rawLayout := textValue(data, "layout")
	hasCurveSupport := rawLayout == "xy_curve" || len(numericCols) >= 2
	layoutDraft := v.ensureWidgetDraft("dt_layout:"+moduleID, firstNonEmpty(rawLayout, "rows"))
	if !hasGeom && *layoutDraft == "matrix" {
		*layoutDraft = "rows"
	}
	if !hasCurveSupport && *layoutDraft == "xy_curve" {
		*layoutDraft = "rows"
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
			if interactiveRun || hasGeom || hasCurveSupport || (!v.ReadOnly && v.OnImportPlateMatrixFile != nil) || v.OnExportTidyCSV != nil {
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					if hasGeom || hasCurveSupport {
						curLay := firstNonEmpty(*layoutDraft, "rows")
						var layOpts []asterdocSegOpt
						if hasGeom {
							layOpts = append(layOpts,
								asterdocSegOpt{ID: "rows", Label: "列表"},
								asterdocSegOpt{ID: "matrix", Label: "孔板矩阵"},
							)
						} else {
							layOpts = append(layOpts, asterdocSegOpt{ID: "rows", Label: "表格"})
						}
						if hasCurveSupport {
							layOpts = append(layOpts, asterdocSegOpt{ID: "xy_curve", Label: "曲线"})
						}
						renderAsterdocSegmentedTrack(tok, "dt-layout-seg:"+moduleID, layOpts, curLay, func(id string) {
							if *layoutDraft == id {
								return
							}
							*layoutDraft = id
							if editableDesign {
								v.emitAnyModuleEdit(moduleID, map[string]any{"layout": id})
							}
							v.invalidate()
						})
						if hasGeom && *layoutDraft == "matrix" && len(numericCols) > 1 {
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
			if hasCurveSupport && *layoutDraft == "xy_curve" {
				v.renderDataTableXYCurve(tok, dark, moduleID, cols, authoredRows, data["curve_config"])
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
			legacyDupMap := computeDataTableUniqueDuplicates(cols, authoredRows)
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
									renderFormulaErrorCell(tok, err)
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
							legacyDupFirst, legacyHasDup := lookupUniqueDuplicate(legacyDupMap, ckey, rIdx)
							if interactiveRun {
								bufSig := stringSignalFromPtr(v, "dt_cell_sig:"+cellKey, buf)
								eColIdx := editableColPos[ckey]
								rowIdxSnap := rIdx
								colKeySnap := ckey
								renderLegacyInput := func() {
									tb := components.TextBox(bufSig, components.TextBoxOptions{Placeholder: "输入"})
									if legacyHasDup {
										tb.Style(style.Grow(1), style.MinWidth(0))
									}
									tb.OnPaste(func(text string) bool {
										if !strings.ContainsAny(text, "\t\n\r") {
											return false
										}
										v.applyClipboardToDataTableAt(moduleID, cols, len(authoredRows), rowIdxSnap, eColIdx, text)
										return true
									})
									tb.OnTextKey(func(k ui.TextKey) bool {
										if k.Key == ui.KeyD && k.Mods&ui.Ctrl != 0 {
											if val, ok := fillDownCellValue(authoredRows, rowIdxSnap, colKeySnap); ok {
												*buf = val
												bufSig.Set(val)
												v.setTableCell(moduleID, v.cellDraftKey(moduleID, rowIdxSnap, colKeySnap), val)
												v.invalidate()
												return true
											}
											if rowIdxSnap > 0 {
												aboveKey := v.cellDraftKey(moduleID, rowIdxSnap-1, colKeySnap)
												aboveVal := v.dataTableCellVal(moduleID, rowIdxSnap-1, colKeySnap, nil)
												if v.TableCells != nil && v.TableCells[moduleID] != nil {
													if saved, exists := v.TableCells[moduleID][aboveKey]; exists {
														aboveVal = saved
													}
												}
												*buf = aboveVal
												bufSig.Set(aboveVal)
												v.setTableCell(moduleID, v.cellDraftKey(moduleID, rowIdxSnap, colKeySnap), aboveVal)
												v.invalidate()
												return true
											}
										}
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
								}
								if legacyHasDup {
									dupWrap := ui.Row().Key(fmt.Sprintf("dt-leg-dup:%s:%s:%d", moduleID, ckey, rIdx)).Style(
										style.Width(style.Fill),
										style.Align(style.Center),
										style.Gap(float32(tok.Spacing4)),
										style.Padding(0, float32(tok.Spacing4)),
										style.Radius(float32(tok.ControlRadius)),
										style.BorderWidth(1),
										style.BorderColor(tok.Danger),
									)
									dupWrap.Children(func() {
										renderLegacyInput()
										ui.Text("⚠").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Danger), style.NoShrink(true))
									})
									components.Tooltip(dupWrap, fmt.Sprintf("重复值：与第 %d 行冲突", legacyDupFirst+1))
								} else {
									renderLegacyInput()
								}
							} else {
								dispText := firstNonEmpty(*buf, "—")
								if dispText != "—" {
									dispText = resolveDataTableCellGroupLabel(ckey, dispText, PlateGroupLabelMap(v.Doc))
								}
								if legacyHasDup {
									dupWrap := ui.Row().Key(fmt.Sprintf("dt-leg-dup-ro:%s:%s:%d", moduleID, ckey, rIdx)).Style(
										style.Width(style.Fill),
										style.Align(style.Center),
										style.Gap(float32(tok.Spacing4)),
										style.Padding(0, float32(tok.Spacing4)),
										style.Radius(float32(tok.ControlRadius)),
										style.BorderWidth(1),
										style.BorderColor(tok.Danger),
									)
									dupWrap.Children(func() {
										ui.Text(dispText).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.Grow(1), style.MinWidth(0))
										ui.Text("⚠").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Danger), style.NoShrink(true))
									})
									components.Tooltip(dupWrap, fmt.Sprintf("重复值：与第 %d 行冲突", legacyDupFirst+1))
								} else {
									ui.Text(dispText).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.FontFeatures("tnum"))
								}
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
									renderFormulaErrorCell(tok, err)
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
					ui.Text("快捷模板：").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					components.Button("ng/µL → nM", components.ButtonGhost).OnClick(func() {
						*newFormula = defaultNgULToNMFormula(cols)
						formSig.Set(*newFormula)
					})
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

func splitInternalRepSuffix(id string) (prefix, rep string, ok bool) {
	idx := strings.LastIndexByte(id, '-')
	if idx <= 0 || idx >= len(id)-1 {
		return "", "", false
	}
	suf := id[idx+1:]
	for i := 0; i < len(suf); i++ {
		if suf[i] < '0' || suf[i] > '9' {
			return "", "", false
		}
	}
	return id[:idx], suf, true
}

// resolveHumanGroupName maps raw internal group or replicate IDs (e.g. "g-1",
// "g-1-1", "g-2-3") to their human-readable group names from lblMap.
func resolveHumanGroupName(raw string, lblMap map[string]string) string {
	s := strings.TrimSpace(raw)
	if s == "" || len(lblMap) == 0 {
		return s
	}
	if name := strings.TrimSpace(lblMap[s]); name != "" {
		return name
	}
	if prefix, _, ok := splitInternalRepSuffix(s); ok {
		if name := strings.TrimSpace(lblMap[prefix]); name != "" {
			return name
		}
	}
	return s
}

func resolveDataTableCellGroupLabel(colKey, raw string, lblMap map[string]string) string {
	s := strings.TrimSpace(raw)
	if s == "" || len(lblMap) == 0 {
		return s
	}
	ck := strings.ToLower(strings.TrimSpace(colKey))
	isGrpOrSampleCol := ck == "group" || ck == "group_id" || ck == "sample_id" || ck == "sample" || strings.Contains(ck, "group")
	if name := strings.TrimSpace(lblMap[s]); name != "" && (isGrpOrSampleCol || strings.HasPrefix(s, "g-")) {
		return name
	}
	if prefix, rep, ok := splitInternalRepSuffix(s); ok {
		if name := strings.TrimSpace(lblMap[prefix]); name != "" && (isGrpOrSampleCol || strings.HasPrefix(prefix, "g-")) {
			return fmt.Sprintf("%s #%s", name, rep)
		}
	}
	return s
}

func resolveMatrixWellMeta(wID, gid, sampleID string, lblMap map[string]string) (shortLbl, fullLbl string) {
	humanGrp := ""
	repSuffix := ""
	if gid != "" {
		if name := strings.TrimSpace(lblMap[gid]); name != "" {
			humanGrp = name
		}
	}
	sampleTrim := strings.TrimSpace(sampleID)
	isInternalSample := false
	if sampleTrim != "" {
		if name := strings.TrimSpace(lblMap[sampleTrim]); name != "" {
			if humanGrp == "" {
				humanGrp = name
			}
			isInternalSample = true
		} else if prefix, rep, ok := splitInternalRepSuffix(sampleTrim); ok {
			if gid != "" && prefix == gid {
				repSuffix = rep
				isInternalSample = true
			} else if name := strings.TrimSpace(lblMap[prefix]); name != "" {
				if humanGrp == "" {
					humanGrp = name
				}
				repSuffix = rep
				isInternalSample = true
			}
		}
	}
	if humanGrp == "" && gid != "" && !strings.HasPrefix(gid, "g-") {
		humanGrp = gid
	}

	switch {
	case humanGrp != "" && repSuffix != "" && isInternalSample:
		shortLbl = humanGrp
		fullLbl = fmt.Sprintf("%s · %s #%s", wID, humanGrp, repSuffix)
	case humanGrp != "" && sampleTrim != "" && !isInternalSample:
		shortLbl = humanGrp
		fullLbl = fmt.Sprintf("%s · %s (%s)", wID, humanGrp, sampleTrim)
	case humanGrp != "":
		shortLbl = humanGrp
		fullLbl = fmt.Sprintf("%s · %s", wID, humanGrp)
	case sampleTrim != "":
		shortLbl = sampleTrim
		fullLbl = fmt.Sprintf("%s · %s", wID, sampleTrim)
	default:
		shortLbl = ""
		fullLbl = wID
	}
	return shortLbl, fullLbl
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
	lblMap := PlateGroupLabelMap(v.Doc)
	var docGraph *SciGraph
	if v.Doc != nil {
		docGraph = BuildSciGraph(v.Doc)
	}
	excludedWells := map[string]bool{}
	seenGrp := map[string]bool{}
	var legendGroups []string
	var excludedNotes []string
	for r := 0; r < geom.Rows; r++ {
		for col := 0; col < geom.Columns; col++ {
			wID := fmt.Sprintf("%s%d", rowLabel(r), col+1)
			if gid := wellGroups[wID]; gid != "" && !seenGrp[gid] {
				seenGrp[gid] = true
				legendGroups = append(legendGroups, gid)
			}
			if docGraph != nil {
				if unit, ok := docGraph.UnitForWell(pl.ID, wID); ok && unit.Excluded {
					excludedWells[wID] = true
				}
			}
		}
	}
	for _, ew := range pl.ExcludedWells {
		if uw := strings.ToUpper(strings.TrimSpace(ew)); uw != "" {
			excludedWells[uw] = true
		}
	}
	sort.Strings(legendGroups)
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

	fitScreenPtr := v.ensureWidgetBool("dt_mat_fit:" + moduleID)
	canFitScreen := geom.Columns > 6 && geom.Columns <= 12 && !v.MobileCompact
	fitScreen := canFitScreen && *fitScreenPtr
	rowHdrW := float32(tok.Spacing24)
	cellGap := float32(tok.Spacing4)
	cellW := float32(84)
	if geom.Columns <= 6 {
		cellW = 100
	} else if geom.Columns > 12 {
		cellW = 64
	} else if fitScreen {
		availW := v.effectiveContainerWidth()
		if availW <= 0 {
			availW = float32(tok.Spacing48) * 20
		}
		fitW := (availW - rowHdrW - float32(geom.Columns)*cellGap - float32(tok.Spacing16)) / float32(geom.Columns)
		if fitW > 84 {
			fitW = 84
		}
		if fitW < 52 {
			fitW = 52
		}
		cellW = fitW
	}

	renderMatrixHeader := func() {
		if len(legendGroups) > 0 || len(excludedWells) > 0 || canFitScreen {
			ui.Row().Key("dt-mat-legend:"+moduleID).Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing12)), style.Padding(0, 0, float32(tok.Spacing4), 0)).Children(func() {
				for _, gid := range legendGroups {
					hName := resolveHumanGroupName(gid, lblMap)
					dotCol := plateui.GroupColorIndexed(gid, idxMap, dark)
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Box().Style(style.Width(float32(tok.Spacing8)), style.Height(float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Background(dotCol), style.NoShrink(true))
						ui.Text(hName).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
					})
				}
				if len(excludedWells) > 0 {
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						geo.StatusGlyph(tok.Tokens, geo.StatusExcluded, geo.WithStatusSize(11), geo.WithStatusLabel("已剔除孔"))
						ui.Textf("已剔除孔 (%d)", len(excludedWells)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
					})
				}
				if canFitScreen {
					ui.Spacer()
					fitBG := tok.Surface
					fitFG := tok.TextMuted
					fitBC := tok.Border
					if fitScreen {
						fitBG = tok.Text
						fitFG = tok.Canvas
						fitBC = tok.Text
					}
					fitBtn := ui.ButtonBase().Key("dt-mat-fit-toggle:"+moduleID).Label("1–12 一屏适配").
						Style(
							style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(fitBG),
							style.BorderWidth(1),
							style.BorderColor(fitBC),
							style.Align(style.Center),
							style.Justify(style.Center),
							style.NoShrink(true),
						).OnClick(func() {
						*fitScreenPtr = !*fitScreenPtr
						v.invalidate()
					})
					fitBtn.Children(func() {
						ui.Text("1–12 一屏适配").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(fitFG), style.FontFeatures("tnum"), style.SingleLine(true))
					})
				}
			})
		}
	}

	drawGrid := func() {
		ui.Column().Style(style.Gap(cellGap)).Children(func() {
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
						gid := wellGroups[wID]
						shortLbl, fullLbl := resolveMatrixWellMeta(wID, gid, pl.Samples[wID], lblMap)
						isExcluded := excludedWells[wID]
						if isExcluded {
							fullLbl += " · 已剔除孔"
						}
						if sampleColKey != "" && pl.Samples[wID] != "" && strings.TrimSpace(v.dataTableCellVal(moduleID, rIdx, sampleColKey, pre)) == "" {
							sampleVal := resolveDataTableCellGroupLabel(sampleColKey, pl.Samples[wID], lblMap)
							v.setTableCell(moduleID, v.cellDraftKey(moduleID, rIdx, sampleColKey), sampleVal)
						}

						outOfRange := false
						if strings.TrimSpace(*buf) != "" {
							if nv, err := strconv.ParseFloat(strings.TrimSpace(*buf), 64); err == nil {
								outOfRange = (hasMin && nv < minV) || (hasMax && nv > maxV)
							}
						}
						dotCol := plateui.GroupColorIndexed(gid, idxMap, dark)
						if gid == "" {
							dotCol = tok.Border
						}
						borderCol := tok.HairlineDivider
						cellBg := tok.Elevated
						if strings.TrimSpace(*buf) != "" {
							cellBg = tok.Surface
						}
						if isExcluded {
							borderCol = tok.Danger
						} else if outOfRange {
							borderCol = tok.Warning
						}
						cellBox := ui.Column().Style(style.Width(cellW), style.Padding(float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(cellBg), style.BorderWidth(1), style.BorderColor(borderCol), style.Gap(2)).Tooltip(fullLbl)
						cellBox.Children(func() {
							ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Box().Style(style.Width(6), style.Height(6), style.NoShrink(true), style.Radius(float32(tok.PillRadius)), style.Background(dotCol))
								lbl := wID
								if shortLbl != "" && geom.Columns <= 12 {
									lbl = wID + " " + shortLbl
								}
								ui.Text(lbl).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
							})
							if isExcluded {
								rawVal := strings.TrimSpace(*buf)
								if rawVal != "" {
									excludedNotes = append(excludedNotes, fmt.Sprintf("%s (%s)", wID, rawVal))
								} else {
									excludedNotes = append(excludedNotes, wID)
								}
								renderStrikethroughExcludedReading(tok, rawVal)
							} else if interactiveRun {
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
			// Panel C honest raw-data-only footer & excluded well sync note
			if len(excludedNotes) > 0 {
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.Padding(float32(tok.Spacing4), 0, 0, 0)).Children(func() {
					ui.Textf("联动状态：%s 已同步孔板污染标记 — 原始数值完整保留不删除，导出 Prism .pzfx 时自动标记排除位。", strings.Join(excludedNotes, "、")).
						Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					ui.Spacer()
					ui.Text("仅原始数据，外部工具做拟合/统计").
						Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
				})
			}
		})
	}
	renderMatrixHeader()
	if geom.Columns > 6 && !fitScreen {
		ui.ScrollView().ScrollbarAxes(true, false).KeepScrollbars(true).Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill)).Children(drawGrid)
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
	anyNamedWell := false
	for idx, rm := range authoredRows {
		w := strings.ToUpper(strings.TrimSpace(firstNonEmpty(textValue(rm, "well"), textValue(rm, "well_id"))))
		if w != "" {
			wellToRow[w] = idx
			usedRow[idx] = true
			anyNamedWell = true
		}
	}
	nextIdx := len(authoredRows)
	for r := 0; r < geom.Rows; r++ {
		for col := 0; col < geom.Columns; col++ {
			wID := fmt.Sprintf("%s%d", rowLabel(r), col+1)
			if _, ok := wellToRow[wID]; ok {
				continue
			}
			if len(authoredRows) == 0 || (!anyNamedWell && len(authoredRows) == geom.Rows*geom.Columns) {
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
			// Consume unified SciUnit: ALWAYS preserve raw reading even for excluded wells (never delete!).
			unit, hasUnit := SciUnit{}, false
			if docGraph != nil {
				unit, hasUnit = docGraph.UnitForWell(pl.ID, wID)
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

// renderStrikethroughExcludedReading displays a preserved raw reading for a
// plate-excluded (contaminated/bubble) well with a crisp danger strikethrough
// badge ("0.312 ⊘"). The raw reading is NEVER deleted or hidden.
func renderStrikethroughExcludedReading(tok theme.Tokens, rawVal string) {
	label := "⊘"
	if strings.TrimSpace(rawVal) != "" {
		label = strings.TrimSpace(rawVal) + " ⊘"
	}
	badge := ui.Row().Style(
		style.Padding(0, float32(tok.Spacing4)),
		style.Radius(float32(tok.ControlRadius)),
		style.Background(tok.Danger.Alpha(0.08)),
		style.Align(style.Center),
		style.Gap(float32(tok.Spacing4)),
		style.NoShrink(true),
	)
	if strings.TrimSpace(rawVal) != "" {
		badge.DrawOver(func(p *ui.Painter, r ui.Rect) {
			y := r.Y + r.H*0.5
			p.Line(r.X+2, y, r.X+r.W-14, y, 1.2, tok.Danger)
		})
	}
	badge.Children(func() {
		ui.Text(label).Style(
			style.FontSize(float32(tok.TextData)),
			style.FontWeight(style.Medium),
			style.TextColor(tok.Danger),
			style.FontFeatures("tnum"),
			style.SingleLine(true),
		)
	})
}

var (
	pendingDirtyMatrixMu  sync.Mutex
	pendingDirtyMatrixMap = map[*View]map[string]*labio.DirtyMatrixPreview{}
)

func (v *View) setPendingDirtyMatrix(moduleID string, prev *labio.DirtyMatrixPreview) {
	if v == nil || moduleID == "" {
		return
	}
	pendingDirtyMatrixMu.Lock()
	defer pendingDirtyMatrixMu.Unlock()
	if prev == nil {
		if m := pendingDirtyMatrixMap[v]; m != nil {
			delete(m, moduleID)
			if len(m) == 0 {
				delete(pendingDirtyMatrixMap, v)
			}
		}
		return
	}
	m := pendingDirtyMatrixMap[v]
	if m == nil {
		m = map[string]*labio.DirtyMatrixPreview{}
		pendingDirtyMatrixMap[v] = m
	}
	m[moduleID] = prev
}

func (v *View) getPendingDirtyMatrix(moduleID string) *labio.DirtyMatrixPreview {
	if v == nil || moduleID == "" {
		return nil
	}
	pendingDirtyMatrixMu.Lock()
	defer pendingDirtyMatrixMu.Unlock()
	if m := pendingDirtyMatrixMap[v]; m != nil {
		return m[moduleID]
	}
	return nil
}

func (v *View) clearPendingDirtyMatrix(moduleID string) {
	v.setPendingDirtyMatrix(moduleID, nil)
}

func formatDirtyMatrixPreviewText(prev *labio.DirtyMatrixPreview) string {
	if prev == nil {
		return ""
	}
	if prev.AbnormalCount > 0 {
		tokens := strings.Join(prev.AbnormalTokens, "/")
		if tokens == "" {
			tokens = "OVRFLW/NaN"
		}
		return fmt.Sprintf("识别到 %d 个有效读数 + %d 个溢出异常孔 (%s)", prev.ValidCount, prev.AbnormalCount, tokens)
	}
	return fmt.Sprintf("识别到 %d×%d 子矩阵（%d 个有效读数）", prev.Rows, prev.Cols, prev.ValidCount)
}

// ImportPlateReaderTolerant parses a pasted full or partial plate-reader matrix
// via labio.ParsePlateReaderMatrixTolerant. Clean full numeric matrices commit
// immediately with zero extra clicks. Partial sub-matrices or matrices carrying
// abnormal instrument tokens (OVRFLW/NaN/N/A/ERR) are staged for 1-line inline
// confirmation before mutating the document. Strictly raw-data-only.
func (v *View) ImportPlateReaderTolerant(moduleID string, pl *Plate, cols, authoredRows []map[string]any, valColKey string, data []byte) (*labio.DirtyMatrixPreview, int, error) {
	if pl == nil {
		return nil, 0, fmt.Errorf("未找到关联孔板模块")
	}
	geom, ok := geometryForPlate(pl.Format, pl.Topology, pl.Rows, pl.Columns)
	if !ok {
		geom = Geometry{Rows: 8, Columns: 12}
	}
	prev, err := labio.ParsePlateReaderMatrixTolerant(data, geom.Rows, geom.Columns)
	if err != nil {
		return nil, 0, err
	}
	if prev.NeedsConfirm {
		v.setPendingDirtyMatrix(moduleID, prev)
		return prev, 0, nil
	}
	valid, _, err := v.CommitDirtyMatrixPreview(moduleID, pl, cols, authoredRows, valColKey, prev)
	if err != nil {
		return prev, 0, err
	}
	return prev, valid, nil
}

// CommitDirtyMatrixPreview writes valid raw readings into the data_table and
// preserves abnormal instrument tokens as raw text while flagging those wells
// in the linked plate's excluded_wells list (never writing NaN/Inf floats).
func (v *View) CommitDirtyMatrixPreview(moduleID string, pl *Plate, cols, authoredRows []map[string]any, valColKey string, prev *labio.DirtyMatrixPreview) (validWritten, abnormalFlagged int, err error) {
	if pl == nil || prev == nil {
		return 0, 0, fmt.Errorf("缺少待写入的原始矩阵预览")
	}
	defer v.clearPendingDirtyMatrix(moduleID)

	nextCols := cloneRowsSlice(cols)
	colsChanged := false
	hasWellCol := false
	for _, cm := range nextCols {
		k := textValue(cm, "key")
		if k == "well" || k == "well_id" {
			hasWellCol = true
			break
		}
	}
	if !hasWellCol {
		nextCols = append([]map[string]any{{
			"key":        "well",
			"label":      "孔位",
			"value_kind": "text",
		}}, nextCols...)
		colsChanged = true
	}
	if strings.TrimSpace(valColKey) == "" {
		for _, cm := range nextCols {
			if textValue(cm, "value_kind") == "number" {
				valColKey = textValue(cm, "key")
				break
			}
		}
	}
	if strings.TrimSpace(valColKey) == "" {
		valColKey = "value"
		hasValKey := false
		for _, cm := range nextCols {
			if textValue(cm, "key") == valColKey {
				hasValKey = true
				break
			}
		}
		if !hasValKey {
			nextCols = append(nextCols, map[string]any{
				"key":        valColKey,
				"label":      "读数",
				"value_kind": "number",
			})
			colsChanged = true
		}
	}

	geom, ok := geometryForPlate(pl.Format, pl.Topology, pl.Rows, pl.Columns)
	if !ok {
		geom = Geometry{Rows: max(prev.Rows, 8), Columns: max(prev.Cols, 12)}
	}
	wellToRow, wellColKey, sampleColKey := dataTableWellRowMap(nextCols, authoredRows, geom)
	if wellColKey == "" {
		wellColKey = "well"
	}
	wellGroups := pl.WellGroups()
	lblMap := PlateGroupLabelMap(v.Doc)
	nextRows := cloneRowsSlice(authoredRows)

	exclSet := map[string]bool{}
	for _, ew := range pl.ExcludedWells {
		if uw := strings.ToUpper(strings.TrimSpace(ew)); uw != "" {
			exclSet[uw] = true
		}
	}

	for _, cell := range prev.Cells {
		wID := strings.ToUpper(strings.TrimSpace(cell.Coord))
		rawStr := strings.TrimSpace(cell.Raw)
		if wID == "" || rawStr == "" {
			continue
		}
		rIdx := wellToRow[wID]
		for len(nextRows) <= rIdx {
			nextRows = append(nextRows, map[string]any{})
		}
		row := nextRows[rIdx]
		if strings.TrimSpace(textValue(row, wellColKey)) == "" {
			row[wellColKey] = wID
		}
		if sampleColKey != "" && strings.TrimSpace(textValue(row, sampleColKey)) == "" {
			if s := strings.TrimSpace(pl.Samples[wID]); s != "" {
				row[sampleColKey] = resolveDataTableCellGroupLabel(sampleColKey, s, lblMap)
			} else if gid := wellGroups[wID]; gid != "" {
				row[sampleColKey] = resolveHumanGroupName(gid, lblMap)
			}
		}
		if strings.TrimSpace(textValue(row, "group")) == "" {
			if gid := wellGroups[wID]; gid != "" {
				row["group"] = resolveHumanGroupName(gid, lblMap)
			}
		}
		if cell.Abnormal || cell.Value == nil || math.IsNaN(*cell.Value) || math.IsInf(*cell.Value, 0) {
			// Raw-data-only: preserve abnormal instrument token as text, never NaN/Inf float.
			row[valColKey] = rawStr
			exclSet[wID] = true
			abnormalFlagged++
		} else {
			row[valColKey] = *cell.Value
			validWritten++
		}
		ck := v.cellDraftKey(moduleID, rIdx, valColKey)
		v.setTableCell(moduleID, ck, rawStr)
		buf := v.ensureWidgetDraft(ck, rawStr)
		*buf = rawStr
		wck := v.cellDraftKey(moduleID, rIdx, wellColKey)
		v.setTableCell(moduleID, wck, wID)
		wBuf := v.ensureWidgetDraft(wck, wID)
		*wBuf = wID
	}

	if (validWritten > 0 || abnormalFlagged > 0) && (v.Doc != nil || v.OnUpdateModule != nil || v.OnUpdateStepBlock != nil) {
		patch := map[string]any{"rows": nextRows}
		if colsChanged {
			patch["columns"] = nextCols
		}
		prevErr := v.PlateSampleError
		v.PlateSampleError = ""
		v.emitAnyModuleEdit(moduleID, patch)
		if v.PlateSampleError != "" && v.PlateSampleError != prevErr {
			msg := v.PlateSampleError
			v.PlateSampleError = prevErr
			return 0, 0, fmt.Errorf("%s", msg)
		}
		if abnormalFlagged > 0 {
			nextExcl := make([]string, 0, len(exclSet))
			for w := range exclSet {
				nextExcl = append(nextExcl, w)
			}
			sort.Strings(nextExcl)
			v.PlateSampleError = ""
			v.emitAnyModuleEdit(pl.ID, map[string]any{"excluded_wells": nextExcl})
			if v.PlateSampleError != "" && v.PlateSampleError != prevErr {
				msg := v.PlateSampleError
				v.PlateSampleError = prevErr
				return validWritten, 0, fmt.Errorf("%s", msg)
			}
			pl.ExcludedWells = nextExcl
		}
		v.PlateSampleError = prevErr
	}
	return validWritten, abnormalFlagged, nil
}

// ImportPlateReader8x12Raw parses an 8×12 plate-reader TSV/CSV/XLSX export via
// labio.ParsePlateReaderMatrix8x12 and populates data_table raw readings aligned
// to well IDs A1..H12 without deleting existing group associations or excluded
// well raw values.
func (v *View) ImportPlateReader8x12Raw(moduleID string, pl *Plate, cols, authoredRows []map[string]any, valColKey string, data []byte, opts ...labio.TabularOptions) (int, error) {
	if pl == nil {
		return 0, fmt.Errorf("未找到关联孔板模块")
	}
	nextCols := cloneRowsSlice(cols)
	colsChanged := false
	hasWellCol := false
	for _, cm := range nextCols {
		k := textValue(cm, "key")
		if k == "well" || k == "well_id" {
			hasWellCol = true
			break
		}
	}
	if !hasWellCol {
		nextCols = append([]map[string]any{{
			"key":        "well",
			"label":      "孔位",
			"value_kind": "text",
		}}, nextCols...)
		colsChanged = true
	}
	if strings.TrimSpace(valColKey) == "" {
		for _, cm := range nextCols {
			if textValue(cm, "value_kind") == "number" {
				valColKey = textValue(cm, "key")
				break
			}
		}
	}
	if strings.TrimSpace(valColKey) == "" {
		valColKey = "value"
		hasValKey := false
		for _, cm := range nextCols {
			if textValue(cm, "key") == valColKey {
				hasValKey = true
				break
			}
		}
		if !hasValKey {
			nextCols = append(nextCols, map[string]any{
				"key":        valColKey,
				"label":      "读数",
				"value_kind": "number",
			})
			colsChanged = true
		}
	}
	res, err := labio.ParsePlateReaderMatrix8x12(data, opts...)
	if err != nil {
		return 0, err
	}
	geom := Geometry{Rows: res.Rows, Columns: res.Cols}
	wellToRow, wellColKey, sampleColKey := dataTableWellRowMap(nextCols, authoredRows, geom)
	if wellColKey == "" {
		wellColKey = "well"
	}
	wellGroups := pl.WellGroups()
	lblMap := PlateGroupLabelMap(v.Doc)
	nextRows := cloneRowsSlice(authoredRows)

	filled := 0
	maxRow := len(nextRows) - 1
	for _, rd := range res.Ordered {
		rawStr := strings.TrimSpace(rd.Raw)
		if rawStr == "" && rd.Value == nil {
			continue
		}
		if rawStr == "" && rd.Value != nil {
			rawStr = strconv.FormatFloat(*rd.Value, 'g', -1, 64)
		}
		wID := strings.ToUpper(strings.TrimSpace(rd.Coord))
		rIdx := wellToRow[wID]
		for len(nextRows) <= rIdx {
			nextRows = append(nextRows, map[string]any{})
		}
		if rIdx > maxRow {
			maxRow = rIdx
		}
		row := nextRows[rIdx]
		if strings.TrimSpace(textValue(row, wellColKey)) == "" {
			row[wellColKey] = wID
		}
		if sampleColKey != "" && strings.TrimSpace(textValue(row, sampleColKey)) == "" {
			if s := strings.TrimSpace(pl.Samples[wID]); s != "" {
				row[sampleColKey] = resolveDataTableCellGroupLabel(sampleColKey, s, lblMap)
			} else if gid := wellGroups[wID]; gid != "" {
				row[sampleColKey] = resolveHumanGroupName(gid, lblMap)
			}
		}
		if strings.TrimSpace(textValue(row, "group")) == "" {
			if gid := wellGroups[wID]; gid != "" {
				row["group"] = resolveHumanGroupName(gid, lblMap)
			}
		}
		if rd.Value != nil {
			row[valColKey] = *rd.Value
		} else {
			row[valColKey] = rawStr
		}
		ck := v.cellDraftKey(moduleID, rIdx, valColKey)
		v.setTableCell(moduleID, ck, rawStr)
		buf := v.ensureWidgetDraft(ck, rawStr)
		*buf = rawStr
		wck := v.cellDraftKey(moduleID, rIdx, wellColKey)
		v.setTableCell(moduleID, wck, wID)
		wBuf := v.ensureWidgetDraft(wck, wID)
		*wBuf = wID
		filled++
	}
	if filled > 0 && (v.Doc != nil || v.OnUpdateModule != nil || v.OnUpdateStepBlock != nil) {
		patch := map[string]any{"rows": nextRows}
		if colsChanged {
			patch["columns"] = nextCols
		}
		v.emitAnyModuleEdit(moduleID, patch)
	}
	return filled, nil
}

// BuildDataTableRawRecords converts a data_table and its linked plate into
// structured raw-only records carrying human group names and plate-synced
// exclusion flags. Excluded raw values are preserved intact.
func (v *View) BuildDataTableRawRecords(moduleID string, pl *Plate, cols, authoredRows []map[string]any, valColKey string) []labio.DataTableRawRecord {
	if strings.TrimSpace(valColKey) == "" {
		for _, cm := range cols {
			if textValue(cm, "value_kind") == "number" {
				valColKey = textValue(cm, "key")
				break
			}
		}
	}
	colLabel := valColKey
	colUnit := ""
	for _, cm := range cols {
		if textValue(cm, "key") == valColKey {
			colLabel = firstNonEmpty(textValue(cm, "label"), valColKey)
			colUnit = textValue(cm, "unit")
			break
		}
	}
	lblMap := PlateGroupLabelMap(v.Doc)
	excludedSet := map[string]bool{}
	var wellGroups map[string]string
	if pl != nil {
		wellGroups = pl.WellGroups()
		for _, ew := range pl.ExcludedWells {
			if uw := strings.ToUpper(strings.TrimSpace(ew)); uw != "" {
				excludedSet[uw] = true
			}
		}
	}
	var docGraph *SciGraph
	if v.Doc != nil {
		docGraph = BuildSciGraph(v.Doc)
	}

	out := make([]labio.DataTableRawRecord, 0, len(authoredRows))
	for rIdx, row := range authoredRows {
		wID := strings.ToUpper(strings.TrimSpace(firstNonEmpty(textValue(row, "well"), textValue(row, "well_id"))))
		rawStr := strings.TrimSpace(v.dataTableCellVal(moduleID, rIdx, valColKey, row))
		var valPtr *float64
		if f, err := strconv.ParseFloat(rawStr, 64); err == nil {
			vc := f
			valPtr = &vc
		} else if f, ok := numericValue(row[valColKey]); ok {
			vc := f
			valPtr = &vc
			if rawStr == "" {
				rawStr = formatAnyValue(row[valColKey])
			}
		}
		grpName := strings.TrimSpace(textValue(row, "group"))
		if grpName == "" && pl != nil && wID != "" {
			if gid := wellGroups[wID]; gid != "" {
				grpName = resolveHumanGroupName(gid, lblMap)
			}
		}
		if grpName != "" {
			grpName = resolveHumanGroupName(grpName, lblMap)
		}
		sampleID := strings.TrimSpace(firstNonEmpty(
			v.dataTableCellVal(moduleID, rIdx, "sample_id", row),
			textValue(row, "sample_id"),
			textValue(row, "sample"),
		))
		if sampleID == "" && pl != nil && wID != "" {
			sampleID = pl.Samples[wID]
		}
		role := strings.TrimSpace(textValue(row, "role"))
		if role == "" && pl != nil && wID != "" {
			role = pl.Roles[wID]
		}
		conc := ""
		if pl != nil && wID != "" {
			if pl.Layers != nil {
				if lv := strings.TrimSpace(pl.Layers["浓度梯度"][wID]); lv != "" {
					conc = lv
				}
			}
			if conc == "" {
				for fk, fv := range pl.WellFactors(wID) {
					if strings.Contains(fk, "浓度") || strings.EqualFold(fk, "conc") {
						conc = strings.TrimSpace(fv)
						break
					}
				}
			}
		}
		isExcluded := wID != "" && excludedSet[wID]
		exclReason := ""
		if isExcluded {
			exclReason = "plate_excluded"
		}
		if q, ok := classifyDataTableToken(textValue(row, "status")); ok && q.Key == "excluded" {
			isExcluded = true
			if exclReason == "" {
				exclReason = "excluded"
			}
		}
		if pl != nil && wID != "" && docGraph != nil {
			if unit, ok := docGraph.UnitForWell(pl.ID, wID); ok && unit.Excluded {
				isExcluded = true
				if exclReason == "" {
					exclReason = "plate_excluded"
				}
			}
		}
		rowStr := ""
		colNum := 0
		if rr, cc, ok := wellRowColParsed(wID); ok {
			rowStr = rowLabel(rr)
			colNum = cc + 1
		}
		out = append(out, labio.DataTableRawRecord{
			Well:          wID,
			Row:           rowStr,
			Col:           colNum,
			Group:         grpName,
			SampleID:      sampleID,
			Role:          role,
			Concentration: conc,
			Metric:        colLabel,
			Value:         valPtr,
			RawValue:      rawStr,
			Unit:          colUnit,
			Excluded:      isExcluded,
			ExcludeReason: exclReason,
		})
	}
	return out
}

// columnLabelAlreadyHasUnit reports whether label already includes a parenthesized
// unit suffix such as "相对活力 (%)" or "温度（°C）" so headers never duplicate "(%) (%)".
func columnLabelAlreadyHasUnit(label, unit string) bool {
	l := strings.ToLower(strings.TrimSpace(label))
	u := strings.ToLower(strings.TrimSpace(unit))
	if l == "" || u == "" {
		return false
	}
	return strings.HasSuffix(l, "("+u+")") ||
		strings.HasSuffix(l, "（"+u+"）") ||
		strings.HasSuffix(l, "["+u+"]") ||
		strings.HasSuffix(l, " "+u)
}

// ExportDataTableRaw emits raw-data-only bytes in "csv", "xlsx", or "pzfx"
// format with zero in-app statistical fitting.
func (v *View) ExportDataTableRaw(moduleID string, pl *Plate, cols, authoredRows []map[string]any, valColKey, format string) ([]byte, string, error) {
	records := v.BuildDataTableRawRecords(moduleID, pl, cols, authoredRows, valColKey)
	title := moduleID
	if v.Doc != nil {
		if m := findModuleByID(v.Doc, moduleID); m != nil {
			if t := textValue(m.Data, "title"); t != "" {
				title = t
			}
		}
	}
	switch strings.ToLower(strings.TrimPrefix(strings.TrimSpace(format), ".")) {
	case "pzfx", "prism":
		b, err := labio.ExportDataTablePrismPZFX(title, records)
		return b, "pzfx", err
	case "xlsx", "excel":
		b, err := labio.ExportDataTableRawXLSX(title, records)
		return b, "xlsx", err
	case "csv", "":
		expName := firstNonEmpty(strings.TrimSpace(v.DocumentTitle), strings.TrimSpace(title))
		plateID := ""
		if pl != nil {
			plateID = strings.TrimSpace(pl.ID)
		}
		obs := make([]labio.TidyObservation, 0, len(records))
		for _, r := range records {
			raw := strings.TrimSpace(r.RawValue)
			var val float64
			missing := false
			status := "ok"
			if r.Value != nil {
				val = *r.Value
				if raw == "" {
					raw = strconv.FormatFloat(val, 'g', -1, 64)
				}
				if val == 0 {
					status = "zero"
				}
			} else if parsed, pErr := strconv.ParseFloat(raw, 64); pErr == nil {
				val = parsed
				if val == 0 {
					status = "zero"
				}
			} else if labio.IsOverflowValue(raw) {
				missing = true
				status = "overflow"
			} else {
				missing = true
				status = "missing"
			}
			var extra map[string]string
			if strings.TrimSpace(r.Concentration) != "" {
				extra = map[string]string{"concentration": strings.TrimSpace(r.Concentration)}
			}
			metric := strings.TrimSpace(r.Metric)
			if metric == "" {
				metric = "raw_value"
			}
			obs = append(obs, labio.TidyObservation{
				Experiment:    expName,
				TableID:       strings.TrimSpace(moduleID),
				PlateID:       plateID,
				SampleID:      strings.TrimSpace(r.SampleID),
				Well:          strings.ToUpper(strings.TrimSpace(r.Well)),
				Group:         strings.TrimSpace(r.Group),
				Role:          strings.TrimSpace(r.Role),
				Metric:        metric,
				Value:         val,
				ValueStatus:   status,
				Missing:       missing,
				RawValue:      raw,
				Unit:          strings.TrimSpace(r.Unit),
				DataKind:      "raw",
				Excluded:      r.Excluded,
				ExcludeReason: strings.TrimSpace(r.ExcludeReason),
				Extra:         extra,
			})
		}
		b, err := labio.ExportTidyCSV(obs, labio.TidyCSVOptions{IncludeUTF8BOM: true})
		return b, "csv", err
	default:
		return nil, "", fmt.Errorf("不支持的导出格式 %q（支持 pzfx / xlsx / csv）", format)
	}
}

func sanitizeExportFileStem(s string) string {
	var b strings.Builder
	prevUnderscore := false
	for _, r := range strings.TrimSpace(s) {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
			prevUnderscore = false
		} else if !prevUnderscore {
			b.WriteByte('_')
			prevUnderscore = true
		}
	}
	out := strings.Trim(b.String(), "_-")
	if out == "" {
		return "data_table"
	}
	return out
}

func (v *View) dataTableExportFilename(moduleID, ext string) string {
	base := moduleID
	if strings.TrimSpace(base) == "" {
		base = "data_table"
	}
	return sanitizeExportFileStem(base) + "_raw." + strings.TrimPrefix(strings.TrimSpace(ext), ".")
}

// saveDataTableRawExport builds raw-data-only bytes and persists them via
// OnSaveExportFile, ExportDir, or OnSavePlateExport, always updating a visible
// status message on the data_table view instead of discarding outputs.
func (v *View) saveDataTableRawExport(moduleID string, pl *Plate, cols, authoredRows []map[string]any, valColKey, format string) (string, error) {
	setStatus := func(msg string, isErr bool) {
		sBuf := v.ensureWidgetDraft("dt_export_status:"+moduleID, "")
		eBuf := v.ensureWidgetDraft("dt_export_is_err:"+moduleID, "")
		*sBuf = msg
		if isErr {
			*eBuf = "1"
		} else {
			*eBuf = ""
		}
		v.invalidate()
	}
	data, ext, err := v.ExportDataTableRaw(moduleID, pl, cols, authoredRows, valColKey, format)
	if err != nil {
		setStatus("导出失败："+err.Error(), true)
		return "", err
	}
	filename := v.dataTableExportFilename(moduleID, ext)
	var savedPath string
	switch {
	case v.OnSaveExportFile != nil:
		savedPath, err = v.OnSaveExportFile(filename, data)
		if err != nil {
			setStatus("导出失败："+err.Error(), true)
			return "", err
		}
		if strings.TrimSpace(savedPath) == "" {
			savedPath = filename
		}
	case strings.TrimSpace(v.ExportDir) != "":
		if mkErr := os.MkdirAll(v.ExportDir, 0o755); mkErr != nil {
			setStatus("导出失败："+mkErr.Error(), true)
			return "", mkErr
		}
		target := filepath.Join(v.ExportDir, filename)
		if wrErr := os.WriteFile(target, data, 0o644); wrErr != nil {
			setStatus("导出失败："+wrErr.Error(), true)
			return "", wrErr
		}
		savedPath = target
	case v.OnSavePlateExport != nil:
		if svErr := v.OnSavePlateExport(filename, ext, data); svErr != nil {
			setStatus("导出失败："+svErr.Error(), true)
			return "", svErr
		}
		savedPath = filename
	default:
		err = fmt.Errorf("未配置导出目录，请先设置 ExportDir 或使用「复制」选项")
		setStatus("导出失败："+err.Error(), true)
		return "", err
	}
	setStatus("已保存原始数据："+savedPath, false)
	return savedPath, nil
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

type xyCurveRefLine struct {
	Axis  string  // "x" or "y"
	Value float64
	Label string
}

type xyCurveEventLine struct {
	X     float64
	Label string
}

type xyCurveConfig struct {
	XCol     string
	YCols    []string
	GroupCol string
	XScale   string // "linear" | "log10"
	YScale   string // "linear" | "log10"
	Y2Label  string
	YAxes    map[string]string // colKey -> "y" | "y2"
	RefLines []xyCurveRefLine
	Events   []xyCurveEventLine
}

type xyCurvePoint struct {
	X        float64
	Y        float64
	PlotX    float64
	PlotY    float64
	RowIndex int
	Series   string
	YColKey  string
	YLabel   string
	YUnit    string
	Axis     string // "y" | "y2"
}

type xyCurveSeries struct {
	Name    string
	YColKey string
	YLabel  string
	YUnit   string
	Axis    string // "y" | "y2"
	Points  []xyCurvePoint
}

type xyCurveData struct {
	Config        xyCurveConfig
	XColKey       string
	XLabel        string
	XUnit         string
	YLabel        string
	YUnit         string
	HasY2         bool
	Y2Label       string
	Y2Unit        string
	Series        []xyCurveSeries
	AllXPositive  bool
	AllYPositive  bool
	TotalPoints   int
	SkippedNonPos int
	HasValidCurve bool
	NumericCols   []map[string]any
	TextCols      []map[string]any
	MinX, MaxX    float64
	MinY, MaxY    float64
	MinY2, MaxY2  float64
}

func xyIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func xyIsNumericCol(cm map[string]any, rows []map[string]any) bool {
	ck := textValue(cm, "key")
	if ck == "" {
		return false
	}
	vkind := strings.ToLower(strings.TrimSpace(textValue(cm, "value_kind")))
	switch vkind {
	case "number", "formula":
		return true
	case "text", "categorical", "string":
		return false
	}
	for _, r := range rows {
		if r == nil {
			continue
		}
		if f, ok := numericValue(r[ck]); ok && xyIsFinite(f) {
			return true
		}
	}
	return false
}

func parseXYCurveConfig(raw any) xyCurveConfig {
	cfg := xyCurveConfig{
		XScale: "linear",
		YScale: "linear",
	}
	m, _ := raw.(map[string]any)
	if m == nil {
		return cfg
	}
	cfg.XCol = textValue(m, "x_col")
	if ys := stringList(m, "y_cols"); len(ys) > 0 {
		cfg.YCols = ys
	} else if ysStr, ok := m["y_cols"].([]string); ok && len(ysStr) > 0 {
		cfg.YCols = append([]string(nil), ysStr...)
	}
	cfg.GroupCol = textValue(m, "group_col")
	cfg.Y2Label = textValue(m, "y2_label")
	if strings.EqualFold(textValue(m, "x_scale"), "log10") {
		cfg.XScale = "log10"
	}
	if strings.EqualFold(textValue(m, "y_scale"), "log10") {
		cfg.YScale = "log10"
	}
	// Optional per-series axis overrides: series: [{col: "do_pct", axis: "y2"}]
	var rawSeries []map[string]any
	if ms := mapSlice(m["series"]); len(ms) > 0 {
		rawSeries = ms
	} else if typed, ok := m["series"].([]map[string]any); ok {
		rawSeries = typed
	}
	for _, sm := range rawSeries {
		colKey := firstNonEmpty(textValue(sm, "col"), textValue(sm, "y_col"), textValue(sm, "key"))
		ax := strings.ToLower(strings.TrimSpace(textValue(sm, "axis")))
		if colKey != "" && ax == "y2" {
			if cfg.YAxes == nil {
				cfg.YAxes = map[string]string{}
			}
			cfg.YAxes[colKey] = "y2"
		}
	}
	var rawRefs []map[string]any
	if ms := mapSlice(m["ref_lines"]); len(ms) > 0 {
		rawRefs = ms
	} else if typed, ok := m["ref_lines"].([]map[string]any); ok {
		rawRefs = typed
	}
	for _, rm := range rawRefs {
		val, ok := numericValue(rm["value"])
		if !ok || !xyIsFinite(val) {
			continue
		}
		axis := strings.ToLower(strings.TrimSpace(textValue(rm, "axis")))
		if axis != "x" {
			axis = "y"
		}
		cfg.RefLines = append(cfg.RefLines, xyCurveRefLine{
			Axis:  axis,
			Value: val,
			Label: textValue(rm, "label"),
		})
	}
	// Optional vertical X-axis event lines: events: [{x: 4, label: "IPTG 诱导"}]
	var rawEvents []map[string]any
	if ms := mapSlice(m["events"]); len(ms) > 0 {
		rawEvents = ms
	} else if typed, ok := m["events"].([]map[string]any); ok {
		rawEvents = typed
	}
	for _, em := range rawEvents {
		xv, ok := numericValue(em["x"])
		if !ok || !xyIsFinite(xv) {
			continue
		}
		cfg.Events = append(cfg.Events, xyCurveEventLine{
			X:     xv,
			Label: textValue(em, "label"),
		})
	}
	return cfg
}

func xyRowValue(row map[string]any, col map[string]any, rowVars map[string]float64) (float64, bool) {
	if row == nil || col == nil {
		return 0, false
	}
	ck := textValue(col, "key")
	if f, ok := numericValue(row[ck]); ok && xyIsFinite(f) {
		return f, true
	}
	if strings.EqualFold(textValue(col, "value_kind"), "formula") {
		if expr := textValue(col, "formula"); expr != "" {
			if res, err := EvalFormula(expr, rowVars); err == nil && xyIsFinite(res) {
				return res, true
			}
		}
	}
	return 0, false
}

func extractXYCurveSeries(cols, rows []map[string]any, cfg xyCurveConfig) xyCurveData {
	if cfg.XScale != "log10" {
		cfg.XScale = "linear"
	}
	if cfg.YScale != "log10" {
		cfg.YScale = "linear"
	}
	out := xyCurveData{
		Config:       cfg,
		AllXPositive: true,
		AllYPositive: true,
	}
	colByKey := map[string]map[string]any{}
	for _, cm := range cols {
		ck := textValue(cm, "key")
		if ck == "" {
			continue
		}
		colByKey[ck] = cm
		if xyIsNumericCol(cm, rows) {
			out.NumericCols = append(out.NumericCols, cm)
		} else {
			out.TextCols = append(out.TextCols, cm)
		}
	}
	if len(out.NumericCols) == 0 {
		return out
	}

	// Resolve X column
	var xCol map[string]any
	if cfg.XCol != "" {
		if cm, ok := colByKey[cfg.XCol]; ok {
			xCol = cm
		}
	}
	if xCol == nil {
		xCol = out.NumericCols[0]
	}
	out.XColKey = textValue(xCol, "key")
	out.XLabel = firstNonEmpty(textValue(xCol, "label"), out.XColKey)
	out.XUnit = DisplayUnit(textValue(xCol, "unit"))
	cfg.XCol = out.XColKey

	// Resolve Y columns
	var yCols []map[string]any
	if len(cfg.YCols) > 0 {
		for _, yk := range cfg.YCols {
			if cm, ok := colByKey[yk]; ok {
				yCols = append(yCols, cm)
			}
		}
	}
	if len(yCols) == 0 {
		for _, cm := range out.NumericCols {
			if textValue(cm, "key") == out.XColKey {
				continue
			}
			yCols = append(yCols, cm)
			if len(yCols) >= 6 {
				break
			}
		}
	}
	if len(yCols) == 0 {
		out.Config = cfg
		return out
	}
	cfg.YCols = make([]string, 0, len(yCols))
	for _, yc := range yCols {
		cfg.YCols = append(cfg.YCols, textValue(yc, "key"))
	}

	// Pre-compute numeric row variable maps for formula columns
	rowVarsList := make([]map[string]float64, len(rows))
	for rIdx, r := range rows {
		if r == nil {
			continue
		}
		vars := map[string]float64{}
		for _, cm := range cols {
			if strings.EqualFold(textValue(cm, "value_kind"), "formula") {
				continue
			}
			ck := textValue(cm, "key")
			if f, ok := numericValue(r[ck]); ok && xyIsFinite(f) {
				vars[ck] = f
			}
		}
		rowVarsList[rIdx] = vars
	}

	// Resolve group column (explicit or auto-default when 1 Y column & grouping exists)
	groupColKey := ""
	if cfg.GroupCol != "" {
		if _, ok := colByKey[cfg.GroupCol]; ok {
			groupColKey = cfg.GroupCol
		}
	} else if len(yCols) == 1 && len(out.TextCols) > 0 {
		xCounts := map[float64]int{}
		validRows := 0
		for rIdx, r := range rows {
			xv, xok := xyRowValue(r, xCol, rowVarsList[rIdx])
			_, yok := xyRowValue(r, yCols[0], rowVarsList[rIdx])
			if xok && yok {
				xCounts[xv]++
				validRows++
			}
		}
		hasDupX := false
		for _, cnt := range xCounts {
			if cnt > 1 {
				hasDupX = true
				break
			}
		}
		for _, tc := range out.TextCols {
			tk := textValue(tc, "key")
			seen := map[string]bool{}
			nonEmptyCnt := 0
			for rIdx, r := range rows {
				if r == nil {
					continue
				}
				if _, xok := xyRowValue(r, xCol, rowVarsList[rIdx]); !xok {
					continue
				}
				if _, yok := xyRowValue(r, yCols[0], rowVarsList[rIdx]); !yok {
					continue
				}
				gv := formatAnyValue(r[tk])
				if gv != "" {
					seen[gv] = true
					nonEmptyCnt++
				}
			}
			if len(seen) >= 2 && (hasDupX || len(seen) < nonEmptyCnt) && len(seen) < validRows {
				groupColKey = tk
				break
			}
		}
	}
	cfg.GroupCol = groupColKey
	out.Config = cfg

	// Collect series & points
	seriesIdx := map[string]int{}
	axisForCol := func(yc map[string]any, yKey string) string {
		if cfg.YAxes != nil {
			if strings.EqualFold(cfg.YAxes[yKey], "y2") {
				return "y2"
			}
		}
		if strings.EqualFold(strings.TrimSpace(textValue(yc, "axis")), "y2") {
			return "y2"
		}
		return "y"
	}
	addPoint := func(seriesName, yKey, yLabel, yUnit, axis string, pt xyCurvePoint) {
		idx, ok := seriesIdx[seriesName]
		if !ok {
			idx = len(out.Series)
			seriesIdx[seriesName] = idx
			out.Series = append(out.Series, xyCurveSeries{
				Name:    seriesName,
				YColKey: yKey,
				YLabel:  yLabel,
				YUnit:   yUnit,
				Axis:    axis,
			})
		}
		pt.Axis = axis
		out.Series[idx].Points = append(out.Series[idx].Points, pt)
		out.TotalPoints++
	}

	seenAnyCandidate := false
	for rIdx, r := range rows {
		xv, xok := xyRowValue(r, xCol, rowVarsList[rIdx])
		if !xok {
			continue
		}
		for _, yc := range yCols {
			yKey := textValue(yc, "key")
			yLabel := firstNonEmpty(textValue(yc, "label"), yKey)
			yUnit := DisplayUnit(textValue(yc, "unit"))
			yAxis := axisForCol(yc, yKey)
			yv, yok := xyRowValue(r, yc, rowVarsList[rIdx])
			if !yok {
				continue
			}
			seenAnyCandidate = true
			if xv <= 0 {
				out.AllXPositive = false
			}
			if yv <= 0 {
				out.AllYPositive = false
			}
			if cfg.XScale == "log10" && xv <= 0 {
				out.SkippedNonPos++
				continue
			}
			if cfg.YScale == "log10" && yv <= 0 {
				out.SkippedNonPos++
				continue
			}
			px := xv
			if cfg.XScale == "log10" {
				px = math.Log10(xv)
			}
			py := yv
			if cfg.YScale == "log10" {
				py = math.Log10(yv)
			}
			if !xyIsFinite(px) || !xyIsFinite(py) {
				out.SkippedNonPos++
				continue
			}
			sName := yLabel
			if groupColKey != "" {
				gv := formatAnyValue(r[groupColKey])
				if gv == "" {
					gv = "未分组"
				}
				if len(yCols) == 1 {
					sName = gv
				} else {
					sName = gv + " · " + yLabel
				}
			}
			addPoint(sName, yKey, yLabel, yUnit, yAxis, xyCurvePoint{
				X:        xv,
				Y:        yv,
				PlotX:    px,
				PlotY:    py,
				RowIndex: rIdx,
				Series:   sName,
				YColKey:  yKey,
				YLabel:   yLabel,
				YUnit:    yUnit,
				Axis:     yAxis,
			})
		}
	}
	if !seenAnyCandidate {
		out.AllXPositive = true
		out.AllYPositive = true
	}

	// Sort points by PlotX ascending unless a series repeats X values (e.g. CV loop)
	for i := range out.Series {
		pts := out.Series[i].Points
		seenX := map[float64]bool{}
		hasDupX := false
		for _, pt := range pts {
			if seenX[pt.PlotX] {
				hasDupX = true
				break
			}
			seenX[pt.PlotX] = true
		}
		if !hasDupX {
			sort.SliceStable(pts, func(a, b int) bool {
				return pts[a].PlotX < pts[b].PlotX
			})
		}
		out.Series[i].Points = pts
	}

	// Partition primary Y1 vs secondary Y2 columns for labels & bounds
	var y1Cols, y2Cols []map[string]any
	for _, yc := range yCols {
		if axisForCol(yc, textValue(yc, "key")) == "y2" {
			y2Cols = append(y2Cols, yc)
		} else {
			y1Cols = append(y1Cols, yc)
		}
	}
	out.HasY2 = len(y2Cols) > 0
	if len(y1Cols) == 1 {
		out.YLabel = firstNonEmpty(textValue(y1Cols[0], "label"), textValue(y1Cols[0], "key"))
		out.YUnit = DisplayUnit(textValue(y1Cols[0], "unit"))
	} else if len(y1Cols) > 1 {
		sharedUnit := DisplayUnit(textValue(y1Cols[0], "unit"))
		for _, yc := range y1Cols[1:] {
			if DisplayUnit(textValue(yc, "unit")) != sharedUnit {
				sharedUnit = ""
				break
			}
		}
		out.YUnit = sharedUnit
	}
	if out.HasY2 {
		if strings.TrimSpace(cfg.Y2Label) != "" {
			out.Y2Label = strings.TrimSpace(cfg.Y2Label)
		} else if len(y2Cols) == 1 {
			out.Y2Label = firstNonEmpty(textValue(y2Cols[0], "label"), textValue(y2Cols[0], "key"))
		}
		sharedY2Unit := DisplayUnit(textValue(y2Cols[0], "unit"))
		for _, yc := range y2Cols[1:] {
			if DisplayUnit(textValue(yc, "unit")) != sharedY2Unit {
				sharedY2Unit = ""
				break
			}
		}
		out.Y2Unit = sharedY2Unit
	}

	out.HasValidCurve = out.TotalPoints >= 2
	if !out.HasValidCurve {
		return out
	}

	// Compute axis bounds across plotted points, ref_lines, and event lines
	firstX, firstY1, firstY2 := true, true, true
	includeX := func(px float64) {
		if firstX {
			out.MinX, out.MaxX = px, px
			firstX = false
			return
		}
		if px < out.MinX {
			out.MinX = px
		}
		if px > out.MaxX {
			out.MaxX = px
		}
	}
	includeY1 := func(py float64) {
		if firstY1 {
			out.MinY, out.MaxY = py, py
			firstY1 = false
			return
		}
		if py < out.MinY {
			out.MinY = py
		}
		if py > out.MaxY {
			out.MaxY = py
		}
	}
	includeY2 := func(py float64) {
		if firstY2 {
			out.MinY2, out.MaxY2 = py, py
			firstY2 = false
			return
		}
		if py < out.MinY2 {
			out.MinY2 = py
		}
		if py > out.MaxY2 {
			out.MaxY2 = py
		}
	}
	for _, s := range out.Series {
		for _, pt := range s.Points {
			includeX(pt.PlotX)
			if s.Axis == "y2" {
				includeY2(pt.PlotY)
			} else {
				includeY1(pt.PlotY)
			}
		}
	}
	for _, ev := range cfg.Events {
		vx := ev.X
		if cfg.XScale == "log10" {
			if vx <= 0 {
				continue
			}
			vx = math.Log10(vx)
		}
		includeX(vx)
	}
	for _, rl := range cfg.RefLines {
		if rl.Axis == "x" {
			vx := rl.Value
			if cfg.XScale == "log10" {
				if vx <= 0 {
					continue
				}
				vx = math.Log10(vx)
			}
			includeX(vx)
		} else {
			vy := rl.Value
			if cfg.YScale == "log10" {
				if vy <= 0 {
					continue
				}
				vy = math.Log10(vy)
			}
			includeY1(vy)
		}
	}
	if firstY1 && !firstY2 {
		out.MinY, out.MaxY = out.MinY2, out.MaxY2
	}

	padAxis := func(lo, hi float64, frac float64) (float64, float64) {
		span := hi - lo
		if span <= 0 {
			delta := math.Max(1, math.Abs(lo)*0.1)
			return lo - delta, hi + delta
		}
		return lo - span*frac, hi + span*frac
	}
	out.MinX, out.MaxX = padAxis(out.MinX, out.MaxX, 0.03)
	out.MinY, out.MaxY = padAxis(out.MinY, out.MaxY, 0.08)
	if out.HasY2 && !firstY2 {
		out.MinY2, out.MaxY2 = padAxis(out.MinY2, out.MaxY2, 0.08)
	}
	return out
}

func niceXYStep(rawStep float64) float64 {
	if rawStep <= 0 || !xyIsFinite(rawStep) {
		return 1
	}
	exp := math.Floor(math.Log10(rawStep))
	frac := rawStep / math.Pow(10, exp)
	var niceFrac float64
	switch {
	case frac <= 1.5:
		niceFrac = 1
	case frac <= 3.0:
		niceFrac = 2
	case frac <= 7.0:
		niceFrac = 5
	default:
		niceFrac = 10
	}
	return niceFrac * math.Pow(10, exp)
}

func niceXYTicks(minV, maxV float64, targetCount int, scale string) []float64 {
	if targetCount < 2 {
		targetCount = 4
	}
	span := maxV - minV
	if span <= 0 || !xyIsFinite(span) {
		return []float64{minV}
	}
	if scale == "log10" && span >= 1.5 {
		lo := math.Ceil(minV - 1e-9)
		hi := math.Floor(maxV + 1e-9)
		step := 1.0
		if hi-lo > float64(targetCount) {
			step = math.Ceil((hi - lo) / float64(targetCount))
		}
		var ticks []float64
		for v := lo; v <= hi+1e-9; v += step {
			ticks = append(ticks, v)
		}
		if len(ticks) >= 2 {
			return ticks
		}
	}
	step := niceXYStep(span / float64(targetCount))
	start := math.Ceil(minV/step-1e-9) * step
	var ticks []float64
	for v := start; v <= maxV+step*1e-6; v += step {
		if math.Abs(v) < step*1e-9 {
			v = 0
		}
		ticks = append(ticks, v)
		if len(ticks) >= 8 {
			break
		}
	}
	if len(ticks) < 2 {
		return []float64{minV, maxV}
	}
	return ticks
}

func formatXYValue(raw float64) string {
	if !xyIsFinite(raw) {
		return "—"
	}
	abs := math.Abs(raw)
	if abs == 0 {
		return "0"
	}
	if abs >= 10000 || abs < 0.001 {
		return strconv.FormatFloat(raw, 'g', 3, 64)
	}
	return formatNumber(round4(raw))
}

func formatXYTick(plotVal float64, scale string) string {
	if scale == "log10" {
		return formatXYValue(math.Pow(10, plotVal))
	}
	return formatXYValue(plotVal)
}

func xyCurveSeriesColor(tok theme.Tokens, dark bool, seriesCount, idx int) style.Color {
	if seriesCount <= 1 {
		return tok.Accent
	}
	pal := theme.CategoricalPalette(dark)
	if len(pal) == 0 {
		return tok.Accent
	}
	return pal[idx%len(pal)]
}

func (v *View) renderDataTableXYCurve(tok theme.Tokens, dark bool, moduleID string, cols, rows []map[string]any, rawCfg any) {
	baseCfg := parseXYCurveConfig(rawCfg)
	initData := extractXYCurveSeries(cols, rows, baseCfg)

	xColDraft := v.ensureWidgetDraft("dt_xy_x:"+moduleID, initData.XColKey)
	xScaleDraft := v.ensureWidgetDraft("dt_xy_xs:"+moduleID, baseCfg.XScale)
	yScaleDraft := v.ensureWidgetDraft("dt_xy_ys:"+moduleID, baseCfg.YScale)
	hoverDraft := v.ensureWidgetDraft("dt_xy_hov:"+moduleID, "")

	effCfg := baseCfg
	if *xColDraft != "" {
		effCfg.XCol = *xColDraft
	}
	if *xScaleDraft == "log10" || *xScaleDraft == "linear" {
		effCfg.XScale = *xScaleDraft
	}
	if *yScaleDraft == "log10" || *yScaleDraft == "linear" {
		effCfg.YScale = *yScaleDraft
	}

	curve := extractXYCurveSeries(cols, rows, effCfg)

	renderScaleToggle := func(axisKey, prefix string, active string, canLog bool, onPick func(string)) {
		ui.Row().Key("dt-xy-scale:"+moduleID+":"+axisKey).Style(
			style.Align(style.Center),
			style.Padding(0),
			style.Gap(float32(tok.Spacing4)),
		).Children(func() {
			ui.Text(prefix).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.TextMuted),
				style.SingleLine(true),
			)
			for _, sc := range []struct {
				ID    string
				Label string
			}{
				{ID: "linear", Label: "lin"},
				{ID: "log10", Label: "log10"},
			} {
				sc := sc
				isAct := active == sc.ID
				disabled := sc.ID == "log10" && !canLog && !isAct
				bg := style.Transparent
				fg := tok.TextMuted
				fw := style.Medium
				if isAct {
					bg = tok.Elevated
					fg = tok.Text
					fw = style.Semibold
				}
				attrs := []style.Attr{
					style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					style.Radius(float32(tok.PillRadius)),
					style.Background(bg),
					style.Align(style.Center),
					style.Justify(style.Center),
				}
				if disabled {
					attrs = append(attrs, style.Opacity(0.45), style.Cursor(style.CursorDefault))
				} else {
					attrs = append(attrs, style.Cursor(style.CursorPointer), style.Hover(style.Background(tok.GhostHover)))
				}
				pill := ui.ButtonBase().Key("dt-xy-sc:"+moduleID+":"+axisKey+":"+sc.ID).Label(prefix + " " + sc.Label).Style(attrs...)
				pill.Children(func() {
					ui.Text(sc.Label).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.FontWeight(fw),
						style.TextColor(fg),
						style.SingleLine(true),
					)
				})
				if disabled {
					components.Tooltip(pill, "存在 ≤ 0 数值，无法启用 log10")
				} else {
					pill.OnClick(func() {
						if active != sc.ID && onPick != nil {
							onPick(sc.ID)
						}
					})
				}
			}
		})
	}

	ui.Column().Key("dt-xy-root:"+moduleID).Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		// Compact top toolbar: X selector, lin/log10 scale toggles, skipped hint
		ui.Row().Style(
			style.Width(style.Fill),
			style.Wrap(true),
			style.Align(style.Center),
			style.Gap(float32(tok.Spacing12)),
		).Children(func() {
			if len(curve.NumericCols) > 1 {
				opts := make([]string, 0, len(curve.NumericCols))
				lblToKey := map[string]string{}
				curLbl := curve.XLabel
				for _, nc := range curve.NumericCols {
					k := textValue(nc, "key")
					l := firstNonEmpty(textValue(nc, "label"), k)
					if _, dup := lblToKey[l]; dup {
						l = l + " (" + k + ")"
					}
					lblToKey[l] = k
					opts = append(opts, l)
					if k == curve.XColKey {
						curLbl = l
					}
				}
				xSelBuf := v.ensureWidgetDraft("dt_xy_xlbl:"+moduleID, curLbl)
				*xSelBuf = curLbl
				xSelSig := stringSignalFromPtr(v, "dt_xy_xlbl:"+moduleID, xSelBuf)
				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text("X:").Style(
						style.FontSize(float32(tok.TextMeta)),
						style.FontWeight(style.Medium),
						style.TextColor(tok.TextMuted),
						style.SingleLine(true),
					)
					components.SelectString(xSelSig, opts, "X 轴列")
				})
				ui.Watch(xSelSig.Get, func(picked, _ string) {
					if nextKey, ok := lblToKey[picked]; ok && nextKey != *xColDraft {
						*xColDraft = nextKey
						*hoverDraft = ""
						v.invalidate()
					}
				})
			} else if curve.XLabel != "" {
				xHdr := "X: " + curve.XLabel
				if curve.XUnit != "" {
					xHdr += " (" + curve.XUnit + ")"
				}
				ui.Text(xHdr).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.FontWeight(style.Medium),
					style.TextColor(tok.TextMuted),
					style.SingleLine(true),
				)
			}

			renderScaleToggle("x", "X", curve.Config.XScale, curve.AllXPositive, func(sc string) {
				*xScaleDraft = sc
				*hoverDraft = ""
				v.invalidate()
			})
			renderScaleToggle("y", "Y", curve.Config.YScale, curve.AllYPositive, func(sc string) {
				*yScaleDraft = sc
				*hoverDraft = ""
				v.invalidate()
			})

			ui.Spacer()
			if curve.SkippedNonPos > 0 {
				ui.Text(fmt.Sprintf("已忽略 %d 个 ≤ 0 点", curve.SkippedNonPos)).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.TextMuted),
					style.FontFeatures("tnum"),
					style.SingleLine(true),
				)
			}
		})

		// Honest empty state when fewer than 2 valid numeric points exist
		if !curve.HasValidCurve {
			ui.Box().Key("dt-xy-empty:"+moduleID).Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing24)),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(tok.Elevated),
				style.Align(style.Center),
				style.Justify(style.Center),
			).Children(func() {
				ui.Text("录入至少 2 行有效数值后自动呈现 XY 曲线").Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.TextMuted),
				)
			})
			return
		}

		// Clean horizontal series legend
		if len(curve.Series) > 0 {
			ui.Row().Key("dt-xy-legend:"+moduleID).Style(
				style.Width(style.Fill),
				style.Wrap(true),
				style.Align(style.Center),
				style.Gap(float32(tok.Spacing12)),
			).Children(func() {
				for sIdx, ser := range curve.Series {
					dotCol := xyCurveSeriesColor(tok, dark, len(curve.Series), sIdx)
					lbl := ser.Name
					if ser.YUnit != "" && len(curve.Series) > 1 && curve.YUnit == "" {
						lbl += " (" + ser.YUnit + ")"
					}
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Box().Style(
							style.Width(float32(tok.Spacing8)),
							style.Height(float32(tok.Spacing8)),
							style.Radius(float32(tok.PillRadius)),
							style.Background(dotCol),
							style.NoShrink(true),
						)
						ui.Text(lbl).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.TextColor(tok.TextMuted),
							style.SingleLine(true),
						)
					})
				}
			})
		}

		// Recessed vector XY curve canvas
		padL := float32(56)
		padR := float32(18)
		if curve.HasY2 {
			padR = float32(56)
		}
		padT := float32(18)
		if len(curve.Config.Events) > 0 {
			padT = float32(28)
		}
		padB := float32(34)
		canvas := ui.Box().Key("dt-xy-canvas:"+moduleID).Style(
			style.Width(style.Fill),
			style.Height(float32(tok.Spacing48)*5),
			style.Radius(float32(tok.ControlRadius)),
			style.Background(tok.Elevated),
		)

		mapPointAxis := func(r ui.Rect, px, py float64, axis string) (float32, float32) {
			pw := r.W - padL - padR
			ph := r.H - padT - padB
			xSpan := curve.MaxX - curve.MinX
			if xSpan <= 0 {
				xSpan = 1
			}
			yMin, yMax := curve.MinY, curve.MaxY
			if axis == "y2" && curve.HasY2 {
				yMin, yMax = curve.MinY2, curve.MaxY2
			}
			ySpan := yMax - yMin
			if ySpan <= 0 {
				ySpan = 1
			}
			sx := r.X + padL + float32((px-curve.MinX)/xSpan)*pw
			sy := r.Y + padT + ph - float32((py-yMin)/ySpan)*ph
			return sx, sy
		}
		mapPoint := func(r ui.Rect, px, py float64) (float32, float32) {
			return mapPointAxis(r, px, py, "y")
		}

		canvas.OnHover(func(in bool) {
			if !in && *hoverDraft != "" {
				*hoverDraft = ""
				canvas.Repaint()
			}
		})
		canvas.OnPointerMove(func(mx, my float32) {
			b := canvas.LayoutBounds()
			if b.W <= padL+padR || b.H <= padT+padB {
				return
			}
			localRect := ui.Rect{X: 0, Y: 0, W: b.W, H: b.H}
			bestKey := ""
			bestDist2 := float32(24 * 24)
			for sIdx, ser := range curve.Series {
				for pIdx, pt := range ser.Points {
					sx, sy := mapPointAxis(localRect, pt.PlotX, pt.PlotY, ser.Axis)
					dx := mx - sx
					dy := my - sy
					d2 := dx*dx + dy*dy
					if d2 <= bestDist2 {
						bestDist2 = d2
						bestKey = fmt.Sprintf("%d:%d", sIdx, pIdx)
					}
				}
			}
			if bestKey != *hoverDraft {
				*hoverDraft = bestKey
				canvas.Repaint()
			}
		})

		canvas.Draw(func(p *ui.Painter, r ui.Rect) {
			pw := r.W - padL - padR
			ph := r.H - padT - padB
			if pw <= 16 || ph <= 16 {
				return
			}
			originX := r.X + padL
			originY := r.Y + padT
			fontPx := float32(tok.TextMeta)
			tickStyle := style.Of(style.FontSize(fontPx), style.FontFeatures("tnum"))

			xTicks := niceXYTicks(curve.MinX, curve.MaxX, 5, curve.Config.XScale)
			yTicks := niceXYTicks(curve.MinY, curve.MaxY, 4, curve.Config.YScale)

			// Subtle hairline gridlines & tabular tick labels
			for _, yt := range yTicks {
				_, sy := mapPoint(r, curve.MinX, yt)
				if sy < originY-1 || sy > originY+ph+1 {
					continue
				}
				p.Line(originX, sy, originX+pw, sy, 1, tok.HairlineDivider)
				lbl := formatXYTick(yt, curve.Config.YScale)
				lay := p.ShapeText(lbl, tickStyle, padL-float32(tok.Spacing8))
				p.Text(lay, originX-lay.Width-float32(tok.Spacing8), sy-lay.Height*0.5, tok.TextMuted)
			}
			if curve.HasY2 {
				y2Ticks := niceXYTicks(curve.MinY2, curve.MaxY2, 4, curve.Config.YScale)
				for _, yt2 := range y2Ticks {
					_, sy := mapPointAxis(r, curve.MinX, yt2, "y2")
					if sy < originY-1 || sy > originY+ph+1 {
						continue
					}
					lbl := formatXYTick(yt2, curve.Config.YScale)
					lay := p.ShapeText(lbl, tickStyle, padR-float32(tok.Spacing8))
					p.Text(lay, originX+pw+float32(tok.Spacing8), sy-lay.Height*0.5, tok.TextMuted)
				}
			}
			for _, xt := range xTicks {
				sx, _ := mapPoint(r, xt, curve.MinY)
				if sx < originX-1 || sx > originX+pw+1 {
					continue
				}
				p.Line(sx, originY, sx, originY+ph, 1, tok.HairlineDivider)
				lbl := formatXYTick(xt, curve.Config.XScale)
				lay := p.ShapeText(lbl, tickStyle, 72)
				lx := sx - lay.Width*0.5
				if lx < originX {
					lx = originX
				}
				if lx+lay.Width > originX+pw {
					lx = originX + pw - lay.Width
				}
				p.Text(lay, lx, originY+ph+float32(tok.Spacing4), tok.TextMuted)
			}

			// Axis spines
			p.Line(originX, originY, originX, originY+ph, 1, tok.Border)
			p.Line(originX, originY+ph, originX+pw, originY+ph, 1, tok.Border)
			if curve.HasY2 {
				p.Line(originX+pw, originY, originX+pw, originY+ph, 1, tok.Border)
			}

			// Compact axis unit labels
			if curve.YUnit != "" || curve.YLabel != "" {
				yMeta := curve.YUnit
				if yMeta == "" {
					yMeta = curve.YLabel
				} else if curve.YLabel != "" {
					yMeta = curve.YLabel + " (" + curve.YUnit + ")"
				}
				lay := p.ShapeText(yMeta, tickStyle, pw*0.5)
				p.Text(lay, originX+float32(tok.Spacing4), r.Y+float32(tok.Spacing4)*0.5, tok.TextMuted)
			}
			if curve.HasY2 && (curve.Y2Unit != "" || curve.Y2Label != "") {
				y2Meta := curve.Y2Label
				if curve.Y2Unit != "" && !strings.Contains(y2Meta, curve.Y2Unit) {
					if y2Meta != "" {
						y2Meta += " (" + curve.Y2Unit + ")"
					} else {
						y2Meta = curve.Y2Unit
					}
				}
				lay := p.ShapeText(y2Meta, tickStyle, pw*0.5)
				p.Text(lay, originX+pw-lay.Width-float32(tok.Spacing4), r.Y+float32(tok.Spacing4)*0.5, tok.TextMuted)
			}
			if curve.XLabel != "" || curve.XUnit != "" {
				xMeta := curve.XLabel
				if curve.XUnit != "" {
					if xMeta != "" {
						xMeta += " (" + curve.XUnit + ")"
					} else {
						xMeta = curve.XUnit
					}
				}
				lay := p.ShapeText(xMeta, tickStyle, pw*0.7)
				p.Text(lay, originX+pw-lay.Width, originY+ph+lay.Height+float32(tok.Spacing4), tok.TextMuted)
			}

			// Optional X-axis vertical event lines with top pill label (e.g. "IPTG 诱导")
			for _, ev := range curve.Config.Events {
				vx := ev.X
				if curve.Config.XScale == "log10" {
					if vx <= 0 {
						continue
					}
					vx = math.Log10(vx)
				}
				sx, _ := mapPoint(r, vx, curve.MinY)
				if sx < originX || sx > originX+pw {
					continue
				}
				var dp ui.Path
				dp.MoveTo(sx, originY).LineTo(sx, originY+ph).Dash(0, 4, 3)
				p.StrokePath(&dp, 1, tok.BorderStrong)
				if strings.TrimSpace(ev.Label) != "" {
					lay := p.ShapeText(ev.Label, tickStyle, 140)
					pillW := lay.Width + float32(tok.Spacing12)
					pillH := lay.Height + float32(tok.Spacing4)
					bx := sx - pillW*0.5
					if bx < originX {
						bx = originX
					}
					if bx+pillW > originX+pw {
						bx = originX + pw - pillW
					}
					by := originY - pillH - float32(tok.Spacing4)*0.5
					if by < r.Y+1 {
						by = originY + float32(tok.Spacing4)
					}
					pillRect := ui.Rect{X: bx, Y: by, W: pillW, H: pillH}
					p.Fill(pillRect, tok.Surface, float32(tok.PillRadius))
					p.Border(pillRect, tok.BorderSubtle, 1, float32(tok.PillRadius))
					p.Text(lay, pillRect.X+float32(tok.Spacing8)*0.75, pillRect.Y+float32(tok.Spacing4)*0.5, tok.Text)
				}
			}

			// Optional dashed reference lines
			for _, rl := range curve.Config.RefLines {
				var dp ui.Path
				if rl.Axis == "x" {
					vx := rl.Value
					if curve.Config.XScale == "log10" {
						if vx <= 0 {
							continue
						}
						vx = math.Log10(vx)
					}
					sx, _ := mapPoint(r, vx, curve.MinY)
					if sx < originX || sx > originX+pw {
						continue
					}
					dp.MoveTo(sx, originY).LineTo(sx, originY+ph).Dash(0, 4, 4)
					p.StrokePath(&dp, 1, tok.TextMuted)
					if rl.Label != "" {
						lay := p.ShapeText(rl.Label, tickStyle, 120)
						bx := sx + float32(tok.Spacing4)
						if bx+lay.Width+float32(tok.Spacing8) > originX+pw {
							bx = sx - lay.Width - float32(tok.Spacing12)
						}
						badgeRect := ui.Rect{X: bx, Y: originY + float32(tok.Spacing4), W: lay.Width + float32(tok.Spacing8), H: lay.Height + float32(tok.Spacing4)}
						p.Fill(badgeRect, tok.Surface, float32(tok.ControlRadius))
						p.Border(badgeRect, tok.BorderSubtle, 1, float32(tok.ControlRadius))
						p.Text(lay, badgeRect.X+float32(tok.Spacing4), badgeRect.Y+float32(tok.Spacing4)*0.5, tok.TextMuted)
					}
				} else {
					vy := rl.Value
					if curve.Config.YScale == "log10" {
						if vy <= 0 {
							continue
						}
						vy = math.Log10(vy)
					}
					_, sy := mapPoint(r, curve.MinX, vy)
					if sy < originY || sy > originY+ph {
						continue
					}
					dp.MoveTo(originX, sy).LineTo(originX+pw, sy).Dash(0, 4, 4)
					p.StrokePath(&dp, 1, tok.TextMuted)
					if rl.Label != "" {
						lay := p.ShapeText(rl.Label, tickStyle, 120)
						by := sy - lay.Height - float32(tok.Spacing8)
						if by < originY {
							by = sy + float32(tok.Spacing4)
						}
						badgeRect := ui.Rect{X: originX + float32(tok.Spacing4), Y: by, W: lay.Width + float32(tok.Spacing8), H: lay.Height + float32(tok.Spacing4)}
						p.Fill(badgeRect, tok.Surface, float32(tok.ControlRadius))
						p.Border(badgeRect, tok.BorderSubtle, 1, float32(tok.ControlRadius))
						p.Text(lay, badgeRect.X+float32(tok.Spacing4), badgeRect.Y+float32(tok.Spacing4)*0.5, tok.TextMuted)
					}
				}
			}

			// Multi-series polylines + circular markers clipped cleanly to plot box
			plotRect := ui.Rect{X: originX - 4, Y: originY - 4, W: pw + 8, H: ph + 8}
			p.Clip(plotRect, 0, func() {
				for sIdx, ser := range curve.Series {
					col := xyCurveSeriesColor(tok, dark, len(curve.Series), sIdx)
					if len(ser.Points) >= 2 {
						coords := make([][2]float32, len(ser.Points))
						for i, pt := range ser.Points {
							sx, sy := mapPointAxis(r, pt.PlotX, pt.PlotY, ser.Axis)
							coords[i] = [2]float32{sx, sy}
						}
						p.StrokePolyline(coords, 1.75, col)
					}
					for _, pt := range ser.Points {
						sx, sy := mapPointAxis(r, pt.PlotX, pt.PlotY, ser.Axis)
						drawCircleFilled(p, sx, sy, 3.5, col)
					}
				}
			})

			// Interactive hover crosshair + highlighted outer ring + readout chip
			if *hoverDraft != "" {
				parts := strings.SplitN(*hoverDraft, ":", 2)
				if len(parts) == 2 {
					sIdx, err1 := strconv.Atoi(parts[0])
					pIdx, err2 := strconv.Atoi(parts[1])
					if err1 == nil && err2 == nil && sIdx >= 0 && sIdx < len(curve.Series) && pIdx >= 0 && pIdx < len(curve.Series[sIdx].Points) {
						ser := curve.Series[sIdx]
						pt := ser.Points[pIdx]
						col := xyCurveSeriesColor(tok, dark, len(curve.Series), sIdx)
						sx, sy := mapPointAxis(r, pt.PlotX, pt.PlotY, ser.Axis)

						// Hairline crosshair
						p.Line(sx, originY, sx, originY+ph, 1, tok.Border)
						p.Line(originX, sy, originX+pw, sy, 1, tok.Border)

						// Highlighted point ring
						drawCircleFilled(p, sx, sy, 5.5, tok.Surface)
						drawCircleStroked(p, sx, sy, 6.0, 2.0, col)
						drawCircleFilled(p, sx, sy, 3.5, col)

						// Crisp readout chip
						xStr := formatXYValue(pt.X)
						if curve.XUnit != "" {
							xStr += " " + curve.XUnit
						}
						yStr := formatXYValue(pt.Y)
						if pt.YUnit != "" {
							yStr += " " + pt.YUnit
						}
						axisTag := ""
						if ser.Axis == "y2" {
							axisTag = " (Y2)"
						}
						readout := fmt.Sprintf("%s%s · X = %s, Y = %s", pt.Series, axisTag, xStr, yStr)
						lay := p.ShapeText(readout, tickStyle, pw-float32(tok.Spacing16))
						chipW := lay.Width + float32(tok.Spacing16)
						chipH := lay.Height + float32(tok.Spacing8)
						chipX := originX + pw - chipW - float32(tok.Spacing4)
						if sx > originX+pw*0.65 && sy < originY+ph*0.4 {
							chipX = originX + float32(tok.Spacing4)
						}
						chipRect := ui.Rect{X: chipX, Y: originY + float32(tok.Spacing4), W: chipW, H: chipH}
						p.Fill(chipRect, tok.Surface, float32(tok.ControlRadius))
						p.Border(chipRect, tok.BorderSubtle, 1, float32(tok.ControlRadius))
						p.Text(lay, chipRect.X+float32(tok.Spacing8), chipRect.Y+float32(tok.Spacing4), tok.Text)
					}
				}
			}
		})
	})
}

// computeDataTableUniqueDuplicates scans columns marked with `unique: true` and returns
// dupMap[colKey][rowIdx] = firstRowIdx for every colliding non-empty cell (case-insensitive trimmed).
func computeDataTableUniqueDuplicates(cols, rows []map[string]any) map[string]map[int]int {
	var dupMap map[string]map[int]int
	for _, cm := range cols {
		if u, _ := cm["unique"].(bool); !u {
			continue
		}
		ckey := textValue(cm, "key")
		if ckey == "" {
			continue
		}
		seen := map[string]int{}
		for rIdx, r := range rows {
			if r == nil || r[ckey] == nil {
				continue
			}
			norm := strings.ToLower(strings.TrimSpace(formatAnyValue(r[ckey])))
			if norm == "" {
				continue
			}
			if firstIdx, exists := seen[norm]; exists {
				if dupMap == nil {
					dupMap = map[string]map[int]int{}
				}
				if dupMap[ckey] == nil {
					dupMap[ckey] = map[int]int{}
				}
				dupMap[ckey][rIdx] = firstIdx
				// Also mark the first colliding row so both sides display the conflict indicator.
				if _, already := dupMap[ckey][firstIdx]; !already {
					dupMap[ckey][firstIdx] = rIdx
				}
			} else {
				seen[norm] = rIdx
			}
		}
	}
	return dupMap
}

func lookupUniqueDuplicate(dupMap map[string]map[int]int, colKey string, rowIdx int) (int, bool) {
	if dupMap == nil {
		return 0, false
	}
	colDups := dupMap[colKey]
	if colDups == nil {
		return 0, false
	}
	firstRow, ok := colDups[rowIdx]
	return firstRow, ok
}

// fillDownCellValue returns the formatted value from row rIdx-1 for the same column (Ctrl+D fill-down).
func fillDownCellValue(rows []map[string]any, rowIdx int, colKey string) (string, bool) {
	if rowIdx <= 0 || rowIdx-1 >= len(rows) || colKey == "" {
		return "", false
	}
	prev := rows[rowIdx-1]
	if prev == nil || prev[colKey] == nil {
		return "", true
	}
	return formatAnyValue(prev[colKey]), true
}

// formatFormulaErrorReason translates formula evaluation errors into concise Chinese tooltips.
func formatFormulaErrorReason(err error) string {
	if err == nil {
		return ""
	}
	msg := strings.TrimSpace(err.Error())
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(msg, "除数不能为 0"), strings.Contains(msg, "分母不能为 0"), strings.Contains(low, "division by zero"), strings.Contains(low, "divide by zero"):
		return "公式错误：除数为 0"
	case strings.Contains(low, "missing variable"):
		name := msg
		if i := strings.Index(msg, `"`); i >= 0 {
			if j := strings.Index(msg[i+1:], `"`); j >= 0 {
				name = msg[i+1 : i+1+j]
			}
		}
		return "公式错误：未知列名 " + name
	case strings.Contains(low, "cannot be empty"):
		return "公式错误：公式为空"
	case strings.Contains(msg, "缺少"), strings.Contains(msg, "多余"), strings.Contains(msg, "无法识别"), strings.Contains(msg, "未完成"), strings.Contains(msg, "未完整"), strings.Contains(msg, "数字格式无效"):
		return "公式错误：语法错误（" + msg + "）"
	case strings.HasPrefix(msg, "公式错误"):
		return msg
	default:
		return "公式错误：" + msg
	}
}

func renderFormulaErrorCell(tok theme.Tokens, err error) {
	reason := formatFormulaErrorReason(err)
	errBox := ui.Row().Style(
		style.Align(style.Center),
		style.Gap(float32(tok.Spacing4)),
	)
	errBox.Children(func() {
		ui.Text("—").Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
		ui.Text("⚠").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
	})
	if reason != "" {
		components.Tooltip(errBox, reason)
	}
}

const ngULToNMFormulaExpr = "(conc * 1000000) / (660 * bp)"

// defaultNgULToNMFormula returns the NGS/molecular ng/µL → nM formula bound to matching columns when present.
func defaultNgULToNMFormula(cols []map[string]any) string {
	concKey := "conc"
	bpKey := "bp"
	for _, cm := range cols {
		k := textValue(cm, "key")
		lk := strings.ToLower(k)
		if concKey == "conc" && (strings.Contains(lk, "conc") || strings.Contains(lk, "ng")) {
			concKey = k
		}
		if bpKey == "bp" && (strings.Contains(lk, "bp") || strings.Contains(lk, "len") || strings.Contains(lk, "size")) {
			bpKey = k
		}
	}
	return fmt.Sprintf("(%s * 1000000) / (660 * %s)", concKey, bpKey)
}

// EvalNgULToNM converts dsDNA mass concentration (ng/µL) and fragment length (bp) to nM.
func EvalNgULToNM(concNgUL, lengthBP float64) (float64, error) {
	return EvalFormula(ngULToNMFormulaExpr, map[string]float64{
		"conc": concNgUL,
		"bp":   lengthBP,
	})
}
