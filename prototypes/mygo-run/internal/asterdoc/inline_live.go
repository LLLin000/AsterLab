package asterdoc

import (
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	style "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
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
	DotColor       style.Color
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

// ---------------------------------------------------------------------------
// Sprint 2 Track A: Geometric Step Upgrades
//   1. Visual Multi-Day Step Offset (D0 / D1 · 18:00) without manual YAML
//   2. In-Step Inline Reagent Capsule Popover (coordinate, box locator, stock,
//      quick deduct, and explicit 1:N dilution micro-calc with step write-back)
//   3. Cyclic Timer (3×5m / 3×10m / 10m / 过夜→09:00) with dot progress
// ---------------------------------------------------------------------------

// ReagentCapsuleInfo describes one Pantry reagent or biosample displayed in the
// in-step inline capsule popover.
type ReagentCapsuleInfo struct {
	ID           string
	Name         string
	LabelCode    string
	CatalogNo    string
	ProductURL   string
	Notes        string
	Location     string
	ExpiresOn    string
	RemainingQty float64
	InitialQty   float64
	QtyUnit      string
	LowStockThr  float64
	Status       string // "" | "normal" | "near_expiry" | "expired" | "exhausted"
	Operator     string
	HasBox       bool
	BoxRows      int
	BoxCols      int
	BoxSlot      string
	BoxSlots     []string
}

type stepReagentRef struct {
	Code  string
	Label string
}

// RatioDilutionResult holds the exact explicit volumes for a 1:N dilution.
type RatioDilutionResult struct {
	Ratio       float64
	TargetVol   float64
	TargetUnit  string
	StockVol    float64
	StockUnit   string
	DiluentVol  float64
	DiluentUnit string
	Summary     string // e.g. "5 μL + 4.995 mL"
}

// CyclicTimerState tracks a multi-cycle wash / incubation timer attached to a step.
type CyclicTimerState struct {
	Label               string
	TotalCycles         int
	CurrentCycle        int // 1-indexed
	DurationSec         int // per cycle
	ElapsedSec          int // elapsed in current cycle
	Status              string // "idle" | "running" | "paused" | "completed"
	StartedAt           time.Time
	OvernightTargetHHMM string
}

var (
	reStepDayAttrToken = regexp.MustCompile(`(?i)^(?:day|day_offset|d)=`)
	reStepAtAttrToken  = regexp.MustCompile(`(?i)^at=`)
	reInlineDilNote    = regexp.MustCompile(`（已写入：[^）]*）`)
	rePantryLinkToken  = regexp.MustCompile(`\[@([^\]\r\n]+)\]\(asterlab://pantry\?code=([^)\r\n]+)\)`)
)

// stepHasExplicitSchedule reports whether sn carries an explicit schedule attribute
// that should keep the 时间 / 天次 micro-capsule visible even when not hovered.
func stepHasExplicitSchedule(sn *StepNode) bool {
	if sn == nil {
		return false
	}
	if sn.IsStepTag {
		return (sn.DayOffset != nil && !sn.DayInherited) || sn.DateYMD != "" || sn.FixedTimeHHMM != ""
	}
	return (sn.DayOffset != nil && *sn.DayOffset > 0) || sn.FixedTimeHHMM != ""
}

// stepHasExplicitDurOrMode reports whether sn carries an explicit duration or mode attribute in `<step ...>`.
func stepHasExplicitDurOrMode(sn *StepNode) bool {
	if sn == nil {
		return false
	}
	if sn.IsStepTag {
		return sn.ExplicitDuration || sn.ExplicitMode
	}
	return sn.HasDuration || sn.Mode == ActionWait || sn.Mode == ActionHandsOn
}

// stepHasAnyDurOrMode reports whether sn has either explicit or prose-inferred duration/mode/overnight timing.
func stepHasAnyDurOrMode(sn *StepNode) bool {
	if sn == nil {
		return false
	}
	return sn.HasDuration || sn.InferredOvernight || sn.ExplicitDuration || sn.ExplicitMode || sn.ModeInferred || sn.Mode == ActionWait
}

// FormatStepDayBadge renders the compact step header schedule pill label.
func FormatStepDayBadge(sn *StepNode) string {
	if sn == nil {
		return "D0"
	}
	if sn.DateYMD != "" {
		if sn.FixedTimeHHMM != "" {
			return fmt.Sprintf("%s · %s", sn.DateYMD, sn.FixedTimeHHMM)
		}
		return sn.DateYMD
	}
	day := 0
	if sn.DayOffset != nil && *sn.DayOffset >= 0 {
		day = *sn.DayOffset
	}
	if sn.FixedTimeHHMM != "" {
		return fmt.Sprintf("D%d · %s", day, sn.FixedTimeHHMM)
	}
	return fmt.Sprintf("D%d", day)
}

// FormatStepDurationModeBadge renders the compact 时长 / 模式 micro-capsule text (e.g. "30s", "30m", "2h 孵育", "过夜").
func FormatStepDurationModeBadge(sn *StepNode) string {
	if sn == nil {
		return ""
	}
	dur := ""
	if sn.DurationSec > 0 && sn.DurationSec < 60 {
		dur = FormatDurationCompact(time.Duration(sn.DurationSec) * time.Second)
	} else if sn.DurationMin > 0 {
		dur = FormatDurationCompact(time.Duration(sn.DurationMin) * time.Minute)
	} else if d := strings.TrimSpace(sn.Duration); d != "" {
		if parsed, ok := ParseDurationString(d); ok && parsed > 0 {
			dur = FormatDurationCompact(parsed)
		} else {
			dur = d
		}
	}
	switch {
	case dur != "" && sn.Mode == ActionWait:
		return dur + " 孵育"
	case dur != "":
		return dur
	case sn.InferredOvernight:
		return "过夜"
	case sn.Mode == ActionWait:
		return "等待孵育"
	case sn.Mode == ActionHandsOn:
		return "人工操作"
	default:
		return ""
	}
}

// WrapRangeAsStep wraps byte range [startByte, endByte) in the current document inside a paired
// `<step ...>...</step>` block using AsterCore's atomic WrapRangeAsStepInSource helper.
func (v *View) WrapRangeAsStep(startByte, endByte int, attrs StepTagAttrs) bool {
	if v == nil || v.Doc == nil || v.OnChange == nil {
		return false
	}
	nextSrc, err := WrapRangeAsStepInSource(v.Doc.Source, startByte, endByte, attrs)
	if err != nil {
		return false
	}
	v.OnChange(nextSrc)
	v.invalidate()
	return true
}

// UnwrapStep removes the `<step ...>` and `</step>` wrapper lines of stepID while keeping
// all inner Markdown content verbatim.
func (v *View) UnwrapStep(stepID string) bool {
	if v == nil || v.Doc == nil || v.OnChange == nil {
		return false
	}
	nextSrc, err := UnwrapStepInSource(v.Doc.Source, stepID)
	if err != nil {
		return false
	}
	v.closeStepSchedulePopover("")
	v.openTimerStepID = ""
	v.OnChange(nextSrc)
	v.invalidate()
	return true
}

// UpdateStepDayOffsetInSource updates or inserts schedule metadata (`day` / `day_offset` & `at=HH:MM`)
// on a `<step>` block or legacy heading step without touching its title, other attributes, body, or siblings.
func UpdateStepDayOffsetInSource(source, stepID string, dayOffset *int, atHHMM string) (string, error) {
	if strings.TrimSpace(stepID) == "" {
		return source, fmt.Errorf("empty step id")
	}
	tree := ParseStepTree(source, nil)
	if tree == nil {
		return source, fmt.Errorf("failed to parse step tree")
	}
	sn := tree.ByID[stepID]
	if sn == nil {
		return source, fmt.Errorf("step %q not found", stepID)
	}
	if sn.IsStepTag {
		return UpdateStepTagAttrsInSource(source, stepID, StepTagAttrPatch{
			SetDay:  true,
			Day:     dayOffset,
			SetDate: true,
			Date:    "",
			SetAt:   true,
			At:      atHHMM,
		})
	}
	if sn.SourceKind != "heading" {
		return source, fmt.Errorf("step %q is not a heading step", stepID)
	}
	if sn.LineStart < 0 || sn.LineEnd > len(source) || sn.LineEnd < sn.LineStart {
		return source, fmt.Errorf("invalid line bounds for step %q", stepID)
	}
	rawLine := source[sn.LineStart:sn.LineEnd]
	eol := ""
	if strings.HasSuffix(rawLine, "\r\n") {
		eol = "\r\n"
		rawLine = strings.TrimSuffix(rawLine, "\r\n")
	} else if strings.HasSuffix(rawLine, "\n") {
		eol = "\n"
		rawLine = strings.TrimSuffix(rawLine, "\n")
	}

	normTime := ""
	if strings.TrimSpace(atHHMM) != "" {
		normTime = NormalizeStartTimeHHMM(strings.TrimSpace(atHHMM))
	}

	rebuildTokens := func(inner string) []string {
		var kept []string
		for _, tok := range strings.Fields(inner) {
			if reStepDayAttrToken.MatchString(tok) || reStepAtAttrToken.MatchString(tok) {
				continue
			}
			kept = append(kept, tok)
		}
		if dayOffset != nil && *dayOffset >= 0 {
			kept = append(kept, fmt.Sprintf("day_offset=%d", *dayOffset))
		}
		if normTime != "" {
			kept = append(kept, "at="+normTime)
		}
		return kept
	}

	// Priority 1 & Priority 2 inline comment via ParseHeadingStepLine
	if parsed, ok := ParseHeadingStepLine(rawLine); ok {
		if parsed.IsLegacy {
			inner := ""
			if parsed.AttrStart >= 0 && parsed.AttrEnd > parsed.AttrStart {
				inner = strings.TrimSpace(rawLine[parsed.AttrStart+1 : parsed.AttrEnd-1])
			}
			keptTokens := rebuildTokens(inner)
			base := strings.TrimRight(rawLine, " \t")
			if parsed.AttrStart >= 0 {
				base = strings.TrimRight(rawLine[:parsed.AttrStart], " \t")
			}
			var nextLine string
			if len(keptTokens) > 0 {
				nextLine = base + " {" + strings.Join(keptTokens, " ") + "}" + eol
			} else {
				nextLine = base + eol
			}
			return source[:sn.LineStart] + nextLine + source[sn.LineEnd:], nil
		}

		// Standard heading with inline `<!-- aster:step ... -->`
		_, _, _, _, existingAttrs := coreasterdoc.ParseHeadingMetaComment(rawLine)
		keptTokens := rebuildTokens(existingAttrs)
		nextLine := coreasterdoc.FormatStandardHeadingStep(parsed.Level, parsed.Title, keptTokens...) + eol
		return source[:sn.LineStart] + nextLine + source[sn.LineEnd:], nil
	}

	// Standard heading (`#` .. `###`) with either a next-line standalone comment or no comment yet.
	pm := rePlainHeadingLine.FindStringSubmatchIndex(rawLine)
	if pm == nil {
		return source, fmt.Errorf("step %q line is not a valid heading step", stepID)
	}
	lvl := pm[3] - pm[2]
	title := coreasterdoc.StripHeadingAsterComment(strings.TrimSpace(rawLine[pm[4]:]))

	// Check immediately following line for standalone `<!-- aster:step ... -->`
	if sn.LineEnd < len(source) {
		afterHead := source[sn.LineEnd:]
		skipEOL := 0
		if strings.HasPrefix(afterHead, "\r\n") {
			skipEOL = 2
		} else if strings.HasPrefix(afterHead, "\n") {
			skipEOL = 1
		}
		if skipEOL > 0 && sn.LineEnd+skipEOL < len(source) {
			nStart := sn.LineEnd + skipEOL
			nRel := strings.IndexByte(source[nStart:], '\n')
			nEnd := len(source)
			nEOL := ""
			if nRel >= 0 {
				nEnd = nStart + nRel
				if nEnd > nStart && source[nEnd-1] == '\r' {
					nEnd--
					nEOL = "\r\n"
				} else {
					nEOL = "\n"
				}
			}
			nText := source[nStart:nEnd]
			if nIsStep, _, nAttrs := coreasterdoc.ParseStandaloneAsterComment(nText); nIsStep {
				keptTokens := rebuildTokens(nAttrs)
				var nextComm string
				if len(keptTokens) > 0 {
					nextComm = "<!-- aster:step " + strings.Join(keptTokens, " ") + " -->"
				} else {
					nextComm = "<!-- aster:step -->"
				}
				return source[:nStart] + nextComm + nEOL + source[nEnd+len(nEOL):], nil
			}
		}
	}

	keptTokens := rebuildTokens("")
	nextLine := coreasterdoc.FormatStandardHeadingStep(lvl, title, keptTokens...) + eol
	return source[:sn.LineStart] + nextLine + source[sn.LineEnd:], nil
}

// ComputeRatioDilution calculates explicit stock + diluent volumes for a 1:N dilution.
func ComputeRatioDilution(ratio, targetVol float64, targetUnit string) (RatioDilutionResult, error) {
	if math.IsNaN(ratio) || math.IsInf(ratio, 0) || ratio < 1 {
		return RatioDilutionResult{}, fmt.Errorf("稀释倍数须 ≥ 1")
	}
	if math.IsNaN(targetVol) || math.IsInf(targetVol, 0) || targetVol <= 0 {
		return RatioDilutionResult{}, fmt.Errorf("目标总体积须 > 0")
	}
	unit := normalizeDilutionUnit(targetUnit)
	if unit == "" {
		unit = "mL"
	}

	stockInTarget := targetVol / ratio
	diluentInTarget := targetVol - stockInTarget

	stockVal, stockUnit := formatDilutionComponent(stockInTarget, unit)
	dilVal, dilUnit := formatDilutionComponent(diluentInTarget, unit)

	summary := fmt.Sprintf("%s %s + %s %s",
		formatCleanFloat(stockVal), stockUnit,
		formatCleanFloat(dilVal), dilUnit,
	)
	return RatioDilutionResult{
		Ratio:       ratio,
		TargetVol:   targetVol,
		TargetUnit:  unit,
		StockVol:    stockVal,
		StockUnit:   stockUnit,
		DiluentVol:  dilVal,
		DiluentUnit: dilUnit,
		Summary:     summary,
	}, nil
}

func normalizeDilutionUnit(u string) string {
	switch strings.ToLower(strings.TrimSpace(u)) {
	case "ul", "µl", "μl":
		return "μL"
	case "ml":
		return "mL"
	case "l":
		return "L"
	default:
		return strings.TrimSpace(u)
	}
}

func formatDilutionComponent(val float64, unit string) (float64, string) {
	switch unit {
	case "mL":
		if val > 0 && val < 1 {
			return roundCleanFloat(val * 1000), "μL"
		}
	case "L":
		if val > 0 && val < 1 {
			return roundCleanFloat(val * 1000), "mL"
		}
	}
	return roundCleanFloat(val), unit
}

func roundCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return math.Round(v*1000000) / 1000000
}

