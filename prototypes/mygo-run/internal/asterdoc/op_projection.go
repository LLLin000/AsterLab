package asterdoc

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
)

// RunOperationProjection is the converged Run & Review observation contract shared across
// all scientific components (plate-based and non-plate components alike) so Run progress tabs,
// Review cards, and future Track B ACI adapters project uniform units, Plan/Resolved/Actual, and Deviations.
type RunOperationProjection struct {
	TargetBadge      string
	UnitLabel        string
	TotalUnits       int
	RecordedUnits    int
	PlannedSummary   string
	ResolvedSummary  string
	ActualSummary    string
	DeviationSummary string
}

// ProjectRunOperation produces unified progress badges and 3-layer Planned/Resolved/Actual/Deviation summaries.
func ProjectRunOperation(op RunOperationRecord) RunOperationProjection {
	if op.Wave5 != nil {
		return projectWave5RunOperation(op)
	}
	wellN := len(op.ResolvedWells)
	if op.SourceMode == "manual" {
		wellN = op.ManualTargetCount
	}
	proj := RunOperationProjection{
		TargetBadge:      fmt.Sprintf("%d 孔", wellN),
		UnitLabel:        "孔",
		TotalUnits:       wellN,
		PlannedSummary:   "—",
		ResolvedSummary:  "—",
		ActualSummary:    runOpActualSummary(op),
	}

	switch op.Kind {
	case "seeding":
		if sd := op.SeedingDerived; sd != nil {
			pw := wellN
			if sd.TargetWells > 0 {
				pw = sd.TargetWells
			}
			proj.TotalUnits = pw
			proj.TargetBadge = fmt.Sprintf("%d 孔", pw)
			proj.PlannedSummary = fmt.Sprintf("%d 孔 · %s 细胞/孔 · %s/孔 · 余量 %s%% · 总需求 %s 细胞 · 计划混悬液 %s（原悬液浓度：待实测）",
				pw,
				formatCompactFloat(sd.TargetCellsPerWell),
				formatVolSmart(sd.VolumePerWellUL),
				formatCompactFloat(sd.OveragePct),
				formatCompactFloat(sd.TotalCellsNeeded),
				formatVolSmart(sd.TotalSuspensionUL),
			)
		}
		if op.CellCount != nil && op.SeedingDerived != nil && op.SeedingDerived.StockSuspensionUL != nil && op.SeedingDerived.MediaVolumeUL != nil {
			proj.ResolvedSummary = fmt.Sprintf("实测 %.2f×10⁶ cells/mL → 悬液 %s + 培养基 %s = %s",
				op.CellCount.ViableCellsPerML/1e6,
				formatVolSmart(*op.SeedingDerived.StockSuspensionUL),
				formatVolSmart(*op.SeedingDerived.MediaVolumeUL),
				formatVolSmart(op.SeedingDerived.TotalSuspensionUL),
			)
		} else if op.BlockReason != "" {
			proj.ResolvedSummary = "待解决阻塞：" + op.BlockReason
		} else {
			proj.ResolvedSummary = "待录入实测计数后生成"
		}

	case "ratio_dilution":
		if rd := op.RatioDerived; rd != nil {
			tw := wellN
			if rd.TargetWells > 0 {
				tw = rd.TargetWells
			}
			proj.TotalUnits = tw
			proj.TargetBadge = fmt.Sprintf("%d 孔", tw)
			proj.PlannedSummary = fmt.Sprintf("1:%s · %s/孔 · %d 孔",
				strconv.FormatFloat(rd.RatioDenom, 'f', -1, 64),
				formatVolSmart(rd.VolumePerTargetUL),
				tw,
			)
			if rd.Valid {
				proj.ResolvedSummary = fmt.Sprintf("%s + %s = %s",
					formatVolSmart(rd.StockVolumeUL),
					formatVolSmart(rd.DiluentVolumeUL),
					formatVolSmart(rd.TotalVolumeUL),
				)
			}
		}
		if proj.ResolvedSummary == "—" {
			if op.BlockReason != "" {
				proj.ResolvedSummary = "待解决阻塞：" + op.BlockReason
			} else {
				proj.ResolvedSummary = "待生成配液方案"
			}
		}

	case "timer":
		if op.Timer != nil {
			if len(op.Timer.Phases) > 0 {
				donePh := 0
				for _, ph := range op.Timer.Phases {
					if ph.Status == "completed" {
						donePh++
					}
				}
				proj.UnitLabel = "阶段"
				proj.TotalUnits = len(op.Timer.Phases)
				proj.RecordedUnits = donePh
				proj.TargetBadge = fmt.Sprintf("%d/%d 阶段", donePh, len(op.Timer.Phases))
			} else {
				proj.UnitLabel = "计时"
				proj.TotalUnits = 1
				if op.Timer.ActualSec != nil {
					proj.RecordedUnits = 1
				}
				proj.TargetBadge = fmt.Sprintf("%d/1 计时", proj.RecordedUnits)
			}
			proj.PlannedSummary = fmt.Sprintf("计划时长 %d 分钟", op.Timer.PlannedSec/60)
			if op.Timer.ActualSec != nil {
				proj.ResolvedSummary = fmt.Sprintf("实际时长 %d 分钟", *op.Timer.ActualSec/60)
				if op.Timer.OvertimeSec > 0 {
					over := fmt.Sprintf("超时 +%d 分钟", op.Timer.OvertimeSec/60)
					proj.ResolvedSummary += "（" + over + "）"
					proj.DeviationSummary = over
				}
			} else {
				proj.ResolvedSummary = proj.PlannedSummary
			}
		}

	case "data_table":
		proj.PlannedSummary = "数据记录表 · " + op.Title
		if op.AllocationAudit != nil {
			au := op.AllocationAudit
			confirmed := 0
			for _, rec := range op.SampleIdentities {
				if rec.Confirmed {
					confirmed++
				}
			}
			proj.UnitLabel = "样本"
			proj.TotalUnits = len(op.SampleIdentities)
			proj.RecordedUnits = confirmed
			proj.TargetBadge = fmt.Sprintf("%d/%d 样本 · %d 对照", confirmed, len(op.SampleIdentities), au.ControlCount)
			proj.PlannedSummary = fmt.Sprintf("样本 %d · 独立对照 %d · 检测单元 %d",
				au.IndependentSampleCount, au.ControlCount, au.TotalUnitCount)
			proj.ResolvedSummary = fmt.Sprintf("已锁定 %d 个样本身份", len(op.SampleIdentities))
		} else if op.Readout != nil {
			proj.UnitLabel = "行"
			proj.TotalUnits = op.Readout.RecordedRows
			proj.RecordedUnits = op.Readout.RecordedRows
			if wellN > 0 {
				proj.TargetBadge = fmt.Sprintf("%d 孔 · %d 行", wellN, op.Readout.RecordedRows)
			} else {
				proj.TargetBadge = fmt.Sprintf("%d 行读数", op.Readout.RecordedRows)
			}
			if op.ActualConfirmation == ActualMeasured {
				proj.ResolvedSummary = fmt.Sprintf("已录入读数 %d 行", op.Readout.RecordedRows)
			} else {
				proj.ResolvedSummary = "等待检测读数录入"
			}
		}

	case "image_compare":
		if op.ImageCapture != nil {
			m := op.ImageCapture.Model
			capN := countCapturedImageSlots(m)
			proj.UnitLabel = "图像槽"
			proj.TotalUnits = len(m.Slots)
			proj.RecordedUnits = capN
			proj.TargetBadge = fmt.Sprintf("%d/%d 图像槽", capN, len(m.Slots))
			proj.PlannedSummary = fmt.Sprintf("%d 条件 × %d 通道 · %d 图像槽", len(m.Conditions), len(m.Channels), len(m.Slots))
			if op.ImageCapture.RawSourceAssetPath != "" && op.ImageCapture.RawSourceSizeBytes > ExternalAttachmentThresholdBytes {
				proj.ResolvedSummary = fmt.Sprintf("已归档 %d/%d 槽（外置大图 %.2f MiB）", capN, len(m.Slots), float64(op.ImageCapture.RawSourceSizeBytes)/(1024*1024))
			} else {
				proj.ResolvedSummary = fmt.Sprintf("已归档 %d/%d 图像槽", capN, len(m.Slots))
			}
		}

	case "gel_lanes":
		if op.GelLanes != nil {
			m := op.GelLanes.Model
			confN := len(op.GelLanes.ConfirmedLanes)
			totalLanes := len(m.Lanes)
			proj.UnitLabel = "泳道"
			proj.TotalUnits = totalLanes
			proj.RecordedUnits = confN
			proj.TargetBadge = fmt.Sprintf("%d/%d 泳道", confN, totalLanes)
			proj.PlannedSummary = fmt.Sprintf("%d 孔梳 · %d 已排布泳道 (%s %.1f%%, %s)",
				m.CombSlots, totalLanes, strings.ToUpper(m.GelKind), m.GelPercent, m.AxisUnit)
			var laneIDs []int
			for lno := range op.GelLanes.ConfirmedLanes {
				laneIDs = append(laneIDs, lno)
			}
			sort.Ints(laneIDs)
			if len(laneIDs) > 0 {
				var parts []string
				for _, lno := range laneIDs {
					parts = append(parts, fmt.Sprintf("L%d=%.1f µL", lno, op.GelLanes.ActualVolUL[lno]))
				}
				proj.ResolvedSummary = fmt.Sprintf("已确认上样 %d/%d 泳道（%s）", confN, totalLanes, strings.Join(parts, ", "))
			} else {
				proj.ResolvedSummary = fmt.Sprintf("待上样（共 %d 泳道）", totalLanes)
			}
			proj.ActualSummary = formatWave4CompletionActual(op.Status, proj.ResolvedSummary, confN > 0)
		}

	case "wb_membrane_cut":
		if op.WBMembrane != nil {
			m := op.WBMembrane.Model
			capN := 0
			roiN := 0
			for _, st := range m.Strips {
				roiN += len(st.ECLSlot.ROIs)
				if st.ECLSlot.Status == "captured" && st.ECLSlot.SHA256 != "" {
					capN++
				}
			}
			proj.UnitLabel = "膜片"
			proj.TotalUnits = len(m.Strips)
			proj.RecordedUnits = capN
			proj.TargetBadge = fmt.Sprintf("%d/%d 膜片", capN, len(m.Strips))
			srcHint := "独立标尺"
			if m.GelRef != "" {
				srcHint = "来源凝胶 " + m.GelRef
			}
			proj.PlannedSummary = fmt.Sprintf("%d 膜片 · %d 靶标 · %d 刀裁切 (%s)",
				len(m.Strips), len(m.Targets), len(m.CutLines), srcHint)
			if op.WBMembrane.RawSourceSizeBytes > ExternalAttachmentThresholdBytes {
				proj.ResolvedSummary = fmt.Sprintf("已归档 %d/%d 膜片 ECL (外置 %.2f MiB · ROI %d)",
					capN, len(m.Strips), float64(op.WBMembrane.RawSourceSizeBytes)/(1024*1024), roiN)
			} else {
				proj.ResolvedSummary = fmt.Sprintf("已归档 %d/%d 膜片 ECL (ROI %d)", capN, len(m.Strips), roiN)
			}
			proj.ActualSummary = formatWave4CompletionActual(op.Status, proj.ResolvedSummary, capN > 0)
		}

	case "group_mastermix":
		if op.MasterMix != nil {
			mm := op.MasterMix.Model
			plan := op.MasterMix.Plan
			done := 0
			for _, s := range op.MasterMix.Steps {
				if s.Checked {
					done++
				}
			}
			totalSteps := len(op.MasterMix.Steps)
			proj.UnitLabel = "加样步序"
			proj.TotalUnits = totalSteps
			proj.RecordedUnits = done
			proj.TargetBadge = fmt.Sprintf("%d/%d 加样步序", done, totalSteps)
			tplUL := math.Max(0, (plan.TotalRxnBudgetUL-plan.MasterMixPerWellUL)*float64(plan.ReactionCount))
			proj.PlannedSummary = fmt.Sprintf("%d 反应 × %.1f µL (+%.0f%%) · 母液 %.2f µL + 模板单孔 %.1f µL",
				plan.ReactionCount, plan.ReactionVolUL, plan.OveragePct, plan.MasterMixTotalUL, tplUL)
			if len(op.ResolvedWells) > 0 && mm.SourceMode == "bound" {
				proj.PlannedSummary += fmt.Sprintf(" · 绑定 %s", mm.TargetRef.ContainerID)
			}
			proj.ResolvedSummary = fmt.Sprintf("按序确认 %d/%d 步", done, totalSteps)
			proj.ActualSummary = formatWave4CompletionActual(op.Status, proj.ResolvedSummary, done > 0)
		}

	case "thermocycler":
		if op.Thermocycler != nil {
			tc := op.Thermocycler.Model
			ev := op.Thermocycler.Eval
			rec := 0
			if op.Thermocycler.ConfirmedAt != nil {
				rec = 1
			}
			proj.UnitLabel = "程序"
			proj.TotalUnits = 1
			proj.RecordedUnits = rec
			proj.TargetBadge = fmt.Sprintf("%d/1 程序 (×%d)", rec, ev.TotalCycles)
			planSec := int(ev.TotalSec)
			proj.PlannedSummary = fmt.Sprintf("计划 %s (%ds) · ×%d 循环 · 热盖 %.0f°C",
				formatSecHMS(planSec), planSec, ev.TotalCycles, tc.LidTempC)
			if op.Thermocycler.ActualSec != nil {
				actSec := *op.Thermocycler.ActualSec
				deltaSec := actSec - planSec
				pct := 0.0
				if planSec > 0 {
					pct = float64(deltaSec) / float64(planSec) * 100.0
				}
				lidStr := fmt.Sprintf("%.0f°C", tc.LidTempC)
				if op.Thermocycler.ActualLidTempC != nil {
					lidStr = fmt.Sprintf("%.1f°C", *op.Thermocycler.ActualLidTempC)
				}
				proj.ResolvedSummary = fmt.Sprintf("实测 %s (%ds) · 热盖 %s", formatSecHMS(actSec), actSec, lidStr)
				if deltaSec != 0 {
					proj.DeviationSummary = fmt.Sprintf("%+ds (%s, %+.1f%%)", deltaSec, formatSignedSec(deltaSec), pct)
				}
				if op.Status == RunOpCompleted {
					proj.ActualSummary = fmt.Sprintf("%s · 操作已确认完成", proj.ResolvedSummary)
				} else {
					proj.ActualSummary = fmt.Sprintf("%s（仪器计时已完成，操作尚待确认完成）", proj.ResolvedSummary)
				}
			} else {
				proj.ResolvedSummary = "待记录上机实测"
			}
		}

	case "step":
		done := 0
		for _, ci := range op.CheckItems {
			if ci.Checked {
				done++
			}
		}
		proj.UnitLabel = "项"
		proj.TotalUnits = len(op.CheckItems)
		proj.RecordedUnits = done
		proj.TargetBadge = fmt.Sprintf("%d/%d 项", done, len(op.CheckItems))
		proj.PlannedSummary = fmt.Sprintf("工作流步骤 · %d 项核对", len(op.CheckItems))
		proj.ResolvedSummary = fmt.Sprintf("完成核对 %d/%d", done, len(op.CheckItems))
	}
	return proj
}

