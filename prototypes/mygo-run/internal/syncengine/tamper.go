package syncengine

import (
	"bufio"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var (
	// ErrManifestRollback is returned when a remote manifest has a lower
	// VaultRevision than the local device's last successfully synced revision.
	ErrManifestRollback = errors.New("syncengine: remote manifest revision rollback detected")

	// ErrManifestSignatureInvalid is returned when a remote manifest fails
	// Ed25519 signature verification or is unsigned when signing is required.
	ErrManifestSignatureInvalid = errors.New("syncengine: remote manifest signature invalid")
)

// TamperAlert records a detected integrity, rollback, signature, WORM, seal,
// or audit-chain security violation encountered during synchronization.
type TamperAlert struct {
	Kind       string `json:"kind"`
	RelPath    string `json:"relPath,omitempty"`
	Detail     string `json:"detail"`
	DetectedAt string `json:"detectedAt"`
}

func canonicalManifestPayload(m *SyncManifest) ([]byte, error) {
	if m == nil {
		return nil, errors.New("syncengine: nil manifest")
	}
	cp := *m
	if cp.SchemaVersion == 0 {
		cp.SchemaVersion = ManifestSchemaVersion
	}
	if cp.Entries == nil {
		cp.Entries = map[string]ManifestEntry{}
	}
	cp.SignatureHex = ""
	return json.Marshal(cp)
}

// SignManifest signs m in-place using an Ed25519 private key and populates
// SignerKeyID, SignerPubKeyHex, and SignatureHex.
func SignManifest(m *SyncManifest, keyID string, priv ed25519.PrivateKey) error {
	if m == nil {
		return errors.New("syncengine: nil manifest")
	}
	if len(priv) != ed25519.PrivateKeySize {
		return errors.New("syncengine: invalid ed25519 private key size")
	}
	pub, ok := priv.Public().(ed25519.PublicKey)
	if !ok || len(pub) != ed25519.PublicKeySize {
		return errors.New("syncengine: failed to derive ed25519 public key")
	}
	id := strings.TrimSpace(keyID)
	if id == "" {
		id = "default"
	}
	m.SignerKeyID = id
	m.SignerPubKeyHex = hex.EncodeToString(pub)
	m.SignatureHex = ""

	payload, err := canonicalManifestPayload(m)
	if err != nil {
		return err
	}
	sig := ed25519.Sign(priv, payload)
	m.SignatureHex = hex.EncodeToString(sig)
	return nil
}

// VerifyManifestSignature verifies m's Ed25519 signature. When trusted is
// non-empty, m.SignerKeyID MUST exist in trusted and (if present) match
// m.SignerPubKeyHex. When trusted is empty, the embedded SignerPubKeyHex is
// used only for self-consistency verification.
func VerifyManifestSignature(m *SyncManifest, trusted map[string]ed25519.PublicKey) error {
	if m == nil {
		return fmt.Errorf("%w: nil manifest", ErrManifestSignatureInvalid)
	}
	sigHex := strings.TrimSpace(m.SignatureHex)
	if sigHex == "" {
		return fmt.Errorf("%w: missing signature", ErrManifestSignatureInvalid)
	}
	sigBytes, err := hex.DecodeString(sigHex)
	if err != nil || len(sigBytes) != ed25519.SignatureSize {
		return fmt.Errorf("%w: malformed ed25519 signature", ErrManifestSignatureInvalid)
	}

	var pub ed25519.PublicKey
	if len(trusted) > 0 {
		keyID := strings.TrimSpace(m.SignerKeyID)
		tp, ok := trusted[keyID]
		if !ok || len(tp) != ed25519.PublicKeySize {
			return fmt.Errorf("%w: untrusted signer keyId %q", ErrManifestSignatureInvalid, keyID)
		}
		if strings.TrimSpace(m.SignerPubKeyHex) != "" {
			embedded, dErr := hex.DecodeString(strings.TrimSpace(m.SignerPubKeyHex))
			if dErr != nil || len(embedded) != ed25519.PublicKeySize || !bytes.Equal(tp, embedded) {
				return fmt.Errorf("%w: embedded pubkey does not match trusted keyId %q", ErrManifestSignatureInvalid, keyID)
			}
		}
		pub = tp
	} else {
		embedded, dErr := hex.DecodeString(strings.TrimSpace(m.SignerPubKeyHex))
		if dErr != nil || len(embedded) != ed25519.PublicKeySize {
			return fmt.Errorf("%w: missing or invalid signerPubKeyHex", ErrManifestSignatureInvalid)
		}
		pub = ed25519.PublicKey(embedded)
	}

	payload, err := canonicalManifestPayload(m)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrManifestSignatureInvalid, err)
	}
	if !ed25519.Verify(pub, payload, sigBytes) {
		return fmt.Errorf("%w: signature verification failed", ErrManifestSignatureInvalid)
	}
	return nil
}