func formatCleanFloat(v float64) string {
	r := roundCleanFloat(v)
	return strconv.FormatFloat(r, 'f', -1, 64)
}

// AppendDilutionNoteToStep cleanly inserts or updates an explicit dilution note
// inside the given step's prose body without corrupting module fences or siblings.
func AppendDilutionNoteToStep(source, stepID, reagentLabel string, res RatioDilutionResult) (string, error) {
	tree := ParseStepTree(source, nil)
	if tree == nil {
		return source, fmt.Errorf("failed to parse step tree")
	}
	sn := tree.ByID[stepID]
	if sn == nil {
		return source, fmt.Errorf("step %q not found", stepID)
	}
	if sn.LineEnd < 0 || sn.ScopeEnd > len(source) || sn.ScopeEnd < sn.LineEnd {
		return source, fmt.Errorf("invalid scope bounds for step %q", stepID)
	}

	label := strings.TrimSpace(reagentLabel)
	note := fmt.Sprintf("（已写入：%s）", res.Summary)
	if label != "" {
		note = fmt.Sprintf("（已写入：%s %s）", res.Summary, label)
	}

	body := source[sn.LineEnd:sn.ScopeEnd]
	// Prefer updating the line that already mentions this reagent (outside code fences).
	lines := strings.SplitAfter(body, "\n")
	off := sn.LineEnd
	inFence := false
	targetLineStart, targetLineEnd := -1, -1
	lastProseEnd := -1

	for _, rawLine := range lines {
		lineEnd := off + len(rawLine)
		trimmed := strings.TrimSpace(rawLine)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			off = lineEnd
			continue
		}
		if !inFence && trimmed != "" {
			lastProseEnd = lineEnd
			if label != "" && strings.Contains(rawLine, label) && targetLineStart < 0 {
				targetLineStart = off
				targetLineEnd = lineEnd
			}
		}
		off = lineEnd
	}

	if targetLineStart >= 0 {
		line := source[targetLineStart:targetLineEnd]
		eol := ""
		if strings.HasSuffix(line, "\r\n") {
			eol = "\r\n"
			line = strings.TrimSuffix(line, "\r\n")
		} else if strings.HasSuffix(line, "\n") {
			eol = "\n"
			line = strings.TrimSuffix(line, "\n")
		}
		var nextLine string
		if reInlineDilNote.MatchString(line) {
			nextLine = reInlineDilNote.ReplaceAllString(line, note)
		} else {
			nextLine = strings.TrimRight(line, " \t") + " " + note
		}
		return source[:targetLineStart] + nextLine + eol + source[targetLineEnd:], nil
	}

	prefix := ""
	insertAt := sn.LineEnd
	if lastProseEnd >= 0 {
		insertAt = lastProseEnd
		if insertAt > 0 && source[insertAt-1] != '\n' {
			prefix = "\n"
		}
	} else {
		if insertAt > 0 && source[insertAt-1] != '\n' {
			prefix = "\n"
		}
	}
	insertText := prefix + note + "\n"
	return source[:insertAt] + insertText + source[insertAt:], nil
}

// CyclicTimerPresets lists the standard wet-lab wash / incubation presets.
var CyclicTimerPresets = []string{"3×5m", "3×10m", "10m", "过夜→09:00"}

// ApplyPreset configures ct to a named wet-lab preset relative to now.
func (ct *CyclicTimerState) ApplyPreset(preset string, now time.Time) {
	p := strings.TrimSpace(preset)
	ct.Status = "idle"
	ct.ElapsedSec = 0
	ct.CurrentCycle = 1
	ct.StartedAt = time.Time{}
	ct.OvernightTargetHHMM = ""
	switch p {
	case "3×5m":
		ct.Label = "3×5m"
		ct.TotalCycles = 3
		ct.DurationSec = 5 * 60
	case "3×10m":
		ct.Label = "3×10m"
		ct.TotalCycles = 3
		ct.DurationSec = 10 * 60
	case "10m":
		ct.Label = "10m"
		ct.TotalCycles = 1
		ct.DurationSec = 10 * 60
	case "过夜→09:00":
		ct.Label = "过夜→09:00"
		ct.TotalCycles = 1
		ct.OvernightTargetHHMM = "09:00"
		target := time.Date(now.Year(), now.Month(), now.Day(), 9, 0, 0, 0, now.Location())
		if !target.After(now) {
			target = target.Add(24 * time.Hour)
		}
		sec := int(target.Sub(now).Seconds())
		if sec < 60 {
			sec = 60
		}
		ct.DurationSec = sec
	default:
		ct.Label = "3×10m"
		ct.TotalCycles = 3
		ct.DurationSec = 10 * 60
	}
}

// ToggleRun toggles running/paused while preserving ElapsedSec.
func (ct *CyclicTimerState) ToggleRun(now time.Time) {
	if ct.TotalCycles < 1 {
		ct.TotalCycles = 1
	}
	if ct.CurrentCycle < 1 {
		ct.CurrentCycle = 1
	}
	if ct.Status == "running" {
		if !ct.StartedAt.IsZero() {
			if d := int(now.Sub(ct.StartedAt).Seconds()); d > 0 {
				ct.ElapsedSec += d
			}
		}
		ct.StartedAt = time.Time{}
		ct.Status = "paused"
		return
	}
	if ct.Status == "completed" {
		ct.CurrentCycle = 1
		ct.ElapsedSec = 0
	}
	ct.StartedAt = now
	ct.Status = "running"
}

// AdvanceCycle advances the cyclic timer from 1/N -> 2/N -> ... -> N/N -> completed.
// It returns true if the timer is still active (advanced to next cycle), or false
// if all cycles have now completed.
func (ct *CyclicTimerState) AdvanceCycle() bool {
	if ct.TotalCycles < 1 {
		ct.TotalCycles = 1
	}
	ct.ElapsedSec = 0
	ct.StartedAt = time.Time{}
	if ct.CurrentCycle < ct.TotalCycles {
		ct.CurrentCycle++
		if ct.Status == "running" || ct.Status == "completed" {
			ct.Status = "paused"
		}
		return true
	}
	ct.Status = "completed"
	return false
}

// Reset returns the cyclic timer to cycle 1, idle, 0 elapsed.
func (ct *CyclicTimerState) Reset() {
	ct.CurrentCycle = 1
	ct.ElapsedSec = 0
	ct.StartedAt = time.Time{}
	ct.Status = "idle"
}

// RemainingSec returns seconds left in the current cycle at time now.
func (ct *CyclicTimerState) RemainingSec(now time.Time) int {
	el := ct.ElapsedSec
	if ct.Status == "running" && !ct.StartedAt.IsZero() {
		if d := int(now.Sub(ct.StartedAt).Seconds()); d > 0 {
			el += d
		}
	}
	rem := ct.DurationSec - el
	if rem < 0 {
		return 0
	}
	return rem
}

// FormatPill returns the concise pill text shown in the step header.
func (ct *CyclicTimerState) FormatPill(now time.Time) string {
	if ct == nil {
		return ""
	}
	rem := ct.RemainingSec(now)
	mm := rem / 60
	ss := rem % 60
	hh := rem / 3600
	var clk string
	if hh > 0 {
		clk = fmt.Sprintf("%02d:%02d:%02d", hh, (rem%3600)/60, ss)
	} else {
		clk = fmt.Sprintf("%02d:%02d", mm, ss)
	}
	if ct.OvernightTargetHHMM != "" && ct.Status == "idle" {
		return "过夜→" + ct.OvernightTargetHHMM
	}
	if ct.TotalCycles > 1 {
		return fmt.Sprintf("%d/%d · %s", ct.CurrentCycle, ct.TotalCycles, clk)
	}
	return clk
}

