package shell

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCal_ResolveDayHourBounds_AdaptiveAndFoldRails(t *testing.T) {
	// Default normal day (09:00-17:00) keeps 07:00-22:00 window with both slim fold rails.
	b := resolveDayHourBounds(9*60, 17*60, true, false)
	if b.StartHr != 7 || b.EndHr != 22 || b.HasEarlySteps || b.HasLateSteps || !b.ShowEarlyRail || !b.ShowLateRail {
		t.Fatalf("normal day bounds unexpected: %+v", b)
	}

	// Early step at 06:15 expands startHr to 6 and hides early fold rail.
	bEarly := resolveDayHourBounds(6*60+15, 17*60, true, false)
	if bEarly.StartHr != 6 || !bEarly.HasEarlySteps || bEarly.ShowEarlyRail || !bEarly.ShowLateRail {
		t.Fatalf("early step bounds unexpected: %+v", bEarly)
	}

	// Midnight step at 00:15 expands startHr to 0.
	bMid := resolveDayHourBounds(15, 9*60, true, false)
	if bMid.StartHr != 0 || !bMid.HasEarlySteps || bMid.ShowEarlyRail {
		t.Fatalf("midnight step bounds unexpected: %+v", bMid)
	}

	// Late step at 22:30-23:30 expands endHr to 23 and hides late fold rail.
	bLate := resolveDayHourBounds(10*60, 23*60+30, true, false)
	if bLate.EndHr != 23 || !bLate.HasLateSteps || bLate.ShowLateRail || !bLate.ShowEarlyRail {
		t.Fatalf("late step bounds unexpected: %+v", bLate)
	}

	// Overnight ending at 24:00 covers row 23 (23:00-24:00).
	bOver := resolveDayHourBounds(23*60, 24*60, true, false)
	if bOver.EndHr != 23 || !bOver.HasLateSteps || bOver.ShowLateRail {
		t.Fatalf("overnight step bounds unexpected: %+v", bOver)
	}

	// Manual full-24h toggle expands 0..23 with no fold rails.
	bFull := resolveDayHourBounds(9*60, 17*60, true, true)
	if bFull.StartHr != 0 || bFull.EndHr != 23 || bFull.ShowEarlyRail || bFull.ShowLateRail {
		t.Fatalf("full 24h bounds unexpected: %+v", bFull)
	}
}

func TestCal_DayView_EarlyAndLateStepsRendered_NoCutoff(t *testing.T) {
	s := &Shell{
		TodayDate:      "2026-07-20",
		SelectedDate:   "2026-07-20",
		CalendarCursor: "2026-07-20",
		CalendarMode:   2,
		Experiments: []ExperimentItem{
			{
				ID:           "exp-night",
				FilePath:     "proj/night.md",
				Title:        "早夜班实验",
				Date:         "2026-07-20",
				Stage:        StageInProgress,
				StartTimeSet: true,
				StartHour:    5.5,
				DaySteps: []CalendarDayStep{
					{StepID: "early1", Title: "晨间给药", DateYMD: "2026-07-20", AtHHMM: "05:30", StartMin: 5*60 + 30, HasDuration: true, DurationMin: 30, ActionKind: "hands_on"},
					{StepID: "late1", Title: "夜间收样", DateYMD: "2026-07-20", AtHHMM: "23:00", StartMin: 23 * 60, HasDuration: true, DurationMin: 45, ActionKind: "hands_on"},
				},
			},
		},
	}
	s.OpenCalendarTab()
	tt := render(s.page, 1280, 900)
	tt.Frame()
	tt.Frame()

	for _, want := range []string{"05:00", "23:00", "晨间给药", "夜间收样"} {
		if !tt.HasText(want) {
			t.Fatalf("expected early/late step & hour label %q visible (no 07:00-22:00 cutoff); texts=%v", want, tt.Texts())
		}
	}
}

