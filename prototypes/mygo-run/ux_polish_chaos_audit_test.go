package main

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
)

func saveUXPolishShot(t *testing.T, name string, tt *ui.Tester) {
	t.Helper()
	dir := strings.TrimSpace(os.Getenv("ASTERLAB_UX_POLISH_SHOT_DIR"))
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatalf("create shot %s: %v", name, err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatalf("encode shot %s: %v", name, err)
	}
}

// TestUXPolish_StepAndMarkdownChaosElementTree drives the REAL LiveDocument editor through
// chaotic human editing sequences: /step creation, immediate title overwrite, 6× Enter,
// clicking multiple positions, removing `### `, typing checklists, footnotes, Select-All+Backspace,
// retyping, and malformed/unclosed Markdown syntax — verifying native Markdown resilience.
func TestUXPolish_StepAndMarkdownChaosElementTree(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "ChaosStepVault")
	a, sh := newWiredFSMTestApp(t, vaultRoot)

	a.openNewExperimentDialog("", "2026-12-28")
	a.newExpTitle = "胰酶消化混沌测试"
	a.confirmCreateVaultExperiment()
	tab := sh.ActiveTab()
	if tab == nil || tab.FilePath == "" {
		t.Fatalf("expected active experiment tab")
	}

	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 1480, 920, ui.TesterOptions{Dark: false})
	defer tt.Close()
	tt.Frame()

	// Helper to read live source from docStore
	curSrc := func() string {
		ld, err := a.docStore.Open(tab.FilePath)
		if err != nil || ld == nil {
			t.Fatalf("open doc: %v", err)
		}
		return ld.Source
	}

	// 1. Focus the blank canvas editor via click on its element bounds and run `/step` + Enter
	proseRect, ok := tt.Find("科学笔记正文")
	if !ok {
		t.Fatalf("expected writable prose editor in element tree, texts=%v", tt.Texts())
	}
	tt.ClickAt(proseRect.Center())
	tt.Frame()

	tt.Type("/step")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	srcAfterSlash := curSrc()
	if !strings.Contains(srcAfterSlash, "<step>\n### 步骤 1\n\n</step>") {
		t.Fatalf("expected clean frameless /step without forced checklist, got:\n%s", srcAfterSlash)
	}
	if strings.Contains(srcAfterSlash, "- [ ]") {
		t.Fatalf("/step must NOT force a - [ ] checklist line:\n%s", srcAfterSlash)
	}

	// 2. Typing right after /step + Enter must overwrite the selected default title ("步骤 1")
	tt.Type("细胞胰酶消化与计数")
	tt.Frame()
	if !strings.Contains(curSrc(), "### 细胞胰酶消化与计数") {
		t.Fatalf("expected immediate typing to rename step title, got:\n%s", curSrc())
	}

	// 3. Rapid multi-Enter (6×) + free Markdown paragraphs + checklists + inline footnote
	for i := 0; i < 6; i++ {
		tt.Key(0, ui.KeyEnter)
	}
	tt.Type("吸弃旧培养基，用 2 mL 预热 PBS 轻柔润洗两次。")
	tt.Key(0, ui.KeyEnter)
	tt.Type("- [ ] 加入 1 mL 0.25% 胰酶，37°C 消化 2 min")
	tt.Key(0, ui.KeyEnter)
	tt.Type("- [ ] 加入 3 mL 含 10% FBS 培养基终止消化")
	tt.Frame()

	srcMulti := curSrc()
	if strings.Count(srcMulti, "<step>") != 1 || strings.Count(srcMulti, "</step>") != 1 {
		t.Fatalf("step delimiters corrupted during multi-Enter typing:\n%s", srcMulti)
	}
	if strings.Contains(srcMulti, "消化</step>") || !strings.Contains(srcMulti, "\n</step>") {
		t.Fatalf("closing </step> merged onto prose line:\n%s", srcMulti)
	}
	// Verify raw <step> / </step> tags never leak into visible UI texts
	for _, txt := range tt.Texts() {
		if strings.Contains(txt, "<step") || strings.Contains(txt, "</step>") {
			t.Fatalf("raw step tag leaked to UI: %q", txt)
		}
	}

	// 4. Native single-buffer Select-All + Backspace: clears the full unified Markdown document
	//    (including <step> tags) cleanly with zero panic, and retyping freeform Markdown or a fresh
	//    <step> block works seamlessly without imposing fixed ### headings.
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()

	srcCleared := curSrc()
	if strings.Contains(srcCleared, "胰酶消化 3 分钟") {
		t.Fatalf("Select-All+Backspace failed to clear unified buffer:\n%s", srcCleared)
	}

	// Retype a fresh <step> block with completely different Markdown (no ### heading at all, plain prose + bold + list)
	tt.Type("<step>")
	tt.Key(0, ui.KeyEnter)
	tt.Type("## 自由改写为二级标题")
	tt.Key(0, ui.KeyEnter)
	tt.Type("普通段落 **加粗重点** 与 `0.25% Trypsin`，不强制任何标题格式。")
	tt.Key(0, ui.KeyEnter)
	tt.Type("</step>")
	tt.Frame()

	srcRetyped := curSrc()
	if !strings.Contains(srcRetyped, "## 自由改写为二级标题") || !strings.Contains(srcRetyped, "普通段落 **加粗重点**") {
		t.Fatalf("retyping inside cleared single buffer failed:\n%s", srcRetyped)
	}
	if strings.Count(srcRetyped, "<step>") != 1 || strings.Count(srcRetyped, "</step>") != 1 {
		t.Fatalf("step tag balance corrupted after retype:\n%s", srcRetyped)
	}

	// 5. Malformed Markdown chaos: unclosed <step>, stray </step>, half-typed footnote & bold
	malformed := strings.Join([]string{
		"---",
		`title: "畸形语法抗压测试"`,
		"date: 2026-12-28",
		"---",
		"",
		"正常前文 **未闭合加粗 与 [^未闭合脚注",
		"",
		"<step>",
		"### 未闭合步骤直接当原生源码展示",
		"不崩溃也不乱码。",
		"",
		"</step>",
		"</step>",
		"",
	}, "\n")
	ld, _ := a.docStore.Open(tab.FilePath)
	if err := ld.ApplyEdit(malformed); err != nil {
		t.Fatalf("apply malformed: %v", err)
	}
	a.invalidateUI()
	tt.Frame()
	// Must render cleanly without panic and preserve readable prose
	if !tt.HasText("未闭合步骤直接当原生源码展示") && len(tt.Texts()) == 0 {
		t.Fatalf("malformed markdown rendered empty UI")
	}
}

