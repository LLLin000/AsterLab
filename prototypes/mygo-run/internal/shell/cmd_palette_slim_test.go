package shell

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func TestPlainThemeNamesNoFancyLabels(t *testing.T) {
	sh := &Shell{
		TodayDate:         "2026-12-25",
		VaultSettingsOpen: true,
		ThemeSource:       "light",
		ThemePreset:       theme.PresetPaper,
		SettingsView:      SettingsState{Category: "appearance"},
	}
	tt := render(sh.RenderSplitView, 1180, 820)
	tt.Frame()

	for _, want := range []string{"默认", "暖纸", "柔暖", "冷灰", "纯黑", "纯黑背景"} {
		if !tt.HasText(want) {
			t.Fatalf("Settings -> 外观 missing plain theme label %q: %v", want, tt.Texts())
		}
	}

	all := strings.Join(tt.Texts(), "\n")
	for _, banned := range []string{
		"冷瓷水银", "温润宣瓷", "冷玉普鲁士", "石板琥珀",
		"曜石水银", "松烟秘色", "雾夜石板", "暗室纯黑",
		"630nm", "OLED", "红光", "冷瓷白",
	} {
		if strings.Contains(all, banned) {
			t.Fatalf("Settings -> 外观 still contains banned fancy label %q", banned)
		}
	}

	// Verify tour & default hotkey labels use Ctrl+O / Ctrl+P instead of stale Ctrl+K.
	for _, step := range workbenchTourSteps {
		for _, tip := range step.Tips {
			if strings.Contains(tip, "Ctrl+K") {
				t.Fatalf("tour tip still references Ctrl+K: %q", tip)
			}
		}
	}
	var foundQuick, foundPalette bool
	for _, spec := range defaultHotkeySpecs {
		if spec.ID == "cmd.quick_switcher" {
			foundQuick = true
			if spec.Default != "Ctrl+O" || spec.Action != "快速跳转" {
				t.Fatalf("cmd.quick_switcher = (%q, %q), want (快速跳转, Ctrl+O)", spec.Action, spec.Default)
			}
		}
		if spec.ID == "cmd.palette" {
			foundPalette = true
			if spec.Default != "Ctrl+P / Ctrl+K" || spec.Action != "命令面板" {
				t.Fatalf("cmd.palette = (%q, %q), want (命令面板, Ctrl+P / Ctrl+K)", spec.Action, spec.Default)
			}
		}
	}
	if !foundQuick || !foundPalette {
		t.Fatalf("expected both cmd.quick_switcher and cmd.palette in defaultHotkeySpecs (quick=%v palette=%v)", foundQuick, foundPalette)
	}
}

func TestCommandPaletteSlimmedAndNoDuplicatePresets(t *testing.T) {
	sh := &Shell{
		TodayDate:   "2026-12-25",
		PaletteMode: "commands",
	}
	sh.EnsureTabs()

	entries := sh.buildPaletteEntries()
	if len(entries) > 16 {
		titles := make([]string, 0, len(entries))
		for _, e := range entries {
			titles = append(titles, e.title)
		}
		t.Fatalf("main commands list too long: got %d (want <=16): %v", len(entries), titles)
	}

	for _, e := range entries {
		switch e.key {
		case "cmd-preset-paper", "cmd-preset-zinc", "cmd-preset-warm", "cmd-toggle-glass", "cmd-check-update", "cmd-welcome-guide":
			t.Fatalf("removed redundant command %q still present in top-level list", e.key)
		}
	}

	// Verify sidebar nav commands are placed at the very end.
	if len(entries) < 3 {
		t.Fatalf("unexpectedly few entries: %d", len(entries))
	}
	tail := entries[len(entries)-3:]
	for _, e := range tail {
		if e.key != "cmd-home" && e.key != "cmd-cal" && e.key != "cmd-pantry" {
			t.Fatalf("expected sidebar nav items at tail of commands list, got %q (%q)", e.key, e.title)
		}
	}

	// Verify CommandRegistry has no duplicate theme.preset.* entries.
	reg := sh.ensureCommandRegistry()
	for _, sp := range reg.All() {
		if strings.HasPrefix(sp.ID, "theme.preset.") {
			t.Fatalf("duplicate theme preset %q still registered in CommandRegistry", sp.ID)
		}
	}
}