func TestCal_DayView_FoldRailsToggleFull24h(t *testing.T) {
	s := &Shell{
		TodayDate:      "2026-07-20",
		SelectedDate:   "2026-07-20",
		CalendarCursor: "2026-07-20",
		CalendarMode:   2,
		Experiments: []ExperimentItem{
			{
				ID:           "exp-mid",
				FilePath:     "proj/mid.md",
				Title:        "日间实验",
				Date:         "2026-07-20",
				Stage:        StageReady,
				StartTimeSet: true,
				StartHour:    10.0,
				DaySteps: []CalendarDayStep{
					{StepID: "s1", Title: "常规加样", DateYMD: "2026-07-20", AtHHMM: "10:00", StartMin: 10 * 60, HasDuration: true, DurationMin: 60, ActionKind: "hands_on"},
				},
			},
		},
	}
	s.OpenCalendarTab()
	tt := render(s.page, 1280, 900)
	tt.Frame()
	tt.Frame()

	if !tt.HasText("☾ 00–07") || !tt.HasText("☾ 22–24") {
		t.Fatalf("expected both slim fold rails on normal day; texts=%v", tt.Texts())
	}
	if tt.HasText("00:00") {
		t.Fatalf("expected 00:00 folded before clicking rail")
	}

	tt.Click("☾ 00–07")
	tt.Frame()
	tt.Frame()
	if !tt.HasText("00:00") || !tt.HasText("23:00") {
		t.Fatalf("expected full 24h expanded after clicking early fold rail; texts=%v", tt.Texts())
	}
}

func TestCal_DayView_StickyGutterOnMultiLaneHScroll(t *testing.T) {
	exps := make([]ExperimentItem, 0, 6)
	for i := 0; i < 6; i++ {
		exps = append(exps, ExperimentItem{
			ID:           fmt.Sprintf("lane-%d", i),
			FilePath:     fmt.Sprintf("proj/lane_%d.md", i),
			Title:        fmt.Sprintf("并行泳道 %d", i+1),
			Date:         "2026-07-20",
			Stage:        StageInProgress,
			StartTimeSet: true,
			StartHour:    9.0,
			DaySteps: []CalendarDayStep{
				{StepID: "s1", Title: fmt.Sprintf("操作 %d", i+1), DateYMD: "2026-07-20", AtHHMM: "09:00", StartMin: 9 * 60, HasDuration: true, DurationMin: 60, ActionKind: "hands_on"},
			},
		})
	}
	s := &Shell{
		TodayDate:      "2026-07-20",
		SelectedDate:   "2026-07-20",
		CalendarCursor: "2026-07-20",
		CalendarMode:   2,
		Experiments:    exps,
	}
	s.OpenCalendarTab()
	tt := render(s.page, 1024, 768)
	tt.Frame()
	tt.Frame()

	gutterRect, okG := tt.Find("固定时间轴")
	axisRect, okA := tt.Find("日视图时间轴")
	if !okG || !okA {
		t.Fatalf("expected pinned gutter (固定时间轴) and lane axis (日视图时间轴): okG=%v okA=%v texts=%v", okG, okA, tt.Texts())
	}
	if gutterRect.X+gutterRect.W > axisRect.X+2 {
		t.Fatalf("expected sticky time gutter strictly left of scrollable lane axis: gutter=%+v axis=%+v", gutterRect, axisRect)
	}
}

