package asterdoc

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/craft"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/mobile"

	"asterlab-mygo-prototype/internal/labguide"
	"asterlab-mygo-prototype/internal/protocol"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	plateui "asterlab-mygo-prototype/internal/uikit/plate"
	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/asterviz/ir"
	vizreg "github.com/LLLin000/AsterCore/asterviz/registry"
	"github.com/LLLin000/AsterCore/docengine"
	"github.com/LLLin000/AsterCore/vizui"
	"github.com/LLLin000/AsterCore/vizui/chatfence"
	"github.com/LLLin000/AsterCore/vizui/mermaidview"
	"github.com/LLLin000/AsterUI/geo/interact"
)

type pendingPlateLayoutTx struct {
	BaseSourceHash string
	Patch          map[string]any
	Diff           coreasterdoc.LayoutDiffPreview
}

type cachedSeedingState struct {
	sig   string
	state *vizui.CellSeedingBlockState
}

type cachedRatioState struct {
	sig   string
	state *vizui.RatioPrepBlockState
}

// CageHoverInfo describes one Vivarium animal cage shown in the inline `@cage`
// 250ms hover micro-preview card.
type CageHoverInfo struct {
	Code          string
	Species       string
	Strain        string
	Count         int
	Location      string
	LatestWeightG float64
	WeightSpark   []float64
}

// View renders an AsterML document with native modules. It never writes a
// record: a change replaces the module's fence body and reports the new source
// to OnChange, leaving validation and persistence to the caller.
type View struct {
	Doc              *Document
	Registry         *Registry
	Mode             Mode
	Density          Density
	RunID            string
	DocumentRevision string
	ReadOnly         bool
	SelectedGroup    string
	SelectedWells    []string
	// Allowed is the explicit business-command grant for this render. Mode and
	// ReadOnly never imply write access on their own.
	Allowed  map[string]bool
	OnChange func(source string)
	// OnAssignWells/OnClearWells are the Core command seam. When set, the
	// renderer reports the semantic command and never mutates the source
	// locally; the caller applies it and reloads a new revision.
	OnAssignWells func(moduleID, group string, wells []string)
	OnClearWells  func(moduleID string, wells []string)
	// OnUpdateModule reports a generic module edit intent. The renderer never
	// writes Core or the document; the host applies it and reloads a revision.
	OnUpdateModule func(moduleID string, props map[string]any)
	// Step-scoped block editing callbacks (Design mode).
	OnAddModule          func(module map[string]any)
	OnInsertStepBlock    func(stepID string, index int, block map[string]any)
	OnUpdateStepBlock    func(stepID, blockID string, props map[string]any)
	OnMoveStepBlock      func(stepID, blockID, direction string)
	OnMoveStepBlockIndex func(stepID, blockID string, toIndex int)
	OnRemoveStepBlock    func(stepID, blockID string)
	OnPickFigureFile        func(stepID, blockID string)
	OnPickFigureFromGallery func(stepID, moduleID string)
	OnIngestDroppedFile     func(stepID, filePath string)
	MaterialsPantryProvider func() []labguide.PantryStockSnapshot
	StepID               string
	BaseDir              string
	ComponentBrowserOpen   bool
	ShowAdvancedPrimitives bool
	OnInspectModule        func(moduleID, kind string)
	currentModuleID      string
	currentModuleKind    string
	currentModuleSchema  int
	currentModuleData    map[string]any
	isExportRender       bool
	titleEditID          string
	titleEditBuf         string
	// Run-mode interactive execution callbacks & state (nil-safe in read-only views).
	OnRecordActualParam       func(stepID, blockID, key, value, unit string)
	OnToggleCheck             func(stepID, checkID string, checked bool)
	OnRuleSkip                func(stepID, checkID, rule string)
	OnTimerAction             func(stepID, blockID, action string)
	OnSubmitTableReadout      func(stepID, blockID string, payload map[string]any) error
	OnExcludeSample           func(sampleID, status string)
	OnLinkAsset               func(stepID, blockID, wellID string)
	OnOpenExternalAsset       func(asset AssetThumb)
	ExternalAttachmentStore   ExternalAttachmentStore
	OnStoreExternalAttachment func(filename string, data []byte) (ExternalAttachmentRef, error)
	OnReadExternalAttachment  func(ref ExternalAttachmentRef) ([]byte, error)
	AsyncDecode          bool
	OnAsyncInvalidate    func()
	ActualParams         map[string]string
	CalcActuals          *CalcActualContext
	CheckedItems         map[string]bool
	SkippedItems         map[string]string
	TimerStates          map[string]TimerRuntimeState
	TableCells           map[string]map[string]string
	TableQualifiers      map[string]map[string]string
	TableSubmitStatus    map[string]string
	TableSubmitErrors    map[string]string
	SampleStatuses       map[string]string
	LinkedAssets         map[string][]AssetThumb
	FocusedTableCell     string
	ExpandedFigureID     string
	FigureZoom           float32
	figureOpen           bool
	ExpandedAsset        *AssetThumb
	AssetZoom            float32
	assetOpen            bool
	// UnifiedLive enables Obsidian Live-Preview single-source document behavior:
	// AltHoverPreviewQuery optionally forces the Alt+Hover NL->module preview popover on a matching line (visual showcase/testing).
	AltHoverPreviewQuery string
	// frameless prose/checklist, inline auto-save, hover block handles & `+` lines,
	// layer-based plate editing, table column popovers, and Ctrl+V figure paste.
	UnifiedLive             bool
	LabMode                 bool // Anti-accidental-edit lab execution shield: locks existing prose/structure while opening execution slots & blank note areas
	MobileCompact           bool
	ContainerWidth          float32 // Optional true pane width from host (docScroll.Size())
	currentColW             float32 // Active container width for the currently rendering module
	DocumentTitle           string
	SearchQuery             string
	DefaultPlateFormat      int
	DefaultExcessPct        int
	ScrollToStepID          string
	ScrollToModuleID        string
	SlashItems              []SlashCommandItem
	VaultCompletionTargets  []string
	PantryCompletionItems   []PantryMentionItem
	OnOpenVaultLink         func(relPath string)
	OnOpenPluginURI         func(rawURI string) bool
	OnExecuteSlash          func(item SlashCommandItem, stepID string, insertOffset int)
	OnDocUndo               func() bool
	OnDocRedo               func() bool
	OnOpenFind              func()
	OnAttachPhotoToWell     func(plateID string, wells []string)
	OnDuplicateBlock        func(stepID, blockID string)
	OnImportAssetBytes      func(data []byte, origName string) (string, error)
	OnPickAttachmentFile    func(stepID, blockID string)
	OnPickAttachmentForWell func(stepID, blockID, wellID string)
	OnAttachFilesForWell    func(stepID, blockID, wellID string, paths []string)
	OnSavePlateExport       func(defaultName, format string, data []byte) error
	OnImportPlateMatrixFile func(targetTableID string)
	OnExportTidyCSV         func(onlyTableID string)
	ExportDir               string
	OnSaveExportFile        func(filename string, data []byte) (savedPath string, err error)
	OnCopyImage             func(pngBytes []byte) error
	OnLocatePantryCode      func(code string)
	OnOpenPantryDetail      func(code string)
	LookupPantryReagent     func(codeOrName string) (ReagentCapsuleInfo, bool)
	OnEnrichPantryReagent   func(codeOrID string, done func(updated ReagentCapsuleInfo, notice string, err error))
	LookupVivariumCage      func(codeOrID string) (CageHoverInfo, bool)
	OnDeductPantryReagent   func(codeOrID string, delta float64, unit, operator, note string) (ReagentCapsuleInfo, error)
	DefaultOperator         string
	OnSlashInsert           func(stepID string, afterIndex int, block map[string]any)
	OnAppendStepObservation func(stepID, kind, content string)
	OnSetStepStatus         func(stepID string, status StepStatus)
	PantryLocationMap       map[string]string // reagent code/name -> human box/slot location
	HideStepHeader          bool
	stepCollapsed           map[string]bool
	docZoomInit             bool
	docZoomTab              int // 0=概览, 1=聚焦, 2=全文, -1=手动覆盖
	docZoomSig              *ui.Signal[int]
	activeFocusStepID       string
	timelineOpen            bool
	timelineForce24h        bool
	timelinePinIdx          int
	timelinePinInit         bool
	timelineTargetMin       int
	timelineHoverIdx        int
	timelineDragActive      bool
	timelineDragStartX      float32
	timelineDragStartMin    int
	liveEditors             map[string]*liveEditorEntry
	nlHover                 *nlHoverState
	nlLineCacheDoc          string
	nlLineCache             map[string][]*NLSuggestion
	nlMissKey               string
	nlMissLine              int
	nlMissText              string
	nlMissJevReady          bool
	lastFocusedLiveKey      string
	lastActiveTailKey       string
	pendingFocusLiveKey     string
	pendingFocusCursorEnd   bool
	pendingFocusSelStart       int
	pendingFocusSelEnd         int
	pendingFocusGlobalSelStart int
	pendingFocusGlobalSelEnd   int
	pendingInjectSlash         bool
	toolbarInsertOpenSig    *ui.Signal[bool]
	stepScheduleOpenSig     map[string]*ui.Signal[bool]
	labBlankNotes           map[string]bool
	obsComposerStep         string
	obsDraft                string
	obsIsDev                bool
	widgetTextDrafts        map[string]*string
	widgetBoolDrafts        map[string]*bool
	anchorClock             map[string]time.Time // live single-document runtime timestamps for {#t0} etc.
	svgCache                map[string]*ui.SVG
	imgCache                map[string]ui.ImageSource
	imgLoading              map[string]bool
	imgErrCache             map[string]string
	calcScratch             map[string]map[string]*string
	// ExpandedPlate is the plate rendered in the full-screen overlay; it is
	// editor state, not document state.
	ExpandedPlate      string
	inPairedRow        bool
	suppressLeftGutter bool
	// moduleDrafts stores editable text per module/field across frames.
	moduleDrafts        map[string]map[string]*string
	moduleDraftBool     map[string]map[string]*bool
	moduleLists         map[string]map[string][]string
	moduleOriginals     map[string]map[string]any
	ExpandedWells       []string
	PlateSampleID       string
	PlateReplicateStart string
	PlateBatchRepCount  int
	PlateFactorDim      string
	PlateFactorVal      string
	PlateRoleChoice     string
	PlateSampleError    string
	PlateZoom           float32
	plateColorBy        map[string]string
	plateFactorKey      map[string]string
	plateStates         map[string]*plateui.InteractionState
	plateSelections     map[string][]string
	plateKeyStates      map[string]*PlateKeyState
	plateInputDrafts    map[string]*string
	plateFillMode       map[string]int // 0=单值, 1=平铺列表, 2=等比序列
	plateSerialStart    map[string]*string
	plateSerialUnit     map[string]*string
	plateSerialFactor   map[string]*string
	plateSerialDir      map[string]*string // "row" | "col"
	plateAddLayerOpen   map[string]bool
	plateAddLayerName   map[string]*string
	plateNudgeAnims     map[string]*ui.Animated
	plateClearSlide     map[string]*kit.SlideConfirmState
	overlayPlateState   plateui.InteractionState
	openColPopover      string // "<moduleID>:<colKey>"
	openFigSVGEdit      string
	openDayOffsetStepID     string
	openStepDurModeID       string
	openReagentStepID       string
	openReagentCode         string
	openTimerStepID         string
	hoveredStepID           string
	hoveredStepSig          *ui.Signal[string]
	stepCyclicTimers        map[string]*CyclicTimerState
	reagentDeductQty        map[string]string
	reagentDeductCustom     map[string]bool
	reagentDeductMsg        map[string]string
	reagentDeductErr        map[string]string
	reagentDilRatio         map[string]*string
	reagentDilVol           map[string]*string
	reagentDilUnit          map[string]*string
	reagentEnrichBusy       map[string]bool
	reagentEnrichNotice     map[string]string
	stepDayTimeBuf          map[string]*string
	stepCustomDayBuf        map[string]*string
	stepDurCustomBuf        map[string]*string
	stepDayPopErr           map[string]string
	stepDurPopErr           map[string]string
	editingGFMTableKey      string
	editingRichBlockKey     string
	gfmTableScrolls         map[string]*ui.ScrollState
	editingChecklistItemKey string
	gridPointerDown     bool
	gridPointerStart    ui.Point
	gridDragging        bool
	gridAdditive        bool
	gridSuppressClick   bool
	gridStart           ui.Point
	gridLast            ui.Point
	gridBase            []string

	ShowRightSidenotes           bool
	SidenoteWidth                float32
	docRootTopY                  float32
	docBlurPark                  ui.Element
	footnoteAnchorY              map[string]float32
	pendingPlateDiff             map[string]*pendingPlateLayoutTx
	vizSeedingStates             map[string]*cachedSeedingState
	vizSerialStates              map[string]*vizui.SerialDilutionBlockState
	vizSerialSigs                map[string]string
	vizRatioStates               map[string]*cachedRatioState
	vizAllocStates               map[string]*cachedAllocState
	vizSlideRackStates           map[string]*cachedSlideRackState
	vizTimelineStates            map[string]*cachedTimelineState
	vizImageCompareStates        map[string]*cachedImageCompareState
	vizGelLanesStates            map[string]*cachedGelLanesState
	vizWBMembraneStates          map[string]*cachedWBMembraneState
	vizThermocyclerStates        map[string]*cachedThermocyclerState
	vizWave4MasterMixStates      map[string]*cachedWave4MasterMixState
	vizFactorialStates           map[string]*cachedFactorialState
	vizWorkflowDAGStates         map[string]*cachedWorkflowDAGState
	vizAliquotStates             map[string]*cachedAliquotTransferState
	vizQCGateStates              map[string]*cachedQCGateState
	vizScheduleCalendarStates    map[string]*cachedScheduleCalendarState
	vizGroupCompareStates        map[string]*cachedGroupCompareState
	wave6Cache                   *wave6ViewCache
	componentBrowserInsertOffset int
	componentBrowserState        *vizui.ComponentBrowserState
	footnoteNoteH                map[string]float32
	footnoteCollapsed            map[string]bool
	pillHoveredFNID              string
	railHoveredFNID              string
	editingFootnoteID            string
	openFootnotePopoverID        string
	footnoteDrafts               map[string]*string
	footnoteFocusPending         string
	calloutFolded                map[string]bool
	calloutFoldGen               uint64
	stepCollapseGen              uint64
	dtStatusRev                  *ui.Signal[int]

	// Mobile-native bottom sheets, touch swipe ergonomics, and active-context tracking.
	mobileFootnoteSheetOpen  bool
	mobileFootnoteSheetID    string
	mobileExpandedFootnotes  map[string]bool
	mobilePickerOpen         bool
	mobilePickerMode         string // "slash" | "mention"
	mobilePickerQuery        string
	mobilePickerTargetKey    string
	mobilePickerReplaceStart int
	mobilePickerReplaceEnd   int
	mobilePickerInBraces     bool
	mobileNLSheetOpen        bool
	activeModuleID           string
	activeStepID             string
	activeBlockID            string
	swipeStates              map[string]*mobile.SwipeState
	swipeFlashTimers         map[string]time.Time
	OnMobileOpenTimer        func()
	cachedFootnoteSrc        string
	cachedFootnoteDoc        *FootnoteDoc
	host                     *kit.ViewHost
	signals                  *kit.SignalPool
	inHostRender             bool
	docEng                   *docengine.Engine
	docEngSource             string
	plateGradientMode        map[string]bool
	clusterCountSigs         map[string]*ui.Signal[interact.ClusterCount]
	interactCtrl             *interact.SessionController
	materialsExpanded        bool
	materialsExpandedRecipe  map[string]bool
	materialsRevSig          *ui.Signal[int]
	materialsHoveredKey      string
	materialsPinnedKey       string
	materialsScaleMap        map[string]float64
	materialsCheckedMap      map[string]bool
	OnCloseMobileMaterials   func()
	ShellPrepPadOpen         func() bool
	OnOpenShellPrepPad       func()
	stenoOpen                bool
	stenoFlipped             bool
	stenoCursor              int
	stenoFocusKey            string
	stenoScratch             string
	stenoScratchFocused      bool
	stenoScratchSig          *ui.Signal[string]
	stenoRevSig              *ui.Signal[int]
	stenoHoveredKey          string
	stenoPadRootEl           ui.Element
	stenoNeedFocus           bool
	stenoP1Scroll            *ui.ScrollState
	stenoP2Scroll            *ui.ScrollState
	dismissedFatalRules      map[string]bool
	fatalBannerRevSig        *ui.Signal[int]
	openDilutionPopoverKey   string
	dilutionVolDraft         string
	dilutionUnitDraft        string
	// OnToggleMode handles Cmd/Ctrl+E from inside a focused prose editor so MyGo's
	// default UseSelectionForFind binding never swallows Design <-> Run toggling.
	OnToggleMode func()
	// OnLiveProseChange is invoked for in-place prose edits inside mounted live
	// markdown editors so the host can take the fast crash-safe prose save path
	// without rebuilding the entire Shell on every plain keystroke.
	OnLiveProseChange func(source string)

	// Per-frame cached render context computed once in renderUnifiedLiveDocument()
	// so N live markdown segments do not redundantly hash the entire document or
	// rebuild Pantry/Footnote/Relation lookup tables N times per frame.
	frameCacheActive       bool
	frameCacheDocPtr       *Document
	frameEnvHash           uint64
	frameFootnotesHash     uint64
	frameRelationsHash     uint64
	frameStepMetaHash      uint64
	framePantrySnaps       []labguide.PantryStockSnapshot
	framePantryByKey       map[string]PantryMentionItem
	frameDocFN             *FootnoteDoc
	frameDocHasFootnotes   bool
	frameStepTree          *StepTree
	frameResolvedBySpan    map[int]ResolvedRelation
	frameUsedAnchors       map[string]bool
	framePairedCloseStarts map[int]bool
	prunedFootnoteDefs     map[string]string
	inlineModStates        map[string]*inlineModuleHostState
	inlineEmbedRevSig      *ui.Signal[int]
	inlineBlocksSrcHash    uint64

	// FE-2026-001 (unified context menu + anchored InlineCalcCard) & FE-2026-004 (Ctrl+Hover wikilink preview)
	OnAskNous            func(promptKind, selectedText string)
	OnOpenVaultLinkSplit func(relPath string)
	OnCreateWikiNote     func(target string)
	LoadWikiPreview      func(target, heading string) (WikiPreviewData, bool)
	inlineCalcCard       *InlineCalcCardState
	wikiPreviewCtrl      *WikiPreviewController
	wikiPreviewCache     *WikiPreviewCache
	wikiMobileOpenSig    *ui.Signal[bool]
	wikiMobileTarget     string
	wikiMobileHeading    string
	wikiMobileData       WikiPreviewData
	mermaidStates        map[string]*mermaidview.State
}

// Dispose releases cached editor states, images, SVGs, and per-document maps when
// a workspace tab is closed so closed tabs do not retain memory or editor timers.
func (v *View) Dispose() {
	if v == nil {
		return
	}
	for k, ent := range v.liveEditors {
		if ent != nil && ent.state != nil {
			ent.state.ClosePopup()
			ent.state.ShowCompletions(-1, nil)
		}
		delete(v.liveEditors, k)
	}
	if v.inlineCalcCard != nil {
		v.inlineCalcCard.Close()
		v.inlineCalcCard = nil
	}
	if v.wikiPreviewCtrl != nil {
		v.wikiPreviewCtrl.Dismiss()
		v.wikiPreviewCtrl = nil
	}
	v.wikiPreviewCache = nil
	v.mermaidStates = nil
	v.wave6Cache = nil
	v.liveEditors = nil
	v.inlineModStates = nil
	v.svgCache = nil
	v.imgCache = nil
	v.imgLoading = nil
	v.imgErrCache = nil
	v.nlLineCache = nil
	v.nlLineCacheDoc = ""
	v.nlHover = nil
	v.frameCacheActive = false
	v.frameCacheDocPtr = nil
	v.framePantrySnaps = nil
	v.framePantryByKey = nil
	v.frameDocFN = nil
	v.frameStepTree = nil
	v.frameResolvedBySpan = nil
	v.frameUsedAnchors = nil
	v.framePairedCloseStarts = nil
}

func (v *View) ensureInlineCalcCard() *InlineCalcCardState {
	if v == nil {
		return nil
	}
	if v.inlineCalcCard == nil {
		v.inlineCalcCard = NewInlineCalcCardState()
	}
	return v.inlineCalcCard
}

func (v *View) ensureWikiPreviewCtrl(c *ui.Context) *WikiPreviewController {
	if v == nil {
		return nil
	}
	if v.wikiPreviewCache == nil {
		v.wikiPreviewCache = NewWikiPreviewCache(WikiPreviewCacheCap)
	}
	if v.wikiPreviewCtrl == nil {
		var postUI func(func())
		if c != nil {
			postUI = func(fn func()) {
				c.Post(fn)
			}
		}
		v.wikiPreviewCtrl = NewWikiPreviewController(WikiPreviewControllerOptions{
			Cache: v.wikiPreviewCache,
			LoadPreview: func(target, heading string) (WikiPreviewData, bool) {
				if v.LoadWikiPreview != nil {
					return v.LoadWikiPreview(target, heading)
				}
				return v.defaultLoadWikiPreview(target, heading)
			},
			StatMeta: func(target string) (int64, uint64) {
				abs, ok := v.resolveWikiNotePath(target)
				if !ok {
					return 0, 0
				}
				fi, err := os.Stat(abs)
				if err != nil {
					return 0, 0
				}
				return fi.ModTime().Unix(), 0
			},
			PostUI: postUI,
		})
	}
	return v.wikiPreviewCtrl
}

func (v *View) resolveWikiNotePath(target string) (string, bool) {
	if v == nil || strings.TrimSpace(v.BaseDir) == "" {
		return "", false
	}
	baseAbs, err := filepath.Abs(v.BaseDir)
	if err != nil {
		return "", false
	}
	cleanTarget := strings.TrimSpace(target)
	if cleanTarget == "" {
		return "", false
	}
	cands := []string{cleanTarget}
	if !strings.HasSuffix(strings.ToLower(cleanTarget), ".md") {
		cands = append(cands, cleanTarget+".md")
	}
	for _, rel := range v.VaultCompletionTargets {
		if strings.EqualFold(trimWikiNoteExt(rel), trimWikiNoteExt(cleanTarget)) ||
			strings.EqualFold(filepath.Base(rel), filepath.Base(cleanTarget)) ||
			strings.EqualFold(trimWikiNoteExt(filepath.Base(rel)), trimWikiNoteExt(cleanTarget)) {
			cands = append(cands, rel)
		}
	}
	prefix := baseAbs + string(os.PathSeparator)
	for _, cand := range cands {
		joined := filepath.Join(baseAbs, filepath.FromSlash(cand))
		abs, err := filepath.Abs(joined)
		if err != nil {
			continue
		}
		if abs != baseAbs && !strings.HasPrefix(abs, prefix) {
			continue // path traversal guard
		}
		if fi, err := os.Stat(abs); err == nil && !fi.IsDir() {
			return abs, true
		}
	}
	return "", false
}

func (v *View) defaultLoadWikiPreview(target, heading string) (WikiPreviewData, bool) {
	abs, ok := v.resolveWikiNotePath(target)
	if !ok {
		return WikiPreviewData{Exists: false, Title: trimWikiNoteExt(target), RelPath: target}, true
	}
	fi, statErr := os.Stat(abs)
	if statErr != nil {
		return WikiPreviewData{Exists: false, Title: trimWikiNoteExt(target), RelPath: target, ErrText: "无法读取文件"}, false
	}
	rawBytes, err := os.ReadFile(abs)
	if err != nil {
		return WikiPreviewData{Exists: false, Title: trimWikiNoteExt(target), RelPath: target, ErrText: "无法读取文件内容"}, false
	}
	raw := string(rawBytes)
	title, date, status := ParseWikiFrontmatterMeta(raw)
	if title == "" {
		title = trimWikiNoteExt(filepath.Base(abs))
	}
	rel := target
	if baseAbs, err := filepath.Abs(v.BaseDir); err == nil {
		if r, err := filepath.Rel(baseAbs, abs); err == nil {
			rel = filepath.ToSlash(r)
		}
	}
	excerpt, anchorLn := ExtractWikiPreviewExcerpt(raw, heading, WikiPreviewMaxBytes)
	return WikiPreviewData{
		Exists:       true,
		Title:        title,
		RelPath:      rel,
		Date:         date,
		Status:       status,
		MarkdownBody: excerpt,
		AnchorOffset: anchorLn,
		ModTimeUnix:  fi.ModTime().Unix(),
		ContentHash:  FastSourceHash(rel, excerpt),
	}, true
}

func (v *View) wikiPreviewCallbacks() WikiPreviewCallbacks {
	return WikiPreviewCallbacks{
		OnOpen: func(target, _ string) {
			if v.wikiPreviewCtrl != nil {
				v.wikiPreviewCtrl.Dismiss()
			}
			if v.OnOpenVaultLink != nil {
				v.OnOpenVaultLink(target)
			}
		},
		OnOpenSplit: func(target, _ string) {
			if v.wikiPreviewCtrl != nil {
				v.wikiPreviewCtrl.Dismiss()
			}
			if v.OnOpenVaultLinkSplit != nil {
				v.OnOpenVaultLinkSplit(target)
			} else if v.OnOpenVaultLink != nil {
				v.OnOpenVaultLink(target)
			}
		},
		OnCreateNote: func(target string) {
			if v.wikiPreviewCtrl != nil {
				v.wikiPreviewCtrl.Dismiss()
			}
			if v.OnCreateWikiNote != nil {
				v.OnCreateWikiNote(target)
			}
		},
		OnRefreshIndex: func(target, _ string) {
			if v.wikiPreviewCache != nil {
				v.wikiPreviewCache.Invalidate(target)
			}
			if v.wikiPreviewCtrl != nil {
				v.wikiPreviewCtrl.Reload()
			}
		},
	}
}

func (v *View) buildUnifiedProseContextMenu(segKey string, cCtx *ui.Context, isReadOnly bool) func(m *asterMenu) {
	return func(m *asterMenu) {
		ent := v.liveEditors[segKey]
		if ent == nil || ent.state == nil || ent.state.Buffer == nil {
			return
		}
		st := ent.state
		buf := st.Buffer.String()
		sel := ui.Untrack(st.Selection)
		selLo, selHi := sel.Start(), sel.End()
		if selLo > selHi {
			selLo, selHi = selHi, selLo
		}
		clickPt := ent.lastPointerPt
		hasOff := false
		clickOff := ui.Untrack(st.Cursor)
		if ent.pointerInside {
			if off, ok := st.OffsetAt(clickPt); ok {
				hasOff = true
				clickOff = off
			}
		} else {
			hasOff = true
		}
		textBottom := float32(st.LineTop(st.Buffer.LineCount()) - st.ScrollY())
		clickInSel := selHi > selLo && (!hasOff || (clickOff >= selLo && clickOff <= selHi))

		var tree *StepTree
		if v.Doc != nil && containsStepTagCI(buf) {
			tree = ParseStepTree(v.Doc.Source, v.Doc)
		}
		var stepRails []StepRailGeom
		if tree != nil && len(ent.stepRails) > 0 {
			scrollY := st.ScrollY()
			for _, rl := range ent.stepRails {
				sn := tree.ByID[rl.StepID]
				if sn == nil {
					continue
				}
				y0 := float32(st.LineTop(rl.FirstBodyLine) - scrollY)
				y1 := float32(st.LineTop(rl.LastBodyLine+1) - scrollY)
				stepRails = append(stepRails, StepRailGeom{
					StepID:       rl.StepID,
					TopY:         y0,
					BottomY:      y1,
					OpenTagStart: sn.OpenTagStart,
					CloseTagEnd:  sn.CloseTagEnd,
				})
			}
		}
		hit := ResolveContextHit(ContextHitInput{
			Source:           buf,
			DocOffset:        ent.docOffset,
			ClickPt:          clickPt,
			TextBottom:       textBottom,
			HasClickOffset:   hasOff,
			ClickOffset:      clickOff,
			SelStart:         selLo,
			SelEnd:           selHi,
			ClickInSelection: clickInSel,
			StepTree:         tree,
			StepRails:        stepRails,
			Pantry:           v.pantrySnapshotsForInlineCalc(),
			Composing:        ui.Untrack(st.Composing),
		})
		var stepMode ActionKind
		if hit.StepID != "" && tree != nil {
			if sn := tree.ByID[hit.StepID]; sn != nil {
				stepMode = sn.Mode
			}
		}
		hasClip := false
		if cCtx != nil {
			hasClip = strings.TrimSpace(cCtx.Clipboard().Text()) != ""
		}
		menuState := EditorMenuState{
			ReadOnly:     isReadOnly || v.ReadOnly,
			HasClipboard: hasClip,
			CanUndo:      v.OnDocUndo != nil || st.Buffer.CanUndo(),
			CanRedo:      v.OnDocRedo != nil || st.Buffer.CanRedo(),
			Composing:    ui.Untrack(st.Composing),
			StepMode:     stepMode,
		}
		commitEdit := func() {
			nextAll := st.Buffer.String()
			ent.syncedText = nextAll
			ent.lastVersion = ^uint64(0)
			ent.lastActiveLn = -1
			if ent.onCommit != nil {
				ent.lastOwnedSource = ent.onCommit(nextAll)
				ent.lastDocSrcForUndo = ent.lastOwnedSource
			}
		}
		replaceSpan := func(s, e int, txt string) {
			cur := st.Buffer.String()
			if s < 0 {
				s = 0
			}
			if e > len(cur) {
				e = len(cur)
			}
			if e < s {
				e = s
			}
			st.Buffer.Edit(editor.Edit{Start: s, End: e, Text: txt})
			st.Select(s+len(txt), s+len(txt))
			commitEdit()
		}
		act := EditorMenuActions{
			OnCopy: func() {
				if cCtx == nil {
					return
				}
				txt := hit.SelectedText
				if txt == "" {
					txt = st.SelectedText()
				}
				if txt != "" {
					cCtx.WriteClipboard(txt)
				}
			},
			OnCut: func() {
				if cCtx == nil || isReadOnly {
					return
				}
				txt := hit.SelectedText
				if txt == "" {
					txt = st.SelectedText()
				}
				if txt != "" {
					cCtx.WriteClipboard(txt)
					replaceSpan(hit.SelStart, hit.SelEnd, "")
				}
			},
			OnPaste: func() {
				if cCtx == nil || isReadOnly {
					return
				}
				if txt := cCtx.Clipboard().Text(); txt != "" {
					replaceSpan(selLo, selHi, txt)
				}
			},
			OnPastePlainText: func() {
				if cCtx == nil || isReadOnly {
					return
				}
				if txt := cCtx.Clipboard().Text(); txt != "" {
					cleaned, _ := stripInvisibleArtifacts(txt)
					replaceSpan(selLo, selHi, cleaned)
				}
			},
			OnSelectAll: func() {
				st.Select(0, st.Buffer.Len())
			},
			OnUndo: func() {
				if v.OnDocUndo != nil {
					v.OnDocUndo()
				} else {
					st.Buffer.Undo()
				}
			},
			OnRedo: func() {
				if v.OnDocRedo != nil {
					v.OnDocRedo()
				} else {
					st.Buffer.Redo()
				}
			},
			OnToggleBold:      func() { v.lastFocusedLiveKey = segKey; v.applyMarkdownInlineWrap("**", "**") },
			OnToggleItalic:    func() { v.lastFocusedLiveKey = segKey; v.applyMarkdownInlineWrap("*", "*") },
			OnToggleHighlight: func() { v.lastFocusedLiveKey = segKey; v.applyMarkdownInlineWrap("==", "==") },
			OnToggleMath:      func() { v.lastFocusedLiveKey = segKey; v.applyMarkdownInlineWrap("$", "$") },
			OnOpenDilutionCalc: func(match *DilutionContextMatch) {
				if match == nil {
					return
				}
				anchor := ui.Rect{X: clickPt.X, Y: clickPt.Y, W: 4, H: 18}
				if rc, ok := st.Rect(match.ReplaceStart); ok {
					anchor = rc
				}
				v.ensureInlineCalcCard().Show(match, anchor)
			},
			OnConvertToTable: func(gfmTable string) {
				if isReadOnly || gfmTable == "" {
					return
				}
				replaceSpan(hit.SelStart, hit.SelEnd, gfmTable+"\n")
			},
			OnInsertBlock: func(kind string) {
				if isReadOnly || v.Doc == nil || v.OnChange == nil {
					return
				}
				insOff := ent.docOffset + clickOff
				switch kind {
				case "step":
					prev := v.Doc
					if nextSrc, _, err := InsertNewHeadingStepInSource(v.Doc.Source, insOff, ""); err == nil {
						v.RequestFocusNewStepBody(prev, nextSrc, insOff)
						v.OnChange(nextSrc)
					}
				case "table":
					tbl := "| 列1 | 列2 |\n| :--- | :--- |\n|  |  |\n"
					replaceSpan(clickOff, clickOff, tbl)
				case "math":
					replaceSpan(clickOff, clickOff, "\n$$\n\n$$\n")
				case "mermaid":
					blk := "```mermaid\nflowchart LR\n  A[开始] --> B[结束]\n```\n"
					replaceSpan(clickOff, clickOff, "\n"+blk)
				default:
					blk := DefaultStarterBlockWithPrefs(v.Doc, "", kind, v.DefaultPlateFormat, v.DefaultExcessPct)
					if nextSrc, createdID, err := InsertTopLevelModuleInSource(v.Doc.Source, insOff, blk); err == nil {
						nextSrc = v.RequestFocusAfterInsertedBlock(nextSrc, createdID, insOff)
						v.OnChange(nextSrc)
					}
				}
			},
			OnConvertSelection: func(target string) {
				if isReadOnly {
					return
				}
				switch target {
				case "step":
					v.WrapRangeAsStep(ent.docOffset+hit.SelStart, ent.docOffset+hit.SelEnd, StepTagAttrs{})
				case "todo":
					replaceSpan(hit.SelStart, hit.SelEnd, "- [ ] "+hit.SelectedText)
				case "callout":
					replaceSpan(hit.SelStart, hit.SelEnd, "> [!note] "+hit.SelectedText)
				case "footnote":
					v.lastFocusedLiveKey = segKey
					v.InsertFootnoteAtActiveCursor()
				case "wikilink":
					replaceSpan(hit.SelStart, hit.SelEnd, "[["+strings.TrimSpace(hit.SelectedText)+"]]")
				}
			},
			OnCopyAs: func(format string) {
				if cCtx == nil || hit.SelectedText == "" {
					return
				}
				switch format {
				case "plain":
					cCtx.WriteClipboard(cleanInlineMarkdownForPreview(hit.SelectedText))
				case "latex":
					cCtx.WriteClipboard("$" + strings.Trim(hit.SelectedText, "$") + "$")
				case "link":
					cCtx.WriteClipboard("[[" + strings.TrimSpace(hit.SelectedText) + "]]")
				}
			},
			OnStepSchedule: func(stepID string) {
				v.openStepSchedulePopover(stepID, false)
			},
			OnStepToggleMode: func(stepID string) {
				if v.Doc == nil || v.OnChange == nil {
					return
				}
				curMode := stepMode
				if curMode == "" {
					curMode = ActionHandsOn
				}
				nextMode := ActionWait
				if curMode == ActionWait {
					nextMode = ActionHandsOn
				}
				if nextSrc, err := UpdateStepTagAttrsInSource(v.Doc.Source, stepID, StepTagAttrPatch{
					SetMode: true,
					Mode:    nextMode,
				}); err == nil {
					v.OnChange(nextSrc)
					v.invalidate()
				}
			},
			OnStepUnwrap: func(stepID string) {
				v.UnwrapStep(stepID)
			},
			OnLinkOpen: func(target, _ string, isWiki bool) {
				if isWiki && v.OnOpenVaultLink != nil {
					v.OnOpenVaultLink(target)
				} else if !isWiki && isSafeExternalURL(target) {
					_ = mygo.Shell.OpenExternal(target)
				}
			},
			OnLinkOpenNewTab: func(target, _ string, isWiki bool) {
				if isWiki && v.OnOpenVaultLinkSplit != nil {
					v.OnOpenVaultLinkSplit(target)
				} else if isWiki && v.OnOpenVaultLink != nil {
					v.OnOpenVaultLink(target)
				}
			},
			OnLinkCopy: func(target, _ string, _ bool) {
				if cCtx != nil && target != "" {
					cCtx.WriteClipboard(target)
				}
			},
			OnMathCopyLaTeX: func(raw string) {
				if cCtx != nil && raw != "" {
					cCtx.WriteClipboard(raw)
				}
			},
		}
		if v.OnAskNous != nil {
			act.OnAskNous = func(promptKind string) {
				v.OnAskNous(promptKind, hit.SelectedText)
			}
		}
		BuildEditorContextMenu(m, hit, menuState, act)
	}
}

// HasComposingEditor reports whether any live prose editor inside this View
// currently has an active IME composition (e.g. Chinese/Japanese/Korean preedit).
// Callers must avoid root Shell invalidations while true so Windows IMM32
// does not emit CPS_CANCEL and drop in-progress preedit letters.
func (v *View) HasComposingEditor() bool {
	if v == nil || len(v.liveEditors) == 0 {
		return false
	}
	for _, ent := range v.liveEditors {
		if ent != nil && ent.state != nil && ui.Untrack(ent.state.Composing) {
			return true
		}
	}
	return false
}

// LiveEditorCount returns the number of mounted live Markdown editor buffers in
// this View (1 for unified prose + <step> documents).
func (v *View) LiveEditorCount() int {
	if v == nil {
		return 0
	}
	return len(v.liveEditors)
}

