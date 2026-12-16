package main

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/vizui"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
)

func (a *app) renderWave3RunTimerTimeline(relPath string, run *asterdoc.ScientificRun, op *asterdoc.RunOperationRecord) {
	if op == nil || op.Timer == nil || len(op.Timer.Phases) == 0 {
		return
	}
	tok := theme.GetTokens(ui.Current().Theme())
	now := time.Now()
	_ = asterdoc.RecoverRunTimerState(run, op.OperationID, now)

	intervals := make([]coreasterdoc.TimelineInterval, 0, len(op.Timer.Phases))
	for _, ph := range op.Timer.Phases {
		intervals = append(intervals, coreasterdoc.TimelineInterval{
			ID:             ph.PhaseID,
			Label:          ph.Label,
			Lane:           ph.Lane,
			ActionKind:     ph.ActionKind,
			OffsetMin:      ph.OffsetMin,
			DurationMin:    ph.PlannedMin,
			WindowMinMin:   ph.WindowMinMin,
			WindowMaxMin:   ph.WindowMaxMin,
			Status:         ph.Status,
			StartedAt:      ph.StartedAt,
			CompletedAt:    ph.CompletedAt,
			AccumulatedSec: ph.AccumulatedSec,
			ActualMin:      ph.ActualMin,
			OvertimeMin:    ph.OvertimeMin,
			WindowStatus:   ph.WindowStatus,
			Note:           ph.Note,
		})
	}
	model := coreasterdoc.ProportionalTimelineModel{
		Title:     op.Title,
		Intervals: intervals,
	}
	coreasterdoc.ComputeTimelineMetrics(&model, now)

	st := vizui.NewProportionalTimelineState(run.RunID+":"+op.OperationID, model)
	st.Mode = "run"
	st.Embedded = true
	st.ReadOnly = run.Status != asterdoc.RunStatusRunning
	st.OnRunAction = func(phaseID, action string, manualActualMin *float64) {
		var err error
		switch action {
		case "start":
			err = asterdoc.StartRunTimerPhase(run, op.OperationID, phaseID, time.Now())
		case "pause":
			err = asterdoc.PauseRunTimerPhase(run, op.OperationID, phaseID, time.Now())
		case "complete":
			err = asterdoc.CompleteRunTimerPhase(run, op.OperationID, phaseID, manualActualMin, "", time.Now())
		case "record_actual":
			if manualActualMin != nil {
				err = asterdoc.RecordRunTimerPhaseActual(run, op.OperationID, phaseID, *manualActualMin, "", time.Now())
			}
		}
		if err != nil {
			a.setRunError(relPath, err.Error())
			a.invalidateUI()
			return
		}
		a.saveUpdatedRun(relPath, run)
	}

	tlCard := ui.Column().Key("run-w3-timeline:"+op.OperationID).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12)),
		style.Gap(float32(tok.Spacing8)),
	)
	kit.ApplyElevation(tlCard, tok, kit.ElevationCard)
	tlCard.Children(func() {
		vizui.RenderProportionalTimelineContent(tok.Tokens, st, runHeatmapMobile())
		// Deduplicate overtime notice: RenderProportionalTimelineContent already renders st.Model.Diagnostics;
		// only emit a single calm borderless soft-tinted fallback notice when Diagnostics is empty.
		if op.Timer.OvertimeSec > 0 && len(st.Model.Diagnostics) == 0 {
			overtimeLabel := ""
			for _, ph := range op.Timer.Phases {
				if ph.OvertimeMin > 0 {
					overtimeLabel = ph.Label
					break
				}
			}
			msg := fmt.Sprintf("孵育超时提醒：已超出时间窗 +%.1f 分钟", float64(op.Timer.OvertimeSec)/60.0)
			if overtimeLabel != "" {
				msg = fmt.Sprintf("步骤 %s 已超出时间窗 +%.1f 分钟", overtimeLabel, float64(op.Timer.OvertimeSec)/60.0)
			}
			ui.Row().Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(tok.Warning.Alpha(0.08)),
				style.BorderWidth(0),
				style.Align(style.Center),
				style.Gap(float32(tok.Spacing8)),
			).Children(func() {
				ui.Icon(lucide.TriangleAlert()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.WarningText), style.NoShrink(true))
				ui.Text(msg).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.WarningText), style.Grow(1), style.MinWidth(0))
			})
		}
	})
}

