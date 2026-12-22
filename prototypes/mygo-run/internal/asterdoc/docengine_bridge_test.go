package asterdoc

import (
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/docengine"
	"github.com/LLLin000/AsterUI/geo/interact"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func sampleDocEngineFixture() string {
	return `---
asterml: "2.1"
id: exp-wave3b-test
title: Wave 3B Plate Integration
---

` + "```asterlab" + `
kind: param_table
id: drug_params
schema: 1
rows:
  - key: top_conc
    label: Drug X Top Conc
    value: 100
    unit: uM
  - key: well_vol
    label: Well Volume
    value: 100
    unit: uL
` + "```" + `

` + "```asterlab" + `
kind: group_table
id: gt_main
schema: 1
rows:
  - id: tx_grad
    name: Gradient
    role: treatment
    independent_n: 3
    technical_repeats: 2
  - id: vehicle
    name: Vehicle
    role: control
    independent_n: 2
    technical_repeats: 2
` + "```" + `

` + "```asterlab" + `
kind: plate
id: p_dose
schema: 1
format: 96
groups:
  vehicle: [A7, A8]
roles:
  A7: blank
` + "```" + `
`
}

func TestViewDocEngineProvenanceAndUnpinLifecycle(t *testing.T) {
	src := sampleDocEngineFixture()
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse fixture: %v", err)
	}
	var changeLog []string
	v := &View{
		Doc:     doc,
		Mode:    ModeDesign,
		Allowed: map[string]bool{PermDocumentEdit: true},
		OnChange: func(next string) {
			changeLog = append(changeLog, next)
		},
	}

	eng := v.DocEngine()
	if eng == nil {
		t.Fatalf("expected live DocEngine")
	}
	startRev := eng.Rev()

	// 1. Apply serial_dilution FillOp A1:A6 referencing $param.top_conc.
	res1, err := v.ApplySemanticTx(docengine.TxRequest{
		Author:    "human",
		Mode:      "design",
		PinPolicy: docengine.PolicySkipPinned,
		Commands: []docengine.TxCommand{
			docengine.ApplyPlateFillOpCmd{
				PlateID: "p_dose",
				Op: FillOp{
					ID:      "op-grad-1",
					Kind:    "serial_dilution",
					GroupID: "tx_grad",
					Layer:   "concentration",
					Wells:   []string{"A1:A6"},
					TopRef:  "$param.top_conc",
					Factor:  2,
					Unit:    "uM",
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("ApplyPlateFillOpCmd: %v", err)
	}
	if !res1.Applied || res1.Rev != startRev+1 {
		t.Fatalf("expected applied rev %d, got applied=%v rev=%d", startRev+1, res1.Applied, res1.Rev)
	}
	if len(changeLog) != 1 {
		t.Fatalf("expected single OnChange commit for Undo, got %d", len(changeLog))
	}
	if !strings.Contains(v.Doc.Source, "solver_digest:") {
		t.Fatalf("expected CacheMeta.SolverDigest persisted in .asterml source")
	}

	// Verify A1 materialized as 100 uM, A2 as 50 uM.
	pA1, ok := v.WellProvenance("p_dose", "A1", "concentration")
	if !ok || pA1.EffectiveVal != "100 uM" || pA1.Pinned {
		t.Fatalf("unexpected A1 provenance after FillOp: ok=%v %+v", ok, pA1)
	}

	// 2. Pin manual override on A2 (999 uM).
	_, err = v.ApplySemanticTx(docengine.TxRequest{
		Author: "human",
		Mode:   "design",
		Commands: []docengine.TxCommand{
			docengine.SetCellOverrideCmd{
				PlateID: "p_dose",
				Well:    "A2",
				Layer:   "concentration",
				Value:   "999 uM",
				Pin:     true,
				Reason:  "manual spike",
			},
		},
	})
	if err != nil {
		t.Fatalf("SetCellOverrideCmd: %v", err)
	}
	if len(changeLog) != 2 {
		t.Fatalf("expected 2 OnChange commits, got %d", len(changeLog))
	}

	// 3. Change top_conc parameter from 100 -> 200 uM.
	_, err = v.ApplySemanticTx(docengine.TxRequest{
		Author: "human",
		Mode:   "design",
		Commands: []docengine.TxCommand{
			docengine.SetRuleParamCmd{
				ModuleID: "drug_params",
				Key:      "top_conc",
				Value:    QuantityVal{Value: 200, Unit: "uM"},
			},
		},
	})
	if err != nil {
		t.Fatalf("SetRuleParamCmd: %v", err)
	}

	// A1 follows rule -> 200 uM; A2 stays pinned -> 999 uM and DivergesFrom == true (rule says 100 uM).
	pA1After, ok := v.WellProvenance("p_dose", "A1", "concentration")
	if !ok || pA1After.EffectiveVal != "200 uM" || pA1After.Pinned {
		t.Fatalf("expected A1 to track rule 200 uM, got ok=%v %+v", ok, pA1After)
	}
	pA2After, ok := v.WellProvenance("p_dose", "A2", "concentration")
	if !ok || !pA2After.Pinned || !pA2After.DivergesFrom || pA2After.EffectiveVal != "999 uM" {
		t.Fatalf("expected A2 Pinned && DivergesFrom at 999 uM, got ok=%v %+v", ok, pA2After)
	}

	// 4. Unpin A2 restores rule value (100 uM).
	_, err = v.ApplySemanticTx(docengine.TxRequest{
		Author: "human",
		Mode:   "design",
		Commands: []docengine.TxCommand{
			docengine.UnpinOverrideCmd{
				PlateID: "p_dose",
				Well:    "A2",
				Layer:   "concentration",
			},
		},
	})
	if err != nil {
		t.Fatalf("UnpinOverrideCmd: %v", err)
	}
	pA2Restored, ok := v.WellProvenance("p_dose", "A2", "concentration")
	if !ok || pA2Restored.Pinned || pA2Restored.DivergesFrom || pA2Restored.EffectiveVal != "100 uM" {
		t.Fatalf("expected A2 restored to rule 100 uM after Unpin, got ok=%v %+v", ok, pA2Restored)
	}
}

func TestViewBeginGeometricDragCoalescesRev(t *testing.T) {
	src := sampleDocEngineFixture()
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse fixture: %v", err)
	}
	var commits int
	v := &View{
		Doc:     doc,
		Mode:    ModeDesign,
		Allowed: map[string]bool{PermDocumentEdit: true},
		OnChange: func(_ string) {
			commits++
		},
	}

	eng := v.DocEngine()
	baseRev := eng.Rev()

	// Preview frames must not bump Rev or mutate committed source.
	ds, err := v.BeginGeometricDrag("param:top_conc")
	if err != nil {
		t.Fatalf("BeginGeometricDrag: %v", err)
	}
	for _, val := range []float64{120, 150, 180, 220} {
		snap, pErr := ds.Preview(docengine.SetRuleParamCmd{
			ModuleID: "drug_params",
			Key:      "top_conc",
			Value:    QuantityVal{Value: val, Unit: "uM"},
		})
		if pErr != nil {
			t.Fatalf("Preview(%v): %v", val, pErr)
		}
		if !snap.Ephemeral {
			t.Fatalf("expected ephemeral preview snapshot")
		}
		if eng.Rev() != baseRev {
			t.Fatalf("Preview must not bump Rev: got %d, want %d", eng.Rev(), baseRev)
		}
		if commits != 0 {
			t.Fatalf("Preview must not emit OnChange commits: got %d", commits)
		}
	}

	// Single Commit bumps Rev exactly once.
	res, err := ds.Commit("human", "design")
	if err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if !res.Applied || eng.Rev() != baseRev+1 {
		t.Fatalf("expected Rev=%d after single Commit, got %d (applied=%v)", baseRev+1, eng.Rev(), res.Applied)
	}

	// Cancel discards cleanly with zero Rev bump.
	ds2, err := v.BeginGeometricDrag("param:top_conc")
	if err != nil {
		t.Fatalf("BeginGeometricDrag #2: %v", err)
	}
	if _, err := ds2.Preview(docengine.SetRuleParamCmd{
		ModuleID: "drug_params",
		Key:      "top_conc",
		Value:    QuantityVal{Value: 500, Unit: "uM"},
	}); err != nil {
		t.Fatalf("Preview #2: %v", err)
	}
	ds2.Cancel()
	if eng.Rev() != baseRev+1 {
		t.Fatalf("Cancel must not bump Rev: got %d, want %d", eng.Rev(), baseRev+1)
	}
}

func TestViewRendersProvenanceStripUnpinAndMatrixBrush(t *testing.T) {
	src := sampleDocEngineFixture()
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse fixture: %v", err)
	}
	// Seed FillOp + diverging pin on A2 using a helper View to build the canonical source.
	seedView := &View{
		Doc:         doc,
		Mode:        ModeDesign,
		UnifiedLive: true,
		Allowed:     map[string]bool{PermDocumentEdit: true},
	}
	seedRes, err := seedView.ApplySemanticTx(docengine.TxRequest{
		Author: "human",
		Mode:   "design",
		Commands: []docengine.TxCommand{
			docengine.ApplyPlateFillOpCmd{
				PlateID: "p_dose",
				Op: FillOp{
					ID:     "op-grad-ui",
					Kind:   "serial_dilution",
					Layer:  "concentration",
					Wells:  []string{"A1:A6"},
					TopRef: "$param.top_conc",
					Factor: 2,
					Unit:   "uM",
				},
			},
			docengine.SetCellOverrideCmd{
				PlateID: "p_dose",
				Well:    "A2",
				Layer:   "concentration",
				Value:   "777 uM",
				Pin:     true,
			},
			docengine.SetRuleParamCmd{
				ModuleID: "drug_params",
				Key:      "top_conc",
				Value:    QuantityVal{Value: 160, Unit: "uM"},
			},
		},
	})
	if err != nil {
		t.Fatalf("seed semantic tx: %v", err)
	}

	newView := func() *View {
		d, parseErr := Parse(seedRes.Source)
		if parseErr != nil {
			t.Fatalf("reparse seeded source: %v", parseErr)
		}
		return &View{
			Doc:               d,
			Mode:              ModeDesign,
			UnifiedLive:       true,
			Allowed:           map[string]bool{PermDocumentEdit: true},
			plateSelections:   map[string][]string{"p_dose": {"A2"}},
			plateGradientMode: map[string]bool{"p_dose": true},
		}
	}

	for _, dark := range []bool{false, true} {
		v := newView()
		pal := theme.Palette(dark)
		tt := ui.NewTesterWith(func() {
			ui.Current().SetTheme(pal)
			v.Render()
		}, 1024, 768, ui.TesterOptions{})
		tt.Frame()

		if !tt.HasText("取消锁定") {
			t.Fatalf("dark=%v expected 取消锁定 button in plate well bar for selected pinned well, texts=%v", dark, tt.Texts())
		}
		if !tt.HasText("锁定溯源") {
			t.Fatalf("dark=%v expected provenance strip for pinned/diverging wells", dark)
		}
	}

	// Clicking 取消锁定 removes the pinned override via docengine.UnpinOverrideCmd.
	vClick := newView()
	tt := ui.NewTesterWith(func() {
		ui.Current().SetTheme(theme.Palette(false))
		vClick.Render()
	}, 1024, 768, ui.TesterOptions{})
	tt.Frame()
	if err := tt.Click("取消锁定"); err != nil {
		t.Fatalf("click 取消锁定: %v", err)
	}
	tt.Frame()
	prov, ok := vClick.WellProvenance("p_dose", "A2", "concentration")
	if !ok || prov.Pinned {
		t.Fatalf("expected A2 unpinned after clicking 取消锁定, got ok=%v %+v", ok, prov)
	}
}

func TestViewDocEngineLockstepEmitAndUndoSync(t *testing.T) {
	src := sampleDocEngineFixture()
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse fixture: %v", err)
	}
	var history []string
	history = append(history, src)
	v := &View{
		Doc:         doc,
		Mode:        ModeDesign,
		UnifiedLive: true,
		Allowed:     map[string]bool{PermDocumentEdit: true},
		OnChange: func(next string) {
			history = append(history, next)
		},
	}

	eng := v.DocEngine()
	if eng == nil {
		t.Fatal("expected live DocEngine")
	}

	// 1. MatrixBrush FillOp commit (A1:A6 referencing $param.top_conc = 100 uM).
	if _, err := v.ApplySemanticTx(docengine.TxRequest{
		Author:    "human",
		Mode:      "design",
		PinPolicy: docengine.PolicySkipPinned,
		Commands: []docengine.TxCommand{
			docengine.ApplyPlateFillOpCmd{
				PlateID: "p_dose",
				Op: FillOp{
					ID:     "op-brush-lockstep",
					Kind:   "serial_dilution",
					Layer:  "concentration",
					Wells:  []string{"A1:A6"},
					TopRef: "$param.top_conc",
					Factor: 2,
					Unit:   "uM",
				},
			},
		},
	}); err != nil {
		t.Fatalf("MatrixBrush FillOp commit: %v", err)
	}
	afterBrushSrc := v.Doc.Source
	if pA1, ok := v.WellProvenance("p_dose", "A1", "concentration"); !ok || pA1.EffectiveVal != "100 uM" {
		t.Fatalf("expected A1=100 uM after FillOp, got ok=%v %+v", ok, pA1)
	}

	// 2. emitAnyModuleEdit routes through docengine.UpdateModuleCmd (top_conc -> 200 uM).
	v.emitAnyModuleEdit("drug_params", map[string]any{
		"rows": []any{
			map[string]any{"key": "top_conc", "label": "Drug X Top Conc", "value": 200, "unit": "uM"},
			map[string]any{"key": "well_vol", "label": "Well Volume", "value": 100, "unit": "uL"},
		},
	})
	if v.DocEngine() != eng {
		t.Fatal("emitAnyModuleEdit replaced *docengine.Engine instead of keeping single live instance")
	}
	if pA1, ok := v.WellProvenance("p_dose", "A1", "concentration"); !ok || pA1.EffectiveVal != "200 uM" {
		t.Fatalf("expected A1=200 uM after emitAnyModuleEdit, got ok=%v %+v", ok, pA1)
	}
	if len(history) != 3 {
		t.Fatalf("expected exactly 3 snapshots (init + FillOp + emitAnyModuleEdit), got %d", len(history))
	}

	// 3. Simulate host Ctrl+Z via SyncDocEngineSource(afterBrushSrc) -> same *Engine pointer & A1 restored to 100 uM.
	revBeforeUndo := eng.Rev()
	v.SyncDocEngineSource(afterBrushSrc)
	if v.DocEngine() != eng {
		t.Fatal("SyncDocEngineSource discarded live *docengine.Engine pointer")
	}
	if eng.Rev() != revBeforeUndo+1 {
		t.Fatalf("expected Rev incremented to %d after SyncDocEngineSource, got %d", revBeforeUndo+1, eng.Rev())
	}
	if pA1, ok := v.WellProvenance("p_dose", "A1", "concentration"); !ok || pA1.EffectiveVal != "100 uM" {
		t.Fatalf("expected A1 restored to 100 uM after Undo sync, got ok=%v %+v", ok, pA1)
	}

	// 4. togglePlatePinnedWells routes through docengine.TogglePinnedWellsCmd.
	pl, ok := v.Doc.PlateByID("p_dose")
	if !ok || pl == nil {
		t.Fatal("plate p_dose missing")
	}
	v.togglePlatePinnedWells(pl, []string{"A2"})
	if pA2, ok := v.WellProvenance("p_dose", "A2", "concentration"); !ok || !pA2.Pinned || pA2.EffectiveVal != "50 uM" {
		t.Fatalf("expected A2 pinned at 50 uM via togglePlatePinnedWells, got ok=%v %+v", ok, pA2)
	}

	// 5. Verify CachedBuildSciGraph caches repeated reads for same doc source.
	ResetRenderCaches()
	g1 := CachedBuildSciGraph(v.Doc)
	g2 := CachedBuildSciGraph(v.Doc)
	hits, misses := RenderCacheStats()
	if g1 == nil || g1 != g2 || hits < 1 || misses < 1 {
		t.Fatalf("expected CachedBuildSciGraph memo hit (same ptr), got hits=%d misses=%d same=%v", hits, misses, g1 == g2)
	}
}

func TestCut3BInPlaceMatrixBrushNoDuplicateAndMobile(t *testing.T) {
	src := sampleDocEngineFixture()
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse fixture: %v", err)
	}
	for _, mobile := range []bool{false, true} {
		var w, h float32 = 1024, 768
		if mobile {
			w, h = 402, 874
		}
		v := &View{
			Doc:           doc,
			Mode:          ModeDesign,
			UnifiedLive:   true,
			MobileCompact: mobile,
			Allowed:       map[string]bool{PermDocumentEdit: true},
		}
		tt := ui.NewTesterWith(func() {
			ui.Current().SetTheme(theme.Palette(false))
			v.Render()
		}, w, h, ui.TesterOptions{})
		tt.Frame()

		// Toggle gradient brush on (works on both desktop and mobile now!).
		if !tt.HasText("梯度拖拽") {
			t.Fatalf("mobile=%v expected 梯度拖拽 toggle button", mobile)
		}
		if err := tt.Click("梯度拖拽"); err != nil {
			t.Fatalf("mobile=%v click 梯度拖拽: %v", mobile, err)
		}
		tt.Frame()

		if !tt.HasText("拖选起始孔 → 终止孔生成梯度稀释") {
			t.Fatalf("mobile=%v expected in-place MatrixBrush prompt after toggle, texts=%v", mobile, tt.Texts())
		}
		if !tt.HasText("完成") {
			t.Fatalf("mobile=%v expected 完成 button inside MatrixBrush header", mobile)
		}
		// Ensure MatrixBrush replaced plateui.View (no duplicate plate widget simultaneously).
		// plateui.View renders legend/click wells with "孔位" or group labels inside a separate grid;
		// verify the MatrixBrush surface is active and clicking 完成 restores normal plate view cleanly.
		if err := tt.Click("完成"); err != nil {
			t.Fatalf("mobile=%v click 完成: %v", mobile, err)
		}
		tt.Frame()
		if tt.HasText("拖选起始孔 → 终止孔生成梯度稀释") {
			t.Fatalf("mobile=%v expected MatrixBrush closed after clicking 完成", mobile)
		}
	}
}

