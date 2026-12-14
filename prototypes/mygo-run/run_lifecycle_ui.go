package main

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	plateui "asterlab-mygo-prototype/internal/uikit/plate"
)

const runPreviewSentinel = "__preview__"

func (a *app) runInputSig(key, defaultVal string) *ui.Signal[string] {
	if a.runInputSigs == nil {
		a.runInputSigs = map[string]*ui.Signal[string]{}
	}
	if sig, ok := a.runInputSigs[key]; ok && sig != nil {
		return sig
	}
	sig := ui.NewSignal(defaultVal)
	a.runInputSigs[key] = sig
	return sig
}

func (a *app) loadRunsForDesign(relPath string) []*asterdoc.ScientificRun {
	if a.vault == nil || strings.TrimSpace(relPath) == "" {
		return nil
	}
	runs, err := a.vault.ListRunsForDesign(relPath)
	if err != nil {
		return nil
	}
	return runs
}

func (a *app) activeRunForDesign(relPath string) *asterdoc.ScientificRun {
	if a.vault == nil || strings.TrimSpace(relPath) == "" {
		return nil
	}
	if a.activeRunByDoc == nil {
		a.activeRunByDoc = map[string]string{}
	}
	selected := strings.TrimSpace(a.activeRunByDoc[relPath])
	if selected == "" || selected == runPreviewSentinel {
		return nil
	}
	run, err := a.vault.LoadRun(selected)
	if err != nil || run == nil {
		a.activeRunByDoc[relPath] = ""
		return nil
	}
	return run
}

func (a *app) setRunError(relPath, msg string) {
	if a.runErrByDoc == nil {
		a.runErrByDoc = map[string]string{}
	}
	a.runErrByDoc[relPath] = strings.TrimSpace(msg)
}

func (a *app) startNewRunForDesign(relPath, curSource string) {
	if a.vault == nil || strings.TrimSpace(relPath) == "" {
		return
	}
	if hm := a.historyManager(); hm != nil {
		_, _ = hm.SavePinnedPlanSnapshot([]byte(curSource))
	}
	nextNum := a.vault.NextRunNumber(relPath)
	run, err := asterdoc.StartScientificRun(relPath, curSource, nextNum, time.Now())
	if err != nil {
		a.setRunError(relPath, err.Error())
		a.invalidateUI()
		return
	}
	if err := a.vault.SaveRun(run); err != nil {
		a.setRunError(relPath, fmt.Sprintf("保存 Run #%d 失败：%v", run.RunNumber, err))
		a.invalidateUI()
		return
	}
	if a.activeRunByDoc == nil {
		a.activeRunByDoc = map[string]string{}
	}
	if a.reviewRunByDoc == nil {
		a.reviewRunByDoc = map[string]string{}
	}
	a.activeRunByDoc[relPath] = run.RunID
	a.reviewRunByDoc[relPath] = run.RunID
	a.setRunError(relPath, "")
	a.invalidateUI()
}

func (a *app) saveUpdatedRun(relPath string, run *asterdoc.ScientificRun) bool {
	if a.vault == nil || run == nil {
		return false
	}
	if err := a.vault.SaveRun(run); err != nil {
		a.setRunError(relPath, fmt.Sprintf("保存 Run 状态失败：%v", err))
		a.invalidateUI()
		return false
	}
	a.setRunError(relPath, "")
	a.invalidateUI()
	return true
}

