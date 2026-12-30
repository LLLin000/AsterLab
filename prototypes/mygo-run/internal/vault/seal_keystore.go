package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
)

const (
	// KeyEnvelopeVersion identifies the encrypted local private key envelope schema.
	KeyEnvelopeVersion = 1
	// KDFPBKDF2SHA256 is the default zero-dependency stdlib KDF (OWASP 2023 recommended 210,000+ rounds).
	KDFPBKDF2SHA256 = "pbkdf2-sha256"
	// KDFArgon2id identifies an injected RFC 9106 Argon2id deriver (via KeyDeriver seam).
	KDFArgon2id = "argon2id"
	// DefaultPBKDF2Iterations provides strong offline brute-force resistance using Go stdlib.
	DefaultPBKDF2Iterations = 210000
	// DefaultKeychainService names the OS credential store namespace for AsterLab signing keys.
	DefaultKeychainService = "app.asterlab.signing-keys"
)

var (
	// ErrKeychainUnavailable indicates the host platform has no unlocked OS keychain backend.
	ErrKeychainUnavailable = errors.New("vault: OS keychain unavailable")
	// ErrInvalidPassphrase is returned when AES-GCM authentication fails during key unwrap.
	ErrInvalidPassphrase = errors.New("vault: invalid signing key passphrase or corrupted envelope")
)

// OSKeychain defines the clean platform seam for storing Ed25519 private keys outside the Vault
// (Windows DPAPI / Credential Manager, macOS Keychain, Linux Secret Service).
type OSKeychain interface {
	Available() bool
	Get(service, account string) ([]byte, error)
	Set(service, account string, secret []byte) error
	Delete(service, account string) error
}

// UnavailableKeychain is the default headless fallback seam that routes callers to EncryptedKeyEnvelope.
type UnavailableKeychain struct{}

func (UnavailableKeychain) Available() bool                               { return false }
func (UnavailableKeychain) Get(string, string) ([]byte, error)            { return nil, ErrKeychainUnavailable }
func (UnavailableKeychain) Set(string, string, []byte) error              { return ErrKeychainUnavailable }
func (UnavailableKeychain) Delete(string, string) error                   { return ErrKeychainUnavailable }

// InMemoryKeychain is a concurrency-safe OSKeychain implementation suitable for tests and ephemeral sessions.
type InMemoryKeychain struct {
	mu      sync.RWMutex
	entries map[string][]byte
}

// NewInMemoryKeychain creates an empty in-memory keychain backend.
func NewInMemoryKeychain() *InMemoryKeychain {
	return &InMemoryKeychain{entries: make(map[string][]byte)}
}

func (m *InMemoryKeychain) Available() bool { return m != nil }

func (m *InMemoryKeychain) Get(service, account string) ([]byte, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	v, ok := m.entries[service+"\x00"+account]
	if !ok {
		return nil, os.ErrNotExist
	}
	cp := make([]byte, len(v))
	copy(cp, v)
	return cp, nil
}

func (m *InMemoryKeychain) Set(service, account string, secret []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := make([]byte, len(secret))
	copy(cp, secret)
	m.entries[service+"\x00"+account] = cp
	return nil
}

func (m *InMemoryKeychain) Delete(service, account string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.entries, service+"\x00"+account)
	return nil
}

// KeyDeriver abstracts passphrase-based key derivation so an Argon2id implementation
// (e.g. from golang.org/x/crypto/argon2 in a host binary) plugs in cleanly without changing
// the EncryptedKeyEnvelope format.
type KeyDeriver interface {
	Name() string
	DefaultParams() map[string]int
	DeriveKey(passphrase, salt []byte, params map[string]int) ([]byte, error)
}

// PBKDF2SHA256Deriver implements KeyDeriver using Go standard library crypto/pbkdf2.
type PBKDF2SHA256Deriver struct {
	Iterations int
}

func (d PBKDF2SHA256Deriver) Name() string { return KDFPBKDF2SHA256 }

func (d PBKDF2SHA256Deriver) DefaultParams() map[string]int {
	iters := d.Iterations
	if iters <= 0 {
		iters = DefaultPBKDF2Iterations
	}
	return map[string]int{"iterations": iters}
}

