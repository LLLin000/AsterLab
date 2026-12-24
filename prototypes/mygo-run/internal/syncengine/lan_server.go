package syncengine

import (
	"context"
	"crypto/ed25519"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
)

const (
	lanMaxPairAttempts = 5
	lanMaxObjectBytes  = 512 << 20 // 512 MiB safety cap
	lanMaxPairBody     = 64 << 10  // 64 KiB
	lanDefaultPairTTL  = 5 * time.Minute
)

// LANHostOptions configures the Desktop HTTPS LAN Sync Host server.
type LANHostOptions struct {
	VaultRoot       string
	VaultName       string
	DeviceID        string
	ListenAddr      string // e.g. "0.0.0.0:0" or "127.0.0.1:0" for tests
	PreferredHostIP string // optional advertised IPv4 when listening on 0.0.0.0
	SignerPrivKey   ed25519.PrivateKey
	SignerKeyID     string
	OnVaultMutated  func()
	OnPeersChanged  func()
}

// LANHostServer serves a live local AsterLab Vault over cert-pinnable HTTPS so
// paired mobile/desktop peers can sync directly via LANRemoteStore without cloud relays.
type LANHostServer struct {
	vaultRoot       string
	vaultName       string
	deviceID        string
	listenAddr      string
	preferredHostIP string
	pubKeyHex       string
	signerPrivKey   ed25519.PrivateKey
	signerKeyID     string
	onVaultMutated  func()
	onPeersChanged  func()
	tlsID           *LANTLSIdentity

	mu                 sync.Mutex
	vaultMu            sync.Mutex
	digestCache        *DigestCache
	cachedManifest     *SyncManifest
	cachedManifestJSON []byte
	cachedManifestETag string
	manifestStatExists bool
	manifestStatSize   int64
	manifestStatModNS  int64
	manifestCachedAt   time.Time
	manifestDirty      bool
	running            bool
	listener           net.Listener
	server             *http.Server
	boundHost          string
	boundPort          int
	activeTicket       *LANPairingTicket
	failedPairAttempts int
	pairLocked         bool
	peers              []LANTrustedPeer
	lastPeerFlush      map[string]time.Time
}

// NewLANHostServer constructs a Desktop LAN Sync Host bound to opts.VaultRoot.
func NewLANHostServer(opts LANHostOptions) (*LANHostServer, error) {
	if strings.TrimSpace(opts.VaultRoot) == "" {
		return nil, errors.New("lan sync: VaultRoot is required")
	}
	absRoot, err := filepath.Abs(opts.VaultRoot)
	if err != nil {
		return nil, err
	}
	vaultName := strings.TrimSpace(opts.VaultName)
	if vaultName == "" {
		vaultName = filepath.Base(absRoot)
	}
	deviceID := strings.TrimSpace(opts.DeviceID)
	if deviceID == "" {
		deviceID = "desktop-host"
	}
	listenAddr := strings.TrimSpace(opts.ListenAddr)
	if listenAddr == "" {
		listenAddr = "0.0.0.0:0"
	}
	tlsID, err := GenerateOrLoadLANTLSCert(absRoot)
	if err != nil {
		return nil, err
	}
	peers, err := LoadLANTrustedPeers(absRoot)
	if err != nil {
		return nil, err
	}
	var pubKeyHex string
	var signerPrivKey ed25519.PrivateKey
	if len(opts.SignerPrivKey) == ed25519.PrivateKeySize {
		signerPrivKey = append(ed25519.PrivateKey(nil), opts.SignerPrivKey...)
		pub := signerPrivKey.Public().(ed25519.PublicKey)
		pubKeyHex = hex.EncodeToString(pub)
	}

	dc := NewDigestCache(absRoot)
	_ = dc.Load(absRoot)

	return &LANHostServer{
		vaultRoot:       absRoot,
		vaultName:       vaultName,
		deviceID:        deviceID,
		listenAddr:      listenAddr,
		preferredHostIP: strings.TrimSpace(opts.PreferredHostIP),
		pubKeyHex:       pubKeyHex,
		signerPrivKey:   signerPrivKey,
		signerKeyID:     strings.TrimSpace(opts.SignerKeyID),
		onVaultMutated:  opts.OnVaultMutated,
		onPeersChanged:  opts.OnPeersChanged,
		tlsID:           tlsID,
		digestCache:     dc,
		manifestDirty:   true,
		peers:           peers,
		lastPeerFlush:   map[string]time.Time{},
	}, nil
}