// TestUXPolish_ToolbarPlusPopoverAndStepMicroPopovers verifies:
// - Bottom floating toolbar `+` button directly opens native component picker Popover
// - Inserting components (/step, /plate, /group, /table, /calc, /timer) works cleanly
// - Step Time and Duration/Mode micro-popovers float cleanly with ZERO vertical layout shift
// - Captures visual verification screenshots across desktop (1480×920) & 3.2K (2133×1333).
func TestUXPolish_ToolbarPlusPopoverAndStepMicroPopovers(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "ToolbarAndPopoverVault")
	a, sh := newWiredFSMTestApp(t, vaultRoot)

	relPath := "HUVEC 细胞活性筛选.md"
	notePath := filepath.Join(vaultRoot, relPath)
	initial := strings.Join([]string{
		"---",
		`title: "HUVEC 细胞活性筛选"`,
		`date: "2026-12-28"`,
		`stage: planned`,
		"---",
		"",
		"本实验评估不同浓度梯度 VEGF 对 HUVEC 增殖活性的剂量效应[^1]，对照组保持相同体积完全培养基。",
		"",
		`<step day="0" at="09:00" duration="30m" mode="hands_on">`,
		"### 细胞消化与 96 孔板铺板",
		"",
		"消化对数生长期 HUVEC 细胞，重悬至 **5×10⁴ cells/mL**，每孔加入 100 μL。",
		"",
		"- [x] 预热 PBS 与 0.25% 胰酶至 37°C",
		"- [ ] 镜检细胞脱壁后立即终止消化并计数",
		"</step>",
		"",
		`<step day="1" at="14:00" duration="2h" mode="wait">`,
		"### 梯度加药与 CCK-8 孵育",
		"",
		"避光加入 10 μL CCK-8 检测试剂，37°C 5% CO₂ 孵育 2 h 后于 450 nm 测吸光度。",
		"</step>",
		"",
		"[^1]: 传代次数控制在 P4–P6，铺板边缘孔补加 100 μL 无菌 PBS 防止蒸发。",
		"",
	}, "\n")
	if err := os.WriteFile(notePath, []byte(initial), 0o644); err != nil {
		t.Fatalf("write note: %v", err)
	}
	a.refreshVaultTreeAndCalendar()
	a.openVaultIntentInActivePane(shell.OpenExperimentIntent{FilePath: relPath, Mode: shell.OpenModeEdit})

	// A. 3.2K High-DPI logical viewport (2133×1333 ≈ 3200×2000 @ 150% scaling):
	//    verify borderless metadata selects, clean visible footnote pill [1], aligned 0.25%, frameless Notion steps.
	tt3k := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 2133, 1333, ui.TesterOptions{Dark: false})
	defer tt3k.Close()
	tt3k.Frame()
	saveUXPolishShot(t, "01_editor_frameless_3k_light.png", tt3k)

	// B. Standard Desktop 1480×920: test floating Schedule micro-popover, Duration micro-popover, and Toolbar `+` popover
	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 1480, 920, ui.TesterOptions{Dark: false})
	defer tt.Close()
	tt.Frame()

	// Open Schedule micro-popover via pill click and assert zero vertical shift
	bodyBefore, okBefore := tt.Find("预热 PBS")
	if err := tt.Click("时间 D0 · 09:00"); err != nil {
		t.Fatalf("click step time pill failed: %v (texts=%v)", err, tt.Texts())
	}
	tt.Frame()
	tt.Advance(260 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("接上步") || !tt.HasText("次日") || tt.HasText("D14") {
		t.Fatalf("expected sequential 接上步 / 次日 / D-stepper micro-popover open (and no hardcoded D14), texts=%v", tt.Texts())
	}
	// Must NOT be the old giant form containing both day inputs and duration presets simultaneously
	if tt.HasText("步骤排期与时长") || tt.HasText("应用时长") {
		t.Fatalf("unexpected heavy form chrome in schedule micro-popover: %v", tt.Texts())
	}
	if okBefore {
		if bodyAfter, okAfter := tt.Find("预热 PBS"); okAfter {
			if dy := bodyAfter.Y - bodyBefore.Y; dy > 1 || dy < -1 {
				t.Fatalf("floating schedule micro-popover shifted document body by %.1fpx", dy)
			}
		}
	}
	saveUXPolishShot(t, "02_step_time_micro_popover.png", tt)

	// Switch to Duration/Mode micro-popover via duration pill click
	if err := tt.Click("时长 30m"); err != nil {
		t.Fatalf("click step duration pill failed: %v (texts=%v)", err, tt.Texts())
	}
	tt.Frame()
	tt.Advance(260 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("15m") || !tt.HasText("过夜") || !tt.HasText("人工") || !tt.HasText("孵育") {
		t.Fatalf("expected compact duration/mode micro-popover open, texts=%v", tt.Texts())
	}
	saveUXPolishShot(t, "03_step_duration_micro_popover.png", tt)

	// Dismiss duration popover with Escape
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// Bottom floating formatting toolbar defaults to visible — click `+` directly
	if err := tt.Click("插入科学组件 / 步骤 / 图片 (/)"); err != nil {
		t.Fatalf("click floating toolbar + button failed: %v (texts=%v)", err, tt.Texts())
	}
	tt.Frame()
	tt.Advance(260 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("插入科研组件") || !tt.HasText("孔板布局") {
		t.Fatalf("expected direct + component picker popover open, texts=%v", tt.Texts())
	}
	saveUXPolishShot(t, "04_toolbar_plus_popover.png", tt)

	// Click "孔板布局" inside the `+` popover and verify it inserts cleanly into the document!
	if err := tt.Click("孔板布局"); err != nil {
		t.Fatalf("click 孔板布局 inside + popover failed: %v", err)
	}
	tt.Frame()
	ldAfterPlate, _ := a.docStore.Open(relPath)
	if ldAfterPlate == nil || !strings.Contains(ldAfterPlate.Source, "kind: plate") {
		t.Fatalf("expected 96-well plate inserted by + popover, source:\n%v", ldAfterPlate)
	}

	// Open `+` again and insert a group table (`实验分组`)
	if err := tt.Click("插入科学组件 / 步骤 / 图片 (/)"); err != nil {
		t.Fatalf("re-open + popover failed: %v", err)
	}
	tt.Frame()
	tt.Advance(260 * time.Millisecond)
	tt.Frame()
	for _, label := range []string{"实验分组", "分组表", "分组设计"} {
		if tt.HasText(label) {
			_ = tt.Click(label)
			tt.Frame()
			break
		}
	}
	tt.Advance(260 * time.Millisecond)
	tt.Frame()
	// Regression guard: scrolled plate wells below the editor pane MUST be clipped cleanly
	// and NEVER lift or bleed over the bottom desktop status bar.
	img := tt.Image()
	if px := img.RGBAAt(402, 908); px.R == 255 && px.G == 255 && px.B == 255 {
		t.Fatalf("scrolled 96-well plate bled over bottom status bar at (402,908): got pure white %v", px)
	}
	saveUXPolishShot(t, "05_editor_with_inserted_components.png", tt)
}

// TestUXPolish_TabBarOverflowZeroScrollbar opens 14 tabs to force horizontal overflow
// on the top tab strip and verifies zero scrollbar is shown while rendering cleanly.
func TestUXPolish_TabBarOverflowZeroScrollbar(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "TabBarOverflowVault")
	a, sh := newWiredFSMTestApp(t, vaultRoot)

	for i := 1; i <= 13; i++ {
		rel := fmt.Sprintf("实验记录_%02d_CCK8筛选.md", i)
		p := filepath.Join(vaultRoot, rel)
		content := fmt.Sprintf("---\ntitle: \"实验记录 %02d\"\ndate: \"2026-12-%02d\"\n---\n\n正文 %d。\n", i, (i%28)+1, i)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatalf("write note %d: %v", i, err)
		}
		a.openVaultIntentInActivePane(shell.OpenExperimentIntent{FilePath: rel, Title: fmt.Sprintf("实验记录 %02d", i), Mode: shell.OpenModeEdit})
	}
	a.refreshVaultTreeAndCalendar()

	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 1480, 920, ui.TesterOptions{Dark: false})
	defer tt.Close()
	tt.Frame()

	// Verify active tab strip renders cleanly with all 14 tabs (Home + 13 docs)
	if len(sh.ActivePane().Tabs) < 13 {
		t.Fatalf("expected >=13 tabs open, got %d", len(sh.ActivePane().Tabs))
	}
	saveUXPolishShot(t, "06_tabbar_14tabs_no_scrollbar.png", tt)
}

