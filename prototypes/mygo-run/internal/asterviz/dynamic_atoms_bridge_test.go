package asterviz

import (
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/asterviz/ir"
	"github.com/LLLin000/AsterCore/asterviz/registry"
	"github.com/LLLin000/AsterCore/asterviz/runtime"
	"github.com/LLLin000/AsterCore/docengine"
	"github.com/LLLin000/AsterCore/vizui/asterviz_atoms"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func sampleWave3BDocEngineSource() string {
	return `---
asterml: "2.1"
id: exp-av-bridge
title: Dynamic Atoms Live Doc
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
` + "```" + `

` + "```asterlab" + `
kind: group_table
id: gt_main
schema: 1
rows:
  - id: tx_grad
    name: Gradient
    role: treatment
` + "```" + `

` + "```asterlab" + `
kind: plate
id: p_dose
schema: 1
format: 96
groups:
  tx_grad: [A1, A2, A3]
` + "```" + `
`
}

func testRegistryWithRatioBar() *registry.Registry {
	reg := registry.DefaultRegistry()
	_ = reg.RegisterCustom(&ir.ComponentDef{
		ID:       "ratio_bar",
		Title:    "Ratio Bar",
		Version:  1,
		Tier:     ir.TierL2,
		Origin:   ir.OriginCustom,
		Category: "scientific_primitive",
		PropsSchema: []ir.PropSpec{
			{Name: "label", Type: ir.PropString, Mutability: ir.MutabilityPresentationEditable},
			{Name: "segments", Type: ir.PropJSON, Mutability: ir.MutabilityParamEditable},
		},
	})
	return reg
}

func buildWave3BCompositeIR() *ir.DocumentIR {
	minC := 10.0
	maxC := 500.0
	stepC := 10.0
	return &ir.DocumentIR{
		SchemaVersion: ir.SchemaVersionV1,
		ID:            "wave3b_dynamic_atoms",
		Title:         "Wave 3B Composite View",
		Root:          "root_card",
		StateDecls: []ir.StateDecl{
			{ID: "top_conc", Type: ir.StateNumber, Value: 100.0, Min: &minC, Max: &maxC, Step: &stepC, Unit: "uM"},
			{ID: "ratio_stock", Type: ir.StateNumber, Value: 0.25},
		},
		Nodes: map[string]*ir.ComponentInstance{
			"root_card": {
				ID:    "root_card",
				DefID: "card",
				Title: "Live DocEngine + AsterViz",
				SlotChildren: map[string][]string{
					"children": {"top_row", "sci_row", "p_dose"},
				},
			},
			"top_row": {
				ID:    "top_row",
				DefID: "row",
				SlotChildren: map[string][]string{
					"children": {"conc_metric", "conc_slider"},
				},
			},
			"conc_metric": {
				ID:       "conc_metric",
				DefID:    "metric",
				Props:    map[string]any{"label": "Top Conc", "unit": "uM"},
				Bindings: map[string]string{"value": "$doc.param.top_conc"},
			},
			"conc_slider": {
				ID:       "conc_slider",
				DefID:    "slider",
				Props:    map[string]any{"label": "Adjust Top Conc", "min": 10, "max": 500, "step": 10},
				Bindings: map[string]string{"value": "$state.top_conc"},
			},
			"sci_row": {
				ID:    "sci_row",
				DefID: "row",
				SlotChildren: map[string][]string{
					"children": {"vessel_node", "ratio_node", "curve_node"},
				},
			},
			"vessel_node": {
				ID:    "vessel_node",
				DefID: "container",
				Props: map[string]any{"label": "Stock Tube", "capacity": map[string]any{"value": 15, "unit": "mL"}, "fill_fraction": 0.65},
			},
			"ratio_node": {
				ID:    "ratio_node",
				DefID: "ratio_bar",
				Props: map[string]any{"label": "Dilution Split", "segments": []any{map[string]any{"label": "Stock", "value": 25}, map[string]any{"label": "Buffer", "value": 75}}},
			},
			"curve_node": {
				ID:    "curve_node",
				DefID: "curve",
				Props: map[string]any{"equation": "y = 0.0091x + 0.04", "r_squared": 0.998},
			},
			"p_dose": {
				ID:    "p_dose",
				DefID: "plate",
				Title: "Plate P_DOSE",
				Props: map[string]any{
					"kind":   "plate",
					"id":     "p_dose",
					"schema": 1,
					"format": 96,
					"groups": map[string]any{"tx_grad": []string{"A1", "A2", "A3"}},
				},
			},
		},
	}
}

func TestRenderDynamicDocumentIRLightAndDark(t *testing.T) {
	eng, err := docengine.New(sampleWave3BDocEngineSource())
	if err != nil {
		t.Fatalf("docengine.New: %v", err)
	}
	adapter := runtime.NewLiveDocAdapter(eng)
	doc := buildWave3BCompositeIR()
	rt, err := runtime.NewRuntime(doc, testRegistryWithRatioBar(), adapter)
	if err != nil {
		t.Fatalf("runtime.NewRuntime: %v", err)
	}

	for _, tc := range []struct {
		name string
		tok  tokens.Tokens
	}{
		{name: "light", tok: tokens.LightTokens()},
		{name: "dark", tok: tokens.DarkTokens()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mounted []string
			l3Fn := func(blockID, blockKind string, ctx asterviz_atoms.RenderCtx) ui.Element {
				mounted = append(mounted, blockKind+":"+blockID)
				return ui.Row().Style(
					s.Width(s.Fill),
					s.Padding(float32(ctx.Tok.Spacing8)),
					s.Background(ctx.Tok.Fill1),
					s.Radius(float32(ctx.Tok.ControlRadius)),
				).Children(func() {
					ui.Text("NATIVE_L3_"+blockKind+"_"+blockID).Style(
						s.FontSize(float32(ctx.Tok.TextData)),
						s.TextColor(ctx.Tok.Text),
					)
				})
			}

			tt := ui.NewTesterWith(func() {
				RenderDynamicDocumentIR(doc, rt, eng, tc.tok, asterviz_atoms.DensityBody, l3Fn)
			}, 960, 720, ui.TesterOptions{})
			tt.Frame()

			allTexts := strings.Join(tt.Texts(), " | ")
			if !strings.Contains(allTexts, "Live DocEngine + AsterViz") {
				t.Fatalf("missing root card title in %s", allTexts)
			}
			if !strings.Contains(allTexts, "100") {
				t.Fatalf("expected live $doc.param.top_conc=100 in %s", allTexts)
			}
			if len(mounted) != 1 || mounted[0] != "plate:p_dose" {
				t.Fatalf("expected native L3 plate:p_dose mounted, got %v", mounted)
			}
			if !strings.Contains(allTexts, "NATIVE_L3_plate_p_dose") {
				t.Fatalf("expected rendered L3 marker text in %s", allTexts)
			}
		})
	}
}

