package asterdoc

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
)

const ExternalAttachmentThresholdBytes = 2 << 20 // 2 MiB

// RunTimerPhaseRecord holds live execution state for one phase of a multi-phase SC-21 proportional timeline timer.
type RunTimerPhaseRecord struct {
	PhaseID        string   `json:"phaseID"`
	Label          string   `json:"label"`
	Lane           string   `json:"lane,omitempty"`
	ActionKind     string   `json:"actionKind,omitempty"` // "hands_on" | "wait"
	OffsetMin      float64  `json:"offsetMin"`
	PlannedMin     float64  `json:"plannedMin"`
	WindowMinMin   float64  `json:"windowMinMin,omitempty"`
	WindowMaxMin   float64  `json:"windowMaxMin,omitempty"`
	Status         string   `json:"status"` // "idle" | "running" | "paused" | "completed"
	StartedAt      string   `json:"startedAt,omitempty"`
	CompletedAt    string   `json:"completedAt,omitempty"`
	AccumulatedSec int      `json:"accumulatedSec,omitempty"`
	ActualMin      *float64 `json:"actualMin,omitempty"`
	OvertimeMin    float64  `json:"overtimeMin,omitempty"`
	WindowStatus   string   `json:"windowStatus,omitempty"` // "within_window" | "under_min" | "overtime"
	Note           string   `json:"note,omitempty"`
	PausedByRun    bool     `json:"pausedByRun,omitempty"`
}

// RunSampleIdentityRecord locks sample identity inside one Run so confirmed sample identities
// cannot be silently overwritten without an explicit audited Amendment.
type RunSampleIdentityRecord struct {
	SampleID    string     `json:"sampleID"`
	Group       string     `json:"group,omitempty"`
	Role        string     `json:"role,omitempty"`
	Confirmed   bool       `json:"confirmed"`
	ConfirmedAt *time.Time `json:"confirmedAt,omitempty"`
	Note        string     `json:"note,omitempty"`
}

// RunImageCaptureRecord freezes SC-32 multi-condition imaging slots in a Run, keeping
// > 2 MiB raw binaries in ExternalAttachmentStore by SHA-256 and overlays/ROIs non-destructive.
type RunImageCaptureRecord struct {
	Model              coreasterdoc.ImageCompareModel `json:"model"`
	RawSourceAssetPath string                         `json:"rawSourceAssetPath,omitempty"`
	RawSourceSizeBytes int64                          `json:"rawSourceSizeBytes,omitempty"`
}

func buildWave3TimerOp(m Module, now time.Time) RunOperationRecord {
	inMap := calcInputsMap(m.Data)
	model := coreasterdoc.ParseProportionalTimelineFromTimer(m.Data, now)
	phases := make([]RunTimerPhaseRecord, 0, len(model.Intervals))
	var minWindowSum, maxWindowSum float64
	for _, iv := range model.Intervals {
		wMin := iv.WindowMinMin
		if wMin <= 0 {
			wMin = iv.DurationMin
		}
		wMax := iv.WindowMaxMin
		if wMax <= 0 {
			wMax = iv.DurationMin
		}
		minWindowSum += wMin
		maxWindowSum += wMax
		st := iv.Status
		if st == "" {
			st = "idle"
		}
		phases = append(phases, RunTimerPhaseRecord{
			PhaseID:        iv.ID,
			Label:          iv.Label,
			Lane:           iv.Lane,
			ActionKind:     iv.ActionKind,
			OffsetMin:      iv.OffsetMin,
			PlannedMin:     iv.DurationMin,
			WindowMinMin:   iv.WindowMinMin,
			WindowMaxMin:   iv.WindowMaxMin,
			Status:         st,
			StartedAt:      iv.StartedAt,
			CompletedAt:    iv.CompletedAt,
			AccumulatedSec: iv.AccumulatedSec,
			ActualMin:      iv.ActualMin,
			Note:           iv.Note,
		})
	}
	plannedSec := int(model.TotalSpanMin * 60)
	if plannedSec <= 0 {
		plannedSec = int(minWindowSum * 60)
	}
	return RunOperationRecord{
		OperationID: firstNonEmpty(textValue(m.Data, "operation_id"), textValue(inMap, "operation_id"), m.ID),
		ModuleID:    m.ID,
		Title:       firstNonEmpty(model.Title, textValue(m.Data, "title"), "比例时间线计时"),
		Kind:        "timer",
		Status:      RunOpPending,
		Timer: &RunTimerRecord{
			PlannedSec:   plannedSec,
			Status:       "idle",
			WindowMinSec: int(minWindowSum * 60),
			WindowMaxSec: int(maxWindowSum * 60),
			Phases:       phases,
		},
	}
}

