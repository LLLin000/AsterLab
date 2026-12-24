package vault

import (
	"bufio"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
)

const (
	KeysDirName         = "keys"
	SealsDirName        = "seals"
	AuditLogFileName    = "audit_log.jsonl"
	DefaultSigningKeyID = "default"
	SealSchemaVersion   = 1
)

// SigningKeyInfo describes an Ed25519 signing keypair managed under `.asterlab/keys/`.
type SigningKeyInfo struct {
	KeyID        string `json:"keyId"`
	PublicKeyHex string `json:"publicKeyHex"`
	CreatedAt    string `json:"createdAt"`
}

// SealedAssetDigest records the SHA-256 digest of a referenced asset at seal time.
type SealedAssetDigest struct {
	Path      string `json:"path"`
	SHA256    string `json:"sha256"`
	SizeBytes int64  `json:"sizeBytes"`
}

// ExperimentSealPayload is the canonical signed payload for 21 CFR Part 11 sealing.
type ExperimentSealPayload struct {
	SchemaVersion     int                 `json:"schemaVersion"`
	ExperimentRelPath string              `json:"experimentRelPath"`
	ExperimentSHA256  string              `json:"experimentSha256"`
	Assets            []SealedAssetDigest `json:"assets,omitempty"`
	KeyID             string              `json:"keyId"`
	PublicKeyHex      string              `json:"publicKeyHex"`
	SealedBy          string              `json:"sealedBy"`
	SealedAt          string              `json:"sealedAt"`
	Meaning           string              `json:"meaning,omitempty"` // e.g. approval | review | final_lock
}

// ExperimentSealRecord persists the signed payload and Ed25519 signature.
type ExperimentSealRecord struct {
	Payload      ExperimentSealPayload `json:"payload"`
	SignatureHex string                `json:"signatureHex"`
}

// SealOptions configures SealExperiment.
type SealOptions struct {
	KeyID         string
	SealedBy      string
	Meaning       string
	DeviceID      string
	AssetRelPaths []string
}

// SealVerificationResult summarizes cryptographic verification of a sealed experiment.
type SealVerificationResult struct {
	Valid           bool                  `json:"valid"`
	Reason          string                `json:"reason,omitempty"`
	Record          *ExperimentSealRecord `json:"record,omitempty"`
	MismatchedFiles []string              `json:"mismatchedFiles,omitempty"`
}

// AuditEvent is one entry in the append-only hash-chained `.asterlab/audit_log.jsonl`.
type AuditEvent struct {
	Seq       int64          `json:"seq"`
	Timestamp string         `json:"timestamp"`
	Actor     string         `json:"actor"`
	Action    string         `json:"action"`
	Target    string         `json:"target"`
	Details   map[string]any `json:"details,omitempty"`
	PrevHash  string         `json:"prevHash"`
	EntryHash string         `json:"entryHash"`
}

// AuditChainReport summarizes verification of `.asterlab/audit_log.jsonl`.
type AuditChainReport struct {
	Valid     bool   `json:"valid"`
	Count     int    `json:"count"`
	BrokenSeq int64  `json:"brokenSeq,omitempty"`
	Reason    string `json:"reason,omitempty"`
	HeadHash  string `json:"headHash,omitempty"`
}

var (
	sealAssetRefRe = regexp.MustCompile(`(?:\./)?(assets/[A-Za-z0-9_.\-/]+)`)
	auditLogMu     sync.Mutex
)

func (v *Vault) keysDir() string {
	return v.systemPath(KeysDirName)
}

func (v *Vault) sealsDir() string {
	return v.systemPath(SealsDirName)
}

func (v *Vault) auditLogPath() string {
	return v.systemPath(AuditLogFileName)
}

func sanitizeKeyID(keyID string) (string, error) {
	id := strings.TrimSpace(keyID)
	if id == "" {
		id = DefaultSigningKeyID
	}
	for _, r := range id {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_') {
			return "", fmt.Errorf("vault: invalid key id %q", keyID)
		}
	}
	return id, nil
}

type storedKeyPair struct {
	KeyID         string `json:"keyId"`
	PublicKeyHex  string `json:"publicKeyHex"`
	PrivateKeyHex string `json:"privateKeyHex,omitempty"`
	CreatedAt     string `json:"createdAt"`
}

