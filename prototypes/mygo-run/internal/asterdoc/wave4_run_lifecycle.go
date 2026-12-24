package asterdoc

import (
	"fmt"
	"strings"
	"time"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/scimath"
)

// RunGelLanesRecord holds frozen SC-05 electrophoresis lanes & per-lane Run loading confirmations.
type RunGelLanesRecord struct {
	Model          coreasterdoc.GelLanesModel `json:"model"`
	ConfirmedLanes map[int]bool               `json:"confirmedLanes,omitempty"`
	ActualVolUL    map[int]float64            `json:"actualVolUL,omitempty"`
	Note           string                     `json:"note,omitempty"`
}

// RunWBMembraneRecord holds frozen SC-30 Western Blot membrane cutting plan + per-strip ECL blobs.
type RunWBMembraneRecord struct {
	Model              coreasterdoc.WBMembraneModel `json:"model"`
	RawSourceAssetPath string                       `json:"rawSourceAssetPath,omitempty"`
	RawSourceSizeBytes int64                        `json:"rawSourceSizeBytes,omitempty"`
}

// RunThermocyclerRecord holds frozen SC-23 thermal cycler profile + runtime confirmation.
type RunThermocyclerRecord struct {
	Model          coreasterdoc.ThermocyclerModel `json:"model"`
	Eval           coreasterdoc.ThermocyclerEval  `json:"eval"`
	ActualLidTempC *float64                       `json:"actualLidTempC,omitempty"`
	ActualSec      *int                           `json:"actualSec,omitempty"`
	ConfirmedAt    *time.Time                     `json:"confirmedAt,omitempty"`
	Note           string                         `json:"note,omitempty"`
}

// RunMasterMixStepCheck records ordered reagent addition checkoff matching StepOrder.
type RunMasterMixStepCheck struct {
	ID                   string  `json:"id"`
	Name                 string  `json:"name"`
	StepOrder            int     `json:"stepOrder"`
	PlannedUL            float64 `json:"plannedUL"`
	PerRxnUL             float64 `json:"perRxnUL"`
	ExcludeFromMasterMix bool    `json:"excludeFromMasterMix,omitempty"`
	Checked              bool    `json:"checked"`
	ActualUL             *float64 `json:"actualUL,omitempty"`
	CheckedAt            *time.Time `json:"checkedAt,omitempty"`
}

// RunMasterMixRecord holds frozen SC-12 Master Mix calculation & ordered checkoff list.
type RunMasterMixRecord struct {
	Model coreasterdoc.MasterMixBlockModel `json:"model"`
	Plan  scimath.MasterMixPlan            `json:"plan"`
	Steps []RunMasterMixStepCheck          `json:"steps,omitempty"`
}