func (d PBKDF2SHA256Deriver) DeriveKey(passphrase, salt []byte, params map[string]int) ([]byte, error) {
	iters := params["iterations"]
	if iters <= 0 {
		iters = d.Iterations
	}
	if iters <= 0 {
		iters = DefaultPBKDF2Iterations
	}
	return pbkdf2.Key(sha256.New, string(passphrase), salt, iters, 32)
}

// EncryptedKeyEnvelope persists an Ed25519 private key encrypted with AES-256-GCM.
// Zero plaintext private key bytes are ever written to disk.
// Sync engines MUST exclude *.key.enc.json and *.key.json (see IsSecretKeyFile).
type EncryptedKeyEnvelope struct {
	EnvelopeVersion int            `json:"envelopeVersion"`
	KeyID           string         `json:"keyId"`
	PublicKeyHex    string         `json:"publicKeyHex"`
	CreatedAt       string         `json:"createdAt"`
	KDF             string         `json:"kdf"`
	KDFParams       map[string]int `json:"kdfParams"`
	SaltB64         string         `json:"saltB64"`
	NonceB64        string         `json:"nonceB64"`
	Cipher          string         `json:"cipher"` // "aes-256-gcm"
	CiphertextB64   string         `json:"ciphertextB64"`
	SyncExcluded    bool           `json:"syncExcluded"`
}

// IsSecretKeyFile reports whether relOrName is a local signing private key file that
// MUST NEVER be synced or bundled into exports (XC-2026-012 D-XC12-1).
// Public key files (*.pub.json) always return false.
func IsSecretKeyFile(relOrName string) bool {
	base := strings.ToLower(filepath.Base(strings.TrimSpace(relOrName)))
	if base == "" || strings.HasSuffix(base, ".pub.json") {
		return false
	}
	return strings.HasSuffix(base, ".key.json") ||
		strings.HasSuffix(base, ".key.enc.json") ||
		strings.HasSuffix(base, ".key.json.tmp") ||
		strings.HasSuffix(base, ".key.enc.json.tmp")
}

func envelopeAAD(keyID, pubHex, kdf string) []byte {
	return []byte(keyID + "|" + pubHex + "|" + kdf)
}

func sealPrivateKeyEnvelope(keyID string, pub ed25519.PublicKey, priv ed25519.PrivateKey, createdAt string, passphrase []byte, deriver KeyDeriver) (EncryptedKeyEnvelope, error) {
	if len(passphrase) == 0 {
		return EncryptedKeyEnvelope{}, errors.New("vault: passphrase is required for encrypted key envelope")
	}
	if deriver == nil {
		deriver = PBKDF2SHA256Deriver{Iterations: DefaultPBKDF2Iterations}
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return EncryptedKeyEnvelope{}, err
	}
	params := deriver.DefaultParams()
	dk, err := deriver.DeriveKey(passphrase, salt, params)
	if err != nil {
		return EncryptedKeyEnvelope{}, err
	}
	defer zeroBytes(dk)

	block, err := aes.NewCipher(dk)
	if err != nil {
		return EncryptedKeyEnvelope{}, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return EncryptedKeyEnvelope{}, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return EncryptedKeyEnvelope{}, err
	}
	pubHex := hex.EncodeToString(pub)
	aad := envelopeAAD(keyID, pubHex, deriver.Name())
	ct := gcm.Seal(nil, nonce, priv, aad)

	return EncryptedKeyEnvelope{
		EnvelopeVersion: KeyEnvelopeVersion,
		KeyID:           keyID,
		PublicKeyHex:    pubHex,
		CreatedAt:       createdAt,
		KDF:             deriver.Name(),
		KDFParams:       params,
		SaltB64:         base64.StdEncoding.EncodeToString(salt),
		NonceB64:        base64.StdEncoding.EncodeToString(nonce),
		Cipher:          "aes-256-gcm",
		CiphertextB64:   base64.StdEncoding.EncodeToString(ct),
		SyncExcluded:    true,
	}, nil
}

