package main

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/vizui"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/labio"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	plateui "asterlab-mygo-prototype/internal/uikit/plate"
)

const runPreviewSentinel = "__preview__"

// runReadoutPreviewByOp caches the last plate-readout preview per Run operation (key: baseKey).
var runReadoutPreviewByOp = map[string]asterdoc.RunPlateReadoutPreview{}

var runConsoleRevByRun = map[string]*ui.Signal[uint64]{}

func getRunConsoleRev(runID string) *ui.Signal[uint64] {
	if s, ok := runConsoleRevByRun[runID]; ok && s != nil {
		return s
	}
	s := ui.NewSignal(uint64(1))
	runConsoleRevByRun[runID] = s
	return s
}

func bumpRunConsoleRev(runID string) {
	if runID == "" {
		return
	}
	s := getRunConsoleRev(runID)
	s.Set(s.Peek() + 1)
}

type runSegOption struct {
	ID    string
	Label string
}

func renderRunSegmentedTrack(tok theme.Tokens, key string, opts []runSegOption, activeID string, onSelect func(string)) {
	if len(opts) == 0 {
		return
	}
	track := ui.Row().Key(key).Style(
		style.Wrap(true),
		style.Align(style.Center),
		style.Padding(float32(tok.Spacing4)),
		style.Gap(float32(tok.Spacing4)),
		style.Radius(float32(tok.PanelRadius)),
		style.BorderWidth(0),
	)
	theme.ApplyRecessedWell(track, tok)
	track.Children(func() {
		innerR := tok.InnerPanelRadius(tok.Spacing4)
		for _, opt := range opts {
			opt := opt
			isActive := opt.ID == activeID
			attrs := []style.Attr{
				style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
				style.Radius(innerR),
				style.BorderWidth(0),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.Cursor(style.CursorPointer),
				ui.Animate(&ui.Transition{Animation: theme.MotionSnappy, Colors: true}),
			}
			if isActive {
				attrs = append(attrs,
					style.Background(tok.Surface),
					theme.SharedPillTransition("run-seg-pill:"+key),
				)
				if tok.Dark {
					attrs = append(attrs, style.Shadow(
						style.BoxShadow{Y: 1, Color: tok.SpecularRimTop, Inset: true},
						style.BoxShadow{Y: 1, Blur: 3, Color: tok.ShadowAmbient},
					))
				} else {
					attrs = append(attrs, style.Shadow(style.BoxShadow{Y: 1, Blur: 3, Color: tok.ShadowAmbient}))
				}
			} else {
				attrs = append(attrs,
					style.Background(style.Transparent),
					style.Hover(style.Background(tok.GhostHover)),
					ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
				)
			}
			btn := ui.ButtonBase().Key(key + ":" + opt.ID).Label(opt.Label).Style(attrs...)
			theme.ApplyTactilePress(btn)
			btn.Children(func() {
				fw := style.Medium
				fg := tok.TextMuted
				if isActive {
					fw = style.Semibold
					fg = tok.Text
				}
				ui.Text(opt.Label).Style(
					style.FontSize(float32(tok.TextData)),
					style.FontWeight(fw),
					style.TextColor(fg),
					style.FontFeatures("tnum"),
					style.SingleLine(true),
				)
			})
			btn.OnClick(func() {
				if onSelect != nil {
					onSelect(opt.ID)
				}
			})
		}
	})
}

func styleRunRecessedInput(tok theme.Tokens, el ui.Element, extra ...style.Attr) {
	attrs := []style.Attr{
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing4)+2, float32(tok.Spacing8)),
		style.Radius(float32(tok.ControlRadius)),
		style.Background(tok.RecessedWell),
		style.BorderWidth(1),
		style.BorderColor(style.Transparent),
		style.FontSize(float32(tok.TextData)),
		style.TextColor(tok.Text),
		style.Focused(style.Background(tok.Surface), style.BorderColor(tok.BorderFocused)),
	}
	attrs = append(attrs, extra...)
	el.Style(attrs...)
}

func renderRunCCK8SummaryPills(tok theme.Tokens, sum *asterdoc.RunCCK8Summary) {
	if sum == nil || len(sum.Groups) == 0 {
		return
	}
	blankBadge := "未扣Blank"
	blankTone := components.BadgeNeutral
	switch strings.ToLower(strings.TrimSpace(sum.BlankMode)) {
	case "group", "fixed_value":
		blankBadge = "Blank校正"
		blankTone = components.BadgeSuccess
	case "already_subtracted":
		blankBadge = "已扣背景"
		blankTone = components.BadgeNeutral
	}
	isWellOnly := strings.EqualFold(strings.TrimSpace(sum.AggregationLevel), "well_only_qc")

	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		style.Radius(tok.InnerPanelRadius(tok.Spacing4)),
		style.Background(tok.Elevated),
		style.BorderWidth(0),
		style.Gap(float32(tok.Spacing4)),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text("CCK-8 分组汇总").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
			components.Badge(blankBadge, blankTone)
		})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
			ui.Text("组别").Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*2), style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted))
			ui.Text("独立单位 / 有效孔").Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*2.5), style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted))
			ui.Text("均值 ± SD").Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*2.5), style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted))
			ui.Text("相对活力").Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*2.5), style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted))
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
		for idx, g := range sum.Groups {
			if idx > 0 {
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
			}
			prefix := ""
			if g.Group == sum.ControlGroup {
				prefix = "对照组 "
			}
			unitN := g.UnitN
			if !isWellOnly && unitN == 0 && g.N > 0 {
				unitN = g.N
			}
			wellN := g.WellN
			if wellN == 0 && g.N > 0 {
				wellN = g.N
			}
			sdEst := g.SDEstimable || (isWellOnly && wellN >= 2) || (!isWellOnly && unitN >= 2)
			sdTxt := "SD —"
			if sdEst {
				sdTxt = fmt.Sprintf("SD %.4f", g.SD)
			}
			unitTxt := fmt.Sprintf("独立单位 n=%d (有效孔 %d)", unitN, wellN)
			meanTxt := fmt.Sprintf("均值 %.4f ± %s", g.Mean, sdTxt)
			if isWellOnly {
				unitTxt = fmt.Sprintf("孔级 QC (有效孔 %d)", wellN)
				meanTxt = fmt.Sprintf("均值 %.4f · %s", g.Mean, sdTxt)
			}
			pct := g.RelativeActivity * 100
			fillRatio := g.RelativeActivity
			if fillRatio < 0 {
				fillRatio = 0
			} else if fillRatio > 1 {
				fillRatio = 1
			}
			barW := float32(tok.Spacing48) + float32(tok.Spacing8)
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
				ui.Text(prefix+g.Group).Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*2), style.FontSize(float32(tok.TextData)), style.FontWeight(style.Medium), style.TextColor(tok.Text))
				ui.Text(unitTxt).Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*2.5), style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
				ui.Text(meanTxt).Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*2.5), style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.Text))
				ui.Row().Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*2.5), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Box().Style(style.Width(barW), style.Height(float32(tok.Spacing4)), style.Radius(float32(tok.PillRadius)), style.Background(tok.BorderSubtle)).Children(func() {
						if fillRatio > 0 {
							ui.Box().Style(style.Width(barW*float32(fillRatio)), style.Height(float32(tok.Spacing4)), style.Radius(float32(tok.PillRadius)), style.Background(tok.Accent))
						}
					})
					ui.Textf("活力 %.1f%%", pct).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.FontFeatures("tnum"), style.TextColor(tok.Text))
				})
			})
		}
	})
}

func renderRunStdCurveResultPanel(tok theme.Tokens, sc *asterdoc.RunStdCurveResult) {
	if sc == nil {
		return
	}
	unit := firstNonEmptyRun(sc.ConcUnit, "µg/mL")
	accepted := sc.HasAcceptedRange || (sc.CalibrationMax == 0 && (sc.LLOQ > 0 || sc.ULOQ > 0))
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12)),
		style.Radius(tok.InnerPanelRadius(tok.Spacing4)),
		style.Background(tok.Elevated),
		style.BorderWidth(0),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text("BCA 标准曲线 · "+strings.ToUpper(sc.Model)).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
			if !sc.Converged {
				components.Badge("拟合未收敛："+firstNonEmptyRun(sc.ErrorMsg, "检查标准点"), components.BadgeWarning)
			} else {
				components.Badge(fmt.Sprintf("R² = %.4f", sc.R2), components.BadgeSuccess)
			}
			ui.Spacer()
			var metaParts []string
			if sc.Converged {
				if sc.CalibrationMax > 0 {
					metaParts = append(metaParts, fmt.Sprintf("校准覆盖 %.1f–%.1f %s", sc.CalibrationMin, sc.CalibrationMax, unit))
				}
				if accepted {
					lo, hi := sc.AcceptedMin, sc.AcceptedMax
					if lo == 0 && hi == 0 {
						lo, hi = sc.LLOQ, sc.ULOQ
					}
					metaParts = append(metaParts, fmt.Sprintf("校准接受范围 %.1f–%.1f %s", lo, hi, unit))
				} else {
					metaParts = append(metaParts, "无合格校准接受范围")
				}
			}
			metaParts = append(metaParts, fmt.Sprintf("有效标准点 %d", sc.StandardPointN))
			if sc.ExcludedStdN > 0 {
				metaParts = append(metaParts, fmt.Sprintf("排除标准点 %d", sc.ExcludedStdN))
			}
			ui.Text(strings.Join(metaParts, " · ")).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
		})
		if len(sc.Unknowns) > 0 {
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
		}
		for idx, u := range sc.Unknowns {
			if idx > 0 {
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
			}
			if len(u.Dilutions) > 1 {
				rollupTxt := "无量程内稀释度"
				if u.UndilutedConc != nil {
					sdTxt := ""
					if u.UndilutedSD != nil {
						sdTxt = fmt.Sprintf(" ± %.2f", *u.UndilutedSD)
					}
					rollupTxt = fmt.Sprintf("原液汇总 %.2f%s %s（%d/%d 稀释度在量程内）", *u.UndilutedConc, sdTxt, unit, u.InRangeDilutionN, len(u.Dilutions))
				}
				var dilParts []string
				for _, d := range u.Dilutions {
					if d.UndilutedConc != nil && d.DilutedConc != nil {
						dilParts = append(dilParts, fmt.Sprintf("%g×(%s):实测%.2f→原液%.2f[%s]", d.DilutionFactor, firstNonEmptyRun(d.Well, "—"), *d.DilutedConc, *d.UndilutedConc, d.RangeFlag))
					} else {
						dilParts = append(dilParts, fmt.Sprintf("%g×(%s):%s", d.DilutionFactor, firstNonEmptyRun(d.Well, "—"), firstNonEmptyRun(d.RangeFlag, "missing")))
					}
				}
				ui.Textf("未知样本 %s（%d 孔）· %s · 状态 %s · 明细：%s", u.SampleID, u.WellCount, rollupTxt, firstNonEmptyRun(u.RangeFlag, "ok"), strings.Join(dilParts, "; ")).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.Text), style.Padding(float32(tok.Spacing4), 0))
				continue
			}
			concTxt := "—"
			if u.UndilutedConc != nil {
				dilTxt := ""
				if u.DilutedConc != nil {
					dilTxt = fmt.Sprintf("实测 %.2f -> ", *u.DilutedConc)
				}
				concTxt = fmt.Sprintf("%s稀释 %g× 原液 %.2f %s", dilTxt, u.DilutionFactor, *u.UndilutedConc, unit)
			}
			ui.Textf("未知样本 %s（孔 %s · %d 孔）· %s · 状态 %s", u.SampleID, firstNonEmptyRun(u.Well, "—"), u.WellCount, concTxt, firstNonEmptyRun(u.RangeFlag, "ok")).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.Text), style.Padding(float32(tok.Spacing4), 0))
		}
	})
}