// FocusTailEnd focuses the trailing writable live Markdown editor and places the
// caret at its very last byte (EOF). If the trailing buffer ends directly on a
// closing `</step>` tag with no trailing newline, a clean `\n` is appended so
// the caret lands outside `<step>` ready for normal Markdown prose.
func (v *View) FocusTailEnd() bool {
	if v == nil || v.ReadOnly || v.LabMode || len(v.liveEditors) == 0 {
		return false
	}
	var targetKey string
	var target *liveEditorEntry
	if v.lastActiveTailKey != "" {
		if ent := v.liveEditors[v.lastActiveTailKey]; ent != nil && ent.state != nil && ent.state.Buffer != nil && !ent.state.ReadOnly && ent.edEl.Valid() {
			targetKey = v.lastActiveTailKey
			target = ent
		}
	}
	if target == nil {
		bestOff := -1
		for k, ent := range v.liveEditors {
			if ent == nil || ent.state == nil || ent.state.Buffer == nil || ent.state.ReadOnly || !ent.edEl.Valid() {
				continue
			}
			if ent.docOffset >= bestOff {
				bestOff = ent.docOffset
				targetKey = k
				target = ent
			}
		}
	}
	if target == nil {
		return false
	}
	st := target.state
	cur := st.Buffer.String()
	trimmedRight := strings.TrimRight(cur, " \t")
	if strings.HasSuffix(strings.ToLower(trimmedRight), "</step>") {
		end := st.Buffer.Len()
		st.Buffer.Edit(editor.Edit{Start: end, End: end, Text: "\n"})
		next := st.Buffer.String()
		target.syncedText = next
		target.lastVersion = ^uint64(0)
		target.lastActiveLn = -1
		if target.onCommit != nil {
			target.lastOwnedSource = target.onCommit(next)
			target.lastDocSrcForUndo = target.lastOwnedSource
		}
	}
	eof := st.Buffer.Len()
	st.Select(eof, eof)
	v.lastFocusedLiveKey = targetKey
	target.wasFocused = true
	target.edEl.Focus(ui.FocusOptions{PreventScroll: true})
	return true
}

// renderInlineStepHeaderBlock renders the frameless Notion-style step toggle eyebrow
// natively inside a single-buffer MyGo editor.Block standing in for a `<step ...>` line.
func (v *View) renderInlineStepHeaderBlock(e ui.Element, tok theme.Tokens, sn *StepNode, collapsed bool, bodyHasOwnTitle bool, colW float32) {
	if v == nil || sn == nil {
		return
	}
	stepLabel := "步骤"
	if sn.Number != "" {
		stepLabel = "步骤 " + sn.Number
	}
	titleTxt := strings.TrimSpace(sn.Title)
	hasSched := stepHasExplicitSchedule(sn)
	hasDurMode := stepHasAnyDurOrMode(sn)
	_, hasStepTimerMod := v.stepTimerModule(sn)
	hasActiveTimer := v.stepCyclicTimers[sn.ID] != nil || hasStepTimerMod != nil || sn.RunningTimers > 0
	hasPopOpen := v.openDayOffsetStepID == sn.ID || v.openStepDurModeID == sn.ID || v.openTimerStepID == sn.ID
	isDocCompleted := v.Doc != nil && strings.EqualFold(strings.TrimSpace(v.Doc.Frontmatter.Stage), "completed")
	isStepDone := sn.Status == StepCompleted || (sn.ChecksTotal > 0 && sn.ChecksDone >= sn.ChecksTotal) || isDocCompleted
	stackStepHdr := v.MobileCompact || (colW > 0 && colW < 520)

	var buildStepMenu func(m *asterMenu)
	if !v.ReadOnly {
		stepID := sn.ID
		snMode := sn.Mode
		buildStepMenu = func(m *asterMenu) {
			m.Item("设定天次 / 时间 / 时长").OnClick(func() {
				if v.openDayOffsetStepID == stepID || v.openStepDurModeID == stepID {
					v.closeStepSchedulePopover(stepID)
				} else {
					v.openStepSchedulePopover(stepID, false)
				}
			})
			m.Item("切换 人工操作 / 等待").OnClick(func() {
				if v.Doc == nil || v.OnChange == nil {
					return
				}
				curMode := snMode
				if tree := ParseStepTree(v.Doc.Source, v.Doc); tree != nil {
					if cur := tree.ByID[stepID]; cur != nil {
						curMode = cur.Mode
					}
				}
				nextMode := ActionWait
				if curMode == ActionWait {
					nextMode = ActionHandsOn
				}
				if nextSrc, err := UpdateStepTagAttrsInSource(v.Doc.Source, stepID, StepTagAttrPatch{
					SetMode: true,
					Mode:    nextMode,
				}); err == nil {
					v.OnChange(nextSrc)
					v.invalidate()
				}
			})
			m.Separator()
			m.Item("解散为普通正文").OnClick(func() {
				v.UnwrapStep(stepID)
			})
		}
	}

	e.Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), 0, float32(tok.Spacing4)*0.5, 0))
	e.Children(func() {
		toggleCollapse := func() {
			if v.stepCollapsed == nil {
				v.stepCollapsed = map[string]bool{}
			}
			v.stepCollapsed[sn.ID] = !collapsed
			v.stepCollapseGen++
			v.activeFocusStepID = sn.ID
			v.markManualStepCollapse()
			v.invalidate()
		}

		hdrAttrs := []style.Attr{style.Width(style.Fill), style.Gap(float32(tok.Spacing4))}
		var hdrRow ui.Element
		if stackStepHdr {
			hdrRow = ui.Column().Key("inline-step-hdr:" + sn.ID).Style(hdrAttrs...).Group()
		} else {
			hdrRow = ui.Row().Key("inline-step-hdr:" + sn.ID).Style(append(hdrAttrs, style.Align(style.Center), style.MinHeight(float32(tok.Spacing24)))...).Group()
		}
		if buildStepMenu != nil {
			asterContextMenu(hdrRow, buildStepMenu)
		}
		if v.hoveredStepSig == nil {
			v.hoveredStepSig = ui.NewSignal("")
		}
		hdrRow.OnHover(func(in bool) {
			if in {
				v.hoveredStepID = sn.ID
				v.hoveredStepSig.Set(sn.ID)
			} else if v.hoveredStepID == sn.ID {
				v.hoveredStepID = ""
				v.hoveredStepSig.Set("")
			}
		})

		renderFoldAndTitle := func() {
			chev := lucide.ChevronDown()
			if collapsed {
				chev = lucide.ChevronRight()
			}
			foldBtn := ui.ButtonBase().Key("inline-step-fold:"+sn.ID).
				Style(
					style.Width(float32(tok.Spacing20)),
					style.Height(float32(tok.Spacing20)),
					style.Radius(float32(tok.ControlRadius)),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Hover(style.Background(tok.Elevated)),
					style.NoShrink(true),
					ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
				).
				KeepFocus().
				Label("折叠步骤 " + titleTxt)
			foldBtn.Children(func() {
				ui.Icon(chev).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
			})
			foldBtn.OnClick(toggleCollapse)

			ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				if collapsed {
					sumBtn := ui.ButtonBase().Key("inline-step-expand:"+sn.ID).
						Style(
							style.Width(style.Fill),
							style.Align(style.Center),
							style.Justify(style.Start),
							style.Gap(float32(tok.Spacing8)),
							style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing4)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(style.Transparent),
							style.Hover(style.Background(tok.GhostHover)),
						).
						KeepFocus().
						Label("展开" + stepLabel)
					sumBtn.Children(func() {
						ui.Text(stepLabel).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
						if titleTxt != "" && titleTxt != stepLabel {
							ui.Text(titleTxt).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
						}
					})
					sumBtn.OnClick(toggleCollapse)
				} else {
					eyebrowBtn := ui.ButtonBase().Key("inline-step-eyebrow:"+sn.ID).
						Style(
							style.Align(style.Center),
							style.Justify(style.Start),
							style.Gap(float32(tok.Spacing8)),
							style.Padding(0, float32(tok.Spacing4)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(style.Transparent),
							style.Hover(style.Background(tok.GhostHover)),
						).
						KeepFocus().
						Label(stepLabel)
					eyebrowBtn.Children(func() {
						ui.Text(stepLabel).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.FontWeight(style.Medium),
							style.TextColor(tok.TextMuted),
							style.FontFeatures("tnum"),
							style.SingleLine(true),
							style.NoShrink(true),
						)
						if !bodyHasOwnTitle && titleTxt != "" && titleTxt != stepLabel {
							ui.Text("· "+titleTxt).Style(
								style.FontSize(float32(tok.TextMeta)),
								style.FontWeight(style.Medium),
								style.TextColor(tok.TextMuted),
								style.SingleLine(true),
							)
						}
					})
					eyebrowBtn.OnClick(toggleCollapse)
				}
			})
		}

		renderPills := func() {
			if sn.ChecksTotal > 0 || isStepDone || sn.RunningTimers > 0 {
				ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					if sn.ChecksTotal > 0 {
						if sn.ChecksDone >= sn.ChecksTotal || isStepDone {
							geo.StatusGlyph(tok.Tokens, geo.StatusDone, geo.WithStatusSize(14), geo.WithStatusLabel("检查项已完成"))
						} else {
							geo.ProgressRing(tok.Tokens, float32(sn.ChecksDone)/float32(sn.ChecksTotal), geo.WithProgressSize(14), geo.WithProgressLabel("检查项进度"))
						}
						ui.Textf("%d/%d", sn.ChecksDone, sn.ChecksTotal).
							Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
					} else if isStepDone {
						geo.StatusGlyph(tok.Tokens, geo.StatusDone, geo.WithStatusSize(14), geo.WithStatusLabel("步骤已完成"))
					}
					if sn.RunningTimers > 0 {
						ui.Box().Style(style.Width(float32(tok.Spacing8)*0.75), style.Height(float32(tok.Spacing8)*0.75), style.Radius(float32(tok.PillRadius)), style.Background(tok.InfoText))
					}
				})
			}
			if !v.ReadOnly || hasSched || hasDurMode || hasActiveTimer || hasPopOpen {
				schedAnchor := ui.Row().Key("inline-step-sched-anchor:"+sn.ID).Style(style.NoShrink(true), style.Align(style.Center), style.Justify(style.End), style.Gap(float32(tok.Spacing4)))
				schedAnchor.Children(func() {
					needsHover := !v.ReadOnly && !hasSched && !hasDurMode && !hasActiveTimer && !hasPopOpen
					if needsHover {
						ui.Dynamic(func() {
							_ = v.hoveredStepSig.Get()
							hoveredNow := v.hoveredStepID == sn.ID
							popOpenNow := v.openDayOffsetStepID == sn.ID || v.openStepDurModeID == sn.ID || v.openTimerStepID == sn.ID
							if hoveredNow || popOpenNow {
								ui.Row().Key("inline-step-pills:"+sn.ID).Style(style.NoShrink(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
									v.renderStepHeaderGeometricPills(tok, sn, !v.ReadOnly)
								})
							}
						})
					} else {
						ui.Row().Key("inline-step-pills:"+sn.ID).Style(style.NoShrink(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							v.renderStepHeaderGeometricPills(tok, sn, !v.ReadOnly)
						})
					}
				})
				if !v.ReadOnly {
					v.attachStepSchedulePopover(schedAnchor, tok, sn)
				}
			}
		}

		hdrRow.Children(func() {
			if stackStepHdr {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(renderFoldAndTitle)
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(renderPills)
			} else {
				renderFoldAndTitle()
				renderPills()
			}
		})
	})
}

func (v *View) emitProseChange(nextSrc string) {
	if v == nil {
		return
	}
	if v.OnLiveProseChange != nil {
		v.OnLiveProseChange(nextSrc)
		return
	}
	if v.OnChange != nil {
		v.OnChange(nextSrc)
	}
}

func (v *View) ensureUI() (*kit.ViewHost, *kit.SignalPool) {
	if v.host == nil {
		v.host = &kit.ViewHost{}
	}
	if v.signals == nil {
		v.signals = kit.NewSignalPool()
	}
	return v.host, v.signals
}

// HasTimers reports whether the current document contains any timer module.
func (v *View) HasTimers() bool {
	if v == nil || v.Doc == nil {
		return false
	}
	flatMods, _ := flattenModules(v.Doc.Modules)
	for _, m := range flatMods {
		if m.Kind == "timer" {
			return true
		}
	}
	return false
}

// TimelineOpen reports whether the inline relative timeline panel is expanded.
func (v *View) TimelineOpen() bool {
	return v != nil && v.timelineOpen
}

// ToggleTimeline toggles the inline relative timeline panel.
func (v *View) ToggleTimeline() {
	if v == nil {
		return
	}
	v.timelineOpen = !v.timelineOpen
	v.invalidate()
}

// SemanticZoom returns the current semantic zoom level (0=概览, 1=聚焦, 2=全文, -1=手动覆盖).
func (v *View) SemanticZoom() int {
	if v == nil || !v.docZoomInit {
		return 2
	}
	return v.docZoomTab
}

// SetSemanticZoom switches the document semantic zoom (0=概览, 1=聚焦, 2=全文)
// and updates step collapse states immediately.
func (v *View) SetSemanticZoom(tab int) {
	if v == nil {
		return
	}
	if tab < 0 || tab > 2 {
		tab = 2
	}
	v.docZoomInit = true
	v.docZoomTab = tab
	if v.docZoomSig != nil && v.docZoomSig.Peek() != tab {
		v.docZoomSig.Set(tab)
	}
	if v.Doc != nil {
		stepTree := CachedParseStepTree(v.Doc.Source, v.Doc, -1)
		applySemanticZoom(v, stepTree, tab)
	}
	v.invalidate()
}

func (v *View) ensureDocZoomSignal() *ui.Signal[int] {
	if v.docZoomSig == nil {
		v.docZoomSig = ui.NewSignal(v.docZoomTab)
	} else if v.docZoomSig.Peek() != v.docZoomTab {
		if c := ui.Current(); c != nil {
			sig := v.docZoomSig
			next := v.docZoomTab
			c.Post(func() {
				if sig.Peek() != next {
					sig.Set(next)
				}
			})
		}
	}
	return v.docZoomSig
}

func (v *View) markManualStepCollapse() {
	v.docZoomTab = -1
	if v.docZoomSig != nil && v.docZoomSig.Peek() != -1 {
		v.docZoomSig.Set(-1)
	}
}

func (v *View) ensureComponentBrowserState(onInsert func(kind string)) *vizui.ComponentBrowserState {
	if v.componentBrowserState == nil {
		v.componentBrowserState = vizui.NewAllComponentBrowserState(onInsert)
	} else {
		v.componentBrowserState.OnInsert = onInsert
	}
	return v.componentBrowserState
}

func (v *View) ensurePlateNudge(plateID string) *ui.Animated {
	if v.plateNudgeAnims == nil {
		v.plateNudgeAnims = map[string]*ui.Animated{}
	}
	if anim, ok := v.plateNudgeAnims[plateID]; ok && anim != nil {
		return anim
	}
	anim := theme.NewNudge()
	v.plateNudgeAnims[plateID] = anim
	return anim
}

func (v *View) ensurePlateClearSlide(plateID string) *kit.SlideConfirmState {
	if v.plateClearSlide == nil {
		v.plateClearSlide = map[string]*kit.SlideConfirmState{}
	}
	if st, ok := v.plateClearSlide[plateID]; ok && st != nil {
		return st
	}
	st := &kit.SlideConfirmState{}
	v.plateClearSlide[plateID] = st
	return st
}

func (v *View) parkFocusedLiveEditor() {
	if v == nil || !v.docBlurPark.Valid() || v.liveEditors == nil {
		return
	}
	for k, ent := range v.liveEditors {
		if ent != nil && ent.state != nil && ent.state.Focused() {
			if !ent.state.ReadOnly {
				v.lastFocusedLiveKey = k
				ent.wasFocused = true
			}
			v.docBlurPark.Focus(ui.FocusOptions{PreventScroll: true})
			return
		}
	}
}

// ClearLiveFocus drops active-editor tracking cleanly across mode switches (e.g. ModeEdit <-> ModeLab).
func (v *View) ClearLiveFocus() {
	if v == nil {
		return
	}
	v.parkFocusedLiveEditor()
	v.lastFocusedLiveKey = ""
	for _, ent := range v.liveEditors {
		if ent != nil {
			ent.wasFocused = false
		}
	}
}

func (v *View) invalidate() {
	if v == nil {
		return
	}
	v.parkFocusedLiveEditor()
	if v.host != nil && v.host.Mounted() {
		v.host.Invalidate()
		return
	}
	if v.dtStatusRev != nil {
		v.dtStatusRev.Set(v.dtStatusRev.Peek() + 1)
	}
	if v.OnAsyncInvalidate != nil {
		v.OnAsyncInvalidate()
	}
}

func (v *View) ensureDTStatusRev() *ui.Signal[int] {
	if v.dtStatusRev == nil {
		v.dtStatusRev = ui.NewSignal(0)
	}
	return v.dtStatusRev
}

// Invalidate schedules a reactive rebuild of this View's hosted MyGo 1.0 subtree.
func (v *View) Invalidate() {
	v.invalidate()
}

func (v *View) parsedFootnotes() *FootnoteDoc {
	if v == nil || v.Doc == nil || !HasFootnotes(v.Doc.Source) {
		return nil
	}
	if v.cachedFootnoteDoc != nil && v.cachedFootnoteSrc == v.Doc.Source {
		return v.cachedFootnoteDoc
	}
	v.cachedFootnoteSrc = v.Doc.Source
	v.cachedFootnoteDoc = ParseFootnotes(v.Doc.Source)
	return v.cachedFootnoteDoc
}

var (
	sharedBlockClipboard map[string]any
	sharedWellClipboard  []wellClipboardCell
)

type wellClipboardCell struct {
	dRow    int
	dCol    int
	group   string
	sample  string
	role    string
	factors map[string]string
}

// Can reports whether the host granted one business command.
func (v *View) Can(permission string) bool {
	return v.Allowed[permission]
}

// effectiveContainerWidth returns the actual layout container width available to
// the currently rendering module (preferring per-column/paired width from el.Size(),
// falling back to host ContainerWidth, then window width).
func (v *View) effectiveContainerWidth() float32 {
	if v != nil {
		if v.currentColW > 0 {
			return v.currentColW
		}
		if v.ContainerWidth > 0 {
			return v.ContainerWidth
		}
	}
	if c := ui.Current(); c != nil {
		if winW := c.Size().Peek().Width; winW > 0 {
			return winW
		}
	}
	return 0
}

// docWidthBucket quantizes container width to AsterDoc's responsive layout breakpoints
// so el.Size() updates only re-render the document stream when crossing a real layout threshold.
func docWidthBucket(w float32) int {
	switch {
	case w <= 0:
		return 0
	case w < 560:
		return 1
	case w < 640:
		return 2
	case w < 740:
		return 3
	case w < 780:
		return 4
	case w < 880:
		return 5
	default:
		return 6
	}
}

// SetPlateSelection sets the selected well IDs for plateID in Design/Tools hosts.
func (v *View) SetPlateSelection(plateID string, wells []string) {
	if v.plateSelections == nil {
		v.plateSelections = map[string][]string{}
	}
	cp := append([]string(nil), wells...)
	sort.Strings(cp)
	v.plateSelections[plateID] = cp
	if !v.inHostRender {
		v.invalidate()
	}
}

// PlateSelection returns the currently selected well IDs for plateID.
func (v *View) PlateSelection(plateID string) []string {
	if v.plateSelections == nil {
		return nil
	}
	return append([]string(nil), v.plateSelections[plateID]...)
}

// PlateColorLayer returns the active ColorBy mode and optional FactorKey for plateID.
func (v *View) PlateColorLayer(plateID string) (colorBy, factorKey string) {
	if v.plateColorBy != nil {
		colorBy = v.plateColorBy[plateID]
	}
	if colorBy == "" {
		colorBy = "group"
	}
	if v.plateFactorKey != nil {
		factorKey = v.plateFactorKey[plateID]
	}
	return colorBy, factorKey
}

// Render draws the whole document, replacing every asterlab fence with the
// registered module renderer. In UnifiedLive mode, renders a true Obsidian-style
// Live Preview document stream interleaving editable Markdown segments, interactive
// image/relation embed cards, and native scientific modules.
func (v *View) Render() {
	if v.Doc == nil {
		return
	}
	host, _ := v.ensureUI()
	if !v.inHostRender {
		host.Render(func() {
			v.inHostRender = true
			defer func() { v.inHostRender = false }()
			v.renderBody()
		})
		return
	}
	v.renderBody()
}

func (v *View) renderBody() {
	c := ui.Current()
	if v.Doc == nil {
		return
	}
	if v.UnifiedLive {
		v.renderUnifiedLiveDocument()
		v.plateOverlay()
		return
	}
	src := v.Doc.Source
	if _, bodyStart, hasFM := ScanFrontmatter(src); hasFM && bodyStart > 0 && bodyStart <= len(src) {
		src = strings.TrimLeft(src[bodyStart:], "\r\n")
	}
	v.renderProtocolMarkdownClean("body", src)
	v.plateOverlay()
	tok := theme.GetTokens(c.Theme())
	v.renderMobileSheets(tok)
}

func stripRawStepTagsForProtocolView(src string) string {
	if !strings.Contains(strings.ToLower(src), "<step") && !strings.Contains(strings.ToLower(src), "</step>") {
		return src
	}
	lines := strings.SplitAfter(src, "\n")
	var b strings.Builder
	b.Grow(len(src))
	inFence := false
	fenceTicks := 0
	for _, rl := range lines {
		lt := strings.TrimRight(rl, "\r\n")
		tr := strings.TrimSpace(lt)
		if !inFence {
			if tk := countLeadingBackticks(tr); tk >= 3 {
				inFence = true
				fenceTicks = tk
				b.WriteString(rl)
				continue
			}
			if reStepTagOpenLine.MatchString(lt) || reStepTagCloseLine.MatchString(lt) {
				continue
			}
			if sm := reStepTagSingleLn.FindStringSubmatch(lt); sm != nil {
				b.WriteString(strings.TrimSpace(sm[2]))
				if strings.HasSuffix(rl, "\n") {
					b.WriteByte('\n')
				}
				continue
			}
		} else if isClosingBacktickFence(tr, fenceTicks) {
			inFence = false
			fenceTicks = 0
		}
		b.WriteString(rl)
	}
	return b.String()
}

func (v *View) renderProtocolMarkdownClean(scopeKey, src string) {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	cleaned := stripRawStepTagsForProtocolView(src)
	if !hasGFMPipeTable(cleaned) {
		protocol.RenderMarkdownWith(cleaned, v.codeBlock)
		return
	}
	chunks := splitProseAroundGFMTables(cleaned)
	ui.Column().Key("proto-md-gfm:" + scopeKey).Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		for ci, ch := range chunks {
			if ch.IsTable {
				v.renderGFMPipeTableWidget(tok, fmt.Sprintf("proto:%s:%d", scopeKey, ci), ch.Table, false, nil)
				continue
			}
			if strings.TrimSpace(ch.Text) == "" {
				continue
			}
			protocol.RenderMarkdownWith(ch.Text, v.codeBlock)
		}
	})
}

