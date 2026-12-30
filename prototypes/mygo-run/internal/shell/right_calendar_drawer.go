package shell

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
)

// RightTabCalendar is the permanent right-drawer tab index for the live companion Calendar
// (defaulting to Day View, switchable to Week / Month, syncing live while writing `<step>` notes).
const RightTabCalendar = 6

const (
	RightCalDay   = 0
	RightCalWeek  = 1
	RightCalMonth = 2
)

// LiveDocCalendarSnapshot holds the in-memory, keystroke-fresh schedule projection
// of the currently active document so the Right-Sidebar Calendar updates instantaneously
// before the disk auto-save debounce fires.
type LiveDocCalendarSnapshot struct {
	RelPath      string
	Title        string
	DateYMD      string // scheduled_date if set, else ""
	StartTime    string // frontmatter start_time (HH:MM), else ""
	StartHour    float32
	StartTimeSet bool
	HandsOnSec   int
	WaitSec      int
	Overnight    bool
	DaySteps     []CalendarDayStep
}

type rightCalResizeDrag struct {
	active        bool
	moved         bool
	relPath       string
	stepID        string
	startWinY     float32
	origDurMin    int
	previewDurMin int
}

// SyncLiveDocCalendar updates the keystroke-fresh active-document snapshot and
// automatically anchors the right-sidebar calendar to the document's scheduled
// date whenever the user switches documents or edits the document's date,
// while preserving manual day/week/month browsing on the same document.
func (s *Shell) ensureRightCalRevSig() *ui.Signal[uint64] {
	if s.rightCalRevSig == nil {
		s.rightCalRevSig = ui.NewSignal(uint64(0))
	}
	return s.rightCalRevSig
}

func (s *Shell) bumpRightCalRev() {
	if s == nil {
		return
	}
	// Avoid OwnedWrites during an active MyGo render pass; the current frame already
	// reads the freshly updated s.LiveDocSchedule directly.
	if kit.SafeCurrentContext() != nil {
		return
	}
	sig := s.ensureRightCalRevSig()
	sig.Set(sig.Peek() + 1)
}

func (s *Shell) SyncLiveDocCalendar(snap *LiveDocCalendarSnapshot) {
	if s == nil {
		return
	}
	s.LiveDocSchedule = snap
	if snap != nil && strings.TrimSpace(snap.DateYMD) != "" {
		if snap.RelPath != s.rightCalAnchorRel || snap.DateYMD != s.rightCalAnchorDate {
			s.RightCalendarDateYMD = snap.DateYMD
			s.rightCalAnchorRel = snap.RelPath
			s.rightCalAnchorDate = snap.DateYMD
		}
	} else if snap != nil && snap.RelPath != s.rightCalAnchorRel {
		s.rightCalAnchorRel = snap.RelPath
		s.rightCalAnchorDate = ""
	}
	s.bumpRightCalRev()
}

// OpenRightCalendarDrawer opens the right companion drawer directly on the live Calendar
// (defaulting to Day View) and focuses it on the active document's date when set.
func (s *Shell) OpenRightCalendarDrawer() {
	if s == nil {
		return
	}
	s.RightOpen = true
	s.RightTab = RightTabCalendar
	if s.RightCalendarMode < RightCalDay || s.RightCalendarMode > RightCalMonth {
		s.RightCalendarMode = RightCalDay
	}
	if s.LiveDocSchedule != nil && strings.TrimSpace(s.LiveDocSchedule.DateYMD) != "" {
		s.RightCalendarDateYMD = s.LiveDocSchedule.DateYMD
		s.rightCalAnchorRel = s.LiveDocSchedule.RelPath
		s.rightCalAnchorDate = s.LiveDocSchedule.DateYMD
	} else if strings.TrimSpace(s.RightCalendarDateYMD) == "" {
		s.RightCalendarDateYMD = s.resolvedToday().Format("2006-01-02")
	}
	s.autoCollapseOppositeForNarrowDesktop(true)
	s.Invalidate()
}

func (s *Shell) ensureRightCalendarDate() string {
	if strings.TrimSpace(s.RightCalendarDateYMD) == "" {
		if s.LiveDocSchedule != nil && strings.TrimSpace(s.LiveDocSchedule.DateYMD) != "" {
			s.RightCalendarDateYMD = s.LiveDocSchedule.DateYMD
		} else {
			s.RightCalendarDateYMD = s.resolvedToday().Format("2006-01-02")
		}
	}
	if _, err := time.ParseInLocation("2006-01-02", s.RightCalendarDateYMD, time.Local); err != nil {
		s.RightCalendarDateYMD = s.resolvedToday().Format("2006-01-02")
	}
	return s.RightCalendarDateYMD
}

func (s *Shell) shiftRightCalendarDate(days int) {
	cur := s.ensureRightCalendarDate()
	if t, err := time.ParseInLocation("2006-01-02", cur, time.Local); err == nil {
		s.RightCalendarDateYMD = t.AddDate(0, 0, days).Format("2006-01-02")
		s.SelectedDate = s.RightCalendarDateYMD
		s.Invalidate()
	}
}

func (s *Shell) shiftRightCalendarMonth(delta int) {
	cur := s.ensureRightCalendarDate()
	if t, err := time.ParseInLocation("2006-01-02", cur, time.Local); err == nil {
		s.RightCalendarDateYMD = t.AddDate(0, delta, 0).Format("2006-01-02")
		s.SelectedDate = s.RightCalendarDateYMD
		s.Invalidate()
	}
}

// liveMergedExperiments overlays the keystroke-fresh active document snapshot onto
// s.Experiments so typing a duration inside `<step>` projects live onto the sidebar calendar.
func (s *Shell) liveMergedExperiments() []ExperimentItem {
	todayYMD := s.resolvedToday().Format("2006-01-02")
	live := s.LiveDocSchedule
	if live == nil || strings.TrimSpace(live.RelPath) == "" {
		return s.Experiments
	}
	liveDate := strings.TrimSpace(live.DateYMD)
	if liveDate == "" {
		// Even before frontmatter scheduled_date is set, project live draft onto today
		// when the user is actively authoring steps so the sidebar responds immediately!
		if len(live.DaySteps) > 0 {
			liveDate = todayYMD
		}
	}
	out := make([]ExperimentItem, 0, len(s.Experiments)+1)
	var existingFolder string
	var existingStage ExperimentStage = StageReady
	for _, exp := range s.Experiments {
		if exp.FilePath == live.RelPath {
			if existingFolder == "" {
				existingFolder = exp.Folder
			}
			if exp.Stage != "" {
				existingStage = exp.Stage
			}
			continue
		}
		out = append(out, exp)
	}
	if liveDate != "" {
		title := strings.TrimSpace(live.Title)
		if title == "" {
			title = strings.TrimSuffix(live.RelPath, ".md")
		}
		steps := make([]CalendarDayStep, len(live.DaySteps))
		copy(steps, live.DaySteps)
		for i := range steps {
			if strings.TrimSpace(steps[i].DateYMD) == "" {
				if baseT, err := time.ParseInLocation("2006-01-02", liveDate, time.Local); err == nil {
					steps[i].DateYMD = baseT.AddDate(0, 0, steps[i].DayOffset).Format("2006-01-02")
				} else {
					steps[i].DateYMD = liveDate
				}
			}
		}
		totalMin := int(math.Round(float64(live.HandsOnSec+live.WaitSec) / 60.0))
		startHr := live.StartHour
		if startHr <= 0 && live.StartTimeSet {
			if m, ok := parseClockHHMMToMin(live.StartTime); ok {
				startHr = float32(m) / 60.0
			}
		}
		out = append([]ExperimentItem{{
			ID:           live.RelPath,
			DesignID:     live.RelPath,
			FilePath:     live.RelPath,
			Folder:       existingFolder,
			Title:        title,
			Date:         liveDate,
			Stage:        existingStage,
			StartHour:    startHr,
			DurationMin:  totalMin,
			StartTimeSet: live.StartTimeSet,
			DaySteps:     steps,
		}}, out...)
	}
	return out
}