// validateWave4RunPreflight enforces blocking scientific safety guards before freezing Design -> Run:
// - SC-05: comb well volume overflow, physical mm axis, or kDa/bp unit mismatch
// - SC-30: <5 kDa cut-band collision or non-kDa axis unit
// - SC-23: heated lid temperature <= max block temperature (+2°C margin)
// - SC-12: non-balance reagent sum exceeding ReactionVolUL
func validateWave4RunPreflight(doc *Document) error {
	if doc == nil {
		return nil
	}
	flat, _ := flattenModules(doc.Modules)
	coreDoc := localDocToCorePlates(doc)
	for _, m := range flat {
		switch m.Kind {
		case "plate":
			if m.Plate != nil && coreasterdoc.IsGelLanesPlate(localPlateToCorePlate(m.Plate)) {
				if gel, ok := coreasterdoc.ParseGelLanesFromPlate(localPlateToCorePlate(m.Plate)); ok {
					if blk, blocked := coreasterdoc.HasBlockingGelLanesIssue(coreasterdoc.ValidateGelLanes(gel)); blocked {
						return fmt.Errorf("电泳凝胶 %q 校验未通过：%s", firstNonEmpty(m.Plate.Title, m.ID), blk.Message)
					}
				}
			}
		case "attachment":
			if coreasterdoc.IsWBMembraneAttachment(m.Data) {
				if wb, ok := coreasterdoc.ParseWBMembraneFromAttachment(m.Data); ok {
					if blk, blocked := coreasterdoc.HasBlockingWBMembraneIssue(coreasterdoc.ValidateWBMembrane(wb)); blocked {
						return fmt.Errorf("WB 裁膜 %q 校验未通过：%s", firstNonEmpty(textValue(m.Data, "title"), m.ID), blk.Message)
					}
				}
			}
		case "timer":
			if coreasterdoc.IsThermocyclerTimer(m.Data) {
				if tc, ok := coreasterdoc.ParseThermocyclerFromTimer(m.Data); ok {
					if blk, blocked := coreasterdoc.HasBlockingThermocyclerIssue(coreasterdoc.EvaluateThermocycler(tc)); blocked {
						return fmt.Errorf("热循环程序 %q 校验未通过：%s", firstNonEmpty(textValue(m.Data, "title"), m.ID), blk.Message)
					}
				}
			}
		case "calculator":
			if coreasterdoc.IsWave4MasterMixCalculator(m.Data) {
				if mm, ok := coreasterdoc.ParseMasterMixFromCalculator(coreDoc, m.Data); ok {
					plan, _ := coreasterdoc.EvalMasterMixBlock(coreDoc, mm)
					if plan.BlockingErr != "" {
						return fmt.Errorf("Master Mix %q 校验未通过：%s", firstNonEmpty(textValue(m.Data, "title"), m.ID), plan.BlockingErr)
					}
				}
			}
		}
	}
	return nil
}

func buildWave4GelLanesOp(m Module) RunOperationRecord {
	gel, _ := coreasterdoc.ParseGelLanesFromPlate(localPlateToCorePlate(m.Plate))
	return RunOperationRecord{
		OperationID:    m.ID,
		ModuleID:       m.ID,
		Title:          firstNonEmpty(gel.Title, m.Plate.Title, "电泳凝胶泳道"),
		Kind:           "gel_lanes",
		ContainerID:    m.ID,
		ContainerTitle: firstNonEmpty(gel.Title, m.Plate.Title),
		Status:         RunOpPending,
		GelLanes: &RunGelLanesRecord{
			Model:          gel,
			ConfirmedLanes: map[int]bool{},
			ActualVolUL:    map[int]float64{},
		},
	}
}

func buildWave4WBMembraneOp(m Module, platesByID map[string]*Plate) RunOperationRecord {
	wb, _ := coreasterdoc.ParseWBMembraneFromAttachment(m.Data)
	containerID := textValue(m.Data, "container_ref")
	containerTitle := ""
	if p, ok := platesByID[containerID]; ok && p != nil {
		containerTitle = p.Title
	}
	return RunOperationRecord{
		OperationID:    firstNonEmpty(textValue(m.Data, "operation_id"), m.ID),
		ModuleID:       m.ID,
		Title:          firstNonEmpty(wb.Title, "Western Blot 裁膜与条带校准"),
		Kind:           "wb_membrane_cut",
		ContainerID:    containerID,
		ContainerTitle: containerTitle,
		Status:         RunOpPending,
		WBMembrane: &RunWBMembraneRecord{
			Model: wb,
		},
	}
}

func buildWave4ThermocyclerOp(m Module) RunOperationRecord {
	tc, _ := coreasterdoc.ParseThermocyclerFromTimer(m.Data)
	eval := coreasterdoc.EvaluateThermocycler(tc)
	plannedSec := int(eval.TotalSec)
	return RunOperationRecord{
		OperationID: firstNonEmpty(textValue(m.Data, "operation_id"), m.ID),
		ModuleID:    m.ID,
		Title:       firstNonEmpty(tc.Title, "PCR / qPCR 热循环程序"),
		Kind:        "thermocycler",
		Status:      RunOpPending,
		Timer: &RunTimerRecord{
			PlannedSec: plannedSec,
			Status:     "idle",
		},
		Thermocycler: &RunThermocyclerRecord{
			Model: tc,
			Eval:  eval,
		},
	}
}