// Start binds the HTTPS listener and begins serving peer requests in the background.
func (s *LANHostServer) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return nil
	}

	rawLn, err := net.Listen("tcp", s.listenAddr)
	if err != nil {
		return fmt.Errorf("lan sync: listen %s: %w", s.listenAddr, err)
	}
	tlsCfg := &tls.Config{
		MinVersion:   tls.VersionTLS12,
		Certificates: []tls.Certificate{s.tlsID.TLSCert},
	}
	tlsLn := tls.NewListener(rawLn, tlsCfg)

	host, port := resolveAdvertisedHostPort(rawLn.Addr())
	if s.preferredHostIP != "" {
		if tcpAddr, ok := rawLn.Addr().(*net.TCPAddr); ok && (tcpAddr.IP == nil || tcpAddr.IP.IsUnspecified()) {
			if ip := net.ParseIP(s.preferredHostIP); ip != nil && ip.To4() != nil {
				host = ip.To4().String()
			}
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/lan/v1/info", s.handleInfo)
	mux.HandleFunc("/lan/v1/pair", s.handlePair)
	mux.HandleFunc("/lan/v1/object", s.handleObject)

	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	s.listener = tlsLn
	s.server = srv
	s.boundHost = host
	s.boundPort = port
	s.running = true

	go func() {
		err := srv.Serve(tlsLn)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.mu.Lock()
			s.running = false
			s.mu.Unlock()
		}
	}()
	return nil
}

// Stop gracefully shuts down the HTTPS listener.
func (s *LANHostServer) Stop(ctx context.Context) error {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return nil
	}
	srv := s.server
	ln := s.listener
	s.running = false
	s.server = nil
	s.listener = nil
	s.mu.Unlock()

	var err error
	if srv != nil {
		err = srv.Shutdown(ctx)
	}
	if ln != nil {
		_ = ln.Close()
	}
	if s.digestCache != nil {
		_ = s.digestCache.Save()
	}
	return err
}

// InvalidateManifestCache forces the next manifest request to re-marshal and
// re-sign the live manifest snapshot after an external mutation.
func (s *LANHostServer) InvalidateManifestCache() {
	s.vaultMu.Lock()
	s.manifestDirty = true
	s.vaultMu.Unlock()
}

// Running reports whether the LAN host HTTPS server is actively listening.
func (s *LANHostServer) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

// BoundPort returns the active TCP port bound by the listener, or 0 if stopped.
func (s *LANHostServer) BoundPort() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.boundPort
}

// SetPreferredHostIP updates the advertised host IPv4 used for ListenURL and pairing tickets.
func (s *LANHostServer) SetPreferredHostIP(ip string) {
	trimmed := strings.TrimSpace(ip)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.preferredHostIP = trimmed
	if trimmed != "" {
		if parsed := net.ParseIP(trimmed); parsed != nil && parsed.To4() != nil {
			s.boundHost = parsed.To4().String()
		}
	} else {
		s.boundHost = DetectPrimaryLANIPv4()
	}
	if s.running && s.boundPort > 0 && s.activeTicket != nil && !s.pairLocked && time.Now().UTC().Before(s.activeTicket.ExpiresAt) {
		code := s.activeTicket.Code
		uri := BuildPairingURI(s.boundHost, s.boundPort, s.tlsID.Fingerprint, s.pubKeyHex, code, s.vaultName)
		updated := *s.activeTicket
		updated.URI = uri
		updated.HostAddr = net.JoinHostPort(s.boundHost, fmt.Sprintf("%d", s.boundPort))
		s.activeTicket = &updated
	}
}

