package tools

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
	"asterlab-mygo-prototype/modules/runs"
)

const sprint6ShotsDir = `C:\Users\Lin\.gemini\antigravity-cli\brain\042e8fc5-a5d2-4389-90fc-0ae4530de957\sprint6-shots`

func saveSprint6PNG(t *testing.T, tt *ui.Tester, filename string) {
	t.Helper()
	if err := os.MkdirAll(sprint6ShotsDir, 0o755); err != nil {
		t.Fatalf("mkdir shots dir: %v", err)
	}
	path := filepath.Join(sprint6ShotsDir, filename)
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create shot %s: %v", path, err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatalf("encode shot %s: %v", path, err)
	}
}

func TestSprint6AdaptiveUnitQuickDeduct(t *testing.T) {
	// 1. Unit preset matrix
	cases := []struct {
		unit string
		want []string
	}{
		{"μL", []string{"-5 μL", "-10 μL", "-50 μL", "-100 μL"}},
		{"uL", []string{"-5 μL", "-10 μL", "-50 μL", "-100 μL"}},
		{"µL", []string{"-5 μL", "-10 μL", "-50 μL", "-100 μL"}},
		{"mL", []string{"-1 mL", "-5 mL", "-25 mL", "-50 mL"}},
		{"L", []string{"-0.1 L", "-0.5 L", "-1 L", "-2 L"}},
		{"mg", []string{"-1 mg", "-5 mg", "-10 mg", "-50 mg"}},
		{"g", []string{"-0.1 g", "-0.5 g", "-1 g", "-5 g"}},
		{"kg", []string{"-0.1 kg", "-0.5 kg", "-1 kg", "-2 kg"}},
		{"管", []string{"-1 管", "-2 管", "-5 管", "-10 管"}},
		{"", []string{"-1", "-2", "-5", "-10"}},
	}
	for _, tc := range cases {
		got := quickDeductPresetsForUnit(tc.unit)
		if len(got) != len(tc.want) {
			t.Fatalf("unit %q: got %d presets, want %d", tc.unit, len(got), len(tc.want))
		}
		for i, wLbl := range tc.want {
			if got[i].Label != wLbl {
				t.Fatalf("unit %q preset[%d]: got %q, want %q", tc.unit, i, got[i].Label, wLbl)
			}
		}
	}

	// 2. Mobile Quick-Deduct for 500 mL DMF
	items := []runs.PantryItem{
		{ID: "rg-dmf", Name: "DMF (N,N-二甲基甲酰胺)", Location: "常温通风橱", Status: "opened", Revision: 1},
		{ID: "rg-nacl", Name: "NaCl 氯化钠固体", Location: "常温试剂架", Status: "opened", Revision: 1},
	}
	w := New(Callbacks{
		ListPantry: func() (runs.PantryLedger, error) { return runs.PantryLedger{Items: items}, nil },
	})
	w.PantryMeta = map[string]PantryItemMeta{
		"rg-dmf": {
			VesselID:     labsticker.VesselAmberBottle500,
			RemainingQty: 500,
			QtyUnit:      "mL",
			CatalogNo:    "Sigma 227056",
		},
		"rg-nacl": {
			VesselID:     labsticker.VesselReagentGL45,
			RemainingQty: 10,
			QtyUnit:      "g",
		},
	}
	w.pantryMetaLoaded = true
	w.pantryBoxesLoaded = true

	w.OpenPantryDetail(items[0])
	ttML := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		ui.DynamicOn(w.ensureRev().Get, func(uint64) {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				w.renderMobilePantryDetailPage(tok, items[0].Name)
			})
		})
	}, 402, 874)
	ttML.Frame()

	for _, wantBtn := range []string{"-1 mL", "-5 mL", "-25 mL", "-50 mL"} {
		if !ttML.HasText(wantBtn) {
			t.Fatalf("expected mL preset button %q, texts=%v", wantBtn, ttML.Texts())
		}
	}
	for _, badBtn := range []string{"-5 μL", "-10 μL", "-50 μL", "-100 μL"} {
		if ttML.HasText(badBtn) {
			t.Fatalf("must NOT show μL preset %q for mL reagent, texts=%v", badBtn, ttML.Texts())
		}
	}
	if !ttML.HasText("500.0 mL") {
		t.Fatalf("expected 500.0 mL readout, texts=%v", ttML.Texts())
	}
	saveSprint6PNG(t, ttML, "sprint6_mob_pantry_ml_deduct.png")

	if err := ttML.Click("-25 mL"); err != nil {
		t.Fatalf("click -25 mL: %v", err)
	}
	ttML.Frame()
	if got := w.PantryMeta["rg-dmf"].RemainingQty; math.Abs(got-475.0) > 1e-6 {
		t.Fatalf("expected 475.0 mL after tapping -25 mL, got %v", got)
	}
	if !ttML.HasText("475.0 mL") {
		t.Fatalf("expected UI to update to 475.0 mL, texts=%v", ttML.Texts())
	}

	// 3. Solid reagent (g) shows g presets + mg <-> g <-> kg conversion works
	w.OpenPantryDetail(items[1])
	ttG := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			w.renderMobilePantryDetailPage(tok, items[1].Name)
		})
	}, 402, 874)
	ttG.Frame()
	for _, wantBtn := range []string{"-0.1 g", "-0.5 g", "-1 g", "-5 g"} {
		if !ttG.HasText(wantBtn) {
			t.Fatalf("expected g preset button %q, texts=%v", wantBtn, ttG.Texts())
		}
	}
	if err := w.QuickDispensePantryItem("rg-nacl", -500, "mg", "Tester"); err != nil {
		t.Fatalf("QuickDispensePantryItem 500 mg: %v", err)
	}
	if got := w.PantryMeta["rg-nacl"].RemainingQty; math.Abs(got-9.5) > 1e-6 {
		t.Fatalf("expected 9.5 g after dispensing 500 mg from 10 g, got %v", got)
	}

	// 4. Desktop dispense unit chips show mg/g/kg for solids and clear separated unit placeholder
	w.OpenPantryDetail(items[1])
	w.pantryS5().moreComplianceOpen = true
	ttDesk := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			w.renderPantryDetailDialog()
		})
	}, 1280, 860)
	ttDesk.Frame()
	for _, wantUnit := range []string{"mg", "g", "kg"} {
		if !ttDesk.HasText(wantUnit) {
			t.Fatalf("expected desktop dispense unit chip %q for solid reagent, texts=%v", wantUnit, ttDesk.Texts())
		}
	}
	if !ttDesk.HasText("余量数值") || !ttDesk.HasText("单位") {
		t.Fatalf("expected separated 余量数值 and 单位 labels in desktop dialog, texts=%v", ttDesk.Texts())
	}
}

