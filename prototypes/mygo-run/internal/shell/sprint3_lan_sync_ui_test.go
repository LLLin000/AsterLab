package shell

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func sampleQRMatrix(n int) [][]bool {
	m := make([][]bool, n)
	for r := 0; r < n; r++ {
		m[r] = make([]bool, n)
		for c := 0; c < n; c++ {
			inTL := r < 7 && c < 7
			inTR := r < 7 && c >= n-7
			inBL := r >= n-7 && c < 7
			if inTL || inTR || inBL {
				lr, lc := r, c
				if inTR {
					lc = c - (n - 7)
				}
				if inBL {
					lr = r - (n - 7)
				}
				border := lr == 0 || lr == 6 || lc == 0 || lc == 6
				center := lr >= 2 && lr <= 4 && lc >= 2 && lc <= 4
				m[r][c] = border || center
				continue
			}
			m[r][c] = (r*3+c*5+r*c)%3 == 0
		}
	}
	return m
}

func saveSprint3Shot(t *testing.T, name string, tt *ui.Tester) {
	t.Helper()
	outDir := strings.TrimSpace(os.Getenv("ASTERLAB_SPRINT4_SHOTS"))
	if outDir == "" {
		outDir = strings.TrimSpace(os.Getenv("ASTERLAB_SPRINT3_SHOTS"))
	}
	if outDir == "" {
		return
	}
	img := tt.Image()
	if img == nil {
		return
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outDir, err)
	}
	p := filepath.Join(outDir, name)
	f, err := os.Create(p)
	if err != nil {
		t.Fatalf("create %s: %v", p, err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode %s: %v", p, err)
	}
}