func buildWave4MasterMixOp(doc *Document, m Module, platesByID map[string]*Plate) RunOperationRecord {
	coreDoc := localDocToCorePlates(doc)
	mm, _ := coreasterdoc.ParseMasterMixFromCalculator(coreDoc, m.Data)
	plan, resolvedWells := coreasterdoc.EvalMasterMixBlock(coreDoc, mm)
	steps := make([]RunMasterMixStepCheck, 0, len(plan.Rows))
	for _, r := range plan.Rows {
		steps = append(steps, RunMasterMixStepCheck{
			ID:                   r.ID,
			Name:                 r.Name,
			StepOrder:            r.StepOrder,
			PlannedUL:            r.TotalUL,
			PerRxnUL:             r.PerRxnUL,
			ExcludeFromMasterMix: r.ExcludeFromMasterMix,
		})
	}
	containerID := mm.TargetRef.ContainerID
	containerTitle := ""
	if p, ok := platesByID[containerID]; ok && p != nil {
		containerTitle = p.Title
	}
	return RunOperationRecord{
		OperationID:     firstNonEmpty(textValue(m.Data, "operation_id"), m.ID),
		ModuleID:        m.ID,
		Title:           firstNonEmpty(mm.Title, "Master Mix 配制清单"),
		Kind:            "group_mastermix",
		ContainerID:     containerID,
		ContainerTitle:  containerTitle,
		Scope:           mm.TargetRef.Scope,
		GroupIDs:        append([]string(nil), mm.TargetRef.GroupIDs...),
		ExplicitWells:   append([]string(nil), mm.TargetRef.ExplicitWells...),
		SourceMode:      mm.SourceMode,
		ResolvedWells:   resolvedWells,
		PlannedVolumeUL: plan.MasterMixTotalUL,
		Status:          RunOpPending,
		MasterMix: &RunMasterMixRecord{
			Model: mm,
			Plan:  plan,
			Steps: steps,
		},
	}
}

// ConfirmRunGelLane records actual loaded volume for one lane on SC-05 during Run execution.
func ConfirmRunGelLane(run *ScientificRun, opID string, laneNo int, actualVolUL float64, note string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可记录上样", run.Status)
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	if op.GelLanes == nil {
		return fmt.Errorf("操作 %q 不是电泳凝胶泳道操作", opID)
	}
	now = normalizeRunNow(now)
	if op.GelLanes.ConfirmedLanes == nil {
		op.GelLanes.ConfirmedLanes = map[int]bool{}
	}
	if op.GelLanes.ActualVolUL == nil {
		op.GelLanes.ActualVolUL = map[int]float64{}
	}
	op.GelLanes.ConfirmedLanes[laneNo] = true
	op.GelLanes.ActualVolUL[laneNo] = actualVolUL
	if strings.TrimSpace(note) != "" {
		op.GelLanes.Note = strings.TrimSpace(note)
	}
	setActualInput(op, fmt.Sprintf("lane_%d_ul", laneNo), actualVolUL)
	op.ActualConfirmation = ActualMeasured
	run.UpdatedAt = now
	return nil
}

