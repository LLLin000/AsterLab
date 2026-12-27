package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/scicamera"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
)

func imageMeanLuma(img image.Image) float64 {
	if img == nil {
		return 255
	}
	b := img.Bounds()
	var sum float64
	var count int
	for y := b.Min.Y; y < b.Max.Y; y += 2 {
		for x := b.Min.X; x < b.Max.X; x += 2 {
			r, g, bl, _ := img.At(x, y).RGBA()
			lum := 0.2126*float64(r>>8) + 0.7152*float64(g>>8) + 0.0722*float64(bl>>8)
			sum += lum
			count++
		}
	}
	if count == 0 {
		return 255
	}
	return sum / float64(count)
}

func writeSpecimenPNG(t *testing.T, path string, rBase, gBase, bBase uint8) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 128, 128))
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			dx := float64(x-64) / 48.0
			dy := float64(y-64) / 48.0
			dist := dx*dx + dy*dy
			glow := 0.25
			if dist < 0.7 {
				glow = 1.0 - dist*0.8
			}
			r := uint8(float64(rBase) * glow)
			g := uint8(float64(gBase) * glow)
			b := uint8(float64(bBase) * glow)
			img.Set(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode sample png: %v", err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write sample png %s: %v", path, err)
	}
}

func writeSamplePNG(t *testing.T, path string) {
	writeSpecimenPNG(t, path, 70, 165, 210)
}

func TestScientificCameraHUDCaptureAndLabGallery402x874(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "SciCameraVault")
	a, sh := newWiredFSMTestApp(t, vaultRoot)
	sh.ForceMobilePreview = true

	origOverlays := sh.RenderOverlays
	sh.RenderOverlays = func() {
		if origOverlays != nil {
			origOverlays()
		}
		a.renderSciCameraOverlay()
		a.renderLabGalleryOverlay()
	}
	sh.OnOpenLabGallery = func() {
		a.openLabGallery(sh.ActiveTab(), nil)
	}
	sh.IsExternalModalOpen = func() bool {
		return a.isExternalModalOrGalleryOpen()
	}

	expPath := filepath.Join(vaultRoot, "GelMA-Day3.md")
	curTab := shell.WorkspaceTab{Kind: shell.TabFile, FilePath: expPath, Title: "GelMA-Day3"}
	curLD, _ := a.docStore.Open(curTab.FilePath)

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.DarkTheme())
		sh.RenderSplitView()
	}, 402, 874)
	tt.SetInsets(59, 0, 34, 0)
	settleIPhoneFrames(tt, 200)

	// Inject deterministic Bayer DNG + preview capture hook.
	sess := a.ensureSciCamera()
	tmpDir := t.TempDir()
	previewSrc := filepath.Join(tmpDir, "temp_preview.jpg")
	rawSrc := filepath.Join(tmpDir, "temp_raw.dng")
	writeSamplePNG(t, previewSrc)
	if err := os.WriteFile(rawSrc, []byte("II*\x00SIMULATED_LINEAR_BAYER_DNG_12BIT"), 0o644); err != nil {
		t.Fatal(err)
	}

	liveTelem := scicamera.Telemetry{
		Running:        true,
		RawSupported:   true,
		ISO:            200,
		MinISO:         34,
		MaxISO:         3200,
		ShutterS:       0.01,
		ApertureF:      1.78,
		WBKelvin:       4900,
		WBGains:        [3]float64{2.1, 1.0, 1.5},
		MaxWBGain:      8.0,
		FocusLensPos:   0.35,
		PitchDeg:       -6.0,
		RollDeg:        8.5,
		ZoomFactor:     1.0,
		MinZoom:        1.0,
		MaxZoom:        6.0,
		TorchAvailable: true,
		DeviceModel:    "iPhone 16 Pro",
		OSVersion:      "iOS 18.0",
		FocalLengthMM:  6.765,
	}

	var lastCapturedOpts scicamera.CaptureOptions
	sess.captureOverride = func(_ context.Context, opts scicamera.CaptureOptions) (scicamera.CaptureResult, error) {
		lastCapturedOpts = opts
		tOut := liveTelem
		tOut.ExposureLocked = true
		tOut.WBLocked = true
		tOut.FocusLocked = true
		return scicamera.CaptureResult{
			PreviewPath:   previewSrc,
			RawPath:       rawSrc,
			RawFormat:     "bayer_cfa_dng",
			BitDepth:      12,
			AsShotNeutral: [3]float64{0.46, 1.0, 0.62},
			PhotosAssetID: "PH-SIM-001",
			Telemetry:     tOut,
		}, nil
	}

	// 1. Minimalist 4-zone Pro Camera HUD (default DNG+JPG, side-view visual level, zoom stops, live Auto readouts)
	a.openSciCamera(curTab, curLD, nil)
	sess.telemetry = liveTelem
	settleIPhoneFrames(tt, 180)
	assertNoHorizontalOverflow402(t, tt, "SciCameraHUDv5")
	maybeSaveIPhoneSnapshot(t, tt, "sci_camera_hud_v5_402x874.png")

	for _, want := range []string{"DNG+JPG", "1.0×", "2×", "3×", "ISO·A", "200", "SS·A", "1/100", "WB·A", "4900K", "LOCK"} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in Pro Camera HUD", want)
		}
	}

	// Verify DNG+JPG -> DNG -> JPG -> DNG+JPG explicit format cycle
	tt.Click("切换格式")
	settleIPhoneFrames(tt, 100)
	if sess.captureFormat != "dng" || !tt.HasText("DNG") {
		t.Fatalf("expected DNG format after 1st click, got %q", sess.captureFormat)
	}
	tt.Click("切换格式")
	settleIPhoneFrames(tt, 100)
	if sess.captureFormat != "jpg" || !tt.HasText("JPG") {
		t.Fatalf("expected JPG format after 2nd click, got %q", sess.captureFormat)
	}
	tt.Click("切换格式")
	settleIPhoneFrames(tt, 100)
	if sess.captureFormat != "dng+jpg" || !tt.HasText("DNG+JPG") {
		t.Fatalf("expected DNG+JPG format after 3rd click, got %q", sess.captureFormat)
	}

	// Verify Apple-style Zoom Wheel Dial & 2x zoom stop
	tt.Click("缩放 2×")
	settleIPhoneFrames(tt, 120)
	if sess.zoomFactor != 2.0 {
		t.Fatalf("expected 2.0x zoom factor after clicking 2× stop, got %.2f", sess.zoomFactor)
	}
	tt.Click("展开缩放滚轮")
	settleIPhoneFrames(tt, 140)
	assertNoHorizontalOverflow402(t, tt, "SciCameraZoomWheelv5")
	maybeSaveIPhoneSnapshot(t, tt, "sci_camera_zoom_wheel_v5_402x874.png")
	if !tt.HasText("2.0×") || !tt.HasText("收起") {
		t.Fatalf("expected expanded Zoom Wheel Dial with 2.0× readout")
	}
	tt.Click("收起缩放滚轮")
	settleIPhoneFrames(tt, 100)

	// Verify overhead dual-crosshair Apple level when pointing straight down (-86 deg)
	sess.telemetry.PitchDeg = -86.0
	sess.telemetry.RollDeg = 3.2
	settleIPhoneFrames(tt, 120)
	maybeSaveIPhoneSnapshot(t, tt, "sci_camera_overhead_level_v5_402x874.png")

	// Verify practical lab utilities: Torch & Anti-shake Timer (0 -> 2 -> 5 -> 0)
	tt.Click("常亮补光灯")
	settleIPhoneFrames(tt, 100)
	if !sess.torchEnabled {
		t.Fatalf("expected torchEnabled=true after click")
	}
	tt.Click("定时防抖快门")
	settleIPhoneFrames(tt, 100)
	if sess.timerSeconds != 2 || !tt.HasText("2s") {
		t.Fatalf("expected 2s timer preset, got %d", sess.timerSeconds)
	}
	tt.Click("定时防抖快门")
	settleIPhoneFrames(tt, 100)
	if sess.timerSeconds != 5 || !tt.HasText("5s") {
		t.Fatalf("expected 5s timer preset, got %d", sess.timerSeconds)
	}
	tt.Click("定时防抖快门")
	settleIPhoneFrames(tt, 100)
	if sess.timerSeconds != 0 {
		t.Fatalf("expected timer reset to 0s, got %d", sess.timerSeconds)
	}

	// Verify Lock-What-You-See + EV mutual exclusion + capture with CaptureFormat="dng+jpg" & DigitalZoomFactor=2.0
	tt.Click("锁定曝光与白平衡")
	settleIPhoneFrames(tt, 120)
	if !sess.allLocked || sess.selectedISO != 200 || sess.isoAuto || sess.shutterAuto {
		t.Fatalf("expected lock-what-you-see ISO=200, got locked=%v iso=%.0f", sess.allLocked, sess.selectedISO)
	}

	a.triggerSciCapture()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Advance(20 * time.Millisecond)
		tt.Frame()
		if sess.shotCount == 1 && !sess.busy {
			break
		}
	}
	if sess.shotCount != 1 || lastCapturedOpts.CaptureFormat != "dng+jpg" || !lastCapturedOpts.CaptureRaw {
		t.Fatalf("expected CaptureFormat=dng+jpg archive, got count=%d opts=%+v", sess.shotCount, lastCapturedOpts)
	}
	metaRead, err := scicamera.ReadSidecarJSON(sess.lastMetaAbs)
	if err != nil || metaRead.Geometry.DigitalZoomFactor != 2.0 {
		t.Fatalf("expected DigitalZoomFactor=2.0 in sidecar, got %.2f (err=%v)", metaRead.Geometry.DigitalZoomFactor, err)
	}

	// 2. Flow A: Contact-Sheet Lab Gallery + DarkroomLightbox
	tt.Click("打开科研图库")
	settleIPhoneFrames(tt, 260)
	assertNoHorizontalOverflow402(t, tt, "LabGallery402v5")
	maybeSaveIPhoneSnapshot(t, tt, "lab_gallery_v5_402x874.png")

	for _, want := range []string{"科研图库", "暗房", "随手拍", "1 组"} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in minimal Lab Gallery, texts=%v", want, tt.Texts())
		}
	}
	for _, banned := range []string{"DNG 原片", "RAW+JPG", "用途标注"} {
		if tt.HasText(banned) {
			t.Fatalf("expected legacy control/badge %q removed from gallery, texts=%v", banned, tt.Texts())
		}
	}

	// Tap captured tile -> opens DarkroomLightbox directly over Lab Gallery
	g := a.ensureLabGallery()
	if len(g.items) == 0 {
		t.Fatalf("expected captured item in lab gallery")
	}
	capturedID := g.items[0].LabPhotoID
	if err := tt.Click(capturedID); err != nil {
		t.Fatalf("click tile %s: %v", capturedID, err)
	}
	settleIPhoneFrames(tt, 260)
	assertNoHorizontalOverflow402(t, tt, "LabGalleryLightbox402")
	for _, want := range []string{"100%", "ISO 200", "4900K", "胶图反色", "标签", "插入当前实验", "导出原片 (.DNG)", "叠影参考"} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in DarkroomLightbox, texts=%v", want, tt.Texts())
		}
	}
	if tt.HasText("灰卡") {
		t.Fatalf("expected role annotation drawer hidden by default, texts=%v", tt.Texts())
	}
	if err := tt.Click("标签"); err != nil {
		t.Fatalf("click 标签 to expand role drawer: %v", err)
	}
	settleIPhoneFrames(tt, 120)
	if err := tt.Click("标注 灰卡"); err != nil {
		t.Fatalf("click role pill 灰卡: %v", err)
	}
	settleIPhoneFrames(tt, 120)
	if !tt.HasText("灰卡") {
		t.Fatalf("expected updated role 灰卡 in lightbox, texts=%v", tt.Texts())
	}
	if err := tt.Click("叠影参考"); err != nil {
		t.Fatalf("click 叠影参考: %v", err)
	}
	settleIPhoneFrames(tt, 140)
	if !sess.ghostEnabled || sess.ghostImagePath == "" || g.open {
		t.Fatalf("expected ghost reference applied and returned to camera, ghost=%v path=%q galOpen=%v", sess.ghostEnabled, sess.ghostImagePath, g.open)
	}
}

