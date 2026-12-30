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
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"asterlab-mygo-prototype/internal/asterdoc"
)

const (
	KeysDirName             = "keys"
	SealsDirName            = "seals"
	AuditLogFileName        = "audit_log.jsonl"
	DefaultSigningKeyID     = "default"
	SealSchemaVersion       = 1
	SealSchemaVersionV2     = 2
	CanonicalizationRFC8785 = "rfc8785"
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
	Canonicalization  string              `json:"canonicalization,omitempty"` // "" (v1 json.Marshal) | "rfc8785" (v2 JCS)
	ExperimentRelPath string              `json:"experimentRelPath"`
	ExperimentSHA256  string              `json:"experimentSha256"`
	Assets            []SealedAssetDigest `json:"assets,omitempty"`
	KeyID             string              `json:"keyId"`
	PublicKeyHex      string              `json:"publicKeyHex"`
	SealedBy          string              `json:"sealedBy"`
	SealedAt          string              `json:"sealedAt"`
	Meaning           string              `json:"meaning,omitempty"` // e.g. approval | review | final_lock
}

// SealSignatureEntry represents one immutable signature inside a v2 append-only
// multi-sign chain (e.g. author "review" -> PI "approval" -> "final_lock").
type SealSignatureEntry struct {
	Seq              int    `json:"seq"`
	KeyID            string `json:"keyId"`
	PublicKeyHex     string `json:"publicKeyHex"`
	Signer           string `json:"signer"`
	Meaning          string `json:"meaning"` // review | approval | final_lock
	SignedAt         string `json:"signedAt"`
	Note             string `json:"note,omitempty"`
	PrevSignatureHex string `json:"prevSignatureHex,omitempty"`
	SignatureHex     string `json:"signatureHex"`
}

// ExperimentSealRecord persists the signed payload, initial Ed25519 signature,
// and optional v2 append-only co-signature chain (`signatures[]`).
type ExperimentSealRecord struct {
	Payload      ExperimentSealPayload `json:"payload"`
	SignatureHex string                `json:"signatureHex"`
	Signatures   []SealSignatureEntry  `json:"signatures,omitempty"`
}

// CoSignOptions configures appending an additional signature (e.g. PI co-sign) to a v2 seal.
type CoSignOptions struct {
	KeyID    string
	Signer   string
	Meaning  string // review | approval | final_lock
	Note     string
	DeviceID string
}

// SealOptions configures SealExperiment.
type SealOptions struct {
	KeyID           string
	SealedBy        string
	Meaning         string
	DeviceID        string
	AssetRelPaths   []string
	UseCanonicalJCS bool // When true, emits SchemaVersion=2 with RFC 8785 JCS canonicalization.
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
	sealAssetRefRe = regexp.MustCompile(`(?:\./)?((?:assets|data)/[^\r\n"'<>\]\x60]+)`)
	sealWikiLinkRe = regexp.MustCompile(`(!?\[\[)([^\]\r\n]+)(\]\])`)
	auditLogMu     sync.Mutex
)

