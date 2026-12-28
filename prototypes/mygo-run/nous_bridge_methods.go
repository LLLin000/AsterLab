package main

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"asterlab-mygo-prototype/internal/labio"
	"asterlab-mygo-prototype/internal/nousadapter"
	"asterlab-mygo-prototype/internal/schedule"
	"asterlab-mygo-prototype/internal/scicamera"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/tools"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
	"asterlab-mygo-prototype/internal/vault"
	"asterlab-mygo-prototype/internal/vivarium"
	"asterlab-mygo-prototype/modules/runs"
	"github.com/egoist/mygo"
)

// ensureToolsForBridge lazily initializes and hydrates a.tools so real-store
// domain bridge methods always operate on live AsterLab stores.
func (a *app) ensureToolsForBridge() *tools.Workspace {
	if a == nil {
		return nil
	}
	if a.tools == nil {
		a.tools = a.newToolsWorkspace()
	}
	if !a.tools.PantryLoaded {
		a.tools.ReloadPantry()
	}
	a.tools.EnsurePantryMetaLoaded()
	a.tools.EnsurePantryBoxesLoaded()
	a.tools.EnsureVivariumLoaded()
	return a.tools
}

// ---------------------------------------------------------------------------
// 1. Live Domain Mutation Refresh Helper
// ---------------------------------------------------------------------------

// notifyDomainMutated synchronizes in-memory tools, shell snapshots, calendar
// projections, lab gallery, and background disk-poll signatures on the UI
// thread so mutations made by AsterNous immediately reflect in the GUI with
// zero flicker.
func (a *app) notifyDomainMutated(schemes ...string) {
	if a == nil {
		return
	}
	refreshAll := len(schemes) == 0
	var refreshPantry, refreshVivarium, refreshVaultTree, refreshCalendarProj, refreshGallery, refreshConfig, refreshRun bool
	var updateVaultSig, updatePantrySig bool
	for _, raw := range schemes {
		switch strings.ToLower(strings.TrimSpace(raw)) {
		case "", "*":
			refreshAll = true
		case "pantry", "box", "boxes", "krt", "reagent", "reagents":
			refreshPantry = true
			refreshCalendarProj = true
			updatePantrySig = true
		case "vivarium":
			refreshVivarium = true
			refreshCalendarProj = true
			updatePantrySig = true
		case "calendar", "schedule":
			refreshCalendarProj = true
		case "vault", "doc", "docs", "experiment":
			refreshVaultTree = true
			refreshRun = true
			updateVaultSig = true
		case "run":
			refreshRun = true
			updateVaultSig = true
		case "gallery", "photo", "photos", "camera":
			refreshGallery = true
		case "config", "settings", "cfg":
			refreshConfig = true
		case "timer":
			// Timer updates only require UI invalidation; no vault/pantry reload.
		}
	}
	if refreshAll {
		refreshPantry = true
		refreshVivarium = true
		refreshVaultTree = true
		refreshCalendarProj = true
		refreshGallery = true
		refreshConfig = true
		refreshRun = true
		updateVaultSig = true
		updatePantrySig = true
	}

	a.postUI(func() {
		if refreshPantry {
			if a.tools != nil && !a.tools.PantryDialogOpen && !a.tools.PantryBoxDialogOpen {
				a.tools.ReloadPantry()
				if meta, err := a.loadPantryMeta(); err == nil {
					a.tools.PantryMeta = meta
				}
				if boxes, err := a.loadPantryBoxes(); err == nil {
					a.tools.PantryBoxes = boxes
				}
			}
			a.lastCompanionKey = ""
			a.syncPantrySnapshotToShell()
			a.syncHomePinsToShell()
		}
		if refreshVivarium {
			if a.tools != nil && !a.tools.VivariumDialogOpen {
				if cages, err := a.loadVivarium(); err == nil {
					a.tools.VivariumCages = cages
				}
			}
			a.lastCompanionKey = ""
			a.syncPaletteCagesToShell()
		}
		if refreshRun {
			a.refreshLiveDocViewsAfterExternalMutation("")
		}
		if refreshVaultTree {
			if a.vault != nil && a.shell != nil {
				a.refreshVaultTreeAndCalendar()
			} else {
				a.syncCalendarEventsToShell()
			}
		} else if refreshCalendarProj {
			a.syncCalendarEventsToShell()
		}
		if refreshGallery {
			if a.labGallery != nil {
				a.labGallery.dirty = true
			}
			a.refreshLabGallery()
		}
		if refreshConfig {
			a.syncVaultConfigToShell()
		}
		if a.vault != nil && strings.TrimSpace(a.vault.Root) != "" {
			if updateVaultSig {
				nextVaultSig, nextPantrySig := computeVaultDiskSignatures(a.vault.Root)
				if nextVaultSig != "" {
					a.lastVaultSig = nextVaultSig
				}
				if nextPantrySig != "" {
					a.lastPantrySig = nextPantrySig
				}
			} else if updatePantrySig {
				if nextPantrySig := computePantryDiskSignature(a.vault.Root); nextPantrySig != "" {
					a.lastPantrySig = nextPantrySig
				}
			}
		}
		a.invalidateUI()
	})
}

func (a *app) syncVaultConfigToShell() {
	if a == nil || a.vault == nil || a.shell == nil {
		return
	}
	cfg := a.vault.Config
	a.shell.HideAssetsInTree = cfg.HideAssetsInTree
	a.shell.DefaultProjectDir = cfg.DefaultProjectDir
	a.shell.ThemeSource = cfg.ThemeSource
	a.shell.ThemePreset = cfg.ThemePreset
	if cfg.LiquidGlass != nil {
		a.shell.LiquidGlass = *cfg.LiquidGlass
	}
	a.shell.TextScale = cfg.TextScale
	a.shell.Density = cfg.Density
	a.shell.ReduceMotion = cfg.ReduceMotion
	a.shell.DefaultOpenMode = cfg.DefaultOpenMode
	a.shell.DefaultPlateFormat = cfg.DefaultPlateFormat
	a.shell.DefaultExcessPct = cfg.DefaultExcessPct
	if cfg.AutoArchiveAssets != nil {
		a.shell.AutoArchiveAssets = *cfg.AutoArchiveAssets
	}
	a.shell.TemplateFolder = a.vault.TemplateFolder()
	a.shell.MobilePullAction = cfg.MobilePullAction
	if cfg.MobileAutoHideDock != nil {
		a.shell.MobileAutoHideDock = *cfg.MobileAutoHideDock
	}
	if cfg.MobileEditToolbar != nil {
		a.shell.MobileEditToolbar = *cfg.MobileEditToolbar
	}
	a.shell.SyncThemeLook()
}

// handleNousZoomSVG opens an SVG figure from AsterNous chat inside the shell's
// darkroom lightbox overlay on the UI thread.
func (a *app) handleNousZoomSVG(svgSource string) {
	if a == nil || a.shell == nil || strings.TrimSpace(svgSource) == "" {
		return
	}
	a.postUI(func() {
		a.shell.OpenNousZoomSVG(svgSource)
	})
}

// resolveMediaArtifactAbsPath normalizes vault://, file://, relative, or absolute
// paths to a clean local filesystem path.
func (a *app) resolveMediaArtifactAbsPath(rawPath string) string {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return ""
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "file://") {
		if u, err := url.Parse(trimmed); err == nil {
			p := u.Path
			if dec, dErr := url.PathUnescape(p); dErr == nil {
				p = dec
			}
			if runtime.GOOS == "windows" {
				// Support file:///C:/..., two-slash file://C:/..., and UNC file://server/share/...
				if len(u.Host) == 2 && u.Host[1] == ':' {
					p = u.Host + p
				} else if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
					p = "//" + u.Host + p
				} else if len(p) >= 3 && p[0] == '/' && p[2] == ':' {
					p = p[1:]
				}
			}
			trimmed = filepath.FromSlash(p)
		}
	} else if strings.HasPrefix(lower, "vault://") {
		rel := strings.TrimPrefix(trimmed, "vault://")
		rel = strings.TrimLeft(rel, "/")
		if idx := strings.IndexAny(rel, "?#"); idx >= 0 {
			rel = rel[:idx]
		}
		if dec, dErr := url.PathUnescape(rel); dErr == nil {
			rel = dec
		}
		rel = filepath.Clean(rel)
		if a != nil && a.vault != nil && strings.TrimSpace(a.vault.Root) != "" {
			trimmed = filepath.Join(a.vault.Root, filepath.FromSlash(rel))
		} else if a != nil && a.shell != nil && strings.TrimSpace(a.shell.VaultPathInput) != "" {
			trimmed = filepath.Join(a.shell.VaultPathInput, filepath.FromSlash(rel))
		} else {
			trimmed = filepath.FromSlash(rel)
		}
	} else if !filepath.IsAbs(trimmed) {
		if idx := strings.IndexAny(trimmed, "?#"); idx >= 0 {
			trimmed = trimmed[:idx]
		}
		if a != nil && a.vault != nil && strings.TrimSpace(a.vault.Root) != "" {
			trimmed = filepath.Join(a.vault.Root, filepath.FromSlash(trimmed))
		} else if a != nil && a.shell != nil && strings.TrimSpace(a.shell.VaultPathInput) != "" {
			trimmed = filepath.Join(a.shell.VaultPathInput, filepath.FromSlash(trimmed))
		}
	}
	return filepath.Clean(trimmed)
}

// handleOpenMediaArtifact opens eval/chat image artifacts (.png/.jpg/.jpeg/.webp/.gif/.svg)
// in AsterLab's native DarkroomLightbox, vault-relative scientific notes (.md) and
// previewable data/document files (.csv/.tsv/.pdf) in AsterLab's built-in TabFile / read-only
// preview tab, and non-previewable or external files via the OS file opener.
func (a *app) handleOpenMediaArtifact(rawPath string) error {
	if a == nil {
		return errors.New("workspace host unavailable")
	}
	absPath := a.resolveMediaArtifactAbsPath(rawPath)
	if absPath == "" {
		return errors.New("媒体文件路径为空")
	}
	_, isImg, isMedia := shell.IsMediaArtifactPath(absPath)
	if isImg {
		if _, err := os.Stat(absPath); err != nil {
			return fmt.Errorf("未找到图像文件：%s", filepath.Base(absPath))
		}
		if a.shell != nil {
			a.postUI(func() {
				if err := a.shell.OpenNousMediaLightbox(absPath); err != nil {
					a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: err.Error()})
				}
				a.invalidateUI()
			})
			return nil
		}
		return mygo.Shell.OpenPath(absPath)
	}
	if a.vault != nil && strings.TrimSpace(a.vault.Root) != "" {
		if rel, err := filepath.Rel(a.vault.Root, absPath); err == nil && !strings.HasPrefix(rel, "..") && rel != "." {
			relSlash := filepath.ToSlash(rel)
			if vault.IsNoteFileName(relSlash) || shell.IsInAppPreviewDocPath(relSlash) {
				if _, err := os.Stat(absPath); err != nil {
					return fmt.Errorf("未找到文件：%s", filepath.Base(absPath))
				}
				a.postUI(func() {
					a.openVaultIntentInActivePane(shell.OpenExperimentIntent{FilePath: relSlash})
					a.invalidateUI()
				})
				return nil
			}
		}
	}
	if isMedia {
		if _, err := os.Stat(absPath); err != nil {
			return fmt.Errorf("未找到附件文件：%s", filepath.Base(absPath))
		}
		return mygo.Shell.OpenPath(absPath)
	}
	if _, err := os.Stat(absPath); err != nil {
		return fmt.Errorf("未找到文件：%s", filepath.Base(absPath))
	}
	return mygo.Shell.OpenPath(absPath)
}

// ---------------------------------------------------------------------------
// 2. Workspace Deep-Link / URI Action Router
// ---------------------------------------------------------------------------

