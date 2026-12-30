package shell

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/schedule"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"
)

const homeWideTwoColBreakpoint = float32(820)

type homeResumeCandidate struct {
	RelPath   string
	Title     string
	StepID    string
	StepTitle string
	Badge     string
	Meta      string
	IsOverdue bool
}

type homeRecentItem struct {
	RelPath  string
	Title    string
	Folder   string
	Date     string
	HasSteps bool
}

func (s *Shell) triggerCreateBlankExperiment() {
	if s.OnCreateBlank != nil {
		s.OnCreateBlank()
		return
	}
	if s.OnVaultCreateFile != nil {
		s.OnVaultCreateFile("", "")
		return
	}
	if s.OnCreate != nil {
		s.OnCreate()
	}
}

func (s *Shell) ensureHomeDate() (time.Time, string) {
	today := s.resolvedToday()
	todayYMD := today.Format("2006-01-02")
	if raw := strings.TrimSpace(s.HomeDate); len(raw) >= 10 {
		if parsed, err := time.ParseInLocation("2006-01-02", raw[:10], today.Location()); err == nil {
			s.HomeDate = parsed.Format("2006-01-02")
			return parsed, s.HomeDate
		}
	}
	s.HomeDate = todayYMD
	return today, todayYMD
}

func (s *Shell) resolveHomeContentWidth(scrollEl ui.Element) float32 {
	c := ui.Current()
	if bw := scrollEl.Bounds().W; bw > 0 {
		return bw
	}
	winW := c.Size().Peek().Width
	if winW <= 0 {
		return 0
	}
	est := winW
	if s.LeftExpanded() {
		if winW < 1100 {
			est -= 220
		} else {
			est -= 284
		}
	}
	if s.RightOpen {
		if winW < 1100 {
			est -= 220
		} else {
			est -= 380
		}
	}
	if leaves := s.leafCount(); leaves > 1 && s.RootPane != nil && !s.RootPane.Vertical {
		est = est / float32(leaves)
	}
	if est < 0 {
		est = 0
	}
	return est
}

// filterHomePendingUnscheduled ensures plain notes without a scheduled date never
// pollute Home's "待安排" queue; only items with a date or active/in-progress status stay.
func filterHomePendingUnscheduled(items []vault.DocRef) []vault.DocRef {
	if len(items) == 0 {
		return nil
	}
	var out []vault.DocRef
	for _, u := range items {
		if strings.TrimSpace(u.Date) != "" {
			out = append(out, u)
			continue
		}
		st := strings.ToLower(strings.TrimSpace(u.Status))
		if st == string(StageInProgress) || st == "active" {
			out = append(out, u)
		}
	}
	return out
}

type homeEntryTiming struct {
	DateYMD     string
	IsTimed     bool
	StartAt     time.Time
	EndAt       time.Time
	HasEndAt    bool
	IsCompleted bool
}

func (s *Shell) resolvedNow(today time.Time) time.Time {
	loc := today.Location()
	if loc == nil {
		loc = time.Local
	}
	if s.CurrentHour > 0 {
		totalMin := int(math.Round(float64(s.CurrentHour) * 60.0))
		if totalMin < 0 {
			totalMin = 0
		}
		if totalMin >= 24*60 {
			totalMin = 24*60 - 1
		}
		return time.Date(today.Year(), today.Month(), today.Day(), totalMin/60, totalMin%60, 0, 0, loc)
	}
	now := time.Now()
	return time.Date(today.Year(), today.Month(), today.Day(), now.Hour(), now.Minute(), now.Second(), 0, loc)
}

func findHomeExperimentAndStep(e vault.AgendaEntry, experiments []ExperimentItem) (*ExperimentItem, *CalendarDayStep) {
	rel := strings.TrimSpace(e.RelPath)
	if rel == "" || len(experiments) == 0 {
		return nil, nil
	}
	var matched *ExperimentItem
	for i := range experiments {
		exp := &experiments[i]
		expRel := firstNonEmptyStr(exp.FilePath, exp.DesignID, exp.ID)
		if expRel != rel {
			continue
		}
		if !exp.IsDerivedStep {
			matched = exp
			break
		}
		if matched == nil {
			matched = exp
		}
	}
	if matched == nil {
		return nil, nil
	}
	if e.StepID != "" {
		for j := range matched.DaySteps {
			if matched.DaySteps[j].StepID == e.StepID {
				return matched, &matched.DaySteps[j]
			}
		}
	}
	return matched, nil
}

func homeDateWithMin(ymd string, mins int, loc *time.Location) time.Time {
	if len(ymd) < 10 || mins < 0 {
		return time.Time{}
	}
	if loc == nil {
		loc = time.Local
	}
	base, err := time.ParseInLocation("2006-01-02", ymd[:10], loc)
	if err != nil {
		return time.Time{}
	}
	if mins >= 24*60 {
		mins = 24*60 - 1
	}
	return time.Date(base.Year(), base.Month(), base.Day(), mins/60, mins%60, 0, 0, loc)
}

func isHomeExperimentCompleted(exp ExperimentItem) bool {
	if exp.Stage == StageCompleted || strings.EqualFold(strings.TrimSpace(string(exp.Stage)), "done") {
		return true
	}
	if len(exp.DaySteps) > 0 {
		allDone := true
		for _, ds := range exp.DaySteps {
			st := strings.ToLower(strings.TrimSpace(ds.Status))
			if st != "done" && st != string(StageCompleted) {
				allDone = false
				break
			}
		}
		if allDone {
			return true
		}
	}
	return false
}

// homeAgendaEntryTiming resolves honest scheduling, completion, and [StartAt, EndAt]
// window semantics for an AgendaEntry without ever fabricating 09:00 for untimed docs.
func homeAgendaEntryTiming(e vault.AgendaEntry, experiments []ExperimentItem, loc *time.Location) homeEntryTiming {
	if loc == nil {
		loc = time.Local
	}
	exp, step := findHomeExperimentAndStep(e, experiments)

	stepSt := strings.ToLower(strings.TrimSpace(e.Status))
	docSt := strings.ToLower(strings.TrimSpace(e.Stage))
	isCompleted := stepSt == string(StageCompleted) || stepSt == "done" ||
		docSt == string(StageCompleted) || docSt == "done" ||
		(e.ChecksTotal > 0 && e.ChecksDone >= e.ChecksTotal)
	if step != nil && (strings.EqualFold(step.Status, "done") || strings.EqualFold(step.Status, string(StageCompleted))) {
		isCompleted = true
	}
	if exp != nil && isHomeExperimentCompleted(*exp) {
		isCompleted = true
	}

	eff := e.PlannedAt
	if !e.ForecastAt.IsZero() {
		eff = e.ForecastAt
	}
	if !e.ActualAt.IsZero() {
		eff = e.ActualAt
	}
	hasShiftedForecast := !e.ForecastAt.IsZero() && !e.ForecastAt.Equal(e.PlannedAt)
	isConstraintUnscheduled := strings.EqualFold(strings.TrimSpace(e.TimeConstraint), "unscheduled")

	dateYMD := ""
	if step != nil && exp != nil {
		dateYMD = resolveDayStepDateYMD(exp.Date, *step)
	}
	if dateYMD == "" && !eff.IsZero() {
		dateYMD = eff.In(loc).Format("2006-01-02")
	}
	if dateYMD == "" && len(strings.TrimSpace(e.DocDate)) >= 10 {
		dateYMD = strings.TrimSpace(e.DocDate)[:10]
	}
	if dateYMD == "" && exp != nil && len(strings.TrimSpace(exp.Date)) >= 10 {
		dateYMD = strings.TrimSpace(exp.Date)[:10]
	}

	var isTimed bool
	var startAt time.Time
	switch {
	case step != nil:
		if sm, ok := resolveDayStepStartMin(*step); ok {
			isTimed = true
			if !eff.IsZero() && !isConstraintUnscheduled {
				startAt = eff.In(loc)
			} else {
				startAt = homeDateWithMin(dateYMD, sm, loc)
			}
		} else if hasShiftedForecast {
			isTimed = true
			startAt = e.ForecastAt.In(loc)
		} else if exp != nil && exp.StartTimeSet && exp.StartHour > 0 && !isConstraintUnscheduled {
			isTimed = true
			startAt = homeDateWithMin(dateYMD, int(math.Round(float64(exp.StartHour)*60.0)), loc)
		}
	case exp != nil:
		if isConstraintUnscheduled {
			if hasShiftedForecast {
				isTimed = true
				startAt = e.ForecastAt.In(loc)
			} else if exp.StartTimeSet && exp.StartHour > 0 {
				isTimed = true
				startAt = homeDateWithMin(dateYMD, int(math.Round(float64(exp.StartHour)*60.0)), loc)
			}
		} else if exp.StartTimeSet || exp.StartHour > 0 {
			isTimed = true
			if !eff.IsZero() {
				startAt = eff.In(loc)
			} else if exp.StartHour > 0 {
				startAt = homeDateWithMin(dateYMD, int(math.Round(float64(exp.StartHour)*60.0)), loc)
			} else if sm, ok := earliestTimedStepMinOnDate(exp.DaySteps, exp.Date, dateYMD); ok {
				startAt = homeDateWithMin(dateYMD, sm, loc)
			}
		} else if sm, ok := earliestTimedStepMinOnDate(exp.DaySteps, exp.Date, dateYMD); ok {
			isTimed = true
			if !eff.IsZero() {
				startAt = eff.In(loc)
			} else {
				startAt = homeDateWithMin(dateYMD, sm, loc)
			}
		} else if hasShiftedForecast {
			isTimed = true
			startAt = e.ForecastAt.In(loc)
		}
	default:
		if !isConstraintUnscheduled && !eff.IsZero() {
			isTimed = true
			startAt = eff.In(loc)
		} else if hasShiftedForecast {
			isTimed = true
			startAt = e.ForecastAt.In(loc)
		}
	}

	var endAt time.Time
	hasEndAt := false
	if isTimed && !startAt.IsZero() {
		durMin := 0
		if step != nil {
			if step.HasDuration && step.DurationMin > 0 {
				durMin = step.DurationMin
			}
		} else if exp != nil && exp.DurationMin > 0 {
			durMin = exp.DurationMin
		}
		if durMin > 0 {
			endAt = startAt.Add(time.Duration(durMin) * time.Minute)
			hasEndAt = true
		}
	}

	return homeEntryTiming{
		DateYMD:     dateYMD,
		IsTimed:     isTimed,
		StartAt:     startAt,
		EndAt:       endAt,
		HasEndAt:    hasEndAt,
		IsCompleted: isCompleted,
	}
}

// isHomeAgendaEntryOverdue enforces honest overdue semantics:
//   - Completed items (status completed/done or ChecksDone >= ChecksTotal) are NEVER overdue.
//   - Past dates (< today) and unfinished -> overdue.
//   - Today (== today) and untimed (StartTimeSet == false / no step at) -> NEVER overdue today.
//   - Today with known [startAt, endAt] -> ONLY overdue strictly AFTER endAt (now.After(endAt));
//     while startAt <= now <= endAt it is active/in-progress ("进行中"), NEVER red "已逾期".
func isHomeAgendaEntryOverdue(e vault.AgendaEntry, experiments []ExperimentItem, now time.Time) bool {
	loc := now.Location()
	if loc == nil {
		loc = time.Local
	}
	nowYMD := now.In(loc).Format("2006-01-02")
	tm := homeAgendaEntryTiming(e, experiments, loc)
	if tm.IsCompleted {
		return false
	}
	if tm.DateYMD == "" {
		return true
	}
	if tm.DateYMD < nowYMD {
		return true
	}
	if tm.DateYMD > nowYMD {
		return false
	}
	if !tm.IsTimed {
		return false
	}
	if tm.HasEndAt {
		return now.In(loc).After(tm.EndAt)
	}
	if strings.EqualFold(strings.TrimSpace(e.TimeConstraint), "window") {
		st := strings.ToLower(strings.TrimSpace(e.Status))
		return st != string(StageInProgress) && st != "active"
	}
	return false
}