func (a *app) renderWave3RunAllocationAudit(relPath string, run *asterdoc.ScientificRun, op *asterdoc.RunOperationRecord) {
	if op == nil || op.AllocationAudit == nil {
		return
	}
	tok := theme.GetTokens(ui.Current().Theme())
	au := op.AllocationAudit
	confirmedCount := 0
	var sampleIDs []string
	for sid, rec := range op.SampleIdentities {
		if rec.Role != "negative_control" {
			sampleIDs = append(sampleIDs, sid)
		}
		if rec.Confirmed {
			confirmedCount++
		}
	}
	sort.Strings(sampleIDs)

	allocCard := ui.Column().Key("run-w3-alloc:"+op.OperationID).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12)),
		style.Gap(float32(tok.Spacing8)),
	)
	kit.ApplyElevation(allocCard, tok, kit.ElevationCard)
	allocCard.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text("样本–检测分配冻结审计 (SC-09)").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
			kit.Badge(fmt.Sprintf("独立样本 %d", au.IndependentSampleCount), components.BadgeNeutral)
			ui.Textf("检测单元 %d · 独立阴性对照 %d", au.AssayUnitCount, au.ControlCount).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
			if confirmedCount > 0 {
				kit.Badge(fmt.Sprintf("已确认锁定样本 %d", confirmedCount), components.BadgeSuccess)
			}
		})
		allocModel := op.AllocationModel
		if allocModel == nil && strings.TrimSpace(run.FrozenDesignSource) != "" {
			if frozenDoc, pErr := asterdoc.Parse(run.FrozenDesignSource); pErr == nil && frozenDoc != nil {
				for _, m := range asterdoc.FlattenModules(frozenDoc) {
					if m.ID == op.ModuleID && m.Kind == "data_table" && coreasterdoc.IsAllocationMatrixModule(m.Data) {
						if parsedAlloc, aErr := coreasterdoc.ParseAllocationMatrix(m.Data); aErr == nil {
							allocModel = &parsedAlloc
						}
						break
					}
				}
			}
		}
		if allocModel != nil {
			st := vizui.NewAllocationMatrixBlockState(run.RunID+":"+op.OperationID, *allocModel)
			st.Mode = "run"
			st.Embedded = true
			st.ReadOnly = run.Status != asterdoc.RunStatusRunning
			for k, v := range op.AllocationProgress {
				st.RunProgress[k] = v
			}
			st.OnChange = func() {
				if err := asterdoc.SyncRunAllocationProgress(run, op.OperationID, st.RunProgress, time.Now()); err != nil {
					a.setRunError(relPath, err.Error())
					a.invalidateUI()
					return
				}
				a.saveUpdatedRun(relPath, run)
			}
			vizui.RenderAllocationMatrixContent(tok.Tokens, st, runHeatmapMobile())
		}
		if len(sampleIDs) > 0 && run.Status == asterdoc.RunStatusRunning {
			firstPending := ""
			for _, sid := range sampleIDs {
				if !op.SampleIdentities[sid].Confirmed {
					firstPending = sid
					break
				}
			}
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				if firstPending != "" {
					components.Button("确认锁定样本 "+firstPending, components.ButtonSecondary).OnClick(func() {
						if err := asterdoc.ConfirmRunSampleIdentity(run, op.OperationID, firstPending, time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
				}
				if confirmedCount < len(sampleIDs) {
					components.Button("全部样本身份确认锁定", components.ButtonSecondary).OnClick(func() {
						now := time.Now()
						for _, sid := range sampleIDs {
							_ = asterdoc.ConfirmRunSampleIdentity(run, op.OperationID, sid, now)
						}
						a.saveUpdatedRun(relPath, run)
					})
				}
			})
		}
	})
}

