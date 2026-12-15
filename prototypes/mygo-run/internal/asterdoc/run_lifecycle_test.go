package asterdoc

import (
	"math"
	"strings"
	"testing"
	"time"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"

	"asterlab-mygo-prototype/internal/labio"
)

func labioPlateOpts() labio.PlateImportOptions { return labio.PlateImportOptions{} }

func sampleWave1DesignSource() string {
	return `---
asterml: "2.1"
title: Cell Viability Assay
stage: planned
---

` + "```asterlab" + `
kind: group_table
id: grp-1
schema: 1
rows:
  - {id: ctrl, name: Control, role: control, independent_n: 2, technical_repeats: 3}
  - {id: drug, name: Drug A, role: treatment, independent_n: 4, technical_repeats: 3}
  - {id: blank, name: Blank, role: blank, independent_n: 1, technical_repeats: 3}
` + "```" + `

` + "```asterlab" + `
kind: plate
id: plate-1
schema: 1
format: 96
title: Main 96-Well Plate
groups:
  ctrl: [B2, B3, B4, B5, B6, B7]
  drug: [B8, B9, B10, B11, C2, C3, C4, C5, C6, C7, C8, C9]
  blank: [H10, H11, H12]
roles:
  B2: vehicle
  B3: vehicle
  B4: vehicle
  B5: vehicle
  B6: vehicle
  B7: vehicle
  B8: sample
  B9: sample
  B10: sample
  B11: sample
  C2: sample
  C3: sample
  C4: sample
  C5: sample
  C6: sample
  C7: sample
  C8: sample
  C9: sample
  H10: blank
  H11: blank
  H12: blank
` + "```" + `

` + "```asterlab" + `
kind: calculator
id: calc-seed
schema: 1
title: 细胞计数与接种
mode: seeding
plate_ref: plate-1
inputs:
  operation_id: op-seed-plate1
  source_mode: bound
  target_scope: cell_seeded_wells
  target_cells_per_well: 5000
  volume_per_well_ul: 100
  overage_pct: 10
` + "```" + `

` + "```asterlab" + `
kind: calculator
id: calc-ratio
schema: 1
title: 工作液比例配制
mode: ratio_dilution
plate_ref: plate-1
inputs:
  operation_id: op-ratio-plate1
  source_mode: bound
  target_scope: all_occupied_wells
  ratio_denom: 50
  volume_per_target_ul: 100
  overage_pct: 10
` + "```" + `
`
}

