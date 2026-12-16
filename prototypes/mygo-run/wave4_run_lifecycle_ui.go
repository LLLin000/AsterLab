package main

import (
	"fmt"
	"strings"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/theme"
	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/vizui"
	"github.com/LLLin000/AsterUI/components"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) renderWave4RunGelLanesPanel(relPath string, run *asterdoc.ScientificRun, op *asterdoc.RunOperationRecord, plate *asterdoc.Plate) bool {
	if op == nil || op.GelLanes == nil {
		return false
	}
	tok := theme.GetTokens(ui.Current().Theme())
	st := &vizui.GelLanesState{
		ID:       op.OperationID + "-run",
		Model:    op.GelLanes.Model,
		ReadOnly: true,
		Rev:      ui.NewSignal(uint64(1)),
	}
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12)),
		style.Radius(float32(tok.PanelRadius)),
		style.Background(tok.Surface),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		vizui.RenderGelLanesContent(tok.Tokens, st, runHeatmapMobile())
		if run.Status == asterdoc.RunStatusRunning {
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				for _, lane := range op.GelLanes.Model.Lanes {
					ln := lane
					done := op.GelLanes.ConfirmedLanes[ln.LaneNo]
					lbl := fmt.Sprintf("确认上样 L%d (%.0f µL)", ln.LaneNo, ln.LoadVolUL)
					if done {
						lbl = fmt.Sprintf("L%d 已上样 %.0f µL ✓", ln.LaneNo, op.GelLanes.ActualVolUL[ln.LaneNo])
					}
					variant := components.ButtonOutline
					if done {
						variant = components.ButtonPrimary
					}
					btn := components.Button(lbl, variant).Style(
						style.AlignSelf(style.Start),
						style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
					)
					theme.ApplyTactilePress(btn)
					btn.OnClick(func() {
						if err := asterdoc.ConfirmRunGelLane(run, op.OperationID, ln.LaneNo, ln.LoadVolUL, "", time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
				}
			})
		}
	})
	return true
}

func (a *app) renderWave4RunWBMembranePanel(relPath string, run *asterdoc.ScientificRun, op *asterdoc.RunOperationRecord) {
	if op == nil || op.WBMembrane == nil {
		return
	}
	tok := theme.GetTokens(ui.Current().Theme())
	gelLabel := ""
	if gelRef := strings.TrimSpace(op.WBMembrane.Model.GelRef); gelRef != "" {
		if run != nil && strings.TrimSpace(run.FrozenDesignSource) != "" {
			if frozenDoc, err := asterdoc.Parse(run.FrozenDesignSource); err == nil && frozenDoc != nil {
				gelLabel = asterdoc.ResolvePlateDisplayTitle(frozenDoc, gelRef)
			}
		}
		if gelLabel == "" && strings.TrimSpace(op.ContainerTitle) != "" && (op.ContainerID == "" || op.ContainerID == gelRef) && strings.TrimSpace(op.ContainerTitle) != gelRef {
			gelLabel = strings.TrimSpace(op.ContainerTitle)
		}
	}
	st := &vizui.WBMembraneState{
		ID:       op.OperationID + "-run",
		Model:    op.WBMembrane.Model,
		GelLabel: gelLabel,
		ReadOnly: true,
		Rev:      ui.NewSignal(uint64(1)),
	}
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12)),
		style.Radius(float32(tok.PanelRadius)),
		style.Background(tok.Surface),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		vizui.RenderWBMembraneContent(tok.Tokens, st, runHeatmapMobile())
	})
}

func (a *app) renderWave4RunThermocyclerPanel(relPath string, run *asterdoc.ScientificRun, op *asterdoc.RunOperationRecord) {
	if op == nil || op.Thermocycler == nil {
		return
	}
	tok := theme.GetTokens(ui.Current().Theme())
	st := &vizui.ThermocyclerState{
		ID:       op.OperationID + "-run",
		Model:    op.Thermocycler.Model,
		ReadOnly: true,
		Rev:      ui.NewSignal(uint64(1)),
	}
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12)),
		style.Radius(float32(tok.PanelRadius)),
		style.Background(tok.Surface),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		vizui.RenderThermocyclerContent(tok.Tokens, st, runHeatmapMobile())
		if run.Status == asterdoc.RunStatusRunning {
			lbl := fmt.Sprintf("确认上机完成 (%s · 热盖 %.0f°C)", coreasterdoc.FormatCompactMin(op.Thermocycler.Eval.TotalSec/60.0), op.Thermocycler.Model.LidTempC)
			variant := components.ButtonPrimary
			if op.Thermocycler.ConfirmedAt != nil {
				lbl = fmt.Sprintf("已确认热循环实测 %s ✓", coreasterdoc.FormatCompactMin(float64(*op.Thermocycler.ActualSec)/60.0))
				variant = components.ButtonSecondary
			}
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Justify(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
				btn := components.Button(lbl, variant).Style(
					style.AlignSelf(style.Start),
					style.Padding(float32(tok.Spacing4), float32(tok.Spacing16)),
				)
				theme.ApplyTactilePress(btn)
				btn.OnClick(func() {
					if err := asterdoc.ConfirmRunThermocyclerActual(run, op.OperationID, int(op.Thermocycler.Eval.TotalSec), op.Thermocycler.Model.LidTempC, "热循环上机完成", time.Now()); err != nil {
						a.setRunError(relPath, err.Error())
						a.invalidateUI()
						return
					}
					a.saveUpdatedRun(relPath, run)
				})
			})
		}
	})
}