func isHomeAgendaEntryInProgressNow(e vault.AgendaEntry, experiments []ExperimentItem, now time.Time) bool {
	loc := now.Location()
	if loc == nil {
		loc = time.Local
	}
	tm := homeAgendaEntryTiming(e, experiments, loc)
	if tm.IsCompleted {
		return false
	}
	if tm.IsTimed && tm.HasEndAt && !tm.StartAt.IsZero() {
		nowLoc := now.In(loc)
		return !nowLoc.Before(tm.StartAt) && !nowLoc.After(tm.EndAt)
	}
	return false
}

func resolveHomeEntryGlyphState(key string, it vault.AgendaEntry, defaultGlyph geo.StatusState, experiments []ExperimentItem, now time.Time) (geo.StatusState, float32) {
	progress := float32(0.55)
	if it.ChecksTotal > 0 {
		progress = float32(it.ChecksDone) / float32(it.ChecksTotal)
	}
	tm := homeAgendaEntryTiming(it, experiments, now.Location())
	if tm.IsCompleted {
		return geo.StatusDone, 1.0
	}
	if key == "today" {
		if isHomeAgendaEntryInProgressNow(it, experiments, now) {
			return geo.StatusActive, progress
		}
		stepSt := strings.ToLower(strings.TrimSpace(it.Status))
		docSt := strings.ToLower(strings.TrimSpace(it.Stage))
		switch firstNonEmptyStr(stepSt, docSt) {
		case string(StageCompleted), "done":
			return geo.StatusDone, 1.0
		case string(StageInProgress), "active":
			return geo.StatusActive, progress
		case string(StageDraft):
			if it.ChecksDone > 0 {
				return geo.StatusActive, progress
			}
			return geo.StatusDraft, progress
		default:
			if docSt == string(StageInProgress) || docSt == "active" || it.ChecksDone > 0 {
				return geo.StatusActive, progress
			}
			if docSt == string(StageDraft) {
				return geo.StatusDraft, progress
			}
			return geo.StatusPlanned, progress
		}
	}
	return defaultGlyph, progress
}

func (s *Shell) filterHomeOverdue(items []vault.AgendaEntry, now time.Time) []vault.AgendaEntry {
	if len(items) == 0 {
		return nil
	}
	out := make([]vault.AgendaEntry, 0, len(items))
	for _, ov := range items {
		if !isHomeAgendaEntryOverdue(ov, s.Experiments, now) {
			continue
		}
		out = append(out, ov)
	}
	return out
}

func agendaEntryKey(e vault.AgendaEntry) string {
	return e.RelPath + "\x00" + e.StepID
}

func normalizeHomeProjection(proj vault.DayAgendaProjection, experiments []ExperimentItem, loc *time.Location) vault.DayAgendaProjection {
	seenDone := make(map[string]bool, len(proj.DateCompleted))
	for _, d := range proj.DateCompleted {
		seenDone[agendaEntryKey(d)] = true
	}
	// Deduplicate entries already promoted to OverdueIncomplete out of DateActions
	// so a step scheduled earlier today never appears in both "今日" and "需要处理".
	seenOverdue := make(map[string]bool, len(proj.OverdueIncomplete))
	if len(proj.OverdueIncomplete) > 0 {
		dedupOv := make([]vault.AgendaEntry, 0, len(proj.OverdueIncomplete))
		for _, ov := range proj.OverdueIncomplete {
			k := agendaEntryKey(ov)
			if seenOverdue[k] || seenDone[k] {
				continue
			}
			seenOverdue[k] = true
			dedupOv = append(dedupOv, ov)
		}
		proj.OverdueIncomplete = dedupOv
	}
	if len(proj.DateActions) > 0 {
		pending := make([]vault.AgendaEntry, 0, len(proj.DateActions))
		seenAction := make(map[string]bool, len(proj.DateActions))
		for _, a := range proj.DateActions {
			k := agendaEntryKey(a)
			tm := homeAgendaEntryTiming(a, experiments, loc)
			if tm.IsCompleted {
				if !seenDone[k] {
					a.Status = string(StageCompleted)
					proj.DateCompleted = append(proj.DateCompleted, a)
					seenDone[k] = true
				}
				continue
			}
			if seenOverdue[k] || seenAction[k] {
				continue
			}
			seenAction[k] = true
			pending = append(pending, a)
		}
		proj.DateActions = pending
	}
	if len(proj.Waiting) > 0 {
		waiting := make([]vault.AgendaEntry, 0, len(proj.Waiting))
		for _, w := range proj.Waiting {
			if homeAgendaEntryTiming(w, experiments, loc).IsCompleted {
				continue
			}
			waiting = append(waiting, w)
		}
		proj.Waiting = waiting
	}
	return proj
}

func (s *Shell) resolveHomeAgenda(targetDate, now time.Time) vault.DayAgendaProjection {
	loc := now.Location()
	if loc == nil {
		loc = time.Local
	}
	targetYMD := targetDate.In(loc).Format("2006-01-02")
	nowYMD := now.In(loc).Format("2006-01-02")

	if s.HomeAgendaForDate != nil {
		proj := s.HomeAgendaForDate(targetDate, now)
		proj.Unscheduled = filterHomePendingUnscheduled(proj.Unscheduled)
		proj.OverdueIncomplete = s.filterHomeOverdue(proj.OverdueIncomplete, now)
		return normalizeHomeProjection(proj, s.Experiments, loc)
	}

	proj := vault.DayAgendaProjection{
		TargetDate:        targetYMD,
		Waiting:           append([]vault.AgendaEntry(nil), s.TodayAgenda.Waiting...),
		Unscheduled:       filterHomePendingUnscheduled(s.TodayAgenda.Unscheduled),
		OverdueIncomplete: s.filterHomeOverdue(s.TodayAgenda.OverdueIncomplete, now),
	}

	seenDateRel := map[string]bool{}
	seenDateKey := map[string]bool{}
	if targetYMD == nowYMD && len(s.TodayAgenda.TodayActions) > 0 {
		for _, a := range s.TodayAgenda.TodayActions {
			proj.DateActions = append(proj.DateActions, a)
			seenDateRel[a.RelPath] = true
			seenDateKey[agendaEntryKey(a)] = true
		}
	}
	for _, w := range proj.Waiting {
		seenDateRel[w.RelPath] = true
	}

	seenOverdueRel := map[string]bool{}
	seenOverdueKey := map[string]bool{}
	for _, ov := range proj.OverdueIncomplete {
		seenOverdueRel[ov.RelPath] = true
		seenOverdueKey[agendaEntryKey(ov)] = true
	}
	// Promote timed today actions whose [startAt, endAt] has strictly ended into overdue
	// and remove them from DateActions so they appear in only one Home section.
	if targetYMD == nowYMD && len(proj.DateActions) > 0 {
		remainingToday := make([]vault.AgendaEntry, 0, len(proj.DateActions))
		for _, a := range proj.DateActions {
			k := agendaEntryKey(a)
			if seenOverdueKey[k] {
				continue
			}
			if isHomeAgendaEntryOverdue(a, s.Experiments, now) {
				proj.OverdueIncomplete = append(proj.OverdueIncomplete, a)
				seenOverdueRel[a.RelPath] = true
				seenOverdueKey[k] = true
				continue
			}
			remainingToday = append(remainingToday, a)
		}
		proj.DateActions = remainingToday
	}
	// Ensure any today item filtered out of OverdueIncomplete (e.g. active within window)
	// still surfaces in today's DateActions when not already listed.
	if targetYMD == nowYMD {
		for _, ov := range s.TodayAgenda.OverdueIncomplete {
			k := agendaEntryKey(ov)
			if seenDateKey[k] || seenOverdueKey[k] {
				continue
			}
			tm := homeAgendaEntryTiming(ov, s.Experiments, loc)
			if tm.DateYMD == nowYMD && !tm.IsCompleted {
				proj.DateActions = append(proj.DateActions, ov)
				seenDateRel[ov.RelPath] = true
				seenDateKey[k] = true
			}
		}
	}

	for _, exp := range s.Experiments {
		if exp.IsDerivedStep {
			continue
		}
		rel := firstNonEmptyStr(exp.FilePath, exp.DesignID, exp.ID)
		done := isHomeExperimentCompleted(exp)
		if exp.Date == targetYMD && rel != "" && !seenDateRel[rel] {
			statusStr := string(exp.Stage)
			if done {
				statusStr = string(StageCompleted)
			}
			entry := vault.AgendaEntry{
				RelPath:      rel,
				DocTitle:     exp.Title,
				Folder:       exp.Folder,
				Stage:        statusStr,
				DocDate:      exp.Date,
				StepID:       exp.StepID,
				StepTitle:    firstNonEmptyStr(exp.StepTitle, exp.Title),
				Status:       statusStr,
				ResumeStepID: exp.ResumeStepID,
			}
			if done {
				proj.DateCompleted = append(proj.DateCompleted, entry)
			} else {
				proj.DateActions = append(proj.DateActions, entry)
			}
			seenDateRel[rel] = true
		}
		if !done && exp.Date != "" && exp.Date < nowYMD && exp.Stage == StageInProgress && rel != "" && !seenOverdueRel[rel] {
			proj.OverdueIncomplete = append(proj.OverdueIncomplete, vault.AgendaEntry{
				RelPath:      rel,
				DocTitle:     exp.Title,
				Folder:       exp.Folder,
				Stage:        string(exp.Stage),
				DocDate:      exp.Date,
				StepID:       exp.StepID,
				StepTitle:    firstNonEmptyStr(exp.StepTitle, exp.Title),
				Status:       string(exp.Stage),
				ResumeStepID: exp.ResumeStepID,
			})
			seenOverdueRel[rel] = true
		}
	}
	return normalizeHomeProjection(proj, s.Experiments, loc)
}

func agendaEntrySortTime(e vault.AgendaEntry) time.Time {
	if !e.ForecastAt.IsZero() {
		return e.ForecastAt
	}
	if !e.PlannedAt.IsZero() {
		return e.PlannedAt
	}
	if len(e.DocDate) >= 10 {
		if t, err := time.ParseInLocation("2006-01-02", e.DocDate[:10], time.Local); err == nil {
			return t
		}
	}
	return time.Time{}
}

// selectHomeResumeCandidate picks the top concrete resume target deterministically:
// 1) oldest overdue active -> 2) nearest due today active -> 3) recent in-progress.
func selectHomeResumeCandidate(selectedAg, todayAg vault.DayAgendaProjection, experiments []ExperimentItem) *homeResumeCandidate {
	return selectHomeResumeCandidateAt(selectedAg, todayAg, experiments, time.Now())
}

