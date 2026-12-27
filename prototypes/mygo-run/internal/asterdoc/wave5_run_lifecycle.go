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
// preserving frozen Planned baselines alongside Run-mutable resolved states & audit trails.
type RunWave5Record struct {
	SubKind         RunWave5Kind                       `json:"subKind"`
	Factorial       *coreasterdoc.FactorialMatrixModel `json:"factorial,omitempty"`
	ConfirmedCells  map[string]bool                    `json:"confirmedCells,omitempty"`
	WorkflowDAG     *coreasterdoc.WorkflowDAGModel     `json:"workflowDAG,omitempty"`
	Aliquot         *coreasterdoc.AliquotTransferModel `json:"aliquot,omitempty"`
	QCGate          *coreasterdoc.QCGateModel          `json:"qcGate,omitempty"`
	PlannedSchedule *coreasterdoc.ScheduleCalendarModel `json:"plannedSchedule,omitempty"`
	Schedule        *coreasterdoc.ScheduleCalendarModel `json:"schedule,omitempty"`
	GroupCompare    *coreasterdoc.GroupCompareModel    `json:"groupCompare,omitempty"`
	AbortTriggered  bool                               `json:"abortTriggered,omitempty"`
	AbortSummary    string                             `json:"abortSummary,omitempty"`
	ShiftEvents     []string                           `json:"shiftEvents,omitempty"`
	LastActionNote  string                             `json:"lastActionNote,omitempty"`
	LastUpdatedAt   *time.Time                         `json:"lastUpdatedAt,omitempty"`
}

