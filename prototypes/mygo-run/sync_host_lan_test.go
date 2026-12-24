package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/syncengine"
	"asterlab-mygo-prototype/internal/vault"
)

func TestAppLANHostAndClientMultiRoundSync(t *testing.T) {
	ctx := context.Background()

	desktopRoot := t.TempDir()
	mobileRoot := t.TempDir()

	desktopVault, err := vault.Open(desktopRoot)
	if err != nil {
		t.Fatalf("vault.Open desktop: %v", err)
	}
	mobileVault, err := vault.Open(mobileRoot)
	if err != nil {
		t.Fatalf("vault.Open mobile: %v", err)
	}

	desktopApp := &app{
		vault: desktopVault,
	}
	mobileApp := &app{
		vault: mobileVault,
	}

	// Pin distinct device IDs so per-device Ed25519 keys never collide on `.asterlab/keys/*.pub.json`.
	dCfg := defaultSyncHostConfig()
	dCfg.DeviceID = "desktop-lab-01"
	if err := desktopApp.saveSyncConfig(dCfg); err != nil {
		t.Fatalf("save desktop sync config: %v", err)
	}
	mCfg := defaultSyncHostConfig()
	mCfg.DeviceID = "mobile-phone-02"
	if err := mobileApp.saveSyncConfig(mCfg); err != nil {
		t.Fatalf("save mobile sync config: %v", err)
	}

	// Desktop creates an experiment before starting LAN host.
	hostExpPath := filepath.Join(desktopRoot, "exp-host.asterml")
	if err := os.WriteFile(hostExpPath, []byte("# Host Experiment v1\n"), 0o644); err != nil {
		t.Fatalf("write host exp: %v", err)
	}

	if err := desktopApp.startLANHost(); err != nil {
		t.Fatalf("startLANHost: %v", err)
	}
	defer desktopApp.stopActiveLANHost()

	srv := desktopApp.activeLANHost()
	if srv == nil || !srv.Running() {
		t.Fatalf("expected active running LAN host")
	}
	ticket, ok := srv.CurrentPairingTicket()
	if !ok || strings.TrimSpace(ticket.URI) == "" {
		t.Fatalf("expected active pairing ticket")
	}
	if mat, err := syncengine.EncodeQRMatrix(ticket.URI); err != nil || len(mat) < 21 {
		t.Fatalf("EncodeQRMatrix(ticket.URI): size=%d err=%v", len(mat), err)
	}

	// Mobile pairs with Desktop Host via QR pairing URI.
	_, _, mobPubHex, err := mobileApp.loadVaultSignerKey(mCfg.DeviceID)
	if err != nil {
		t.Fatalf("mobile loadVaultSignerKey: %v", err)
	}
	pairCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	peerCfg, err := syncengine.PairWithLANHost(pairCtx, ticket.URI, "", mCfg.DeviceID, "Bench Phone", mobPubHex)
	if err != nil {
		t.Fatalf("PairWithLANHost: %v", err)
	}
	mCfg.LANClient = &peerCfg
	if err := mobileApp.saveSyncConfig(mCfg); err != nil {
		t.Fatalf("save mobile paired config: %v", err)
	}

	// Round 1: Desktop -> Mobile
	rep1, err := mobileApp.runLANSyncNow(ctx)
	if err != nil {
		t.Fatalf("Round 1 runLANSyncNow: %v", err)
	}
	if len(rep1.TamperAlerts) != 0 {
		t.Fatalf("Round 1 unexpected tamper alerts: %+v", rep1.TamperAlerts)
	}
	got1, err := os.ReadFile(filepath.Join(mobileRoot, "exp-host.asterml"))
	if err != nil || string(got1) != "# Host Experiment v1\n" {
		t.Fatalf("Round 1 mobile missing exp-host.asterml: got=%q err=%v", string(got1), err)
	}
	// Verify Desktop's public key synced, while Desktop's private key NEVER synced.
	if _, err := os.Stat(filepath.Join(mobileRoot, ".asterlab", "keys", "desktop-lab-01.pub.json")); err != nil {
		t.Fatalf("expected desktop public key on mobile: %v", err)
	}
	if _, err := os.Stat(filepath.Join(mobileRoot, ".asterlab", "keys", "desktop-lab-01.key.json")); err == nil {
		t.Fatalf("SECURITY VIOLATION: desktop private key leaked to mobile!")
	}
	if _, err := os.Stat(filepath.Join(mobileRoot, ".asterlab", "lan_peers.json")); err == nil {
		t.Fatalf("SECURITY VIOLATION: desktop lan_peers.json leaked to mobile!")
	}

	// Round 2: Mobile writes new experiment -> Desktop
	if err := os.WriteFile(filepath.Join(mobileRoot, "exp-mobile.asterml"), []byte("# Mobile Bench Note\n"), 0o644); err != nil {
		t.Fatalf("write mobile exp: %v", err)
	}
	rep2, err := mobileApp.runLANSyncNow(ctx)
	if err != nil {
		t.Fatalf("Round 2 runLANSyncNow: %v", err)
	}
	if len(rep2.TamperAlerts) != 0 {
		t.Fatalf("Round 2 unexpected tamper alerts: %+v", rep2.TamperAlerts)
	}
	got2, err := os.ReadFile(filepath.Join(desktopRoot, "exp-mobile.asterml"))
	if err != nil || string(got2) != "# Mobile Bench Note\n" {
		t.Fatalf("Round 2 desktop missing exp-mobile.asterml: got=%q err=%v", string(got2), err)
	}
	if _, err := os.Stat(filepath.Join(desktopRoot, ".asterlab", "keys", "mobile-phone-02.pub.json")); err != nil {
		t.Fatalf("expected mobile public key on desktop: %v", err)
	}
	if _, err := os.Stat(filepath.Join(desktopRoot, ".asterlab", "keys", "mobile-phone-02.key.json")); err == nil {
		t.Fatalf("SECURITY VIOLATION: mobile private key leaked to desktop!")
	}

	// Round 3: Desktop modifies experiment -> Mobile verifies re-signed manifest cleanly
	if err := os.WriteFile(hostExpPath, []byte("# Host Experiment v2 updated\n"), 0o644); err != nil {
		t.Fatalf("update host exp: %v", err)
	}
	rep3, err := mobileApp.runLANSyncNow(ctx)
	if err != nil {
		t.Fatalf("Round 3 runLANSyncNow: %v", err)
	}
	if len(rep3.TamperAlerts) != 0 {
		t.Fatalf("Round 3 unexpected tamper alerts: %+v", rep3.TamperAlerts)
	}
	got3, err := os.ReadFile(filepath.Join(mobileRoot, "exp-host.asterml"))
	if err != nil || string(got3) != "# Host Experiment v2 updated\n" {
		t.Fatalf("Round 3 mobile missing updated exp-host.asterml: got=%q err=%v", string(got3), err)
	}
}

