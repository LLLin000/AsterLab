package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/syncengine"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"
	mygo "github.com/egoist/mygo"
	"github.com/egoist/mygo/netproxy"
)

var (
	defaultProxiedSyncHTTPClient = &http.Client{Transport: netproxy.Transport()}
	networkMeteredKnown          atomic.Bool
	networkMeteredVal            atomic.Bool
	networkMeteredCheckedAt      atomic.Int64 // unix nanos
	networkMeteredTTL            = 5 * time.Second
	networkMeteredProbe          = func() bool { return mygo.Network.Status().Metered }
	networkMeteredNow            = time.Now

	lanHostsMu          sync.Mutex
	lanHostsByApp       = map[*app]*syncengine.LANHostServer{}
	lanAutoStartedByApp = map[*app]string{}
	tamperAlertsMu      sync.Mutex
	tamperByApp         = map[*app][]syncengine.TamperAlert{}
)

func (a *app) postUI(fn func()) {
	if fn == nil {
		return
	}
	if a != nil && a.shell != nil {
		a.shell.PostUI(fn)
		return
	}
	fn()
}

const lanPairingTicketTTL = 5 * time.Minute

func refreshNetworkMetered() bool {
	if testing.Testing() && networkMeteredProbe == nil {
		return false
	}
	var metered bool
	if networkMeteredProbe != nil {
		metered = networkMeteredProbe()
	} else {
		metered = mygo.Network.Status().Metered
	}
	networkMeteredVal.Store(metered)
	networkMeteredCheckedAt.Store(networkMeteredNow().UnixNano())
	networkMeteredKnown.Store(true)
	return metered
}

func currentNetworkMetered() bool {
	if testing.Testing() {
		return false
	}
	if networkMeteredKnown.Load() {
		checked := time.Unix(0, networkMeteredCheckedAt.Load())
		if networkMeteredNow().Sub(checked) < networkMeteredTTL {
			return networkMeteredVal.Load()
		}
	}
	return refreshNetworkMetered()
}

func (a *app) effectiveSyncHTTPClient() *http.Client {
	if a != nil && a.syncHTTPClient != nil {
		return a.syncHTTPClient
	}
	return defaultProxiedSyncHTTPClient
}

const syncConfigRelPath = ".asterlab/sync_config.json"

// syncHostConfig holds Vault-scoped WebDAV sync settings persisted to
// `<Vault>/.asterlab/sync_config.json`. Passwords are NEVER written to disk;
// they are stored exclusively via mygo.Secrets (with a memory-only test fallback).
type syncHostConfig struct {
	Provider                        string                          `json:"provider,omitempty"` // "lan" | "webdav" | "onedrive" | "gdrive"
	Enabled                         bool                            `json:"enabled"`
	BaseURL                         string                          `json:"baseUrl"`
	Username                        string                          `json:"username"`
	Password                        string                          `json:"-"`
	RemotePath                      string                          `json:"remotePath,omitempty"`
	AutoIntervalMin                 int                             `json:"autoIntervalMin,omitempty"`
	OAuthClientID                   string                          `json:"oauthClientId,omitempty"`
	OAuthAuthorized                 bool                            `json:"oauthAuthorized,omitempty"`
	OAuthAccountHint                string                          `json:"oauthAccountHint,omitempty"`
	PolicyMode                      syncengine.DownloadPolicyMode   `json:"policyMode"`
	ThresholdBytes                  int64                           `json:"thresholdBytes"`
	WiFiOnlyForOriginals            bool                            `json:"wifiOnlyForOriginals"`
	AutoPruneMobileOriginalOnUpload bool                            `json:"autoPruneMobileOriginalOnUpload,omitempty"`
	ForceNutstoreMode               bool                            `json:"forceNutstoreMode,omitempty"`
	DeviceID                        string                          `json:"deviceId"`
	LastSyncAt                      string                          `json:"lastSyncAt,omitempty"`
	LastVaultRevision               int64                           `json:"lastVaultRevision,omitempty"`
	LastError                       string                          `json:"lastError,omitempty"`
	LANHostEnabled                  bool                            `json:"lanHostEnabled,omitempty"`
	LANHostPort                     int                             `json:"lanHostPort,omitempty"`
	LANPreferredIP                  string                          `json:"lanPreferredIp,omitempty"`
	LANClient                       *syncengine.LANPeerClientConfig `json:"lanClient,omitempty"`
}

func defaultSyncHostConfig() syncHostConfig {
	pol := syncengine.DefaultDesktopDownloadPolicy()
	if isMobileRuntime() {
		pol = syncengine.DefaultMobileDownloadPolicy()
	}
	return syncHostConfig{
		Provider:                        shell.SyncProviderLAN,
		AutoIntervalMin:                 5,
		PolicyMode:                      pol.Mode,
		ThresholdBytes:                  pol.ThresholdBytes,
		WiFiOnlyForOriginals:            pol.WiFiOnlyForOriginals,
		AutoPruneMobileOriginalOnUpload: pol.AutoPruneMobileOriginalOnUpload,
		DeviceID:                        defaultSyncDeviceID(),
	}
}

func syncLANTokenSecretKey(vaultRoot string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(vaultRoot) + "|lan-bearer"))
	return "asterlab-lan-" + hex.EncodeToString(sum[:8])
}

func (a *app) activeLANHost() *syncengine.LANHostServer {
	if a == nil {
		return nil
	}
	lanHostsMu.Lock()
	defer lanHostsMu.Unlock()
	return lanHostsByApp[a]
}

func (a *app) setActiveLANHost(srv *syncengine.LANHostServer) {
	if a == nil {
		return
	}
	lanHostsMu.Lock()
	if srv == nil {
		delete(lanHostsByApp, a)
	} else {
		lanHostsByApp[a] = srv
	}
	lanHostsMu.Unlock()
}

func (a *app) stopActiveLANHost() {
	srv := a.activeLANHost()
	if srv == nil {
		return
	}
	a.setActiveLANHost(nil)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Stop(ctx)
}

func sanitizeSyncSignerKeyID(deviceID string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(deviceID) {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return vault.DefaultSigningKeyID
	}
	return b.String()
}

func (a *app) loadVaultSignerKey(deviceID string) (keyID string, priv ed25519.PrivateKey, pubHex string, err error) {
	if a == nil || a.vault == nil || strings.TrimSpace(a.vault.Root) == "" {
		return "", nil, "", errors.New("sync: no active vault")
	}
	info, err := a.vault.EnsureSigningKey(sanitizeSyncSignerKeyID(deviceID))
	if err != nil {
		return "", nil, "", err
	}
	privPath := filepath.Join(a.vault.Root, ".asterlab", vault.KeysDirName, info.KeyID+".key.json")
	raw, err := os.ReadFile(privPath)
	if err != nil {
		return "", nil, "", err
	}
	var kp struct {
		PrivateKeyHex string `json:"privateKeyHex"`
	}
	if err := json.Unmarshal(raw, &kp); err != nil {
		return "", nil, "", err
	}
	b, err := hex.DecodeString(strings.TrimSpace(kp.PrivateKeyHex))
	if err != nil || len(b) != ed25519.PrivateKeySize {
		return "", nil, "", errors.New("sync: invalid local ed25519 private key")
	}
	return info.KeyID, ed25519.PrivateKey(b), info.PublicKeyHex, nil
}

func (a *app) recordTamperAlerts(alerts []syncengine.TamperAlert) {
	if a == nil || len(alerts) == 0 {
		return
	}
	cp := make([]syncengine.TamperAlert, len(alerts))
	copy(cp, alerts)
	tamperAlertsMu.Lock()
	tamperByApp[a] = cp
	tamperAlertsMu.Unlock()

	summary := formatTamperAlertSummary(cp)
	bullets := make([]string, 0, len(cp))
	rawDetails := make([]string, 0, len(cp))
	for _, al := range cp {
		bullets = append(bullets, formatTamperAlertZH(al))
		if strings.TrimSpace(al.RelPath) != "" {
			rawDetails = append(rawDetails, fmt.Sprintf("[%s] %s: %s", al.Kind, al.RelPath, al.Detail))
		} else {
			rawDetails = append(rawDetails, fmt.Sprintf("[%s] %s", al.Kind, al.Detail))
		}
	}
	detailText := strings.Join(rawDetails, "\n")
	a.postUI(func() {
		if a.shell == nil {
			return
		}
		a.shell.SyncSettings.TamperAlertCount = len(cp)
		a.shell.SyncSettings.TamperAlertSummary = summary
		a.shell.OpenSyncAlertModal(
			"同步安全拦截",
			"为保护本地实验数据，已拦截存在风险的远端变更，本地文件完好无损。",
			bullets,
			detailText,
			"tamper",
			false,
			false,
		)
	})
}

func (a *app) currentTamperAlerts() (int, string) {
	if a == nil {
		return 0, ""
	}
	tamperAlertsMu.Lock()
	alerts := tamperByApp[a]
	tamperAlertsMu.Unlock()
	if len(alerts) == 0 {
		return 0, ""
	}
	return len(alerts), formatTamperAlertSummary(alerts)
}