// FormatSummary returns the popover header formula (e.g. "3 × 10 min").
func (ct *CyclicTimerState) FormatSummary() string {
	if ct == nil {
		return ""
	}
	if ct.OvernightTargetHHMM != "" {
		return "过夜 → " + ct.OvernightTargetHHMM
	}
	mins := ct.DurationSec / 60
	if mins < 1 {
		mins = 1
	}
	if ct.TotalCycles > 1 {
		return fmt.Sprintf("%d × %d min", ct.TotalCycles, mins)
	}
	return fmt.Sprintf("%d min", mins)
}

func cyclicTimerFromModule(data map[string]any) *CyclicTimerState {
	if data == nil {
		return nil
	}
	mode := strings.ToLower(strings.TrimSpace(textValue(data, "mode")))
	cycles := int(numOrZero(data["rounds"]))
	if cycles < 1 {
		cycles = 1
	}
	cur := int(numOrZero(data["round_index"])) + 1
	if cur < 1 {
		cur = 1
	}
	if cur > cycles {
		cur = cycles
	}
	durSec := 600
	lbl := ""
	if durMin, ok := durationMinutesFromQuantity(data["duration"]); ok && durMin > 0 {
		durSec = int(math.Round(durMin * 60))
	}
	if phases := mapSlice(data["phases"]); len(phases) > 0 {
		if pd, ok := durationMinutesFromQuantity(phases[0]["duration"]); ok && pd > 0 {
			durSec = int(math.Round(pd * 60))
		}
		if pname := strings.TrimSpace(textValue(phases[0], "name")); pname != "" {
			lbl = pname
		}
	}
	status := firstNonEmpty(strings.ToLower(textValue(data, "status")), "idle")
	el := int(numOrZero(data["elapsed_sec"]))
	var started time.Time
	if status == "running" {
		if raw := strings.TrimSpace(textValue(data, "started_at")); raw != "" {
			if t, err := time.Parse(time.RFC3339, raw); err == nil {
				started = t
			}
		}
	}
	targetTime := ""
	if mode == "window" {
		anchor := strings.TrimSpace(textValue(data, "anchor"))
		sw := strings.TrimSpace(textValue(data, "schedule_window"))
		if strings.HasPrefix(sw, "overnight:") {
			targetTime = strings.TrimSpace(strings.TrimPrefix(sw, "overnight:"))
		} else if anchor != "" && strings.Contains(anchor, ":") {
			targetTime = anchor
		}
		if targetTime != "" {
			lbl = "过夜→" + targetTime
		} else if t := strings.TrimSpace(textValue(data, "title")); t != "" {
			lbl = t
		}
	}
	if lbl == "" {
		if cycles > 1 {
			lbl = fmt.Sprintf("%d×%dm", cycles, durSec/60)
		} else {
			lbl = fmt.Sprintf("%dm", durSec/60)
		}
	}
	return &CyclicTimerState{
		Label:               lbl,
		TotalCycles:         cycles,
		CurrentCycle:        cur,
		DurationSec:         durSec,
		ElapsedSec:          el,
		Status:              status,
		StartedAt:           started,
		OvernightTargetHHMM: targetTime,
	}
}

func (ct *CyclicTimerState) toModulePatch() map[string]any {
	durMin := math.Round((float64(ct.DurationSec)/60.0)*100) / 100
	if durMin < 1 {
		durMin = 1
	}
	totalCycles := ct.TotalCycles
	if totalCycles < 1 {
		totalCycles = 1
	}
	roundIdx := ct.CurrentCycle - 1
	if roundIdx < 0 {
		roundIdx = 0
	}
	if roundIdx >= totalCycles {
		roundIdx = totalCycles - 1
	}
	status := strings.TrimSpace(ct.Status)
	if status == "" {
		status = "idle"
	}
	patch := map[string]any{
		"status":      status,
		"elapsed_sec": ct.ElapsedSec,
		"duration":    map[string]any{"value": durMin, "unit": "min"},
	}
	switch {
	case strings.TrimSpace(ct.OvernightTargetHHMM) != "":
		target := strings.TrimSpace(ct.OvernightTargetHHMM)
		patch["mode"] = "window"
		patch["title"] = firstNonEmpty(strings.TrimSpace(ct.Label), "过夜→"+target)
		patch["anchor"] = target
		patch["schedule_window"] = "overnight:" + target
		patch["rounds"] = 1
		patch["round_index"] = 0
		patch["phase_index"] = 0
		patch["phases"] = []any{}
	case totalCycles > 1:
		phaseName := firstNonEmpty(strings.TrimSpace(ct.Label), fmt.Sprintf("%d×%dm", totalCycles, int(math.Round(durMin))))
		patch["mode"] = "cycle"
		patch["rounds"] = totalCycles
		patch["round_index"] = roundIdx
		patch["phase_index"] = 0
		patch["anchor"] = ""
		patch["schedule_window"] = ""
		patch["phases"] = []any{
			map[string]any{
				"name":     phaseName,
				"duration": map[string]any{"value": durMin, "unit": "min"},
			},
		}
	default:
		patch["mode"] = "countdown"
		patch["rounds"] = 1
		patch["round_index"] = 0
		patch["phase_index"] = 0
		patch["anchor"] = ""
		patch["schedule_window"] = ""
		patch["phases"] = []any{}
	}
	if status == "running" && !ct.StartedAt.IsZero() {
		patch["started_at"] = ct.StartedAt.UTC().Format(time.RFC3339)
	} else {
		patch["started_at"] = ""
	}
	return patch
}

var reTimerSlugInvalid = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

// UpsertStepCyclicTimerInSource persists a cyclic timer state into the target
// step's AsterML source. If the step already owns a `timer` module it is updated
// in place; otherwise a new valid `timer` block is inserted inside that step's
// scope so the timer survives reload and mobile sync.
func UpsertStepCyclicTimerInSource(source string, doc *Document, stepID string, ct *CyclicTimerState) (nextSource, timerID string, err error) {
	if ct == nil {
		return source, "", fmt.Errorf("cyclic timer state is nil")
	}
	if strings.TrimSpace(stepID) == "" {
		return source, "", fmt.Errorf("empty step id")
	}
	if doc == nil || doc.Source != source {
		parsed, pErr := Parse(source)
		if pErr != nil {
			return source, "", pErr
		}
		doc = parsed
	}
	tree := ParseStepTree(source, doc)
	if tree == nil {
		return source, "", fmt.Errorf("failed to parse step tree")
	}
	sn := tree.ByID[stepID]
	if sn == nil {
		return source, "", fmt.Errorf("step %q not found", stepID)
	}
	for _, oid := range sn.OwnedModuleIDs {
		if om := findModuleByID(doc, oid); om != nil && om.Kind == "timer" {
			updated, uErr := doc.UpdateModule(om.ID, ct.toModulePatch())
			if uErr != nil {
				return source, om.ID, uErr
			}
			return updated, om.ID, nil
		}
	}
	slug := strings.Trim(reTimerSlugInvalid.ReplaceAllString(strings.ToLower(sn.ID), "-"), "-")
	if slug == "" {
		slug = "step"
	}
	tmID := EnsureUniqueBlockID(doc, "timer-"+slug)
	title := strings.TrimSpace(sn.Title)
	if title == "" {
		title = "连环计时器"
	} else {
		title = title + " 计时"
	}
	mod := map[string]any{
		"kind":   "timer",
		"id":     tmID,
		"schema": 1,
		"title":  title,
	}
	for k, val := range ct.toModulePatch() {
		mod[k] = val
	}
	insertAt := sn.ScopeEnd
	if insertAt < sn.LineEnd || insertAt > len(source) {
		insertAt = sn.LineEnd
	}
	if insertAt > len(source) {
		insertAt = len(source)
	}
	nextSrc, createdID, insErr := InsertTopLevelModuleInSource(source, insertAt, mod)
	if insErr != nil {
		return source, "", insErr
	}
	return nextSrc, createdID, nil
}

// ApplyStepCyclicTimer applies a preset to stepID, updates in-memory timer state,
// and persists a real `timer` module into `.md` source via OnChange/OnUpdateModule.
func (v *View) ApplyStepCyclicTimer(stepID, preset string, now time.Time) (string, error) {
	if v == nil || v.Doc == nil {
		return "", fmt.Errorf("document not loaded")
	}
	tree := ParseStepTree(v.Doc.Source, v.Doc)
	if tree == nil || tree.ByID[stepID] == nil {
		return "", fmt.Errorf("step %q not found", stepID)
	}
	sn := tree.ByID[stepID]
	if v.stepCyclicTimers == nil {
		v.stepCyclicTimers = map[string]*CyclicTimerState{}
	}
	st := v.stepCyclicTimers[sn.ID]
	if st == nil {
		st = &CyclicTimerState{}
		v.stepCyclicTimers[sn.ID] = st
	}
	st.ApplyPreset(preset, now)
	if tmID, _ := v.stepTimerModule(sn); tmID != "" {
		v.emitAnyModuleEdit(tmID, st.toModulePatch())
		return tmID, nil
	}
	nextSrc, createdID, err := UpsertStepCyclicTimerInSource(v.Doc.Source, v.Doc, sn.ID, st)
	if err != nil {
		return "", err
	}
	if updated, pErr := Parse(nextSrc); pErr == nil {
		v.Doc = updated
	}
	if v.OnChange != nil {
		v.OnChange(nextSrc)
	}
	v.invalidate()
	return createdID, nil
}

// ExtractStepReagentRefs discovers all inline pantry reagent mentions and module
// pantry_code references within a single step's scope.
func ExtractStepReagentRefs(source string, sn *StepNode, doc *Document) []stepReagentRef {
	if sn == nil {
		return nil
	}
	var out []stepReagentRef
	seen := map[string]bool{}
	add := func(code, label string) {
		code = strings.TrimSpace(code)
		label = strings.TrimSpace(label)
		if code == "" && label == "" {
			return
		}
		if code == "" {
			code = label
		}
		if label == "" {
			label = code
		}
		key := strings.ToLower(code)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, stepReagentRef{Code: code, Label: label})
	}

	if sn.LineStart >= 0 && sn.ScopeEnd <= len(source) && sn.ScopeEnd > sn.LineStart {
		scope := source[sn.LineStart:sn.ScopeEnd]
		for _, m := range rePantryLinkToken.FindAllStringSubmatch(scope, -1) {
			if len(m) < 3 {
				continue
			}
			rawLabel := m[1]
			rawCode := m[2]
			if dec, err := url.QueryUnescape(rawCode); err == nil && dec != "" {
				rawCode = dec
			}
			add(rawCode, rawLabel)
		}
	}
	if doc != nil {
		for _, oid := range sn.OwnedModuleIDs {
			om := findModuleByID(doc, oid)
			if om == nil {
				continue
			}
			if rows := mapSlice(om.Data["rows"]); len(rows) > 0 {
				for _, rm := range rows {
					pc := textValue(rm, "pantry_code")
					if pc != "" {
						lbl := firstNonEmpty(textValue(rm, "reagent"), textValue(rm, "name"), textValue(rm, "label"), pc)
						add(pc, lbl)
					}
				}
			}
		}
	}
	return out
}

func (v *View) stepTimerModule(sn *StepNode) (string, map[string]any) {
	if v == nil || v.Doc == nil || sn == nil {
		return "", nil
	}
	for _, oid := range sn.OwnedModuleIDs {
		if om := findModuleByID(v.Doc, oid); om != nil && om.Kind == "timer" {
			return om.ID, om.Data
		}
	}
	return "", nil
}

