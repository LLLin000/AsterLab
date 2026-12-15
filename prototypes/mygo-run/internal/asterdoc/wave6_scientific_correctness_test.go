package asterdoc

import (
	"strings"
	"testing"
	"time"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"gopkg.in/yaml.v3"
)

func buildWave6TestAsterML(t *testing.T, blocks ...map[string]any) string {
	t.Helper()
	var sb strings.Builder
	sb.WriteString("---\nid: w6-sci-test\ntitle: Wave 6 Scientific Correctness\n---\n\n# 1. 长尾实验能力验证\n\n")
	gt, _ := yaml.Marshal(map[string]any{
		"kind":   "group_table",
		"id":     "gt-w6",
		"schema": 1,
		"rows": []any{
			map[string]any{"id": "Ctrl", "name": "Control", "role": "control", "independent_n": 2},
			map[string]any{"id": "Drug", "name": "Drug", "role": "treatment", "independent_n": 2},
		},
	})
	sb.WriteString("```asterlab\n")
	sb.Write(gt)
	sb.WriteString("```\n\n")
	for _, blk := range blocks {
		raw, err := yaml.Marshal(blk)
		if err != nil {
			t.Fatalf("yaml.Marshal: %v", err)
		}
		sb.WriteString("```asterlab\n")
		sb.Write(raw)
		sb.WriteString("```\n\n")
	}
	return sb.String()
}

func plateObjToMap(p *Plate) map[string]any {
	return map[string]any{
		"kind": "plate", "id": p.ID, "schema": 1, "title": p.Title, "format": p.Format,
		"topology": p.Topology, "rows": p.Rows, "columns": p.Columns,
		"groups": p.Groups, "samples": p.Samples, "roles": p.Roles, "layers": p.Layers,
	}
}

func TestWave6PreflightBlocks_CageOverflowShortageThicknessAndCalibration(t *testing.T) {
	// 1. Animal cage ethical capacity overflow must block StartScientificRun
	cage := coreasterdoc.BlankAnimalCageModel()
	cage.MaxPerCage = 2
	cage.Animals = []coreasterdoc.AnimalUnit{
		{Slot: "A1", AnimalID: "M01", CageID: "C1", Group: "Ctrl"},
		{Slot: "A2", AnimalID: "M02", CageID: "C1", Group: "Ctrl"},
		{Slot: "A3", AnimalID: "M03", CageID: "C1", Group: "Drug"},
	}
	srcCage := buildWave6TestAsterML(t, plateObjToMap(coreToLocalPlate(coreasterdoc.BuildPlateFromAnimalCage("cage-ovf", cage))))
	if _, err := StartScientificRun("w6_cage_ovf.asterml", srcCage, 1, time.Now()); err == nil || !strings.Contains(err.Error(), "动物笼位") {
		t.Fatalf("expected animal cage overflow hard-block, got %v", err)
	}

	// 2. Critical reagent shortage must block StartScientificRun
	bud := coreasterdoc.ReagentBudgetModel{
		ID:    "bud-short",
		Title: "耗材缺口测试",
		Items: []coreasterdoc.ReagentBudgetItem{
			{ID: "r1", Name: "关键抗体", PantryURI: "pantry://ab", RequiredQty: 10, AvailableStock: 2, Unit: "mL", Critical: true},
		},
	}
	srcBud := buildWave6TestAsterML(t, bud.ToBlockMap("bud-short"))
	if _, err := StartScientificRun("w6_bud_short.asterml", srcBud, 1, time.Now()); err == nil || !strings.Contains(err.Error(), "关键库存不足") {
		t.Fatalf("expected critical shortage hard-block, got %v", err)
	}

	// 3. Multilayer stack functional thickness breach must block StartScientificRun
	st := coreasterdoc.BlankMultilayerStackModel()
	st.Layers = append(st.Layers, coreasterdoc.StackLayer{ID: "l2", Name: "过厚凝胶层", PlannedThicknessUM: 650})
	srcStack := buildWave6TestAsterML(t, st.ToBlockMap("stack-ovf"))
	if _, err := StartScientificRun("w6_stack_ovf.asterml", srcStack, 1, time.Now()); err == nil || !strings.Contains(err.Error(), "总厚约束") {
		t.Fatalf("expected multilayer constraint breach hard-block, got %v", err)
	}

	// 4. Uncalibrated QuantCanvas with measured shape must block StartScientificRun
	qc := coreasterdoc.BlankQuantCanvasModel()
	qc.Shapes = []coreasterdoc.QuantShape{{ID: "s1", Label: "未校准抑菌环", ShapeKind: "circle", XMM: 10, YMM: 10, DiameterMM: 12, MeasuredMM: 12.1}}
	srcQC := buildWave6TestAsterML(t, qc.ToBlockMap("qc-uncal"))
	if _, err := StartScientificRun("w6_qc_uncal.asterml", srcQC, 1, time.Now()); err == nil || !strings.Contains(err.Error(), "物理画布") {
		t.Fatalf("expected uncalibrated QuantCanvas hard-block, got %v", err)
	}

	// 5. Invalid centrifuge radius must block StartScientificRun
	cent := coreasterdoc.BlankCentrifugeModel()
	cent.RadiusMM = 0
	srcCent := buildWave6TestAsterML(t, cent.ToBlockMap("cent-bad"))
	if _, err := StartScientificRun("w6_cent_bad.asterml", srcCent, 1, time.Now()); err == nil || !strings.Contains(err.Error(), "离心换算") {
		t.Fatalf("expected invalid centrifuge radius hard-block, got %v", err)
	}
}