func (v *View) renderUnifiedLiveDocument() {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	registry := v.Registry
	if registry == nil {
		registry = BuiltinRegistry()
	}
	src := v.Doc.Source
	// Defer promoting the currently edited line into a standalone SegmentEmbed card while
	// the user is actively typing on it (so `![[img.png]]{@plate:A1 ...}` never drops focus after `]]`).
	activeEditOffset := -1
	activeEditInStepHdr := false
	if v.liveEditors != nil {
		for k, ent := range v.liveEditors {
			if ent != nil && ent.state != nil && !ent.state.ReadOnly && ent.state.Focused() {
				// Clamp cursor to syncedText length because st.Buffer may hold newly typed bytes
				// (e.g. `{` right after `]]`) not yet committed to v.Doc.Source in this pass.
				localCur := min(ent.state.Cursor(), len(ent.syncedText))
				activeEditOffset = ent.docOffset + localCur
				activeEditInStepHdr = strings.HasPrefix(k, "step-hdr:")
				break
			}
		}
	}
	segs := CachedSplitDocumentSegments(src, v.Doc, activeEditOffset)
	stepExcludeOff := -1
	if !activeEditInStepHdr {
		stepExcludeOff = activeEditOffset
	}
	stepTree := CachedParseStepTree(src, v.Doc, stepExcludeOff)
	resolved := CachedResolveRelations(v.Doc)
	resolvedBySpan := make(map[int]ResolvedRelation, len(resolved))
	for _, rr := range resolved {
		if rr.SourceKind == "inline" {
			resolvedBySpan[rr.SpanStart] = rr
		}
	}
	editableDesign := v.Mode == ModeDesign && !v.LabMode && !v.ReadOnly && v.Can(PermDocumentEdit)
	labWritable := v.LabMode && !v.ReadOnly && v.Can(PermDocumentEdit)
	if !v.docZoomInit {
		v.docZoomTab = 2
		v.docZoomInit = true
	}
	if v.inlineEmbedRevSig == nil {
		v.inlineEmbedRevSig = ui.NewSignal(0)
	}
	if srcHash := FastSourceHash(src, ""); srcHash != v.inlineBlocksSrcHash {
		prevHash := v.inlineBlocksSrcHash
		v.inlineBlocksSrcHash = srcHash
		if prevHash != 0 {
			v.syncInlineModuleRevs(c)
			if strings.Contains(src, "![[") || strings.Contains(src, "![") {
				sig := v.inlineEmbedRevSig
				if c != nil {
					c.Post(func() {
						sig.Set(sig.Peek() + 1)
					})
				} else {
					sig.Set(sig.Peek() + 1)
				}
			}
		}
	}
	modByID := make(map[string]*Module, len(v.Doc.Modules))
	for i := range v.Doc.Modules {
		modByID[v.Doc.Modules[i].ID] = &v.Doc.Modules[i]
	}
	if v.ScrollToStepID != "" && stepTree != nil {
		expandStepPath(v, stepTree, v.ScrollToStepID)
	}

	// Obsidian-style unified single-buffer Design Mode: keep prose, <step> blocks,
	// fenced ```asterlab scientific modules, and ![[image]] embeds inside ONE continuous
	// editor.Buffer (rendered via interactive native editor.Block stand-ins; clicking interacts
	// directly, while Up/Down arrow or drag-selecting unfolds raw YAML/Markdown source in-place).
	hasLegacyHeadingStep := false
	if stepTree != nil {
		for _, sn := range stepTree.Flat {
			if sn != nil && sn.SourceKind == "heading" {
				hasLegacyHeadingStep = true
				break
			}
		}
	}
	unifiedSingleBuf := editableDesign && !hasLegacyHeadingStep && len(segs) > 0
	if unifiedSingleBuf {
		bodyStart := segs[0].Start
		bodyEnd := segs[len(segs)-1].End
		segs = []DocSegment{{
			Kind:  SegmentProse,
			Index: 0,
			Start: bodyStart,
			End:   bodyEnd,
			Text:  src[bodyStart:bodyEnd],
		}}
	}

	// Partition Prose segments at step-header / step-exit boundaries ONLY when the document
	// uses heading steps, so each STEP and Sub-step renders inside a TRUE continuous nested
	// layout container with unbroken guide rails and strictly aligned indented components!
	visualSegs := expandSegmentsForStepContainersEx(src, segs, stepTree, stepExcludeOff, !v.LabMode)
	if unifiedSingleBuf && len(visualSegs) == 1 && visualSegs[0].seg.Kind == SegmentProse {
		visualSegs[0].stableKey = "prose-flow:root:1"
	}
	fnDoc := v.parsedFootnotes()
	v.prepareLiveFrameCache(src, stepTree, resolvedBySpan, fnDoc)
	if v.footnoteAnchorY == nil {
		v.footnoteAnchorY = map[string]float32{}
	}
	if v.footnoteNoteH == nil {
		v.footnoteNoteH = map[string]float32{}
	}
	if v.footnoteCollapsed == nil {
		v.footnoteCollapsed = map[string]bool{}
	}
	hasReferencedFN := false
	if fnDoc != nil {
		for _, fe := range fnDoc.Entries {
			if fe.FirstRefOffset >= 0 {
				hasReferencedFN = true
				break
			}
		}
	}
	showSidenotes := !v.MobileCompact && v.ShowRightSidenotes && hasReferencedFN
	sideW := v.SidenoteWidth
	if sideW <= 0 {
		sideW = float32(tok.Spacing48)*4 + float32(tok.Spacing32)
	}
	v.pillHoveredFNID = ""

	buildDocCol := func() {
		docGap := float32(tok.Spacing12)
		if v.MobileCompact {
			docGap = float32(tok.Spacing12)
		}
		colAttrs := []style.Attr{style.Gap(docGap)}
		if showSidenotes {
			colAttrs = append(colAttrs, style.Grow(1), style.MinWidth(0), style.MaxWidth(860))
		} else {
			colAttrs = append(colAttrs, style.Width(style.Fill))
			if !v.MobileCompact {
				colAttrs = append(colAttrs, style.MaxWidth(860), style.AlignSelf(style.Center))
			}
		}
		docCol := ui.Column().Key("unified-doc-root").Style(colAttrs...)
		if !v.ReadOnly && v.OnIngestDroppedFile != nil {
			docCol.OnFileDrop(func(dropped []string) {
				for _, p := range dropped {
					if strings.TrimSpace(p) != "" {
						v.OnIngestDroppedFile("", p)
					}
				}
			})
		}
		colSize := docCol.Size()
		resolveAvailW := func(measuredW float32) float32 {
			if measuredW > 0 {
				return measuredW
			}
			if v.ContainerWidth > 0 {
				w := v.ContainerWidth
				if showSidenotes {
					w -= sideW + float32(tok.Spacing24)
				}
				if w > 860 {
					w = 860
				}
				if w < 240 {
					w = 240
				}
				return w
			}
			winW := c.Size().Peek().Width
			if winW <= 0 {
				return 680
			}
			if v.MobileCompact {
				return winW
			}
			// Conservative frame-1 fallback subtracting typical sidebar chrome so frame 1 never falsely pairs wide cards.
			w := winW - 360
			if showSidenotes {
				w -= sideW + float32(tok.Spacing24)
			}
			if w > 700 {
				w = 700
			}
			if w < 320 {
				w = 320
			}
			return w
		}
		v.docRootTopY = docCol.Bounds().Y
		docCol.Children(func() {
			v.docBlurPark = ui.Box().Key("doc-blur-park").Focusable().Style(style.Position(style.Absolute))
			if v.timelineOpen && stepTree != nil {
				if tlNodes := buildRelativeTimeline(v.Doc, stepTree); len(tlNodes) > 0 {
					v.renderRelativeTimelinePanel(tok, stepTree, tlNodes)
				}
			}
			renderedTrailingEditableProse := false
			prevAnchorID := "__start__"
			embedOrdinal := 0

			renderLeftBlockHandles := func(handleKey string, insertAfterOffset int, moduleID string) {
				if !editableDesign || v.MobileCompact {
					return
				}
				ui.Row().Key("gutter-h:"+handleKey).Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)*0.25), style.NoShrink(true)).Children(func() {
					if len(v.SlashItems) > 0 && v.OnExecuteSlash != nil {
						plusBtn := compactIconButton(lucide.Plus(), "在此块下方插入组件", components.ButtonGhost).Key("gh-add:" + handleKey)
						plusBtn.Style(ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}))
						theme.ApplyTactilePress(plusBtn)
						components.Tooltip(plusBtn, "在下方插入组件")
						kit.PopoverMenuButton(plusBtn, func(m *ui.Menu) {
							m.Item("打开可视化组件图库…").OnClick(func() {
								v.componentBrowserInsertOffset = insertAfterOffset
								v.ComponentBrowserOpen = true
								v.invalidate()
							})
							m.Separator()
							for _, si := range v.SlashItems {
								si := si
								m.Item(si.Label + "  (" + si.Slash + ")").OnClick(func() {
									v.OnExecuteSlash(si, "", insertAfterOffset)
								})
							}
						})
					}
					if moduleID != "" {
						gripLbl := "块操作菜单"
						if mod := findModuleByID(v.Doc, moduleID); mod != nil {
							if mt := textValue(mod.Data, "title"); mt != "" {
								gripLbl = "块操作菜单 · " + mt
							}
						}
						gripBtn := compactIconButton(lucide.GripVertical(), gripLbl, components.ButtonGhost).Key("gh-grip:" + handleKey)
						gripBtn.Style(ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}))
						theme.ApplyTactilePress(gripBtn)
						components.Tooltip(gripBtn, "点击打开块操作菜单")
						kit.PopoverMenuButton(gripBtn, func(menu *ui.Menu) {
							if v.OnInspectModule != nil {
								inspKind := ""
								if mod := findModuleByID(v.Doc, moduleID); mod != nil {
									inspKind = mod.Kind
								}
								menu.Item("检视组件（参数 / 布局 / 结构）").OnClick(func() {
									v.OnInspectModule(moduleID, inspKind)
								})
								menu.Separator()
							}
							menu.Item("上移模块").OnClick(func() {
								if v.OnChange != nil {
									if next, err := MoveTopLevelModuleInSource(v.Doc.Source, moduleID, -1); err == nil {
										v.OnChange(next)
									}
								}
							})
							menu.Item("下移模块").OnClick(func() {
								if v.OnChange != nil {
									if next, err := MoveTopLevelModuleInSource(v.Doc.Source, moduleID, 1); err == nil {
										v.OnChange(next)
									}
								}
							})
							menu.Item("复制模块（新 ID）").OnClick(func() {
								if v.OnChange != nil {
									if next, _, err := DuplicateTopLevelModuleInSource(v.Doc.Source, moduleID); err == nil {
										v.OnChange(next)
									}
								}
							})
							if mod := findModuleByID(v.Doc, moduleID); mod != nil && isPairableModuleKind(mod.Kind) && v.OnChange != nil {
								isFull := hasLayoutFullDirective(mod.Body)
								lbl := "设为独占整行"
								if isFull {
									lbl = "允许自动并排"
								}
								menu.Item(lbl).OnClick(func() {
									if next, err := ToggleTopLevelModuleFullWidthInSource(v.Doc.Source, moduleID, !isFull); err == nil {
										v.OnChange(next)
									}
								})
							}
							if mod := findModuleByID(v.Doc, moduleID); mod != nil && v.OnChange != nil &&
								(mod.Kind == "plate" || mod.Kind == "group_table" ||
									(mod.Kind == "calculator" && (textValue(mod.Data, "mode") == "seeding" || textValue(mod.Data, "mode") == "ratio_dilution"))) {
								menu.Separator()
								curDen := firstNonEmpty(ReadModuleDensityDirective(mod.Body), "medium")
								for _, tier := range []struct {
									val, lbl string
								}{
									{"micro", "密度：Micro 行内"},
									{"small", "密度：Small 紧凑"},
									{"medium", "密度：Medium 正文"},
									{"large", "密度：Large 工作台"},
								} {
									tier := tier
									lbl := tier.lbl
									if curDen == tier.val {
										lbl += " ✓"
									}
									menu.Item(lbl).OnClick(func() {
										if next, err := SetTopLevelModuleDensityInSource(v.Doc.Source, moduleID, tier.val); err == nil {
											v.OnChange(next)
										}
									})
								}
							}
							menu.Separator()
							menu.Item("删除模块").OnClick(func() {
								if v.OnChange != nil {
									if next, err := RemoveTopLevelModuleInSource(v.Doc.Source, moduleID); err == nil {
										v.OnChange(next)
									}
								}
							})
						})
					}
				})
			}

			renderSingleSegment := func(vs visualFlowSeg, isLastVisual bool) {
				seg := vs.seg
				switch seg.Kind {
				case SegmentProse:
					displayText := seg.Text
					displayStart := seg.Start
					if seg.Index == 0 && v.DocumentTitle != "" {
						if stripped := stripDuplicateLeadingH1(displayText, v.DocumentTitle); stripped != displayText {
							if idx := strings.Index(displayText, stripped); idx >= 0 {
								displayStart += idx
								displayText = stripped
							}
						}
					}
					editStart := displayStart
					editEnd := seg.End
					inStepScope := vs.isStepHeader || vs.inStepBody || vs.stepNode != nil || StepOwnerAtOffset(stepTree, editStart) != nil
					isDocTail := isLastVisual && !inStepScope
					if vs.isStepHeader {
						// Legacy heading-step header line: trim leading & trailing newlines so it sits as a crisp 1-line header
						for strings.HasPrefix(displayText, "\r\n") {
							editStart += 2
							displayText = displayText[2:]
						}
						for strings.HasPrefix(displayText, "\n") {
							editStart++
							displayText = displayText[1:]
						}
						for strings.HasSuffix(displayText, "\r\n") {
							editEnd -= 2
							displayText = displayText[:len(displayText)-2]
						}
						for strings.HasSuffix(displayText, "\n") {
							editEnd--
							displayText = displayText[:len(displayText)-1]
						}
					} else if vs.inStepBody {
						// Continuous native Markdown body inside `<step>...</step>`:
						// NEVER strip user's leading blank lines; only strip AT MOST ONE structural
						// newline immediately preceding `</step>` so pressing Enter N times preserves
						// all N newlines identically without drifting or merging with `</step>`.
						if vs.stepNode != nil && editEnd == vs.stepNode.CloseTagStart {
							if strings.HasSuffix(displayText, "\r\n") {
								editEnd -= 2
								displayText = displayText[:len(displayText)-2]
							} else if strings.HasSuffix(displayText, "\n") {
								editEnd--
								displayText = displayText[:len(displayText)-1]
							}
						}
					} else {
						// Strip leading blank lines directly after a step heading (or segment boundary)
						// so standard Markdown `## Heading\n\nBody` keeps tight Gestalt proximity (4-5px)
						// while leaving raw newlines untouched on disk via editStart.
						for strings.HasPrefix(displayText, "\r\n") || strings.HasPrefix(displayText, "\n") {
							if strings.HasPrefix(displayText, "\r\n") {
								editStart += 2
								displayText = displayText[2:]
							} else {
								editStart++
								displayText = displayText[1:]
							}
						}
						if !isDocTail {
							for strings.HasSuffix(displayText, "\r\n") || strings.HasSuffix(displayText, "\n") {
								if strings.HasSuffix(displayText, "\r\n") {
									editEnd -= 2
									displayText = displayText[:len(displayText)-2]
								} else {
									editEnd--
									displayText = displayText[:len(displayText)-1]
								}
							}
						}
					}
					if editEnd < editStart {
						editStart = seg.End
						editEnd = seg.End
					}
					if isDocTail && fnDoc != nil && fnDoc.TrailingDefStart >= 0 && editEnd > fnDoc.TrailingDefStart {
						editEnd = fnDoc.TrailingDefStart
						for editEnd > editStart && (src[editEnd-1] == '\n' || src[editEnd-1] == '\r') {
							editEnd--
						}
						if editEnd < editStart {
							editEnd = editStart
						}
					}
					editText := src[editStart:editEnd]
					trimmed := strings.TrimSpace(editText)
					segKey := vs.stableKey
					if segKey == "" {
						segKey = "prose-after:" + prevAnchorID
					}
					if vs.isStepHeader && vs.stepNode != nil {
						prevAnchorID = "stephdr-" + vs.stepNode.ID
					}

					if v.labBlankNotes == nil {
						v.labBlankNotes = map[string]bool{}
					}
					isBlankDoc := len(visualSegs) == 1 && trimmed == ""
					if labWritable && isBlankDoc {
						v.labBlankNotes[segKey] = true
					}
					if trimmed == "" && !isBlankDoc {
						if !((isDocTail || vs.inStepBody) && editableDesign) {
							return
						}
					}
					isReadOnly := v.ReadOnly
					if v.LabMode {
						if !v.labBlankNotes[segKey] {
							isReadOnly = true
						}
					} else if !editableDesign {
						isReadOnly = true
					}
					placeholder := ""
					if editableDesign && isBlankDoc {
						placeholder = "开始自由记录实验笔记，或在空行首输入 / 插入孔板、分组、参数表、步骤…"
					} else if editableDesign && vs.inStepBody && trimmed == "" {
						placeholder = "输入步骤标题（如 ### 细胞消化）或操作内容，敲 / 插入组件…"
					} else if editableDesign && isDocTail && trimmed == "" {
						placeholder = "继续输入文字，或敲 / 插入科研组件…"
					} else if labWritable && v.labBlankNotes[segKey] && trimmed == "" {
						placeholder = "实验现场补记区：记录观察现象、偏离说明或直接粘贴照片…"
					}
					if isDocTail && !isReadOnly {
						renderedTrailingEditableProse = true
					}
					makeSpanCommit := func(editorKey string, start, end int) func(string) string {
						curStart, curEnd := start, end
						if v.liveEditors != nil {
							if ent := v.liveEditors[editorKey]; ent != nil {
								ent.spanStart = start
								ent.spanEnd = end
								ent.hasSpan = true
							}
						}
						return func(nextText string) string {
							if v.Doc == nil || (v.OnChange == nil && v.OnLiveProseChange == nil) {
								return ""
							}
							var ent *liveEditorEntry
							if v.liveEditors != nil {
								ent = v.liveEditors[editorKey]
								if ent != nil && ent.hasSpan {
									curStart, curEnd = ent.spanStart, ent.spanEnd
								}
							}
							if guarded, changed := GuardStepTagLineBoundary(nextText); changed {
								nextText = guarded
							}
							// Keep structural delimiters outside the editor's tracked [spanStart, spanEnd)
							// so user's Enter count and byte offsets stay 100% exact across consecutive edits.
							leadDelim := ""
							trailDelim := ""
							singleLineTag := curStart > 0 && curStart <= len(v.Doc.Source) && v.Doc.Source[curStart-1] == '>'
							if singleLineTag {
								// Single-line `<step>foo</step>`: promote cleanly to multi-line only if user inserts a newline.
								if strings.Contains(nextText, "\n") {
									leadDelim = "\n"
									if !strings.HasSuffix(nextText, "\n") {
										trailDelim = "\n"
									}
								}
							} else if curEnd < len(v.Doc.Source) {
								if strings.HasPrefix(v.Doc.Source[curEnd:], "[^") && nextText != "" && !strings.HasSuffix(nextText, "\n") {
									trailDelim = "\n\n"
								} else {
									// Atomic `<step>` / `</step>` delimiter line guard: NEVER concatenate user prose onto a
									// closing `</step>` or opening `<step ...>` tag line (e.g. `09:30</step>` or `/step</step>`).
									afterTrim := strings.ToLower(strings.TrimLeft(v.Doc.Source[curEnd:], " \t"))
									if strings.HasPrefix(afterTrim, "</step>") || strings.HasPrefix(afterTrim, "<step>") || strings.HasPrefix(afterTrim, "<step ") {
										if nextText != "" && !strings.HasSuffix(nextText, "\n") {
											trailDelim = "\n"
										}
									}
								}
							}
							prevDocSrc := v.Doc.Source
							writtenText := leadDelim + nextText + trailDelim
							if nextSrc, err := ReplaceByteRange(prevDocSrc, curStart, curEnd, writtenText); err == nil {
								oldEnd := curEnd
								newUserStart := curStart + len(leadDelim)
								newUserEnd := newUserStart + len(nextText)
								writtenEnd := curStart + len(writtenText)
								curStart = newUserStart
								curEnd = newUserEnd
								if ent != nil {
									ent.spanStart = newUserStart
									ent.spanEnd = newUserEnd
									ent.docOffset = newUserStart
									ent.hasSpan = true
								}
								if delta := writtenEnd - oldEnd; delta != 0 {
									v.shiftSpansAfterEdit(editorKey, oldEnd, delta)
								}
								fnMutated := false
								if strings.Contains(prevDocSrc, "[^") || strings.Contains(nextSrc, "[^") {
									if prunedSrc, removed := PruneOrphanedFootnoteDefs(prevDocSrc, nextSrc); len(removed) > 0 {
										if v.prunedFootnoteDefs == nil {
											v.prunedFootnoteDefs = map[string]string{}
										}
										for _, rem := range removed {
											v.prunedFootnoteDefs[rem.ID] = rem.Body
											if v.editingFootnoteID == rem.ID {
												v.editingFootnoteID = ""
											}
											if v.openFootnotePopoverID == rem.ID {
												v.openFootnotePopoverID = ""
											}
											if v.mobileFootnoteSheetID == rem.ID {
												v.mobileFootnoteSheetID = ""
												v.mobileFootnoteSheetOpen = false
											}
										}
										nextSrc = prunedSrc
										fnMutated = true
									}
									// If the user pressed Ctrl+Z inside the editor and restored a recently
									// deleted inline `[^id]` reference, restore its paired definition too.
									if len(v.prunedFootnoteDefs) > 0 && strings.Contains(nextSrc, "[^") {
										if fnAfter := ParseFootnotes(nextSrc); fnAfter != nil {
											for _, fe := range fnAfter.Entries {
												if fe.FirstRefOffset >= 0 && fe.DefStart < 0 {
													if savedBody, ok := v.prunedFootnoteDefs[fe.ID]; ok {
														nextSrc = UpsertFootnoteBody(nextSrc, fe.ID, savedBody)
														delete(v.prunedFootnoteDefs, fe.ID)
														fnMutated = true
													}
												}
											}
										}
									}
								}
								v.emitProseChange(nextSrc)
								if fnMutated {
									v.invalidate()
								}
								return nextSrc
							}
							return ""
						}
					}
					if v.MobileCompact && HasFootnotes(editText) && strings.Contains(editText, "\n\n") {
						chunks := splitProseFootnoteChunks(src, editStart, editEnd)
						for ci, ch := range chunks {
							ch := ch
							cKey := fmt.Sprintf("%s:p%d", segKey, ci)
							cText := src[ch.start:ch.end]
							v.renderLiveMarkdownSegmentFull(

								cKey,
								"科学笔记正文",
								cText,
								ch.start,
								isReadOnly,
								!v.ReadOnly,
								placeholder,
								"",
								isDocTail && ci == len(chunks)-1,
								makeSpanCommit(cKey, ch.start, ch.end),
								nil,
							)
						}
					} else {
						proseWrap := ui.Box().Key("prose-ctx:" + segKey).Style(style.Width(style.Fill))
						var buildProseMenu func(m *asterMenu)
						inTagStep := vs.inStepBody && vs.stepNode != nil && vs.stepNode.IsStepTag
						if !vs.isStepHeader && (unifiedSingleBuf || trimmed != "" || (inTagStep && !v.ReadOnly)) {
							wrapStart, wrapEnd := editStart, editEnd
							copyText := trimmed
							cCtx := ui.Current()
							stepForMenu := vs.stepNode
							menuKey := segKey
							if unifiedSingleBuf {
								buildProseMenu = v.buildUnifiedProseContextMenu(segKey, cCtx, isReadOnly)
							} else {
								buildProseMenu = func(m *asterMenu) {
								activeStep := stepForMenu
								if activeStep == nil && !v.ReadOnly && v.Doc != nil && containsStepTagCI(editText) {
									if tree := ParseStepTree(v.Doc.Source, v.Doc); tree != nil {
										if v.hoveredStepID != "" {
											if cur := tree.ByID[v.hoveredStepID]; cur != nil && cur.IsStepTag {
												activeStep = cur
											}
										}
										if activeStep == nil {
											probeOff := editStart
											if ent := v.liveEditors[menuKey]; ent != nil && ent.state != nil {
												if ent.pointerInside {
													if off, ok := ent.state.OffsetAt(ent.lastPointerPt); ok {
														probeOff = ent.docOffset + off
													}
												} else if cur := ui.Untrack(ent.state.Cursor); cur > 0 {
													probeOff = ent.docOffset + cur
												}
											}
											if ow := StepOwnerAtOffset(tree, probeOff); ow != nil && ow.IsStepTag {
												activeStep = ow
											}
										}
									}
								}
								if activeStep != nil && activeStep.IsStepTag && !v.ReadOnly {
									sID := activeStep.ID
									sMode := activeStep.Mode
									m.Item("设定天次 / 时间 / 时长").OnClick(func() {
										v.openStepSchedulePopover(sID, false)
									})
									m.Item("切换 人工操作 / 等待").OnClick(func() {
										if v.Doc == nil || v.OnChange == nil {
											return
										}
										curMode := sMode
										if tree := ParseStepTree(v.Doc.Source, v.Doc); tree != nil {
											if cur := tree.ByID[sID]; cur != nil {
												curMode = cur.Mode
											}
										}
										nextMode := ActionWait
										if curMode == ActionWait {
											nextMode = ActionHandsOn
										}
										if nextSrc, err := UpdateStepTagAttrsInSource(v.Doc.Source, sID, StepTagAttrPatch{
											SetMode: true,
											Mode:    nextMode,
										}); err == nil {
											v.OnChange(nextSrc)
											v.invalidate()
										}
									})
									m.Item("解散为普通正文").OnClick(func() {
										v.UnwrapStep(sID)
									})
									if copyText != "" {
										m.Separator()
									}
								} else if editableDesign && !inTagStep && StepOwnerAtOffset(stepTree, editStart) == nil && trimmed != "" {
									m.Item("转为步骤").OnClick(func() {
										v.WrapRangeAsStep(wrapStart, wrapEnd, StepTagAttrs{})
									})
								}
								if copyText != "" {
									m.Item("复制段落").OnClick(func() {
										if cCtx == nil || copyText == "" {
											return
										}
										cCtx.WriteClipboard(copyText)
										cCtx.AddToast(ui.Toast{Title: "已复制段落", Type: "success"})
									})
								}
								}
							}
							asterContextMenu(proseWrap, buildProseMenu)
						}
						proseWrap.Children(func() {
							v.renderLiveMarkdownSegmentFull(

								segKey,
								"科学笔记正文",
								editText,
								editStart,
								isReadOnly,
								!v.ReadOnly,
								placeholder,
								"",
								isDocTail,
								makeSpanCommit(segKey, editStart, editEnd),
								nil,
							)
							if buildProseMenu != nil && v.liveEditors != nil {
								if ent := v.liveEditors[segKey]; ent != nil && ent.edEl.Valid() {
									asterContextMenu(ent.edEl, buildProseMenu)
								}
							}
						})
					}

				case SegmentEmbed:
					embedOrdinal++
					embKey := fmt.Sprintf("embed-%d", embedOrdinal)
					prevAnchorID = embKey
					renderedTrailingEditableProse = false
					embRow := ui.Box().Key("top-emb-row:"+embKey).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), 0, 0, 0)).Group()
					embRow.Children(func() {
						v.renderEmbedCard(seg, resolvedBySpan, editableDesign, !v.ReadOnly)
						if editableDesign && !v.MobileCompact && !v.suppressLeftGutter {
							hWrap := ui.Box().Key("emb-hwrap:"+embKey).
								Style(
									style.Position(style.Absolute),
									style.Left(-float32(tok.Spacing48)-float32(tok.Spacing4)),
									style.Top(float32(tok.Spacing8)),
									style.Opacity(0),
									style.GroupHover(style.Opacity(1)),
									style.GroupFocusWithin(style.Opacity(1)),
									ui.Animate(&ui.Transition{Animation: theme.MotionMicroFade, Opacity: true}),
								)
							hWrap.Children(func() {
								renderLeftBlockHandles(embKey, seg.End, "")
							})
						}
					})

				case SegmentModule:
					if seg.Module == nil {
						return
					}
					m := seg.Module
					if m.Kind == "workflow" {
						return
					}
					prevAnchorID = m.ID
					renderedTrailingEditableProse = false
					modRowAttrs := []style.Attr{style.Width(style.Fill), style.Padding(float32(tok.Spacing4), 0, 0, 0)}
					if v.inPairedRow {
						modRowAttrs = append(modRowAttrs, style.Height(style.Fill))
					}
					modRow := ui.Box().Key("top-mod-row:" + m.ID).Style(modRowAttrs...).Group()
					modRow.Children(func() {
						modWrapAttrs := []style.Attr{style.Width(style.Fill), style.Gap(float32(tok.Spacing4))}
						if v.inPairedRow {
							modWrapAttrs = append(modWrapAttrs, style.Height(style.Fill), style.Overflow(style.Clip))
						}
						modWrap := ui.Column().Key("top-mod:" + m.ID).Style(modWrapAttrs...).
							OnHover(func(in bool) {
								if in {
									v.activeModuleID = m.ID
								}
							}).
							OnPointer(func(ev ui.PointerEvent) {
								if ev.Kind == ui.PointerPress {
									v.activeModuleID = m.ID
								}
							})
						if v.ScrollToModuleID != "" && v.ScrollToModuleID == m.ID {
							modWrap.ScrollIntoView(ui.ScrollIntoViewOptions{})
							v.ScrollToModuleID = ""
						}
						modWrap.Children(func() {
							if m.CardPreview && v.renderCardPreviewModule(m.Kind, m.Data) {
								return
							}
							v.renderRegisteredModule(registry, m.Kind, m.Schema, m.ID, m.Data)
						})
						if editableDesign && !v.MobileCompact && !v.suppressLeftGutter {
							hWrap := ui.Box().Key("mod-hwrap:"+m.ID).
								Style(
									style.Position(style.Absolute),
									style.Left(-float32(tok.Spacing48)-float32(tok.Spacing4)),
									style.Top(float32(tok.Spacing8)),
									style.Opacity(0),
									style.GroupHover(style.Opacity(1)),
									style.GroupFocusWithin(style.Opacity(1)),
									ui.Animate(&ui.Transition{Animation: theme.MotionMicroFade, Opacity: true}),
								)
							hWrap.Children(func() {
								renderLeftBlockHandles(m.ID, seg.End, m.ID)
							})
						}
						if editableDesign && m.Kind != "workflow" {
							asterContextMenu(modWrap, func(menu *asterMenu) {
								menu.Item("上移模块").OnClick(func() {
									if v.OnChange != nil {
										if next, err := MoveTopLevelModuleInSource(v.Doc.Source, m.ID, -1); err == nil {
											v.OnChange(next)
										}
									}
								})
								menu.Item("下移模块").OnClick(func() {
									if v.OnChange != nil {
										if next, err := MoveTopLevelModuleInSource(v.Doc.Source, m.ID, 1); err == nil {
											v.OnChange(next)
										}
									}
								})
								menu.Item("复制模块（新 ID）").OnClick(func() {
									if v.OnChange != nil {
										if next, _, err := DuplicateTopLevelModuleInSource(v.Doc.Source, m.ID); err == nil {
											v.OnChange(next)
										}
									}
								})
								if isPairableModuleKind(m.Kind) && v.OnChange != nil {
									isFull := hasLayoutFullDirective(m.Body)
									lbl := "设为独占整行"
									if isFull {
										lbl = "允许自动并排"
									}
									menu.Item(lbl).OnClick(func() {
										if next, err := ToggleTopLevelModuleFullWidthInSource(v.Doc.Source, m.ID, !isFull); err == nil {
											v.OnChange(next)
										}
									})
								}
								menu.Separator()
								if m.Kind == "data_table" && (v.OnImportPlateMatrixFile != nil || v.OnExportTidyCSV != nil) {
									if !v.ReadOnly && v.OnImportPlateMatrixFile != nil {
										menu.Item("导入仪器数据 (CSV / TSV / XLSX)…").OnClick(func() {
											v.OnImportPlateMatrixFile(m.ID)
										})
									}
									if v.OnExportTidyCSV != nil {
										menu.Item("导出本表 Tidy CSV…").OnClick(func() {
											v.OnExportTidyCSV(m.ID)
										})
									}
									menu.Separator()
								}
								menu.Item("删除模块").OnClick(func() {
									if v.OnChange != nil {
										if next, err := RemoveTopLevelModuleInSource(v.Doc.Source, m.ID); err == nil {
											v.OnChange(next)
										}
									}
								})
							})
						}
					})
				}
			}

			// Render segments recursively into TRUE nested Step / Sub-step containers with
			// ONE unbroken vertical guide rail per step scope (zero broken dashes, components
			// strictly aligned with their owning step!).
			var renderRange func(startIdx, endIdx int, colW float32)
			renderRange = func(startIdx, endIdx int, colW float32) {
				for i := startIdx; i < endIdx; {
					vs := visualSegs[i]
					if vs.isStepHeader && vs.stepNode != nil {
						sn := vs.stepNode
						// Find all following visual segments that fall inside this step's [LineStart, ScopeEnd)
						j := i + 1
						for j < endIdx && visualSegs[j].seg.Start < sn.ScopeEnd {
							j++
						}
						topGap := float32(0)
						if i > 0 {
							switch {
							case sn.Depth == 0:
								topGap = float32(tok.Spacing20)
							case sn.Depth == 1:
								topGap = float32(tok.Spacing16)
							default:
								topGap = float32(tok.Spacing12)
							}
						}
						// Frameless Notion-style toggle container: zero card box, zero background slab,
						// flush with the document editorial column.
						scopeAttrs := []style.Attr{style.Width(style.Fill), style.Gap(0), style.Padding(topGap, 0, 0, 0)}
						scopeCol := ui.Column().Key("step-scope:" + sn.ID).Style(scopeAttrs...).Group()
						if !v.ReadOnly && v.OnIngestDroppedFile != nil {
							dropStepID := sn.ID
							scopeCol.OnFileDrop(func(dropped []string) {
								for _, p := range dropped {
									if strings.TrimSpace(p) != "" {
										v.OnIngestDroppedFile(dropStepID, p)
									}
								}
							})
						}
						if v.ScrollToStepID != "" && v.ScrollToStepID == sn.ID {
							scopeCol.ScrollIntoView(ui.ScrollIntoViewOptions{})
							v.ScrollToStepID = ""
						}
						if v.hoveredStepSig == nil {
							v.hoveredStepSig = ui.NewSignal(v.hoveredStepID)
						}
						hasSched := stepHasExplicitSchedule(sn)
						hasDurMode := stepHasAnyDurOrMode(sn)
						_, hasStepTimerMod := v.stepTimerModule(sn)
						hasActiveTimer := v.stepCyclicTimers[sn.ID] != nil || hasStepTimerMod != nil
						hasPopOpen := v.openDayOffsetStepID == sn.ID || v.openStepDurModeID == sn.ID || v.openTimerStepID == sn.ID
						needsHoverPills := !v.MobileCompact && (!hasSched || (sn.IsStepTag && !hasDurMode) || (!sn.IsStepTag && !hasActiveTimer))
						hdrStepID := sn.ID
						cScope := ui.Current()
						scopeCol.OnHover(func(in bool) {
							next := ""
							if in {
								next = hdrStepID
							} else if v.hoveredStepID != hdrStepID {
								return
							}
							if v.hoveredStepID == next {
								return
							}
							v.hoveredStepID = next
							if !needsHoverPills || v.hoveredStepSig == nil {
								return
							}
							if cScope != nil {
								cScope.Post(func() {
									if v.hoveredStepSig != nil && v.hoveredStepSig.Peek() != v.hoveredStepID {
										v.hoveredStepSig.Set(v.hoveredStepID)
									}
								})
							} else {
								v.hoveredStepSig.Set(next)
							}
						})
						scopeCol.Children(func() {
							if v.stepCollapsed == nil {
								v.stepCollapsed = map[string]bool{}
							}
							collapsed := v.stepCollapsed[sn.ID]
							hasBody := j > i+1
							badges := collectStepModuleSummaryBadges(sn, modByID)
							isRowHovered := v.hoveredStepID == sn.ID

							// 1. Frameless Notion-style eyebrow / toggle row on desktop (>=520px);
							//    on mobile/narrow (<520px), stack cleanly onto 2 rows.
							stackStepHdr := v.MobileCompact || (colW > 0 && colW < 520)
							hdrContainerAttrs := []style.Attr{style.Width(style.Fill), style.Gap(float32(tok.Spacing4))}
							var hdrRow ui.Element
							if stackStepHdr {
								hdrRow = ui.Column().Key("step-hdr-row:" + sn.ID).Style(hdrContainerAttrs...)
							} else {
								hdrRow = ui.Row().Key("step-hdr-row:" + sn.ID).Style(append(hdrContainerAttrs, style.Align(style.Center), style.MinHeight(float32(tok.Spacing24)))...)
							}
							var buildStepMenu func(m *asterMenu)
							if !v.ReadOnly && sn.IsStepTag {
								stepID := sn.ID
								snMode := sn.Mode
								buildStepMenu = func(m *asterMenu) {
									m.Item("设定天次 / 时间 / 时长").OnClick(func() {
										if v.openDayOffsetStepID == stepID || v.openStepDurModeID == stepID {
											v.closeStepSchedulePopover(stepID)
										} else {
											v.openStepSchedulePopover(stepID, false)
										}
									})
									m.Item("切换 人工操作 / 等待").OnClick(func() {
										if v.Doc == nil || v.OnChange == nil {
											return
										}
										curMode := snMode
										if tree := ParseStepTree(v.Doc.Source, v.Doc); tree != nil {
											if cur := tree.ByID[stepID]; cur != nil {
												curMode = cur.Mode
											}
										}
										nextMode := ActionWait
										if curMode == ActionWait {
											nextMode = ActionHandsOn
										}
										if nextSrc, err := UpdateStepTagAttrsInSource(v.Doc.Source, stepID, StepTagAttrPatch{
											SetMode: true,
											Mode:    nextMode,
										}); err == nil {
											v.OnChange(nextSrc)
											v.invalidate()
										}
									})
									m.Separator()
									m.Item("解散为普通正文").OnClick(func() {
										v.UnwrapStep(stepID)
									})
								}
								asterContextMenu(hdrRow, buildStepMenu)
							} else if !v.ReadOnly && sn.HeadingSyntax != "legacy" {
								absLine := sn.LineStart
								stepID := sn.ID
								buildStepMenu = func(m *asterMenu) {
									m.Item("设定天次 / 时间 / 时长").OnClick(func() {
										v.openStepSchedulePopover(stepID, false)
									})
									m.Separator()
									m.Item("解散为普通正文").OnClick(func() {
										v.ToggleHeadingRoleAtLine(absLine, false)
									})
								}
								asterContextMenu(hdrRow, buildStepMenu)
							}

							renderFoldBtn := func(inlineFold bool) {
								if !hasBody {
									return
								}
								chev := lucide.ChevronDown()
								if collapsed {
									chev = lucide.ChevronRight()
								}
								foldOpacity := float32(0.55)
								if !sn.IsStepTag {
									foldOpacity = 0
								}
								if collapsed || isRowHovered || inlineFold {
									foldOpacity = 1
								}
								foldAttrs := []style.Attr{
									style.Width(float32(tok.Spacing20)),
									style.Height(float32(tok.Spacing20)),
									style.Radius(float32(tok.ControlRadius)),
									style.Align(style.Center),
									style.Justify(style.Center),
									style.Opacity(foldOpacity),
									style.Hover(style.Background(tok.Elevated)),
									style.NoShrink(true),
									ui.Animate(&ui.Transition{Animation: theme.MotionMicroFade, Colors: true, Opacity: true}),
								}
								if !inlineFold {
									foldAttrs = []style.Attr{
										style.Position(style.Absolute),
										style.Left(-float32(tok.Spacing20)),
										style.Top(0),
										style.Bottom(0),
										style.Width(float32(tok.Spacing20)),
										style.Radius(float32(tok.ControlRadius)),
										style.Align(style.Center),
										style.Justify(style.Center),
										style.Opacity(foldOpacity),
										style.GroupHover(style.Opacity(1)),
										style.Hover(style.Background(tok.Elevated)),
										ui.Animate(&ui.Transition{Animation: theme.MotionMicroFade, Colors: true, Opacity: true}),
									}
								}
								foldBtn := ui.ButtonBase().Key("step-fold-btn:"+sn.ID).Style(foldAttrs...).Label("折叠步骤 " + sn.Title)
								theme.ApplyTactilePress(foldBtn)
								foldBtn.Children(func() {
									ui.Icon(chev).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
								})
								foldBtn.OnClick(func() {
									v.stepCollapsed[sn.ID] = !collapsed
									v.activeFocusStepID = sn.ID
									v.markManualStepCollapse()
									collapsed = !collapsed
									v.invalidate()
								})
							}

							renderTitleBox := func() {
								ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
									if vs.isVirtualStepHeader {
										stepLabel := "步骤"
										if sn.Number != "" {
											stepLabel = "步骤 " + sn.Number
										}
										titleTxt := strings.TrimSpace(sn.Title)
										if collapsed {
											// Notion Toggle collapsed state: show crisp one-line summary (`步骤 N · <title>`), clickable to expand.
											sumBtn := ui.ButtonBase().Key("step-expand-hdr:"+sn.ID).
												Style(
													style.Width(style.Fill),
													style.Align(style.Center),
													style.Justify(style.Start),
													style.Gap(float32(tok.Spacing8)),
													style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing4)),
													style.Radius(float32(tok.ControlRadius)),
													style.Background(style.Transparent),
													style.Hover(style.Background(tok.GhostHover)),
													ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
												).Label("展开" + stepLabel)
											sumBtn.Children(func() {
												ui.Text(stepLabel).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
												if titleTxt != "" && titleTxt != stepLabel {
													ui.Text(titleTxt).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
												}
											})
											sumBtn.OnClick(func() {
												v.stepCollapsed[sn.ID] = false
												v.activeFocusStepID = sn.ID
												v.markManualStepCollapse()
												v.invalidate()
											})
										} else {
											// Notion Toggle expanded state: ultra-quiet eyebrow index (`步骤 N`);
											// line 1 of the continuous native Markdown editor directly below IS the editable heading.
											bodyHasOwnTitle := false
											if j > i+1 {
												bodyPreview := strings.TrimSpace(visualSegs[i+1].seg.Text)
												if strings.HasPrefix(bodyPreview, "#") || (titleTxt != "" && strings.HasPrefix(bodyPreview, titleTxt)) {
													bodyHasOwnTitle = true
												}
											}
											eyebrowBtn := ui.ButtonBase().Key("step-eyebrow:"+sn.ID).
												Style(
													style.Align(style.Center),
													style.Justify(style.Start),
													style.Gap(float32(tok.Spacing8)),
													style.Padding(0, float32(tok.Spacing4)),
													style.Radius(float32(tok.ControlRadius)),
													style.Background(style.Transparent),
													style.Hover(style.Background(tok.GhostHover)),
													ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
												).Label(stepLabel)
											eyebrowBtn.Children(func() {
												ui.Text(stepLabel).Style(
													style.FontSize(float32(tok.TextMeta)),
													style.FontWeight(style.Medium),
													style.TextColor(tok.TextMuted),
													style.FontFeatures("tnum"),
													style.SingleLine(true),
													style.NoShrink(true),
												)
												if !bodyHasOwnTitle && titleTxt != "" && titleTxt != stepLabel {
													ui.Text("· "+titleTxt).Style(
														style.FontSize(float32(tok.TextMeta)),
														style.FontWeight(style.Medium),
														style.TextColor(tok.TextMuted),
														style.SingleLine(true),
													)
												}
											})
											eyebrowBtn.OnClick(func() {
												v.stepCollapsed[sn.ID] = true
												v.activeFocusStepID = sn.ID
												v.markManualStepCollapse()
												v.invalidate()
											})
										}
									} else {
										renderSingleSegment(vs, false)
										if buildStepMenu != nil && vs.stableKey != "" && v.liveEditors != nil {
											if ent := v.liveEditors[vs.stableKey]; ent != nil && ent.edEl.Valid() {
												asterContextMenu(ent.edEl, buildStepMenu)
											}
										}
									}
								})
							}

							isDocCompleted := v.Doc != nil && strings.EqualFold(strings.TrimSpace(v.Doc.Frontmatter.Stage), "completed")
							isStepDone := sn.Status == StepCompleted || (sn.ChecksTotal > 0 && sn.ChecksDone >= sn.ChecksTotal) || isDocCompleted
							showStatusCluster := (collapsed && !v.MobileCompact && len(badges) > 0) || sn.ChecksTotal > 0 || sn.RunningTimers > 0 || (isStepDone && !(labWritable && v.OnSetStepStatus != nil))
							showLabCluster := labWritable && (v.OnSetStepStatus != nil || v.OnAppendStepObservation != nil)
							showGeoCluster := !v.ReadOnly || hasSched || hasDurMode || hasActiveTimer || hasPopOpen

							renderHeaderPills := func() {
								if showStatusCluster {
									ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
										if collapsed && !v.MobileCompact {
											for bi, b := range badges {
												b := b
												chipBtn := ui.ButtonBase().Key(fmt.Sprintf("step-sum-chip:%s:%d", sn.ID, bi)).
													Style(
														style.Padding(0, float32(tok.Spacing4)),
														style.Radius(float32(tok.ControlRadius)),
														style.Background(style.Transparent),
														style.BorderWidth(0),
														style.Hover(style.Background(tok.GhostHover)),
														ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
													).
													Label(b)
												theme.ApplyTactilePress(chipBtn)
												chipBtn.Children(func() {
													ui.Text(b).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
												})
												chipBtn.OnClick(func() {
													v.stepCollapsed[sn.ID] = false
													v.activeFocusStepID = sn.ID
													v.markManualStepCollapse()
													v.invalidate()
												})
											}
										}
										if sn.ChecksTotal > 0 {
											ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
												if sn.ChecksDone >= sn.ChecksTotal || isStepDone {
													geo.StatusGlyph(tok.Tokens, geo.StatusDone, geo.WithStatusSize(15), geo.WithStatusLabel("检查项已完成"))
												} else {
													geo.ProgressRing(tok.Tokens, float32(sn.ChecksDone)/float32(sn.ChecksTotal), geo.WithProgressSize(15), geo.WithProgressLabel("检查项进度"))
												}
												ui.Textf("%d/%d", sn.ChecksDone, sn.ChecksTotal).
													Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
											})
										} else if isStepDone && !(labWritable && v.OnSetStepStatus != nil) {
											geo.StatusGlyph(tok.Tokens, geo.StatusDone, geo.WithStatusSize(15), geo.WithStatusLabel("步骤已完成"))
										}
										if sn.RunningTimers > 0 {
											ui.Box().Style(style.Width(float32(tok.Spacing8)*0.75), style.Height(float32(tok.Spacing8)*0.75), style.Radius(float32(tok.PillRadius)), style.Background(tok.InfoText))
										}
									})
								}
								if showLabCluster {
									ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
										if v.OnSetStepStatus != nil {
											isDone := isStepDone
											lbl := "完成"
											glyph := geo.StatusPlanned
											if isDone {
												lbl = "已完成"
												glyph = geo.StatusDone
											}
											stAttrs := []style.Attr{
												style.Height(float32(tok.Spacing24)),
												style.Padding(0, float32(tok.Spacing8)),
												style.Radius(float32(tok.PillRadius)),
												style.Background(tok.Elevated.Alpha(0.65)),
												style.BorderWidth(0),
												style.Align(style.Center),
												style.Justify(style.Center),
												style.Hover(style.Background(tok.GhostHover)),
												ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
											}
											if !stackStepHdr {
												stAttrs = []style.Attr{
													style.Padding(0, float32(tok.Spacing8)),
													style.Radius(float32(tok.ControlRadius)),
													style.Background(style.Transparent),
													style.BorderWidth(0),
													style.Hover(style.Background(tok.GhostHover)),
													ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
												}
											}
											stBtn := ui.ButtonBase().Key("step-done-btn:"+sn.ID).
												Style(stAttrs...).Label(lbl)
											theme.ApplyTactilePress(stBtn)
											stBtn.Children(func() {
												ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
													geo.StatusGlyph(tok.Tokens, glyph, geo.WithStatusSize(13), geo.WithStatusLabel(lbl))
													ui.Text(lbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted), style.SingleLine(true))
												})
											})
											stBtn.OnClick(func() {
												next := StepCompleted
												if isDone {
													next = StepInProgress
												}
												v.OnSetStepStatus(sn.ID, next)
											})
										}
										if v.OnAppendStepObservation != nil {
											activeObs := v.obsComposerStep == sn.ID
											obsBg := tok.Elevated
											obsCol := tok.TextMuted
											if activeObs {
												obsBg = tok.AccentSoftBg
												obsCol = tok.Accent
											}
											obsAttrs := []style.Attr{
												style.Padding(0, float32(tok.Spacing8)),
												style.Radius(float32(tok.ControlRadius)),
												style.Background(obsBg),
												style.BorderWidth(0),
												style.Hover(style.Background(tok.GhostHover)),
												ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
											}
											if stackStepHdr {
												obsAttrs = append(obsAttrs, style.Height(float32(tok.Spacing24)), style.Radius(float32(tok.PillRadius)), style.Align(style.Center), style.Justify(style.Center))
											}
											obsBtn := ui.ButtonBase().Key("step-obs-btn:"+sn.ID).
												Style(obsAttrs...).Label("+ 观察")
											theme.ApplyTactilePress(obsBtn)
											obsBtn.Children(func() {
												ui.Text("+ 观察").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(obsCol), style.SingleLine(true))
											})
											obsBtn.OnClick(func() {
												if activeObs {
													v.obsComposerStep = ""
												} else {
													v.obsComposerStep = sn.ID
													v.obsDraft = ""
													v.obsIsDev = false
													v.stepCollapsed[sn.ID] = false
													v.markManualStepCollapse()
													collapsed = false
												}
												v.invalidate()
											})
										}
									})
								}
								if showGeoCluster {
									// Stably mounted anchor for the TRUE FLOATING schedule/duration/mode Popover
									// so clicking pills or right-click menu opens cleanly with ZERO layout shift.
									schedAnchor := ui.Row().Key("step-sched-anchor:"+sn.ID).Style(style.NoShrink(true), style.Align(style.Center), style.Justify(style.End), style.Gap(float32(tok.Spacing4)))
									schedAnchor.Children(func() {
										if needsHoverPills {
											ui.Dynamic(func() {
												if v.hoveredStepSig != nil {
													_ = v.hoveredStepSig.Get()
												}
												hoveredNow := v.hoveredStepID == sn.ID
												focusedNow := sn.IsStepTag && v.activeFocusStepID == sn.ID
												popOpenNow := v.openDayOffsetStepID == sn.ID || v.openStepDurModeID == sn.ID || v.openTimerStepID == sn.ID
												if hasSched || hasDurMode || hasActiveTimer || popOpenNow || hoveredNow || focusedNow {
													ui.Row().Key("step-hdr-pills-wrap:"+sn.ID).Style(style.NoShrink(true), style.Align(style.Center), style.Justify(style.End), style.Gap(float32(tok.Spacing4))).Children(func() {
														v.renderStepHeaderGeometricPills(tok, sn, !v.ReadOnly)
													})
												}
											})
										} else if hasSched || hasDurMode || hasActiveTimer || hasPopOpen {
											ui.Row().Key("step-hdr-pills-wrap:"+sn.ID).Style(style.NoShrink(true), style.Align(style.Center), style.Justify(style.End), style.Gap(float32(tok.Spacing4))).Children(func() {
												v.renderStepHeaderGeometricPills(tok, sn, !v.ReadOnly)
											})
										}
									})
									if !v.ReadOnly {
										v.attachStepSchedulePopover(schedAnchor, tok, sn)
									}
								}
							}

							hdrRow.Children(func() {
								if stackStepHdr {
									// Row 1: full-width step eyebrow (with inline fold toggle so nothing clips off left edge)
									ui.Row().Key("step-hdr-title-row:"+sn.ID).Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
										renderFoldBtn(true)
										renderTitleBox()
									})
									// Row 2: wrapping pills strip (`2/2`, `已完成`, `+ 观察`, `D0`, `1h`)
									if showStatusCluster || showLabCluster || showGeoCluster {
										ui.Row().Key("step-hdr-meta-row:"+sn.ID).Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
											renderHeaderPills()
										})
									}
								} else {
									renderFoldBtn(false)
									renderTitleBox()
									renderHeaderPills()
								}
							})

							if v.openTimerStepID == sn.ID {
								v.renderCyclicTimerPopover(tok, sn)
							}
							if !collapsed || v.openReagentStepID == sn.ID {
								v.renderStepReagentCapsules(tok, sn)
							}

							if collapsed {
								if v.MobileCompact && len(badges) > 0 {
									ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
										for bi, b := range badges {
											b := b
											chipBtn := ui.ButtonBase().Key(fmt.Sprintf("step-msum-chip:%s:%d", sn.ID, bi)).
												Style(style.Padding(0, float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(style.Transparent), style.BorderWidth(0)).
												Label(b)
											chipBtn.Children(func() {
												ui.Text(b).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
											})
											chipBtn.OnClick(func() {
												v.stepCollapsed[sn.ID] = false
												v.activeFocusStepID = sn.ID
												v.markManualStepCollapse()
												v.invalidate()
											})
										}
									})
								}
								return
							}
							// 2. Frameless Notion-style step body: zero card box, just a delicate 2px left thread
							//    (solid for hands-on bench work; dashed for incubation/wait/overnight gaps).
							if j > i+1 {
								bodyAttrs := []style.Attr{style.Width(style.Fill), style.Gap(0)}
								if sn.IsStepTag {
									bodyAttrs = append(bodyAttrs,
										style.Padding(float32(tok.Spacing4)*0.5, 0, float32(tok.Spacing4), float32(tok.Spacing12)+2),
										style.Margin(float32(tok.Spacing4)*0.5, 0, 0, float32(tok.Spacing4)*0.5),
									)
								}
								bodyCol := ui.Column().Key("step-body:" + sn.ID).Style(bodyAttrs...)
								if sn.IsStepTag {
									isWaitRail := sn.Mode == ActionWait || sn.InferredOvernight
									hasStepDur := sn.HasDuration || sn.InferredOvernight
									railHovered := isRowHovered || v.activeFocusStepID == sn.ID
									railCol := tok.BorderSubtle
									if isWaitRail {
										railCol = tok.Accent.Alpha(0.42)
										if railHovered {
											railCol = tok.Accent.Alpha(0.75)
										}
									} else if hasStepDur {
										railCol = tok.BorderStrong.Alpha(0.78)
										if railHovered {
											railCol = tok.Accent.Alpha(0.72)
										}
									} else if railHovered {
										railCol = tok.BorderStrong
									}
									bodyCol.Draw(func(p *ui.Painter, r ui.Rect) {
										if r.H < 4 {
											return
										}
										y0 := r.Y + 2
										y1 := r.Y + r.H - 4
										if y1 <= y0 {
											return
										}
										if isWaitRail {
											segH := float32(5)
											gapH := float32(4)
											for y := y0; y < y1; y += segH + gapH {
												h := segH
												if y+h > y1 {
													h = y1 - y
												}
												if h > 0 {
													p.Fill(ui.Rect{X: r.X, Y: y, W: 2, H: h}, railCol, 1)
												}
											}
										} else {
											p.Fill(ui.Rect{X: r.X, Y: y0, W: 2, H: y1 - y0}, railCol, 1)
										}
									})
								}
								bodyCol.Children(func() {
									renderRange(i+1, j, colW)
								})
							}
							if labWritable && v.obsComposerStep == sn.ID && v.OnAppendStepObservation != nil {
								ui.Row().Key("step-obs-box:"+sn.ID).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
									kindLbl := "观察"
									kindBg := tok.AccentSoftBg
									kindCol := tok.Accent
									if v.obsIsDev {
										kindLbl = "偏离"
										kindBg = tok.WarningBg
										kindCol = tok.WarningText
									}
									kBtn := ui.ButtonBase().Key("step-obs-kind:"+sn.ID).
										Style(style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(kindBg)).Label(kindLbl)
									kBtn.Children(func() {
										ui.Text(kindLbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(kindCol), style.SingleLine(true))
									})
									kBtn.OnClick(func() {
										v.obsIsDev = !v.obsIsDev
										v.invalidate()
									})
									ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
										obsSig := stringSignalFromPtr(v, "obs-draft:"+sn.ID, &v.obsDraft)
										tb := components.TextBox(obsSig, components.TextBoxOptions{
											Placeholder: "记录当前步骤现场观察或偏离（自动继承步骤与时间）…",
										})
										tb.Style(style.Width(style.Fill))
										tb.OnSubmit(func() {
											if strings.TrimSpace(v.obsDraft) != "" {
												kind := "observation"
												if v.obsIsDev {
													kind = "deviation"
												}
												v.OnAppendStepObservation(sn.ID, kind, v.obsDraft)
												v.obsDraft = ""
												v.obsComposerStep = ""
												v.invalidate()
											}
										})
									})
									components.Button("记录", components.ButtonPrimary).OnClick(func() {
										if strings.TrimSpace(v.obsDraft) != "" {
											kind := "observation"
											if v.obsIsDev {
												kind = "deviation"
											}
											v.OnAppendStepObservation(sn.ID, kind, v.obsDraft)
											v.obsDraft = ""
											v.obsComposerStep = ""
											v.invalidate()
										}
									})
									components.Button("取消", components.ButtonGhost).OnClick(func() {
										v.obsDraft = ""
										v.obsComposerStep = ""
										v.invalidate()
									})
								})
							}
						})
						i = j
						continue
					}
					if vs.seg.Kind == SegmentModule && vs.seg.Module != nil && vs.seg.Module.Kind == "material" {
						mats := []Module{*vs.seg.Module}
						next := i + 1
						for next < endIdx {
							cand := visualSegs[next]
							if cand.seg.Kind == SegmentProse && strings.TrimSpace(cand.seg.Text) == "" {
								peek := next + 1
								for peek < endIdx && visualSegs[peek].seg.Kind == SegmentProse && strings.TrimSpace(visualSegs[peek].seg.Text) == "" {
									peek++
								}
								if peek < endIdx && visualSegs[peek].seg.Kind == SegmentModule && visualSegs[peek].seg.Module != nil && visualSegs[peek].seg.Module.Kind == "material" {
									next = peek
									continue
								}
								break
							}
							if cand.seg.Kind == SegmentModule && cand.seg.Module != nil && cand.seg.Module.Kind == "material" {
								mats = append(mats, *cand.seg.Module)
								next++
								continue
							}
							break
						}
						renderMaterialGroup(v, mats)
						i = next
						continue
					}
					if !v.MobileCompact {
						if nextIdx := nextNonBlankVisualSegIndex(visualSegs, i, endIdx); nextIdx > i && canPairVisualSegments(v.Doc, vs, visualSegs[nextIdx], colW) {
							leftSeg := vs
							rightSeg := visualSegs[nextIdx]
							leftGrow := float32(1)
							rightGrow := float32(1)
							lc, rc := pairClassForSegment(leftSeg), pairClassForSegment(rightSeg)
							if lc == "plate" && rc == "group_table" {
								leftGrow = 1.55
							} else if lc == "group_table" && rc == "plate" {
								rightGrow = 1.55
							}
							pairKey := fmt.Sprintf("%d-%d", leftSeg.seg.Start, rightSeg.seg.Start)
							pairGap := float32(tok.Spacing12)
							totalGrow := leftGrow + rightGrow
							leftW := max(float32(0), (colW-pairGap)*(leftGrow/totalGrow))
							rightW := max(float32(0), (colW-pairGap)*(rightGrow/totalGrow))
							ui.Row().Key("pair-row:"+pairKey).Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(pairGap)).Children(func() {
								ui.Box().Key("pair-l:"+pairKey).Style(style.Grow(leftGrow), style.Basis(0), style.MinWidth(0)).Children(func() {
									prevPaired := v.inPairedRow
									prevSuppress := v.suppressLeftGutter
									prevColW := v.currentColW
									v.inPairedRow = true
									v.suppressLeftGutter = false
									v.currentColW = leftW
									renderSingleSegment(leftSeg, false)
									v.inPairedRow = prevPaired
									v.suppressLeftGutter = prevSuppress
									v.currentColW = prevColW
								})
								ui.Box().Key("pair-r:"+pairKey).Style(style.Grow(rightGrow), style.Basis(0), style.MinWidth(0), style.Overflow(style.Clip)).Children(func() {
									prevPaired := v.inPairedRow
									prevSuppress := v.suppressLeftGutter
									prevColW := v.currentColW
									v.inPairedRow = true
									v.suppressLeftGutter = true
									v.currentColW = rightW
									renderSingleSegment(rightSeg, nextIdx == len(visualSegs)-1)
									v.inPairedRow = prevPaired
									v.suppressLeftGutter = prevSuppress
									v.currentColW = prevColW
								})
							})
							i = nextIdx + 1
							continue
						}
					}
					prevColW := v.currentColW
					v.currentColW = colW
					renderSingleSegment(vs, i == len(visualSegs)-1)
					v.currentColW = prevColW
					i++
				}
			}
			ui.DynamicOn(func() int {
				return docWidthBucket(resolveAvailW(colSize.Get().Width))
			}, func(_ int) {
				renderedTrailingEditableProse = false
				prevAnchorID = "__start__"
				embedOrdinal = 0
				availW := resolveAvailW(colSize.Peek().Width)
				prevColW := v.currentColW
				v.currentColW = availW
				ui.Column().Style(style.Width(style.Fill), style.Gap(docGap)).Children(func() {
					renderRange(0, len(visualSegs), availW)

					// Always-ready Notion-style writable trailing Markdown line in Edit Mode:
					// Guarantees that after inserting ANY top-level plate/group/calc/step/embed,
					// the user can immediately keep writing Markdown or type `/` right below it.
					if editableDesign && !renderedTrailingEditableProse {
				tailKey := "prose-after:" + prevAnchorID
				tailOff := len(src)
				if fnDoc != nil && fnDoc.TrailingDefStart >= 0 && fnDoc.TrailingDefStart < tailOff {
					tailOff = fnDoc.TrailingDefStart
					for tailOff > 0 && (src[tailOff-1] == '\n' || src[tailOff-1] == '\r') {
						tailOff--
					}
				}
				tailCommitted := false
				tailSpanStart, tailSpanEnd := 0, 0
				if v.liveEditors != nil {
					if ent := v.liveEditors[tailKey]; ent != nil {
						ent.hasSpan = false
					}
				}
				v.renderLiveMarkdownSegmentFull(

					tailKey,
					"科学笔记正文",
					"",
					tailOff,
					false,
					!v.ReadOnly,
					"继续输入文字，或敲 / 插入科研组件…",
					"",
					true,
					func(nextText string) string {
						if v.Doc == nil || (v.OnChange == nil && v.OnLiveProseChange == nil) {
							return ""
						}
						if !tailCommitted && nextText == "" {
							return ""
						}
						var ent *liveEditorEntry
						if v.liveEditors != nil {
							ent = v.liveEditors[tailKey]
						}
						if tailCommitted {
							if ent != nil && ent.hasSpan {
								tailSpanStart, tailSpanEnd = ent.spanStart, ent.spanEnd
							}
							if nextSrc, err := ReplaceByteRange(v.Doc.Source, tailSpanStart, tailSpanEnd, nextText); err == nil {
								oldEnd := tailSpanEnd
								tailSpanEnd = tailSpanStart + len(nextText)
								if ent != nil {
									ent.docOffset = tailSpanStart
									ent.spanStart = tailSpanStart
									ent.spanEnd = tailSpanEnd
									ent.hasSpan = true
								}
								if delta := tailSpanEnd - oldEnd; delta != 0 {
									v.shiftSpansAfterEdit(tailKey, oldEnd, delta)
								}
								v.emitProseChange(nextSrc)
								return nextSrc
							}
							return ""
						}
						if fnDoc != nil && fnDoc.TrailingDefStart >= 0 {
							insertAt := fnDoc.TrailingDefStart
							if ent != nil && ent.docOffset >= 0 && ent.docOffset <= len(v.Doc.Source) {
								insertAt = ent.docOffset
							}
							for insertAt > 0 && (v.Doc.Source[insertAt-1] == '\n' || v.Doc.Source[insertAt-1] == '\r') {
								insertAt--
							}
							prefix := "\n\n"
							if insertAt == 0 {
								prefix = ""
							}
							suffix := ""
							if insertAt < len(v.Doc.Source) && !strings.HasSuffix(nextText, "\n") {
								suffix = "\n\n"
							}
							nextSrc := v.Doc.Source[:insertAt] + prefix + nextText + suffix + strings.TrimLeft(v.Doc.Source[insertAt:], "\r\n")
							tailCommitted = true
							tailSpanStart = insertAt + len(prefix)
							tailSpanEnd = tailSpanStart + len(nextText)
							if ent != nil {
								ent.docOffset = tailSpanStart
								ent.spanStart = tailSpanStart
								ent.spanEnd = tailSpanEnd
								ent.hasSpan = true
							}
							v.emitProseChange(nextSrc)
							return nextSrc
						}
						sep := "\n"
						if strings.HasSuffix(v.Doc.Source, "\n\n") {
							sep = ""
						} else if !strings.HasSuffix(v.Doc.Source, "\n") {
							sep = "\n\n"
						} else if strings.HasSuffix(strings.ToLower(strings.TrimRight(v.Doc.Source, " \t\r\n")), "</step>") {
							sep = "\n"
						}
						if guarded, changed := GuardStepTagLineBoundary(nextText); changed {
							nextText = guarded
						}
						tailCommitted = true
						tailSpanStart = len(v.Doc.Source) + len(sep)
						tailSpanEnd = tailSpanStart + len(nextText)
						if ent != nil {
							ent.docOffset = tailSpanStart
							ent.spanStart = tailSpanStart
							ent.spanEnd = tailSpanEnd
							ent.hasSpan = true
						}
						nextSrc := v.Doc.Source + sep + nextText
						v.emitProseChange(nextSrc)
						return nextSrc
					},
					nil,
				)
					}
				})
				v.currentColW = prevColW
			})

			// Component Browser renders only when explicitly opened (insertion lives in `/` slash commands).
			if editableDesign && v.OnExecuteSlash != nil {
				if v.ComponentBrowserOpen {
					insertAt := v.componentBrowserInsertOffset
					if insertAt <= 0 || insertAt > len(src) {
						insertAt = len(src)
					}
					insertKind := func(kind string) {
						switch kind {
						case "plate":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "plate.create", Kind: "plate"}, "", insertAt)
						case "group_table":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "group.create", Kind: "group_table"}, "", insertAt)
						case "plate_heatmap":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "plate.create", Kind: "plate", Preset: "heatmap"}, "", insertAt)
						case "allocation_matrix":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "block.insert", Kind: "data_table", Preset: "allocation_matrix"}, "", insertAt)
						case "slide_rack":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "plate.create", Kind: "plate", Preset: "slide_rack"}, "", insertAt)
						case "proportional_timeline":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "block.insert", Kind: "timer", Preset: "proportional_timeline"}, "", insertAt)
						case "image_compare":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "block.insert", Kind: "attachment", Preset: "image_compare"}, "", insertAt)
						case "gel_lanes":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "plate.create", Kind: "plate", Preset: "gel_lanes"}, "", insertAt)
						case "wb_membrane_cut":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "block.insert", Kind: "attachment", Preset: "wb_membrane_cut"}, "", insertAt)
						case "thermocycler":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "block.insert", Kind: "timer", Preset: "thermocycler"}, "", insertAt)
						case "group_mastermix":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "block.insert", Kind: "calculator", Preset: "group_mastermix"}, "", insertAt)
						case "factorial_matrix":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "block.insert", Kind: "data_table", Preset: "factorial_matrix"}, "", insertAt)
						case "workflow_dag":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "block.insert", Kind: "subflow", Preset: "workflow_dag"}, "", insertAt)
						case "aliquot_transfer":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "block.insert", Kind: "data_table", Preset: "aliquot_transfer"}, "", insertAt)
						case "qc_gate":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "block.insert", Kind: "checklist", Preset: "qc_gate"}, "", insertAt)
						case "schedule_calendar":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "block.insert", Kind: "timer", Preset: "schedule_calendar"}, "", insertAt)
						case "group_compare":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "block.insert", Kind: "data_table", Preset: "group_compare"}, "", insertAt)
						case "cryo_box":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "plate.create", Kind: "plate", Preset: "cryo_box"}, "", insertAt)
						case "culture_dish":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "plate.create", Kind: "plate", Preset: "culture_dish"}, "", insertAt)
						case "animal_cage":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "plate.create", Kind: "plate", Preset: "animal_cage"}, "", insertAt)
						case "randomization_blinding":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "block.insert", Kind: "data_table", Preset: "randomization_blinding"}, "", insertAt)
						case "centrifuge_calc":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "block.insert", Kind: "calculator", Preset: "centrifuge_calc"}, "", insertAt)
						case "molarity_calc":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "block.insert", Kind: "calculator", Preset: "molarity_calc"}, "", insertAt)
						case "reagent_budget":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "block.insert", Kind: "data_table", Preset: "reagent_budget"}, "", insertAt)
						case "multilayer_stack":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "block.insert", Kind: "data_table", Preset: "multilayer_stack"}, "", insertAt)
						case "quantitative_canvas":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "block.insert", Kind: "attachment", Preset: "quantitative_canvas"}, "", insertAt)
						case "conceptual_schematic":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "block.insert", Kind: "figure", Preset: "conceptual_schematic"}, "", insertAt)
						case "data_table":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "block.insert", Kind: "data_table"}, "", insertAt)
						case "seeding", "ratio_dilution", "serial_dilution", "standard_curve", "dose_response":
							v.OnExecuteSlash(SlashCommandItem{CommandID: "block.insert", Kind: "calculator", Preset: kind}, "", insertAt)
						case "step_heading":
							if v.OnChange != nil {
								nextSrc := insertMarkdownSnippetAt(src, insertAt, "#@ 1. 新实验步骤")
								v.OnChange(nextSrc)
							}
						case "checklist":
							if v.OnChange != nil {
								nextSrc := insertMarkdownSnippetAt(src, insertAt, "- [ ] 待核对实验步骤")
								v.OnChange(nextSrc)
							}
						default:
							v.OnExecuteSlash(SlashCommandItem{CommandID: "block.insert", Kind: kind}, "", insertAt)
						}
						v.componentBrowserInsertOffset = 0
						v.ComponentBrowserOpen = false
						v.invalidate()
					}
					cb := v.ensureComponentBrowserState(insertKind)
					vizui.RenderComponentBrowser(tok.Tokens, cb, v.MobileCompact)

					// Surface registry-driven Custom/Generated items by default, plus L2/L1 when toggle is enabled.
					pickerItems := vizreg.DefaultRegistry().PickerItems(v.ShowAdvancedPrimitives)
					var customItems, advItems []*ir.ComponentDef
					for _, d := range pickerItems {
						if d.Origin == ir.OriginCustom || d.Origin == ir.OriginGenerated {
							customItems = append(customItems, d)
						} else if v.ShowAdvancedPrimitives && (d.Tier == ir.TierL2 || d.Tier == ir.TierL1) {
							advItems = append(advItems, d)
						}
					}
					renderPickerGroup := func(header string, defs []*ir.ComponentDef) {
						if len(defs) == 0 {
							return
						}
						ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Padding(float32(tok.Spacing8), 0, 0, 0)).Children(func() {
							ui.Text(header).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted))
							ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
								for _, d := range defs {
									d := d
									originLbl := ""
									icon := lucide.Box()
									if d.Origin == ir.OriginCustom {
										originLbl = "自定义"
										icon = lucide.Bookmark()
									} else if d.Origin == ir.OriginGenerated {
										originLbl = "AI 生成"
										icon = lucide.Sparkles()
									} else if d.Tier == ir.TierL2 {
										icon = lucide.SlidersHorizontal()
									}
									tile := craft.ComponentPickerTile(
										tok.Tokens,
										"reg-picker:"+d.ID,
										d.Title,
										d.Subtitle,
										string(d.Tier),
										originLbl,
										icon,
										false,
										func() { insertKind(d.ID) },
									)
									tile.Label("插入 " + d.Title)
								}
							})
						})
					}
					renderPickerGroup("我的自定义与 AI 生成组件", customItems)
					if v.ShowAdvancedPrimitives {
						renderPickerGroup("基础与组合组件", advItems)
					}
				}
			}

			// Always-ready Lab Mode blank writing slot at the end of the document
			if labWritable {
				lastSeg := segs[len(segs)-1]
				lastSegKey := "prose-after:" + prevAnchorID
				if lastSeg.Kind != SegmentProse || !v.labBlankNotes[lastSegKey] {
					labTailKey := "lab-tail-note"
					draft := v.ensureWidgetDraft(labTailKey, "")
					commitLabDraft := func(textToSave string) {
						if strings.TrimSpace(textToSave) == "" || v.OnChange == nil {
							return
						}
						v.parkFocusedLiveEditor()
						if v.lastFocusedLiveKey == labTailKey {
							v.lastFocusedLiveKey = ""
						}
						sep := "\n\n"
						if strings.HasSuffix(src, "\n\n") {
							sep = ""
						} else if strings.HasSuffix(src, "\n") {
							sep = "\n"
						}
						nextSrc := src + sep + strings.TrimRight(textToSave, "\r\n") + "\n"
						*draft = ""
						if v.liveEditors != nil {
							delete(v.liveEditors, labTailKey)
						}
						v.OnChange(nextSrc)
					}
					ui.Column().Key("lab-tail-box").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated.Alpha(0.45)), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Icon(lucide.PenLine()).Style(style.Width(float32(tok.Spacing12)), style.Height(float32(tok.Spacing12)), style.TextColor(tok.Accent))
							ui.Text("实验空白补记区（原文已锁防误触，此处可自由记录与贴图关联）").
								Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						})
						v.renderLiveMarkdownSegmentFull(

							labTailKey,
							"实验空白补记区",
							*draft,
							len(src),
							false,
							true,
							"在此记录现场现象、偏离或临时备注（失焦或点击写入自动追加至文档末尾）…",
							"",
							true,
							func(next string) string {
								prevNonEmpty := strings.TrimSpace(*draft) != ""
								*draft = next
								if (strings.TrimSpace(next) != "") != prevNonEmpty {
									v.invalidate()
								}
								return ""
							},
							func(curText string) {
								commitLabDraft(curText)
							},
						)
						if strings.TrimSpace(*draft) != "" {
							ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
								components.Button("写入实验记录", components.ButtonSecondary).OnClick(func() {
									commitLabDraft(*draft)
								})
							})
						}
					})
				}
			}
		})
	}

	if showSidenotes {
		ui.Row().Key("unified-doc-split").Style(style.Width(style.Fill), style.Justify(style.Center), style.Align(style.Start), style.Gap(float32(tok.Spacing24))).Children(func() {
			buildDocCol()
			v.renderSidenoteRail(tok, fnDoc, editableDesign || labWritable, sideW)
		})
	} else {
		v.railHoveredFNID = ""
		buildDocCol()
	}
	v.renderMobileSheets(tok)
}