func (s *Shell) renderRightCalendarModeToggle(tok theme.Tokens) {
	// Compact `日 | 周 | 月` switcher
	ui.Row().Key("rcal-mode-switch").Style(
		style.Padding(float32(tok.Spacing4)*0.5),
		style.Radius(float32(tok.PillRadius)),
		style.Background(tok.Elevated),
		style.Align(style.Center),
		style.Gap(2),
		style.NoShrink(true),
	).Children(func() {
		modes := []struct {
			mode  int
			label string
		}{
			{RightCalDay, "日"},
			{RightCalWeek, "周"},
			{RightCalMonth, "月"},
		}
		for _, m := range modes {
			m := m
			active := s.RightCalendarMode == m.mode
			bg, fg := style.Transparent, tok.TextMuted
			fw := style.Medium
			if active {
				bg, fg = tok.Surface, tok.Text
				fw = style.Semibold
			}
			btn := ui.ButtonBase().Key(fmt.Sprintf("rcal-mode-%d", m.mode)).
				Style(
					style.Height(float32(tok.Spacing20)),
					style.Padding(0, float32(tok.Spacing8)),
					style.Radius(float32(tok.PillRadius)),
					style.Background(bg),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Cursor(style.CursorPointer),
					style.When(!active, style.Hover(style.Background(tok.GhostHover))),
					ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
				).Label(m.label + "视图")
			theme.ApplyTactilePress(btn)
			btn.Children(func() {
				ui.Text(m.label).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.FontWeight(fw),
					style.TextColor(fg),
					style.SingleLine(true),
				)
			})
			btn.OnClick(func() {
				s.RightCalendarMode = m.mode
				s.Invalidate()
			})
		}
	})
}

func (s *Shell) renderRightCalendarHeader(tok theme.Tokens) {
	ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
		kit.IconBox(tok, lucide.CalendarClock(), tok.Accent)
		ui.Text("实时日程").Style(
			style.FontSize(float32(tok.TextBody)),
			style.FontWeight(style.Semibold),
			style.TextColor(tok.Text),
			style.SingleLine(true),
			style.MinWidth(0),
			style.Grow(1),
		)

		s.renderRightCalendarModeToggle(tok)

		// Expand into full Calendar view
		expBtn := ui.ButtonBase().Key("rcal-open-full").
			Style(
				style.Width(float32(tok.Spacing24)),
				style.Height(float32(tok.Spacing24)),
				style.Radius(float32(tok.ControlRadius)),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.Cursor(style.CursorPointer),
				style.Hover(style.Background(tok.GhostHover)),
			).Label("展开完整日历")
		components.Tooltip(expBtn, "展开完整日历")
		expBtn.Children(func() {
			ui.Icon(lucide.ArrowUpRight()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
		})
		expBtn.OnClick(func() {
			s.SelectedDate = s.ensureRightCalendarDate()
			switch s.RightCalendarMode {
			case RightCalDay:
				s.CalendarMode = 2
			case RightCalWeek:
				s.CalendarMode = 1
			default:
				s.CalendarMode = 0
			}
			s.OpenCalendarTab()
		})
	})
}

type rightCalTimelineBlock struct {
	relPath          string
	expTitle         string
	stepID           string
	stepTitle        string
	startMin         int
	durationMin      int
	handsOnSec       int
	waitSec          int
	actionKind       string // "hands_on" | "wait"
	status           string
	durationInferred bool
	overnight        bool
	isActiveDoc      bool
	column           int // 0 = full or left, 1 = right companion
	totalCols        int // 1 or 2
}

type rightCalUntimedItem struct {
	relPath     string
	expTitle    string
	stepID      string
	stepTitle   string
	isWholeDoc  bool
	isActiveDoc bool
}

func rightCalWeekdayZH(wd time.Weekday) string {
	switch wd {
	case time.Monday:
		return "周一"
	case time.Tuesday:
		return "周二"
	case time.Wednesday:
		return "周三"
	case time.Thursday:
		return "周四"
	case time.Friday:
		return "周五"
	case time.Saturday:
		return "周六"
	default:
		return "周日"
	}
}

func formatRightCalSecCompact(sec int) string {
	if sec <= 0 {
		return ""
	}
	if sec < 60 {
		return fmt.Sprintf("%ds", sec)
	}
	mins := int(math.Round(float64(sec) / 60.0))
	if mins < 60 {
		return fmt.Sprintf("%dm", mins)
	}
	h := mins / 60
	rm := mins % 60
	if rm == 0 {
		return fmt.Sprintf("%dh", h)
	}
	return fmt.Sprintf("%dh%dm", h, rm)
}