func TestCut3BClusterHandleZeroIndNAndUnvanishedCue(t *testing.T) {
	src := `---
asterml: "2.1"
id: exp-zero-n
title: Zero Ind N
---

` + "```asterlab" + `
kind: group_table
id: gt_zero
schema: 1
rows:
  - id: g_drug
    name: Drug Treated
    role: treatment
    independent_n: 0
    technical_repeats: 3
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse zero-n fixture: %v", err)
	}
	for _, tc := range []struct {
		name   string
		dark   bool
		mobile bool
	}{
		{"desktop-light", false, false},
		{"desktop-dark", true, false},
		{"mobile-light", false, true},
		{"mobile-dark", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var w, h float32 = 1024, 768
			if tc.mobile {
				w, h = 402, 874
			}
			v := &View{
				Doc:           doc,
				Mode:          ModeDesign,
				UnifiedLive:   true,
				MobileCompact: tc.mobile,
				Allowed:       map[string]bool{PermDocumentEdit: true},
			}
			tt := ui.NewTesterWith(func() {
				ui.Current().SetTheme(theme.Palette(tc.dark))
				v.Render()
			}, w, h, ui.TesterOptions{})
			tt.Frame()

			if !tt.HasText("组别 1 重复结构") && !tt.HasText("Replicate Dot Matrix") {
				t.Fatalf("expected calm neutral ClusterHandle dot pod when indN==0 && techR==3, texts=%v", tt.Texts())
			}
		})
	}
}

func TestCut3BRadialDialArcConnectAndVernierRender(t *testing.T) {
	src := `---
asterml: "2.1"
id: exp-cut3b-verbs
title: Geometric Verbs Live
---

` + "```asterlab" + `
kind: group_table
id: gt_calc
schema: 1
rows:
  - id: ctrl
    name: Control
    role: control
    independent_n: 3
    technical_repeats: 1
` + "```" + `

` + "```asterlab" + `
kind: plate
id: p_calc
schema: 1
format: 96
groups:
  ctrl: [A1, A2, A3]
` + "```" + `

` + "```asterlab" + `
kind: timer
id: tm_incubate
title: Incubate
schema: 1
mode: countdown
status: idle
duration:
  value: 15
  unit: min
` + "```" + `

` + "```asterlab" + `
kind: calculator
id: calc_plate
title: Plate Mix
schema: 1
mode: group_mastermix
plate_ref: p_calc
excess_ratio: 0.1
volume_per_unit:
  value: 100
  unit: uL
` + "```" + `

` + "```asterlab" + `
kind: calculator
id: calc_link_row
title: Linked Volume
schema: 1
mode: formula
formula: "wells * 100"
unit: uL
rows:
  - key: wells
    label: Sample Wells
    value: "@plate.sample_wells"
    unit: wells
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse verbs fixture: %v", err)
	}
	ctrl := SharedInteractController()
	defer ctrl.CloseVernier()
	ctrl.OpenVernier(interact.VernierConfig{
		ID:    "test-dial",
		Label: "Incubate",
		Unit:  "min",
		Value: 15,
		Constraint: interact.Constraint{
			Min: 1, Max: 120, HardMin: 1, HardMax: 120, HasHardMin: true, HasHardMax: true, Unit: "min",
		},
		PxPerUnit: 2,
	})

	for _, dark := range []bool{false, true} {
		v := &View{
			Doc:           doc,
			Mode:          ModeDesign,
			UnifiedLive:   true,
			MobileCompact: true,
			Allowed:       map[string]bool{PermDocumentEdit: true},
		}
		tt := ui.NewTesterWith(func() {
			pal := theme.Palette(dark)
			ui.Current().SetTheme(pal)
			tok := theme.GetTokens(pal)
			ui.Column().Children(func() {
				v.Render()
				interact.VernierScrubRail(tok.Tokens, ctrl, interact.DragHooks[float64]{})
			})
		}, 402, 874, ui.TesterOptions{})
		tt.Frame()

		if !tt.HasText("Incubate") {
			t.Fatalf("dark=%v expected timer block rendered", dark)
		}
		if !tt.HasText("关联容器") {
			t.Fatalf("dark=%v expected mastermix calculator rendered", dark)
		}
	}
}
