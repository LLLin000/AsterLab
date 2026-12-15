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

func TestWave5PreflightBlocks_DAGCycleVolumeConservationAndDanglingRefs(t *testing.T) {
	// 1. DAG cycle must hard-block StartScientificRun
	dag := coreasterdoc.DefaultWorkflowDAGModel()
	dag.Nodes[0].ParentIDs = []string{"n-join"}
	for i := range dag.Nodes {
		dag.Nodes[i].TransferRef = ""
	}
	srcCycle := buildWave5TestAsterML(t, dag.ToBlockMap("subflow-cycle"))
	if _, err := StartScientificRun("w5_cycle.asterml", srcCycle, 1, time.Now()); err == nil || !strings.Contains(err.Error(), "环路") {
		t.Fatalf("expected DAG cycle hard-block error, got %v", err)
	}

	// 2. 1->N aliquot volume overflow must hard-block StartScientificRun
	aliq := coreasterdoc.DefaultAliquotTransferModel()
	aliq.SourceRef = ""
	aliq.Rows[0].AliquotVolUL = 110 // 3*110 + 15 = 345 > 300 uL stock
	srcOverflow := buildWave5TestAsterML(t, aliq.ToBlockMap("table-overflow"))
	if _, err := StartScientificRun("w5_overflow.asterml", srcOverflow, 1, time.Now()); err == nil || !strings.Contains(err.Error(), "体积守恒硬阻断") {
		t.Fatalf("expected aliquot volume conservation hard-block error, got %v", err)
	}

	// 3. Dangling source_ref or transfer_ref must fail preflight
	dangling := coreasterdoc.DefaultAliquotTransferModel()
	dangling.SourceRef = "nonexistent-module-id"
	srcDangle := buildWave5TestAsterML(t, dangling.ToBlockMap("table-dangle"))
	if _, err := StartScientificRun("w5_dangle.asterml", srcDangle, 1, time.Now()); err == nil || !strings.Contains(err.Error(), "不存在的上游模块") {
		t.Fatalf("expected dangling source_ref error, got %v", err)
	}
}

