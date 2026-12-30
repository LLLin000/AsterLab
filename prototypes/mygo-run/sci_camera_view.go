package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"

	"asterlab-mygo-prototype/internal/astercmd"
	"asterlab-mygo-prototype/internal/nousadapter"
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
	bucket           string // "" | scicamera.BucketDarkroom | scicamera.BucketBooth
	projectFilter    string // "" = 全部, otherwise project folder name
	items            []scicamera.GalleryItem
	selectedID       string
	expandedStackKey string
	pickerMode       bool
	onPickSelect     func(relAsset, labID string)
	lightboxOpen     bool
	lightboxState    kit.DarkroomLightboxState
	compareMode      bool
	invertPreview    bool
	tagDrawerOpen    bool
	dirty            bool
	tabPath          string
	applyDoc         func(string)
	exportAllMorph   kit.MorphActionState
	batchExportMorph map[string]*kit.MorphActionState
	nearDups         map[string][]string

	imgMu          sync.Mutex
	imgCache       map[string]ui.ImageSource
	imgErr         map[string]bool
	imgOrder       []string
	imgInvertCache map[string]ui.ImageSource
	imgInvertOrder []string
	dhashCache     map[string]uint64
	dimCache       map[string]imageDimEntry
}

type imageDimEntry struct {
	w, h int
	ok   bool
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
			dirty:          true,
			bucket:         scicamera.BucketDarkroom,
			imgCache:       map[string]ui.ImageSource{},
			imgErr:         map[string]bool{},
			imgInvertCache: map[string]ui.ImageSource{},
			dhashCache:     map[string]uint64{},
			dimCache:       map[string]imageDimEntry{},
		}
	}
	return a.labGallery
}

func (g *labGalleryState) cachedImageDimensions(path string) (int, int, bool) {
	cleanPath := strings.TrimSpace(path)
	if cleanPath == "" {
		return 0, 0, false
	}
	info, err := os.Stat(cleanPath)
	if err != nil {
		return 0, 0, false
	}
	cacheKey := fmt.Sprintf("%s|%d|%d", cleanPath, info.ModTime().UnixNano(), info.Size())
	if g != nil {
		g.imgMu.Lock()
		if g.dimCache == nil {
			g.dimCache = map[string]imageDimEntry{}
		}
		if entry, ok := g.dimCache[cacheKey]; ok {
			g.imgMu.Unlock()
			return entry.w, entry.h, entry.ok
		}
		g.imgMu.Unlock()
	}

	var entry imageDimEntry
	if f, openErr := os.Open(cleanPath); openErr == nil {
		cfg, _, decErr := image.DecodeConfig(f)
		_ = f.Close()
		if decErr == nil && cfg.Width > 0 && cfg.Height > 0 {
			entry = imageDimEntry{w: cfg.Width, h: cfg.Height, ok: true}
		}
	}
	if g != nil {
		g.imgMu.Lock()
		if len(g.dimCache) >= 256 {
			g.dimCache = map[string]imageDimEntry{}
		}
		g.dimCache[cacheKey] = entry
		g.imgMu.Unlock()
	}
	return entry.w, entry.h, entry.ok
}

func (g *labGalleryState) cachedDHash(path string) uint64 {
	cleanPath := strings.TrimSpace(path)
	if g == nil || cleanPath == "" {
		return 0
	}
	info, err := os.Stat(cleanPath)
	if err != nil {
		return 0
	}
	cacheKey := fmt.Sprintf("%s|%d|%d", cleanPath, info.ModTime().UnixNano(), info.Size())
	g.imgMu.Lock()
	if g.dhashCache == nil {
		g.dhashCache = map[string]uint64{}
	}
	if h, ok := g.dhashCache[cacheKey]; ok {
		g.imgMu.Unlock()
		return h
	}
	g.imgMu.Unlock()

	h, hErr := scicamera.ComputeFileDHash(cleanPath)
	if hErr != nil {
		h = 0
	}
	g.imgMu.Lock()
	g.dhashCache[cacheKey] = h
	g.imgMu.Unlock()
	return h
}

func (g *labGalleryState) activeBucket() string {
	if g != nil && g.bucket == scicamera.BucketBooth {
		return scicamera.BucketBooth
	}
	return scicamera.BucketDarkroom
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

// cachedInvertedThumb produces a non-destructive in-memory inverted grayscale
// preview (ImageJ-style Invert LUT for faint Western Blot / gel bands). Source
// files on disk are strictly read-only.
func (g *labGalleryState) cachedInvertedThumb(path string) ui.ImageSource {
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
	if g.imgInvertCache == nil {
		g.imgInvertCache = map[string]ui.ImageSource{}
	}
	if img, ok := g.imgInvertCache[cacheKey]; ok {
		g.imgMu.Unlock()
		return img
	}
	g.imgMu.Unlock()

	f, err := os.Open(cleanPath)
	if err != nil {
		return nil
	}
	src, _, err := image.Decode(f)
	_ = f.Close()
	if err != nil {
		return nil
	}
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, gr, bl, al := src.At(x, y).RGBA()
			lum := (0.2126*float64(r) + 0.7152*float64(gr) + 0.0722*float64(bl)) / 257.0
			if lum < 0 {
				lum = 0
			} else if lum > 255 {
				lum = 255
			}
			inv := uint8(255.0 - lum)
			dst.SetNRGBA(x-b.Min.X, y-b.Min.Y, color.NRGBA{R: inv, G: inv, B: inv, A: uint8(al >> 8)})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil
	}
	out, err := ui.DecodeImage(buf.Bytes())
	if err != nil {
		return nil
	}
	g.imgMu.Lock()
	defer g.imgMu.Unlock()
	const maxCachedInverted = 24
	if len(g.imgInvertCache) >= maxCachedInverted && len(g.imgInvertOrder) > 0 {
		oldest := g.imgInvertOrder[0]
		g.imgInvertOrder = g.imgInvertOrder[1:]
		delete(g.imgInvertCache, oldest)
	}
	g.imgInvertCache[cacheKey] = out
	g.imgInvertOrder = append(g.imgInvertOrder, cacheKey)
	return out
}

func (g *labGalleryState) previewImage(path string) ui.ImageSource {
	if g != nil && g.invertPreview {
		if inv := g.cachedInvertedThumb(path); inv != nil {
			return inv
		}
	}
	return g.cachedThumb(path)
}

func (a *app) openSciCamera(curTab shell.WorkspaceTab, _ *vault.LiveDocument, applyDoc func(string)) {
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
	a.invalidateUI()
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
	g.pickerMode = false
	g.onPickSelect = nil
	g.expandedStackKey = ""
	if g.bucket == "" {
		g.bucket = scicamera.BucketDarkroom
	}
	g.lightboxOpen = false
	g.lightboxState = kit.DarkroomLightboxState{Zoom: 1.0}
	g.compareMode = false
	g.tagDrawerOpen = false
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
	a.invalidateUI()
}

// openLabGalleryPicker opens the single-library gallery in selection mode for figure@1.
// Clicking any cover/photo returns its existing asset path directly without duplicating files.
func (a *app) openLabGalleryPicker(onSelect func(relAsset, labID string)) {
	g := a.ensureLabGallery()
	g.open = true
	g.fromCamera = false
	g.pickerMode = true
	g.onPickSelect = onSelect
	g.expandedStackKey = ""
	g.bucket = scicamera.BucketDarkroom
	g.lightboxOpen = false
	g.lightboxState = kit.DarkroomLightboxState{Zoom: 1.0}
	g.compareMode = false
	g.tagDrawerOpen = false
	g.dirty = true
	if a.shell != nil {
		if tab := a.shell.ActiveTab(); tab != nil && tab.Kind == shell.TabFile {
			g.tabPath = tab.FilePath
		}
	}
	a.refreshLabGallery()
	a.invalidateUI()
}

func (a *app) scanVaultGallery() []scicamera.GalleryItem {
	if a == nil || a.vault == nil {
		return nil
	}
	return scicamera.ScanVaultGallery(scicamera.VaultGalleryScanOptions{
		VaultRoot:         a.vault.Root,
		DefaultDataDir:    a.vault.DefaultDataDirName(),
		ProjectDataDirs:   a.vault.Config.ProjectDataDirs,
		DataDirForProject: a.vault.DataDirNameForProject,
	})
}

func (a *app) galleryItemMetaKey(it scicamera.GalleryItem) string {
	if rel := scicamera.NormalizeGalleryRelKey(it.RelPath); rel != "" {
		return rel
	}
	if rel := scicamera.NormalizeGalleryRelKey(it.PreviewRel); rel != "" {
		return rel
	}
	if a != nil && a.vault != nil && it.PreviewAbs != "" {
		if rel := scicamera.NormalizeGalleryRelKey(a.vault.RelPath(it.PreviewAbs)); rel != "" {
			return rel
		}
	}
	if it.LabPhotoID != "" {
		return "assets/" + it.LabPhotoID
	}
	return ""
}

func (a *app) saveGalleryItemMeta(it scicamera.GalleryItem) error {
	if a == nil || a.vault == nil {
		return fmt.Errorf("vault is nil")
	}
	key := a.galleryItemMetaKey(it)
	if key == "" {
		return fmt.Errorf("missing gallery item key")
	}
	return scicamera.UpsertGalleryMeta(a.vault.Root, key, it.Meta)
}

func (a *app) refreshLabGallery() {
	g := a.ensureLabGallery()
	if a.vault == nil {
		g.items = nil
		g.nearDups = nil
		g.dirty = false
		return
	}
	g.items = a.scanVaultGallery()
	for i := range g.items {
		if g.items[i].Meta.Experiment.DHash == 0 && g.items[i].PreviewAbs != "" {
			if h := g.cachedDHash(g.items[i].PreviewAbs); h != 0 {
				g.items[i].Meta.Experiment.DHash = h
			}
		}
	}
	g.nearDups = scicamera.FindNearDuplicates(g.items, scicamera.DefaultNearDupMaxDist)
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

func (a *app) recordLabPhotoRefDoc(labID, docPath string) {
	if a.vault == nil || strings.TrimSpace(labID) == "" || strings.TrimSpace(docPath) == "" {
		return
	}
	changed := false
	_, _, err := scicamera.UpdateGalleryMeta(a.vault.Root, labID, func(meta *scicamera.PhotoMetadata) {
		if scicamera.AddRefDoc(meta, docPath) {
			changed = true
		}
	})
	if err == nil && changed && a.labGallery != nil {
		a.labGallery.dirty = true
	}
}

func (a *app) setLabPhotoBucket(it scicamera.GalleryItem, targetBucket string) {
	if a.vault == nil {
		return
	}
	prevBucket := it.EffectiveBucket()
	prevSample := it.Meta.Experiment.SampleKey
	if prevBucket == targetBucket {
		return
	}
	it.Meta.Experiment.Bucket = targetBucket
	if targetBucket == scicamera.BucketDarkroom && strings.TrimSpace(it.Meta.Experiment.SampleKey) == "" {
		if s := strings.TrimSpace(it.Meta.Experiment.SlotLabel); s != "" {
			it.Meta.Experiment.SampleKey = s
		} else if e := strings.TrimSpace(it.Meta.Experiment.ExperimentID); e != "" {
			it.Meta.Experiment.SampleKey = e
		}
	}
	if err := a.saveGalleryItemMeta(it); err != nil {
		a.pushLabGalleryToast(kit.Toast{Tone: kit.ToastWarning, Message: "移动失败：" + err.Error(), Duration: 4 * time.Second})
		return
	}
	g := a.ensureLabGallery()
	g.dirty = true
	a.refreshLabGallery()
	msg := "已升入暗房"
	if targetBucket == scicamera.BucketBooth {
		msg = "已退回随手拍"
	}
	captured := it
	a.pushLabGalleryToast(kit.Toast{
		Tone:      kit.ToastInfo,
		Message:   msg,
		UndoLabel: "撤销",
		Duration:  5 * time.Second,
		OnUndo: func() {
			captured.Meta.Experiment.Bucket = prevBucket
			captured.Meta.Experiment.SampleKey = prevSample
			if uErr := a.saveGalleryItemMeta(captured); uErr == nil {
				g.dirty = true
				a.refreshLabGallery()
				a.invalidateUI()
			}
		},
	})
	mygo.Haptics.Selection()
	a.invalidateUI()
}

func (a *app) commitLabGalleryPickerSelection(it scicamera.GalleryItem) {
	g := a.ensureLabGallery()
	cb := g.onPickSelect
	if g.tabPath != "" {
		a.recordLabPhotoRefDoc(it.LabPhotoID, g.tabPath)
	}
	g.open = false
	g.pickerMode = false
	g.onPickSelect = nil
	g.lightboxOpen = false
	g.expandedStackKey = ""
	if cb != nil {
		cb(it.PreviewRel, it.LabPhotoID)
	}
	a.invalidateUI()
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
		c.After(150*time.Millisecond, func() { a.invalidateUI() })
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
	a.invalidateUI()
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
		notifyPage(msg, "warning")
		return false, msg, kit.ToastWarning
	}
	if runtime.GOOS == "ios" || runtime.GOOS == "android" {
		if err := mygo.Share(mygo.ShareOptions{
			Text:  label,
			Files: clean,
		}); err != nil {
			msg := "分享原片失败：" + err.Error()
			notifyPage(msg, "warning")
			return false, msg, kit.ToastWarning
		}
		return true, fmt.Sprintf("已调起分享 %d 个原片文件", len(clean)), kit.ToastSuccess
	}
	if len(clean) == 1 {
		data, err := os.ReadFile(clean[0])
		if err != nil {
			msg := "读取原片失败：" + err.Error()
			notifyPage(msg, "warning")
			return false, msg, kit.ToastWarning
		}
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(clean[0])), ".")
		savedPath, saveErr := a.saveExportBytes(filepath.Base(clean[0]), "导出科研原片", mygo.FileFilter{Name: "科研原片", Extensions: []string{ext}}, data)
		if saveErr != nil {
			msg := "导出原片失败：" + saveErr.Error()
			notifyPage(msg, "warning")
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
			notifyPage(fmt.Sprintf("已打包 %d 组科研原片至 %s", rep.ShotCount, dest), "success")
			return true, msg, kit.ToastSuccess
		}
	}
	msg := fmt.Sprintf("共就绪 %d 个原片与元数据文件", len(clean))
	notifyPage(msg, "success")
	return true, msg, kit.ToastSuccess
}

