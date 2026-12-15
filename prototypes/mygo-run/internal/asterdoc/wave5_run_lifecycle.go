package asterdoc

import (
	"fmt"
	"strings"
	"time"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
)

// RunWave5Kind enumerates converged Wave 5 scientific sub-kinds hosted cleanly inside RunOperationRecord.
type RunWave5Kind string

const (
	Wave5Factorial        RunWave5Kind = "factorial_matrix"
	Wave5WorkflowDAG      RunWave5Kind = "workflow_dag"
	Wave5AliquotTransfer  RunWave5Kind = "aliquot_transfer"
	Wave5QCGate           RunWave5Kind = "qc_gate"
	Wave5ScheduleCalendar RunWave5Kind = "schedule_calendar"
	Wave5GroupCompare     RunWave5Kind = "group_compare"
)

// RunWave5Record is the single converged Run-level state bag for Wave 5 complex/longitudinal components,
// avoiding separate Run lifecycle systems while preserving exact scientific semantics & audit trails.
type RunWave5Record struct {
	SubKind        RunWave5Kind                      `json:"subKind"`
	Factorial      *coreasterdoc.FactorialMatrixModel `json:"factorial,omitempty"`
	ConfirmedCells map[string]bool                   `json:"confirmedCells,omitempty"`
	WorkflowDAG    *coreasterdoc.WorkflowDAGModel    `json:"workflowDAG,omitempty"`
	Aliquot        *coreasterdoc.AliquotTransferModel `json:"aliquot,omitempty"`
	QCGate         *coreasterdoc.QCGateModel         `json:"qcGate,omitempty"`
	Schedule       *coreasterdoc.ScheduleCalendarModel `json:"schedule,omitempty"`
	GroupCompare   *coreasterdoc.GroupCompareModel   `json:"groupCompare,omitempty"`
	AbortTriggered bool                              `json:"abortTriggered,omitempty"`
	AbortSummary   string                            `json:"abortSummary,omitempty"`
	ShiftEvents    []string                          `json:"shiftEvents,omitempty"`
	LastActionNote string                            `json:"lastActionNote,omitempty"`
	LastUpdatedAt  *time.Time                        `json:"lastUpdatedAt,omitempty"`
}

func validateWave5RunPreflight(doc *Document) error {
	if doc == nil {
		return nil
	}
	flat, _ := flattenModules(doc.Modules)
	for _, m := range flat {
		switch m.Kind {
		case "data_table":
			if coreasterdoc.IsFactorialMatrixModule(m.Data) {
				if fac, ok := coreasterdoc.ParseFactorialMatrix(m.Data); ok {
					sum := coreasterdoc.EvaluateFactorialMatrix(fac)
					for _, iss := range sum.Issues {
						if iss.Blocking {
							return fmt.Errorf("多因素矩阵 %q 校验未通过：%s", fac.Title, iss.Message)
						}
					}
				}
			} else if coreasterdoc.IsAliquotTransferModule(m.Data) {
				if aliq, ok := coreasterdoc.ParseAliquotTransfer(m.Data); ok {
					ev := coreasterdoc.EvaluateAliquotTransfer(aliq)
					for _, iss := range ev.Issues {
						if iss.Blocking {
							return fmt.Errorf("样本分装 %q 校验未通过：%s", aliq.Title, iss.Message)
						}
					}
				}
			}
		case "subflow":
			if coreasterdoc.IsWorkflowDAGSubflow(m.Data) {
				if dag, ok := coreasterdoc.ParseWorkflowDAGFromSubflow(m.Data); ok {
					ev := coreasterdoc.EvaluateWorkflowDAG(dag)
					for _, iss := range ev.Issues {
						if iss.Blocking {
							return fmt.Errorf("流程拓扑 %q 存在阻塞错误：%s", dag.Title, iss.Message)
						}
					}
				}
			}
		case "timer":
			if coreasterdoc.IsScheduleCalendarTimer(m.Data) {
				if cal, ok := coreasterdoc.ParseScheduleCalendarFromTimer(m.Data); ok {
					ev := coreasterdoc.EvaluateScheduleCalendar(cal)
					for _, iss := range ev.Issues {
						if iss.Blocking {
							return fmt.Errorf("跨天日程 %q 校验未通过：%s", cal.Title, iss.Message)
						}
					}
				}
			}
		}
	}
	return nil
}

func buildWave5FactorialOp(m Module) RunOperationRecord {
	fac, _ := coreasterdoc.ParseFactorialMatrix(m.Data)
	opID := firstNonEmpty(textValue(m.Data, "operation_id"), m.ID)
	return RunOperationRecord{
		OperationID: opID,
		ModuleID:    m.ID,
		Title:       firstNonEmpty(fac.Title, textValue(m.Data, "title"), "多因素实验设计矩阵"),
		Kind:        "data_table",
		Status:      RunOpPending,
		Wave5: &RunWave5Record{
			SubKind:        Wave5Factorial,
			Factorial:      &fac,
			ConfirmedCells: map[string]bool{},
		},
	}
}

