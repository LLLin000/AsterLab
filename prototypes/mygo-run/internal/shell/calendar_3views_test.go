package shell

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/LLLin000/AsterUI/geo"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/vault"
)

func rectCenter(r ui.Rect) ui.Point {
	return ui.Point{X: r.X + r.W*0.5, Y: r.Y + r.H*0.5}
}

func TestCalendar3Views_ModeSwitchMonthWeekDayAndSpans(t *testing.T) {
	s := &Shell{
		TodayDate:      "2026-07-20",
		SelectedDate:   "2026-07-20",
		CalendarCursor: "2026-07-20",
		CalendarMode:   0,
		Experiments: []ExperimentItem{
			{
				ID:           "proj/tumor.md",
				FilePath:     "proj/tumor.md",
				Title:        "荷瘤小鼠药效评估",
				Date:         "2026-07-20",
				Duration:     "14d",
				EndDateYMD:   "2026-08-03",
				SpanDays:     15,
				StartTimeSet: true,
				StartHour:    9.0,
				Stage:        StageInProgress,
				DaySteps: []CalendarDayStep{
					{StepID: "d0-seed", Title: "接种建模", DateYMD: "2026-07-20", DayOffset: 0, AtHHMM: "09:00", StartMin: 9 * 60, HasDuration: true, DurationMin: 60, ActionKind: "hands_on"},
					{StepID: "d3-dose", Title: "首次给药", DateYMD: "2026-07-23", DayOffset: 3, AtHHMM: "10:00", StartMin: 10 * 60, HasDuration: true, DurationMin: 45, ActionKind: "hands_on"},
					{StepID: "d14-end", Title: "终末取材", DateYMD: "2026-08-03", DayOffset: 14, AtHHMM: "09:00", StartMin: 9 * 60, HasDuration: true, DurationMin: 90, ActionKind: "hands_on"},
				},
			},
		},
	}
	s.OpenCalendarTab()

	// Verify resolveExperimentSpan pure math: max(date+duration, maxStepDate)
	startYMD, endYMD, spanDays, ms := resolveExperimentSpan(s.Experiments[0], nil)
	if startYMD != "2026-07-20" || endYMD != "2026-08-03" || spanDays != 15 {
		t.Fatalf("resolveExperimentSpan = (%q, %q, %d), want (2026-07-20, 2026-08-03, 15)", startYMD, endYMD, spanDays)
	}
	if ms["2026-07-20"] != "D0" || ms["2026-07-23"] != "D3" || ms["2026-08-03"] != "D14" || ms["2026-07-21"] != "" {
		t.Fatalf("unexpected milestone badges: %+v", ms)
	}

	tt := render(s.page, 1280, 840)
	tt.Frame()
	tt.Frame()

	// Month view renders macro span band with D0 & D3 milestone markers, zero step clutter
	if !tt.HasText("荷瘤小鼠药效评估") || !tt.HasText("D0") || !tt.HasText("D3") {
		t.Fatalf("month view missing span band or D0/D3 milestones: texts=%v", tt.Texts())
	}

	// Switch Month -> Week
	if err := tt.Click("周"); err != nil {
		t.Fatalf("click 周 failed: %v", err)
	}
	tt.Frame()
	if s.CalendarMode != 1 || !tt.HasText("全天") || !tt.HasText("08:00") {
		t.Fatalf("expected Week View active (mode=1), got mode=%d texts=%v", s.CalendarMode, tt.Texts())
	}

	// Switch Week -> Day
	if err := tt.Click("日"); err != nil {
		t.Fatalf("click 日 failed: %v", err)
	}
	tt.Frame()
	if s.CalendarMode != 2 {
		t.Fatalf("expected Day View active (mode=2), got %d", s.CalendarMode)
	}
	if !tt.HasText("2026 年 7 月 20 日 · 周一") {
		t.Fatalf("expected readable Chinese Day View date heading, texts=%v", tt.Texts())
	}
	if !tt.HasText("接种建模") {
		t.Fatalf("expected D0 step 接种建模 in Day View, texts=%v", tt.Texts())
	}

	// Navigate next day (+1d) and prev day (-1d) in Day View
	if err := tt.Click("下一时段"); err != nil {
		t.Fatalf("click next day failed: %v", err)
	}
	tt.Frame()
	if s.CalendarCursor != "2026-07-21" || s.SelectedDate != "2026-07-21" {
		t.Fatalf("expected +1d to 2026-07-21, got cursor=%q sel=%q", s.CalendarCursor, s.SelectedDate)
	}
	if !tt.HasText("2026 年 7 月 21 日 · 周二") || !tt.HasText("当日暂无已排期实验") {
		t.Fatalf("expected empty Day View on 2026-07-21, texts=%v", tt.Texts())
	}

	if err := tt.Click("上一时段"); err != nil {
		t.Fatalf("click prev day failed: %v", err)
	}
	tt.Frame()
	if s.CalendarCursor != "2026-07-20" || s.SelectedDate != "2026-07-20" {
		t.Fatalf("expected -1d back to 2026-07-20, got cursor=%q sel=%q", s.CalendarCursor, s.SelectedDate)
	}

	// Switch Day -> Month cleanly
	if err := tt.Click("月"); err != nil {
		t.Fatalf("click 月 failed: %v", err)
	}
	tt.Frame()
	if s.CalendarMode != 0 {
		t.Fatalf("expected Month View active (mode=0), got %d", s.CalendarMode)
	}
}