func formatTamperAlertZH(alert syncengine.TamperAlert) string {
	switch strings.ToLower(strings.TrimSpace(alert.Kind)) {
	case "manifest_rollback":
		return "检测到远端版本低于本机上次同步记录，已拦截本次同步，本地数据完好无损。"
	case "worm_modify", "worm_delete":
		return "远端试图修改或删除已封存/只读记录，已拦截，本地文件未受影响。"
	case "seal_invalid":
		return "检测到已封存实验的签名校验异常，已拦截覆盖，请核查来源设备。"
	case "audit_chain_broken":
		return "检测到对端审计记录链不完整，已拦截写入，本地记录保持完好。"
	case "manifest_signature":
		return "远端同步清单签名校验未通过，已拦截本次同步，本地数据完好无损。"
	default:
		return formatSyncErrorZH(alert.Detail)
	}
}

func formatSyncErrorZH(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	low := strings.ToLower(s)
	switch {
	case strings.Contains(low, "rollback") || strings.Contains(low, "lastsyncedvaultrev"):
		return "检测到远端版本低于本机上次同步记录，已拦截本次同步，本地数据完好无损。"
	case strings.Contains(low, "worm_modify") || strings.Contains(low, "worm_delete") || strings.Contains(low, "immutable"):
		return "远端试图修改或删除已封存/只读记录，已拦截，本地文件未受影响。"
	case strings.Contains(low, "seal") && (strings.Contains(low, "invalid") || strings.Contains(low, "tampered") || strings.Contains(low, "signature")):
		return "检测到已封存实验的签名校验异常，已拦截覆盖，请核查来源设备。"
	case strings.Contains(low, "audit_chain") || strings.Contains(low, "audit log"):
		return "检测到对端审计记录链不完整，已拦截写入，本地记录保持完好。"
	case strings.Contains(low, "signature"):
		return "远端同步清单签名校验未通过，已拦截本次同步，本地数据完好无损。"
	case strings.Contains(low, "authorization expired") || strings.Contains(low, "invalid or missing bearer token") || strings.Contains(low, "401") || strings.Contains(low, "revoked") || strings.Contains(low, "unauthorized"):
		return "当前设备已从桌面主机移除，请重新扫码或输入配对码。"
	case strings.Contains(low, "connectex") || strings.Contains(low, "connection refused") || strings.Contains(low, "timeout") || strings.Contains(low, "deadline exceeded") || strings.Contains(low, "no such host") || strings.Contains(low, "unreachable") || strings.Contains(low, "dial tcp"):
		return "无法连接到桌面主机，请确认电脑端 AsterLab 已开启局域网主机且在同一 Wi-Fi 下。"
	case strings.Contains(low, "invalid pairing code"):
		return "配对码不正确，请核对桌面端显示的 6 位配对码后重试。"
	case strings.Contains(low, "no active pairing code"):
		return "配对码已过期或已使用，请在桌面端点击「刷新配对码」。"
	case strings.Contains(low, "pairing locked"):
		return "连续输错次数过多，配对已锁定，请在桌面端点击「刷新配对码」。"
	case strings.Contains(low, "tls fingerprint mismatch"):
		return "主机安全指纹与配对信息不一致，已阻止连接，请重新扫码配对。"
	default:
		if strings.Contains(s, "同步") || strings.Contains(s, "配对") || strings.Contains(s, "请") || strings.Contains(s, "已拦截") {
			return s
		}
		return "本次同步未完成，本地数据完好无损。请检查网络连接后重试。"
	}
}

func isRevokedSyncErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, syncengine.ErrAuthExpired) {
		return true
	}
	low := strings.ToLower(err.Error())
	return strings.Contains(low, "invalid or missing bearer token") ||
		strings.Contains(low, "authorization expired") ||
		strings.Contains(low, "401") ||
		strings.Contains(low, "unauthorized") ||
		strings.Contains(low, "revoked")
}

func isBlockingSyncErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, syncengine.ErrManifestRollback) ||
		errors.Is(err, syncengine.ErrManifestSignatureInvalid) ||
		isRevokedSyncErr(err) {
		return true
	}
	low := strings.ToLower(err.Error())
	return strings.Contains(low, "rollback") || strings.Contains(low, "signature")
}

func formatTamperAlertSummary(alerts []syncengine.TamperAlert) string {
	if len(alerts) == 0 {
		return ""
	}
	firstMsg := formatTamperAlertZH(alerts[0])
	if len(alerts) == 1 {
		return firstMsg
	}
	return fmt.Sprintf("已拦截 %d 项异常写入：%s", len(alerts), firstMsg)
}

func (a *app) startLANHost() error {
	if a == nil || a.vault == nil || strings.TrimSpace(a.vault.Root) == "" {
		return errors.New("sync: no active vault")
	}
	cfg, err := a.loadSyncConfig()
	if err != nil {
		cfg = defaultSyncHostConfig()
	}
	if srv := a.activeLANHost(); srv != nil && srv.Running() {
		if _, ok := srv.CurrentPairingTicket(); !ok {
			_, _ = srv.GeneratePairingTicket(lanPairingTicketTTL)
		}
		cfg.LANHostEnabled = true
		if port := srv.BoundPort(); port > 0 {
			cfg.LANHostPort = port
		}
		_ = a.saveSyncConfig(cfg)
		return nil
	}
	a.stopActiveLANHost()

	keyID, priv, _, _ := a.loadVaultSignerKey(cfg.DeviceID)
	buildServer := func(listenAddr string) (*syncengine.LANHostServer, error) {
		return syncengine.NewLANHostServer(syncengine.LANHostOptions{
			VaultRoot:       a.vault.Root,
			VaultName:       filepath.Base(a.vault.Root),
			DeviceID:        cfg.DeviceID,
			ListenAddr:      listenAddr,
			PreferredHostIP: cfg.LANPreferredIP,
			SignerPrivKey:   priv,
			SignerKeyID:     keyID,
			OnPeersChanged: func() {
				a.postUI(func() {
					a.hydrateSyncShellState()
					if a.shell != nil {
						a.shell.Invalidate()
					}
				})
			},
			OnVaultMutated: func() {
				a.postUI(func() {
					if a.docStore != nil {
						a.docStore.ReloadAllExternalChanged()
					}
					if a.tools != nil {
						a.tools.ReloadPantry()
					}
					a.refreshVaultTreeAndCalendar()
					a.hydrateSyncShellState()
					if a.shell != nil {
						a.shell.Invalidate()
					}
				})
			},
		})
	}

	var srv *syncengine.LANHostServer
	if cfg.LANHostPort > 0 && cfg.LANHostPort <= 65535 {
		cand, cErr := buildServer(fmt.Sprintf("0.0.0.0:%d", cfg.LANHostPort))
		if cErr == nil {
			if sErr := cand.Start(); sErr == nil {
				srv = cand
			}
		}
	}
	if srv == nil {
		var cErr error
		srv, cErr = buildServer("0.0.0.0:0")
		if cErr != nil {
			return cErr
		}
		if err := srv.Start(); err != nil {
			return err
		}
	}
	if _, err := srv.GeneratePairingTicket(lanPairingTicketTTL); err != nil {
		_ = srv.Stop(context.Background())
		return err
	}
	a.setActiveLANHost(srv)
	lanHostsMu.Lock()
	lanAutoStartedByApp[a] = a.vault.Root
	lanHostsMu.Unlock()
	cfg.LANHostEnabled = true
	if port := srv.BoundPort(); port > 0 {
		cfg.LANHostPort = port
	}
	return a.saveSyncConfig(cfg)
}

func syncOAuthSecretAccountKey(vaultRoot, provider string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(vaultRoot) + "|" + shell.NormalizeSyncProvider(provider)))
	return "asterlab-oauth-" + hex.EncodeToString(sum[:8])
}

func firstNonEmptyString(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func effectiveWebDAVBaseURL(baseURL, remotePath string) string {
	rawBase := strings.TrimSpace(baseURL)
	if rawBase == "" {
		return ""
	}
	rp := strings.Trim(strings.ReplaceAll(strings.TrimSpace(remotePath), "\\", "/"), "/")
	if rp == "" {
		return rawBase
	}
	u, err := url.Parse(rawBase)
	if err != nil {
		return rawBase
	}
	curPath := strings.TrimRight(u.Path, "/")
	if curPath == "/"+rp || strings.HasSuffix(curPath, "/"+rp) {
		return rawBase
	}
	u.Path = curPath + "/" + rp + "/"
	u.RawPath = ""
	return u.String()
}

func sanitizeDeviceIDBase(raw string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(raw) {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "asterlab"
	}
	return out
}

func defaultSyncDeviceID() string {
	base := "asterlab"
	if host, err := os.Hostname(); err == nil && strings.TrimSpace(host) != "" {
		base = sanitizeDeviceIDBase(host)
	}
	var rnd [4]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		sum := sha256.Sum256([]byte(fmt.Sprintf("%s-%d", base, time.Now().UnixNano())))
		copy(rnd[:], sum[:4])
	}
	return fmt.Sprintf("%s-%s-%s", base, runtime.GOOS, hex.EncodeToString(rnd[:]))
}

func syncSecretAccountKey(vaultRoot string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(vaultRoot)))
	return "asterlab-webdav-" + hex.EncodeToString(sum[:8])
}

func (a *app) syncConfigPath() (string, error) {
	if a == nil || a.vault == nil || strings.TrimSpace(a.vault.Root) == "" {
		return "", errors.New("sync: no active vault")
	}
	return filepath.Join(a.vault.Root, filepath.FromSlash(syncConfigRelPath)), nil
}

