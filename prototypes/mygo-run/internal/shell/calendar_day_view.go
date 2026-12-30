package shell

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/schedule"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"
)

const (
	dayViewStartHr   = 7
	dayViewEndHr     = 22
	dayFoldRailH     = float32(22)
	dayStepMinDurMin = 5
	dayStepMaxDurMin = 720
)

type weekUntimedDragState struct {
	active     bool
	moved      bool
	exp        ExperimentItem
	srcYMD     string
	startWin   ui.Point
	curWin     ui.Point
	hoverValid bool
	hoverYMD   string
	hoverDay   int
	hoverMins  int
	hoverLineY float32
}

type dayStepDragKind int

const (
	dayDragNone dayStepDragKind = iota
	dayDragResize
	dayDragMilestonePull
	dayDragMoveAt
)

type dayStepDragState struct {
	active          bool
	moved           bool
	kind            dayStepDragKind
	expIdx          int
	stepIdx         int
	relPath         string
	stepID          string
	stepTitle       string
	laneIdx         int
	startWinY       float32
	curWinY         float32
	origStartMin    int
	previewStartMin int
	origHasDur      bool
	origDurMin      int
	previewDurMin   int
}

type dayUntimedDragState struct {
	active     bool
	moved      bool
	entry      dayUntimedEntry
	startWin   ui.Point
	curWin     ui.Point
	hoverValid bool
	hoverMins  int
	hoverLineY float32
}

type dayLaneStep struct {
	StepIdx     int
	Step        CalendarDayStep
	StartMin    int
	HasDuration bool
	DurationMin int
	ActionKind  string
	Synthetic   bool
}

type daySwimlane struct {
	ExpIdx     int
	Exp        ExperimentItem
	RelPath    string
	Title      string
	Accent     style.Color
	Bg         style.Color
	Steps      []dayLaneStep
	HandsOnMin int
	WaitMin    int
}

type dayUntimedEntry struct {
	ExpIdx  int
	StepIdx int // -1 when representing an entire untimed experiment
	Exp     ExperimentItem
	Step    CalendarDayStep
	RelPath string
	Label   string
	YMD     string
}

type dayConflictBand struct {
	StartMin int
	EndMin   int
}

// normalizeStepActionKind maps raw step mode/action kinds into canonical
// "hands_on" (default) or "wait".
func normalizeStepActionKind(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "wait", "waiting", "incubate", "incubation":
		return "wait"
	default:
		return "hands_on"
	}
}

func formatClockHHMM(totalMin int) string {
	if totalMin < 0 {
		totalMin = 0
	}
	if totalMin >= 24*60 {
		totalMin = 24*60 - 1
	}
	return fmt.Sprintf("%02d:%02d", totalMin/60, totalMin%60)
}

func parseClockHHMMToMin(raw string) (int, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return -1, false
	}
	parts := strings.Split(s, ":")
	if len(parts) != 2 {
		return -1, false
	}
	h, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	m, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return -1, false
	}
	return h*60 + m, true
}

// parseDurationExtraDays parses experiment-level duration strings (e.g. "14d",
// "2w", "48h", "4h") into additional calendar days beyond D0 (0 for same-day).
func parseDurationExtraDays(raw string) int {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return 0
	}
	s = strings.ReplaceAll(s, " ", "")
	var numEnd int
	for numEnd < len(s) && ((s[numEnd] >= '0' && s[numEnd] <= '9') || s[numEnd] == '.') {
		numEnd++
	}
	if numEnd == 0 {
		return 0
	}
	val, err := strconv.ParseFloat(s[:numEnd], 64)
	if err != nil || val <= 0 {
		return 0
	}
	unit := s[numEnd:]
	switch unit {
	case "d", "day", "days", "天":
		return int(math.Floor(val))
	case "w", "wk", "week", "weeks", "周":
		return int(math.Floor(val * 7))
	case "h", "hr", "hrs", "hour", "hours", "小时":
		if val < 24 {
			return 0
		}
		return int(math.Floor(val / 24.0))
	default:
		return 0
	}
}

func resolveDayStepDateYMD(expDate string, st CalendarDayStep) string {
	if d := strings.TrimSpace(st.DateYMD); len(d) >= 10 {
		return d[:10]
	}
	if len(expDate) >= 10 {
		if base, err := time.ParseInLocation("2006-01-02", expDate[:10], time.Local); err == nil {
			return base.AddDate(0, 0, st.DayOffset).Format("2006-01-02")
		}
	}
	return ""
}

func resolveDayStepStartMin(st CalendarDayStep) (int, bool) {
	if st.StartMin < 0 {
		return -1, false
	}
	if m, ok := parseClockHHMMToMin(st.AtHHMM); ok {
		if st.StartMin > 0 {
			return st.StartMin, true
		}
		return m, true
	}
	if st.StartMin > 0 {
		return st.StartMin, true
	}
	return -1, false
}

func earliestTimedStepMinOnDate(steps []CalendarDayStep, expDate, ymd string) (int, bool) {
	best := -1
	for _, st := range steps {
		if resolveDayStepDateYMD(expDate, st) != ymd {
			continue
		}
		if sm, ok := resolveDayStepStartMin(st); ok {
			if best < 0 || sm < best {
				best = sm
			}
		}
	}
	return best, best >= 0
}

// experimentIsTimedOnDate reports whether exp has an explicit scheduled start
// time on ymd (either via StartTimeSet, StartHour > 0 for backward compat, or
// a timed DayStep on ymd). Untimed scheduled experiments return (_, false) and
// belong in the Week View translucent-white top unscheduled strip.
func experimentIsTimedOnDate(exp ExperimentItem, ymd string) (float32, bool) {
	if exp.StartTimeSet {
		if exp.StartHour > 0 {
			return exp.StartHour, true
		}
		if sm, ok := earliestTimedStepMinOnDate(exp.DaySteps, exp.Date, ymd); ok {
			return float32(sm) / 60.0, true
		}
		return 0, false
	}
	if exp.StartHour > 0 {
		return exp.StartHour, true
	}
	if sm, ok := earliestTimedStepMinOnDate(exp.DaySteps, exp.Date, ymd); ok {
		return float32(sm) / 60.0, true
	}
	return 0, false
}

// experimentHasAnyTimedSchedule reports whether exp has an explicit start time
// (StartTimeSet, StartHour > 0, or any timed DayStep). Dated experiments where
// this returns false are untimed and belong in Calendar's "待安排" bucket.
func experimentHasAnyTimedSchedule(exp ExperimentItem) bool {
	if exp.StartTimeSet {
		return true
	}
	if exp.StartHour > 0 {
		return true
	}
	for _, st := range exp.DaySteps {
		if _, ok := resolveDayStepStartMin(st); ok {
			return true
		}
	}
	return false
}

// experimentWeekRunSpan computes a single clean contiguous [startMin, endMin)
// time block for an experiment on ymd in Week View so Week View stays calm and
// uncluttered for high-level scheduling.
func experimentWeekRunSpan(exp ExperimentItem, ymd string) (startMin, endMin float32, ok bool) {
	sh, timed := experimentIsTimedOnDate(exp, ymd)
	if !timed {
		return 0, 0, false
	}
	minS := -1
	maxE := -1
	for _, st := range exp.DaySteps {
		if resolveDayStepDateYMD(exp.Date, st) != ymd {
			continue
		}
		sm, sOk := resolveDayStepStartMin(st)
		if !sOk {
			continue
		}
		em := sm
		if st.HasDuration && st.DurationMin > 0 {
			em = sm + st.DurationMin
		}
		if minS < 0 || sm < minS {
			minS = sm
		}
		if em > maxE {
			maxE = em
		}
	}
	if minS >= 0 {
		sVal := float32(minS)
		eVal := float32(maxE)
		if eVal-sVal < 30 {
			eVal = sVal + 30
		}
		return sVal, eVal, true
	}
	sVal := sh * 60.0
	durM := float32(exp.DurationMin)
	if durM < 30 {
		durM = 30
	}
	return sVal, sVal + durM, true
}

// resolveExperimentSpan projects an experiment's macro Month View span
// [startYMD, endYMD] = max(date + duration, EndDateYMD, maxStepDate) and its
// milestone badges ("D0", "D3", "D14") strictly on days that have actual steps.
func resolveExperimentSpan(exp ExperimentItem, derivedForFile []ExperimentItem) (startYMD, endYMD string, spanDays int, milestones map[string]string) {
	startYMD = strings.TrimSpace(exp.Date)
	if len(startYMD) >= 10 {
		startYMD = startYMD[:10]
	}
	if startYMD == "" {
		return "", "", 0, nil
	}
	baseDate, err := time.ParseInLocation("2006-01-02", startYMD, time.Local)
	if err != nil {
		return startYMD, startYMD, 1, nil
	}
	endYMD = startYMD
	milestones = map[string]string{}

	if extra := parseDurationExtraDays(exp.Duration); extra > 0 {
		if cand := baseDate.AddDate(0, 0, extra).Format("2006-01-02"); cand > endYMD {
			endYMD = cand
		}
	}
	if exp.SpanDays > 1 {
		if cand := baseDate.AddDate(0, 0, exp.SpanDays-1).Format("2006-01-02"); cand > endYMD {
			endYMD = cand
		}
	}
	if rawEnd := strings.TrimSpace(exp.EndDateYMD); len(rawEnd) >= 10 {
		if cand := rawEnd[:10]; cand > endYMD {
			endYMD = cand
		}
	}

	badgeForDate := func(dYMD string, fallbackOff int) string {
		if dt, pErr := time.ParseInLocation("2006-01-02", dYMD, time.Local); pErr == nil {
			off := int(math.Round(dt.Sub(baseDate).Hours() / 24.0))
			if off >= 0 {
				return fmt.Sprintf("D%d", off)
			}
		}
		if fallbackOff >= 0 {
			return fmt.Sprintf("D%d", fallbackOff)
		}
		return "D0"
	}

	for _, st := range exp.DaySteps {
		dYMD := resolveDayStepDateYMD(startYMD, st)
		if dYMD == "" {
			continue
		}
		if dYMD > endYMD {
			endYMD = dYMD
		}
		if _, exists := milestones[dYMD]; !exists {
			milestones[dYMD] = badgeForDate(dYMD, st.DayOffset)
		}
	}
	for _, dev := range derivedForFile {
		dYMD := strings.TrimSpace(dev.Date)
		if len(dYMD) >= 10 {
			dYMD = dYMD[:10]
		}
		if dYMD == "" {
			continue
		}
		if dYMD > endYMD {
			endYMD = dYMD
		}
		if _, exists := milestones[dYMD]; !exists {
			lbl := strings.TrimSpace(dev.DayBadge)
			if lbl == "" {
				lbl = badgeForDate(dYMD, 0)
			}
			milestones[dYMD] = lbl
		}
	}

	spanDays = 1
	if endT, pErr := time.ParseInLocation("2006-01-02", endYMD, time.Local); pErr == nil {
		if d := int(math.Round(endT.Sub(baseDate).Hours()/24.0)) + 1; d > spanDays {
			spanDays = d
		}
	}
	return startYMD, endYMD, spanDays, milestones
}

func snapStepDurationMin(rawMin float64, snapUnit int) int {
	if snapUnit <= 0 {
		snapUnit = 15
	}
	snapped := int(math.Round(rawMin/float64(snapUnit))) * snapUnit
	if snapped < dayStepMinDurMin {
		snapped = dayStepMinDurMin
	}
	if snapped > dayStepMaxDurMin {
		snapped = dayStepMaxDurMin
	}
	return snapped
}

func snapDayTimeMin(rawMin float64, snapUnit, startHr, endHr int) int {
	if snapUnit <= 0 {
		snapUnit = 15
	}
	snapped := int(math.Round(rawMin/float64(snapUnit))) * snapUnit
	minM := startHr * 60
	maxM := endHr*60 + 45
	if snapped < minM {
		snapped = minM
	}
	if snapped > maxM {
		snapped = maxM
	}
	return snapped
}

func snapWeekDropMinutes30(y, rowH float32, startHr, endHr int) (int, float32) {
	if rowH <= 0 {
		return startHr * 60, 0
	}
	halfH := rowH * 0.5
	slot := int(math.Round(float64(y / halfH)))
	minSlot := 0
	maxSlot := (endHr - startHr) * 2
	if slot < minSlot {
		slot = minSlot
	}
	if slot > maxSlot {
		slot = maxSlot
	}
	totalMins := startHr*60 + slot*30
	lineY := float32(slot) * halfH
	return totalMins, lineY
}

