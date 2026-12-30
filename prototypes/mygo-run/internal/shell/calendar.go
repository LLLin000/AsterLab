package shell

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/craft"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/LLLin000/AsterUI/motion"

	"asterlab-mygo-prototype/internal/schedule"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"
)

// StageLabel returns the human-readable Chinese lifecycle label for an ExperimentStage.
func StageLabel(stage ExperimentStage) string {
	switch stage {
	case StageDraft:
		return "设计中"
	case StageReady:
		return "方案就绪"
	case StageInProgress:
		return "进行中"
	case StageCompleted:
		return "已完成"
	default:
		return "设计中"
	}
}

func stageTone(stage ExperimentStage) components.BadgeVariant {
	switch stage {
	case StageDraft:
		return components.BadgeWarning
	case StageReady:
		return components.BadgeSuccess
	case StageInProgress:
		return components.BadgeAccent
	case StageCompleted:
		return components.BadgeNeutral
	default:
		return components.BadgeWarning
	}
}

func stageStatusGlyph(stage ExperimentStage) geo.StatusState {
	switch stage {
	case StageDraft:
		return geo.StatusDraft
	case StageReady:
		return geo.StatusPlanned
	case StageInProgress:
		return geo.StatusActive
	case StageCompleted:
		return geo.StatusDone
	default:
		return geo.StatusPlanned
	}
}

func domainEventStatusGlyph(ev schedule.Event) geo.StatusState {
	if ev.Done {
		return geo.StatusDone
	}
	switch ev.Severity {
	case schedule.SeverityDanger:
		return geo.StatusDanger
	case schedule.SeverityWarning:
		return geo.StatusOverdue
	default:
		return geo.StatusPlanned
	}
}

func stageIcon(stage ExperimentStage) *ui.SVG {
	switch stage {
	case StageDraft:
		return lucide.PenLine()
	case StageReady:
		return lucide.FlaskConical()
	case StageInProgress:
		return lucide.Play()
	case StageCompleted:
		return lucide.Check()
	default:
		return lucide.FlaskConical()
	}
}

// timedInterval represents a scheduled block's [startMin, endMin) span within a day.
type timedInterval struct {
	id       string
	startMin float32
	endMin   float32
}

// detectOverlappingExperimentIDs returns the set of experiment IDs whose
// [startMin, endMin) interval intersects at least one other event on the same day
// (strict half-open overlap: startA < endB && startB < endA).
func detectOverlappingExperimentIDs(items []timedInterval) map[string]bool {
	overlaps := make(map[string]bool)
	for i := 0; i < len(items); i++ {
		for j := i + 1; j < len(items); j++ {
			a, b := items[i], items[j]
			if a.startMin < b.endMin && b.startMin < a.endMin {
				overlaps[a.id] = true
				overlaps[b.id] = true
			}
		}
	}
	return overlaps
}

func overlappingTimedIDsForExperiments(exps []ExperimentItem) map[string]bool {
	var intervals []timedInterval
	for _, exp := range exps {
		if exp.StartHour <= 0 {
			continue
		}
		sMin := exp.StartHour * 60.0
		durM := float32(exp.DurationMin)
		if durM < 30 {
			durM = 30
		}
		intervals = append(intervals, timedInterval{id: exp.ID, startMin: sMin, endMin: sMin + durM})
	}
	if len(intervals) < 2 {
		return nil
	}
	return detectOverlappingExperimentIDs(intervals)
}

func experimentPillColors(tok theme.Tokens, exp ExperimentItem) (bg, accent, fg style.Color) {
	if exp.Stage == StageCompleted {
		return tok.Elevated, tok.BorderStrong, tok.TextMuted
	}
	key := strings.TrimSpace(exp.FilePath)
	if key == "" {
		key = strings.TrimSpace(exp.DesignID)
	}
	if key == "" {
		key = strings.TrimSpace(exp.Title)
	}
	if key == "" {
		return stagePillColors(tok, exp.Stage)
	}
	accent = theme.CategoricalColor(key, tok.Dark)
	if tok.Dark {
		bg = accent.Alpha(0.20)
	} else {
		bg = accent.Alpha(0.13)
	}
	fg = tok.Text
	return bg, accent, fg
}

func stagePillColors(tok theme.Tokens, stage ExperimentStage) (bg, accent, fg style.Color) {
	switch stage {
	case StageReady:
		return tok.Success.Alpha(.12), tok.Success, tok.SuccessText
	case StageInProgress:
		return tok.AccentSoftBg, tok.Accent, tok.Accent
	case StageCompleted:
		return tok.Elevated, tok.BorderStrong, tok.TextMuted
	default: // StageDraft
		return tok.Warning.Alpha(.14), tok.Warning, tok.WarningText
	}
}

func (s *Shell) resolvedToday() time.Time {
	if raw := strings.TrimSpace(s.TodayDate); len(raw) >= 10 {
		if t, err := time.ParseInLocation("2006-01-02", raw[:10], time.Local); err == nil {
			return t
		}
	}
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
}

func (s *Shell) ensureSelectedDate() string {
	if raw := strings.TrimSpace(s.SelectedDate); len(raw) >= 10 {
		if _, err := time.ParseInLocation("2006-01-02", raw[:10], time.Local); err == nil {
			return raw[:10]
		}
	}
	today := s.resolvedToday().Format("2006-01-02")
	s.SelectedDate = today
	return today
}

func (s *Shell) ensureCalendarCursor() time.Time {
	if raw := strings.TrimSpace(s.CalendarCursor); len(raw) >= 10 {
		if t, err := time.ParseInLocation("2006-01-02", raw[:10], time.Local); err == nil {
			return t
		}
	}
	sel, err := time.ParseInLocation("2006-01-02", s.ensureSelectedDate(), time.Local)
	if err != nil {
		sel = s.resolvedToday()
	}
	s.CalendarCursor = sel.Format("2006-01-02")
	return sel
}

func (s *Shell) resolvedExperiments() []ExperimentItem {
	if len(s.Experiments) > 0 {
		return s.Experiments
	}
	today := s.resolvedToday().Format("2006-01-02")
	out := make([]ExperimentItem, 0, len(s.Designs)+len(s.RecentRuns))
	for _, r := range s.RecentRuns {
		st := StageInProgress
		if r.Meta == "completed" {
			st = StageCompleted
		}
		out = append(out, ExperimentItem{
			ID:          "run:" + r.ID,
			ActiveRunID: r.ID,
			Title:       r.Title,
			Date:        today,
			Stage:       st,
			Summary:     statusLabel(r.Meta),
		})
	}
	for _, d := range s.Designs {
		st := StageReady
		gap := ""
		if strings.Contains(d.Meta, "设计中") {
			st = StageDraft
			gap = d.Meta
		}
		out = append(out, ExperimentItem{
			ID:       "design:" + d.ID,
			DesignID: d.ID,
			Title:    d.Title,
			Date:     today,
			Stage:    st,
			Summary:  d.Meta,
			GapHint:  gap,
		})
	}
	return out
}

func (s *Shell) triggerCreateForDate(dateYMD string) {
	s.DayPopoverOpen = false
	if s.OnCreateForDate != nil {
		s.OnCreateForDate(dateYMD)
		return
	}
	if s.OnCreate != nil {
		s.OnCreate()
	}
}

func (s *Shell) triggerCreateForDateTime(dateYMD, startTimeHHMM string) {
	s.DayPopoverOpen = false
	if s.OnCreateForDateTime != nil {
		s.OnCreateForDateTime(dateYMD, startTimeHHMM)
		return
	}
	s.triggerCreateForDate(dateYMD)
}

func (s *Shell) openExperiment(exp ExperimentItem) {
	s.DayPopoverOpen = false
	if exp.DesignID != "" {
		s.Selected = exp.DesignID
	} else {
		s.Selected = exp.ID
	}
	if s.OnOpenExperiment != nil {
		s.OnOpenExperiment(exp)
		return
	}
	s.OpenExperimentTab(exp, defaultStageForExperiment(exp))
}

var harvestCageTubeRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*-\d+\s+#\d+\s*·\s*.+`)

func isHarvestCryoEvent(ev schedule.Event) bool {
	if ev.Domain != schedule.DomainReagent {
		return false
	}
	idLow := strings.ToLower(ev.ID)
	srcLow := strings.ToLower(ev.SourceID)
	if strings.HasPrefix(idLow, "reagent-buy-harv-") || strings.HasPrefix(srcLow, "harv-") {
		return true
	}
	titleLow := strings.ToLower(ev.Title)
	subLow := strings.ToLower(ev.Subtitle)
	for _, marker := range []string{"@trace", "@cage.", "biosample"} {
		if strings.Contains(titleLow, marker) || strings.Contains(subLow, marker) {
			return true
		}
	}
	if ev.Kind == schedule.KindReagentPurchase {
		stem := strings.TrimSpace(strings.TrimPrefix(ev.Title, "购入 · "))
		if harvestCageTubeRe.MatchString(stem) {
			return true
		}
	}
	return false
}

func calendarEventBadgeLabel(ev schedule.Event) string {
	if isHarvestCryoEvent(ev) {
		return "取材冻存"
	}
	return schedule.KindLabel(ev.Kind)
}

func calendarEventDisplayTitle(ev schedule.Event) string {
	if isHarvestCryoEvent(ev) && strings.HasPrefix(ev.Title, "购入 · ") {
		return "取材 · " + strings.TrimPrefix(ev.Title, "购入 · ")
	}
	return ev.Title
}

func (s *Shell) primaryExperimentDate(filePath, fallback string) string {
	fp := strings.TrimSpace(filePath)
	if fp != "" {
		for _, item := range s.Experiments {
			if !item.IsDerivedStep && strings.EqualFold(strings.TrimSpace(item.FilePath), fp) && strings.TrimSpace(item.Date) != "" {
				return strings.TrimSpace(item.Date)
			}
		}
	}
	return strings.TrimSpace(fallback)
}

func formatStartHourHHMM(startHour float32) string {
	if startHour <= 0 {
		return ""
	}
	hr := int(startHour)
	mn := int((startHour-float32(hr))*60 + 0.5)
	if mn >= 60 {
		hr++
		mn -= 60
	}
	if hr < 0 || hr > 23 {
		return ""
	}
	return fmt.Sprintf("%02d:%02d", hr, mn)
}

func (s *Shell) cascadeExperimentByDays(exp ExperimentItem, deltaDays int) {
	if s.OnRescheduleExperiment == nil || exp.FilePath == "" || deltaDays == 0 {
		return
	}
	baseYMD := s.primaryExperimentDate(exp.FilePath, exp.Date)
	baseT, err := time.ParseInLocation("2006-01-02", baseYMD, time.Local)
	if err != nil {
		return
	}
	targetYMD := baseT.AddDate(0, 0, deltaDays).Format("2006-01-02")
	hhmm := ""
	if !exp.IsDerivedStep {
		hhmm = formatStartHourHHMM(exp.StartHour)
	}
	s.OnRescheduleExperiment(exp.FilePath, "cascade:"+targetYMD, hhmm)
	s.Invalidate()
}

func (s *Shell) openExperimentInSplit(exp ExperimentItem) {
	s.DayPopoverOpen = false
	path := strings.TrimSpace(exp.FilePath)
	if path == "" {
		path = exp.DesignID
	}
	s.SplitPaneWithTab(s.ActivePaneID, WorkspaceTab{
		Kind:      TabFile,
		Title:     firstNonEmptyStr(exp.Title, "未命名实验"),
		FilePath:  path,
		DesignID:  exp.DesignID,
		RunID:     exp.ActiveRunID,
		Mode:      s.DefaultFileOpenMode(),
		StageLock: exp.Stage,
	}, "right")
}

func weekdayMondayIndex(w time.Weekday) int {
	if w == time.Sunday {
		return 6
	}
	return int(w) - 1
}

func weekdayCNShort(w time.Weekday) string {
	switch w {
	case time.Monday:
		return "一"
	case time.Tuesday:
		return "二"
	case time.Wednesday:
		return "三"
	case time.Thursday:
		return "四"
	case time.Friday:
		return "五"
	case time.Saturday:
		return "六"
	default:
		return "日"
	}
}

func isWeekend(w time.Weekday) bool {
	return w == time.Saturday || w == time.Sunday
}

func isRoutineUndatedReagentEvent(ev schedule.Event) bool {
	if ev.Domain != schedule.DomainReagent || isHarvestCryoEvent(ev) {
		return false
	}
	return ev.Kind == schedule.KindReagentPurchase || ev.Kind == schedule.KindReagentOpened
}

func filterCalendarDisplayEvents(evs []schedule.Event) []schedule.Event {
	if len(evs) == 0 {
		return evs
	}
	out := make([]schedule.Event, 0, len(evs))
	for _, ev := range evs {
		if isRoutineUndatedReagentEvent(ev) {
			continue
		}
		out = append(out, ev)
	}
	return out
}

func (s *Shell) calendarHomeView() {
	c := ui.Current()
	t := peekTheme(c)
	tok := theme.GetTokens(t)
	today := s.resolvedToday()
	todayYMD := today.Format("2006-01-02")
	selDateYMD := s.ensureSelectedDate()
	cursor := s.ensureCalendarCursor()

	if !s.calFilterInited {
		s.calFilterInited = true
		s.CalendarDomainFilter = schedule.DefaultFilter()
	}
	domFlt := s.CalendarDomainFilter
	domFlt.Query = s.Query
	displayCalEvents := filterCalendarDisplayEvents(s.CalendarEvents)
	evByDate := schedule.IndexByDate(displayCalEvents, domFlt)

	allExps := s.resolvedExperiments()
	query := strings.ToLower(strings.TrimSpace(s.Query))
	byDate := map[string][]ExperimentItem{}
	if domFlt.ShowExperiment {
		seenDateFile := map[string]bool{}
		for _, exp := range allExps {
			if query != "" && !strings.Contains(strings.ToLower(exp.Title), query) && !strings.Contains(strings.ToLower(exp.Summary), query) {
				continue
			}
			if strings.TrimSpace(exp.Date) == "" {
				if exp.Stage == StageInProgress {
					exp.Date = todayYMD
				} else {
					continue
				}
			}
			byDate[exp.Date] = append(byDate[exp.Date], exp)
			fk := firstNonEmptyStr(exp.FilePath, exp.DesignID, exp.ID)
			seenDateFile[exp.Date+"|"+fk] = true
		}
		// Project cross-day DaySteps dates onto byDate so multi-day experiments
		// with explicit DaySteps also surface on their later step days in Week View
		// using ONLY that day's own step times (never inheriting D0's StartHour).
		for _, exp := range allExps {
			if exp.IsDerivedStep || len(exp.DaySteps) == 0 {
				continue
			}
			if query != "" && !strings.Contains(strings.ToLower(exp.Title), query) && !strings.Contains(strings.ToLower(exp.Summary), query) {
				continue
			}
			fk := firstNonEmptyStr(exp.FilePath, exp.DesignID, exp.ID)
			stepsByDay := map[string][]CalendarDayStep{}
			var dayOrder []string
			for _, st := range exp.DaySteps {
				dYMD := resolveDayStepDateYMD(exp.Date, st)
				if dYMD == "" || dYMD == exp.Date || seenDateFile[dYMD+"|"+fk] {
					continue
				}
				stCopy := st
				stCopy.DateYMD = dYMD
				if _, ok := stepsByDay[dYMD]; !ok {
					dayOrder = append(dayOrder, dYMD)
				}
				stepsByDay[dYMD] = append(stepsByDay[dYMD], stCopy)
			}
			for _, dYMD := range dayOrder {
				seenDateFile[dYMD+"|"+fk] = true
				projected := exp
				projected.ID = exp.ID + "@" + dYMD
				projected.Date = dYMD
				projected.StartHour = 0
				projected.DurationMin = 0
				projected.DaySteps = stepsByDay[dYMD]
				if sm, ok := earliestTimedStepMinOnDate(projected.DaySteps, dYMD, dYMD); ok {
					projected.StartHour = float32(sm) / 60.0
					projected.StartTimeSet = true
				} else {
					projected.StartTimeSet = false
				}
				byDate[dYMD] = append(byDate[dYMD], projected)
			}
		}
	}

	winH := c.Size().Peek().Height
	compactV := winH > 0 && winH < 720
	mobileMode := s.PeekMobileLayout()
	if s.CalendarMode < 0 || s.CalendarMode > 2 {
		s.CalendarMode = 0
	}

	if mobileMode {
		sc := ui.ScrollView().Key("cal-mobile-scroll").Style(style.Width(style.Fill), style.Height(style.Fill)).
			TrackScroll(s.MobileContentScrollState()).
			ScrollbarInsets(style.Pad(s.MobileTopReserve(), 0, s.MobileBottomReserve(), 0)).Children(func() {
			s.calendarHomeBody(tok, cursor, today, todayYMD, selDateYMD, compactV, mobileMode, allExps, byDate, evByDate)
		})
		s.HandleMobilePullRefresh(sc)
		return
	}
	s.calendarHomeBody(tok, cursor, today, todayYMD, selDateYMD, compactV, mobileMode, allExps, byDate, evByDate)
}

func (s *Shell) selectCalendarDate(ymd string) {
	if s.SelectedDate != ymd {
		s.SelectedDate = ymd
	}
	s.SyncNousContext()
}

func (s *Shell) cancelActiveCalendarDrags() bool {
	cancelled := false
	if s.weekUntimedDrag.active {
		s.weekUntimedDrag = weekUntimedDragState{}
		cancelled = true
		if s.weekAxisRepaint != nil {
			s.weekAxisRepaint()
		}
	}
	if s.dayUntimedDrag.active {
		s.dayUntimedDrag = dayUntimedDragState{}
		cancelled = true
		if s.dayAxisRepaint != nil {
			s.dayAxisRepaint()
		}
	}
	if s.dayDrag.active {
		s.dayDrag = dayStepDragState{}
		cancelled = true
		if s.dayAxisRepaint != nil {
			s.dayAxisRepaint()
		}
		if ex := s.calExtra(); ex != nil && ex.dayGutterRepaint != nil {
			ex.dayGutterRepaint()
		}
	}
	if s.rightCalDrag.active {
		s.rightCalDrag = rightCalResizeDrag{}
		cancelled = true
	}
	if ex, ok := calendarExtraStates.get(s); ok && ex != nil {
		if ex.weekTimedDrag.active {
			ex.weekTimedDrag = weekTimedDragState{}
			cancelled = true
			if s.weekAxisRepaint != nil {
				s.weekAxisRepaint()
			}
		}
		if ex.blankRangeDrag.active {
			surf := ex.blankRangeDrag.surface
			ex.blankRangeDrag = blankRangeDragState{}
			cancelled = true
			if surf == "day" && s.dayAxisRepaint != nil {
				s.dayAxisRepaint()
				if ex.dayGutterRepaint != nil {
					ex.dayGutterRepaint()
				}
			} else if s.weekAxisRepaint != nil {
				s.weekAxisRepaint()
			}
		}
		if ex.slotPopover.open {
			ex.slotPopover.open = false
			cancelled = true
			if s.pool != nil {
				s.pool.Bool("cal-slot-popover-open", &ex.slotPopover.open).Set(false)
			}
		}
	}
	if cancelled {
		s.Invalidate()
	}
	return cancelled
}

func countScheduledCalendarExperiments(allExps []ExperimentItem) int {
	seen := make(map[string]bool, len(allExps))
	for _, exp := range allExps {
		if exp.IsDerivedStep {
			continue
		}
		hasDate := strings.TrimSpace(exp.Date) != "" || exp.Stage == StageInProgress
		if !hasDate {
			for _, st := range exp.DaySteps {
				if strings.TrimSpace(st.DateYMD) != "" {
					hasDate = true
					break
				}
			}
		}
		if !hasDate {
			continue
		}
		fk := firstNonEmptyStr(exp.FilePath, exp.DesignID, exp.ID)
		if fk == "" {
			fk = exp.Title
		}
		seen[fk] = true
	}
	return len(seen)
}

// calendarDensityToolbarScale returns a >= 1.0 multiplier reflecting spacing density
// (e.g. comfortable density widens gaps, paddings, and controls).
func calendarDensityToolbarScale(tok theme.Tokens) float32 {
	if tok.Spacing16 > 0 {
		scale := float32(tok.Spacing16) / 16.0
		if scale > 1.0 {
			return scale
		}
	}
	return 1.0
}

// calendarToolbarNarrowBreakpoint returns the minimum inner toolbar width (DIPs)
// required to keep the 3-column desktop calendar toolbar on a single row without
// overlapping [月 | 周 | 日], < 今天 >, + 新建实验, or ⋯.
func calendarToolbarNarrowBreakpoint(mode int, tok theme.Tokens) float32 {
	scale := calendarDensityToolbarScale(tok)
	switch mode {
	case 1: // Week view adds the "MM/DD - MM/DD" range label on the left
		return 820 * scale
	case 2: // Day view shows full "YYYY 年 M 月 D 日 · 周X" heading on the left
		return 830 * scale
	default: // Month view
		return 720 * scale
	}
}

// isCalendarToolbarNarrow reports whether availW (inner toolbar width in DIPs)
// should switch to the calm 2-row toolbar layout.
func isCalendarToolbarNarrow(availW float32, mode int, tok theme.Tokens) bool {
	return availW > 0 && availW < calendarToolbarNarrowBreakpoint(mode, tok)
}

// estimateCalendarPaneWidth estimates the inner desktop calendar content width from
// window width and live sidebar/drawer width signals (used on frame 0 before col.Size() settles).
func (s *Shell) estimateCalendarPaneWidth(tok theme.Tokens, winW, padH float32) float32 {
	if winW <= 0 {
		return 0
	}
	paneW := winW
	if s.leftSidebarW != nil {
		// Subtract desktop left ribbon + right tool rail only when rendered inside SplitView chrome.
		paneW -= 84
		if s.LeftExpanded() {
			leftW := float32(244)
			if s.leftSidebarW != nil {
				if w := s.leftSidebarW.Peek(); w > 0 {
					leftW = w
				}
			} else if winW < 1100 {
				leftW = 220
			}
			paneW -= leftW
		}
		if s.RightOpen {
			rightW := s.desktopRightDrawerWidth(tok, winW)
			if s.RightTab == 3 && s.rightNousW != nil {
				if w := s.rightNousW.Peek(); w > 0 {
					rightW = w
				}
			} else if s.RightTab != 3 && s.rightDrawerW != nil {
				if w := s.rightDrawerW.Peek(); w > 0 {
					rightW = w
				}
			}
			paneW -= rightW
		}
	}
	paneW -= padH * 2
	if paneW < 0 {
		return 0
	}
	return paneW
}