func TestCommandPaletteCompactSingleLineAndOrdering(t *testing.T) {
	sh := &Shell{
		TodayDate:         "2026-12-25",
		PaletteOpen:       true,
		PaletteMode:       "commands",
		OnUnifiedImport:   func() {},
		OnQuickLANSync:    func() {},
		OnQuickNewReagent: func() {},
		PaletteCommands: []PaletteCommand{
			{
				ID:       "feedback-mode-toggle",
				Title:    "开启 / 关闭可视化截图标注反馈模式",
				Subtitle: "在右下角显示悬浮反馈工具条，支持红框截图批注",
				OnRun:    func() {},
			},
		},
	}
	sh.EnsureTabs()
	sh.OpenFileInPane(sh.ActivePaneID, "exp/a.md", "A", ModeEdit, false)

	entries := sh.buildPaletteEntries()
	themeIdx, feedbackIdx := -1, -1
	for i, e := range entries {
		if e.key == "cmd-theme-menu" {
			themeIdx = i
		}
		if e.key == "host-feedback-mode-toggle" {
			feedbackIdx = i
		}
	}
	if themeIdx < 0 || themeIdx >= 8 {
		t.Fatalf("expected 切换外观主题… in top 8 rows (0..7), got idx=%d", themeIdx)
	}
	if feedbackIdx != len(entries)-1 {
		t.Fatalf("expected feedback-mode-toggle at very bottom (%d), got idx=%d", len(entries)-1, feedbackIdx)
	}

	// Render desktop commands mode and verify single-line rows hide noisy gray subtitles.
	tt := render(sh.RenderSplitView, 1280, 820)
	tt.Frame()
	for _, hiddenSub := range []string{
		"创建并打开空白实验文档",
		"从模板文件夹选择模板插入当前实验",
		"默认 / 暖纸 / 冷灰 / 深色 / 纯黑",
		"搜索全部实验步骤、配方、试剂编号与笔记",
	} {
		if tt.HasText(hiddenSub) {
			t.Fatalf("commands mode must not render noisy subtitle %q visually", hiddenSub)
		}
	}
	if !tt.HasText("切换外观主题…") || !tt.HasText("新建实验") {
		t.Fatalf("commands mode missing primary titles: %v", tt.Texts())
	}

	// Ctrl+O switcher shows single-line kind badge + right-aligned meta.
	sh.PaletteMode = ""
	sh.Experiments = []ExperimentItem{
		{ID: "e1", Folder: "wb", FilePath: "wb/akt.md", Title: "p-AKT 检测", Date: "2026-12-25", Stage: StageReady},
	}
	sh.PantryItems = []QuickPantryItem{
		{ID: "p1", Name: "PBS 缓冲液", Location: "RT-A1", Status: "unopened"},
	}
	sh.PaletteCages = []PaletteCageItem{
		{ID: "c1", Code: "CAGE-01", Strain: "C57BL/6J", Species: "小鼠", Count: 5, Location: "IVC-2"},
	}
	sh.signalPool().String("palette-mode", &sh.PaletteMode).Set("")
	sh.Invalidate()
	tt.Frame()
	for _, want := range []string{"文件", "试剂", "动物", "wb · 2026-12-25"} {
		if !tt.HasText(want) {
			t.Fatalf("Ctrl+O switcher missing compact metadata %q: %v", want, tt.Texts())
		}
	}
}