// collectDaySwimlanes gathers parallel experiment swimlanes and untimed entries
// for selectedYMD. Preserves experiment order deterministically.
func collectDaySwimlanes(selectedYMD string, allExps []ExperimentItem, query string, showExp bool, tok theme.Tokens) ([]daySwimlane, []dayUntimedEntry) {
	if !showExp {
		return nil, nil
	}
	q := strings.ToLower(strings.TrimSpace(query))

	// Index derived steps by file key for legacy fallback when DaySteps is empty.
	derivedByKey := map[string][]ExperimentItem{}
	for _, exp := range allExps {
		if !exp.IsDerivedStep {
			continue
		}
		if strings.TrimSpace(exp.Date) != selectedYMD {
			continue
		}
		key := firstNonEmptyStr(exp.FilePath, exp.DesignID, exp.ID)
		derivedByKey[key] = append(derivedByKey[key], exp)
	}

	var lanes []daySwimlane
	var untimed []dayUntimedEntry
	seenPrimary := map[string]bool{}

	for idx, exp := range allExps {
		if exp.IsDerivedStep {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(exp.Title), q) && !strings.Contains(strings.ToLower(exp.Summary), q) {
			continue
		}
		rel := firstNonEmptyStr(exp.FilePath, exp.DesignID, exp.ID)
		if rel == "" {
			rel = fmt.Sprintf("exp-%d", idx)
		}
		seenPrimary[rel] = true

		bg, accent, _ := experimentPillColors(tok, exp)
		var timedSteps []dayLaneStep
		var untimedSteps []dayUntimedEntry

		if len(exp.DaySteps) > 0 {
			for sIdx, st := range exp.DaySteps {
				if resolveDayStepDateYMD(exp.Date, st) != selectedYMD {
					continue
				}
				kind := normalizeStepActionKind(st.ActionKind)
				sm, hasTime := resolveDayStepStartMin(st)
				if !hasTime {
					untimedSteps = append(untimedSteps, dayUntimedEntry{
						ExpIdx:  idx,
						StepIdx: sIdx,
						Exp:     exp,
						Step:    st,
						RelPath: rel,
						Label:   firstNonEmptyStr(st.Title, exp.Title),
						YMD:     selectedYMD,
					})
					continue
				}
				dur := 0
				if st.HasDuration && st.DurationMin > 0 {
					dur = st.DurationMin
				}
				timedSteps = append(timedSteps, dayLaneStep{
					StepIdx:     sIdx,
					Step:        st,
					StartMin:    sm,
					HasDuration: st.HasDuration && dur > 0,
					DurationMin: dur,
					ActionKind:  kind,
				})
			}
		} else if devs := derivedByKey[rel]; len(devs) > 0 {
			for dIdx, dev := range devs {
				sh, hasTime := experimentIsTimedOnDate(dev, selectedYMD)
				st := CalendarDayStep{
					StepID:      firstNonEmptyStr(dev.StepID, dev.ID, fmt.Sprintf("step-%d", dIdx)),
					Title:       firstNonEmptyStr(dev.StepTitle, dev.Title),
					DateYMD:     selectedYMD,
					HasDuration: dev.DurationMin > 0,
					DurationMin: dev.DurationMin,
					ActionKind:  normalizeStepActionKind(dev.ActionKind),
				}
				if !hasTime {
					st.StartMin = -1
					untimedSteps = append(untimedSteps, dayUntimedEntry{
						ExpIdx:  idx,
						StepIdx: -1,
						Exp:     dev,
						Step:    st,
						RelPath: rel,
						Label:   st.Title,
						YMD:     selectedYMD,
					})
					continue
				}
				sm := int(math.Round(float64(sh) * 60.0))
				st.StartMin = sm
				st.AtHHMM = formatClockHHMM(sm)
				timedSteps = append(timedSteps, dayLaneStep{
					StepIdx:     -1,
					Step:        st,
					StartMin:    sm,
					HasDuration: st.HasDuration,
					DurationMin: st.DurationMin,
					ActionKind:  st.ActionKind,
					Synthetic:   true,
				})
			}
		} else if strings.TrimSpace(exp.Date) == selectedYMD {
			sh, hasTime := experimentIsTimedOnDate(exp, selectedYMD)
			if !hasTime {
				untimedSteps = append(untimedSteps, dayUntimedEntry{
					ExpIdx:  idx,
					StepIdx: -1,
					Exp:     exp,
					RelPath: rel,
					Label:   firstNonEmptyStr(exp.Title, "未命名实验"),
					YMD:     selectedYMD,
				})
			} else {
				sm := int(math.Round(float64(sh) * 60.0))
				st := CalendarDayStep{
					StepID:      firstNonEmptyStr(exp.StepID, exp.ID, "step-root"),
					Title:       firstNonEmptyStr(exp.StepTitle, exp.Title),
					DateYMD:     selectedYMD,
					AtHHMM:      formatClockHHMM(sm),
					StartMin:    sm,
					HasDuration: exp.DurationMin > 0,
					DurationMin: exp.DurationMin,
					ActionKind:  normalizeStepActionKind(exp.ActionKind),
				}
				timedSteps = append(timedSteps, dayLaneStep{
					StepIdx:     -1,
					Step:        st,
					StartMin:    sm,
					HasDuration: st.HasDuration,
					DurationMin: st.DurationMin,
					ActionKind:  st.ActionKind,
					Synthetic:   true,
				})
			}
		}

		untimed = append(untimed, untimedSteps...)
		if len(timedSteps) > 0 {
			sort.SliceStable(timedSteps, func(a, b int) bool {
				if timedSteps[a].StartMin != timedSteps[b].StartMin {
					return timedSteps[a].StartMin < timedSteps[b].StartMin
				}
				return timedSteps[a].Step.StepID < timedSteps[b].Step.StepID
			})
			ho, wt := 0, 0
			for _, ts := range timedSteps {
				if !ts.HasDuration {
					continue
				}
				if ts.ActionKind == "wait" {
					wt += ts.DurationMin
				} else {
					ho += ts.DurationMin
				}
			}
			lanes = append(lanes, daySwimlane{
				ExpIdx:     idx,
				Exp:        exp,
				RelPath:    rel,
				Title:      firstNonEmptyStr(exp.Title, "未命名实验"),
				Accent:     accent,
				Bg:         bg,
				Steps:      timedSteps,
				HandsOnMin: ho,
				WaitMin:    wt,
			})
		}
	}

	// Standalone derived steps whose primary experiment wasn't in allExps.
	for rel, devs := range derivedByKey {
		if seenPrimary[rel] || len(devs) == 0 {
			continue
		}
		first := devs[0]
		if q != "" && !strings.Contains(strings.ToLower(first.Title), q) {
			continue
		}
		bg, accent, _ := experimentPillColors(tok, first)
		var timedSteps []dayLaneStep
		for dIdx, dev := range devs {
			sh, hasTime := experimentIsTimedOnDate(dev, selectedYMD)
			if !hasTime {
				continue
			}
			sm := int(math.Round(float64(sh) * 60.0))
			st := CalendarDayStep{
				StepID:      firstNonEmptyStr(dev.StepID, dev.ID, fmt.Sprintf("step-%d", dIdx)),
				Title:       firstNonEmptyStr(dev.StepTitle, dev.Title),
				DateYMD:     selectedYMD,
				AtHHMM:      formatClockHHMM(sm),
				StartMin:    sm,
				HasDuration: dev.DurationMin > 0,
				DurationMin: dev.DurationMin,
				ActionKind:  normalizeStepActionKind(dev.ActionKind),
			}
			timedSteps = append(timedSteps, dayLaneStep{
				StepIdx:     -1,
				Step:        st,
				StartMin:    sm,
				HasDuration: st.HasDuration,
				DurationMin: st.DurationMin,
				ActionKind:  st.ActionKind,
				Synthetic:   true,
			})
		}
		if len(timedSteps) > 0 {
			lanes = append(lanes, daySwimlane{
				ExpIdx:  -1,
				Exp:     first,
				RelPath: rel,
				Title:   firstNonEmptyStr(first.Title, "未命名实验"),
				Accent:  accent,
				Bg:      bg,
				Steps:   timedSteps,
			})
		}
	}

	return lanes, untimed
}

// detectDayHandsOnConflicts returns merged clock intervals where two DIFFERENT
// experiment swimlanes both have active hands_on steps with real duration.
// Wait steps overlapping hands_on steps are NEVER flagged as conflicts because
// running a hands_on task during another experiment's incubation is desirable
// scientific parallelism.
func detectDayHandsOnConflicts(lanes []daySwimlane, liveDrag dayStepDragState) []dayConflictBand {
	type interval struct {
		startMin int
		endMin   int
	}
	laneHandsOn := make([][]interval, len(lanes))
	for lIdx, lane := range lanes {
		for _, st := range lane.Steps {
			if st.ActionKind != "hands_on" {
				continue
			}
			startMin := st.StartMin
			hasDur := st.HasDuration
			durMin := st.DurationMin
			if liveDrag.active && liveDrag.moved && liveDrag.relPath == lane.RelPath && liveDrag.stepID == st.Step.StepID {
				switch liveDrag.kind {
				case dayDragResize, dayDragMilestonePull:
					if liveDrag.previewDurMin > 0 {
						hasDur = true
						durMin = liveDrag.previewDurMin
					}
				case dayDragMoveAt:
					startMin = liveDrag.previewStartMin
				}
			}
			if !hasDur || durMin <= 0 || startMin < 0 {
				continue
			}
			laneHandsOn[lIdx] = append(laneHandsOn[lIdx], interval{
				startMin: startMin,
				endMin:   startMin + durMin,
			})
		}
	}

	var raw []dayConflictBand
	for i := 0; i < len(lanes); i++ {
		for j := i + 1; j < len(lanes); j++ {
			for _, a := range laneHandsOn[i] {
				for _, b := range laneHandsOn[j] {
					ovStart := a.startMin
					if b.startMin > ovStart {
						ovStart = b.startMin
					}
					ovEnd := a.endMin
					if b.endMin < ovEnd {
						ovEnd = b.endMin
					}
					if ovStart < ovEnd {
						raw = append(raw, dayConflictBand{StartMin: ovStart, EndMin: ovEnd})
					}
				}
			}
		}
	}
	if len(raw) == 0 {
		return nil
	}
	sort.Slice(raw, func(i, j int) bool {
		if raw[i].StartMin != raw[j].StartMin {
			return raw[i].StartMin < raw[j].StartMin
		}
		return raw[i].EndMin < raw[j].EndMin
	})
	merged := []dayConflictBand{raw[0]}
	for _, cur := range raw[1:] {
		last := &merged[len(merged)-1]
		if cur.StartMin <= last.EndMin {
			if cur.EndMin > last.EndMin {
				last.EndMin = cur.EndMin
			}
		} else {
			merged = append(merged, cur)
		}
	}
	return merged
}

// detectDayHandsOnConflictsForDate is a light helper used by Month View to tint
// collision days softly in pale yellow when multiple experiments collide on
// hands-on operations.
func detectDayHandsOnConflictsForDate(ymd string, allExps []ExperimentItem) []dayConflictBand {
	lanes, _ := collectDaySwimlanes(ymd, allExps, "", true, theme.LightTokens())
	if len(lanes) < 2 {
		return nil
	}
	return detectDayHandsOnConflicts(lanes, dayStepDragState{})
}

func (s *Shell) openCalendarStep(exp ExperimentItem, stepID string) {
	rel := firstNonEmptyStr(exp.FilePath, exp.DesignID, exp.ID)
	s.DayPopoverOpen = false
	if s.OnCalendarOpenStep != nil {
		s.OnCalendarOpenStep(rel, stepID)
		s.Invalidate()
		return
	}
	s.dispatchOpenIntent(OpenExperimentIntent{
		FilePath: rel,
		Title:    exp.Title,
		StepID:   stepID,
		Mode:     OpenModeDefault,
	})
	s.Invalidate()
}