var (
	nousLineFragRe = regexp.MustCompile(`^[Ll](\d+)(?:-[Ll]?(\d+))?$`)
	nousYMDRe      = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

// handleWorkspaceURI routes clicked citations and deep links across all 16
// AsterLab scientific URI schemes (vivarium://, pantry://, calendar://, krt://,
// gallery://, vault://, run://, timer://, ui://, cfg://, doi://, pmid://,
// pmc://, reagent://, rrid://, source://, plus http(s):// and file://) safely
// on the UI thread.
func (a *app) handleWorkspaceURI(rawURI string) error {
	if a == nil {
		return errors.New("workspace host unavailable")
	}
	raw := strings.TrimSpace(rawURI)
	if raw == "" {
		return errors.New("empty URI")
	}

	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("无效链接 %q：%w", raw, err)
	}
	scheme := strings.ToLower(strings.TrimSpace(u.Scheme))

	switch scheme {
	case "http", "https":
		return a.openPantryExternalURL(u.String())
	case "file":
		return a.handleOpenMediaArtifact(raw)
	case "doi":
		doi := strings.TrimPrefix(strings.TrimSpace(u.Host+u.Path), "/")
		if doi == "" {
			doi = strings.TrimSpace(u.Opaque)
		}
		if doi == "" {
			return errors.New("缺少 DOI 编号")
		}
		return a.openPantryExternalURL("https://doi.org/" + doi)
	case "pmid":
		pmid := strings.TrimPrefix(strings.TrimSpace(u.Host+u.Path), "/")
		if pmid == "" {
			pmid = strings.TrimSpace(u.Opaque)
		}
		pmid = strings.TrimPrefix(strings.ToLower(pmid), "pmid:")
		pmid = strings.TrimSpace(pmid)
		if pmid == "" {
			return errors.New("缺少 PubMed PMID")
		}
		return a.openPantryExternalURL("https://pubmed.ncbi.nlm.nih.gov/" + url.PathEscape(pmid) + "/")
	case "pmc":
		pmc := strings.TrimPrefix(strings.TrimSpace(u.Host+u.Path), "/")
		if pmc == "" {
			pmc = strings.TrimSpace(u.Opaque)
		}
		pmc = strings.TrimSpace(pmc)
		if pmc == "" {
			return errors.New("缺少 PMC 编号")
		}
		if !strings.HasPrefix(strings.ToUpper(pmc), "PMC") {
			pmc = "PMC" + pmc
		}
		return a.openPantryExternalURL("https://pmc.ncbi.nlm.nih.gov/articles/" + url.PathEscape(strings.ToUpper(pmc)) + "/")
	case "rrid":
		rrid := strings.TrimPrefix(strings.TrimSpace(u.Host+u.Path), "/")
		if rrid == "" {
			rrid = strings.TrimSpace(u.Opaque)
		}
		rrid = strings.TrimSpace(rrid)
		if rrid == "" {
			return errors.New("缺少 RRID 标识")
		}
		if !strings.HasPrefix(strings.ToUpper(rrid), "RRID:") {
			rrid = "RRID:" + rrid
		}
		return a.openPantryExternalURL("https://scicrunch.org/resolver/" + url.PathEscape(rrid))
	case "vivarium":
		return a.handleVivariumURI(u)
	case "pantry":
		return a.handlePantryURI(u)
	case "reagent":
		return a.handleReagentURI(u)
	case "calendar":
		return a.handleCalendarURI(u)
	case "krt":
		return a.handleKRTURI(u)
	case "gallery":
		return a.handleGalleryURI(u)
	case "vault":
		return a.handleVaultURI(u)
	case "run":
		return a.handleRunURI(u)
	case "timer":
		return a.handleTimerURI(u)
	case "ui", "app":
		return a.handleUIURI(u)
	case "cfg":
		return a.handleCfgURI(u)
	case "source":
		return a.handleSourceURI(u)
	default:
		if handled, err := a.handlePluginURIWithErr(raw); handled {
			return err
		}
		return fmt.Errorf("不支持的工作区链接协议：%s", raw)
	}
}

func uriHostAndSegments(u *url.URL) (string, []string) {
	host := strings.TrimSpace(u.Host)
	rawPath := strings.Trim(strings.TrimSpace(u.Path), "/")
	if host == "" && rawPath == "" && strings.TrimSpace(u.Opaque) != "" {
		rawPath = strings.Trim(strings.TrimSpace(u.Opaque), "/")
	}
	var segs []string
	if rawPath != "" {
		for _, p := range strings.Split(rawPath, "/") {
			if dec, err := url.PathUnescape(p); err == nil {
				p = dec
			}
			p = strings.TrimSpace(p)
			if p != "" {
				segs = append(segs, p)
			}
		}
	}
	return host, segs
}

func (a *app) handleVivariumURI(u *url.URL) error {
	host, segs := uriHostAndSegments(u)
	kind := strings.ToLower(host)
	var targetID string
	switch kind {
	case "cage", "cages":
		if len(segs) > 0 {
			targetID = segs[0]
		}
	case "", "list", "all":
		if len(segs) >= 2 && strings.EqualFold(segs[0], "cage") {
			targetID = segs[1]
		}
	default:
		// Allow vivarium://<cageID> shorthand.
		targetID = host
	}

	a.postUI(func() {
		w := a.ensureToolsForBridge()
		if targetID != "" && w != nil {
			resolvedID := a.resolveVivariumCageID(w, targetID)
			if a.shell != nil {
				a.shell.OpenWorkbench(string(tools.ToolPantry), "cage:"+resolvedID)
			} else {
				w.OpenVivariumCageByID(resolvedID)
			}
		} else if a.shell != nil {
			a.shell.OpenWorkbench(string(tools.ToolPantry), tools.SubTargetVivarium)
		} else if w != nil {
			w.OpenTarget(tools.ToolPantry, tools.SubTargetVivarium)
		}
		a.invalidateUI()
	})
	return nil
}

func (a *app) resolveVivariumCageID(w *tools.Workspace, idOrCode string) string {
	want := strings.TrimSpace(idOrCode)
	if w == nil || want == "" {
		return want
	}
	w.EnsureVivariumLoaded()
	for _, cg := range w.VivariumCages {
		if cg.ID == want {
			return cg.ID
		}
	}
	for _, cg := range w.VivariumCages {
		if strings.EqualFold(strings.TrimSpace(cg.CageCode), want) {
			return cg.ID
		}
	}
	return want
}

func (a *app) handlePantryURI(u *url.URL) error {
	host, segs := uriHostAndSegments(u)
	kind := strings.ToLower(host)
	var subTarget string

	switch kind {
	case "item", "reagent", "items":
		if len(segs) > 0 {
			itemID := segs[0]
			if w := a.ensureToolsForBridge(); w != nil {
				itemID = a.resolvePantryItemID(w, itemID)
			}
			subTarget = "item:" + itemID
		} else {
			subTarget = tools.SubTargetShelf
		}
	case "box", "boxes":
		if len(segs) > 0 {
			spec := segs[0]
			slot := strings.TrimSpace(u.Fragment)
			if slot == "" && len(segs) > 1 {
				slot = segs[1]
			}
			if slot == "" {
				slot = strings.TrimSpace(u.Query().Get("slot"))
			}
			if slot != "" {
				spec += "#" + tools.NormalizeBoxSlot(slot)
			}
			subTarget = "box:" + spec
		} else {
			subTarget = tools.SubTargetBoxes
		}
	case "table":
		subTarget = tools.SubTargetTable
	case "", "shelf", "all":
		subTarget = tools.SubTargetShelf
	default:
		// Support pantry://<itemID> shorthand.
		itemID := host
		if w := a.ensureToolsForBridge(); w != nil {
			itemID = a.resolvePantryItemID(w, itemID)
		}
		subTarget = "item:" + itemID
	}

	a.postUI(func() {
		w := a.ensureToolsForBridge()
		if a.shell != nil {
			a.shell.OpenWorkbench(string(tools.ToolPantry), subTarget)
		} else if w != nil {
			w.OpenTarget(tools.ToolPantry, subTarget)
		}
		a.invalidateUI()
	})
	return nil
}

func (a *app) resolvePantryItemID(w *tools.Workspace, idOrCode string) string {
	want := strings.TrimSpace(idOrCode)
	if w == nil || want == "" {
		return want
	}
	if !w.PantryLoaded {
		w.ReloadPantry()
	}
	for _, it := range w.Pantry.Items {
		if it.ID == want {
			return it.ID
		}
	}
	for _, it := range w.Pantry.Items {
		if strings.EqualFold(strings.TrimSpace(it.LabelCode), want) {
			return it.ID
		}
	}
	return want
}

func (a *app) handleCalendarURI(u *url.URL) error {
	host, segs := uriHostAndSegments(u)
	kind := strings.ToLower(host)
	var dateYMD string
	var eventID string
	mode := -1

	switch {
	case kind == "date" && len(segs) > 0:
		dateYMD = segs[0]
	case nousYMDRe.MatchString(host):
		dateYMD = host
	case kind == "week":
		mode = 1
		if len(segs) > 0 && nousYMDRe.MatchString(segs[0]) {
			dateYMD = segs[0]
		}
	case kind == "month":
		mode = 0
		if len(segs) > 0 && nousYMDRe.MatchString(segs[0]) {
			dateYMD = segs[0]
		}
	case kind == "event" && len(segs) > 0:
		eventID = segs[0]
	default:
		if qd := strings.TrimSpace(u.Query().Get("date")); nousYMDRe.MatchString(qd) {
			dateYMD = qd
		}
	}

	a.postUI(func() {
		if a.shell == nil {
			return
		}
		if eventID != "" {
			a.syncCalendarEventsToShell()
			for _, ev := range a.shell.CalendarEvents {
				if ev.ID == eventID || ev.SourceID == eventID || ev.MilestoneID == eventID {
					if a.shell.OnOpenScheduleEvent != nil {
						a.shell.OnOpenScheduleEvent(ev)
						a.invalidateUI()
						return
					}
					if nousYMDRe.MatchString(ev.DateYMD) {
						dateYMD = ev.DateYMD
					}
					break
				}
			}
		}
		if mode >= 0 {
			a.shell.CalendarMode = mode
		}
		if nousYMDRe.MatchString(dateYMD) {
			a.shell.SelectedDate = dateYMD
			a.shell.CalendarCursor = dateYMD
		}
		a.shell.OpenCalendarTab()
		a.invalidateUI()
	})
	return nil
}

func (a *app) handleKRTURI(u *url.URL) error {
	host, segs := uriHostAndSegments(u)
	scope := strings.ToLower(strings.TrimSpace(u.Query().Get("scope")))
	if scope == "" {
		cand := strings.ToLower(host)
		if cand == krtScopeCurrent || cand == krtScopeFolder || cand == krtScopeAll {
			scope = cand
		} else if len(segs) > 0 {
			c2 := strings.ToLower(segs[0])
			if c2 == krtScopeCurrent || c2 == krtScopeFolder || c2 == krtScopeAll {
				scope = c2
			}
		}
	}

	a.postUI(func() {
		a.openKRTModal()
		if scope != "" {
			st := getKRTModalState(a)
			st.scope = scope
			a.refreshKRTModalRows(st)
		}
		a.invalidateUI()
	})
	return nil
}

func (a *app) handleGalleryURI(u *url.URL) error {
	host, segs := uriHostAndSegments(u)
	kind := strings.ToLower(host)
	var photoID string
	var bucket string
	openLightbox := strings.EqualFold(strings.TrimSpace(u.Query().Get("lightbox")), "1") ||
		strings.EqualFold(strings.TrimSpace(u.Query().Get("lightbox")), "true")

	switch kind {
	case "file":
		if len(segs) > 0 {
			return a.handleOpenMediaArtifact(strings.Join(segs, "/"))
		}
	case "photo", "photos", "item":
		if len(segs) > 0 {
			photoID = segs[0]
		}
	case scicamera.BucketDarkroom, scicamera.BucketBooth:
		bucket = kind
		if len(segs) > 0 {
			photoID = segs[0]
		}
	case "", "all", "list":
		if len(segs) >= 2 && strings.EqualFold(segs[0], "photo") {
			photoID = segs[1]
		}
	default:
		photoID = host
	}

	a.postUI(func() {
		g := a.ensureLabGallery()
		g.dirty = true
		a.refreshLabGallery()
		if bucket != "" {
			g.bucket = bucket
		}
		if photoID != "" {
			for _, it := range g.items {
				if strings.EqualFold(it.LabPhotoID, photoID) {
					g.selectedID = it.LabPhotoID
					g.bucket = it.EffectiveBucket()
					if openLightbox {
						g.lightboxOpen = true
						g.lightboxState = kit.DarkroomLightboxState{Zoom: 1.0}
					}
					if a.shell != nil {
						a.shell.SyncNousContext()
					}
					break
				}
			}
		}
		if a.shell != nil && !a.shell.PeekMobileLayout() {
			a.shell.OpenGalleryTab()
		} else {
			var curTab *shell.WorkspaceTab
			if a.shell != nil {
				curTab = a.shell.ActiveTab()
			}
			a.openLabGallery(curTab, nil)
		}
		a.invalidateUI()
	})
	return nil
}

