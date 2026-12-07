package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"

	"asterlab-mygo-prototype/internal/astercmd"
	"asterlab-mygo-prototype/internal/scicamera"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"
)

type sciCaptureEvent struct {
	res scicamera.CaptureResult
	err error
}

type sciTelemetryEvent struct {
	telem scicamera.Telemetry
	err   error
}

type sciCameraSession struct {
	open           bool
	cam            *scicamera.Camera
	camInitFailed  bool
	tabPath        string
	expTag         string
	dateYMD        string
	applyDoc       func(string)
	batchID        string
	shotCount      int
	lastPreviewRel string
	lastRawRel     string
	lastMetaRel    string
	lastPreviewAbs string
	lastRawAbs     string
	lastMetaAbs    string
	batchRawPaths  []string
	batchFiles     []string

	// Low-frequency body configuration
	captureFormat      string // "dng+jpg" | "dng" | "jpg"
	saveToPhotos       bool
	albumName          string
	flickerHz          int // 50 | 60
	gridEnabled        bool
	levelEnabled       bool
	ghostEnabled       bool
	ghostImagePath     string
	settingsOpen       bool
	torchEnabled       bool
	timerSeconds       int // 0 | 2 | 5
	countdownRemaining int
	countdownNextAt    time.Time
	zoomFactor         float64 // 1.0 .. 6.0
	zoomLog            float64 // log2(zoomFactor) for Apple-style exponential ruler wheel
	lastAppliedZoomLog float64
	zoomWheelOpen      bool

	// Optical manual controls (ISO / SS / EV / WB / MF + AE/AWB/AF lock)
	activeParam      string // "" | "iso" | "ss" | "ev" | "wb" | "mf"
	isoAuto          bool
	selectedISO      float64
	shutterAuto      bool
	selectedShutterS float64
	evBias           float64
	wbMode           string // "auto" | "lock_current" | "kelvin"
	selectedWBKelvin float64
	focusAuto        bool
	focusLocked      bool
	focusLensPos     float64
	allLocked        bool

	refPitchDeg      float64
	refRollDeg       float64
	hasRefPose       bool
	flatFieldAssetID string
	batchRefAssetID  string

	busy       bool
	toastText  string
	toastUntil time.Time
	flashUntil time.Time

	telemetry  scicamera.Telemetry
	lastPollAt time.Time
	polling    bool
	captureCh  chan sciCaptureEvent
	telemCh    chan sciTelemetryEvent

	// Hook for deterministic headless testing.
	captureOverride func(context.Context, scicamera.CaptureOptions) (scicamera.CaptureResult, error)
}

type labGalleryState struct {
	open             bool
	fromCamera       bool
	filterRole       string // "" | "dng" | sample | flat_field | wb_reference | scale_bar_ref
	items            []scicamera.GalleryItem
	selectedID       string
	lightboxOpen     bool
	lightboxState    kit.DarkroomLightboxState
	dirty            bool
	tabPath          string
	applyDoc         func(string)
	exportAllMorph   kit.MorphActionState
	batchExportMorph map[string]*kit.MorphActionState
	toasts           *kit.ToastQueue

	imgMu    sync.Mutex
	imgCache map[string]ui.ImageSource
	imgErr   map[string]bool
	imgOrder []string
}

func (g *labGalleryState) ensureToasts() *kit.ToastQueue {
	if g.toasts == nil {
		g.toasts = kit.NewToastQueue()
	}
	return g.toasts
}

func (g *labGalleryState) batchMorphState(key string) *kit.MorphActionState {
	if g.batchExportMorph == nil {
		g.batchExportMorph = map[string]*kit.MorphActionState{}
	}
	st, ok := g.batchExportMorph[key]
	if !ok {
		st = &kit.MorphActionState{}
		g.batchExportMorph[key] = st
	}
	return st
}

func (g *labGalleryState) resetExpiredMorphs(now time.Time) bool {
	const morphHold = 5 * time.Second
	active := false
	check := func(st *kit.MorphActionState) {
		if st == nil {
			return
		}
		if st.Phase == kit.MorphDone && !st.PhaseSince.IsZero() && now.Sub(st.PhaseSince) >= morphHold {
			st.Phase = kit.MorphIdle
			st.PhaseSince = time.Time{}
		}
		if st.Phase != kit.MorphIdle {
			active = true
		}
	}
	check(&g.exportAllMorph)
	for _, st := range g.batchExportMorph {
		check(st)
	}
	return active
}

func (a *app) ensureSciCamera() *sciCameraSession {
	if a.sciCam == nil {
		a.sciCam = &sciCameraSession{
			captureFormat:    "dng+jpg",
			saveToPhotos:     true,
			albumName:        "AsterLab",
			flickerHz:        50,
			gridEnabled:      true,
			levelEnabled:     true,
			zoomFactor:       1.0,
			isoAuto:          true,
			shutterAuto:      true,
			wbMode:           "auto",
			selectedWBKelvin: 5200,
			focusAuto:        true,
			focusLensPos:     0.50,
			captureCh:        make(chan sciCaptureEvent, 2),
			telemCh:          make(chan sciTelemetryEvent, 4),
		}
	}
	return a.sciCam
}

func (a *app) ensureLabGallery() *labGalleryState {
	if a.labGallery == nil {
		a.labGallery = &labGalleryState{
			dirty:    true,
			imgCache: map[string]ui.ImageSource{},
			imgErr:   map[string]bool{},
		}
	}
	return a.labGallery
}

func (g *labGalleryState) cachedThumb(path string) ui.ImageSource {
	cleanPath := strings.TrimSpace(path)
	if g == nil || cleanPath == "" {
		return nil
	}
	info, statErr := os.Stat(cleanPath)
	if statErr != nil {
		return nil
	}
	cacheKey := fmt.Sprintf("%s|%d|%d", cleanPath, info.ModTime().UnixNano(), info.Size())

	g.imgMu.Lock()
	defer g.imgMu.Unlock()
	if g.imgCache == nil {
		g.imgCache = map[string]ui.ImageSource{}
	}
	if g.imgErr == nil {
		g.imgErr = map[string]bool{}
	}
	if img, ok := g.imgCache[cacheKey]; ok {
		return img
	}
	if g.imgErr[cacheKey] {
		return nil
	}
	raw, err := os.ReadFile(cleanPath)
	if err != nil {
		g.imgErr[cacheKey] = true
		return nil
	}
	img, err := ui.DecodeImage(raw)
	if err != nil {
		if len(g.imgErr) >= 64 {
			g.imgErr = map[string]bool{}
		}
		g.imgErr[cacheKey] = true
		return nil
	}
	const maxCachedThumbs = 64
	if len(g.imgCache) >= maxCachedThumbs && len(g.imgOrder) > 0 {
		oldest := g.imgOrder[0]
		g.imgOrder = g.imgOrder[1:]
		delete(g.imgCache, oldest)
	}
	g.imgCache[cacheKey] = img
	g.imgOrder = append(g.imgOrder, cacheKey)
	return img
}

func (a *app) openSciCamera(curTab shell.WorkspaceTab, _ *vault.LiveDocument, applyDoc func(string)) {
	c := ui.Current()
	sess := a.ensureSciCamera()
	if sess.cam != nil {
		sess.cam.Destroy()
		sess.cam = nil
	}
	sess.open = true
	sess.camInitFailed = false
	sess.tabPath = curTab.FilePath
	sess.applyDoc = applyDoc
	sess.dateYMD = time.Now().Format("2006-01-02")
	sess.expTag = scicamera.SanitizeExpTag(strings.TrimSuffix(filepath.Base(curTab.FilePath), filepath.Ext(curTab.FilePath)))
	if curTab.Title != "" {
		if t := scicamera.SanitizeExpTag(curTab.Title); t != "LAB" {
			sess.expTag = t
		}
	}
	sess.batchID = fmt.Sprintf("batch-%s-%s", strings.ReplaceAll(sess.dateYMD, "-", ""), time.Now().Format("150405"))
	sess.shotCount = 0
	sess.batchRawPaths = nil
	sess.batchFiles = nil
	sess.activeParam = ""
	sess.settingsOpen = false
	sess.torchEnabled = false
	sess.countdownRemaining = 0
	sess.zoomFactor = 1.0
	sess.zoomLog = 0
	sess.lastAppliedZoomLog = 0
	sess.zoomWheelOpen = false
	sess.busy = false
	sess.toastText = ""
	sess.lastPollAt = time.Time{}

	// Preload latest vault photo as default ghost candidate if none set yet.
	if sess.ghostImagePath == "" && a.vault != nil {
		g := a.ensureLabGallery()
		if g.dirty {
			a.refreshLabGallery()
		}
		if len(g.items) > 0 {
			sess.ghostImagePath = g.items[0].PreviewAbs
		}
	}

	if isMobileRuntime() && a.shell != nil && a.shell.MyGoWindow() != nil && sess.captureOverride == nil {
		cam, err := scicamera.New(a.shell.MyGoWindow(), scicamera.Options{})
		if err != nil {
			sess.camInitFailed = true
			sess.setToast("相机启动失败: " + err.Error())
		} else {
			sess.cam = cam
			lvl := sess.levelEnabled
			a.applySciControl(scicamera.ControlRequest{LevelEnabled: &lvl})
		}
	}
	if c != nil {
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
	}
}

func (s *sciCameraSession) setToast(msg string) {
	s.toastText = msg
	s.toastUntil = time.Now().Add(2200 * time.Millisecond)
}

func (a *app) closeSciCamera() {
	if a.sciCam == nil {
		return
	}
	a.sciCam.open = false
	if a.sciCam.cam != nil {
		a.sciCam.cam.Destroy()
		a.sciCam.cam = nil
	}
	a.sciCam.busy = false
	a.sciCam.polling = false
	a.sciCam.settingsOpen = false
	a.sciCam.activeParam = ""
	a.sciCam.countdownRemaining = 0
	a.sciCam.torchEnabled = false
	a.sciCam.zoomWheelOpen = false
}

func (a *app) openLabGallery(curTab *shell.WorkspaceTab, applyDoc func(string)) {
	g := a.ensureLabGallery()
	g.open = true
	g.fromCamera = a.sciCam != nil && a.sciCam.open
	g.lightboxOpen = false
	g.lightboxState = kit.DarkroomLightboxState{Zoom: 1.0}
	g.dirty = true
	g.exportAllMorph = kit.MorphActionState{}
	g.batchExportMorph = map[string]*kit.MorphActionState{}
	if curTab != nil && curTab.Kind == shell.TabFile {
		g.tabPath = curTab.FilePath
	} else if a.sciCam != nil && a.sciCam.tabPath != "" {
		g.tabPath = a.sciCam.tabPath
	}
	if applyDoc != nil {
		g.applyDoc = applyDoc
	} else if a.sciCam != nil && a.sciCam.applyDoc != nil {
		g.applyDoc = a.sciCam.applyDoc
	}
	a.refreshLabGallery()
}

func (a *app) refreshLabGallery() {
	g := a.ensureLabGallery()
	if a.vault == nil {
		g.items = nil
		g.dirty = false
		return
	}
	g.items = scicamera.ScanLabGallery(a.vault.AssetsDir())
	g.dirty = false
	if len(g.items) > 0 {
		found := false
		for _, it := range g.items {
			if it.LabPhotoID == g.selectedID {
				found = true
				break
			}
		}
		if !found {
			g.selectedID = g.items[0].LabPhotoID
		}
	}
}

func (a *app) pollSciCamera() {
	c := ui.Current()
	sess := a.sciCam
	if sess == nil || !sess.open {
		return
	}
	for {
		select {
		case ev := <-sess.captureCh:
			sess.busy = false
			if ev.err != nil {
				sess.setToast("拍摄失败: " + ev.err.Error())
				mygo.Haptics.Warning()
			} else {
				a.handleSciCaptureSuccess(ev.res)
			}
		case tv := <-sess.telemCh:
			sess.polling = false
			if tv.err == nil {
				sess.telemetry = tv.telem
				if !sess.zoomWheelOpen && tv.telem.ZoomFactor >= 1.0 && math.Abs(tv.telem.ZoomFactor-sess.zoomFactor) > 0.04 {
					sess.zoomFactor = tv.telem.ZoomFactor
					sess.zoomLog = math.Log2(sess.zoomFactor)
					sess.lastAppliedZoomLog = sess.zoomLog
				}
			}
		default:
			goto doneDrain
		}
	}
doneDrain:
	if sess.countdownRemaining > 0 && !time.Now().Before(sess.countdownNextAt) {
		sess.countdownRemaining--
		if sess.countdownRemaining <= 0 {
			a.executeSciCaptureNow()
		} else {
			sess.countdownNextAt = time.Now().Add(time.Second)
			mygo.Haptics.Light()
		}
	}
	if sess.cam != nil && !sess.polling && time.Since(sess.lastPollAt) >= 200*time.Millisecond {
		sess.polling = true
		sess.lastPollAt = time.Now()
		cam := sess.cam
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
			defer cancel()
			t, err := cam.Telemetry(ctx)
			select {
			case sess.telemCh <- sciTelemetryEvent{telem: t, err: err}:
			default:
			}
		}()
	}
	if sess.cam != nil || sess.countdownRemaining > 0 || (sess.toastText != "" && time.Now().Before(sess.toastUntil)) || time.Now().Before(sess.flashUntil) {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(150 * time.Millisecond)
	}
}