func (s *Shell) findDayStepPointer(expIdx, stepIdx int, relPath, stepID string) (*ExperimentItem, *CalendarDayStep) {
	if expIdx >= 0 && expIdx < len(s.Experiments) {
		e := &s.Experiments[expIdx]
		if stepIdx >= 0 && stepIdx < len(e.DaySteps) && (stepID == "" || e.DaySteps[stepIdx].StepID == stepID) {
			return e, &e.DaySteps[stepIdx]
		}
	}
	for i := range s.Experiments {
		e := &s.Experiments[i]
		eRel := firstNonEmptyStr(e.FilePath, e.DesignID, e.ID)
		if eRel != relPath {
			continue
		}
		for j := range e.DaySteps {
			if e.DaySteps[j].StepID == stepID {
				return e, &e.DaySteps[j]
			}
		}
		if !e.IsDerivedStep {
			return e, nil
		}
	}
	return nil, nil
}

func (s *Shell) applyDayStepDuration(expIdx, stepIdx int, relPath, stepID string, newMin int) {
	if newMin < dayStepMinDurMin {
		newMin = dayStepMinDurMin
	}
	if newMin > dayStepMaxDurMin {
		newMin = dayStepMaxDurMin
	}
	exp, st := s.findDayStepPointer(expIdx, stepIdx, relPath, stepID)
	if st != nil {
		st.HasDuration = true
		st.DurationMin = newMin
	} else if exp != nil {
		exp.DurationMin = newMin
	}
	if s.OnCalendarStepUpdateDuration != nil {
		s.OnCalendarStepUpdateDuration(relPath, stepID, newMin)
	}
	s.Invalidate()
}

func (s *Shell) pruneUnscheduledAgendaPath(rel string) {
	rel = strings.TrimSpace(rel)
	if rel == "" || len(s.TodayAgenda.Unscheduled) == 0 {
		return
	}
	filtered := make([]vault.DocRef, 0, len(s.TodayAgenda.Unscheduled))
	for _, u := range s.TodayAgenda.Unscheduled {
		if strings.TrimSpace(u.RelPath) == rel {
			continue
		}
		filtered = append(filtered, u)
	}
	s.TodayAgenda.Unscheduled = filtered
}

// syncExperimentDayStepsStartTime updates untimed DaySteps on the affected day
// immediately in memory when an untimed experiment is dropped onto a time slot,
// so Week View, Day View, and Calendar's top summary strip refresh on the next frame.
func syncExperimentDayStepsStartTime(it *ExperimentItem, oldDate, srcYMD, targetYMD string, totalMins int) {
	if it == nil || len(it.DaySteps) == 0 {
		return
	}
	var oldBase, newBase time.Time
	var shiftedDay bool
	if len(oldDate) >= 10 && len(targetYMD) >= 10 && oldDate[:10] != targetYMD[:10] {
		if ob, err1 := time.ParseInLocation("2006-01-02", oldDate[:10], time.Local); err1 == nil {
			if nb, err2 := time.ParseInLocation("2006-01-02", targetYMD[:10], time.Local); err2 == nil {
				oldBase = ob
				newBase = nb
				shiftedDay = true
			}
		}
	}
	curMin := totalMins
	for j := range it.DaySteps {
		st := &it.DaySteps[j]
		stDate := resolveDayStepDateYMD(oldDate, *st)
		if shiftedDay && st.DayOffset > 0 && stDate == oldBase.AddDate(0, 0, st.DayOffset).Format("2006-01-02") {
			st.DateYMD = newBase.AddDate(0, 0, st.DayOffset).Format("2006-01-02")
			continue
		}
		if stDate == srcYMD || stDate == targetYMD || (stDate == "" && st.DayOffset == 0) {
			if targetYMD != "" && (stDate == "" || stDate == oldDate || stDate == srcYMD) {
				st.DateYMD = targetYMD
			}
			if _, hasTime := resolveDayStepStartMin(*st); !hasTime {
				st.StartMin = curMin
				st.AtHHMM = formatClockHHMM(curMin)
				if st.HasDuration && st.DurationMin > 0 {
					nextMin := curMin + st.DurationMin
					if nextMin < 24*60 {
						curMin = nextMin
					}
				}
			}
		}
	}
}

func (s *Shell) applyDayStepAt(expIdx, stepIdx int, relPath, stepID string, newStartMin int) {
	hhmm := formatClockHHMM(newStartMin)
	exp, st := s.findDayStepPointer(expIdx, stepIdx, relPath, stepID)
	if st != nil {
		st.StartMin = newStartMin
		st.AtHHMM = hhmm
		if exp != nil && !exp.StartTimeSet {
			exp.StartTimeSet = true
			if exp.StartHour <= 0 {
				exp.StartHour = float32(newStartMin) / 60.0
			}
		}
	} else if exp != nil {
		exp.StartHour = float32(newStartMin) / 60.0
		exp.StartTimeSet = true
	}
	s.pruneUnscheduledAgendaPath(relPath)
	if s.OnCalendarStepUpdateAt != nil {
		s.OnCalendarStepUpdateAt(relPath, stepID, hhmm)
	}
	s.Invalidate()
}

func (s *Shell) applyDayStepToggleMode(expIdx, stepIdx int, relPath, stepID, curMode string) {
	nextMode := "wait"
	if normalizeStepActionKind(curMode) == "wait" {
		nextMode = "hands_on"
	}
	exp, st := s.findDayStepPointer(expIdx, stepIdx, relPath, stepID)
	if st != nil {
		st.ActionKind = nextMode
	} else if exp != nil {
		exp.ActionKind = nextMode
	}
	if s.OnCalendarStepToggleMode != nil {
		s.OnCalendarStepToggleMode(relPath, stepID, nextMode)
	}
	s.Invalidate()
}

func (s *Shell) applyWeekSetStartTime(exp ExperimentItem, srcYMD, targetYMD string, totalMins int) {
	hhmm := formatClockHHMM(totalMins)
	newHour := float32(totalMins) / 60.0
	rel := firstNonEmptyStr(exp.FilePath, exp.DesignID, exp.ID)
	var target *ExperimentItem
	for i := range s.Experiments {
		it := &s.Experiments[i]
		if (exp.ID != "" && it.ID == exp.ID) ||
			(!it.IsDerivedStep && firstNonEmptyStr(it.FilePath, it.DesignID, it.ID) == rel && (srcYMD == "" || it.Date == srcYMD)) {
			target = it
			break
		}
	}
	if target == nil && rel != "" {
		for i := range s.Experiments {
			it := &s.Experiments[i]
			if !it.IsDerivedStep && firstNonEmptyStr(it.FilePath, it.DesignID, it.ID) == rel {
				target = it
				break
			}
		}
	}
	if target != nil {
		oldDate := target.Date
		target.Date = targetYMD
		target.StartHour = newHour
		target.StartTimeSet = true
		syncExperimentDayStepsStartTime(target, oldDate, srcYMD, targetYMD, totalMins)
	}
	s.pruneUnscheduledAgendaPath(rel)
	if s.OnCalendarSetStartTime != nil {
		s.OnCalendarSetStartTime(rel, targetYMD, hhmm)
	}
	s.Invalidate()
}

func (s *Shell) landDayUntimedEntry(entry dayUntimedEntry, targetMin int) {
	hhmm := formatClockHHMM(targetMin)
	if entry.StepIdx >= 0 && entry.Step.StepID != "" {
		s.applyDayStepAt(entry.ExpIdx, entry.StepIdx, entry.RelPath, entry.Step.StepID, targetMin)
		return
	}
	var target *ExperimentItem
	if entry.ExpIdx >= 0 && entry.ExpIdx < len(s.Experiments) {
		target = &s.Experiments[entry.ExpIdx]
	} else if entry.RelPath != "" {
		for i := range s.Experiments {
			it := &s.Experiments[i]
			if !it.IsDerivedStep && firstNonEmptyStr(it.FilePath, it.DesignID, it.ID) == entry.RelPath {
				target = it
				break
			}
		}
	}
	if target != nil {
		oldDate := target.Date
		target.Date = entry.YMD
		target.StartHour = float32(targetMin) / 60.0
		target.StartTimeSet = true
		syncExperimentDayStepsStartTime(target, oldDate, entry.YMD, entry.YMD, targetMin)
	}
	s.pruneUnscheduledAgendaPath(entry.RelPath)
	if s.OnCalendarSetStartTime != nil {
		s.OnCalendarSetStartTime(entry.RelPath, entry.YMD, hhmm)
	}
	s.Invalidate()
}

func nextDefaultUntimedSlotMin(lanes []daySwimlane) int {
	// Start at 09:00 and nudge by 30m if exact 09:00 is already occupied.
	cand := 9 * 60
	for tries := 0; tries < 16; tries++ {
		busy := false
		for _, lane := range lanes {
			for _, st := range lane.Steps {
				if st.StartMin == cand {
					busy = true
					break
				}
			}
			if busy {
				break
			}
		}
		if !busy {
			return cand
		}
		cand += 30
	}
	return 9 * 60
}

func resolveDayHourBoundsForLanes(lanes []daySwimlane, drag dayStepDragState, expandFull24h bool) dayHourBounds {
	hasItems := false
	minStart := 24 * 60
	maxEnd := 0
	for _, lane := range lanes {
		for _, st := range lane.Steps {
			sMin := st.StartMin
			eMin := sMin + 30
			if st.HasDuration && st.DurationMin > 0 {
				eMin = sMin + st.DurationMin
			}
			if sMin < 0 {
				sMin = 0
			}
			if eMin > 24*60 {
				eMin = 24 * 60
			}
			hasItems = true
			if sMin < minStart {
				minStart = sMin
			}
			if eMin > maxEnd {
				maxEnd = eMin
			}
		}
	}
	if drag.active && drag.moved {
		hasItems = true
		sMin := drag.previewStartMin
		if drag.kind == dayDragResize || drag.kind == dayDragMilestonePull {
			sMin = drag.origStartMin
		}
		eMin := sMin + max(30, drag.previewDurMin)
		if drag.kind == dayDragMoveAt {
			eMin = sMin + max(30, drag.origDurMin)
		}
		if sMin < minStart {
			minStart = max(0, sMin)
		}
		if eMin > maxEnd {
			maxEnd = min(24*60, eMin)
		}
	}
	return resolveDayHourBounds(minStart, maxEnd, hasItems, expandFull24h)
}

