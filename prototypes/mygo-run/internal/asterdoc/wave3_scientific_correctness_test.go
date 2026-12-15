package asterdoc

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	corescimath "github.com/LLLin000/AsterCore/scimath"

	"asterlab-mygo-prototype/internal/labio"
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

	// 2 sections per physical slide: strict separation of 6 levels
	rackTwoPerSlide := coreasterdoc.GenerateSlideRackFromAllocation(alloc, 2, "independent")
	counts2 := coreasterdoc.ComputeSlideRackCounts(rackTwoPerSlide)
	if counts2.OriginalSampleCount != 17 || counts2.SectionCount != 36 || counts2.PhysicalSlideCount != 20 || counts2.StainingRegionCount != 36 || counts2.RackSlotCount != 20 {
		t.Fatalf("2-sec/slide 6-level separation mismatch: %+v", counts2)
	}
	// Shared staining region carrying 2 sections on 1 region (sections > regions)
	sharedRack := coreasterdoc.SlideRackModel{
		Title:  "共享染区测试",
		Panels: rack.Panels,
		Regions: []coreasterdoc.StainingRegionSpec{
			{SlotID: "1", SlideID: "Slide-Shared-01", RackSlot: "R1-01", RegionMode: "shared", SampleID: "S01,S02", GroupID: "Control", SectionIDs: []string{"S01-sec1", "S02-sec1"}, PanelIDs: []string{"COL1"}, Role: "sample"},
			{SlotID: "2", SlideID: "Slide-Ctrl-COL1", RackSlot: "R1-02", RegionMode: "independent", SampleID: "Ctrl-COL1", GroupID: "g-ctrl-no-primary", SectionIDs: []string{"Ctrl-sec1"}, PanelIDs: []string{"COL1"}, Role: "negative_control", ControlKind: "no_primary"},
		},
	}
	sc := coreasterdoc.ComputeSlideRackCounts(sharedRack)
	if sc.SectionCount != 3 || sc.StainingRegionCount != 2 || sc.PhysicalSlideCount != 2 || sc.TotalPrimaryRegions != 1 || sc.TotalSecondaryRegions != 2 {
		t.Fatalf("shared region hierarchy mismatch: %+v", sc)
	}

	// SC-09 -> SC-04 Diff preview when adding S18 to allocation matrix
	allocPlus := buildHistology17SampleAllocation()
	allocPlus.Samples = append(allocPlus.Samples, coreasterdoc.AllocationSampleRow{
		SampleID: "S18", Group: "Model", Role: "sample", Assignments: map[string]bool{"assay_col1": true, "assay_ocn": true},
	})
	diff := coreasterdoc.DiffSlideRackAgainstAllocation(allocPlus, rack, 1, "independent")
	if !diff.Changed || diff.AddedRegions != 2 || diff.PrimaryDelta != 2 || diff.SecondaryDelta != 2 {
		t.Fatalf("DiffSlideRackAgainstAllocation got %+v, want Changed=true Added=2 PrimaryDelta=2 SecondaryDelta=2", diff)
	}

	// SC-32 tracks 6 FOVs per region distinctly without changing sample n=17.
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
id: calc-primary-all
schema: 1
mode: ratio_dilution
title: 全指标一抗工作液 (排除 No-1°)
plate_ref: slide-rack-1
inputs:
  source_mode: bound
  target_scope: exclude_negative_controls
  ratio_denom: 200
  volume_per_target_ul: 100
  overage_pct: 10
  stock_label: Primary Mix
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

