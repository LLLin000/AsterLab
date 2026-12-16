package asterdoc

import (
	"bytes"
	"strings"
	"testing"
	"time"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/labio"
	"asterlab-mygo-prototype/internal/theme"
)

func TestWave3RunWiring_SlideRackAllocProgressImageCompareAndWave2LargeReadoutGuard(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	src := `---
title: Wave 3 Wiring Verification
---

` + "```asterlab\n" + `kind: group_table
id: gt-1
schema: 1
rows:
  - {id: g-sample, name: Control, role: sample, independent_n: 1, technical_repeats: 1}
` + "```\n\n```asterlab\n" + `kind: data_table
id: alloc-1
schema: 1
title: 样本–检测分配矩阵
schema_id: allocation_matrix
columns:
  - {key: sample_id, label: 样本 ID, value_kind: text}
  - {key: group, label: 分组, value_kind: text}
  - {key: role, label: 角色, value_kind: categorical}
  - {key: assay_col1, label: COL1, value_kind: categorical}
rows:
  - {sample_id: S01, group: Control, role: sample, assay_col1: "1"}
  - {sample_id: Ctrl-COL1, group: 阴性对照, role: negative_control, assay_col1: "1"}
` + "```\n\n" + "```asterlab\n" + `kind: plate
id: rack-1
schema: 1
title: 染色架布局
format: 12
topology: rack_1d
groups:
  g-sample: ["1"]
samples:
  "1": S01
roles:
  "1": sample
layers:
  slide_id: {"1": Slide-01}
  rack_slot: {"1": R1-01}
  stain_panel: {"1": COL1}
  region_mode: {"1": independent}
  panel_label: {"COL1": COL1}
  panel_host: {"COL1": Rabbit}
  allocation_ref: {"1": alloc-1}
` + "```\n\n" + "```asterlab\n" + `kind: attachment
id: img-1
schema: 1
title: 显微图像对照
scope: step_evidence
media_hint: image_compare
files:
  - {slot_id: slot-1, condition: Control, channel: COL1, fov_index: 1, status: empty, scale_bar_um: 50, default_scale_bar_um: 50}
` + "```\n"

	run, err := StartScientificRun("w3_wiring.asterml", src, 1, now)
	if err != nil {
		t.Fatalf("StartScientificRun: %v", err)
	}

	// 1. IsSlideRackPlate must be executable and create a slide_rack RunOperationRecord
	var foundRackOp, foundAllocOp, foundImgOp *RunOperationRecord
	for i := range run.Operations {
		switch run.Operations[i].OperationID {
		case "rack-1":
			foundRackOp = &run.Operations[i]
		case "alloc-1":
			foundAllocOp = &run.Operations[i]
		case "img-1":
			foundImgOp = &run.Operations[i]
		}
	}
	if foundRackOp == nil || foundRackOp.Kind != "slide_rack" {
		t.Fatalf("expected slide_rack op in Run, got %+v", foundRackOp)
	}
	if foundAllocOp == nil || foundAllocOp.AllocationModel == nil {
		t.Fatalf("expected alloc-1 with populated AllocationModel, got %+v", foundAllocOp)
	}
	if foundImgOp == nil || foundImgOp.ImageCapture == nil {
		t.Fatalf("expected img-1 with ImageCapture, got %+v", foundImgOp)
	}

	// 2. SyncRunSlideRackState persists stage & exclusion into run.WellStatuses
	rackModel := coreasterdoc.SlideRackModel{
		Title: "染色架布局",
		Regions: []coreasterdoc.StainingRegionSpec{
			{SlotID: "1", SlideID: "Slide-01", SampleID: "S01", Excluded: true, ExcludeReason: "脱片"},
		},
	}
	if err := SyncRunSlideRackState(run, "rack-1", rackModel, map[string]string{"1": "一抗"}, now.Add(time.Minute)); err != nil {
		t.Fatalf("SyncRunSlideRackState: %v", err)
	}
	ws := run.WellStatuses["rack-1"]["1"]
	if !ws.Flagged || ws.Stage != "脱片异常" || ws.FlagReason != "脱片" {
		t.Fatalf("expected persisted slide rack status, got %+v", ws)
	}

	// 3. SyncRunAllocationProgress persists SC-09 execution checkpoints
	if err := SyncRunAllocationProgress(run, "alloc-1", map[string]string{"S01::assay_col1": "completed"}, now.Add(2*time.Minute)); err != nil {
		t.Fatalf("SyncRunAllocationProgress: %v", err)
	}
	if foundAllocOp.AllocationProgress["S01::assay_col1"] != "completed" {
		t.Fatalf("expected persisted AllocationProgress, got %+v", foundAllocOp.AllocationProgress)
	}

	// 4. SyncRunImageCompareModel persists ROIs & missing status while protecting confirmed slots
	store := &testDiskBlobStore{root: t.TempDir()}
	if err := CaptureRunImageSlot(run, "img-1", "slot-1", "c.png", []byte("png-data"), store, 512, 512, 0.5, 50, 100, "20x", true, now.Add(3*time.Minute)); err != nil {
		t.Fatalf("CaptureRunImageSlot: %v", err)
	}
	origSHA := foundImgOp.ImageCapture.Model.Slots[0].SHA256
	editedModel := foundImgOp.ImageCapture.Model
	editedModel.Slots = append([]coreasterdoc.ImagePanelSlot(nil), editedModel.Slots...)
	editedModel.Slots[0].SHA256 = "tampered"
	editedModel.Slots[0].ROIs = append(editedModel.Slots[0].ROIs, coreasterdoc.ImageROIBox{ID: "roi-1", Label: "ROI-1", X: 0.1, Y: 0.1, W: 0.2, H: 0.2})
	if err := SyncRunImageCompareModel(run, "img-1", editedModel, now.Add(4*time.Minute)); err != nil {
		t.Fatalf("SyncRunImageCompareModel: %v", err)
	}
	if foundImgOp.ImageCapture.Model.Slots[0].SHA256 != origSHA || len(foundImgOp.ImageCapture.Model.Slots[0].ROIs) != 1 {
		t.Fatalf("confirmed slot must preserve SHA256 and accept ROI overlay, got %+v", foundImgOp.ImageCapture.Model.Slots[0])
	}

	// 5. Wave 2 >2 MiB readout MUST fail loudly when store == nil (never silent drop)
	readoutSrc := `---
title: Large Readout Guard
---

` + "```asterlab\n" + `kind: group_table
id: gt-1
schema: 1
rows:
  - {id: g-ctrl, name: Ctrl, role: control, independent_n: 1, technical_repeats: 1}
` + "```\n\n```asterlab\n" + `kind: plate
id: plate-1
schema: 1
format: 96
groups:
  g-ctrl: [A1]
samples:
  A1: S1
` + "```\n\n```asterlab\n" + `kind: data_table
id: dt-1
schema: 1
title: Readout
container_ref: plate-1
columns:
  - {key: well, label: Well, value_kind: text}
  - {key: OD450, label: OD450, value_kind: number}
rows: []
` + "```\n"
	run2, err := StartScientificRun("large_guard.asterml", readoutSrc, 1, now)
	if err != nil {
		t.Fatalf("StartScientificRun readout: %v", err)
	}
	bigCSV := append([]byte("Well,OD450,Raw\nA1,0.9,"), bytes.Repeat([]byte("A"), ExternalAttachmentThresholdBytes+1024)...)
	bigCSV = append(bigCSV, '\n')
	if err := ImportRunPlateReadout(run2, "dt-1", "plate-1", "big.csv", bigCSV, labio.PlateImportOptions{}, now); err == nil {
		t.Fatalf("expected >2 MiB readout with nil store to return an error instead of silently dropping")
	}
	if err := ImportRunPlateReadoutWithStore(run2, "dt-1", "plate-1", "big.csv", bigCSV, labio.PlateImportOptions{}, store, now); err != nil {
		t.Fatalf("ImportRunPlateReadoutWithStore failed: %v", err)
	}
}