func populateAllocationAuditOnOp(m Module, rec *RunOperationRecord, now time.Time) {
	if rec == nil || !coreasterdoc.IsAllocationMatrixModule(m.Data) {
		return
	}
	alloc, err := coreasterdoc.ParseAllocationMatrix(m.Data)
	if err != nil {
		return
	}
	audit := coreasterdoc.AuditAllocationMatrix(alloc)
	rec.AllocationAudit = &audit
	if rec.Readout != nil {
		rec.Readout.RecordedRows = len(alloc.Samples) + len(alloc.Controls)
	}
	identities := make(map[string]RunSampleIdentityRecord, len(alloc.Samples)+len(alloc.Controls))
	for _, s := range alloc.Samples {
		if strings.TrimSpace(s.SampleID) == "" {
			continue
		}
		identities[s.SampleID] = RunSampleIdentityRecord{
			SampleID: s.SampleID,
			Group:    s.Group,
			Role:     firstNonEmpty(s.Role, "sample"),
		}
	}
	for _, ctrl := range alloc.Controls {
		cid := firstNonEmpty(ctrl.Label, ctrl.ControlID)
		if cid == "" {
			continue
		}
		identities[cid] = RunSampleIdentityRecord{
			SampleID: cid,
			Group:    "阴性对照",
			Role:     firstNonEmpty(ctrl.Role, "negative_control"),
		}
	}
	rec.SampleIdentities = identities
	_ = now
}

func buildRunImageCompareOp(m Module, platesByID map[string]*Plate) RunOperationRecord {
	inMap := calcInputsMap(m.Data)
	model, _ := coreasterdoc.ParseImageCompareFromAttachment(m.Data)
	cTitle := ""
	if p := platesByID[model.ContainerRef]; p != nil {
		cTitle = firstNonEmpty(strings.TrimSpace(p.Title), model.ContainerRef)
	}
	return RunOperationRecord{
		OperationID:    firstNonEmpty(textValue(m.Data, "operation_id"), textValue(inMap, "operation_id"), m.ID),
		ModuleID:       m.ID,
		Title:          firstNonEmpty(model.Title, textValue(m.Data, "title"), "多条件显微图像对照"),
		Kind:           "image_compare",
		ContainerID:    model.ContainerRef,
		ContainerTitle: cTitle,
		Status:         RunOpPending,
		ImageCapture:   &RunImageCaptureRecord{Model: model},
	}
}

func findTimerPhase(t *RunTimerRecord, phaseID string) (*RunTimerPhaseRecord, error) {
	if t == nil || len(t.Phases) == 0 {
		return nil, fmt.Errorf("该计时操作不包含多阶段时间线")
	}
	for i := range t.Phases {
		if t.Phases[i].PhaseID == phaseID {
			return &t.Phases[i], nil
		}
	}
	return nil, fmt.Errorf("未找到时间线阶段 %q", phaseID)
}