func (a *app) renderWave4RunMasterMixPanel(relPath string, run *asterdoc.ScientificRun, op *asterdoc.RunOperationRecord) {
	if op == nil || op.MasterMix == nil {
		return
	}
	tok := theme.GetTokens(ui.Current().Theme())
	st := &vizui.MasterMixState{
		ID:       op.OperationID + "-run",
		Model:    op.MasterMix.Model,
		ReadOnly: true,
		Rev:      ui.NewSignal(uint64(1)),
	}
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12)),
		style.Radius(float32(tok.PanelRadius)),
		style.Background(tok.Surface),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		vizui.RenderMasterMixContent(tok.Tokens, st, runHeatmapMobile())
		if run.Status == asterdoc.RunStatusRunning {
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				for _, step := range op.MasterMix.Steps {
					sp := step
					lbl := fmt.Sprintf("%d. %s (%.1f µL)", sp.StepOrder, sp.Name, sp.PlannedUL)
					if sp.ExcludeFromMasterMix {
						lbl = fmt.Sprintf("%d. %s (单孔 %.1f µL)", sp.StepOrder, sp.Name, sp.PerRxnUL)
					}
					if sp.Checked {
						lbl += " ✓"
					}
					variant := components.ButtonOutline
					if sp.Checked {
						variant = components.ButtonPrimary
					}
					btn := components.Button(lbl, variant).Style(
						style.AlignSelf(style.Start),
						style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
					)
					theme.ApplyTactilePress(btn)
					btn.OnClick(func() {
						v := sp.PlannedUL
						if sp.ExcludeFromMasterMix {
							v = sp.PerRxnUL
						}
						if err := asterdoc.CheckOffRunMasterMixStep(run, op.OperationID, sp.ID, &v, time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
				}
			})
		}
	})
}

func renderWave4ReviewDetails(tok theme.Tokens, rawOp *asterdoc.RunOperationRecord) {
	if rawOp == nil {
		return
	}
	if rawOp.GelLanes != nil {
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			components.Badge(fmt.Sprintf("SC-05 泳道 %d (%s)", len(rawOp.GelLanes.Model.Lanes), rawOp.GelLanes.Model.AxisUnit), components.BadgeNeutral)
			if len(rawOp.GelLanes.ConfirmedLanes) > 0 {
				components.Badge(fmt.Sprintf("已确认上样 %d 孔", len(rawOp.GelLanes.ConfirmedLanes)), components.BadgeSuccess)
			}
		})
	}
	if rawOp.WBMembrane != nil {
		capturedECL := 0
		roiN := 0
		for _, s := range rawOp.WBMembrane.Model.Strips {
			roiN += len(s.ECLSlot.ROIs)
			if s.ECLSlot.Status == "captured" && s.ECLSlot.SHA256 != "" {
				capturedECL++
			}
		}
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			components.Badge(fmt.Sprintf("SC-30 裁膜 %d 条带", len(rawOp.WBMembrane.Model.Strips)), components.BadgeNeutral)
			if capturedECL > 0 {
				components.Badge(fmt.Sprintf("ECL 原图归档 %d · ROI %d", capturedECL, roiN), components.BadgeSuccess)
			}
		})
	}
	if rawOp.Thermocycler != nil {
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			components.Badge(fmt.Sprintf("SC-23 热循环 ×%d · %.0f°C 热盖", rawOp.Thermocycler.Eval.TotalCycles, rawOp.Thermocycler.Model.LidTempC), components.BadgeNeutral)
			if rawOp.Thermocycler.ConfirmedAt != nil {
				components.Badge("上机完成 ✓", components.BadgeSuccess)
			}
		})
	}
	if rawOp.MasterMix != nil {
		done := 0
		for _, s := range rawOp.MasterMix.Steps {
			if s.Checked {
				done++
			}
		}
		var names []string
		for _, s := range rawOp.MasterMix.Steps {
			names = append(names, s.Name)
		}
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				components.Badge(fmt.Sprintf("SC-12 Master Mix · 步序 %d/%d", done, len(rawOp.MasterMix.Steps)), components.BadgeNeutral)
			})
			if len(names) > 0 {
				ui.Text("加样顺序：" + strings.Join(names, " → ")).Style(
					style.Width(style.Fill),
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.TextMuted),
				)
			}
		})
	}
}