func TestSprint6CryoBoxTubeSpotlight(t *testing.T) {
	items := []runs.PantryItem{
		{ID: "rg-a1", Name: "T4 Ligase", Location: "-80°C · 盒 A-2 · A1", Status: "opened", Revision: 1},
		{ID: "rg-b2", Name: "Taq 酶", Location: "-80°C · 盒 A-2 · B2", Status: "unopened", Revision: 1},
		{ID: "rg-b6", Name: "Cas9 蛋白", Location: "-80°C · 盒 A-2 · B6", Status: "opened", Revision: 1},
		{ID: "rg-c4", Name: "Lipofectamine 3000", Location: "-80°C · 盒 A-2 · C4", Status: "opened", Revision: 1},
		{ID: "rg-d3", Name: "RNase 抑制剂", Location: "-80°C · 盒 A-2 · D3", Status: "near_expiry", Revision: 1},
		{ID: "rg-e7", Name: "PBS 母液", Location: "-80°C · 盒 A-2 · E7", Status: "opened", Revision: 1},
		{ID: "rg-f2", Name: "BSA 10 mg/mL", Location: "-80°C · 盒 A-2 · F2", Status: "expired", Revision: 1},
		{ID: "rg-g5", Name: "DTT 1 M", Location: "-80°C · 盒 A-2 · G5", Status: "opened", Revision: 1},
		{ID: "rg-h8", Name: "SYBR 染料", Location: "-80°C · 盒 A-2 · H8", Status: "opened", Revision: 1},
	}
	boxes := []PantryBox{
		{ID: "box-a2", Name: "盒 A-2", Kind: BoxCryo9x9, ZoneKey: "-80", Rows: 9, Cols: 9},
	}
	meta := map[string]PantryItemMeta{
		"rg-a1": {BoxID: "box-a2", BoxSlot: "A1", QtyUnit: "μL", RemainingQty: 50},
		"rg-b2": {BoxID: "box-a2", BoxSlot: "B2", QtyUnit: "μL", RemainingQty: 200},
		"rg-b6": {BoxID: "box-a2", BoxSlot: "B6", QtyUnit: "μL", RemainingQty: 30},
		"rg-c4": {BoxID: "box-a2", BoxSlot: "C4", QtyUnit: "μL", RemainingQty: 120, VesselID: labsticker.VesselAmberMicrovial},
		"rg-d3": {BoxID: "box-a2", BoxSlot: "D3", QtyUnit: "μL", RemainingQty: 25},
		"rg-e7": {BoxID: "box-a2", BoxSlot: "E7", QtyUnit: "mL", RemainingQty: 1.5},
		"rg-f2": {BoxID: "box-a2", BoxSlot: "F2", QtyUnit: "mL", RemainingQty: 0.5},
		"rg-g5": {BoxID: "box-a2", BoxSlot: "G5", QtyUnit: "mL", RemainingQty: 1.0},
		"rg-h8": {BoxID: "box-a2", BoxSlot: "H8", QtyUnit: "μL", RemainingQty: 400},
	}

	w := New(Callbacks{
		ListPantry: func() (runs.PantryLedger, error) { return runs.PantryLedger{Items: items}, nil },
	})
	w.PantryBoxes = boxes
	w.PantryMeta = meta
	w.pantryMetaLoaded = true
	w.pantryBoxesLoaded = true

	// 1. Open Mobile Quick-Deduct card and tap storage location row -> activates Spotlight on C4
	w.OpenPantryDetail(items[3])
	ttCard := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			w.renderMobilePantryDetailPage(tok, items[3].Name)
		})
	}, 402, 874)
	ttCard.Frame()

	locLabel := "定位冻存盒 " + formatBoxItemLocation(boxes[0], "C4")
	if err := ttCard.Click(locLabel); err != nil {
		t.Fatalf("click location button %q: %v (texts=%v)", locLabel, err, ttCard.Texts())
	}
	p5 := w.pantryS5()
	if w.activeBoxID != "box-a2" || p5.spotlightBoxID != "box-a2" || p5.spotlightSlot != "C4" {
		t.Fatalf("expected spotlight on box-a2/C4, got activeBox=%q spotBox=%q spotSlot=%q", w.activeBoxID, p5.spotlightBoxID, p5.spotlightSlot)
	}

	// 2. Render 9x9 cryo box with Spotlight active & capture screenshot
	w.viewRev = nil
	w.viewCtx = nil
	ttBox := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		ui.DynamicOn(w.ensureRev().Get, func(uint64) {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(float32(tok.Spacing16)), s.Background(tok.Canvas), s.Gap(float32(tok.Spacing12))).Children(func() {
				renderPantryBoxInteriorView(w, tok, boxes[0])
			})
		})
	}, 1280, 820)
	ttBox.Frame()

	allTxt := strings.Join(ttBox.Texts(), " | ")
	if !strings.Contains(allTxt, "聚光定位 · C4") {
		t.Fatalf("expected spotlight bar text '聚光定位 · C4', got %s", allTxt)
	}
	if !ttBox.HasText("退出聚光") {
		t.Fatalf("expected 退出聚光 button, texts=%v", ttBox.Texts())
	}
	saveSprint6PNG(t, ttBox, "sprint6_cryo_box_spotlight_c4.png")

	// 3. Click 退出聚光 clears spotlight cleanly
	if err := ttBox.Click("退出聚光"); err != nil {
		t.Fatalf("click 退出聚光: %v", err)
	}
	ttBox.Frame()
	if p5.spotlightBoxID != "" || p5.spotlightSlot != "" {
		t.Fatalf("expected spotlight cleared after 退出聚光, got box=%q slot=%q", p5.spotlightBoxID, p5.spotlightSlot)
	}
	if strings.Contains(strings.Join(ttBox.Texts(), " | "), "聚光定位 · C4") {
		t.Fatalf("spotlight bar should disappear after exit")
	}

	// 4. Clicking another slot also clears spotlight
	w.ActivateBoxSpotlight("box-a2", "C4", "Lipofectamine 3000")
	ttBox.Frame()
	if err := ttBox.Click("孔位 A1"); err != nil {
		t.Fatalf("click slot A1: %v", err)
	}
	if p5.spotlightBoxID != "" || p5.spotlightSlot != "" {
		t.Fatalf("expected clicking another slot to clear spotlight, got box=%q slot=%q", p5.spotlightBoxID, p5.spotlightSlot)
	}
}