func TestCal_WeekView_BlankDoubleClickOpensPopoverNoJunkCreate(t *testing.T) {
	junkCreateCalls := 0
	var appendedRel, appendedTitle, appendedYMD, appendedAt, appendedMode string
	var appendedDur int
	s := &Shell{
		TodayDate:      "2026-07-20",
		SelectedDate:   "2026-07-20",
		CalendarCursor: "2026-07-20",
		CalendarMode:   1,
		Experiments: []ExperimentItem{
			{
				ID:           "exp-a",
				FilePath:     "proj/a.md",
				Title:        "对照实验 A",
				Date:         "2026-07-20",
				Stage:        StageReady,
				StartTimeSet: false,
			},
		},
		OnCreateForDateTime: func(dateYMD, startTimeHHMM string) {
			junkCreateCalls++
		},
	}
	s.SetCalendarExtraCallbacks(CalendarExtraCallbacks{
		OnAppendStep: func(relPath, title, dateYMD, atHHMM string, durationMin int, mode string) error {
			appendedRel, appendedTitle, appendedYMD, appendedAt, appendedDur, appendedMode = relPath, title, dateYMD, atHHMM, durationMin, mode
			return nil
		},
		ListFolders: func() []string { return []string{"", "proj"} },
	})
	s.OpenCalendarTab()
	tt := render(s.page, 1280, 860)
	tt.Frame()
	tt.Frame()

	axisRect, okAxis := tt.Find("周视图时间轴")
	if !okAxis {
		t.Fatalf("missing 周视图时间轴")
	}
	rowH := axisRect.H / float32(22-7+1)
	colW := (axisRect.W - 56) / 7.0
	// Double-click blank Tuesday 10:00 slot
	pt := ui.Point{X: axisRect.X + 56 + colW*1.5, Y: axisRect.Y + 3.0*rowH}
	tt.ClickAt(pt)
	tt.ClickAt(pt)
	tt.Frame()
	tt.Frame()

	if junkCreateCalls != 0 {
		t.Fatalf("blank double-click MUST NEVER silently call OnCreateForDateTime to dump junk root files (called %d times)", junkCreateCalls)
	}
	if !tt.HasText("追加步骤") || !tt.HasText("排入待定时") || !tt.HasText("新建实验") {
		t.Fatalf("expected 3-destination slot schedule popover; texts=%v", tt.Texts())
	}
	foundHeader := false
	for _, tx := range tt.Texts() {
		if strings.Contains(tx, "━━━") {
			foundHeader = true
			break
		}
	}
	if !foundHeader {
		t.Fatalf("expected range header (HH:MM ━━━ HH:MM · Nm) in popover; texts=%v", tt.Texts())
	}

	tt.Click("确认安排")
	tt.Frame()
	if appendedRel != "proj/a.md" || appendedYMD != "2026-07-21" || appendedDur != 60 || appendedMode != "hands_on" {
		t.Fatalf("OnAppendStep unexpected args: rel=%q title=%q ymd=%q at=%q dur=%d mode=%q",
			appendedRel, appendedTitle, appendedYMD, appendedAt, appendedDur, appendedMode)
	}
}

func TestCal_WeekView_BlankVerticalDragSelectOpensRangePopover(t *testing.T) {
	junkCreateCalls := 0
	s := &Shell{
		TodayDate:      "2026-07-20",
		SelectedDate:   "2026-07-20",
		CalendarCursor: "2026-07-20",
		CalendarMode:   1,
		Experiments: []ExperimentItem{
			{
				ID:           "exp-drag-rng",
				FilePath:     "proj/r.md",
				Title:        "范围实验",
				Date:         "2026-07-20",
				Stage:        StageReady,
				StartTimeSet: false,
			},
		},
		OnCreateForDateTime: func(dateYMD, startTimeHHMM string) {
			junkCreateCalls++
		},
	}
	s.OpenCalendarTab()
	tt := render(s.page, 1280, 860)
	tt.Frame()
	tt.Frame()

	axisRect, okAxis := tt.Find("周视图时间轴")
	if !okAxis {
		t.Fatalf("missing 周视图时间轴")
	}
	rowH := axisRect.H / float32(22-7+1)
	colW := (axisRect.W - 56) / 7.0
	from := ui.Point{X: axisRect.X + 56 + colW*2.5, Y: axisRect.Y + 3.0*rowH} // Wed 10:00
	to := ui.Point{X: from.X, Y: axisRect.Y + 4.5*rowH}                      // Wed 11:30 (90m)
	tt.Drag(from, to)
	tt.Frame()
	tt.Frame()

	if junkCreateCalls != 0 {
		t.Fatalf("blank drag-select must NEVER call OnCreateForDateTime")
	}
	if !tt.HasText("10:00 ━━━ 11:30 · 90m") {
		t.Fatalf("expected range header '10:00 ━━━ 11:30 · 90m'; texts=%v", tt.Texts())
	}
}

