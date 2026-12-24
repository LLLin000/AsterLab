package shell

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/schedule"
	"asterlab-mygo-prototype/internal/theme"
)

func TestSprint25MobileModeLabOnAllOpenPaths(t *testing.T) {
	s := &Shell{
		TodayDate:          "2026-12-23",
		ForceMobilePreview: true,
	}
	s.EnsureTabs()

	// 1. OpenFileInPane passing explicit ModeEdit on Mobile must land in ModeLab.
	s.OpenFileInPane(s.ActivePaneID, "proj/desk.asterml", "桌面创建实验", ModeEdit, false)
	if got := s.ActiveTab(); got == nil || got.Mode != ModeLab {
		t.Fatalf("OpenFileInPane(ModeEdit) on mobile got %+v, want ModeLab", got)
	}

	// 2. Re-opening an existing tab that had ModeEdit must coerce to ModeLab.
	s.SetActiveTabMode(ModeEdit)
	s.OpenFileInPane(s.ActivePaneID, "proj/desk.asterml", "桌面创建实验", ModeEdit, false)
	if got := s.ActiveTab(); got == nil || got.Mode != ModeLab {
		t.Fatalf("re-opening ModeEdit tab on mobile got %+v, want ModeLab", got)
	}

	// 3. OpenExperimentTab from Calendar / Schedule must land in ModeLab.
	s.OpenExperimentTab(ExperimentItem{
		ID:       "exp-cal",
		FilePath: "proj/cal.asterml",
		Title:    "日程实验",
	}, Design)
	if got := s.ActiveTab(); got == nil || got.Mode != ModeLab {
		t.Fatalf("OpenExperimentTab on mobile got %+v, want ModeLab", got)
	}

	// 4. SplitPaneWithTab with ModeEdit must land in ModeLab.
	s.SplitPaneWithTab(s.ActivePaneID, WorkspaceTab{
		Kind:     TabFile,
		Title:    "分栏实验",
		FilePath: "proj/split.asterml",
		Mode:     ModeEdit,
	}, "right")
	if got := s.ActiveTab(); got == nil || got.Mode != ModeLab {
		t.Fatalf("SplitPaneWithTab(ModeEdit) on mobile got %+v, want ModeLab", got)
	}

	// 5. History navigation with recorded ModeEdit must coerce to ModeLab.
	s.History = append(s.History, NavEntry{
		PaneID:   s.ActivePaneID,
		TabID:    "nonexistent",
		FilePath: "proj/hist.asterml",
		Mode:     ModeEdit,
	})
	s.applyHistoryIndex(len(s.History) - 1)
	if got := s.ActiveTab(); got == nil || got.Mode != ModeLab {
		t.Fatalf("applyHistoryIndex(ModeEdit) on mobile got %+v, want ModeLab", got)
	}

	// 6. Explicit DefaultOpenMode == "edit" still opts out of forced ModeLab.
	sEdit := &Shell{
		TodayDate:          "2026-12-23",
		ForceMobilePreview: true,
		DefaultOpenMode:    "edit",
	}
	sEdit.OpenFileInPane(defaultPaneID, "proj/optout.asterml", "编辑偏好实验", ModeEdit, false)
	if got := sEdit.ActiveTab(); got == nil || got.Mode != ModeEdit {
		t.Fatalf("DefaultOpenMode=edit should preserve ModeEdit, got %+v", got)
	}
}