func TestSC21ApplyTimerActionInSourceProtocolAndOnSyncAllocCallback(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	src := `---
title: SC-21 Timer & SC-04 Sync
---

#@ 1. Staining {#step-1}

` + "```asterlab\n" + `kind: group_table
id: gt-1
schema: 1
rows:
  - {id: g-sample, name: Control, role: sample, independent_n: 1, technical_repeats: 1}
` + "```\n\n```asterlab\n" + `kind: data_table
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
  - {sample_id: S02, group: Model, role: sample, assay_col1: "1"}
` + "```\n\n```asterlab\n" + `kind: plate
id: rack-1
schema: 1
title: 染色架
format: 12
topology: rack_1d
groups:
  g-sample: ["1"]
samples:
  "1": S01
roles:
  "1": sample
layers:
  slide_id: {"1": Slide-01}
  rack_slot: {"1": R1-01}
  stain_panel: {"1": COL1}
  region_mode: {"1": independent}
  panel_label: {"COL1": COL1}
  panel_host: {"COL1": Rabbit}
  allocation_ref: {"1": alloc-1}
` + "```\n\n```asterlab\n" + `kind: timer
id: tl-1
schema: 1
title: 染色时间线
mode: cycle
rounds: 1
schedule_window: proportional_timeline
phases:
  - {id: iv-1, name: 封闭, lane: 主流程, action: hands_on, offset_min: 0, duration: {value: 30, unit: min}}
  - {id: iv-2, name: 一抗孵育, lane: 主流程, action: wait, offset_min: 30, duration: {value: 60, unit: min}}
` + "```\n"

	findModByID := func(doc *Document, id string) Module {
		for _, m := range FlattenModules(doc) {
			if m.ID == id {
				return m
			}
		}
		return Module{}
	}

	// 1. SC-21 interval action protocol: start:iv-1 -> pause:iv-1 -> complete:iv-1 -> reset:iv-1
	s1, err := ApplyTimerActionInSource(src, "", "tl-1", "start:iv-1", now)
	if err != nil {
		t.Fatalf("start:iv-1 failed: %v", err)
	}
	d1, _ := Parse(s1)
	m1 := coreasterdoc.ParseProportionalTimelineFromTimer(findModByID(d1, "tl-1").Data, now)
	if m1.Intervals[0].Status != "running" || m1.Intervals[1].Status != "idle" {
		t.Fatalf("expected iv-1 running and iv-2 idle, got %+v", m1.Intervals)
	}

	s2, err := ApplyTimerActionInSource(s1, "", "tl-1", "pause:iv-1", now.Add(10*time.Minute))
	if err != nil {
		t.Fatalf("pause:iv-1 failed: %v", err)
	}
	d2, _ := Parse(s2)
	m2 := coreasterdoc.ParseProportionalTimelineFromTimer(findModByID(d2, "tl-1").Data, now.Add(10*time.Minute))
	if m2.Intervals[0].Status != "paused" || m2.Intervals[0].AccumulatedSec != 600 {
		t.Fatalf("expected iv-1 paused at 600s, got %+v", m2.Intervals[0])
	}

	s3, err := ApplyTimerActionInSource(s2, "", "tl-1", "reset:iv-1", now.Add(11*time.Minute))
	if err != nil {
		t.Fatalf("reset:iv-1 failed: %v", err)
	}
	d3, _ := Parse(s3)
	m3 := coreasterdoc.ParseProportionalTimelineFromTimer(findModByID(d3, "tl-1").Data, now.Add(11*time.Minute))
	if m3.Intervals[0].Status != "idle" || m3.Intervals[0].AccumulatedSec != 0 || m3.Intervals[0].StartedAt != "" {
		t.Fatalf("expected iv-1 reset to idle, got %+v", m3.Intervals[0])
	}

	// 2. Render SC-04 SlideRack in Design mode and click "从样本矩阵同步" (OnSyncAlloc)
	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	var updatedSource string
	v := &View{
		Doc:     doc,
		Mode:    ModeDesign,
		Allowed: map[string]bool{PermDocumentEdit: true},
		OnChange: func(next string) {
			updatedSource = next
		},
	}
	rackPlate := findModByID(doc, "rack-1").Plate
	tt := ui.NewTesterWith(func() {
		ui.Current().SetTheme(theme.LightTheme())
		v.renderSlideRack(rackPlate)
	}, 1100, 700, ui.TesterOptions{})
	tt.Frame()
	if err := tt.Click("从样本矩阵同步"); err != nil {
		t.Fatalf("click 从样本矩阵同步 failed: %v (texts=%v)", err, tt.Texts())
	}
	tt.Frame()
	if !strings.Contains(updatedSource, "S02") {
		t.Fatalf("expected OnSyncAlloc to sync S02 from alloc-1 into rack-1, got:\n%s", updatedSource)
	}
}
