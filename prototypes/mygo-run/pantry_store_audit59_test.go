package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"asterlab-mygo-prototype/internal/reagent"
	"asterlab-mygo-prototype/internal/tools"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
	"asterlab-mygo-prototype/internal/vault"
	"asterlab-mygo-prototype/modules/runs"
)

func TestAudit59_PantryStore_IsEmptyMetaAndBoxCanisterRackPreserved(t *testing.T) {
	dir := t.TempDir()
	a := &app{vault: &vault.Vault{Root: dir}}
	dataDir := a.pantryDataDir()
	invalidatePantryCacheForDir(dataDir)

	saved, err := a.localUpsertPantry(runs.PantryUpsert{
		Name:        "Anti-Ki67",
		Location:    "-80°C",
		PurchasedOn: "2026-01-01",
	})
	if err != nil {
		t.Fatalf("localUpsertPantry: %v", err)
	}

	// Meta containing ONLY fields previously ignored by isEmptyPantryMeta must NOT be stripped.
	richMeta := tools.PantryItemMeta{
		ItemType:          "biosample",
		SampleKind:        "细胞株",
		Passage:           "P5",
		FrozenOn:          "2026-02-01",
		CryoMedium:        "90% FBS + 10% DMSO",
		Concentration:     "1e6 cells/mL",
		Operator:          "Dr. Lin",
		RemainingQty:      4.5,
		QtyUnit:           "mL",
		LowStockThreshold: 1.0,
		ExpiresOn:         "2027-01-01",
		RestockBy:         "2026-12-01",
		StockLedger: []reagent.StockTx{
			{ID: "tx-1", DateYMD: "2026-02-01", Kind: reagent.TxIn, Delta: 5.0, Unit: "mL", Note: "入库"},
			{ID: "tx-2", DateYMD: "2026-02-02", Kind: reagent.TxOut, Delta: -0.5, Unit: "mL", Note: "领用"},
		},
	}
	if isEmptyPantryMeta(richMeta) {
		t.Fatal("expected richMeta to be non-empty")
	}
	// Check individual fields too (RemainingQty-only, Operator-only, StockLedger-only).
	for name, m := range map[string]tools.PantryItemMeta{
		"RemainingQty":      {RemainingQty: 2.5},
		"QtyUnit":           {QtyUnit: "mL"},
		"LowStockThreshold": {LowStockThreshold: 1.0},
		"ItemType":          {ItemType: "biosample"},
		"SampleKind":        {SampleKind: "tissue"},
		"Passage":           {Passage: "P3"},
		"FrozenOn":          {FrozenOn: "2026-01-10"},
		"CryoMedium":        {CryoMedium: "DMSO"},
		"Concentration":     {Concentration: "1 mg/mL"},
		"Operator":          {Operator: "Alice"},
		"ExpiresOn":         {ExpiresOn: "2027-05-01"},
		"RestockBy":         {RestockBy: "2026-11-01"},
		"StockLedger":       {StockLedger: []reagent.StockTx{{ID: "t1", Kind: reagent.TxIn, Delta: 1}}},
	} {
		if isEmptyPantryMeta(m) {
			t.Fatalf("isEmptyPantryMeta wrongly returned true for %s-only meta", name)
		}
	}

	if err := a.savePantryMeta(map[string]tools.PantryItemMeta{saved.ID: richMeta}); err != nil {
		t.Fatalf("savePantryMeta: %v", err)
	}

	// LN2 box with Canister + Rack must survive both delta append AND full compaction rewrite.
	ln2Box := tools.PantryBox{
		ID:       "box-ln2-1",
		Name:     "液氮冻存盒 A",
		Kind:     tools.BoxCryo9x9,
		ZoneKey:  "-196",
		Canister: "罐#2",
		Rack:     "T2-R3",
		ShelfPos: "提篮2",
		Rows:     9,
		Cols:     9,
		Notes:    "主细胞库",
	}
	if err := a.savePantryBoxes([]tools.PantryBox{ln2Box}); err != nil {
		t.Fatalf("savePantryBoxes: %v", err)
	}

	// Cold reload from disk to prove persistence after delta append.
	invalidatePantryCacheForDir(dataDir)
	reloadedMeta, err := a.loadPantryMeta()
	if err != nil {
		t.Fatalf("loadPantryMeta: %v", err)
	}
	gotMeta := reloadedMeta[saved.ID]
	if !pantryMetaEqual(gotMeta, richMeta) {
		t.Fatalf("richMeta lost on reload:\ngot:  %+v\nwant: %+v", gotMeta, richMeta)
	}
	reloadedBoxes, err := a.loadPantryBoxes()
	if err != nil {
		t.Fatalf("loadPantryBoxes: %v", err)
	}
	if len(reloadedBoxes) != 1 || reloadedBoxes[0].Canister != "罐#2" || reloadedBoxes[0].Rack != "T2-R3" {
		t.Fatalf("LN2 box Canister/Rack lost on reload: %+v", reloadedBoxes)
	}

	// Force full canonical compaction rewrite and cold-reload again.
	st, err := loadPantryStore(dataDir)
	if err != nil {
		t.Fatalf("loadPantryStore: %v", err)
	}
	if err := savePantryStore(dataDir, st); err != nil {
		t.Fatalf("savePantryStore: %v", err)
	}
	invalidatePantryCacheForDir(dataDir)
	reloadedMeta2, err := a.loadPantryMeta()
	if err != nil {
		t.Fatalf("loadPantryMeta after compaction: %v", err)
	}
	if !pantryMetaEqual(reloadedMeta2[saved.ID], richMeta) {
		t.Fatalf("richMeta lost after full compaction:\ngot:  %+v\nwant: %+v", reloadedMeta2[saved.ID], richMeta)
	}
	reloadedBoxes2, err := a.loadPantryBoxes()
	if err != nil {
		t.Fatalf("loadPantryBoxes after compaction: %v", err)
	}
	if len(reloadedBoxes2) != 1 || reloadedBoxes2[0].Canister != "罐#2" || reloadedBoxes2[0].Rack != "T2-R3" {
		t.Fatalf("LN2 box Canister/Rack lost after compaction: %+v", reloadedBoxes2)
	}
}