func renderRunAnalysisRecordSummary(tok theme.Tokens, rec asterdoc.RunAnalysisRecord) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
		if rec.Stale {
			kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerWarning, "分析结果已过期："+firstNonEmptyRun(rec.StaleReason, "数据集或排除孔已变更，请重新运行分析"), "", nil)
		}
		if rec.CCK8 != nil {
			var parts []string
			for _, g := range rec.CCK8.Groups {
				if g.Group == rec.CCK8.ControlGroup {
					parts = append(parts, fmt.Sprintf("对照组 %s 相对活性 %.1f%%", g.Group, g.RelativeActivity*100))
				} else {
					parts = append(parts, fmt.Sprintf("处理组 %s %.1f%%", g.Group, g.RelativeActivity*100))
				}
			}
			if len(parts) > 0 {
				ui.Text("CCK-8 相对活力："+strings.Join(parts, " / ")).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
			}
			renderRunCCK8SummaryPills(tok, rec.CCK8)
		}
		if rec.StandardCurve != nil {
			renderRunStdCurveResultPanel(tok, rec.StandardCurve)
		}
	})
}

func distinctRunWells(rows []asterdoc.RunReadoutWellRow) int {
	seen := map[string]bool{}
	for _, r := range rows {
		if r.Well != "" {
			seen[r.Well] = true
		}
	}
	return len(seen)
}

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
	designDocID := ""
	if a.docStore != nil {
		if ld, err := a.docStore.Open(relPath); err == nil && ld != nil {
			fm, _, _ := asterdoc.ScanFrontmatter(ld.Source)
			designDocID = strings.TrimSpace(fm.ID)
		}
	}
	runs, err := a.vault.ListRunsForDesignWithID(relPath, designDocID)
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

func (a *app) selectedReviewRunForDesign(relPath string) *asterdoc.ScientificRun {
	runs := a.loadRunsForDesign(relPath)
	if len(runs) == 0 {
		return nil
	}
	if a.reviewRunByDoc != nil {
		if id := strings.TrimSpace(a.reviewRunByDoc[relPath]); id != "" {
			for _, r := range runs {
				if r != nil && r.RunID == id {
					return r
				}
			}
		}
	}
	return runs[0]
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
	bumpRunConsoleRev(run.RunID)
	a.invalidateUI()
	return true
}

func (a *app) renderModeLabRunStrip(relPath, curSource string, runs []*asterdoc.ScientificRun, activeRun *asterdoc.ScientificRun) {
	tok := theme.GetTokens(ui.Current().Theme())
	padV := float32(tok.Spacing8)
	if len(runs) == 0 {
		padV = float32(tok.Spacing4)
	}
	ui.Column().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.MaxWidth(980)).Children(func() {
			strip := ui.Column().Key("lab-run-strip:"+relPath).Style(
				style.Width(style.Fill),
				style.Padding(padV, float32(tok.Spacing12)),
				style.Gap(float32(tok.Spacing8)),
			)
			kit.ApplyElevation(strip, tok, kit.ElevationCard)
			strip.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text("实验执行 Run").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
					if len(runs) == 0 {
						ui.Text("尚未启动 Run").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					} else {
						ui.Textf("共 %d 次独立执行记录", len(runs)).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
					}
					ui.Spacer()
					if activeRun != nil {
						backBtn := components.Button("返回文档预览", components.ButtonGhost)
						theme.ApplyTactilePress(backBtn)
						backBtn.OnClick(func() {
							if a.activeRunByDoc == nil {
								a.activeRunByDoc = map[string]string{}
							}
							a.activeRunByDoc[relPath] = runPreviewSentinel
							a.setRunError(relPath, "")
							a.invalidateUI()
						})
					}
					newRunVariant := components.ButtonPrimary
					if activeRun != nil {
						newRunVariant = components.ButtonSecondary
					}
					startBtn := components.Button("启动新 Run", newRunVariant)
					theme.ApplyTactilePress(startBtn)
					startBtn.OnClick(func() {
						a.startNewRunForDesign(relPath, curSource)
					})
				})
				if activeRun != nil && activeRun.Status == asterdoc.RunStatusTerminated {
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Text("终止原因："+firstNonEmptyRun(activeRun.TerminationReason, "未记录")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Warning))
						ui.Spacer()
						components.Button("重新打开 Run", components.ButtonSecondary).OnClick(func() {
							if err := asterdoc.ReopenRun(activeRun, time.Now()); err != nil {
								a.setRunError(relPath, err.Error())
								a.invalidateUI()
								return
							}
							a.saveUpdatedRun(relPath, activeRun)
						})
					})
				}
				if len(runs) > 0 {
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
					var runOpts []runSegOption
					activeID := ""
					if activeRun != nil {
						activeID = activeRun.RunID
					}
					for _, r := range runs {
						runOpts = append(runOpts, runSegOption{
							ID:    r.RunID,
							Label: fmt.Sprintf("Run #%d · %s", r.RunNumber, runStatusShortLabel(r.Status)),
						})
					}
					renderRunSegmentedTrack(tok, "lab-run-seg:"+relPath, runOpts, activeID, func(runID string) {
						if a.activeRunByDoc == nil {
							a.activeRunByDoc = map[string]string{}
						}
						a.activeRunByDoc[relPath] = runID
						a.setRunError(relPath, "")
						a.invalidateUI()
					})
				}
			})
		})
	})
}

func (a *app) renderScientificRunConsole(relPath, currentDesignSource string, run *asterdoc.ScientificRun, setTabMode func(shell.ViewMode)) {
	if run == nil {
		return
	}
	revSig := getRunConsoleRev(run.RunID)
	ui.DynamicOn(revSig.Get, func(rev uint64) {
		a.renderScientificRunConsoleInner(relPath, currentDesignSource, run, rev, setTabMode)
	})
}