func (s *Shell) collectRightCalDayData(ymd string, exps []ExperimentItem) (
	blocks []rightCalTimelineBlock,
	untimed []rightCalUntimedItem,
	handsOnSec int,
	waitSec int,
	hasOvernight bool,
) {
	activePath := strings.TrimSpace(s.CurrentDocRelPath)
	if s.LiveDocSchedule != nil && strings.TrimSpace(s.LiveDocSchedule.RelPath) != "" {
		activePath = s.LiveDocSchedule.RelPath
	}

	for _, exp := range exps {
		if exp.IsDerivedStep {
			continue
		}
		isActive := activePath != "" && exp.FilePath == activePath
		baseStartMin := -1
		if exp.StartTimeSet && exp.StartHour > 0 {
			baseStartMin = int(math.Round(float64(exp.StartHour) * 60.0))
		}
		// If active document has timed steps with durations (e.g. prose-inferred)
		// even before frontmatter start_time is written, anchor preview cleanly at 09:00
		// AND also show a gentle untimed chip so user can pin exact start time!
		docHasStepsOnDay := false
		var matchedSteps []CalendarDayStep
		for _, st := range exp.DaySteps {
			stDate := resolveDayStepDateYMD(exp.Date, st)
			if stDate == ymd {
				docHasStepsOnDay = true
				matchedSteps = append(matchedSteps, st)
			}
		}

		if docHasStepsOnDay {
			cursorMin := baseStartMin
			previewUnanchored := false
			if cursorMin < 0 && isActive {
				// Live preview anchor at 09:00 so writing steps immediately paints the timeline!
				cursorMin = 9 * 60
				previewUnanchored = true
			}
			if previewUnanchored {
				untimed = append(untimed, rightCalUntimedItem{
					relPath:     exp.FilePath,
					expTitle:    exp.Title,
					isWholeDoc:  true,
					isActiveDoc: true,
				})
			}
			for _, st := range matchedSteps {
				stStart, okStart := resolveDayStepStartMin(st)
				if !okStart {
					stStart = cursorMin
				} else if cursorMin > stStart && cursorMin-stStart <= 2 {
					stStart = cursorMin
				}
				ak := normalizeStepActionKind(st.ActionKind)
				if st.Overnight && !st.HasDuration {
					hasOvernight = true
					if stStart >= 0 {
						blocks = append(blocks, rightCalTimelineBlock{
							relPath:          exp.FilePath,
							expTitle:         exp.Title,
							stepID:           st.StepID,
							stepTitle:        st.Title,
							startMin:         stStart,
							durationMin:      25,
							actionKind:       "wait",
							status:           st.Status,
							durationInferred: true,
							overnight:        true,
							isActiveDoc:      isActive,
						})
					} else {
						untimed = append(untimed, rightCalUntimedItem{
							relPath:     exp.FilePath,
							expTitle:    exp.Title,
							stepID:      st.StepID,
							stepTitle:   st.Title + " · 过夜",
							isActiveDoc: isActive,
						})
					}
					continue
				}
				if !st.HasDuration || st.DurationMin <= 0 {
					untimed = append(untimed, rightCalUntimedItem{
						relPath:     exp.FilePath,
						expTitle:    exp.Title,
						stepID:      st.StepID,
						stepTitle:   st.Title,
						isActiveDoc: isActive,
					})
					continue
				}
				if stStart < 0 {
					untimed = append(untimed, rightCalUntimedItem{
						relPath:     exp.FilePath,
						expTitle:    exp.Title,
						stepID:      st.StepID,
						stepTitle:   st.Title,
						isActiveDoc: isActive,
					})
					continue
				}
				hSec := st.HandsOnSec
				wSec := st.WaitSec
				if hSec == 0 && wSec == 0 {
					if ak == "wait" {
						wSec = st.DurationMin * 60
					} else {
						hSec = st.DurationMin * 60
					}
				}
				handsOnSec += hSec
				waitSec += wSec
				blocks = append(blocks, rightCalTimelineBlock{
					relPath:          exp.FilePath,
					expTitle:         exp.Title,
					stepID:           st.StepID,
					stepTitle:        st.Title,
					startMin:         stStart,
					durationMin:      st.DurationMin,
					handsOnSec:       hSec,
					waitSec:          wSec,
					actionKind:       ak,
					status:           st.Status,
					durationInferred: st.DurationInferred,
					overnight:        st.Overnight,
					isActiveDoc:      isActive,
				})
				cursorMin = stStart + st.DurationMin
			}
			continue
		}

		// Experiment on this date with no step breakdown yet
		if exp.Date == ymd {
			if baseStartMin >= 0 && exp.DurationMin > 0 {
				hSec := exp.DurationMin * 60
				handsOnSec += hSec
				blocks = append(blocks, rightCalTimelineBlock{
					relPath:     exp.FilePath,
					expTitle:    exp.Title,
					stepTitle:   exp.Title,
					startMin:    baseStartMin,
					durationMin: exp.DurationMin,
					handsOnSec:  hSec,
					actionKind:  "hands_on",
					isActiveDoc: isActive,
				})
			} else {
				untimed = append(untimed, rightCalUntimedItem{
					relPath:     exp.FilePath,
					expTitle:    exp.Title,
					isWholeDoc:  true,
					isActiveDoc: isActive,
				})
			}
		}
	}

	// Sort active document blocks first, then chronological
	sort.SliceStable(blocks, func(i, j int) bool {
		if blocks[i].startMin != blocks[j].startMin {
			return blocks[i].startMin < blocks[j].startMin
		}
		if blocks[i].isActiveDoc != blocks[j].isActiveDoc {
			return blocks[i].isActiveDoc
		}
		return blocks[i].stepTitle < blocks[j].stepTitle
	})

	// Assign 1-or-2 column layout cleanly so overlapping companion experiments never cover active steps
	for i := range blocks {
		blocks[i].totalCols = 1
		blocks[i].column = 0
	}
	for i := range blocks {
		endI := blocks[i].startMin + max(1, blocks[i].durationMin)
		for j := i + 1; j < len(blocks); j++ {
			if blocks[j].startMin >= endI {
				break
			}
			// Overlap between two different docs (or same doc overlapping explicit times)
			blocks[i].totalCols = 2
			blocks[j].totalCols = 2
			if blocks[i].isActiveDoc && !blocks[j].isActiveDoc {
				blocks[i].column = 0
				blocks[j].column = 1
			} else if !blocks[i].isActiveDoc && blocks[j].isActiveDoc {
				blocks[j].column = 0
				blocks[i].column = 1
			} else if blocks[i].column == blocks[j].column {
				blocks[j].column = 1 - blocks[i].column
			}
		}
	}

	return blocks, untimed, handsOnSec, waitSec, hasOvernight
}

