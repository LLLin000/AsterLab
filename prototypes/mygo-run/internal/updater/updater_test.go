package updater

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.1.0-unsigned", "v0.1.0", 0},
		{"0.1.0-dev", "v0.1.0", -1},
		{"v0.1.1", "0.1.0-unsigned", 1},
		{"v0.1.0-rc.2", "v0.1.0-rc.1", 1},
		{"v0.1.0", "v0.1.0-rc.2", 1},
		{"v0.2.0", "v0.1.9", 1},
		{"nl-router-v1.3.0", "v0.1.13", -1},
		{"v0.1.13", "nl-router-v1.3.0", 1},
	}
	for _, tc := range cases {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Fatalf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestCheckForUpdateAndAssetMatching(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]ReleaseInfo{
			{
				TagName:    "v0.2.0-rc.1",
				Name:       "v0.2.0-rc.1 Pre-release",
				Prerelease: true,
				HTMLURL:    "https://github.com/LLLin000/AsterLab/releases/tag/v0.2.0-rc.1",
				Body:       "Preview release",
				Assets: []ReleaseAsset{
					{Name: "AsterLab-MyGo-0.2.0-rc.1-win-x64.zip", BrowserDownloadURL: "https://example.com/rc.zip"},
					{Name: "AsterLab-MyGo-0.2.0-rc.1-macOS-universal.dmg", BrowserDownloadURL: "https://example.com/rc.dmg"},
					{Name: "AsterLab-MyGo-0.2.0-rc.1-macOS-universal.zip", BrowserDownloadURL: "https://example.com/rc-mac.zip"},
					{Name: "AsterLab-MyGo-0.2.0-rc.1-linux-amd64.deb", BrowserDownloadURL: "https://example.com/rc.deb"},
					{Name: "AsterLab-MyGo-0.2.0-rc.1-linux-x64.tar.gz", BrowserDownloadURL: "https://example.com/rc-x64.tar.gz"},
					{Name: "SHA256SUMS.txt", BrowserDownloadURL: "https://example.com/SHA256SUMS.txt"},
				},
			},
			{
				TagName:    "v0.1.5",
				Name:       "v0.1.5 Stable",
				Prerelease: false,
				HTMLURL:    "https://github.com/LLLin000/AsterLab/releases/tag/v0.1.5",
				Assets: []ReleaseAsset{
					{Name: "AsterLab-MyGo-0.1.5-win-x64-setup.exe", BrowserDownloadURL: "https://example.com/setup.exe"},
				},
			},
		})
	}))
	defer srv.Close()

	prevFeed := FeedBaseURL
	FeedBaseURL = ""
	defer func() { FeedBaseURL = prevFeed }()
	t.Setenv("ASTERLAB_UPDATE_FEED_URL", "")

	prevBase := APIBaseURL
	APIBaseURL = srv.URL
	defer func() { APIBaseURL = prevBase }()

	stableRes, err := CheckForUpdate(context.Background(), "0.1.0-unsigned", false)
	if err != nil {
		t.Fatalf("CheckForUpdate stable: %v", err)
	}
	if !stableRes.HasUpdate || stableRes.Latest == nil || stableRes.Latest.TagName != "v0.1.5" {
		t.Fatalf("expected v0.1.5 stable update, got %+v", stableRes)
	}
	if stableRes.Latest.SetupURL == "" {
		t.Fatal("expected SetupURL matched for v0.1.5")
	}

	preRes, err := CheckForUpdate(context.Background(), "0.1.0-unsigned", true)
	if err != nil {
		t.Fatalf("CheckForUpdate prerelease: %v", err)
	}
	if !preRes.HasUpdate || preRes.Latest == nil || preRes.Latest.TagName != "v0.2.0-rc.1" {
		t.Fatalf("expected v0.2.0-rc.1 prerelease update, got %+v", preRes)
	}
	if preRes.Latest.ZipURL == "" || preRes.Latest.SumsURL == "" || preRes.Latest.MacDmgURL == "" || preRes.Latest.LinuxDebURL == "" {
		t.Fatalf("expected tri-platform assets and SumsURL matched, got %+v", preRes.Latest)
	}

	sameRes, err := CheckForUpdate(context.Background(), "v0.2.0-rc.1", true)
	if err != nil {
		t.Fatalf("CheckForUpdate same version: %v", err)
	}
	if sameRes.HasUpdate {
		t.Fatalf("expected HasUpdate=false when already at %s", sameRes.Latest.TagName)
	}
}