func (s *Shell) calendarHomeBody(

	tok theme.Tokens,
	cursor time.Time,
	today time.Time,
	todayYMD string,
	selDateYMD string,
	compactV bool,
	mobileMode bool,
	allExps []ExperimentItem,
	byDate map[string][]ExperimentItem,
	evByDate map[string][]schedule.Event,
) {
	// Esc cancels any active Week/Day untimed drag or step move/duration resize drag.
	ui.Shortcut(0, ui.KeyEscape, func() {
		s.cancelActiveCalendarDrags()
	})
	// UI-15: Generous desktop breathing margins so the calendar grid sits comfortably in the canvas.
	padTop := float32(tok.Spacing24)
	padH := float32(tok.Spacing32)
	padB := float32(tok.Spacing24)
	if compactV {
		padTop = float32(tok.Spacing12)
		padH = float32(tok.Spacing24)
		padB = float32(tok.Spacing12)
	}
	if mobileMode {
		padTop = s.MobileTopReserve() + float32(tok.Spacing4)
		padH = float32(tok.Spacing8)
		padB = max(float32(tok.Spacing48)*2+float32(tok.Spacing16), s.MobileBottomReserve()+float32(tok.Spacing48))
	}
	col := ui.Column().Style(style.Width(style.Fill), style.Padding(padTop, padH, padB, padH), style.Gap(float32(tok.Spacing16)))
	if !mobileMode {
		col.Style(style.Height(style.Fill))
	}
	col.OnShortcut(0, ui.KeyEscape, func() {
		s.cancelActiveCalendarDrags()
	})
	col.Children(func() {
		if mobileMode {
			s.renderMobileCalendarToolbar(tok, &cursor, today, todayYMD, &selDateYMD)
		} else {
			// 1. Balanced 3-Column Calendar Toolbar (GEO-01):
			// Measure live container width via col.Size() + live sidebar width signals and scale
			// narrow breakpoints by UI density so [月 | 周 | 日], < 今天 >, + 新建实验, and ⋯
			// never collide or clip at 1024x720@1.5x or 1440x900 with expanded sidebars.
			modeSig := s.intSignal("cal-mode-desktop", s.CalendarMode, nil)

			renderLeftNav := func(allowTitleShrink bool) {
				titleRowAttrs := []style.Attr{style.Align(style.Baseline), style.Gap(float32(tok.Spacing8))}
				titleTextAttrs := []style.Attr{
					style.FontSize(float32(tok.TextPage)),
					style.FontWeight(style.Semibold),
					style.TextColor(tok.Text),
					style.FontFeatures("tnum"),
					style.SingleLine(true),
				}
				if allowTitleShrink {
					titleRowAttrs = append(titleRowAttrs, style.Shrink(1), style.MinWidth(0))
					titleTextAttrs = append(titleTextAttrs, style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
				} else {
					titleRowAttrs = append(titleRowAttrs, style.NoShrink(true))
					titleTextAttrs = append(titleTextAttrs, style.NoShrink(true))
				}
				ui.Row().Style(titleRowAttrs...).Children(func() {
					if s.CalendarMode == 2 {
						dayHeading := fmt.Sprintf("%d 年 %d 月 %d 日 · 周%s", cursor.Year(), cursor.Month(), cursor.Day(), weekdayCNShort(cursor.Weekday()))
						ui.Text(dayHeading).Style(titleTextAttrs...)
					} else {
						ui.Text(cursor.Format("2006 年 01 月")).Style(titleTextAttrs...)
						if s.CalendarMode == 1 {
							wStart := cursor.AddDate(0, 0, -weekdayMondayIndex(cursor.Weekday()))
							wEnd := wStart.AddDate(0, 0, 6)
							rangeLbl := formatCalendarWeekRange(wStart, wEnd)
							ui.Text(rangeLbl).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
						}
					}
				})

				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)), style.NoShrink(true)).Children(func() {
					components.IconButton(lucide.ChevronLeft(), "上一时段", components.ButtonGhost).OnClick(func() {
						s.calAnimDir = -1
						s.DayPopoverOpen = false
						switch s.CalendarMode {
						case 0:
							cursor = shiftMonthStart(cursor, -1)
						case 2:
							cursor = cursor.AddDate(0, 0, -1)
							s.selectCalendarDate(cursor.Format("2006-01-02"))
						default:
							cursor = cursor.AddDate(0, 0, -7)
						}
						s.CalendarCursor = cursor.Format("2006-01-02")
						s.Invalidate()
					})
					components.Button("今天", components.ButtonOutline).Style(style.NoShrink(true)).OnClick(func() {
						s.calAnimDir = 0
						s.selectCalendarDate(todayYMD)
						s.CalendarCursor = todayYMD
						s.DayPopoverOpen = false
						selDateYMD = todayYMD
						cursor = today
						s.Invalidate()
					})
					components.IconButton(lucide.ChevronRight(), "下一时段", components.ButtonGhost).OnClick(func() {
						s.calAnimDir = 1
						s.DayPopoverOpen = false
						switch s.CalendarMode {
						case 0:
							cursor = shiftMonthStart(cursor, 1)
						case 2:
							cursor = cursor.AddDate(0, 0, 1)
							s.selectCalendarDate(cursor.Format("2006-01-02"))
						default:
							cursor = cursor.AddDate(0, 0, 7)
						}
						s.CalendarCursor = cursor.Format("2006-01-02")
						s.Invalidate()
					})
				})
			}

			renderModeSwitch := func() {
				shellSharedPill(tok, modeSig, []craft.SharedPillOption[int]{
					{Value: 0, Label: "月"},
					{Value: 1, Label: "周"},
					{Value: 2, Label: "日"},
				}, craft.SharedPillOptions{
					MatchKey: "cal-view-lens",
					Compact:  true,
					Label:    "日历视图",
				}, func(v int) {
					if v != s.CalendarMode {
						s.DayPopoverOpen = false
						s.CalendarMode = v
						if v == 2 && selDateYMD != "" {
							s.CalendarCursor = selDateYMD
							s.selectCalendarDate(selDateYMD)
						}
						s.Invalidate()
					}
				})
			}

			renderRightActions := func(searchGrow bool) {
				qSig := s.signalPool().String("cal-query", &s.Query)
				tb := components.TextBox(qSig, components.TextBoxOptions{Placeholder: "搜索实验…"}).OnChange(func() {
					s.Query = qSig.Peek()
					s.Invalidate()
				})
				if searchGrow {
					tb.Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*2))
				} else {
					tb.Style(style.Width(float32(tok.Spacing48)*3), style.Shrink(1), style.MinWidth(float32(tok.Spacing48)*2))
				}
				if s.OnCreateForDate != nil || s.OnCreate != nil {
					components.Button("+ 新建实验", components.ButtonPrimary).Style(style.NoShrink(true)).OnClick(func() {
						s.triggerCreateForDate(selDateYMD)
						s.Invalidate()
					})
				}
				if s.OnOpenTemplatePicker != nil || s.OnImport != nil || s.OnCreateReagentForDate != nil || s.OnCreateAnimalForDate != nil {
					moreBtn := components.IconButton(lucide.Ellipsis(), "更多创建方式", components.ButtonGhost)
					moreBtn.Style(style.NoShrink(true))
					s.shellMenuButton(moreBtn, func(m *shellMenu) {
						if s.OnOpenTemplatePicker != nil {
							m.Item("从模板创建实验…").OnClick(func() {
								s.OnOpenTemplatePicker(selDateYMD)
							})
						}
						if s.OnCreateReagentForDate != nil {
							m.Item("登记试剂购入…").OnClick(func() {
								s.OnCreateReagentForDate(selDateYMD)
							})
						}
						if s.OnCreateAnimalForDate != nil {
							m.Item("登记动物入栏 / 收样…").OnClick(func() {
								s.OnCreateAnimalForDate(selDateYMD)
							})
						}
						if s.OnImport != nil {
							m.Item("导入实验文件…").OnClick(func() {
								s.OnImport()
							})
						}
					})
				}
			}

			isNarrowToolbar := func() bool {
				// Subscribe to live sidebar signals so dragging splitters re-evaluates immediately.
				if s.LeftExpanded() && s.leftSidebarW != nil {
					_ = s.leftSidebarW.Get()
				}
				if s.RightOpen {
					if s.RightTab == 3 && s.rightNousW != nil {
						_ = s.rightNousW.Get()
					} else if s.rightDrawerW != nil {
						_ = s.rightDrawerW.Get()
					}
				}
				availW := col.Size().Get().Width
				if availW > 0 {
					availW -= padH * 2
				} else {
					availW = s.estimateCalendarPaneWidth(tok, ui.Current().Size().Get().Width, padH)
				}
				return isCalendarToolbarNarrow(availW, s.CalendarMode, tok)
			}

			ui.DynamicOn(isNarrowToolbar, func(narrowToolbar bool) {
				if narrowToolbar {
					ui.Column().Key("cal-toolbar-narrow").Style(style.Width(style.Fill), style.NoShrink(true), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
								renderLeftNav(true)
							})
							ui.Row().Style(style.NoShrink(true), style.Align(style.Center)).Children(renderModeSwitch)
						})
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							renderRightActions(true)
						})
					})
				} else {
					leftGrow := float32(1)
					if s.CalendarMode == 2 {
						leftGrow = 1.45
					}
					ui.Row().Key("cal-toolbar-wide").Style(style.Width(style.Fill), style.NoShrink(true), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
						ui.Row().Style(style.Grow(leftGrow), style.MinWidth(0), style.Overflow(style.Clip), style.Justify(style.Start), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							renderLeftNav(false)
						})
						ui.Row().Style(style.NoShrink(true), style.Align(style.Center)).Children(renderModeSwitch)
						ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Overflow(style.Clip), style.Justify(style.End), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							renderRightActions(false)
						})
					})
				}
			})
		}

		// 3-Domain Schedule Layer Bar: Experiment × Reagent × Harvest Cryo × Vivarium
		scheduledExpCnt := countScheduledCalendarExperiments(allExps)
		reagentEvCnt, harvestEvCnt, animalEvCnt := 0, 0, 0
		for _, ev := range filterCalendarDisplayEvents(s.CalendarEvents) {
			switch ev.Domain {
			case schedule.DomainReagent:
				if isHarvestCryoEvent(ev) {
					harvestEvCnt++
				} else {
					reagentEvCnt++
				}
			case schedule.DomainVivarium:
				animalEvCnt++
			}
		}
		if reagentEvCnt > 0 || harvestEvCnt > 0 || animalEvCnt > 0 || !s.CalendarDomainFilter.ShowExperiment {
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("图层：").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted), style.SingleLine(true))
				allOn := s.CalendarDomainFilter.ShowExperiment && s.CalendarDomainFilter.ShowReagent && s.CalendarDomainFilter.ShowVivarium
				allVar := components.ButtonGhost
				if allOn {
					allVar = components.ButtonSecondary
				}
				components.Button("全部", allVar).OnClick(func() {
					s.CalendarDomainFilter = schedule.DefaultFilter()
					s.Invalidate()
				})
				if scheduledExpCnt > 0 || !s.CalendarDomainFilter.ShowExperiment {
					expVar := components.ButtonGhost
					if s.CalendarDomainFilter.ShowExperiment {
						expVar = components.ButtonSecondary
					}
					components.Button(fmt.Sprintf("实验 (%d)", scheduledExpCnt), expVar).Style(style.FontFeatures("tnum")).OnClick(func() {
						s.CalendarDomainFilter.ShowExperiment = !s.CalendarDomainFilter.ShowExperiment
						s.Invalidate()
					})
				}
				if reagentEvCnt > 0 {
					rgVar := components.ButtonGhost
					if s.CalendarDomainFilter.ShowReagent {
						rgVar = components.ButtonSecondary
					}
					components.Button(fmt.Sprintf("试剂 (%d)", reagentEvCnt), rgVar).Style(style.FontFeatures("tnum")).OnClick(func() {
						s.CalendarDomainFilter.ShowReagent = !s.CalendarDomainFilter.ShowReagent
						s.Invalidate()
					})
				}
				if harvestEvCnt > 0 {
					hvVar := components.ButtonGhost
					if s.CalendarDomainFilter.ShowReagent {
						hvVar = components.ButtonSecondary
					}
					components.Button(fmt.Sprintf("取材冻存 (%d)", harvestEvCnt), hvVar).Style(style.FontFeatures("tnum")).OnClick(func() {
						s.CalendarDomainFilter.ShowReagent = !s.CalendarDomainFilter.ShowReagent
						s.Invalidate()
					})
				}
				if animalEvCnt > 0 {
					anVar := components.ButtonGhost
					if s.CalendarDomainFilter.ShowVivarium {
						anVar = components.ButtonSecondary
					}
					components.Button(fmt.Sprintf("动物房 (%d)", animalEvCnt), anVar).Style(style.FontFeatures("tnum")).OnClick(func() {
						s.CalendarDomainFilter.ShowVivarium = !s.CalendarDomainFilter.ShowVivarium
						s.Invalidate()
					})
				}
			})
		}

		// 1b. 4-Section Today Agenda Strip (Today Actions / Overdue / Waiting / Unscheduled)
		s.renderTodayAgendaStrip(tok)

		// 2. 3-Zoom Scientific Calendar Surface (Month / Week / Day Parallel Swimlanes)
		if s.CalendarMode == 0 {
			s.renderAppleMonthGrid(tok, cursor, todayYMD, selDateYMD, compactV, allExps, byDate, evByDate)
			if mobileMode {
				s.renderMobileDayAgenda(tok, selDateYMD, byDate[selDateYMD], evByDate[selDateYMD])
			}
		} else if s.CalendarMode == 2 {
			s.renderDaySwimlanesView(tok, cursor, todayYMD, allExps, evByDate)
		} else if mobileMode {
			s.renderMobileAgendaView(tok, cursor, today, todayYMD, selDateYMD, byDate, evByDate)
		} else {
			s.renderAppleWeekTimeGrid(tok, cursor, todayYMD, selDateYMD, byDate, evByDate)
		}
		if s.rescheduleOpen {
			s.renderRescheduleDialog(tok)
		}
	})
}

func (s *Shell) renderMobileCalendarToolbar(tok theme.Tokens, cursor *time.Time, today time.Time, todayYMD string, selDateYMD *string) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			titleLbl := cursor.Format("2006 年 01 月")
			if s.CalendarMode == 2 {
				titleLbl = fmt.Sprintf("%d 年 %d 月 %d 日 · 周%s", cursor.Year(), cursor.Month(), cursor.Day(), weekdayCNShort(cursor.Weekday()))
			}
			ui.Text(titleLbl).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true), style.Grow(1), style.MinWidth(0))

			ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)), style.NoShrink(true)).Children(func() {
				components.IconButton(lucide.ChevronLeft(), "上一时段", components.ButtonGhost).OnClick(func() {
					s.calAnimDir = -1
					s.DayPopoverOpen = false
					switch s.CalendarMode {
					case 0:
						*cursor = shiftMonthStart(*cursor, -1)
					case 2:
						*cursor = cursor.AddDate(0, 0, -1)
						*selDateYMD = cursor.Format("2006-01-02")
						s.selectCalendarDate(*selDateYMD)
					default:
						*cursor = cursor.AddDate(0, 0, -7)
					}
					s.CalendarCursor = cursor.Format("2006-01-02")
					s.Invalidate()
				})
				components.Button("今天", components.ButtonOutline).OnClick(func() {
					s.calAnimDir = 0
					s.selectCalendarDate(todayYMD)
					s.CalendarCursor = todayYMD
					s.DayPopoverOpen = false
					*selDateYMD = todayYMD
					*cursor = today
					s.Invalidate()
				})
				components.IconButton(lucide.ChevronRight(), "下一时段", components.ButtonGhost).OnClick(func() {
					s.calAnimDir = 1
					s.DayPopoverOpen = false
					switch s.CalendarMode {
					case 0:
						*cursor = shiftMonthStart(*cursor, 1)
					case 2:
						*cursor = cursor.AddDate(0, 0, 1)
						*selDateYMD = cursor.Format("2006-01-02")
						s.selectCalendarDate(*selDateYMD)
					default:
						*cursor = cursor.AddDate(0, 0, 7)
					}
					s.CalendarCursor = cursor.Format("2006-01-02")
					s.Invalidate()
				})
			})
		})

		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			modeSig := s.intSignal("cal-mode-mobile", s.CalendarMode, nil)
			shellSharedPill(tok, modeSig, []craft.SharedPillOption[int]{
				{Value: 0, Label: "月"},
				{Value: 1, Label: "日程"},
				{Value: 2, Label: "日"},
			}, craft.SharedPillOptions{
				MatchKey: "cal-mode-mobile-pill",
				Compact:  true,
				Label:    "日历视图",
			}, func(v int) {
				if v != s.CalendarMode {
					s.DayPopoverOpen = false
					s.CalendarMode = v
					if v == 2 && *selDateYMD != "" {
						s.CalendarCursor = *selDateYMD
						s.selectCalendarDate(*selDateYMD)
					}
					s.Invalidate()
				}
			})
			ui.Spacer()
			if s.OnCreateForDate != nil || s.OnCreate != nil {
				components.Button("+ 新建", components.ButtonPrimary).OnClick(func() {
					s.triggerCreateForDate(*selDateYMD)
					s.Invalidate()
				})
			}
			if s.OnOpenTemplatePicker != nil || s.OnImport != nil || s.OnCreateReagentForDate != nil || s.OnCreateAnimalForDate != nil {
				moreBtn := components.IconButton(lucide.Ellipsis(), "更多创建方式", components.ButtonGhost)
				s.shellMenuButton(moreBtn, func(m *shellMenu) {
					if s.OnOpenTemplatePicker != nil {
						m.Item("从模板创建实验…").OnClick(func() {
							s.OnOpenTemplatePicker(*selDateYMD)
						})
					}
					if s.OnCreateReagentForDate != nil {
						m.Item("登记试剂购入…").OnClick(func() {
							s.OnCreateReagentForDate(*selDateYMD)
						})
					}
					if s.OnCreateAnimalForDate != nil {
						m.Item("登记动物入栏 / 收样…").OnClick(func() {
							s.OnCreateAnimalForDate(*selDateYMD)
						})
					}
					if s.OnImport != nil {
						m.Item("导入实验文件…").OnClick(func() {
							s.OnImport()
						})
					}
				})
			}
		})
	})
}

func (s *Shell) renderMobileAgendaView(

	tok theme.Tokens,
	cursor time.Time,
	today time.Time,
	todayYMD string,
	selDateYMD string,
	byDate map[string][]ExperimentItem,
	evByDate map[string][]schedule.Event,
) {
	extra := s.mobileExtra()
	if !extra.calAgendaInited {
		extra.calAgendaInited = true
		extra.calAgenda3Day = true
	}
	if !extra.calStripInited || extra.calStripPage == nil {
		extra.calStripInited = true
		extra.calStripPage = ui.NewSignal(1)
	}

	selDate, err := time.ParseInLocation("2006-01-02", selDateYMD, time.Local)
	if err != nil {
		selDate = cursor
		selDateYMD = selDate.Format("2006-01-02")
	}

	ui.Watch(extra.calStripPage.Get, func(p, _ int) {
		if p != 1 {
			delta := (p - 1) * 7
			nextCursor := cursor.AddDate(0, 0, delta)
			nextSel := selDate.AddDate(0, 0, delta)
			s.CalendarCursor = nextCursor.Format("2006-01-02")
			s.selectCalendarDate(nextSel.Format("2006-01-02"))
			extra.calStripPage.Set(1)
			mygo.Haptics.Selection()
			s.Invalidate()
		}
	})

	// 1. Swipeable Horizontal 7-Day Date Strip (Page 0 = prev week, Page 1 = current week, Page 2 = next week)
	stripH := float32(tok.Spacing48) + float32(tok.Spacing16)
	stripBox := ui.Box().Key("mb-cal-strip-wrap").Style(style.Width(style.Fill), style.Height(stripH), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.Overflow(style.Clip))
	if tok.Dark {
		theme.ApplyTopLitBorder(stripBox, tok, 1)
	}
	stripBox.Children(func() {
		mobile.PageView(extra.calStripPage, 3, func(pageIdx int) {
			weekShift := (pageIdx - 1) * 7
			anchor := cursor.AddDate(0, 0, weekShift)
			wStart := anchor.AddDate(0, 0, -weekdayMondayIndex(anchor.Weekday()))
			ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Padding(float32(tok.Spacing4)), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
				for i := 0; i < 7; i++ {
					day := wStart.AddDate(0, 0, i)
					ymd := day.Format("2006-01-02")
					isToday := ymd == todayYMD
					isSel := ymd == selDateYMD
					hasItems := len(byDate[ymd])+len(evByDate[ymd]) > 0

					bg := style.Transparent
					borderW := float32(0)
					borderCol := style.Transparent
					numCol := tok.Text
					wdCol := tok.TextMuted
					todayOnFg := tok.AccentText
					if tok.Dark {
						todayOnFg = tok.Text
					}
					if isToday && isSel {
						bg = tok.Danger
						numCol = todayOnFg
						wdCol = todayOnFg.Alpha(0.88)
					} else if isSel {
						bg = tok.AccentSoftBg
						borderW = 1
						borderCol = tok.Accent
						numCol = tok.Accent
						wdCol = tok.Accent
					} else if isToday {
						numCol = tok.Danger
						wdCol = tok.Danger
					}

					cell := ui.ButtonBase().Key("mb-strip-day-"+ymd).Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill), style.Radius(float32(tok.ControlRadius)), style.Background(bg), style.BorderWidth(borderW), style.BorderColor(borderCol), style.Align(style.Center), style.Justify(style.Center)).Label("日期 " + ymd)
					theme.ApplyTactilePress(cell)
					cell.Children(func() {
						ui.Column().Style(style.Align(style.Center), style.Justify(style.Center), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
							ui.Text("周"+weekdayCNShort(day.Weekday())).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(wdCol), style.SingleLine(true))
							ui.Text(fmt.Sprintf("%d", day.Day())).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(numCol), style.FontFeatures("tnum"), style.SingleLine(true))
							dotCol := style.Transparent
							if hasItems {
								dotCol = tok.Accent
								if isToday && isSel {
									dotCol = todayOnFg
								}
							}
							ui.Box().Style(style.Width(float32(tok.Spacing4)), style.Height(float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(dotCol))
						})
					})
					cell.OnClick(func() {
						mygo.Haptics.Selection()
						s.selectCalendarDate(ymd)
						s.CalendarCursor = ymd
						s.Invalidate()
					})
				}
			})
		}).Style(style.Width(style.Fill), style.Height(style.Fill))
	})

	// 2. 3-Day / Single-Day Mode Toggle & Range Header
	spanDays := 1
	rangeText := fmt.Sprintf("%d月%d日 · 周%s", selDate.Month(), selDate.Day(), weekdayCNShort(selDate.Weekday()))
	if extra.calAgenda3Day {
		spanDays = 3
		endD := selDate.AddDate(0, 0, 2)
		rangeText = fmt.Sprintf("%d月%d日 – %d月%d日 · 3日日程", selDate.Month(), selDate.Day(), endD.Month(), endD.Day())
	}
	agendaTab := 0
	if !extra.calAgenda3Day {
		agendaTab = 1
	}
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Text(rangeText).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
		agSig := s.intSignal("cal-agenda-span", agendaTab, nil)
		shellSharedPill(tok, agSig, []craft.SharedPillOption[int]{
			{Value: 0, Label: "3日"},
			{Value: 1, Label: "单日"},
		}, craft.SharedPillOptions{
			MatchKey: "cal-agenda-span-pill",
			Compact:  true,
			Label:    "日程跨度",
		}, func(v int) {
			if (v == 0) != extra.calAgenda3Day {
				extra.calAgenda3Day = (v == 0)
				mygo.Haptics.Selection()
				s.Invalidate()
			}
		})
	})

	// 3. 3-Day / Day Agenda Flow Cards (1 Surface group per day with HairlineDividers, zero box-in-box)
	ui.Column().Key("mb-agenda-cards").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing12))).Children(func() {
		for i := 0; i < spanDays; i++ {
			day := selDate.AddDate(0, 0, i)
			ymd := day.Format("2006-01-02")
			isToday := ymd == todayYMD
			dayExps := append([]ExperimentItem(nil), byDate[ymd]...)
			sort.SliceStable(dayExps, func(a, b int) bool {
				return dayExps[a].StartHour < dayExps[b].StartHour
			})
			dayEvs := evByDate[ymd]
			totalCnt := len(dayExps) + len(dayEvs)

			dayCard := ui.Column().Key("mb-ag-day-"+ymd).Style(
				style.Width(style.Fill),
				style.Radius(float32(tok.PanelRadius)),
				style.Background(tok.Surface),
				style.Shadow(style.BoxShadow{Y: 1, Blur: 3, Color: tok.ShadowAmbient}),
				style.Overflow(style.Clip),
			)
			if tok.Dark {
				theme.ApplyTopLitBorder(dayCard, tok, 1)
			}
			dayCard.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16), float32(tok.Spacing8), float32(tok.Spacing16)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					dayLbl := fmt.Sprintf("%d月%d日 · 周%s", day.Month(), day.Day(), weekdayCNShort(day.Weekday()))
					ui.Text(dayLbl).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
					if isToday {
						kit.Badge("今天", components.BadgeDanger)
					}
					if totalCnt > 0 {
						kit.Badge(fmt.Sprintf("%d 项", totalCnt), components.BadgeNeutral)
					}
					ui.Spacer()
					components.Button("+ 安排", components.ButtonGhost).Style(style.NoShrink(true)).OnClick(func() {
						s.selectCalendarDate(ymd)
						s.triggerCreateForDate(ymd)
						s.Invalidate()
					})
				})

				if totalCnt == 0 {
					ui.Text("暂无排期事项").Style(style.Padding(0, float32(tok.Spacing16), float32(tok.Spacing12), float32(tok.Spacing16)), style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					return
				}

				dayOverlaps := overlappingTimedIDsForExperiments(dayExps)
				for idx, exp := range dayExps {
					if idx > 0 {
						ui.Row().Style(style.Width(style.Fill), style.Padding(0, 0, 0, float32(tok.Spacing16))).Children(func() {
							ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
						})
					} else {
						ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
					}
					s.renderMobileAgendaExperimentCard(tok, exp, dayOverlaps[exp.ID])
				}
				s.renderMobileFoldedDomainEvents(tok, ymd, dayEvs, len(dayExps) > 0)
			})
		}
	})
}

func (s *Shell) renderMobileFoldedDomainEvents(tok theme.Tokens, ymd string, dayEvs []schedule.Event, hasLeading bool) {
	if len(dayEvs) == 0 {
		return
	}
	extra := s.mobileExtra()
	if extra.calAgendaExpanded == nil {
		extra.calAgendaExpanded = map[string]bool{}
	}
	var vivEvs, harvEvs, reagEvs, otherEvs []schedule.Event
	for _, ev := range dayEvs {
		switch ev.Domain {
		case schedule.DomainVivarium:
			vivEvs = append(vivEvs, ev)
		case schedule.DomainReagent:
			if isHarvestCryoEvent(ev) {
				harvEvs = append(harvEvs, ev)
			} else {
				reagEvs = append(reagEvs, ev)
			}
		default:
			otherEvs = append(otherEvs, ev)
		}
	}

	type foldGroup struct {
		key   string
		label string
		icon  *ui.SVG
		evs   []schedule.Event
	}
	groups := []foldGroup{
		{key: "viv", label: "动物房", icon: lucide.PawPrint(), evs: vivEvs},
		{key: "harv", label: "取材冻存", icon: lucide.Snowflake(), evs: harvEvs},
		{key: "reag", label: "试剂", icon: lucide.Package(), evs: reagEvs},
	}

	rowIdx := 0
	emitDivider := func() {
		if hasLeading || rowIdx > 0 {
			ui.Row().Style(style.Width(style.Fill), style.Padding(0, 0, 0, float32(tok.Spacing16))).Children(func() {
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
			})
		} else {
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
		}
		rowIdx++
	}

	for _, grp := range groups {
		if len(grp.evs) == 0 {
			continue
		}
		if len(grp.evs) == 1 {
			emitDivider()
			ui.Box().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8))).Children(func() {
				s.renderAgendaDomainEventRow(tok, grp.evs[0])
			})
			continue
		}
		emitDivider()
		expKey := ymd + "|" + grp.key
		expanded := extra.calAgendaExpanded[expKey]
		sev, allDone := worstSeverityAndDone(grp.evs)
		_, bar, fg := domainEventColors(tok, schedule.Event{
			Domain:   grp.evs[0].Domain,
			Severity: sev,
			Done:     allDone,
		})
		summaryLabel := fmt.Sprintf("%s · %d 项", grp.label, len(grp.evs))
		btn := ui.ButtonBase().Key("mb-ag-fold-"+grp.key+"-"+ymd).Label(summaryLabel).
			Style(
				motion.TactileRowPress(),
				style.Width(style.Fill),
				style.MinHeight(float32(tok.Spacing48)),
				style.Padding(float32(tok.Spacing8), float32(tok.Spacing16)),
				style.Background(tok.Surface),
				style.Hover(style.Background(tok.GhostHover)),
				style.Justify(style.Start),
			).OnClick(func() {
			extra.calAgendaExpanded[expKey] = !expanded
			mygo.Haptics.Selection()
			s.Invalidate()
		})
		btn.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				kit.IconBox(tok, grp.icon, bar)
				ui.Text(summaryLabel).Style(
					style.FontSize(float32(tok.TextData)),
					style.FontWeight(style.Semibold),
					style.FontFeatures("tnum"),
					style.TextColor(fg),
					style.SingleLine(true),
					style.Grow(1),
					style.MinWidth(0),
				)
				chev := lucide.ChevronRight()
				if expanded {
					chev = lucide.ChevronDown()
				}
				ui.Icon(chev).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
			})
		})
		if expanded {
			for _, dev := range grp.evs {
				emitDivider()
				ui.Box().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8))).Children(func() {
					s.renderAgendaDomainEventRow(tok, dev)
				})
			}
		}
	}
	for _, dev := range otherEvs {
		emitDivider()
		ui.Box().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8))).Children(func() {
			s.renderAgendaDomainEventRow(tok, dev)
		})
	}
}