func (a *app) handleVaultURI(u *url.URL) error {
	rel := strings.TrimSpace(u.Host)
	p := strings.TrimLeft(strings.TrimSpace(u.Path), "/")
	if rel != "" && p != "" {
		rel = rel + "/" + p
	} else if rel == "" {
		rel = p
	}
	if rel == "" && strings.TrimSpace(u.Opaque) != "" {
		rel = strings.TrimLeft(strings.TrimSpace(u.Opaque), "/")
	}
	if dec, err := url.PathUnescape(rel); err == nil {
		rel = dec
	}
	rel = filepath.ToSlash(filepath.Clean(strings.TrimSpace(rel)))
	if rel == "" || rel == "." || strings.HasPrefix(rel, "../") || rel == ".." || filepath.IsAbs(rel) {
		return fmt.Errorf("无效的实验库文件路径：%q", u.String())
	}
	if strings.HasPrefix(rel, "file/") {
		candidate := strings.TrimPrefix(rel, "file/")
		if candidate != "" && a.vault != nil {
			if _, err := os.Stat(filepath.Join(a.vault.Root, filepath.FromSlash(rel))); err != nil {
				rel = candidate
			}
		}
	}

	// Route image & external HTML artifacts to native DarkroomLightbox / OS viewer;
	// scientific notes (.md) and vault-relative .csv/.tsv/.pdf fall through
	// to AsterLab's built-in TabFile / read-only preview tab.
	if _, _, isMedia := shell.IsMediaArtifactPath(rel); isMedia {
		return a.handleOpenMediaArtifact(rel)
	}

	mode := shell.OpenModeDefault
	switch strings.ToLower(strings.TrimSpace(u.Query().Get("mode"))) {
	case "lab", "run":
		mode = shell.OpenModeLab
	case "edit", "design":
		mode = shell.OpenModeEdit
	case "review":
		mode = shell.OpenModeReview
	case "source":
		mode = shell.OpenModeSource
	}

	frag := strings.TrimSpace(u.Fragment)
	stepID := strings.TrimSpace(u.Query().Get("step"))
	query := strings.TrimSpace(u.Query().Get("q"))
	if frag != "" {
		if m := nousLineFragRe.FindStringSubmatch(frag); len(m) >= 2 {
			if lineNo, convErr := strconv.Atoi(m[1]); convErr == nil && lineNo > 0 {
				if lineQuery := a.vaultLineSnippet(rel, lineNo); lineQuery != "" && query == "" {
					query = lineQuery
				}
			}
		} else if stepID == "" {
			stepID = frag
		}
	}

	a.postUI(func() {
		a.openVaultIntentInActivePane(shell.OpenExperimentIntent{
			FilePath: rel,
			StepID:   stepID,
			Query:    query,
			Mode:     mode,
		})
		a.invalidateUI()
	})
	return nil
}

func (a *app) handleRunURI(u *url.URL) error {
	host, segs := uriHostAndSegments(u)
	kind := strings.ToLower(host)
	var stepID string
	var targetRel string
	switch kind {
	case "step", "steps":
		if len(segs) > 0 {
			stepID = segs[0]
		}
	case "active", "current", "checklist", "actuals", "plates", "":
		if len(segs) >= 2 && strings.EqualFold(segs[0], "step") {
			stepID = segs[1]
		}
	default:
		candRel := host
		if len(segs) > 0 {
			candRel = host + "/" + strings.Join(segs, "/")
		}
		if vault.IsNoteFileName(candRel) {
			targetRel = candRel
		} else if stepID == "" {
			stepID = host
		}
	}
	if s := strings.TrimSpace(u.Query().Get("step")); s != "" {
		stepID = s
	}
	if frag := strings.TrimSpace(u.Fragment); frag != "" && stepID == "" {
		stepID = frag
	}

	a.postUI(func() {
		rel := targetRel
		if rel == "" {
			rel = a.activeDocRelPath()
		}
		if rel != "" {
			a.openVaultIntentInActivePane(shell.OpenExperimentIntent{
				FilePath: rel,
				StepID:   stepID,
				Mode:     shell.OpenModeLab,
			})
		} else if a.shell != nil {
			a.shell.SetActiveTabMode(shell.ModeLab)
		}
		a.invalidateUI()
	})
	return nil
}

func (a *app) handleTimerURI(_ *url.URL) error {
	a.postUI(func() {
		if a.shell != nil {
			a.shell.RightOpen = true
			a.shell.RightTab = 1
			a.shell.Invalidate()
		}
		a.invalidateUI()
	})
	return nil
}

func (a *app) handleUIURI(u *url.URL) error {
	host, segs := uriHostAndSegments(u)
	target := strings.ToLower(host)
	if (target == "" || target == "open" || target == "tab" || target == "state") && len(segs) > 0 {
		target = strings.ToLower(segs[0])
	}

	a.postUI(func() {
		if a.shell != nil {
			switch target {
			case "home", "dashboard":
				a.shell.OpenHomeTab()
			case "calendar", "schedule":
				a.shell.OpenCalendarTab()
			case "pantry", "shelf", "reagents":
				a.shell.OpenPantryTab()
			case "vivarium", "cages", "animal":
				a.shell.OpenWorkbench(string(tools.ToolPantry), tools.SubTargetVivarium)
			case "gallery", "photos", "camera":
				a.shell.OpenGalleryTab()
			case "krt":
				if a.shell.OnOpenKRTModal != nil {
					a.shell.OnOpenKRTModal()
				}
			case "timer", "calc":
				a.shell.RightOpen = true
				a.shell.RightTab = 1
			case "settings", "config", "prefs":
				a.shell.VaultSettingsOpen = true
			case "design", "edit":
				a.shell.SetActiveTabMode(shell.ModeEdit)
			case "run", "lab":
				a.shell.SetActiveTabMode(shell.ModeLab)
			case "nous", "chat", "assistant":
				a.shell.RightOpen = true
				a.shell.RightTab = 3
			default:
				// Focus active workspace cleanly without raising a warning toast.
				a.shell.EnsureTabs()
			}
			a.shell.Invalidate()
		}
		a.invalidateUI()
	})
	return nil
}

func (a *app) handleCfgURI(_ *url.URL) error {
	a.postUI(func() {
		if a.shell != nil {
			a.shell.VaultSettingsOpen = true
			a.shell.Invalidate()
		}
		a.invalidateUI()
	})
	return nil
}

func (a *app) handleReagentURI(u *url.URL) error {
	host, segs := uriHostAndSegments(u)
	query := strings.TrimSpace(u.Query().Get("q"))
	parts := make([]string, 0, 1+len(segs))
	if host != "" && !strings.EqualFold(host, "lookup") && !strings.EqualFold(host, "search") && !strings.EqualFold(host, "item") {
		parts = append(parts, host)
	}
	parts = append(parts, segs...)
	target := strings.TrimSpace(strings.Join(parts, " "))
	if query == "" {
		query = target
	}

	a.postUI(func() {
		w := a.ensureToolsForBridge()
		subTarget := tools.SubTargetShelf
		if w != nil && query != "" {
			if resolved := a.resolvePantryItemID(w, query); resolved != "" && resolved != query {
				subTarget = "item:" + resolved
			} else {
				// Match by catalog number or partial name if exact ID/code didn't match.
				qLow := strings.ToLower(query)
				for _, it := range w.Pantry.Items {
					meta := w.MetaForPantryItem(it)
					if strings.EqualFold(it.ID, query) ||
						strings.EqualFold(it.LabelCode, query) ||
						strings.Contains(strings.ToLower(it.Name), qLow) ||
						strings.Contains(strings.ToLower(meta.CatalogNo), qLow) {
						subTarget = "item:" + it.ID
						break
					}
				}
				if subTarget == tools.SubTargetShelf {
					w.SetPantrySearch(query)
				}
			}
		}
		if a.shell != nil {
			a.shell.OpenWorkbench(string(tools.ToolPantry), subTarget)
		} else if w != nil {
			w.OpenTarget(tools.ToolPantry, subTarget)
		}
		a.invalidateUI()
	})
	return nil
}

func (a *app) handleSourceURI(u *url.URL) error {
	rel := strings.TrimSpace(u.Host)
	p := strings.TrimLeft(strings.TrimSpace(u.Path), "/")
	if rel != "" && p != "" {
		rel = rel + "/" + p
	} else if rel == "" {
		rel = p
	}
	if rel == "" && strings.TrimSpace(u.Opaque) != "" {
		rel = strings.TrimLeft(strings.TrimSpace(u.Opaque), "/")
	}
	if dec, err := url.PathUnescape(rel); err == nil {
		rel = dec
	}
	rel = strings.TrimSpace(rel)
	// Support nested external references like source://https://... or source://doi/...
	low := strings.ToLower(rel)
	if strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") {
		return a.openPantryExternalURL(rel)
	}
	if strings.HasPrefix(low, "doi/") {
		return a.openPantryExternalURL("https://doi.org/" + strings.TrimPrefix(rel, rel[:4]))
	}
	if strings.HasPrefix(low, "pmid/") {
		return a.openPantryExternalURL("https://pubmed.ncbi.nlm.nih.gov/" + url.PathEscape(strings.TrimPrefix(rel, rel[:5])) + "/")
	}
	if _, _, isMedia := shell.IsMediaArtifactPath(rel); isMedia {
		return a.handleOpenMediaArtifact(rel)
	}

	frag := strings.TrimSpace(u.Fragment)
	query := strings.TrimSpace(u.Query().Get("q"))
	a.postUI(func() {
		target := rel
		if target == "" || strings.EqualFold(target, "current") || strings.EqualFold(target, "active") {
			target = a.activeDocRelPath()
		}
		if target != "" {
			cleanRel := filepath.ToSlash(filepath.Clean(target))
			q := query
			if frag != "" {
				if m := nousLineFragRe.FindStringSubmatch(frag); len(m) >= 2 {
					if lineNo, convErr := strconv.Atoi(m[1]); convErr == nil && lineNo > 0 && q == "" {
						q = a.vaultLineSnippet(cleanRel, lineNo)
					}
				}
			}
			a.openVaultIntentInActivePane(shell.OpenExperimentIntent{
				FilePath: cleanRel,
				Query:    q,
				Mode:     shell.OpenModeSource,
			})
		} else if a.shell != nil {
			a.shell.SetActiveTabMode(shell.ModeSource)
		}
		a.invalidateUI()
	})
	return nil
}

func (a *app) vaultLineSnippet(relPath string, lineNo int) string {
	if a == nil || lineNo <= 0 {
		return ""
	}
	src := a.readKRTDocSource(relPath)
	if src == "" {
		return ""
	}
	lines := strings.Split(src, "\n")
	if lineNo > len(lines) {
		return ""
	}
	line := strings.TrimSpace(lines[lineNo-1])
	line = strings.TrimLeft(line, "#-*•> ")
	line = strings.TrimSpace(line)
	if len([]rune(line)) > 48 {
		line = string([]rune(line)[:48])
	}
	return line
}

// ---------------------------------------------------------------------------
// 3A. Vivarium Domain Bridge Helpers (Real `<Vault>/.asterlab/pantry.jsonl`)
// ---------------------------------------------------------------------------

func (a *app) nousListVivariumCages() ([]tools.VivariumCage, error) {
	cages, err := a.loadVivarium()
	if err != nil {
		return nil, err
	}
	out := make([]tools.VivariumCage, len(cages))
	copy(out, cages)
	return out, nil
}

func (a *app) nousSaveVivariumCages(cages []tools.VivariumCage) error {
	if err := a.saveVivarium(cages); err != nil {
		return err
	}
	if a.tools != nil {
		a.tools.VivariumCages = append([]tools.VivariumCage(nil), cages...)
	}
	a.notifyDomainMutated("vivarium", "calendar")
	return nil
}

func (a *app) nousUpsertVivariumCage(cage tools.VivariumCage) (tools.VivariumCage, error) {
	cages, err := a.loadVivarium()
	if err != nil {
		return tools.VivariumCage{}, err
	}
	cage.Strain = strings.TrimSpace(cage.Strain)
	if cage.Strain == "" {
		return tools.VivariumCage{}, errors.New("请输入品系名称（如 C57BL/6J、SD 大鼠）")
	}
	if cage.Species == "" {
		cage.Species = labsticker.SuggestAnimalID(cage.Strain)
	}
	if strings.TrimSpace(cage.Status) == "" {
		cage.Status = "active"
	}
	now := time.Now()
	cage.UpdatedAt = now.Format("2006-01-02 15:04")

	idx := -1
	if strings.TrimSpace(cage.ID) != "" {
		for i := range cages {
			if cages[i].ID == cage.ID {
				idx = i
				break
			}
		}
	}
	if idx >= 0 {
		if strings.TrimSpace(cage.CageCode) == "" {
			cage.CageCode = cages[idx].CageCode
		}
		if strings.TrimSpace(cage.RackPos) == "" {
			cage.RackPos = cages[idx].RackPos
		}
		cages[idx] = cage
	} else {
		occupiedRacks := make([]string, 0, len(cages))
		for _, cg := range cages {
			if strings.TrimSpace(cg.RackPos) != "" {
				occupiedRacks = append(occupiedRacks, cg.RackPos)
			}
		}
		if strings.TrimSpace(cage.ID) == "" {
			cage.ID = fmt.Sprintf("cage-%d", now.UnixNano())
		}
		if strings.TrimSpace(cage.CageCode) == "" {
			cage.CageCode = fmt.Sprintf("C-%02d", len(cages)+1)
		}
		if strings.TrimSpace(cage.RackPos) == "" {
			cage.RackPos = vivarium.NextRackPosition("", occupiedRacks)
		}
		cages = append(cages, cage)
	}
	if err := a.nousSaveVivariumCages(cages); err != nil {
		return tools.VivariumCage{}, err
	}
	return cage, nil
}