func (s *Shell) renderRightCalendarBody(tok theme.Tokens) {
	revSig := s.ensureRightCalRevSig()
	ui.Column().Key("rd-body-calendar").Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
		theme.LiquidDrawerTransition(),
	).Children(func() {
		ui.Dynamic(func() {
			_ = revSig.Get()
			ymd := s.ensureRightCalendarDate()
			todayYMD := s.resolvedToday().Format("2006-01-02")
			curDate, err := time.ParseInLocation("2006-01-02", ymd, time.Local)
			if err != nil {
				curDate = s.resolvedToday()
				ymd = curDate.Format("2006-01-02")
			}
			exps := s.liveMergedExperiments()
			ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
				// Top date navigation bar (clean, airy, single row)
				ui.Row().Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					style.Align(style.Center),
					style.Gap(float32(tok.Spacing4)),
				).Children(func() {
			prevBtn := ui.ButtonBase().Key("rcal-prev").
				Style(
					style.Width(float32(tok.Spacing24)),
					style.Height(float32(tok.Spacing24)),
					style.Radius(float32(tok.ControlRadius)),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Cursor(style.CursorPointer),
					style.Hover(style.Background(tok.GhostHover)),
				).Label("上一周期")
			prevBtn.Children(func() {
				ui.Icon(lucide.ChevronLeft()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
			})
			prevBtn.OnClick(func() {
				switch s.RightCalendarMode {
				case RightCalMonth:
					s.shiftRightCalendarMonth(-1)
				case RightCalWeek:
					s.shiftRightCalendarDate(-7)
				default:
					s.shiftRightCalendarDate(-1)
				}
			})

			dateLabel := fmt.Sprintf("%d月%d日 · %s", curDate.Month(), curDate.Day(), rightCalWeekdayZH(curDate.Weekday()))
			if s.RightCalendarMode == RightCalMonth {
				dateLabel = fmt.Sprintf("%d年 %d月", curDate.Year(), curDate.Month())
			} else if s.RightCalendarMode == RightCalWeek {
				wd := int(curDate.Weekday())
				if wd == 0 {
					wd = 7
				}
				mon := curDate.AddDate(0, 0, -(wd - 1))
				sun := mon.AddDate(0, 0, 6)
				dateLabel = fmt.Sprintf("%d/%d – %d/%d", mon.Month(), mon.Day(), sun.Month(), sun.Day())
			}
			ui.Box().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Text(dateLabel).Key("rcal-date-label").Style(
					style.FontSize(float32(tok.TextData)),
					style.FontWeight(style.Semibold),
					style.FontFeatures("tnum"),
					style.TextColor(tok.Text),
					style.SingleLine(true),
				)
			})

			if ymd != todayYMD {
				todayBtn := ui.ButtonBase().Key("rcal-today").
					Style(
						style.Height(float32(tok.Spacing20)),
						style.Padding(0, float32(tok.Spacing8)),
						style.Radius(float32(tok.PillRadius)),
						style.Background(tok.AccentSoftBg),
						style.Align(style.Center),
						style.Justify(style.Center),
						style.Cursor(style.CursorPointer),
					).Label("回到今天")
				todayBtn.Children(func() {
					ui.Text("今").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.Accent))
				})
				todayBtn.OnClick(func() {
					s.RightCalendarDateYMD = todayYMD
					s.SelectedDate = todayYMD
					s.Invalidate()
				})
			}

			nextBtn := ui.ButtonBase().Key("rcal-next").
				Style(
					style.Width(float32(tok.Spacing24)),
					style.Height(float32(tok.Spacing24)),
					style.Radius(float32(tok.ControlRadius)),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Cursor(style.CursorPointer),
					style.Hover(style.Background(tok.GhostHover)),
				).Label("下一周期")
			nextBtn.Children(func() {
				ui.Icon(lucide.ChevronRight()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
			})
			nextBtn.OnClick(func() {
				switch s.RightCalendarMode {
				case RightCalMonth:
					s.shiftRightCalendarMonth(1)
				case RightCalWeek:
					s.shiftRightCalendarDate(7)
				default:
					s.shiftRightCalendarDate(1)
				}
			})
		})

		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

		switch s.RightCalendarMode {
		case RightCalWeek:
			s.renderRightCalendarWeekView(tok, curDate, ymd, todayYMD, exps)
		case RightCalMonth:
			s.renderRightCalendarMonthView(tok, curDate, ymd, todayYMD, exps)
		default:
			s.renderRightCalendarDayView(tok, ymd, todayYMD, exps)
		}
			})
		})
	})
}

