package asterdoc

import (
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func TestDeterministicPlateLayoutEngineAndMultiPlateSpillover(t *testing.T) {
	// 1. Default sequential row-major (NO edge blank unless requested, NO randomization)
	planRow := ComputePlateLayout(PlateLayoutSpec{
		Format:    12,
		Direction: LayoutRowMajor,
		EdgeBlank: false,
		Groups: []PlateLayoutGroupSpec{
			{ID: "g1", Name: "3% GelMA", Role: "treatment", Replicates: 3},
			{ID: "g2", Name: "5% GelMA", Role: "treatment", Replicates: 3},
			{ID: "g3", Name: "7% GelMA", Role: "treatment", Replicates: 3},
		},
	})
	if len(planRow.Plates) != 1 || planRow.Plates[0].SampleWells != 9 || planRow.Plates[0].BlankWells != 0 {
		t.Fatalf("unexpected row-major plan: %+v", planRow)
	}
	if strings.Join(planRow.Plates[0].Groups["g1"], ",") != "A1,A2,A3" {
		t.Fatalf("expected g1 on A1,A2,A3, got %v", planRow.Plates[0].Groups["g1"])
	}

	// 2. Column-major (8-channel pipette friendly)
	planCol := ComputePlateLayout(PlateLayoutSpec{
		Format:    12,
		Direction: LayoutColMajor,
		EdgeBlank: false,
		Groups: []PlateLayoutGroupSpec{
			{ID: "g1", Name: "组1", Role: "treatment", Replicates: 3},
			{ID: "g2", Name: "组2", Role: "treatment", Replicates: 3},
		},
	})
	if strings.Join(planCol.Plates[0].Groups["g1"], ",") != "A1,B1,C1" || strings.Join(planCol.Plates[0].Groups["g2"], ",") != "A2,B2,C2" {
		t.Fatalf("expected col-major A1,B1,C1 & A2,B2,C2, got %+v", planCol.Plates[0].Groups)
	}

	// 3. 12-well smart edge-blank (right column A4,B4,C4 -> 9 usable wells A1-C3)
	plan12Edge := ComputePlateLayout(PlateLayoutSpec{
		Format:       12,
		Direction:    LayoutRowMajor,
		EdgeBlank:    true,
		BlankGroupID: "g_pbs",
		Groups: []PlateLayoutGroupSpec{
			{ID: "g1", Name: "3%", Role: "treatment", Replicates: 3},
			{ID: "g2", Name: "5%", Role: "treatment", Replicates: 3},
			{ID: "g3", Name: "7%", Role: "treatment", Replicates: 3},
		},
	})
	if len(plan12Edge.Plates) != 1 || plan12Edge.Plates[0].SampleWells != 9 || plan12Edge.Plates[0].EdgePBSWells != 3 || plan12Edge.Plates[0].BlankWells != 0 {
		t.Fatalf("expected 12-well edge guard = 9 sample / 3 edge_pbs / 0 blank, got %+v", plan12Edge.Plates[0])
	}
	if plan12Edge.Plates[0].Roles["A4"] != "edge_pbs" || plan12Edge.Plates[0].Roles["C4"] != "edge_pbs" {
		t.Fatalf("expected col 4 marked edge_pbs on 12-well plate, got %+v", plan12Edge.Plates[0].Roles)
	}

	// 4. Multi-Plate Auto-Spillover: 96-well plate with outer-ring edge-blank has 60 usable inner wells;
	// requesting 72 experimental wells MUST cleanly spill into 2 plates (60 + 12) with ZERO silent drop!
	var bigGroups []PlateLayoutGroupSpec
	for i := 1; i <= 12; i++ {
		bigGroups = append(bigGroups, PlateLayoutGroupSpec{
			ID: "g" + string(rune('a'+i-1)), Name: "Group", Role: "treatment", Replicates: 6,
		})
	}
	planMulti := ComputePlateLayout(PlateLayoutSpec{
		Format:       96,
		Direction:    LayoutRowMajor,
		EdgeBlank:    true,
		BlankGroupID: "g_edge",
		Groups:       bigGroups,
	})
	if len(planMulti.Plates) != 2 {
		t.Fatalf("expected 72 wells on edge-guarded 96-well plate to spill into 2 plates, got %d", len(planMulti.Plates))
	}
	if planMulti.Plates[0].SampleWells != 60 || planMulti.Plates[1].SampleWells != 12 {
		t.Fatalf("expected 60 + 12 sample wells across 2 plates, got %d + %d",
			planMulti.Plates[0].SampleWells, planMulti.Plates[1].SampleWells)
	}
}

func TestSciUnitExcludedWellsAndBlankSubtractedReadoutSummary(t *testing.T) {
	src := `---
asterml: "2.1"
title: SciUnit 全链消费实测
---

## 1.1 实验设计

` + "```asterlab" + `
id: gt-u
kind: group_table
schema: 1
title: 分组
rows:
  - id: g_ctrl
    name: Control
    role: control
    technical_repeats: 3
  - id: g_drug
    name: Drug 10uM
    role: treatment
    technical_repeats: 3
  - id: g_blk
    name: Blank
    role: control
    technical_repeats: 2
` + "```" + `

` + "```asterlab" + `
id: plate-u1
kind: plate
schema: 1
title: 板 1
format: 12
groups:
  g_ctrl: [A1, A2, A3]
  g_drug: [B1, B2, B3]
  g_blk: [C1, C2]
roles:
  C1: blank
  C2: blank
excluded_wells: [B2]
` + "```" + `

` + "```asterlab" + `
id: plate-u2
kind: plate
schema: 1
title: 板 2
format: 12
groups:
  g_ctrl: [A1, A2]
` + "```" + `

` + "```asterlab" + `
id: calc-scoped
kind: calculator
schema: 1
title: 多板联动计算
mode: formula
rows:
  - key: N_u1
    label: 板1有效孔(自动剔除2空白+1异常B2=5孔)
    kind: input
    value: "@plate.plate-u1.sample_wells"
    unit: 孔
  - key: N_all
    label: 全部板有效孔合计(5+2=7孔)
    kind: input
    value: "@plate.all_sample_wells"
    unit: 孔
  - key: V_tot
    label: 总预混体积
    kind: formula
    formula: 'N_{all} \times 100'
    unit: uL
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	g := BuildSciGraph(doc)
	p1 := g.ContainerByID("plate-u1")
	if p1 == nil || p1.SampleWells != 5 || p1.BlankWells != 2 || p1.ExcludedWells != 1 {
		t.Fatalf("expected plate-u1 = 5 sample / 2 blank / 1 excluded, got %+v", p1)
	}
	if g.AllSampleWells() != 7 {
		t.Fatalf("expected AllSampleWells=7 (5+2), got %d", g.AllSampleWells())
	}

	// Verify scoped multi-plate calculator refs
	res := EvalCalculatorWithActuals(doc, doc.Modules[3].Data, nil)
	if res.Err != nil || res.Rows[len(res.Rows)-1].Amount != 700 {
		t.Fatalf("expected 7*100=700 uL from @plate.all_sample_wells, got %+v (err=%v)", res.Rows, res.Err)
	}

	// Verify SciUnit consumption for plate readout aggregation (skips excluded B2, subtracts Blank mean=0.10!)
	readings := map[string]float64{
		"A1": 1.00, "A2": 1.10, "A3": 1.20, // Control mean = 1.10, corr = 1.00 (n=3)
		"B1": 0.50, "B2": 9.99, "B3": 0.70, // B2 is EXCLUDED -> Drug mean = 0.60, corr = 0.50 (n=2)!
		"C1": 0.08, "C2": 0.12, // Blank mean = 0.10
	}
	bMean, hasB, stats := g.SummarizeWellReadings("plate-u1", readings)
	if !hasB || math.Abs(bMean-0.10) > 1e-4 {
		t.Fatalf("expected blank mean 0.10, got %v (has=%v)", bMean, hasB)
	}
	foundDrug := false
	for _, st := range stats {
		if st.GroupID == "g_drug" {
			foundDrug = true
			if st.Count != 2 || math.Abs(st.Mean-0.60) > 1e-3 || math.Abs(st.CorrMean-0.50) > 1e-3 {
				t.Fatalf("expected g_drug (excluding B2=9.99) n=2 mean=0.60 corr=0.50, got %+v", st)
			}
		}
	}
	if !foundDrug {
		t.Fatalf("missing g_drug in stats: %+v", stats)
	}
}

func TestPhysicalC1GreaterThanC2GuardCuresWorkingConcTrap(t *testing.T) {
	src := `---
asterml: "2.1"
title: 物理守恒护栏测试
---

## 试剂与耗材
- VEGF 母液 100 ug/mL（-80°C 保存）
- 本实验培养体系中 VEGF 工作浓度 10 ng/mL

## 1.2 实验步骤
#@ 加药处理
- 将 VEGF 母液稀释至 50 ng/mL 工作液，终体积 5 mL
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	off := strings.Index(src, "将 VEGF 母液稀释至")
	sugs := AnalyzeLabSentenceWithContext(doc, "- 将 VEGF 母液稀释至 50 ng/mL 工作液，终体积 5 mL", off, nil)
	if len(sugs) != 1 || !strings.Contains(sugs[0].Summary, "2.5 µL") {
		t.Fatalf("expected C1>C2 guard to inherit 100 ug/mL stock -> 2.5 uL (NOT working conc 10 ng/mL!), got %+v", sugs)
	}
}

func TestV020CrossCalculatorDimensionalConversionAndMismatchBlock(t *testing.T) {
	src := `---
asterml: "2.1"
title: 跨计算器物理量纲换算与拦截测试
---

` + "```asterlab" + `
id: calc-vol-ul
kind: calculator
schema: 1
title: 1. 总体积（uL 输出）
mode: formula
rows:
  - key: N
    label: 孔数
    kind: input
    value: 9
    unit: 孔
  - key: V_well
    label: 单孔体积
    kind: input
    value: 500
    unit: uL
  - key: V_tot
    label: 总体积
    kind: formula
    formula: 'N \times V_{well} \times 1.2'
    unit: uL
` + "```" + `

` + "```asterlab" + `
id: calc-mass-ml
kind: calculator
schema: 1
title: 2. 跨单位自动换算（uL -> mL）
mode: formula
rows:
  - key: V_ml
    label: 总体积（mL 接收 uL）
    kind: input
    value: "@calc.calc-vol-ul.V_tot"
    unit: mL
  - key: C_w
    label: 质量分数
    kind: input
    value: 5
    unit: "% w/v"
  - key: m_gelma
    label: 需称冻干粉
    kind: formula
    formula: 'C_{w} \times V_{ml} \times 10'
    unit: mg
` + "```" + `

` + "```asterlab" + `
id: calc-bad-dim
kind: calculator
schema: 1
title: 3. 跨量纲非法引用（m_gelma mg -> mL）
mode: formula
rows:
  - key: V_bad
    label: 错误把质量 mg 当作 mL
    kind: input
    value: "@calc.calc-mass-ml.m_gelma"
    unit: mL
  - key: out
    label: 应被阻断
    kind: formula
    formula: 'V_{bad} \times 2'
    unit: mL
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	// 1) Downstream calc-mass-ml should auto-convert 5400 uL -> 5.4 mL -> 5 * 5.4 * 10 = 270 mg!
	res2 := EvalCalculatorWithActuals(doc, doc.Modules[1].Data, nil)
	if res2.Err != nil {
		t.Fatalf("expected uL->mL auto-conversion to succeed, got err: %v", res2.Err)
	}
	if math.Abs(res2.Rows[0].Amount-5.4) > 1e-4 {
		t.Fatalf("expected V_ml auto-converted from 5400 uL to 5.4 mL, got %v", res2.Rows[0].Amount)
	}
	if math.Abs(res2.Rows[2].Amount-270.0) > 1e-3 {
		t.Fatalf("expected m_gelma = 270 mg, got %v", res2.Rows[2].Amount)
	}
	if !strings.Contains(res2.Rows[0].Note, "5400") || !strings.Contains(res2.Rows[0].Note, "5.4") {
		t.Fatalf("expected conversion trace note on V_ml, got %q", res2.Rows[0].Note)
	}

	// 2) Cross-dimension mismatch (mg -> mL) MUST hard-fail instead of silently multiplying 270 * 2!
	res3 := EvalCalculatorWithActuals(doc, doc.Modules[2].Data, nil)
	if res3.Err == nil || !strings.Contains(res3.Err.Error(), "量纲不兼容") {
		t.Fatalf("expected hard dimensional mismatch error for mg -> mL, got res=%+v err=%v", res3, res3.Err)
	}
}

func TestV020CrossDimensionDilutionRequiresMWGuard(t *testing.T) {
	// Case A: Stock is 1 mg/mL (NO MW) and target is 10 uM -> MUST NOT silently divide; MUST flag missing MW!
	srcNoMW := `---
asterml: "2.1"
title: 跨量纲稀释无 MW 测试
---

## 试剂
- DrugX 母液 1 mg/mL

## 步骤
#@ 加药
- 将 DrugX 稀释至 10 uM，终体积 10 mL
`
	docA, err := Parse(srcNoMW)
	if err != nil {
		t.Fatal(err)
	}
	offA := strings.Index(srcNoMW, "将 DrugX 稀释至")
	sugsA := AnalyzeLabSentenceWithContext(docA, "- 将 DrugX 稀释至 10 uM，终体积 10 mL", offA, nil)
	if len(sugsA) != 1 {
		t.Fatalf("expected 1 suggestion, got %+v", sugsA)
	}
	hasMWMissing := false
	for _, m := range sugsA[0].MissingSlots {
		if strings.Contains(m, "MW") || strings.Contains(m, "分子量") {
			hasMWMissing = true
		}
	}
	if !hasMWMissing {
		t.Fatalf("expected missing MW guard when crossing mg/mL -> uM without MW, got %+v", sugsA[0])
	}

	// Case B: Stock is 1 mg/mL WITH MW=500 -> 1 mg/mL = 2000 uM -> 2000 uM -> 10 uM in 10 mL => V1 = 50 uL!
	srcWithMW := `---
asterml: "2.1"
title: 跨量纲稀释含 MW 测试
---

## 试剂
- DrugX 母液 1 mg/mL (MW=500)

## 步骤
#@ 加药
- 将 DrugX 稀释至 10 uM，终体积 10 mL
`
	docB, err := Parse(srcWithMW)
	if err != nil {
		t.Fatal(err)
	}
	offB := strings.Index(srcWithMW, "将 DrugX 稀释至")
	sugsB := AnalyzeLabSentenceWithContext(docB, "- 将 DrugX 稀释至 10 uM，终体积 10 mL", offB, nil)
	if len(sugsB) != 1 || !strings.Contains(sugsB[0].Summary, "50 µL") {
		t.Fatalf("expected MW=500 cross-dimension dilution (1 mg/mL = 2000 uM -> 10 uM, 10 mL => 50 uL), got %+v", sugsB)
	}
}

func TestV020UnassignedEmptyPlateRefusesSilentFormatFallback(t *testing.T) {
	src := `---
asterml: "2.1"
title: 未分配空板禁静默回退测试
---

` + "```asterlab" + `
id: plate-empty-96
kind: plate
schema: 1
title: 尚未框选分组的 96 孔板
format: 96
groups: {}
` + "```" + `

` + "```asterlab" + `
id: calc-mm
kind: calculator
schema: 1
title: 预混液计算
mode: formula
rows:
  - key: N
    label: 有效实验孔
    kind: input
    value: "@plate.sample_wells"
    unit: 孔
  - key: V_tot
    label: 总需求体积
    kind: formula
    formula: 'N \times 100'
    unit: uL
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	g := BuildSciGraph(doc)
	pl := g.PrimaryPlate()
	if pl == nil || pl.Assigned || pl.SampleWells != 0 {
		t.Fatalf("expected unassigned empty plate (Assigned=false, SampleWells=0), got %+v", pl)
	}
	res := EvalCalculatorWithActuals(doc, doc.Modules[1].Data, nil)
	if res.Err == nil || !strings.Contains(res.Err.Error(), "尚未分配") {
		t.Fatalf("expected actionable error for unassigned plate instead of silent 96-well fallback, got res=%+v err=%v", res, res.Err)
	}
}

func TestV020RelayoutBlockedWhenPlateHasRecordedData(t *testing.T) {
	src := `---
asterml: "2.1"
title: 已录数据孔板防重排锁测试
---

` + "```asterlab" + `
id: gt-rec
kind: group_table
schema: 1
rows:
  - id: g_ctrl
    name: Control
    role: control
  - id: g_drug
    name: Drug
    role: treatment
` + "```" + `

` + "```asterlab" + `
id: plate-recorded
kind: plate
schema: 1
title: 已录读数孔板
format: 12
groups:
  g_ctrl: [A1, A2, A3]
  g_drug: [B1, B2, B3]
` + "```" + `

` + "```asterlab" + `
id: dt-readout
kind: data_table
schema: 1
title: OD450 读数
container_ref: plate-recorded
columns:
  - key: well
    label: 孔位
    value_kind: text
  - key: value
    label: OD450
    value_kind: number
rows:
  - well: A1
    value: 1.05
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	p := doc.Modules[1].Plate
	if hasData, reason := PlateHasRecordedData(doc, p); !hasData || !strings.Contains(reason, "数据表") {
		t.Fatalf("expected PlateHasRecordedData=true due to data_table reading, got (%v, %q)", hasData, reason)
	}
	if _, _, _, err := RelayoutExistingPlate(doc, p, LayoutColMajor, false); err == nil || !strings.Contains(err.Error(), "已锁定孔位") {
		t.Fatalf("expected RelayoutExistingPlate to block silently re-mapping recorded plate, got err=%v", err)
	}
}

func TestPlateBlankSerialGradientAndTwoDimReplicates(t *testing.T) {
	src := `---
title: 空白板梯形稀释测试
---

` + "```asterlab" + `
kind: plate
id: plate-blank
schema: 1
format: 96
topology: plate
groups: {}
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	v := &View{
		Doc:         doc,
		Mode:        ModeDesign,
		UnifiedLive: true,
		Allowed:     map[string]bool{PermDocumentEdit: true},
	}
	v.OnUpdateModule = func(id string, props map[string]any) {
		if _, err := doc.UpdateModule(id, props); err != nil {
			t.Fatalf("UpdateModule(%s) failed: %v", id, err)
		}
	}

	// Simulate user selecting B3:H4 (7 rows x 2 cols), picking ÷2按列 with start 10 uM
	var sel []string
	for r := 1; r <= 7; r++ {
		for col := 3; col <= 4; col++ {
			sel = append(sel, rowLabel(r)+string(rune('0'+col)))
		}
	}
	v.plateSelections = map[string][]string{"plate-blank": sel}
	*v.ensureWidgetDraft("pl_s:plate-blank", "100") = "10"
	*v.ensureWidgetDraft("pl_u:plate-blank", "uM") = "uM"
	*v.ensureWidgetDraft("pl_f:plate-blank", "2") = "2"
	*v.ensureWidgetDraft("pl_op:plate-blank", "/") = "/"
	*v.ensureWidgetDraft("pl_dir:plate-blank", "row") = "col"

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		v.Render()
	}, 1100, 820)
	tt.Frame()
	if err := tt.Click("梯度稀释"); err != nil {
		t.Fatalf("click 梯度稀释 popover trigger: %v", err)
	}
	tt.Frame()
	if err := tt.Click("生成梯度"); err != nil {
		t.Fatalf("click 生成梯度: %v", err)
	}
	tt.Frame()

	p := doc.Modules[0].Plate
	if len(p.Groups) != 0 {
		t.Fatalf("expected groups to stay empty on blank plate serial write, got %+v", p.Groups)
	}
	if len(p.Layers["浓度梯度"]) != 14 {
		t.Fatalf("expected 14 wells in 浓度梯度 layer on blank plate, got %+v", p.Layers)
	}
	if p.Layers["浓度梯度"]["B3"] != "10 uM" || p.Layers["浓度梯度"]["B4"] != "10 uM" ||
		p.Layers["浓度梯度"]["C3"] != "5 uM" || p.Layers["浓度梯度"]["C4"] != "5 uM" ||
		p.Layers["浓度梯度"]["D3"] != "2.5 uM" || p.Layers["浓度梯度"]["D4"] != "2.5 uM" ||
		p.Layers["浓度梯度"]["H3"] != "0.1563 uM" || p.Layers["浓度梯度"]["H4"] != "0.1563 uM" {
		t.Fatalf("unexpected 2D column-wise serial dilution values: %+v", p.Layers["浓度梯度"])
	}
}