func writeFileAtomicPerm(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if info, statErr := os.Stat(dir); statErr != nil || !info.IsDir() {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	f, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil && errors.Is(err, os.ErrPermission) {
		// Some Windows endpoint DLP / antivirus rules block hidden dot-prefixed temp
		// creation under AppData; retry with a visible temp name while preserving perm.
		f, err = os.CreateTemp(dir, "asterlab-save-*.tmp")
	}
	if err != nil {
		return err
	}
	tmpPath := f.Name()
	cleanup := func() {
		_ = os.Remove(tmpPath)
	}
	if err := f.Chmod(perm); err != nil {
		_ = f.Close()
		cleanup()
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		cleanup()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		cleanup()
		return err
	}
	if err := f.Close(); err != nil {
		cleanup()
		return err
	}
	var renameErr error
	for attempt := 0; attempt < 8; attempt++ {
		renameErr = os.Rename(tmpPath, path)
		if renameErr == nil {
			return nil
		}
		time.Sleep(time.Duration(attempt+1) * 15 * time.Millisecond)
	}
	cleanup()
	return renameErr
}

func defaultSealAuditDeviceID() string {
	if host, err := os.Hostname(); err == nil && strings.TrimSpace(host) != "" {
		return strings.TrimSpace(host)
	}
	return "local"
}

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
	if err := writeFileAtomicPerm(privPath, privBytes, 0o600); err != nil {
		_ = os.Remove(pubPath)
		return SigningKeyInfo{}, err
	}
	if _, err := v.AppendDeviceAuditEvent(defaultSealAuditDeviceID(), "system", "signing_key_created", id, map[string]any{
		"publicKeyHex": pubHex,
	}); err != nil {
		_ = os.Remove(privPath)
		_ = os.Remove(pubPath)
		return SigningKeyInfo{}, fmt.Errorf("vault: append signing key audit event: %w", err)
	}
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

func stripURLFragmentAndQuery(s string) string {
	if idx := strings.IndexAny(s, "#?"); idx >= 0 {
		s = s[:idx]
	}
	return strings.TrimSpace(s)
}

func isExternalOrAnchorRef(ref string) bool {
	low := strings.ToLower(strings.TrimSpace(ref))
	return low == "" ||
		strings.HasPrefix(low, "http://") ||
		strings.HasPrefix(low, "https://") ||
		strings.HasPrefix(low, "data:") ||
		strings.HasPrefix(low, "mailto:") ||
		strings.HasPrefix(low, "#")
}

func (v *Vault) isKnownAssetOrDataPath(rel string) bool {
	norm := normalizeVaultRel(rel)
	if norm == "" {
		return false
	}
	low := strings.ToLower(norm)
	if strings.HasPrefix(low, "assets/") || strings.HasPrefix(low, "data/") {
		return true
	}
	// Check if path is inside any configured project data directory (including nested/custom Unicode names).
	if v != nil {
		if _, _, ok := v.IsInsideProjectDataDir(norm); ok {
			return true
		}
		if def := v.DefaultDataDirName(); def != "" {
			defLow := strings.ToLower(def)
			for _, seg := range strings.Split(low, "/") {
				if seg == defLow {
					return true
				}
			}
		}
		for _, custom := range v.Config.ProjectDataDirs {
			cLow := strings.ToLower(strings.TrimSpace(custom))
			if cLow != "" && strings.Contains(low, "/"+cLow+"/") {
				return true
			}
		}
	}
	return false
}

func (v *Vault) resolveCandidateAssetRel(expRel, rawTarget string) string {
	clean := stripURLFragmentAndQuery(rawTarget)
	clean = strings.TrimSpace(strings.Trim(clean, "<>\"'"))
	if isExternalOrAnchorRef(clean) {
		return ""
	}
	clean = filepath.ToSlash(clean)
	// Strip optional leading file slash so paths stay vault-relative.
	if strings.HasPrefix(clean, "/") {
		return normalizeVaultRel(clean)
	}
	expDir := filepath.ToSlash(filepath.Dir(expRel))
	if expDir == "." || expDir == "/" {
		expDir = ""
	}
	if strings.HasPrefix(clean, "./") || strings.HasPrefix(clean, "../") {
		if expDir != "" {
			joined := filepath.ToSlash(filepath.Clean(filepath.Join(expDir, clean)))
			if !strings.HasPrefix(joined, "../") && joined != ".." {
				if v != nil {
					if _, err := os.Stat(v.AbsPath(joined)); err == nil {
						return normalizeVaultRel(joined)
					}
				}
				rootNorm := normalizeVaultRel(strings.TrimPrefix(clean, "./"))
				if v != nil && rootNorm != joined {
					if _, err := os.Stat(v.AbsPath(rootNorm)); err == nil {
						return rootNorm
					}
				}
				// Prefer doc-relative when inside a project data dir or when file doesn't exist under root.
				if v.isKnownAssetOrDataPath(joined) {
					return normalizeVaultRel(joined)
				}
				return rootNorm
			}
		}
		return normalizeVaultRel(strings.TrimPrefix(clean, "./"))
	}
	// Bare relative path: check vault-root first, then doc-relative.
	normRoot := normalizeVaultRel(clean)
	if v != nil {
		if _, err := os.Stat(v.AbsPath(normRoot)); err == nil {
			return normRoot
		}
		if expDir != "" {
			docRel := normalizeVaultRel(filepath.ToSlash(filepath.Clean(filepath.Join(expDir, clean))))
			if !strings.HasPrefix(docRel, "../") && docRel != ".." {
				if _, err := os.Stat(v.AbsPath(docRel)); err == nil {
					return docRel
				}
				if v.isKnownAssetOrDataPath(docRel) && !v.isKnownAssetOrDataPath(normRoot) {
					return docRel
				}
			}
		}
	}
	return normRoot
}

// extractMarkdownLinkTargets extracts targets from Markdown links/images (`[label](target)`),
// supporting angle-bracketed paths, Unicode, spaces, and balanced nested parentheses.
func extractMarkdownLinkTargets(text string) []string {
	var out []string
	n := len(text)
	for i := 0; i < n-2; i++ {
		if text[i] != ']' || text[i+1] != '(' {
			continue
		}
		j := i + 2
		for j < n && (text[j] == ' ' || text[j] == '\t') {
			j++
		}
		if j >= n {
			break
		}
		if text[j] == '<' {
			end := strings.IndexByte(text[j+1:], '>')
			if end >= 0 {
				target := strings.TrimSpace(text[j+1 : j+1+end])
				if target != "" {
					out = append(out, target)
				}
				i = j + 1 + end
				continue
			}
		}
		depth := 1
		start := j
		for j < n && depth > 0 {
			ch := text[j]
			if ch == '\n' || ch == '\r' {
				depth = -1
				break
			}
			if ch == '(' {
				depth++
			} else if ch == ')' {
				depth--
				if depth == 0 {
					break
				}
			}
			j++
		}
		if depth == 0 && j > start {
			raw := strings.TrimSpace(text[start:j])
			// Strip optional Markdown title: `path "title"`
			if qIdx := strings.Index(raw, ` "`); qIdx > 0 {
				raw = strings.TrimSpace(raw[:qIdx])
			} else if qIdx := strings.Index(raw, ` '`); qIdx > 0 {
				raw = strings.TrimSpace(raw[:qIdx])
			}
			if raw != "" {
				out = append(out, raw)
			}
			i = j
		}
	}
	return out
}

func trimTrailingAssetPunct(s string) string {
	s = strings.TrimSpace(s)
	for len(s) > 0 {
		last := s[len(s)-1]
		switch last {
		case '.', ',', ';', ':', '!', '?', '\'', '"':
			s = strings.TrimSpace(s[:len(s)-1])
		case ')':
			if strings.Count(s, ")") > strings.Count(s, "(") {
				s = strings.TrimSpace(s[:len(s)-1])
			} else {
				return s
			}
		default:
			return s
		}
	}
	return s
}

func (v *Vault) collectSealAssetRefs(expRel, canonText string, explicit []string) []string {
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

	// 1. Markdown links/images (handles Unicode, spaces, balanced parentheses, <...>).
	for _, raw := range extractMarkdownLinkTargets(canonText) {
		resolved := v.resolveCandidateAssetRel(expRel, raw)
		if resolved == "" {
			continue
		}
		ext := strings.ToLower(filepath.Ext(resolved))
		if v.isKnownAssetOrDataPath(resolved) {
			addAsset(resolved)
		} else if ext != "" && ext != ".md" && v != nil {
			if st, err := os.Stat(v.AbsPath(resolved)); err == nil && !st.IsDir() {
				addAsset(resolved)
			}
		}
	}

	// 2. Obsidian wikilinks (`![[...]]` embeds and `[[...]]` pointing to asset/data dirs).
	for _, m := range sealWikiLinkRe.FindAllStringSubmatch(canonText, -1) {
		if len(m) < 3 {
			continue
		}
		isEmbed := strings.HasPrefix(m[1], "!")
		target := m[2]
		if pipeIdx := strings.IndexByte(target, '|'); pipeIdx >= 0 {
			target = target[:pipeIdx]
		}
		target = stripURLFragmentAndQuery(target)
		if isExternalOrAnchorRef(target) {
			continue
		}
		resolved := v.resolveCandidateAssetRel(expRel, target)
		if resolved == "" {
			continue
		}
		ext := strings.ToLower(filepath.Ext(resolved))
		// If bare filename embed like ![[荧光图 1.png]], also probe assets/ and project data dir.
		if v != nil && !strings.Contains(target, "/") {
			if _, err := os.Stat(v.AbsPath(resolved)); err != nil {
				cands := []string{"assets/" + target, "data/" + target}
				expDir := filepath.ToSlash(filepath.Dir(expRel))
				if expDir != "" && expDir != "." {
					projData := v.DataDirNameForProject(expDir)
					cands = append(cands, filepath.ToSlash(filepath.Join(expDir, projData, target)))
					cands = append(cands, filepath.ToSlash(filepath.Join(expDir, target)))
				}
				for _, cand := range cands {
					if st, sErr := os.Stat(v.AbsPath(cand)); sErr == nil && !st.IsDir() {
						resolved = normalizeVaultRel(cand)
						break
					}
				}
			}
		}
		if v.isKnownAssetOrDataPath(resolved) || (isEmbed && ext != "" && ext != ".md") {
			addAsset(resolved)
		}
	}

	// 3. Direct bare references (assets/..., data/..., and configured custom project data dirs).
	linePrefixes := []string{"assets/", "data/"}
	seenPrefix := map[string]bool{"assets/": true, "data/": true}
	if v != nil {
		if def := strings.TrimSpace(v.DefaultDataDirName()); def != "" && !seenPrefix[def+"/"] {
			linePrefixes = append(linePrefixes, def+"/")
			seenPrefix[def+"/"] = true
		}
		for proj, custom := range v.Config.ProjectDataDirs {
			c := strings.TrimSpace(custom)
			if c == "" {
				continue
			}
			full := normalizeVaultRel(proj + "/" + c)
			if full != "" && !seenPrefix[full+"/"] {
				linePrefixes = append(linePrefixes, full+"/")
				seenPrefix[full+"/"] = true
			}
			if !seenPrefix[c+"/"] {
				linePrefixes = append(linePrefixes, c+"/")
				seenPrefix[c+"/"] = true
			}
		}
	}

	for _, line := range strings.Split(canonText, "\n") {
		// Skip markdown/wiki spans already handled precisely above.
		cleaned := sealWikiLinkRe.ReplaceAllString(line, " ")
		if strings.Contains(cleaned, "](") {
			// Still keep searching only if line has bare prefix outside markdown links.
		}
		for _, pref := range linePrefixes {
			searchFrom := 0
			for searchFrom < len(cleaned) {
				idx := strings.Index(cleaned[searchFrom:], pref)
				if idx < 0 {
					break
				}
				absIdx := searchFrom + idx
				searchFrom = absIdx + len(pref)
				// Ensure prefix starts at token boundary or after `./` or `/`.
				if absIdx > 0 {
					prev := cleaned[absIdx-1]
					if prev != ' ' && prev != '\t' && prev != '/' && prev != ':' && prev != '"' && prev != '\'' && prev != '(' && prev != '<' && prev != '=' && prev != '`' {
						continue
					}
				}
				// If preceded by a project dir component (e.g. `ExoGel-DM/原始数据/foo.csv`), include it.
				tokStart := absIdx
				if absIdx > 0 && cleaned[absIdx-1] == '/' {
					scan := absIdx - 2
					for scan >= 0 {
						ch := cleaned[scan]
						if ch == ' ' || ch == '\t' || ch == ':' || ch == '"' || ch == '\'' || ch == '(' || ch == '<' || ch == '=' || ch == '`' || ch == '[' {
							break
						}
						scan--
					}
					candPrefix := strings.TrimPrefix(cleaned[scan+1:absIdx], "./")
					if candPrefix != "" && candPrefix != "./" {
						tokStart = scan + 1
					}
				}
				rest := cleaned[tokStart:]
				end := len(rest)
				for k, ch := range rest {
					if ch == '"' || ch == '\'' || ch == '`' || ch == '<' || ch == '>' || ch == ']' || ch == '\r' || ch == '\n' {
						end = k
						break
					}
				}
				cand := trimTrailingAssetPunct(strings.TrimPrefix(rest[:end], "./"))
				if cand == "" {
					continue
				}
				// Prefer the full candidate (with spaces & parentheses) when it exists on disk.
				if v != nil {
					if st, err := os.Stat(v.AbsPath(cand)); err == nil && !st.IsDir() {
						addAsset(cand)
						continue
					}
					// Otherwise check doc-relative for this candidate.
					expDir := filepath.ToSlash(filepath.Dir(expRel))
					if expDir != "" && expDir != "." {
						docCand := normalizeVaultRel(filepath.ToSlash(filepath.Clean(filepath.Join(expDir, cand))))
						if !strings.HasPrefix(docCand, "../") && docCand != ".." {
							if st, err := os.Stat(v.AbsPath(docCand)); err == nil && !st.IsDir() {
								addAsset(docCand)
								continue
							}
						}
					}
					// Fallback: first whitespace-delimited token (e.g. "assets/plate.csv next word").
					if sp := strings.IndexAny(cand, " \t"); sp > 0 {
						firstTok := trimTrailingAssetPunct(cand[:sp])
						if firstTok != "" {
							addAsset(firstTok)
							continue
						}
					}
				}
				addAsset(cand)
			}
		}
	}

	// Keep compatibility with direct regex scan for any remaining assets/data tokens.
	for _, m := range sealAssetRefRe.FindAllStringSubmatch(canonText, -1) {
		if len(m) >= 2 {
			raw := trimTrailingAssetPunct(m[1])
			if raw == "" {
				continue
			}
			// Do not double-add a partial prefix if a longer path with spaces was already matched.
			alreadyCovered := false
			for seen := range assetSeen {
				if seen == raw || strings.HasPrefix(seen, raw+" ") || strings.HasSuffix(seen, "/"+raw) {
					alreadyCovered = true
					break
				}
				if sp := strings.IndexAny(raw, " \t"); sp > 0 && seen == trimTrailingAssetPunct(raw[:sp]) {
					alreadyCovered = true
					break
				}
			}
			if !alreadyCovered {
				if sp := strings.IndexAny(raw, " \t"); sp > 0 && v != nil {
					if _, err := os.Stat(v.AbsPath(raw)); err != nil {
						firstTok := trimTrailingAssetPunct(raw[:sp])
						if firstTok != "" {
							resolved := v.resolveCandidateAssetRel(expRel, firstTok)
							if resolved != "" && !assetSeen[resolved] {
								addAsset(resolved)
							}
							continue
						}
					}
				}
				resolved := v.resolveCandidateAssetRel(expRel, raw)
				if resolved != "" {
					addAsset(resolved)
				}
			}
		}
	}

	// 4. Explicit AssetRelPaths.
	for _, p := range explicit {
		addAsset(p)
	}
	sort.Strings(assetRels)
	return assetRels
}

// MarshalCanonicalJSON serializes v into RFC 8785 (JSON Canonicalization Scheme) bytes:
//   - No insignificant whitespace
//   - Object member keys sorted lexicographically by UTF-16 code units
//   - Minimal JSON string escaping without HTML escaping (<, >, & emitted literally)
//   - ECMAScript-compatible number formatting (no -0, NaN/Inf rejected)
func MarshalCanonicalJSON(v any) ([]byte, error) {
	var encBuf bytes.Buffer
	enc := json.NewEncoder(&encBuf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	dec := json.NewDecoder(&encBuf)
	dec.UseNumber()
	var generic any
	if err := dec.Decode(&generic); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := writeCanonicalJSONValue(&out, generic); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func compareUTF16(a, b string) int {
	if a == b {
		return 0
	}
	ua := utf16.Encode([]rune(a))
	ub := utf16.Encode([]rune(b))
	n := len(ua)
	if len(ub) < n {
		n = len(ub)
	}
	for i := 0; i < n; i++ {
		if ua[i] < ub[i] {
			return -1
		}
		if ua[i] > ub[i] {
			return 1
		}
	}
	if len(ua) < len(ub) {
		return -1
	}
	return 1
}

func writeCanonicalJSONString(buf *bytes.Buffer, s string) {
	buf.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			buf.WriteString(`\"`)
		case '\\':
			buf.WriteString(`\\`)
		case '\b':
			buf.WriteString(`\b`)
		case '\f':
			buf.WriteString(`\f`)
		case '\n':
			buf.WriteString(`\n`)
		case '\r':
			buf.WriteString(`\r`)
		case '\t':
			buf.WriteString(`\t`)
		default:
			if r >= 0 && r < 0x20 {
				fmt.Fprintf(buf, `\u%04x`, r)
			} else {
				buf.WriteRune(r)
			}
		}
	}
	buf.WriteByte('"')
}

func formatCanonicalJSONNumber(n json.Number) (string, error) {
	raw := n.String()
	// Exact safe integers (within IEEE-754 double precision) preserve canonical integer form.
	if !strings.ContainsAny(raw, ".eE") {
		if iv, err := strconv.ParseInt(raw, 10, 64); err == nil {
			if iv == 0 {
				return "0", nil
			}
			const maxSafeInt = 9007199254740991
			if iv >= -maxSafeInt && iv <= maxSafeInt {
				return strconv.FormatInt(iv, 10), nil
			}
		}
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return "", err
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return "", fmt.Errorf("vault: non-finite number %q not allowed in canonical JSON", raw)
	}
	if f == 0 {
		return "0", nil
	}
	neg := f < 0
	if neg {
		f = -f
	}
	// RFC 8785 §3.2.2.3 / ECMAScript Number.prototype.toString(10).
	expStr := strconv.FormatFloat(f, 'e', -1, 64)
	eIdx := strings.IndexByte(expStr, 'e')
	mantissa := expStr[:eIdx]
	exp, err := strconv.Atoi(expStr[eIdx+1:])
	if err != nil {
		return "", err
	}
	var digits string
	if dot := strings.IndexByte(mantissa, '.'); dot >= 0 {
		digits = mantissa[:dot] + mantissa[dot+1:]
	} else {
		digits = mantissa
	}
	var res string
	switch {
	case exp >= 0 && exp < 21:
		if len(digits) <= exp+1 {
			res = digits + strings.Repeat("0", exp+1-len(digits))
		} else {
			res = digits[:exp+1] + "." + digits[exp+1:]
		}
	case exp < 0 && exp >= -6:
		res = "0." + strings.Repeat("0", -exp-1) + digits
	default:
		if len(digits) == 1 {
			res = digits
		} else {
			res = digits[:1] + "." + digits[1:]
		}
		if exp >= 0 {
			res += "e+" + strconv.Itoa(exp)
		} else {
			res += "e" + strconv.Itoa(exp)
		}
	}
	if neg {
		return "-" + res, nil
	}
	return res, nil
}

func writeCanonicalJSONValue(buf *bytes.Buffer, v any) error {
	switch val := v.(type) {
	case nil:
		buf.WriteString("null")
	case bool:
		if val {
			buf.WriteString("true")
		} else {
			buf.WriteString("false")
		}
	case json.Number:
		formatted, err := formatCanonicalJSONNumber(val)
		if err != nil {
			return err
		}
		buf.WriteString(formatted)
	case string:
		writeCanonicalJSONString(buf, val)
	case []any:
		buf.WriteByte('[')
		for i, elem := range val {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := writeCanonicalJSONValue(buf, elem); err != nil {
				return err
			}
		}
		buf.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(val))
		for k := range val {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			return compareUTF16(keys[i], keys[j]) < 0
		})
		buf.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				buf.WriteByte(',')
			}
			writeCanonicalJSONString(buf, k)
			buf.WriteByte(':')
			if err := writeCanonicalJSONValue(buf, val[k]); err != nil {
				return err
			}
		}
		buf.WriteByte('}')
	default:
		return fmt.Errorf("vault: unsupported canonical JSON type %T", v)
	}
	return nil
}

