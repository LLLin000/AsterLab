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
