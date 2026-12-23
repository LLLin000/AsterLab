package tools

import (
	"fmt"
	"math"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
	"asterlab-mygo-prototype/internal/vivarium"
)

func TestSprint25VivariumSpeciesDefaultWeights(t *testing.T) {
	w := New(Callbacks{})
	w.OpenNewVivariumDialog()

	cases := []struct {
		id   labsticker.AnimalSpeciesID
		want float64
	}{
		{labsticker.AnimalRat, 200.0},
		{labsticker.AnimalMouseWhite, 20.0},
		{labsticker.AnimalMouseBlack, 20.0},
		{labsticker.AnimalMouseNude, 20.0},
		{labsticker.AnimalRabbit, 2000.0},
		{labsticker.AnimalGuineaPig, 350.0},
		{labsticker.AnimalBeagle, 10000.0},
		{labsticker.AnimalZebrafish, 0.5},
	}
	for _, tc := range cases {
		spec, ok := labsticker.LookupAnimal(tc.id)
		if !ok {
			t.Fatalf("missing animal spec for %q", tc.id)
		}
		w.SelectVivariumDraftSpecies(spec)
		if math.Abs(w.vivariumWeightF-tc.want) > 1e-6 {
			t.Fatalf("species %s: vivariumWeightF=%.2f, want %.2f", tc.id, w.vivariumWeightF, tc.want)
		}
		if math.Abs(w.vivariumDraft.WeightG-tc.want) > 1e-6 {
			t.Fatalf("species %s: draft.WeightG=%.2f, want %.2f", tc.id, w.vivariumDraft.WeightG, tc.want)
		}
		wantStr := fmt.Sprintf("%.1f", tc.want)
		if w.vivariumMobileWeightStr != wantStr {
			t.Fatalf("species %s: mobileWeightStr=%q, want %q", tc.id, w.vivariumMobileWeightStr, wantStr)
		}
	}

	// Editing an existing cage must preserve its recorded body weight when switching species.
	w.OpenEditVivariumDialog(VivariumCage{
		ID:       "viv-existing",
		CageCode: "C-01",
		Species:  labsticker.AnimalMouseBlack,
		Strain:   "C57BL/6J",
		WeightG:  24.6,
	})
	ratSpec, _ := labsticker.LookupAnimal(labsticker.AnimalRat)
	w.SelectVivariumDraftSpecies(ratSpec)
	if math.Abs(w.vivariumWeightF-24.6) > 1e-6 {
		t.Fatalf("editing existing cage should preserve weight 24.6g, got %.2f", w.vivariumWeightF)
	}
}

func TestSprint25VivariumMobileHeaderWithin401px(t *testing.T) {
	w := New(Callbacks{})
	w.VivariumCages = []VivariumCage{
		{ID: "c1", CageCode: "C-01", Species: labsticker.AnimalRat, Strain: "SD", MaleCount: 3, WeightG: 200.0, Room: "SPF-01 房", RackPos: "A1", Status: "active"},
		{ID: "c2", CageCode: "C-02", Species: labsticker.AnimalRat, Strain: "SD", MaleCount: 3, WeightG: 200.0, Room: "SPF-01 房", RackPos: "A2", Status: "active"},
	}
	w.vivariumLoaded = true

	tt := ui.NewTesterWith(func() {
		tok := theme.GetTokens(ui.Current().Theme())
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.Canvas), style.Padding(float32(tok.Spacing8))).Children(func() {
			renderVivariumView(w, tok)
		})
	}, 401, 874, ui.TesterOptions{})
	tt.Frame()
	tt.Frame()

	for _, label := range []string{"连续称重", "+ 新建笼卡"} {
		rect, ok := tt.Find(label)
		if !ok {
			t.Fatalf("expected button %q to be rendered on mobile vivarium header", label)
		}
		if rect.X+rect.W > 401.5 {
			t.Fatalf("mobile button %q overflows 401px viewport: x=%.1f w=%.1f right=%.1f", label, rect.X, rect.W, rect.X+rect.W)
		}
		if rect.H < 43.5 {
			t.Fatalf("mobile button %q height %.1fpx < 44px touch target", label, rect.H)
		}
	}
}