func (a *app) renderModeLabRunStrip(relPath, curSource string, runs []*asterdoc.ScientificRun, activeRun *asterdoc.ScientificRun) {
	tok := theme.GetTokens(ui.Current().Theme())
	padV := float32(tok.Spacing8)
	if len(runs) == 0 {
		padV = float32(tok.Spacing4)
	}
	ui.Column().Key("lab-run-strip:"+relPath).Style(
		style.Width(style.Fill),
		style.Padding(padV, float32(tok.Spacing12)),
		style.Radius(float32(tok.PanelRadius)),
		style.Background(tok.Surface),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
		style.Gap(float32(tok.Spacing4)),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text("实验执行 Run").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
			if len(runs) == 0 {
				ui.Text("尚未启动 Run").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			} else {
				ui.Textf("共 %d 次独立执行记录", len(runs)).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
			}
			ui.Spacer()
			if activeRun != nil {
				components.Button("返回文档预览", components.ButtonGhost).OnClick(func() {
					if a.activeRunByDoc == nil {
						a.activeRunByDoc = map[string]string{}
					}
					a.activeRunByDoc[relPath] = runPreviewSentinel
					a.setRunError(relPath, "")
					a.invalidateUI()
				})
			}
			components.Button("启动新 Run", components.ButtonPrimary).OnClick(func() {
				a.startNewRunForDesign(relPath, curSource)
			})
		})
		if len(runs) > 0 {
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				for _, r := range runs {
					r := r
					isSelected := activeRun != nil && activeRun.RunID == r.RunID
					varType := components.ButtonOutline
					if isSelected {
						varType = components.ButtonSecondary
					}
					lbl := fmt.Sprintf("Run #%d · %s", r.RunNumber, runStatusShortLabel(r.Status))
					components.Button(lbl, varType).OnClick(func() {
						if a.activeRunByDoc == nil {
							a.activeRunByDoc = map[string]string{}
						}
						a.activeRunByDoc[relPath] = r.RunID
						a.setRunError(relPath, "")
						a.invalidateUI()
					})
				}
			})
		}
	})
}

