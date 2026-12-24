package tools

import (
	"math"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
	"asterlab-mygo-prototype/internal/vivarium"
	"asterlab-mygo-prototype/modules/runs"
)

func TestSprint1ReloadPreservesActiveBoxIDAndSlot(t *testing.T) {
	items := []runs.PantryItem{
		{ID: "p-1", Name: "T4 DNA 连接酶", Location: "-80°C", Status: "unopened", Revision: 1},
		{ID: "p-2", Name: "Taq 聚合酶", Location: "-80°C", Status: "unopened", Revision: 1},
	}
	meta := map[string]PantryItemMeta{}
	boxes := []PantryBox{
		{ID: "box-9x9", Name: "主冻存盒", Kind: BoxCryo9x9, ZoneKey: "-80", Rows: 9, Cols: 9},
	}

	w := New(Callbacks{
		ListPantry: func() (runs.PantryLedger, error) {
			return runs.PantryLedger{Items: append([]runs.PantryItem(nil), items...)}, nil
		},
		UpsertPantry: func(input runs.PantryUpsert) (runs.PantryItem, error) {
			for i := range items {
				if items[i].ID == input.ID {
					items[i].Location = input.Location
					items[i].Revision++
					return items[i], nil
				}
			}
			ni := runs.PantryItem{ID: input.ID, Name: input.Name, Location: input.Location, Revision: 1}
			items = append(items, ni)
			return ni, nil
		},
		LoadPantryMeta: func() (map[string]PantryItemMeta, error) {
			cp := map[string]PantryItemMeta{}
			for k, v := range meta {
				cp[k] = clonePantryMeta(v)
			}
			return cp, nil
		},
		SavePantryMeta: func(m map[string]PantryItemMeta) error {
			meta = map[string]PantryItemMeta{}
			for k, v := range m {
				meta[k] = clonePantryMeta(v)
			}
			return nil
		},
		LoadPantryBoxes: func() ([]PantryBox, error) {
			return append([]PantryBox(nil), boxes...), nil
		},
		SavePantryBoxes: func(b []PantryBox) error {
			boxes = append([]PantryBox(nil), b...)
			return nil
		},
	})

	w.OpenPantryBox("box-9x9", "B3")
	if err := w.PlaceReagentInBoxSlot("p-1", "box-9x9", "B3", false); err != nil {
		t.Fatalf("PlaceReagentInBoxSlot: %v", err)
	}
	if w.activeBoxID != "box-9x9" || w.selectedBoxSlot != "B3" {
		t.Fatalf("expected activeBoxID=box-9x9 slot=B3 after placement, got %q %q", w.activeBoxID, w.selectedBoxSlot)
	}

	// Simulate external/sync reload via ResetPantryState while box still exists.
	w.ResetPantryState()
	if w.activeBoxID != "box-9x9" || w.selectedBoxSlot != "B3" {
		t.Fatalf("expected ResetPantryState to preserve activeBoxID=box-9x9 slot=B3, got %q %q", w.activeBoxID, w.selectedBoxSlot)
	}

	// If the box disappears on reload (e.g. vault switch or deleted box), activeBoxID must clear.
	boxes = nil
	w.ResetPantryState()
	if w.activeBoxID != "" {
		t.Fatalf("expected activeBoxID cleared when box no longer exists, got %q", w.activeBoxID)
	}
}

