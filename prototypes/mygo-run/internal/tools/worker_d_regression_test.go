package tools

import (
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/reagent"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
	"asterlab-mygo-prototype/internal/vivarium"
	"asterlab-mygo-prototype/modules/runs"
)

func TestWorkerDEffectivePantryItemStatusAndRestockTransition(t *testing.T) {
	asOf := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
	items := []runs.PantryItem{
		{ID: "lap", Name: "LAP 光引发剂", Location: "4°C 冷藏架", Status: "unopened", Revision: 1},
		{ID: "pbs", Name: "1× 无菌 PBS", Location: "4°C 冷藏架", Status: "opened", OpenedOn: "2026-12-01", Revision: 1},
		{ID: "legacy", Name: "历史未追踪试剂", Location: "常温避光", Status: "unopened", Revision: 1},
	}

	var upserts []runs.PantryUpsert
	w := New(Callbacks{
		ListPantry: func() (runs.PantryLedger, error) {
			return runs.PantryLedger{AsOf: "2026-12-27", Items: items}, nil
		},
		UpsertPantry: func(in runs.PantryUpsert) (runs.PantryItem, error) {
			upserts = append(upserts, in)
			for i := range items {
				if items[i].ID == in.ID {
					items[i].Exhausted = in.Exhausted
					items[i].OpenedOn = in.OpenedOn
					items[i].Revision++
					switch {
					case in.Exhausted:
						items[i].Status = "exhausted"
					case in.OpenedOn != "":
						items[i].Status = "opened"
					default:
						items[i].Status = "unopened"
					}
					return items[i], nil
				}
			}
			return runs.PantryItem{}, nil
		},
	})
	w.PantryLoaded = true
	w.Pantry = runs.PantryLedger{AsOf: "2026-12-27", Items: append([]runs.PantryItem(nil), items...)}
	w.pantryMetaLoaded = true
	w.PantryMeta = map[string]PantryItemMeta{
		"lap":    {RemainingQty: 0, QtyUnit: "g", LowStockThreshold: 0},
		"pbs":    {RemainingQty: 5, QtyUnit: "mL", LowStockThreshold: 10},
		"legacy": {},
	}

	// 1. 0 g with LowStockThreshold==0 MUST classify as "exhausted"
	if got := w.EffectivePantryItemStatus(w.Pantry.Items[0], w.MetaForPantryItem(w.Pantry.Items[0])); got != "exhausted" {
		t.Fatalf("0 g item with min=0: got %q, want %q", got, "exhausted")
	}
	if got := ClassifyPantryItemStatusAt(w.Pantry.Items[0], w.MetaForPantryItem(w.Pantry.Items[0]), asOf); got != "exhausted" {
		t.Fatalf("ClassifyPantryItemStatusAt 0 g item: got %q, want %q", got, "exhausted")
	}

	// 2. RemainingQty <= LowStockThreshold MUST classify as "low"
	if got := w.EffectivePantryItemStatus(w.Pantry.Items[1], w.MetaForPantryItem(w.Pantry.Items[1])); got != "low" {
		t.Fatalf("low stock item (5 <= 10): got %q, want %q", got, "low")
	}

	// 3. Untracked legacy empty metadata stays "in_stock"
	if got := w.EffectivePantryItemStatus(w.Pantry.Items[2], w.MetaForPantryItem(w.Pantry.Items[2])); got != "in_stock" {
		t.Fatalf("untracked legacy item: got %q, want %q", got, "in_stock")
	}

	// 4. QuickDispensePantryItem transitions unopened -> exhausted when qty reaches 0
	w.PantryMeta["lap"] = PantryItemMeta{RemainingQty: 1, QtyUnit: "g", LowStockThreshold: 0}
	if err := w.QuickDispensePantryItem("lap", -1, "g", "小林"); err != nil {
		t.Fatalf("QuickDispensePantryItem: %v", err)
	}
	if !w.Pantry.Items[0].Exhausted || w.Pantry.Items[0].Status != "exhausted" {
		t.Fatalf("expected item status transitioned to exhausted after 1g->0g deduct, got item=%+v", w.Pantry.Items[0])
	}
	if len(upserts) == 0 || !upserts[len(upserts)-1].Exhausted {
		t.Fatalf("expected UpsertPantry called with Exhausted=true, got %+v", upserts)
	}

	// 5. Opening Reagent Detail modal on exhausted item shows 已耗尽 badge;
	// clicking + 记入库 5 份 (applyDraftStockTx) MUST immediately flip live status & badge to 已开封!
	w.OpenPantryDetail(w.Pantry.Items[0])
	if w.pantryStatusIdx != 2 {
		t.Fatalf("expected exhausted reagent modal to open with pantryStatusIdx=2, got %d", w.pantryStatusIdx)
	}
	draftBefore, metaBefore := w.draftPantryBadgeItemAndMeta(w.Pantry.Items[0])
	if key, lbl := pantryEffectiveStatusKey(draftBefore, metaBefore, asOf); key != "exhausted" || lbl != "已耗尽" {
		t.Fatalf("expected initial modal badge (exhausted, 已耗尽), got (%q, %q)", key, lbl)
	}

	w.applyDraftStockTx(reagent.TxIn, 5, "采购入库")
	if w.pantryStatusIdx != 1 || w.PantryExhausted {
		t.Fatalf("expected +5 restock to transition draft status to 已开封 (idx=1, exhausted=false), got idx=%d exhausted=%v", w.pantryStatusIdx, w.PantryExhausted)
	}
	draftAfter, metaAfter := w.draftPantryBadgeItemAndMeta(w.Pantry.Items[0])
	if key, lbl := pantryEffectiveStatusKey(draftAfter, metaAfter, asOf); key != "opened" || lbl != "已开封" {
		t.Fatalf("expected live modal badge after +5 restock to be (opened, 已开封), got (%q, %q)", key, lbl)
	}

	// Render modal with compliance expanded to verify 余量数值 is NOT duplicated for reagents.
	w.pantryS5().moreComplianceOpen = true
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			w.renderPantryDetailDialog()
		})
	}, 1200, 860)
	defer tt.Close()
	tt.Frame()

	qtyLabelCount := 0
	for _, txt := range tt.Texts() {
		if txt == "余量数值" {
			qtyLabelCount++
		}
	}
	if qtyLabelCount != 1 {
		t.Fatalf("expected exactly 1 余量数值 label when compliance expanded, got %d", qtyLabelCount)
	}
	if !tt.HasText("已开封") || tt.HasText("已耗尽") {
		t.Fatalf("expected live modal badge 已开封 without stale 已耗尽, texts=%v", tt.Texts())
	}
}