func (a *app) renderScientificRunConsole(relPath, currentDesignSource string, run *asterdoc.ScientificRun, setTabMode func(shell.ViewMode)) {
	if run == nil {
		return
	}
	tok := theme.GetTokens(ui.Current().Theme())
	errMsg := ""
	if a.runErrByDoc != nil {
		errMsg = strings.TrimSpace(a.runErrByDoc[relPath])
	}

	shortSHA := run.DesignSnapshotSHA
	if len(shortSHA) > 8 {
		shortSHA = shortSHA[:8]
	}

	ui.Column().Key("run-console:"+run.RunID).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing16)),
		style.Radius(float32(tok.PanelRadius)),
		style.Background(tok.Surface),
		style.BorderWidth(1),
		style.BorderColor(tok.Border),
		style.Gap(float32(tok.Spacing12)),
	).Children(func() {
		// 1. Run Header + Lifecycle Controls
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Textf("Run #%d", run.RunNumber).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
					components.Badge(runStatusShortLabel(run.Status), runStatusBadgeTone(run.Status))
					components.Badge("快照锁定 "+shortSHA, components.BadgeNeutral)
				})
				if strings.TrimSpace(currentDesignSource) != "" && asterdoc.SourceSHA256Hex(currentDesignSource) != run.DesignSnapshotSHA {
					ui.Text("原设计已更新；当前 Run 继续沿用冻结快照参数执行").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Warning))
				} else {
					ui.Textf("启动于 %s · 目标计算与实测严格隔离至本 Run", run.StartedAt.Format("2006-01-02 15:04")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				}
			})

			ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				switch run.Status {
				case asterdoc.RunStatusRunning:
					components.Button("暂停 Run", components.ButtonOutline).OnClick(func() {
						if err := asterdoc.PauseRun(run, time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
					components.Button("完成 Run", components.ButtonPrimary).OnClick(func() {
						if err := asterdoc.CompleteRun(run, time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
				case asterdoc.RunStatusPaused:
					components.Button("恢复 Run", components.ButtonPrimary).OnClick(func() {
						if err := asterdoc.ResumeRun(run, time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
					components.Button("完成 Run", components.ButtonOutline).OnClick(func() {
						if err := asterdoc.CompleteRun(run, time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
				case asterdoc.RunStatusCompleted:
					components.Button("重新打开 Run", components.ButtonOutline).OnClick(func() {
						if err := asterdoc.ReopenRun(run, time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
				}
				if setTabMode != nil {
					components.Button("查看回顾对照", components.ButtonSecondary).OnClick(func() {
						if a.reviewRunByDoc == nil {
							a.reviewRunByDoc = map[string]string{}
						}
						a.reviewRunByDoc[relPath] = run.RunID
						a.setRunError(relPath, "")
						setTabMode(shell.ModeReview)
					})
				}
			})
		})

		if errMsg != "" {
			kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerDanger, errMsg, "", nil)
		}

		if run.Status == asterdoc.RunStatusPaused {
			kit.InlineBanner(tok, lucide.CirclePause(), kit.BannerWarning, "Run 已暂停：在点击「恢复 Run」前，操作完成与数值录入已锁定。", "", nil)
		}

		// 2. Operation Stepper
		if len(run.Operations) == 0 {
			kit.InlineBanner(tok, lucide.Info(), kit.BannerInfo, "当前冻结设计中没有可追踪的计算或步骤操作。", "", nil)
			return
		}

		var activeOp *asterdoc.RunOperationRecord
		for i := range run.Operations {
			if run.Operations[i].OperationID == run.ActiveOperationID {
				activeOp = &run.Operations[i]
				break
			}
		}
		if activeOp == nil {
			activeOp = &run.Operations[0]
			run.ActiveOperationID = activeOp.OperationID
		}

		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			for i := range run.Operations {
				op := run.Operations[i]
				prefix := "○"
				switch op.Status {
				case asterdoc.RunOpCompleted:
					prefix = "✓"
				case asterdoc.RunOpBlocked:
					prefix = "!"
				}
				wellCount := len(op.ResolvedWells)
				if op.SourceMode == "manual" {
					wellCount = op.ManualTargetCount
				}
				lbl := fmt.Sprintf("%s %s (%d 孔)", prefix, op.Title, wellCount)
				varType := components.ButtonOutline
				if op.OperationID == activeOp.OperationID {
					varType = components.ButtonSecondary
				}
				components.Button(lbl, varType).OnClick(func() {
					run.ActiveOperationID = op.OperationID
					a.saveUpdatedRun(relPath, run)
				})
			}
		})

		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

		// 3. Active Operation Detail Card
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text(activeOp.Title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
			components.Badge(runOpStatusLabel(activeOp.Status), runOpStatusTone(activeOp.Status))
			if activeOp.ContainerTitle != "" {
				components.Badge("容器 "+activeOp.ContainerTitle, components.BadgeNeutral)
			} else if activeOp.ContainerID != "" {
				components.Badge("容器 "+activeOp.ContainerID, components.BadgeNeutral)
			}
			ui.Spacer()
			wellCount := len(activeOp.ResolvedWells)
			if activeOp.SourceMode == "manual" {
				wellCount = activeOp.ManualTargetCount
			}
			ui.Textf("目标 %d 孔", wellCount).Style(style.FontSize(float32(tok.TextData)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
		})

		if activeOp.Status == asterdoc.RunOpBlocked && strings.TrimSpace(activeOp.BlockReason) != "" {
			kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerWarning, "操作前置阻塞："+activeOp.BlockReason, "", nil)
		}

		// 3a. Seeding Run-local Count Entry & Deterministic Readout
		if activeOp.Kind == "seeding" {
			a.renderRunSeedingPanel(relPath, run, activeOp)
		}

		// 3b. Frozen Ratio Prep Readout
		if activeOp.Kind == "ratio_dilution" {
			a.renderRunRatioPanel(activeOp)
		}

		// 3c. Linked Container Plate Highlight & Run-local Outlier Controls
		if activeOp.ContainerID != "" {
			a.renderRunPlatePanel(relPath, run, activeOp)
		}

		// 3d. Operation Execution Footer: Actual Volume, Deviation Note, Complete
		a.renderRunExecutionFooter(relPath, run, activeOp)

		// 4. Recorded Deviations Log for this Run
		if len(run.Deviations) > 0 {
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Textf("本 Run 偏离与异常记录（%d 条）", len(run.Deviations)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
				for _, dev := range run.Deviations {
					dev := dev
					tag := "偏离"
					if dev.Kind == "outlier_well" {
						tag = "异常孔 " + dev.WellID
					} else if dev.Kind == "outlier_well_cleared" {
						tag = "恢复孔 " + dev.WellID
					}
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						components.Badge(tag, components.BadgeWarning)
						ui.Text(dev.Content).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
						ui.Spacer()
						ui.Text(dev.RecordedAt.Format("15:04:05")).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
					})
				}
			})
		}
	})
}

func (a *app) renderRunSeedingPanel(relPath string, run *asterdoc.ScientificRun, op *asterdoc.RunOperationRecord) {
	tok := theme.GetTokens(ui.Current().Theme())
	baseKey := run.RunID + ":" + op.OperationID

	defaultSq := ""
	defaultDead := ""
	defaultDil := "2"
	if op.CellCount != nil {
		if len(op.CellCount.SquareCounts) > 0 {
			defaultSq = joinIntSliceCSV(op.CellCount.SquareCounts)
		}
		if len(op.CellCount.DeadCounts) > 0 {
			defaultDead = joinIntSliceCSV(op.CellCount.DeadCounts)
		}
		if op.CellCount.DilutionFactor > 0 {
			defaultDil = strconv.FormatFloat(op.CellCount.DilutionFactor, 'f', -1, 64)
		}
	}

	sqSig := a.runInputSig("squares:"+baseKey, defaultSq)
	deadSig := a.runInputSig("dead:"+baseKey, defaultDead)
	dilSig := a.runInputSig("dilution:"+baseKey, defaultDil)

	ui.Column().Key("run-seeding:"+baseKey).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12)),
		style.Radius(float32(tok.ControlRadius)),
		style.Background(tok.Elevated),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		ui.Text("台面细胞计数录入（仅写入本 Run，不修改实验设计）").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*4), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("4 大格活细胞计数（逗号分隔）").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ti := ui.TextInputBase(sqSig).Placeholder("如 75,76,74,75").Key("run-sq-in:" + baseKey).Label("4 大格活细胞数")
				ti.Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.BorderWidth(1), style.BorderColor(tok.Border))
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("死细胞计数（可选）").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ti := ui.TextInputBase(deadSig).Placeholder("如 3,2,3,2").Key("run-dead-in:" + baseKey).Label("4 大格死细胞数")
				ti.Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.BorderWidth(1), style.BorderColor(tok.Border))
			})
			ui.Column().Style(style.Width(float32(tok.Spacing48)*2), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("台盼蓝稀释倍数").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ti := ui.TextInputBase(dilSig).Placeholder("2").Key("run-dil-in:" + baseKey).Label("稀释倍数")
				ti.Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.BorderWidth(1), style.BorderColor(tok.Border))
			})
			components.Button("录入并计算", components.ButtonPrimary).OnClick(func() {
				sqs, err := parseIntCSV(sqSig.Peek())
				if err != nil {
					a.setRunError(relPath, "活细胞计数格式无效："+err.Error())
					a.invalidateUI()
					return
				}
				var deads []int
				if strings.TrimSpace(deadSig.Peek()) != "" {
					deads, err = parseIntCSV(deadSig.Peek())
					if err != nil {
						a.setRunError(relPath, "死细胞计数格式无效："+err.Error())
						a.invalidateUI()
						return
					}
				}
				dil, err := strconv.ParseFloat(strings.TrimSpace(dilSig.Peek()), 64)
				if err != nil || math.IsNaN(dil) || dil <= 0 {
					a.setRunError(relPath, "稀释倍数必须大于 0")
					a.invalidateUI()
					return
				}
				if err := asterdoc.RecordRunCellCount(run, op.OperationID, sqs, deads, dil, time.Now()); err != nil {
					a.setRunError(relPath, err.Error())
					a.invalidateUI()
					return
				}
				a.saveUpdatedRun(relPath, run)
			})
		})

		if op.SeedingDerived != nil {
			sd := op.SeedingDerived
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing16))).Children(func() {
				if op.CellCount != nil {
					renderRunStatBlock(tok, "实测活细胞浓度", fmt.Sprintf("%.2f×10⁶ cells/mL", op.CellCount.ViableCellsPerML/1e6))
					if op.CellCount.ViabilityPct != nil {
						renderRunStatBlock(tok, "细胞活率", fmt.Sprintf("%.1f%%", *op.CellCount.ViabilityPct))
					}
				}
				if sd.StockSuspensionUL != nil && sd.MediaVolumeUL != nil {
					renderRunStatBlock(tok, "细胞悬液体积", formatRunVolSmart(*sd.StockSuspensionUL))
					renderRunStatBlock(tok, "完全培养基补充", formatRunVolSmart(*sd.MediaVolumeUL))
				}
				renderRunStatBlock(tok, "总配制体积", formatRunVolSmart(sd.TotalSuspensionUL))
				renderRunStatBlock(tok, "有效接种孔数", fmt.Sprintf("%d 孔", sd.TargetWells))
			})
			for _, w := range sd.Warnings {
				kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerWarning, w, "", nil)
			}
		}
	})
}