func (a *app) nousDeleteVivariumCage(cageID string) error {
	id := strings.TrimSpace(cageID)
	if id == "" {
		return errors.New("缺少笼卡 ID")
	}
	cages, err := a.loadVivarium()
	if err != nil {
		return err
	}
	kept := make([]tools.VivariumCage, 0, len(cages))
	found := false
	for _, cg := range cages {
		if cg.ID == id {
			found = true
			continue
		}
		kept = append(kept, cg)
	}
	if !found {
		return fmt.Errorf("未找到动物笼卡：%s", id)
	}
	return a.nousSaveVivariumCages(kept)
}

func (a *app) nousSplitVivariumCage(parentID string, splitMale, splitFemale int) (tools.VivariumCage, error) {
	w := a.ensureToolsForBridge()
	if w == nil {
		return tools.VivariumCage{}, errors.New("tools workspace unavailable")
	}
	child, ok := w.SplitVivariumCage(strings.TrimSpace(parentID), splitMale, splitFemale)
	if !ok {
		return tools.VivariumCage{}, fmt.Errorf("分笼失败：请核对笼卡 %q 与分笼雌雄只数", parentID)
	}
	a.notifyDomainMutated("vivarium", "calendar")
	return child, nil
}

func vivariumCageToEngineInput(c tools.VivariumCage) vivarium.CageInput {
	pts := make([]vivarium.WeightPoint, 0, len(c.WeightHistory))
	for _, wp := range c.WeightHistory {
		pts = append(pts, vivarium.WeightPoint{Date: wp.Date, WeightG: wp.WeightG, Note: wp.Note})
	}
	return vivarium.CageInput{
		ID:             c.ID,
		CageCode:       c.CageCode,
		Species:        string(c.Species),
		Strain:         c.Strain,
		Genotype:       c.Genotype,
		Room:           c.Room,
		RackPos:        c.RackPos,
		DOB:            c.DOB,
		ArrivedOn:      c.ArrivedOn,
		QuarantineDays: c.QuarantineDays,
		IACUCNo:        c.IACUCNo,
		IACUCExpiresOn: c.IACUCExpiresOn,
		Status:         c.Status,
		ExperimentRef:  c.ExperimentRef,
		MaleCount:      c.MaleCount,
		FemaleCount:    c.FemaleCount,
		WeightG:        c.WeightG,
		WeightHistory:  pts,
		Milestones:     c.Milestones,
	}
}

func (a *app) nousPlanGB14925BatchCages(template tools.VivariumCage, totalCount int, commit bool) (vivarium.BatchCagePlan, []tools.VivariumCage, error) {
	cages, err := a.loadVivarium()
	if err != nil {
		return vivarium.BatchCagePlan{}, nil, err
	}
	template.Strain = strings.TrimSpace(template.Strain)
	if template.Strain == "" {
		return vivarium.BatchCagePlan{}, nil, errors.New("请输入品系名称")
	}
	if template.Species == "" {
		template.Species = labsticker.SuggestAnimalID(template.Strain)
	}
	occupiedRacks := make([]string, 0, len(cages))
	occupiedCodes := make([]string, 0, len(cages))
	for _, cg := range cages {
		if strings.TrimSpace(cg.RackPos) != "" {
			occupiedRacks = append(occupiedRacks, cg.RackPos)
		}
		if strings.TrimSpace(cg.CageCode) != "" {
			occupiedCodes = append(occupiedCodes, cg.CageCode)
		}
	}
	plan, err := vivarium.PlanGB14925BatchCagesWithCodes(vivariumCageToEngineInput(template), totalCount, occupiedRacks, occupiedCodes)
	if err != nil {
		return vivarium.BatchCagePlan{}, nil, err
	}
	nowStr := time.Now().Format("2006-01-02 15:04")
	created := make([]tools.VivariumCage, 0, len(plan.Cages))
	for _, cgIn := range plan.Cages {
		cg := template
		cg.ID = cgIn.ID
		cg.CageCode = cgIn.CageCode
		cg.RackPos = cgIn.RackPos
		cg.MaleCount = cgIn.MaleCount
		cg.FemaleCount = cgIn.FemaleCount
		cg.Status = cgIn.Status
		cg.UpdatedAt = nowStr
		if len(cgIn.Milestones) > 0 {
			cg.Milestones = append([]vivarium.Milestone(nil), cgIn.Milestones...)
		}
		if len(template.WeightHistory) > 0 {
			cg.WeightHistory = append([]tools.WeightEntry(nil), template.WeightHistory...)
		}
		created = append(created, cg)
	}
	if commit && len(created) > 0 {
		next := append(cages, created...)
		if err := a.nousSaveVivariumCages(next); err != nil {
			return plan, nil, err
		}
	}
	return plan, created, nil
}

func (a *app) nousRecordVivariumWeigh(cageID string, weightsByAnimal map[int]float64, avgWeightG float64, note string) (tools.VivariumCage, error) {
	cages, err := a.loadVivarium()
	if err != nil {
		return tools.VivariumCage{}, err
	}
	id := strings.TrimSpace(cageID)
	idx := -1
	for i := range cages {
		if cages[i].ID == id || strings.EqualFold(strings.TrimSpace(cages[i].CageCode), id) {
			idx = i
			break
		}
	}
	if idx < 0 {
		return tools.VivariumCage{}, fmt.Errorf("未找到动物笼卡：%s", cageID)
	}

	cg := cages[idx]
	now := time.Now()
	nowStr := now.Format("2006-01-02 15:04")
	today := now.Format("2006-01-02")

	if len(weightsByAnimal) > 0 {
		byIdx := map[int]vivarium.IndividualWeight{}
		for _, iw := range cg.IndividualWeights {
			byIdx[iw.AnimalIndex] = iw
		}
		for aIdx, wt := range weightsByAnimal {
			if wt <= 0 {
				continue
			}
			iw := byIdx[aIdx]
			iw.AnimalIndex = aIdx
			if iw.AnimalID == "" {
				iw.AnimalID = fmt.Sprintf("#%d", aIdx)
			}
			if iw.BaselineG <= 0 {
				if cg.WeightG > 0 {
					iw.BaselineG = cg.WeightG
				} else {
					iw.BaselineG = wt
				}
			}
			iw.CurrentG = math.Round(wt*10) / 10
			iw.UpdatedAt = nowStr
			byIdx[aIdx] = iw
		}
		keys := make([]int, 0, len(byIdx))
		for k := range byIdx {
			keys = append(keys, k)
		}
		sort.Ints(keys)
		merged := make([]vivarium.IndividualWeight, 0, len(keys))
		var sum float64
		var cnt int
		for _, k := range keys {
			iw := byIdx[k]
			merged = append(merged, iw)
			if iw.CurrentG > 0 {
				sum += iw.CurrentG
				cnt++
			}
		}
		cg.IndividualWeights = merged
		if cnt > 0 && avgWeightG <= 0 {
			avgWeightG = math.Round((sum/float64(cnt))*10) / 10
		}
		if strings.TrimSpace(note) == "" && cnt > 0 {
			note = fmt.Sprintf("个体连续称重(%d只)", cnt)
		}
	}

	if avgWeightG <= 0 {
		return tools.VivariumCage{}, errors.New("请输入有效的正数体重（g）")
	}
	avgWeightG = math.Round(avgWeightG*10) / 10
	cg.WeightG = avgWeightG
	updatedToday := false
	for i := range cg.WeightHistory {
		if cg.WeightHistory[i].Date == today {
			cg.WeightHistory[i].WeightG = avgWeightG
			if strings.TrimSpace(note) != "" {
				cg.WeightHistory[i].Note = strings.TrimSpace(note)
			}
			updatedToday = true
			break
		}
	}
	if !updatedToday {
		cg.WeightHistory = append(cg.WeightHistory, tools.WeightEntry{
			Date:    today,
			WeightG: avgWeightG,
			Note:    strings.TrimSpace(note),
		})
	}
	cg.UpdatedAt = nowStr
	cages[idx] = cg
	if err := a.nousSaveVivariumCages(cages); err != nil {
		return tools.VivariumCage{}, err
	}
	return cg, nil
}

func (a *app) nousRecordVivariumAttrition(cageID string, rec vivarium.AttritionRecord) (tools.VivariumCage, error) {
	w := a.ensureToolsForBridge()
	if w == nil {
		return tools.VivariumCage{}, errors.New("tools workspace unavailable")
	}
	resolved := a.resolveVivariumCageID(w, cageID)
	if !w.RecordVivariumAttrition(resolved, rec) {
		return tools.VivariumCage{}, fmt.Errorf("登记减员失败：笼卡 %q 不存在或存栏已为 0", cageID)
	}
	var updated tools.VivariumCage
	for _, cg := range w.VivariumCages {
		if cg.ID == resolved {
			updated = cg
			break
		}
	}
	a.notifyDomainMutated("vivarium", "calendar")
	return updated, nil
}

func (a *app) nousToggleVivariumMilestone(cageID, milestoneID string) (string, bool, error) {
	w := a.ensureToolsForBridge()
	if w == nil {
		return "", false, errors.New("tools workspace unavailable")
	}
	resolved := a.resolveVivariumCageID(w, cageID)
	title, done := w.ToggleVivariumMilestoneDone(resolved, strings.TrimSpace(milestoneID))
	if title == "" {
		return "", false, fmt.Errorf("未找到笼卡 %q 的里程碑 %q", cageID, milestoneID)
	}
	a.notifyDomainMutated("vivarium", "calendar")
	return title, done, nil
}

func (a *app) nousShiftVivariumMilestones(cageIDs []string, deltaDays int) (int, error) {
	if deltaDays == 0 {
		return 0, nil
	}
	cages, err := a.loadVivarium()
	if err != nil {
		return 0, err
	}
	targetIDs := cageIDs
	if len(targetIDs) == 0 {
		targetIDs = a.nousSelectedVivariumCageIDs()
	}
	if len(targetIDs) == 0 {
		return 0, errors.New("请指定至少 1 个笼位")
	}
	targetSet := make(map[string]bool, len(targetIDs))
	for _, id := range targetIDs {
		if t := strings.TrimSpace(id); t != "" {
			targetSet[t] = true
		}
	}
	idxs := make([]int, 0, len(targetSet))
	inputs := make([]vivarium.CageInput, 0, len(targetSet))
	prevDates := make([][]string, 0, len(targetSet))
	for i := range cages {
		if targetSet[cages[i].ID] || targetSet[cages[i].CageCode] {
			idxs = append(idxs, i)
			inputs = append(inputs, vivariumCageToEngineInput(cages[i]))
			ds := make([]string, len(cages[i].Milestones))
			for j, ms := range cages[i].Milestones {
				ds[j] = ms.DateYMD
			}
			prevDates = append(prevDates, ds)
		}
	}
	if len(inputs) == 0 {
		return 0, errors.New("未找到匹配的笼位")
	}
	updated, err := vivarium.ShiftCageMilestones(inputs, deltaDays)
	if err != nil {
		return 0, err
	}
	shifted := 0
	for k, cageIdx := range idxs {
		for j := range updated[k].Milestones {
			if j < len(prevDates[k]) && updated[k].Milestones[j].DateYMD != prevDates[k][j] {
				shifted++
			}
		}
		cages[cageIdx].Milestones = updated[k].Milestones
	}
	if shifted > 0 {
		if err := a.nousSaveVivariumCages(cages); err != nil {
			return 0, err
		}
	}
	return shifted, nil
}

func (a *app) nousApplyVivariumTemplate(cageIDs []string, tpl vivarium.ScheduleTemplate, startDateYMD string) (int, error) {
	cages, err := a.loadVivarium()
	if err != nil {
		return 0, err
	}
	targetIDs := cageIDs
	if len(targetIDs) == 0 {
		targetIDs = a.nousSelectedVivariumCageIDs()
	}
	if len(targetIDs) == 0 {
		return 0, errors.New("请指定至少 1 个笼位")
	}
	targetSet := make(map[string]bool, len(targetIDs))
	for _, id := range targetIDs {
		if t := strings.TrimSpace(id); t != "" {
			targetSet[t] = true
		}
	}
	idxs := make([]int, 0, len(targetSet))
	inputs := make([]vivarium.CageInput, 0, len(targetSet))
	for i := range cages {
		if targetSet[cages[i].ID] || targetSet[cages[i].CageCode] {
			idxs = append(idxs, i)
			inputs = append(inputs, vivariumCageToEngineInput(cages[i]))
		}
	}
	if len(inputs) == 0 {
		return 0, errors.New("未找到匹配的笼位")
	}
	updated, err := vivarium.ApplyScheduleTemplate(inputs, tpl, startDateYMD)
	if err != nil {
		return 0, err
	}
	for k, cageIdx := range idxs {
		cages[cageIdx].Milestones = updated[k].Milestones
	}
	if err := a.nousSaveVivariumCages(cages); err != nil {
		return 0, err
	}
	return len(idxs), nil
}