func coreToLocalPlate(p *coreasterdoc.Plate) *Plate {
	return corePlatePtrToLocal(p)
}

func corePlatePtrToLocal(p *coreasterdoc.Plate) *Plate {
	if p == nil {
		return nil
	}
	return &Plate{
		ID:       p.ID,
		Title:    p.Title,
		Format:   p.Format,
		Topology: p.Topology,
		Rows:     p.Rows,
		Columns:  p.Columns,
		Groups:   p.Groups,
		Samples:  p.Samples,
		Roles:    p.Roles,
		Layers:   p.Layers,
	}
}

func TestWave6NegativeCompletionGatesSchematicNonExecAndProjection(t *testing.T) {
	blocks := ExampleWave6LongtailWorkflowBlocks("sc6")
	src := buildWave6TestAsterML(t, blocks...)
	t0 := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	run, err := StartScientificRun("w6_gates.asterml", src, 1, t0)
	if err != nil {
		t.Fatalf("StartScientificRun: %v", err)
	}
	// SC-33 schematic figure MUST NOT produce an executable Run operation (10 blocks -> 9 executable ops).
	if len(run.Operations) != 9 {
		t.Fatalf("expected 9 executable Wave 6 ops (SC-33 schematic non-executable), got %d", len(run.Operations))
	}
	for _, op := range run.Operations {
		if strings.Contains(op.OperationID, "schematic") {
			t.Fatalf("SC-33 schematic leaked into executable Run operations: %+v", op)
		}
		proj := ProjectRunOperation(op)
		if proj.UnitLabel == "" || strings.Contains(proj.TargetBadge, "0 孔") {
			t.Fatalf("Wave 6 op %s projected invalid unit badge %q", op.OperationID, proj.TargetBadge)
		}
		if proj.PlannedSummary == "" || proj.PlannedSummary == "—" {
			t.Fatalf("Wave 6 op %s missing PlannedSummary: %+v", op.OperationID, proj)
		}
	}

	// Unknown slot ID must be rejected
	if err := ConfirmRunWave6Slot(run, run.Operations[0].OperationID, "Z9", t0.Add(time.Minute)); err == nil || !strings.Contains(err.Error(), "不存在有效槽位") {
		t.Fatalf("expected unknown slot error, got %v", err)
	}

	// Completing ANY Wave 6 op without satisfying internal confirmations must be blocked
	for _, op := range run.Operations {
		if err := CompleteRunOperationWithConfirm(run, op.OperationID, ActualConfirmedAsPlanned, nil, "skip internal", t0.Add(2*time.Minute)); err == nil {
			t.Fatalf("expected negative completion gate on unconfirmed Wave 6 op %s", op.OperationID)
		}
	}

	// Uncalibrated QuantCanvas in Run MUST reject ConfirmRunWave6ExecutionFlag rather than silently calibrating it
	quantOp := &run.Operations[8]
	quantOp.Wave6.QuantCanvas.PixelCalibrated = false
	if err := ConfirmRunWave6ExecutionFlag(run, quantOp.OperationID, "auto", t0.Add(3*time.Minute)); err == nil || !strings.Contains(err.Error(), "禁止自动伪造标尺") {
		t.Fatalf("expected error confirming uncalibrated QuantCanvas, got %v", err)
	}
	if err := CalibrateRunQuantCanvas(run, quantOp.OperationID, 12.5, t0.Add(4*time.Minute)); err != nil {
		t.Fatalf("CalibrateRunQuantCanvas: %v", err)
	}

	// Verify SC-10 blinded redaction & audited unblinding
	rndOp := &run.Operations[3]
	red := rndOp.Wave6.Randomization.RedactedAssignments()
	if len(red) != 4 || red[0].Arm != "[BLINDED]" {
		t.Fatalf("expected redacted Arm=[BLINDED], got %+v", red)
	}
	if err := coreasterdoc.UnblindRandomization(rndOp.Wave6.Randomization, "Dr.Lin", "统计结题解盲", t0.Add(5*time.Minute).Format(time.RFC3339)); err != nil {
		t.Fatalf("UnblindRandomization: %v", err)
	}
	if rndOp.Wave6.Randomization.Blinded || len(rndOp.Wave6.Randomization.UnblindAudit) != 1 {
		t.Fatalf("expected audited unblinding recorded")
	}
}
