package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/astercmd"
	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/asterviz"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/vault"

	"github.com/egoist/mygo/ui"
)

func findSEHModule(doc *asterdoc.Document, id string) *asterdoc.Module {
	if doc == nil || id == "" {
		return nil
	}
	for i := range doc.Modules {
		m := &doc.Modules[i]
		if m.ID == id {
			return m
		}
		if m.Kind == "step" && m.Data != nil {
			if rawBlocks, ok := m.Data["blocks"].([]any); ok {
				for _, rb := range rawBlocks {
					bm, ok := rb.(map[string]any)
					if !ok {
						continue
					}
					if fmt.Sprint(bm["id"]) == id {
						return &asterdoc.Module{
							Kind:   fmt.Sprint(bm["kind"]),
							ID:     id,
							Schema: 1,
							Data:   bm,
						}
					}
				}
			}
		}
	}
	return nil
}

func findFirstKindID(doc *asterdoc.Document, kind string) string {
	if doc == nil {
		return ""
	}
	for _, m := range doc.Modules {
		if m.Kind == kind && m.ID != "" {
			return m.ID
		}
		if m.Kind == "step" && m.Data != nil {
			if rawBlocks, ok := m.Data["blocks"].([]any); ok {
				for _, rb := range rawBlocks {
					bm, ok := rb.(map[string]any)
					if ok && fmt.Sprint(bm["kind"]) == kind {
						return fmt.Sprint(bm["id"])
					}
				}
			}
		}
	}
	return ""
}

func sehAlmostEq(a, b float64) bool {
	return math.Abs(a-b) < 1e-4
}

func toAbstractCalcViewData(proj asterdoc.CalcProjectionData, dec asterviz.ProjectionDecision) asterviz.AbstractCalcViewData {
	kind := asterviz.CalcSingleDilution
	switch proj.Structure {
	case asterdoc.CalcStructureMultiComponent:
		kind = asterviz.CalcMultiComponent
	case asterdoc.CalcStructureSerialDilution:
		kind = asterviz.CalcSerialDilution
	}

	segs := make([]asterviz.RatioSegment, 0, len(proj.Components))
	for i, comp := range proj.Components {
		segs = append(segs, asterviz.RatioSegment{
			ID:         fmt.Sprintf("seg-%d", i),
			Label:      comp.Label,
			VolumeText: fmt.Sprintf("%.1f mL", comp.VolumeML),
			PctText:    fmt.Sprintf("%.1f%%", comp.Ratio*100),
			Fraction:   comp.Ratio,
			IsStock:    i == 0,
		})
	}
	return asterviz.AbstractCalcViewData{
		CategoryLabel:       "PREPARATION / CALCULATION",
		Title:               proj.Title,
		FormulaSummary:      proj.Summary,
		TargetVolumeText:    fmt.Sprintf("%.1f mL", proj.TargetVolumeML),
		TargetConcText:      fmt.Sprintf("%.2f×", proj.TargetConcX),
		Kind:                kind,
		Density:             dec.Density,
		Segments:            segs,
		ContainerCandidates: dec.ContainerCandidates,
		Disclaimer:          asterviz.ContainerAdvisorDisclaimer,
	}
}

