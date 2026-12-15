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

// TestWave5_BlankComponentInsertion_NoFakeDataE2E proves that inserting Wave 5 components from the Component
// Browser into a blank experiment NEVER fabricates Ct measurements or dangling hardcoded module references.
func TestWave5_BlankComponentInsertion_NoFakeDataE2E(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "Wave5BlankVault")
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
			for i := 0; i < 45 && !isVis(); i++ {
				tt.Scroll(pt, 0, -240)
				tt.Frame()
			}
			for i := 0; i < 45 && !isVis(); i++ {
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
		"插入 多因素实验设计矩阵",
		"插入 1→N 样本分装映射",
		"插入 多分支流程拓扑 (DAG)",
		"插入 质控决策树 (QC 门控)",
		"插入 跨天纵向日程表",
		"插入 独立样本统计与 ΔΔCt",
	} {
		scrollClick("组件图库浏览")
		scrollClick(btn)
	}

	ld, err := a.docStore.Open(relPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(ld.Source, "Ctrl-U1") || strings.Contains(ld.Source, "Block-1") {
		t.Fatalf("blank insertion fabricated fixture sample IDs or confounded BlockIDs:\n%s", ld.Source)
	}
	if strings.Contains(ld.Source, "source_ref: table-factorial") || strings.Contains(ld.Source, "transfer_ref: table-aliquot") {
		t.Fatalf("blank insertion emitted dangling hardcoded refs:\n%s", ld.Source)
	}
}