func (a *app) storeWebDAVPassword(key, password string) error {
	a.syncSecretsMu.Lock()
	if a.syncSecretsFallback == nil {
		a.syncSecretsFallback = map[string]string{}
	}
	if password == "" {
		delete(a.syncSecretsFallback, key)
	} else {
		a.syncSecretsFallback[key] = password
	}
	a.syncSecretsMu.Unlock()

	if testing.Testing() {
		return nil
	}
	var err error
	if password == "" {
		err = mygo.Secrets.Delete(key)
		if errors.Is(err, mygo.ErrSecretNotFound) || errors.Is(err, errors.ErrUnsupported) {
			return nil
		}
		return err
	}
	err = mygo.Secrets.Set(key, []byte(password))
	if errors.Is(err, errors.ErrUnsupported) {
		return nil
	}
	return err
}

func (a *app) loadWebDAVPassword(key string) string {
	a.syncSecretsMu.Lock()
	memVal, hasMem := a.syncSecretsFallback[key]
	a.syncSecretsMu.Unlock()
	if hasMem {
		return memVal
	}
	if testing.Testing() {
		return ""
	}
	raw, err := mygo.Secrets.Get(key)
	if err != nil {
		return ""
	}
	return string(raw)
}

func (cfg syncHostConfig) downloadPolicy() syncengine.DownloadPolicy {
	pol := syncengine.DefaultDesktopDownloadPolicy()
	if isMobileRuntime() {
		pol = syncengine.DefaultMobileDownloadPolicy()
	}
	if cfg.PolicyMode != "" {
		pol.Mode = cfg.PolicyMode
	}
	if cfg.ThresholdBytes > 0 {
		pol.ThresholdBytes = cfg.ThresholdBytes
	}
	pol.WiFiOnlyForOriginals = cfg.WiFiOnlyForOriginals
	pol.AutoPruneMobileOriginalOnUpload = cfg.AutoPruneMobileOriginalOnUpload
	pol.IsMeteredNetwork = currentNetworkMetered()
	return pol
}

// loadSyncConfig reads non-secret sync settings from `<Vault>/.asterlab/sync_config.json`
// and hydrates the WebDAV password from `mygo.Secrets` (with safe headless fallback).
func (a *app) loadSyncConfig() (syncHostConfig, error) {
	cfgPath, err := a.syncConfigPath()
	if err != nil {
		return syncHostConfig{}, err
	}
	cfg := defaultSyncHostConfig()
	raw, err := os.ReadFile(cfgPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return cfg, err
	}
	if err == nil && len(raw) > 0 {
		if uErr := json.Unmarshal(raw, &cfg); uErr != nil {
			return cfg, fmt.Errorf("sync: parse %s: %w", syncConfigRelPath, uErr)
		}
	}
	if cfg.PolicyMode == "" {
		def := defaultSyncHostConfig()
		cfg.PolicyMode = def.PolicyMode
	}
	if strings.TrimSpace(cfg.Provider) == "" {
		cfg.Provider = shell.SyncProviderLAN
	} else {
		cfg.Provider = shell.NormalizeSyncProvider(cfg.Provider)
	}
	if cfg.ThresholdBytes <= 0 {
		cfg.ThresholdBytes = syncengine.Threshold2MB
	}
	if strings.TrimSpace(cfg.DeviceID) == "" {
		cfg.DeviceID = defaultSyncDeviceID()
		_ = a.saveSyncConfig(cfg)
	}
	cfg.Password = a.loadWebDAVPassword(syncSecretAccountKey(a.vault.Root))
	if cfg.LANClient != nil {
		cfg.LANClient.BearerToken = a.loadWebDAVPassword(syncLANTokenSecretKey(a.vault.Root))
	}
	return cfg, nil
}

func (a *app) loadOAuthTokens(provider string) syncengine.OAuthTokens {
	if a == nil || a.vault == nil || strings.TrimSpace(a.vault.Root) == "" {
		return syncengine.OAuthTokens{}
	}
	raw := a.loadWebDAVPassword(syncOAuthSecretAccountKey(a.vault.Root, provider))
	if strings.TrimSpace(raw) == "" {
		return syncengine.OAuthTokens{}
	}
	var toks syncengine.OAuthTokens
	_ = json.Unmarshal([]byte(raw), &toks)
	return toks
}

func (a *app) storeOAuthTokens(provider string, toks syncengine.OAuthTokens) error {
	if a == nil || a.vault == nil || strings.TrimSpace(a.vault.Root) == "" {
		return errors.New("sync: no active vault")
	}
	key := syncOAuthSecretAccountKey(a.vault.Root, provider)
	if strings.TrimSpace(toks.AccessToken) == "" && strings.TrimSpace(toks.RefreshToken) == "" {
		return a.storeWebDAVPassword(key, "")
	}
	raw, err := json.Marshal(toks)
	if err != nil {
		return err
	}
	return a.storeWebDAVPassword(key, string(raw))
}

func (a *app) newOAuthClientForProvider(cfg syncHostConfig) (*syncengine.OAuthClient, error) {
	if a == nil || a.vault == nil || strings.TrimSpace(a.vault.Root) == "" {
		return nil, errors.New("sync: no active vault")
	}
	prov := shell.NormalizeSyncProvider(cfg.Provider)
	var ep syncengine.OAuthEndpointConfig
	switch prov {
	case shell.SyncProviderOneDrive:
		ep = syncengine.DefaultOneDriveOAuthConfig(cfg.OAuthClientID)
	case shell.SyncProviderGDrive:
		ep = syncengine.DefaultGoogleDriveOAuthConfig(cfg.OAuthClientID, "")
	default:
		return nil, fmt.Errorf("sync: provider %s does not use OAuth", prov)
	}
	vaultRoot := a.vault.Root
	toks := a.loadOAuthTokens(prov)
	return syncengine.NewOAuthClient(ep, toks, a.effectiveSyncHTTPClient(), func(updated syncengine.OAuthTokens) {
		key := syncOAuthSecretAccountKey(vaultRoot, prov)
		if raw, err := json.Marshal(updated); err == nil {
			_ = a.storeWebDAVPassword(key, string(raw))
		}
	}), nil
}

// saveSyncConfig atomically persists non-secret sync config to `<Vault>/.asterlab/sync_config.json`
// and stores cfg.Password in `mygo.Secrets` (never serialized to JSON).
func (a *app) saveSyncConfig(cfg syncHostConfig) error {
	cfgPath, err := a.syncConfigPath()
	if err != nil {
		return err
	}
	if strings.TrimSpace(cfg.Provider) == "" {
		cfg.Provider = shell.SyncProviderLAN
	} else {
		cfg.Provider = shell.NormalizeSyncProvider(cfg.Provider)
	}
	if cfg.PolicyMode == "" {
		cfg.PolicyMode = defaultSyncHostConfig().PolicyMode
	}
	if cfg.ThresholdBytes <= 0 {
		cfg.ThresholdBytes = syncengine.Threshold2MB
	}
	if strings.TrimSpace(cfg.DeviceID) == "" {
		cfg.DeviceID = defaultSyncDeviceID()
		_ = a.saveSyncConfig(cfg)
	}
	if err := a.storeWebDAVPassword(syncSecretAccountKey(a.vault.Root), cfg.Password); err != nil {
		return err
	}
	if cfg.LANClient != nil && cfg.LANClient.BearerToken != "" {
		if err := a.storeWebDAVPassword(syncLANTokenSecretKey(a.vault.Root), cfg.LANClient.BearerToken); err != nil {
			return err
		}
	}
	cfg.BaseURL = strings.TrimSpace(cfg.BaseURL)
	cfg.Username = strings.TrimSpace(cfg.Username)
	cfg.RemotePath = strings.TrimSpace(cfg.RemotePath)
	cfg.OAuthClientID = strings.TrimSpace(cfg.OAuthClientID)
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return asterdoc.WriteFileAtomic(cfgPath, data)
}

func (a *app) newSyncClient(cfg syncHostConfig) (syncengine.RemoteStore, error) {
	prov := shell.NormalizeSyncProvider(cfg.Provider)
	switch prov {
	case shell.SyncProviderOneDrive:
		oa, err := a.newOAuthClientForProvider(cfg)
		if err != nil {
			return nil, err
		}
		return syncengine.NewOneDriveStore(syncengine.OneDriveConfig{
			RemoteRoot:   firstNonEmptyString(cfg.RemotePath, "/AsterLab"),
			UseAppFolder: true,
			OAuth:        oa,
			HTTPClient:   a.effectiveSyncHTTPClient(),
		})
	case shell.SyncProviderGDrive:
		oa, err := a.newOAuthClientForProvider(cfg)
		if err != nil {
			return nil, err
		}
		return syncengine.NewGoogleDriveStore(syncengine.GoogleDriveConfig{
			RemoteRoot:       firstNonEmptyString(cfg.RemotePath, "/AsterLab"),
			UseAppDataFolder: true,
			OAuth:            oa,
			HTTPClient:       a.effectiveSyncHTTPClient(),
		})
	default:
		if strings.TrimSpace(cfg.BaseURL) == "" {
			return nil, errors.New("sync: WebDAV URL is required")
		}
		return syncengine.NewWebDAVClient(syncengine.WebDAVConfig{
			BaseURL:           effectiveWebDAVBaseURL(cfg.BaseURL, cfg.RemotePath),
			Username:          cfg.Username,
			Password:          cfg.Password,
			ForceNutstoreMode: cfg.ForceNutstoreMode,
			HTTPClient:        a.effectiveSyncHTTPClient(),
		})
	}
}