func TestSprint1VesselIconMatchingAndZeroVolumeNoFalseAlert(t *testing.T) {
	iconCases := []struct {
		name, loc, volNote string
		notEP              bool
		want               labsticker.VesselID
	}{
		{"FBS 500 mL", "4°C 冷藏架", "", true, labsticker.VesselMediaBottle500},
		{"DMEM 高糖培养基", "4°C 冷藏架", "", true, labsticker.VesselMediaBottle500},
		{"RPMI 1640", "4°C", "", true, labsticker.VesselMediaBottle500},
		{"1× PBS 缓冲液", "4°C 冷藏架", "", true, labsticker.VesselReagentGL45},
		{"1× PBS 缓冲液", "常温避光", "", true, labsticker.VesselAmberBottle500},
		{"HBSS", "4°C", "", true, labsticker.VesselReagentGL45},
		{"无水乙醇", "常温", "500 mL", true, labsticker.VesselReagentGL45},
		{"2.5% 戊二醛", "4°C", "", true, labsticker.VesselAmberBottle500},
		{"Tris 溶液瓶", "常温", "", true, labsticker.VesselReagentGL45},
		{"某试剂", "常温", "100 mL", true, labsticker.VesselReagentGL45},
		{"某液体 50 mL", "4°C", "", true, labsticker.VesselReagentGL45},
	}
	for _, tc := range iconCases {
		got := SuggestPantryVesselID(tc.name, tc.loc, tc.volNote)
		if tc.notEP && got == labsticker.VesselEP15 {
			t.Fatalf("SuggestPantryVesselID(%q, %q, %q) returned EP tube %q", tc.name, tc.loc, tc.volNote, got)
		}
		if got != tc.want {
			t.Fatalf("SuggestPantryVesselID(%q, %q, %q) = %q, want %q", tc.name, tc.loc, tc.volNote, got, tc.want)
		}
	}

	// Unconfigured 0.0 mL reagent must NOT trigger false 低库存告警.
	statusTxt, level := pantryStockStatus(0, 0, false, false)
	if level != 0 || strings.Contains(statusTxt, "告警") {
		t.Fatalf("expected unconfigured 0 mL to return level 0 without alert, got level=%d text=%q", level, statusTxt)
	}
	// Configured low-stock reagent MUST trigger 低库存告警.
	if st, lvl := pantryStockStatus(2, 5, false, false); lvl != 3 || st != "低库存告警" {
		t.Fatalf("expected remaining=2 <= threshold=5 to alert, got level=%d text=%q", lvl, st)
	}
	// Tracked stock depleted to 0 via ledger MUST alert.
	if st, lvl := pantryStockStatus(0, 0, true, false); lvl != 3 || st == "未配置库存" {
		t.Fatalf("expected depleted ledger stock to alert, got level=%d text=%q", lvl, st)
	}
	// Render check on unconfigured new reagent dialog.
	w := New(Callbacks{})
	w.OpenNewPantryDialog("4°C 冷藏架")
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		renderPantryStockMeterState(tok, 0, 0, "mL", false, false)
	}, 420, 120)
	tt.Frame()
	if tt.HasText("低库存告警") {
		t.Fatalf("unexpected false 低库存告警 rendered for 0.0 mL unconfigured reagent: %v", tt.Texts())
	}
	if !tt.HasText("未配置库存") {
		t.Fatalf("expected 未配置库存 label, got %v", tt.Texts())
	}
}

func TestSprint1CustomDispenseBatchSaveAndDirtyGuard(t *testing.T) {
	var savedItems []runs.PantryItem
	meta := map[string]PantryItemMeta{}
	w := New(Callbacks{
		UpsertPantry: func(in runs.PantryUpsert) (runs.PantryItem, error) {
			it := runs.PantryItem{
				ID:       "p-" + in.Name,
				Name:     in.Name,
				Location: in.Location,
				Status:   "unopened",
				Revision: 1,
			}
			savedItems = append(savedItems, it)
			return it, nil
		},
		ListPantry: func() (runs.PantryLedger, error) {
			return runs.PantryLedger{Items: savedItems}, nil
		},
		SavePantryMeta: func(m map[string]PantryItemMeta) error {
			meta = m
			return nil
		},
		LoadPantryMeta: func() (map[string]PantryItemMeta, error) {
			return meta, nil
		},
	})

	// 1. Custom dispense unit conversion: 500 μL from 2.0 mL leaves 1.5 mL.
	w.OpenNewPantryDialog("4°C")
	w.pantryDraftMeta.QtyUnit = "mL"
	w.pantryDraftMeta.RemainingQty = 2.0
	w.pantryDispenseStr = "500"
	w.pantryDispenseUnit = "μL"
	if err := w.ApplyCustomPantryDispense(); err != nil {
		t.Fatalf("ApplyCustomPantryDispense: %v", err)
	}
	if math.Abs(w.pantryDraftMeta.RemainingQty-1.5) > 1e-6 {
		t.Fatalf("expected 1.5 mL remaining after dispensing 500 μL, got %v", w.pantryDraftMeta.RemainingQty)
	}

	// 2. Dirty-form guard blocks silent close after typing name.
	w.PantryName = "FBS 500 mL"
	if !w.IsPantryFormDirty() {
		t.Fatal("expected IsPantryFormDirty=true after entering name")
	}
	if w.RequestClosePantryDialog() {
		t.Fatal("expected RequestClosePantryDialog to block closing dirty form")
	}
	if !w.PantryDialogOpen || !w.pantryDirtyConfirmOpen {
		t.Fatalf("expected dialog open with dirty confirm active, open=%v confirm=%v", w.PantryDialogOpen, w.pantryDirtyConfirmOpen)
	}

	// 3. SavePantryDetailAndContinue keeps dialog open in creation mode for batch entry.
	if !w.SavePantryDetailAndContinue() {
		t.Fatalf("SavePantryDetailAndContinue failed: %s", w.pantryDialogErr)
	}
	if !w.PantryDialogOpen || w.PantryName != "" || w.PantryID != "" {
		t.Fatalf("expected dialog kept open and cleared for next item, open=%v name=%q id=%q", w.PantryDialogOpen, w.PantryName, w.PantryID)
	}
	if len(savedItems) != 1 || meta[savedItems[0].ID].VesselID != labsticker.VesselMediaBottle500 {
		t.Fatalf("expected FBS 500 mL saved with media bottle icon, got items=%+v meta=%+v", savedItems, meta)
	}
}