func TestCommandPaletteOnlyInFileTabAndGroupFolding(t *testing.T) {
	var krtCalled, unifiedImportCalled, lanSyncCalled, newReagentCalled int
	sh := &Shell{
		TodayDate:         "2026-12-25",
		PaletteMode:       "commands",
		OnOpenKRTModal:    func() { krtCalled++ },
		OnUnifiedImport:   func() { unifiedImportCalled++ },
		OnQuickLANSync:    func() { lanSyncCalled++ },
		OnQuickNewReagent: func() { newReagentCalled++ },
		PaletteCommands: []PaletteCommand{
			{ID: "export-pdf", Title: "导出当前实验 PDF", Group: "export", OnlyInFileTab: true, OnRun: func() {}},
			{ID: "export-xlsx", Title: "导出 Excel (.xlsx)", Group: "export", OnlyInFileTab: true, OnRun: func() {}},
			{ID: "import-pzfx", Title: "导入 Prism (.pzfx)", Group: "import", OnRun: func() {}},
			{ID: "import-sop", Title: "导入 SOP 文档", Group: "import", OnRun: func() {}},
			{ID: "seal-doc", Title: "电子签章锁定记录", OnlyInFileTab: true, OnRun: func() {}},
		},
	}
	sh.EnsureTabs()
	sh.OpenHomeTab()

	// Outside TabFile: export-* folded, import-* folded (OnUnifiedImport set), OnlyInFileTab hidden.
	homeCmds := sh.buildPaletteEntries()
	for _, e := range homeCmds {
		switch e.key {
		case "host-export-pdf", "host-export-xlsx", "host-import-pzfx", "host-import-sop", "host-seal-doc", "cmd-toggle-mode":
			t.Fatalf("command %q (%q) must not be flat-listed on Home tab", e.key, e.title)
		}
	}

	// Verify export sub-view on Home tab hides OnlyInFileTab items but keeps KRT.
	sh.PaletteMode = "export"
	sh.PaletteQuery = ""
	homeExport := sh.buildPaletteEntries()
	if len(homeExport) != 1 || homeExport[0].key != "cmd-export-krt" {
		t.Fatalf("expected only KRT in export sub-view on Home tab, got %+v", homeExport)
	}

	// Top-level search for PDF on Home tab must NOT surface OnlyInFileTab export-pdf.
	sh.PaletteMode = "commands"
	sh.PaletteQuery = "PDF"
	for _, e := range sh.buildPaletteEntries() {
		if e.key == "host-export-pdf" {
			t.Fatalf("OnlyInFileTab command host-export-pdf leaked into top-level search on Home tab")
		}
	}

	// Open a file tab: OnlyInFileTab items appear in export sub-view, main list, and direct search.
	sh.OpenFileInPane(sh.ActivePaneID, "exp/demo.md", "Demo", ModeEdit, false)
	sh.PaletteMode = "commands"
	sh.PaletteQuery = ""
	fileCmds := sh.buildPaletteEntries()
	var hasToggleMode, hasSeal, hasExportMenu, hasUnifiedImport, hasLAN, hasNewReagent bool
	for _, e := range fileCmds {
		switch e.key {
		case "cmd-toggle-mode":
			hasToggleMode = true
		case "host-seal-doc":
			hasSeal = true
		case "cmd-export-menu":
			hasExportMenu = true
		case "cmd-import-unified":
			hasUnifiedImport = true
			e.runAct()
		case "cmd-quick-lan-sync":
			hasLAN = true
			e.runAct()
		case "cmd-quick-new-reagent":
			hasNewReagent = true
			e.runAct()
		case "host-export-pdf", "host-export-xlsx", "host-import-pzfx", "host-import-sop":
			t.Fatalf("grouped command %q should not be flat-listed in main commands view", e.key)
		}
	}
	if !hasToggleMode || !hasSeal || !hasExportMenu || !hasUnifiedImport || !hasLAN || !hasNewReagent {
		t.Fatalf("missing expected file-tab commands: toggle=%v seal=%v export=%v import=%v lan=%v reagent=%v",
			hasToggleMode, hasSeal, hasExportMenu, hasUnifiedImport, hasLAN, hasNewReagent)
	}
	if unifiedImportCalled != 1 || lanSyncCalled != 1 || newReagentCalled != 1 {
		t.Fatalf("expected callbacks called once each, got import=%d lan=%d reagent=%d",
			unifiedImportCalled, lanSyncCalled, newReagentCalled)
	}

	// Direct search from top-level commands hits sub-view items in 1 step.
	for _, tc := range []struct {
		query string
		want  string
	}{
		{"KRT", "cmd-export-krt"},
		{"PDF", "host-export-pdf"},
		{"纯黑", "cmd-theme-darkroom"},
		{"暖纸", "cmd-theme-warm"},
		{"深色", "cmd-theme-dark"},
	} {
		sh.PaletteMode = "commands"
		sh.PaletteQuery = tc.query
		hits := sh.buildPaletteEntries()
		found := false
		for _, e := range hits {
			if e.key == tc.want {
				found = true
				if tc.want == "cmd-export-krt" {
					e.runAct()
				}
				break
			}
		}
		if !found {
			t.Fatalf("top-level search %q did not surface %q (got %d hits)", tc.query, tc.want, len(hits))
		}
	}
	if krtCalled != 1 {
		t.Fatalf("expected OnOpenKRTModal called once via direct search, got %d", krtCalled)
	}
}