func (a *app) newSyncEngine(cfg syncHostConfig) (*syncengine.Engine, error) {
	if a == nil || a.vault == nil || strings.TrimSpace(a.vault.Root) == "" {
		return nil, errors.New("sync: no active vault")
	}
	client, err := a.newSyncClient(cfg)
	if err != nil {
		return nil, err
	}
	pol := cfg.downloadPolicy()
	if a.syncPolicyOverride != nil {
		pol = *a.syncPolicyOverride
	}
	eng, err := syncengine.NewEngine(a.vault.Root, client, pol, cfg.DeviceID)
	if err != nil {
		return nil, err
	}
	if keyID, priv, _, kErr := a.loadVaultSignerKey(cfg.DeviceID); kErr == nil {
		eng.SignerKeyID = keyID
		eng.SignerPrivKey = priv
	}
	return eng, nil
}

// runLANSyncNow executes one signed manifest-driven sync pass against the paired Desktop LAN host.
func (a *app) runLANSyncNow(ctx context.Context) (syncengine.SyncReport, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	a.syncRunMu.Lock()
	defer a.syncRunMu.Unlock()

	cfg, err := a.loadSyncConfig()
	if err != nil {
		return syncengine.SyncReport{}, err
	}
	if cfg.LANClient == nil || strings.TrimSpace(cfg.LANClient.BaseURL) == "" {
		return syncengine.SyncReport{}, errors.New("lan sync: no paired desktop host")
	}
	clientCfg := *cfg.LANClient
	if strings.TrimSpace(clientCfg.BearerToken) == "" {
		clientCfg.BearerToken = a.loadWebDAVPassword(syncLANTokenSecretKey(a.vault.Root))
	}
	store, err := syncengine.NewLANRemoteStore(clientCfg)
	if err != nil {
		return syncengine.SyncReport{}, err
	}
	pol := cfg.downloadPolicy()
	if a.syncPolicyOverride != nil {
		pol = *a.syncPolicyOverride
	}
	eng, err := syncengine.NewEngine(a.vault.Root, store, pol, cfg.DeviceID)
	if err != nil {
		return syncengine.SyncReport{}, err
	}
	trusted := map[string]ed25519.PublicKey{}
	if keyID, priv, _, kErr := a.loadVaultSignerKey(cfg.DeviceID); kErr == nil {
		eng.SignerKeyID = keyID
		eng.SignerPrivKey = priv
		if pub, ok := priv.Public().(ed25519.PublicKey); ok {
			trusted[keyID] = pub
		}
	}
	if pubHex := strings.TrimSpace(clientCfg.HostPubKeyHex); pubHex != "" {
		if raw, dErr := hex.DecodeString(pubHex); dErr == nil && len(raw) == ed25519.PublicKeySize {
			hostPub := ed25519.PublicKey(raw)
			if hid := sanitizeSyncSignerKeyID(clientCfg.HostDeviceID); hid != "" {
				trusted[hid] = hostPub
			}
			if rawID := strings.TrimSpace(clientCfg.HostDeviceID); rawID != "" {
				trusted[rawID] = hostPub
			}
		}
	}
	if len(trusted) > 0 {
		eng.TrustedPubKeys = trusted
		eng.RequireSignedManifest = true
	}

	report, syncErr := eng.Sync(ctx)
	if len(report.TamperAlerts) > 0 {
		a.recordTamperAlerts(report.TamperAlerts)
	}
	if syncErr != nil {
		rawErr := syncErr.Error()
		cfg.LastError = formatSyncErrorZH(rawErr)
		_ = a.saveSyncConfig(cfg)
		if len(report.TamperAlerts) == 0 && isBlockingSyncErr(syncErr) {
			revoked := isRevokedSyncErr(syncErr)
			title := "同步安全拦截"
			kind := "tamper"
			if revoked {
				title = "设备配对已失效"
				kind = "revoked"
			}
			a.postUI(func() {
				if a.shell != nil {
					a.shell.OpenSyncAlertModal(title, cfg.LastError, nil, rawErr, kind, revoked, !revoked)
				}
			})
		}
		return report, syncErr
	}
	cfg.LastSyncAt = time.Now().UTC().Format(time.RFC3339)
	cfg.LastError = ""
	cfg.LastVaultRevision = report.VaultRevision
	_ = a.saveSyncConfig(cfg)

	if len(report.DownloadedOriginals) > 0 || len(report.DeletedLocal) > 0 || report.MergedPantry || len(report.Conflicts) > 0 {
		a.postUI(func() {
			if a.docStore != nil {
				a.docStore.ReloadAllExternalChanged()
			}
			if report.MergedPantry && a.tools != nil {
				a.tools.ReloadPantry()
			}
			a.refreshVaultTreeAndCalendar()
		})
	}
	if len(report.Conflicts) > 0 {
		a.postUI(func() {
			if a.shell != nil {
				a.hydrateSyncShellState()
				a.shell.OpenSyncConflictModal(0)
			}
		})
	}
	return report, nil
}

// testSyncConnection verifies remote connectivity and credentials.
func (a *app) testSyncConnection(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	cfg, err := a.loadSyncConfig()
	if err != nil {
		return err
	}
	client, err := a.newSyncClient(cfg)
	if err != nil {
		return err
	}
	return client.TestConnection(ctx)
}

// runSyncNow executes one full manifest-driven sync pass against the configured remote backend.
func (a *app) runSyncNow(ctx context.Context) (syncengine.SyncReport, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	a.syncRunMu.Lock()
	defer a.syncRunMu.Unlock()

	cfg, err := a.loadSyncConfig()
	if err != nil {
		return syncengine.SyncReport{}, err
	}
	prov := shell.NormalizeSyncProvider(cfg.Provider)
	if prov == shell.SyncProviderWebDAV && !cfg.Enabled && strings.TrimSpace(cfg.BaseURL) == "" {
		return syncengine.SyncReport{}, errors.New("sync: synchronization is not configured")
	}
	eng, err := a.newSyncEngine(cfg)
	if err != nil {
		return syncengine.SyncReport{}, err
	}
	report, syncErr := eng.Sync(ctx)
	if len(report.TamperAlerts) > 0 {
		a.recordTamperAlerts(report.TamperAlerts)
	}
	if syncErr != nil {
		rawErr := syncErr.Error()
		cfg.LastError = formatSyncErrorZH(rawErr)
		_ = a.saveSyncConfig(cfg)
		if len(report.TamperAlerts) == 0 && isBlockingSyncErr(syncErr) {
			revoked := isRevokedSyncErr(syncErr)
			title := "同步安全拦截"
			kind := "tamper"
			if revoked {
				title = "设备配对已失效"
				kind = "revoked"
			}
			a.postUI(func() {
				if a.shell != nil {
					a.shell.OpenSyncAlertModal(title, cfg.LastError, nil, rawErr, kind, revoked, !revoked)
				}
			})
		}
		return report, syncErr
	}
	cfg.LastSyncAt = time.Now().UTC().Format(time.RFC3339)
	cfg.LastError = ""
	cfg.LastVaultRevision = report.VaultRevision
	_ = a.saveSyncConfig(cfg)

	if len(report.DownloadedOriginals) > 0 || len(report.DeletedLocal) > 0 || report.MergedPantry || len(report.Conflicts) > 0 {
		a.postUI(func() {
			if a.docStore != nil {
				a.docStore.ReloadAllExternalChanged()
			}
			if report.MergedPantry && a.tools != nil {
				a.tools.ReloadPantry()
			}
			a.refreshVaultTreeAndCalendar()
		})
	}
	if len(report.Conflicts) > 0 {
		a.postUI(func() {
			if a.shell != nil {
				a.hydrateSyncShellState()
				a.shell.OpenSyncConflictModal(0)
			}
		})
	}
	return report, nil
}

// clearLocalOriginalsCache removes synced lossless local originals while keeping
// preview sidecars intact to free mobile storage without deleting remote data.
func (a *app) clearLocalOriginalsCache() (syncengine.CacheClearResult, error) {
	if a == nil || a.vault == nil || strings.TrimSpace(a.vault.Root) == "" {
		return syncengine.CacheClearResult{}, errors.New("sync: no active vault")
	}
	cfg, err := a.loadSyncConfig()
	if err != nil {
		cfg = defaultSyncHostConfig()
	}
	baseURL := strings.TrimSpace(cfg.BaseURL)
	if baseURL == "" {
		// ClearLocalOriginalsCache operates purely on local `.asterlab/sync-state.json` and `assets/`.
		baseURL = "http://127.0.0.1/offline"
	}
	client, err := syncengine.NewWebDAVClient(syncengine.WebDAVConfig{
		BaseURL:    baseURL,
		HTTPClient: a.effectiveSyncHTTPClient(),
	})
	if err != nil {
		return syncengine.CacheClearResult{}, err
	}
	eng, err := syncengine.NewEngine(a.vault.Root, client, cfg.downloadPolicy(), cfg.DeviceID)
	if err != nil {
		return syncengine.CacheClearResult{}, err
	}
	return eng.ClearLocalOriginalsCache()
}