// AttachRunWBStripECLImage stores a per-strip ECL blot image (routing >2 MiB files via ExternalAttachmentStore
// by SHA-256 without base64 bloat in Run JSON).
func AttachRunWBStripECLImage(
	run *ScientificRun,
	opID, stripID, filename string,
	payload []byte,
	store ExternalAttachmentStore,
	widthPx, heightPx int,
	exposureMs float64,
	now time.Time,
) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可采集条带 ECL 图像", run.Status)
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	if op.WBMembrane == nil {
		return fmt.Errorf("操作 %q 不是 WB 裁膜操作", opID)
	}
	if len(payload) == 0 {
		return fmt.Errorf("ECL 图像内容为空")
	}
	if len(payload) > ExternalAttachmentThresholdBytes && store == nil {
		return fmt.Errorf("ECL 图像 %d 字节超过 2 MiB，必须通过 ExternalAttachmentStore 外置落盘", len(payload))
	}
	now = normalizeRunNow(now)
	stripIdx := -1
	for i := range op.WBMembrane.Model.Strips {
		if op.WBMembrane.Model.Strips[i].StripID == stripID {
			stripIdx = i
			break
		}
	}
	if stripIdx < 0 {
		return fmt.Errorf("未找到膜条带 %q", stripID)
	}
	st := &op.WBMembrane.Model.Strips[stripIdx]
	if st.ECLSlot.Confirmed && st.ECLSlot.Status == "captured" {
		return fmt.Errorf("条带 %q ECL 原图已锁定（SHA-256: %s），禁止静默覆盖", stripID, st.ECLSlot.SHA256)
	}
	var ref ExternalAttachmentRef
	if store != nil {
		ref, err = store.StoreExternalAttachment(payload, firstNonEmpty(filename, stripID+".png"), "image/png")
		if err != nil {
			return err
		}
	} else {
		ref = ExternalAttachmentRef{
			AssetPath: "./assets/" + firstNonEmpty(filename, stripID+".png"),
			SHA256:    SourceSHA256Hex(string(payload)),
			OrigName:  filename,
			SizeBytes: int64(len(payload)),
		}
	}
	st.ECLSlot.OrigName = firstNonEmpty(ref.OrigName, filename)
	st.ECLSlot.AssetPath = ref.AssetPath
	st.ECLSlot.SHA256 = ref.SHA256
	st.ECLSlot.SizeBytes = ref.SizeBytes
	st.ECLSlot.WidthPx = widthPx
	st.ECLSlot.HeightPx = heightPx
	st.ECLSlot.ExposureMs = exposureMs
	st.ECLSlot.Status = "captured"
	st.ECLSlot.Confirmed = true
	if ref.SizeBytes > ExternalAttachmentThresholdBytes {
		op.WBMembrane.RawSourceAssetPath = ref.AssetPath
		op.WBMembrane.RawSourceSizeBytes = ref.SizeBytes
	}
	op.ActualConfirmation = ActualMeasured
	setActualInput(op, stripID+"_sha256", ref.SHA256)
	run.UpdatedAt = now
	return nil
}

// AddRunWBStripROI appends a non-destructive ROI annotation on one strip's ECL blot without altering raw image bytes or SHA-256.
func AddRunWBStripROI(run *ScientificRun, opID, stripID string, roi coreasterdoc.ImageROIBox, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	if op.WBMembrane == nil {
		return fmt.Errorf("操作 %q 不是 WB 裁膜操作", opID)
	}
	for i := range op.WBMembrane.Model.Strips {
		if op.WBMembrane.Model.Strips[i].StripID == stripID {
			if roi.ID == "" {
				roi.ID = fmt.Sprintf("roi-%d", len(op.WBMembrane.Model.Strips[i].ECLSlot.ROIs)+1)
			}
			op.WBMembrane.Model.Strips[i].ECLSlot.ROIs = append(op.WBMembrane.Model.Strips[i].ECLSlot.ROIs, roi)
			run.UpdatedAt = normalizeRunNow(now)
			return nil
		}
	}
	return fmt.Errorf("未找到膜条带 %q", stripID)
}

