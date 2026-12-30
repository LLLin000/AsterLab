package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/theme"
	"github.com/egoist/mygo/ui"
	"gopkg.in/yaml.v3"
)

// TestWave6_BlankComponentInsertion_NoFakeDataE2E verifies all 10 Wave 6 components insert cleanly
// into a blank experiment via the Component Browser without fabricating experimental numbers.
func TestWave6_BlankComponentInsertion_NoFakeDataE2E(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "Wave6BlankVault")
	a, sh := newWiredFSMTestApp(t, vaultRoot)
	a.createBlankExperiment("")
	relPath := sh.ActiveTab().FilePath

	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 1360, 900, ui.TesterOptions{Dark: false})
	tt.Frame()

	scrollClick := func(target string) {
		t.Helper()
		isVis := func() bool {
			r, ok := tt.Find(target)
			return ok && r.W > 0 && r.Y >= 50 && r.Y+r.H <= 845
		}
		if !isVis() {
			pt := ui.Point{X: 680, Y: 450}
			for i := 0; i < 60 && !isVis(); i++ {
				tt.Scroll(pt, 0, -240)
				tt.Frame()
			}
			for i := 0; i < 60 && !isVis(); i++ {
				tt.Scroll(pt, 0, 240)
				tt.Frame()
			}
		}
		if err := tt.Click(target); err != nil {
			t.Fatalf("click %q: %v", target, err)
		}
		tt.Frame()
	}

	for _, btn := range []string{
		"插入 冻存盒与样本架 (9×9)",
		"插入 培养皿与 Transwell 小室",
		"插入 动物笼位与采样分配",
		"插入 分层区组随机与盲码",
		"插入 离心转速与 RCF 换算",
		"插入 摩尔与质量体积配液",
		"插入 试剂与耗材预算校验",
		"插入 多层结构截面规划",
		"插入 定量二维物理标尺画布",
		"插入 自由概念示意图",
	} {
		if tab := sh.ActiveTab(); tab != nil {
			if v := a.activeLiveViewForTab(*tab); v != nil {
				v.ComponentBrowserOpen = true
				sh.Invalidate()
				tt.Frame()
			} else {
				scrollClick("组件图库浏览")
			}
		} else {
			scrollClick("组件图库浏览")
		}
		scrollClick(btn)
	}

	ld, err := a.docStore.Open(relPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, needle := range []string{"cryo_box", "culture_dish", "animal_cage", "randomization_blinding", "calc_preset: centrifuge", "calc_preset: molarity", "reagent_budget", "multilayer_stack", "quantitative_canvas", "概念示意"} {
		if !strings.Contains(ld.Source, needle) {
			t.Fatalf("blank insertion missing Wave 6 block marker %q:\n%s", needle, ld.Source)
		}
	}
	if strings.Contains(ld.Source, "CRYO-01") || strings.Contains(ld.Source, "抑菌环 #1") {
		t.Fatalf("blank insertion leaked fixture sample data:\n%s", ld.Source)
	}
}