func (s *Shell) renderDaySwimlanesView(
	tok theme.Tokens,
	cursor time.Time,
	todayYMD string,
	allExps []ExperimentItem,
	evByDate map[string][]schedule.Event,
) {
	c := ui.Current()
	ex := s.calExtra()
	selectedYMD := cursor.Format("2006-01-02")
	lanes, untimed := collectDaySwimlanes(selectedYMD, allExps, s.Query, s.CalendarDomainFilter.ShowExperiment, tok)
	conflicts := detectDayHandsOnConflicts(lanes, s.dayDrag)
	dayEvs := evByDate[selectedYMD]

	dayBounds := resolveDayHourBoundsForLanes(lanes, s.dayDrag, ex.expandDay24h)
	startHr := dayBounds.StartHr
	endHr := dayBounds.EndHr

	isMobile := s.PeekMobileLayout()
	gutterW := float32(56)
	if isMobile {
		gutterW = float32(48)
	}
	rowCount := float32(endHr - startHr + 1)
	dayRowH := float32(72) // 72px/hr -> 1.2 px/min
	pxPerMin := dayRowH / 60.0
	totalGridH := dayRowH * rowCount

	curHour := s.CurrentHour
	if curHour <= 0 {
		now := time.Now()
		curHour = float32(now.Hour()) + float32(now.Minute())/60.0
	}

	dayRoot := ui.Column().Key("cal-day-root-"+selectedYMD).Label("日视图并行泳道").Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
		style.Gap(float32(tok.Spacing8)),
	)
	dayRoot.OnShortcut(0, ui.KeyEscape, func() {
		s.cancelActiveCalendarDrags()
	})
	dayRoot.Children(func() {
		// 1. Calm Day Summary + Untimed Strip (when untimed items or conflicts exist)
		if len(lanes) > 0 || len(untimed) > 0 || len(dayEvs) > 0 {
			ui.Row().Key("day-summary-bar").Style(
				style.Width(style.Fill),
				style.Wrap(true),
				style.Align(style.Center),
				style.Gap(float32(tok.Spacing8)),
			).Children(func() {
				if len(lanes) > 0 {
					totalHO, totalWait := 0, 0
					for _, l := range lanes {
						totalHO += l.HandsOnMin
						totalWait += l.WaitMin
					}
					summary := fmt.Sprintf("%d 个并行泳道", len(lanes))
					if totalHO > 0 {
						summary += " · 人工操作 " + formatMinutesCompact(totalHO)
					}
					if totalWait > 0 {
						summary += " · 等待空档 " + formatMinutesCompact(totalWait)
					}
					ui.Text(summary).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.FontFeatures("tnum"),
						style.SingleLine(true),
					)
				}
				if len(conflicts) > 0 {
					ui.Row().Key("day-conflict-pill").Label("并行操作重叠提示").Style(
						style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
						style.Radius(float32(tok.PillRadius)),
						style.Background(tok.Warning.Alpha(0.16)),
						style.BorderWidth(1),
						style.BorderColor(tok.Warning.Alpha(0.35)),
						style.Align(style.Center),
						style.Gap(float32(tok.Spacing4)),
					).Children(func() {
						ui.Box().Style(
							style.Width(float32(tok.Spacing4)*1.5),
							style.Height(float32(tok.Spacing4)*1.5),
							style.Radius(float32(tok.PillRadius)),
							style.Background(tok.Warning),
							style.NoShrink(true),
						)
						ui.Textf("操作时间重叠 · %d 处", len(conflicts)).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.FontWeight(style.Medium),
							style.TextColor(tok.WarningText),
							style.FontFeatures("tnum"),
							style.SingleLine(true),
						)
					})
				}
				if len(dayEvs) > 0 {
					ui.Textf("提醒 %d 项", len(dayEvs)).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.FontFeatures("tnum"),
						style.SingleLine(true),
					)
				}
			})
		}

		if len(untimed) > 0 {
			s.renderDayUntimedStrip(tok, untimed, lanes, gutterW, dayRowH, startHr, endHr)
		}

		// 2. Main Surface Container: Empty state OR Parallel Swimlanes over 07:00-22:00 axis
		board := ui.Column().Style(
			style.Width(style.Fill),
			style.Grow(1),
			style.MinHeight(0),
			style.Radius(float32(tok.PanelRadius)),
			style.Background(tok.Surface),
			style.BorderWidth(1),
			style.BorderColor(tok.Border),
			style.Overflow(style.Clip),
		)
		board.Children(func() {
			if len(lanes) == 0 && len(dayEvs) == 0 {
				s.renderDayEmptyState(tok, selectedYMD, len(untimed) > 0)
				return
			}
			if len(lanes) == 0 && len(dayEvs) > 0 {
				ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing16)), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text("当日提醒事项").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted))
					for _, dev := range dayEvs {
						s.renderAgendaDomainEventRow(tok, dev)
					}
				})
				return
			}

			useHScroll := len(lanes) > 4 || (isMobile && len(lanes) > 2)
			laneMinW := float32(tok.Spacing48)*4 + float32(tok.Spacing24) // 216px when >4 lanes
			if isMobile {
				laneMinW = float32(tok.Spacing48)*3 + float32(tok.Spacing32) // 176px for 3+ mobile lanes
			}
			estWinW := c.Size().Peek().Width
			var estAvailW float32
			if estWinW > 0 {
				if isMobile {
					estAvailW = estWinW - gutterW - float32(tok.Spacing16)
				} else {
					estAvailW = s.estimateCalendarPaneWidth(tok, estWinW, float32(tok.Spacing24)) - gutterW
				}
			}
			var estLaneW float32
			if useHScroll {
				estLaneW = laneMinW
			} else if len(lanes) > 0 && estAvailW > 0 {
				estLaneW = estAvailW / float32(len(lanes))
			}
			compactCard := isMobile || (estLaneW > 0 && estLaneW < 240)

			const dayLaneHeaderH = float32(48)

			// Helper to draw live drag badge inside either the pinned gutter or inline gutter.
			drawDragGutterBadge := func(p *ui.Painter, baseX, baseY, maxH float32) {
				var badgeText string
				var targetY float32
				if ex.blankRangeDrag.active && ex.blankRangeDrag.surface == "day" && ex.blankRangeDrag.moved {
					badgeText = formatClockHHMM(ex.blankRangeDrag.startMin)
					targetY = baseY + (float32(ex.blankRangeDrag.startMin)-float32(startHr*60))*pxPerMin
				} else if s.dayDrag.active && s.dayDrag.moved {
					switch s.dayDrag.kind {
					case dayDragResize, dayDragMilestonePull:
						if s.dayDrag.previewDurMin > 0 {
							badgeText = formatMinutesCompact(s.dayDrag.previewDurMin)
							endMin := s.dayDrag.origStartMin + s.dayDrag.previewDurMin
							targetY = baseY + (float32(endMin)-float32(startHr*60))*pxPerMin
						}
					case dayDragMoveAt:
						badgeText = formatClockHHMM(s.dayDrag.previewStartMin)
						targetY = baseY + (float32(s.dayDrag.previewStartMin)-float32(startHr*60))*pxPerMin
					}
				} else if s.dayUntimedDrag.active && s.dayUntimedDrag.moved && s.dayUntimedDrag.hoverValid {
					badgeText = formatClockHHMM(s.dayUntimedDrag.hoverMins)
					targetY = baseY + s.dayUntimedDrag.hoverLineY
				}
				if badgeText == "" {
					return
				}
				pillW := gutterW - 8
				pillH := float32(20)
				pillY := targetY - pillH*0.5
				if pillY < baseY {
					pillY = baseY
				}
				if pillY+pillH > baseY+maxH {
					pillY = max(baseY, baseY+maxH-pillH)
				}
				p.Fill(ui.Rect{X: baseX + 4, Y: pillY, W: pillW, H: pillH}, tok.Accent, float32(tok.ControlRadius))
				fontPx := float32(tok.TextMeta)
				lbl := c.ShapeText(badgeText, style.Of(style.FontSize(fontPx), style.FontFeatures("tnum")), pillW)
				p.Text(lbl, baseX+8, pillY+(pillH-fontPx)*0.35, tok.AccentText)
			}

			drawGutterConflictBars := func(p *ui.Painter, baseX, baseY, maxH float32) {
				for _, cb := range conflicts {
					cStartY := (float32(cb.StartMin) - float32(startHr*60)) * pxPerMin
					cEndY := (float32(cb.EndMin) - float32(startHr*60)) * pxPerMin
					if cEndY <= 0 || cStartY >= maxH {
						continue
					}
					if cStartY < 0 {
						cStartY = 0
					}
					if cEndY > maxH {
						cEndY = maxH
					}
					ch := cEndY - cStartY
					if ch < 2 {
						ch = 2
					}
					p.Fill(ui.Rect{X: baseX, Y: baseY + cStartY, W: gutterW, H: ch}, tok.Warning.Alpha(0.12), 0)
					p.Fill(ui.Rect{X: baseX + gutterW - 3, Y: baseY + cStartY, W: 3, H: ch}, tok.Warning.Alpha(0.55), 0)
				}
			}

			renderLaneHeaderCells := func() {
				for lIdx, lane := range lanes {
					lane := lane
					if lIdx > 0 || !useHScroll {
						ui.Box().Style(style.Height(style.Fill), style.Width(1), style.Background(tok.Border))
					}
					hdrAttrs := []style.Attr{
						style.Height(dayLaneHeaderH),
						style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
						style.Justify(style.Start),
						style.Align(style.Center),
						style.Hover(style.Background(tok.GhostHover)),
					}
					if useHScroll {
						hdrAttrs = append(hdrAttrs, style.Width(laneMinW), style.NoShrink(true))
					} else {
						hdrAttrs = append(hdrAttrs, style.Grow(1), style.MinWidth(0))
					}
					hdrBtn := ui.ButtonBase().Key(fmt.Sprintf("day-lane-hdr-%d-%s", lIdx, lane.RelPath)).
						Label(lane.Title).
						Style(hdrAttrs...)
					hdrBtn.Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Box().Style(
								style.Width(float32(tok.Spacing8)),
								style.Height(float32(tok.Spacing8)),
								style.Radius(float32(tok.PillRadius)),
								style.Background(lane.Accent),
								style.NoShrink(true),
							)
							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
								ui.Text(lane.Title).Style(
									style.FontSize(float32(tok.TextData)),
									style.FontWeight(style.Semibold),
									style.TextColor(tok.Text),
									style.SingleLine(true),
									style.Ellipsis("…"),
								)
								meta := fmt.Sprintf("%d 步", len(lane.Steps))
								if lane.HandsOnMin > 0 {
									meta += " · 操作 " + formatMinutesCompact(lane.HandsOnMin)
								}
								if lane.WaitMin > 0 {
									meta += " · 等待 " + formatMinutesCompact(lane.WaitMin)
								}
								ui.Text(meta).Style(
									style.FontSize(float32(tok.TextMeta)),
									style.TextColor(tok.TextMuted),
									style.FontFeatures("tnum"),
									style.SingleLine(true),
									style.Ellipsis("…"),
								)
							})
						})
					})
					hdrBtn.OnClick(func() {
						s.openExperiment(lane.Exp)
						s.Invalidate()
					})
				}
			}

			// 2a. Sticky Swimlane Header Row (used in non-hscroll mode)
			renderLaneHeaderRow := func() {
				ui.Row().Style(style.Width(style.Fill), style.Height(dayLaneHeaderH), style.Background(tok.Surface), style.Gap(0)).Children(func() {
					ui.Row().Style(
						style.Width(gutterW),
						style.Height(dayLaneHeaderH),
						style.NoShrink(true),
						style.Padding(float32(tok.Spacing8), float32(tok.Spacing8)),
						style.Align(style.Center),
						style.Justify(style.End),
					).Children(func() {
						ui.Text("时间").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
					})
					renderLaneHeaderCells()
				})
			}

			renderAxisBody := func(includeGutter bool) {
				localGutterW := float32(0)
				if includeGutter {
					localGutterW = gutterW
				}
				axisBox := ui.Box().Key("day-axis-canvas").Label("日视图时间轴").Style(
					style.Width(style.Fill),
					style.Height(totalGridH),
				)
				s.dayAxisRepaint = func() { axisBox.Repaint() }

				// Blank time-axis vertical drag-select (>=12px, 15m snap, Esc cancel) & double-click popover.
				axisBox.OnPointer(func(ev ui.PointerEvent) {
					if s.AnyModalOpen() || ex.slotPopover.open || s.dayDrag.active || s.dayUntimedDrag.active {
						return
					}
					resolveDaySlot := func(winPt ui.Point, mods ui.Modifiers) (lIdx int, laneRel string, mins int, localY float32, ok bool) {
						bounds := axisBox.LayoutBounds()
						if bounds.W <= localGutterW || bounds.H <= 0 {
							bounds = s.dayAxisBounds
						}
						gridW := bounds.W - localGutterW
						if gridW <= 0 || bounds.H <= 0 || len(lanes) == 0 {
							return 0, "", 0, 0, false
						}
						relX := winPt.X - bounds.X
						relY := winPt.Y - bounds.Y
						if relX < localGutterW || relX > bounds.W || relY < 0 || relY > bounds.H {
							return 0, "", 0, 0, false
						}
						lW := gridW / float32(len(lanes))
						if useHScroll {
							lW = laneMinW
						}
						lIdx = int((relX - localGutterW) / lW)
						if lIdx < 0 {
							lIdx = 0
						}
						if lIdx >= len(lanes) {
							lIdx = len(lanes) - 1
						}
						snapUnit := 15
						if mods&ui.Shift != 0 {
							snapUnit = 5
						}
						mins = snapDayTimeMin(float64(startHr*60)+float64(relY)/float64(dayRowH)*60.0, snapUnit, startHr, endHr)
						return lIdx, lanes[lIdx].RelPath, mins, relY, true
					}
					switch ev.Kind {
					case ui.PointerPress:
						if ev.Button != 0 {
							return
						}
						if lIdx, laneRel, mins, localY, ok := resolveDaySlot(ev.Window, ev.Mods); ok {
							ex.blankRangeDrag = blankRangeDragState{
								active:      true,
								moved:       false,
								pressClicks: ev.Clicks,
								surface:     "day",
								ymd:         selectedYMD,
								laneIdx:     lIdx,
								laneRelPath: laneRel,
								startWin:    ev.Window,
								curWin:      ev.Window,
								startLocalY: localY,
								curLocalY:   localY,
								startMin:    mins,
								endMin:      min((endHr+1)*60, mins+15),
							}
						}
					case ui.PointerMove:
						if !ex.blankRangeDrag.active || ex.blankRangeDrag.surface != "day" {
							return
						}
						ex.blankRangeDrag.curWin = ev.Window
						dy := ev.Window.Y - ex.blankRangeDrag.startWin.Y
						if abs32Cal(dy) >= 12 {
							ex.blankRangeDrag.moved = true
							bounds := axisBox.LayoutBounds()
							if bounds.H <= 0 {
								bounds = s.dayAxisBounds
							}
							relY := clampFloat32(ev.Window.Y-bounds.Y, 0, totalGridH)
							ex.blankRangeDrag.curLocalY = relY
							snapUnit := 15
							if ev.Mods&ui.Shift != 0 {
								snapUnit = 5
							}
							aMin := snapDayTimeMin(float64(startHr*60)+float64(ex.blankRangeDrag.startLocalY)/float64(dayRowH)*60.0, snapUnit, startHr, endHr)
							bMin := snapDayTimeMin(float64(startHr*60)+float64(relY)/float64(dayRowH)*60.0, snapUnit, startHr, endHr)
							if bMin < aMin {
								aMin, bMin = bMin, aMin
							}
							if bMin-aMin < 15 {
								bMin = min((endHr+1)*60, aMin+15)
							}
							ex.blankRangeDrag.startMin = aMin
							ex.blankRangeDrag.endMin = bMin
							axisBox.Repaint()
							if ex.dayGutterRepaint != nil {
								ex.dayGutterRepaint()
							}
						}
					case ui.PointerRelease:
						if !ex.blankRangeDrag.active || ex.blankRangeDrag.surface != "day" {
							return
						}
						drag := ex.blankRangeDrag
						ex.blankRangeDrag = blankRangeDragState{}
						if drag.moved && drag.endMin > drag.startMin {
							s.openSlotSchedulePopover("day", selectedYMD, drag.startMin, drag.endMin, drag.laneRelPath)
							return
						}
						isDblClick := drag.pressClicks >= 2 || ev.Clicks >= 2
						now := time.Now()
						if !isDblClick && !ex.lastBlankClickAt.IsZero() && now.Sub(ex.lastBlankClickAt) <= 500*time.Millisecond {
							dx := ev.Window.X - ex.lastBlankClickPos.X
							dy := ev.Window.Y - ex.lastBlankClickPos.Y
							if dx*dx+dy*dy <= 64 {
								isDblClick = true
							}
						}
						if isDblClick {
							ex.lastBlankClickAt = time.Time{}
							if _, laneRel, mins, _, ok := resolveDaySlot(ev.Window, ev.Mods); ok {
								endMin := min((endHr+1)*60, mins+60)
								s.openSlotSchedulePopover("day", selectedYMD, mins, endMin, laneRel)
							}
						} else {
							ex.lastBlankClickAt = now
							ex.lastBlankClickPos = ev.Window
						}
					case ui.PointerCancel:
						ex.blankRangeDrag = blankRangeDragState{}
						axisBox.Repaint()
						if ex.dayGutterRepaint != nil {
							ex.dayGutterRepaint()
						}
					}
				})

				axisBox.Draw(func(p *ui.Painter, r ui.Rect) {
					s.dayAxisBounds = r
					gridW := r.W - localGutterW
					if gridW <= 0 {
						return
					}
					laneCount := len(lanes)
					if laneCount <= 0 {
						return
					}
					laneW := gridW / float32(laneCount)
					if useHScroll {
						laneW = laneMinW
					}

					// 1. Horizontal hour & half-hour guide lines
					for hr := startHr; hr <= endHr; hr++ {
						y := r.Y + float32(hr-startHr)*dayRowH
						if hr > startHr {
							p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: 1}, tok.Border, 0)
						}
						halfY := y + dayRowH*0.5
						p.Fill(ui.Rect{X: r.X + localGutterW, Y: halfY, W: r.W - localGutterW, H: 1}, tok.Border.Alpha(0.32), 0)
					}
					p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, tok.Border.Alpha(0.6), 0)

					// 2. Vertical swimlane dividers
					for lIdx := 0; lIdx < laneCount; lIdx++ {
						if lIdx == 0 && !includeGutter {
							continue
						}
						colX := r.X + localGutterW + float32(lIdx)*laneW
						p.Fill(ui.Rect{X: colX, Y: r.Y, W: 1, H: r.H}, tok.Border, 0)
					}

					// 3. Gentle pale-yellow conflict bands (ONLY for hands_on x hands_on across different swimlanes)
					if includeGutter {
						drawGutterConflictBars(p, r.X, r.Y, r.H)
					}
					for _, cb := range conflicts {
						cStartY := (float32(cb.StartMin) - float32(startHr*60)) * pxPerMin
						cEndY := (float32(cb.EndMin) - float32(startHr*60)) * pxPerMin
						if cEndY <= 0 || cStartY >= r.H {
							continue
						}
						if cStartY < 0 {
							cStartY = 0
						}
						if cEndY > r.H {
							cEndY = r.H
						}
						ch := cEndY - cStartY
						if ch < 2 {
							ch = 2
						}
						p.Fill(ui.Rect{X: r.X + localGutterW, Y: r.Y + cStartY, W: r.W - localGutterW, H: ch}, tok.Warning.Alpha(0.05), 0)
					}

					// 4. Today live current-time line
					if selectedYMD == todayYMD && curHour >= float32(startHr) && curHour <= float32(endHr+1) {
						cy := r.Y + (curHour-float32(startHr))*dayRowH
						if includeGutter {
							dotR := float32(4)
							p.Fill(ui.Rect{X: r.X + localGutterW - dotR, Y: cy - dotR, W: dotR * 2, H: dotR * 2}, tok.Danger, dotR)
						}
						p.Fill(ui.Rect{X: r.X + localGutterW, Y: cy - 0.75, W: r.W - localGutterW, H: 1.5}, tok.Danger, 0)
					}
				})

				axisBox.Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(0)).Children(func() {
						if includeGutter {
							ui.Column().Style(style.Width(gutterW), style.Height(style.Fill), style.NoShrink(true), style.Gap(0)).Children(func() {
								for hr := startHr; hr <= endHr; hr++ {
									ui.Row().Style(
										style.Width(style.Fill),
										style.Height(dayRowH),
										style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
										style.Align(style.Start),
										style.Justify(style.End),
									).Children(func() {
										ui.Textf("%02d:00", hr).Style(
											style.FontSize(float32(tok.TextMeta)),
											style.TextColor(tok.TextMuted),
											style.FontFeatures("tnum"),
											style.SingleLine(true),
										)
									})
								}
							})
						}

						// Parallel vertical swimlane columns
						for lIdx, lane := range lanes {
							lIdx, lane := lIdx, lane
							colAttrs := []style.Attr{style.Height(style.Fill)}
							if useHScroll {
								colAttrs = append(colAttrs, style.Width(laneMinW), style.NoShrink(true))
							} else {
								colAttrs = append(colAttrs, style.Grow(1), style.MinWidth(0))
							}
							ui.Box().Key(fmt.Sprintf("day-lane-%d-%s", lIdx, lane.RelPath)).Style(colAttrs...).Children(func() {
								for _, st := range lane.Steps {
									s.renderDaySwimlaneStep(tok, lIdx, lane, st, dayRowH, pxPerMin, totalGridH, startHr, endHr, compactCard)
								}
							})
						}
					})
				})

				// Live drag overlay: blank range select, duration resize ghost, move ghost, untimed drop ghost.
				axisBox.DrawOver(func(p *ui.Painter, r ui.Rect) {
					if ex.blankRangeDrag.active && ex.blankRangeDrag.surface == "day" && ex.blankRangeDrag.moved && len(lanes) > 0 {
						gridW := r.W - localGutterW
						laneW := gridW / float32(len(lanes))
						if useHScroll {
							laneW = laneMinW
						}
						lx := r.X + localGutterW + float32(ex.blankRangeDrag.laneIdx)*laneW + 4
						lw := laneW - 8
						yTop := r.Y + (float32(ex.blankRangeDrag.startMin)-float32(startHr*60))*pxPerMin
						yBot := r.Y + (float32(ex.blankRangeDrag.endMin)-float32(startHr*60))*pxPerMin
						lh := max(float32(20), yBot-yTop)
						if lw > 4 {
							p.Fill(ui.Rect{X: lx, Y: yTop, W: lw, H: lh}, tok.Accent.Alpha(0.16), float32(tok.ControlRadius))
							p.StrokeDashed(ui.Rect{X: lx, Y: yTop, W: lw, H: lh}, tok.Accent, float32(tok.ControlRadius), 1.5)
							fontPx := float32(tok.TextMeta)
							lbl := c.ShapeText(formatSlotRangeHeader(ex.blankRangeDrag.startMin, ex.blankRangeDrag.endMin), style.Of(style.FontSize(fontPx), style.FontFeatures("tnum")), lw-8)
							p.Text(lbl, lx+4, yTop+4, tok.Accent)
						}
						if includeGutter {
							drawDragGutterBadge(p, r.X, r.Y, r.H)
						}
						return
					}
					if s.dayDrag.active && s.dayDrag.moved {
						var hasLine bool
						var targetY float32
						switch s.dayDrag.kind {
						case dayDragResize, dayDragMilestonePull:
							if s.dayDrag.previewDurMin > 0 {
								hasLine = true
								startY := r.Y + (float32(s.dayDrag.origStartMin)-float32(startHr*60))*pxPerMin
								endMin := s.dayDrag.origStartMin + s.dayDrag.previewDurMin
								targetY = r.Y + (float32(endMin)-float32(startHr*60))*pxPerMin
								if len(lanes) > 0 && s.dayDrag.laneIdx >= 0 && s.dayDrag.laneIdx < len(lanes) {
									gridW := r.W - localGutterW
									laneW := gridW / float32(len(lanes))
									if useHScroll {
										laneW = laneMinW
									}
									lx := r.X + localGutterW + float32(s.dayDrag.laneIdx)*laneW + 4
									lw := laneW - 8
									lh := targetY - startY
									if lw > 4 && lh > 2 {
										accent := lanes[s.dayDrag.laneIdx].Accent
										p.Fill(ui.Rect{X: lx, Y: startY, W: lw, H: lh}, accent.Alpha(0.14), float32(tok.ControlRadius))
										p.StrokeDashed(ui.Rect{X: lx, Y: startY, W: lw, H: lh}, accent, float32(tok.ControlRadius), 1.5)
									}
								}
							}
						case dayDragMoveAt:
							hasLine = true
							targetY = r.Y + (float32(s.dayDrag.previewStartMin)-float32(startHr*60))*pxPerMin
							if len(lanes) > 0 && s.dayDrag.laneIdx >= 0 && s.dayDrag.laneIdx < len(lanes) {
								gridW := r.W - localGutterW
								laneW := gridW / float32(len(lanes))
								if useHScroll {
									laneW = laneMinW
								}
								lx := r.X + localGutterW + float32(s.dayDrag.laneIdx)*laneW + 4
								lw := laneW - 8
								lh := max(float32(24), float32(s.dayDrag.origDurMin)*pxPerMin)
								if lw > 4 && lh > 2 {
									accent := lanes[s.dayDrag.laneIdx].Accent
									p.Fill(ui.Rect{X: lx, Y: targetY, W: lw, H: lh}, accent.Alpha(0.14), float32(tok.ControlRadius))
									p.StrokeDashed(ui.Rect{X: lx, Y: targetY, W: lw, H: lh}, accent, float32(tok.ControlRadius), 1.5)
								}
							}
						}
						if hasLine {
							p.Fill(ui.Rect{X: r.X + localGutterW, Y: targetY - 0.75, W: r.W - localGutterW, H: 1.5}, tok.Accent.Alpha(0.75), 0)
							if includeGutter {
								drawDragGutterBadge(p, r.X, r.Y, r.H)
							}
						}
					}
					if s.dayUntimedDrag.active && s.dayUntimedDrag.moved && s.dayUntimedDrag.hoverValid {
						yAbs := r.Y + s.dayUntimedDrag.hoverLineY
						ghostH := dayRowH * 0.5
						p.Fill(ui.Rect{X: r.X + localGutterW + 4, Y: yAbs, W: r.W - localGutterW - 8, H: ghostH}, tok.AccentSoftBg.Alpha(0.72), float32(tok.ControlRadius))
						p.StrokeDashed(ui.Rect{X: r.X + localGutterW + 4, Y: yAbs, W: r.W - localGutterW - 8, H: ghostH}, tok.Accent, float32(tok.ControlRadius), 1.5)
						if includeGutter {
							drawDragGutterBadge(p, r.X, r.Y, r.H)
						}
					}
				})
			}

			showFoldTop := dayBounds.ShowEarlyRail || (ex.expandDay24h && !dayBounds.HasEarlySteps)
			showFoldBot := dayBounds.ShowLateRail || (ex.expandDay24h && !dayBounds.HasLateSteps)
			renderFoldTop := func() {
				if dayBounds.ShowEarlyRail {
					s.renderCalendarFoldRail(tok, "day-fold-early", "☾ 00–07", false, func() {
						ex.expandDay24h = true
						s.Invalidate()
					})
				} else if ex.expandDay24h && !dayBounds.HasEarlySteps {
					s.renderCalendarFoldRail(tok, "day-fold-collapse-top", "☾ 00–07 · 收起", true, func() {
						ex.expandDay24h = false
						s.Invalidate()
					})
				}
			}
			renderFoldBot := func() {
				if dayBounds.ShowLateRail {
					s.renderCalendarFoldRail(tok, "day-fold-late", "☾ 22–24", false, func() {
						ex.expandDay24h = true
						s.Invalidate()
					})
				} else if ex.expandDay24h && !dayBounds.HasLateSteps {
					s.renderCalendarFoldRail(tok, "day-fold-collapse-bot", "☾ 22–24 · 收起", true, func() {
						ex.expandDay24h = false
						s.Invalidate()
					})
				}
			}

			if useHScroll {
				// Sticky left time gutter pinned OUTSIDE the horizontal ScrollView of >4 lanes!
				lanesTotalW := float32(len(lanes)) * laneMinW
				ui.ScrollView().Key("day-vscroll").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Gap(0)).Children(func() {
						// Pinned left gutter column
						ui.Column().Key("day-sticky-gutter").Label("固定时间轴").Style(
							style.Width(gutterW),
							style.NoShrink(true),
							style.Background(tok.Surface),
							style.Gap(0),
						).Children(func() {
							ui.Row().Style(
								style.Width(style.Fill),
								style.Height(dayLaneHeaderH),
								style.Padding(float32(tok.Spacing8), float32(tok.Spacing8)),
								style.Align(style.Center),
								style.Justify(style.End),
							).Children(func() {
								ui.Text("时间").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
							})
							ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border))
							if showFoldTop {
								ui.Box().Style(style.Width(style.Fill), style.Height(dayFoldRailH))
							}
							gutterAxis := ui.Box().Key("day-sticky-gutter-axis").Style(style.Width(style.Fill), style.Height(totalGridH))
							ex.dayGutterRepaint = func() { gutterAxis.Repaint() }
							gutterAxis.Draw(func(p *ui.Painter, r ui.Rect) {
								for hr := startHr; hr <= endHr; hr++ {
									y := r.Y + float32(hr-startHr)*dayRowH
									if hr > startHr {
										p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: 1}, tok.Border, 0)
									}
								}
								p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, tok.Border.Alpha(0.6), 0)
								drawGutterConflictBars(p, r.X, r.Y, r.H)
								if selectedYMD == todayYMD && curHour >= float32(startHr) && curHour <= float32(endHr+1) {
									cy := r.Y + (curHour-float32(startHr))*dayRowH
									p.Fill(ui.Rect{X: r.X + r.W - 4, Y: cy - 4, W: 8, H: 8}, tok.Danger, 4)
								}
							})
							gutterAxis.Children(func() {
								ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(0)).Children(func() {
									for hr := startHr; hr <= endHr; hr++ {
										ui.Row().Style(
											style.Width(style.Fill),
											style.Height(dayRowH),
											style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
											style.Align(style.Start),
											style.Justify(style.End),
										).Children(func() {
											ui.Textf("%02d:00", hr).Style(
												style.FontSize(float32(tok.TextMeta)),
												style.TextColor(tok.TextMuted),
												style.FontFeatures("tnum"),
												style.SingleLine(true),
											)
										})
									}
								})
							})
							gutterAxis.DrawOver(func(p *ui.Painter, r ui.Rect) {
								drawDragGutterBadge(p, r.X, r.Y, r.H)
							})
							if showFoldBot {
								ui.Box().Style(style.Width(style.Fill), style.Height(dayFoldRailH))
							}
						})
						ui.Box().Style(style.Width(1), style.Height(style.Fill), style.Background(tok.Border))

						// Horizontally scrollable parallel experiment lanes ONLY
						ui.ScrollView().Key("day-hscroll").Style(style.Grow(1), style.MinWidth(0)).Children(func() {
							ui.Column().Style(style.Width(lanesTotalW), style.Gap(0)).Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.Height(dayLaneHeaderH), style.Background(tok.Surface), style.Gap(0)).Children(func() {
									renderLaneHeaderCells()
								})
								ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border))
								renderFoldTop()
								renderAxisBody(false)
								renderFoldBot()
							})
						})
					})
				})
			} else {
				ex.dayGutterRepaint = nil
				renderLaneHeaderRow()
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border))
				ui.ScrollView().Key("day-vscroll").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
					renderFoldTop()
					renderAxisBody(true)
					renderFoldBot()
				})
			}
		})
		s.renderSlotSchedulePopover(tok)
	})
}

