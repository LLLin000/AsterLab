package updater

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	mygo "github.com/egoist/mygo"
	"github.com/egoist/mygo/netproxy"
)

// Build-time injected metadata (set via -ldflags "-X ...").
var (
	Version                   = "0.1.0-dev"
	Commit                    = "dev"
	Repo                      = "LLLin000/AsterLab"
	FeedBaseURL               = "https://release.asterlab.party"
	APIBaseURL                = "https://api.github.com"
	TrustedManifestPubKeyHex  = ""
	TrustedManifestPubKeysHex = ""
)

// TrustedReleasePublicKeys parses configured build-time Ed25519 release signing public keys.
// Multiple keys may be provided (comma- or whitespace-separated) in TrustedManifestPubKeysHex
// to support seamless key rotation.
func TrustedReleasePublicKeys() ([]ed25519.PublicKey, error) {
	var keys []ed25519.PublicKey
	addHex := func(raw string) error {
		h := strings.TrimSpace(raw)
		if h == "" {
			return nil
		}
		b, err := hex.DecodeString(h)
		if err != nil || len(b) != ed25519.PublicKeySize {
			return fmt.Errorf("updater: invalid trusted Ed25519 public key %q", h)
		}
		keys = append(keys, ed25519.PublicKey(b))
		return nil
	}
	if err := addHex(TrustedManifestPubKeyHex); err != nil {
		return nil, err
	}
	for _, part := range strings.FieldsFunc(TrustedManifestPubKeysHex, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n' || r == '\r'
	}) {
		if err := addHex(part); err != nil {
			return nil, err
		}
	}
	return keys, nil
}

func decodeEd25519Sig(sigRaw []byte) ([]byte, error) {
	if len(sigRaw) == ed25519.SignatureSize {
		return sigRaw, nil
	}
	s := strings.TrimSpace(string(sigRaw))
	if s == "" {
		return nil, errors.New("updater: empty Ed25519 signature")
	}
	if len(s) == ed25519.SignatureSize*2 {
		if b, err := hex.DecodeString(s); err == nil && len(b) == ed25519.SignatureSize {
			return b, nil
		}
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(s); err == nil && len(b) == ed25519.SignatureSize {
			return b, nil
		}
	}
	return nil, errors.New("updater: invalid Ed25519 signature encoding")
}

// VerifyManifestSignature verifies manifestRaw against sigRaw using trustedKeys.
// At least one trusted Ed25519 public key must verify the signature.
func VerifyManifestSignature(manifestRaw, sigRaw []byte, trustedKeys []ed25519.PublicKey) error {
	if len(trustedKeys) == 0 {
		return errors.New("updater: no trusted Ed25519 public keys configured")
	}
	if len(sigRaw) == 0 {
		return errors.New("updater: missing Ed25519 manifest signature")
	}
	sig, err := decodeEd25519Sig(sigRaw)
	if err != nil {
		return err
	}
	for _, pub := range trustedKeys {
		if len(pub) == ed25519.PublicKeySize && ed25519.Verify(pub, manifestRaw, sig) {
			return nil
		}
	}
	return errors.New("updater: manifest Ed25519 signature verification failed")
}

// RejectDowngrade enforces strict semver anti-downgrade protection: it refuses any
// targetVersion older than currentVersion unless allowDowngrade is explicitly true.
func RejectDowngrade(currentVersion, targetVersion string, allowDowngrade bool) error {
	if allowDowngrade {
		return nil
	}
	tp := parseSemver(targetVersion)
	if !tp.valid {
		return fmt.Errorf("updater: invalid target version %q", targetVersion)
	}
	cp := parseSemver(currentVersion)
	if cp.valid && CompareVersions(targetVersion, currentVersion) < 0 {
		return fmt.Errorf("updater: refusing downgrade from %s to %s without explicit override", currentVersion, targetVersion)
	}
	return nil
}

// Status describes the lifecycle state of in-app update checking and installation.
type Status string

const (
	StatusIdle            Status = ""
	StatusChecking        Status = "checking"
	StatusUpToDate        Status = "up_to_date"
	StatusAvailable       Status = "available"
	StatusDownloading     Status = "downloading"
	StatusReadyToRestart  Status = "restarting"
	StatusError           Status = "error"
)

// ReleaseAsset describes one downloadable binary or checksum file attached to a release.
type ReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
	ContentType        string `json:"content_type"`
}

// ReleaseInfo models a GitHub release payload plus matched Windows distribution assets.
type ReleaseInfo struct {
	TagName     string         `json:"tag_name"`
	Name        string         `json:"name"`
	Body        string         `json:"body"`
	HTMLURL     string         `json:"html_url"`
	Prerelease  bool           `json:"prerelease"`
	Draft       bool           `json:"draft"`
	PublishedAt string         `json:"published_at"`
	Assets      []ReleaseAsset `json:"assets"`

	ZipURL           string           `json:"-"`
	ZipName          string           `json:"-"`
	SetupURL         string           `json:"-"`
	SetupName        string           `json:"-"`
	MacDmgURL        string           `json:"-"`
	MacDmgName       string           `json:"-"`
	MacZipURL        string           `json:"-"`
	MacZipName       string           `json:"-"`
	LinuxDebURL      string           `json:"-"`
	LinuxDebName     string           `json:"-"`
	LinuxTarURL      string           `json:"-"`
	LinuxTarName     string           `json:"-"`
	LinuxTarX64URL   string           `json:"-"`
	LinuxTarX64Name  string           `json:"-"`
	LinuxTarArm64URL string           `json:"-"`
	LinuxTarArm64Name string          `json:"-"`
	SumsURL          string           `json:"-"`
	ManifestURL      string           `json:"-"`
	Manifest         *ReleaseManifest `json:"-"`
}