func (a *app) renderRunRatioPanel(op *asterdoc.RunOperationRecord) {
	if op.RatioDerived == nil {
		return
	}
	tok := theme.GetTokens(ui.Current().Theme())
	rd := op.RatioDerived
	ui.Column().Key("run-ratio:"+op.OperationID).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12)),
		style.Radius(float32(tok.ControlRadius)),
		style.Background(tok.Elevated),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		ui.Text("工作液配制计划（基于冻结快照）").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
		if !rd.Valid {
			kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerDanger, rd.ErrorMsg, "", nil)
			return
		}
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing16))).Children(func() {
			renderRunStatBlock(tok, "稀释比例", fmt.Sprintf("1:%s", strconv.FormatFloat(rd.RatioDenom, 'f', -1, 64)))
			renderRunStatBlock(tok, "母液取用量", formatRunVolSmart(rd.StockVolumeUL))
			renderRunStatBlock(tok, "稀释液用量", formatRunVolSmart(rd.DiluentVolumeUL))
			renderRunStatBlock(tok, "总配制体积", formatRunVolSmart(rd.TotalVolumeUL))
			renderRunStatBlock(tok, "目标孔数", fmt.Sprintf("%d 孔", rd.TargetWells))
		})
	})
}

func (a *app) renderRunPlatePanel(relPath string, run *asterdoc.ScientificRun, op *asterdoc.RunOperationRecord) {
	frozenDoc, err := asterdoc.Parse(run.FrozenDesignSource)
	if err != nil || frozenDoc == nil {
		return
	}
	var plate *asterdoc.Plate
	for _, m := range frozenDoc.Modules {
		if m.Kind == "plate" && m.ID == op.ContainerID && m.Plate != nil {
			plate = m.Plate
			break
		}
	}
	if plate == nil {
		return
	}
	tok := theme.GetTokens(ui.Current().Theme())
	rows, cols := asterdoc.PlateFormatDimensions(plate)
	lblMap := asterdoc.PlateGroupLabelMap(frozenDoc)
	idxMap := buildOrderedGroupPaletteMap(frozenDoc, plate)

	excludedSet := map[string]bool{}
	for _, w := range plate.ExcludedWells {
		if nw := strings.ToUpper(strings.TrimSpace(w)); nw != "" {
			excludedSet[nw] = true
		}
	}
	for _, w := range run.ExcludedWellsByPlate[plate.ID] {
		if nw := strings.ToUpper(strings.TrimSpace(w)); nw != "" {
			excludedSet[nw] = true
		}
	}
	pinnedSet := map[string]bool{}
	for _, w := range plate.PinnedWells {
		if nw := strings.ToUpper(strings.TrimSpace(w)); nw != "" {
			pinnedSet[nw] = true
		}
	}

	wells := map[string]plateui.WellState{}
	for well, group := range plate.WellGroups() {
		fMap := map[string]string{}
		for k, v := range plate.WellFactors(well) {
			fMap[k] = v
		}
		for lName, lVals := range plate.Layers {
			if lv := strings.TrimSpace(lVals[well]); lv != "" {
				fMap[lName] = lv
			}
		}
		roleVal := plate.Roles[well]
		if excludedSet[strings.ToUpper(well)] && roleVal == "" {
			roleVal = "blank"
		}
		wells[well] = plateui.WellState{
			Group:     group,
			SampleID:  plate.Samples[well],
			Replicate: plate.Replicates[well],
			Role:      roleVal,
			Factors:   fMap,
		}
	}

	if a.runPlateStates == nil {
		a.runPlateStates = map[string]*plateui.InteractionState{}
	}
	stateKey := run.RunID + ":" + plate.ID
	st := a.runPlateStates[stateKey]
	if st == nil {
		st = &plateui.InteractionState{}
		a.runPlateStates[stateKey] = st
	}

	wellSig := a.runInputSig("outlier-well:"+run.RunID, "")
	reasonSig := a.runInputSig("outlier-reason:"+run.RunID, "")

	ui.Column().Key("run-plate:"+stateKey+":"+op.OperationID).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12)),
		style.Radius(float32(tok.ControlRadius)),
		style.Background(tok.Elevated),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			title := strings.TrimSpace(plate.Title)
			if title == "" {
				title = plate.ID
			}
			ui.Textf("目标孔板：%s（高亮 %d 个操作目标孔）", title, len(op.ResolvedWells)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
			ui.Spacer()
			if ex := run.ExcludedWellsByPlate[plate.ID]; len(ex) > 0 {
				components.Badge(fmt.Sprintf("异常孔 %s", strings.Join(ex, ",")), components.BadgeWarning)
			}
		})

		plateui.View(plateui.Props{
			Wells:       wells,
			Rows:        rows,
			Cols:        cols,
			Topology:    plate.Topology,
			Roles:       plate.Roles,
			Interactive: true,
			SelectedIDs: append([]string(nil), op.ResolvedWells...),
			OnSelect: func(ids []string) {
				if len(ids) > 0 {
					wellSig.Set(strings.Join(ids, ","))
				}
			},
			ColorBy:     "group",
			GroupIndex:  idxMap,
			GroupLabels: lblMap,
			ExcludedIDs: excludedSet,
			PinnedIDs:   pinnedSet,
			HideFooter:  true,
			State:       st,
		})

		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(style.Width(float32(tok.Spacing48)*3), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("异常孔位").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ti := ui.TextInputBase(wellSig).Placeholder("如 B4").Key("run-out-well:" + run.RunID).Label("异常孔位")
				ti.Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.BorderWidth(1), style.BorderColor(tok.Border))
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*4), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("异常原因").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ti := ui.TextInputBase(reasonSig).Placeholder("如 气泡 / 污染 / 漏液").Key("run-out-reason:" + run.RunID).Label("异常原因")
				ti.Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.BorderWidth(1), style.BorderColor(tok.Border))
			})
			components.Button("标记异常孔", components.ButtonOutline).OnClick(func() {
				rawWells := strings.Split(wellSig.Peek(), ",")
				reason := strings.TrimSpace(reasonSig.Peek())
				changed := false
				for _, rw := range rawWells {
					w := strings.ToUpper(strings.TrimSpace(rw))
					if w == "" {
						continue
					}
					if err := asterdoc.ToggleRunOutlierWell(run, plate.ID, w, reason, time.Now()); err != nil {
						a.setRunError(relPath, err.Error())
						a.invalidateUI()
						return
					}
					changed = true
				}
				if !changed {
					a.setRunError(relPath, "请先选择或输入异常孔位，例如 B4")
					a.invalidateUI()
					return
				}
				wellSig.Set("")
				a.saveUpdatedRun(relPath, run)
			})
		})
	})
}