func (s *Shell) renderMobileAgendaExperimentCard(tok theme.Tokens, exp ExperimentItem, isOverlap bool) {
	timeText := "全天"
	if exp.StartHour > 0 {
		hr := int(exp.StartHour)
		mn := int(math.Round(float64(exp.StartHour-float32(hr)) * 60))
		if mn >= 60 {
			hr++
			mn -= 60
		}
		timeText = fmt.Sprintf("%02d:%02d", hr, mn)
	}
	rowH := float32(tok.Spacing48)
	if rowH < 48 {
		rowH = 48
	}
	cardBg := tok.Surface
	cardBorderW := float32(0)
	cardBorderCol := style.Transparent
	if isOverlap {
		cardBg = tok.Warning.Alpha(0.14)
		cardBorderW = 1
		cardBorderCol = tok.Warning.Alpha(0.45)
	}
	row := ui.ButtonBase().Key("mb-ag-card-"+exp.ID).Style(
		motion.TactileRowPress(),
		style.Width(style.Fill),
		style.MinHeight(rowH),
		style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)),
		style.Background(cardBg),
		style.BorderWidth(cardBorderW),
		style.BorderColor(cardBorderCol),
		style.Hover(style.Background(tok.GhostHover)),
		style.Pressed(style.Background(tok.GhostActive)),
		style.Justify(style.Start),
	).Label(exp.Title)
	row.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			geo.StatusGlyph(tok.Tokens, stageStatusGlyph(exp.Stage), geo.WithStatusSize(13), geo.WithStatusLabel(StageLabel(exp.Stage)))
			ui.Text(timeText).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.NoShrink(true))
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text(exp.Title).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
					kit.Badge(StageLabel(exp.Stage), stageTone(exp.Stage))
				})
				sub := exp.Folder
				if sub == "" {
					sub = exp.Summary
				}
				if exp.DurationMin > 0 {
					dur := formatMinutesCompact(exp.DurationMin)
					if sub != "" {
						sub += " · " + dur
					} else {
						sub = dur
					}
				}
				if sub != "" {
					ui.Text(sub).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
				}
			})
			ui.Icon(lucide.ChevronRight()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.TextMuted))
		})
	})
	row.OnClick(func() {
		s.openExperiment(exp)
		s.Invalidate()
	})
	if exp.FilePath != "" {
		kit.ContextMenu(row, tok, func(m *kit.Menu) {
			m.Item("打开实验").OnClick(func() {
				s.openExperiment(exp)
				s.Invalidate()
			})
			if s.OnRescheduleExperiment != nil && exp.Stage != StageCompleted && s.primaryExperimentDate(exp.FilePath, exp.Date) != "" {
				m.Item("级联顺延 +1 天").OnClick(func() {
					s.cascadeExperimentByDays(exp, 1)
				})
				m.Item("级联提前 -1 天").OnClick(func() {
					s.cascadeExperimentByDays(exp, -1)
				})
			}
			if s.OnVaultDuplicate != nil {
				m.Item("创建副本到今天").OnClick(func() {
					s.OnVaultDuplicate(exp.FilePath, s.resolvedToday().Format("2006-01-02"))
					s.Invalidate()
				})
			}
			if s.OnSetExperimentDate != nil {
				m.Item("清除排期日期").OnClick(func() {
					s.OnSetExperimentDate(exp.FilePath, "")
					s.Invalidate()
				})
			}
			if s.OnVaultDelete != nil {
				m.Item("移入回收站").OnClick(func() {
					s.OnVaultDelete(exp.FilePath)
					s.Invalidate()
				})
			}
		})
	}
}

func (s *Shell) renderMobileDayAgenda(tok theme.Tokens, ymd string, dayExps []ExperimentItem, dayDomainEvs []schedule.Event) {
	dayHeading := ymd
	if parsed, err := time.ParseInLocation("2006-01-02", ymd, time.Local); err == nil {
		dayHeading = fmt.Sprintf("%d月%d日 · 周%s", parsed.Month(), parsed.Day(), weekdayCNShort(parsed.Weekday()))
	}
	ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), 0), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text(dayHeading).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
			components.Button("+ 当日实验", components.ButtonGhost).OnClick(func() {
				s.triggerCreateForDate(ymd)
				s.Invalidate()
			})
		})
		if len(dayExps) == 0 && len(dayDomainEvs) == 0 {
			ui.Text("当天暂无排期实验，点击右上角「+ 新建」安排实验。").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			return
		}
		dayOverlaps := overlappingTimedIDsForExperiments(dayExps)
		for _, exp := range dayExps {
			s.renderMobileAgendaExperimentCard(tok, exp, dayOverlaps[exp.ID])
		}
		s.renderMobileFoldedDomainEvents(tok, ymd, dayDomainEvs, len(dayExps) > 0)
	})
}

func monthCellMaxVisiblePills(estCellH float32, totalItems int) int {
	if totalItems <= 0 {
		return 0
	}
	// Vertical budget inside each desktop month cell (padY 8 + day header 24 + gap 2 = 34px;
	// each compact pill row ~22px + 2px gap = 24px; overflow "+N 项" row ~18px + 2px gap = 20px).
	const (
		fixedOverhead  = float32(34)
		overflowHeight = float32(20)
		pillStep       = float32(24)
		maxCap         = 3
	)
	fitAll := int((estCellH - fixedOverhead) / pillStep)
	if fitAll > maxCap {
		fitAll = maxCap
	}
	if fitAll < 1 {
		fitAll = 1
	}
	if totalItems <= fitAll {
		return totalItems
	}
	fitWithOverflow := int((estCellH - fixedOverhead - overflowHeight) / pillStep)
	if fitWithOverflow > maxCap {
		fitWithOverflow = maxCap
	}
	if fitWithOverflow < 0 {
		fitWithOverflow = 0
	}
	return fitWithOverflow
}

func shiftMonthStart(cursor time.Time, deltaMonths int) time.Time {
	return time.Date(cursor.Year(), cursor.Month(), 1, 0, 0, 0, 0, cursor.Location()).AddDate(0, deltaMonths, 0)
}

func formatCalendarWeekRange(wStart, wEnd time.Time) string {
	if wStart.Year() != wEnd.Year() {
		return fmt.Sprintf("%s – %s", wStart.Format("2006/01/02"), wEnd.Format("2006/01/02"))
	}
	return fmt.Sprintf("%s – %s", wStart.Format("01/02"), wEnd.Format("01/02"))
}

type monthSpanItem struct {
	exp        ExperimentItem
	fileKey    string
	startYMD   string
	endYMD     string
	spanDays   int
	milestones map[string]string
}

type monthSpanSeg struct {
	item            monthSpanItem
	colStart        int
	colEnd          int
	startsBeforeWk  bool
	endsAfterWk     bool
}

func buildMonthSpanItems(allExps []ExperimentItem, query string, showExp bool) ([]monthSpanItem, map[string]bool) {
	if !showExp {
		return nil, nil
	}
	q := strings.ToLower(strings.TrimSpace(query))
	derivedByFile := map[string][]ExperimentItem{}
	for _, exp := range allExps {
		if !exp.IsDerivedStep {
			continue
		}
		fk := firstNonEmptyStr(exp.FilePath, exp.DesignID, exp.ID)
		derivedByFile[fk] = append(derivedByFile[fk], exp)
	}
	var spans []monthSpanItem
	multiFiles := map[string]bool{}
	for _, exp := range allExps {
		if exp.IsDerivedStep {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(exp.Title), q) && !strings.Contains(strings.ToLower(exp.Summary), q) {
			continue
		}
		fk := firstNonEmptyStr(exp.FilePath, exp.DesignID, exp.ID)
		startYMD, endYMD, spanDays, milestones := resolveExperimentSpan(exp, derivedByFile[fk])
		if startYMD == "" || endYMD <= startYMD || spanDays <= 1 {
			continue
		}
		spans = append(spans, monthSpanItem{
			exp:        exp,
			fileKey:    fk,
			startYMD:   startYMD,
			endYMD:     endYMD,
			spanDays:   spanDays,
			milestones: milestones,
		})
		if fk != "" {
			multiFiles[fk] = true
		}
	}
	sort.SliceStable(spans, func(i, j int) bool {
		if spans[i].startYMD != spans[j].startYMD {
			return spans[i].startYMD < spans[j].startYMD
		}
		if spans[i].spanDays != spans[j].spanDays {
			return spans[i].spanDays > spans[j].spanDays
		}
		return spans[i].exp.ID < spans[j].exp.ID
	})
	return spans, multiFiles
}

func packMonthWeekSpans(week []time.Time, spans []monthSpanItem, maxTracks int) [][]monthSpanSeg {
	tracks, _ := packMonthWeekSpansWithOverflow(week, spans, maxTracks)
	return tracks
}

// packMonthWeekSpansWithOverflow packs multi-day spans into at most maxTracks horizontal
// bands and returns any overflowing spans keyed by each covered day (YYYY-MM-DD) so they
// are surfaced in day cell "+N 项" overflow badges and day popovers instead of vanishing.
func packMonthWeekSpansWithOverflow(week []time.Time, spans []monthSpanItem, maxTracks int) ([][]monthSpanSeg, map[string][]monthSpanItem) {
	if len(week) != 7 || len(spans) == 0 || maxTracks <= 0 {
		return nil, nil
	}
	wkStart := week[0].Format("2006-01-02")
	wkEnd := week[6].Format("2006-01-02")
	var segs []monthSpanSeg
	for _, sp := range spans {
		if sp.endYMD < wkStart || sp.startYMD > wkEnd {
			continue
		}
		cs := 0
		ce := 6
		for i, d := range week {
			ymd := d.Format("2006-01-02")
			if ymd == sp.startYMD {
				cs = i
			}
			if ymd == sp.endYMD {
				ce = i
			}
		}
		if sp.startYMD < wkStart {
			cs = 0
		}
		if sp.endYMD > wkEnd {
			ce = 6
		}
		if ce < cs {
			ce = cs
		}
		segs = append(segs, monthSpanSeg{
			item:           sp,
			colStart:       cs,
			colEnd:         ce,
			startsBeforeWk: sp.startYMD < wkStart,
			endsAfterWk:    sp.endYMD > wkEnd,
		})
	}
	if len(segs) == 0 {
		return nil, nil
	}
	var tracks [][]monthSpanSeg
	var overflowByDate map[string][]monthSpanItem
	for _, seg := range segs {
		placed := false
		for tIdx := range tracks {
			last := tracks[tIdx][len(tracks[tIdx])-1]
			if last.colEnd < seg.colStart {
				tracks[tIdx] = append(tracks[tIdx], seg)
				placed = true
				break
			}
		}
		if !placed && len(tracks) < maxTracks {
			tracks = append(tracks, []monthSpanSeg{seg})
			placed = true
		}
		if !placed {
			if overflowByDate == nil {
				overflowByDate = map[string][]monthSpanItem{}
			}
			for col := seg.colStart; col <= seg.colEnd; col++ {
				ymd := week[col].Format("2006-01-02")
				overflowByDate[ymd] = append(overflowByDate[ymd], seg.item)
			}
		}
	}
	return tracks, overflowByDate
}

func (s *Shell) renderAppleMonthGrid(tok theme.Tokens, cursor time.Time, todayYMD, selDateYMD string, compactV bool, allExps []ExperimentItem, byDate map[string][]ExperimentItem, evByDate map[string][]schedule.Event) {
	c := ui.Current()
	firstOfMonth := time.Date(cursor.Year(), cursor.Month(), 1, 0, 0, 0, 0, cursor.Location())
	lead := weekdayMondayIndex(firstOfMonth.Weekday())
	startDay := firstOfMonth.AddDate(0, 0, -lead)
	daysInMonth := time.Date(cursor.Year(), cursor.Month()+1, 0, 0, 0, 0, 0, cursor.Location()).Day()
	totalCells := 35
	if lead+daysInMonth > 35 {
		totalCells = 42
	}
	weeks := totalCells / 7
	var gridDays []time.Time
	for d := 0; d < totalCells; d++ {
		gridDays = append(gridDays, startDay.AddDate(0, 0, d))
	}
	multiDaySpans, multiDayFiles := buildMonthSpanItems(allExps, s.Query, s.CalendarDomainFilter.ShowExperiment)

	gridKey := cursor.Format("2006-01")
	slideX := float32(s.calAnimDir) * float32(tok.Spacing24)

	gridBg := tok.Surface
	if tok.LiquidGlass {
		gridBg = tok.Surface.Alpha(0.84)
	}
	gridBox := ui.Column().Style(style.Width(style.Fill), style.Radius(float32(tok.PanelRadius)), style.Background(gridBg), style.Overflow(style.Clip))
	theme.ApplyTopLitBorder(gridBox, tok, 1)
	if !s.PeekMobileLayout() {
		gridBox.Style(style.Grow(1), style.MinHeight(0))
	}
	gridBox.Children(func() {
		// Apple right-aligned weekday column headers above a crisp hairline separator
		ui.Row().Style(style.Width(style.Fill), style.Gap(0), style.Padding(float32(tok.Spacing4), 0), style.Background(gridBg)).Children(func() {
			for idx, wd := range []string{"周一", "周二", "周三", "周四", "周五", "周六", "周日"} {
				txtCol := tok.TextMuted
				if idx >= 5 {
					txtCol = tok.TextMuted.Alpha(.75)
				}
				ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Justify(style.End), style.Padding(float32(tok.Spacing4), float32(tok.Spacing4))).Children(func() {
					ui.Text(wd).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(txtCol), style.SingleLine(true), style.NoShrink(true))
				})
			}
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border))

		// Animated month grid body (created inside its actual parent container so ScrollView wraps it properly)
		renderGridBody := func(bodyAvailH float32) {
			gridBody := ui.Column().Key("cal-month-"+gridKey).Style(style.Width(style.Fill), style.Gap(0))
			if s.PeekMobileLayout() {
				gridBody.Style(style.Grow(1), style.MinHeight(0))
			}
			if slideX != 0 {
				gridBody.Style(
					style.Enter(style.X(slideX), style.Opacity(0)),
					ui.Animate(&ui.Transition{Animation: theme.MotionFluid, Pose: true, Opacity: true}),
				)
			}
			gridBody.Children(func() {
				availH := c.Size().Peek().Height
				mobileLayout := s.PeekMobileLayout()
				cellMinH := max(float32(72), float32(tok.Spacing48)*1.5)
				if mobileLayout {
					cellMinH = float32(tok.Spacing48) * 0.95
				} else if compactV || (availH > 0 && availH < 720) {
					cellMinH = max(float32(64), float32(tok.Spacing48)*1.35)
				}
				estCellH := cellMinH
				if !mobileLayout {
					effectiveBodyH := bodyAvailH
					if effectiveBodyH <= 0 && availH > 0 {
						effectiveBodyH = availH - 230
					}
					if effectiveBodyH > 0 {
						rowH := (effectiveBodyH - float32(weeks-1)) / float32(weeks)
						if rowH > estCellH {
							estCellH = rowH
						}
					}
				}
				popSig := s.signalPool().Bool("cal-day-popover", &s.DayPopoverOpen)
				spanBarH := float32(tok.Spacing20)
				spanGap := float32(tok.Spacing4) * 0.5
				spanTopOffset := float32(tok.Spacing32)

				for w := 0; w < weeks; w++ {
					week := gridDays[w*7 : (w+1)*7]
					if w > 0 {
						ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border), style.NoShrink(true))
					}
					var weekTracks [][]monthSpanSeg
					var weekOverflowSpans map[string][]monthSpanItem
					if !mobileLayout && len(multiDaySpans) > 0 {
						weekTracks, weekOverflowSpans = packMonthWeekSpansWithOverflow(week, multiDaySpans, 3)
					}
					spanReserveH := float32(len(weekTracks)) * (spanBarH + spanGap)

					weekRowStyle := []style.Attr{style.Width(style.Fill)}
					if mobileLayout {
						weekRowStyle = append(weekRowStyle, style.Grow(1), style.MinHeight(estCellH))
					} else {
						weekRowStyle = append(weekRowStyle, style.Height(estCellH), style.NoShrink(true))
					}
					ui.Box().Style(weekRowStyle...).Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch), style.Gap(0)).Children(func() {
							for colIdx, day := range week {
								day := day
								if colIdx > 0 {
									ui.Box().Style(style.Height(style.Fill), style.AlignSelf(style.Stretch), style.Width(1), style.Background(tok.Border), style.NoShrink(true))
								}
								ymd := day.Format("2006-01-02")
								isToday := ymd == todayYMD
								isSelected := ymd == selDateYMD
								inMonth := day.Year() == cursor.Year() && day.Month() == cursor.Month()
								weekend := isWeekend(day.Weekday())
								rawDayExps := byDate[ymd]
								dayOverflowSpans := weekOverflowSpans[ymd]
								// Keep macro Month View calm: suppress individual step pills for
								// experiments already rendered as continuous multi-day span bands.
								var dayExps []ExperimentItem
								for _, exp := range rawDayExps {
									fk := firstNonEmptyStr(exp.FilePath, exp.DesignID, exp.ID)
									if !s.PeekMobileLayout() && multiDayFiles[fk] {
										continue
									}
									dayExps = append(dayExps, exp)
								}
								popoverExps := rawDayExps
								if len(dayOverflowSpans) > 0 {
									seenPO := map[string]bool{}
									for _, exp := range rawDayExps {
										fk := firstNonEmptyStr(exp.FilePath, exp.DesignID, exp.ID)
										if fk != "" {
											seenPO[fk] = true
										}
									}
									popoverExps = append([]ExperimentItem(nil), rawDayExps...)
									for _, sp := range dayOverflowSpans {
										fk := firstNonEmptyStr(sp.exp.FilePath, sp.exp.DesignID, sp.exp.ID)
										if fk != "" && seenPO[fk] {
											continue
										}
										if fk != "" {
											seenPO[fk] = true
										}
										popoverExps = append(popoverExps, sp.exp)
									}
								}
								dayDomainEvs := evByDate[ymd]
								hasCollision := len(overlappingTimedIDsForExperiments(rawDayExps)) > 0 ||
									len(detectDayHandsOnConflictsForDate(ymd, allExps)) > 0

								cellBg := tok.Surface
								if weekend {
									cellBg = tok.Elevated
								}
								if hasCollision {
									cellBg = cellBg.Mix(tok.Warning, 0.08)
								}
								if isSelected && !isToday {
									cellBg = tok.AccentSoftBg.Mix(cellBg, .5)
								}

								dragHighlight := ui.NewSignal(false)
								btn := ui.ButtonBase().Key("cal-"+ymd).Style(
									style.Grow(1), style.MinWidth(0), style.Height(style.Fill),
									style.Justify(style.Start), style.Align(style.Start),
									style.Padding(float32(tok.Spacing4), float32(tok.Spacing4)),
									style.Background(cellBg),
									style.Overflow(style.Clip),
									style.Dynamic(func() style.Attr {
										if dragHighlight.Get() {
											return style.Of(style.BorderWidth(2), style.BorderColor(tok.Accent))
										}
										return style.Of()
									}),
								).Label("日历格 " + ymd)

								handleDayClick := func() {
									now := time.Now()
									if s.lastDayClickYMD == ymd && !s.lastDayClickAt.IsZero() && now.Sub(s.lastDayClickAt) <= 450*time.Millisecond {
										s.lastDayClickYMD = ""
										s.lastDayClickAt = time.Time{}
										s.DayPopoverOpen = false
										popSig.Set(false)
										s.selectCalendarDate(ymd)
										s.triggerCreateForDate(ymd)
									} else {
										s.lastDayClickYMD = ymd
										s.lastDayClickAt = now
										s.selectCalendarDate(ymd)
										if !s.PeekMobileLayout() {
											s.DayPopoverDate = ymd
											s.DayPopoverOpen = true
											popSig.Set(true)
										} else {
											s.DayPopoverOpen = false
											popSig.Set(false)
										}
										if !inMonth {
											s.CalendarCursor = ymd
										}
									}
									s.Invalidate()
								}
								handleDayDoubleClick := func() {
									s.lastDayClickYMD = ""
									s.lastDayClickAt = time.Time{}
									s.DayPopoverOpen = false
									popSig.Set(false)
									s.selectCalendarDate(ymd)
									s.triggerCreateForDate(ymd)
									s.Invalidate()
								}

								btn.Children(func() {
									ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
										// Top bar inside day cell: optional month label + top-right Apple day badge
										mobileCell := s.PeekMobileLayout()
										hdrBtn := ui.ButtonBase().Key("cal-hdr-"+ymd).Style(style.Width(style.Fill), style.Justify(style.Start), style.Align(style.Center)).Label(ymd)

										hdrBtn.Children(func() {
											if mobileCell {
												ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
													if day.Day() == 1 {
														txtColor := tok.Accent
														if isToday {
															txtColor = tok.AccentText
														}
														pill := ui.Box().Key("mob-m1-"+ymd).Style(style.Height(float32(tok.Spacing24)), style.Padding(0, float32(tok.Spacing4)), style.Radius(float32(tok.Spacing24)*0.5), style.Align(style.Center), style.Justify(style.Center))
														if isToday {
															pill.Style(style.Background(tok.Accent))
														} else if isSelected {
															pill.Style(style.Background(tok.AccentSoftBg), style.BorderWidth(1), style.BorderColor(tok.Accent))
														}
														pill.Children(func() {
															ui.Text(fmt.Sprintf("%d/%d", day.Month(), day.Day())).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(txtColor), style.FontFeatures("tnum"), style.SingleLine(true))
														})
													} else {
														s.renderAppleDayNumberBadge(tok, day.Day(), isToday, isSelected, inMonth)
													}
												})
											} else {
												ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
													if day.Day() == 1 {
														ui.Text(fmt.Sprintf("%d月", day.Month())).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.Accent), style.SingleLine(true), style.NoShrink(true))
													}
													if hasCollision {
														dot := ui.Box().Key("cal-coll-"+ymd).Style(
															style.Width(float32(tok.Spacing4)*1.5),
															style.Height(float32(tok.Spacing4)*1.5),
															style.Radius(float32(tok.PillRadius)),
															style.Background(tok.Warning),
															style.NoShrink(true),
														)
														components.Tooltip(dot, "当日存在人工操作时间重叠")
													}
													ui.Spacer()
													s.renderAppleDayNumberBadge(tok, day.Day(), isToday, isSelected, inMonth)
												})
											}
										})
										hdrBtn.OnClick(handleDayClick)
										hdrBtn.OnPointer(func(ev ui.PointerEvent) {
											if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks >= 2 {
												handleDayDoubleClick()
											}
										})
										if s.PeekMobileLayout() {
											if len(rawDayExps) > 0 || len(dayDomainEvs) > 0 {
												ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center), style.Wrap(true), style.Gap(float32(tok.Spacing4)*0.75)).Children(func() {
													shownDots := 0
													for _, exp := range rawDayExps {
														if shownDots >= 4 {
															break
														}
														_, accentCol, _ := experimentPillColors(tok, exp)
														ui.Box().Style(style.Width(float32(tok.Spacing4)*1.5), style.Height(float32(tok.Spacing4)*1.5), style.Radius(float32(tok.ControlRadius)), style.Background(accentCol))
														shownDots++
													}
													for _, dev := range dayDomainEvs {
														if shownDots >= 4 {
															break
														}
														_, dotCol, _ := domainEventColors(tok, dev)
														ui.Box().Style(style.Width(float32(tok.Spacing4)*1.5), style.Height(float32(tok.Spacing4)*1.5), style.Radius(float32(tok.ControlRadius)), style.Background(dotCol))
														shownDots++
													}
												})
											}
										} else {
											if spanReserveH > 0 {
												ui.Box().Style(style.Width(style.Fill), style.Height(spanReserveH), style.NoShrink(true)).PassThrough(true)
											}
											shown := 0
											totalCellItems := len(dayExps) + len(dayDomainEvs) + len(dayOverflowSpans)
											maxShow := monthCellMaxVisiblePills(estCellH-spanReserveH, totalCellItems)
											for _, exp := range dayExps {
												if shown >= maxShow {
													break
												}
												s.renderAppleEventPill(tok, exp, false)
												shown++
											}
											for _, dev := range dayDomainEvs {
												if shown >= maxShow {
													break
												}
												s.renderDomainEventPill(tok, dev)
												shown++
											}
											if totalCellItems > shown {
												ui.Textf("+%d 项", totalCellItems-shown).
													Key("cal-more-"+ymd).
													Style(
														style.FontSize(float32(tok.TextMeta)),
														style.FontFeatures("tnum"),
														style.TextColor(tok.TextMuted),
														style.SingleLine(true),
														style.NoShrink(true),
														style.Padding(0, float32(tok.Spacing4)),
													)
											}
										}
									})
								})

								btn.OnClick(handleDayClick)
								btn.OnPointer(func(ev ui.PointerEvent) {
									if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks >= 2 {
										handleDayDoubleClick()
									}
								})
								if ymd == s.DayPopoverDate {
									components.Popover(btn, popSig, func(panel ui.Element) {
										s.renderDayPopover(panel, tok, ymd, popoverExps, dayDomainEvs)
									})
								}
								btn.OnDragOver(func(dragged fileDragPayload, over bool) {
									dragHighlight.Set(over && !dragged.IsDir)
								})
								btn.OnDrop(func(dragged fileDragPayload, _ ui.Point) {
									dragHighlight.Set(false)
									if !dragged.IsDir && dragged.RelPath != "" && s.OnSetExperimentDate != nil {
										s.OnSetExperimentDate(dragged.RelPath, ymd)
										s.Invalidate()
									}
								})
								btn.OnDragOver(func(dragged ExperimentItem, over bool) {
									dragHighlight.Set(over && dragged.FilePath != "")
								})
								btn.OnDrop(func(dragged ExperimentItem, _ ui.Point) {
									dragHighlight.Set(false)
									if dragged.FilePath == "" {
										return
									}
									if ui.Current().Modifiers()&ui.Shift != 0 && s.OnRescheduleExperiment != nil {
										hhmm := ""
										if !dragged.IsDerivedStep {
											hhmm = formatStartHourHHMM(dragged.StartHour)
										}
										s.OnRescheduleExperiment(dragged.FilePath, "cascade:"+ymd, hhmm)
										s.Invalidate()
										return
									}
									if s.OnSetExperimentDate != nil {
										s.OnSetExperimentDate(dragged.FilePath, ymd)
										s.Invalidate()
									}
								})
								kit.ContextMenu(btn, tok, func(m *kit.Menu) {
									m.Item("进入日视图").OnClick(func() {
										s.selectCalendarDate(ymd)
										s.CalendarCursor = ymd
										s.CalendarMode = 2
										s.DayPopoverOpen = false
										s.Invalidate()
									})
									m.Item("在此日新建实验").OnClick(func() {
										s.selectCalendarDate(ymd)
										s.triggerCreateForDate(ymd)
										s.Invalidate()
									})
									if s.OnCreateReagentForDate != nil {
										m.Item("在此日登记试剂购入…").OnClick(func() {
											s.selectCalendarDate(ymd)
											s.OnCreateReagentForDate(ymd)
											s.Invalidate()
										})
									}
									if s.OnCreateAnimalForDate != nil {
										m.Item("在此日登记动物入栏 / 收样…").OnClick(func() {
											s.selectCalendarDate(ymd)
											s.OnCreateAnimalForDate(ymd)
											s.Invalidate()
										})
									}
									if s.OnOpenTemplatePicker != nil {
										m.Item("从模板新建…").OnClick(func() {
											s.selectCalendarDate(ymd)
											s.OnOpenTemplatePicker(ymd)
											s.Invalidate()
										})
									}
								})
							}
						})

						// Continuous multi-day soft span bands across the 7 columns of this week row
						if len(weekTracks) > 0 {
							wkTag := week[0].Format("2006-01-02")
							ui.Column().Style(
								style.Position(style.Absolute),
								style.Top(spanTopOffset),
								style.Left(0),
								style.Right(0),
								style.Gap(spanGap),
							).PassThrough(true).Children(func() {
								for tIdx, track := range weekTracks {
									ui.Row().Key(fmt.Sprintf("cal-spantrack-%s-%d", wkTag, tIdx)).Style(
										style.Width(style.Fill),
										style.Height(spanBarH),
										style.Gap(0),
									).PassThrough(true).Children(func() {
										curCol := 0
										for _, seg := range track {
											seg := seg
											if seg.colStart > curCol {
												ui.Box().Style(style.Grow(float32(seg.colStart-curCol)), style.MinWidth(0), style.Height(spanBarH)).PassThrough(true)
											}
											spanCols := seg.colEnd - seg.colStart + 1
											bg, accent, fg := experimentPillColors(tok, seg.item.exp)
											radL := float32(tok.ControlRadius)
											radR := float32(tok.ControlRadius)
											if seg.startsBeforeWk {
												radL = 0
											}
											if seg.endsAfterWk {
												radR = 0
											}
											padL := float32(tok.Spacing4)
											padR := float32(tok.Spacing4)
											if seg.startsBeforeWk {
												padL = 0
											}
											if seg.endsAfterWk {
												padR = 0
											}
											bandBtn := ui.ButtonBase().Key(fmt.Sprintf("cal-span-%s-%s", seg.item.exp.ID, wkTag)).
												Label(seg.item.exp.Title).
												Style(
													style.Grow(float32(spanCols)),
													style.MinWidth(0),
													style.Height(spanBarH),
													style.Padding(0, padR, 0, padL),
													style.Justify(style.Start),
													style.Align(style.Center),
													style.Overflow(style.Clip),
												)
											bandBtn.Draw(func(p *ui.Painter, r ui.Rect) {
												bandRect := ui.Rect{
													X: r.X + padL*0.5,
													Y: r.Y,
													W: r.W - (padL+padR)*0.5,
													H: r.H,
												}
												if bandRect.W <= 0 {
													return
												}
												p.FillRadii(bandRect, [4]float32{radL, radR, radR, radL}, bg)
												if !seg.startsBeforeWk {
													barW := float32(tok.Spacing4) * 0.75
													p.FillRadii(ui.Rect{X: bandRect.X, Y: bandRect.Y, W: barW, H: bandRect.H}, [4]float32{radL, 0, 0, radL}, accent)
												}
											})
											bandBtn.Children(func() {
												ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Gap(0)).Children(func() {
													for sc := seg.colStart; sc <= seg.colEnd; sc++ {
														dayYMD := week[sc].Format("2006-01-02")
														msBadge := seg.item.milestones[dayYMD]
														showTitle := sc == seg.colStart
														ui.Row().Style(
															style.Grow(1),
															style.MinWidth(0),
															style.Height(style.Fill),
															style.Padding(0, float32(tok.Spacing4)),
															style.Align(style.Center),
															style.Gap(float32(tok.Spacing4)),
														).Children(func() {
															if msBadge != "" {
																ui.Box().Style(
																	style.Width(float32(tok.Spacing4)*1.5),
																	style.Height(float32(tok.Spacing4)*1.5),
																	style.Radius(float32(tok.PillRadius)),
																	style.Background(accent),
																	style.NoShrink(true),
																)
																ui.Text(msBadge).Style(
																	style.FontSize(float32(tok.TextMeta)),
																	style.FontWeight(style.Semibold),
																	style.TextColor(accent),
																	style.FontFeatures("tnum"),
																	style.SingleLine(true),
																	style.NoShrink(true),
																)
															}
															if showTitle {
																ui.Text(seg.item.exp.Title).Style(
																	style.FontSize(float32(tok.TextMeta)),
																	style.FontWeight(style.Medium),
																	style.TextColor(fg),
																	style.SingleLine(true),
																	style.Ellipsis("…"),
																	style.Grow(1),
																	style.MinWidth(0),
																)
															}
														})
													}
												})
											})
											tip := fmt.Sprintf("%s (%s – %s · %d 天)", seg.item.exp.Title, seg.item.startYMD, seg.item.endYMD, seg.item.spanDays)
											components.Tooltip(bandBtn, tip)
											bandBtn.OnClick(func() {
												s.openExperiment(seg.item.exp)
												s.Invalidate()
											})
											curCol = seg.colEnd + 1
										}
										if curCol < 7 {
											ui.Box().Style(style.Grow(float32(7-curCol)), style.MinWidth(0), style.Height(spanBarH)).PassThrough(true)
										}
									})
								}
							})
						}
					})
				}
			})
		}
		if !s.PeekMobileLayout() {
			scrollEl := ui.ScrollView().Key("cal-month-scroll").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))
			scrollSize := scrollEl.Size()
			scrollEl.Children(func() {
				ui.DynamicOn(func() int {
					return int(math.Round(float64(scrollSize.Get().Height)))
				}, func(h int) {
					renderGridBody(float32(h))
				})
			})
		} else {
			renderGridBody(0)
		}
	})
}

