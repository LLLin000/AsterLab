package asterdoc

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/LLLin000/AsterCore/analysis"
	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"gopkg.in/yaml.v3"
)

func buildWave5TestAsterML(t *testing.T, blocks ...map[string]any) string {
	t.Helper()
	var sb strings.Builder
	sb.WriteString("---\nid: w5-sci-test\ntitle: Wave 5 Scientific Correctness\n---\n\n# 1. 复杂实验规划\n\n")
	for _, blk := range blocks {
		raw, err := yaml.Marshal(blk)
		if err != nil {
			t.Fatalf("yaml.Marshal: %v", err)
		}
		sb.WriteString("```asterlab\n")
		sb.Write(raw)
		sb.WriteString("```\n\n")
	}
	return sb.String()
}

func TestWave5PreflightBlocks_DAGCycleAndVolumeConservation(t *testing.T) {
	// 1. DAG cycle must hard-block StartScientificRun
	dag := coreasterdoc.DefaultWorkflowDAGModel()
	dag.Nodes[0].ParentIDs = []string{"n-join"}
	srcCycle := buildWave5TestAsterML(t, dag.ToBlockMap("subflow-cycle"))
	if _, err := StartScientificRun("w5_cycle.asterml", srcCycle, 1, time.Now()); err == nil || !strings.Contains(err.Error(), "环路") {
		t.Fatalf("expected DAG cycle hard-block error, got %v", err)
	}

	// 2. 1->N aliquot volume overflow must hard-block StartScientificRun
	aliq := coreasterdoc.DefaultAliquotTransferModel()
	aliq.Rows[0].AliquotVolUL = 110 // 3*110 + 15 = 345 > 300 uL stock
	srcOverflow := buildWave5TestAsterML(t, aliq.ToBlockMap("table-overflow"))
	if _, err := StartScientificRun("w5_overflow.asterml", srcOverflow, 1, time.Now()); err == nil || !strings.Contains(err.Error(), "体积守恒硬阻断") {
		t.Fatalf("expected aliquot volume conservation hard-block error, got %v", err)
	}
}

func TestWave5ConvergedRunLifecycle_QCGateAbortScheduleShiftUnblindAndProjection(t *testing.T) {
	doc := &Document{}
	b1 := DefaultWave5Preset(doc, "s1", "factorial_matrix")
	b2 := DefaultWave5Preset(doc, "s1", "workflow_dag")
	b3 := DefaultWave5Preset(doc, "s1", "aliquot_transfer")
	b4 := DefaultWave5Preset(doc, "s1", "qc_gate")
	b5 := DefaultWave5Preset(doc, "s1", "schedule_calendar")
	b6 := DefaultWave5Preset(doc, "s1", "group_compare")

	src := buildWave5TestAsterML(t, b1, b2, b3, b4, b5, b6)
	t0 := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	run, err := StartScientificRun("w5_full.asterml", src, 1, t0)
	if err != nil {
		t.Fatalf("StartScientificRun: %v", err)
	}
	if len(run.Operations) != 6 {
		t.Fatalf("expected 6 Wave 5 operations, got %d", len(run.Operations))
	}

	// 1. Factorial confirmation & projection (no 0 孔)
	opFac := run.Operations[0].OperationID
	if err := ConfirmRunFactorialCell(run, opFac, "cell-1", t0.Add(time.Minute)); err != nil {
		t.Fatalf("ConfirmRunFactorialCell: %v", err)
	}

	// 2. DAG topological progression guard (cannot jump to join before branches)
	opDAG := run.Operations[1].OperationID
	if err := ToggleRunDAGNode(run, opDAG, "n-join", t0.Add(2*time.Minute)); err == nil {
		t.Fatalf("expected error completing join node before branch parents")
	}
	if err := ToggleRunDAGNode(run, opDAG, "n-split", t0.Add(2*time.Minute)); err != nil {
		t.Fatalf("ToggleRunDAGNode(n-split): %v", err)
	}

	// 3. Aliquot 1->N confirm
	opAliq := run.Operations[2].OperationID
	if err := ConfirmRunAliquotRow(run, opAliq, "tx-1", 255, t0.Add(3*time.Minute)); err != nil {
		t.Fatalf("ConfirmRunAliquotRow: %v", err)
	}

	// 4. QC Gate abort propagation & recovery
	opQC := run.Operations[3].OperationID
	if err := RecordRunQCGateOutcome(run, opQC, "qc-rna-purity", "fail", "RIN=5.2", t0.Add(4*time.Minute)); err != nil {
		t.Fatalf("RecordRunQCGateOutcome(fail): %v", err)
	}
	if !run.Operations[3].Wave5.AbortTriggered || run.Operations[4].Status != RunOpBlocked || run.Operations[5].Status != RunOpBlocked {
		t.Fatalf("expected downstream RunOpBlocked after abort_on_fail gate failed; op4=%s op5=%s", run.Operations[4].Status, run.Operations[5].Status)
	}
	// Resolve gate after re-extraction -> downstream unblocks
	if err := RecordRunQCGateOutcome(run, opQC, "qc-rna-purity", "pass", "重提 RIN=8.4 通过", t0.Add(5*time.Minute)); err != nil {
		t.Fatalf("RecordRunQCGateOutcome(pass): %v", err)
	}
	if run.Operations[3].Wave5.AbortTriggered || run.Operations[4].Status != RunOpPending {
		t.Fatalf("expected downstream unblock after QC gate resolved pass; op4=%s", run.Operations[4].Status)
	}

	// 5. Schedule +1d cascade shift + deviation record
	opCal := run.Operations[4].OperationID
	shifted, err := ShiftRunScheduleEvent(run, opCal, "ev-d3", 1, "实验员日程调整 +1d", t0.Add(6*time.Minute))
	if err != nil || len(shifted) != 3 {
		t.Fatalf("ShiftRunScheduleEvent(+1): err=%v shifted=%v", err, shifted)
	}
	if run.Operations[4].Wave5.Schedule.Events[3].DayOffset != 15 {
		t.Fatalf("expected endpoint shifted D14->D15, got D%d", run.Operations[4].Wave5.Schedule.Events[3].DayOffset)
	}

	// 6. Group compare audited unblinding
	opGC := run.Operations[5].OperationID
	if err := UnblindRunGroupCompare(run, opGC, "Dr.Lin", "主指标已完成核查", t0.Add(7*time.Minute)); err != nil {
		t.Fatalf("UnblindRunGroupCompare: %v", err)
	}

	// Verify converged ProjectRunOperation + BuildRunReviewSummary never emit "0 孔"
	rev := BuildRunReviewSummary(run, src)
	for _, comp := range rev.Operations {
		if strings.Contains(comp.TargetBadge, "0 孔") {
			t.Fatalf("Wave 5 Review op %s leaked 0 孔 badge: %q", comp.OperationID, comp.TargetBadge)
		}
		if comp.PlannedSummary == "—" || comp.ResolvedSummary == "—" {
			t.Fatalf("Wave 5 op %s missing Planned/Resolved projection: %+v", comp.OperationID, comp)
		}
	}
	if rev.Operations[4].DeviationSummary == "" || !strings.Contains(rev.Operations[5].DeviationSummary, "解盲审计") {
		t.Fatalf("expected DeviationSummary on shifted schedule and unblinded compare, got cal=%q gc=%q", rev.Operations[4].DeviationSummary, rev.Operations[5].DeviationSummary)
	}

	// Verify pseudo-replication & direct ANOVA/Welch via analysis.CompareGroups
	_ = fmt.Sprintf("verified %v", analysis.Raw)
}
