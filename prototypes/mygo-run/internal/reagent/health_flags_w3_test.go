package reagent

import (
	"testing"
	"time"
)

func TestEvaluateHealthIndependentFlagsAndTimezone(t *testing.T) {
	cst := time.FixedZone("UTC+8", 8*3600)
	// 00:30 AM in UTC+8 is still the previous day in UTC; ParseLocalYMD must respect loc.
	nowCST := time.Date(2026, 12, 30, 0, 30, 0, 0, cst)

	// Overlapping near-expiry AND low-stock item must report BOTH booleans true!
	both := EvaluateHealth(LifecycleInput{
		ID:                "r-both",
		Name:              "Anti-CD3",
		ExpiresOn:         "2027-01-10",
		RemainingQty:      5,
		LowStockThreshold: 20,
		QtyUnit:           "uL",
	}, nowCST)
	if !both.ExpiringSoon || !both.LowStock || both.Expired || both.Depleted {
		t.Fatalf("expected ExpiringSoon+LowStock, got %+v", both)
	}
	if both.PrimaryStatus != "near_expiry" {
		t.Fatalf("PrimaryStatus = %q, want near_expiry", both.PrimaryStatus)
	}
	if both.DaysRemaining == nil || *both.DaysRemaining != 11 {
		t.Fatalf("DaysRemaining = %v, want 11 in UTC+8", both.DaysRemaining)
	}

	// Overlapping expired AND low-stock item must keep LowStock true too.
	expLow := EvaluateHealth(LifecycleInput{
		ID:                "r-exp-low",
		Name:              "FBS",
		ExpiresOn:         "2026-12-29",
		RemainingQty:      10,
		LowStockThreshold: 50,
		QtyUnit:           "mL",
	}, nowCST)
	if !expLow.Expired || !expLow.LowStock || expLow.ExpiringSoon || expLow.Depleted {
		t.Fatalf("expected Expired+LowStock, got %+v", expLow)
	}
	if expLow.PrimaryStatus != "expired" {
		t.Fatalf("PrimaryStatus = %q, want expired", expLow.PrimaryStatus)
	}
	if expLow.DaysRemaining == nil || *expLow.DaysRemaining != -1 {
		t.Fatalf("DaysRemaining = %v, want -1 in UTC+8", expLow.DaysRemaining)
	}

	// Depleted masks expiry and low stock flags.
	dep := EvaluateHealth(LifecycleInput{
		ID:                "r-dep",
		Name:              "Trypsin",
		ExpiresOn:         "2026-01-01",
		RemainingQty:      0,
		LowStockThreshold: 10,
		QtyUnit:           "mL",
		HasQtyTracking:    true,
	}, nowCST)
	if !dep.Depleted || dep.Expired || dep.ExpiringSoon || dep.LowStock || dep.PrimaryStatus != "exhausted" {
		t.Fatalf("expected Depleted only, got %+v", dep)
	}

	// Healthy item reports all 4 booleans false and in_stock.
	okItem := EvaluateHealth(LifecycleInput{
		ID:                "r-ok",
		Name:              "PBS",
		ExpiresOn:         "2027-12-30",
		RemainingQty:      500,
		LowStockThreshold: 50,
		QtyUnit:           "mL",
	}, nowCST)
	if okItem.Depleted || okItem.Expired || okItem.ExpiringSoon || okItem.LowStock || okItem.PrimaryStatus != "in_stock" {
		t.Fatalf("expected healthy in_stock, got %+v", okItem)
	}

	// Status-only "expired" without ExpiresOn must still evaluate as expired.
	statusOnly := EvaluateHealth(LifecycleInput{
		ID:     "r-st",
		Name:   "Old Buffer",
		Status: "expired",
	}, nowCST)
	if !statusOnly.Expired || statusOnly.PrimaryStatus != "expired" {
		t.Fatalf("expected status-only expired, got %+v", statusOnly)
	}

	// UTC-8 23:30 check: 2026-12-30 expires today (0 days left), NOT expired!
	pst := time.FixedZone("UTC-8", -8*3600)
	nowPST := time.Date(2026, 12, 30, 23, 30, 0, 0, pst)
	todayExp := EvaluateHealth(LifecycleInput{
		ID:        "r-today",
		Name:      "Enzyme",
		ExpiresOn: "2026-12-30",
	}, nowPST)
	if todayExp.DaysRemaining == nil || *todayExp.DaysRemaining != 0 || todayExp.Expired || !todayExp.ExpiringSoon {
		t.Fatalf("expected 0 days remaining (near_expiry, not expired) in UTC-8, got %+v", todayExp)
	}

	parsed, err := ParseLocalYMD("2026-12-30T15:04:05Z", cst)
	if err != nil || parsed.Location() != cst || parsed.Day() != 30 {
		t.Fatalf("ParseLocalYMD failed: t=%v loc=%v err=%v", parsed, parsed.Location(), err)
	}
}