func TestCalendar3Views_WeekViewUntimedStripAndDragToTimeAxis(t *testing.T) {
	var gotRel, gotDate, gotHHMM string
	var setCalls int

	s := &Shell{
		TodayDate:      "2026-07-20",
		SelectedDate:   "2026-07-20",
		CalendarCursor: "2026-07-20",
		CalendarMode:   1, // Week View
		Experiments: []ExperimentItem{
			{
				ID:           "proj/elisa.md",
				FilePath:     "proj/elisa.md",
				Title:        "ELISA 标准曲线",
				Date:         "2026-07-20",
				StartTimeSet: false,
				StartHour:    0,
				DurationMin:  60,
				Stage:        StageReady,
			},
			{
				ID:           "proj/wb.md",
				FilePath:     "proj/wb.md",
				Title:        "Western Blot 转膜",
				Date:         "2026-07-21",
				StartTimeSet: true,
				StartHour:    10.0,
				DurationMin:  90,
				Stage:        StageReady,
				DaySteps: []CalendarDayStep{
					{StepID: "wb-1", Title: "装夹转膜", DateYMD: "2026-07-21", AtHHMM: "10:00", StartMin: 10 * 60, HasDuration: true, DurationMin: 30, ActionKind: "hands_on"},
					{StepID: "wb-2", Title: "冰浴恒流转膜", DateYMD: "2026-07-21", AtHHMM: "10:30", StartMin: 10*60 + 30, HasDuration: true, DurationMin: 60, ActionKind: "wait"},
				},
			},
		},
		OnCalendarSetStartTime: func(relPath, dateYMD, startHHMM string) {
			setCalls++
			gotRel = relPath
			gotDate = dateYMD
			gotHHMM = startHHMM
		},
	}
	s.OpenCalendarTab()

	tt := render(s.page, 1280, 860)
	tt.Frame()
	tt.Frame()

	stripRect, okStrip := tt.Find("周视图全天栏")
	pillRect, okPill := tt.Find("ELISA 标准曲线")
	axisRect, okAxis := tt.Find("周视图时间轴")
	if !okStrip || !okPill || !okAxis {
		t.Fatalf("missing week elements: strip=%v pill=%v axis=%v texts=%v", okStrip, okPill, okAxis, tt.Texts())
	}
	// Verify untimed experiment starts inside the top unscheduled strip
	if pillRect.Y < stripRect.Y-1 || pillRect.Y+pillRect.H > stripRect.Y+stripRect.H+1 {
		t.Fatalf("expected untimed pill inside top unscheduled strip: pill=%+v strip=%+v", pillRect, stripRect)
	}

	// Compute target point on Monday's column (same X as pill center) at exact 09:00 slot
	rowH := axisRect.H / float32(22-7+1)
	from := rectCenter(pillRect)
	targetY := axisRect.Y + 2.0*rowH // 07:00 + 2h = 09:00
	to := ui.Point{X: from.X, Y: targetY}

	tt.Drag(from, to)
	tt.Frame()

	if setCalls != 1 {
		t.Fatalf("expected OnCalendarSetStartTime called once, got %d", setCalls)
	}
	if gotRel != "proj/elisa.md" || gotDate != "2026-07-20" || gotHHMM != "09:00" {
		t.Fatalf("OnCalendarSetStartTime = (%q, %q, %q), want (proj/elisa.md, 2026-07-20, 09:00)", gotRel, gotDate, gotHHMM)
	}
	if !s.Experiments[0].StartTimeSet || s.Experiments[0].StartHour != 9.0 {
		t.Fatalf("expected in-memory experiment updated to StartTimeSet=true StartHour=9.0, got %+v", s.Experiments[0])
	}

	// After landing, the experiment now lives on the hourly grid below the unscheduled strip
	landedRect, okLanded := tt.Find("ELISA 标准曲线")
	if !okLanded {
		t.Fatalf("expected ELISA 标准曲线 rendered on time axis after drop")
	}
	if landedRect.Y < axisRect.Y {
		t.Fatalf("expected dropped experiment below axis top (%.1f), got rect=%+v", axisRect.Y, landedRect)
	}
}

func TestCalendar3Views_DayViewParallelSwimlanesAndConflictSemantics(t *testing.T) {
	s := &Shell{
		TodayDate:      "2026-07-20",
		SelectedDate:   "2026-07-20",
		CalendarCursor: "2026-07-20",
		CalendarMode:   2, // Day View
		Experiments: []ExperimentItem{
			{
				ID:           "proj/cell.md",
				FilePath:     "proj/cell.md",
				Title:        "L929 细胞传代",
				Date:         "2026-07-20",
				StartTimeSet: true,
				StartHour:    9.0,
				Stage:        StageInProgress,
				DaySteps: []CalendarDayStep{
					{StepID: "a1", Title: "胰酶消化吹打", DateYMD: "2026-07-20", AtHHMM: "09:00", StartMin: 9 * 60, HasDuration: true, DurationMin: 30, ActionKind: "hands_on"},
					{StepID: "a2", Title: "37°C 孵育贴壁", DateYMD: "2026-07-20", AtHHMM: "09:30", StartMin: 9*60 + 30, HasDuration: true, DurationMin: 90, ActionKind: "wait"},
					{StepID: "a3", Title: "镜检拍照", DateYMD: "2026-07-20", AtHHMM: "11:30", StartMin: 11*60 + 30, HasDuration: false, DurationMin: 0, ActionKind: "hands_on"},
				},
			},
			{
				ID:           "proj/qpcr.md",
				FilePath:     "proj/qpcr.md",
				Title:        "RT-qPCR 加样",
				Date:         "2026-07-20",
				StartTimeSet: true,
				StartHour:    10.0,
				Stage:        StageReady,
				DaySteps: []CalendarDayStep{
					// Overlaps ONLY with Exp A's WAIT step (09:30-11:00) -> desirable parallelism, NOT a conflict!
					{StepID: "b1", Title: "96孔板体系加样", DateYMD: "2026-07-20", AtHHMM: "10:00", StartMin: 10 * 60, HasDuration: true, DurationMin: 45, ActionKind: "hands_on"},
				},
			},
		},
	}
	s.OpenCalendarTab()

	// 1. Verify pure conflict detector: hands_on x wait -> ZERO conflicts!
	lanes, _ := collectDaySwimlanes("2026-07-20", s.Experiments, "", true, theme.LightTokens())
	if len(lanes) != 2 {
		t.Fatalf("expected 2 parallel swimlanes, got %d", len(lanes))
	}
	if conflicts := detectDayHandsOnConflicts(lanes, dayStepDragState{}); len(conflicts) != 0 {
		t.Fatalf("hands_on overlapping wait MUST NOT be flagged as conflict, got %+v", conflicts)
	}

	tt := render(s.page, 1280, 860)
	tt.Frame()
	tt.Frame()

	// Both swimlanes render side-by-side
	laneAHdr, okA := tt.Find("L929 细胞传代")
	laneBHdr, okB := tt.Find("RT-qPCR 加样")
	if !okA || !okB || laneBHdr.X <= laneAHdr.X+laneAHdr.W*0.5 {
		t.Fatalf("expected 2 parallel swimlanes side-by-side: A=%+v(%v) B=%+v(%v)", laneAHdr, okA, laneBHdr, okB)
	}
	// Wait step displays parallel availability badge
	if !tt.HasText("孵育空档 · 可并行") {
		t.Fatalf("expected wait step badge '孵育空档 · 可并行', texts=%v", tt.Texts())
	}
	// Milestone tick displays crisp inline label without fabricated duration
	if !tt.HasText("· 11:30 镜检拍照") {
		t.Fatalf("expected zero-height milestone tick '· 11:30 镜检拍照', texts=%v", tt.Texts())
	}
	// Zero conflict pill when hands_on only overlaps wait
	if tt.HasText("操作时间重叠") {
		t.Fatalf("hands_on overlapping wait must NOT show conflict hint, texts=%v", tt.Texts())
	}

	// 2. Now move Exp B's hands_on step to 09:15 so it overlaps Exp A's hands_on (09:00-09:30)
	s.Experiments[1].DaySteps[0].AtHHMM = "09:15"
	s.Experiments[1].DaySteps[0].StartMin = 9*60 + 15
	lanesConflict, _ := collectDaySwimlanes("2026-07-20", s.Experiments, "", true, theme.LightTokens())
	conflicts := detectDayHandsOnConflicts(lanesConflict, dayStepDragState{})
	if len(conflicts) != 1 || conflicts[0].StartMin != 9*60+15 || conflicts[0].EndMin != 9*60+30 {
		t.Fatalf("expected hands_on x hands_on conflict [09:15, 09:30), got %+v", conflicts)
	}
	s.Invalidate()
	tt.Frame()
	if !tt.HasText("操作时间重叠 · 1 处") {
		t.Fatalf("expected gentle pale-yellow conflict hint '操作时间重叠 · 1 处', texts=%v", tt.Texts())
	}
}