func selectHomeResumeCandidateAt(selectedAg, todayAg vault.DayAgendaProjection, experiments []ExperimentItem, now time.Time) *homeResumeCandidate {
	loc := now.Location()
	if loc == nil {
		loc = time.Local
	}
	if len(selectedAg.OverdueIncomplete) > 0 {
		sorted := make([]vault.AgendaEntry, 0, len(selectedAg.OverdueIncomplete))
		for _, ov := range selectedAg.OverdueIncomplete {
			if isHomeAgendaEntryOverdue(ov, experiments, now) {
				sorted = append(sorted, ov)
			}
		}
		if len(sorted) > 0 {
			sort.SliceStable(sorted, func(i, j int) bool {
				ti, tj := agendaEntrySortTime(sorted[i]), agendaEntrySortTime(sorted[j])
				if !ti.Equal(tj) {
					if ti.IsZero() {
						return false
					}
					if tj.IsZero() {
						return true
					}
					return ti.Before(tj)
				}
				return sorted[i].RelPath < sorted[j].RelPath
			})
			top := sorted[0]
			tm := homeAgendaEntryTiming(top, experiments, loc)
			todayYMD := now.In(loc).Format("2006-01-02")
			meta := "已逾期"
			if tm.DateYMD == todayYMD {
				if tm.HasEndAt && !tm.EndAt.IsZero() {
					meta = "今日已过 " + tm.EndAt.Format("15:04")
				} else if tm.IsTimed && !tm.StartAt.IsZero() {
					meta = "今日已过 " + tm.StartAt.Format("15:04")
				} else {
					meta = "已过计划时间"
				}
			} else if tm.DateYMD != "" {
				meta = "已逾期 · " + tm.DateYMD
			} else if top.DocDate != "" {
				meta = "已逾期 · " + top.DocDate
			} else if tm.IsTimed && !tm.StartAt.IsZero() {
				meta = "已逾期 · " + tm.StartAt.Format("01-02 15:04")
			}
			return &homeResumeCandidate{
				RelPath:   top.RelPath,
				Title:     top.DocTitle,
				StepID:    firstNonEmptyStr(top.StepID, top.ResumeStepID),
				StepTitle: top.StepTitle,
				Badge:     "需要处理",
				Meta:      meta,
				IsOverdue: true,
			}
		}
	}

	if len(todayAg.DateActions) > 0 {
		sorted := make([]vault.AgendaEntry, 0, len(todayAg.DateActions))
		for _, a := range todayAg.DateActions {
			if homeAgendaEntryTiming(a, experiments, loc).IsCompleted {
				continue
			}
			sorted = append(sorted, a)
		}
		if len(sorted) > 0 {
			sort.SliceStable(sorted, func(i, j int) bool {
				tmi := homeAgendaEntryTiming(sorted[i], experiments, loc)
				tmj := homeAgendaEntryTiming(sorted[j], experiments, loc)
				inNowI := isHomeAgendaEntryInProgressNow(sorted[i], experiments, now)
				inNowJ := isHomeAgendaEntryInProgressNow(sorted[j], experiments, now)
				if inNowI != inNowJ {
					return inNowI
				}
				ai := strings.EqualFold(sorted[i].Stage, string(StageInProgress)) || strings.EqualFold(sorted[i].Status, string(StageInProgress)) || strings.EqualFold(sorted[i].Status, "active")
				aj := strings.EqualFold(sorted[j].Stage, string(StageInProgress)) || strings.EqualFold(sorted[j].Status, string(StageInProgress)) || strings.EqualFold(sorted[j].Status, "active")
				if ai != aj {
					return ai
				}
				if tmi.IsTimed != tmj.IsTimed {
					return tmi.IsTimed
				}
				ti, tj := agendaEntrySortTime(sorted[i]), agendaEntrySortTime(sorted[j])
				if !ti.Equal(tj) {
					if ti.IsZero() {
						return false
					}
					if tj.IsZero() {
						return true
					}
					return ti.Before(tj)
				}
				return sorted[i].RelPath < sorted[j].RelPath
			})
			top := sorted[0]
			tm := homeAgendaEntryTiming(top, experiments, loc)
			inNow := isHomeAgendaEntryInProgressNow(top, experiments, now)
			isActiveStage := strings.EqualFold(top.Stage, string(StageInProgress)) || strings.EqualFold(top.Status, string(StageInProgress)) || strings.EqualFold(top.Status, "active")
			badge := "今日待办"
			if inNow || isActiveStage {
				badge = "进行中"
			}
			meta := ""
			if !top.ForecastAt.IsZero() && !top.ForecastAt.Equal(top.PlannedAt) {
				meta = "今日 · 预计 " + top.ForecastAt.Format("15:04")
			} else if tm.IsTimed && !tm.StartAt.IsZero() {
				if tm.HasEndAt {
					meta = fmt.Sprintf("今日 · %s–%s", tm.StartAt.Format("15:04"), tm.EndAt.Format("15:04"))
				} else {
					meta = "今日 · " + tm.StartAt.Format("15:04")
				}
			} else {
				meta = "今日 · 待定时"
			}
			return &homeResumeCandidate{
				RelPath:   top.RelPath,
				Title:     top.DocTitle,
				StepID:    firstNonEmptyStr(top.StepID, top.ResumeStepID),
				StepTitle: top.StepTitle,
				Badge:     badge,
				Meta:      meta,
			}
		}
	}

	completedToday := make(map[string]bool, len(todayAg.DateCompleted))
	for _, d := range todayAg.DateCompleted {
		if norm := normalizeTabRelPath(d.RelPath); norm != "" {
			completedToday[norm] = true
		}
	}
	for _, exp := range experiments {
		if exp.IsDerivedStep || exp.Stage != StageInProgress || isHomeExperimentCompleted(exp) {
			continue
		}
		rel := firstNonEmptyStr(exp.FilePath, exp.DesignID, exp.ID)
		if rel == "" || completedToday[normalizeTabRelPath(rel)] {
			continue
		}
		return &homeResumeCandidate{
			RelPath:   rel,
			Title:     exp.Title,
			StepID:    firstNonEmptyStr(exp.StepID, exp.ResumeStepID),
			StepTitle: exp.StepTitle,
			Badge:     "进行中",
			Meta:      firstNonEmptyStr(exp.Folder, exp.Date),
		}
	}
	return nil
}

func (s *Shell) homeRecentExperiments(limit int) []homeRecentItem {
	if limit <= 0 {
		limit = 5
	}
	var files []vault.FileEntry
	for _, f := range s.VaultFiles {
		if f.IsTemplate || f.IsAsset {
			continue
		}
		files = append(files, f)
	}
	if len(files) > 0 {
		sort.SliceStable(files, func(i, j int) bool {
			if !files[i].ModTime.Equal(files[j].ModTime) {
				return files[i].ModTime.After(files[j].ModTime)
			}
			if files[i].Date != files[j].Date {
				return files[i].Date > files[j].Date
			}
			return files[i].RelPath < files[j].RelPath
		})
		if len(files) > limit {
			files = files[:limit]
		}
		out := make([]homeRecentItem, 0, len(files))
		for _, f := range files {
			hasSteps := f.HasSteps
			if !hasSteps {
				for _, exp := range s.Experiments {
					if !exp.IsDerivedStep && exp.FilePath == f.RelPath && len(exp.DaySteps) > 0 {
						hasSteps = true
						break
					}
				}
			}
			out = append(out, homeRecentItem{
				RelPath:  f.RelPath,
				Title:    firstNonEmptyStr(f.Title, f.Name, "未命名笔记"),
				Folder:   f.Folder,
				Date:     f.Date,
				HasSteps: hasSteps,
			})
		}
		return out
	}

	seen := map[string]bool{}
	var out []homeRecentItem
	for _, exp := range s.Experiments {
		if exp.IsDerivedStep {
			continue
		}
		rel := firstNonEmptyStr(exp.FilePath, exp.DesignID, exp.ID)
		if rel == "" || seen[rel] {
			continue
		}
		seen[rel] = true
		out = append(out, homeRecentItem{
			RelPath:  rel,
			Title:    firstNonEmptyStr(exp.Title, "未命名笔记"),
			Folder:   exp.Folder,
			Date:     exp.Date,
			HasSteps: s.isStepExperiment(exp),
		})
		if len(out) >= limit {
			break
		}
	}
	return out
}

func (s *Shell) homeExpiryAlertItems() []QuickPantryItem {
	today := s.resolvedToday()
	type ranked struct {
		item QuickPantryItem
		rank int
	}
	var list []ranked
	for _, p := range s.PantryItems {
		h := p.HealthFlags(today)
		if !h.Depleted && !h.Expired && !h.ExpiringSoon && !h.LowStock {
			continue
		}
		r := 3
		switch h.PrimaryStatus {
		case "exhausted":
			r = 0
		case "expired":
			r = 1
		case "near_expiry":
			r = 2
		case "low":
			r = 3
		}
		list = append(list, ranked{item: p, rank: r})
	}
	sort.SliceStable(list, func(i, j int) bool {
		return list[i].rank < list[j].rank
	})
	out := make([]QuickPantryItem, len(list))
	for i, it := range list {
		out[i] = it.item
	}
	return out
}

func (s *Shell) homeHasDateItems(ymd string) bool {
	ov, act, plan, done := s.homeDateLoad(ymd, s.resolvedToday().Format("2006-01-02"))
	return ov+act+plan+done > 0
}

func (s *Shell) homeDateLoad(ymd, todayYMD string) (overdue, active, planned, done int) {
	for _, exp := range s.Experiments {
		if exp.IsDerivedStep || exp.Date != ymd {
			continue
		}
		if isHomeExperimentCompleted(exp) {
			done++
			continue
		}
		switch exp.Stage {
		case StageCompleted:
			done++
		case StageInProgress:
			if ymd < todayYMD {
				overdue++
			} else {
				active++
			}
		default:
			planned++
		}
	}
	for _, ev := range s.CalendarEvents {
		if ev.DateYMD != ymd {
			continue
		}
		if ev.Done {
			done++
		} else if ev.Severity == schedule.SeverityDanger || ev.Severity == schedule.SeverityWarning {
			overdue++
		} else {
			planned++
		}
	}
	return overdue, active, planned, done
}

func (s *Shell) homeView() {
	c := ui.Current()
	tok := peekTokens(c)
	isMobile := s.PeekMobileLayout()
	today := s.resolvedToday()
	todayYMD := today.Format("2006-01-02")
	selDate, selYMD := s.ensureHomeDate()

	nowAtToday := s.resolvedNow(today)
	selectedAg := s.resolveHomeAgenda(selDate, nowAtToday)
	todayAg := selectedAg
	if selYMD != todayYMD {
		todayAg = s.resolveHomeAgenda(today, nowAtToday)
	}

	scroll := ui.ScrollView().Key("home-scroll").AlwaysBounce().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.Canvas))
	if isMobile {
		scroll.TrackScroll(s.MobileContentScrollState()).
			ScrollbarInsets(style.Pad(s.MobileTopReserve(), 0, s.MobileBottomReserve(), 0))
	}
	contentW := s.resolveHomeContentWidth(scroll)
	wideTwoCol := !isMobile && contentW >= homeWideTwoColBreakpoint

	padTop := float32(tok.Spacing16)
	padH := float32(tok.Spacing24)
	padB := float32(tok.Spacing32)
	if isMobile {
		padTop = s.MobileTopReserve() + float32(tok.Spacing8)
		padH = float32(tok.Spacing12)
		padB = max(float32(136), s.MobileBottomReserve()+float32(tok.Spacing48)+float32(tok.Spacing24))
	}

	scroll.Children(func() {
		centerWrap := ui.Column().Style(style.Width(style.Fill), style.Align(style.Center))
		centerWrap.Children(func() {
			rootAttrs := []style.Attr{
				style.Width(style.Fill),
				style.Padding(padTop, padH, padB, padH),
				style.Gap(float32(tok.Spacing16)),
			}
			if !isMobile {
				homeMaxW := float32(980)
				if contentW >= 1680 {
					homeMaxW = min(contentW-float32(tok.Spacing48), float32(1560))
				} else if contentW >= 1320 {
					homeMaxW = 1320
				} else if contentW >= 1080 {
					homeMaxW = 1140
				}
				rootAttrs = append(rootAttrs, style.MaxWidth(homeMaxW))
			}
			rootCol := ui.Column().Key("home-root-col").Style(rootAttrs...)

			rootCol.Children(func() {
				s.renderHomeHeader(tok, today, isMobile)
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

				if wideTwoCol {
					ui.Row().Key("home-two-col").Style(style.Width(style.Fill), style.Align(style.Stretch), style.Gap(float32(tok.Spacing24))).Children(func() {
						ui.Column().Key("home-left-col").Style(style.Grow(3), style.MinWidth(0), style.Gap(float32(tok.Spacing20))).Children(func() {
							s.renderHomeAgendaColumn(tok, today, todayYMD, selDate, selYMD, nowAtToday, selectedAg, todayAg, false)
							ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
							s.renderHomeProjectsAndTemplatesSection(tok, todayYMD, false)
						})
						ui.Box().Style(style.Width(1), style.Height(style.Fill), style.Background(tok.HairlineDivider))
						ui.Column().Key("home-right-col").Style(style.Grow(2), style.MinWidth(0), style.Gap(float32(tok.Spacing20))).Children(func() {
							s.renderHomeUtilityColumn(tok, false)
							ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
							s.renderHomeLabPulseSection(tok, false)
						})
					})
					return
				}

				ui.Column().Key("home-single-col").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing16))).Children(func() {
					s.renderHomeAgendaColumn(tok, today, todayYMD, selDate, selYMD, nowAtToday, selectedAg, todayAg, isMobile)
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
					s.renderHomeUtilityColumn(tok, isMobile)
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
					s.renderHomeProjectsAndTemplatesSection(tok, todayYMD, isMobile)
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
					s.renderHomeLabPulseSection(tok, isMobile)
				})
			})
		})
	})

	if isMobile {
		s.HandleMobilePullRefresh(scroll)
	}
}