func (s *Shell) renderAppleDayNumberBadge(tok theme.Tokens, dayNum int, isToday, isSelected, inMonth bool) {
	numStr := fmt.Sprintf("%d", dayNum)
	badgeSize := float32(tok.Spacing24)
	circleRad := badgeSize * 0.5
	if isToday {
		todayFg := tok.AccentText
		ui.Box().Key("today-pill").Style(style.Width(badgeSize), style.Height(badgeSize), style.Radius(circleRad), style.Background(tok.Accent), style.Align(style.Center), style.Justify(style.Center), ui.Animate(&ui.Transition{Animation: theme.MotionSnappy, Position: true, Size: true, Colors: true, Shadow: true})).Children(func() {
			ui.Text(numStr).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(todayFg), style.FontFeatures("tnum"))
		})
		return
	}
	if isSelected {
		ui.Box().Key("sel-pill").Style(style.Width(badgeSize), style.Height(badgeSize), style.Radius(circleRad), style.Background(tok.AccentSoftBg), style.BorderWidth(1), style.BorderColor(tok.Accent), style.Align(style.Center), style.Justify(style.Center), theme.SharedPillTransition("cal-selected-circle")).Children(func() {
			ui.Text(numStr).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
		})
		return
	}
	numColor := tok.Text
	if !inMonth {
		numColor = tok.TextMuted.Alpha(.5)
	}
	ui.Box().Style(style.Width(badgeSize), style.Height(badgeSize), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		ui.Text(numStr).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(numColor), style.FontFeatures("tnum"))
	})
}

func renderDayBadgePill(tok theme.Tokens, badge string) {
	if strings.TrimSpace(badge) == "" {
		return
	}
	ui.Box().Style(
		style.Padding(0, float32(tok.Spacing4)),
		style.Radius(float32(tok.ControlRadius)),
		style.Background(tok.AccentSoftBg),
		style.BorderWidth(1),
		style.BorderColor(tok.Accent.Alpha(0.32)),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.NoShrink(true),
	).Children(func() {
		ui.Text(badge).Style(
			style.FontSize(float32(tok.TextMeta)),
			style.FontWeight(style.Semibold),
			style.TextColor(tok.Accent),
			style.FontFeatures("tnum"),
			style.SingleLine(true),
		)
	})
}

func formatEventClockRange(startHour float32, durMin int) string {
	startM := int(math.Round(float64(startHour) * 60.0))
	if startM < 0 {
		startM = 0
	}
	sh, sm := (startM/60)%24, startM%60
	if durMin <= 0 {
		return fmt.Sprintf("%02d:%02d", sh, sm)
	}
	endM := startM + durMin
	eh, em := (endM/60)%24, endM%60
	return fmt.Sprintf("%02d:%02d–%02d:%02d (%s)", sh, sm, eh, em, formatMinutesCompact(durMin))
}

func stripStepDayBadgeLocal(title, badge string) string {
	t := strings.TrimSpace(title)
	if t == "" || badge == "" {
		return t
	}
	if len(t) < len(badge) || !strings.EqualFold(t[:len(badge)], badge) {
		return t
	}
	rest := t[len(badge):]
	if rest == "" {
		return ""
	}
	switch rest[0] {
	case ' ', '\t', ':', '-', '_', '.', '/':
		return strings.TrimLeft(rest, " \t:-_./·")
	}
	if strings.HasPrefix(rest, "·") || strings.HasPrefix(rest, "：") || strings.HasPrefix(rest, "—") {
		return strings.TrimSpace(strings.TrimLeft(rest, "·：— \t"))
	}
	return t
}

func formatCompactWeekTitle(exp ExperimentItem) string {
	title := strings.TrimSpace(exp.Title)
	if exp.IsDerivedStep && strings.TrimSpace(exp.StepTitle) != "" {
		// Prioritize the step/phase label so parallel branches (e.g. CLSM vs SEM) on the
		// same afternoon remain immediately distinguishable inside tight week grid cells.
		step := stripStepDayBadgeLocal(exp.StepTitle, exp.DayBadge)
		if step == "" {
			step = strings.TrimSpace(exp.StepTitle)
		}
		if step != "" {
			title = step
		}
	} else if idx := strings.Index(title, " · "); idx > 0 {
		// When a title already carries "Exp · Phase", prefer the concise phase part.
		if tail := strings.TrimSpace(title[idx+len(" · "):]); tail != "" {
			title = stripStepDayBadgeLocal(tail, exp.DayBadge)
		}
	}
	if exp.DayBadge != "" {
		return exp.DayBadge + " " + title
	}
	return title
}

// DedupeCalendarExperiments drops duplicate calendar entries emitted by the same file
// for the exact same (Date, 5-min StartHour slot), preferring the richer step/phase entry.
func DedupeCalendarExperiments(items []ExperimentItem) []ExperimentItem {
	if len(items) <= 1 {
		return items
	}
	type slotKey struct {
		file   string
		date   string
		bucket int
	}
	isSchedulePhase := func(it ExperimentItem) bool {
		if !it.IsDerivedStep {
			return false
		}
		sid := strings.TrimSpace(it.StepID)
		return sid != "" && !strings.HasPrefix(sid, "step-") && !strings.HasPrefix(sid, "step_")
	}
	// If a file already projects schedule_calendar phases on a given (file, date, bucket),
	// keep all distinct parallel phases (e.g. D2 15:30 CLSM + D2 15:30 SEM) and suppress
	// redundant step-* / root duplicates on that exact same slot.
	hasPhaseAt := make(map[slotKey]bool, len(items))
	for _, it := range items {
		fileKey := strings.TrimSpace(it.FilePath)
		if fileKey == "" {
			fileKey = strings.TrimSpace(it.DesignID)
		}
		if fileKey == "" || strings.TrimSpace(it.Date) == "" {
			continue
		}
		bucket := -1
		if it.StartHour > 0 {
			bucket = int(math.Round(float64(it.StartHour) * 12.0))
		}
		if isSchedulePhase(it) {
			hasPhaseAt[slotKey{file: fileKey, date: it.Date, bucket: bucket}] = true
		}
	}
	rank := func(it ExperimentItem) int {
		score := 0
		if isSchedulePhase(it) {
			score += 14
		} else if it.IsDerivedStep && strings.TrimSpace(it.StepTitle) != "" {
			score += 10
		}
		if strings.TrimSpace(it.StepTitle) != "" {
			score += 4
		}
		if it.DurationMin > 0 {
			score += 2
		}
		if strings.Contains(it.Title, " · ") {
			score++
		}
		return score
	}
	out := make([]ExperimentItem, 0, len(items))
	idxByKey := make(map[slotKey]int, len(items))
	seenPhaseID := make(map[string]bool, len(items))
	for _, it := range items {
		fileKey := strings.TrimSpace(it.FilePath)
		if fileKey == "" {
			fileKey = strings.TrimSpace(it.DesignID)
		}
		if fileKey == "" || strings.TrimSpace(it.Date) == "" {
			out = append(out, it)
			continue
		}
		bucket := -1
		if it.StartHour > 0 {
			bucket = int(math.Round(float64(it.StartHour) * 12.0)) // 5-minute slot bucket
		}
		k := slotKey{file: fileKey, date: it.Date, bucket: bucket}
		if hasPhaseAt[k] {
			if !isSchedulePhase(it) {
				continue
			}
			pid := fileKey + "|" + it.Date + "|" + strings.TrimSpace(it.StepID)
			if seenPhaseID[pid] {
				continue
			}
			seenPhaseID[pid] = true
			out = append(out, it)
			continue
		}
		if prevIdx, exists := idxByKey[k]; exists {
			if rank(it) > rank(out[prevIdx]) || (rank(it) == rank(out[prevIdx]) && len([]rune(it.StepTitle)) > len([]rune(out[prevIdx].StepTitle))) {
				out[prevIdx] = it
			}
			continue
		}
		idxByKey[k] = len(out)
		out = append(out, it)
	}
	return out
}

func (s *Shell) renderAppleEventPill(tok theme.Tokens, exp ExperimentItem, compactWeek bool) {
	bg, bar, fg := experimentPillColors(tok, exp)
	displayTitle := exp.Title
	if compactWeek {
		displayTitle = formatCompactWeekTitle(exp)
	}
	pill := ui.Row().Key("cal-pill-"+exp.ID).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4)*0.35, float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(bg), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Box().Style(style.Width(float32(tok.Spacing4)*0.75), style.Height(float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)*0.35), style.Background(bar), style.NoShrink(true))
		if !compactWeek {
			renderDayBadgePill(tok, exp.DayBadge)
		}
		ui.Text(displayTitle).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(fg), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
	})
	tip := exp.Title
	if exp.DayBadge != "" {
		tip = exp.DayBadge + " · " + tip
	}
	if exp.DurationMin > 0 {
		tip += " (" + formatMinutesCompact(exp.DurationMin) + ")"
	}
	components.Tooltip(pill, tip)
	if exp.FilePath != "" {
		pill.Drag(exp)
		kit.ContextMenu(pill, tok, func(m *kit.Menu) {
			m.Item("打开").OnClick(func() {
				s.openExperiment(exp)
				s.Invalidate()
			})
			m.Item("向右分屏打开").OnClick(func() {
				s.openExperimentInSplit(exp)
				s.Invalidate()
			})
			if s.OnRescheduleExperiment != nil && exp.Stage != StageCompleted && s.primaryExperimentDate(exp.FilePath, exp.Date) != "" {
				m.Item("级联顺延 +1 天").OnClick(func() {
					s.cascadeExperimentByDays(exp, 1)
				})
				m.Item("级联提前 -1 天").OnClick(func() {
					s.cascadeExperimentByDays(exp, -1)
				})
			}
			if s.OnVaultDuplicate != nil {
				m.Item("创建副本到今天").OnClick(func() {
					s.OnVaultDuplicate(exp.FilePath, s.resolvedToday().Format("2006-01-02"))
					s.Invalidate()
				})
			}
			if s.OnSetExperimentDate != nil {
				m.Item("清除排期日期").OnClick(func() {
					s.OnSetExperimentDate(exp.FilePath, "")
					s.Invalidate()
				})
			}
			if len(s.VaultFolders) > 0 && s.OnVaultMove != nil {
				m.Submenu("移动至项目", func(sub *kit.Menu) {
					sub.Item("根目录 /").OnClick(func() {
						s.OnVaultMove(exp.FilePath, "")
						s.Invalidate()
					})
					for _, dir := range s.VaultFolders {
						dir := dir
						sub.Item(dir).OnClick(func() {
							s.OnVaultMove(exp.FilePath, dir)
							s.Invalidate()
						})
					}
				})
			}
			m.Separator()
			if s.OnVaultDelete != nil {
				m.Item("删除").OnClick(func() {
					s.OnVaultDelete(exp.FilePath)
					s.Invalidate()
				})
			}
		})
	}
}

func domainEventColors(tok theme.Tokens, ev schedule.Event) (bg, bar, fg style.Color) {
	if ev.Done {
		return tok.Elevated, tok.BorderStrong, tok.TextMuted
	}
	switch ev.Severity {
	case schedule.SeverityDanger:
		return tok.DangerBg, tok.Danger, tok.DangerText
	case schedule.SeverityWarning:
		return tok.WarningBg, tok.Warning, tok.WarningText
	case schedule.SeveritySuccess:
		return tok.SuccessBg, tok.Success, tok.SuccessText
	default:
		if ev.Domain == schedule.DomainReagent {
			return tok.InfoBg, tok.Accent, tok.InfoText
		}
		return tok.AccentSoftBg, tok.Accent, tok.Text
	}
}

func domainEventIcon(ev schedule.Event) *ui.SVG {
	if ev.Domain == schedule.DomainVivarium {
		return lucide.PawPrint()
	}
	if isHarvestCryoEvent(ev) {
		return lucide.Snowflake()
	}
	if ev.Domain == schedule.DomainReagent {
		return lucide.Package()
	}
	return lucide.FlaskConical()
}

func (s *Shell) renderDomainEventPill(tok theme.Tokens, ev schedule.Event) {
	bg, bar, fg := domainEventColors(tok, ev)
	dispTitle := calendarEventDisplayTitle(ev)
	btn := ui.ButtonBase().Key("cal-dom-"+ev.ID).Style(style.Width(style.Fill), style.Justify(style.Start), style.Padding(float32(tok.Spacing4)*0.35, float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(bg)).Label(dispTitle)
	btn.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Box().Style(style.Width(float32(tok.Spacing4)*0.75), style.Height(float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)*0.35), style.Background(bar), style.NoShrink(true))
			ui.Icon(domainEventIcon(ev)).Style(style.Width(float32(tok.Spacing12)), style.Height(float32(tok.Spacing12)), style.TextColor(bar), style.NoShrink(true))
			ui.Text(dispTitle).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(fg), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
			if ev.Done {
				ui.Icon(lucide.Check()).Style(style.Width(float32(tok.Spacing12)), style.Height(float32(tok.Spacing12)), style.TextColor(tok.Success), style.NoShrink(true))
			}
		})
	})
	btn.OnClick(func() {
		if s.OnOpenScheduleEvent != nil {
			s.DayPopoverOpen = false
			s.closeWeekAllDayPopover()
			s.OnOpenScheduleEvent(ev)
			s.Invalidate()
		}
	})
}