func (a *app) nousHarvestVivariumToCryoBox(cageIDs []string, animalIndicesByCage map[string][]int, tissues []string, targetBoxID string) ([]vivarium.HarvestCryoRef, error) {
	cages, err := a.loadVivarium()
	if err != nil {
		return nil, err
	}
	boxes, err := a.loadPantryBoxes()
	if err != nil {
		return nil, err
	}
	metaMap, err := a.loadPantryMeta()
	if err != nil {
		return nil, err
	}
	if metaMap == nil {
		metaMap = map[string]tools.PantryItemMeta{}
	}

	var box tools.PantryBox
	hasBox := false
	wantBox := strings.TrimSpace(targetBoxID)
	for _, bx := range boxes {
		if wantBox != "" && bx.ID == wantBox {
			box = bx
			hasBox = true
			break
		}
	}
	if !hasBox && wantBox == "" {
		for _, bx := range boxes {
			if bx.ZoneKey == "-80" || bx.ZoneKey == "-196" {
				box = bx
				hasBox = true
				break
			}
		}
	}
	if !hasBox {
		spec := tools.LookupPantryBoxSpec(tools.BoxCryo9x9)
		box = tools.PantryBox{
			ID:      fmt.Sprintf("box-%d", time.Now().UnixNano()%1000000),
			Name:    "动物取材冻存盒",
			Kind:    tools.BoxCryo9x9,
			ZoneKey: "-80",
			Rows:    spec.DefaultRows,
			Cols:    spec.DefaultCols,
		}
		boxes = append(boxes, box)
		if err := a.savePantryBoxes(boxes); err != nil {
			return nil, err
		}
	}

	occupied := make([]vivarium.ExistingSlotItem, 0, len(metaMap))
	for _, m := range metaMap {
		if m.BoxID != box.ID {
			continue
		}
		for _, sl := range tools.ItemBoxSlots(m) {
			occupied = append(occupied, vivarium.ExistingSlotItem{
				BoxID: box.ID,
				Slot:  sl,
			})
		}
	}

	cageIdxByID := make(map[string]int, len(cages))
	for i, cg := range cages {
		cageIdxByID[cg.ID] = i
	}
	boxSpec := vivarium.CryoBoxSpec{
		ID:   box.ID,
		Name: box.Name,
		Rows: box.Rows,
		Cols: box.Cols,
	}

	var allRefs []vivarium.HarvestCryoRef
	for _, rawCID := range cageIDs {
		cid := strings.TrimSpace(rawCID)
		cIdx, ok := cageIdxByID[cid]
		if !ok {
			for i, cg := range cages {
				if strings.EqualFold(cg.CageCode, cid) {
					cIdx = i
					cid = cg.ID
					ok = true
					break
				}
			}
		}
		if !ok {
			return nil, fmt.Errorf("未找到动物笼卡：%s", rawCID)
		}
		cg := cages[cIdx]
		indices := animalIndicesByCage[cid]
		if len(indices) == 0 {
			indices = animalIndicesByCage[cg.CageCode]
		}
		if len(indices) == 0 {
			total := max(1, cg.TotalAnimals())
			indices = make([]int, total)
			for k := 0; k < total; k++ {
				indices[k] = k + 1
			}
		}
		refs, allocErr := vivarium.AllocateHarvestCryoSlots(vivariumCageToEngineInput(cg), indices, tissues, boxSpec, occupied)
		if allocErr != nil {
			return nil, allocErr
		}
		for _, r := range refs {
			occupied = append(occupied, vivarium.ExistingSlotItem{BoxID: box.ID, Slot: r.BoxSlot})
			allRefs = append(allRefs, r)
		}
	}
	if len(allRefs) == 0 {
		return nil, errors.New("请至少选择 1 只动物和 1 种取材组织")
	}

	nowStr := time.Now().Format("2006-01-02 15:04")
	for i := range allRefs {
		ref := &allRefs[i]
		loc := tools.FormatBoxLocation(box.ZoneKey, box.Name, ref.BoxSlot)
		saved, uErr := a.localUpsertPantry(runs.PantryUpsert{
			Name:        ref.ItemName,
			Location:    loc,
			PurchasedOn: ref.HarvestedOn,
		})
		if uErr != nil {
			return nil, uErr
		}
		ref.ItemID = saved.ID
		traceLine := vivarium.FormatTraceLine(*ref)
		m := metaMap[saved.ID]
		m.ItemType = "biosample"
		m.SampleKind = "tissue"
		m.VesselID = labsticker.VesselCryovial2
		m.BoxID = box.ID
		m.BoxSlot = ref.BoxSlot
		m.BoxSlots = []string{ref.BoxSlot}
		m.FrozenOn = ref.HarvestedOn
		m.RemainingQty = 1
		m.QtyUnit = "管"
		m.Notes = fmt.Sprintf("%s\n来源 @cage.%s %s · %s", traceLine, ref.SourceCageCode, ref.SourceAnimalID, ref.TissueType)
		metaMap[saved.ID] = m

		if cIdx, ok := cageIdxByID[ref.SourceCageID]; ok {
			cages[cIdx].HarvestRefs = append(cages[cIdx].HarvestRefs, *ref)
			cages[cIdx].UpdatedAt = nowStr
		}
	}
	if err := a.savePantryMeta(metaMap); err != nil {
		return nil, err
	}
	if err := a.nousSaveVivariumCages(cages); err != nil {
		return nil, err
	}
	a.notifyDomainMutated("vivarium", "pantry", "calendar")
	return allRefs, nil
}

func (a *app) nousSelectedVivariumCageIDs() []string {
	w := a.ensureToolsForBridge()
	if w == nil {
		return nil
	}
	out := w.SelectedVivariumCageIDs()
	sort.Strings(out)
	return out
}

func (a *app) nousSetVivariumCageSelection(ids []string) {
	w := a.ensureToolsForBridge()
	if w == nil {
		return
	}
	a.postUI(func() {
		w.SelectVivariumCageIDs(ids)
		a.invalidateUI()
	})
}

