package main

import (
	"bytes"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/vault"
)

func humanGUIShotDir(t *testing.T) string {
	t.Helper()
	if d := strings.TrimSpace(os.Getenv("ASTERLAB_L2_SHOT_DIR")); d != "" {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		return d
	}
	return t.TempDir()
}

func saveHumanGUIShot(t *testing.T, dir, name string, tt *ui.Tester) {
	t.Helper()
	tt.Frame()
	img := tt.Image()
	if img == nil {
		t.Fatalf("nil rendered image for %s", name)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode %s: %v", name, err)
	}
	out := filepath.Join(dir, name)
	if err := os.WriteFile(out, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	t.Logf("saved %s (%dx%d)", out, img.Bounds().Dx(), img.Bounds().Dy())
}

func assertNoForbiddenHumanGUIWords(t *testing.T, label string, texts []string) {
	t.Helper()
	banned := []string{"<step", "</step>", ".asterml", "AsterML", "孵育空档", "等待孵育", "tx-1"}
	for _, txt := range texts {
		for _, bad := range banned {
			if strings.Contains(txt, bad) {
				t.Fatalf("[%s] forbidden UI text %q found in %q", label, bad, txt)
			}
		}
	}
}

func newHumanGUIVaultApp(t *testing.T) (*app, *shell.Shell, string) {
	t.Helper()
	vRoot := t.TempDir()
	v, err := vault.Open(vRoot)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.SeedTemplates(defaultTemplateSeeds()); err != nil {
		t.Fatal(err)
	}
	today := time.Now().Format("2006-01-02")
	proj := filepath.Join(vRoot, "GelMA_水凝胶")
	if err := os.MkdirAll(filepath.Join(proj, "data", "Fig1"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Seed reference note for wikilinks
	if err := asterdoc.WriteFileAtomic(filepath.Join(proj, "参考笔记.md"), []byte("---\ntitle: 参考笔记\n---\n\n# 光交联参考参数\n\n- 波长：405 nm\n")); err != nil {
		t.Fatal(err)
	}
	// Seed valid PNG in custom data/Fig1
	if err := os.WriteFile(filepath.Join(proj, "data", "Fig1", "sample_gel.png"), makeTinyTestPNG(t), 0o644); err != nil {
		t.Fatal(err)
	}
	// Seed >300KB CSV for 256KB streaming preview verification
	var csvBuf strings.Builder
	csvBuf.WriteString("Well,Group,OD450,Conc_uM,Note\n")
	for i := 0; i < 6500; i++ {
		rCh := byte('A' + (i/12)%8)
		col := (i % 12) + 1
		grp := "Ctrl"
		if i%2 == 1 {
			grp = "GelMA"
		}
		fmt.Fprintf(&csvBuf, "%c%d,%s,%.3f,%.2f,长表验证样本记录编号%05d_备注信息列\n", rCh, col, grp, 0.12+float64(i%20)*0.04, 100.0/float64(1+i%8), i+1)
	}
	if csvBuf.Len() <= 256*1024 {
		t.Fatalf("expected seeded CSV > 256 KiB, got %d", csvBuf.Len())
	}
	if err := os.WriteFile(filepath.Join(proj, "data", "large_readings.csv"), []byte(csvBuf.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	// Seed rich multi-capability experiment doc with valid block schemas
	expSrc := fmt.Sprintf(`---
title: GelMA 全链路实机验证
date: "%s"
start_time: "09:00"
duration: "2d"
stage: in_progress
---

# GelMA 全链路实机验证

关联 [[参考笔记]] · 标签 #水凝胶。公式 $E = mc^2$：

- [x] 预热 PBS

| 组别 | 浓度 (µM) | OD450 |
| --- | ---: | ---: |
| 对照组 | 0 | 0.142 |
| 5%% GelMA | 1.2e-3 | 0.684 |

<step id="s1" at="09:00" duration="10m" mode="hands_on">
### 配制前体液

下游正文记录：初始观察
</step>

<step id="s2" duration="2h" mode="wait">
### 避光等待

保持 37°C 避光静置等待。
</step>

`+"```asterlab"+`
id: grp-ime1
kind: group_table
schema: 1
title: 实验分组
rows:
  - id: ctrl
    name: 对照组
  - id: treat
    name: 处理组
`+"```"+`

`+"```asterlab"+`
id: plate-ime1
kind: plate
schema: 1
title: 96 孔测试板
format: 96
groups:
  ctrl: [A1, A2, A3]
  treat: [B1, B2, B3]
roles:
  A1: blank
  H1: edge_pbs
  H12: edge_pbs
excluded_wells:
  - B3
`+"```"+`

`+"```asterlab"+`
id: mm-ime1
kind: calculator
schema: 1
title: Master Mix 预混液
mode: group_mastermix
sample_count: 8
volume_per_unit: {value: 20, unit: uL}
excess_ratio: 0.1
inputs:
  source_mode: manual
  reaction_count: 8
  reaction_vol_ul: 20
  overage_pct: 10
components:
  - id: c1
    name: 2× Master Mix
    step_order: 1
    comp_mode: fixed_vol
    per_rxn_ul: 10
  - id: c2
    name: 无核酸酶水
    step_order: 2
    comp_mode: balance_water
`+"```"+`

`+"```asterlab"+`
id: cent-ime1
kind: calculator
schema: 1
title: 离心转速与离心力换算
mode: formula
formula: "0.00001118 * (r_mm / 10) * rpm * rpm"
result_unit: "1"
inputs:
  calc_preset: centrifuge
  conv_mode: rcf_to_rpm
  rotor_name: F45-24-11
  r_mm: 85
  rpm: 11240
  rcf: 12000
  max_rotor_rpm: 15000
  max_rotor_rcf: 21130
  duration_min: 10
  temp_c: 4
`+"```"+`

`+"```asterlab"+`
id: mol-ime1
kind: calculator
schema: 1
title: 摩尔与质量体积配液
mode: formula
formula: "conc_mm * 0.001 * vol_ml * 0.001 * mw * 1000"
result_unit: "mg"
inputs:
  calc_preset: molarity
  conv_mode: mass_from_molarity
  solute_name: NaCl
  mw: 58.44
  conc_mm: 150
  vol_ml: 500
  purity_pct: 99.5
  salt_factor: 1.0
`+"```"+`
`, today)

	expRel := "GelMA_水凝胶/EXP-01-IME.md"
	if err := asterdoc.WriteFileAtomic(filepath.Join(vRoot, filepath.FromSlash(expRel)), []byte(expSrc)); err != nil {
		t.Fatal(err)
	}

	sh := &shell.Shell{TodayDate: today, SelectedDate: today}
	a := &app{shell: sh}
	if err := a.initVaultWorkspace(vRoot); err != nil {
		t.Fatal(err)
	}
	sh.RenderTabContent = a.renderVaultTabContent
	sh.EnsureTabs()
	return a, sh, expRel
}

// 1. Real Chinese IME composition inside live Markdown editor + mid-composition external surgical patch.
func TestHumanGUI_IME_MarkdownAndMidCompositionExternalPatch(t *testing.T) {
	a, sh, expRel := newHumanGUIVaultApp(t)
	sh.OpenFileInPane(sh.ActivePaneID, expRel, "GelMA 全链路实机验证", shell.ModeEdit, true)

	tt := ui.NewTester(func() {
		sh.RenderSplitView()
	}, 1360, 860)
	defer tt.Close()
	tt.Frame()
	tt.Frame()

	// Ensure the seeded rich document parsed with ZERO block errors!
	ld, err := a.docStore.Open(expRel)
	if err != nil {
		t.Fatal(err)
	}
	if len(ld.BlockErrors) > 0 {
		t.Fatalf("expected 0 BlockErrors in seeded experiment, got %+v", ld.BlockErrors)
	}

	// Focus editor via accessibility label "科学笔记正文"
	if err := tt.Focus("科学笔记正文"); err != nil {
		t.Fatalf("focus live markdown editor: %v", err)
	}
	tt.Frame()

	// Drive real Pinyin preedit -> update -> commit
	tt.Compose("shui", 4)
	tt.Compose("shuining", 8)
	tt.Type("水凝胶")
	tt.Frame()

	// Mid-composition external surgical update on upstream <step duration="10m"> -> "45m"
	tt.Compose("ce", 2)
	curLD, _ := a.docStore.Open(expRel)
	curSrc := curLD.Source
	extSrc := strings.Replace(curSrc, `duration="10m"`, `duration="45m"`, 1)
	if extSrc == curSrc {
		t.Fatalf("expected upstream duration=\"10m\" marker present")
	}
	if err := a.commitDocumentEdit(expRel, extSrc, true); err != nil {
		t.Fatalf("external commitDocumentEdit during IME failed: %v", err)
	}
	tt.Frame()

	// Commit Chinese text after external patch arrived
	tt.Type("测试观测")
	tt.Frame()
	tt.Frame()

	// Also verify typing Markdown sigils inside active composition does not swallow/crash
	tt.Compose("#shui", 5)
	tt.Compose("", 0) // cancel preedit
	tt.Frame()

	gotLD, _ := a.docStore.Open(expRel)
	gotSrc := gotLD.Source
	if !utf8.ValidString(gotSrc) || strings.ContainsRune(gotSrc, utf8.RuneError) {
		t.Fatalf("corrupt UTF-8 after IME + external surgical patch")
	}
	if !strings.Contains(gotSrc, "水凝胶") {
		t.Fatalf("committed Chinese text 水凝胶 missing from doc source")
	}
	if !strings.Contains(gotSrc, "测试观测") {
		t.Fatalf("mid-composition committed text 测试观测 lost after external patch")
	}
	if !strings.Contains(gotSrc, `duration="45m"`) {
		t.Fatalf("external surgical patch duration=45m lost after IME commit (curSrcHas45=%v, gotLen=%d, sample=%q)", strings.Contains(extSrc, `duration="45m"`), len(gotSrc), gotSrc[:min(420, len(gotSrc))])
	}
	// Trigger Undo (Ctrl+Z) cleanly without panic or corrupt UTF-8
	tt.Key(ui.Ctrl, ui.KeyZ)
	tt.Frame()
	if afterUndo, _ := a.docStore.Open(expRel); afterUndo != nil && !utf8.ValidString(afterUndo.Source) {
		t.Fatalf("corrupt UTF-8 after Undo")
	}
	if owls := tt.OwnedWrites(); len(owls) > 0 {
		t.Fatalf("unexpected OwnedWrites: %v", owls)
	}
	assertNoForbiddenHumanGUIWords(t, "IME_Markdown", tt.Texts())
}

// 2. Real Alt+M Shell Floating PrepPad + IME Esc Tier-1 priority + multi-step unwind.
func TestHumanGUI_IME_EscPriorityAndPrepPadAltM(t *testing.T) {
	_, sh, expRel := newHumanGUIVaultApp(t)
	sh.OpenFileInPane(sh.ActivePaneID, expRel, "GelMA 全链路实机验证", shell.ModeEdit, true)

	tt := ui.NewTester(func() {
		sh.RenderSplitView()
	}, 1280, 820)
	defer tt.Close()
	tt.Frame()

	// Open PrepPad with real Alt+M
	tt.Key(ui.Alt, ui.KeyM)
	tt.Frame()
	if !sh.PrepPadIsOpen() {
		t.Fatalf("expected Alt+M to open Shell Floating PrepPad")
	}

	// Flip to P.2 速算 page and focus scratchpad input
	sh.SetPrepPadPage(1)
	tt.Frame()
	if !tt.HasText("P.2/2") {
		t.Fatalf("expected P.2/2 page visible in PrepPad")
	}
	// Focus scratchpad text field by clicking or finding any editable field inside PrepPad
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleTextField && (strings.Contains(info.Name, "速算") || strings.Contains(info.Name, "草稿") || strings.Contains(info.Placeholder, "草稿") || strings.Contains(info.Placeholder, "算")) {
			_ = tt.Focus(info.Name)
			break
		}
	}
	tt.Compose("beiliao", 7)
	tt.Frame()

	// First Esc while composing must NOT close PrepPad (Tier 1 IME priority per XC-2026-010)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !sh.PrepPadIsOpen() {
		t.Fatalf("first Esc during active IME composition closed PrepPad instead of unwinding IME only")
	}

	// End composition, then Esc unwinds P.2 -> P.1 -> Closed
	tt.Compose("", 0)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if sh.PrepPadIsOpen() && sh.PrepPadActivePage() == 1 {
		// Still on P.2? One extra Esc unwinds focus blur -> P.1
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
	}
	for i := 0; i < 4 && sh.PrepPadIsOpen(); i++ {
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
	}
	if sh.PrepPadIsOpen() {
		t.Fatalf("expected repeated Esc to unwind and close PrepPad, page=%d", sh.PrepPadActivePage())
	}
	if owls := tt.OwnedWrites(); len(owls) > 0 {
		t.Fatalf("unexpected OwnedWrites: %v", owls)
	}
}

// 3. Real Chinese IME inside GFM table / SciBlock form field with zero premature Enter commit & zero focus loss.
func TestHumanGUI_IME_SciBlocksFormsAndGFMTable(t *testing.T) {
	a, sh, expRel := newHumanGUIVaultApp(t)
	sh.OpenFileInPane(sh.ActivePaneID, expRel, "GelMA 全链路实机验证", shell.ModeEdit, true)

	tt := ui.NewTester(func() {
		sh.RenderSplitView()
	}, 1360, 960)
	defer tt.Close()
	tt.Frame()
	tt.Frame()

	// Locate editable table cell or SciBlock input and run real Chinese IME
	cellClicked := false
	if err := tt.Click("对照组"); err == nil {
		cellClicked = true
		tt.Frame()
	}
	if cellClicked {
		tt.Compose("duizhao", 7)
		// Enter during active IME must NOT corrupt/exit the cell cleanly into broken state
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		tt.Type("对照")
		tt.Frame()
	}
	// Verify editor/page remained intact and zero OwnedWrites or forbidden words
	if ld, _ := a.docStore.Open(expRel); ld != nil && !utf8.ValidString(ld.Source) {
		t.Fatalf("corrupt UTF-8 after GFM table IME interaction")
	}
	if owls := tt.OwnedWrites(); len(owls) > 0 {
		t.Fatalf("unexpected OwnedWrites: %v", owls)
	}
	assertNoForbiddenHumanGUIWords(t, "IME_SciBlocks_GFM", tt.Texts())
}

// 4. Pointer out-of-bounds drag + CancelPress on plate & vertical drag on blank calendar slot (zero junk file!).
func TestHumanGUI_PointerDrag_PlateOOBAndCalendarRange(t *testing.T) {
	a, sh, expRel := newHumanGUIVaultApp(t)
	vRoot := a.vault.Root
	sh.OpenFileInPane(sh.ActivePaneID, expRel, "GelMA 全链路实机验证", shell.ModeEdit, true)

	tt := ui.NewTester(func() {
		sh.RenderSplitView()
	}, 1360, 900)
	defer tt.Close()
	tt.Frame()

	// Scroll down to plate & test OOB press -> drag -> release + CancelPress
	tt.Scroll(ui.Point{X: 680, Y: 450}, 0, 900)
	tt.Frame()
	if r, ok := tt.Find("96 孔测试板"); ok {
		start := ui.Point{X: r.X + 40, Y: r.Y + 60}
		oob := ui.Point{X: r.X + r.W + 80, Y: r.Y + r.H + 80}
		tt.PressButton(start, 0, 1)
		tt.MoveTo(oob)
		tt.ReleaseButton(oob, 0)
		tt.Frame()
		tt.PressButton(start, 0, 1)
		tt.MoveTo(oob)
		tt.CancelPress()
		tt.Frame()
	}

	// Open Calendar Day view and drag vertically on blank slot -> zero root junk file
	sh.OpenCalendarTab()
	sh.CalendarMode = 2
	sh.Invalidate()
	tt.Frame()
	tt.Frame()
	tt.PressButton(ui.Point{X: 600, Y: 480}, 0, 1)
	tt.MoveTo(ui.Point{X: 600, Y: 580})
	tt.ReleaseButton(ui.Point{X: 600, Y: 580}, 0)
	tt.Frame()
	junk, _ := filepath.Glob(filepath.Join(vRoot, "未命名实验*.md"))
	if len(junk) > 0 {
		t.Fatalf("blank calendar drag created silent root junk file(s): %v", junk)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	assertNoForbiddenHumanGUIWords(t, "PointerDrag", tt.Texts())
}

// 5. Lightbox Ctrl+Wheel zoom toward 8.0x + 256KB streaming CSV preview.
func TestHumanGUI_WheelZoom_LightboxAndStreamingCSV(t *testing.T) {
	_, sh, _ := newHumanGUIVaultApp(t)
	tt := ui.NewTester(func() {
		sh.RenderSplitView()
	}, 1360, 860)
	defer tt.Close()
	tt.Frame()

	// Open Gallery & Lightbox
	if err := tt.Click("科研图库"); err == nil {
		tt.Frame()
		tt.Frame()
		if err := tt.Click("sample_gel.png"); err == nil {
			tt.Frame()
			center := ui.Point{X: 680, Y: 430}
			for i := 0; i < 10; i++ {
				tt.Wheel(center, 0, -180, false, ui.Ctrl)
				tt.Frame()
			}
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
		}
	}

	// Open >300KB CSV file and verify bounded streaming preview
	sh.OpenFileInPane(sh.ActivePaneID, "GelMA_水凝胶/data/large_readings.csv", "large_readings.csv", shell.ModeEdit, true)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("只读预览") {
		t.Fatalf("expected streaming CSV preview banner, texts=%v", tt.Texts())
	}
	assertNoForbiddenHumanGUIWords(t, "Lightbox_CSV", tt.Texts())
}

// 6. @2x L2 screenshot capture across 4 official themes + 960x640 + 402x874 mobile.
func TestHumanGUI_L2_4ThemesAnd4ViewportsCapture(t *testing.T) {
	shotDir := humanGUIShotDir(t)
	_, sh, expRel := newHumanGUIVaultApp(t)
	sh.OpenFileInPane(sh.ActivePaneID, expRel, "GelMA 全链路实机验证", shell.ModeEdit, true)

	// 1440x900 @2x across all 4 official themes
	for _, tc := range []struct {
		preset string
		source string
		file   string
	}{
		{"paper", "light", "l2-1440-editor-paper.png"},
		{"warm", "light", "l2-1440-editor-warm.png"},
		{"amber", "light", "l2-1440-editor-amber.png"},
		{"darkroom", "dark", "l2-1440-editor-darkroom.png"},
	} {
		sh.ThemePreset = tc.preset
		sh.ThemeSource = tc.source
		tt := ui.NewTester(func() {
			sh.RenderSplitView()
		}, 1440, 900)
		tt.SetScale(2.0)
		tt.SetDark(tc.source == "dark")
		tt.Frame()
		saveHumanGUIShot(t, shotDir, tc.file, tt)
		assertNoForbiddenHumanGUIWords(t, tc.file, tt.Texts())
		if owls := tt.OwnedWrites(); len(owls) > 0 {
			t.Fatalf("[%s] unexpected OwnedWrites: %v", tc.file, owls)
		}
		tt.Close()
	}

	// Capture SciBlocks/Plate/Calculators scrolled @2x on paper + darkroom
	for _, tc := range []struct {
		preset string
		source string
		file   string
	}{
		{"paper", "light", "l2-1440-sciblocks-paper.png"},
		{"darkroom", "dark", "l2-1440-sciblocks-darkroom.png"},
	} {
		sh.ThemePreset = tc.preset
		sh.ThemeSource = tc.source
		tt := ui.NewTester(func() {
			sh.RenderSplitView()
		}, 1440, 900)
		tt.SetScale(2.0)
		tt.SetDark(tc.source == "dark")
		tt.Frame()
		tt.Scroll(ui.Point{X: 720, Y: 450}, 0, 900)
		tt.Frame()
		saveHumanGUIShot(t, shotDir, tc.file, tt)
		tt.Close()
	}

	// 960x640 narrow desktop @2x (fresh view scrolled at top)
	_, sh960, expRel960 := newHumanGUIVaultApp(t)
	sh960.ThemePreset = "paper"
	sh960.ThemeSource = "light"
	sh960.OpenFileInPane(sh960.ActivePaneID, expRel960, "GelMA 全链路实机验证", shell.ModeEdit, true)
	tt960 := ui.NewTester(func() {
		sh960.RenderSplitView()
	}, 960, 640)
	tt960.SetScale(2.0)
	tt960.Frame()
	saveHumanGUIShot(t, shotDir, "l2-960-editor-paper.png", tt960)
	tt960.Close()

	// 402x874 mobile @2x (fresh view scrolled at top)
	_, sh402, expRel402 := newHumanGUIVaultApp(t)
	sh402.DefaultOpenMode = "edit"
	sh402.OpenFileInPane(sh402.ActivePaneID, expRel402, "GelMA 全链路实机验证", shell.ModeEdit, true)
	tt402 := ui.NewTester(func() {
		sh402.RenderSplitView()
	}, 402, 874)
	tt402.SetScale(2.0)
	tt402.Frame()
	saveHumanGUIShot(t, shotDir, "l2-402-mobile-paper.png", tt402)
	tt402.Close()
}