// ListenURL returns the advertised `https://<host>:<port>` URL for peers.
func (s *LANHostServer) ListenURL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.running || s.boundPort == 0 {
		return ""
	}
	return fmt.Sprintf("https://%s", net.JoinHostPort(s.boundHost, fmt.Sprintf("%d", s.boundPort)))
}

// TLSFingerprint returns the lowercase hex SHA-256 fingerprint of the host leaf cert.
func (s *LANHostServer) TLSFingerprint() string {
	return s.tlsID.Fingerprint
}

// GeneratePairingTicket creates a fresh single-use 6-digit pairing code and QR URI,
// replacing any previous ticket and resetting failed-attempt lockout state.
func (s *LANHostServer) GeneratePairingTicket(ttl time.Duration) (LANPairingTicket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.generatePairingTicketLocked(ttl)
}

func (s *LANHostServer) generatePairingTicketLocked(ttl time.Duration) (LANPairingTicket, error) {
	if ttl <= 0 {
		ttl = lanDefaultPairTTL
	}
	code, err := generatePairingCode()
	if err != nil {
		return LANPairingTicket{}, err
	}

	host := s.boundHost
	port := s.boundPort
	if host == "" {
		if s.preferredHostIP != "" {
			host = s.preferredHostIP
		} else {
			host = DetectPrimaryLANIPv4()
		}
	}
	if port == 0 {
		return LANPairingTicket{}, errors.New("lan sync: server must be started before generating a pairing ticket")
	}

	uri := BuildPairingURI(host, port, s.tlsID.Fingerprint, s.pubKeyHex, code, s.vaultName)
	ticket := LANPairingTicket{
		Code:           code,
		URI:            uri,
		HostAddr:       net.JoinHostPort(host, fmt.Sprintf("%d", port)),
		TLSFingerprint: s.tlsID.Fingerprint,
		PubKeyHex:      s.pubKeyHex,
		ExpiresAt:      time.Now().UTC().Add(ttl),
		VaultName:      s.vaultName,
	}
	s.activeTicket = &ticket
	s.failedPairAttempts = 0
	s.pairLocked = false
	return ticket, nil
}

// CurrentPairingTicket returns the active unexpired, unconsumed pairing ticket, if any.
func (s *LANHostServer) CurrentPairingTicket() (LANPairingTicket, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeTicket == nil || s.pairLocked || time.Now().UTC().After(s.activeTicket.ExpiresAt) {
		return LANPairingTicket{}, false
	}
	return *s.activeTicket, true
}

// TrustedPeers returns a snapshot copy of all paired peer devices.
func (s *LANHostServer) TrustedPeers() []LANTrustedPeer {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]LANTrustedPeer, len(s.peers))
	copy(out, s.peers)
	return out
}

// RevokePeer removes a trusted peer by deviceID and persists `.asterlab/lan_peers.json`.
func (s *LANHostServer) RevokePeer(deviceID string) error {
	deviceID = strings.TrimSpace(deviceID)
	if deviceID == "" {
		return errors.New("lan sync: deviceID is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i, p := range s.peers {
		if p.DeviceID == deviceID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("lan sync: peer %q not found", deviceID)
	}
	updated := make([]LANTrustedPeer, 0, len(s.peers)-1)
	updated = append(updated, s.peers[:idx]...)
	updated = append(updated, s.peers[idx+1:]...)
	if err := SaveLANTrustedPeers(s.vaultRoot, updated); err != nil {
		return err
	}
	s.peers = updated
	// Keep the host pairing ticket/QR alive when revoking a single peer; auto-refresh if expired or missing.
	if s.running && s.boundPort > 0 && (s.activeTicket == nil || s.pairLocked || time.Now().UTC().After(s.activeTicket.ExpiresAt)) {
		_, _ = s.generatePairingTicketLocked(lanDefaultPairTTL)
	}
	return nil
}

func (s *LANHostServer) handleInfo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.mu.Lock()
	pairingActive := s.activeTicket != nil && !s.pairLocked && time.Now().UTC().Before(s.activeTicket.ExpiresAt)
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, LANHostInfo{
		VaultName:       s.vaultName,
		DeviceID:        s.deviceID,
		TLSFingerprint:  s.tlsID.Fingerprint,
		PubKeyHex:       s.pubKeyHex,
		PairingActive:   pairingActive,
		ProtocolVersion: LANProtocolVersion,
	})
}