func (a *app) renderRunExecutionFooter(relPath string, run *asterdoc.ScientificRun, op *asterdoc.RunOperationRecord) {
	tok := theme.GetTokens(ui.Current().Theme())
	baseKey := run.RunID + ":" + op.OperationID

	defaultActual := ""
	if op.ActualVolumeUL != nil {
		defaultActual = strconv.FormatFloat(*op.ActualVolumeUL, 'f', -1, 64)
	}
	volSig := a.runInputSig("actual-vol:"+baseKey, defaultActual)
	noteSig := a.runInputSig("actual-note:"+baseKey, op.ActualNote)

	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Column().Style(style.Width(float32(tok.Spacing48)*3), style.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Text("实测总用量 (µL)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			ti := ui.TextInputBase(volSig).Placeholder("可选，如 1950").Key("run-act-vol:" + baseKey).Label("实测用量 (µL)")
			ti.Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.BorderWidth(1), style.BorderColor(tok.Border))
		})
		ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*4), style.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Text("执行备注 / 偏离说明").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			ti := ui.TextInputBase(noteSig).Placeholder("记录实际操作观察或偏离").Key("run-act-note:" + baseKey).Label("执行备注或偏离说明")
			ti.Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.BorderWidth(1), style.BorderColor(tok.Border))
		})
		components.Button("记录偏离", components.ButtonOutline).OnClick(func() {
			txt := strings.TrimSpace(noteSig.Peek())
			if txt == "" {
				a.setRunError(relPath, "请先输入偏离或观察内容")
				a.invalidateUI()
				return
			}
			if err := asterdoc.AppendRunDeviation(run, op.OperationID, "deviation", txt, time.Now()); err != nil {
				a.setRunError(relPath, err.Error())
				a.invalidateUI()
				return
			}
			a.saveUpdatedRun(relPath, run)
		})
		components.Button("完成当前操作", components.ButtonPrimary).OnClick(func() {
			var actualPtr *float64
			if raw := strings.TrimSpace(volSig.Peek()); raw != "" {
				v, err := strconv.ParseFloat(raw, 64)
				if err != nil || math.IsNaN(v) || v <= 0 {
					a.setRunError(relPath, "实测用量 (µL) 必须大于 0")
					a.invalidateUI()
					return
				}
				actualPtr = &v
			}
			if err := asterdoc.CompleteRunOperation(run, op.OperationID, actualPtr, noteSig.Peek(), time.Now()); err != nil {
				a.setRunError(relPath, err.Error())
				a.invalidateUI()
				return
			}
			a.saveUpdatedRun(relPath, run)
		})
	})
}