// ConfirmRunThermocyclerActual confirms actual thermal cycler duration & measured lid temperature on the unified Run timer.
func ConfirmRunThermocyclerActual(run *ScientificRun, opID string, actualSec int, actualLidTempC float64, note string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可记录热循环实测", run.Status)
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	if op.Thermocycler == nil {
		return fmt.Errorf("操作 %q 不是热循环程序操作", opID)
	}
	if actualSec <= 0 {
		return fmt.Errorf("实测总时长必须大于 0 秒")
	}
	now = normalizeRunNow(now)
	op.Thermocycler.ActualSec = &actualSec
	op.Thermocycler.ActualLidTempC = &actualLidTempC
	op.Thermocycler.ConfirmedAt = &now
	op.Thermocycler.Note = strings.TrimSpace(note)
	if op.Timer != nil {
		op.Timer.ActualSec = &actualSec
		op.Timer.AccumulatedSec = actualSec
		op.Timer.Status = "completed"
		op.Timer.FinishedAt = &now
	}
	op.ActualNote = strings.TrimSpace(note)
	op.ActualConfirmation = ActualMeasured
	setActualInput(op, "actualSec", actualSec)
	setActualInput(op, "actualLidTempC", actualLidTempC)
	run.UpdatedAt = now
	return nil
}

// CheckOffRunMasterMixStep checks off one ordered reagent addition step (strictly preserving StepOrder).
func CheckOffRunMasterMixStep(run *ScientificRun, opID, compID string, actualUL *float64, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可勾选配液步序", run.Status)
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	if op.MasterMix == nil {
		return fmt.Errorf("操作 %q 不是 Master Mix 配液操作", opID)
	}
	now = normalizeRunNow(now)
	for i := range op.MasterMix.Steps {
		if op.MasterMix.Steps[i].ID == compID {
			op.MasterMix.Steps[i].Checked = !op.MasterMix.Steps[i].Checked
			op.MasterMix.Steps[i].CheckedAt = &now
			if actualUL != nil {
				v := *actualUL
				op.MasterMix.Steps[i].ActualUL = &v
			}
			op.ActualConfirmation = ActualMeasured
			run.UpdatedAt = now
			return nil
		}
	}
	return fmt.Errorf("未找到组分步骤 %q", compID)
}

// StripDuplicateStepNumbering removes one or more redundant leading numeric or step-label
// prefixes (e.g. "1. 细胞换液", "1 1. 细胞换液", "01、细胞换液", "Step 1: ...", "第 1 步 ...")
// until stable, so pairing a step index badge with a title never produces "1 1. ...".
func StripDuplicateStepNumbering(t string) string {
	cur := strings.TrimSpace(t)
	for pass := 0; pass < 4; pass++ {
		next := stripSingleLeadingStepNum(cur)
		if next == cur || next == "" {
			break
		}
		cur = next
	}
	return cur
}

func stripSingleLeadingStepNum(t string) string {
	orig := strings.TrimSpace(t)
	s := orig
	// Strip optional English "Step " / "STEP " prefix (case-insensitive)
	if len(s) >= 4 && strings.EqualFold(s[:4], "step") {
		after := s[4:]
		if after != "" && (after[0] == ' ' || after[0] == '\t' || after[0] == '-' || (after[0] >= '0' && after[0] <= '9')) {
			s = strings.TrimLeft(after, " \t-:")
		}
	}
	// Strip optional Chinese "第 1 步" / "第1步" prefix
	if strings.HasPrefix(s, "第") {
		rest := strings.TrimLeft(s[len("第"):], " \t")
		j := 0
		for j < len(rest) && rest[j] >= '0' && rest[j] <= '9' {
			j++
		}
		if j > 0 {
			after := strings.TrimLeft(rest[j:], " \t")
			if strings.HasPrefix(after, "步") {
				after = strings.TrimLeft(after[len("步"):], ".、:：)） \t-")
				if after != "" {
					return after
				}
			}
		}
	}
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 {
		return orig
	}
	rest := s[i:]
	// Support dotted sub-numbers like "1.2. " or "01. "
	for len(rest) >= 2 && rest[0] == '.' && rest[1] >= '0' && rest[1] <= '9' {
		k := 1
		for k < len(rest) && rest[k] >= '0' && rest[k] <= '9' {
			k++
		}
		rest = rest[k:]
	}
	for _, pfx := range []string{".", "、", ")", "）", ":", "：", "-", " ", "\t"} {
		if strings.HasPrefix(rest, pfx) {
			rest = strings.TrimLeft(rest, ".、)）:：- \t")
			if rest != "" {
				return rest
			}
			return orig
		}
	}
	if s != orig && rest != "" {
		return rest
	}
	return orig
}