func TestAudit59_MultiRecordDeltaAppendVivariumSplitAndMetaClear(t *testing.T) {
	dir := t.TempDir()
	a := &app{vault: &vault.Vault{Root: dir}}
	dataDir := a.pantryDataDir()
	invalidatePantryCacheForDir(dataDir)

	mouseSpecies := labsticker.SuggestAnimalID("C57BL/6J")
	cages := []tools.VivariumCage{
		{ID: "cage-1", CageCode: "C-01", Species: mouseSpecies, Strain: "C57BL/6J", MaleCount: 5, Status: "active"},
		{ID: "cage-2", CageCode: "C-02", Species: mouseSpecies, Strain: "C57BL/6J", MaleCount: 4, Status: "active"},
	}
	if err := a.saveVivarium(cages); err != nil {
		t.Fatalf("seed saveVivarium: %v", err)
	}
	pantryFile := filepath.Join(dataDir, pantryJSONLFileName)
	rawBefore, err := os.ReadFile(pantryFile)
	if err != nil {
		t.Fatalf("read before: %v", err)
	}
	linesBefore := len(strings.Split(strings.TrimSpace(string(rawBefore)), "\n"))

	// Simulate vivarium.split touching 2 cages (parent updated + child inserted).
	cages[0].MaleCount = 3
	cages = append(cages, tools.VivariumCage{
		ID: "cage-1-s1", CageCode: "C-01-S1", Species: mouseSpecies, Strain: "C57BL/6J", MaleCount: 2, Status: "active",
	})
	if err := a.saveVivarium(cages); err != nil {
		t.Fatalf("split saveVivarium: %v", err)
	}
	rawAfter, err := os.ReadFile(pantryFile)
	if err != nil {
		t.Fatalf("read after: %v", err)
	}
	linesAfter := len(strings.Split(strings.TrimSpace(string(rawAfter)), "\n"))
	if linesAfter != linesBefore+2 {
		t.Fatalf("expected O(1) 2-line append for 2-cage split, got linesBefore=%d linesAfter=%d", linesBefore, linesAfter)
	}

	// Cold reload must reconstruct exact 3 cages with updated counts.
	invalidatePantryCacheForDir(dataDir)
	loaded, err := a.loadVivarium()
	if err != nil {
		t.Fatalf("loadVivarium: %v", err)
	}
	if len(loaded) != 3 {
		t.Fatalf("expected 3 cages after reload, got %d", len(loaded))
	}
	byID := map[string]tools.VivariumCage{}
	for _, c := range loaded {
		byID[c.ID] = c
	}
	if byID["cage-1"].MaleCount != 3 || byID["cage-1-s1"].MaleCount != 2 {
		t.Fatalf("unexpected split counts after reload: parent=%+v child=%+v", byID["cage-1"], byID["cage-1-s1"])
	}

	// Test savePantryMeta O(1) delta append & explicit deletion delta.
	it, err := a.localUpsertPantry(runs.PantryUpsert{Name: "PBS", Location: "4C"})
	if err != nil {
		t.Fatalf("localUpsertPantry: %v", err)
	}
	if err := a.savePantryMeta(map[string]tools.PantryItemMeta{
		it.ID: {RemainingQty: 500, QtyUnit: "mL"},
	}); err != nil {
		t.Fatalf("savePantryMeta set: %v", err)
	}
	invalidatePantryCacheForDir(dataDir)
	m1, _ := a.loadPantryMeta()
	if m1[it.ID].RemainingQty != 500 || m1[it.ID].QtyUnit != "mL" {
		t.Fatalf("expected 500 mL after delta set, got %+v", m1[it.ID])
	}
	// Clear meta via delta append -> must be absent after cold reload.
	if err := a.savePantryMeta(map[string]tools.PantryItemMeta{}); err != nil {
		t.Fatalf("savePantryMeta clear: %v", err)
	}
	invalidatePantryCacheForDir(dataDir)
	m2, _ := a.loadPantryMeta()
	if _, exists := m2[it.ID]; exists {
		t.Fatalf("expected cleared meta to be deleted on cold reload, got %+v", m2[it.ID])
	}
}