// CheckResult is returned by CheckForUpdate.
type CheckResult struct {
	CurrentVersion string
	Latest         *ReleaseInfo
	HasUpdate      bool
	Summary        string
}

type parsedSemver struct {
	major int
	minor int
	patch int
	pre   []string
	valid bool
}

// NormalizeVersion strips leading 'v', build metadata ('+...'), and packaging suffixes like '-unsigned'.
func NormalizeVersion(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	s = strings.TrimSuffix(s, "-unsigned")
	s = strings.TrimSuffix(s, ".unsigned")
	return strings.TrimSpace(s)
}

func parseSemver(raw string) parsedSemver {
	norm := NormalizeVersion(raw)
	if norm == "" {
		return parsedSemver{}
	}
	core := norm
	var preParts []string
	if idx := strings.IndexByte(norm, '-'); idx >= 0 {
		core = norm[:idx]
		preStr := norm[idx+1:]
		if preStr != "" {
			preParts = strings.Split(preStr, ".")
		}
	}
	nums := strings.Split(core, ".")
	if len(nums) < 1 || len(nums) > 3 {
		return parsedSemver{}
	}
	var vals [3]int
	for i, part := range nums {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return parsedSemver{}
		}
		vals[i] = n
	}
	return parsedSemver{
		major: vals[0],
		minor: vals[1],
		patch: vals[2],
		pre:   preParts,
		valid: true,
	}
}

func comparePrerelease(a, b []string) int {
	switch {
	case len(a) == 0 && len(b) == 0:
		return 0
	case len(a) == 0:
		return 1 // release > prerelease
	case len(b) == 0:
		return -1
	}
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		if a[i] == b[i] {
			continue
		}
		an, aErr := strconv.Atoi(a[i])
		bn, bErr := strconv.Atoi(b[i])
		switch {
		case aErr == nil && bErr == nil:
			if an < bn {
				return -1
			}
			return 1
		case aErr == nil:
			return -1 // numeric identifiers have lower precedence than non-numeric
		case bErr == nil:
			return 1
		default:
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	if len(a) < len(b) {
		return -1
	}
	if len(a) > len(b) {
		return 1
	}
	return 0
}

// CompareVersions compares two version strings (-1 if a < b, 0 if equal, +1 if a > b).
// Any valid SemVer always sorts ahead of an unparseable non-SemVer tag so auxiliary
// artifact tags (e.g. "nl-router-v1.3.0") never outrank real client releases.
func CompareVersions(a, b string) int {
	pa, pb := parseSemver(a), parseSemver(b)
	switch {
	case pa.valid && !pb.valid:
		return 1
	case !pa.valid && pb.valid:
		return -1
	case !pa.valid && !pb.valid:
		na, nb := NormalizeVersion(a), NormalizeVersion(b)
		return strings.Compare(na, nb)
	}
	if pa.major != pb.major {
		if pa.major < pb.major {
			return -1
		}
		return 1
	}
	if pa.minor != pb.minor {
		if pa.minor < pb.minor {
			return -1
		}
		return 1
	}
	if pa.patch != pb.patch {
		if pa.patch < pb.patch {
			return -1
		}
		return 1
	}
	return comparePrerelease(pa.pre, pb.pre)
}

func populateMatchedAssets(rel *ReleaseInfo) {
	if rel == nil {
		return
	}
	for _, a := range rel.Assets {
		lower := strings.ToLower(a.Name)
		switch {
		case lower == "sha256sums.txt":
			rel.SumsURL = a.BrowserDownloadURL
		case lower == "release-manifest.json":
			rel.ManifestURL = a.BrowserDownloadURL
		case strings.Contains(lower, "win-x64") && strings.HasSuffix(lower, ".zip"):
			rel.ZipURL = a.BrowserDownloadURL
			rel.ZipName = a.Name
		case strings.Contains(lower, "win-x64") && strings.HasSuffix(lower, "setup.exe"):
			rel.SetupURL = a.BrowserDownloadURL
			rel.SetupName = a.Name
		case strings.Contains(lower, "macos") && strings.HasSuffix(lower, ".dmg"):
			rel.MacDmgURL = a.BrowserDownloadURL
			rel.MacDmgName = a.Name
		case strings.Contains(lower, "macos") && strings.HasSuffix(lower, ".zip"):
			rel.MacZipURL = a.BrowserDownloadURL
			rel.MacZipName = a.Name
		case strings.Contains(lower, "linux-amd64") && strings.HasSuffix(lower, ".deb"):
			rel.LinuxDebURL = a.BrowserDownloadURL
			rel.LinuxDebName = a.Name
		case strings.Contains(lower, "linux-") && strings.HasSuffix(lower, ".tar.gz"):
			if strings.Contains(lower, "linux-x64") || strings.Contains(lower, "linux-amd64") {
				rel.LinuxTarX64URL = a.BrowserDownloadURL
				rel.LinuxTarX64Name = a.Name
			}
			if strings.Contains(lower, "linux-arm64") {
				rel.LinuxTarArm64URL = a.BrowserDownloadURL
				rel.LinuxTarArm64Name = a.Name
			}
			archTag := "linux-x64"
			if runtime.GOARCH == "arm64" {
				archTag = "linux-arm64"
			}
			if strings.Contains(lower, archTag) || rel.LinuxTarURL == "" {
				rel.LinuxTarURL = a.BrowserDownloadURL
				rel.LinuxTarName = a.Name
			}
		}
	}
}

func hasMatchedClientAssets(rel *ReleaseInfo) bool {
	if rel == nil {
		return false
	}
	if rel.ManifestURL != "" || rel.ZipURL != "" || rel.SetupURL != "" ||
		rel.MacDmgURL != "" || rel.MacZipURL != "" ||
		rel.LinuxDebURL != "" || rel.LinuxTarURL != "" {
		return true
	}
	for _, a := range rel.Assets {
		lower := strings.ToLower(a.Name)
		if strings.HasSuffix(lower, ".apk") || strings.HasSuffix(lower, ".aab") || strings.HasSuffix(lower, ".ipa") {
			return true
		}
	}
	return false
}

func validateDownloadURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return err
	}
	if u.Scheme == "https" {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	if u.Scheme == "http" && (host == "127.0.0.1" || host == "localhost" || host == "::1") {
		return nil
	}
	return fmt.Errorf("不安全的更新下载地址协议：%s", u.Scheme)
}