func marshalSealPayloadBytes(payload ExperimentSealPayload) ([]byte, error) {
	if payload.SchemaVersion >= SealSchemaVersionV2 || strings.EqualFold(strings.TrimSpace(payload.Canonicalization), CanonicalizationRFC8785) {
		return MarshalCanonicalJSON(payload)
	}
	return json.Marshal(payload)
}

// SealExperimentV2 signs the experiment payload using SchemaVersion=2 and RFC 8785 JCS canonical JSON.
func (v *Vault) SealExperimentV2(expRelPath string, opts SealOptions) (*ExperimentSealRecord, error) {
	opts.UseCanonicalJCS = true
	return v.SealExperiment(expRelPath, opts)
}

// SealExperiment hashes the canonical `.md` document and all referenced assets,
// signs the payload with an Ed25519 key under `.asterlab/keys/`, writes the seal to
// `.asterlab/seals/`, and appends an immutable event to `.asterlab/audit_log.<device>.jsonl`.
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

	assetRels := v.collectSealAssetRefs(normExp, string(canonExp), opts.AssetRelPaths)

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

	schemaVersion := SealSchemaVersion
	canonicalization := ""
	if opts.UseCanonicalJCS {
		schemaVersion = SealSchemaVersionV2
		canonicalization = CanonicalizationRFC8785
	}

	payload := ExperimentSealPayload{
		SchemaVersion:     schemaVersion,
		Canonicalization:  canonicalization,
		ExperimentRelPath: normExp,
		ExperimentSHA256:  expSHA,
		Assets:            assets,
		KeyID:             keyInfo.KeyID,
		PublicKeyHex:      keyInfo.PublicKeyHex,
		SealedBy:          sealedBy,
		SealedAt:          time.Now().UTC().Format(time.RFC3339),
		Meaning:           meaning,
	}
	payloadBytes, err := marshalSealPayloadBytes(payload)
	if err != nil {
		return nil, err
	}
	sig := ed25519.Sign(priv, payloadBytes)
	sigHex := hex.EncodeToString(sig)
	rec := &ExperimentSealRecord{
		Payload:      payload,
		SignatureHex: sigHex,
	}
	if schemaVersion >= SealSchemaVersionV2 {
		entry := SealSignatureEntry{
			Seq:          1,
			KeyID:        keyInfo.KeyID,
			PublicKeyHex: keyInfo.PublicKeyHex,
			Signer:       sealedBy,
			Meaning:      meaning,
			SignedAt:     payload.SealedAt,
		}
		entryBytes, mErr := marshalCoSignPayloadBytes(payload, entry)
		if mErr != nil {
			return nil, mErr
		}
		entry.SignatureHex = hex.EncodeToString(ed25519.Sign(priv, entryBytes))
		rec.Signatures = []SealSignatureEntry{entry}
	}

	if err := os.MkdirAll(v.sealsDir(), 0o755); err != nil {
		return nil, err
	}
	recBytes, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return nil, err
	}
	sealPath := sealFilePathForExp(v.sealsDir(), normExp)
	prevSealBytes, hadPrevSeal := []byte(nil), false
	if existing, rErr := os.ReadFile(sealPath); rErr == nil {
		prevSealBytes = existing
		hadPrevSeal = true
	}
	if err := asterdoc.WriteFileAtomic(sealPath, recBytes); err != nil {
		return nil, err
	}

	deviceID := strings.TrimSpace(opts.DeviceID)
	if deviceID == "" {
		deviceID = defaultSealAuditDeviceID()
	}
	if _, err := v.AppendDeviceAuditEvent(deviceID, sealedBy, "experiment_sealed", normExp, map[string]any{
		"experimentSha256": expSHA,
		"assetCount":       len(assets),
		"keyId":            keyInfo.KeyID,
		"meaning":          meaning,
	}); err != nil {
		// Fail-closed (XC-2026-012 D-XC12-2): roll back seal artifact when WORM audit append fails.
		if hadPrevSeal {
			_ = asterdoc.WriteFileAtomic(sealPath, prevSealBytes)
		} else {
			_ = os.Remove(sealPath)
		}
		return nil, fmt.Errorf("vault: append seal audit event: %w", err)
	}
	return rec, nil
}

