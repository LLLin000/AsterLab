package shell

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func TestSettingsThemeSwitchingRestoresLightPolarityOnSystemMode(t *testing.T) {
	defer theme.SetActiveLook(theme.PresetPaper, true)

	sh := &Shell{
		TodayDate:         "2026-12-27",
		VaultSettingsOpen: true,
		ThemeSource:       "dark",
		ThemePreset:       theme.PresetPaper,
		LiquidGlass:       true,
		SettingsView:      SettingsState{Category: "appearance"},
	}

	var ctx *ui.Context
	tt := ui.NewTesterWith(func() {
		ctx = ui.Current()
		sh.RenderSplitView()
	}, 1180, 820, ui.TesterOptions{Dark: false})
	defer tt.Close()
	tt.SetDark(false)
	tt.Frame()
	curDark := func() bool {
		return ctx != nil && ctx.Theme() != nil && ctx.Theme().Dark
	}

	// 1. Under dark mode, switch preset to 纯黑 (PresetDarkroom) -> Dark=true.
	if err := tt.Click("纯黑"); err != nil {
		t.Fatalf("click 纯黑 preset: %v", err)
	}
	tt.Frame()
	if sh.ThemePreset != theme.PresetDarkroom || !curDark() {
		t.Fatalf("expected PresetDarkroom active with dark=true, got preset=%q dark=%v", sh.ThemePreset, curDark())
	}

	// 2. Switch ThemeSource to system on a Light OS -> must auto-fallback from PresetDarkroom and restore Light polarity!
	sh.ThemeSource = "system"
	sh.SyncThemeLook()
	sh.Invalidate()
	tt.Frame()
	if sh.ThemePreset == theme.PresetDarkroom || curDark() {
		t.Fatalf("expected switching 纯黑 -> system on Light OS to auto-fallback to light preset with dark=false, got preset=%q dark=%v", sh.ThemePreset, curDark())
	}
}

func TestSettingsSearchSupportsCJKPinyin(t *testing.T) {
	sh := &Shell{
		TodayDate:         "2026-12-27",
		VaultSettingsOpen: true,
		ThemeSource:       "system",
		ThemePreset:       theme.PresetPaper,
	}
	var cats []settingsCategory
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		cats = sh.obsidianSettingsCategories()
	}, 1180, 820)
	defer tt.Close()
	tt.Frame()

	cases := []struct {
		query      string
		wantCatIDs map[string]bool
	}{
		{"zhuti", map[string]bool{"appearance": true}},
		{"kuaijiejian", map[string]bool{"hotkeys": true}},
		{"tongbu", map[string]bool{"sync": true}},
	}
	for _, tc := range cases {
		res := searchSettings(cats, tc.query)
		if len(res) == 0 {
			t.Fatalf("searchSettings(%q) returned 0 matches", tc.query)
		}
		matchedCat := false
		for _, r := range res {
			if tc.wantCatIDs[cats[r.Category].ID] {
				matchedCat = true
				break
			}
		}
		if !matchedCat {
			t.Fatalf("searchSettings(%q) did not match expected categories %v (got %d results)", tc.query, tc.wantCatIDs, len(res))
		}
	}
}