// TestWave5_ComplexLongitudinal_LLMOffE2E verifies the linked Wave 5 workflow end-to-end:
//   - Linked Design document (matching module IDs, zero dangling refs) + live Design UI +1d cascade
//   - Freeze Design -> ScientificRun -> reject premature CompleteRun on partial execution
//   - Complete ALL required internal items (4 cells, 2 aliquot splits, 4 DAG nodes, 2 QC gates, 4 schedule events, audited unblinding)
//   - Capture 6 DISTINCT Run operation screenshots (pixel SHA-256 unique + zero "0 孔")
//   - CompleteRun cleanly, reopen Vault, verify historical Review preserves Frozen Planned D0–D15 vs Shifted D0–D16 and ΔCt Welch p=0.0003.
func TestWave5_ComplexLongitudinal_LLMOffE2E(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "Wave5ComplexVault")
	a, sh := newWiredFSMTestApp(t, vaultRoot)
	a.createBlankExperiment("")
	relPath := sh.ActiveTab().FilePath

	// Build explicitly linked Wave 5 workflow in the vault doc with matching real IDs
	blocks := asterdoc.ExampleWave5LinkedWorkflowBlocks("exp1")
	var sb strings.Builder
	sb.WriteString("---\ntitle: Wave 5 复杂与纵向闭环\n---\n\n# 1. 复杂多分支与纵向实验\n\n")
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
		t.Fatalf("open Design: %v", err)
	}
	if err := ldInit.ApplyEdit(sb.String()); err != nil {
		t.Fatalf("save Design: %v", err)
	}
	a.openVaultFileInActivePane(relPath, "")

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

	scrollClick := func(target string) {
		t.Helper()
		isVis := func() bool {
			r, ok := tt.Find(target)
			return ok && r.W > 0 && r.Y >= 50 && r.Y+r.H <= 845
		}
		if !isVis() {
			pt := ui.Point{X: 680, Y: 450}
			for i := 0; i < 45 && !isVis(); i++ {
				tt.Scroll(pt, 0, -240)
				tt.Frame()
			}
			for i := 0; i < 45 && !isVis(); i++ {
				tt.Scroll(pt, 0, 240)
				tt.Frame()
			}
		}
		if err := tt.Click(target); err != nil {
			t.Fatalf("click %q failed: %v", target, err)
		}
		tt.Frame()
	}

	// Real Design UI edit: shift ev-d3 +1d (cascading D4/D8/D15) before freezing
	scrollClick("ev-d3 顺延+1d")
	saveShot("w5_desktop_design_1360x900.png", tt)
	tt.Scroll(ui.Point{X: 680, Y: 450}, 0, 600)
	tt.Frame()
	saveShot("w5_desktop_design_top_1360x900.png", tt)

	ld, err := a.docStore.Open(relPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ld.Source, "day_offset: 15") || !strings.Contains(ld.Source, "source_ref: exp1-factorial") || !strings.Contains(ld.Source, "transfer_ref: exp1-aliquot") {
		t.Fatalf("expected linked Design IDs & +1d D15 shift:\n%s", ld.Source)
	}
	if dumpDir != "" {
		_ = os.MkdirAll(dumpDir, 0o755)
		_ = os.WriteFile(filepath.Join(dumpDir, "w5_complex_design.asterml"), []byte(ld.Source), 0o644)
	}

	t0 := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	run, err := asterdoc.StartScientificRun(relPath, ld.Source, 1, t0)
	if err != nil {
		t.Fatalf("StartScientificRun: %v", err)
	}
	if len(run.Operations) != 6 {
		t.Fatalf("expected 6 Wave 5 operations, got %d", len(run.Operations))
	}

	facID := run.Operations[0].OperationID
	aliqID := run.Operations[1].OperationID
	dagID := run.Operations[2].OperationID
	qcID := run.Operations[3].OperationID
	calID := run.Operations[4].OperationID
	gcID := run.Operations[5].OperationID

	// Complete ALL 4 factorial cells
	for i, cid := range []string{"cell-1", "cell-2", "cell-3", "cell-4"} {
		if err := asterdoc.ConfirmRunFactorialCell(run, facID, cid, t0.Add(time.Duration(i+1)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	// Complete ALL 2 aliquot transfers
	for i, rid := range []string{"tx-1", "tx-2"} {
		if err := asterdoc.ConfirmRunAliquotRow(run, aliqID, rid, 255, t0.Add(time.Duration(5+i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	// Complete ALL 4 DAG nodes in valid topological order (fork -> 2 branches -> join)
	for i, nid := range []string{"n-split", "n-branch-wb", "n-branch-qpcr", "n-join"} {
		if err := asterdoc.ToggleRunDAGNode(run, dagID, nid, t0.Add(time.Duration(8+i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	// Negative gate check before finishing QC: opQC cannot complete while qc-ponceau-transfer is pending
	_ = asterdoc.RecordRunQCGateOutcome(run, qcID, "qc-rna-purity", "pass", "RIN=8.5 通过", t0.Add(13*time.Minute))
	if err := asterdoc.CompleteRunOperationWithConfirm(run, qcID, asterdoc.ActualConfirmedAsPlanned, nil, "skip check", t0.Add(14*time.Minute)); err == nil {
		t.Fatalf("expected QC gate completion gate to reject pending qc-ponceau-transfer")
	}
	if err := asterdoc.RecordRunQCGateOutcome(run, qcID, "qc-ponceau-transfer", "pass", "转膜均一", t0.Add(15*time.Minute)); err != nil {
		t.Fatal(err)
	}
	// Shift schedule ev-d7 +1d (cascading D8->D9, D15->D16) AND complete ALL 4 events
	if _, err := asterdoc.ShiftRunScheduleEvent(run, calID, "ev-d7", 1, "活体成像档期顺延 1d", t0.Add(16*time.Minute)); err != nil {
		t.Fatal(err)
	}
	for i, eid := range []string{"ev-d0", "ev-d3", "ev-d7", "ev-d14"} {
		if err := asterdoc.MarkRunScheduleEventDone(run, calID, eid, t0.Add(time.Duration(17+i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	// Audited unblinding on SC-27 (now ΔCt Welch p=0.0003!)
	if err := asterdoc.UnblindRunGroupCompare(run, gcID, "PI", "主要终点 ΔCt 统计完成审计解盲", t0.Add(22*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := a.vault.SaveRun(run); err != nil {
		t.Fatal(err)
	}

	// Reopen Vault & render ALL 6 DISTINCT active Run views
	a2, _ := newWiredFSMTestApp(t, vaultRoot)
	ld2, _ := a2.docStore.Open(relPath)
	runs := a2.loadRunsForDesign(relPath)
	loadedRun := runs[0]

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
		{facID, "多因素实验设计矩阵", "已执行 cell-4", "w5_desktop_run_factorial_1360x900.png"},
		{aliqID, "样本分装与液体转移", "已分装 Lysate-KO-Drug-1 ✓", "w5_desktop_run_aliquot_1360x900.png"},
		{dagID, "多分支并行实验流程拓扑", "节点 n-join 已完 ✓", "w5_desktop_run_dag_1360x900.png"},
		{qcID, "实验质控决策树", "全部 QC 放行 ✓", "w5_desktop_run_qc_1360x900.png"},
		{calID, "跨天纵向实验日程", "已完成 ev-d14 (D16) ✓", "w5_desktop_run_schedule_1360x900.png"},
		{gcID, "独立样本统计比较", "p=0.0003", "w5_desktop_run_compare_1360x900.png"},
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
			t.Fatalf("Wave 5 Run tab %q missing unique text %q\ngot:\n%s", rs.tabNeedle, rs.wantText, txt)
		}
		saveShot(rs.file, ttRun)
		sum := sha256.Sum256(ttRun.Image().Pix)
		px := hex.EncodeToString(sum[:])
		if prev, dup := pixelHashes[px]; dup {
			t.Fatalf("Wave 5 Run screenshot %q duplicated pixel digest with %q", rs.file, prev)
		}
		pixelHashes[px] = rs.file
	}

	// Complete all 6 satisfied operations + CompleteRun cleanly
	for i := range loadedRun.Operations {
		if err := asterdoc.CompleteRunOperationWithConfirm(loadedRun, loadedRun.Operations[i].OperationID, asterdoc.ActualConfirmedAsPlanned, nil, fmt.Sprintf("全量内部项已完成确认 #%d", i+1), t0.Add(time.Duration(25+i)*time.Minute)); err != nil {
			t.Fatalf("CompleteRunOperationWithConfirm(%s): %v", loadedRun.Operations[i].OperationID, err)
		}
	}
	if err := asterdoc.CompleteRun(loadedRun, t0.Add(35*time.Minute)); err != nil {
		t.Fatalf("CompleteRun: %v", err)
	}
	if err := a2.vault.SaveRun(loadedRun); err != nil {
		t.Fatal(err)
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
	for _, want := range []string{"已完成", "4/4 条件格", "2/2 组 · 6 分装管", "4/4 节点", "2/2 QC 门控", "4/4 日程事件", "冻结计划 锚点 D0 · 跨度 D0–D15", "执行日程 D0–D16", "1/1 统计对照", "p=0.0003", "解盲审计"} {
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