func TestNormalizeSyncProviderLAN(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"lan", SyncProviderLAN},
		{" LAN ", SyncProviderLAN},
		{"onedrive", SyncProviderOneDrive},
		{"gdrive", SyncProviderGDrive},
		{"google_drive", SyncProviderGDrive},
		{"google", SyncProviderGDrive},
		{"webdav", SyncProviderWebDAV},
		{"", SyncProviderWebDAV},
		{"unknown", SyncProviderWebDAV},
	}
	for _, tc := range cases {
		if got := NormalizeSyncProvider(tc.in); got != tc.want {
			t.Fatalf("NormalizeSyncProvider(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestDesktopLANSyncHostQRPairingAndRevoke(t *testing.T) {
	for _, dark := range []bool{false, true} {
		mode := "light"
		if dark {
			mode = "dark"
		}
		t.Run(mode, func(t *testing.T) {
			var refreshCalls int
			var revokedID string
			var toggledTo *bool

			s := &Shell{
				TodayDate:         "2026-12-24",
				VaultSettingsOpen: true,
				SettingsView:      SettingsState{Category: "sync"},
				SyncSettings: SyncSettings{
					Provider:            SyncProviderLAN,
					LANHostRunning:      true,
					LANHostAddr:         "https://192.168.1.42:8443",
					LANPairingCode:      "482917",
					LANPairingURI:       "asterlab://pair?host=192.168.1.42:8443",
					LANPairingQRMatrix:  sampleQRMatrix(25),
					LANPairingExpiresAt: "13:05",
					LANTLSFingerprint:   "abcdef0123456789fedcba9876543210",
					LANPairedPeers: []LANPeerView{
						{
							DeviceID:   "iphone-lab-01",
							DeviceName: "Lin 的 iPhone",
							PairedAt:   "12-24 12:50",
							LastSyncAt: "12-24 12:58",
						},
					},
				},
				OnToggleLANHost: func(enable bool) {
					v := enable
					toggledTo = &v
				},
				OnRefreshLANPairing: func() { refreshCalls++ },
				OnRevokeLANPeer:     func(deviceID string) { revokedID = deviceID },
			}

			tt := renderThemeViewport(s.RenderSplitView, dark, 1280, 800)
			tt.Frame()
			advanceMobileFrames(tt, 220*time.Millisecond)
			saveSprint3Shot(t, "sprint3_desktop_lan_host_"+mode+".png", tt)

			for _, want := range []string{
				"局域网直连同步",
				"推荐",
				"开启局域网主机（供手机扫码同步）",
				"6 位配对码",
				"482 917",
				"刷新",
				"高级连接信息",
				"已信任设备 · 1 台",
				"Lin 的 iPhone",
				"云同步",
				"Beta",
			} {
				if !tt.HasText(want) {
					t.Fatalf("[%s] missing %q; texts=%q", mode, want, tt.Texts())
				}
			}
			// Advanced connection info (IP/SHA) is collapsed by default.
			if tt.HasText("SHA-256: abcdef01…543210") {
				t.Fatalf("[%s] expected SHA-256 hidden inside collapsed 高级连接信息", mode)
			}

			// Verify QR code canvas exists with substantial square dimensions and non-uniform pixels (drawn!).
			qrRect, ok := tt.Find("局域网配对二维码")
			if !ok || qrRect.W < 100 || qrRect.H < 100 {
				t.Fatalf("[%s] expected rendered QR canvas >=100x100, got ok=%v rect=%+v", mode, ok, qrRect)
			}
			img := tt.Image()
			if img != nil {
				darkCount, lightCount := 0, 0
				x0, x1 := int(qrRect.X)+4, int(qrRect.X+qrRect.W)-4
				y0, y1 := int(qrRect.Y)+4, int(qrRect.Y+qrRect.H)-4
				b := img.Bounds()
				if x0 < b.Min.X {
					x0 = b.Min.X
				}
				if y0 < b.Min.Y {
					y0 = b.Min.Y
				}
				if x1 > b.Max.X {
					x1 = b.Max.X
				}
				if y1 > b.Max.Y {
					y1 = b.Max.Y
				}
				for y := y0; y < y1; y += 2 {
					for x := x0; x < x1; x += 2 {
						r, g, bl, _ := img.At(x, y).RGBA()
						lum := (r + g + bl) / 3
						if lum < 0x4000 {
							darkCount++
						} else if lum > 0xC000 {
							lightCount++
						}
					}
				}
				if darkCount < 50 || lightCount < 50 {
					t.Fatalf("[%s] QR canvas pixels look blank (dark=%d light=%d rect=%+v)", mode, darkCount, lightCount, qrRect)
				}
			}

			// Expanding 高级连接信息 reveals IP address and SHA-256 fingerprint.
			if err := tt.Click("高级连接信息"); err != nil {
				t.Fatalf("[%s] click 高级连接信息: %v", mode, err)
			}
			tt.Frame()
			for _, wantAdv := range []string{"https://192.168.1.42:8443", "SHA-256: abcdef01…543210"} {
				if !tt.HasText(wantAdv) {
					t.Fatalf("[%s] missing %q after expanding 高级连接信息; texts=%q", mode, wantAdv, tt.Texts())
				}
			}

			// Cloud beta section MUST start collapsed when LAN host is running.
			if tt.HasText("WebDAV 多端同步") {
				t.Fatalf("[%s] expected 云同步（Beta） collapsed by default when LAN host is running", mode)
			}

			if !scrollSettingsUntilFound(tt, "刷新配对码", 1280, 800) {
				t.Fatalf("[%s] could not scroll to 刷新配对码", mode)
			}
			if err := tt.Click("刷新配对码"); err != nil {
				t.Fatalf("[%s] click 刷新配对码: %v", mode, err)
			}
			tt.Frame()
			if refreshCalls != 1 {
				t.Fatalf("[%s] expected OnRefreshLANPairing=1, got %d", mode, refreshCalls)
			}

			if !scrollSettingsUntilFound(tt, "移除 Lin 的 iPhone", 1280, 800) {
				t.Fatalf("[%s] could not scroll to 移除 Lin 的 iPhone", mode)
			}
			if err := tt.Click("移除 Lin 的 iPhone"); err != nil {
				t.Fatalf("[%s] click 移除 Lin 的 iPhone: %v", mode, err)
			}
			tt.Frame()
			if revokedID != "iphone-lab-01" {
				t.Fatalf("[%s] expected OnRevokeLANPeer(iphone-lab-01), got %q", mode, revokedID)
			}

			if !scrollSettingsUntilFound(tt, "开启局域网主机（供手机扫码同步）", 1280, 800) {
				t.Fatalf("[%s] could not scroll to host toggle", mode)
			}
			if err := tt.Click("开启局域网主机（供手机扫码同步）"); err != nil {
				t.Fatalf("[%s] click host toggle: %v", mode, err)
			}
			tt.Frame()
			if toggledTo == nil || *toggledTo {
				t.Fatalf("[%s] expected OnToggleLANHost(false), got %v", mode, toggledTo)
			}
		})
	}
}

func TestMobileLANSyncPairingAndConnectedTouchTargets(t *testing.T) {
	var pairedTarget, pairedCode string
	var syncCalls, unpairCalls int

	s := &Shell{
		TodayDate:          "2026-12-24",
		ForceMobilePreview: true,
		VaultSettingsOpen:  true,
		SettingsView:       SettingsState{Category: "sync"},
		SyncSettings: SyncSettings{
			Provider:      SyncProviderLAN,
			LANPeerTarget: "asterlab://pair?host=192.168.1.42:8443",
			LANPeerCode:   "482917",
		},
		OnPairLANHost: func(target, code string) {
			pairedTarget = target
			pairedCode = code
		},
		OnSyncLANNow:        func() { syncCalls++ },
		OnDisconnectLANPeer: func() { unpairCalls++ },
	}

	tt := ui.NewTesterWith(func() {
		s.RenderSplitView()
	}, 402, 874, ui.TesterOptions{Dark: false})
	tt.SetInsets(44, 0, 34, 0)
	tt.Frame()
	advanceMobileFrames(tt, 240*time.Millisecond)
	saveSprint3Shot(t, "sprint3_mobile_lan_pair_402x874.png", tt)

	for _, want := range []string{
		"局域网直连同步",
		"推荐",
		"配对桌面主机",
		"配对并连接",
		"云同步",
		"Beta",
	} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q on mobile unpaired LAN sync; texts=%q", want, tt.Texts())
		}
	}
	pairRect, ok := tt.Find("提交配对并连接")
	if !ok || pairRect.H < 44 {
		t.Fatalf("mobile 配对并连接 touch target must be >=44px, got ok=%v rect=%+v", ok, pairRect)
	}
	if err := tt.Click("提交配对并连接"); err != nil {
		t.Fatalf("click 配对并连接: %v", err)
	}
	tt.Frame()
	if pairedTarget != "asterlab://pair?host=192.168.1.42:8443" || pairedCode != "482917" {
		t.Fatalf("unexpected pair args: target=%q code=%q", pairedTarget, pairedCode)
	}

	// Switch to connected state and verify >=44px "立即局域网同步" and "解除配对" controls.
	s.SyncSettings.LANConnectedHost = "Lab-Desktop (192.168.1.42:8443)"
	s.SyncState.Status = "synced"
	s.SyncState.LastSyncText = "12-24 12:59"
	s.Invalidate()
	tt.Frame()
	advanceMobileFrames(tt, 200*time.Millisecond)
	saveSprint3Shot(t, "sprint3_mobile_lan_connected_402x874.png", tt)

	if !tt.HasText("已配对主机 · Lab-Desktop (192.168.1.42:8443)") {
		t.Fatalf("missing connected host label; texts=%q", tt.Texts())
	}
	syncRect, ok := tt.Find("执行立即局域网同步")
	if !ok || syncRect.H < 44 {
		t.Fatalf("mobile 立即局域网同步 touch target must be >=44px, got ok=%v rect=%+v", ok, syncRect)
	}
	unpairRect, ok := tt.Find("解除局域网配对")
	if !ok || unpairRect.H < 44 {
		t.Fatalf("mobile 解除配对 touch target must be >=44px, got ok=%v rect=%+v", ok, unpairRect)
	}
	if err := tt.Click("执行立即局域网同步"); err != nil {
		t.Fatalf("click 立即局域网同步: %v (syncRect=%+v unpairRect=%+v)", err, syncRect, unpairRect)
	}
	tt.Frame()
	advanceMobileFrames(tt, 120*time.Millisecond)
	if err := tt.Click("解除局域网配对"); err != nil {
		t.Fatalf("click 解除配对: %v (syncRect=%+v unpairRect=%+v)", err, syncRect, unpairRect)
	}
	tt.Frame()
	if syncCalls != 1 || unpairCalls != 1 {
		t.Fatalf("expected syncCalls=1 unpairCalls=1, got %d, %d", syncCalls, unpairCalls)
	}
}

