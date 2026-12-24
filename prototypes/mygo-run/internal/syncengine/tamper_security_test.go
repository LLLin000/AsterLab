package syncengine

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeTestFile(t *testing.T, root, rel string, content []byte) {
	t.Helper()
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, content, 0o644); err != nil {
		t.Fatal(err)
	}
}

func readTestFile(t *testing.T, root, rel string) ([]byte, error) {
	t.Helper()
	return os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
}

func makeSignedTestSeal(t *testing.T, keyID string, priv ed25519.PrivateKey, expRel string, expContent []byte, assets map[string][]byte) []byte {
	t.Helper()
	pub := priv.Public().(ed25519.PublicKey)
	expSum := sha256.Sum256(canonicalAsterMLBytes(expContent))
	var assetDigests []sealAssetDigestView
	for p, b := range assets {
		aSum := sha256.Sum256(b)
		assetDigests = append(assetDigests, sealAssetDigestView{
			Path:      p,
			SHA256:    hex.EncodeToString(aSum[:]),
			SizeBytes: int64(len(b)),
		})
	}
	payload := sealPayloadView{
		SchemaVersion:     1,
		ExperimentRelPath: expRel,
		ExperimentSHA256:  hex.EncodeToString(expSum[:]),
		Assets:            assetDigests,
		KeyID:             keyID,
		PublicKeyHex:      hex.EncodeToString(pub),
		SealedBy:          "dr.lin@lab.org",
		SealedAt:          time.Now().UTC().Format(time.RFC3339),
		Meaning:           "approval",
	}
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	sig := ed25519.Sign(priv, payloadBytes)
	rec := sealRecordView{
		Payload:      payload,
		SignatureHex: hex.EncodeToString(sig),
	}
	raw, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func buildTestAuditChain(t *testing.T, entries []struct {
	actor  string
	action string
	target string
}) []byte {
	t.Helper()
	var sb strings.Builder
	prevHash := strings.Repeat("0", 64)
	for i, ent := range entries {
		ev := auditEventView{
			Seq:       int64(i + 1),
			Timestamp: time.Date(2026, 12, 24, 1, 0, i, 0, time.UTC).Format(time.RFC3339Nano),
			Actor:     ent.actor,
			Action:    ent.action,
			Target:    ent.target,
			PrevHash:  prevHash,
		}
		h, err := computeAuditEventHash(ev)
		if err != nil {
			t.Fatal(err)
		}
		ev.EntryHash = h
		prevHash = h
		ln, err := json.Marshal(ev)
		if err != nil {
			t.Fatal(err)
		}
		sb.Write(ln)
		sb.WriteByte('\n')
	}
	return []byte(sb.String())
}

func putRemoteEntry(t *testing.T, ctx context.Context, client RemoteStore, manifest *SyncManifest, rel string, content []byte, rev int64, device string) {
	t.Helper()
	if err := client.Put(ctx, rel, content, ""); err != nil {
		t.Fatalf("remote put %s: %v", rel, err)
	}
	manifest.Entries[rel] = ManifestEntry{
		RelPath:  rel,
		SHA256:   SHA256Bytes(content),
		Size:     int64(len(content)),
		Revision: rev,
		DeviceID: device,
	}
}

func TestPathClassificationAndPrivateKeyIsolation(t *testing.T) {
	ignored := []string{
		".asterlab/keys/default.key.json",
		".asterlab/keys/default.key",
		".asterlab/keys/device.pem",
		".asterlab/keys/signing.priv",
		".asterlab/keys/notes.txt",
		".asterlab/sync_config.json",
		".asterlab/lan_sync.json",
		".asterlab/lan_peers.json",
		".asterlab/lan_tls.cert.pem",
		".asterlab/lan_tls.key.pem",
		".asterlab/bench_timer.json",
		".asterlab/audit_log.jsonl",
	}
	for _, p := range ignored {
		if !IsSyncIgnored(p) {
			t.Errorf("IsSyncIgnored(%q) = false, want true", p)
		}
	}

	privKeys := []string{
		".asterlab/keys/default.key.json",
		".asterlab/keys/default.key",
		".asterlab/keys/device.pem",
		".asterlab/keys/signing.priv",
		".asterlab/keys/random.bin",
		".asterlab/lan_tls.key.pem",
	}
	for _, p := range privKeys {
		if !IsPrivateKeyPath(p) {
			t.Errorf("IsPrivateKeyPath(%q) = false, want true", p)
		}
	}

	syncable := []string{
		".asterlab/keys/default.pub.json",
		".asterlab/seals/abc123.seal.json",
		".asterlab/plan-snapshots/snap-001.json",
		".asterlab/runs/run-001.json",
		".asterlab/pantry.jsonl",
		".asterlab/audit_log.win-lab.jsonl",
		".asterlab/audit_log.mac-book.jsonl",
	}
	for _, p := range syncable {
		if IsSyncIgnored(p) {
			t.Errorf("IsSyncIgnored(%q) = true, want false", p)
		}
		if IsPrivateKeyPath(p) {
			t.Errorf("IsPrivateKeyPath(%q) = true, want false", p)
		}
	}

	if !IsImmutableSyncPath(".asterlab/plan-snapshots/snap-001.json") ||
		!IsImmutableSyncPath(".asterlab/seals/abc.seal.json") ||
		!IsImmutableSyncPath(".asterlab/keys/default.pub.json") ||
		IsImmutableSyncPath(".asterlab/runs/run-001.json") ||
		IsImmutableSyncPath("proj/exp.asterml") {
		t.Fatalf("unexpected IsImmutableSyncPath classification")
	}

	if !IsSealRecordPath(".asterlab/seals/abc.seal.json") || IsSealRecordPath(".asterlab/seals/note.txt") {
		t.Fatalf("unexpected IsSealRecordPath classification")
	}

	if !IsDeviceAuditLogPath(".asterlab/audit_log.win-lab.jsonl") ||
		IsDeviceAuditLogPath(".asterlab/audit_log.jsonl") ||
		IsDeviceAuditLogPath(".asterlab/audit_log..jsonl") ||
		IsDeviceAuditLogPath(".asterlab/audit_log.a/b.jsonl") {
		t.Fatalf("unexpected IsDeviceAuditLogPath classification")
	}

	// End-to-end: private keys & local configs are NEVER uploaded to RemoteStore; pubkey IS uploaded.
	srv := newMockWebDAVServer()
	ts := httptest.NewServer(srv)
	defer ts.Close()

	vaultA := t.TempDir()
	writeTestFile(t, vaultA, ".asterlab/keys/default.key.json", []byte(`{"privateKeyHex":"SECRET"}`))
	writeTestFile(t, vaultA, ".asterlab/keys/default.pub.json", []byte(`{"keyId":"default","publicKeyHex":"PUB"}`))
	writeTestFile(t, vaultA, ".asterlab/lan_tls.key.pem", []byte("PRIVATE KEY"))
	writeTestFile(t, vaultA, ".asterlab/sync_config.json", []byte(`{"token":"SECRET"}`))
	writeTestFile(t, vaultA, ".asterlab/lan_sync.json", []byte(`{"psk":"SECRET"}`))
	writeTestFile(t, vaultA, ".asterlab/lan_peers.json", []byte(`[]`))
	writeTestFile(t, vaultA, ".asterlab/lan_tls.cert.pem", []byte("CERT"))
	writeTestFile(t, vaultA, ".asterlab/bench_timer.json", []byte(`{}`))
	writeTestFile(t, vaultA, ".asterlab/audit_log.jsonl", []byte(`{"seq":1}`+"\n"))
	writeTestFile(t, vaultA, ".asterlab/audit_log.win-lab.jsonl", buildTestAuditChain(t, []struct {
		actor  string
		action string
		target string
	}{{"alice", "created", "exp.asterml"}}))

	client, _ := NewWebDAVClient(WebDAVConfig{BaseURL: ts.URL})
	eng, _ := NewEngine(vaultA, client, DefaultDesktopDownloadPolicy(), "win-lab")
	if _, err := eng.Sync(context.Background()); err != nil {
		t.Fatalf("Sync failed: %v", err)
	}

	for _, secret := range ignored {
		if _, err := client.Get(context.Background(), secret); !errors.Is(err, ErrNotFound) {
			t.Fatalf("SECRET FILE %q MUST NOT be uploaded to RemoteStore (got err=%v)", secret, err)
		}
	}
	if _, err := client.Get(context.Background(), ".asterlab/keys/default.pub.json"); err != nil {
		t.Fatalf("public key MUST sync to RemoteStore: %v", err)
	}
	if _, err := client.Get(context.Background(), ".asterlab/audit_log.win-lab.jsonl"); err != nil {
		t.Fatalf("sharded device audit log MUST sync to RemoteStore: %v", err)
	}
}

func TestManifestRollbackRejectedWithoutTouchingLocalFiles(t *testing.T) {
	ctx := context.Background()
	srv := newMockWebDAVServer()
	ts := httptest.NewServer(srv)
	defer ts.Close()

	vaultA := t.TempDir()
	expRel := "proj/assay.asterml"
	localContent := []byte("title: Current Rev 5\n")
	writeTestFile(t, vaultA, expRel, localContent)

	client, _ := NewWebDAVClient(WebDAVConfig{BaseURL: ts.URL})
	eng, _ := NewEngine(vaultA, client, DefaultDesktopDownloadPolicy(), "win-lab")

	// Set local state baseline at LastSyncedVaultRev = 5.
	state := &LocalSyncState{
		SchemaVersion:      ManifestSchemaVersion,
		DeviceID:           "win-lab",
		LastSyncedVaultRev: 5,
		Files: map[string]LocalFileState{
			expRel: {
				RelPath:      expRel,
				BaseSHA256:   SHA256Bytes(localContent),
				BaseRevision: 5,
			},
		},
	}
	if err := SaveLocalSyncStateAtomic(vaultA, state); err != nil {
		t.Fatal(err)
	}

	// Attacker replays an older remote manifest at VaultRevision = 3 trying to revert the experiment.
	oldContent := []byte("title: Rolled Back Rev 3\n")
	m := NewSyncManifest("attacker")
	m.VaultRevision = 3
	putRemoteEntry(t, ctx, client, m, expRel, oldContent, 3, "attacker")
	rawM, err := MarshalManifest(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Put(ctx, ManifestRelPath, rawM, "application/json"); err != nil {
		t.Fatal(err)
	}

	report, err := eng.Sync(ctx)
	if !errors.Is(err, ErrManifestRollback) {
		t.Fatalf("expected ErrManifestRollback, got err=%v report=%+v", err, report)
	}
	if len(report.TamperAlerts) != 1 || report.TamperAlerts[0].Kind != "manifest_rollback" {
		t.Fatalf("expected manifest_rollback TamperAlert, got %+v", report.TamperAlerts)
	}
	gotLocal, rErr := readTestFile(t, vaultA, expRel)
	if rErr != nil || string(gotLocal) != string(localContent) {
		t.Fatalf("local file must remain untouched after rollback rejection: got %q err=%v", string(gotLocal), rErr)
	}
}

func TestManifestEd25519SigningAndTamperRejection(t *testing.T) {
	ctx := context.Background()
	srv := newMockWebDAVServer()
	ts := httptest.NewServer(srv)
	defer ts.Close()

	pubA, privA, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	_, privEvil, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	vaultA := t.TempDir()
	vaultB := t.TempDir()
	writeTestFile(t, vaultA, "proj/signed.asterml", []byte("title: Signed V1\n"))

	cA, _ := NewWebDAVClient(WebDAVConfig{BaseURL: ts.URL})
	cB, _ := NewWebDAVClient(WebDAVConfig{BaseURL: ts.URL})

	engA, _ := NewEngine(vaultA, cA, DefaultDesktopDownloadPolicy(), "win-a")
	engA.SignerKeyID = "lab-key-a"
	engA.SignerPrivKey = privA

	engB, _ := NewEngine(vaultB, cB, DefaultDesktopDownloadPolicy(), "win-b")
	engB.TrustedPubKeys = map[string]ed25519.PublicKey{"lab-key-a": pubA}
	engB.RequireSignedManifest = true

	// 1. Device A signs & uploads; Device B verifies and downloads cleanly.
	if _, err := engA.Sync(ctx); err != nil {
		t.Fatalf("A signed sync failed: %v", err)
	}
	repB, err := engB.Sync(ctx)
	if err != nil {
		t.Fatalf("B verified sync failed: %v", err)
	}
	if len(repB.TamperAlerts) != 0 {
		t.Fatalf("expected 0 tamper alerts on valid signed manifest, got %+v", repB.TamperAlerts)
	}
	gotB, err := readTestFile(t, vaultB, "proj/signed.asterml")
	if err != nil || string(gotB) != "title: Signed V1\n" {
		t.Fatalf("B did not receive signed file: got %q err=%v", string(gotB), err)
	}

	// 2. Tamper manifest payload without re-signing -> Device B rejects with ErrManifestSignatureInvalid.
	rawM, err := cB.Get(ctx, ManifestRelPath)
	if err != nil {
		t.Fatal(err)
	}
	m, err := ParseManifest(rawM)
	if err != nil {
		t.Fatal(err)
	}
	m.VaultRevision++
	tamperedBytes, _ := MarshalManifest(m)
	if err := cB.Put(ctx, ManifestRelPath, tamperedBytes, "application/json"); err != nil {
		t.Fatal(err)
	}
	repTamper, err := engB.Sync(ctx)
	if !errors.Is(err, ErrManifestSignatureInvalid) {
		t.Fatalf("expected ErrManifestSignatureInvalid on tampered manifest, got err=%v", err)
	}
	if len(repTamper.TamperAlerts) == 0 || repTamper.TamperAlerts[0].Kind != "manifest_signature" {
		t.Fatalf("expected manifest_signature alert, got %+v", repTamper.TamperAlerts)
	}

	// 3. Manifest forged with untrusted key -> Device B rejects with ErrManifestSignatureInvalid.
	if err := SignManifest(m, "evil-key", privEvil); err != nil {
		t.Fatal(err)
	}
	forgedBytes, _ := MarshalManifest(m)
	if err := cB.Put(ctx, ManifestRelPath, forgedBytes, "application/json"); err != nil {
		t.Fatal(err)
	}
	repForge, err := engB.Sync(ctx)
	if !errors.Is(err, ErrManifestSignatureInvalid) {
		t.Fatalf("expected ErrManifestSignatureInvalid on forged manifest, got err=%v", err)
	}
	if len(repForge.TamperAlerts) == 0 || repForge.TamperAlerts[0].Kind != "manifest_signature" {
		t.Fatalf("expected manifest_signature alert for forged key, got %+v", repForge.TamperAlerts)
	}

	// 4. Unsigned manifest when RequireSignedManifest=true -> rejected.
	m.SignatureHex = ""
	m.SignerKeyID = ""
	m.SignerPubKeyHex = ""
	unsignedBytes, _ := MarshalManifest(m)
	if err := cB.Put(ctx, ManifestRelPath, unsignedBytes, "application/json"); err != nil {
		t.Fatal(err)
	}
	if _, err := engB.Sync(ctx); !errors.Is(err, ErrManifestSignatureInvalid) {
		t.Fatalf("expected ErrManifestSignatureInvalid on unsigned manifest, got err=%v", err)
	}
}

func TestWORMGuardBlocksRemoteModifyAndDelete(t *testing.T) {
	ctx := context.Background()
	srv := newMockWebDAVServer()
	ts := httptest.NewServer(srv)
	defer ts.Close()

	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	snapRel := ".asterlab/plan-snapshots/snap-001.json"
	sealRel := ".asterlab/seals/sealed1.seal.json"
	expRel := "proj/sealed.asterml"
	pubRel := ".asterlab/keys/default.pub.json"

	snapBytes := []byte(`{"snapshot":"original"}`)
	expBytes := []byte("title: Sealed Original\n")
	sealBytes := makeSignedTestSeal(t, "default", priv, expRel, expBytes, nil)
	pubBytes, _ := json.Marshal(storedPubKeyView{KeyID: "default", PublicKeyHex: hex.EncodeToString(pub)})

	vaultA := t.TempDir()
	vaultB := t.TempDir()
	writeTestFile(t, vaultA, snapRel, snapBytes)
	writeTestFile(t, vaultA, expRel, expBytes)
	writeTestFile(t, vaultA, sealRel, sealBytes)
	writeTestFile(t, vaultA, pubRel, pubBytes)

	cA, _ := NewWebDAVClient(WebDAVConfig{BaseURL: ts.URL})
	cB, _ := NewWebDAVClient(WebDAVConfig{BaseURL: ts.URL})
	engA, _ := NewEngine(vaultA, cA, DefaultDesktopDownloadPolicy(), "win-a")
	engB, _ := NewEngine(vaultB, cB, DefaultDesktopDownloadPolicy(), "win-b")

	if _, err := engA.Sync(ctx); err != nil {
		t.Fatalf("A sync: %v", err)
	}
	repInitB, err := engB.Sync(ctx)
	if err != nil {
		t.Fatalf("B initial sync: %v", err)
	}
	if len(repInitB.TamperAlerts) != 0 {
		t.Fatalf("clean initial seal sync should produce 0 tamper alerts, got %+v", repInitB.TamperAlerts)
	}

	// Simulate malicious remote: modify plan-snapshot, delete seal, modify sealed experiment.
	rawM, err := cB.Get(ctx, ManifestRelPath)
	if err != nil {
		t.Fatal(err)
	}
	m, err := ParseManifest(rawM)
	if err != nil {
		t.Fatal(err)
	}
	m.VaultRevision++
	putRemoteEntry(t, ctx, cB, m, snapRel, []byte(`{"snapshot":"TAMPERED"}`), 99, "attacker")
	putRemoteEntry(t, ctx, cB, m, expRel, []byte("title: TAMPERED\n"), 99, "attacker")
	m.Entries[sealRel] = ManifestEntry{
		RelPath:  sealRel,
		Revision: 99,
		Deleted:  true,
		DeviceID: "attacker",
	}
	badM, _ := MarshalManifest(m)
	if err := cB.Put(ctx, ManifestRelPath, badM, "application/json"); err != nil {
		t.Fatal(err)
	}

	repB, err := engB.Sync(ctx)
	if err != nil {
		t.Fatalf("B sync with WORM alerts should report alerts without crashing: %v", err)
	}

	alertByPath := map[string]string{}
	for _, a := range repB.TamperAlerts {
		alertByPath[a.RelPath] = a.Kind
	}
	if alertByPath[snapRel] != "worm_modify" {
		t.Fatalf("expected worm_modify on %s, got alerts=%+v", snapRel, repB.TamperAlerts)
	}
	if alertByPath[expRel] != "worm_modify" {
		t.Fatalf("expected worm_modify on %s, got alerts=%+v", expRel, repB.TamperAlerts)
	}
	if alertByPath[sealRel] != "worm_delete" {
		t.Fatalf("expected worm_delete on %s, got alerts=%+v", sealRel, repB.TamperAlerts)
	}

	// Verify ALL local immutable/sealed files remain completely intact.
	if got, _ := readTestFile(t, vaultB, snapRel); string(got) != string(snapBytes) {
		t.Fatalf("local snapshot was modified! got %q", string(got))
	}
	if got, _ := readTestFile(t, vaultB, expRel); string(got) != string(expBytes) {
		t.Fatalf("local sealed experiment was modified! got %q", string(got))
	}
	if got, _ := readTestFile(t, vaultB, sealRel); string(got) != string(sealBytes) {
		t.Fatalf("local seal record was deleted/modified! got %q", string(got))
	}
}

func TestPostDownloadSealVerificationFlagsTamperedExperiment(t *testing.T) {
	ctx := context.Background()
	srv := newMockWebDAVServer()
	ts := httptest.NewServer(srv)
	defer ts.Close()

	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	expRel := "proj/tampered_sealed.asterml"
	sealRel := ".asterlab/seals/t1.seal.json"
	pubRel := ".asterlab/keys/default.pub.json"

	originalExp := []byte("title: Genuine Experiment\n")
	tamperedExp := []byte("title: TAMPERED AFTER SEAL\n")
	sealBytes := makeSignedTestSeal(t, "default", priv, expRel, originalExp, nil)
	pubBytes, _ := json.Marshal(storedPubKeyView{KeyID: "default", PublicKeyHex: hex.EncodeToString(pub)})

	client, _ := NewWebDAVClient(WebDAVConfig{BaseURL: ts.URL})
	m := NewSyncManifest("remote-lab")
	m.VaultRevision = 1
	putRemoteEntry(t, ctx, client, m, pubRel, pubBytes, 1, "remote-lab")
	putRemoteEntry(t, ctx, client, m, sealRel, sealBytes, 1, "remote-lab")
	putRemoteEntry(t, ctx, client, m, expRel, tamperedExp, 1, "remote-lab")
	rawM, _ := MarshalManifest(m)
	if err := client.Put(ctx, ManifestRelPath, rawM, "application/json"); err != nil {
		t.Fatal(err)
	}

	vaultB := t.TempDir()
	engB, _ := NewEngine(vaultB, client, DefaultDesktopDownloadPolicy(), "win-b")
	repB, err := engB.Sync(ctx)
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}

	found := false
	for _, a := range repB.TamperAlerts {
		if a.Kind == "seal_invalid" && a.RelPath == sealRel {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected seal_invalid TamperAlert for %s, got %+v", sealRel, repB.TamperAlerts)
	}
}

func TestShardedAuditLogSyncAndTamperTruncationDetection(t *testing.T) {
	ctx := context.Background()
	srv := newMockWebDAVServer()
	ts := httptest.NewServer(srv)
	defer ts.Close()

	vaultA := t.TempDir()
	vaultB := t.TempDir()
	shardA := ".asterlab/audit_log.dev-a.jsonl"
	shardB := ".asterlab/audit_log.dev-b.jsonl"

	chainA := buildTestAuditChain(t, []struct {
		actor  string
		action string
		target string
	}{
		{"alice", "created", "exp1.asterml"},
		{"alice", "edited", "exp1.asterml"},
	})
	chainB := buildTestAuditChain(t, []struct {
		actor  string
		action string
		target string
	}{
		{"bob", "created", "exp2.asterml"},
	})

	writeTestFile(t, vaultA, shardA, chainA)
	writeTestFile(t, vaultB, shardB, chainB)

	cA, _ := NewWebDAVClient(WebDAVConfig{BaseURL: ts.URL})
	cB, _ := NewWebDAVClient(WebDAVConfig{BaseURL: ts.URL})
	engA, _ := NewEngine(vaultA, cA, DefaultDesktopDownloadPolicy(), "dev-a")
	engB, _ := NewEngine(vaultB, cB, DefaultDesktopDownloadPolicy(), "dev-b")

	// Both devices append to their own shards and sync cleanly with ZERO conflicts.
	if _, err := engA.Sync(ctx); err != nil {
		t.Fatalf("A sync: %v", err)
	}
	repB, err := engB.Sync(ctx)
	if err != nil {
		t.Fatalf("B sync: %v", err)
	}
	if len(repB.Conflicts) != 0 || len(repB.TamperAlerts) != 0 {
		t.Fatalf("expected zero conflicts/alerts on sharded audit logs, got conflicts=%+v alerts=%+v", repB.Conflicts, repB.TamperAlerts)
	}
	if _, err := readTestFile(t, vaultB, shardA); err != nil {
		t.Fatalf("B must receive dev-a shard: %v", err)
	}

	// 1. Remote truncates shardA (2 entries -> 1 entry) -> B must refuse overwrite and alert audit_chain_broken.
	truncated := buildTestAuditChain(t, []struct {
		actor  string
		action string
		target string
	}{
		{"alice", "created", "exp1.asterml"},
	})
	rawM, _ := cB.Get(ctx, ManifestRelPath)
	m, _ := ParseManifest(rawM)
	m.VaultRevision++
	putRemoteEntry(t, ctx, cB, m, shardA, truncated, 10, "attacker")
	mBytes, _ := MarshalManifest(m)
	if err := cB.Put(ctx, ManifestRelPath, mBytes, "application/json"); err != nil {
		t.Fatal(err)
	}

	repTrunc, err := engB.Sync(ctx)
	if err != nil {
		t.Fatalf("B sync on truncated audit log should report alert: %v", err)
	}
	if len(repTrunc.TamperAlerts) != 1 || repTrunc.TamperAlerts[0].Kind != "audit_chain_broken" {
		t.Fatalf("expected audit_chain_broken alert for truncation, got %+v", repTrunc.TamperAlerts)
	}
	if got, _ := readTestFile(t, vaultB, shardA); string(got) != string(chainA) {
		t.Fatalf("local shardA must NOT be overwritten by truncated remote copy")
	}

	// 2. Remote sends corrupt/broken hash chain -> B must refuse overwrite and alert audit_chain_broken.
	corrupt := strings.Replace(string(chainA), "alice", "mallory", 1)
	m.VaultRevision++
	putRemoteEntry(t, ctx, cB, m, shardA, []byte(corrupt), 11, "attacker")
	mBytes2, _ := MarshalManifest(m)
	if err := cB.Put(ctx, ManifestRelPath, mBytes2, "application/json"); err != nil {
		t.Fatal(err)
	}

	repBad, err := engB.Sync(ctx)
	if err != nil {
		t.Fatalf("B sync on broken audit log should report alert: %v", err)
	}
	if len(repBad.TamperAlerts) != 1 || repBad.TamperAlerts[0].Kind != "audit_chain_broken" {
		t.Fatalf("expected audit_chain_broken alert for broken hash chain, got %+v", repBad.TamperAlerts)
	}
	if got, _ := readTestFile(t, vaultB, shardA); string(got) != string(chainA) {
		t.Fatalf("local shardA must NOT be overwritten by tampered remote copy")
	}
}