func formatWave4CompletionActual(status RunOperationStatus, detail string, hasAny bool) string {
	switch status {
	case RunOpCompleted:
		return detail + " · 已确认完成"
	case RunOpSkipped:
		return "已跳过"
	default:
		if hasAny {
			return detail + "（部分记录，尚待确认完成）"
		}
		return "待执行记录"
	}
}

func formatSecHMS(sec int) string {
	if sec < 0 {
		sec = 0
	}
	m := sec / 60
	s := sec % 60
	if s == 0 {
		return fmt.Sprintf("%d 分钟", m)
	}
	return fmt.Sprintf("%d 分 %d 秒", m, s)
}

func formatSignedSec(delta int) string {
	sign := "+"
	if delta < 0 {
		sign = "-"
		delta = -delta
	}
	m := delta / 60
	s := delta % 60
	if m == 0 {
		return fmt.Sprintf("%s%d 秒", sign, s)
	}
	if s == 0 {
		return fmt.Sprintf("%s%d 分钟", sign, m)
	}
	return fmt.Sprintf("%s%d 分 %d 秒", sign, m, s)
}

func projectWave5RunOperation(op RunOperationRecord) RunOperationProjection {
	w5 := op.Wave5
	proj := RunOperationProjection{
		PlannedSummary:  "—",
		ResolvedSummary: "—",
		ActualSummary:   runOpActualSummary(op),
	}
	if w5 == nil {
		return proj
	}
	switch w5.SubKind {
	case Wave5Factorial:
		if w5.Factorial != nil {
			sum := coreasterdoc.EvaluateFactorialMatrix(*w5.Factorial)
			conf := len(w5.ConfirmedCells)
			proj.UnitLabel = "条件格"
			proj.TotalUnits = sum.CellCount
			proj.RecordedUnits = conf
			proj.TargetBadge = fmt.Sprintf("%d/%d 条件格", conf, sum.CellCount)
			proj.PlannedSummary = fmt.Sprintf("%d 因素 × %d 条件格 · 独立生物学 n=%d (复孔 %d)", sum.FactorCount, sum.CellCount, sum.TotalBiologicalUnits, sum.TotalTechnicalWells)
			proj.ResolvedSummary = fmt.Sprintf("已确认执行 %d/%d 条件格 (Seed %d)", conf, sum.CellCount, w5.Factorial.Seed)
			proj.ActualSummary = formatWave4CompletionActual(op.Status, proj.ResolvedSummary, conf > 0)
		}
	case Wave5WorkflowDAG:
		if w5.WorkflowDAG != nil {
			ev := coreasterdoc.EvaluateWorkflowDAG(*w5.WorkflowDAG)
			total := len(w5.WorkflowDAG.Nodes)
			proj.UnitLabel = "节点"
			proj.TotalUnits = total
			proj.RecordedUnits = ev.DoneCount
			proj.TargetBadge = fmt.Sprintf("%d/%d 节点", ev.DoneCount, total)
			proj.PlannedSummary = fmt.Sprintf("%d 并行分支 · 关键路径 %.0f min", ev.BranchCount, ev.CriticalPathMin)
			proj.ResolvedSummary = fmt.Sprintf("已推进 %d/%d DAG 节点 (拓扑无环)", ev.DoneCount, total)
			proj.ActualSummary = formatWave4CompletionActual(op.Status, proj.ResolvedSummary, ev.DoneCount > 0)
		}
	case Wave5AliquotTransfer:
		if w5.Aliquot != nil {
			ev := coreasterdoc.EvaluateAliquotTransfer(*w5.Aliquot)
			totalRows := len(w5.Aliquot.Rows)
			proj.UnitLabel = "分装管"
			proj.TotalUnits = ev.TotalAliquots
			proj.RecordedUnits = ev.ConfirmedRows
			proj.TargetBadge = fmt.Sprintf("%d/%d 组 · %d 分装管", ev.ConfirmedRows, totalRows, ev.TotalAliquots)
			proj.PlannedSummary = fmt.Sprintf("%d 来源 → %d 分装管 · 净分装 %.0f + 死体积 %.0f µL (总余 %.0f µL)", totalRows, ev.TotalAliquots, ev.TotalDispensedUL, ev.TotalDeadUL, ev.TotalRemainingUL)
			proj.ResolvedSummary = fmt.Sprintf("已完成分装 %d/%d 组（体积守恒通过）", ev.ConfirmedRows, totalRows)
			proj.ActualSummary = formatWave4CompletionActual(op.Status, proj.ResolvedSummary, ev.ConfirmedRows > 0)
		}
	case Wave5QCGate:
		if w5.QCGate != nil {
			ev := coreasterdoc.EvaluateQCGates(*w5.QCGate)
			decided := ev.PassedCount + ev.FailedCount
			proj.UnitLabel = "QC 门控"
			proj.TotalUnits = ev.TotalGates
			proj.RecordedUnits = decided
			proj.TargetBadge = fmt.Sprintf("%d/%d QC 门控", decided, ev.TotalGates)
			proj.PlannedSummary = fmt.Sprintf("%d 项 If/Else 质控门控", ev.TotalGates)
			proj.ResolvedSummary = fmt.Sprintf("通过 %d · 未通过 %d · 待判 %d", ev.PassedCount, ev.FailedCount, ev.PendingCount)
			if ev.HasAbortTriggered {
				proj.DeviationSummary = "触发止损终止：" + ev.AbortedSummary
			}
			proj.ActualSummary = formatWave4CompletionActual(op.Status, proj.ResolvedSummary, decided > 0)
		}
	case Wave5ScheduleCalendar:
		if w5.Schedule != nil {
			ev := coreasterdoc.EvaluateScheduleCalendar(*w5.Schedule)
			totalEv := len(w5.Schedule.Events)
			proj.UnitLabel = "日程事件"
			proj.TotalUnits = totalEv
			proj.RecordedUnits = ev.DoneCount
			proj.TargetBadge = fmt.Sprintf("%d/%d 日程事件", ev.DoneCount, totalEv)
			plannedCal := w5.PlannedSchedule
			if plannedCal == nil {
				plannedCal = w5.Schedule
			}
			pev := coreasterdoc.EvaluateScheduleCalendar(*plannedCal)
			proj.PlannedSummary = fmt.Sprintf("冻结计划 锚点 %s · 跨度 D%d–D%d (%d 项)", plannedCal.Anchor, pev.MinDay, pev.MaxDay, len(plannedCal.Events))
			proj.ResolvedSummary = fmt.Sprintf("执行日程 D%d–D%d · 已完成 %d/%d 项 (联动顺延 %d 项)", ev.MinDay, ev.MaxDay, ev.DoneCount, totalEv, ev.ShiftedCount)
			if len(w5.Schedule.ShiftLog) > 0 {
				proj.DeviationSummary = strings.Join(w5.Schedule.ShiftLog, "；")
			}
			proj.ActualSummary = formatWave4CompletionActual(op.Status, proj.ResolvedSummary, ev.DoneCount > 0 || ev.ShiftedCount > 0)
		}
	case Wave5GroupCompare:
		if w5.GroupCompare != nil {
			ev := coreasterdoc.EvaluateGroupCompare(*w5.GroupCompare)
			blindLabel := "盲态显示遮罩中"
			rec := 0
			if !w5.GroupCompare.Blinded {
				blindLabel = "已审计解盲"
				rec = 1
			}
			proj.UnitLabel = "统计对照"
			proj.TotalUnits = 1
			proj.RecordedUnits = rec
			proj.TargetBadge = fmt.Sprintf("%d/1 统计对照", rec)
			scale := firstNonEmpty(w5.GroupCompare.TestScale, "delta_ct")
			proj.PlannedSummary = fmt.Sprintf("%s · %s (检验尺度 %s · 对照 %s)", w5.GroupCompare.CompareMode, w5.GroupCompare.TestKind, scale, w5.GroupCompare.ControlGroup)
			if ev.Comparison != nil {
				if !ev.Comparison.Estimable {
					proj.ResolvedSummary = fmt.Sprintf("%s · n=%d · 不可估计 (%s)", blindLabel, ev.Comparison.TotalBiologicalUnits, ev.Comparison.InestimableReason)
				} else {
					proj.ResolvedSummary = fmt.Sprintf("%s · n=%d · %s=%.2f p=%.4f (%s)", blindLabel, ev.Comparison.TotalBiologicalUnits, ev.Comparison.StatisticName, ev.Comparison.Statistic, ev.Comparison.PValue, ev.Comparison.TestLabel)
				}
			} else if ev.Error != "" {
				proj.ResolvedSummary = fmt.Sprintf("%s · %s", blindLabel, ev.Error)
			} else {
				proj.ResolvedSummary = blindLabel
			}
			if len(w5.GroupCompare.UnblindAudit) > 0 {
				last := w5.GroupCompare.UnblindAudit[len(w5.GroupCompare.UnblindAudit)-1]
				proj.DeviationSummary = fmt.Sprintf("解盲审计：%s (%s)", last.Reason, last.Operator)
			}
			proj.ActualSummary = formatWave4CompletionActual(op.Status, proj.ResolvedSummary, !w5.GroupCompare.Blinded || len(w5.GroupCompare.Rows) > 0)
		}
	}
	return proj
}
