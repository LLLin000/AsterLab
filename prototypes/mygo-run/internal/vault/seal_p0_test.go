package vault

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSealP0_CustomDataDirAndUnicodeAssetRefs(t *testing.T) {
	root := t.TempDir()
	v, err := Open(root)
	if err != nil {
		t.Fatalf("Open vault: %v", err)
	}
	if err := v.SetProjectDataDir("ExoGel-DM", "原始数据"); err != nil {
		t.Fatalf("SetProjectDataDir: %v", err)
	}

	files := map[string][]byte{
		"assets/荧光图 1 (final).png":             []byte("PNG-FLUOR-1"),
		"data/ELISA 结果 (1).csv":                 []byte("Well,OD450\nA1,0.42\n"),
		"ExoGel-DM/原始数据/WB 汇总 (D3).csv":         []byte("Band,Int\nB1,100\n"),
		"ExoGel-DM/data/细胞成像 2026 (第2批).png":    []byte("PNG-CELL-2"),
		"ExoGel-DM/原始数据/曲线图 (2).csv":            []byte("X,Y\n1,2\n"),
	}
	for rel, content := range files {
		abs := v.AbsPath(rel)
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}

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
		"",
	}, "\n")
	if err := os.WriteFile(v.AbsPath(expRel), []byte(expSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	rec, err := v.SealExperiment(expRel, SealOptions{
		SealedBy: "dr.lin@lab.org",
		Meaning:  "final_lock",
		DeviceID: "dev-p0",
	})
	if err != nil {
		t.Fatalf("SealExperiment failed: %v", err)
	}

	sealedSet := map[string]bool{}
	for _, a := range rec.Payload.Assets {
		sealedSet[a.Path] = true
	}
	for rel := range files {
		if !sealedSet[rel] {
			t.Errorf("expected asset %q to be included in seal manifest; got %+v", rel, rec.Payload.Assets)
		}
	}

	if res, err := v.VerifyExperimentSeal(expRel); err != nil || !res.Valid {
		t.Fatalf("VerifyExperimentSeal expected valid=true, got res=%+v err=%v", res, err)
	}

	// Tamper the custom Unicode data file by 1 byte -> verification must catch it.
	tamperRel := "ExoGel-DM/原始数据/WB 汇总 (D3).csv"
	if err := os.WriteFile(v.AbsPath(tamperRel), []byte("Band,Int\nB1,101\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := v.VerifyExperimentSeal(expRel)
	if err == nil || res.Valid {
		t.Fatalf("expected tamper detection for %q, got res=%+v err=%v", tamperRel, res, err)
	}
	found := false
	for _, m := range res.MismatchedFiles {
		if m == tamperRel {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected %q in MismatchedFiles, got %v", tamperRel, res.MismatchedFiles)
	}
}

func TestSealP0_AtomicKeyWriteAndAuditFailClosed(t *testing.T) {
	root := t.TempDir()
	v, err := Open(root)
	if err != nil {
		t.Fatalf("Open vault: %v", err)
	}

	info, err := v.EnsureSigningKey("k1")
	if err != nil {
		t.Fatalf("EnsureSigningKey: %v", err)
	}
	privPath := filepath.Join(v.keysDir(), info.KeyID+".key.json")
	st, err := os.Stat(privPath)
	if err != nil {
		t.Fatalf("stat private key: %v", err)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("expected private key mode 0600, got %o", st.Mode().Perm())
	}
	// Verify no leftover temp files in keys directory.
	entries, err := os.ReadDir(v.keysDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, ent := range entries {
		if strings.HasPrefix(ent.Name(), ".tmp-") {
			t.Fatalf("leftover temp file in keys dir: %s", ent.Name())
		}
	}
	// Verify signing_key_created landed in a device-sharded audit log (not legacy audit_log.jsonl).
	if _, err := os.Stat(v.auditLogPath()); err == nil {
		t.Fatalf("EnsureSigningKey should write to device-sharded audit log, not legacy audit_log.jsonl")
	}
	_, shards := v.VerifyAllAuditChains()
	if len(shards) == 0 {
		t.Fatalf("expected device-sharded audit log after EnsureSigningKey")
	}
	for dev, rep := range shards {
		if !rep.Valid || rep.Count < 1 {
			t.Fatalf("invalid shard %s: %+v", dev, rep)
		}
	}

	// Fail-closed test for SealExperiment: turn target device audit log path into a directory so append fails.
	expRel := "exp_failclosed.md"
	if err := os.WriteFile(v.AbsPath(expRel), []byte("# Test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	badDevice := "ro-audit-dev"
	badAuditPath := v.deviceAuditLogPath(badDevice)
	if err := os.MkdirAll(badAuditPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := v.SealExperiment(expRel, SealOptions{
		KeyID:    "k1",
		SealedBy: "dr.lin",
		DeviceID: badDevice,
	}); err == nil {
		t.Fatalf("expected SealExperiment to fail closed when WORM audit append fails")
	}
	// Seal file must be rolled back on audit failure.
	sealPath := sealFilePathForExp(v.sealsDir(), expRel)
	if _, err := os.Stat(sealPath); !os.IsNotExist(err) {
		t.Fatalf("expected seal file rolled back when audit append failed, stat err=%v", err)
	}

	// Fail-closed test for EnsureSigningKey: make default device audit log a directory.
	defDev := defaultSealAuditDeviceID()
	defAuditPath := v.deviceAuditLogPath(defDev)
	_ = os.Remove(defAuditPath)
	if err := os.MkdirAll(defAuditPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := v.EnsureSigningKey("k2"); err == nil {
		t.Fatalf("expected EnsureSigningKey to fail closed when WORM audit append fails")
	}
	if _, err := os.Stat(filepath.Join(v.keysDir(), "k2.key.json")); !os.IsNotExist(err) {
		t.Fatalf("expected k2 private key rolled back when audit append failed")
	}
	if _, err := os.Stat(filepath.Join(v.keysDir(), "k2.pub.json")); !os.IsNotExist(err) {
		t.Fatalf("expected k2 public key rolled back when audit append failed")
	}
}

func TestSealW3_MarshalCanonicalJSONRFC8785(t *testing.T) {
	// 1. Key ordering must follow UTF-16 code units, not UTF-8 byte order:
	// U+E000 (UTF-16 0xE000) sorts AFTER U+1F600 (UTF-16 surrogate 0xD83D 0xDE00),
	// whereas in UTF-8 bytes 0xEE < 0xF0.
	obj := map[string]any{
		"\uE000": "bmp-pua",
		"😀":      "emoji-supp",
		"b":      2,
		"a":      1,
		"html":   "<tag>&\"x\"</tag>",
		"zero":   -0.0,
		"nested": map[string]any{"z": true, "a": nil},
		"ctrl":   "a\nb\tc\x01",
	}
	got, err := MarshalCanonicalJSON(obj)
	if err != nil {
		t.Fatalf("MarshalCanonicalJSON: %v", err)
	}
	want := `{"a":1,"b":2,"ctrl":"a\nb\tc\u0001","html":"<tag>&\"x\"</tag>","nested":{"a":null,"z":true},"zero":0,"😀":"emoji-supp","":"bmp-pua"}`
	if string(got) != want {
		t.Fatalf("canonical JSON mismatch:\n got: %s\nwant: %s", string(got), want)
	}

	// 2. Identical output regardless of map construction order.
	obj2 := map[string]any{
		"ctrl":   "a\nb\tc\x01",
		"nested": map[string]any{"a": nil, "z": true},
		"zero":   0,
		"html":   "<tag>&\"x\"</tag>",
		"a":      1,
		"b":      2,
		"😀":      "emoji-supp",
		"\uE000": "bmp-pua",
	}
	got2, err := MarshalCanonicalJSON(obj2)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(got2) {
		t.Fatalf("non-deterministic canonical JSON: %s vs %s", got, got2)
	}
}

func TestSealW3_V1AndV2BackwardsCompat(t *testing.T) {
	root := t.TempDir()
	v, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}

	expV1 := "exp_v1.md"
	expV2 := "exp_v2.md"
	if err := os.WriteFile(v.AbsPath(expV1), []byte("# Legacy V1 <assay>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(v.AbsPath(expV2), []byte("# Canonical V2 <assay> & data\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Default SealExperiment stays v1 for backwards compatibility.
	rec1, err := v.SealExperiment(expV1, SealOptions{
		SealedBy: "alice",
		Meaning:  "approval",
		DeviceID: "dev-v1",
	})
	if err != nil {
		t.Fatalf("v1 SealExperiment failed: %v", err)
	}
	if rec1.Payload.SchemaVersion != SealSchemaVersion || rec1.Payload.Canonicalization != "" {
		t.Fatalf("unexpected v1 metadata: %+v", rec1.Payload)
	}
	if res1, err := v.VerifyExperimentSeal(expV1); err != nil || !res1.Valid {
		t.Fatalf("v1 verification failed: res=%+v err=%v", res1, err)
	}

	// SealExperimentV2 signs with RFC 8785 JCS.
	rec2, err := v.SealExperimentV2(expV2, SealOptions{
		SealedBy: "bob",
		Meaning:  "final_lock",
		DeviceID: "dev-v2",
	})
	if err != nil {
		t.Fatalf("v2 SealExperimentV2 failed: %v", err)
	}
	if rec2.Payload.SchemaVersion != SealSchemaVersionV2 || rec2.Payload.Canonicalization != CanonicalizationRFC8785 {
		t.Fatalf("unexpected v2 metadata: %+v", rec2.Payload)
	}
	if res2, err := v.VerifyExperimentSeal(expV2); err != nil || !res2.Valid {
		t.Fatalf("v2 verification failed: res=%+v err=%v", res2, err)
	}

	// Downgrading v2 record metadata to v1 must fail signature verification.
	downgraded := *rec2
	downgraded.Payload.SchemaVersion = SealSchemaVersion
	downgraded.Payload.Canonicalization = ""
	if bad, err := v.VerifyExperimentSealRecord(&downgraded); err == nil || bad.Valid {
		t.Fatalf("expected v2->v1 downgrade tamper rejected, got %+v", bad)
	}
}
