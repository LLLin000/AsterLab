package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/syncengine"
)

func TestSyncHost_NetworkMeteredRefreshAndTTL_GXC114(t *testing.T) {
	origProbe := networkMeteredProbe
	origNow := networkMeteredNow
	origTTL := networkMeteredTTL
	origKnown := networkMeteredKnown.Load()
	origVal := networkMeteredVal.Load()
	origChecked := networkMeteredCheckedAt.Load()
	defer func() {
		networkMeteredProbe = origProbe
		networkMeteredNow = origNow
		networkMeteredTTL = origTTL
		networkMeteredKnown.Store(origKnown)
		networkMeteredVal.Store(origVal)
		networkMeteredCheckedAt.Store(origChecked)
	}()

	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	metered := true
	networkMeteredNow = func() time.Time { return now }
	networkMeteredTTL = 5 * time.Second
	networkMeteredProbe = func() bool { return metered }

	// Start on cellular metered network.
	if got := refreshNetworkMetered(); !got {
		t.Fatal("expected metered=true on cellular")
	}
	if !networkMeteredVal.Load() || !networkMeteredKnown.Load() {
		t.Fatal("expected metered cache populated")
	}

	// Switch to Wi-Fi and refresh -> must NOT stay stuck on true forever.
	metered = false
	now = now.Add(6 * time.Second)
	if got := refreshNetworkMetered(); got {
		t.Fatal("expected metered=false after switching cellular -> Wi-Fi")
	}
	if networkMeteredVal.Load() {
		t.Fatal("expected cached metered value cleared to false")
	}
}

func TestSyncHost_ResolveConflictRemoteReopensBeforeReset_GXC112(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "ConflictVault")
	a, _ := newWiredFSMTestApp(t, vaultRoot)

	relPath := "Exp/Sample.md"
	conflictRel := "Exp/Sample.conflict-PeerA-20261230-120000.md"
	localSrc := "---\ntitle: 本地旧版本\n---\n\n本地正文\n"
	remoteSrc := "---\ntitle: 对端新版本\n---\n\n对端正文\n"

	if err := asterdoc.WriteFileAtomic(filepath.Join(vaultRoot, filepath.FromSlash(relPath)), []byte(localSrc)); err != nil {
		t.Fatal(err)
	}
	if err := asterdoc.WriteFileAtomic(filepath.Join(vaultRoot, filepath.FromSlash(conflictRel)), []byte(remoteSrc)); err != nil {
		t.Fatal(err)
	}

	staleLD, err := a.docStore.Open(relPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.resolveSyncConflict(relPath, conflictRel, "remote"); err != nil {
		t.Fatalf("resolveSyncConflict remote failed: %v", err)
	}

	diskBytes, err := os.ReadFile(filepath.Join(vaultRoot, filepath.FromSlash(relPath)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(diskBytes), "对端正文") {
		t.Fatalf("expected disk file updated to remote version, got:\n%s", string(diskBytes))
	}
	curLD := a.docStore.Docs[relPath]
	if curLD == nil {
		t.Fatal("expected docStore.Docs[relPath] to be reopened before resetLiveDraftCachesForFile")
	}
	if curLD == staleLD {
		t.Fatal("expected stale LiveDocument instance to be replaced/detached")
	}
	if !strings.Contains(curLD.Source, "对端正文") {
		t.Fatalf("expected reopened LiveDocument to carry remote content, got:\n%s", curLD.Source)
	}
}

func TestSyncHost_ConflictBackupBeforeOverwrite_DXC113(t *testing.T) {
	for _, tc := range []struct {
		choice     string
		wantSide   string
		wantBackup string
	}{
		{choice: "local", wantSide: "_remote_", wantBackup: "对端内容-即将被丢弃"},
		{choice: "remote", wantSide: "_local_", wantBackup: "本机内容-即将被覆盖"},
	} {
		t.Run(tc.choice, func(t *testing.T) {
			vaultRoot := filepath.Join(t.TempDir(), "BackupVault")
			a, sh := newWiredFSMTestApp(t, vaultRoot)

			relPath := "Exp/Assay.md"
			conflictRel := "Exp/Assay.sync-conflict-Phone-20261230-120000.md"
			if err := asterdoc.WriteFileAtomic(filepath.Join(vaultRoot, filepath.FromSlash(relPath)), []byte("本机内容-即将被覆盖")); err != nil {
				t.Fatal(err)
			}
			if err := asterdoc.WriteFileAtomic(filepath.Join(vaultRoot, filepath.FromSlash(conflictRel)), []byte("对端内容-即将被丢弃")); err != nil {
				t.Fatal(err)
			}

			if err := a.resolveSyncConflict(relPath, conflictRel, tc.choice); err != nil {
				t.Fatalf("resolveSyncConflict(%s): %v", tc.choice, err)
			}

			backupDir := filepath.Join(vaultRoot, filepath.FromSlash(conflictBackupDirRel))
			entries, err := os.ReadDir(backupDir)
			if err != nil {
				t.Fatalf("expected conflict backup directory %s: %v", backupDir, err)
			}
			if len(entries) != 1 {
				t.Fatalf("expected 1 backup file, got %d (%v)", len(entries), entries)
			}
			name := entries[0].Name()
			if !strings.Contains(name, tc.wantSide) {
				t.Fatalf("expected backup filename to contain %q, got %q", tc.wantSide, name)
			}
			backupRel := conflictBackupDirRel + "/" + name
			if !syncengine.IsSyncIgnored(backupRel) {
				t.Fatalf("expected conflict backup path %q to be excluded from sync manifest", backupRel)
			}
			backupBytes, err := os.ReadFile(filepath.Join(backupDir, name))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(backupBytes), tc.wantBackup) {
				t.Fatalf("expected backup content %q, got %q", tc.wantBackup, string(backupBytes))
			}

			// Verify terse Chinese toast mentions 已留存历史备份.
			foundToast := false
			if sh != nil && sh.Toasts != nil {
				for _, item := range sh.Toasts.Items() {
					if strings.Contains(item.Message, "已留存历史备份") {
						foundToast = true
					}
				}
			}
			if !foundToast {
				t.Fatalf("expected toast containing '已留存历史备份', got %+v", sh.Toasts)
			}
		})
	}
}