func (a *app) renderScientificRunReviewPanel(relPath, docTitle, currentDesignSource string, runs []*asterdoc.ScientificRun) {
	if len(runs) == 0 {
		return
	}
	if a.reviewRunByDoc == nil {
		a.reviewRunByDoc = map[string]string{}
	}
	selectedID := strings.TrimSpace(a.reviewRunByDoc[relPath])
	var selectedRun *asterdoc.ScientificRun
	for _, r := range runs {
		if r.RunID == selectedID {
			selectedRun = r
			break
		}
	}
	if selectedRun == nil {
		selectedRun = runs[0]
		a.reviewRunByDoc[relPath] = selectedRun.RunID
	}

	rev := asterdoc.BuildRunReviewSummary(selectedRun, currentDesignSource)
	tok := theme.GetTokens(ui.Current().Theme())

	shortSHA := rev.DesignSnapshotSHA
	if len(shortSHA) > 8 {
		shortSHA = shortSHA[:8]
	}

	ui.Column().Key("run-review-panel:"+selectedRun.RunID).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing16)),
		style.Radius(float32(tok.PanelRadius)),
		style.Background(tok.Surface),
		style.BorderWidth(1),
		style.BorderColor(tok.Border),
		style.Gap(float32(tok.Spacing12)),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Textf("%s · Run #%d 计划与实际回顾", docTitle, rev.RunNumber).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
					components.Badge(runStatusShortLabel(rev.Status), runStatusBadgeTone(rev.Status))
					components.Badge("冻结快照 "+shortSHA, components.BadgeNeutral)
				})
				ui.Textf("已完成 %d · 待执行 %d · 阻塞 %d", rev.CompletedCount, rev.PendingCount, rev.BlockedCount).
					Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
			})
			if rev.Status != asterdoc.RunStatusCompleted {
				components.Button("完成 Run", components.ButtonPrimary).OnClick(func() {
					if err := asterdoc.CompleteRun(selectedRun, time.Now()); err == nil {
						a.saveUpdatedRun(relPath, selectedRun)
					}
				})
			} else {
				components.Button("重新打开 Run", components.ButtonGhost).OnClick(func() {
					if err := asterdoc.ReopenRun(selectedRun, time.Now()); err == nil {
						a.saveUpdatedRun(relPath, selectedRun)
					}
				})
			}
		})

		if len(runs) > 1 {
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("切换 Run：").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				for _, r := range runs {
					r := r
					varType := components.ButtonOutline
					if r.RunID == selectedRun.RunID {
						varType = components.ButtonSecondary
					}
					components.Button(fmt.Sprintf("Run #%d", r.RunNumber), varType).OnClick(func() {
						a.reviewRunByDoc[relPath] = r.RunID
						a.invalidateUI()
					})
				}
			})
		}

		if rev.DesignDiverged {
			kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerWarning, "设计已更新，历史 Run 保持冻结快照不变", "", nil)
		}

		// Per-operation Plan vs Actual cards
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
			for _, op := range rev.Operations {
				op := op
				ui.Column().Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing12)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.Elevated),
					style.BorderWidth(1),
					style.BorderColor(tok.BorderSubtle),
					style.Gap(float32(tok.Spacing8)),
				).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Text(op.Title).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
						components.Badge(runOpStatusLabel(op.Status), runOpStatusTone(op.Status))
						if op.ContainerTitle != "" {
							components.Badge(op.ContainerTitle, components.BadgeNeutral)
						}
						ui.Spacer()
						ui.Textf("%d 孔", op.TargetWellCount).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
					})
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing16))).Children(func() {
						renderRunStatBlock(tok, "冻结计划 (Planned)", op.PlannedSummary)
						renderRunStatBlock(tok, "台面实测 (Actual)", op.ActualSummary)
						if op.ActualVolumeUL != nil && op.PlannedVolumeUL > 0 && op.DeltaVolumeUL != nil {
							deltaTxt := fmt.Sprintf("%+.1f µL", *op.DeltaVolumeUL)
							if op.DeltaVolumePct != nil {
								deltaTxt += fmt.Sprintf(" (%+.1f%%)", *op.DeltaVolumePct)
							}
							renderRunStatBlock(tok, "用量差值 (Δ)", deltaTxt)
						}
					})
					if strings.TrimSpace(op.Note) != "" {
						ui.Text("备注："+op.Note).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					}
				})
			}
		})

		// Outlier wells & deviations
		if len(rev.ExcludedWellsByPlate) > 0 || len(rev.Deviations) > 0 {
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("异常孔与执行偏离").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
				plateIDs := make([]string, 0, len(rev.ExcludedWellsByPlate))
				for pid := range rev.ExcludedWellsByPlate {
					plateIDs = append(plateIDs, pid)
				}
				sort.Strings(plateIDs)
				for _, pid := range plateIDs {
					ws := rev.ExcludedWellsByPlate[pid]
					if len(ws) > 0 {
						ui.Textf("容器 %s 异常孔：%s", pid, strings.Join(ws, ", ")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Warning))
					}
				}
				for _, d := range rev.Deviations {
					ui.Textf("[%s] %s", d.RecordedAt.Format("15:04:05"), d.Content).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
				}
			})
		}
	})
}