func effectiveFeedBaseURL() string {
	if env := strings.TrimSpace(os.Getenv("ASTERLAB_UPDATE_FEED_URL")); env != "" {
		return strings.TrimRight(env, "/")
	}
	return strings.TrimRight(strings.TrimSpace(FeedBaseURL), "/")
}

func resolveAssetURL(baseURL, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "http://") {
		return raw
	}
	return strings.TrimRight(baseURL, "/") + "/" + strings.TrimLeft(raw, "/")
}

func fetchStaticManifest(ctx context.Context, client *http.Client, feedBase, channelFile, currentVersion string) (*ReleaseInfo, error) {
	feedURL := strings.TrimRight(feedBase, "/") + "/" + strings.TrimLeft(channelFile, "/")
	if err := validateDownloadURL(feedURL); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feedURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("User-Agent", "AsterLab-Desktop/"+NormalizeVersion(currentVersion))

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	rawManifest, err := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
	if err != nil {
		return nil, err
	}

	trustedKeys, err := TrustedReleasePublicKeys()
	if err != nil {
		return nil, err
	}
	if len(trustedKeys) > 0 {
		sigURL := feedURL + ".sig"
		if err := validateDownloadURL(sigURL); err != nil {
			return nil, err
		}
		sigReq, err := http.NewRequestWithContext(ctx, http.MethodGet, sigURL, nil)
		if err != nil {
			return nil, err
		}
		sigReq.Header.Set("Cache-Control", "no-cache")
		sigReq.Header.Set("User-Agent", "AsterLab-Desktop/"+NormalizeVersion(currentVersion))
		sigResp, err := client.Do(sigReq)
		if err != nil {
			return nil, fmt.Errorf("updater: fetch manifest signature %s: %w", sigURL, err)
		}
		sigRaw, sErr := io.ReadAll(io.LimitReader(sigResp.Body, 4096))
		_ = sigResp.Body.Close()
		if sigResp.StatusCode < 200 || sigResp.StatusCode >= 300 || sErr != nil {
			return nil, fmt.Errorf("updater: manifest signature unavailable (HTTP %d)", sigResp.StatusCode)
		}
		if err := VerifyManifestSignature(rawManifest, sigRaw, trustedKeys); err != nil {
			return nil, err
		}
	}

	var mf ReleaseManifest
	if err := json.Unmarshal(rawManifest, &mf); err != nil {
		return nil, err
	}
	tag := strings.TrimSpace(mf.Tag)
	if tag == "" && strings.TrimSpace(mf.Version) != "" {
		tag = "v" + NormalizeVersion(mf.Version)
		mf.Tag = tag
	}
	if !parseSemver(tag).valid {
		return nil, fmt.Errorf("invalid manifest tag %q", mf.Tag)
	}

	assetBase := strings.TrimRight(strings.TrimSpace(mf.BaseURL), "/")
	if assetBase == "" {
		assetBase = strings.TrimRight(feedBase, "/") + "/releases/" + tag
	}
	if err := validateDownloadURL(assetBase); err != nil {
		return nil, err
	}

	name := strings.TrimSpace(mf.Name)
	if name == "" {
		name = "AsterLab " + tag
	}
	htmlURL := strings.TrimSpace(mf.HTMLURL)
	if htmlURL == "" {
		htmlURL = fmt.Sprintf("https://github.com/%s/releases/tag/%s", Repo, tag)
	}
	rel := &ReleaseInfo{
		TagName:     tag,
		Name:        name,
		Body:        strings.TrimSpace(mf.Notes),
		HTMLURL:     htmlURL,
		Prerelease:  strings.EqualFold(strings.TrimSpace(mf.Channel), "prerelease"),
		PublishedAt: strings.TrimSpace(mf.BuiltAtUTC),
		Manifest:    &mf,
	}
	for _, entry := range mf.Assets {
		dlURL := resolveAssetURL(assetBase, entry)
		if dlURL == "" || validateDownloadURL(dlURL) != nil {
			continue
		}
		fileName := filepath.Base(strings.SplitN(strings.SplitN(dlURL, "?", 2)[0], "#", 2)[0])
		if fileName == "" || fileName == "." || fileName == "/" {
			continue
		}
		rel.Assets = append(rel.Assets, ReleaseAsset{
			Name:               fileName,
			BrowserDownloadURL: dlURL,
		})
	}
	populateMatchedAssets(rel)
	if !hasMatchedClientAssets(rel) {
		return nil, fmt.Errorf("static manifest %s has no client assets", tag)
	}
	return rel, nil
}