func TestScientificCameraLabGalleryContactSheetAndLightbox402x874(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "LabGalleryDarkroomVault")
	a, sh := newWiredFSMTestApp(t, vaultRoot)
	sh.ForceMobilePreview = true

	origOverlays := sh.RenderOverlays
	sh.RenderOverlays = func() {
		if origOverlays != nil {
			origOverlays()
		}
		a.renderSciCameraOverlay()
		a.renderLabGalleryOverlay()
	}
	sh.OnOpenLabGallery = func() {
		a.openLabGallery(sh.ActiveTab(), nil)
	}
	sh.IsExternalModalOpen = func() bool {
		return a.isExternalModalOrGalleryOpen()
	}

	expPath := "HUVEC-Tube.md"
	if err := os.WriteFile(filepath.Join(vaultRoot, expPath), []byte("---\ntitle: HUVEC-Tube\n---\n\n# HUVEC-Tube\n\n## 步骤 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	curTab := shell.WorkspaceTab{Kind: shell.TabFile, FilePath: expPath, Title: "HUVEC-Tube"}
	curLD, _ := a.docStore.Open(curTab.FilePath)
	sh.OpenFileInPane("", curTab.FilePath, curTab.Title, shell.ModeEdit, false)

	// Seed multi-batch lab photos with real PNG thumbnails + DNG/JPG variants.
	tmpDir := t.TempDir()
	assetsDir := a.vault.AssetsDir()
	imgCyan := filepath.Join(tmpDir, "cyan.png")
	imgAmber := filepath.Join(tmpDir, "amber.png")
	imgGreen := filepath.Join(tmpDir, "green.png")
	rawDummy := filepath.Join(tmpDir, "dummy.dng")
	writeSpecimenPNG(t, imgCyan, 60, 210, 195)
	writeSpecimenPNG(t, imgAmber, 225, 155, 45)
	writeSpecimenPNG(t, imgGreen, 75, 220, 120)
	if err := os.WriteFile(rawDummy, []byte("II*\x00SIMULATED_BAYER_DNG"), 0o644); err != nil {
		t.Fatal(err)
	}

	seedPhoto := func(id, batchID, role, capturedAt, previewPath, rawPath string, iso, shutter, kelvin, focus, pitch, roll float64) {
		t.Helper()
		meta := scicamera.PhotoMetadata{
			Schema:     scicamera.MetadataSchema,
			LabPhotoID: id,
			Raw: scicamera.RawInfo{
				Format:   "bayer_cfa_dng",
				BitDepth: 12,
			},
			Exposure: scicamera.ExposureInfo{
				ISO:         iso,
				ShutterS:    shutter,
				WBKelvinEst: kelvin,
			},
			Geometry: scicamera.GeometryInfo{
				FocusLensPosition: focus,
				IMUPitchDeg:       pitch,
				IMURollDeg:        roll,
			},
			Experiment: scicamera.ExperimentInfo{
				ExperimentID: "HUVECTUBE",
				BatchID:      batchID,
				FrameRole:    role,
				CapturedAt:   capturedAt,
			},
		}
		if _, err := scicamera.SaveCapturedTrio(assetsDir, id, previewPath, rawPath, meta); err != nil {
			t.Fatalf("seed photo %s: %v", id, err)
		}
	}

	seedPhoto("20261127_HUVECTUBE_SMP_001", "B20261127-01", scicamera.RoleSample, "2026-11-27T14:22:00+08:00", imgCyan, rawDummy, 400, 1.0/125.0, 5600, 0.42, -1.2, 0.4)
	seedPhoto("20261127_HUVECTUBE_REF_002", "B20261127-01", scicamera.RoleWBRef, "2026-11-27T14:21:00+08:00", imgAmber, rawDummy, 200, 1.0/100.0, 5200, 0.42, -0.5, 0.2)
	seedPhoto("20261127_HUVECTUBE_SMP_003", "B20261127-01", scicamera.RoleSample, "2026-11-27T14:20:00+08:00", "", rawDummy, 100, 1.0/250.0, 5400, 0.40, 0.0, 0.0)
	seedPhoto("20261126_HUVECTUBE_SMP_001", "B20261126-02", scicamera.RoleSample, "2026-11-26T18:05:00+08:00", imgGreen, "", 800, 1.0/60.0, 4800, 0.38, -2.0, 1.1)

	// Render inside LightTheme to verify Camera -> Lab Gallery has ZERO white flash.
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 402, 874)
	tt.SetInsets(59, 0, 34, 0)
	settleIPhoneFrames(tt, 180)

	a.openSciCamera(curTab, curLD, nil)
	settleIPhoneFrames(tt, 160)
	if luma := imageMeanLuma(tt.Image()); luma >= 60 {
		t.Fatalf("expected darkroom camera canvas in LightTheme (mean_luma < 60), got %.1f", luma)
	}

	if err := tt.Click("打开科研图库"); err != nil {
		t.Fatalf("click 打开科研图库: %v", err)
	}
	// Check immediate frame AND settled frames for zero white flash
	tt.Frame()
	if luma0 := imageMeanLuma(tt.Image()); luma0 >= 60 {
		t.Fatalf("white flash detected on Camera -> Lab Gallery frame 0: mean_luma=%.1f (want < 60)", luma0)
	}
	settleIPhoneFrames(tt, 260)
	if lumaSettled := imageMeanLuma(tt.Image()); lumaSettled >= 60 {
		t.Fatalf("expected settled Lab Gallery darkroom canvas mean_luma < 60 in LightTheme, got %.1f", lumaSettled)
	}
	assertNoHorizontalOverflow402(t, tt, "LabGalleryContactSheet402")
	maybeSaveIPhoneSnapshot(t, tt, "lab_gallery_contact_sheet_402x874.png")

	for _, want := range []string{
		"科研图库", "暗房", "随手拍", "4",
		"2026-11-27 · HUVECTUBE", "3 组",
		"2026-11-26 · HUVECTUBE", "1 组",
	} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in minimal contact-sheet gallery, texts=%v", want, tt.Texts())
		}
	}
	for _, banned := range []string{"全部", "DNG 原片", "RAW+JPG", "灰卡 · RAW+JPG"} {
		if tt.HasText(banned) {
			t.Fatalf("expected legacy filter/badge %q removed, texts=%v", banned, tt.Texts())
		}
	}

	// Verify dual-view tone: Photo Booth follows LightTheme paper canvas; Darkroom stays dark.
	if err := tt.Click("切换 随手拍"); err != nil {
		t.Fatalf("click 切换 随手拍: %v", err)
	}
	settleIPhoneFrames(tt, 160)
	if lumaBooth := imageMeanLuma(tt.Image()); lumaBooth <= 180 {
		t.Fatalf("expected Photo Booth paper canvas in LightTheme (mean_luma > 180), got %.1f", lumaBooth)
	}
	if err := tt.Click("切换 暗房"); err != nil {
		t.Fatalf("click 切换 暗房: %v", err)
	}
	settleIPhoneFrames(tt, 160)

	// Tap first tile -> opens DarkroomLightbox directly over Lab Gallery
	if err := tt.Click("20261127_HUVECTUBE_SMP_001"); err != nil {
		t.Fatalf("click contact sheet tile: %v", err)
	}
	settleIPhoneFrames(tt, 260)
	if lumaLB := imageMeanLuma(tt.Image()); lumaLB >= 60 {
		t.Fatalf("expected DarkroomLightbox mean_luma < 60, got %.1f", lumaLB)
	}
	assertNoHorizontalOverflow402(t, tt, "LabGalleryDarkroomLightbox402")
	maybeSaveIPhoneSnapshot(t, tt, "lab_gallery_darkroom_lightbox_402x874.png")

	for _, want := range []string{
		"20261127_HUVECTUBE_SMP_001", "100%",
		"ISO 400 · 1/125 · 5600K · 清晰度 0",
		"胶图反色", "标签", "插入当前实验", "导出原片 (.DNG)", "叠影参考",
	} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in DarkroomLightbox, texts=%v", want, tt.Texts())
		}
	}
	if tt.HasText("用途") || tt.HasText("标注 平场") {
		t.Fatalf("expected role drawer hidden by default so it never blocks image, texts=%v", tt.Texts())
	}

	// Single-tap stage toggles chrome hidden, tap again restores chrome
	g := a.ensureLabGallery()
	tt.ClickAt(ui.Point{X: 201, Y: 420})
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if !g.lightboxState.ChromeHidden {
		t.Fatalf("expected single tap on lightbox stage to hide chrome")
	}
	tt.ClickAt(ui.Point{X: 201, Y: 420})
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if g.lightboxState.ChromeHidden {
		t.Fatalf("expected second tap on lightbox stage to restore chrome")
	}

	// Double-click toggles 1.0x <-> 2.0x zoom
	tt.ClickAt(ui.Point{X: 201, Y: 420})
	tt.Advance(40 * time.Millisecond)
	tt.ClickAt(ui.Point{X: 201, Y: 420})
	tt.Frame()
	if g.lightboxState.Zoom != 2.0 || !tt.HasText("200%") {
		t.Fatalf("expected double-click 2.0x zoom, got %.2f texts=%v", g.lightboxState.Zoom, tt.Texts())
	}
	tt.Advance(600 * time.Millisecond)
	tt.ClickAt(ui.Point{X: 201, Y: 420})
	tt.Advance(40 * time.Millisecond)
	tt.ClickAt(ui.Point{X: 201, Y: 420})
	tt.Frame()
	if g.lightboxState.Zoom != 1.0 {
		t.Fatalf("expected second double-click back to 1.0x, got %.2f", g.lightboxState.Zoom)
	}

	// Toggle non-destructive gel invert preview
	if err := tt.Click("胶图反色"); err != nil {
		t.Fatalf("click 胶图反色: %v", err)
	}
	settleIPhoneFrames(tt, 120)
	if !g.invertPreview || !strings.Contains(strings.Join(tt.Texts(), " "), "反色预览") {
		t.Fatalf("expected invert preview active, invert=%v texts=%v", g.invertPreview, tt.Texts())
	}
	if err := tt.Click("胶图反色"); err != nil {
		t.Fatalf("click 胶图反色 off: %v", err)
	}
	settleIPhoneFrames(tt, 100)
	if g.invertPreview {
		t.Fatalf("expected invert preview restored off")
	}

	// Role tagging via expandable bottom-bar 标签 drawer
	if err := tt.Click("标签"); err != nil {
		t.Fatalf("click 标签 drawer toggle: %v", err)
	}
	settleIPhoneFrames(tt, 120)
	if err := tt.Click("标注 平场"); err != nil {
		t.Fatalf("click role pill 平场: %v", err)
	}
	settleIPhoneFrames(tt, 120)
	if !tt.HasText("平场") {
		t.Fatalf("expected role updated to 平场")
	}

	// Insert into active experiment document
	if err := tt.Click("插入当前实验"); err != nil {
		t.Fatalf("click 插入当前实验: %v", err)
	}
	settleIPhoneFrames(tt, 160)
	if g.open {
		t.Fatalf("expected gallery closed after inserting photo into document")
	}
	updatedLD, err := a.docStore.Open(expPath)
	if err != nil {
		t.Fatalf("reopen doc: %v", err)
	}
	if !strings.Contains(updatedLD.Source, "20261127_HUVECTUBE_SMP_001") {
		t.Fatalf("expected inserted photo reference in doc, got:\n%s", updatedLD.Source)
	}
}