func TestTamperAlertBannerAndCloudBetaToggle(t *testing.T) {
	s := &Shell{
		TodayDate:         "2026-12-24",
		VaultSettingsOpen: true,
		SettingsView:      SettingsState{Category: "sync"},
		SyncSettings: SyncSettings{
			Provider:           SyncProviderLAN,
			TamperAlertCount:   2,
			TamperAlertSummary: "检测到 2 项完整性异常：已阻止覆盖已封存实验 exp-01.md 与回滚审计链",
		},
	}

	tt := renderThemeViewport(s.RenderSplitView, false, 1280, 800)
	tt.Frame()
	advanceMobileFrames(tt, 200*time.Millisecond)
	saveSprint3Shot(t, "sprint3_desktop_tamper_alert.png", tt)

	if !tt.HasText(s.SyncSettings.TamperAlertSummary) {
		t.Fatalf("expected calm tamper alert row visible; texts=%q", tt.Texts())
	}
	if !tt.HasText("查看详情") {
		t.Fatalf("expected 查看详情 button on calm tamper row; texts=%q", tt.Texts())
	}
	if tt.HasText("WebDAV 多端同步") {
		t.Fatalf("expected 云同步（Beta） collapsed initially with Provider=lan")
	}

	// Expand 云同步 (Beta) -> WebDAV / OneDrive / Google Drive pills appear.
	if !scrollSettingsUntilFound(tt, "云同步", 1280, 800) {
		t.Fatalf("could not find 云同步 header")
	}
	if err := tt.Click("云同步"); err != nil {
		t.Fatalf("click 云同步 to expand: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"WebDAV 多端同步", "WebDAV", "OneDrive", "Google Drive"} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q after expanding 云同步; texts=%q", want, tt.Texts())
		}
	}

	// Collapse again cleanly.
	if !scrollSettingsUntilFound(tt, "云同步", 1280, 800) {
		t.Fatalf("could not scroll back to 云同步 header")
	}
	if err := tt.Click("云同步"); err != nil {
		t.Fatalf("click 云同步 to collapse: %v", err)
	}
	tt.Frame()
	if tt.HasText("WebDAV 多端同步") {
		t.Fatalf("expected 云同步（Beta） collapsed after second click")
	}
}

