package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/vault"
)

func TestRunConvergence_DeviationAdHocAndSnapshotImmutability(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	v, err := vault.Open(tmp)
	if err != nil {
		t.Fatalf("vault.Open: %v", err)
	}
	designSrc := strings.Join([]string{
		"---",
		"title: 细胞毒性实验",
		"stage: planned",
		"---",
		"",
		"#@ 接种铺板 {#step-seed}",
		"接种 HEK293 至 96 孔板。",
		"timer: 10m",
		"",
		"#@ 加药孵育 {#step-treat}",
		"加入受试物孵育。",
		"timer: 5m",
		"",
	}, "\n")
	relPath := "experiments/cck8.md"
	if err := os.MkdirAll(filepath.Join(tmp, "experiments"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tmp, relPath), []byte(designSrc), 0o644); err != nil {
		t.Fatalf("write design: %v", err)
	}

	t0 := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	run, err := asterdoc.StartScientificRun(relPath, designSrc, 1, t0)
	if err != nil {
		t.Fatalf("StartScientificRun: %v", err)
	}
	origFrozen := run.FrozenDesignSource
	origSHA := run.DesignSnapshotSHA
	if !verifyRunSnapshotIntact(run) {
		t.Fatalf("expected newly started run snapshot to be intact")
	}

	// Ensure at least 2 ops (seed, treat) exist; add a planned timer on op 0 if parser didn't attach one.
	if len(run.Operations) < 2 {
		run.Operations = []asterdoc.RunOperationRecord{
			{
				OperationID: "op-1",
				ModuleID:    "op-1",
				Title:       "接种铺板",
				Kind:        "step",
				Status:      asterdoc.RunOpPending,
				Timer:       &asterdoc.RunTimerRecord{PlannedSec: 600, ActionKind: "hands_on", Status: "idle"},
			},
			{
				OperationID: "op-2",
				ModuleID:    "op-2",
				Title:       "加药孵育",
				Kind:        "step",
				Status:      asterdoc.RunOpPending,
				Timer:       &asterdoc.RunTimerRecord{PlannedSec: 300, ActionKind: "wait", Status: "idle"},
			},
		}
	} else {
		if run.Operations[0].Timer == nil {
			run.Operations[0].Timer = &asterdoc.RunTimerRecord{PlannedSec: 600, ActionKind: "hands_on", Status: "idle"}
		}
		if run.Operations[1].Timer == nil {
			run.Operations[1].Timer = &asterdoc.RunTimerRecord{PlannedSec: 300, ActionKind: "wait", Status: "idle"}
		}
	}

	// 1. Add an ad-hoc step right after op 0; must reject empty title.
	if _, err := addAdHocRunOperation(run, run.Operations[0].OperationID, "   ", "wait", 300, t0); err == nil {
		t.Fatalf("expected empty ad-hoc step title to fail")
	}
	adHoc, err := addAdHocRunOperation(run, run.Operations[0].OperationID, "补离心 5 分钟", "wait", 300, t0.Add(time.Minute))
	if err != nil {
		t.Fatalf("addAdHocRunOperation: %v", err)
	}
	if !isAdHocRunOperation(*adHoc) || adHoc.StepNumber != "+临时" {
		t.Fatalf("unexpected ad-hoc record: %+v", adHoc)
	}
	if run.Operations[1].OperationID != adHoc.OperationID {
		t.Fatalf("expected ad-hoc step inserted right after op[0], got order=%s,%s,%s",
			run.Operations[0].OperationID, run.Operations[1].OperationID, run.Operations[2].OperationID)
	}

	// 2. Skip original op 2 (now index 2) with explicit reason.
	if err := asterdoc.SkipRunOperation(run, run.Operations[2].OperationID, "设备故障", t0.Add(2*time.Minute)); err != nil {
		t.Fatalf("SkipRunOperation: %v", err)
	}

	// 3. Complete op 0 timer with overtime (+120s over 600s = +20%) and ad-hoc with exact planned time.
	actualOver := 720
	run.Operations[0].Timer.ActualSec = &actualOver
	run.Operations[0].Status = asterdoc.RunOpCompleted
	td, ok := computeRunTimeDelta(run.Operations[0].Timer)
	if !ok || !td.Overtime || td.DeltaSec != 120 || !strings.Contains(td.Label, "Δ +") || !strings.Contains(td.Label, "+20%") {
		t.Fatalf("unexpected overtime runTimeDelta: %+v ok=%v", td, ok)
	}

	actualExact := 300
	run.Operations[1].Timer.ActualSec = &actualExact
	run.Operations[1].Status = asterdoc.RunOpCompleted
	tdExact, ok := computeRunTimeDelta(run.Operations[1].Timer)
	if !ok || tdExact.Overtime || tdExact.DeltaSec != 0 || tdExact.Label != "按计划耗时" {
		t.Fatalf("unexpected exact runTimeDelta: %+v ok=%v", tdExact, ok)
	}

	// 4. Persist and reload from Vault; frozen snapshot MUST remain byte-for-byte immutable.
	if err := v.SaveRun(run); err != nil {
		t.Fatalf("SaveRun: %v", err)
	}
	reloaded, err := v.LoadRun(run.RunID)
	if err != nil {
		t.Fatalf("LoadRun: %v", err)
	}
	if reloaded.FrozenDesignSource != origFrozen || reloaded.DesignSnapshotSHA != origSHA {
		t.Fatalf("frozen plan snapshot mutated after deviation/skip/ad-hoc step!")
	}
	if !verifyRunSnapshotIntact(reloaded) {
		t.Fatalf("expected reloaded run snapshot SHA integrity intact")
	}

	// 5. Verify true planned-vs-actual convergence summary in Chinese.
	sum := computeRunConvergenceSummary(reloaded, designSrc)
	if sum.CompletedCount != 2 || sum.SkippedCount != 1 || sum.AdHocCount != 1 || sum.OvertimeCount != 1 {
		t.Fatalf("unexpected convergence summary: %+v", sum)
	}
	if !sum.SnapshotIntact || sum.DesignDiverged {
		t.Fatalf("expected SnapshotIntact=true DesignDiverged=false, got %+v", sum)
	}
	if !strings.Contains(sum.HeadlineZH, "已完成 2") || !strings.Contains(sum.HeadlineZH, "跳过 1") || !strings.Contains(sum.HeadlineZH, "临时加步 1") {
		t.Fatalf("unexpected HeadlineZH: %q", sum.HeadlineZH)
	}

	// 6. Reject ad-hoc step once run is completed.
	if err := asterdoc.CompleteRun(reloaded, t0.Add(10*time.Minute)); err != nil {
		t.Fatalf("CompleteRun: %v", err)
	}
	if _, err := addAdHocRunOperation(reloaded, "", "不应成功", "hands_on", 0, t0.Add(11*time.Minute)); err == nil {
		t.Fatalf("expected ad-hoc step insertion on completed run to be rejected")
	}
}

