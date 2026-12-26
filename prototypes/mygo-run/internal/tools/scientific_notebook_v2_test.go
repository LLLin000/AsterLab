package tools

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
	"asterlab-mygo-prototype/modules/runs"
)

func TestScientificNotebookV2_PantryVendorFieldInModalAndList(t *testing.T) {
	item := runs.PantryItem{
		ID:       "rg-gelma",
		Name:     "GelMA-60 水凝胶前驱体",
		Location: "-20°C 冻存盒",
	}
	meta := PantryItemMeta{
		Vendor:    "EFL",
		CatalogNo: "EFL-GM-60",
		LotNo:     "LOT-2026A",
	}

	if got := formatPantryVendorCatalogMeta(meta.Vendor, meta.CatalogNo); got != "EFL · EFL-GM-60" {
		t.Fatalf("formatPantryVendorCatalogMeta = %q, want %q", got, "EFL · EFL-GM-60")
	}
	if got := formatPantryVendorCatalogMeta("CST", "CST #4060"); got != "CST #4060" {
		t.Fatalf("formatPantryVendorCatalogMeta should avoid duplicating vendor prefix, got %q", got)
	}

	w := New(Callbacks{})
	w.Pantry.Items = []runs.PantryItem{item}
	w.PantryMeta = map[string]PantryItemMeta{item.ID: meta}
	w.OpenPantryDetail(item)

	if !w.PantryDialogOpen || w.pantryDraftMeta.Vendor != "EFL" {
		t.Fatalf("expected PantryDialogOpen with Vendor=EFL, open=%v vendor=%q", w.PantryDialogOpen, w.pantryDraftMeta.Vendor)
	}

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		w.renderPantryDetailDialog()
	}, 980, 760)
	defer tt.Close()
	tt.Frame()

	if !tt.HasText("供应商 (Vendor)") || !tt.HasText("货号 (Catalog #)") {
		t.Fatalf("expected both 供应商 (Vendor) and 货号 (Catalog #) visible in reagent edit modal, texts=%v", tt.Texts())
	}
}

func TestScientificNotebookV2_VivariumCardFrontGroupBadgeAndOccupancyCapacity(t *testing.T) {
	cg4of5 := VivariumCage{
		ID:        "cg-db101",
		CageCode:  "DB101",
		Species:   labsticker.AnimalMouseBlack,
		Strain:    "BKS-db/db",
		Group:     "ExoGel-DM协同组",
		MaleCount: 4,
		Status:    "in_study",
		Room:      "SPF-A",
		RackPos:   "R1-C2",
		IACUCNo:   "IACUC-2026-088",
	}
	if got := cg4of5.CageOccupancyCapacity(); got != 5 {
		t.Fatalf("expected 5-mouse cage capacity=5 at 4 mice, got %d", got)
	}

	cgCustom := cg4of5
	cgCustom.MaxCapacity = 6
	if got := cgCustom.CageOccupancyCapacity(); got != 6 {
		t.Fatalf("expected explicit MaxCapacity=6 honored, got %d", got)
	}

	now := time.Date(2026, 8, 15, 9, 0, 0, 0, time.UTC)
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		RenderVivariumPreviewCards(tok, []VivariumCage{cg4of5}, now)
	}, 860, 420)
	defer tt.Close()
	tt.Frame()

	if !tt.HasText("ExoGel-DM协同组") {
		t.Fatalf("expected group badge 'ExoGel-DM协同组' visible on cage card front, texts=%v", tt.Texts())
	}
	// Verify occupancy ratio bar accessible label reflects 4/5 (80%) instead of 4/4 (100%).
	if _, ok := tt.Find("DB101 存栏 4/5（4♂/0♀）"); !ok {
		t.Fatalf("expected occupancy bar label 'DB101 存栏 4/5（4♂/0♀）' to be rendered")
	}
}