// fetchAssetOriginalOnDemand downloads and SHA-256-verifies a deferred lossless asset
// original into `<Vault>/<relPath>`.
func (a *app) fetchAssetOriginalOnDemand(ctx context.Context, relPath string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	cfg, err := a.loadSyncConfig()
	if err != nil {
		return err
	}
	eng, err := a.newSyncEngine(cfg)
	if err != nil {
		return err
	}
	if err := eng.FetchOriginalOnDemand(ctx, relPath); err != nil {
		return err
	}
	a.refreshVaultTreeAndCalendar()
	return nil
}

const conflictBackupDirRel = ".asterlab/history/conflict-backup"

// archiveConflictBackup saves a timestamped copy of the overwritten losing file
// under `.asterlab/history/conflict-backup/` (excluded from sync manifests via
// `.asterlab/history/` in syncengine.IsSyncIgnored) before resolving a conflict.
func (a *app) archiveConflictBackup(normRel string, data []byte, side string) (string, error) {
	if a == nil || a.vault == nil || strings.TrimSpace(a.vault.Root) == "" {
		return "", errors.New("sync: no active vault")
	}
	backupDir := filepath.Join(a.vault.Root, filepath.FromSlash(conflictBackupDirRel))
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return "", err
	}
	stamp := time.Now().UTC().Format("20060102-150405.000")
	safeSide := strings.ToLower(strings.TrimSpace(side))
	if safeSide == "" {
		safeSide = "loser"
	}
	safeName := strings.ReplaceAll(normRel, "/", "__")
	safeName = strings.ReplaceAll(safeName, "\\", "__")
	fileName := fmt.Sprintf("%s_%s_%s", stamp, safeSide, safeName)
	destAbs := filepath.Join(backupDir, fileName)
	for n := 2; ; n++ {
		if _, err := os.Stat(destAbs); os.IsNotExist(err) {
			break
		}
		fileName = fmt.Sprintf("%s_%d_%s_%s", stamp, n, safeSide, safeName)
		destAbs = filepath.Join(backupDir, fileName)
	}
	if err := asterdoc.WriteFileAtomic(destAbs, data); err != nil {
		return "", err
	}
	return conflictBackupDirRel + "/" + fileName, nil
}

// resolveSyncConflict resolves a `.sync-conflict-...` file created during concurrent edits:
//   - "local" / "keep_local": archive losing remote copy, keep local file, and remove conflict copy.
//   - "remote" / "keep_remote": archive losing local copy, snapshot local file, promote conflict copy over it, and remove conflict copy.
//   - "both" / "keep_both": rename the conflict copy to a regular non-conflict `.md` file so both are kept.
func (a *app) resolveSyncConflict(relPath, conflictCopyPath, keepSide string) error {
	if a == nil || a.vault == nil || strings.TrimSpace(a.vault.Root) == "" {
		return errors.New("sync: no active vault")
	}
	normTarget, err := syncengine.NormalizeVaultPath(relPath)
	if err != nil {
		return err
	}
	normConflict, err := syncengine.NormalizeVaultPath(conflictCopyPath)
	if err != nil {
		return err
	}
	targetAbs := filepath.Join(a.vault.Root, filepath.FromSlash(normTarget))
	conflictAbs := filepath.Join(a.vault.Root, filepath.FromSlash(normConflict))

	var resolvedToast string
	switch strings.ToLower(strings.TrimSpace(keepSide)) {
	case "local", "keep_local":
		if remoteData, rErr := os.ReadFile(conflictAbs); rErr == nil {
			if _, bErr := a.archiveConflictBackup(normTarget, remoteData, "remote"); bErr != nil {
				return fmt.Errorf("sync: backup losing remote version: %w", bErr)
			}
		} else if !errors.Is(rErr, os.ErrNotExist) {
			return rErr
		}
		if err := os.Remove(conflictAbs); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		resolvedToast = "已保留本机版本，已留存历史备份"
	case "remote", "keep_remote", "use_remote":
		remoteData, err := os.ReadFile(conflictAbs)
		if err != nil {
			return err
		}
		if localData, rErr := os.ReadFile(targetAbs); rErr == nil {
			if _, bErr := a.archiveConflictBackup(normTarget, localData, "local"); bErr != nil {
				return fmt.Errorf("sync: backup losing local version: %w", bErr)
			}
		} else if !errors.Is(rErr, os.ErrNotExist) {
			return rErr
		}
		_, _, _ = a.snapshotDocFile(normTarget, "pre-conflict-resolve", true)
		if err := asterdoc.WriteFileAtomic(targetAbs, remoteData); err != nil {
			return err
		}
		if err := os.Remove(conflictAbs); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if a.docStore != nil {
			a.docStore.Evict(normTarget)
			// Re-open immediately so resetLiveDraftCachesForFile hydrates open views with
			// the promoted remote document while the evicted stale debounce timer stays detached.
			_, _ = a.docStore.Open(normTarget)
		}
		a.resetLiveDraftCachesForFile(normTarget)
		resolvedToast = "已采用对端版本，已留存历史备份"
	case "open_copy":
		a.openVaultFileInActivePane(normConflict, filepath.Base(normConflict))
		return nil
	case "both", "keep_both":
		ext := filepath.Ext(normTarget)
		stem := strings.TrimSuffix(normTarget, ext)
		devLabel := parseConflictRemoteDeviceLabel(normConflict)
		if devLabel == "" || devLabel == "对端设备" {
			devLabel = "对端"
		}
		stamp := time.Now().Local().Format("15-04")
		if info, stErr := os.Stat(conflictAbs); stErr == nil {
			stamp = info.ModTime().Local().Format("15-04")
		}
		var destAbs string
		baseCand := fmt.Sprintf("%s (来自 %s %s)%s", stem, devLabel, stamp, ext)
		if _, stErr := os.Stat(filepath.Join(a.vault.Root, filepath.FromSlash(baseCand))); errors.Is(stErr, os.ErrNotExist) {
			destAbs = filepath.Join(a.vault.Root, filepath.FromSlash(baseCand))
		} else {
			for n := 2; ; n++ {
				candRel := fmt.Sprintf("%s (来自 %s %s %d)%s", stem, devLabel, stamp, n, ext)
				candAbs := filepath.Join(a.vault.Root, filepath.FromSlash(candRel))
				if _, stErr := os.Stat(candAbs); errors.Is(stErr, os.ErrNotExist) {
					destAbs = candAbs
					break
				}
			}
		}
		if err := os.Rename(conflictAbs, destAbs); err != nil {
			return err
		}
		resolvedToast = "已保留两份文档"
	default:
		return fmt.Errorf("sync: unsupported conflict resolution %q", keepSide)
	}

	if a.vaultIndex != nil {
		if raw, rErr := os.ReadFile(targetAbs); rErr == nil {
			a.vaultIndex.UpsertSource(normTarget, string(raw))
		}
	}
	a.refreshVaultTreeAndCalendar()
	if resolvedToast != "" && a.shell != nil {
		a.postUI(func() {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: resolvedToast})
		})
	}
	return nil
}

// generateAssetPreviewSidecar builds a compact JPEG preview sidecar inside
// `<Vault>/.asterlab/previews/<sha256>.jpg` for a Vault-relative raster asset
// so mobile clients and sync previews stay lightweight while keeping the lossless original.
func (a *app) generateAssetPreviewSidecar(relAssetPath string) (string, error) {
	if a == nil || a.vault == nil || strings.TrimSpace(a.vault.Root) == "" {
		return "", errors.New("sync: no active vault")
	}
	abs := a.vault.AbsPath(relAssetPath)
	data, err := os.ReadFile(abs)
	if err != nil {
		return "", err
	}
	prevBytes, _, ok, err := syncengine.GeneratePreviewJPEG(data, syncengine.DefaultPreviewMaxDim, syncengine.DefaultPreviewQuality)
	if err != nil || !ok {
		return "", err
	}
	sha := syncengine.SHA256Bytes(data)
	prevRel := syncengine.CanonicalPreviewPath(sha)
	prevAbs := filepath.Join(a.vault.Root, filepath.FromSlash(prevRel))
	if err := asterdoc.WriteFileAtomic(prevAbs, prevBytes); err != nil {
		return "", err
	}
	return prevRel, nil
}

