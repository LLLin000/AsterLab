package main

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/tools"
	"asterlab-mygo-prototype/modules/runs"
)

var ciForbiddenUITextSnippets = []string{
	"<step",
	"</step>",
	".asterml",
	"AsterML",
}

func dumpCIFailureEvidence(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := strings.TrimSpace(os.Getenv("ASTERLAB_CI_FAILURE_DIR"))
	if dir == "" || tt == nil {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Logf("ci failure dump mkdir %s: %v", dir, err)
		return
	}
	safe := strings.NewReplacer("/", "_", "\\", "_", " ", "_", ":", "_").Replace(name)
	pngPath := filepath.Join(dir, safe+".png")
	if f, err := os.Create(pngPath); err == nil {
		_ = png.Encode(f, tt.Image())
		_ = f.Close()
	}
	txtPath := filepath.Join(dir, safe+".texts.txt")
	_ = os.WriteFile(txtPath, []byte(strings.Join(tt.Texts(), "\n")+"\n"), 0o644)
	t.Logf("saved CI failure evidence: %s", pngPath)
}

// assertCICleanFrame checks runtime MyGo reactive invariants and AsterLab UI
// hygiene on every rendered frame. When run with MYGO_CHECK_DAMAGE=1, every
// tt.Frame() also verifies incremental repaint damage-rect parity automatically.
func assertCICleanFrame(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if ow := tt.OwnedWrites(); len(ow) > 0 {
		dumpCIFailureEvidence(t, tt, label+"_owned_writes")
		t.Fatalf("[%s] MyGo OwnedWrites detected during render (%d): %v", label, len(ow), ow)
	}
	if sw := tt.StoreWrites(); len(sw) > 0 {
		dumpCIFailureEvidence(t, tt, label+"_store_writes")
		t.Fatalf("[%s] MyGo StoreWrites detected during render (%d): %v", label, len(sw), sw)
	}
	if dm := tt.DisposedMemos(); len(dm) > 0 {
		dumpCIFailureEvidence(t, tt, label+"_disposed_memos")
		t.Fatalf("[%s] MyGo DisposedMemos detected (%d): %v", label, len(dm), dm)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		dumpCIFailureEvidence(t, tt, label+"_static_effects")
		t.Fatalf("[%s] MyGo StaticEffects detected (%d): %v", label, len(se), se)
	}
	for _, u := range tt.Untracked() {
		if strings.Contains(u, "Theme") {
			continue
		}
		dumpCIFailureEvidence(t, tt, label+"_untracked")
		t.Fatalf("[%s] MyGo non-Theme Untracked signal read detected: %s", label, u)
	}
	for _, txt := range tt.Texts() {
		for _, bad := range ciForbiddenUITextSnippets {
			if strings.Contains(txt, bad) {
				dumpCIFailureEvidence(t, tt, label+"_leak")
				t.Fatalf("[%s] forbidden UI text leak %q found in rendered text %q", label, bad, txt)
			}
		}
	}
}

func seedRealisticCIVault(t *testing.T, todayYMD string) (string, string, string) {
	t.Helper()
	vaultRoot := filepath.Join(t.TempDir(), "AsterLabCIVault")
	projDir := filepath.Join(vaultRoot, "GelMA_抗菌水凝胶")
	if err := os.MkdirAll(filepath.Join(projDir, "data"), 0o755); err != nil {
		t.Fatalf("mkdir proj: %v", err)
	}
	mainRel := "GelMA_抗菌水凝胶/EXP-01-GelMA抗菌与相容性.md"
	mainSrc := `---
title: GelMA 抗菌与细胞相容性测试
date: "` + todayYMD + `"
start_time: "09:00"
duration: "3d"
stage: in_progress
---

# GelMA 抗菌与细胞相容性测试

评估 405 nm 光交联 GelMA 水凝胶对 MRSA 生物膜的清除率与 L929 细胞相容性。

<step id="s1">
### 细胞准备与 5% BSA 封闭

取培养 48 h 后的细胞上清弃去，加 5% BSA 室温摇床封闭 30 min。
- [ ] PBST 摇洗 3×5 min
</step>

<step id="s2">
### 光交联与加药孵育

- [ ] 405 nm 蓝光交联 30 s
- [ ] 逐孔加药操作 15 min，随后 37°C 孵育 2 h
</step>

<step id="s3" day="1" at="10:00">
### 次日活死染色与成像

- [ ] Calcein-AM/PI 37°C 避光染色 20 min
</step>
`
	compRel := "GelMA_抗菌水凝胶/EXP-02-小鼠创面换药.md"
	compSrc := `---
title: 小鼠创面换药与称重
date: "` + todayYMD + `"
start_time: "10:15"
stage: planned
---

<step id="c1">
### 逐笼称重与换药

小鼠逐只称重、创面拍照并更换敷料，预计操作 30 min。
</step>
`
	if err := os.WriteFile(filepath.Join(vaultRoot, filepath.FromSlash(mainRel)), []byte(mainSrc), 0o644); err != nil {
		t.Fatalf("write main doc: %v", err)
	}
	if err := os.WriteFile(filepath.Join(vaultRoot, filepath.FromSlash(compRel)), []byte(compSrc), 0o644); err != nil {
		t.Fatalf("write companion doc: %v", err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "data", "od450_day3.csv"), []byte("group,od450\nControl,0.92\nGelMA-Ag,1.38\n"), 0o644); err != nil {
		t.Fatalf("write csv: %v", err)
	}
	return vaultRoot, mainRel, compRel
}

