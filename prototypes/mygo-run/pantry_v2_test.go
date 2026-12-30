package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/reagent"
	"asterlab-mygo-prototype/internal/tools"
	"asterlab-mygo-prototype/modules/runs"
)

func TestPantryV2TxRecordsRevisionsAndV1Migration(t *testing.T) {
	dir := t.TempDir()
	v1Path := filepath.Join(dir, pantryJSONLFileName)

	// Write a v1 pantry.jsonl with embedded meta.stockLedger, box without revision,
	// and vivarium cage with legacy local-minute updatedAt.
	v1Content := strings.Join([]string{
		`{"type":"schema","version":1}`,
		`{"type":"box","id":"box-1","name":"Cryo A","kind":"cryobox_9x9","zoneKey":"-80","rows":9,"cols":9}`,
		`{"type":"reagent","id":"r-1","labelCode":"PN-001","name":"PBS 1X","revision":2,"updatedAt":"2026-12-01T10:00:00Z","meta":{"remainingQty":90,"qtyUnit":"mL","stockLedger":[{"id":"tx-orig-1","dateYMD":"2026-12-01","kind":"out","delta":-10,"unit":"mL","experimentRef":"projects/exp1.md","note":"wash"}]}}`,
		`{"type":"vivarium","id":"cage-1","cageCode":"C-01","strain":"C57BL/6J","maleCount":4,"updatedAt":"2026-12-01 14:30"}`,
	}, "\n") + "\n"
	if err := os.WriteFile(v1Path, []byte(v1Content), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Read compatibility on v1 file.
	st, err := loadPantryStore(dir)
	if err != nil {
		t.Fatalf("load v1 pantry failed: %v", err)
	}
	if len(st.Items) != 1 || len(st.Boxes) != 1 || len(st.Vivarium) != 1 || len(st.TxLog) != 1 {
		t.Fatalf("unexpected v1 load counts: items=%d boxes=%d viv=%d tx=%d", len(st.Items), len(st.Boxes), len(st.Vivarium), len(st.TxLog))
	}
	if st.BoxStates["box-1"].Revision != 1 {
		t.Fatalf("expected default box revision 1, got %d", st.BoxStates["box-1"].Revision)
	}
	if st.VivariumStates["cage-1"].Revision != 1 {
		t.Fatalf("expected default vivarium revision 1, got %d", st.VivariumStates["cage-1"].Revision)
	}
	if _, err := time.Parse(time.RFC3339, st.Vivarium[0].UpdatedAt); err != nil {
		t.Fatalf("expected normalized RFC3339 vivarium updatedAt, got %q (%v)", st.Vivarium[0].UpdatedAt, err)
	}
	if st.TxLog[0].TxID != "tx-orig-1" || st.TxLog[0].ExperimentRef != "projects/exp1.md" {
		t.Fatalf("unexpected migrated tx log: %+v", st.TxLog[0])
	}

	// 2. Migrate v1 -> v2 with backup, verify idempotency.
	backupPath, migrated, err := migratePantryV1ToV2(dir)
	if err != nil || !migrated || backupPath == "" {
		t.Fatalf("migratePantryV1ToV2 failed: backup=%q migrated=%v err=%v", backupPath, migrated, err)
	}
	if _, err := os.Stat(backupPath); err != nil {
		t.Fatalf("expected v1 backup file at %q: %v", backupPath, err)
	}
	v2Raw, err := os.ReadFile(v1Path)
	if err != nil {
		t.Fatal(err)
	}
	v2Str := string(v2Raw)
	if !strings.Contains(v2Str, `"type":"schema","version":2`) {
		t.Fatalf("expected schema version 2 header, got:\n%s", v2Str)
	}
	if !strings.Contains(v2Str, `"type":"tx"`) || !strings.Contains(v2Str, `"txId":"tx-orig-1"`) {
		t.Fatalf("expected independent tx line in v2 output, got:\n%s", v2Str)
	}
	if strings.Contains(v2Str, `"stockLedger"`) {
		t.Fatalf("expected embedded stockLedger stripped in v2 reagent snapshot, got:\n%s", v2Str)
	}

	// Second migration call must be a no-op (idempotent).
	if _, migrated2, err := migratePantryV1ToV2(dir); err != nil || migrated2 {
		t.Fatalf("expected idempotent no-op on second migration, migrated=%v err=%v", migrated2, err)
	}

	// 3. Append independent undo tx record referencing ReversesTxID.
	if err := appendPantryTxRecord(dir, pantryTxRecord{
		TxID:          "tx-undo-1",
		ItemID:        "r-1",
		DateYMD:       "2026-12-02",
		Kind:          pantryTxUndo,
		Delta:         10,
		Unit:          "mL",
		ReversesTxID:  "tx-orig-1",
		ExperimentRef: "projects/exp1.md",
		Operator:      "Lin",
		Note:          "撤销误扣",
		CreatedAt:     "2026-12-02T09:00:00Z",
	}); err != nil {
		t.Fatalf("appendPantryTxRecord failed: %v", err)
	}

	// Force cold reload from disk and verify both txs & tombstones round-trip.
	invalidatePantryCacheForDir(dir)
	reloaded, err := loadPantryStore(dir)
	if err != nil {
		t.Fatalf("cold reload after append tx failed: %v", err)
	}
	if len(reloaded.TxLog) != 2 || reloaded.TxLog[1].ReversesTxID != "tx-orig-1" {
		t.Fatalf("expected 2 tx records with reversesTxId, got %+v", reloaded.TxLog)
	}
	if len(reloaded.Meta["r-1"].StockLedger) != 2 {
		t.Fatalf("expected meta.StockLedger reconciled with 2 txs, got %+v", reloaded.Meta["r-1"].StockLedger)
	}

	// 4. Tombstone deletion on box & vivarium persists and prevents resurrection on reload.
	reloaded.BoxStates["box-1"] = pantryEntityState{Revision: 3, UpdatedAt: "2026-12-03T10:00:00Z", Deleted: true}
	reloaded.Boxes = nil
	reloaded.VivariumStates["cage-1"] = pantryEntityState{Revision: 2, UpdatedAt: "2026-12-03T10:00:00Z", Deleted: true}
	reloaded.Vivarium = nil
	reloaded.Items = append(reloaded.Items, runs.PantryItem{ID: "r-2", Name: "DMEM", Revision: 1})
	reloaded.Meta["r-2"] = tools.PantryItemMeta{StockLedger: []reagent.StockTx{{ID: "tx-r2", DateYMD: "2026-12-03", Kind: reagent.TxIn, Delta: 500, Unit: "mL"}}}
	if err := savePantryStore(dir, reloaded); err != nil {
		t.Fatalf("savePantryStore with tombstones failed: %v", err)
	}
	invalidatePantryCacheForDir(dir)
	after, err := loadPantryStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Boxes) != 0 || !after.BoxStates["box-1"].Deleted || after.BoxStates["box-1"].Revision != 3 {
		t.Fatalf("expected box-1 tombstone rev 3, got boxes=%+v states=%+v", after.Boxes, after.BoxStates)
	}
	if len(after.Vivarium) != 0 || !after.VivariumStates["cage-1"].Deleted || after.VivariumStates["cage-1"].Revision != 2 {
		t.Fatalf("expected cage-1 tombstone rev 2, got viv=%+v states=%+v", after.Vivarium, after.VivariumStates)
	}
	if len(after.TxLog) != 3 {
		t.Fatalf("expected 3 tx records after saving r-2 ledger, got %d", len(after.TxLog))
	}
}