func TestCalendar3Views_DayViewDirectManipulationDurationPullMoveAndModeToggle(t *testing.T) {
	type durCall struct {
		rel  string
		step string
		min  int
	}
	type atCall struct {
		rel  string
		step string
		hhmm string
	}
	type modeCall struct {
		rel  string
		step string
		mode string
	}
	type openCall struct {
		rel  string
		step string
	}
	var (
		durCalls  []durCall
		atCalls   []atCall
		modeCalls []modeCall
		openCalls []openCall
	)

	s := &Shell{
		TodayDate:      "2026-07-20",
		SelectedDate:   "2026-07-20",
		CalendarCursor: "2026-07-20",
		CalendarMode:   2,
		Experiments: []ExperimentItem{
			{
				ID:           "proj/cell.md",
				FilePath:     "proj/cell.md",
				Title:        "L929 细胞传代",
				Date:         "2026-07-20",
				StartTimeSet: true,
				StartHour:    9.0,
				Stage:        StageInProgress,
				DaySteps: []CalendarDayStep{
					{StepID: "a1", Title: "胰酶消化吹打", DateYMD: "2026-07-20", AtHHMM: "09:00", StartMin: 9 * 60, HasDuration: true, DurationMin: 30, ActionKind: "hands_on"},
					{StepID: "a3", Title: "镜检拍照", DateYMD: "2026-07-20", AtHHMM: "11:30", StartMin: 11*60 + 30, HasDuration: false, DurationMin: 0, ActionKind: "hands_on"},
				},
			},
		},
		OnCalendarStepUpdateDuration: func(relPath, stepID string, durationMin int) {
			durCalls = append(durCalls, durCall{relPath, stepID, durationMin})
		},
		OnCalendarStepUpdateAt: func(relPath, stepID, atHHMM string) {
			atCalls = append(atCalls, atCall{relPath, stepID, atHHMM})
		},
		OnCalendarStepToggleMode: func(relPath, stepID, nextMode string) {
			modeCalls = append(modeCalls, modeCall{relPath, stepID, nextMode})
		},
		OnCalendarOpenStep: func(relPath, stepID string) {
			openCalls = append(openCalls, openCall{relPath, stepID})
		},
	}
	s.OpenCalendarTab()

	tt := render(s.page, 1280, 900)
	tt.Frame()
	tt.Frame()

	// 1. Direct drag on bottom resize handle of a1 (30m -> 60m)
	cardBefore, okCard := tt.Find("胰酶消化吹打")
	handleRect, okHandle := tt.Find("调节时长 胰酶消化吹打")
	if !okCard || !okHandle {
		t.Fatalf("missing step card or resize handle: card=%v handle=%v", okCard, okHandle)
	}
	from := rectCenter(handleRect)
	// dayRowH = 72px/hr -> 1.2 px/min -> +36px = +30m (30m -> 60m)
	tt.Drag(from, ui.Point{X: from.X, Y: from.Y + 36})
	tt.Frame()

	if len(durCalls) != 1 || durCalls[0] != (durCall{"proj/cell.md", "a1", 60}) {
		t.Fatalf("expected OnCalendarStepUpdateDuration(proj/cell.md, a1, 60), got %+v", durCalls)
	}
	if !s.Experiments[0].DaySteps[0].HasDuration || s.Experiments[0].DaySteps[0].DurationMin != 60 {
		t.Fatalf("expected in-memory a1 DurationMin=60, got %+v", s.Experiments[0].DaySteps[0])
	}
	cardAfter, okCardAfter := tt.Find("胰酶消化吹打")
	if !okCardAfter || cardAfter.H <= cardBefore.H+20 {
		t.Fatalf("expected card visual height to grow after resize drag: before=%.1f after=%.1f", cardBefore.H, cardAfter.H)
	}
	if !tt.HasText("09:00 · 1h") {
		t.Fatalf("expected updated duration text '09:00 · 1h', texts=%v", tt.Texts())
	}

	// 2. Pull down zero-height milestone tick (a3, HasDuration=false) to assign 45m duration
	pullRect, okPull := tt.Find("拉出时长 镜检拍照")
	if !okPull {
		t.Fatalf("missing milestone pull handle '拉出时长 镜检拍照'")
	}
	pullFrom := rectCenter(pullRect)
	// +54px / 1.2 px/min = 45m
	tt.Drag(pullFrom, ui.Point{X: pullFrom.X, Y: pullFrom.Y + 54})
	tt.Frame()

	if len(durCalls) != 2 || durCalls[1] != (durCall{"proj/cell.md", "a3", 45}) {
		t.Fatalf("expected milestone pull to fire OnCalendarStepUpdateDuration(proj/cell.md, a3, 45), got %+v", durCalls)
	}
	if !s.Experiments[0].DaySteps[1].HasDuration || s.Experiments[0].DaySteps[1].DurationMin != 45 {
		t.Fatalf("expected in-memory a3 HasDuration=true DurationMin=45, got %+v", s.Experiments[0].DaySteps[1])
	}
	if !tt.HasText("11:30 · 45m") {
		t.Fatalf("expected pulled milestone converted into duration block '11:30 · 45m', texts=%v", tt.Texts())
	}

	// 3. Click mode toggle pill (hands_on -> wait)
	if err := tt.Click("切换模式 胰酶消化吹打"); err != nil {
		t.Fatalf("click mode toggle failed: %v", err)
	}
	tt.Frame()
	if len(modeCalls) != 1 || modeCalls[0] != (modeCall{"proj/cell.md", "a1", "wait"}) {
		t.Fatalf("expected OnCalendarStepToggleMode(proj/cell.md, a1, wait), got %+v", modeCalls)
	}
	if s.Experiments[0].DaySteps[0].ActionKind != "wait" || !tt.HasText("孵育空档 · 可并行") {
		t.Fatalf("expected a1 toggled to wait with parallel badge, step=%+v texts=%v", s.Experiments[0].DaySteps[0], tt.Texts())
	}

	// 4. Accessible +15m micro-button fallback updates duration cleanly (45m -> 60m)
	if err := tt.Click("延长15分 镜检拍照"); err != nil {
		t.Fatalf("click +15m fallback failed: %v", err)
	}
	tt.Frame()
	if len(durCalls) != 3 || durCalls[2] != (durCall{"proj/cell.md", "a3", 60}) {
		t.Fatalf("expected +15m button to fire OnCalendarStepUpdateDuration(..., a3, 60), got %+v", durCalls)
	}

	// 5. Clicking step title invokes OnCalendarOpenStep
	if err := tt.Click("打开步骤 镜检拍照"); err != nil {
		t.Fatalf("click step title failed: %v", err)
	}
	tt.Frame()
	if len(openCalls) != 1 || openCalls[0] != (openCall{"proj/cell.md", "a3"}) {
		t.Fatalf("expected OnCalendarOpenStep(proj/cell.md, a3), got %+v", openCalls)
	}

	// 6. Drag step body vertically to adjust at time (11:30 -> 12:00)
	stepCard, okStep := tt.Find("镜检拍照")
	if !okStep {
		t.Fatalf("missing 镜检拍照 card for vertical move drag")
	}
	// Grab lower-middle of card body (avoiding top inline buttons and bottom 8px resize handle)
	moveFrom := ui.Point{X: stepCard.X + stepCard.W*0.5, Y: stepCard.Y + stepCard.H - 18}
	tt.Drag(moveFrom, ui.Point{X: moveFrom.X, Y: moveFrom.Y + 36}) // +36px = +30m
	tt.Frame()
	if len(atCalls) != 1 || atCalls[0] != (atCall{"proj/cell.md", "a3", "12:00"}) {
		t.Fatalf("expected OnCalendarStepUpdateAt(proj/cell.md, a3, 12:00), got %+v", atCalls)
	}
}