// 1. SEH-08 Vertical Slice: PBS Preparation from real blank.asterml
func TestSEHVerticalSlice_PBSPreparation(t *testing.T) {
	vRoot := t.TempDir()
	v, err := vault.Open(vRoot)
	if err != nil {
		t.Fatalf("vault.Open: %v", err)
	}
	ds := vault.NewDocStore(v)

	entry, err := v.CreateExperiment("SEH", "PBS-Buffer-Prep", "2026-12-08", blankAsterDoc)
	if err != nil {
		t.Fatalf("CreateExperiment from blank.asterml: %v", err)
	}
	ld, err := ds.Open(entry.RelPath)
	if err != nil {
		t.Fatalf("ds.Open: %v", err)
	}

	stepID := findFirstKindID(ld.Parsed, "step")
	paramID := findFirstKindID(ld.Parsed, "param_table")
	if stepID == "" || paramID == "" {
		t.Fatalf("missing blank step/param_table: step=%q param=%q", stepID, paramID)
	}

	// Insert upstream stock param + PBS dilution calculator via astercmd
	insertRes := astercmd.ExecuteBatch(ld.Source, astercmd.BatchRequest{
		ExpectedHash: astercmd.DocumentHash(ld.Source),
		Operations: []astercmd.Operation{
			{
				CommandID: "block.update",
				Args: map[string]any{
					"module_id": paramID,
					"step_id":   stepID,
					"props": map[string]any{
						"rows": []map[string]any{
							{"key": "pbs_stock_x", "label": "PBS 母液倍数", "value": 10.0, "unit": "mM"},
							{"key": "pbs_final_vol", "label": "目标工作液体积", "value": 500.0, "unit": "mL"},
						},
					},
				},
			},
			{
				CommandID: "block.insert",
				ClientRef: "calc_pbs",
				Args: map[string]any{
					"kind":    "calculator",
					"step_id": stepID,
					"title":   "1× PBS 工作液配制",
					"props": map[string]any{
						"id":           "calc-pbs",
						"mode":         "dilution",
						"rows":         []any{},
						"formula":      "",
						"stock":        map[string]any{"value": 10, "unit": "mM"},
						"stock_ref":    "@param.pbs_stock_x",
						"target":       map[string]any{"value": 1, "unit": "mM"},
						"final_volume": map[string]any{"value": 500, "unit": "mL"},
					},
				},
			},
		},
	})
	if !insertRes.OK {
		t.Fatalf("ExecuteBatch insert PBS calculator failed: %v", insertRes.Error)
	}
	if err := ld.ApplyEdit(insertRes.NextSource); err != nil {
		t.Fatalf("ApplyEdit after insert: %v", err)
	}

	calcMod := findSEHModule(ld.Parsed, "calc-pbs")
	if calcMod == nil {
		t.Fatal("calc-pbs module not found after insert")
	}
	proj1 := asterdoc.BuildCalcProjectionData(ld.Parsed, calcMod, nil)
	if proj1.Err != nil {
		t.Fatalf("BuildCalcProjectionData(10x->1x, 500mL): %v", proj1.Err)
	}
	if !sehAlmostEq(proj1.StockVolumeML, 50.0) || !sehAlmostEq(proj1.SolventVolumeML, 450.0) {
		t.Fatalf("expected 50 mL stock + 450 mL solvent, got stock=%v solvent=%v", proj1.StockVolumeML, proj1.SolventVolumeML)
	}

	dec1 := asterviz.ResolveProjection(asterviz.ProjectionRequest{
		ObjectID:      "calc-pbs",
		ModuleKind:    "calculator",
		Structure:     asterviz.StructSingleDilution,
		ViewportWidth: 960,
		VolumeML:      proj1.TargetVolumeML,
		Operation:     asterviz.OpMix,
	}, asterviz.UserProjectionPrefs{})
	if dec1.Family != asterviz.VisualRatioBar {
		t.Fatalf("expected VisualRatioBar for single dilution, got %q", dec1.Family)
	}

	// Modify upstream param: 10x -> 20x makes stock volume 50 -> 25 mL
	updateRes := astercmd.ExecuteBatch(ld.Source, astercmd.BatchRequest{
		ExpectedHash: astercmd.DocumentHash(ld.Source),
		Operations: []astercmd.Operation{
			{
				CommandID: "block.update",
				Args: map[string]any{
					"module_id": paramID,
					"step_id":   stepID,
					"props": map[string]any{
						"rows": []map[string]any{
							{"key": "pbs_stock_x", "label": "PBS 母液倍数", "value": 20.0, "unit": "mM"},
							{"key": "pbs_final_vol", "label": "目标工作液体积", "value": 500.0, "unit": "mL"},
						},
					},
				},
			},
		},
	})
	if !updateRes.OK {
		t.Fatalf("ExecuteBatch update upstream param failed: %v", updateRes.Error)
	}
	beforeSecondEdit := ld.Source
	if err := ld.ApplyEdit(updateRes.NextSource); err != nil {
		t.Fatalf("ApplyEdit after upstream update: %v", err)
	}

	calcMod2 := findSEHModule(ld.Parsed, "calc-pbs")
	proj2 := asterdoc.BuildCalcProjectionData(ld.Parsed, calcMod2, nil)
	if proj2.Err != nil {
		t.Fatalf("BuildCalcProjectionData(20x->1x, 500mL): %v", proj2.Err)
	}
	if !sehAlmostEq(proj2.StockVolumeML, 25.0) || !sehAlmostEq(proj2.SolventVolumeML, 475.0) {
		t.Fatalf("expected 50 -> 25 mL stock after upstream param change, got stock=%v solvent=%v", proj2.StockVolumeML, proj2.SolventVolumeML)
	}

	// 14 -> 16 mL stability check: VisualFamily MUST stay identical while container candidates adapt
	dec14 := asterviz.ResolveProjection(asterviz.ProjectionRequest{
		ObjectID:      "calc-pbs-small",
		ModuleKind:    "calculator",
		Structure:     asterviz.StructSingleDilution,
		ViewportWidth: 960,
		VolumeML:      14.0,
		Operation:     asterviz.OpMix,
	}, asterviz.UserProjectionPrefs{})
	dec16 := asterviz.ResolveProjection(asterviz.ProjectionRequest{
		ObjectID:      "calc-pbs-small",
		ModuleKind:    "calculator",
		Structure:     asterviz.StructSingleDilution,
		ViewportWidth: 960,
		VolumeML:      16.0,
		Operation:     asterviz.OpMix,
	}, asterviz.UserProjectionPrefs{})
	if dec14.Family != dec16.Family || dec14.Family != asterviz.VisualRatioBar {
		t.Fatalf("14->16 mL volume change must preserve VisualFamily: 14mL=%q 16mL=%q", dec14.Family, dec16.Family)
	}

	// Switch all 4 densities (Micro/Compact/Body/Operate) with zero data loss
	for _, density := range asterviz.AllDensityLevels() {
		decD := asterviz.ResolveProjection(asterviz.ProjectionRequest{
			ObjectID:         "calc-pbs",
			ModuleKind:       "calculator",
			Structure:        asterviz.StructSingleDilution,
			ViewportWidth:    960,
			RequestedDensity: density,
			VolumeML:         proj2.TargetVolumeML,
			Operation:        asterviz.OpMix,
		}, asterviz.UserProjectionPrefs{})
		if decD.Density != density {
			t.Fatalf("expected density %q, got %q", density, decD.Density)
		}
		viewData := toAbstractCalcViewData(proj2, decD)
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			tok := theme.GetTokens(c.Theme())
			asterviz.RenderAbstractCalculator(c, tok, viewData)
		}, 920, 460)
		tt.Frame()
		if !tt.HasText("1× PBS 工作液配制") {
			t.Fatalf("density %q lost calculator title, texts=%v", density, tt.Texts())
		}
		if density != asterviz.DensityMicro && !tt.HasText("500.0 mL") {
			t.Fatalf("density %q lost target volume 500.0 mL, texts=%v", density, tt.Texts())
		}
	}

	// Real writeback + Undo/Redo + reload from disk
	if !ld.Undo() {
		t.Fatal("expected Undo to succeed")
	}
	if ld.Source != beforeSecondEdit {
		t.Fatalf("Undo did not restore exact prior source")
	}
	if projUndo := asterdoc.BuildCalcProjectionData(ld.Parsed, findSEHModule(ld.Parsed, "calc-pbs"), nil); !sehAlmostEq(projUndo.StockVolumeML, 50.0) {
		t.Fatalf("expected Undo to restore 50 mL stock volume, got %v", projUndo.StockVolumeML)
	}
	if !ld.Redo() {
		t.Fatal("expected Redo to succeed")
	}
	if projRedo := asterdoc.BuildCalcProjectionData(ld.Parsed, findSEHModule(ld.Parsed, "calc-pbs"), nil); !sehAlmostEq(projRedo.StockVolumeML, 25.0) {
		t.Fatalf("expected Redo to restore 25 mL stock volume, got %v", projRedo.StockVolumeML)
	}

	// Fresh DocStore reload from disk
	v2, err := vault.Open(vRoot)
	if err != nil {
		t.Fatalf("vault.Open reload: %v", err)
	}
	ds2 := vault.NewDocStore(v2)
	reloaded, err := ds2.Open(entry.RelPath)
	if err != nil {
		t.Fatalf("ds2.Open reload: %v", err)
	}
	projReload := asterdoc.BuildCalcProjectionData(reloaded.Parsed, findSEHModule(reloaded.Parsed, "calc-pbs"), nil)
	if !sehAlmostEq(projReload.StockVolumeML, 25.0) {
		t.Fatalf("expected reloaded disk state to preserve 25 mL stock volume, got %v", projReload.StockVolumeML)
	}
}