func (a *app) renderWave3RunSlideRackPanel(relPath string, run *asterdoc.ScientificRun, op *asterdoc.RunOperationRecord, plate *asterdoc.Plate) bool {
	if plate == nil || !strings.EqualFold(strings.TrimSpace(plate.Topology), "rack_1d") {
		return false
	}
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
	model, ok := coreasterdoc.ParseSlideRackFromPlate(coreP)
	if !ok {
		return false
	}
	tok := theme.GetTokens(ui.Current().Theme())
	st := vizui.NewSlideRackBlockState(run.RunID+":"+plate.ID, model)
	st.Mode = "run"
	st.Embedded = true
	st.ReadOnly = run.Status != asterdoc.RunStatusRunning
	for idx, reg := range model.Regions {
		if ws, hasWS := run.WellStatuses[plate.ID][reg.SlotID]; hasWS {
			if ws.Flagged || ws.ExcludeFromAnalysis || ws.Removed {
				st.Model.Regions[idx].Excluded = true
				st.Model.Regions[idx].ExcludeReason = firstNonEmptyRun(ws.FlagReason, ws.AnalysisExcludeReason, "脱片/干片")
				st.RunStages[reg.SlotID] = "脱片异常"
			} else if strings.TrimSpace(ws.Stage) != "" {
				st.RunStages[reg.SlotID] = ws.Stage
			}
		} else if op.Status == asterdoc.RunOpCompleted && idx < len(op.ResolvedWells) {
			st.RunStages[reg.SlotID] = "已封片"
		}
	}
	st.OnChange = func() {
		if err := asterdoc.SyncRunSlideRackState(run, plate.ID, st.Model, st.RunStages, time.Now()); err != nil {
			a.setRunError(relPath, err.Error())
			a.invalidateUI()
			return
		}
		a.saveUpdatedRun(relPath, run)
	}
	rackCard := ui.Column().Key("run-w3-rack:"+run.RunID+":"+plate.ID).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12)),
		style.Gap(float32(tok.Spacing8)),
	)
	kit.ApplyElevation(rackCard, tok, kit.ElevationCard)
	rackCard.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Textf("目标染色架：%s（本次操作目标 %d 个区域）", firstNonEmptyRun(plate.Title, plate.ID), len(op.ResolvedWells)).
				Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
		})
		vizui.RenderSlideRackContent(tok.Tokens, st, runHeatmapMobile())
	})
	return true
}

func (a *app) importWave3RunImageSlotBytes(relPath string, run *asterdoc.ScientificRun, opID, slotID, filename string, raw []byte) error {
	var w, h int
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(raw)); err == nil {
		w, h = cfg.Width, cfg.Height
	}
	var store asterdoc.ExternalAttachmentStore
	if a.vault != nil {
		store = a.vault
	}
	if err := asterdoc.CaptureRunImageSlot(run, opID, slotID, filename, raw, store, w, h, 0, 0, 0, "", false, time.Now()); err != nil {
		a.setRunError(relPath, err.Error())
		a.invalidateUI()
		return err
	}
	a.saveUpdatedRun(relPath, run)
	return nil
}