func (a *app) nousToggleVivariumCageSelection(cageID string) bool {
	w := a.ensureToolsForBridge()
	if w == nil || strings.TrimSpace(cageID) == "" {
		return false
	}
	id := strings.TrimSpace(cageID)
	w.ToggleVivariumCageSelection(id)
	a.invalidateUI()
	for _, sel := range w.SelectedVivariumCageIDs() {
		if sel == id {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// 3B. Pantry & Boxes Domain Bridge Helpers (Real `<Vault>/.asterlab/pantry.jsonl`)
// ---------------------------------------------------------------------------

type nousPantrySnapshot struct {
	Ledger runs.PantryLedger
	Meta   map[string]tools.PantryItemMeta
	Boxes  []tools.PantryBox
}

func (a *app) nousListPantry() (nousPantrySnapshot, error) {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	store, err := loadPantryStore(a.pantryDataDir())
	if err != nil {
		return nousPantrySnapshot{}, err
	}
	items := make([]runs.PantryItem, 0, len(store.Items))
	for _, it := range store.Items {
		items = append(items, computePantryDerived(it, today))
	}
	meta := make(map[string]tools.PantryItemMeta, len(store.Meta))
	for k, v := range store.Meta {
		meta[k] = v
	}
	boxes := make([]tools.PantryBox, len(store.Boxes))
	copy(boxes, store.Boxes)
	return nousPantrySnapshot{
		Ledger: runs.PantryLedger{
			AsOf:           today.Format("2006-01-02"),
			NearExpiryDays: pantryNearExpiryWindowDays,
			Items:          items,
		},
		Meta:  meta,
		Boxes: boxes,
	}, nil
}

func (a *app) nousUpsertPantryItem(input runs.PantryUpsert, meta *tools.PantryItemMeta) (runs.PantryItem, tools.PantryItemMeta, error) {
	saved, err := a.localUpsertPantry(input)
	if err != nil {
		return runs.PantryItem{}, tools.PantryItemMeta{}, err
	}
	allMeta, err := a.loadPantryMeta()
	if err != nil {
		return saved, tools.PantryItemMeta{}, err
	}
	if allMeta == nil {
		allMeta = map[string]tools.PantryItemMeta{}
	}
	var savedMeta tools.PantryItemMeta
	if meta != nil {
		allMeta[saved.ID] = *meta
		if err := a.savePantryMeta(allMeta); err != nil {
			return saved, tools.PantryItemMeta{}, err
		}
		savedMeta = *meta
	} else {
		savedMeta = allMeta[saved.ID]
	}
	a.notifyDomainMutated("pantry", "calendar")
	return saved, savedMeta, nil
}

func (a *app) nousDeletePantryItem(itemID string, expectedRevision *int64) error {
	if err := a.localDeletePantry(runs.PantryDelete{
		ID:               strings.TrimSpace(itemID),
		ExpectedRevision: expectedRevision,
	}); err != nil {
		return err
	}
	a.notifyDomainMutated("pantry", "calendar")
	return nil
}

func (a *app) nousDispensePantryItem(itemID string, delta float64, unit, operator string) error {
	w := a.ensureToolsForBridge()
	if w == nil {
		return errors.New("tools workspace unavailable")
	}
	resolved := a.resolvePantryItemID(w, itemID)
	if err := w.QuickDispensePantryItem(resolved, delta, unit, operator); err != nil {
		return err
	}
	a.notifyDomainMutated("pantry", "calendar")
	return nil
}

func (a *app) nousDiscardPantryItem(itemID, operator string) error {
	w := a.ensureToolsForBridge()
	if w == nil {
		return errors.New("tools workspace unavailable")
	}
	resolved := a.resolvePantryItemID(w, itemID)
	if err := w.DiscardPantryItem(resolved, operator); err != nil {
		return err
	}
	a.notifyDomainMutated("pantry", "calendar")
	return nil
}

func (a *app) nousBatchRelocatePantry(ids []string, zoneKey, customLocation string) (int, error) {
	w := a.ensureToolsForBridge()
	if w == nil {
		return 0, errors.New("tools workspace unavailable")
	}
	prevSel := w.SelectedPantryIDs()
	if len(ids) > 0 {
		resolved := make([]string, 0, len(ids))
		for _, id := range ids {
			resolved = append(resolved, a.resolvePantryItemID(w, id))
		}
		w.SelectPantryIDs(resolved)
		defer w.SelectPantryIDs(prevSel)
	}
	moved, err := w.BatchRelocateSelectedPantry(zoneKey, customLocation)
	if err != nil {
		return moved, err
	}
	a.notifyDomainMutated("pantry", "calendar")
	return moved, nil
}

func (a *app) nousBatchDepletePantry(ids []string) (int, error) {
	w := a.ensureToolsForBridge()
	if w == nil {
		return 0, errors.New("tools workspace unavailable")
	}
	prevSel := w.SelectedPantryIDs()
	if len(ids) > 0 {
		resolved := make([]string, 0, len(ids))
		for _, id := range ids {
			resolved = append(resolved, a.resolvePantryItemID(w, id))
		}
		w.SelectPantryIDs(resolved)
		defer w.SelectPantryIDs(prevSel)
	}
	count, err := w.BatchMarkDepletedSelectedPantry()
	if err != nil {
		return count, err
	}
	a.notifyDomainMutated("pantry", "calendar")
	return count, nil
}

func (a *app) nousUpsertPantryBox(box tools.PantryBox) (tools.PantryBox, error) {
	box.Name = strings.TrimSpace(box.Name)
	if box.Name == "" {
		return tools.PantryBox{}, errors.New("请输入收纳盒名称")
	}
	spec := tools.LookupPantryBoxSpec(box.Kind)
	if box.Kind == "" {
		box.Kind = spec.Kind
	}
	if box.ZoneKey == "" {
		box.ZoneKey = spec.DefaultZone
	}
	if box.Rows <= 0 {
		box.Rows = spec.DefaultRows
	}
	if box.Cols <= 0 {
		box.Cols = spec.DefaultCols
	}

	boxes, err := a.loadPantryBoxes()
	if err != nil {
		return tools.PantryBox{}, err
	}
	idx := -1
	if strings.TrimSpace(box.ID) != "" {
		for i := range boxes {
			if boxes[i].ID == box.ID {
				idx = i
				break
			}
		}
	}
	if idx >= 0 {
		boxes[idx] = box
	} else {
		if strings.TrimSpace(box.ID) == "" {
			box.ID = fmt.Sprintf("box-%d", time.Now().UnixNano()%1000000)
		}
		boxes = append(boxes, box)
	}
	if err := a.savePantryBoxes(boxes); err != nil {
		return tools.PantryBox{}, err
	}
	a.notifyDomainMutated("pantry")
	return box, nil
}

func (a *app) nousDeletePantryBox(boxID string) error {
	w := a.ensureToolsForBridge()
	if w == nil {
		return errors.New("tools workspace unavailable")
	}
	if err := w.DeletePantryBox(strings.TrimSpace(boxID)); err != nil {
		return err
	}
	a.notifyDomainMutated("pantry")
	return nil
}

func (a *app) nousPlacePantryInBoxSlots(itemID, boxID string, slots []string, appendSlot bool) error {
	w := a.ensureToolsForBridge()
	if w == nil {
		return errors.New("tools workspace unavailable")
	}
	if len(slots) == 0 {
		return errors.New("请指定至少一个盒位坐标")
	}
	resolved := a.resolvePantryItemID(w, itemID)
	for i, sl := range slots {
		appendThis := appendSlot || i > 0
		if err := w.PlaceReagentInBoxSlot(resolved, strings.TrimSpace(boxID), sl, appendThis); err != nil {
			return err
		}
	}
	a.notifyDomainMutated("pantry")
	return nil
}

func (a *app) nousMovePantryBoxSlot(itemID, boxID, fromSlot, toSlot string) error {
	w := a.ensureToolsForBridge()
	if w == nil {
		return errors.New("tools workspace unavailable")
	}
	resolved := a.resolvePantryItemID(w, itemID)
	if err := w.MoveReagentSlot(resolved, strings.TrimSpace(boxID), fromSlot, toSlot); err != nil {
		return err
	}
	a.notifyDomainMutated("pantry")
	return nil
}

func (a *app) nousRemovePantryBoxSlots(itemID, boxID string, slots []string) ([]string, error) {
	w := a.ensureToolsForBridge()
	if w == nil {
		return nil, errors.New("tools workspace unavailable")
	}
	wantBox := strings.TrimSpace(boxID)
	wantItem := ""
	if strings.TrimSpace(itemID) != "" {
		wantItem = a.resolvePantryItemID(w, itemID)
	}
	removeSet := make(map[string]bool, len(slots))
	for _, sl := range slots {
		if norm := tools.NormalizeBoxSlot(sl); norm != "" {
			removeSet[norm] = true
		}
	}
	// Collect matching targets first so mutating PantryMeta doesn't race iteration.
	type target struct {
		id           string
		matchedSlots []string
		removeAll    bool
	}
	var targets []target
	for id, m := range w.PantryMeta {
		if wantBox != "" && m.BoxID != wantBox {
			continue
		}
		if wantItem != "" && id != wantItem {
			continue
		}
		curSlots := tools.ItemBoxSlots(m)
		if len(curSlots) == 0 && m.BoxID == "" {
			continue
		}
		if len(removeSet) == 0 {
			targets = append(targets, target{id: id, removeAll: true})
			continue
		}
		var hit []string
		for _, sl := range curSlots {
			if removeSet[tools.NormalizeBoxSlot(sl)] {
				hit = append(hit, sl)
			}
		}
		if len(hit) > 0 {
			targets = append(targets, target{
				id:           id,
				matchedSlots: hit,
				removeAll:    len(hit) >= len(curSlots),
			})
		}
	}
	var aff []string
	for _, tgt := range targets {
		if tgt.removeAll {
			if err := w.RemoveReagentFromBox(tgt.id); err != nil {
				return aff, err
			}
		} else {
			for _, sl := range tgt.matchedSlots {
				if err := w.RemoveSlotFromReagent(tgt.id, sl); err != nil {
					return aff, err
				}
			}
		}
		aff = append(aff, tgt.id)
	}
	if len(aff) > 0 {
		a.notifyDomainMutated("pantry")
	}
	return aff, nil
}

func (a *app) nousSelectedPantryIDs() []string {
	w := a.ensureToolsForBridge()
	if w == nil {
		return nil
	}
	return w.SelectedPantryIDs()
}

func (a *app) nousSelectPantryIDs(ids []string) {
	w := a.ensureToolsForBridge()
	if w == nil {
		return
	}
	a.postUI(func() {
		w.SelectPantryIDs(ids)
		a.invalidateUI()
	})
}

func (a *app) nousExportPantry(scope tools.PantryExportScope, format string, selectedOnly bool) (filename string, data []byte, savedPath string, rowCount int, err error) {
	w := a.ensureToolsForBridge()
	if w == nil {
		return "", nil, "", 0, errors.New("tools workspace unavailable")
	}
	return w.ExportPantryData(scope, format, selectedOnly)
}

func (a *app) nousTraceAnimalFromPantryItem(itemID string) (vivarium.HarvestCryoRef, bool) {
	w := a.ensureToolsForBridge()
	if w == nil {
		return vivarium.HarvestCryoRef{}, false
	}
	return w.TraceAnimalFromPantryItem(a.resolvePantryItemID(w, itemID))
}

// ---------------------------------------------------------------------------
// 3C. Calendar Domain Bridge Helpers
// ---------------------------------------------------------------------------

type nousCalendarSnapshot struct {
	Events      []schedule.Event
	Experiments []shell.ExperimentItem
}

func (a *app) nousListCalendarEvents() nousCalendarSnapshot {
	if a == nil {
		return nousCalendarSnapshot{}
	}
	a.ensureToolsForBridge()
	if a.vault != nil && a.shell != nil {
		nextVaultSig, nextPantrySig := computeVaultDiskSignatures(a.vault.Root)
		vaultDirty := a.lastVaultSig == "" || nextVaultSig != a.lastVaultSig || (len(a.shell.VaultFiles) == 0 && len(a.shell.Experiments) == 0)
		pantryDirty := a.lastPantrySig == "" || nextPantrySig != a.lastPantrySig
		if vaultDirty {
			a.refreshVaultTreeAndCalendar()
			a.lastVaultSig = nextVaultSig
			a.lastPantrySig = nextPantrySig
		} else if pantryDirty || len(a.shell.CalendarEvents) == 0 {
			a.syncCalendarEventsToShell()
			a.lastPantrySig = nextPantrySig
		}
	} else {
		a.syncCalendarEventsToShell()
	}
	if a.shell == nil {
		return nousCalendarSnapshot{}
	}
	evs := make([]schedule.Event, len(a.shell.CalendarEvents))
	copy(evs, a.shell.CalendarEvents)
	exps := make([]shell.ExperimentItem, len(a.shell.Experiments))
	copy(exps, a.shell.Experiments)
	return nousCalendarSnapshot{
		Events:      evs,
		Experiments: exps,
	}
}

func (a *app) nousRescheduleExperiment(relPath, newDateYMD, newStartHHMM string, cascade bool) error {
	dateArg := strings.TrimSpace(newDateYMD)
	if cascade && dateArg != "" && !strings.HasPrefix(dateArg, "cascade:") {
		dateArg = "cascade:" + dateArg
	}
	if err := a.rescheduleExperiment(strings.TrimSpace(relPath), dateArg, strings.TrimSpace(newStartHHMM)); err != nil {
		return err
	}
	a.notifyDomainMutated("calendar", "vault", "vivarium")
	return nil
}

func (a *app) nousToggleCalendarEventDone(ev schedule.Event) (string, bool, error) {
	if ev.Domain != schedule.DomainVivarium || strings.TrimSpace(ev.MilestoneID) == "" {
		return "", false, errors.New("仅支持切换动物房里程碑日程的完成状态")
	}
	return a.nousToggleVivariumMilestone(ev.SourceID, ev.MilestoneID)
}

func (a *app) nousCreateExperimentOnDate(folderRel, dateYMD, startTimeHHMM string) (string, error) {
	if a == nil || a.vault == nil {
		return "", errors.New("未打开本地实验库")
	}
	rel := a.createBlankExperimentAt(strings.TrimSpace(folderRel), strings.TrimSpace(dateYMD), strings.TrimSpace(startTimeHHMM))
	if strings.TrimSpace(rel) == "" {
		return "", errors.New("创建实验文档失败")
	}
	a.notifyDomainMutated("calendar", "vault")
	return rel, nil
}

// ---------------------------------------------------------------------------
// 3D. Lab Gallery Domain Bridge Helpers (Real `.asterphoto.json` Sidecars)
// ---------------------------------------------------------------------------

func (a *app) nousListGalleryPhotos(bucket string) ([]scicamera.GalleryItem, error) {
	if a == nil || a.vault == nil {
		return nil, errors.New("未打开本地实验库")
	}
	all := a.scanVaultGallery()
	wantBucket := strings.ToLower(strings.TrimSpace(bucket))
	if wantBucket == "" || wantBucket == "all" {
		return all, nil
	}
	out := make([]scicamera.GalleryItem, 0, len(all))
	for _, it := range all {
		if it.EffectiveBucket() == wantBucket {
			out = append(out, it)
		}
	}
	return out, nil
}

func (a *app) nousSelectedGalleryIDs() []string {
	if a == nil || a.labGallery == nil {
		return nil
	}
	if id := strings.TrimSpace(a.labGallery.selectedID); id != "" {
		return []string{id}
	}
	return nil
}

// SelectGalleryIDs updates the live Gallery UI selection (implements nousadapter.GallerySelectionBridge).
func (a *app) SelectGalleryIDs(ids []string, add bool) error {
	return a.nousSelectGalleryIDs(ids, add)
}

func (a *app) nousSelectGalleryIDs(ids []string, add bool) error {
	if a == nil {
		return nil
	}
	cleaned := make([]string, 0, len(ids))
	for _, raw := range ids {
		if t := strings.TrimSpace(raw); t != "" {
			cleaned = append(cleaned, t)
		}
	}
	a.postUI(func() {
		g := a.ensureLabGallery()
		if len(g.items) == 0 && a.vault != nil {
			g.dirty = true
			a.refreshLabGallery()
		}
		if len(cleaned) == 0 {
			if !add {
				g.selectedID = ""
			}
		} else {
			target := cleaned[len(cleaned)-1]
			matched := target
			for _, it := range g.items {
				if strings.EqualFold(it.LabPhotoID, target) {
					matched = it.LabPhotoID
					g.bucket = it.EffectiveBucket()
					break
				}
			}
			g.selectedID = matched
		}
		if a.shell != nil {
			a.shell.SyncNousContext()
		}
		a.invalidateUI()
	})
	return nil
}

func (a *app) nousUpdateGalleryPhotoMeta(labPhotoID string, mutate func(*scicamera.PhotoMetadata)) (scicamera.PhotoMetadata, error) {
	if a == nil || a.vault == nil {
		return scicamera.PhotoMetadata{}, errors.New("未打开本地实验库")
	}
	id := strings.TrimSpace(labPhotoID)
	if id == "" {
		return scicamera.PhotoMetadata{}, errors.New("缺少照片 ID")
	}
	key := id
	for _, it := range a.scanVaultGallery() {
		if strings.EqualFold(it.LabPhotoID, id) && it.RelPath != "" {
			key = it.RelPath
			break
		}
	}
	meta, _, err := scicamera.UpdateGalleryMeta(a.vault.Root, key, func(m *scicamera.PhotoMetadata) {
		if m.LabPhotoID == "" {
			m.LabPhotoID = id
		}
		if mutate != nil {
			mutate(m)
		}
	})
	if err != nil {
		return scicamera.PhotoMetadata{}, err
	}
	a.notifyDomainMutated("gallery")
	return meta, nil
}

func (a *app) nousLinkGalleryPhotoToDoc(labPhotoID, docPath string) (bool, error) {
	if strings.TrimSpace(docPath) == "" {
		return false, errors.New("缺少关联实验文档路径")
	}
	changed := false
	_, err := a.nousUpdateGalleryPhotoMeta(labPhotoID, func(meta *scicamera.PhotoMetadata) {
		changed = scicamera.AddRefDoc(meta, docPath)
	})
	return changed, err
}

func (a *app) nousPickGalleryStackBest(labPhotoID string) error {
	if a == nil || a.vault == nil {
		return errors.New("未打开本地实验库")
	}
	id := strings.TrimSpace(labPhotoID)
	if id == "" {
		return errors.New("缺少照片 ID")
	}
	items := a.scanVaultGallery()
	stacks := scicamera.BuildSampleStacks(items)
	for _, st := range stacks {
		for _, sh := range st.Items {
			if strings.EqualFold(sh.LabPhotoID, id) {
				a.pickStackBest(st, sh.LabPhotoID)
				a.notifyDomainMutated("gallery")
				return nil
			}
		}
	}
	// Standalone photo not grouped into a multi-shot stack: mark directly as pick.
	_, err := a.nousUpdateGalleryPhotoMeta(id, func(meta *scicamera.PhotoMetadata) {
		meta.Experiment.PickStatus = scicamera.PickStatusPick
	})
	return err
}

func (a *app) nousRefreshGallery() {
	if a == nil {
		return
	}
	a.notifyDomainMutated("gallery")
}

// ---------------------------------------------------------------------------
// 3E. Key Resources Table (KRT) Domain Bridge Helpers
// ---------------------------------------------------------------------------

func (a *app) nousExtractKRT(scope, relPath, folderRel string) (labio.KRTResult, error) {
	if a == nil || a.vault == nil {
		return labio.KRTResult{}, errors.New("未打开本地实验库")
	}
	normScope := strings.ToLower(strings.TrimSpace(scope))
	curRel := filepath.ToSlash(strings.TrimSpace(relPath))
	if curRel == "" {
		curRel = filepath.ToSlash(strings.TrimSpace(a.activeDocRelPath()))
	}
	curDir := filepath.ToSlash(strings.TrimSpace(folderRel))
	if curDir == "" && curRel != "" {
		d := filepath.ToSlash(filepath.Dir(curRel))
		if d != "." {
			curDir = d
		}
	}
	if normScope == "" {
		if curRel != "" {
			normScope = krtScopeCurrent
		} else {
			normScope = krtScopeAll
		}
	}
	docs, _, _ := a.collectKRTDocs(normScope, curRel, curDir)
	pantrySnap, cageSnap := a.collectKRTPantryAndCages(docs, normScope)
	res := labio.ExtractKRT(labio.KRTExtractInput{
		Docs:   docs,
		Pantry: pantrySnap,
		Cages:  cageSnap,
	})
	return res, nil
}

func (a *app) nousSyncKRTToPantry(rows []labio.KRTRow) (int, error) {
	updated, err := a.syncKRTToPantry(rows)
	if err != nil {
		return 0, err
	}
	if updated > 0 {
		a.notifyDomainMutated("pantry", "krt")
	}
	return updated, nil
}

func (a *app) nousExportKRT(scope, relPath, folderRel, format string, syncToPantry bool) (filename string, data []byte, savedPath string, rowCount int, syncedCount int, err error) {
	res, err := a.nousExtractKRT(scope, relPath, folderRel)
	if err != nil {
		return "", nil, "", 0, 0, err
	}
	rows := res.Rows
	labio.ComputeKRTMissing(rows)
	rowCount = len(rows)

	if syncToPantry {
		n, sErr := a.nousSyncKRTToPantry(rows)
		if sErr != nil {
			return "", nil, "", rowCount, 0, sErr
		}
		syncedCount = n
	}

	stamp := time.Now().Format("20060102")
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "", "md", "markdown":
		filename = fmt.Sprintf("key_resources_table_%s.md", stamp)
		data = []byte(labio.RenderKRTMarkdown(rows))
		savedPath, err = a.savePantryExport(filename, "text/markdown", data)
		return filename, data, savedPath, rowCount, syncedCount, err
	case "csv":
		filename = fmt.Sprintf("key_resources_table_%s.csv", stamp)
		data = labio.RenderKRTCSV(rows)
		savedPath, err = a.savePantryExport(filename, "text/csv", data)
		return filename, data, savedPath, rowCount, syncedCount, err
	case "docx", "word":
		filename = fmt.Sprintf("key_resources_table_%s.docx", stamp)
		data, err = labio.RenderKRTWordDOCX("Key Resources Table (论文材料表)", rows)
		if err != nil {
			return "", nil, "", rowCount, syncedCount, err
		}
		savedPath, err = a.savePantryExport(filename, "application/vnd.openxmlformats-officedocument.wordprocessingml.document", data)
		return filename, data, savedPath, rowCount, syncedCount, err
	default:
		return "", nil, "", rowCount, syncedCount, fmt.Errorf("不支持的 KRT 导出格式：%s（仅支持 markdown / csv / docx）", format)
	}
}

// ---------------------------------------------------------------------------
// 3F. Vault Config Domain Bridge Helpers (Strict Allowlist, Secret-Blocking)
// ---------------------------------------------------------------------------

var nousSecretConfigFragments = []string{
	"secret", "token", "password", "passwd", "api_key", "apikey",
	"exa_key", "exakey", "private_key", "privatekey", "credential",
	"oauth", "cookie", "bearer", "signing_key",
}

func isSecretConfigKey(key string) bool {
	k := strings.ToLower(strings.TrimSpace(key))
	for _, frag := range nousSecretConfigFragments {
		if strings.Contains(k, frag) {
			return true
		}
	}
	return false
}

// nousReadConfig returns a snapshot of allowlisted, non-secret preferences from
// `<Vault>/.asterlab/config.json`.
func (a *app) nousReadConfig() (map[string]any, error) {
	if a == nil || a.vault == nil {
		return nil, errors.New("未打开本地实验库")
	}
	cfg := a.vault.Config
	liquidGlass := true
	if cfg.LiquidGlass != nil {
		liquidGlass = *cfg.LiquidGlass
	}
	autoArchive := true
	if cfg.AutoArchiveAssets != nil {
		autoArchive = *cfg.AutoArchiveAssets
	}
	mobileAutoHide := true
	if cfg.MobileAutoHideDock != nil {
		mobileAutoHide = *cfg.MobileAutoHideDock
	}
	mobileEditToolbar := true
	if cfg.MobileEditToolbar != nil {
		mobileEditToolbar = *cfg.MobileEditToolbar
	}
	return map[string]any{
		"default_project_dir":   cfg.DefaultProjectDir,
		"hide_assets_in_tree":   cfg.HideAssetsInTree,
		"assets_collapsed":      cfg.AssetsCollapsed,
		"theme_source":          cfg.ThemeSource,
		"theme_preset":          cfg.ThemePreset,
		"liquid_glass":          liquidGlass,
		"text_scale":            cfg.TextScale,
		"density":               cfg.Density,
		"reduce_motion":         cfg.ReduceMotion,
		"default_open_mode":     cfg.DefaultOpenMode,
		"default_plate_format":  cfg.DefaultPlateFormat,
		"default_excess_pct":    cfg.DefaultExcessPct,
		"auto_archive_assets":   autoArchive,
		"template_folder":       a.vault.TemplateFolder(),
		"mobile_pull_action":    cfg.MobilePullAction,
		"mobile_auto_hide_dock": mobileAutoHide,
		"mobile_edit_toolbar":   mobileEditToolbar,
	}, nil
}

func coerceConfigBool(v any) (bool, error) {
	switch val := v.(type) {
	case bool:
		return val, nil
	case string:
		b, err := strconv.ParseBool(strings.TrimSpace(val))
		if err != nil {
			return false, fmt.Errorf("需要布尔值，收到 %q", val)
		}
		return b, nil
	default:
		return false, fmt.Errorf("需要布尔值，收到 %T", v)
	}
}

func coerceConfigInt(v any) (int, error) {
	switch val := v.(type) {
	case int:
		return val, nil
	case int64:
		return int(val), nil
	case float64:
		return int(math.Round(val)), nil
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(val))
		if err != nil {
			return 0, fmt.Errorf("需要整数，收到 %q", val)
		}
		return n, nil
	default:
		return 0, fmt.Errorf("需要整数，收到 %T", v)
	}
}

func coerceConfigFloat32(v any) (float32, error) {
	switch val := v.(type) {
	case float32:
		return val, nil
	case float64:
		return float32(val), nil
	case int:
		return float32(val), nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(val), 32)
		if err != nil {
			return 0, fmt.Errorf("需要数值，收到 %q", val)
		}
		return float32(f), nil
	default:
		return 0, fmt.Errorf("需要数值，收到 %T", v)
	}
}