// hydrateSyncShellState pushes persisted sync settings, cache usage, and conflict items into `a.shell`.
func (a *app) hydrateSyncShellState() {
	if a == nil || a.shell == nil || a.vault == nil || strings.TrimSpace(a.vault.Root) == "" {
		return
	}
	cfg, err := a.loadSyncConfig()
	if err != nil {
		cfg = defaultSyncHostConfig()
	}
	if cfg.LANHostEnabled && a.activeLANHost() == nil {
		lanHostsMu.Lock()
		alreadyTried := lanAutoStartedByApp[a] == a.vault.Root
		if !alreadyTried {
			lanAutoStartedByApp[a] = a.vault.Root
		}
		lanHostsMu.Unlock()
		if !alreadyTried {
			if err := a.startLANHost(); err == nil {
				if reloaded, rErr := a.loadSyncConfig(); rErr == nil {
					cfg = reloaded
				}
			}
		}
	}
	thMB := int(cfg.ThresholdBytes >> 20)
	switch thMB {
	case 1, 2, 5, 10:
	default:
		thMB = 2
	}
	prevSS := a.shell.SyncSettings
	lanHost := a.activeLANHost()
	var (
		lanRunning    bool
		lanAddr       string
		lanFP         string
		lanCode       string
		lanURI        string
		lanExpires    string
		lanQRMatrix   [][]bool
		lanPeersView  []shell.LANPeerView
		connectedHost string
	)
	if lanHost != nil && lanHost.Running() {
		lanRunning = true
		lanAddr = lanHost.ListenURL()
		lanFP = lanHost.TLSFingerprint()
		if ticket, ok := lanHost.CurrentPairingTicket(); ok {
			lanCode = ticket.Code
			lanURI = ticket.URI
			lanExpires = ticket.ExpiresAt.Local().Format("15:04")
			if mat, qErr := syncengine.EncodeQRMatrix(ticket.URI); qErr == nil {
				lanQRMatrix = mat
			}
		}
		for _, p := range lanHost.TrustedPeers() {
			pairedAt := p.PairedAt
			if tParsed, pErr := time.Parse(time.RFC3339, p.PairedAt); pErr == nil {
				pairedAt = tParsed.Local().Format("01-02 15:04")
			}
			lastAt := p.LastSyncAt
			if tParsed, pErr := time.Parse(time.RFC3339, p.LastSyncAt); pErr == nil {
				lastAt = tParsed.Local().Format("01-02 15:04")
			}
			lanPeersView = append(lanPeersView, shell.LANPeerView{
				DeviceID:   p.DeviceID,
				DeviceName: p.DeviceName,
				PairedAt:   pairedAt,
				LastSyncAt: lastAt,
			})
		}
	}
	if cfg.LANClient != nil && strings.TrimSpace(cfg.LANClient.BaseURL) != "" {
		hostLabel := strings.TrimSpace(cfg.LANClient.HostVaultName)
		if hostLabel != "" {
			connectedHost = fmt.Sprintf("%s (%s)", hostLabel, strings.TrimPrefix(cfg.LANClient.BaseURL, "https://"))
		} else {
			connectedHost = cfg.LANClient.BaseURL
		}
	}
	tamperCount, tamperSummary := a.currentTamperAlerts()

	providerVal := strings.TrimSpace(cfg.Provider)
	if providerVal == "" {
		providerVal = shell.SyncProviderLAN
	} else {
		providerVal = shell.NormalizeSyncProvider(providerVal)
	}

	rawCands := syncengine.ListLANIPv4Candidates()
	adapterOpts := make([]shell.LANAdapterOption, 0, len(rawCands))
	for _, c := range rawCands {
		adapterOpts = append(adapterOpts, shell.LANAdapterOption{
			Name:      c.Name,
			IP:        c.IP,
			Preferred: c.Preferred,
		})
	}

	a.shell.SyncSettings = shell.SyncSettings{
		Provider:             providerVal,
		Enabled:              cfg.Enabled,
		Endpoint:             cfg.BaseURL,
		Username:             cfg.Username,
		Password:             cfg.Password,
		RemotePath:           firstNonEmptyString(cfg.RemotePath, "/AsterLab"),
		AutoIntervalMin:      cfg.AutoIntervalMin,
		ImagePolicy:          shell.NormalizeImagePolicy(string(cfg.PolicyMode)),
		ImageThresholdMB:     thMB,
		WiFiOnlyOriginals:    cfg.WiFiOnlyForOriginals,
		OAuthClientID:        cfg.OAuthClientID,
		OAuthAuthorized:      cfg.OAuthAuthorized || a.loadOAuthTokens(cfg.Provider).RefreshToken != "" || a.loadOAuthTokens(cfg.Provider).AccessToken != "",
		OAuthAccountHint:     cfg.OAuthAccountHint,
		OAuthUserCode:        prevSS.OAuthUserCode,
		OAuthVerifyURL:       prevSS.OAuthVerifyURL,
		OAuthPending:         prevSS.OAuthPending,
		LANHostRunning:       lanRunning,
		LANHostAddr:          lanAddr,
		LANPreferredIP:       cfg.LANPreferredIP,
		LANAdapterCandidates: adapterOpts,
		LANPairingCode:       lanCode,
		LANPairingURI:        lanURI,
		LANPairingQRMatrix:   lanQRMatrix,
		LANPairingExpiresAt:  lanExpires,
		LANTLSFingerprint:    lanFP,
		LANPeerTarget:        prevSS.LANPeerTarget,
		LANPeerCode:          prevSS.LANPeerCode,
		LANConnectedHost:     connectedHost,
		LANPairedPeers:       lanPeersView,
		TamperAlertCount:     tamperCount,
		TamperAlertSummary:   tamperSummary,
		CloudBetaExpanded:    prevSS.CloudBetaExpanded,
	}

	var cacheMB float64
	if client, cErr := syncengine.NewWebDAVClient(syncengine.WebDAVConfig{BaseURL: "http://127.0.0.1/offline"}); cErr == nil {
		if eng, eErr := syncengine.NewEngine(a.vault.Root, client, cfg.downloadPolicy(), cfg.DeviceID); eErr == nil {
			if usedBytes, _, uErr := eng.LocalOriginalsCacheUsage(); uErr == nil {
				cacheMB = float64(usedBytes) / (1024 * 1024)
			}
		}
	}

	conflicts := a.scanVaultSyncConflicts()
	a.shell.SyncConflicts = conflicts

	status := "idle"
	if cfg.LastError != "" {
		status = "error"
	} else if len(conflicts) > 0 {
		status = "conflict"
	} else if cfg.LastSyncAt != "" {
		status = "synced"
	}
	lastSyncText := "从未同步"
	if cfg.LastSyncAt != "" {
		if tParsed, pErr := time.Parse(time.RFC3339, cfg.LastSyncAt); pErr == nil {
			lastSyncText = tParsed.Local().Format("01-02 15:04")
		} else {
			lastSyncText = cfg.LastSyncAt
		}
	}
	a.shell.SyncState = shell.SyncStateSummary{
		Status:                status,
		LastSyncText:          lastSyncText,
		LocalOriginalsCacheMB: cacheMB,
		ErrorText:             formatSyncErrorZH(cfg.LastError),
	}
}

func parseConflictRemoteDeviceLabel(conflictRel string) string {
	base := filepath.Base(conflictRel)
	idx := strings.Index(base, ".sync-conflict-")
	if idx < 0 {
		return "对端设备"
	}
	rest := base[idx+len(".sync-conflict-"):]
	ext := filepath.Ext(rest)
	rest = strings.TrimSuffix(rest, ext)
	// Expected formats:
	//  - <device>-YYYYMMDD-HHMMSS (from sync.go)
	//  - <device>-YYYYMMDDTHHMMSSZ (legacy)
	parts := strings.Split(rest, "-")
	if len(parts) >= 3 {
		last := parts[len(parts)-1]
		prev := parts[len(parts)-2]
		if len(prev) == 8 && len(last) == 6 && isAllDigits(prev) && isAllDigits(last) {
			return strings.Join(parts[:len(parts)-2], "-")
		}
	}
	if len(parts) >= 2 {
		last := parts[len(parts)-1]
		if len(last) >= 15 && strings.Contains(last, "T") {
			return strings.Join(parts[:len(parts)-1], "-")
		}
	}
	if strings.TrimSpace(rest) != "" {
		return rest
	}
	return "对端设备"
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func extractConflictDocSummary(absPath, fallbackRel string) (title string, modTime string, sizeBytes int64, preview string) {
	title = strings.TrimSuffix(filepath.Base(fallbackRel), filepath.Ext(fallbackRel))
	info, err := os.Stat(absPath)
	if err == nil {
		modTime = info.ModTime().Local().Format("2006-01-02 15:04:05")
		sizeBytes = info.Size()
	}
	data, rErr := os.ReadFile(absPath)
	if rErr != nil {
		return title, modTime, sizeBytes, ""
	}
	if sizeBytes == 0 {
		sizeBytes = int64(len(data))
	}
	text := string(data)
	// Extract title from frontmatter or first markdown heading if present.
	inFM := false
	var bodyLines []string
	for i, rawLine := range strings.Split(text, "\n") {
		line := strings.TrimSpace(rawLine)
		if i == 0 && line == "---" {
			inFM = true
			continue
		}
		if inFM {
			if line == "---" {
				inFM = false
				continue
			}
			if strings.HasPrefix(line, "title:") {
				v := strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "title:")), `"'`)
				if v != "" {
					title = v
				}
			}
			continue
		}
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "# ") && title == strings.TrimSuffix(filepath.Base(fallbackRel), filepath.Ext(fallbackRel)) {
			title = strings.TrimSpace(strings.TrimPrefix(line, "# "))
		}
		bodyLines = append(bodyLines, line)
		if len(bodyLines) >= 6 {
			break
		}
	}
	joined := strings.Join(bodyLines, " ")
	if utf8.RuneCountInString(joined) > 120 {
		runes := []rune(joined)
		joined = string(runes[:120]) + "…"
	}
	return title, modTime, sizeBytes, joined
}