func TestSprint1MobileReagentDetailStickyDispenseAction(t *testing.T) {
	item := runs.PantryItem{ID: "p-pbs", Name: "1× PBS", Location: "4°C 冷藏架", Status: "opened", Revision: 1}
	meta := map[string]PantryItemMeta{
		"p-pbs": {RemainingQty: 50, QtyUnit: "mL", LowStockThreshold: 10},
	}
	w := New(Callbacks{
		ListPantry:     func() (runs.PantryLedger, error) { return runs.PantryLedger{Items: []runs.PantryItem{item}}, nil },
		LoadPantryMeta: func() (map[string]PantryItemMeta, error) { return meta, nil },
		SavePantryMeta: func(m map[string]PantryItemMeta) error { meta = m; return nil },
	})
	w.OpenPantryDetail(item)

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		w.renderMobilePantryDetailPage(tok, "试剂档案 · 1× PBS")
	}, 402, 874)
	tt.Frame()

	// Sprint 5 mobile reagent view opens a clean Read-Only Quick-Deduct card with >=48px glove buttons + top-right 编辑.
	editRect, ok := tt.Find("编辑")
	if !ok {
		t.Fatalf("expected top-right 编辑 button on mobile quick-deduct page, texts=%v", tt.Texts())
	}
	if editRect.Y > 180 {
		t.Fatalf("expected 编辑 action in top sticky header (Y<=180), got Y=%.1f", editRect.Y)
	}
	if editRect.H < 44 {
		t.Fatalf("expected mobile 编辑 touch target >= 44px, got %.1f", editRect.H)
	}
	deductRect, ok := tt.Find("-5 mL")
	if !ok || deductRect.H < 44 {
		t.Fatalf("expected >=44px adaptive-unit mL glove quick-deduct button, ok=%v rect=%+v texts=%v", ok, deductRect, tt.Texts())
	}
}

