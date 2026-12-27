package shell

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func TestSprint6DarkroomSettingsRenderAndScreenshot(t *testing.T) {
	prevPreset, prevGlass := theme.ActiveLook()
	defer theme.SetActiveLook(prevPreset, prevGlass)

	s := &Shell{
		TodayDate:         "2026-12-24",
		SelectedDate:      "2026-12-24",
		CalendarCursor:    "2026-12-24",
		ThemeSource:       "dark",
		ThemePreset:       theme.PresetDarkroom,
		LiquidGlass:       true,
		VaultSettingsOpen: true,
		SettingsView:      SettingsState{Category: "appearance"},
	}
	s.SyncThemeLook()

	tt := ui.NewTesterWith(func() {
		s.SyncThemeLook()
		s.RenderSplitView()
	}, 1080, 720, ui.TesterOptions{Dark: true})
	tt.Frame()
	tt.Frame()

	if !tt.HasText("纯黑") {
		t.Fatalf("expected Settings -> 外观 to render '纯黑' swatch tile")
	}
	if !tt.HasText("纯黑背景") {
		t.Fatalf("expected Settings -> 外观 to render '纯黑背景' subtitle")
	}
	tok := theme.TokensFor(theme.PresetDarkroom, false, true)
	if !tok.Dark || tok.Canvas != style.Hex("#000000") || tok.Surface != style.Hex("#0C0C0C") {
		t.Fatalf("darkroom tokens must stay pure OLED neutral darkroom even when light requested: %+v", tok)
	}

	img := tt.Image()
	if img == nil {
		t.Fatal("expected non-nil rendered image")
	}
	shotPath := `C:\Users\Lin\.gemini\antigravity-cli\brain\042e8fc5-a5d2-4389-90fc-0ae4530de957\sprint6-shots\sprint6_darkroom_oled_settings.png`
	if err := os.MkdirAll(filepath.Dir(shotPath), 0o755); err != nil {
		t.Fatalf("mkdir shot dir: %v", err)
	}
	f, err := os.Create(shotPath)
	if err != nil {
		t.Fatalf("create shot file: %v", err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatalf("encode png: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close png: %v", err)
	}
}

func TestSprint6DarkroomSwitchFromLightMode(t *testing.T) {
	prevPreset, prevGlass := theme.ActiveLook()
	defer theme.SetActiveLook(prevPreset, prevGlass)

	changed := 0
	s := &Shell{
		TodayDate:         "2026-12-24",
		SelectedDate:      "2026-12-24",
		CalendarCursor:    "2026-12-24",
		ThemeSource:       "light",
		ThemePreset:       theme.PresetPaper,
		LiquidGlass:       true,
		VaultSettingsOpen: true,
		SettingsView:      SettingsState{Category: "appearance"},
		OnSettingsChanged: func() { changed++ },
	}
	s.SyncThemeLook()

	tt := ui.NewTesterWith(func() {
		s.SyncThemeLook()
		s.RenderSplitView()
	}, 1080, 720, ui.TesterOptions{Dark: false})
	defer tt.Close()
	tt.Frame()

	// 1. While resolved polarity is Light, clicking 纯黑 must NOT contradict Light mode.
	_ = tt.Click("纯黑")
	tt.Frame()
	if s.ThemePreset == theme.PresetDarkroom {
		t.Fatalf("expected 纯黑 swatch disabled in Light mode, got ThemePreset=%q", s.ThemePreset)
	}

	// 2. Switch to Dark mode -> 纯黑 becomes selectable and activates PresetDarkroom.
	s.ThemeSource = "dark"
	s.SyncThemeLook()
	s.Invalidate()
	tt.Frame()
	if err := tt.Click("纯黑"); err != nil {
		t.Fatalf("failed to click '纯黑' radio tile in Dark Settings -> 外观: %v", err)
	}
	tt.Frame()

	if s.ThemePreset != theme.PresetDarkroom {
		t.Fatalf("ThemePreset=%q, want %q", s.ThemePreset, theme.PresetDarkroom)
	}
	if changed == 0 {
		t.Fatal("expected OnSettingsChanged to be invoked when selecting darkroom preset")
	}
	gotPreset, _ := theme.ActiveLook()
	if gotPreset != theme.PresetDarkroom {
		t.Fatalf("ActiveLook preset=%q, want %q", gotPreset, theme.PresetDarkroom)
	}
}

func TestSprint6CalendarCascadeRescheduleHelpers(t *testing.T) {
	var calls []struct {
		rel  string
		date string
		tm   string
	}
	primary := ExperimentItem{
		ID:        "exp1",
		FilePath:  "studies/tumor.md",
		Title:     "肿瘤荷瘤药效评估",
		Date:      "2026-12-20",
		StartHour: 9.5,
		Stage:     StageReady,
	}
	derived := ExperimentItem{
		ID:            "exp1#step-readout",
		FilePath:      "studies/tumor.md",
		Title:         "肿瘤荷瘤药效评估 · D3 瘤体测量",
		Date:          "2026-12-23",
		StartHour:     14.0,
		Stage:         StageReady,
		IsDerivedStep: true,
	}
	s := &Shell{
		TodayDate:    "2026-12-20",
		SelectedDate: "2026-12-20",
		Experiments:  []ExperimentItem{primary, derived},
		OnRescheduleExperiment: func(relPath, newDateYMD, newStartHHMM string) {
			calls = append(calls, struct {
				rel  string
				date string
				tm   string
			}{relPath, newDateYMD, newStartHHMM})
		},
	}

	s.cascadeExperimentByDays(primary, 1)
	s.cascadeExperimentByDays(primary, -1)
	s.cascadeExperimentByDays(derived, 2)

	if len(calls) != 3 {
		t.Fatalf("got %d calls, want 3: %+v", len(calls), calls)
	}
	if calls[0].rel != "studies/tumor.md" || calls[0].date != "cascade:2026-12-21" || calls[0].tm != "09:30" {
		t.Fatalf("call[0] unexpected: %+v", calls[0])
	}
	if calls[1].rel != "studies/tumor.md" || calls[1].date != "cascade:2026-12-19" || calls[1].tm != "09:30" {
		t.Fatalf("call[1] unexpected: %+v", calls[1])
	}
	// Derived step must anchor relative to primary Date (2026-12-20 + 2d = 2026-12-22) and not clobber start time.
	if calls[2].rel != "studies/tumor.md" || calls[2].date != "cascade:2026-12-22" || calls[2].tm != "" {
		t.Fatalf("call[2] unexpected: %+v", calls[2])
	}
}
