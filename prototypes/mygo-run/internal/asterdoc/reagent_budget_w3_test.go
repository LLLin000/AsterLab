package asterdoc

import (
	"math"
	"testing"
	"time"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
)

func TestReagentBudgetLiveVsFrozenBinding_XC006(t *testing.T) {
	pantryStock := map[string]ReagentCapsuleInfo{
		"dmem": {ID: "dmem", Name: "DMEM", RemainingQty: 0.25, QtyUnit: "L"}, // 0.25 L == 250 mL
		"ab-1": {ID: "ab-1", Name: "Anti-CD3", RemainingQty: 12, QtyUnit: "uL"},
		"buf":  {ID: "buf", Name: "Tris", RemainingQty: 50, QtyUnit: "g"}, // incompatible with mL
	}
	deductCalls := 0
	v := &View{
		Mode: ModeDesign,
		LookupPantryReagent: func(key string) (ReagentCapsuleInfo, bool) {
			info, ok := pantryStock[key]
			return info, ok
		},
		OnDeductPantryReagent: func(string, float64, string, string, string) (ReagentCapsuleInfo, error) {
			deductCalls++
			return ReagentCapsuleInfo{}, nil
		},
	}

	rawData := map[string]any{
		"kind":      "data_table",
		"id":        "bud-1",
		"schema_id": "reagent_budget",
		"rows": []any{
			map[string]any{"item_id": "i1", "name": "DMEM", "pantry_uri": "pantry://item/dmem", "required_qty": 100.0, "available_stock": 500.0, "unit": "mL"},
			map[string]any{"item_id": "i2", "name": "Anti-CD3", "pantry_uri": "pantry://ab-1", "required_qty": 20.0, "available_stock": 50.0, "unit": "uL"},
			map[string]any{"item_id": "i3", "name": "Tris", "pantry_uri": "pantry://buf", "required_qty": 10.0, "available_stock": 99.0, "unit": "mL"},
		},
	}
	model, ok := coreasterdoc.ParseReagentBudget(rawData)
	if !ok {
		t.Fatal("failed to parse reagent_budget fixture")
	}

	// 1. Live editable design mode pulls live Pantry stock + converts L -> mL without mutating Pantry.
	liveModel, st := resolveReagentBudgetBinding(v, rawData, model, true)
	if st.Mode != "live_drifted" || st.DriftedRows != 2 || st.UnitMismatches != 1 {
		t.Fatalf("unexpected live binding state: %+v", st)
	}
	if math.Abs(liveModel.Items[0].AvailableStock-250.0) > 1e-6 || liveModel.Items[0].Unit != "mL" {
		t.Fatalf("expected 0.25 L converted to 250 mL, got %.4f %s", liveModel.Items[0].AvailableStock, liveModel.Items[0].Unit)
	}
	if math.Abs(liveModel.Items[1].AvailableStock-12.0) > 1e-6 {
		t.Fatalf("expected live stock 12 uL for ab-1, got %.4f", liveModel.Items[1].AvailableStock)
	}
	// Incompatible unit dimension (g vs mL) must NOT overwrite snapshot value.
	if math.Abs(liveModel.Items[2].AvailableStock-99.0) > 1e-6 {
		t.Fatalf("incompatible unit must keep original snapshot 99, got %.4f", liveModel.Items[2].AvailableStock)
	}
	if deductCalls != 0 {
		t.Fatalf("live lookup must never silently mutate Pantry inventory, deductCalls=%d", deductCalls)
	}

	// 2. Freeze snapshot for completed/sealed experiment; subsequent Pantry depletion must NEVER alter it.
	frozenData := FreezeReagentBudgetSnapshot(rawData, time.Date(2026, 12, 30, 12, 0, 0, 0, time.Local))
	pantryStock["dmem"] = ReagentCapsuleInfo{ID: "dmem", Name: "DMEM", RemainingQty: 0, QtyUnit: "L"}
	pantryStock["ab-1"] = ReagentCapsuleInfo{ID: "ab-1", Name: "Anti-CD3", RemainingQty: 0, QtyUnit: "uL"}

	frozenModel, fst := resolveReagentBudgetBinding(v, frozenData, model, true)
	if fst.Mode != "frozen" || fst.SnapshotAt == "" {
		t.Fatalf("expected frozen binding with snapshot_at, got %+v", fst)
	}
	if math.Abs(frozenModel.Items[0].AvailableStock-500.0) > 1e-6 || math.Abs(frozenModel.Items[1].AvailableStock-50.0) > 1e-6 {
		t.Fatalf("frozen snapshot must ignore later Pantry changes, got %+v", frozenModel.Items)
	}

	// 3. Non-design / ReadOnly mode also freezes read-only without explicit snapshot_at.
	v.Mode = ModeRun
	runModel, rst := resolveReagentBudgetBinding(v, rawData, model, false)
	if rst.Mode != "frozen" || math.Abs(runModel.Items[0].AvailableStock-500.0) > 1e-6 {
		t.Fatalf("expected Run mode to freeze historical snapshot, got state=%+v items=%+v", rst, runModel.Items)
	}

	// 4. Missing Pantry entity degrades gracefully without wiping stored stock.
	v.Mode = ModeDesign
	v.LookupPantryReagent = func(string) (ReagentCapsuleInfo, bool) { return ReagentCapsuleInfo{}, false }
	missModel, mst := resolveReagentBudgetBinding(v, rawData, model, true)
	if mst.Mode != "missing" || mst.MissingRows != 3 || math.Abs(missModel.Items[0].AvailableStock-500.0) > 1e-6 {
		t.Fatalf("expected graceful missing fallback preserving snapshot, got state=%+v items=%+v", mst, missModel.Items)
	}
}