func (s *Shell) renderRightCalendarDayView(tok theme.Tokens, ymd, todayYMD string, exps []ExperimentItem) {
	blocks, untimed, handsOnSec, waitSec, hasOvernight := s.collectRightCalDayData(ymd, exps)
	totalSec := handsOnSec + waitSec

	// Airy geometric workload summary strip (only when the day has work)
	if totalSec > 0 || hasOvernight {
		ui.Column().Key("rcal-workload-strip").Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing8), float32(tok.Spacing12), float32(tok.Spacing4), float32(tok.Spacing12)),
			style.Gap(float32(tok.Spacing4)),
		).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					if handsOnSec > 0 {
						ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
							ui.Icon(lucide.Hand()).Style(style.Width(float32(tok.IconSm)-1), style.Height(float32(tok.IconSm)-1), style.TextColor(tok.TextMuted))
							ui.Text(formatRightCalSecCompact(handsOnSec)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.FontFeatures("tnum"), style.TextColor(tok.Text))
						})
					}
					if waitSec > 0 || hasOvernight {
						wLbl := "过夜"
						if waitSec > 0 {
							wLbl = formatRightCalSecCompact(waitSec)
							if hasOvernight {
								wLbl += "+过夜"
							}
						}
						ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
							ui.Icon(lucide.Hourglass()).Style(style.Width(float32(tok.IconSm)-1), style.Height(float32(tok.IconSm)-1), style.TextColor(tok.Accent))
							ui.Text(wLbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
						})
					}
				})
				ui.Text(fmt.Sprintf("%d 项", len(blocks))).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
			})
			if totalSec > 0 {
				ratioH := float32(handsOnSec) / float32(totalSec)
				barAccent := tok.Accent
				barWait := tok.Accent.Alpha(0.26)
				barTrack := tok.BorderSubtle
				ui.Box().Style(style.Width(style.Fill), style.Height(4)).Draw(func(p *ui.Painter, r ui.Rect) {
					p.Fill(r, barTrack, 2)
					if ratioH > 0 {
						hw := r.W * ratioH
						if hw < 4 {
							hw = 4
						}
						p.Fill(ui.Rect{X: r.X, Y: r.Y, W: hw, H: r.H}, barAccent, 2)
						if r.W-hw > 2 {
							p.Fill(ui.Rect{X: r.X + hw + 1.5, Y: r.Y, W: r.W - hw - 1.5, H: r.H}, barWait, 2)
						}
					} else {
						p.Fill(r, barWait, 2)
					}
				})
			}
		})
	}

	// Soft untimed band (only when untimed docs/steps exist on this day)
	if len(untimed) > 0 {
		ui.Column().Key("rcal-untimed-band").Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing4), float32(tok.Spacing12), float32(tok.Spacing8), float32(tok.Spacing12)),
			style.Gap(float32(tok.Spacing4)),
		).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("待定时").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.NoShrink(true))
				for idx, u := range untimed {
					u := u
					lbl := u.stepTitle
					if u.isWholeDoc {
						lbl = u.expTitle + " · 设 09:00"
					}
					chipBg := tok.Elevated
					chipFg := tok.TextMuted
					if u.isActiveDoc {
						chipBg = tok.Surface
						chipFg = tok.Text
					}
					cBtn := ui.ButtonBase().Key(fmt.Sprintf("rcal-untimed-%d-%s", idx, u.stepID)).
						Style(
							style.Height(float32(tok.Spacing20)+2),
							style.Padding(0, float32(tok.Spacing8)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(chipBg),
							style.BorderWidth(1),
							style.BorderColor(tok.BorderSubtle),
							style.Align(style.Center),
							style.Cursor(style.CursorPointer),
							style.Hover(style.Background(tok.GhostHover)),
						).Label(lbl)
					cBtn.Children(func() {
						ui.Text(lbl).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(chipFg), style.SingleLine(true), style.Ellipsis("…"))
					})
					cBtn.OnClick(func() {
						if u.isWholeDoc && s.OnCalendarSetStartTime != nil {
							s.OnCalendarSetStartTime(u.relPath, ymd, "09:00")
						} else if u.stepID != "" && s.OnCalendarOpenStep != nil {
							s.OnCalendarOpenStep(u.relPath, u.stepID)
						}
					})
				}
			})
		})
	}

	// Adaptive 24h hour range (default 07:00–22:00, auto-expanding seamlessly for ANY <07:00
	// early or >=22:00 late/overnight step — ZERO silent cutoff or dropped steps).
	ex := s.calExtra()
	minStart := 24 * 60
	maxEnd := 0
	for _, blk := range blocks {
		sMin := blk.startMin
		eMin := blk.startMin + max(30, blk.durationMin)
		if sMin < 0 {
			sMin = 0
		}
		if eMin > 24*60 {
			eMin = 24 * 60
		}
		if sMin < minStart {
			minStart = sMin
		}
		if eMin > maxEnd {
			maxEnd = eMin
		}
	}
	rBounds := resolveDayHourBounds(minStart, maxEnd, len(blocks) > 0, ex.expandRight24h)
	startHr := rBounds.StartHr
	endHr := rBounds.EndHr + 1
	rowH := float32(56)
	totalH := float32(endHr-startHr) * rowH
	gutterW := float32(42)

	ui.ScrollView().Key("rcal-day-scroll-" + ymd).Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12), float32(tok.Spacing20), float32(tok.Spacing8))).Children(func() {
			if rBounds.ShowEarlyRail {
				s.renderCalendarFoldRail(tok, "rcal-fold-early", "☾ 00–07", false, func() {
					ex.expandRight24h = true
					s.bumpRightCalRev()
					s.Invalidate()
				})
			} else if ex.expandRight24h && !rBounds.HasEarlySteps {
				s.renderCalendarFoldRail(tok, "rcal-fold-collapse-top", "☾ 00–07 · 收起", true, func() {
					ex.expandRight24h = false
					s.bumpRightCalRev()
					s.Invalidate()
				})
			}
			if len(blocks) == 0 {
				ui.Row().Key("rcal-empty-whisper").Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					style.Margin(0, 0, float32(tok.Spacing8), 0),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.Elevated.Alpha(0.55)),
					style.Align(style.Center),
					style.Gap(float32(tok.Spacing8)),
				).Children(func() {
					ui.Icon(lucide.Sparkles()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.Accent), style.NoShrink(true))
					ui.Text("在步骤正文写下时长（如 37°C 孵育 2 h），此处实时排布").Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.Grow(1),
						style.MinWidth(0),
					)
				})
			}

			// Vertical timeline canvas
			timelineBox := ui.Box().Key("rcal-day-grid").Style(style.Width(style.Fill), style.Height(totalH))
			timelineBox.Children(func() {
				// Hour grid rows (whisper hairlines + tabular clock labels)
				for hr := startHr; hr < endHr; hr++ {
					y := float32(hr-startHr) * rowH
					ui.Row().Style(
						style.Position(style.Absolute),
						style.Top(y),
						style.Left(0),
						style.Right(0),
						style.Height(rowH),
						style.Align(style.Start),
					).IgnoreInput(true).Children(func() {
						ui.Text(fmt.Sprintf("%02d:00", hr)).Style(
							style.Width(gutterW),
							style.FontSize(float32(tok.TextMeta)),
							style.FontFeatures("tnum"),
							style.TextColor(tok.TextMuted.Alpha(0.75)),
							style.SingleLine(true),
							style.NoShrink(true),
						)
						ui.Box().Style(
							style.Grow(1),
							style.Height(1),
							style.Margin(float32(tok.Spacing8), 0, 0, 0),
							style.Background(tok.BorderSubtle.Alpha(0.55)),
						)
					})
				}

				// Subtle current-time hairline when viewing today
				if ymd == todayYMD {
					now := time.Now()
					nowMin := now.Hour()*60 + now.Minute()
					if nowMin >= startHr*60 && nowMin <= endHr*60 {
						nowY := (float32(nowMin-startHr*60) / 60.0) * rowH + float32(tok.Spacing8)
						ui.Row().IgnoreInput(true).Style(
							style.Position(style.Absolute),
							style.Top(nowY-3),
							style.Left(gutterW-3),
							style.Right(0),
							style.Height(6),
							style.Align(style.Center),
						).Children(func() {
							ui.Box().Style(style.Width(6), style.Height(6), style.Radius(float32(tok.PillRadius)), style.Background(tok.Accent), style.NoShrink(true))
							ui.Box().Style(style.Grow(1), style.Height(1.5), style.Background(tok.Accent.Alpha(0.65)))
						})
					}
				}

				// Timeline cards container (aligned right of hour gutter)
				cardsLayer := ui.Box().Style(
					style.Position(style.Absolute),
					style.Top(float32(tok.Spacing8)),
					style.Left(gutterW+float32(tok.Spacing4)),
					style.Right(0),
					style.Bottom(0),
				)
				cardsLayer.Children(func() {
					for bi, blk := range blocks {
						blk := blk
						effDur := blk.durationMin
						isDraggingThis := s.rightCalDrag.active && s.rightCalDrag.relPath == blk.relPath && s.rightCalDrag.stepID == blk.stepID
						if isDraggingThis && s.rightCalDrag.previewDurMin > 0 {
							effDur = s.rightCalDrag.previewDurMin
						}
						topY := (float32(blk.startMin-startHr*60) / 60.0) * rowH
						cardH := (float32(effDur) / 60.0) * rowH
						if blk.overnight {
							cardH = float32(tok.Spacing24) + float32(tok.Spacing4)
						} else if cardH < float32(tok.Spacing24)+float32(tok.Spacing4) {
							cardH = float32(tok.Spacing24) + float32(tok.Spacing4)
						}

						isWait := blk.actionKind == "wait" || blk.overnight
						isMixed := !blk.overnight && blk.handsOnSec > 0 && blk.waitSec > 0
						accent := tok.Accent
						cardBg := tok.Surface
						borderCol := tok.Border
						var borderW float32 = 1
						if !blk.isActiveDoc {
							accent = tok.TextMuted
							cardBg = tok.Elevated.Alpha(0.85)
							borderCol = tok.BorderSubtle
						} else if isWait && !isMixed {
							cardBg = tok.Accent.Alpha(0.05)
							borderW = 0
							borderCol = style.Transparent
						}

						posAttrs := []style.Attr{
							style.Position(style.Absolute),
							style.Top(topY),
							style.Height(cardH - 2),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(cardBg),
							style.BorderWidth(borderW),
							style.BorderColor(borderCol),
							style.Overflow(style.Clip),
							style.Cursor(style.CursorPointer),
							style.Hover(style.Background(tok.GhostHover)),
						}
						if blk.totalCols == 2 {
							if blk.column == 0 {
								posAttrs = append(posAttrs, style.Left(0), style.Width(style.Percent(58)))
							} else {
								posAttrs = append(posAttrs, style.Left(style.Percent(60)), style.Right(0))
							}
						} else {
							posAttrs = append(posAttrs, style.Left(0), style.Right(0))
						}

						card := ui.Box().Key(fmt.Sprintf("rcal-blk-%d-%s", bi, blk.stepID)).Style(posAttrs...)
						// Vector left rail: solid (hands_on), dashed (wait/overnight), or split two-tone (hands_on + wait!)
						hRatio := float32(0)
						if isMixed && blk.handsOnSec+blk.waitSec > 0 {
							hRatio = float32(blk.handsOnSec) / float32(blk.handsOnSec+blk.waitSec)
						}
						cAccent := accent
						cRad := float32(tok.ControlRadius)
						cWaitOnly := isWait && !isMixed
						cMixed := isMixed
						cActive := blk.isActiveDoc
						card.Draw(func(p *ui.Painter, r ui.Rect) {
							barW := float32(3)
							if cWaitOnly {
								if cActive {
									p.StrokeDashed(ui.Rect{X: r.X + 0.5, Y: r.Y + 0.5, W: r.W - 1, H: r.H - 1}, cAccent.Alpha(0.45), cRad, 1)
								}
								for y := r.Y + 3; y < r.Y+r.H-3; y += 9 {
									h := float32(5)
									if y+h > r.Y+r.H-3 {
										h = (r.Y + r.H - 3) - y
									}
									if h > 0 {
										p.Fill(ui.Rect{X: r.X + 1, Y: y, W: barW, H: h}, cAccent.Alpha(0.65), 1)
									}
								}
								return
							}
							if cMixed {
								splitY := r.Y + r.H*hRatio
								if splitY < r.Y+5 {
									splitY = r.Y + 5
								}
								p.Fill(ui.Rect{X: r.X, Y: r.Y, W: barW, H: splitY - r.Y}, cAccent, 0)
								for y := splitY + 2; y < r.Y+r.H-3; y += 9 {
									h := float32(5)
									if y+h > r.Y+r.H-3 {
										h = (r.Y + r.H - 3) - y
									}
									if h > 0 {
										p.Fill(ui.Rect{X: r.X, Y: y, W: barW, H: h}, cAccent.Alpha(0.50), 1)
									}
								}
								return
							}
							p.Fill(ui.Rect{X: r.X, Y: r.Y, W: barW, H: r.H}, cAccent, 0)
						})

						card.OnClick(func() {
							if s.rightCalDrag.moved {
								s.rightCalDrag.moved = false
								return
							}
							if s.OnCalendarOpenStep != nil {
								s.OnCalendarOpenStep(blk.relPath, blk.stepID)
							}
						})

						durText := formatRightCalSecCompact(effDur * 60)
						if blk.overnight {
							durText = "过夜 → 次日"
						} else if isMixed {
							durText = formatRightCalSecCompact(blk.handsOnSec) + "+" + formatRightCalSecCompact(blk.waitSec)
						}

						card.Children(func() {
							ui.Column().Style(
								style.Width(style.Fill),
								style.Height(style.Fill),
								style.Padding(float32(tok.Spacing4)*0.75, float32(tok.Spacing8), float32(tok.Spacing4)*0.5, float32(tok.Spacing8)+2),
								style.Gap(2),
							).Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
									titleCol := tok.Text
									if !blk.isActiveDoc {
										titleCol = tok.TextMuted
									}
									ico := lucide.Hand()
									icoCol := tok.TextMuted
									if isWait {
										ico = lucide.Hourglass()
										icoCol = cAccent
									}
									ui.Icon(ico).Style(style.Width(float32(tok.IconSm)-2), style.Height(float32(tok.IconSm)-2), style.TextColor(icoCol), style.NoShrink(true))
									ui.Text(blk.stepTitle).Style(
										style.FontSize(float32(tok.TextMeta)),
										style.FontWeight(style.Medium),
										style.TextColor(titleCol),
										style.SingleLine(true),
										style.Ellipsis("…"),
										style.Grow(1),
										style.MinWidth(0),
									)
									ui.Text(durText).Style(
										style.FontSize(float32(tok.TextMeta)),
										style.FontFeatures("tnum"),
										style.TextColor(icoCol),
										style.SingleLine(true),
										style.NoShrink(true),
									)
								})
								if cardH >= 46 {
									sub := fmt.Sprintf("%s–%s", formatClockHHMM(blk.startMin), formatClockHHMM(blk.startMin+effDur))
									if !blk.isActiveDoc && blk.expTitle != "" && blk.expTitle != blk.stepTitle {
										sub = blk.expTitle + " · " + sub
									} else if blk.durationInferred {
										sub += " · 正文识别"
									}
									ui.Text(sub).Style(
										style.FontSize(float32(tok.TextMeta)),
										style.FontFeatures("tnum"),
										style.TextColor(tok.TextMuted.Alpha(0.85)),
										style.SingleLine(true),
										style.Ellipsis("…"),
									)
								}
							})

							// Bottom resize handle on editable active-doc timed steps (drag to override `<step duration="...">`)
							if blk.isActiveDoc && blk.stepID != "" && !blk.overnight && s.OnCalendarStepUpdateDuration != nil {
								grip := ui.Box().Key("rcal-resize-" + blk.stepID).Style(
									style.Position(style.Absolute),
									style.Left(0),
									style.Right(0),
									style.Bottom(0),
									style.Height(6),
									style.Cursor(style.CursorResizeNS),
								)
								components.Tooltip(grip, "上下拖拽调节步骤时长（默认 15 分钟吸附，按住 Shift 以 5 分钟精调）")
								grip.OnPointer(func(ev ui.PointerEvent) {
									switch ev.Kind {
									case ui.PointerPress:
										if ev.Button == 0 {
											s.rightCalDrag = rightCalResizeDrag{
												active:        true,
												moved:         false,
												relPath:       blk.relPath,
												stepID:        blk.stepID,
												startWinY:     ev.Window.Y,
												origDurMin:    blk.durationMin,
												previewDurMin: blk.durationMin,
											}
										}
									case ui.PointerMove:
										if !s.rightCalDrag.active || s.rightCalDrag.stepID != blk.stepID {
											return
										}
										dy := ev.Window.Y - s.rightCalDrag.startWinY
										if math.Abs(float64(dy)) > 3 {
											s.rightCalDrag.moved = true
										}
										snapUnit := 15
										if ev.Mods&ui.Shift != 0 {
											snapUnit = 5
										}
										next := snapStepDurationMin(
											float64(s.rightCalDrag.origDurMin)+float64(dy)/float64(rowH)*60.0,
											snapUnit,
										)
										if next != s.rightCalDrag.previewDurMin {
											s.rightCalDrag.previewDurMin = next
											s.Invalidate()
										}
									case ui.PointerRelease:
										if !s.rightCalDrag.active || s.rightCalDrag.stepID != blk.stepID {
											return
										}
										finalMin := s.rightCalDrag.previewDurMin
										origMin := s.rightCalDrag.origDurMin
										moved := s.rightCalDrag.moved
										s.rightCalDrag.active = false
										if moved && finalMin != origMin && s.OnCalendarStepUpdateDuration != nil {
											s.OnCalendarStepUpdateDuration(blk.relPath, blk.stepID, finalMin)
										}
										s.Invalidate()
									case ui.PointerCancel:
										s.rightCalDrag = rightCalResizeDrag{}
										s.Invalidate()
									}
								})
							}
						})
					}
				})
			})
			if rBounds.ShowLateRail {
				s.renderCalendarFoldRail(tok, "rcal-fold-late", "☾ 22–24", false, func() {
					ex.expandRight24h = true
					s.bumpRightCalRev()
					s.Invalidate()
				})
			} else if ex.expandRight24h && !rBounds.HasLateSteps {
				s.renderCalendarFoldRail(tok, "rcal-fold-collapse-bot", "☾ 22–24 · 收起", true, func() {
					ex.expandRight24h = false
					s.bumpRightCalRev()
					s.Invalidate()
				})
			}
		})
	})
}