func TestWorkerDSingleToastQuickDeduct(t *testing.T) {
	var emitted []kit.Toast
	w := New(Callbacks{
		OnToast: func(ts kit.Toast) {
			emitted = append(emitted, ts)
		},
	})
	w.Active = ToolPantry
	w.PantryLoaded = true
	w.pantryMetaLoaded = true
	w.pantryBoxesLoaded = true
	w.Pantry = runs.PantryLedger{
		AsOf: "2026-12-27",
		Items: []runs.PantryItem{
			{ID: "lap-1", Name: "LAP 光引发剂", Location: "4°C 冷藏架", Status: "unopened"},
		},
	}
	w.PantryMeta = map[string]PantryItemMeta{
		"lap-1": {RemainingQty: 1, QtyUnit: "g"},
	}

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			View(w)
		})
	}, 1200, 800)
	defer tt.Close()
	tt.Frame()

	// Perform ONE quick-deduct and render multiple frames to verify flushToolsToasts does NOT duplicate it.
	if err := w.QuickDispensePantryItem("lap-1", -1, "g", ""); err != nil {
		t.Fatalf("QuickDispensePantryItem: %v", err)
	}
	w.Invalidate()
	tt.Frame()
	tt.Frame()

	if len(emitted) != 1 {
		t.Fatalf("expected exactly 1 toast for a single quick-deduct across renders, got %d: %+v", len(emitted), emitted)
	}
	if !strings.Contains(emitted[0].Message, "LAP 光引发剂") {
		t.Fatalf("unexpected toast message: %q", emitted[0].Message)
	}
}

func TestWorkerDCryoboxCatalogLPreservationAndBioSummary(t *testing.T) {
	if got := formatBoxSlotCatalogLot("L-7601-C", ""); got != "L-7601-C" {
		t.Fatalf("expected leading 'L' preserved in catalog, got %q", got)
	}
	if got := formatBoxSlotCatalogLot("L-7601-C", "LOT-2026"); got != "L-7601-C · Lot LOT-2026" {
		t.Fatalf("unexpected catalog+lot join: %q", got)
	}
	if got := formatBoxSlotBioSummary(PantryItemMeta{Passage: "P6", Concentration: "5×10⁶/mL (100 uL)"}); got != "代次 P6 · 5×10⁶/mL (100 µL)" {
		t.Fatalf("unexpected bio summary: %q", got)
	}

	w := New(Callbacks{})
	w.Active = ToolPantry
	w.PantryLoaded = true
	w.pantryMetaLoaded = true
	w.pantryBoxesLoaded = true
	w.PantryBoxes = []PantryBox{
		{ID: "box-1", Name: "-80°C 细胞冻存盒 #1", Kind: BoxCryo9x9, ZoneKey: "-80", Rows: 9, Cols: 9},
	}
	w.Pantry = runs.PantryLedger{
		AsOf: "2026-12-27",
		Items: []runs.PantryItem{
			{ID: "cell-1", Name: "L929 小鼠成纤维细胞", Location: "-80°C · 盒#1 · A1", Status: "opened"},
		},
	}
	w.PantryMeta = map[string]PantryItemMeta{
		"cell-1": {
			ItemType:      "biosample",
			BoxID:         "box-1",
			BoxSlot:       "A1",
			CatalogNo:     "L-7601-C",
			Passage:       "P6",
			Concentration: "5×10⁶/mL",
			RemainingQty:  2,
			QtyUnit:       "管",
		},
	}
	w.OpenPantryBox("box-1", "A1")

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			View(w)
		})
	}, 1200, 820)
	defer tt.Close()
	tt.Frame()

	if !tt.HasText("L-7601-C") {
		t.Fatalf("expected Cryobox slot card to display full CatalogNo L-7601-C without dropping leading L, texts=%v", tt.Texts())
	}
	if !tt.HasText("代次 P6 · 5×10⁶/mL") {
		t.Fatalf("expected Cryobox slot card to display passage P6 and concentration, texts=%v", tt.Texts())
	}
}

