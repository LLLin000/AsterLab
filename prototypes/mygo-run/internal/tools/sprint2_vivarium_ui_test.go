package tools

import (
	"fmt"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
	"asterlab-mygo-prototype/internal/vivarium"
	"asterlab-mygo-prototype/modules/runs"
)

func TestSprint2VivariumBatchCreateAndCopyPrev(t *testing.T) {
	var saved []VivariumCage
	w := New(Callbacks{
		SaveVivarium: func(cages []VivariumCage) error {
			saved = append([]VivariumCage(nil), cages...)
			return nil
		},
	})
	w.OpenNewVivariumDialog()
	w.vivariumDraft.CageCode = "C-101"
	w.vivariumDraft.Species = labsticker.AnimalRat
	w.vivariumDraft.Strain = "SD"
	w.vivariumDraft.RackPos = "R1-A1"
	w.vivariumDraft.IACUCNo = "IACUC-2026-042"
	w.vivariumDraft.Vendor = "维通利华"
	w.vivariumDraft.QuarantineDays = 7
	w.vivariumWeightF = 220.0
	w.vivS2().batchTotalCount = 50

	if lbl := w.vivariumPrimarySaveLabel(); lbl != "一键生成 17 笼" {
		t.Fatalf("expected CTA '一键生成 17 笼', got %q", lbl)
	}
	if !w.SaveVivariumBatchDraft() {
		t.Fatalf("expected SaveVivariumBatchDraft to succeed, err=%q", w.vivariumDialogErr)
	}
	if len(saved) != 17 {
		t.Fatalf("expected 17 cages persisted, got %d", len(saved))
	}
	if saved[0].CageCode != "C-101" || saved[16].CageCode != "C-117" {
		t.Fatalf("expected C-101..C-117, got %s..%s", saved[0].CageCode, saved[16].CageCode)
	}

	// Copy previous cage parameters into a new draft
	w.OpenNewVivariumDialog()
	if !w.CopyPrevVivariumCageParams() {
		t.Fatal("expected CopyPrevVivariumCageParams to return true")
	}
	if w.vivariumDraft.IACUCNo != "IACUC-2026-042" || w.vivariumDraft.Strain != "SD" || w.vivariumDraft.CageCode != "C-118" {
		t.Fatalf("unexpected copied draft: %+v", w.vivariumDraft)
	}
}

func TestSprint2VivariumBulkScheduleShiftAndAttrition(t *testing.T) {
	w := New(Callbacks{})
	w.VivariumCages = []VivariumCage{
		{ID: "c1", CageCode: "C-101", Species: labsticker.AnimalRat, Strain: "SD", MaleCount: 3, Status: "active"},
		{ID: "c2", CageCode: "C-102", Species: labsticker.AnimalRat, Strain: "SD", MaleCount: 3, Status: "active"},
	}
	w.toggleVivariumCageSelection("c1")
	w.toggleVivariumCageSelection("c2")

	tpl := vivarium.BuiltinScheduleTemplates()[0]
	if err := w.ApplyScheduleTemplateToSelected(tpl, "2026-12-23"); err != nil {
		t.Fatalf("ApplyScheduleTemplateToSelected failed: %v", err)
	}
	if err := w.ShiftSelectedVivariumMilestones(1); err != nil {
		t.Fatalf("ShiftSelectedVivariumMilestones(+1) failed: %v", err)
	}
	for _, cg := range w.VivariumCages {
		if len(cg.Milestones) == 0 {
			t.Fatalf("expected milestones on %s", cg.CageCode)
		}
		if cg.Milestones[0].DateYMD != "2026-12-24" {
			t.Fatalf("expected shifted D0 2026-12-24 on %s, got %s", cg.CageCode, cg.Milestones[0].DateYMD)
		}
	}

	if !w.RecordVivariumAttrition("c1", vivarium.AttritionRecord{
		AnimalID: "#2",
		Cause:    vivarium.AttritionEuthanasia,
		DateYMD:  "2026-12-25",
		Sex:      "M",
		Note:     "达人道终点",
	}) {
		t.Fatal("expected RecordVivariumAttrition to succeed")
	}
	if w.VivariumCages[0].MaleCount != 2 || len(w.VivariumCages[0].Attritions) != 1 {
		t.Fatalf("unexpected cage after attrition: male=%d attritions=%+v", w.VivariumCages[0].MaleCount, w.VivariumCages[0].Attritions)
	}
}

