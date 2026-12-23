package shell

import (
	"fmt"
	"testing"

	"asterlab-mygo-prototype/internal/schedule"
	nousui "github.com/LLLin000/AsterNous/ui"
)

func TestTrackA_SettingsLoginClosesSettingsAndOpensStandaloneRootOverlay(t *testing.T) {
	s := &Shell{
		VaultPathInput:    t.TempDir(),
		TodayDate:         "2026-12-07",
		SelectedDate:      "2026-12-07",
		VaultSettingsOpen: true,
		SettingsView:      SettingsState{Category: "asternous"},
		nousStaticOrb:     true,
	}
	t.Cleanup(func() {
		if s.nousCtrl != nil {
			_ = s.nousCtrl.Close()
		}
	})

	tt := render(s.RenderSplitView, 1280, 820)
	tt.Frame()

	if !tt.HasText("管理登录 /login") {
		t.Fatalf("expected 管理登录 /login button in AsterNous settings, texts=%v", tt.Texts())
	}

	if err := tt.Click("管理登录 /login"); err != nil {
		t.Fatalf("click 管理登录 /login failed: %v", err)
	}
	tt.Frame()

	if s.VaultSettingsOpen {
		t.Fatalf("expected Settings dialog closed after clicking 管理登录 /login (no modal-on-modal)")
	}
	if s.nousStore == nil {
		t.Fatalf("expected nousStore initialized")
	}
	if got := s.nousStore.Overlay.Peek(); got != nousui.OverlayLogin {
		t.Fatalf("expected OverlayLogin open on root layer, got %q", got)
	}
	if got := s.nousStore.OverlayHost.Peek(); got != "" {
		t.Fatalf("expected OverlayHost=\"\", got %q", got)
	}
	if !tt.HasText("登录模型服务") {
		t.Fatalf("expected standalone /login overlay visible at root layer, texts=%v", tt.Texts())
	}
	if tt.HasText("管理登录 /login") {
		t.Fatalf("expected Settings modal completely gone behind /login overlay")
	}
	if !s.AnyModalOpen() {
		t.Fatalf("expected AnyModalOpen()=true while root /login overlay is open")
	}
}

func TestTrackA_DrawerLoginRendersAtRootLayerNotSqueezed(t *testing.T) {
	s := &Shell{
		VaultPathInput: t.TempDir(),
		TodayDate:      "2026-12-07",
		SelectedDate:   "2026-12-07",
		RightOpen:      true,
		RightTab:       3,
		nousStaticOrb:  true,
	}
	t.Cleanup(func() {
		if s.nousCtrl != nil {
			_ = s.nousCtrl.Close()
		}
	})

	tt := render(s.RenderSplitView, 1280, 820)
	tt.Frame()

	store := s.ensureNousStore()
	if !store.RootOverlayMounted {
		t.Fatalf("expected RootOverlayMounted=true on AsterLab nousStore")
	}
	store.OpenOverlay(nousui.OverlayLogin)
	tt.Frame()

	if !tt.HasText("登录模型服务") {
		t.Fatalf("expected /login overlay visible at root layer, texts=%v", tt.Texts())
	}
	node, ok := tt.Find("登录模型服务")
	if !ok {
		t.Fatalf("expected to locate 登录模型服务 node")
	}
	// Centered root card should NOT be squeezed into the right drawer (x should be near center, not > 900).
	if node.X > 700 {
		t.Fatalf("expected /login header centered on root viewport, got X=%.1f (likely squeezed in right drawer)", node.X)
	}
}

func TestTrackA_BuildWeekAllDayLayoutCapsAndAggregates(t *testing.T) {
	makeViv := func(n int, hasDanger bool) []schedule.Event {
		evs := make([]schedule.Event, 0, n)
		for i := 0; i < n; i++ {
			sev := schedule.SeverityInfo
			if hasDanger && i == 7 {
				sev = schedule.SeverityDanger
			}
			evs = append(evs, schedule.Event{
				ID:       fmt.Sprintf("viv-%d", i),
				Domain:   schedule.DomainVivarium,
				DateYMD:  "2026-12-07",
				Title:    fmt.Sprintf("笼卡 #%d 称重", i+1),
				Severity: sev,
			})
		}
		return evs
	}
	makeReag := func(n int) []schedule.Event {
		evs := make([]schedule.Event, 0, n)
		for i := 0; i < n; i++ {
			evs = append(evs, schedule.Event{
				ID:       fmt.Sprintf("reag-%d", i),
				Domain:   schedule.DomainReagent,
				DateYMD:  "2026-12-07",
				Title:    fmt.Sprintf("试剂 #%d 开封", i+1),
				Severity: schedule.SeverityWarning,
			})
		}
		return evs
	}
	makeExps := func(n int) []ExperimentItem {
		out := make([]ExperimentItem, 0, n)
		for i := 0; i < n; i++ {
			out = append(out, ExperimentItem{
				ID:        fmt.Sprintf("exp-%d", i),
				Title:     fmt.Sprintf("全天实验 %d", i+1),
				Date:      "2026-12-07",
				StartHour: 0,
			})
		}
		return out
	}

	// Case 1: 30 vivarium + 20 reagent + 0 exps -> 2 summary pills.
	l1 := buildWeekAllDayLayout("2026-12-07", nil, append(makeViv(30, true), makeReag(20)...))
	if len(l1.Pills) != 2 {
		t.Fatalf("expected 2 summary pills, got %d: %+v", len(l1.Pills), l1.Pills)
	}
	if l1.Pills[0].Label != "动物房 · 30 项" || l1.Pills[0].Severity != schedule.SeverityDanger {
		t.Fatalf("expected vivarium summary preserving Danger severity, got %+v", l1.Pills[0])
	}
	if l1.Pills[1].Label != "试剂 · 20 项" {
		t.Fatalf("expected reagent summary pill, got %+v", l1.Pills[1])
	}

	// Case 2: 30 vivarium + 20 reagent + 3 all-day exps -> 2 summary pills + "+ 3 项" (3 rows total).
	l2 := buildWeekAllDayLayout("2026-12-07", makeExps(3), append(makeViv(30, false), makeReag(20)...))
	if len(l2.Pills) != 3 {
		t.Fatalf("expected max 3 rows, got %d: %+v", len(l2.Pills), l2.Pills)
	}
	if l2.Pills[2].Label != "+ 3 项" || l2.HiddenCount != 3 {
		t.Fatalf("expected overflow pill '+ 3 项', got %+v", l2.Pills[2])
	}

	// Case 3: 4 all-day exps only -> 2 direct exps + "+ 2 项".
	l3 := buildWeekAllDayLayout("2026-12-07", makeExps(4), nil)
	if len(l3.Pills) != 3 || l3.Pills[2].Label != "+ 2 项" {
		t.Fatalf("expected 2 exps + '+ 2 项', got %+v", l3.Pills)
	}
}

