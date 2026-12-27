package shell

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestWorkerDRightDrawerPantryHealthAndOutlineCleanup(t *testing.T) {
	s := &Shell{
		RightOpen: true,
		RightTab:  0,
		PantryItems: []QuickPantryItem{
			{ID: "p-ok", Name: "高糖 DMEM", Location: "4°C", Status: "in_stock"},
			{ID: "p-low", Name: "1× PBS", Location: "4°C", Status: "low"},
			{ID: "p-exh", Name: "LAP 光引发剂", Location: "4°C", Status: "exhausted"},
			{ID: "p-exp", Name: "过氧化氢", Location: "常温", Status: "expired"},
			{ID: "p-near", Name: "胰酶 Trypsin", Location: "-20°C", Status: "near_expiry", ExpiresOn: "2027-01-03"},
		},
		OutlineSteps: []OutlineItem{
			{ID: "st-1", Title: "配制 `GelMA` 光交联前体", Depth: 2, IsStep: true, Active: true},
			{ID: "hd-1", Title: "参数与 `LAP` 浓度说明", Depth: 2, IsStep: false},
		},
	}
	s.EnsureTabs()

	// 1. Pantry tab context -> Right Drawer must accurately count 偏低/已耗尽/效期预警 (NOT lump into 充足!)
	s.OpenPantryTab()
	ttPantry := ui.NewTester(func() {
		s.RenderSplitView()
	}, 1280, 820)
	defer ttPantry.Close()
	ttPantry.Frame()

	for _, want := range []string{"充足", "偏低", "已耗尽", "效期预警", "已耗尽待补货", "LAP 光引发剂", "低库存补货清单", "1× PBS"} {
		if !ttPantry.HasText(want) {
			t.Fatalf("expected Right Drawer pantry health to render %q, texts=%v", want, ttPantry.Texts())
		}
	}

	// 2. Document tab context -> Outline must strip backticks and omit duplicate "N 项" row under 步骤大纲.
	s.OpenFileInPane(defaultPaneID, "exp/gelma.md", "GelMA 实验", ModeEdit, true)
	ttDoc := ui.NewTester(func() {
		s.RenderSplitView()
	}, 1280, 820)
	defer ttDoc.Close()
	ttDoc.Frame()

	if !ttDoc.HasText("配制 GelMA 光交联前体") || !ttDoc.HasText("参数与 LAP 浓度说明") {
		t.Fatalf("expected outline headings with raw backticks stripped, texts=%v", ttDoc.Texts())
	}
	for _, txt := range ttDoc.Texts() {
		if strings.Contains(txt, "`GelMA`") || strings.Contains(txt, "`LAP`") {
			t.Fatalf("raw backticks leaked into outline text: %q", txt)
		}
		if txt == "2 项" {
			t.Fatalf("duplicate outline count text %q should be removed", txt)
		}
	}
}

func TestWorkerDCalendarMonthRow6AndWeekDurationSummary(t *testing.T) {
	// December 2026 spans 6 weeks (Nov 30 – Jan 3); Row 6 holds Dec 28 – Jan 3.
	expDec28 := ExperimentItem{
		ID:           "exp/dec28.md",
		FilePath:     "exp/dec28.md",
		Title:        "年底终末取材",
		Date:         "2026-12-28",
		StartTimeSet: true,
		StartHour:    9.0,
		Stage:        StageInProgress,
		DaySteps: []CalendarDayStep{
			{StepID: "s1", Title: "配液加样", DateYMD: "2026-12-28", StartMin: 9 * 60, HasDuration: true, DurationMin: 45, ActionKind: "hands_on"},
			{StepID: "s2", Title: "37°C 孵育", DateYMD: "2026-12-28", StartMin: 9*60 + 45, HasDuration: true, DurationMin: 120, ActionKind: "wait"},
		},
	}

	// Verify Week view parallel duration summary helper separates hands-on vs wait cleanly.
	handsOnMin, waitMin := weekExperimentActionSummary(expDec28, "2026-12-28")
	if handsOnMin != 45 || waitMin != 120 {
		t.Fatalf("weekExperimentActionSummary = (%d, %d), want (45, 120)", handsOnMin, waitMin)
	}

	s := &Shell{
		TodayDate:      "2026-12-27",
		SelectedDate:   "2026-12-27",
		CalendarCursor: "2026-12-27",
		CalendarMode:   0,
		Experiments:    []ExperimentItem{expDec28},
	}
	s.OpenCalendarTab()

	tt := render(s.page, 1280, 820)
	defer tt.Close()
	tt.Frame()
	tt.Frame()

	// Row 6 (2026-12-28) must NOT be crushed to ~30px and must show its event.
	cellRect, ok := tt.Find("日历格 2026-12-28")
	if !ok {
		t.Fatalf("expected 日历格 2026-12-28 present in 6-week Dec 2026 month view")
	}
	if cellRect.H < 70 {
		t.Fatalf("expected Dec 28 row-6 cell height >= 70px (not crushed), got %.1fpx (rect=%+v)", cellRect.H, cellRect)
	}
	if !tt.HasText("年底终末取材") {
		t.Fatalf("expected Dec 28 event 年底终末取材 visible in Row 6, texts=%v", tt.Texts())
	}
}