func (a *app) shareLabFiles(files []string, label string) {
	_, _, _ = a.shareLabFilesWithResult(files, label, true)
}

func (a *app) pushLabGalleryToast(t kit.Toast) {
	if a.shell != nil {
		a.shell.PushToast(t)
		return
	}
	if c := ui.Current(); c != nil {
		tone := "info"
		switch t.Tone {
		case kit.ToastSuccess:
			tone = "success"
		case kit.ToastWarning:
			tone = "warning"
		case kit.ToastDanger:
			tone = "error"
		}
		action := t.UndoLabel
		if action == "" && t.OnUndo != nil {
			action = "撤销"
		}
		c.AddToast(ui.Toast{
			ID:       t.ID,
			Title:    t.Message,
			Type:     tone,
			Timeout:  t.Duration,
			Action:   action,
			OnAction: t.OnUndo,
		})
	}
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
	if msg != "" {
		a.pushLabGalleryToast(kit.Toast{
			Tone:     tone,
			Message:  msg,
			Duration: 5 * time.Second,
		})
	}
	a.invalidateUI()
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
	if tabPath == "" && a.prevActiveFilePath != "" {
		tabPath = a.prevActiveFilePath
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
		a.recordLabPhotoRefDoc(labID, tabPath)
		addPageToast("已归档照片并插入 ![[...]] 图片卡片", "success")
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
	ins := c.SafeArea().Peek()
	safeTop, safeRight, safeBottom, safeLeft := ins.Top, ins.Right, ins.Bottom, ins.Left
	g := a.ensureLabGallery()

	ui.Overlay(func() {
		root := ui.Column().Key("sci-camera-overlay").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.Canvas)).Modal()
		root.Children(func() {
			// ============================================================
			// ZONE 1: ULTRA-MINIMAL TOP BAR (Close | Torch | Timer | Format | •••)
			// ============================================================
			ui.Row().Key("sci-cam-topbar").Style(style.Width(style.Fill), style.Padding(safeTop+float32(tok.Spacing8), safeRight+float32(tok.Spacing16), float32(tok.Spacing8), safeLeft+float32(tok.Spacing16)), style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.Background(tok.Canvas)).Children(func() {
				closeBtn := ui.ButtonBase().Key("sci-cam-close").
					Style(style.Width(float32(tok.Spacing32)), style.Height(float32(tok.Spacing32)), style.Align(style.Center), style.Justify(style.Center)).Label("关闭相机").
					OnClick(func() {
						mygo.Haptics.Selection()
						a.closeSciCamera()
						a.invalidateUI()
					})
				theme.ApplyTactilePress(closeBtn)
				closeBtn.Children(func() {
					ui.Icon(lucide.X()).Style(style.Width(float32(tok.IconLg)), style.Height(float32(tok.IconLg)), style.TextColor(tok.Text))
				})

				ui.Spacer()

				// Practical Utility #1: Constant Benchtop Fill Torch
				torchCol := tok.TextMuted
				if sess.torchEnabled {
					torchCol = tok.Warning
				}
				torchBtn := ui.ButtonBase().Key("sci-cam-torch").
					Style(style.Width(float32(tok.Spacing32)), style.Height(float32(tok.Spacing32)), style.Align(style.Center), style.Justify(style.Center)).Label("常亮补光灯").
					OnClick(func() {
						if sess.telemetry.Running && !sess.telemetry.TorchAvailable && !sess.torchEnabled {
							sess.setToast("当前镜头不支持常亮补光灯")
							mygo.Haptics.Warning()
							a.invalidateUI()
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
						a.invalidateUI()
					})
				theme.ApplyTactilePress(torchBtn)
				torchBtn.Children(func() {
					ui.Icon(lucide.Flashlight()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(torchCol))
				})

				// Practical Utility #2: Anti-shake Self-Timer (0s -> 2s -> 5s)
				timerCol := tok.TextMuted
				if sess.timerSeconds > 0 {
					timerCol = tok.Accent
				}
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
						a.invalidateUI()
					})
				theme.ApplyTactilePress(timerBtn)
				timerBtn.Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
						ui.Icon(lucide.Timer()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(timerCol))
						if sess.timerSeconds > 0 {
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
				fmtBtn := ui.ButtonBase().Key("sci-cam-fmt").Style(style.Height(float32(tok.Spacing32)), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Align(style.Center), style.Justify(style.Center)).Label("切换格式").
					OnClick(func() {
						if !rawAvail {
							sess.captureFormat = "jpg"
							sess.setToast("当前设备仅支持 JPG 格式")
							mygo.Haptics.Warning()
							a.invalidateUI()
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
						a.invalidateUI()
					})
				theme.ApplyTactilePress(fmtBtn)
				fmtBtn.Children(func() {
					ui.Text(fmtLbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(fmtFg), style.SingleLine(true))
				})

				// Single calm overflow button ("•••") housing Grid / Level / Ghost / Sync / Flicker
				menuCol := tok.Text
				if sess.settingsOpen {
					menuCol = tok.Accent
				}
				menuBtn := ui.ButtonBase().Key("sci-cam-settings").
					Style(style.Width(float32(tok.Spacing32)), style.Height(float32(tok.Spacing32)), style.Align(style.Center), style.Justify(style.Center)).Label("相机菜单").
					OnClick(func() {
						sess.settingsOpen = !sess.settingsOpen
						if sess.settingsOpen {
							sess.activeParam = ""
						}
						mygo.Haptics.Selection()
						a.invalidateUI()
					})
				theme.ApplyTactilePress(menuBtn)
				menuBtn.Children(func() {
					ui.Icon(lucide.Ellipsis()).Style(style.Width(float32(tok.IconLg)), style.Height(float32(tok.IconLg)), style.TextColor(menuCol))
				})
			})

			// ============================================================
			// ZONE 2: ROUNDED INSET 4:3 VIEWFINDER FRAME
			// ============================================================
			vfWrap := ui.Box().Key("sci-cam-vf-wrap").Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.Padding(0, safeRight+float32(tok.Spacing12), 0, safeLeft+float32(tok.Spacing12)), style.Align(style.Center), style.Justify(style.Center), style.Overflow(style.Clip), style.Background(tok.Canvas))
			vfWrap.Children(func() {
				vf := ui.Box().Key("sci-cam-vf").Style(style.Width(style.Fill), style.AspectRatio(0.75), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Elevated.Alpha(0.28)), style.Overflow(style.Clip))
				vf.Children(func() {
					// Live native viewfinder or ultra-quiet placeholder
					if sess.cam != nil && sess.cam.View() != nil {
						ui.WebView(sess.cam.View()).Style(style.Width(style.Fill), style.Height(style.Fill))
					} else {
						ui.Box().Key("sci-cam-sim-viewfinder").Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).IgnoreInput(true).Children(func() {
							ui.Icon(lucide.Camera()).Style(style.Width(float32(tok.Spacing32)), style.Height(float32(tok.Spacing32)), style.TextColor(tok.TextMuted.Alpha(0.35)))
						})
					}

					// Optional 22% Ghost Overlay (IgnoreInput lets touch reach native AVPreview for focus/zoom)
					if sess.ghostEnabled && sess.ghostImagePath != "" {
						if ghostImg := g.cachedThumb(sess.ghostImagePath); ghostImg != nil {
							ui.Box().Key("sci-cam-ghost-wrap").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).IgnoreInput(true).Children(func() {
								ui.Image(func() ui.ImageSource { return ghostImg }).Style(style.Width(style.Fill), style.Height(style.Fill), style.Opacity(0.22))
							})
						}
					}

					// Optional 3x3 Rule-of-Thirds Grid
					if sess.gridEnabled {
						gridOverlay := ui.Box().Key("sci-cam-grid-lines").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill)).IgnoreInput(true)
						gridOverlay.Children(func() {
							ui.Row().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill)).IgnoreInput(true).Children(func() {
								ui.Box().Style(style.Grow(1), style.Height(style.Fill))
								ui.Box().Style(style.Width(1), style.Height(style.Fill), style.Background(tok.Text.Alpha(0.18)))
								ui.Box().Style(style.Grow(1), style.Height(style.Fill))
								ui.Box().Style(style.Width(1), style.Height(style.Fill), style.Background(tok.Text.Alpha(0.18)))
								ui.Box().Style(style.Grow(1), style.Height(style.Fill))
							})
							ui.Column().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill)).IgnoreInput(true).Children(func() {
								ui.Box().Style(style.Grow(1), style.Width(style.Fill))
								ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(tok.Text.Alpha(0.18)))
								ui.Box().Style(style.Grow(1), style.Width(style.Fill))
								ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(tok.Text.Alpha(0.18)))
								ui.Box().Style(style.Grow(1), style.Width(style.Fill))
							})
						})
					}

					// Apple Camera Visual Level (Go canvas on non-iOS/headless; native 60Hz CAShapeLayer on iOS hardware)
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
					if sess.countdownRemaining > 0 {
						ui.Box().Key("sci-cam-countdown").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).IgnoreInput(true).Children(func() {
							ui.Box().
								Style(style.Width(float32(tok.Spacing48)+float32(tok.Spacing16)), style.Height(float32(tok.Spacing48)+float32(tok.Spacing16)), style.Radius(float32(tok.PillRadius)), style.Background(tok.Scrim.Alpha(0.75)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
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
					if sess.zoomWheelOpen {
						ui.Column().Key("sci-cam-zoom-wheel-panel").Style(style.Position(style.Absolute), style.Bottom(float32(tok.Spacing8)), style.Left(float32(tok.Spacing12)), style.Right(float32(tok.Spacing12)), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Scrim.Alpha(0.84)), style.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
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
											ui.Textf("%.0f×", z).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(fg), style.FontFeatures("tnum"), style.SingleLine(true))
										})
									}
								})
								ui.Spacer()
								ui.Textf("%.1f×", sess.zoomFactor).
									Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Warning), style.FontFeatures("tnum"), style.SingleLine(true))
								ui.Spacer()
								closeWheel := ui.ButtonBase().Key("sci-zw-close").Style(style.Height(float32(tok.Spacing24)), style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Background(tok.Elevated.Alpha(0.75)), style.Align(style.Center), style.Justify(style.Center)).Label("收起缩放滚轮").
									OnClick(func() {
										sess.zoomWheelOpen = false
										mygo.Haptics.Selection()
									})
								closeWheel.Children(func() {
									ui.Text("收起").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.SingleLine(true))
								})
							})

							zoomLogSig := a.pool().Float("sci-zoom-log", &sess.zoomLog)
							wheel := ui.SliderBase(zoomLogSig, 0, maxLog).Key("sci-zoom-wheel").
								Style(style.Width(style.Fill), style.Height(float32(tok.Spacing32))).Label("缩放滚轮").
								OnChange(func() {
									sess.zoomLog = zoomLogSig.Peek()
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
									a.invalidateUI()
								})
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
						})
					} else {
						ui.Box().Key("sci-cam-zoom-wrap").Style(style.Position(style.Absolute), style.Bottom(float32(tok.Spacing12)), style.Left(0), style.Right(0), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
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
									zb := ui.ButtonBase().Key(fmt.Sprintf("sci-zoom-stop-%d", idx)).
										Style(style.Width(sz), style.Height(sz), style.Radius(float32(tok.PillRadius)), style.Background(bg), style.Align(style.Center), style.Justify(style.Center)).Label(a11y).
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
											a.invalidateUI()
										})
									zb.Children(func() {
										ui.Text(lbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(fg), style.FontFeatures("tnum"), style.SingleLine(true))
									})
								}
							})
						})
					}

					// Transient capture feedback toast (never permanently blocks center composition)
					if sess.toastText != "" && time.Now().Before(sess.toastUntil) {
						ui.Box().Key("sci-cam-toast").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Padding(float32(tok.Spacing12), 0, 0, 0), style.Justify(style.Start), style.Align(style.Center)).IgnoreInput(true).
							Children(func() {
								ui.Box().Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)), style.Radius(float32(tok.PillRadius)), style.Background(tok.Scrim.Alpha(0.72))).Children(func() {
									ui.Text(sess.toastText).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
								})
							})
					}

					// Subtle shutter blink on capture
					if time.Now().Before(sess.flashUntil) {
						ui.Box().Key("sci-cam-flash").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.Text.Alpha(0.24))).IgnoreInput(true)
					}
				})

				// Clean Floating Overflow Menu Panel ("•••") matching Screenshot 2
				if sess.settingsOpen {
					ui.ButtonBase().Key("sci-cam-settings-backdrop").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.Scrim.Alpha(0.35))).Label("关闭相机菜单").
						OnClick(func() {
							sess.settingsOpen = false
						})
					ui.Box().Key("sci-cam-settings-panel").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Padding(float32(tok.Spacing8), safeRight+float32(tok.Spacing12), 0, safeLeft+float32(tok.Spacing12)), style.Align(style.End), style.Justify(style.Start)).PassThrough(true).
						Children(func() {
							ui.Column().Style(style.Width(style.Fill), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Overflow(style.Clip)).Children(func() {
								menuRow := func(icon *ui.SVG, label string, ctrl func()) {
									ui.Row().Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)), style.Padding(float32(tok.Spacing8), float32(tok.Spacing16)), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
										ui.Icon(icon).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.Text))
										ui.Text(label).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
										ctrl()
									})
								}

								menuRow(lucide.Grid3x3(), "网格线", func() {
									gridSig := a.pool().Bool("sci-sw-grid", &sess.gridEnabled)
									components.Switch(gridSig, "").Key("sci-sw-grid").Label("网格线").OnChange(func() {
										sess.gridEnabled = gridSig.Peek()
										mygo.Haptics.Selection()
										a.invalidateUI()
									})
								})
								ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
								menuRow(lucide.Minus(), "水平仪", func() {
									levelSig := a.pool().Bool("sci-sw-level", &sess.levelEnabled)
									components.Switch(levelSig, "").Key("sci-sw-level").Label("水平仪").OnChange(func() {
										sess.levelEnabled = levelSig.Peek()
										lvl := sess.levelEnabled
										a.applySciControl(scicamera.ControlRequest{LevelEnabled: &lvl})
										mygo.Haptics.Selection()
										a.invalidateUI()
									})
								})
								ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
								ghostOn := sess.ghostEnabled && sess.ghostImagePath != ""
								menuRow(lucide.Layers(), "叠影参照", func() {
									ghostSig := ui.NewSignal(ghostOn)
									components.Switch(ghostSig, "").Key("sci-sw-ghost").Label("叠影参照").OnChange(func() {
										if ghostSig.Peek() {
											if sess.ghostImagePath == "" && len(g.items) > 0 {
												sess.ghostImagePath = g.items[0].PreviewAbs
											}
											if sess.ghostImagePath == "" {
												sess.ghostEnabled = false
												ghostSig.Set(false)
												sess.setToast("先拍 1 张照片后可开启叠影参照")
												mygo.Haptics.Warning()
												a.invalidateUI()
												return
											}
											sess.ghostEnabled = true
										} else {
											sess.ghostEnabled = false
										}
										mygo.Haptics.Selection()
										a.invalidateUI()
									})
								})
								ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
								menuRow(lucide.Images(), "同步至系统相册 (AsterLab)", func() {
									photosSig := a.pool().Bool("sci-sw-photos", &sess.saveToPhotos)
									components.Switch(photosSig, "").Key("sci-sw-photos").Label("同步系统相册").OnChange(func() {
										sess.saveToPhotos = photosSig.Peek()
										mygo.Haptics.Selection()
										a.invalidateUI()
									})
								})
								ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
								menuRow(lucide.Settings(), "防频闪电网频率", func() {
									ui.Row().Style(style.Gap(float32(tok.Spacing4))).Children(func() {
										for _, hz := range []int{50, 60} {
											hz := hz
											bg, fg := tok.Elevated, tok.TextMuted
											if sess.flickerHz == hz {
												bg, fg = tok.AccentSoftBg, tok.Accent
											}
											b := ui.ButtonBase().Key(fmt.Sprintf("sci-set-hz-%d", hz)).Style(style.Height(float32(tok.Spacing32)), style.Padding(0, float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(bg), style.Align(style.Center), style.Justify(style.Center)).Label(fmt.Sprintf("%dHz", hz)).
												OnClick(func() {
													sess.flickerHz = hz
													mygo.Haptics.Selection()
												})
											b.Children(func() {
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
			ui.Column().Key("sci-cam-controls-deck").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), safeRight+float32(tok.Spacing12), 0, safeLeft+float32(tok.Spacing12)), style.Gap(float32(tok.Spacing8)), style.Background(tok.Canvas)).Children(func() {
				if sess.activeParam != "" {
					a.renderSciParamDrawer(tok, sess)
				}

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
								ui.Text(title).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(titleCol), style.SingleLine(true))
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
			ui.Row().Key("sci-cam-dock").Style(style.Width(style.Fill), style.Align(style.Center), style.Padding(float32(tok.Spacing16), safeRight+float32(tok.Spacing24), safeBottom+float32(tok.Spacing16), safeLeft+float32(tok.Spacing24)), style.Background(tok.Canvas)).Children(func() {
				// Left slot: 48x48 rounded thumbnail -> Lab Gallery (Flow A)
				ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Justify(style.Start), style.Align(style.Center)).Children(func() {
					thumbPath := sess.lastPreviewAbs
					if thumbPath == "" && len(g.items) > 0 {
						thumbPath = g.items[0].PreviewAbs
					}
					galBtn := ui.ButtonBase().Key("sci-cam-gallery").
						Style(style.Width(float32(tok.Spacing48)), style.Height(float32(tok.Spacing48)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Overflow(style.Clip), style.Align(style.Center), style.Justify(style.Center)).Label("打开科研图库").
						OnClick(func() {
							mygo.Haptics.Selection()
							a.openLabGallery(&shell.WorkspaceTab{Kind: shell.TabFile, FilePath: sess.tabPath}, sess.applyDoc)
							a.invalidateUI()
						})
					theme.ApplyTactilePress(galBtn)
					galBtn.Children(func() {
						if img := g.cachedThumb(thumbPath); img != nil {
							ui.Image(func() ui.ImageSource { return img }).Fit(ui.Cover).Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0))
						} else {
							ui.Icon(lucide.Image()).Style(style.Width(float32(tok.IconLg)), style.Height(float32(tok.IconLg)), style.TextColor(tok.TextMuted))
						}
						if sess.shotCount > 0 {
							ui.Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Justify(style.End), style.Align(style.End), style.Padding(float32(tok.Spacing4)*0.5)).PassThrough(true).
								Children(func() {
									ui.Box().Style(style.Padding(0, float32(tok.Spacing4)), style.Radius(float32(tok.PillRadius)), style.Background(tok.Accent)).Children(func() {
										ui.Textf("%d", sess.shotCount).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.AccentText), style.FontFeatures("tnum"))
									})
								})
						}
					})
				})

				// Center slot: Classic double-ring shutter release (68x68)
				shutterSize := float32(tok.Spacing48) + float32(tok.Spacing16) + float32(tok.Spacing4)
				shutterRing := ui.ButtonBase().Key("sci-cam-shutter").
					Style(style.Width(shutterSize), style.Height(shutterSize), style.Radius(float32(tok.PillRadius)), style.Background(tok.Canvas), style.BorderWidth(2), style.BorderColor(tok.Text), style.Padding(float32(tok.Spacing4)), style.Align(style.Center), style.Justify(style.Center)).Label("拍摄").Disabled(sess.busy).
					OnClick(func() {
						a.triggerSciCapture()
						a.invalidateUI()
					})
				theme.ApplyTactilePress(shutterRing)
				shutterRing.Children(func() {
					innerBg := tok.Text
					if sess.busy {
						innerBg = tok.TextMuted
					}
					ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(float32(tok.PillRadius)), style.Background(innerBg))
				})

				// Right slot: Symmetric 48x48 physical AE / AWB / AF LOCK square
				ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Justify(style.End), style.Align(style.Center)).Children(func() {
					lockBg, lockBorder, lockFg := tok.Surface, tok.BorderSubtle, tok.TextMuted
					if sess.allLocked {
						lockBg, lockBorder, lockFg = tok.AccentSoftBg, tok.Accent, tok.Accent
					}
					lockBtn := ui.ButtonBase().Key("sci-cam-lock").
						Style(style.Width(float32(tok.Spacing48)), style.Height(float32(tok.Spacing48)), style.Radius(float32(tok.ControlRadius)), style.Background(lockBg), style.BorderWidth(1), style.BorderColor(lockBorder), style.Align(style.Center), style.Justify(style.Center)).Label("锁定曝光与白平衡").
						OnClick(func() {
							a.toggleSciBatchLock()
							a.invalidateUI()
						})
					theme.ApplyTactilePress(lockBtn)
					lockBtn.Children(func() {
						ui.Column().Style(style.Align(style.Center), style.Gap(2)).Children(func() {
							ui.Icon(lucide.Lock()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(lockFg))
							ui.Text("LOCK").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(lockFg), style.SingleLine(true))
						})
					})
				})
			})
		})
	})
}

