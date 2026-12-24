package main

import (
	"bytes"
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/vault"

	"github.com/egoist/mygo/ui"
)

func TestSprint4SealedDocumentBlocksRunMutationsAndUsesShardedAudit(t *testing.T) {
	vRoot := t.TempDir()
	a := &app{
		shell: &shell.Shell{},
	}
	if err := a.initVaultWorkspace(vRoot); err != nil {
		t.Fatalf("initVaultWorkspace: %v", err)
	}
	defer a.stopActiveLANHost()
	defer a.stopInstrumentWatcher()

	expRel := "projects/seal_block_test.asterml"
	expAbs := a.vault.AbsPath(expRel)
	if err := os.MkdirAll(filepath.Dir(expAbs), 0o755); err != nil {
		t.Fatal(err)
	}
	src := `---
title: Seal Block Test
stage: planned
---

## 步骤 1 孵育
` + "```aster:timer\nid: t1\ntitle: 孵育\nduration_min: 10\n```\n"
	if err := os.WriteFile(expAbs, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	// Start run #1 BEFORE sealing.
	a.startNewRunForDesign(expRel, src)
	runsBefore := a.loadRunsForDesign(expRel)
	if len(runsBefore) != 1 {
		t.Fatalf("expected 1 run before sealing, got %d", len(runsBefore))
	}
	run1 := runsBefore[0]

	// Seal the document via SealExperiment with explicit device id and verify sharded audit ledger.
	rec, err := a.vault.SealExperiment(expRel, vault.SealOptions{
		SealedBy: "dr.test",
		Meaning:  "final_lock",
		DeviceID: "bench-pc-01",
	})
	if err != nil {
		t.Fatalf("SealExperiment: %v", err)
	}
	if rec.Payload.Meaning != "final_lock" {
		t.Fatalf("expected final_lock meaning, got %q", rec.Payload.Meaning)
	}
	a.invalidateDocumentSealCache(expRel)

	// Verify sharded audit chain recorded the seal event.
	_, shards := a.vault.VerifyAllAuditChains()
	rep, ok := shards["bench-pc-01"]
	if !ok || !rep.Valid || rep.Count != 1 {
		t.Fatalf("expected valid sharded audit chain for bench-pc-01 with count=1, got ok=%v rep=%+v", ok, rep)
	}

	// 1. Sealed document must hard-block startNewRunForDesign (no run-0002 created).
	a.startNewRunForDesign(expRel, src)
	runsAfter := a.loadRunsForDesign(expRel)
	if len(runsAfter) != 1 {
		t.Fatalf("sealed document must NOT create run-0002, got %d runs", len(runsAfter))
	}

	// 2. Sealed document must hard-block recordRunDeviation.
	noteSig := ui.NewSignal("attempt deviation after seal")
	if a.recordRunDeviation(expRel, run1, "t1", "deviation", noteSig, "", "") {
		t.Fatalf("sealed document must reject recordRunDeviation")
	}
	if len(run1.Deviations) != 0 {
		t.Fatalf("sealed document must not mutate run deviations, got %d", len(run1.Deviations))
	}

	// 3. Sealed document must hard-block saveUpdatedRun & completeRunAndSyncStage.
	if a.saveUpdatedRun(expRel, run1) {
		t.Fatalf("sealed document must reject saveUpdatedRun")
	}
	if a.completeRunAndSyncStage(expRel, run1) {
		t.Fatalf("sealed document must reject completeRunAndSyncStage")
	}

	// 4. Toast message must not leak internal "(default)" key ID.
	if _, err := a.verifyActiveDocumentSeal(expRel); err != nil {
		t.Fatalf("verifyActiveDocumentSeal: %v", err)
	}
	// Check rendered seal toast text if Toasts queue exists.
	if a.shell.Toasts != nil {
		for _, item := range a.shell.Toasts.Items() {
			if strings.Contains(item.Message, "(default)") {
				t.Fatalf("user-facing seal toast leaked internal key ID: %q", item.Message)
			}
		}
	}
}

func TestSprint4CompleteRunPersistsStageAndStopsTimerWithoutLoop(t *testing.T) {
	vRoot := t.TempDir()
	a := &app{
		shell: &shell.Shell{},
	}
	if err := a.initVaultWorkspace(vRoot); err != nil {
		t.Fatalf("initVaultWorkspace: %v", err)
	}
	defer a.stopActiveLANHost()
	defer a.stopInstrumentWatcher()

	expRel := "projects/complete_persist.asterml"
	expAbs := a.vault.AbsPath(expRel)
	if err := os.MkdirAll(filepath.Dir(expAbs), 0o755); err != nil {
		t.Fatal(err)
	}
	src := "---\ntitle: Complete Stage Test\nstage: planned\n---\n\n#@ 孵育 {#step-inc}\n\n```asterlab\nkind: timer\nid: tm-1\nschema: 1\ntitle: 孵育计时\nmode: countdown\nstatus: idle\nduration:\n  value: 1\n  unit: min\n```\n"
	if err := os.WriteFile(expAbs, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	// Start run #1 (transitions planned -> in_progress).
	a.startNewRunForDesign(expRel, src)
	runs := a.loadRunsForDesign(expRel)
	if len(runs) != 1 {
		t.Fatalf("expected 1 run, got %d", len(runs))
	}
	run := runs[0]
	if len(run.Operations) == 0 {
		t.Fatalf("expected at least 1 timer operation in run")
	}
	opID := run.Operations[0].OperationID
	now := time.Now()
	if err := asterdoc.StartRunTimer(run, opID, now); err != nil {
		t.Fatalf("StartRunTimer: %v", err)
	}
	if err := asterdoc.AppendRunDeviation(run, opID, "deviation", "slightly warm", now); err != nil {
		t.Fatalf("AppendRunDeviation: %v", err)
	}
	if err := asterdoc.CompleteRunOperationWithConfirm(run, opID, asterdoc.ActualConfirmedAsPlanned, nil, "done", now.Add(11*time.Second)); err != nil {
		t.Fatalf("CompleteRunOperationWithConfirm: %v", err)
	}

	// Complete run & sync stage to disk.
	beforeRev := getRunConsoleRev(run.RunID).Peek()
	if !a.completeRunAndSyncStage(expRel, run) {
		t.Fatalf("completeRunAndSyncStage returned false (err=%q)", a.runErrByDoc[expRel])
	}
	afterRev := getRunConsoleRev(run.RunID).Peek()
	if afterRev-beforeRev != 1 {
		t.Fatalf("expected single console rev bump (no rebuild storm), delta=%d", afterRev-beforeRev)
	}

	// Timer MUST be stopped (no longer "running").
	if run.Operations[0].Timer != nil && run.Operations[0].Timer.Status == "running" {
		t.Fatalf("expected running timer to be cleanly stopped on CompleteRun")
	}

	// Re-read .asterml directly from disk (simulating full restart) and verify stage: completed persisted!
	diskRaw, err := os.ReadFile(expAbs)
	if err != nil {
		t.Fatalf("read disk file: %v", err)
	}
	fm, _, _ := asterdoc.ScanFrontmatter(string(diskRaw))
	if strings.TrimSpace(fm.Stage) != "completed" {
		t.Fatalf("expected disk stage=completed after restart, got %q\nfile:\n%s", fm.Stage, string(diskRaw))
	}
}

func TestSprint4VaultSwitchStopsLANHostAndResetsNewExpFolder(t *testing.T) {
	vaultA := t.TempDir()
	vaultB := t.TempDir()
	a := &app{
		shell: &shell.Shell{},
	}
	if err := a.initVaultWorkspace(vaultA); err != nil {
		t.Fatalf("initVaultWorkspace A: %v", err)
	}
	defer a.stopActiveLANHost()
	defer a.stopInstrumentWatcher()

	// Start a LAN host on Vault-A and set a Vault-A-specific newExpFolder.
	if err := a.startLANHost(); err != nil {
		t.Fatalf("startLANHost: %v", err)
	}
	a.newExpFolder = "VaultA-Secret-Folder"
	if srv := a.activeLANHost(); srv == nil || !srv.Running() {
		t.Fatalf("expected LAN host active on Vault-A")
	}

	// Switch to Vault-B.
	if err := a.switchVaultRootErr(vaultB); err != nil {
		t.Fatalf("switchVaultRootErr B: %v", err)
	}
	if srv := a.activeLANHost(); srv != nil && srv.Running() {
		t.Fatalf("switching vaults must stop active LAN host from Vault-A")
	}
	if a.newExpFolder != "" {
		t.Fatalf("switching vaults must reset a.newExpFolder, got %q", a.newExpFolder)
	}
}

func TestSprint4ProjectionSubMinuteDurationAndRunNumber(t *testing.T) {
	actual11 := 11
	proj := asterdoc.ProjectRunOperation(asterdoc.RunOperationRecord{
		OperationID: "t1",
		Title:       "短时计时",
		Kind:        "timer",
		Status:      asterdoc.RunOpCompleted,
		Timer: &asterdoc.RunTimerRecord{
			PlannedSec:  60,
			ActualSec:   &actual11,
			OvertimeSec: 0,
			Status:      "completed",
		},
	})
	if !strings.Contains(proj.ResolvedSummary, "11 秒") {
		t.Fatalf("expected '11 秒' for 11s timer, got %q", proj.ResolvedSummary)
	}
	if strings.Contains(proj.ResolvedSummary, "0 分钟") {
		t.Fatalf("must not truncate 11s to '0 分钟', got %q", proj.ResolvedSummary)
	}

	// RunNumber > 1 must show "第 2 次执行" instead of hardcoded "首次执行".
	run2 := &asterdoc.ScientificRun{
		RunID:     "run-0002",
		RunNumber: 2,
		Status:    asterdoc.RunStatusRunning,
		Operations: []asterdoc.RunOperationRecord{
			{OperationID: "op1", Title: "加样", Status: asterdoc.RunOpPending},
		},
	}
	resume := asterdoc.BuildRunResumeSummary(run2, time.Now())
	if !strings.Contains(resume.SummaryText, "第 2 次执行") || strings.Contains(resume.SummaryText, "首次执行") {
		t.Fatalf("expected '第 2 次执行' for RunNumber=2, got %q", resume.SummaryText)
	}
}

func TestSprint4TidyCSVPreservesIdentifiers(t *testing.T) {
	v := &asterdoc.View{
		DocumentTitle: "CCK-8 Viability",
	}
	pl := &asterdoc.Plate{
		ID:      "plate-main",
		Format:  96,
		Samples: map[string]string{"A1": "Ctrl-1"},
		Roles:   map[string]string{"A1": "control"},
	}
	cols := []map[string]any{
		{"key": "well", "label": "孔位", "value_kind": "text"},
		{"key": "od450", "label": "OD450", "value_kind": "number", "unit": "AU"},
	}
	rows := []map[string]any{
		{"well": "A1", "od450": 1.49},
	}
	raw, ext, err := v.ExportDataTableRaw("dt-cck8", pl, cols, rows, "od450", "csv")
	if err != nil || ext != "csv" {
		t.Fatalf("ExportDataTableRaw csv: ext=%q err=%v", ext, err)
	}
	clean := bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	recs, err := csv.NewReader(bytes.NewReader(clean)).ReadAll()
	if err != nil || len(recs) < 2 {
		t.Fatalf("parse csv: err=%v len=%d", err, len(recs))
	}
	colIdx := map[string]int{}
	for i, h := range recs[0] {
		colIdx[h] = i
	}
	for _, want := range []string{"experiment", "table_id", "plate_id", "sample_id"} {
		if _, ok := colIdx[want]; !ok {
			t.Fatalf("missing header %q in %v", want, recs[0])
		}
	}
	r := recs[1]
	if r[colIdx["experiment"]] != "CCK-8 Viability" || r[colIdx["table_id"]] != "dt-cck8" || r[colIdx["sample_id"]] != "Ctrl-1" {
		t.Fatalf("unexpected CSV identifiers: exp=%q table=%q sample=%q",
			r[colIdx["experiment"]], r[colIdx["table_id"]], r[colIdx["sample_id"]])
	}
}
