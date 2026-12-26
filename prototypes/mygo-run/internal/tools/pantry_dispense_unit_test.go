package tools

import (
	"strings"
	"testing"

	"asterlab-mygo-prototype/modules/runs"
)

func TestQuickDispensePantryItemStrictUnitValidation(t *testing.T) {
	ws := New(Callbacks{})
	ws.PantryLoaded = true
	ws.pantryMetaLoaded = true
	ws.Pantry = runs.PantryLedger{
		Items: []runs.PantryItem{
			{ID: "item-ml", Name: "DMEM 培养基", Location: "4℃"},
			{ID: "item-vial", Name: "冻存细胞", Location: "-80℃"},
		},
	}
	ws.PantryMeta = map[string]PantryItemMeta{
		"item-ml":   {RemainingQty: 50, QtyUnit: "mL"},
		"item-vial": {RemainingQty: 5, QtyUnit: "管"},
	}

	// Incompatible mass vs volume MUST fail with [UNIT_MISMATCH] and leave stock untouched.
	err := ws.QuickDispensePantryItem("item-ml", 10, "mg", "张研究员")
	if err == nil || !strings.Contains(err.Error(), "[UNIT_MISMATCH]") || !strings.Contains(err.Error(), "hint:") {
		t.Fatalf("expected [UNIT_MISMATCH] with hint for mg from mL, got: %v", err)
	}
	if ws.PantryMeta["item-ml"].RemainingQty != 50 {
		t.Fatalf("stock mutated on unit mismatch: remaining=%v", ws.PantryMeta["item-ml"].RemainingQty)
	}

	// Compatible volume conversion (500 uL -> 0.5 mL) succeeds.
	if err := ws.QuickDispensePantryItem("item-ml", 500, "μL", "张研究员"); err != nil {
		t.Fatalf("expected compatible volume dispense to succeed, got: %v", err)
	}
	if ws.PantryMeta["item-ml"].RemainingQty != 49.5 {
		t.Fatalf("expected 49.5 mL remaining, got %v", ws.PantryMeta["item-ml"].RemainingQty)
	}

	// Identical custom unit (1 管 from 5 管) succeeds.
	if err := ws.QuickDispensePantryItem("item-vial", 1, "管", "张研究员"); err != nil {
		t.Fatalf("expected identical custom unit dispense to succeed, got: %v", err)
	}
	if ws.PantryMeta["item-vial"].RemainingQty != 4 {
		t.Fatalf("expected 4 管 remaining, got %v", ws.PantryMeta["item-vial"].RemainingQty)
	}
}