func (s *Shell) renderRightCalendarWeekView(tok theme.Tokens, curDate time.Time, ymd, todayYMD string, exps []ExperimentItem) {
	wd := int(curDate.Weekday())
	if wd == 0 {
		wd = 7
	}
	mon := curDate.AddDate(0, 0, -(wd - 1))
	wdNames := []string{"一", "二", "三", "四", "五", "六", "日"}

	// 7-day interactive rhythm strip
	ui.Row().Key("rcal-week-strip").Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing8), float32(tok.Spacing8)),
		style.Gap(2),
	).Children(func() {
		for i := 0; i < 7; i++ {
			d := mon.AddDate(0, 0, i)
			dYMD := d.Format("2006-01-02")
			isSel := dYMD == ymd
			isToday := dYMD == todayYMD
			blks, unt, _, _, _ := s.collectRightCalDayData(dYMD, exps)
			hasActive := false
			hasAny := len(blks)+len(unt) > 0
			for _, b := range blks {
				if b.isActiveDoc {
					hasActive = true
					break
				}
			}
			bg := style.Transparent
			numCol := tok.Text
			if isSel {
				bg = tok.AccentSoftBg
				numCol = tok.Accent
			} else if isToday {
				numCol = tok.Accent
			}
			cell := ui.ButtonBase().Key("rcal-wk-day-"+dYMD).
				Style(
					style.Grow(1),
					style.MinWidth(0),
					style.Direction(style.Vertical),
					style.Align(style.Center),
					style.Padding(float32(tok.Spacing4), 2),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(bg),
					style.Gap(2),
					style.Cursor(style.CursorPointer),
					style.Hover(style.Background(tok.GhostHover)),
				).Label(dYMD)
			cell.Children(func() {
				ui.Text(wdNames[i]).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ui.Text(fmt.Sprintf("%d", d.Day())).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.FontFeatures("tnum"), style.TextColor(numCol))
				dotCol := style.Transparent
				if hasActive {
					dotCol = tok.Accent
				} else if hasAny {
					dotCol = tok.BorderStrong
				}
				ui.Box().Style(style.Width(4), style.Height(4), style.Radius(float32(tok.PillRadius)), style.Background(dotCol))
			})
			cell.OnClick(func() {
				s.RightCalendarDateYMD = dYMD
				s.SelectedDate = dYMD
				s.Invalidate()
			})
		}
	})
	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

	// Week chronological agenda cards
	ui.ScrollView().Key("rcal-week-scroll").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Gap(float32(tok.Spacing12))).Children(func() {
			renderedDays := 0
			for i := 0; i < 7; i++ {
				d := mon.AddDate(0, 0, i)
				dYMD := d.Format("2006-01-02")
				blks, unt, hSec, wSec, _ := s.collectRightCalDayData(dYMD, exps)
				if len(blks) == 0 && len(unt) == 0 && dYMD != ymd {
					continue
				}
				renderedDays++
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
						hdrCol := tok.TextMuted
						if dYMD == ymd {
							hdrCol = tok.Accent
						}
						dayBtn := ui.ButtonBase().Key("rcal-wk-jump-" + dYMD).Style(style.Background(style.Transparent), style.Cursor(style.CursorPointer)).Label(dYMD)
						dayBtn.Children(func() {
							ui.Text(fmt.Sprintf("%d月%d日 · %s", d.Month(), d.Day(), rightCalWeekdayZH(d.Weekday()))).Style(
								style.FontSize(float32(tok.TextMeta)),
								style.FontWeight(style.Semibold),
								style.FontFeatures("tnum"),
								style.TextColor(hdrCol),
							)
						})
						dayBtn.OnClick(func() {
							s.RightCalendarDateYMD = dYMD
							s.RightCalendarMode = RightCalDay
							s.Invalidate()
						})
						if hSec+wSec > 0 {
							ui.Text(formatRightCalSecCompact(hSec+wSec)).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
						}
					})
					if len(blks) == 0 && len(unt) == 0 {
						ui.Text("暂无排程").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted.Alpha(0.7)))
					}
					for bi, b := range blks {
						b := b
						durLbl := formatRightCalSecCompact(b.durationMin * 60)
						if b.overnight {
							durLbl = "过夜"
						}
						s.renderRightCalAgendaRow(tok, fmt.Sprintf("wk-%s-%d", dYMD, bi), b.stepTitle, formatClockHHMM(b.startMin), durLbl, b.actionKind == "wait", b.isActiveDoc, func() {
							if s.OnCalendarOpenStep != nil {
								s.OnCalendarOpenStep(b.relPath, b.stepID)
							}
						})
					}
					for uiIdx, u := range unt {
						u := u
						title := u.stepTitle
						if u.isWholeDoc {
							title = u.expTitle
						}
						s.renderRightCalAgendaRow(tok, fmt.Sprintf("wku-%s-%d", dYMD, uiIdx), title, "待定", "", false, u.isActiveDoc, func() {
							if s.OnCalendarOpenStep != nil {
								s.OnCalendarOpenStep(u.relPath, u.stepID)
							}
						})
					}
				})
			}
			if renderedDays == 0 {
				ui.Text("本周暂无实验排程").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			}
		})
	})
}