// 2. SEH-08 Vertical Slice: Protein Quantification (BCA)
func TestSEHVerticalSlice_ProteinQuantificationBCA(t *testing.T) {
	res := astercmd.ExecuteBatch(blankAsterDoc, astercmd.BatchRequest{
		ExpectedHash: astercmd.DocumentHash(blankAsterDoc),
		Operations: []astercmd.Operation{
			{
				CommandID: "block.insert",
				Args: map[string]any{
					"kind":    "data_table",
					"step_id": "step-01-prepare",
					"title":   "BCA 标准曲线",
					"props": map[string]any{
						"id": "dt-bca-std",
						"columns": []map[string]any{
							{"key": "std_id", "label": "标准品", "value_kind": "text"},
							{"key": "conc_ug_ml", "label": "浓度", "value_kind": "number", "unit": "ug/mL"},
							{"key": "od562", "label": "OD562", "value_kind": "number", "unit": "AU"},
						},
						"rows": []map[string]any{
							{"std_id": "S1", "conc_ug_ml": 2000.0, "od562": 1.85},
							{"std_id": "S2", "conc_ug_ml": 1000.0, "od562": 0.98},
							{"std_id": "S3", "conc_ug_ml": 500.0, "od562": 0.52},
							{"std_id": "S4", "conc_ug_ml": 250.0, "od562": 0.28},
							{"std_id": "S0", "conc_ug_ml": 0.0, "od562": 0.05},
						},
					},
				},
			},
			{
				CommandID: "block.update",
				Args: map[string]any{
					"module_id": "blk-blank-params",
					"step_id":   "step-01-prepare",
					"props": map[string]any{
						"rows": []map[string]any{
							{"key": "bca_slope", "label": "标准曲线斜率", "value": 0.0009, "unit": "1"},
							{"key": "bca_intercept", "label": "标准曲线截距", "value": 0.05, "unit": "AU"},
							{"key": "unknown_od562", "label": "未知样本 OD562", "value": 0.77, "unit": "AU"},
						},
					},
				},
			},
			{
				CommandID: "block.insert",
				Args: map[string]any{
					"kind":    "calculator",
					"step_id": "step-01-prepare",
					"title":   "未知样本蛋白浓度回算",
					"props": map[string]any{
						"id":      "calc-bca-unknown",
						"mode":    "formula",
						"rows":    []any{},
						"formula": "(od - b) / k",
						"inputs": map[string]any{
							"od": "@param.unknown_od562",
							"b":  "@param.bca_intercept",
							"k":  "@param.bca_slope",
						},
						"result_unit": "ug/mL",
					},
				},
			},
		},
	})
	if !res.OK {
		t.Fatalf("ExecuteBatch BCA setup failed: %v", res.Error)
	}

	doc, err := asterdoc.Parse(res.NextSource)
	if err != nil {
		t.Fatalf("Parse BCA doc failed: %v", err)
	}
	if stdMod := findSEHModule(doc, "dt-bca-std"); stdMod == nil {
		t.Fatal("missing BCA standard curve data_table")
	}

	// Unit conversion check: 2000 ug/mL == 2 mg/mL, and 800 ug/mL == 0.8 mg/mL
	convMgML, ok, sameDim := asterdoc.ConvertScientificUnit(800.0, "ug/mL", "mg/mL")
	if !ok || !sameDim || !sehAlmostEq(convMgML, 0.8) {
		t.Fatalf("ConvertScientificUnit(800 ug/mL -> mg/mL) = (%v, ok=%v, sameDim=%v), want 0.8", convMgML, ok, sameDim)
	}

	calcMod := findSEHModule(doc, "calc-bca-unknown")
	if calcMod == nil {
		t.Fatal("missing calc-bca-unknown")
	}
	authRes := asterdoc.EvalCalculator(doc, calcMod.Data)
	if authRes.Err != nil {
		t.Fatalf("EvalCalculator(calc-bca-unknown) error: %v", authRes.Err)
	}
	proj := asterdoc.BuildCalcProjectionData(doc, calcMod, nil)
	if proj.Err != nil {
		t.Fatalf("BuildCalcProjectionData(calc-bca-unknown) error: %v", proj.Err)
	}

	// (0.77 - 0.05) / 0.0009 = 800 ug/mL
	if len(authRes.Rows) == 0 || len(proj.Rows) == 0 {
		t.Fatalf("expected non-empty calculator rows: auth=%d proj=%d", len(authRes.Rows), len(proj.Rows))
	}
	if !sehAlmostEq(authRes.Rows[0].Amount, 800.0) {
		t.Fatalf("expected unknown BCA conc = 800 ug/mL, got %v", authRes.Rows[0].Amount)
	}
	if !sehAlmostEq(proj.Rows[0].Amount, authRes.Rows[0].Amount) || proj.Summary != authRes.Summary {
		t.Fatalf("BuildCalcProjectionData parity mismatch with EvalCalculator: proj=%+v auth=%+v", proj.Rows[0], authRes.Rows[0])
	}
}