// TestWave6_LongtailWorkflow_LLMOffE2E validates the complete Wave 6 workflow end-to-end:
//   - Linked Design document (SC-02/03/06/10/15/16/17/29/31/33) rendered in Design UI
//   - Freeze Design -> ScientificRun (9 executable ops; SC-33 emits 0 Run ops)
//   - Negative completion gate before confirming internal steps
//   - Complete all 9 executable operations and capture 9 DISTINCT Run screenshots (SHA-256 unique + zero "0 孔")
//   - CompleteRun, reopen Vault, verify Review Planned/Resolved/Actual and dump Desktop + Mobile screenshots.
func TestWave6_LongtailWorkflow_LLMOffE2E(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "Wave6LongtailVault")
	a, sh := newWiredFSMTestApp(t, vaultRoot)
	a.createBlankExperiment("")
	relPath := sh.ActiveTab().FilePath

	blocks := asterdoc.ExampleWave6LongtailWorkflowBlocks("exp6")
	var sb strings.Builder
	sb.WriteString("---\ntitle: Wave 6 长尾实验与结构闭环\n---\n\n# 1. 长尾实验能力全链路\n\n")
	gt, _ := yaml.Marshal(map[string]any{
		"kind":   "group_table",
		"id":     "gt-exp6",
		"schema": 1,
		"rows": []any{
			map[string]any{"id": "Ctrl", "name": "Control", "role": "control", "independent_n": 2},
			map[string]any{"id": "Drug", "name": "Drug", "role": "treatment", "independent_n": 2},
		},
	})
	sb.WriteString("```asterlab\n")
	sb.Write(gt)
	sb.WriteString("```\n\n")
	for _, blk := range blocks {
		raw, err := yaml.Marshal(blk)
		if err != nil {
			t.Fatal(err)
		}
		sb.WriteString("```asterlab\n")
		sb.Write(raw)
		sb.WriteString("```\n\n")
	}
	ldInit, err := a.docStore.Open(relPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := ldInit.ApplyEdit(sb.String()); err != nil {
		t.Fatal(err)
	}
	a.openVaultFileInActivePane(relPath, "")

	shotDir := strings.TrimSpace(os.Getenv("ASTERLAB_W6_SHOTS_DIR"))
	dumpDir := strings.TrimSpace(os.Getenv("ASTERLAB_W6_DUMP_DIR"))
	saveShot := func(name string, tt *ui.Tester) {
		if shotDir == "" {
			return
		}
		if err := os.MkdirAll(shotDir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", shotDir, err)
		}
		f, err := os.Create(filepath.Join(shotDir, name))
		if err != nil {
			t.Fatalf("Create(%s): %v", name, err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatalf("png.Encode(%s): %v", name, err)
		}
	}

	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 1360, 900, ui.TesterOptions{Dark: false})
	tt.Frame()
	saveShot("w6_desktop_design_top_1360x900.png", tt)
	tt.Scroll(ui.Point{X: 680, Y: 450}, 0, -900)
	tt.Frame()
	saveShot("w6_desktop_design_mid_1360x900.png", tt)

	ld, err := a.docStore.Open(relPath)
	if err != nil {
		t.Fatal(err)
	}
	if dumpDir != "" {
		_ = os.MkdirAll(dumpDir, 0o755)
		_ = os.WriteFile(filepath.Join(dumpDir, "w6_longtail_design.md"), []byte(ld.Source), 0o644)
	}

	t0 := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	run, err := asterdoc.StartScientificRun(relPath, ld.Source, 1, t0)
	if err != nil {
		t.Fatalf("StartScientificRun: %v", err)
	}
	if len(run.Operations) != 9 {
		t.Fatalf("expected 9 Wave 6 Run operations (SC-33 schematic non-executable), got %d", len(run.Operations))
	}

	// Negative completion gate before internal confirmations
	if err := asterdoc.CompleteRun(run, t0.Add(time.Minute)); err == nil {
		t.Fatalf("expected CompleteRun failure when Wave 6 ops are pending")
	}

	// Satisfy all 9 Wave 6 operations properly
	if err := asterdoc.ConfirmRunWave6Slot(run, run.Operations[0].OperationID, "A1", t0.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := asterdoc.ConfirmRunWave6Slot(run, run.Operations[0].OperationID, "A2", t0.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := asterdoc.ConfirmRunWave6Slot(run, run.Operations[1].OperationID, "A1", t0.Add(4*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := asterdoc.ConfirmRunWave6Slot(run, run.Operations[1].OperationID, "A2", t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := asterdoc.ConfirmRunWave6Slot(run, run.Operations[2].OperationID, "A1", t0.Add(6*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := asterdoc.ConfirmRunWave6Slot(run, run.Operations[2].OperationID, "A2", t0.Add(7*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := asterdoc.ConfirmRunRandomizationAll(run, run.Operations[3].OperationID, t0.Add(8*time.Minute)); err != nil {
		t.Fatal(err)
	}
	for _, idx := range []int{4, 5, 6, 7, 8} {
		if err := asterdoc.ConfirmRunWave6ExecutionFlag(run, run.Operations[idx].OperationID, fmt.Sprintf("执行确认 #%d", idx), t0.Add(time.Duration(9+idx)*time.Minute)); err != nil {
			t.Fatalf("ConfirmRunWave6ExecutionFlag(%d): %v", idx, err)
		}
	}

	if err := a.vault.SaveRun(run); err != nil {
		t.Fatal(err)
	}

	// Reopen Vault + reload Run, then switch ALL 9 tabs via actual UI clicks and capture 9 DISTINCT screenshots
	a2, _ := newWiredFSMTestApp(t, vaultRoot)
	ld2, _ := a2.docStore.Open(relPath)
	runs := a2.loadRunsForDesign(relPath)
	if len(runs) != 1 {
		t.Fatalf("expected 1 saved running Run, got %d", len(runs))
	}
	loadedRun := runs[0]

	ttRun := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		a2.renderScientificRunConsole(relPath, ld2.Source, loadedRun, nil)
	}, 1360, 900, ui.TesterOptions{Dark: false})
	ttRun.Frame()

	pixelHashes := map[string]string{}
	runScreens := []struct {
		file      string
		tabNeedle string
		wantText  string
	}{
		{"w6_desktop_run_cryo_1360x900.png", "冻存", "已入库 ✓"},
		{"w6_desktop_run_dish_1360x900.png", "Transwell", "已确认 ✓"},
		{"w6_desktop_run_cage_1360x900.png", "动物房", "已采样 ✓"},
		{"w6_desktop_run_random_1360x900.png", "随机", "盲码"},
		{"w6_desktop_run_centrifuge_1360x900.png", "离心", "已确认离心完成 ✓"},
		{"w6_desktop_run_molarity_1360x900.png", "摩尔", "已确认摩尔配液 ✓"},
		{"w6_desktop_run_budget_1360x900.png", "预算", "DMEM"},
		{"w6_desktop_run_stack_1360x900.png", "多层", "GelMA"},
		{"w6_desktop_run_quant_1360x900.png", "二维物理", "抑菌环"},
	}

	for i, rs := range runScreens {
		if i > 0 {
			clicked := false
			for _, ai := range ttRun.AccessAll() {
				if strings.Contains(ai.Name, rs.tabNeedle) {
					if err := ttRun.Click(ai.Name); err != nil {
						t.Fatalf("click Run tab %q: %v", ai.Name, err)
					}
					ttRun.Frame()
					clicked = true
					break
				}
			}
			if !clicked {
				t.Fatalf("Run tab matching %q not found", rs.tabNeedle)
			}
		}
		if loadedRun.ActiveOperationID != loadedRun.Operations[i].OperationID {
			t.Fatalf("expected ActiveOperationID=%q after clicking %q, got %q", loadedRun.Operations[i].OperationID, rs.tabNeedle, loadedRun.ActiveOperationID)
		}
		txt := strings.Join(ttRun.Texts(), "\n")
		if strings.Contains(txt, "(0 孔)") || strings.Contains(txt, "目标 0 孔") || strings.Contains(txt, "\n0 孔") {
			t.Fatalf("Wave 6 Run op %d leaked 0 孔:\n%s", i, txt)
		}
		if !strings.Contains(txt, rs.wantText) {
			t.Fatalf("Wave 6 Run op %d missing expected control text %q\ngot:\n%s", i, rs.wantText, txt)
		}
		saveShot(rs.file, ttRun)
		sum := sha256.Sum256(ttRun.Image().Pix)
		px := hex.EncodeToString(sum[:])
		if prev, dup := pixelHashes[px]; dup {
			t.Fatalf("Wave 6 Run screenshot %q duplicated pixel digest with %q", rs.file, prev)
		}
		pixelHashes[px] = rs.file
	}

	// Complete all 9 operations + CompleteRun
	for i := range loadedRun.Operations {
		if err := asterdoc.CompleteRunOperationWithConfirm(loadedRun, loadedRun.Operations[i].OperationID, asterdoc.ActualConfirmedAsPlanned, nil, fmt.Sprintf("全量内部项已完成 #%d", i+1), t0.Add(time.Duration(25+i)*time.Minute)); err != nil {
			t.Fatalf("CompleteRunOperationWithConfirm(%s): %v", loadedRun.Operations[i].OperationID, err)
		}
	}
	if err := asterdoc.CompleteRun(loadedRun, t0.Add(40*time.Minute)); err != nil {
		t.Fatalf("CompleteRun: %v", err)
	}
	if err := a2.vault.SaveRun(loadedRun); err != nil {
		t.Fatal(err)
	}

	// Reopen Vault + verify completed Review
	a3, sh3 := newWiredFSMTestApp(t, vaultRoot)
	a3.openVaultFileInActivePane(relPath, "")
	runsDone := a3.loadRunsForDesign(relPath)
	if len(runsDone) != 1 || runsDone[0].Status != asterdoc.RunStatusCompleted {
		t.Fatalf("expected completed Wave 6 Run after reopen, got %+v", runsDone)
	}
	if dumpDir != "" {
		rawRun, _ := json.MarshalIndent(runsDone[0], "", "  ")
		_ = os.WriteFile(filepath.Join(dumpDir, "w6_longtail_run.json"), rawRun, 0o644)
	}

	ttRevDesk := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		a3.renderScientificRunReviewPanel(relPath, "Wave 6 长尾实验与结构闭环", ld2.Source, runsDone)
	}, 1360, 900, ui.TesterOptions{Dark: false})
	ttRevDesk.Frame()
	revTxt := strings.Join(ttRevDesk.Texts(), "\n")
	for _, want := range []string{"已完成", "2/2 冻存管", "2/2 培养器皿", "2/2 实验动物", "4/4 随机盲码", "1/1 离心程序", "1/1 摩尔配液", "2/2 物料预算", "2/2 材料叠层", "1/1 物理测距"} {
		if !strings.Contains(revTxt, want) {
			t.Fatalf("Wave 6 Review UI missing %q\ngot:\n%s", want, revTxt)
		}
	}
	saveShot("w6_desktop_review_1360x900.png", ttRevDesk)

	ttMobDesign := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh3.RenderSplitView()
	}, 402, 874, ui.TesterOptions{Dark: false})
	ttMobDesign.Frame()
	saveShot("w6_mobile_design_402x874.png", ttMobDesign)

	ttMobRev := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		a3.renderScientificRunReviewPanel(relPath, "Wave 6 长尾实验与结构闭环", ld2.Source, runsDone)
	}, 402, 874, ui.TesterOptions{Dark: false})
	ttMobRev.Frame()
	saveShot("w6_mobile_review_402x874.png", ttMobRev)
}