// EnsureSigningKey returns the Ed25519 keypair under `.asterlab/keys/<keyID>.*`,
// generating a fresh keypair if none exists yet.
func (v *Vault) EnsureSigningKey(keyID string) (SigningKeyInfo, error) {
	if v == nil || strings.TrimSpace(v.Root) == "" {
		return SigningKeyInfo{}, errors.New("vault: uninitialized vault")
	}
	id, err := sanitizeKeyID(keyID)
	if err != nil {
		return SigningKeyInfo{}, err
	}
	dir := v.keysDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return SigningKeyInfo{}, err
	}
	privPath := filepath.Join(dir, id+".key.json")
	pubPath := filepath.Join(dir, id+".pub.json")

	if raw, rErr := os.ReadFile(privPath); rErr == nil {
		var kp storedKeyPair
		if uErr := json.Unmarshal(raw, &kp); uErr != nil {
			return SigningKeyInfo{}, fmt.Errorf("vault: corrupt signing key %q: %w", id, uErr)
		}
		if _, err := decodeEd25519PrivHex(kp.PrivateKeyHex); err != nil {
			return SigningKeyInfo{}, err
		}
		return SigningKeyInfo{
			KeyID:        kp.KeyID,
			PublicKeyHex: kp.PublicKeyHex,
			CreatedAt:    kp.CreatedAt,
		}, nil
	}

	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return SigningKeyInfo{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	pubHex := hex.EncodeToString(pub)
	privHex := hex.EncodeToString(priv)

	pubMeta := storedKeyPair{
		KeyID:        id,
		PublicKeyHex: pubHex,
		CreatedAt:    now,
	}
	privMeta := storedKeyPair{
		KeyID:         id,
		PublicKeyHex:  pubHex,
		PrivateKeyHex: privHex,
		CreatedAt:     now,
	}
	pubBytes, _ := json.MarshalIndent(pubMeta, "", "  ")
	privBytes, _ := json.MarshalIndent(privMeta, "", "  ")

	if err := asterdoc.WriteFileAtomic(pubPath, pubBytes); err != nil {
		return SigningKeyInfo{}, err
	}
	if err := os.WriteFile(privPath, privBytes, 0o600); err != nil {
		return SigningKeyInfo{}, err
	}
	_, _ = v.AppendAuditEvent("system", "signing_key_created", id, map[string]any{
		"publicKeyHex": pubHex,
	})
	return SigningKeyInfo{
		KeyID:        id,
		PublicKeyHex: pubHex,
		CreatedAt:    now,
	}, nil
}

// LoadPublicKey loads the Ed25519 public key for keyID from `.asterlab/keys/`.
func (v *Vault) LoadPublicKey(keyID string) (ed25519.PublicKey, error) {
	if v == nil || strings.TrimSpace(v.Root) == "" {
		return nil, errors.New("vault: uninitialized vault")
	}
	id, err := sanitizeKeyID(keyID)
	if err != nil {
		return nil, err
	}
	pubPath := filepath.Join(v.keysDir(), id+".pub.json")
	raw, err := os.ReadFile(pubPath)
	if err != nil {
		return nil, err
	}
	var kp storedKeyPair
	if err := json.Unmarshal(raw, &kp); err != nil {
		return nil, err
	}
	return decodeEd25519PubHex(kp.PublicKeyHex)
}

func (v *Vault) loadPrivateKey(keyID string) (ed25519.PrivateKey, SigningKeyInfo, error) {
	info, err := v.EnsureSigningKey(keyID)
	if err != nil {
		return nil, SigningKeyInfo{}, err
	}
	privPath := filepath.Join(v.keysDir(), info.KeyID+".key.json")
	raw, err := os.ReadFile(privPath)
	if err != nil {
		return nil, SigningKeyInfo{}, err
	}
	var kp storedKeyPair
	if err := json.Unmarshal(raw, &kp); err != nil {
		return nil, SigningKeyInfo{}, err
	}
	priv, err := decodeEd25519PrivHex(kp.PrivateKeyHex)
	if err != nil {
		return nil, SigningKeyInfo{}, err
	}
	return priv, info, nil
}

func decodeEd25519PubHex(h string) (ed25519.PublicKey, error) {
	b, err := hex.DecodeString(strings.TrimSpace(h))
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil, errors.New("vault: invalid ed25519 public key")
	}
	return ed25519.PublicKey(b), nil
}