func (s *Shell) renderRightCalendarMonthView(tok theme.Tokens, curDate time.Time, ymd, todayYMD string, exps []ExperimentItem) {
	firstOfMonth := time.Date(curDate.Year(), curDate.Month(), 1, 0, 0, 0, 0, time.Local)
	startWD := int(firstOfMonth.Weekday())
	if startWD == 0 {
		startWD = 7
	}
	gridStart := firstOfMonth.AddDate(0, 0, -(startWD - 1))
	wdNames := []string{"一", "二", "三", "四", "五", "六", "日"}

	// Precompute day dot presence for fast 42-cell paint
	hasActiveByDate := map[string]bool{}
	hasAnyByDate := map[string]bool{}
	activePath := strings.TrimSpace(s.CurrentDocRelPath)
	if s.LiveDocSchedule != nil && strings.TrimSpace(s.LiveDocSchedule.RelPath) != "" {
		activePath = s.LiveDocSchedule.RelPath
	}
	for _, exp := range exps {
		isAct := activePath != "" && exp.FilePath == activePath
		if exp.Date != "" {
			hasAnyByDate[exp.Date] = true
			if isAct {
				hasActiveByDate[exp.Date] = true
			}
		}
		for _, st := range exp.DaySteps {
			sd := resolveDayStepDateYMD(exp.Date, st)
			if sd != "" {
				hasAnyByDate[sd] = true
				if isAct {
					hasActiveByDate[sd] = true
				}
			}
		}
	}

	ui.Column().Key("rcal-month-grid").Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing8), float32(tok.Spacing8)),
		style.Gap(2),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill)).Children(func() {
			for _, w := range wdNames {
				ui.Box().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Text(w).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				})
			}
		})
		for row := 0; row < 6; row++ {
			ui.Row().Style(style.Width(style.Fill)).Children(func() {
				for col := 0; col < 7; col++ {
					d := gridStart.AddDate(0, 0, row*7+col)
					dYMD := d.Format("2006-01-02")
					inMonth := d.Month() == curDate.Month()
					isSel := dYMD == ymd
					isToday := dYMD == todayYMD
					bg := style.Transparent
					fg := tok.Text
					if !inMonth {
						fg = tok.TextMuted.Alpha(0.45)
					}
					if isSel {
						bg = tok.AccentSoftBg
						fg = tok.Accent
					} else if isToday {
						fg = tok.Accent
					}
					cell := ui.ButtonBase().Key("rcal-mo-" + dYMD).
						Style(
							style.Grow(1),
							style.Height(float32(tok.Spacing24)+float32(tok.Spacing4)),
							style.Direction(style.Vertical),
							style.Align(style.Center),
							style.Justify(style.Center),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(bg),
							style.Gap(1),
							style.Cursor(style.CursorPointer),
							style.Hover(style.Background(tok.GhostHover)),
						).Label(dYMD)
					cell.Children(func() {
						ui.Text(fmt.Sprintf("%d", d.Day())).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(fg))
						dotCol := style.Transparent
						if hasActiveByDate[dYMD] {
							dotCol = tok.Accent
						} else if hasAnyByDate[dYMD] {
							dotCol = tok.BorderStrong
						}
						ui.Box().Style(style.Width(4), style.Height(4), style.Radius(float32(tok.PillRadius)), style.Background(dotCol))
					})
					cell.OnClick(func() {
						s.RightCalendarDateYMD = dYMD
						s.SelectedDate = dYMD
						s.Invalidate()
					})
				}
			})
		}
	})
	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

	// Selected day's clean summary + 1-click jump to Day timeline
	blks, unt, _, _, _ := s.collectRightCalDayData(ymd, exps)
	ui.ScrollView().Key("rcal-month-agenda").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
				ui.Text(fmt.Sprintf("%d月%d日 · %s", curDate.Month(), curDate.Day(), rightCalWeekdayZH(curDate.Weekday()))).Style(
					style.FontSize(float32(tok.TextData)),
					style.FontWeight(style.Semibold),
					style.FontFeatures("tnum"),
					style.TextColor(tok.Text),
				)
				dayBtn := ui.ButtonBase().Key("rcal-mo-to-day").
					Style(
						style.Height(float32(tok.Spacing20)+2),
						style.Padding(0, float32(tok.Spacing8)),
						style.Radius(float32(tok.PillRadius)),
						style.Background(tok.Elevated),
						style.Align(style.Center),
						style.Cursor(style.CursorPointer),
						style.Hover(style.Background(tok.GhostHover)),
					).Label("查看日时间轴")
				dayBtn.Children(func() {
					ui.Text("日时间轴").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				})
				dayBtn.OnClick(func() {
					s.RightCalendarMode = RightCalDay
					s.Invalidate()
				})
			})
			if len(blks) == 0 && len(unt) == 0 {
				ui.Text("当日暂无排程").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			}
			for bi, b := range blks {
				b := b
				durLbl := formatRightCalSecCompact(b.durationMin * 60)
				if b.overnight {
					durLbl = "过夜"
				}
				s.renderRightCalAgendaRow(tok, fmt.Sprintf("mo-%d", bi), b.stepTitle, formatClockHHMM(b.startMin), durLbl, b.actionKind == "wait", b.isActiveDoc, func() {
					if s.OnCalendarOpenStep != nil {
						s.OnCalendarOpenStep(b.relPath, b.stepID)
					}
				})
			}
			for uiIdx, u := range unt {
				u := u
				title := u.stepTitle
				if u.isWholeDoc {
					title = u.expTitle
				}
				s.renderRightCalAgendaRow(tok, fmt.Sprintf("mou-%d", uiIdx), title, "待定", "", false, u.isActiveDoc, func() {
					if s.OnCalendarOpenStep != nil {
						s.OnCalendarOpenStep(u.relPath, u.stepID)
					}
				})
			}
		})
	})
}

