package main

import (
	"fmt"
	"strings"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/theme"
	"github.com/LLLin000/AsterCore/vizui"
	"github.com/LLLin000/AsterUI/components"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) renderWave5RunPanel(relPath string, run *asterdoc.ScientificRun, op *asterdoc.RunOperationRecord) {
	if op == nil || op.Wave5 == nil {
		return
	}
	w5 := op.Wave5
	tok := theme.GetTokens(ui.Current().Theme())

	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12)),
		style.Radius(float32(tok.PanelRadius)),
		style.Background(tok.Surface),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		switch w5.SubKind {
		case asterdoc.Wave5Factorial:
			if w5.Factorial == nil {
				return
			}
			st := &vizui.FactorialMatrixState{ID: op.OperationID + "-run", Model: *w5.Factorial, ReadOnly: true, Rev: ui.NewSignal(uint64(1))}
			vizui.RenderFactorialMatrixContent(tok.Tokens, st, runHeatmapMobile())
			if run.Status == asterdoc.RunStatusRunning {
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					for _, cell := range w5.Factorial.Cells {
						c := cell
						done := w5.ConfirmedCells != nil && w5.ConfirmedCells[c.ID]
						lbl := fmt.Sprintf("确认样本格 %s (%s)", c.ID, c.GroupLabel)
						if done {
							lbl = fmt.Sprintf("已执行 %s (%s) ✓", c.ID, c.GroupLabel)
						}
						vt := components.ButtonPrimary
						if done {
							vt = components.ButtonSecondary
						}
						btn := components.Button(lbl, vt).Style(style.AlignSelf(style.Start), style.Padding(float32(tok.Spacing4), float32(tok.Spacing16)))
						theme.ApplyTactilePress(btn)
						btn.OnClick(func() {
							if err := asterdoc.ConfirmRunFactorialCell(run, op.OperationID, c.ID, time.Now()); err != nil {
								a.setRunError(relPath, err.Error())
								a.invalidateUI()
								return
							}
							a.saveUpdatedRun(relPath, run)
						})
					}
				})
			}

		case asterdoc.Wave5WorkflowDAG:
			if w5.WorkflowDAG == nil {
				return
			}
			st := &vizui.WorkflowDAGState{ID: op.OperationID + "-run", Model: *w5.WorkflowDAG, ReadOnly: true, Rev: ui.NewSignal(uint64(1))}
			vizui.RenderWorkflowDAGContent(tok.Tokens, st, runHeatmapMobile())
			if run.Status == asterdoc.RunStatusRunning {
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					for _, n := range w5.WorkflowDAG.Nodes {
						node := n
						done := node.Status == "done"
						lbl := fmt.Sprintf("完成步骤 %s", node.Title)
						if done {
							lbl = fmt.Sprintf("节点 %s 已完 ✓", node.ID)
						}
						vt := components.ButtonPrimary
						if done {
							vt = components.ButtonSecondary
						}
						btn := components.Button(lbl, vt).Style(style.AlignSelf(style.Start), style.Padding(float32(tok.Spacing4), float32(tok.Spacing16)))
						theme.ApplyTactilePress(btn)
						btn.OnClick(func() {
							if err := asterdoc.ToggleRunDAGNode(run, op.OperationID, node.ID, time.Now()); err != nil {
								a.setRunError(relPath, err.Error())
								a.invalidateUI()
								return
							}
							a.saveUpdatedRun(relPath, run)
						})
					}
				})
			}

		case asterdoc.Wave5AliquotTransfer:
			if w5.Aliquot == nil {
				return
			}
			st := &vizui.AliquotTransferState{ID: op.OperationID + "-run", Model: *w5.Aliquot, ReadOnly: true, Rev: ui.NewSignal(uint64(1))}
			vizui.RenderAliquotTransferContent(tok.Tokens, st, runHeatmapMobile())
			if run.Status == asterdoc.RunStatusRunning {
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					for _, r := range w5.Aliquot.Rows {
						row := r
						lbl := fmt.Sprintf("确认分装 %s (%d 管)", row.SourceID, len(row.DestIDs))
						if row.Confirmed {
							lbl = fmt.Sprintf("已分装 %s ✓", row.SourceID)
						}
						vt := components.ButtonPrimary
						if row.Confirmed {
							vt = components.ButtonSecondary
						}
						btn := components.Button(lbl, vt).Style(style.AlignSelf(style.Start), style.Padding(float32(tok.Spacing4), float32(tok.Spacing16)))
						theme.ApplyTactilePress(btn)
						btn.OnClick(func() {
							planned := float64(len(row.DestIDs))*row.AliquotVolUL + row.DeadVolUL
							if err := asterdoc.ConfirmRunAliquotRow(run, op.OperationID, row.ID, planned, time.Now()); err != nil {
								a.setRunError(relPath, err.Error())
								a.invalidateUI()
								return
							}
							a.saveUpdatedRun(relPath, run)
						})
					}
				})
			}

		case asterdoc.Wave5QCGate:
			if w5.QCGate == nil {
				return
			}
			st := &vizui.QCGateState{ID: op.OperationID + "-run", Model: *w5.QCGate, ReadOnly: true, Rev: ui.NewSignal(uint64(1))}
			vizui.RenderQCGateContent(tok.Tokens, st, runHeatmapMobile())
			if run.Status == asterdoc.RunStatusRunning {
				ui.Column().Style(
					style.Width(style.Fill),
					style.Radius(float32(tok.PanelRadius)),
					style.Background(tok.Elevated),
					style.BorderWidth(1),
					style.BorderColor(tok.BorderSubtle),
				).Children(func() {
					for idx, g := range w5.QCGate.Gates {
						gate := g
						if idx > 0 {
							ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
						}
						ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Text(gate.Label).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
							ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
								pVar := components.ButtonPrimary
								if gate.Outcome == "pass" {
									pVar = components.ButtonSecondary
								}
								fVar := components.ButtonOutline
								if gate.Outcome == "fail" {
									fVar = components.ButtonSecondary
								}
								passBtn := components.Button("放行通过", pVar).Style(style.AlignSelf(style.Start), style.Padding(float32(tok.Spacing4), float32(tok.Spacing16)))
								theme.ApplyTactilePress(passBtn)
								passBtn.OnClick(func() {
									if err := asterdoc.RecordRunQCGateOutcome(run, op.OperationID, gate.ID, "pass", "质控放行", time.Now()); err != nil {
										a.setRunError(relPath, err.Error())
										a.invalidateUI()
										return
									}
									a.saveUpdatedRun(relPath, run)
								})
								failBtn := components.Button("判定失败", fVar).Style(style.AlignSelf(style.Start), style.Padding(float32(tok.Spacing4), float32(tok.Spacing16)))
								theme.ApplyTactilePress(failBtn)
								failBtn.OnClick(func() {
									if err := asterdoc.RecordRunQCGateOutcome(run, op.OperationID, gate.ID, "fail", "未达 QC 阈值", time.Now()); err != nil {
										a.setRunError(relPath, err.Error())
										a.invalidateUI()
										return
									}
									a.saveUpdatedRun(relPath, run)
								})
							})
						})
					}
				})
			}

		case asterdoc.Wave5ScheduleCalendar:
			if w5.Schedule == nil {
				return
			}
			st := &vizui.ScheduleCalendarState{ID: op.OperationID + "-run", Model: *w5.Schedule, ReadOnly: true, Rev: ui.NewSignal(uint64(1))}
			vizui.RenderScheduleCalendarContent(tok.Tokens, st, runHeatmapMobile())
			if run.Status == asterdoc.RunStatusRunning {
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					for _, ev := range w5.Schedule.Events {
						event := ev
						doneLbl := fmt.Sprintf("完成日程 %s (D%d)", event.ID, event.DayOffset)
						if event.Status == "done" {
							doneLbl = fmt.Sprintf("已完成 %s (D%d) ✓", event.ID, event.DayOffset)
						}
						vt := components.ButtonPrimary
						if event.Status == "done" {
							vt = components.ButtonSecondary
						}
						doneBtn := components.Button(doneLbl, vt).Style(style.AlignSelf(style.Start), style.Padding(float32(tok.Spacing4), float32(tok.Spacing16)))
						theme.ApplyTactilePress(doneBtn)
						doneBtn.OnClick(func() {
							if err := asterdoc.MarkRunScheduleEventDone(run, op.OperationID, event.ID, time.Now()); err != nil {
								a.setRunError(relPath, err.Error())
								a.invalidateUI()
								return
							}
							a.saveUpdatedRun(relPath, run)
						})
						components.Button(fmt.Sprintf("%s 顺延 +1d", event.ID), components.ButtonGhost).OnClick(func() {
							if _, err := asterdoc.ShiftRunScheduleEvent(run, op.OperationID, event.ID, 1, "实验窗口微调 +1 天", time.Now()); err != nil {
								a.setRunError(relPath, err.Error())
								a.invalidateUI()
								return
							}
							a.saveUpdatedRun(relPath, run)
						})
					}
				})
			}

		case asterdoc.Wave5GroupCompare:
			if w5.GroupCompare == nil {
				return
			}
			var st *vizui.GroupCompareState
			st = &vizui.GroupCompareState{
				ID:       op.OperationID + "-run",
				Model:    *w5.GroupCompare,
				ReadOnly: run.Status != asterdoc.RunStatusRunning,
				Rev:      ui.NewSignal(uint64(1)),
				OnChange: func() {
					*w5.GroupCompare = st.Model
					a.saveUpdatedRun(relPath, run)
				},
				OnUnblind: func() {
					if err := asterdoc.UnblindRunGroupCompare(run, op.OperationID, "Principal Investigator", "Run 末期统计分析核查解盲", time.Now()); err != nil {
						a.setRunError(relPath, err.Error())
						a.invalidateUI()
						return
					}
					a.saveUpdatedRun(relPath, run)
				},
			}
			vizui.RenderGroupCompareContent(tok.Tokens, st, runHeatmapMobile())
		}

		if strings.TrimSpace(w5.LastActionNote) != "" {
			ui.Text("最新执行记录：" + w5.LastActionNote).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
		}
	})
}