func validateWave5RunPreflight(doc *Document) error {
	if doc == nil {
		return nil
	}
	flat, _ := flattenModules(doc.Modules)
	moduleIDs := map[string]bool{}
	for _, m := range flat {
		if m.ID != "" {
			moduleIDs[m.ID] = true
		}
	}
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
					if aliq.SourceRef != "" && !moduleIDs[aliq.SourceRef] {
						return fmt.Errorf("样本分装 %q 引用了不存在的上游模块 %q", aliq.Title, aliq.SourceRef)
					}
					ev := coreasterdoc.EvaluateAliquotTransfer(aliq)
					for _, iss := range ev.Issues {
						if iss.Blocking {
							return fmt.Errorf("样本分装 %q 校验未通过：%s", aliq.Title, iss.Message)
						}
					}
				}
			} else if coreasterdoc.IsGroupCompareModule(m.Data) {
				if gc, ok := coreasterdoc.ParseGroupCompare(m.Data); ok {
					if gc.SourceRef != "" && !moduleIDs[gc.SourceRef] {
						return fmt.Errorf("统计对照 %q 引用了不存在的上游模块 %q", gc.Title, gc.SourceRef)
					}
				}
			}
		case "subflow":
			if coreasterdoc.IsWorkflowDAGSubflow(m.Data) {
				if dag, ok := coreasterdoc.ParseWorkflowDAGFromSubflow(m.Data); ok {
					for _, n := range dag.Nodes {
						if n.TransferRef != "" && !moduleIDs[n.TransferRef] {
							return fmt.Errorf("流程拓扑 %q 节点 %s 引用了不存在的分装模块 %q", dag.Title, n.ID, n.TransferRef)
						}
					}
					ev := coreasterdoc.EvaluateWorkflowDAG(dag)
					for _, iss := range ev.Issues {
						if iss.Blocking {
							return fmt.Errorf("流程拓扑 %q 存在阻塞错误：%s", dag.Title, iss.Message)
						}
					}
				}
			}
		case "checklist":
			if coreasterdoc.IsQCGateChecklist(m.Data) {
				if qc, ok := coreasterdoc.ParseQCGatesFromChecklist(m.Data); ok {
					for _, g := range qc.Gates {
						for _, depID := range g.DependentOperationIDs {
							if depID != "" && !moduleIDs[depID] {
								return fmt.Errorf("QC 门控 %q 规则 %s 引用了不存在的依赖操作 %q", qc.Title, g.ID, depID)
							}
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

func cloneScheduleCalendar(src coreasterdoc.ScheduleCalendarModel) *coreasterdoc.ScheduleCalendarModel {
	cp := src
	cp.Events = append([]coreasterdoc.ScheduleEvent(nil), src.Events...)
	cp.ShiftLog = append([]string(nil), src.ShiftLog...)
	return &cp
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
			SubKind:         Wave5ScheduleCalendar,
			PlannedSchedule: cloneScheduleCalendar(cal),
			Schedule:        cloneScheduleCalendar(cal),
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
	if op.Status == RunOpCompleted {
		return nil, now, fmt.Errorf("操作 %q 已完成，禁止直接改写；请使用更正记录 (Amend) 填写原因", firstNonEmpty(op.Title, opID))
	}
	if op.Status == RunOpBlocked {
		return nil, now, fmt.Errorf("操作 %q 处于阻塞状态：%s", firstNonEmpty(op.Title, opID), op.BlockReason)
	}
	if op.Status == RunOpSkipped {
		return nil, now, fmt.Errorf("操作 %q 已跳过", firstNonEmpty(op.Title, opID))
	}
	return op, normalizeRunNow(now), nil
}

// ValidateWave5OpCompletion enforces domain-specific scientific completion gates for every Wave 5 sub-kind.
// Neither CompleteRunOperationWithConfirm nor CompleteRun can bypass unsatisfied internal execution items.
func ValidateWave5OpCompletion(op *RunOperationRecord) error {
	if op == nil || op.Wave5 == nil {
		return nil
	}
	w5 := op.Wave5
	switch w5.SubKind {
	case Wave5Factorial:
		if w5.Factorial == nil || w5.Factorial.DesignOnly {
			return nil
		}
		for _, c := range w5.Factorial.Cells {
			if w5.ConfirmedCells == nil || !w5.ConfirmedCells[c.ID] {
				return fmt.Errorf("多因素执行尚未完成：条件格 %s (%s) 尚未确认执行", c.ID, c.GroupLabel)
			}
		}
	case Wave5WorkflowDAG:
		if w5.WorkflowDAG == nil {
			return fmt.Errorf("DAG 流程记录为空")
		}
		ev := coreasterdoc.EvaluateWorkflowDAG(*w5.WorkflowDAG)
		if ev.HasCycle {
			return fmt.Errorf("DAG 拓扑存在环路，禁止完成")
		}
		for _, n := range w5.WorkflowDAG.Nodes {
			if n.Status != "done" && n.Status != "skipped" {
				return fmt.Errorf("工作流 DAG 尚未完成：节点 %s (%s) 当前状态为 %q", n.ID, n.Title, firstNonEmpty(n.Status, "pending"))
			}
		}
	case Wave5AliquotTransfer:
		if w5.Aliquot == nil {
			return fmt.Errorf("1→N 分装记录为空")
		}
		ev := coreasterdoc.EvaluateAliquotTransfer(*w5.Aliquot)
		for _, iss := range ev.Issues {
			if iss.Blocking {
				return fmt.Errorf("分装存在体积或身份阻断：%s", iss.Message)
			}
		}
		if len(w5.Aliquot.Rows) == 0 {
			return fmt.Errorf("1→N 分装列表为空，请录入实际分装记录后再完成")
		}
		for _, r := range w5.Aliquot.Rows {
			if !r.Confirmed {
				return fmt.Errorf("1→N 分装尚未完成：来源管 %s (%s) 尚未确认分装", r.SourceID, r.ID)
			}
		}
	case Wave5QCGate:
		if w5.QCGate == nil {
			return fmt.Errorf("QC 门控记录为空")
		}
		ev := coreasterdoc.EvaluateQCGates(*w5.QCGate)
		if ev.HasAbortTriggered {
			return fmt.Errorf("阻断性 QC 门控已触发止损终止 (%s)，无法直接标为完成", ev.AbortedSummary)
		}
		for _, g := range w5.QCGate.Gates {
			st := strings.ToLower(strings.TrimSpace(g.Outcome))
			if st != "pass" && st != "fail" {
				return fmt.Errorf("QC 门控 %s (%s) 尚处于 pending 未判定状态", g.ID, g.Label)
			}
		}
	case Wave5ScheduleCalendar:
		if w5.Schedule == nil {
			return fmt.Errorf("跨天日程记录为空")
		}
		for _, ev := range w5.Schedule.Events {
			if ev.Status != "done" && ev.Status != "skipped" {
				statusCN := "待执行"
				switch strings.ToLower(strings.TrimSpace(ev.Status)) {
				case "in_progress", "active":
					statusCN = "进行中"
				case "blocked":
					statusCN = "已阻塞"
				case "missed", "overdue":
					statusCN = "已逾期"
				}
				return fmt.Errorf("跨天日程尚未完成：%s（D%d）当前状态为%s", firstNonEmpty(strings.TrimSpace(ev.Name), "未命名节点"), ev.DayOffset, statusCN)
			}
		}
	case Wave5GroupCompare:
		if w5.GroupCompare == nil {
			return fmt.Errorf("统计对照记录为空")
		}
		ev := coreasterdoc.EvaluateGroupCompare(*w5.GroupCompare)
		if !ev.Valid {
			return fmt.Errorf("统计分析不可完成：%s", firstNonEmpty(ev.Error, "缺少有效实测数据"))
		}
		if ev.Comparison != nil && !ev.Comparison.Estimable {
			return fmt.Errorf("统计检验结果不可估计，无法完成：%s", ev.Comparison.InestimableReason)
		}
	}
	return nil
}

// ConfirmRunFactorialCell confirms one existing factorial arm cell during Run.
func ConfirmRunFactorialCell(run *ScientificRun, opID, cellID string, now time.Time) error {
	op, now, err := ensureWave5MutableOp(run, opID, now)
	if err != nil {
		return err
	}
	if op.Wave5 == nil || op.Wave5.Factorial == nil {
		return fmt.Errorf("操作 %s 不含多因素矩阵数据", opID)
	}
	exists := false
	for _, c := range op.Wave5.Factorial.Cells {
		if c.ID == cellID {
			exists = true
			break
		}
	}
	if !exists {
		return fmt.Errorf("条件格 %q 不存在于当前多因素矩阵中", cellID)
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

// ToggleRunDAGNode marks a workflow DAG node done/pending while enforcing parent completion order
// AND protecting completed downstream child nodes when attempting to undo a parent node.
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
		// Prevent rolling back a parent node if any downstream dependent child node is already done
		for _, ch := range dag.Nodes {
			if ch.Status != "done" {
				continue
			}
			for _, pid := range ch.ParentIDs {
				if pid == nodeID {
					return fmt.Errorf("下游子节点 %s (%s) 已完成，禁止直接撤销前置节点 %s", ch.ID, ch.Title, nodeID)
				}
			}
		}
		dag.Nodes[targetIdx].Status = "pending"
	}
	ev := coreasterdoc.EvaluateWorkflowDAG(*dag)
	op.Wave5.LastActionNote = fmt.Sprintf("已完成 %d/%d 节点（最新 %s=%s）", ev.DoneCount, len(dag.Nodes), nodeID, dag.Nodes[targetIdx].Status)
	op.Wave5.LastUpdatedAt = &now
	op.ActualConfirmation = ActualMeasured
	run.UpdatedAt = now
	return nil
}

// ConfirmRunAliquotRow confirms one 1->N aliquot split row after verifying both planned conservation
// and cumulative actual drawn limits for the source tube.
func ConfirmRunAliquotRow(run *ScientificRun, opID, rowID string, actualDrawnUL float64, now time.Time) error {
	op, now, err := ensureWave5MutableOp(run, opID, now)
	if err != nil {
		return err
	}
	if op.Wave5 == nil || op.Wave5.Aliquot == nil {
		return fmt.Errorf("操作 %s 不含 1→N 分装记录", opID)
	}
	if actualDrawnUL < 0 {
		return fmt.Errorf("实际抽取体积不能为负（%.1f µL）", actualDrawnUL)
	}
	ev := coreasterdoc.EvaluateAliquotTransfer(*op.Wave5.Aliquot)
	for _, iss := range ev.Issues {
		if iss.Blocking {
			return fmt.Errorf("分装体积超支硬阻断：%s", iss.Message)
		}
	}
	rowIdx := -1
	for i := range op.Wave5.Aliquot.Rows {
		if op.Wave5.Aliquot.Rows[i].ID == rowID {
			rowIdx = i
			break
		}
	}
	if rowIdx < 0 {
		return fmt.Errorf("未找到分装行 %q", rowID)
	}
	target := op.Wave5.Aliquot.Rows[rowIdx]
	if actualDrawnUL > target.StockVolUL+1e-6 {
		return fmt.Errorf("实际抽取体积 %.1f µL 超出来源管 %s 初始总量 %.1f µL", actualDrawnUL, target.SourceID, target.StockVolUL)
	}
	// Check cumulative consumption across all rows sharing SourceID
	usedOthers := 0.0
	for i, r := range op.Wave5.Aliquot.Rows {
		if i == rowIdx || r.SourceID != target.SourceID {
			continue
		}
		if r.Confirmed && r.ActualDrawnUL > 0 {
			usedOthers += r.ActualDrawnUL
		} else {
			usedOthers += float64(len(r.DestIDs))*r.AliquotVolUL + r.DeadVolUL
		}
	}
	effectiveDraw := actualDrawnUL
	if effectiveDraw == 0 {
		effectiveDraw = float64(len(target.DestIDs))*target.AliquotVolUL + target.DeadVolUL
	}
	if usedOthers+effectiveDraw > target.StockVolUL+1e-6 {
		return fmt.Errorf("累计抽取超支：来源管 %s 其余行占 %.1f µL + 本次 %.1f µL > 总量 %.1f µL", target.SourceID, usedOthers, effectiveDraw, target.StockVolUL)
	}

	op.Wave5.Aliquot.Rows[rowIdx].Confirmed = true
	if actualDrawnUL > 0 {
		op.Wave5.Aliquot.Rows[rowIdx].ActualDrawnUL = actualDrawnUL
	}
	op.Wave5.LastActionNote = fmt.Sprintf("已分装 %s (%d 管)", target.SourceID, len(target.DestIDs))
	op.Wave5.LastUpdatedAt = &now
	op.ActualConfirmation = ActualMeasured
	run.UpdatedAt = now
	return nil
}

// RecordRunQCGateOutcome sets pass/fail on a QC gate and propagates per-gate downstream blocking
// strictly along explicit gate.DependentOperationIDs (never by document array order), isolating multiple gates' blocks.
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
	gateIdx := -1
	for i := range op.Wave5.QCGate.Gates {
		if op.Wave5.QCGate.Gates[i].ID == gateID {
			op.Wave5.QCGate.Gates[i].Outcome = norm
			if note != "" {
				op.Wave5.QCGate.Gates[i].Note = note
			}
			gateIdx = i
			break
		}
	}
	if gateIdx < 0 {
		return fmt.Errorf("未找到 QC 门控 %q", gateID)
	}
	gate := op.Wave5.QCGate.Gates[gateIdx]
	ev := coreasterdoc.EvaluateQCGates(*op.Wave5.QCGate)
	op.Wave5.AbortTriggered = ev.HasAbortTriggered
	op.Wave5.AbortSummary = ev.AbortedSummary
	op.Wave5.LastActionNote = fmt.Sprintf("QC 门控 %s -> %s", gateID, norm)
	op.Wave5.LastUpdatedAt = &now
	op.ActualConfirmation = ActualMeasured

	// Propagate block/unblock ONLY to explicit DependentOperationIDs using per-gate keyed BlockingGateReasons
	depSet := map[string]bool{}
	for _, did := range gate.DependentOperationIDs {
		if d := strings.TrimSpace(did); d != "" {
			depSet[d] = true
		}
	}
	gateKey := op.OperationID + ":" + gate.ID
	triggeredThisGate := norm == "fail" && gate.AbortOnFail
	reasonText := fmt.Sprintf("QC[%s] 触发止损：%s", gate.Label, gate.FailAction)

	for i := range run.Operations {
		target := &run.Operations[i]
		if target.OperationID == op.OperationID {
			continue
		}
		if !depSet[target.OperationID] && !depSet[target.ModuleID] {
			continue
		}
		if triggeredThisGate {
			if target.BlockingGateReasons == nil {
				target.BlockingGateReasons = map[string]string{}
			}
			target.BlockingGateReasons[gateKey] = reasonText
			if target.Status == RunOpPending {
				target.Status = RunOpBlocked
			}
			target.BlockReason = joinGateReasons(target.BlockingGateReasons)
		} else if target.BlockingGateReasons != nil {
			delete(target.BlockingGateReasons, gateKey)
			if len(target.BlockingGateReasons) == 0 {
				target.BlockingGateReasons = nil
				if target.Status == RunOpBlocked {
					target.Status = RunOpPending
					target.BlockReason = ""
				}
			} else {
				target.BlockReason = joinGateReasons(target.BlockingGateReasons)
			}
		}
	}
	if triggeredThisGate {
		recordRunDeviation(run, op.OperationID, "qc_abort", reasonText, now)
	}
	run.UpdatedAt = now
	return nil
}

func joinGateReasons(m map[string]string) string {
	if len(m) == 0 {
		return ""
	}
	parts := make([]string, 0, len(m))
	for _, v := range m {
		parts = append(parts, v)
	}
	return strings.Join(parts, "；")
}

// ShiftRunScheduleEvent shifts a multi-day event by deltaDays (±1d) during Run without mutating PlannedSchedule.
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