func syncAggregateTimerFromPhases(run *ScientificRun, op *RunOperationRecord, now time.Time) {
	if op == nil || op.Timer == nil || len(op.Timer.Phases) == 0 {
		return
	}
	t := op.Timer
	anyRunning := false
	anyPaused := false
	allCompleted := true
	totalAccSec := 0
	var totalOvertimeMin float64
	var anyActual bool
	var totalActualSec int
	for i := range t.Phases {
		ph := &t.Phases[i]
		liveSec := coreasterdoc.RecoverLiveElapsedSec(ph.Status, ph.StartedAt, ph.AccumulatedSec, now)
		evalMin := float64(liveSec) / 60.0
		if ph.ActualMin != nil {
			evalMin = *ph.ActualMin
			anyActual = true
			totalActualSec += int(*ph.ActualMin * 60)
		} else {
			totalActualSec += liveSec
		}
		totalAccSec += liveSec
		maxAllowed := ph.WindowMaxMin
		if maxAllowed <= 0 {
			maxAllowed = ph.PlannedMin
		}
		if evalMin > 0 {
			if maxAllowed > 0 && evalMin > maxAllowed {
				ph.OvertimeMin = evalMin - maxAllowed
				ph.WindowStatus = "overtime"
				totalOvertimeMin += ph.OvertimeMin
			} else if ph.WindowMinMin > 0 && evalMin < ph.WindowMinMin {
				ph.OvertimeMin = 0
				ph.WindowStatus = "under_min"
			} else {
				ph.OvertimeMin = 0
				ph.WindowStatus = "within_window"
			}
		}
		switch ph.Status {
		case "running":
			anyRunning = true
			allCompleted = false
		case "paused":
			anyPaused = true
			allCompleted = false
		case "completed":
		default:
			allCompleted = false
		}
	}
	t.AccumulatedSec = totalAccSec
	t.OvertimeSec = int(totalOvertimeMin * 60)
	if anyActual || allCompleted {
		v := totalActualSec
		t.ActualSec = &v
	}
	switch {
	case anyRunning:
		t.Status = "running"
	case anyPaused:
		t.Status = "paused"
	case allCompleted:
		t.Status = "completed"
		op.Status = RunOpCompleted
		op.ActualConfirmation = ActualMeasured
		ct := now
		t.FinishedAt = &ct
		if op.CompletedAt == nil {
			op.CompletedAt = &ct
		}
	default:
		t.Status = "idle"
	}
	if totalOvertimeMin > 0 {
		setActualInput(op, "overtimeMin", totalOvertimeMin)
	}
	_ = run
}

// StartRunTimerPhase starts or resumes one SC-21 phase on a running ScientificRun.
func StartRunTimerPhase(run *ScientificRun, opID, phaseID string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可启动阶段计时", run.Status)
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	ph, err := findTimerPhase(op.Timer, phaseID)
	if err != nil {
		return err
	}
	if ph.Status == "completed" {
		return fmt.Errorf("阶段 %q 已完成", ph.Label)
	}
	now = normalizeRunNow(now)
	if ph.Status != "running" {
		ph.Status = "running"
		ph.StartedAt = now.UTC().Format(time.RFC3339)
	}
	syncAggregateTimerFromPhases(run, op, now)
	run.UpdatedAt = now
	return nil
}

// PauseRunTimerPhase pauses a running SC-21 phase, accumulating exact elapsed seconds.
func PauseRunTimerPhase(run *ScientificRun, opID, phaseID string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可暂停阶段计时", run.Status)
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	ph, err := findTimerPhase(op.Timer, phaseID)
	if err != nil {
		return err
	}
	now = normalizeRunNow(now)
	ph.AccumulatedSec = coreasterdoc.RecoverLiveElapsedSec(ph.Status, ph.StartedAt, ph.AccumulatedSec, now)
	ph.StartedAt = ""
	ph.Status = "paused"
	syncAggregateTimerFromPhases(run, op, now)
	run.UpdatedAt = now
	return nil
}

// CompleteRunTimerPhase completes an SC-21 phase using live recovered elapsed seconds or explicit manualActualMin.
func CompleteRunTimerPhase(run *ScientificRun, opID, phaseID string, manualActualMin *float64, note string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可完成阶段计时", run.Status)
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	ph, err := findTimerPhase(op.Timer, phaseID)
	if err != nil {
		return err
	}
	now = normalizeRunNow(now)
	liveSec := coreasterdoc.RecoverLiveElapsedSec(ph.Status, ph.StartedAt, ph.AccumulatedSec, now)
	ph.AccumulatedSec = liveSec
	ph.StartedAt = ""
	ph.CompletedAt = now.UTC().Format(time.RFC3339)
	ph.Status = "completed"
	var act float64
	if manualActualMin != nil {
		if *manualActualMin < 0 {
			return fmt.Errorf("实测时长不能为负")
		}
		act = *manualActualMin
	} else {
		act = float64(liveSec) / 60.0
		if act <= 0 {
			act = ph.PlannedMin
		}
	}
	ph.ActualMin = &act
	if strings.TrimSpace(note) != "" {
		ph.Note = strings.TrimSpace(note)
	}
	syncAggregateTimerFromPhases(run, op, now)
	if ph.WindowStatus == "overtime" {
		recordRunDeviation(run, op.OperationID, "timer_overtime",
			fmt.Sprintf("阶段 %s 超出允许时间窗（实测 %.1f min，超时 +%.1f min）", ph.Label, act, ph.OvertimeMin), now)
	}
	op.ActualConfirmation = ActualMeasured
	run.UpdatedAt = now
	return nil
}