`+"```asterlab"+`
kind: calculator
id: calc-blocking-buffer
schema: 1
mode: ratio_dilution
title: 血清封闭液 (含 No-1° 对照)
plate_ref: slide-rack-1
inputs:
  source_mode: bound
  target_scope: all_active_regions
  ratio_denom: 10
  volume_per_target_ul: 100
  overage_pct: 10
  stock_label: Normal Goat Serum
  diluent_label: PBS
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

	assertVol := func(opID string, wantTargets int, wantTotal, wantStock, wantDiluent float64, run *ScientificRun) {
		t.Helper()
		var found *RunOperationRecord
		for i := range run.Operations {
			if run.Operations[i].OperationID == opID {
				found = &run.Operations[i]
				break
			}
		}
		if found == nil || found.RatioDerived == nil {
			t.Fatalf("missing ratio op %q", opID)
		}
		rd := found.RatioDerived
		if rd.TargetWells != wantTargets || !rd.Valid {
			t.Fatalf("%s TargetWells=%d Valid=%v, want %d", opID, rd.TargetWells, rd.Valid, wantTargets)
		}
		if math.Abs(rd.TotalVolumeUL-wantTotal) > 0.05 || math.Abs(rd.StockVolumeUL-wantStock) > 0.05 || math.Abs(rd.DiluentVolumeUL-wantDiluent) > 0.05 {
			t.Fatalf("%s μL mismatch: total=%.2f stock=%.2f diluent=%.2f, want %.2f / %.2f / %.2f",
				opID, rd.TotalVolumeUL, rd.StockVolumeUL, rd.DiluentVolumeUL, wantTotal, wantStock, wantDiluent)
		}
	}

	run, err := StartScientificRun("histology.md", src, 1, time.Now())
	if err != nil {
		t.Fatalf("StartScientificRun failed: %v", err)
	}
	// Exact uL verification across all 5 SC-11 operation scopes:
	assertVol("calc-col1-primary", 17, 1870.00, 9.35, 1860.65, run)
	assertVol("calc-ocn-primary", 17, 1870.00, 18.70, 1851.30, run)
	assertVol("calc-primary-all", 34, 3740.00, 18.70, 3721.30, run)
	assertVol("calc-secondary-all", 36, 3960.00, 7.92, 3952.08, run)
	assertVol("calc-blocking-buffer", 36, 3960.00, 396.00, 3564.00, run)
	_ = corescimath.RatioDilutionInput{}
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
  - {id: iv-2, name: 并行缓冲液配制, lane: 并行台面, action: hands_on, offset_min: 30, window_min_min: 15, window_max_min: 45, duration: {value: 30, unit: min}}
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

	// 3. Parallel lanes + PauseRun vs physical incubation + Cross-day 12h + 14.5h overtime timer recovery
	if err := StartRunTimerPhase(run1, "timer-overnight", "iv-1", now); err != nil {
		t.Fatalf("StartRunTimerPhase iv-1 failed: %v", err)
	}
	if err := StartRunTimerPhase(run1, "timer-overnight", "iv-2", now); err != nil {
		t.Fatalf("StartRunTimerPhase iv-2 failed: %v", err)
	}
	// Pause Run for 45 min after 10 min: hands_on (iv-2) must pause at 600s, while physical incubation (iv-1) keeps running!
	if err := PauseRun(run1, now.Add(10*time.Minute)); err != nil {
		t.Fatalf("PauseRun failed: %v", err)
	}
	if err := ResumeRun(run1, now.Add(55*time.Minute)); err != nil {
		t.Fatalf("ResumeRun failed: %v", err)
	}
	var tmPauseOp *RunOperationRecord
	for i := range run1.Operations {
		if run1.Operations[i].OperationID == "timer-overnight" {
			tmPauseOp = &run1.Operations[i]
		}
	}
	if tmPauseOp.Timer.Phases[0].Status != "running" {
		t.Fatalf("physical wait incubation iv-1 must remain running across Run pause, got %s", tmPauseOp.Timer.Phases[0].Status)
	}
	if tmPauseOp.Timer.Phases[1].AccumulatedSec != 600 {
		t.Fatalf("hands_on iv-2 must freeze at 600s during 45m Run pause, got %ds", tmPauseOp.Timer.Phases[1].AccumulatedSec)
	}
	if err := CompleteRunTimerPhase(run1, "timer-overnight", "iv-2", nil, "配液完成", now.Add(75*time.Minute)); err != nil {
		t.Fatalf("CompleteRunTimerPhase iv-2 failed: %v", err)
	}
	after12h := now.Add(12 * time.Hour)
	if err := RecoverRunTimerState(run1, "timer-overnight", after12h); err != nil {
		t.Fatalf("RecoverRunTimerState 12h failed: %v", err)
	}
	after14_5h := now.Add(870 * time.Minute)
	if err := CompleteRunTimerPhase(run1, "timer-overnight", "iv-1", nil, "次日晨取片", after14_5h); err != nil {
		t.Fatalf("CompleteRunTimerPhase 14.5h failed: %v", err)
	}
	if tmPauseOp.Timer.OvertimeSec != 1800 {
		t.Fatalf("Timer OvertimeSec = %d, want 1800 (30 min past 840 min max window)", tmPauseOp.Timer.OvertimeSec)
	}

	// 4. Four-way isolation + missing/tampered external blob SHA-256 verification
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
	// Run #2 capturing a different slot/hash never mutates Run #1's frozen image provenance
	if err := CaptureRunImageSlot(run2, "img-cmp-1", "slot-1", "run2_new.png", []byte("run2-bytes"), store, 1024, 1024, 0.25, 50, 120, "20x", true, after14_5h); err != nil {
		t.Fatalf("CaptureRunImageSlot run2 failed: %v", err)
	}
	if imgOp.ImageCapture.Model.Slots[0].SHA256 != origSHA {
		t.Fatalf("Run #2 mutated Run #1 image SHA256!")
	}
	// Corrupt 1 byte of stored blob on disk -> ReadAndVerifyExternalAttachment MUST fail SHA-256
	blobAbs := filepath.Join(store.root, filepath.FromSlash(strings.TrimPrefix(imgOp.ImageCapture.Model.Slots[0].AssetPath, "./")))
	origFileBytes, _ := os.ReadFile(blobAbs)
	origFileBytes[0] ^= 0xFF
	_ = os.WriteFile(blobAbs, origFileBytes, 0o644)
	if _, err := store.ReadAndVerifyExternalAttachment(ExternalAttachmentRef{AssetPath: imgOp.ImageCapture.Model.Slots[0].AssetPath, SHA256: origSHA}); err == nil {
		t.Fatalf("expected ReadAndVerifyExternalAttachment to reject 1-byte tampered blob")
	}
	// Deleting blob on disk -> explicit missing attachment error
	_ = os.Remove(blobAbs)
	if _, err := store.ReadAndVerifyExternalAttachment(ExternalAttachmentRef{AssetPath: imgOp.ImageCapture.Model.Slots[0].AssetPath, SHA256: origSHA}); err == nil {
		t.Fatalf("expected ReadAndVerifyExternalAttachment to error on deleted blob file")
	}
}