func checkStaticFeedUpdate(ctx context.Context, feedBase, currentVersion string, includePrerelease bool) (*ReleaseInfo, error) {
	client := &http.Client{Timeout: 12 * time.Second, Transport: netproxy.Transport()}
	channels := []string{"stable.json"}
	if includePrerelease {
		channels = []string{"prerelease.json", "stable.json"}
	}
	var best *ReleaseInfo
	var lastErr error
	for _, ch := range channels {
		cand, err := fetchStaticManifest(ctx, client, feedBase, ch, currentVersion)
		if err != nil {
			lastErr = err
			continue
		}
		if best == nil || CompareVersions(cand.TagName, best.TagName) > 0 {
			best = cand
		}
	}
	if best == nil {
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, fmt.Errorf("no release found in static feed")
	}
	return best, nil
}

func finalizeUpdateCheckResult(res CheckResult, best *ReleaseInfo, currentVersion string) CheckResult {
	res.Latest = best
	res.HasUpdate = CompareVersions(best.TagName, currentVersion) > 0
	if res.HasUpdate && best.Manifest != nil {
		for _, yanked := range best.Manifest.YankedVersions {
			if CompareVersions(yanked, best.TagName) == 0 {
				res.HasUpdate = false
				res.Summary = fmt.Sprintf("版本 %s 已撤回推送，保持当前版本", best.TagName)
				return res
			}
		}
	}
	if res.HasUpdate {
		res.Summary = fmt.Sprintf("发现新版本 %s", best.TagName)
	} else {
		res.Summary = fmt.Sprintf("已是最新版本 (%s)", best.TagName)
	}
	return res
}

// CheckForUpdate queries the primary static CDN feed (if configured) and falls back to GitHub Releases.
func CheckForUpdate(ctx context.Context, currentVersion string, includePrerelease bool) (CheckResult, error) {
	if strings.TrimSpace(currentVersion) == "" {
		currentVersion = Version
	}
	res := CheckResult{CurrentVersion: currentVersion}
	if feedBase := effectiveFeedBaseURL(); feedBase != "" {
		if best, err := checkStaticFeedUpdate(ctx, feedBase, currentVersion, includePrerelease); err == nil && best != nil {
			return finalizeUpdateCheckResult(res, best, currentVersion), nil
		}
	}
	return checkGitHubReleasesUpdate(ctx, res, currentVersion, includePrerelease)
}

func checkGitHubReleasesUpdate(ctx context.Context, res CheckResult, currentVersion string, includePrerelease bool) (CheckResult, error) {
	base := strings.TrimRight(APIBaseURL, "/")
	endpoint := fmt.Sprintf("%s/repos/%s/releases?per_page=25", base, Repo)
	if err := validateDownloadURL(endpoint); err != nil {
		return res, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return res, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "AsterLab-Desktop/"+NormalizeVersion(currentVersion))

	client := &http.Client{Timeout: 15 * time.Second, Transport: netproxy.Transport()}
	resp, err := client.Do(req)
	if err != nil {
		return res, fmt.Errorf("检查更新网络失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		bodyStr := strings.TrimSpace(string(body))
		if resp.StatusCode == http.StatusTooManyRequests ||
			(resp.StatusCode == http.StatusForbidden && strings.Contains(strings.ToLower(bodyStr), "rate limit")) {
			return res, fmt.Errorf("GitHub 更新接口匿名请求达到限流上限（HTTP %d），请稍后重试", resp.StatusCode)
		}
		return res, fmt.Errorf("获取版本信息失败 (HTTP %d): %s", resp.StatusCode, bodyStr)
	}

	var releases []ReleaseInfo
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&releases); err != nil {
		return res, fmt.Errorf("解析版本信息失败：%w", err)
	}

	var best *ReleaseInfo
	for i := range releases {
		r := releases[i]
		if r.Draft {
			continue
		}
		if r.Prerelease && !includePrerelease {
			continue
		}
		if !parseSemver(r.TagName).valid {
			continue
		}
		populateMatchedAssets(&r)
		if len(r.Assets) > 0 && !hasMatchedClientAssets(&r) {
			continue
		}
		if best == nil || CompareVersions(r.TagName, best.TagName) > 0 {
			copyR := r
			best = &copyR
		}
	}
	if best == nil {
		res.Summary = "未找到已发布的客户端版本"
		return res, nil
	}
	populateMatchedAssets(best)
	if best.ManifestURL != "" && validateDownloadURL(best.ManifestURL) == nil {
		if mReq, mErr := http.NewRequestWithContext(ctx, http.MethodGet, best.ManifestURL, nil); mErr == nil {
			mReq.Header.Set("User-Agent", "AsterLab-Desktop/"+NormalizeVersion(currentVersion))
			if mResp, mErr := client.Do(mReq); mErr == nil {
				if mResp.StatusCode >= 200 && mResp.StatusCode < 300 {
					var mf ReleaseManifest
					if json.NewDecoder(io.LimitReader(mResp.Body, 256<<10)).Decode(&mf) == nil {
						best.Manifest = &mf
					}
				}
				_ = mResp.Body.Close()
			}
		}
	}
	return finalizeUpdateCheckResult(res, best, currentVersion), nil
}

// ParseSHA256Sums parses SHA256SUMS.txt lines like "<HASH>  <filename> (<len> bytes)".
func ParseSHA256Sums(raw string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(strings.TrimSpace(strings.TrimPrefix(line, "\ufeff")))
		if len(fields) < 2 {
			continue
		}
		hash := strings.ToLower(strings.TrimSpace(fields[0]))
		if len(hash) != 64 {
			continue
		}
		if _, err := hex.DecodeString(hash); err != nil {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		out[filepath.Base(name)] = hash
	}
	return out
}