func (a *app) renderSciParamDrawer(tok theme.Tokens, sess *sciCameraSession) {
	ui.Column().Key("sci-cam-param-drawer").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(float32(tok.Spacing8))).Children(func() {
		chipBtn := func(key, lbl string, sel bool, onTap func()) {
			bg, fg := tok.Elevated, tok.Text
			if sel {
				bg, fg = tok.Accent, tok.AccentText
			}
			b := ui.ButtonBase().Key("sci-sub-"+key).Style(style.Height(float32(tok.Spacing32)), style.Padding(0, float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(bg), style.Align(style.Center), style.Justify(style.Center)).Label(lbl).OnClick(onTap)
			theme.ApplyTactilePress(b)
			b.Children(func() {
				ui.Text(lbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(fg), style.FontFeatures("tnum"), style.SingleLine(true))
			})
		}

		fitChipBtn := func(key, lbl string, sel bool, onTap func()) {
			bg, fg := tok.Elevated, tok.Text
			if sel {
				bg, fg = tok.Accent, tok.AccentText
			}
			b := ui.ButtonBase().Key("sci-sub-"+key).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Height(float32(tok.Spacing32)), style.Padding(0, float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(bg), style.Align(style.Center), style.Justify(style.Center)).Label(lbl).OnClick(onTap)
			theme.ApplyTactilePress(b)
			b.Children(func() {
				ui.Text(lbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(fg), style.FontFeatures("tnum"), style.SingleLine(true))
			})
		}

		switch sess.activeParam {
		case "iso":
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
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text("手动曝光下 EV 不生效，请调 ISO / SS").
						Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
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
						ui.Text("切回自动曝光").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.AccentText), style.SingleLine(true))
					})
				})
				break
			}
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				chipBtn("ev-reset", "0.0", math.Abs(sess.evBias) < 0.05, func() {
					sess.evBias = 0
					ev := 0.0
					a.applySciControl(scicamera.ControlRequest{EVBias: &ev})
					mygo.Haptics.Selection()
				})
				ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					evSig := a.pool().Float("sci-ev-bias", &sess.evBias)
					components.Slider(evSig, -2.0, 2.0, ui.SliderOptions{Step: 0.1}).
						Label("曝光补偿 EV").Style(style.Width(style.Fill)).
						OnChange(func() {
							sess.evBias = evSig.Peek()
							ev := sess.evBias
							a.applySciControl(scicamera.ControlRequest{EVBias: &ev})
							a.invalidateUI()
						})
				})
				ui.Textf("%+.1f", sess.evBias).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true))
			})

		case "wb":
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
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("2800K").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
				ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					wbSig := a.pool().Float("sci-wb-kelvin", &sess.selectedWBKelvin)
					components.Slider(wbSig, 2800, 7500, ui.SliderOptions{Step: 100}).
						Label("色温滑块").Style(style.Width(style.Fill)).
						OnChange(func() {
							sess.selectedWBKelvin = wbSig.Peek()
							sess.wbMode = "kelvin"
							a.applySciControl(scicamera.ControlRequest{WBMode: "kelvin", WBKelvin: sess.selectedWBKelvin})
							a.invalidateUI()
						})
				})
				ui.Textf("%.0fK", sess.selectedWBKelvin).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true))
			})

		case "mf":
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
				ui.Text("近").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
				ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					mfSig := a.pool().Float("sci-mf-pos", &sess.focusLensPos)
					components.Slider(mfSig, 0.0, 1.0, ui.SliderOptions{Step: 0.02}).
						Label("手动对焦 MF").Style(style.Width(style.Fill)).
						OnChange(func() {
							sess.focusLensPos = mfSig.Peek()
							sess.focusAuto = false
							sess.focusLocked = true
							a.applySciControl(scicamera.ControlRequest{FocusMode: "lens_pos", FocusLensPos: sess.focusLensPos})
							a.invalidateUI()
						})
				})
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
		addPageToast("导入照片失败："+iErr.Error(), "warning")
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

