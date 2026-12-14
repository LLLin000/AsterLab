package asterdoc

import (
	"strings"
	"testing"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
)

func TestEvalCalculator_ExplicitMultiPlateBindingAndStrictValidation(t *testing.T) {
	twoPlateSrc := `---
title: Multi-Plate Strict Binding Test
---

` + "```asterlab" + `
kind: group_table
id: grp-1
schema: 1
rows:
  - id: ctrl
    name: Control
    role: control
    independent_n: 1
    technical_repeats: 3
  - id: blank
    name: Blank
    role: blank
    independent_n: 1
    technical_repeats: 3
  - id: t1
    name: Drug
    role: treatment
    independent_n: 2
    technical_repeats: 3
` + "```" + `

` + "```asterlab" + `
kind: plate
id: plate-a
schema: 1
format: 96
title: Plate A
groups:
  ctrl: [B2, B3, B4]
  blank: [H10, H11, H12]
roles:
  B2: vehicle
  B3: vehicle
  B4: vehicle
  H10: blank
  H11: blank
  H12: blank
` + "```" + `

` + "```asterlab" + `
kind: plate
id: plate-b
schema: 1
format: 96
title: Plate B
groups:
  t1: [C2, C3, C4, C5, C6, C7]
roles:
  C2: sample
  C3: sample
  C4: sample
  C5: sample
  C6: sample
  C7: sample
` + "```" + `

` + "```asterlab" + `
kind: plate
id: plate-empty
schema: 1
format: 96
title: Empty Plate
groups: {}
` + "```" + `
`
	doc, err := Parse(twoPlateSrc)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// 1. Explicit plate_ref=plate-b resolves ONLY Plate B (6 wells), NOT Plate A (6 occupied / 3 seeded)!
	resB := EvalCalculator(doc, map[string]any{
		"kind":      "calculator",
		"mode":      "ratio_dilution",
		"plate_ref": "plate-b",
		"inputs": map[string]any{
			"source_mode":          "bound",
			"target_scope":         "all_occupied_wells",
			"ratio_denom":          10,
			"volume_per_target_ul": 100,
			"overage_pct":          10,
		},
	})
	if resB.Err != nil || !strings.Contains(resB.Summary, "6 孔") {
		t.Fatalf("expected Plate B to resolve 6 wells cleanly, got err=%v summary=%q", resB.Err, resB.Summary)
	}

	// 2. Reversing plate order in doc MUST still resolve Plate B = 6 wells and Plate A = 3 cell_seeded_wells
	reorderedSrc := strings.Replace(twoPlateSrc, "id: plate-a", "id: plate-tmp", 1)
	reorderedSrc = strings.Replace(reorderedSrc, "id: plate-b", "id: plate-a", 1)
	reorderedSrc = strings.Replace(reorderedSrc, "id: plate-tmp", "id: plate-b", 1)
	docRev, err := Parse(reorderedSrc)
	if err != nil {
		t.Fatalf("Parse reversed failed: %v", err)
	}
	resRev := EvalCalculator(docRev, map[string]any{
		"kind":      "calculator",
		"mode":      "seeding",
		"plate_ref": "plate-b", // now points to the 3 seeded + 3 blank plate!
		"inputs": map[string]any{
			"source_mode":           "bound",
			"target_scope":          "cell_seeded_wells",
			"target_cells_per_well": 5000,
			"volume_per_well_ul":    100,
			"overage_pct":           10,
		},
	})
	if resRev.Err != nil || !strings.Contains(resRev.Summary, "3 孔") {
		t.Fatalf("expected reordered plate-b to resolve 3 seeded wells, got err=%v summary=%q", resRev.Err, resRev.Summary)
	}

	// 3. Unbound container in bound mode MUST fail with explicit error (NO silent pick-first-plate or fallback=1!)
	resUnbound := EvalCalculator(doc, map[string]any{
		"kind": "calculator",
		"mode": "ratio_dilution",
		"inputs": map[string]any{
			"source_mode":          "bound",
			"target_scope":         "all_occupied_wells",
			"ratio_denom":          10,
			"volume_per_target_ul": 100,
			"overage_pct":          10,
		},
	})
	if resUnbound.Err == nil || len(resUnbound.Rows) != 0 {
		t.Fatalf("expected error on unbound bound-mode calculator, got err=%v rows=%+v", resUnbound.Err, resUnbound.Rows)
	}

	// 4. Deleted/missing container ref MUST fail loudly (NO silent fallback to plate-a or 1 well)
	resDeleted := EvalCalculator(doc, map[string]any{
		"kind":      "calculator",
		"mode":      "ratio_dilution",
		"plate_ref": "plate-deleted",
		"inputs": map[string]any{
			"source_mode":          "bound",
			"target_scope":         "all_occupied_wells",
			"ratio_denom":          10,
			"volume_per_target_ul": 100,
			"overage_pct":          10,
		},
	})
	if resDeleted.Err == nil || len(resDeleted.Rows) != 0 {
		t.Fatalf("expected error on deleted container ref, got err=%v rows=%+v", resDeleted.Err, resDeleted.Rows)
	}

	// 5. Empty plate (0 resolved wells) MUST fail loudly (NO silent fallback to 1 well)
	resEmpty := EvalCalculator(doc, map[string]any{
		"kind":      "calculator",
		"mode":      "ratio_dilution",
		"plate_ref": "plate-empty",
		"inputs": map[string]any{
			"source_mode":          "bound",
			"target_scope":         "all_occupied_wells",
			"ratio_denom":          10,
			"volume_per_target_ul": 100,
			"overage_pct":          10,
		},
	})
	if resEmpty.Err == nil || len(resEmpty.Rows) != 0 {
		t.Fatalf("expected error on empty plate binding, got err=%v rows=%+v", resEmpty.Err, resEmpty.Rows)
	}

	// 6. Standalone manual calculation works with zero plates in document; target_well_count=0 fails loudly
	emptyDoc, _ := Parse("---\ntitle: No Plate\n---\n")
	resManual := EvalCalculator(emptyDoc, map[string]any{
		"kind": "calculator",
		"mode": "ratio_dilution",
		"inputs": map[string]any{
			"source_mode":          "manual",
			"target_well_count":    15,
			"ratio_denom":          10,
			"volume_per_target_ul": 100,
			"overage_pct":          10,
		},
	})
	if resManual.Err != nil || !strings.Contains(resManual.Summary, "15 孔") {
		t.Fatalf("expected manual 15-well calc to succeed without plate, got err=%v summary=%q", resManual.Err, resManual.Summary)
	}
	resManualZero := EvalCalculator(emptyDoc, map[string]any{
		"kind": "calculator",
		"mode": "ratio_dilution",
		"inputs": map[string]any{
			"source_mode":          "manual",
			"target_well_count":    0,
			"ratio_denom":          10,
			"volume_per_target_ul": 100,
			"overage_pct":          10,
		},
	})
	if resManualZero.Err == nil {
		t.Fatalf("expected manual mode with target_well_count=0 to fail")
	}

	// 7. Strict scientific validation: dilution_factor <= 0 and non-integer square_counts MUST fail cleanly (zero silent coercion/rounding)
	for _, dil := range []float64{0, -2} {
		resBadDil := EvalCalculator(doc, map[string]any{
			"kind":      "calculator",
			"mode":      "seeding",
			"plate_ref": "plate-a",
			"inputs": map[string]any{
				"source_mode":     "bound",
				"dilution_factor": dil,
				"square_counts":   []any{75, 76, 74, 75},
			},
		})
		if resBadDil.Err == nil || !strings.Contains(resBadDil.Err.Error(), "稀释倍数") {
			t.Fatalf("expected explicit error for dilution_factor=%v, got %v", dil, resBadDil.Err)
		}
	}
	resFloatSq := EvalCalculator(doc, map[string]any{
		"kind":      "calculator",
		"mode":      "seeding",
		"plate_ref": "plate-a",
		"inputs": map[string]any{
			"source_mode":     "bound",
			"dilution_factor": 2,
			"square_counts":   []any{75.4, 76, 74, 75},
		},
	})
	if resFloatSq.Err == nil || !strings.Contains(resFloatSq.Err.Error(), "非负整数") {
		t.Fatalf("expected explicit error for non-integer square_counts 75.4, got %v", resFloatSq.Err)
	}

	// 8. Operations registry, unknown OperationID rejection, invalid numeric inputs, and explicit_wells resolution
	srcOps := twoPlateSrc + "\n```asterlab\nkind: calculator\nid: op-seed-1\nschema: 1\nmode: seeding\nplate_ref: plate-a\ninputs:\n  operation_id: seed-plate-a\n  source_mode: bound\n  target_scope: cell_seeded_wells\n```\n"
	docOps, err := Parse(srcOps)
	if err != nil {
		t.Fatalf("Parse docOps: %v", err)
	}
	opCtx := BuildDocPlateOperationContext(docOps)
	if _, ok := opCtx.Operations["seed-plate-a"]; !ok {
		t.Fatalf("expected BuildDocPlateOperationContext to register seed-plate-a, got %+v", opCtx.Operations)
	}
	if _, err := coreasterdoc.ResolveOperationTargetInContext(opCtx, coreasterdoc.OperationTargetRef{
		ContainerID: "plate-a",
		OperationID: "missing-op-id",
		Scope:       coreasterdoc.ScopeCellSeededWells,
	}); err == nil {
		t.Fatalf("expected unknown OperationID error")
	}
	resUnknownOp := EvalCalculator(docOps, map[string]any{
		"kind":         "calculator",
		"mode":         "ratio_dilution",
		"plate_ref":    "plate-a",
		"operation_id": "nonexistent-op",
		"inputs": map[string]any{
			"source_mode":  "bound",
			"target_scope": "all_occupied_wells",
			"ratio_denom":  10,
		},
	})
	if resUnknownOp.Err == nil {
		t.Fatalf("expected EvalCalculator to reject nonexistent operation_id")
	}
	resBadRatio := EvalCalculator(docOps, map[string]any{
		"kind":      "calculator",
		"mode":      "ratio_dilution",
		"plate_ref": "plate-a",
		"inputs": map[string]any{
			"source_mode":          "bound",
			"target_scope":         "all_occupied_wells",
			"ratio_denom":          0.5,
			"volume_per_target_ul": 100,
		},
	})
	if resBadRatio.Err == nil || !strings.Contains(resBadRatio.Err.Error(), "稀释比例") {
		t.Fatalf("expected ratio_denom<=1 error instead of silent fallback, got %v", resBadRatio.Err)
	}
	resExplicit := EvalCalculator(docOps, map[string]any{
		"kind":      "calculator",
		"mode":      "ratio_dilution",
		"plate_ref": "plate-a",
		"inputs": map[string]any{
			"source_mode":          "bound",
			"target_scope":         "explicit_selection",
			"explicit_wells":       []any{"B2", "B3"},
			"ratio_denom":          10,
			"volume_per_target_ul": 100,
			"overage_pct":          10,
		},
	})
	if resExplicit.Err != nil || !strings.Contains(resExplicit.Summary, "2 孔") {
		t.Fatalf("expected explicit_wells=[B2,B3] to resolve 2 wells, got err=%v summary=%q", resExplicit.Err, resExplicit.Summary)
	}
}