func mobileTouchMin(c *ui.Context) float32 {
	if c != nil {
		if t := peekTheme(c); t != nil {
			return t.Space(11)
		}
	}
	return float32(theme.LightTokens().Spacing48)
}

func (s *Shell) renderHomeHeader(tok theme.Tokens, today time.Time, isMobile bool) {
	dateSub := fmt.Sprintf("%d 年 %d 月 %d 日 · 星期%s", today.Year(), today.Month(), today.Day(), weekdayCNShort(today.Weekday()))
	ui.Row().Key("home-header").Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(180), style.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Text("今天").Style(style.FontSize(float32(tok.TextPage)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true))
			ui.Text(dateSub).Style(
				style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted),
				style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"),
			).TooltipTruncated()
		})
		if !isMobile {
			quickBtn := ui.ButtonBase().Key("home-quick-open").
				Style(
					style.MinHeight(float32(tok.ButtonHeight)),
					style.Padding(0, float32(tok.Spacing12)),
					style.Radius(float32(tok.PillRadius)),
					style.Background(tok.Surface),
					style.BorderWidth(1),
					style.BorderColor(tok.Line2),
					style.Shadow(style.BoxShadow{Y: 1, Blur: 3, Color: tok.ShadowAmbient}),
					style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true),
					style.Hover(style.Background(tok.GhostHover)),
					ui.Animate(&ui.Transition{Animation: theme.MotionInstant}),
				).
				Label("快速跳转")
			theme.ApplyTactilePress(quickBtn)
			kit.ApplyFocusRing(quickBtn, tok)
			quickBtn.Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Icon(lucide.Search()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
					ui.Text("快速跳转").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)*0.5), style.NoShrink(true)).Children(func() {
						keycap := func(k string) {
							ui.Text(k).Style(
								style.FontSize(float32(tok.TextMeta)),
								style.FontWeight(style.Medium),
								style.TextColor(tok.TextMuted),
								style.Padding(float32(tok.Spacing4)*0.25, float32(tok.Spacing4)),
								style.Radius(float32(tok.ControlRadius)),
								style.Background(tok.RecessedWell),
								style.BorderWidth(1),
								style.BorderColor(tok.Line2),
								style.SingleLine(true),
								style.NoShrink(true),
							)
						}
						keycap("Ctrl")
						ui.Text("+").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
						keycap("O")
					})
				})
			})
			components.Tooltip(quickBtn, "快速跳转 (Ctrl+O)")
			quickBtn.OnClick(func() {
				s.openPalette("")
			})
		}
		ui.Box().Key("home-new-exp-cta-wrap").Style(style.NoShrink(true)).Children(func() {
			cta := components.Button("+ 新建笔记", components.ButtonPrimary).Label("+ 新建笔记")
			if isMobile {
				cta.Style(style.MinHeight(mobileTouchMin(ui.Current())))
			}
			theme.ApplyTactilePress(cta)
			theme.ApplyTopLitBorder(cta, tok, 1)
			cta.OnClick(func() {
				s.triggerCreateBlankExperiment()
				s.Invalidate()
			})
		})
	})
}

func (s *Shell) renderHomeAgendaColumn(
	tok theme.Tokens,
	today time.Time,
	todayYMD string,
	selDate time.Time,
	selYMD string,
	nowAtToday time.Time,
	selectedAg vault.DayAgendaProjection,
	todayAg vault.DayAgendaProjection,
	isMobile bool,
) {
	// 1. Refined Leica Spotlight for top concrete resume candidate, or calm all-done banner
	cand := selectHomeResumeCandidateAt(selectedAg, todayAg, s.Experiments, nowAtToday)
	if cand != nil {
		s.renderHomeResumeStrip(tok, *cand, isMobile)
	} else if len(todayAg.DateActions) == 0 && len(selectedAg.OverdueIncomplete) == 0 && len(todayAg.DateCompleted) > 0 {
		s.renderHomeAllDoneStrip(tok, len(todayAg.DateCompleted))
	}

	// 2. Single-line Week Navigation + 7-Day Recessed Well Date Strip
	weekStart := selDate.AddDate(0, 0, -weekdayMondayIndex(selDate.Weekday()))
	weekEnd := weekStart.AddDate(0, 0, 6)
	rangeLbl := fmt.Sprintf("%s – %s", weekStart.Format("01/02"), weekEnd.Format("01/02"))

	navGap := float32(tok.Spacing8)
	rangeFont := float32(tok.TextSection)
	if isMobile {
		navGap = float32(tok.Spacing4)
		rangeFont = float32(tok.TextBody)
	}
	ui.Row().Key("home-week-nav").Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(navGap)).Children(func() {
		ui.Text(rangeLbl).
			Style(style.FontSize(rangeFont), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true)).ContentTransition(theme.NumericRoll(false))

		var prevBtn, nextBtn ui.Element
		if isMobile {
			touchMin := mobileTouchMin(ui.Current())
			prevBtn = ui.ButtonBase().Key("home-prev-week").Label("上一周").Style(
				style.Width(touchMin), style.Height(touchMin),
				style.MinWidth(touchMin), style.MinHeight(touchMin),
				style.Radius(float32(tok.ControlRadius)),
				style.Align(style.Center), style.Justify(style.Center),
				style.Background(style.Transparent),
				style.Hover(style.Background(tok.GhostHover)),
				style.NoShrink(true),
			)
			prevBtn.Children(func() {
				kit.IconBox(tok, lucide.ChevronLeft(), tok.TextMuted)
			})
			theme.ApplyTactilePress(prevBtn)
		} else {
			prevBtn = components.IconButton(lucide.ChevronLeft(), "上一周", components.ButtonGhost).Key("home-prev-week")
		}
		components.Tooltip(prevBtn, "上一周")
		prevBtn.OnClick(func() {
			s.HomeDate = selDate.AddDate(0, 0, -7).Format("2006-01-02")
			s.Invalidate()
		})

		if isMobile {
			touchMin := mobileTouchMin(ui.Current())
			nextBtn = ui.ButtonBase().Key("home-next-week").Label("下一周").Style(
				style.Width(touchMin), style.Height(touchMin),
				style.MinWidth(touchMin), style.MinHeight(touchMin),
				style.Radius(float32(tok.ControlRadius)),
				style.Align(style.Center), style.Justify(style.Center),
				style.Background(style.Transparent),
				style.Hover(style.Background(tok.GhostHover)),
				style.NoShrink(true),
			)
			nextBtn.Children(func() {
				kit.IconBox(tok, lucide.ChevronRight(), tok.TextMuted)
			})
			theme.ApplyTactilePress(nextBtn)
		} else {
			nextBtn = components.IconButton(lucide.ChevronRight(), "下一周", components.ButtonGhost).Key("home-next-week")
		}
		components.Tooltip(nextBtn, "下一周")
		nextBtn.OnClick(func() {
			s.HomeDate = selDate.AddDate(0, 0, 7).Format("2006-01-02")
			s.Invalidate()
		})

		todayPill := ui.ButtonBase().Key("home-back-today").
			Style(
				style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(style.Transparent),
				style.BorderWidth(0),
				style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true),
				style.Hover(style.Background(tok.GhostHover)),
			).
			Label("回到今天")
		if isMobile {
			touchMin := mobileTouchMin(ui.Current())
			todayPill.Style(style.MinWidth(touchMin), style.MinHeight(touchMin))
		}
		todayFg := tok.TextMuted
		if selYMD != todayYMD {
			todayFg = tok.Text
		}
		theme.ApplyTactilePress(todayPill)
		kit.ApplyFocusRing(todayPill, tok)
		todayPill.Children(func() {
			ui.Text("今天").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(todayFg), style.SingleLine(true))
		})
		todayPill.OnClick(func() {
			s.HomeDate = todayYMD
			s.Invalidate()
		})

		ui.Spacer()

		calBtn := ui.ButtonBase().Key("home-open-cal").
			Style(
				style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
				style.Radius(float32(tok.ControlRadius)),
				style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true),
				style.Background(style.Transparent),
				style.Hover(style.Background(tok.GhostHover)),
				ui.Animate(&ui.Transition{Animation: theme.MotionInstant}),
			).
			Label("完整日历")
		if isMobile {
			touchMin := mobileTouchMin(ui.Current())
			calBtn.Style(style.MinWidth(touchMin), style.MinHeight(touchMin))
		}
		theme.ApplyTactilePress(calBtn)
		kit.ApplyFocusRing(calBtn, tok)
		calBtn.Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
				ui.Text("完整日历").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
				ui.Icon(lucide.ArrowUpRight()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
			})
		})
		calBtn.OnClick(func() {
			s.SelectedDate = selYMD
			s.CalendarCursor = selYMD
			s.OpenCalendarTab()
			s.Invalidate()
		})
	})

	s.renderHomeWeekDateStrip(tok, weekStart, todayYMD, selYMD, isMobile)

	// 3. Selected-date agenda + deduplicated overdue/waiting/unscheduled buckets
	displayAg := selectedAg
	if cand != nil && cand.IsOverdue && len(displayAg.OverdueIncomplete) > 0 {
		filtered := make([]vault.AgendaEntry, 0, len(displayAg.OverdueIncomplete))
		for _, ov := range displayAg.OverdueIncomplete {
			if ov.RelPath == cand.RelPath {
				continue
			}
			filtered = append(filtered, ov)
		}
		displayAg.OverdueIncomplete = filtered
	}

	todayHeading := "当日安排"
	if selYMD == todayYMD {
		todayHeading = "今日安排"
	}

	s.renderHomeAgendaBuckets(tok, displayAg, todayHeading, nowAtToday, isMobile)
}

func (s *Shell) renderHomeAllDoneStrip(tok theme.Tokens, doneCount int) {
	card := ui.Row().Key("home-all-done-row").Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)),
		style.Radius(float32(tok.PanelRadius)),
		style.Background(tok.Surface),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
		style.Align(style.Center),
		style.Gap(float32(tok.Spacing12)),
		style.Overflow(style.Clip),
	)
	card.Children(func() {
		geo.StatusGlyph(tok.Tokens, geo.StatusDone,
			geo.WithStatusSize(14),
			geo.WithStatusBoxSize(float32(tok.IconBoxSize)),
			geo.WithStatusProgress(1.0),
			geo.WithStatusLabel("已完成"),
		)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
			ui.Text("今日实验已全部完成").Style(
				style.FontSize(float32(tok.TextBody)),
				style.FontWeight(style.Semibold),
				style.TextColor(tok.Text),
				style.SingleLine(true),
				style.Ellipsis("…"),
			)
			ui.Textf("已完成 %d 项今日实验记录，可在下方随时复盘", doneCount).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.TextMuted),
				style.FontFeatures("tnum"),
				style.SingleLine(true),
				style.Ellipsis("…"),
			)
		})
	})
}

