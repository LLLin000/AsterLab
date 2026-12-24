package vault

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestShardedDeviceAuditLogsAndVerifyAll(t *testing.T) {
	root := t.TempDir()
	v, err := Open(root)
	if err != nil {
		t.Fatalf("Open vault: %v", err)
	}

	// Legacy audit log entry.
	if _, err := v.AppendAuditEvent("system", "legacy_init", "vault", nil); err != nil {
		t.Fatalf("AppendAuditEvent: %v", err)
	}

	// Two independent devices appending concurrently to separate shards.
	evA1, err := v.AppendDeviceAuditEvent("win-lab/01", "alice", "created", "exp1.asterml", map[string]any{"v": 1})
	if err != nil {
		t.Fatalf("AppendDeviceAuditEvent win-lab #1: %v", err)
	}
	evA2, err := v.AppendDeviceAuditEvent("win-lab/01", "alice", "sealed", "exp1.asterml", nil)
	if err != nil {
		t.Fatalf("AppendDeviceAuditEvent win-lab #2: %v", err)
	}
	if evA1.Seq != 1 || evA2.Seq != 2 || evA2.PrevHash != evA1.EntryHash {
		t.Fatalf("unexpected shard A chain: ev1=%+v ev2=%+v", evA1, evA2)
	}

	evB1, err := v.AppendDeviceAuditEvent("mac-book", "bob", "created", "exp2.asterml", nil)
	if err != nil {
		t.Fatalf("AppendDeviceAuditEvent mac-book #1: %v", err)
	}
	if evB1.Seq != 1 || evB1.PrevHash != strings.Repeat("0", 64) {
		t.Fatalf("unexpected shard B genesis entry: %+v", evB1)
	}

	// Verify sanitized filename was written (no slash traversal).
	shardAPath := filepath.Join(root, ".asterlab", "audit_log.win-lab-01.jsonl")
	if _, err := os.Stat(shardAPath); err != nil {
		t.Fatalf("expected sanitized shard file %s: %v", shardAPath, err)
	}

	legacyRep, shards := v.VerifyAllAuditChains()
	if !legacyRep.Valid || legacyRep.Count != 1 {
		t.Fatalf("expected valid legacy report count=1, got %+v", legacyRep)
	}
	if len(shards) != 2 {
		t.Fatalf("expected 2 device shards, got %+v", shards)
	}
	if repA := shards["win-lab-01"]; !repA.Valid || repA.Count != 2 {
		t.Fatalf("expected valid shard win-lab-01 count=2, got %+v", repA)
	}
	if repB := shards["mac-book"]; !repB.Valid || repB.Count != 1 {
		t.Fatalf("expected valid shard mac-book count=1, got %+v", repB)
	}

	// Tamper shard A entry #2 -> VerifyAllAuditChains flags ONLY shard A, legacy and shard B remain valid.
	raw, err := os.ReadFile(shardAPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	var tampered AuditEvent
	if err := json.Unmarshal([]byte(lines[1]), &tampered); err != nil {
		t.Fatal(err)
	}
	tampered.Actor = "mallory"
	tb, _ := json.Marshal(tampered)
	lines[1] = string(tb)
	if err := os.WriteFile(shardAPath, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	legacyRep2, shards2 := v.VerifyAllAuditChains()
	if !legacyRep2.Valid {
		t.Fatalf("legacy audit chain should stay valid, got %+v", legacyRep2)
	}
	if repA := shards2["win-lab-01"]; repA.Valid || repA.BrokenSeq != 2 {
		t.Fatalf("expected tampered shard win-lab-01 brokenSeq=2, got %+v", repA)
	}
	if repB := shards2["mac-book"]; !repB.Valid {
		t.Fatalf("shard mac-book should stay valid, got %+v", repB)
	}
}