func (a *app) applySciControl(req scicamera.ControlRequest) {
	sess := a.sciCam
	if sess == nil || sess.cam == nil {
		return
	}
	cam := sess.cam
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		t, err := cam.Configure(ctx, req)
		if err == nil {
			select {
			case sess.telemCh <- sciTelemetryEvent{telem: t}:
			default:
			}
		}
	}()
}

func (a *app) syncManualExposureControl(sess *sciCameraSession) {
	if sess.isoAuto && sess.shutterAuto {
		lock := false
		a.applySciControl(scicamera.ControlRequest{ExposureLocked: &lock})
		return
	}
	lock := true
	req := scicamera.ControlRequest{ExposureLocked: &lock}
	if !sess.isoAuto && sess.selectedISO > 0 {
		req.ISO = sess.selectedISO
	}
	if !sess.shutterAuto && sess.selectedShutterS > 0 {
		req.ShutterS = sess.selectedShutterS
	}
	a.applySciControl(req)
}

func (a *app) toggleSciBatchLock() {
	sess := a.sciCam
	if sess == nil {
		return
	}
	sess.allLocked = !sess.allLocked
	if sess.allLocked {
		lock := true
		// Lock-what-you-see: capture actual metered ISO + shutter without jumping down to MinISO.
		if sess.isoAuto && sess.telemetry.ISO > 0 {
			sess.isoAuto = false
			sess.selectedISO = sess.telemetry.ISO
		}
		if sess.shutterAuto && sess.telemetry.ShutterS > 0 {
			sess.shutterAuto = false
			sess.selectedShutterS = sess.telemetry.ShutterS
		}
		req := scicamera.ControlRequest{
			ExposureLocked: &lock,
			ISO:            sess.selectedISO,
			ShutterS:       sess.selectedShutterS,
			FocusMode:      "lock_current",
		}
		sess.focusAuto = false
		sess.focusLocked = true
		if sess.telemetry.FocusLensPos > 0 {
			sess.focusLensPos = sess.telemetry.FocusLensPos
		}
		if sess.wbMode == "auto" {
			req.WBMode = "lock_current"
			sess.wbMode = "lock_current"
			if sess.telemetry.WBKelvin > 0 {
				sess.selectedWBKelvin = sess.telemetry.WBKelvin
			}
		}
		a.applySciControl(req)
		if sess.telemetry.Running {
			sess.refPitchDeg = sess.telemetry.PitchDeg
			sess.refRollDeg = sess.telemetry.RollDeg
			sess.hasRefPose = true
		}
		sess.setToast("已锁定 AE / AWB / AF")
		mygo.Haptics.Success()
		return
	}
	lock := false
	sess.isoAuto = true
	sess.shutterAuto = true
	sess.wbMode = "auto"
	sess.focusAuto = true
	sess.focusLocked = false
	sess.evBias = 0
	ev := 0.0
	a.applySciControl(scicamera.ControlRequest{
		ExposureLocked: &lock,
		EVBias:         &ev,
		WBMode:         "auto",
		FocusMode:      "auto",
	})
	sess.setToast("已恢复自动参数")
	mygo.Haptics.Selection()
}

func (a *app) triggerSciCapture() {
	sess := a.sciCam
	if sess == nil || sess.busy || a.vault == nil {
		return
	}
	if sess.cam == nil && sess.captureOverride == nil {
		sess.setToast("当前无物理相机")
		return
	}
	if sess.countdownRemaining > 0 {
		sess.countdownRemaining = 0
		sess.setToast("已取消定时拍摄")
		mygo.Haptics.Selection()
		return
	}
	if sess.timerSeconds > 0 {
		sess.countdownRemaining = sess.timerSeconds
		sess.countdownNextAt = time.Now().Add(time.Second)
		mygo.Haptics.Light()
		return
	}
	a.executeSciCaptureNow()
}

func (a *app) executeSciCaptureNow() {
	sess := a.sciCam
	if sess == nil || sess.busy || a.vault == nil {
		return
	}
	if sess.cam == nil && sess.captureOverride == nil {
		return
	}
	fmtMode := sess.captureFormat
	if fmtMode == "" {
		fmtMode = "dng+jpg"
	}
	labID := scicamera.NextLabPhotoID(a.vault.AssetsDir(), sess.dateYMD, sess.expTag, scicamera.RoleSample)
	opts := scicamera.CaptureOptions{
		CaptureRaw:    fmtMode != "jpg",
		CaptureFormat: fmtMode,
		SaveToPhotos:  sess.saveToPhotos,
		AlbumName:     sess.albumName,
		LabPhotoID:    labID,
	}
	sess.busy = true
	sess.flashUntil = time.Now().Add(140 * time.Millisecond)
	mygo.Haptics.Light()

	cam := sess.cam
	override := sess.captureOverride
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		var res scicamera.CaptureResult
		var err error
		if override != nil {
			res, err = override(ctx, opts)
		} else {
			res, err = cam.Capture(ctx, opts)
		}
		sess.captureCh <- sciCaptureEvent{res: res, err: err}
	}()
}

func (a *app) handleSciCaptureSuccess(res scicamera.CaptureResult) {
	c := ui.Current()
	sess := a.sciCam
	if sess == nil || a.vault == nil {
		return
	}
	labID := scicamera.NextLabPhotoID(a.vault.AssetsDir(), sess.dateYMD, sess.expTag, scicamera.RoleSample)
	expMode := "auto"
	if res.Telemetry.ExposureLocked || !sess.isoAuto || !sess.shutterAuto || sess.allLocked {
		expMode = "locked"
	}
	wbMode := sess.wbMode
	if wbMode == "" {
		wbMode = "auto"
	}
	focusMode := "auto"
	if res.Telemetry.FocusLocked || !sess.focusAuto || sess.allLocked {
		focusMode = "locked"
	}
	bitDepth := res.BitDepth
	if bitDepth <= 0 {
		bitDepth = 8
	}
	rawFmt := res.RawFormat
	if rawFmt == "" {
		if res.RawPath != "" {
			rawFmt = "bayer_cfa_dng"
		} else {
			rawFmt = "processed_jpeg"
		}
	}
	if sess.shotCount == 0 && !sess.hasRefPose {
		sess.refPitchDeg = res.Telemetry.PitchDeg
		sess.refRollDeg = res.Telemetry.RollDeg
		sess.hasRefPose = true
	}

	flickerHz := sess.flickerHz
	if flickerHz <= 0 {
		flickerHz = 50
	}

	meta := scicamera.PhotoMetadata{
		Schema:        scicamera.MetadataSchema,
		LabPhotoID:    labID,
		PhotosAssetID: res.PhotosAssetID,
		Raw: scicamera.RawInfo{
			Format:           rawFmt,
			BitDepth:         bitDepth,
			SmartHDRDisabled: rawFmt == "bayer_cfa_dng",
			MultiFrameFusion: false,
			AsShotNeutral:    res.AsShotNeutral,
		},
		Exposure: scicamera.ExposureInfo{
			ISO:                res.Telemetry.ISO,
			DeviceMinNativeISO: res.Telemetry.MinISO,
			ShutterS:           res.Telemetry.ShutterS,
			ApertureF:          res.Telemetry.ApertureF,
			EVBias:             res.Telemetry.EVBias,
			FlickerGridHz:      flickerHz,
			ExposureMode:       expMode,
			WBMode:             wbMode,
			WBKelvinEst:        res.Telemetry.WBKelvin,
			WBTintEst:          res.Telemetry.WBTint,
			WBRGBGains:         res.Telemetry.WBGains,
		},
		Geometry: scicamera.GeometryInfo{
			DeviceModel:       res.Telemetry.DeviceModel,
			OSVersion:         res.Telemetry.OSVersion,
			PhysicalCameraID:  "builtInWideAngleCamera_back",
			FocalLengthMM:     res.Telemetry.FocalLengthMM,
			FocalLength35mmEq: 24,
			DigitalZoomFactor: sess.zoomFactor,
			FocusMode:         focusMode,
			FocusLensPosition: res.Telemetry.FocusLensPos,
			IMUPitchDeg:       res.Telemetry.PitchDeg,
			IMURollDeg:        res.Telemetry.RollDeg,
			IMUYawDeg:         res.Telemetry.YawDeg,
		},
		Calibration: scicamera.CalibrationInfo{
			FlatFieldAssetID:  sess.flatFieldAssetID,
			ColorSpacePreview: "sRGB",
		},
		Experiment: scicamera.ExperimentInfo{
			ExperimentID:      sess.expTag,
			BatchID:           sess.batchID,
			FrameRole:         scicamera.RoleSample,
			BatchRefAssetID:   sess.batchRefAssetID,
			CapturedAt:        time.Now().Format(time.RFC3339),
			NonDestructiveOps: []string{},
		},
	}

	archived, err := scicamera.SaveCapturedTrio(a.vault.AssetsDir(), labID, res.PreviewPath, res.RawPath, meta)
	if err != nil {
		sess.setToast("归档原片失败: " + err.Error())
		return
	}
	_, _ = a.generateAssetPreviewSidecar(archived.PreviewRel)
	if a.labGallery != nil {
		a.labGallery.dirty = true
	}

	sess.shotCount++
	sess.lastPreviewRel = archived.PreviewRel
	sess.lastRawRel = archived.RawRel
	sess.lastMetaRel = archived.MetaRel
	sess.lastPreviewAbs = archived.PreviewAbs
	sess.lastRawAbs = archived.RawAbs
	sess.lastMetaAbs = archived.MetaAbs
	sess.ghostImagePath = archived.PreviewAbs
	if sess.batchRefAssetID == "" {
		sess.batchRefAssetID = archived.LabPhotoID
	}
	if archived.RawAbs != "" {
		sess.batchRawPaths = append(sess.batchRawPaths, archived.RawAbs)
	}
	if archived.PreviewAbs != "" {
		sess.batchFiles = append(sess.batchFiles, archived.PreviewAbs)
	}
	if archived.MetaAbs != "" {
		sess.batchFiles = append(sess.batchFiles, archived.MetaAbs)
	}

	tag := "已拍 JPG"
	if archived.RawAbs != "" {
		if sess.captureFormat == "dng" {
			tag = "已存 DNG"
		} else {
			tag = "已存 DNG+JPG"
		}
	}
	if res.PhotosAssetID != "" {
		tag += " · 相册"
	}
	sess.setToast(tag + " (" + archived.LabPhotoID + ")")
	mygo.Haptics.Success()
	if c != nil {
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
	}
}

func (a *app) shareLabFilesWithResult(files []string, label string, emitPageToast bool) (bool, string, kit.ToastTone) {
	var clean []string
	for _, f := range files {
		if f == "" {
			continue
		}
		if _, err := os.Stat(f); err == nil {
			clean = append(clean, f)
		}
	}
	notifyPage := func(msg, tone string) {
		if emitPageToast {
			addPageToast(msg, tone)
		}
	}
	if len(clean) == 0 {
		msg := "暂无可导出的原片文件"
		notifyPage(msg, components.ToastWarning)
		return false, msg, kit.ToastWarning
	}
	if runtime.GOOS == "ios" || runtime.GOOS == "android" {
		if err := mygo.Share(mygo.ShareOptions{
			Text:  label,
			Files: clean,
		}); err != nil {
			msg := "分享原片失败：" + err.Error()
			notifyPage(msg, components.ToastWarning)
			return false, msg, kit.ToastWarning
		}
		return true, fmt.Sprintf("已调起分享 %d 个原片文件", len(clean)), kit.ToastSuccess
	}
	if len(clean) == 1 {
		data, err := os.ReadFile(clean[0])
		if err != nil {
			msg := "读取原片失败：" + err.Error()
			notifyPage(msg, components.ToastWarning)
			return false, msg, kit.ToastWarning
		}
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(clean[0])), ".")
		savedPath, saveErr := a.saveExportBytes(filepath.Base(clean[0]), "导出科研原片", mygo.FileFilter{Name: "科研原片", Extensions: []string{ext}}, data)
		if saveErr != nil {
			msg := "导出原片失败：" + saveErr.Error()
			notifyPage(msg, components.ToastWarning)
			return false, msg, kit.ToastWarning
		}
		if strings.TrimSpace(savedPath) == "" {
			return false, "已取消导出", kit.ToastInfo
		}
		return true, "已导出：" + filepath.Base(savedPath), kit.ToastSuccess
	}
	if a.vault != nil {
		dest := filepath.Join(filepath.Dir(clean[0]), "export_"+time.Now().Format("150405"))
		rep, err := scicamera.ExportBatchBundle(a.vault.AssetsDir(), "", dest)
		if err == nil {
			msg := fmt.Sprintf("已打包 %d 组科研原片至 %s", rep.ShotCount, filepath.Base(dest))
			notifyPage(fmt.Sprintf("已打包 %d 组科研原片至 %s", rep.ShotCount, dest), components.ToastSuccess)
			return true, msg, kit.ToastSuccess
		}
	}
	msg := fmt.Sprintf("共就绪 %d 个原片与元数据文件", len(clean))
	notifyPage(msg, components.ToastSuccess)
	return true, msg, kit.ToastSuccess
}