func (s *Shell) renderHomeResumeStrip(tok theme.Tokens, cand homeResumeCandidate, isMobile bool) {
	glyphState := geo.StatusActive
	statusCol := tok.TextMuted
	if cand.IsOverdue {
		glyphState = geo.StatusOverdue
		statusCol = tok.WarningText
	}
	sub := cand.StepTitle
	if sub == cand.Title || sub == cand.Badge {
		sub = ""
	}
	meta := cand.Meta
	if meta == cand.Badge {
		meta = ""
	}
	if sub != "" && meta != "" {
		sub = sub + " · " + meta
	} else {
		sub = firstNonEmptyStr(sub, meta)
	}

	card := ui.Row().Key("home-resume-row").Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)),
		style.Radius(float32(tok.PanelRadius)),
		style.Background(tok.Surface),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
		style.Align(style.Center),
		style.Gap(float32(tok.Spacing12)),
		style.Overflow(style.Clip),
	)
	card.Children(func() {
		geo.StatusGlyph(tok.Tokens, glyphState,
			geo.WithStatusSize(14),
			geo.WithStatusBoxSize(float32(tok.IconBoxSize)),
			geo.WithStatusProgress(0.55),
			geo.WithStatusLabel(cand.Badge),
		)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				if cand.Badge != "" {
					ui.Text(cand.Badge).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(statusCol),
						style.SingleLine(true),
						style.NoShrink(true),
					)
				}
				titleEl := ui.Text(cand.Title).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
				titleEl.TooltipTruncated()
			})
			if sub != "" {
				ui.Text(sub).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
			}
		})
		ui.Box().Key("home-resume-btn-wrap").Style(style.NoShrink(true)).Children(func() {
			minH := float32(tok.ButtonHeight)
			if isMobile {
				minH = mobileTouchMin(ui.Current())
			}
			btn := ui.ButtonBase().Label("继续 →").Style(
				style.MinHeight(minH),
				style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(style.Transparent),
				style.BorderWidth(0),
				style.Align(style.Center), style.Justify(style.Center),
				style.Hover(style.Background(tok.GhostHover)),
				ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
			)
			theme.ApplyTactilePress(btn)
			btn.Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text("继续").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.SingleLine(true))
					ui.Icon(lucide.ArrowRight()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.Text), style.NoShrink(true))
				})
			})
			btn.OnClick(func() {
				s.dispatchOpenIntent(OpenExperimentIntent{
					FilePath: cand.RelPath,
					Title:    cand.Title,
					StepID:   cand.StepID,
					Mode:     OpenModeLab,
				})
				s.Invalidate()
			})
		})
	})
}

func (s *Shell) renderHomeWeekDateStrip(tok theme.Tokens, weekStart time.Time, todayYMD, selYMD string, isMobile bool) {
	cellH := float32(tok.Spacing48)
	stripGap := float32(tok.Spacing4)
	if isMobile {
		cellH = float32(tok.Spacing48) + float32(tok.Spacing8)
		stripGap = float32(tok.Spacing4) * 0.5
	}
	innerRad := tok.InnerPanelRadius(tok.Spacing4)
	track := ui.Box().Key("home-week-strip").Style(
		style.Width(style.Fill),
		style.Columns(style.Repeat(7, style.Fr(1))),
		style.Radius(float32(tok.PanelRadius)),
		style.Padding(float32(tok.Spacing4)),
		style.Background(tok.Surface),
		style.BorderWidth(1),
		style.BorderColor(tok.Line2),
		style.Shadow(style.BoxShadow{Y: 1, Blur: 3, Color: tok.ShadowAmbient}),
		style.Gap(stripGap),
		style.Overflow(style.Clip),
	)
	track.Children(func() {
		for i := 0; i < 7; i++ {
			day := weekStart.AddDate(0, 0, i)
			ymd := day.Format("2006-01-02")
			isToday := ymd == todayYMD
			isSel := ymd == selYMD
			ovCnt, actCnt, planCnt, doneCnt := s.homeDateLoad(ymd, todayYMD)
			totalCnt := ovCnt + actCnt + planCnt + doneCnt

			attrs := []style.Attr{
				style.Width(style.Fill), style.MinWidth(0), style.Height(cellH),
				style.Radius(innerRad), style.Align(style.Center), style.Justify(style.Center),
				style.Background(style.Transparent),
				style.BorderWidth(0),
				style.Overflow(style.Clip),
				style.When(!isSel, style.Hover(style.Background(tok.GhostHover))),
				ui.Animate(&ui.Transition{Animation: theme.MotionInstant}),
			}
			if !isSel && isToday {
				attrs = append(attrs, style.Background(tok.Fill1))
			}
			cell := ui.ButtonBase().Key("home-day-"+ymd).
				Style(attrs...).
				Label("日期 " + ymd)
			theme.ApplyTactilePress(cell)
			kit.ApplyFocusRing(cell, tok)

			numCol := tok.Text
			wdCol := tok.TextMuted
			if isSel {
				numCol = tok.Text
				wdCol = tok.TextMuted
				if isToday {
					wdCol = tok.Accent
				}
			} else if isToday {
				numCol = tok.Accent
				wdCol = tok.Accent
			}

			cell.Children(func() {
				if isSel {
					pillBg := tok.Fill2
					if isToday {
						pillBg = tok.InfoBg
					}
					ui.Box().Key("home-week-pill-"+ymd).
						Style(
							style.Position(style.Absolute),
							style.Width(style.Fill), style.Height(style.Fill),
							style.Radius(innerRad),
							style.Background(pillBg),
							style.BorderWidth(1),
							style.BorderColor(tok.Line3),
							theme.SharedPillTransition("home-week-active-pill"),
						).
						PassThrough(true)
				}
				contentAttrs := []style.Attr{style.Align(style.Center), style.Justify(style.Center), style.Gap(float32(tok.Spacing4) * 0.5)}
				if isSel {
					// Paint above the absolute SharedPillTransition layer so day labels never get occluded.
					contentAttrs = append(contentAttrs,
						style.Position(style.Absolute),
						style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
					)
				}
				contentCol := ui.Column().Style(contentAttrs...)
				if isSel {
					contentCol.PassThrough(true)
				}
				numWeight := style.Medium
				if isSel || isToday {
					numWeight = style.Semibold
				}
				contentCol.Children(func() {
					ui.Text(weekdayCNShort(day.Weekday())).
						Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(wdCol), style.SingleLine(true))
					ui.Textf("%d", day.Day()).
						Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(numWeight), style.TextColor(numCol), style.FontFeatures("tnum"), style.SingleLine(true))
					if totalCnt == 0 {
						ui.Box().Style(style.Width(10), style.Height(3))
					} else {
						var segs []geo.RatioSegment
						activePlan := actCnt + planCnt
						inv := 1.0 / float32(totalCnt)
						if ovCnt > 0 {
							segs = append(segs, geo.RatioSegment{Fraction: float32(ovCnt) * inv, Color: tok.Warning, Label: "逾期"})
						}
						if activePlan > 0 {
							segs = append(segs, geo.RatioSegment{Fraction: float32(activePlan) * inv, Color: tok.Text, Label: "进行/计划"})
						}
						if doneCnt > 0 {
							segs = append(segs, geo.RatioSegment{Fraction: float32(doneCnt) * inv, Color: tok.TextMuted.Alpha(0.45), Label: "已完成"})
						}
						barW := float32(10)
						if totalCnt == 2 {
							barW = 20
						} else if totalCnt >= 3 {
							barW = 28
						}
						if isMobile && barW > 20 {
							barW = 20
						}
						geo.RatioBar(tok.Tokens, segs,
							geo.WithRatioHeight(3),
							geo.WithRatioWidth(barW),
							geo.WithRatioLabel("日期负载"),
						)
					}
				})
			})
			cell.OnClick(func() {
				s.HomeDate = ymd
				s.Invalidate()
			})
		}
	})
}

func renderHomeSectionHeader(tok theme.Tokens, title string, count int, isWarning bool) {
	col := tok.TextMuted
	if isWarning {
		col = tok.WarningText
	}
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Text(title).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(col), style.SingleLine(true))
		if count >= 0 {
			ui.Textf("%d", count).
				Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(col), style.SingleLine(true)).ContentTransition(theme.NumericRoll(false))
		}
	})
}

func renderHomeHoverActionPill(tok theme.Tokens, label string, withArrow bool) {
	pill := ui.Row().
		Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.GhostHover), style.BorderWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing4)))
	pill.Children(func() {
		ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.SingleLine(true))
		if withArrow {
			ui.Icon(lucide.ArrowRight()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.Text), style.NoShrink(true))
		}
	})
}

func newHomeInsetGroupCard(tok theme.Tokens, isMobile bool) ui.Element {
	card := ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4)), style.Gap(0), style.Overflow(style.Clip))
	if isMobile {
		card.Style(
			style.Background(tok.Surface),
			style.Radius(float32(tok.PanelRadius)),
			style.BorderWidth(0),
		)
		if !tok.Dark {
			card.Style(style.Shadow(style.BoxShadow{Y: 1, Blur: 4, Color: tok.ShadowAmbient}))
		}
		return card
	}
	kit.ApplyElevation(card, tok, kit.ElevationCard)
	return card
}