func saveCameraRolloutShot(t *testing.T, tt *ui.Tester, filename string) {
	t.Helper()
	dir := strings.TrimSpace(os.Getenv("ASTERLAB_CAMERA_ROLLOUT_SHOT_DIR"))
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir rollout shot dir %s: %v", dir, err)
	}
	img := tt.Image()
	if img == nil {
		t.Fatalf("nil tester image for %s", filename)
	}
	outPath := filepath.Join(dir, filename)
	f, err := os.Create(outPath)
	if err != nil {
		t.Fatalf("create rollout shot %s: %v", outPath, err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode rollout shot %s: %v", outPath, err)
	}
}

func TestScientificCameraLabGalleryCraftPrimitivesAndEmptyState402x874(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "LabGalleryCraftVault")
	a, sh := newWiredFSMTestApp(t, vaultRoot)
	sh.ForceMobilePreview = true

	origOverlays := sh.RenderOverlays
	sh.RenderOverlays = func() {
		if origOverlays != nil {
			origOverlays()
		}
		a.renderSciCameraOverlay()
		a.renderLabGalleryOverlay()
	}
	sh.OnOpenLabGallery = func() {
		a.openLabGallery(sh.ActiveTab(), nil)
	}
	sh.IsExternalModalOpen = func() bool {
		return a.isExternalModalOrGalleryOpen()
	}

	expPath := "HUVEC-Craft.md"
	if err := os.WriteFile(filepath.Join(vaultRoot, expPath), []byte("---\ntitle: HUVEC-Craft\n---\n\n# HUVEC-Craft\n\n## 步骤 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	curTab := shell.WorkspaceTab{Kind: shell.TabFile, FilePath: expPath, Title: "HUVEC-Craft"}
	sh.OpenFileInPane("", curTab.FilePath, curTab.Title, shell.ModeEdit, false)

	tmpDir := t.TempDir()
	assetsDir := a.vault.AssetsDir()
	imgCyan := filepath.Join(tmpDir, "cyan.png")
	imgAmber := filepath.Join(tmpDir, "amber.png")
	rawDummy := filepath.Join(tmpDir, "dummy.dng")
	writeSpecimenPNG(t, imgCyan, 60, 210, 195)
	writeSpecimenPNG(t, imgAmber, 225, 155, 45)
	if err := os.WriteFile(rawDummy, []byte("II*\x00SIMULATED_BAYER_DNG"), 0o644); err != nil {
		t.Fatal(err)
	}

	const longPhotoID = "20261127_HUVECTUBE_VEGF50ng_GroupB_Plate02_WellA01_6h_FOV02_RAW_16bit"
	seed := func(id, previewPath string) {
		t.Helper()
		meta := scicamera.PhotoMetadata{
			Schema:     scicamera.MetadataSchema,
			LabPhotoID: id,
			Raw:        scicamera.RawInfo{Format: "bayer_cfa_dng", BitDepth: 12},
			Exposure:   scicamera.ExposureInfo{ISO: 400, ShutterS: 0.01, WBKelvinEst: 5400},
			Geometry:   scicamera.GeometryInfo{FocusLensPosition: 0.45, IMUPitchDeg: -1.0, IMURollDeg: 0.5},
			Experiment: scicamera.ExperimentInfo{
				ExperimentID: "HUVECTUBE",
				BatchID:      "B20261127-CRAFT-01",
				FrameRole:    scicamera.RoleSample,
				CapturedAt:   "2026-11-27T15:00:00+08:00",
			},
		}
		if _, err := scicamera.SaveCapturedTrio(assetsDir, id, previewPath, rawDummy, meta); err != nil {
			t.Fatalf("seed %s: %v", id, err)
		}
	}
	seed(longPhotoID, imgCyan)
	seed("20261127_HUVECTUBE_SMP_002", imgAmber)

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 402, 874)
	tt.SetInsets(59, 0, 34, 0)
	settleIPhoneFrames(tt, 180)

	a.openLabGallery(&curTab, nil)
	settleIPhoneFrames(tt, 260)
	if luma := imageMeanLuma(tt.Image()); luma <= 180 {
		t.Fatalf("expected standalone Lab Gallery to follow LightTheme native paper canvas (mean_luma > 180), got %.1f", luma)
	}
	assertNoHorizontalOverflow402(t, tt, "LabGalleryCraftInitial402")

	// Verify minimal header counts and zero legacy filter bar
	if !tt.HasText("科研图库") || !tt.HasText("2") || !tt.HasText("2 组") {
		t.Fatalf("expected minimal header & batch counts, texts=%v", tt.Texts())
	}
	for _, banned := range []string{"全部", "DNG 原片", "筛选 灰卡"} {
		if tt.HasText(banned) {
			t.Fatalf("expected legacy filter %q removed, texts=%v", banned, tt.Texts())
		}
	}

	// Verify batch export triggers unified Obsidian toast feedback via Shell.Toasts
	if err := tt.Click("导出本批"); err != nil {
		t.Fatalf("click 导出本批: %v", err)
	}
	settleIPhoneFrames(tt, 240)
	g := a.ensureLabGallery()
	if sh.Toasts == nil || sh.Toasts.Len() == 0 {
		t.Fatalf("expected Shell.Toasts feedback after batch export")
	}
	assertNoHorizontalOverflow402(t, tt, "LabGalleryCraftMorphAndToast402")
	saveCameraRolloutShot(t, tt, "rollout_lab_gallery_craft_402x874.png")

	// Wait for export toast to auto-dismiss before interacting with top header controls
	settleIPhoneFrames(tt, 5500)

	// Verify Photo Booth empty state uses LightTheme paper tone + 切回暗房
	if err := tt.Click("切换 随手拍"); err != nil {
		t.Fatalf("click 切换 随手拍: %v", err)
	}
	settleIPhoneFrames(tt, 160)
	if luma := imageMeanLuma(tt.Image()); luma <= 180 {
		t.Fatalf("expected paper Photo Booth EmptyStateCard mean_luma > 180, got %.1f", luma)
	}
	if !tt.HasText("随手拍暂无图片") || !tt.HasText("切回暗房") {
		t.Fatalf("expected Photo Booth EmptyStateCard, texts=%v", tt.Texts())
	}
	assertNoHorizontalOverflow402(t, tt, "LabGalleryCraftEmptyState402")
	saveCameraRolloutShot(t, tt, "rollout_lab_gallery_empty_402x874.png")

	if err := tt.Click("切回暗房"); err != nil {
		t.Fatalf("click 切回暗房: %v", err)
	}
	settleIPhoneFrames(tt, 140)
	if g.activeBucket() != scicamera.BucketDarkroom || !tt.HasText("2 组") {
		t.Fatalf("expected switched back to darkroom, bucket=%q texts=%v", g.activeBucket(), tt.Texts())
	}

	// Verify MiddleTruncate in Lightbox top bar + footer metadata strip, plus Undo Toast on role change
	if err := tt.Click(longPhotoID); err != nil {
		t.Fatalf("click long DNG tile: %v", err)
	}
	settleIPhoneFrames(tt, 260)
	wantLBTitle := kit.MiddleTruncate(longPhotoID, 28)
	wantLBCaptionFile := kit.MiddleTruncate(longPhotoID+".dng", 28)
	if !tt.HasText(wantLBTitle) {
		t.Fatalf("expected MiddleTruncate(28) Lightbox title %q, texts=%v", wantLBTitle, tt.Texts())
	}
	foundLBCaption := false
	for _, txt := range tt.Texts() {
		if strings.Contains(txt, wantLBCaptionFile) {
			foundLBCaption = true
			break
		}
	}
	if !foundLBCaption {
		t.Fatalf("expected MiddleTruncate(28) Lightbox footer filename %q, texts=%v", wantLBCaptionFile, tt.Texts())
	}
	assertNoHorizontalOverflow402(t, tt, "LabGalleryCraftLightboxTrunc402")

	if err := tt.Click("标签"); err != nil {
		t.Fatalf("click 标签 drawer toggle: %v", err)
	}
	settleIPhoneFrames(tt, 120)
	if err := tt.Click("标注 灰卡"); err != nil {
		t.Fatalf("click 标注 灰卡: %v", err)
	}
	settleIPhoneFrames(tt, 140)
	if !tt.HasText("已标注为「灰卡」") || !tt.HasText("撤销") {
		t.Fatalf("expected role-change Undo Toast with countdown hairline, texts=%v", tt.Texts())
	}
	if err := tt.Click("撤销"); err != nil {
		t.Fatalf("click 撤销 on role-change toast: %v", err)
	}
	settleIPhoneFrames(tt, 140)
	if len(g.items) == 0 || g.items[0].Meta.Experiment.FrameRole != scicamera.RoleSample {
		t.Fatalf("expected role reverted to sample after undo, items=%+v", g.items)
	}
}

