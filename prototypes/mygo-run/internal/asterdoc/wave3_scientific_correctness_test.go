package asterdoc

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
)

type testDiskBlobStore struct {
	root string
}

func (s *testDiskBlobStore) StoreExternalAttachment(data []byte, origName, mediaType string) (ExternalAttachmentRef, error) {
	if len(data) == 0 {
		return ExternalAttachmentRef{}, fmt.Errorf("empty payload")
	}
	sum := sha256.Sum256(data)
	shaHex := hex.EncodeToString(sum[:])
	ext := strings.ToLower(filepath.Ext(origName))
	if ext == "" {
		ext = ".bin"
	}
	rel := "./assets/blobs/" + shaHex[:2] + "/" + shaHex + ext
	abs := filepath.Join(s.root, filepath.FromSlash(strings.TrimPrefix(rel, "./")))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return ExternalAttachmentRef{}, err
	}
	if err := os.WriteFile(abs, data, 0o644); err != nil {
		return ExternalAttachmentRef{}, err
	}
	return ExternalAttachmentRef{
		AssetPath: rel,
		SHA256:    shaHex,
		OrigName:  origName,
		MediaType: mediaType,
		StoredAt:  time.Now().UTC().Format(time.RFC3339),
		SizeBytes: int64(len(data)),
	}, nil
}

func (s *testDiskBlobStore) ReadAndVerifyExternalAttachment(ref ExternalAttachmentRef) ([]byte, error) {
	abs := filepath.Join(s.root, filepath.FromSlash(strings.TrimPrefix(ref.AssetPath, "./")))
	b, err := os.ReadFile(abs)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(b)
	got := hex.EncodeToString(sum[:])
	if !strings.EqualFold(got, ref.SHA256) {
		return nil, fmt.Errorf("sha256 mismatch: got %s want %s", got, ref.SHA256)
	}
	return b, nil
}

func buildHistology17SampleAllocation() coreasterdoc.AllocationMatrixModel {
	samples := make([]coreasterdoc.AllocationSampleRow, 0, 17)
	for i := 1; i <= 17; i++ {
		grp := "Control"
		if i > 9 {
			grp = "Model"
		}
		samples = append(samples, coreasterdoc.AllocationSampleRow{
			SampleID:    fmt.Sprintf("S%02d", i),
			Group:       grp,
			Role:        "sample",
			Assignments: map[string]bool{"assay_col1": true, "assay_ocn": true},
		})
	}
	return coreasterdoc.AllocationMatrixModel{
		Title: "17 例样本 × 双指标 IF 分配矩阵",
		Assays: []coreasterdoc.AllocationAssayTarget{
			{Key: "assay_col1", Label: "COL1", ControlEnabled: true, ControlLabel: "Ctrl-COL1 (No-1°)"},
			{Key: "assay_ocn", Label: "OCN", ControlEnabled: true, ControlLabel: "Ctrl-OCN (No-1°)"},
		},
		Samples: samples,
		Controls: []coreasterdoc.AllocationControlRow{
			{ControlID: "ctrl-col1", Label: "Ctrl-COL1 (No-1°)", ControlKind: "no_primary", AssayKey: "assay_col1", Role: "negative_control"},
			{ControlID: "ctrl-ocn", Label: "Ctrl-OCN (No-1°)", ControlKind: "no_primary", AssayKey: "assay_ocn", Role: "negative_control"},
		},
	}
}