// nousUpdateConfig validates and applies allowlisted non-secret keys directly
// to `a.vault.Config` via `a.vault.SaveConfig()`, rejecting any secret or
// unknown key.
func (a *app) nousUpdateConfig(patch map[string]any) (map[string]any, error) {
	if a == nil || a.vault == nil {
		return nil, errors.New("未打开本地实验库")
	}
	if len(patch) == 0 {
		return a.nousReadConfig()
	}

	// Pre-validate every key before mutating so invalid patches never partially apply.
	for rawKey := range patch {
		k := strings.ToLower(strings.TrimSpace(rawKey))
		if isSecretConfigKey(k) {
			return nil, fmt.Errorf("安全拦截：禁止通过工作区配置接口读写密钥字段 %q", rawKey)
		}
	}

	nextCfg := a.vault.Config
	var newTemplateFolder string
	hasTemplateFolder := false

	for rawKey, rawVal := range patch {
		k := strings.ToLower(strings.TrimSpace(rawKey))
		switch k {
		case "default_project_dir":
			s, ok := rawVal.(string)
			if !ok {
				return nil, fmt.Errorf("%s 需要字符串", rawKey)
			}
			nextCfg.DefaultProjectDir = strings.TrimSpace(s)
		case "hide_assets_in_tree":
			b, err := coerceConfigBool(rawVal)
			if err != nil {
				return nil, fmt.Errorf("%s：%w", rawKey, err)
			}
			nextCfg.HideAssetsInTree = b
		case "assets_collapsed":
			b, err := coerceConfigBool(rawVal)
			if err != nil {
				return nil, fmt.Errorf("%s：%w", rawKey, err)
			}
			nextCfg.AssetsCollapsed = b
		case "theme_source":
			s, ok := rawVal.(string)
			if !ok {
				return nil, fmt.Errorf("%s 需要字符串", rawKey)
			}
			v := strings.ToLower(strings.TrimSpace(s))
			if v != "system" && v != "light" && v != "dark" {
				return nil, fmt.Errorf("theme_source 仅支持 system / light / dark")
			}
			nextCfg.ThemeSource = v
		case "theme_preset":
			s, ok := rawVal.(string)
			if !ok {
				return nil, fmt.Errorf("%s 需要字符串", rawKey)
			}
			v := strings.ToLower(strings.TrimSpace(s))
			switch v {
			case "paper", "warm", "amber", "zinc", "darkroom":
				nextCfg.ThemePreset = v
			case "aurora", "obsidian":
				nextCfg.ThemePreset = "paper"
			default:
				return nil, fmt.Errorf("theme_preset 仅支持 paper / warm / amber / zinc / darkroom")
			}
		case "liquid_glass":
			b, err := coerceConfigBool(rawVal)
			if err != nil {
				return nil, fmt.Errorf("%s：%w", rawKey, err)
			}
			nextCfg.LiquidGlass = &b
		case "text_scale":
			f, err := coerceConfigFloat32(rawVal)
			if err != nil {
				return nil, fmt.Errorf("%s：%w", rawKey, err)
			}
			if f != 0 && (f < 0.8 || f > 1.5) {
				return nil, fmt.Errorf("text_scale 须为 0（跟随系统）或在 0.8~1.5 之间")
			}
			nextCfg.TextScale = f
		case "density":
			s, ok := rawVal.(string)
			if !ok {
				return nil, fmt.Errorf("%s 需要字符串", rawKey)
			}
			v := strings.ToLower(strings.TrimSpace(s))
			if v != "compact" && v != "default" && v != "comfortable" {
				return nil, fmt.Errorf("density 仅支持 compact / default / comfortable")
			}
			nextCfg.Density = v
		case "reduce_motion":
			b, err := coerceConfigBool(rawVal)
			if err != nil {
				return nil, fmt.Errorf("%s：%w", rawKey, err)
			}
			nextCfg.ReduceMotion = b
		case "default_open_mode":
			s, ok := rawVal.(string)
			if !ok {
				return nil, fmt.Errorf("%s 需要字符串", rawKey)
			}
			v := strings.ToLower(strings.TrimSpace(s))
			if v != "edit" && v != "read" {
				return nil, fmt.Errorf("default_open_mode 仅支持 edit / read")
			}
			nextCfg.DefaultOpenMode = v
		case "default_plate_format":
			n, err := coerceConfigInt(rawVal)
			if err != nil {
				return nil, fmt.Errorf("%s：%w", rawKey, err)
			}
			switch n {
			case 6, 12, 24, 48, 96, 384:
				nextCfg.DefaultPlateFormat = n
			default:
				return nil, fmt.Errorf("default_plate_format 仅支持 6 / 12 / 24 / 48 / 96 / 384")
			}
		case "default_excess_pct":
			n, err := coerceConfigInt(rawVal)
			if err != nil {
				return nil, fmt.Errorf("%s：%w", rawKey, err)
			}
			if n < 0 || n > 100 {
				return nil, fmt.Errorf("default_excess_pct 须在 0~100 之间")
			}
			nextCfg.DefaultExcessPct = n
		case "auto_archive_assets":
			b, err := coerceConfigBool(rawVal)
			if err != nil {
				return nil, fmt.Errorf("%s：%w", rawKey, err)
			}
			nextCfg.AutoArchiveAssets = &b
		case "template_folder":
			s, ok := rawVal.(string)
			if !ok {
				return nil, fmt.Errorf("%s 需要字符串", rawKey)
			}
			newTemplateFolder = strings.TrimSpace(s)
			hasTemplateFolder = true
		case "mobile_pull_action":
			s, ok := rawVal.(string)
			if !ok {
				return nil, fmt.Errorf("%s 需要字符串", rawKey)
			}
			v := strings.ToLower(strings.TrimSpace(s))
			if v != "palette" && v != "new_exp" && v != "calc" && v != "tree" {
				return nil, fmt.Errorf("mobile_pull_action 仅支持 palette / new_exp / calc / tree")
			}
			nextCfg.MobilePullAction = v
		case "mobile_auto_hide_dock":
			b, err := coerceConfigBool(rawVal)
			if err != nil {
				return nil, fmt.Errorf("%s：%w", rawKey, err)
			}
			nextCfg.MobileAutoHideDock = &b
		case "mobile_edit_toolbar":
			b, err := coerceConfigBool(rawVal)
			if err != nil {
				return nil, fmt.Errorf("%s：%w", rawKey, err)
			}
			nextCfg.MobileEditToolbar = &b
		default:
			return nil, fmt.Errorf("不支持的配置项：%q", rawKey)
		}
	}

	a.vault.Config = nextCfg
	if hasTemplateFolder {
		if err := a.vault.SetTemplateFolder(newTemplateFolder); err != nil {
			return nil, err
		}
	} else {
		if err := a.vault.SaveConfig(); err != nil {
			return nil, err
		}
	}
	a.notifyDomainMutated("config")
	return a.nousReadConfig()
}