func (v *View) ensureStepCyclicTimer(sn *StepNode) *CyclicTimerState {
	if v.stepCyclicTimers == nil {
		v.stepCyclicTimers = map[string]*CyclicTimerState{}
	}
	// Always sync from canonical document timer module so split-screen ModeEdit / ModeLab never drift.
	if _, data := v.stepTimerModule(sn); data != nil {
		ct := cyclicTimerFromModule(data)
		v.stepCyclicTimers[sn.ID] = ct
		return ct
	}
	if ct, ok := v.stepCyclicTimers[sn.ID]; ok && ct != nil {
		return ct
	}
	return nil
}

func (v *View) lookupReagentCapsule(codeOrLabel string) (ReagentCapsuleInfo, bool) {
	key := strings.TrimSpace(codeOrLabel)
	if key == "" {
		return ReagentCapsuleInfo{}, false
	}
	if v.LookupPantryReagent != nil {
		if info, ok := v.LookupPantryReagent(key); ok {
			return info, true
		}
	}
	for _, it := range v.PantryCompletionItems {
		if strings.EqualFold(it.LabelCode, key) || strings.EqualFold(it.ID, key) || strings.EqualFold(it.Name, key) {
			return ReagentCapsuleInfo{
				ID:        it.ID,
				Name:      it.Name,
				LabelCode: it.LabelCode,
				Location:  it.Location,
				Status:    it.Status,
				Operator:  v.DefaultOperator,
			}, true
		}
	}
	if loc, ok := v.PantryLocationMap[key]; ok {
		return ReagentCapsuleInfo{
			Name:      key,
			LabelCode: key,
			Location:  loc,
			Operator:  v.DefaultOperator,
		}, true
	}
	return ReagentCapsuleInfo{}, false
}

// OpenReagentCapsule opens the inline reagent capsule popover anchored to stepID
// (or the first step referencing code when stepID is empty).
func (v *View) OpenReagentCapsule(stepID, code string) bool {
	if v == nil || strings.TrimSpace(code) == "" {
		return false
	}
	targetStep := strings.TrimSpace(stepID)
	if targetStep == "" && v.Doc != nil {
		if tree := CachedParseStepTree(v.Doc.Source, v.Doc, -1); tree != nil {
			for _, sn := range tree.Flat {
				if sn.SourceKind != "heading" {
					continue
				}
				refs := ExtractStepReagentRefs(v.Doc.Source, sn, v.Doc)
				for _, r := range refs {
					if strings.EqualFold(r.Code, code) || strings.EqualFold(r.Label, code) {
						targetStep = sn.ID
						break
					}
				}
				if targetStep != "" {
					break
				}
			}
			if targetStep == "" && len(tree.Roots) > 0 {
				targetStep = tree.Roots[0].ID
			}
		}
	}
	if targetStep == "" {
		return false
	}
	if v.openReagentStepID == targetStep && strings.EqualFold(v.openReagentCode, code) {
		v.openReagentStepID = ""
		v.openReagentCode = ""
	} else {
		v.openReagentStepID = targetStep
		v.openReagentCode = code
		v.closeStepSchedulePopover("")
		v.openTimerStepID = ""
	}
	v.invalidate()
	return true
}

func (v *View) renderStepCycleDots(tok theme.Tokens, ct *CyclicTimerState, activePill bool) {
	if ct == nil || ct.TotalCycles <= 1 {
		ui.Icon(lucide.Timer()).Style(style.Width(float32(tok.TextMeta)), style.Height(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
		return
	}
	n := ct.TotalCycles
	if n > 6 {
		n = 6
	}
	fillCol := tok.Accent
	ringCol := tok.BorderStrong
	if activePill {
		fillCol = tok.AccentText
		ringCol = tok.AccentText.Alpha(0.55)
	}
	ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
		for i := 1; i <= n; i++ {
			filled := ct.Status == "completed" || i <= ct.CurrentCycle
			bg := style.Transparent
			bw := float32(1)
			bc := ringCol
			if filled {
				bg = fillCol
				bw = 0
				bc = style.Transparent
			}
			ui.Box().Style(
				style.Width(float32(tok.Spacing4)+float32(tok.Spacing4)/2),
				style.Height(float32(tok.Spacing4)+float32(tok.Spacing4)/2),
				style.Radius(float32(tok.PillRadius)),
				style.Background(bg),
				style.BorderWidth(bw),
				style.BorderColor(bc),
			)
		}
	})
}

func (v *View) stepScheduleSignal(stepID string) *ui.Signal[bool] {
	if v.stepScheduleOpenSig == nil {
		v.stepScheduleOpenSig = map[string]*ui.Signal[bool]{}
	}
	sig := v.stepScheduleOpenSig[stepID]
	if sig == nil {
		sig = ui.NewSignal(v.openDayOffsetStepID == stepID || v.openStepDurModeID == stepID)
		v.stepScheduleOpenSig[stepID] = sig
	}
	return sig
}

func (v *View) openStepSchedulePopover(stepID string, focusDur bool) {
	if v == nil || strings.TrimSpace(stepID) == "" {
		return
	}
	for id, sig := range v.stepScheduleOpenSig {
		if id != stepID && sig != nil && sig.Peek() {
			sig.Set(false)
		}
	}
	if focusDur {
		v.openStepDurModeID = stepID
		v.openDayOffsetStepID = ""
	} else {
		v.openDayOffsetStepID = stepID
		v.openStepDurModeID = ""
	}
	v.openTimerStepID = ""
	v.openReagentStepID = ""
	v.stepScheduleSignal(stepID).Set(true)
	v.invalidate()
}

func (v *View) closeStepSchedulePopover(stepID string) {
	if v == nil {
		return
	}
	if stepID == "" || v.openDayOffsetStepID == stepID {
		v.openDayOffsetStepID = ""
	}
	if stepID == "" || v.openStepDurModeID == stepID {
		v.openStepDurModeID = ""
	}
	if stepID == "" {
		for _, sig := range v.stepScheduleOpenSig {
			if sig != nil && sig.Peek() {
				sig.Set(false)
			}
		}
	} else if sig := v.stepScheduleOpenSig[stepID]; sig != nil && sig.Peek() {
		sig.Set(false)
	}
	v.invalidate()
}

// OpenStepSchedulePopover programmatically opens the floating step timing/day-offset micro-popover for stepID.
func (v *View) OpenStepSchedulePopover(stepID string, focusDur bool) {
	v.openStepSchedulePopover(stepID, focusDur)
}

// CloseStepSchedulePopover closes any open step timing/day-offset micro-popover (or a specific stepID).
func (v *View) CloseStepSchedulePopover(stepID string) {
	v.closeStepSchedulePopover(stepID)
}

func (v *View) renderStepHeaderGeometricPills(tok theme.Tokens, sn *StepNode, writable bool) {
	if sn == nil {
		return
	}
	now := time.Now()
	dayLbl := FormatStepDayBadge(sn)
	hasSched := stepHasExplicitSchedule(sn)
	dayOpen := v.openDayOffsetStepID == sn.ID
	durModeLbl := FormatStepDurationModeBadge(sn)
	hasDurMode := stepHasAnyDurOrMode(sn)
	isInferredOnly := (sn.DurationInferred && !sn.ExplicitDuration) || (sn.InferredOvernight && !sn.ExplicitDuration)
	durOpen := v.openStepDurModeID == sn.ID
	ct := v.ensureStepCyclicTimer(sn)
	tmOpen := v.openTimerStepID == sn.ID
	isHovered := v.hoveredStepID == sn.ID
	isFocused := v.activeFocusStepID == sn.ID
	anySchedOpen := dayOpen || durOpen

	// Capsule 1: 跨天 / 时刻 (sparse secondary override; only permanently shown when explicitly set, else whispers on hover)
	if hasSched || dayOpen || isHovered {
		lblText := dayLbl
		dayBg := tok.AccentSoftBg
		dayFg := tok.Accent
		if !hasSched && !dayOpen {
			if sn.IsStepTag {
				lblText = "+ 排期"
			} else {
				lblText = "D+"
			}
			dayBg = style.Transparent
			dayFg = tok.TextMuted
		}
		dayBtn := ui.ButtonBase().Key("step-day-pill:"+sn.ID).
			Style(
				style.Height(float32(tok.Spacing20)),
				style.Padding(0, float32(tok.Spacing8)),
				style.Radius(float32(tok.PillRadius)),
				style.Background(dayBg),
				style.BorderWidth(0),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.NoShrink(true),
				style.Hover(style.Background(tok.GhostHover)),
				ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
			).
			Label("时间 " + lblText)
		theme.ApplyTactilePress(dayBtn)
		dayBtn.Children(func() {
			ui.Text(lblText).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.FontFeatures("tnum"), style.TextColor(dayFg), style.SingleLine(true))
		})
		if !anySchedOpen {
			components.Tooltip(dayBtn, "设置跨天或固定时刻（默认顺延上步）")
		}
		dayBtn.OnClick(func() {
			if !writable {
				return
			}
			if v.openDayOffsetStepID == sn.ID {
				v.closeStepSchedulePopover(sn.ID)
			} else {
				v.openStepSchedulePopover(sn.ID, false)
			}
		})
	}

	// Capsule 2: 时长 / 模式 (primary signal: auto-inferred from prose with delicate dashed outline,
	// solid fill when explicitly overridden, or quiet dashed ghost slot when focused on an untimed step)
	if hasDurMode || durOpen || (sn.IsStepTag && (isHovered || isFocused)) {
		lblText := durModeLbl
		durBg := tok.Elevated
		durFg := tok.TextMuted
		drawDashed := false
		dashCol := tok.Border.Alpha(0.85)
		if hasDurMode {
			if sn.Mode == ActionWait || sn.InferredOvernight || durOpen {
				durFg = tok.Accent
				if isInferredOnly && !durOpen {
					durBg = style.Transparent
					drawDashed = true
					dashCol = tok.Accent.Alpha(0.48)
				} else {
					durBg = tok.AccentSoftBg
				}
			} else if isInferredOnly && !durOpen {
				durBg = style.Transparent
				durFg = tok.TextMuted
				drawDashed = true
				dashCol = tok.BorderStrong.Alpha(0.65)
			}
		} else if !durOpen {
			lblText = "时长"
			if isHovered {
				lblText = "+ 时长"
			}
			durBg = style.Transparent
			durFg = tok.TextMuted.Alpha(0.75)
			drawDashed = true
			dashCol = tok.Border.Alpha(0.72)
		}
		durBtn := ui.ButtonBase().Key("step-dur-pill:"+sn.ID).
			Style(
				style.Height(float32(tok.Spacing20)),
				style.Padding(0, float32(tok.Spacing8)),
				style.Radius(float32(tok.PillRadius)),
				style.Background(durBg),
				style.BorderWidth(0),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.NoShrink(true),
				style.Hover(style.Background(tok.GhostHover)),
				ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
			).
			Label("时长 " + lblText)
		if drawDashed {
			cDash := dashCol
			rad := float32(tok.PillRadius)
			durBtn.Draw(func(p *ui.Painter, r ui.Rect) {
				if r.W > 4 && r.H > 4 {
					p.StrokeDashed(ui.Rect{X: r.X + 0.5, Y: r.Y + 0.5, W: r.W - 1, H: r.H - 1}, cDash, rad, 1.0)
				}
			})
		}
		theme.ApplyTactilePress(durBtn)
		durBtn.Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
				if hasDurMode {
					if sn.Mode == ActionWait || sn.InferredOvernight {
						ui.Icon(lucide.Hourglass()).Style(style.Width(float32(tok.IconSm)-1), style.Height(float32(tok.IconSm)-1), style.TextColor(durFg), style.NoShrink(true))
					} else if sn.Mode == ActionHandsOn || sn.Mode == ActionActive {
						ui.Icon(lucide.Hand()).Style(style.Width(float32(tok.IconSm)-1), style.Height(float32(tok.IconSm)-1), style.TextColor(durFg), style.NoShrink(true))
					}
				} else {
					ui.Icon(lucide.Clock()).Style(style.Width(float32(tok.IconSm)-1), style.Height(float32(tok.IconSm)-1), style.TextColor(durFg), style.NoShrink(true))
				}
				ui.Text(lblText).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.FontFeatures("tnum"), style.TextColor(durFg), style.SingleLine(true))
			})
		})
		if !anySchedOpen {
			tip := "设置时长与操作模式"
			if hasDurMode && isInferredOnly {
				if sn.InferredHandsOnSec > 0 && sn.InferredWaitSec > 0 {
					tip = fmt.Sprintf("正文自动识别：人工 %s · 孵育 %s（点击可手动覆盖）",
						FormatDurationCompact(time.Duration(sn.InferredHandsOnSec)*time.Second),
						FormatDurationCompact(time.Duration(sn.InferredWaitSec)*time.Second))
				} else {
					tip = "从步骤正文自动识别（点击可手动覆盖）"
				}
			} else if !hasDurMode {
				tip = "正文写时长将自动识别，或点击设定"
			}
			components.Tooltip(durBtn, tip)
		}
		durBtn.OnClick(func() {
			if !writable {
				return
			}
			if v.openStepDurModeID == sn.ID {
				v.closeStepSchedulePopover(sn.ID)
			} else {
				v.openStepSchedulePopover(sn.ID, true)
			}
		})
	}

	// Keep cyclic timer pill when already active/attached or for legacy non-<step> headers on hover.
	if ct != nil || tmOpen || (!sn.IsStepTag && isHovered) {
		tmBg := style.Transparent
		tmFg := tok.TextMuted
		if ct != nil && ct.Status == "running" {
			tmBg = tok.AccentSoftBg
			tmFg = tok.Accent
		} else if ct != nil || tmOpen {
			tmBg = tok.Elevated
			tmFg = tok.TextMuted
		}
		tmBtn := ui.ButtonBase().Key("step-timer-pill:"+sn.ID).
			Style(
				style.Height(float32(tok.Spacing20)),
				style.Padding(0, float32(tok.Spacing8)),
				style.Radius(float32(tok.PillRadius)),
				style.Background(tmBg),
				style.BorderWidth(0),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.NoShrink(true),
				style.Hover(style.Background(tok.GhostHover)),
				ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
			).
			Label("连环计时器")
		theme.ApplyTactilePress(tmBtn)
		tmBtn.Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				v.renderStepCycleDots(tok, ct, false)
				if ct != nil {
					ui.Text(ct.FormatPill(now)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.FontFeatures("tnum"), style.TextColor(tmFg), style.SingleLine(true))
				}
			})
		})
		if !tmOpen {
			components.Tooltip(tmBtn, "连环计时器（3×5m / 3×10m / 10m / 过夜→09:00）")
		}
		tmBtn.OnClick(func() {
			if v.openTimerStepID == sn.ID {
				v.openTimerStepID = ""
			} else {
				v.closeStepSchedulePopover("")
				v.openTimerStepID = sn.ID
				v.openReagentStepID = ""
			}
			v.invalidate()
		})
	}
}

