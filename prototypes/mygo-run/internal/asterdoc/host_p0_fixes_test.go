package asterdoc

import (
	"strings"
	"testing"

	"asterlab-mygo-prototype/internal/theme"
	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/egoist/mygo/ui"
)

func TestHostP0_ExcludedWellPreservesEmptyRole_G005F2(t *testing.T) {
	plateSrc := `---
asterml: "2.1"
title: 排除孔保留原角色回归
---

` + "```asterlab" + `
id: grp-g005f2
kind: group_table
schema: 1
rows:
  - id: ctrl
    name: 对照组
` + "```" + `

` + "```asterlab" + `
id: plate-g005f2
kind: plate
schema: 1
title: 96 孔测试板
format: 96
groups:
  ctrl:
    - A1
    - A2
excluded_wells:
  - A1
` + "```" + `
`
	doc, err := Parse(plateSrc)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	var plate *Plate
	for _, m := range doc.Modules {
		if m.Plate != nil {
			plate = m.Plate
			break
		}
	}
	if plate == nil {
		t.Fatal("expected plate module")
	}
	if got := plate.Roles["A1"]; got != "" {
		t.Fatalf("fixture well A1 should start with empty role, got %q", got)
	}
	excluded := plateExcludedSet(plate)
	if !excluded["A1"] {
		t.Fatal("expected A1 in excludedSet")
	}

	// Verify both inline plate and expanded modal overlay render without overwriting A1 role to "blank".
	v := &View{
		Doc:           doc,
		Mode:          ModeDesign,
		Allowed:       map[string]bool{PermDocumentEdit: true},
		ExpandedPlate: plate.ID,
	}
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		v.plate(plate)
		v.plateOverlay()
	}, 1280, 900)
	tt.Frame()

	// Original plate role map must remain empty; excluded well stays in ExcludedWells.
	if got := plate.Roles["A1"]; got != "" {
		t.Fatalf("inline/overlay render mutated A1 role to %q", got)
	}
	if len(plate.ExcludedWells) != 1 || plate.ExcludedWells[0] != "A1" {
		t.Fatalf("expected A1 to remain in ExcludedWells, got %v", plate.ExcludedWells)
	}
	// Make sure UI does not mislabel A1 as 空白/blank role.
	for _, info := range tt.AccessAll() {
		if strings.Contains(info.Name, "A1") && strings.Contains(strings.ToLower(info.Name), "blank") {
			t.Fatalf("excluded well A1 was mislabeled as blank in accessibility tree: %q", info.Name)
		}
	}
}