func (a *app) renderWave3RunImageComparePanel(relPath string, run *asterdoc.ScientificRun, op *asterdoc.RunOperationRecord) {
	if op == nil || op.ImageCapture == nil {
		return
	}
	tok := theme.GetTokens(ui.Current().Theme())
	st := vizui.NewImageCompareBlockState(run.RunID+":"+op.OperationID, op.ImageCapture.Model)
	st.Mode = "run"
	st.Embedded = true
	st.ReadOnly = run.Status != asterdoc.RunStatusRunning
	st.OnPickImport = func(slotID string) {
		paths, pErr := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: mygo.FocusedWindow(),
			Title:  fmt.Sprintf("为 %s 选择显微图像", slotID),
		})
		if pErr != nil || len(paths) == 0 || strings.TrimSpace(paths[0]) == "" {
			return
		}
		raw, rErr := os.ReadFile(paths[0])
		if rErr != nil {
			a.setRunError(relPath, fmt.Sprintf("读取图像文件失败：%v", rErr))
			a.invalidateUI()
			return
		}
		_ = a.importWave3RunImageSlotBytes(relPath, run, op.OperationID, slotID, filepath.Base(paths[0]), raw)
	}
	st.OnChange = func() {
		if err := asterdoc.SyncRunImageCompareModel(run, op.OperationID, st.Model, time.Now()); err != nil {
			a.setRunError(relPath, err.Error())
			a.invalidateUI()
			return
		}
		a.saveUpdatedRun(relPath, run)
	}
	st.LoadImage = func(assetPath string) ui.ImageSource {
		if a.vault == nil || strings.TrimSpace(assetPath) == "" {
			return nil
		}
		var wantSHA string
		for _, sl := range op.ImageCapture.Model.Slots {
			if sl.AssetPath == assetPath {
				wantSHA = sl.SHA256
				break
			}
		}
		raw, err := a.vault.ReadAndVerifyExternalAttachment(asterdoc.ExternalAttachmentRef{
			AssetPath: assetPath,
			SHA256:    wantSHA,
		})
		if err != nil || len(raw) == 0 {
			return nil
		}
		img, err := ui.DecodeImage(raw)
		if err != nil {
			return nil
		}
		return img
	}

	imgCard := ui.Column().Key("run-w3-imgcmp:"+op.OperationID).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12)),
		style.Gap(float32(tok.Spacing8)),
	)
	kit.ApplyElevation(imgCard, tok, kit.ElevationCard)
	imgCard.Children(func() {
		vizui.RenderImageCompareContent(tok.Tokens, st, runHeatmapMobile())
		if op.ImageCapture.RawSourceAssetPath != "" && op.ImageCapture.RawSourceSizeBytes > asterdoc.ExternalAttachmentThresholdBytes {
			ui.Textf("外置大图索引：%s（%.2f MiB）",
				op.ImageCapture.RawSourceAssetPath,
				float64(op.ImageCapture.RawSourceSizeBytes)/(1024*1024),
			).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
		}
	})
}

func renderWave3ReviewDetails(tok theme.Tokens, rawOp *asterdoc.RunOperationRecord) {
	if rawOp == nil {
		return
	}
	if rawOp.AllocationAudit != nil {
		au := rawOp.AllocationAudit
		confirmed := 0
		for _, rec := range rawOp.SampleIdentities {
			if rec.Confirmed {
				confirmed++
			}
		}
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			components.Badge(fmt.Sprintf("SC-09 独立样本 %d · 对照 %d", au.IndependentSampleCount, au.ControlCount), components.BadgeNeutral)
			if confirmed > 0 {
				components.Badge(fmt.Sprintf("已锁定样本 %d", confirmed), components.BadgeSuccess)
			}
		})
	}
	if rawOp.Timer != nil && len(rawOp.Timer.Phases) > 0 {
		doneN := 0
		for _, ph := range rawOp.Timer.Phases {
			if ph.Status == "completed" {
				doneN++
			}
		}
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			components.Badge(fmt.Sprintf("SC-21 阶段 %d/%d", doneN, len(rawOp.Timer.Phases)), components.BadgeNeutral)
			if rawOp.Timer.OvertimeSec > 0 {
				components.Badge(fmt.Sprintf("超时 +%s 分钟", strconv.Itoa(rawOp.Timer.OvertimeSec/60)), components.BadgeWarning)
			}
		})
	}
	if rawOp.ImageCapture != nil {
		m := rawOp.ImageCapture.Model
		roiCount := 0
		largeExternal := 0
		for _, sl := range m.Slots {
			roiCount += len(sl.ROIs)
			if sl.SizeBytes > asterdoc.ExternalAttachmentThresholdBytes && sl.AssetPath != "" && sl.SHA256 != "" {
				largeExternal++
			}
		}
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			components.Badge(fmt.Sprintf("SC-32 ROI 标注 %d", roiCount), components.BadgeNeutral)
			if largeExternal > 0 {
				components.Badge(fmt.Sprintf(">2 MiB SHA-256 已落盘 %d", largeExternal), components.BadgeSuccess)
			}
			diags := coreasterdoc.ValidateImageCompare(m)
			if len(diags) > 0 {
				components.Badge(fmt.Sprintf("质控告警 %d", len(diags)), components.BadgeWarning)
			}
		})
	}
}