func TestCheckForUpdateIgnoresNonAppModelBundleReleases(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]ReleaseInfo{
			{
				TagName:    "nl-router-v1.3.0",
				Name:       "Offline AI Semantic Router Model Bundle v1.3.0",
				Prerelease: true,
				Assets: []ReleaseAsset{
					{Name: "nl-router-v1.3.0.zip", BrowserDownloadURL: "https://example.com/nl-router-v1.3.0.zip"},
				},
			},
			{
				TagName:    "v9.9.9",
				Name:       "Model Weights Only",
				Prerelease: false,
				Assets: []ReleaseAsset{
					{Name: "model-weights.zip", BrowserDownloadURL: "https://example.com/model-weights.zip"},
				},
			},
			{
				TagName:    "v0.1.13",
				Name:       "AsterLab v0.1.13",
				Prerelease: true,
				Assets: []ReleaseAsset{
					{Name: "AsterLab-MyGo-0.1.13-unsigned-win-x64.zip", BrowserDownloadURL: "https://example.com/app.zip"},
					{Name: "SHA256SUMS.txt", BrowserDownloadURL: "https://example.com/SHA256SUMS.txt"},
				},
			},
		})
	}))
	defer srv.Close()

	prevFeed := FeedBaseURL
	FeedBaseURL = ""
	defer func() { FeedBaseURL = prevFeed }()
	t.Setenv("ASTERLAB_UPDATE_FEED_URL", "")

	prevBase := APIBaseURL
	APIBaseURL = srv.URL
	defer func() { APIBaseURL = prevBase }()

	res, err := CheckForUpdate(context.Background(), "v0.1.12", true)
	if err != nil {
		t.Fatalf("CheckForUpdate: %v", err)
	}
	if !res.HasUpdate || res.Latest == nil || res.Latest.TagName != "v0.1.13" {
		t.Fatalf("expected v0.1.13 (ignoring nl-router-v1.3.0 and v9.9.9 non-app release), got %+v", res)
	}
}