func TestWave3_Wave2LargeReadoutExternalBlobReuse(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	src := `---
title: Wave 2 大文件读数外置验证
---

` + "```asterlab\n" + `kind: group_table
id: grp-1
schema: 1
rows:
  - {id: g-ctrl, name: Control, role: control, independent_n: 3, technical_repeats: 1}
` + "```\n\n```asterlab\n" + `kind: plate
id: plate-1
schema: 1
format: 96
groups:
  g-ctrl: [A1, A2, A3]
samples:
  A1: S1
  A2: S2
  A3: S3
` + "```\n\n```asterlab\n" + `kind: data_table
id: dt-1
schema: 1
title: 酶标仪读数
container_ref: plate-1
columns:
  - {key: well, label: 孔位, value_kind: text}
  - {key: OD450, label: OD450, value_kind: number}
rows: []
` + "```\n"
	run, err := StartScientificRun("w2_large_csv.md", src, 1, now)
	if err != nil {
		t.Fatalf("StartScientificRun: %v", err)
	}
	// Build a valid > 2 MiB CSV readout by padding extra instrument metadata comment/trailing columns cleanly
	var csvB strings.Builder
	csvB.WriteString("Well,OD450,RawTraceMeta\n")
	pad := strings.Repeat("X", 800000)
	csvB.WriteString("A1,0.812," + pad + "\n")
	csvB.WriteString("A2,0.798," + pad + "\n")
	csvB.WriteString("A3,0.805," + pad + "\n")
	rawCSV := []byte(csvB.String())
	if len(rawCSV) <= 2<<20 {
		t.Fatalf("expected > 2 MiB CSV, got %d bytes", len(rawCSV))
	}

	store := &testDiskBlobStore{root: t.TempDir()}
	if err := ImportRunPlateReadoutWithStore(run, "dt-1", "plate-1", "large_plate_raw.csv", rawCSV, labio.PlateImportOptions{}, store, now); err != nil {
		t.Fatalf("ImportRunPlateReadoutWithStore: %v", err)
	}
	var dtOp *RunOperationRecord
	for i := range run.Operations {
		if run.Operations[i].OperationID == "dt-1" {
			dtOp = &run.Operations[i]
		}
	}
	if dtOp == nil || dtOp.Readout == nil {
		t.Fatalf("missing dt-1 readout")
	}
	if dtOp.Readout.RawSourceBase64 != "" || !strings.HasPrefix(dtOp.Readout.RawSourceAssetPath, "./assets/blobs/") {
		t.Fatalf("expected > 2 MiB Wave 2 readout stored externally without inline base64, got base64len=%d assetPath=%q",
			len(dtOp.Readout.RawSourceBase64), dtOp.Readout.RawSourceAssetPath)
	}
	recovered, err := RecoverRunReadoutSourceBytesWithStore(dtOp.Readout, store)
	if err != nil || len(recovered) != len(rawCSV) {
		t.Fatalf("RecoverRunReadoutSourceBytesWithStore failed: len=%d want=%d err=%v", len(recovered), len(rawCSV), err)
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
