package asterdoc

import (
	"math"
	"testing"
)

func almostEq(a, b float64) bool {
	return math.Abs(a-b) < 1e-4
}

func TestBuildCalcProjectionData_DilutionAndActualsOverride(t *testing.T) {
	src := `---
asterml: "2.1"
title: PBS Dilution Test
---

` + "```asterlab" + `
id: calc-pbs
kind: calculator
schema: 1
title: 1 mM 工作液配制
mode: dilution
stock: {value: 10, unit: mM}
stock_ref: "@actual.pbs_stock_x"
target: {value: 1, unit: mM}
final_volume: {value: 500, unit: mL}
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	mod := findModuleByID(doc, "calc-pbs")
	if mod == nil {
		t.Fatal("module calc-pbs not found")
	}

	// Planned (no actuals): 10x -> 1x in 500 mL => 50 mL stock + 450 mL solvent.
	planned := BuildCalcProjectionData(doc, mod, nil)
	if planned.Err != nil {
		t.Fatalf("planned BuildCalcProjectionData error: %v", planned.Err)
	}
	if planned.Structure != CalcStructureDilution {
		t.Errorf("Structure = %q, want %q", planned.Structure, CalcStructureDilution)
	}
	if !almostEq(planned.StockConcX, 10) || !almostEq(planned.TargetConcX, 1) {
		t.Errorf("conc = (%v, %v), want (10, 1)", planned.StockConcX, planned.TargetConcX)
	}
	if !almostEq(planned.StockVolumeML, 50) || !almostEq(planned.SolventVolumeML, 450) || !almostEq(planned.TargetVolumeML, 500) {
		t.Errorf("volumes = (stock=%v, solvent=%v, total=%v), want (50, 450, 500)",
			planned.StockVolumeML, planned.SolventVolumeML, planned.TargetVolumeML)
	}
	if len(planned.Components) != 2 {
		t.Fatalf("expected 2 components for dilution, got %d", len(planned.Components))
	}
	if !almostEq(planned.Components[0].Ratio, 0.1) || !almostEq(planned.Components[1].Ratio, 0.9) {
		t.Errorf("ratios = (%v, %v), want (0.1, 0.9)", planned.Components[0].Ratio, planned.Components[1].Ratio)
	}

	// Run actuals override: measured stock = 20x => 25 mL stock + 475 mL solvent.
	actuals := &CalcActualContext{
		Params:     map[string]float64{"pbs_stock_x": 20},
		ParamUnits: map[string]string{"pbs_stock_x": "mM"},
	}
	overridden := BuildCalcProjectionData(doc, mod, actuals)
	if overridden.Err != nil {
		t.Fatalf("overridden BuildCalcProjectionData error: %v", overridden.Err)
	}
	if !almostEq(overridden.StockConcX, 20) {
		t.Errorf("overridden StockConcX = %v, want 20", overridden.StockConcX)
	}
	if !almostEq(overridden.StockVolumeML, 25) || !almostEq(overridden.SolventVolumeML, 475) || !almostEq(overridden.TargetVolumeML, 500) {
		t.Errorf("overridden volumes = (stock=%v, solvent=%v, total=%v), want (25, 475, 500)",
			overridden.StockVolumeML, overridden.SolventVolumeML, overridden.TargetVolumeML)
	}
	if len(overridden.UsedActuals) == 0 {
		t.Errorf("expected UsedActuals to record pbs_stock_x override")
	}
}

func TestBuildCalcProjectionData_MultiComponentMastermix(t *testing.T) {
	src := `---
asterml: "2.1"
title: Mastermix Test
---

` + "```asterlab" + `
id: gt-mm
kind: group_table
schema: 1
title: 分组
rows:
  - {id: ctrl, name: 对照组, role: control}
  - {id: treat, name: 给药组, role: treatment}
` + "```" + `

` + "```asterlab" + `
id: plate-mm
kind: plate
schema: 1
format: 24
groups:
  ctrl: [A1, A2, A3, A4]
  treat: [B1, B2, B3, B4]
` + "```" + `

` + "```asterlab" + `
id: calc-mm
kind: calculator
schema: 1
title: PCR Mastermix
mode: group_mastermix
plate_ref: plate-mm
volume_per_unit: {value: 20, unit: uL}
excess_ratio: 0.25
components:
  - name: 2x MasterMix
    ratio: 0.5
  - name: Primer F
    volume_per_unit: {value: 1, unit: uL}
  - name: Nuclease-free Water
    ratio: 0.45
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	mod := findModuleByID(doc, "calc-mm")
	if mod == nil {
		t.Fatal("module calc-mm not found")
	}

	got := BuildCalcProjectionData(doc, mod, nil)
	if got.Err != nil {
		t.Fatalf("BuildCalcProjectionData error: %v", got.Err)
	}
	if got.Structure != CalcStructureMultiComponent {
		t.Errorf("Structure = %q, want %q", got.Structure, CalcStructureMultiComponent)
	}
	// 8 wells * 20 uL * 1.25 = 200 uL = 0.2 mL
	if !almostEq(got.TargetVolumeML, 0.2) {
		t.Errorf("TargetVolumeML = %v, want 0.2", got.TargetVolumeML)
	}
	if len(got.Components) != 3 {
		t.Fatalf("expected 3 components, got %d", len(got.Components))
	}
	if got.Components[0].Label != "2x MasterMix" || !almostEq(got.Components[0].VolumeML, 0.1) || !almostEq(got.Components[0].Ratio, 0.5) {
		t.Errorf("component[0] = %+v, want VolumeML=0.1, Ratio=0.5", got.Components[0])
	}
	if got.Components[1].Label != "Primer F" || !almostEq(got.Components[1].VolumeML, 0.01) || !almostEq(got.Components[1].Ratio, 0.05) {
		t.Errorf("component[1] = %+v, want VolumeML=0.01, Ratio=0.05", got.Components[1])
	}
}