func (s *Shell) renderRightCalAgendaRow(tok theme.Tokens, key, title, timeLbl, durLbl string, isWait, isActive bool, onClick func()) {
	bg := tok.Elevated.Alpha(0.55)
	if isActive {
		bg = tok.Surface
	}
	row := ui.ButtonBase().Key("rcal-row-" + key).
		Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing8), float32(tok.Spacing8)),
			style.Radius(float32(tok.ControlRadius)),
			style.Background(bg),
			style.BorderWidth(1),
			style.BorderColor(tok.BorderSubtle),
			style.Align(style.Center),
			style.Gap(float32(tok.Spacing8)),
			style.Cursor(style.CursorPointer),
			style.Hover(style.Background(tok.GhostHover)),
		).Label(title)
	row.Children(func() {
		barCol := tok.BorderStrong
		if isActive {
			barCol = tok.Accent
		}
		if isWait {
			barCol = barCol.Alpha(0.55)
		}
		ui.Box().Style(style.Width(3), style.Height(float32(tok.Spacing16)), style.Radius(float32(tok.PillRadius)), style.Background(barCol), style.NoShrink(true))
		ui.Text(timeLbl).Style(style.Width(float32(tok.Spacing32)+4), style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.SingleLine(true), style.NoShrink(true))
		ui.Text(title).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
		if durLbl != "" {
			ui.Text(durLbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.SingleLine(true), style.NoShrink(true))
		}
	})
	row.OnClick(onClick)
}
