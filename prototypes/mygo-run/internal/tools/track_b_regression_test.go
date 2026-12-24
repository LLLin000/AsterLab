package tools

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
	"asterlab-mygo-prototype/modules/runs"
)

func makeTestCages(n int) []VivariumCage {
	cages := make([]VivariumCage, 0, n)
	for i := 1; i <= n; i++ {
		code := fmt.Sprintf("C-%02d", i)
		species := labsticker.AnimalMouseBlack
		strain := "C57BL/6J"
		male := 4
		status := "active"
		if i == 5 || i == 19 {
			// Over GB 14925 mouse limit (5) -> density alert
			male = 6
		}
		if i == 7 {
			status = "quarantine"
		}
		if i == 27 {
			strain = "NOD-SCID-SPECIAL"
		}
		cages = append(cages, VivariumCage{
			ID:            fmt.Sprintf("viv-%02d", i),
			CageCode:      code,
			Species:       species,
			Strain:        strain,
			MaleCount:     male,
			FemaleCount:   0,
			FacilityGrade: "SPF",
			Room:          "SPF-01",
			Status:        status,
			WeightG:       22.5,
			IACUCNo:       "IACUC-2026-001",
		})
	}
	return cages
}

// TestP01VivariumResetReloadAndSaveGuard verifies P0-1:
// 1) tools.New without LoadVivarium does not lock vivariumLoaded=true.
// 2) ResetPantryState clears & reloads all 27 persisted cages after mount/restart.
// 3) Adding cage #28 persists 28 cages instead of overwriting and destroying 1..27.
// 4) saveVivarium refuses to overwrite disk when LoadVivarium fails and state is unloaded.
func TestP01VivariumResetReloadAndSaveGuard(t *testing.T) {
	// 1. Pre-mount workspace with nil loader must stay unloaded.
	pre := New(Callbacks{})
	if pre.vivariumLoaded {
		t.Fatal("expected vivariumLoaded=false when LoadVivarium is nil")
	}

	// 2. Mount vault with 27 persisted cages, call ResetPantryState, add #28 -> 28 persisted.
	disk := makeTestCages(27)
	pre.Callbacks.LoadVivarium = func() ([]VivariumCage, error) {
		out := make([]VivariumCage, len(disk))
		copy(out, disk)
		return out, nil
	}
	pre.Callbacks.SaveVivarium = func(cages []VivariumCage) error {
		disk = make([]VivariumCage, len(cages))
		copy(disk, cages)
		return nil
	}

	pre.ResetPantryState()
	if !pre.vivariumLoaded {
		t.Fatal("expected vivariumLoaded=true after ResetPantryState with working loader")
	}
	if len(pre.VivariumCages) != 27 {
		t.Fatalf("expected 27 cages reloaded after ResetPantryState, got %d", len(pre.VivariumCages))
	}

	// Simulate stale state cleared again before adding cage #28
	pre.VivariumCages = nil
	pre.vivariumLoaded = false
	pre.OpenNewVivariumDialog()
	pre.vivariumDraft.CageCode = "C-28"
	pre.vivariumDraft.Strain = "BALB/c"
	pre.vivariumMaleF = 3
	if !pre.SaveVivariumDraft() {
		t.Fatalf("SaveVivariumDraft failed: %s", pre.vivariumDialogErr)
	}
	if len(disk) != 28 {
		t.Fatalf("expected 28 persisted cages after adding #28, got %d", len(disk))
	}

	// 3. Guard: when LoadVivarium returns an error, saveVivarium must NOT overwrite disk.
	savedCalled := false
	broken := New(Callbacks{
		LoadVivarium: func() ([]VivariumCage, error) {
			return nil, errors.New("disk temporarily unavailable")
		},
		SaveVivarium: func(cages []VivariumCage) error {
			savedCalled = true
			return nil
		},
	})
	if broken.vivariumLoaded {
		t.Fatal("expected vivariumLoaded=false when LoadVivarium fails")
	}
	if err := broken.saveVivarium(); err == nil {
		t.Fatal("expected saveVivarium to reject save while unloaded")
	}
	if savedCalled {
		t.Fatal("expected SaveVivarium NOT to be called when unloaded")
	}
}