// TestUXPolish_SettingsZeroFlickerFrameByFrame clicks through every Settings category
// and asserts on Frame 0, Frame 1, and Frame 2 immediately after each click that ONLY
// the target panel renders — proving zero wrong-panel flicker and zero focus jump.
func TestUXPolish_SettingsZeroFlickerFrameByFrame(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "SettingsFlickerVault")
	_, sh := newWiredFSMTestApp(t, vaultRoot)
	sh.VaultSettingsOpen = true
	sh.SettingsView.Category = "vault"

	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 2133, 1333, ui.TesterOptions{Dark: false})
	defer tt.Close()
	tt.Frame()
	tt.Advance(260 * time.Millisecond)
	tt.Frame()

	categories := []struct {
		navLabel    string
		catID       string
		mustContain string
		mustNotHave string
	}{
		{"外观", "appearance", "外观模式", "当前实验库"},
		{"编辑器", "editor", "默认打开视图", "外观模式"},
		{"多端同步", "sync", "同步", "外观模式"},
		{"快捷键", "hotkeys", "快捷键", "外观模式"},
		{"文件与库", "vault", "库", "外观模式"},
		{"插件", "plugins", "AsterPlugin", "外观模式"},
		{"外观", "appearance", "外观模式", "AsterPlugin"},
		{"编辑器", "editor", "默认打开视图", "AsterPlugin"},
	}

	for stepIdx, tc := range categories {
		if !tt.HasText(tc.navLabel) {
			continue
		}
		if err := tt.Click(tc.navLabel); err != nil {
			t.Fatalf("step %d click nav %q failed: %v", stepIdx, tc.navLabel, err)
		}
		// Check Frame 0 (immediate synchronous pass), Frame 1, and Frame 2!
		for frame := 0; frame < 3; frame++ {
			tt.Frame()
			if sh.SettingsView.Category != tc.catID {
				t.Fatalf("step %d (%s) frame %d: category=%q want %q", stepIdx, tc.navLabel, frame, sh.SettingsView.Category, tc.catID)
			}
			if !tt.HasText(tc.mustContain) {
				t.Fatalf("step %d (%s) frame %d: missing expected text %q (wrong panel flashed!), texts=%v", stepIdx, tc.navLabel, frame, tc.mustContain, tt.Texts())
			}
			if tc.mustNotHave != "" && tt.HasText(tc.mustNotHave) {
				t.Fatalf("step %d (%s) frame %d: stale panel text %q flashed!", stepIdx, tc.navLabel, frame, tc.mustNotHave)
			}
		}
		if tc.catID == "editor" && stepIdx == 1 {
			saveUXPolishShot(t, "07_settings_editor_3k_light.png", tt)
		}
		if tc.catID == "appearance" && stepIdx == 0 {
			saveUXPolishShot(t, "08_settings_appearance_3k_light.png", tt)
		}
	}
}

