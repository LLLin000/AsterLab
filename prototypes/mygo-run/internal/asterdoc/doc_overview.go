package asterdoc

import (
	"fmt"
	"math"
	"strings"
)

// docOverviewSummary holds deterministic document-level counts projected from
// existing StepTree, group_table@1, plate@1, and timer@1 modules.
type docOverviewSummary struct {
	StepCount     int
	CoreGroups    int
	TotalGroups   int
	UniformN      int
	DishCount     int
	WellCount     int
	RackCount     int
	TimerCount    int
	TotalTimerMin float64
	ChecksDone    int
	ChecksTotal   int
}

func (s docOverviewSummary) CompactLine() string {
	var parts []string
	if s.StepCount > 0 {
		parts = append(parts, fmt.Sprintf("%d 步", s.StepCount))
	}
	if s.CoreGroups > 0 {
		if s.UniformN > 0 {
			parts = append(parts, fmt.Sprintf("%d 核心组 (n=%d)", s.CoreGroups, s.UniformN))
		} else {
			parts = append(parts, fmt.Sprintf("%d 核心组", s.CoreGroups))
		}
	} else if s.TotalGroups > 0 {
		parts = append(parts, fmt.Sprintf("%d 组", s.TotalGroups))
	}
	var containerParts []string
	if s.DishCount > 0 {
		containerParts = append(containerParts, fmt.Sprintf("%d 皿", s.DishCount))
	}
	if s.WellCount > 0 {
		containerParts = append(containerParts, fmt.Sprintf("%d 孔", s.WellCount))
	}
	if s.RackCount > 0 {
		containerParts = append(containerParts, fmt.Sprintf("%d 槽", s.RackCount))
	}
	if len(containerParts) > 0 {
		parts = append(parts, strings.Join(containerParts, " + "))
	}
	if s.TimerCount > 0 {
		if s.TotalTimerMin > 0 {
			parts = append(parts, fmt.Sprintf("%d 计时 (~%s)", s.TimerCount, formatOverviewDuration(s.TotalTimerMin)))
		} else {
			parts = append(parts, fmt.Sprintf("%d 计时", s.TimerCount))
		}
	}
	if s.ChecksTotal > 0 {
		parts = append(parts, fmt.Sprintf("%d/%d", s.ChecksDone, s.ChecksTotal))
	}
	return strings.Join(parts, " · ")
}

func (s docOverviewSummary) MobileLine() string {
	var parts []string
	if s.StepCount > 0 {
		parts = append(parts, fmt.Sprintf("%d 步", s.StepCount))
	}
	if s.CoreGroups > 0 {
		parts = append(parts, fmt.Sprintf("%d 组", s.CoreGroups))
	} else if s.TotalGroups > 0 {
		parts = append(parts, fmt.Sprintf("%d 组", s.TotalGroups))
	}
	if s.ChecksTotal > 0 {
		parts = append(parts, fmt.Sprintf("%d/%d", s.ChecksDone, s.ChecksTotal))
	}
	return strings.Join(parts, " · ")
}

func formatOverviewDuration(mins float64) string {
	if mins < 60 {
		return fmt.Sprintf("%d min", int(math.Round(mins)))
	}
	hrs := mins / 60.0
	rounded := math.Round(hrs*10) / 10
	if math.Abs(rounded-math.Round(rounded)) < 0.05 {
		return fmt.Sprintf("%d h", int(math.Round(rounded)))
	}
	return fmt.Sprintf("%.1f h", rounded)
}

func computeDocOverviewSummary(doc *Document, stepTree *StepTree) docOverviewSummary {
	var s docOverviewSummary
	if stepTree != nil {
		s.StepCount = len(stepTree.Roots)
		for _, r := range stepTree.Roots {
			s.ChecksDone += r.ChecksDone
			s.ChecksTotal += r.ChecksTotal
		}
	}
	if doc == nil {
		return s
	}

	flatMods, _ := flattenModules(doc.Modules)
	uniformN := -1
	nMismatch := false
	for _, m := range flatMods {
		switch m.Kind {
		case "group_table":
			rows := mapSlice(m.Data["rows"])
			s.TotalGroups += len(rows)
			for _, rm := range rows {
				role := strings.ToLower(strings.TrimSpace(textValue(rm, "role")))
				if role == "blank" || role == "positive_control" || role == "negative_control" || role == "standard" || role == "ntc" {
					continue
				}
				s.CoreGroups++
				if indN, ok := numericValue(rm["independent_n"]); ok && indN > 0 {
					n := int(indN)
					if uniformN < 0 {
						uniformN = n
					} else if uniformN != n {
						nMismatch = true
					}
				}
			}
		case "plate":
			assigned := map[string]bool{}
			if rawGroups, ok := m.Data["groups"].(map[string]any); ok {
				for _, gv := range rawGroups {
					if arr, ok := gv.([]any); ok {
						for _, w := range arr {
							if ws, ok := w.(string); ok {
								ws = strings.ToUpper(strings.TrimSpace(ws))
								if ws != "" {
									assigned[ws] = true
								}
							}
						}
					}
				}
			}
			topo := strings.ToLower(strings.TrimSpace(textValue(m.Data, "topology")))
			switch topo {
			case "dish":
				s.DishCount += len(assigned)
			case "rack_1d":
				s.RackCount += len(assigned)
			default:
				s.WellCount += len(assigned)
			}
		case "timer":
			s.TimerCount++
			if strings.EqualFold(textValue(m.Data, "mode"), "countdown") || strings.EqualFold(textValue(m.Data, "mode"), "window") {
				if durMap, ok := m.Data["duration"].(map[string]any); ok {
					if val, ok := numericValue(durMap["value"]); ok && val > 0 {
						unit := strings.ToLower(strings.TrimSpace(textValue(durMap, "unit")))
						switch unit {
						case "s", "sec":
							s.TotalTimerMin += val / 60.0
						case "min", "m":
							s.TotalTimerMin += val
						case "h", "hr":
							s.TotalTimerMin += val * 60.0
						case "d":
							s.TotalTimerMin += val * 24.0 * 60.0
						}
					}
				}
			}
		}
	}
	if !nMismatch && uniformN > 0 {
		s.UniformN = uniformN
	}
	return s
}