func openPrivateKeyEnvelope(env EncryptedKeyEnvelope, passphrase []byte, deriver KeyDeriver) (ed25519.PrivateKey, error) {
	if env.Cipher != "aes-256-gcm" {
		return nil, fmt.Errorf("vault: unsupported key envelope cipher %q", env.Cipher)
	}
	if deriver == nil {
		if env.KDF != KDFPBKDF2SHA256 {
			return nil, fmt.Errorf("vault: custom KDF %q requires explicit KeyDeriver", env.KDF)
		}
		deriver = PBKDF2SHA256Deriver{}
	} else if env.KDF != deriver.Name() {
		return nil, fmt.Errorf("vault: KDF mismatch (envelope=%q deriver=%q)", env.KDF, deriver.Name())
	}
	salt, err := base64.StdEncoding.DecodeString(env.SaltB64)
	if err != nil {
		return nil, ErrInvalidPassphrase
	}
	nonce, err := base64.StdEncoding.DecodeString(env.NonceB64)
	if err != nil {
		return nil, ErrInvalidPassphrase
	}
	ct, err := base64.StdEncoding.DecodeString(env.CiphertextB64)
	if err != nil {
		return nil, ErrInvalidPassphrase
	}
	dk, err := deriver.DeriveKey(passphrase, salt, env.KDFParams)
	if err != nil {
		return nil, err
	}
	defer zeroBytes(dk)

	block, err := aes.NewCipher(dk)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(nonce) != gcm.NonceSize() {
		return nil, ErrInvalidPassphrase
	}
	aad := envelopeAAD(env.KeyID, env.PublicKeyHex, env.KDF)
	plain, err := gcm.Open(nil, nonce, ct, aad)
	if err != nil {
		return nil, ErrInvalidPassphrase
	}
	if len(plain) != ed25519.PrivateKeySize {
		zeroBytes(plain)
		return nil, ErrInvalidPassphrase
	}
	return ed25519.PrivateKey(plain), nil
}

func zeroBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// KeyStoreOptions configures encrypted local signing key creation/unlock (XC-2026-012 D-XC12-1).
type KeyStoreOptions struct {
	Keychain   OSKeychain
	Deriver    KeyDeriver
	Passphrase []byte
	DeviceID   string
}

func (v *Vault) encryptedKeyPath(keyID string) string {
	return filepath.Join(v.keysDir(), keyID+".key.enc.json")
}

// EnsureEncryptedSigningKey stores the Ed25519 private key in OSKeychain when available,
// or falls back to an AES-256-GCM EncryptedKeyEnvelope at `.asterlab/keys/<id>.key.enc.json`.
// Public metadata is written to `<id>.pub.json`. Zero plaintext private key bytes touch disk.
func (v *Vault) EnsureEncryptedSigningKey(keyID string, opts KeyStoreOptions) (SigningKeyInfo, string, error) {
	if v == nil || strings.TrimSpace(v.Root) == "" {
		return SigningKeyInfo{}, "", errors.New("vault: uninitialized vault")
	}
	id, err := sanitizeKeyID(keyID)
	if err != nil {
		return SigningKeyInfo{}, "", err
	}
	dir := v.keysDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return SigningKeyInfo{}, "", err
	}
	pubPath := filepath.Join(dir, id+".pub.json")
	encPath := v.encryptedKeyPath(id)

	// Return existing metadata if already provisioned in keychain or encrypted envelope.
	if rawPub, rErr := os.ReadFile(pubPath); rErr == nil {
		var pubMeta storedKeyPair
		if uErr := json.Unmarshal(rawPub, &pubMeta); uErr == nil {
			if _, kErr := decodeEd25519PubHex(pubMeta.PublicKeyHex); kErr == nil {
				if opts.Keychain != nil && opts.Keychain.Available() {
					if _, kcErr := opts.Keychain.Get(DefaultKeychainService, id); kcErr == nil {
						return SigningKeyInfo{KeyID: pubMeta.KeyID, PublicKeyHex: pubMeta.PublicKeyHex, CreatedAt: pubMeta.CreatedAt}, "keychain", nil
					}
				}
				if _, stErr := os.Stat(encPath); stErr == nil {
					return SigningKeyInfo{KeyID: pubMeta.KeyID, PublicKeyHex: pubMeta.PublicKeyHex, CreatedAt: pubMeta.CreatedAt}, "envelope", nil
				}
			}
		}
	}

	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return SigningKeyInfo{}, "", err
	}
	defer zeroBytes(priv)

	now := time.Now().UTC().Format(time.RFC3339)
	pubHex := hex.EncodeToString(pub)
	pubMeta := storedKeyPair{KeyID: id, PublicKeyHex: pubHex, CreatedAt: now}
	pubBytes, _ := json.MarshalIndent(pubMeta, "", "  ")

	backend := "envelope"
	storedInKeychain := false
	if opts.Keychain != nil && opts.Keychain.Available() {
		if kcErr := opts.Keychain.Set(DefaultKeychainService, id, priv); kcErr == nil {
			backend = "keychain"
			storedInKeychain = true
		}
	}
	if !storedInKeychain {
		env, envErr := sealPrivateKeyEnvelope(id, pub, priv, now, opts.Passphrase, opts.Deriver)
		if envErr != nil {
			return SigningKeyInfo{}, "", envErr
		}
		envBytes, _ := json.MarshalIndent(env, "", "  ")
		if err := writeFileAtomicPerm(encPath, envBytes, 0o600); err != nil {
			return SigningKeyInfo{}, "", err
		}
	}
	if err := asterdoc.WriteFileAtomic(pubPath, pubBytes); err != nil {
		if storedInKeychain {
			_ = opts.Keychain.Delete(DefaultKeychainService, id)
		} else {
			_ = os.Remove(encPath)
		}
		return SigningKeyInfo{}, "", err
	}

	devID := strings.TrimSpace(opts.DeviceID)
	if devID == "" {
		devID = defaultSealAuditDeviceID()
	}
	if _, err := v.AppendDeviceAuditEvent(devID, "system", "signing_key_created", id, map[string]any{
		"publicKeyHex": pubHex,
		"storage":      backend,
	}); err != nil {
		// Fail-closed rollback.
		_ = os.Remove(pubPath)
		if storedInKeychain {
			_ = opts.Keychain.Delete(DefaultKeychainService, id)
		} else {
			_ = os.Remove(encPath)
		}
		return SigningKeyInfo{}, "", fmt.Errorf("vault: append encrypted signing key audit event: %w", err)
	}
	return SigningKeyInfo{KeyID: id, PublicKeyHex: pubHex, CreatedAt: now}, backend, nil
}