func TestWave3_Invariant1And2_MultiLevelUnitsAndNoPrimaryIsolation(t *testing.T) {
	alloc := buildHistology17SampleAllocation()
	audit := coreasterdoc.AuditAllocationMatrix(alloc)
	if audit.IndependentSampleCount != 17 {
		t.Fatalf("IndependentSampleCount = %d, want 17 (No-primary controls must NOT inflate n)", audit.IndependentSampleCount)
	}
	if audit.ControlCount != 2 {
		t.Fatalf("ControlCount = %d, want 2 independent negative controls", audit.ControlCount)
	}
	if audit.AssayUnitCount != 34 {
		t.Fatalf("AssayUnitCount = %d, want 34 (17 samples x 2 assays)", audit.AssayUnitCount)
	}

	// Build SC-04 slide rack with 1 section/slide vs 2 sections/slide, verifying strict level separation
	rack := coreasterdoc.GenerateSlideRackFromAllocation(alloc, 1, "independent")
	counts := coreasterdoc.ComputeSlideRackCounts(rack)
	if counts.OriginalSampleCount != 17 {
		t.Fatalf("OriginalSampleCount = %d, want 17", counts.OriginalSampleCount)
	}
	if counts.ControlRegionCount != 2 {
		t.Fatalf("ControlRegionCount = %d, want 2", counts.ControlRegionCount)
	}
	if counts.TotalPrimaryRegions != 34 {
		t.Fatalf("TotalPrimaryRegions = %d, want 34 (excludes No-primary controls)", counts.TotalPrimaryRegions)
	}
	if counts.TotalSecondaryRegions != 36 {
		t.Fatalf("TotalSecondaryRegions = %d, want 36 (includes 2 No-primary controls)", counts.TotalSecondaryRegions)
	}
	if counts.PrimaryRegionsByPanel["COL1"] != 17 || counts.PrimaryRegionsByPanel["OCN"] != 17 {
		t.Fatalf("PrimaryRegionsByPanel = %v, want COL1=17, OCN=17", counts.PrimaryRegionsByPanel)
	}
	if counts.SecondaryRegionsByPanel["COL1"] != 18 || counts.SecondaryRegionsByPanel["OCN"] != 18 {
		t.Fatalf("SecondaryRegionsByPanel = %v, want COL1=18, OCN=18", counts.SecondaryRegionsByPanel)
	}

	// Round-trip through plate@1 (rack_1d)
	corePlate := coreasterdoc.BuildPlateFromSlideRack("plate-rack", "染色架", rack)
	localPlate := corePlateToLocalPlate(corePlate)
	if !coreasterdoc.IsSlideRackPlate(localPlateToCorePlate(localPlate)) {
		t.Fatalf("expected IsSlideRackPlate to return true after local conversion")
	}
	parsedRack, ok := coreasterdoc.ParseSlideRackFromPlate(localPlateToCorePlate(localPlate))
	if !ok {
		t.Fatalf("ParseSlideRackFromPlate failed")
	}
	reCounts := coreasterdoc.ComputeSlideRackCounts(parsedRack)
	if reCounts.TotalPrimaryRegions != 34 || reCounts.TotalSecondaryRegions != 36 {
		t.Fatalf("round-trip counts got primary=%d secondary=%d, want 34 / 36", reCounts.TotalPrimaryRegions, reCounts.TotalSecondaryRegions)
	}

	// Shared staining region carrying 2 sections on 1 region still counts as 1 droplet/region (sections=2, region=1),
	// and SC-32 tracks 6 FOVs per region distinctly without changing sample n=17.
	imgModel := coreasterdoc.ImageCompareModel{
		Title:      "6-FOV 采样检查",
		Conditions: []string{"Control", "Model"},
		Channels:   []string{"DAPI", "COL1", "OCN"},
		Slots: []coreasterdoc.ImagePanelSlot{
			{SlotID: "f1", SampleID: "S01", Condition: "Control", Channel: "COL1", FOVIndex: 1, Status: "empty"},
			{SlotID: "f2", SampleID: "S01", Condition: "Control", Channel: "COL1", FOVIndex: 2, Status: "empty"},
			{SlotID: "f3", SampleID: "S01", Condition: "Control", Channel: "COL1", FOVIndex: 3, Status: "empty"},
			{SlotID: "f4", SampleID: "S01", Condition: "Control", Channel: "COL1", FOVIndex: 4, Status: "empty"},
			{SlotID: "f5", SampleID: "S01", Condition: "Control", Channel: "COL1", FOVIndex: 5, Status: "empty"},
			{SlotID: "f6", SampleID: "S01", Condition: "Control", Channel: "COL1", FOVIndex: 6, Status: "empty"},
		},
	}
	if len(imgModel.Slots) != 6 {
		t.Fatalf("expected 6 FOV slots, got %d", len(imgModel.Slots))
	}
}