func (s *Shell) renderAppleWeekTimeGrid(tok theme.Tokens, cursor time.Time, todayYMD, selDateYMD string, byDate map[string][]ExperimentItem, evByDate map[string][]schedule.Event) {
	c := ui.Current()
	wStart := cursor.AddDate(0, 0, -weekdayMondayIndex(cursor.Weekday()))
	days := make([]time.Time, 7)
	for i := 0; i < 7; i++ {
		days[i] = wStart.AddDate(0, 0, i)
	}
	gutterW := float32(tok.Spacing48) + float32(tok.Spacing8)

	// Compute adaptive hour bounds across all 7 days (default 07:00-22:00, auto-expanding
	// seamlessly for any <07:00 early or >=22:00 late/overnight items — ZERO silent drops).
	type wkTimedItem struct {
		exp      ExperimentItem
		startMin float32
		endMin   float32
		lane     int
	}
	wkTimedByYMD := make(map[string][]wkTimedItem, 7)
	wkHasTimed := false
	wkMinStart := 24 * 60
	wkMaxEnd := 0
	for _, day := range days {
		ymd := day.Format("2006-01-02")
		for _, exp := range DedupeCalendarExperiments(byDate[ymd]) {
			sMin, eMin, ok := experimentWeekRunSpan(exp, ymd)
			if !ok {
				continue
			}
			wkTimedByYMD[ymd] = append(wkTimedByYMD[ymd], wkTimedItem{
				exp:      exp,
				startMin: sMin,
				endMin:   eMin,
			})
			wkHasTimed = true
			if int(sMin) < wkMinStart {
				wkMinStart = int(sMin)
			}
			if int(math.Ceil(float64(eMin))) > wkMaxEnd {
				wkMaxEnd = int(math.Ceil(float64(eMin)))
			}
		}
	}
	ex := s.calExtra()
	wkBounds := resolveDayHourBounds(wkMinStart, wkMaxEnd, wkHasTimed, ex.expandWeek24h)
	startHr := wkBounds.StartHr
	endHr := wkBounds.EndHr

	curHour := s.CurrentHour
	if curHour <= 0 {
		now := time.Now()
		curHour = float32(now.Hour()) + float32(now.Minute())/60.0
	}
	availH := c.Size().Peek().Height
	rowCount := float32(endHr - startHr + 1)
	rowH := float32(tok.Spacing48)
	if availH > 260 {
		fitH := (availH - 220) / rowCount
		if fitH > rowH {
			rowH = fitH
		}
	}
	totalGridH := rowH * rowCount

	ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Overflow(style.Clip)).Children(func() {
		// 1. Day Header Row
		ui.Row().Style(style.Width(style.Fill), style.Background(tok.Surface), style.Gap(0), style.Padding(float32(tok.Spacing4), 0)).Children(func() {
			ui.Box().Style(style.Width(gutterW), style.NoShrink(true))
			for _, day := range days {
				day := day
				ymd := day.Format("2006-01-02")
				isToday := ymd == todayYMD
				isSel := ymd == selDateYMD
				dayExps := byDate[ymd]
				ui.Box().Style(style.Height(style.Fill), style.Width(1), style.Background(tok.Border))
				hdrBtn := ui.ButtonBase().Key("wk-hdr-"+ymd).Style(style.Grow(1), style.MinWidth(0), style.Padding(float32(tok.Spacing4), float32(tok.Spacing4))).Label(ymd)

				hdrBtn.Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("周"+weekdayCNShort(day.Weekday())).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.NoShrink(true))
						s.renderAppleDayNumberBadge(tok, day.Day(), isToday, isSel, true)
					})
				})
				popSig := s.signalPool().Bool("cal-day-popover", &s.DayPopoverOpen)
				hdrBtn.OnClick(func() {
					s.selectCalendarDate(ymd)
					if !s.PeekMobileLayout() {
						s.DayPopoverDate = ymd
						s.DayPopoverOpen = true
						popSig.Set(true)
					}
					s.Invalidate()
				})
				if ymd == s.DayPopoverDate {
					components.Popover(hdrBtn, popSig, func(panel ui.Element) {
						s.renderDayPopover(panel, tok, ymd, dayExps, evByDate[ymd])
					})
				}
			}
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border))

		// 2. All-Day / Unscheduled Translucent-White Strip (待定时区):
		// Untimed scheduled experiments (StartTimeSet == false) render as calm translucent-white
		// dashed pills that can be dragged straight down onto the 07:00-22:00 hourly grid.
		maxStripH := float32(tok.Spacing48 + tok.Spacing32 + tok.Spacing12)
		stripBg := tok.Elevated
		if tok.Dark {
			stripBg = tok.Surface
		}
		ui.Row().Key("wk-allday-strip").Label("周视图全天栏").Style(
			style.Width(style.Fill),
			style.MaxHeight(maxStripH),
			style.Overflow(style.Clip),
			style.Background(stripBg),
			style.Gap(0),
		).Children(func() {
			ui.Column().Style(style.Width(gutterW), style.NoShrink(true), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Align(style.End), style.Justify(style.Center), style.Gap(2)).Children(func() {
				ui.Text("全天").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
				ui.Text("待定时").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted.Alpha(0.7)), style.SingleLine(true))
			})
			for _, day := range days {
				day := day
				ymd := day.Format("2006-01-02")
				ui.Box().Style(style.Height(style.Fill), style.Width(1), style.Background(tok.Border))
				allDay := filterAllDayExpsForDate(byDate[ymd], ymd)
				domEvs := evByDate[ymd]
				layout := buildWeekAllDayLayout(ymd, allDay, domEvs)
				ui.Column().Key("wk-allday-col-"+ymd).Style(
					style.Grow(1),
					style.MinWidth(0),
					style.MaxHeight(maxStripH),
					style.Overflow(style.Clip),
					style.Padding(float32(tok.Spacing4)),
					style.Gap(float32(tok.Spacing4)),
				).Children(func() {
					for _, pill := range layout.Pills {
						s.renderWeekAllDayPill(tok, ymd, pill, allDay, domEvs, layout, days, gutterW, rowH, startHr, endHr)
					}
				})
			}
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border))

		// 3. Scrollable Hourly Axis (adaptive 07:00–22:00 window + slim 22px fold rails for
		// quiet 00–07 / 22–24 bands; auto-expands seamlessly when early/late steps exist).
		ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
			if wkBounds.ShowEarlyRail {
				s.renderCalendarFoldRail(tok, "wk-fold-early", "☾ 00–07", false, func() {
					ex.expandWeek24h = true
					s.Invalidate()
				})
			} else if ex.expandWeek24h && !wkBounds.HasEarlySteps {
				s.renderCalendarFoldRail(tok, "wk-fold-collapse-top", "☾ 00–07 · 收起", true, func() {
					ex.expandWeek24h = false
					s.Invalidate()
				})
			}
			if s.AnyModalOpen() || ex.slotPopover.open {
				s.weekHoverOn = false
			}
			// UI-04: Virtualized single-canvas week hourly grid with quantized ObserveInput —
			// updates hover state only when the 5-min/30-min snapped line actually changes so
			// horizontal pointer sweeps across columns cost zero full-window rebuilds.
			axisBox := ui.Box().Key("wk-axis-canvas").Label("周视图时间轴").Style(style.Width(style.Fill), style.Height(totalGridH))
			s.weekAxisRepaint = func() { axisBox.Repaint() }
			axisBox.OnHover(func(in bool) {
				if !in || s.AnyModalOpen() || ex.slotPopover.open {
					s.weekHoverOn = false
					axisBox.Repaint()
				}
			})
			axisBox.ObserveInput(func(ev ui.InputEvent) {
				if ev.Kind == ui.InputPointerDown {
					s.weekHoverX = ev.X
					s.weekHoverY = ev.Y
				}
			})
			axisBox.OnPointerMove(func(x, y float32) {
				s.weekHoverX = x
				if s.AnyModalOpen() || ex.slotPopover.open || y < 0 || y > totalGridH {
					if s.weekHoverOn {
						s.weekHoverOn = false
						axisBox.Repaint()
					}
					return
				}
				nextMins, nextSnapped, _ := weekGridYToMinutes(y, rowH, startHr, endHr)
				if s.weekHoverOn && nextMins == s.weekHoverMins && nextSnapped == s.weekHoverSnapped {
					return
				}
				s.weekHoverOn = true
				s.weekHoverY = y
				s.weekHoverMins = nextMins
				s.weekHoverSnapped = nextSnapped
				axisBox.Repaint()
			})

			// Single GPU Draw pass for all 7 day columns, hour lines, time labels, and current-time line.
			axisBox.Draw(func(p *ui.Painter, r ui.Rect) {
				s.weekAxisBounds = r
				gridW := r.W - gutterW
				if gridW <= 0 {
					return
				}
				colW := gridW / 7.0
				// 1. Column weekend shading + vertical separators
				for dIdx, day := range days {
					colX := r.X + gutterW + float32(dIdx)*colW
					if isWeekend(day.Weekday()) {
						p.Fill(ui.Rect{X: colX, Y: r.Y, W: colW, H: r.H}, tok.Elevated, 0)
					}
					p.Fill(ui.Rect{X: colX, Y: r.Y, W: 1, H: r.H}, tok.Border, 0)
				}
				// 2. Horizontal hour dividers (07:00 .. 22:00)
				for hr := startHr; hr <= endHr; hr++ {
					y := r.Y + float32(hr-startHr)*rowH
					if hr > startHr {
						p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: 1}, tok.Border, 0)
					}
				}
				// Closing bottom hairline
				p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, tok.Border.Alpha(0.6), 0)

				// 3. Today's live red current-time indicator
				if curHour >= float32(startHr) && curHour <= float32(endHr+1) {
					for dIdx, day := range days {
						if day.Format("2006-01-02") == todayYMD {
							cy := r.Y + (curHour-float32(startHr))*rowH
							colX := r.X + gutterW + float32(dIdx)*colW
							dotR := float32(tok.Spacing4)
							p.Fill(ui.Rect{X: colX - dotR, Y: cy - dotR, W: dotR * 2, H: dotR * 2}, tok.Danger, dotR)
							p.Fill(ui.Rect{X: colX, Y: cy - 0.75, W: colW, H: 1.5}, tok.Danger, 0)
							break
						}
					}
				}
			})

			// Mount accessible left hour gutter labels (16 static labels) + real buttons ONLY for scheduled hourly events.
			axisBox.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(0)).Children(func() {
					ui.Column().Style(style.Width(gutterW), style.Height(style.Fill), style.NoShrink(true), style.Gap(0)).Children(func() {
						for hr := startHr; hr <= endHr; hr++ {
							ui.Row().Style(style.Width(style.Fill), style.Height(rowH), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Align(style.Start), style.Justify(style.End)).Children(func() {
								ui.Textf("%02d:00", hr).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
							})
						}
					})
					for _, day := range days {
						day := day
						ymd := day.Format("2006-01-02")
						ui.Box().Key("wk-col-"+ymd).Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill)).Children(func() {
							// Apple / Notion Calendar true interval sweep-line layout:
							// Partition timed events into connected [startMin, endMin) overlap components,
							// assign each event to the first free lane, and render each component as a
							// Flexbox Row of equal-width lane boxes so adjacent/overlapping blocks NEVER cross.
							timed := append([]wkTimedItem(nil), wkTimedByYMD[ymd]...)
							sort.SliceStable(timed, func(i, j int) bool {
								if timed[i].startMin != timed[j].startMin {
									return timed[i].startMin < timed[j].startMin
								}
								// Longer events first so multi-hour blocks anchor cleanly in lane 0
								if timed[i].endMin != timed[j].endMin {
									return timed[i].endMin > timed[j].endMin
								}
								return timed[i].exp.ID < timed[j].exp.ID
							})
							type wkOverlapComp struct {
								startMin float32
								endMin   float32
								lanes    [][]wkTimedItem
							}
							var comps []wkOverlapComp
							for _, it := range timed {
								if len(comps) == 0 || it.startMin >= comps[len(comps)-1].endMin {
									it.lane = 0
									comps = append(comps, wkOverlapComp{
										startMin: it.startMin,
										endMin:   it.endMin,
										lanes:    [][]wkTimedItem{{it}},
									})
									continue
								}
								comp := &comps[len(comps)-1]
								placed := false
								for lIdx := range comp.lanes {
									last := comp.lanes[lIdx][len(comp.lanes[lIdx])-1]
									if last.endMin <= it.startMin {
										it.lane = lIdx
										comp.lanes[lIdx] = append(comp.lanes[lIdx], it)
										placed = true
										break
									}
								}
								if !placed {
									it.lane = len(comp.lanes)
									comp.lanes = append(comp.lanes, []wkTimedItem{it})
								}
								if it.endMin > comp.endMin {
									comp.endMin = it.endMin
								}
							}

							overlapIntervals := make([]timedInterval, len(timed))
							for i, it := range timed {
								overlapIntervals[i] = timedInterval{id: it.exp.ID, startMin: it.startMin, endMin: it.endMin}
							}
							overlappingIDs := detectOverlappingExperimentIDs(overlapIntervals)

							minBlkH := float32(tok.Spacing24) + float32(tok.Spacing4)*0.5
							const maxVisibleWeekLanes = 2
							popSig := s.signalPool().Bool("cal-day-popover", &s.DayPopoverOpen)
							for cIdx, comp := range comps {
								compTopY := (comp.startMin/60.0 - float32(startHr)) * rowH
								compH := ((comp.endMin - comp.startMin) / 60.0) * rowH
								if compH < minBlkH {
									compH = minBlkH
								}
								if maxH := totalGridH - compTopY - float32(tok.Spacing4)*0.5; maxH > 0 && compH > maxH {
									compH = maxH
								}
								visibleLanes := comp.lanes
								var overflowExps []ExperimentItem
								if len(comp.lanes) > maxVisibleWeekLanes {
									visibleLanes = comp.lanes[:maxVisibleWeekLanes]
									for _, ovLane := range comp.lanes[maxVisibleWeekLanes:] {
										for _, ovIt := range ovLane {
											overflowExps = append(overflowExps, ovIt.exp)
										}
									}
								}
								laneCount := len(visibleLanes)
								overflowCount := len(overflowExps)
								ui.Column().Key(fmt.Sprintf("wk-comp-%s-%d", ymd, cIdx)).Style(
									style.Position(style.Absolute),
									style.Left(float32(tok.Spacing4)*0.5),
									style.Right(float32(tok.Spacing4)*0.5),
									style.Top(compTopY+1),
									style.Height(compH),
									style.Gap(2),
								).Children(func() {
									lanesAvailH := compH
									moreH := float32(tok.Spacing20)
									if overflowCount > 0 && compH > minBlkH+moreH {
										lanesAvailH = compH - moreH - 2
									}
									ui.Row().Style(
										style.Width(style.Fill),
										style.Grow(1),
										style.MinHeight(0),
										style.Gap(2),
										style.Align(style.Stretch),
									).Children(func() {
										for lIdx, laneItems := range visibleLanes {
											lIdx, laneItems := lIdx, laneItems
											ui.Box().Key(fmt.Sprintf("wk-lane-%s-%d-%d", ymd, cIdx, lIdx)).Style(
												style.Grow(1),
												style.MinWidth(0),
												style.Height(style.Fill),
											).Children(func() {
												for _, it := range laneItems {
													it := it
													exp := it.exp
													relTopY := ((it.startMin - comp.startMin) / 60.0) * rowH
													blkH := ((it.endMin - it.startMin) / 60.0) * rowH
													if blkH < minBlkH {
														blkH = minBlkH
													}
													// Leave crisp 2px breathing gutter before next block in same lane
													if blkH > minBlkH+2 {
														blkH -= 2
													}
													if maxH := lanesAvailH - relTopY; maxH > 0 && blkH > maxH {
														blkH = maxH
													}
													if relTopY >= lanesAvailH {
														continue
													}
													bg, bar, fg := experimentPillColors(tok, exp)
													borderCol := tok.Surface
													isOverlap := overlappingIDs[exp.ID]
													if isOverlap {
														bg = tok.Warning.Alpha(0.14)
														borderCol = tok.Warning.Alpha(0.45)
													}
													tallCard := blkH >= float32(tok.Spacing48)*0.92
													blk := ui.ButtonBase().Key("wk-hr-"+exp.ID).Style(
														style.Position(style.Absolute),
														style.Left(0),
														style.Right(0),
														style.Top(relTopY),
														style.Height(blkH),
														style.Align(style.Stretch),
														style.Justify(style.Start),
														style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing4)),
														style.Radius(float32(tok.ControlRadius)),
														style.Background(bg),
														style.BorderWidth(1),
														style.BorderColor(borderCol),
														style.Overflow(style.Clip),
														style.Cursor(style.CursorGrab),
													).Label(exp.Title)
													effDur := int(math.Round(float64(it.endMin - it.startMin)))
													if exp.DurationMin > 0 {
														effDur = exp.DurationMin
													}
													handsOnMin, waitMin := weekExperimentActionSummary(exp, ymd)
													actionSummary := ""
													if handsOnMin > 0 && waitMin > 0 {
														actionSummary = fmt.Sprintf("操作 %s · 等待 %s", formatMinutesCompact(handsOnMin), formatMinutesCompact(waitMin))
													}
													tip := exp.Title + "\n" + formatEventClockRange(it.startMin/60.0, effDur)
													if exp.DayBadge != "" {
														tip = exp.DayBadge + " · " + tip
													}
													if actionSummary != "" {
														tip += "\n" + actionSummary
													}
													if isOverlap {
														tip += "\n时间段与其他事项重叠"
													}
													components.Tooltip(blk, tip)
													blk.Children(func() {
														ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch), style.Gap(float32(tok.Spacing4))).Children(func() {
															// Proportional left-edge hands-on vs wait bar
															renderWeekProportionalAccentBar(tok, exp, ymd, bar, it.startMin, it.endMin)
															if tallCard {
																// Height-aware vertical layout: reserve full line height for the
																// bottom time/duration readout so 60–75 min blocks NEVER slice
																// "14:00 · 1h15m" in half at the bottom edge.
																cardTitle := formatCompactWeekTitle(exp)
																innerH := blkH - 6 // 2px border + 4px vertical padding
																estLineH := float32(tok.TextMeta) * 1.45
																showActionLine := actionSummary != "" && innerH >= estLineH*3.0
																metaLines := float32(1)
																if showActionLine {
																	metaLines = 2
																}
																titleAvailH := innerH - estLineH*metaLines - 2
																maxTitleLines := 1
																if laneCount == 1 {
																	if titleAvailH >= estLineH*3 {
																		maxTitleLines = 3
																	} else if titleAvailH >= estLineH*1.85 {
																		maxTitleLines = 2
																	}
																} else if titleAvailH >= estLineH*1.85 {
																	// Allow 2-line title wrapping inside tall parallel overlapping blocks
																	maxTitleLines = 2
																}
																titleAttrs := []style.Attr{
																	style.FontSize(float32(tok.TextMeta)),
																	style.FontWeight(style.Semibold),
																	style.TextColor(fg),
																	style.LineHeight(1.15),
																	style.Ellipsis("…"),
																}
																if maxTitleLines <= 1 {
																	titleAttrs = append(titleAttrs, style.SingleLine(true))
																} else {
																	titleAttrs = append(titleAttrs, style.MaxLines(maxTitleLines))
																}
																colGap := float32(1)
																if blkH >= float32(tok.Spacing48)*1.4 {
																	colGap = 2
																}
																ui.Column().Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.Justify(style.Start), style.Gap(colGap)).Children(func() {
																	ui.Text(cardTitle).Style(titleAttrs...)
																	subMeta := formatEventClockRange(it.startMin/60.0, 0)
																	if laneCount == 1 {
																		if actionSummary != "" && !showActionLine {
																			subMeta += " · " + actionSummary
																		} else if effDur > 0 {
																			subMeta += " · " + formatMinutesCompact(effDur)
																		}
																	} else if actionSummary != "" && !showActionLine {
																		subMeta += " · " + actionSummary
																	}
																	ui.Text(subMeta).Style(
																		style.FontSize(float32(tok.TextMeta)),
																		style.LineHeight(1.15),
																		style.TextColor(tok.TextMuted),
																		style.FontFeatures("tnum"),
																		style.SingleLine(true),
																		style.Ellipsis("…"),
																		style.NoShrink(true),
																	)
																	if showActionLine {
																		ui.Text(actionSummary).Style(
																			style.FontSize(float32(tok.TextMeta)),
																			style.LineHeight(1.15),
																			style.TextColor(tok.TextMuted),
																			style.FontFeatures("tnum"),
																			style.SingleLine(true),
																			style.Ellipsis("…"),
																			style.NoShrink(true),
																		)
																	}
																})
															} else {
																// Compact single-line layout for 30m blocks: inline D-prefix keeps title readable even in 2-lane splits
																ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
																	ui.Text(formatCompactWeekTitle(exp)).Style(
																		style.FontSize(float32(tok.TextMeta)),
																		style.FontWeight(style.Semibold),
																		style.TextColor(fg),
																		style.SingleLine(true),
																		style.Ellipsis("…"),
																		style.Grow(1),
																		style.MinWidth(0),
																	)
																	if laneCount == 1 && effDur > 0 {
																		ui.Text(formatMinutesCompact(effDur)).Style(
																			style.FontSize(float32(tok.TextMeta)),
																			style.TextColor(tok.TextMuted),
																			style.FontFeatures("tnum"),
																			style.NoShrink(true),
																		)
																	}
																})
															}
														})
													})
													blkStartMin := int(math.Round(float64(it.startMin)))
													blkDurMin := effDur
													if blkDurMin <= 0 {
														blkDurMin = 30
													}
													blk.OnPointer(func(ev ui.PointerEvent) {
														resolveMoveTarget := func(winPt ui.Point, mods ui.Modifiers) (dIdx int, tYMD string, mins int, lineY float32, ok bool) {
															ab := s.weekAxisBounds
															gridW := ab.W - gutterW
															if gridW <= 0 || ab.H <= 0 || len(days) != 7 {
																return 0, "", 0, 0, false
															}
															if winPt.X < ab.X+gutterW || winPt.X > ab.X+ab.W || winPt.Y < ab.Y || winPt.Y > ab.Y+ab.H {
																return 0, "", 0, 0, false
															}
															dIdx = int((winPt.X - (ab.X + gutterW)) / (gridW / 7.0))
															if dIdx < 0 {
																dIdx = 0
															}
															if dIdx > 6 {
																dIdx = 6
															}
															tYMD = days[dIdx].Format("2006-01-02")
															snapUnit := 15
															if mods&ui.Shift != 0 {
																snapUnit = 5
															}
															mins = snapDayTimeMin(float64(startHr*60)+float64(winPt.Y-ab.Y)/float64(rowH)*60.0, snapUnit, startHr, endHr)
															lineY = float32(mins-startHr*60) / 60.0 * rowH
															return dIdx, tYMD, mins, lineY, true
														}
														switch ev.Kind {
														case ui.PointerPress:
															if ev.Button == 0 && !s.AnyModalOpen() && !ex.slotPopover.open {
																ex.weekTimedDrag = weekTimedDragState{
																	active:       true,
																	exp:          exp,
																	srcYMD:       ymd,
																	startWin:     ev.Window,
																	curWin:       ev.Window,
																	origStartMin: blkStartMin,
																	origDurMin:   blkDurMin,
																}
															}
														case ui.PointerMove:
															if !ex.weekTimedDrag.active || ex.weekTimedDrag.exp.ID != exp.ID {
																return
															}
															ex.weekTimedDrag.curWin = ev.Window
															dx := ev.Window.X - ex.weekTimedDrag.startWin.X
															dy := ev.Window.Y - ex.weekTimedDrag.startWin.Y
															if dx*dx+dy*dy >= 36 {
																ex.weekTimedDrag.moved = true
															}
															if ex.weekTimedDrag.moved {
																if dIdx, tYMD, mins, lineY, ok := resolveMoveTarget(ev.Window, ev.Mods); ok {
																	ex.weekTimedDrag.hoverValid = true
																	ex.weekTimedDrag.hoverDay = dIdx
																	ex.weekTimedDrag.hoverYMD = tYMD
																	ex.weekTimedDrag.hoverStartMin = mins
																	ex.weekTimedDrag.hoverLineY = lineY
																} else {
																	ex.weekTimedDrag.hoverValid = false
																}
																if s.weekAxisRepaint != nil {
																	s.weekAxisRepaint()
																}
															}
														case ui.PointerRelease:
															if !ex.weekTimedDrag.active || ex.weekTimedDrag.exp.ID != exp.ID {
																return
															}
															drag := ex.weekTimedDrag
															ex.weekTimedDrag = weekTimedDragState{}
															dx := ev.Window.X - drag.startWin.X
															dy := ev.Window.Y - drag.startWin.Y
															if drag.moved || dx*dx+dy*dy >= 36 {
																ex.weekTimedDrag.suppressNextClick = true
																if _, tYMD, mins, _, ok := resolveMoveTarget(ev.Window, ev.Mods); ok {
																	if tYMD != drag.srcYMD || mins != drag.origStartMin {
																		s.applyWeekSetStartTime(drag.exp, drag.srcYMD, tYMD, mins)
																		return
																	}
																} else if drag.hoverValid && (drag.hoverYMD != drag.srcYMD || drag.hoverStartMin != drag.origStartMin) {
																	s.applyWeekSetStartTime(drag.exp, drag.srcYMD, drag.hoverYMD, drag.hoverStartMin)
																	return
																}
																s.Invalidate()
															}
														case ui.PointerCancel:
															ex.weekTimedDrag = weekTimedDragState{}
															if s.weekAxisRepaint != nil {
																s.weekAxisRepaint()
															}
															s.Invalidate()
														}
													})
													blk.OnClick(func() {
														if ex.weekTimedDrag.suppressNextClick {
															ex.weekTimedDrag.suppressNextClick = false
															return
														}
														s.openExperiment(exp)
														s.Invalidate()
													})
												}
											})
										}
									})
									if overflowCount > 0 {
										moreLbl := fmt.Sprintf("+%d 项", overflowCount)
										moreBtn := ui.ButtonBase().Key(fmt.Sprintf("wk-more-%s-%d", ymd, cIdx)).Style(
											style.Width(style.Fill),
											style.Height(moreH),
											style.Padding(0, float32(tok.Spacing8)),
											style.Radius(float32(tok.ControlRadius)),
											style.Background(tok.Elevated),
											style.BorderWidth(1),
											style.BorderColor(tok.BorderSubtle),
											style.Align(style.Center),
											style.Justify(style.Center),
											style.Hover(style.Background(tok.GhostHover)),
											style.NoShrink(true),
										).Label(moreLbl)
										ovTipLines := make([]string, 0, len(overflowExps))
										for _, ov := range overflowExps {
											ovTipLines = append(ovTipLines, ov.Title)
										}
										components.Tooltip(moreBtn, strings.Join(ovTipLines, "\n"))
										moreBtn.Children(func() {
											ui.Text(moreLbl).Style(
												style.FontSize(float32(tok.TextMeta)),
												style.FontWeight(style.Medium),
												style.TextColor(tok.TextMuted),
												style.FontFeatures("tnum"),
												style.SingleLine(true),
											)
										})
										moreBtn.OnClick(func() {
											s.selectCalendarDate(ymd)
											s.DayPopoverDate = ymd
											s.DayPopoverOpen = true
											popSig.Set(true)
											s.Invalidate()
										})
									}
								})
							}
						})
					}
				})
			})

			axisBox.OnPointer(func(ev ui.PointerEvent) {
				if s.AnyModalOpen() || ex.slotPopover.open || s.weekUntimedDrag.active || ex.weekTimedDrag.active {
					return
				}
				resolveWeekColAndMin := func(winPt ui.Point, mods ui.Modifiers) (dIdx int, ymd string, mins int, localY float32, ok bool) {
					bounds := axisBox.LayoutBounds()
					if bounds.W <= gutterW || bounds.H <= 0 {
						bounds = s.weekAxisBounds
					}
					gridW := bounds.W - gutterW
					if gridW <= 0 || bounds.H <= 0 {
						return 0, "", 0, 0, false
					}
					relX := winPt.X - bounds.X
					relY := winPt.Y - bounds.Y
					if relX <= gutterW || relX > bounds.W || relY < 0 || relY > bounds.H {
						return 0, "", 0, 0, false
					}
					dIdx = int((relX - gutterW) / (gridW / 7.0))
					if dIdx < 0 {
						dIdx = 0
					}
					if dIdx > 6 {
						dIdx = 6
					}
					snapUnit := 15
					if mods&ui.Shift != 0 {
						snapUnit = 5
					}
					mins = snapDayTimeMin(float64(startHr*60)+float64(relY)/float64(rowH)*60.0, snapUnit, startHr, endHr)
					return dIdx, days[dIdx].Format("2006-01-02"), mins, relY, true
				}
				switch ev.Kind {
				case ui.PointerPress:
					if ev.Button != 0 {
						return
					}
					if dIdx, ymd, mins, localY, ok := resolveWeekColAndMin(ev.Window, ev.Mods); ok {
						ex.blankRangeDrag = blankRangeDragState{
							active:      true,
							moved:       false,
							pressClicks: ev.Clicks,
							surface:     "week",
							ymd:         ymd,
							dayIdx:      dIdx,
							startWin:    ev.Window,
							curWin:      ev.Window,
							startLocalY: localY,
							curLocalY:   localY,
							startMin:    mins,
							endMin:      min((endHr+1)*60, mins+15),
						}
					}
				case ui.PointerMove:
					if !ex.blankRangeDrag.active || ex.blankRangeDrag.surface != "week" {
						return
					}
					ex.blankRangeDrag.curWin = ev.Window
					dy := ev.Window.Y - ex.blankRangeDrag.startWin.Y
					if abs32Cal(dy) >= 12 {
						ex.blankRangeDrag.moved = true
						bounds := axisBox.LayoutBounds()
						if bounds.H <= 0 {
							bounds = s.weekAxisBounds
						}
						relY := clampFloat32(ev.Window.Y-bounds.Y, 0, totalGridH)
						ex.blankRangeDrag.curLocalY = relY
						snapUnit := 15
						if ev.Mods&ui.Shift != 0 {
							snapUnit = 5
						}
						aMin := snapDayTimeMin(float64(startHr*60)+float64(ex.blankRangeDrag.startLocalY)/float64(rowH)*60.0, snapUnit, startHr, endHr)
						bMin := snapDayTimeMin(float64(startHr*60)+float64(relY)/float64(rowH)*60.0, snapUnit, startHr, endHr)
						if bMin < aMin {
							aMin, bMin = bMin, aMin
						}
						if bMin-aMin < 15 {
							bMin = min((endHr+1)*60, aMin+15)
						}
						ex.blankRangeDrag.startMin = aMin
						ex.blankRangeDrag.endMin = bMin
						axisBox.Repaint()
					}
				case ui.PointerRelease:
					if !ex.blankRangeDrag.active || ex.blankRangeDrag.surface != "week" {
						return
					}
					drag := ex.blankRangeDrag
					ex.blankRangeDrag = blankRangeDragState{}
					if drag.moved && drag.endMin > drag.startMin {
						s.selectCalendarDate(drag.ymd)
						s.weekHoverOn = false
						s.openSlotSchedulePopover("week", drag.ymd, drag.startMin, drag.endMin, "")
						return
					}
					// Blank double-click opens anchored slot popover (NEVER dumps 未命名实验.md into Vault root!)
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
						if _, ymd, mins, _, ok := resolveWeekColAndMin(ev.Window, ev.Mods); ok {
							s.selectCalendarDate(ymd)
							s.weekHoverOn = false
							endMin := min((endHr+1)*60, mins+60)
							s.openSlotSchedulePopover("week", ymd, mins, endMin, "")
						}
					} else {
						ex.lastBlankClickAt = now
						ex.lastBlankClickPos = ev.Window
					}
				case ui.PointerCancel:
					ex.blankRangeDrag = blankRangeDragState{}
					axisBox.Repaint()
				}
			})

			// Live drag ghost previews (untimed drop, timed block move, blank drag-select) + hover line.
			axisBox.DrawOver(func(p *ui.Painter, r ui.Rect) {
				if ex.blankRangeDrag.active && ex.blankRangeDrag.surface == "week" && ex.blankRangeDrag.moved {
					gridW := r.W - gutterW
					if gridW > 0 {
						colW := gridW / 7.0
						colX := r.X + gutterW + float32(ex.blankRangeDrag.dayIdx)*colW + 2
						selW := colW - 4
						yTop := r.Y + float32(ex.blankRangeDrag.startMin-startHr*60)/60.0*rowH
						yBot := r.Y + float32(ex.blankRangeDrag.endMin-startHr*60)/60.0*rowH
						selH := max(float32(18), yBot-yTop)
						selRect := ui.Rect{X: colX, Y: yTop, W: selW, H: selH}
						p.Fill(selRect, tok.Accent.Alpha(0.16), float32(tok.ControlRadius))
						p.StrokeDashed(selRect, tok.Accent, float32(tok.ControlRadius), 1.5)
						rangeLbl := formatSlotRangeHeader(ex.blankRangeDrag.startMin, ex.blankRangeDrag.endMin)
						fontPx := float32(tok.TextMeta)
						if selW > 32 {
							tl := c.ShapeText(rangeLbl, style.Of(style.FontSize(fontPx), style.FontFeatures("tnum")), selW-8)
							p.Text(tl, colX+4, yTop+4, tok.Accent)
						}
						pillW := gutterW - 8
						pillH := float32(20)
						pillY := max(r.Y, yTop-pillH*0.5)
						p.Fill(ui.Rect{X: r.X + 4, Y: pillY, W: pillW, H: pillH}, tok.Accent, float32(tok.ControlRadius))
						pl := c.ShapeText(formatClockHHMM(ex.blankRangeDrag.startMin), style.Of(style.FontSize(fontPx), style.FontFeatures("tnum")), pillW)
						p.Text(pl, r.X+8, pillY+(pillH-fontPx)*0.35, tok.AccentText)
					}
					return
				}
				if ex.weekTimedDrag.active && ex.weekTimedDrag.moved && ex.weekTimedDrag.hoverValid {
					gridW := r.W - gutterW
					if gridW > 0 {
						colW := gridW / 7.0
						colX := r.X + gutterW + float32(ex.weekTimedDrag.hoverDay)*colW + 2
						ghostW := colW - 4
						yAbs := r.Y + ex.weekTimedDrag.hoverLineY
						ghostH := max(rowH*0.5, float32(ex.weekTimedDrag.origDurMin)/60.0*rowH)
						if yAbs+ghostH > r.Y+r.H {
							ghostH = max(rowH*0.5, (r.Y+r.H)-yAbs)
						}
						ghostRect := ui.Rect{X: colX, Y: yAbs, W: ghostW, H: ghostH}
						p.Fill(ghostRect, tok.Surface.Alpha(0.88), float32(tok.ControlRadius))
						p.StrokeDashed(ghostRect, tok.Accent, float32(tok.ControlRadius), 1.5)
						timeLbl := formatClockHHMM(ex.weekTimedDrag.hoverStartMin)
						pillW := gutterW - 8
						pillH := float32(20)
						pillY := max(r.Y, yAbs-pillH*0.5)
						p.Fill(ui.Rect{X: r.X + 4, Y: pillY, W: pillW, H: pillH}, tok.Accent, float32(tok.ControlRadius))
						fontPx := float32(tok.TextMeta)
						lblLayout := c.ShapeText(timeLbl, style.Of(style.FontSize(fontPx), style.FontFeatures("tnum")), pillW)
						p.Text(lblLayout, r.X+8, pillY+(pillH-fontPx)*0.35, tok.AccentText)
						if ghostW > 24 {
							titleLbl := c.ShapeText(timeLbl+" · "+ex.weekTimedDrag.exp.Title, style.Of(style.FontSize(fontPx), style.FontFeatures("tnum")), ghostW-8)
							p.Text(titleLbl, colX+4, yAbs+4, tok.Text)
						}
					}
					return
				}
				if s.weekUntimedDrag.active && s.weekUntimedDrag.moved && s.weekUntimedDrag.hoverValid {
					gridW := r.W - gutterW
					if gridW > 0 {
						colW := gridW / 7.0
						colX := r.X + gutterW + float32(s.weekUntimedDrag.hoverDay)*colW + float32(tok.Spacing4)*0.5
						ghostW := colW - float32(tok.Spacing4)
						yAbs := r.Y + s.weekUntimedDrag.hoverLineY
						ghostH := rowH * 0.5
						if s.weekUntimedDrag.exp.DurationMin > 30 {
							ghostH = (float32(s.weekUntimedDrag.exp.DurationMin) / 60.0) * rowH
						}
						if yAbs+ghostH > r.Y+r.H {
							ghostH = max(rowH*0.5, (r.Y+r.H)-yAbs)
						}
						ghostRect := ui.Rect{X: colX, Y: yAbs, W: ghostW, H: ghostH}
						p.Fill(ghostRect, tok.Surface.Alpha(0.88), float32(tok.ControlRadius))
						p.StrokeDashed(ghostRect, tok.Accent, float32(tok.ControlRadius), 1.5)
						timeLbl := formatClockHHMM(s.weekUntimedDrag.hoverMins)
						pillW := gutterW - float32(tok.Spacing8)
						pillH := float32(tok.Spacing20)
						pillX := r.X + float32(tok.Spacing4)
						pillY := yAbs - pillH*0.5
						if pillY < r.Y {
							pillY = r.Y
						}
						p.Fill(ui.Rect{X: pillX, Y: pillY, W: pillW, H: pillH}, tok.Accent, float32(tok.ControlRadius))
						fontPx := float32(tok.TextMeta)
						lblLayout := c.ShapeText(timeLbl, style.Of(style.FontSize(fontPx), style.FontFeatures("tnum")), pillW)
						p.Text(lblLayout, pillX+float32(tok.Spacing4), pillY+(pillH-fontPx)*0.35, tok.AccentText)
						if ghostW > 24 {
							titleLbl := c.ShapeText(timeLbl+" · "+s.weekUntimedDrag.exp.Title, style.Of(style.FontSize(fontPx), style.FontFeatures("tnum")), ghostW-float32(tok.Spacing8))
							p.Text(titleLbl, colX+float32(tok.Spacing4), yAbs+float32(tok.Spacing4), tok.Text)
						}
					}
					return
				}
				if s.AnyModalOpen() || !s.weekHoverOn || s.weekHoverY < 0 || s.weekHoverY > totalGridH {
					return
				}
				totalMins, snapped, lineY := weekGridYToMinutes(s.weekHoverY, rowH, startHr, endHr)
				timeLbl := fmt.Sprintf("%02d:%02d", totalMins/60, totalMins%60)
				yAbs := r.Y + lineY
				lineRect := ui.Rect{X: r.X + gutterW, Y: yAbs - 0.75, W: r.W - gutterW, H: 1.5}
				p.Fill(lineRect, tok.Accent.Alpha(0.75), 0)
				dotR := float32(3)
				if snapped {
					dotR = 4
				}
				p.Fill(ui.Rect{X: r.X + gutterW - dotR, Y: yAbs - dotR, W: dotR * 2, H: dotR * 2}, tok.Accent, dotR)
				pillW := gutterW - float32(tok.Spacing8)
				pillH := float32(tok.Spacing20)
				pillX := r.X + float32(tok.Spacing4)
				pillY := yAbs - pillH*0.5
				if pillY < r.Y {
					pillY = r.Y
				}
				p.Fill(ui.Rect{X: pillX, Y: pillY, W: pillW, H: pillH}, tok.Accent, float32(tok.ControlRadius))
				fontPx := float32(tok.TextMeta)
				lblLayout := c.ShapeText(timeLbl, style.Of(style.FontSize(fontPx), style.FontFeatures("tnum")), pillW)
				p.Text(lblLayout, pillX+float32(tok.Spacing4), pillY+(pillH-fontPx)*0.35, tok.AccentText)
			})
			if wkBounds.ShowLateRail {
				s.renderCalendarFoldRail(tok, "wk-fold-late", "☾ 22–24", false, func() {
					ex.expandWeek24h = true
					s.Invalidate()
				})
			} else if ex.expandWeek24h && !wkBounds.HasLateSteps {
				s.renderCalendarFoldRail(tok, "wk-fold-collapse-bot", "☾ 22–24 · 收起", true, func() {
					ex.expandWeek24h = false
					s.Invalidate()
				})
			}
		})
		s.renderSlotSchedulePopover(tok)
	})
}