// RecordRunTimerPhaseActual records a manual actual duration for an SC-21 phase directly.
func RecordRunTimerPhaseActual(run *ScientificRun, opID, phaseID string, actualMin float64, note string, now time.Time) error {
	return CompleteRunTimerPhase(run, opID, phaseID, &actualMin, note, now)
}

// RecoverRunTimerState recomputes live elapsed duration from persisted timestamps (e.g., after crash/reopen
// or overnight 12h+ incubation) and raises an overtime alert if any running/completed phase exceeded its window.
func RecoverRunTimerState(run *ScientificRun, opID string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	if op.Timer == nil {
		return fmt.Errorf("操作 %q 无计时器状态", opID)
	}
	now = normalizeRunNow(now)
	prevOvertimeSec := op.Timer.OvertimeSec
	syncAggregateTimerFromPhases(run, op, now)
	if len(op.Timer.Phases) == 0 && op.Timer.StartedAt != nil && op.Timer.Status == "running" {
		live := coreasterdoc.RecoverLiveElapsedSec("running", op.Timer.StartedAt.UTC().Format(time.RFC3339), op.Timer.AccumulatedSec, now)
		op.Timer.AccumulatedSec = live
		maxS := op.Timer.WindowMaxSec
		if maxS <= 0 {
			maxS = op.Timer.PlannedSec
		}
		if maxS > 0 && live > maxS {
			op.Timer.OvertimeSec = live - maxS
		}
	}
	if op.Timer.OvertimeSec > prevOvertimeSec && op.Timer.OvertimeSec > 0 {
		recordRunDeviation(run, op.OperationID, "timer_overtime",
			fmt.Sprintf("计时恢复检测到超时：累计超出 %.1f 分钟", float64(op.Timer.OvertimeSec)/60.0), now)
	}
	run.UpdatedAt = now
	return nil
}

