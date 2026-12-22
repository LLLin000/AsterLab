package asterdoc

import (
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/docengine"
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

		if !tt.HasText("Unpin") {
			t.Fatalf("dark=%v expected Unpin button in plate well bar for selected pinned well, texts=%v", dark, tt.Texts())
		}
		if !tt.HasText("锁定溯源") {
			t.Fatalf("dark=%v expected provenance strip for pinned/diverging wells", dark)
		}
	}

	// Clicking Unpin removes the pinned override via docengine.UnpinOverrideCmd.
	vClick := newView()
	tt := ui.NewTesterWith(func() {
		ui.Current().SetTheme(theme.Palette(false))
		vClick.Render()
	}, 1024, 768, ui.TesterOptions{})
	tt.Frame()
	if err := tt.Click("Unpin"); err != nil {
		t.Fatalf("click Unpin: %v", err)
	}
	tt.Frame()
	prov, ok := vClick.WellProvenance("p_dose", "A2", "concentration")
	if !ok || prov.Pinned {
		t.Fatalf("expected A2 unpinned after clicking Unpin, got ok=%v %+v", ok, prov)
	}
}
