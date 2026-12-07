package asterdoc

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"

	"asterlab-mygo-prototype/internal/theme"
	plateui "asterlab-mygo-prototype/internal/uikit/plate"
)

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
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		vw, _ := c.Size()
		compactCards := v.MobileCompact || (vw > 0 && vw < 520)
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(rows) == 0 {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
					if indN > 0 && techR > 0 {
						nLabel = fmt.Sprintf("n=%d × %d 复孔", int(indN), int(techR))
					} else if indN > 0 {
						nLabel = fmt.Sprintf("n=%d", int(indN))
					} else if techR > 0 {
						nLabel = fmt.Sprintf("%d 复孔", int(techR))
					}
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Key("gt-mob-row:"+moduleID+":"+gid).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Elevated), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(plateui.GroupColorIndexed(gid, idxMap, dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Size(float32(tok.Spacing8), float32(tok.Spacing8)).
							Style(style.Radius(float32(tok.ControlRadius)), style.NoShrink(true), style.Background(plateui.GroupColorIndexed(gid, idxMap, dark)))
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(strings.Join(metaParts, " · ")).
								Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
						})
						if editable {
							if components.IconButton(lucide.Trash(), "删除组别", components.IconButtonCompact).Clicked() {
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
					{ID: "rep", Title: "样本量", Width: float32(tok.Spacing48) * 1.9, Align: style.End},
				}
				if editable {
					cols = append(cols, ui.TableColumn{ID: "act", Title: "", Width: float32(tok.Spacing32), Fixed: true})
				}
				components.Table(nil, cols, func() {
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
						components.TableRow(idx, gname, false, func(col int) {
							switch col {
							case 0:
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
									// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(plateui.GroupColorIndexed(gid, idxMap, dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Box().Size(float32(tok.Spacing8), float32(tok.Spacing8)).
										Style(style.Radius(float32(tok.ControlRadius)), style.NoShrink(true), style.Background(plateui.GroupColorIndexed(gid, idxMap, dark)))
									// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(gname).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
								})
							case 1:
								if role != "" {
									groupRoleBadge(role)
								} else {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text("—").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								}
							case 2:
								// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(firstNonEmpty(cond, "—")).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
							case 3:
								nLabel := "—"
								if indN > 0 && techR > 0 {
									nLabel = fmt.Sprintf("n=%d × %d 复孔", int(indN), int(techR))
								} else if indN > 0 {
									nLabel = fmt.Sprintf("n=%d", int(indN))
								} else if techR > 0 {
									nLabel = fmt.Sprintf("%d 复孔", int(techR))
								}
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(nLabel).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
							case 4:
								delBtn := components.IconButton(lucide.Trash(), "删除组别", components.IconButtonCompact)
								components.Tooltip(delBtn, "删除该分组")
								if delBtn.Clicked() {
									next := removeSliceIndex(rows, idx)
									v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
								}
							}
						})
					}
				})
			}

			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
					sel := components.Select(newRole)
					StyleSelectQuiet(tok, sel)
					sel.Trigger.Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(groupRoleLabel(*newRole)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
					})
					sel.Popup(func(panel ui.Element) {
						for _, opt := range []string{"control", "treatment", "comparator", "reference"} {
							opt := opt
							sel.Item(opt).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(groupRoleLabel(opt)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
							})
						}
					})
				}
				if compactCards {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Padding(float32(tok.Spacing4), 0, 0, 0)).Children(func() {
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
							ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
								components.TextBox(newName, components.TextBoxOptions{}).Placeholder("新组别名称")
							})
							rolePicker()
						})
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
							ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
								components.TextBox(newCond, components.TextBoxOptions{}).Placeholder("处理/浓度条件")
							})
							// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Width(float32(tok.Spacing48)*1.1), style.NoShrink(true)).Children(func() {
								components.TextBox(newN, components.TextBoxOptions{}).Placeholder("n")
							})
							// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Width(float32(tok.Spacing48)*1.2), style.NoShrink(true)).Children(func() {
								components.TextBox(newTechR, components.TextBoxOptions{}).Placeholder("复孔")
							})
							if components.Button("+ 添加", components.ButtonGhost).Clicked() {
								submitGroup()
							}
						})
					})
				} else {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8)), style.Padding(float32(tok.Spacing8), 0, 0, 0), style.Align(style.Center)).Children(func() {
						// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 2.0) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*2.0)).Children(func() {
							components.TextBox(newName, components.TextBoxOptions{}).Placeholder("新组别名称")
						})
						rolePicker()
						// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 2.0) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*2.0)).Children(func() {
							components.TextBox(newCond, components.TextBoxOptions{}).Placeholder("处理/浓度条件")
						})
						// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.25) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(float32(tok.Spacing48)*1.25), style.NoShrink(true)).Children(func() {
							components.TextBox(newN, components.TextBoxOptions{}).Placeholder("独立 n")
						})
						// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.55) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(float32(tok.Spacing48)*1.55), style.NoShrink(true)).Children(func() {
							components.TextBox(newTechR, components.TextBoxOptions{}).Placeholder("技术复孔")
						})
						if components.Button("+ 添加组", components.ButtonGhost).Clicked() {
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
	tok theme.Tokens, dark bool, moduleID, title string,
	rows []map[string]any, factorCols []string, idxMap map[string]int, editable bool,
) {
	c := ui.Current()
	renderUnifiedModuleShell(v, lucide.Table2(), moduleID, title, fmt.Sprintf("%d 组", len(rows)), editable, nil, func() {
		compact := v.MobileCompact || v.inPairedRow
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		if vw, _ := c.Size(); vw > 0 && vw < 520 {
			compact = true
		}
		hasFactors := len(factorCols) > 0
		hasTechRep := groupTableHasTechRepeats(rows)
		matrixMode := hasFactors && !compact && len(factorCols) <= 5
		touchMode := compact || v.MobileCompact || isMobileAsterdocViewport(v)

		// Helper closures shared across matrix, compact, and legacy layouts.
		renderNameField := func(idx int, gid, gname string) {
			if editable {
				nBuf := v.ensureWidgetDraft(fmt.Sprintf("gt_name:%s:%d:%s", moduleID, idx, gid), gname)
				tb := BorderlessTextInput(tok, nBuf, float32(tok.TextBody), false, "组别名称").Style(style.FontWeight(style.Bold))
				// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
				if tb.Submitted() || (!tb.Focused() && strings.TrimSpace(*nBuf) != gname && strings.TrimSpace(*nBuf) != "") {
					next := cloneRowsSlice(rows)
					if idx < len(next) {
						next[idx]["name"] = strings.TrimSpace(*nBuf)
						v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
					}
				}
			} else {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(gname).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
			}
		}

		renderRoleField := func(idx int, gid, role string) {
			if editable {
				rVal := firstNonEmpty(role, "treatment")
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				sel := components.Select(c.Key(fmt.Sprintf("gt-role:%s:%d:%s", moduleID, idx, gid)), &rVal)
				StyleSelectQuiet(tok, sel)
				sel.Trigger.Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(groupRoleLabel(rVal)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
				})
				sel.Popup(func(panel ui.Element) {
					for _, opt := range []string{"control", "treatment", "comparator", "reference", "vehicle", "positive_control", "blank"} {
						opt := opt
						sel.Item(opt).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(groupRoleLabel(opt)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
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
				groupRoleBadge(role)
			} else {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("—").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			}
		}

		renderCondField := func(idx int, gid, cond string, rowHover bool) {
			if editable {
				cBuf := v.ensureWidgetDraft(fmt.Sprintf("gt_c:%s:%d:%s", moduleID, idx, gid), cond)
				cPh := "—"
				if rowHover || touchMode || cond != "" {
					cPh = "处理条件"
				}
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				tb := BorderlessTextInput(tok, cBuf, float32(tok.TextMeta), false, cPh).Style(style.TextColor(tok.TextMuted))
				// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
				if tb.Submitted() || (!tb.Focused() && strings.TrimSpace(*cBuf) != strings.TrimSpace(cond)) {
					next := cloneRowsSlice(rows)
					if idx < len(next) {
						next[idx]["condition"] = strings.TrimSpace(*cBuf)
						v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
					}
				}
			} else {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(firstNonEmpty(cond, "—")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
			}
		}

		renderIntField := func(idx int, gid, draftSuffix, fieldKey, initStr, ph string, width float32, rowHover bool) {
			if editable {
				buf := v.ensureWidgetDraft(fmt.Sprintf("gt_%s:%s:%d:%s", draftSuffix, moduleID, idx, gid), initStr)
				dispPh := "—"
				if rowHover || touchMode || initStr != "" {
					dispPh = ph
				}
				ui.Box().Style(style.Width(width), style.NoShrink(true)).Children(func() {
					tb := BorderlessTextInput(tok, buf, float32(tok.TextMeta), false, dispPh).Style(style.FontFeatures("tnum"))
					// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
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
				ui.Box().Style(style.Width(width), style.NoShrink(true)).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(firstNonEmpty(initStr, "—")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true))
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
			// TODO(mygo 1.0): .Width(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			delWrap := ui.Box().Key(fmt.Sprintf("gt-del:%s:%d:%s", moduleID, idx, gid)).Style(style.Width(float32(tok.Spacing24)), style.NoShrink(true))
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
			delWrap.Style(ui.LiveOpacity(delWrap.AnimateTo("gtdel", delOp, theme.MotionMicroFade))).Children(func() {
				if components.IconButton(lucide.X(), "删除组别", components.IconButtonCompact).Clicked() {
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

		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
			if len(rows) == 0 {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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

				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if matrixMode && len(coreIndices) > 0 {
					// Desktop Factor Matrix Header
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Padding(0, float32(tok.Spacing4), float32(tok.Spacing4)*0.5, float32(tok.Spacing4)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .Width(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(float32(tok.Spacing8)), style.NoShrink(true))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 1.8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("组别").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Grow(2), style.MinWidth(float32(tok.Spacing48)*1.8))
						for _, f := range factorCols {
							// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(f).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
							})
						}
						// TODO(mygo 1.0): .Width(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(float32(tok.Spacing48)), style.NoShrink(true)).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("n").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
						})
						if hasTechRep {
							// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.05) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Width(float32(tok.Spacing48)*1.05), style.NoShrink(true)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("复孔").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
							})
						}
						if editable {
							// TODO(mygo 1.0): .Width(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Width(float32(tok.Spacing24)), style.NoShrink(true))
						}
					})

					for _, idx := range coreIndices {
						idx := idx
						rm := rows[idx]
						gid, gname, role, _, indStr, repStr, _, _ := rowMeta(idx, rm)
						fm, _ := rm["factors"].(map[string]any)
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						row := ui.Row().Key(fmt.Sprintf("ugt-mrow:%s:%d:%s", moduleID, idx, gid)).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Align(style.Center), style.Gap(float32(tok.Spacing8)))
						if touchMode {
							// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
							row.MinHeight(float32(tok.Spacing32) + float32(tok.Spacing8))
						}
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						rowHover := row.Hovered()
						if rowHover {
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							row.Background(tok.Text.Alpha(0.03))
						}
						row.Children(func() {
							dotColor := plateui.GroupColorIndexed(gid, idxMap, dark)
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(dotColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Size(float32(tok.Spacing8), float32(tok.Spacing8)).
								Style(style.Radius(float32(tok.ControlRadius)), style.NoShrink(true), style.Background(dotColor))
							// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 1.8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*1.8), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
									renderNameField(idx, gid, gname)
								})
								if role == "control" || role == "vehicle" {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
								// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								cell := ui.Row().Key(fmt.Sprintf("ugt-fcell:%s:%d:%s:%s", moduleID, idx, gid, f)).
									Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)), style.Justify(style.Center), style.Align(style.Center))
								cell.Children(func() {
									if editable && (state == "present" || state == "absent") {
										// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										btn := ui.ButtonBase().Key(fmt.Sprintf("ugt-ftog:%s:%d:%s:%s", moduleID, idx, gid, f)).
											Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius))).
											Label(fmt.Sprintf("%s %s", gname, f))
										// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
										if btn.Hovered() {
											// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
											btn.Background(tok.Elevated)
										}
										btn.Children(func() {
											if state == "present" {
												// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .Background(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Box().Size(float32(tok.Spacing8), float32(tok.Spacing8)).
													Style(style.Radius(float32(tok.PillRadius)), style.Background(tok.Accent))
											} else {
												// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .TextColor(tok.TextMuted.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
											}
										})
									} else {
										switch state {
										case "present":
											// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Background(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Box().Size(float32(tok.Spacing8), float32(tok.Spacing8)).
												Style(style.Radius(float32(tok.PillRadius)), style.Background(tok.Accent))
										case "value":
											// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Border(tok.Border.Alpha(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Row().Style(style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border.Alpha(0.75)), style.Align(style.Center)).Children(func() {
												// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Text(disp).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true))
											})
										default:
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.TextMuted.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text("—").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted.Alpha(0.55)), style.SingleLine(true))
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
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						row := ui.Row().Key(fmt.Sprintf("ugt-crow:%s:%d:%s", moduleID, idx, gid)).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Align(style.Center), style.Gap(float32(tok.Spacing8)))
						if touchMode {
							// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
							row.MinHeight(float32(tok.Spacing32) + float32(tok.Spacing8))
						}
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						rowHover := row.Hovered()
						if rowHover {
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							row.Background(tok.Text.Alpha(0.03))
						}
						row.Children(func() {
							dotColor := plateui.GroupColorIndexed(gid, idxMap, dark)
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(dotColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Size(float32(tok.Spacing8), float32(tok.Spacing8)).
								Style(style.Radius(float32(tok.ControlRadius)), style.NoShrink(true), style.Background(dotColor))
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
									ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
										renderNameField(idx, gid, gname)
									})
									if role == "control" || role == "vehicle" {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(groupRoleLabel(role)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.NoShrink(true), style.SingleLine(true))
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
										// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
											if indStr != "" || rowHover || touchMode {
												// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Text("n=").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
											}
											renderIntField(idx, gid, "n", "independent_n", indStr, "n", float32(tok.Spacing24)+float32(tok.Spacing4), rowHover)
										})
									} else {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(nBadge).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.NoShrink(true), style.SingleLine(true))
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
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing4))).Children(func() {
									if len(activeChips) == 0 {
										fallback := firstNonEmpty(cond, "基准 / 无添加")
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(fallback).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
									} else {
										for _, chip := range activeChips {
											// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Border(tok.Border.Alpha(0.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Row().Style(style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border.Alpha(0.7))).Children(func() {
												// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Text(chip).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true))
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
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), 0)).Children(func() {
						// TODO(mygo 1.0): .Background(tok.Border.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border.Alpha(0.55)))
					})
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Padding(0, float32(tok.Spacing4)), style.Align(style.Center)).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Textf("质控与校准（%d）", len(qcIndices)).
							Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
					})
					for _, idx := range qcIndices {
						idx := idx
						rm := rows[idx]
						gid, gname, role, cond, indStr, _, indN, _ := rowMeta(idx, rm)
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						row := ui.Row().Key(fmt.Sprintf("ugt-qrow:%s:%d:%s", moduleID, idx, gid)).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Align(style.Center), style.Gap(float32(tok.Spacing8)))
						if touchMode {
							// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
							row.MinHeight(float32(tok.Spacing32) + float32(tok.Spacing8))
						}
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						rowHover := row.Hovered()
						if rowHover {
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							row.Background(tok.Text.Alpha(0.03))
						}
						row.Children(func() {
							dotColor := plateui.GroupColorIndexed(gid, idxMap, dark)
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(dotColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Size(float32(tok.Spacing8), float32(tok.Spacing8)).
								Style(style.Radius(float32(tok.ControlRadius)), style.NoShrink(true), style.Background(dotColor))
							// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
							if compact {
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
									// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
										ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
											renderNameField(idx, gid, gname)
										})
										ui.Box().Style(style.NoShrink(true)).Children(func() {
											renderRoleField(idx, gid, role)
										})
										if indN > 0 || editable {
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Textf("n=%s", firstNonEmpty(indStr, "—")).
												Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.NoShrink(true))
										}
									})
									if cond != "" || rowHover {
										ui.Box().Style(style.Width(style.Fill)).Children(func() {
											renderCondField(idx, gid, cond, rowHover)
										})
									}
								})
							} else {
								// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 1.6) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*1.6)).Children(func() {
									renderNameField(idx, gid, gname)
								})
								// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(style.Width(float32(tok.Spacing48)*1.8), style.NoShrink(true)).Children(func() {
									renderRoleField(idx, gid, role)
								})
								// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 1.6) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*1.6)).Children(func() {
									renderCondField(idx, gid, cond, rowHover)
								})
								if indN > 0 || editable {
									renderIntField(idx, gid, "n", "independent_n", indStr, "n", float32(tok.Spacing48), rowHover)
								} else {
									// TODO(mygo 1.0): .Width(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Box().Style(style.Width(float32(tok.Spacing48)), style.NoShrink(true))
								}
							}
							renderDeleteBtn(idx, gid, rowHover)
						})
					}
				}
			} else {
				// Legacy condition-only group_table (auto-hides empty 复孔 column)
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if !compact {
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Padding(0, float32(tok.Spacing4), float32(tok.Spacing4)*0.5, float32(tok.Spacing4)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .Width(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(float32(tok.Spacing8)), style.NoShrink(true))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 1.6) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("组别").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Grow(2), style.MinWidth(float32(tok.Spacing48)*1.6))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("角色").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Width(float32(tok.Spacing48)*1.8), style.NoShrink(true))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 1.6) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("处理条件").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Grow(2), style.MinWidth(float32(tok.Spacing48)*1.6))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 0.95) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("n").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Width(float32(tok.Spacing48)*0.95), style.NoShrink(true))
						if hasTechRep {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.05) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("复孔").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Width(float32(tok.Spacing48)*1.05), style.NoShrink(true))
						}
						if editable {
							// TODO(mygo 1.0): .Width(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Width(float32(tok.Spacing24)), style.NoShrink(true))
						}
					})
				}

				for idx, rm := range rows {
					idx, rm := idx, rm
					gid, gname, role, cond, indStr, repStr, indN, techR := rowMeta(idx, rm)
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					row := ui.Row().Key(fmt.Sprintf("ugt-row:%s:%d:%s", moduleID, idx, gid)).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Align(style.Center), style.Gap(float32(tok.Spacing8)))
					if touchMode {
						// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
						row.MinHeight(float32(tok.Spacing32) + float32(tok.Spacing8))
					}
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					rowHover := row.Hovered()
					if rowHover {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						row.Background(tok.Text.Alpha(0.03))
					}
					row.Children(func() {
						dotColor := plateui.GroupColorIndexed(gid, idxMap, dark)
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(dotColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Size(float32(tok.Spacing8), float32(tok.Spacing8)).
							Style(style.Radius(float32(tok.ControlRadius)), style.NoShrink(true), style.Background(dotColor))
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if compact {
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
									ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
										renderNameField(idx, gid, gname)
									})
									ui.Box().Style(style.NoShrink(true)).Children(func() {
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
										// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
											if indStr != "" || rowHover || touchMode {
												// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Text("n=").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
											}
											renderIntField(idx, gid, "n", "independent_n", indStr, "n", float32(tok.Spacing24)+float32(tok.Spacing4), rowHover)
										})
									} else {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(nBadge).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.NoShrink(true), style.SingleLine(true))
									}
								})
								if cond != "" || rowHover || (editable && touchMode) {
									ui.Box().Style(style.Width(style.Fill)).Children(func() {
										renderCondField(idx, gid, cond, rowHover)
									})
								}
							})
						} else {
							// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 1.6) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*1.6)).Children(func() {
								renderNameField(idx, gid, gname)
							})
							// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Width(float32(tok.Spacing48)*1.8), style.NoShrink(true)).Children(func() {
								renderRoleField(idx, gid, role)
							})
							// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 1.6) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*1.6)).Children(func() {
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
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.Start), style.Padding(float32(tok.Spacing4)*0.5, 0, 0, 0)).Children(func() {
					if components.Button("+ 添加组", components.ButtonGhost).Clicked() {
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

func groupRoleBadge(role string) {
	switch role {
	case "treatment":
		components.Badge(groupRoleLabel(role), components.BadgeOptions{Tone: components.BadgeAccent})
	default:
		components.Badge(groupRoleLabel(role))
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
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
			components.Table(nil, pCols, func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for idx, rm := range rows {
					idx, rm := idx, rm
					key := firstNonEmpty(textValue(rm, "key"), fmt.Sprintf("p-%d", idx))
					label := firstNonEmpty(textValue(rm, "label"), key)
					unit := textValue(rm, "unit")
					note := textValue(rm, "note")
					valStr := formatAnyValue(rm["value"])
					recActual, hasRA := rm["record_actual"].(bool)
					allowActual := !hasRA || recActual

					components.TableRow(idx, label, false, func(col int) {
						switch col {
						case 0:
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(label).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
								if note != "" {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(note).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								}
							})
						case 1:
							plannedDisplay := valStr
							if unit != "" {
								plannedDisplay += " " + unit
							}
							// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
									// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)), style.Align(style.Center)).Children(func() {
										ui.Box().Style(style.Width(style.Fill)).Children(func() {
											components.TextBox(buf, components.TextBoxOptions{}).Placeholder(firstNonEmpty(unit, "实测值"))
										})
										if components.Button("记录", components.ButtonSecondary).Clicked() && strings.TrimSpace(*buf) != "" {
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
									components.Badge("实测 "+disp, components.BadgeOptions{Tone: components.BadgeSuccess})
								} else {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text("—").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								}
							} else if editableDesign {
								delBtn := components.IconButton(lucide.Trash(), "删除参数", components.IconButtonCompact)
								components.Tooltip(delBtn, "删除此参数项")
								if delBtn.Clicked() {
									next := removeSliceIndex(rows, idx)
									v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
								}
							}
						}
					})
				}
			})

			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if editableDesign {
				newLabel := v.ensureWidgetDraft("pt:"+moduleID+":label", "")
				newVal := v.ensureWidgetDraft("pt:"+moduleID+":val", "")
				newUnit := v.ensureWidgetDraft("pt:"+moduleID+":unit", "")
				if isMobileAsterdocViewport(v) {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Padding(float32(tok.Spacing8), 0, 0, 0)).Children(func() {
						components.TextBox(newLabel, components.TextBoxOptions{}).Placeholder("新参数名（如 OD600）").FillWidth()
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
							ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
								components.TextBox(newVal, components.TextBoxOptions{}).Placeholder("计划值").FillWidth()
							})
							// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Width(float32(tok.Spacing48) * 1.5)).Children(func() {
								components.TextBox(newUnit, components.TextBoxOptions{}).Placeholder("单位").FillWidth()
							})
							if components.Button("添加参数", components.ButtonSecondary).Shrink(0).Clicked() &&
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
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Padding(float32(tok.Spacing8), 0, 0, 0), style.Align(style.Center)).Children(func() {
						ui.Box().Style(style.Width(style.Fill)).Children(func() {
							components.TextBox(newLabel, components.TextBoxOptions{}).Placeholder("新参数名（如 OD600）")
						})
						// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(float32(tok.Spacing48) * 2)).Children(func() {
							components.TextBox(newVal, components.TextBoxOptions{}).Placeholder("计划值")
						})
						// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(float32(tok.Spacing48) * 1.5)).Children(func() {
							components.TextBox(newUnit, components.TextBoxOptions{}).Placeholder("单位")
						})
						if components.Button("添加参数", components.ButtonSecondary).Clicked() &&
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