// CaptureRunImageSlot acquires or imports one image into an SC-32 Run slot.
// Payloads > 2 MiB MUST be persisted via ExternalAttachmentStore (never inline in Run JSON).
// Confirmed captured slots cannot be silently overwritten without AmendRunImageSlot.
func CaptureRunImageSlot(
	run *ScientificRun,
	opID, slotID, filename string,
	payload []byte,
	store ExternalAttachmentStore,
	widthPx, heightPx int,
	umPerPixel, scaleBarUm, exposureMs float64,
	objective string,
	confirm bool,
	now time.Time,
) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可采集图像", run.Status)
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	if op.ImageCapture == nil {
		return fmt.Errorf("操作 %q 不是多条件图像采集操作", opID)
	}
	if len(payload) == 0 {
		return fmt.Errorf("图像内容为空")
	}
	if len(payload) > ExternalAttachmentThresholdBytes && store == nil {
		return fmt.Errorf("图像大小 %d 字节超过 2 MiB，必须配置 ExternalAttachmentStore 落盘，禁止内联写入 Run JSON", len(payload))
	}
	now = normalizeRunNow(now)
	slotIdx := -1
	for i := range op.ImageCapture.Model.Slots {
		if op.ImageCapture.Model.Slots[i].SlotID == slotID {
			slotIdx = i
			break
		}
	}
	if slotIdx < 0 {
		return fmt.Errorf("未找到图像槽位 %q", slotID)
	}
	sl := &op.ImageCapture.Model.Slots[slotIdx]
	if sl.Confirmed && sl.Status == "captured" {
		return fmt.Errorf("图像槽位 %q 已确认归档（SHA-256: %s），禁止静默覆盖；请使用更正记录 (AmendRunImageSlot)", slotID, sl.SHA256)
	}

	var ref ExternalAttachmentRef
	if store != nil {
		fname := firstNonEmpty(filename, slotID+".png")
		mimeType := "image/png"
		switch strings.ToLower(filepath.Ext(fname)) {
		case ".jpg", ".jpeg":
			mimeType = "image/jpeg"
		case ".tif", ".tiff":
			mimeType = "image/tiff"
		case ".webp":
			mimeType = "image/webp"
		case ".bmp":
			mimeType = "image/bmp"
		}
		ref, err = store.StoreExternalAttachment(payload, fname, mimeType)
		if err != nil {
			return err
		}
	} else {
		sumHex := SourceSHA256Hex(string(payload))
		ref = ExternalAttachmentRef{
			AssetPath: "./assets/" + firstNonEmpty(filename, slotID+".png"),
			SHA256:    sumHex,
			OrigName:  filename,
			SizeBytes: int64(len(payload)),
		}
	}

	sl.OrigName = firstNonEmpty(ref.OrigName, filename)
	sl.AssetPath = ref.AssetPath
	sl.SHA256 = ref.SHA256
	sl.SizeBytes = ref.SizeBytes
	if widthPx > 0 {
		sl.WidthPx = widthPx
	}
	if heightPx > 0 {
		sl.HeightPx = heightPx
	}
	if umPerPixel > 0 {
		sl.UmPerPixel = umPerPixel
	}
	if scaleBarUm > 0 {
		sl.ScaleBarUm = scaleBarUm
	}
	if exposureMs > 0 {
		sl.ExposureMs = exposureMs
	}
	if strings.TrimSpace(objective) != "" {
		sl.Objective = strings.TrimSpace(objective)
	}
	sl.Status = "captured"
	sl.MissingReason = ""
	sl.Confirmed = confirm

	if ref.SizeBytes > ExternalAttachmentThresholdBytes {
		op.ImageCapture.RawSourceAssetPath = ref.AssetPath
		op.ImageCapture.RawSourceSizeBytes = ref.SizeBytes
	}
	op.ActualConfirmation = ActualMeasured
	setActualInput(op, "capturedSlots", countCapturedImageSlots(op.ImageCapture.Model))
	run.UpdatedAt = now
	return nil
}

// AmendRunImageSlot replaces a confirmed SC-32 image slot with an explicit audit trail and deviation entry.
func AmendRunImageSlot(
	run *ScientificRun,
	opID, slotID, filename string,
	payload []byte,
	store ExternalAttachmentStore,
	widthPx, heightPx int,
	umPerPixel, scaleBarUm, exposureMs float64,
	objective, reason string,
	now time.Time,
) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return fmt.Errorf("更正已确认图像必须填写原因")
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	if op.ImageCapture == nil {
		return fmt.Errorf("操作 %q 不是图像采集操作", opID)
	}
	var beforeSHA, beforePath string
	var idxFound = -1
	for i := range op.ImageCapture.Model.Slots {
		if op.ImageCapture.Model.Slots[i].SlotID == slotID {
			idxFound = i
			beforeSHA = op.ImageCapture.Model.Slots[i].SHA256
			beforePath = op.ImageCapture.Model.Slots[i].AssetPath
			op.ImageCapture.Model.Slots[i].Confirmed = false
			break
		}
	}
	if idxFound < 0 {
		return fmt.Errorf("未找到图像槽位 %q", slotID)
	}
	if err := CaptureRunImageSlot(run, opID, slotID, filename, payload, store, widthPx, heightPx, umPerPixel, scaleBarUm, exposureMs, objective, true, now); err != nil {
		return err
	}
	now = normalizeRunNow(now)
	afterSl := op.ImageCapture.Model.Slots[idxFound]
	op.Amendments = append(op.Amendments, RunAmendmentRecord{
		ID:            fmt.Sprintf("%s-amend-%d", op.OperationID, len(op.Amendments)+1),
		Field:         "image_slot:" + slotID,
		Reason:        reason,
		BeforeSummary: fmt.Sprintf("slot=%s sha=%s", slotID, beforeSHA),
		AfterSummary:  fmt.Sprintf("slot=%s sha=%s", slotID, afterSl.SHA256),
		BeforeData:    map[string]any{"assetPath": beforePath, "sha256": beforeSHA},
		AfterData:     map[string]any{"assetPath": afterSl.AssetPath, "sha256": afterSl.SHA256},
		AmendedAt:     now,
	})
	recordRunDeviation(run, op.OperationID, "amendment", fmt.Sprintf("更正图像槽 %s（%s）：%s -> %s", slotID, reason, beforeSHA, afterSl.SHA256), now)
	run.Revision++
	run.UpdatedAt = now
	return nil
}