func TestLabGalleryDesktopRibbonBurstCompareAndInvert(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "LabGalleryDesktopVault")
	a, sh := newWiredFSMTestApp(t, vaultRoot)
	sh.ForceMobilePreview = false

	origOverlays := sh.RenderOverlays
	sh.RenderOverlays = func() {
		if origOverlays != nil {
			origOverlays()
		}
		a.renderLabGalleryOverlay()
	}
	sh.RenderGalleryContent = func() {
		a.renderLabGalleryContent(false)
	}
	sh.OnOpenLabGallery = func() {
		if !sh.PeekMobileLayout() {
			a.ensureLabGallery().dirty = true
			sh.OpenGalleryTab()
			return
		}
		a.openLabGallery(sh.ActiveTab(), nil)
	}
	sh.IsExternalModalOpen = func() bool {
		return a.isExternalModalOrGalleryOpen()
	}

	tmpDir := t.TempDir()
	assetsDir := a.vault.AssetsDir()
	imgBest := filepath.Join(tmpDir, "best.png")
	imgAlt := filepath.Join(tmpDir, "alt.png")
	imgBooth := filepath.Join(tmpDir, "booth.png")
	writeSpecimenPNG(t, imgBest, 40, 200, 180)
	writeSpecimenPNG(t, imgAlt, 180, 120, 60)
	// Write a solid bright-blue 400x200 landscape PNG to verify edge-to-edge ui.Cover cropping (no gray bars).
	{
		land := image.NewRGBA(image.Rect(0, 0, 400, 200))
		for y := 0; y < 200; y++ {
			for x := 0; x < 400; x++ {
				land.Set(x, y, color.RGBA{R: 20, G: 110, B: 235, A: 255})
			}
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, land); err != nil {
			t.Fatalf("encode landscape booth png: %v", err)
		}
		if err := os.WriteFile(imgBooth, buf.Bytes(), 0o644); err != nil {
			t.Fatalf("write landscape booth png: %v", err)
		}
	}

	seed := func(id, sampleKey, bucket, capturedAt, imgPath string, blur, clip float64) {
		t.Helper()
		meta := scicamera.PhotoMetadata{
			Schema:     scicamera.MetadataSchema,
			LabPhotoID: id,
			Raw:        scicamera.RawInfo{Format: "processed_jpeg", BitDepth: 8},
			Exposure:   scicamera.ExposureInfo{ISO: 100, ShutterS: 0.01, WBKelvinEst: 5200},
			Calibration: scicamera.CalibrationInfo{
				BlurLaplacianScore:  blur,
				HighlightClippedPct: clip,
			},
			Experiment: scicamera.ExperimentInfo{
				ExperimentID: "WB p-Akt",
				BatchID:      "B-20261224",
				SampleKey:    sampleKey,
				Bucket:       bucket,
				FrameRole:    scicamera.RoleSample,
				CapturedAt:   capturedAt,
			},
		}
		if _, err := scicamera.SaveCapturedTrio(assetsDir, id, imgPath, "", meta); err != nil {
			t.Fatalf("seed %s: %v", id, err)
		}
	}

	seed("20261224_WB_001", "Lane-1", scicamera.BucketDarkroom, "2026-12-24T10:00:00+08:00", imgBest, 420, 0.5)
	seed("20261224_WB_002", "Lane-1", scicamera.BucketDarkroom, "2026-12-24T10:00:02+08:00", imgAlt, 280, 2.0)
	seed("20261224_WB_003", "Lane-1", scicamera.BucketDarkroom, "2026-12-24T10:00:04+08:00", imgAlt, 180, 4.5)
	seed("20261224_BOOTH_001", "", scicamera.BucketBooth, "2026-12-24T11:00:00+08:00", imgBooth, 0, 0)

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 1186, 753)
	settleIPhoneFrames(tt, 200)

	// 1. Open gallery from desktop 40px monochrome ribbon entry -> embedded TabGallery (NO fullscreen overlay)
	if err := tt.Click("科研图库"); err != nil {
		t.Fatalf("click desktop ribbon 科研图库: %v", err)
	}
	settleIPhoneFrames(tt, 220)
	g := a.ensureLabGallery()
	curTab := sh.ActiveTab()
	if curTab == nil || curTab.Kind != shell.TabGallery {
		t.Fatalf("expected active tab to be TabGallery after clicking desktop ribbon icon, got %+v", curTab)
	}
	if g.open {
		t.Fatalf("expected desktop TabGallery embedded inside center island, not fullscreen g.open overlay")
	}
	for _, txt := range tt.Texts() {
		if txt == "关闭" {
			t.Fatalf("expected no redundant 关闭 button inside embedded TabGallery, texts=%v", tt.Texts())
		}
	}
	if !tt.HasText("关闭 科研图库") {
		t.Fatalf("expected closable TabGallery tab button 关闭 科研图库, texts=%v", tt.Texts())
	}
	// Embedded TabGallery (both header and Darkroom grid body) follows LightTheme native paper canvas.
	if img := tt.Image(); img != nil {
		hdrRect := img.SubImage(image.Rect(300, 44, 1100, 88))
		if luma := imageMeanLuma(hdrRect); luma <= 180 {
			t.Fatalf("expected embedded TabGallery header to follow LightTheme (mean_luma > 180), got %.1f", luma)
		}
		bodyRect := img.SubImage(image.Rect(320, 120, 1100, 700))
		if luma := imageMeanLuma(bodyRect); luma <= 180 {
			t.Fatalf("expected native paper Darkroom gallery body in LightTheme (mean_luma > 180, no black slab), got %.1f", luma)
		}
		if shotPath := strings.TrimSpace(os.Getenv("ASTERLAB_GALLERY_SHOT")); shotPath != "" {
			if f, err := os.Create(shotPath); err == nil {
				_ = png.Encode(f, img)
				_ = f.Close()
			}
		}
	}
	for _, want := range []string{"科研图库", "暗房", "随手拍", "2026-12-24 · WB p-Akt", "1 组", "×3"} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in desktop darkroom view, texts=%v", want, tt.Texts())
		}
	}
	for _, banned := range []string{"DNG 原片", "RAW+JPG", "疑似重图"} {
		if tt.HasText(banned) {
			t.Fatalf("expected legacy clutter %q absent, texts=%v", banned, tt.Texts())
		}
	}

	// Singleton check: switching to Home and clicking 科研图库 again keeps 1 TabGallery.
	sh.OpenHomeTab()
	settleIPhoneFrames(tt, 120)
	if err := tt.Click("科研图库"); err != nil {
		t.Fatalf("re-click desktop ribbon 科研图库: %v", err)
	}
	settleIPhoneFrames(tt, 120)
	galTabCount := 0
	for _, tb := range sh.Tabs {
		if tb.Kind == shell.TabGallery {
			galTabCount++
		}
	}
	if galTabCount != 1 {
		t.Fatalf("expected singleton TabGallery, got %d tabs", galTabCount)
	}

	// 2. Photo Booth uses paper theme in Light mode & fills landscape image edge-to-edge without gray bars
	if err := tt.Click("切换 随手拍"); err != nil {
		t.Fatalf("click 切换 随手拍: %v", err)
	}
	settleIPhoneFrames(tt, 180)
	if luma := imageMeanLuma(tt.Image()); luma <= 180 {
		t.Fatalf("expected desktop Photo Booth paper canvas mean_luma > 180, got %.1f", luma)
	}
	if b, ok := tt.Find("20261224_BOOTH_001"); ok {
		if b.W > 20 && b.H > 20 {
			shot := tt.Image()
			midX := int(b.X + b.W*0.5)
			for _, labelY := range []struct {
				name string
				y    int
			}{
				{"top", int(b.Y + 6)},
				{"mid", int(b.Y + b.H*0.5)},
				{"bot", int(b.Y + b.H - 6)},
			} {
				r, gr, bl, _ := shot.At(midX, labelY.y).RGBA()
				r8, g8, b8 := int(r>>8), int(gr>>8), int(bl>>8)
				// Solid blue source (20, 110, 235): blue channel must dominate red strongly (no gray letterbox bar).
				if b8-r8 < 100 || g8 < 50 {
					t.Fatalf("landscape booth tile %s pixel (%d,%d) rgb=(%d,%d,%d) indicates letterbox bar instead of Cover fill", labelY.name, midX, labelY.y, r8, g8, b8)
				}
			}
		}
	} else {
		t.Fatalf("expected landscape booth tile 20261224_BOOTH_001 in Photo Booth grid")
	}
	if err := tt.Click("切换 暗房"); err != nil {
		t.Fatalf("click 切换 暗房: %v", err)
	}
	settleIPhoneFrames(tt, 180)

	// 3. Expand burst stack & open lightbox for frame 2 -> A/B Compare + Gel Invert + Pick Best
	if err := tt.Click("20261224_WB_001"); err != nil {
		t.Fatalf("click burst cover to expand strip: %v", err)
	}
	settleIPhoneFrames(tt, 160)
	if err := tt.Click("查看 20261224_WB_002"); err != nil {
		t.Fatalf("click burst frame 2 thumbnail: %v", err)
	}
	settleIPhoneFrames(tt, 200)
	if !g.lightboxOpen || !tt.HasText("A/B 对比") || !tt.HasText("胶图反色") || !tt.HasText("标签") {
		t.Fatalf("expected lightbox tools A/B 对比 / 胶图反色 / 标签, open=%v texts=%v", g.lightboxOpen, tt.Texts())
	}

	// Verify A/B side-by-side compare shows best vs candidate with sharpness/clip stats
	if err := tt.Click("A/B 对比"); err != nil {
		t.Fatalf("click A/B 对比: %v", err)
	}
	settleIPhoneFrames(tt, 160)
	for _, want := range []string{"当前最佳 ★", "当前候选", "清晰度 420 · 过曝 0.5%", "清晰度 280 · 过曝 2.0%", "设为最佳", "排除废片"} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in A/B compare view, texts=%v", want, tt.Texts())
		}
	}

	// Verify non-destructive gel invert leaves source file untouched
	var srcPath string
	for _, it := range g.items {
		if it.LabPhotoID == "20261224_WB_002" {
			srcPath = it.PreviewAbs
			break
		}
	}
	beforeBytes, err := os.ReadFile(srcPath)
	if err != nil {
		t.Fatalf("read source preview before invert: %v", err)
	}
	if err := tt.Click("胶图反色"); err != nil {
		t.Fatalf("click 胶图反色: %v", err)
	}
	settleIPhoneFrames(tt, 160)
	if !g.invertPreview || !strings.Contains(strings.Join(tt.Texts(), " "), "反色预览") {
		t.Fatalf("expected invert preview active in A/B compare, texts=%v", tt.Texts())
	}
	afterBytes, err := os.ReadFile(srcPath)
	if err != nil {
		t.Fatalf("read source preview after invert: %v", err)
	}
	if !bytes.Equal(beforeBytes, afterBytes) {
		t.Fatalf("expected gel invert preview to be strictly non-destructive (source file modified)")
	}

	// Pick candidate as best cover inside A/B compare
	if err := tt.Click("设为最佳"); err != nil {
		t.Fatalf("click 设为最佳 in A/B compare: %v", err)
	}
	settleIPhoneFrames(tt, 160)
	st := findStackForPhoto(g.items, "20261224_WB_002")
	if st == nil || st.Cover.LabPhotoID != "20261224_WB_002" {
		t.Fatalf("expected 20261224_WB_002 promoted to stack cover, got %+v", st)
	}
}