func (s *Shell) renderDayEmptyState(tok theme.Tokens, selectedYMD string, hasUntimed bool) {
	ui.Column().Key("day-empty-state").Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Padding(float32(tok.Spacing32)),
		style.Gap(float32(tok.Spacing12)),
	).Children(func() {
		ui.Icon(lucide.CalendarDays()).Style(
			style.Width(float32(tok.Spacing24)),
			style.Height(float32(tok.Spacing24)),
			style.TextColor(tok.TextMuted),
		)
		msg := "当日暂无已排期实验"
		if hasUntimed {
			msg = "点击或拖入上方待定时实验到时间轴"
		}
		ui.Text(msg).Style(
			style.FontSize(float32(tok.TextBody)),
			style.TextColor(tok.TextMuted),
		)
		if s.OnCreateForDate != nil || s.OnCreate != nil {
			components.Button("+ 在此日新建实验", components.ButtonSecondary).OnClick(func() {
				s.triggerCreateForDate(selectedYMD)
				s.Invalidate()
			})
		}
	})
}

func (s *Shell) renderDayUntimedStrip(tok theme.Tokens, untimed []dayUntimedEntry, lanes []daySwimlane, gutterW, dayRowH float32, startHr, endHr int) {
	stripBg := tok.Elevated
	pillBg := tok.Surface.Alpha(0.86)
	pillHover := tok.Surface
	dashCol := tok.BorderStrong.Alpha(0.55)
	if tok.Dark {
		stripBg = tok.Surface
		pillBg = tok.Fill2
		pillHover = tok.Fill3
		dashCol = tok.BorderStrong.Alpha(0.75)
	}
	ui.Row().Key("day-untimed-strip").Label("日视图待定时区").Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		style.Radius(float32(tok.ControlRadius)),
		style.Background(stripBg),
		style.BorderWidth(1),
		style.BorderColor(tok.Border),
		style.Wrap(true),
		style.Align(style.Center),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		ui.Text("待定时区").Style(
			style.FontSize(float32(tok.TextMeta)),
			style.FontWeight(style.Semibold),
			style.TextColor(tok.TextMuted),
			style.SingleLine(true),
		)
		for uIdx, entry := range untimed {
			uIdx, entry := uIdx, entry
			_, accent, _ := experimentPillColors(tok, entry.Exp)
			pill := ui.ButtonBase().Key(fmt.Sprintf("day-untimed-%d-%s-%s", uIdx, entry.RelPath, entry.Step.StepID)).
				Label("待定时 " + entry.Label).
				Style(
					style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(pillBg),
					style.Hover(style.Background(pillHover)),
					style.Cursor(style.CursorGrab),
				)
			pill.Draw(func(p *ui.Painter, r ui.Rect) {
				p.StrokeDashed(r, dashCol, float32(tok.ControlRadius), 1)
			})
			pill.Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Box().Style(
						style.Width(float32(tok.Spacing4)*1.5),
						style.Height(float32(tok.Spacing4)*1.5),
						style.Radius(float32(tok.PillRadius)),
						style.Background(accent),
						style.NoShrink(true),
					)
					ui.Text(entry.Label).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.FontWeight(style.Medium),
						style.TextColor(tok.Text),
						style.SingleLine(true),
					)
					ui.Text("待定").Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.SingleLine(true),
					)
				})
			})
			components.Tooltip(pill, "点击快速排入时间轴，或拖至下方具体时段")
			pill.OnPointer(func(ev ui.PointerEvent) {
				switch ev.Kind {
				case ui.PointerPress:
					if ev.Button == 0 {
						s.dayUntimedDrag = dayUntimedDragState{
							active:   true,
							entry:    entry,
							startWin: ev.Window,
							curWin:   ev.Window,
						}
					}
				case ui.PointerMove:
					if !s.dayUntimedDrag.active {
						return
					}
					s.dayUntimedDrag.curWin = ev.Window
					dx := ev.Window.X - s.dayUntimedDrag.startWin.X
					dy := ev.Window.Y - s.dayUntimedDrag.startWin.Y
					if dx*dx+dy*dy >= 16 {
						s.dayUntimedDrag.moved = true
					}
					ab := s.dayAxisBounds
					if s.dayUntimedDrag.moved && ab.W > 0 && ab.H > 0 &&
						ev.Window.X >= ab.X && ev.Window.X <= ab.X+ab.W &&
						ev.Window.Y >= ab.Y && ev.Window.Y <= ab.Y+ab.H {
						relY := ev.Window.Y - ab.Y
						mins, lineY := snapWeekDropMinutes30(relY, dayRowH, startHr, endHr)
						s.dayUntimedDrag.hoverValid = true
						s.dayUntimedDrag.hoverMins = mins
						s.dayUntimedDrag.hoverLineY = lineY
					} else {
						s.dayUntimedDrag.hoverValid = false
					}
					if s.dayAxisRepaint != nil {
						s.dayAxisRepaint()
					}
					if ex := s.calExtra(); ex != nil && ex.dayGutterRepaint != nil {
						ex.dayGutterRepaint()
					}
				case ui.PointerRelease:
					if !s.dayUntimedDrag.active {
						return
					}
					st := s.dayUntimedDrag
					s.dayUntimedDrag = dayUntimedDragState{}
					if st.moved {
						ab := s.dayAxisBounds
						if ab.W > 0 && ab.H > 0 &&
							ev.Window.X >= ab.X && ev.Window.X <= ab.X+ab.W &&
							ev.Window.Y >= ab.Y && ev.Window.Y <= ab.Y+ab.H {
							mins, _ := snapWeekDropMinutes30(ev.Window.Y-ab.Y, dayRowH, startHr, endHr)
							s.landDayUntimedEntry(st.entry, mins)
							return
						}
						if st.hoverValid {
							s.landDayUntimedEntry(st.entry, st.hoverMins)
							return
						}
						s.Invalidate()
						return
					}
					// Plain click on untimed pill in Day View lands it cleanly at next free slot!
					s.landDayUntimedEntry(st.entry, nextDefaultUntimedSlotMin(lanes))
				case ui.PointerCancel:
					s.dayUntimedDrag = dayUntimedDragState{}
					s.Invalidate()
				}
			})
			kit.ContextMenu(pill, tok, func(m *kit.Menu) {
				m.Item("打开").OnClick(func() {
					if entry.StepIdx >= 0 && entry.Step.StepID != "" {
						s.openCalendarStep(entry.Exp, entry.Step.StepID)
						return
					}
					s.openExperiment(entry.Exp)
					s.Invalidate()
				})
				canSetStart := s.OnCalendarSetStartTime != nil || s.OnRescheduleExperiment != nil || (entry.StepIdx >= 0 && s.OnCalendarStepUpdateAt != nil)
				if canSetStart {
					m.Item("排到 09:00").OnClick(func() {
						s.landDayUntimedEntry(entry, 9*60)
						if entry.StepIdx < 0 && s.OnCalendarSetStartTime == nil && s.OnRescheduleExperiment != nil && entry.RelPath != "" {
							s.OnRescheduleExperiment(entry.RelPath, entry.YMD, "09:00")
							s.Invalidate()
						}
					})
				}
				if s.OnSetExperimentDate != nil && entry.RelPath != "" {
					m.Item("清除排期日期").OnClick(func() {
						s.OnSetExperimentDate(entry.RelPath, "")
						s.Invalidate()
					})
				}
			})
		}
	})
}