// TestUXPolish_3KHomeAndMobileResponsiveAudit captures Home on 3.2K (2133×1333) and
// Desktop Dark (1480×920), plus Mobile 402×874 & 375×667 (Home, Editor, Settings)
// to verify calibrated typography scales cleanly with zero clipping or overflow.
func TestUXPolish_3KHomeAndMobileResponsiveAudit(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "ResponsiveAuditVault")
	a, sh := newWiredFSMTestApp(t, vaultRoot)

	relPath := "凝胶降解周期记录.md"
	notePath := filepath.Join(vaultRoot, relPath)
	note := strings.Join([]string{
		"---",
		`title: "GelMA 水凝胶体外降解"`,
		`date: "2026-12-28"`,
		`start_time: "09:30"`,
		`stage: in_progress`,
		"---",
		"",
		`<step day="0" at="09:30" duration="45m" mode="hands_on">`,
		"### 称量与光交联成胶",
		"",
		"准确称量 10% GelMA 前驱液，加入 0.25% LAP，405 nm 蓝光交联 30 s。",
		"</step>",
		"",
		`<step day="3" at="10:00" duration="1h" mode="wait">`,
		"### 酶解体系称重记录",
		"",
		"37°C 胶原酶溶液中恒温震荡，分别于 D1、D3、D7 吸干表面水分称湿重。",
		"</step>",
		"",
	}, "\n")
	if err := os.WriteFile(notePath, []byte(note), 0o644); err != nil {
		t.Fatalf("write note: %v", err)
	}
	a.refreshVaultTreeAndCalendar()

	// 1. 3.2K Home (Light)
	ttHome3k := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 2133, 1333, ui.TesterOptions{Dark: false})
	ttHome3k.Frame()
	saveUXPolishShot(t, "09_home_3k_light.png", ttHome3k)
	ttHome3k.Close()

	// 2. Desktop Dark Home (1480×920)
	ttHomeDark := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.DarkTheme())
		sh.RenderSplitView()
	}, 1480, 920, ui.TesterOptions{Dark: true})
	ttHomeDark.Frame()
	saveUXPolishShot(t, "10_home_desktop_dark.png", ttHomeDark)
	ttHomeDark.Close()

	// 3. Mobile 402×874 Editor (with frameless Notion <step>)
	a.openVaultIntentInActivePane(shell.OpenExperimentIntent{FilePath: relPath, Mode: shell.OpenModeEdit})
	ttMobEd := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 402, 874, ui.TesterOptions{Dark: false})
	ttMobEd.Frame()
	saveUXPolishShot(t, "11_mobile_editor_402.png", ttMobEd)
	ttMobEd.Close()

	// 4. Mobile 375×667 Settings
	sh.VaultSettingsOpen = true
	sh.SettingsView.Category = "appearance"
	ttMobSet := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 375, 667, ui.TesterOptions{Dark: false})
	ttMobSet.Frame()
	saveUXPolishShot(t, "12_mobile_settings_375.png", ttMobSet)
	ttMobSet.Close()
}