func buildWave5WorkflowDAGOp(m Module) RunOperationRecord {
	dag, _ := coreasterdoc.ParseWorkflowDAGFromSubflow(m.Data)
	opID := firstNonEmpty(textValue(m.Data, "operation_id"), m.ID)
	return RunOperationRecord{
		OperationID: opID,
		ModuleID:    m.ID,
		Title:       firstNonEmpty(dag.Title, textValue(m.Data, "title"), "多分支流程拓扑 (DAG)"),
		Kind:        "subflow",
		Status:      RunOpPending,
		Wave5: &RunWave5Record{
			SubKind:     Wave5WorkflowDAG,
			WorkflowDAG: &dag,
		},
	}
}

func buildWave5AliquotOp(m Module) RunOperationRecord {
	aliq, _ := coreasterdoc.ParseAliquotTransfer(m.Data)
	opID := firstNonEmpty(textValue(m.Data, "operation_id"), m.ID)
	return RunOperationRecord{
		OperationID: opID,
		ModuleID:    m.ID,
		Title:       firstNonEmpty(aliq.Title, textValue(m.Data, "title"), "1→N 样本分装映射"),
		Kind:        "data_table",
		Status:      RunOpPending,
		Wave5: &RunWave5Record{
			SubKind: Wave5AliquotTransfer,
			Aliquot: &aliq,
		},
	}
}

func buildWave5QCGateOp(m Module) RunOperationRecord {
	qc, _ := coreasterdoc.ParseQCGatesFromChecklist(m.Data)
	opID := firstNonEmpty(textValue(m.Data, "operation_id"), m.ID)
	return RunOperationRecord{
		OperationID: opID,
		ModuleID:    m.ID,
		Title:       firstNonEmpty(qc.Title, textValue(m.Data, "title"), "质控决策树 (QC 门控)"),
		Kind:        "checklist",
		Status:      RunOpPending,
		Wave5: &RunWave5Record{
			SubKind: Wave5QCGate,
			QCGate:  &qc,
		},
	}
}

func buildWave5ScheduleOp(m Module) RunOperationRecord {
	cal, _ := coreasterdoc.ParseScheduleCalendarFromTimer(m.Data)
	opID := firstNonEmpty(textValue(m.Data, "operation_id"), m.ID)
	return RunOperationRecord{
		OperationID: opID,
		ModuleID:    m.ID,
		Title:       firstNonEmpty(cal.Title, textValue(m.Data, "title"), "跨天纵向日程表"),
		Kind:        "timer",
		Status:      RunOpPending,
		Wave5: &RunWave5Record{
			SubKind:  Wave5ScheduleCalendar,
			Schedule: &cal,
		},
	}
}

func buildWave5GroupCompareOp(m Module) RunOperationRecord {
	gc, _ := coreasterdoc.ParseGroupCompare(m.Data)
	opID := firstNonEmpty(textValue(m.Data, "operation_id"), m.ID)
	return RunOperationRecord{
		OperationID: opID,
		ModuleID:    m.ID,
		Title:       firstNonEmpty(gc.Title, textValue(m.Data, "title"), "独立样本统计与 ΔΔCt"),
		Kind:        "data_table",
		Status:      RunOpPending,
		Wave5: &RunWave5Record{
			SubKind:      Wave5GroupCompare,
			GroupCompare: &gc,
		},
	}
}

func ensureWave5MutableOp(run *ScientificRun, opID string, now time.Time) (*RunOperationRecord, time.Time, error) {
	if run == nil {
		return nil, now, fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return nil, now, fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可记录实测操作", run.Status)
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return nil, now, err
	}
	return op, normalizeRunNow(now), nil
}

// ConfirmRunFactorialCell confirms one randomized factorial arm cell during Run.
func ConfirmRunFactorialCell(run *ScientificRun, opID, cellID string, now time.Time) error {
	op, now, err := ensureWave5MutableOp(run, opID, now)
	if err != nil {
		return err
	}
	if op.Wave5 == nil || op.Wave5.Factorial == nil {
		return fmt.Errorf("操作 %s 不含多因素矩阵数据", opID)
	}
	if op.Wave5.ConfirmedCells == nil {
		op.Wave5.ConfirmedCells = map[string]bool{}
	}
	op.Wave5.ConfirmedCells[cellID] = true
	op.Wave5.LastActionNote = fmt.Sprintf("已确认执行条件格 %s (%d/%d)", cellID, len(op.Wave5.ConfirmedCells), len(op.Wave5.Factorial.Cells))
	op.Wave5.LastUpdatedAt = &now
	op.ActualConfirmation = ActualMeasured
	run.UpdatedAt = now
	return nil
}