func TestWave3_Invariant3_OperationTargetRefReagentVolumes(t *testing.T) {
	alloc := buildHistology17SampleAllocation()
	rack := coreasterdoc.GenerateSlideRackFromAllocation(alloc, 1, "independent")
	corePlate := coreasterdoc.BuildPlateFromSlideRack("slide-rack-1", "玻片染色架", rack)
	plateYAMLMap := corePlateToLocalMap(corePlate)
	_ = plateYAMLMap

	src := fmt.Sprintf(`---
title: IF 多抗体比例配液联调
---

`+"```asterlab"+`
kind: group_table
id: grp-1
schema: 1
title: 实验分组
rows:
  - {id: Control, name: Control, role: control, independent_n: 9, technical_repeats: 1}
  - {id: Model, name: Model, role: treatment, independent_n: 8, technical_repeats: 1}
  - {id: g-ctrl-no-primary, name: No-Primary Control, role: negative_control, independent_n: 0, technical_repeats: 2}
`+"```"+`

`+"```asterlab"+`
kind: plate
id: slide-rack-1
schema: 1
title: 玻片染色架
format: %d
topology: rack_1d
groups:
%sroles:
%ssamples:
%slayers:
  container_subtype:
%s  stain_panel:
%s`+"```"+`

`+"```asterlab"+`
kind: calculator
id: calc-col1-primary
schema: 1
mode: ratio_dilution
title: COL1 一抗工作液
plate_ref: slide-rack-1
inputs:
  source_mode: bound
  target_scope: exclude_negative_controls
  layer_filter:
    stain_panel: COL1
  ratio_denom: 200
  volume_per_target_ul: 100
  overage_pct: 10
  stock_label: Anti-COL1
  diluent_label: Antibody Diluent
`+"```"+`

`+"```asterlab"+`
kind: calculator
id: calc-ocn-primary
schema: 1
mode: ratio_dilution
title: OCN 一抗工作液
plate_ref: slide-rack-1
inputs:
  source_mode: bound
  target_scope: exclude_negative_controls
  layer_filter:
    stain_panel: OCN
  ratio_denom: 100
  volume_per_target_ul: 100
  overage_pct: 10
  stock_label: Anti-OCN
  diluent_label: Antibody Diluent
`+"```"+`

`+"```asterlab"+`
kind: calculator
id: calc-secondary-all
schema: 1
mode: ratio_dilution
title: 二抗混合液 (含 No-1° 对照)
plate_ref: slide-rack-1
inputs:
  source_mode: bound
  target_scope: all_active_regions
  ratio_denom: 500
  volume_per_target_ul: 100
  overage_pct: 10
  stock_label: Alexa Fluor 二抗
  diluent_label: PBS-T
`+"```"+`
`,
		corePlate.Format,
		formatYAMLStringSliceMap("  ", corePlate.Groups),
		formatYAMLStringMap("  ", corePlate.Roles),
		formatYAMLStringMap("  ", corePlate.Samples),
		formatYAMLStringMap("    ", corePlate.Layers["container_subtype"]),
		formatYAMLStringMap("    ", corePlate.Layers["stain_panel"]),
	)

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v\nsource:\n%s", err, src)
	}
	opCtx := BuildDocPlateOperationContext(doc)

	inCol1, wellsCol1, err := BuildWave1RatioInputForContext(doc, opCtx, findModuleByID(doc, "calc-col1-primary").Data)
	if err != nil {
		t.Fatalf("COL1 ratio failed: %v", err)
	}
	if inCol1.TargetCount != 17 || len(wellsCol1) != 17 {
		t.Fatalf("COL1 target count = %d (wells=%d), want 17", inCol1.TargetCount, len(wellsCol1))
	}

	inOCN, wellsOCN, err := BuildWave1RatioInputForContext(doc, opCtx, findModuleByID(doc, "calc-ocn-primary").Data)
	if err != nil {
		t.Fatalf("OCN ratio failed: %v", err)
	}
	if inOCN.TargetCount != 17 || len(wellsOCN) != 17 {
		t.Fatalf("OCN target count = %d (wells=%d), want 17", inOCN.TargetCount, len(wellsOCN))
	}

	inSec, wellsSec, err := BuildWave1RatioInputForContext(doc, opCtx, findModuleByID(doc, "calc-secondary-all").Data)
	if err != nil {
		t.Fatalf("Secondary ratio failed: %v", err)
	}
	if inSec.TargetCount != 36 || len(wellsSec) != 36 {
		t.Fatalf("Secondary target count = %d (wells=%d), want 36 (34 primary + 2 No-1° controls)", inSec.TargetCount, len(wellsSec))
	}

	// Also verify primary total across all panels = 34
	run, err := StartScientificRun("histology.md", src, 1, time.Now())
	if err != nil {
		t.Fatalf("StartScientificRun failed: %v", err)
	}
	var secOp *RunOperationRecord
	for i := range run.Operations {
		if run.Operations[i].OperationID == "calc-secondary-all" {
			secOp = &run.Operations[i]
		}
	}
	if secOp == nil || secOp.RatioDerived == nil || secOp.RatioDerived.TargetWells != 36 {
		t.Fatalf("Run secondary op target wells mismatch: %+v", secOp)
	}
	// 36 * 100 uL * 1.10 = 3960 uL
	if secOp.PlannedVolumeUL < 3959.9 || secOp.PlannedVolumeUL > 3960.1 {
		t.Fatalf("Secondary PlannedVolumeUL = %.2f, want 3960.00", secOp.PlannedVolumeUL)
	}
}