// 3. SEH-08 Vertical Slice: CCK-8 Multi-Factor Timepoint
func TestSEHVerticalSlice_CCK8MultiFactorTimepoint(t *testing.T) {
	res := astercmd.ExecuteBatch(blankAsterDoc, astercmd.BatchRequest{
		ExpectedHash: astercmd.DocumentHash(blankAsterDoc),
		Operations: []astercmd.Operation{
			{
				CommandID: "block.update",
				Args: map[string]any{
					"module_id": "gt-main",
					"props": map[string]any{
						"rows": []map[string]any{
							{"id": "g-control", "name": "对照组", "role": "control", "condition": "PBS", "independent_n": 3, "technical_repeats": 4},
							{"id": "g-treatment", "name": "给药组", "role": "treatment", "condition": "Drug 10uM", "independent_n": 3, "technical_repeats": 4},
						},
					},
				},
			},
			{
				CommandID: "block.update",
				Args: map[string]any{
					"module_id": "plate-main",
					"props": map[string]any{
						"groups": map[string]any{
							"g-control":   []string{"A1", "A2", "A3", "A4", "B1", "B2", "B3", "B4", "C1", "C2", "C3", "C4"},
							"g-treatment": []string{"D1", "D2", "D3", "D4", "E1", "E2", "E3", "E4", "F1", "F2", "F3", "F4"},
						},
						"roles": map[string]any{
							"A1": "sample", "A2": "sample", "A3": "sample", "A4": "sample",
							"B1": "sample", "B2": "sample", "B3": "sample", "B4": "sample",
							"C1": "sample", "C2": "sample", "C3": "sample", "C4": "sample",
							"D1": "sample", "D2": "sample", "D3": "sample", "D4": "sample",
							"E1": "sample", "E2": "sample", "E3": "sample", "E4": "sample",
							"F1": "sample", "F2": "sample", "F3": "sample", "F4": "sample",
						},
						"samples": map[string]any{
							"A1": "ctrl-bio-1", "A2": "ctrl-bio-1", "A3": "ctrl-bio-1", "A4": "ctrl-bio-1",
							"B1": "ctrl-bio-2", "B2": "ctrl-bio-2", "B3": "ctrl-bio-2", "B4": "ctrl-bio-2",
							"C1": "ctrl-bio-3", "C2": "ctrl-bio-3", "C3": "ctrl-bio-3", "C4": "ctrl-bio-3",
							"D1": "tx-bio-1", "D2": "tx-bio-1", "D3": "tx-bio-1", "D4": "tx-bio-1",
							"E1": "tx-bio-2", "E2": "tx-bio-2", "E3": "tx-bio-2", "E4": "tx-bio-2",
							"F1": "tx-bio-3", "F2": "tx-bio-3", "F3": "tx-bio-3", "F4": "tx-bio-3",
						},
					},
				},
			},
			{
				CommandID: "block.update",
				Args: map[string]any{
					"module_id": "assay-main",
					"props": map[string]any{
						"title":      "CCK-8 细胞活力多时间点检测",
						"timepoints": []string{"24h", "48h"},
					},
				},
			},
			{
				CommandID: "block.insert",
				Args: map[string]any{
					"kind":    "data_table",
					"step_id": "step-01-prepare",
					"title":   "CCK-8 24h 计划读数表",
					"props": map[string]any{
						"id":            "dt-cck8-24h",
						"container_ref": "plate-main",
						"columns": []map[string]any{
							{"key": "well", "label": "孔位", "value_kind": "text"},
							{"key": "od450", "label": "OD450", "value_kind": "number", "unit": "AU"},
						},
						"rows": []map[string]any{{"well": "A1"}},
					},
				},
			},
			{
				CommandID: "block.insert",
				Args: map[string]any{
					"kind":    "data_table",
					"step_id": "step-01-prepare",
					"title":   "CCK-8 48h 计划读数表",
					"props": map[string]any{
						"id":            "dt-cck8-48h",
						"container_ref": "plate-main",
						"columns": []map[string]any{
							{"key": "well", "label": "孔位", "value_kind": "text"},
							{"key": "od450", "label": "OD450", "value_kind": "number", "unit": "AU"},
						},
						"rows": []map[string]any{{"well": "A1"}},
					},
				},
			},
		},
	})
	if !res.OK {
		t.Fatalf("ExecuteBatch CCK8 setup failed: %v", res.Error)
	}

	a, tab := newM123TestApp(t, res.NextSource)
	ld, err := a.docStore.Open(tab.FilePath)
	if err != nil {
		t.Fatal(err)
	}

	// Verify BiologicalUnit (n=3 per group) vs technical wells (12 per group)
	g := asterdoc.BuildSciGraph(ld.Parsed)
	ctrlBios, treatBios := 0, 0
	for _, bu := range g.BiologicalUnits {
		switch bu.GroupID {
		case "g-control":
			ctrlBios++
			if len(bu.TechWells) != 4 {
				t.Fatalf("expected 4 tech wells for %s, got %d", bu.ID, len(bu.TechWells))
			}
		case "g-treatment":
			treatBios++
			if len(bu.TechWells) != 4 {
				t.Fatalf("expected 4 tech wells for %s, got %d", bu.ID, len(bu.TechWells))
			}
		}
	}
	if ctrlBios != 3 || treatBios != 3 {
		t.Fatalf("BiologicalUnits count mismatch: ctrl=%d treat=%d, want 3 and 3", ctrlBios, treatBios)
	}

	// Import 24h & 48h plate readouts into planned tables in ModeLab and verify plan_snapshot isolation
	a.shell.ActiveTab().Mode = shell.ModeLab
	for _, tp := range []struct {
		name    string
		tableID string
		csv     string
	}{
		{"cck8_24h.csv", "dt-cck8-24h", "Well,OD450\nA1,0.42\nA2,0.44\nD1,0.31\nD2,0.30\n"},
		{"cck8_48h.csv", "dt-cck8-48h", "Well,OD450\nA1,0.82\nA2,0.85\nD1,0.45\nD2,0.46\n"},
	} {
		draft, err := a.preparePlateImportDraft(tab.FilePath, []byte(tp.csv), tp.name, tp.tableID, true)
		if err != nil {
			t.Fatalf("preparePlateImportDraft(%s): %v", tp.name, err)
		}
		draft.TargetMode = plateImportModeFill
		draft.TargetTableID = tp.tableID
		draft.ConflictResolution = "use_plan"
		if _, err := a.commitPlateImportDraft(draft); err != nil {
			t.Fatalf("commitPlateImportDraft(%s): %v", tp.name, err)
		}
	}

	ldAfter, err := a.docStore.Open(tab.FilePath)
	if err != nil {
		t.Fatal(err)
	}
	fm, _, _ := asterdoc.ScanFrontmatter(ldAfter.Source)
	if fm.PlanSnapshot == "" || fm.Stage != "in_progress" {
		t.Fatalf("expected pinned plan_snapshot and stage=in_progress after Run readout import, got %+v", fm)
	}
	pinnedPlan, ok := a.loadPinnedPlanSnapshot(tab.FilePath, fm.PlanSnapshot)
	if !ok {
		t.Fatalf("failed to load pinned plan_snapshot %q", fm.PlanSnapshot)
	}
	if strings.Contains(pinnedPlan, "0.82") || strings.Contains(pinnedPlan, "cck8_48h") {
		t.Fatalf("plan_snapshot leaked Run actual readouts:\n%s", pinnedPlan)
	}
}