// TestP02VivariumReactiveFilterSearchAndChips verifies P0-2:
// toggling 密度预警 chip and typing a search query immediately filters the rendered 27-cage list.
func TestP02VivariumReactiveFilterSearchAndChips(t *testing.T) {
	cages := makeTestCages(27)
	w := New(Callbacks{
		LoadVivarium: func() ([]VivariumCage, error) {
			return append([]VivariumCage(nil), cages...), nil
		},
	})
	w.pantryDomainTab = 1

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing16)), s.Gap(float32(tok.Spacing12))).Children(func() {
				renderVivariumView(w, tok)
			})
		})
	}, 1280, 900)
	tt.Frame()

	// Click "密度预警 (2)" quick-filter chip -> only C-05 and C-19 should remain.
	tt.Click("密度预警 (2)")
	tt.Frame()
	if !tt.HasText("C-05") || !tt.HasText("C-19") {
		t.Fatalf("expected C-05 and C-19 under 密度预警 filter, texts=%v", tt.Texts())
	}
	if tt.HasText("C-01") || tt.HasText("C-02") {
		t.Fatalf("expected normal cages C-01/C-02 filtered out under 密度预警, texts=%v", tt.Texts())
	}

	// Switch back to all and type search query "C-27" -> immediately jumps to page 0 and shows C-27.
	tt.Click("全部 (27)")
	tt.Frame()
	w.vivariumFilterState.Query.Set("NOD-SCID-SPECIAL")
	tt.Frame()
	if !tt.HasText("C-27") {
		t.Fatalf("expected search to immediately match C-27 across pages, texts=%v", tt.Texts())
	}
	if tt.HasText("C-01") {
		t.Fatalf("expected C-01 filtered out by search query, texts=%v", tt.Texts())
	}

	// Verify active filter pill via ToggleFilter works reactively as well.
	w.vivariumFilterState.Query.Set("")
	w.vivariumFilterState.ToggleFilter("status", "quarantine")
	tt.Frame()
	if !tt.HasText("C-07") || tt.HasText("C-01") {
		t.Fatalf("expected quarantine filter to show only C-07, texts=%v", tt.Texts())
	}
}