func TestSyncConflictModalDesktopAndMobile(t *testing.T) {
	conflicts := []SyncConflictItem{
		{
			RelPath:           "肿瘤耐药/wb_blot.md",
			ConflictPath:      "肿瘤耐药/wb_blot.sync-conflict-iPhone-20261224-134500.md",
			Title:             "Western Blot 耐药筛选",
			LocalDeviceLabel:  "当前设备（电脑）",
			LocalModTime:      "2026-12-24 13:45:12",
			LocalSizeBytes:    2048,
			LocalPreview:      "对照组电泳时间调整为 90 分钟，4 °C 湿转过夜，β-actin 内参显影清晰。",
			RemoteDeviceLabel: "iPhone",
			RemoteModTime:     "2026-12-24 13:46:03",
			RemoteSizeBytes:   2190,
			RemotePreview:     "对照组电泳时间 85 分钟，补充拍照记录 Gel-02 并标记条带 42 kDa。",
		},
	}
	for _, tc := range []struct {
		name   string
		dark   bool
		mobile bool
		w, h   int
	}{
		{"desktop_light", false, false, 1280, 800},
		{"desktop_dark", true, false, 1280, 800},
		{"mobile_light", false, true, 402, 874},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var gotChoice string
			s := &Shell{
				TodayDate:             "2026-12-24",
				ForceMobilePreview:    tc.mobile,
				SyncConflicts:         conflicts,
				SyncConflictModalOpen: true,
				OnResolveSyncConflict: func(relPath, conflictPath, choice string) {
					gotChoice = choice
				},
			}
			tt := ui.NewTesterWith(func() {
				s.RenderSplitView()
			}, float32(tc.w), float32(tc.h), ui.TesterOptions{Dark: tc.dark})
			if tc.mobile {
				tt.SetInsets(44, 0, 34, 0)
			}
			tt.Frame()
			advanceMobileFrames(tt, 240*time.Millisecond)
			saveSprint3Shot(t, "sprint4_conflict_modal_"+tc.name+".png", tt)

			for _, want := range []string{
				"同步冲突处理",
				"文档在两台设备上分别做了修改，请选择保留版本",
				"本机版本",
				"对端版本",
				"采用本机版本",
				"采用对端版本",
				"两份都保留",
				"稍后处理",
			} {
				if !tt.HasText(want) {
					t.Fatalf("[%s] missing %q; texts=%q", tc.name, want, tt.Texts())
				}
			}
			if err := tt.Click("采用对端版本"); err != nil {
				t.Fatalf("[%s] click 采用对端版本: %v", tc.name, err)
			}
			tt.Frame()
			if gotChoice != "remote" {
				t.Fatalf("[%s] expected choice=remote, got %q", tc.name, gotChoice)
			}
		})
	}
}