// 4. SEH-08 Vertical Slice: Western Blot Sample Identity & ExactObjectRef
func TestSEHVerticalSlice_WesternBlotSampleIdentity(t *testing.T) {
	res := astercmd.ExecuteBatch(blankAsterDoc, astercmd.BatchRequest{
		ExpectedHash: astercmd.DocumentHash(blankAsterDoc),
		Operations: []astercmd.Operation{
			{
				CommandID: "plate.create",
				ClientRef: "plate_wb",
				Args:      map[string]any{"title": "WB 凝胶泳道板", "format": 12},
			},
			{
				CommandID: "plate.assign_wells",
				Args: map[string]any{
					"plate_id": "plate_wb",
					"group_id": "g-control",
					"wells":    []string{"A1"},
				},
			},
			{
				CommandID: "plate.assign_wells",
				Args: map[string]any{
					"plate_id": "plate_wb",
					"group_id": "g-treatment",
					"wells":    []string{"B1"},
				},
			},
			{
				CommandID: "block.update",
				Args: map[string]any{
					"module_id": "plate_wb",
					"props": map[string]any{
						"samples": map[string]any{
							"A1": "WB-CTRL-01",
							"B1": "WB-TREAT-01",
						},
					},
				},
			},
			{
				CommandID: "asset.embed",
				Args: map[string]any{
					"asset":   "./assets/wb_blot_a1.png",
					"targets": []string{"@plate_wb:A1"},
					"role":    "obs",
				},
			},
			{
				CommandID: "block.insert",
				Args: map[string]any{
					"kind":    "calculator",
					"step_id": "step-01-prepare",
					"title":   "WB 等蛋白上样归一化",
					"props": map[string]any{
						"id":              "calc-wb-norm",
						"mode":            "sample_normalize",
						"rows":            []any{},
						"formula":         "",
						"volume_per_unit": map[string]any{"value": 20, "unit": "uL"},
						"target_mass":     map[string]any{"value": 20, "unit": "ug"},
						"samples": []map[string]any{
							{"sample_id": "WB-CTRL-01", "concentration": 2.0, "unit": "mg/mL"},
							{"sample_id": "WB-TREAT-01", "concentration": 4.0, "unit": "mg/mL"},
						},
					},
				},
			},
		},
	})
	if !res.OK {
		t.Fatalf("ExecuteBatch WB setup failed: %v", res.Error)
	}

	doc, err := asterdoc.Parse(res.NextSource)
	if err != nil {
		t.Fatalf("Parse WB doc failed: %v", err)
	}
	wbPlateID := res.CreatedIDs["plate_wb"]
	if wbPlateID == "" {
		t.Fatal("missing created plate_wb ID")
	}

	// Verify relation resolution to exact lane/sample
	rels := asterdoc.ResolveRelations(doc)
	if len(rels) != 1 || len(rels[0].Contexts) != 1 || !rels[0].Contexts[0].Valid {
		t.Fatalf("expected 1 valid resolved relation for WB blot image, got %+v", rels)
	}
	ctx := rels[0].Contexts[0]
	if ctx.ObjectID != wbPlateID || ctx.SubTarget != "A1" || ctx.GroupName != "对照组" {
		t.Fatalf("ExactObjectRef relation context mismatch: %+v", ctx)
	}
	g := asterdoc.BuildSciGraph(doc)
	a1Unit, ok := g.UnitForWell(wbPlateID, "A1")
	if !ok || a1Unit.SampleID != "WB-CTRL-01" {
		t.Fatalf("expected UnitForWell(%s, A1) SampleID=WB-CTRL-01, got ok=%v unit=%+v", wbPlateID, ok, a1Unit)
	}

	// Verify ExactObjectRef edge & ExclusionScope
	edges := asterdoc.BuildSciEdges(doc, g)
	scope := asterdoc.ExclusionScope(edges, wbPlateID+":A1")
	wantScope := []string{"./assets/wb_blot_a1.png", wbPlateID + ":A1"}
	sort.Strings(scope)
	sort.Strings(wantScope)
	if !reflect.DeepEqual(scope, wantScope) {
		t.Fatalf("ExclusionScope(%s:A1) = %v, want %v", wbPlateID, scope, wantScope)
	}
	if slices.Contains(scope, wbPlateID+":B1") {
		t.Fatalf("ExclusionScope leaked to lane B1: %v", scope)
	}

	// Verify normalization calc: 20 ug @ 2 mg/mL = 10 uL, @ 4 mg/mL = 5 uL
	calcRes := asterdoc.EvalCalculator(doc, findSEHModule(doc, "calc-wb-norm").Data)
	if calcRes.Err != nil {
		t.Fatalf("EvalCalculator(calc-wb-norm) error: %v", calcRes.Err)
	}
	if len(calcRes.Rows) != 2 || !sehAlmostEq(calcRes.Rows[0].Amount, 10.0) || !sehAlmostEq(calcRes.Rows[1].Amount, 5.0) {
		t.Fatalf("expected WB loading volumes (10 uL, 5 uL), got %+v", calcRes.Rows)
	}
}