func (v *View) ensureFootnoteDraft(id, body string) *string {
	if v.footnoteDrafts == nil {
		v.footnoteDrafts = map[string]*string{}
	}
	p, ok := v.footnoteDrafts[id]
	if !ok {
		cp := body
		p = &cp
		v.footnoteDrafts[id] = p
	}
	return p
}

func (v *View) commitFootnoteBody(id, nextBody string) {
	if v.Doc == nil || v.OnChange == nil {
		return
	}
	nextSrc := UpsertFootnoteBody(v.Doc.Source, id, nextBody)
	if nextSrc != v.Doc.Source {
		v.OnChange(nextSrc)
	}
}

func (v *View) deleteFootnoteByID(id string) {
	if v.Doc == nil || v.OnChange == nil {
		return
	}
	nextSrc := DeleteFootnote(v.Doc.Source, id)
	if v.footnoteDrafts != nil {
		delete(v.footnoteDrafts, id)
	}
	if v.footnoteCollapsed != nil {
		delete(v.footnoteCollapsed, id)
	}
	if v.editingFootnoteID == id {
		v.editingFootnoteID = ""
	}
	if v.openFootnotePopoverID == id {
		v.openFootnotePopoverID = ""
	}
	if v.mobileFootnoteSheetID == id {
		v.mobileFootnoteSheetID = ""
		v.mobileFootnoteSheetOpen = false
	}
	if nextSrc != v.Doc.Source {
		v.OnChange(nextSrc)
	}
}

func singleLineFootnotePreview(body string) string {
	s := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", " "), "\n", " "))
	return s
}

func (v *View) renderSidenoteRail(tok theme.Tokens, fnDoc *FootnoteDoc, editable bool, width float32) {
	if fnDoc == nil || len(fnDoc.Entries) == 0 {
		v.railHoveredFNID = ""
		return
	}
	v.railHoveredFNID = ""
	rail := ui.Box().Key("sidenote-rail").Style(style.Width(width), style.NoShrink(true))
	cursorY := float32(0)

	rail.Children(func() {
		for _, fn := range fnDoc.Entries {
			if fn.FirstRefOffset < 0 {
				continue
			}
			fn := fn
			collapsed := v.footnoteCollapsed[fn.ID]
			isEditing := editable && v.editingFootnoteID == fn.ID
			topY := v.footnoteAnchorY[fn.ID]
			if topY < cursorY {
				topY = cursorY
			}
			hoveredSig := ui.NewSignal(false)
			noteBox := ui.Box().Key("sn:"+fn.ID).Style(style.Position(style.Absolute), style.Top(topY), style.Left(0), style.Right(0), style.Width(style.Fill)).
				OnHover(func(in bool) {
					hoveredSig.Set(in)
					if in {
						v.railHoveredFNID = fn.ID
					} else if v.railHoveredFNID == fn.ID {
						v.railHoveredFNID = ""
					}
				})
			isActive := isEditing || v.pillHoveredFNID == fn.ID || v.openFootnotePopoverID == fn.ID
			hairCol := func() style.Color {
				if isActive || hoveredSig.Get() {
					return tok.Accent
				}
				return tok.Border.Alpha(0.75)
			}
			numCol := func() style.Color {
				if isActive || hoveredSig.Get() {
					return tok.Accent
				}
				return tok.TextMuted
			}
			txtCol := func() style.Color {
				if isActive || hoveredSig.Get() {
					return tok.Text
				}
				return tok.TextMuted
			}

			noteBox.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Stretch), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Box().Style(style.Width(2), style.Radius(float32(tok.PillRadius)), style.Background(hairCol), style.NoShrink(true))
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
						if collapsed && !isEditing {
							cBtn := ui.ButtonBase().Key("sn-expand:"+fn.ID).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4)*0.4, float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Hover(style.Background(tok.GhostHover)), ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true})).
								Label(fmt.Sprintf("展开批注 %d", fn.Number))
							theme.ApplyTactilePress(cBtn)
							cBtn.Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
									ui.Text(strconv.Itoa(fn.Number)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(numCol), style.FontFeatures("tnum"), style.NoShrink(true))
									prev := firstNonEmpty(singleLineFootnotePreview(fn.Body), "待填写…")
									ui.Text(prev).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(txtCol), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
									ui.Icon(lucide.ChevronRight()).Style(style.Width(float32(tok.Spacing12)), style.Height(float32(tok.Spacing12)), style.TextColor(tok.TextMuted), style.NoShrink(true))
								})
							})
							previewOpen := ui.NewSignal(false)
							components.PreviewCard(cBtn, func(panel ui.Element) {
								v.renderFootnotePreviewCard(panel, tok, fn, editable)
							}, ui.PreviewCardOptions{Open: previewOpen})
							cBtn.OnClick(func() {
								previewOpen.Set(false)
								v.footnoteCollapsed[fn.ID] = false
								v.invalidate()
							})
							return
						}

						if isEditing {
							draft := v.ensureFootnoteDraft(fn.ID, fn.Body)
							draftSig := stringSignalFromPtr(v, "sn-draft:"+fn.ID, draft)
							ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Text(strconv.Itoa(fn.Number)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.NoShrink(true))
								ui.Spacer()
								compactIconButton(lucide.ChevronUp(), "折叠批注", components.ButtonGhost).Key("sn-col-ed:" + fn.ID).KeepFocus().OnClick(func() {
									v.commitFootnoteBody(fn.ID, draftSig.Peek())
									v.editingFootnoteID = ""
									v.footnoteCollapsed[fn.ID] = true
									v.invalidate()
								})
								compactIconButton(lucide.Trash(), "删除批注", components.ButtonGhost).Key("sn-del-ed:" + fn.ID).KeepFocus().OnClick(func() {
									v.deleteFootnoteByID(fn.ID)
									v.invalidate()
								})
							})
							ti := ui.TextAreaBase(draftSig).Placeholder("输入注意事项…")
							ti.Style(
								style.Width(style.Fill),
								style.FontSize(float32(tok.TextMeta)),
								style.TextColor(tok.Text),
								style.Padding(float32(tok.Spacing8), float32(tok.Spacing8)),
								style.Radius(float32(tok.ControlRadius)),
								style.Background(tok.Surface),
								style.BorderWidth(1),
								style.BorderColor(tok.Border),
								style.Focused(style.BorderColor(tok.BorderStrong)),
							)

							if v.footnoteFocusPending == fn.ID {
								ti.AutoFocus()
								v.footnoteFocusPending = ""
							}
							ti.OnShortcut(0, ui.KeyEscape, func() {
								if v.footnoteDrafts != nil {
									delete(v.footnoteDrafts, fn.ID)
								}
								v.editingFootnoteID = ""
								v.invalidate()
							})
							ti.OnShortcut(ui.Cmd, ui.KeyEnter, func() {
								v.commitFootnoteBody(fn.ID, draftSig.Peek())
								v.editingFootnoteID = ""
								v.invalidate()
							})
							ti.OnFocus(func(focused bool) {
								if !focused {
									v.commitFootnoteBody(fn.ID, draftSig.Peek())
									v.editingFootnoteID = ""
									v.invalidate()
								}
							})
							return
						}

						// Expanded quiet Tufte note (default state): number + soft-wrap body + hover-only fold/delete micro-icons
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Text(strconv.Itoa(fn.Number)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(numCol), style.FontFeatures("tnum"), style.NoShrink(true))
							bodyTxt := firstNonEmpty(strings.TrimSpace(fn.Body), "补充注意事项…")
							if editable {
								edBtn := ui.ButtonBase().Key("sn-body:"+fn.ID).Style(style.Grow(1), style.MinWidth(0), style.Padding(0, float32(tok.Spacing4)*0.5), style.Radius(float32(tok.ControlRadius)), style.Hover(style.Background(tok.GhostHover)), ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true})).
									Label(fmt.Sprintf("编辑批注 %d", fn.Number))
								theme.ApplyTactilePress(edBtn)
								edBtn.Children(func() {
									ui.Text(bodyTxt).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(txtCol))
								})
								edBtn.OnClick(func() {
									if v.footnoteDrafts != nil {
										delete(v.footnoteDrafts, fn.ID)
									}
									v.ensureFootnoteDraft(fn.ID, fn.Body)
									v.editingFootnoteID = fn.ID
									v.footnoteFocusPending = fn.ID
									v.invalidate()
								})
							} else {
								ui.Text(bodyTxt).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(txtCol), style.Grow(1), style.MinWidth(0))
							}
							ui.Show(hoveredSig.Get, func() {
								ui.Row().Style(style.Align(style.Center), style.NoShrink(true)).Children(func() {
									colBtn := compactIconButton(lucide.ChevronUp(), "折叠", components.ButtonGhost).Key("sn-col:" + fn.ID)
									colBtn.KeepFocus()
									colBtn.OnClick(func() {
										v.footnoteCollapsed[fn.ID] = true
										v.invalidate()
									})
									if editable {
										delBtn := compactIconButton(lucide.Trash(), "删除", components.ButtonGhost).Key("sn-del:" + fn.ID)
										delBtn.KeepFocus()
										delBtn.OnClick(func() {
											v.deleteFootnoteByID(fn.ID)
											v.invalidate()
										})
									}
								})
							})
						})
					})
				})
			})
			h := noteBox.Bounds().H
			if h <= 0 {
				if collapsed && !isEditing {
					h = float32(tok.Spacing24)
				} else if isEditing {
					h = float32(tok.Spacing48) + float32(tok.Spacing12)
				} else {
					h = float32(tok.Spacing32) + float32(tok.Spacing8)
				}
			}
			v.footnoteNoteH[fn.ID] = h
			cursorY = topY + h + float32(tok.Spacing12)
		}
	})
	if cursorY > 0 {
		rail.Style(style.MinHeight(cursorY + float32(tok.Spacing8)))
	}
}

func (v *View) renderFootnotePreviewCard(panel ui.Element, tok theme.Tokens, fn FootnoteEntry, editable bool) {
	theme.ApplyPanelGlass(panel, tok, 0.35)
	panel.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Textf("批注 %d", fn.Number).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
			ui.Spacer()
			if editable {
				ui.Text("编辑").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
			}
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
		ui.Text(firstNonEmpty(strings.TrimSpace(fn.Body), "暂无批注内容")).
			Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text))
	})
}

func (v *View) renderFootnotePopoverContent(tok theme.Tokens, fn FootnoteEntry, editable bool) {
	ui.Column().Key("fn-pop:"+fn.ID).Style(style.Width(float32(tok.Spacing48)*6.2), style.Padding(float32(tok.Spacing12)), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Textf("批注 %d", fn.Number).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
			ui.Spacer()
			if editable {
				compactIconButton(lucide.Trash(), "删除批注", components.ButtonGhost).Key("fnp-del:" + fn.ID).OnClick(func() {
					v.deleteFootnoteByID(fn.ID)
					v.invalidate()
				})
			}
			compactIconButton(lucide.X(), "收起气泡", components.ButtonGhost).Key("fnp-cls:" + fn.ID).OnClick(func() {
				if editable && v.footnoteDrafts != nil {
					if d, ok := v.footnoteDrafts[fn.ID]; ok && d != nil {
						v.commitFootnoteBody(fn.ID, *d)
					}
				}
				v.openFootnotePopoverID = ""
				v.editingFootnoteID = ""
				v.invalidate()
			})
		})
		if editable {
			draft := v.ensureFootnoteDraft(fn.ID, fn.Body)
			draftSig := stringSignalFromPtr(v, "fnp-draft:"+fn.ID, draft)
			ti := ui.TextAreaBase(draftSig).Placeholder("记录操作注意事项或踩坑提醒…")
			ti.Style(style.Width(style.Fill), style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.Padding(float32(tok.Spacing8), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border))

			if v.footnoteFocusPending == fn.ID {
				ti.AutoFocus()
				v.footnoteFocusPending = ""
			}
			ti.OnFocus(func(focused bool) {
				if !focused {
					v.commitFootnoteBody(fn.ID, draftSig.Peek())
				}
			})
			ti.OnShortcut(ui.Cmd, ui.KeyEnter, func() {
				v.commitFootnoteBody(fn.ID, draftSig.Peek())
				v.openFootnotePopoverID = ""
				v.editingFootnoteID = ""
				v.invalidate()
			})
		} else {
			ui.Text(firstNonEmpty(strings.TrimSpace(fn.Body), "暂无批注内容")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
		}
	})
}

// stripDuplicateLeadingH1 removes a leading Markdown `# Title` line in UnifiedLive
// mode when it duplicates the rendered inline document title, preventing double H1s.
func stripDuplicateLeadingH1(body, docTitle string) string {
	lines := strings.Split(body, "\n")
	norm := func(s string) string {
		s = strings.TrimSpace(strings.ToLower(s))
		s = strings.TrimSuffix(s, "(asterml v2)")
		return strings.TrimSpace(s)
	}
	want := norm(docTitle)
	for i, ln := range lines {
		tr := strings.TrimSpace(ln)
		if tr == "" {
			continue
		}
		if strings.HasPrefix(tr, "# ") {
			h1 := strings.TrimSpace(strings.TrimPrefix(tr, "# "))
			if want == "" || norm(h1) == want || strings.Contains(norm(h1), want) || strings.Contains(want, norm(h1)) {
				return strings.Join(append(lines[:i], lines[i+1:]...), "\n")
			}
		}
		break
	}
	return body
}

// RenderPlateOverlay draws the zoomed plate overlay when ExpandedPlate is active.
// Hosts calling StepBlockComposer (Design/Run/Notebook) should call this at page root.
func (v *View) RenderPlateOverlay() {
	v.plateOverlay()
}

func (v *View) renderCardPreviewModule(kind string, data map[string]any) bool {
	c := ui.Current()
	if c == nil || len(data) == 0 {
		return false
	}
	tok := theme.GetTokens(c.Theme())
	return chatfence.RenderAsterLabModuleCard(kind, data, chatfence.Config{
		Tokens: tok.Tokens,
	})
}

func (v *View) codeBlock(_ *ui.Context, block *markdown.CodeBlockView) {
	if block.Language != "asterlab" {
		markdown.DefaultCodeBlock(block)
		return
	}
	registry := v.Registry
	if registry == nil {
		registry = BuiltinRegistry()
	}
	module, err := parseModuleWith(block.Code(), 0, 0, registry)
	if err != nil {
		// Gracefully degrade chat-card shorthand asterlab blocks (protocol_brief, mass_volume, etc.)
		// via AsterCore's ParseResilient + chatfence card renderer instead of a hard red error wall.
		if pdoc, blkErrs := ParseResilient("```asterlab\n" + block.Code() + "\n```"); pdoc != nil && len(blkErrs) == 0 && len(pdoc.Modules) > 0 {
			m := pdoc.Modules[0]
			if m.CardPreview && v.renderCardPreviewModule(m.Kind, m.Data) {
				return
			}
			v.renderRegisteredModule(registry, m.Kind, m.Schema, m.ID, m.Data)
			return
		}
		v.moduleError(err)
		return
	}
	v.renderRegisteredModule(registry, module.Kind, module.Schema, module.ID, module.Data)
}