func (s *LANHostServer) handlePair(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req LANPairRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, lanMaxPairBody))
	if err := dec.Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON pairing request")
		return
	}
	req.Code = strings.TrimSpace(req.Code)
	req.DeviceID = strings.TrimSpace(req.DeviceID)
	req.DeviceName = strings.TrimSpace(req.DeviceName)
	req.PublicKeyHex = strings.ToLower(strings.TrimSpace(req.PublicKeyHex))
	if req.DeviceID == "" {
		writeJSONError(w, http.StatusBadRequest, "deviceId is required")
		return
	}
	if req.DeviceName == "" {
		req.DeviceName = req.DeviceID
	}

	s.mu.Lock()

	if s.pairLocked {
		s.mu.Unlock()
		writeJSONError(w, http.StatusTooManyRequests, "pairing locked after too many failed attempts")
		return
	}
	if s.activeTicket == nil || time.Now().UTC().After(s.activeTicket.ExpiresAt) {
		s.mu.Unlock()
		writeJSONError(w, http.StatusForbidden, "no active pairing code")
		return
	}
	if subtle.ConstantTimeCompare([]byte(req.Code), []byte(s.activeTicket.Code)) != 1 {
		s.failedPairAttempts++
		if s.failedPairAttempts >= lanMaxPairAttempts {
			s.pairLocked = true
			s.activeTicket = nil
			s.mu.Unlock()
			writeJSONError(w, http.StatusTooManyRequests, "pairing locked after too many failed attempts")
			return
		}
		attempts := s.failedPairAttempts
		s.mu.Unlock()
		writeJSONError(w, http.StatusUnauthorized, fmt.Sprintf("invalid pairing code (%d/%d attempts)", attempts, lanMaxPairAttempts))
		return
	}

	// Single-use ticket: consume immediately upon match.
	s.activeTicket = nil
	s.failedPairAttempts = 0

	token, err := generateBearerToken()
	if err != nil {
		s.mu.Unlock()
		writeJSONError(w, http.StatusInternalServerError, "failed to generate peer token")
		return
	}
	nowStr := time.Now().UTC().Format(time.RFC3339)
	peer := LANTrustedPeer{
		DeviceID:     req.DeviceID,
		DeviceName:   req.DeviceName,
		PublicKeyHex: req.PublicKeyHex,
		TokenHash:    hashBearerToken(token),
		PairedAt:     nowStr,
	}

	updated := make([]LANTrustedPeer, 0, len(s.peers)+1)
	replaced := false
	for _, existing := range s.peers {
		if existing.DeviceID == req.DeviceID {
			updated = append(updated, peer)
			replaced = true
		} else {
			updated = append(updated, existing)
		}
	}
	if !replaced {
		updated = append(updated, peer)
	}
	if err := SaveLANTrustedPeers(s.vaultRoot, updated); err != nil {
		s.mu.Unlock()
		writeJSONError(w, http.StatusInternalServerError, "failed to persist trusted peer")
		return
	}
	s.peers = updated
	onPeersChanged := s.onPeersChanged
	onVaultMutated := s.onVaultMutated
	s.mu.Unlock()

	if onPeersChanged != nil {
		onPeersChanged()
	} else if onVaultMutated != nil {
		onVaultMutated()
	}

	writeJSON(w, http.StatusOK, LANPairResponse{
		BearerToken:    token,
		HostDeviceID:   s.deviceID,
		HostPubKeyHex:  s.pubKeyHex,
		HostVaultName:  s.vaultName,
		TLSFingerprint: s.tlsID.Fingerprint,
	})
}