func stepModuleShortLabel(m *Module) string {
	if m == nil {
		return ""
	}
	switch m.Kind {
	case "param_table":
		return "参数"
	case "plate":
		topo := strings.ToLower(strings.TrimSpace(textValue(m.Data, "topology")))
		if topo == "dish" {
			return "培养皿"
		}
		if topo == "rack_1d" {
			return "管架"
		}
		if fmtVal, ok := numericValue(m.Data["format"]); ok && fmtVal > 0 {
			return fmt.Sprintf("%d 孔板", int(fmtVal))
		}
		return "孔板"
	case "timer":
		return "Timer"
	case "calculator":
		return "计算器"
	case "attachment":
		if strings.EqualFold(textValue(m.Data, "scope"), "container_grid") {
			return "采图槽"
		}
		return "附件"
	case "data_table":
		return "数据表"
	case "group_table":
		return "分组"
	case "figure":
		return "示意图"
	default:
		return m.Kind
	}
}

func collectStepModuleSummaryBadges(sn *StepNode, modByID map[string]*Module) []string {
	if sn == nil || len(modByID) == 0 {
		return nil
	}
	var order []string
	counts := map[string]int{}
	var walk func(node *StepNode)
	walk = func(node *StepNode) {
		if node == nil {
			return
		}
		for _, id := range node.OwnedModuleIDs {
			m := modByID[id]
			lbl := stepModuleShortLabel(m)
			if lbl == "" {
				continue
			}
			if counts[lbl] == 0 {
				order = append(order, lbl)
			}
			counts[lbl]++
		}
		for _, ch := range node.Children {
			walk(ch)
		}
	}
	walk(sn)

	var out []string
	for _, lbl := range order {
		if counts[lbl] > 1 {
			out = append(out, fmt.Sprintf("%s × %d", lbl, counts[lbl]))
		} else {
			out = append(out, lbl)
		}
	}
	if len(out) > 4 {
		extra := len(out) - 4
		out = append(out[:4], fmt.Sprintf("+%d", extra))
	}
	return out
}

func pickDefaultFocusStepID(stepTree *StepTree, preferredID string) string {
	if stepTree == nil || len(stepTree.Roots) == 0 {
		return ""
	}
	if preferredID != "" {
		for _, r := range stepTree.Roots {
			if r.ID == preferredID {
				return r.ID
			}
		}
	}
	for _, r := range stepTree.Roots {
		if r.RunningTimers > 0 || (r.ChecksTotal > 0 && r.ChecksDone < r.ChecksTotal) {
			return r.ID
		}
	}
	return stepTree.Roots[0].ID
}

func applySemanticZoom(v *View, stepTree *StepTree, zoomTab int) {
	if v == nil || stepTree == nil {
		return
	}
	if v.stepCollapsed == nil {
		v.stepCollapsed = map[string]bool{}
	}
	switch zoomTab {
	case 0: // 概览
		for _, r := range stepTree.Roots {
			v.stepCollapsed[r.ID] = true
		}
	case 1: // 聚焦
		targetID := pickDefaultFocusStepID(stepTree, v.activeFocusStepID)
		v.activeFocusStepID = targetID
		for _, r := range stepTree.Roots {
			v.stepCollapsed[r.ID] = r.ID != targetID
		}
	default: // 全文
		for _, r := range stepTree.Roots {
			v.stepCollapsed[r.ID] = false
		}
	}
}

func expandStepPath(v *View, stepTree *StepTree, stepID string) {
	if v == nil || stepTree == nil || stepID == "" {
		return
	}
	if v.stepCollapsed == nil {
		v.stepCollapsed = map[string]bool{}
	}
	cur := stepTree.ByID[stepID]
	for cur != nil {
		v.stepCollapsed[cur.ID] = false
		if cur.ParentID == "" {
			break
		}
		cur = stepTree.ByID[cur.ParentID]
	}
}