// 5. SEH-08 Vertical Slice: Biofilm Dual-Branch (CV 96-well + CLSM dish sharing group_id)
func TestSEHVerticalSlice_BiofilmDualBranch(t *testing.T) {
	res := astercmd.ExecuteBatch(blankAsterDoc, astercmd.BatchRequest{
		ExpectedHash: astercmd.DocumentHash(blankAsterDoc),
		Operations: []astercmd.Operation{
			{
				CommandID: "block.update",
				Args: map[string]any{
					"module_id": "gt-main",
					"props": map[string]any{
						"rows": []map[string]any{
							{"id": "g-control", "name": "对照组", "role": "control", "independent_n": 3, "technical_repeats": 4},
							{"id": "g-treatment", "name": "生物膜处理组", "role": "treatment", "independent_n": 3, "technical_repeats": 4},
						},
					},
				},
			},
			{
				CommandID: "block.update",
				Args: map[string]any{
					"module_id": "plate-main",
					"props": map[string]any{
						"title": "结晶紫定量 96 孔板",
						"groups": map[string]any{
							"g-control":   []string{"A1", "A2", "A3", "A4", "A5", "A6", "A7", "A8", "A9", "A10", "A11", "A12"},
							"g-treatment": []string{"B1", "B2", "B3", "B4", "B5", "B6", "B7", "B8", "B9", "B10", "B11", "B12"},
						},
						"roles": map[string]any{
							"B1": "sample", "B2": "sample", "B3": "sample", "B4": "sample",
						},
					},
				},
			},
			{
				CommandID: "plate.create",
				ClientRef: "dish_clsm",
				Args:      map[string]any{"title": "CLSM 玻底皿", "format": 6},
			},
			{
				CommandID: "plate.assign_wells",
				Args: map[string]any{
					"plate_id": "dish_clsm",
					"group_id": "g-treatment",
					"wells":    []string{"A1", "A2"},
				},
			},
			{
				CommandID: "asset.embed",
				Args: map[string]any{
					"asset":   "./assets/cv_b2.png",
					"targets": []string{"@plate-main:B2"},
					"role":    "obs",
				},
			},
			{
				CommandID: "asset.embed",
				Args: map[string]any{
					"asset":   "./assets/clsm_a1.png",
					"targets": []string{"@dish_clsm:A1"},
					"role":    "obs",
				},
			},
			{
				CommandID: "lab.plate_exclude",
				Args: map[string]any{
					"plate_id": "plate-main",
					"wells":    []string{"B2"},
					"excluded": true,
				},
			},
		},
	})
	if !res.OK {
		t.Fatalf("ExecuteBatch Biofilm dual-branch failed: %v", res.Error)
	}

	doc, err := asterdoc.Parse(res.NextSource)
	if err != nil {
		t.Fatalf("Parse Biofilm doc failed: %v", err)
	}
	clsmID := res.CreatedIDs["dish_clsm"]
	if clsmID == "" {
		t.Fatal("missing created dish_clsm ID")
	}

	g := asterdoc.BuildSciGraph(doc)
	b2Unit, ok := g.UnitForWell("plate-main", "B2")
	if !ok || !b2Unit.Excluded {
		t.Fatalf("expected plate-main:B2 to be marked Excluded=true, got ok=%v unit=%+v", ok, b2Unit)
	}
	clsmUnit, ok := g.UnitForWell(clsmID, "A1")
	if !ok || clsmUnit.Excluded {
		t.Fatalf("expected %s:A1 NOT to be excluded, got ok=%v unit=%+v", clsmID, ok, clsmUnit)
	}

	edges := asterdoc.BuildSciEdges(doc, g)
	var sawSharedCondition bool
	for _, e := range asterdoc.RelatedObjects(edges, "plate-main:B2") {
		if e.Kind == asterdoc.EdgeSharedCondition && (e.ToID == clsmID+":A1" || e.FromID == clsmID+":A1") {
			sawSharedCondition = true
		}
	}
	if !sawSharedCondition {
		t.Fatalf("expected SharedCondition edge between plate-main:B2 and %s:A1", clsmID)
	}

	// ExclusionScope MUST stay isolated to ExactObjectRef and NEVER leak to CLSM dish
	scope := asterdoc.ExclusionScope(edges, "plate-main:B2")
	wantScope := []string{"./assets/cv_b2.png", "plate-main:B2"}
	sort.Strings(scope)
	if !reflect.DeepEqual(scope, wantScope) {
		t.Fatalf("ExclusionScope(plate-main:B2) = %v, want %v", scope, wantScope)
	}
	for _, forbidden := range []string{clsmID + ":A1", "./assets/clsm_a1.png", clsmID, "g-treatment", "plate-main:B1"} {
		if slices.Contains(scope, forbidden) {
			t.Fatalf("ExclusionScope leaked across SharedCondition to %q: %v", forbidden, scope)
		}
	}
}