func firstNonEmptyGalleryStr(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func formatBadgeForExt(path string) string {
	switch strings.ToLower(filepath.Ext(strings.TrimSpace(path))) {
	case ".png":
		return "PNG"
	case ".tif", ".tiff":
		return "TIFF"
	case ".webp":
		return "WEBP"
	case ".svg":
		return "SVG"
	case ".jpg", ".jpeg":
		return "JPG"
	case ".bmp":
		return "BMP"
	case ".gif":
		return "GIF"
	case ".dng":
		return "DNG"
	default:
		return ""
	}
}

func labPhotoFormatBadge(it scicamera.GalleryItem) string {
	previewPath := firstNonEmptyGalleryStr(it.PreviewAbs, it.PreviewRel, it.RelPath)
	rawPath := firstNonEmptyGalleryStr(it.RawAbs, it.RawRel)
	hasRaw := it.HasRaw || strings.EqualFold(filepath.Ext(rawPath), ".dng")
	if hasRaw && previewPath != "" && !strings.EqualFold(filepath.Ext(previewPath), ".dng") {
		return "RAW+JPG"
	}
	if hasRaw {
		return "DNG"
	}
	if badge := formatBadgeForExt(previewPath); badge != "" {
		return badge
	}
	if badge := formatBadgeForExt(rawPath); badge != "" {
		return badge
	}
	rawFmt := strings.ToLower(strings.TrimSpace(it.Meta.Raw.Format))
	if strings.HasPrefix(rawFmt, "file_") {
		if badge := formatBadgeForExt("." + strings.TrimPrefix(rawFmt, "file_")); badge != "" {
			return badge
		}
	}
	return ""
}

func labPhotoMetaSummary(g *labGalleryState, it scicamera.GalleryItem) string {
	hasCameraTelemetry := it.Meta.Exposure.ISO > 0 || it.Meta.Exposure.ShutterS > 0 || it.Meta.Exposure.WBKelvinEst > 0
	if hasCameraTelemetry {
		if it.Meta.Exposure.WBKelvinEst > 0 {
			return fmt.Sprintf("ISO %.0f · %s · %.0fK · 清晰度 %.0f",
				it.Meta.Exposure.ISO,
				formatShutterShort(it.Meta.Exposure.ShutterS),
				it.Meta.Exposure.WBKelvinEst,
				it.Meta.Calibration.BlurLaplacianScore,
			)
		}
		return fmt.Sprintf("ISO %.0f · %s · 清晰度 %.0f",
			it.Meta.Exposure.ISO,
			formatShutterShort(it.Meta.Exposure.ShutterS),
			it.Meta.Calibration.BlurLaplacianScore,
		)
	}
	var parts []string
	if w, h, ok := g.cachedImageDimensions(it.PreviewAbs); ok {
		parts = append(parts, fmt.Sprintf("%d × %d", w, h))
	}
	proj := strings.TrimSpace(it.Project)
	sub := strings.TrimSpace(it.SubFolder)
	if proj != "" && sub != "" {
		parts = append(parts, proj+"/"+sub)
	} else if proj != "" {
		parts = append(parts, proj)
	} else if sub != "" {
		parts = append(parts, sub)
	} else if expID := strings.TrimSpace(it.Meta.Experiment.ExperimentID); expID != "" {
		parts = append(parts, expID)
	}
	return strings.Join(parts, " · ")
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

func findStackForPhoto(items []scicamera.GalleryItem, labPhotoID string) *scicamera.SampleStack {
	if labPhotoID == "" || len(items) < 2 {
		return nil
	}
	for _, st := range scicamera.BuildSampleStacks(items) {
		if len(st.Items) < 2 {
			continue
		}
		for _, shot := range st.Items {
			if shot.LabPhotoID == labPhotoID {
				cp := st
				return &cp
			}
		}
	}
	return nil
}

func (a *app) pickStackBest(stack scicamera.SampleStack, targetID string) {
	g := a.ensureLabGallery()
	changed := scicamera.ApplyStackPick(stack, targetID)
	for _, ch := range changed {
		_ = a.saveGalleryItemMeta(ch)
	}
	g.dirty = true
	a.refreshLabGallery()
	a.pushLabGalleryToast(kit.Toast{
		Tone:     kit.ToastInfo,
		Message:  "已设为最佳封面 ★",
		Duration: 3 * time.Second,
	})
	mygo.Haptics.Selection()
	a.invalidateUI()
}

func (a *app) toggleShotRejected(shot scicamera.GalleryItem) {
	g := a.ensureLabGallery()
	isRejected := strings.TrimSpace(shot.Meta.Experiment.PickStatus) == scicamera.PickStatusRejected
	nextStatus := scicamera.PickStatusRejected
	msg := "已排除废片"
	if isRejected {
		nextStatus = scicamera.PickStatusArchived
		msg = "已恢复"
	}
	shot.Meta.Experiment.PickStatus = nextStatus
	_ = a.saveGalleryItemMeta(shot)
	g.dirty = true
	a.refreshLabGallery()
	a.pushLabGalleryToast(kit.Toast{
		Tone:     kit.ToastInfo,
		Message:  msg,
		Duration: 3 * time.Second,
	})
	mygo.Haptics.Selection()
	a.invalidateUI()
}

func (a *app) isGalleryTabActive() bool {
	if a.shell == nil {
		return false
	}
	tab := a.shell.ActiveTab()
	return tab != nil && tab.Kind == shell.TabGallery
}

func (a *app) labGalleryLightboxItem(g *labGalleryState) *scicamera.GalleryItem {
	if g == nil || len(g.items) == 0 {
		return nil
	}
	for i := range g.items {
		if g.items[i].LabPhotoID == g.selectedID {
			return &g.items[i]
		}
	}
	return &g.items[0]
}

func (a *app) closeLabGalleryState(closeCam bool) {
	g := a.labGallery
	if g != nil {
		g.lightboxOpen = false
		g.compareMode = false
		g.tagDrawerOpen = false
		g.open = false
		g.pickerMode = false
		g.onPickSelect = nil
		g.expandedStackKey = ""
	}
	if closeCam {
		a.closeSciCamera()
	}
	a.invalidateUI()
}

func labItemProjectFolder(it scicamera.GalleryItem) string {
	if p := strings.Trim(strings.ReplaceAll(strings.TrimSpace(it.Project), "\\", "/"), "/"); p != "" {
		return p
	}
	rel := strings.Trim(strings.ReplaceAll(strings.TrimSpace(it.RelPath), "\\", "/"), "/")
	if rel == "" {
		rel = strings.Trim(strings.ReplaceAll(strings.TrimSpace(it.PreviewRel), "\\", "/"), "/")
	}
	if idx := strings.IndexByte(rel, '/'); idx > 0 {
		top := rel[:idx]
		if top != "assets" && !strings.HasPrefix(top, ".") {
			return top
		}
	}
	return ""
}

func (a *app) galleryItemRelPath(it scicamera.GalleryItem) string {
	for _, cand := range []string{it.RelPath, it.PreviewRel, it.RawRel} {
		if norm := strings.Trim(strings.ReplaceAll(strings.TrimSpace(cand), "\\", "/"), "/"); norm != "" {
			return norm
		}
	}
	if a != nil && a.vault != nil {
		for _, abs := range []string{it.PreviewAbs, it.RawAbs} {
			if strings.TrimSpace(abs) != "" {
				if rel := strings.Trim(strings.ReplaceAll(strings.TrimSpace(a.vault.RelPath(abs)), "\\", "/"), "/"); rel != "" {
					return rel
				}
			}
		}
	}
	return ""
}

func (a *app) exportGallerySingleItem(it scicamera.GalleryItem) {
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
}

func (a *app) revealGalleryItemInTree(it scicamera.GalleryItem) {
	rel := a.galleryItemRelPath(it)
	if rel == "" || a.shell == nil {
		return
	}
	a.shell.SelectAndExpandFolder(rel)
	if a.labGallery != nil {
		a.labGallery.lightboxOpen = false
		a.labGallery.open = false
	}
	a.pushLabGalleryToast(kit.Toast{Tone: kit.ToastInfo, Message: "已在文件树中定位：" + rel, Duration: 3 * time.Second})
	a.invalidateUI()
}

func (a *app) activeGalleryInsertTargetPath() string {
	if a == nil {
		return ""
	}
	checkNote := func(p string) string {
		p = strings.TrimSpace(p)
		if p == "" || !vault.IsNoteFileName(p) {
			return ""
		}
		return p
	}
	if a.shell != nil {
		if tab := a.shell.ActiveTab(); tab != nil && tab.Kind == shell.TabFile {
			if p := checkNote(tab.FilePath); p != "" {
				return p
			}
		}
	}
	if a.labGallery != nil {
		if p := checkNote(a.labGallery.tabPath); p != "" {
			if a.shell == nil || a.isFileOpenInAnyPane(p) {
				return p
			}
		}
	}
	if a.sciCam != nil {
		if p := checkNote(a.sciCam.tabPath); p != "" {
			if a.shell == nil || a.isFileOpenInAnyPane(p) {
				return p
			}
		}
	}
	if p := checkNote(a.prevActiveFilePath); p != "" {
		if a.shell == nil || a.isFileOpenInAnyPane(p) {
			return p
		}
	}
	return ""
}

func (a *app) attachGalleryTileContextMenu(el ui.Element, tok theme.Tokens, it scicamera.GalleryItem, openViewer func()) {
	rel := a.galleryItemRelPath(it)
	insertRel := strings.TrimSpace(it.PreviewRel)
	if insertRel == "" {
		insertRel = rel
	}
	c := ui.Current()
	kit.ContextMenu(el, tok, func(m *kit.Menu) {
		m.Item("查看原图").Icon(lucide.Maximize2()).OnClick(func() {
			if openViewer != nil {
				openViewer()
			}
		})
		if targetNote := a.activeGalleryInsertTargetPath(); insertRel != "" && targetNote != "" {
			m.Item("插入当前笔记").Icon(lucide.FilePlus()).OnClick(func() {
				if a.labGallery != nil {
					a.labGallery.tabPath = targetNote
					a.labGallery.lightboxOpen = false
					a.labGallery.open = false
				}
				a.routeArchivedPhotoIntoDoc(insertRel, it.RawAbs, it.LabPhotoID)
				a.invalidateUI()
			})
		}
		m.Item("定位到文件").Icon(lucide.FolderSearch()).Disabled(rel == "" || a.shell == nil).OnClick(func() {
			a.revealGalleryItemInTree(it)
		})
		m.Item("复制相对路径").Icon(lucide.Copy()).Disabled(rel == "").OnClick(func() {
			if rel == "" {
				return
			}
			if cur := ui.Current(); cur != nil {
				cur.WriteClipboard(rel)
			} else if c != nil {
				c.WriteClipboard(rel)
			}
			a.pushLabGalleryToast(kit.Toast{Tone: kit.ToastInfo, Message: "已复制路径", Duration: 3 * time.Second})
			a.invalidateUI()
		})
		m.Item("发给 AsterNous 分析").Icon(lucide.Sparkles()).Disabled(rel == "" || a.shell == nil).OnClick(func() {
			if a.shell != nil && rel != "" {
				meta := ""
				if a.labGallery != nil {
					meta = labPhotoMetaSummary(a.labGallery, it)
				}
				if h, err := nousadapter.BuildNousAssetHandoffWithSurface(nousadapter.NousHandoffFile, rel, meta, "gallery"); err == nil {
					a.shell.SendFileToNous(h.RelPath)
				}
			}
		})
		m.Separator()
		m.Item("导出原片").Icon(lucide.Download()).OnClick(func() {
			a.exportGallerySingleItem(it)
		})
	})
}

func (a *app) renderLabGalleryOverlay() {
	g := a.labGallery
	if g == nil {
		return
	}
	isMobile := a.shell == nil || a.shell.PeekMobileLayout()
	overlayMode := g.open && (isMobile || g.fromCamera || g.pickerMode)
	if overlayMode {
		a.renderLabGalleryContent(true)
	}
	if g.lightboxOpen && (overlayMode || a.isGalleryTabActive()) {
		if g.dirty {
			a.refreshLabGallery()
		}
		a.renderLabGalleryLightbox(g)
	}
}

func (a *app) renderLabGalleryContent(asOverlay bool) {
	c := ui.Current()
	g := a.ensureLabGallery()
	if g == nil {
		return
	}
	if asOverlay && !g.open {
		return
	}
	if g.dirty {
		a.refreshLabGallery()
	}

	now := time.Now()
	if g.resetExpiredMorphs(now) && c != nil {
		c.After(150*time.Millisecond, func() { a.invalidateUI() })
	}

	activeBucket := g.activeBucket()
	isBooth := activeBucket == scicamera.BucketBooth

	// Native gallery aesthetic (Apple Photos / Obsidian): both Darkroom and Photo Booth
	// follow the active host theme (light paper / dark / 630nm) seamlessly — zero clashing
	// black rectangle inside light paper! Only when opened directly from the dark SciCamera
	// shutter (asOverlay && g.fromCamera && !isBooth) do we keep dark tokens to avoid a
	// blinding white flash in a dark microscope room; full-screen Lightbox still dims on click.
	hostTheme := ui.Untrack(c.Theme)
	hostTok := theme.GetTokens(hostTheme)
	darkTok := theme.DarkTokens()
	useDarkChrome := asOverlay && g.fromCamera && !isBooth
	var (
		tok        theme.Tokens
		canvasBg   style.Color
		surfaceBg  style.Color
		elevatedBg style.Color
		borderCol  style.Color
		textCol    style.Color
		mutedCol   style.Color
		overlayTh  *ui.Theme
	)
	if !useDarkChrome {
		tok = hostTok
		canvasBg = tok.Surface
		if asOverlay {
			canvasBg = tok.Canvas
		}
		surfaceBg = tok.Surface
		elevatedBg = tok.Elevated
		borderCol = tok.BorderSubtle
		textCol = tok.Text
		mutedCol = tok.TextMuted
		overlayTh = hostTheme
	} else {
		tok = darkTok
		canvasBg = tok.DarkroomCanvas
		surfaceBg = tok.DarkroomSurface
		elevatedBg = tok.DarkroomElevated
		borderCol = tok.DarkroomBorder
		textCol = tok.DarkroomText
		mutedCol = tok.DarkroomMuted
		overlayTh = theme.DarkTheme()
	}

	mobileLayout := !asOverlay && a.shell != nil && a.shell.PeekMobileLayout()
	var safeTop, safeRight, safeBottom, safeLeft float32
	if asOverlay {
		ins := c.SafeArea().Peek()
		safeTop, safeRight, safeBottom, safeLeft = ins.Top, ins.Right, ins.Bottom, ins.Left
	}
	topClearance := safeTop + float32(tok.Spacing8)
	bottomClearance := safeBottom + float32(tok.Spacing24)
	if mobileLayout && a.shell != nil {
		if r := a.shell.MobileTopReserve() + float32(tok.Spacing8); r > topClearance {
			topClearance = r
		}
		if r := a.shell.MobileBottomReserve() + float32(tok.Spacing24); r > bottomClearance {
			bottomClearance = r
		}
	}
	vw := c.Size().Peek().Width
	isCompact := mobileLayout || (vw > 0 && vw < 680) || (asOverlay && vw == 0)
	cols := 4
	if isCompact {
		cols = 3
	}

	bucketItems := make([]scicamera.GalleryItem, 0, len(g.items))
	for i := range g.items {
		it := &g.items[i]
		if it.EffectiveBucket() == activeBucket {
			bucketItems = append(bucketItems, *it)
		}
	}

	// Collect distinct project folders in the active bucket for 1-click project filtering.
	projSeen := map[string]bool{}
	projectFolders := make([]string, 0, 8)
	for _, it := range bucketItems {
		if pf := labItemProjectFolder(it); pf != "" && !projSeen[pf] {
			projSeen[pf] = true
			projectFolders = append(projectFolders, pf)
		}
	}
	sort.Strings(projectFolders)
	if g.projectFilter != "" && !projSeen[g.projectFilter] {
		g.projectFilter = ""
	}
	filteredItems := bucketItems
	if g.projectFilter != "" {
		filteredItems = make([]scicamera.GalleryItem, 0, len(bucketItems))
		for _, it := range bucketItems {
			if labItemProjectFolder(it) == g.projectFilter {
				filteredItems = append(filteredItems, it)
			}
		}
	}

	// Build Apple Photos-style date/experiment contact-sheet batches for Darkroom.
	type labBatchSection struct {
		ID       string
		BatchID  string
		Title    string
		Stacks   []scicamera.SampleStack
		RawItems []scicamera.GalleryItem
		RawFiles []string
	}
	var batches []labBatchSection
	if !isBooth {
		batchIndex := map[string]int{}
		for _, it := range filteredItems {
			dateYMD := labPhotoDateYMD(it)
			batchID := strings.TrimSpace(it.Meta.Experiment.BatchID)
			expID := strings.TrimSpace(it.Meta.Experiment.ExperimentID)
			groupLabel := batchID
			if expID != "" {
				groupLabel = expID
			}
			if groupLabel == "" {
				groupLabel = "未分组"
			}
			bKey := dateYMD + "|" + groupLabel
			idx, exists := batchIndex[bKey]
			if !exists {
				idx = len(batches)
				batchIndex[bKey] = idx
				batches = append(batches, labBatchSection{
					ID:      bKey,
					BatchID: groupLabel,
					Title:   dateYMD + " · " + groupLabel,
				})
			}
			if it.RawAbs != "" {
				batches[idx].RawFiles = append(batches[idx].RawFiles, it.RawAbs)
			} else if it.PreviewAbs != "" {
				batches[idx].RawFiles = append(batches[idx].RawFiles, it.PreviewAbs)
			}
			batches[idx].RawItems = append(batches[idx].RawItems, it)
		}
		for i := range batches {
			batches[i].Stacks = scicamera.BuildSampleStacks(batches[i].RawItems)
		}
	}

	renderBucketSwitch := func() {
		segPadH := float32(tok.Spacing12)
		if isCompact {
			segPadH = float32(tok.Spacing8)
		}
		ui.Row().Key("gal-bucket-switch").
			Style(
				style.Padding(float32(tok.Spacing4)*0.5),
				style.Radius(float32(tok.PillRadius)),
				style.Background(canvasBg),
				style.BorderWidth(1),
				style.BorderColor(borderCol),
				style.Align(style.Center),
				style.Gap(float32(tok.Spacing4)*0.5),
				style.NoShrink(true),
			).Children(func() {
			for _, bp := range []struct {
				id  string
				lbl string
			}{
				{scicamera.BucketDarkroom, "暗房"},
				{scicamera.BucketBooth, "随手拍"},
			} {
				bp := bp
				isAct := activeBucket == bp.id
				bg, fg := style.Transparent, mutedCol
				if isAct {
					bg, fg = elevatedBg, textCol
				}
				b := ui.ButtonBase().Key("gal-bucket-"+bp.id).
					Style(
						style.Height(float32(tok.Spacing24)),
						style.Padding(0, segPadH),
						style.Radius(float32(tok.PillRadius)),
						style.Background(bg),
						style.Align(style.Center),
						style.Justify(style.Center),
					).
					Label("切换 " + bp.lbl).
					OnClick(func() {
						g.bucket = bp.id
						g.expandedStackKey = ""
						g.compareMode = false
						g.tagDrawerOpen = false
						mygo.Haptics.Selection()
						a.invalidateUI()
					})
				b.Children(func() {
					ui.Text(bp.lbl).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.FontWeight(style.Medium),
						style.TextColor(fg),
						style.SingleLine(true),
					)
				})
			}
		})
	}

	headerTitle := "科研图库"
	headerCount := fmt.Sprintf("%d", len(filteredItems))
	if asOverlay && g.pickerMode {
		headerTitle = "选择图片"
		headerCount = fmt.Sprintf("%d", len(filteredItems))
	}

	renderBody := func() {
		stageAttrs := []style.Attr{
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.Background(canvasBg),
		}
		if asOverlay {
			stageAttrs = append(stageAttrs, theme.DarkroomLightboxTransition())
		}
		stage := ui.Column().Key("lab-gallery-stage").Style(stageAttrs...)
		stage.Children(func() {
			// Minimal Top Bar: Title + count | [暗房 | 随手拍] | + 导入 / 导出 (/ 关闭 in overlay)
			hdrPadH := float32(tok.Spacing16)
			hdrGap := float32(tok.Spacing8)
			if isCompact {
				hdrPadH = float32(tok.Spacing12)
				hdrGap = float32(tok.Spacing4)
			}
			ui.Row().Key("gal-header").Style(
				style.Width(style.Fill),
				style.Padding(topClearance, safeRight+hdrPadH, float32(tok.Spacing8), safeLeft+hdrPadH),
				style.Align(style.Center),
				style.Gap(hdrGap),
				style.Background(surfaceBg),
			).Children(func() {
				// Left cluster
				ui.Row().Style(style.Align(style.Center), style.Gap(hdrGap), style.NoShrink(true)).Children(func() {
					if asOverlay && g.fromCamera {
						backBtn := ui.ButtonBase().Key("gal-back-cam").
							Style(style.Height(float32(tok.ButtonHeight)), style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(style.Transparent), style.Hover(style.Background(elevatedBg)), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).
							Label("返回拍摄").
							OnClick(func() {
								mygo.Haptics.Selection()
								a.closeLabGalleryState(false)
								a.invalidateUI()
							})
						theme.ApplyTactilePress(backBtn)
						backBtn.Children(func() {
							ui.Icon(lucide.ChevronLeft()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(textCol))
							if !isCompact {
								ui.Text("拍摄").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(textCol), style.SingleLine(true))
							}
						})
					}
					ui.Text(headerTitle).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(textCol), style.SingleLine(true))
					ui.Text(headerCount).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(mutedCol), style.FontFeatures("tnum"), style.SingleLine(true)).ContentTransition(theme.NumericRoll(false))
				})

				ui.Spacer()
				// Center dual-view segmented switch
				renderBucketSwitch()
				ui.Spacer()

				// Right minimal actions: + 导入 | 导出 (| 关闭 in overlay)
				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)), style.NoShrink(true)).Children(func() {
					if !g.fromCamera && !g.pickerMode {
						pickAttrs := []style.Attr{
							style.Height(float32(tok.ButtonHeight)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(style.Transparent),
							style.Hover(style.Background(elevatedBg)),
							style.Align(style.Center),
							style.Justify(style.Center),
						}
						if isCompact {
							pickAttrs = append(pickAttrs, style.Width(float32(tok.ButtonHeight)))
						} else {
							pickAttrs = append(pickAttrs, style.Padding(0, float32(tok.Spacing8)), style.Gap(float32(tok.Spacing4)))
						}
						pickBtn := ui.ButtonBase().Key("gal-import-album").
							Style(pickAttrs...).
							Label("导入").
							OnClick(func() {
								a.pickFromAlbumInLabGallery()
								a.invalidateUI()
							})
						theme.ApplyTactilePress(pickBtn)
						pickBtn.Children(func() {
							ui.Icon(lucide.Plus()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(textCol))
							if !isCompact {
								ui.Text("导入").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(textCol), style.SingleLine(true))
							}
						})
					}
					if len(filteredItems) > 0 && !g.pickerMode {
						if isCompact {
							expBtn := ui.ButtonBase().Key("gal-export-all").
								Style(style.Width(float32(tok.ButtonHeight)), style.Height(float32(tok.ButtonHeight)), style.Radius(float32(tok.ControlRadius)), style.Background(style.Transparent), style.Hover(style.Background(elevatedBg)), style.Align(style.Center), style.Justify(style.Center)).
								Label("导出").
								OnClick(func() {
									var allRaw []string
									for _, it := range filteredItems {
										if it.RawAbs != "" {
											allRaw = append(allRaw, it.RawAbs)
										} else if it.PreviewAbs != "" {
											allRaw = append(allRaw, it.PreviewAbs)
										}
									}
									a.exportLabFilesWithFeedback(allRaw, "AsterLab 科研原片导出", &g.exportAllMorph)
								})
							theme.ApplyTactilePress(expBtn)
							expBtn.Children(func() {
								ui.Icon(lucide.Download()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(mutedCol))
							})
						} else {
							kit.MorphActionButton(tok, &g.exportAllMorph, kit.MorphActionOptions{
								Key:       "gal-export-all",
								IdleLabel: "导出",
								BusyLabel: "导出中…",
								DoneLabel: "已导出",
								IdleIcon:  lucide.Download(),
								OnClick: func() {
									var allRaw []string
									for _, it := range filteredItems {
										if it.RawAbs != "" {
											allRaw = append(allRaw, it.RawAbs)
										} else if it.PreviewAbs != "" {
											allRaw = append(allRaw, it.PreviewAbs)
										}
									}
									a.exportLabFilesWithFeedback(allRaw, "AsterLab 科研原片导出", &g.exportAllMorph)
								},
							})
						}
					}
					if asOverlay {
						closeLabel := "关闭"
						if g.pickerMode {
							closeLabel = "取消"
						} else if g.fromCamera {
							closeLabel = "完成"
						}
						clsBtn := ui.ButtonBase().Key("gal-close").
							Style(
								style.Height(float32(tok.ButtonHeight)),
								style.MinWidth(float32(tok.Spacing32)),
								style.Padding(0, float32(tok.Spacing8)),
								style.Radius(float32(tok.ControlRadius)),
								style.Background(style.Transparent),
								style.Hover(style.Background(elevatedBg)),
								style.Align(style.Center),
								style.Justify(style.Center),
								style.NoShrink(true),
							).
							Label(closeLabel).
							OnClick(func() {
								mygo.Haptics.Selection()
								a.closeLabGalleryState(g.fromCamera)
							})
						theme.ApplyTactilePress(clsBtn)
						clsBtn.Children(func() {
							ui.Text(closeLabel).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(mutedCol), style.SingleLine(true))
						})
					}
				})
			})
			if len(projectFolders) > 0 {
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(borderCol))
				ui.ScrollView().Key("gal-project-filter-strip").
					Style(
						style.Direction(style.Horizontal),
						style.Overflow(style.ScrollX),
						style.Width(style.Fill),
						style.Background(surfaceBg),
					).
					Scrollbars(false).
					Children(func() {
						ui.Row().Style(
							style.Padding(float32(tok.Spacing4), safeRight+float32(tok.Spacing16), float32(tok.Spacing4), safeLeft+float32(tok.Spacing16)),
							style.Align(style.Center),
							style.Gap(float32(tok.Spacing4)),
						).Children(func() {
							renderProjectPill := func(key, value, label string) {
								active := g.projectFilter == value
								bg, fg, bd := style.Transparent, mutedCol, style.Transparent
								fw := style.Regular
								if active {
									bg, fg, bd = elevatedBg, textCol, borderCol
									fw = style.Semibold
								}
								btn := ui.ButtonBase().Key("gal-proj-"+key).
									Style(
										style.Height(float32(tok.Spacing24)),
										style.Padding(0, float32(tok.Spacing8)),
										style.Radius(float32(tok.PillRadius)),
										style.Background(bg),
										style.BorderWidth(1),
										style.BorderColor(bd),
										style.Hover(style.Background(elevatedBg)),
										style.Align(style.Center),
										style.Justify(style.Center),
										style.NoShrink(true),
									).
									Label("筛选课题 " + label).
									OnClick(func() {
										if g.projectFilter != value {
											g.projectFilter = value
											g.expandedStackKey = ""
											mygo.Haptics.Selection()
											a.invalidateUI()
										}
									})
								btn.Children(func() {
									ui.Text(label).Style(
										style.FontSize(float32(tok.TextMeta)),
										style.FontWeight(fw),
										style.TextColor(fg),
										style.SingleLine(true),
									)
								})
							}
							renderProjectPill("all", "", "全部")
							for _, pf := range projectFolders {
								renderProjectPill(pf, pf, pf)
							}
						})
					})
			}
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(borderCol))

			// Scrollable Gallery Body (8px card grid with crisp filename captions)
			tileGap := float32(tok.Spacing8)
			ui.ScrollView().Key("gal-body-scroll").Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.Background(canvasBg)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing16), safeRight+float32(tok.Spacing16), bottomClearance, safeLeft+float32(tok.Spacing16)), style.Background(canvasBg)).Children(func() {
					if isBooth {
						if len(filteredItems) == 0 {
							kit.EmptyStateCard(tok, kit.EmptyStateProps{
								Icon:        lucide.Images(),
								Title:       "随手拍暂无图片",
								Hint:        "日常记录或正文拖入的图片将在此显示。",
								ActionLabel: "切回暗房",
								OnAction: func() {
									g.bucket = scicamera.BucketDarkroom
									mygo.Haptics.Selection()
									a.invalidateUI()
								},
							})
							return
						}
						ui.Box().Key("booth-grid").Style(style.Width(style.Fill), style.Columns(style.Repeat(cols, style.Fr(1))), style.Gap(tileGap)).Children(func() {
							for _, it := range filteredItems {
								it := it
								tileHover := ui.NewSignal(false)
								imgSrc := g.cachedThumb(it.PreviewAbs)
								tileBg := elevatedBg
								captionName := labItemDisplayFilename(it)
								openBoothItem := func() {
									if asOverlay && g.pickerMode {
										mygo.Haptics.Selection()
										a.commitLabGalleryPickerSelection(it)
										return
									}
									g.selectedID = it.LabPhotoID
									g.lightboxState = kit.DarkroomLightboxState{Zoom: 1.0}
									g.compareMode = false
									g.tagDrawerOpen = false
									g.lightboxOpen = true
									if a.shell != nil {
										a.shell.SyncNousContext()
									}
									mygo.Haptics.Selection()
									a.invalidateUI()
								}
								wrap := ui.Box().Key("cs-wrap-"+it.LabPhotoID).
									Style(
										style.Width(style.Fill),
										style.Overflow(style.Clip),
										style.Radius(float32(tok.ControlRadius)),
										style.Background(surfaceBg),
										style.BorderWidth(1),
										style.BorderColor(borderCol),
									).
									OnHover(func(in bool) { tileHover.Set(in) })
								wrap.Children(func() {
									ui.Column().Style(style.Width(style.Fill), style.Gap(0)).Children(func() {
										tile := ui.ButtonBase().Key("cs-tile-"+it.LabPhotoID).
											Style(style.Width(style.Fill), style.AspectRatio(1), style.Padding(0), style.Overflow(style.Clip), style.Background(tileBg), style.Pressed(style.Opacity(0.86))).
											Label(it.LabPhotoID)
										tile.Style(theme.ContactSheetCardTransition())
										tile.Children(func() {
											if imgSrc != nil {
												ui.Image(func() ui.ImageSource { return imgSrc }).Fit(ui.Cover).Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0))
											} else {
												ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
													ui.Icon(lucide.Image()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(mutedCol))
												})
											}
										})
										tile.OnClick(openBoothItem)
										a.attachGalleryTileContextMenu(tile, tok, it, openBoothItem)

										ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(borderCol))
										capBtn := ui.ButtonBase().Key("cs-cap-"+it.LabPhotoID).
											Style(
												style.Width(style.Fill),
												style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
												style.Background(surfaceBg),
												style.Hover(style.Background(elevatedBg)),
												style.Align(style.Center),
											).
											Label("查看 " + captionName).
											OnClick(openBoothItem)
										a.attachGalleryTileContextMenu(capBtn, tok, it, openBoothItem)
										capBtn.Children(func() {
											ui.Text(captionName).Style(
												style.FontSize(float32(tok.TextMeta)),
												style.TextColor(textCol),
												style.SingleLine(true),
												style.Ellipsis("…"),
												style.Grow(1),
												style.MinWidth(0),
											).TooltipTruncated()
										})
									})

									if !(asOverlay && g.pickerMode) {
										ui.Show(tileHover.Get, func() {
											actionWrap := ui.Box().Style(
												style.Position(style.Absolute),
												style.Top(float32(tok.Spacing4)),
												style.Right(float32(tok.Spacing4)),
											)
											actionWrap.Children(func() {
												mvBtn := ui.ButtonBase().Key("cs-mv-"+it.LabPhotoID).
													Style(
														style.Height(float32(tok.Spacing24)),
														style.Padding(0, float32(tok.Spacing8)),
														style.Radius(float32(tok.PillRadius)),
														style.Background(surfaceBg.Alpha(0.92)),
														style.BorderWidth(1),
														style.BorderColor(borderCol),
														style.Align(style.Center),
														style.Gap(float32(tok.Spacing4)*0.5),
													).
													Label("升入暗房").
													OnClick(func() {
														a.setLabPhotoBucket(it, scicamera.BucketDarkroom)
													})
												mvBtn.Children(func() {
													ui.Icon(lucide.ArrowRight()).Style(style.Width(float32(tok.Spacing12)), style.Height(float32(tok.Spacing12)), style.TextColor(textCol))
													ui.Text("升入暗房").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(textCol), style.SingleLine(true))
												})
											})
										})
									}
								})
							}
						})
						return
					}

					// Darkroom view (Apple Photos-style clean grouped contact sheet)
					if len(batches) == 0 {
						emptyProps := kit.EmptyStateProps{
							Icon:  lucide.Images(),
							Title: "暂无科研原片",
							Hint:  "拍摄或导入后自动按实验批次分组。",
						}
						if asOverlay && g.fromCamera {
							emptyProps.ActionLabel = "返回拍摄"
							emptyProps.OnAction = func() {
								mygo.Haptics.Selection()
								a.closeLabGalleryState(false)
							}
						}
						kit.EmptyStateCard(tok, emptyProps)
						return
					}

					ui.Column().Key("gal-batches-col").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing24))).Children(func() {
						for _, batch := range batches {
							batch := batch
							var expandedStack *scicamera.SampleStack
							for si := range batch.Stacks {
								if batch.Stacks[si].Key == g.expandedStackKey && len(batch.Stacks[si].Items) > 1 {
									expandedStack = &batch.Stacks[si]
									break
								}
							}
							ui.Column().Key("cs-batch-"+batch.ID).Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
									ui.Text(batch.Title).Style(
										style.FontSize(float32(tok.TextData)),
										style.FontWeight(style.Semibold),
										style.FontFeatures("tnum"),
										style.TextColor(textCol),
										style.SingleLine(true),
										style.Ellipsis("…"),
										style.Shrink(1),
										style.MinWidth(0),
									).TooltipTruncated()
									ui.Textf("%d 组", len(batch.Stacks)).Style(
										style.FontSize(float32(tok.TextMeta)),
										style.FontFeatures("tnum"),
										style.TextColor(mutedCol),
										style.SingleLine(true),
										style.NoShrink(true),
									).ContentTransition(theme.NumericRoll(false))
									ui.Spacer()
									if !(asOverlay && g.pickerMode) {
										expBatch := ui.ButtonBase().Key("cs-act-"+batch.ID).
											Style(
												style.Height(float32(tok.Spacing24)),
												style.Padding(0, float32(tok.Spacing8)),
												style.Radius(float32(tok.ControlRadius)),
												style.Background(style.Transparent),
												style.Hover(style.Background(elevatedBg)),
												style.Align(style.Center),
												style.NoShrink(true),
											).
											Label("导出本批").
											OnClick(func() {
												batchMorph := g.batchMorphState(batch.ID)
												a.exportLabFilesWithFeedback(batch.RawFiles, batch.BatchID, batchMorph)
											})
										expBatch.Children(func() {
											ui.Text("导出本批").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(mutedCol), style.SingleLine(true))
										})
									}
								})

								darkroomTileGap := float32(tok.Spacing8)
								ui.Box().Key("cs-grid-"+batch.ID).Style(style.Width(style.Fill), style.Columns(style.Repeat(cols, style.Fr(1))), style.Gap(darkroomTileGap)).Children(func() {
									for idx, stack := range batch.Stacks {
										stack := stack
										cov := stack.Cover
										isBurst := len(stack.Items) > 1
										isPicked := strings.TrimSpace(cov.Meta.Experiment.PickStatus) == scicamera.PickStatusPick
										tileHover := ui.NewSignal(false)
										imgSrc := g.cachedThumb(cov.PreviewAbs)
										cardBg := surfaceBg
										thumbBg := elevatedBg
										if useDarkChrome {
											cardBg = tok.DarkroomSurface
											thumbBg = tok.DarkroomElevated
										}
										captionName := labItemDisplayFilename(cov)

										wrap := ui.Box().Key(fmt.Sprintf("cs-wrap-%d-%s", idx, cov.LabPhotoID)).
											Style(
												style.Width(style.Fill),
												style.Overflow(style.Clip),
												style.Radius(float32(tok.ControlRadius)),
												style.Background(cardBg),
												style.BorderWidth(1),
												style.BorderColor(borderCol),
											).
											OnHover(func(in bool) { tileHover.Set(in) })
										wrap.Children(func() {
											tile := ui.ButtonBase().Key(fmt.Sprintf("cs-tile-%d-%s", idx, cov.LabPhotoID)).
												Style(
													style.Width(style.Fill),
													style.Padding(0),
													style.Overflow(style.Clip),
													style.Background(cardBg),
													style.Hover(style.Background(elevatedBg)),
													style.Pressed(style.Opacity(0.86)),
												).
												Label(cov.LabPhotoID)
											tile.Style(theme.ContactSheetCardTransition())
											tile.Children(func() {
												ui.Column().Style(style.Width(style.Fill), style.Gap(0)).Children(func() {
													ui.Box().Style(
														style.Width(style.Fill),
														style.AspectRatio(4.0/3.0),
														style.Overflow(style.Clip),
														style.Background(thumbBg),
													).Children(func() {
														if imgSrc != nil {
															ui.Box().Style(
																style.Width(style.Fill),
																style.Height(style.Fill),
																style.Padding(float32(tok.Spacing4)),
																style.Align(style.Center),
																style.Justify(style.Center),
															).Children(func() {
																ui.Image(func() ui.ImageSource { return imgSrc }).Fit(ui.Contain).Style(style.Width(style.Fill), style.Height(style.Fill))
															})
														} else {
															ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
																ui.Icon(lucide.Image()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(mutedCol))
															})
														}

														// Minimal corner badges ONLY: ★ picked cover & ×N burst count (zero extra text over image)
														if isPicked {
															ui.Row().Style(
																style.Position(style.Absolute),
																style.Top(float32(tok.Spacing4)),
																style.Left(float32(tok.Spacing4)),
																style.Padding(0, float32(tok.Spacing4)),
																style.Radius(tok.InnerControlRadius(tok.Spacing4/2)),
																style.Background(darkTok.DarkroomBadgeBg),
															).IgnoreInput(true).Children(func() {
																ui.Text("★").Style(
																	style.FontSize(float32(tok.TextMeta)),
																	style.TextColor(darkTok.DarkroomText),
																	style.SingleLine(true),
																)
															})
														}
														if isBurst {
															ui.Row().Style(
																style.Position(style.Absolute),
																style.Bottom(float32(tok.Spacing4)),
																style.Right(float32(tok.Spacing4)),
																style.Padding(0, float32(tok.Spacing4)),
																style.Radius(tok.InnerControlRadius(tok.Spacing4/2)),
																style.Background(darkTok.DarkroomBadgeBg),
															).IgnoreInput(true).Children(func() {
																ui.Textf("×%d", len(stack.Items)).Style(
																	style.FontSize(float32(tok.TextMeta)),
																	style.FontFeatures("tnum"),
																	style.TextColor(darkTok.DarkroomText),
																	style.SingleLine(true),
																)
															})
														}
													})

													ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(borderCol))
													ui.Row().Style(
														style.Width(style.Fill),
														style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
														style.Align(style.Center),
														style.Background(cardBg),
													).Children(func() {
														ui.Text(captionName).Style(
															style.FontSize(float32(tok.TextMeta)),
															style.TextColor(textCol),
															style.SingleLine(true),
															style.Ellipsis("…"),
															style.Grow(1),
															style.MinWidth(0),
														).TooltipTruncated()
													})
												})
											})
											openDarkroomViewer := func() {
												g.selectedID = cov.LabPhotoID
												g.lightboxState = kit.DarkroomLightboxState{Zoom: 1.0}
												g.compareMode = false
												g.tagDrawerOpen = false
												g.lightboxOpen = true
												if a.shell != nil {
													a.shell.SyncNousContext()
												}
												mygo.Haptics.Selection()
												a.invalidateUI()
											}
											tile.OnClick(func() {
												if asOverlay && g.pickerMode {
													mygo.Haptics.Selection()
													a.commitLabGalleryPickerSelection(cov)
													return
												}
												if isBurst && g.expandedStackKey != stack.Key {
													g.expandedStackKey = stack.Key
													mygo.Haptics.Selection()
													a.invalidateUI()
													return
												}
												openDarkroomViewer()
											})
											a.attachGalleryTileContextMenu(tile, tok, cov, openDarkroomViewer)

											if !(asOverlay && g.pickerMode) {
												ui.Show(tileHover.Get, func() {
													actionWrap := ui.Box().Style(
														style.Position(style.Absolute),
														style.Top(float32(tok.Spacing4)),
														style.Right(float32(tok.Spacing4)),
													)
													actionWrap.Children(func() {
														mvBtn := ui.ButtonBase().Key("cs-mv-"+cov.LabPhotoID).
															Style(
																style.Height(float32(tok.Spacing24)),
																style.Padding(0, float32(tok.Spacing8)),
																style.Radius(float32(tok.PillRadius)),
																style.Background(surfaceBg.Alpha(0.92)),
																style.BorderWidth(1),
																style.BorderColor(borderCol),
																style.Align(style.Center),
																style.Gap(float32(tok.Spacing4)*0.5),
															).
															Label("退回随手拍").
															OnClick(func() {
																a.setLabPhotoBucket(cov, scicamera.BucketBooth)
															})
														mvBtn.Children(func() {
															ui.Text("退回随手拍").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(textCol), style.SingleLine(true))
														})
													})
												})
											}
										})
									}
								})

								if expandedStack != nil {
									a.renderBurstStackStrip(tok, useDarkChrome, g, *expandedStack)
								}
							})
						}
					})
				})
			})
		})
	}

	if !asOverlay {
		if g.expandedStackKey != "" && !g.lightboxOpen {
			ui.Shortcut(0, ui.KeyEscape, func() {
				g.expandedStackKey = ""
				a.invalidateUI()
			})
		}
		renderBody()
		return
	}

	ui.Overlay(func() {
		root := ui.Themed(overlayTh).Key("lab-gallery-overlay").
			Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(canvasBg)).
			Modal().
			OverlayShortcut(0, ui.KeyEscape, func() {
				if g.lightboxOpen {
					return
				}
				if g.expandedStackKey != "" {
					g.expandedStackKey = ""
					a.invalidateUI()
					return
				}
				mygo.Haptics.Selection()
				a.closeLabGalleryState(false)
				a.invalidateUI()
			})
		root.Children(renderBody)
	})
}