// VerifyExperimentSeal verifies the stored Ed25519 seal for expRelPath against the live
// `.md` file, referenced assets, and key stored under `.asterlab/keys/`.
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
	payloadBytes, err := marshalSealPayloadBytes(rec.Payload)
	if err != nil {
		res.Reason = "marshal payload failed"
		return res, err
	}
	if !ed25519.Verify(pub, payloadBytes, sigBytes) {
		res.Reason = "ed25519 signature verification failed (seal tampered)"
		return res, errors.New(res.Reason)
	}

	// 2. Verify canonical .md digest.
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

	// 4. Verify v2 append-only signatures[] chain if present (XC-2026-012 D-XC12-4).
	if len(rec.Signatures) > 0 {
		prevSig := ""
		for i, entry := range rec.Signatures {
			wantSeq := i + 1
			if entry.Seq != wantSeq {
				res.Reason = fmt.Sprintf("co-signature sequence mismatch at index %d: got seq %d want %d", i, entry.Seq, wantSeq)
				return res, errors.New(res.Reason)
			}
			if i > 0 && !strings.EqualFold(entry.PrevSignatureHex, prevSig) {
				res.Reason = fmt.Sprintf("co-signature prevSignatureHex chain broken at seq %d", entry.Seq)
				return res, errors.New(res.Reason)
			}
			coPub, pErr := decodeEd25519PubHex(entry.PublicKeyHex)
			if pErr != nil {
				res.Reason = fmt.Sprintf("invalid public key in co-signature seq %d", entry.Seq)
				return res, pErr
			}
			if storedPub, lErr := v.LoadPublicKey(entry.KeyID); lErr == nil {
				if !bytes.Equal(storedPub, coPub) {
					res.Reason = fmt.Sprintf("co-signature seq %d public key mismatch for key %s", entry.Seq, entry.KeyID)
					return res, errors.New(res.Reason)
				}
			}
			coSig, sErr := hex.DecodeString(strings.TrimSpace(entry.SignatureHex))
			if sErr != nil || len(coSig) != ed25519.SignatureSize {
				res.Reason = fmt.Sprintf("invalid signature encoding in co-signature seq %d", entry.Seq)
				return res, errors.New(res.Reason)
			}
			coBytes, mErr := marshalCoSignPayloadBytes(rec.Payload, entry)
			if mErr != nil {
				res.Reason = fmt.Sprintf("marshal co-signature seq %d failed", entry.Seq)
				return res, mErr
			}
			if !ed25519.Verify(coPub, coBytes, coSig) {
				res.Reason = fmt.Sprintf("co-signature seq %d verification failed (seal tampered)", entry.Seq)
				return res, errors.New(res.Reason)
			}
			prevSig = entry.SignatureHex
		}
	}

	res.Valid = true
	res.Reason = "verified"
	return res, nil
}