func (s *Shell) renderHomeAgendaBuckets(tok theme.Tokens, ag vault.DayAgendaProjection, todayHeading string, nowAtToday time.Time, isMobile bool) {
	if len(ag.DateActions) == 0 && len(ag.DateCompleted) == 0 {
		ui.Row().Key("hm-agenda-empty").Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing12), float32(tok.Spacing4)),
			style.Align(style.Center),
			style.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Text("暂无安排").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
			addBtn := components.Button("+ 安排实验", components.ButtonGhost).Key("hm-agenda-empty-add")
			if isMobile {
				addBtn.Style(style.MinHeight(mobileTouchMin(ui.Current())))
			}
			addBtn.OnClick(func() {
				s.triggerCreateForDate(s.HomeDate)
				s.Invalidate()
			})
		})
	}

	renderBucket := func(key, heading string, items []vault.AgendaEntry, mode OpenMode, defaultGlyph geo.StatusState, isWarning bool, hoverAction string) {
		if len(items) == 0 {
			return
		}
		ui.Column().Key("hm-blk-"+key).Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
			renderHomeSectionHeader(tok, heading, len(items), isWarning)
			card := newHomeInsetGroupCard(tok, isMobile)
			card.Children(func() {
				for idx, it := range items {
					it := it
					if idx > 0 {
						ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
					}
					sub := it.StepTitle
					if sub == it.DocTitle {
						sub = ""
					}
					tm := homeAgendaEntryTiming(it, s.Experiments, nowAtToday.Location())
					timeLabel := ""
					timeCol := tok.TextMuted
					if !it.ForecastAt.IsZero() && !it.ForecastAt.Equal(it.PlannedAt) {
						timeLabel = "预计 " + it.ForecastAt.Format("15:04")
						timeCol = tok.Accent
					} else if tm.IsTimed && !tm.StartAt.IsZero() {
						timeLabel = tm.StartAt.Format("15:04")
					} else if isWarning && tm.DateYMD != "" {
						timeLabel = tm.DateYMD
						timeCol = tok.WarningText
					} else if key == "completed" && !it.CompletedAt.IsZero() {
						timeLabel = it.CompletedAt.Format("15:04")
					} else if key == "today" || (key == "completed" && !tm.IsTimed) {
						timeLabel = "待定时"
					}

					glyphState, progress := resolveHomeEntryGlyphState(key, it, defaultGlyph, s.Experiments, nowAtToday)

					row := kit.InsetListItem(fmt.Sprintf("hm-it-%s-%d", key, idx), tok, kit.ListItemOptions{
						Label:    firstNonEmptyStr(it.DocTitle, it.RelPath),
						Title:    it.DocTitle,
						Subtitle: sub,
						StartSlot: func() {
							geo.StatusGlyph(tok.Tokens, glyphState,
								geo.WithStatusSize(14),
								geo.WithStatusBoxSize(float32(tok.IconBoxSize)),
								geo.WithStatusProgress(progress),
							)
						},
						EndSlot: func() {
							if timeLabel != "" {
								ui.Text(timeLabel).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(timeCol), style.FontFeatures("tnum"), style.SingleLine(true))
							}
							if it.ChecksTotal > 0 && ((!tm.IsCompleted && key != "completed") || it.ChecksDone >= it.ChecksTotal) {
								ui.Textf("%d/%d", it.ChecksDone, it.ChecksTotal).
									Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
							}
						},
						HoverEndSlot: func() {
							renderHomeHoverActionPill(tok, hoverAction, hoverAction == "继续")
						},
						OnClick: func() {
							s.dispatchOpenIntent(OpenExperimentIntent{
								FilePath: it.RelPath,
								Title:    it.DocTitle,
								StepID:   firstNonEmptyStr(it.StepID, it.ResumeStepID),
								Mode:     mode,
							})
							s.Invalidate()
						},
					})
					if isMobile {
						row.Style(style.MinHeight(float32(tok.Spacing48)))
					}
					components.Tooltip(row, firstNonEmptyStr(it.DocTitle+" · "+it.StepTitle, it.DocTitle))
					if it.RelPath != "" {
						stepID := firstNonEmptyStr(it.StepID, it.ResumeStepID)
						baseYMD := firstNonEmptyStr(s.primaryExperimentDate(it.RelPath, ""), tm.DateYMD, it.DocDate, s.HomeDate, s.resolvedToday().Format("2006-01-02"))
						kit.ContextMenu(row, tok, func(m *kit.Menu) {
							m.Item("打开笔记").OnClick(func() {
								s.dispatchOpenIntent(OpenExperimentIntent{
									FilePath: it.RelPath,
									Title:    it.DocTitle,
									StepID:   stepID,
									Mode:     OpenModeDefault,
								})
								s.Invalidate()
							})
							m.Item("进入执行").OnClick(func() {
								if s.OnOpenIntent != nil {
									s.dispatchOpenIntent(OpenExperimentIntent{
										FilePath: it.RelPath,
										Title:    it.DocTitle,
										StepID:   stepID,
										Mode:     OpenModeLab,
									})
								} else {
									s.OpenFileInPane(s.ActivePaneID, it.RelPath, firstNonEmptyStr(it.DocTitle, it.RelPath), ModeLab, false)
								}
								s.Invalidate()
							})
							if s.OnRescheduleExperiment != nil {
								m.Item("整篇实验顺延到明天").OnClick(func() {
									dayStr := strings.TrimSpace(baseYMD)
									if len(dayStr) >= 10 {
										dayStr = dayStr[:10]
									}
									baseT, err := time.ParseInLocation("2006-01-02", dayStr, time.Local)
									if err != nil {
										baseT = s.resolvedToday()
									}
									nextYMD := baseT.AddDate(0, 0, 1).Format("2006-01-02")
									s.OnRescheduleExperiment(it.RelPath, nextYMD, "")
									s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "整篇实验已顺延至明天"})
									s.Invalidate()
								})
							}
						})
					}
				}
			})
		})
	}

	renderBucket("today", todayHeading, ag.DateActions, OpenModeLab, geo.StatusActive, false, "继续")
	renderBucket("completed", "已完成记录", ag.DateCompleted, OpenModeReview, geo.StatusDone, false, "打开")
	renderBucket("overdue", "需要处理", ag.OverdueIncomplete, OpenModeLab, geo.StatusOverdue, true, "继续")
	renderBucket("wait", "正在等待", ag.Waiting, OpenModeLab, geo.StatusDraft, false, "继续")

	pendingUnsched := filterHomePendingUnscheduled(ag.Unscheduled)
	if len(pendingUnsched) > 0 {
		ui.Column().Key("hm-blk-unsched").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
			renderHomeSectionHeader(tok, "待安排", len(pendingUnsched), false)
			card := newHomeInsetGroupCard(tok, isMobile)
			card.Children(func() {
				for idx, u := range pendingUnsched {
					u := u
					if idx > 0 {
						ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
					}
					row := kit.InsetListItem(fmt.Sprintf("hm-un-%d", idx), tok, kit.ListItemOptions{
						Label: u.Title,
						Title: u.Title,
						StartSlot: func() {
							geo.StatusGlyph(tok.Tokens, geo.StatusDraft,
								geo.WithStatusSize(14),
								geo.WithStatusBoxSize(float32(tok.IconBoxSize)),
							)
						},
						EndSlot: func() {
							if u.Folder != "" {
								ui.Text(u.Folder).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
							}
						},
						HoverEndSlot: func() {
							renderHomeHoverActionPill(tok, "打开", false)
						},
						OnClick: func() {
							s.dispatchOpenIntent(OpenExperimentIntent{
								FilePath: u.RelPath,
								Title:    u.Title,
								Mode:     OpenModeEdit,
							})
							s.Invalidate()
						},
					})
					if isMobile {
						row.Style(style.MinHeight(float32(tok.Spacing48)))
					}
					components.Tooltip(row, firstNonEmptyStr(u.RelPath, u.Title))
				}
			})
		})
	}
}

func (s *Shell) renderHomeUtilityColumn(tok theme.Tokens, isMobile bool) {
	today := s.resolvedToday()
	expiryItems := s.homeExpiryAlertItems()
	expiredCnt, depletedCnt, nearCnt, lowCnt := 0, 0, 0, 0
	for _, it := range expiryItems {
		h := it.HealthFlags(today)
		if h.Depleted {
			depletedCnt++
		}
		if h.Expired {
			expiredCnt++
		}
		if h.ExpiringSoon {
			nearCnt++
		}
		if h.LowStock {
			lowCnt++
		}
	}
	var tipParts []string
	if depletedCnt > 0 {
		tipParts = append(tipParts, fmt.Sprintf("%d 项已耗尽", depletedCnt))
	}
	if expiredCnt > 0 {
		tipParts = append(tipParts, fmt.Sprintf("%d 项已过期", expiredCnt))
	}
	if nearCnt > 0 {
		tipParts = append(tipParts, fmt.Sprintf("%d 项临期", nearCnt))
	}
	if lowCnt > 0 {
		tipParts = append(tipParts, fmt.Sprintf("%d 项偏低", lowCnt))
	}
	shelfTip := "打开工作台 · 试剂"
	if len(tipParts) > 0 {
		shelfTip = "打开工作台 · 试剂（" + strings.Join(tipParts, "，") + "）"
	}

	type benchToolBtn struct {
		key       string
		label     string
		icon      *ui.SVG
		toolID    string
		subTarget string
	}
	toolsList := []benchToolBtn{
		{key: "plate", label: "孔板", icon: lucide.Grid2x2(), toolID: "plate"},
		{key: "dilution", label: "配液", icon: lucide.Calculator(), toolID: "dilution"},
		{key: "boxes", label: "冻存", icon: lucide.Snowflake(), toolID: "pantry", subTarget: "boxes"},
		{key: "shelf", label: "试剂", icon: lucide.Package(), toolID: "pantry", subTarget: "shelf"},
		{key: "vivarium", label: "动物房", icon: lucide.PawPrint(), toolID: "pantry", subTarget: "vivarium"},
	}

	renderToolTile := func(tb benchToolBtn, mobileStrip bool) {
		padH := float32(tok.Spacing4)
		if mobileStrip || isMobile {
			padH = float32(tok.Spacing8)
		}
		attrs := []style.Attr{
			style.Padding(float32(tok.Spacing12), padH),
			style.Radius(float32(tok.ControlRadius)),
			style.Align(style.Center), style.Justify(style.Center),
			style.Background(tok.Surface),
			style.BorderWidth(1),
			style.BorderColor(tok.BorderSubtle),
			style.Hover(style.Background(tok.Elevated)),
			ui.Animate(&ui.Transition{Animation: theme.MotionInstant}),
		}
		if mobileStrip {
			attrs = append(attrs,
				style.Width(float32(tok.Spacing48)*1.8),
				style.MinHeight(float32(tok.Spacing48)),
				style.SnapAlign(style.Start),
			)
		} else {
			attrs = append(attrs, style.Grow(1), style.MinWidth(0))
		}
		tile := ui.ButtonBase().Key("home-tool-"+tb.key).Style(attrs...).Label(tb.label)
		if isMobile {
			tile.Style(style.BorderWidth(0), style.MinHeight(float32(tok.Spacing48)))
		}
		theme.ApplyTactilePress(tile)
		kit.ApplyFocusRing(tile, tok)
		tile.Children(func() {
			if tb.key == "shelf" && len(expiryItems) > 0 {
				ui.Box().Style(
					style.Position(style.Absolute),
					style.Top(float32(tok.Spacing8)), style.Right(float32(tok.Spacing8)),
					style.Width(6), style.Height(6),
					style.Radius(float32(tok.PillRadius)), style.Background(tok.Warning),
				).PassThrough(true)
			}
			ui.Column().Style(style.Align(style.Center), style.Justify(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Icon(tb.icon).Style(style.Width(float32(tok.IconLg)), style.Height(float32(tok.IconLg)), style.TextColor(tok.Text))
				ui.Text(tb.label).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.SingleLine(true))
			})
		})
		tip := "打开工作台 · " + tb.label
		if tb.key == "shelf" {
			tip = shelfTip
		}
		components.Tooltip(tile, tip)
		tile.OnClick(func() {
			s.OpenWorkbench(tb.toolID, tb.subTarget)
			s.Invalidate()
		})
	}

	// 1. 4-Column Tactile Bench Tool Dock
	ui.Column().Key("home-tools-sec").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text("台面工具").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted), style.SingleLine(true))
			ui.Spacer()
			if !isMobile {
				moreBtn := ui.ButtonBase().Key("home-tool-more").
					Style(
						style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						style.Radius(float32(tok.ControlRadius)),
						style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true),
						style.Background(style.Transparent),
						style.Hover(style.Background(tok.GhostHover)),
					).
					Label("更多 ↗")
				theme.ApplyTactilePress(moreBtn)
				kit.ApplyFocusRing(moreBtn, tok)
				moreBtn.Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("更多").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
						ui.Icon(lucide.ArrowUpRight()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
					})
				})
				s.shellMenuButton(moreBtn, func(m *shellMenu) {
					m.Item("参考示例").OnClick(func() {
						s.OpenWorkbench("sop", "")
					})
				})
			}
		})

		if isMobile {
			mobileRow1 := []benchToolBtn{toolsList[0], toolsList[1], toolsList[2]}
			mobileRow2 := []benchToolBtn{toolsList[3], toolsList[4]}
			ui.Column().Key("home-tools-bar").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Stretch), style.Gap(float32(tok.Spacing8))).Children(func() {
					for _, tb := range mobileRow1 {
						renderToolTile(tb, false)
					}
				})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Stretch), style.Gap(float32(tok.Spacing8))).Children(func() {
					for _, tb := range mobileRow2 {
						renderToolTile(tb, false)
					}
					moreTile := ui.ButtonBase().Key("home-tool-more").
						Style(
							style.Grow(1), style.MinWidth(0), style.MinHeight(float32(tok.Spacing48)),
							style.Padding(float32(tok.Spacing12), float32(tok.Spacing8)),
							style.Radius(float32(tok.ControlRadius)),
							style.Align(style.Center), style.Justify(style.Center),
							style.Background(tok.Surface),
							style.BorderWidth(0),
							style.Hover(style.Background(tok.Elevated)),
						).
						Label("更多")
					theme.ApplyTactilePress(moreTile)
					kit.ApplyFocusRing(moreTile, tok)
					moreTile.Children(func() {
						ui.Column().Style(style.Align(style.Center), style.Justify(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Icon(lucide.Ellipsis()).Style(style.Width(float32(tok.IconLg)), style.Height(float32(tok.IconLg)), style.TextColor(tok.TextMuted))
							ui.Text("更多").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted), style.SingleLine(true))
						})
					})
					s.shellMenuButton(moreTile, func(m *shellMenu) {
						m.Item("参考示例").OnClick(func() {
							s.OpenWorkbench("sop", "")
						})
					})
				})
			})
		} else {
			ui.Row().Key("home-tools-bar").Style(style.Width(style.Fill), style.Align(style.Stretch), style.Gap(float32(tok.Spacing8))).Children(func() {
				for _, tb := range toolsList {
					renderToolTile(tb, false)
				}
			})
		}
	})

	// 2. Compact HomePins list (collapsed when empty)
	if len(s.HomePins) > 0 {
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
		s.renderHomePinsSection(tok, isMobile)
	}

	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

	// 3. Recent non-template experiments (3-5 rows)
	s.renderHomeRecentSection(tok, isMobile)
}