func TestCheckForUpdateStaticR2FeedPrimaryAndFallback(t *testing.T) {
	t.Setenv("ASTERLAB_UPDATE_FEED_URL", "")

	var ghHits int
	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ghHits++
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"API rate limit exceeded"}`))
	}))
	defer ghSrv.Close()

	prevBase := APIBaseURL
	APIBaseURL = ghSrv.URL
	defer func() { APIBaseURL = prevBase }()

	var feedDown bool
	var yankedTag string
	var feedSrvURL string
	feedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if feedDown {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		switch r.URL.Path {
		case "/prerelease.json":
			mf := ReleaseManifest{
				Version: "0.1.15-unsigned",
				Tag:     "v0.1.15",
				Name:    "AsterLab v0.1.15",
				Channel: "prerelease",
				BaseURL: feedSrvURL + "/releases/v0.1.15",
				Notes:   "- Static CDN release notes",
				Assets: map[string]string{
					"windowsZip":   "AsterLab-MyGo-0.1.15-unsigned-win-x64.zip",
					"windowsSetup": "AsterLab-MyGo-0.1.15-unsigned-win-x64-setup.exe",
					"macosDmg":     "AsterLab-MyGo-0.1.15-unsigned-macOS-universal.dmg",
					"sums":         "SHA256SUMS.txt",
				},
			}
			if yankedTag != "" {
				mf.YankedVersions = []string{yankedTag}
			}
			_ = json.NewEncoder(w).Encode(mf)
		case "/stable.json":
			mf := ReleaseManifest{
				Version: "0.1.14-unsigned",
				Tag:     "v0.1.14",
				Name:    "AsterLab v0.1.14",
				Channel: "stable",
				BaseURL: feedSrvURL + "/releases/v0.1.14",
				Assets: map[string]string{
					"windowsZip": "AsterLab-MyGo-0.1.14-unsigned-win-x64.zip",
					"sums":       "SHA256SUMS.txt",
				},
			}
			_ = json.NewEncoder(w).Encode(mf)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer feedSrv.Close()
	feedSrvURL = feedSrv.URL

	prevFeed := FeedBaseURL
	FeedBaseURL = feedSrvURL
	defer func() { FeedBaseURL = prevFeed }()

	// Case A: prerelease channel uses static feed directly without touching GitHub API.
	preRes, err := CheckForUpdate(context.Background(), "v0.1.14", true)
	if err != nil {
		t.Fatalf("CheckForUpdate static prerelease: %v", err)
	}
	if ghHits != 0 {
		t.Fatalf("expected 0 GitHub API hits when static feed succeeds, got %d", ghHits)
	}
	if !preRes.HasUpdate || preRes.Latest == nil || preRes.Latest.TagName != "v0.1.15" {
		t.Fatalf("expected v0.1.15 from static prerelease feed, got %+v", preRes)
	}
	if preRes.Latest.ZipURL != feedSrvURL+"/releases/v0.1.15/AsterLab-MyGo-0.1.15-unsigned-win-x64.zip" ||
		preRes.Latest.SumsURL != feedSrvURL+"/releases/v0.1.15/SHA256SUMS.txt" ||
		preRes.Latest.MacDmgURL != feedSrvURL+"/releases/v0.1.15/AsterLab-MyGo-0.1.15-unsigned-macOS-universal.dmg" {
		t.Fatalf("unexpected resolved R2 asset URLs: %+v", preRes.Latest)
	}

	// Case B: stable channel ignores prerelease.json and selects v0.1.14.
	stableRes, err := CheckForUpdate(context.Background(), "v0.1.13", false)
	if err != nil {
		t.Fatalf("CheckForUpdate static stable: %v", err)
	}
	if !stableRes.HasUpdate || stableRes.Latest == nil || stableRes.Latest.TagName != "v0.1.14" {
		t.Fatalf("expected v0.1.14 from stable.json, got %+v", stableRes)
	}

	// Case C: yanked version suppresses update cleanly.
	yankedTag = "v0.1.15"
	yankedRes, err := CheckForUpdate(context.Background(), "v0.1.14", true)
	if err != nil {
		t.Fatalf("CheckForUpdate yanked: %v", err)
	}
	if yankedRes.HasUpdate || !strings.Contains(yankedRes.Summary, "撤回") {
		t.Fatalf("expected yanked update suppression, got %+v", yankedRes)
	}
	yankedTag = ""

	// Case D: static feed unavailable -> graceful fallback to GitHub API with clear Chinese 403 rate-limit hint.
	feedDown = true
	_, fbErr := CheckForUpdate(context.Background(), "v0.1.14", true)
	if fbErr == nil || ghHits == 0 || !strings.Contains(fbErr.Error(), "限流") {
		t.Fatalf("expected GitHub fallback rate-limit Chinese error, ghHits=%d err=%v", ghHits, fbErr)
	}
}

func TestDownloadVerifyAndSafeExtractZip(t *testing.T) {
	tmp := t.TempDir()
	zipSrc := filepath.Join(tmp, "payload.zip")
	func() {
		f, err := os.Create(zipSrc)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		zw := zip.NewWriter(f)
		w, _ := zw.Create("AsterLab-MyGo-0.1.1-win-x64/mygo-run.exe")
		_, _ = w.Write([]byte("new-binary-bytes"))
		_ = zw.Close()
	}()
	zipBytes, err := os.ReadFile(zipSrc)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(zipBytes)
	goodHash := hex.EncodeToString(h[:])

	badSums := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pkg.zip":
			_, _ = w.Write(zipBytes)
		case "/SHA256SUMS.txt":
			sum := goodHash
			if badSums {
				sum = strings.Repeat("0", 64)
			}
			_, _ = w.Write([]byte(sum + "  AsterLab-MyGo-0.1.1-win-x64.zip (16 bytes)\n"))
		}
	}))
	defer srv.Close()

	downloaded, err := DownloadAndVerifyAsset(
		context.Background(),
		srv.URL+"/pkg.zip",
		srv.URL+"/SHA256SUMS.txt",
		"AsterLab-MyGo-0.1.1-win-x64.zip",
		filepath.Join(tmp, "stage-ok"),
	)
	if err != nil {
		t.Fatalf("DownloadAndVerifyAsset failed: %v", err)
	}
	unpacked := filepath.Join(tmp, "unpacked")
	if err := extractZipSafely(downloaded, unpacked); err != nil {
		t.Fatalf("extractZipSafely failed: %v", err)
	}
	gotExe, err := os.ReadFile(filepath.Join(unpacked, "mygo-run.exe"))
	if err != nil || string(gotExe) != "new-binary-bytes" {
		t.Fatalf("expected stripped top-folder mygo-run.exe, err=%v got=%q", err, string(gotExe))
	}

	badSums = true
	if _, err := DownloadAndVerifyAsset(
		context.Background(),
		srv.URL+"/pkg.zip",
		srv.URL+"/SHA256SUMS.txt",
		"AsterLab-MyGo-0.1.1-win-x64.zip",
		filepath.Join(tmp, "stage-bad"),
	); err == nil || !strings.Contains(err.Error(), "SHA256") {
		t.Fatalf("expected SHA256 mismatch error, got: %v", err)
	}

	if !canWriteDir(tmp) {
		t.Fatalf("expected temp dir to be writable for in-place update")
	}
}

func TestApplyDirectorySwapWithLockedExeAndCleanup(t *testing.T) {
	installDir := filepath.Join(t.TempDir(), "AsterLab MyGo")
	unpackedDir := filepath.Join(t.TempDir(), "unpacked")
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(unpackedDir, 0o755); err != nil {
		t.Fatal(err)
	}

	exeDst := filepath.Join(installDir, "mygo-run.exe")
	cliDst := filepath.Join(installDir, "asterlab.exe")
	if err := os.WriteFile(exeDst, []byte("MZ-old-v0.1.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cliDst, []byte("MZ-old-cli"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(unpackedDir, "mygo-run.exe"), []byte("MZ-new-v0.1.3"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(unpackedDir, "asterlab.exe"), []byte("MZ-new-cli"), 0o755); err != nil {
		t.Fatal(err)
	}

	if _, err := applyDirectorySwap(unpackedDir, installDir); err != nil {
		t.Fatalf("applyDirectorySwap failed: %v", err)
	}

	gotExe, err := os.ReadFile(exeDst)
	if err != nil || string(gotExe) != "MZ-new-v0.1.3" {
		t.Fatalf("expected swapped exe bytes, err=%v got=%q", err, string(gotExe))
	}
	cleanupOldUpdatesDir(installDir)
	entries, err := os.ReadDir(installDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, ent := range entries {
		if strings.Contains(ent.Name(), ".old") || strings.Contains(ent.Name(), ".new.") {
			t.Fatalf("expected leftover temp file %q to be cleaned on startup", ent.Name())
		}
	}

	// Verify PE magic guard aborts before mutating installDir.
	badUnpacked := filepath.Join(t.TempDir(), "bad-unpacked")
	_ = os.MkdirAll(badUnpacked, 0o755)
	_ = os.WriteFile(filepath.Join(badUnpacked, "mygo-run.exe"), []byte("CORRUPT-TEXT"), 0o755)
	if _, err := applyDirectorySwap(badUnpacked, installDir); err == nil {
		t.Fatal("expected invalid PE header error")
	}
	stillGood, _ := os.ReadFile(exeDst)
	if string(stillGood) != "MZ-new-v0.1.3" {
		t.Fatalf("installDir mutated after failed PE validation: %q", string(stillGood))
	}
}

func TestCrossPlatformStageMacOSAndLinuxWithSHA256Verification(t *testing.T) {
	// 1. Build macOS universal .zip containing Mach-O fat binary
	var macBuf bytes.Buffer
	zw := zip.NewWriter(&macBuf)
	mw, _ := zw.Create("AsterLab.app/Contents/MacOS/mygo-run")
	_, _ = mw.Write([]byte{0xCA, 0xFE, 0xBA, 0xBE, 0x00, 0x00, 0x00, 0x02})
	_ = zw.Close()
	macBytes := macBuf.Bytes()
	macSum := sha256.Sum256(macBytes)
	macHex := hex.EncodeToString(macSum[:])

	// 2. Build Linux x64 .tar.gz containing ELF binary with top-level release folder prefix
	var linBuf bytes.Buffer
	gzw := gzip.NewWriter(&linBuf)
	tw := tar.NewWriter(gzw)
	elfData := []byte{0x7F, 'E', 'L', 'F', 0x02, 0x01, 0x01, 0x00}
	_ = tw.WriteHeader(&tar.Header{
		Name: "AsterLab-MyGo-0.2.0-linux-x64/mygo-run",
		Mode: 0o755,
		Size: int64(len(elfData)),
	})
	_, _ = tw.Write(elfData)
	_ = tw.Close()
	_ = gzw.Close()
	linBytes := linBuf.Bytes()
	linSum := sha256.Sum256(linBytes)
	linHex := hex.EncodeToString(linSum[:])

	// 3. Build malicious tar-slip archive to verify traversal defense
	var slipBuf bytes.Buffer
	sgzw := gzip.NewWriter(&slipBuf)
	stw := tar.NewWriter(sgzw)
	_ = stw.WriteHeader(&tar.Header{Name: "../../evil", Mode: 0o644, Size: 4})
	_, _ = stw.Write([]byte("evil"))
	_ = stw.Close()
	_ = sgzw.Close()
	slipBytes := slipBuf.Bytes()
	slipSum := sha256.Sum256(slipBytes)
	slipHex := hex.EncodeToString(slipSum[:])

	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/mac.zip":
			_, _ = w.Write(macBytes)
		case "/linux.tar.gz":
			_, _ = w.Write(linBytes)
		case "/slip.tar.gz":
			_, _ = w.Write(slipBytes)
		case "/SHA256SUMS.txt":
			_, _ = w.Write([]byte(
				macHex + "  AsterLab-MyGo-0.2.0-macOS-universal.zip\n" +
					linHex + "  AsterLab-MyGo-0.2.0-linux-x64.tar.gz\n" +
					slipHex + "  AsterLab-MyGo-0.2.0-linux-arm64.tar.gz\n",
			))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	rel := &ReleaseInfo{
		TagName: "v0.2.0",
		Assets: []ReleaseAsset{
			{Name: "AsterLab-MyGo-0.2.0-macOS-universal.zip", BrowserDownloadURL: srvURL + "/mac.zip"},
			{Name: "AsterLab-MyGo-0.2.0-linux-x64.tar.gz", BrowserDownloadURL: srvURL + "/linux.tar.gz"},
			{Name: "AsterLab-MyGo-0.2.0-linux-arm64.tar.gz", BrowserDownloadURL: srvURL + "/slip.tar.gz"},
			{Name: "SHA256SUMS.txt", BrowserDownloadURL: srvURL + "/SHA256SUMS.txt"},
		},
	}
	populateMatchedAssets(rel)

	// Stage macOS
	macStage, err := StageReleaseForPlatform(context.Background(), rel, "darwin", "arm64", filepath.Join(t.TempDir(), "mac"))
	if err != nil {
		t.Fatalf("StageReleaseForPlatform darwin failed: %v", err)
	}
	if macStage.SHA256 != macHex || macStage.AssetName != "AsterLab-MyGo-0.2.0-macOS-universal.zip" {
		t.Fatalf("unexpected mac stage: %+v", macStage)
	}
	if _, err := os.Stat(filepath.Join(macStage.UnpackedDir, "AsterLab.app", "Contents", "MacOS", "mygo-run")); err != nil {
		t.Fatalf("missing unpacked macOS binary: %v", err)
	}

	// Stage Linux amd64
	linStage, err := StageReleaseForPlatform(context.Background(), rel, "linux", "amd64", filepath.Join(t.TempDir(), "lin"))
	if err != nil {
		t.Fatalf("StageReleaseForPlatform linux failed: %v", err)
	}
	if linStage.SHA256 != linHex || linStage.AssetName != "AsterLab-MyGo-0.2.0-linux-x64.tar.gz" {
		t.Fatalf("unexpected linux stage: %+v", linStage)
	}
	gotElf, err := os.ReadFile(filepath.Join(linStage.UnpackedDir, "mygo-run"))
	if err != nil || !bytes.Equal(gotElf, elfData) {
		t.Fatalf("expected stripped linux binary, err=%v", err)
	}

	// Tar-slip archive rejected
	if _, err := StageReleaseForPlatform(context.Background(), rel, "linux", "arm64", filepath.Join(t.TempDir(), "slip")); err == nil || !strings.Contains(err.Error(), "非法路径") {
		t.Fatalf("expected tar-slip rejection, got: %v", err)
	}
}