func (a *app) scanVaultSyncConflicts() []shell.SyncConflictItem {
	if a == nil || a.vault == nil || strings.TrimSpace(a.vault.Root) == "" {
		return nil
	}
	localDeviceLabel := "当前设备（电脑）"
	if isMobileRuntime() {
		localDeviceLabel = "当前设备（手机）"
	}
	var out []shell.SyncConflictItem
	_ = filepath.WalkDir(a.vault.Root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d == nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if name == ".asterlab" || name == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, rErr := filepath.Rel(a.vault.Root, path)
		if rErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if !syncengine.IsConflictCopyPath(rel) {
			return nil
		}
		baseRel := rel
		if idx := strings.Index(baseRel, ".sync-conflict-"); idx > 0 {
			ext := filepath.Ext(baseRel)
			baseRel = baseRel[:idx] + ext
		}
		baseAbs := filepath.Join(a.vault.Root, filepath.FromSlash(baseRel))
		localTitle, localMod, localSize, localPrev := extractConflictDocSummary(baseAbs, baseRel)
		_, remoteMod, remoteSize, remotePrev := extractConflictDocSummary(path, baseRel)
		det := remoteMod
		if det == "" {
			if info, stErr := d.Info(); stErr == nil {
				det = info.ModTime().Local().Format("2006-01-02 15:04:05")
			}
		}
		out = append(out, shell.SyncConflictItem{
			RelPath:           baseRel,
			ConflictPath:      rel,
			DetectedAt:        det,
			Title:             localTitle,
			LocalDeviceLabel:  localDeviceLabel,
			LocalModTime:      localMod,
			LocalSizeBytes:    localSize,
			LocalPreview:      localPrev,
			RemoteDeviceLabel: parseConflictRemoteDeviceLabel(rel),
			RemoteModTime:     remoteMod,
			RemoteSizeBytes:   remoteSize,
			RemotePreview:     remotePrev,
		})
		return nil
	})
	return out
}