func downloadToFile(ctx context.Context, rawURL, dstPath string) (string, error) {
	if err := validateDownloadURL(rawURL); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "AsterLab-Desktop/"+NormalizeVersion(Version))
	client := &http.Client{Timeout: 5 * time.Minute, Transport: netproxy.Transport()}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("下载失败 HTTP %d", resp.StatusCode)
	}
	f, err := os.Create(dstPath)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, 512<<20))
	closeErr := f.Close()
	if copyErr != nil {
		return "", copyErr
	}
	if closeErr != nil {
		return "", closeErr
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// DownloadAndVerifyAsset downloads a release asset into stageDir and verifies SHA256 when sumsURL is available.
func DownloadAndVerifyAsset(ctx context.Context, assetURL, sumsURL, fileName, stageDir string) (string, error) {
	if assetURL == "" || fileName == "" {
		return "", fmt.Errorf("发布版本缺少可下载文件")
	}
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		return "", err
	}
	targetPath := filepath.Join(stageDir, filepath.Base(fileName))
	gotHash, err := downloadToFile(ctx, assetURL, targetPath)
	if err != nil {
		return "", err
	}
	if sumsURL != "" {
		sumsPath := filepath.Join(stageDir, "SHA256SUMS.txt")
		if _, err := downloadToFile(ctx, sumsURL, sumsPath); err != nil {
			_ = os.Remove(targetPath)
			return "", fmt.Errorf("下载校验文件 SHA256SUMS.txt 失败：%w", err)
		}
		rawSums, err := os.ReadFile(sumsPath)
		if err != nil {
			_ = os.Remove(targetPath)
			return "", err
		}
		sums := ParseSHA256Sums(string(rawSums))
		expected, ok := sums[filepath.Base(fileName)]
		if !ok {
			_ = os.Remove(targetPath)
			return "", fmt.Errorf("校验文件 SHA256SUMS.txt 未包含 %s 的摘要", filepath.Base(fileName))
		}
		if !strings.EqualFold(expected, gotHash) {
			_ = os.Remove(targetPath)
			return "", fmt.Errorf("安装包 SHA256 校验失败：期望 %s，实际 %s", expected, gotHash)
		}
	}
	return targetPath, nil
}

// VerifyFileSHA256 computes the SHA-256 hex digest of filePath and optionally verifies it against expectedHex.
func VerifyFileSHA256(filePath, expectedHex string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if exp := strings.TrimSpace(expectedHex); exp != "" && !strings.EqualFold(got, exp) {
		return got, fmt.Errorf("SHA256 mismatch for %s: got %s want %s", filepath.Base(filePath), got, exp)
	}
	return got, nil
}

// StagedRelease describes a verified, staged cross-platform release artifact.
type StagedRelease struct {
	Platform       string `json:"platform"`
	Arch           string `json:"arch"`
	AssetName      string `json:"assetName"`
	DownloadedPath string `json:"downloadedPath"`
	UnpackedDir    string `json:"unpackedDir,omitempty"`
	SHA256         string `json:"sha256"`
}

func selectAssetForPlatform(rel *ReleaseInfo, goos, goarch string) (assetURL, assetName string, err error) {
	if rel == nil {
		return "", "", fmt.Errorf("未选择可更新版本")
	}
	switch strings.ToLower(strings.TrimSpace(goos)) {
	case "windows":
		if rel.ZipURL != "" && rel.ZipName != "" {
			return rel.ZipURL, rel.ZipName, nil
		}
		if rel.SetupURL != "" && rel.SetupName != "" {
			return rel.SetupURL, rel.SetupName, nil
		}
		return "", "", fmt.Errorf("当前版本未附带 Windows 更新包")
	case "darwin":
		if rel.MacZipURL != "" && rel.MacZipName != "" {
			return rel.MacZipURL, rel.MacZipName, nil
		}
		if rel.MacDmgURL != "" && rel.MacDmgName != "" {
			return rel.MacDmgURL, rel.MacDmgName, nil
		}
		return "", "", fmt.Errorf("当前版本未附带 macOS 更新包")
	case "linux":
		if strings.EqualFold(goarch, "arm64") && rel.LinuxTarArm64URL != "" && rel.LinuxTarArm64Name != "" {
			return rel.LinuxTarArm64URL, rel.LinuxTarArm64Name, nil
		}
		if strings.EqualFold(goarch, "amd64") && rel.LinuxTarX64URL != "" && rel.LinuxTarX64Name != "" {
			return rel.LinuxTarX64URL, rel.LinuxTarX64Name, nil
		}
		if rel.LinuxTarURL != "" && rel.LinuxTarName != "" {
			return rel.LinuxTarURL, rel.LinuxTarName, nil
		}
		if rel.LinuxDebURL != "" && rel.LinuxDebName != "" {
			return rel.LinuxDebURL, rel.LinuxDebName, nil
		}
		return "", "", fmt.Errorf("当前版本未附带 Linux (%s) 更新包", goarch)
	default:
		return "", "", fmt.Errorf("当前平台 %s 暂不支持自动暂存更新", goos)
	}
}

// StageReleaseUpdate downloads, SHA-256 verifies, and stages the current platform's release artifact.
func StageReleaseUpdate(ctx context.Context, rel *ReleaseInfo, stageDir string) (*StagedRelease, error) {
	return StageReleaseForPlatform(ctx, rel, runtime.GOOS, runtime.GOARCH, stageDir)
}