// renderRegisteredModule checks the surface declared for this mode and then
// renders the module through the registered implementation.
func (v *View) renderUnifiedExperimentPurpose(moduleID string, data map[string]any) {
	c := ui.Current()
	tok := theme.GetTokens(ui.Untrack(c.Theme))
	obj := strings.TrimSpace(textValue(data, "objective"))
	unit := strings.TrimSpace(textValue(data, "experimental_unit"))
	editable := v.Mode == ModeDesign && !v.ReadOnly && v.Can(PermDocumentEdit)
	if !editable && obj == "" && unit == "" {
		return
	}
	ui.Column().Key("live-exp-obj:"+moduleID).Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), 0), style.Align(style.Start), style.Gap(float32(tok.Spacing12))).Children(func() {
			ui.Text("实验目的").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted), style.Padding(float32(tok.Spacing4)*0.5, 0, 0, 0), style.SingleLine(true), style.NoShrink(true))
			if editable {
				editOpen := v.ensureWidgetBool("exp_obj_edit:" + moduleID)
				if *editOpen {
					buf := v.ensureWidgetDraft("exp_obj:"+moduleID, obj)
					draftSig := stringSignalFromPtr(v, "exp_obj_sig:"+moduleID, buf)
					ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						ti := ui.TextAreaBase(draftSig).Placeholder("一句话说明本实验要验证的科学问题或目标…").AutoFocus()
						ti.Style(
							style.Width(style.Fill),
							style.MinHeight(float32(tok.Spacing48)*2),
							style.FontSize(float32(tok.TextBody)),
							style.TextColor(tok.Text),
							style.LineHeight(1.5),
							style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(tok.AccentSoftBg),
							ui.Animate(&ui.Transition{Animation: theme.MotionMicroFade, Colors: true}),
						)
						commit := func() {
							val := strings.TrimSpace(draftSig.Peek())
							*buf = val
							*editOpen = false
							if val != obj {
								v.emitAnyModuleEdit(moduleID, map[string]any{"objective": val})
							} else {
								v.invalidate()
							}
						}
						ti.OnShortcut(ui.Cmd, ui.KeyEnter, commit)
						ti.OnShortcut(0, ui.KeyEscape, func() {
							*buf = obj
							*editOpen = false
							v.invalidate()
						})
						ti.OnFocus(func(focused bool) {
							if !focused {
								commit()
							}
						})
					})
				} else {
					dispText := obj
					txtColor := tok.Text
					if dispText == "" {
						dispText = "一句话说明本实验要验证的科学问题或目标…"
						txtColor = tok.TextMuted
					}
					ui.Box().Key("exp-obj-read:"+moduleID).Style(
						style.Grow(1),
						style.MinWidth(0),
						style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing4)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(style.Transparent),
						style.Hover(style.Background(tok.GhostHover)),
						style.Cursor(style.CursorPointer),
						ui.Animate(&ui.Transition{Animation: theme.MotionMicroFade, Colors: true}),
					).OnClick(func() {
						*editOpen = true
						v.invalidate()
					}).Children(func() {
						ui.Text(dispText).Style(
							style.Width(style.Fill),
							style.FontSize(float32(tok.TextBody)),
							style.TextColor(txtColor),
							style.LineHeight(1.5),
						)
					})
				}
			} else if obj != "" {
				ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					ui.Text(obj).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.LineHeight(1.5))
				})
			}
		})
		if unit != "" {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(float32(tok.Spacing12))).Children(func() {
				ui.Text("实验单位").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted), style.SingleLine(true), style.NoShrink(true))
				ui.Text(unit).Style(style.Grow(1), style.MinWidth(0), style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.LineHeight(1.45))
			})
		}
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
	})
}

func (v *View) renderUnifiedAssayBar(moduleID string, data map[string]any) {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	title := strings.TrimSpace(textValue(data, "title"))
	endpoint := strings.TrimSpace(textValue(data, "endpoint"))
	endpointLabel := resolveDomainLabel(data, "endpoint_label", "endpoint", assayEndpointLabel)
	if endpointLabel != "" && IsRawIdentifier(endpointLabel) && title != "" && textValue(data, "endpoint_label") == "" {
		endpointLabel = ""
	}
	unit := strings.TrimSpace(textValue(data, "unit"))
	tps := stringList(data, "timepoints")
	editable := v.Mode == ModeDesign && !v.ReadOnly && v.Can(PermDocumentEdit)

	// Skip empty default assay boilerplate when no endpoint/unit/custom title is set.
	if title == "主检测流程" && endpoint == "" && endpointLabel == "" && unit == "" {
		return
	}

	ui.Row().Key("live-assay:"+moduleID).Style(style.Width(style.Fill), style.Wrap(true), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
		inlineBadge("检测指标")
		if editable {
			tBuf := v.ensureWidgetDraft("assay_title:"+moduleID, title)
			eBuf := v.ensureWidgetDraft("assay_ep:"+moduleID, endpointLabel)
			uBuf := v.ensureWidgetDraft("assay_unit:"+moduleID, DisplayUnit(unit))
			ui.Box().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3)).Children(func() {
				ti := BorderlessTextInput(tok, tBuf, float32(tok.TextData), true, "检测名称（如 CCK-8 活力）…")
				commitT := func() {
					if strings.TrimSpace(*tBuf) != title {
						v.emitAnyModuleEdit(moduleID, map[string]any{"title": strings.TrimSpace(*tBuf)})
					}
				}
				ti.OnSubmit(commitT)
				ti.OnFocus(func(focused bool) {
					if !focused {
						commitT()
					}
				})
			})
			ui.Text("终点:").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
			ui.Box().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48) * 3.5)).Children(func() {
				ei := BorderlessTextInput(tok, eBuf, float32(tok.TextData), false, "OD450")
				commitE := func() {
					nextVal := strings.TrimSpace(*eBuf)
					if nextVal != endpointLabel {
						if textValue(data, "endpoint_label") != "" {
							v.emitAnyModuleEdit(moduleID, map[string]any{"endpoint_label": nextVal})
						} else {
							v.emitAnyModuleEdit(moduleID, map[string]any{"endpoint": nextVal})
						}
					}
				}
				ei.OnSubmit(commitE)
				ei.OnFocus(func(focused bool) {
					if !focused {
						commitE()
					}
				})
			})
			ui.Text("单位:").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
			ui.Box().Style(style.Width(float32(tok.Spacing48) * 1.5)).Children(func() {
				uiIn := BorderlessTextInput(tok, uBuf, float32(tok.TextData), false, "AU")
				commitU := func() {
					if strings.TrimSpace(*uBuf) != DisplayUnit(unit) {
						v.emitAnyModuleEdit(moduleID, map[string]any{"unit": strings.TrimSpace(*uBuf)})
					}
				}
				uiIn.OnSubmit(commitU)
				uiIn.OnFocus(func(focused bool) {
					if !focused {
						commitU()
					}
				})
			})
		} else {
			summary := strings.Join(nonEmpty([]string{title, endpointLabel, DisplayUnit(unit)}), " · ")
			if summary != "" {
				ui.Text(summary).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
			}
		}
		if len(tps) > 0 {
			inlineBadge("时间点 " + strings.Join(tps, " / "))
		}
	})
}

func (v *View) renderRegisteredModule(registry *Registry, kind string, schema int, moduleID string, data map[string]any) {
	if v.UnifiedLive {
		switch kind {
		case "workflow":
			return
		case "experiment":
			v.renderUnifiedExperimentPurpose(moduleID, data)
			return
		case "assay":
			v.renderUnifiedAssayBar(moduleID, data)
			return
		case "step":
			prevStep := v.StepID
			v.StepID = moduleID
			defer func() { v.StepID = prevStep }()
			stepMod := Module{Kind: "step", ID: moduleID, Schema: schema, Data: data}
			renderLiveStepComposer(v, &stepMod)
			return
		}
	}
	spec, ok := registry.Lookup(kind, schema)
	if !ok {
		if IsChatCardKind(kind) && v.renderCardPreviewModule(kind, data) {
			return
		}
		v.rendererGap(kind, schema, "")
		return
	}
	key, declared := spec.Descriptor.RendererKey(v.Mode)
	if !declared {
		v.rendererGap(kind, schema, "")
		return
	}
	if v.UnifiedLive && key == "generic.editor" {
		if docKey, docOK := spec.Descriptor.RendererKey(ModeRun); docOK && registry.HasRenderer(docKey) && docKey != "generic.run" {
			key = docKey
		} else if nbKey, nbOK := spec.Descriptor.RendererKey(ModeNotebook); nbOK && registry.HasRenderer(nbKey) && nbKey != "generic.run" {
			key = nbKey
		}
	}
	if !registry.HasRenderer(key) {
		v.rendererGap(kind, schema, key)
		return
	}
	// Generic editor is a registered renderer capability; dispatch by key only.
	fn, _ := registry.Renderer(key)
	if fn == nil {
		v.rendererGap(kind, schema, key)
		return
	}
	prevID, prevKind, prevSchema, prevData := v.currentModuleID, v.currentModuleKind, v.currentModuleSchema, v.currentModuleData
	v.currentModuleID = moduleID
	v.currentModuleKind = kind
	v.currentModuleSchema = schema
	v.currentModuleData = data
	defer func() {
		v.currentModuleID, v.currentModuleKind, v.currentModuleSchema, v.currentModuleData = prevID, prevKind, prevSchema, prevData
	}()
	if !v.isExportRender && v.StepID == "" && kind != "plate" && kind != "step" && kind != "workflow" && kind != "experiment" {
		wrap := ui.Column().Style(style.Width(style.Fill))
		wrap.Children(func() {
			fn(v, data)
		})
		asterContextMenu(wrap, func(m *asterMenu) {
			v.buildComponentShareMenu(m, kind, schema, data)
		})
		return
	}
	fn(v, data)
}

// rendererGap reports a declared-but-unavailable or undeclared renderer as a
// visible capability gap. The host must never draw a guess.
func (v *View) rendererGap(kind string, schema int, key string) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	tok := theme.GetTokens(t)
	reason := "该模块未声明此视图的渲染能力"
	if key != "" {
		reason = fmt.Sprintf("渲染能力 %q 未被实现", key)
	}
	ui.Row().Style(style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.InfoBg), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle)).Children(func() {
		ui.Textf("%s@%d · %s", kind, schema, reason).
			Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.InfoText))
	})
}

func (v *View) moduleError(err error) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	tok := theme.GetTokens(t)
	ui.Row().Style(style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Danger.Alpha(.08)), style.BorderWidth(1), style.BorderColor(tok.Danger)).Children(func() {
		ui.Text("asterlab 模块无法解析："+err.Error()).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Danger))
	})
}

// RenderModule renders one already-parsed module through the same surface
// checks used for fenced AsterML blocks.
func (v *View) RenderModule(kind string, schema int, data map[string]any) {
	registry := v.Registry
	if registry == nil {
		registry = BuiltinRegistry()
	}
	moduleID, _ := data["id"].(string)
	v.renderRegisteredModule(registry, kind, schema, moduleID, data)
}

func plateExcludedSet(p *Plate) map[string]bool {
	excludedSet := map[string]bool{}
	if p == nil {
		return excludedSet
	}
	for _, ew := range p.ExcludedWells {
		if norm := strings.ToUpper(strings.TrimSpace(ew)); norm != "" {
			excludedSet[norm] = true
		}
	}
	return excludedSet
}

func plateAssignedCount(p *Plate) int {
	if p == nil {
		return 0
	}
	seen := map[string]bool{}
	for well, grp := range p.WellGroups() {
		if strings.TrimSpace(grp) != "" {
			seen[strings.ToUpper(strings.TrimSpace(well))] = true
		}
	}
	for well, role := range p.Roles {
		norm := strings.ToUpper(strings.TrimSpace(well))
		if norm == "" {
			continue
		}
		if plateui.IsPBSBarrierWell(plateui.WellState{SampleID: p.Samples[well], Role: role}, role) {
			seen[norm] = true
		}
	}
	return len(seen)
}

func (v *View) plate(p *Plate) {
	if p != nil && coreasterdoc.IsSlideRackPlate(localPlateToCorePlate(p)) {
		v.renderSlideRack(p)
		return
	}
	if p != nil && coreasterdoc.IsGelLanesPlate(localPlateToCorePlate(p)) {
		v.renderGelLanes(p)
		return
	}
	if p != nil {
		cp := localPlateToCorePlate(p)
		if coreasterdoc.IsCryoBoxPlate(cp) {
			v.renderCryoBox(p)
			return
		}
		if coreasterdoc.IsCultureDishPlate(cp) {
			v.renderCultureDish(p)
			return
		}
		if coreasterdoc.IsAnimalCagePlate(cp) {
			v.renderAnimalCage(p)
			return
		}
	}
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	tok := theme.GetTokens(t)
	dark := t != nil && t.Dark
	factorDims := p.FactorDimensions()
	layerSet := map[string]bool{}
	var layerNames []string
	addLayerName := func(n string) {
		n = strings.TrimSpace(n)
		if n != "" && !layerSet[n] {
			layerSet[n] = true
			layerNames = append(layerNames, n)
		}
	}
	for _, d := range factorDims {
		addLayerName(d)
	}
	for d := range p.Layers {
		addLayerName(d)
	}
	sort.Strings(layerNames)

	excludedSet := plateExcludedSet(p)
	pinnedSet, _, pinnedProvEntries := v.platePinnedProvenance(p)

	geometry, _ := geometryForPlate(p.Format, p.Topology, p.Rows, p.Columns)
	wells := map[string]plateui.WellState{}
	for well, group := range p.WellGroups() {
		fMap := copyStringMap(p.WellFactors(well))
		for lName, lVals := range p.Layers {
			if lv := strings.TrimSpace(lVals[well]); lv != "" {
				fMap[lName] = lv
			}
		}
		roleVal := p.Roles[well]
		// G-005F-2: Keep original group/role intact for excluded_wells; exclusion mark (⊘) is overlaid via ExcludedIDs.
		wells[well] = plateui.WellState{
			Group:     group,
			SampleID:  p.Samples[well],
			Replicate: p.Replicates[well],
			Role:      roleVal,
			Factors:   fMap,
		}
	}
	// Include layer-only wells that don't yet belong to a group
	for lName, lVals := range p.Layers {
		for well, lv := range lVals {
			if strings.TrimSpace(lv) == "" {
				continue
			}
			ws := wells[well]
			if ws.Factors == nil {
				ws.Factors = map[string]string{}
			}
			ws.Factors[lName] = lv
			wells[well] = ws
		}
	}
	if v.plateColorBy == nil {
		v.plateColorBy = map[string]string{}
	}
	if v.plateFactorKey == nil {
		v.plateFactorKey = map[string]string{}
	}
	if v.plateStates == nil {
		v.plateStates = map[string]*plateui.InteractionState{}
	}
	if v.plateSelections == nil {
		v.plateSelections = map[string][]string{}
	}
	st := v.plateStates[p.ID]
	if st == nil {
		st = &plateui.InteractionState{}
		v.plateStates[p.ID] = st
	}
	colorBy := v.plateColorBy[p.ID]
	if colorBy == "" {
		colorBy = "group"
	}
	factorKey := v.plateFactorKey[p.ID]
	if factorKey == "" && len(layerNames) > 0 {
		factorKey = layerNames[0]
		v.plateFactorKey[p.ID] = factorKey
	}

	editable := v.Mode == ModeDesign && !v.ReadOnly && v.Can(PermDocumentEdit)
	title := p.Title
	if strings.TrimSpace(title) == "" {
		if p.Topology == "dish" {
			title = fmt.Sprintf("培养皿分区（%d 区）", geometry.Rows*geometry.Columns)
		} else if p.Topology == "rack_1d" {
			title = fmt.Sprintf("%d 位样本架 / 泳道", geometry.Rows*geometry.Columns)
		} else {
			title = fmt.Sprintf("%d 孔板", p.Format)
		}
	} else if !editable && IsRawIdentifier(title) {
		title = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(title, "_", " "), "-", " "))
	}
	ownerStepID := v.ownerStepForPlate(p.ID)
	selected := v.plateSelections[p.ID]
	idxMap := plateGroupPaletteMap(v.Doc, p)
	lblMap := PlateGroupLabelMap(v.Doc)

	plateIcon := lucide.Grid2x2()
	totalWells := p.Format
	if geometry.Rows*geometry.Columns > 0 && p.Topology != "" && p.Topology != "grid_2d" {
		totalWells = geometry.Rows * geometry.Columns
	}
	assignedCnt := plateAssignedCount(p)
	meta := fmt.Sprintf("%d 孔板 · 已排 %d 孔", p.Format, assignedCnt)
	switch p.Topology {
	case "rack_1d":
		plateIcon = lucide.Rows3()
		meta = fmt.Sprintf("%d 联管 / 泳道 · 已排 %d 位", geometry.Rows*geometry.Columns, assignedCnt)
	case "dish":
		plateIcon = lucide.CircleDot()
		meta = fmt.Sprintf("%d 区培养皿 · 已排 %d 区", geometry.Rows*geometry.Columns, assignedCnt)
	}
	if v.UnifiedLive {
		cnt := max(len(wells), assignedCnt)
		if v.MobileCompact {
			meta = fmt.Sprintf("已排 %d / %d 孔", cnt, totalWells)
		} else {
			meta = fmt.Sprintf("%d/%d", cnt, totalWells)
		}
	}
	if p.Timepoint != "" {
		meta += " · " + p.Timepoint
	}

	newLayerOpen := v.ensureWidgetBool("pl_new_layer_open:" + p.ID)
	newLayerOpenSig := boolSignalFromPtr(v, "pl_new_layer_open:"+p.ID, newLayerOpen)
	renderNewLayerPopover := func(anchor ui.Element) {
		components.Popover(anchor, newLayerOpenSig, func(panel ui.Element) {
			panel.Style(style.Width(float32(tok.Spacing48)*5), style.Padding(float32(tok.Spacing12)), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("新建维度图层").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
				lBuf := v.ensureWidgetDraft("pl_new_layer_name:"+p.ID, "")
				lSig := stringSignalFromPtr(v, "pl_new_layer_name:"+p.ID, lBuf)
				tb := components.TextBox(lSig, components.TextBoxOptions{Placeholder: "图层名（如 药物浓度、时间点）"})
				commitLayer := func() {
					ln := strings.TrimSpace(lSig.Peek())
					if ln != "" {
						nextLayers := copyNestedFactorMap(p.Layers)
						if nextLayers[ln] == nil {
							nextLayers[ln] = map[string]string{}
						}
						v.emitAnyModuleEdit(p.ID, map[string]any{"layers": nextLayers})
						v.plateColorBy[p.ID] = "factor"
						v.plateFactorKey[p.ID] = ln
						lSig.Set("")
						*lBuf = ""
						*newLayerOpen = false
						newLayerOpenSig.Set(false)
						v.invalidate()
					}
				}
				tb.OnSubmit(commitLayer)
				components.Button("创建图层", components.ButtonPrimary).OnClick(commitLayer)
			})
		})
	}

	modDensity := ""
	if mod := findModuleByID(v.Doc, p.ID); mod != nil {
		modDensity = ReadModuleDensityDirective(mod.Body)
	}
	if modDensity == "micro" {
		renderUnifiedModuleShell(v, plateIcon, p.ID, title, meta, editable, nil, func() {
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Textf("%d 孔规格 · 已排 %d 孔 · 已锁定 %d 孔", totalWells, len(wells), len(pinnedSet)).
					Style(style.FontSize(float32(tok.TextData)), style.FontFeatures("tnum"), style.TextColor(tok.Text))
				ui.Spacer()
				for gid, ws := range p.Groups {
					if len(ws) == 0 {
						continue
					}
					lbl := lblMap[gid]
					if lbl == "" {
						lbl = gid
					}
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Box().Style(style.Width(float32(tok.Spacing8)), style.Height(float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Background(plateui.GroupColorIndexed(gid, idxMap, dark)))
						ui.Textf("%s %d", lbl, len(ws)).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
					})
				}
			})
		})
		return
	}

	if modDensity == "small" {
		renderUnifiedModuleShell(v, plateIcon, p.ID, title, meta, editable, nil, func() {
			wellGrp := map[string]string{}
			groupOrder := make([]string, 0, len(p.Groups))
			for gid, ws := range p.Groups {
				if len(ws) > 0 {
					groupOrder = append(groupOrder, gid)
				}
				for _, w := range ws {
					wellGrp[strings.ToUpper(strings.TrimSpace(w))] = gid
				}
			}
			sort.Strings(groupOrder)
			grpColors := map[string]style.Color{}
			for _, gid := range groupOrder {
				grpColors[gid] = plateui.GroupColorIndexed(gid, idxMap, dark)
			}
			vizui.RenderCompactPlateCanvas(tok.Tokens, vizui.CompactPlateSpec{
				Rows:        geometry.Rows,
				Cols:        geometry.Columns,
				WellGroup:   wellGrp,
				WellRole:    p.Roles,
				Pinned:      pinnedSet,
				Excluded:    excludedSet,
				GroupColors: grpColors,
				GroupOrder:  groupOrder,
				GroupLabels: lblMap,
			})
		})
		return
	}

	renderPlateBody := func() {
		if v.UnifiedLive && (len(layerNames) > 0 || *newLayerOpen) {
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("图层").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				layerOpts := []asterdocSegOpt{{ID: "__group__", Label: "分组"}}
				for _, lName := range layerNames {
					layerOpts = append(layerOpts, asterdocSegOpt{ID: "factor:" + lName, Label: lName})
				}
				curLayerID := "__group__"
				if colorBy == "factor" && factorKey != "" {
					curLayerID = "factor:" + factorKey
				}
				renderAsterdocSegmentedTrack(tok, "pl-layer-seg:"+p.ID, layerOpts, curLayerID, func(id string) {
					if id == "__group__" {
						v.plateColorBy[p.ID] = "group"
					} else if strings.HasPrefix(id, "factor:") {
						v.plateColorBy[p.ID] = "factor"
						v.plateFactorKey[p.ID] = strings.TrimPrefix(id, "factor:")
					}
					v.invalidate()
				})
				if editable {
					addLayerBtn := compactIconButton(lucide.Plus(), "新建孔板图层", components.ButtonGhost).OnClick(func() {
						next := !newLayerOpenSig.Peek()
						*newLayerOpen = next
						newLayerOpenSig.Set(next)
						v.invalidate()
					})
					renderNewLayerPopover(addLayerBtn)
				}
			})
		}

		buildPlateMenu := func(m *asterMenu) {
			if editable {
				m.Item("清空选区标注").Disabled(len(selected) == 0).OnClick(func() {
					_ = v.assign(selected, "")
					v.plateSelections[p.ID] = nil
				})
				m.Item("复制选区标注").Disabled(len(selected) == 0).OnClick(func() {
					v.copyPlateWellAnnotations(p, selected)
				})
				m.Item("粘贴标注到选区").Disabled(len(selected) == 0 || len(sharedWellClipboard) == 0).OnClick(func() {
					v.pastePlateWellAnnotations(p, ownerStepID, selected)
				})
				m.Separator()
				m.Item("反选孔位").OnClick(func() {
					v.plateSelections[p.ID] = invertPlateSelection(geometry, selected)
				})
				m.Item("选中最外圈边缘孔").OnClick(func() {
					v.plateSelections[p.ID] = edgePlateWells(geometry)
				})
				m.Item("标记 / 取消异常孔").Disabled(len(selected) == 0).OnClick(func() {
					v.togglePlateExcludedWells(p, selected)
				})
				m.Item("锁定 / 解锁孔位").Disabled(len(selected) == 0).OnClick(func() {
					v.togglePlatePinnedWells(p, selected)
				})
				m.Separator()
				// Deterministic sequential plate layout actions (row-major / col-major / optional edge-blank)
				hasEdgeBlank := false
				for _, rv := range p.Roles {
					if strings.EqualFold(rv, "blank") {
						hasEdgeBlank = true
						break
					}
				}
				if v.pendingPlateDiff == nil {
					v.pendingPlateDiff = map[string]*pendingPlateLayoutTx{}
				}
				stageOrApplyPlatePatch := func(patch map[string]any, diff *coreasterdoc.LayoutDiffPreview, hadExisting bool) {
					if len(patch) == 0 {
						return
					}
					needsConfirm := hadExisting || len(p.PinnedWells) > 0
					if diff != nil && (diff.HasConflict || len(diff.Removed) > 0 || len(diff.Moved) > 0 || len(diff.OverPinnedByGroup) > 0 || len(diff.UnplacedByGroup) > 0) {
						needsConfirm = true
					}
					if needsConfirm && diff != nil {
						baseHash := ""
						if v.Doc != nil {
							baseHash = SourceSHA256Hex(v.Doc.Source)
						}
						v.pendingPlateDiff[p.ID] = &pendingPlateLayoutTx{BaseSourceHash: baseHash, Patch: patch, Diff: *diff}
						v.plateSelections[p.ID] = nil
						v.invalidate()
						return
					}
					delete(v.pendingPlateDiff, p.ID)
					v.plateSelections[p.ID] = nil
					v.emitAnyModuleEdit(p.ID, patch)
				}
				applyRelayout := func(dir PlateLayoutDirection, edgeBlank bool) {
					patch, diff, relErr := RelayoutExistingPlateWithDiff(v.Doc, p, dir, edgeBlank)
					if relErr != nil {
						v.PlateSampleError = relErr.Error()
						return
					}
					v.PlateSampleError = ""
					stageOrApplyPlatePatch(patch, diff, len(p.WellGroups()) > 0)
				}
				m.Item("自动顺排：按行横排").Disabled(len(p.Groups) == 0).OnClick(func() {
					applyRelayout(LayoutRowMajor, hasEdgeBlank)
				})
				m.Item("自动顺排：按列竖排 (8 道排枪)").Disabled(len(p.Groups) == 0).OnClick(func() {
					applyRelayout(LayoutColMajor, hasEdgeBlank)
				})
				edgeItemLbl := "自动排版：外周留空防蒸发 (PBS)"
				if hasEdgeBlank {
					edgeItemLbl = "自动排版：取消外周留空 (紧凑满排)"
				}
				m.Item(edgeItemLbl).Disabled(len(p.Groups) == 0).OnClick(func() {
					applyRelayout(LayoutRowMajor, !hasEdgeBlank)
				})
				m.Separator()
			} else if v.LabMode && !v.ReadOnly {
				m.Item("标记 / 取消异常孔").Disabled(len(selected) == 0).OnClick(func() {
					v.togglePlateExcludedWells(p, selected)
				})
				m.Item("锁定 / 解锁孔位").Disabled(len(selected) == 0).OnClick(func() {
					v.togglePlatePinnedWells(p, selected)
				})
				if v.OnAttachPhotoToWell != nil {
					m.Item("为所选孔关联照片…").Disabled(len(selected) == 0).OnClick(func() {
						v.OnAttachPhotoToWell(p.ID, append([]string(nil), selected...))
					})
				}
				m.Separator()
			}
			v.buildComponentShareMenu(m, "plate", 1, map[string]any{"id": p.ID, "title": p.Title})
		}

		if editable && len(selected) > 0 {
			v.renderPlateFloatingBar(p, ownerStepID, selected, func(next []string) {
				v.plateSelections[p.ID] = next
			}, false, 1, nil)
		} else if v.LabMode && !v.ReadOnly && len(selected) > 0 {
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					geo.StatusGlyph(tok.Tokens, geo.StatusLocked, geo.WithStatusSize(12), geo.WithStatusLabel("设计布局已锁"))
					ui.Textf("已选 %d 孔", len(selected)).
						Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum")).
						ContentTransition(theme.NumericRoll(false))
				})
				components.Button("标记 / 取消异常孔", components.ButtonSecondary).OnClick(func() {
					v.togglePlateExcludedWells(p, selected)
				})
				ui.Spacer()
				components.Button("清除选择", components.ButtonGhost).OnClick(func() {
					v.plateSelections[p.ID] = nil
					v.invalidate()
				})
			})
		}

		plateGridBox := ui.Column().Key("plate-grid:" + p.ID).Label("孔板网格").Style(style.Width(style.Fill))
		if !v.ReadOnly && (editable || v.LabMode) {
			plateGridBox.Focusable()
			plateGridBox.OnKey(func(ev ui.KeyEvent) bool {
				if ev.Mods&(ui.Cmd|ui.Ctrl|ui.Alt) != 0 {
					return false
				}
				var keyName string
				switch ev.Key {
				case ui.KeyUp:
					keyName = "up"
				case ui.KeyDown:
					keyName = "down"
				case ui.KeyLeft:
					keyName = "left"
				case ui.KeyRight:
					keyName = "right"
				case ui.KeySpace:
					keyName = "space"
				case ui.Key1:
					keyName = "1"
				case ui.Key2:
					keyName = "2"
				case ui.Key3:
					keyName = "3"
				case ui.Key4:
					keyName = "4"
				case ui.Key5:
					keyName = "5"
				case ui.Key6:
					keyName = "6"
				case ui.Key7:
					keyName = "7"
				case ui.Key8:
					keyName = "8"
				case ui.Key9:
					keyName = "9"
				default:
					return false
				}
				if v.plateKeyStates == nil {
					v.plateKeyStates = map[string]*PlateKeyState{}
				}
				ks := v.plateKeyStates[p.ID]
				if ks == nil {
					ks = &PlateKeyState{}
					v.plateKeyStates[p.ID] = ks
				}
				ks.SelectedWells = append([]string(nil), v.plateSelections[p.ID]...)
				shift := ev.Mods&ui.Shift != 0
				if !editable && (keyName >= "1" && keyName <= "9") {
					return false
				}
				groupOrder := plateGroupOrderForKeyboard(v.Doc, p)
				mutated := ApplyPlateKeyAction(p, ks, keyName, shift, groupOrder)
				v.plateSelections[p.ID] = append([]string(nil), ks.SelectedWells...)
				if mutated {
					if keyName == "space" {
						v.emitAnyModuleEdit(p.ID, map[string]any{"excluded_wells": append([]string(nil), p.ExcludedWells...)})
					} else {
						v.emitAnyModuleEdit(p.ID, map[string]any{"groups": copyWellGroupsMap(p.Groups)})
					}
				}
				v.invalidate()
				return true
			})
		}
		effectiveZoom := v.PlateZoom
		if v.inPairedRow && effectiveZoom <= 0 && geometry.Columns >= 8 {
			effectiveZoom = 0.80
		}
		plateGridBox.Children(func() {
			var extraLegend []plateui.LegendItem
			var onLegendClick func(label string)
			if colorBy == "group" {
				seenGrp := map[string]bool{}
				labelToGroupID := map[string]string{}
				addGrp := func(gid string) {
					if gid == "" || seenGrp[gid] {
						return
					}
					seenGrp[gid] = true
					lbl := firstNonEmpty(lblMap[gid], gid)
					if _, exists := labelToGroupID[lbl]; !exists {
						labelToGroupID[lbl] = gid
					}
					extraLegend = append(extraLegend, plateui.LegendItem{
						Label: lbl,
						Color: plateui.GroupColorIndexed(gid, idxMap, dark),
						Count: len(p.Groups[gid]),
					})
				}
				if v.Doc != nil {
					for _, g := range v.Doc.GroupList() {
						addGrp(g.ID)
					}
				}
				for _, gid := range p.GroupNames() {
					addGrp(gid)
				}
				if editable {
					onLegendClick = func(label string) {
						if len(selected) == 0 {
							return
						}
						gid := labelToGroupID[label]
						if gid == "" {
							gid = label
						}
						_ = v.applyUnifiedPlateInput(p, ownerStepID, selected, gid)
						v.plateSelections[p.ID] = nil
						v.invalidate()
					}
				}
			}
			if editable && v.isPlateGradientBrushOpen(p.ID) {
				v.renderPlateMatrixBrush(tok, p, geometry, pinnedSet, excludedSet, idxMap, lblMap, dark)
				return
			}
			plateui.View(plateui.Props{
				Wells: wells, Rows: geometry.Rows, Cols: geometry.Columns,
				Topology: p.Topology, Roles: p.Roles, Interactive: editable || (v.LabMode && !v.ReadOnly),
				SelectedIDs: selected,
				OnSelect: func(ids []string) {
					v.plateSelections[p.ID] = ids
					v.invalidate()
				},
				ColorBy: colorBy, FactorKey: factorKey, GroupIndex: idxMap, GroupLabels: lblMap, ExcludedIDs: excludedSet, PinnedIDs: pinnedSet, Zoom: effectiveZoom, CompactEmbedded: v.MobileCompact, State: st,
				ExtraLegend:   extraLegend,
				OnLegendClick: onLegendClick,
				ContextMenu:   buildPlateMenu,
			})
		})
		asterContextMenu(plateGridBox, buildPlateMenu)

		v.renderPinnedProvenanceStrip(tok, p, pinnedProvEntries, editable)

		if editable {
			if tx := v.pendingPlateDiff[p.ID]; tx != nil {
				vizui.RenderPlateDiffBanner(tok.Tokens, &tx.Diff, func() {
					patch := tx.Patch
					baseHash := tx.BaseSourceHash
					delete(v.pendingPlateDiff, p.ID)
					v.plateSelections[p.ID] = nil
					if v.Doc != nil && baseHash != "" && SourceSHA256Hex(v.Doc.Source) != baseHash {
						v.PlateSampleError = "文档已变更，原排布预览已过期，请重新预览后确认"
						v.invalidate()
						return
					}
					v.PlateSampleError = ""
					v.emitAnyModuleEdit(p.ID, patch)
				}, func() {
					delete(v.pendingPlateDiff, p.ID)
					v.invalidate()
				})
			}
			hasUnplacedGroups := false
			if v.Doc != nil {
				assignedByGroup := map[string]int{}
				for _, gID := range p.WellGroups() {
					if gid := strings.TrimSpace(gID); gid != "" {
						assignedByGroup[gid]++
					}
				}
				for _, gr := range v.Doc.GroupList() {
					gid := strings.TrimSpace(gr.ID)
					if gid == "" {
						continue
					}
					cnt := assignedByGroup[gid]
					if cnt == 0 {
						hasUnplacedGroups = true
						break
					}
					if gr.IndependentN > 0 && gr.TechnicalRepeats > 0 && cnt < gr.IndependentN*gr.TechnicalRepeats {
						hasUnplacedGroups = true
						break
					}
				}
			}
			if len(selected) == 0 && (len(p.WellGroups()) == 0 || hasUnplacedGroups) && v.Doc != nil && len(v.Doc.GroupList()) > 0 && v.pendingPlateDiff[p.ID] == nil {
				promptTxt := "框选孔位后分配分组，或直接复用当前实验分组："
				btnLbl := "复用实验分组排布"
				if len(p.PinnedWells) > 0 {
					promptTxt = fmt.Sprintf("已锁定 %d 个孔位；自动排布仅填充剩余空闲孔位：", len(p.PinnedWells))
				}
				triggerReuse := func() {
					hadExisting := len(p.WellGroups()) > 0
					patch, diff := distributeDocGroupsIntoPlate(v.Doc, p, geometry)
					if len(patch) == 0 {
						return
					}
					needsConfirm := hadExisting || len(p.PinnedWells) > 0
					if diff != nil && (diff.HasConflict || len(diff.Removed) > 0 || len(diff.Moved) > 0 || len(diff.OverPinnedByGroup) > 0 || len(diff.UnplacedByGroup) > 0) {
						needsConfirm = true
					}
					if needsConfirm && diff != nil {
						if v.pendingPlateDiff == nil {
							v.pendingPlateDiff = map[string]*pendingPlateLayoutTx{}
						}
						baseHash := ""
						if v.Doc != nil {
							baseHash = SourceSHA256Hex(v.Doc.Source)
						}
						v.pendingPlateDiff[p.ID] = &pendingPlateLayoutTx{BaseSourceHash: baseHash, Patch: patch, Diff: *diff}
						v.plateSelections[p.ID] = nil
						v.invalidate()
						return
					}
					v.plateSelections[p.ID] = nil
					v.emitAnyModuleEdit(p.ID, patch)
				}
				if v.MobileCompact {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
						reuseBtn := components.Button(btnLbl, components.ButtonSecondary).
							Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing32)+float32(tok.Spacing8))).
							OnClick(triggerReuse)
						theme.ApplyTactilePress(reuseBtn)
					})
				} else {
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Text(promptTxt).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						reuseBtn := components.Button(btnLbl, components.ButtonGhost).OnClick(triggerReuse)
						theme.ApplyTactilePress(reuseBtn)
					})
				}
			}
		}
		// Bidirectional relation strip: show images linked to selected well(s) in both Edit & Lab modes
		if len(selected) > 0 {
			v.renderPlateWellRelationsStrip(tok, p, selected, !v.ReadOnly)
		}
		_ = dark
	}
	renderUnifiedModuleShell(v, plateIcon, p.ID, title, meta, editable, func() {
		if editable {
			brushLbl := "梯度拖拽"
			brushVariant := components.ButtonGhost
			if v.isPlateGradientBrushOpen(p.ID) {
				brushVariant = components.ButtonSecondary
			}
			components.Button(brushLbl, brushVariant).
				Key("pl-matrix-brush-btn:" + p.ID).
				Label("梯度拖拽").
				OnClick(func() {
					v.togglePlateGradientBrush(p.ID)
				})
		}
		if editable && !v.MobileCompact {
			normTopo := normalizePlateTopology(p.Topology)
			topoSig := ui.NewSignal(normTopo)
			ui.Watch(topoSig.Get, func(cur, _ string) {
				nextTopo := normalizePlateTopology(cur)
				if nextTopo != normTopo {
					v.plateSelections[p.ID] = nil
					v.emitAnyModuleEdit(p.ID, buildPlateTopologyPatch(p, nextTopo))
				}
			})
			tSel := ui.SelectBase(topoSig)
			tSel.Trigger.Key("plate-topo:" + p.ID)
			StyleSelectQuiet(tok, tSel)
			tSel.Trigger.Children(func() {
				ui.Text(func() string { return plateTopologyLabel(topoSig.Get()) }).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				renderSelectChevron(tok, tSel)
			})
			tSel.Popup(func(panel ui.Element) {
				StyleSelectPopupPanel(tok, panel)
				curTopo := topoSig.Peek()
				for _, opt := range []struct {
					val, lbl string
				}{
					{"plate", "孔板"},
					{"dish", "培养皿"},
					{"rack_1d", "1D 泳道"},
				} {
					opt := opt
					item := tSel.Item(opt.val)
					StyleSelectOptionItem(tok, item, curTopo == opt.val)
					item.Children(func() {
						ui.Text(opt.lbl).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
					})
				}
			})

			fmtStr := strconv.Itoa(p.Format)
			if p.Format <= 0 && geometry.Rows*geometry.Columns > 0 {
				fmtStr = strconv.Itoa(geometry.Rows * geometry.Columns)
			}
			fmtSig := ui.NewSignal(fmtStr)
			ui.Watch(fmtSig.Get, func(cur, _ string) {
				if nextFmt, err := strconv.Atoi(cur); err == nil && nextFmt > 0 && nextFmt != p.Format {
					patch, impact, err := ApplyPlateFormatSwitchChecked(v.Doc, p, nextFmt, false)
					if err != nil && impact != nil && impact.RequiresConfirmation() {
						nextRows, nextCols := resolvePlateFormatDims(normTopo, nextFmt)
						prompt := plateui.EvaluateShrinkPrompt(wells, p.Roles, geometry.Rows, geometry.Columns, nextFmt, nextRows, nextCols, func(confirmedFmt int) {
							if p2, _, err2 := ApplyPlateFormatSwitchChecked(v.Doc, p, confirmedFmt, true); err2 == nil && len(p2) > 0 {
								v.plateSelections[p.ID] = nil
								v.emitAnyModuleEdit(p.ID, p2)
								v.invalidate()
							}
						}, func() {
							fmtSig.Set(fmtStr)
							v.invalidate()
						})
						if prompt == nil {
							prompt = &plateui.ShrinkConfirmState{
								TargetFormat:  nextFmt,
								TargetRows:    nextRows,
								TargetCols:    nextCols,
								Summary:       fmt.Sprintf("切换为 %d 规格将裁掉 %d 个已配置/关联孔位", nextFmt, len(impact.AffectedWells)),
								AffectedCount: len(impact.AffectedWells),
								OnConfirm: func(confirmedFmt int) {
									if p2, _, err2 := ApplyPlateFormatSwitchChecked(v.Doc, p, confirmedFmt, true); err2 == nil && len(p2) > 0 {
										v.plateSelections[p.ID] = nil
										v.emitAnyModuleEdit(p.ID, p2)
										v.invalidate()
									}
								},
								OnCancel: func() {
									fmtSig.Set(fmtStr)
									v.invalidate()
								},
							}
						}
						st.RequestShrinkConfirm(prompt)
						v.invalidate()
						return
					}
					v.plateSelections[p.ID] = nil
					if len(patch) == 0 {
						patch = buildPlateFormatPatch(p, normTopo, nextFmt)
					}
					v.emitAnyModuleEdit(p.ID, patch)
				}
			})
			fSel := ui.SelectBase(fmtSig)
			fSel.Trigger.Key("plate-fmt:" + p.ID)
			StyleSelectQuiet(tok, fSel)
			fSel.Trigger.Children(func() {
				unitLbl := "孔"
				switch normTopo {
				case "dish":
					unitLbl = "皿/区"
				case "rack_1d":
					unitLbl = "泳道"
				}
				ui.Text(func() string { return fmtSig.Get() + " " + unitLbl }).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
				renderSelectChevron(tok, fSel)
			})
			fSel.Popup(func(panel ui.Element) {
				StyleSelectPopupPanel(tok, panel)
				curFmt := fmtSig.Peek()
				opts := []int{4, 6, 12, 24, 48, 96, 384}
				suffix := " 孔板"
				if normTopo == "dish" {
					opts = []int{4, 6, 12}
					suffix = " 区培养皿"
				} else if normTopo == "rack_1d" {
					opts = []int{4, 6, 8, 12}
					suffix = " 位泳道"
				}
				for _, opt := range opts {
					opt := opt
					optStr := strconv.Itoa(opt)
					item := fSel.Item(optStr)
					StyleSelectOptionItem(tok, item, curFmt == optStr)
					item.Children(func() {
						ui.Text(optStr+suffix).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.FontFeatures("tnum"))
					})
				}
			})
		}
		if editable && !v.MobileCompact && v.UnifiedLive && !*newLayerOpen {
			hdrLayerBtn := compactIconButton(lucide.Layers(), "新建孔板图层", components.ButtonGhost).OnClick(func() {
				*newLayerOpen = true
				newLayerOpenSig.Set(true)
				v.invalidate()
			})
			components.Tooltip(hdrLayerBtn, "新建维度图层")
			if len(layerNames) == 0 {
				renderNewLayerPopover(hdrLayerBtn)
			}
		}
		if v.ReadOnly {
			inlineBadge("只读视图")
		}
		compactIconButton(lucide.Maximize2(), "放大孔板", components.ButtonGhost).OnClick(func() {
			v.ExpandedPlate = p.ID
			v.ExpandedWells = append([]string(nil), selected...)
			v.PlateZoom = 1
			openPtr := v.ensureWidgetBoolInit("mob-plate-exp:"+p.ID, true)
			*openPtr = true
			v.invalidate()
			if v.OnAsyncInvalidate != nil {
				v.OnAsyncInvalidate()
			}
		})
	}, renderPlateBody)
}