func (s *Shell) folderNoteCount(folderRel string) int {
	norm := strings.Trim(strings.ReplaceAll(strings.TrimSpace(folderRel), "\\", "/"), "/")
	if norm == "" {
		return 0
	}
	prefix := norm + "/"
	if len(s.VaultFiles) > 0 {
		cnt := 0
		for _, f := range s.VaultFiles {
			if f.IsTemplate || f.IsAsset {
				continue
			}
			fDir := strings.Trim(strings.ReplaceAll(strings.TrimSpace(f.Folder), "\\", "/"), "/")
			if fDir == "" {
				fDir = parentVaultFolder(f.RelPath)
			}
			if fDir == norm || strings.HasPrefix(fDir, prefix) {
				cnt++
			}
		}
		return cnt
	}
	seen := map[string]bool{}
	for _, exp := range s.Experiments {
		if exp.IsDerivedStep {
			continue
		}
		rel := strings.Trim(strings.ReplaceAll(strings.TrimSpace(firstNonEmptyStr(exp.FilePath, exp.DesignID, exp.ID)), "\\", "/"), "/")
		if rel == "" || seen[rel] {
			continue
		}
		fDir := strings.Trim(strings.ReplaceAll(strings.TrimSpace(exp.Folder), "\\", "/"), "/")
		if fDir == "" {
			fDir = parentVaultFolder(rel)
		}
		if fDir == norm || strings.HasPrefix(fDir, prefix) {
			seen[rel] = true
		}
	}
	return len(seen)
}

func (s *Shell) renderHomePinsSection(tok theme.Tokens, isMobile bool) {
	if len(s.HomePins) == 0 {
		return
	}
	ui.Column().Key("home-pins-sec").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		renderHomeSectionHeader(tok, "固定入口", len(s.HomePins), false)
		limit := len(s.HomePins)
		if limit > 8 {
			limit = 8
		}
		card := newHomeInsetGroupCard(tok, isMobile)
		card.Children(func() {
			for idx := 0; idx < limit; idx++ {
				pin := s.HomePins[idx]
				if idx > 0 {
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				}
				icon := lucide.FileText()
				if pin.Kind == "file" && pin.Target != "" {
					icon = s.iconForFilePath(pin.Target)
				}
				icoCol := tok.TextMuted
				switch pin.Kind {
				case "folder":
					icon = lucide.Folder()
				case "box":
					icon = lucide.Snowflake()
				case "tool":
					icon = lucide.Wrench()
				}
				broken := pin.Status == "trashed" || pin.Status == "missing"
				if broken {
					icon = lucide.TriangleAlert()
					icoCol = tok.Warning
				}
				label := firstNonEmptyStr(pin.Label, pin.Target, "未命名入口")
				tip := label
				if pin.Target != "" && pin.Target != label {
					tip = label + " · " + pin.Target
				}
				statusText := ""
				switch pin.Status {
				case "trashed":
					statusText = "已移入回收站"
				case "missing":
					statusText = "已失效"
				}
				folderNoteCnt := 0
				if !broken && pin.Kind == "folder" && pin.Target != "" {
					folderNoteCnt = s.folderNoteCount(pin.Target)
				}

				actionHandled := false
				var hoverEnd func()
				if !broken && s.OnRemoveHomePin != nil {
					hoverEnd = func() {
						xBtn := components.IconButton(lucide.X(), "取消固定", components.ButtonGhost).Key("home-pin-unpin-" + pin.ID)
						components.Tooltip(xBtn, "取消固定主页")
						xBtn.OnClick(func() {
							actionHandled = true
							s.OnRemoveHomePin(pin.ID)
							s.Invalidate()
						})
					}
				}
				row := kit.InsetListItem("home-pin-"+pin.ID, tok, kit.ListItemOptions{
					Label:    label,
					Title:    label,
					Subtitle: statusText,
					StartSlot: func() {
						kit.IconBox(tok, icon, icoCol)
					},
					EndSlot: func() {
						if broken && s.OnRemoveHomePin != nil {
							rmBtn := ui.ButtonBase().Key("home-pin-rm-"+pin.ID).
								Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Warning.Alpha(0.13)), style.BorderWidth(0), style.Align(style.Center), style.Justify(style.Center)).
								Label("移除")
							if isMobile {
								touchMin := mobileTouchMin(ui.Current())
								rmBtn.Style(style.MinWidth(touchMin), style.MinHeight(touchMin))
							}
							rmBtn.Children(func() {
								ui.Text("移除").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.WarningText), style.SingleLine(true))
							})
							rmBtn.OnClick(func() {
								actionHandled = true
								s.OnRemoveHomePin(pin.ID)
								s.Invalidate()
							})
							return
						}
						if !broken && pin.Kind == "folder" && folderNoteCnt > 0 {
							ui.Textf("%d 份笔记", folderNoteCnt).Style(
								style.FontSize(float32(tok.TextMeta)),
								style.TextColor(tok.TextMuted),
								style.FontFeatures("tnum"),
								style.SingleLine(true),
							)
						}
					},
					HoverEndSlot: hoverEnd,
					OnClick: func() {
						if actionHandled {
							return
						}
						s.openHomePin(pin)
						s.Invalidate()
					},
				})
				if isMobile {
					row.Style(style.MinHeight(float32(tok.Spacing48)))
				}
				components.Tooltip(row, tip)
				kit.ContextMenu(row, tok, func(m *kit.Menu) {
					switch pin.Kind {
					case "folder":
						if !broken && pin.Target != "" {
							m.Item("在此课题新建笔记").OnClick(func() {
								s.triggerVaultNewFile(pin.Target)
								s.Invalidate()
							})
							m.Item("在文件树中定位").OnClick(func() {
								s.SelectAndExpandFolder(pin.Target)
								s.Invalidate()
							})
						}
					case "file":
						if !broken && pin.Target != "" {
							m.Item("打开").OnClick(func() {
								s.openHomePin(pin)
								s.Invalidate()
							})
							m.Item("在新标签页打开").OnClick(func() {
								openMode := s.DefaultFileOpenMode()
								if s.PeekMobileLayout() {
									openMode = s.mobileDefaultOpenModeForPath(pin.Target)
								}
								s.OpenFileInPane(s.ActivePaneID, pin.Target, label, openMode, true)
								s.Invalidate()
							})
						}
					default:
						m.Item("打开").OnClick(func() {
							s.openHomePin(pin)
							s.Invalidate()
						})
					}
					if s.OnRemoveHomePin != nil {
						if !broken {
							m.Separator()
						}
						m.Item("取消固定主页").OnClick(func() {
							s.OnRemoveHomePin(pin.ID)
							s.Invalidate()
						})
					}
				})
			}
		})
	})
}

func (s *Shell) openHomePin(pin HomePinItem) {
	if s.OnOpenHomePin != nil {
		s.OnOpenHomePin(pin)
		return
	}
	switch pin.Kind {
	case "file":
		if pin.Status == "" && pin.Target != "" {
			s.dispatchOpenIntent(OpenExperimentIntent{
				FilePath: pin.Target,
				Title:    pin.Label,
				Mode:     OpenModeDefault,
			})
		}
	case "folder":
		if pin.Status == "" && pin.Target != "" {
			s.SelectedTreePath = pin.Target
			if s.folderOpen == nil {
				s.folderOpen = map[string]bool{}
			}
			s.folderOpen[pin.Target] = true
			if !s.LeftExpanded() {
				s.SetLeftExpanded(true)
			}
		}
	case "box":
		if pin.Status == "" {
			s.OpenWorkbench("pantry", "box:"+pin.Target)
		} else {
			s.OpenWorkbench("pantry", "boxes")
		}
	case "tool":
		s.OpenWorkbench(pin.Target, pin.SubTarget)
	}
}

func (s *Shell) renderHomeRecentSection(tok theme.Tokens, isMobile bool) {
	recents := s.homeRecentExperiments(5)
	ui.Column().Key("home-recent-sec").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		renderHomeSectionHeader(tok, "最近笔记", len(recents), false)
		if len(recents) == 0 {
			ui.Text("暂无最近笔记").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			return
		}
		card := newHomeInsetGroupCard(tok, isMobile)
		card.Children(func() {
			for idx, r := range recents {
				r := r
				if idx > 0 {
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				}
				rightMeta := firstNonEmptyStr(r.Folder, r.Date)
				if r.Folder != "" && r.Date != "" {
					rightMeta = r.Folder + " · " + r.Date
				}
				noteIcon := lucide.FileText()
				if r.HasSteps {
					noteIcon = lucide.FlaskConical()
				}
				row := kit.InsetListItem(fmt.Sprintf("home-recent-%d", idx), tok, kit.ListItemOptions{
					Label: r.Title,
					Title: r.Title,
					StartSlot: func() {
						kit.IconBox(tok, noteIcon, tok.TextMuted)
					},
					EndSlot: func() {
						if rightMeta != "" {
							ui.Text(rightMeta).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
						}
					},
					HoverEndSlot: func() {
						renderHomeHoverActionPill(tok, "打开", false)
					},
					OnClick: func() {
						s.dispatchOpenIntent(OpenExperimentIntent{
							FilePath: r.RelPath,
							Title:    r.Title,
							Mode:     OpenModeDefault,
						})
						s.Invalidate()
					},
				})
				if isMobile {
					row.Style(style.MinHeight(float32(tok.Spacing48)))
				}
				tip := r.Title
				if r.RelPath != "" {
					tip = r.Title + " · " + r.RelPath
				}
				components.Tooltip(row, tip)
				kit.ContextMenu(row, tok, func(m *kit.Menu) {
					m.Item("打开").OnClick(func() {
						s.dispatchOpenIntent(OpenExperimentIntent{
							FilePath: r.RelPath,
							Title:    r.Title,
							Mode:     OpenModeDefault,
						})
						s.Invalidate()
					})
					if r.RelPath != "" {
						m.Item("在新标签页打开").OnClick(func() {
							s.OpenFileInPane(s.ActivePaneID, r.RelPath, r.Title, s.DefaultFileOpenMode(), true)
							s.Invalidate()
						})
						m.Item("向右分屏打开").OnClick(func() {
							s.SplitPaneWithTab(s.ActivePaneID, WorkspaceTab{
								Kind: TabFile, Title: r.Title, FilePath: r.RelPath, Mode: s.DefaultFileOpenMode(),
							}, "right")
							s.Invalidate()
						})
					}
					if r.RelPath != "" && (s.OnPinToHome != nil || s.OnRemoveHomePin != nil) {
						m.Separator()
						if pinned, ok := s.findHomePin(vault.PinKindFile, r.RelPath); ok {
							pinID := pinned.ID
							m.Item("取消固定主页").Disabled(s.OnRemoveHomePin == nil).OnClick(func() {
								if s.OnRemoveHomePin != nil {
									s.OnRemoveHomePin(pinID)
									s.Invalidate()
								}
							})
						} else if s.OnPinToHome != nil {
							m.Item("固定到主页").OnClick(func() {
								s.OnPinToHome(vault.PinKindFile, r.RelPath, "", r.Title)
								s.Invalidate()
							})
						}
					}
				})
			}
		})
	})
}

