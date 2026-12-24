package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
