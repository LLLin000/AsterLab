package vault

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type fakeArgon2idDeriver struct{}

func (fakeArgon2idDeriver) Name() string { return KDFArgon2id }
func (fakeArgon2idDeriver) DefaultParams() map[string]int {
	return map[string]int{"time": 1, "memoryKiB": 65536, "threads": 4}
}
func (fakeArgon2idDeriver) DeriveKey(passphrase, salt []byte, _ map[string]int) ([]byte, error) {
	sum := sha256.Sum256(append(append([]byte("argon2id:"), passphrase...), salt...))
	return sum[:], nil
}

func TestXC012_EncryptedKeyEnvelopeKeychainAndSyncExclusion(t *testing.T) {
	root := t.TempDir()
	v, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}

	// Sync exclusion invariants.
	if !IsSecretKeyFile(".asterlab/keys/author.key.json") || !IsSecretKeyFile(".asterlab/keys/author.key.enc.json") {
		t.Fatalf("private key files must be excluded from sync")
	}
	if IsSecretKeyFile(".asterlab/keys/author.pub.json") {
		t.Fatalf("public key files must stay syncable")
	}

	// 1. Envelope fallback (headless, no OS keychain): zero plaintext private key bytes on disk.
	pass := []byte("lab-secret-pass-2026")
	fastDeriver := PBKDF2SHA256Deriver{Iterations: 5000}
	info, backend, err := v.EnsureEncryptedSigningKey("env-key", KeyStoreOptions{
		Keychain:   UnavailableKeychain{},
		Deriver:    fastDeriver,
		Passphrase: pass,
		DeviceID:   "dev-enc",
	})
	if err != nil {
		t.Fatalf("EnsureEncryptedSigningKey failed: %v", err)
	}
	if backend != "envelope" {
		t.Fatalf("expected envelope backend, got %q", backend)
	}
	encPath := v.encryptedKeyPath("env-key")
	st, err := os.Stat(encPath)
	if err != nil {
		t.Fatalf("stat encrypted envelope: %v", err)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 on envelope, got %o", st.Mode().Perm())
	}
	// Wrong passphrase fails cleanly.
	if _, _, err := v.LoadEncryptedSigningKey("env-key", KeyStoreOptions{
		Deriver:    fastDeriver,
		Passphrase: []byte("wrong-pass"),
	}); !errors.Is(err, ErrInvalidPassphrase) {
		t.Fatalf("expected ErrInvalidPassphrase, got %v", err)
	}
	// Correct passphrase unlocks private key matching public key, and raw disk JSON never contains it.
	priv, loadedInfo, err := v.LoadEncryptedSigningKey("env-key", KeyStoreOptions{
		Deriver:    fastDeriver,
		Passphrase: pass,
	})
	if err != nil || loadedInfo.PublicKeyHex != info.PublicKeyHex {
		t.Fatalf("LoadEncryptedSigningKey failed: info=%+v err=%v", loadedInfo, err)
	}
	rawEnc, err := os.ReadFile(encPath)
	if err != nil {
		t.Fatal(err)
	}
	rawEncStr := string(rawEnc)
	if strings.Contains(rawEncStr, "privateKeyHex") || strings.Contains(rawEncStr, string(priv[:8])) {
		t.Fatalf("plaintext key leak detected in encrypted envelope!")
	}
	var env EncryptedKeyEnvelope
	if err := json.Unmarshal(rawEnc, &env); err != nil || !env.SyncExcluded || env.Cipher != "aes-256-gcm" {
		t.Fatalf("unexpected envelope metadata: %+v err=%v", env, err)
	}

	// 2. Pluggable Argon2id KeyDeriver seam works cleanly with identical envelope format.
	_, argBackend, err := v.EnsureEncryptedSigningKey("argon-key", KeyStoreOptions{
		Deriver:    fakeArgon2idDeriver{},
		Passphrase: pass,
		DeviceID:   "dev-enc",
	})
	if err != nil || argBackend != "envelope" {
		t.Fatalf("argon2id seam failed: backend=%q err=%v", argBackend, err)
	}
	if _, _, err := v.LoadEncryptedSigningKey("argon-key", KeyStoreOptions{
		Deriver:    fakeArgon2idDeriver{},
		Passphrase: pass,
	}); err != nil {
		t.Fatalf("unlock argon2id envelope failed: %v", err)
	}

	// 3. OS keychain seam stores zero private key file on disk.
	kc := NewInMemoryKeychain()
	kcInfo, kcBackend, err := v.EnsureEncryptedSigningKey("kc-key", KeyStoreOptions{
		Keychain: kc,
		DeviceID: "dev-kc",
	})
	if err != nil || kcBackend != "keychain" {
		t.Fatalf("keychain backend failed: backend=%q err=%v", kcBackend, err)
	}
	if _, err := os.Stat(v.encryptedKeyPath("kc-key")); !os.IsNotExist(err) {
		t.Fatalf("expected no private key file on disk when stored in OS keychain")
	}
	if _, err := os.Stat(filepath.Join(v.keysDir(), "kc-key.key.json")); !os.IsNotExist(err) {
		t.Fatalf("expected no plaintext key file on disk when stored in OS keychain")
	}
	if _, li, err := v.LoadEncryptedSigningKey("kc-key", KeyStoreOptions{Keychain: kc}); err != nil || li.PublicKeyHex != kcInfo.PublicKeyHex {
		t.Fatalf("load from keychain failed: info=%+v err=%v", li, err)
	}
}