func TestAudit59_SinglePassNousListPantryAndHomePinURI(t *testing.T) {
	vRoot := t.TempDir()
	vl, err := vault.Open(vRoot)
	if err != nil {
		t.Fatalf("vault.Open: %v", err)
	}
	a := &app{vault: vl}
	it, err := a.localUpsertPantry(runs.PantryUpsert{Name: "DMEM", Location: "4°C"})
	if err != nil {
		t.Fatalf("localUpsertPantry: %v", err)
	}
	if err := a.savePantryMeta(map[string]tools.PantryItemMeta{
		it.ID: {RemainingQty: 250, QtyUnit: "mL", Operator: "Bob"},
	}); err != nil {
		t.Fatalf("savePantryMeta: %v", err)
	}
	snap, err := a.nousListPantry()
	if err != nil {
		t.Fatalf("nousListPantry: %v", err)
	}
	if len(snap.Ledger.Items) != 1 || snap.Meta[it.ID].RemainingQty != 250 || snap.Meta[it.ID].Operator != "Bob" {
		t.Fatalf("unexpected single-pass nousListPantry snapshot: %+v", snap)
	}

	// Verify PinKindURI resolves as PinStatusActive.
	pin, err := vl.AddHomePin(vault.HomePin{Kind: vault.PinKindURI, Target: "calendar://upcoming", LabelOverride: "近期日程"})
	if err != nil {
		t.Fatalf("AddHomePin uri: %v", err)
	}
	resolved := vl.ResolveHomePin(pin, nil)
	if resolved.Status != vault.PinStatusActive || resolved.DisplayLabel != "近期日程" {
		t.Fatalf("expected active URI pin, got %+v", resolved)
	}
}