func TestTrackA_WeekCalendarAllDayStripHeightCappedAndTimedGridPreserved(t *testing.T) {
	var evs []schedule.Event
	for i := 0; i < 30; i++ {
		sev := schedule.SeverityInfo
		if i == 0 {
			sev = schedule.SeverityDanger
		}
		evs = append(evs, schedule.Event{
			ID:         fmt.Sprintf("viv-%02d", i),
			Domain:     schedule.DomainVivarium,
			DateYMD:    "2026-12-07",
			Title:      fmt.Sprintf("小鼠笼 C%02d 称重", i+1),
			Severity:   sev,
			SourceType: "vivarium",
			SourceID:   fmt.Sprintf("cage-%02d", i),
		})
	}
	for i := 0; i < 20; i++ {
		evs = append(evs, schedule.Event{
			ID:         fmt.Sprintf("reag-%02d", i),
			Domain:     schedule.DomainReagent,
			DateYMD:    "2026-12-07",
			Title:      fmt.Sprintf("抗体 Ab%02d 到期", i+1),
			Severity:   schedule.SeverityWarning,
			SourceType: "reagent",
			SourceID:   fmt.Sprintf("rg-%02d", i),
		})
	}

	exps := []ExperimentItem{
		{ID: "t1", Title: "上午配液", Date: "2026-12-07", StartHour: 9.0, DurationMin: 60},
		{ID: "t2", Title: "下午检测", Date: "2026-12-07", StartHour: 14.0, DurationMin: 90},
		{ID: "t3", Title: "晚间收样", Date: "2026-12-07", StartHour: 19.0, DurationMin: 60},
		{ID: "a1", Title: "全天备料 1", Date: "2026-12-07", StartHour: 0},
		{ID: "a2", Title: "全天备料 2", Date: "2026-12-07", StartHour: 0},
		{ID: "a3", Title: "全天备料 3", Date: "2026-12-07", StartHour: 0},
	}

	var opened []schedule.Event
	s := &Shell{
		TodayDate:      "2026-12-07",
		SelectedDate:   "2026-12-07",
		CalendarCursor: "2026-12-07",
		CalendarMode:   1,
		Experiments:    exps,
		CalendarEvents: evs,
		OnOpenScheduleEvent: func(ev schedule.Event) {
			opened = append(opened, ev)
		},
	}
	s.OpenCalendarTab()

	tt := render(s.page, 1280, 820)
	tt.Frame()

	for _, want := range []string{"动物房 · 30 项", "试剂 · 20 项", "+ 3 项"} {
		if !tt.HasText(want) {
			t.Fatalf("expected aggregated pill %q in week all-day strip, texts=%v", want, tt.Texts())
		}
	}
	if tt.HasText("小鼠笼 C15 称重") {
		t.Fatalf("raw vivarium event should be aggregated instead of overflowing week all-day strip")
	}

	stripNode, ok := tt.Find("周视图全天栏")
	if !ok {
		t.Fatalf("expected 周视图全天栏 (wk-allday-strip) element")
	}
	if stripNode.H > 92.5 {
		t.Fatalf("expected week all-day strip height <= 92px, got %.1fpx", stripNode.H)
	}

	axisNode, ok := tt.Find("周视图时间轴")
	if !ok {
		t.Fatalf("expected 周视图时间轴 (wk-axis-canvas) timed grid element")
	}
	if axisNode.H < 300 {
		t.Fatalf("expected 07:00-22:00 timed grid to retain ample height (>=300px), got %.1fpx", axisNode.H)
	}

	// Clicking the aggregated vivarium pill opens the popover with all 30 items and click-to-jump.
	if err := tt.Click("动物房 · 30 项"); err != nil {
		t.Fatalf("click 动物房 · 30 项 failed: %v", err)
	}
	tt.Frame()
	if !tt.HasText("动物房节点 (30)") {
		t.Fatalf("expected popover listing 动物房节点 (30), texts=%v", tt.Texts())
	}
	if !tt.HasText("小鼠笼 C01 称重") {
		t.Fatalf("expected individual vivarium event inside popover")
	}
	if err := tt.Click("小鼠笼 C01 称重"); err != nil {
		t.Fatalf("click jump event inside popover failed: %v", err)
	}
	tt.Frame()
	if len(opened) != 1 || opened[0].ID != "viv-00" {
		t.Fatalf("expected OnOpenScheduleEvent called for viv-00, got %+v", opened)
	}
}