func (s *Shell) attachDayStepContextMenu(el ui.Element, tok theme.Tokens, lane daySwimlane, st dayLaneStep, endHr int) {
	kit.ContextMenu(el, tok, func(m *kit.Menu) {
		m.Item("打开并定位步骤").OnClick(func() {
			s.openCalendarStep(lane.Exp, st.Step.StepID)
		})
		if s.OnCalendarStepToggleMode != nil || st.Step.StepID != "" {
			m.Item("切换 人工操作 / 等待").OnClick(func() {
				s.applyDayStepToggleMode(lane.ExpIdx, st.StepIdx, lane.RelPath, st.Step.StepID, st.ActionKind)
			})
		}
		m.Submenu("调整时长", func(sub *kit.Menu) {
			for _, opt := range []struct {
				label string
				mins  int
			}{
				{"15 分钟", 15},
				{"30 分钟", 30},
				{"1 小时", 60},
				{"2 小时", 120},
			} {
				opt := opt
				it := sub.Item(opt.label).OnClick(func() {
					s.applyDayStepDuration(lane.ExpIdx, st.StepIdx, lane.RelPath, st.Step.StepID, opt.mins)
				})
				if st.HasDuration && st.DurationMin == opt.mins {
					it.Checked(true)
				}
			}
		})
		if s.OnCalendarStepUpdateAt != nil || st.Step.StepID != "" {
			m.Item("顺延 30 分钟").OnClick(func() {
				nextMin := st.StartMin + 30
				maxMin := endHr*60 + 45
				if nextMin > maxMin {
					nextMin = maxMin
				}
				s.applyDayStepAt(lane.ExpIdx, st.StepIdx, lane.RelPath, st.Step.StepID, nextMin)
			})
		}
	})
}