// AddRunImageROI appends a non-destructive normalized ROI overlay without touching raw image bytes or SHA-256.
func AddRunImageROI(run *ScientificRun, opID, slotID, roiLabel string, x, y, w, h float64, colorKey string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可添加 ROI 标注", run.Status)
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	if op.ImageCapture == nil {
		return fmt.Errorf("操作 %q 不是图像采集操作", opID)
	}
	now = normalizeRunNow(now)
	for i := range op.ImageCapture.Model.Slots {
		if op.ImageCapture.Model.Slots[i].SlotID == slotID {
			if op.ImageCapture.Model.Slots[i].Status != "captured" {
				return fmt.Errorf("图像槽 %q 尚未采集原图，无法添加 ROI", slotID)
			}
			n := len(op.ImageCapture.Model.Slots[i].ROIs) + 1
			op.ImageCapture.Model.Slots[i].ROIs = append(op.ImageCapture.Model.Slots[i].ROIs, coreasterdoc.ImageROIBox{
				ID:       fmt.Sprintf("roi-%d", n),
				Label:    firstNonEmpty(strings.TrimSpace(roiLabel), fmt.Sprintf("ROI-%d", n)),
				X:        x,
				Y:        y,
				W:        w,
				H:        h,
				ColorKey: firstNonEmpty(colorKey, "accent"),
			})
			run.UpdatedAt = now
			return nil
		}
	}
	return fmt.Errorf("未找到图像槽位 %q", slotID)
}

// MarkRunImageSlotStatus explicitly records FOV missing or abnormal status on an unconfirmed slot.
func MarkRunImageSlotStatus(run *ScientificRun, opID, slotID, status, reason string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可标记图像槽异常", run.Status)
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	if op.ImageCapture == nil {
		return fmt.Errorf("操作 %q 不是图像采集操作", opID)
	}
	now = normalizeRunNow(now)
	for i := range op.ImageCapture.Model.Slots {
		if op.ImageCapture.Model.Slots[i].SlotID == slotID {
			sl := &op.ImageCapture.Model.Slots[i]
			if sl.Confirmed && sl.Status == "captured" {
				return fmt.Errorf("图像槽位 %q 已确认归档，禁止静默覆盖原图状态", slotID)
			}
			if status != "abnormal" {
				status = "missing"
			}
			sl.Status = status
			sl.MissingReason = firstNonEmpty(strings.TrimSpace(reason), "视野缺失/对焦异常")
			recordRunDeviation(run, op.OperationID, "image_"+status, fmt.Sprintf("图像槽 %s 标记为 %s：%s", slotID, status, sl.MissingReason), now)
			run.UpdatedAt = now
			return nil
		}
	}
	return fmt.Errorf("未找到图像槽位 %q", slotID)
}

// ConfirmRunSampleIdentity locks one sample row's identity inside Run so it cannot be silently overwritten.
func ConfirmRunSampleIdentity(run *ScientificRun, opID, sampleID string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	if op.SampleIdentities == nil {
		op.SampleIdentities = map[string]RunSampleIdentityRecord{}
	}
	rec, ok := op.SampleIdentities[sampleID]
	if !ok {
		return fmt.Errorf("未找到样本 %q", sampleID)
	}
	now = normalizeRunNow(now)
	ts := now
	rec.Confirmed = true
	rec.ConfirmedAt = &ts
	op.SampleIdentities[sampleID] = rec
	run.UpdatedAt = now
	return nil
}