func TestSprint25CalendarHarvestDecouplingAndMobile3DayFolding(t *testing.T) {
	evs := make([]schedule.Event, 0, 33)
	for i := 1; i <= 16; i++ {
		evs = append(evs, schedule.Event{
			ID:       fmt.Sprintf("reagent-buy-harv-%d", i),
			Domain:   schedule.DomainReagent,
		Kind:     schedule.KindReagentPurchase,
			DateYMD:  "2026-12-23",
			Title:    fmt.Sprintf("购入 · C-01 #%d · 海马", i),
			Subtitle: "-80°C 冻存盒#1 · A1",
			Severity: schedule.SeverityInfo,
			SourceID: fmt.Sprintf("harv-%d", i),
		})
	}
	for i := 1; i <= 17; i++ {
		evs = append(evs, schedule.Event{
			ID:       fmt.Sprintf("reagent-exp-rg-%d", i),
			Domain:   schedule.DomainReagent,
			Kind:     schedule.KindReagentExpirySoon,
			DateYMD:  "2026-12-23",
			Title:    fmt.Sprintf("临期 · 试剂-%d", i),
			Subtitle: "4°C 冷藏架",
			Severity: schedule.SeverityWarning,
			SourceID: fmt.Sprintf("rg-%d", i),
		})
	}

	// Harvest detection by @trace marker and cage-tube signature.
	if !isHarvestCryoEvent(evs[0]) {
		t.Fatalf("expected harvest tube event to be detected: %+v", evs[0])
	}
	if got := calendarEventBadgeLabel(evs[0]); got != "取材冻存" {
		t.Fatalf("expected badge label 取材冻存, got %q", got)
	}
	if got := calendarEventDisplayTitle(evs[0]); !strings.HasPrefix(got, "取材 · ") {
		t.Fatalf("expected display title prefix '取材 · ', got %q", got)
	}
	if isHarvestCryoEvent(evs[16]) {
		t.Fatalf("expected normal reagent purchase NOT to be detected as harvest: %+v", evs[16])
	}
	traceEv := schedule.Event{
		ID:       "reagent-buy-abc",
		Domain:   schedule.DomainReagent,
		Kind:     schedule.KindReagentPurchase,
		DateYMD:  "2026-12-23",
		Title:    "购入 · 大鼠脑组织",
		Subtitle: "@trace cage=viv-1|code=C-01",
	}
	if !isHarvestCryoEvent(traceEv) {
		t.Fatalf("expected @trace marker event to be detected as harvest: %+v", traceEv)
	}

	// Desktop week all-day layout separates 取材冻存 vs 试剂.
	layout := buildWeekAllDayLayout("2026-12-23", nil, evs)
	if len(layout.HarvestEvs) != 16 || len(layout.ReagentEvs) != 17 {
		t.Fatalf("expected 16 harvest + 17 reagent, got %d + %d", len(layout.HarvestEvs), len(layout.ReagentEvs))
	}
	foundHarvPill, foundReagPill := false, false
	for _, p := range layout.Pills {
		if p.Kind == weekAllDayPillHarvestSummary && p.Label == "取材冻存 · 16 项" {
			foundHarvPill = true
		}
		if p.Kind == weekAllDayPillReagentSummary && p.Label == "试剂 · 17 项" {
			foundReagPill = true
		}
	}
	if !foundHarvPill || !foundReagPill {
		t.Fatalf("expected both 取材冻存 · 16 项 and 试剂 · 17 项 summary pills, got %+v", layout.Pills)
	}

	// Mobile 3-Day Schedule (CalendarMode == 1) folds high-count events by default and expands on tap.
	s := &Shell{
		TodayDate:          "2026-12-23",
		SelectedDate:       "2026-12-23",
		CalendarCursor:     "2026-12-23",
		CalendarMode:       1,
		ForceMobilePreview: true,
		CalendarEvents:     evs,
	}
	tt := ui.NewTesterWith(func() {
		s.withHost(func() {
			tok := theme.GetTokens(ui.Current().Theme())
			ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				s.calendarHomeView()
			})
			_ = tok
		})
	}, 402, 874, ui.TesterOptions{})
	tt.Frame()
	tt.Frame()

	if !tt.HasText("取材冻存 · 16 项") {
		t.Fatalf("expected mobile 3-day schedule to fold 16 harvest tubes into '取材冻存 · 16 项'")
	}
	if !tt.HasText("试剂 · 17 项") {
		t.Fatalf("expected mobile 3-day schedule to fold 17 reagent events into '试剂 · 17 项'")
	}
	if tt.HasText("临期 · 试剂-17") {
		t.Fatalf("expected individual reagent-17 row to remain folded before tap")
	}

	if err := tt.Click("试剂 · 17 项"); err != nil {
		t.Fatalf("click expand reagents: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("临期 · 试剂-17") {
		t.Fatalf("expected individual reagent row visible after tapping summary; texts=%q", tt.Texts())
	}

	// Mobile Month-day agenda (CalendarMode == 0) also folds cleanly.
	sMonth := &Shell{
		TodayDate:          "2026-12-23",
		SelectedDate:       "2026-12-23",
		CalendarCursor:     "2026-12-23",
		CalendarMode:       0,
		ForceMobilePreview: true,
		CalendarEvents:     evs,
	}
	ttMonth := ui.NewTesterWith(func() {
		ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			sMonth.calendarHomeView()
		})
	}, 402, 874, ui.TesterOptions{})
	ttMonth.Frame()
	ttMonth.Frame()
	if !ttMonth.HasText("取材冻存 · 16 项") || !ttMonth.HasText("试剂 · 17 项") {
		t.Fatalf("expected mobile month-day agenda to fold harvest/reagent events")
	}
}

func TestSprint25VaultLauncherNoOwnedWritesAndErrorVisible(t *testing.T) {
	s := &Shell{
		TodayDate:             "2026-12-23",
		SelectedDate:          "2026-12-23",
		VaultLauncherOpen:     true,
		VaultLauncherName:     "",
		VaultLauncherParent:   "",
		VaultLauncherSeedDemo: true,
		VaultLauncherErr:      "创建失败：目标目录无写入权限",
	}

	tt := ui.NewTesterWith(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			s.renderVaultLauncherDialog()
		})
	}, 1280, 720, ui.TesterOptions{})
	for i := 0; i < 4; i++ {
		tt.Frame()
		tt.Advance(30 * time.Millisecond)
	}

	if writes := tt.OwnedWrites(); len(writes) > 0 {
		t.Fatalf("expected zero signal writes during VaultLauncher render, got %v", writes)
	}
	dlgRect, ok := tt.Find("打开或新建实验库")
	if !ok {
		t.Fatal("expected vault-launcher-dlg bounds")
	}
	errRect, ok := tt.Find("创建失败：目标目录无写入权限")
	if !ok {
		t.Fatal("expected vault launcher error banner text")
	}
	if errRect.Y+errRect.H > dlgRect.Y+dlgRect.H {
		t.Fatalf("vault launcher error clipped below dialog bottom: err=%+v dlg=%+v", errRect, dlgRect)
	}
}