// 6. SEH-05 + SEH-12: Human-Agent Round-Trip & Failure Resilience
func TestSEHVerticalSlice_HumanAgentRoundTripAndFailureResilience(t *testing.T) {
	// A. Human creates doc from blankAsterDoc -> Agent edits via astercmd + declarative SceneSpec
	a, tab := newM123TestApp(t, blankAsterDoc)
	ld, err := a.docStore.Open(tab.FilePath)
	if err != nil {
		t.Fatal(err)
	}

	stepID := findFirstKindID(ld.Parsed, "step")
	if stepID == "" {
		t.Fatal("missing step in blankAsterDoc")
	}

	agentBatch := astercmd.ExecuteBatch(ld.Source, astercmd.BatchRequest{
		ExpectedHash: astercmd.DocumentHash(ld.Source),
		Operations: []astercmd.Operation{
			{
				CommandID: "block.insert",
				Args: map[string]any{
					"kind":    "calculator",
					"step_id": stepID,
					"title":   "Agent 插入稀释计算",
					"props": map[string]any{
						"id":           "calc-agent-1",
						"mode":         "dilution",
						"rows":         []any{},
						"formula":      "",
						"stock":        map[string]any{"value": 10, "unit": "mM"},
						"target":       map[string]any{"value": 1, "unit": "mM"},
						"final_volume": map[string]any{"value": 100, "unit": "mL"},
					},
				},
			},
		},
	})
	if !agentBatch.OK {
		t.Fatalf("Agent ExecuteBatch failed: %v", agentBatch.Error)
	}
	if err := ld.ApplyEdit(agentBatch.NextSource); err != nil {
		t.Fatalf("ApplyEdit agent batch: %v", err)
	}

	agentSceneJSON := `{
		"version": "asterviz/v1",
		"id": "agent_pbs_scene",
		"title": "Agent PBS 配液视图",
		"precision": "proportional",
		"nodes": [
			{"id": "bottle_1", "kind": "vessel", "primitive": "container", "part_id": "media_bottle_500ml", "role": "primary", "label": "工作液 100 mL", "fill_frac": 0.5, "bind": "stock_ml"}
		],
		"annotations": [
			{"id": "ann_1", "target_node": "bottle_1", "anchor": "surface", "text": "1× PBS", "priority": 1}
		]
	}`
	spec, parseRes := asterviz.ParseDeclarativeScene([]byte(agentSceneJSON))
	if !parseRes.Valid || parseRes.UsedFallback {
		t.Fatalf("ParseDeclarativeScene failed: %+v", parseRes)
	}

	// Human edits via HumanSceneController & UI controls -> saves to disk -> reloads
	ctrl := asterviz.NewHumanSceneController(spec, asterviz.DensityBody)
	if err := ctrl.SetTitle("人工修订：PBS 配液图"); err != nil {
		t.Fatalf("HumanSceneController.SetTitle: %v", err)
	}
	if err := ctrl.SetAnnotationText("ann_1", "人工核对 1× PBS"); err != nil {
		t.Fatalf("HumanSceneController.SetAnnotationText: %v", err)
	}
	ctrl.SetDensity(asterviz.DensityOperate)
	ttCtrl := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		asterviz.RenderHumanSceneControls(c, theme.GetTokens(c.Theme()), ctrl)
	}, 900, 620)
	ttCtrl.Frame()
	if ctrl.Spec.Title != "人工修订：PBS 配液图" || !ttCtrl.HasText("应用标题") || !ttCtrl.HasText("密度") {
		t.Fatalf("expected HumanSceneControls to render controls with edited title, got title=%q texts=%v", ctrl.Spec.Title, ttCtrl.Texts())
	}

	exportedScene, err := ctrl.ExportSceneJSON()
	if err != nil {
		t.Fatalf("ExportSceneJSON: %v", err)
	}
	humanSave := astercmd.ExecuteBatch(ld.Source, astercmd.BatchRequest{
		ExpectedHash: astercmd.DocumentHash(ld.Source),
		Operations: []astercmd.Operation{
			{
				CommandID: "block.insert",
				Args: map[string]any{
					"kind":    "prose",
					"step_id": stepID,
					"title":   "人工修订场景快照",
					"props": map[string]any{
						"id":   "blk-human-scene",
						"body": exportedScene,
					},
				},
			},
		},
	})
	if !humanSave.OK {
		t.Fatalf("humanSave ExecuteBatch failed: %v", humanSave.Error)
	}
	if err := ld.ApplyEdit(humanSave.NextSource); err != nil {
		t.Fatalf("ApplyEdit humanSave: %v", err)
	}

	// Reload from disk and verify zero data loss
	reloaded, err := vault.NewDocStore(a.vault).Open(tab.FilePath)
	if err != nil {
		t.Fatalf("reload after round-trip: %v", err)
	}
	if !strings.Contains(reloaded.Source, "人工修订：PBS 配液图") || !strings.Contains(reloaded.Source, "人工核对 1× PBS") {
		t.Fatalf("human scene edits lost after disk reload")
	}
	if findSEHModule(reloaded.Parsed, "calc-agent-1") == nil {
		t.Fatalf("agent calculator module lost after human save & reload")
	}

	// B. Failure resilience 1: Save failure preserves draft without corrupting disk
	roDir := filepath.Join(t.TempDir(), "blocked-parent")
	if err := os.WriteFile(roDir, []byte("not-a-dir"), 0644); err != nil {
		t.Fatal(err)
	}
	failPath := filepath.Join(roDir, "doc.asterml")
	draftLD := &vault.LiveDocument{
		RelPath: "doc.asterml",
		AbsPath: failPath,
		Source:  reloaded.Source,
	}
	draftSource := reloaded.Source + "\n<!-- unsaved draft note -->\n"
	draftLD.ApplySourceDraft(draftSource)
	if draftLD.Source != draftSource || !draftLD.Dirty {
		t.Fatalf("expected ApplySourceDraft to preserve in-memory draft on save failure: dirty=%v", draftLD.Dirty)
	}
	failLD := &vault.LiveDocument{
		RelPath: "doc.asterml",
		AbsPath: failPath,
		Source:  reloaded.Source,
	}
	if err := failLD.ApplyEdit(reloaded.Source + "\nfail-write\n"); err == nil {
		t.Fatalf("expected ApplyEdit to fail on blocked parent path")
	}
	if failLD.Source != reloaded.Source {
		t.Fatalf("expected ApplyEdit rollback on write failure to preserve prior Source")
	}

	// C. Failure resilience 2: Doc switch clears/isolates uncommitted preview
	entry2, err := a.vault.CreateExperiment("SEH", "Second-Doc", "2026-12-08", blankAsterDoc)
	if err != nil {
		t.Fatal(err)
	}
	draft, err := a.preparePlateImportDraft(tab.FilePath, []byte("Well,OD450\nA1,0.5\n"), "uncommitted.csv", "", false)
	if err != nil {
		t.Fatal(err)
	}
	draft.Open = true
	a.setPlateImportDraft(draft)
	a.shell.OpenFileInPane(a.shell.ActivePaneID, entry2.RelPath, entry2.Title, shell.ModeEdit, false)
	ttSwitch := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		a.renderPlateImportDialog(entry2.RelPath)
	}, 900, 620)
	ttSwitch.Frame()
	if ttSwitch.HasText("uncommitted.csv") || ttSwitch.HasText("导入仪器数据并归档溯源") {
		t.Fatalf("doc switch leaked uncommitted preview from %s into %s", tab.FilePath, entry2.RelPath)
	}
	a.setPlateImportDraft(nil)

	// D. Failure resilience 3: Run freeze isolates plan vs actuals
	if err := a.appendStepObservation(tab.FilePath, stepID, "deviation", "实测室温偏高至 27°C"); err != nil {
		t.Fatalf("appendStepObservation: %v", err)
	}
	rawPinned, err := os.ReadFile(a.vault.AbsPath(tab.FilePath))
	if err != nil {
		t.Fatal(err)
	}
	fmPinned, _, _ := asterdoc.ScanFrontmatter(string(rawPinned))
	if fmPinned.PlanSnapshot == "" || fmPinned.Stage != "in_progress" {
		t.Fatalf("expected Run freeze to pin plan_snapshot and set stage=in_progress, got %+v", fmPinned)
	}
	pinnedPlan, ok := a.loadPinnedPlanSnapshot(tab.FilePath, fmPinned.PlanSnapshot)
	if !ok || strings.Contains(pinnedPlan, "实测室温偏高") {
		t.Fatalf("pinned plan snapshot missing or polluted by Run actuals: ok=%v", ok)
	}
}