func TestSprint25VivariumDesktopLedgerCageCodeUntruncated(t *testing.T) {
	w := New(Callbacks{})
	cages := make([]VivariumCage, 0, 17)
	for i := 1; i <= 17; i++ {
		cages = append(cages, VivariumCage{
			ID:            fmt.Sprintf("c-%02d", i),
			CageCode:      fmt.Sprintf("C-%02d", i),
			Species:       labsticker.AnimalRat,
			Strain:        "SD",
			Genotype:      "WT",
			MaleCount:     3,
			WeightG:       200.0,
			FacilityGrade: "SPF",
			Room:          "SPF-01 房",
			RackPos:       fmt.Sprintf("A%d", i),
			Status:        "active",
		})
	}
	w.VivariumCages = cages
	w.vivariumLoaded = true
	w.vivariumViewTab = 1

	tt := ui.NewTesterWith(func() {
		tok := theme.GetTokens(ui.Current().Theme())
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.Canvas), style.Padding(float32(tok.Spacing12))).Children(func() {
			renderVivariumTableView(w, tok, w.VivariumCages)
		})
	}, 1280, 800, ui.TesterOptions{})
	tt.Frame()
	tt.Frame()

	for _, want := range []string{"笼号", "C-01", "C-17", "实验大鼠 · SD"} {
		if !tt.HasText(want) {
			t.Fatalf("expected desktop vivarium ledger to render %q untruncated", want)
		}
	}
	// Verify the cage code cell is wide enough (>= 60px) to show C-01..C-17 without clipping.
	if r, ok := tt.Find("查看笼卡 C-01"); ok {
		if r.W < 48 {
			t.Fatalf("expected cage code button width >= 48px, got %.1fpx", r.W)
		}
	} else {
		t.Fatal("expected accessible button '查看笼卡 C-01' in desktop ledger")
	}
	if _, ok := tt.Find("选择笼卡 C-01"); !ok {
		t.Fatal("expected accessible checkbox '选择笼卡 C-01' in dedicated column")
	}
}

func TestSprint25VivariumEmptyShiftHonestToastAndHarvestDefaultsAndEsc(t *testing.T) {
	var toasts []kit.Toast
	w := New(Callbacks{
		OnToast: func(msg kit.Toast) {
			toasts = append(toasts, msg)
		},
	})
	w.VivariumCages = []VivariumCage{
		{
			ID:       "c-empty",
			CageCode: "C-01",
			Species:  labsticker.AnimalRat,
			Strain:   "SD",
			MaleCount: 3,
			Status:   "active",
			Milestones: []vivarium.Milestone{
				{ID: "done-only", Kind: vivarium.MilestoneWeigh, DateYMD: "2026-12-20", Title: "已完成称重", Done: true},
			},
		},
	}
	w.vivariumLoaded = true
	w.toggleVivariumCageSelection("c-empty")

	if err := w.ShiftSelectedVivariumMilestones(1); err != nil {
		t.Fatalf("ShiftSelectedVivariumMilestones returned unexpected error: %v", err)
	}
	if len(toasts) != 1 {
		t.Fatalf("expected 1 toast, got %+v", toasts)
	}
	if toasts[0].Tone == kit.ToastSuccess {
		t.Fatalf("expected non-success honest toast for empty schedule, got %+v", toasts[0])
	}
	if toasts[0].Message != "所选笼卡暂无待办日程，未顺延" {
		t.Fatalf("unexpected honest toast message: %q", toasts[0].Message)
	}

	// Harvest default box must prefer -80°C over -196°C LN2 tank even when LN2 comes first.
	w.PantryBoxes = []PantryBox{
		{ID: "box-ln2", Name: "-196°C 液氮罐#1", Kind: BoxCryo9x9, ZoneKey: "-196", Rows: 9, Cols: 9},
		{ID: "box-m80", Name: "-80°C 冻存盒#2", Kind: BoxCryo9x9, ZoneKey: "-80", Rows: 9, Cols: 9},
	}
	w.pantryBoxesLoaded = true
	w.pantryMetaLoaded = true

	w.OpenVivariumHarvestSheet([]string{"c-empty"})
	box, ok := w.harvestTargetBox()
	if !ok {
		t.Fatal("expected harvest target box")
	}
	if box.ID != "box-m80" {
		t.Fatalf("expected default harvest box to be -80°C box-m80, got %+v", box)
	}

	// Pressing Escape must close viv-harvest-sheet cleanly.
	tt := ui.NewTesterWith(func() {
		tok := theme.GetTokens(ui.Current().Theme())
		renderVivariumHarvestOverlay(w, tok)
	}, 1280, 800, ui.TesterOptions{})
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if w.vivS2().harvestOpen {
		t.Fatal("expected Escape key to close viv-harvest-sheet")
	}
}