func TestAsterLabAtomHostDragHooksAndDispatch(t *testing.T) {
	eng, err := docengine.New(sampleWave3BDocEngineSource())
	if err != nil {
		t.Fatalf("docengine.New: %v", err)
	}
	adapter := runtime.NewLiveDocAdapter(eng)
	doc := buildWave3BCompositeIR()
	rt, err := runtime.NewRuntime(doc, testRegistryWithRatioBar(), adapter)
	if err != nil {
		t.Fatalf("runtime.NewRuntime: %v", err)
	}

	host := NewAsterLabAtomHost(rt, eng, nil)
	if host.Controller() == nil {
		t.Fatalf("expected shared SessionController")
	}

	baseRev := eng.Rev()
	hooks := host.DragHooks("$doc.param.top_conc")
	hooks.OnBegin(100)
	hooks.OnPreview(140)
	hooks.OnPreview(180)
	hooks.OnPreview(220)

	// Rev must stay untouched across ephemeral DragSession previews.
	if eng.Rev() != baseRev {
		t.Fatalf("expected Rev=%d during preview, got %d", baseRev, eng.Rev())
	}
	prevSnap, ok := host.LastPreview("$doc.param.top_conc")
	if !ok || !prevSnap.Ephemeral {
		t.Fatalf("expected ephemeral preview snapshot stored for binding")
	}
	if got := prevSnap.Derived["param.top_conc"]; got != 220.0 {
		t.Fatalf("expected preview derived param.top_conc=220, got %v", got)
	}

	// Single commit bumps Rev exactly once and persists to live docengine + adapter.
	hooks.OnCommit(100, 240)
	if eng.Rev() != baseRev+1 {
		t.Fatalf("expected Rev=%d after single commit, got %d", baseRev+1, eng.Rev())
	}
	reader := NewRuntimeEvalReader(rt, eng, adapter)
	val, ok := reader.ReadDoc("$doc.param.top_conc")
	if !ok || val != 240.0 {
		t.Fatalf("expected ReadDoc($doc.param.top_conc)=240, got ok=%v val=%v", ok, val)
	}

	// SetState updates runtime.Runtime state cleanly.
	host.SetState("top_conc", 300.0)
	sv, ok := reader.GetState("top_conc")
	if !ok || sv != 300.0 {
		t.Fatalf("expected runtime state top_conc=300, got ok=%v val=%v", ok, sv)
	}

	// Cancel leaves Rev untouched.
	hooks.OnBegin(240)
	hooks.OnPreview(400)
	hooks.OnCancel(240)
	if eng.Rev() != baseRev+1 {
		t.Fatalf("expected Cancel to leave Rev=%d, got %d", baseRev+1, eng.Rev())
	}

	// DispatchAction undo reverts the committed 240 param edit.
	host.DispatchAction("docengine.undo", nil)
	valUndo, ok := reader.ReadDoc("$doc.param.top_conc")
	if !ok || valUndo != 100.0 {
		t.Fatalf("expected docengine.undo to restore top_conc=100, got ok=%v val=%v", ok, valUndo)
	}
}