func TestDefaultSyncDeviceIDUnique(t *testing.T) {
	id1 := defaultSyncDeviceID()
	id2 := defaultSyncDeviceID()
	if id1 == "" || id2 == "" || id1 == id2 {
		t.Fatalf("expected unique random DeviceIDs, got %q and %q", id1, id2)
	}
	parts := strings.Split(id1, "-")
	suffix := parts[len(parts)-1]
	if len(suffix) != 8 {
		t.Fatalf("expected 8-hex random suffix in %q, got %q", id1, suffix)
	}
}

func TestAppLANPortPersistenceAndAutoResume(t *testing.T) {
	root := t.TempDir()
	v, err := vault.Open(root)
	if err != nil {
		t.Fatalf("vault.Open: %v", err)
	}
	a1 := &app{vault: v, shell: &shell.Shell{}}
	if err := a1.startLANHost(); err != nil {
		t.Fatalf("startLANHost: %v", err)
	}
	srv1 := a1.activeLANHost()
	if srv1 == nil || !srv1.Running() {
		t.Fatalf("expected running LAN host on a1")
	}
	port1 := srv1.BoundPort()
	if port1 <= 0 {
		t.Fatalf("expected positive bound port, got %d", port1)
	}
	a1.stopActiveLANHost()

	// Simulate app restart with a fresh *app pointing at the same vault.
	a2 := &app{vault: v, shell: &shell.Shell{}}
	defer a2.stopActiveLANHost()
	a2.hydrateSyncShellState()
	srv2 := a2.activeLANHost()
	if srv2 == nil || !srv2.Running() {
		t.Fatalf("expected LAN host auto-resumed on restart via hydrateSyncShellState")
	}
	if srv2.BoundPort() != port1 {
		t.Fatalf("expected persisted port %d reused on restart, got %d", port1, srv2.BoundPort())
	}
}

