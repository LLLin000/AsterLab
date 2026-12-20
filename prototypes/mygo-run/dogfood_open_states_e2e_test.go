package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/asterviz/ir"
	vizreg "github.com/LLLin000/AsterCore/asterviz/registry"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/astercmd"
	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
)

func saveDogfoodShot(t *testing.T, dir, name string, tt *ui.Tester) {
	t.Helper()
	if strings.TrimSpace(dir) == "" {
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

// TestPhase4InteractiveOpenStatesDogfoodAudit drives the REAL app + Shell + LiveDocument
// through the core user journeys and captures OPEN/ACTIVE interactive state screenshots
// (brand-new blank paper, open role dropdown, step param_table + checklist, plate well selected,
// editable Inspector + component browser, prose Run console, and 402x874 mobile).
func TestPhase4InteractiveOpenStatesDogfoodAudit(t *testing.T) {
	shotDir := strings.TrimSpace(os.Getenv("ASTERLAB_PHASE4_SHOT_DIR"))
	vaultRoot := filepath.Join(t.TempDir(), "Phase4DogfoodVault")

	// Seed a legacy bloated `templates/空白实验.asterml` on disk to prove the guard ignores it!
	_ = os.MkdirAll(filepath.Join(vaultRoot, "templates"), 0o755)
	_ = os.WriteFile(filepath.Join(vaultRoot, "templates", "空白实验.asterml"), []byte(blankAsterDoc), 0o644)

	a, sh := newWiredFSMTestApp(t, vaultRoot)

	// 1. Create a brand-new blank experiment named "111" via the real New Experiment flow
	a.openNewExperimentDialog("", "2026-12-20")
	a.newExpTitle = "111"
	a.confirmCreateVaultExperiment()
	tab := sh.ActiveTab()
	if tab == nil || strings.TrimSpace(tab.FilePath) == "" {
		t.Fatalf("expected new blank experiment '111' opened")
	}
	ldBlank, err := a.docStore.Open(tab.FilePath)
	if err != nil {
		t.Fatalf("open blank doc: %v", err)
	}
	for _, forbidden := range []string{"AsterML v2", "请在此填写实验目的", "在左侧大纲选择步骤", "环境温度", "分组与器材已核对完毕", "experimental_unit: sample"} {
		if strings.Contains(ldBlank.Source, forbidden) {
			t.Fatalf("brand-new blank experiment leaked legacy boilerplate %q:\n%s", forbidden, ldBlank.Source)
		}
	}

	ttBlank := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 1280, 820, ui.TesterOptions{Dark: false})
	ttBlank.Frame()
	if ttBlank.HasText("新空白实验") || ttBlank.HasText("AsterML v2") || ttBlank.HasText("25 °C") {
		t.Fatalf("brand-new blank page rendered legacy boilerplate texts: %v", ttBlank.Texts())
	}
	saveDogfoodShot(t, shotDir, "01_brand_new_blank_111_1280x820.png", ttBlank)

	// 2. Build a realistic experiment with Group Table (3 groups), 96-well Plate, and Step (param_table + checklist)
	//    matching the exact scenario from the user's dogfood screenshot!
	richSrc := `---
asterml: "2.1"
id: exp-dogfood-rich
title: HUVEC 药效筛选实验
date: "2026-12-20"
stage: planned
---

` + "```asterlab" + `
kind: group_table
id: gt-main
schema: 1
title: 实验分组
rows:
  - id: g-control
    name: 对照组
    role: control
    condition: 空白培养基
    independent_n: 3
  - id: g-treatment
    name: 处理组
    role: treatment
    condition: VEGF 50 ng/mL
    independent_n: 3
  - id: g-group3
    name: 分组 3
    role: treatment
    condition: VEGF + 抑制剂 10 µM
    independent_n: 3
` + "```" + `

` + "```asterlab" + `
kind: plate
id: plate-main
schema: 1
title: 96 孔板
format: 96
topology: plate
groups:
  g-control: [A1, A2, A3]
  g-treatment: [B1, B2, B3]
roles:
  A1: negative_control
  A2: negative_control
  A3: negative_control
  B1: sample
  B2: sample
  B3: sample
` + "```" + `

` + "```asterlab" + `
kind: step
id: step-01-prepare
schema: 1
execution: executable
title: 01 准备材料与分组布置
order: 1
blocks:
  - kind: param_table
    id: blk-params
    schema: 1
    title: 关键设定参数
    rows:
      - key: temp
        label: 孵育温度
        value: 37
        unit: °C
      - key: co2
        label: CO2 浓度
        value: 5
        unit: "%"
  - kind: checklist
    id: blk-check
    schema: 1
    title: 执行前确认
    items:
      - id: chk-ready
        label: 分组与器材已核对完毕
        blocking: true
` + "```" + `
`
	if err := a.commitDocumentEdit(tab.FilePath, richSrc, false); err != nil {
		t.Fatalf("commit richSrc: %v", err)
	}

	ttRich := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 1280, 920, ui.TesterOptions{Dark: false})
	ttRich.Frame()

	// Click Group 3 role dropdown OPEN to visually verify opaque elevated popup & zero duplicate 阳性对照!
	if err := ttRich.Click("组别 3 角色"); err != nil {
		t.Fatalf("click group 3 role dropdown: %v", err)
	}
	ttRich.Frame()
	posCount := 0
	for _, txt := range ttRich.Texts() {
		if strings.TrimSpace(txt) == "阳性对照" {
			posCount++
		}
	}
	if posCount != 1 {
		t.Fatalf("expected exactly 1 '阳性对照' option in open role dropdown, got %d; texts=%v", posCount, ttRich.Texts())
	}
	if !ttRich.HasText("阴性对照") {
		t.Fatalf("expected '阴性对照' in open role dropdown")
	}
	saveDogfoodShot(t, shotDir, "02_group_role_dropdown_OPEN_1280x920.png", ttRich)

	// Close dropdown via selecting "阴性对照" (tests real option click!) and select well H8 on plate
	if err := ttRich.Click("阴性对照"); err != nil {
		t.Fatalf("click option '阴性对照': %v", err)
	}
	ttRich.Frame()
	if err := ttRich.Click("H8"); err != nil {
		// Fallback scroll slightly and click H8
		ttRich.Scroll(ui.Point{X: 600, Y: 500}, 0, -180)
		ttRich.Frame()
		_ = ttRich.Click("H8")
	}
	ttRich.Frame()
	if ttRich.HasText("关联图像 (0)") {
		t.Fatalf("plate with 0 attached images must NOT render empty '关联图像 (0)' strip")
	}
	saveDogfoodShot(t, shotDir, "03_plate_selected_clean_1280x920.png", ttRich)

	// Verify zero dashed bottom box in step card!
	if ttRich.HasText("+ 点击此处继续添加组件") {
		t.Fatalf("step card must NOT render permanent dashed '+ 点击此处继续添加组件' box")
	}
	viewKey := sh.ActivePaneID + "|" + tab.ID + "|" + tab.FilePath
	customDef, err := vizreg.DefaultRegistry().ForkFromL3("plate", "custom_dogfood_plate", "自定义 96 孔定量板", nil)
	if err != nil {
		t.Fatalf("ForkFromL3: %v", err)
	}
	customDef.PropsSchema = append(customDef.PropsSchema, ir.PropSpec{
		Name: "wavelength_nm", Label: "测定波长", Type: ir.PropNumber, Unit: "nm", Mutability: ir.MutabilityParamEditable,
	})
	customDef.ExposedProps = append(customDef.ExposedProps, "wavelength_nm")
	_ = a.vault.SaveCustomComponent(customDef) // v1
	_ = a.vault.SaveCustomComponent(customDef) // v2 so upgrade banner displays
	if persisted, pErr := a.vault.LoadCustomComponent("custom_dogfood_plate"); pErr == nil && persisted != nil {
		_ = vizreg.DefaultRegistry().RegisterCustom(persisted)
	}
	t.Cleanup(func() { _ = vizreg.DefaultRegistry().UnregisterCustom("custom_dogfood_plate") })

	ldNow, _ := a.docStore.Open(tab.FilePath)
	nextWithCustom, _ := asterdoc.SetModuleDirectiveInSource(ldNow.Source, "plate-main", "custom_def", "custom_dogfood_plate@1")
	_ = a.commitDocumentEdit(tab.FilePath, nextWithCustom, false)
	ldNow, _ = a.docStore.Open(tab.FilePath)
	a.openLiveModuleInspector(tab.FilePath, ldNow, a.liveViews[viewKey], "plate-main", "plate", false, func(next string) {
		_ = a.commitDocumentEdit(tab.FilePath, next, false)
	})
	sh.RightOpen = true
	sh.RightTab = shell.RightTabInspector
	ttInsp := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 1280, 920, ui.TesterOptions{Dark: false})
	ttInsp.Frame()
	if !ttInsp.HasText("组件检视") || !ttInsp.HasText("新版 v2 · 当前 v1") {
		t.Fatalf("expected live Inspector with v2 upgrade banner visible; texts=%v", ttInsp.Texts())
	}
	for _, txt := range ttInsp.Texts() {
		if strings.Contains(txt, "map[") {
			t.Fatalf("Inspector leaked raw Go map string %q", txt)
		}
	}
	if !ttInsp.HasText("孔位分组") {
		t.Fatalf("expected Chinese label '孔位分组' in Inspector; texts=%v", ttInsp.Texts())
	}
	saveDogfoodShot(t, shotDir, "04_inspector_editable_and_step_1280x920.png", ttInsp)

	// Close right drawer & render full tall frame to inspect step + param_table + checklist + bottom component browser
	sh.RightOpen = false
	ttStep := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 1280, 1280, ui.TesterOptions{Dark: false})
	ttStep.Frame()
	saveDogfoodShot(t, shotDir, "05_step_params_checklist_bottom_1280x1280.png", ttStep)

	// Verify Run Console on a plain-prose experiment (no dead-end!)
	a.createBlankExperiment("")
	proseTab := sh.ActiveTab()
	proseSrc := "---\nasterml: \"2.1\"\nid: exp-prose-run\ntitle: 细胞形态每日观察\nstage: planned\n---\n\n## 观察要点\n\n镜下检查细胞贴壁密度与培养基颜色。\n"
	_ = a.commitDocumentEdit(proseTab.FilePath, proseSrc, false)
	ldProse, _ := a.docStore.Open(proseTab.FilePath)
	a.startNewRunForDesign(proseTab.FilePath, ldProse.Source)
	proseTab.Mode = shell.ModeLab
	sh.RightOpen = false
	ttRun := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 1280, 820, ui.TesterOptions{Dark: false})
	ttRun.Frame()
	if ttRun.HasText("没有可追踪的计算或步骤操作") {
		t.Fatalf("plain-prose Run must NOT hit dead-end error banner")
	}
	if !ttRun.HasText("现场观察与执行记录") || !ttRun.HasText("镜下检查细胞贴壁密度与培养基颜色") {
		t.Fatalf("expected inline observation recorder + frozen protocol in plain-prose Run")
	}
	for _, txt := range ttRun.Texts() {
		if strings.Contains(txt, "asterml:") {
			t.Fatalf("plain-prose Run preview leaked raw YAML frontmatter %q", txt)
		}
	}
	saveDogfoodShot(t, shotDir, "06_prose_run_console_1280x820.png", ttRun)

	// Mobile 402x874 check on blank/rich document
	ttMob := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 402, 874, ui.TesterOptions{Dark: false})
	ttMob.Frame()
	saveDogfoodShot(t, shotDir, "07_mobile_prose_run_402x874.png", ttMob)

	// Also verify astercmd insert of custom component doesn't produce any error
	opPlan, ok := resolveRegistryInsertPlan("custom_dogfood_plate")
	if !ok {
		t.Fatalf("expected custom_dogfood_plate resolved")
	}
	res := astercmd.ExecuteBatch(ldProse.Source, astercmd.BatchRequest{
		Mode:        astercmd.ModeEdit,
		PlateFormat: 96,
		ExcessPct:   10,
		Operations:  []astercmd.Operation{opPlan.Op},
	})
	if !res.OK {
		t.Fatalf("custom_dogfood_plate insert failed: %+v", res.Error)
	}
}