func (a *app) renderScientificRunConsoleInner(relPath, currentDesignSource string, run *asterdoc.ScientificRun, rev uint64, setTabMode func(shell.ViewMode)) {
	tok := theme.GetTokens(ui.Current().Theme())
	errMsg := ""
	if a.runErrByDoc != nil {
		errMsg = strings.TrimSpace(a.runErrByDoc[relPath])
	}

	provOpenSig := a.runInputSig("prov-open:"+run.RunID, "0")
	termOpenSig := a.runInputSig("term-open:"+run.RunID, "0")

	allOpsFinished := len(run.Operations) > 0
	for i := range run.Operations {
		if run.Operations[i].Status != asterdoc.RunOpCompleted && run.Operations[i].Status != asterdoc.RunOpSkipped {
			allOpsFinished = false
			break
		}
	}

	frozenDoc, _ := asterdoc.Parse(firstNonEmptyRun(run.FrozenDesignSource, currentDesignSource))

	ui.Column().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.MaxWidth(980)).Children(func() {
			console := ui.Column().Key(fmt.Sprintf("run-console:%s:%d:%s", run.RunID, rev, run.ActiveOperationID)).Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing16)),
				style.Radius(float32(tok.PanelRadius)),
				style.Background(tok.Canvas),
				style.BorderWidth(1),
				style.BorderColor(tok.BorderSubtle),
				style.Gap(float32(tok.Spacing12)),
			)
			if tok.Dark {
				theme.ApplyTopLitBorder(console, tok, 1)
			}
			console.Children(func() {
		// 1. Run Header + Lifecycle Controls (Paper-Layer surface, UX-P1 1 Primary CTA, UX-P2 collapsed provenance)
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Textf("Run #%d", run.RunNumber).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.FontFeatures("tnum"), style.TextColor(tok.Text))
					kit.Badge(runStatusShortLabel(run.Status), runStatusBadgeTone(run.Status))
					kit.Badge("快照锁定", components.BadgeNeutral)
					provLbl := "溯源详情"
					if provOpenSig.Get() == "1" {
						provLbl = "收起溯源"
					}
					components.Button(provLbl, components.ButtonGhost).Tooltip(fmt.Sprintf("快照 %s · 实例 %s", run.DesignSnapshotSHA, run.RunID)).OnClick(func() {
						if provOpenSig.Peek() == "1" {
							provOpenSig.Set("0")
						} else {
							provOpenSig.Set("1")
						}
						a.invalidateUI()
					})
				})
				if strings.TrimSpace(currentDesignSource) != "" && asterdoc.SourceSHA256Hex(currentDesignSource) != run.DesignSnapshotSHA {
					ui.Text("原设计已更新；当前 Run 继续沿用冻结快照参数执行").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Warning))
				} else {
					ui.Textf("启动于 %s · 实测记录与原设计隔离", run.StartedAt.Format("2006-01-02 15:04")).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
				}
			})

			ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				switch run.Status {
				case asterdoc.RunStatusRunning:
					components.Button("暂停 Run", components.ButtonSecondary).OnClick(func() {
						if err := asterdoc.PauseRun(run, time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
					completeRunVariant := components.ButtonSecondary
					if allOpsFinished || len(run.Operations) == 0 {
						completeRunVariant = components.ButtonPrimary
					}
					components.Button("完成 Run", completeRunVariant).OnClick(func() {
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
					components.Button("完成 Run", components.ButtonSecondary).OnClick(func() {
						if err := asterdoc.CompleteRun(run, time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
				case asterdoc.RunStatusCompleted, asterdoc.RunStatusTerminated:
					components.Button("重新打开 Run", components.ButtonSecondary).OnClick(func() {
						if err := asterdoc.ReopenRun(run, time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
				}
				if run.Status == asterdoc.RunStatusRunning || run.Status == asterdoc.RunStatusPaused {
					components.Button("提前终止…", components.ButtonGhost).OnClick(func() {
						if termOpenSig.Peek() == "1" {
							termOpenSig.Set("0")
						} else {
							termOpenSig.Set("1")
						}
						a.invalidateUI()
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

		if provOpenSig.Get() == "1" {
			provRow := ui.Row().Key("run-prov:"+run.RunID).Style(
				style.Width(style.Fill),
				style.Wrap(true),
				style.Align(style.Center),
				style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(tok.Elevated),
				style.Gap(float32(tok.Spacing12)),
				theme.AccordionTransition(),
			)
			provRow.Children(func() {
				ui.Textf("实例标识：%s", run.RunID).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
				ui.Textf("快照摘要：%s", run.DesignSnapshotSHA).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
			})
		}

		if errMsg != "" {
			kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerDanger, errMsg, "", nil)
		}

		if run.Status == asterdoc.RunStatusPaused {
			kit.InlineBanner(tok, lucide.CirclePause(), kit.BannerWarning, "Run 已暂停：在点击「恢复 Run」前，操作完成与数值录入已锁定。", "", nil)
		}

		if run.Status == asterdoc.RunStatusTerminated {
			kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerWarning, "终止原因："+firstNonEmptyRun(run.TerminationReason, "未记录"), "", nil)
		}

		if (run.Status == asterdoc.RunStatusRunning || run.Status == asterdoc.RunStatusPaused) && termOpenSig.Get() == "1" {
			termSig := a.runInputSig("terminate-reason:"+run.RunID, "")
			ui.Row().Key("run-term-panel:"+run.RunID).Style(
				style.Width(style.Fill),
				style.Wrap(true),
				style.Align(style.End),
				style.Padding(float32(tok.Spacing12)),
				style.Radius(float32(tok.PanelRadius)),
				style.Background(tok.Elevated),
				style.Gap(float32(tok.Spacing8)),
				theme.AccordionTransition(),
			).Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*4), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text("终止原因").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					ti := ui.TextInputBase(termSig).Placeholder("提前终止须填写原因").Key("run-term-reason:" + run.RunID).Label("终止原因")
					styleRunRecessedInput(tok, ti)
				})
				components.Button("提前终止 Run", components.ButtonSecondary).OnClick(func() {
					if err := asterdoc.TerminateRun(run, strings.TrimSpace(termSig.Peek()), time.Now()); err != nil {
						a.setRunError(relPath, err.Error())
						a.invalidateUI()
						return
					}
					a.saveUpdatedRun(relPath, run)
				})
			})
		}

		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

		// 2. Operation Stepper (borderless RecessedWell segmented bar)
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

		var opOpts []runSegOption
		for i := range run.Operations {
			op := run.Operations[i]
			prefix := "○"
			switch op.Status {
			case asterdoc.RunOpCompleted:
				prefix = "✓"
			case asterdoc.RunOpBlocked:
				prefix = "!"
			}
			proj := asterdoc.ProjectRunOperation(op)
			opOpts = append(opOpts, runSegOption{
				ID:    op.OperationID,
				Label: fmt.Sprintf("%s %s (%s)", prefix, op.Title, proj.TargetBadge),
			})
		}
		renderRunSegmentedTrack(tok, "run-op-switcher:"+run.RunID, opOpts, activeOp.OperationID, func(opID string) {
			run.ActiveOperationID = opID
			bumpRunConsoleRev(run.RunID)
			if !a.saveUpdatedRun(relPath, run) {
				a.invalidateUI()
			}
		})

		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

		// 3. Active Operation Detail Card
		activeProj := asterdoc.ProjectRunOperation(*activeOp)
		ui.Row().Key("run-op-detail:"+activeOp.OperationID).Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text(activeOp.Title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
			kit.Badge(runOpStatusLabel(activeOp.Status), runOpStatusTone(activeOp.Status))
			if activeOp.ContainerTitle != "" {
				kit.Badge("容器 "+activeOp.ContainerTitle, components.BadgeNeutral)
			} else if activeOp.ContainerID != "" {
				kit.Badge("容器 "+runReviewPlateLabel(frozenDoc, activeOp.ContainerID), components.BadgeNeutral)
			}
			ui.Spacer()
			headerBadge := activeProj.TargetBadge
			if activeProj.UnitLabel == "孔" {
				headerBadge = "目标 " + headerBadge
			}
			ui.Text(headerBadge).Style(style.FontSize(float32(tok.TextData)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
		})

		if activeOp.Status == asterdoc.RunOpBlocked && strings.TrimSpace(activeOp.BlockReason) != "" {
			kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerWarning, "操作前置阻塞："+activeOp.BlockReason, "", nil)
		}

		if len(activeOp.CheckItems) > 0 {
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
				for idx := range activeOp.CheckItems {
					chk := activeOp.CheckItems[idx]
					mark := "☐"
					if chk.Checked {
						mark = "✓"
					}
					label := mark + " " + chk.Text
					if chk.Required {
						label += "（必需）"
					}
					components.Button(label, components.ButtonGhost).OnClick(func() {
						if err := asterdoc.ToggleRunChecklistItem(run, activeOp.OperationID, chk.ID, time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
				}
			})
		}

		if activeOp.Kind == "timer" && activeOp.Timer != nil && activeOp.Wave5 == nil && activeOp.Wave6 == nil {
			a.renderWave3RunTimerTimeline(relPath, run, activeOp)
			baseKey := run.RunID + ":" + activeOp.OperationID
			defaultMin := ""
			if activeOp.Timer.ActualSec != nil {
				defaultMin = strconv.Itoa(*activeOp.Timer.ActualSec / 60)
			}
			timerSig := a.runInputSig("timer-min:"+baseKey, defaultMin)
			noteSig := a.runInputSig("timer-note:"+baseKey, "")
			reasonSig := a.runInputSig("timer-amend-reason:"+baseKey, "")
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Textf("计划时长 %d 分钟", activeOp.Timer.PlannedSec/60).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ui.Column().Style(style.Width(float32(tok.Spacing48)*2.5), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text("实测耗时 (分钟)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					ti := ui.TextInputBase(timerSig).Placeholder("如 30").Key("run-timer-min:" + baseKey).Label("实测耗时 (分钟)")
					styleRunRecessedInput(tok, ti)
				})
				ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3), style.MaxWidth(340), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text("计时备注").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					ti := ui.TextInputBase(noteSig).Placeholder("可选").Key("run-timer-note:" + baseKey).Label("计时备注")
					styleRunRecessedInput(tok, ti)
				})
				if activeOp.Status == asterdoc.RunOpCompleted {
					ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3), style.MaxWidth(340), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("计时更正原因").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						ti := ui.TextInputBase(reasonSig).Placeholder("必填").Key("run-timer-amend-reason:" + baseKey).Label("计时更正原因")
						styleRunRecessedInput(tok, ti)
					})
					components.Button("更正耗时记录", components.ButtonSecondary).OnClick(func() {
						mins, err := strconv.Atoi(strings.TrimSpace(timerSig.Peek()))
						if err != nil {
							a.setRunError(relPath, "实测耗时 (分钟) 必须为整数")
							a.invalidateUI()
							return
						}
						if err := asterdoc.AmendRunTimerActual(run, activeOp.OperationID, mins*60, noteSig.Peek(), reasonSig.Peek(), time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
				} else {
					components.Button("记录耗时", components.ButtonSecondary).OnClick(func() {
						mins, err := strconv.Atoi(strings.TrimSpace(timerSig.Peek()))
						if err != nil {
							a.setRunError(relPath, "实测耗时 (分钟) 必须为整数")
							a.invalidateUI()
							return
						}
						if err := asterdoc.RecordRunTimerActual(run, activeOp.OperationID, mins*60, noteSig.Peek(), time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
				}
			})
		}

		if activeOp.Kind == "data_table" && activeOp.Wave5 == nil && activeOp.Wave6 == nil {
			a.renderWave3RunAllocationAudit(relPath, run, activeOp)
			baseKey := run.RunID + ":" + activeOp.OperationID
			rowsSig := a.runInputSig("readout-rows:"+baseKey, "")
			rawCSVSig := a.runInputSig("readout-csv:"+baseKey, "")
			srcNameSig := a.runInputSig("readout-src:"+baseKey, "plate_readout.csv")
			rNoteSig := a.runInputSig("readout-note:"+baseKey, "")
			amendReasonSig := a.runInputSig("readout-amend-reason:"+baseKey, "")
			tableTitle := activeOp.Title
			if activeOp.Readout != nil && strings.TrimSpace(activeOp.Readout.TableTitle) != "" {
				tableTitle = activeOp.Readout.TableTitle
			}
			readoutCard := ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Gap(float32(tok.Spacing8)))
			kit.ApplyElevation(readoutCard, tok, kit.ElevationCard)
			readoutCard.Children(func() {
				ui.Text(tableTitle).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text("原始读数 CSV/TSV").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					ta := ui.TextAreaBase(rawCSVSig).Placeholder("粘贴 96/384 孔板矩阵或长表 CSV/TSV 内容").Key("run-readout-csv:" + baseKey).Label("原始读数 CSV/TSV")
					styleRunRecessedInput(tok, ta, style.Height(float32(tok.Spacing48)*2))
				})
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Column().Style(style.Width(float32(tok.Spacing48)*4), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("来源文件名").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						ti := ui.TextInputBase(srcNameSig).Placeholder("plate_readout.csv").Key("run-readout-src:" + baseKey).Label("来源文件名")
						styleRunRecessedInput(tok, ti)
					})
					ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("读数备注").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						ti := ui.TextInputBase(rNoteSig).Placeholder("可选").Key("run-readout-note:" + baseKey).Label("读数备注")
						styleRunRecessedInput(tok, ti)
					})
					if activeOp.Status == asterdoc.RunOpCompleted {
						ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3), style.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Text("读数更正原因").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							ti := ui.TextInputBase(amendReasonSig).Placeholder("必填").Key("run-readout-amend-reason:" + baseKey).Label("读数更正原因")
							styleRunRecessedInput(tok, ti)
						})
					}
					components.Button("预览读数绑定", components.ButtonGhost).OnClick(func() {
						preview, err := asterdoc.PreviewRunPlateReadout(run, activeOp.OperationID, activeOp.ContainerID, srcNameSig.Peek(), []byte(rawCSVSig.Peek()), labio.PlateImportOptions{})
						if err != nil {
							delete(runReadoutPreviewByOp, baseKey)
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						runReadoutPreviewByOp[baseKey] = preview
						a.invalidateUI()
					})
					if activeOp.Status == asterdoc.RunOpCompleted {
						components.Button("更正读数记录", components.ButtonSecondary).OnClick(func() {
							var store asterdoc.ExternalAttachmentStore
							if a.vault != nil {
								store = a.vault
							}
							if err := asterdoc.AmendRunReadoutWithStore(run, activeOp.OperationID, activeOp.ContainerID, srcNameSig.Peek(), []byte(rawCSVSig.Peek()), labio.PlateImportOptions{}, store, rNoteSig.Peek(), amendReasonSig.Peek(), time.Now()); err != nil {
								a.setRunError(relPath, err.Error())
								a.invalidateUI()
								return
							}
							delete(runReadoutPreviewByOp, baseKey)
							a.saveUpdatedRun(relPath, run)
						})
					} else {
						components.Button("写入本 Run 数据集", components.ButtonSecondary).OnClick(func() {
							var store asterdoc.ExternalAttachmentStore
							if a.vault != nil {
								store = a.vault
							}
							if err := asterdoc.ImportRunPlateReadoutWithStore(run, activeOp.OperationID, activeOp.ContainerID, srcNameSig.Peek(), []byte(rawCSVSig.Peek()), labio.PlateImportOptions{}, store, time.Now()); err != nil {
								a.setRunError(relPath, err.Error())
								a.invalidateUI()
								return
							}
							delete(runReadoutPreviewByOp, baseKey)
							a.setRunError(relPath, "")
							a.saveUpdatedRun(relPath, run)
						})
					}
				})
				if preview, ok := runReadoutPreviewByOp[baseKey]; ok {
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						components.Badge(fmt.Sprintf("预览：匹配 %d 孔 · 未匹配 %d 孔", preview.MatchedWells, preview.UnmatchedWells), components.BadgeNeutral)
						metaTxt := fmt.Sprintf("样本绑定 %d 条 · 排除 %d 条 · 指标 %s", preview.SampleBoundRows, preview.ExcludedRows, strings.Join(preview.MetricColumns, ", "))
						if len(preview.Wells) > 0 {
							metaTxt += " · 孔位：" + strings.Join(preview.Wells, ", ")
						}
						ui.Text(metaTxt).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
					})
				}
				if activeOp.Readout != nil {
					ro := activeOp.Readout
					if len(ro.Rows) > 0 && !ro.ManualSummaryOnly {
						ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
							var roMeta []string
							roMeta = append(roMeta, "来源文件 "+firstNonEmptyRun(ro.SourceFileName, "—"))
							if ro.PlateID != "" {
								roMeta = append(roMeta, "孔板 "+runReviewPlateLabel(frozenDoc, ro.PlateID))
							}
							roMeta = append(roMeta, "指标 "+strings.Join(ro.MetricColumns, ", "))
							roMeta = append(roMeta, fmt.Sprintf("已绑定 %d 条孔位读数", len(ro.Rows)))
							ui.Text(strings.Join(roMeta, " · ")).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
							if ro.AnalysisSummary != nil {
								renderRunCCK8SummaryPills(tok, ro.AnalysisSummary)
							}
							for _, rec := range run.Analyses {
								if rec.Binding.OperationID == activeOp.OperationID {
									if rec.CCK8 != nil && ro.AnalysisSummary != nil && len(run.Analyses) == 1 {
										continue
									}
									renderRunAnalysisRecordSummary(tok, rec)
								}
							}
						})
					} else if ro.ManualSummaryOnly || (len(ro.Rows) == 0 && ro.RecordedRows > 0) {
						components.Badge("仅手工记录行数（未导入原始读数）", components.BadgeWarning)
					}
				}
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text("实测读数行数").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.NoShrink(true))
					ti := ui.TextInputBase(rowsSig).Placeholder("如 24").Key("run-readout-rows:" + baseKey).Label("实测读数行数")
					styleRunRecessedInput(tok, ti, style.Width(float32(tok.Spacing48)*2))
					components.Button("仅记行数", components.ButtonGhost).OnClick(func() {
						rows, err := strconv.Atoi(strings.TrimSpace(rowsSig.Peek()))
						if err != nil {
							a.setRunError(relPath, "实测读数行数必须为整数")
							a.invalidateUI()
							return
						}
						if err := asterdoc.RecordRunReadout(run, activeOp.OperationID, rows, rNoteSig.Peek(), time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
					ui.Text("仅记行数备注（沿用上方读数备注）").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				})
			})
		}

		// 3a. Seeding Run-local Count Entry & Deterministic Readout
		if activeOp.Kind == "seeding" {
			a.renderRunSeedingPanel(relPath, run, activeOp)
		}

		// 3b. Frozen Ratio Prep Readout
		if activeOp.Kind == "ratio_dilution" {
			a.renderRunRatioPanel(activeOp)
		}

		// 3b2. Wave 3 Multi-Condition Image Capture & ROI Overlay
		if activeOp.Kind == "image_compare" || activeOp.ImageCapture != nil {
			a.renderWave3RunImageComparePanel(relPath, run, activeOp)
		}

		// 3b3. Wave 4 Molecular Panels (WB Membrane Cut, Thermocycler, Ordered Master Mix)
		if activeOp.WBMembrane != nil {
			a.renderWave4RunWBMembranePanel(relPath, run, activeOp)
		}
		if activeOp.Thermocycler != nil {
			a.renderWave4RunThermocyclerPanel(relPath, run, activeOp)
		}
		if activeOp.MasterMix != nil {
			a.renderWave4RunMasterMixPanel(relPath, run, activeOp)
		}

		// 3b4. Wave 5 Complex / Longitudinal Panels
		if activeOp.Wave5 != nil {
			a.renderWave5RunPanel(relPath, run, activeOp)
		}

		// 3b5. Wave 6 Long-tail Scientific Panels
		if activeOp.Wave6 != nil {
			a.renderWave6RunPanel(relPath, run, activeOp)
		}

		// 3c. Linked Container Plate Highlight & Run-local Outlier Controls
		if activeOp.ContainerID != "" && activeOp.Wave6 == nil {
			a.renderRunPlatePanel(relPath, run, activeOp)
		}

		// 3d. Operation Execution Footer: Actual Volume, Deviation Note, Complete
		a.renderRunExecutionFooter(relPath, run, activeOp)

		// 4. Recorded Deviations Log for this Run
		if len(run.Deviations) > 0 {
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Textf("本 Run 偏离与异常记录（%d 条）", len(run.Deviations)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
				for _, dev := range run.Deviations {
					dev := dev
					tag := "偏离"
					if dev.Kind == "outlier_well" {
						tag = "异常孔 " + dev.WellID
					} else if dev.Kind == "outlier_well_cleared" {
						tag = "恢复孔 " + dev.WellID
					}
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						kit.Badge(tag, components.BadgeWarning)
						ui.Text(dev.Content).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
						ui.Spacer()
						ui.Text(dev.RecordedAt.Format("15:04:05")).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
					})
				}
			})
		}
			})
		})
	})
}