func TestCommandPaletteExportAndThemeSubViews(t *testing.T) {
	prevPreset, prevGlass := theme.ActiveLook()
	defer theme.SetActiveLook(prevPreset, prevGlass)

	sh := &Shell{
		TodayDate:      "2026-12-25",
		PaletteOpen:    true,
		PaletteMode:    "commands",
		ThemeSource:    "light",
		ThemePreset:    theme.PresetPaper,
		OnOpenKRTModal: func() {},
		PaletteCommands: []PaletteCommand{
			{ID: "export-pdf", Title: "导出当前实验 PDF", Group: "export", OnlyInFileTab: true, OnRun: func() {}},
		},
	}
	sh.EnsureTabs()
	sh.OpenFileInPane(sh.ActivePaneID, "exp/a.md", "A", ModeEdit, false)

	tt := render(sh.RenderSplitView, 1280, 820)
	tt.Frame()

	// Click into 导出… sub-view.
	if err := tt.Click("导出…"); err != nil {
		t.Fatalf("click 导出…: %v", err)
	}
	tt.Frame()
	if !sh.PaletteOpen || sh.PaletteMode != "export" {
		t.Fatalf("expected export sub-view open, open=%v mode=%q", sh.PaletteOpen, sh.PaletteMode)
	}
	if !tt.HasText("导出当前实验 PDF") || !tt.HasText("论文材料表 (KRT 可编辑面板)") {
		t.Fatalf("export sub-view missing items: %v", tt.Texts())
	}

	// Backspace on empty input returns to commands mode.
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if !sh.PaletteOpen || sh.PaletteMode != "commands" {
		t.Fatalf("expected Backspace on empty query to return to commands, open=%v mode=%q", sh.PaletteOpen, sh.PaletteMode)
	}

	// Click into 切换外观主题… sub-view.
	if err := tt.Click("切换外观主题…"); err != nil {
		t.Fatalf("click 切换外观主题…: %v", err)
	}
	tt.Frame()
	if !sh.PaletteOpen || sh.PaletteMode != "theme" {
		t.Fatalf("expected theme sub-view open, open=%v mode=%q", sh.PaletteOpen, sh.PaletteMode)
	}
	for _, want := range []string{"默认（浅色）", "暖纸", "冷灰", "深色", "纯黑"} {
		if !tt.HasText(want) {
			t.Fatalf("theme sub-view missing %q: %v", want, tt.Texts())
		}
	}

	// Esc inside theme sub-view returns to commands instead of closing palette.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !sh.PaletteOpen || sh.PaletteMode != "commands" {
		t.Fatalf("expected Esc in theme sub-view to return to commands, open=%v mode=%q", sh.PaletteOpen, sh.PaletteMode)
	}

	// Re-enter theme sub-view and select 纯黑.
	if err := tt.Click("切换外观主题…"); err != nil {
		t.Fatalf("re-open theme sub-view: %v", err)
	}
	tt.Frame()
	if err := tt.Click("纯黑"); err != nil {
		t.Fatalf("click 纯黑: %v", err)
	}
	tt.Frame()
	if sh.ThemePreset != theme.PresetDarkroom || sh.ThemeSource != "dark" || sh.PaletteOpen {
		t.Fatalf("expected darkroom theme applied and palette closed, preset=%q source=%q open=%v",
			sh.ThemePreset, sh.ThemeSource, sh.PaletteOpen)
	}
}

func TestCommandPaletteSubViewEscapeReturnsToCommandsEvenUnfocused(t *testing.T) {
	sh := &Shell{
		TodayDate:      "2026-12-25",
		PaletteOpen:    true,
		PaletteMode:    "commands",
		ThemeSource:    "light",
		ThemePreset:    theme.PresetPaper,
		OnOpenKRTModal: func() {},
		PaletteCommands: []PaletteCommand{
			{ID: "export-pdf", Title: "导出当前实验 PDF", Group: "export", OnlyInFileTab: true, OnRun: func() {}},
		},
	}
	sh.EnsureTabs()
	sh.OpenFileInPane(sh.ActivePaneID, "exp/a.md", "A", ModeEdit, false)

	tt := render(sh.RenderSplitView, 1280, 820)
	tt.Frame()

	for _, tc := range []struct {
		trigger  string
		wantMode string
		blurText string
	}{
		{"导出…", "export", "导出"},
		{"切换外观主题…", "theme", "切换外观主题"},
		{"插入模板…", "templates", "插入模板"},
	} {
		// Ensure starting in main commands list.
		if !sh.PaletteOpen || sh.PaletteMode != "commands" {
			t.Fatalf("before %s expected open commands mode, open=%v mode=%q", tc.trigger, sh.PaletteOpen, sh.PaletteMode)
		}
		if err := tt.Click(tc.trigger); err != nil {
			t.Fatalf("click %s: %v", tc.trigger, err)
		}
		tt.Frame()
		if !sh.PaletteOpen || sh.PaletteMode != tc.wantMode {
			t.Fatalf("expected %s sub-view open, open=%v mode=%q", tc.wantMode, sh.PaletteOpen, sh.PaletteMode)
		}

		// Simulate losing focus from the search input by clicking non-input header text inside panel.
		if b, ok := tt.Find(tc.blurText); ok {
			tt.ClickAt(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
			tt.Frame()
		}

		// 1st Esc MUST return to commands main list instead of closing the whole palette.
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		if !sh.PaletteOpen || sh.PaletteMode != "commands" {
			t.Fatalf("Esc in %s sub-view (unfocused) closed or failed to return to commands: open=%v mode=%q", tc.wantMode, sh.PaletteOpen, sh.PaletteMode)
		}
	}

	// 2nd Esc from main commands list closes the entire palette cleanly.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if sh.PaletteOpen {
		t.Fatalf("expected Esc in main commands list to close palette, got open=true mode=%q", sh.PaletteMode)
	}
}