// LoadEncryptedSigningKey loads the Ed25519 private key from OSKeychain or EncryptedKeyEnvelope.
func (v *Vault) LoadEncryptedSigningKey(keyID string, opts KeyStoreOptions) (ed25519.PrivateKey, SigningKeyInfo, error) {
	if v == nil || strings.TrimSpace(v.Root) == "" {
		return nil, SigningKeyInfo{}, errors.New("vault: uninitialized vault")
	}
	id, err := sanitizeKeyID(keyID)
	if err != nil {
		return nil, SigningKeyInfo{}, err
	}
	pubPath := filepath.Join(v.keysDir(), id+".pub.json")
	rawPub, err := os.ReadFile(pubPath)
	if err != nil {
		return nil, SigningKeyInfo{}, err
	}
	var pubMeta storedKeyPair
	if err := json.Unmarshal(rawPub, &pubMeta); err != nil {
		return nil, SigningKeyInfo{}, err
	}
	info := SigningKeyInfo{
		KeyID:        pubMeta.KeyID,
		PublicKeyHex: pubMeta.PublicKeyHex,
		CreatedAt:    pubMeta.CreatedAt,
	}

	if opts.Keychain != nil && opts.Keychain.Available() {
		if secret, kcErr := opts.Keychain.Get(DefaultKeychainService, id); kcErr == nil && len(secret) == ed25519.PrivateKeySize {
			return ed25519.PrivateKey(secret), info, nil
		}
	}

	rawEnv, err := os.ReadFile(v.encryptedKeyPath(id))
	if err != nil {
		return nil, SigningKeyInfo{}, err
	}
	var env EncryptedKeyEnvelope
	if err := json.Unmarshal(rawEnv, &env); err != nil {
		return nil, SigningKeyInfo{}, fmt.Errorf("vault: corrupt encrypted key envelope %q: %w", id, err)
	}
	if env.PublicKeyHex != pubMeta.PublicKeyHex {
		return nil, SigningKeyInfo{}, errors.New("vault: encrypted key envelope public key mismatch")
	}
	priv, err := openPrivateKeyEnvelope(env, opts.Passphrase, opts.Deriver)
	if err != nil {
		return nil, SigningKeyInfo{}, err
	}
	return priv, info, nil
}