func TestAppLANSyncFailureDoesNotAdvanceLastSyncAt(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	v, err := vault.Open(root)
	if err != nil {
		t.Fatalf("vault.Open: %v", err)
	}
	a := &app{vault: v, shell: &shell.Shell{}}
	cfg := defaultSyncHostConfig()
	cfg.LastSyncAt = "2026-12-24T01:02:03Z"
	cfg.LANClient = &syncengine.LANPeerClientConfig{
		BaseURL:        "https://127.0.0.1:1",
		TLSFingerprint: strings.Repeat("ab", 32),
		BearerToken:    "dead-token",
		HostDeviceID:   "host-dead",
		LocalDeviceID:  cfg.DeviceID,
	}
	if err := a.saveSyncConfig(cfg); err != nil {
		t.Fatalf("saveSyncConfig: %v", err)
	}
	if _, err := a.runLANSyncNow(ctx); err == nil {
		t.Fatalf("expected error connecting to closed port")
	}
	after, err := a.loadSyncConfig()
	if err != nil {
		t.Fatalf("loadSyncConfig: %v", err)
	}
	if after.LastSyncAt != "2026-12-24T01:02:03Z" {
		t.Fatalf("sync failure MUST NOT advance LastSyncAt: got %q", after.LastSyncAt)
	}
	if !strings.Contains(after.LastError, "无法连接到桌面主机") {
		t.Fatalf("expected calm Chinese error message, got %q", after.LastError)
	}
}

func TestAppResolveSyncConflictModes(t *testing.T) {
	for _, tc := range []struct {
		choice string
		toast  string
	}{
		{"local", "已保留本机版本"},
		{"remote", "已采用对端版本"},
		{"both", "已保留两份文档"},
	} {
		t.Run(tc.choice, func(t *testing.T) {
			root := t.TempDir()
			v, err := vault.Open(root)
			if err != nil {
				t.Fatalf("vault.Open: %v", err)
			}
			sh := &shell.Shell{}
			a := &app{vault: v, shell: sh}
			baseRel := "exp.asterml"
			confRel := "exp.sync-conflict-iPhone-20261224-134500.asterml"
			if err := os.WriteFile(filepath.Join(root, baseRel), []byte("# Local\nlocal body"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, confRel), []byte("# Remote\nremote body"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := a.resolveSyncConflict(baseRel, confRel, tc.choice); err != nil {
				t.Fatalf("resolveSyncConflict(%s): %v", tc.choice, err)
			}
			if _, err := os.Stat(filepath.Join(root, confRel)); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("expected conflict copy removed/renamed, stat err=%v", err)
			}
			baseBytes, err := os.ReadFile(filepath.Join(root, baseRel))
			if err != nil {
				t.Fatalf("read base: %v", err)
			}
			switch tc.choice {
			case "local":
				if !strings.Contains(string(baseBytes), "local body") {
					t.Fatalf("expected local content retained, got %q", string(baseBytes))
				}
			case "remote":
				if !strings.Contains(string(baseBytes), "remote body") {
					t.Fatalf("expected remote content adopted, got %q", string(baseBytes))
				}
			case "both":
				if !strings.Contains(string(baseBytes), "local body") {
					t.Fatalf("expected local content retained in base, got %q", string(baseBytes))
				}
				entries, _ := os.ReadDir(root)
				foundCopy := false
				for _, e := range entries {
					if strings.Contains(e.Name(), "来自 iPhone") && strings.HasSuffix(e.Name(), ".asterml") {
						foundCopy = true
					}
				}
				if !foundCopy {
					t.Fatalf("expected readable kept copy '(来自 iPhone HH-MM).asterml', entries=%v", entries)
				}
			}
			if sh.Toasts == nil {
				t.Fatalf("expected toast %q queued", tc.toast)
			}
			found := false
			for _, item := range sh.Toasts.Items() {
				if strings.Contains(item.Message, tc.toast) {
					found = true
				}
			}
			if !found {
				t.Fatalf("expected toast %q, got %+v", tc.toast, sh.Toasts.Items())
			}
		})
	}
}