// TestCI_MultiViewportAndThemeInvariants exercises the real wired AsterLab shell
// across 4 real viewports (900x600@1x, 1440x900@1x, 1600x1000@2x 3.2K HiDPI,
// 402x874@2x mobile) × Light & Dark themes on every primary surface.
// Under MYGO_CHECK_DAMAGE=1 this simultaneously validates incremental damage repaint
// parity and runtime reactive invariants (OwnedWrites/StoreWrites/StaticEffects/Untracked).
func TestCI_MultiViewportAndThemeInvariants(t *testing.T) {
	todayYMD := time.Now().Format("2006-01-02")
	vaultRoot, mainRel, _ := seedRealisticCIVault(t, todayYMD)

	a, sh := newWiredFSMTestApp(t, vaultRoot)
	if a.tools != nil {
		a.tools.Pantry.Items = append(a.tools.Pantry.Items, runs.PantryItem{
			ID:        "PN-CI-01",
			Name:      "GelMA 冻干粉 (DS 60%)",
			LabelCode: "GELMA-60",
			Location:  "-20°C 冰箱 A 层",
			Status:    "opened",
		})
		a.tools.VivariumCages = append(a.tools.VivariumCages, tools.VivariumCage{
			ID:            "CAGE-CI-01",
			CageCode:      "M-01",
			Strain:        "BALB/c",
			FemaleCount:   5,
			FacilityGrade: "SPF",
			Room:          "A-203",
		})
	}

	type vpCase struct {
		name  string
		w, h  float32
		scale float32
		dark  bool
	}
	cases := []vpCase{
		{"compact_900x600_light", 900, 600, 1.0, false},
		{"desktop_1440x900_dark", 1440, 900, 1.0, true},
		{"hidpi3k_1600x1000_2x_light", 1600, 1000, 2.0, false},
		{"hidpi3k_1600x1000_2x_dark", 1600, 1000, 2.0, true},
		{"mobile_402x874_2x_light", 402, 874, 2.0, false},
		{"mobile_402x874_2x_dark", 402, 874, 2.0, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.dark {
				sh.ThemeSource = "dark"
				sh.ThemePreset = theme.PresetDarkroom
			} else {
				sh.ThemeSource = "light"
				sh.ThemePreset = theme.PresetPaper
			}
			sh.CloseSettings()
			sh.ClosePalette()
			sh.OpenHomeTab()
			sh.EnsureTabs()
			sh.SyncThemeLook()

			tt := ui.NewTesterWith(func() {
				c := ui.Current()
				if tc.dark {
					c.SetTheme(theme.DarkTheme())
				} else {
					c.SetTheme(theme.LightTheme())
				}
				sh.RenderSplitView()
			}, tc.w, tc.h, ui.TesterOptions{Dark: tc.dark})
			defer tt.Close()
			if tc.scale != 1.0 {
				tt.SetScale(tc.scale)
			}

			// 1. Home
			tt.Frame()
			assertCICleanFrame(t, tt, tc.name+"_home")

			// 2. Editor with frameless <step> + live right calendar
			a.openVaultFileInActivePane(mainRel, "GelMA 抗菌与细胞相容性测试")
			if tc.w >= 900 {
				sh.RightOpen = true
				sh.RightTab = shell.RightTabCalendar
				sh.RightCalendarMode = 0 // Day
			}
			tt.Frame()
			assertCICleanFrame(t, tt, tc.name+"_editor_livecal")
			if !tt.HasText("细胞准备与 5% BSA 封闭") {
				dumpCIFailureEvidence(t, tt, tc.name+"_editor_missing_step")
				t.Fatalf("[%s] expected step heading in editor, texts=%v", tc.name, tt.Texts())
			}

			// 3. Full Calendar (Month=0, Week=1, Day=2)
			sh.OpenCalendarTab()
			for _, mode := range []int{2, 1, 0} {
				sh.CalendarMode = mode
				sh.Invalidate()
				tt.Frame()
				assertCICleanFrame(t, tt, fmt.Sprintf("%s_cal_mode_%d", tc.name, mode))
			}

			// 4. Pantry & Vivarium
			sh.OpenPantryTab()
			sh.Invalidate()
			tt.Frame()
			assertCICleanFrame(t, tt, tc.name+"_pantry")
			if err := tt.Click("动物房"); err == nil {
				tt.Frame()
				assertCICleanFrame(t, tt, tc.name+"_vivarium")
			}

			// 5. Settings
			sh.OpenSettingsCategory("general")
			tt.Frame()
			assertCICleanFrame(t, tt, tc.name+"_settings_general")
			sh.OpenSettingsCategory("appearance")
			tt.Frame()
			assertCICleanFrame(t, tt, tc.name+"_settings_appearance")
			sh.CloseSettings()
			tt.Frame()
		})
	}
}