func TestLabGalleryLightboxLayeredEscapeAndArrowNav(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "LabGalleryEscVault")
	a, sh := newWiredFSMTestApp(t, vaultRoot)
	sh.ForceMobilePreview = true

	origOverlays := sh.RenderOverlays
	sh.RenderOverlays = func() {
		if origOverlays != nil {
			origOverlays()
		}
		a.renderLabGalleryOverlay()
	}
	sh.IsExternalModalOpen = func() bool {
		return a.isExternalModalOrGalleryOpen()
	}

	tmpDir := t.TempDir()
	assetsDir := a.vault.AssetsDir()
	img1 := filepath.Join(tmpDir, "p1.png")
	img2 := filepath.Join(tmpDir, "p2.png")
	img3 := filepath.Join(tmpDir, "p3.png")
	writeSpecimenPNG(t, img1, 60, 200, 190)
	writeSpecimenPNG(t, img2, 220, 140, 50)
	writeSpecimenPNG(t, img3, 80, 160, 240)

	seedSingle := func(id, sampleKey, capturedAt, imgPath string) {
		t.Helper()
		meta := scicamera.PhotoMetadata{
			Schema:     scicamera.MetadataSchema,
			LabPhotoID: id,
			Raw:        scicamera.RawInfo{Format: "processed_jpeg", BitDepth: 8},
			Exposure:   scicamera.ExposureInfo{ISO: 100, ShutterS: 0.01, WBKelvinEst: 5200},
			Experiment: scicamera.ExperimentInfo{
				ExperimentID: "EXP-ESC",
				BatchID:      "B-ESC-01",
				SampleKey:    sampleKey,
				Bucket:       scicamera.BucketDarkroom,
				FrameRole:    scicamera.RoleSample,
				CapturedAt:   capturedAt,
			},
		}
		if _, err := scicamera.SaveCapturedTrio(assetsDir, id, imgPath, "", meta); err != nil {
			t.Fatalf("seed %s: %v", id, err)
		}
	}
	seedSingle("20261225_ESC_001", "S1", "2026-12-25T10:00:00+08:00", img1)
	seedSingle("20261225_ESC_002", "S2", "2026-12-25T10:01:00+08:00", img2)
	seedSingle("20261225_ESC_003", "S3", "2026-12-25T10:02:00+08:00", img3)

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.DarkTheme())
		sh.RenderSplitView()
	}, 402, 874)
	tt.SetInsets(59, 0, 34, 0)
	settleIPhoneFrames(tt, 160)

	a.openLabGallery(nil, nil)
	settleIPhoneFrames(tt, 160)
	g := a.ensureLabGallery()
	if !g.open || len(g.items) != 3 {
		t.Fatalf("expected gallery open with 3 items, open=%v n=%d", g.open, len(g.items))
	}

	firstID := g.items[0].LabPhotoID
	secondID := g.items[1].LabPhotoID
	lastID := g.items[2].LabPhotoID

	if err := tt.Click(firstID); err != nil {
		t.Fatalf("click first gallery tile %s: %v", firstID, err)
	}
	settleIPhoneFrames(tt, 180)
	if !g.lightboxOpen || g.selectedID != firstID {
		t.Fatalf("expected lightbox open on %s, open=%v sel=%q", firstID, g.lightboxOpen, g.selectedID)
	}

	// Arrow Right / Left cycle smoothly across non-burst photos.
	tt.Key(0, ui.KeyRight)
	settleIPhoneFrames(tt, 120)
	if g.selectedID != secondID {
		t.Fatalf("expected KeyRight to advance %s -> %s, got %s", firstID, secondID, g.selectedID)
	}
	tt.Key(0, ui.KeyLeft)
	settleIPhoneFrames(tt, 120)
	if g.selectedID != firstID {
		t.Fatalf("expected KeyLeft to return %s -> %s, got %s", secondID, firstID, g.selectedID)
	}
	tt.Key(0, ui.KeyLeft)
	settleIPhoneFrames(tt, 120)
	if g.selectedID != lastID {
		t.Fatalf("expected KeyLeft wrap %s -> %s, got %s", firstID, lastID, g.selectedID)
	}

	// Open tag/role drawer -> 1st Esc closes drawer ONLY, keeps lightbox open.
	if err := tt.Click("标签"); err != nil {
		t.Fatalf("click 标签: %v", err)
	}
	settleIPhoneFrames(tt, 120)
	if !g.tagDrawerOpen {
		t.Fatalf("expected tagDrawerOpen=true")
	}
	tt.Key(0, ui.KeyEscape)
	settleIPhoneFrames(tt, 120)
	if g.tagDrawerOpen {
		t.Fatalf("expected 1st Esc to close tag drawer")
	}
	if !g.lightboxOpen {
		t.Fatalf("expected lightbox to remain open after closing tag drawer")
	}

	// 2nd Esc closes lightbox back to gallery grid.
	tt.Key(0, ui.KeyEscape)
	settleIPhoneFrames(tt, 120)
	if g.lightboxOpen {
		t.Fatalf("expected 2nd Esc to close lightbox")
	}
	if !g.open {
		t.Fatalf("expected gallery grid to remain open after closing lightbox")
	}

	// 3rd Esc closes gallery overlay.
	tt.Key(0, ui.KeyEscape)
	settleIPhoneFrames(tt, 120)
	if g.open {
		t.Fatalf("expected 3rd Esc to close gallery overlay")
	}
}

