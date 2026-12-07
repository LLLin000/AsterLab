package asterdoc

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"

	plateui "asterlab-mygo-prototype/internal/uikit/plate"
)

var reMDInlineSciRef = regexp.MustCompile(`\{\{@(param|calc|timer|group|plate)\.([^}\r\n]+?)\}\}`)

type resolvedInlineSciRef struct {
	Kind           string
	Found          bool
	Text           string
	Tooltip        string
	TargetModuleID string
	TargetSub      string
	TimerStatus    string
	IsDeviated     bool
	HasColorDot    bool
	DotColor       s.Color
}

func formatHumanUnit(u string) string {
	switch strings.TrimSpace(u) {
	case "", "1":
		return ""
	case "Cel":
		return "°C"
	case "uL":
		return "µL"
	case "ug/mL":
		return "µg/mL"
	case "uM":
		return "µM"
	case "um":
		return "µm"
	default:
		return strings.TrimSpace(u)
	}
}

func formatValueWithUnit(valStr, unit string) string {
	u := formatHumanUnit(unit)
	if u == "" {
		return valStr
	}
	return valStr + " " + u
}

func resolveInlineSciRef(doc *Document, graph *SciGraph, kind, ref string, dark bool) resolvedInlineSciRef {
	ref = strings.TrimSpace(ref)
	out := resolvedInlineSciRef{
		Kind:    kind,
		Found:   false,
		Text:    "? @" + kind + "." + ref,
		Tooltip: "未在当前文档中找到对应引用",
	}
	if doc == nil || ref == "" {
		return out
	}

	flatMods, _ := flattenModules(doc.Modules)
	switch kind {
	case "param":
		for _, m := range flatMods {
			if m.Kind != "param_table" {
				continue
			}
			for _, rm := range mapSlice(m.Data["rows"]) {
				k := textValue(rm, "key")
				lbl := textValue(rm, "label")
				if strings.EqualFold(k, ref) || strings.EqualFold(lbl, ref) {
					unit := textValue(rm, "unit")
					planned := strings.TrimSpace(fmt.Sprint(rm["value"]))
					if num, ok := numericValue(rm["value"]); ok {
						planned = formatNumber(num)
					}
					actual := strings.TrimSpace(textValue(rm, "actual"))
					if actual != "" {
						out.Found = true
						out.IsDeviated = true
						out.Text = formatValueWithUnit(actual, unit)
						out.TargetModuleID = m.ID
						out.Tooltip = fmt.Sprintf("%s · 实测偏离值（计划 %s）", firstNonEmpty(lbl, k), formatValueWithUnit(planned, unit))
						return out
					}
					out.Found = true
					out.Text = formatValueWithUnit(planned, unit)
					out.TargetModuleID = m.ID
					out.Tooltip = fmt.Sprintf("%s · 来源于参数表「%s」", firstNonEmpty(lbl, k), firstNonEmpty(textValue(m.Data, "title"), m.ID))
					return out
				}
			}
		}

	case "calc":
		if graph == nil {
			return out
		}
		targetMod, targetKey := "", ref
		if idx := strings.IndexByte(ref, '.'); idx >= 0 {
			targetMod = strings.TrimSpace(ref[:idx])
			targetKey = strings.TrimSpace(ref[idx+1:])
		}
		for _, co := range graph.CalcOutputs {
			if targetMod != "" && !strings.EqualFold(co.ModuleID, targetMod) {
				continue
			}
			if strings.EqualFold(co.Key, targetKey) || strings.EqualFold(co.Label, targetKey) {
				out.Found = true
				out.Text = formatValueWithUnit(formatNumber(co.Amount), co.Unit)
				out.TargetModuleID = co.ModuleID
				out.Tooltip = fmt.Sprintf("%s · 实时计算结果（%s）", firstNonEmpty(co.Label, co.Key), firstNonEmpty(co.Title, co.ModuleID))
				return out
			}
		}

	case "timer":
		for _, m := range flatMods {
			if m.Kind != "timer" || !strings.EqualFold(m.ID, ref) {
				continue
			}
			status := firstNonEmpty(strings.ToLower(textValue(m.Data, "status")), "idle")
			mode := firstNonEmpty(strings.ToLower(textValue(m.Data, "mode")), "countdown")
			plannedSec := 0
			if durMin, okD := durationMinutesFromQuantity(m.Data["duration"]); okD {
				plannedSec = int(durMin * 60)
			}
			elapsed := int(numOrZero(m.Data["elapsed_sec"]))
			if status == "running" {
				if started := strings.TrimSpace(textValue(m.Data, "started_at")); started != "" {
					if st, err := time.Parse(time.RFC3339, started); err == nil {
						if d := int(time.Since(st).Seconds()); d > 0 {
							elapsed += d
						}
					}
				}
			}
			disp := ""
			if status == "running" || status == "paused" {
				if mode == "countdown" && plannedSec > 0 {
					rem := plannedSec - elapsed
					if rem < 0 {
						rem = 0
					}
					disp = formatClockHMS(rem)
				} else {
					disp = formatClockHMS(elapsed)
				}
			} else if durMap, ok := m.Data["duration"].(map[string]any); ok {
				if v, ok := numericValue(durMap["value"]); ok && v > 0 {
					disp = formatValueWithUnit(formatNumber(v), textValue(durMap, "unit"))
				}
			}
			if disp == "" {
				disp = formatClockHMS(plannedSec)
			}
			out.Found = true
			out.Text = disp
			out.TargetModuleID = m.ID
			out.TimerStatus = status
			title := firstNonEmpty(textValue(m.Data, "title"), m.ID)
			switch status {
			case "running":
				out.Tooltip = title + " · 计时中，点击暂停"
			case "paused":
				out.Tooltip = title + " · 已暂停，点击继续"
			case "completed":
				out.Tooltip = title + " · 已完成"
			default:
				out.Tooltip = title + " · 点击直接启动计时"
			}
			return out
		}

	case "group":
		idxMap := plateGroupPaletteMap(doc, nil)
		for _, m := range flatMods {
			if m.Kind != "group_table" {
				continue
			}
			for i, rm := range mapSlice(m.Data["rows"]) {
				gid := textValue(rm, "id")
				gname := textValue(rm, "name")
				if strings.EqualFold(gid, ref) || strings.EqualFold(gname, ref) {
					if _, ok := idxMap[gid]; !ok {
						idxMap[gid] = i
					}
					out.Found = true
					out.Text = firstNonEmpty(gname, gid)
					out.TargetModuleID = m.ID
					out.HasColorDot = true
					out.DotColor = plateui.GroupColorIndexed(gid, idxMap, dark)
					cond := textValue(rm, "condition")
					if indN, ok := numericValue(rm["independent_n"]); ok && indN > 0 {
						if cond != "" {
							out.Tooltip = fmt.Sprintf("%s · %s (n=%d)", out.Text, cond, int(indN))
						} else {
							out.Tooltip = fmt.Sprintf("%s · n=%d", out.Text, int(indN))
						}
					} else {
						out.Tooltip = firstNonEmpty(cond, out.Text)
					}
					return out
				}
			}
		}

	case "plate":
		plateID, wellSpec := ref, ""
		if idx := strings.IndexByte(ref, ':'); idx >= 0 {
			plateID = strings.TrimSpace(ref[:idx])
			wellSpec = strings.TrimSpace(ref[idx+1:])
		}
		var plateMod *Module
		for i := range flatMods {
			if flatMods[i].Kind == "plate" && strings.EqualFold(flatMods[i].ID, plateID) {
				plateMod = &flatMods[i]
				break
			}
		}
		if plateMod == nil {
			return out
		}
		plateTitle := firstNonEmpty(textValue(plateMod.Data, "title"), plateMod.ID)
		wells := expandInlineWellSpec(wellSpec)
		if len(wells) == 0 {
			out.Found = true
			out.Text = plateTitle
			out.TargetModuleID = plateMod.ID
			out.Tooltip = "点击定位容器：" + plateTitle
			return out
		}
		idxMap := plateGroupPaletteMap(doc, nil)
		if len(wells) == 1 {
			w := wells[0]
			out.Found = true
			out.TargetModuleID = plateMod.ID
			out.TargetSub = w
			label := w
			if graph != nil {
				if u, ok := graph.UnitForWell(plateMod.ID, w); ok {
					out.HasColorDot = true
					out.DotColor = plateui.GroupColorIndexed(u.GroupID, idxMap, dark)
					gLabel := firstNonEmpty(u.GroupName, u.GroupID, u.SampleID)
					if gLabel != "" {
						label = w + " · " + gLabel
					}
					out.Tooltip = fmt.Sprintf("%s %s · %s", plateTitle, w, firstNonEmpty(u.SampleID, gLabel))
				}
			}
			if out.Tooltip == "" {
				out.Tooltip = fmt.Sprintf("%s · 位置 %s", plateTitle, w)
			}
			out.Text = label
			return out
		}
		// Multiple wells (range or comma list)
		unitWord := "孔"
		if strings.EqualFold(textValue(plateMod.Data, "topology"), "dish") {
			unitWord = "皿"
		}
		out.Found = true
		out.TargetModuleID = plateMod.ID
		out.TargetSub = wells[0]
		out.Text = fmt.Sprintf("%s–%s (%d %s)", wells[0], wells[len(wells)-1], len(wells), unitWord)
		if graph != nil {
			if u, ok := graph.UnitForWell(plateMod.ID, wells[0]); ok && u.GroupID != "" {
				out.HasColorDot = true
				out.DotColor = plateui.GroupColorIndexed(u.GroupID, idxMap, dark)
			}
		}
		out.Tooltip = fmt.Sprintf("%s · %d 个位置（%s）", plateTitle, len(wells), strings.Join(wells, ", "))
		return out
	}

	return out
}