func (a *app) renderRunSeedingPanel(relPath string, run *asterdoc.ScientificRun, op *asterdoc.RunOperationRecord) {
	tok := theme.GetTokens(ui.Current().Theme())
	baseKey := run.RunID + ":" + op.OperationID

	defaultSq := ""
	defaultDead := ""
	defaultAvail := ""
	defaultDil := "2"
	if op.CellCount != nil {
		if op.CellCount.AvailableStockVolumeUL != nil {
			defaultAvail = strconv.FormatFloat(*op.CellCount.AvailableStockVolumeUL, 'f', -1, 64)
		}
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
	availSig := a.runInputSig("avail-stock:"+baseKey, defaultAvail)
	amendReasonSig := a.runInputSig("amend-reason:"+baseKey, "")
	buildOverride := func() (asterdoc.RunCellCountOverride, error) {
		sqs, err := parseIntCSV(sqSig.Peek())
		if err != nil {
			return asterdoc.RunCellCountOverride{}, fmt.Errorf("活细胞计数格式无效：%w", err)
		}
		var deads []int
		if strings.TrimSpace(deadSig.Peek()) != "" {
			deads, err = parseIntCSV(deadSig.Peek())
			if err != nil {
				return asterdoc.RunCellCountOverride{}, fmt.Errorf("死细胞计数格式无效：%w", err)
			}
		}
		dil, err := strconv.ParseFloat(strings.TrimSpace(dilSig.Peek()), 64)
		if err != nil || math.IsNaN(dil) || dil == 0 {
			return asterdoc.RunCellCountOverride{}, fmt.Errorf("稀释倍数必须大于 0")
		}
		ov := asterdoc.RunCellCountOverride{SquareCounts: sqs, DeadCounts: deads, DilutionFactor: &dil}
		if raw := strings.TrimSpace(availSig.Peek()); raw != "" {
			v, err := strconv.ParseFloat(raw, 64)
			if err != nil || math.IsNaN(v) {
				return asterdoc.RunCellCountOverride{}, fmt.Errorf("可用原悬液体积 (µL) 必须为数值")
			}
			ov.AvailableStockVolumeUL = &v
		}
		return ov, nil
	}

	seedingCard := ui.Column().Key("run-seeding:"+baseKey).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12)),
		style.Gap(float32(tok.Spacing8)),
	)
	kit.ApplyElevation(seedingCard, tok, kit.ElevationCard)
	seedingCard.Children(func() {
		ui.Text("台面细胞计数录入（仅写入本 Run，不修改实验设计）").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*4), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("4 大格活细胞计数（逗号分隔）").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ti := ui.TextInputBase(sqSig).Placeholder("如 75,76,74,75").Key("run-sq-in:" + baseKey).Label("4 大格活细胞数")
				styleRunRecessedInput(tok, ti)
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("死细胞计数（可选）").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ti := ui.TextInputBase(deadSig).Placeholder("如 3,2,3,2").Key("run-dead-in:" + baseKey).Label("4 大格死细胞数")
				styleRunRecessedInput(tok, ti)
			})
			ui.Column().Style(style.Width(float32(tok.Spacing48)*2), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("台盼蓝稀释倍数").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ti := ui.TextInputBase(dilSig).Placeholder("2").Key("run-dil-in:" + baseKey).Label("稀释倍数")
				styleRunRecessedInput(tok, ti)
			})
			ui.Column().Style(style.Width(float32(tok.Spacing48)*2), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("可用原悬液体积 (µL)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ti := ui.TextInputBase(availSig).Placeholder("可选").Key("run-avail-stock:" + baseKey).Label("可用原悬液体积 (µL)")
				styleRunRecessedInput(tok, ti)
			})
			if op.Status != asterdoc.RunOpCompleted {
				components.Button("录入并计算", components.ButtonSecondary).OnClick(func() {
					ov, err := buildOverride()
					if err != nil {
						a.setRunError(relPath, err.Error())
						a.invalidateUI()
						return
					}
					if err := asterdoc.RecordRunCellCountWithOverride(run, op.OperationID, ov, time.Now()); err != nil {
						a.setRunError(relPath, err.Error())
						a.invalidateUI()
						return
					}
					a.saveUpdatedRun(relPath, run)
				})
			} else {
				ui.Column().Style(style.Width(float32(tok.Spacing48)*3), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text("更正原因").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					ti := ui.TextInputBase(amendReasonSig).Placeholder("必填").Key("run-amend-reason:" + baseKey).Label("更正原因")
					styleRunRecessedInput(tok, ti)
				})
				components.Button("更正计数", components.ButtonSecondary).OnClick(func() {
					ov, err := buildOverride()
					if err != nil {
						a.setRunError(relPath, err.Error())
						a.invalidateUI()
						return
					}
					if err := asterdoc.AmendRunCellCount(run, op.OperationID, ov, strings.TrimSpace(amendReasonSig.Peek()), time.Now()); err != nil {
						a.setRunError(relPath, err.Error())
						a.invalidateUI()
						return
					}
					a.saveUpdatedRun(relPath, run)
				})
			}
		})

		if len(op.Amendments) > 0 {
			components.Badge(fmt.Sprintf("已更正 %d 次", len(op.Amendments)), components.BadgeWarning)
			for _, am := range op.Amendments {
				ui.Textf("%s：%s -> %s（%s）", am.Reason, am.BeforeSummary, am.AfterSummary, am.AmendedAt.Format("15:04:05")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			}
		}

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
	ratioCard := ui.Column().Key("run-ratio:"+op.OperationID).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12)),
		style.Gap(float32(tok.Spacing8)),
	)
	kit.ApplyElevation(ratioCard, tok, kit.ElevationCard)
	ratioCard.Children(func() {
		ui.Text("工作液配制计划（基于冻结快照）").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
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

func runHeatmapMobile() bool {
	if c := ui.Current(); c != nil {
		if w := c.Size().Peek().Width; w > 0 && w < 680 {
			return true
		}
	}
	return false
}

// runReadoutForPlate merges imported readout rows bound to plateID across Run operations.
func runReadoutForPlate(run *asterdoc.ScientificRun, plateID string) *asterdoc.RunReadoutRecord {
	if run == nil {
		return nil
	}
	var merged *asterdoc.RunReadoutRecord
	for i := range run.Operations {
		ro := run.Operations[i].Readout
		if ro == nil || ro.ManualSummaryOnly || len(ro.Rows) == 0 {
			continue
		}
		if ro.PlateID != "" && ro.PlateID != plateID {
			continue
		}
		if merged == nil {
			merged = &asterdoc.RunReadoutRecord{PlateID: plateID, MetricUnits: map[string]string{}}
		}
		if len(merged.MetricColumns) == 0 {
			merged.MetricColumns = append(merged.MetricColumns, ro.MetricColumns...)
		}
		for k, v := range ro.MetricUnits {
			if _, ok := merged.MetricUnits[k]; !ok {
				merged.MetricUnits[k] = v
			}
		}
		for _, r := range ro.Rows {
			if r.PlateID != "" && r.PlateID != plateID {
				continue
			}
			merged.Rows = append(merged.Rows, r)
		}
	}
	if merged == nil || len(merged.Rows) == 0 {
		return nil
	}
	return merged
}

func buildRunPlateHeatmapState(doc *asterdoc.Document, run *asterdoc.ScientificRun, plate *asterdoc.Plate, ro *asterdoc.RunReadoutRecord, opID, selectedWell string, readOnly bool, onSelect func(string), onToggle func(string)) *vizui.PlateHeatmapState {
	format := plate.Format
	if format == 0 {
		r, c := asterdoc.PlateFormatDimensions(plate)
		format = r * c
	}
	metric := ""
	if len(ro.MetricColumns) > 0 {
		metric = ro.MetricColumns[0]
	}
	if metric == "" && len(ro.Rows) > 0 {
		metric = ro.Rows[0].Metric
	}
	unit := ro.MetricUnits[metric]
	lblMap := asterdoc.PlateGroupLabelMap(doc)
	plateGroups := plate.WellGroups()
	st := vizui.NewPlateHeatmapState(plate.ID, firstNonEmptyRun(plate.Title, plate.ID), format, metric, unit)
	st.LayerMode = "heatmap"
	st.SelectedWell = selectedWell
	st.ReadOnly = readOnly
	st.OnSelectWell = onSelect
	st.OnToggleExclude = onToggle
	for _, row := range ro.Rows {
		if metric != "" && row.Metric != "" && row.Metric != metric {
			continue
		}
		wellID := strings.ToUpper(strings.TrimSpace(row.Well))
		if wellID == "" {
			continue
		}
		if unit == "" && row.Unit != "" {
			st.Unit = row.Unit
			unit = row.Unit
		}
		gid := firstNonEmptyRun(row.GroupID, plateGroups[wellID])
		gname := firstNonEmptyRun(row.GroupName, lblMap[gid])
		ws, hasWS := run.WellStatuses[plate.ID][wellID]
		opExcluded := false
		if hasWS {
			for _, oid := range ws.ExcludeFromOps {
				if oid == opID && opID != "" {
					opExcluded = true
				}
			}
		}
		hw := vizui.PlateHeatmapWell{
			WellID: wellID, GroupID: gid, GroupName: gname,
			SampleID: firstNonEmptyRun(row.SampleID, plate.Samples[wellID]),
			RawValue: row.RawValue,
		}
		if row.Value != nil {
			v := *row.Value
			hw.Value = &v
		}
		switch {
		case row.Excluded || (hasWS && (ws.ExcludeFromAnalysis || ws.Removed || opExcluded)):
			hw.Status = "excluded"
			hw.ExcludeReason = firstNonEmptyRun(row.ExcludeReason, ws.AnalysisExcludeReason, ws.FlagReason, "已排除")
		case row.ValueStatus == "above_uloq" || row.ValueStatus == "overflow":
			hw.Status = "overflow"
			if hw.RawValue == "" {
				hw.RawValue = row.ValueStatus
			}
		case row.Value != nil && (row.ValueStatus == "" || row.ValueStatus == "ok" || row.ValueStatus == "normal" || row.ValueStatus == "detected"):
			hw.Status = "ok"
		default:
			hw.Status = "missing"
			if hw.RawValue == "" {
				hw.RawValue = row.ValueStatus
			}
		}
		st.Wells[wellID] = hw
	}
	return st
}

func (a *app) renderPlateLayerSwitcher(tok theme.Tokens, key string, layerSig *ui.Signal[string]) {
	curLayer := layerSig.Get()
	renderRunSegmentedTrack(tok, "plate-layer-switch:"+key, []runSegOption{
		{ID: "layout", Label: "分组排布"},
		{ID: "heatmap", Label: "读数热图"},
	}, curLayer, func(id string) {
		layerSig.Set(id)
		a.invalidateUI()
	})
}

func (a *app) renderRunPlatePanel(relPath string, run *asterdoc.ScientificRun, op *asterdoc.RunOperationRecord) {
	frozenDoc, err := asterdoc.Parse(run.FrozenDesignSource)
	if err != nil || frozenDoc == nil {
		return
	}
	var plate *asterdoc.Plate
	for _, m := range asterdoc.FlattenModules(frozenDoc) {
		if m.Kind == "plate" && m.ID == op.ContainerID && m.Plate != nil {
			plate = m.Plate
			break
		}
	}
	if plate == nil {
		return
	}
	if a.renderWave3RunSlideRackPanel(relPath, run, op, plate) {
		return
	}
	if a.renderWave4RunGelLanesPanel(relPath, run, op, plate) {
		return
	}
	tok := theme.GetTokens(ui.Current().Theme())
	coreP := &coreasterdoc.Plate{
		Kind:          plate.Kind,
		ID:            plate.ID,
		Schema:        plate.Schema,
		Title:         plate.Title,
		Format:        plate.Format,
		Topology:      plate.Topology,
		Rows:          plate.Rows,
		Columns:       plate.Columns,
		Groups:        plate.Groups,
		Samples:       plate.Samples,
		Replicates:    plate.Replicates,
		Roles:         plate.Roles,
		Factors:       plate.Factors,
		Layers:        plate.Layers,
		ExcludedWells: plate.ExcludedWells,
		PinnedWells:   plate.PinnedWells,
	}
	isGelPlate := coreasterdoc.IsGelLanesPlate(coreP)
	isRack1D := strings.EqualFold(strings.TrimSpace(plate.Topology), "rack_1d")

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

	opCtx := asterdoc.BuildRunPlateOperationContext(frozenDoc, run)
	opExcludedSet := map[string]bool{}
	for _, w := range opCtx.Operations[op.OperationID].ExcludedWells {
		if nw := strings.ToUpper(strings.TrimSpace(w)); nw != "" {
			opExcludedSet[nw] = true
		}
	}
	highlightedWells := make([]string, 0, len(op.ResolvedWells))
	for _, w := range op.ResolvedWells {
		if !opExcludedSet[strings.ToUpper(strings.TrimSpace(w))] {
			highlightedWells = append(highlightedWells, w)
		}
	}
	var flaggedWells, opExcludedWells []string
	for wid, ws := range run.WellStatuses[plate.ID] {
		if ws.Flagged {
			flaggedWells = append(flaggedWells, wid)
		}
		if opExcludedSet[strings.ToUpper(wid)] {
			opExcludedWells = append(opExcludedWells, wid)
		}
	}
	sort.Strings(flaggedWells)
	sort.Strings(opExcludedWells)

	wellSig := a.runInputSig("outlier-well:"+run.RunID, "")
	reasonSig := a.runInputSig("outlier-reason:"+run.RunID, "")

	plateCard := ui.Column().Key("run-plate:"+stateKey+":"+op.OperationID).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12)),
		style.Gap(float32(tok.Spacing8)),
	)
	kit.ApplyElevation(plateCard, tok, kit.ElevationCard)
	plateCard.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			title := strings.TrimSpace(plate.Title)
			if title == "" {
				title = runReviewPlateLabel(frozenDoc, plate.ID)
			}
			plateHeaderTxt := "目标孔板：" + title
			if isGelPlate {
				plateHeaderTxt = "目标凝胶泳道：" + title
			} else if isRack1D {
				plateHeaderTxt = "目标排布条带：" + title
			}
			if len(highlightedWells) > 0 {
				if isGelPlate || isRack1D {
					plateHeaderTxt = fmt.Sprintf("%s（关联 %d 个目标位）", plateHeaderTxt, len(highlightedWells))
				} else {
					plateHeaderTxt = fmt.Sprintf("目标孔板：%s（高亮 %d 个操作目标孔）", title, len(highlightedWells))
				}
			}
			ui.Text(plateHeaderTxt).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
			ui.Spacer()
			if len(flaggedWells) > 0 {
				components.Badge(fmt.Sprintf("异常标记 %s", strings.Join(flaggedWells, ",")), components.BadgeWarning)
			}
			if len(opExcludedWells) > 0 {
				components.Badge(fmt.Sprintf("操作排除 %s", strings.Join(opExcludedWells, ",")), components.BadgeNeutral)
			}
		})

		renderLayoutBody := func() {
			if isGelPlate || isRack1D {
				renderRunCompactWellSlotStrip(tok, plate, coreP, run, cols, idxMap, lblMap, excludedSet, wellSig, func() {
					a.invalidateUI()
				})
				return
			}
			plateui.View(plateui.Props{
				Wells:       wells,
				Rows:        rows,
				Cols:        cols,
				Topology:    plate.Topology,
				Roles:       plate.Roles,
				Interactive: true,
				SelectedIDs: append([]string(nil), highlightedWells...),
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
		}

		if ro := runReadoutForPlate(run, plate.ID); ro != nil {
			layerSig := a.runInputSig("plate-layer:"+run.RunID+":"+plate.ID, "layout")
			revSig := a.runInputSig("plate-heatmap-rev:"+run.RunID+":"+plate.ID, "0")
			ui.Dynamic(func() {
				_ = revSig.Get()
				a.renderPlateLayerSwitcher(tok, run.RunID+":"+plate.ID, layerSig)
				if layerSig.Get() == "heatmap" {
					selWell := wellSig.Get()
					if strings.Contains(selWell, ",") {
						selWell = ""
					}
					hmState := buildRunPlateHeatmapState(frozenDoc, run, plate, ro, op.OperationID, selWell, false,
						func(wellID string) {
							wellSig.Set(wellID)
							a.invalidateUI()
						},
						func(wellID string) {
							ws := run.WellStatuses[plate.ID][wellID]
							nextExcluded := !ws.ExcludeFromAnalysis
							reason := ""
							if nextExcluded {
								reason = reasonSig.Peek()
							}
							if err := asterdoc.SetRunWellAnalysisExclusion(run, plate.ID, wellID, nextExcluded, reason, time.Now()); err != nil {
								a.setRunError(relPath, err.Error())
								revSig.Set(fmt.Sprintf("%d", time.Now().UnixNano()))
								a.invalidateUI()
								return
							}
							a.setRunError(relPath, "")
							revSig.Set(fmt.Sprintf("%d", time.Now().UnixNano()))
							a.saveUpdatedRun(relPath, run)
						})
					vizui.RenderPlateHeatmap(tok.Tokens, hmState, runHeatmapMobile())
				} else {
					renderLayoutBody()
				}
			})
		} else {
			renderLayoutBody()
		}

		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(style.Width(float32(tok.Spacing48)*2.5), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("异常孔位").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ti := ui.TextInputBase(wellSig).Placeholder("如 B4").Key("run-out-well:" + run.RunID).Label("异常孔位")
				styleRunRecessedInput(tok, ti)
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3), style.MaxWidth(340), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("异常原因").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ti := ui.TextInputBase(reasonSig).Placeholder("如 气泡 / 污染 / 漏液").Key("run-out-reason:" + run.RunID).Label("异常原因")
				styleRunRecessedInput(tok, ti)
			})
			components.Button("标记异常孔", components.ButtonSecondary).OnClick(func() {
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
			components.Button("排除本操作", components.ButtonGhost).OnClick(func() {
				changed := false
				for _, rw := range strings.Split(wellSig.Peek(), ",") {
					w := strings.ToUpper(strings.TrimSpace(rw))
					if w == "" {
						continue
					}
					st := run.WellStatuses[plate.ID][w]
					found := false
					var kept []string
					for _, oid := range st.ExcludeFromOps {
						if oid == op.OperationID {
							found = true
						} else {
							kept = append(kept, oid)
						}
					}
					if found {
						st.ExcludeFromOps = kept
					} else {
						st.ExcludeFromOps = append(kept, op.OperationID)
					}
					if err := asterdoc.SetRunWellStatus(run, plate.ID, w, st, time.Now()); err != nil {
						a.setRunError(relPath, err.Error())
						a.invalidateUI()
						return
					}
					changed = true
				}
				if !changed {
					a.setRunError(relPath, "请先选择或输入孔位")
					a.invalidateUI()
					return
				}
				a.saveUpdatedRun(relPath, run)
			})
			components.Button("排除统计分析", components.ButtonGhost).OnClick(func() {
				changed := false
				for _, rw := range strings.Split(wellSig.Peek(), ",") {
					w := strings.ToUpper(strings.TrimSpace(rw))
					if w == "" {
						continue
					}
					st := run.WellStatuses[plate.ID][w]
					nextExcluded := !st.ExcludeFromAnalysis
					reason := ""
					if nextExcluded {
						reason = reasonSig.Peek()
					}
					if err := asterdoc.SetRunWellAnalysisExclusion(run, plate.ID, w, nextExcluded, reason, time.Now()); err != nil {
						a.setRunError(relPath, err.Error())
						a.invalidateUI()
						return
					}
					changed = true
				}
				if !changed {
					a.setRunError(relPath, "请先选择或输入孔位")
					a.invalidateUI()
					return
				}
				a.setRunError(relPath, "")
				a.runInputSig("plate-heatmap-rev:"+run.RunID+":"+plate.ID, "0").Set(fmt.Sprintf("%d", time.Now().UnixNano()))
				a.saveUpdatedRun(relPath, run)
			})
		})
	})
}