func decodeEd25519PrivHex(h string) (ed25519.PrivateKey, error) {
	b, err := hex.DecodeString(strings.TrimSpace(h))
	if err != nil || len(b) != ed25519.PrivateKeySize {
		return nil, errors.New("vault: invalid ed25519 private key")
	}
	return ed25519.PrivateKey(b), nil
}

// canonicalAsterMLBytes normalizes line endings (\r\n -> \n) for deterministic cross-OS hashing.
func canonicalAsterMLBytes(raw []byte) []byte {
	s := strings.ReplaceAll(string(raw), "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return []byte(s)
}

func normalizeVaultRel(rel string) string {
	s := filepath.ToSlash(strings.TrimSpace(rel))
	s = strings.TrimPrefix(s, "./")
	s = strings.TrimPrefix(s, "/")
	return s
}

func sealFilePathForExp(sealsDir, expRel string) string {
	sum := sha256.Sum256([]byte(normalizeVaultRel(expRel)))
	return filepath.Join(sealsDir, hex.EncodeToString(sum[:16])+".seal.json")
}

// SealExperiment hashes the canonical `.asterml` document and all referenced assets,
// signs the payload with an Ed25519 key under `.asterlab/keys/`, writes the seal to
// `.asterlab/seals/`, and appends an immutable event to `.asterlab/audit_log.jsonl`.
func (v *Vault) SealExperiment(expRelPath string, opts SealOptions) (*ExperimentSealRecord, error) {
	if v == nil || strings.TrimSpace(v.Root) == "" {
		return nil, errors.New("vault: uninitialized vault")
	}
	normExp := normalizeVaultRel(expRelPath)
	if normExp == "" {
		return nil, errors.New("vault: experiment path is required")
	}
	sealedBy := strings.TrimSpace(opts.SealedBy)
	if sealedBy == "" {
		return nil, errors.New("vault: sealed_by actor is required for 21 CFR Part 11 seal")
	}

	expAbs := v.AbsPath(normExp)
	rawExp, err := os.ReadFile(expAbs)
	if err != nil {
		return nil, fmt.Errorf("vault: read experiment %s: %w", normExp, err)
	}
	canonExp := canonicalAsterMLBytes(rawExp)
	expSum := sha256.Sum256(canonExp)
	expSHA := hex.EncodeToString(expSum[:])

	// Collect referenced assets + explicit AssetRelPaths.
	assetSeen := map[string]bool{}
	var assetRels []string
	addAsset := func(p string) {
		n := normalizeVaultRel(p)
		if n == "" || assetSeen[n] {
			return
		}
		assetSeen[n] = true
		assetRels = append(assetRels, n)
	}
	for _, m := range sealAssetRefRe.FindAllStringSubmatch(string(canonExp), -1) {
		if len(m) >= 2 {
			addAsset(m[1])
		}
	}
	for _, p := range opts.AssetRelPaths {
		addAsset(p)
	}
	sort.Strings(assetRels)

	var assets []SealedAssetDigest
	for _, rel := range assetRels {
		aAbs := v.AbsPath(rel)
		rawAsset, rErr := os.ReadFile(aAbs)
		if rErr != nil {
			return nil, fmt.Errorf("vault: read referenced asset %s: %w", rel, rErr)
		}
		asum := sha256.Sum256(rawAsset)
		assets = append(assets, SealedAssetDigest{
			Path:      rel,
			SHA256:    hex.EncodeToString(asum[:]),
			SizeBytes: int64(len(rawAsset)),
		})
	}

	priv, keyInfo, err := v.loadPrivateKey(opts.KeyID)
	if err != nil {
		return nil, err
	}

	meaning := strings.TrimSpace(opts.Meaning)
	if meaning == "" {
		meaning = "approval"
	}

	payload := ExperimentSealPayload{
		SchemaVersion:     SealSchemaVersion,
		ExperimentRelPath: normExp,
		ExperimentSHA256:  expSHA,
		Assets:            assets,
		KeyID:             keyInfo.KeyID,
		PublicKeyHex:      keyInfo.PublicKeyHex,
		SealedBy:          sealedBy,
		SealedAt:          time.Now().UTC().Format(time.RFC3339),
		Meaning:           meaning,
	}
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	sig := ed25519.Sign(priv, payloadBytes)
	rec := &ExperimentSealRecord{
		Payload:      payload,
		SignatureHex: hex.EncodeToString(sig),
	}

	if err := os.MkdirAll(v.sealsDir(), 0o755); err != nil {
		return nil, err
	}
	recBytes, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return nil, err
	}
	sealPath := sealFilePathForExp(v.sealsDir(), normExp)
	if err := asterdoc.WriteFileAtomic(sealPath, recBytes); err != nil {
		return nil, err
	}

	deviceID := strings.TrimSpace(opts.DeviceID)
	if deviceID == "" {
		if host, hErr := os.Hostname(); hErr == nil && strings.TrimSpace(host) != "" {
			deviceID = strings.TrimSpace(host)
		}
	}
	if deviceID == "" {
		deviceID = "local"
	}
	_, _ = v.AppendDeviceAuditEvent(deviceID, sealedBy, "experiment_sealed", normExp, map[string]any{
		"experimentSha256": expSHA,
		"assetCount":       len(assets),
		"keyId":            keyInfo.KeyID,
		"meaning":          meaning,
	})
	return rec, nil
}