func (a *app) renderLabGalleryLightbox(g *labGalleryState) {
	c := ui.Current()
	lightboxItem := a.labGalleryLightboxItem(g)
	if lightboxItem == nil {
		return
	}
	darkTok := theme.DarkTokens()
	vw := c.Size().Peek().Width
	isCompact := vw == 0 || vw < 680
	maxCaptionFileRunes := 44
	if isCompact {
		maxCaptionFileRunes = 28
	}
	closeGallery := a.closeLabGalleryState
	{
		it := *lightboxItem
		curStack := findStackForPhoto(g.items, it.LabPhotoID)
		inBurst := curStack != nil && len(curStack.Items) >= 2
		if !inBurst {
			g.compareMode = false
		}

		captionFile := labItemDisplayFilename(it)
		caption := kit.MiddleTruncate(captionFile, maxCaptionFileRunes)
		if roleLbl := scicamera.RoleLabel(it.Meta.Experiment.FrameRole); roleLbl != "" {
			caption += " · " + roleLbl
		}
		if inBurst {
			idx := 0
			for si, s := range curStack.Items {
				if s.LabPhotoID == it.LabPhotoID {
					idx = si + 1
					break
				}
			}
			caption += fmt.Sprintf(" · %d/%d", idx, len(curStack.Items))
		}
		if g.invertPreview {
			caption += " · 反色预览"
		}

		metaSummary := labPhotoMetaSummary(g, it)

		exportLabel := "导出原片"
		if it.HasRaw {
			exportLabel = "导出原片 (.DNG)"
		}

		actions := make([]kit.DarkroomLightboxAction, 0, 4)
		if g.pickerMode && it.PreviewRel != "" {
			actions = append(actions, kit.DarkroomLightboxAction{
				ID:      "pick-for-figure",
				Label:   "选用此图",
				Icon:    lucide.Check(),
				Primary: true,
				OnClick: func() {
					a.commitLabGalleryPickerSelection(it)
				},
			})
		} else if it.PreviewRel != "" {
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
		if !g.pickerMode && a.shell != nil && a.galleryItemRelPath(it) != "" {
			actions = append(actions, kit.DarkroomLightboxAction{
				ID:    "reveal-file",
				Label: "定位到文件",
				Icon:  lucide.FolderSearch(),
				OnClick: func() {
					a.revealGalleryItemInTree(it)
				},
			})
		}
		actions = append(actions,
			kit.DarkroomLightboxAction{
				ID:    "export",
				Label: exportLabel,
				Icon:  lucide.Download(),
				OnClick: func() {
					a.exportGallerySingleItem(it)
				},
			},
			kit.DarkroomLightboxAction{
				ID:    "ghost",
				Label: "叠影参考",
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

		// Practical non-destructive bottom-bar toggle tools (zero clutter over the image)
		tools := make([]kit.DarkroomLightboxAction, 0, 3)
		if inBurst {
			tools = append(tools, kit.DarkroomLightboxAction{
				ID:     "ab-compare",
				Label:  "A/B 对比",
				Icon:   lucide.Columns2(),
				Active: g.compareMode,
				OnClick: func() {
					next := !g.compareMode
					g.compareMode = next
					if next && curStack != nil && it.LabPhotoID == curStack.Cover.LabPhotoID {
						for _, sib := range curStack.Items {
							if sib.LabPhotoID != curStack.Cover.LabPhotoID {
								g.selectedID = sib.LabPhotoID
								break
							}
						}
					}
					mygo.Haptics.Selection()
					a.invalidateUI()
				},
			})
		}
		tools = append(tools,
			kit.DarkroomLightboxAction{
				ID:     "gel-invert",
				Label:  "胶图反色",
				Icon:   lucide.Contrast(),
				Active: g.invertPreview,
				OnClick: func() {
					g.invertPreview = !g.invertPreview
					mygo.Haptics.Selection()
					a.invalidateUI()
				},
			},
			kit.DarkroomLightboxAction{
				ID:     "role-drawer",
				Label:  "标签",
				Icon:   lucide.Tag(),
				Active: g.tagDrawerOpen,
				OnClick: func() {
					g.tagDrawerOpen = !g.tagDrawerOpen
					mygo.Haptics.Selection()
					a.invalidateUI()
				},
			},
		)

		// Keyboard frame navigation & pick best: cycle burst frames when inside a burst stack,
		// otherwise cycle through all photos in the active gallery bucket & project filter.
		var onPrev, onNext, onSpace func()
		if inBurst {
			st := *curStack
			curIdx := 0
			for si, s := range st.Items {
				if s.LabPhotoID == it.LabPhotoID {
					curIdx = si
					break
				}
			}
			n := len(st.Items)
			onPrev = func() {
				g.selectedID = st.Items[(curIdx-1+n)%n].LabPhotoID
				if a.shell != nil {
					a.shell.SyncNousContext()
				}
				mygo.Haptics.Selection()
				a.invalidateUI()
			}
			onNext = func() {
				g.selectedID = st.Items[(curIdx+1)%n].LabPhotoID
				if a.shell != nil {
					a.shell.SyncNousContext()
				}
				mygo.Haptics.Selection()
				a.invalidateUI()
			}
			onSpace = func() {
				if !g.pickerMode {
					a.pickStackBest(st, it.LabPhotoID)
				}
			}
		} else {
			activeBucket := g.activeBucket()
			navItems := make([]scicamera.GalleryItem, 0, len(g.items))
			for _, cand := range g.items {
				if cand.EffectiveBucket() == activeBucket {
					if g.projectFilter != "" && labItemProjectFolder(cand) != g.projectFilter {
						continue
					}
					navItems = append(navItems, cand)
				}
			}
			if len(navItems) >= 2 {
				curIdx := 0
				for ni, cand := range navItems {
					if cand.LabPhotoID == it.LabPhotoID {
						curIdx = ni
						break
					}
				}
				n := len(navItems)
				onPrev = func() {
					g.selectedID = navItems[(curIdx-1+n)%n].LabPhotoID
					g.compareMode = false
					g.lightboxState.Zoom = 1.0
					if a.shell != nil {
						a.shell.SyncNousContext()
					}
					mygo.Haptics.Selection()
					a.invalidateUI()
				}
				onNext = func() {
					g.selectedID = navItems[(curIdx+1)%n].LabPhotoID
					g.compareMode = false
					g.lightboxState.Zoom = 1.0
					if a.shell != nil {
						a.shell.SyncNousContext()
					}
					mygo.Haptics.Selection()
					a.invalidateUI()
				}
			}
		}

		// Side-by-side A/B compare image renderer when active inside a burst stack
		var renderImage func(zoom float32)
		if g.compareMode && inBurst {
			st := *curStack
			cov := st.Cover
			cand := it
			sz := c.Size().Peek()
			availW := float32(900)
			availH := float32(520)
			if sz.Width > 0 {
				availW = sz.Width - float32(darkTok.Spacing32)*2
			}
			if sz.Height > 0 {
				availH = sz.Height * 0.62
			}
			paneW := (availW - float32(darkTok.Spacing12)) * 0.5
			if paneW < 140 {
				paneW = 140
			}
			renderImage = func(zoom float32) {
				renderComparePane := func(paneKey string, shot scicamera.GalleryItem, heading string, isCand bool) {
					isCover := shot.LabPhotoID == cov.LabPhotoID
					isRej := strings.TrimSpace(shot.Meta.Experiment.PickStatus) == scicamera.PickStatusRejected
					stats := fmt.Sprintf("清晰度 %.0f · 过曝 %.1f%%", shot.Meta.Calibration.BlurLaplacianScore, shot.Meta.Calibration.HighlightClippedPct)
					ui.Column().Key(paneKey).Style(
						style.Width(paneW),
						style.Align(style.Center),
						style.Gap(float32(darkTok.Spacing8)),
					).Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(darkTok.Spacing8))).Children(func() {
							ui.Text(heading).Style(style.FontSize(float32(darkTok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(darkTok.DarkroomText), style.SingleLine(true))
							ui.Spacer()
							ui.Text(stats).Style(style.FontSize(float32(darkTok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(darkTok.DarkroomMuted), style.SingleLine(true))
						})
						ui.Box().Style(
							style.Width(paneW),
							style.Height(availH),
							style.Radius(float32(darkTok.ControlRadius)),
							style.Background(darkTok.DarkroomSurface),
							style.Overflow(style.Clip),
							style.Align(style.Center),
							style.Justify(style.Center),
						).Children(func() {
							if src := g.previewImage(shot.PreviewAbs); src != nil {
								op := float32(1.0)
								if isRej {
									op = 0.45
								}
								ui.Image(func() ui.ImageSource { return src }).Fit(ui.Contain).Style(
									style.Width(paneW*zoom),
									style.Height(availH*zoom),
									style.Opacity(op),
								)
							} else {
								ui.Icon(lucide.Image()).Style(style.Width(float32(darkTok.IconLg)), style.Height(float32(darkTok.IconLg)), style.TextColor(darkTok.DarkroomMuted))
							}
						})
						if isCand && !g.pickerMode {
							ui.Row().Style(style.Gap(float32(darkTok.Spacing8)), style.Align(style.Center)).Children(func() {
								if !isCover && !isRej {
									pickBtn := ui.ButtonBase().Key("ab-pick-best").
										Style(
											style.Height(float32(darkTok.Spacing24)),
											style.Padding(0, float32(darkTok.Spacing12)),
											style.Radius(float32(darkTok.PillRadius)),
											style.Background(darkTok.DarkroomText),
											style.Align(style.Center),
										).
										Label("设为最佳").
										OnClick(func() {
											a.pickStackBest(st, shot.LabPhotoID)
										})
									pickBtn.Children(func() {
										ui.Text("设为最佳").Style(style.FontSize(float32(darkTok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(darkTok.DarkroomCanvas), style.SingleLine(true))
									})
								}
								rejLbl := "排除废片"
								if isRej {
									rejLbl = "恢复"
								}
								rejBtn := ui.ButtonBase().Key("ab-toggle-rej").
									Style(
										style.Height(float32(darkTok.Spacing24)),
										style.Padding(0, float32(darkTok.Spacing12)),
										style.Radius(float32(darkTok.PillRadius)),
										style.Background(darkTok.DarkroomElevated),
										style.BorderWidth(1),
										style.BorderColor(darkTok.DarkroomBorder),
										style.Align(style.Center),
									).
									Label(rejLbl).
									OnClick(func() {
										a.toggleShotRejected(shot)
									})
								rejBtn.Children(func() {
									ui.Text(rejLbl).Style(style.FontSize(float32(darkTok.TextMeta)), style.TextColor(darkTok.DarkroomMuted), style.SingleLine(true))
								})
							})
						}
					})
				}
				candHeading := "当前候选"
				if cand.LabPhotoID == cov.LabPhotoID {
					candHeading = "当前最佳 ★"
				}
				ui.Row().Key("ab-compare-stage").Style(
					style.Align(style.Start),
					style.Justify(style.Center),
					style.Gap(float32(darkTok.Spacing12)),
				).Children(func() {
					renderComparePane("ab-pane-best", cov, "当前最佳 ★", false)
					renderComparePane("ab-pane-cand", cand, candHeading, true)
				})
			}
		}

		// Secondary role/bucket annotation drawer — hidden by default inside bottom strip, never obstructs image
		var roleDrawer func()
		if g.tagDrawerOpen {
			roleDrawer = func() {
				ui.Row().Key("lab-gallery-role-strip").
					Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(darkTok.Spacing8))).Children(func() {
					ui.Text("用途").Style(style.FontSize(float32(darkTok.TextMeta)), style.TextColor(darkTok.DarkroomMuted), style.SingleLine(true))
					for _, rp := range []struct{ id, lbl string }{
						{scicamera.RoleSample, "样本"},
						{scicamera.RoleWBRef, "灰卡"},
						{scicamera.RoleFlat, "平场"},
						{scicamera.RoleScaleRef, "标尺"},
					} {
						rp := rp
						bg, fg := darkTok.DarkroomElevated, darkTok.DarkroomMuted
						if it.Meta.Experiment.FrameRole == rp.id {
							bg, fg = darkTok.DarkroomText, darkTok.DarkroomCanvas
						}
						tb := ui.ButtonBase().Key("gal-tag-"+rp.id).
							Style(style.Height(float32(darkTok.Spacing24)), style.Padding(0, float32(darkTok.Spacing8)), style.Radius(float32(darkTok.PillRadius)), style.Background(bg), style.Align(style.Center), style.Justify(style.Center)).
							Label("标注 " + rp.lbl).
							OnClick(func() {
								prevRole := it.Meta.Experiment.FrameRole
								it.Meta.Experiment.FrameRole = rp.id
								if err := a.saveGalleryItemMeta(it); err == nil {
									g.dirty = true
									a.refreshLabGallery()
									if prevRole != rp.id {
										capturedItem := it
										a.pushLabGalleryToast(kit.Toast{
											Tone:      kit.ToastInfo,
											Message:   fmt.Sprintf("已标注为「%s」", rp.lbl),
											UndoLabel: "撤销",
											Duration:  5 * time.Second,
											OnUndo: func() {
												capturedItem.Meta.Experiment.FrameRole = prevRole
												if uErr := a.saveGalleryItemMeta(capturedItem); uErr == nil {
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
							ui.Text(rp.lbl).Style(style.FontSize(float32(darkTok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(fg), style.SingleLine(true))
						})
					}
					if !g.pickerMode {
						ui.Box().Style(style.Width(1), style.Height(float32(darkTok.Spacing12)), style.Background(darkTok.DarkroomBorder))
						mvLbl, mvTarget := "退回随手拍", scicamera.BucketBooth
						if it.EffectiveBucket() == scicamera.BucketBooth {
							mvLbl, mvTarget = "升入暗房", scicamera.BucketDarkroom
						}
						mvBtn := ui.ButtonBase().Key("gal-lb-bucket-toggle").
							Style(
								style.Height(float32(darkTok.Spacing24)),
								style.Padding(0, float32(darkTok.Spacing8)),
								style.Radius(float32(darkTok.PillRadius)),
								style.Background(darkTok.DarkroomElevated),
								style.Align(style.Center),
							).
							Label(mvLbl).
							OnClick(func() {
								a.setLabPhotoBucket(it, mvTarget)
							})
						mvBtn.Children(func() {
							ui.Text(mvLbl).Style(style.FontSize(float32(darkTok.TextMeta)), style.TextColor(darkTok.DarkroomText), style.SingleLine(true))
						})
					}
				})
			}
		}

		// Single authoritative Esc unwind (XC-2026-010 TierLightbox + FE-2026-013 §4.1.5):
		// close role drawer -> exit A/B compare -> close lightbox (zero dual-Esc race).
		handleLightboxEsc := func() bool {
			if g.tagDrawerOpen {
				g.tagDrawerOpen = false
				a.invalidateUI()
				return true
			}
			if g.compareMode {
				g.compareMode = false
				a.invalidateUI()
				return true
			}
			g.lightboxOpen = false
			g.compareMode = false
			g.tagDrawerOpen = false
			g.lightboxState.Zoom = 1.0
			g.lightboxState.ChromeHidden = false
			if a.shell != nil {
				a.shell.RegisterLightboxLayer("lab-gallery-lightbox", false, nil)
			}
			a.invalidateUI()
			return true
		}
		if a.shell != nil {
			a.shell.RegisterLightboxLayer("lab-gallery-lightbox", g.lightboxOpen, handleLightboxEsc)
		}

		lbRel := a.galleryItemRelPath(it)
		kit.DarkroomLightbox(darkTok, &g.lightboxOpen, &g.lightboxState, kit.DarkroomLightboxProps{
			Key:          "lab-gallery-lightbox",
			Title:        it.LabPhotoID,
			FormatBadge:  labPhotoFormatBadge(it),
			MetaSummary:  metaSummary,
			Caption:      caption,
			HeroMatchKey: it.LabPhotoID,
			Image:        g.previewImage(it.PreviewAbs),
			RenderImage:  renderImage,
			Tools:        tools,
			Actions:      actions,
			Drawer:       roleDrawer,
			OnPrev:       onPrev,
			OnNext:       onNext,
			OnSpace:      onSpace,
			OnEscape:     handleLightboxEsc,
			OnContextMenu: func(m *kit.Menu) {
				m.Item("发给 AsterNous 分析").Icon(lucide.Sparkles()).Disabled(lbRel == "" || a.shell == nil).OnClick(func() {
					if a.shell == nil || lbRel == "" {
						return
					}
					meta := fmt.Sprintf("%.1fx · %s", g.lightboxState.Zoom, metaSummary)
					h, err := nousadapter.BuildNousAssetHandoffWithSurface(nousadapter.NousHandoffFile, lbRel, meta, "lightbox")
					if err != nil {
						return
					}
					// XC-2026-009 D-XC09-1: smoothly close fullscreen lightbox before opening Nous drawer.
					g.lightboxOpen = false
					g.compareMode = false
					g.tagDrawerOpen = false
					a.shell.RegisterLightboxLayer("lab-gallery-lightbox", false, nil)
					a.shell.SendFileToNous(h.RelPath)
				})
				m.Item("复制相对路径").Icon(lucide.Copy()).Disabled(lbRel == "").OnClick(func() {
					if lbRel == "" {
						return
					}
					if cur := ui.Current(); cur != nil {
						cur.WriteClipboard(lbRel)
					}
					a.pushLabGalleryToast(kit.Toast{Tone: kit.ToastInfo, Message: "已复制路径", Duration: 3 * time.Second})
					a.invalidateUI()
				})
			},
			OnClose: func() {
				g.lightboxOpen = false
				g.compareMode = false
				g.tagDrawerOpen = false
				if a.shell != nil {
					a.shell.RegisterLightboxLayer("lab-gallery-lightbox", false, nil)
				}
				a.invalidateUI()
			},
		})
	}
}

func (a *app) renderBurstStackStrip(tok theme.Tokens, darkChrome bool, g *labGalleryState, stack scicamera.SampleStack) {
	stripBg, cardBg, thumbBg := tok.Elevated, tok.Surface, tok.Canvas
	borderCol, txtCol, mutedCol := tok.BorderSubtle, tok.Text, tok.TextMuted
	if darkChrome {
		stripBg, cardBg, thumbBg = tok.DarkroomSurface, tok.DarkroomElevated, tok.DarkroomCanvas
		borderCol, txtCol, mutedCol = tok.DarkroomBorder, tok.DarkroomText, tok.DarkroomMuted
	}
	ui.Column().Key("burst-strip-"+stack.Key).
		Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
			style.Radius(float32(tok.PanelRadius)),
			style.Background(stripBg),
			style.BorderWidth(1),
			style.BorderColor(borderCol),
			style.Gap(float32(tok.Spacing8)),
		).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			label := "样品连拍 · " + stack.SampleKey
			ui.Text(label).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.FontWeight(style.Bold),
				style.TextColor(txtCol),
				style.SingleLine(true),
				style.Ellipsis("…"),
				style.MinWidth(0),
			)
			ui.Textf("×%d", len(stack.Items)).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.FontFeatures("tnum"),
				style.TextColor(mutedCol),
				style.SingleLine(true),
				style.NoShrink(true),
			)
			ui.Spacer()
			if stack.RejectedCount > 0 {
				clrBtn := ui.ButtonBase().Key("burst-clear-rej-"+stack.Key).
					Style(
						style.Height(float32(tok.Spacing24)),
						style.Padding(0, float32(tok.Spacing8)),
						style.Radius(float32(tok.PillRadius)),
						style.Background(cardBg),
						style.BorderWidth(1),
						style.BorderColor(borderCol),
						style.Align(style.Center),
						style.Gap(float32(tok.Spacing4)*0.5),
					).
					Label("清空已排除").
					OnClick(func() {
						removed, err := scicamera.RemoveRejectedFromStack(stack)
						if err != nil {
							a.pushLabGalleryToast(kit.Toast{Tone: kit.ToastWarning, Message: "清理部分废片失败：" + err.Error(), Duration: 4 * time.Second})
						} else if removed > 0 {
							a.pushLabGalleryToast(kit.Toast{Tone: kit.ToastSuccess, Message: fmt.Sprintf("已清空 %d 张废片（保留备选原图）", removed), Duration: 4 * time.Second})
						}
						g.dirty = true
						a.refreshLabGallery()
						mygo.Haptics.Selection()
						a.invalidateUI()
					})
				clrBtn.Children(func() {
					ui.Icon(lucide.Trash()).Style(style.Width(float32(tok.Spacing12)), style.Height(float32(tok.Spacing12)), style.TextColor(txtCol))
					ui.Textf("清空已排除 (%d)", stack.RejectedCount).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(txtCol), style.SingleLine(true))
				})
			}
			closeStrip := ui.ButtonBase().Key("burst-close-"+stack.Key).
				Style(
					style.Height(float32(tok.Spacing24)),
					style.Padding(0, float32(tok.Spacing8)),
					style.Radius(float32(tok.PillRadius)),
					style.Background(style.Transparent),
					style.Align(style.Center),
				).
				Label("收起连拍").
				OnClick(func() {
					g.expandedStackKey = ""
					a.invalidateUI()
				})
			closeStrip.Children(func() {
				ui.Text("收起").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(mutedCol), style.SingleLine(true))
			})
		})

		strip := ui.ScrollView().Key("burst-scroll-"+stack.Key).
			Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill)).
			Scrollbars(false)
		strip.Children(func() {
			ui.Row().Style(style.Gap(float32(tok.Spacing8)), style.Align(style.Start)).Children(func() {
				for _, shot := range stack.Items {
					shot := shot
					isCover := shot.LabPhotoID == stack.Cover.LabPhotoID
					isRejected := strings.TrimSpace(shot.Meta.Experiment.PickStatus) == scicamera.PickStatusRejected
					cardW := float32(tok.Spacing48)*2 + float32(tok.Spacing24)
					itemBorder := borderCol
					if isCover {
						itemBorder = txtCol
					}
					ui.Column().Key("burst-item-"+shot.LabPhotoID).
						Style(
							style.Width(cardW),
							style.Padding(float32(tok.Spacing4)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(cardBg),
							style.BorderWidth(1),
							style.BorderColor(itemBorder),
							style.Gap(float32(tok.Spacing4)),
							style.NoShrink(true),
						).Children(func() {
						imgSrc := g.cachedThumb(shot.PreviewAbs)
						openBurstShot := func() {
							g.selectedID = shot.LabPhotoID
							g.lightboxState = kit.DarkroomLightboxState{Zoom: 1.0}
							g.lightboxOpen = true
							if a.shell != nil {
								a.shell.SyncNousContext()
							}
							mygo.Haptics.Selection()
							a.invalidateUI()
						}
						thumbBtn := ui.ButtonBase().Key("burst-thumb-"+shot.LabPhotoID).
							Style(style.Width(style.Fill), style.AspectRatio(1), style.Padding(0), style.Radius(tok.InnerControlRadius(tok.Spacing4)), style.Overflow(style.Clip), style.Background(thumbBg)).
							Label("查看 " + shot.LabPhotoID).
							OnClick(func() {
								if g.pickerMode {
									a.commitLabGalleryPickerSelection(shot)
									return
								}
								openBurstShot()
							})
						a.attachGalleryTileContextMenu(thumbBtn, tok, shot, openBurstShot)
						thumbBtn.Children(func() {
							if imgSrc != nil {
								op := float32(1.0)
								if isRejected {
									op = 0.42
								}
								ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(float32(tok.Spacing4)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
									ui.Image(func() ui.ImageSource { return imgSrc }).Fit(ui.Contain).Style(style.Width(style.Fill), style.Height(style.Fill), style.Opacity(op))
								})
							} else {
								ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
									ui.Icon(lucide.Image()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(mutedCol))
								})
							}
						})

						statusTxt := "备选"
						if isRejected {
							statusTxt = "已排除"
						} else if isCover {
							statusTxt = "最佳"
						}
						scoreTxt := statusTxt
						if shot.Meta.Calibration.BlurLaplacianScore > 0 || shot.Meta.Calibration.HighlightClippedPct > 0 {
							scoreTxt = fmt.Sprintf("%s · %.0f / %.0f%%", statusTxt, shot.Meta.Calibration.BlurLaplacianScore, shot.Meta.Calibration.HighlightClippedPct)
						}
						ui.Text(scoreTxt).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.FontFeatures("tnum"),
							style.TextColor(mutedCol),
							style.SingleLine(true),
							style.Ellipsis("…"),
						)

						if !g.pickerMode {
							ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
								if !isCover && !isRejected {
									pickBtn := ui.ButtonBase().Key("burst-pick-"+shot.LabPhotoID).
										Style(
											style.Grow(1),
											style.Basis(0),
											style.Height(float32(tok.Spacing24)),
											style.Radius(float32(tok.ControlRadius)),
											style.Background(stripBg),
											style.BorderWidth(1),
											style.BorderColor(borderCol),
											style.Align(style.Center),
											style.Justify(style.Center),
										).
										Label("设为最佳").
										OnClick(func() {
											a.pickStackBest(stack, shot.LabPhotoID)
										})
									pickBtn.Children(func() {
										ui.Text("设为最佳").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(txtCol), style.SingleLine(true))
									})
								}
								rejLbl := "排除废片"
								if isRejected {
									rejLbl = "恢复"
								}
								rejBtn := ui.ButtonBase().Key("burst-rej-"+shot.LabPhotoID).
									Style(
										style.Grow(1),
										style.Basis(0),
										style.Height(float32(tok.Spacing24)),
										style.Radius(float32(tok.ControlRadius)),
										style.Background(stripBg),
										style.BorderWidth(1),
										style.BorderColor(borderCol),
										style.Align(style.Center),
										style.Justify(style.Center),
									).
									Label(rejLbl).
									OnClick(func() {
										a.toggleShotRejected(shot)
									})
								rejBtn.Children(func() {
									ui.Text(rejLbl).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(mutedCol), style.SingleLine(true))
								})
							})
						}
					})
				}
			})
		})
	})
}

func (a *app) isExternalModalOrGalleryOpen() bool {
	return (a.sciCam != nil && a.sciCam.open) || (a.labGallery != nil && (a.labGallery.open || a.labGallery.lightboxOpen))
}