func (a *app) renderRunExecutionFooter(relPath string, run *asterdoc.ScientificRun, op *asterdoc.RunOperationRecord) {
	tok := theme.GetTokens(ui.Current().Theme())
	baseKey := run.RunID + ":" + op.OperationID
	allOpsFinished := len(run.Operations) > 0
	for i := range run.Operations {
		if run.Operations[i].Status != asterdoc.RunOpCompleted && run.Operations[i].Status != asterdoc.RunOpSkipped {
			allOpsFinished = false
			break
		}
	}

	defaultActual := ""
	if op.ActualVolumeUL != nil {
		defaultActual = strconv.FormatFloat(*op.ActualVolumeUL, 'f', -1, 64)
	}
	volSig := a.runInputSig("actual-vol:"+baseKey, defaultActual)
	noteSig := a.runInputSig("actual-note:"+baseKey, op.ActualNote)

	footerBar := ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12)),
		style.Gap(float32(tok.Spacing8)),
	)
	kit.ApplyElevation(footerBar, tok, kit.ElevationCard)
	footerBar.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(style.Width(float32(tok.Spacing48)*2.5), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("实测总用量 (µL)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ti := ui.TextInputBase(volSig).Placeholder("可选，如 1950").Key("run-act-vol:" + baseKey).Label("实测用量 (µL)")
				styleRunRecessedInput(tok, ti)
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3.5), style.MaxWidth(340), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("执行备注 / 偏离说明").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ti := ui.TextInputBase(noteSig).Placeholder("记录实际操作观察或偏离").Key("run-act-note:" + baseKey).Label("执行备注或偏离说明")
				styleRunRecessedInput(tok, ti)
			})
			ui.Spacer()
			ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.NoShrink(true)).Children(func() {
				devBtn := components.Button("记录偏离", components.ButtonGhost).Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)))
				theme.ApplyTactilePress(devBtn)
				devBtn.OnClick(func() {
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
				if op.Status == asterdoc.RunOpCompleted {
					primaryFooter := components.ButtonSecondary
					amendBtn := components.Button("更正实测记录", primaryFooter).Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)))
					theme.ApplyTactilePress(amendBtn)
					amendBtn.OnClick(func() {
						var actualPtr *float64
						var mode asterdoc.RunActualConfirmation
						if raw := strings.TrimSpace(volSig.Peek()); raw != "" {
							v, err := strconv.ParseFloat(raw, 64)
							if err != nil || math.IsNaN(v) || v == 0 {
								a.setRunError(relPath, "实测用量 (µL) 必须大于 0")
								a.invalidateUI()
								return
							}
							actualPtr = &v
							mode = asterdoc.ActualMeasured
						}
						if err := asterdoc.AmendRunOperationActual(run, op.OperationID, mode, actualPtr, noteSig.Peek(), noteSig.Peek(), time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
				} else {
					planBtn := components.Button("确认按计划执行", components.ButtonSecondary).Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)))
					theme.ApplyTactilePress(planBtn)
					planBtn.OnClick(func() {
						if err := asterdoc.CompleteRunOperationWithConfirm(run, op.OperationID, asterdoc.ActualConfirmedAsPlanned, nil, noteSig.Peek(), time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
					skipBtn := components.Button("跳过此操作", components.ButtonGhost).Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)))
					theme.ApplyTactilePress(skipBtn)
					skipBtn.OnClick(func() {
						if err := asterdoc.SkipRunOperation(run, op.OperationID, noteSig.Peek(), time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
					primaryOpBtn := components.ButtonPrimary
					if run.Status != asterdoc.RunStatusRunning || allOpsFinished {
						primaryOpBtn = components.ButtonSecondary
					}
					doneBtn := components.Button("完成当前操作", primaryOpBtn).Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing16)))
					theme.ApplyTactilePress(doneBtn)
					doneBtn.OnClick(func() {
						var actualPtr *float64
						if raw := strings.TrimSpace(volSig.Peek()); raw != "" {
							v, err := strconv.ParseFloat(raw, 64)
							if err != nil || math.IsNaN(v) || v == 0 {
								a.setRunError(relPath, "实测用量 (µL) 必须大于 0")
								a.invalidateUI()
								return
							}
							actualPtr = &v
						}
						if err := asterdoc.CompleteRunOperationWithConfirm(run, op.OperationID, "", actualPtr, noteSig.Peek(), time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
				}
			})
		})
	})
}