func TestSprint6VivariumWeightColumnNoClip(t *testing.T) {
	w := New(Callbacks{
		LoadVivarium: func() ([]VivariumCage, error) {
			return []VivariumCage{
				{ID: "zf-1", CageCode: "ZF-01", Species: labsticker.AnimalZebrafish, Strain: "AB", MaleCount: 8, FemaleCount: 7, WeightG: 0.0, IACUCNo: "IACUC-2026-0901", Status: "active"},
				{ID: "m-1", CageCode: "SPF-A01", Species: labsticker.AnimalMouseBlack, Strain: "C57BL/6J", MaleCount: 5, FemaleCount: 0, WeightG: 24.5, IACUCNo: "IACUC-2026-0412", Status: "in_study"},
			}, nil
		},
	})
	w.pantryDomainTab = 1
	w.vivariumViewTab = 1

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			renderVivariumTableView(w, tok, w.VivariumCages)
		})
	}, 1380, 600)
	tt.Frame()

	wtHdr, ok := tt.Find("体重")
	if !ok {
		t.Fatalf("expected 体重 column header, texts=%v", tt.Texts())
	}
	// Header sits inside the 148px column; verify right edge vs next column 设施/位置 >= 144px span
	locHdr, okLoc := tt.Find("设施/位置")
	if !okLoc {
		t.Fatalf("expected 设施/位置 column header, texts=%v", tt.Texts())
	}
	colSpan := locHdr.X - wtHdr.X
	if colSpan < 144 {
		t.Fatalf("expected 体重 column span >= 144px (got %.1fpx, wt=%+v loc=%+v)", colSpan, wtHdr, locHdr)
	}
	valRect, okVal := tt.Find("0.0 g")
	if !okVal {
		// Some ScrubNumber widgets format "0.0" and "g" together or separately; verify text presence.
		joined := strings.Join(tt.Texts(), " | ")
		if !strings.Contains(joined, "0.0") || !strings.Contains(joined, "24.5") {
			t.Fatalf("expected 0.0 g and 24.5 g visible in weight column, texts=%s", joined)
		}
	} else if valRect.X+valRect.W > locHdr.X+2 {
		t.Fatalf("expected 0.0 g unclipped inside 体重 column (val=%+v locHdr=%+v)", valRect, locHdr)
	}
}