// Mirror of internal/vault/seal.go schema to avoid circular imports.
type sealAssetDigestView struct {
	Path      string `json:"path"`
	SHA256    string `json:"sha256"`
	SizeBytes int64  `json:"sizeBytes"`
}

type sealPayloadView struct {
	SchemaVersion     int                   `json:"schemaVersion"`
	ExperimentRelPath string                `json:"experimentRelPath"`
	ExperimentSHA256  string                `json:"experimentSha256"`
	Assets            []sealAssetDigestView `json:"assets,omitempty"`
	KeyID             string                `json:"keyId"`
	PublicKeyHex      string                `json:"publicKeyHex"`
	SealedBy          string                `json:"sealedBy"`
	SealedAt          string                `json:"sealedAt"`
	Meaning           string                `json:"meaning,omitempty"`
}

type sealRecordView struct {
	Payload      sealPayloadView `json:"payload"`
	SignatureHex string          `json:"signatureHex"`
}

type storedPubKeyView struct {
	KeyID        string `json:"keyId"`
	PublicKeyHex string `json:"publicKeyHex"`
}

func canonicalAsterMLBytes(raw []byte) []byte {
	s := strings.ReplaceAll(string(raw), "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return []byte(s)
}

func isSafeSealKeyID(id string) bool {
	if id == "" {
		return false
	}
	for _, r := range id {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

// VerifySealBytesAgainstVault verifies a `.asterlab/seals/*.json` record's
// Ed25519 signature, local public key consistency (if present), canonical
// experiment SHA-256, and every referenced asset SHA-256 against vaultRoot.
func VerifySealBytesAgainstVault(vaultRoot string, rawSeal []byte) error {
	var rec sealRecordView
	if err := json.Unmarshal(rawSeal, &rec); err != nil {
		return fmt.Errorf("corrupt seal JSON: %w", err)
	}
	pubBytes, err := hex.DecodeString(strings.TrimSpace(rec.Payload.PublicKeyHex))
	if err != nil || len(pubBytes) != ed25519.PublicKeySize {
		return errors.New("invalid public key in seal")
	}
	pub := ed25519.PublicKey(pubBytes)

	keyID := strings.TrimSpace(rec.Payload.KeyID)
	if keyID != "" {
		if !isSafeSealKeyID(keyID) {
			return fmt.Errorf("invalid keyId %q in seal", keyID)
		}
		pubPath := filepath.Join(vaultRoot, filepath.FromSlash(KeysDirRel), keyID+".pub.json")
		if rawKey, rErr := os.ReadFile(pubPath); rErr == nil {
			var kp storedPubKeyView
			if uErr := json.Unmarshal(rawKey, &kp); uErr != nil {
				return fmt.Errorf("corrupt local public key %q: %w", keyID, uErr)
			}
			localPub, dErr := hex.DecodeString(strings.TrimSpace(kp.PublicKeyHex))
			if dErr != nil || !bytes.Equal(localPub, pub) {
				return fmt.Errorf("seal public key does not match .asterlab/keys/%s.pub.json", keyID)
			}
		}
	}

	sigBytes, err := hex.DecodeString(strings.TrimSpace(rec.SignatureHex))
	if err != nil || len(sigBytes) != ed25519.SignatureSize {
		return errors.New("invalid ed25519 signature encoding in seal")
	}
	payloadBytes, err := json.Marshal(rec.Payload)
	if err != nil {
		return fmt.Errorf("marshal seal payload: %w", err)
	}
	if !ed25519.Verify(pub, payloadBytes, sigBytes) {
		return errors.New("ed25519 signature verification failed (seal tampered)")
	}

	expRel, err := NormalizeVaultPath(rec.Payload.ExperimentRelPath)
	if err != nil {
		return fmt.Errorf("invalid experiment path in seal: %w", err)
	}
	rawExp, err := os.ReadFile(filepath.Join(vaultRoot, filepath.FromSlash(expRel)))
	if err != nil {
		return fmt.Errorf("missing sealed experiment %s: %w", expRel, err)
	}
	expSum := sha256.Sum256(canonicalAsterMLBytes(rawExp))
	if !strings.EqualFold(hex.EncodeToString(expSum[:]), rec.Payload.ExperimentSHA256) {
		return fmt.Errorf("sealed experiment %s SHA-256 mismatch", expRel)
	}

	for _, a := range rec.Payload.Assets {
		aRel, nErr := NormalizeVaultPath(a.Path)
		if nErr != nil {
			return fmt.Errorf("invalid sealed asset path %q: %w", a.Path, nErr)
		}
		rawAsset, rErr := os.ReadFile(filepath.Join(vaultRoot, filepath.FromSlash(aRel)))
		if rErr != nil {
			return fmt.Errorf("missing sealed asset %s: %w", aRel, rErr)
		}
		aSum := sha256.Sum256(rawAsset)
		if !strings.EqualFold(hex.EncodeToString(aSum[:]), a.SHA256) {
			return fmt.Errorf("sealed asset %s SHA-256 mismatch", aRel)
		}
	}
	return nil
}

type auditEventView struct {
	Seq       int64          `json:"seq"`
	Timestamp string         `json:"timestamp"`
	Actor     string         `json:"actor"`
	Action    string         `json:"action"`
	Target    string         `json:"target"`
	Details   map[string]any `json:"details,omitempty"`
	PrevHash  string         `json:"prevHash"`
	EntryHash string         `json:"entryHash"`
}

func computeAuditEventHash(ev auditEventView) (string, error) {
	type hashInput struct {
		Seq       int64          `json:"seq"`
		Timestamp string         `json:"timestamp"`
		Actor     string         `json:"actor"`
		Action    string         `json:"action"`
		Target    string         `json:"target"`
		Details   map[string]any `json:"details,omitempty"`
		PrevHash  string         `json:"prevHash"`
	}
	raw, err := json.Marshal(hashInput{
		Seq:       ev.Seq,
		Timestamp: ev.Timestamp,
		Actor:     ev.Actor,
		Action:    ev.Action,
		Target:    ev.Target,
		Details:   ev.Details,
		PrevHash:  ev.PrevHash,
	})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func parseAndVerifyAuditEvents(raw []byte) ([]auditEventView, error) {
	var events []auditEventView
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		ln := bytes.TrimSpace(sc.Bytes())
		if len(ln) == 0 {
			continue
		}
		var ev auditEventView
		if err := json.Unmarshal(ln, &ev); err != nil {
			return nil, fmt.Errorf("corrupt audit log line %d: %w", lineNo, err)
		}
		events = append(events, ev)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	expectedPrev := strings.Repeat("0", 64)
	for i, ev := range events {
		wantSeq := int64(i + 1)
		if ev.Seq != wantSeq {
			return nil, fmt.Errorf("audit sequence mismatch at index %d: got seq %d want %d", i, ev.Seq, wantSeq)
		}
		if !strings.EqualFold(ev.PrevHash, expectedPrev) {
			return nil, fmt.Errorf("audit prevHash mismatch at seq %d", ev.Seq)
		}
		wantHash, hErr := computeAuditEventHash(ev)
		if hErr != nil || !strings.EqualFold(ev.EntryHash, wantHash) {
			return nil, fmt.Errorf("audit entryHash mismatch at seq %d", ev.Seq)
		}
		expectedPrev = ev.EntryHash
	}
	return events, nil
}

// VerifyAuditChainBytes verifies sequential numbering, prevHash linkage, and
// SHA-256 entryHash integrity across an entire JSONL audit log payload.
func VerifyAuditChainBytes(raw []byte) error {
	_, err := parseAndVerifyAuditEvents(raw)
	return err
}

func verifyAuditLogUpdate(localRaw, remoteRaw []byte) error {
	remoteEvents, err := parseAndVerifyAuditEvents(remoteRaw)
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(localRaw)) == 0 {
		return nil
	}
	localEvents, localErr := parseAndVerifyAuditEvents(localRaw)
	if localErr != nil {
		// If local file is somehow corrupt, fall back to requiring remote not to shrink line count.
		localCount := countNonEmptyLines(localRaw)
		if len(remoteEvents) < localCount {
			return fmt.Errorf("audit log truncated: remote has %d entries, local has %d", len(remoteEvents), localCount)
		}
		return nil
	}
	if len(remoteEvents) < len(localEvents) {
		return fmt.Errorf("audit log truncated: remote has %d entries, local has %d", len(remoteEvents), len(localEvents))
	}
	for i := range localEvents {
		if !strings.EqualFold(localEvents[i].EntryHash, remoteEvents[i].EntryHash) {
			return fmt.Errorf("audit log history rewritten at seq %d", localEvents[i].Seq)
		}
	}
	return nil
}

func countNonEmptyLines(raw []byte) int {
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	n := 0
	for sc.Scan() {
		if len(bytes.TrimSpace(sc.Bytes())) > 0 {
			n++
		}
	}
	return n
}

// collectLocalSealedPaths scans `<vaultRoot>/.asterlab/seals/*.json` and returns:
//   - protected: lowercase normalized relPath -> seal relPath (for experiments and sealed assets)
//   - byTarget:  lowercase normalized relPath -> list of seal relPaths referencing it
func collectLocalSealedPaths(vaultRoot string) (map[string]string, map[string][]string) {
	protected := map[string]string{}
	byTarget := map[string][]string{}
	sealsAbs := filepath.Join(vaultRoot, filepath.FromSlash(SealsDirRel))
	entries, err := os.ReadDir(sealsAbs)
	if err != nil {
		return protected, byTarget
	}
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(strings.ToLower(ent.Name()), ".json") {
			continue
		}
		sealRel := SealsDirRel + "/" + ent.Name()
		raw, rErr := os.ReadFile(filepath.Join(sealsAbs, ent.Name()))
		if rErr != nil {
			continue
		}
		var rec sealRecordView
		if uErr := json.Unmarshal(raw, &rec); uErr != nil {
			continue
		}
		addTarget := func(rawPath string) {
			normP, nErr := NormalizeVaultPath(rawPath)
			if nErr != nil {
				return
			}
			key := strings.ToLower(normP)
			if _, exists := protected[key]; !exists {
				protected[key] = sealRel
			}
			byTarget[key] = append(byTarget[key], sealRel)
		}
		if rec.Payload.ExperimentRelPath != "" {
			addTarget(rec.Payload.ExperimentRelPath)
		}
		for _, a := range rec.Payload.Assets {
			if a.Path != "" {
				addTarget(a.Path)
			}
		}
	}
	return protected, byTarget
}
