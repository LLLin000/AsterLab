package syncengine

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
)

const (
	LANTLSCertRelPath  = ".asterlab/lan_tls.cert.pem"
	LANTLSKeyRelPath   = ".asterlab/lan_tls.key.pem"
	LANPeersRelPath    = ".asterlab/lan_peers.json"
	LANPairingScheme   = "asterlab-lan"
	LANProtocolVersion = 1
)

var (
	// ErrLANForbidden indicates the LAN host refused access to a private or protected path (HTTP 403).
	ErrLANForbidden = errors.New("lan sync: forbidden path or pairing denied")
	// ErrLANConflict indicates the LAN host rejected mutation of an immutable WORM resource (HTTP 409).
	ErrLANConflict = errors.New("lan sync: conflict with immutable resource")
)

// LANTrustedPeer records a paired peer device persisted on the Desktop host.
// Only the SHA-256 hash of the bearer token is stored on disk — never plaintext.
type LANTrustedPeer struct {
	DeviceID     string `json:"deviceId"`
	DeviceName   string `json:"deviceName"`
	PublicKeyHex string `json:"publicKeyHex"`
	TokenHash    string `json:"tokenHash"`
	PairedAt     string `json:"pairedAt"`
	LastSyncAt   string `json:"lastSyncAt,omitempty"`
}

// LANPeerClientConfig configures a cert-pinned LANRemoteStore client after pairing.
type LANPeerClientConfig struct {
	BaseURL        string `json:"baseUrl"`
	TLSFingerprint string `json:"tlsFingerprint"`
	BearerToken    string `json:"-"`
	HostDeviceID   string `json:"hostDeviceId"`
	HostPubKeyHex  string `json:"hostPubKeyHex"`
	HostVaultName  string `json:"hostVaultName"`
	LocalDeviceID  string `json:"localDeviceId"`
}

// LANPairingTicket represents an active single-use 6-digit pairing code and QR URI.
type LANPairingTicket struct {
	Code           string    `json:"code"`
	URI            string    `json:"uri"`
	HostAddr       string    `json:"hostAddr"`
	TLSFingerprint string    `json:"tlsFingerprint"`
	PubKeyHex      string    `json:"pubKeyHex"`
	ExpiresAt      time.Time `json:"expiresAt"`
	VaultName      string    `json:"vaultName"`
}

// LANTLSIdentity holds the self-signed ECDSA P-256 certificate identity for the LAN host.
type LANTLSIdentity struct {
	TLSCert     tls.Certificate
	CertDER     []byte
	Fingerprint string // lowercase hex SHA-256 of leaf DER cert
	CertPath    string
	KeyPath     string
}

// LANHostInfo is the minimal public payload served by `GET /lan/v1/info`.
type LANHostInfo struct {
	VaultName       string `json:"vaultName"`
	DeviceID        string `json:"deviceId"`
	TLSFingerprint  string `json:"tlsFingerprint"`
	PubKeyHex       string `json:"pubKeyHex,omitempty"`
	PairingActive   bool   `json:"pairingActive"`
	ProtocolVersion int    `json:"protocolVersion"`
}

// LANPairRequest is sent to `POST /lan/v1/pair`.
type LANPairRequest struct {
	Code         string `json:"code"`
	DeviceID     string `json:"deviceId"`
	DeviceName   string `json:"deviceName"`
	PublicKeyHex string `json:"publicKeyHex,omitempty"`
}

// LANPairResponse is returned by `POST /lan/v1/pair` upon valid 6-digit pairing.
type LANPairResponse struct {
	BearerToken    string `json:"bearerToken"`
	HostDeviceID   string `json:"hostDeviceId"`
	HostPubKeyHex  string `json:"hostPubKeyHex,omitempty"`
	HostVaultName  string `json:"hostVaultName"`
	TLSFingerprint string `json:"tlsFingerprint"`
}