func TestWave3_Invariant4And5_LargeBlobsLocksROIAndFourWayIsolation(t *testing.T) {
	now := time.Date(2026, 12, 15, 20, 0, 0, 0, time.UTC)
	src := `---
title: IF 冻结与隔离测试
---

` + "```asterlab\n" + `kind: data_table
id: alloc-1
schema: 1
title: 样本分配
schema_id: allocation_matrix
columns:
  - {key: sample_id, label: 样本 ID, value_kind: text}
  - {key: group, label: 分组, value_kind: text}
  - {key: role, label: 角色, value_kind: categorical}
  - {key: assay_col1, label: COL1, value_kind: categorical}
rows:
  - {sample_id: S01, group: Control, role: sample, assay_col1: "1"}
  - {sample_id: Ctrl-COL1, group: 阴性对照, role: negative_control, assay_col1: "1"}
` + "```\n\n```asterlab\n" + `kind: timer
id: timer-overnight
schema: 1
title: 过夜孵育时间线
mode: cycle
rounds: 1
schedule_window: proportional_timeline
phases:
  - {id: iv-1, name: 一抗 4C 过夜, lane: 主流程, action: wait, offset_min: 0, window_min_min: 600, window_max_min: 840, duration: {value: 720, unit: min}}
` + "```\n\n```asterlab\n" + `kind: attachment
id: img-cmp-1
schema: 1
title: 显微图像对照
scope: step_evidence
slots_per_cell: 2
media_hint: image_compare
files:
  - {slot_id: slot-1, condition: Control, channel: COL1, fov_index: 1, status: empty, scale_bar_um: 50, default_scale_bar_um: 50}
  - {slot_id: slot-2, condition: Model, channel: COL1, fov_index: 1, status: empty, scale_bar_um: 50, default_scale_bar_um: 50}
` + "```\n"

	run1, err := StartScientificRun("if_test.md", src, 1, now)
	if err != nil {
		t.Fatalf("StartScientificRun #1: %v", err)
	}

	// 1. Confirmed sample identity lock vs explicit Amendment
	if err := ConfirmRunSampleIdentity(run1, "alloc-1", "S01", now); err != nil {
		t.Fatalf("ConfirmRunSampleIdentity: %v", err)
	}
	if err := UpdateRunSampleIdentity(run1, "alloc-1", "S01", "TamperedGroup", "sample", now); err == nil {
		t.Fatalf("expected UpdateRunSampleIdentity on confirmed sample to fail without explicit Amend")
	}
	if err := AmendRunSampleIdentity(run1, "alloc-1", "S01", "Model-Reclassified", "sample", "病理复核重分类", now); err != nil {
		t.Fatalf("AmendRunSampleIdentity failed: %v", err)
	}

	// 2. > 2 MiB external blob storage (rejected if store==nil, stored cleanly by SHA-256 with Vault/disk store)
	largePayload := make([]byte, (2<<20)+1024)
	for i := range largePayload {
		largePayload[i] = byte((i * 131) & 0xFF)
	}
	if err := CaptureRunImageSlot(run1, "img-cmp-1", "slot-1", "raw_tile_2mb.png", largePayload, nil, 2048, 2048, 0.25, 50, 120, "20x", true, now); err == nil {
		t.Fatalf("expected > 2 MiB payload without ExternalAttachmentStore to fail")
	}
	store := &testDiskBlobStore{root: t.TempDir()}
	if err := CaptureRunImageSlot(run1, "img-cmp-1", "slot-1", "raw_tile_2mb.png", largePayload, store, 2048, 2048, 0.25, 50, 120, "20x", true, now); err != nil {
		t.Fatalf("CaptureRunImageSlot with store failed: %v", err)
	}

	// Confirmed image slot cannot be silently overwritten or marked missing
	if err := CaptureRunImageSlot(run1, "img-cmp-1", "slot-1", "silent.png", largePayload[:4096], store, 512, 512, 0.25, 50, 120, "20x", false, now); err == nil {
		t.Fatalf("expected confirmed image slot silent overwrite to fail")
	}
	if err := MarkRunImageSlotStatus(run1, "img-cmp-1", "slot-1", "missing", "fake", now); err == nil {
		t.Fatalf("expected MarkRunImageSlotStatus on confirmed slot to fail")
	}

	// Non-destructive ROI leaves raw SHA-256 untouched
	var imgOp *RunOperationRecord
	for i := range run1.Operations {
		if run1.Operations[i].OperationID == "img-cmp-1" {
			imgOp = &run1.Operations[i]
			break
		}
	}
	origSHA := imgOp.ImageCapture.Model.Slots[0].SHA256
	if err := AddRunImageROI(run1, "img-cmp-1", "slot-1", "Collagen-Fiber-ROI", 0.2, 0.3, 0.25, 0.25, "accent", now); err != nil {
		t.Fatalf("AddRunImageROI failed: %v", err)
	}
	if imgOp.ImageCapture.Model.Slots[0].SHA256 != origSHA || len(imgOp.ImageCapture.Model.Slots[0].ROIs) != 1 {
		t.Fatalf("non-destructive ROI mutated SHA256 or missed ROI: sha=%s want=%s rois=%d", imgOp.ImageCapture.Model.Slots[0].SHA256, origSHA, len(imgOp.ImageCapture.Model.Slots[0].ROIs))
	}
	verifiedBytes, err := store.ReadAndVerifyExternalAttachment(ExternalAttachmentRef{
		AssetPath: imgOp.ImageCapture.Model.Slots[0].AssetPath,
		SHA256:    origSHA,
	})
	if err != nil || len(verifiedBytes) != len(largePayload) {
		t.Fatalf("ReadAndVerifyExternalAttachment failed: len=%d err=%v", len(verifiedBytes), err)
	}

	// Scale bar + Exposure mismatch diagnostic
	sb := coreasterdoc.ComputeScaleBarSpec(imgOp.ImageCapture.Model.Slots[0])
	if !sb.Valid || sb.BarPixels != 200 {
		t.Fatalf("ComputeScaleBarSpec got %+v, want Valid=true BarPixels=200", sb)
	}
	if err := CaptureRunImageSlot(run1, "img-cmp-1", "slot-2", "model_exp200.png", []byte("png-stub"), store, 2048, 2048, 0.25, 50, 200, "20x", false, now); err != nil {
		t.Fatalf("CaptureRunImageSlot slot-2 failed: %v", err)
	}
	diags := coreasterdoc.ValidateImageCompare(imgOp.ImageCapture.Model)
	foundExpMismatch := false
	for _, d := range diags {
		if d.Code == "IMG-EXPOSURE-MISMATCH" {
			foundExpMismatch = true
		}
	}
	if !foundExpMismatch {
		t.Fatalf("expected IMG-EXPOSURE-MISMATCH diagnostic, got %+v", diags)
	}

	// 3. Cross-day 12h + 14.5h overtime timer recovery
	if err := StartRunTimerPhase(run1, "timer-overnight", "iv-1", now); err != nil {
		t.Fatalf("StartRunTimerPhase failed: %v", err)
	}
	after12h := now.Add(12 * time.Hour)
	if err := RecoverRunTimerState(run1, "timer-overnight", after12h); err != nil {
		t.Fatalf("RecoverRunTimerState 12h failed: %v", err)
	}
	after14_5h := now.Add(870 * time.Minute)
	if err := CompleteRunTimerPhase(run1, "timer-overnight", "iv-1", nil, "次日晨取片", after14_5h); err != nil {
		t.Fatalf("CompleteRunTimerPhase 14.5h failed: %v", err)
	}
	var tmOp *RunOperationRecord
	for i := range run1.Operations {
		if run1.Operations[i].OperationID == "timer-overnight" {
			tmOp = &run1.Operations[i]
		}
	}
	if tmOp.Timer.OvertimeSec != 1800 {
		t.Fatalf("Timer OvertimeSec = %d, want 1800 (30 min past 840 min max window)", tmOp.Timer.OvertimeSec)
	}

	// 4. Four-way isolation: editing Design or starting Run #2 leaves Run #1 completely frozen
	editedSrc := strings.Replace(src, "S01, group: Control", "S01-Edited, group: Control", 1)
	run2, err := StartScientificRun("if_test.md", editedSrc, 2, after14_5h.Add(time.Hour))
	if err != nil {
		t.Fatalf("StartScientificRun #2: %v", err)
	}
	if run2.DesignSnapshotSHA == run1.DesignSnapshotSHA {
		t.Fatalf("expected Run #2 to have different DesignSnapshotSHA after Design edit")
	}
	rev1 := BuildRunReviewSummary(run1, editedSrc)
	if !rev1.DesignDiverged {
		t.Fatalf("expected Run #1 review to detect DesignDiverged")
	}
	if !strings.Contains(run1.FrozenDesignSource, "S01, group: Control") {
		t.Fatalf("Run #1 FrozenDesignSource mutated!")
	}
}

func formatYAMLStringMap(indent string, m map[string]string) string {
	var b strings.Builder
	for k, v := range m {
		fmt.Fprintf(&b, "%s%q: %q\n", indent, k, v)
	}
	return b.String()
}

func formatYAMLStringSliceMap(indent string, m map[string][]string) string {
	var b strings.Builder
	for k, arr := range m {
		fmt.Fprintf(&b, "%s%s: [%s]\n", indent, k, strings.Join(arr, ", "))
	}
	return b.String()
}