type homeProjectSummary struct {
	Folder      string
	NoteCount   int
	LatestTitle string
	LatestRel   string
	LatestDate  string
}

func (s *Shell) collectHomeProjectSummaries() []homeProjectSummary {
	if len(s.VaultFiles) == 0 {
		return nil
	}
	byFolder := map[string]*homeProjectSummary{}
	for _, f := range s.VaultFiles {
		if f.IsTemplate || f.IsAsset || !vault.IsNoteFileName(f.RelPath) {
			continue
		}
		dir := strings.Trim(strings.ReplaceAll(strings.TrimSpace(f.Folder), "\\", "/"), "/")
		if dir == "" {
			dir = parentVaultFolder(f.RelPath)
		}
		if dir == "" {
			continue
		}
		top := dir
		if slash := strings.IndexByte(top, '/'); slash >= 0 {
			top = top[:slash]
		}
		if top == "" {
			continue
		}
		sum, ok := byFolder[top]
		if !ok {
			sum = &homeProjectSummary{Folder: top}
			byFolder[top] = sum
		}
		sum.NoteCount++
		title := firstNonEmptyStr(strings.TrimSpace(f.Title), trimNoteBaseTitle(f.RelPath))
		if sum.LatestRel == "" || f.Date > sum.LatestDate || (f.Date == sum.LatestDate && f.ModTime.After(time.Time{})) {
			sum.LatestRel = f.RelPath
			sum.LatestTitle = title
			sum.LatestDate = f.Date
		}
	}
	out := make([]homeProjectSummary, 0, len(byFolder))
	for _, v := range byFolder {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].NoteCount != out[j].NoteCount {
			return out[i].NoteCount > out[j].NoteCount
		}
		return out[i].Folder < out[j].Folder
	})
	if len(out) > 6 {
		out = out[:6]
	}
	return out
}

func (s *Shell) collectHomeTemplateFiles() []vault.FileEntry {
	if len(s.VaultFiles) == 0 {
		return nil
	}
	var out []vault.FileEntry
	for _, f := range s.VaultFiles {
		if !f.IsTemplate || !vault.IsNoteFileName(f.RelPath) {
			continue
		}
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].RelPath) < strings.ToLower(out[j].RelPath)
	})
	if len(out) > 6 {
		out = out[:6]
	}
	return out
}

func trimNoteBaseTitle(rel string) string {
	norm := strings.ReplaceAll(strings.TrimSpace(rel), "\\", "/")
	if slash := strings.LastIndexByte(norm, '/'); slash >= 0 {
		norm = norm[slash+1:]
	}
	if len(norm) > 3 && strings.EqualFold(norm[len(norm)-3:], ".md") {
		norm = norm[:len(norm)-3]
	}
	return norm
}

func (s *Shell) renderHomeProjectsAndTemplatesSection(tok theme.Tokens, todayYMD string, isMobile bool) {
	projects := s.collectHomeProjectSummaries()
	templates := s.collectHomeTemplateFiles()

	ui.Column().Key("home-projects-templates-sec").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing16))).Children(func() {
		// 1. Active Research Projects (or calm starter cards when vault has no folders yet)
		ui.Column().Key("home-projects-sec").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
				ui.Text("研究课题").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted), style.SingleLine(true))
				ui.Spacer()
				if len(projects) > 0 {
					ui.Text(fmt.Sprintf("%d 个课题目录", len(projects))).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
				}
			})
			if len(projects) == 0 {
				ui.Row().Style(style.Width(style.Fill), style.Wrap(isMobile), style.Gap(float32(tok.Spacing8))).Children(func() {
					renderStarterCard := func(key, title, hint string, icon *ui.SVG, onClick func()) {
						btn := ui.ButtonBase().Key(key).Label(title).Style(
							style.Grow(1), style.MinWidth(0),
							style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(tok.Surface),
							style.BorderWidth(1),
							style.BorderColor(tok.BorderSubtle),
							style.Hover(style.Background(tok.Elevated)),
							style.Align(style.Center),
							style.Justify(style.Start),
							style.Gap(float32(tok.Spacing12)),
						).OnClick(onClick)
						theme.ApplyTactilePress(btn)
						btn.Children(func() {
							ui.Icon(icon).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.Accent), style.NoShrink(true))
							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
								ui.Text(title).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true))
								ui.Text(hint).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
							})
						})
					}
					renderStarterCard("home-starter-note", "新建实验记录", "纯白纸 Markdown，支持 /step 计时与孔板", lucide.FilePlus(), func() {
						s.triggerCreateBlankExperiment()
						s.Invalidate()
					})
					renderStarterCard("home-starter-tpl", "从实验模板起步", "CCK-8、WB、细胞传代等标准实验流程", lucide.LayoutTemplate(), func() {
						if s.OnOpenTemplatePicker != nil {
							s.OnOpenTemplatePicker(todayYMD)
						} else {
							s.triggerCreateBlankExperiment()
						}
						s.Invalidate()
					})
				})
			} else {
				cols := 2
				if isMobile {
					cols = 1
				}
				for i := 0; i < len(projects); i += cols {
					rowEnd := min(i+cols, len(projects))
					ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
						for j := i; j < rowEnd; j++ {
							proj := projects[j]
							card := ui.ButtonBase().Key("home-proj-"+proj.Folder).Label(proj.Folder).Style(
								style.Grow(1), style.MinWidth(0),
								style.Padding(float32(tok.Spacing12)),
								style.Radius(float32(tok.ControlRadius)),
								style.Background(tok.Surface),
								style.BorderWidth(1),
								style.BorderColor(tok.BorderSubtle),
								style.Hover(style.Background(tok.Elevated)),
								style.Align(style.Start),
								style.Justify(style.Start),
							).OnClick(func() {
								if proj.LatestRel != "" {
									s.dispatchOpenIntent(OpenExperimentIntent{
										FilePath: proj.LatestRel,
										Title:    proj.LatestTitle,
										Mode:     OpenModeDefault,
									})
									s.Invalidate()
								}
							})
							theme.ApplyTactilePress(card)
							card.Children(func() {
								ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
									ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
										ui.Icon(lucide.Folder()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.Accent), style.NoShrink(true))
										ui.Text(proj.Folder).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
										ui.Text(fmt.Sprintf("%d 篇", proj.NoteCount)).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.NoShrink(true))
									})
									if proj.LatestTitle != "" {
										ui.Text("最近 · "+proj.LatestTitle).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
									}
								})
							})
						}
						if cols == 2 && rowEnd-i == 1 {
							ui.Box().Style(style.Grow(1), style.MinWidth(0))
						}
					})
				}
			}
		})

		// 2. Quick-Launch Experiment Templates from `templates/*.md`
		if len(templates) > 0 {
			ui.Column().Key("home-templates-sec").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
					ui.Text("常用实验模板").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted), style.SingleLine(true))
					ui.Spacer()
					if s.OnOpenTemplatePicker != nil {
						allTplBtn := ui.ButtonBase().Key("home-templates-all").Label("全部模板").Style(
							style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(style.Transparent),
							style.Hover(style.Background(tok.GhostHover)),
						).OnClick(func() {
							s.OnOpenTemplatePicker(todayYMD)
							s.Invalidate()
						})
						allTplBtn.Children(func() {
							ui.Text("全部模板 →").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
						})
					}
				})
				cols := 2
				if isMobile {
					cols = 1
				}
				for i := 0; i < len(templates); i += cols {
					rowEnd := min(i+cols, len(templates))
					ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
						for j := i; j < rowEnd; j++ {
							tf := templates[j]
							tTitle := firstNonEmptyStr(strings.TrimSpace(tf.Title), trimNoteBaseTitle(tf.RelPath))
							tBtn := ui.ButtonBase().Key("home-tpl-"+tf.RelPath).Label("使用模板 "+tTitle).Style(
								style.Grow(1), style.MinWidth(0),
								style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
								style.Radius(float32(tok.ControlRadius)),
								style.Background(tok.Surface),
								style.BorderWidth(1),
								style.BorderColor(tok.BorderSubtle),
								style.Hover(style.Background(tok.Elevated)),
								style.Align(style.Center),
								style.Justify(style.SpaceBetween),
								style.Gap(float32(tok.Spacing8)),
							).OnClick(func() {
								if s.OnVaultDuplicate != nil {
									s.OnVaultDuplicate(tf.RelPath, todayYMD)
								} else {
									s.dispatchOpenIntent(OpenExperimentIntent{
										FilePath: tf.RelPath,
										Title:    tTitle,
										Mode:     OpenModeDefault,
									})
								}
								s.Invalidate()
							})
							theme.ApplyTactilePress(tBtn)
							tBtn.Children(func() {
								ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
									ui.Icon(lucide.FileText()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
									ui.Text(tTitle).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
								})
								ui.Text("新建").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent), style.NoShrink(true))
							})
						}
						if cols == 2 && rowEnd-i == 1 {
							ui.Box().Style(style.Grow(1), style.MinWidth(0))
						}
					})
				}
			})
		}
	})
}

func (s *Shell) renderHomeLabPulseSection(tok theme.Tokens, isMobile bool) {
	noteCnt, tplCnt := 0, 0
	for _, f := range s.VaultFiles {
		if f.IsAsset || !vault.IsNoteFileName(f.RelPath) {
			continue
		}
		if f.IsTemplate {
			tplCnt++
		} else {
			noteCnt++
		}
	}
	activeExpCnt := 0
	for _, e := range s.Experiments {
		if !e.IsDerivedStep && e.Stage == StageInProgress {
			activeExpCnt++
		}
	}
	reagentCnt := len(s.PantryItems)
	expiryItems := s.homeExpiryAlertItems()
	expiryLabel := "库存与效期正常"
	expiryCol := tok.TextMuted
	if len(expiryItems) > 0 {
		expiryLabel = fmt.Sprintf("%d 项需关注", len(expiryItems))
		expiryCol = tok.Warning
		today := s.resolvedToday()
		for _, it := range expiryItems {
			h := it.HealthFlags(today)
			if h.Expired || h.Depleted {
				expiryCol = tok.Danger
				break
			}
		}
	}

	ui.Column().Key("home-lab-pulse-sec").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Text("实验室实况").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted), style.SingleLine(true))
		ui.Row().Style(style.Width(style.Fill), style.Wrap(isMobile), style.Gap(float32(tok.Spacing8))).Children(func() {
			renderMetricTile := func(key, label, value, sub string, subCol style.Color, onClick func()) {
				tile := ui.ButtonBase().Key(key).Label(label).Style(
					style.Grow(1), style.MinWidth(0),
					style.Padding(float32(tok.Spacing12)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.Surface),
					style.BorderWidth(1),
					style.BorderColor(tok.BorderSubtle),
					style.Hover(style.Background(tok.Elevated)),
					style.Align(style.Start),
					style.Justify(style.Start),
				).OnClick(onClick)
				theme.ApplyTactilePress(tile)
				tile.Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
						ui.Text(value).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.FontFeatures("tnum"), style.TextColor(tok.Text), style.SingleLine(true))
						ui.Text(sub).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(subCol), style.SingleLine(true), style.Ellipsis("…"))
					})
				})
			}
			noteSub := fmt.Sprintf("%d 份模板 · %d 项进行中", tplCnt, activeExpCnt)
			renderMetricTile("home-pulse-notes", "科研笔记", fmt.Sprintf("%d 篇", noteCnt), noteSub, tok.TextMuted, func() {
				s.OpenPaletteWith("", "")
				s.Invalidate()
			})
			renderMetricTile("home-pulse-pantry", "实验试剂", fmt.Sprintf("%d 项", reagentCnt), expiryLabel, expiryCol, func() {
				s.OpenWorkbench("pantry", "shelf")
				s.Invalidate()
			})
		})
	})
}