// GenerateOrLoadLANTLSCert loads an existing valid ECDSA P-256 self-signed LAN TLS
// certificate from `.asterlab/lan_tls.{cert,key}.pem`, or generates and persists a
// new one covering localhost and detected local LAN IPv4 addresses.
func GenerateOrLoadLANTLSCert(vaultRoot string) (*LANTLSIdentity, error) {
	if strings.TrimSpace(vaultRoot) == "" {
		return nil, errors.New("lan sync: vaultRoot is required")
	}
	certPath := filepath.Join(vaultRoot, filepath.FromSlash(LANTLSCertRelPath))
	keyPath := filepath.Join(vaultRoot, filepath.FromSlash(LANTLSKeyRelPath))

	if id, err := loadExistingLANTLSCert(certPath, keyPath); err == nil {
		return id, nil
	}

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("lan sync: generate ECDSA key: %w", err)
	}
	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return nil, fmt.Errorf("lan sync: generate cert serial: %w", err)
	}

	ips := []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")}
	seenIP := map[string]bool{"127.0.0.1": true, "::1": true}
	for _, ip := range detectLocalIPv4s() {
		s := ip.String()
		if !seenIP[s] {
			seenIP[s] = true
			ips = append(ips, ip)
		}
	}

	now := time.Now().UTC()
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   "AsterLab LAN Sync Host",
			Organization: []string{"AsterLab"},
		},
		NotBefore:             now.Add(-1 * time.Hour),
		NotAfter:              now.AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"localhost"},
		IPAddresses:           ips,
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		return nil, fmt.Errorf("lan sync: create self-signed cert: %w", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return nil, fmt.Errorf("lan sync: marshal EC private key: %w", err)
	}

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})

	if err := os.MkdirAll(filepath.Dir(certPath), 0o700); err != nil {
		return nil, err
	}
	if err := asterdoc.WriteFileAtomic(certPath, certPEM); err != nil {
		return nil, fmt.Errorf("lan sync: write cert: %w", err)
	}
	if err := writeFileAtomicMode(keyPath, keyPEM, 0o600); err != nil {
		return nil, fmt.Errorf("lan sync: write key: %w", err)
	}

	tlsCert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, err
	}
	return &LANTLSIdentity{
		TLSCert:     tlsCert,
		CertDER:     der,
		Fingerprint: SHA256Bytes(der),
		CertPath:    certPath,
		KeyPath:     keyPath,
	}, nil
}

func loadExistingLANTLSCert(certPath, keyPath string) (*LANTLSIdentity, error) {
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return nil, err
	}
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, err
	}
	tlsCert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, err
	}
	if len(tlsCert.Certificate) == 0 {
		return nil, errors.New("empty certificate chain")
	}
	leaf, err := x509.ParseCertificate(tlsCert.Certificate[0])
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	if now.After(leaf.NotAfter.Add(-24 * time.Hour)) {
		return nil, errors.New("certificate expired or expiring")
	}
	return &LANTLSIdentity{
		TLSCert:     tlsCert,
		CertDER:     leaf.Raw,
		Fingerprint: SHA256Bytes(leaf.Raw),
		CertPath:    certPath,
		KeyPath:     keyPath,
	}, nil
}

// BuildPairingURI constructs a canonical `asterlab-lan://pair?...` URI for QR encoding.
func BuildPairingURI(host string, port int, tlsFP, pubKeyHex, code, vaultName string) string {
	q := url.Values{}
	q.Set("host", strings.TrimSpace(host))
	q.Set("port", strconv.Itoa(port))
	q.Set("fp", strings.ToLower(strings.TrimSpace(tlsFP)))
	if strings.TrimSpace(pubKeyHex) != "" {
		q.Set("pub", strings.ToLower(strings.TrimSpace(pubKeyHex)))
	}
	q.Set("code", strings.TrimSpace(code))
	if strings.TrimSpace(vaultName) != "" {
		q.Set("vault", strings.TrimSpace(vaultName))
	}
	u := url.URL{
		Scheme:   LANPairingScheme,
		Host:     "pair",
		RawQuery: q.Encode(),
	}
	return u.String()
}