func (v *View) ownerStepForPlate(plateID string) string {
	if v.Doc == nil || plateID == "" {
		return v.StepID
	}
	for i := range v.Doc.Modules {
		if v.Doc.Modules[i].Kind == "step" {
			if blocks, ok := v.Doc.Modules[i].Data["blocks"].([]any); ok {
				for _, raw := range blocks {
					bm, _ := raw.(map[string]any)
					if bm != nil && textValue(bm, "kind") == "plate" && textValue(bm, "id") == plateID {
						return v.Doc.Modules[i].ID
					}
				}
			}
		}
	}
	return ""
}

func normalizePlateTopology(topo string) string {
	switch strings.TrimSpace(topo) {
	case "dish":
		return "dish"
	case "rack_1d":
		return "rack_1d"
	default:
		return "plate"
	}
}

func plateTopologyLabel(topo string) string {
	switch normalizePlateTopology(topo) {
	case "dish":
		return "培养皿"
	case "rack_1d":
		return "1D 泳道"
	default:
		return "孔板"
	}
}

func dishDimsForFormat(format int) (int, int) {
	switch format {
	case 4:
		return 2, 2
	case 6:
		return 2, 3
	default:
		return 3, 4
	}
}

func isDefaultPlateTitle(title string) bool {
	tr := strings.TrimSpace(title)
	return tr == "" || strings.HasSuffix(tr, "孔板") || strings.HasSuffix(tr, "孔板布局") ||
		strings.Contains(tr, "培养皿") || strings.Contains(tr, "泳道")
}

func buildPlateTopologyPatch(p *Plate, nextTopo string) map[string]any {
	nextFmt, nextRows, nextCols := 96, 8, 12
	defaultTitle := "96 孔板布局"
	switch nextTopo {
	case "dish":
		nextFmt, nextRows, nextCols = 12, 3, 4
		defaultTitle = "培养皿分区（12 皿）"
	case "rack_1d":
		nextFmt, nextRows, nextCols = 6, 1, 6
		defaultTitle = "6 位 1D 泳道"
	}
	patch := prunePlateMapsForGeometry(p, nextTopo, nextRows, nextCols)
	patch["topology"] = nextTopo
	patch["format"] = nextFmt
	patch["rows"] = nextRows
	patch["columns"] = nextCols
	if isDefaultPlateTitle(p.Title) {
		patch["title"] = defaultTitle
	}
	return patch
}

func buildPlateFormatPatch(p *Plate, topo string, nextFmt int) map[string]any {
	return BuildPlateFormatSwitchPatch(p, topo, nextFmt)
}

func prunePlateMapsForGeometry(p *Plate, topo string, rows, cols int) map[string]any {
	valid := func(w string) bool {
		return ValidPlateWell(w, topo, rows, cols)
	}
	groups := map[string][]string{}
	assigned := map[string]bool{}
	for gid, list := range p.Groups {
		var kept []string
		for _, raw := range list {
			w := strings.ToUpper(strings.TrimSpace(raw))
			if valid(w) && !assigned[w] {
				kept = append(kept, w)
				assigned[w] = true
			}
		}
		if len(kept) > 0 {
			groups[gid] = kept
		}
	}
	samples := map[string]string{}
	for raw, sid := range p.Samples {
		w := strings.ToUpper(strings.TrimSpace(raw))
		if assigned[w] && strings.TrimSpace(sid) != "" {
			samples[w] = sid
		}
	}
	replicates := map[string]int{}
	for raw, rep := range p.Replicates {
		w := strings.ToUpper(strings.TrimSpace(raw))
		if assigned[w] && samples[w] != "" && rep >= 1 {
			replicates[w] = rep
		}
	}
	roles := map[string]string{}
	for raw, rv := range p.Roles {
		w := strings.ToUpper(strings.TrimSpace(raw))
		if valid(w) && strings.TrimSpace(rv) != "" {
			roles[w] = rv
		}
	}
	factors := map[string]map[string]string{}
	for dim, fm := range p.Factors {
		sub := map[string]string{}
		for raw, val := range fm {
			w := strings.ToUpper(strings.TrimSpace(raw))
			if assigned[w] && strings.TrimSpace(val) != "" {
				sub[w] = val
			}
		}
		if len(sub) > 0 {
			factors[dim] = sub
		}
	}
	return map[string]any{
		"groups":     groups,
		"samples":    samples,
		"replicates": replicates,
		"roles":      roles,
		"factors":    factors,
	}
}

// insertMarkdownSnippetAt inserts snippet cleanly at insertAt byte offset inside src.
func insertMarkdownSnippetAt(src string, insertAt int, snippet string) string {
	if insertAt < 0 {
		insertAt = 0
	}
	if insertAt > len(src) {
		insertAt = len(src)
	}
	before := src[:insertAt]
	after := src[insertAt:]
	lead := "\n\n"
	if before == "" || strings.HasSuffix(before, "\n\n") {
		lead = ""
	} else if strings.HasSuffix(before, "\n") {
		lead = "\n"
	}
	trail := "\n"
	if strings.HasPrefix(after, "\n") {
		trail = ""
	}
	return before + lead + snippet + trail + after
}

// distributeDocGroupsIntoPlate allocates declared experimental groups across a container
// (supporting plate, dish, and rack_1d topologies) while strictly preserving pinned wells'
// sample identities, replicates, and roles and returning a real LayoutDiffPreview.
func distributeDocGroupsIntoPlate(doc *Document, p *Plate, geom Geometry) (map[string]any, *coreasterdoc.LayoutDiffPreview) {
	if doc == nil || p == nil {
		return nil, nil
	}
	docGroups := doc.GroupList()
	if len(docGroups) == 0 {
		return nil, nil
	}
	topo := normalizePlateTopology(p.Topology)
	rows, cols := geom.Rows, geom.Columns
	if rows <= 0 {
		rows = 8
	}
	if cols <= 0 {
		cols = 12
	}
	groups := map[string][]string{}
	samples := map[string]string{}
	replicates := map[string]int{}

	switch topo {
	case "rack_1d":
		maxSlots := rows * cols
		for i, g := range docGroups {
			if i >= maxSlots {
				break
			}
			slot := strconv.Itoa(i + 1)
			groups[g.ID] = []string{slot}
			samples[slot] = g.ID + "-1"
		}
		return map[string]any{
			"groups":     groups,
			"samples":    samples,
			"replicates": replicates,
		}, nil
	case "dish":
		allSlots := make([]string, 0, rows*cols)
		for r := 0; r < rows; r++ {
			for c := 0; c < cols; c++ {
				allSlots = append(allSlots, fmt.Sprintf("%c%d", 'A'+r, c+1))
			}
		}
		perGroup := len(allSlots) / len(docGroups)
		if perGroup < 1 {
			perGroup = 1
		}
		cursor := 0
		for _, g := range docGroups {
			cnt := perGroup
			if g.IndependentN > 0 && g.IndependentN <= perGroup {
				cnt = g.IndependentN
			}
			for k := 0; k < cnt && cursor < len(allSlots); k++ {
				w := allSlots[cursor]
				cursor++
				groups[g.ID] = append(groups[g.ID], w)
				samples[w] = fmt.Sprintf("%s-dish-%d", g.ID, k+1)
			}
		}
		return map[string]any{
			"groups":     groups,
			"samples":    samples,
			"replicates": replicates,
		}, nil
	default:
		coreGroups := make([]coreasterdoc.PlateLayoutGroupSpec, 0, len(docGroups))
		for _, g := range docGroups {
			indN := g.IndependentN
			if indN <= 0 {
				indN = 1
			}
			tech := g.TechnicalRepeats
			if tech <= 0 {
				tech = 3
			}
			role := strings.TrimSpace(g.Role)
			if role == "" {
				role = "treatment"
			}
			coreGroups = append(coreGroups, coreasterdoc.PlateLayoutGroupSpec{
				ID:         g.ID,
				Name:       g.Name,
				Role:       role,
				Replicates: indN * tech,
			})
		}
		var pins []coreasterdoc.PlateWellState
		for _, ws := range PlateToCoreWellStates(p) {
			if ws.Pinned {
				pins = append(pins, ws)
			}
		}
		edgeBlank := rows >= 4 && cols >= 6
		res, diff := coreasterdoc.ComputeProtectedPlateLayout(coreasterdoc.ProtectedPlateSpec{
			Format:        rows * cols,
			Groups:        coreGroups,
			Direction:     coreasterdoc.LayoutRowMajor,
			EdgeBlank:     edgeBlank,
			PinnedWells:   pins,
			PreviousWells: PlateToCoreWellStates(p),
		})
		groups = res.Groups
		samples, replicates = preservePinnedAndAssignSampleIDs(p, docGroups, groups)
		patch := map[string]any{
			"groups":     groups,
			"roles":      coreRolesToLocalPlateRoles(res.Roles, p.Roles),
			"samples":    samples,
			"replicates": replicates,
		}
		if len(p.PinnedWells) > 0 {
			patch["pinned_wells"] = p.PinnedWells
		}
		return patch, &diff
	}
}

const (
	plateGridLabelWidth   = float32(24)
	plateGridHeaderHeight = float32(18)
	plateGridGap          = float32(4)
	plateGridWellSize     = float32(18)
)

// ponytail: the canvas is sized for the largest supported 384-well plate; grow it if larger formats are added.
func plateGridLayout(geometry Geometry, zoom float32) (viewportW, viewportH, cell float32) {
	maxGeometry, _ := geometryFor(384)
	viewportW = plateGridLabelWidth + plateGridGap +
		float32(maxGeometry.Columns)*plateGridWellSize*zoom +
		float32(maxGeometry.Columns-1)*plateGridGap
	viewportH = plateGridHeaderHeight + plateGridGap +
		float32(maxGeometry.Rows)*plateGridWellSize*zoom +
		float32(maxGeometry.Rows-1)*plateGridGap

	cellW := (viewportW - plateGridLabelWidth - plateGridGap -
		float32(geometry.Columns-1)*plateGridGap) / float32(geometry.Columns)
	cellH := (viewportH - plateGridHeaderHeight - plateGridGap -
		float32(geometry.Rows-1)*plateGridGap) / float32(geometry.Rows)
	cell = cellW
	if cellH < cell {
		cell = cellH
	}
	return viewportW, viewportH, cell
}

func (v *View) findPlate(plateID string) (plate *Plate, ownerStepID string) {
	if v.Doc == nil || plateID == "" {
		return nil, ""
	}
	for i := range v.Doc.Modules {
		if v.Doc.Modules[i].ID == plateID && v.Doc.Modules[i].Plate != nil {
			return v.Doc.Modules[i].Plate, ""
		}
		if v.Doc.Modules[i].Kind == "step" {
			if blocks, ok := v.Doc.Modules[i].Data["blocks"].([]any); ok {
				for _, raw := range blocks {
					bm, _ := raw.(map[string]any)
					if bm != nil && textValue(bm, "kind") == "plate" && textValue(bm, "id") == plateID {
						if p, err := plateFromData(bm); err == nil {
							return &p, v.Doc.Modules[i].ID
						}
					}
				}
			}
		}
	}
	return nil, ""
}

func (v *View) applyPlateProps(plateID, ownerStepID string, props map[string]any) error {
	if ownerStepID != "" {
		if v.OnUpdateStepBlock != nil {
			v.OnUpdateStepBlock(ownerStepID, plateID, props)
			return nil
		}
		if v.Doc != nil && v.Can(PermDocumentEdit) {
			if err := v.updateStepBlockInDoc(ownerStepID, plateID, props); err != nil {
				return err
			}
			if v.OnChange != nil {
				v.OnChange(v.Doc.Source)
			}
		}
		return nil
	}
	if v.OnUpdateModule != nil {
		v.OnUpdateModule(plateID, props)
		v.afterInlineModuleMutation(plateID, false)
		return nil
	}
	if v.Doc != nil && v.Can(PermDocumentEdit) {
		if _, err := v.Doc.UpdateModule(plateID, props); err != nil {
			return err
		}
		if v.OnChange != nil {
			v.OnChange(v.Doc.Source)
		}
		v.afterInlineModuleMutation(plateID, false)
	}
	return nil
}

// ClearTextDrafts resets cached inline input buffers so Undo/Redo or external
// document reloads immediately reflect the updated source values in editable fields.
func (v *View) ClearTextDrafts() {
	if v == nil {
		return
	}
	v.liveEditors = nil
	v.inlineModStates = nil
	v.labBlankNotes = nil
	v.widgetTextDrafts = nil
	v.widgetBoolDrafts = nil
	v.moduleDrafts = nil
	v.moduleDraftBool = nil
	v.calcScratch = nil
	v.stepDurCustomBuf = nil
	v.stepCustomDayBuf = nil
	v.stepDayTimeBuf = nil
	v.stepDayPopErr = nil
	v.stepDurPopErr = nil
	v.titleEditID = ""
	v.titleEditBuf = ""
}

type plateHeroMatch struct{ PlateID string }

// plateOverlay floats the enlarged plate over a dimmed canvas using the exact
// same unified plateui.View component and floating single-input annotation bar.
func (v *View) plateOverlay() {
	c := ui.Current()
	if v.ExpandedPlate == "" {
		return
	}
	plate, ownerStepID := v.findPlate(v.ExpandedPlate)
	if plate == nil {
		v.ExpandedPlate = ""
		return
	}
	t := ui.Untrack(c.Theme)
	tok := theme.GetTokens(t)
	geometry, _ := geometryForPlate(plate.Format, plate.Topology, plate.Rows, plate.Columns)
	factorDims := plate.FactorDimensions()
	if v.plateColorBy == nil {
		v.plateColorBy = map[string]string{}
	}
	if v.plateFactorKey == nil {
		v.plateFactorKey = map[string]string{}
	}
	colorBy := v.plateColorBy[plate.ID]
	if colorBy == "" {
		colorBy = "group"
	}
	factorKey := v.plateFactorKey[plate.ID]
	if factorKey == "" && len(factorDims) > 0 {
		factorKey = factorDims[0]
	}
	canEdit := v.Can(PermDocumentEdit) && !v.ReadOnly
	zoom := v.PlateZoom
	if zoom <= 0 {
		zoom = 1
	}
	closeOverlay := func() {
		if openPtr := v.ensureWidgetBoolInit("mob-plate-exp:"+plate.ID, false); openPtr != nil {
			*openPtr = false
		}
		v.ExpandedPlate = ""
		v.ExpandedWells = nil
	}
	excludedSet := plateExcludedSet(plate)
	pinnedSet, _, _ := v.platePinnedProvenance(plate)
	wells := map[string]plateui.WellState{}
	for well, group := range plate.WellGroups() {
		fMap := copyStringMap(plate.WellFactors(well))
		for lName, lVals := range plate.Layers {
			if lv := strings.TrimSpace(lVals[well]); lv != "" {
				fMap[lName] = lv
			}
		}
		roleVal := plate.Roles[well]
		// G-005F-2: Keep original group/role intact for excluded_wells; exclusion mark (⊘) is overlaid via ExcludedIDs.
		wells[well] = plateui.WellState{
			Group:     group,
			SampleID:  plate.Samples[well],
			Replicate: plate.Replicates[well],
			Role:      roleVal,
			Factors:   fMap,
		}
	}
	for lName, lVals := range plate.Layers {
		for well, lv := range lVals {
			if strings.TrimSpace(lv) == "" {
				continue
			}
			ws := wells[well]
			if ws.Factors == nil {
				ws.Factors = map[string]string{}
			}
			ws.Factors[lName] = lv
			wells[well] = ws
		}
	}
	idxMap := plateGroupPaletteMap(v.Doc, plate)
	lblMap := PlateGroupLabelMap(v.Doc)
	if v.MobileCompact || isMobileAsterdocViewport(v) {
		v.renderExpandedPlateMobileSheet(tok, plate, ownerStepID, geometry, wells, excludedSet, idxMap, lblMap, colorBy, factorKey, canEdit, closeOverlay)
		return
	}

	ui.Overlay(func() {
		scrimCol := theme.DarkTokens().Canvas.Alpha(0.62)
		backdrop := ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Background(scrimCol)).Modal()
		backdrop.OnClick(func() {
			closeOverlay()
		})
		layer := ui.Column().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Align(style.Center), style.Justify(style.Center), style.Padding(float32(tok.Spacing24))).Modal()
		layer.OverlayShortcut(0, ui.KeyEscape, func() {
			closeOverlay()
		})
		layer.Children(func() {
			ui.Column().Key("plate-modal-col:"+plate.ID).Style(style.MaxWidth(float32(tok.Spacing48)*20), style.Gap(float32(tok.Spacing8)), style.Align(style.Center), theme.LiquidDialogTransition()).Children(func() {
				ui.Box().Style(style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Radius(float32(tok.DialogRadius)), style.Shadow(style.BoxShadow{X: 0, Y: float32(tok.Spacing12), Blur: float32(tok.Spacing32), Spread: 0, Color: theme.DarkTokens().Canvas.Alpha(0.45)}), style.Padding(float32(tok.Spacing16), float32(tok.Spacing16))).Children(func() {
					ui.Column().Style(style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
						plateTitle := plate.Title
						if strings.TrimSpace(plateTitle) == "" {
							if plate.Topology == "dish" {
								plateTitle = fmt.Sprintf("培养皿分区（%d 区）", geometry.Rows*geometry.Columns)
							} else {
								plateTitle = fmt.Sprintf("%d 孔板", plate.Format)
							}
						}
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Column().Style(style.Gap(float32(tok.Spacing4) * 0.5)).Children(func() {
								ui.Text(plateTitle).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
								assignedCnt := plateAssignedCount(plate)
								meta := fmt.Sprintf("%d 孔板 · 已排 %d 孔", plate.Format, assignedCnt)
								if plate.Topology == "rack_1d" {
									meta = fmt.Sprintf("%d 联管 / 泳道 · 已排 %d 位", geometry.Rows*geometry.Columns, assignedCnt)
								}
								if len(v.ExpandedWells) > 0 {
									meta += fmt.Sprintf(" · 当前已选 %d 孔", len(v.ExpandedWells))
								}
								ui.Text(meta).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum")).
									ContentTransition(theme.NumericRoll(false))
							})
							ui.Spacer()
						})
						overlayZoom := zoom * 1.2
						if geometry.Rows*geometry.Columns > 96 {
							overlayZoom = zoom
						}
						ui.ScrollView().Style(style.Overflow(style.ScrollBoth), style.MaxWidth(float32(tok.Spacing48)*19), style.MaxHeight(580)).Children(func() {
							var extraLegend []plateui.LegendItem
							var onLegendClick func(label string)
							if colorBy == "group" {
								seenGrp := map[string]bool{}
								labelToGroupID := map[string]string{}
								addGrp := func(gid string) {
									if gid == "" || seenGrp[gid] {
										return
									}
									seenGrp[gid] = true
									lbl := firstNonEmpty(lblMap[gid], gid)
									if _, exists := labelToGroupID[lbl]; !exists {
										labelToGroupID[lbl] = gid
									}
									extraLegend = append(extraLegend, plateui.LegendItem{
										Label: lbl,
										Color: plateui.GroupColorIndexed(gid, idxMap, tok.Dark),
										Count: len(plate.Groups[gid]),
									})
								}
								if v.Doc != nil {
									for _, g := range v.Doc.GroupList() {
										addGrp(g.ID)
									}
								}
								for _, gid := range plate.GroupNames() {
									addGrp(gid)
								}
								if canEdit {
									onLegendClick = func(label string) {
										if len(v.ExpandedWells) == 0 {
											return
										}
										gid := labelToGroupID[label]
										if gid == "" {
											gid = label
										}
										_ = v.applyUnifiedPlateInput(plate, ownerStepID, v.ExpandedWells, gid)
										v.ExpandedWells = nil
										v.invalidate()
									}
								}
							}
							plateui.View(plateui.Props{
								Wells: wells, Rows: geometry.Rows, Cols: geometry.Columns,
								Topology: plate.Topology, Roles: plate.Roles,
								Interactive: canEdit,
								SelectedIDs: v.ExpandedWells,
								OnSelect: func(ids []string) {
									if canEdit {
										v.ExpandedWells = ids
										v.invalidate()
									}
								},
								ColorBy: colorBy, FactorKey: factorKey, GroupIndex: idxMap, GroupLabels: lblMap,
								ExcludedIDs:   excludedSet,
								PinnedIDs:     pinnedSet,
								ExtraLegend:   extraLegend,
								OnLegendClick: onLegendClick,
								Zoom: overlayZoom, State: &v.overlayPlateState,
							})
						})
					})
				})

				if canEdit {
					v.renderPlateFloatingBar(plate, ownerStepID, v.ExpandedWells, func(next []string) {
						v.ExpandedWells = next
						v.invalidate()
					}, true, zoom, closeOverlay)
				} else {
					ui.Row().Style(style.Justify(style.Center)).Children(func() {
						components.Button("关闭放大视图", components.ButtonSecondary).OnClick(func() {
							closeOverlay()
						})
					})
				}
			})
		})
	})
}

func (v *View) renderExpandedPlateMobileSheet(
	tok theme.Tokens,
	plate *Plate,
	ownerStepID string,
	geometry Geometry,
	wells map[string]plateui.WellState,
	excludedSet map[string]bool,
	idxMap map[string]int,
	lblMap map[string]string,
	colorBy, factorKey string,
	canEdit bool,
	closeOverlay func(),
) {
	c := ui.Current()
	if v.plateStates == nil {
		v.plateStates = map[string]*plateui.InteractionState{}
	}
	if v.plateSelections == nil {
		v.plateSelections = map[string][]string{}
	}
	if v.plateInputDrafts == nil {
		v.plateInputDrafts = map[string]*string{}
	}
	st := v.plateStates[plate.ID]
	if st == nil {
		st = &plateui.InteractionState{}
		v.plateStates[plate.ID] = st
	}
	title := strings.TrimSpace(plate.Title)
	if title == "" {
		if plate.Topology == "dish" {
			title = fmt.Sprintf("培养皿分区（%d 区）", geometry.Rows*geometry.Columns)
		} else {
			title = fmt.Sprintf("%d 孔板", plate.Format)
		}
	}
	openPtr := v.ensureWidgetBoolInit("mob-plate-exp:"+plate.ID, true)
	openSig := boolSignalFromPtr(v, "mob-plate-exp:"+plate.ID, openPtr)
	ui.Watch(openSig.Get, func(nowOpen, prevOpen bool) {
		if prevOpen && !nowOpen && v.ExpandedPlate == plate.ID {
			closeOverlay()
			v.invalidate()
		}
	})
	mobile.Sheet(openSig, mobile.SheetOptions{
		Detents: []float32{0.94},
		Label:   title,
	}, func() {
		sz := c.Size().Peek()
		vw, winH := sz.Width, sz.Height
		bottomSafe := c.SafeArea().Peek().Bottom
		sheetBodyH := winH*0.94 - float32(tok.Spacing24) - bottomSafe
		if sheetBodyH < float32(tok.Spacing48)*6 {
			sheetBodyH = float32(tok.Spacing48) * 6
		}
		fitZoom := plateui.ComputeFullscreenFitZoom(vw, geometry.Rows, geometry.Columns, plate.Topology, tok)
		maxZoom := float32(4)
		if geometry.Rows*geometry.Columns > 96 {
			maxZoom = 6
		}
		zoomSig := st.EnsureZoom()
		if zoomSig.Peek().Scale == 0 {
			zoomSig.Set(mobile.Zoom{Scale: 1})
		}
		draft := v.plateInputDrafts[plate.ID]
		if draft == nil {
			empty := ""
			draft = &empty
			v.plateInputDrafts[plate.ID] = draft
		}
		draftSig := stringSignalFromPtr(v, "mob-plate-exp-draft:"+plate.ID, draft)
		selected := v.ExpandedWells
		if len(selected) == 0 && len(v.plateSelections[plate.ID]) > 0 {
			selected = append([]string(nil), v.plateSelections[plate.ID]...)
			v.ExpandedWells = selected
		}

		ui.Column().Key("plate-mobile-sheet:"+plate.ID).Style(style.Width(style.Fill), style.Height(sheetBodyH), style.Padding(float32(tok.Spacing12)), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.NoShrink(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text(title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
					sub := fmt.Sprintf("已排 %d / %d 孔 · 已选 %d 孔", plateAssignedCount(plate), geometry.Rows*geometry.Columns, len(selected))
					ui.Text(sub).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.SingleLine(true)).ContentTransition(ui.ContentTransition{Numeric: true})
				})
				compactIconButton(lucide.ZoomOut(), "缩小孔板").OnClick(func() {
					cur := zoomSig.Peek()
					cur.Scale = max(1, cur.Scale-0.5)
					zoomSig.Set(cur)
				})
				ui.Text(func() string { return fmt.Sprintf("%.0f%%", zoomSig.Get().Scale*100) }).
					Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted)).
					ContentTransition(ui.ContentTransition{Numeric: true})
				compactIconButton(lucide.ZoomIn(), "放大孔板").OnClick(func() {
					cur := zoomSig.Peek()
					cur.Scale = min(maxZoom, cur.Scale+0.5)
					zoomSig.Set(cur)
				})
				components.Button("重置", components.ButtonGhost).OnClick(func() {
					st.ResetZoom()
				})
				components.Button("完成", components.ButtonPrimary).Style(style.MinHeight(float32(tok.ButtonHeight))).OnClick(func() {
					mygo.Haptics.Light()
					openSig.Set(false)
					closeOverlay()
					v.invalidate()
				})
			})

			zoomBox := ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Canvas), style.BorderWidth(1), style.BorderColor(tok.Border), style.Overflow(style.Clip))
			zoomBox.Children(func() {
				mobile.Zoomable(zoomSig, mobile.ZoomOptions{
					Min:       1,
					Max:       maxZoom,
					DoubleTap: 2.2,
				}, func() {
					ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(float32(tok.Spacing8))).Children(func() {
						plateui.View(plateui.Props{
							Wells:           wells,
							Rows:            geometry.Rows,
							Cols:            geometry.Columns,
							Topology:        plate.Topology,
							Roles:           plate.Roles,
							Interactive:     canEdit || (v.LabMode && !v.ReadOnly),
							SelectedIDs:     selected,
							OnSelect: func(ids []string) {
								v.ExpandedWells = ids
								v.plateSelections[plate.ID] = ids
								v.invalidate()
							},
							ColorBy:         colorBy,
							FactorKey:       factorKey,
							GroupIndex:      idxMap,
							GroupLabels:     lblMap,
							ExcludedIDs:     excludedSet,
							Zoom:            fitZoom,
							FullscreenSheet: true,
							MobileCompact:   false,
							TouchMode:       &st.TouchMode,
							State:           st,
						})
					})
				}).Style(style.Width(style.Fill), style.Height(style.Fill))
			})

			plateui.RenderTouchModeSelector(st, func() {
				v.ExpandedWells = nil
				v.plateSelections[plate.ID] = nil
				v.invalidate()
			})

			if canEdit {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						components.TextBox(draftSig, components.TextBoxOptions{
							Placeholder: "输入分组/样本（如 WT、Vehicle、100/2 uM）",
						}).Style(style.Width(style.Fill))
					})
					components.Button("应用", components.ButtonPrimary).OnClick(func() {
						val := strings.TrimSpace(draftSig.Peek())
						if val == "" || len(v.ExpandedWells) == 0 {
							return
						}
						_ = v.applyUnifiedPlateInput(plate, ownerStepID, v.ExpandedWells, val)
						draftSig.Set("")
						*draft = ""
						v.invalidate()
					})
				})
			}
		})
	})
}

func overlayWellTag(props plateui.Props, ws plateui.WellState, role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "ntc":
		return "NTC"
	case "blank":
		return "BLK"
	case "standard":
		return "STD"
	case "positive_control":
		return "+"
	case "negative_control":
		return "-"
	case "vehicle":
		return "V"
	}
	if props.ColorBy == "replicate" && ws.Replicate > 0 {
		return fmt.Sprintf("#%d", ws.Replicate)
	}
	if props.ColorBy == "factor" && props.FactorKey != "" && ws.Factors[props.FactorKey] != "" {
		rs := []rune(ws.Factors[props.FactorKey])
		if len(rs) > 3 {
			return string(rs[:3])
		}
		return ws.Factors[props.FactorKey]
	}
	if ws.Replicate > 0 {
		return fmt.Sprintf("%d", ws.Replicate)
	}
	return ""
}