func (a *app) shareLabFiles(files []string, label string) {
	_, _, _ = a.shareLabFilesWithResult(files, label, true)
}

func (a *app) exportLabFilesWithFeedback(files []string, label string, morph *kit.MorphActionState) {
	ok, msg, tone := a.shareLabFilesWithResult(files, label, false)
	if morph != nil {
		if ok {
			morph.Phase = kit.MorphDone
			morph.PhaseSince = time.Now()
		} else {
			morph.Phase = kit.MorphIdle
			morph.PhaseSince = time.Time{}
		}
	}
	if g := a.labGallery; g != nil && msg != "" {
		g.ensureToasts().Push(kit.Toast{
			Tone:     tone,
			Message:  msg,
			Duration: 5 * time.Second,
		})
	}
}

func (a *app) routeArchivedPhotoIntoDoc(relAsset, rawAbs, labID string) {
	sess := a.sciCam
	tabPath := ""
	var applyDoc func(string)
	if a.labGallery != nil && a.labGallery.tabPath != "" {
		tabPath = a.labGallery.tabPath
		applyDoc = a.labGallery.applyDoc
	} else if sess != nil && sess.tabPath != "" {
		tabPath = sess.tabPath
		applyDoc = sess.applyDoc
	} else if a.shell != nil {
		if tab := a.shell.ActiveTab(); tab != nil && tab.Kind == shell.TabFile {
			tabPath = tab.FilePath
		}
	}
	if tabPath == "" || a.docStore == nil || relAsset == "" {
		return
	}
	ld, err := a.docStore.Open(tabPath)
	if err != nil || ld == nil {
		return
	}
	if applyDoc == nil {
		applyDoc = func(next string) {
			if next == ld.Source {
				return
			}
			_ = ld.ApplyEdit(next)
			ld.NotifySaved(a.vault, false)
			if a.vaultIndex != nil {
				a.vaultIndex.UpsertSource(tabPath, ld.Source)
			}
			if a.liveEditorSynced != nil {
				a.liveEditorSynced[tabPath] = strings.ReplaceAll(ld.Source, "\r\n", "\n")
			}
			a.refreshVaultTreeAndCalendar()
		}
	}
	safeAsset := sanitizeWikiAssetPath(relAsset)
	var platFmt, excPct int
	if a.shell != nil {
		platFmt = a.shell.DefaultPlateFormat
		excPct = a.shell.DefaultExcessPct
	}
	opts := collectPhotoRouteOptions(ld.Parsed)
	if len(opts) > 0 {
		a.pendingPhotoRoute = &photoRouteRequest{
			open:       true,
			asset:      safeAsset,
			rawAbs:     rawAbs,
			labPhotoID: labID,
			tabPath:    tabPath,
			options:    opts,
			applyDoc:   applyDoc,
		}
		return
	}
	res := executePhotoRouteChoice(ld.Source, astercmd.ModeEdit, platFmt, excPct, safeAsset, photoRouteOption{Kind: "inline_embed"})
	if res.OK {
		applyDoc(res.NextSource)
		addPageToast("已归档照片并插入 ![[...]] 图片卡片", components.ToastSuccess)
	}
}

func formatShutterShort(s float64) string {
	if s <= 0 {
		return "自动"
	}
	if s < 0.8 {
		denom := math.Round(1.0 / s)
		if denom < 1 {
			denom = 1
		}
		return fmt.Sprintf("1/%.0f", denom)
	}
	return fmt.Sprintf("%.1fs", s)
}