// wireSyncAndBackupShellCallbacks connects Shell's M2 Sync, Conflict Resolution,
// Originals Cache, and Full-Vault Zip Backup/Restore actions to `sync_host` & `recovery_host`.
func (a *app) wireSyncAndBackupShellCallbacks() {
	if a == nil || a.shell == nil {
		return
	}
	applySettingsFromShell := func() (syncHostConfig, error) {
		cur, _ := a.loadSyncConfig()
		ss := a.shell.SyncSettings
		pol := ss.ToDownloadPolicy(isMobileRuntime())
		cur.Provider = shell.NormalizeSyncProvider(ss.Provider)
		cur.Enabled = ss.Enabled
		cur.BaseURL = strings.TrimSpace(ss.Endpoint)
		cur.Username = strings.TrimSpace(ss.Username)
		cur.Password = ss.Password
		cur.RemotePath = strings.TrimSpace(ss.RemotePath)
		cur.AutoIntervalMin = ss.AutoIntervalMin
		cur.OAuthClientID = strings.TrimSpace(ss.OAuthClientID)
		cur.PolicyMode = pol.Mode
		cur.ThresholdBytes = pol.ThresholdBytes
		cur.WiFiOnlyForOriginals = pol.WiFiOnlyForOriginals
		err := a.saveSyncConfig(cur)
		return cur, err
	}

	a.shell.OnSaveSyncSettings = func() {
		cur, err := applySettingsFromShell()
		if err != nil {
			a.shell.SyncState.Status = "error"
			a.shell.SyncState.ErrorText = err.Error()
			return
		}
		a.configureAutoSyncTicker(cur)
		a.hydrateSyncShellState()
	}
	a.shell.OnTestSyncConnection = func() {
		if _, err := applySettingsFromShell(); err != nil {
			a.shell.SyncState.Status = "error"
			a.shell.SyncState.ErrorText = formatSyncErrorZH(err.Error())
			return
		}
		a.shell.SyncState.Status = "syncing"
		a.shell.SyncState.ErrorText = ""
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			err := a.testSyncConnection(ctx)
			a.postUI(func() {
				if a.shell == nil {
					return
				}
				if err != nil {
					a.shell.SyncState.Status = "error"
					a.shell.SyncState.ErrorText = formatSyncErrorZH(err.Error())
				} else {
					a.shell.SyncState.ErrorText = ""
					a.shell.SyncState.Status = "idle"
				}
				a.shell.Invalidate()
			})
		}()
	}
	a.shell.OnTriggerSyncNow = func() {
		_, _ = applySettingsFromShell()
		a.shell.SyncState.Status = "syncing"
		a.shell.SyncState.ErrorText = ""
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			report, err := a.runSyncNow(ctx)
			a.postUI(func() {
				if a.shell == nil {
					return
				}
				a.hydrateSyncShellState()
				if err != nil {
					a.shell.SyncState.Status = "error"
					a.shell.SyncState.ErrorText = formatSyncErrorZH(err.Error())
				} else if len(report.Conflicts) > 0 {
					a.shell.SyncState.Status = "conflict"
				} else {
					a.shell.SyncState.Status = "synced"
				}
				a.shell.Invalidate()
			})
		}()
	}
	a.shell.OnStartCloudOAuth = func(provider string) {
		cur, err := applySettingsFromShell()
		if err != nil {
			a.shell.SyncState.Status = "error"
			a.shell.SyncState.ErrorText = err.Error()
			return
		}
		cur.Provider = shell.NormalizeSyncProvider(provider)
		oa, oErr := a.newOAuthClientForProvider(cur)
		if oErr != nil {
			a.shell.SyncState.Status = "error"
			a.shell.SyncState.ErrorText = oErr.Error()
			return
		}
		if a.syncOAuthCancel != nil {
			a.syncOAuthCancel()
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		a.syncOAuthCancel = cancel
		a.shell.SyncSettings.OAuthPending = true
		a.shell.SyncState.ErrorText = ""

		go func() {
			defer cancel()
			ch, err := oa.StartDeviceCode(ctx)
			if err != nil {
				a.postUI(func() {
					if a.shell == nil {
						return
					}
					a.shell.SyncSettings.OAuthPending = false
					a.shell.SyncState.Status = "error"
					a.shell.SyncState.ErrorText = formatSyncErrorZH(err.Error())
					a.shell.Invalidate()
				})
				return
			}
			a.postUI(func() {
				if a.shell == nil {
					return
				}
				a.shell.SyncSettings.OAuthUserCode = ch.UserCode
				a.shell.SyncSettings.OAuthVerifyURL = ch.VerificationURI
				a.shell.Invalidate()
			})

			interval := time.Duration(max(ch.Interval, 2)) * time.Second
			for ctx.Err() == nil {
				select {
				case <-ctx.Done():
					return
				case <-time.After(interval):
				}
				toks, pending, slowDown, pErr := oa.PollDeviceCodeOnce(ctx, ch.DeviceCode)
				if pErr != nil {
					a.postUI(func() {
						if a.shell == nil {
							return
						}
						a.shell.SyncSettings.OAuthPending = false
						a.shell.SyncSettings.OAuthUserCode = ""
						a.shell.SyncState.Status = "error"
						a.shell.SyncState.ErrorText = formatSyncErrorZH(pErr.Error())
						a.shell.Invalidate()
					})
					return
				}
				if slowDown {
					interval += 3 * time.Second
					continue
				}
				if pending {
					continue
				}
				_ = a.storeOAuthTokens(cur.Provider, toks)
				cur.OAuthAuthorized = true
				_ = a.saveSyncConfig(cur)
				a.postUI(func() {
					if a.shell == nil {
						return
					}
					a.shell.SyncSettings.OAuthPending = false
					a.shell.SyncSettings.OAuthUserCode = ""
					a.shell.SyncSettings.OAuthVerifyURL = ""
					a.shell.SyncSettings.OAuthAuthorized = true
					a.hydrateSyncShellState()
					a.shell.Invalidate()
				})
				return
			}
		}()
	}
	a.shell.OnDisconnectCloudOAuth = func(provider string) {
		if a.syncOAuthCancel != nil {
			a.syncOAuthCancel()
		}
		prov := shell.NormalizeSyncProvider(provider)
		_ = a.storeOAuthTokens(prov, syncengine.OAuthTokens{})
		if cur, err := a.loadSyncConfig(); err == nil {
			cur.OAuthAuthorized = false
			cur.OAuthAccountHint = ""
			_ = a.saveSyncConfig(cur)
		}
		a.shell.SyncSettings.OAuthAuthorized = false
		a.shell.SyncSettings.OAuthPending = false
		a.shell.SyncSettings.OAuthUserCode = ""
		a.shell.SyncSettings.OAuthAccountHint = ""
		a.hydrateSyncShellState()
	}
	a.shell.OnClearOriginalsCache = func() {
		res, err := a.clearLocalOriginalsCache()
		if err != nil {
			a.shell.SyncState.ErrorText = formatSyncErrorZH(err.Error())
			return
		}
		freedMB := float64(res.BytesFreed) / (1024 * 1024)
		a.hydrateSyncShellState()
		a.postUI(func() {
			a.shell.PushToast(kit.Toast{
				Tone:    kit.ToastInfo,
				Message: fmt.Sprintf("已释放 %.1f MB 原图缓存", freedMB),
			})
		})
	}
	a.shell.OnResolveSyncConflict = func(relPath, conflictPath, choice string) {
		if err := a.resolveSyncConflict(relPath, conflictPath, choice); err != nil {
			a.shell.SyncState.ErrorText = formatSyncErrorZH(err.Error())
			return
		}
		a.hydrateSyncShellState()
	}
	a.shell.OnToggleLANHost = func(enable bool) {
		if enable {
			if err := a.startLANHost(); err != nil {
				a.shell.SyncState.Status = "error"
				a.shell.SyncState.ErrorText = formatSyncErrorZH(err.Error())
				a.shell.SyncSettings.LANHostRunning = false
				a.shell.Invalidate()
				return
			}
			a.shell.SyncState.ErrorText = ""
		} else {
			a.stopActiveLANHost()
			if a.vault != nil {
				lanHostsMu.Lock()
				lanAutoStartedByApp[a] = a.vault.Root
				lanHostsMu.Unlock()
			}
			if cfg, err := a.loadSyncConfig(); err == nil {
				cfg.LANHostEnabled = false
				_ = a.saveSyncConfig(cfg)
			}
		}
		a.hydrateSyncShellState()
		a.shell.Invalidate()
	}
	a.shell.OnSelectLANAdapter = func(ip string) {
		ip = strings.TrimSpace(ip)
		if cfg, err := a.loadSyncConfig(); err == nil {
			cfg.LANPreferredIP = ip
			_ = a.saveSyncConfig(cfg)
		}
		if srv := a.activeLANHost(); srv != nil && srv.Running() {
			srv.SetPreferredHostIP(ip)
		}
		a.hydrateSyncShellState()
		a.shell.Invalidate()
	}
	a.shell.OnRefreshLANPairing = func() {
		srv := a.activeLANHost()
		if srv == nil || !srv.Running() {
			return
		}
		if _, err := srv.GeneratePairingTicket(lanPairingTicketTTL); err != nil {
			a.shell.SyncState.Status = "error"
			a.shell.SyncState.ErrorText = formatSyncErrorZH(err.Error())
		}
		a.hydrateSyncShellState()
		a.shell.Invalidate()
	}
	a.shell.OnPairLANHost = func(target, code string) {
		target = strings.TrimSpace(target)
		code = strings.TrimSpace(code)
		if target == "" {
			a.shell.SyncState.Status = "error"
			a.shell.SyncState.ErrorText = "请填写主机地址或粘贴扫码链接"
			a.shell.Invalidate()
			return
		}
		a.shell.SyncState.Status = "syncing"
		a.shell.SyncState.ErrorText = ""
		a.shell.SyncSettings.Provider = shell.SyncProviderLAN
		go func() {
			cfg, err := a.loadSyncConfig()
			if err != nil {
				cfg = defaultSyncHostConfig()
			}
			_, _, localPubHex, _ := a.loadVaultSignerKey(cfg.DeviceID)
			localName := cfg.DeviceID
			if host, hErr := os.Hostname(); hErr == nil && strings.TrimSpace(host) != "" {
				localName = strings.TrimSpace(host)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			peerCfg, pErr := syncengine.PairWithLANHost(ctx, target, code, cfg.DeviceID, localName, localPubHex)
			if pErr != nil {
				a.postUI(func() {
					if a.shell != nil {
						a.shell.SyncState.Status = "error"
						a.shell.SyncState.ErrorText = formatSyncErrorZH(pErr.Error())
						a.shell.Invalidate()
					}
				})
				return
			}
			if sErr := a.storeWebDAVPassword(syncLANTokenSecretKey(a.vault.Root), peerCfg.BearerToken); sErr != nil {
				a.postUI(func() {
					if a.shell != nil {
						a.shell.SyncState.Status = "error"
						a.shell.SyncState.ErrorText = formatSyncErrorZH(sErr.Error())
						a.shell.Invalidate()
					}
				})
				return
			}
			cfg.Provider = shell.SyncProviderLAN
			cfg.LANClient = &peerCfg
			cfg.LastError = ""
			_ = a.saveSyncConfig(cfg)
			a.postUI(func() {
				if a.shell != nil {
					a.shell.SyncSettings.LANPeerCode = ""
					a.hydrateSyncShellState()
					a.shell.Invalidate()
				}
			})
			syncCtx, syncCancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer syncCancel()
			report, syncErr := a.runLANSyncNow(syncCtx)
			a.postUI(func() {
				if a.shell == nil {
					return
				}
				a.hydrateSyncShellState()
				if syncErr != nil {
					a.shell.SyncState.Status = "error"
					a.shell.SyncState.ErrorText = formatSyncErrorZH(syncErr.Error())
				} else if len(report.Conflicts) > 0 {
					a.shell.SyncState.Status = "conflict"
				} else {
					a.shell.SyncState.Status = "synced"
				}
				a.shell.Invalidate()
			})
		}()
	}
	a.shell.OnRevokeLANPeer = func(deviceID string) {
		deviceID = strings.TrimSpace(deviceID)
		if deviceID == "" {
			return
		}
		if srv := a.activeLANHost(); srv != nil {
			if err := srv.RevokePeer(deviceID); err != nil {
				a.shell.SyncState.ErrorText = formatSyncErrorZH(err.Error())
			}
		} else if a.vault != nil && strings.TrimSpace(a.vault.Root) != "" {
			if peers, err := syncengine.LoadLANTrustedPeers(a.vault.Root); err == nil {
				filtered := make([]syncengine.LANTrustedPeer, 0, len(peers))
				for _, p := range peers {
					if p.DeviceID != deviceID {
						filtered = append(filtered, p)
					}
				}
				_ = syncengine.SaveLANTrustedPeers(a.vault.Root, filtered)
			}
		}
		a.hydrateSyncShellState()
		a.shell.Invalidate()
	}
	a.shell.OnDisconnectLANPeer = func() {
		if a.vault != nil && strings.TrimSpace(a.vault.Root) != "" {
			_ = a.storeWebDAVPassword(syncLANTokenSecretKey(a.vault.Root), "")
		}
		if cfg, err := a.loadSyncConfig(); err == nil {
			cfg.LANClient = nil
			_ = a.saveSyncConfig(cfg)
		}
		a.hydrateSyncShellState()
		a.shell.Invalidate()
	}
	a.shell.OnSyncLANNow = func() {
		a.shell.SyncState.Status = "syncing"
		a.shell.SyncState.ErrorText = ""
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			report, err := a.runLANSyncNow(ctx)
			a.postUI(func() {
				if a.shell == nil {
					return
				}
				a.hydrateSyncShellState()
				if err != nil {
					a.shell.SyncState.Status = "error"
					a.shell.SyncState.ErrorText = formatSyncErrorZH(err.Error())
				} else if len(report.Conflicts) > 0 {
					a.shell.SyncState.Status = "conflict"
				} else {
					a.shell.SyncState.Status = "synced"
				}
				a.shell.Invalidate()
			})
		}()
	}
	a.shell.OnVaultBackupZip = func() {
		dest, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Title:       "导出整库 .zip 备份",
			DefaultPath: fmt.Sprintf("AsterLab-Backup-%s.zip", time.Now().Format("20060102-1504")),
		})
		if err != nil || strings.TrimSpace(dest) == "" {
			return
		}
		if _, err := a.backupVaultToZip(dest); err != nil {
			a.syncErr = fmt.Sprintf("整库备份失败：%v", err)
		}
	}
	a.shell.OnVaultRestoreZip = func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title: "选择整库 .zip 备份文件恢复",
		})
		if err != nil || len(paths) == 0 || strings.TrimSpace(paths[0]) == "" {
			return
		}
		if _, err := a.restoreVaultFromZip(paths[0]); err != nil {
			a.syncErr = fmt.Sprintf("整库恢复失败：%v", err)
			return
		}
		a.hydrateSyncShellState()
		a.wireSyncAndBackupShellCallbacks()
	}
	if !testing.Testing() {
		if a.syncNetOff != nil {
			a.syncNetOff()
			a.syncNetOff = nil
		}
		st := mygo.Network.Status()
		networkMeteredVal.Store(st.Metered)
		networkMeteredCheckedAt.Store(networkMeteredNow().UnixNano())
		networkMeteredKnown.Store(true)
		a.syncNetOff = mygo.Network.OnChanged(func(next mygo.NetworkStatus) {
			networkMeteredVal.Store(next.Metered)
			networkMeteredCheckedAt.Store(networkMeteredNow().UnixNano())
			networkMeteredKnown.Store(true)
			a.postUI(func() {
				if a.shell != nil {
					a.shell.Invalidate()
				}
			})
		})
	}
	a.hydrateSyncShellState()
	if cfg, err := a.loadSyncConfig(); err == nil {
		a.configureAutoSyncTicker(cfg)
	}
}

func (a *app) configureAutoSyncTicker(cfg syncHostConfig) {
	if a.syncAutoStop != nil {
		close(a.syncAutoStop)
		a.syncAutoStop = nil
	}
	if testing.Testing() || !cfg.Enabled || cfg.AutoIntervalMin <= 0 {
		return
	}
	stop := make(chan struct{})
	a.syncAutoStop = stop
	interval := time.Duration(cfg.AutoIntervalMin) * time.Minute
	go func() {
		tk := time.NewTicker(interval)
		defer tk.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tk.C:
				ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
				_, err := a.runSyncNow(ctx)
				cancel()
				a.postUI(func() {
					if a.shell != nil {
						a.hydrateSyncShellState()
						if err != nil {
							a.shell.SyncState.Status = "error"
							a.shell.SyncState.ErrorText = formatSyncErrorZH(err.Error())
						}
						a.shell.Invalidate()
					}
				})
			}
		}
	}()
}