func TestXC012_V2MultiSignChainAndV1BackwardCompat(t *testing.T) {
	root := t.TempDir()
	v, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}

	expV2 := "exp_multisign.md"
	if err := os.WriteFile(v.AbsPath(expV2), []byte("# Multi-sign Assay\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	rec, err := v.SealExperimentV2(expV2, SealOptions{
		KeyID:    "author-key",
		SealedBy: "alice",
		Meaning:  "review",
		DeviceID: "dev-a",
	})
	if err != nil {
		t.Fatalf("SealExperimentV2 failed: %v", err)
	}
	if len(rec.Signatures) != 1 || rec.Signatures[0].Seq != 1 || rec.Signatures[0].Signer != "alice" {
		t.Fatalf("expected author seq=1 entry in v2 signatures[], got %+v", rec.Signatures)
	}
	origPayload := rec.Payload
	origSig := rec.SignatureHex

	// PI co-signs without mutating original payload or author signature.
	rec2, err := v.CoSignExperiment(expV2, CoSignOptions{
		KeyID:    "pi-key",
		Signer:   "prof-chen",
		Meaning:  "approval",
		Note:     "核准放行",
		DeviceID: "dev-pi",
	})
	if err != nil {
		t.Fatalf("CoSignExperiment failed: %v", err)
	}
	if rec2.Payload.ExperimentSHA256 != origPayload.ExperimentSHA256 || rec2.SignatureHex != origSig {
		t.Fatalf("co-sign must not alter original payload or author signature")
	}
	if len(rec2.Signatures) != 2 || rec2.Signatures[1].Seq != 2 || rec2.Signatures[1].PrevSignatureHex != rec2.Signatures[0].SignatureHex {
		t.Fatalf("unexpected co-sign chain: %+v", rec2.Signatures)
	}
	if res, err := v.VerifyExperimentSeal(expV2); err != nil || !res.Valid {
		t.Fatalf("VerifyExperimentSeal failed on valid multi-sign chain: res=%+v err=%v", res, err)
	}

	// Tampering co-signature note must fail verification.
	tampered := *rec2
	tampered.Signatures = append([]SealSignatureEntry(nil), rec2.Signatures...)
	tampered.Signatures[1].Note = "篡改备注"
	if bad, err := v.VerifyExperimentSealRecord(&tampered); err == nil || bad.Valid {
		t.Fatalf("expected tampered co-signature rejected, got %+v", bad)
	}

	// Breaking prevSignatureHex chain link must fail verification.
	broken := *rec2
	broken.Signatures = append([]SealSignatureEntry(nil), rec2.Signatures...)
	broken.Signatures[1].PrevSignatureHex = strings.Repeat("a", 64)
	if bad, err := v.VerifyExperimentSealRecord(&broken); err == nil || bad.Valid {
		t.Fatalf("expected broken co-sign chain rejected, got %+v", bad)
	}

	// Fail-closed rollback if audit shard fails during co-sign.
	badDev := "ro-cosign-dev"
	if err := os.MkdirAll(v.deviceAuditLogPath(badDev), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := v.CoSignExperiment(expV2, CoSignOptions{
		KeyID: "pi-key", Signer: "prof-chen", Meaning: "final_lock", DeviceID: badDev,
	}); err == nil {
		t.Fatalf("expected CoSignExperiment to fail closed when audit append fails")
	}
	afterFail, err := v.VerifyExperimentSeal(expV2)
	if err != nil || !afterFail.Valid || len(afterFail.Record.Signatures) != 2 {
		t.Fatalf("expected seal rolled back to 2 valid signatures after audit failure, got %+v err=%v", afterFail, err)
	}

	// Legacy v1 seal (no signatures[]) remains 100% verifiable and can accept co-sign append.
	expV1 := "exp_legacy_v1.md"
	if err := os.WriteFile(v.AbsPath(expV1), []byte("# Legacy V1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	v1Rec, err := v.SealExperiment(expV1, SealOptions{KeyID: "author-key", SealedBy: "alice", Meaning: "approval", DeviceID: "dev-v1"})
	if err != nil || len(v1Rec.Signatures) != 0 {
		t.Fatalf("expected v1 seal without signatures[], got %+v err=%v", v1Rec, err)
	}
	if res1, err := v.VerifyExperimentSeal(expV1); err != nil || !res1.Valid {
		t.Fatalf("v1 seal verification failed: %+v err=%v", res1, err)
	}
	v1Co, err := v.CoSignExperiment(expV1, CoSignOptions{KeyID: "pi-key", Signer: "prof-chen", Meaning: "final_lock", DeviceID: "dev-v1"})
	if err != nil || len(v1Co.Signatures) != 1 || v1Co.Payload.SchemaVersion != SealSchemaVersion {
		t.Fatalf("co-sign on v1 failed or altered schemaVersion: %+v err=%v", v1Co, err)
	}
	if res1b, err := v.VerifyExperimentSeal(expV1); err != nil || !res1b.Valid {
		t.Fatalf("co-signed v1 verification failed: %+v err=%v", res1b, err)
	}
}