// FormatStepDayTargetPreview returns an absolute target calendar date preview
// for a step Day +N transition when scheduledDate (YYYY-MM-DD) is valid.
func FormatStepDayTargetPreview(scheduledDate string, curDay, targetDay int) string {
	baseStr := NormalizeDateYMD(scheduledDate)
	if baseStr == "" {
		return ""
	}
	base, err := time.Parse("2006-01-02", baseStr)
	if err != nil {
		return ""
	}
	if curDay < 0 {
		curDay = 0
	}
	if targetDay < 0 {
		targetDay = 0
	}
	curDate := base.AddDate(0, 0, curDay).Format("2006-01-02")
	tgtDate := base.AddDate(0, 0, targetDay).Format("2006-01-02")
	return fmt.Sprintf("D%d · %s → D%d · %s", curDay, curDate, targetDay, tgtDate)
}

func (v *View) renderStepDayOffsetPopover(tok theme.Tokens, sn *StepNode) {
	v.renderStepSchedulePopoverBody(tok, sn)
}

func (v *View) renderStepDurModePopover(tok theme.Tokens, sn *StepNode) {
	v.renderStepSchedulePopoverBody(tok, sn)
}

// parseStepScheduleQuickInput parses a single-line natural schedule entry such as
// "D3 14:00", "D7", "14:30", or "" (clear).
func parseStepScheduleQuickInput(raw string, curDay int) (day int, hhmm string, clearAll bool, errMsg string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, "", true, ""
	}
	parts := strings.Fields(strings.ReplaceAll(trimmed, "·", " "))
	day = curDay
	hasDay := false
	hasTime := false
	for _, tok := range parts {
		if strings.Contains(tok, ":") {
			hStr, mStr, ok := strings.Cut(tok, ":")
			h, errH := strconv.Atoi(strings.TrimSpace(hStr))
			m, errM := strconv.Atoi(strings.TrimSpace(mStr))
			if !ok || errH != nil || errM != nil || h < 0 || h > 23 || m < 0 || m > 59 {
				return 0, "", false, "格式如 D3 14:00 或 09:30"
			}
			hhmm = fmt.Sprintf("%02d:%02d", h, m)
			hasTime = true
			continue
		}
		dStr := strings.TrimPrefix(strings.TrimPrefix(strings.ToUpper(tok), "D"), "+")
		parsed, err := strconv.Atoi(dStr)
		if err != nil || parsed < 0 {
			return 0, "", false, "格式如 D3 14:00 或 09:30"
		}
		day = parsed
		hasDay = true
	}
	if !hasDay && !hasTime {
		return 0, "", false, "格式如 D3 14:00 或 09:30"
	}
	return day, hhmm, false, ""
}

// attachStepSchedulePopover binds a TRUE FLOATING anchored components.Popover to anchor.
// Instead of a heavy multi-section form, Time and Duration/Mode each open their own
// whisper-compact 2-row geometry-first micro-popover (~232px wide) with zero layout shift.
func (v *View) attachStepSchedulePopover(anchor ui.Element, tok theme.Tokens, sn *StepNode) {
	if sn == nil || v.Doc == nil || !anchor.Valid() {
		return
	}
	stepID := sn.ID
	openSig := v.stepScheduleSignal(stepID)
	wantOpen := v.openDayOffsetStepID == stepID || v.openStepDurModeID == stepID
	if wantOpen != openSig.Peek() {
		if c := ui.Current(); c != nil {
			target := wantOpen
			c.Post(func() {
				if openSig.Peek() != target {
					openSig.Set(target)
				}
			})
		}
	}
	ui.Watch(openSig.Get, func(nowOpen, prevOpen bool) {
		if prevOpen && !nowOpen {
			if v.openDayOffsetStepID == stepID {
				v.openDayOffsetStepID = ""
			}
			if v.openStepDurModeID == stepID {
				v.openStepDurModeID = ""
			}
		}
	})
	popW := float32(tok.Spacing48) * 5.0
	if v.MobileCompact {
		popW = float32(tok.Spacing48) * 5.2
	}
	isDurMode := v.openStepDurModeID == stepID
	components.Popover(anchor, openSig, func(panel ui.Element) {
		panel.Key("step-sched-popover:" + stepID).Style(
			style.Width(popW),
			style.Padding(float32(tok.Spacing8)),
			style.Gap(float32(tok.Spacing8)),
		)
		panel.Children(func() {
			if isDurMode && sn.IsStepTag {
				v.renderStepDurationMicroPopover(tok, sn)
			} else {
				v.renderStepScheduleMicroPopover(tok, sn)
			}
		})
	}, ui.Placement{Side: ui.SideBottom, Align: style.End, Offset: 6})
}

// renderStepSchedulePopoverBody renders the compact micro-popover for tests/helpers.
func (v *View) renderStepSchedulePopoverBody(tok theme.Tokens, sn *StepNode) {
	if sn != nil && v.openStepDurModeID == sn.ID && sn.IsStepTag {
		v.renderStepDurationMicroPopover(tok, sn)
		return
	}
	v.renderStepScheduleMicroPopover(tok, sn)
}