func expandInlineWellSpec(spec string) []string {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	add := func(w string) {
		w = strings.ToUpper(strings.TrimSpace(w))
		if w != "" && !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		norm := strings.ReplaceAll(part, "–", "-")
		if dash := strings.IndexByte(norm, '-'); dash > 0 && dash < len(norm)-1 {
			a := strings.ToUpper(strings.TrimSpace(norm[:dash]))
			b := strings.ToUpper(strings.TrimSpace(norm[dash+1:]))
			if r1, c1, ok1 := parseWellCoord(a); ok1 {
				if r2, c2, ok2 := parseWellCoord(b); ok2 {
					if r1 > r2 {
						r1, r2 = r2, r1
					}
					if c1 > c2 {
						c1, c2 = c2, c1
					}
					for r := r1; r <= r2; r++ {
						for c := c1; c <= c2; c++ {
							add(fmt.Sprintf("%c%d", 'A'+r, c))
						}
					}
					continue
				}
			}
		}
		add(part)
	}
	return out
}

func parseWellCoord(w string) (row int, col int, ok bool) {
	if len(w) < 2 {
		return 0, 0, false
	}
	ch := w[0]
	if ch < 'A' || ch > 'Z' {
		return 0, 0, false
	}
	n, err := strconv.Atoi(w[1:])
	if err != nil || n <= 0 {
		return 0, 0, false
	}
	return int(ch - 'A'), n, true
}