// ParsePairingURI parses and validates an `asterlab-lan://pair?...` pairing URI.
func ParsePairingURI(raw string) (host string, port int, tlsFP, pubKeyHex, code, vaultName string, err error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", 0, "", "", "", "", fmt.Errorf("lan sync: invalid pairing URI: %w", err)
	}
	if !strings.EqualFold(u.Scheme, LANPairingScheme) {
		return "", 0, "", "", "", "", fmt.Errorf("lan sync: unsupported pairing URI scheme %q", u.Scheme)
	}
	if !strings.EqualFold(u.Host, "pair") {
		return "", 0, "", "", "", "", fmt.Errorf("lan sync: unsupported pairing URI action %q", u.Host)
	}
	q := u.Query()
	host = strings.TrimSpace(q.Get("host"))
	if host == "" {
		return "", 0, "", "", "", "", errors.New("lan sync: pairing URI missing host")
	}
	portStr := strings.TrimSpace(q.Get("port"))
	port, err = strconv.Atoi(portStr)
	if err != nil || port <= 0 || port > 65535 {
		return "", 0, "", "", "", "", fmt.Errorf("lan sync: pairing URI invalid port %q", portStr)
	}
	tlsFP = strings.ToLower(strings.TrimSpace(q.Get("fp")))
	if tlsFP != "" && !isValidSHA256Hex(tlsFP) {
		return "", 0, "", "", "", "", errors.New("lan sync: pairing URI invalid TLS fingerprint")
	}
	pubKeyHex = strings.ToLower(strings.TrimSpace(q.Get("pub")))
	if pubKeyHex != "" && !isValidSHA256Hex(pubKeyHex) {
		return "", 0, "", "", "", "", errors.New("lan sync: pairing URI invalid Ed25519 public key hex")
	}
	code = strings.TrimSpace(q.Get("code"))
	if !isSixDigitCode(code) {
		return "", 0, "", "", "", "", errors.New("lan sync: pairing URI code must be 6 digits")
	}
	vaultName = strings.TrimSpace(q.Get("vault"))
	return host, port, tlsFP, pubKeyHex, code, vaultName, nil
}

// LoadLANTrustedPeers reads `.asterlab/lan_peers.json`, returning an empty slice if absent.
func LoadLANTrustedPeers(vaultRoot string) ([]LANTrustedPeer, error) {
	p := filepath.Join(vaultRoot, filepath.FromSlash(LANPeersRelPath))
	raw, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return []LANTrustedPeer{}, nil
	}
	if err != nil {
		return nil, err
	}
	var peers []LANTrustedPeer
	if err := json.Unmarshal(raw, &peers); err != nil {
		return nil, err
	}
	if peers == nil {
		peers = []LANTrustedPeer{}
	}
	return peers, nil
}

// SaveLANTrustedPeers atomically writes `.asterlab/lan_peers.json` with mode 0600.
func SaveLANTrustedPeers(vaultRoot string, peers []LANTrustedPeer) error {
	if peers == nil {
		peers = []LANTrustedPeer{}
	}
	data, err := json.MarshalIndent(peers, "", "  ")
	if err != nil {
		return err
	}
	p := filepath.Join(vaultRoot, filepath.FromSlash(LANPeersRelPath))
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	return writeFileAtomicMode(p, data, 0o600)
}

// LANAdapterCandidate describes a selectable local IPv4 network interface for the LAN host.
type LANAdapterCandidate struct {
	Name      string `json:"name"`
	IP        string `json:"ip"`
	Preferred bool   `json:"preferred,omitempty"`
}

type rawLANAdapter struct {
	name string
	ip   net.IP
}

var virtualAdapterTokens = []string{
	"mihomo", "clash", "sing-box", "singbox", "meta", "v2ray", "surge",
	"flclash", "nekoray", "wireguard", "wg", "wintun", "tun", "tap", "utun",
	"virtualbox", "vbox", "vmware", "vmnet", "hyper-v", "vethernet",
	"docker", "wsl", "tailscale", "zerotier", "hamachi", "loopback",
	"radmin", "npcap", "bridge", "virbr",
}

var dockerOrVirtualAdapterTokens = []string{
	"docker", "br-", "veth", "wsl", "vbox", "virtual", "hyper-v",
	"vethernet", "vmnet", "tun", "tap",
}

func looksLikeDockerOrVirtualName(name string) bool {
	low := strings.ToLower(strings.TrimSpace(name))
	for _, tok := range dockerOrVirtualAdapterTokens {
		if strings.Contains(low, tok) {
			return true
		}
	}
	return false
}

func isVirtualLANAdapterName(name string) bool {
	low := strings.ToLower(strings.TrimSpace(name))
	for _, tok := range virtualAdapterTokens {
		if strings.Contains(low, tok) {
			return true
		}
	}
	return looksLikeDockerOrVirtualName(name)
}