// VerifyExperimentSeal verifies the stored Ed25519 seal for expRelPath against the live
// `.asterml` file, referenced assets, and key stored under `.asterlab/keys/`.
func (v *Vault) VerifyExperimentSeal(expRelPath string) (*SealVerificationResult, error) {
	if v == nil || strings.TrimSpace(v.Root) == "" {
		return nil, errors.New("vault: uninitialized vault")
	}
	normExp := normalizeVaultRel(expRelPath)
	sealPath := sealFilePathForExp(v.sealsDir(), normExp)
	rawSeal, err := os.ReadFile(sealPath)
	if err != nil {
		return nil, fmt.Errorf("vault: load seal for %s: %w", normExp, err)
	}
	var rec ExperimentSealRecord
	if err := json.Unmarshal(rawSeal, &rec); err != nil {
		return &SealVerificationResult{Valid: false, Reason: "corrupt seal JSON"}, err
	}
	return v.VerifyExperimentSealRecord(&rec)
}

// VerifyExperimentSealRecord checks the cryptographic signature and file digests for rec.
func (v *Vault) VerifyExperimentSealRecord(rec *ExperimentSealRecord) (*SealVerificationResult, error) {
	if rec == nil {
		return &SealVerificationResult{Valid: false, Reason: "nil seal record"}, errors.New("vault: nil seal record")
	}
	res := &SealVerificationResult{Valid: false, Record: rec}

	// 1. Verify Ed25519 signature against stored public key (and local key store if present).
	pub, err := decodeEd25519PubHex(rec.Payload.PublicKeyHex)
	if err != nil {
		res.Reason = "invalid public key in seal"
		return res, err
	}
	if storedPub, lErr := v.LoadPublicKey(rec.Payload.KeyID); lErr == nil {
		if !bytes.Equal(storedPub, pub) {
			res.Reason = "seal public key does not match .asterlab/keys/" + rec.Payload.KeyID
			return res, errors.New(res.Reason)
		}
	}
	sigBytes, err := hex.DecodeString(strings.TrimSpace(rec.SignatureHex))
	if err != nil || len(sigBytes) != ed25519.SignatureSize {
		res.Reason = "invalid ed25519 signature encoding"
		return res, errors.New(res.Reason)
	}
	payloadBytes, err := json.Marshal(rec.Payload)
	if err != nil {
		res.Reason = "marshal payload failed"
		return res, err
	}
	if !ed25519.Verify(pub, payloadBytes, sigBytes) {
		res.Reason = "ed25519 signature verification failed (seal tampered)"
		return res, errors.New(res.Reason)
	}

	// 2. Verify canonical .asterml digest.
	rawExp, err := os.ReadFile(v.AbsPath(rec.Payload.ExperimentRelPath))
	if err != nil {
		res.Reason = "missing experiment file"
		res.MismatchedFiles = append(res.MismatchedFiles, rec.Payload.ExperimentRelPath)
		return res, err
	}
	expSum := sha256.Sum256(canonicalAsterMLBytes(rawExp))
	gotExpSHA := hex.EncodeToString(expSum[:])
	if !strings.EqualFold(gotExpSHA, rec.Payload.ExperimentSHA256) {
		res.Reason = "experiment content modified after sealing"
		res.MismatchedFiles = append(res.MismatchedFiles, rec.Payload.ExperimentRelPath)
	}

	// 3. Verify every sealed asset digest.
	for _, a := range rec.Payload.Assets {
		rawAsset, rErr := os.ReadFile(v.AbsPath(a.Path))
		if rErr != nil {
			res.MismatchedFiles = append(res.MismatchedFiles, a.Path)
			if res.Reason == "" {
				res.Reason = "sealed asset missing: " + a.Path
			}
			continue
		}
		asum := sha256.Sum256(rawAsset)
		if !strings.EqualFold(hex.EncodeToString(asum[:]), a.SHA256) {
			res.MismatchedFiles = append(res.MismatchedFiles, a.Path)
			if res.Reason == "" {
				res.Reason = "sealed asset modified: " + a.Path
			}
		}
	}

	if len(res.MismatchedFiles) > 0 {
		return res, errors.New(res.Reason)
	}
	res.Valid = true
	res.Reason = "verified"
	return res, nil
}