func overlayContrastInk(bg style.Color, tok theme.Tokens) style.Color {
	if bg.A == 0 {
		return tok.Text
	}
	lum := (0.299*float64(bg.R) + 0.587*float64(bg.G) + 0.114*float64(bg.B)) / 255.0
	if lum > 0.54 {
		return theme.TokensFor(theme.PresetPaper, false, false).Text
	}
	return theme.TokensFor(theme.PresetPaper, true, false).Text
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// ApplyPlateSamples maps one sample ID onto the selected wells. A positive
// startReplicate assigns successive replicate numbers in deterministic
// well order; zero leaves replicate labels absent. Existing mappings for
// other wells are preserved.
func ApplyPlateSamples(geometry Geometry, groups map[string][]string, samples map[string]string, replicates map[string]int, wells []string, sampleID string, startReplicate int) (map[string]string, map[string]int, error) {
	return ApplyPlateSamplesWithFactors(geometry, groups, samples, replicates, nil, wells, sampleID, startReplicate)
}

// ApplyPlateSamplesWithFactors maps one sample ID onto selected wells while
// scoping technical replicate uniqueness by (sampleID, factorSignature, replicate).
func ApplyPlateSamplesWithFactors(geometry Geometry, groups map[string][]string, samples map[string]string, replicates map[string]int, factors map[string]map[string]string, wells []string, sampleID string, startReplicate int) (map[string]string, map[string]int, error) {
	sampleID = strings.TrimSpace(sampleID)
	if sampleID == "" {
		return nil, nil, fmt.Errorf("sample ID cannot be blank")
	}
	if startReplicate < 0 {
		return nil, nil, fmt.Errorf("replicate start must be positive")
	}
	groupByWell := map[string]string{}
	for group, assigned := range groups {
		for _, well := range assigned {
			groupByWell[strings.ToUpper(strings.TrimSpace(well))] = strings.TrimSpace(group)
		}
	}
	outSamples := make(map[string]string, len(samples)+len(wells))
	for well, id := range samples {
		outSamples[strings.ToUpper(strings.TrimSpace(well))] = strings.TrimSpace(id)
	}
	outReplicates := make(map[string]int, len(replicates)+len(wells))
	for well, n := range replicates {
		outReplicates[strings.ToUpper(strings.TrimSpace(well))] = n
	}
	selected := make([]string, 0, len(wells))
	seen := map[string]bool{}
	for _, well := range wells {
		well = strings.ToUpper(strings.TrimSpace(well))
		if well == "" {
			return nil, nil, fmt.Errorf("well ID cannot be blank")
		}
		if seen[well] {
			continue
		}
		seen[well] = true
		selected = append(selected, well)
	}
	sort.Slice(selected, func(i, j int) bool {
		return wellLess(geometry, selected[i], selected[j])
	})
	if startReplicate > 0 && len(selected) > 0 {
		maxInt := int(^uint(0) >> 1)
		if startReplicate > maxInt-(len(selected)-1) {
			return nil, nil, fmt.Errorf("replicate range overflows integer")
		}
	}
	selectedSet := make(map[string]bool, len(selected))
	for _, well := range selected {
		selectedSet[well] = true
	}
	factorSigs := factorSignatureMap(factors)
	replicateOwner := map[string]string{}
	for well, replicate := range outReplicates {
		if selectedSet[well] || replicate < 1 || outSamples[well] == "" {
			continue
		}
		replicateOwner[outSamples[well]+"\x00"+factorSigs[well]+"\x00"+strconv.Itoa(replicate)] = well
	}
	for i, well := range selected {
		if !validWell(well, geometry) {
			return nil, nil, fmt.Errorf("invalid well %q", well)
		}
		if _, ok := groupByWell[well]; !ok {
			return nil, nil, fmt.Errorf("well %s has no group assignment", well)
		}
		outSamples[well] = sampleID
		if startReplicate > 0 {
			replicate := startReplicate + i
			key := sampleID + "\x00" + factorSigs[well] + "\x00" + strconv.Itoa(replicate)
			if previous, exists := replicateOwner[key]; exists {
				return nil, nil, fmt.Errorf("sample %s replicate %d is already assigned to %s", sampleID, replicate, previous)
			}
			replicateOwner[key] = well
			outReplicates[well] = replicate
		} else {
			delete(outReplicates, well)
		}
	}
	return outSamples, outReplicates, nil
}

// ApplyPlateBatchSamples splits comma/newline-separated sample IDs evenly across selected wells
// with automatic per-sample replicate numbering (#1..#repCount).
func ApplyPlateBatchSamples(geometry Geometry, groups map[string][]string, samples map[string]string, replicates map[string]int, factors map[string]map[string]string, wells []string, sampleSpec string, repCount int) (map[string]string, map[string]int, error) {
	if repCount < 1 {
		repCount = 1
	}
	rawTokens := strings.FieldsFunc(sampleSpec, func(r rune) bool {
		return r == ',' || r == '，' || r == '\n' || r == '\r' || r == ';' || r == '；'
	})
	var sampleList []string
	for _, tok := range rawTokens {
		if t := strings.TrimSpace(tok); t != "" {
			sampleList = append(sampleList, t)
		}
	}
	if len(sampleList) == 0 {
		return nil, nil, fmt.Errorf("请填写至少一个样本 ID")
	}
	groupByWell := map[string]string{}
	for group, assigned := range groups {
		for _, well := range assigned {
			groupByWell[strings.ToUpper(strings.TrimSpace(well))] = strings.TrimSpace(group)
		}
	}
	outSamples := make(map[string]string, len(samples)+len(wells))
	for well, id := range samples {
		outSamples[strings.ToUpper(strings.TrimSpace(well))] = strings.TrimSpace(id)
	}
	outReplicates := make(map[string]int, len(replicates)+len(wells))
	for well, n := range replicates {
		outReplicates[strings.ToUpper(strings.TrimSpace(well))] = n
	}
	selected := make([]string, 0, len(wells))
	seen := map[string]bool{}
	for _, well := range wells {
		w := strings.ToUpper(strings.TrimSpace(well))
		if w == "" || seen[w] {
			continue
		}
		if !validWell(w, geometry) {
			return nil, nil, fmt.Errorf("无效孔位 %q", w)
		}
		if _, ok := groupByWell[w]; !ok {
			return nil, nil, fmt.Errorf("孔位 %s 尚未分配实验分组", w)
		}
		seen[w] = true
		selected = append(selected, w)
	}
	sort.Slice(selected, func(i, j int) bool {
		return wellLess(geometry, selected[i], selected[j])
	})
	selectedSet := map[string]bool{}
	for _, w := range selected {
		selectedSet[w] = true
	}
	factorSigs := factorSignatureMap(factors)
	replicateOwner := map[string]string{}
	for well, rep := range outReplicates {
		if selectedSet[well] || rep < 1 || outSamples[well] == "" {
			continue
		}
		replicateOwner[outSamples[well]+"\x00"+factorSigs[well]+"\x00"+strconv.Itoa(rep)] = well
	}
	for idx, w := range selected {
		sIdx := (idx / repCount) % len(sampleList)
		sid := sampleList[sIdx]
		rep := (idx % repCount) + 1
		// Advance rep if same sample wraps or repeats in a non-orthogonal block
		for {
			key := sid + "\x00" + factorSigs[w] + "\x00" + strconv.Itoa(rep)
			if _, taken := replicateOwner[key]; !taken {
				replicateOwner[key] = w
				break
			}
			rep++
		}
		outSamples[w] = sid
		outReplicates[w] = rep
	}
	return outSamples, outReplicates, nil
}

// ApplyPlateFactor assigns (or clears when factorVal=="") an orthogonal factor value across selected wells.
func ApplyPlateFactor(geometry Geometry, groups map[string][]string, factors map[string]map[string]string, wells []string, factorDim, factorVal string) (map[string]map[string]string, error) {
	dim := strings.TrimSpace(factorDim)
	if dim == "" {
		return nil, fmt.Errorf("请填写因子维度名称（如 靶点基因、加药浓度）")
	}
	val := strings.TrimSpace(factorVal)
	groupByWell := map[string]string{}
	for group, assigned := range groups {
		for _, well := range assigned {
			groupByWell[strings.ToUpper(strings.TrimSpace(well))] = strings.TrimSpace(group)
		}
	}
	out := make(map[string]map[string]string, len(factors)+1)
	for d, m := range factors {
		sub := make(map[string]string, len(m))
		for k, v := range m {
			sub[k] = v
		}
		out[d] = sub
	}
	if out[dim] == nil {
		out[dim] = map[string]string{}
	}
	for _, well := range wells {
		w := strings.ToUpper(strings.TrimSpace(well))
		if !validWell(w, geometry) {
			return nil, fmt.Errorf("无效孔位 %q", w)
		}
		if _, ok := groupByWell[w]; !ok {
			return nil, fmt.Errorf("孔位 %s 尚未分配实验分组", w)
		}
		if val == "" {
			delete(out[dim], w)
		} else {
			out[dim][w] = val
		}
	}
	if len(out[dim]) == 0 {
		delete(out, dim)
	}
	return out, nil
}

// ApplyPlateRole assigns a control/sample role across selected wells.
func ApplyPlateRole(geometry Geometry, roles map[string]string, wells []string, role string) (map[string]string, error) {
	r := strings.TrimSpace(role)
	out := make(map[string]string, len(roles)+len(wells))
	for w, v := range roles {
		out[strings.ToUpper(strings.TrimSpace(w))] = v
	}
	for _, well := range wells {
		w := strings.ToUpper(strings.TrimSpace(well))
		if !validWell(w, geometry) {
			return nil, fmt.Errorf("无效孔位 %q", w)
		}
		if r == "" {
			delete(out, w)
		} else {
			out[w] = r
		}
	}
	return out, nil
}

func wellLess(geometry Geometry, a, b string) bool {
	ra, ca := wellRowCol(a)
	rb, cb := wellRowCol(b)
	if ra != rb {
		return ra < rb
	}
	return ca < cb
}

func wellRowCol(well string) (int, int) {
	if len(well) < 2 {
		return 0, 0
	}
	row := int(well[0] - 'A')
	col := 0
	for _, r := range well[1:] {
		col = col*10 + int(r-'0')
	}
	return row, col
}

func removeString(values []string, target string) []string {
	out := values[:0]
	for _, value := range values {
		if value != target {
			out = append(out, value)
		}
	}
	return out
}

func groupColorForCtx(group string) style.Color {
	c := ui.Current()
	t := c.Theme()
	return plateui.GroupColor(group, t != nil && t.Dark)
}

// Assign moves wells into group in the current document and reports the new
// source. An empty group removes the wells. It is exported for tests and for a
// future source editor to call outside a render pass.
func (v *View) Assign(wells []string, group string) error {
	return v.assign(wells, group)
}

func (v *View) assign(wells []string, group string) error {
	if !v.Can(PermDocumentEdit) {
		return fmt.Errorf("permission %s is not granted", PermDocumentEdit)
	}
	if v.Doc == nil {
		return fmt.Errorf("document has no plate module")
	}
	var module *Module
	for i := range v.Doc.Modules {
		candidate := &v.Doc.Modules[i]
		if candidate.Plate == nil || (v.ExpandedPlate != "" && candidate.ID != v.ExpandedPlate) {
			continue
		}
		module = candidate
		break
	}
	if module == nil {
		return fmt.Errorf("document has no plate module")
	}
	groups := map[string][]string{}
	for name, existing := range module.Plate.Groups {
		groups[name] = append([]string(nil), existing...)
	}
	target := strings.TrimSpace(group)
	for _, well := range wells {
		well = strings.ToUpper(strings.TrimSpace(well))
		for name, existing := range groups {
			kept := existing[:0]
			for _, candidate := range existing {
				if candidate != well {
					kept = append(kept, candidate)
				}
			}
			groups[name] = kept
		}
		if target != "" {
			groups[target] = append(groups[target], well)
		}
	}
	// Deterministic order inside each group.
	for name := range groups {
		sort.Strings(groups[name])
		groups[name] = dedupe(groups[name])
	}
	source, err := v.Doc.UpdatePlate(module.ID, groups)
	if err != nil {
		return err
	}
	if v.OnChange != nil {
		v.OnChange(source)
	}
	return nil
}

func dedupe(values []string) []string {
	if len(values) < 2 {
		return values
	}
	out := values[:1]
	for _, value := range values[1:] {
		if value != out[len(out)-1] {
			out = append(out, value)
		}
	}
	return out
}

func (v *View) ensureDraft(moduleID string, data map[string]any) (map[string]*string, map[string]*bool) {
	if v.moduleDrafts == nil {
		v.moduleDrafts = map[string]map[string]*string{}
	}
	if v.moduleDraftBool == nil {
		v.moduleDraftBool = map[string]map[string]*bool{}
	}
	if v.moduleOriginals == nil {
		v.moduleOriginals = map[string]map[string]any{}
	}
	draft, ok := v.moduleDrafts[moduleID]
	orig := v.moduleOriginals[moduleID]
	changed := !ok
	if ok {
		// reset if original data changed
		for k, val := range data {
			if !sameValue(orig[k], val) {
				changed = true
				break
			}
		}
	}
	if changed {
		draft = map[string]*string{}
		bools := map[string]*bool{}
		lists := map[string][]string{}
		for key, val := range data {
			if key == "kind" || key == "id" || key == "schema" {
				continue
			}
			if items, ok := val.([]any); ok {
				values := make([]string, 0, len(items))
				allStrings := true
				for _, item := range items {
					text, isText := item.(string)
					if !isText {
						allStrings = false
						break
					}
					values = append(values, text)
				}
				if allStrings {
					lists[key] = values
					continue
				}
			}
			switch typed := val.(type) {
			case bool:
				b := typed
				bools[key] = &b
				draft[key] = nil
			case map[string]any:
				if _, ok := typed["value"]; ok {
					vs := fmt.Sprint(typed["value"])
					draft[key] = &vs
					if u, ok := typed["unit"].(string); ok {
						us := u
						draft[key+"__unit"] = &us
					}
				} else {
					vs := fmt.Sprint(typed)
					draft[key] = &vs
				}
			default:
				vs := fmt.Sprint(val)
				draft[key] = &vs
			}
		}
		v.moduleDrafts[moduleID] = draft
		v.moduleDraftBool[moduleID] = bools
		if v.moduleLists == nil {
			v.moduleLists = map[string]map[string][]string{}
		}
		v.moduleLists[moduleID] = lists
		clone := map[string]any{}
		for k, val := range data {
			clone[k] = val
		}
		v.moduleOriginals[moduleID] = clone
	}
	if v.moduleDraftBool[moduleID] == nil {
		v.moduleDraftBool[moduleID] = map[string]*bool{}
	}
	return v.moduleDrafts[moduleID], v.moduleDraftBool[moduleID]
}

func sameValue(a, b any) bool {
	return fmt.Sprint(a) == fmt.Sprint(b)
}

func (v *View) genericModuleEditor(moduleID string, data map[string]any) {
	v.GenericModuleEditor(moduleID, data)
}

func (v *View) GenericModuleEditor(moduleID string, data map[string]any) {
	c := ui.Current()
	t := c.Theme()
	kind, _ := data["kind"].(string)
	schema := 1
	switch value := data["schema"].(type) {
	case int:
		schema = value
	case int64:
		schema = int(value)
	case float64:
		schema = int(value)
	}
	registry := v.Registry
	if registry == nil {
		registry = BuiltinRegistry()
	}
	spec, ok := registry.Lookup(kind, schema)
	if !ok {
		v.moduleError(fmt.Errorf("no editor for %s@%d", kind, schema))
		return
	}
	draft, bools := v.ensureDraft(moduleID, data)
	canEdit := v.Can(PermDocumentEdit) && !v.ReadOnly
	ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1)), style.Padding(t.Space(3)), style.Radius(t.Space(1.5)), style.Background(style.Palette.
		Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border)).Children(func() {
		tok := theme.GetTokens(t)
		ui.Text(spec.Descriptor.Title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(style.Palette.Text))
		for _, input := range spec.Descriptor.Inputs {
			if input.Name == "kind" || input.Name == "id" || input.Name == "schema" {
				continue
			}
			// Hide XC-2026-013 mode-specific calculator ports that are irrelevant
			// and absent from this block's data so GenericModuleEditor stays focused.
			if kind == "calculator" {
				if _, present := data[input.Name]; !present {
					switch input.Name {
					case "reaction_count", "reaction_vol_ul", "overage_pct",
						"rotor", "rotor_name", "conv_mode", "r_mm", "rpm", "rcf",
						"max_rotor_rpm", "max_rotor_rcf", "duration_min", "temp_c",
						"solute", "solute_name", "mw", "vol_ml", "conc_mm", "mass_mg",
						"percent_wv", "conc_mg_ml", "purity_pct", "salt_factor", "density_g_ml":
						continue
					}
				}
			}
			// Composite ports are never edited through the scalar draft. Giving
			// them an empty string draft made a plain save write "" over the
			// stored value (a plate's groups, a step's tasks).
			switch input.Type {
			case "string[]", "list", "object", "table", "object-list", "well-map", "geometry", "artifact":
			default:
				if draft[input.Name] == nil {
					empty := ""
					draft[input.Name] = &empty
				}
			}
			if input.Type == "quantity" && draft[input.Name+"__unit"] == nil {
				empty := ""
				draft[input.Name+"__unit"] = &empty
			}
			if v.MobileCompact {
				ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1)), style.Padding(t.Space(1), 0)).Children(func() {
					ui.Text(genericPortLabel(input.Name)).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(style.Palette.TextMuted))
					switch input.Type {
					case "string", "reference", "artifact":
						if input.Type == "artifact" {
							ui.Text("结构化列表（在步骤工作台或源码中编辑）").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(style.Palette.TextMuted))
						} else {
							ui.TextInput(stringSignalFromPtr(v, "gme:"+moduleID+":"+input.Name, draft[input.Name])).Label(input.Name).Style(style.Width(style.Fill))
						}
					case "enum":
						ui.Select(stringSignalFromPtr(v, "gme:"+moduleID+":"+input.Name, draft[input.Name]), input.Values)
					case "bool", "boolean":
						if bools[input.Name] == nil {
							b := false
							bools[input.Name] = &b
						}
						ui.Checkbox(boolSignalFromPtr(v, "gme-b:"+moduleID+":"+input.Name, bools[input.Name]), "")
					case "int", "integer", "number", "decimal":
						kb := ui.KeyboardDecimal
						if input.Type == "int" || input.Type == "integer" {
							kb = ui.KeyboardNumber
						}
						_ = kb
						ui.DecimalInput(stringSignalFromPtr(v, "gme:"+moduleID+":"+input.Name, draft[input.Name]), "", "", "1")
					case "quantity":
						ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2)), style.Align(style.Center)).Children(func() {
							ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
								ui.DecimalInput(stringSignalFromPtr(v, "gme:"+moduleID+":"+input.Name, draft[input.Name]), "", "", "1").Label(input.Name)
							})
							ui.Box().Style(style.Width(float32(tok.Spacing48)*1.8), style.NoShrink(true)).Children(func() {
								ui.TextInput(stringSignalFromPtr(v, "gme:"+moduleID+":"+input.Name+"__unit", draft[input.Name+"__unit"])).Label(input.Name + " unit").Style(style.Width(style.Fill))
							})
						})
					case "string[]":
						lists := v.moduleLists[moduleID]
						if lists == nil {
							lists = map[string][]string{}
							v.moduleLists[moduleID] = lists
						}
						items := lists[input.Name]
						ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
							for i := range items {
								i := i
								ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(1)), style.Align(style.Center)).Children(func() {
									ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
										ui.TextInput(stringSignalFromPtr(v, fmt.Sprintf("gme:%s:%s:%d", moduleID, input.Name, i), &items[i])).Label(fmt.Sprintf("%s[%d]", input.Name, i)).Style(style.Width(style.Fill))
									})
									ui.Button("删除").OnClick(func() {
										cur := lists[input.Name]
										if i < len(cur) {
											lists[input.Name] = append(cur[:i], cur[i+1:]...)
											v.invalidate()
										}
									})
								})
							}
							ui.Button("+ 添加一项").OnClick(func() {
								lists[input.Name] = append(lists[input.Name], "")
								v.invalidate()
							})
						})
					}
				})
				continue
			}
			ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(1)), style.Align(style.Center)).Children(func() {
				ui.Text(genericPortLabel(input.Name)).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(style.Palette.TextMuted), style.Width(172))
				switch input.Type {
				case "string", "reference", "artifact":
					if input.Type == "artifact" {
						ui.Text("结构化列表（在步骤工作台或源码中编辑）").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(style.Palette.TextMuted))
					} else {
						ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
							ui.TextInput(stringSignalFromPtr(v, "gme:"+moduleID+":"+input.Name, draft[input.Name])).Label(input.Name).Style(style.Width(style.Fill))
						})
					}
				case "enum":
					ui.Select(stringSignalFromPtr(v, "gme:"+moduleID+":"+input.Name, draft[input.Name]), input.Values)
				case "bool", "boolean":
					if bools[input.Name] == nil {
						b := false
						bools[input.Name] = &b
					}
					ui.Checkbox(boolSignalFromPtr(v, "gme-b:"+moduleID+":"+input.Name, bools[input.Name]), "")
				case "int", "integer", "number", "decimal":
					ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						kb := ui.KeyboardDecimal
						if input.Type == "int" || input.Type == "integer" {
							kb = ui.KeyboardNumber
						}
						_ = kb
						ui.DecimalInput(stringSignalFromPtr(v, "gme:"+moduleID+":"+input.Name, draft[input.Name]), "", "", "1")
					})
				case "quantity":
					ui.DecimalInput(stringSignalFromPtr(v, "gme:"+moduleID+":"+input.Name, draft[input.Name]), "", "", "1").Label(input.Name)
					ui.Box().Style(style.Width(96)).Children(func() {
						ui.TextInput(stringSignalFromPtr(v, "gme:"+moduleID+":"+input.Name+"__unit", draft[input.Name+"__unit"])).Label(input.Name + " unit").Style(style.Width(style.Fill))
					})
				case "string[]":
					lists := v.moduleLists[moduleID]
					if lists == nil {
						lists = map[string][]string{}
						v.moduleLists[moduleID] = lists
					}
					items := lists[input.Name]
					ui.Column().Style(style.Gap(4), style.Grow(1)).Children(func() {
						for i := range items {
							i := i
							ui.Row().Style(style.Width(style.Fill), style.Gap(4), style.Align(style.Center)).Children(func() {
								ui.TextInput(stringSignalFromPtr(v, fmt.Sprintf("gme:%s:%s:%d", moduleID, input.Name, i), &items[i])).Label(input.Name)
								compactIconButton(lucide.Trash(), "删除 "+input.Name, components.ButtonGhost).OnClick(func() {
									cur := lists[input.Name]
									if i < len(cur) {
										lists[input.Name] = append(cur[:i], cur[i+1:]...)
										v.invalidate()
									}
								})
							})
						}
						components.Button("+ 添加", components.ButtonGhost).OnClick(func() {
							lists[input.Name] = append(lists[input.Name], "")
							v.invalidate()
						})
					})
				case "list", "object", "table", "object-list", "well-map", "geometry":
					ui.Text("结构化列表（在步骤工作台或源码中编辑）").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(style.Palette.TextMuted))
				default:
					ui.TextInput(stringSignalFromPtr(v, "gme:"+moduleID+":"+input.Name, draft[input.Name]))
				}
				if input.Description != "" {
					ui.Text("· "+input.Description).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(style.Palette.TextMuted))
				}
			})
		}
		if canEdit {
			btn := components.Button("保存", components.ButtonSecondary)
			btn.OnClick(func() {
				if v.OnUpdateModule == nil {
					return
				}
				props := map[string]any{}
				orig := v.moduleOriginals[moduleID]
				for key, valptr := range draft {
					if strings.HasSuffix(key, "__unit") {
						continue
					}
					if bools[key] != nil {
						continue
					}
					val := ""
					if valptr != nil {
						val = *valptr
					}
					origVal, origExists := orig[key]
					if !origExists && val == "" {
						continue
					}
					var originalStr string
					qm, isQ := origVal.(map[string]any)
					if isQ {
						originalStr = fmt.Sprint(qm["value"])
					} else {
						originalStr = fmt.Sprint(origVal)
					}
					unitChanged := false
					if isQ {
						u, _ := qm["unit"].(string)
						if draft[key+"__unit"] != nil && *draft[key+"__unit"] != u {
							unitChanged = true
						}
					}
					if val == originalStr && !unitChanged {
						continue
					}
					if isQ {
						num := parseNumber(val)
						unit := ""
						if draft[key+"__unit"] != nil {
							unit = *draft[key+"__unit"]
						}
						props[key] = map[string]any{"value": num, "unit": unit}
					} else if bptr := bools[key]; bptr != nil {
						props[key] = *bptr
					} else {
						if inputTypeIsInt(spec, key) {
							props[key] = parseInt(val)
						} else {
							props[key] = val
						}
					}
				}
				// bool changes: bools not in draft text; handle separately
				for key, ptr := range bools {
					if ptr == nil {
						continue
					}
					origVal, origExists := orig[key].(bool)
					if !origExists && !*ptr {
						continue
					}
					if *ptr != origVal {
						props[key] = *ptr
					}
				}
				if lists := v.moduleLists[moduleID]; lists != nil {
					for name, items := range lists {
						if sameStringList(items, orig[name]) {
							continue
						}
						out := make([]any, 0, len(items))
						for _, item := range items {
							if strings.TrimSpace(item) == "" {
								continue
							}
							out = append(out, item)
						}
						props[name] = out
					}
				}
				v.OnUpdateModule(moduleID, props)
			})
		}
	})
}

// sameStringList compares an editable string list with the stored value, which
// arrives as []any from YAML/JSON.
func sameStringList(items []string, original any) bool {
	stored, ok := original.([]any)
	if !ok {
		return len(items) == 0 && original == nil
	}
	trimmed := make([]string, 0, len(items))
	for _, item := range items {
		if strings.TrimSpace(item) == "" {
			continue
		}
		trimmed = append(trimmed, item)
	}
	if len(trimmed) != len(stored) {
		return false
	}
	for i := range trimmed {
		if fmt.Sprint(stored[i]) != trimmed[i] {
			return false
		}
	}
	return true
}

// GenericModuleSummary is the shared, read-only renderer for Run surfaces.
// Hosts can request compact, inspector, or full density without changing data.
func (v *View) GenericModuleSummary(data map[string]any) {
	c := ui.Current()
	kind, _ := data["kind"].(string)
	schema := 1
	switch value := data["schema"].(type) {
	case int:
		schema = value
	case int64:
		schema = int(value)
	case float64:
		schema = int(value)
	}
	registry := v.Registry
	if registry == nil {
		registry = BuiltinRegistry()
	}
	spec, ok := registry.Lookup(kind, schema)
	if !ok {
		v.moduleError(fmt.Errorf("no Run summary for %s@%d", kind, schema))
		return
	}
	density := v.Density
	if density == "" {
		density = DensityCompact
	}
	fields := make([]Port, 0, len(spec.Inputs))
	for _, input := range spec.Inputs {
		if input.Name == "kind" || input.Name == "id" || input.Name == "schema" {
			continue
		}
		if value, exists := data[input.Name]; exists && value != nil {
			fields = append(fields, input)
		}
	}
	t := c.Theme()
	tok := theme.GetTokens(t)
	ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1)), style.Padding(t.Space(2)), style.Radius(t.Space(1)), style.Background(style.Palette.
		Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border)).Children(func() {
		ui.Text(spec.Title).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(style.Palette.Text))
		if len(fields) == 0 {
			ui.Text("暂无可预览的参数").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(style.Palette.TextMuted))
			return
		}
		limit := len(fields)
		if density == DensityCompact && limit > 3 {
			limit = 3
		}
		for _, input := range fields[:limit] {
			value := summaryFieldValue(data[input.Name])
			if value == "" {
				continue
			}
			ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(1)), style.Align(style.Center)).Children(func() {
				ui.Text(input.Name).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(style.Palette.TextMuted), style.Width(112))
				ui.Text(value).Style(style.FontSize(float32(tok.TextData)), style.TextColor(style.Palette.Text))
			})
			if density == DensityFull && input.Description != "" {
				ui.Text(input.Description).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(style.Palette.TextMuted))
			}
		}
		if limit < len(fields) {
			ui.Textf("另有 %d 项参数", len(fields)-limit).
				Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(style.Palette.TextMuted))
		}
	})
}

func summaryFieldValue(value any) string {
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case map[string]any:
		if quantity, ok := typed["value"]; ok {
			unit, _ := typed["unit"].(string)
			return strings.TrimSpace(fmt.Sprint(quantity) + " " + unit)
		}
		return "结构化数据"
	case []any:
		return fmt.Sprintf("%d 项", len(typed))
	default:
		return fmt.Sprint(value)
	}
}

func (v *View) GenericEditor(moduleID string, data map[string]any) {
	v.GenericModuleEditor(moduleID, data)
}
func (v *View) RenderGenericEditor(moduleID string, data map[string]any) {
	v.GenericModuleEditor(moduleID, data)
}

func inputTypeIsInt(spec ModuleSpec, key string) bool {
	for _, in := range spec.Descriptor.Inputs {
		if in.Name == key && (in.Type == "int" || in.Type == "integer") {
			return true
		}
	}
	return false
}

func parseNumber(s string) any {
	// preserve integer-like? use float64
	var f float64
	fmt.Sscan(s, &f)
	return f
}
func parseInt(s string) int {
	var n int
	fmt.Sscan(s, &n)
	return n
}

func (v *View) ensureWidgetDraft(key, initial string) *string {
	if v.widgetTextDrafts == nil {
		v.widgetTextDrafts = map[string]*string{}
	}
	if ptr, ok := v.widgetTextDrafts[key]; ok {
		return ptr
	}
	val := initial
	v.widgetTextDrafts[key] = &val
	return v.widgetTextDrafts[key]
}

func (v *View) ensureWidgetBool(key string) *bool {
	return v.ensureWidgetBoolInit(key, false)
}

func (v *View) ensureWidgetBoolInit(key string, initial bool) *bool {
	if v.widgetBoolDrafts == nil {
		v.widgetBoolDrafts = map[string]*bool{}
	}
	if ptr, ok := v.widgetBoolDrafts[key]; ok {
		return ptr
	}
	val := initial
	v.widgetBoolDrafts[key] = &val
	return v.widgetBoolDrafts[key]
}

func (v *View) isInlineModuleMounted(moduleID string) bool {
	if v == nil || moduleID == "" || v.inlineModStates == nil || v.liveEditors == nil {
		return false
	}
	st := v.inlineModStates[moduleID]
	if st == nil || !st.Mounted {
		return false
	}
	ent := v.liveEditors["prose-flow:root:1"]
	return ent != nil && ent.state != nil && ent.state.Buffer != nil && ent.mounted
}

// quietSyncUnifiedBufferFromDoc patches the unified single-buffer editor's Rope in-place
// with minimal byte edits after an inline scientific module writes back to v.Doc.Source,
// keeping every mounted editor.Block element, child TextInput focus, and IME session intact.
func (v *View) quietSyncUnifiedBufferFromDoc() {
	if v == nil || v.Doc == nil || v.liveEditors == nil {
		return
	}
	ent := v.liveEditors["prose-flow:root:1"]
	if ent == nil || ent.state == nil || ent.state.Buffer == nil {
		return
	}
	st := ent.state
	if ui.Untrack(st.Composing) {
		return
	}
	src := v.Doc.Source
	if ent.docOffset < 0 || ent.docOffset > len(src) {
		return
	}
	want := strings.ReplaceAll(src[ent.docOffset:], "\r\n", "\n")
	cur := strings.ReplaceAll(st.Buffer.String(), "\r\n", "\n")
	if want == cur {
		ent.syncedText = want
		ent.lastOwnedSource = src
		ent.lastDocSrcForUndo = src
		ent.lastVersion = st.Buffer.Version()
		return
	}
	// Minimal common-prefix / common-suffix diff so MyGo edits ONLY the hidden YAML bytes
	// inside the collapsed Replacement without disturbing surrounding lines or Blocks.
	prefix := 0
	minN := len(cur)
	if len(want) < minN {
		minN = len(want)
	}
	for prefix < minN && cur[prefix] == want[prefix] {
		prefix++
	}
	oldEnd, newEnd := len(cur), len(want)
	for oldEnd > prefix && newEnd > prefix && cur[oldEnd-1] == want[newEnd-1] {
		oldEnd--
		newEnd--
	}
	delta := (newEnd - prefix) - (oldEnd - prefix)
	st.Buffer.Edit(editor.Edit{Start: prefix, End: oldEnd, Text: want[prefix:newEnd]})
	// Keep entry.baseRepls byte offsets in lockstep with the hidden edit.
	if delta != 0 {
		for i := range ent.baseRepls {
			if ent.baseRepls[i].Start >= oldEnd {
				ent.baseRepls[i].Start += delta
				ent.baseRepls[i].End += delta
			} else if ent.baseRepls[i].End >= oldEnd {
				ent.baseRepls[i].End += delta
			}
		}
		for _, mst := range v.inlineModStates {
			if mst == nil {
				continue
			}
			if mst.OpenStart >= oldEnd {
				mst.OpenStart += delta
				mst.CloseRawEnd += delta
			} else if mst.CloseRawEnd >= oldEnd {
				mst.CloseRawEnd += delta
			}
		}
	}
	ent.syncedText = want
	ent.lastOwnedSource = src
	ent.lastDocSrcForUndo = src
	ent.cachedLineCount = st.Buffer.LineCount()
	ent.cachedBufLen = st.Buffer.Len()
	ent.lastVersion = st.Buffer.Version()
	if v.Doc != nil {
		v.inlineBlocksSrcHash = FastSourceHash(v.Doc.Source, "")
	}
}

// afterInlineModuleMutation stamps LastSelfHash for moduleID, quietly syncs the unified
// buffer, and refreshes ONLY the required module(s) via per-module RevSig without tearing
// down the unified editor.View or sibling components (returns true when handled inline).
func (v *View) afterInlineModuleMutation(moduleID string, selfReactive bool) bool {
	if !v.isInlineModuleMounted(moduleID) {
		return false
	}
	modSt := v.inlineModStates[moduleID]
	var modKind string
	if v.Doc != nil {
		if m := findModuleByID(v.Doc, moduleID); m != nil {
			modKind = m.Kind
			h := fastModuleHash(v.Doc.Source, m)
			modSt.LastSelfHash = h
			modSt.LastSeenHash = h
		}
	}
	v.quietSyncUnifiedBufferFromDoc()
	// When a non-self-reactive widget (or structural scenario switch) mutates itself,
	// refresh ONLY this single module's RevSig rather than rebuilding the whole View.
	if !selfReactive && modSt.RevSig != nil {
		modSt.RevSig.Set(modSt.RevSig.Peek() + 1)
	}
	// If a container/group/parameter source module changed, refresh downstream non-editing modules.
	if modKind == "plate" || modKind == "group_table" || modKind == "param_table" {
		for otherID, ost := range v.inlineModStates {
			if otherID == moduleID || ost == nil || !ost.Mounted || ost.LocalEditGuard || ost.RevSig == nil {
				continue
			}
			ost.RevSig.Set(ost.RevSig.Peek() + 1)
		}
	}
	return true
}

// emitModuleSelfEdit persists an edit originating from a self-reactive widget (e.g. vizui
// calculators/forms with internal Signal state) while suppressing self-echo subtree rebuilds
// so input focus, caret position, and IME preedit remain 100% intact (FS-2026-005 §3.1).
func (v *View) emitModuleSelfEdit(moduleID string, props map[string]any) {
	v.emitModuleEditInternal(moduleID, props, true)
}

func (v *View) emitAnyModuleEdit(moduleID string, props map[string]any) {
	v.emitModuleEditInternal(moduleID, props, false)
}

func (v *View) emitModuleEditInternal(moduleID string, props map[string]any, selfReactive bool) {
	// Structural switches (mode/kind/format) always need this module's RevSig refreshed.
	if selfReactive {
		if _, hasMode := props["mode"]; hasMode {
			selfReactive = false
		} else if _, hasKind := props["kind"]; hasKind {
			selfReactive = false
		} else if _, hasFmt := props["format"]; hasFmt {
			selfReactive = false
		}
	}
	if v.StepID != "" && v.OnUpdateStepBlock != nil {
		v.OnUpdateStepBlock(v.StepID, moduleID, props)
		v.invalidate()
		return
	}
	if v.OnUpdateModule != nil {
		v.OnUpdateModule(moduleID, props)
		if !v.afterInlineModuleMutation(moduleID, selfReactive) {
			v.invalidate()
		}
		return
	}
	if v.Doc == nil || !v.Can(PermDocumentEdit) {
		return
	}
	if v.DocEngine() != nil {
		_, txErr := v.ApplySemanticTx(docengine.TxRequest{
			Author:    "human",
			Mode:      v.docEngineMode(),
			PinPolicy: docengine.PolicySkipPinned,
			Commands: []docengine.TxCommand{
				docengine.UpdateModuleCmd{
					ModuleID: moduleID,
					Patch:    props,
				},
			},
		})
		if txErr == nil {
			v.afterInlineModuleMutation(moduleID, selfReactive)
			return
		}
		var sealErr *docengine.ErrSealedDesign
		var modeErr *docengine.ErrModeLabShield
		var pinErr *docengine.ErrPinnedWellConflict
		var revErr *docengine.ErrRevConflict
		if errors.As(txErr, &sealErr) || errors.As(txErr, &modeErr) || errors.As(txErr, &pinErr) || errors.As(txErr, &revErr) {
			v.PlateSampleError = txErr.Error()
			v.invalidate()
			return
		}
	}
	source, err := v.Doc.UpdateModule(moduleID, props)
	if err != nil {
		return
	}
	if v.OnChange != nil {
		v.OnChange(source)
	}
	if !v.afterInlineModuleMutation(moduleID, selfReactive) {
		v.invalidate()
	}
}

func (v *View) emitModuleDirectiveEdit(moduleID, dirKey, dirVal string, props map[string]any) {
	if v.StepID != "" && v.OnUpdateStepBlock != nil {
		if len(props) > 0 {
			v.OnUpdateStepBlock(v.StepID, moduleID, props)
			v.invalidate()
		}
		return
	}
	if v.Doc != nil && v.Can(PermDocumentEdit) {
		source, err := v.Doc.UpdateModuleWithDirective(moduleID, dirKey, dirVal, props)
		if err != nil {
			return
		}
		if v.OnChange != nil {
			v.OnChange(source)
		}
		if !v.afterInlineModuleMutation(moduleID, false) {
			v.invalidate()
		}
		return
	}
	if len(props) > 0 {
		v.emitAnyModuleEdit(moduleID, props)
	}
}

func iconButton(icon *ui.SVG, label string, variant components.ButtonVariant) ui.Element {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	btn := components.Button("", variant).Label(label)
	fg := tok.Text
	if variant == components.ButtonPrimary {
		fg = style.Palette.AccentText
	}
	btn.Children(func() {
		ui.Row().Style(style.Gap(float32(tok.Spacing4)), style.Align(style.Center)).Children(func() {
			if icon != nil {
				ui.Icon(icon).Style(style.Width(float32(tok.Spacing12)), style.Height(float32(tok.Spacing12)), style.TextColor(fg))
			}
			ui.Text(label).Style(style.SingleLine(true), style.TextColor(fg))
		})
	})
	return btn
}

var genericPortLabelMap = map[string]string{
	"title":                "标题",
	"name":                 "名称",
	"objective":            "实验目的",
	"role":                 "组别角色",
	"condition":            "处理条件",
	"independent_n":        "生物学重复 n",
	"technical_repeats":    "技术重复",
	"schema_id":            "结构标识",
	"endpoint":             "观测终点",
	"value_kind":           "数据类型",
	"unit":                 "单位",
	"plate_format":         "容器规格",
	"timepoints":           "采样时间点",
	"format":               "孔数规格",
	"topology":             "容器拓扑",
	"stock_concentration":  "母液浓度",
	"storage":              "储存条件",
	"lot":                  "批号",
	"catalog":              "货号",
	"cas":                  "CAS 号",
	"mode":                 "模式",
	"groups":               "孔位分组",
	"samples":              "样本映射",
	"replicates":           "复孔编号",
	"roles":                "孔位角色",
	"factors":              "多维因子",
	"rows":                 "明细行",
	"columns":              "数据列",
	"layout":               "视图布局",
	"container_ref":        "关联容器",
	"plate_ref":            "关联孔板",
	"body":                 "正文内容",
	"src":                  "图片路径",
	"svg":                  "矢量源码",
	"caption":              "图注",
	"duration":             "持续时长",
	"offset":               "时间窗偏移",
	"rounds":               "循环轮数",
	"phases":               "循环阶段",
	"items":                "条目列表",
	"media_hint":           "采集说明",
	"scope":                "附件范围",
	"slots_per_cell":       "每孔采图槽数",
	"target_mass":          "目标上样量",
	"volume_per_unit":      "单份体积",
	"excess_ratio":         "余量比例",
	"dilution_factor":      "稀释倍数",
	"steps_count":          "梯度级数",
	"stock":                "母液浓度",
	"target":               "目标浓度",
	"final_volume":         "终体积",
	"formula":              "计算公式",
	"timepoint":            "时间点",
	"missing_reasons":      "缺失原因枚举",
	"null_allowed":         "允许空值",
	"source_kinds":         "数据来源类型",
	"table_columns":        "表格列定义",
	"method":               "检测方法",
	"group_refs":           "关联分组",
	"protocol_version_id":  "方案版本标识",
	"controls":             "对照设置",
	"timepoint_relation":   "时间点关联",
	"technical_replicates": "技术重复数",
	"control_group_ref":    "对照分组引用",
	"sample_id":            "样本编号",
	"group_ref":            "所属分组",
	"material_refs":        "关联试剂/材料",
	"amount":               "用量/体积",
	"class":                "仪器类别",
	"model":                "型号",
	"capabilities":         "能力清单",
	"constraints":          "使用约束",
	"source":               "来源渠道",
	"pantry_code":          "储藏室短码",
	"steps":                "步骤序列",
	"edges":                "依赖连线",
	"business_order":       "业务顺序",
	"execution":            "执行属性",
	"assay":                "关联检测",
	"path":                 "步骤路径",
	"order":                "排序序号",
	"block_refs":           "共享模块引用",
	"blocks":               "步骤内模块",
	"checks":               "检查项",
	"tasks":                "任务列表",
	"uses":                 "关联资源",
	"experimental_unit":    "实验单元",
	"primary_endpoint":     "主要终点",
	"endpoint_method":      "测定方法",
	"endpoint_unit":        "终点单位",
}

func genericPortLabel(name string) string {
	if lbl, ok := genericPortLabelMap[name]; ok {
		return lbl
	}
	return name
}

type visualFlowSeg struct {
	seg                 DocSegment
	isStepHeader        bool
	isVirtualStepHeader bool
	inStepBody          bool
	stepNode            *StepNode
	stableKey           string
}

// expandSegmentsForStepContainers splits SegmentProse slices at `<step>` blocks,
// legacy heading-step headers, and step-exit boundaries purely for visual container
// grouping so every `<step>` renders with frameless Notion-style toggle chrome and
// ONE continuous native Markdown editor for its entire inner content (never splitting
// line 1 from the body or dropping empty step bodies).
func expandSegmentsForStepContainers(source string, segs []DocSegment, stepTree *StepTree, activeByteOffset int) []visualFlowSeg {
	return expandSegmentsForStepContainersEx(source, segs, stepTree, activeByteOffset, false)
}

