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

func TestBundleW3_CustomDataDirUnicodeSealAndPrivateKeyDenylist(t *testing.T) {
	srcVault := t.TempDir()

	// Configure custom project data dir in .asterlab/config.json.
	cfgPath := filepath.Join(srcVault, ".asterlab", "config.json")
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		t.Fatal(err)
	}
	cfgBytes, _ := json.Marshal(map[string]any{
		"dataDirName": "rawdata",
		"projectDataDirs": map[string]string{
			"ExoGel-DM": "原始数据",
		},
	})
	if err := os.WriteFile(cfgPath, cfgBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	assets := map[string][]byte{
		"assets/荧光图 1 (final).png":          []byte("PNG-FLUOR-1"),
		"data/ELISA 结果 (1).csv":             []byte("Well,OD450\nA1,0.42\n"),
		"ExoGel-DM/原始数据/WB 汇总 (D3).csv":     []byte("Band,Int\nB1,100\n"),
		"ExoGel-DM/data/细胞成像 2026 (第2批).png": []byte("PNG-CELL-2"),
		"ExoGel-DM/原始数据/曲线图 (2).csv":        []byte("X,Y\n1,2\n"),
	}
	for rel, content := range assets {
		abs := filepath.Join(srcVault, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Write matching seal + public key + forbidden private keys.
	expRel := "ExoGel-DM/封存测试.md"
	expSrc := strings.Join([]string{
		"---",
		"title: 中文路径与自定义 data 目录封存测试",
		"---",
		"",
		"Bare custom data: ./ExoGel-DM/原始数据/WB 汇总 (D3).csv",
		"Markdown image: ![细胞](./data/细胞成像 2026 (第2批).png)",
		"Markdown angle: [结果](<./data/ELISA 结果 (1).csv>)",
		"Wiki embed: ![[荧光图 1 (final).png]]",
		"Wiki custom: ![[原始数据/曲线图 (2).csv|OD曲线]]",
		"Accidentally mentioned private key: .asterlab/keys/lab-main.key.json",
		"Accidentally mentioned TLS key: .asterlab/lan_tls.key.pem",
		"",
	}, "\n")
	expAbs := filepath.Join(srcVault, filepath.FromSlash(expRel))
	if err := os.MkdirAll(filepath.Dir(expAbs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(expAbs, []byte(expSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	sum := sha256.Sum256([]byte(expRel))
	sealRel := ".asterlab/seals/" + hex.EncodeToString(sum[:16]) + ".seal.json"
	pubRel := ".asterlab/keys/lab-main.pub.json"
	privRel := ".asterlab/keys/lab-main.key.json"
	privEncRel := ".asterlab/keys/lab-main.key.enc.json"
	tlsKeyRel := ".asterlab/lan_tls.key.pem"

	sealJSON, _ := json.MarshalIndent(map[string]any{
		"payload": map[string]any{
			"schemaVersion":     2,
			"canonicalization":  "rfc8785",
			"experimentRelPath": expRel,
			"keyId":             "lab-main",
		},
		"signatureHex": strings.Repeat("ab", 64),
	}, "", "  ")
	pubJSON := []byte(`{"keyId":"lab-main","publicKeyHex":"` + strings.Repeat("cd", 32) + `"}`)

	for rel, data := range map[string][]byte{
		sealRel:    sealJSON,
		pubRel:     pubJSON,
		privRel:    []byte(`{"privateKeyHex":"SECRET"}`),
		privEncRel: []byte(`{"encrypted":"SECRET"}`),
		tlsKeyRel:  []byte("-----BEGIN PRIVATE KEY-----\nSECRET\n"),
	} {
		abs := filepath.Join(srcVault, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	bundleBytes, err := ExportAsterBundle(srcVault, expRel, AsterBundleOptions{Title: "Sealed Unicode Bundle"})
	if err != nil {
		t.Fatalf("ExportAsterBundle failed: %v", err)
	}

	// Verify archive entries: all assets + seal + pub key present; NO private keys present.
	zr, err := zip.NewReader(bytes.NewReader(bundleBytes), int64(len(bundleBytes)))
	if err != nil {
		t.Fatal(err)
	}
	entries := map[string]bool{}
	for _, f := range zr.File {
		if isDenylistedPrivateKeyPath(f.Name) {
			t.Fatalf("bundle leaked private key %q", f.Name)
		}
		entries[f.Name] = true
	}
	for rel := range assets {
		if !entries[rel] {
			t.Errorf("bundle missing asset %q; got %v", rel, entries)
		}
	}
	if !entries[sealRel] {
		t.Errorf("bundle missing seal file %q", sealRel)
	}
	if !entries[pubRel] {
		t.Errorf("bundle missing public verification key %q", pubRel)
	}

	// Round-trip import preserves Unicode custom data/, seal, and public key.
	dstVault := t.TempDir()
	res, err := ImportAsterBundle(bundleBytes, dstVault)
	if err != nil {
		t.Fatalf("ImportAsterBundle failed: %v", err)
	}
	if len(res.SealFiles) != 1 || res.SealFiles[0] != sealRel {
		t.Fatalf("unexpected imported SealFiles: %+v", res.SealFiles)
	}
	if len(res.PublicKeyFiles) != 1 || res.PublicKeyFiles[0] != pubRel {
		t.Fatalf("unexpected imported PublicKeyFiles: %+v", res.PublicKeyFiles)
	}
	for rel, want := range assets {
		got, rErr := os.ReadFile(filepath.Join(dstVault, filepath.FromSlash(rel)))
		if rErr != nil || !bytes.Equal(got, want) {
			t.Fatalf("imported asset %q mismatch: err=%v got=%q", rel, rErr, string(got))
		}
	}

	// Explicit private key in ExtraRelPaths must be rejected.
	for _, bad := range []string{privRel, privEncRel, tlsKeyRel} {
		if _, err := ExportAsterBundle(srcVault, expRel, AsterBundleOptions{ExtraRelPaths: []string{bad}}); err == nil {
			t.Fatalf("expected ExportAsterBundle to reject explicit private key %q", bad)
		}
	}

	// Malicious archive containing a private key must be rejected by ImportAsterBundle.
	var badBuf bytes.Buffer
	zw := zip.NewWriter(&badBuf)
	w, _ := zw.Create(tlsKeyRel)
	_, _ = w.Write([]byte("SECRET"))
	_ = zw.Close()
	if _, err := ImportAsterBundle(badBuf.Bytes(), t.TempDir()); err == nil {
		t.Fatal("expected ImportAsterBundle to reject archive with private key")
	}

	// RO-Crate ExportELN includes seal/pub artifacts and rejects private keys.
	elnBytes, err := ExportELN(ELNExportInput{
		Title:   "Sealed RO-Crate",
		AsterML: []byte(expSrc),
		SealFiles: []ELNArtifact{
			{CratePath: sealRel, Name: filepath.Base(sealRel), Data: sealJSON},
			{CratePath: pubRel, Name: filepath.Base(pubRel), Data: pubJSON},
		},
	})
	if err != nil {
		t.Fatalf("ExportELN with seal files failed: %v", err)
	}
	ezr, err := zip.NewReader(bytes.NewReader(elnBytes), int64(len(elnBytes)))
	if err != nil {
		t.Fatal(err)
	}
	elnEntries := map[string]bool{}
	for _, f := range ezr.File {
		elnEntries[f.Name] = true
	}
	if !elnEntries[sealRel] || !elnEntries[pubRel] {
		t.Fatalf("ELN missing seal or public key: %v", elnEntries)
	}

	if _, err := ExportELN(ELNExportInput{
		Title:   "Bad RO-Crate",
		AsterML: []byte(expSrc),
		SealFiles: []ELNArtifact{
			{CratePath: privRel, Name: "lab-main.key.json", Data: []byte("SECRET")},
		},
	}); err == nil {
		t.Fatal("expected ExportELN to reject private key file")
	}
	if _, err := ExportELN(ELNExportInput{
		Title:   "Bad RO-Crate TLS",
		AsterML: []byte(expSrc),
		RawAssets: []ELNArtifact{
			{CratePath: "assets/lan_tls.key.pem", Name: "lan_tls.key.pem", Data: []byte("SECRET")},
		},
	}); err == nil {
		t.Fatal("expected ExportELN to reject lan_tls.key.pem")
	}
}
