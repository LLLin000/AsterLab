package syncengine

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestMergePantryJSONLV2UnionTxAndRevisionTombstones(t *testing.T) {
	// Device A (v2): deducts 5 mL (tx-a), renames box-1 (rev 2), records weight on cage-1 (rev 2, UTC+8 18:00 == 10:00Z)
	deviceA := strings.Join([]string{
		`{"type":"schema","version":2}`,
		`{"type":"box","id":"box-1","name":"Renamed on A","revision":2,"updatedAt":"2026-12-30T09:00:00Z"}`,
		`{"type":"reagent","id":"r-1","name":"SYBR Mix","revision":2,"updatedAt":"2026-12-30T09:00:00Z"}`,
		`{"type":"vivarium","id":"cage-1","strain":"C57BL/6J","weightG":24.5,"revision":2,"updatedAt":"2026-12-30T18:00:00+08:00"}`,
		`{"type":"tx","txId":"tx-a","itemId":"r-1","kind":"out","delta":-5,"unit":"mL","experimentRef":"projects/a.md","createdAt":"2026-12-30T09:01:00Z"}`,
		`{"type":"tx","txId":"tx-undo-a","itemId":"r-1","kind":"undo","delta":5,"unit":"mL","reversesTxId":"tx-a","createdAt":"2026-12-30T09:02:00Z"}`,
	}, "\n") + "\n"

	// Device B (offline v2): deducts 3 mL (tx-b), deletes box-2 (rev 3 tombstone), weighs cage-1 later (rev 2, 11:00Z > 10:00Z),
	// AND carries an older box-1 (rev 1) that must NOT overwrite Device A's rev 2.
	deviceB := strings.Join([]string{
		`{"type":"schema","version":2}`,
		`{"type":"box","id":"box-1","name":"Stale on B","revision":1,"updatedAt":"2026-12-30T09:59:00Z"}`,
		`{"type":"box","id":"box-2","revision":3,"updatedAt":"2026-12-30T10:30:00Z","deleted":true}`,
		`{"type":"vivarium","id":"cage-1","strain":"C57BL/6J","weightG":25.2,"revision":2,"updatedAt":"2026-12-30T11:00:00Z"}`,
		`{"type":"tx","txId":"tx-b","itemId":"r-1","kind":"out","delta":-3,"unit":"mL","experimentRef":"projects/b.md","createdAt":"2026-12-30T09:05:00Z"}`,
	}, "\n") + "\n"

	mergedAB, resAB, err := MergePantryJSONL([]byte(deviceA), []byte(deviceB))
	if err != nil {
		t.Fatalf("MergePantryJSONL(A,B) error: %v", err)
	}
	mergedBA, resBA, err := MergePantryJSONL([]byte(deviceB), []byte(deviceA))
	if err != nil {
		t.Fatalf("MergePantryJSONL(B,A) error: %v", err)
	}
	if !bytes.Equal(mergedAB, mergedBA) {
		t.Fatalf("merge must be strictly commutative!\nA+B:\n%s\nB+A:\n%s", mergedAB, mergedBA)
	}
	if resAB.SchemaVersion != 2 || resBA.SchemaVersion != 2 {
		t.Fatalf("expected schemaVersion 2, got %d / %d", resAB.SchemaVersion, resBA.SchemaVersion)
	}
	if resAB.TxCount != 3 {
		t.Fatalf("expected 3 unique tx records (tx-a, tx-undo-a, tx-b), got %d:\n%s", resAB.TxCount, mergedAB)
	}

	out := string(mergedAB)
	if !strings.Contains(out, `"Renamed on A"`) || strings.Contains(out, `"Stale on B"`) {
		t.Fatalf("expected box-1 rev 2 from A to win over rev 1 from B:\n%s", out)
	}
	if !strings.Contains(out, `"id":"box-2"`) || !strings.Contains(out, `"deleted":true`) {
		t.Fatalf("expected box-2 tombstone preserved:\n%s", out)
	}
	if !strings.Contains(out, `"weightG":25.2`) {
		t.Fatalf("expected cage-1 11:00Z (B) to win over 18:00+08:00/10:00Z (A):\n%s", out)
	}
	if !strings.Contains(out, `"reversesTxId":"tx-a"`) {
		t.Fatalf("expected undo tx reversesTxId preserved:\n%s", out)
	}
}

func TestMergePantryJSONLMixedV1AndV2PreservesEmbeddedLedger(t *testing.T) {
	v1 := strings.Join([]string{
		`{"type":"schema","version":1}`,
		`{"type":"reagent","id":"r-1","name":"PBS","revision":1,"updatedAt":"2026-12-30T08:00:00Z","meta":{"stockLedger":[{"id":"tx-v1-legacy","dateYMD":"2026-12-30","kind":"out","delta":-25,"unit":"mL","note":"legacy"}]}}`,
	}, "\n") + "\n"
	v2 := strings.Join([]string{
		`{"type":"schema","version":2}`,
		`{"type":"reagent","id":"r-1","name":"PBS","revision":2,"updatedAt":"2026-12-30T09:00:00Z"}`,
		`{"type":"tx","txId":"tx-v2-new","itemId":"r-1","kind":"out","delta":-15,"unit":"mL","createdAt":"2026-12-30T09:00:00Z"}`,
	}, "\n") + "\n"

	merged, res, err := MergePantryJSONL([]byte(v1), []byte(v2))
	if err != nil {
		t.Fatalf("mixed v1/v2 merge failed: %v", err)
	}
	if res.SchemaVersion != 2 || res.TxCount != 2 {
		t.Fatalf("expected schema 2 and 2 preserved txs, got %+v:\n%s", res, merged)
	}
	// Verify every output line is valid JSON.
	for _, line := range strings.Split(strings.TrimSpace(string(merged)), "\n") {
		if !json.Valid([]byte(line)) {
			t.Fatalf("invalid merged JSON line: %s", line)
		}
	}
	if !strings.Contains(string(merged), `"tx-v1-legacy"`) || !strings.Contains(string(merged), `"tx-v2-new"`) {
		t.Fatalf("expected both legacy v1 and new v2 transactions preserved:\n%s", merged)
	}
}