func TestBuildCalcProjectionData_SerialDilution(t *testing.T) {
	src := `---
asterml: "2.1"
title: Serial Dilution Test
---

` + "```asterlab" + `
id: calc-sd
kind: calculator
schema: 1
title: 10倍梯度稀释
mode: serial_dilution
dilution_factor: 10
steps_count: 4
volume_per_unit: {value: 100, unit: uL}
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	mod := findModuleByID(doc, "calc-sd")
	if mod == nil {
		t.Fatal("module calc-sd not found")
	}

	got := BuildCalcProjectionData(doc, mod, nil)
	if got.Err != nil {
		t.Fatalf("BuildCalcProjectionData error: %v", got.Err)
	}
	if got.Structure != CalcStructureSerialDilution {
		t.Errorf("Structure = %q, want %q", got.Structure, CalcStructureSerialDilution)
	}
	if len(got.Steps) != 4 {
		t.Fatalf("len(Steps) = %d, want 4", len(got.Steps))
	}
	if got.Steps[0].ConcText != "1:10" || !almostEq(got.Steps[0].Ratio, 0.1) {
		t.Errorf("step[0] = %+v, want ConcText=1:10, Ratio=0.1", got.Steps[0])
	}
	if got.Steps[3].ConcText != "1:10⁴" || !almostEq(got.Steps[3].Ratio, 0.0001) {
		t.Errorf("step[3] = %+v, want ConcText=1:10⁴, Ratio=0.0001", got.Steps[3])
	}
	// 100 uL * 10 = 1000 uL = 1.0 mL
	if !almostEq(got.TargetVolumeML, 1.0) {
		t.Errorf("TargetVolumeML = %v, want 1.0", got.TargetVolumeML)
	}
}

func TestBuildCalcProjectionData_FormulaTable(t *testing.T) {
	src := `---
asterml: "2.1"
title: Formula Table Test
---

` + "```asterlab" + `
id: gt-ft
kind: group_table
schema: 1
title: 分组
rows:
  - {id: g1, name: 实验组, role: treatment}
` + "```" + `

` + "```asterlab" + `
id: plate-ft
kind: plate
schema: 1
format: 24
groups:
  g1: [A1, A2, A3, A4, A5, A6]
` + "```" + `

` + "```asterlab" + `
id: calc-ft
kind: calculator
schema: 1
title: 细胞铺板总体系
mode: formula
rows:
  - key: n_wells
    label: 实验孔数
    value: "@plate.sample_wells"
    unit: 孔
  - key: vol_per_well
    label: 每孔体积
    value: 100
    unit: uL
  - key: total_vol
    label: 总配液量
    formula: "n_wells * vol_per_well * 1.1"
    unit: uL
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	mod := findModuleByID(doc, "calc-ft")
	if mod == nil {
		t.Fatal("module calc-ft not found")
	}

	got := BuildCalcProjectionData(doc, mod, nil)
	if got.Err != nil {
		t.Fatalf("BuildCalcProjectionData error: %v", got.Err)
	}
	if got.Structure != CalcStructureFormulaTable {
		t.Errorf("Structure = %q, want %q", got.Structure, CalcStructureFormulaTable)
	}
	auth := EvalCalculatorWithActuals(doc, mod.Data, nil)
	if len(got.Rows) != len(auth.Rows) {
		t.Fatalf("len(Rows) = %d, want %d", len(got.Rows), len(auth.Rows))
	}
	if !almostEq(got.Rows[2].Amount, 660) {
		t.Errorf("total_vol = %v, want 660", got.Rows[2].Amount)
	}
}
