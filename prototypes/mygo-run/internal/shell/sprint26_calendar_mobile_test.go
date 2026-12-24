package shell

import (
	"strings"
	"testing"
	"time"
)

func TestSprint26CalendarCrossYearFeb2027NoSkip(t *testing.T) {
	// Start at 2026-12-31 (the classic AddDate(0, 1, 0) Feb-skip trap).
	cur := time.Date(2026, 12, 31, 0, 0, 0, 0, time.Local)
	jan := shiftMonthStart(cur, 1)
	if jan.Year() != 2027 || jan.Month() != time.January || jan.Day() != 1 {
		t.Fatalf("shiftMonthStart(2026-12-31, +1) = %s, want 2027-01-01", jan.Format("2006-01-02"))
	}
	feb := shiftMonthStart(jan, 1)
	if feb.Year() != 2027 || feb.Month() != time.February || feb.Day() != 1 {
		t.Fatalf("shiftMonthStart(2027-01-01, +1) = %s, want 2027-02-01", feb.Format("2006-01-02"))
	}
	mar := shiftMonthStart(feb, 1)
	if mar.Year() != 2027 || mar.Month() != time.March || mar.Day() != 1 {
		t.Fatalf("shiftMonthStart(2027-02-01, +1) = %s, want 2027-03-01", mar.Format("2006-01-02"))
	}
	backFeb := shiftMonthStart(mar, -1)
	if backFeb.Year() != 2027 || backFeb.Month() != time.February || backFeb.Day() != 1 {
		t.Fatalf("shiftMonthStart(2027-03-01, -1) = %s, want 2027-02-01", backFeb.Format("2006-01-02"))
	}
	// Also verify stepping directly from 2027-01-31 never skips February 2027!
	jan31 := time.Date(2027, 1, 31, 0, 0, 0, 0, time.Local)
	directFeb := shiftMonthStart(jan31, 1)
	if directFeb.Year() != 2027 || directFeb.Month() != time.February || directFeb.Day() != 1 {
		t.Fatalf("shiftMonthStart(2027-01-31, +1) = %s, want 2027-02-01", directFeb.Format("2006-01-02"))
	}
}

func TestSprint26CalendarCrossYearWeekHeader(t *testing.T) {
	wStart := time.Date(2026, 12, 28, 0, 0, 0, 0, time.Local)
	wEnd := time.Date(2027, 1, 3, 0, 0, 0, 0, time.Local)
	got := formatCalendarWeekRange(wStart, wEnd)
	if !strings.Contains(got, "2026") || !strings.Contains(got, "2027") {
		t.Fatalf("cross-year week range %q must contain both 2026 and 2027", got)
	}
	if got != "2026/12/28 – 2027/01/03" {
		t.Fatalf("cross-year week range = %q, want %q", got, "2026/12/28 – 2027/01/03")
	}

	sameYear := formatCalendarWeekRange(
		time.Date(2026, 12, 14, 0, 0, 0, 0, time.Local),
		time.Date(2026, 12, 20, 0, 0, 0, 0, time.Local),
	)
	if sameYear != "12/14 – 12/20" {
		t.Fatalf("same-year week range = %q, want %q", sameYear, "12/14 – 12/20")
	}
}

func TestSprint26MobileDrawerEnforcesModeLabOverDesktopDefault(t *testing.T) {
	s := &Shell{
		TodayDate:          "2026-12-23",
		ForceMobilePreview: true,
		// Simulate settings.go:461 ensureSettingsDefaults() setting DefaultOpenMode="edit".
		DefaultOpenMode: "edit",
	}
	s.EnsureTabs()

	// Pre-populate a tab that was opened/restored in ModeEdit from Desktop.
	pane := s.ActivePane()
	pane.Tabs = append(pane.Tabs, WorkspaceTab{
		ID:       s.nextTabID("file"),
		Kind:     TabFile,
		Title:    "桌面编辑实验",
		FilePath: "proj/desk_created.asterml",
		Mode:     ModeEdit,
	})

	// Opening from mobile drawer/calendar/home must land in ModeLab.
	s.openFileFromMobileSurface("proj/desk_created.asterml", "桌面编辑实验")
	if got := s.ActiveTab(); got == nil || got.Mode != ModeLab {
		t.Fatalf("openFileFromMobileSurface(existing ModeEdit tab) got %+v, want ModeLab", got)
	}

	// Opening a brand new file via OpenExperimentTab on Mobile must also land in ModeLab.
	s.OpenExperimentTab(ExperimentItem{
		ID:       "exp-2",
		FilePath: "proj/new_from_cal.asterml",
		Title:    "日程打开实验",
	}, Design)
	if got := s.ActiveTab(); got == nil || got.Mode != ModeLab {
		t.Fatalf("OpenExperimentTab on mobile got %+v, want ModeLab", got)
	}

	// Explicit user toggle to ModeEdit in this session persists when re-opening that same file.
	s.markMobileExplicitEditMode("proj/desk_created.asterml", true)
	s.openFileFromMobileSurface("proj/desk_created.asterml", "桌面编辑实验")
	if got := s.ActiveTab(); got == nil || got.Mode != ModeEdit {
		t.Fatalf("after explicit mobile edit toggle, expected ModeEdit, got %+v", got)
	}
}

func TestSprint26BenchTimerPersistsAcrossRestart(t *testing.T) {
	vaultDir := t.TempDir()
	s1 := &Shell{VaultPathInput: vaultDir}
	s1.ensureRightDrawerDefaults()
	s1.BenchTimer.PresetMin = 30
	s1.BenchTimer.CustomMin = "30"
	s1.BenchTimer.TotalSec = 30 * 60
	s1.BenchTimer.BaseRemSec = 600
	s1.BenchTimer.RemainingSec = 600
	s1.BenchTimer.Running = true
	s1.BenchTimer.StartedAt = time.Now().Add(-10 * time.Second)
	s1.saveBenchTimerState()

	// Simulate fresh process restart loading from the same vault.
	s2 := &Shell{VaultPathInput: vaultDir}
	s2.ensureRightDrawerDefaults()
	if !s2.BenchTimer.Running {
		t.Fatalf("expected restored bench timer to be running")
	}
	if s2.BenchTimer.TotalSec != 1800 {
		t.Fatalf("restored TotalSec = %d, want 1800", s2.BenchTimer.TotalSec)
	}
	if s2.BenchTimer.RemainingSec < 580 || s2.BenchTimer.RemainingSec > 592 {
		t.Fatalf("restored RemainingSec = %d, want ~590", s2.BenchTimer.RemainingSec)
	}
}
