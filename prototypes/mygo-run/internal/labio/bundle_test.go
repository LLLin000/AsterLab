package labio

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExportAndImportAsterBundleRoundTripAndTamperAndZipSlip(t *testing.T) {
	srcVault := t.TempDir()
	expRel := "projects/cck8_screen.asterml"
	assetRel := "assets/plate_readout_1234.csv"
	snapHex := strings.Repeat("a", 64)
	snapRel := ".asterlab/plan-snapshots/" + snapHex + ".asterml"

	for _, dir := range []string{
		filepath.Join(srcVault, "projects"),
		filepath.Join(srcVault, "assets"),
		filepath.Join(srcVault, ".asterlab", "plan-snapshots"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	expContent := "---\ntitle: CCK-8 Screen\nplan_snapshot: " + snapRel + "\n---\n\nSee readout: ./" + assetRel + "\n"
	assetContent := "Well,OD450\nA1,0.885\n"
	snapContent := "---\ntitle: CCK-8 Screen Frozen\n---\n"

	if err := os.WriteFile(filepath.Join(srcVault, filepath.FromSlash(expRel)), []byte(expContent), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcVault, filepath.FromSlash(assetRel)), []byte(assetContent), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcVault, filepath.FromSlash(snapRel)), []byte(snapContent), 0o644); err != nil {
		t.Fatal(err)
	}

	bundleBytes, err := ExportAsterBundle(srcVault, expRel, AsterBundleOptions{Title: "CCK-8 Bundle"})
	if err != nil {
		t.Fatalf("ExportAsterBundle failed: %v", err)
	}

	// 1. Clean import into a fresh destination vault.
	dstVault := t.TempDir()
	res, err := ImportAsterBundle(bundleBytes, dstVault)
	if err != nil {
		t.Fatalf("ImportAsterBundle failed: %v", err)
	}
	if res.ExperimentRelPath != expRel || len(res.ImportedFiles) != 3 || len(res.AssetFiles) != 1 || len(res.SnapshotFiles) != 1 {
		t.Fatalf("unexpected import summary: %+v", res)
	}
	gotAsset, err := os.ReadFile(filepath.Join(dstVault, filepath.FromSlash(assetRel)))
	if err != nil || string(gotAsset) != assetContent {
		t.Fatalf("imported asset mismatch: err=%v got=%q", err, string(gotAsset))
	}
	gotSnap, err := os.ReadFile(filepath.Join(dstVault, filepath.FromSlash(snapRel)))
	if err != nil || string(gotSnap) != snapContent {
		t.Fatalf("imported snapshot mismatch: err=%v got=%q", err, string(gotSnap))
	}

	// 2. Tamper one file inside the ZIP -> checksum mismatch must reject before writing.
	tamperedZip := rewriteZipEntry(t, bundleBytes, assetRel, []byte("Well,OD450\nA1,9.999\n"))
	tamperDst := t.TempDir()
	if _, err := ImportAsterBundle(tamperedZip, tamperDst); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("expected SHA-256 mismatch error on tampered bundle, got: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tamperDst, filepath.FromSlash(expRel))); !os.IsNotExist(err) {
		t.Fatalf("tampered bundle must not write experiment file to disk")
	}

	// 3. Zip-slip traversal attack -> rejected immediately.
	var slipBuf bytes.Buffer
	zw := zip.NewWriter(&slipBuf)
	w, _ := zw.Create("../../escaped.txt")
	_, _ = w.Write([]byte("evil"))
	_ = zw.Close()
	if _, err := ImportAsterBundle(slipBuf.Bytes(), t.TempDir()); err == nil || !strings.Contains(err.Error(), "zip-slip") {
		t.Fatalf("expected zip-slip path traversal rejection, got: %v", err)
	}
}

func TestExportELNROCrate11(t *testing.T) {
	rawCSV := []byte("Well,OD450\nA1,0.512\n")
	snap := []byte("---\ntitle: Frozen Plan\n---\n")
	exp := []byte("---\ntitle: Assay\n---\n# Assay\n")

	elnBytes, err := ExportELN(ELNExportInput{
		Title:       "HUVEC Viability Study",
		Description: "RO-Crate v1.1 export test",
		AuthorName:  "Lin",
		AuthorORCID: "https://orcid.org/0000-0000-0000-0001",
		AsterML:     exp,
		ArchiveFiles: []ELNArtifact{
			{CratePath: "archive/plan-snapshot.asterml", Name: "plan-snapshot.asterml", Data: snap},
		},
		RawAssets: []ELNArtifact{
			{CratePath: "assets/readout.csv", Name: "readout.csv", Data: rawCSV},
		},
	})
	if err != nil {
		t.Fatalf("ExportELN failed: %v", err)
	}

	zr, err := zip.NewReader(bytes.NewReader(elnBytes), int64(len(elnBytes)))
	if err != nil {
		t.Fatalf("open ELN zip: %v", err)
	}
	parts := map[string][]byte{}
	for _, f := range zr.File {
		raw, rErr := readZipBytes(f)
		if rErr != nil {
			t.Fatal(rErr)
		}
		parts[f.Name] = raw
	}

	metaRaw, ok := parts["ro-crate-metadata.json"]
	if !ok {
		t.Fatal("ELN missing ro-crate-metadata.json")
	}
	var crate struct {
		Context string           `json:"@context"`
		Graph   []map[string]any `json:"@graph"`
	}
	if err := json.Unmarshal(metaRaw, &crate); err != nil {
		t.Fatalf("parse ro-crate-metadata.json: %v", err)
	}
	if crate.Context != ROCrateContext11 {
		t.Fatalf("unexpected @context: %q", crate.Context)
	}

	foundConforms := false
	foundAssetHash := false
	sum := sha256.Sum256(rawCSV)
	wantHash := hex.EncodeToString(sum[:])

	for _, node := range crate.Graph {
		if node["@id"] == "ro-crate-metadata.json" {
			if c, ok := node["conformsTo"].(map[string]any); ok && c["@id"] == ROCrateProfile11 {
				foundConforms = true
			}
		}
		if node["@id"] == "assets/readout.csv" {
			if node["sha256"] == wantHash && node["encodingFormat"] == "text/csv" {
				foundAssetHash = true
			}
		}
	}
	if !foundConforms {
		t.Fatal("ro-crate-metadata.json missing RO-Crate 1.1 conformsTo")
	}
	if !foundAssetHash {
		t.Fatal("ro-crate-metadata.json missing assets/readout.csv File metadata or sha256")
	}
	if !bytes.Equal(parts["assets/readout.csv"], rawCSV) {
		t.Fatal("raw asset bytes mismatch in ELN")
	}
	if !bytes.Equal(parts["archive/plan-snapshot.asterml"], snap) {
		t.Fatal("archive file bytes mismatch in ELN")
	}
}

func rewriteZipEntry(t *testing.T, orig []byte, targetName string, newData []byte) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(orig), int64(len(orig)))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range zr.File {
		raw, err := readZipBytes(f)
		if err != nil {
			t.Fatal(err)
		}
		if f.Name == targetName {
			raw = newData
		}
		w, err := zw.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(raw); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