// renderStepScheduleMicroPopover renders a razor-thin 2-row geometry-first schedule control:
// Row 1: 5-node cross-day geometric ruler (`D0 ─ D1 ─ D3 ─ D7 ─ D14`)
// Row 2: Single natural input (`D3 14:00`, Enter commits) + whisper clear icon when set.
func (v *View) renderStepScheduleMicroPopover(tok theme.Tokens, sn *StepNode) {
	if sn == nil || v.Doc == nil {
		return
	}
	fm, _, _ := ScanFrontmatter(v.Doc.Source)
	scheduledDate := NormalizeDateYMD(fm.ScheduledDate)
	if v.stepDayTimeBuf == nil {
		v.stepDayTimeBuf = map[string]*string{}
	}
	buf, ok := v.stepDayTimeBuf[sn.ID]
	if !ok || buf == nil {
		var initParts []string
		if sn.DayOffset != nil && !sn.DayInherited {
			initParts = append(initParts, fmt.Sprintf("D%d", *sn.DayOffset))
		}
		if strings.TrimSpace(sn.FixedTimeHHMM) != "" {
			initParts = append(initParts, strings.TrimSpace(sn.FixedTimeHHMM))
		}
		initVal := strings.Join(initParts, " ")
		buf = &initVal
		v.stepDayTimeBuf[sn.ID] = buf
	}
	curDay := 0
	if sn.DayOffset != nil && *sn.DayOffset >= 0 {
		curDay = *sn.DayOffset
	}
	if v.stepDayPopErr == nil {
		v.stepDayPopErr = map[string]string{}
	}
	closePop := func() {
		delete(v.stepDayPopErr, sn.ID)
		v.closeStepSchedulePopover(sn.ID)
	}
	applyDay := func(nextDay int, nextTime string, autoClose bool) {
		if nextDay < 0 {
			nextDay = 0
		}
		d := nextDay
		if nextTime != "" {
			*buf = fmt.Sprintf("D%d %s", d, nextTime)
		} else {
			*buf = fmt.Sprintf("D%d", d)
		}
		nextSrc, err := UpdateStepDayOffsetInSource(v.Doc.Source, sn.ID, &d, nextTime)
		if err != nil {
			v.stepDayPopErr[sn.ID] = "更新排期失败"
			v.invalidate()
			return
		}
		delete(v.stepDayPopErr, sn.ID)
		if autoClose {
			v.closeStepSchedulePopover(sn.ID)
		}
		if v.OnChange != nil {
			v.OnChange(nextSrc)
		}
		v.invalidate()
	}
	clearSchedule := func() {
		if !sn.IsStepTag {
			return
		}
		*buf = ""
		delete(v.stepDayPopErr, sn.ID)
		nextSrc, err := UpdateStepTagAttrsInSource(v.Doc.Source, sn.ID, StepTagAttrPatch{
			SetDay:  true,
			Day:     nil,
			SetDate: true,
			Date:    "",
			SetAt:   true,
			At:      "",
		})
		if err != nil {
			v.stepDayPopErr[sn.ID] = "清除排期失败"
			v.invalidate()
			return
		}
		if v.OnChange != nil {
			v.OnChange(nextSrc)
		}
		v.closeStepSchedulePopover(sn.ID)
	}
	commitQuick := func() {
		day, hhmm, clearAll, errMsg := parseStepScheduleQuickInput(*buf, curDay)
		if errMsg != "" {
			v.stepDayPopErr[sn.ID] = errMsg
			v.invalidate()
			return
		}
		if clearAll {
			clearSchedule()
			return
		}
		applyDay(day, hhmm, true)
	}

	// Row 1: General sequential cadence controls (`接上步` · `次日` · `- D{n} +`) — zero hardcoded D1/D3/D7/D14 assumptions
	prevDay := 0
	if tree := CachedParseStepTree(v.Doc.Source, v.Doc, -1); tree != nil {
		for _, cand := range tree.Roots {
			if cand.ID == sn.ID {
				break
			}
			if cand.DayOffset != nil && *cand.DayOffset >= 0 {
				prevDay = *cand.DayOffset
			}
		}
	}
	nextDayVal := prevDay + 1
	isFollowPrev := sn.DayInherited || (sn.DayOffset == nil && sn.DateYMD == "")
	isNextDay := !isFollowPrev && sn.DayOffset != nil && *sn.DayOffset == nextDayVal

	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
		// 1) 接上步 (inherit previous step day / sequential)
		fpBg, fpFg := style.Transparent, tok.TextMuted
		if isFollowPrev {
			fpBg, fpFg = tok.SelectedRow, tok.Text
		}
		fpBtn := ui.ButtonBase().Key("step-day-follow:"+sn.ID).
			Style(
				style.Height(float32(tok.Spacing24)),
				style.Padding(0, float32(tok.Spacing8)),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(fpBg),
				style.Hover(style.Background(tok.GhostHover)),
				ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
			).Label("接上步")
		theme.ApplyTactilePress(fpBtn)
		fpBtn.Children(func() {
			ui.Text("接上步").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(fpFg), style.SingleLine(true))
		})
		fpBtn.OnClick(func() {
			if sn.IsStepTag {
				*buf = strings.TrimSpace(sn.FixedTimeHHMM)
				nextSrc, err := UpdateStepTagAttrsInSource(v.Doc.Source, sn.ID, StepTagAttrPatch{
					SetDay:  true,
					Day:     nil,
					SetDate: true,
					Date:    "",
				})
				if err == nil {
					if v.OnChange != nil {
						v.OnChange(nextSrc)
					}
					v.invalidate()
				}
			} else {
				applyDay(prevDay, sn.FixedTimeHHMM, false)
			}
		})

		// 2) 次日 (prevDay + 1)
		ndBg, ndFg := style.Transparent, tok.TextMuted
		if isNextDay {
			ndBg, ndFg = tok.SelectedRow, tok.Text
		}
		ndBtn := ui.ButtonBase().Key("step-day-next:"+sn.ID).
			Style(
				style.Height(float32(tok.Spacing24)),
				style.Padding(0, float32(tok.Spacing8)),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(ndBg),
				style.Hover(style.Background(tok.GhostHover)),
				ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
			).Label("次日")
		theme.ApplyTactilePress(ndBtn)
		ndBtn.Children(func() {
			ui.Text("次日").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(ndFg), style.SingleLine(true))
		})
		ndBtn.OnClick(func() {
			applyDay(nextDayVal, sn.FixedTimeHHMM, false)
		})

		ui.Box().Style(style.Grow(1))

		// 3) Compact `- D{n} +` numeric stepper
		ui.Row().Style(
			style.Height(float32(tok.Spacing24)),
			style.Padding(0, float32(tok.Spacing4)*0.5),
			style.Radius(float32(tok.ControlRadius)),
			style.Background(tok.Elevated),
			style.Align(style.Center),
			style.Gap(float32(tok.Spacing4)*0.5),
			style.NoShrink(true),
		).Children(func() {
			decBtn := ui.ButtonBase().Key("step-day-dec:"+sn.ID).
				Style(
					style.Width(float32(tok.Spacing20)),
					style.Height(float32(tok.Spacing20)),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Radius(float32(tok.ControlRadius)-1),
					style.Hover(style.Background(tok.GhostHover)),
				).Label("减一天")
			decBtn.Children(func() {
				ui.Icon(lucide.Minus()).Style(style.Width(float32(tok.IconSm)-2), style.Height(float32(tok.IconSm)-2), style.TextColor(tok.TextMuted))
			})
			decBtn.OnClick(func() {
				next := curDay - 1
				if next < 0 {
					next = 0
				}
				applyDay(next, sn.FixedTimeHHMM, false)
			})

			ui.Text(fmt.Sprintf("D%d", curDay)).Key("step-day-val:"+sn.ID).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.FontWeight(style.Semibold),
				style.FontFeatures("tnum"),
				style.TextColor(tok.Text),
				style.Padding(0, float32(tok.Spacing4)),
				style.SingleLine(true),
			)

			incBtn := ui.ButtonBase().Key("step-day-inc:"+sn.ID).
				Style(
					style.Width(float32(tok.Spacing20)),
					style.Height(float32(tok.Spacing20)),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Radius(float32(tok.ControlRadius)-1),
					style.Hover(style.Background(tok.GhostHover)),
				).Label("加一天")
			incBtn.Children(func() {
				ui.Icon(lucide.Plus()).Style(style.Width(float32(tok.IconSm)-2), style.Height(float32(tok.IconSm)-2), style.TextColor(tok.TextMuted))
			})
			incBtn.OnClick(func() {
				applyDay(curDay+1, sn.FixedTimeHHMM, false)
			})
		})
	})

	// Row 2: Single natural schedule input (`D3 14:00`, Enter commits) + subtle clear icon
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			qSig := stringSignalFromPtr(v, "step-day-time:"+sn.ID, buf)
			tb := components.TextBox(qSig, components.TextBoxOptions{Placeholder: "D3 14:00 或 09:30 · 回车"})
			tb.Style(style.Width(style.Fill))
			tb.OnSubmit(commitQuick)
			tb.OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEscape {
					closePop()
					return true
				}
				return false
			})
		})
		if sn.IsStepTag && stepHasExplicitSchedule(sn) {
			clr := compactIconButton(lucide.X(), "清除排期", components.ButtonGhost).Key("step-day-clear:" + sn.ID)
			clr.OnClick(clearSchedule)
		}
	})
	if errMsg := strings.TrimSpace(v.stepDayPopErr[sn.ID]); errMsg != "" {
		ui.Text(errMsg).Key("step-day-err:" + sn.ID).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.WarningText))
	} else if scheduledDate != "" && sn.DayOffset != nil {
		if base, err := time.Parse("2006-01-02", scheduledDate); err == nil {
			tgt := base.AddDate(0, 0, curDay).Format("2006-01-02")
			ui.Text(fmt.Sprintf("D%d · %s", curDay, tgt)).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
		}
	}
}

// renderStepDurationMicroPopover renders a razor-thin 2-row geometry-first duration & mode control:
// Row 1: 5 quick duration ticks (`15m · 30m · 1h · 2h · 过夜`, 1-click apply)
// Row 2: Single inline custom duration input + compact 2-icon `[ Hand 人工 | Hourglass 孵育 ]` switch.
func (v *View) renderStepDurationMicroPopover(tok theme.Tokens, sn *StepNode) {
	if sn == nil || v.Doc == nil {
		return
	}
	if v.stepDurCustomBuf == nil {
		v.stepDurCustomBuf = map[string]*string{}
	}
	durBuf, okDur := v.stepDurCustomBuf[sn.ID]
	if !okDur || durBuf == nil {
		initDur := sn.Duration
		if initDur == "" && sn.DurationMin > 0 {
			initDur = FormatDurationCompact(time.Duration(sn.DurationMin) * time.Minute)
		}
		durBuf = &initDur
		v.stepDurCustomBuf[sn.ID] = durBuf
	}
	if v.stepDurPopErr == nil {
		v.stepDurPopErr = map[string]string{}
	}
	closePop := func() {
		delete(v.stepDurPopErr, sn.ID)
		v.closeStepSchedulePopover(sn.ID)
	}
	applyDurPatch := func(patch StepTagAttrPatch, autoClose bool) {
		nextSrc, err := UpdateStepTagAttrsInSource(v.Doc.Source, sn.ID, patch)
		if err != nil {
			v.stepDurPopErr[sn.ID] = "格式如 30m / 1.5h"
			v.invalidate()
			return
		}
		delete(v.stepDurPopErr, sn.ID)
		if autoClose {
			v.closeStepSchedulePopover(sn.ID)
		}
		if v.OnChange != nil {
			v.OnChange(nextSrc)
		}
		v.invalidate()
	}
	commitDur := func() {
		rawDur := strings.TrimSpace(*durBuf)
		if rawDur != "" {
			if parsed, okP := ParseDurationString(rawDur); !okP || parsed <= 0 {
				v.stepDurPopErr[sn.ID] = "格式如 30m / 1.5h / 2d"
				v.invalidate()
				return
			}
		}
		applyDurPatch(StepTagAttrPatch{SetDuration: true, Duration: rawDur}, true)
	}

	// Row 1: Compact duration ticks (`15m · 30m · 1h · 2h · 过夜`)
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
		presets := []struct {
			label    string
			duration string
			mode     ActionKind
			setMode  bool
		}{
			{"15m", "15m", ActionUnspecified, false},
			{"30m", "30m", ActionUnspecified, false},
			{"1h", "1h", ActionUnspecified, false},
			{"2h", "2h", ActionUnspecified, false},
			{"过夜", "12h", ActionWait, true},
		}
		for _, pr := range presets {
			pr := pr
			active := (pr.duration == sn.Duration) || (sn.HasDuration && pr.label != "过夜" && FormatDurationCompact(time.Duration(sn.DurationMin)*time.Minute) == pr.duration) || (pr.label == "过夜" && sn.DurationMin == 720 && sn.Mode == ActionWait)
			bg, fg := style.Transparent, tok.TextMuted
			if active {
				bg, fg = tok.SelectedRow, tok.Text
			}
			chip := ui.ButtonBase().Key(fmt.Sprintf("step-dur-preset:%s:%s", sn.ID, pr.label)).
				Style(
					style.Grow(1),
					style.Height(float32(tok.Spacing24)),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(bg),
					style.Hover(style.Background(tok.GhostHover)),
					ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
				).Label(pr.label)
			theme.ApplyTactilePress(chip)
			chip.Children(func() {
				fw := style.Medium
				if active {
					fw = style.Semibold
				}
				ui.Text(pr.label).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(fw), style.FontFeatures("tnum"), style.TextColor(fg), style.SingleLine(true))
			})
			chip.OnClick(func() {
				*durBuf = pr.duration
				patch := StepTagAttrPatch{SetDuration: true, Duration: pr.duration}
				if pr.setMode {
					patch.SetMode = true
					patch.Mode = pr.mode
				}
				applyDurPatch(patch, true)
			})
		}
	})

	// Row 2: Quiet custom duration input + compact 2-icon `[ 人工 | 孵育 ]` mode toggle
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			durSig := stringSignalFromPtr(v, "step-dur-custom:"+sn.ID, durBuf)
			tb := components.TextBox(durSig, components.TextBoxOptions{Placeholder: "45m / 1.5h"})
			tb.Style(style.Width(style.Fill))
			tb.OnSubmit(commitDur)
			tb.OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEscape {
					closePop()
					return true
				}
				return false
			})
		})
		// Compact 2-state icon+label capsule switch (no separate form section!)
		ui.Row().Style(
			style.NoShrink(true),
			style.Padding(float32(tok.Spacing4)*0.5),
			style.Radius(float32(tok.ControlRadius)),
			style.Background(tok.Elevated),
			style.Gap(float32(tok.Spacing4)*0.5),
		).Children(func() {
			for _, mOpt := range []struct {
				short string
				label string
				icon  *ui.SVG
				mode  ActionKind
			}{
				{"人工", "人工操作", lucide.Hand(), ActionHandsOn},
				{"孵育", "等待孵育", lucide.Hourglass(), ActionWait},
			} {
				mOpt := mOpt
				active := sn.Mode == mOpt.mode || (mOpt.mode == ActionHandsOn && sn.Mode == ActionActive)
				bg, fg := style.Transparent, tok.TextMuted
				if active {
					bg, fg = tok.Surface, tok.Text
				}
				mBtn := ui.ButtonBase().Key(fmt.Sprintf("step-mode-btn:%s:%s", sn.ID, mOpt.mode)).
					Style(
						style.Height(float32(tok.Spacing24)),
						style.Padding(0, float32(tok.Spacing8)-2),
						style.Align(style.Center),
						style.Justify(style.Center),
						style.Gap(float32(tok.Spacing4)*0.5),
						style.Radius(float32(tok.ControlRadius)-1),
						style.Background(bg),
						ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
					).Label(mOpt.label)
				theme.ApplyTactilePress(mBtn)
				mBtn.Children(func() {
					ui.Icon(mOpt.icon).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(fg), style.NoShrink(true))
					ui.Text(mOpt.short).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(fg), style.SingleLine(true))
				})
				mBtn.OnClick(func() {
					applyDurPatch(StepTagAttrPatch{SetMode: true, Mode: mOpt.mode}, false)
				})
			}
		})
		if stepHasExplicitDurOrMode(sn) {
			clr := compactIconButton(lucide.X(), "清除时长", components.ButtonGhost).Key("step-dur-clear:" + sn.ID)
			clr.OnClick(func() {
				*durBuf = ""
				applyDurPatch(StepTagAttrPatch{
					SetDuration: true,
					Duration:    "",
					SetMode:     true,
					Mode:        ActionUnspecified,
				}, true)
			})
		}
	})
	if errMsg := strings.TrimSpace(v.stepDurPopErr[sn.ID]); errMsg != "" {
		ui.Text(errMsg).Key("step-dur-err:" + sn.ID).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.WarningText))
	}
}