func weekExperimentActionSummary(exp ExperimentItem, ymd string) (handsOnMin, waitMin int) {
	for _, st := range exp.DaySteps {
		if resolveDayStepDateYMD(exp.Date, st) != ymd || !st.HasDuration || st.DurationMin <= 0 {
			continue
		}
		if normalizeStepActionKind(st.ActionKind) == "wait" {
			waitMin += st.DurationMin
		} else {
			handsOnMin += st.DurationMin
		}
	}
	return handsOnMin, waitMin
}

func renderWeekProportionalAccentBar(tok theme.Tokens, exp ExperimentItem, ymd string, bar style.Color, startMin, endMin float32) {
	stripe := ui.Box().Style(
		style.Width(float32(tok.Spacing4)*0.75),
		style.Height(style.Fill),
		style.Radius(float32(tok.PillRadius)),
		style.NoShrink(true),
	)
	stripe.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= 0 {
			return
		}
		rad := r.W * 0.5
		if len(exp.DaySteps) > 0 && endMin > startMin {
			span := endMin - startMin
			hasMapped := false
			for _, st := range exp.DaySteps {
				if resolveDayStepDateYMD(exp.Date, st) != ymd || !st.HasDuration || st.DurationMin <= 0 {
					continue
				}
				sm, ok := resolveDayStepStartMin(st)
				if !ok {
					continue
				}
				if !hasMapped {
					p.Fill(r, bar.Alpha(0.20), rad)
					hasMapped = true
				}
				f0 := (float32(sm) - startMin) / span
				f1 := (float32(sm+st.DurationMin) - startMin) / span
				if f0 < 0 {
					f0 = 0
				}
				if f1 > 1 {
					f1 = 1
				}
				if f1 <= f0 {
					continue
				}
				col := bar
				if normalizeStepActionKind(st.ActionKind) == "wait" {
					col = bar.Alpha(0.32)
				}
				sy := r.Y + f0*r.H
				sh := (f1 - f0) * r.H
				if sh < 2 {
					sh = 2
				}
				p.Fill(ui.Rect{X: r.X, Y: sy, W: r.W, H: sh}, col, rad)
			}
			if hasMapped {
				return
			}
		}
		if normalizeStepActionKind(exp.ActionKind) == "wait" {
			p.Fill(r, bar.Alpha(0.35), rad)
			return
		}
		p.Fill(r, bar, rad)
	})
}

func filterAllDayExps(exps []ExperimentItem) []ExperimentItem {
	return filterAllDayExpsForDate(exps, "")
}

func filterAllDayExpsForDate(exps []ExperimentItem, ymd string) []ExperimentItem {
	var out []ExperimentItem
	for _, exp := range exps {
		targetYMD := ymd
		if targetYMD == "" {
			targetYMD = exp.Date
		}
		if _, timed := experimentIsTimedOnDate(exp, targetYMD); !timed {
			out = append(out, exp)
		}
	}
	return out
}

const (
	weekAllDayMaxVisibleRows = 3
	weekAllDayMaxDirectRows  = 2
)

type weekAllDayPopState struct {
	open bool
	key  string
}

var weekAllDayPopStates weakShellMap[*weekAllDayPopState]

// CalendarExtraCallbacks carries optional Wave-2 calendar actions stored via
// weakShellMap so Shell struct remains decoupled from feature extensions.
type CalendarExtraCallbacks struct {
	OnAppendStep         func(relPath, title, dateYMD, atHHMM string, durationMin int, mode string) error
	OnCreateNamedForSlot func(folderRel, title, dateYMD, startHHMM string) string
	ListFolders          func() []string
}

type weekTimedDragState struct {
	active            bool
	moved             bool
	suppressNextClick bool
	exp               ExperimentItem
	srcYMD            string
	startWin          ui.Point
	curWin            ui.Point
	origStartMin      int
	origDurMin        int
	hoverValid        bool
	hoverDay          int
	hoverYMD          string
	hoverStartMin     int
	hoverLineY        float32
}

type blankRangeDragState struct {
	active      bool
	moved       bool
	pressClicks int
	surface     string // "week" | "day"
	ymd         string
	dayIdx      int
	laneIdx     int
	laneRelPath string
	startWin    ui.Point
	curWin      ui.Point
	startLocalY float32
	curLocalY   float32
	startMin    int
	endMin      int
}

type slotSchedulePopoverState struct {
	open      bool
	surface   string // "week" | "day"
	ymd       string
	startMin  int
	endMin    int
	durMin    int
	dest      int // 0=append <step>, 1=schedule untimed exp, 2=new named experiment
	targetRel string
	stepTitle string
	stepMode  string // "hands_on" | "wait"
	newFolder string
	newTitle  string
	errMsg    string
}

type calendarExtraState struct {
	callbacks         CalendarExtraCallbacks
	expandWeek24h     bool
	expandDay24h      bool
	expandRight24h    bool
	weekTimedDrag     weekTimedDragState
	blankRangeDrag    blankRangeDragState
	lastBlankClickAt  time.Time
	lastBlankClickPos ui.Point
	slotPopover       slotSchedulePopoverState
	dayGutterRepaint  func()
}

var calendarExtraStates weakShellMap[*calendarExtraState]

func (s *Shell) calExtra() *calendarExtraState {
	if s == nil {
		return &calendarExtraState{}
	}
	if st, ok := calendarExtraStates.get(s); ok && st != nil {
		return st
	}
	st := &calendarExtraState{}
	calendarExtraStates.set(s, st)
	return st
}

// SetCalendarExtraCallbacks registers Wave-2 calendar callbacks (append step,
// create named experiment in explicit folder, list folders) without mutating Shell.
func (s *Shell) SetCalendarExtraCallbacks(cb CalendarExtraCallbacks) {
	if s == nil {
		return
	}
	s.calExtra().callbacks = cb
}

type dayHourBounds struct {
	StartHr       int
	EndHr         int
	HasEarlySteps bool
	HasLateSteps  bool
	ShowEarlyRail bool
	ShowLateRail  bool
}

// resolveDayHourBounds returns the adaptive visual hour window.
// Default window is 07:00–22:00 (inclusive hour rows 7..22) and expands seamlessly
// to cover ANY <07:00 early or >=22:00 late/overnight items — ZERO silent drops.
func resolveDayHourBounds(minStartMin, maxEndMin int, hasItems, expandFull24h bool) dayHourBounds {
	if expandFull24h {
		return dayHourBounds{
			StartHr:       0,
			EndHr:         23,
			HasEarlySteps: hasItems && minStartMin < 7*60,
			HasLateSteps:  hasItems && maxEndMin > 22*60,
			ShowEarlyRail: false,
			ShowLateRail:  false,
		}
	}
	b := dayHourBounds{
		StartHr:       dayViewStartHr,
		EndHr:         dayViewEndHr,
		HasEarlySteps: hasItems && minStartMin < dayViewStartHr*60,
		HasLateSteps:  hasItems && maxEndMin > dayViewEndHr*60,
	}
	if b.HasEarlySteps {
		sh := minStartMin / 60
		if sh < 0 {
			sh = 0
		}
		if sh < b.StartHr {
			b.StartHr = sh
		}
	}
	if b.HasLateSteps {
		eh := (maxEndMin - 1) / 60
		if maxEndMin >= 24*60 || eh >= 23 {
			eh = 23
		}
		if eh > b.EndHr {
			b.EndHr = eh
		}
	}
	b.ShowEarlyRail = !b.HasEarlySteps && b.StartHr > 0
	b.ShowLateRail = !b.HasLateSteps && b.EndHr < 23
	return b
}

func formatSlotRangeHeader(startMin, endMin int) string {
	dur := endMin - startMin
	if dur < 0 {
		dur = 0
	}
	return fmt.Sprintf("%s ━━━ %s · %dm", formatClockHHMM(startMin), formatClockHHMM(endMin), dur)
}

func (s *Shell) renderCalendarFoldRail(tok theme.Tokens, key, label string, expanded bool, onToggle func()) {
	bg := tok.Elevated.Alpha(0.55)
	if expanded {
		bg = tok.Fill2.Alpha(0.7)
	}
	btn := ui.ButtonBase().Key(key).Label(label).Style(
		style.Width(style.Fill),
		style.Height(dayFoldRailH),
		style.Padding(0, float32(tok.Spacing12)),
		style.Background(bg),
		style.Hover(style.Background(tok.GhostHover)),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.BorderWidth(0),
		style.Cursor(style.CursorPointer),
		style.NoShrink(true),
	)
	btn.Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(6)).Children(func() {
			ui.Box().Style(style.Width(18), style.Height(1), style.Background(tok.BorderStrong.Alpha(0.4)))
			ui.Text(label).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.FontFeatures("tnum"),
				style.TextColor(tok.TextMuted),
				style.SingleLine(true),
			)
			ui.Box().Style(style.Width(18), style.Height(1), style.Background(tok.BorderStrong.Alpha(0.4)))
		})
	})
	btn.OnClick(onToggle)
}

func (s *Shell) openSlotSchedulePopover(surface, ymd string, startMin, endMin int, preferredRel string) {
	ex := s.calExtra()
	if endMin <= startMin {
		endMin = min(24*60, startMin+60)
	}
	targetRel := strings.TrimSpace(preferredRel)
	if targetRel == "" {
		for _, exp := range s.resolvedExperiments() {
			if exp.IsDerivedStep {
				continue
			}
			rel := firstNonEmptyStr(exp.FilePath, exp.DesignID)
			if rel != "" {
				targetRel = rel
				break
			}
		}
	}
	dest := 0
	if targetRel == "" {
		dest = 2
	}
	folder := ""
	if ex.callbacks.ListFolders != nil {
		if list := ex.callbacks.ListFolders(); len(list) > 0 {
			folder = list[0]
		}
	}
	ex.slotPopover = slotSchedulePopoverState{
		open:      true,
		surface:   surface,
		ymd:       ymd,
		startMin:  startMin,
		endMin:    endMin,
		durMin:    endMin - startMin,
		dest:      dest,
		targetRel: targetRel,
		stepTitle: "",
		stepMode:  "hands_on",
		newFolder: folder,
		newTitle:  "",
		errMsg:    "",
	}
	if s.pool != nil {
		s.pool.Bool("cal-slot-popover-open", &ex.slotPopover.open).Set(true)
		s.pool.String("cal-slot-step-title", &ex.slotPopover.stepTitle).Set("")
		s.pool.String("cal-slot-new-title", &ex.slotPopover.newTitle).Set("")
	}
	s.Invalidate()
}

func (s *Shell) renderSlotSchedulePopover(tok theme.Tokens) {
	ex, ok := calendarExtraStates.get(s)
	if !ok || ex == nil || !ex.slotPopover.open {
		return
	}
	sp := &ex.slotPopover
	openSig := s.signalPool().Bool("cal-slot-popover-open", &sp.open)
	stepTitleSig := s.signalPool().String("cal-slot-step-title", &sp.stepTitle)
	newTitleSig := s.signalPool().String("cal-slot-new-title", &sp.newTitle)

	allExps := s.resolvedExperiments()
	seenExp := make(map[string]bool)
	var existingExps []ExperimentItem
	var untimedExps []ExperimentItem
	for _, exp := range allExps {
		if exp.IsDerivedStep {
			continue
		}
		rel := firstNonEmptyStr(exp.FilePath, exp.DesignID)
		if rel == "" || seenExp[rel] {
			continue
		}
		seenExp[rel] = true
		existingExps = append(existingExps, exp)
		if !exp.StartTimeSet || exp.StartHour <= 0 {
			untimedExps = append(untimedExps, exp)
		}
	}

	headerRange := formatSlotRangeHeader(sp.startMin, sp.endMin)
	startHHMM := formatClockHHMM(sp.startMin)

	ui.Box().Key("cal-slot-popover").Children(func() {
		components.Dialog(openSig, func(panel ui.Element) {
			panel.Label("安排时间段").Style(
				style.Width(420),
				style.Padding(float32(tok.Spacing16)),
				style.Radius(float32(tok.DialogRadius)),
				style.Background(tok.Surface),
				style.BorderWidth(1),
				style.BorderColor(tok.Border),
				style.Gap(float32(tok.Spacing12)),
			)
			panel.Children(func() {
				// Header: 10:00 ━━━ 11:30 · 90m
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
					ui.Text(headerRange).Style(
						style.FontSize(float32(tok.TextSection)),
						style.FontWeight(style.Semibold),
						style.FontFeatures("tnum"),
						style.TextColor(tok.Text),
					)
					ui.Text(sp.ymd).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.FontFeatures("tnum"),
						style.TextColor(tok.TextMuted),
					)
				})

				// 3 clean destination tabs
				ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
					dests := []struct {
						id    int
						label string
					}{
						{0, "追加步骤"},
						{1, "排入待定时"},
						{2, "新建实验"},
					}
					for _, d := range dests {
						d := d
						v := components.ButtonSecondary
						if sp.dest == d.id {
							v = components.ButtonPrimary
						}
						components.Button(d.label, v).Key(fmt.Sprintf("cal-slot-dest-%d", d.id)).OnClick(func() {
							sp.dest = d.id
							sp.errMsg = ""
							s.Invalidate()
						})
					}
				})

				switch sp.dest {
				case 0: // Append <step> to existing experiment
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
						if len(existingExps) == 0 {
							ui.Text("当前暂无可追加步骤的实验，可切换至「新建实验」").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						} else {
							ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing4))).Children(func() {
								limit := len(existingExps)
								if limit > 8 {
									limit = 8
								}
								for _, exp := range existingExps[:limit] {
									exp := exp
									rel := firstNonEmptyStr(exp.FilePath, exp.DesignID)
									v := components.ButtonSecondary
									if sp.targetRel == rel {
										v = components.ButtonPrimary
									}
									components.Button(firstNonEmptyStr(exp.Title, rel), v).Key("cal-slot-exp-"+rel).OnClick(func() {
										sp.targetRel = rel
										sp.errMsg = ""
										s.Invalidate()
									})
								}
							})
							components.TextBox(stepTitleSig, components.TextBoxOptions{Placeholder: "步骤名称（如：加样混匀）"}).Key("cal-slot-step-input")
							ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
								for _, m := range []struct {
									id    string
									label string
								}{
									{"hands_on", "人工操作"},
									{"wait", "等待"},
								} {
									m := m
									v := components.ButtonSecondary
									if sp.stepMode == m.id {
										v = components.ButtonPrimary
									}
									components.Button(m.label, v).Key("cal-slot-mode-"+m.id).OnClick(func() {
										sp.stepMode = m.id
										s.Invalidate()
									})
								}
							})
						}
					})
				case 1: // Schedule an untimed experiment
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
						if len(untimedExps) == 0 {
							ui.Text("当前无待定时实验").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						} else {
							limit := len(untimedExps)
							if limit > 8 {
								limit = 8
							}
							for _, exp := range untimedExps[:limit] {
								exp := exp
								rel := firstNonEmptyStr(exp.FilePath, exp.DesignID)
								btn := components.Button(firstNonEmptyStr(exp.Title, rel), components.ButtonSecondary).Key("cal-slot-untimed-" + rel)
								btn.OnClick(func() {
									sp.open = false
									openSig.Set(false)
									s.applyWeekSetStartTime(exp, exp.Date, sp.ymd, sp.startMin)
								})
							}
						}
					})
				case 2: // New experiment (explicit folder + title)
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
						folders := []string{""}
						if ex.callbacks.ListFolders != nil {
							if list := ex.callbacks.ListFolders(); len(list) > 0 {
								folders = list
							}
						}
						ui.Text("目标文件夹").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing4))).Children(func() {
							limit := len(folders)
							if limit > 8 {
								limit = 8
							}
							for _, f := range folders[:limit] {
								f := f
								lbl := f
								if lbl == "" {
									lbl = "根目录"
								}
								v := components.ButtonSecondary
								if sp.newFolder == f {
									v = components.ButtonPrimary
								}
								components.Button(lbl, v).Key("cal-slot-folder-"+lbl).OnClick(func() {
									sp.newFolder = f
									s.Invalidate()
								})
							}
						})
						ui.Text("实验标题").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						components.TextBox(newTitleSig, components.TextBoxOptions{Placeholder: "请输入实验标题"}).Key("cal-slot-title-input")
					})
				}

				if sp.errMsg != "" {
					ui.Text(sp.errMsg).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.DangerText))
				}

				ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
					components.Button("取消", components.ButtonSecondary).Key("cal-slot-cancel").OnClick(func() {
						sp.open = false
						sp.errMsg = ""
						openSig.Set(false)
						s.Invalidate()
					})
					if sp.dest != 1 {
						components.Button("确认安排", components.ButtonPrimary).Key("cal-slot-confirm").OnClick(func() {
							if sp.dest == 0 {
								if strings.TrimSpace(sp.targetRel) == "" {
									sp.errMsg = "请选择目标实验"
									s.Invalidate()
									return
								}
								title := strings.TrimSpace(stepTitleSig.Peek())
								if title == "" {
									title = "实验步骤"
								}
								if ex.callbacks.OnAppendStep != nil {
									if err := ex.callbacks.OnAppendStep(sp.targetRel, title, sp.ymd, startHHMM, sp.durMin, sp.stepMode); err != nil {
										sp.errMsg = err.Error()
										s.Invalidate()
										return
									}
								}
								sp.open = false
								openSig.Set(false)
								s.Invalidate()
								return
							}
							title := strings.TrimSpace(newTitleSig.Peek())
							if title == "" {
								sp.errMsg = "请输入实验标题"
								s.Invalidate()
								return
							}
							if ex.callbacks.OnCreateNamedForSlot != nil {
								ex.callbacks.OnCreateNamedForSlot(sp.newFolder, title, sp.ymd, startHHMM)
							}
							sp.open = false
							openSig.Set(false)
							s.Invalidate()
						})
					}
				})
			})
		})
	})
}

func clampFloat32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (s *Shell) weekAllDayPopState() *weekAllDayPopState {
	if s == nil {
		return &weekAllDayPopState{}
	}
	if st, ok := weekAllDayPopStates.get(s); ok && st != nil {
		return st
	}
	st := &weekAllDayPopState{}
	weekAllDayPopStates.set(s, st)
	return st
}