func renderRunStatBlock(tok theme.Tokens, label, val string) {
	ui.Column().Style(style.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
		ui.Text(val).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.FontFeatures("tnum"), style.TextColor(tok.Text))
	})
}

func buildOrderedGroupPaletteMap(doc *asterdoc.Document, plate *asterdoc.Plate) map[string]int {
	out := map[string]int{}
	idx := 0
	if doc != nil {
		for _, g := range doc.GroupList() {
			if g.ID != "" {
				if _, seen := out[g.ID]; !seen {
					out[g.ID] = idx
					idx++
				}
			}
		}
	}
	if plate != nil {
		var keys []string
		for gid := range plate.Groups {
			keys = append(keys, gid)
		}
		sort.Strings(keys)
		for _, gid := range keys {
			if gid != "" {
				if _, seen := out[gid]; !seen {
					out[gid] = idx
					idx++
				}
			}
		}
	}
	return out
}

func parseIntCSV(raw string) ([]int, error) {
	parts := strings.Split(raw, ",")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		t := strings.TrimSpace(p)
		if t == "" {
			continue
		}
		v, err := strconv.Atoi(t)
		if err != nil {
			return nil, fmt.Errorf("%q 不是有效整数", t)
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("至少需要输入 1 个计数")
	}
	return out, nil
}