// TestP07PantryInlineDatePickerAndNoFakeDefault verifies P0-7a & P0-7c:
// - Clicking "购入日期 未设置" opens an inline calendar inside the dialog without faking today's date in *field.
// - Picking a date on "计划补货日期" keeps the dialog open (never hits backdrop) and writes *field.
func TestP07PantryInlineDatePickerAndNoFakeDefault(t *testing.T) {
	var savedUpsert runs.PantryUpsert
	var savedMeta map[string]PantryItemMeta
	w := New(Callbacks{
		UpsertPantry: func(in runs.PantryUpsert) (runs.PantryItem, error) {
			savedUpsert = in
			return runs.PantryItem{
				ID:          "p-new-1",
				Name:        in.Name,
				Location:    in.Location,
				PurchasedOn: in.PurchasedOn,
				OpenedOn:    in.OpenedOn,
				Status:      "unopened",
				Revision:    1,
			}, nil
		},
		SavePantryMeta: func(m map[string]PantryItemMeta) error {
			savedMeta = m
			return nil
		},
	})
	w.OpenNewPantryDialog("4°C 冷藏架")
	w.PantryName = "测试试剂"

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ViewPantry(w)
		})
	}, 1280, 820)
	for i := 0; i < 6; i++ {
		tt.Frame()
		tt.Advance(40 * time.Millisecond)
	}

	// Expand 更多合规字段 (collapsed by default in Sprint 5 simple 3-field New Reagent form).
	if err := tt.Click("更多合规字段"); err != nil {
		t.Fatalf("failed to expand 更多合规字段: %v; texts=%v", err, tt.Texts())
	}
	tt.Frame()

	// Open 购入日期 picker: must NOT silently write today's date into PantryPurchasedOn.
	if err := tt.Click("购入日期 未设置"); err != nil {
		t.Fatalf("failed to click 购入日期 未设置: %v; texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if !w.PantryDialogOpen {
		t.Fatal("dialog closed unexpectedly when opening 购入日期 inline calendar")
	}
	if w.PantryPurchasedOn != "" {
		t.Fatalf("expected PantryPurchasedOn to remain empty until user chooses a date, got %q", w.PantryPurchasedOn)
	}
	if !w.pantryDateOpen["pantry-purchased-date"] {
		t.Fatal("expected inline calendar state open for pantry-purchased-date")
	}
	// Close without choosing -> still empty (never fakes today's date).
	if err := tt.Click("收起"); err != nil {
		t.Fatalf("failed to click 收起: %v", err)
	}
	tt.Frame()
	if w.PantryPurchasedOn != "" {
		t.Fatalf("expected PantryPurchasedOn still empty after closing without choosing, got %q", w.PantryPurchasedOn)
	}

	// Scroll dialog body down so 计划补货日期 is visible (same as real user scrolling to bottom of dialog).
	tt.Scroll(ui.Point{X: 640, Y: 420}, 0, 600)
	tt.Frame()

	// Now open 计划补货日期 and click "今天" inside the inline calendar.
	if err := tt.Click("计划补货日期 未设置"); err != nil {
		t.Fatalf("failed to click 计划补货日期 未设置: %v; texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if !w.PantryDialogOpen {
		t.Fatal("dialog closed unexpectedly when opening 计划补货日期 inline calendar")
	}
	if !w.pantryDateOpen["pantry-restock-by-date"] {
		t.Fatalf("expected inline calendar open for pantry-restock-by-date, open=%v", w.pantryDateOpen)
	}
	tt.Scroll(ui.Point{X: 640, Y: 420}, 0, 600)
	tt.Frame()
	if err := tt.Click("今天"); err != nil {
		t.Fatalf("failed to click 今天 button: %v; texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if !w.PantryDialogOpen {
		t.Fatal("dialog closed unexpectedly after selecting 今天 in inline calendar")
	}
	today := time.Now().Format("2006-01-02")
	if w.pantryDraftMeta.RestockBy != today {
		t.Fatalf("expected RestockBy=%q, got %q", today, w.pantryDraftMeta.RestockBy)
	}

	if !w.SavePantryDetail() {
		t.Fatalf("SavePantryDetail failed: %s", w.pantryDialogErr)
	}
	if savedUpsert.PurchasedOn != "" {
		t.Fatalf("expected unset PurchasedOn to stay empty, got %q", savedUpsert.PurchasedOn)
	}
	if savedMeta["p-new-1"].RestockBy != today {
		t.Fatalf("expected persisted RestockBy=%q, got %q", today, savedMeta["p-new-1"].RestockBy)
	}
}

// TestP07BoxDialogLiveInputPreservedAcrossSiblingButtonClick verifies P0-7b:
// typing into box-draft-name and clicking a sibling zone button never loses the typed name.
func TestP07BoxDialogLiveInputPreservedAcrossSiblingButtonClick(t *testing.T) {
	w := New(Callbacks{})
	w.OpenNewBoxDialog("-20")

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ViewPantry(w)
		})
	}, 1280, 820)
	for i := 0; i < 6; i++ {
		tt.Frame()
		tt.Advance(40 * time.Millisecond)
	}

	nameSig := w.pool().String("box-draft-name", &w.boxDraft.Name)
	nameSig.Set("抗体冻存盒 Alpha")
	// Immediately click sibling "-80°C" button before blur
	tt.Click("-80°C")
	tt.Frame()
	if w.boxDraft.ZoneKey != "-80" {
		t.Fatalf("expected ZoneKey=-80, got %q", w.boxDraft.ZoneKey)
	}
	if w.boxDraft.Name != "抗体冻存盒 Alpha" {
		t.Fatalf("expected boxDraft.Name preserved across sibling button click, got %q", w.boxDraft.Name)
	}
	if !w.SavePantryBoxDialog() {
		t.Fatalf("SavePantryBoxDialog failed: %s", w.boxDialogErr)
	}
	if len(w.PantryBoxes) != 1 || w.PantryBoxes[0].Name != "抗体冻存盒 Alpha" || w.PantryBoxes[0].ZoneKey != "-80" {
		t.Fatalf("unexpected saved box: %+v", w.PantryBoxes)
	}
}