func TestWorkerDVivariumNudeMouseGenotypeAndKeyboardWeigh(t *testing.T) {
	if got := vivarium.DefaultGenotypeForSpecies("mouse_nude"); got != "Foxn1^nu/nu" {
		t.Fatalf("vivarium.DefaultGenotypeForSpecies(mouse_nude) = %q, want Foxn1^nu/nu", got)
	}

	w := New(Callbacks{})
	w.OpenNewVivariumDialog()
	nudeSpec, ok := labsticker.LookupAnimal(labsticker.AnimalMouseNude)
	if !ok {
		t.Fatalf("expected AnimalMouseNude spec registered")
	}
	w.SelectVivariumDraftSpecies(nudeSpec)
	if w.vivariumDraft.Genotype == "WT" || w.vivariumDraft.Genotype != "Foxn1^nu/nu" {
		t.Fatalf("expected BALB/c-nu draft genotype to default to Foxn1^nu/nu (never WT), got %q", w.vivariumDraft.Genotype)
	}

	// Verify continuous weighing accepts desktop physical keyboard input (1 8 . 4 Backspace 5 Enter)
	// and renders 5-mouse cages cleanly.
	w.vivariumLoaded = true
	w.VivariumCages = []VivariumCage{
		{
			ID:        "cg-nude-1",
			CageCode:  "HG-CTRL-01",
			Species:   labsticker.AnimalMouseNude,
			Strain:    "BALB/c-nu",
			Genotype:  "Foxn1^nu/nu",
			MaleCount: 5,
			WeightG:   18.0,
			Status:    "in_study",
		},
	}
	w.OpenVivariumWeighSheet("cg-nude-1")
	w.vivS2().weighInputStr = ""

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			renderVivariumWeighOverlay(w, tok)
		})
	}, 1200, 800)
	defer tt.Close()
	tt.Frame()

	for _, k := range []ui.Key{ui.Key1, ui.Key8, ui.KeyPeriod, ui.Key4, ui.KeyBackspace, ui.Key5, ui.KeyEnter} {
		tt.Key(0, k)
		tt.Frame()
	}
	st := w.vivS2()
	if gotDraft := st.weighDraftByCage["cg-nude-1"][1]; gotDraft != 18.5 {
		t.Fatalf("expected desktop keyboard entry 18.5 g committed to #1 draft, got %.2f (input=%q idx=%d)", gotDraft, st.weighInputStr, st.weighAnimalIdx)
	}
	if st.weighAnimalIdx != 2 {
		t.Fatalf("expected Enter after #1 to advance to mouse #2, got #%d", st.weighAnimalIdx)
	}
	// Verify all 5 mouse buttons sit cleanly on 1 single row (no stranded #5 on row 2).
	r1, ok1 := tt.Find("个体 #1")
	r5, ok5 := tt.Find("个体 #5")
	if !ok1 || !ok5 || r5.Y != r1.Y {
		t.Fatalf("expected 5-mouse cage pills #1 and #5 on the same row, ok1=%v r1=%+v ok5=%v r5=%+v", ok1, r1, ok5, r5)
	}
	// Saving the cage persists #1's keyboard-entered weight into IndividualWeights.
	if !w.saveCurrentWeighCage(false) {
		t.Fatalf("saveCurrentWeighCage failed: %q", st.weighErr)
	}
	var gotW float64
	for _, iw := range w.VivariumCages[0].IndividualWeights {
		if iw.AnimalIndex == 1 {
			gotW = iw.CurrentG
		}
	}
	if gotW != 18.5 {
		t.Fatalf("expected persisted keyboard weigh entry 18.5 g for mouse #1, got %.2f (all=%+v)", gotW, w.VivariumCages[0].IndividualWeights)
	}
}