// FormatStepHeaderDisplay formats a step index and title without duplicating numeric prefixes.
func FormatStepHeaderDisplay(num, title string) string {
	n := strings.TrimRight(strings.TrimSpace(num), ".、:： \t")
	t := strings.TrimSpace(title)
	if n == "" {
		return StripDuplicateStepNumbering(t)
	}
	if t == "" {
		return n + "."
	}
	return n + ". " + StripDuplicateStepNumbering(t)
}

// ExtractStepBodyProse extracts the plain-text markdown prose written directly beneath a
// heading step (`#@ ...`) in frozenSource so Run mode always displays the author's step
// instructions alongside the step title, skipping code fences, frontmatter, and duplicate lines.
func ExtractStepBodyProse(frozenSource, stepID, stepNumber string, excludeLines ...string) string {
	src := strings.ReplaceAll(frozenSource, "\r\n", "\n")
	if strings.TrimSpace(src) == "" {
		return ""
	}
	doc, err := Parse(src)
	if err != nil || doc == nil {
		return ""
	}
	st := CachedParseStepTree(src, doc, -1)
	if st == nil || len(st.Flat) == 0 {
		return ""
	}
	var target *StepNode
	sid := strings.TrimSpace(stepID)
	snum := strings.TrimRight(strings.TrimSpace(stepNumber), ".、:： \t")
	if sid != "" {
		for _, sn := range st.Flat {
			if sn != nil && sn.ID == sid {
				target = sn
				break
			}
		}
	}
	if target == nil && snum != "" {
		for _, sn := range st.Flat {
			if sn != nil && strings.TrimRight(strings.TrimSpace(sn.Number), ".、:： \t") == snum {
				target = sn
				break
			}
		}
	}
	if target == nil && sid == "" && snum == "" {
		target = st.Flat[0]
	}
	if target == nil || target.LineEnd < 0 || target.LineEnd >= len(src) {
		return ""
	}
	scopeEnd := target.ScopeEnd
	if scopeEnd <= target.LineEnd || scopeEnd > len(src) {
		scopeEnd = len(src)
	}
	excluded := make(map[string]bool, len(excludeLines))
	for _, ex := range excludeLines {
		if norm := strings.TrimSpace(ex); norm != "" {
			excluded[norm] = true
		}
	}
	segment := src[target.LineEnd:scopeEnd]
	lines := strings.Split(segment, "\n")
	inFence := false
	fenceTicks := 0
	var out []string
	for _, raw := range lines {
		ln := strings.TrimRight(raw, "\r")
		trimmed := strings.TrimSpace(ln)
		if !inFence {
			if tk := countLeadingBackticks(trimmed); tk >= 3 {
				inFence = true
				fenceTicks = tk
				continue
			}
		} else {
			if isClosingBacktickFence(trimmed, fenceTicks) {
				inFence = false
				fenceTicks = 0
			}
			continue
		}
		if trimmed == "" {
			if len(out) > 0 && out[len(out)-1] != "" {
				out = append(out, "")
			}
			continue
		}
		if _, isStep := ParseHeadingStepLine(ln); isStep {
			break
		}
		if reMDTask.MatchString(ln) {
			continue
		}
		if excluded[trimmed] {
			continue
		}
		if strings.HasPrefix(trimmed, ">") {
			inner := strings.TrimSpace(strings.TrimPrefix(trimmed, ">"))
			if inner == "" || strings.HasPrefix(inner, "[!") || excluded[inner] {
				continue
			}
			out = append(out, inner)
			continue
		}
		out = append(out, trimmed)
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return strings.Join(out, "\n")
}