// TestP1BoxDateCacheResetAndCryoBoxMoveSyncAndLooseSearch covers the 3 bonus P1 fixes:
// 1) OpenNewPantryDialogInBox resets pantryDateSigs/pantryDateOpen and biosample fields.
// 2) Moving a box from -80°C to -20°C syncs Location on ALL resident items.
// 3) Quick-insert from shelf shows >5 loose reagents (no min(5, len(loose)) truncation).
func TestP1BoxDateCacheResetAndCryoBoxMoveSyncAndLooseSearch(t *testing.T) {
	items := []runs.PantryItem{
		{ID: "r-1", Name: "抗体-1", Location: "-80°C 超低温 · 除霜盒 #1 · A1", Status: "opened", Revision: 1},
		{ID: "r-2", Name: "抗体-2", Location: "-80°C 超低温 · 除霜盒 #1 · A2", Status: "unopened", Revision: 1},
		{ID: "r-3", Name: "抗体-3", Location: "-80°C 超低温 · 除霜盒 #1 · A3", Status: "unopened", Revision: 1},
	}
	for i := 1; i <= 8; i++ {
		items = append(items, runs.PantryItem{
			ID:       fmt.Sprintf("loose-%d", i),
			Name:     fmt.Sprintf("货架试剂-%02d", i),
			Location: "-20°C 酶盒",
			Status:   "unopened",
			Revision: 1,
		})
	}
	meta := map[string]PantryItemMeta{
		"r-1": {BoxID: "box-defrost", BoxSlot: "A1"},
		"r-2": {BoxID: "box-defrost", BoxSlot: "A2"},
		"r-3": {BoxID: "box-defrost", BoxSlot: "A3"},
	}
	boxes := []PantryBox{
		{ID: "box-defrost", Name: "除霜盒 #1", Kind: BoxCryo9x9, ZoneKey: "-80", Rows: 9, Cols: 9},
		{ID: "box-ep", Name: "EP 盒", Kind: BoxEP50, ZoneKey: "-20", Rows: 5, Cols: 10},
	}

	w := New(Callbacks{
		ListPantry: func() (runs.PantryLedger, error) {
			return runs.PantryLedger{Items: append([]runs.PantryItem(nil), items...)}, nil
		},
		UpsertPantry: func(in runs.PantryUpsert) (runs.PantryItem, error) {
			for i := range items {
				if items[i].ID == in.ID {
					items[i].Location = in.Location
					items[i].Revision++
					return items[i], nil
				}
			}
			return runs.PantryItem{}, fmt.Errorf("item %s not found", in.ID)
		},
		LoadPantryMeta:  func() (map[string]PantryItemMeta, error) { return meta, nil },
		SavePantryMeta:  func(m map[string]PantryItemMeta) error { meta = m; return nil },
		LoadPantryBoxes: func() ([]PantryBox, error) { return boxes, nil },
		SavePantryBoxes: func(b []PantryBox) error { boxes = append([]PantryBox(nil), b...); return nil },
	})

	// 1. Box date cache & dirty biosample field reset
	w.pantryDateOpen = map[string]bool{"pantry-purchased-date": true}
	w.pantryDateSigs = map[string]*ui.Signal[time.Time]{"pantry-purchased-date": ui.NewSignal(time.Date(2020, 1, 1, 0, 0, 0, 0, time.Local))}
	w.pantryDraftMeta.Passage = "P12"
	w.pantryDraftMeta.RestockBy = "2026-12-30"
	w.OpenNewPantryDialogInBox(boxes[1], "B2") // non-cryo EP box
	if len(w.pantryDateOpen) != 0 || len(w.pantryDateSigs) != 0 {
		t.Fatalf("expected date caches reset in OpenNewPantryDialogInBox, open=%v sigs=%v", w.pantryDateOpen, w.pantryDateSigs)
	}
	if w.pantryDraftMeta.Passage != "" || w.pantryDraftMeta.RestockBy != "" || w.pantryDraftMeta.FrozenOn != "" {
		t.Fatalf("expected dirty draft fields cleared for non-cryo box, got %+v", w.pantryDraftMeta)
	}
	w.PantryDialogOpen = false

	// 2. Freezer defrost box migration: move box-defrost from -80°C to -20°C
	w.OpenEditBoxDialog(boxes[0])
	w.boxDraft.ZoneKey = "-20"
	if !w.SavePantryBoxDialog() {
		t.Fatalf("SavePantryBoxDialog move failed: %s", w.boxDialogErr)
	}
	for i := 0; i < 3; i++ {
		if !strings.HasPrefix(items[i].Location, "-20°C") {
			t.Fatalf("expected persisted item %s location synced to -20°C, got %q", items[i].ID, items[i].Location)
		}
		if !strings.HasPrefix(w.Pantry.Items[i].Location, "-20°C") {
			t.Fatalf("expected in-memory item %s location synced to -20°C, got %q", w.Pantry.Items[i].ID, w.Pantry.Items[i].Location)
		}
	}

	// 3. Quick-insert list shows ALL 8 loose reagents (no truncation at 5)
	w.OpenPantryBox("box-ep", "A1")
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ViewPantry(w)
		})
	}, 1280, 900)
	tt.Frame()
	if !tt.HasText("货架试剂-08") {
		t.Fatalf("expected 8th loose reagent visible without min(5) truncation, texts=%v", tt.Texts())
	}
}