func (s *Shell) weekAllDayPopoverOpen() bool {
	if s == nil {
		return false
	}
	st, ok := weekAllDayPopStates.get(s)
	return ok && st != nil && st.open
}

func (s *Shell) closeWeekAllDayPopover() {
	if s == nil {
		return
	}
	st, ok := weekAllDayPopStates.get(s)
	if !ok || st == nil {
		return
	}
	st.open = false
	if s.pool != nil {
		s.pool.Bool("wk-allday-pop-open", &st.open).Set(false)
	}
}

type weekAllDayPillKind int

const (
	weekAllDayPillExp weekAllDayPillKind = iota
	weekAllDayPillEvent
	weekAllDayPillVivariumSummary
	weekAllDayPillHarvestSummary
	weekAllDayPillReagentSummary
	weekAllDayPillOverflow
)

type weekAllDayPill struct {
	Kind     weekAllDayPillKind
	Key      string
	Label    string
	Count    int
	Severity schedule.Severity
	AllDone  bool
	Exp      ExperimentItem
	Event    schedule.Event
}

type weekAllDayLayout struct {
	Pills       []weekAllDayPill
	VivariumEvs []schedule.Event
	HarvestEvs  []schedule.Event
	ReagentEvs  []schedule.Event
	OtherEvs    []schedule.Event
	HiddenCount int
}

func scheduleSeverityRank(sev schedule.Severity) int {
	switch sev {
	case schedule.SeverityDanger:
		return 4
	case schedule.SeverityWarning:
		return 3
	case schedule.SeveritySuccess:
		return 2
	default:
		return 1
	}
}

func worstSeverityAndDone(evs []schedule.Event) (schedule.Severity, bool) {
	if len(evs) == 0 {
		return schedule.SeverityInfo, false
	}
	best := evs[0].Severity
	allDone := evs[0].Done
	for _, ev := range evs[1:] {
		if scheduleSeverityRank(ev.Severity) > scheduleSeverityRank(best) {
			best = ev.Severity
		}
		if !ev.Done {
			allDone = false
		}
	}
	return best, allDone
}

// buildWeekAllDayLayout caps each day column in the Week View all-day strip to
// at most 3 compact rows (<= 92px): direct items when total <= 2, or compact
// domain summary pills ("动物房 · N 项" / "试剂 · N 项") plus "+ N 项" overflow.
func buildWeekAllDayLayout(ymd string, allDayExps []ExperimentItem, domEvs []schedule.Event) weekAllDayLayout {
	var layout weekAllDayLayout
	total := len(allDayExps) + len(domEvs)
	if total == 0 {
		return layout
	}
	for _, ev := range domEvs {
		switch ev.Domain {
		case schedule.DomainVivarium:
			layout.VivariumEvs = append(layout.VivariumEvs, ev)
		case schedule.DomainReagent:
			if isHarvestCryoEvent(ev) {
				layout.HarvestEvs = append(layout.HarvestEvs, ev)
			} else {
				layout.ReagentEvs = append(layout.ReagentEvs, ev)
			}
		default:
			layout.OtherEvs = append(layout.OtherEvs, ev)
		}
	}

	if total <= weekAllDayMaxDirectRows {
		for _, exp := range allDayExps {
			layout.Pills = append(layout.Pills, weekAllDayPill{
				Kind:  weekAllDayPillExp,
				Key:   "wk-allday-" + exp.ID,
				Label: exp.Title,
				Count: 1,
				Exp:   exp,
			})
		}
		for _, ev := range domEvs {
			layout.Pills = append(layout.Pills, weekAllDayPill{
				Kind:     weekAllDayPillEvent,
				Key:      "cal-dom-" + ev.ID,
				Label:    ev.Title,
				Count:    1,
				Severity: ev.Severity,
				AllDone:  ev.Done,
				Event:    ev,
			})
		}
		return layout
	}

	var expPills []weekAllDayPill
	for _, exp := range allDayExps {
		expPills = append(expPills, weekAllDayPill{
			Kind:  weekAllDayPillExp,
			Key:   "wk-allday-" + exp.ID,
			Label: exp.Title,
			Count: 1,
			Exp:   exp,
		})
	}

	var summaryPills []weekAllDayPill
	var singleDomPills []weekAllDayPill

	if len(layout.VivariumEvs) >= 2 {
		sev, allDone := worstSeverityAndDone(layout.VivariumEvs)
		summaryPills = append(summaryPills, weekAllDayPill{
			Kind:     weekAllDayPillVivariumSummary,
			Key:      "wk-allday-sum-viv-" + ymd,
			Label:    fmt.Sprintf("动物房 · %d 项", len(layout.VivariumEvs)),
			Count:    len(layout.VivariumEvs),
			Severity: sev,
			AllDone:  allDone,
		})
	} else if len(layout.VivariumEvs) == 1 {
		ev := layout.VivariumEvs[0]
		singleDomPills = append(singleDomPills, weekAllDayPill{
			Kind:     weekAllDayPillEvent,
			Key:      "cal-dom-" + ev.ID,
			Label:    ev.Title,
			Count:    1,
			Severity: ev.Severity,
			AllDone:  ev.Done,
			Event:    ev,
		})
	}

	if len(layout.HarvestEvs) >= 2 {
		sev, allDone := worstSeverityAndDone(layout.HarvestEvs)
		summaryPills = append(summaryPills, weekAllDayPill{
			Kind:     weekAllDayPillHarvestSummary,
			Key:      "wk-allday-sum-harv-" + ymd,
			Label:    fmt.Sprintf("取材冻存 · %d 项", len(layout.HarvestEvs)),
			Count:    len(layout.HarvestEvs),
			Severity: sev,
			AllDone:  allDone,
		})
	} else if len(layout.HarvestEvs) == 1 {
		ev := layout.HarvestEvs[0]
		singleDomPills = append(singleDomPills, weekAllDayPill{
			Kind:     weekAllDayPillEvent,
			Key:      "cal-dom-" + ev.ID,
			Label:    calendarEventDisplayTitle(ev),
			Count:    1,
			Severity: ev.Severity,
			AllDone:  ev.Done,
			Event:    ev,
		})
	}

	if len(layout.ReagentEvs) >= 2 {
		sev, allDone := worstSeverityAndDone(layout.ReagentEvs)
		summaryPills = append(summaryPills, weekAllDayPill{
			Kind:     weekAllDayPillReagentSummary,
			Key:      "wk-allday-sum-reag-" + ymd,
			Label:    fmt.Sprintf("试剂 · %d 项", len(layout.ReagentEvs)),
			Count:    len(layout.ReagentEvs),
			Severity: sev,
			AllDone:  allDone,
		})
	} else if len(layout.ReagentEvs) == 1 {
		ev := layout.ReagentEvs[0]
		singleDomPills = append(singleDomPills, weekAllDayPill{
			Kind:     weekAllDayPillEvent,
			Key:      "cal-dom-" + ev.ID,
			Label:    ev.Title,
			Count:    1,
			Severity: ev.Severity,
			AllDone:  ev.Done,
			Event:    ev,
		})
	}

	for _, ev := range layout.OtherEvs {
		singleDomPills = append(singleDomPills, weekAllDayPill{
			Kind:     weekAllDayPillEvent,
			Key:      "cal-dom-" + ev.ID,
			Label:    ev.Title,
			Count:    1,
			Severity: ev.Severity,
			AllDone:  ev.Done,
			Event:    ev,
		})
	}

	candidateCount := len(expPills) + len(summaryPills) + len(singleDomPills)
	if candidateCount <= weekAllDayMaxVisibleRows {
		layout.Pills = append(layout.Pills, expPills...)
		layout.Pills = append(layout.Pills, summaryPills...)
		layout.Pills = append(layout.Pills, singleDomPills...)
		return layout
	}

	// Overflow: keep up to 2 high-signal rows (prioritizing domain summary pills
	// that compress many events, then direct experiments, then single domain items)
	// plus 1 compact "+ N 项" pill.
	budget := weekAllDayMaxDirectRows
	covered := 0
	for _, p := range summaryPills {
		if budget == 0 {
			break
		}
		layout.Pills = append(layout.Pills, p)
		covered += p.Count
		budget--
	}
	for _, p := range expPills {
		if budget == 0 {
			break
		}
		layout.Pills = append(layout.Pills, p)
		covered += p.Count
		budget--
	}
	for _, p := range singleDomPills {
		if budget == 0 {
			break
		}
		layout.Pills = append(layout.Pills, p)
		covered += p.Count
		budget--
	}
	hidden := total - covered
	if hidden > 0 {
		layout.HiddenCount = hidden
		layout.Pills = append(layout.Pills, weekAllDayPill{
			Kind:  weekAllDayPillOverflow,
			Key:   "wk-allday-more-" + ymd,
			Label: fmt.Sprintf("+ %d 项", hidden),
			Count: hidden,
		})
	}
	return layout
}

func (s *Shell) renderWeekAllDayPill(tok theme.Tokens, ymd string, pill weekAllDayPill, allDayExps []ExperimentItem, domEvs []schedule.Event, layout weekAllDayLayout, days []time.Time, gutterW, rowH float32, startHr, endHr int) {
	switch pill.Kind {
	case weekAllDayPillExp:
		exp := pill.Exp
		_, accent, _ := experimentPillColors(tok, exp)
		pillBg := tok.Surface.Alpha(0.86)
		pillHover := tok.Surface
		dashCol := tok.BorderStrong.Alpha(0.55)
		if tok.Dark {
			pillBg = tok.Fill2
			pillHover = tok.Fill3
			dashCol = tok.BorderStrong.Alpha(0.75)
		}
		displayTitle := formatCompactWeekTitle(exp)
		pillBtn := ui.ButtonBase().Key(pill.Key).Label(exp.Title).Style(
			style.Width(style.Fill),
			style.Justify(style.Start),
			style.Padding(float32(tok.Spacing4)*0.35, float32(tok.Spacing4)),
			style.Radius(float32(tok.ControlRadius)),
			style.Background(pillBg),
			style.Hover(style.Background(pillHover)),
			style.Cursor(style.CursorGrab),
		)
		pillBtn.Draw(func(p *ui.Painter, r ui.Rect) {
			p.StrokeDashed(r, dashCol, float32(tok.ControlRadius), 1)
		})
		pillBtn.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Box().Style(
					style.Width(float32(tok.Spacing4)*1.5),
					style.Height(float32(tok.Spacing4)*1.5),
					style.Radius(float32(tok.PillRadius)),
					style.Background(accent),
					style.NoShrink(true),
				)
				ui.Text(displayTitle).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.Text),
					style.SingleLine(true),
					style.Ellipsis("…"),
					style.Grow(1),
					style.MinWidth(0),
				)
			})
		})
		components.Tooltip(pillBtn, exp.Title+"\n待定时 · 向下拖入时间轴以设定开始时间")
		resolveDropTarget := func(winPt ui.Point) (dIdx int, targetYMD string, mins int, lineY float32, ok bool) {
			ab := s.weekAxisBounds
			gridW := ab.W - gutterW
			if gridW <= 0 || ab.H <= 0 || len(days) != 7 {
				return 0, "", 0, 0, false
			}
			if winPt.X < ab.X+gutterW || winPt.X > ab.X+ab.W || winPt.Y < ab.Y || winPt.Y > ab.Y+ab.H {
				return 0, "", 0, 0, false
			}
			dIdx = int((winPt.X - (ab.X + gutterW)) / (gridW / 7.0))
			if dIdx < 0 {
				dIdx = 0
			}
			if dIdx > 6 {
				dIdx = 6
			}
			targetYMD = days[dIdx].Format("2006-01-02")
			mins, lineY = snapWeekDropMinutes30(winPt.Y-ab.Y, rowH, startHr, endHr)
			return dIdx, targetYMD, mins, lineY, true
		}
		pillBtn.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button == 0 {
					s.weekUntimedDrag = weekUntimedDragState{
						active:   true,
						exp:      exp,
						srcYMD:   ymd,
						startWin: ev.Window,
						curWin:   ev.Window,
					}
				}
			case ui.PointerMove:
				if !s.weekUntimedDrag.active {
					return
				}
				s.weekUntimedDrag.curWin = ev.Window
				dx := ev.Window.X - s.weekUntimedDrag.startWin.X
				dy := ev.Window.Y - s.weekUntimedDrag.startWin.Y
				if dx*dx+dy*dy >= 16 {
					s.weekUntimedDrag.moved = true
				}
				if s.weekUntimedDrag.moved {
					if dIdx, tYMD, mins, lineY, ok := resolveDropTarget(ev.Window); ok {
						s.weekUntimedDrag.hoverValid = true
						s.weekUntimedDrag.hoverDay = dIdx
						s.weekUntimedDrag.hoverYMD = tYMD
						s.weekUntimedDrag.hoverMins = mins
						s.weekUntimedDrag.hoverLineY = lineY
					} else {
						s.weekUntimedDrag.hoverValid = false
					}
					if s.weekAxisRepaint != nil {
						s.weekAxisRepaint()
					}
				}
			case ui.PointerRelease:
				if !s.weekUntimedDrag.active {
					return
				}
				st := s.weekUntimedDrag
				s.weekUntimedDrag = weekUntimedDragState{}
				dx := ev.Window.X - st.startWin.X
				dy := ev.Window.Y - st.startWin.Y
				if st.moved || dx*dx+dy*dy >= 16 {
					if _, tYMD, mins, _, ok := resolveDropTarget(ev.Window); ok {
						s.applyWeekSetStartTime(st.exp, st.srcYMD, tYMD, mins)
						return
					}
					if st.hoverValid {
						s.applyWeekSetStartTime(st.exp, st.srcYMD, st.hoverYMD, st.hoverMins)
						return
					}
					s.Invalidate()
					return
				}
				s.closeWeekAllDayPopover()
				s.openExperiment(st.exp)
				s.Invalidate()
			case ui.PointerCancel:
				s.weekUntimedDrag = weekUntimedDragState{}
				s.Invalidate()
			}
		})
		rel := firstNonEmptyStr(exp.FilePath, exp.DesignID, exp.ID)
		kit.ContextMenu(pillBtn, tok, func(m *kit.Menu) {
			m.Item("打开").OnClick(func() {
				s.closeWeekAllDayPopover()
				s.openExperiment(exp)
				s.Invalidate()
			})
			if s.OnCalendarSetStartTime != nil || s.OnRescheduleExperiment != nil {
				m.Item("排到 09:00").OnClick(func() {
					s.closeWeekAllDayPopover()
					s.applyWeekSetStartTime(exp, ymd, ymd, 9*60)
					if s.OnCalendarSetStartTime == nil && s.OnRescheduleExperiment != nil && rel != "" {
						s.OnRescheduleExperiment(rel, ymd, "09:00")
						s.Invalidate()
					}
				})
			}
			if s.OnSetExperimentDate != nil && rel != "" {
				m.Item("清除排期日期").OnClick(func() {
					s.closeWeekAllDayPopover()
					s.OnSetExperimentDate(rel, "")
					s.Invalidate()
				})
			}
		})
	case weekAllDayPillEvent:
		s.renderDomainEventPill(tok, pill.Event)
	case weekAllDayPillVivariumSummary, weekAllDayPillHarvestSummary, weekAllDayPillReagentSummary, weekAllDayPillOverflow:
		bg := tok.Fill2
		bar := tok.BorderStrong
		fg := tok.Text
		var icon *ui.SVG
		switch pill.Kind {
		case weekAllDayPillVivariumSummary:
			bg, bar, fg = domainEventColors(tok, schedule.Event{
				Domain:   schedule.DomainVivarium,
				Severity: pill.Severity,
				Done:     pill.AllDone,
			})
			icon = lucide.PawPrint()
		case weekAllDayPillHarvestSummary:
			bg, bar, fg = domainEventColors(tok, schedule.Event{
				Domain:   schedule.DomainReagent,
				Severity: pill.Severity,
				Done:     pill.AllDone,
			})
			icon = lucide.Snowflake()
		case weekAllDayPillReagentSummary:
			bg, bar, fg = domainEventColors(tok, schedule.Event{
				Domain:   schedule.DomainReagent,
				Severity: pill.Severity,
				Done:     pill.AllDone,
			})
			icon = lucide.Package()
		}

		btn := ui.ButtonBase().Key(pill.Key).
			Label(pill.Label).
			Style(
				style.Width(style.Fill),
				style.Justify(style.Start),
				style.Padding(float32(tok.Spacing4)*0.35, float32(tok.Spacing4)),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(bg),
				style.Hover(style.Background(tok.ElementHover)),
				style.BorderWidth(0),
				style.Cursor(style.CursorPointer),
			)
		btn.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				if icon != nil {
					ui.Box().Style(style.Width(float32(tok.Spacing4)*0.75), style.Height(float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)*0.35), style.Background(bar), style.NoShrink(true))
					ui.Icon(icon).Style(style.Width(float32(tok.Spacing12)), style.Height(float32(tok.Spacing12)), style.TextColor(bar), style.NoShrink(true))
				}
				ui.Text(pill.Label).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.FontWeight(style.Medium),
					style.FontFeatures("tnum"),
					style.TextColor(fg),
					style.SingleLine(true),
					style.Ellipsis("…"),
					style.Grow(1),
					style.MinWidth(0),
				)
			})
		})

		st := s.weekAllDayPopState()
		popSig := s.signalPool().Bool("wk-allday-pop-open", &st.open)
		btn.OnClick(func() {
			nextOpen := !(st.key == pill.Key && st.open)
			st.key = pill.Key
			st.open = nextOpen
			popSig.Set(nextOpen)
			s.Invalidate()
		})
		if st.key == pill.Key {
			var popExps []ExperimentItem
			var popEvs []schedule.Event
			switch pill.Kind {
			case weekAllDayPillVivariumSummary:
				popEvs = layout.VivariumEvs
			case weekAllDayPillHarvestSummary:
				popEvs = layout.HarvestEvs
			case weekAllDayPillReagentSummary:
				popEvs = layout.ReagentEvs
			case weekAllDayPillOverflow:
				popExps = allDayExps
				popEvs = domEvs
			}
			components.Popover(btn, popSig, func(panel ui.Element) {
				s.renderDayPopover(panel, tok, ymd, popExps, popEvs)
			})
		}
	}
}

func formatMinutesCompact(min int) string {
	if min >= 24*60 {
		return fmt.Sprintf("%dd", (min+720)/1440)
	}
	if min < 60 {
		return fmt.Sprintf("%dm", min)
	}
	h := min / 60
	m := min % 60
	if m == 0 {
		return fmt.Sprintf("%dh", h)
	}
	return fmt.Sprintf("%dh%dm", h, m)
}

func (s *Shell) renderDayPopover(panel ui.Element, tok theme.Tokens, ymd string, exps []ExperimentItem, domEvs []schedule.Event) {
	c := ui.Current()
	dateLabel := ymd
	if t, err := time.ParseInLocation("2006-01-02", ymd, time.Local); err == nil {
		dateLabel = fmt.Sprintf("%d 月 %d 日（周%s）", t.Month(), t.Day(), weekdayCNShort(t.Weekday()))
	}
	totalItems := len(exps) + len(domEvs)

	popoverTitle := dateLabel + " · 实验安排"
	if len(domEvs) > 0 {
		popoverTitle = dateLabel + " · 综合日程"
	}

	panelW := float32(tok.Spacing48) * 9.6
	if vw := c.Size().Get().Width; vw > 0 && panelW > vw-float32(tok.Spacing24) {
		panelW = max(float32(tok.Spacing48)*5, vw-float32(tok.Spacing24))
	}
	panel.Label(popoverTitle).Style(
		style.Width(panelW),
		style.MaxHeight(float32(tok.Spacing48)*10.5),
		theme.AnchoredPopoverTransition(),
	)
	kit.ApplyElevation(panel, tok, kit.ElevationFloating)
	panel.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Icon(lucide.CalendarDays()).Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.TextColor(tok.Accent))
			ui.Text(popoverTitle).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
			kit.Badge(fmt.Sprintf("%d 项", totalItems), components.BadgeNeutral)
			components.Button("日视图", components.ButtonGhost).OnClick(func() {
				s.DayPopoverOpen = false
				s.closeWeekAllDayPopover()
				s.selectCalendarDate(ymd)
				s.CalendarCursor = ymd
				s.CalendarMode = 2
				s.Invalidate()
			})
		})

		if totalItems == 0 {
			ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(tok.InnerPanelRadius(tok.Spacing8)), style.Background(tok.Elevated), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("该日期暂无已安排实验、试剂提醒或动物房节点。").Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.TextMuted))
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					if s.OnCreateForDate != nil || s.OnCreate != nil {
						components.Button("＋ 在此日新建实验", components.ButtonPrimary).OnClick(func() {
							s.triggerCreateForDate(ymd)
							s.Invalidate()
						})
					}
					if s.OnCreateReagentForDate != nil {
						components.Button("+ 试剂购入", components.ButtonSecondary).OnClick(func() {
							s.DayPopoverOpen = false
							s.OnCreateReagentForDate(ymd)
							s.Invalidate()
						})
					}
					if s.OnCreateAnimalForDate != nil {
						components.Button("+ 动物入栏", components.ButtonSecondary).OnClick(func() {
							s.DayPopoverOpen = false
							s.OnCreateAnimalForDate(ymd)
							s.Invalidate()
						})
					}
				})
			})
			return
		}

		ui.ScrollView().Style(style.Width(style.Fill), style.MaxHeight(float32(tok.Spacing48)*9.0)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
				if len(exps) > 0 {
					ui.Textf("实验安排 (%d)", len(exps)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted))
					for _, exp := range exps {
						exp := exp
						s.renderAgendaExperimentRow(tok, exp)
					}
				}
				var harvestEvs, reagentEvs, animalEvs []schedule.Event
				for _, ev := range domEvs {
					if ev.Domain == schedule.DomainReagent {
						if isHarvestCryoEvent(ev) {
							harvestEvs = append(harvestEvs, ev)
						} else {
							reagentEvs = append(reagentEvs, ev)
						}
					} else if ev.Domain == schedule.DomainVivarium {
						animalEvs = append(animalEvs, ev)
					}
				}
				if len(harvestEvs) > 0 {
					ui.Textf("取材冻存 (%d)", len(harvestEvs)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted))
					for _, ev := range harvestEvs {
						s.renderAgendaDomainEventRow(tok, ev)
					}
				}
				if len(reagentEvs) > 0 {
					ui.Textf("试剂购入与效期 (%d)", len(reagentEvs)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted))
					for _, ev := range reagentEvs {
						s.renderAgendaDomainEventRow(tok, ev)
					}
				}
				if len(animalEvs) > 0 {
					ui.Textf("动物房节点 (%d)", len(animalEvs)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted))
					for _, ev := range animalEvs {
						s.renderAgendaDomainEventRow(tok, ev)
					}
				}
			})
		})

		if s.OnCreateForDate != nil || s.OnCreate != nil || s.OnCreateReagentForDate != nil || s.OnCreateAnimalForDate != nil {
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				if s.OnCreateForDate != nil || s.OnCreate != nil {
					components.Button("＋ 在此日新建实验", components.ButtonSecondary).OnClick(func() {
						s.triggerCreateForDate(ymd)
						s.Invalidate()
					})
				}
				if s.OnCreateReagentForDate != nil {
					components.Button("+ 登记试剂购入", components.ButtonGhost).OnClick(func() {
						s.DayPopoverOpen = false
						s.OnCreateReagentForDate(ymd)
						s.Invalidate()
					})
				}
				if s.OnCreateAnimalForDate != nil {
					components.Button("+ 登记动物入栏", components.ButtonGhost).OnClick(func() {
						s.DayPopoverOpen = false
						s.OnCreateAnimalForDate(ymd)
						s.Invalidate()
					})
				}
			})
		}
	})
}

func (s *Shell) renderAgendaDomainEventRow(tok theme.Tokens, ev schedule.Event) {
	_, _, fg := domainEventColors(tok, ev)
	tone := components.BadgeNeutral
	switch ev.Severity {
	case schedule.SeverityDanger:
		tone = components.BadgeDanger
	case schedule.SeverityWarning:
		tone = components.BadgeWarning
	case schedule.SeveritySuccess:
		tone = components.BadgeSuccess
	default:
		tone = components.BadgeAccent
	}
	dispTitle := calendarEventDisplayTitle(ev)
	badgeLabel := calendarEventBadgeLabel(ev)
	ui.Row().Key("agenda-dom-"+ev.ID).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
		mainBtn := ui.ButtonBase().Style(style.Grow(1), style.MinWidth(0), style.Justify(style.Start)).Label(dispTitle)
		mainBtn.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				geo.StatusGlyph(tok.Tokens, domainEventStatusGlyph(ev), geo.WithStatusSize(13), geo.WithStatusBoxSize(float32(tok.IconBoxSize)), geo.WithStatusLabel(badgeLabel))
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text(dispTitle).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(fg), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
						kit.Badge(badgeLabel, tone)
					})
					if ev.Subtitle != "" {
						ui.Text(ev.Subtitle).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
					}
				})
			})
		})
		mainBtn.OnClick(func() {
			if s.OnOpenScheduleEvent != nil {
				s.DayPopoverOpen = false
				s.OnOpenScheduleEvent(ev)
				s.Invalidate()
			}
		})
		if ev.MilestoneID != "" && s.OnToggleScheduleEventDone != nil {
			btnLbl := "✓ 完成"
			if ev.Done {
				btnLbl = "已完成"
			}
			components.Button(btnLbl, components.ButtonSecondary).OnClick(func() {
				s.OnToggleScheduleEventDone(ev)
				s.Invalidate()
			})
		}
	})
}