type compactWellSlot struct {
	ID      string
	MatchID string
	Sub     string
	Meta    string
	GroupID string
	Role    string
}

func renderRunCompactWellSlotStrip(
	tok theme.Tokens,
	plate *asterdoc.Plate,
	coreP *coreasterdoc.Plate,
	run *asterdoc.ScientificRun,
	cols int,
	idxMap map[string]int,
	lblMap map[string]string,
	excludedSet map[string]bool,
	wellSig *ui.Signal[string],
	onSelect func(),
) {
	var slots []compactWellSlot
	emptyCount := 0

	if gel, ok := coreasterdoc.ParseGelLanesFromPlate(coreP); ok && len(gel.Lanes) > 0 {
		for _, ln := range gel.Lanes {
			sid := fmt.Sprintf("L%d", ln.LaneNo)
			matchID := strings.TrimSpace(ln.SlotKey)
			if matchID == "" {
				matchID = sid
			}
			meta := ""
			if ln.LoadVolUL > 0 {
				meta = fmt.Sprintf("%.0fµL", ln.LoadVolUL)
			}
			sub := firstNonEmptyRun(ln.Label, ln.SampleID, lblMap[ln.GroupID], ln.GroupID, ln.Role)
			slots = append(slots, compactWellSlot{
				ID:      sid,
				MatchID: matchID,
				Sub:     sub,
				Meta:    meta,
				GroupID: strings.TrimSpace(ln.GroupID),
				Role:    strings.TrimSpace(ln.Role),
			})
		}
		if gel.CombSlots > len(gel.Lanes) {
			emptyCount = gel.CombSlots - len(gel.Lanes)
		}
	} else {
		wellGroups := plate.WellGroups()
		if cols <= 0 {
			cols = 8
		}
		for c := 1; c <= cols; c++ {
			aKey := fmt.Sprintf("A%d", c)
			nKey := strconv.Itoa(c)
			key := aKey
			gid := strings.TrimSpace(wellGroups[aKey])
			if gid == "" && wellGroups[nKey] != "" {
				gid = strings.TrimSpace(wellGroups[nKey])
				key = nKey
			}
			sample := strings.TrimSpace(plate.Samples[aKey])
			if sample == "" && plate.Samples[nKey] != "" {
				sample = strings.TrimSpace(plate.Samples[nKey])
				key = nKey
			}
			role := strings.TrimSpace(plate.Roles[aKey])
			if role == "" && plate.Roles[nKey] != "" {
				role = strings.TrimSpace(plate.Roles[nKey])
				key = nKey
			}
			if gid == "" && sample == "" && role == "" {
				emptyCount++
				continue
			}
			slots = append(slots, compactWellSlot{
				ID:      key,
				MatchID: key,
				Sub:     firstNonEmptyRun(sample, lblMap[gid], gid, role),
				GroupID: gid,
				Role:    role,
			})
		}
	}

	ui.Row().Key("run-compact-well-strip:"+plate.ID).Style(
		style.Width(style.Fill),
		style.Wrap(true),
		style.Align(style.Center),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		for _, sl := range slots {
			sl := sl
			groupCol := tok.BorderStrong
			if sl.GroupID != "" && !strings.EqualFold(sl.Role, "ladder") {
				if gc := plateui.GroupColorIndexed(sl.GroupID, idxMap, tok.Dark); gc.A > 0 {
					groupCol = gc
				} else {
					groupCol = tok.InfoText
				}
			} else if strings.EqualFold(sl.Role, "ladder") {
				groupCol = tok.InfoText
			}

			curSel := strings.TrimSpace(wellSig.Get())
			isSel := strings.EqualFold(curSel, sl.ID) || (sl.MatchID != "" && strings.EqualFold(curSel, sl.MatchID))
			ws := run.WellStatuses[plate.ID][sl.ID]
			if !ws.Flagged && sl.MatchID != "" {
				ws = run.WellStatuses[plate.ID][sl.MatchID]
			}
			isFlagged := ws.Flagged
			isExcl := excludedSet[strings.ToUpper(sl.ID)] || (sl.MatchID != "" && excludedSet[strings.ToUpper(sl.MatchID)])

			slotBg := tok.Elevated
			slotBd := tok.BorderSubtle
			if isSel {
				slotBg = tok.InfoBg
				slotBd = tok.InfoText
			} else if isFlagged || isExcl {
				slotBg = tok.WarningBg
				slotBd = tok.Warning
			}

			btn := ui.ButtonBase().Key("run-well-slot:"+plate.ID+":"+sl.ID).Label(sl.ID).Style(
				style.MinWidth(float32(tok.Spacing48)+float32(tok.Spacing16)),
				style.MaxWidth(float32(tok.Spacing48)*2+float32(tok.Spacing8)),
				style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(slotBg),
				style.BorderWidth(1),
				style.BorderColor(slotBd),
				style.Hover(style.Background(tok.ElementHover)),
				ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
			)
			theme.ApplyTactilePress(btn)
			btn.Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
					ui.Box().Style(
						style.Width(style.Fill),
						style.Height(float32(tok.Spacing4)*0.75),
						style.Radius(float32(tok.PillRadius)),
						style.Background(groupCol),
					)
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text(sl.ID).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.FontWeight(style.Semibold),
							style.FontFeatures("tnum"),
							style.TextColor(tok.Text),
							style.SingleLine(true),
						)
						ui.Spacer()
						if sl.Meta != "" {
							ui.Text(sl.Meta).Style(
								style.FontSize(float32(tok.TextMeta)),
								style.FontFeatures("tnum"),
								style.TextColor(tok.TextMuted),
								style.SingleLine(true),
							)
						}
					})
					if sl.Sub != "" {
						ui.Text(sl.Sub).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.TextColor(tok.TextMuted),
							style.SingleLine(true),
							style.Ellipsis("…"),
						)
					}
				})
			})
			btn.OnClick(func() {
				if strings.EqualFold(strings.TrimSpace(wellSig.Peek()), sl.ID) {
					wellSig.Set("")
				} else {
					wellSig.Set(sl.ID)
				}
				if onSelect != nil {
					onSelect()
				}
			})
		}
		if len(slots) == 0 {
			ui.Text("暂无已分配槽位").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
		}
		if emptyCount > 0 {
			kit.Badge(fmt.Sprintf("空余 %d 槽位", emptyCount), components.BadgeNeutral)
		}
	})
}

func runReviewPlateLabel(frozenDoc *asterdoc.Document, plateID string) string {
	pid := strings.TrimSpace(plateID)
	if frozenDoc != nil && pid != "" {
		for _, m := range asterdoc.FlattenModules(frozenDoc) {
			if m.ID != pid {
				continue
			}
			if m.Plate != nil && strings.TrimSpace(m.Plate.Title) != "" {
				return strings.TrimSpace(m.Plate.Title)
			}
			if m.Data != nil {
				if title, ok := m.Data["title"].(string); ok && strings.TrimSpace(title) != "" {
					return strings.TrimSpace(title)
				}
			}
		}
	}
	if pid == "" || strings.HasPrefix(pid, "blk-") || strings.HasPrefix(pid, "plate-") {
		return "实验孔板"
	}
	return pid
}

