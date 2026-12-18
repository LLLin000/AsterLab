package main

import (
	"fmt"
	"strings"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/theme"
	"github.com/LLLin000/AsterCore/vizui"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/craft"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) renderWave6RunPanel(relPath string, run *asterdoc.ScientificRun, op *asterdoc.RunOperationRecord) {
	if op == nil || op.Wave6 == nil {
		return
	}
	w6 := op.Wave6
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
		switch w6.SubKind {
		case asterdoc.Wave6CryoBox:
			if w6.CryoBox == nil {
				return
			}
			vizui.RenderCryoBoxContent(tok.Tokens, &vizui.CryoBoxState{ID: op.OperationID + "-run", Model: *w6.CryoBox, ReadOnly: true, Rev: ui.NewSignal(uint64(1))}, runHeatmapMobile())
			if run.Status == asterdoc.RunStatusRunning {
				renderRunChecklistGroup(tok, func() {
					rowIdx := 0
					for _, sl := range w6.CryoBox.Slots {
						if !sl.Occupied {
							continue
						}
						slot := sl.Slot
						if rowIdx > 0 {
							ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
						}
						rowIdx++
						done := w6.ConfirmedSlots != nil && w6.ConfirmedSlots[slot]
						title := slot
						if strings.TrimSpace(sl.SampleID) != "" {
							title = fmt.Sprintf("%s · %s", slot, sl.SampleID)
						}
						sub := strings.TrimSpace(sl.CellLine)
						if sub == "" {
							sub = "冻存管入库确认"
						}
						meta := "待入库"
						if done {
							meta = "已入库 ✓"
						}
						craft.CheckableChecklistRow(tok.Tokens, op.OperationID+"-cryo-"+slot, title, sub, meta, done, false, func() {
							if err := asterdoc.ConfirmRunWave6Slot(run, op.OperationID, slot, time.Now()); err != nil {
								a.setRunError(relPath, err.Error())
								a.invalidateUI()
								return
							}
							a.saveUpdatedRun(relPath, run)
						})
					}
				})
			}

		case asterdoc.Wave6CultureDish:
			if w6.CultureDish == nil {
				return
			}
			vizui.RenderCultureDishContent(tok.Tokens, &vizui.CultureDishState{ID: op.OperationID + "-run", Model: *w6.CultureDish, ReadOnly: true, Rev: ui.NewSignal(uint64(1))}, runHeatmapMobile())
			if run.Status == asterdoc.RunStatusRunning {
				renderRunChecklistGroup(tok, func() {
					for idx, sl := range w6.CultureDish.Slots {
						slot := sl.Slot
						if idx > 0 {
							ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
						}
						done := w6.ConfirmedSlots != nil && w6.ConfirmedSlots[slot]
						title := slot
						if strings.TrimSpace(sl.Group) != "" {
							title = fmt.Sprintf("%s · %s", slot, sl.Group)
						}
						sub := strings.TrimSpace(sl.SampleID)
						if strings.TrimSpace(sl.InsertID) != "" {
							if sub != "" {
								sub += " · "
							}
							sub += "小室 " + sl.InsertID
						}
						meta := "待确认"
						if done {
							meta = "已确认 ✓"
						}
						craft.CheckableChecklistRow(tok.Tokens, op.OperationID+"-dish-"+slot, title, sub, meta, done, false, func() {
							if err := asterdoc.ConfirmRunWave6Slot(run, op.OperationID, slot, time.Now()); err != nil {
								a.setRunError(relPath, err.Error())
								a.invalidateUI()
								return
							}
							a.saveUpdatedRun(relPath, run)
						})
					}
				})
			}

		case asterdoc.Wave6AnimalCage:
			if w6.AnimalCage == nil {
				return
			}
			vizui.RenderAnimalCageContent(tok.Tokens, &vizui.AnimalCageState{ID: op.OperationID + "-run", Model: *w6.AnimalCage, ReadOnly: true, Rev: ui.NewSignal(uint64(1))}, runHeatmapMobile())
			if run.Status == asterdoc.RunStatusRunning {
				renderRunChecklistGroup(tok, func() {
					for idx, an := range w6.AnimalCage.Animals {
						slot := an.Slot
						if idx > 0 {
							ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
						}
						done := w6.ConfirmedSlots != nil && w6.ConfirmedSlots[slot]
						meta := "待采样"
						if done {
							meta = "已采样 ✓"
						}
						craft.CheckableChecklistRow(tok.Tokens, op.OperationID+"-cage-"+an.AnimalID, an.AnimalID, "笼位 "+slot, meta, done, false, func() {
							if err := asterdoc.ConfirmRunWave6Slot(run, op.OperationID, slot, time.Now()); err != nil {
								a.setRunError(relPath, err.Error())
								a.invalidateUI()
								return
							}
							a.saveUpdatedRun(relPath, run)
						})
					}
				})
			}

		case asterdoc.Wave6Randomization:
			if w6.Randomization == nil {
				return
			}
			vizui.RenderRandomizationContent(tok.Tokens, &vizui.RandomizationState{ID: op.OperationID + "-run", Model: *w6.Randomization, ReadOnly: true, Rev: ui.NewSignal(uint64(1))}, runHeatmapMobile())
			if run.Status == asterdoc.RunStatusRunning {
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
					done := op.Status == asterdoc.RunOpCompleted
					lbl := "确认按盲码执行全部随机分组"
					vt := components.ButtonPrimary
					if done {
						lbl = "已完成 ✓"
						vt = components.ButtonSecondary
					}
					btn := components.Button(lbl, vt).Style(style.AlignSelf(style.Start), style.Padding(float32(tok.Spacing4), float32(tok.Spacing16)))
					theme.ApplyTactilePress(btn)
					btn.OnClick(func() {
						if err := asterdoc.ConfirmRunRandomizationAll(run, op.OperationID, time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
				})
			}

		case asterdoc.Wave6Centrifuge:
			if w6.Centrifuge == nil {
				return
			}
			vizui.RenderCentrifugeContent(tok.Tokens, &vizui.CentrifugeState{ID: op.OperationID + "-run", Model: *w6.Centrifuge, ReadOnly: true, Rev: ui.NewSignal(uint64(1))}, runHeatmapMobile())
			if run.Status == asterdoc.RunStatusRunning {
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
					lbl := "确认离心上机完成"
					vt := components.ButtonPrimary
					if w6.CentrifugeDone {
						lbl = "已确认离心完成 ✓"
						vt = components.ButtonSecondary
					}
					btn := components.Button(lbl, vt).Style(style.AlignSelf(style.Start), style.Padding(float32(tok.Spacing4), float32(tok.Spacing16)))
					theme.ApplyTactilePress(btn)
					btn.OnClick(func() {
						if err := asterdoc.ConfirmRunWave6ExecutionFlag(run, op.OperationID, "离心参数按计划执行", time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
				})
			}

		case asterdoc.Wave6Molarity:
			if w6.Molarity == nil {
				return
			}
			vizui.RenderMolarityContent(tok.Tokens, &vizui.MolarityState{ID: op.OperationID + "-run", Model: *w6.Molarity, ReadOnly: true, Rev: ui.NewSignal(uint64(1))}, runHeatmapMobile())
			if run.Status == asterdoc.RunStatusRunning {
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
					lbl := "确认称量并定容完成"
					vt := components.ButtonPrimary
					if w6.MolarityDone {
						lbl = "已确认摩尔配液 ✓"
						vt = components.ButtonSecondary
					}
					btn := components.Button(lbl, vt).Style(style.AlignSelf(style.Start), style.Padding(float32(tok.Spacing4), float32(tok.Spacing16)))
					theme.ApplyTactilePress(btn)
					btn.OnClick(func() {
						if err := asterdoc.ConfirmRunWave6ExecutionFlag(run, op.OperationID, "称量定容确认完成", time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
				})
			}

		case asterdoc.Wave6ReagentBudget:
			if w6.ReagentBudget == nil {
				return
			}
			vizui.RenderReagentBudgetContent(tok.Tokens, &vizui.ReagentBudgetState{ID: op.OperationID + "-run", Model: *w6.ReagentBudget, ReadOnly: true, Rev: ui.NewSignal(uint64(1))}, runHeatmapMobile())
			if run.Status == asterdoc.RunStatusRunning {
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
					done := op.Status == asterdoc.RunOpCompleted
					lbl := "确认库存与批号核对完成"
					vt := components.ButtonPrimary
					if done {
						lbl = "已完成 ✓"
						vt = components.ButtonSecondary
					}
					btn := components.Button(lbl, vt).Style(style.AlignSelf(style.Start), style.Padding(float32(tok.Spacing4), float32(tok.Spacing16)))
					theme.ApplyTactilePress(btn)
					btn.OnClick(func() {
						if err := asterdoc.ConfirmRunWave6ExecutionFlag(run, op.OperationID, "批号与余量核对通过", time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
				})
			}

		case asterdoc.Wave6MultilayerStack:
			if w6.MultilayerStack == nil {
				return
			}
			vizui.RenderMultilayerStackContent(tok.Tokens, &vizui.MultilayerStackState{ID: op.OperationID + "-run", Model: *w6.MultilayerStack, ReadOnly: true, Rev: ui.NewSignal(uint64(1))}, runHeatmapMobile())
			if run.Status == asterdoc.RunStatusRunning {
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
					done := op.Status == asterdoc.RunOpCompleted
					lbl := "确认多层实测厚度"
					vt := components.ButtonPrimary
					if done {
						lbl = "已完成 ✓"
						vt = components.ButtonSecondary
					}
					btn := components.Button(lbl, vt).Style(style.AlignSelf(style.Start), style.Padding(float32(tok.Spacing4), float32(tok.Spacing16)))
					theme.ApplyTactilePress(btn)
					btn.OnClick(func() {
						if err := asterdoc.ConfirmRunWave6ExecutionFlag(run, op.OperationID, "台阶仪实测确认", time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
				})
			}

		case asterdoc.Wave6QuantCanvas:
			if w6.QuantCanvas == nil {
				return
			}
			vizui.RenderQuantCanvasContent(tok.Tokens, &vizui.QuantCanvasState{ID: op.OperationID + "-run", Model: *w6.QuantCanvas, ReadOnly: true, Rev: ui.NewSignal(uint64(1))}, runHeatmapMobile())
			if run.Status == asterdoc.RunStatusRunning {
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
					done := op.Status == asterdoc.RunOpCompleted
					lbl := "确认实测几何测量结果"
					vt := components.ButtonPrimary
					if done {
						lbl = "已完成 ✓"
						vt = components.ButtonSecondary
					}
					btn := components.Button(lbl, vt).Style(style.AlignSelf(style.Start), style.Padding(float32(tok.Spacing4), float32(tok.Spacing16)))
					theme.ApplyTactilePress(btn)
					btn.OnClick(func() {
						if err := asterdoc.ConfirmRunWave6ExecutionFlag(run, op.OperationID, "已完成物理标尺校准与测距", time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
				})
			}
		}

		if strings.TrimSpace(w6.LastActionNote) != "" {
			ui.Text("最新执行记录：" + w6.LastActionNote).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
		}
	})
}
