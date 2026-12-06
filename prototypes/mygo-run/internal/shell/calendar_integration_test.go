package shell

import (
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/vault"
)

func TestCalendarTodayAgendaStripAndIntentDispatch(t *testing.T) {
	var gotIntents []OpenExperimentIntent
	s := &Shell{
		TodayDate:      "2026-12-07",
		SelectedDate:   "2026-12-07",
		CalendarCursor: "2026-12-07",
		TodayAgenda: vault.TodayAgendaProjection{
			TodayActions: []vault.AgendaEntry{
				{
					RelPath:      "exp/today.asterml",
					DocTitle:     "今日配液",
					StepID:       "step-1",
					StepTitle:    "量取定容",
					ActionKind:   "active",
					PlannedAt:    time.Date(2026, 12, 7, 14, 0, 0, 0, time.Local),
					ChecksDone:   0,
					ChecksTotal:  2,
					ResumeStepID: "step-1",
				},
			},
			OverdueIncomplete: []vault.AgendaEntry{
				{
					RelPath:      "exp/overdue.asterml",
					DocTitle:     "昨日未完实验",
					StepID:       "step-2",
					StepTitle:    "仪器检测",
					ActionKind:   "active",
					ChecksDone:   1,
					ChecksTotal:  3,
					ResumeStepID: "step-2",
				},
			},
			Waiting: []vault.AgendaEntry{
				{
					RelPath:      "exp/wait.asterml",
					DocTitle:     "材料平衡中",
					StepID:       "step-wait",
					StepTitle:    "24 h 平衡",
					ActionKind:   "wait",
					RunningTimer: "tm_wait",
				},
			},
			Unscheduled: []vault.DocRef{
				{RelPath: "exp/free.asterml", Title: "自由草稿"},
			},
		},
		OnOpenIntent: func(intent OpenExperimentIntent) {
			gotIntents = append(gotIntents, intent)
		},
	}
	s.OpenCalendarTab()

	tt := render(s.page, 1280, 820)
	tt.Frame()

	for _, want := range []string{"今日实验", "今日操作 1 · 未完成 1 · 等待 1 · 待安排 1", "继续运行：昨日未完实验", "展开今日议程"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q in %q", want, tt.Texts())
		}
	}

	// Expand all 4 sections and verify headings + unscheduled chip
	if err := tt.Click("展开今日议程"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"今日需要操作 (1)", "未完成 (1)", "正在等待 (1)", "待安排实验 (1)", "自由草稿"} {
		if !tt.HasText(want) {
			t.Fatalf("expanded TodayAgenda missing %q in %q", want, tt.Texts())
		}
	}

	// Quick resume CTA dispatches OpenModeLab + exact overdue step
	if err := tt.Click("继续运行：昨日未完实验"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(gotIntents) == 0 || gotIntents[0].Mode != OpenModeLab || gotIntents[0].FilePath != "exp/overdue.asterml" || gotIntents[0].StepID != "step-2" {
		t.Fatalf("expected OpenModeLab intent for overdue step-2, got %+v", gotIntents)
	}
}

func TestRightDrawerVaultTimersDispatchOpenIntent(t *testing.T) {
	var gotIntents []OpenExperimentIntent
	s := &Shell{
		TodayDate:      "2026-12-07",
		SelectedDate:   "2026-12-07",
		CalendarCursor: "2026-12-07",
		RightOpen:      true,
		RightTab:       1, // Calc/Timers tab
		VaultTimers: []vault.VaultTimerEntry{
			{
				RelPath:    "exp/biofilm.asterml",
				DocTitle:   "生物膜评价",
				StepID:     "step-treat",
				TimerID:    "tm1",
				Title:      "8 h 加药孵育",
				Status:     "running",
				Mode:       "countdown",
				PlannedSec: 8 * 3600,
			},
		},
		OnOpenIntent: func(intent OpenExperimentIntent) {
			gotIntents = append(gotIntents, intent)
		},
	}

	tt := render(s.RenderSplitView, 1400, 880)
	tt.Frame()
	if !tt.HasText("Vault 全局计时器") {
		if err := tt.Click("查看计时器"); err != nil {
			t.Fatalf("open timers drawer failed: %v", err)
		}
		tt.Frame()
	}
	if !tt.HasText("Vault 全局计时器") {
		t.Fatalf("expected Vault 全局计时器 in right drawer, got %q", tt.Texts())
	}
	if err := tt.Click("打开"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(gotIntents) != 1 || gotIntents[0].FilePath != "exp/biofilm.asterml" || gotIntents[0].StepID != "step-treat" || gotIntents[0].Mode != OpenModeLab {
		t.Fatalf("expected timer open to dispatch ModeLab intent with step-treat, got %+v", gotIntents)
	}
}