func TestCal_WeekView_TimedBlockDragMoveAndEscCancel(t *testing.T) {
	var setCalls int
	var gotRel, gotDate, gotHHMM string
	s := &Shell{
		TodayDate:      "2026-07-20",
		SelectedDate:   "2026-07-20",
		CalendarCursor: "2026-07-20",
		CalendarMode:   1,
		Experiments: []ExperimentItem{
			{
				ID:           "wk-drag-1",
				FilePath:     "proj/move.md",
				Title:        "可拖移实验",
				Date:         "2026-07-20",
				Stage:        StageReady,
				StartTimeSet: true,
				StartHour:    9.0,
				DurationMin:  60,
			},
		},
		OnCalendarSetStartTime: func(relPath, dateYMD, startHHMM string) {
			setCalls++
			gotRel, gotDate, gotHHMM = relPath, dateYMD, startHHMM
		},
	}
	s.OpenCalendarTab()
	tt := render(s.page, 1280, 860)
	tt.Frame()
	tt.Frame()

	blkRect, okBlk := tt.Find("可拖移实验")
	axisRect, okAxis := tt.Find("周视图时间轴")
	if !okBlk || !okAxis {
		t.Fatalf("missing timed block or week axis: blk=%v axis=%v", okBlk, okAxis)
	}
	rowH := axisRect.H / float32(22-7+1)
	colW := (axisRect.W - 56) / 7.0
	from := rectCenter(blkRect)
	to := ui.Point{X: from.X + colW, Y: axisRect.Y + 4.0*rowH} // Tue 11:00
	tt.Drag(from, to)
	tt.Frame()

	if setCalls != 1 || gotRel != "proj/move.md" || gotDate != "2026-07-21" || gotHHMM != "11:00" {
		t.Fatalf("week timed block drag-move got (%d, %q, %q, %q), want (1, proj/move.md, 2026-07-21, 11:00)",
			setCalls, gotRel, gotDate, gotHHMM)
	}

	// Verify cancelActiveCalendarDrags cleanly cancels weekTimedDrag, blankRangeDrag, slotPopover, and rightCalDrag.
	ex := s.calExtra()
	ex.weekTimedDrag.active = true
	ex.blankRangeDrag.active = true
	ex.slotPopover.open = true
	s.rightCalDrag.active = true
	if !s.cancelActiveCalendarDrags() {
		t.Fatalf("expected cancelActiveCalendarDrags to return true")
	}
	if ex.weekTimedDrag.active || ex.blankRangeDrag.active || ex.slotPopover.open || s.rightCalDrag.active {
		t.Fatalf("expected all active drags/popovers cleared after Esc cancel")
	}
}

func TestCal_RightCalendarDrawer_Adaptive24hAndFoldRails(t *testing.T) {
	s := &Shell{
		TodayDate:            "2026-07-20",
		SelectedDate:         "2026-07-20",
		RightCalendarDateYMD: "2026-07-20",
		RightOpen:            true,
		RightTab:             RightTabCalendar,
		Experiments: []ExperimentItem{
			{
				ID:           "rc-night",
				FilePath:     "proj/rc_night.md",
				Title:        "过夜实验",
				Date:         "2026-07-20",
				Stage:        StageInProgress,
				StartTimeSet: true,
				StartHour:    5.5,
				DaySteps: []CalendarDayStep{
					{StepID: "e1", Title: "清晨取样", DateYMD: "2026-07-20", AtHHMM: "05:30", StartMin: 5*60 + 30, HasDuration: true, DurationMin: 30, ActionKind: "hands_on"},
					{StepID: "l1", Title: "深夜复检", DateYMD: "2026-07-20", AtHHMM: "23:00", StartMin: 23 * 60, HasDuration: true, DurationMin: 45, ActionKind: "hands_on"},
				},
			},
		},
	}
	s.OpenRightCalendarDrawer()
	tt := render(s.RenderSplitView, 1280, 900)
	tt.Frame()
	tt.Frame()

	for _, want := range []string{"05:00", "23:00", "清晨取样", "深夜复检"} {
		if !tt.HasText(want) {
			t.Fatalf("right calendar drawer missing %q; texts=%v", want, tt.Texts())
		}
	}

	// Normal day shows fold rails.
	s2 := &Shell{
		TodayDate:            "2026-07-20",
		SelectedDate:         "2026-07-20",
		RightCalendarDateYMD: "2026-07-20",
	}
	s2.OpenRightCalendarDrawer()
	tt2 := render(s2.RenderSplitView, 1280, 900)
	tt2.Frame()
	tt2.Frame()
	if !tt2.HasText("☾ 00–07") || !tt2.HasText("☾ 22–24") {
		t.Fatalf("right calendar drawer expected fold rails on normal day; texts=%v", tt2.Texts())
	}
}