// TestCI_SingleFrameAntiFlickerAndTabBarNoScrollbar guards two real regressions
// reported by users on desktop displays:
//  1. Clicking any Settings category must render the new panel on Frame 1 without
//     flashing an unrelated category first.
//  2. Opening many tabs must never render a bottom horizontal scrollbar under the
//     tab bar.
func TestCI_SingleFrameAntiFlickerAndTabBarNoScrollbar(t *testing.T) {
	todayYMD := time.Now().Format("2006-01-02")
	vaultRoot, mainRel, _ := seedRealisticCIVault(t, todayYMD)
	a, sh := newWiredFSMTestApp(t, vaultRoot)

	// Create 10 extra notes so tab bar overflows at 1280px width.
	for i := 1; i <= 10; i++ {
		rel := fmt.Sprintf("GelMA_抗菌水凝胶/Tab-%02d-实验记录.md", i)
		src := fmt.Sprintf("# Tab %02d 实验记录\n\n正文内容 %d。\n", i, i)
		if err := os.WriteFile(filepath.Join(vaultRoot, filepath.FromSlash(rel)), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		a.openVaultFileInActivePane(rel, fmt.Sprintf("Tab %02d 实验记录", i))
	}
	a.openVaultFileInActivePane(mainRel, "GelMA 抗菌与细胞相容性测试")

	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 1280, 800, ui.TesterOptions{Dark: false})
	defer tt.Close()
	tt.Frame()
	assertCICleanFrame(t, tt, "tabbar_overflow_11tabs")

	// Tab strip must remain single-row without adding a horizontal scrollbar below it.
	if rTab, ok := tt.Find("GelMA 抗菌与细胞相容性测试"); ok {
		if rTab.Y+rTab.H > 64 {
			dumpCIFailureEvidence(t, tt, "tabbar_too_tall")
			t.Fatalf("tab strip unexpectedly pushed down (bottom=%.1f > 64)", rTab.Y+rTab.H)
		}
	}

	// Single-frame Settings category switching via REAL clicks (ZERO Advance calls allowed between click & assert).
	sh.OpenSettingsCategory("vault")
	tt.Frame()
	assertCICleanFrame(t, tt, "settings_frame1_vault")

	type catCheck struct {
		clickLabel string
		mustSee    string
		mustHide   string
	}
	checks := []catCheck{
		{"外观", "配色方案", "导出整库"},
		{"编辑器", "默认打开视图", "配色方案"},
		{"AsterNous AI", "AI", "配色方案"},
		{"多端同步", "同步", "配色方案"},
		{"快捷键", "快捷键", "配色方案"},
		{"文件与库", "当前库路径", "配色方案"},
	}
	for _, ck := range checks {
		if err := tt.Click(ck.clickLabel); err != nil {
			dumpCIFailureEvidence(t, tt, "settings_click_missing_"+ck.clickLabel)
			t.Fatalf("failed to click Settings category %q: %v", ck.clickLabel, err)
		}
		tt.Frame()
		assertCICleanFrame(t, tt, "settings_frame1_"+ck.clickLabel)
		if !tt.HasText(ck.mustSee) {
			dumpCIFailureEvidence(t, tt, "settings_flicker_"+ck.clickLabel)
			t.Fatalf("Settings category %q did not render %q on Frame 1; texts=%v", ck.clickLabel, ck.mustSee, tt.Texts())
		}
		if ck.mustHide != "" && tt.HasText(ck.mustHide) {
			dumpCIFailureEvidence(t, tt, "settings_stale_flash_"+ck.clickLabel)
			t.Fatalf("Settings category %q flashed stale text %q on Frame 1", ck.clickLabel, ck.mustHide)
		}
	}
	sh.CloseSettings()
	tt.Frame()
}