func (s *LANHostServer) handleObject(w http.ResponseWriter, r *http.Request) {
	peerID, ok := s.authenticateRequest(r)
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "invalid or missing bearer token")
		return
	}

	rawPath := r.URL.Query().Get("path")
	normPath, err := NormalizeVaultPath(rawPath)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("invalid path: %v", err))
		return
	}
	if isLANPrivateOrForbiddenPath(normPath) {
		writeJSONError(w, http.StatusForbidden, "access to private or local-only path is forbidden")
		return
	}

	switch r.Method {
	case http.MethodGet:
		s.handleObjectGet(w, r, normPath)
	case http.MethodPut:
		mutated := s.handleObjectPut(w, r, normPath)
		if mutated {
			s.touchPeerLastSync(peerID, true)
			if s.onVaultMutated != nil {
				s.onVaultMutated()
			}
		}
	case http.MethodDelete:
		mutated := s.handleObjectDelete(w, normPath)
		if mutated {
			s.touchPeerLastSync(peerID, true)
			if s.onVaultMutated != nil {
				s.onVaultMutated()
			}
		}
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *LANHostServer) handleObjectGet(w http.ResponseWriter, r *http.Request, normPath string) {
	if normPath == ManifestRelPath {
		s.vaultMu.Lock()
		data, etag, err := s.buildLiveManifestWithETagLocked()
		s.vaultMu.Unlock()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("failed to build live manifest: %v", err))
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("ETag", etag)
		if etagMatchesIfNoneMatch(r.Header.Get("If-None-Match"), etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
		return
	}

	absPath, err := s.safeVaultAbsPath(normPath)
	if err != nil {
		writeJSONError(w, http.StatusForbidden, err.Error())
		return
	}
	data, err := os.ReadFile(absPath)
	if errors.Is(err, os.ErrNotExist) {
		writeJSONError(w, http.StatusNotFound, "object not found")
		return
	}
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to read object")
		return
	}
	sha := SHA256Bytes(data)
	ct := mime.TypeByExtension(strings.ToLower(path.Ext(normPath)))
	if ct == "" {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("ETag", formatSHA256ETag(sha))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *LANHostServer) handleObjectPut(w http.ResponseWriter, r *http.Request, normPath string) bool {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, lanMaxObjectBytes))
	if err != nil {
		writeJSONError(w, http.StatusRequestEntityTooLarge, "object exceeds maximum allowed size")
		return false
	}

	s.vaultMu.Lock()
	defer s.vaultMu.Unlock()

	absPath, err := s.safeVaultAbsPath(normPath)
	if err != nil {
		writeJSONError(w, http.StatusForbidden, err.Error())
		return false
	}

	var existingBytes []byte
	var hasExisting bool
	if cur, rErr := os.ReadFile(absPath); rErr == nil {
		existingBytes = cur
		hasExisting = true
	} else if !errors.Is(rErr, os.ErrNotExist) {
		writeJSONError(w, http.StatusInternalServerError, "failed to inspect existing object")
		return false
	}

	// Enforce WORM immutability for seals and frozen plan snapshots.
	if hasExisting && isLANImmutableWORMPath(normPath) {
		if SHA256Bytes(existingBytes) != SHA256Bytes(body) {
			writeJSONError(w, http.StatusConflict, "immutable WORM resource cannot be overwritten with different content")
			return false
		}
		w.Header().Set("ETag", formatSHA256ETag(SHA256Bytes(existingBytes)))
		w.WriteHeader(http.StatusOK)
		return false
	}

	// Enforce conditional If-Match check.
	if ifMatch := strings.TrimSpace(r.Header.Get("If-Match")); ifMatch != "" {
		if !hasExisting {
			writeJSONError(w, http.StatusPreconditionFailed, "If-Match precondition failed: object does not exist")
			return false
		}
		want := parseETagSHA256(ifMatch)
		got := SHA256Bytes(existingBytes)
		if !strings.EqualFold(want, got) && strings.Trim(ifMatch, `"`) != strings.Trim(formatSHA256ETag(got), `"`) {
			writeJSONError(w, http.StatusPreconditionFailed, "If-Match precondition failed")
			return false
		}
	}

	writeData := body
	if normPath == PantryLedgerRelPath && hasExisting {
		merged, _, mErr := MergePantryJSONL(existingBytes, body)
		if mErr != nil {
			writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("invalid pantry.jsonl merge payload: %v", mErr))
			return false
		}
		writeData = merged
	}
	if normPath == ManifestRelPath {
		if _, pErr := ParseManifest(writeData); pErr != nil {
			writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("invalid sync manifest JSON: %v", pErr))
			return false
		}
	}

	if err := asterdoc.WriteFileAtomic(absPath, writeData); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to write object")
		return false
	}
	if s.digestCache != nil {
		s.digestCache.Invalidate(normPath)
	}
	s.manifestDirty = true
	if normPath == ManifestRelPath {
		s.cachedManifest = nil
		s.cachedManifestJSON = nil
		s.cachedManifestETag = ""
	}
	newSHA := SHA256Bytes(writeData)
	w.Header().Set("ETag", formatSHA256ETag(newSHA))
	w.WriteHeader(http.StatusOK)
	return normPath != ManifestRelPath
}