func joinIntSliceCSV(vals []int) string {
	parts := make([]string, len(vals))
	for i, v := range vals {
		parts[i] = strconv.Itoa(v)
	}
	return strings.Join(parts, ",")
}

func formatRunVolSmart(ul float64) string {
	if math.Abs(ul) >= 1000 {
		return fmt.Sprintf("%.3f mL", ul/1000.0)
	}
	return fmt.Sprintf("%.1f µL", ul)
}

func runStatusShortLabel(st asterdoc.RunLifecycleStatus) string {
	switch st {
	case asterdoc.RunStatusRunning:
		return "进行中"
	case asterdoc.RunStatusPaused:
		return "已暂停"
	case asterdoc.RunStatusCompleted:
		return "已完成"
	default:
		return string(st)
	}
}

func runStatusBadgeTone(st asterdoc.RunLifecycleStatus) components.BadgeVariant {
	switch st {
	case asterdoc.RunStatusRunning:
		return components.BadgeAccent
	case asterdoc.RunStatusPaused:
		return components.BadgeWarning
	case asterdoc.RunStatusCompleted:
		return components.BadgeSuccess
	default:
		return components.BadgeNeutral
	}
}

func runOpStatusLabel(st asterdoc.RunOperationStatus) string {
	switch st {
	case asterdoc.RunOpCompleted:
		return "已完成"
	case asterdoc.RunOpBlocked:
		return "前置阻塞"
	case asterdoc.RunOpSkipped:
		return "已跳过"
	default:
		return "待执行"
	}
}

func runOpStatusTone(st asterdoc.RunOperationStatus) components.BadgeVariant {
	switch st {
	case asterdoc.RunOpCompleted:
		return components.BadgeSuccess
	case asterdoc.RunOpBlocked:
		return components.BadgeWarning
	default:
		return components.BadgeNeutral
	}
}