func TestWave5NegativeCompletionGatesAndGuards(t *testing.T) {
	blocks := ExampleWave5LinkedWorkflowBlocks("s1")
	src := buildWave5TestAsterML(t, blocks...)
	t0 := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	run, err := StartScientificRun("w5_gates.asterml", src, 1, t0)
	if err != nil {
		t.Fatalf("StartScientificRun: %v", err)
	}
	// Indices in ExampleWave5LinkedWorkflowBlocks:
	// 0: s1-factorial, 1: s1-aliquot, 2: s1-dag, 3: s1-qcgate, 4: s1-schedule, 5: s1-compare
	opFac := run.Operations[0].OperationID
	opAliq := run.Operations[1].OperationID
	opDAG := run.Operations[2].OperationID
	opQC := run.Operations[3].OperationID
	opCal := run.Operations[4].OperationID
	opGC := run.Operations[5].OperationID

	// 1. Unknown CellID must fail
	if err := ConfirmRunFactorialCell(run, opFac, "cell-999", t0.Add(time.Minute)); err == nil || !strings.Contains(err.Error(), "不存在") {
		t.Fatalf("expected error for unknown CellID, got %v", err)
	}

	// 2. Partially executed ops CANNOT be marked completed via CompleteRunOperationWithConfirm (even with note)
	_ = ConfirmRunFactorialCell(run, opFac, "cell-1", t0.Add(time.Minute))
	if err := CompleteRunOperationWithConfirm(run, opFac, ActualConfirmedAsPlanned, nil, "强行确认", t0.Add(2*time.Minute)); err == nil || !strings.Contains(err.Error(), "尚未确认") {
		t.Fatalf("expected partial factorial completion rejection, got %v", err)
	}
	_ = ToggleRunDAGNode(run, opDAG, "n-split", t0.Add(2*time.Minute))
	if err := CompleteRunOperationWithConfirm(run, opDAG, ActualConfirmedAsPlanned, nil, "强行确认", t0.Add(3*time.Minute)); err == nil || !strings.Contains(err.Error(), "DAG 尚未完成") {
		t.Fatalf("expected partial DAG completion rejection, got %v", err)
	}
	_ = ConfirmRunAliquotRow(run, opAliq, "tx-1", 255, t0.Add(3*time.Minute))
	if err := CompleteRunOperationWithConfirm(run, opAliq, ActualConfirmedAsPlanned, nil, "强行确认", t0.Add(4*time.Minute)); err == nil || !strings.Contains(err.Error(), "分装尚未完成") {
		t.Fatalf("expected partial aliquot completion rejection, got %v", err)
	}
	if err := CompleteRunOperationWithConfirm(run, opQC, ActualConfirmedAsPlanned, nil, "强行确认", t0.Add(4*time.Minute)); err == nil || !strings.Contains(err.Error(), "pending") {
		t.Fatalf("expected undecided QC gate completion rejection, got %v", err)
	}
	_ = MarkRunScheduleEventDone(run, opCal, "ev-d0", t0.Add(4*time.Minute))
	if err := CompleteRunOperationWithConfirm(run, opCal, ActualConfirmedAsPlanned, nil, "强行确认", t0.Add(5*time.Minute)); err == nil || !strings.Contains(err.Error(), "跨天日程尚未完成") {
		t.Fatalf("expected partial schedule completion rejection, got %v", err)
	}

	// 3. Actual drawn volume > StockVolUL must be rejected even if planned was valid
	if err := ConfirmRunAliquotRow(run, opAliq, "tx-2", 350, t0.Add(5*time.Minute)); err == nil || !strings.Contains(err.Error(), "实际抽取体积") {
		t.Fatalf("expected actualDrawnUL=350 rejection, got %v", err)
	}

	// 4. DAG parent rollback must be rejected when downstream child is already done
	if err := ToggleRunDAGNode(run, opDAG, "n-branch-wb", t0.Add(6*time.Minute)); err != nil {
		t.Fatalf("ToggleRunDAGNode(n-branch-wb): %v", err)
	}
	if err := ToggleRunDAGNode(run, opDAG, "n-split", t0.Add(6*time.Minute)); err == nil || !strings.Contains(err.Error(), "下游子节点") {
		t.Fatalf("expected DAG parent undo protection error, got %v", err)
	}

	// 5. QC Gate explicit dependency isolation: qc-rna-purity fail blocks s1-compare (opGC), NOT s1-schedule (opCal)!
	if err := RecordRunQCGateOutcome(run, opQC, "qc-rna-purity", "fail", "RIN=5.1", t0.Add(7*time.Minute)); err != nil {
		t.Fatalf("RecordRunQCGateOutcome(fail): %v", err)
	}
	if run.Operations[4].Status == RunOpBlocked {
		t.Fatalf("unrelated operation s1-schedule must NOT be blocked by array order")
	}
	if run.Operations[5].Status != RunOpBlocked {
		t.Fatalf("explicitly dependent s1-compare must be blocked, got %s", run.Operations[5].Status)
	}
	// Blocked operation must reject direct mutations via ensureWave5MutableOp
	if err := UnblindRunGroupCompare(run, opGC, "Dr.Lin", "attempt while blocked", t0.Add(8*time.Minute)); err == nil || !strings.Contains(err.Error(), "阻塞") {
		t.Fatalf("expected blocked operation mutation rejection, got %v", err)
	}
	// Recover QC gate -> unblocks s1-compare
	if err := RecordRunQCGateOutcome(run, opQC, "qc-rna-purity", "pass", "RIN=8.4 通过", t0.Add(9*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if run.Operations[5].Status != RunOpPending {
		t.Fatalf("expected s1-compare unblocked after QC recovery, got %s", run.Operations[5].Status)
	}

	// 6. Complete all internal execution items across all 6 ops & prove Completed op rejects direct mutation
	for _, cid := range []string{"cell-2", "cell-3", "cell-4"} {
		if err := ConfirmRunFactorialCell(run, opFac, cid, t0.Add(10*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	if err := CompleteRunOperationWithConfirm(run, opFac, ActualConfirmedAsPlanned, nil, "4/4 条件格全部确认", t0.Add(11*time.Minute)); err != nil {
		t.Fatalf("complete factorial: %v", err)
	}
	if err := ConfirmRunFactorialCell(run, opFac, "cell-1", t0.Add(12*time.Minute)); err == nil || !strings.Contains(err.Error(), "已完成") {
		t.Fatalf("expected completed operation direct mutation rejection, got %v", err)
	}

	if err := ConfirmRunAliquotRow(run, opAliq, "tx-2", 255, t0.Add(12*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := CompleteRunOperationWithConfirm(run, opAliq, ActualConfirmedAsPlanned, nil, "2/2 分装完成", t0.Add(13*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := ToggleRunDAGNode(run, opDAG, "n-branch-qpcr", t0.Add(14*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := ToggleRunDAGNode(run, opDAG, "n-join", t0.Add(15*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := CompleteRunOperationWithConfirm(run, opDAG, ActualConfirmedAsPlanned, nil, "4/4 节点完成", t0.Add(16*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := RecordRunQCGateOutcome(run, opQC, "qc-ponceau-transfer", "pass", "转膜均一", t0.Add(17*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := CompleteRunOperationWithConfirm(run, opQC, ActualConfirmedAsPlanned, nil, "2/2 QC 放行", t0.Add(18*time.Minute)); err != nil {
		t.Fatal(err)
	}
	for _, eid := range []string{"ev-d3", "ev-d7", "ev-d14"} {
		if err := MarkRunScheduleEventDone(run, opCal, eid, t0.Add(19*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ShiftRunScheduleEvent(run, opCal, "ev-d7", 1, "档期微调", t0.Add(20*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := CompleteRunOperationWithConfirm(run, opCal, ActualConfirmedAsPlanned, nil, "4/4 日程完成", t0.Add(21*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := UnblindRunGroupCompare(run, opGC, "Dr.Lin", "完成终期核查解盲", t0.Add(22*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := CompleteRunOperationWithConfirm(run, opGC, ActualConfirmedAsPlanned, nil, "ΔCt 统计分析确认", t0.Add(23*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := CompleteRun(run, t0.Add(24*time.Minute)); err != nil {
		t.Fatalf("CompleteRun: %v", err)
	}

	// Verify frozen Schedule Planned vs adjusted Resolved & ΔCt SciPy p-value (0.0003)
	rev := BuildRunReviewSummary(run, src)
	calComp := rev.Operations[4]
	if !strings.Contains(calComp.PlannedSummary, "D0–D14") || !strings.Contains(calComp.ResolvedSummary, "D0–D15") {
		t.Fatalf("expected frozen D0–D14 vs shifted D0–D15, got planned=%q resolved=%q", calComp.PlannedSummary, calComp.ResolvedSummary)
	}
	gcComp := rev.Operations[5]
	if !strings.Contains(gcComp.ResolvedSummary, "p=0.0003") || !strings.Contains(gcComp.PlannedSummary, "delta_ct") {
		t.Fatalf("expected delta_ct Welch p=0.0003 in Review, got planned=%q resolved=%q", gcComp.PlannedSummary, gcComp.ResolvedSummary)
	}
	_ = fmt.Sprintf("verified %v", analysis.Raw)
}
