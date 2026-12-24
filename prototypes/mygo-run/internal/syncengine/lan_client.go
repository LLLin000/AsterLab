package syncengine

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

// LANRemoteStore implements RemoteStore over cert-pinned HTTPS against a paired
// Desktop LANHostServer. It is immune to MITM attacks and requires zero OS CA setup.
type LANRemoteStore struct {
	baseURL        string
	tlsFingerprint string
	bearerToken    string
	hostDeviceID   string
	hostPubKeyHex  string
	hostVaultName  string
	localDeviceID  string
	httpClient     *http.Client
	requests       atomic.Int64
}

// NewLANRemoteStore creates a cert-pinned LANRemoteStore from a paired config.
func NewLANRemoteStore(cfg LANPeerClientConfig) (*LANRemoteStore, error) {
	baseURL, err := normalizeLANBaseURL(cfg.BaseURL)
	if err != nil {
		return nil, err
	}
	fp := strings.ToLower(strings.TrimSpace(cfg.TLSFingerprint))
	if !isValidSHA256Hex(fp) {
		return nil, errors.New("lan sync: valid 64-hex TLSFingerprint is required")
	}
	token := strings.TrimSpace(cfg.BearerToken)
	if token == "" {
		return nil, errors.New("lan sync: BearerToken is required")
	}
	return &LANRemoteStore{
		baseURL:        baseURL,
		tlsFingerprint: fp,
		bearerToken:    token,
		hostDeviceID:   strings.TrimSpace(cfg.HostDeviceID),
		hostPubKeyHex:  strings.ToLower(strings.TrimSpace(cfg.HostPubKeyHex)),
		hostVaultName:  strings.TrimSpace(cfg.HostVaultName),
		localDeviceID:  strings.TrimSpace(cfg.LocalDeviceID),
		httpClient:     newPinnedLANHTTPClient(fp, 30*time.Second),
	}, nil
}