func (v *View) toggleTimerByID(moduleID string) {
	if v == nil || v.Doc == nil || moduleID == "" {
		return
	}
	flatMods, _ := flattenModules(v.Doc.Modules)
	for _, m := range flatMods {
		if m.Kind != "timer" || !strings.EqualFold(m.ID, moduleID) {
			continue
		}
		status := firstNonEmpty(strings.ToLower(textValue(m.Data, "status")), "idle")
		if status == "running" {
			liveElapsed := int(numOrZero(m.Data["elapsed_sec"]))
			if started := strings.TrimSpace(textValue(m.Data, "started_at")); started != "" {
				if st, err := time.Parse(time.RFC3339, started); err == nil {
					if d := int(time.Since(st).Seconds()); d > 0 {
						liveElapsed += d
					}
				}
			}
			v.emitAnyModuleEdit(m.ID, map[string]any{
				"status":      "paused",
				"elapsed_sec": liveElapsed,
				"started_at":  "",
			})
			if v.OnTimerAction != nil {
				v.OnTimerAction(v.StepID, m.ID, "pause")
			}
		} else {
			v.emitAnyModuleEdit(m.ID, map[string]any{
				"status":     "running",
				"started_at": time.Now().UTC().Format(time.RFC3339),
			})
			if v.OnTimerAction != nil {
				v.OnTimerAction(v.StepID, m.ID, "start")
			}
		}
		return
	}
}