func TestRunLifecycle_PreCountStart_DualIndependentRuns_AndDesignIsolation(t *testing.T) {
	designSrc := sampleWave1DesignSource()
	t0 := time.Date(2026, 12, 14, 14, 0, 0, 0, time.UTC)

	// 1. Pre-count Run #1 starts cleanly; seeding op is blocked (NOT the whole Run), ratio op is ready.
	run1, err := StartScientificRun("cell-assay.asterml", designSrc, 1, t0)
	if err != nil {
		t.Fatalf("StartScientificRun #1 pre-count failed: %v", err)
	}
	if len(run1.Operations) != 2 {
		t.Fatalf("expected 2 operations, got %d", len(run1.Operations))
	}
	seedOp1 := run1.Operations[0]
	ratioOp1 := run1.Operations[1]
	if seedOp1.OperationID != "op-seed-plate1" || len(seedOp1.ResolvedWells) != 18 || seedOp1.Status != RunOpBlocked {
		t.Fatalf("expected seeding op blocked pre-count with 18 wells, got %+v", seedOp1)
	}
	if ratioOp1.OperationID != "op-ratio-plate1" || len(ratioOp1.ResolvedWells) != 21 || ratioOp1.Status != RunOpPending {
		t.Fatalf("expected ratio op ready with 21 wells, got %+v", ratioOp1)
	}
	// Attempting to complete blocked seeding op before recording counts MUST fail
	if err := CompleteRunOperation(run1, seedOp1.OperationID, nil, "", t0.Add(time.Minute)); err == nil {
		t.Fatalf("expected CompleteRunOperation on blocked pre-count seeding op to fail")
	}

	// 2. Reject invalid counts cleanly (empty squares, negative count, dilution<=0)
	if err := RecordRunCellCount(run1, seedOp1.OperationID, nil, nil, 2, t0); err == nil {
		t.Fatalf("expected error on empty squares")
	}
	if err := RecordRunCellCount(run1, seedOp1.OperationID, []int{75, -1}, nil, 2, t0); err == nil {
		t.Fatalf("expected error on negative cell count")
	}
	if err := RecordRunCellCount(run1, seedOp1.OperationID, []int{75, 76, 74, 75}, nil, 0, t0); err == nil {
		t.Fatalf("expected error on dilution_factor <= 0")
	}

	// 3. Record Run #1 live counts (1.50e6 cells/mL -> 66.0 uL stock + 1914.0 uL media = 1980.0 uL)
	if err := RecordRunCellCount(run1, seedOp1.OperationID, []int{75, 76, 74, 75}, []int{3, 2, 3, 2}, 2, t0.Add(2*time.Minute)); err != nil {
		t.Fatalf("RecordRunCellCount Run #1 failed: %v", err)
	}
	if run1.Operations[0].Status != RunOpPending || run1.Operations[0].SeedingDerived == nil || run1.Operations[0].SeedingDerived.StockSuspensionUL == nil {
		t.Fatalf("expected unblocked seeding op with computed stock volume, got %+v", run1.Operations[0])
	}
	if math.Abs(*run1.Operations[0].SeedingDerived.StockSuspensionUL-66.0) > 0.05 {
		t.Fatalf("expected 66.0 uL stock for Run #1, got %.3f", *run1.Operations[0].SeedingDerived.StockSuspensionUL)
	}

	// 4. Mark outlier well B4 strictly inside Run #1 & complete seeding op with actual 1950 uL
	if err := ToggleRunOutlierWell(run1, "plate-1", "B4", "pipette bubble", t0.Add(3*time.Minute)); err != nil {
		t.Fatalf("ToggleRunOutlierWell failed: %v", err)
	}
	if ex := run1.ExcludedWellsByPlate["plate-1"]; len(ex) != 0 {
		t.Fatalf("flagged outlier B4 MUST NOT enter ExcludedWellsByPlate, got %v", ex)
	}
	if st, ok := run1.WellStatuses["plate-1"]["B4"]; !ok || !st.Flagged || st.ExcludeFromOps != nil || st.Removed {
		t.Fatalf("expected B4 flagged-only in WellStatuses, got %+v ok=%v", st, ok)
	}
	// Pause -> Complete MUST fail -> Resume -> Complete MUST succeed
	if err := PauseRun(run1, t0.Add(4*time.Minute)); err != nil {
		t.Fatalf("PauseRun failed: %v", err)
	}
	actVol := 1950.0
	if err := CompleteRunOperation(run1, seedOp1.OperationID, &actVol, "actual slightly under", t0.Add(5*time.Minute)); err == nil {
		t.Fatalf("expected CompleteRunOperation to reject paused Run")
	}
	if err := ResumeRun(run1, t0.Add(6*time.Minute)); err != nil {
		t.Fatalf("ResumeRun failed: %v", err)
	}
	if err := CompleteRunOperation(run1, seedOp1.OperationID, &actVol, "actual slightly under", t0.Add(7*time.Minute)); err != nil {
		t.Fatalf("CompleteRunOperation Run #1 failed: %v", err)
	}

	// 5. Start independent Run #2 from the SAME Design -> record 0.80e6 cells/mL -> 123.75 uL stock!
	run2, err := StartScientificRun("cell-assay.asterml", designSrc, 2, t0.Add(time.Hour))
	if err != nil {
		t.Fatalf("StartScientificRun #2 failed: %v", err)
	}
	if len(run2.ExcludedWellsByPlate["plate-1"]) != 0 {
		t.Fatalf("Run #2 MUST NOT inherit Run #1 outlier well B4, got %v", run2.ExcludedWellsByPlate)
	}
	if err := RecordRunCellCount(run2, "op-seed-plate1", []int{40, 40, 40, 40}, nil, 2, t0.Add(62*time.Minute)); err != nil {
		t.Fatalf("RecordRunCellCount Run #2 failed: %v", err)
	}
	if math.Abs(*run2.Operations[0].SeedingDerived.StockSuspensionUL-123.75) > 0.05 {
		t.Fatalf("expected 123.75 uL stock for Run #2, got %.3f", *run2.Operations[0].SeedingDerived.StockSuspensionUL)
	}
	// Run #1 MUST still retain 66.0 uL stock and its outlier well!
	if math.Abs(*run1.Operations[0].SeedingDerived.StockSuspensionUL-66.0) > 0.05 {
		t.Fatalf("Run #2 overwrote Run #1 stock volume: %.3f", *run1.Operations[0].SeedingDerived.StockSuspensionUL)
	}

	// 6. Mutate Design afterwards -> Run #1 frozen recipe & Review summary MUST keep frozen snapshot & flag DesignDiverged
	docMut, _ := Parse(designSrc)
	mutatedDesign, err := docMut.UpdateModule("calc-ratio", map[string]any{
		"inputs": map[string]any{
			"operation_id":         "op-ratio-plate1",
			"source_mode":          "bound",
			"target_scope":         "all_occupied_wells",
			"ratio_denom":          100,
			"volume_per_target_ul": 100,
			"overage_pct":          10,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := CompleteRunOperation(run1, ratioOp1.OperationID, nil, "", t0.Add(9*time.Minute)); err != nil {
		t.Fatalf("CompleteRunOperation ratio op failed: %v", err)
	}
	if err := CompleteRun(run1, t0.Add(10*time.Minute)); err != nil {
		t.Fatalf("CompleteRun with all ops completed failed: %v", err)
	}
	rev1 := BuildRunReviewSummary(run1, mutatedDesign)
	if !rev1.DesignDiverged {
		t.Fatalf("expected DesignDiverged=true after mutating Design")
	}
	if !strings.Contains(rev1.Operations[1].PlannedSummary, "1:50") {
		t.Fatalf("expected frozen Run #1 review to retain 1:50 after Design changed to 1:100, got %q", rev1.Operations[1].PlannedSummary)
	}
	if rev1.Operations[0].DeltaVolumeUL == nil || math.Abs(*rev1.Operations[0].DeltaVolumeUL-(-30.0)) > 0.01 {
		t.Fatalf("expected -30.0 uL delta on Run #1 seeding op, got %+v", rev1.Operations[0].DeltaVolumeUL)
	}
	if err := ReopenRun(run1, t0.Add(11*time.Minute)); err != nil || run1.Status != RunStatusRunning {
		t.Fatalf("expected ReopenRun to return Run #1 to running, status=%s err=%v", run1.Status, err)
	}
	// Flagged-only B4 stays in Run plate context (flagging is decoupled from exclusion)
	frozenDoc1, _ := Parse(run1.FrozenDesignSource)
	runCtx := BuildRunPlateOperationContext(frozenDoc1, run1)
	wsAfterEx, err := coreasterdoc.ResolveOperationTargetInContext(runCtx, coreasterdoc.OperationTargetRef{
		ContainerID: "plate-1",
		OperationID: "op-seed-plate1",
	})
	if err != nil || len(wsAfterEx) != 18 {
		t.Fatalf("expected 18 wells in Run #1 context with B4 flagged-only, got %v err=%v", wsAfterEx, err)
	}
}

func TestRunLifecycle_StrictCompleteSkipTerminateAmendAndReviewLayers(t *testing.T) {
	designSrc := sampleWave1DesignSource()
	t0 := time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)
	run, err := StartScientificRun("cell-assay.asterml", designSrc, 1, t0)
	if err != nil {
		t.Fatalf("StartScientificRun failed: %v", err)
	}
	if run.SchemaVersion != 2 || run.Revision != 1 {
		t.Fatalf("expected schemaVersion=2 revision=1, got %d/%d", run.SchemaVersion, run.Revision)
	}
	if err := CompleteRun(run, t0); err == nil {
		t.Fatalf("expected CompleteRun to reject pending/blocked operations")
	}
	if err := RecordRunCellCount(run, "op-seed-plate1", []int{75, 76, 74, 75}, []int{3, 2, 3, 2}, 2, t0.Add(time.Minute)); err != nil {
		t.Fatalf("RecordRunCellCount failed: %v", err)
	}
	rev := BuildRunReviewSummary(run, "")
	seedRev, ratioRev := rev.Operations[0], rev.Operations[1]
	if strings.Contains(seedRev.PlannedSummary, "66.0") {
		t.Fatalf("PlannedSummary MUST NOT contain post-count 66.0 uL split, got %q", seedRev.PlannedSummary)
	}
	if !strings.Contains(seedRev.PlannedSummary, "待实测") {
		t.Fatalf("expected PlannedSummary to note pending stock concentration, got %q", seedRev.PlannedSummary)
	}
	if !strings.Contains(seedRev.ResolvedSummary, "66.0 µL") {
		t.Fatalf("expected ResolvedSummary to contain 66.0 µL stock split, got %q", seedRev.ResolvedSummary)
	}
	if ratioRev.PlannedSummary != "1:50 · 100.0 µL/孔 · 21 孔" {
		t.Fatalf("unexpected ratio PlannedSummary %q", ratioRev.PlannedSummary)
	}
	if !strings.Contains(ratioRev.ResolvedSummary, "46.2 µL") {
		t.Fatalf("expected ratio ResolvedSummary to contain stock split, got %q", ratioRev.ResolvedSummary)
	}
	actVol := 1950.0
	if err := CompleteRunOperation(run, "op-seed-plate1", &actVol, "", t0.Add(2*time.Minute)); err != nil {
		t.Fatalf("CompleteRunOperation seeding failed: %v", err)
	}
	if err := RecordRunCellCount(run, "op-seed-plate1", []int{75, 76, 74, 75}, nil, 2, t0.Add(3*time.Minute)); err == nil {
		t.Fatalf("expected RecordRunCellCount to reject completed operation")
	}
	if err := CompleteRunOperation(run, "op-seed-plate1", &actVol, "", t0.Add(3*time.Minute)); err == nil {
		t.Fatalf("expected CompleteRunOperation to reject already-completed operation")
	}
	two := 2.0
	ov := RunCellCountOverride{SquareCounts: []int{40, 40, 40, 40}, DilutionFactor: &two}
	if err := AmendRunCellCount(run, "op-seed-plate1", ov, " ", t0.Add(4*time.Minute)); err == nil {
		t.Fatalf("expected AmendRunCellCount to require a reason")
	}
	if err := AmendRunCellCount(run, "op-seed-plate1", ov, "miscounted squares", t0.Add(4*time.Minute)); err != nil {
		t.Fatalf("AmendRunCellCount failed: %v", err)
	}
	seedOp := run.Operations[0]
	if len(seedOp.Amendments) != 1 || seedOp.Amendments[0].Reason != "miscounted squares" {
		t.Fatalf("expected one audited amendment, got %+v", seedOp.Amendments)
	}
	if seedOp.SeedingDerived == nil || seedOp.SeedingDerived.StockSuspensionUL == nil || math.Abs(*seedOp.SeedingDerived.StockSuspensionUL-123.75) > 0.05 {
		t.Fatalf("expected amended stock 123.75 uL, got %+v", seedOp.SeedingDerived)
	}
	if err := CompleteRun(run, t0.Add(5*time.Minute)); err == nil {
		t.Fatalf("expected CompleteRun to reject still-pending ratio op")
	}
	if err := SkipRunOperation(run, "op-ratio-plate1", " ", t0.Add(5*time.Minute)); err == nil {
		t.Fatalf("expected SkipRunOperation to require a reason")
	}
	if err := SkipRunOperation(run, "op-ratio-plate1", "reagent expired", t0.Add(5*time.Minute)); err != nil {
		t.Fatalf("SkipRunOperation failed: %v", err)
	}
	if err := CompleteRun(run, t0.Add(6*time.Minute)); err != nil {
		t.Fatalf("CompleteRun with completed+skipped ops failed: %v", err)
	}
	rev2 := BuildRunReviewSummary(run, "")
	if rev2.Operations[0].AmendmentCount != 1 {
		t.Fatalf("expected AmendmentCount=1 in review, got %+v", rev2.Operations[0])
	}
	if rev2.Operations[1].ActualSummary != "已跳过（reagent expired）" || rev2.Operations[1].SkipReason != "reagent expired" {
		t.Fatalf("unexpected skipped review row, got %+v", rev2.Operations[1])
	}
	run2, err := StartScientificRun("cell-assay.asterml", designSrc, 2, t0)
	if err != nil {
		t.Fatal(err)
	}
	if err := TerminateRun(run2, " ", t0); err == nil {
		t.Fatalf("expected TerminateRun to require a reason")
	}
	if err := TerminateRun(run2, "contamination", t0.Add(time.Minute)); err != nil || run2.Status != RunStatusTerminated || run2.TerminatedAt == nil {
		t.Fatalf("TerminateRun failed: status=%s err=%v", run2.Status, err)
	}
	if BuildRunReviewSummary(run2, "").TerminationReason != "contamination" {
		t.Fatalf("expected termination reason in review summary")
	}
	if err := ReopenRun(run2, t0.Add(2*time.Minute)); err != nil || run2.Status != RunStatusRunning || run2.TerminatedAt != nil {
		t.Fatalf("expected ReopenRun to restore running terminated run, status=%s err=%v", run2.Status, err)
	}
}

func TestRunLifecycle_InsufficientStockFromDesignBlocks(t *testing.T) {
	src := strings.Replace(sampleWave1DesignSource(), "overage_pct: 10", "overage_pct: 10\n  available_stock_volume_ul: 100", 1)
	t0 := time.Date(2026, 12, 14, 16, 0, 0, 0, time.UTC)
	run, err := StartScientificRun("stock.asterml", src, 1, t0)
	if err != nil {
		t.Fatal(err)
	}
	if err := RecordRunCellCount(run, "op-seed-plate1", []int{40, 40, 40, 40}, nil, 2, t0); err != nil {
		t.Fatalf("RecordRunCellCount failed: %v", err)
	}
	if run.Operations[0].Status != RunOpBlocked || run.Operations[0].BlockReason == "" {
		t.Fatalf("expected insufficient-stock blocked op (123.75 > 100 uL), got %+v", run.Operations[0])
	}
	avail := 200.0
	two := 2.0
	ov := RunCellCountOverride{SquareCounts: []int{40, 40, 40, 40}, DilutionFactor: &two, AvailableStockVolumeUL: &avail}
	if err := RecordRunCellCountWithOverride(run, "op-seed-plate1", ov, t0.Add(time.Minute)); err != nil {
		t.Fatalf("RecordRunCellCountWithOverride failed: %v", err)
	}
	if run.Operations[0].Status != RunOpPending {
		t.Fatalf("expected op unblocked after stock override, got %+v", run.Operations[0])
	}
}

func TestRunLifecycle_WellStatusDecoupling(t *testing.T) {
	t0 := time.Date(2026, 12, 14, 17, 0, 0, 0, time.UTC)
	run, err := StartScientificRun("cell-assay.asterml", sampleWave1DesignSource(), 1, t0)
	if err != nil {
		t.Fatal(err)
	}
	frozenDoc, _ := Parse(run.FrozenDesignSource)
	resolveN := func(opID string) int {
		ctx := BuildRunPlateOperationContext(frozenDoc, run)
		ws, rErr := coreasterdoc.ResolveOperationTargetInContext(ctx, coreasterdoc.OperationTargetRef{ContainerID: "plate-1", OperationID: opID})
		if rErr != nil {
			t.Fatalf("resolve %s failed: %v", opID, rErr)
		}
		return len(ws)
	}
	if err := SetRunWellStatus(run, "plate-1", "B4", RunWellStatusRecord{Flagged: true, FlagReason: "bubble"}, t0); err != nil {
		t.Fatal(err)
	}
	if resolveN("op-seed-plate1") != 18 || len(run.ExcludedWellsByPlate["plate-1"]) != 0 {
		t.Fatalf("flagged well must stay resolvable and unexcluded, seedN=%d excluded=%v", resolveN("op-seed-plate1"), run.ExcludedWellsByPlate)
	}
	if err := SetRunWellStatus(run, "plate-1", "C2", RunWellStatusRecord{ExcludeFromOps: []string{"op-seed-plate1"}, ExcludeFromAnalysis: true}, t0); err != nil {
		t.Fatal(err)
	}
	if resolveN("op-seed-plate1") != 17 || resolveN("op-ratio-plate1") != 21 {
		t.Fatalf("op-specific exclusion wrong: seed=%d ratio=%d", resolveN("op-seed-plate1"), resolveN("op-ratio-plate1"))
	}
	rev := BuildRunReviewSummary(run, "")
	if len(rev.FlaggedWellsByPlate["plate-1"]) != 1 || rev.FlaggedWellsByPlate["plate-1"][0] != "B4" {
		t.Fatalf("expected flagged B4 in review, got %v", rev.FlaggedWellsByPlate)
	}
	if len(rev.OpExcludedWellsByOp["op-seed-plate1"]) != 1 || len(rev.AnalysisExcludedWellsByPlate["plate-1"]) != 1 {
		t.Fatalf("expected decoupled op/analysis exclusions, got op=%v analysis=%v", rev.OpExcludedWellsByOp, rev.AnalysisExcludedWellsByPlate)
	}
	if err := SetRunWellStatus(run, "plate-1", "B5", RunWellStatusRecord{Removed: true}, t0); err != nil {
		t.Fatal(err)
	}
	if resolveN("op-seed-plate1") != 16 || resolveN("op-ratio-plate1") != 20 {
		t.Fatalf("removed well must leave all ops: seed=%d ratio=%d", resolveN("op-seed-plate1"), resolveN("op-ratio-plate1"))
	}
}

func TestRunLifecycle_MixedWorkflowExtraction(t *testing.T) {
	src := "---\ntitle: Mixed Workflow\n---\n\n#@ 准备步骤\n- [ ] 洗板\n- [ ] 加样\n\n" +
		"```asterlab\nkind: timer\nid: tm-1\nschema: 1\ntitle: 孵育\nmode: countdown\nstatus: idle\nduration:\n  value: 10\n  unit: min\n```\n\n" +
		"```asterlab\nkind: data_table\nid: dt-1\nschema: 1\ntitle: OD读数\ncolumns:\n  - {key: well, label: 孔位, value_kind: text}\n  - {key: od450, label: 吸光度, value_kind: number, unit: AU}\nrows:\n  - {well: A1, od450: 1.0}\n  - {well: B1, od450: 0.5}\n```\n\n" +
		"#@ 配液步骤\n\n" +
		"```asterlab\nkind: calculator\nid: calc-ratio-1\nschema: 1\ntitle: 工作液\nmode: ratio_dilution\ninputs:\n  source_mode: manual\n  target_well_count: 21\n  ratio_denom: 50\n  volume_per_target_ul: 100\n  overage_pct: 10\n```\n\n" +
		"#@ 收尾步骤\n- [ ] 记录结果\n"
	t0 := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
	run, err := StartScientificRun("mixed.asterml", src, 1, t0)
	if err != nil {
		t.Fatalf("StartScientificRun mixed failed: %v", err)
	}
	var kinds []string
	for _, op := range run.Operations {
		kinds = append(kinds, op.Kind)
	}
	if strings.Join(kinds, ",") != "timer,data_table,ratio_dilution,step" {
		t.Fatalf("expected unified kinds timer,data_table,ratio_dilution,step got %v (%+v)", kinds, run.Operations)
	}
	timerOp := run.Operations[0]
	if timerOp.StepNumber != "1" || len(timerOp.CheckItems) != 2 || timerOp.Timer == nil || timerOp.Timer.PlannedSec != 600 {
		t.Fatalf("unexpected timer op: %+v timer=%+v", timerOp, timerOp.Timer)
	}
	if len(run.Operations[1].CheckItems) != 0 || run.Operations[1].Readout == nil || run.Operations[1].Readout.RecordedRows != 2 {
		t.Fatalf("unexpected data_table op: %+v", run.Operations[1])
	}
	if run.Operations[2].StepNumber != "2" || run.Operations[2].Status != RunOpPending {
		t.Fatalf("unexpected ratio op inside step 2: %+v", run.Operations[2])
	}
	if err := ToggleRunChecklistItem(run, timerOp.OperationID, timerOp.CheckItems[0].ID, t0.Add(time.Minute)); err != nil {
		t.Fatalf("ToggleRunChecklistItem failed: %v", err)
	}
	if !run.Operations[0].CheckItems[0].Checked {
		t.Fatalf("expected checklist item toggled checked, got %+v", run.Operations[0].CheckItems)
	}
	rev := BuildRunReviewSummary(run, "")
	if rev.Operations[0].PlannedSummary != "计划时长 10 分钟" || rev.Operations[3].ResolvedSummary != "完成核对 0/1" {
		t.Fatalf("unexpected mixed review rows: %+v / %+v", rev.Operations[0], rev.Operations[3])
	}
}

func wave1ReadoutDesignSource() string {
	return "---\ntitle: Readout Assay\n---\n\n" +
		"```asterlab\nkind: group_table\nid: grp-1\nschema: 1\nrows:\n  - {id: ctrl, name: Control, role: control, independent_n: 2, technical_repeats: 3}\n  - {id: drug, name: Drug A, role: treatment, independent_n: 4, technical_repeats: 3}\n  - {id: blank, name: Blank, role: blank, independent_n: 1, technical_repeats: 3}\n```\n\n" +
		"```asterlab\nkind: plate\nid: plate-1\nschema: 1\nformat: 96\ntitle: Main Plate\ngroups:\n  ctrl: [B2, B3, B4, B5, B6, B7]\n  drug: [B8, B9, B10, B11, C2, C3, C4, C5, C6, C7, C8, C9]\n  blank: [H10, H11, H12]\nroles:\n  B2: vehicle\n  B3: vehicle\n  B4: vehicle\n  B5: vehicle\n  B6: vehicle\n  B7: vehicle\n  B8: sample\n  B9: sample\n  B10: sample\n  B11: sample\n  C2: sample\n  C3: sample\n  C4: sample\n  C5: sample\n  C6: sample\n  C7: sample\n  C8: sample\n  C9: sample\n  H10: blank\n  H11: blank\n  H12: blank\nsamples:\n  B2: ctrl-1\n  B3: ctrl-1\n  B4: ctrl-1\n  B5: ctrl-2\n  B6: ctrl-2\n  B7: ctrl-2\n  B8: drug-1\n  B9: drug-1\n  B10: drug-1\n  B11: drug-2\n  C2: drug-2\n  C3: drug-2\n  C4: drug-3\n  C5: drug-3\n  C6: drug-3\n  C7: drug-4\n  C8: drug-4\n  C9: drug-4\n```\n\n" +
		"```asterlab\nkind: data_table\nid: dt-1\nschema: 1\ntitle: OD读数\ncolumns:\n  - {key: well, label: 孔位, value_kind: text}\n  - {key: od450, label: 吸光度, value_kind: number, unit: AU}\nrows:\n  - {well: B2, od450: 1.0}\n```\n"
}

func wave1CCK8CSV() []byte {
	lines := []string{
		",1,2,3,4,5,6,7,8,9,10,11,12",
		"A,,,,,,,,,,,,",
		"B,,1.0,9.9,1.2,0.9,1.1,1.0,0.5,0.55,0.5,0.6,,",
		"C,,,,0.55,0.5,0.6,0.45,0.5,0.55,0.5,,",
		"H,,,,,,,,,0.05,0.05,0.05",
	}
	return []byte(strings.Join(lines, "\n"))
}

func TestWave1Closure_AvailableStockPersistenceRecomputeAndStructuredAmendments(t *testing.T) {
	t0 := time.Date(2026, 12, 14, 19, 0, 0, 0, time.UTC)
	run, err := StartScientificRun("cell-assay.asterml", sampleWave1DesignSource(), 1, t0)
	if err != nil {
		t.Fatal(err)
	}
	avail := 500.0
	two := 2.0
	ov := RunCellCountOverride{SquareCounts: []int{75, 76, 74, 75}, DeadCounts: []int{3, 2, 3, 2}, DilutionFactor: &two, AvailableStockVolumeUL: &avail}
	if err := RecordRunCellCountWithOverride(run, "op-seed-plate1", ov, t0); err != nil {
		t.Fatal(err)
	}
	cc := run.Operations[0].CellCount
	if cc == nil || cc.AvailableStockVolumeUL == nil || math.Abs(*cc.AvailableStockVolumeUL-500) > 0.001 {
		t.Fatalf("AvailableStockVolumeUL not persisted: %+v", cc)
	}
	if cc.MinViabilityWarnPct == nil || cc.MinPipetteWarnUL == nil {
		t.Fatalf("warning thresholds not persisted: %+v", cc)
	}
	if v, ok := run.Operations[0].ActualInputs["availableStockVolumeUL"]; !ok {
		t.Fatalf("ActualInputs missing availableStockVolumeUL: %+v", run.Operations[0].ActualInputs)
	} else if fv, _ := v.(float64); math.Abs(fv-500) > 0.001 {
		t.Fatalf("ActualInputs avail=%v", v)
	}
	if err := RecomputeAndVerifyRun(run); err != nil {
		t.Fatalf("RecomputeAndVerifyRun round-trip failed: %v", err)
	}
	// Amend without avail override must carry persisted avail forward.
	ov2 := RunCellCountOverride{SquareCounts: []int{40, 40, 40, 40}, DilutionFactor: &two}
	if err := AmendRunCellCount(run, "op-seed-plate1", ov2, "miscounted", t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	am := run.Operations[0].Amendments[len(run.Operations[0].Amendments)-1]
	if am.BeforeData == nil || am.AfterData == nil {
		t.Fatalf("structured Before/AfterData missing: %+v", am)
	}
	if got, _ := am.AfterData["availableStockVolumeUL"].(float64); math.Abs(got-500) > 0.001 {
		t.Fatalf("avail not carried in AfterData: %+v", am.AfterData)
	}
	if run.Operations[0].CellCount.AvailableStockVolumeUL == nil || math.Abs(*run.Operations[0].CellCount.AvailableStockVolumeUL-500) > 0.001 {
		t.Fatalf("avail not carried on CellCount: %+v", run.Operations[0].CellCount)
	}
	if err := RecomputeAndVerifyRun(run); err != nil {
		t.Fatalf("RecomputeAndVerifyRun after amend failed: %v", err)
	}
	// Mismatch detection.
	bad := 999.0
	run.Operations[0].SeedingDerived.StockSuspensionUL = &bad
	if err := RecomputeAndVerifyRun(run); err == nil {
		t.Fatalf("expected mismatch detection after tampering SeedingDerived")
	}
}

func TestWave1Closure_ReadoutImportExportAmendAndStructuredAmendments(t *testing.T) {
	t0 := time.Date(2026, 12, 14, 20, 0, 0, 0, time.UTC)
	run, err := StartScientificRun("readout.asterml", wave1ReadoutDesignSource(), 3, t0)
	if err != nil {
		t.Fatal(err)
	}
	if err := SetRunWellStatus(run, "plate-1", "B3", RunWellStatusRecord{ExcludeFromAnalysis: true}, t0); err != nil {
		t.Fatal(err)
	}
	raw := wave1CCK8CSV()
	preview, err := PreviewRunPlateReadout(run, "dt-1", "plate-1", "cck8.csv", raw, labioPlateOpts())
	if err != nil {
		t.Fatal(err)
	}
	if preview.MatchedWells == 0 || len(preview.Rows) == 0 {
		t.Fatalf("preview empty: %+v", preview)
	}
	foundB2 := false
	for _, r := range preview.Rows {
		if r.Well == "B2" && r.GroupID == "ctrl" && r.SampleID == "ctrl-1" {
			foundB2 = true
		}
	}
	if !foundB2 {
		t.Fatalf("preview B2 binding wrong: %+v", preview.Rows)
	}
	if run.Operations[0].Readout != nil && len(run.Operations[0].Readout.Rows) > 0 {
		t.Fatalf("preview must not mutate run")
	}
	if err := ImportRunPlateReadout(run, "dt-1", "plate-1", "cck8.csv", raw, labioPlateOpts(), t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	op := run.Operations[0]
	if op.Status != RunOpCompleted || op.Readout == nil || op.Readout.ManualSummaryOnly {
		t.Fatalf("import did not complete with raw rows: %+v readout=%+v", op.Status, op.Readout)
	}
	if op.Readout.SourceSHA256 == "" || op.Readout.PlateID != "plate-1" || len(op.Readout.Rows) == 0 {
		t.Fatalf("import metadata missing: %+v", op.Readout)
	}
	boundCtrl := 0
	excludedB3 := false
	for _, r := range op.Readout.Rows {
		if r.Well == "B2" && r.GroupID == "ctrl" && r.SampleID == "ctrl-1" {
			boundCtrl++
		}
		if r.Well == "B3" && r.Excluded {
			excludedB3 = true
		}
	}
	if boundCtrl == 0 || !excludedB3 {
		t.Fatalf("well binding/exclusion wrong rows=%+v", op.Readout.Rows)
	}
	if op.Readout.AnalysisSummary != nil {
		t.Fatalf("generic plate import must not auto-run CCK8 summary, got %+v", op.Readout.AnalysisSummary)
	}
	rec, err := RunCCK8Analysis(run, RunAnalysisBinding{
		OperationID:  "dt-1",
		Metric:       "value",
		ControlGroup: "ctrl",
		BlankMode:    "group",
		BlankGroup:   "blank",
	}, t0.Add(time.Minute))
	if err != nil {
		t.Fatalf("explicit RunCCK8Analysis failed: %v", err)
	}
	if rec.CCK8 == nil || rec.CCK8.ControlGroup != "ctrl" || rec.CCK8.BlankMode != "group" {
		t.Fatalf("CCK8 summary missing or wrong control/blank: %+v", rec.CCK8)
	}
	hasCtrl := false
	for _, g := range rec.CCK8.Groups {
		if g.Group == "ctrl" {
			hasCtrl = true
			// B3 excluded: ctrl WellN = 5 valid wells
			if g.WellN != 5 || g.UnitN == 0 {
				t.Fatalf("ctrl expected WellN=5 (B3 excluded) and UnitN>0, got UnitN=%d WellN=%d", g.UnitN, g.WellN)
			}
		}
		if g.Group == "blank" {
			t.Fatalf("blank group must not enter CCK8 summary: %+v", g)
		}
	}
	if !hasCtrl {
		t.Fatalf("ctrl group missing in summary: %+v", rec.CCK8.Groups)
	}
	csvOut, err := ExportRunTidyCSV(run, "dt-1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(csvOut), "ctrl-1") || !strings.Contains(string(csvOut), "source_sha256") || !strings.Contains(string(csvOut), op.Readout.SourceSHA256) {
		t.Fatalf("tidy CSV missing binding/provenance: %s", string(csvOut))
	}
	// Post-completion direct writes rejected.
	if err := ImportRunPlateReadout(run, "dt-1", "plate-1", "cck8.csv", raw, labioPlateOpts(), t0.Add(2*time.Minute)); err == nil || !strings.Contains(err.Error(), "AmendRunReadout") {
		t.Fatalf("expected post-completion import rejection with Amend hint, got %v", err)
	}
	if err := RecordRunReadout(run, "dt-1", 3, "late", t0.Add(2*time.Minute)); err == nil {
		t.Fatalf("expected RecordRunReadout rejection on completed op")
	}
	// Amend with structured data.
	if err := AmendRunReadout(run, "dt-1", "plate-1", "cck8-v2.csv", raw, labioPlateOpts(), "corrected file", "reader re-export", t0.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	op = run.Operations[0]
	last := op.Amendments[len(op.Amendments)-1]
	if last.BeforeData == nil || last.AfterData == nil || last.BeforeData["sourceFileName"] != "cck8.csv" || last.AfterData["sourceFileName"] != "cck8-v2.csv" {
		t.Fatalf("AmendRunReadout structured data wrong: %+v", last)
	}
	if _, err := ExportRunTidyCSV(run, ""); err != nil {
		t.Fatal(err)
	}
}

func TestWave1Closure_TimerAmendAndPostCompletionRejection(t *testing.T) {
	t0 := time.Date(2026, 12, 14, 21, 0, 0, 0, time.UTC)
	src := "---\ntitle: Timer Test\n---\n\n#@ 步骤一\n- [ ] 准备\n\n```asterlab\nkind: timer\nid: tm-1\nschema: 1\ntitle: 孵育\nmode: countdown\nstatus: idle\nduration:\n  value: 10\n  unit: min\n```\n"
	run, err := StartScientificRun("timer.asterml", src, 1, t0)
	if err != nil {
		t.Fatal(err)
	}
	opID := run.Operations[0].OperationID
	if err := RecordRunTimerActual(run, opID, 600, "", t0); err != nil {
		t.Fatal(err)
	}
	if err := CompleteRunOperation(run, opID, nil, "", t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := RecordRunTimerActual(run, opID, 601, "", t0.Add(2*time.Minute)); err == nil {
		t.Fatalf("expected timer post-completion rejection")
	}
	if err := AmendRunTimerActual(run, opID, 605, "re-timed", " ", t0.Add(2*time.Minute)); err == nil {
		t.Fatalf("expected AmendRunTimerActual to require reason")
	}
	if err := AmendRunTimerActual(run, opID, 605, "re-timed", "stopwatch drift", t0.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	last := run.Operations[0].Amendments[len(run.Operations[0].Amendments)-1]
	if last.BeforeData == nil || last.AfterData == nil {
		t.Fatalf("timer structured data missing: %+v", last)
	}
	if got, _ := last.BeforeData["actualSec"].(int); got != 600 {
		t.Fatalf("timer BeforeData actualSec=%v want 600", last.BeforeData["actualSec"])
	}
	if got, _ := last.AfterData["actualSec"].(int); got != 605 {
		t.Fatalf("timer AfterData actualSec=%v want 605", last.AfterData["actualSec"])
	}
	// AmendRunOperationActual structured data.
	if err := AmendRunOperationActual(run, opID, ActualMeasured, nil, "note2", "fix note", t0.Add(4*time.Minute)); err != nil {
		t.Fatal(err)
	}
	last = run.Operations[0].Amendments[len(run.Operations[0].Amendments)-1]
	if last.BeforeData == nil || last.AfterData == nil {
		t.Fatalf("operation actual structured data missing: %+v", last)
	}
}

func TestWave1Closure_RequiredChecklistBlocksAndDeviation(t *testing.T) {
	t0 := time.Date(2026, 12, 14, 22, 0, 0, 0, time.UTC)
	src := "---\ntitle: Required Test\n---\n\n#@ 步骤一\n- [ ] [!] 洗手并佩戴手套\n- [ ] 更换耗材 (必需)\n\n```asterlab\nkind: timer\nid: tm-1\nschema: 1\ntitle: 孵育\nmode: countdown\nstatus: idle\nduration:\n  value: 5\n  unit: min\n```\n"
	run, err := StartScientificRun("req.asterml", src, 1, t0)
	if err != nil {
		t.Fatal(err)
	}
	op := &run.Operations[0]
	if len(op.CheckItems) != 2 || !op.CheckItems[0].Required || !op.CheckItems[1].Required {
		t.Fatalf("required flags not extracted: %+v", op.CheckItems)
	}
	if err := CompleteRunOperation(run, op.OperationID, nil, "", t0); err == nil || !strings.Contains(err.Error(), "必需检查项") {
		t.Fatalf("expected required checklist block, got %v", err)
	}
	if err := CompleteRunOperation(run, op.OperationID, nil, "耗材已更换但未勾选", t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, d := range run.Deviations {
		if d.Kind == "unchecked_required_checklist" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected unchecked_required_checklist deviation: %+v", run.Deviations)
	}
}

func TestWave1Closure_BlankGroupNoSciUnit02(t *testing.T) {
	src := "---\ntitle: Blank Test\n---\n\n" +
		"```asterlab\nkind: group_table\nid: grp-1\nschema: 1\nrows:\n  - {id: ctrl, name: Control, role: control, independent_n: 2, technical_repeats: 3}\n  - {id: blank, name: Blank, role: blank, independent_n: 1, technical_repeats: 3}\n```\n\n" +
		"```asterlab\nkind: plate\nid: plate-1\nschema: 1\nformat: 96\ntitle: Plate\ngroups:\n  ctrl: [B2, B3, B4, B5, B6, B7]\n  blank: [H10, H11, H12]\nsamples:\n  B2: ctrl-1\n  B3: ctrl-1\n  B4: ctrl-1\n  B5: ctrl-2\n  B6: ctrl-2\n  B7: ctrl-2\n  H10: blank-1\n  H11: blank-2\n  H12: blank-3\n```\n"
	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range DiagnoseDocument(doc, nil) {
		if d.Code == "SCI-UNIT-02" {
			t.Fatalf("blank group must not fire SCI-UNIT-02, got %+v", d)
		}
	}
}

func TestRunLifecycle_BrokenOperationAndEmptyTargetBlockOnlyThatOp(t *testing.T) {
	src := `---
title: Broken Op Test
---

` + "```asterlab" + `
kind: plate
id: plate-empty
schema: 1
format: 96
groups: {}
` + "```" + `

` + "```asterlab" + `
kind: calculator
id: calc-empty
schema: 1
mode: ratio_dilution
plate_ref: plate-empty
inputs:
  source_mode: bound
  target_scope: all_occupied_wells
  ratio_denom: 20
` + "```" + `
`
	run, err := StartScientificRun("broken.asterml", src, 1, time.Now())
	if err != nil {
		t.Fatalf("StartScientificRun should succeed even when individual op has 0 wells, got %v", err)
	}
	if len(run.Operations) != 1 || run.Operations[0].Status != RunOpBlocked {
		t.Fatalf("expected operation-level RunOpBlocked for empty target set, got %+v", run.Operations)
	}
}