func (a *app) renderSciCameraOverlay() {
	c := ui.Current()
	sess := a.sciCam
	if sess == nil || !sess.open {
		return
	}
	if a.labGallery != nil && a.labGallery.open {
		return
	}
	a.pollSciCamera()

	tok := theme.DarkTokens()
	// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
	safeTop, safeRight, safeBottom, safeLeft := c.SafeArea()
	g := a.ensureLabGallery()

	ui.Overlay(func() {
		// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		root := ui.Column().Key("sci-camera-overlay").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.Canvas)).Modal()
		root.Children(func() {
			// ============================================================
			// ZONE 1: ULTRA-MINIMAL TOP BAR (Close | Torch | Timer | Format | •••)
			// ============================================================
			// TODO(mygo 1.0): .Padding(safeTop + float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Key("sci-cam-topbar").Style(style.Width(style.Fill), style.Padding(safeTop+float32(tok.Spacing8), safeRight+float32(tok.Spacing16), float32(tok.Spacing8), safeLeft+float32(tok.Spacing16)), style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.Background(tok.Canvas)).Children(func() {
				closeBtn := ui.ButtonBase().Key("sci-cam-close").Size(float32(tok.Spacing32), float32(tok.Spacing32)).
					Style(style.Align(style.Center), style.Justify(style.Center)).Label("关闭相机").
					OnClick(func() {
						mygo.Haptics.Selection()
						a.closeSciCamera()
					})
				theme.ApplyTactilePress(closeBtn)
				closeBtn.Children(func() {
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(lucide.X()).Size(float32(tok.IconLg), float32(tok.IconLg)).Style(style.TextColor(tok.Text))
				})

				ui.Spacer()

				// Practical Utility #1: Constant Benchtop Fill Torch
				torchCol := tok.TextMuted
				if sess.torchEnabled {
					torchCol = tok.Warning
				}
				torchBtn := ui.ButtonBase().Key("sci-cam-torch").Size(float32(tok.Spacing32), float32(tok.Spacing32)).
					Style(style.Align(style.Center), style.Justify(style.Center)).Label("常亮补光灯").
					OnClick(func() {
						if sess.telemetry.Running && !sess.telemetry.TorchAvailable && !sess.torchEnabled {
							sess.setToast("当前镜头不支持常亮补光灯")
							mygo.Haptics.Warning()
							return
						}
						sess.torchEnabled = !sess.torchEnabled
						on := sess.torchEnabled
						a.applySciControl(scicamera.ControlRequest{TorchEnabled: &on})
						if on {
							sess.setToast("已开启常亮补光灯")
						} else {
							sess.setToast("已关闭常亮补光灯")
						}
						mygo.Haptics.Selection()
					})
				theme.ApplyTactilePress(torchBtn)
				torchBtn.Children(func() {
					// TODO(mygo 1.0): .TextColor(torchCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(lucide.Flashlight()).Size(float32(tok.IconMd), float32(tok.IconMd)).Style(style.TextColor(torchCol))
				})

				// Practical Utility #2: Anti-shake Self-Timer (0s -> 2s -> 5s)
				timerCol := tok.TextMuted
				if sess.timerSeconds > 0 {
					timerCol = tok.Accent
				}
				// TODO(mygo 1.0): .Height(float32(tok.Spacing32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				timerBtn := ui.ButtonBase().Key("sci-cam-timer").Style(style.Height(float32(tok.Spacing32)), style.Padding(0, float32(tok.Spacing4)), style.Align(style.Center), style.Justify(style.Center)).Label("定时防抖快门").
					OnClick(func() {
						switch sess.timerSeconds {
						case 0:
							sess.timerSeconds = 2
							sess.setToast("已开启 2s 定时防抖快门")
						case 2:
							sess.timerSeconds = 5
							sess.setToast("已开启 5s 定时防抖快门")
						default:
							sess.timerSeconds = 0
							sess.countdownRemaining = 0
							sess.setToast("已关闭定时快门")
						}
						mygo.Haptics.Selection()
					})
				theme.ApplyTactilePress(timerBtn)
				timerBtn.Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
						// TODO(mygo 1.0): .TextColor(timerCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(lucide.Timer()).Size(float32(tok.IconMd), float32(tok.IconMd)).Style(style.TextColor(timerCol))
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if sess.timerSeconds > 0 {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(timerCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Textf("%ds", sess.timerSeconds).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(timerCol), style.FontFeatures("tnum"), style.SingleLine(true))
						}
					})
				})

				// Explicit scientific format cycle: DNG+JPG -> DNG -> JPG
				rawAvail := !sess.telemetry.Running || sess.telemetry.RawSupported
				if sess.captureFormat == "" {
					sess.captureFormat = "dng+jpg"
				}
				fmtLbl := "DNG+JPG"
				fmtFg := tok.Text
				if !rawAvail {
					fmtLbl = "JPG"
					fmtFg = tok.TextMuted
				} else {
					switch sess.captureFormat {
					case "dng":
						fmtLbl = "DNG"
						fmtFg = tok.Accent
					case "jpg":
						fmtLbl = "JPG"
						fmtFg = tok.TextMuted
					}
				}
				// TODO(mygo 1.0): .Height(float32(tok.Spacing32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				fmtBtn := ui.ButtonBase().Key("sci-cam-fmt").Style(style.Height(float32(tok.Spacing32)), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Align(style.Center), style.Justify(style.Center)).Label("切换格式").
					OnClick(func() {
						if !rawAvail {
							sess.captureFormat = "jpg"
							sess.setToast("当前设备仅支持 JPG 格式")
							mygo.Haptics.Warning()
							return
						}
						switch sess.captureFormat {
						case "dng+jpg":
							sess.captureFormat = "dng"
							sess.setToast("格式：仅保存无损 DNG（库内保留缩略图）")
						case "dng":
							sess.captureFormat = "jpg"
							sess.setToast("格式：仅保存 JPG 预览")
						default:
							sess.captureFormat = "dng+jpg"
							sess.setToast("格式：DNG 原片 + JPG 双轨保存")
						}
						mygo.Haptics.Selection()
					})
				theme.ApplyTactilePress(fmtBtn)
				fmtBtn.Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(fmtFg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(fmtLbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(fmtFg), style.SingleLine(true))
				})

				// Single calm overflow button ("•••") housing Grid / Level / Ghost / Sync / Flicker
				menuCol := tok.Text
				if sess.settingsOpen {
					menuCol = tok.Accent
				}
				menuBtn := ui.ButtonBase().Key("sci-cam-settings").Size(float32(tok.Spacing32), float32(tok.Spacing32)).
					Style(style.Align(style.Center), style.Justify(style.Center)).Label("相机菜单").
					OnClick(func() {
						sess.settingsOpen = !sess.settingsOpen
						if sess.settingsOpen {
							sess.activeParam = ""
						}
						mygo.Haptics.Selection()
					})
				theme.ApplyTactilePress(menuBtn)
				menuBtn.Children(func() {
					// TODO(mygo 1.0): .TextColor(menuCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(lucide.Ellipsis()).Size(float32(tok.IconLg), float32(tok.IconLg)).Style(style.TextColor(menuCol))
				})
			})

			// ============================================================
			// ZONE 2: ROUNDED INSET 4:3 VIEWFINDER FRAME
			// ============================================================
			// TODO(mygo 1.0): .Padding(safeRight + float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			vfWrap := ui.Box().Key("sci-cam-vf-wrap").Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.Padding(0, safeRight+float32(tok.Spacing12), 0, safeLeft+float32(tok.Spacing12)), style.Align(style.Center), style.Justify(style.Center), style.Overflow(style.Clip), style.Background(tok.Canvas))
			vfWrap.Children(func() {
				// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated.Alpha(0.28)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				vf := ui.Box().Key("sci-cam-vf").Style(style.Width(style.Fill), style.AspectRatio(0.75), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Elevated.Alpha(0.28)), style.Overflow(style.Clip))
				vf.Children(func() {
					// Live native viewfinder or ultra-quiet placeholder
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if sess.cam != nil && sess.cam.View() != nil {
						ui.WebView(sess.cam.View()).Style(style.Width(style.Fill), style.Height(style.Fill))
					} else {
						ui.Box().Key("sci-cam-sim-viewfinder").Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).IgnoreInput(true).Children(func() {
							// TODO(mygo 1.0): .TextColor(tok.TextMuted.Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Icon(lucide.Camera()).Size(float32(tok.Spacing32), float32(tok.Spacing32)).Style(style.TextColor(tok.TextMuted.Alpha(0.35)))
						})
					}

					// Optional 22% Ghost Overlay (IgnoreInput lets touch reach native AVPreview for focus/zoom)
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if sess.ghostEnabled && sess.ghostImagePath != "" {
						if ghostImg := g.cachedThumb(sess.ghostImagePath); ghostImg != nil {
							ui.Box().Key("sci-cam-ghost-wrap").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).IgnoreInput(true).Children(func() {
								ui.Image(ghostImg).Style(style.Width(style.Fill), style.Height(style.Fill), style.Opacity(0.22))
							})
						}
					}

					// Optional 3x3 Rule-of-Thirds Grid
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if sess.gridEnabled {
						gridOverlay := ui.Box().Key("sci-cam-grid-lines").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill)).IgnoreInput(true)
						gridOverlay.Children(func() {
							ui.Row().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill)).IgnoreInput(true).Children(func() {
								ui.Box().Style(style.Grow(1), style.Height(style.Fill))
								// TODO(mygo 1.0): .Background(tok.Text.Alpha(0.18)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(style.Width(1), style.Height(style.Fill), style.Background(tok.Text.Alpha(0.18)))
								ui.Box().Style(style.Grow(1), style.Height(style.Fill))
								// TODO(mygo 1.0): .Background(tok.Text.Alpha(0.18)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(style.Width(1), style.Height(style.Fill), style.Background(tok.Text.Alpha(0.18)))
								ui.Box().Style(style.Grow(1), style.Height(style.Fill))
							})
							ui.Column().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill)).IgnoreInput(true).Children(func() {
								ui.Box().Style(style.Grow(1), style.Width(style.Fill))
								// TODO(mygo 1.0): .Background(tok.Text.Alpha(0.18)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(tok.Text.Alpha(0.18)))
								ui.Box().Style(style.Grow(1), style.Width(style.Fill))
								// TODO(mygo 1.0): .Background(tok.Text.Alpha(0.18)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(tok.Text.Alpha(0.18)))
								ui.Box().Style(style.Grow(1), style.Width(style.Fill))
							})
						})
					}

					// Apple Camera Visual Level (Go canvas on non-iOS/headless; native 60Hz CAShapeLayer on iOS hardware)
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if sess.levelEnabled && (sess.cam == nil || runtime.GOOS != "ios") {
						pitch := sess.telemetry.PitchDeg
						roll := sess.telemetry.RollDeg
						warnCol := tok.Warning
						refCol := tok.Text.Alpha(0.75)
						centerCol := tok.Text
						ui.Box().Key("sci-cam-level-hud").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill)).IgnoreInput(true).
							Draw(func(p *ui.Painter, r ui.Rect) {
								cx := r.X + r.W*0.5
								cy := r.Y + r.H*0.5
								if math.Abs(pitch) >= 58.0 {
									pitchErr := 90.0 - pitch
									if pitch < 0 {
										pitchErr = -90.0 - pitch
									}
									clampOffset := func(deg float64) float32 {
										v := deg * 2.2
										if v > 36 {
											v = 36
										} else if v < -36 {
											v = -36
										}
										return float32(v)
									}
									dx := clampOffset(roll)
									dy := clampOffset(pitchErr)
									aligned := math.Sqrt(roll*roll+pitchErr*pitchErr) < 1.5
									fixedCol := tok.Text.Alpha(0.55)
									if aligned {
										dx, dy = 0, 0
										fixedCol = warnCol
									}
									p.StrokePolyline([][2]float32{{cx - 12, cy}, {cx + 12, cy}}, 1.5, fixedCol)
									p.StrokePolyline([][2]float32{{cx, cy - 12}, {cx, cy + 12}}, 1.5, fixedCol)
									mx, my := cx+dx, cy+dy
									p.StrokePolyline([][2]float32{{mx - 12, my}, {mx + 12, my}}, 1.8, warnCol)
									p.StrokePolyline([][2]float32{{mx, my - 12}, {mx, my + 12}}, 1.8, warnCol)
									return
								}
								aligned := math.Abs(roll) <= 1.2
								dashCol := refCol
								barCol := centerCol
								angleRad := -roll * math.Pi / 180.0
								if aligned {
									dashCol = warnCol
									barCol = warnCol
									angleRad = 0
								}
								p.StrokePolyline([][2]float32{{cx - 64, cy}, {cx - 42, cy}}, 1.5, dashCol)
								p.StrokePolyline([][2]float32{{cx + 42, cy}, {cx + 64, cy}}, 1.5, dashCol)
								half := 26.0
								cdx := float32(half * math.Cos(angleRad))
								cdy := float32(half * math.Sin(angleRad))
								p.StrokePolyline([][2]float32{{cx - cdx, cy - cdy}, {cx + cdx, cy + cdy}}, 2.0, barCol)
							})
					}

					// Self-timer large center countdown overlay
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if sess.countdownRemaining > 0 {
						ui.Box().Key("sci-cam-countdown").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).IgnoreInput(true).Children(func() {
							// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(tok.Scrim.Alpha(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Size(float32(tok.Spacing48)+float32(tok.Spacing16), float32(tok.Spacing48)+float32(tok.Spacing16)).
								Style(style.Radius(float32(tok.PillRadius)), style.Background(tok.Scrim.Alpha(0.75)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextPage)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Textf("%d", sess.countdownRemaining).
									Style(style.FontSize(float32(tok.TextPage)), style.FontWeight(style.Bold), style.TextColor(tok.Warning), style.FontFeatures("tnum"))
							})
						})
					}

					// Apple-style bottom-edge zoom preset stops & expandable ruler wheel dial
					maxZoom := 6.0
					if sess.telemetry.MaxZoom >= 1.5 {
						maxZoom = sess.telemetry.MaxZoom
					}
					if sess.zoomFactor < 1.0 {
						sess.zoomFactor = 1.0
					}
					maxLog := math.Log2(maxZoom)
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if sess.zoomWheelOpen {
						// TODO(mygo 1.0): .Bottom(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Bottom(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Left(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Right(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Right(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.Scrim.Alpha(0.84)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Key("sci-cam-zoom-wheel-panel").Style(style.Position(style.Absolute), style.Bottom(float32(tok.Spacing8)), style.Left(float32(tok.Spacing12)), style.Right(float32(tok.Spacing12)), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Scrim.Alpha(0.84)), style.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(style.Gap(float32(tok.Spacing4))).Children(func() {
									for _, z := range []float64{1.0, 2.0, 3.0} {
										z := z
										if z > maxZoom {
											continue
										}
										active := math.Abs(sess.zoomFactor-z) < 0.15
										bg, fg := tok.Elevated.Alpha(0.7), tok.TextMuted
										if active {
											bg, fg = tok.Surface, tok.Warning
										}
										// TODO(mygo 1.0): .Height(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										zb := ui.ButtonBase().Key(fmt.Sprintf("sci-zw-stop-%.0f", z)).
											Style(style.Height(float32(tok.Spacing24)), style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Background(bg), style.Align(style.Center), style.Justify(style.Center)).
											Label(fmt.Sprintf("缩放 %.0f×", z)).
											OnClick(func() {
												sess.zoomFactor = z
												sess.zoomLog = math.Log2(z)
												sess.lastAppliedZoomLog = sess.zoomLog
												a.applySciControl(scicamera.ControlRequest{ZoomFactor: z})
												mygo.Haptics.Selection()
											})
										zb.Children(func() {
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Textf("%.0f×", z).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(fg), style.FontFeatures("tnum"), style.SingleLine(true))
										})
									}
								})
								ui.Spacer()
								// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Textf("%.1f×", sess.zoomFactor).
									Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Warning), style.FontFeatures("tnum"), style.SingleLine(true))
								ui.Spacer()
								// TODO(mygo 1.0): .Height(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Background(tok.Elevated.Alpha(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								closeWheel := ui.ButtonBase().Key("sci-zw-close").Style(style.Height(float32(tok.Spacing24)), style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Background(tok.Elevated.Alpha(0.75)), style.Align(style.Center), style.Justify(style.Center)).Label("收起缩放滚轮").
									OnClick(func() {
										sess.zoomWheelOpen = false
										mygo.Haptics.Selection()
									})
								closeWheel.Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text("收起").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.SingleLine(true))
								})
							})

							// TODO(mygo 1.0): ui.SliderBase takes a signal in 1.0, not a pointer: keep sess.zoomLog in a *ui.Signal and pass it
							// TODO(mygo 1.0): .Height(float32(tok.Spacing32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							wheel := ui.SliderBase(&sess.zoomLog, 0, maxLog).Key("sci-zoom-wheel").
								Style(style.Width(style.Fill), style.Height(float32(tok.Spacing32))).Label("缩放滚轮")
							wheel.Draw(func(p *ui.Painter, r ui.Rect) {
								norm := float32(0)
								if maxLog > 0 {
									norm = float32(sess.zoomLog / maxLog)
								}
								cx := r.X + r.W*0.5
								span := r.W * 0.72
								originX := cx - norm*span
								const totalTicks = 36
								for i := 0; i <= totalTicks; i++ {
									tx := originX + (float32(i)/float32(totalTicks))*span
									if tx < r.X+4 || tx > r.X+r.W-4 {
										continue
									}
									distNorm := float32(math.Abs(float64(tx-cx))) / (r.W * 0.5)
									alpha := float32(0.85) * (1.0 - distNorm*0.75)
									if alpha < 0.12 {
										alpha = 0.12
									}
									h := float32(7)
									w := float32(1.2)
									if i%6 == 0 {
										h = 14
										w = 1.6
									}
									ty := r.Y + (r.H-h)*0.5
									p.Fill(ui.Rect{X: tx - w*0.5, Y: ty, W: w, H: h}, tok.Text.Alpha(alpha), 1)
								}
								p.Fill(ui.Rect{X: cx - 1, Y: r.Y + 4, W: 2, H: r.H - 8}, tok.Warning, 1)
							})
							if math.Abs(sess.zoomLog-sess.lastAppliedZoomLog) > 0.015 {
								prevStep := math.Round(math.Pow(2, sess.lastAppliedZoomLog)*10) / 10
								sess.lastAppliedZoomLog = sess.zoomLog
								sess.zoomFactor = math.Pow(2, sess.zoomLog)
								nextStep := math.Round(sess.zoomFactor*10) / 10
								if prevStep != nextStep {
									mygo.Haptics.Selection()
								}
								a.applySciControl(scicamera.ControlRequest{ZoomFactor: sess.zoomFactor})
							}
						})
					} else {
						// TODO(mygo 1.0): .Bottom(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Bottom(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Key("sci-cam-zoom-wrap").Style(style.Position(style.Absolute), style.Bottom(float32(tok.Spacing12)), style.Left(0), style.Right(0), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(tok.Scrim.Alpha(0.68)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Key("sci-cam-zoom-pill").Style(style.Padding(float32(tok.Spacing4)), style.Radius(float32(tok.PillRadius)), style.Background(tok.Scrim.Alpha(0.68)), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
								activeIdx := 0
								if sess.zoomFactor >= 2.5 {
									activeIdx = 2
								} else if sess.zoomFactor >= 1.5 {
									activeIdx = 1
								}
								stops := []float64{1.0, 2.0, 3.0}
								for idx, z := range stops {
									idx, z := idx, z
									if z > maxZoom {
										continue
									}
									isCur := idx == activeIdx
									lbl := fmt.Sprintf("%.0f×", z)
									a11y := fmt.Sprintf("缩放 %.0f×", z)
									if isCur {
										lbl = fmt.Sprintf("%.1f×", sess.zoomFactor)
										a11y = "展开缩放滚轮"
									}
									sz := float32(tok.Spacing24) + float32(tok.Spacing4)
									if isCur {
										sz = float32(tok.Spacing32) + float32(tok.Spacing4)
									}
									bg := style.Color{}
									fg := tok.Text.Alpha(0.85)
									if isCur {
										bg = tok.Surface.Alpha(0.9)
										fg = tok.Warning
									}
									// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									zb := ui.ButtonBase().Key(fmt.Sprintf("sci-zoom-stop-%d", idx)).
										Size(sz, sz).Style(style.Radius(float32(tok.PillRadius)), style.Background(bg), style.Align(style.Center), style.Justify(style.Center)).Label(a11y).
										OnClick(func() {
											if isCur {
												sess.zoomWheelOpen = true
											} else {
												sess.zoomFactor = z
												sess.zoomLog = math.Log2(z)
												sess.lastAppliedZoomLog = sess.zoomLog
												a.applySciControl(scicamera.ControlRequest{ZoomFactor: z})
											}
											mygo.Haptics.Selection()
										})
									zb.Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(lbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(fg), style.FontFeatures("tnum"), style.SingleLine(true))
									})
								}
							})
						})
					}

					// Transient capture feedback toast (never permanently blocks center composition)
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if sess.toastText != "" && time.Now().Before(sess.toastUntil) {
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Key("sci-cam-toast").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Padding(float32(tok.Spacing12), 0, 0, 0), style.Justify(style.Start), style.Align(style.Center)).IgnoreInput(true).
							Children(func() {
								// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Background(tok.Scrim.Alpha(0.72)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)), style.Radius(float32(tok.PillRadius)), style.Background(tok.Scrim.Alpha(0.72))).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(sess.toastText).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
								})
							})
					}

					// Subtle shutter blink on capture
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if time.Now().Before(sess.flashUntil) {
						// TODO(mygo 1.0): .Background(tok.Text.Alpha(0.24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Key("sci-cam-flash").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.Text.Alpha(0.24))).IgnoreInput(true)
					}
				})

				// Clean Floating Overflow Menu Panel ("•••") matching Screenshot 2
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if sess.settingsOpen {
					// TODO(mygo 1.0): .Background(tok.Scrim.Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.ButtonBase().Key("sci-cam-settings-backdrop").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.Scrim.Alpha(0.35))).Label("关闭相机菜单").
						OnClick(func() {
							sess.settingsOpen = false
						})
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Key("sci-cam-settings-panel").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Padding(float32(tok.Spacing8), safeRight+float32(tok.Spacing12), 0, safeLeft+float32(tok.Spacing12)), style.Align(style.End), style.Justify(style.Start)).PassThrough(true).
						Children(func() {
							// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Width(style.Fill), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Overflow(style.Clip)).Children(func() {
								menuRow := func(icon *ui.SVG, label string, ctrl func()) {
									// TODO(mygo 1.0): .MinHeight(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)), style.Padding(float32(tok.Spacing8), float32(tok.Spacing16)), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
										// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Icon(icon).Size(float32(tok.IconMd), float32(tok.IconMd)).Style(style.TextColor(tok.Text))
										// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(label).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
										ctrl()
									})
								}

								menuRow(lucide.Grid3x3(), "网格线", func() {
									// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
									if components.Switch(c.Key("sci-sw-grid"), &sess.gridEnabled, "网格线", components.SwitchOptions{HideLabel: true}).Changed() {
										mygo.Haptics.Selection()
									}
								})
								// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
								menuRow(lucide.Minus(), "水平仪", func() {
									if components.Switch(c.Key("sci-sw-level"), &sess.levelEnabled, "水平仪", components.SwitchOptions{HideLabel: true}).Changed() {
										lvl := sess.levelEnabled
										a.applySciControl(scicamera.ControlRequest{LevelEnabled: &lvl})
										mygo.Haptics.Selection()
									}
								})
								// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
								ghostOn := sess.ghostEnabled && sess.ghostImagePath != ""
								menuRow(lucide.Layers(), "叠影参照", func() {
									if components.Switch(c.Key("sci-sw-ghost"), &ghostOn, "叠影参照", components.SwitchOptions{HideLabel: true}).Changed() {
										if ghostOn {
											if sess.ghostImagePath == "" && len(g.items) > 0 {
												sess.ghostImagePath = g.items[0].PreviewAbs
											}
											if sess.ghostImagePath == "" {
												sess.ghostEnabled = false
												sess.setToast("先拍 1 张照片后可开启叠影参照")
												mygo.Haptics.Warning()
												return
											}
											sess.ghostEnabled = true
										} else {
											sess.ghostEnabled = false
										}
										mygo.Haptics.Selection()
									}
								})
								// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
								menuRow(lucide.Images(), "同步至系统相册 (AsterLab)", func() {
									if components.Switch(c.Key("sci-sw-photos"), &sess.saveToPhotos, "同步系统相册", components.SwitchOptions{HideLabel: true}).Changed() {
										mygo.Haptics.Selection()
									}
								})
								// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
								menuRow(lucide.Settings(), "防频闪电网频率", func() {
									// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(style.Gap(float32(tok.Spacing4))).Children(func() {
										for _, hz := range []int{50, 60} {
											hz := hz
											bg, fg := tok.Elevated, tok.TextMuted
											if sess.flickerHz == hz {
												bg, fg = tok.AccentSoftBg, tok.Accent
											}
											// TODO(mygo 1.0): .Height(float32(tok.Spacing32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											b := ui.ButtonBase().Key(fmt.Sprintf("sci-set-hz-%d", hz)).Style(style.Height(float32(tok.Spacing32)), style.Padding(0, float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(bg), style.Align(style.Center), style.Justify(style.Center)).Label(fmt.Sprintf("%dHz", hz)).
												OnClick(func() {
													sess.flickerHz = hz
													mygo.Haptics.Selection()
												})
											b.Children(func() {
												// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Textf("%dHz", hz).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(fg), style.SingleLine(true))
											})
										}
									})
								})
							})
						})
				}
			})

			// ============================================================
			// ZONE 3: UNIFIED ROUNDED TOOL STRIP (Matched to viewfinder width)
			// ============================================================
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Key("sci-cam-controls-deck").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), safeRight+float32(tok.Spacing12), 0, safeLeft+float32(tok.Spacing12)), style.Gap(float32(tok.Spacing8)), style.Background(tok.Canvas)).Children(func() {
				if sess.activeParam != "" {
					a.renderSciParamDrawer(tok, sess)
				}

				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Key("sci-cam-param-bar").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle)).Children(func() {
					paramCol := func(id, a11yTitle, title, val string, manual bool) {
						isOpen := sess.activeParam == id
						titleCol := tok.TextMuted
						valCol := tok.Text
						bg := tok.Surface
						if manual {
							valCol = tok.Accent
						}
						if isOpen {
							bg = tok.Elevated
							titleCol = tok.Accent
							valCol = tok.Accent
						}
						// TODO(mygo 1.0): .Height(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						b := ui.ButtonBase().Key("sci-param-"+id).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Height(float32(tok.Spacing48)), style.Radius(float32(tok.ControlRadius)), style.Background(bg), style.Align(style.Center), style.Justify(style.Center)).Label("调节 " + a11yTitle).
							OnClick(func() {
								sess.settingsOpen = false
								if sess.activeParam == id {
									sess.activeParam = ""
								} else {
									sess.activeParam = id
								}
								mygo.Haptics.Selection()
							})
						theme.ApplyTactilePress(b)
						b.Children(func() {
							ui.Column().Style(style.Align(style.Center), style.Gap(2)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(titleCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(title).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(titleCol), style.SingleLine(true))
								// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(valCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(val).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(valCol), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
							})
						})
					}

					manualExp := !sess.isoAuto || !sess.shutterAuto || sess.allLocked

					isoTitle := "ISO"
					isoVal := "自动"
					if !sess.isoAuto && sess.selectedISO > 0 {
						isoVal = fmt.Sprintf("%.0f", sess.selectedISO)
					} else if sess.telemetry.ISO > 0 {
						if sess.allLocked {
							isoVal = fmt.Sprintf("%.0f", sess.telemetry.ISO)
						} else {
							isoTitle = "ISO·A"
							isoVal = fmt.Sprintf("%.0f", sess.telemetry.ISO)
						}
					}

					ssTitle := "SS"
					ssVal := "自动"
					if !sess.shutterAuto && sess.selectedShutterS > 0 {
						ssVal = formatShutterShort(sess.selectedShutterS)
					} else if sess.telemetry.ShutterS > 0 {
						if sess.allLocked {
							ssVal = formatShutterShort(sess.telemetry.ShutterS)
						} else {
							ssTitle = "SS·A"
							ssVal = formatShutterShort(sess.telemetry.ShutterS)
						}
					}

					evVal := "0.0"
					if manualExp {
						evVal = "—"
					} else if math.Abs(sess.evBias) >= 0.05 {
						evVal = fmt.Sprintf("%+.1f", sess.evBias)
					}

					wbTitle := "WB"
					wbVal := "AWB"
					switch sess.wbMode {
					case "lock_current":
						if sess.selectedWBKelvin > 0 {
							wbVal = fmt.Sprintf("%.0fK", sess.selectedWBKelvin)
						} else {
							wbVal = "锁定"
						}
					case "kelvin":
						wbVal = fmt.Sprintf("%.0fK", sess.selectedWBKelvin)
					default:
						if sess.telemetry.WBKelvin > 0 {
							wbTitle = "WB·A"
							wbVal = fmt.Sprintf("%.0fK", sess.telemetry.WBKelvin)
						}
					}

					mfVal := "AF"
					if !sess.focusAuto {
						mfVal = fmt.Sprintf("%.2f", sess.focusLensPos)
					} else if sess.focusLocked {
						if sess.telemetry.FocusLensPos > 0 {
							mfVal = fmt.Sprintf("%.2f", sess.telemetry.FocusLensPos)
						} else {
							mfVal = "锁定"
						}
					}

					paramCol("iso", "ISO", isoTitle, isoVal, !sess.isoAuto || sess.allLocked)
					paramCol("ss", "SS", ssTitle, ssVal, !sess.shutterAuto || sess.allLocked)
					paramCol("ev", "EV", "EV", evVal, !manualExp && math.Abs(sess.evBias) >= 0.05)
					paramCol("wb", "WB", wbTitle, wbVal, sess.wbMode != "auto")
					paramCol("mf", "MF", "MF", mfVal, !sess.focusAuto || sess.focusLocked)
				})
			})

			// ============================================================
			// ZONE 4: SYMMETRIC HIGH-CRAFT SHUTTER DECK ([Thumb] | [Shutter] | [Lock])
			// ============================================================
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Key("sci-cam-dock").Style(style.Width(style.Fill), style.Align(style.Center), style.Padding(float32(tok.Spacing16), safeRight+float32(tok.Spacing24), safeBottom+float32(tok.Spacing16), safeLeft+float32(tok.Spacing24)), style.Background(tok.Canvas)).Children(func() {
				// Left slot: 48x48 rounded thumbnail -> Lab Gallery (Flow A)
				ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Justify(style.Start), style.Align(style.Center)).Children(func() {
					thumbPath := sess.lastPreviewAbs
					if thumbPath == "" && len(g.items) > 0 {
						thumbPath = g.items[0].PreviewAbs
					}
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					galBtn := ui.ButtonBase().Key("sci-cam-gallery").
						Size(float32(tok.Spacing48), float32(tok.Spacing48)).
						Style(style.Radius(float32(tok.ControlRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Overflow(style.Clip), style.Align(style.Center), style.Justify(style.Center)).Label("打开科研图库").
						OnClick(func() {
							mygo.Haptics.Selection()
							a.openLabGallery(&shell.WorkspaceTab{Kind: shell.TabFile, FilePath: sess.tabPath}, sess.applyDoc)
						})
					theme.ApplyTactilePress(galBtn)
					galBtn.Children(func() {
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if img := g.cachedThumb(thumbPath); img != nil {
							ui.Image(img).Style(style.Width(style.Fill), style.Height(style.Fill))
						} else {
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Icon(lucide.Image()).Size(float32(tok.IconLg), float32(tok.IconLg)).Style(style.TextColor(tok.TextMuted))
						}
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if sess.shotCount > 0 {
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Justify(style.End), style.Align(style.End), style.Padding(float32(tok.Spacing4)*0.5)).PassThrough(true).
								Children(func() {
									// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Box().Style(style.Padding(0, float32(tok.Spacing4)), style.Radius(float32(tok.PillRadius)), style.Background(tok.Accent)).Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.AccentText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Textf("%d", sess.shotCount).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.AccentText), style.FontFeatures("tnum"))
									})
								})
						}
					})
				})

				// Center slot: Classic double-ring shutter release (68x68)
				shutterSize := float32(tok.Spacing48) + float32(tok.Spacing16) + float32(tok.Spacing4)
				// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				shutterRing := ui.ButtonBase().Key("sci-cam-shutter").Size(shutterSize, shutterSize).
					Style(style.Radius(float32(tok.PillRadius)), style.Background(tok.Canvas), style.BorderWidth(2), style.BorderColor(tok.Text), style.Padding(float32(tok.Spacing4)), style.Align(style.Center), style.Justify(style.Center)).Label("拍摄").Disabled(sess.busy).
					OnClick(func() {
						a.triggerSciCapture()
					})
				theme.ApplyTactilePress(shutterRing)
				shutterRing.Children(func() {
					innerBg := tok.Text
					if sess.busy {
						innerBg = tok.TextMuted
					}
					// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(innerBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(float32(tok.PillRadius)), style.Background(innerBg))
				})

				// Right slot: Symmetric 48x48 physical AE / AWB / AF LOCK square
				ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Justify(style.End), style.Align(style.Center)).Children(func() {
					lockBg, lockBorder, lockFg := tok.Surface, tok.BorderSubtle, tok.TextMuted
					if sess.allLocked {
						lockBg, lockBorder, lockFg = tok.AccentSoftBg, tok.Accent, tok.Accent
					}
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(lockBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(lockBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					lockBtn := ui.ButtonBase().Key("sci-cam-lock").
						Size(float32(tok.Spacing48), float32(tok.Spacing48)).
						Style(style.Radius(float32(tok.ControlRadius)), style.Background(lockBg), style.BorderWidth(1), style.BorderColor(lockBorder), style.Align(style.Center), style.Justify(style.Center)).Label("锁定曝光与白平衡").
						OnClick(func() { a.toggleSciBatchLock() })
					theme.ApplyTactilePress(lockBtn)
					lockBtn.Children(func() {
						ui.Column().Style(style.Align(style.Center), style.Gap(2)).Children(func() {
							// TODO(mygo 1.0): .TextColor(lockFg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Icon(lucide.Lock()).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(lockFg))
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(lockFg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("LOCK").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(lockFg), style.SingleLine(true))
						})
					})
				})
			})
		})
	})
}