// TestCI_MultiTimezoneScheduleDeterminism verifies that scheduled frontmatter
// dates (`date: "2026-12-28"`, `start_time: "09:00"`, `<step day="1">`) and
// step-time-kb duration inference produce identical calendar day-keys regardless
// of host timezone (UTC, Asia/Shanghai, America/Los_Angeles).
func TestCI_MultiTimezoneScheduleDeterminism(t *testing.T) {
	src := `---
title: 跨时区日程确定性验证
date: "2026-12-28"
start_time: "09:00"
stage: planned
---

<step id="s1">
### 封闭与洗板
加入 5% BSA 室温封闭 30 min，PBST 洗板 3×5 min。
</step>

<step id="s2" day="1" at="10:30">
### 次日加药孵育
37°C 孵育 2 h 后测 OD450。
</step>
`
	zones := []string{"UTC", "Asia/Shanghai", "America/Los_Angeles"}
	type sig struct {
		startYMD string
		step1Day string
		step2Day string
		s1Min    int
		s2Min    int
	}
	var baseline *sig

	origLocal := time.Local
	defer func() { time.Local = origLocal }()

	for _, zn := range zones {
		loc, err := time.LoadLocation(zn)
		if err != nil {
			t.Fatalf("LoadLocation(%s): %v", zn, err)
		}
		time.Local = loc

		doc, err := coreasterdoc.Parse(src)
		if err != nil {
			t.Fatalf("[%s] Parse failed: %v", zn, err)
		}
		anchor := time.Date(2026, 12, 28, 8, 0, 0, 0, loc)
		proj := coreasterdoc.ProjectSchedule(doc, nil, anchor)
		if len(proj.Steps) < 2 {
			t.Fatalf("[%s] expected >= 2 projected steps, got %+v", zn, proj)
		}
		got := sig{
			startYMD: proj.ScheduledDate,
			step1Day: proj.Steps[0].DateYMD,
			step2Day: proj.Steps[1].DateYMD,
			s1Min:    proj.Steps[0].DurationMin,
			s2Min:    proj.Steps[1].DurationMin,
		}
		if got.startYMD != "2026-12-28" || got.step1Day != "2026-12-28" || got.step2Day != "2026-12-29" {
			t.Fatalf("[%s] unexpected resolved dates: %+v", zn, got)
		}
		if got.s1Min < 30 || got.s2Min < 120 {
			t.Fatalf("[%s] step-time-kb inference under-predicted durations: %+v", zn, got)
		}
		if baseline == nil {
			cp := got
			baseline = &cp
		} else if *baseline != got {
			t.Fatalf("timezone drift between UTC and %s: baseline=%+v got=%+v", zn, *baseline, got)
		}
	}
}