func TestLabGalleryScientificFiguresContainFitCaptionFormatAndHonestEXIF(t *testing.T) {
	// 1. Unit-verify labPhotoFormatBadge across all real file extensions & RAW combos.
	badgeCases := []struct {
		name string
		item scicamera.GalleryItem
		want string
	}{
		{"png", scicamera.GalleryItem{PreviewAbs: "/vault/proj/data/Fig4_Immunomodulation_and_Biosafety.png"}, "PNG"},
		{"tif", scicamera.GalleryItem{PreviewAbs: "/vault/proj/data/confocal_zstack.tif"}, "TIFF"},
		{"tiff", scicamera.GalleryItem{PreviewAbs: "/vault/proj/data/confocal_zstack.tiff"}, "TIFF"},
		{"webp", scicamera.GalleryItem{PreviewAbs: "/vault/proj/data/plate_summary.webp"}, "WEBP"},
		{"svg", scicamera.GalleryItem{PreviewAbs: "/vault/proj/data/pathway_diagram.svg"}, "SVG"},
		{"jpg", scicamera.GalleryItem{PreviewAbs: "/vault/assets/bench_shot.jpg"}, "JPG"},
		{"jpeg", scicamera.GalleryItem{PreviewAbs: "/vault/assets/bench_shot.JPEG"}, "JPG"},
		{"dng+preview", scicamera.GalleryItem{HasRaw: true, RawAbs: "/vault/assets/shot.dng", PreviewAbs: "/vault/assets/shot.jpg"}, "RAW+JPG"},
		{"dng-only", scicamera.GalleryItem{HasRaw: true, RawAbs: "/vault/assets/shot.dng"}, "DNG"},
	}
	for _, tc := range badgeCases {
		if got := labPhotoFormatBadge(tc.item); got != tc.want {
			t.Fatalf("labPhotoFormatBadge(%s) = %q, want %q", tc.name, got, tc.want)
		}
	}

	// 2. End-to-end Global Gallery grid + Lightbox test with wide 3:1 multi-panel figures (zero camera EXIF).
	vaultRoot := filepath.Join(t.TempDir(), "SciFiguresGalleryVault")
	a, sh := newWiredFSMTestApp(t, vaultRoot)
	sh.ForceMobilePreview = false

	origOverlays := sh.RenderOverlays
	sh.RenderOverlays = func() {
		if origOverlays != nil {
			origOverlays()
		}
		a.renderLabGalleryOverlay()
	}
	sh.RenderGalleryContent = func() {
		a.renderLabGalleryContent(false)
	}
	sh.OnOpenLabGallery = func() {
		a.ensureLabGallery().dirty = true
		sh.OpenGalleryTab()
	}
	sh.IsExternalModalOpen = func() bool {
		return a.isExternalModalOrGalleryOpen()
	}

	figDir := filepath.Join(vaultRoot, "01-HydroGel", "data", "figures")
	if err := os.MkdirAll(figDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeWideThreePanelPNG := func(name string, w, h int) string {
		t.Helper()
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				switch {
				case x < w/3:
					img.Set(x, y, color.RGBA{R: 215, G: 48, B: 48, A: 255})
				case x < 2*w/3:
					img.Set(x, y, color.RGBA{R: 42, G: 180, B: 78, A: 255})
				default:
					img.Set(x, y, color.RGBA{R: 42, G: 95, B: 220, A: 255})
				}
			}
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatalf("encode %s: %v", name, err)
		}
		out := filepath.Join(figDir, name)
		if err := os.WriteFile(out, buf.Bytes(), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		return out
	}

	writeWideThreePanelPNG("Fig1_Material_and_NIR_Release.png", 900, 300)
	writeWideThreePanelPNG("Fig2_Biofilm_Eradication.png", 900, 300)
	writeWideThreePanelPNG("Fig3_Wound_Healing_Closure.png", 900, 300)
	writeWideThreePanelPNG("Fig4_Immunomodulation_and_Biosafety.png", 1200, 400)

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 1280, 760)
	settleIPhoneFrames(tt, 180)

	if err := tt.Click("科研图库"); err != nil {
		t.Fatalf("click 科研图库: %v", err)
	}
	settleIPhoneFrames(tt, 220)

	// Verify filename captions are visible in the gallery grid!
	for _, wantName := range []string{
		"Fig1_Material_and_NIR_Release.png",
		"Fig2_Biofilm_Eradication.png",
		"Fig3_Wound_Healing_Closure.png",
		"Fig4_Immunomodulation_and_Biosafety.png",
	} {
		if !tt.HasText(wantName) {
			t.Fatalf("expected filename caption %q visible in Global Gallery grid, texts=%v", wantName, tt.Texts())
		}
	}

	// Pixel-verify Fig4 3:1 figure is rendered via ui.Contain (all 3 panels red/green/blue visible!).
	if rect, ok := tt.Find("Fig4_Immunomodulation_and_Biosafety"); ok && rect.W > 80 {
		shot := tt.Image()
		thumbH := rect.W * 0.75
		midY := int(rect.Y + thumbH*0.5)
		samples := []struct {
			name string
			x    int
			want string
		}{
			{"left-red", int(rect.X + rect.W*0.18), "red"},
			{"mid-green", int(rect.X + rect.W*0.50), "green"},
			{"right-blue", int(rect.X + rect.W*0.82), "blue"},
		}
		for _, smp := range samples {
			r, gr, bl, _ := shot.At(smp.x, midY).RGBA()
			r8, g8, b8 := int(r>>8), int(gr>>8), int(bl>>8)
			switch smp.want {
			case "red":
				if r8-g8 < 70 || r8-b8 < 70 {
					t.Fatalf("gallery Fig4 %s (%d,%d) expected uncropped red panel, got rgb=(%d,%d,%d)", smp.name, smp.x, midY, r8, g8, b8)
				}
			case "green":
				if g8-r8 < 50 || g8-b8 < 40 {
					t.Fatalf("gallery Fig4 %s (%d,%d) expected uncropped green panel, got rgb=(%d,%d,%d)", smp.name, smp.x, midY, r8, g8, b8)
				}
			case "blue":
				if b8-r8 < 70 || b8-g8 < 40 {
					t.Fatalf("gallery Fig4 %s (%d,%d) expected uncropped blue panel, got rgb=(%d,%d,%d)", smp.name, smp.x, midY, r8, g8, b8)
				}
			}
		}
	} else {
		t.Fatalf("expected Fig4 tile bounds in gallery, got ok=%v rect=%+v", ok, rect)
	}

	if shotDir := strings.TrimSpace(os.Getenv("ASTERLAB_BUGFIX_SHOT_DIR")); shotDir != "" {
		_ = os.MkdirAll(shotDir, 0o755)
		if img := tt.Image(); img != nil {
			if f, err := os.Create(filepath.Join(shotDir, "bug5_global_gallery_1280x760.png")); err == nil {
				_ = png.Encode(f, img)
				_ = f.Close()
			}
		}
	}

	// 3. Open Fig4 in DarkroomLightbox -> true PNG badge (once!), honest pixel dimensions, ZERO fake ISO 0 EXIF!
	if err := tt.Click("Fig4_Immunomodulation_and_Biosafety"); err != nil {
		t.Fatalf("click Fig4 tile: %v", err)
	}
	settleIPhoneFrames(tt, 240)

	texts := tt.Texts()
	pngCount := 0
	for _, txt := range texts {
		if txt == "PNG" {
			pngCount++
		}
		if txt == "JPG" {
			t.Fatalf("expected PNG badge, found bogus hardcoded JPG in Lightbox, texts=%v", texts)
		}
		for _, bogus := range []string{"ISO 0", "自动", "清晰度 0"} {
			if strings.Contains(txt, bogus) {
				t.Fatalf("expected zero fabricated camera telemetry %q for non-camera PNG figure, got %q (all=%v)", bogus, txt, texts)
			}
		}
	}
	if pngCount != 1 {
		t.Fatalf("expected PNG format badge rendered exactly once (top bar), got %d occurrences, texts=%v", pngCount, texts)
	}
	joined := strings.Join(texts, " | ")
	if !strings.Contains(joined, "1200 × 400") {
		t.Fatalf("expected real decoded pixel dimensions '1200 × 400' in Lightbox footer, texts=%v", texts)
	}
	if !strings.Contains(joined, "01-HydroGel/figures") {
		t.Fatalf("expected project/subfolder '01-HydroGel/figures' in Lightbox footer, texts=%v", texts)
	}

	if shotDir := strings.TrimSpace(os.Getenv("ASTERLAB_BUGFIX_SHOT_DIR")); shotDir != "" {
		if img := tt.Image(); img != nil {
			if f, err := os.Create(filepath.Join(shotDir, "bug6_gallery_lightbox_1280x760.png")); err == nil {
				_ = png.Encode(f, img)
				_ = f.Close()
			}
		}
	}
}