func TestRunConvergence_ThreeWayStageTransitions(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	v, err := vault.Open(tmp)
	if err != nil {
		t.Fatalf("vault.Open: %v", err)
	}
	relPath := "experiments/stage_sync.md"
	designSrc := "---\ntitle: 阶段收敛测试\nstage: planned\n---\n\n#@ 步骤一 {#s1}\n执行步骤一。\n"
	if err := os.MkdirAll(filepath.Join(tmp, "experiments"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	abs := filepath.Join(tmp, relPath)
	if err := os.WriteFile(abs, []byte(designSrc), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	ds := vault.NewDocStore(v)
	a := &app{
		vault:    v,
		docStore: ds,
	}

	readStage := func() string {
		t.Helper()
		raw, rErr := os.ReadFile(abs)
		if rErr != nil {
			t.Fatalf("read design: %v", rErr)
		}
		fm, _, _ := asterdoc.ScanFrontmatter(string(raw))
		return strings.TrimSpace(fm.Stage)
	}

	// Start -> in_progress.
	a.startNewRunForDesign(relPath, designSrc)
	if got := readStage(); got != "in_progress" {
		t.Fatalf("after start expected stage=in_progress, got %q", got)
	}
	runs, err := v.ListRunsForDesign(relPath)
	if err != nil || len(runs) == 0 {
		t.Fatalf("ListRunsForDesign: %v (len=%d)", err, len(runs))
	}
	run := runs[0]

	// Finish any pending steps before completing the run.
	for i := range run.Operations {
		if run.Operations[i].Status == asterdoc.RunOpPending {
			_ = asterdoc.CompleteRunOperationWithConfirm(run, run.Operations[i].OperationID, asterdoc.ActualConfirmedAsPlanned, nil, "", time.Now())
		}
	}

	// Complete -> completed.
	if !a.completeRunAndSyncStage(relPath, run) {
		t.Fatalf("completeRunAndSyncStage failed (err=%q)", a.runErrByDoc[relPath])
	}
	if got := readStage(); got != "completed" {
		t.Fatalf("after complete expected stage=completed, got %q", got)
	}

	// Reopen -> MUST converge back to in_progress (fixes FS-2026-009 P0 tear!).
	if err := asterdoc.ReopenRun(run, time.Now()); err != nil {
		t.Fatalf("ReopenRun: %v", err)
	}
	if !a.applyRunLifecycleTransition(relPath, run, "in_progress") {
		t.Fatalf("applyRunLifecycleTransition(in_progress) failed")
	}
	if got := readStage(); got != "in_progress" {
		t.Fatalf("after reopen expected stage=in_progress, got %q", got)
	}

	// Terminate -> MUST converge to terminated (fixes FS-2026-009 P0 tear!).
	if err := asterdoc.TerminateRun(run, "样本污染提前终止", time.Now()); err != nil {
		t.Fatalf("TerminateRun: %v", err)
	}
	if !a.applyRunLifecycleTransition(relPath, run, "terminated") {
		t.Fatalf("applyRunLifecycleTransition(terminated) failed")
	}
	if got := readStage(); got != "terminated" {
		t.Fatalf("after terminate expected stage=terminated, got %q", got)
	}
}

func TestRunConvergence_ZeroBannedWaitTerminology(t *testing.T) {
	raw, err := os.ReadFile("run_lifecycle_ui.go")
	if err != nil {
		t.Fatalf("read run_lifecycle_ui.go: %v", err)
	}
	src := string(raw)
	for _, banned := range []string{"\"被动等待", "被动等待 ·", "\"操作计时", "操作计时 ·"} {
		if strings.Contains(src, banned) {
			t.Fatalf("found banned legacy timer term %q in run_lifecycle_ui.go", banned)
		}
	}
}