// PairWithLANHost pairs a device with a Desktop LANHostServer using either a scanned
// `asterlab-lan://pair?...` URI or a manual `host:port` target plus 6-digit pairing code.
func PairWithLANHost(ctx context.Context, rawTarget, code, localDeviceID, localDeviceName, localPubKeyHex string) (LANPeerClientConfig, error) {
	rawTarget = strings.TrimSpace(rawTarget)
	code = strings.TrimSpace(code)
	localDeviceID = strings.TrimSpace(localDeviceID)
	localDeviceName = strings.TrimSpace(localDeviceName)
	localPubKeyHex = strings.ToLower(strings.TrimSpace(localPubKeyHex))

	if rawTarget == "" {
		return LANPeerClientConfig{}, errors.New("lan sync: pairing target is required")
	}
	if localDeviceID == "" {
		return LANPeerClientConfig{}, errors.New("lan sync: localDeviceID is required")
	}
	if localDeviceName == "" {
		localDeviceName = localDeviceID
	}

	var baseURL, expectedFP, hostPubFromURI, vaultNameFromURI string
	if strings.HasPrefix(strings.ToLower(rawTarget), LANPairingScheme+"://") {
		host, port, fp, pubHex, uriCode, vaultName, err := ParsePairingURI(rawTarget)
		if err != nil {
			return LANPeerClientConfig{}, err
		}
		baseURL = fmt.Sprintf("https://%s", net.JoinHostPort(host, fmt.Sprintf("%d", port)))
		expectedFP = fp
		hostPubFromURI = pubHex
		vaultNameFromURI = vaultName
		if code == "" {
			code = uriCode
		}
	} else {
		var err error
		baseURL, err = normalizeLANBaseURL(rawTarget)
		if err != nil {
			return LANPeerClientConfig{}, err
		}
	}

	if !isSixDigitCode(code) {
		return LANPeerClientConfig{}, errors.New("lan sync: pairing code must be 6 digits")
	}

	// For manual host:port pairing without a pre-shared QR fingerprint, fetch /lan/v1/info
	// over TLS and verify the leaf certificate SHA-256 matches the announced fingerprint.
	if expectedFP == "" {
		fp, _, err := fetchLANHostInfoAndPin(ctx, baseURL)
		if err != nil {
			return LANPeerClientConfig{}, err
		}
		expectedFP = fp
	}

	client := newPinnedLANHTTPClient(expectedFP, 15*time.Second)
	reqBody, err := json.Marshal(LANPairRequest{
		Code:         code,
		DeviceID:     localDeviceID,
		DeviceName:   localDeviceName,
		PublicKeyHex: localPubKeyHex,
	})
	if err != nil {
		return LANPeerClientConfig{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/lan/v1/pair", bytes.NewReader(reqBody))
	if err != nil {
		return LANPeerClientConfig{}, err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")

	resp, err := client.Do(req)
	if err != nil {
		return LANPeerClientConfig{}, fmt.Errorf("lan sync: pair request failed: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode != http.StatusOK {
		msg := extractLANErrorMessage(body)
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return LANPeerClientConfig{}, fmt.Errorf("%w: HTTP %d (%s)", ErrLANForbidden, resp.StatusCode, msg)
		}
		return LANPeerClientConfig{}, fmt.Errorf("lan sync: pairing failed: HTTP %d (%s)", resp.StatusCode, msg)
	}

	var pairResp LANPairResponse
	if err := json.Unmarshal(body, &pairResp); err != nil {
		return LANPeerClientConfig{}, fmt.Errorf("lan sync: decode pair response: %w", err)
	}
	if pairResp.BearerToken == "" {
		return LANPeerClientConfig{}, errors.New("lan sync: host returned empty bearer token")
	}
	if pairResp.TLSFingerprint != "" && !constantTimeEqualHex(pairResp.TLSFingerprint, expectedFP) {
		return LANPeerClientConfig{}, fmt.Errorf("lan sync: host TLS fingerprint mismatch in pair response")
	}
	hostPub := strings.ToLower(strings.TrimSpace(pairResp.HostPubKeyHex))
	if hostPubFromURI != "" && hostPub != "" && !constantTimeEqualHex(hostPub, hostPubFromURI) {
		return LANPeerClientConfig{}, errors.New("lan sync: host public key mismatch vs pairing URI")
	}
	if hostPub == "" {
		hostPub = hostPubFromURI
	}
	vaultName := strings.TrimSpace(pairResp.HostVaultName)
	if vaultName == "" {
		vaultName = vaultNameFromURI
	}

	return LANPeerClientConfig{
		BaseURL:        baseURL,
		TLSFingerprint: expectedFP,
		BearerToken:    pairResp.BearerToken,
		HostDeviceID:   strings.TrimSpace(pairResp.HostDeviceID),
		HostPubKeyHex:  hostPub,
		HostVaultName:  vaultName,
		LocalDeviceID:  localDeviceID,
	}, nil
}

// Get downloads a vault object from the LAN host.
func (c *LANRemoteStore) Get(ctx context.Context, relPath string) ([]byte, error) {
	data, _, err := c.GetWithETag(ctx, relPath)
	return data, err
}

// GetWithETag downloads a vault object and returns its server ETag header.
func (c *LANRemoteStore) GetWithETag(ctx context.Context, relPath string) ([]byte, string, error) {
	req, err := c.newObjectRequest(ctx, http.MethodGet, relPath, nil)
	if err != nil {
		return nil, "", err
	}
	resp, err := c.do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotFound:
		return nil, "", ErrNotFound
	case http.StatusUnauthorized:
		return nil, "", fmt.Errorf("%w: LAN peer token rejected", ErrAuthExpired)
	case http.StatusForbidden:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, "", fmt.Errorf("%w: GET %s (%s)", ErrLANForbidden, relPath, extractLANErrorMessage(body))
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, "", fmt.Errorf("lan sync: GET %s failed: HTTP %d (%s)", relPath, resp.StatusCode, extractLANErrorMessage(body))
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", err
	}
	return data, strings.TrimSpace(resp.Header.Get("ETag")), nil
}

// GetVerified downloads a vault object and verifies its SHA-256 digest when wantSHA256 is non-empty.
func (c *LANRemoteStore) GetVerified(ctx context.Context, relPath, wantSHA256 string) ([]byte, error) {
	data, err := c.Get(ctx, relPath)
	if err != nil {
		return nil, err
	}
	if wantSHA256 != "" {
		got := SHA256Bytes(data)
		if !strings.EqualFold(got, wantSHA256) {
			return nil, fmt.Errorf("lan sync: GET %s sha256 mismatch: got %s want %s", relPath, got, wantSHA256)
		}
	}
	return data, nil
}

// Put uploads a vault object atomically to the LAN host.
func (c *LANRemoteStore) Put(ctx context.Context, relPath string, data []byte, contentType string) error {
	_, err := c.PutIfMatch(ctx, relPath, data, contentType, "")
	return err
}

// PutIfMatch uploads a vault object with optional If-Match precondition enforcement.
func (c *LANRemoteStore) PutIfMatch(ctx context.Context, relPath string, data []byte, contentType, ifMatchETag string) (string, error) {
	req, err := c.newObjectRequest(ctx, http.MethodPut, relPath, bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	} else {
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	if strings.TrimSpace(ifMatchETag) != "" {
		req.Header.Set("If-Match", strings.TrimSpace(ifMatchETag))
	}
	resp, err := c.do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusPreconditionFailed:
		return "", ErrPreconditionFailed
	case http.StatusUnauthorized:
		return "", fmt.Errorf("%w: LAN peer token rejected", ErrAuthExpired)
	case http.StatusForbidden:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("%w: PUT %s (%s)", ErrLANForbidden, relPath, extractLANErrorMessage(body))
	case http.StatusConflict:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("%w: PUT %s (%s)", ErrLANConflict, relPath, extractLANErrorMessage(body))
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("lan sync: PUT %s failed: HTTP %d (%s)", relPath, resp.StatusCode, extractLANErrorMessage(body))
	}
	return strings.TrimSpace(resp.Header.Get("ETag")), nil
}

// Delete removes a vault object on the LAN host (404 treated as idempotent success).
func (c *LANRemoteStore) Delete(ctx context.Context, relPath string) error {
	req, err := c.newObjectRequest(ctx, http.MethodDelete, relPath, nil)
	if err != nil {
		return err
	}
	resp, err := c.do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotFound:
		return nil
	case http.StatusUnauthorized:
		return fmt.Errorf("%w: LAN peer token rejected", ErrAuthExpired)
	case http.StatusForbidden:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("%w: DELETE %s (%s)", ErrLANForbidden, relPath, extractLANErrorMessage(body))
	case http.StatusConflict:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("%w: DELETE %s (%s)", ErrLANConflict, relPath, extractLANErrorMessage(body))
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("lan sync: DELETE %s failed: HTTP %d (%s)", relPath, resp.StatusCode, extractLANErrorMessage(body))
	}
	return nil
}

// TestConnection verifies pinned TLS reachability against `GET /lan/v1/info`.
func (c *LANRemoteStore) TestConnection(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/lan/v1/info", nil)
	if err != nil {
		return err
	}
	resp, err := c.do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("lan sync: info check failed: HTTP %d", resp.StatusCode)
	}
	var info LANHostInfo
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&info); err != nil {
		return err
	}
	if !constantTimeEqualHex(info.TLSFingerprint, c.tlsFingerprint) {
		return errors.New("lan sync: host info TLS fingerprint mismatch")
	}
	return nil
}