func TestSyncAlertModalChineseNoTripleSpam(t *testing.T) {
	for _, tc := range []struct {
		name   string
		dark   bool
		mobile bool
		w, h   int
	}{
		{"desktop_light", false, false, 1280, 800},
		{"desktop_dark", true, false, 1280, 800},
		{"mobile_light", false, true, 402, 874},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &Shell{
				TodayDate:          "2026-12-24",
				ForceMobilePreview: tc.mobile,
				SyncAlertModalOpen: true,
				SyncAlertTitle:     "同步安全拦截",
				SyncAlertMessage:   "为保护本地实验数据，已拦截存在风险的远端变更，本地文件完好无损。",
				SyncAlertBullets: []string{
					"检测到远端版本低于本机上次同步记录，已拦截本次同步，本地数据完好无损。",
					"远端试图修改或删除已封存/只读记录，已拦截，本地文件未受影响。",
				},
				SyncAlertDetail:    "[manifest_rollback] .asterlab/sync-manifest.json: remote vaultRevision 3 < local 5",
				SyncAlertKind:      "tamper",
				SyncAlertCanRepair: false,
				SyncAlertCanRetry:  false,
			}
			tt := ui.NewTesterWith(func() {
				s.RenderSplitView()
			}, float32(tc.w), float32(tc.h), ui.TesterOptions{Dark: tc.dark})
			if tc.mobile {
				tt.SetInsets(44, 0, 34, 0)
			}
			tt.Frame()
			advanceMobileFrames(tt, 240*time.Millisecond)
			saveSprint3Shot(t, "sprint4_alert_modal_"+tc.name+".png", tt)

			if !tt.HasText("同步安全拦截") || !tt.HasText("知道了") || !tt.HasText("技术详情") {
				t.Fatalf("[%s] missing expected Chinese modal elements; texts=%q", tc.name, tt.Texts())
			}
			if err := tt.Click("技术详情"); err != nil {
				t.Fatalf("[%s] click 技术详情: %v", tc.name, err)
			}
			tt.Frame()
			if !tt.HasText(s.SyncAlertDetail) {
				t.Fatalf("[%s] expected expandable technical detail after click", tc.name)
			}
		})
	}
}