func runAmendFieldLabel(field string) string {
	switch strings.ToLower(strings.TrimSpace(field)) {
	case "actual", "actual_value", "calc":
		return "实测值"
	case "timer", "duration", "elapsed":
		return "耗时"
	case "readout", "plate_readout":
		return "读数"
	case "wells", "well_status":
		return "孔位状态"
	default:
		return "记录"
	}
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
	frozenDoc, _ := asterdoc.Parse(selectedRun.FrozenDesignSource)
	reviewReadOnly := rev.Status == asterdoc.RunStatusCompleted || rev.Status == asterdoc.RunStatusTerminated
	revProvOpenSig := a.runInputSig("rev-prov-open:"+selectedRun.RunID, "0")

	mobileReview := runHeatmapMobile()
	ui.Column().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.MaxWidth(980)).Children(func() {
			reviewRoot := ui.Column().Key("run-review-panel:"+selectedRun.RunID).Style(
				style.Width(style.Fill),
				style.Padding(0),
				style.Background(style.Transparent),
				style.BorderWidth(0),
				style.Gap(float32(tok.Spacing12)),
			)
			reviewRoot.Children(func() {
				renderCompleteBtn := func() {
					if rev.Status != asterdoc.RunStatusCompleted && rev.Status != asterdoc.RunStatusTerminated {
						btn := components.Button("完成本次执行", components.ButtonPrimary).OnClick(func() {
							if err := asterdoc.CompleteRun(selectedRun, time.Now()); err != nil {
								a.setRunError(relPath, err.Error())
								a.invalidateUI()
								return
							}
							a.saveUpdatedRun(relPath, selectedRun)
						})
						theme.ApplyTactilePress(btn)
					} else {
						btn := components.Button("重新开启", components.ButtonGhost).OnClick(func() {
							if err := asterdoc.ReopenRun(selectedRun, time.Now()); err != nil {
								a.setRunError(relPath, err.Error())
								a.invalidateUI()
								return
							}
							a.saveUpdatedRun(relPath, selectedRun)
						})
						theme.ApplyTactilePress(btn)
					}
				}
				provLbl := "溯源"
				if !mobileReview {
					provLbl = "溯源详情"
				}
				if revProvOpenSig.Get() == "1" {
					provLbl = "收起溯源"
				}
				renderProvBtn := func() {
					btn := components.Button(provLbl, components.ButtonGhost).Tooltip(fmt.Sprintf("快照 %s · 实例 %s", rev.DesignSnapshotSHA, selectedRun.RunID)).OnClick(func() {
						if revProvOpenSig.Peek() == "1" {
							revProvOpenSig.Set("0")
						} else {
							revProvOpenSig.Set("1")
						}
						a.invalidateUI()
					})
					theme.ApplyTactilePress(btn)
				}
				if mobileReview {
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Textf("%s · 第 %d 次执行回顾", docTitle, rev.RunNumber).Style(
								style.FontSize(float32(tok.TextSection)),
								style.FontWeight(style.Semibold),
								style.TextColor(tok.Text),
								style.Grow(1),
								style.MinWidth(0),
							)
							kit.Badge(runStatusShortLabel(rev.Status), runStatusBadgeTone(rev.Status))
						})
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Textf("已完成 %d · 待执行 %d · 阻塞 %d", rev.CompletedCount, rev.PendingCount, rev.BlockedCount).
								Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
							renderProvBtn()
							ui.Spacer()
							renderCompleteBtn()
						})
					})
				} else {
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
								ui.Textf("%s · 第 %d 次执行回顾", docTitle, rev.RunNumber).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
								kit.Badge(runStatusShortLabel(rev.Status), runStatusBadgeTone(rev.Status))
								kit.Badge("快照已锁定", components.BadgeNeutral)
								renderProvBtn()
							})
							ui.Textf("已完成 %d · 待执行 %d · 阻塞 %d", rev.CompletedCount, rev.PendingCount, rev.BlockedCount).
								Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
						})
						renderCompleteBtn()
					})
				}

		if revProvOpenSig.Get() == "1" {
			ui.Row().Key("rev-prov:"+selectedRun.RunID).Style(
				style.Width(style.Fill),
				style.Wrap(true),
				style.Align(style.Center),
				style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(tok.Elevated),
				style.Gap(float32(tok.Spacing12)),
				theme.AccordionTransition(),
			).Children(func() {
				ui.Textf("实例标识：%s", selectedRun.RunID).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
				ui.Textf("快照摘要：%s", rev.DesignSnapshotSHA).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
			})
		}

		if len(runs) > 1 {
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("切换 Run").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted))
				var revOpts []runSegOption
				for _, r := range runs {
					revOpts = append(revOpts, runSegOption{ID: r.RunID, Label: fmt.Sprintf("Run #%d", r.RunNumber)})
				}
				renderRunSegmentedTrack(tok, "rev-run-switch:"+selectedRun.RunID, revOpts, selectedRun.RunID, func(runID string) {
					a.reviewRunByDoc[relPath] = runID
					a.invalidateUI()
				})
			})
		}

		if rev.Status == asterdoc.RunStatusTerminated {
			kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerWarning, "终止原因："+firstNonEmptyRun(rev.TerminationReason, "未记录"), "", nil)
		}
		if rev.DesignDiverged {
			kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerWarning, "设计已更新，历史 Run 保持冻结快照不变", "", nil)
		}

		// Per-operation Plan vs Actual cards (single-surface LevelCard + calm 3-layer strip)
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
			for _, op := range rev.Operations {
				op := op
				opCard := ui.Column().Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					style.Gap(float32(tok.Spacing8)),
				)
				kit.ApplyElevation(opCard, tok, kit.ElevationCard)
				opCard.Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Text(op.Title).Style(style.FontSize(float32(tok.TextData)+1), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
						components.Badge(runOpStatusLabel(op.Status), runOpStatusTone(op.Status))
						if cTitle := strings.TrimSpace(op.ContainerTitle); cTitle != "" && cTitle != strings.TrimSpace(op.Title) {
							components.Badge(cTitle, components.BadgeNeutral)
						}
						if op.AmendmentCount > 0 {
							components.Badge(fmt.Sprintf("已更正 %d 次", op.AmendmentCount), components.BadgeWarning)
						}
						ui.Spacer()
						badgeTxt := strings.TrimSpace(op.TargetBadge)
						if badgeTxt == "0 孔" {
							badgeTxt = ""
						}
						if badgeTxt == "" && op.TargetWellCount > 0 {
							badgeTxt = fmt.Sprintf("%d 孔", op.TargetWellCount)
						}
						if badgeTxt != "" {
							ui.Text(badgeTxt).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
						}
					})
					resolvedTxt := op.ResolvedSummary
					if strings.TrimSpace(resolvedTxt) == "" {
						resolvedTxt = "—"
					}
					var deltaTxt string
					if op.ActualVolumeUL != nil && op.PlannedVolumeUL > 0 {
						delta := *op.ActualVolumeUL - op.PlannedVolumeUL
						deltaTxt = fmt.Sprintf("%+.1f µL", delta)
						if op.DeltaVolumePct != nil {
							deltaTxt += fmt.Sprintf(" (%+.1f%%)", *op.DeltaVolumePct)
						} else if op.DeltaVolumeUL != nil {
							deltaTxt = fmt.Sprintf("%+.1f µL", *op.DeltaVolumeUL)
						}
					}
					if mobileReview {
						layerList := ui.Column().Style(
							style.Width(style.Fill),
							style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
							style.Radius(tok.InnerPanelRadius(tok.Spacing4)),
							style.BorderWidth(0),
						).Dividers(style.Rule{Width: 1, Color: tok.HairlineDivider})
						theme.ApplyRecessedWell(layerList, tok)
						layerList.Children(func() {
							renderMobLayer := func(label, val string) {
								ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), 0), style.Gap(float32(tok.Spacing4))).Children(func() {
									ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
									ui.Text(val).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Medium), style.FontFeatures("tnum"), style.TextColor(tok.Text))
								})
							}
							renderMobLayer("原计划", op.PlannedSummary)
							renderMobLayer("执行方案", resolvedTxt)
							renderMobLayer("实际记录", op.ActualSummary)
							if op.DeviationSummary != "" {
								renderMobLayer("偏差", op.DeviationSummary)
							}
							if deltaTxt != "" {
								renderMobLayer("用量差值", deltaTxt)
							}
						})
					} else {
						layerStrip := ui.Row().Style(
							style.Width(style.Fill),
							style.Wrap(true),
							style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
							style.Radius(tok.InnerPanelRadius(tok.Spacing4)),
							style.BorderWidth(0),
							style.Gap(float32(tok.Spacing12)),
						)
						theme.ApplyRecessedWell(layerStrip, tok)
						layerStrip.Children(func() {
							renderLayerCol := func(label, val string) {
								ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3.2), style.Gap(float32(tok.Spacing4))).Children(func() {
									ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
									ui.Text(val).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Medium), style.FontFeatures("tnum"), style.TextColor(tok.Text))
								})
							}
							renderLayerCol("01 · 冻结计划 (Planned)", op.PlannedSummary)
							renderLayerCol("02 · 执行方案 (Resolved)", resolvedTxt)
							renderLayerCol("03 · 实际执行记录 (Actual)", op.ActualSummary)
							if op.DeviationSummary != "" {
								renderLayerCol("04 · 偏差 (Delta)", op.DeviationSummary)
							}
							if deltaTxt != "" {
								renderLayerCol("用量差值 (Δ)", deltaTxt)
							}
						})
					}
					if strings.TrimSpace(op.Note) != "" {
						ui.Text("备注："+op.Note).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					}
					var rawOp *asterdoc.RunOperationRecord
					for i := range selectedRun.Operations {
						if selectedRun.Operations[i].OperationID == op.OperationID {
							rawOp = &selectedRun.Operations[i]
							break
						}
					}
					renderWave3ReviewDetails(tok, rawOp)
					renderWave4ReviewDetails(tok, rawOp)
					if op.Kind == "data_table" && rawOp != nil && rawOp.Readout != nil && len(rawOp.Readout.Rows) > 0 && !rawOp.Readout.ManualSummaryOnly {
						ro := rawOp.Readout
						ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
							var roMeta []string
							roMeta = append(roMeta, "来源文件 "+firstNonEmptyRun(ro.SourceFileName, "—"))
							if ro.PlateID != "" {
								roMeta = append(roMeta, "孔板 "+runReviewPlateLabel(frozenDoc, ro.PlateID))
							}
							roMeta = append(roMeta, "指标 "+strings.Join(ro.MetricColumns, ", "))
							roMeta = append(roMeta, fmt.Sprintf("已绑定 %d 条孔位读数（%d 孔）", len(ro.Rows), distinctRunWells(ro.Rows)))
							ui.Text(strings.Join(roMeta, " · ")).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
							a.renderRunExplicitAnalysisPanel(tok, relPath, selectedRun, rawOp, frozenDoc, rev.Status == asterdoc.RunStatusTerminated)
						})
					}
					if op.AmendmentCount > 0 && rawOp != nil && len(rawOp.Amendments) > 0 {
						ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
							for _, am := range rawOp.Amendments {
								changeTxt := ""
								if len(am.BeforeData) > 0 || len(am.AfterData) > 0 {
									keySet := map[string]bool{}
									for k := range am.BeforeData {
										keySet[k] = true
									}
									for k := range am.AfterData {
										keySet[k] = true
									}
									keys := make([]string, 0, len(keySet))
									for k := range keySet {
										keys = append(keys, k)
									}
									sort.Strings(keys)
									var diffs []string
									for _, k := range keys {
										bv, bok := am.BeforeData[k]
										av, aok := am.AfterData[k]
										bs := fmt.Sprintf("%v", bv)
										as := fmt.Sprintf("%v", av)
										if bok != aok || bs != as {
											diffs = append(diffs, fmt.Sprintf("%s: %s -> %s", k, bs, as))
										}
									}
									changeTxt = strings.Join(diffs, " · ")
								}
								if changeTxt == "" {
									changeTxt = fmt.Sprintf("%s -> %s", am.BeforeSummary, am.AfterSummary)
								}
								ui.Textf("更正（%s）%s（原因：%s，%s）", runAmendFieldLabel(am.Field), changeTxt, firstNonEmptyRun(am.Reason, "未填写"), am.AmendedAt.Format("2006-01-02 15:04:05")).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
							}
						})
					}
				})
			}
		})

		// Readout heatmap layer per frozen plate (reuses plate@1 identity)
		if frozenDoc != nil {
			for _, m := range frozenDoc.Modules {
				if m.Kind != "plate" || m.Plate == nil {
					continue
				}
				plate := m.Plate
				ro := runReadoutForPlate(selectedRun, plate.ID)
				if ro == nil {
					continue
				}
				layerSig := a.runInputSig("review-plate-layer:"+selectedRun.RunID+":"+plate.ID, "layout")
				revWellSig := a.runInputSig("review-plate-well:"+selectedRun.RunID+":"+plate.ID, "")
				revReasonSig := a.runInputSig("review-out-reason:"+selectedRun.RunID+":"+plate.ID, "")
				revMutSig := a.runInputSig("review-heatmap-rev:"+selectedRun.RunID+":"+plate.ID, "0")
				ui.Column().Key("review-plate-heatmap:"+selectedRun.RunID+":"+plate.ID).Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Dynamic(func() {
						_ = revMutSig.Get()
						a.renderPlateLayerSwitcher(tok, "rev:"+selectedRun.RunID+":"+plate.ID, layerSig)
						if layerSig.Get() == "heatmap" {
							if !reviewReadOnly {
								ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
									ui.Text("排除原因").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
									ti := ui.TextInputBase(revReasonSig).Placeholder("点击排除孔前填写原因（如 气泡/离群）").Key("rev-out-reason:" + selectedRun.RunID + ":" + plate.ID).Label("Review 排除原因")
									styleRunRecessedInput(tok, ti, style.Grow(1), style.MinWidth(float32(tok.Spacing48)*4))
								})
							}
							var onToggle func(string)
							if !reviewReadOnly {
								onToggle = func(wellID string) {
									ws := selectedRun.WellStatuses[plate.ID][wellID]
									nextExcluded := !ws.ExcludeFromAnalysis
									reason := ""
									if nextExcluded {
										reason = revReasonSig.Peek()
									}
									if err := asterdoc.SetRunWellAnalysisExclusion(selectedRun, plate.ID, wellID, nextExcluded, reason, time.Now()); err != nil {
										a.setRunError(relPath, err.Error())
										revMutSig.Set(fmt.Sprintf("%d", time.Now().UnixNano()))
										a.invalidateUI()
										return
									}
									a.setRunError(relPath, "")
									revMutSig.Set(fmt.Sprintf("%d", time.Now().UnixNano()))
									a.saveUpdatedRun(relPath, selectedRun)
								}
							}
							onSel := func(wellID string) {
								revWellSig.Set(wellID)
								a.invalidateUI()
							}
							hmState := buildRunPlateHeatmapState(frozenDoc, selectedRun, plate, ro, "", revWellSig.Get(), reviewReadOnly, onSel, onToggle)
							vizui.RenderPlateHeatmap(tok.Tokens, hmState, runHeatmapMobile())
						}
					})
				})
			}
		}

		// Outlier wells & deviations
		if len(rev.FlaggedWellsByPlate) > 0 || len(rev.OpExcludedWellsByOp) > 0 || len(rev.AnalysisExcludedWellsByPlate) > 0 || len(rev.Deviations) > 0 {
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("异常孔与执行偏离").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
				sortedKeys := func(m map[string][]string) []string {
					keys := make([]string, 0, len(m))
					for k := range m {
						keys = append(keys, k)
					}
					sort.Strings(keys)
					return keys
				}
				opLabelByID := map[string]string{}
				for _, op := range rev.Operations {
					if op.OperationID != "" && strings.TrimSpace(op.Title) != "" {
						opLabelByID[op.OperationID] = strings.TrimSpace(op.Title)
					}
				}
				for _, pid := range sortedKeys(rev.FlaggedWellsByPlate) {
					if ws := rev.FlaggedWellsByPlate[pid]; len(ws) > 0 {
						ui.Textf("异常标记孔（待判）：%s · %s", runReviewPlateLabel(frozenDoc, pid), strings.Join(ws, ", ")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Warning))
					}
				}
				for _, oid := range sortedKeys(rev.OpExcludedWellsByOp) {
					if ws := rev.OpExcludedWellsByOp[oid]; len(ws) > 0 {
						opLbl := firstNonEmptyRun(opLabelByID[oid], "当前操作")
						ui.Textf("操作已排除孔（%s）：%s", opLbl, strings.Join(ws, ", ")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					}
				}
				for _, pid := range sortedKeys(rev.AnalysisExcludedWellsByPlate) {
					if ws := rev.AnalysisExcludedWellsByPlate[pid]; len(ws) > 0 {
						ui.Textf("统计已排除孔：%s · %s", runReviewPlateLabel(frozenDoc, pid), strings.Join(ws, ", ")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					}
				}
				for _, d := range rev.Deviations {
					ui.Textf("[%s] %s", d.RecordedAt.Format("15:04:05"), d.Content).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
				}
			})
		}
			})
		})
	})
}