// validateVaultFileExists checks whether a vault-relative file exists on disk.
func (a *app) validateVaultFileExists(relPath string) bool {
	if a == nil || a.vault == nil || strings.TrimSpace(relPath) == "" {
		return false
	}
	_, err := os.Stat(a.vault.AbsPath(relPath))
	return err == nil
}

// ---------------------------------------------------------------------------
// 4. Concrete nousadapter.WorkspaceBridge Implementation backed by *app
// ---------------------------------------------------------------------------

type appNousWorkspaceBridge struct {
	a *app
}

var _ nousadapter.WorkspaceBridge = (*appNousWorkspaceBridge)(nil)

func (a *app) nousWorkspaceBridge() nousadapter.WorkspaceBridge {
	return &appNousWorkspaceBridge{a: a}
}

func (b *appNousWorkspaceBridge) NotifyDomainMutated(schemes ...string) {
	b.a.notifyDomainMutated(schemes...)
}
func (b *appNousWorkspaceBridge) HandleWorkspaceURI(uri string) error {
	return b.a.handleWorkspaceURI(uri)
}

func (b *appNousWorkspaceBridge) ListVivariumCages() ([]tools.VivariumCage, error) {
	return b.a.nousListVivariumCages()
}
func (b *appNousWorkspaceBridge) SaveVivariumCages(cages []tools.VivariumCage) error {
	return b.a.nousSaveVivariumCages(cages)
}
func (b *appNousWorkspaceBridge) UpsertVivariumCage(cage tools.VivariumCage) (tools.VivariumCage, error) {
	return b.a.nousUpsertVivariumCage(cage)
}
func (b *appNousWorkspaceBridge) DeleteVivariumCage(cageID string) error {
	return b.a.nousDeleteVivariumCage(cageID)
}
func (b *appNousWorkspaceBridge) SplitVivariumCage(parentID string, splitMale, splitFemale int) (tools.VivariumCage, error) {
	return b.a.nousSplitVivariumCage(parentID, splitMale, splitFemale)
}
func (b *appNousWorkspaceBridge) PlanGB14925BatchCages(template tools.VivariumCage, totalCount int, commit bool) (vivarium.BatchCagePlan, []tools.VivariumCage, error) {
	return b.a.nousPlanGB14925BatchCages(template, totalCount, commit)
}
func (b *appNousWorkspaceBridge) RecordVivariumWeigh(cageID string, weightsByAnimal map[int]float64, avgWeightG float64, note string) (tools.VivariumCage, error) {
	return b.a.nousRecordVivariumWeigh(cageID, weightsByAnimal, avgWeightG, note)
}
func (b *appNousWorkspaceBridge) RecordVivariumAttrition(cageID string, rec vivarium.AttritionRecord) (tools.VivariumCage, error) {
	return b.a.nousRecordVivariumAttrition(cageID, rec)
}
func (b *appNousWorkspaceBridge) ToggleVivariumMilestone(cageID, milestoneID string) (string, bool, error) {
	return b.a.nousToggleVivariumMilestone(cageID, milestoneID)
}
func (b *appNousWorkspaceBridge) ShiftVivariumMilestones(cageIDs []string, deltaDays int) (int, error) {
	return b.a.nousShiftVivariumMilestones(cageIDs, deltaDays)
}
func (b *appNousWorkspaceBridge) ApplyVivariumTemplate(cageIDs []string, tpl vivarium.ScheduleTemplate, startDateYMD string) (int, error) {
	return b.a.nousApplyVivariumTemplate(cageIDs, tpl, startDateYMD)
}
func (b *appNousWorkspaceBridge) HarvestVivariumToCryoBox(cageIDs []string, animalIndices map[string][]int, tissues []string, targetBoxID string) ([]vivarium.HarvestCryoRef, error) {
	return b.a.nousHarvestVivariumToCryoBox(cageIDs, animalIndices, tissues, targetBoxID)
}
func (b *appNousWorkspaceBridge) SelectedVivariumCageIDs() []string {
	return b.a.nousSelectedVivariumCageIDs()
}
func (b *appNousWorkspaceBridge) SelectVivariumCageIDs(ids []string) {
	b.a.nousSetVivariumCageSelection(ids)
}

func (b *appNousWorkspaceBridge) ListPantry() (runs.PantryLedger, map[string]tools.PantryItemMeta, []tools.PantryBox, error) {
	snap, err := b.a.nousListPantry()
	return snap.Ledger, snap.Meta, snap.Boxes, err
}
func (b *appNousWorkspaceBridge) UpsertPantryItem(input runs.PantryUpsert, meta *tools.PantryItemMeta) (runs.PantryItem, tools.PantryItemMeta, error) {
	return b.a.nousUpsertPantryItem(input, meta)
}
func (b *appNousWorkspaceBridge) DeletePantryItem(itemID string, expectedRevision *int64) error {
	return b.a.nousDeletePantryItem(itemID, expectedRevision)
}
func (b *appNousWorkspaceBridge) DispensePantryItem(itemID string, delta float64, unit, operator string) error {
	return b.a.nousDispensePantryItem(itemID, delta, unit, operator)
}
func (b *appNousWorkspaceBridge) DiscardPantryItem(itemID, operator string) error {
	return b.a.nousDiscardPantryItem(itemID, operator)
}
func (b *appNousWorkspaceBridge) BatchRelocatePantry(ids []string, zoneKey, customLocation string) (int, error) {
	return b.a.nousBatchRelocatePantry(ids, zoneKey, customLocation)
}
func (b *appNousWorkspaceBridge) BatchDepletePantry(ids []string) (int, error) {
	return b.a.nousBatchDepletePantry(ids)
}
func (b *appNousWorkspaceBridge) UpsertPantryBox(box tools.PantryBox) (tools.PantryBox, error) {
	return b.a.nousUpsertPantryBox(box)
}
func (b *appNousWorkspaceBridge) DeletePantryBox(boxID string) error {
	return b.a.nousDeletePantryBox(boxID)
}
func (b *appNousWorkspaceBridge) PlacePantryInBoxSlots(itemID, boxID string, slots []string, appendSlot bool) error {
	return b.a.nousPlacePantryInBoxSlots(itemID, boxID, slots, appendSlot)
}
func (b *appNousWorkspaceBridge) MovePantryBoxSlot(itemID, boxID, fromSlot, toSlot string) error {
	return b.a.nousMovePantryBoxSlot(itemID, boxID, fromSlot, toSlot)
}
func (b *appNousWorkspaceBridge) RemovePantryBoxSlots(itemID, boxID string, slots []string) ([]string, error) {
	return b.a.nousRemovePantryBoxSlots(itemID, boxID, slots)
}
func (b *appNousWorkspaceBridge) SelectedPantryIDs() []string {
	return b.a.nousSelectedPantryIDs()
}
func (b *appNousWorkspaceBridge) SelectPantryIDs(ids []string) {
	b.a.nousSelectPantryIDs(ids)
}
func (b *appNousWorkspaceBridge) ExportPantry(scope tools.PantryExportScope, format string, selectedOnly bool) (string, []byte, string, int, error) {
	return b.a.nousExportPantry(scope, format, selectedOnly)
}
func (b *appNousWorkspaceBridge) TraceAnimalFromPantryItem(itemID string) (vivarium.HarvestCryoRef, bool) {
	return b.a.nousTraceAnimalFromPantryItem(itemID)
}

func (b *appNousWorkspaceBridge) ListCalendarEvents() ([]schedule.Event, []nousadapter.CalendarExperimentEntry) {
	snap := b.a.nousListCalendarEvents()
	exps := make([]nousadapter.CalendarExperimentEntry, 0, len(snap.Experiments))
	for _, e := range snap.Experiments {
		exps = append(exps, nousadapter.CalendarExperimentEntry{
			ID:          e.ID,
			FilePath:    e.FilePath,
			Title:       e.Title,
			Date:        e.Date,
			StartHour:   e.StartHour,
			DurationMin: e.DurationMin,
			Stage:       string(e.Stage),
			Folder:      e.Folder,
			StepID:      e.StepID,
			StepTitle:   e.StepTitle,
			DayBadge:    e.DayBadge,
		})
	}
	return snap.Events, exps
}
func (b *appNousWorkspaceBridge) RescheduleExperiment(relPath, newDateYMD, newStartHHMM string, cascade bool) error {
	return b.a.nousRescheduleExperiment(relPath, newDateYMD, newStartHHMM, cascade)
}
func (b *appNousWorkspaceBridge) ToggleCalendarEventDone(ev schedule.Event) (string, bool, error) {
	return b.a.nousToggleCalendarEventDone(ev)
}
func (b *appNousWorkspaceBridge) CreateExperimentOnDate(folderRel, dateYMD, startTimeHHMM string) (string, error) {
	return b.a.nousCreateExperimentOnDate(folderRel, dateYMD, startTimeHHMM)
}

func (b *appNousWorkspaceBridge) ListGalleryPhotos(bucket string) ([]scicamera.GalleryItem, error) {
	return b.a.nousListGalleryPhotos(bucket)
}
func (b *appNousWorkspaceBridge) UpdateGalleryPhotoMeta(labPhotoID string, mutate func(*scicamera.PhotoMetadata)) (scicamera.PhotoMetadata, error) {
	return b.a.nousUpdateGalleryPhotoMeta(labPhotoID, mutate)
}
func (b *appNousWorkspaceBridge) LinkGalleryPhotoToDoc(labPhotoID, docPath string) (bool, error) {
	return b.a.nousLinkGalleryPhotoToDoc(labPhotoID, docPath)
}
func (b *appNousWorkspaceBridge) PickGalleryStackBest(labPhotoID string) error {
	return b.a.nousPickGalleryStackBest(labPhotoID)
}
func (b *appNousWorkspaceBridge) RefreshGallery() {
	b.a.nousRefreshGallery()
}
func (b *appNousWorkspaceBridge) SelectedGalleryIDs() []string {
	return b.a.nousSelectedGalleryIDs()
}
func (b *appNousWorkspaceBridge) SelectGalleryIDs(ids []string, add bool) error {
	return b.a.nousSelectGalleryIDs(ids, add)
}

var _ nousadapter.GallerySelectionBridge = (*appNousWorkspaceBridge)(nil)

func (b *appNousWorkspaceBridge) ExtractKRT(scope, relPath, folderRel string) (labio.KRTResult, error) {
	return b.a.nousExtractKRT(scope, relPath, folderRel)
}
func (b *appNousWorkspaceBridge) SyncKRTToPantry(rows []labio.KRTRow) (int, error) {
	return b.a.nousSyncKRTToPantry(rows)
}
func (b *appNousWorkspaceBridge) ExportKRT(scope, relPath, folderRel, format string, syncToPantry bool) (string, []byte, string, int, int, error) {
	return b.a.nousExportKRT(scope, relPath, folderRel, format, syncToPantry)
}

func (b *appNousWorkspaceBridge) ReadConfig() (map[string]any, error) {
	return b.a.nousReadConfig()
}
func (b *appNousWorkspaceBridge) UpdateConfig(patch map[string]any) (map[string]any, error) {
	return b.a.nousUpdateConfig(patch)
}
