package recovery

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSaveAndLoadPinnedPlanSnapshotPortabilityAndLegacyFallback(t *testing.T) {
	vaultRoot := t.TempDir()
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	hm := NewHistoryManager(vaultRoot, SnapshotPolicy{
		MaxCopiesPerFile: 1,
		RetentionDays:    1,
		MinInterval:      0,
	})
	hm.NowFn = func() time.Time { return now }

	planSrc := []byte("---\nasterml: \"2.1\"\ntitle: 跨设备计划快照\nscheduled_date: \"2026-12-06\"\n---\n\n#@ 步骤一 {#t0}\n- [ ] 配液\n")
	rec, err := hm.SavePinnedPlanSnapshot(planSrc)
	if err != nil {
		t.Fatalf("SavePinnedPlanSnapshot failed: %v", err)
	}
	wantSum := sha256.Sum256(planSrc)
	wantHex := hex.EncodeToString(wantSum[:])
	if rec.SHA256 != wantHex {
		t.Fatalf("SHA256 mismatch: got %q want %q", rec.SHA256, wantHex)
	}
	wantRel := ".asterlab/plan-snapshots/" + wantHex + ".asterml"
	if rec.RelPath != wantRel {
		t.Fatalf("RelPath mismatch: got %q want %q", rec.RelPath, wantRel)
	}
	if _, err := os.Stat(filepath.Join(vaultRoot, filepath.FromSlash(wantRel))); err != nil {
		t.Fatalf("expected pinned snapshot file at %s: %v", wantRel, err)
	}

	// Idempotent re-save returns same record without corruption.
	rec2, err := hm.SavePinnedPlanSnapshot(planSrc)
	if err != nil || rec2.SHA256 != rec.SHA256 {
		t.Fatalf("idempotent SavePinnedPlanSnapshot failed: rec2=%+v err=%v", rec2, err)
	}

	// LoadPinnedPlanSnapshot verifies SHA-256 and returns exact bytes.
	got, ok := hm.LoadPinnedPlanSnapshot(rec.SHA256)
	if !ok || !bytes.Equal(got, planSrc) {
		t.Fatalf("LoadPinnedPlanSnapshot failed: ok=%v len=%d", ok, len(got))
	}

	// Pruning ephemeral file history (even past RetentionDays) must NEVER prune `.asterlab/plan-snapshots/`.
	expRel := "2026/exp.asterml"
	expAbs := filepath.Join(vaultRoot, filepath.FromSlash(expRel))
	if err := os.MkdirAll(filepath.Dir(expAbs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(expAbs, planSrc, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := hm.SnapshotFile(expRel, "auto", true); err != nil {
		t.Fatal(err)
	}
	now = now.AddDate(0, 0, 30)
	if _, _, err := hm.SnapshotBytes(expRel, []byte("---\ntitle: changed\n---\n"), "auto", true); err != nil {
		t.Fatal(err)
	}
	if _, err := hm.Prune(expRel); err != nil {
		t.Fatal(err)
	}
	if stillThere, ok := hm.LoadPinnedPlanSnapshot(rec.SHA256); !ok || !bytes.Equal(stillThere, planSrc) {
		t.Fatalf("pinned plan snapshot must never be pruned: ok=%v", ok)
	}

	// Tampered `.asterlab/plan-snapshots/<sha256>.asterml` must be rejected by LoadPinnedPlanSnapshot.
	if err := os.WriteFile(rec.AbsPath, []byte("tampered"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := hm.LoadPinnedPlanSnapshot(rec.SHA256); ok {
		t.Fatalf("expected LoadPinnedPlanSnapshot to reject tampered plan snapshot")
	}

	// Legacy vault backward compatibility: if snapshot exists only in `.asterlab/history/*/<sha256>.blob`,
	// LoadPinnedPlanSnapshot falls back and reads it cleanly.
	legacyVault := t.TempDir()
	hmLegacy := NewHistoryManager(legacyVault, DefaultSnapshotPolicy())
	legacyRel := "2026/legacy.asterml"
	legacyAbs := filepath.Join(legacyVault, filepath.FromSlash(legacyRel))
	_ = os.MkdirAll(filepath.Dir(legacyAbs), 0o755)
	_ = os.WriteFile(legacyAbs, planSrc, 0o644)
	legacySnap, _, err := hmLegacy.SnapshotFile(legacyRel, "plan_freeze", true)
	if err != nil {
		t.Fatal(err)
	}
	gotLegacy, ok := hmLegacy.LoadPinnedPlanSnapshot(legacySnap.SHA256)
	if !ok || !bytes.Equal(gotLegacy, planSrc) {
		t.Fatalf("expected fallback read from legacy .asterlab/history/: ok=%v", ok)
	}

	// ReadSnapshotBySHA256 also resolves `.asterlab/plan-snapshots/` when `.asterlab/history/` is absent (fresh device).
	freshVault := t.TempDir()
	hmFresh := NewHistoryManager(freshVault, DefaultSnapshotPolicy())
	recFresh, err := hmFresh.SavePinnedPlanSnapshot(planSrc)
	if err != nil {
		t.Fatal(err)
	}
	gotViaRel, err := hmFresh.ReadSnapshotBySHA256("2026/synced.asterml", recFresh.SHA256)
	if err != nil || !bytes.Equal(gotViaRel, planSrc) {
		t.Fatalf("expected ReadSnapshotBySHA256 to fall back to plan-snapshots: err=%v", err)
	}
}