func TestHomeUnscheduledPlainNotesDoNotPollutePendingQueue(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	s := &Shell{
		TodayDate: "2026-07-20",
		HomeDate:  "2026-07-20",
		VaultFiles: []vault.FileEntry{
			{RelPath: "notes/reading.md", Name: "reading", Folder: "notes", Title: "Nature 文献摘录笔记", Date: "", Status: "", ModTime: time.Date(2026, 7, 20, 10, 0, 0, 0, loc)},
			{RelPath: "notes/draft.md", Name: "draft", Folder: "notes", Title: "日常灵感草稿", Date: "", Status: "draft", ModTime: time.Date(2026, 7, 20, 9, 0, 0, 0, loc)},
			{RelPath: "exp/elisa.md", Name: "elisa", Folder: "exp", Title: "今日 ELISA 检测", Date: "2026-07-20", Status: "in_progress", ModTime: time.Date(2026, 7, 20, 8, 0, 0, 0, loc)},
		},
		Experiments: []ExperimentItem{
			{ID: "exp/elisa.md", FilePath: "exp/elisa.md", Folder: "exp", Title: "今日 ELISA 检测", Date: "2026-07-20", Stage: StageInProgress},
		},
		TodayAgenda: vault.TodayAgendaProjection{
			TodayActions: []vault.AgendaEntry{
				{RelPath: "exp/elisa.md", DocTitle: "今日 ELISA 检测", DocDate: "2026-07-20", Stage: string(StageInProgress)},
			},
			Unscheduled: []vault.DocRef{
				{RelPath: "notes/reading.md", Title: "Nature 文献摘录笔记", Folder: "notes", Date: "", Status: ""},
				{RelPath: "notes/draft.md", Title: "日常灵感草稿", Folder: "notes", Date: "", Status: "draft"},
			},
		},
	}

	// 1. resolveHomeAgenda must exclude plain notes without a date from Unscheduled
	now := time.Date(2026, 7, 20, 10, 0, 0, 0, loc)
	ag := s.resolveHomeAgenda(now, now)
	if len(ag.Unscheduled) != 0 {
		t.Fatalf("plain notes without a date must NOT enter Home Unscheduled queue, got %+v", ag.Unscheduled)
	}

	// 2. Headless Home render must NOT show 待安排, while plain notes live peacefully in 最近笔记
	tt := render(s.RenderSplitView, 1360, 880)
	tt.Frame()
	tt.Frame()

	if tt.HasText("待安排") {
		t.Fatalf("Home must NOT render 待安排 for plain unscheduled notes, texts=%v", tt.Texts())
	}
	if !tt.HasText("最近笔记") || !tt.HasText("Nature 文献摘录笔记") || !tt.HasText("日常灵感草稿") {
		t.Fatalf("expected unscheduled plain notes rendered cleanly under 最近笔记, texts=%v", tt.Texts())
	}
}

func TestAsterNousExpandToTabChatAutoCollapsesRightDrawer(t *testing.T) {
	isolateNousTestEnv(t)
	vaultDir := t.TempDir()

	s := &Shell{
		VaultPathInput: vaultDir,
		nousStaticOrb:  true,
		RightOpen:      true,
		RightTab:       3, // AsterNous docked drawer open
	}
	s.EnsureTabs()
	t.Cleanup(s.CloseNous)

	mgr := s.NousSessionManager()
	ms := mgr.NewSessionTab("免疫荧光方案讨论")
	mgr.OpenOrActivateSession(ms.ID)

	tt := ui.NewTester(func() {
		s.RenderSplitView()
	}, 1360, 860)
	defer tt.Close()
	tt.Frame()
	tt.Frame()

	if !s.RightOpen {
		t.Fatal("expected RightOpen=true before clicking expand")
	}
	if err := tt.Click("展开标签页"); err != nil {
		t.Fatalf("click expand button (展开标签页) in right AsterNous drawer failed: %v (texts=%v)", err, tt.Texts())
	}
	tt.Frame()

	active := s.ActiveTab()
	if active == nil || active.Kind != TabChat || active.SessionID != ms.ID {
		t.Fatalf("expected TabChat active for session %q, got %+v", ms.ID, active)
	}
	if s.RightOpen {
		t.Fatal("expected right AsterNous drawer automatically collapsed (RightOpen=false) after expanding to TabChat")
	}

	// Docking back from TabChat opens right drawer and closes the duplicate TabChat tab
	if err := tt.Click("停靠到右侧栏"); err != nil {
		t.Fatalf("click dock button (停靠到右侧栏) failed: %v", err)
	}
	tt.Frame()
	if !s.RightOpen || s.RightTab != 3 {
		t.Fatalf("expected right drawer reopened on AsterNous tab (RightOpen=true, RightTab=3), got open=%v tab=%d", s.RightOpen, s.RightTab)
	}
	if cur := s.ActiveTab(); cur != nil && cur.Kind == TabChat && cur.SessionID == ms.ID {
		t.Fatalf("expected TabChat closed after docking back to right drawer, active=%+v", cur)
	}
}

func TestCalendar3Views_DayViewMoreThan4LanesAndUntimedClick(t *testing.T) {
	var setCalled string
	var exps []ExperimentItem
	for i := 0; i < 5; i++ {
		exps = append(exps, ExperimentItem{
			ID:           fmt.Sprintf("proj/e%d.md", i),
			FilePath:     fmt.Sprintf("proj/e%d.md", i),
			Title:        fmt.Sprintf("并行实验 %d", i+1),
			Date:         "2026-07-20",
			StartTimeSet: true,
			StartHour:    9.0,
			Stage:        StageReady,
			DaySteps: []CalendarDayStep{
				{StepID: fmt.Sprintf("s%d", i), Title: fmt.Sprintf("步骤 %d", i+1), DateYMD: "2026-07-20", AtHHMM: "09:00", StartMin: 9 * 60, HasDuration: true, DurationMin: 30, ActionKind: "hands_on"},
			},
		})
	}
	exps = append(exps, ExperimentItem{
		ID:           "proj/untimed.md",
		FilePath:     "proj/untimed.md",
		Title:        "今日待定样本",
		Date:         "2026-07-20",
		StartTimeSet: false,
		StartHour:    0,
		Stage:        StageDraft,
	})

	s := &Shell{
		TodayDate:      "2026-07-20",
		SelectedDate:   "2026-07-20",
		CalendarCursor: "2026-07-20",
		CalendarMode:   2,
		Experiments:    exps,
		OnCalendarSetStartTime: func(relPath, dateYMD, startHHMM string) {
			setCalled = relPath + "@" + dateYMD + " " + startHHMM
		},
	}
	s.OpenCalendarTab()

	tt := render(s.page, 1280, 860)
	tt.Frame()
	tt.Frame()

	if !tt.HasText("5 个并行泳道") || !tt.HasText("待定时区") || !tt.HasText("今日待定样本") {
		t.Fatalf("expected 5 parallel lanes + untimed strip, texts=%v", tt.Texts())
	}
	// Clicking an untimed pill in Day View lands it at the next free slot and fires OnCalendarSetStartTime
	if err := tt.Click("待定时 今日待定样本"); err != nil {
		t.Fatalf("click untimed pill in Day View failed: %v", err)
	}
	tt.Frame()
	if setCalled != "proj/untimed.md@2026-07-20 09:30" {
		t.Fatalf("expected untimed pill click to land at next free slot 09:30, got %q", setCalled)
	}
}