func marshalCoSignPayloadBytes(base ExperimentSealPayload, entry SealSignatureEntry) ([]byte, error) {
	type coSignInput struct {
		SchemaVersion     int                 `json:"schemaVersion"`
		ExperimentRelPath string              `json:"experimentRelPath"`
		ExperimentSHA256  string              `json:"experimentSha256"`
		Assets            []SealedAssetDigest `json:"assets,omitempty"`
		Seq               int                 `json:"seq"`
		KeyID             string              `json:"keyId"`
		PublicKeyHex      string              `json:"publicKeyHex"`
		Signer            string              `json:"signer"`
		Meaning           string              `json:"meaning"`
		SignedAt          string              `json:"signedAt"`
		Note              string              `json:"note,omitempty"`
		PrevSignatureHex  string              `json:"prevSignatureHex,omitempty"`
	}
	return MarshalCanonicalJSON(coSignInput{
		SchemaVersion:     SealSchemaVersionV2,
		ExperimentRelPath: base.ExperimentRelPath,
		ExperimentSHA256:  base.ExperimentSHA256,
		Assets:            base.Assets,
		Seq:               entry.Seq,
		KeyID:             entry.KeyID,
		PublicKeyHex:      entry.PublicKeyHex,
		Signer:            entry.Signer,
		Meaning:           entry.Meaning,
		SignedAt:          entry.SignedAt,
		Note:              entry.Note,
		PrevSignatureHex:  entry.PrevSignatureHex,
	})
}