// ToggleRunDAGNode marks a workflow DAG node done/pending while enforcing parent completion order.
func ToggleRunDAGNode(run *ScientificRun, opID, nodeID string, now time.Time) error {
	op, now, err := ensureWave5MutableOp(run, opID, now)
	if err != nil {
		return err
	}
	if op.Wave5 == nil || op.Wave5.WorkflowDAG == nil {
		return fmt.Errorf("操作 %s 不含 DAG 流程拓扑", opID)
	}
	dag := op.Wave5.WorkflowDAG
	byID := map[string]coreasterdoc.DAGNode{}
	for _, n := range dag.Nodes {
		byID[n.ID] = n
	}
	targetIdx := -1
	for i := range dag.Nodes {
		if dag.Nodes[i].ID == nodeID {
			targetIdx = i
			break
		}
	}
	if targetIdx < 0 {
		return fmt.Errorf("DAG 节点 %q 不存在", nodeID)
	}
	if dag.Nodes[targetIdx].Status != "done" {
		for _, pid := range dag.Nodes[targetIdx].ParentIDs {
			if byID[pid].Status != "done" {
				return fmt.Errorf("前置节点 %s 尚未完成，不能提前完成 %s", pid, nodeID)
			}
		}
		dag.Nodes[targetIdx].Status = "done"
	} else {
		dag.Nodes[targetIdx].Status = "pending"
	}
	ev := coreasterdoc.EvaluateWorkflowDAG(*dag)
	op.Wave5.LastActionNote = fmt.Sprintf("已完成 %d/%d 节点（最新 %s=%s）", ev.DoneCount, len(dag.Nodes), nodeID, dag.Nodes[targetIdx].Status)
	op.Wave5.LastUpdatedAt = &now
	op.ActualConfirmation = ActualMeasured
	run.UpdatedAt = now
	return nil
}

// ConfirmRunAliquotRow confirms one 1->N aliquot split row after volume conservation check.
func ConfirmRunAliquotRow(run *ScientificRun, opID, rowID string, actualDrawnUL float64, now time.Time) error {
	op, now, err := ensureWave5MutableOp(run, opID, now)
	if err != nil {
		return err
	}
	if op.Wave5 == nil || op.Wave5.Aliquot == nil {
		return fmt.Errorf("操作 %s 不含 1→N 分装记录", opID)
	}
	ev := coreasterdoc.EvaluateAliquotTransfer(*op.Wave5.Aliquot)
	for _, iss := range ev.Issues {
		if iss.Blocking {
			return fmt.Errorf("分装体积超支硬阻断：%s", iss.Message)
		}
	}
	for i := range op.Wave5.Aliquot.Rows {
		if op.Wave5.Aliquot.Rows[i].ID == rowID {
			op.Wave5.Aliquot.Rows[i].Confirmed = true
			if actualDrawnUL > 0 {
				op.Wave5.Aliquot.Rows[i].ActualDrawnUL = actualDrawnUL
			}
			op.Wave5.LastActionNote = fmt.Sprintf("已分装 %s (%d 管)", op.Wave5.Aliquot.Rows[i].SourceID, len(op.Wave5.Aliquot.Rows[i].DestIDs))
			op.Wave5.LastUpdatedAt = &now
			op.ActualConfirmation = ActualMeasured
			run.UpdatedAt = now
			return nil
		}
	}
	return fmt.Errorf("未找到分装行 %q", rowID)
}