func (v *View) renderUnifiedParamTable(tok theme.Tokens, moduleID, title string, rows []map[string]any, editableDesign bool) {
	// Compact Instrument Spec Grid: muted labels on top, tight bold value+unit below,
	// with click-to-edit inline tiles and full-width rows for long optical/instrument specs.
	c := ui.Current()
	renderUnifiedModuleShell(v, lucide.SlidersHorizontal(), moduleID, title, fmt.Sprintf("%d 项", len(rows)), editableDesign, nil, func() {
		editingKeyPtr := v.ensureWidgetDraft("pt_editing:"+moduleID, "")
		touchMode := v.MobileCompact || isMobileAsterdocViewport(v)
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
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

			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			tile := ui.Column().Key(fmt.Sprintf("live-pt:%s:%d:%s", moduleID, idx, key)).
				Style(style.Grow(1), style.MinWidth(0), style.Padding(float32(tok.Spacing8), float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(style.Transparent), style.Gap(float32(tok.Spacing4)))
			if isEditingTile {
				// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				tile.Background(tok.Surface).Border(1, tok.Accent.Alpha(0.45)).
					Padding(float32(tok.Spacing8), float32(tok.Spacing8))
			}
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			tileHover := tile.Hovered()
			if tileHover && !isEditingTile {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				tile.Background(tok.GhostHover)
			}

			tile.Children(func() {
				// Top row: muted label + optional pantry + hover/active actions
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
					if locText != "" {
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						locBtn := ui.ButtonBase().Style(style.Padding(0, float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg), style.NoShrink(true))
						locBtn.Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(locText).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent), style.SingleLine(true))
						})
						// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
						if locBtn.Clicked() && v.OnLocatePantryCode != nil {
							v.OnLocatePantryCode(pantryCode)
						}
					}
					if !*devOpenPtr && !v.ReadOnly && (tileHover || touchMode || v.Mode == ModeProtocol) {
						if components.Button("记偏离", components.ButtonGhost).Clicked() {
							*devOpenPtr = true
						}
					}
					if editableDesign && len(rows) > 1 && (tileHover || isEditingTile || touchMode) {
						if components.IconButton(lucide.X(), "删除参数", components.IconButtonCompact).Clicked() {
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
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
						lblBuf := v.ensureWidgetDraft(fmt.Sprintf("pt_lbl:%s:%d:%s", moduleID, idx, key), label)
						ti := BorderlessTextInput(tok, lblBuf, float32(tok.TextMeta), false, "参数名")
						// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
						if ti.Submitted() || (!ti.Focused() && strings.TrimSpace(*lblBuf) != label && strings.TrimSpace(*lblBuf) != "") {
							next := cloneRowsSlice(rows)
							if idx < len(next) {
								next[idx]["label"] = strings.TrimSpace(*lblBuf)
								v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
							}
						}
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							valBuf := v.ensureWidgetDraft(fmt.Sprintf("pt_v:%s:%d:%s", moduleID, idx, key), valStr)
							ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
								tb := BorderlessTextInput(tok, valBuf, float32(tok.TextData), true, "设定值").Style(style.FontFeatures("tnum"))
								// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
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
							// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.25) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Width(float32(tok.Spacing48)*1.25), style.NoShrink(true)).Children(func() {
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								tb := BorderlessTextInput(tok, unitBuf, float32(tok.TextMeta), false, "单位").Style(style.TextColor(tok.TextMuted))
								if !tb.Focused() && *unitBuf != dispUnit {
									*unitBuf = dispUnit
								}
								// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
								if tb.Submitted() || (!tb.Focused() && strings.TrimSpace(*unitBuf) != dispUnit) {
									next := cloneRowsSlice(rows)
									if idx < len(next) {
										next[idx]["unit"] = normalizeUnitSymbol(strings.TrimSpace(*unitBuf))
										v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
									}
								}
							})
							if components.IconButton(lucide.Check(), "完成编辑", components.IconButtonCompact).Clicked() {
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
						valBtn := ui.ButtonBase().Key(fmt.Sprintf("pt-val-btn:%s:%d:%s", moduleID, idx, key)).
							Style(style.Width(style.Fill), style.Align(style.Start)).Label(label + " " + disp)
						valBtn.Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(disp).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
						})
						// TODO(mygo 1.0): this handler changes *editingKeyPtr, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						valBtn.OnClick(func() {
							*editingKeyPtr = key
						})
					} else {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(disp).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
					}
				}

				// Deviation row (shown only when opened or already recorded)
				if *devOpenPtr {
					actBuf := v.ensureWidgetDraft(fmt.Sprintf("pt_act:%s:%d:%s", moduleID, idx, key), actualStr)
					if !v.ReadOnly {
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.WarningBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Key("pt-dev-box:"+moduleID+":"+key).Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4)), style.Padding(0, float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.WarningBg)).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.WarningText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("实测").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.WarningText), style.NoShrink(true))
							ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
								tb := BorderlessTextInput(tok, actBuf, float32(tok.TextMeta), false, "偏离值").Style(style.FontFeatures("tnum"))
								// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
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
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.WarningBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Padding(0, float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.WarningBg)).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.WarningText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("实测 "+actualStr+" "+DisplayUnit(unit)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.WarningText), style.FontFeatures("tnum"), style.SingleLine(true))
						})
					}
				}
			})
		}

		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
			for i := 0; i < len(shortIdxs); i += colsPerRow {
				if i > 0 {
					// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
				}
				end := i + colsPerRow
				if end > len(shortIdxs) {
					end = len(shortIdxs)
				}
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
					// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Key(fmt.Sprintf("live-pt-long:%s:%d:%s", moduleID, idx, key)).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing4)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 1.8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(float32(tok.Spacing48)*1.8))
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if isEditing {
						valBuf := v.ensureWidgetDraft(fmt.Sprintf("pt_v:%s:%d:%s", moduleID, idx, key), valStr)
						ui.Box().Style(style.Grow(2), style.MinWidth(0)).Children(func() {
							tb := BorderlessTextInput(tok, valBuf, float32(tok.TextData), true, "设定值").Style(style.FontFeatures("tnum"))
							// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
							if tb.Submitted() || (!tb.Focused() && strings.TrimSpace(*valBuf) != valStr) {
								next := cloneRowsSlice(rows)
								if idx < len(next) {
									next[idx]["value"] = strings.TrimSpace(*valBuf)
									v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
								}
							}
						})
						if components.IconButton(lucide.Check(), "完成编辑", components.IconButtonCompact).Clicked() {
							*editingKeyPtr = ""
						}
					} else if editableDesign {
						valBtn := ui.ButtonBase().Key(fmt.Sprintf("pt-lval-btn:%s:%d:%s", moduleID, idx, key)).
							Style(style.NoShrink(true)).Label(disp)
						valBtn.Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(disp).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
						})
						valBtn.OnClick(func() {
							*editingKeyPtr = key
						})
					} else {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(disp).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
					}
				})
			}

			if editableDesign {
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.Start)).Children(func() {
					if components.Button("+ 添加参数", components.ButtonGhost).Clicked() {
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

func (v *View) renderUnifiedDataTable(tok theme.Tokens, dark bool, data map[string]any, editableDesign bool) {
	c := ui.Current()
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
	renderUnifiedModuleShell(v, lucide.TableProperties(), moduleID, title, dtMeta, editableDesign, func() {
		if hasGeom && *layoutDraft == "matrix" && len(numericCols) > 1 {
			for _, ncm := range numericCols {
				nKey := textValue(ncm, "key")
				nLbl := firstNonEmpty(textValue(ncm, "label"), nKey)
				vBtn := components.ButtonOutline
				if *valColDraft == nKey {
					vBtn = components.ButtonSecondary
				}
				if components.Button(nLbl, vBtn).Clicked() {
					*valColDraft = nKey
				}
			}
		}
		if !v.ReadOnly || v.OnExportTidyCSV != nil {
			moreBtn := components.IconButton(lucide.Ellipsis(), "表格选项与数据源绑定", components.IconButtonCompact)
			components.MenuButton(moreBtn, func(m *components.Menu) {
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
						// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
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
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
			if hasGeom && *layoutDraft == "matrix" && *valColDraft != "" {
				v.renderDataTableMatrix(tok, dark, moduleID, pl, geom, cols, authoredRows, *valColDraft, !v.ReadOnly)
				return
			}

			// Column headers (whisper hairline band + Popover for column config)
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Text.Alpha(0.03)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Text.Alpha(0.03)), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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

					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					colAnchor := ui.ButtonBase().Key(fmt.Sprintf("dt-col:%s:%d:%s", moduleID, cIdx, ckey)).
						Style(style.Grow(1), style.MinWidth(0), style.Padding(float32(tok.Spacing4), float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)))
					colAnchor.Children(func() {
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(hdrText).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
						})
					})
					popKey := moduleID + ":" + ckey
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					if editableDesign && colAnchor.Clicked() {
						if v.openColPopover == popKey {
							v.openColPopover = ""
						} else {
							v.openColPopover = popKey
						}
					}
					popOpen := editableDesign && v.openColPopover == popKey
					// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
					components.Popover(c.Key("col-pop:"+popKey), colAnchor, &popOpen, func(panel ui.Element) {
						panel.Width(float32(tok.Spacing48) * 5.5).Padding(float32(tok.Spacing12)).Gap(float32(tok.Spacing8)).Children(func() {
							lblBuf := v.ensureWidgetDraft("col_lbl:"+popKey, clbl)
							kindBuf := v.ensureWidgetDraft("col_kind:"+popKey, vkind)
							unitBuf := v.ensureWidgetDraft("col_unit:"+popKey, cunit)
							formBuf := v.ensureWidgetDraft("col_f:"+popKey, cformula)

							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("列设置").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
							components.TextBox(lblBuf, components.TextBoxOptions{}).Placeholder("列名")
							kSel := components.Select(kindBuf)
							kSel.Trigger.Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(valueKindLabel(*kindBuf)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
							})
							kSel.Popup(func(p ui.Element) {
								for _, opt := range []string{"number", "text", "categorical", "formula"} {
									opt := opt
									kSel.Item(opt).Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(valueKindLabel(opt)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
									})
								}
							})
							components.TextBox(unitBuf, components.TextBoxOptions{}).Placeholder("单位（如 OD450、uL）")
							if *kindBuf == "formula" {
								components.TextBox(formBuf, components.TextBoxOptions{}).Placeholder("列公式，如 (c1+c2)/2")
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing4))).Children(func() {
									for _, other := range cols {
										okKey := textValue(other, "key")
										if okKey == "" || okKey == ckey || textValue(other, "value_kind") == "formula" {
											continue
										}
										okLbl := firstNonEmpty(textValue(other, "label"), okKey)
										if components.Button(okLbl, components.ButtonGhost).Clicked() {
											if strings.TrimSpace(*formBuf) == "" {
												*formBuf = okKey
											} else {
												*formBuf = strings.TrimSpace(*formBuf) + " + " + okKey
											}
										}
									}
								})
							}
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
								if components.Button("应用", components.ButtonPrimary).Clicked() {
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
								if len(cols) > 1 && components.Button("删除列", components.ButtonGhost).Clicked() {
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
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 1.2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
				rowElem := ui.Row().Key(fmt.Sprintf("live-dt-row:%s:%d", moduleID, rIdx)).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4)*1.2, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).
					Transition(theme.AccordionTransition())
				if isMobileAsterdocViewport(v) {
					// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
					rowElem.MinHeight(float32(tok.Spacing32) + float32(tok.Spacing8))
				}
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if rowElem.Hovered() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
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

						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
							if vkind == "formula" {
								res, err := EvalFormula(textValue(cm, "formula"), rowVars)
								if err != nil {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
											// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											sciBtn := ui.ButtonBase().Key("sci-cell:"+cellKey).Style(style.Width(style.Fill), style.Justify(style.Start), style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius))).Label("编辑数值 " + *buf)
											// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
											if sciBtn.Hovered() {
												// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
												sciBtn.Background(tok.Text.Alpha(0.04))
											}
											sciBtn.Children(func() {
												renderSciNumber(tok, numVal, "", float32(tok.TextData), tok.Text, false)
											})
											// TODO(mygo 1.0): this handler changes v.FocusedTableCell, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
											sciBtn.OnClick(func() {
												v.FocusedTableCell = cellKey
											})
											goto rangeCheck
										}
									}
								}
								{
									tb := BorderlessTextInput(tok, buf, float32(tok.TextData), false, "—").Style(style.FontFeatures("tnum"))
									tb.FocusBind(&v.FocusedTableCell, cellKey)
									tb.OnPaste(func(text string) bool {
										if !strings.ContainsAny(text, "\t\n\r") {
											return false
										}
										v.applyClipboardToDataTableAt(moduleID, cols, len(authoredRows), rIdx, cIdx, text)
										v.flushTableCellsToSource(moduleID, cols, authoredRows)
										return true
									})
									// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
									if tb.Submitted() || (!tb.Focused() && strings.TrimSpace(*buf) != strings.TrimSpace(initStr)) {
										syncRowEdit(rIdx, ckey, *buf)
									}
								}
							} else {
								if vkind == "number" && strings.TrimSpace(*buf) != "" {
									if numVal, parseErr := strconv.ParseFloat(strings.TrimSpace(*buf), 64); parseErr == nil {
										renderSciNumber(tok, numVal, "", float32(tok.TextData), tok.Text, false)
										goto rangeCheck
									}
								}
								// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(firstNonEmpty(*buf, "—")).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
							}
						rangeCheck:
							if vkind == "number" && strings.TrimSpace(*buf) != "" {
								if numVal, err := strconv.ParseFloat(strings.TrimSpace(*buf), 64); err == nil {
									if (hasMin && numVal < minV) || (hasMax && numVal > maxV) {
										components.Badge(rangeWarningText(hasMin, minV, hasMax, maxV, cunit), components.BadgeOptions{Tone: components.BadgeWarning})
									}
								}
							}
						})
					}
				})
				if !v.ReadOnly {
					asterContextMenu(rowElem, func(m *asterMenu) {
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

			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !v.ReadOnly && editableDesign {
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.Start)).Children(func() {
					if components.Button("+ 添加行", components.ButtonGhost).Clicked() {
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
	moduleCardFrame(v, lucide.Table2(), title, badge, nil, func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if interactiveRun || hasGeom || (!v.ReadOnly && v.OnImportPlateMatrixFile != nil) || v.OnExportTidyCSV != nil {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					if hasGeom {
						rowVar := map[bool]components.ButtonVariant{true: components.ButtonSecondary, false: components.ButtonOutline}[*layoutDraft != "matrix"]
						matVar := map[bool]components.ButtonVariant{true: components.ButtonSecondary, false: components.ButtonOutline}[*layoutDraft == "matrix"]
						if components.Button("列表", rowVar).Clicked() && *layoutDraft != "rows" {
							*layoutDraft = "rows"
							if editableDesign {
								v.emitAnyModuleEdit(moduleID, map[string]any{"layout": "rows"})
							}
						}
						if components.Button("孔板矩阵", matVar).Clicked() && *layoutDraft != "matrix" {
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
								if components.Button(nLbl, cv).Clicked() {
									*valColDraft = nKey
								}
							}
						}
					}
					if interactiveRun {
						if hasGeom && *layoutDraft == "matrix" {
							iconButton(lucide.Grid3x3(), "粘贴整板矩阵", components.ButtonOutline).OnClick(func() {
								// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
								clip := c.Services().ReadClipboard()
								if strings.TrimSpace(clip) != "" {
									v.ApplyMatrixClipboardToDataTable(moduleID, pl, cols, authoredRows, *valColDraft, clip)
								}
							})
						} else {
							iconButton(lucide.ClipboardPaste(), "粘贴 CSV/TSV", components.ButtonOutline).OnClick(func() {
								clip := c.Services().ReadClipboard()
								if strings.TrimSpace(clip) != "" {
									v.applyClipboardToDataTableAt(moduleID, cols, len(authoredRows), 0, 0, clip)
								}
							})
							// TODO(mygo 1.0): this handler changes *extraRowsStr, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
							iconButton(lucide.Plus(), "新增行", components.ButtonOutline).OnClick(func() {
								*extraRowsStr = strconv.Itoa(extraRows + 1)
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
								components.Badge(st, components.BadgeOptions{Tone: components.BadgeSuccess})
							})
						}
						// TODO(mygo 1.0): this handler changes v.TableSubmitErrors, v.TableSubmitStatus, v.TableSubmitStatus[moduleID], v.TableSubmitErrors[moduleID], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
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
						})
					}
				})
				if subErr := v.TableSubmitErrors[moduleID]; subErr != "" {
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Danger.Alpha(.08)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Danger.Alpha(.08)), style.BorderWidth(1), style.BorderColor(tok.Danger), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("提交失败："+subErr).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Danger))
					})
				}
			}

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
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(hdr).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
							})
							if editableDesign && len(cols) > 1 {
								delCol := components.IconButton(lucide.Trash(), "删除列 "+clabel, components.IconButtonCompact)
								components.Tooltip(delCol, "删除列 "+clabel)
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
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(rng).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
						}
					})
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if v.Mode == ModeRun {
					// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 2.9) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(float32(tok.Spacing48) * 2.9)).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("修饰 / 样本状态").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
					})
				}
			})

			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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

				// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.BorderWidth(1), style.BorderColor(tok.Border), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					for _, cm := range cols {
						ckey := textValue(cm, "key")
						vkind := textValue(cm, "value_kind")
						cunit := textValue(cm, "unit")
						minV, hasMin := numericValue(cm["min"])
						maxV, hasMax := numericValue(cm["max"])

						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
							if vkind == "formula" {
								expr := textValue(cm, "formula")
								res, err := EvalFormula(expr, rowVars)
								if err != nil {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text("—").Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
								} else {
									txt := formatNumber(round4(res))
									if cunit != "" {
										txt += " " + cunit
									}
									// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(txt).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
									if (hasMin && res < minV) || (hasMax && res > maxV) {
										components.Badge(rangeWarningText(hasMin, minV, hasMax, maxV, cunit), components.BadgeOptions{Tone: components.BadgeWarning})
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
								tb := components.TextBox(buf, components.TextBoxOptions{}).Placeholder("输入")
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
								// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(firstNonEmpty(*buf, "—")).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.FontFeatures("tnum"))
							}
							if vkind == "number" && strings.TrimSpace(*buf) != "" {
								if numVal, err := strconv.ParseFloat(strings.TrimSpace(*buf), 64); err == nil {
									if (hasMin && numVal < minV) || (hasMax && numVal > maxV) {
										components.Badge(rangeWarningText(hasMin, minV, hasMax, maxV, cunit), components.BadgeOptions{Tone: components.BadgeWarning})
									}
								}
							}
						})
					}

					if v.Mode == ModeRun {
						// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 2.9) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Width(float32(tok.Spacing48)*2.9), style.Gap(float32(tok.Spacing4))).Children(func() {
							qKey := fmt.Sprintf("dt_qual:%s:%d", moduleID, rIdx)
							qDraft := v.ensureWidgetDraft(qKey, "正常")
							if interactiveRun {
								qSel := components.Select(qDraft)
								qSel.Trigger.Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text("读数: "+*qDraft).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
								})
								qSel.Popup(func(panel ui.Element) {
									for _, opt := range []string{"正常", "<LOD", ">ULOQ", "未检出"} {
										opt := opt
										qSel.Item(opt).Children(func() {
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text(opt).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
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
								sSel := components.Select(sDraft)
								sSel.Trigger.Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text("样本: "+*sDraft).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								})
								sSel.Popup(func(panel ui.Element) {
									for _, opt := range []string{"正常", "QC剔除", "删失", "重做"} {
										opt := opt
										sSel.Item(opt).Children(func() {
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text(opt).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
										})
									}
								})
								if sSel.Trigger.Changed() && v.OnExcludeSample != nil {
									v.OnExcludeSample(sampleID, *sDraft)
								}
							} else if sStatus != "正常" {
								components.Badge(sStatus, components.BadgeOptions{Tone: components.BadgeWarning})
							}
						})
					}
				})
			}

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
	t := c.Theme()
	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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

			// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Key(fmt.Sprintf("mb-dt-card:%s:%d", moduleID, rIdx)).Style(style.Width(style.Fill), style.Padding(t.Space(3)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(t.Space(2))).Children(func() {
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
					components.Badge(fmt.Sprintf("#%d", rIdx+1), components.BadgeOptions{Tone: components.BadgeNeutral})
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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

					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 2.0) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(hdr).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.Width(float32(tok.Spacing48)*2.0), style.NoShrink(true), style.SingleLine(true), style.Ellipsis("…"))
						// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
							// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
							if vkind == "formula" {
								expr := textValue(cm, "formula")
								res, err := EvalFormula(expr, rowVars)
								if err != nil {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text("—").Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
								} else {
									txt := formatNumber(round4(res))
									if cunit != "" {
										txt += " " + cunit
									}
									// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(txt).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
									if (hasMin && res < minV) || (hasMax && res > maxV) {
										components.Badge(rangeWarningText(hasMin, minV, hasMax, maxV, cunit), components.BadgeOptions{Tone: components.BadgeWarning})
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
								tb := components.TextBox(buf, components.TextBoxOptions{}).Placeholder("输入").FillWidth()
								tb.FocusBind(&v.FocusedTableCell, cellKey)
								_ = extraRowsStr
								_ = extraRows
								_ = editableColPos
								_ = editableColKeys
								v.setTableCell(moduleID, cellKey, *buf)
							} else {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(firstNonEmpty(*buf, "—")).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
							}
							if vkind == "number" && strings.TrimSpace(*buf) != "" {
								if numVal, err := strconv.ParseFloat(strings.TrimSpace(*buf), 64); err == nil {
									if (hasMin && numVal < minV) || (hasMax && numVal > maxV) {
										components.Badge(rangeWarningText(hasMin, minV, hasMax, maxV, cunit), components.BadgeOptions{Tone: components.BadgeWarning})
									}
								}
							}
						})
					})
				}

				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if v.Mode == ModeRun {
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(t.Space(2)), style.Align(style.Center)).Children(func() {
						qKey := fmt.Sprintf("dt_qual:%s:%d", moduleID, rIdx)
						qDraft := v.ensureWidgetDraft(qKey, "正常")
						if interactiveRun {
							qSel := components.Select(qDraft)
							qSel.Trigger.Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("读数: "+*qDraft).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
							})
							qSel.Popup(func(panel ui.Element) {
								for _, opt := range []string{"正常", "<LOD", ">ULOQ", "未检出"} {
									opt := opt
									qSel.Item(opt).Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(opt).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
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
							sSel := components.Select(sDraft)
							sSel.Trigger.Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("样本: "+*sDraft).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							})
							sSel.Popup(func(panel ui.Element) {
								for _, opt := range []string{"正常", "QC剔除", "删失", "重做"} {
									opt := opt
									sSel.Item(opt).Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(opt).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
									})
								}
							})
							if sSel.Trigger.Changed() && v.OnExcludeSample != nil {
								v.OnExcludeSample(sampleID, *sDraft)
							}
						} else if sStatus != "正常" {
							components.Badge(sStatus, components.BadgeOptions{Tone: components.BadgeWarning})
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
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Padding(float32(tok.Spacing8), 0, 0, 0)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if isMobileAsterdocViewport(v) {
			components.TextBox(newLbl, components.TextBoxOptions{}).Placeholder("列名（如菌落数）").FillWidth()
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
				kSel := components.Select(newKind)
				kSel.Trigger.Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(valueKindLabel(*newKind)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
				})
				kSel.Popup(func(panel ui.Element) {
					for _, opt := range []string{"number", "text", "categorical", "formula"} {
						opt := opt
						kSel.Item(opt).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(valueKindLabel(opt)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
						})
					}
				})
				ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					components.TextBox(newUnit, components.TextBoxOptions{}).Placeholder("单位").FillWidth()
				})
			})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
				ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					if *newKind == "formula" {
						components.TextBox(newFormula, components.TextBoxOptions{}).Placeholder("公式，如 (d1+d2)/2").FillWidth()
					} else {
						components.TextBox(newKey, components.TextBoxOptions{}).Placeholder("变量代号（可选）").FillWidth()
					}
				})
				if components.Button("添加列", components.ButtonSecondary).Shrink(0).Clicked() {
					addColAction()
				}
			})
		} else {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(float32(tok.Spacing48) * 3)).Children(func() {
					components.TextBox(newLbl, components.TextBoxOptions{}).Placeholder("列名（如菌落数）")
				})
				kSel := components.Select(newKind)
				kSel.Trigger.Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(valueKindLabel(*newKind)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
				})
				kSel.Popup(func(panel ui.Element) {
					for _, opt := range []string{"number", "text", "categorical", "formula"} {
						opt := opt
						kSel.Item(opt).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(valueKindLabel(opt)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
						})
					}
				})
				// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(float32(tok.Spacing48) * 1.5)).Children(func() {
					components.TextBox(newUnit, components.TextBoxOptions{}).Placeholder("单位")
				})
				if *newKind == "formula" {
					// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3)).Children(func() {
						components.TextBox(newFormula, components.TextBoxOptions{}).Placeholder("点下方列名或输公式，如 (d1+d2)/2")
					})
				} else {
					// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(float32(tok.Spacing48) * 2)).Children(func() {
						components.TextBox(newKey, components.TextBoxOptions{}).Placeholder("变量代号（可选）")
					})
				}
				if components.Button("添加列", components.ButtonSecondary).Clicked() {
					addColAction()
				}
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if *newKind == "formula" && len(cols) > 0 {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
					if components.Button(clbl, components.ButtonGhost).Clicked() {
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
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Gap(float32(tok.Spacing4))).Children(func() {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Gap(float32(tok.Spacing4)), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .Width(rowHdrW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(rowHdrW))
				for col := 0; col < geom.Columns; col++ {
					ui.Box().Style(style.Width(cellW), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Textf("%d", col+1).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
					})
				}
			})
			for r := 0; r < geom.Rows; r++ {
				r := r
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Gap(float32(tok.Spacing4)), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): .Width(rowHdrW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(rowHdrW), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
						borderCol := tok.Border
						cellBg := tok.Elevated
						if strings.TrimSpace(*buf) != "" {
							cellBg = tok.Surface
						}
						if outOfRange {
							borderCol = tok.Warning
						}
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(cellBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(borderCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Width(cellW), style.Padding(float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(cellBg), style.BorderWidth(1), style.BorderColor(borderCol), style.Gap(2)).Children(func() {
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
								// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Background(dotCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Size(6, 6).Style(style.Radius(float32(tok.PillRadius)), style.Background(dotCol))
								lbl := wID
								if sid := pl.Samples[wID]; sid != "" && geom.Columns <= 12 {
									rs := []rune(sid)
									if len(rs) > 4 {
										sid = string(rs[:4])
									}
									lbl = wID + " " + sid
								}
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(lbl).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
							})
							if interactiveRun {
								tb := components.TextBox(buf, components.TextBoxOptions{}).Placeholder("—")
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
								// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