func (a *app) renderRunExplicitAnalysisPanel(tok theme.Tokens, relPath string, selectedRun *asterdoc.ScientificRun, rawOp *asterdoc.RunOperationRecord, frozenDoc *asterdoc.Document, terminated bool) {
	if selectedRun == nil || rawOp == nil || rawOp.Readout == nil {
		return
	}
	ro := rawOp.Readout
	akey := selectedRun.RunID + ":" + rawOp.OperationID

	metrics := append([]string(nil), ro.MetricColumns...)
	if len(metrics) == 0 {
		seenM := map[string]bool{}
		for _, r := range ro.Rows {
			if r.Metric != "" && !seenM[r.Metric] {
				seenM[r.Metric] = true
				metrics = append(metrics, r.Metric)
			}
		}
	}
	defaultMetric := ""
	if len(metrics) > 0 {
		defaultMetric = metrics[0]
	}

	type ctrlOption struct {
		id    string
		label string
		role  string
	}
	var ctrlOpts []ctrlOption
	seenG := map[string]bool{}
	hasBlankGroup := false
	hasStdData := false
	if frozenDoc != nil {
		for _, gi := range frozenDoc.GroupList() {
			role := strings.ToLower(strings.TrimSpace(gi.Role))
			if role == "blank" || strings.EqualFold(gi.ID, "blank") {
				hasBlankGroup = true
				continue
			}
			if role == "standard" {
				hasStdData = true
				continue
			}
			if gi.ID == "" || seenG[gi.ID] {
				continue
			}
			seenG[gi.ID] = true
			ctrlOpts = append(ctrlOpts, ctrlOption{id: gi.ID, label: firstNonEmptyRun(gi.Name, gi.ID), role: role})
		}
		for _, m := range frozenDoc.Modules {
			if m.Kind == "plate" && m.Plate != nil && (m.Plate.ID == ro.PlateID || ro.PlateID == "") {
				if len(m.Plate.Layers["concentration"]) > 0 {
					hasStdData = true
				}
			}
		}
	}
	if len(ctrlOpts) == 0 {
		for _, r := range ro.Rows {
			gid := firstNonEmptyRun(r.GroupID, r.GroupName)
			if gid == "" || seenG[gid] {
				continue
			}
			role := strings.ToLower(strings.TrimSpace(r.Role))
			if role == "blank" || strings.EqualFold(gid, "blank") {
				hasBlankGroup = true
				continue
			}
			if role == "standard" {
				hasStdData = true
				continue
			}
			seenG[gid] = true
			ctrlOpts = append(ctrlOpts, ctrlOption{id: gid, label: firstNonEmptyRun(r.GroupName, gid), role: role})
		}
	}

	defaultCtrl := ""
	for _, opt := range ctrlOpts {
		if opt.role == "vehicle" || opt.role == "control" {
			defaultCtrl = opt.id
			break
		}
	}
	if defaultCtrl == "" && len(ctrlOpts) > 0 {
		defaultCtrl = ctrlOpts[0].id
	}
	defaultMethod := "cck8_viability"
	if hasStdData {
		defaultMethod = "standard_curve_bca"
	}
	defaultBlank := "none"
	if hasBlankGroup {
		defaultBlank = "group"
	}

	metricSig := a.runInputSig("analysis-metric:"+akey, defaultMetric)
	methodSig := a.runInputSig("analysis-method:"+akey, defaultMethod)
	blankSig := a.runInputSig("analysis-blank:"+akey, defaultBlank)
	ctrlSig := a.runInputSig("analysis-ctrl:"+akey, defaultCtrl)
	modelSig := a.runInputSig("analysis-model:"+akey, "ols")
	revSig := a.runInputSig("analysis-rev:"+akey, "0")

	ui.Column().Key("run-analysis-panel:"+akey).Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Dynamic(func() {
			_ = revSig.Get()
			curMetric := metricSig.Get()
			curMethod := methodSig.Get()
			curBlank := blankSig.Get()
			curCtrl := ctrlSig.Get()
			curModel := modelSig.Get()

			if !terminated {
				ui.Column().Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					style.Radius(float32(tok.PanelRadius)),
					style.Background(tok.Elevated),
					style.BorderWidth(0),
					style.Gap(float32(tok.Spacing4)),
				).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Text("分析方法绑定").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
						if len(metrics) > 0 {
							var mOpts []runSegOption
							for _, m := range metrics {
								mOpts = append(mOpts, runSegOption{ID: m, Label: m})
							}
							renderRunSegmentedTrack(tok, "analysis-metric-seg:"+akey, mOpts, curMetric, func(id string) {
								metricSig.Set(id)
								revSig.Set(fmt.Sprintf("%d", time.Now().UnixNano()))
								a.invalidateUI()
							})
						}
						renderRunSegmentedTrack(tok, "analysis-method-seg:"+akey, []runSegOption{
							{ID: "cck8_viability", Label: "CCK-8 细胞活力"},
							{ID: "standard_curve_bca", Label: "BCA 标准曲线反算"},
						}, curMethod, func(id string) {
							methodSig.Set(id)
							revSig.Set(fmt.Sprintf("%d", time.Now().UnixNano()))
							a.invalidateUI()
						})
						if curMethod == "cck8_viability" {
							renderRunSegmentedTrack(tok, "analysis-blank-seg:"+akey, []runSegOption{
								{ID: "group", Label: "按 Blank 组扣除"},
								{ID: "already_subtracted", Label: "仪器已扣除"},
								{ID: "none", Label: "不扣除"},
							}, curBlank, func(id string) {
								blankSig.Set(id)
								revSig.Set(fmt.Sprintf("%d", time.Now().UnixNano()))
								a.invalidateUI()
							})
							if len(ctrlOpts) > 0 {
								var cOpts []runSegOption
								for _, opt := range ctrlOpts {
									cOpts = append(cOpts, runSegOption{ID: opt.id, Label: opt.label})
								}
								renderRunSegmentedTrack(tok, "analysis-ctrl-seg:"+akey, cOpts, curCtrl, func(id string) {
									ctrlSig.Set(id)
									revSig.Set(fmt.Sprintf("%d", time.Now().UnixNano()))
									a.invalidateUI()
								})
							}
						} else {
							renderRunSegmentedTrack(tok, "analysis-model-seg:"+akey, []runSegOption{
								{ID: "ols", Label: "OLS"},
								{ID: "4pl", Label: "4PL"},
							}, curModel, func(id string) {
								modelSig.Set(id)
								revSig.Set(fmt.Sprintf("%d", time.Now().UnixNano()))
								a.invalidateUI()
							})
						}
						ui.Spacer()
						components.Button("运行分析", components.ButtonPrimary).OnClick(func() {
							binding := asterdoc.RunAnalysisBinding{
								OperationID: rawOp.OperationID,
								TableID:     ro.TableID,
								PlateID:     ro.PlateID,
								Metric:      metricSig.Peek(),
							}
							var err error
							if methodSig.Peek() == "standard_curve_bca" {
								binding.Method = "standard_curve_bca"
								binding.CurveModel = modelSig.Peek()
								binding.ConcUnit = "µg/mL"
								_, err = asterdoc.RunStandardCurveAnalysis(selectedRun, binding, time.Now())
							} else {
								binding.Method = "cck8_viability"
								binding.BlankMode = blankSig.Peek()
								binding.ControlGroup = ctrlSig.Peek()
								_, err = asterdoc.RunCCK8Analysis(selectedRun, binding, time.Now())
							}
							if err != nil {
								a.setRunError(relPath, err.Error())
								a.invalidateUI()
								return
							}
							a.setRunError(relPath, "")
							revSig.Set(fmt.Sprintf("%d", time.Now().UnixNano()))
							a.saveUpdatedRun(relPath, selectedRun)
						})
					})
				})
			}

			shown := 0
			for _, rec := range selectedRun.Analyses {
				if rec.Binding.OperationID == rawOp.OperationID {
					renderRunAnalysisRecordSummary(tok, rec)
					shown++
				}
			}
			if shown == 0 && ro.AnalysisSummary != nil {
				var parts []string
				for _, g := range ro.AnalysisSummary.Groups {
					if g.Group == ro.AnalysisSummary.ControlGroup {
						parts = append(parts, fmt.Sprintf("对照组 %s 相对活性 %.1f%%", g.Group, g.RelativeActivity*100))
					} else {
						parts = append(parts, fmt.Sprintf("处理组 %s %.1f%%", g.Group, g.RelativeActivity*100))
					}
				}
				if len(parts) > 0 {
					ui.Text("CCK-8 相对活力："+strings.Join(parts, " / ")).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
				}
				renderRunCCK8SummaryPills(tok, ro.AnalysisSummary)
			}
		})
	})
}

func firstNonEmptyRun(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func renderRunStatBlock(tok theme.Tokens, label, val string) {
	ui.Column().Style(style.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
		ui.Text(val).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.FontFeatures("tnum"), style.TextColor(tok.Text))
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
	case asterdoc.RunStatusTerminated:
		return "已终止"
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
	case asterdoc.RunStatusTerminated:
		return components.BadgeWarning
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
