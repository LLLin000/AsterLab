package vault

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVaultOpenExistingSystemDirsAndACLDiagnostics(t *testing.T) {
	// 1. Pre-existing .asterlab subdirectories must succeed cleanly without touching contents.
	root := t.TempDir()
	cfgDir := filepath.Join(root, SystemDirName)
	for _, sub := range []string{
		cfgDir,
		filepath.Join(cfgDir, TrashDirName),
		filepath.Join(cfgDir, SnapshotsDirName),
		filepath.Join(cfgDir, "cache"),
		filepath.Join(root, AssetsDirName),
		filepath.Join(root, TemplatesDirName),
	} {
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatalf("seed dir %s: %v", sub, err)
		}
	}
	sentinel := filepath.Join(cfgDir, "sentinel.txt")
	if err := os.WriteFile(sentinel, []byte("keep-me"), 0o644); err != nil {
		t.Fatalf("write sentinel: %v", err)
	}
	v, err := Open(root)
	if err != nil {
		t.Fatalf("Open with existing dirs failed: %v", err)
	}
	if v == nil || v.Root == "" {
		t.Fatalf("expected valid Vault")
	}
	got, err := os.ReadFile(sentinel)
	if err != nil || string(got) != "keep-me" {
		t.Fatalf("existing file inside .asterlab disturbed: got=%q err=%v", string(got), err)
	}

	// 2. formatVaultDirInitErr must preserve errors.Is(os.ErrPermission) and surface
	// actionable Windows Low Mandatory Level diagnostics when detected.
	permErr := &os.PathError{Op: "mkdir", Path: cfgDir, Err: os.ErrPermission}
	wrappedNormal := formatVaultDirInitErr(cfgDir, permErr, false)
	if !errors.Is(wrappedNormal, os.ErrPermission) || !strings.Contains(wrappedNormal.Error(), "init vault dir") {
		t.Fatalf("unexpected normal permission error: %v", wrappedNormal)
	}
	if strings.Contains(wrappedNormal.Error(), "Low Mandatory Level") {
		t.Fatalf("unexpected Low Mandatory Level hint when isLowIL=false: %v", wrappedNormal)
	}

	wrappedLowIL := formatVaultDirInitErr(cfgDir, permErr, true)
	if !errors.Is(wrappedLowIL, os.ErrPermission) {
		t.Fatalf("expected errors.Is(os.ErrPermission) for Low-IL wrap: %v", wrappedLowIL)
	}
	if !strings.Contains(wrappedLowIL.Error(), "Low Mandatory Level") || !strings.Contains(wrappedLowIL.Error(), "setintegritylevel Medium") {
		t.Fatalf("expected actionable Low-IL diagnostic hint, got: %v", wrappedLowIL)
	}

	// 3. detectProcessLowIntegrity must run cleanly (read-only) without error or panic.
	_ = detectProcessLowIntegrity()

	// 4. Open against a vault root whose .asterlab path is blocked by a regular file
	// must fail cleanly with "init vault dir".
	blockedRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(blockedRoot, SystemDirName), []byte("not-a-dir"), 0o644); err != nil {
		t.Fatalf("write blocker: %v", err)
	}
	if _, err := Open(blockedRoot); err == nil || !strings.Contains(err.Error(), "init vault dir") {
		t.Fatalf("expected init vault dir error for blocked .asterlab, got: %v", err)
	}
}

func TestWriteFileAtomicPermCleansTempAndCreatesParent(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "nested", "sub", "record.json")
	payload := []byte(`{"ok":true}`)

	if err := writeFileAtomicPerm(target, payload, 0o600); err != nil {
		t.Fatalf("writeFileAtomicPerm failed: %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != string(payload) {
		t.Fatalf("unexpected file content: got=%q err=%v", string(got), err)
	}
	entries, err := os.ReadDir(filepath.Dir(target))
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "record.json" {
		t.Fatalf("expected no orphaned temp files, got: %+v", entries)
	}

	// Overwrite existing file cleanly.
	payload2 := []byte(`{"ok":true,"rev":2}`)
	if err := writeFileAtomicPerm(target, payload2, 0o600); err != nil {
		t.Fatalf("overwrite writeFileAtomicPerm failed: %v", err)
	}
	got2, err := os.ReadFile(target)
	if err != nil || string(got2) != string(payload2) {
		t.Fatalf("unexpected overwritten content: got=%q err=%v", string(got2), err)
	}

	// Target blocked by existing directory must fail and clean up its temp file.
	dirTarget := filepath.Join(base, "nested", "sub", "blocked-dir")
	if err := os.MkdirAll(dirTarget, 0o755); err != nil {
		t.Fatalf("mkdir blocked-dir: %v", err)
	}
	if err := writeFileAtomicPerm(dirTarget, []byte("x"), 0o600); err == nil {
		t.Fatalf("expected error renaming temp file over existing directory")
	}
	entriesAfter, err := os.ReadDir(filepath.Dir(dirTarget))
	if err != nil {
		t.Fatalf("ReadDir after failure: %v", err)
	}
	for _, e := range entriesAfter {
		if strings.HasPrefix(e.Name(), ".tmp-") || strings.HasPrefix(e.Name(), "asterlab-save-") {
			t.Fatalf("orphaned temp file leaked on failure: %s", e.Name())
		}
	}
}