func (a *app) renderSciParamDrawer(tok theme.Tokens, sess *sciCameraSession) {
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("sci-cam-param-drawer").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(float32(tok.Spacing8))).Children(func() {
		chipBtn := func(key, lbl string, sel bool, onTap func()) {
			bg, fg := tok.Elevated, tok.Text
			if sel {
				bg, fg = tok.Accent, tok.AccentText
			}
			// TODO(mygo 1.0): .Height(float32(tok.Spacing32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			b := ui.ButtonBase().Key("sci-sub-"+key).Style(style.Height(float32(tok.Spacing32)), style.Padding(0, float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(bg), style.Align(style.Center), style.Justify(style.Center)).Label(lbl).OnClick(onTap)
			theme.ApplyTactilePress(b)
			b.Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(lbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(fg), style.FontFeatures("tnum"), style.SingleLine(true))
			})
		}

		fitChipBtn := func(key, lbl string, sel bool, onTap func()) {
			bg, fg := tok.Elevated, tok.Text
			if sel {
				bg, fg = tok.Accent, tok.AccentText
			}
			// TODO(mygo 1.0): .Height(float32(tok.Spacing32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			b := ui.ButtonBase().Key("sci-sub-"+key).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Height(float32(tok.Spacing32)), style.Padding(0, float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(bg), style.Align(style.Center), style.Justify(style.Center)).Label(lbl).OnClick(onTap)
			theme.ApplyTactilePress(b)
			b.Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(lbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(fg), style.FontFeatures("tnum"), style.SingleLine(true))
			})
		}

		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch sess.activeParam {
		case "iso":
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				fitChipBtn("iso-auto", "自动", sess.isoAuto, func() {
					sess.isoAuto = true
					sess.selectedISO = 0
					a.syncManualExposureControl(sess)
					mygo.Haptics.Selection()
				})
				for _, v := range scicamera.DefaultISOPresets() {
					v := v
					sel := !sess.isoAuto && math.Abs(sess.selectedISO-v) < 1
					fitChipBtn(fmt.Sprintf("iso-%.0f", v), fmt.Sprintf("%.0f", v), sel, func() {
						sess.isoAuto = false
						sess.selectedISO = v
						a.syncManualExposureControl(sess)
						mygo.Haptics.Selection()
					})
				}
			})

		case "ss":
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				fitChipBtn("ss-auto", "自动", sess.shutterAuto, func() {
					sess.shutterAuto = true
					sess.selectedShutterS = 0
					a.syncManualExposureControl(sess)
					mygo.Haptics.Selection()
				})
				for _, sp := range scicamera.AntiFlickerShutterPresets(sess.flickerHz) {
					if sp.AutoMode {
						continue
					}
					sp := sp
					sel := !sess.shutterAuto && math.Abs(sess.selectedShutterS-sp.Seconds) < 0.0002
					lbl := strings.TrimSuffix(sp.Label, "s")
					fitChipBtn("ss-"+sp.Label, lbl, sel, func() {
						sess.shutterAuto = false
						sess.selectedShutterS = sp.Seconds
						a.syncManualExposureControl(sess)
						mygo.Haptics.Selection()
					})
				}
			})

		case "ev":
			if !sess.isoAuto || !sess.shutterAuto || sess.allLocked {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("手动曝光下 EV 不生效，请调 ISO / SS").
						Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
					// TODO(mygo 1.0): .Height(float32(tok.Spacing32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					resetBtn := ui.ButtonBase().Key("sci-ev-to-auto").Style(style.Height(float32(tok.Spacing32)), style.Padding(0, float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Accent), style.Align(style.Center), style.Justify(style.Center)).Label("切回自动曝光").
						OnClick(func() {
							sess.isoAuto = true
							sess.shutterAuto = true
							sess.selectedISO = 0
							sess.selectedShutterS = 0
							sess.allLocked = false
							lock := false
							a.applySciControl(scicamera.ControlRequest{ExposureLocked: &lock})
							mygo.Haptics.Selection()
						})
					theme.ApplyTactilePress(resetBtn)
					resetBtn.Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.AccentText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("切回自动曝光").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.AccentText), style.SingleLine(true))
					})
				})
				break
			}
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				chipBtn("ev-reset", "0.0", math.Abs(sess.evBias) < 0.05, func() {
					sess.evBias = 0
					ev := 0.0
					a.applySciControl(scicamera.ControlRequest{EVBias: &ev})
					mygo.Haptics.Selection()
				})
				ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					s := components.Slider(&sess.evBias, -2.0, 2.0, components.SliderOptions{Step: 0.1})
					s.Label("曝光补偿 EV").FillWidth()
					if s.Changed() {
						ev := sess.evBias
						a.applySciControl(scicamera.ControlRequest{EVBias: &ev})
					}
				})
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("%+.1f", sess.evBias).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true))
			})

		case "wb":
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				for _, wp := range scicamera.DefaultWBPresets() {
					wp := wp
					lbl := wp.Label
					if lbl == "定白锁定" {
						lbl = "锁定"
					}
					sel := sess.wbMode == wp.Mode && (wp.Mode != "kelvin" || math.Abs(sess.selectedWBKelvin-wp.Kelvin) < 50)
					fitChipBtn("wb-"+wp.Label, lbl, sel, func() {
						sess.wbMode = wp.Mode
						if wp.Kelvin > 0 {
							sess.selectedWBKelvin = wp.Kelvin
						}
						a.applySciControl(scicamera.ControlRequest{WBMode: wp.Mode, WBKelvin: wp.Kelvin, WBTint: wp.Tint})
						mygo.Haptics.Selection()
					})
				}
			})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("2800K").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
				ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					s := components.Slider(&sess.selectedWBKelvin, 2800, 7500, components.SliderOptions{Step: 100})
					s.Label("色温滑块").FillWidth()
					if s.Changed() {
						sess.wbMode = "kelvin"
						a.applySciControl(scicamera.ControlRequest{WBMode: "kelvin", WBKelvin: sess.selectedWBKelvin})
					}
				})
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("%.0fK", sess.selectedWBKelvin).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true))
			})

		case "mf":
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				chipBtn("mf-auto", "AF", sess.focusAuto && !sess.focusLocked, func() {
					sess.focusAuto = true
					sess.focusLocked = false
					a.applySciControl(scicamera.ControlRequest{FocusMode: "auto"})
					mygo.Haptics.Selection()
				})
				chipBtn("mf-lock", "锁定", sess.focusLocked && sess.focusAuto, func() {
					sess.focusAuto = true
					sess.focusLocked = true
					a.applySciControl(scicamera.ControlRequest{FocusMode: "lock_current"})
					mygo.Haptics.Selection()
				})
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("近").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
				ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					s := components.Slider(&sess.focusLensPos, 0.0, 1.0, components.SliderOptions{Step: 0.02})
					s.Label("手动对焦 MF").FillWidth()
					if s.Changed() {
						sess.focusAuto = false
						sess.focusLocked = true
						a.applySciControl(scicamera.ControlRequest{FocusMode: "lens_pos", FocusLensPos: sess.focusLensPos})
					}
				})
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("∞").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
			})
		}
	})
}