func (s *Shell) renderAgendaExperimentRow(tok theme.Tokens, exp ExperimentItem) {
	detailLine := exp.Summary
	switch exp.Stage {
	case StageDraft:
		hint := exp.GapHint
		if hint == "" {
			hint = "方案尚不完整"
		}
		detailLine = "缺口：" + hint
	case StageReady:
		if detailLine == "" {
			detailLine = "方案已就绪，可直接开始实验"
		}
	case StageInProgress:
		if detailLine == "" {
			detailLine = "实验进行中，进入运行台录入实测"
		}
	case StageCompleted:
		if detailLine == "" {
			detailLine = "实验已完成，可查阅记录并导出 PDF"
		}
	}

	ui.Row().Key("agenda-"+exp.ID).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
		mainBtn := ui.ButtonBase().Style(style.Grow(1), style.MinWidth(0), style.Justify(style.Start)).Label("打开 " + exp.Title)
		mainBtn.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				geo.StatusGlyph(tok.Tokens, stageStatusGlyph(exp.Stage), geo.WithStatusSize(13), geo.WithStatusBoxSize(float32(tok.IconBoxSize)), geo.WithStatusLabel(StageLabel(exp.Stage)))
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text(exp.Title).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
						components.Badge(StageLabel(exp.Stage), stageTone(exp.Stage))
					})
					ui.Text(detailLine).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
				})
			})
		})
		mainBtn.OnClick(func() {
			if exp.IsDerivedStep {
				s.dispatchOpenIntent(OpenExperimentIntent{
					FilePath: exp.FilePath,
					Title:    exp.Title,
					StepID:   exp.StepID,
					Mode:     OpenModeLab,
				})
			} else {
				s.openExperiment(exp)
			}
			s.Invalidate()
		})

		components.IconButton(lucide.Columns2(), "在右侧分屏中打开", components.ButtonGhost).OnClick(func() {
			s.openExperimentInSplit(exp)
			s.Invalidate()
		})

		if s.OnRescheduleExperiment != nil && exp.FilePath != "" && exp.Stage != StageCompleted {
			components.Button("调期", components.ButtonGhost).OnClick(func() {
				s.DayPopoverOpen = false
				s.rescheduleRelPath = exp.FilePath
				s.rescheduleTitle = exp.Title
				s.rescheduleDate = exp.Date
				if exp.StartHour > 0 {
					hr := int(exp.StartHour)
					mn := int((exp.StartHour-float32(hr))*60 + 0.5)
					s.rescheduleTime = fmt.Sprintf("%02d:%02d", hr, mn)
				} else {
					s.rescheduleTime = "09:00"
				}
				s.rescheduleOpen = true
				s.Invalidate()
			})
		}

		switch exp.Stage {
		case StageDraft:
			components.Button("继续设计", components.ButtonSecondary).OnClick(func() {
				s.openExperiment(exp)
				s.Invalidate()
			})
		case StageReady:
			if exp.DesignID != "" && s.OnQuickStartRun != nil {
				components.Button("开始实验", components.ButtonSecondary).OnClick(func() {
					s.DayPopoverOpen = false
					s.OnQuickStartRun(exp.DesignID)
					s.Invalidate()
				})
			} else {
				components.Button("打开", components.ButtonSecondary).OnClick(func() {
					s.openExperiment(exp)
					s.Invalidate()
				})
			}
		case StageInProgress:
			components.Button("继续运行", components.ButtonSecondary).OnClick(func() {
				s.dispatchOpenIntent(OpenExperimentIntent{
					FilePath: exp.FilePath,
					Title:    exp.Title,
					StepID:   firstNonEmptyStr(exp.StepID, exp.ResumeStepID),
					Mode:     OpenModeLab,
				})
				s.Invalidate()
			})
		case StageCompleted:
			components.Button("查看记录", components.ButtonSecondary).OnClick(func() {
				s.dispatchOpenIntent(OpenExperimentIntent{
					FilePath: exp.FilePath,
					Title:    exp.Title,
					Mode:     OpenModeReview,
				})
				s.Invalidate()
			})
		}
	})
}

// weekGridYToMinutes maps a vertical pixel offset inside the week-grid time body
// to clock minutes, snapping within ±7 px of :00/:30 slots and resolving to
// 5-minute increments everywhere else. Hover preview and double-click creation
// share this helper so clicking always creates at the exact previewed time.
func weekGridYToMinutes(y, rowH float32, startHr, endHr int) (totalMins int, snapped bool, displayY float32) {
	if rowH <= 0 {
		return startHr * 60, true, 0
	}
	halfH := rowH * 0.5
	nearestStep := float32(math.Round(float64(y / halfH)))
	snapY := nearestStep * halfH
	if abs32Cal(y-snapY) <= 7 {
		totalMins = int(nearestStep)*30 + startHr*60
		snapped = true
		displayY = snapY
	} else {
		totalMins = int(math.Round(float64(y/rowH)*12.0))*5 + startHr*60
		displayY = y
	}
	minMins := startHr * 60
	maxMins := endHr*60 + 55
	if totalMins < minMins {
		totalMins = minMins
	}
	if totalMins > maxMins {
		totalMins = maxMins
	}
	return totalMins, snapped, displayY
}

func abs32Cal(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// resolveCalendarUnscheduled computes the honest "待安排" bucket for Calendar's
// top summary strip:
//   - Only genuinely unscheduled active items (Date == "" && status in_progress/active)
//     OR dated untimed experiments (Date != "" && !StartTimeSet with no timed steps)
//     count toward 待安排.
//   - Plain undated notes (Date == "" && non-active) never pollute 待安排.
//   - Once StartTimeSet == true (e.g., dragged from Week/Day 待定时 strip onto 10:00),
//     the experiment immediately drops out on the very next frame.
func (s *Shell) resolveCalendarUnscheduled() []vault.DocRef {
	if len(s.Experiments) == 0 && len(s.VaultFiles) == 0 {
		return append([]vault.DocRef(nil), s.TodayAgenda.Unscheduled...)
	}
	expByRel := make(map[string]ExperimentItem, len(s.Experiments))
	for _, exp := range s.Experiments {
		if exp.IsDerivedStep {
			continue
		}
		rel := firstNonEmptyStr(exp.FilePath, exp.DesignID, exp.ID)
		if rel != "" {
			expByRel[rel] = exp
		}
	}

	var out []vault.DocRef
	seen := make(map[string]bool)

	for _, u := range s.TodayAgenda.Unscheduled {
		rel := strings.TrimSpace(u.RelPath)
		if rel != "" && seen[rel] {
			continue
		}
		if exp, ok := expByRel[rel]; ok {
			if exp.Stage == StageCompleted {
				continue
			}
			if strings.TrimSpace(exp.Date) != "" {
				if experimentHasAnyTimedSchedule(exp) {
					continue
				}
				out = append(out, u)
				if rel != "" {
					seen[rel] = true
				}
				continue
			}
			st := strings.ToLower(strings.TrimSpace(u.Status))
			if exp.Stage == StageInProgress || st == string(StageInProgress) || st == "active" {
				out = append(out, u)
				if rel != "" {
					seen[rel] = true
				}
			}
			continue
		}
		if strings.TrimSpace(u.Date) != "" {
			out = append(out, u)
			if rel != "" {
				seen[rel] = true
			}
			continue
		}
		st := strings.ToLower(strings.TrimSpace(u.Status))
		if st == string(StageInProgress) || st == "active" {
			out = append(out, u)
			if rel != "" {
				seen[rel] = true
			}
		}
	}

	for _, exp := range s.Experiments {
		if exp.IsDerivedStep || exp.Stage == StageCompleted {
			continue
		}
		rel := firstNonEmptyStr(exp.FilePath, exp.DesignID, exp.ID)
		if rel != "" && seen[rel] {
			continue
		}
		if strings.TrimSpace(exp.Date) != "" {
			if experimentHasAnyTimedSchedule(exp) {
				continue
			}
			out = append(out, vault.DocRef{
				RelPath: rel,
				Title:   exp.Title,
				Folder:  exp.Folder,
				Date:    exp.Date,
				Status:  string(exp.Stage),
			})
			if rel != "" {
				seen[rel] = true
			}
			continue
		}
		if exp.Stage == StageInProgress {
			out = append(out, vault.DocRef{
				RelPath: rel,
				Title:   exp.Title,
				Folder:  exp.Folder,
				Date:    exp.Date,
				Status:  string(exp.Stage),
			})
			if rel != "" {
				seen[rel] = true
			}
		}
	}
	return out
}

func (s *Shell) renderTodayAgendaStrip(tok theme.Tokens) {
	today := s.resolvedToday()
	nowAtToday := s.resolvedNow(today)
	ag := s.TodayAgenda
	overdue := s.filterHomeOverdue(ag.OverdueIncomplete, nowAtToday)
	unsched := s.resolveCalendarUnscheduled()
	dayProj := normalizeHomeProjection(vault.DayAgendaProjection{
		TargetDate:        today.Format("2006-01-02"),
		DateActions:       ag.TodayActions,
		OverdueIncomplete: overdue,
		Waiting:           ag.Waiting,
		Unscheduled:       unsched,
	}, s.Experiments, nowAtToday.Location())
	overdue = dayProj.OverdueIncomplete
	todayActions := dayProj.DateActions
	total := len(todayActions) + len(overdue) + len(dayProj.Waiting) + len(unsched)
	if total == 0 {
		return
	}
	ui.Column().Key("cal-today-agenda").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text("今日实验").Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
			summaryParts := []string{
				fmt.Sprintf("今日操作 %d", len(todayActions)),
				fmt.Sprintf("未完成 %d", len(overdue)),
			}
			if len(ag.Waiting) > 0 {
				summaryParts = append(summaryParts, fmt.Sprintf("等待 %d", len(ag.Waiting)))
			}
			if len(unsched) > 0 {
				summaryParts = append(summaryParts, fmt.Sprintf("待安排 %d", len(unsched)))
			}
			summary := strings.Join(summaryParts, " · ")
			ui.Text(summary).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
			ui.Spacer()

			// Quick human-first resume CTA for top overdue or active/in-progress today entry
			var topAction *vault.AgendaEntry
			if len(overdue) > 0 {
				topAction = &overdue[0]
			} else {
				for i := range ag.TodayActions {
					if isHomeAgendaEntryInProgressNow(ag.TodayActions[i], s.Experiments, nowAtToday) {
						topAction = &ag.TodayActions[i]
						break
					}
					st := strings.ToLower(strings.TrimSpace(firstNonEmptyStr(ag.TodayActions[i].Stage, ag.TodayActions[i].Status)))
					if st == string(StageInProgress) || st == "active" {
						topAction = &ag.TodayActions[i]
						break
					}
				}
			}
			if topAction != nil {
				lbl := "继续运行：" + topAction.DocTitle
				displayLbl := lbl
				isMob := s.PeekMobileLayout()
				if isMob {
					displayLbl = "继续运行"
				}
				resumeBtn := ui.ButtonBase().Key("cal-today-resume-btn").Label(lbl).Style(
					style.MinWidth(0),
					style.MaxWidth(style.Fill),
					style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
					style.MinHeight(float32(tok.ButtonHeight)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.Elevated),
					style.BorderWidth(1),
					style.BorderColor(tok.BorderSubtle),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Overflow(style.Clip),
					style.Hover(style.Background(tok.GhostHover)),
				).OnClick(func() {
					s.dispatchOpenIntent(OpenExperimentIntent{
						FilePath: topAction.RelPath,
						Title:    topAction.DocTitle,
						StepID:   firstNonEmptyStr(topAction.StepID, topAction.ResumeStepID),
						Mode:     OpenModeLab,
					})
					s.Invalidate()
				})
				if isMob {
					resumeBtn.Style(style.NoShrink(true), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)))
				}
				resumeBtn.Children(func() {
					ui.Text(displayLbl).Style(
						style.FontSize(float32(tok.TextData)),
						style.FontWeight(style.Medium),
						style.TextColor(tok.Text),
						style.SingleLine(true),
						style.Ellipsis("…"),
						style.MinWidth(0),
						style.MaxWidth(style.Fill),
					)
				})
			}

			toggleLbl := "展开今日议程"
			if s.TodayAgendaOpen {
				toggleLbl = "收起议程"
			}
			components.Button(toggleLbl, components.ButtonGhost).OnClick(func() {
				s.TodayAgendaOpen = !s.TodayAgendaOpen
				s.Invalidate()
			})
		})

		if !s.TodayAgendaOpen {
			return
		}

		s.renderAgendaProjectionBuckets(tok, dayProj, agendaBucketRenderOpts{
			keyPrefix:          "ag",
			todayHeading:       "今日需要操作",
			overdueHeading:     "未完成",
			waitingHeading:     "正在等待",
			unscheduledHeading: "待安排实验",
			flatPaperRows:      false,
			unscheduledAsChips: true,
		})
	})
}

type agendaBucketRenderOpts struct {
	keyPrefix          string
	todayHeading       string
	completedHeading   string
	overdueHeading     string
	waitingHeading     string
	unscheduledHeading string
	flatPaperRows      bool
	unscheduledAsChips bool
	showEmptyDateNote  bool
	selectedDateYMD    string
}

func (s *Shell) renderAgendaProjectionBuckets(tok theme.Tokens, ag vault.DayAgendaProjection, opts agendaBucketRenderOpts) {
	nowAtToday := s.resolvedNow(s.resolvedToday())
	renderBucket := func(key, heading string, items []vault.AgendaEntry, mode OpenMode, isWarning bool) {
		if len(items) == 0 {
			return
		}
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
		ui.Column().Key(opts.keyPrefix+"-blk-"+key).Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
			hdCol := tok.TextMuted
			if isWarning {
				hdCol = tok.WarningText
			}
			ui.Text(fmt.Sprintf("%s (%d)", heading, len(items))).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(hdCol), style.FontFeatures("tnum"))
			for idx, it := range items {
				it := it
				if idx > 0 && opts.flatPaperRows {
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				}
				rowBg := tok.Elevated
				if opts.flatPaperRows {
					rowBg = style.Transparent
				}
				rowStyle := []style.Attr{
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(rowBg),
					style.Justify(style.Start),
				}
				if opts.flatPaperRows {
					rowStyle = append(rowStyle, style.Hover(style.Background(tok.GhostHover)))
				}
				tm := homeAgendaEntryTiming(it, s.Experiments, nowAtToday.Location())
				rowBtn := ui.ButtonBase().Key(fmt.Sprintf("%s-it-%s-%d", opts.keyPrefix, key, idx)).Style(rowStyle...).Label(it.DocTitle + " " + it.StepTitle)
				rowBtn.Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						if opts.flatPaperRows {
							defaultGlyph := geo.StatusActive
							switch {
							case isWarning:
								defaultGlyph = geo.StatusOverdue
							case mode == OpenModeReview:
								defaultGlyph = geo.StatusDone
							case key == "wait":
								defaultGlyph = geo.StatusPlanned
							}
							gState, gProg := resolveHomeEntryGlyphState(key, it, defaultGlyph, s.Experiments, nowAtToday)
							geo.StatusGlyph(tok.Tokens, gState, geo.WithStatusSize(12), geo.WithStatusProgress(gProg), geo.WithStatusLabel(heading))
						}
						ui.Text(it.DocTitle).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true))
						if it.StepTitle != "" && it.StepTitle != it.DocTitle {
							ui.Text("· "+it.StepTitle).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
						} else {
							ui.Spacer()
						}
						if !it.ForecastAt.IsZero() && !it.ForecastAt.Equal(it.PlannedAt) {
							ui.Text("预计 "+it.ForecastAt.Format("15:04")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
						} else if tm.IsTimed && !tm.StartAt.IsZero() {
							ui.Text(tm.StartAt.Format("15:04")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
						} else if isWarning && tm.DateYMD != "" {
							ui.Text(tm.DateYMD).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.WarningText), style.FontFeatures("tnum"))
						} else if key == "today" {
							ui.Text("待定时").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
						}
						if it.ChecksTotal > 0 {
							ui.Text(fmt.Sprintf("%d/%d", it.ChecksDone, it.ChecksTotal)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
						}
					})
				})
				components.Tooltip(rowBtn, firstNonEmptyStr(it.DocTitle+" · "+it.StepTitle, it.DocTitle))
				rowBtn.OnClick(func() {
					s.dispatchOpenIntent(OpenExperimentIntent{
						FilePath: it.RelPath,
						Title:    it.DocTitle,
						StepID:   firstNonEmptyStr(it.StepID, it.ResumeStepID),
						Mode:     mode,
					})
					s.Invalidate()
				})
			}
		})
	}

	if opts.showEmptyDateNote && len(ag.DateActions) == 0 && len(ag.DateCompleted) == 0 {
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
		ui.Row().Key(opts.keyPrefix+"-empty-date").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing8)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			kit.IconBox(tok, lucide.CalendarDays(), tok.TextMuted)
			ui.Text("该日暂无安排的实验").Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0))
			if opts.selectedDateYMD != "" && (s.OnCreateForDate != nil || s.OnCreate != nil) {
				components.Button("安排到该日", components.ButtonGhost).OnClick(func() {
					s.triggerCreateForDate(opts.selectedDateYMD)
					s.Invalidate()
				})
			}
		})
	}

	if opts.todayHeading != "" {
		renderBucket("today", opts.todayHeading, ag.DateActions, OpenModeLab, false)
	}
	if opts.completedHeading != "" {
		renderBucket("completed", opts.completedHeading, ag.DateCompleted, OpenModeReview, false)
	}
	if opts.overdueHeading != "" {
		renderBucket("overdue", opts.overdueHeading, ag.OverdueIncomplete, OpenModeLab, true)
	}
	if opts.waitingHeading != "" {
		renderBucket("wait", opts.waitingHeading, ag.Waiting, OpenModeLab, false)
	}

	if len(ag.Unscheduled) > 0 && opts.unscheduledHeading != "" {
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
		ui.Column().Key(opts.keyPrefix+"-blk-unsched").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Text(fmt.Sprintf("%s (%d)", opts.unscheduledHeading, len(ag.Unscheduled))).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
			if opts.unscheduledAsChips {
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
					for idx, u := range ag.Unscheduled {
						u := u
						chip := ui.ButtonBase().Key(fmt.Sprintf("%s-un-%d", opts.keyPrefix, idx)).
							Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border)).
							Label(u.Title)
						chip.Children(func() {
							ui.Text(u.Title).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
						})
						chip.OnClick(func() {
							s.dispatchOpenIntent(OpenExperimentIntent{
								FilePath: u.RelPath,
								Title:    u.Title,
								Mode:     OpenModeDefault,
							})
							s.Invalidate()
						})
					}
				})
				return
			}
			for idx, u := range ag.Unscheduled {
				u := u
				if idx > 0 {
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				}
				rowBtn := ui.ButtonBase().Key(fmt.Sprintf("%s-un-%d", opts.keyPrefix, idx)).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Justify(style.Start), style.Hover(style.Background(tok.GhostHover))).Label(u.Title)
				rowBtn.Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						kit.IconBox(tok, lucide.FlaskConical(), tok.TextMuted)
						ui.Text(u.Title).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
						if u.Folder != "" {
							ui.Text(u.Folder).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
						}
					})
				})
				components.Tooltip(rowBtn, firstNonEmptyStr(u.RelPath, u.Title))
				rowBtn.OnClick(func() {
					s.dispatchOpenIntent(OpenExperimentIntent{
						FilePath: u.RelPath,
						Title:    u.Title,
						Mode:     OpenModeDefault,
					})
					s.Invalidate()
				})
			}
		})
	}
}

func parseRescheduleDateTime(dateYMD, timeHHMM string, fallbackDay time.Time) time.Time {
	day := fallbackDay
	if parsed, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(dateYMD), time.Local); err == nil {
		day = parsed
	}
	hour, min := 9, 0
	if tParsed, err := time.Parse("15:04", strings.TrimSpace(timeHHMM)); err == nil {
		hour, min = tParsed.Hour(), tParsed.Minute()
	}
	return time.Date(day.Year(), day.Month(), day.Day(), hour, min, 0, 0, time.Local)
}

func (s *Shell) renderRescheduleDialog(tok theme.Tokens) {
	openSig := s.signalPool().Bool("cal-resched-open", &s.rescheduleOpen)
	dateSig := s.signalPool().String("cal-resched-date", &s.rescheduleDate)
	timeSig := s.signalPool().String("cal-resched-time", &s.rescheduleTime)
	nudge := s.nudgeAnim("cal-reschedule")
	baseToday := s.resolvedToday()

	syncKey := s.rescheduleRelPath + "|" + strings.TrimSpace(s.rescheduleDate) + "|" + strings.TrimSpace(s.rescheduleTime)
	if s.reschedDT == nil || s.reschedSyncKey != syncKey {
		s.reschedDT = ui.NewSignal(parseRescheduleDateTime(s.rescheduleDate, s.rescheduleTime, baseToday))
		s.reschedSyncKey = syncKey
	}
	dtSig := s.reschedDT
	ui.Watch(dtSig.Get, func(next, prev time.Time) {
		if next.IsZero() || next.Equal(prev) {
			return
		}
		d := next.Format("2006-01-02")
		tm := next.Format("15:04")
		s.rescheduleDate = d
		s.rescheduleTime = tm
		s.reschedSyncKey = s.rescheduleRelPath + "|" + d + "|" + tm
		if dateSig.Peek() != d {
			dateSig.Set(d)
		}
		if timeSig.Peek() != tm {
			timeSig.Set(tm)
		}
	})

	daysUntilMonday := (8 - int(baseToday.Weekday())) % 7
	if daysUntilMonday == 0 {
		daysUntilMonday = 7
	}
	quickDates := []struct {
		label string
		ymd   string
	}{
		{"今天", baseToday.Format("2006-01-02")},
		{"明天", baseToday.AddDate(0, 0, 1).Format("2006-01-02")},
		{"后天", baseToday.AddDate(0, 0, 2).Format("2006-01-02")},
		{"下周一", baseToday.AddDate(0, 0, daysUntilMonday).Format("2006-01-02")},
	}
	applyReschedule := func() {
		dt := dtSig.Peek()
		d := strings.TrimSpace(dateSig.Peek())
		tm := strings.TrimSpace(timeSig.Peek())
		if !dt.IsZero() {
			d = dt.Format("2006-01-02")
			tm = dt.Format("15:04")
		}
		if _, err := time.ParseInLocation("2006-01-02", d, time.Local); err != nil {
			theme.TriggerNudge(nudge)
			mygo.Haptics.Error()
			return
		}
		if s.OnRescheduleExperiment != nil {
			s.OnRescheduleExperiment(s.rescheduleRelPath, d, tm)
		}
		s.rescheduleOpen = false
		openSig.Set(false)
		s.Invalidate()
	}

	if s.PeekMobileLayout() {
		craft.MobileSheet(tok.Tokens, openSig, craft.MobileSheetOptions{
			Label:             "调整实验计划时间",
			MaxHeightFraction: 0.72,
			Background:        tok.Canvas,
		}, func() {
			c := ui.Current()
			bottomSafe := c.SafeArea().Peek().Bottom
			ui.Column().Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing8), float32(tok.Spacing16), float32(tok.Spacing16)+bottomSafe, float32(tok.Spacing16)),
				style.Gap(float32(tok.Spacing12)),
				theme.NudgePose(nudge),
			).Children(func() {
				ui.Text("调整计划时间 · "+s.rescheduleTitle).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
					for _, qd := range quickDates {
						qd := qd
						variant := components.ButtonSecondary
						if strings.TrimSpace(dateSig.Peek()) == qd.ymd {
							variant = components.ButtonPrimary
						}
						components.Button(qd.label, variant).OnClick(func() {
							cur := dtSig.Peek()
							nextDT := parseRescheduleDateTime(qd.ymd, cur.Format("15:04"), baseToday)
							s.rescheduleDate = qd.ymd
							dateSig.Set(qd.ymd)
							s.reschedSyncKey = s.rescheduleRelPath + "|" + qd.ymd + "|" + nextDT.Format("15:04")
							dtSig.Set(nextDT)
							s.Invalidate()
						})
					}
				})
				formCard := ui.Column().Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)),
					style.Radius(float32(tok.PanelRadius)),
					style.Background(tok.Surface),
					style.Gap(float32(tok.Spacing8)),
				)
				if tok.Dark {
					theme.ApplyTopLitBorder(formCard, tok, 1)
				}
				formCard.Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("计划日期").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						components.DateInput(dtSig).Label("计划日期").Style(style.Width(style.Fill))
					})
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("开始时间").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						components.TimeInput(dtSig).Label("开始时间").Style(style.Width(style.Fill))
					})
				})
				ui.Dynamic(func() {
					dt := dtSig.Get()
					d := dateSig.Get()
					tm := timeSig.Get()
					if !dt.IsZero() {
						d = dt.Format("2006-01-02")
						tm = dt.Format("15:04")
					}
					if s.OnPreviewReschedule != nil {
						preview := s.OnPreviewReschedule(s.rescheduleRelPath, d, tm)
						if preview != "" {
							kit.InlineBanner(tok, lucide.Info(), kit.BannerInfo, preview, "", nil)
						}
					}
				})
				components.Button("应用计划时间", components.ButtonPrimary).Style(style.Width(style.Fill)).OnClick(applyReschedule)
			})
		})
		return
	}

	ui.Box().Key("cal-resched-dlg").Children(func() {
		components.Dialog(openSig, func(panel ui.Element) {
			panel.Label("调整实验计划时间").Style(
				style.Width(float32(tok.Spacing48)*9),
				style.Padding(float32(tok.Spacing16)),
				style.Gap(float32(tok.Spacing12)),
				theme.NudgePose(nudge),
			)
			kit.ApplyElevation(panel, tok, kit.ElevationModal)
			panel.Children(func() {
				ui.Text("调整计划时间 · "+s.rescheduleTitle).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
				ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("计划日期").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						components.DateInput(dtSig).Label("计划日期").Style(style.Width(style.Fill))
					})
					ui.Column().Style(style.Width(float32(tok.Spacing48)*2.8), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("开始时间").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						components.TimeInput(dtSig).Label("开始时间").Style(style.Width(style.Fill))
					})
				})
				ui.Dynamic(func() {
					dt := dtSig.Get()
					d := dateSig.Get()
					tm := timeSig.Get()
					if !dt.IsZero() {
						d = dt.Format("2006-01-02")
						tm = dt.Format("15:04")
					}
					if s.OnPreviewReschedule != nil {
						preview := s.OnPreviewReschedule(s.rescheduleRelPath, d, tm)
						if preview != "" {
							ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle)).Children(func() {
								ui.Text(preview).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
							})
						}
					}
				})
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
					components.Button("取消", components.ButtonGhost).OnClick(func() {
						s.rescheduleOpen = false
						openSig.Set(false)
						s.Invalidate()
					})
					components.Button("应用计划时间", components.ButtonPrimary).OnClick(applyReschedule)
				})
			})
		})
	})
}