func isVirtualLANAdapter(name string, ip4 net.IP) bool {
	if isVirtualLANAdapterName(name) {
		return true
	}
	if ip4 != nil {
		// RFC 2544 benchmark / proxy fake-IP range (Clash, Mihomo, sing-box, Surge, Shadowrocket).
		if ip4[0] == 198 && (ip4[1] == 18 || ip4[1] == 19) {
			return true
		}
		// VirtualBox Host-Only default subnet.
		if ip4[0] == 192 && ip4[1] == 168 && ip4[2] == 56 {
			return true
		}
		// Carrier-grade NAT (Tailscale / Clash Meta / ZeroTier overlay).
		if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
			return true
		}
		// Link-local subnet.
		if ip4[0] == 169 && ip4[1] == 254 {
			return true
		}
		// Only treat 172.17.0.0/16 as Docker when the adapter name looks virtual;
		// many campus/enterprise Wi-Fi networks legitimately assign 172.17.x.x.
		if ip4[0] == 172 && ip4[1] == 17 && looksLikeDockerOrVirtualName(name) {
			return true
		}
	}
	return false
}

func isProxyFakeOrLinkLocalIPv4(ip4 net.IP) bool {
	if ip4 == nil {
		return false
	}
	// RFC 2544 benchmark / proxy fake-IP range (198.18.0.0/15).
	if ip4[0] == 198 && (ip4[1] == 18 || ip4[1] == 19) {
		return true
	}
	// Link-local (169.254.0.0/16).
	if ip4[0] == 169 && ip4[1] == 254 {
		return true
	}
	return false
}

func isPreferredPhysicalAdapterName(name string) bool {
	if isVirtualLANAdapterName(name) {
		return false
	}
	low := strings.ToLower(strings.TrimSpace(name))
	for _, tok := range []string{"wi-fi", "wifi", "wlan", "en0", "en1", "ethernet", "以太网", "eth", "enp", "wlp", "无线"} {
		if strings.Contains(low, tok) {
			return true
		}
	}
	return false
}

func isClearPhysicalNICName(name string) bool {
	if isVirtualLANAdapterName(name) {
		return false
	}
	low := strings.ToLower(strings.TrimSpace(name))
	for _, tok := range []string{"wlan", "wi-fi", "wifi", "ethernet", "以太网", "en0", "eth0", "无线"} {
		if strings.Contains(low, tok) {
			return true
		}
	}
	return false
}

func rankLANIPv4Candidates(raw []rawLANAdapter) []LANAdapterCandidate {
	type scored struct {
		cand  LANAdapterCandidate
		score int
	}
	seen := map[string]bool{}
	var list []scored
	for _, item := range raw {
		ip4 := item.ip.To4()
		if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() || ip4.IsMulticast() || ip4.IsUnspecified() || isProxyFakeOrLinkLocalIPv4(ip4) {
			continue
		}
		ipStr := ip4.String()
		if seen[ipStr] {
			continue
		}
		seen[ipStr] = true
		score := 10
		switch {
		case ip4[0] == 192 && ip4[1] == 168:
			score = 40
		case ip4[0] == 10:
			score = 30
		case ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31:
			score = 20
		}
		if isVirtualLANAdapter(item.name, ip4) {
			score -= 1000
		} else {
			if isClearPhysicalNICName(item.name) {
				score += 500
			} else if isPreferredPhysicalAdapterName(item.name) {
				score += 15
			}
		}
		list = append(list, scored{
			cand: LANAdapterCandidate{
				Name: strings.TrimSpace(item.name),
				IP:   ipStr,
			},
			score: score,
		})
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].score != list[j].score {
			return list[i].score > list[j].score
		}
		return list[i].cand.IP < list[j].cand.IP
	})
	out := make([]LANAdapterCandidate, 0, len(list))
	for i, s := range list {
		c := s.cand
		if i == 0 && s.score > 0 {
			c.Preferred = true
		}
		out = append(out, c)
	}
	return out
}

// ListLANIPv4Candidates enumerates active non-loopback IPv4 adapters ordered with
// real physical Wi-Fi / Ethernet LAN interfaces first and virtual adapters last.
func ListLANIPv4Candidates() []LANAdapterCandidate {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var raw []rawLANAdapter
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, aErr := iface.Addrs()
		if aErr != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip4 := ip.To4(); ip4 != nil {
				raw = append(raw, rawLANAdapter{name: iface.Name, ip: ip4})
			}
		}
	}
	return rankLANIPv4Candidates(raw)
}

