package tools

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/modules/runs"
)

func uint32Ptr(v uint32) *uint32 { return &v }

func newSprint2TestWorkspace(t *testing.T, items []runs.PantryItem, meta map[string]PantryItemMeta, boxes []PantryBox) *Workspace {
	t.Helper()
	if meta == nil {
		meta = map[string]PantryItemMeta{}
	}
	w := New(Callbacks{
		ListPantry: func() (runs.PantryLedger, error) {
			return runs.PantryLedger{
				AsOf:           "2026-12-23",
				NearExpiryDays: 30,
				Items:          append([]runs.PantryItem(nil), items...),
			}, nil
		},
		UpsertPantry: func(input runs.PantryUpsert) (runs.PantryItem, error) {
			for i := range items {
				if items[i].ID == input.ID {
					items[i].Name = input.Name
					items[i].Location = input.Location
					items[i].PurchasedOn = input.PurchasedOn
					items[i].OpenedOn = input.OpenedOn
					items[i].ShelfLifeDays = input.ShelfLifeDays
					items[i].OpenedShelfLifeDays = input.OpenedShelfLifeDays
					items[i].Exhausted = input.Exhausted
					if input.Exhausted {
						items[i].Status = "exhausted"
					}
					items[i].Revision++
					return items[i], nil
				}
			}
			ni := runs.PantryItem{
				ID:                  input.ID,
				Name:                input.Name,
				Location:            input.Location,
				PurchasedOn:         input.PurchasedOn,
				OpenedOn:            input.OpenedOn,
				ShelfLifeDays:       input.ShelfLifeDays,
				OpenedShelfLifeDays: input.OpenedShelfLifeDays,
				Exhausted:           input.Exhausted,
				Revision:            1,
				Status:              "unopened",
			}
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
	return w
}

func TestSprint2LN2ZoneIsolationAndCoordinates(t *testing.T) {
	cases := []struct {
		loc  string
		want string
	}{
		{"-196°C 液氮罐#1", "-196"},
		{"LN2 · 罐#1 · T2-R3-B1~B6", "-196"},
		{"液氮提桶 2 号", "-196"},
		{"-80°C 超低温冻存架", "-80"},
		{"-20°C 酶盒", "-20"},
		{"4°C 冷藏架", "4C"},
		{"常温避光", "ambient"},
	}
	for _, tc := range cases {
		got, _, _ := pantryZoneCategory(tc.loc)
		if got != tc.want {
			t.Fatalf("pantryZoneCategory(%q) = %q, want %q", tc.loc, got, tc.want)
		}
	}
	if got := ZoneDisplayPrefix("-196"); got != "-196°C 液氮" {
		t.Fatalf("ZoneDisplayPrefix(-196) = %q", got)
	}
	if got := zonePresetLocation("-196"); got != "-196°C 液氮" {
		t.Fatalf("zonePresetLocation(-196) = %q", got)
	}
	if got := FormatLN2Coord("罐#1", "T2-R3", "种子盒", "B1–B6"); got != "LN2 · 罐#1 · T2-R3-B1~B6" {
		t.Fatalf("FormatLN2Coord = %q", got)
	}

	items := []runs.PantryItem{
		{ID: "cell-1", Name: "SH-SY5Y P6 种子管", Location: "-196°C 液氮", Status: "unopened", Revision: 1},
		{ID: "ab-1", Name: "Anti-GFP -80", Location: "-80°C 超低温", Status: "opened", Revision: 1},
	}
	meta := map[string]PantryItemMeta{
		"cell-1": {ItemType: "biosample", SampleKind: "细胞株", Passage: "P6", RemainingQty: 6, QtyUnit: "管"},
	}
	w := newSprint2TestWorkspace(t, items, meta, nil)

	// Create LN2 box via dialog helper with canister + rack.
	w.OpenNewBoxDialog("-196")
	w.boxDraft.Name = "液氮细胞种子盒 #1"
	w.boxDraft.Canister = "罐#1"
	w.boxDraft.Rack = "T2-R3"
	if !w.SavePantryBoxDialog() {
		t.Fatalf("SavePantryBoxDialog LN2 failed: %s", w.boxDialogErr)
	}
	if len(w.PantryBoxes) != 1 || w.PantryBoxes[0].ZoneKey != "-196" {
		t.Fatalf("expected LN2 box saved with zone -196, got %+v", w.PantryBoxes)
	}
	ln2Box := w.PantryBoxes[0]
	w.OpenNewPantryDialogInBox(ln2Box, "B1")
	if w.pantryDraftMeta.ItemType != "biosample" {
		t.Fatalf("expected LN2 box new item dialog to default to biosample, got %q", w.pantryDraftMeta.ItemType)
	}

	// Place SH-SY5Y in LN2 box and verify shelf isolates -196 from -80.
	slots, err := w.PlaceReagentBatchInBox("cell-1", ln2Box.ID, "B1", 6)
	if err != nil {
		t.Fatalf("PlaceReagentBatchInBox: %v", err)
	}
	if strings.Join(slots, ",") != "B1,B2,B3,B4,B5,B6" {
		t.Fatalf("unexpected batch slots: %v", slots)
	}
	disp := w.FormatPantryDisplayLocation(w.Pantry.Items[0])
	if disp != "LN2 · 罐#1 · T2-R3-B1~B6" {
		t.Fatalf("expected structured LN2 coordinate, got %q", disp)
	}

	w.pantryZoneFilter = "-196"
	tiers, _ := w.buildShelfTiers(w.Pantry.Items)
	if len(tiers) != 1 || tiers[0].ZoneKey != "-196" {
		t.Fatalf("expected only -196 tier when filtering -196, got %+v", tiers)
	}
	w.pantryZoneFilter = "-80"
	tiers80, _ := w.buildShelfTiers(w.Pantry.Items)
	if len(tiers80) != 1 || tiers80[0].ZoneKey != "-80" {
		t.Fatalf("expected only -80 tier when filtering -80, got %+v", tiers80)
	}
}

func TestSprint2BatchCryoPlacementSkipsOccupiedAndGuardsOverflow(t *testing.T) {
	items := []runs.PantryItem{
		{ID: "occ-1", Name: "已占孔细胞", Location: "-196°C 液氮", Revision: 1},
		{ID: "new-cell", Name: "HEK293T P4", Location: "-196°C 液氮", Revision: 1},
	}
	meta := map[string]PantryItemMeta{
		"occ-1": {BoxID: "ln2-1", BoxSlot: "B2"},
	}
	boxes := []PantryBox{
		{ID: "ln2-1", Name: "LN2 Box", Kind: BoxCryo9x9, ZoneKey: "-196", Canister: "罐#1", Rack: "T1-R1", Rows: 9, Cols: 9},
		{ID: "tiny", Name: "Tiny Box", Kind: BoxFalcon50, ZoneKey: "-80", Rows: 2, Cols: 2},
	}
	w := newSprint2TestWorkspace(t, items, meta, boxes)

	// Starting at B1 with B2 occupied must skip B2 and assign B1, B3, B4, B5, B6, B7.
	assigned, err := w.PlaceReagentBatchInBox("new-cell", "ln2-1", "B1", 6)
	if err != nil {
		t.Fatalf("PlaceReagentBatchInBox failed: %v", err)
	}
	want := "B1,B3,B4,B5,B6,B7"
	if strings.Join(assigned, ",") != want {
		t.Fatalf("assigned = %v, want %s", assigned, want)
	}
	sm := w.BoxSlotMap(boxes[0])
	if sm["B2"].ID != "occ-1" {
		t.Fatalf("occupied slot B2 was overwritten by %q", sm["B2"].ID)
	}
	if len(sm) != 7 {
		t.Fatalf("expected 7 total occupied slots, got %d", len(sm))
	}

	// Overflow guard: requesting 6 slots in a 2x2 box must error without partial assignment.
	if _, err := w.PlaceReagentBatchInBox("new-cell", "tiny", "A1", 6); err == nil {
		t.Fatalf("expected insufficient-space error on 2x2 box")
	}
	if got := w.MetaForPantryItem(w.Pantry.Items[1]).BoxID; got != "ln2-1" {
		t.Fatalf("failed batch place must not mutate existing BoxID, got %q", got)
	}
}

func TestSprint2StatusFilterPillsOpenedShelfLifeAndQuickDispense(t *testing.T) {
	asOf := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	items := []runs.PantryItem{
		{ID: "low", Name: "p-AKT 一抗", Location: "-20°C 酶盒", Status: "opened", OpenedOn: "2026-12-10", OpenedShelfLifeDays: uint32Ptr(14), Revision: 1},
		{ID: "dep", Name: "耗尽酶", Location: "-20°C 酶盒", Status: "exhausted", Exhausted: true, Revision: 1},
		{ID: "exp", Name: "FBS 血清", Location: "4°C 冷藏架", Status: "opened", OpenedOn: "2026-12-01", OpenedShelfLifeDays: uint32Ptr(14), Revision: 1},
		{ID: "ok", Name: "2.5% 戊二醛", Location: "4°C 冷藏架", Status: "unopened", ExpiresOn: "2027-05-01", Revision: 1},
	}
	meta := map[string]PantryItemMeta{
		"low": {RemainingQty: 15, QtyUnit: "μL", LowStockThreshold: 20, Operator: "小林"},
		"dep": {RemainingQty: 0, QtyUnit: "μL", LowStockThreshold: 10},
		"exp": {RemainingQty: 40, QtyUnit: "mL", LowStockThreshold: 100},
		"ok":  {RemainingQty: 370, QtyUnit: "mL", LowStockThreshold: 100},
	}
	w := newSprint2TestWorkspace(t, items, meta, nil)

	collect := func(filter string) string {
		var ids []string
		for _, it := range w.Pantry.Items {
			if pantryMatchesStatusFilter(it, w.MetaForPantryItem(it), filter, asOf) {
				ids = append(ids, it.ID)
			}
		}
		return strings.Join(ids, ",")
	}

	if got := collect("low_stock"); got != "low,exp" {
		t.Fatalf("low_stock filter = %q, want low,exp", got)
	}
	if got := collect("depleted"); got != "dep" {
		t.Fatalf("depleted filter = %q, want dep", got)
	}
	// low expires 2026-12-24 (1 day left -> near_expiry); exp expired 2026-12-15 (8 days overdue -> expired)!
	if got := collect("near_expiry"); got != "low,exp" {
		t.Fatalf("near_expiry filter = %q, want low,exp (opened shelf life)", got)
	}

	lowTxt, lowTone := formatPantryExpiryDisplay(items[0], meta["low"], asOf)
	if lowTone != "warning" || !strings.Contains(lowTxt, "开封 14d") {
		t.Fatalf("expected warning tone with 开封 14d, got %q (%s)", lowTxt, lowTone)
	}
	expTxt, expTone := formatPantryExpiryDisplay(items[2], meta["exp"], asOf)
	if expTone != "danger" || !strings.Contains(expTxt, "已过期 8d") {
		t.Fatalf("expected danger tone with 已过期 8d, got %q (%s)", expTxt, expTone)
	}

	// Quick dispense records operator tag & deducts real volume.
	if err := w.QuickDispensePantryItem("low", -5, "μL", "张研究员"); err != nil {
		t.Fatalf("QuickDispensePantryItem: %v", err)
	}
	afterMeta := w.MetaForPantryItem(w.Pantry.Items[0])
	if afterMeta.RemainingQty != 10 {
		t.Fatalf("expected remaining 10 μL after -5 dispense, got %v", afterMeta.RemainingQty)
	}
	if len(afterMeta.StockLedger) == 0 || !strings.Contains(afterMeta.StockLedger[0].Note, "张研究员") {
		t.Fatalf("expected operator tag in stock ledger note, got %+v", afterMeta.StockLedger)
	}
}

func TestSprint2MultiSelectBatchRelocateAndCSVXLSXExport(t *testing.T) {
	items := []runs.PantryItem{
		{ID: "i1", LabelCode: "R-001", Name: "SH-SY5Y P6 种子管", Location: "-80°C 超低温", Status: "unopened", ExpiresOn: "2029-04-01", Revision: 1},
		{ID: "i2", LabelCode: "R-002", Name: "p-AKT 一抗", Location: "-20°C 酶盒", Status: "near_expiry", OpenedOn: "2026-12-10", OpenedShelfLifeDays: uint32Ptr(14), Revision: 1},
		{ID: "i3", LabelCode: "R-003", Name: "FBS 胎牛血清", Location: "4°C 冷藏架", Status: "expired", ExpiresOn: "2026-12-17", Revision: 1},
		{ID: "i4", LabelCode: "R-004", Name: "PBS 缓冲液", Location: "4°C 冷藏架", Status: "unopened", ExpiresOn: "2027-08-01", Revision: 1},
	}
	meta := map[string]PantryItemMeta{
		"i1": {ItemType: "biosample", SampleKind: "细胞株", BoxID: "old-80", BoxSlot: "A1", RemainingQty: 6, QtyUnit: "管", LowStockThreshold: 10, Operator: "小林"},
		"i2": {CatalogNo: "CST #4060", RemainingQty: 15, QtyUnit: "μL", LowStockThreshold: 20},
		"i3": {CatalogNo: "10099-141C", RemainingQty: 40, QtyUnit: "mL", LowStockThreshold: 100},
		"i4": {RemainingQty: 370, QtyUnit: "mL", LowStockThreshold: 100},
	}
	boxes := []PantryBox{
		{ID: "old-80", Name: "-80 冻存盒", Kind: BoxCryo9x9, ZoneKey: "-80", Rows: 9, Cols: 9},
	}
	w := newSprint2TestWorkspace(t, items, meta, boxes)
	w.PantryExportDir = t.TempDir()

	// Multi-select i1 + i2 and batch relocate to -196°C 液氮.
	w.TogglePantrySelection("i1")
	w.TogglePantrySelection("i2")
	if w.SelectedPantryCount() != 2 {
		t.Fatalf("expected 2 selected items, got %d", w.SelectedPantryCount())
	}
	moved, err := w.BatchRelocateSelectedPantry("-196", "")
	if err != nil {
		t.Fatalf("BatchRelocateSelectedPantry: %v", err)
	}
	if moved != 2 {
		t.Fatalf("expected 2 moved, got %d", moved)
	}
	if zk, _, _ := pantryZoneCategory(w.Pantry.Items[0].Location); zk != "-196" {
		t.Fatalf("expected i1 moved to -196, got %q", w.Pantry.Items[0].Location)
	}
	if w.MetaForPantryItem(w.Pantry.Items[0]).BoxID != "" {
		t.Fatalf("expected i1 detached from old -80 box after moving to -196")
	}

	// 1. Full inventory CSV (UTF-8 BOM + Chinese headers + LN2 zone).
	invName, invCSV, invPath, invCount, err := w.ExportPantryData(ExportInventory, "csv", false)
	if err != nil {
		t.Fatalf("ExportInventory csv: %v", err)
	}
	if invName != "inventory_20261223.csv" || invCount != 4 {
		t.Fatalf("unexpected inventory export meta: name=%q count=%d", invName, invCount)
	}
	if !bytes.HasPrefix(invCSV, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("inventory CSV missing UTF-8 BOM")
	}
	if _, err := os.Stat(invPath); err != nil {
		t.Fatalf("expected inventory CSV written to %s: %v", invPath, err)
	}
	cr := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(invCSV, []byte{0xEF, 0xBB, 0xBF})))
	records, err := cr.ReadAll()
	if err != nil || len(records) != 5 {
		t.Fatalf("expected 1 header + 4 rows in inventory CSV, got len=%d err=%v", len(records), err)
	}
	if records[0][2] != "名称" || !strings.Contains(records[1][6], "-196°C 液氮") {
		t.Fatalf("unexpected CSV Chinese header/row: header=%v row1=%v", records[0], records[1])
	}

	// 2. Restock XLSX (filters low-stock / near-expiry / expired = i1, i2, i3; excludes healthy i4).
	rsName, rsXLSX, rsPath, rsCount, err := w.ExportPantryData(ExportRestock, "xlsx", false)
	if err != nil {
		t.Fatalf("ExportRestock xlsx: %v", err)
	}
	if rsName != "restock_20261223.xlsx" || rsCount != 3 {
		t.Fatalf("unexpected restock export meta: name=%q count=%d", rsName, rsCount)
	}
	if filepath.Dir(rsPath) != w.PantryExportDir {
		t.Fatalf("unexpected restock export dir: %s", rsPath)
	}
	zr, err := zip.NewReader(bytes.NewReader(rsXLSX), int64(len(rsXLSX)))
	if err != nil {
		t.Fatalf("restock XLSX is not a valid ZIP: %v", err)
	}
	foundSheet := false
	foundTypes := false
	var sheetBody string
	for _, f := range zr.File {
		if f.Name == "[Content_Types].xml" {
			foundTypes = true
		}
		if f.Name == "xl/worksheets/sheet1.xml" {
			foundSheet = true
			rc, err := f.Open()
			if err != nil {
				t.Fatalf("open sheet1.xml: %v", err)
			}
			b, _ := io.ReadAll(rc)
			_ = rc.Close()
			sheetBody = string(b)
		}
	}
	if !foundTypes || !foundSheet {
		t.Fatalf("XLSX missing required OpenXML entries: types=%v sheet=%v", foundTypes, foundSheet)
	}
	if !strings.Contains(sheetBody, "SH-SY5Y P6 种子管") || !strings.Contains(sheetBody, "FBS 胎牛血清") || strings.Contains(sheetBody, "PBS 缓冲液") {
		t.Fatalf("unexpected restock XLSX sheet content filtering")
	}

	// 3. Selected-only CSV export exports exact selected subset (i1 + i2).
	_, selCSV, _, selCount, err := w.ExportPantryData(ExportRestock, "csv", true)
	if err != nil || selCount != 2 {
		t.Fatalf("expected 2 rows in selected-only restock CSV, got count=%d err=%v", selCount, err)
	}
	if !strings.Contains(string(selCSV), "SH-SY5Y P6") || strings.Contains(string(selCSV), "FBS 胎牛血清") {
		t.Fatalf("selected-only CSV did not filter to selected rows")
	}

	w.ClearPantrySelection()
	if w.SelectedPantryCount() != 0 {
		t.Fatalf("expected selection cleared")
	}
}