func TestCalendar3Views_ScreenshotsExport(t *testing.T) {
	shotDir := os.Getenv("ASTERLAB_CAL3_SHOT_DIR")
	if shotDir == "" {
		t.Skip("set ASTERLAB_CAL3_SHOT_DIR to export 3-zoom calendar screenshots")
	}
	if err := os.MkdirAll(shotDir, 0o755); err != nil {
		t.Fatal(err)
	}
	makeShell := func(mode int) *Shell {
		s := &Shell{
			TodayDate:      "2026-07-20",
			SelectedDate:   "2026-07-20",
			CalendarCursor: "2026-07-20",
			CalendarMode:   mode,
			CurrentHour:    10.25,
			Experiments: []ExperimentItem{
				{
					ID:           "proj/tumor.md",
					FilePath:     "proj/tumor.md",
					Title:        "荷瘤小鼠药效评估",
					Date:         "2026-07-20",
					Duration:     "14d",
					EndDateYMD:   "2026-08-03",
					SpanDays:     15,
					StartTimeSet: true,
					StartHour:    9.0,
					Stage:        StageInProgress,
					DaySteps: []CalendarDayStep{
						{StepID: "a1", Title: "胰酶消化吹打", DateYMD: "2026-07-20", DayOffset: 0, AtHHMM: "09:00", StartMin: 9 * 60, HasDuration: true, DurationMin: 45, ActionKind: "hands_on"},
						{StepID: "a2", Title: "37°C 孵育贴壁", DateYMD: "2026-07-20", DayOffset: 0, AtHHMM: "09:45", StartMin: 9*60 + 45, HasDuration: true, DurationMin: 90, ActionKind: "wait"},
						{StepID: "a3", Title: "镜检拍照", DateYMD: "2026-07-20", DayOffset: 0, AtHHMM: "11:30", StartMin: 11*60 + 30, HasDuration: false, DurationMin: 0, ActionKind: "hands_on"},
						{StepID: "d3", Title: "首次给药", DateYMD: "2026-07-23", DayOffset: 3, AtHHMM: "10:00", StartMin: 10 * 60, HasDuration: true, DurationMin: 45, ActionKind: "hands_on"},
						{StepID: "d14", Title: "终末取材", DateYMD: "2026-08-03", DayOffset: 14, AtHHMM: "09:00", StartMin: 9 * 60, HasDuration: true, DurationMin: 90, ActionKind: "hands_on"},
					},
				},
				{
					ID:           "proj/qpcr.md",
					FilePath:     "proj/qpcr.md",
					Title:        "RT-qPCR 多靶点定量",
					Date:         "2026-07-20",
					StartTimeSet: true,
					StartHour:    9.5,
					Stage:        StageReady,
					DaySteps: []CalendarDayStep{
						{StepID: "b1", Title: "RNA 反转录配体系", DateYMD: "2026-07-20", AtHHMM: "09:30", StartMin: 9*60 + 30, HasDuration: true, DurationMin: 30, ActionKind: "hands_on"},
						{StepID: "b2", Title: "上机扩增", DateYMD: "2026-07-20", AtHHMM: "10:00", StartMin: 10 * 60, HasDuration: true, DurationMin: 75, ActionKind: "wait"},
						{StepID: "b3", Title: "导出 Ct 数据", DateYMD: "2026-07-20", AtHHMM: "11:15", StartMin: 11*60 + 15, HasDuration: true, DurationMin: 30, ActionKind: "hands_on"},
					},
				},
				{
					ID:           "proj/elisa.md",
					FilePath:     "proj/elisa.md",
					Title:        "ELISA 标准曲线",
					Date:         "2026-07-20",
					StartTimeSet: false,
					StartHour:    0,
					Stage:        StageDraft,
				},
			},
		}
		s.OpenCalendarTab()
		return s
	}

	shots := []struct {
		name string
		mode int
		dark bool
	}{
		{"cal_month_light.png", 0, false},
		{"cal_week_light.png", 1, false},
		{"cal_day_light.png", 2, false},
		{"cal_day_dark.png", 2, true},
	}
	for _, sc := range shots {
		s := makeShell(sc.mode)
		tt := ui.NewTesterWith(s.page, 1280, 860, ui.TesterOptions{Dark: sc.dark})
		tt.Frame()
		tt.Frame()
		f, err := os.Create(filepath.Join(shotDir, sc.name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		tt.Close()
	}
}

func TestCalendar3Views_DayViewMultiFrameResizeAndMoveDrag(t *testing.T) {
	type durCall struct {
		rel, step string
		dur       int
	}
	var durCalls []durCall
	var atCalls []struct{ rel, step, at string }

	s := &Shell{
		TodayDate:      "2026-07-20",
		SelectedDate:   "2026-07-20",
		CalendarCursor: "2026-07-20",
		CalendarMode:   2,
		Experiments: []ExperimentItem{
			{
				ID:           "proj/wb.md",
				FilePath:     "proj/wb.md",
				Title:        "WB · CD31 蛋白验证",
				Date:         "2026-07-20",
				StartTimeSet: true,
				StartHour:    9.5,
				Stage:        StageReady,
				DaySteps: []CalendarDayStep{
					{StepID: "wb1", Title: "上样与 SDS-PAGE 准备", DateYMD: "2026-07-20", DayOffset: 0, AtHHMM: "09:30", StartMin: 9*60 + 30, HasDuration: true, DurationMin: 30, ActionKind: "hands_on"},
				},
			},
		},
		OnCalendarStepUpdateDuration: func(relPath, stepID string, durationMin int) {
			durCalls = append(durCalls, durCall{relPath, stepID, durationMin})
		},
		OnCalendarStepUpdateAt: func(relPath, stepID, atHHMM string) {
			atCalls = append(atCalls, struct{ rel, step, at string }{relPath, stepID, atHHMM})
		},
	}
	s.OpenCalendarTab()

	tt := render(s.page, 1280, 900)
	tt.Frame()
	tt.Frame()

	// 1. Multi-frame resize drag (30m -> 75m via +54px over 8 frames)
	handleRect, okHandle := tt.Find("调节时长 上样与 SDS-PAGE 准备")
	if !okHandle {
		t.Fatalf("missing resize handle")
	}
	from := rectCenter(handleRect)
	to := ui.Point{X: from.X, Y: from.Y + 54}
	tt.PressButton(from, 0, 1)
	for i := 1; i <= 8; i++ {
		frac := float32(i) / 8.0
		tt.MoveTo(ui.Point{X: from.X + (to.X-from.X)*frac, Y: from.Y + (to.Y-from.Y)*frac})
	}
	tt.ReleaseButton(to, 0)
	tt.Frame()

	if s.dayDrag.active {
		t.Fatalf("dayDrag stayed active after multi-frame resize release: %+v", s.dayDrag)
	}
	if len(durCalls) != 1 || durCalls[0].dur != 75 {
		t.Fatalf("expected multi-frame resize duration=75m, got calls=%+v step=%+v", durCalls, s.Experiments[0].DaySteps[0])
	}

	// 2. Multi-frame body move drag (09:30 -> 10:00 via +36px over 8 frames)
	cardRect, okCard := tt.Find("上样与 SDS-PAGE 准备")
	if !okCard {
		t.Fatalf("missing card after resize")
	}
	moveFrom := ui.Point{X: cardRect.X + cardRect.W*0.5, Y: cardRect.Y + cardRect.H - 20}
	moveTo := ui.Point{X: moveFrom.X, Y: moveFrom.Y + 36}
	tt.PressButton(moveFrom, 0, 1)
	for i := 1; i <= 8; i++ {
		frac := float32(i) / 8.0
		tt.MoveTo(ui.Point{X: moveFrom.X, Y: moveFrom.Y + (moveTo.Y-moveFrom.Y)*frac})
	}
	tt.ReleaseButton(moveTo, 0)
	tt.Frame()

	if s.dayDrag.active {
		t.Fatalf("dayDrag stayed active after multi-frame move release: %+v", s.dayDrag)
	}
	if len(atCalls) != 1 || atCalls[0].at != "10:00" {
		t.Fatalf("expected multi-frame move at=10:00, got calls=%+v step=%+v", atCalls, s.Experiments[0].DaySteps[0])
	}
}

func saveTestShotIfEnv(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("ASTERLAB_BUGFIX_SHOT_DIR")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, tt.Image()); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestBug4_HomeHonestUntimedLabelCompletionRingAndOverdueWindow(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now0921 := time.Date(2026, 12, 27, 9, 21, 0, 0, loc)
	now1000 := time.Date(2026, 12, 27, 10, 0, 0, 0, loc)
	now1001 := time.Date(2026, 12, 27, 10, 1, 0, 0, loc)
	now1800 := time.Date(2026, 12, 27, 18, 0, 0, 0, loc)

	// Mirrors Shen Yan's sy_16 scenario:
	// 1) 04 BMDM: dated today (2026-12-27), NO start_time (StartTimeSet=false), 2/2 checked items,
	//    and VaultIndex populated PlannedAt=09:00 anchor with TimeConstraint="unscheduled".
	// 2) 01 ExoGel: dated today (2026-12-27), timed 09:00-10:00 (DurationMin=60), active at 09:21,
	//    pre-flagged by VaultIndex in OverdueIncomplete because PlannedAt(09:00) < now(09:21).
	bmdmEntry := vault.AgendaEntry{
		RelPath:        "proj/04_bmdm.md",
		DocTitle:       "04 BMDM 巨噬细胞极化",
		DocDate:        "2026-12-27",
		Stage:          "planned",
		StepID:         "s-bmdm",
		StepTitle:      "加药诱导极化",
		TimeConstraint: "unscheduled",
		Status:         "pending",
		PlannedAt:      time.Date(2026, 12, 27, 9, 0, 0, 0, loc), // date anchor from schedule.go
		ChecksDone:     2,
		ChecksTotal:    2,
		ResumeStepID:   "s-bmdm",
	}
	bmdmUnfinished := bmdmEntry
	bmdmUnfinished.ChecksDone = 0

	exogelEntry := vault.AgendaEntry{
		RelPath:        "proj/01_exogel.md",
		DocTitle:       "01 ExoGel 水凝胶涂布",
		DocDate:        "2026-12-27",
		Stage:          string(StageInProgress),
		StepID:         "s-coat",
		StepTitle:      "紫外交联成胶",
		TimeConstraint: "fixed",
		Status:         "in_progress",
		PlannedAt:      time.Date(2026, 12, 27, 9, 0, 0, 0, loc),
		ChecksDone:     0,
		ChecksTotal:    3,
		ResumeStepID:   "s-coat",
	}

	yesterdayEntry := vault.AgendaEntry{
		RelPath:      "proj/00_prev.md",
		DocTitle:     "昨日未完实验",
		DocDate:      "2026-12-26",
		Stage:        string(StageInProgress),
		StepID:       "s-prev",
		StepTitle:    "样品固定",
		Status:       "pending",
		PlannedAt:    time.Date(2026, 12, 26, 15, 0, 0, 0, loc),
		ChecksDone:   0,
		ChecksTotal:  2,
		ResumeStepID: "s-prev",
	}

	exps := []ExperimentItem{
		{
			ID:           "proj/04_bmdm.md",
			FilePath:     "proj/04_bmdm.md",
			Title:        "04 BMDM 巨噬细胞极化",
			Date:         "2026-12-27",
			StartTimeSet: false,
			StartHour:    0,
			Stage:        StageReady,
			DaySteps: []CalendarDayStep{
				{StepID: "s-bmdm", Title: "加药诱导极化", DateYMD: "2026-12-27", AtHHMM: "", StartMin: -1, HasDuration: false},
			},
		},
		{
			ID:           "proj/01_exogel.md",
			FilePath:     "proj/01_exogel.md",
			Title:        "01 ExoGel 水凝胶涂布",
			Date:         "2026-12-27",
			StartTimeSet: true,
			StartHour:    9.0,
			DurationMin:  60,
			Stage:        StageInProgress,
			DaySteps: []CalendarDayStep{
				{StepID: "s-coat", Title: "紫外交联成胶", DateYMD: "2026-12-27", AtHHMM: "09:00", StartMin: 9 * 60, HasDuration: true, DurationMin: 60, ActionKind: "hands_on"},
			},
		},
	}

	// (a) Untimed experiment NEVER fabricates 09:00
	tmBmdm := homeAgendaEntryTiming(bmdmEntry, exps, loc)
	if tmBmdm.IsTimed {
		t.Fatalf("untimed 04 BMDM must NOT report IsTimed=true (fabricated 09:00): %+v", tmBmdm)
	}
	if !tmBmdm.IsCompleted {
		t.Fatalf("2/2 checked 04 BMDM must report IsCompleted=true: %+v", tmBmdm)
	}

	// (b) Completed 2/2 step renders geo.StatusDone (filled checkmark ring), NEVER hollow StatusPlanned
	glyph, prog := resolveHomeEntryGlyphState("today", bmdmEntry, geo.StatusActive, exps, now0921)
	if glyph != geo.StatusDone || prog != 1.0 {
		t.Fatalf("expected 2/2 step glyph=StatusDone progress=1.0, got glyph=%v prog=%v", glyph, prog)
	}

	// (c) Overdue semantics:
	// - 09:00-10:00 at 09:21 -> NOT overdue (in progress!)
	if isHomeAgendaEntryOverdue(exogelEntry, exps, now0921) {
		t.Fatalf("09:00-10:00 step at 09:21 MUST NOT be overdue")
	}
	if !isHomeAgendaEntryInProgressNow(exogelEntry, exps, now0921) {
		t.Fatalf("09:00-10:00 step at 09:21 MUST be detected as in-progress")
	}
	// - 09:00-10:00 at exact 10:00 -> NOT overdue (strictly after endAt)
	if isHomeAgendaEntryOverdue(exogelEntry, exps, now1000) {
		t.Fatalf("09:00-10:00 step at exact 10:00 MUST NOT be overdue")
	}
	// - 09:00-10:00 at 10:01 -> OVERDUE
	if !isHomeAgendaEntryOverdue(exogelEntry, exps, now1001) {
		t.Fatalf("09:00-10:00 step at 10:01 MUST be overdue")
	}
	// - Untimed item on today -> NEVER overdue today even at 18:00
	if isHomeAgendaEntryOverdue(bmdmUnfinished, exps, now1800) {
		t.Fatalf("untimed item on today MUST NEVER be overdue today")
	}
	// - Yesterday's unfinished item -> OVERDUE
	if !isHomeAgendaEntryOverdue(yesterdayEntry, exps, now0921) {
		t.Fatalf("yesterday unfinished item MUST be overdue")
	}

	// Full Shell + HomeAgendaForDate + headless UI render at 09:21
	s := &Shell{
		TodayDate:   "2026-12-27",
		HomeDate:    "2026-12-27",
		CurrentHour: 9.35, // 09:21
		Experiments: exps,
		HomeAgendaForDate: func(targetDate, now time.Time) vault.DayAgendaProjection {
			return vault.DayAgendaProjection{
				TargetDate:        targetDate.Format("2006-01-02"),
				DateActions:       []vault.AgendaEntry{bmdmEntry, exogelEntry},
				OverdueIncomplete: []vault.AgendaEntry{exogelEntry}, // simulates VaultIndex pre-filter
			}
		},
	}
	ag0921 := s.resolveHomeAgenda(now0921, now0921)
	if len(ag0921.OverdueIncomplete) != 0 {
		t.Fatalf("expected 0 overdue at 09:21 while 09:00-10:00 is active, got %+v", ag0921.OverdueIncomplete)
	}
	cand0921 := selectHomeResumeCandidateAt(ag0921, ag0921, s.Experiments, now0921)
	if cand0921 == nil || cand0921.IsOverdue || cand0921.Badge != "进行中" || cand0921.RelPath != "proj/01_exogel.md" {
		t.Fatalf("expected active 进行中 spotlight for 01 ExoGel at 09:21, got %+v", cand0921)
	}

	tt := render(s.RenderSplitView, 1280, 860)
	tt.Frame()
	tt.Frame()
	saveTestShotIfEnv(t, tt, "bug4_home_0921.png")

	if tt.HasText("需要处理") || tt.HasText("已逾期") {
		t.Fatalf("active 09:00-10:00 step at 09:21 must NOT render red 需要处理/已逾期 on Home: texts=%v", tt.Texts())
	}
	if !tt.HasText("进行中") || !tt.HasText("待定时") || !tt.HasText("2/2") {
		t.Fatalf("expected Home to show 进行中, 待定时, and 2/2: texts=%v", tt.Texts())
	}
	if _, okDone := tt.Find("Done"); !okDone {
		t.Fatalf("expected completed 2/2 step to render filled Done glyph on Home")
	}
	if _, okPlanned := tt.Find("Planned"); okPlanned {
		t.Fatalf("completed 2/2 step must NOT render hollow Planned circle on Home")
	}

	// Verify 10:01 switches 01 ExoGel into overdue cleanly
	ag1001 := s.resolveHomeAgenda(now1001, now1001)
	if len(ag1001.OverdueIncomplete) != 1 || ag1001.OverdueIncomplete[0].RelPath != "proj/01_exogel.md" {
		t.Fatalf("expected 01 ExoGel overdue at 10:01 after 10:00 end, got %+v", ag1001.OverdueIncomplete)
	}
}

func TestBug8_CalendarPendingCountDropsImmediatelyAfterUntimedDrag(t *testing.T) {
	var setRel, setDate, setHHMM string
	var setCalls int

	s := &Shell{
		TodayDate:      "2026-12-27",
		SelectedDate:   "2026-12-27",
		CalendarCursor: "2026-12-27",
		CalendarMode:   1, // Week View
		VaultFiles: []vault.FileEntry{
			{RelPath: "proj/01_exogel.md", Name: "01_exogel", Title: "01 ExoGel 水凝胶", Date: "2026-12-27", Status: "in_progress"},
			{RelPath: "proj/04_bmdm.md", Name: "04_bmdm", Title: "04 BMDM 极化", Date: "2026-12-27", Status: "planned"},
			{RelPath: "notes/05_lit.md", Name: "05_lit", Title: "05 文献笔记", Date: "", Status: ""},
		},
		Experiments: []ExperimentItem{
			{
				ID:           "proj/01_exogel.md",
				FilePath:     "proj/01_exogel.md",
				Title:        "01 ExoGel 水凝胶",
				Date:         "2026-12-27",
				StartTimeSet: true,
				StartHour:    9.0,
				DurationMin:  60,
				Stage:        StageInProgress,
				DaySteps: []CalendarDayStep{
					{StepID: "e1", Title: "涂布成胶", DateYMD: "2026-12-27", AtHHMM: "09:00", StartMin: 9 * 60, HasDuration: true, DurationMin: 60, ActionKind: "hands_on"},
				},
			},
			{
				ID:           "proj/04_bmdm.md",
				FilePath:     "proj/04_bmdm.md",
				Title:        "04 BMDM 极化",
				Date:         "2026-12-27",
				StartTimeSet: false,
				StartHour:    0,
				DurationMin:  45,
				Stage:        StageReady,
				DaySteps: []CalendarDayStep{
					{StepID: "b1", Title: "加药诱导极化", DateYMD: "2026-12-27", AtHHMM: "", StartMin: -1, HasDuration: true, DurationMin: 45, ActionKind: "hands_on"},
				},
			},
		},
		TodayAgenda: vault.TodayAgendaProjection{
			TodayActions: []vault.AgendaEntry{
				{RelPath: "proj/01_exogel.md", DocTitle: "01 ExoGel 水凝胶", DocDate: "2026-12-27", Stage: string(StageInProgress)},
				{RelPath: "proj/04_bmdm.md", DocTitle: "04 BMDM 极化", DocDate: "2026-12-27", Stage: "planned"},
			},
			// Plain undated note in VaultIndex.TodayAgenda.Unscheduled must NOT keep 待安排 stuck at 1!
			Unscheduled: []vault.DocRef{
				{RelPath: "notes/05_lit.md", Title: "05 文献笔记", Date: "", Status: ""},
			},
		},
		OnCalendarSetStartTime: func(relPath, dateYMD, startHHMM string) {
			setCalls++
			setRel = relPath
			setDate = dateYMD
			setHHMM = startHHMM
		},
	}
	s.OpenCalendarTab()

	tt := render(s.page, 1280, 860)
	tt.Frame()
	tt.Frame()

	// Before drag: only dated untimed 04 BMDM counts -> 待安排 1 (plain note 05 文献笔记 excluded)
	if !tt.HasText("今日操作 2 · 未完成 0 · 待安排 1") {
		t.Fatalf("expected top summary strip '今日操作 2 · 未完成 0 · 待安排 1' before drag, texts=%v", tt.Texts())
	}

	pillRect, okPill := tt.Find("04 BMDM 极化")
	axisRect, okAxis := tt.Find("周视图时间轴")
	if !okPill || !okAxis {
		t.Fatalf("missing untimed pill or week axis: pill=%v axis=%v", okPill, okAxis)
	}
	rowH := axisRect.H / float32(22-7+1)
	from := rectCenter(pillRect)
	to := ui.Point{X: from.X, Y: axisRect.Y + 3.0*rowH} // 07:00 + 3h = 10:00

	tt.Drag(from, to)
	tt.Frame()
	saveTestShotIfEnv(t, tt, "bug8_week_after_drag_1000.png")

	if setCalls != 1 || setRel != "proj/04_bmdm.md" || setDate != "2026-12-27" || setHHMM != "10:00" {
		t.Fatalf("OnCalendarSetStartTime = (%d, %q, %q, %q), want (1, proj/04_bmdm.md, 2026-12-27, 10:00)", setCalls, setRel, setDate, setHHMM)
	}
	if !s.Experiments[1].StartTimeSet || s.Experiments[1].StartHour != 10.0 {
		t.Fatalf("expected 04 BMDM StartTimeSet=true StartHour=10.0 immediately, got %+v", s.Experiments[1])
	}
	if s.Experiments[1].DaySteps[0].AtHHMM != "10:00" || s.Experiments[1].DaySteps[0].StartMin != 10*60 {
		t.Fatalf("expected 04 BMDM DaySteps[0] refreshed to 10:00 immediately, got %+v", s.Experiments[1].DaySteps[0])
	}
	if tt.HasText("待安排") {
		t.Fatalf("expected 待安排 immediately omitted once all dated items are timed, texts=%v", tt.Texts())
	}
	if !tt.HasText("今日操作 2 · 未完成 0") {
		t.Fatalf("expected clean top summary strip '今日操作 2 · 未完成 0', texts=%v", tt.Texts())
	}

	// Verify Day View landDayUntimedEntry also drops 待安排 immediately on next frame
	sDay := &Shell{
		TodayDate:      "2026-12-27",
		SelectedDate:   "2026-12-27",
		CalendarCursor: "2026-12-27",
		CalendarMode:   2,
		Experiments: []ExperimentItem{
			{
				ID:           "proj/untimed.md",
				FilePath:     "proj/untimed.md",
				Title:        "06 细胞计数",
				Date:         "2026-12-27",
				StartTimeSet: false,
				StartHour:    0,
				Stage:        StageReady,
			},
		},
		TodayAgenda: vault.TodayAgendaProjection{
			TodayActions: []vault.AgendaEntry{
				{RelPath: "proj/untimed.md", DocTitle: "06 细胞计数", DocDate: "2026-12-27"},
			},
		},
	}
	sDay.OpenCalendarTab()
	ttDay := render(sDay.page, 1280, 860)
	ttDay.Frame()
	if !ttDay.HasText("待安排 1") {
		t.Fatalf("expected Day View strip 待安排 1 before click, texts=%v", ttDay.Texts())
	}
	if err := ttDay.Click("待定时 06 细胞计数"); err != nil {
		t.Fatalf("click Day View untimed pill failed: %v", err)
	}
	ttDay.Frame()
	if ttDay.HasText("待安排") || !sDay.Experiments[0].StartTimeSet {
		t.Fatalf("expected Day View landDayUntimedEntry to clear 待安排 immediately: startSet=%v texts=%v", sDay.Experiments[0].StartTimeSet, ttDay.Texts())
	}
}

func TestBug11b_DayViewHeadingNoClipAndWeekViewShortCardTimeVisible(t *testing.T) {
	// Part A: Day View heading uses compact "周日" and NEVER clips on 1280px desktop with left sidebar open
	sDay := &Shell{
		TodayDate:      "2026-12-27",
		SelectedDate:   "2026-12-27",
		CalendarCursor: "2026-12-27",
		CalendarMode:   2,
		Experiments: []ExperimentItem{
			{
				ID:           "proj/03_huvec.md",
				FilePath:     "proj/03_huvec.md",
				Title:        "03 HUVEC-CD31 免疫荧光染色",
				Date:         "2026-12-27",
				StartTimeSet: true,
				StartHour:    14.0,
				DurationMin:  75,
				Stage:        StageReady,
				DaySteps: []CalendarDayStep{
					{StepID: "s1", Title: "一抗孵育与洗片", DateYMD: "2026-12-27", AtHHMM: "14:00", StartMin: 14 * 60, HasDuration: true, DurationMin: 75, ActionKind: "hands_on"},
				},
			},
		},
		OnCreateForDate: func(string) {},
		OnImport:        func() {},
	}
	sDay.SetLeftExpanded(true)
	sDay.OpenCalendarTab()
	ttDay := render(sDay.RenderSplitView, 1280, 860)
	ttDay.Frame()
	ttDay.Frame()
	saveTestShotIfEnv(t, ttDay, "bug11b_day_heading_1280.png")

	wantHeading := "2026 年 12 月 27 日 · 周日"
	if ttDay.HasText("星期日") {
		t.Fatalf("Day View heading must use compact 周日 instead of 星期日: texts=%v", ttDay.Texts())
	}
	hdrRect, okHdr := ttDay.Find(wantHeading)
	modeRect, okMode := ttDay.Find("日历视图")
	newBtnRect, okNew := ttDay.Find("+ 新建实验")
	if !okHdr || !okMode || !okNew {
		t.Fatalf("missing Day View toolbar elements: hdr=%v mode=%v newBtn=%v texts=%v", okHdr, okMode, okNew, ttDay.Texts())
	}
	if hdrRect.W < 180 {
		t.Fatalf("Day View heading appears squeezed/clipped: rect=%+v", hdrRect)
	}
	if hdrRect.X+hdrRect.W > modeRect.X {
		t.Fatalf("Day View heading collides with center mode switch: hdr=%+v mode=%+v", hdrRect, modeRect)
	}
	if modeRect.X+modeRect.W > newBtnRect.X {
		t.Fatalf("Day View mode switch collides with right actions: mode=%+v newBtn=%+v", modeRect, newBtnRect)
	}

	// Part B: Week View 60m (1h) & 75m (1h15m) short cards with long Chinese titles NEVER slice bottom time line
	longTitle75 := "03 HUVEC-CD31 免疫荧光染色与血管管腔形成定量评估实验记录"
	longTitle60 := "02 L929 细胞毒性筛选与 CCK-8 梯度配液读数标准流程"
	sWeek := &Shell{
		TodayDate:      "2026-12-27",
		SelectedDate:   "2026-12-27",
		CalendarCursor: "2026-12-27",
		CalendarMode:   1,
		Experiments: []ExperimentItem{
			{
				ID:           "proj/02_cck8.md",
				FilePath:     "proj/02_cck8.md",
				Title:        longTitle60,
				Date:         "2026-12-27",
				StartTimeSet: true,
				StartHour:    11.0,
				DurationMin:  60,
				Stage:        StageInProgress,
			},
			{
				ID:           "proj/03_huvec.md",
				FilePath:     "proj/03_huvec.md",
				Title:        longTitle75,
				Date:         "2026-12-27",
				StartTimeSet: true,
				StartHour:    14.0,
				DurationMin:  75,
				Stage:        StageReady,
			},
		},
	}
	sWeek.SetLeftExpanded(true)
	sWeek.OpenCalendarTab()
	ttWeek := render(sWeek.RenderSplitView, 1280, 860)
	ttWeek.Frame()
	ttWeek.Frame()
	saveTestShotIfEnv(t, ttWeek, "bug11b_week_short_cards_1280.png")

	for _, tc := range []struct {
		title string
		meta  string
	}{
		{longTitle60, "11:00 · 1h"},
		{longTitle75, "14:00 · 1h15m"},
	} {
		cardRect, okCard := ttWeek.Find(tc.title)
		metaRect, okMeta := ttWeek.Find(tc.meta)
		if !okCard || !okMeta {
			t.Fatalf("missing Week View card %q or time meta %q: card=%v meta=%v texts=%v", tc.title, tc.meta, okCard, okMeta, ttWeek.Texts())
		}
		if metaRect.Y < cardRect.Y || metaRect.Y+metaRect.H > cardRect.Y+cardRect.H {
			t.Fatalf("Week View time meta %q sliced outside card bounds: meta=%+v card=%+v", tc.meta, metaRect, cardRect)
		}
	}
}