func (s *LANHostServer) handleObjectDelete(w http.ResponseWriter, normPath string) bool {
	if isLANImmutableWORMPath(normPath) {
		writeJSONError(w, http.StatusConflict, "immutable WORM resource cannot be deleted")
		return false
	}
	if normPath == ManifestRelPath {
		writeJSONError(w, http.StatusForbidden, "sync manifest cannot be deleted")
		return false
	}

	s.vaultMu.Lock()
	defer s.vaultMu.Unlock()

	absPath, err := s.safeVaultAbsPath(normPath)
	if err != nil {
		writeJSONError(w, http.StatusForbidden, err.Error())
		return false
	}
	if err := os.Remove(absPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeJSONError(w, http.StatusNotFound, "object not found")
			return false
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to delete object")
		return false
	}
	if s.digestCache != nil {
		s.digestCache.Invalidate(normPath)
	}
	s.manifestDirty = true
	w.WriteHeader(http.StatusNoContent)
	return true
}

// buildLiveManifestLocked scans the Desktop Host's live Vault and reconciles it
// with the persisted `.asterlab/sync-manifest.json`, bumping revisions for any
// local edits or deletions so peers immediately observe the latest state.
func (s *LANHostServer) buildLiveManifestLocked() ([]byte, error) {
	out, _, err := s.buildLiveManifestWithETagLocked()
	return out, err
}

