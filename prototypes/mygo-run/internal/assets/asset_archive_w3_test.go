package assets

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeVaultAssetRelPath_ValidAndUnicode(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"./ExoGel-DM/data/Fig1/wb.png", "ExoGel-DM/data/Fig1/wb.png"},
		{"中文课题\\raw_data\\Fig 2\\荧光切片.tif", "中文课题/raw_data/Fig 2/荧光切片.tif"},
		{"ExoGel-DM/data//Fig1/./band.csv/", "ExoGel-DM/data/Fig1/band.csv"},
		{"plate_01.csv", "plate_01.csv"},
	}
	for _, tc := range cases {
		got, err := NormalizeVaultAssetRelPath(tc.in)
		if err != nil {
			t.Fatalf("NormalizeVaultAssetRelPath(%q) unexpected error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("NormalizeVaultAssetRelPath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestNormalizeVaultAssetRelPath_RejectsTraversalAbsoluteAndSidecar(t *testing.T) {
	bad := []string{
		"",
		"   ",
		".",
		"./",
		"../secret.csv",
		"ExoGel-DM/../../etc/passwd",
		"/etc/passwd",
		`C:\Users\Lab\data.csv`,
		"D:/vault/a.png",
		`\\server\share\a.png`,
		"ExoGel-DM/data/a\x00.png",
		"ExoGel-DM/data/photo.asterphoto.json",
		"IMG_001.ASTERPHOTO.JSON",
	}
	for _, in := range bad {
		if got, err := NormalizeVaultAssetRelPath(in); err == nil {
			t.Fatalf("NormalizeVaultAssetRelPath(%q) = %q, expected error", in, got)
		}
	}

	if _, err := NormalizeVaultAssetRelPath("proj/data/x.asterphoto.json"); !errors.Is(err, ErrSidecarForbidden) {
		t.Fatalf("expected ErrSidecarForbidden, got %v", err)
	}
}

func TestParseCustomDataSubpath(t *testing.T) {
	proj, sub, ok := ParseCustomDataSubpath("ExoGel/my_raw/Fig1/免疫荧光/cell.png", "my_raw")
	if !ok || proj != "ExoGel" || sub != "Fig1/免疫荧光" {
		t.Fatalf("got (%q, %q, %v), want (ExoGel, Fig1/免疫荧光, true)", proj, sub, ok)
	}
	proj, sub, ok = ParseCustomDataSubpath("data/Fig2/od450.csv", "")
	if !ok || proj != "" || sub != "Fig2" {
		t.Fatalf("got (%q, %q, %v), want ('', Fig2, true)", proj, sub, ok)
	}
	if _, _, ok := ParseCustomDataSubpath("ExoGel/notes/summary.md", "my_raw"); ok {
		t.Fatalf("expected non-data path to return ok=false")
	}
}

func TestArchiveToContentStore_DedupAndTamperDetection(t *testing.T) {
	root := t.TempDir()
	payload := []byte("Well,OD450\nA1,0.512\nA2,0.489\n")
	wantSumBytes := sha256.Sum256(payload)
	wantSum := hex.EncodeToString(wantSumBytes[:])

	res1, err := ArchiveToContentStore(root, "Fig1_Plate.CSV", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("first archive: %v", err)
	}
	if res1.Deduplicated {
		t.Fatalf("expected first archive Deduplicated=false")
	}
	if res1.SHA256 != wantSum {
		t.Fatalf("sha256 = %q, want %q", res1.SHA256, wantSum)
	}
	wantRel := "assets/blobs/" + wantSum[:2] + "/" + wantSum + ".csv"
	if res1.BlobRelPath != wantRel {
		t.Fatalf("blobRelPath = %q, want %q", res1.BlobRelPath, wantRel)
	}

	// Second archive of identical content deduplicates without duplication.
	res2, err := ArchiveToContentStore(root, "duplicate_copy.csv", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("second archive: %v", err)
	}
	if !res2.Deduplicated || res2.BlobRelPath != res1.BlobRelPath {
		t.Fatalf("expected deduplicated match, got %+v", res2)
	}

	// Forbidden sidecar must be rejected before creating any blob.
	if _, err := ArchiveToContentStore(root, "x.asterphoto.json", strings.NewReader("{}")); !errors.Is(err, ErrSidecarForbidden) {
		t.Fatalf("expected ErrSidecarForbidden, got %v", err)
	}

	// Verify succeeds on intact blob, rejects tampered bytes.
	if err := VerifyArchivedBlob(root, res1.BlobRelPath, wantSum); err != nil {
		t.Fatalf("verify intact blob: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(res1.BlobRelPath)), []byte("TAMPERED_BYTE_MODIFICATION"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := VerifyArchivedBlob(root, res1.BlobRelPath, wantSum); !errors.Is(err, ErrHashMismatch) {
		t.Fatalf("expected ErrHashMismatch on tampered blob, got %v", err)
	}
}
