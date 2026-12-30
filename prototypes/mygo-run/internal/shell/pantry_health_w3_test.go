package shell

import (
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/theme"
)

func TestPantryHealthUnifiedAcrossHomeAndRightDrawer(t *testing.T) {
	today := time.Date(2026, 12, 30, 0, 0, 0, 0, time.Local)
	s := &Shell{
		TodayDate: "2026-12-30",
		PantryItems: []QuickPantryItem{
			// Simultaneously near-expiry AND low-stock!
			{ID: "p-both", Name: "Anti-CD3", Status: "near_expiry", IsNearExpiry: true, IsLowStock: true, ExpiresOn: "2027-01-05"},
			// Pure low-stock (previously invisible on Home!)
			{ID: "p-low", Name: "BSA Powder", Status: "low", IsLowStock: true},
			// Depleted (status-only, without explicit IsDepleted bool)
			{ID: "p-dep", Name: "Trypsin", Status: "exhausted"},
			// Healthy
			{ID: "p-ok", Name: "PBS 1X", Status: "in_stock", ExpiresOn: "2027-12-30"},
		},
	}
	s.EnsureTabs()
	s.OpenPantryTab()
	s.SetRightDrawer(true, 0)

	// 1. Home alert items must include all 3 unhealthy items (depleted, near+low, low) and exclude healthy.
	alerts := s.homeExpiryAlertItems()
	if len(alerts) != 3 {
		t.Fatalf("homeExpiryAlertItems count = %d, want 3 (got %+v)", len(alerts), alerts)
	}
	if alerts[0].ID != "p-dep" || alerts[1].ID != "p-both" || alerts[2].ID != "p-low" {
		t.Fatalf("unexpected alert priority order: %s, %s, %s", alerts[0].ID, alerts[1].ID, alerts[2].ID)
	}

	// 2. Multi-dimensional health flags agree across both surfaces.
	hBoth := s.PantryItems[0].HealthFlags(today)
	if !hBoth.ExpiringSoon || !hBoth.LowStock || hBoth.PrimaryStatus != "near_expiry" {
		t.Fatalf("unexpected HealthFlags for p-both: %+v", hBoth)
	}
	if gotTag := drawerPantryHealthTags(hBoth); gotTag != "临期 · 偏低" {
		t.Fatalf("drawerPantryHealthTags(p-both) = %q, want %q", gotTag, "临期 · 偏低")
	}

	// 3. Render Right Drawer pantry summary and verify independent counts + combined badge.
	tt := render(s.RenderSplitView, 1280, 820)
	tt.Frame()
	if !tt.HasText("临期 · 偏低") {
		t.Fatalf("expected Right Drawer to show combined badge '临期 · 偏低'")
	}
	if !tt.HasText("BSA Powder") || !tt.HasText("Trypsin") || !tt.HasText("Anti-CD3") {
		t.Fatalf("expected all 3 unhealthy reagents visible in Right Drawer")
	}

	// 4. Anomaly summary for document-matched reagents counts multi-dim flags identically.
	s.CurrentMatchedReagents = []MatchedReagentItem{
		{ID: "p-both", Name: "Anti-CD3", Status: "near_expiry", ExpiresOn: "2027-01-05"},
		{ID: "p-low", Name: "BSA Powder", Status: "low"},
	}
	summary, _ := s.reagentAnomalySummary(theme.GetTokens(nil))
	if !strings.Contains(summary, "1 项临期") || !strings.Contains(summary, "1 项偏低") {
		t.Fatalf("unexpected reagentAnomalySummary: %q", summary)
	}
}