func (a *app) pickFromAlbumInLabGallery() {
	if a.vault == nil {
		return
	}
	paths, err := PickLabPhotos(context.Background(), 1)
	if err != nil || len(paths) == 0 {
		return
	}
	rel, iErr := a.vault.ImportAssetFile(paths[0])
	if iErr != nil {
		addPageToast("导入照片失败："+iErr.Error(), components.ToastWarning)
		return
	}
	_, _ = a.generateAssetPreviewSidecar(rel)
	if a.labGallery != nil {
		a.labGallery.open = false
	}
	a.closeSciCamera()
	a.routeArchivedPhotoIntoDoc(rel, "", "")
}

func labPhotoDateYMD(it scicamera.GalleryItem) string {
	raw := strings.TrimSpace(it.Meta.Experiment.CapturedAt)
	if len(raw) >= 10 && raw[4] == '-' && raw[7] == '-' {
		if _, err := time.Parse("2006-01-02", raw[:10]); err == nil {
			return raw[:10]
		}
	}
	if len(it.LabPhotoID) >= 8 {
		prefix := it.LabPhotoID[:8]
		if t, err := time.Parse("20060102", prefix); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return "未归档日期"
}

func labPhotoFormatBadge(it scicamera.GalleryItem) string {
	if it.HasRaw && it.PreviewAbs != "" {
		return "RAW+JPG"
	}
	if it.HasRaw {
		return "DNG"
	}
	return "JPG"
}

func labPhotoRoleBadge(it scicamera.GalleryItem) string {
	role := strings.TrimSpace(it.Meta.Experiment.FrameRole)
	if role == "" || role == scicamera.RoleSample {
		return ""
	}
	return scicamera.RoleLabel(role)
}

func labFilterLabel(filterRole string) string {
	switch filterRole {
	case "":
		return "全部"
	case "dng":
		return "DNG 原片"
	default:
		return scicamera.RoleLabel(filterRole)
	}
}

func labItemDisplayFilename(it scicamera.GalleryItem) string {
	if it.RawAbs != "" {
		return filepath.Base(it.RawAbs)
	}
	if it.PreviewAbs != "" {
		return filepath.Base(it.PreviewAbs)
	}
	return it.LabPhotoID
}

func (a *app) renderLabGalleryOverlay() {
	c := ui.Current()
	g := a.labGallery
	if g == nil || !g.open {
		return
	}
	if g.dirty {
		a.refreshLabGallery()
	}

	now := time.Now()
	morphActive := g.resetExpiredMorphs(now)
	if g.toasts != nil {
		g.toasts.Prune(now)
	}
	if morphActive || (g.toasts != nil && g.toasts.Len() > 0) {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(150 * time.Millisecond)
	}

	// Lock darkroom tokens & dark theme so Camera -> Lab Gallery never flashes white in Light mode.
	tok := theme.DarkTokens()
	// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
	safeTop, safeRight, safeBottom, safeLeft := c.SafeArea()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	vw, _ := c.Size()
	cols := 4
	maxHeaderRunes := 44
	maxFileRunes := 36
	maxCaptionFileRunes := 44
	if vw > 0 && vw < 680 {
		cols = 3
		maxHeaderRunes = 28
		maxFileRunes = 18
		maxCaptionFileRunes = 28
	}

	rawCount := 0
	presentRoles := map[string]bool{}
	filtered := make([]scicamera.GalleryItem, 0, len(g.items))
	var lightboxItem *scicamera.GalleryItem
	for i := range g.items {
		it := &g.items[i]
		if it.HasRaw {
			rawCount++
		}
		if r := strings.TrimSpace(it.Meta.Experiment.FrameRole); r != "" {
			presentRoles[r] = true
		}
		if g.selectedID == it.LabPhotoID {
			lightboxItem = it
		}
		switch g.filterRole {
		case "":
			filtered = append(filtered, *it)
		case "dng":
			if it.HasRaw {
				filtered = append(filtered, *it)
			}
		default:
			if it.Meta.Experiment.FrameRole == g.filterRole {
				filtered = append(filtered, *it)
			}
		}
	}
	if lightboxItem == nil && len(g.items) > 0 {
		lightboxItem = &g.items[0]
	}

	// Build timeline-grouped museum contact-sheet batches.
	type labBatchSection struct {
		ID       string
		BatchID  string
		Title    string
		Subtitle string
		Items    []kit.ContactSheetItem
		RawFiles []string
	}
	var batches []labBatchSection
	batchIndex := map[string]int{}
	for _, it := range filtered {
		dateYMD := labPhotoDateYMD(it)
		batchID := strings.TrimSpace(it.Meta.Experiment.BatchID)
		if batchID == "" {
			batchID = "未分组"
		}
		bKey := dateYMD + "|" + batchID
		idx, exists := batchIndex[bKey]
		if !exists {
			idx = len(batches)
			batchIndex[bKey] = idx
			expID := strings.TrimSpace(it.Meta.Experiment.ExperimentID)
			repFile := labItemDisplayFilename(it)
			sub := ""
			switch {
			case expID != "" && repFile != "":
				sub = "实验 " + kit.MiddleTruncate(expID, 16) + " · " + kit.MiddleTruncate(repFile, maxFileRunes)
			case expID != "":
				sub = "实验 " + kit.MiddleTruncate(expID, maxHeaderRunes)
			case repFile != "":
				sub = kit.MiddleTruncate(repFile, maxFileRunes)
			}
			batches = append(batches, labBatchSection{
				ID:       bKey,
				BatchID:  batchID,
				Title:    kit.MiddleTruncate(dateYMD+" · "+batchID, maxHeaderRunes),
				Subtitle: sub,
			})
		}
		if it.RawAbs != "" {
			batches[idx].RawFiles = append(batches[idx].RawFiles, it.RawAbs)
		} else if it.PreviewAbs != "" {
			batches[idx].RawFiles = append(batches[idx].RawFiles, it.PreviewAbs)
		}
		batches[idx].Items = append(batches[idx].Items, kit.ContactSheetItem{
			ID:           it.LabPhotoID,
			Title:        it.LabPhotoID,
			FormatBadge:  labPhotoFormatBadge(it),
			RoleBadge:    labPhotoRoleBadge(it),
			CapturedAt:   it.Meta.Experiment.CapturedAt,
			Image:        g.cachedThumb(it.PreviewAbs),
			HeroMatchKey: it.LabPhotoID,
		})
	}

	closeGallery := func(closeCam bool) {
		g.lightboxOpen = false
		g.open = false
		if closeCam {
			a.closeSciCamera()
		}
	}

	ui.Overlay(func() {
		// TODO(mygo 1.0): .Background(tok.DarkroomCanvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		root := ui.Themed(theme.DarkTheme()).Key("lab-gallery-overlay").
			Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.DarkroomCanvas)).Modal()
		root.Children(func() {
			// TODO(mygo 1.0): .Background(tok.DarkroomCanvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
			stage := ui.Column().Key("lab-gallery-stage").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.DarkroomCanvas)).
				Transition(theme.DarkroomLightboxTransition())
			stage.Children(func() {
				// Darkroom Header Bar
				// TODO(mygo 1.0): .Padding(safeTop + float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.DarkroomSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Key("gal-header").Style(style.Width(style.Fill), style.Padding(safeTop+float32(tok.Spacing8), safeRight+float32(tok.Spacing16), float32(tok.Spacing8), safeLeft+float32(tok.Spacing16)), style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.Background(tok.DarkroomSurface)).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if g.fromCamera {
						// TODO(mygo 1.0): .Height(float32(tok.ButtonHeight)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.DarkroomElevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.DarkroomBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						backBtn := ui.ButtonBase().Key("gal-back-cam").
							Style(style.Height(float32(tok.ButtonHeight)), style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.DarkroomElevated), style.BorderWidth(1), style.BorderColor(tok.DarkroomBorder), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).
							Label("返回拍摄").
							OnClick(func() {
								mygo.Haptics.Selection()
								closeGallery(false)
							})
						theme.ApplyTactilePress(backBtn)
						backBtn.Children(func() {
							// TODO(mygo 1.0): .TextColor(tok.DarkroomText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Icon(lucide.ChevronLeft()).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(tok.DarkroomText))
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.DarkroomText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("返回拍摄").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.DarkroomText), style.SingleLine(true))
						})
					} else {
						kit.IconBox(tok, lucide.Images(), tok.DarkroomText)
					}
					ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.DarkroomText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("科研图库").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.DarkroomText), style.SingleLine(true), style.Ellipsis("…"))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.DarkroomMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Textf("%d 组原片 · DNG %d", len(g.items), rawCount).
							Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.DarkroomMuted), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…")).ContentTransition(theme.NumericRoll(false))
					})
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if !g.fromCamera {
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.DarkroomElevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.DarkroomBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						pickBtn := ui.ButtonBase().Key("gal-import-album").
							Size(float32(tok.ButtonHeight), float32(tok.ButtonHeight)).
							Style(style.Radius(float32(tok.ControlRadius)), style.Background(tok.DarkroomElevated), style.BorderWidth(1), style.BorderColor(tok.DarkroomBorder), style.Align(style.Center), style.Justify(style.Center)).Label("从相册导入").
							OnClick(func() { a.pickFromAlbumInLabGallery() })
						theme.ApplyTactilePress(pickBtn)
						pickBtn.Children(func() {
							// TODO(mygo 1.0): .TextColor(tok.DarkroomText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Icon(lucide.ImagePlus()).Size(float32(tok.IconMd), float32(tok.IconMd)).Style(style.TextColor(tok.DarkroomText))
						})
					}
					if len(g.items) > 0 {
						if kit.MorphActionButton(tok, &g.exportAllMorph, kit.MorphActionOptions{
							Key:       "gal-export-all",
							IdleLabel: "全部导出",
							BusyLabel: "导出中…",
							DoneLabel: "已导出",
							IdleIcon:  lucide.Download(),
						}) {
							var allRaw []string
							for _, it := range g.items {
								if it.RawAbs != "" {
									allRaw = append(allRaw, it.RawAbs)
								} else if it.PreviewAbs != "" {
									allRaw = append(allRaw, it.PreviewAbs)
								}
							}
							a.exportLabFilesWithFeedback(allRaw, "AsterLab 科研原片批导出", &g.exportAllMorph)
						}
					}
					closeLabel := "关闭"
					if g.fromCamera {
						closeLabel = "完成"
					}
					// TODO(mygo 1.0): .Height(float32(tok.ButtonHeight)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					clsBtn := ui.ButtonBase().Key("gal-close").
						Style(style.Height(float32(tok.ButtonHeight)), style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(style.Transparent), style.Align(style.Center), style.Justify(style.Center)).Label(closeLabel).
						OnClick(func() {
							mygo.Haptics.Selection()
							closeGallery(g.fromCamera)
						})
					theme.ApplyTactilePress(clsBtn)
					clsBtn.Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.DarkroomText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(closeLabel).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.DarkroomText), style.SingleLine(true))
					})
				})
				// TODO(mygo 1.0): .Background(tok.DarkroomBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.DarkroomBorder))

				// Lightweight Darkroom Top Filter Pills (全部 / DNG 原片 / 样本 / 灰卡 + present roles)
				type galFilterPill struct{ id, lbl string }
				filters := []galFilterPill{
					{"", "全部"},
					{"dng", "DNG 原片"},
					{scicamera.RoleSample, "样本"},
					{scicamera.RoleWBRef, "灰卡"},
				}
				for _, rf := range []galFilterPill{
					{scicamera.RoleFlat, "平场"},
					{scicamera.RoleScaleRef, "标尺"},
				} {
					if presentRoles[rf.id] || g.filterRole == rf.id {
						filters = append(filters, rf)
					}
				}
				// TODO(mygo 1.0): .Background(tok.DarkroomCanvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				filterStrip := ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill), style.Background(tok.DarkroomCanvas)).Key("gal-filter-scroll").Scrollbars(false).
					ScrollSnap(style.SnapProximity)

				theme.ApplyEdgeFadeX(filterStrip, tok, false, true)
				filterStrip.Children(func() {
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Padding(float32(tok.Spacing8), safeRight+float32(tok.Spacing16), float32(tok.Spacing8), safeLeft+float32(tok.Spacing16)), style.Gap(float32(tok.Spacing8))).Children(func() {
						for _, f := range filters {
							f := f
							bg, fg := tok.DarkroomSurface, tok.DarkroomMuted
							borderCol := tok.DarkroomBorder
							if g.filterRole == f.id {
								bg, fg = tok.DarkroomText, tok.DarkroomCanvas
								borderCol = tok.DarkroomText
							}
							// TODO(mygo 1.0): .Height(float32(tok.ButtonHeight)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Border(borderCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							b := ui.ButtonBase().Key("gal-flt-"+f.id).Style(style.Height(float32(tok.ButtonHeight)), style.Padding(0, float32(tok.Spacing12)), style.Radius(float32(tok.PillRadius)), style.Background(bg), style.BorderWidth(1), style.BorderColor(borderCol), style.Align(style.Center), style.Justify(style.Center), style.SnapAlign(style.Start)).Label("筛选 " + f.lbl).
								OnClick(func() {
									g.filterRole = f.id
									mygo.Haptics.Selection()
								})
							b.Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(f.lbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(fg), style.SingleLine(true))
							})
						}
					})
				})

				// Museum Contact-Sheet Grid inside continuous DarkroomCanvas
				// TODO(mygo 1.0): .Background(tok.DarkroomCanvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.ScrollView().Key("gal-body-scroll").Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.Background(tok.DarkroomCanvas)).Children(func() {
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.DarkroomCanvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), safeRight+float32(tok.Spacing16), safeBottom+float32(tok.Spacing24), safeLeft+float32(tok.Spacing16)), style.Background(tok.DarkroomCanvas)).Children(func() {
						if len(batches) == 0 {
							emptyProps := kit.EmptyStateProps{
								Icon:  lucide.Images(),
								Title: "暂无带编号的科研原片",
								Hint:  "拍摄后自动保存 Bayer DNG 与光学元数据。",
							}
							if g.filterRole != "" {
								emptyProps = kit.EmptyStateProps{
									Icon:        lucide.SlidersHorizontal(),
									Title:       fmt.Sprintf("暂无「%s」原片", labFilterLabel(g.filterRole)),
									Hint:        "当前筛选条件下无匹配原片，可切换回全部批次。",
									ActionLabel: "返回全部",
									OnAction: func() {
										g.filterRole = ""
										mygo.Haptics.Selection()
									},
								}
							} else if g.fromCamera {
								emptyProps.ActionLabel = "返回拍摄"
								emptyProps.OnAction = func() {
									mygo.Haptics.Selection()
									closeGallery(false)
								}
							}
							kit.EmptyStateCard(tok, emptyProps)
							return
						}

						var activeHero any
						if g.lightboxOpen && lightboxItem != nil {
							activeHero = lightboxItem.LabPhotoID
						}
						tileGap := float32(tok.Spacing4) * 0.5
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Key("gal-batches-col").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing16))).Children(func() {
							for _, batch := range batches {
								batch := batch
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Column().Key("cs-batch-"+batch.ID).Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
									// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
										// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
											// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
												// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .TextColor(tok.DarkroomText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Text(batch.Title).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.FontFeatures("tnum"), style.TextColor(tok.DarkroomText), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
												// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .TextColor(tok.DarkroomMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Textf("%d 张", len(batch.Items)).
													Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.DarkroomMuted), style.SingleLine(true), style.NoShrink(true)).ContentTransition(theme.NumericRoll(false))
											})
											if batch.Subtitle != "" {
												// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .TextColor(tok.DarkroomMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Text(batch.Subtitle).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.DarkroomMuted), style.SingleLine(true), style.Ellipsis("…"))
											}
										})
										batchMorph := g.batchMorphState(batch.ID)
										if kit.MorphActionButton(tok, batchMorph, kit.MorphActionOptions{
											Key:       "cs-act-" + batch.ID,
											IdleLabel: "导出本批",
											BusyLabel: "打包中…",
											DoneLabel: "已导出",
											IdleIcon:  lucide.Download(),
										}) {
											a.exportLabFilesWithFeedback(batch.RawFiles, batch.BatchID, batchMorph)
										}
									})
									// TODO(mygo 1.0): .Background(tok.DarkroomBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.DarkroomBorder))

									// TODO(mygo 1.0): .Gap(tileGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Box().Key("cs-grid-"+batch.ID).Style(style.Width(style.Fill), style.Columns(style.Repeat(cols, style.Fr(1))), style.Gap(tileGap)).Children(func() {
										for _, item := range batch.Items {
											item := item
											// TODO(mygo 1.0): .Background(tok.DarkroomElevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											tile := ui.ButtonBase().Key("cs-tile-"+item.ID).
												Style(style.Width(style.Fill), style.AspectRatio(1), style.Overflow(style.Clip), style.Background(tok.DarkroomElevated)).
												Label(item.Title)
											if item.HeroMatchKey != nil && item.HeroMatchKey != activeHero {
												tile.Transition(theme.HeroFlyTransition(item.HeroMatchKey))
											} else if item.HeroMatchKey == nil {
												tile.Transition(theme.ContactSheetCardTransition())
											}
											// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
											if tile.Pressed() {
												// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
												tile.Style(ui.LiveOpacity(0.86))
											}
											tile.Children(func() {
												if item.Image != nil {
													ui.Image(item.Image).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
												} else {
													ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
														// TODO(mygo 1.0): .TextColor(tok.DarkroomMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
														ui.Icon(lucide.Image()).Size(float32(tok.IconMd), float32(tok.IconMd)).Style(style.TextColor(tok.DarkroomMuted))
													})
												}
												if item.FormatBadge != "" || item.RoleBadge != "" {
													badgeText := item.FormatBadge
													if item.RoleBadge != "" && item.FormatBadge != "" {
														badgeText = item.RoleBadge + " · " + item.FormatBadge
													} else if item.RoleBadge != "" {
														badgeText = item.RoleBadge
													}
													// TODO(mygo 1.0): .Bottom(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Bottom(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													// TODO(mygo 1.0): .Right(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Right(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													// TODO(mygo 1.0): .Radius(tok.InnerControlRadius(tok.Spacing4 / 2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													// TODO(mygo 1.0): .Background(tok.DarkroomBadgeBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													ui.Row().Style(style.Position(style.Absolute), style.Bottom(float32(tok.Spacing4)), style.Right(float32(tok.Spacing4)), style.Padding(0, float32(tok.Spacing4)), style.Radius(tok.InnerControlRadius(tok.Spacing4/2)), style.Background(tok.DarkroomBadgeBg)).
														IgnoreInput(true).Children(func() {
														// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
														// TODO(mygo 1.0): .TextColor(tok.DarkroomText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
														ui.Text(badgeText).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.DarkroomText), style.SingleLine(true))
													})
												}
											})
											// TODO(mygo 1.0): this handler changes g.selectedID, g.lightboxState, g.lightboxOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
											tile.OnClick(func() {
												g.selectedID = item.ID
												g.lightboxState = kit.DarkroomLightboxState{Zoom: 1.0}
												g.lightboxOpen = true
												mygo.Haptics.Selection()
											})
										}
									})
								})
							}
						})
					})
				})
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if g.toasts != nil && g.toasts.Len() > 0 && !g.lightboxOpen {
				// TODO(mygo 1.0): .Left(safeLeft) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Right(safeRight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Right(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Bottom(safeBottom) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Bottom(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Key("lab-gallery-toast-slot").
					Style(style.Position(style.Absolute), style.Top(0), style.Left(safeLeft), style.Right(safeRight), style.Bottom(safeBottom)).
					PassThrough(true).Children(func() {
					g.toasts.Render(tok)
				})
			}
		})
	})

	// Tap-to-open DarkroomLightbox directly over Lab Gallery
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if g.lightboxOpen && lightboxItem != nil {
		it := *lightboxItem
		batchID := strings.TrimSpace(it.Meta.Experiment.BatchID)
		captionFile := labItemDisplayFilename(it)
		caption := kit.MiddleTruncate(captionFile, maxCaptionFileRunes) + " · " + scicamera.RoleLabel(it.Meta.Experiment.FrameRole)
		if batchID != "" && len([]rune(it.LabPhotoID)) <= 16 {
			caption += " · " + kit.MiddleTruncate(batchID, 16)
		}
		metaSummary := fmt.Sprintf("ISO %.0f · %s · %.0fK · F%.2f · %.1f°/%.1f°",
			it.Meta.Exposure.ISO,
			formatShutterShort(it.Meta.Exposure.ShutterS),
			it.Meta.Exposure.WBKelvinEst,
			it.Meta.Geometry.FocusLensPosition,
			it.Meta.Geometry.IMUPitchDeg,
			it.Meta.Geometry.IMURollDeg,
		)
		exportLabel := "导出原片"
		if it.HasRaw {
			exportLabel = "导出原片 (.DNG)"
		}
		actions := make([]kit.DarkroomLightboxAction, 0, 3)
		if it.PreviewRel != "" {
			actions = append(actions, kit.DarkroomLightboxAction{
				ID:      "insert",
				Label:   "插入当前实验",
				Icon:    lucide.FilePlus(),
				Primary: true,
				OnClick: func() {
					closeGallery(true)
					a.routeArchivedPhotoIntoDoc(it.PreviewRel, it.RawAbs, it.LabPhotoID)
				},
			})
		}
		actions = append(actions,
			kit.DarkroomLightboxAction{
				ID:    "export",
				Label: exportLabel,
				Icon:  lucide.Download(),
				OnClick: func() {
					var files []string
					if it.RawAbs != "" {
						files = append(files, it.RawAbs)
					}
					metaDir := filepath.Dir(it.PreviewAbs)
					if it.PreviewAbs == "" {
						metaDir = filepath.Dir(it.RawAbs)
					}
					metaAbs := filepath.Join(metaDir, it.LabPhotoID+".asterphoto.json")
					if _, err := os.Stat(metaAbs); err == nil {
						files = append(files, metaAbs)
					}
					if len(files) == 0 && it.PreviewAbs != "" {
						files = append(files, it.PreviewAbs)
					}
					a.exportLabFilesWithFeedback(files, it.LabPhotoID, nil)
				},
			},
			kit.DarkroomLightboxAction{
				ID:    "ghost",
				Label: "设为叠影参考",
				Icon:  lucide.Layers(),
				OnClick: func() {
					sess := a.ensureSciCamera()
					closeGallery(false)
					if a.shell != nil {
						if tab := a.shell.ActiveTab(); tab != nil && !sess.open {
							a.openSciCamera(*tab, nil, g.applyDoc)
						}
					}
					sess.ghostEnabled = true
					sess.ghostImagePath = it.PreviewAbs
					sess.refPitchDeg = it.Meta.Geometry.IMUPitchDeg
					sess.refRollDeg = it.Meta.Geometry.IMURollDeg
					sess.hasRefPose = true
					sess.isoAuto = false
					sess.selectedISO = it.Meta.Exposure.ISO
					sess.shutterAuto = false
					sess.selectedShutterS = it.Meta.Exposure.ShutterS
					sess.wbMode = "kelvin"
					sess.selectedWBKelvin = it.Meta.Exposure.WBKelvinEst
					sess.focusAuto = false
					sess.focusLocked = true
					sess.focusLensPos = it.Meta.Geometry.FocusLensPosition
					sess.allLocked = true
					lock := true
					a.applySciControl(scicamera.ControlRequest{
						ExposureLocked: &lock,
						ISO:            it.Meta.Exposure.ISO,
						ShutterS:       it.Meta.Exposure.ShutterS,
						WBMode:         "kelvin",
						WBKelvin:       it.Meta.Exposure.WBKelvinEst,
						FocusMode:      "lens_pos",
						FocusLensPos:   it.Meta.Geometry.FocusLensPosition,
					})
					sess.setToast("已设为叠影参考并锁定 AE / AWB / AF")
					mygo.Haptics.Success()
				},
			},
		)

		kit.DarkroomLightbox(tok, &g.lightboxOpen, &g.lightboxState, kit.DarkroomLightboxProps{
			Key:          "lab-gallery-lightbox",
			Title:        it.LabPhotoID,
			FormatBadge:  labPhotoFormatBadge(it),
			MetaSummary:  metaSummary,
			Caption:      caption,
			HeroMatchKey: it.LabPhotoID,
			Image:        g.cachedThumb(it.PreviewAbs),
			Actions:      actions,
			OnClose: func() {
				g.lightboxOpen = false
			},
		})

		// Role annotation floating pill strip synced with DarkroomLightbox chrome visibility
		if g.lightboxOpen && !g.lightboxState.ChromeHidden {
			ui.Overlay(func() {
				// TODO(mygo 1.0): .Top(safeTop + float32(tok.Spacing48) + float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Left(safeLeft + float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Right(safeRight + float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Right(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				roleWrap := ui.Box().Key("lab-gallery-role-strip").
					Style(style.Position(style.Absolute), style.Top(safeTop+float32(tok.Spacing48)+float32(tok.Spacing16)), style.Left(safeLeft+float32(tok.Spacing16)), style.Right(safeRight+float32(tok.Spacing16)), style.Background(style.Transparent), style.Align(style.Center), style.Justify(style.Center)).PassThrough(true)

				roleWrap.Children(func() {
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.DarkroomSurface.Alpha(0.92)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.DarkroomBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().
						Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Background(tok.DarkroomSurface.Alpha(0.92)), style.BorderWidth(1), style.BorderColor(tok.DarkroomBorder), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.DarkroomMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("用途标注").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.DarkroomMuted), style.SingleLine(true))
						for _, rp := range []struct{ id, lbl string }{
							{scicamera.RoleSample, "样本"},
							{scicamera.RoleWBRef, "灰卡"},
							{scicamera.RoleFlat, "平场"},
							{scicamera.RoleScaleRef, "标尺"},
						} {
							rp := rp
							bg, fg := tok.DarkroomElevated, tok.DarkroomMuted
							if it.Meta.Experiment.FrameRole == rp.id {
								bg, fg = tok.DarkroomText, tok.DarkroomCanvas
							}
							// TODO(mygo 1.0): .Height(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							tb := ui.ButtonBase().Key("gal-tag-"+rp.id).Style(style.Height(float32(tok.Spacing24)), style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Background(bg), style.Align(style.Center), style.Justify(style.Center)).Label("标注 " + rp.lbl).
								OnClick(func() {
									prevRole := it.Meta.Experiment.FrameRole
									it.Meta.Experiment.FrameRole = rp.id
									metaDir := filepath.Dir(it.PreviewAbs)
									if it.PreviewAbs == "" {
										metaDir = filepath.Dir(it.RawAbs)
									}
									metaPath := filepath.Join(metaDir, it.LabPhotoID+".asterphoto.json")
									if err := scicamera.WriteSidecarJSON(metaPath, it.Meta); err == nil {
										g.dirty = true
										a.refreshLabGallery()
										if prevRole != rp.id {
											capturedItem := it
											capturedMetaPath := metaPath
											g.ensureToasts().Push(kit.Toast{
												Tone:      kit.ToastInfo,
												Message:   fmt.Sprintf("已标注为「%s」", rp.lbl),
												UndoLabel: "撤销",
												Duration:  5 * time.Second,
												OnUndo: func() {
													capturedItem.Meta.Experiment.FrameRole = prevRole
													if uErr := scicamera.WriteSidecarJSON(capturedMetaPath, capturedItem.Meta); uErr == nil {
														g.dirty = true
														a.refreshLabGallery()
													}
												},
											})
										}
									}
									mygo.Haptics.Selection()
								})
							tb.Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(rp.lbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(fg), style.SingleLine(true))
							})
						}
					})
				})
			})
		}
	}

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if g.toasts != nil && g.toasts.Len() > 0 && g.lightboxOpen {
		toastBottom := safeBottom + float32(tok.Spacing48)*3 + float32(tok.Spacing24)
		ui.Overlay(func() {
			ui.Themed(theme.DarkTheme()).Key("lab-gallery-toast-overlay").
				Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Transparent)).PassThrough(true).Children(func() {
				// TODO(mygo 1.0): .Left(safeLeft) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Right(safeRight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Right(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Bottom(toastBottom) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Bottom(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Key("lab-gallery-toast-lightbox-slot").
					Style(style.Position(style.Absolute), style.Top(0), style.Left(safeLeft), style.Right(safeRight), style.Bottom(toastBottom)).
					PassThrough(true).Children(func() {
					g.toasts.Render(tok)
				})
			})
		})
	}
}

func (a *app) isExternalModalOrGalleryOpen() bool {
	return (a.sciCam != nil && a.sciCam.open) || (a.labGallery != nil && a.labGallery.open)
}