// StageReleaseForPlatform downloads, SHA-256 verifies against SHA256SUMS.txt, and safely
// extracts (.zip or .tar.gz) the release artifact for (goos, goarch) into stageDir.
func StageReleaseForPlatform(ctx context.Context, rel *ReleaseInfo, goos, goarch, stageDir string) (*StagedRelease, error) {
	assetURL, assetName, err := selectAssetForPlatform(rel, goos, goarch)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(stageDir) == "" {
		stageDir, err = os.MkdirTemp("", "asterlab-stage-*")
		if err != nil {
			return nil, err
		}
	}
	dlPath, err := DownloadAndVerifyAsset(ctx, assetURL, rel.SumsURL, assetName, stageDir)
	if err != nil {
		return nil, err
	}
	gotSHA, err := VerifyFileSHA256(dlPath, "")
	if err != nil {
		return nil, err
	}

	staged := &StagedRelease{
		Platform:       goos,
		Arch:           goarch,
		AssetName:      assetName,
		DownloadedPath: dlPath,
		SHA256:         gotSHA,
	}

	lower := strings.ToLower(assetName)
	unpackedDir := filepath.Join(stageDir, "unpacked")
	switch {
	case strings.HasSuffix(lower, ".zip"):
		if err := extractZipSafely(dlPath, unpackedDir); err != nil {
			return nil, fmt.Errorf("解压更新包失败：%w", err)
		}
		staged.UnpackedDir = unpackedDir
	case strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz"):
		if err := extractTarGzSafely(dlPath, unpackedDir); err != nil {
			return nil, fmt.Errorf("解压更新包失败：%w", err)
		}
		staged.UnpackedDir = unpackedDir
	}

	if staged.UnpackedDir != "" {
		if err := validateStagedPlatformBinaries(goos, staged.UnpackedDir); err != nil {
			return nil, err
		}
	}
	return staged, nil
}

func validateStagedPlatformBinaries(goos, unpackedDir string) error {
	switch goos {
	case "windows":
		p := filepath.Join(unpackedDir, "mygo-run.exe")
		if _, err := os.Stat(p); err == nil {
			return validatePEBinary(p)
		}
	case "linux":
		p := filepath.Join(unpackedDir, "mygo-run")
		if _, err := os.Stat(p); err == nil {
			return validateELFBinary(p)
		}
	case "darwin":
		for _, cand := range []string{
			filepath.Join(unpackedDir, "AsterLab.app", "Contents", "MacOS", "mygo-run"),
			filepath.Join(unpackedDir, "Contents", "MacOS", "mygo-run"),
			filepath.Join(unpackedDir, "mygo-run"),
		} {
			if _, err := os.Stat(cand); err == nil {
				return validateMachOBinary(cand)
			}
		}
	}
	return nil
}

func validateELFBinary(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var hdr [4]byte
	if _, err := io.ReadFull(f, hdr[:]); err != nil {
		return err
	}
	if hdr[0] != 0x7f || hdr[1] != 'E' || hdr[2] != 'L' || hdr[3] != 'F' {
		return fmt.Errorf("更新文件 %s 不是有效的 Linux ELF 可执行程序", filepath.Base(path))
	}
	return nil
}

func validateMachOBinary(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var hdr [4]byte
	if _, err := io.ReadFull(f, hdr[:]); err != nil {
		return err
	}
	be := binary.BigEndian.Uint32(hdr[:])
	le := binary.LittleEndian.Uint32(hdr[:])
	switch be {
	case 0xCAFEBABE, 0xCAFEBABF, 0xFEEDFACE, 0xFEEDFACF:
		return nil
	}
	switch le {
	case 0xFEEDFACE, 0xFEEDFACF:
		return nil
	}
	return fmt.Errorf("更新文件 %s 不是有效的 macOS Mach-O 可执行程序", filepath.Base(path))
}

func stripTopReleasePrefix(rel string) string {
	parts := strings.Split(rel, string(os.PathSeparator))
	if len(parts) > 1 && strings.HasPrefix(strings.ToLower(parts[0]), "asterlab-mygo-") {
		return filepath.Join(parts[1:]...)
	}
	return rel
}

func extractTarGzSafely(tarGzPath, destDir string) error {
	f, err := os.Open(tarGzPath)
	if err != nil {
		return err
	}
	defer f.Close()
	gzr, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gzr.Close()
	tr := tar.NewReader(gzr)

	cleanDest := filepath.Clean(destDir)
	if err := os.MkdirAll(cleanDest, 0o755); err != nil {
		return err
	}

	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		rawName := strings.TrimSpace(hdr.Name)
		if rawName == "" || rawName == "." || rawName == "./" {
			continue
		}
		if strings.HasPrefix(rawName, "/") || strings.HasPrefix(rawName, "\\") {
			return fmt.Errorf("压缩包包含非法绝对路径：%s", hdr.Name)
		}
		rel := strings.TrimLeft(filepath.FromSlash(strings.TrimPrefix(rawName, "./")), string(os.PathSeparator))
		rel = stripTopReleasePrefix(rel)
		if rel == "" || rel == "." {
			continue
		}
		outPath := filepath.Join(cleanDest, rel)
		relCheck, relErr := filepath.Rel(cleanDest, outPath)
		if relErr != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(os.PathSeparator)) {
			return fmt.Errorf("压缩包包含非法路径：%s", hdr.Name)
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(outPath, 0o755); err != nil {
				return err
			}
		case tar.TypeSymlink, tar.TypeLink:
			return fmt.Errorf("压缩包包含不允许的链接条目：%s", hdr.Name)
		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
				return err
			}
			mode := os.FileMode(hdr.Mode) & 0o777
			if mode == 0 {
				mode = 0o644
			}
			outFile, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(outFile, io.LimitReader(tr, 256<<20))
			closeErr := outFile.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
		}
	}
	return nil
}