func (s *LANHostServer) buildLiveManifestWithETagLocked() ([]byte, string, error) {
	manifestPath := filepath.Join(s.vaultRoot, filepath.FromSlash(ManifestRelPath))
	var manifest *SyncManifest
	statInfo, statErr := os.Stat(manifestPath)
	statExists := statErr == nil
	var statSize, statModNS int64
	if statExists {
		statSize = statInfo.Size()
		statModNS = statInfo.ModTime().UnixNano()
	}

	manifestDiskChanged := statExists != s.manifestStatExists ||
		(statExists && (statSize != s.manifestStatSize || statModNS != s.manifestStatModNS))

	if s.cachedManifest != nil && !manifestDiskChanged {
		manifest = s.cachedManifest
	} else {
		if statExists {
			if raw, err := os.ReadFile(manifestPath); err == nil {
				if parsed, pErr := ParseManifest(raw); pErr == nil {
					manifest = parsed
				}
			}
		}
		if manifest == nil {
			manifest = NewSyncManifest(s.deviceID)
		}
		s.cachedManifest = manifest
		s.manifestStatExists = statExists
		s.manifestStatSize = statSize
		s.manifestStatModNS = statModNS
		s.manifestDirty = true
	}

	liveFiles := make(map[string]struct{}, len(manifest.Entries))
	dirty := false
	cleanRoot := filepath.Clean(s.vaultRoot)
	rootPrefix := cleanRoot + string(os.PathSeparator)

	walkErr := filepath.WalkDir(s.vaultRoot, func(p string, d fs.DirEntry, wErr error) error {
		if wErr != nil {
			return wErr
		}
		if p == s.vaultRoot {
			return nil
		}
		var relSlash string
		if strings.HasPrefix(p, rootPrefix) {
			relSlash = filepath.ToSlash(p[len(rootPrefix):])
		} else {
			rel, rErr := filepath.Rel(s.vaultRoot, p)
			if rErr != nil {
				return nil
			}
			relSlash = filepath.ToSlash(rel)
		}
		if d.IsDir() {
			if IsSyncIgnored(relSlash + "/") {
				return filepath.SkipDir
			}
			return nil
		}
		if IsSyncIgnored(relSlash) || IsConflictCopyPath(relSlash) || isLANPrivateOrForbiddenPath(relSlash) {
			return nil
		}
		normPath, nErr := NormalizeVaultPath(relSlash)
		if nErr != nil {
			return nil
		}
		info, iErr := d.Info()
		if iErr != nil {
			return iErr
		}
		var sum string
		var size int64
		var sErr error
		if s.digestCache != nil {
			sum, size, sErr = s.digestCache.HashFile(p, normPath, info)
		} else {
			sum, size, sErr = SHA256File(p)
		}
		if sErr != nil {
			return sErr
		}
		liveFiles[normPath] = struct{}{}

		prev, hadPrev := manifest.Entries[normPath]
		if !hadPrev || prev.Deleted || prev.SHA256 != sum || prev.Size != size {
			entry := ManifestEntry{
				RelPath:    normPath,
				SHA256:     sum,
				Size:       size,
				Revision:   prev.Revision + 1,
				ModTimeUTC: info.ModTime().UTC().Format(time.RFC3339),
				DeviceID:   s.deviceID,
			}
			if IsAssetPath(normPath) {
				// Live Desktop asset lives directly at normPath unless a content-addressed original already exists.
				origPath := CanonicalOriginalPath(sum, normPath)
				if _, oErr := os.Stat(filepath.Join(s.vaultRoot, filepath.FromSlash(origPath))); oErr == nil {
					entry.OriginalAssetPath = origPath
				} else {
					entry.OriginalAssetPath = normPath
				}
			}
			manifest.Entries[normPath] = entry
			dirty = true
		}
		return nil
	})
	if walkErr != nil {
		return nil, "", walkErr
	}

	if s.digestCache != nil {
		s.digestCache.Prune(liveFiles)
		s.digestCache.SaveDebounced()
	}

	// Mark entries missing from disk as deleted, unless backed by a content-addressed original.
	for normPath, prev := range manifest.Entries {
		if prev.Deleted || IsSyncIgnored(normPath) || isLANPrivateOrForbiddenPath(normPath) {
			continue
		}
		if _, alive := liveFiles[normPath]; alive {
			continue
		}
		if IsAssetPath(normPath) && prev.OriginalAssetPath != "" && prev.OriginalAssetPath != normPath {
			if _, oErr := os.Stat(filepath.Join(s.vaultRoot, filepath.FromSlash(prev.OriginalAssetPath))); oErr == nil {
				continue
			}
		}
		manifest.Entries[normPath] = ManifestEntry{
			RelPath:  normPath,
			SHA256:   "",
			Size:     0,
			Revision: prev.Revision + 1,
			Deleted:  true,
			DeviceID: s.deviceID,
		}
		dirty = true
	}

	needSign := len(s.signerPrivKey) == ed25519.PrivateKeySize && (dirty || strings.TrimSpace(manifest.SignatureHex) == "")
	if !dirty && !needSign && !s.manifestDirty && len(s.cachedManifestJSON) > 0 && s.cachedManifestETag != "" {
		return s.cachedManifestJSON, s.cachedManifestETag, nil
	}

	if dirty {
		manifest.VaultRevision++
		manifest.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		manifest.UpdatedByDevice = s.deviceID
	}
	if needSign {
		signerKeyID := strings.TrimSpace(s.signerKeyID)
		if signerKeyID == "" {
			signerKeyID = strings.TrimSpace(s.deviceID)
		}
		if err := SignManifest(manifest, signerKeyID, s.signerPrivKey); err != nil {
			return nil, "", err
		}
	}
	out, mErr := MarshalManifest(manifest)
	if mErr != nil {
		return nil, "", mErr
	}
	if dirty || needSign {
		if err := asterdoc.WriteFileAtomic(manifestPath, out); err != nil {
			return nil, "", err
		}
		if st, stErr := os.Stat(manifestPath); stErr == nil {
			s.manifestStatExists = true
			s.manifestStatSize = st.Size()
			s.manifestStatModNS = st.ModTime().UnixNano()
		}
	}
	etag := formatSHA256ETag(SHA256Bytes(out))
	s.cachedManifest = manifest
	s.cachedManifestJSON = out
	s.cachedManifestETag = etag
	s.manifestCachedAt = time.Now().UTC()
	s.manifestDirty = false
	return out, etag, nil
}