func TestSprint1VivariumRatDefaultDensityWeightPrecisionSplitAndMobileFields(t *testing.T) {
	var saved []VivariumCage
	w := New(Callbacks{
		SaveVivarium: func(cages []VivariumCage) error {
			saved = append([]VivariumCage(nil), cages...)
			return nil
		},
	})

	// 1. Selecting Rat (大鼠) must comply with GB 14925-2023 (count <= 3, no overcrowding error).
	w.OpenNewVivariumDialog()
	ratSpec, ok := labsticker.LookupAnimal(labsticker.AnimalRat)
	if !ok {
		t.Fatal("missing AnimalRat spec")
	}
	w.SelectVivariumDraftSpecies(ratSpec)
	if int(w.vivariumMaleF+w.vivariumFemaleF+0.5) > 3 {
		t.Fatalf("expected rat default count <= 3, got %vM/%vF", w.vivariumMaleF, w.vivariumFemaleF)
	}
	if warn := VivariumDensityWarning(VivariumCage{
		Species:     w.vivariumDraft.Species,
		MaleCount:   int(w.vivariumMaleF + 0.5),
		FemaleCount: int(w.vivariumFemaleF + 0.5),
		Status:      w.vivariumDraft.Status,
	}); warn != "" {
		t.Fatalf("expected zero density warning for default rat cage, got %q", warn)
	}

	// 2. Mouse weight preserves 0.1 g precision (18.3 stays 18.3).
	mouseSpec, _ := labsticker.LookupAnimal(labsticker.AnimalMouseBlack)
	w.SelectVivariumDraftSpecies(mouseSpec)
	w.vivariumDraft.CageCode = "C-18"
	w.vivariumDraft.Strain = "C57BL/6J"
	w.vivariumWeightF = 18.3
	w.vivariumMaleF = 1
	w.vivariumFemaleF = 4
	w.vivariumDraft.RackPos = "R2-B1"
	w.vivariumDraft.Milestones = []vivarium.Milestone{
		{ID: "ms1", Kind: vivarium.MilestoneHarvest, DateYMD: time.Now().AddDate(0, 0, 5).Format("2006-01-02"), Title: "取材"},
	}
	if !w.SaveVivariumDraft() {
		t.Fatalf("SaveVivariumDraft failed: %s", w.vivariumDialogErr)
	}
	if math.Abs(saved[0].WeightG-18.3) > 1e-6 {
		t.Fatalf("expected weight 18.3 g preserved, got %v", saved[0].WeightG)
	}

	// 3. SplitVivariumCage preserves milestones, assigns distinct RackPos, splits 3 females.
	child, ok := w.SplitVivariumCage(saved[0].ID, 0, 3)
	if !ok {
		t.Fatal("expected SplitVivariumCage to succeed")
	}
	if child.FemaleCount != 3 || child.RackPos == saved[0].RackPos {
		t.Fatalf("unexpected split child: %+v", child)
	}
	if len(child.Milestones) != 1 || child.Milestones[0].Title != "取材" {
		t.Fatalf("expected upcoming milestone preserved in child cage, got %+v", child.Milestones)
	}

	// 4. Mobile New Cage form renders simple core fields first; expanding 更多字段 reveals 供应商 & 检疫适应期.
	w.OpenNewVivariumDialog()
	w.vivS2().moreFieldsOpen = true
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		w.renderMobileVivariumPage(tok, "新建动物笼卡")
	}, 402, 874)
	tt.Frame()
	if !tt.HasText("供应商 / 合格证号") || !tt.HasText("检疫适应期 (天)") {
		t.Fatalf("mobile vivarium form missing 供应商 or 检疫适应期 after expanding 更多字段: %v", tt.Texts())
	}
	if saveRect, found := tt.Find("保存笼卡"); !found || saveRect.H < 44 {
		t.Fatalf("expected mobile 保存笼卡 button >= 44px, found=%v rect=%+v", found, saveRect)
	}
}

func TestSprint1PerVaultLockKeyCanonicalization(t *testing.T) {
	dirA := filepath.Join(t.TempDir(), "VaultAlpha")
	dirB := filepath.Join(t.TempDir(), "VaultBeta")

	keyA1 := VaultLockKey(dirA)
	keyA2 := VaultLockKey(dirA + string(filepath.Separator))
	keyB := VaultLockKey(dirB)

	if keyA1 != keyA2 {
		t.Fatalf("expected identical lock key for canonical path variants: %q vs %q", keyA1, keyA2)
	}
	if keyA1 == keyB {
		t.Fatalf("expected distinct lock keys for different vaults, both %q", keyA1)
	}
	if runtime.GOOS == "windows" {
		if VaultLockKey(strings.ToUpper(dirA)) != keyA1 {
			t.Fatalf("expected case-insensitive lock key match on Windows: %q vs %q", VaultLockKey(strings.ToUpper(dirA)), keyA1)
		}
	}
}