func TestSprint2VivariumHarvestCryoBidirectionalTrace(t *testing.T) {
	w := New(Callbacks{})
	w.VivariumCages = []VivariumCage{
		{ID: "viv-101", CageCode: "C-101", Species: labsticker.AnimalRat, Strain: "SD", MaleCount: 3, Status: "in_study"},
	}
	w.PantryBoxes = []PantryBox{
		{ID: "box-4", Name: "-80°C 盒#4", Kind: BoxCryo9x9, ZoneKey: "-80", Rows: 9, Cols: 9},
	}
	w.Pantry.Items = []runs.PantryItem{
		{ID: "old-1", Name: "已有血清", Location: "-80°C 盒#4 · A1"},
	}
	w.PantryMeta = map[string]PantryItemMeta{
		"old-1": {BoxID: "box-4", BoxSlot: "A1", BoxSlots: []string{"A1"}},
	}
	w.pantryMetaLoaded = true
	w.pantryBoxesLoaded = true

	w.OpenVivariumHarvestSheet([]string{"viv-101"})
	refs, err := w.CommitHarvestToCryoBox()
	if err != nil {
		t.Fatalf("CommitHarvestToCryoBox failed: %v", err)
	}
	if len(refs) != 9 {
		t.Fatalf("expected 9 tubes (3 animals x 3 tissues), got %d", len(refs))
	}
	// A1 was occupied, so first allocated tube must start at A2.
	if refs[0].BoxSlot != "A2" || refs[8].BoxSlot != "B1" {
		t.Fatalf("expected A2..B1 skipping occupied A1, got first=%s last=%s", refs[0].BoxSlot, refs[8].BoxSlot)
	}
	// Existing item at A1 must remain intact.
	if w.PantryMeta["old-1"].BoxSlot != "A1" {
		t.Fatalf("occupied slot A1 was overwritten: %+v", w.PantryMeta["old-1"])
	}
	// Cage side carries all 9 refs.
	if len(w.VivariumCages[0].HarvestRefs) != 9 {
		t.Fatalf("expected 9 harvest refs on cage, got %d", len(w.VivariumCages[0].HarvestRefs))
	}
	// Cryo item side traces back to cage/animal/tissue.
	traced, ok := w.TraceAnimalFromPantryItem(refs[0].ItemID)
	if !ok {
		t.Fatalf("TraceAnimalFromPantryItem failed for %s", refs[0].ItemID)
	}
	if traced.SourceCageID != "viv-101" || traced.SourceAnimalID != "#1" || traced.TissueType != "海马" || traced.BoxSlot != "A2" {
		t.Fatalf("unexpected reverse trace: %+v", traced)
	}
}

func TestSprint2VivariumMobileWeighAndHarvestRender402x874(t *testing.T) {
	w := New(Callbacks{})
	w.VivariumCages = []VivariumCage{
		{ID: "viv-101", CageCode: "C-101", Species: labsticker.AnimalRat, Strain: "SD", MaleCount: 3, WeightG: 227.3, Status: "in_study"},
		{ID: "viv-102", CageCode: "C-102", Species: labsticker.AnimalRat, Strain: "SD", MaleCount: 3, WeightG: 225.0, Status: "in_study"},
	}
	w.PantryBoxes = []PantryBox{
		{ID: "box-4", Name: "-80°C 盒#4", Kind: BoxCryo9x9, ZoneKey: "-80", Rows: 9, Cols: 9},
	}
	w.pantryBoxesLoaded = true

	// 1. Mobile Continuous Weighing Sheet (Screen M1)
	w.OpenVivariumWeighSheet("viv-101")
	w.vivS2().weighInputStr = "231.4"
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			renderVivariumWeighOverlay(w, tok)
		})
	}, 402, 874)
	tt.Frame()
	if !tt.HasText("231.4 g") || !tt.HasText("2.31 mL") {
		t.Fatalf("expected live weight & gavage readout in Screen M1, texts=%v", tt.Texts())
	}
	if tt.HasText("降幅 ≥20% 自动红标") {
		t.Fatalf("static '降幅 ≥20%% 自动红标' badge must be removed when weight is normal, texts=%v", tt.Texts())
	}
	if !tt.HasText("保存并进 C-102 →") {
		t.Fatalf("expected next-cage button, texts=%v", tt.Texts())
	}

	// Verify keypad & bottom buttons meet glove-friendly >= 44px height rule
	for _, wantKey := range []string{"1", "5", "0", "⌫"} {
		rect, ok := tt.Find(fmt.Sprintf("按键 %s", wantKey))
		if !ok || rect.H < 44 {
			t.Fatalf("expected glove-friendly >=44px keypad button for %q, ok=%v rect=%+v", wantKey, ok, rect)
		}
	}

	// Trigger save & advance to next cage
	if !w.saveCurrentWeighCage(true) {
		t.Fatal("expected saveCurrentWeighCage(true) to succeed")
	}
	if w.vivS2().weighCageID != "viv-102" {
		t.Fatalf("expected weigh sheet to advance to viv-102, got %s", w.vivS2().weighCageID)
	}
	if len(w.VivariumCages[0].IndividualWeights) != 1 || w.VivariumCages[0].IndividualWeights[0].CurrentG != 231.4 {
		t.Fatalf("expected individual weight saved on viv-101, got %+v", w.VivariumCages[0].IndividualWeights)
	}
	w.vivS2().weighOpen = false

	// 2. Mobile Terminal Tissue Harvest Sheet (Screen M3)
	w.OpenVivariumHarvestSheet([]string{"viv-101"})
	tt2 := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			renderVivariumHarvestOverlay(w, tok)
		})
	}, 402, 874)
	tt2.Frame()
	if !tt2.HasText("终末取材入冻存盒") || !tt2.HasText("写入 9 管并建立笼号双向溯源") {
		t.Fatalf("expected Screen M3 title & CTA, texts=%v", tt2.Texts())
	}
	joined := strings.Join(tt2.Texts(), " ")
	if !strings.Contains(joined, "A1–A9") {
		t.Fatalf("expected auto-allocated range A1–A9 in Screen M3, got %s", joined)
	}
	// Verify bottom commit CTA height >= 48px
	if btn, ok := tt2.Find("写入 9 管并建立笼号双向溯源"); !ok || btn.H < 48 {
		t.Fatalf("expected commit CTA height >= 48px, ok=%v rect=%+v", ok, btn)
	}
}