func (v *View) renderCyclicTimerPopover(tok theme.Tokens, sn *StepNode) {
	if sn == nil {
		return
	}
	now := time.Now()
	ct := v.ensureStepCyclicTimer(sn)
	tmID, _ := v.stepTimerModule(sn)
	syncMod := func(state *CyclicTimerState) {
		if state == nil || v.ReadOnly {
			return
		}
		if tmID != "" {
			v.emitAnyModuleEdit(tmID, state.toModulePatch())
			return
		}
		if v.Doc == nil {
			return
		}
		nextSrc, createdID, err := UpsertStepCyclicTimerInSource(v.Doc.Source, v.Doc, sn.ID, state)
		if err != nil {
			return
		}
		tmID = createdID
		if updated, pErr := Parse(nextSrc); pErr == nil {
			v.Doc = updated
		}
		if v.OnChange != nil {
			v.OnChange(nextSrc)
		}
	}
	ensureActive := func() *CyclicTimerState {
		if v.stepCyclicTimers == nil {
			v.stepCyclicTimers = map[string]*CyclicTimerState{}
		}
		if v.stepCyclicTimers[sn.ID] == nil {
			st := &CyclicTimerState{}
			st.ApplyPreset("3×10m", time.Now())
			v.stepCyclicTimers[sn.ID] = st
		}
		return v.stepCyclicTimers[sn.ID]
	}

	c := ui.Current()
	var tickSig *ui.Signal[time.Time]
	if ct != nil && ct.Status == "running" {
		tickSig = ui.NewSignal(now)
		stopped := false
		ui.OnCleanup(func() { stopped = true })
		var sched func()
		sched = func() {
			if stopped {
				return
			}
			c.After(time.Second, func() {
				if stopped {
					return
				}
				tickSig.Set(time.Now())
				sched()
			})
		}
		sched()
	}

	tmPop := ui.Column().Key("step-timer-popover:"+sn.ID).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12)),
		style.Radius(float32(tok.PanelRadius)),
		style.Gap(float32(tok.Spacing8)),
	)
	theme.ApplyPanelGlass(tmPop, tok, 0.35)
	theme.ApplyTopLitBorder(tmPop, tok, 1)
	tmPop.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text("连环计时器").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
			ui.Spacer()
			summary := "未预设"
			if ct != nil {
				summary = ct.FormatSummary()
			}
			ui.Text(summary).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.FontFeatures("tnum"), style.TextColor(tok.DangerText))
		})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			for _, p := range CyclicTimerPresets {
				p := p
				active := ct != nil && ct.Label == p
				bg := tok.Elevated
				fg := tok.Text
				bc := tok.BorderSubtle
				if active {
					bg = tok.Accent
					fg = tok.AccentText
					bc = tok.Accent
				}
				chip := ui.ButtonBase().Key(fmt.Sprintf("step-tm-preset:%s:%s", sn.ID, p)).
					Style(
						style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						style.Radius(float32(tok.PillRadius)),
						style.Background(bg),
						style.BorderWidth(1),
						style.BorderColor(bc),
					).Label(p)
				theme.ApplyTactilePress(chip)
				chip.Children(func() {
					ui.Text(p).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.FontFeatures("tnum"), style.TextColor(fg), style.SingleLine(true))
				})
				chip.OnClick(func() {
					if v.ReadOnly {
						return
					}
					st := ensureActive()
					st.ApplyPreset(p, time.Now())
					syncMod(st)
					v.invalidate()
				})
			}
		})
		if ct != nil {
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				v.renderStepCycleDots(tok, ct, false)
				clockText := func() string {
					t := now
					if tickSig != nil {
						t = tickSig.Get()
					}
					return ct.FormatPill(t)
				}
				ui.Text(clockText).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.FontFeatures("tnum"), style.TextColor(tok.Text))
				ui.Spacer()
				runLbl := "开始"
				if ct.Status == "running" {
					runLbl = "暂停"
				} else if ct.Status == "completed" {
					runLbl = "重开"
				}
				runBtn := components.Button(runLbl, components.ButtonPrimary).Key("step-tm-run:"+sn.ID)
				runBtn.OnClick(func() {
					st := ensureActive()
					st.ToggleRun(time.Now())
					syncMod(st)
					v.invalidate()
				})
				if ct.TotalCycles > 1 && ct.Status != "completed" {
					nextBtn := components.Button("下一轮", components.ButtonSecondary).Key("step-tm-next:"+sn.ID)
					nextBtn.OnClick(func() {
						st := ensureActive()
						st.AdvanceCycle()
						syncMod(st)
						v.invalidate()
					})
				}
				resetBtn := components.Button("重置", components.ButtonGhost).Key("step-tm-reset:"+sn.ID)
				resetBtn.OnClick(func() {
					st := ensureActive()
					st.Reset()
					syncMod(st)
					v.invalidate()
				})
			})
		}
	})
}

func (v *View) renderStepReagentCapsules(tok theme.Tokens, sn *StepNode) {
	if v.Doc == nil || sn == nil {
		return
	}
	refs := ExtractStepReagentRefs(v.Doc.Source, sn, v.Doc)
	if len(refs) == 0 && v.openReagentStepID != sn.ID {
		return
	}
	if len(refs) > 0 {
		ui.Row().Key("step-reagent-strip:"+sn.ID).Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			for _, ref := range refs {
				ref := ref
				isOpen := v.openReagentStepID == sn.ID && strings.EqualFold(v.openReagentCode, ref.Code)
				bg := tok.Elevated
				fg := tok.Text
				bc := tok.BorderSubtle
				if isOpen {
					bg = tok.Accent
					fg = tok.AccentText
					bc = tok.Accent
				}
				pill := ui.ButtonBase().Key(fmt.Sprintf("step-rg-cap:%s:%s", sn.ID, ref.Code)).
					Style(
						style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						style.Radius(float32(tok.PillRadius)),
						style.Background(bg),
						style.BorderWidth(1),
						style.BorderColor(bc),
					).Label(ref.Label)
				theme.ApplyTactilePress(pill)
				pill.Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Box().Style(style.Width(float32(tok.Spacing4)+float32(tok.Spacing4)/2), style.Height(float32(tok.Spacing4)+float32(tok.Spacing4)/2), style.Radius(float32(tok.PillRadius)), style.Background(fg))
						ui.Text(ref.Label).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(fg), style.SingleLine(true))
						ui.Icon(lucide.ChevronDown()).Style(style.Width(float32(tok.TextMeta)), style.Height(float32(tok.TextMeta)), style.TextColor(fg))
					})
				})
				pill.OnClick(func() {
					if isOpen {
						v.openReagentStepID = ""
						v.openReagentCode = ""
					} else {
						v.openReagentStepID = sn.ID
						v.openReagentCode = ref.Code
						v.closeStepSchedulePopover("")
						v.openTimerStepID = ""
					}
					v.invalidate()
				})
			}
		})
	}
	if v.openReagentStepID == sn.ID && v.openReagentCode != "" {
		v.renderReagentCapsulePopover(tok, sn, v.openReagentCode)
	}
}

func (v *View) renderMiniBoxLocator(tok theme.Tokens, info ReagentCapsuleInfo) {
	if !info.HasBox || info.BoxRows <= 0 || info.BoxCols <= 0 {
		return
	}
	rows := info.BoxRows
	cols := info.BoxCols
	if rows > 5 {
		rows = 5
	}
	if cols > 10 {
		cols = 10
	}
	targetR, targetC, hasTarget := parseWellCoord(strings.ToUpper(strings.TrimSpace(info.BoxSlot)))
	ui.Column().Style(
		style.Padding(float32(tok.Spacing4)),
		style.Radius(float32(tok.ControlRadius)),
		style.Background(tok.Elevated),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
		style.Gap(float32(tok.Spacing4)/2),
		style.NoShrink(true),
	).Children(func() {
		for r := 0; r < rows; r++ {
			ui.Row().Style(style.Gap(float32(tok.Spacing4)/2)).Children(func() {
				for col := 1; col <= cols; col++ {
					bg := tok.Fill2
					if hasTarget && r == targetR && col == targetC {
						bg = tok.Accent
					}
					ui.Box().Style(
						style.Width(float32(tok.Spacing4)),
						style.Height(float32(tok.Spacing4)),
						style.Radius(float32(tok.ControlRadius)/4),
						style.Background(bg),
					)
				}
			})
		}
	})
}

