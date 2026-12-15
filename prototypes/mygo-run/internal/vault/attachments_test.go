package vault

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"testing"
)

func TestVaultExternalAttachmentOver2MiBAndTamperGuard(t *testing.T) {
	root := t.TempDir()
	v, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}

	// Build a > 2 MiB payload (2.5 MiB)
	payload := bytes.Repeat([]byte("ASTERLAB-HISTOLOGY-RAW-IMAGE-DATA-"), 78000)
	if len(payload) <= 2<<20 {
		t.Fatalf("expected > 2 MiB payload, got %d", len(payload))
	}
	wantSum := sha256.Sum256(payload)
	wantHex := hex.EncodeToString(wantSum[:])

	ref, err := v.StoreExternalAttachment(payload, "col1_20x_fov1.tif", "image/tiff")
	if err != nil {
		t.Fatalf("StoreExternalAttachment: %v", err)
	}
	if ref.SHA256 != wantHex || ref.SizeBytes != int64(len(payload)) {
		t.Fatalf("unexpected ref: %+v", ref)
	}
	if !strings.HasPrefix(ref.AssetPath, "./assets/blobs/"+wantHex[:2]+"/") {
		t.Fatalf("expected content-addressed blob path, got %q", ref.AssetPath)
	}

	// Deduplication check
	ref2, err := v.StoreExternalAttachment(payload, "duplicate_name.tif", "image/tiff")
	if err != nil || ref2.AssetPath != ref.AssetPath {
		t.Fatalf("expected dedup path %q, got %+v err=%v", ref.AssetPath, ref2, err)
	}

	// Read and verify lossless recovery
	got, err := v.ReadAndVerifyExternalAttachment(ref)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("ReadAndVerifyExternalAttachment failed: err=%v len=%d", err, len(got))
	}

	// Tamper with stored blob and verify SHA-256 rejection
	abs := v.AbsPath(ref.AssetPath)
	tampered := append([]byte(nil), payload...)
	tampered[0] ^= 0xff
	if err := os.WriteFile(abs, tampered, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := v.ReadAndVerifyExternalAttachment(ref); err == nil {
		t.Fatal("expected SHA-256 verification error after tampering")
	}
}