// RequestCount returns the total number of HTTP requests sent by this client.
func (c *LANRemoteStore) RequestCount() int64 {
	return c.requests.Load()
}

func (c *LANRemoteStore) newObjectRequest(ctx context.Context, method, relPath string, body io.Reader) (*http.Request, error) {
	u := c.baseURL + "/lan/v1/object?path=" + url.QueryEscape(relPath)
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.bearerToken)
	return req, nil
}

func (c *LANRemoteStore) do(req *http.Request) (*http.Response, error) {
	c.requests.Add(1)
	return c.httpClient.Do(req)
}

func newPinnedLANHTTPClient(expectedFP string, timeout time.Duration) *http.Client {
	want := strings.ToLower(strings.TrimSpace(expectedFP))
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{
			MinVersion:         tls.VersionTLS12,
			InsecureSkipVerify: true, // Strictly verified by VerifyPeerCertificate leaf SHA-256 pin
			VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
				if len(rawCerts) == 0 {
					return errors.New("lan sync: server presented no TLS certificate")
				}
				got := SHA256Bytes(rawCerts[0])
				if !constantTimeEqualHex(got, want) {
					return fmt.Errorf("lan sync: TLS certificate fingerprint mismatch (possible MITM): got %s want %s", got, want)
				}
				return nil
			},
		},
		DisableKeepAlives: false,
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
	}
}

func fetchLANHostInfoAndPin(ctx context.Context, baseURL string) (string, LANHostInfo, error) {
	var seenFP string
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{
			MinVersion:         tls.VersionTLS12,
			InsecureSkipVerify: true,
			VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
				if len(rawCerts) == 0 {
					return errors.New("lan sync: server presented no TLS certificate")
				}
				seenFP = SHA256Bytes(rawCerts[0])
				return nil
			},
		},
	}
	client := &http.Client{Transport: tr, Timeout: 10 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/lan/v1/info", nil)
	if err != nil {
		return "", LANHostInfo{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", LANHostInfo{}, fmt.Errorf("lan sync: connect to %s: %w", baseURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", LANHostInfo{}, fmt.Errorf("lan sync: GET /lan/v1/info failed: HTTP %d", resp.StatusCode)
	}
	var info LANHostInfo
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&info); err != nil {
		return "", LANHostInfo{}, err
	}
	if seenFP == "" || (info.TLSFingerprint != "" && !constantTimeEqualHex(seenFP, info.TLSFingerprint)) {
		return "", LANHostInfo{}, errors.New("lan sync: host TLS fingerprint mismatch during discovery")
	}
	return seenFP, info, nil
}

func normalizeLANBaseURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("lan sync: BaseURL is required")
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", fmt.Errorf("lan sync: invalid URL %q: %w", raw, err)
	}
	if u.Scheme != "https" {
		return "", fmt.Errorf("lan sync: only https scheme is allowed, got %q", u.Scheme)
	}
	if u.Host == "" {
		return "", fmt.Errorf("lan sync: missing host in %q", raw)
	}
	return strings.TrimRight(u.Scheme+"://"+u.Host, "/"), nil
}

func extractLANErrorMessage(body []byte) string {
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &e) == nil && strings.TrimSpace(e.Error) != "" {
		return strings.TrimSpace(e.Error)
	}
	return strings.TrimSpace(string(body))
}