func (v *View) renderReagentCapsulePopover(tok theme.Tokens, sn *StepNode, codeOrLabel string) {
	info, found := v.lookupReagentCapsule(codeOrLabel)
	if !found {
		info = ReagentCapsuleInfo{
			Name:      codeOrLabel,
			LabelCode: codeOrLabel,
			Operator:  v.DefaultOperator,
		}
	}
	key := sn.ID + ":" + codeOrLabel
	if v.reagentDeductQty == nil {
		v.reagentDeductQty = map[string]string{}
	}
	if v.reagentDeductCustom == nil {
		v.reagentDeductCustom = map[string]bool{}
	}
	if v.reagentDeductMsg == nil {
		v.reagentDeductMsg = map[string]string{}
	}
	if v.reagentDeductErr == nil {
		v.reagentDeductErr = map[string]string{}
	}
	if v.reagentDilRatio == nil {
		v.reagentDilRatio = map[string]*string{}
	}
	if v.reagentDilVol == nil {
		v.reagentDilVol = map[string]*string{}
	}
	if v.reagentDilUnit == nil {
		v.reagentDilUnit = map[string]*string{}
	}
	if v.reagentDeductQty[key] == "" {
		v.reagentDeductQty[key] = "5"
	}
	if v.reagentDilRatio[key] == nil {
		def := "1000"
		v.reagentDilRatio[key] = &def
	}
	if v.reagentDilVol[key] == nil {
		def := "5"
		v.reagentDilVol[key] = &def
	}
	if v.reagentDilUnit[key] == nil {
		def := "mL"
		v.reagentDilUnit[key] = &def
	}

	unit := firstNonEmpty(info.QtyUnit, "μL")
	operator := firstNonEmpty(info.Operator, v.DefaultOperator, "实验员")
	deductCode := firstNonEmpty(info.ID, info.LabelCode, codeOrLabel)

	title := info.Name
	if info.CatalogNo != "" {
		title = info.Name + " · " + info.CatalogNo
	}
	var metaParts []string
	if info.Location != "" {
		metaParts = append(metaParts, info.Location)
	}
	if info.ExpiresOn != "" {
		metaParts = append(metaParts, "EXP "+info.ExpiresOn)
	}
	metaLine := strings.Join(metaParts, " · ")

	rgPop := ui.Column().Key("step-reagent-popover:"+key).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12)),
		style.Radius(float32(tok.PanelRadius)),
		style.Gap(float32(tok.Spacing8)),
	)
	theme.ApplyPanelGlass(rgPop, tok, 0.35)
	theme.ApplyTopLitBorder(rgPop, tok, 1)
	rgPop.Children(func() {
		// Header + Mini Box Locator
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(float32(tok.Spacing12))).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4)/2)).Children(func() {
				ui.Text(title).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
				if metaLine != "" {
					ui.Text(metaLine).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
				}
			})
			v.renderMiniBoxLocator(tok, info)
		})

		// Monochrome Remaining Volume Bar
		stockTxt := formatCleanFloat(info.RemainingQty) + " " + unit
		frac := float32(0)
		if info.InitialQty > 0 && info.InitialQty >= info.RemainingQty {
			stockTxt = fmt.Sprintf("%s / %s %s", formatCleanFloat(info.RemainingQty), formatCleanFloat(info.InitialQty), unit)
			frac = float32(info.RemainingQty / info.InitialQty)
		} else if info.RemainingQty > 0 {
			frac = 1
		}
		barCol := tok.Accent
		if info.Status == "expired" || info.Status == "exhausted" || (info.LowStockThr > 0 && info.RemainingQty <= info.LowStockThr) {
			barCol = tok.DangerText
		}
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
				ui.Text("当前余量").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ui.Spacer()
				ui.Text(stockTxt).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.FontFeatures("tnum"), style.TextColor(tok.Text))
			})
			ui.Box().Style(style.Width(style.Fill), style.Height(float32(tok.Spacing4)), style.Radius(float32(tok.PillRadius)), style.Background(tok.Fill2), style.Overflow(style.Clip)).Children(func() {
				if frac > 0 {
					ui.Box().Style(style.Width(style.Percent(frac*100)), style.Height(style.Fill), style.Radius(float32(tok.PillRadius)), style.Background(barCol))
				}
			})
		})

		// Quick Deduct Row
		selQty := v.reagentDeductQty[key]
		isCustom := v.reagentDeductCustom[key]
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			for _, q := range []string{"5", "10"} {
				q := q
				active := !isCustom && selQty == q
				bg := tok.Elevated
				fg := tok.Text
				bc := tok.BorderSubtle
				if active {
					bg = tok.Accent
					fg = tok.AccentText
					bc = tok.Accent
				}
				chip := ui.ButtonBase().Key(fmt.Sprintf("rg-ded-chip:%s:%s", key, q)).
					Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(bg), style.BorderWidth(1), style.BorderColor(bc)).
					Label("-" + q + " " + unit)
				theme.ApplyTactilePress(chip)
				chip.Children(func() {
					ui.Text("-" + q + " " + unit).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.FontFeatures("tnum"), style.TextColor(fg), style.SingleLine(true))
				})
				chip.OnClick(func() {
					v.reagentDeductCustom[key] = false
					v.reagentDeductQty[key] = q
					v.reagentDeductErr[key] = ""
					v.invalidate()
				})
			}
			cBg := tok.Elevated
			cFg := tok.Text
			cBc := tok.BorderSubtle
			if isCustom {
				cBg = tok.Accent
				cFg = tok.AccentText
				cBc = tok.Accent
			}
			customChip := ui.ButtonBase().Key("rg-ded-custom:"+key).
				Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(cBg), style.BorderWidth(1), style.BorderColor(cBc)).
				Label("自定义")
			customChip.Children(func() {
				ui.Text("自定义").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(cFg), style.SingleLine(true))
			})
			customChip.OnClick(func() {
				v.reagentDeductCustom[key] = !isCustom
				v.invalidate()
			})
			if isCustom {
				qtyPtr := v.ensureWidgetDraft("rg-custom-val:"+key, selQty)
				ui.Box().Style(style.Width(float32(tok.Spacing48)*1.4)).Children(func() {
					qSig := stringSignalFromPtr(v, "rg-custom-val:"+key, qtyPtr)
					tb := components.TextBox(qSig, components.TextBoxOptions{Placeholder: "数值"})
					tb.Style(style.Width(style.Fill))
				})
			}
			ui.Spacer()
			ui.Row().Style(
				style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
				style.Radius(float32(tok.PillRadius)),
				style.Background(tok.Elevated),
				style.BorderWidth(1),
				style.BorderColor(tok.BorderSubtle),
			).Children(func() {
				ui.Text("领用: " + operator).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
			})
			confirmBtn := ui.ButtonBase().Key("rg-ded-confirm:"+key).
				Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Accent)).
				Label("确认扣减")
			theme.ApplyTactilePress(confirmBtn)
			confirmBtn.Children(func() {
				ui.Text("确认扣减").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.AccentText), style.SingleLine(true))
			})
			confirmBtn.OnClick(func() {
				if v.OnDeductPantryReagent == nil {
					v.reagentDeductErr[key] = "当前视图未连接试剂库扣减"
					v.invalidate()
					return
				}
				rawAmt := v.reagentDeductQty[key]
				if v.reagentDeductCustom[key] {
					if ptr := v.ensureWidgetDraft("rg-custom-val:"+key, rawAmt); ptr != nil {
						rawAmt = *ptr
					}
				}
				amt, err := strconv.ParseFloat(strings.TrimSpace(rawAmt), 64)
				if err != nil || amt <= 0 {
					v.reagentDeductErr[key] = "请输入有效扣减量"
					v.invalidate()
					return
				}
				updated, err := v.OnDeductPantryReagent(deductCode, amt, unit, operator, "步骤 "+sn.Title)
				if err != nil {
					v.reagentDeductErr[key] = err.Error()
					v.reagentDeductMsg[key] = ""
				} else {
					v.reagentDeductErr[key] = ""
					v.reagentDeductMsg[key] = fmt.Sprintf("已扣减 %s %s · 剩余 %s %s", formatCleanFloat(amt), unit, formatCleanFloat(updated.RemainingQty), firstNonEmpty(updated.QtyUnit, unit))
				}
				v.invalidate()
			})
		})
		if msg := v.reagentDeductErr[key]; msg != "" {
			ui.Text(msg).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.DangerText))
		} else if msg := v.reagentDeductMsg[key]; msg != "" {
			ui.Text(msg).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.SuccessText))
		}

		// Hairline Divider + Inline 1:N Dilution Micro-Calc
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
		ratioPtr := v.reagentDilRatio[key]
		volPtr := v.reagentDilVol[key]
		unitPtr := v.reagentDilUnit[key]
		ratioVal, rErr := strconv.ParseFloat(strings.TrimSpace(*ratioPtr), 64)
		volVal, vErr := strconv.ParseFloat(strings.TrimSpace(*volPtr), 64)
		var dilRes RatioDilutionResult
		var dilOK bool
		if rErr == nil && vErr == nil {
			if r, err := ComputeRatioDilution(ratioVal, volVal, *unitPtr); err == nil {
				dilRes = r
				dilOK = true
			}
		}

		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text("1:").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
			ui.Box().Style(style.Width(float32(tok.Spacing48)*1.3)).Children(func() {
				rSig := stringSignalFromPtr(v, "rg-dil-ratio:"+key, ratioPtr)
				tb := components.TextBox(rSig, components.TextBoxOptions{Placeholder: "1000"})
				tb.Style(style.Width(style.Fill))
			})
			ui.Text("×").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			ui.Box().Style(style.Width(float32(tok.Spacing48)*1.1)).Children(func() {
				vSig := stringSignalFromPtr(v, "rg-dil-vol:"+key, volPtr)
				tb := components.TextBox(vSig, components.TextBoxOptions{Placeholder: "5"})
				tb.Style(style.Width(style.Fill))
			})
			uBtn := ui.ButtonBase().Key("rg-dil-unit:"+key).
				Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle)).
				Label(*unitPtr)
			uBtn.Children(func() {
				ui.Text(*unitPtr).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.SingleLine(true))
			})
			uBtn.OnClick(func() {
				if *unitPtr == "mL" {
					*unitPtr = "μL"
				} else {
					*unitPtr = "mL"
				}
				v.invalidate()
			})
			if dilOK {
				ui.Text("→ " + dilRes.Summary).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.FontFeatures("tnum"), style.TextColor(tok.Text))
			}
			ui.Spacer()
			writeBtn := ui.ButtonBase().Key("rg-dil-write:"+key).
				Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border)).
				Label("写回步骤 ↵")
			theme.ApplyTactilePress(writeBtn)
			writeBtn.Children(func() {
				ui.Text("写回步骤 ↵").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.SingleLine(true))
			})
			writeBtn.OnClick(func() {
				if !dilOK || v.Doc == nil {
					return
				}
				nextSrc, err := AppendDilutionNoteToStep(v.Doc.Source, sn.ID, info.Name, dilRes)
				if err != nil {
					return
				}
				if v.OnChange != nil {
					v.OnChange(nextSrc)
				}
				v.invalidate()
			})
		})

		if v.OnOpenPantryDetail != nil && info.LabelCode != "" {
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
				locBtn := components.Button("在储藏室打开", components.ButtonGhost).Key("rg-open-pantry:"+key)
				locBtn.OnClick(func() {
					v.OnOpenPantryDetail(info.LabelCode)
				})
			})
		}
	})
}
