package asterdoc

import (
	"math"
	"strings"
	"testing"
	"time"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
)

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
	if ex := run1.ExcludedWellsByPlate["plate-1"]; len(ex) != 1 || ex[0] != "B4" {
		t.Fatalf("expected B4 in ExcludedWellsByPlate, got %v", ex)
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
	_ = CompleteRun(run1, t0.Add(10*time.Minute))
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
	// Run plate context isolates Run #1 outlier well B4
	frozenDoc1, _ := Parse(run1.FrozenDesignSource)
	runCtx := BuildRunPlateOperationContext(frozenDoc1, run1)
	wsAfterEx, err := coreasterdoc.ResolveOperationTargetInContext(runCtx, coreasterdoc.OperationTargetRef{
		ContainerID: "plate-1",
		OperationID: "op-seed-plate1",
	})
	if err != nil || len(wsAfterEx) != 17 {
		t.Fatalf("expected 17 remaining wells in Run #1 context after B4 excluded, got %v err=%v", wsAfterEx, err)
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