// --- Append-only hash-chained `.asterlab/audit_log.jsonl` ---

func computeAuditEntryHash(ev AuditEvent) (string, error) {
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

func sanitizeAuditDeviceID(deviceID string) string {
	raw := strings.TrimSpace(deviceID)
	var b strings.Builder
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "" {
		return "device"
	}
	return s
}

func (v *Vault) deviceAuditLogPath(deviceID string) string {
	return v.systemPath("audit_log." + sanitizeAuditDeviceID(deviceID) + ".jsonl")
}

// AppendAuditEvent appends a hash-chained event record to `.asterlab/audit_log.jsonl`.
func (v *Vault) AppendAuditEvent(actor, action, target string, details map[string]any) (AuditEvent, error) {
	if v == nil || strings.TrimSpace(v.Root) == "" {
		return AuditEvent{}, errors.New("vault: uninitialized vault")
	}
	auditLogMu.Lock()
	defer auditLogMu.Unlock()
	return v.appendAuditEventToPathUnlocked(v.auditLogPath(), actor, action, target, details)
}

// AppendDeviceAuditEvent appends a hash-chained event record to a per-device
// sharded ledger `.asterlab/audit_log.<sanitizedDeviceID>.jsonl` so multi-device
// sync never encounters hash-chain merge conflicts.
func (v *Vault) AppendDeviceAuditEvent(deviceID, actor, action, target string, details map[string]any) (AuditEvent, error) {
	if v == nil || strings.TrimSpace(v.Root) == "" {
		return AuditEvent{}, errors.New("vault: uninitialized vault")
	}
	auditLogMu.Lock()
	defer auditLogMu.Unlock()
	return v.appendAuditEventToPathUnlocked(v.deviceAuditLogPath(deviceID), actor, action, target, details)
}

func (v *Vault) appendAuditEventToPathUnlocked(logPath, actor, action, target string, details map[string]any) (AuditEvent, error) {
	if err := os.MkdirAll(v.systemPath(), 0o755); err != nil {
		return AuditEvent{}, err
	}

	prevHash := strings.Repeat("0", 64)
	var nextSeq int64 = 1
	existing, err := readAuditLogFileUnlocked(logPath)
	if err != nil {
		return AuditEvent{}, err
	}
	if len(existing) > 0 {
		last := existing[len(existing)-1]
		nextSeq = last.Seq + 1
		prevHash = last.EntryHash
	}

	ev := AuditEvent{
		Seq:       nextSeq,
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
		Actor:     strings.TrimSpace(actor),
		Action:    strings.TrimSpace(action),
		Target:    strings.TrimSpace(target),
		Details:   details,
		PrevHash:  prevHash,
	}
	entryHash, err := computeAuditEntryHash(ev)
	if err != nil {
		return AuditEvent{}, err
	}
	ev.EntryHash = entryHash

	line, err := json.Marshal(ev)
	if err != nil {
		return AuditEvent{}, err
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return AuditEvent{}, err
	}
	_, wErr := f.Write(append(line, '\n'))
	cErr := f.Close()
	if wErr != nil {
		return AuditEvent{}, wErr
	}
	if cErr != nil {
		return AuditEvent{}, cErr
	}
	return ev, nil
}

// ReadAuditLog returns all parsed entries from `.asterlab/audit_log.jsonl`.
func (v *Vault) ReadAuditLog() ([]AuditEvent, error) {
	if v == nil || strings.TrimSpace(v.Root) == "" {
		return nil, errors.New("vault: uninitialized vault")
	}
	auditLogMu.Lock()
	defer auditLogMu.Unlock()
	return v.readAuditLogUnlocked()
}

func (v *Vault) readAuditLogUnlocked() ([]AuditEvent, error) {
	return readAuditLogFileUnlocked(v.auditLogPath())
}

func readAuditLogFileUnlocked(logPath string) ([]AuditEvent, error) {
	raw, err := os.ReadFile(logPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []AuditEvent
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		ln := bytes.TrimSpace(sc.Bytes())
		if len(ln) == 0 {
			continue
		}
		var ev AuditEvent
		if err := json.Unmarshal(ln, &ev); err != nil {
			return out, fmt.Errorf("vault: corrupt audit log line %d: %w", lineNo, err)
		}
		out = append(out, ev)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func verifyAuditLogFileUnlocked(logPath string) (*AuditChainReport, error) {
	events, err := readAuditLogFileUnlocked(logPath)
	if err != nil {
		return &AuditChainReport{
			Valid:  false,
			Count:  len(events),
			Reason: err.Error(),
		}, err
	}
	expectedPrev := strings.Repeat("0", 64)
	for i, ev := range events {
		wantSeq := int64(i + 1)
		if ev.Seq != wantSeq {
			reason := fmt.Sprintf("audit sequence gap/mismatch at index %d: got seq %d want %d", i, ev.Seq, wantSeq)
			return &AuditChainReport{Valid: false, Count: len(events), BrokenSeq: ev.Seq, Reason: reason}, errors.New(reason)
		}
		if !strings.EqualFold(ev.PrevHash, expectedPrev) {
			reason := fmt.Sprintf("audit prevHash mismatch at seq %d", ev.Seq)
			return &AuditChainReport{Valid: false, Count: len(events), BrokenSeq: ev.Seq, Reason: reason}, errors.New(reason)
		}
		wantHash, hErr := computeAuditEntryHash(ev)
		if hErr != nil || !strings.EqualFold(ev.EntryHash, wantHash) {
			reason := fmt.Sprintf("audit entryHash mismatch at seq %d", ev.Seq)
			return &AuditChainReport{Valid: false, Count: len(events), BrokenSeq: ev.Seq, Reason: reason}, errors.New(reason)
		}
		expectedPrev = ev.EntryHash
	}
	head := ""
	if len(events) > 0 {
		head = events[len(events)-1].EntryHash
	}
	return &AuditChainReport{
		Valid:    true,
		Count:    len(events),
		HeadHash: head,
	}, nil
}

// VerifyAuditChain validates sequential numbering, prevHash linkage, and SHA-256 entry hashes
// across the entire `.asterlab/audit_log.jsonl` ledger.
func (v *Vault) VerifyAuditChain() (*AuditChainReport, error) {
	if v == nil || strings.TrimSpace(v.Root) == "" {
		return nil, errors.New("vault: uninitialized vault")
	}
	auditLogMu.Lock()
	defer auditLogMu.Unlock()
	return verifyAuditLogFileUnlocked(v.auditLogPath())
}

// VerifyAllAuditChains verifies the legacy `.asterlab/audit_log.jsonl` ledger
// plus every sharded per-device `.asterlab/audit_log.<device>.jsonl` file.
func (v *Vault) VerifyAllAuditChains() (AuditChainReport, map[string]AuditChainReport) {
	shards := map[string]AuditChainReport{}
	if v == nil || strings.TrimSpace(v.Root) == "" {
		return AuditChainReport{Valid: false, Reason: "vault: uninitialized vault"}, shards
	}
	auditLogMu.Lock()
	defer auditLogMu.Unlock()

	legacyRep, _ := verifyAuditLogFileUnlocked(v.auditLogPath())
	var legacy AuditChainReport
	if legacyRep != nil {
		legacy = *legacyRep
	}

	entries, err := os.ReadDir(v.systemPath())
	if err != nil {
		return legacy, shards
	}
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		lower := strings.ToLower(name)
		const prefix = "audit_log."
		const suffix = ".jsonl"
		if !strings.HasPrefix(lower, prefix) || !strings.HasSuffix(lower, suffix) {
			continue
		}
		if len(name) <= len(prefix)+len(suffix) {
			continue
		}
		deviceID := name[len(prefix) : len(name)-len(suffix)]
		if strings.TrimSpace(deviceID) == "" {
			continue
		}
		rep, _ := verifyAuditLogFileUnlocked(filepath.Join(v.systemPath(), name))
		if rep != nil {
			shards[deviceID] = *rep
		}
	}
	return legacy, shards
}