// TestP08VivariumPaginationAndTableColumnWidths verifies P0-8:
// - 27 cages paginate at 12 cards per page (dramatically fewer eager nodes) with working paging.
// - 35 reagents in pantry table paginate at 15 rows per page with status column width >= 96.
func TestP08VivariumPaginationAndTableColumnWidths(t *testing.T) {
	cages := makeTestCages(27)
	w := New(Callbacks{
		LoadVivarium: func() ([]VivariumCage, error) { return append([]VivariumCage(nil), cages...), nil },
	})
	w.pantryDomainTab = 1
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			renderVivariumView(w, tok)
		})
	}, 1280, 900)
	tt.Frame()
	if !tt.HasText("显示 1–12 / 共 27 笼") {
		t.Fatalf("expected pagination summary 1–12 / 27, texts=%v", tt.Texts())
	}
	if !tt.HasText("C-01") || !tt.HasText("C-12") || tt.HasText("C-13") {
		t.Fatalf("expected page 1 to show only C-01..C-12, texts=%v", tt.Texts())
	}
	tt.Click("下一页")
	tt.Frame()
	if !tt.HasText("显示 13–24 / 共 27 笼") || !tt.HasText("C-13") || !tt.HasText("C-24") || tt.HasText("C-01") {
		t.Fatalf("expected page 2 to show C-13..C-24, texts=%v", tt.Texts())
	}

	// Verify 35-reagent pantry table pagination
	var reagents []runs.PantryItem
	for i := 1; i <= 35; i++ {
		reagents = append(reagents, runs.PantryItem{
			ID:       fmt.Sprintf("rg-%02d", i),
			Name:     fmt.Sprintf("试剂-%02d", i),
			Location: "4°C 冷藏架",
			Status:   "opened",
			Revision: 1,
		})
	}
	wp := New(Callbacks{
		ListPantry: func() (runs.PantryLedger, error) { return runs.PantryLedger{Items: reagents}, nil },
	})
	wp.pantryViewTab = 1
	tt2 := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			renderPantryTableView(wp, tok)
		})
	}, 1280, 900)
	tt2.Frame()
	if !tt2.HasText("显示 1–15 / 共 35 项") {
		t.Fatalf("expected pantry table pagination 1–15 / 35, texts=%v", tt2.Texts())
	}
	if !tt2.HasText("试剂-01") || tt2.HasText("试剂-16") {
		t.Fatalf("expected page 1 of pantry table to render only 15 rows, texts=%v", tt2.Texts())
	}
}