func etagMatchesIfNoneMatch(headerVal, etag string) bool {
	headerVal = strings.TrimSpace(headerVal)
	if headerVal == "" || etag == "" {
		return false
	}
	if headerVal == "*" {
		return true
	}
	wantSHA := parseETagSHA256(etag)
	for _, part := range strings.Split(headerVal, ",") {
		cand := strings.TrimSpace(part)
		if cand == "" {
			continue
		}
		if cand == etag || strings.TrimPrefix(cand, "W/") == etag {
			return true
		}
		if wantSHA != "" && strings.EqualFold(parseETagSHA256(cand), wantSHA) {
			return true
		}
	}
	return false
}

func (s *LANHostServer) authenticateRequest(r *http.Request) (string, bool) {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(auth) < 7 || !strings.EqualFold(auth[:7], "Bearer ") {
		return "", false
	}
	token := strings.TrimSpace(auth[7:])
	if token == "" {
		return "", false
	}
	wantHash := hashBearerToken(token)

	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.peers {
		if constantTimeEqualHex(p.TokenHash, wantHash) {
			return p.DeviceID, true
		}
	}
	return "", false
}

func (s *LANHostServer) touchPeerLastSync(deviceID string, force bool) {
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !force {
		if prev, ok := s.lastPeerFlush[deviceID]; ok && now.Sub(prev) < 30*time.Second {
			return
		}
	}
	for i := range s.peers {
		if s.peers[i].DeviceID == deviceID {
			s.peers[i].LastSyncAt = now.Format(time.RFC3339)
			s.lastPeerFlush[deviceID] = now
			_ = SaveLANTrustedPeers(s.vaultRoot, s.peers)
			return
		}
	}
}

func (s *LANHostServer) safeVaultAbsPath(normPath string) (string, error) {
	cleanRoot := filepath.Clean(s.vaultRoot)
	candidate := filepath.Clean(filepath.Join(cleanRoot, filepath.FromSlash(normPath)))
	prefix := cleanRoot + string(os.PathSeparator)
	if !strings.HasPrefix(candidate, prefix) {
		return "", errors.New("path escapes vault root")
	}
	if realRoot, err := filepath.EvalSymlinks(cleanRoot); err == nil {
		if realCand, cErr := filepath.EvalSymlinks(candidate); cErr == nil {
			realPrefix := filepath.Clean(realRoot) + string(os.PathSeparator)
			if !strings.HasPrefix(filepath.Clean(realCand), realPrefix) {
				return "", errors.New("symlink escapes vault root")
			}
		}
	}
	return candidate, nil
}

func resolveAdvertisedHostPort(addr net.Addr) (string, int) {
	tcpAddr, ok := addr.(*net.TCPAddr)
	if !ok {
		return DetectPrimaryLANIPv4(), 0
	}
	ip := tcpAddr.IP
	if ip == nil || ip.IsUnspecified() {
		return DetectPrimaryLANIPv4(), tcpAddr.Port
	}
	return ip.String(), tcpAddr.Port
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