// TestCI_RestartPersistenceAndCorruptFileResilience verifies real element-tree
// editing -> disk save -> full process restart into a fresh app instance ->
// exact reload, plus zero panic when opening malformed/truncated Vault files.
func TestCI_RestartPersistenceAndCorruptFileResilience(t *testing.T) {
	todayYMD := time.Now().Format("2006-01-02")
	vaultRoot := filepath.Join(t.TempDir(), "RestartResilienceVault")

	// Session 1: Create new experiment, type /step + prose timing through real element tree, save to disk.
	a1, sh1 := newWiredFSMTestApp(t, vaultRoot)
	a1.openNewExperimentDialog("", todayYMD)
	a1.newExpTitle = "重启持久化实测"
	a1.confirmCreateVaultExperiment()
	tab1 := sh1.ActiveTab()
	if tab1 == nil || tab1.FilePath == "" {
		t.Fatalf("session 1: expected created experiment tab")
	}
	savedRel := tab1.FilePath

	tt1 := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh1.RenderSplitView()
	}, 1360, 860, ui.TesterOptions{Dark: false})
	tt1.Frame()

	proseRect, ok := tt1.Find("科学笔记正文")
	if !ok {
		dumpCIFailureEvidence(t, tt1, "restart_s1_no_editor")
		t.Fatalf("session 1: prose editor not found, texts=%v", tt1.Texts())
	}
	tt1.ClickAt(proseRect.Center())
	tt1.Frame()
	tt1.Type("/step")
	tt1.Frame()
	tt1.Key(0, ui.KeyEnter)
	tt1.Frame()
	tt1.Type("酶标孵育检测")
	tt1.Key(0, ui.KeyEnter)
	tt1.Type("- [ ] 加入 CCK-8 后 37°C 孵育 2 h")
	tt1.Frame()
	assertCICleanFrame(t, tt1, "restart_s1_after_edit")

	// Flush active draft cleanly before closing session 1.
	a1.flushStateOnQuit()
	tt1.Close()

	rawOnDisk, err := os.ReadFile(filepath.Join(vaultRoot, filepath.FromSlash(savedRel)))
	if err != nil {
		t.Fatalf("expected saved file on disk: %v", err)
	}
	if !strings.Contains(string(rawOnDisk), "酶标孵育检测") || !strings.Contains(string(rawOnDisk), "孵育 2 h") {
		t.Fatalf("disk file missing edited content:\n%s", string(rawOnDisk))
	}

	// Inject hostile / corrupt files into the same Vault before Session 2 boots.
	corruptCases := map[string]string{
		"corrupt_empty.md":               "",
		"corrupt_truncated_yaml.md":      "---\ntitle: [unterminated\ndate: 2026-12-28\n# no closing fence\n",
		"corrupt_unclosed_step.md":       "---\ntitle: 未闭合步骤\n---\n\n<step id=\"broken\">\n### 未闭合标题\n正文段落没有闭合标签\n",
		"corrupt_stray_close_step.md":    "# 孤立结束标签\n\n</step>\n\n普通正文继续。\n",
		".asterlab/pantry_corrupt.jsonl": "{\"id\":\"broken\"\nNOT_JSON\n",
	}
	for rel, body := range corruptCases {
		full := filepath.Join(vaultRoot, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Session 2: Boot a brand-new wired app on the SAME Vault directory.
	a2, sh2 := newWiredFSMTestApp(t, vaultRoot)
	a2.openVaultFileInActivePane(savedRel, "重启持久化实测")
	sh2.RightOpen = true
	sh2.RightTab = shell.RightTabCalendar
	sh2.RightCalendarMode = 0 // Day

	tt2 := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh2.RenderSplitView()
	}, 1360, 860, ui.TesterOptions{Dark: false})
	defer tt2.Close()
	tt2.Frame()
	assertCICleanFrame(t, tt2, "restart_s2_reloaded")

	if !tt2.HasText("酶标孵育检测") {
		dumpCIFailureEvidence(t, tt2, "restart_s2_missing_title")
		t.Fatalf("session 2: reloaded doc missing saved step title, texts=%v", tt2.Texts())
	}
	if !tt2.HasText("2h") && !tt2.HasText("2 h") {
		dumpCIFailureEvidence(t, tt2, "restart_s2_missing_duration")
		t.Fatalf("session 2: reloaded doc missing inferred 2h timing pill, texts=%v", tt2.Texts())
	}

	// Open every corrupt Markdown file in Session 2: must render cleanly with zero panic.
	for _, rel := range []string{
		"corrupt_empty.md",
		"corrupt_truncated_yaml.md",
		"corrupt_unclosed_step.md",
		"corrupt_stray_close_step.md",
	} {
		a2.openVaultFileInActivePane(rel, rel)
		tt2.Frame()
		if ow := tt2.OwnedWrites(); len(ow) > 0 {
			t.Fatalf("corrupt file %s triggered OwnedWrites: %v", rel, ow)
		}
	}
}