func expandSegmentsForStepContainersEx(source string, segs []DocSegment, stepTree *StepTree, activeByteOffset int, singleBufferSteps bool) []visualFlowSeg {
	hasStepContainers := false
	closeTagByStart := map[int]*StepNode{}
	inlineSingleBufSteps := map[string]bool{}
	if stepTree != nil {
		if singleBufferSteps {
			for _, sn := range stepTree.Flat {
				if sn == nil || !sn.IsStepTag || sn.CloseTagStart < sn.OpenTagEnd || sn.CloseTagEnd <= sn.CloseTagStart {
					continue
				}
				// A paired <step>...</step> whose entire span lives inside one SegmentProse
				// stays inside that SINGLE native editor.Buffer (rendered via native editor.Block
				// stand-ins + left step rail overlay, never shattered into disconnected islands).
				for _, seg := range segs {
					if seg.Kind == SegmentProse && sn.LineStart >= seg.Start && sn.CloseTagEnd <= seg.End {
						inlineSingleBufSteps[sn.ID] = true
						break
					}
				}
			}
		}
		for _, sn := range stepTree.Flat {
			if sn == nil || inlineSingleBufSteps[sn.ID] {
				continue
			}
			if sn.SourceKind == "heading" || sn.IsStepTag {
				hasStepContainers = true
			}
			if sn.IsStepTag && sn.CloseTagStart >= sn.OpenTagEnd && sn.CloseTagEnd > sn.CloseTagStart {
				closeTagByStart[sn.CloseTagStart] = sn
			}
		}
	}
	if !hasStepContainers {
		out := make([]visualFlowSeg, len(segs))
		proseOrd := 0
		for i, s := range segs {
			vs := visualFlowSeg{seg: s}
			if s.Kind == SegmentProse && len(inlineSingleBufSteps) > 0 {
				proseOrd++
				vs.stableKey = fmt.Sprintf("prose-flow:root:%d", proseOrd)
			}
			out[i] = vs
		}
		return out
	}

	var out []visualFlowSeg
	chunkCounts := map[string]int{}
	emittedBodyForStep := map[string]bool{}
	nextProseKeyForOwner := func(ownerKey string) string {
		if ownerKey == "" {
			ownerKey = "root"
		}
		chunkCounts[ownerKey]++
		return fmt.Sprintf("prose-flow:%s:%d", ownerKey, chunkCounts[ownerKey])
	}
	nextProseKey := func(startOff int) string {
		ownerKey := "root"
		if ow := StepOwnerAtOffset(stepTree, startOff); ow != nil {
			ownerKey = ow.ID
		}
		return nextProseKeyForOwner(ownerKey)
	}

	for _, seg := range segs {
		if seg.Kind != SegmentProse {
			if ow := StepOwnerAtOffset(stepTree, seg.Start); ow != nil && ow.IsStepTag {
				emittedBodyForStep[ow.ID] = true
			}
			out = append(out, visualFlowSeg{seg: seg})
			continue
		}
		lines := strings.SplitAfter(seg.Text, "\n")
		curStart := seg.Start
		off := seg.Start
		inFence := false
		fenceTicks := 0

		flushProse := func(end int) {
			if end <= curStart {
				return
			}
			txt := source[curStart:end]
			ow := StepOwnerAtOffset(stepTree, curStart)
			inStepTag := ow != nil && ow.IsStepTag && curStart >= ow.OpenTagEnd && end <= ow.CloseTagStart
			if !inStepTag && strings.TrimSpace(txt) == "" && curStart != seg.Start {
				return
			}
			if inStepTag && strings.TrimSpace(txt) == "" && emittedBodyForStep[ow.ID] {
				return
			}
			vseg := visualFlowSeg{
				seg: DocSegment{
					Kind:  SegmentProse,
					Index: seg.Index,
					Start: curStart,
					End:   end,
					Text:  txt,
				},
				stableKey: nextProseKey(curStart),
			}
			if inStepTag {
				vseg.inStepBody = true
				vseg.stepNode = ow
				emittedBodyForStep[ow.ID] = true
			}
			out = append(out, vseg)
		}

		flushStepBodyBeforeClose := func(snClose *StepNode, closeOff int) {
			if snClose == nil {
				flushProse(closeOff)
				return
			}
			start := curStart
			if start < snClose.OpenTagEnd {
				start = snClose.OpenTagEnd
			}
			if start > closeOff {
				start = closeOff
			}
			if closeOff > start || !emittedBodyForStep[snClose.ID] {
				txt := source[start:closeOff]
				if closeOff > start || !emittedBodyForStep[snClose.ID] {
					out = append(out, visualFlowSeg{
						seg: DocSegment{
							Kind:  SegmentProse,
							Index: seg.Index,
							Start: start,
							End:   closeOff,
							Text:  txt,
						},
						inStepBody: true,
						stepNode:   snClose,
						stableKey:  nextProseKeyForOwner(snClose.ID),
					})
					emittedBodyForStep[snClose.ID] = true
				}
			}
		}

		for li := 0; li < len(lines); li++ {
			rawLine := lines[li]
			lineEnd := off + len(rawLine)
			lineText := strings.TrimRight(rawLine, "\r\n")
			trimmed := strings.TrimSpace(lineText)

			if !inFence {
				if ticks := countLeadingBackticks(trimmed); ticks >= 3 {
					inFence = true
					fenceTicks = ticks
					off = lineEnd
					continue
				}
				// Closing `</step>` line of a multi-line `<step>` block -> flush continuous inner prose and hide tag line.
				if snClose := closeTagByStart[off]; snClose != nil {
					flushStepBodyBeforeClose(snClose, off)
					curStart = lineEnd
					off = lineEnd
					continue
				}
				if sn := stepTree.ByLineStart[off]; sn != nil && sn.IsStepTag && !inlineSingleBufSteps[sn.ID] {
					flushProse(off)
					// Single-line `<step ...>inner</step>`: non-text toggle chrome + single continuous editor over inner slice.
					if sn.CloseTagEnd <= lineEnd && sn.OpenTagEnd <= sn.CloseTagStart && sn.CloseTagStart <= len(source) {
						out = append(out, visualFlowSeg{
							seg: DocSegment{
								Kind:  SegmentProse,
								Index: seg.Index,
								Start: sn.OpenTagEnd,
								End:   sn.OpenTagEnd,
								Text:  "",
							},
							isStepHeader:        true,
							isVirtualStepHeader: true,
							stepNode:            sn,
							stableKey:           "step-hdr:" + sn.ID,
						})
						out = append(out, visualFlowSeg{
							seg: DocSegment{
								Kind:  SegmentProse,
								Index: seg.Index,
								Start: sn.OpenTagEnd,
								End:   sn.CloseTagStart,
								Text:  source[sn.OpenTagEnd:sn.CloseTagStart],
							},
							inStepBody: true,
							stepNode:   sn,
							stableKey:  nextProseKeyForOwner(sn.ID),
						})
						emittedBodyForStep[sn.ID] = true
						curStart = lineEnd
						off = lineEnd
						continue
					}
					// Multi-line `<step ...>\n...\n</step>`: emit lightweight Notion-style toggle chrome marker
					// without stealing line 1 — the entire inner Markdown stays one continuous live editor.
					out = append(out, visualFlowSeg{
						seg: DocSegment{
							Kind:  SegmentProse,
							Index: seg.Index,
							Start: lineEnd,
							End:   lineEnd,
							Text:  "",
						},
						isStepHeader:        true,
						isVirtualStepHeader: true,
						stepNode:            sn,
						stableKey:           "step-hdr:" + sn.ID,
					})
					curStart = lineEnd
					off = lineEnd
					continue
				}
				if sn := stepTree.ByLineStart[off]; sn != nil && sn.SourceKind == "heading" {
					flushProse(off)
					out = append(out, visualFlowSeg{
						seg: DocSegment{
							Kind:  SegmentProse,
							Index: seg.Index,
							Start: off,
							End:   lineEnd,
							Text:  rawLine,
						},
						isStepHeader: true,
						stepNode:     sn,
						stableKey:    "step-hdr:" + sn.ID,
					})
					curStart = lineEnd
					off = lineEnd
					continue
				}
				isActiveLine := activeByteOffset >= 0 && activeByteOffset >= off && activeByteOffset <= lineEnd
				if strings.HasSuffix(rawLine, "\n") && activeByteOffset == lineEnd {
					isActiveLine = false
				}
				if !isActiveLine && (rePlainHeadingLine.MatchString(lineText) || reThematicBreakLine.MatchString(lineText)) && off > curStart {
					// Exit any open legacy heading step scope cleanly BEFORE a plain heading or `---` divider
					// (never exit an explicit paired `<step>...</step>` block before its `</step>` tag).
					if ow := StepOwnerAtOffset(stepTree, curStart); ow != nil && !ow.IsStepTag {
						flushProse(off)
						curStart = off
					}
				}
			} else {
				if isClosingBacktickFence(trimmed, fenceTicks) {
					inFence = false
					fenceTicks = 0
				}
			}
			off = lineEnd
		}
		flushProse(seg.End)
	}
	return out
}

// ToggleMobileInlineFootnote smoothly expands/collapses an inline Tufte note card directly below the prose block.
func (v *View) ToggleMobileInlineFootnote(id string) {
	if v == nil || id == "" {
		return
	}
	if v.mobileExpandedFootnotes == nil {
		v.mobileExpandedFootnotes = map[string]bool{}
	}
	v.mobileExpandedFootnotes[id] = !v.mobileExpandedFootnotes[id]
	v.invalidate()
}

// MobileInlineFootnoteExpanded reports whether the inline mobile Tufte note is expanded.
func (v *View) MobileInlineFootnoteExpanded(id string) bool {
	if v == nil || id == "" || v.mobileExpandedFootnotes == nil {
		return false
	}
	return v.mobileExpandedFootnotes[id]
}

// OpenMobileFootnoteSheet opens the keyboard-docked minimalist footnote composer.
func (v *View) OpenMobileFootnoteSheet(id string) {
	if v == nil || id == "" {
		return
	}
	if v.footnoteDrafts != nil {
		delete(v.footnoteDrafts, id)
	}
	v.mobileFootnoteSheetID = id
	v.mobileFootnoteSheetOpen = true
	v.openFootnotePopoverID = ""
	if !v.ReadOnly {
		v.editingFootnoteID = id
		v.footnoteFocusPending = id
	}
	v.invalidate()
}

// CloseMobileFootnoteSheet commits any pending edit (when commit is true) and closes the sheet.
func (v *View) CloseMobileFootnoteSheet(commit bool) {
	if v == nil {
		return
	}
	id := v.mobileFootnoteSheetID
	if commit && id != "" && !v.ReadOnly && v.footnoteDrafts != nil {
		if d, ok := v.footnoteDrafts[id]; ok && d != nil {
			v.commitFootnoteBody(id, *d)
		}
	}
	v.mobileFootnoteSheetOpen = false
	v.mobileFootnoteSheetID = ""
	v.openFootnotePopoverID = ""
	if v.editingFootnoteID == id {
		v.editingFootnoteID = ""
	}
	v.invalidate()
}

// MobileFootnoteSheetOpen reports whether the mobile footnote bottom Sheet is currently open.
func (v *View) MobileFootnoteSheetOpen() bool {
	return v != nil && v.mobileFootnoteSheetOpen
}

// MobileFootnoteSheetID returns the footnote ID currently displayed in the mobile bottom Sheet.
func (v *View) MobileFootnoteSheetID() string {
	if v == nil {
		return ""
	}
	return v.mobileFootnoteSheetID
}

// ActiveMobileSheetKind reports which mobile bottom Sheet is open ("footnote", "slash", "mention", "nl", or "").
func (v *View) ActiveMobileSheetKind() string {
	if v == nil || !v.MobileCompact {
		return ""
	}
	if v.mobileFootnoteSheetOpen {
		return "footnote"
	}
	if v.mobilePickerOpen {
		if v.mobilePickerMode == "mention" {
			return "mention"
		}
		return "slash"
	}
	if v.mobileNLSheetOpen {
		return "nl"
	}
	if v.ExpandedPlate != "" {
		return "plate"
	}
	return ""
}

// DismissActiveMobileSheet closes whichever mobile bottom Sheet is open (for back/Escape handling).
func (v *View) DismissActiveMobileSheet() bool {
	switch v.ActiveMobileSheetKind() {
	case "footnote":
		v.CloseMobileFootnoteSheet(true)
		return true
	case "slash", "mention":
		v.mobilePickerOpen = false
		return true
	case "nl":
		v.mobileNLSheetOpen = false
		v.nlHover = nil
		v.AltHoverPreviewQuery = ""
		return true
	case "plate":
		if openPtr := v.ensureWidgetBoolInit("mob-plate-exp:"+v.ExpandedPlate, false); openPtr != nil {
			*openPtr = false
		}
		v.ExpandedPlate = ""
		v.ExpandedWells = nil
		return true
	default:
		return false
	}
}

func (v *View) renderMobileSheets(tok theme.Tokens) {
	if v == nil {
		return
	}
	v.renderMobileFootnoteSheet(tok)
	v.renderMobilePickerSheet(tok)
	v.renderMobileNLSheetOverlay(tok)
}

func (v *View) renderMobileFootnoteSheet(tok theme.Tokens) {
	c := ui.Current()
	if v == nil {
		return
	}
	if !v.MobileCompact {
		v.mobileFootnoteSheetOpen = false
		return
	}
	// Promote any footnote popover trigger (e.g. from InsertFootnoteAtActiveCursor) into the composer card.
	if !v.ShowRightSidenotes && v.openFootnotePopoverID != "" {
		v.mobileFootnoteSheetID = v.openFootnotePopoverID
		v.mobileFootnoteSheetOpen = true
		v.openFootnotePopoverID = ""
	}
	if v.mobileFootnoteSheetOpen && (v.Doc == nil || v.mobileFootnoteSheetID == "") {
		v.mobileFootnoteSheetOpen = false
	}
	var fnEntry *FootnoteEntry
	if v.mobileFootnoteSheetOpen && v.Doc != nil {
		if fnDoc := v.parsedFootnotes(); fnDoc != nil {
			fnEntry = fnDoc.ByID[v.mobileFootnoteSheetID]
		}
		if fnEntry == nil {
			v.mobileFootnoteSheetOpen = false
			v.mobileFootnoteSheetID = ""
		}
	}
	if !v.mobileFootnoteSheetOpen || fnEntry == nil {
		return
	}

	fn := *fnEntry
	editable := !v.ReadOnly && v.Can(PermDocumentEdit)
	if v.footnoteCollapsed == nil {
		v.footnoteCollapsed = map[string]bool{}
	}

	ui.Overlay(func() {
		maxCardH := func() float32 {
			safe := c.SafeArea().Get()
			winH := c.Size().Get().Height
			if winH <= 0 {
				winH = 844
			}
			return max(float32(tok.Spacing48)*3.8, winH-safe.Top-safe.Bottom-float32(tok.Spacing32))
		}

		scrim := ui.Box().Key("mb-fn-composer-scrim").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.Scrim), theme.MobileOverlayFadeTransition())
		scrim.OnClick(func() {
			v.CloseMobileFootnoteSheet(true)
			v.invalidate()
		})
		scrim.OverlayShortcut(0, ui.KeyEscape, func() {
			v.CloseMobileFootnoteSheet(true)
			v.invalidate()
		})

		// Minimalist Linear/Apple-Notes keyboard-docked floating composer card strictly above safeBottom (IME).
		card := ui.Column().Key("fn-mobile-sheet:"+fn.ID).Style(
			style.Position(style.Absolute),
			style.Left(func() float32 { return c.SafeArea().Get().Left + float32(tok.Spacing12) }),
			style.Right(func() float32 { return c.SafeArea().Get().Right + float32(tok.Spacing12) }),
			style.Bottom(func() float32 { return c.SafeArea().Get().Bottom + float32(tok.Spacing8) }),
			style.MaxHeight(maxCardH),
			style.Radius(float32(tok.DialogRadius)),
			style.Background(tok.Surface),
			style.BorderWidth(1),
			style.BorderColor(tok.Border),
			style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 28, Spread: 0, Color: tok.ShadowColor}),
			style.Overflow(style.Clip),
			theme.MobileComposerCardTransition(),
		)

		card.OnClick(func() {})
		card.Children(func() {
			// Single ultra-clean top bar: Cancel | Title | Delete + Save (zero boxed buttons)
			ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing16)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				cancelBtn := ui.ButtonBase().Key("fn-ms-done:"+fn.ID).
					Style(style.MinHeight(float32(tok.Spacing32)+float32(tok.Spacing4)), style.Padding(0, float32(tok.Spacing4)), style.Align(style.Center), style.Justify(style.Center)).Label("关闭批注编辑器")
				cancelBtn.Children(func() {
					ui.Text("取消").Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.TextMuted), style.SingleLine(true))
				})
				cancelBtn.OnClick(func() {
					v.CloseMobileFootnoteSheet(true)
					mygo.Haptics.Light()
					v.invalidate()
				})

				ui.Spacer()
				ui.Textf("批注 %d", fn.Number).
					Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true))
				ui.Spacer()

				if editable {
					delBtn := ui.ButtonBase().Key("fn-ms-del:"+fn.ID).
						Style(style.Width(float32(tok.Spacing32)+float32(tok.Spacing4)), style.Height(float32(tok.Spacing32)+float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Align(style.Center), style.Justify(style.Center)).Label("删除批注")
					delBtn.Children(func() {
						ui.Icon(lucide.Trash()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.DangerText))
					})
					delBtn.OnClick(func() {
						v.deleteFootnoteByID(fn.ID)
						v.CloseMobileFootnoteSheet(false)
						mygo.Haptics.Warning()
						v.invalidate()
					})

					draft := v.ensureFootnoteDraft(fn.ID, fn.Body)
					saveBtn := ui.ButtonBase().Key("fn-ms-save:"+fn.ID).
						Style(style.MinHeight(float32(tok.Spacing32)+float32(tok.Spacing4)), style.Padding(0, float32(tok.Spacing4)), style.Align(style.Center), style.Justify(style.Center)).Label("保存批注")
					saveBtn.Children(func() {
						ui.Text("保存").Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.SingleLine(true))
					})
					saveBtn.OnClick(func() {
						v.commitFootnoteBody(fn.ID, *draft)
						v.CloseMobileFootnoteSheet(false)
						mygo.Haptics.Success()
						v.invalidate()
					})
				}
			})

			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

			if editable {
				draft := v.ensureFootnoteDraft(fn.ID, fn.Body)
				draftSig := stringSignalFromPtr(v, "fn-ms-draft:"+fn.ID, draft)
				ti := ui.TextAreaBase(draftSig).Placeholder("输入操作注意事项、试剂配制提示或踩坑提醒…")
				ti.Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)*2), style.MaxHeight(func() float32 {
					return max(float32(tok.Spacing48)*2.5, maxCardH()-float32(tok.Spacing48)-float32(tok.Spacing16))
				}), style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Background(tok.Surface))

				if v.footnoteFocusPending == fn.ID {
					ti.AutoFocus()
					v.footnoteFocusPending = ""
				}
				ti.OnShortcut(ui.Cmd, ui.KeyEnter, func() {
					v.commitFootnoteBody(fn.ID, draftSig.Peek())
					v.CloseMobileFootnoteSheet(false)
					mygo.Haptics.Success()
					v.invalidate()
				})
			} else {
				ui.ScrollView().Key("fn-ms-ro:"+fn.ID).Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16))).Children(func() {
						ui.Text(firstNonEmpty(strings.TrimSpace(fn.Body), "暂无批注内容")).
							Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text))
					})
				})
			}
		})
	})
}

func (v *View) targetWritableLiveEntry() (string, *liveEditorEntry) {
	if v == nil || v.liveEditors == nil {
		return "", nil
	}
	if key := v.activeWritableLiveKey(); key != "" {
		if ent := v.liveEditors[key]; ent != nil && ent.state != nil && ent.state.Buffer != nil && !ent.state.ReadOnly {
			return key, ent
		}
	}
	for k, ent := range v.liveEditors {
		if ent != nil && ent.state != nil && ent.state.Buffer != nil && !ent.state.ReadOnly {
			return k, ent
		}
	}
	return "", nil
}

func (v *View) commitLiveEditorEntry(key string, ent *liveEditorEntry) {
	if v == nil || ent == nil || ent.state == nil || ent.state.Buffer == nil {
		return
	}
	curBuf := strings.ReplaceAll(ent.state.Buffer.String(), "\r\n", "\n")
	if curBuf == ent.syncedText {
		return
	}
	prevLen := len(ent.syncedText)
	ent.syncedText = curBuf
	ent.lastVersion = 0
	if ent.onCommit != nil {
		ent.lastOwnedSource = ent.onCommit(curBuf)
		return
	}
	if v.Doc != nil && v.OnChange != nil && ent.docOffset >= 0 && ent.docOffset+prevLen <= len(v.Doc.Source) {
		if nextSrc, err := ReplaceByteRange(v.Doc.Source, ent.docOffset, ent.docOffset+prevLen, curBuf); err == nil {
			ent.lastOwnedSource = nextSrc
			v.OnChange(nextSrc)
		}
	}
}

// SetTestLiveEditor registers a writable liveEditorEntry in tests without requiring a GPU window.
func (v *View) SetTestLiveEditor(key, text string, docOffset, cursor int, onCommit func(nextText string) string) *editor.State {
	if v.liveEditors == nil {
		v.liveEditors = map[string]*liveEditorEntry{}
	}
	norm := strings.ReplaceAll(text, "\r\n", "\n")
	st := &editor.State{Buffer: editor.NewBuffer(norm)}
	if cursor < 0 {
		cursor = 0
	}
	if cursor > len(norm) {
		cursor = len(norm)
	}
	st.Select(cursor, cursor)
	v.liveEditors[key] = &liveEditorEntry{
		state:             st,
		syncedText:        norm,
		lastActiveLn:      -1,
		toolbarSlashStart: -1,
		docOffset:         docOffset,
		onCommit:          onCommit,
	}
	v.lastFocusedLiveKey = key
	return st
}

// DispatchMobileAction dispatches one of the 15 mobile toolbar actions onto the active
// AsterDoc view/editor state so experiment_page.go can wire shell toolbar taps cleanly.
func (v *View) DispatchMobileAction(action string) bool {
	if v == nil {
		return false
	}
	if strings.HasPrefix(action, "symbol:") {
		if v.LabMode || v.ReadOnly {
			return false
		}
		sym := strings.TrimPrefix(action, "symbol:")
		if sym == "" {
			return false
		}
		key, ent := v.targetWritableLiveEntry()
		if ent == nil || ent.state == nil || ent.state.Buffer == nil {
			return false
		}
		st := ent.state
		v.lastFocusedLiveKey = key
		full := st.Buffer.String()
		sel := st.Selection()
		a, b := sel.Start(), sel.End()
		if a > b {
			a, b = b, a
		}
		a = min(max(0, a), len(full))
		b = min(max(0, b), len(full))
		st.Buffer.Edit(editor.Edit{Start: a, End: b, Text: sym})
		st.Select(a+len(sym), a+len(sym))
		v.commitLiveEditorEntry(key, ent)
		if v.MobileCompact {
			mygo.Haptics.Selection()
		}
		return true
	}
	switch action {
	case "add_footnote":
		if v.ReadOnly || v.Doc == nil {
			return false
		}
		if key, ent := v.targetWritableLiveEntry(); key != "" && ent != nil {
			curBuf := strings.ReplaceAll(ent.state.Buffer.String(), "\r\n", "\n")
			localOff := min(max(0, ent.state.Cursor()), len(curBuf))
			globalOff := min(max(0, ent.docOffset+localOff), len(v.Doc.Source))
			if id, ok := FindFootnoteRefAtOffset(v.Doc.Source, globalOff); ok {
				if v.MobileCompact {
					v.OpenMobileFootnoteSheet(id)
					mygo.Haptics.Light()
				} else {
					v.editingFootnoteID = id
					v.footnoteFocusPending = id
					if !v.ShowRightSidenotes {
						v.openFootnotePopoverID = id
					}
				}
				return true
			}
		}
		v.InsertFootnoteAtActiveCursor()
		if v.MobileCompact && v.editingFootnoteID != "" {
			v.OpenMobileFootnoteSheet(v.editingFootnoteID)
			mygo.Haptics.Light()
		}
		return v.editingFootnoteID != ""

	case "trigger_mention":
		if v.LabMode || v.ReadOnly {
			return false
		}
		if v.MobileCompact {
			v.OpenMobilePickerSheet("mention")
			return true
		}
		if key, ent := v.targetWritableLiveEntry(); key != "" && ent != nil {
			st := ent.state
			cur := st.Cursor()
			st.Buffer.Edit(editor.Edit{Start: cur, End: cur, Text: "@"})
			st.Select(cur+1, cur+1)
			v.commitLiveEditorEntry(key, ent)
			st.ShowCompletions(cur, v.buildRelationTargetCompletions(false))
			return true
		}
		return false

	case "trigger_slash":
		if v.LabMode || v.ReadOnly {
			return false
		}
		if v.MobileCompact {
			v.OpenMobilePickerSheet("slash")
			return true
		}
		v.TriggerSlashFromToolbar()
		return true

	case "trigger_nl":
		if v.LabMode || v.ReadOnly || v.Doc == nil {
			return false
		}
		return v.OpenMobileNLSheet()

	case "format_heading":
		if v.LabMode || v.ReadOnly {
			return false
		}
		key, ent := v.targetWritableLiveEntry()
		if ent == nil {
			return false
		}
		v.lastFocusedLiveKey = key
		v.applyMarkdownLineTransform(cycleMarkdownHeading)
		v.commitLiveEditorEntry(key, ent)
		if v.MobileCompact {
			mygo.Haptics.Selection()
		}
		return true

	case "format_heading_1", "format_heading_2", "format_heading_3":
		if v.LabMode || v.ReadOnly {
			return false
		}
		level := 1
		if action == "format_heading_2" {
			level = 2
		} else if action == "format_heading_3" {
			level = 3
		}
		key, ent := v.targetWritableLiveEntry()
		if ent == nil {
			return false
		}
		v.lastFocusedLiveKey = key
		v.applyMarkdownLineTransform(setMarkdownHeadingLevel(level))
		v.commitLiveEditorEntry(key, ent)
		if v.MobileCompact {
			mygo.Haptics.Selection()
		}
		return true

	case "format_bold":
		if v.LabMode || v.ReadOnly {
			return false
		}
		key, ent := v.targetWritableLiveEntry()
		if ent == nil {
			return false
		}
		v.lastFocusedLiveKey = key
		v.applyMarkdownInlineWrap("**", "**")
		v.commitLiveEditorEntry(key, ent)
		if v.MobileCompact {
			mygo.Haptics.Selection()
		}
		return true

	case "format_italic":
		if v.LabMode || v.ReadOnly {
			return false
		}
		key, ent := v.targetWritableLiveEntry()
		if ent == nil {
			return false
		}
		v.lastFocusedLiveKey = key
		v.applyMarkdownInlineWrap("*", "*")
		v.commitLiveEditorEntry(key, ent)
		if v.MobileCompact {
			mygo.Haptics.Selection()
		}
		return true

	case "format_quote":
		if v.LabMode || v.ReadOnly {
			return false
		}
		key, ent := v.targetWritableLiveEntry()
		if ent == nil {
			return false
		}
		v.lastFocusedLiveKey = key
		v.applyMarkdownLineTransform(func(line string) string {
			return toggleMarkdownPrefix(line, "> ")
		})
		v.commitLiveEditorEntry(key, ent)
		if v.MobileCompact {
			mygo.Haptics.Selection()
		}
		return true

	case "open_component_browser":
		if v.LabMode || v.ReadOnly {
			return false
		}
		v.ComponentBrowserOpen = true
		if v.MobileCompact {
			mygo.Haptics.Selection()
		}
		v.invalidate()
		return true

	case "format_checklist":
		if v.LabMode || v.ReadOnly {
			return false
		}
		key, ent := v.targetWritableLiveEntry()
		if ent == nil {
			return false
		}
		v.lastFocusedLiveKey = key
		v.applyMarkdownLineTransform(func(line string) string {
			return toggleMarkdownPrefix(line, "- [ ] ")
		})
		v.commitLiveEditorEntry(key, ent)
		if v.MobileCompact {
			mygo.Haptics.Selection()
		}
		return true

	case "format_bullet":
		if v.LabMode || v.ReadOnly {
			return false
		}
		key, ent := v.targetWritableLiveEntry()
		if ent == nil {
			return false
		}
		v.lastFocusedLiveKey = key
		v.applyMarkdownLineTransform(func(line string) string {
			return toggleMarkdownPrefix(line, "- ")
		})
		v.commitLiveEditorEntry(key, ent)
		if v.MobileCompact {
			mygo.Haptics.Selection()
		}
		return true

	case "indent":
		if v.LabMode || v.ReadOnly {
			return false
		}
		key, ent := v.targetWritableLiveEntry()
		if ent == nil {
			return false
		}
		if !indentLiveEditorLines(ent.state) {
			return false
		}
		v.commitLiveEditorEntry(key, ent)
		if v.MobileCompact {
			mygo.Haptics.Selection()
		}
		return true

	case "outdent":
		if v.LabMode || v.ReadOnly {
			return false
		}
		key, ent := v.targetWritableLiveEntry()
		if ent == nil {
			return false
		}
		if !outdentLiveEditorLines(ent.state) {
			return false
		}
		v.commitLiveEditorEntry(key, ent)
		if v.MobileCompact {
			mygo.Haptics.Selection()
		}
		return true

	case "cursor_left":
		_, ent := v.targetWritableLiveEntry()
		if ent == nil {
			return false
		}
		moved := moveLiveEditorCursorRune(ent.state, -1)
		if moved && v.MobileCompact {
			mygo.Haptics.Selection()
		}
		return moved

	case "cursor_right":
		_, ent := v.targetWritableLiveEntry()
		if ent == nil {
			return false
		}
		moved := moveLiveEditorCursorRune(ent.state, +1)
		if moved && v.MobileCompact {
			mygo.Haptics.Selection()
		}
		return moved

	case "move_block_up":
		return v.moveActiveBlock(-1)

	case "move_block_down":
		return v.moveActiveBlock(+1)

	case "fold_block":
		return v.toggleFoldActiveBlock()
	}
	return false
}

func setMarkdownHeadingLevel(level int) func(string) string {
	prefix := strings.Repeat("#", level) + " "
	return func(line string) string {
		trimmed := strings.TrimLeft(line, " \t")
		indent := line[:len(line)-len(trimmed)]
		if strings.HasPrefix(trimmed, prefix) {
			return indent + strings.TrimPrefix(trimmed, prefix)
		}
		for _, old := range []string{"###### ", "##### ", "#### ", "### ", "## ", "# "} {
			if strings.HasPrefix(trimmed, old) {
				trimmed = strings.TrimPrefix(trimmed, old)
				break
			}
		}
		return indent + prefix + trimmed
	}
}

func indentLiveEditorLines(st *editor.State) bool {
	if st == nil || st.Buffer == nil {
		return false
	}
	full := st.Buffer.String()
	cursor := min(max(0, st.Cursor()), len(full))
	lineStart := strings.LastIndexByte(full[:cursor], '\n') + 1
	st.Buffer.Edit(editor.Edit{Start: lineStart, End: lineStart, Text: "  "})
	st.Select(cursor+2, cursor+2)
	return true
}

func outdentLiveEditorLines(st *editor.State) bool {
	if st == nil || st.Buffer == nil {
		return false
	}
	full := st.Buffer.String()
	cursor := min(max(0, st.Cursor()), len(full))
	lineStart := strings.LastIndexByte(full[:cursor], '\n') + 1
	remove := 0
	if lineStart < len(full) && full[lineStart] == '\t' {
		remove = 1
	} else {
		for remove < 2 && lineStart+remove < len(full) && full[lineStart+remove] == ' ' {
			remove++
		}
	}
	if remove == 0 {
		return false
	}
	st.Buffer.Edit(editor.Edit{Start: lineStart, End: lineStart + remove, Text: ""})
	nextCursor := max(lineStart, cursor-remove)
	st.Select(nextCursor, nextCursor)
	return true
}

func moveLiveEditorCursorRune(st *editor.State, dir int) bool {
	if st == nil || st.Buffer == nil || dir == 0 {
		return false
	}
	full := st.Buffer.String()
	cur := min(max(0, st.Cursor()), len(full))
	if dir < 0 {
		if cur <= 0 {
			return false
		}
		prev := cur - 1
		for prev > 0 && (full[prev]&0xC0) == 0x80 {
			prev--
		}
		st.Select(prev, prev)
		st.Run(editor.ScrollCursorCenter)
		return true
	}
	if cur >= len(full) {
		return false
	}
	next := cur + 1
	for next < len(full) && (full[next]&0xC0) == 0x80 {
		next++
	}
	st.Select(next, next)
	st.Run(editor.ScrollCursorCenter)
	return true
}

func swapLineInEditorBuffer(st *editor.State, delta int) bool {
	if st == nil || st.Buffer == nil || delta == 0 {
		return false
	}
	full := strings.ReplaceAll(st.Buffer.String(), "\r\n", "\n")
	lines := strings.Split(full, "\n")
	if len(lines) <= 1 {
		return false
	}
	cur := min(max(0, st.Cursor()), len(full))
	lineIdx := strings.Count(full[:cur], "\n")
	targetIdx := lineIdx + delta
	if targetIdx < 0 || targetIdx >= len(lines) {
		return false
	}
	lineStart := strings.LastIndexByte(full[:cur], '\n') + 1
	col := cur - lineStart

	lines[lineIdx], lines[targetIdx] = lines[targetIdx], lines[lineIdx]
	nextFull := strings.Join(lines, "\n")
	st.Buffer.Edit(editor.Edit{Start: 0, End: len(st.Buffer.String()), Text: nextFull})

	newLineStart := 0
	for i := 0; i < targetIdx; i++ {
		newLineStart += len(lines[i]) + 1
	}
	newCur := newLineStart + min(col, len(lines[targetIdx]))
	st.Select(newCur, newCur)
	return true
}

func (v *View) moveActiveBlock(delta int) bool {
	if v == nil || v.LabMode || v.ReadOnly || v.Doc == nil || delta == 0 {
		return false
	}
	// 1. If a nested step block is targeted via OnMoveStepBlock, delegate cleanly.
	if v.activeStepID != "" && v.activeBlockID != "" && v.OnMoveStepBlock != nil {
		dir := "up"
		if delta > 0 {
			dir = "down"
		}
		v.OnMoveStepBlock(v.activeStepID, v.activeBlockID, dir)
		if v.MobileCompact {
			mygo.Haptics.Selection()
		}
		return true
	}
	// 2. If a live prose editor has multiple lines and can move the current line up/down, swap lines.
	if key, ent := v.targetWritableLiveEntry(); ent != nil {
		if swapLineInEditorBuffer(ent.state, delta) {
			v.commitLiveEditorEntry(key, ent)
			if v.MobileCompact {
				mygo.Haptics.Selection()
			}
			return true
		}
	}
	// 3. Otherwise, move the active top-level module if one is selected.
	if v.activeModuleID != "" && v.OnChange != nil {
		if next, err := MoveTopLevelModuleInSource(v.Doc.Source, v.activeModuleID, delta); err == nil && next != v.Doc.Source {
			v.OnChange(next)
			if v.MobileCompact {
				mygo.Haptics.Selection()
			}
			return true
		}
	}
	return false
}

func (v *View) toggleFoldActiveBlock() bool {
	if v == nil || v.Doc == nil {
		return false
	}
	if v.stepCollapsed == nil {
		v.stepCollapsed = map[string]bool{}
	}
	if key, ent := v.targetWritableLiveEntry(); key != "" && ent != nil {
		cur := min(max(0, ent.state.Cursor()), len(ent.state.Buffer.String()))
		globalOff := ent.docOffset + cur
		if stTree := ParseStepTree(v.Doc.Source, v.Doc); stTree != nil {
			if owner := StepOwnerAtOffset(stTree, globalOff); owner != nil {
				v.stepCollapsed[owner.ID] = !v.stepCollapsed[owner.ID]
				v.markManualStepCollapse()
				if v.MobileCompact {
					mygo.Haptics.Selection()
				}
				return true
			}
		}
		ent.state.Run(editor.ToggleFold)
		if v.MobileCompact {
			mygo.Haptics.Selection()
		}
		return true
	}
	targetStep := v.activeStepID
	if targetStep == "" && v.activeModuleID != "" {
		if m := findModuleByID(v.Doc, v.activeModuleID); m != nil && m.Kind == "step" {
			targetStep = m.ID
		}
	}
	if targetStep == "" {
		for _, m := range v.Doc.Modules {
			if m.Kind == "step" {
				targetStep = m.ID
				break
			}
		}
		if targetStep == "" {
			if stTree := ParseStepTree(v.Doc.Source, v.Doc); stTree != nil && len(stTree.Flat) > 0 {
				targetStep = stTree.Flat[0].ID
			}
		}
	}
	if targetStep != "" {
		v.stepCollapsed[targetStep] = !v.stepCollapsed[targetStep]
		v.markManualStepCollapse()
		if v.MobileCompact {
			mygo.Haptics.Selection()
		}
		return true
	}
	return false
}

type proseParagraphChunk struct {
	start int
	end   int
}

// splitProseFootnoteChunks splits a multi-paragraph prose span right after any paragraph
// that contains an inline `[^id]` reference, keeping byte offsets exact in src so mobile
// Tufte inline footnotes unfold immediately under their own paragraph instead of far below.
func splitProseFootnoteChunks(src string, baseStart, baseEnd int) []proseParagraphChunk {
	if baseEnd <= baseStart {
		return nil
	}
	sub := src[baseStart:baseEnd]
	var chunks []proseParagraphChunk
	chunkStart := 0
	pos := 0
	for pos < len(sub) {
		relBreak := strings.Index(sub[pos:], "\n\n")
		if relBreak < 0 {
			break
		}
		paraEnd := pos + relBreak
		segText := sub[chunkStart:paraEnd]
		nextStart := paraEnd + 2
		for nextStart < len(sub) && sub[nextStart] == '\n' {
			nextStart++
		}
		if reMDFootnoteRef.MatchString(segText) && nextStart < len(sub) {
			chunks = append(chunks, proseParagraphChunk{
				start: baseStart + chunkStart,
				end:   baseStart + paraEnd,
			})
			chunkStart = nextStart
		}
		pos = nextStart
	}
	if chunkStart < len(sub) || len(chunks) == 0 {
		chunks = append(chunks, proseParagraphChunk{
			start: baseStart + chunkStart,
			end:   baseEnd,
		})
	}
	return chunks
}
