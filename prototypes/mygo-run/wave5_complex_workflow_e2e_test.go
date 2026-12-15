package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/theme"
	"github.com/egoist/mygo/ui"
)

// TestWave5_ComplexLongitudinal_LLMOffE2E verifies the complete 100% LLM-OFF Wave 5 workflow:
//   - Blank doc -> Component Browser inserts SC-08/18/19/20/22/27
//   - Real UI Design edit (shift schedule ev-d3 +1d) updates AsterML cleanly
//   - Freeze Design -> ScientificRun -> switch & assert all 6 DISTINCT Wave 5 Run screens
//     (pixel SHA-256 uniqueness + ActiveOperationID + unique controls + zero "0 孔")
//   - Execute QC gate, schedule shift, unblinding, CompleteRun, reopen Vault cleanly, and audit Desktop + Mobile Review.
func TestWave5_ComplexLongitudinal_LLMOffE2E(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "Wave5ComplexVault")
	a, sh := newWiredFSMTestApp(t, vaultRoot)
	a.createBlankExperiment("")
	tab := sh.ActiveTab()
	if tab == nil {
		t.Fatal("expected active tab")
	}
	relPath := tab.FilePath

	shotDir := strings.TrimSpace(os.Getenv("ASTERLAB_W5_SHOTS_DIR"))
	dumpDir := strings.TrimSpace(os.Getenv("ASTERLAB_W5_DUMP_DIR"))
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

	scrollToTarget := func(target string) {
		t.Helper()
		isVisible := func() bool {
			r, ok := tt.Find(target)
			return ok && r.W > 0 && r.Y >= 50 && r.Y+r.H <= 845
		}
		if isVisible() {
			return
		}
		pt := ui.Point{X: 680, Y: 450}
		for i := 0; i < 45; i++ {
			tt.Scroll(pt, 0, -240)
			tt.Frame()
			if isVisible() {
				return
			}
		}
		for i := 0; i < 45; i++ {
			tt.Scroll(pt, 0, 240)
			tt.Frame()
			if isVisible() {
				return
			}
		}
	}
	scrollClick := func(target string) {
		t.Helper()
		scrollToTarget(target)
		if err := tt.Click(target); err != nil {
			t.Fatalf("click %q failed: %v", target, err)
		}
		tt.Frame()
	}

	w5Inserts := []string{
		"插入 多因素实验设计矩阵",
		"插入 多分支流程拓扑 (DAG)",
		"插入 1→N 样本分装映射",
		"插入 质控决策树 (QC 门控)",
		"插入 跨天纵向日程表",
		"插入 独立样本统计与 ΔΔCt",
	}
	for _, btn := range w5Inserts {
		scrollClick("组件图库浏览")
		scrollClick(btn)
	}

	// Real Design UI edit: cascade-shift ev-d3 +1d in SC-22 Schedule Calendar before freezing
	scrollClick("ev-d3 顺延+1d")
	saveShot("w5_desktop_design_1360x900.png", tt)
	tt.Scroll(ui.Point{X: 680, Y: 450}, 0, 280)
	tt.Frame()
	saveShot("w5_desktop_design_top_1360x900.png", tt)

	ld, err := a.docStore.Open(relPath)
	if err != nil {
		t.Fatalf("reopen authored Design: %v", err)
	}
	if !strings.Contains(ld.Source, "factorial_matrix") || !strings.Contains(ld.Source, "schedule_calendar") || !strings.Contains(ld.Source, "day_offset: 15") {
		t.Fatalf("Design source missing Wave 5 modules or +1d D15 cascade shift:\n%s", ld.Source)
	}
	if dumpDir != "" {
		_ = os.MkdirAll(dumpDir, 0o755)
		_ = os.WriteFile(filepath.Join(dumpDir, "w5_complex_design.asterml"), []byte(ld.Source), 0o644)
	}

	// Start ScientificRun from frozen Wave 5 Design
	t0 := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	run, err := asterdoc.StartScientificRun(relPath, ld.Source, 1, t0)
	if err != nil {
		t.Fatalf("StartScientificRun: %v", err)
	}
	if len(run.Operations) != 6 {
		t.Fatalf("expected 6 Wave 5 operations, got %d", len(run.Operations))
	}

	facID := run.Operations[0].OperationID
	dagID := run.Operations[1].OperationID
	aliqID := run.Operations[2].OperationID
	qcID := run.Operations[3].OperationID
	calID := run.Operations[4].OperationID
	gcID := run.Operations[5].OperationID

	// Record partial actions across each Wave 5 operation
	if err := asterdoc.ConfirmRunFactorialCell(run, facID, "cell-1", t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := asterdoc.ToggleRunDAGNode(run, dagID, "n-split", t0.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := asterdoc.ConfirmRunAliquotRow(run, aliqID, "tx-1", 255, t0.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := asterdoc.RecordRunQCGateOutcome(run, qcID, "qc-rna-purity", "pass", "RIN=8.5 通过", t0.Add(4*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := asterdoc.MarkRunScheduleEventDone(run, calID, "ev-d0", t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := asterdoc.ShiftRunScheduleEvent(run, calID, "ev-d7", 1, "活体成像档期顺延 1d", t0.Add(6*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := asterdoc.UnblindRunGroupCompare(run, gcID, "PI", "主要终点统计完成审计解盲", t0.Add(7*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := a.vault.SaveRun(run); err != nil {
		t.Fatalf("SaveRun: %v", err)
	}

	// Reopen vault cleanly
	a2, _ := newWiredFSMTestApp(t, vaultRoot)
	ld2, _ := a2.docStore.Open(relPath)
	runs := a2.loadRunsForDesign(relPath)
	if len(runs) != 1 {
		t.Fatalf("expected 1 persisted Run, got %d", len(runs))
	}
	loadedRun := runs[0]
	if loadedRun.DesignSnapshotSHA != asterdoc.SourceSHA256Hex(ld2.Source) {
		t.Fatalf("snapshot SHA mismatch")
	}

	// Verify all 6 DISTINCT Run operation screens via real tab clicks
	ttRun := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		a2.renderScientificRunConsole(relPath, ld2.Source, loadedRun, nil)
	}, 1360, 900, ui.TesterOptions{Dark: false})
	ttRun.Frame()

	pixelHashes := map[string]string{}
	runShots := []struct {
		opID      string
		tabNeedle string
		wantText  string
		file      string
	}{
		{facID, "多因素实验设计矩阵", "已执行 cell-1", "w5_desktop_run_factorial_1360x900.png"},
		{dagID, "多分支并行实验流程拓扑", "推进 DAG 节点", "w5_desktop_run_dag_1360x900.png"},
		{aliqID, "样本分装与液体转移", "已分装 Lysate-WT-Ctrl-1", "w5_desktop_run_aliquot_1360x900.png"},
		{qcID, "实验质控决策树", "放行通过 qc-rna-purity", "w5_desktop_run_qc_1360x900.png"},
		{calID, "跨天纵向实验日程", "已完成 ev-d0 (D0)", "w5_desktop_run_schedule_1360x900.png"},
		{gcID, "独立样本统计比较", "已审计解盲 ✓", "w5_desktop_run_compare_1360x900.png"},
	}
	for idx, rs := range runShots {
		if idx > 0 {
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
		if loadedRun.ActiveOperationID != rs.opID {
			t.Fatalf("expected ActiveOperationID=%q after clicking %q, got %q", rs.opID, rs.tabNeedle, loadedRun.ActiveOperationID)
		}
		txt := strings.Join(ttRun.Texts(), "\n")
		if strings.Contains(txt, "(0 孔)") || strings.Contains(txt, "目标 0 孔") || strings.Contains(txt, "\n0 孔") {
			t.Fatalf("Wave 5 Run tab %q leaked 0 孔:\n%s", rs.tabNeedle, txt)
		}
		if !strings.Contains(txt, rs.wantText) {
			t.Fatalf("Wave 5 Run tab %q missing unique control %q\ngot:\n%s", rs.tabNeedle, rs.wantText, txt)
		}
		saveShot(rs.file, ttRun)
		img := ttRun.Image()
		pixHex := hex.EncodeToString(sha256.New().Sum(nil))
		_ = pixHex
		sum := sha256.Sum256(img.Pix)
		px := hex.EncodeToString(sum[:])
		if prev, dup := pixelHashes[px]; dup {
			t.Fatalf("Wave 5 Run screenshot %q has identical pixel SHA-256 to %q", rs.file, prev)
		}
		pixelHashes[px] = rs.file
	}

	// Complete all 6 operations & CompleteRun, then reopen & render Desktop + Mobile Review
	for i := range loadedRun.Operations {
		if err := asterdoc.CompleteRunOperationWithConfirm(loadedRun, loadedRun.Operations[i].OperationID, asterdoc.ActualConfirmedAsPlanned, nil, "Wave 5 完成确认", t0.Add(time.Duration(20+i)*time.Minute)); err != nil {
			t.Fatalf("CompleteRunOperationWithConfirm(%d): %v", i, err)
		}
	}
	if err := asterdoc.CompleteRun(loadedRun, t0.Add(40*time.Minute)); err != nil {
		t.Fatalf("CompleteRun: %v", err)
	}
	if err := a2.vault.SaveRun(loadedRun); err != nil {
		t.Fatalf("SaveRun(completed): %v", err)
	}

	a3, sh3 := newWiredFSMTestApp(t, vaultRoot)
	a3.openVaultFileInActivePane(relPath, "")
	runsDone := a3.loadRunsForDesign(relPath)
	if len(runsDone) != 1 || runsDone[0].Status != asterdoc.RunStatusCompleted {
		t.Fatalf("expected completed Wave 5 Run after reopen, got %+v", runsDone)
	}
	if dumpDir != "" {
		rawRun, _ := json.MarshalIndent(runsDone[0], "", "  ")
		_ = os.WriteFile(filepath.Join(dumpDir, "w5_complex_run.json"), rawRun, 0o644)
	}

	ttRevDesk := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		a3.renderScientificRunReviewPanel(relPath, "Wave 5 复杂与纵向闭环", ld2.Source, runsDone)
	}, 1360, 900, ui.TesterOptions{Dark: false})
	ttRevDesk.Frame()
	revTxt := strings.Join(ttRevDesk.Texts(), "\n")
	for _, want := range []string{"已完成", "1/4 条件格", "1/4 节点", "1/2 组 · 6 分装管", "1/2 QC 门控", "1/4 日程事件", "1/1 统计对照", "解盲审计"} {
		if !strings.Contains(revTxt, want) {
			t.Fatalf("Wave 5 Review UI missing %q\ngot:\n%s", want, revTxt)
		}
	}
	saveShot("w5_desktop_review_1360x900.png", ttRevDesk)

	ttMobDesign := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh3.RenderSplitView()
	}, 402, 874, ui.TesterOptions{Dark: false})
	ttMobDesign.Frame()
	saveShot("w5_mobile_design_402x874.png", ttMobDesign)

	ttMobRev := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		a3.renderScientificRunReviewPanel(relPath, "Wave 5 复杂与纵向闭环", ld2.Source, runsDone)
	}, 402, 874, ui.TesterOptions{Dark: false})
	ttMobRev.Frame()
	saveShot("w5_mobile_review_402x874.png", ttMobRev)
}