func TestHostP0_SeedingPreservesParamsAndPersistsFields_G005A3(t *testing.T) {
	baseInputs := func() map[string]any {
		return map[string]any{
			"source_mode":             "bound",
			"target_cells_per_well":   8000.0,
			"volume_per_well_ul":      150.0,
			"overage_pct":             15.0,
			"dilution_factor":         2.0,
			"chamber_volume_ml":       1e-4,
			"min_viability_warn_pct":  85.0,
			"min_pipette_warn_ul":     1.5,
			"actual_stock_cells_per_ml": 1.2e6,
			"available_stock_volume_ul": 450.0,
		}
	}

	// 1. Signature must react to all 5 newly tracked fields.
	baseData := map[string]any{"plate_ref": "plate-empty", "inputs": baseInputs()}
	baseSig := wave1SeedingDataSig(baseData, baseInputs())
	for _, tc := range []struct {
		key string
		val any
	}{
		{"actual_stock_cells_per_ml", 2.5e6},
		{"available_stock_volume_ul", 600.0},
		{"chamber_volume_ml", 2e-4},
		{"min_viability_warn_pct", 92.0},
		{"min_pipette_warn_ul", 0.5},
	} {
		mut := baseInputs()
		mut[tc.key] = tc.val
		if got := wave1SeedingDataSig(baseData, mut); got == baseSig {
			t.Fatalf("wave1SeedingDataSig did not change when %s changed", tc.key)
		}
	}

	// 2. Bound plate with 0 wells (buildErr != nil) must NOT zero out design params.
	src := `---
asterml: "2.1"
title: 空板接种保参回归
---

` + "```asterlab" + `
id: plate-empty
kind: plate
schema: 1
title: 空 96 孔板
format: 96
groups: {}
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	var lastPatch map[string]any
	v := &View{
		Doc:     doc,
		Mode:    ModeDesign,
		Allowed: map[string]bool{PermDocumentEdit: true},
		OnUpdateModule: func(moduleID string, props map[string]any) {
			lastPatch = props
		},
	}
	calcData := map[string]any{
		"id":        "calc-seed-1",
		"kind":      "calculator",
		"schema":    1,
		"mode":      "seeding",
		"plate_ref": "plate-empty",
		"inputs":    baseInputs(),
	}
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		v.renderWave1SeedingCalculator(tok, "calc-seed-1", "细胞计数与接种", calcData, true)
	}, 1100, 900)
	tt.Frame()

	cached := v.vizSeedingStates["calc-seed-1"]
	if cached == nil || cached.state == nil {
		t.Fatal("expected cached seeding state")
	}
	st := cached.state
	if st.SeedingInput.TargetCellsPerWell != 8000 {
		t.Fatalf("TargetCellsPerWell zeroed/changed: got %v want 8000", st.SeedingInput.TargetCellsPerWell)
	}
	if st.SeedingInput.VolumePerWellUL != 150 {
		t.Fatalf("VolumePerWellUL zeroed/changed: got %v want 150", st.SeedingInput.VolumePerWellUL)
	}
	if st.SeedingInput.ActualStockCellsPerML == nil || *st.SeedingInput.ActualStockCellsPerML != 1.2e6 {
		t.Fatalf("ActualStockCellsPerML not preserved: %v", st.SeedingInput.ActualStockCellsPerML)
	}
	if st.SeedingInput.AvailableStockVolumeUL == nil || *st.SeedingInput.AvailableStockVolumeUL != 450 {
		t.Fatalf("AvailableStockVolumeUL not preserved: %v", st.SeedingInput.AvailableStockVolumeUL)
	}
	if st.CountInput.ChamberVolumeML != 1e-4 {
		t.Fatalf("ChamberVolumeML not preserved: %v", st.CountInput.ChamberVolumeML)
	}
	if st.CountInput.MinViabilityWarnPct != 85 {
		t.Fatalf("MinViabilityWarnPct not preserved: %v", st.CountInput.MinViabilityWarnPct)
	}
	if st.SeedingInput.MinPipetteWarnUL != 1.5 {
		t.Fatalf("MinPipetteWarnUL not preserved: %v", st.SeedingInput.MinPipetteWarnUL)
	}

	// 3. OnChange must persist all 5 fields into patch.inputs.
	st.OnChange()
	inOut, _ := lastPatch["inputs"].(map[string]any)
	if inOut == nil {
		t.Fatalf("expected inputs patch, got %#v", lastPatch)
	}
	for k, want := range map[string]float64{
		"actual_stock_cells_per_ml": 1.2e6,
		"available_stock_volume_ul": 450.0,
		"chamber_volume_ml":         1e-4,
		"min_viability_warn_pct":    85.0,
		"min_pipette_warn_ul":       1.5,
	} {
		got, ok := numericValue(inOut[k])
		if !ok || got != want {
			t.Fatalf("OnChange failed to persist %s: got %#v want %v", k, inOut[k], want)
		}
	}
}

func TestHostP0_SerialDilutionIDSyncReadOnlyAndZH_G005A9_G005A11(t *testing.T) {
	doc, err := Parse("---\ntitle: SD\n---\n")
	if err != nil {
		t.Fatal(err)
	}
	mkData := func(id string, top float64) map[string]any {
		return map[string]any{
			"id":     id,
			"kind":   "calculator",
			"schema": 1,
			"mode":   "serial_dilution",
			"inputs": map[string]any{
				"top_conc":        top,
				"conc_unit":       "µM",
				"dilution_factor": 2.0,
				"steps_count":     4.0,
				"step_volume_ul":  100.0,
				"dead_volume_ul":  0.0,
			},
		}
	}

	d1 := mkData("sd-one", 100)
	d2 := mkData("sd-two", 50)
	v := &View{Doc: doc, Mode: ModeDesign, Allowed: map[string]bool{PermDocumentEdit: true}}
	renderOnce := func() {
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			tok := theme.GetTokens(c.Theme())
			v.renderWave2SerialDilutionCalculator(tok, "sd-one", "梯度一", d1)
			v.renderWave2SerialDilutionCalculator(tok, "sd-two", "梯度二", d2)
		}, 1100, 900)
		tt.Frame()
	}
	renderOnce()

	st1 := v.vizSerialStates["sd-one"]
	st2 := v.vizSerialStates["sd-two"]
	if st1 == nil || st2 == nil {
		t.Fatal("expected two cached serial dilution states")
	}
	if st1.ID != "sd-one" || st2.ID != "sd-two" {
		t.Fatalf("expected isolated IDs sd-one/sd-two, got %q / %q", st1.ID, st2.ID)
	}
	if st1.ReadOnly || st2.ReadOnly {
		t.Fatal("expected editable state in ModeDesign with PermDocumentEdit")
	}

	// Signature change must reuse the same state pointer (SyncFromExternal).
	d1["inputs"].(map[string]any)["top_conc"] = 200.0
	renderOnce()
	if v.vizSerialStates["sd-one"] != st1 {
		t.Fatal("expected SyncFromExternal to preserve SerialDilutionBlockState pointer")
	}
	if st1.TopConc != 200 {
		t.Fatalf("expected TopConc synced to 200, got %v (sig=%q)", st1.TopConc, v.vizSerialSigs["sd-one"])
	}

	// ReadOnly must respect !editableDesign (ModeRun).
	v.Mode = ModeRun
	renderOnce()
	if !st1.ReadOnly {
		t.Fatal("expected serial dilution ReadOnly=true in ModeRun")
	}

	// Invalid TopConc must produce localized Chinese error (no raw English leakage).
	v.Mode = ModeDesign
	d1["inputs"].(map[string]any)["top_conc"] = -5.0
	renderOnce()
	if st1.ValidationErr == "" {
		t.Fatal("expected non-empty validation error for negative TopConc")
	}
	if strings.Contains(st1.ValidationErr, "TopConc") || strings.Contains(st1.ValidationErr, "must be") {
		t.Fatalf("raw English error leaked to UI: %q", st1.ValidationErr)
	}
}

func TestHostP0_CentrifugePreflightHardBlocksRotorLimits_G005A8(t *testing.T) {
	mkDoc := func(in map[string]any) *Document {
		mod := coreasterdoc.Module{
			ID:     "cent-1",
			Kind:   "calculator",
			Schema: 1,
			Data: map[string]any{
				"id":     "cent-1",
				"kind":   "calculator",
				"schema": 1,
				"title":  "微量离心",
				"mode":   "formula",
				"inputs": in,
			},
		}
		return &Document{Modules: []Module{mod}}
	}

	// 1. Safe within both ceilings.
	err := validateWave6RunPreflight(mkDoc(map[string]any{
		"calc_preset":   "centrifuge",
		"conv_mode":     "rpm_to_rcf",
		"r_mm":          85.0,
		"rpm":           10000.0,
		"max_rotor_rpm": 15000.0,
		"max_rotor_rcf": 20000.0,
	}))
	if err != nil {
		t.Fatalf("expected safe centrifuge run to pass preflight, got: %v", err)
	}

	// 2. Exceeds RPM ceiling only.
	err = validateWave6RunPreflight(mkDoc(map[string]any{
		"calc_preset":   "centrifuge",
		"conv_mode":     "rpm_to_rcf",
		"r_mm":          85.0,
		"rpm":           16000.0,
		"max_rotor_rpm": 15000.0,
	}))
	if err == nil || !strings.Contains(err.Error(), "RPM") {
		t.Fatalf("expected RPM ceiling preflight block, got: %v", err)
	}

	// 3. Exceeds RCF ceiling only.
	err = validateWave6RunPreflight(mkDoc(map[string]any{
		"calc_preset":   "centrifuge",
		"conv_mode":     "rcf_to_rpm",
		"r_mm":          85.0,
		"rcf":           25000.0,
		"max_rotor_rcf": 20000.0,
	}))
	if err == nil || !strings.Contains(err.Error(), "×g") {
		t.Fatalf("expected RCF ceiling preflight block, got: %v", err)
	}

	// 4. Exceeds BOTH RPM and RCF ceilings -> must report both.
	err = validateWave6RunPreflight(mkDoc(map[string]any{
		"calc_preset":   "centrifuge",
		"conv_mode":     "rpm_to_rcf",
		"r_mm":          85.0,
		"rpm":           16000.0,
		"max_rotor_rpm": 15000.0,
		"max_rotor_rcf": 20000.0,
	}))
	if err == nil || !strings.Contains(err.Error(), "RPM") || !strings.Contains(err.Error(), "×g") {
		t.Fatalf("expected both RPM and RCF violations reported, got: %v", err)
	}
}

func TestHostP0_Wave6CacheDisposedWithView_G005A10(t *testing.T) {
	v := &View{}
	c1 := getWave6Cache(v)
	if c1 == nil || v.wave6Cache != c1 {
		t.Fatal("expected getWave6Cache to allocate cache on View")
	}
	c1.centrifuge["cent-1"] = &cachedCentrifugeState{sig: "x"}
	c2 := getWave6Cache(v)
	if c2 != c1 {
		t.Fatal("expected getWave6Cache to reuse View cache")
	}
	v.Dispose()
	if v.wave6Cache != nil {
		t.Fatal("expected Dispose() to clear View.wave6Cache")
	}
}