// RecordRunQCGateOutcome sets pass/fail on a QC gate and propagates downstream abort blocking if AbortOnFail is true.
func RecordRunQCGateOutcome(run *ScientificRun, opID, gateID, outcome, note string, now time.Time) error {
	op, now, err := ensureWave5MutableOp(run, opID, now)
	if err != nil {
		return err
	}
	if op.Wave5 == nil || op.Wave5.QCGate == nil {
		return fmt.Errorf("操作 %s 不含 QC 门控", opID)
	}
	norm := strings.ToLower(strings.TrimSpace(outcome))
	if norm != "pass" && norm != "fail" && norm != "pending" {
		return fmt.Errorf("无效 QC 判定状态 %q", outcome)
	}
	found := false
	for i := range op.Wave5.QCGate.Gates {
		if op.Wave5.QCGate.Gates[i].ID == gateID {
			op.Wave5.QCGate.Gates[i].Outcome = norm
			if note != "" {
				op.Wave5.QCGate.Gates[i].Note = note
			}
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("未找到 QC 门控 %q", gateID)
	}
	ev := coreasterdoc.EvaluateQCGates(*op.Wave5.QCGate)
	op.Wave5.AbortTriggered = ev.HasAbortTriggered
	op.Wave5.AbortSummary = ev.AbortedSummary
	op.Wave5.LastActionNote = fmt.Sprintf("QC 门控 %s -> %s", gateID, norm)
	op.Wave5.LastUpdatedAt = &now
	op.ActualConfirmation = ActualMeasured

	// Propagate downstream block status when abort triggered; clear only blocks caused by this QC gate if resolved
	gateOpIdx := -1
	for i := range run.Operations {
		if run.Operations[i].OperationID == op.OperationID {
			gateOpIdx = i
			break
		}
	}
	if gateOpIdx >= 0 {
		prefix := "前置 QC 门控触发止损终止："
		for i := gateOpIdx + 1; i < len(run.Operations); i++ {
			if ev.HasAbortTriggered {
				if run.Operations[i].Status == RunOpPending {
					run.Operations[i].Status = RunOpBlocked
					run.Operations[i].BlockReason = prefix + ev.AbortedSummary
				}
			} else if run.Operations[i].Status == RunOpBlocked && strings.HasPrefix(run.Operations[i].BlockReason, prefix) {
				run.Operations[i].Status = RunOpPending
				run.Operations[i].BlockReason = ""
			}
		}
	}
	if ev.HasAbortTriggered {
		recordRunDeviation(run, op.OperationID, "qc_abort", ev.AbortedSummary, now)
	}
	run.UpdatedAt = now
	return nil
}

// ShiftRunScheduleEvent shifts a multi-day event by deltaDays (±1d) during Run, cascading downstream dependents.
func ShiftRunScheduleEvent(run *ScientificRun, opID, eventID string, deltaDays int, reason string, now time.Time) ([]string, error) {
	op, now, err := ensureWave5MutableOp(run, opID, now)
	if err != nil {
		return nil, err
	}
	if op.Wave5 == nil || op.Wave5.Schedule == nil {
		return nil, fmt.Errorf("操作 %s 不含跨天日程", opID)
	}
	shifted, err := coreasterdoc.ShiftEventDay(op.Wave5.Schedule, eventID, deltaDays)
	if err != nil {
		return nil, err
	}
	op.Wave5.ShiftEvents = append([]string{}, op.Wave5.Schedule.ShiftLog...)
	note := fmt.Sprintf("%s (%+dd) 联动 %d 项：%s", eventID, deltaDays, len(shifted), strings.Join(shifted, ", "))
	if strings.TrimSpace(reason) != "" {
		note += " · " + strings.TrimSpace(reason)
	}
	op.Wave5.LastActionNote = note
	op.Wave5.LastUpdatedAt = &now
	op.ActualConfirmation = ActualMeasured
	recordRunDeviation(run, op.OperationID, "schedule_shift", note, now)
	run.UpdatedAt = now
	return shifted, nil
}

// MarkRunScheduleEventDone marks one scheduled day event completed during Run.
func MarkRunScheduleEventDone(run *ScientificRun, opID, eventID string, now time.Time) error {
	op, now, err := ensureWave5MutableOp(run, opID, now)
	if err != nil {
		return err
	}
	if op.Wave5 == nil || op.Wave5.Schedule == nil {
		return fmt.Errorf("操作 %s 不含跨天日程", opID)
	}
	for i := range op.Wave5.Schedule.Events {
		if op.Wave5.Schedule.Events[i].ID == eventID {
			op.Wave5.Schedule.Events[i].Status = "done"
			op.Wave5.LastActionNote = fmt.Sprintf("完成日程 %s (D%d)", eventID, op.Wave5.Schedule.Events[i].DayOffset)
			op.Wave5.LastUpdatedAt = &now
			op.ActualConfirmation = ActualMeasured
			run.UpdatedAt = now
			return nil
		}
	}
	return fmt.Errorf("未找到日程事件 %q", eventID)
}

// UnblindRunGroupCompare performs audited unblinding of a blinded SC-27 comparison during Run/Analysis.
func UnblindRunGroupCompare(run *ScientificRun, opID, operator, reason string, now time.Time) error {
	op, now, err := ensureWave5MutableOp(run, opID, now)
	if err != nil {
		return err
	}
	if op.Wave5 == nil || op.Wave5.GroupCompare == nil {
		return fmt.Errorf("操作 %s 不含统计对照数据", opID)
	}
	if err := coreasterdoc.UnblindGroupCompare(op.Wave5.GroupCompare, operator, reason, now.Format(time.RFC3339)); err != nil {
		return err
	}
	op.Wave5.LastActionNote = fmt.Sprintf("已解盲（原因：%s）", strings.TrimSpace(reason))
	op.Wave5.LastUpdatedAt = &now
	op.ActualConfirmation = ActualMeasured
	recordRunDeviation(run, op.OperationID, "unblind_audit", op.Wave5.LastActionNote, now)
	run.UpdatedAt = now
	return nil
}