func TestPinnedWellSampleIdentitiesPreservedAcrossAutoFillAndRelayout(t *testing.T) {
	src := `---
title: Pinned Sample Identity Preservation
---

` + "```asterlab" + `
kind: group_table
id: grp-1
schema: 1
rows:
  - id: ctrl
    name: Control
    role: control
    independent_n: 2
    technical_repeats: 3
  - id: blank
    name: Blank
    role: blank
    independent_n: 1
    technical_repeats: 3
` + "```" + `

` + "```asterlab" + `
kind: plate
id: plate-1
schema: 1
format: 96
groups:
  ctrl: [B2, B3]
  blank: [H10, H11, H12]
samples:
  B2: ctrl-custom-donor-A
  B3: ctrl-custom-donor-A
  H10: media-blank-1
  H11: media-blank-1
  H12: media-blank-1
replicates:
  B2: 1
  B3: 2
  H10: 1
  H11: 2
  H12: 3
roles:
  B2: vehicle
  B3: vehicle
  H10: blank
  H11: blank
  H12: blank
pinned_wells: [B2, B3, H10, H11, H12]
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	p := doc.Modules[1].Plate
	geom, _ := geometryForPlate(p.Format, p.Topology, p.Rows, p.Columns)
	patch, diff := distributeDocGroupsIntoPlate(doc, p, geom)
	if diff == nil || len(diff.PreservedPinned) != 5 {
		t.Fatalf("expected 5 preserved pinned wells in diff, got %+v", diff)
	}
	samples := patch["samples"].(map[string]string)
	reps := patch["replicates"].(map[string]int)
	roles := patch["roles"].(map[string]string)
	if samples["B2"] != "ctrl-custom-donor-A" || samples["B3"] != "ctrl-custom-donor-A" || reps["B2"] != 1 || reps["B3"] != 2 || roles["B2"] != "vehicle" {
		t.Fatalf("pinned ctrl custom sample/replicate/role clobbered by distributeDocGroupsIntoPlate: samples=%v reps=%v roles=%v", samples, reps, roles)
	}
	if samples["H10"] != "media-blank-1" || reps["H12"] != 3 || roles["H10"] != "blank" {
		t.Fatalf("pinned blank custom sample/replicate/role clobbered: samples=%v reps=%v roles=%v", samples, reps, roles)
	}

	updatedSrc, err := doc.UpdateModule("plate-1", patch)
	if err != nil {
		t.Fatal(err)
	}
	doc2, _ := Parse(updatedSrc)
	p2 := doc2.Modules[1].Plate
	if _, _, err := RelayoutExistingPlateWithDiff(doc2, p2, LayoutColMajor, true); err == nil || !strings.Contains(err.Error(), "已锁定孔位") {
		t.Fatalf("expected RelayoutExistingPlateWithDiff to protect plate with recorded samples, got err=%v", err)
	}

	// On a pinned plate without recorded sample IDs, RelayoutExistingPlateWithDiff preserves all 5 pins
	noSamplesSrc := strings.Replace(src, "samples:\n  B2: ctrl-custom-donor-A\n  B3: ctrl-custom-donor-A\n  H10: media-blank-1\n  H11: media-blank-1\n  H12: media-blank-1\nreplicates:\n  B2: 1\n  B3: 2\n  H10: 1\n  H11: 2\n  H12: 3\n", "", 1)
	docNoS, err := Parse(noSamplesSrc)
	if err != nil {
		t.Fatal(err)
	}
	pNoS := docNoS.Modules[1].Plate
	relPatch, relDiff, err := RelayoutExistingPlateWithDiff(docNoS, pNoS, LayoutColMajor, true)
	if err != nil {
		t.Fatalf("RelayoutExistingPlateWithDiff failed: %v", err)
	}
	if relDiff == nil || len(relDiff.PreservedPinned) != 5 {
		t.Fatalf("expected 5 preserved pinned wells after relayout, got %+v", relDiff)
	}
	rRoles := relPatch["roles"].(map[string]string)
	if rRoles["B2"] != "vehicle" || rRoles["H10"] != "blank" {
		t.Fatalf("pinned roles clobbered by RelayoutExistingPlateWithDiff: %v", rRoles)
	}

	// Stale Diff guard: if document mutates after preview hash was captured, ApplyStagedPlateLayoutPatch MUST fail!
	baseHash := SourceSHA256Hex(noSamplesSrc)
	docFresh, _ := Parse(noSamplesSrc)
	mutatedSrc, err := docNoS.UpdateModule("grp-1", map[string]any{"title": "Modified After Diff"})
	if err != nil {
		t.Fatal(err)
	}
	docMutated, err := Parse(mutatedSrc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyStagedPlateLayoutPatch(docMutated, "plate-1", baseHash, relPatch); err == nil || !strings.Contains(err.Error(), "已过期") {
		t.Fatalf("expected stale diff error when document changed after preview, got err=%v", err)
	}
	if _, err := ApplyStagedPlateLayoutPatch(docFresh, "plate-1", baseHash, relPatch); err != nil {
		t.Fatalf("expected matching baseHash diff patch to succeed, got %v", err)
	}
}

func TestPinnedUnitCompletionAndDiagnosticRegression(t *testing.T) {
	p := &Plate{
		Groups:      map[string][]string{"g-1": {"B2", "B3", "B4", "B5", "B6", "B7"}},
		Samples:     map[string]string{"B2": "g-1-1", "B3": "g-1-1"},
		Replicates:  map[string]int{"B2": 1, "B3": 2},
		PinnedWells: []string{"B2", "B3"},
	}
	resGroups := map[string][]string{"g-1": {"B2", "B3", "B4", "B5", "B6", "B7"}}
	samples, reps := preservePinnedAndAssignSampleIDs(p, []GroupInfo{{ID: "g-1", Name: "Control", IndependentN: 2, TechnicalRepeats: 3}}, resGroups)
	if samples["B4"] != "g-1-1" || reps["B4"] != 3 {
		t.Fatalf("B4 should complete g-1-1 rep3, got samples=%+v reps=%+v", samples, reps)
	}
	for i, w := range []string{"B5", "B6", "B7"} {
		if samples[w] != "g-1-2" || reps[w] != i+1 {
			t.Fatalf("%s should be g-1-2 rep%d, got samples=%+v reps=%+v", w, i+1, samples, reps)
		}
	}
	counts := map[string]int{}
	for _, sid := range samples {
		counts[sid]++
	}
	if len(counts) != 2 || counts["g-1-1"] != 3 || counts["g-1-2"] != 3 {
		t.Fatalf("expected exactly {g-1-1:3, g-1-2:3}, got %+v", counts)
	}
	// Custom pinned donor trace
	pc := &Plate{
		Groups:      map[string][]string{"ctrl": {"B2", "B3", "B4", "B5", "B6", "B7"}},
		Samples:     map[string]string{"B2": "ctrl-custom-donor-A", "B3": "ctrl-custom-donor-A"},
		Replicates:  map[string]int{"B2": 1, "B3": 2},
		PinnedWells: []string{"B2", "B3"},
	}
	sc, rc := preservePinnedAndAssignSampleIDs(pc, []GroupInfo{{ID: "ctrl", Name: "Control", IndependentN: 2, TechnicalRepeats: 3}}, map[string][]string{"ctrl": {"B2", "B3", "B4", "B5", "B6", "B7"}})
	if sc["B2"] != "ctrl-custom-donor-A" || rc["B2"] != 1 || sc["B4"] != "ctrl-custom-donor-A" || rc["B4"] != 3 || sc["B5"] != "ctrl-1" || repsB7(rc) != 3 {
		t.Fatalf("custom pinned trace broken: samples=%+v reps=%+v", sc, rc)
	}
	// Diagnostics: clean fixture has zero SCI-UNIT-*, broken fixture triggers 01/02/03.
	mkSrc := func(samplesYAML, repsYAML string) string {
		return "```asterlab\nkind: group_table\nid: grp-1\nschema: 1\nrows:\n  - id: g-1\n    name: Control\n    role: control\n    independent_n: 2\n    technical_repeats: 3\n```\n\n```asterlab\nkind: plate\nid: plate-1\nschema: 1\nformat: 96\ngroups:\n  g-1: [B2, B3, B4, B5, B6, B7]\n" + samplesYAML + repsYAML + "```\n"
	}
	cleanSrc := mkSrc("samples:\n  B2: g-1-1\n  B3: g-1-1\n  B4: g-1-1\n  B5: g-1-2\n  B6: g-1-2\n  B7: g-1-2\n", "replicates:\n  B2: 1\n  B3: 2\n  B4: 3\n  B5: 1\n  B6: 2\n  B7: 3\n")
	cleanDoc, err := Parse(cleanSrc)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range DiagnoseDocument(cleanDoc, nil) {
		if strings.HasPrefix(d.Code, "SCI-UNIT-") {
			t.Fatalf("clean fixture should have zero SCI-UNIT diagnostics, got %+v (%s)", d, d.Summary)
		}
	}
	brokenSrc := mkSrc("samples:\n  B2: g-1\n  B3: g-1\n  B4: g-1-1\n  B5: g-1-1\n  B6: g-1-1\n  B7: g-1-2\n", "replicates:\n  B2: 1\n  B3: 2\n  B4: 1\n  B5: 2\n  B6: 3\n  B7: 1\n")
	brokenDoc, err := Parse(brokenSrc)
	if err != nil {
		t.Fatal(err)
	}
	codes := map[string]bool{}
	for _, d := range DiagnoseDocument(brokenDoc, nil) {
		codes[d.Code] = true
	}
	for _, code := range []string{"SCI-UNIT-01", "SCI-UNIT-02", "SCI-UNIT-03"} {
		if !codes[code] {
			t.Fatalf("broken fixture should trigger %s, got codes=%+v", code, codes)
		}
	}
}

func repsB7(m map[string]int) int { return m["B7"] }