func TestSciCameraMobileGalleryCloseHeaderAndContextLabel(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "MobileGalleryVault")
	a, sh := newWiredFSMTestApp(t, vaultRoot)
	sh.TodayDate = "2026-12-27"
	sh.ForceMobilePreview = true

	origOverlays := sh.RenderOverlays
	sh.RenderOverlays = func() {
		if origOverlays != nil {
			origOverlays()
		}
		a.renderLabGalleryOverlay()
	}

	imgDir := filepath.Join(vaultRoot, "BioFilm-Sensor", "data")
	if err := os.MkdirAll(imgDir, 0o755); err != nil {
		t.Fatalf("mkdir data dir: %v", err)
	}
	imgPath := filepath.Join(imgDir, "fig_biofilm_24h.png")
	writeSamplePNG(t, imgPath)
	fixedTS := time.Date(2026, 12, 27, 10, 0, 0, 0, time.Local)
	_ = os.Chtimes(imgPath, fixedTS, fixedTS)

	a.openLabGallery(nil, nil)

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 390, 844)
	settleIPhoneFrames(tt, 220)

	// 1. Mobile Gallery group header renders full "2026-12-27 · BioFilm-Sensor" without left-truncation.
	if !tt.HasText("2026-12-27 · BioFilm-Sensor") {
		t.Fatalf("expected full group header '2026-12-27 · BioFilm-Sensor' without left-truncation, texts=%v", tt.Texts())
	}
	for _, txt := range tt.Texts() {
		if strings.Contains(txt, "...oFilm") || strings.Contains(txt, "…oFilm") {
			t.Fatalf("unexpected left-truncated group header %q", txt)
		}
	}

	// 2. Clicking top-right 关闭 button dismisses the Mobile Gallery overlay cleanly.
	if !a.ensureLabGallery().open {
		t.Fatalf("expected gallery open before clicking 关闭")
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("click Mobile Gallery 关闭 button: %v", err)
	}
	settleIPhoneFrames(tt, 200)
	if a.ensureLabGallery().open {
		t.Fatalf("expected Mobile Gallery overlay closed after clicking 关闭 button")
	}
	if tt.HasText("2026-12-27 · BioFilm-Sensor") {
		t.Fatalf("expected gallery content dismissed after clicking 关闭, texts=%v", tt.Texts())
	}

	// 3. Desktop tile right-click menu uses unified label "发给 AsterNous 分析".
	sh.ForceMobilePreview = false
	sh.OpenGalleryTab()
	sh.RenderGalleryContent = func() { a.renderLabGalleryContent(false) }
	ttDesk := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 1180, 760)
	settleIPhoneFrames(ttDesk, 200)
	if err := ttDesk.RightClick("fig_biofilm_24h"); err != nil {
		t.Fatalf("right click gallery tile: %v", err)
	}
	ttDesk.Frame()
	if !ttDesk.HasText("发给 AsterNous 分析") {
		t.Fatalf("expected unified context menu item '发给 AsterNous 分析', texts=%v", ttDesk.Texts())
	}
}

