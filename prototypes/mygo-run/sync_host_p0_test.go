package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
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