func TestSettingsHotkeyUnbindConflictAndBackslash(t *testing.T) {
	s := &Shell{
		TodayDate:         "2026-12-24",
		VaultSettingsOpen: true,
		SettingsView:      SettingsState{Category: "hotkeys"},
	}
	tt := renderThemeViewport(s.RenderSplitView, false, 1280, 800)
	tt.Frame()
	advanceMobileFrames(tt, 220*time.Millisecond)

	if !scrollSettingsUntilFound(tt, "Ctrl+\\", 1280, 800) {
		t.Fatalf("expected non-blank Ctrl+\\ keycap in hotkey settings; texts=%q", tt.Texts())
	}
	if err := tt.Click("清除快捷键 向右分屏"); err != nil {
		// MyGo beta.17+ renders KeyBackslash natively inside ShortcutRecorder with an inline Clear button.
		r, ok := tt.Find("Ctrl+\\")
		if !ok {
			t.Fatalf("find Ctrl+\\ rect: %v", err)
		}
		clicked := false
		for _, ai := range tt.AccessAll() {
			if ai.Name == "Clear" && ai.Bounds.Y <= r.Y+r.H && ai.Bounds.Y+ai.Bounds.H >= r.Y {
				tt.ClickAt(ui.Point{X: ai.Bounds.X + ai.Bounds.W/2, Y: ai.Bounds.Y + ai.Bounds.H/2})
				clicked = true
				break
			}
		}
		if !clicked {
			t.Fatalf("could not locate inline Clear button for Ctrl+\\ row (r=%+v)", r)
		}
	}
	tt.Frame()
	if s.Hotkeys["pane.split_right"] != "none" {
		t.Fatalf("expected explicit unbind to store 'none', got %q", s.Hotkeys["pane.split_right"])
	}
	if got := s.HotkeyDisplay("pane.split_right"); got != "" {
		t.Fatalf("expected HotkeyDisplay of unbound hotkey to be empty, got %q", got)
	}
}

func TestMobileDrawerSyncStatusLANAndCacheClearHeight(t *testing.T) {
	s := &Shell{
		TodayDate:          "2026-12-24",
		ForceMobilePreview: true,
		MobileDrawer:       "tree",
		SyncSettings: SyncSettings{
			Provider:         SyncProviderLAN,
			LANConnectedHost: "Lab-PC (192.168.1.42:8443)",
		},
		SyncState: SyncStateSummary{
			Status:       "synced",
			LastSyncText: "13:02",
		},
	}
	s.OpenCalendarTab()
	tt := ui.NewTesterWith(func() { s.RenderSplitView() }, 402, 874, ui.TesterOptions{Dark: false})
	tt.SetInsets(44, 0, 34, 0)
	tt.Frame()
	advanceMobileFrames(tt, 240*time.Millisecond)

	if !tt.HasText("已同步") {
		t.Fatalf("expected mobile drawer to show 已同步 for LAN connected phone; texts=%q", tt.Texts())
	}

	// Conflicts show calm 待处理 1 and tapping opens SyncConflictModal.
	s.SyncConflicts = []SyncConflictItem{{RelPath: "exp.md", ConflictPath: "exp.sync-conflict-PC-20261224-130000.md"}}
	s.Invalidate()
	tt.Frame()
	if !tt.HasText("待处理 1") {
		t.Fatalf("expected mobile drawer calm 待处理 1; texts=%q", tt.Texts())
	}
	if err := tt.Click("同步状态 待处理 1"); err != nil {
		t.Fatalf("click 待处理 1: %v", err)
	}
	tt.Frame()
	if !s.SyncConflictModalOpen {
		t.Fatalf("expected tapping 待处理 1 to open SyncConflictModal")
	}

	// Verify mobile cache clear button height >=44px.
	s.SyncConflictModalOpen = false
	s.VaultSettingsOpen = true
	s.SettingsView.Category = "sync"
	s.Invalidate()
	tt.Frame()
	advanceMobileFrames(tt, 200*time.Millisecond)
	if !scrollSettingsUntilFound(tt, "一键释放本地原图缓存", 402, 874) {
		t.Fatalf("could not find cache clear button on mobile sync settings")
	}
	rect, ok := tt.Find("一键释放本地原图缓存")
	if !ok || rect.H < 44 {
		t.Fatalf("mobile cache clear button must be >=44px, got ok=%v rect=%+v", ok, rect)
	}
}