// UpdateRunSampleIdentity updates an unconfirmed sample identity, refusing silent overwrite if Confirmed is true.
func UpdateRunSampleIdentity(run *ScientificRun, opID, sampleID, newGroup, newRole string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	rec, ok := op.SampleIdentities[sampleID]
	if !ok {
		return fmt.Errorf("未找到样本 %q", sampleID)
	}
	if rec.Confirmed {
		return fmt.Errorf("样本 %q 身份已确认锁定，禁止静默修改；请使用 AmendRunSampleIdentity 记录更正原因", sampleID)
	}
	if strings.TrimSpace(newGroup) != "" {
		rec.Group = strings.TrimSpace(newGroup)
	}
	if strings.TrimSpace(newRole) != "" {
		rec.Role = strings.TrimSpace(newRole)
	}
	op.SampleIdentities[sampleID] = rec
	run.UpdatedAt = normalizeRunNow(now)
	return nil
}

// AmendRunSampleIdentity explicitly amends a confirmed sample identity with a mandatory audit trail.
func AmendRunSampleIdentity(run *ScientificRun, opID, sampleID, newGroup, newRole, reason string, now time.Time) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return fmt.Errorf("更正已确认样本身份必须填写原因")
	}
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	rec, ok := op.SampleIdentities[sampleID]
	if !ok {
		return fmt.Errorf("未找到样本 %q", sampleID)
	}
	now = normalizeRunNow(now)
	beforeGroup, beforeRole := rec.Group, rec.Role
	if strings.TrimSpace(newGroup) != "" {
		rec.Group = strings.TrimSpace(newGroup)
	}
	if strings.TrimSpace(newRole) != "" {
		rec.Role = strings.TrimSpace(newRole)
	}
	op.SampleIdentities[sampleID] = rec
	op.Amendments = append(op.Amendments, RunAmendmentRecord{
		ID:            fmt.Sprintf("%s-amend-%d", op.OperationID, len(op.Amendments)+1),
		Field:         "sample_identity:" + sampleID,
		Reason:        reason,
		BeforeSummary: fmt.Sprintf("%s (%s / %s)", sampleID, beforeGroup, beforeRole),
		AfterSummary:  fmt.Sprintf("%s (%s / %s)", sampleID, rec.Group, rec.Role),
		AmendedAt:     now,
	})
	recordRunDeviation(run, op.OperationID, "amendment", fmt.Sprintf("更正样本 %s 身份（%s）：%s/%s -> %s/%s", sampleID, reason, beforeGroup, beforeRole, rec.Group, rec.Role), now)
	run.Revision++
	run.UpdatedAt = now
	return nil
}

func pauseRunWave3TimerPhases(run *ScientificRun, now time.Time) {
	if run == nil {
		return
	}
	now = normalizeRunNow(now)
	for i := range run.Operations {
		op := &run.Operations[i]
		if op.Timer == nil || len(op.Timer.Phases) == 0 {
			continue
		}
		changed := false
		for j := range op.Timer.Phases {
			ph := &op.Timer.Phases[j]
			if ph.Status != "running" {
				continue
			}
			// Physical biochemical incubation ("wait") continues on physical wall-clock
			// even when the software Run is paused; only hands-on phases pause with the Run.
			if strings.EqualFold(strings.TrimSpace(ph.ActionKind), "wait") {
				continue
			}
			ph.AccumulatedSec = coreasterdoc.RecoverLiveElapsedSec(ph.Status, ph.StartedAt, ph.AccumulatedSec, now)
			ph.StartedAt = ""
			ph.Status = "paused"
			ph.PausedByRun = true
			changed = true
		}
		if changed {
			syncAggregateTimerFromPhases(run, op, now)
		}
	}
}

func resumeRunWave3TimerPhases(run *ScientificRun, now time.Time) {
	if run == nil {
		return
	}
	now = normalizeRunNow(now)
	for i := range run.Operations {
		op := &run.Operations[i]
		if op.Timer == nil || len(op.Timer.Phases) == 0 {
			continue
		}
		for j := range op.Timer.Phases {
			ph := &op.Timer.Phases[j]
			if ph.PausedByRun && ph.Status == "paused" {
				ph.Status = "running"
				ph.StartedAt = now.UTC().Format(time.RFC3339)
				ph.PausedByRun = false
			}
		}
		syncAggregateTimerFromPhases(run, op, now)
	}
}

func countCapturedImageSlots(m coreasterdoc.ImageCompareModel) int {
	n := 0
	for _, sl := range m.Slots {
		if sl.Status == "captured" {
			n++
		}
	}
	return n
}