// 7. SEH-11: Idle zero-redraw & continuous interaction P95 frame time
func TestSEHVerticalSlice_PerfAndIdleZeroRedraw(t *testing.T) {
	// Build a multi-module document starting from blankAsterDoc
	res := astercmd.ExecuteBatch(blankAsterDoc, astercmd.BatchRequest{
		ExpectedHash: astercmd.DocumentHash(blankAsterDoc),
		Operations: []astercmd.Operation{
			{
				CommandID: "block.insert",
				Args: map[string]any{
					"kind":    "calculator",
					"step_id": "step-01-prepare",
					"title":   "PBS 稀释计算",
					"props": map[string]any{
						"id":           "calc-perf-1",
						"mode":         "dilution",
						"stock":        map[string]any{"value": 10, "unit": "mM"},
						"target":       map[string]any{"value": 1, "unit": "mM"},
						"final_volume": map[string]any{"value": 500, "unit": "mL"},
					},
				},
			},
			{
				CommandID: "block.insert",
				Args: map[string]any{
					"kind":    "data_table",
					"step_id": "step-01-prepare",
					"title":   "多点读数表",
					"props": map[string]any{
						"id": "dt-perf-1",
						"columns": []map[string]any{
							{"key": "well", "label": "孔位", "value_kind": "text"},
							{"key": "od", "label": "OD450", "value_kind": "number", "unit": "AU"},
						},
						"rows": []map[string]any{
							{"well": "A1", "od": 0.41},
							{"well": "A2", "od": 0.43},
							{"well": "B1", "od": 0.88},
						},
					},
				},
			},
		},
	})
	if !res.OK {
		t.Fatalf("ExecuteBatch multi-module setup failed: %v", res.Error)
	}
	doc, err := asterdoc.Parse(res.NextSource)
	if err != nil {
		t.Fatalf("Parse multi-module doc failed: %v", err)
	}
	proj := asterdoc.BuildCalcProjectionData(doc, findSEHModule(doc, "calc-perf-1"), nil)
	dec := asterviz.ResolveProjection(asterviz.ProjectionRequest{
		ObjectID:      "calc-perf-1",
		ModuleKind:    "calculator",
		Structure:     asterviz.StructSingleDilution,
		ViewportWidth: 1200,
		VolumeML:      proj.TargetVolumeML,
		Operation:     asterviz.OpMix,
	}, asterviz.UserProjectionPrefs{})
	viewData := toAbstractCalcViewData(proj, dec)

	v := &asterdoc.View{
		Doc:      doc,
		Registry: asterdoc.BuiltinRegistry(),
		Mode:     asterdoc.ModeDesign,
	}

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		ui.Column().Children(func() {
			asterviz.RenderAbstractCalculator(c, tok, viewData)
			v.RenderDocumentSheet()
		})
	}, 1200, 820)

	// Warm up initial frame(s)
	tt.Frame()
	for i := 0; i < 5 && tt.FrameRequested(); i++ {
		tt.Frame()
	}

	// Idle zero-redraw check: Advance across idle ticks with zero input
	beforeIdle := tt.Stats()
	for i := 0; i < 10; i++ {
		tt.Advance(16 * time.Millisecond)
	}
	afterIdle := tt.Stats()
	if tt.FrameRequested() {
		t.Fatalf("expected FrameRequested() == false when idle")
	}
	if deltaFrames := afterIdle.Frames - beforeIdle.Frames; deltaFrames != 0 {
		t.Fatalf("expected 0 idle frames, got %d (before=%+v after=%+v)", deltaFrames, beforeIdle, afterIdle)
	}
	if deltaPainted := afterIdle.Painted - beforeIdle.Painted; deltaPainted != 0 {
		t.Fatalf("expected 0 idle painted nodes, got %d", deltaPainted)
	}

	// Continuous interaction P95 frame time over 30 frames (scrolling / resizing)
	const totalFrames = 30
	durations := make([]time.Duration, 0, totalFrames)
	for i := 0; i < totalFrames; i++ {
		w := float32(1180 + (i%5)*20)
		start := time.Now()
		tt.Resize(w, 820)
		tt.Scroll(ui.Point{X: 400, Y: 400}, 0, -24)
		tt.Frame()
		durations = append(durations, time.Since(start))
	}
	slices.Sort(durations)
	p95 := durations[int(float64(len(durations)-1)*0.95)]
	if p95 > 250*time.Millisecond {
		t.Fatalf("continuous interaction P95 frame time too slow: %v (budget 250ms)", p95)
	}
	t.Logf("SEH-11 perf: idle_delta_frames=%d idle_delta_painted=%d continuous_p95=%v total_frames=%d",
		afterIdle.Frames-beforeIdle.Frames, afterIdle.Painted-beforeIdle.Painted, p95, tt.Stats().Frames)
}