func extractZipSafely(zipPath, destDir string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()
	cleanDest := filepath.Clean(destDir)
	if err := os.MkdirAll(cleanDest, 0o755); err != nil {
		return err
	}
	for _, f := range r.File {
		rel := strings.TrimLeft(filepath.FromSlash(f.Name), string(os.PathSeparator))
		if rel == "" {
			continue
		}
		// Strip top-level package folder (AsterLab-MyGo-<ver>-win-x64/...) when present.
		parts := strings.Split(rel, string(os.PathSeparator))
		if len(parts) > 1 && strings.HasPrefix(strings.ToLower(parts[0]), "asterlab-mygo-") {
			rel = filepath.Join(parts[1:]...)
		}
		if rel == "" || rel == "." {
			continue
		}
		outPath := filepath.Join(cleanDest, rel)
		relCheck, relErr := filepath.Rel(cleanDest, outPath)
		if relErr != nil || strings.HasPrefix(relCheck, "..") {
			return fmt.Errorf("压缩包包含非法路径：%s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(outPath, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		outFile, err := os.Create(outPath)
		if err != nil {
			rc.Close()
			return err
		}
		_, copyErr := io.Copy(outFile, io.LimitReader(rc, 256<<20))
		rc.Close()
		closeErr := outFile.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func canWriteDir(dir string) bool {
	probe := filepath.Join(dir, fmt.Sprintf(".asterlab-write-%d.tmp", time.Now().UnixNano()))
	f, err := os.Create(probe)
	if err != nil {
		return false
	}
	_ = f.Close()
	_ = os.Remove(probe)
	return true
}

func copyRegularFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(dst)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(dst)
		return closeErr
	}
	return nil
}

func cleanupOldUpdatesDir(dir string) {
	if dir == "" {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if strings.Contains(name, ".old") || strings.Contains(name, ".new.") {
			p := filepath.Join(dir, name)
			for i := 0; i < 3; i++ {
				if err := os.Remove(p); err == nil || os.IsNotExist(err) {
					break
				}
				time.Sleep(80 * time.Millisecond)
			}
		}
	}
}

// CleanupOldUpdates removes leftover .old / .new staging files left behind by a prior
// Windows in-place self-update or installer replacement. Call early in main().
func CleanupOldUpdates() {
	exePath, err := os.Executable()
	if err != nil || exePath == "" {
		return
	}
	cleanupOldUpdatesDir(filepath.Dir(exePath))
}

func validatePEBinary(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var hdr [2]byte
	if _, err := io.ReadFull(f, hdr[:]); err != nil {
		return err
	}
	if hdr[0] != 'M' || hdr[1] != 'Z' {
		return fmt.Errorf("更新文件 %s 不是有效的 Windows 可执行程序", filepath.Base(path))
	}
	return nil
}

// applyDirectorySwap follows go-selfupdate's two-phase Windows atomic replacement:
// stage as .new.<ts>, rename active files (even running EXEs) to .old.<ts>, rename .new -> target,
// with full rollback if any step fails.
func applyDirectorySwap(unpackedDir, installDir string) (string, error) {
	entries, err := os.ReadDir(unpackedDir)
	if err != nil {
		return "", err
	}
	stamp := fmt.Sprintf("%d", time.Now().UnixNano())
	type swapped struct {
		dst    string
		newTmp string
		oldBak string
		hadOld bool
	}
	var plan []swapped
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		src := filepath.Join(unpackedDir, ent.Name())
		if strings.HasSuffix(strings.ToLower(ent.Name()), ".exe") {
			if err := validatePEBinary(src); err != nil {
				return "", err
			}
		}
		dst := filepath.Join(installDir, ent.Name())
		newTmp := dst + ".new." + stamp
		if err := copyRegularFile(src, newTmp); err != nil {
			for _, p := range plan {
				_ = os.Remove(p.newTmp)
			}
			return "", fmt.Errorf("写入暂存更新文件 %s 失败：%w", ent.Name(), err)
		}
		plan = append(plan, swapped{
			dst:    dst,
			newTmp: newTmp,
			oldBak: dst + ".old." + stamp,
		})
	}
	if len(plan) == 0 {
		return "", fmt.Errorf("更新包内未包含可替换文件")
	}

	rollback := func(upto int) {
		for i := upto; i >= 0; i-- {
			p := plan[i]
			_ = os.Remove(p.dst)
			if p.hadOld {
				_ = os.Rename(p.oldBak, p.dst)
			}
		}
		for _, p := range plan {
			_ = os.Remove(p.newTmp)
		}
	}

	for i := range plan {
		p := &plan[i]
		if _, err := os.Stat(p.dst); err == nil {
			var renameErr error
			for attempt := 0; attempt < 5; attempt++ {
				renameErr = os.Rename(p.dst, p.oldBak)
				if renameErr == nil {
					break
				}
				time.Sleep(150 * time.Millisecond)
			}
			if renameErr != nil {
				rollback(i - 1)
				return "", fmt.Errorf("无法重命名旧文件 %s：%w", filepath.Base(p.dst), renameErr)
			}
			p.hadOld = true
		}
		if err := os.Rename(p.newTmp, p.dst); err != nil {
			if p.hadOld {
				_ = os.Rename(p.oldBak, p.dst)
			}
			rollback(i - 1)
			return "", fmt.Errorf("替换更新文件 %s 失败：%w", filepath.Base(p.dst), err)
		}
	}
	return stamp, nil
}

// InstallAndScheduleRestart preserves compatibility for callers without an explicit dataDir.
func InstallAndScheduleRestart(ctx context.Context, rel *ReleaseInfo, exePath string, pid int) (string, error) {
	return InstallAndScheduleRestartWithState(ctx, rel, exePath, "", pid)
}

// InstallAndScheduleRestartWithState downloads and verifies the release archive across platforms,
// backs up local data, atomically swaps binaries in-place when writable (preserving .old.<stamp>
// for boot-watchdog rollback), and schedules a detached relaunch.
func InstallAndScheduleRestartWithState(ctx context.Context, rel *ReleaseInfo, exePath, dataDir string, pid int) (string, error) {
	if rel == nil {
		return "", fmt.Errorf("未选择可更新版本")
	}
	if err := RejectDowngrade(Version, rel.TagName, false); err != nil {
		return "", err
	}
	if runtime.GOOS != "windows" {
		stageDir, err := os.MkdirTemp("", "asterlab-update-*")
		if err != nil {
			return "", err
		}
		staged, err := StageReleaseUpdate(ctx, rel, stageDir)
		if err != nil {
			_ = os.RemoveAll(stageDir)
			return "", err
		}
		installDir := filepath.Dir(exePath)
		if runtime.GOOS == "linux" && staged.UnpackedDir != "" && exePath != "" && canWriteDir(installDir) {
			if _, statErr := os.Stat(filepath.Join(staged.UnpackedDir, "mygo-run")); statErr == nil {
				BackupLocalData(dataDir, rel.TagName)
				stamp, swapErr := applyDirectorySwap(staged.UnpackedDir, installDir)
				if swapErr != nil {
					return "", swapErr
				}
				SaveUpdateState(dataDir, UpdateState{
					PendingVersion:  rel.TagName,
					PreviousVersion: Version,
					BackupStamp:     stamp,
					BootAttempts:    0,
					SwappedAt:       time.Now().UTC().Format(time.RFC3339),
				})
				_ = os.RemoveAll(stageDir)
				relaunchSH := fmt.Sprintf("while kill -0 %d 2>/dev/null; do sleep 0.15; done; exec '%s'",
					pid, strings.ReplaceAll(exePath, "'", "'\"'\"'"))
				cmd := exec.Command("sh", "-c", relaunchSH)
				if err := cmd.Start(); err != nil {
					return "", fmt.Errorf("更新文件已就绪，请手动重启应用：%w", err)
				}
				return "tar.gz", nil
			}
		}
		return "", fmt.Errorf("已完成校验并暂存更新包至 %s（SHA256: %s），请手动安装或替换应用", staged.DownloadedPath, staged.SHA256)
	}
	stageDir, err := os.MkdirTemp("", "asterlab-update-*")
	if err != nil {
		return "", err
	}
	installDir := filepath.Dir(exePath)
	if rel.ZipURL != "" && exePath != "" && canWriteDir(installDir) {
		zipPath, err := DownloadAndVerifyAsset(ctx, rel.ZipURL, rel.SumsURL, rel.ZipName, stageDir)
		if err != nil {
			return "", err
		}
		unpackedDir := filepath.Join(stageDir, "unpacked")
		if err := extractZipSafely(zipPath, unpackedDir); err != nil {
			return "", fmt.Errorf("解压更新包失败：%w", err)
		}
		if _, err := os.Stat(filepath.Join(unpackedDir, "mygo-run.exe")); err != nil {
			return "", fmt.Errorf("更新包内缺少 mygo-run.exe")
		}
		BackupLocalData(dataDir, rel.TagName)
		stamp, err := applyDirectorySwap(unpackedDir, installDir)
		if err != nil {
			return "", err
		}
		SaveUpdateState(dataDir, UpdateState{
			PendingVersion:  rel.TagName,
			PreviousVersion: Version,
			BackupStamp:     stamp,
			BootAttempts:    0,
			SwappedAt:       time.Now().UTC().Format(time.RFC3339),
		})
		_ = os.RemoveAll(stageDir)
		// Wait briefly for current PID to exit and release RequestSingleInstanceLock before relaunch.
		relaunchPS := fmt.Sprintf("for ($i=0;$i -lt 40;$i++){if(-not (Get-Process -Id %d -ErrorAction SilentlyContinue)){break};Start-Sleep -Milliseconds 150}; Start-Process -FilePath '%s' -WorkingDirectory '%s'",
			pid,
			strings.ReplaceAll(exePath, "'", "''"),
			strings.ReplaceAll(installDir, "'", "''"),
		)
		cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", relaunchPS)
		if err := cmd.Start(); err != nil {
			return "", fmt.Errorf("更新文件已就绪，请手动重启应用：%w", err)
		}
		return "zip", nil
	}
	if rel.SetupURL != "" {
		setupPath, err := DownloadAndVerifyAsset(ctx, rel.SetupURL, rel.SumsURL, rel.SetupName, stageDir)
		if err != nil {
			return "", err
		}
		BackupLocalData(dataDir, rel.TagName)
		var args []string
		if exePath != "" {
			// Pre-select the running install folder (/D must be last without quotes in NSIS CLI).
			args = append(args, "/D="+installDir)
		}
		cmd := exec.Command(setupPath, args...)
		if err := cmd.Start(); err != nil {
			return "", fmt.Errorf("启动安装程序失败：%w", err)
		}
		return "installer", nil
	}
	return "", fmt.Errorf("当前版本未附带 Windows 安装包或便携压缩包")
}

// OpenURL opens an https release URL in the system default browser.
func OpenURL(rawURL string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return fmt.Errorf("无效网页地址：%s", rawURL)
	}
	return mygo.Shell.OpenExternal(u.String())
}