// DetectPrimaryLANIPv4 picks the best active non-loopback, non-virtual RFC1918 IPv4 address,
// falling back to 127.0.0.1 when offline or no private interface is present.
func DetectPrimaryLANIPv4() string {
	cands := ListLANIPv4Candidates()
	for _, c := range cands {
		if c.Preferred && c.IP != "" {
			return c.IP
		}
	}
	if len(cands) > 0 && cands[0].IP != "" {
		return cands[0].IP
	}
	return "127.0.0.1"
}

func detectLocalIPv4s() []net.IP {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	var out []net.IP
	for _, addr := range addrs {
		ipNet, ok := addr.(*net.IPNet)
		if !ok || ipNet.IP == nil {
			continue
		}
		ip4 := ipNet.IP.To4()
		if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() || ip4.IsMulticast() || ip4.IsUnspecified() {
			continue
		}
		out = append(out, ip4)
	}
	return out
}

// isLANPrivateOrForbiddenPath enforces strict defense-in-depth denial of private keys,
// TLS keys, peer credential stores, and machine-local configs on LAN endpoints.
// Kept self-contained so it compiles cleanly independently of Track 1 edits.
func isLANPrivateOrForbiddenPath(normPath string) bool {
	if IsPrivateKeyPath(normPath) {
		return true
	}
	lower := strings.ToLower(strings.TrimPrefix(path.Clean(filepath.ToSlash(normPath)), "./"))
	if lower == ".asterlab/keys" || strings.HasPrefix(lower, ".asterlab/keys/") {
		// Public verification keys (*.pub.json directly under .asterlab/keys/) are safe to sync
		// and protected by WORM; all private keys and any other files under .asterlab/keys/ are forbidden.
		rest := strings.TrimPrefix(lower, ".asterlab/keys/")
		if strings.HasSuffix(rest, ".pub.json") && !strings.Contains(rest, "/") && rest != ".pub.json" {
			return false
		}
		return true
	}
	switch lower {
	case ".asterlab/lan_tls.cert.pem",
		".asterlab/lan_tls.key.pem",
		".asterlab/lan_peers.json",
		".asterlab/lan_config.json",
		".asterlab/sync_config.json",
		".asterlab/sync-config.json",
		".asterlab/sync-state.json",
		".asterlab/local.json",
		".asterlab/workspace.json",
		".asterlab/tokens.json":
		return true
	}
	if strings.HasPrefix(lower, ".asterlab/") {
		base := path.Base(lower)
		if strings.HasSuffix(base, ".key") ||
			strings.HasSuffix(base, ".key.json") ||
			strings.HasSuffix(base, ".key.pem") ||
			strings.HasSuffix(base, ".pem") ||
			strings.HasPrefix(base, "oauth") && strings.HasSuffix(base, ".json") {
			return true
		}
	}
	return false
}

// isLANImmutableWORMPath reports whether normPath lives under an append-only /
// WORM-protected directory (seals, frozen plan snapshots, or synced public keys).
func isLANImmutableWORMPath(normPath string) bool {
	return IsImmutableSyncPath(normPath)
}

func hashBearerToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func constantTimeEqualHex(a, b string) bool {
	ab := []byte(strings.ToLower(strings.TrimSpace(a)))
	bb := []byte(strings.ToLower(strings.TrimSpace(b)))
	if len(ab) != len(bb) || len(ab) == 0 {
		return false
	}
	return subtle.ConstantTimeCompare(ab, bb) == 1
}

func isValidSHA256Hex(s string) bool {
	if len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func isSixDigitCode(s string) bool {
	if len(s) != 6 {
		return false
	}
	for i := 0; i < 6; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func generatePairingCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func generateBearerToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func parseETagSHA256(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "W/")
	s = strings.Trim(s, `"`)
	s = strings.TrimPrefix(strings.ToLower(s), "sha256:")
	return strings.TrimSpace(s)
}

func formatSHA256ETag(sha string) string {
	return fmt.Sprintf(`"sha256:%s"`, strings.ToLower(strings.TrimSpace(sha)))
}

func writeFileAtomicMode(target string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".asterlab-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, target); err != nil {
		return err
	}
	cleanup = false
	return nil
}