func (s *Shell) renderDaySwimlaneStep(
	tok theme.Tokens,
	laneIdx int,
	lane daySwimlane,
	st dayLaneStep,
	dayRowH, pxPerMin, totalGridH float32,
	startHr, endHr int,
	compactCard bool,
) {
	effStartMin := st.StartMin
	effDurMin := st.DurationMin

	isDraggingThis := s.dayDrag.active && s.dayDrag.moved &&
		s.dayDrag.relPath == lane.RelPath && s.dayDrag.stepID == st.Step.StepID
	if isDraggingThis {
		switch s.dayDrag.kind {
		case dayDragResize, dayDragMilestonePull:
			if s.dayDrag.previewDurMin > 0 {
				effDurMin = s.dayDrag.previewDurMin
			}
		case dayDragMoveAt:
			effStartMin = s.dayDrag.previewStartMin
		}
	}

	// Never silently drop steps! startHr..endHr already auto-expands via resolveDayHourBoundsForLanes.
	topY := (float32(effStartMin) - float32(startHr*60)) * pxPerMin
	if topY < 0 {
		topY = 0
	}
	if topY > totalGridH-4 {
		topY = max(0, totalGridH-4)
	}
	stepKey := fmt.Sprintf("%d-%s-%s", laneIdx, lane.RelPath, st.Step.StepID)

	// Case 3: Step with HasDuration == false -> Zero-height milestone tick line
	// (NEVER fabricate block height!) + pull-down handle to assign real duration.
	// Note: branch on !st.HasDuration (committed state) so day-pull handle stays
	// mounted and retains pointer capture until PointerRelease commits duration.
	if !st.HasDuration {
		tickBoxH := float32(tok.Spacing32)
		tickTop := topY - float32(tok.Spacing4)
		if tickTop < 0 {
			tickTop = 0
		}
		if tickTop+tickBoxH > totalGridH {
			tickTop = totalGridH - tickBoxH
		}

		tickWrap := ui.Box().Key("day-milestone-"+stepKey).Label("检查点 "+st.Step.Title).Style(
			style.Position(style.Absolute),
			style.Left(float32(tok.Spacing4)),
			style.Right(float32(tok.Spacing4)),
			style.Top(tickTop),
			style.Height(tickBoxH),
		)
		s.attachDayStepContextMenu(tickWrap, tok, lane, st, endHr)
		tickWrap.Draw(func(p *ui.Painter, r ui.Rect) {
			lineY := r.Y + float32(tok.Spacing4)
			dotR := float32(3)
			p.Fill(ui.Rect{X: r.X, Y: lineY - dotR, W: dotR * 2, H: dotR * 2}, lane.Accent, dotR)
			p.Fill(ui.Rect{X: r.X + dotR*2, Y: lineY - 0.75, W: r.W - dotR*2, H: 1.5}, lane.Accent.Alpha(0.70), 0)
		})
		tickWrap.Children(func() {
			// Compact inline milestone label ("· 11:30 镜检拍照") + accessible +15m button
			ui.Row().Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing4), float32(tok.Spacing4), 0, float32(tok.Spacing8)),
				style.Align(style.Center),
				style.Gap(float32(tok.Spacing4)),
			).Children(func() {
				labelStr := fmt.Sprintf("· %s %s", formatClockHHMM(effStartMin), firstNonEmptyStr(st.Step.Title, "检查点"))
				titleBtn := ui.ButtonBase().Key("day-ms-open-"+stepKey).Label(labelStr).Style(
					style.Grow(1),
					style.MinWidth(0),
					style.Justify(style.Start),
					style.Padding(0, float32(tok.Spacing4)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.Surface.Alpha(0.92)),
					style.Hover(style.Background(tok.GhostHover)),
				)
				titleBtn.Children(func() {
					ui.Text(labelStr).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.FontWeight(style.Medium),
						style.TextColor(tok.Text),
						style.FontFeatures("tnum"),
						style.SingleLine(true),
						style.Ellipsis("…"),
					)
				})
				titleBtn.OnClick(func() {
					s.openCalendarStep(lane.Exp, st.Step.StepID)
				})
				s.attachDayStepContextMenu(titleBtn, tok, lane, st, endHr)

				addBtn := ui.ButtonBase().Key("day-ms-add15-"+stepKey).Label("设为15分钟 "+st.Step.Title).Style(
					style.Padding(0, float32(tok.Spacing4)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.Surface.Alpha(0.90)),
					style.BorderWidth(1),
					style.BorderColor(tok.BorderSubtle),
					style.Hover(style.Background(tok.GhostHover)),
					style.NoShrink(true),
				)
				addBtn.Children(func() {
					ui.Text("+15m").Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.FontFeatures("tnum"),
						style.SingleLine(true),
					)
				})
				components.Tooltip(addBtn, "设为 15 分钟时长，或向下拖拽下方手柄指定时长")
				addBtn.OnClick(func() {
					s.applyDayStepDuration(lane.ExpIdx, st.StepIdx, lane.RelPath, st.Step.StepID, 15)
				})
			})

			// Pull-down drag handle along the bottom 8px of the milestone tick
			pullHandle := ui.Box().Key("day-pull-"+stepKey).Label("拉出时长 "+st.Step.Title).Style(
				style.Position(style.Absolute),
				style.Left(0),
				style.Right(0),
				style.Bottom(0),
				style.Height(float32(tok.Spacing8)),
				style.Cursor(style.CursorResizeNS),
			)
			pullHandle.Draw(func(p *ui.Painter, r ui.Rect) {
				gripW := min(float32(28), r.W*0.4)
				gx := r.X + (r.W-gripW)*0.5
				gy := r.Y + r.H*0.5 - 1
				col := lane.Accent.Alpha(0.42)
				if p.Hovered() {
					col = lane.Accent
				}
				p.Fill(ui.Rect{X: gx, Y: gy, W: gripW, H: 2}, col, 1)
			})
			components.Tooltip(pullHandle, "向下拖拽拉出该步骤的持续时长（按住 Shift 以 5 分钟精调）")
			pullHandle.OnPointer(func(ev ui.PointerEvent) {
				switch ev.Kind {
				case ui.PointerPress:
					if ev.Button == 0 {
						s.dayDrag = dayStepDragState{
							active:          true,
							kind:            dayDragMilestonePull,
							expIdx:          lane.ExpIdx,
							stepIdx:         st.StepIdx,
							relPath:         lane.RelPath,
							stepID:          st.Step.StepID,
							stepTitle:       st.Step.Title,
							laneIdx:         laneIdx,
							startWinY:       ev.Window.Y,
							curWinY:         ev.Window.Y,
							origStartMin:    st.StartMin,
							previewStartMin: st.StartMin,
							origHasDur:      false,
							origDurMin:      0,
							previewDurMin:   0,
						}
					}
				case ui.PointerMove:
					if !s.dayDrag.active || s.dayDrag.kind != dayDragMilestonePull {
						return
					}
					s.dayDrag.curWinY = ev.Window.Y
					dy := ev.Window.Y - s.dayDrag.startWinY
					if dy >= 4 {
						s.dayDrag.moved = true
						snapUnit := 15
						if ev.Mods&ui.Shift != 0 {
							snapUnit = 5
						}
						s.dayDrag.previewDurMin = snapStepDurationMin(float64(dy)/float64(pxPerMin), snapUnit)
					} else {
						s.dayDrag.previewDurMin = 0
					}
					if s.dayAxisRepaint != nil {
						s.dayAxisRepaint()
					}
				case ui.PointerRelease:
					if !s.dayDrag.active || s.dayDrag.kind != dayDragMilestonePull {
						return
					}
					drag := s.dayDrag
					s.dayDrag = dayStepDragState{}
					dy := ev.Window.Y - drag.startWinY
					if dy >= 4 {
						snapUnit := 15
						if ev.Mods&ui.Shift != 0 {
							snapUnit = 5
						}
						newMin := snapStepDurationMin(float64(dy)/float64(pxPerMin), snapUnit)
						s.applyDayStepDuration(drag.expIdx, drag.stepIdx, drag.relPath, drag.stepID, newMin)
						return
					}
					s.Invalidate()
				case ui.PointerCancel:
					s.dayDrag = dayStepDragState{}
					s.Invalidate()
				}
			})
		})
		return
	}

	// Case 1 & 2: Step with HasDuration == true (hands_on solid vs wait translucent/dashed)
	minCardH := float32(tok.Spacing24)
	if compactCard {
		minCardH = float32(tok.Spacing32) + float32(tok.Spacing8)
	}
	cardH := float32(effDurMin) * pxPerMin
	if cardH < minCardH {
		cardH = minCardH
	}
	if maxH := totalGridH - topY; maxH > 0 && cardH > maxH {
		cardH = maxH
	}

	isWait := st.ActionKind == "wait"
	cardBg := lane.Bg
	cardBorderCol := lane.Accent.Alpha(0.32)
	cardBorderW := float32(1)
	if isWait {
		cardBg = tok.Surface.Alpha(0.45)
		cardBorderCol = style.Transparent
		cardBorderW = 0
	}
	if isDraggingThis {
		cardBorderCol = tok.Accent
		cardBorderW = 1.5
	}

	cardWrap := ui.Box().Key("day-step-"+stepKey).Label(st.Step.Title).Style(
		style.Position(style.Absolute),
		style.Left(float32(tok.Spacing4)),
		style.Right(float32(tok.Spacing4)),
		style.Top(topY),
		style.Height(cardH),
		style.Radius(float32(tok.ControlRadius)),
		style.Background(cardBg),
		style.BorderWidth(cardBorderW),
		style.BorderColor(cardBorderCol),
		style.Overflow(style.Clip),
	)
	s.attachDayStepContextMenu(cardWrap, tok, lane, st, endHr)

	// Draw solid left accent bar (hands_on) or dashed border + dashed left bar (wait)
	cardWrap.Draw(func(p *ui.Painter, r ui.Rect) {
		barW := float32(tok.Spacing4) * 0.75
		if isWait {
			p.StrokeDashed(r, lane.Accent.Alpha(0.42), float32(tok.ControlRadius), 1)
			segH := float32(5)
			gapH := float32(4)
			for y := r.Y + 3; y < r.Y+r.H-3; y += segH + gapH {
				h := segH
				if y+h > r.Y+r.H-3 {
					h = (r.Y + r.H - 3) - y
				}
				if h > 0 {
					p.Fill(ui.Rect{X: r.X + 2, Y: y, W: barW, H: h}, lane.Accent.Alpha(0.55), 1)
				}
			}
			return
		}
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: barW, H: r.H}, lane.Accent, 0)
	})

	cardWrap.Children(func() {
		// Child 1: Main interactive card body (supports vertical drag to adjust at time + double-click open)
		bodyPadR := float32(tok.Spacing8)
		bodyPadB := float32(tok.Spacing8)
		bodyPadL := float32(tok.Spacing12)
		if compactCard {
			bodyPadR = float32(tok.Spacing4)
			bodyPadB = float32(tok.Spacing4)
			bodyPadL = float32(tok.Spacing8)
		}
		bodyBox := ui.Box().Key("day-body-"+stepKey).Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.Padding(float32(tok.Spacing4)*0.5, bodyPadR, bodyPadB, bodyPadL),
			style.Cursor(style.CursorGrab),
		)
		s.attachDayStepContextMenu(bodyBox, tok, lane, st, endHr)
		bodyBox.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button == 0 {
					s.dayDrag = dayStepDragState{
						active:          true,
						kind:            dayDragMoveAt,
						expIdx:          lane.ExpIdx,
						stepIdx:         st.StepIdx,
						relPath:         lane.RelPath,
						stepID:          st.Step.StepID,
						stepTitle:       st.Step.Title,
						laneIdx:         laneIdx,
						startWinY:       ev.Window.Y,
						curWinY:         ev.Window.Y,
						origStartMin:    st.StartMin,
						previewStartMin: st.StartMin,
						origHasDur:      true,
						origDurMin:      st.DurationMin,
						previewDurMin:   st.DurationMin,
					}
				}
			case ui.PointerMove:
				if !s.dayDrag.active || s.dayDrag.kind != dayDragMoveAt {
					return
				}
				s.dayDrag.curWinY = ev.Window.Y
				dy := ev.Window.Y - s.dayDrag.startWinY
				if abs32Cal(dy) >= 4 {
					s.dayDrag.moved = true
					snapUnit := 15
					if ev.Mods&ui.Shift != 0 {
						snapUnit = 5
					}
					s.dayDrag.previewStartMin = snapDayTimeMin(
						float64(s.dayDrag.origStartMin)+float64(dy)/float64(pxPerMin),
						snapUnit, startHr, endHr,
					)
					if s.dayAxisRepaint != nil {
						s.dayAxisRepaint()
					}
					if ex := s.calExtra(); ex != nil && ex.dayGutterRepaint != nil {
						ex.dayGutterRepaint()
					}
				}
			case ui.PointerRelease:
				if !s.dayDrag.active || s.dayDrag.kind != dayDragMoveAt {
					return
				}
				drag := s.dayDrag
				s.dayDrag = dayStepDragState{}
				dy := ev.Window.Y - drag.startWinY
				if drag.moved || abs32Cal(dy) >= 4 {
					snapUnit := 15
					if ev.Mods&ui.Shift != 0 {
						snapUnit = 5
					}
					nextStart := snapDayTimeMin(
						float64(drag.origStartMin)+float64(dy)/float64(pxPerMin),
						snapUnit, startHr, endHr,
					)
					if nextStart != drag.origStartMin {
						s.applyDayStepAt(drag.expIdx, drag.stepIdx, drag.relPath, drag.stepID, nextStart)
						return
					}
				} else if ev.Clicks >= 2 {
					s.openCalendarStep(lane.Exp, st.Step.StepID)
					return
				}
				s.Invalidate()
			case ui.PointerCancel:
				s.dayDrag = dayStepDragState{}
				s.Invalidate()
			}
		})

		timeDurStr := fmt.Sprintf("%s · %s", formatClockHHMM(effStartMin), formatMinutesCompact(effDurMin))
		compactTimeDurStr := fmt.Sprintf("%s·%s", formatClockHHMM(effStartMin), formatMinutesCompact(effDurMin))
		modeLabel := "操作"
		modeBg := lane.Accent.Alpha(0.16)
		modeFg := tok.Text
		if isWait {
			modeLabel = "等待"
			modeBg = tok.Elevated
			modeFg = tok.TextMuted
		}

		renderTitleBtn := func() {
			titleBtn := ui.ButtonBase().Key("day-title-"+stepKey).Label("打开步骤 "+st.Step.Title).Style(
				style.Grow(1),
				style.MinWidth(0),
				style.Justify(style.Start),
			)
			titleBtn.Children(func() {
				ui.Text(firstNonEmptyStr(st.Step.Title, "步骤")).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.FontWeight(style.Semibold),
					style.TextColor(tok.Text),
					style.SingleLine(true),
					style.Ellipsis("…"),
				)
			})
			titleBtn.OnClick(func() {
				s.openCalendarStep(lane.Exp, st.Step.StepID)
			})
			s.attachDayStepContextMenu(titleBtn, tok, lane, st, endHr)
		}

		renderStepControls := func(compact bool) {
			timeTxt := timeDurStr
			modePadX := float32(tok.Spacing4)
			stepPadX := float32(tok.Spacing4) * 0.5
			if compact {
				timeTxt = compactTimeDurStr
				modePadX = float32(tok.Spacing4) * 0.5
				stepPadX = float32(tok.Spacing4) * 0.25
			}
			timeAttrs := []style.Attr{
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.TextMuted),
				style.FontFeatures("tnum"),
				style.SingleLine(true),
			}
			if compact {
				timeAttrs = append(timeAttrs, style.Grow(1), style.MinWidth(0), style.Ellipsis("…"))
			} else {
				timeAttrs = append(timeAttrs, style.NoShrink(true))
			}
			ui.Text(timeTxt).Style(timeAttrs...)

			// Tiny mode toggle pill (操作 <-> 等待)
			modeBtn := ui.ButtonBase().Key("day-mode-"+stepKey).Label("切换模式 "+st.Step.Title).Style(
				style.Padding(0, modePadX),
				style.Radius(float32(tok.PillRadius)),
				style.Background(modeBg),
				style.BorderWidth(1),
				style.BorderColor(tok.BorderSubtle),
				style.Hover(style.Background(tok.GhostHover)),
				style.NoShrink(true),
			)
			modeBtn.Children(func() {
				ui.Text(modeLabel).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.FontWeight(style.Medium),
					style.TextColor(modeFg),
					style.SingleLine(true),
				)
			})
			components.Tooltip(modeBtn, "点击切换人工操作 / 等待")
			modeBtn.OnClick(func() {
				s.applyDayStepToggleMode(lane.ExpIdx, st.StepIdx, lane.RelPath, st.Step.StepID, st.ActionKind)
			})

			// Accessible -15m / +15m fallback micro-controls
			decBtn := ui.ButtonBase().Key("day-dec-"+stepKey).Label("缩短15分 "+st.Step.Title).Style(
				style.Padding(0, stepPadX),
				style.Radius(float32(tok.ControlRadius)),
				style.Hover(style.Background(tok.GhostHover)),
				style.NoShrink(true),
			)
			decBtn.Children(func() {
				ui.Text("-15m").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
			})
			decBtn.OnClick(func() {
				next := effDurMin - 15
				if next < dayStepMinDurMin {
					next = dayStepMinDurMin
				}
				s.applyDayStepDuration(lane.ExpIdx, st.StepIdx, lane.RelPath, st.Step.StepID, next)
			})

			incBtn := ui.ButtonBase().Key("day-inc-"+stepKey).Label("延长15分 "+st.Step.Title).Style(
				style.Padding(0, stepPadX),
				style.Radius(float32(tok.ControlRadius)),
				style.Hover(style.Background(tok.GhostHover)),
				style.NoShrink(true),
			)
			incBtn.Children(func() {
				ui.Text("+15m").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
			})
			incBtn.OnClick(func() {
				next := effDurMin + 15
				if next > dayStepMaxDurMin {
					next = dayStepMaxDurMin
				}
				s.applyDayStepDuration(lane.ExpIdx, st.StepIdx, lane.RelPath, st.Step.StepID, next)
			})
		}

		bodyBox.Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
				if compactCard {
					// GEO-03: 2-row compact layout for mobile / narrow swimlanes so step title always
					// occupies the full card width and time/mode/-15m/+15m fit cleanly without clipping.
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(renderTitleBtn)
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(2)).Children(func() {
						renderStepControls(true)
					})
				} else {
					// Wide desktop single-row header: Step title + HH:MM · dur + mode toggle + -15m/+15m
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						renderTitleBtn()
						renderStepControls(false)
					})
				}

				// Wait badge: immediately signals researcher can slot parallel hands_on work here
				if isWait && (!compactCard || cardH >= float32(tok.Spacing48)+float32(tok.Spacing12)) {
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Box().Style(
							style.Padding(0, float32(tok.Spacing4)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(tok.Elevated.Alpha(0.85)),
							style.BorderWidth(1),
							style.BorderColor(tok.BorderSubtle),
						).Children(func() {
							ui.Text("等待空档 · 可并行").Style(
								style.FontSize(float32(tok.TextMeta)),
								style.TextColor(tok.TextMuted),
								style.SingleLine(true),
							)
						})
					})
				}
			})
		})

		// Child 2: Interactive bottom resize handle (8px hit zone, painted above card body)
		resizeHandle := ui.Box().Key("day-resize-"+stepKey).Label("调节时长 "+st.Step.Title).Style(
			style.Position(style.Absolute),
			style.Left(0),
			style.Right(0),
			style.Bottom(0),
			style.Height(float32(tok.Spacing8)),
			style.Cursor(style.CursorResizeNS),
		)
		resizeHandle.Draw(func(p *ui.Painter, r ui.Rect) {
			gripW := min(float32(32), r.W*0.35)
			gx := r.X + (r.W-gripW)*0.5
			gy := r.Y + r.H*0.5 - 1
			col := lane.Accent.Alpha(0.40)
			if p.Hovered() || isDraggingThis {
				col = lane.Accent
			}
			p.Fill(ui.Rect{X: gx, Y: gy, W: gripW, H: 2}, col, 1)
		})
		components.Tooltip(resizeHandle, "上下拖拽调节步骤时长（默认 15 分钟吸附，按住 Shift 以 5 分钟精调）")
		resizeHandle.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button == 0 {
					s.dayDrag = dayStepDragState{
						active:          true,
						kind:            dayDragResize,
						expIdx:          lane.ExpIdx,
						stepIdx:         st.StepIdx,
						relPath:         lane.RelPath,
						stepID:          st.Step.StepID,
						stepTitle:       st.Step.Title,
						laneIdx:         laneIdx,
						startWinY:       ev.Window.Y,
						curWinY:         ev.Window.Y,
						origStartMin:    st.StartMin,
						previewStartMin: st.StartMin,
						origHasDur:      true,
						origDurMin:      st.DurationMin,
						previewDurMin:   st.DurationMin,
					}
				}
			case ui.PointerMove:
				if !s.dayDrag.active || s.dayDrag.kind != dayDragResize {
					return
				}
				s.dayDrag.curWinY = ev.Window.Y
				dy := ev.Window.Y - s.dayDrag.startWinY
				if abs32Cal(dy) >= 2 {
					s.dayDrag.moved = true
					snapUnit := 15
					if ev.Mods&ui.Shift != 0 {
						snapUnit = 5
					}
					s.dayDrag.previewDurMin = snapStepDurationMin(
						float64(s.dayDrag.origDurMin)+float64(dy)/float64(pxPerMin),
						snapUnit,
					)
					if s.dayAxisRepaint != nil {
						s.dayAxisRepaint()
					}
				}
			case ui.PointerRelease:
				if !s.dayDrag.active || s.dayDrag.kind != dayDragResize {
					return
				}
				drag := s.dayDrag
				s.dayDrag = dayStepDragState{}
				dy := ev.Window.Y - drag.startWinY
				if drag.moved || abs32Cal(dy) >= 2 {
					snapUnit := 15
					if ev.Mods&ui.Shift != 0 {
						snapUnit = 5
					}
					newMin := snapStepDurationMin(
						float64(drag.origDurMin)+float64(dy)/float64(pxPerMin),
						snapUnit,
					)
					if newMin != drag.origDurMin || !drag.origHasDur {
						s.applyDayStepDuration(drag.expIdx, drag.stepIdx, drag.relPath, drag.stepID, newMin)
						return
					}
				}
				s.Invalidate()
			case ui.PointerCancel:
				s.dayDrag = dayStepDragState{}
				s.Invalidate()
			}
		})
	})
}