// CoSignExperiment appends an independent Ed25519 signature (e.g. PI approval or final_lock)
// onto an existing valid seal's v2 `signatures[]` chain without altering the original payload
// or original author signature. Fails closed if the existing seal or WORM audit append fails.
func (v *Vault) CoSignExperiment(expRelPath string, opts CoSignOptions) (*ExperimentSealRecord, error) {
	if v == nil || strings.TrimSpace(v.Root) == "" {
		return nil, errors.New("vault: uninitialized vault")
	}
	signer := strings.TrimSpace(opts.Signer)
	if signer == "" {
		return nil, errors.New("vault: co-signer actor is required")
	}
	normExp := normalizeVaultRel(expRelPath)
	sealPath := sealFilePathForExp(v.sealsDir(), normExp)
	prevSealBytes, err := os.ReadFile(sealPath)
	if err != nil {
		return nil, fmt.Errorf("vault: load seal for %s: %w", normExp, err)
	}
	var rec ExperimentSealRecord
	if err := json.Unmarshal(prevSealBytes, &rec); err != nil {
		return nil, fmt.Errorf("vault: corrupt seal JSON: %w", err)
	}
	// Verify existing seal and live files first; never co-sign tampered records.
	if res, vErr := v.VerifyExperimentSealRecord(&rec); vErr != nil || !res.Valid {
		return nil, fmt.Errorf("vault: cannot co-sign invalid seal: %v", vErr)
	}

	priv, keyInfo, err := v.loadPrivateKey(opts.KeyID)
	if err != nil {
		return nil, err
	}
	meaning := strings.TrimSpace(opts.Meaning)
	if meaning == "" {
		meaning = "approval"
	}

	prevSig := ""
	if len(rec.Signatures) > 0 {
		prevSig = rec.Signatures[len(rec.Signatures)-1].SignatureHex
	}
	entry := SealSignatureEntry{
		Seq:              len(rec.Signatures) + 1,
		KeyID:            keyInfo.KeyID,
		PublicKeyHex:     keyInfo.PublicKeyHex,
		Signer:           signer,
		Meaning:          meaning,
		SignedAt:         time.Now().UTC().Format(time.RFC3339),
		Note:             strings.TrimSpace(opts.Note),
		PrevSignatureHex: prevSig,
	}
	coBytes, err := marshalCoSignPayloadBytes(rec.Payload, entry)
	if err != nil {
		return nil, err
	}
	entry.SignatureHex = hex.EncodeToString(ed25519.Sign(priv, coBytes))
	rec.Signatures = append(rec.Signatures, entry)

	recBytes, err := json.MarshalIndent(&rec, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := asterdoc.WriteFileAtomic(sealPath, recBytes); err != nil {
		return nil, err
	}

	deviceID := strings.TrimSpace(opts.DeviceID)
	if deviceID == "" {
		deviceID = defaultSealAuditDeviceID()
	}
	if _, err := v.AppendDeviceAuditEvent(deviceID, signer, "experiment_cosigned", normExp, map[string]any{
		"seq":     entry.Seq,
		"keyId":   keyInfo.KeyID,
		"meaning": meaning,
	}); err != nil {
		// Fail-closed rollback to previous seal bytes.
		_ = asterdoc.WriteFileAtomic(sealPath, prevSealBytes)
		return nil, fmt.Errorf("vault: append co-sign audit event: %w", err)
	}
	return &rec, nil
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
