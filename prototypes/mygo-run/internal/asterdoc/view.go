package asterdoc

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/mobile"
	"github.com/LLLin000/asterui/components"
	"github.com/LLLin000/asterui/icons/lucide"

	"asterlab-mygo-prototype/internal/protocol"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	plateui "asterlab-mygo-prototype/internal/uikit/plate"
)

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
	OnPickFigureFile     func(stepID, blockID string)
	StepID               string
	BaseDir              string
	currentModuleID      string
	currentModuleKind    string
	currentModuleSchema  int
	currentModuleData    map[string]any
	isExportRender       bool
	titleEditID          string
	titleEditBuf         string
	// Run-mode interactive execution callbacks & state (nil-safe in read-only views).
	OnRecordActualParam  func(stepID, blockID, key, value, unit string)
	OnToggleCheck        func(stepID, checkID string, checked bool)
	OnRuleSkip           func(stepID, checkID, rule string)
	OnTimerAction        func(stepID, blockID, action string)
	OnSubmitTableReadout func(stepID, blockID string, payload map[string]any) error
	OnExcludeSample      func(sampleID, status string)
	OnLinkAsset          func(stepID, blockID, wellID string)
	OnOpenExternalAsset  func(asset AssetThumb)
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
	OnExecuteSlash          func(item SlashCommandItem, stepID string, insertOffset int)
	OnAttachPhotoToWell     func(plateID string, wells []string)
	OnDuplicateBlock        func(stepID, blockID string)
	OnImportAssetBytes      func(data []byte, origName string) (string, error)
	OnPickAttachmentFile    func(stepID, blockID string)
	OnPickAttachmentForWell func(stepID, blockID, wellID string)
	OnAttachFilesForWell    func(stepID, blockID, wellID string, paths []string)
	OnSavePlateExport       func(defaultName, format string, data []byte) error
	OnImportPlateMatrixFile func(targetTableID string)
	OnExportTidyCSV         func(onlyTableID string)
	OnCopyImage             func(pngBytes []byte) error
	OnLocatePantryCode      func(code string)
	OnSlashInsert           func(stepID string, afterIndex int, block map[string]any)
	OnAppendStepObservation func(stepID, kind, content string)
	OnSetStepStatus         func(stepID string, status StepStatus)
	PantryLocationMap       map[string]string // reagent code/name -> human box/slot location
	HideStepHeader          bool
	stepCollapsed           map[string]bool
	docZoomInit             bool
	docZoomTab              int // 0=概览, 1=聚焦, 2=全文
	activeFocusStepID       string
	timelineOpen            bool
	timelinePinIdx          int
	timelinePinInit         bool
	timelineTargetMin       int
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
	pendingInjectSlash      bool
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
	plateInputDrafts    map[string]*string
	plateFillMode       map[string]int // 0=单值, 1=平铺列表, 2=等比序列
	plateSerialStart    map[string]*string
	plateSerialUnit     map[string]*string
	plateSerialFactor   map[string]*string
	plateSerialDir      map[string]*string // "row" | "col"
	plateAddLayerOpen   map[string]bool
	plateAddLayerName   map[string]*string
	overlayPlateState   plateui.InteractionState
	openColPopover      string // "<moduleID>:<colKey>"
	openFigSVGEdit      string
	gridPointerDown     bool
	gridPointerStart    ui.Point
	gridDragging        bool
	gridAdditive        bool
	gridSuppressClick   bool
	gridStart           ui.Point
	gridLast            ui.Point
	gridBase            []string

	ShowRightSidenotes    bool
	SidenoteWidth         float32
	docRootTopY           float32
	footnoteAnchorY       map[string]float32
	footnoteNoteH         map[string]float32
	footnoteCollapsed     map[string]bool
	pillHoveredFNID       string
	railHoveredFNID       string
	editingFootnoteID     string
	openFootnotePopoverID string
	footnoteDrafts        map[string]*string
	footnoteFocusPending  string
	calloutFolded         map[string]bool
	calloutFoldGen        uint64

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
	host                     kit.ViewHost
	signals                  *kit.SignalPool
	inHostRender             bool
}

func (v *View) ensureUI() (*kit.ViewHost, *kit.SignalPool) {
	if v.signals == nil {
		v.signals = kit.NewSignalPool()
	}
	return &v.host, v.signals
}

func (v *View) invalidate() {
	if v == nil {
		return
	}
	v.host.Invalidate()
	if v.OnAsyncInvalidate != nil {
		v.OnAsyncInvalidate()
	}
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

// SetPlateSelection sets the selected well IDs for plateID in Design/Tools hosts.
func (v *View) SetPlateSelection(plateID string, wells []string) {
	if v.plateSelections == nil {
		v.plateSelections = map[string][]string{}
	}
	cp := append([]string(nil), wells...)
	sort.Strings(cp)
	v.plateSelections[plateID] = cp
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
	protocol.RenderMarkdownWith(v.Doc.Source, v.codeBlock)
	v.plateOverlay()
	tok := theme.GetTokens(c.Theme())
	v.renderMobileSheets(tok)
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
	modByID := make(map[string]*Module, len(v.Doc.Modules))
	for i := range v.Doc.Modules {
		modByID[v.Doc.Modules[i].ID] = &v.Doc.Modules[i]
	}
	if v.ScrollToStepID != "" && stepTree != nil {
		expandStepPath(v, stepTree, v.ScrollToStepID)
	}

	// Partition Prose segments at step-header / step-exit boundaries ONLY when the document
	// uses heading steps, so each STEP and Sub-step renders inside a TRUE continuous nested
	// layout container with unbroken guide rails and strictly aligned indented components!
	visualSegs := expandSegmentsForStepContainers(src, segs, stepTree, stepExcludeOff)
	fnDoc := v.parsedFootnotes()
	if v.footnoteAnchorY == nil {
		v.footnoteAnchorY = map[string]float32{}
	}
	if v.footnoteNoteH == nil {
		v.footnoteNoteH = map[string]float32{}
	}
	if v.footnoteCollapsed == nil {
		v.footnoteCollapsed = map[string]bool{}
	}
	showSidenotes := !v.MobileCompact && v.ShowRightSidenotes && fnDoc != nil && len(fnDoc.Entries) > 0
	sideW := v.SidenoteWidth
	if sideW <= 0 {
		sideW = float32(tok.Spacing48)*4 + float32(tok.Spacing32)
	}
	v.pillHoveredFNID = ""

	buildDocCol := func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		docCol := ui.Column().Key("unified-doc-root").Style(style.Gap(float32(tok.Spacing8)))
		if showSidenotes {
			// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
			docCol.Grow(1).MinWidth(0)
		} else {
			// TODO(mygo 1.0): .FillWidth is an attribute now: put s.FillWidth(…) in the element's Style, given a signal or a function of the state
			docCol.FillWidth()
		}
		availW := docCol.Bounds().W
		if availW <= 0 {
			// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
			if winW, _ := c.Size(); winW > 0 {
				availW = winW - float32(tok.Spacing48)*1.5
				if showSidenotes {
					availW -= sideW + float32(tok.Spacing24)
				}
				if availW > 860 {
					availW = 860
				}
			}
		}
		v.docRootTopY = docCol.Bounds().Y
		docCol.Children(func() {
			if stepTree != nil && len(stepTree.Roots) > 0 {
				ov := computeDocOverviewSummary(v.Doc, stepTree)
				ovLine := ov.CompactLine()
				if v.MobileCompact {
					ovLine = ov.MobileLine()
				}
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Border.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Key("doc-overview-strip").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated.Alpha(0.55)), style.BorderWidth(1), style.BorderColor(tok.Border.Alpha(0.55)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(ovLine).
							Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
					})
					if ov.TimerCount > 0 {
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Border.Alpha(0.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						tlBtn := ui.ButtonBase().Key("doc-tl-toggle").
							Style(style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.BorderWidth(1), style.BorderColor(tok.Border.Alpha(0.7)), style.NoShrink(true)).
							Label("时间轴")
						tlCol := tok.TextMuted
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						if v.timelineOpen {
							// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							tlBtn.Background(tok.AccentSoftBg).Border(1, tok.Accent.Alpha(0.35))
							tlCol = tok.Accent
						} else if tlBtn.Hovered() {
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							tlBtn.Background(tok.Elevated)
							tlCol = tok.Text
						}
						tlBtn.Children(func() {
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
								// TODO(mygo 1.0): .TextColor(tlCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Icon(lucide.Clock()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(tlCol))
								if !v.MobileCompact {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tlCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text("时间轴").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tlCol), style.SingleLine(true))
								}
								chev := lucide.ChevronRight()
								if v.timelineOpen {
									chev = lucide.ChevronDown()
								}
								// TODO(mygo 1.0): .TextColor(tlCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Icon(chev).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(tlCol))
							})
						})
						// TODO(mygo 1.0): this handler changes v.timelineOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						tlBtn.OnClick(func() {
							v.timelineOpen = !v.timelineOpen
						})
					}
					zoomIdx := v.docZoomTab
					ui.Box().Style(style.NoShrink(true)).Children(func() {
						components.Tabs(&zoomIdx, components.TabsSegmented, "概览", "聚焦", "全文")
					})
					if zoomIdx != v.docZoomTab {
						v.docZoomTab = zoomIdx
						applySemanticZoom(v, stepTree, zoomIdx)
					}
				})
				if v.timelineOpen && ov.TimerCount > 0 {
					if tlNodes := buildRelativeTimeline(v.Doc, stepTree); len(tlNodes) > 0 {
						v.renderRelativeTimelinePanel(tok, stepTree, tlNodes)
					}
				}
			}
			renderedTrailingEditableProse := false
			prevAnchorID := "__start__"
			embedOrdinal := 0

			renderLeftBlockHandles := func(handleKey string, insertAfterOffset int, moduleID string) {
				if !editableDesign || v.MobileCompact {
					return
				}
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.25) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Key("gutter-h:"+handleKey).Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)*0.25), style.NoShrink(true)).Children(func() {
					if len(v.SlashItems) > 0 && v.OnExecuteSlash != nil {
						// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
						plusBtn := components.IconButton(c.Key("gh-add:"+handleKey), lucide.Plus(), "在此块下方插入组件", components.IconButtonCompact)
						components.Tooltip(plusBtn, "在下方插入组件")
						components.MenuButton(plusBtn, func(m *components.Menu) {
							for _, si := range v.SlashItems {
								si := si
								if m.Item(si.Label + "  (" + si.Slash + ")").Chosen() {
									v.OnExecuteSlash(si, "", insertAfterOffset)
								}
							}
						})
					}
					if moduleID != "" {
						gripBtn := components.IconButton(c.Key("gh-grip:"+handleKey), lucide.GripVertical(), "块操作菜单", components.IconButtonCompact)
						components.Tooltip(gripBtn, "点击打开块操作菜单")
						components.MenuButton(gripBtn, func(menu *components.Menu) {
							if menu.Item("上移模块").Chosen() && v.OnChange != nil {
								if next, err := MoveTopLevelModuleInSource(v.Doc.Source, moduleID, -1); err == nil {
									v.OnChange(next)
								}
							}
							if menu.Item("下移模块").Chosen() && v.OnChange != nil {
								if next, err := MoveTopLevelModuleInSource(v.Doc.Source, moduleID, 1); err == nil {
									v.OnChange(next)
								}
							}
							if menu.Item("复制模块（新 ID）").Chosen() && v.OnChange != nil {
								if next, _, err := DuplicateTopLevelModuleInSource(v.Doc.Source, moduleID); err == nil {
									v.OnChange(next)
								}
							}
							if mod := findModuleByID(v.Doc, moduleID); mod != nil && isPairableModuleKind(mod.Kind) && v.OnChange != nil {
								isFull := hasLayoutFullDirective(mod.Body)
								lbl := "设为独占整行"
								if isFull {
									lbl = "允许自动并排"
								}
								if menu.Item(lbl).Chosen() {
									if next, err := ToggleTopLevelModuleFullWidthInSource(v.Doc.Source, moduleID, !isFull); err == nil {
										v.OnChange(next)
									}
								}
							}
							menu.Separator()
							if menu.Item("删除模块").Chosen() && v.OnChange != nil {
								if next, err := RemoveTopLevelModuleInSource(v.Doc.Source, moduleID); err == nil {
									v.OnChange(next)
								}
							}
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
					if vs.isStepHeader {
						// Step header line: trim leading & trailing newlines so it sits as a crisp 1-line header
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
					} else {
						if strings.HasPrefix(displayText, "\r\n") {
							editStart += 2
							displayText = displayText[2:]
						} else if strings.HasPrefix(displayText, "\n") {
							editStart++
							displayText = displayText[1:]
						}
						if !isLastVisual {
							if strings.HasSuffix(displayText, "\r\n\r\n") {
								editEnd -= 4
								displayText = displayText[:len(displayText)-4]
							} else if strings.HasSuffix(displayText, "\n\n") {
								editEnd -= 2
								displayText = displayText[:len(displayText)-2]
							} else if strings.HasSuffix(displayText, "\r\n") {
								editEnd -= 2
								displayText = displayText[:len(displayText)-2]
							} else if strings.HasSuffix(displayText, "\n") {
								editEnd--
								displayText = displayText[:len(displayText)-1]
							}
						}
					}
					if editEnd < editStart {
						editStart = seg.End
						editEnd = seg.End
					}
					if isLastVisual && fnDoc != nil && fnDoc.TrailingDefStart >= 0 && editEnd > fnDoc.TrailingDefStart {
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
						if !(isLastVisual && editableDesign) {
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
					} else if editableDesign && isLastVisual && trimmed == "" {
						placeholder = "继续输入文字，或敲 / 插入科研组件…"
					} else if labWritable && v.labBlankNotes[segKey] && trimmed == "" {
						placeholder = "实验现场补记区：记录观察现象、偏离说明或直接粘贴照片…"
					}
					if isLastVisual && !isReadOnly {
						renderedTrailingEditableProse = true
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
								isLastVisual && ci == len(chunks)-1,
								func(nextText string) string {
									if v.Doc == nil || v.OnChange == nil {
										return ""
									}
									if ch.end < len(v.Doc.Source) && strings.HasPrefix(v.Doc.Source[ch.end:], "[^") && nextText != "" && !strings.HasSuffix(nextText, "\n") {
										nextText += "\n\n"
									}
									if nextSrc, err := ReplaceByteRange(v.Doc.Source, ch.start, ch.end, nextText); err == nil {
										v.OnChange(nextSrc)
										return nextSrc
									}
									return ""
								},
								nil,
							)
						}
					} else {
						v.renderLiveMarkdownSegmentFull(

							segKey,
							"科学笔记正文",
							editText,
							editStart,
							isReadOnly,
							!v.ReadOnly,
							placeholder,
							"",
							isLastVisual,
							func(nextText string) string {
								if v.Doc == nil || v.OnChange == nil {
									return ""
								}
								if editEnd < len(v.Doc.Source) && strings.HasPrefix(v.Doc.Source[editEnd:], "[^") && nextText != "" && !strings.HasSuffix(nextText, "\n") {
									nextText += "\n\n"
								}
								if nextSrc, err := ReplaceByteRange(v.Doc.Source, editStart, editEnd, nextText); err == nil {
									v.OnChange(nextSrc)
									return nextSrc
								}
								return ""
							},
							nil,
						)
					}

				case SegmentEmbed:
					embedOrdinal++
					embKey := fmt.Sprintf("embed-%d", embedOrdinal)
					prevAnchorID = embKey
					renderedTrailingEditableProse = false
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					embRow := ui.Box().Key("top-emb-row:"+embKey).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), 0, 0, 0))
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					embHover := embRow.Hovered()
					embRow.Children(func() {
						v.renderEmbedCard(seg, resolvedBySpan, editableDesign, !v.ReadOnly)
						if editableDesign && !v.MobileCompact && !v.suppressLeftGutter {
							op := float32(0)
							if embHover {
								op = 1
							}
							// TODO(mygo 1.0): .Left(-float32(tok.Spacing48) - float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Top(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							hWrap := ui.Box().Key("emb-hwrap:"+embKey).
								Style(style.Position(style.Absolute), style.Left(-float32(tok.Spacing48)-float32(tok.Spacing4)), style.Top(float32(tok.Spacing8)))
							// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
							hWrap.Style(ui.LiveOpacity(hWrap.AnimateTo("ehop", op, theme.MotionMicroFade))).Children(func() {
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
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					modRow := ui.Box().Key("top-mod-row:"+m.ID).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), 0, 0, 0))
					if v.inPairedRow {
						// TODO(mygo 1.0): .FillHeight is an attribute now: put s.FillHeight(…) in the element's Style, given a signal or a function of the state
						modRow.FillHeight()
					}
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					modHover := modRow.Hovered()
					modRow.Children(func() {
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						modWrap := ui.Column().Key("top-mod:"+m.ID).Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)))
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
						if modWrap.Hovered() || modWrap.Pressed() {
							v.activeModuleID = m.ID
						}
						if v.ScrollToModuleID != "" && v.ScrollToModuleID == m.ID {
							// TODO(mygo 1.0): .ScrollIntoView takes ui.ScrollIntoViewOptions{Align: …} in 1.0 (zero: as little as shows it) and returns nothing
							modWrap.ScrollIntoView()
							v.ScrollToModuleID = ""
						}
						if v.inPairedRow {
							// TODO(mygo 1.0): .FillHeight is an attribute now: put s.FillHeight(…) in the element's Style, given a signal or a function of the state
							modWrap.FillHeight()
						}
						modWrap.Children(func() {
							v.renderRegisteredModule(registry, m.Kind, m.Schema, m.ID, m.Data)
						})
						if editableDesign && !v.MobileCompact && !v.suppressLeftGutter {
							op := float32(0)
							if modHover {
								op = 1
							}
							// TODO(mygo 1.0): .Left(-float32(tok.Spacing48) - float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Top(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							hWrap := ui.Box().Key("mod-hwrap:"+m.ID).
								Style(style.Position(style.Absolute), style.Left(-float32(tok.Spacing48)-float32(tok.Spacing4)), style.Top(float32(tok.Spacing8)))
							// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
							hWrap.Style(ui.LiveOpacity(hWrap.AnimateTo("mhop", op, theme.MotionMicroFade))).Children(func() {
								renderLeftBlockHandles(m.ID, seg.End, m.ID)
							})
						}
						if editableDesign && m.Kind != "workflow" {
							asterContextMenu(modWrap, func(menu *asterMenu) {
								if menu.Item("上移模块").Chosen() && v.OnChange != nil {
									if next, err := MoveTopLevelModuleInSource(v.Doc.Source, m.ID, -1); err == nil {
										v.OnChange(next)
									}
								}
								if menu.Item("下移模块").Chosen() && v.OnChange != nil {
									if next, err := MoveTopLevelModuleInSource(v.Doc.Source, m.ID, 1); err == nil {
										v.OnChange(next)
									}
								}
								if menu.Item("复制模块（新 ID）").Chosen() && v.OnChange != nil {
									if next, _, err := DuplicateTopLevelModuleInSource(v.Doc.Source, m.ID); err == nil {
										v.OnChange(next)
									}
								}
								if isPairableModuleKind(m.Kind) && v.OnChange != nil {
									isFull := hasLayoutFullDirective(m.Body)
									lbl := "设为独占整行"
									if isFull {
										lbl = "允许自动并排"
									}
									if menu.Item(lbl).Chosen() {
										if next, err := ToggleTopLevelModuleFullWidthInSource(v.Doc.Source, m.ID, !isFull); err == nil {
											v.OnChange(next)
										}
									}
								}
								menu.Separator()
								if m.Kind == "data_table" && (v.OnImportPlateMatrixFile != nil || v.OnExportTidyCSV != nil) {
									if !v.ReadOnly && v.OnImportPlateMatrixFile != nil && menu.Item("导入仪器数据 (CSV / TSV / XLSX)…").Chosen() {
										v.OnImportPlateMatrixFile(m.ID)
									}
									if v.OnExportTidyCSV != nil && menu.Item("导出本表 Tidy CSV…").Chosen() {
										v.OnExportTidyCSV(m.ID)
									}
									menu.Separator()
								}
								if menu.Item("删除模块").Chosen() && v.OnChange != nil {
									if next, err := RemoveTopLevelModuleInSource(v.Doc.Source, m.ID); err == nil {
										v.OnChange(next)
									}
								}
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
							if sn.Depth == 0 {
								topGap = float32(tok.Spacing12)
							} else {
								topGap = float32(tok.Spacing8)
							}
						}
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						scopeCol := ui.Column().Key("step-scope:"+sn.ID).Style(style.Width(style.Fill), style.Padding(topGap, 0, 0, 0), style.Gap(float32(tok.Spacing8)))
						if v.ScrollToStepID != "" && v.ScrollToStepID == sn.ID {
							// TODO(mygo 1.0): .ScrollIntoView takes ui.ScrollIntoViewOptions{Align: …} in 1.0 (zero: as little as shows it) and returns nothing
							scopeCol.ScrollIntoView()
							v.ScrollToStepID = ""
						}
						scopeCol.Children(func() {
							if v.stepCollapsed == nil {
								v.stepCollapsed = map[string]bool{}
							}
							collapsed := v.stepCollapsed[sn.ID]
							hasBody := j > i+1
							badges := collectStepModuleSummaryBadges(sn, modByID)

							// 1. Step header row with left fold chevron + live heading + right summary/progress pills
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Key("step-hdr-row:"+sn.ID).Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
								if hasBody {
									chev := lucide.ChevronDown()
									if collapsed {
										chev = lucide.ChevronRight()
									}
									// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									foldBtn := ui.ButtonBase().Key("step-fold-btn:"+sn.ID).
										Size(float32(tok.Spacing24), float32(tok.Spacing24)).
										Style(style.Radius(float32(tok.ControlRadius)), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).
										Label("折叠步骤 " + sn.Title)
									// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
									if foldBtn.Hovered() {
										// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
										foldBtn.Background(tok.Elevated)
									}
									foldBtn.Children(func() {
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Icon(chev).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(tok.TextMuted))
									})
									// TODO(mygo 1.0): this handler changes v.stepCollapsed[sn.ID], v.activeFocusStepID, collapsed, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
									foldBtn.OnClick(func() {
										v.stepCollapsed[sn.ID] = !collapsed
										v.activeFocusStepID = sn.ID
										collapsed = !collapsed
									})
								}
								ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
									renderSingleSegment(vs, i == len(visualSegs)-1)
								})
								if (collapsed && !v.MobileCompact && len(badges) > 0) || sn.ChecksTotal > 0 || sn.RunningTimers > 0 {
									// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
										if collapsed && !v.MobileCompact {
											for bi, b := range badges {
												b := b
												// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .Border(tok.Border.Alpha(0.65)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												chipBtn := ui.ButtonBase().Key(fmt.Sprintf("step-sum-chip:%s:%d", sn.ID, bi)).
													Style(style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border.Alpha(0.65))).
													Label(b)
												// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
												if chipBtn.Hovered() {
													// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
													chipBtn.Background(tok.SelectedRow)
												}
												chipBtn.Children(func() {
													// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													ui.Text(b).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
												})
												chipBtn.OnClick(func() {
													v.stepCollapsed[sn.ID] = false
													v.activeFocusStepID = sn.ID
												})
											}
										}
										if sn.ChecksTotal > 0 {
											pCol := tok.TextMuted
											if sn.ChecksDone == sn.ChecksTotal {
												pCol = tok.Success
											}
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(pCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Textf("%d/%d", sn.ChecksDone, sn.ChecksTotal).
												Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(pCol), style.FontFeatures("tnum"), style.SingleLine(true))
										}
										if sn.RunningTimers > 0 {
											// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Background(tok.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Box().Size(float32(tok.Spacing8)*0.75, float32(tok.Spacing8)*0.75).
												Style(style.Radius(float32(tok.PillRadius)), style.Background(tok.Warning))
										}
									})
								}
								if labWritable && (v.OnSetStepStatus != nil || v.OnAppendStepObservation != nil) {
									// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
										if v.OnSetStepStatus != nil {
											isDone := sn.Status == StepCompleted
											lbl := "✓ 完成"
											col := tok.TextMuted
											bg := tok.Elevated
											if isDone {
												lbl = "已完成"
												col = tok.Success
												bg = tok.SuccessBg
											}
											// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											stBtn := ui.ButtonBase().Key("step-done-btn:"+sn.ID).
												Style(style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(bg), style.BorderWidth(1), style.BorderColor(tok.Border)).Label(lbl)
											stBtn.Children(func() {
												// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Text(lbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(col), style.SingleLine(true))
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
											// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Background(obsBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											obsBtn := ui.ButtonBase().Key("step-obs-btn:"+sn.ID).
												Style(style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(obsBg), style.BorderWidth(1), style.BorderColor(tok.Border)).Label("+ 观察")
											obsBtn.Children(func() {
												// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .TextColor(obsCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Text("+ 观察").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(obsCol), style.SingleLine(true))
											})
											// TODO(mygo 1.0): this handler changes v.obsComposerStep, v.obsDraft, v.obsIsDev, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
											obsBtn.OnClick(func() {
												if activeObs {
													v.obsComposerStep = ""
												} else {
													v.obsComposerStep = sn.ID
													v.obsDraft = ""
													v.obsIsDev = false
													v.stepCollapsed[sn.ID] = false
													collapsed = false
												}
											})
										}
									})
								}
							})

							if collapsed {
								if v.MobileCompact && len(badges) > 0 {
									// TODO(mygo 1.0): .Padding(float32(tok.Spacing24) + float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Padding(0, 0, 0, float32(tok.Spacing24)+float32(tok.Spacing4)), style.Gap(float32(tok.Spacing4))).Children(func() {
										for bi, b := range badges {
											b := b
											// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Border(tok.Border.Alpha(0.65)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											chipBtn := ui.ButtonBase().Key(fmt.Sprintf("step-msum-chip:%s:%d", sn.ID, bi)).
												Style(style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border.Alpha(0.65))).
												Label(b)
											chipBtn.Children(func() {
												// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Text(b).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
											})
											chipBtn.OnClick(func() {
												v.stepCollapsed[sn.ID] = false
												v.activeFocusStepID = sn.ID
											})
										}
									})
								}
								return
							}
							// 2. Step body inside ONE continuous vertical guide rail + clean indent!
							if j > i+1 {
								railColor := tok.BorderStrong.Alpha(0.60)
								railW := float32(1.5)
								railLeftPad := float32(tok.Spacing8)
								if sn.Depth == 0 {
									railColor = tok.Accent.Alpha(0.28)
									railW = 2
									railLeftPad = float32(tok.Spacing8)
								}
								// TODO(mygo 1.0): .Padding(railLeftPad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Key("step-body:"+sn.ID).Style(style.Width(style.Fill), style.Padding(0, 0, 0, railLeftPad), style.Align(style.Stretch), style.Gap(float32(tok.Spacing12))).Children(func() {
									// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(railColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Box().Style(style.Width(railW), style.Radius(float32(tok.PillRadius)), style.Background(railColor), style.NoShrink(true))
									// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing8))).Children(func() {
										nestedW := colW - float32(tok.Spacing24)
										if nestedW < 0 {
											nestedW = 0
										}
										renderRange(i+1, j, nestedW)
									})
								})
							}
							if labWritable && v.obsComposerStep == sn.ID && v.OnAppendStepObservation != nil {
								// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Key("step-obs-box:"+sn.ID).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
									kindLbl := "观察"
									kindBg := tok.AccentSoftBg
									kindCol := tok.Accent
									if v.obsIsDev {
										kindLbl = "偏离"
										kindBg = tok.WarningBg
										kindCol = tok.WarningText
									}
									// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(kindBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									kBtn := ui.ButtonBase().Key("step-obs-kind:"+sn.ID).
										Style(style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(kindBg)).Label(kindLbl)
									kBtn.Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(kindCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(kindLbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(kindCol), style.SingleLine(true))
									})
									kBtn.OnClick(func() {
										v.obsIsDev = !v.obsIsDev
									})
									ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
										tb := components.TextBox(&v.obsDraft, components.TextBoxOptions{}).
											Placeholder("记录当前步骤现场观察或偏离（自动继承步骤与时间）…").FillWidth()
										if tb.Submitted() && strings.TrimSpace(v.obsDraft) != "" {
											kind := "observation"
											if v.obsIsDev {
												kind = "deviation"
											}
											v.OnAppendStepObservation(sn.ID, kind, v.obsDraft)
											v.obsDraft = ""
											v.obsComposerStep = ""
										}
									})
									if components.Button("记录", components.ButtonPrimary).Clicked() && strings.TrimSpace(v.obsDraft) != "" {
										kind := "observation"
										if v.obsIsDev {
											kind = "deviation"
										}
										v.OnAppendStepObservation(sn.ID, kind, v.obsDraft)
										v.obsDraft = ""
										v.obsComposerStep = ""
									}
									if components.Button("取消", components.ButtonGhost).Clicked() {
										v.obsDraft = ""
										v.obsComposerStep = ""
									}
								})
							}
						})
						i = j
						continue
					}
					if !v.MobileCompact {
						if nextIdx := nextNonBlankVisualSegIndex(visualSegs, i, endIdx); nextIdx > i && canPairVisualSegments(v.Doc, vs, visualSegs[nextIdx], colW) {
							leftSeg := vs
							rightSeg := visualSegs[nextIdx]
							pairKey := fmt.Sprintf("%d-%d", leftSeg.seg.Start, rightSeg.seg.Start)
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Key("pair-row:"+pairKey).Style(style.Width(style.Fill), style.Align(style.Stretch), style.Gap(float32(tok.Spacing12))).Children(func() {
								ui.Box().Key("pair-l:"+pairKey).Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
									prevPaired := v.inPairedRow
									prevSuppress := v.suppressLeftGutter
									v.inPairedRow = true
									v.suppressLeftGutter = false
									renderSingleSegment(leftSeg, false)
									v.inPairedRow = prevPaired
									v.suppressLeftGutter = prevSuppress
								})
								ui.Box().Key("pair-r:"+pairKey).Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
									prevPaired := v.inPairedRow
									prevSuppress := v.suppressLeftGutter
									v.inPairedRow = true
									v.suppressLeftGutter = true
									renderSingleSegment(rightSeg, nextIdx == len(visualSegs)-1)
									v.inPairedRow = prevPaired
									v.suppressLeftGutter = prevSuppress
								})
							})
							i = nextIdx + 1
							continue
						}
					}
					renderSingleSegment(vs, i == len(visualSegs)-1)
					i++
				}
			}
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
						if v.Doc == nil || v.OnChange == nil || nextText == "" {
							return ""
						}
						if fnDoc != nil && fnDoc.TrailingDefStart >= 0 {
							insertAt := fnDoc.TrailingDefStart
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
							v.OnChange(nextSrc)
							return nextSrc
						}
						sep := "\n"
						if strings.HasSuffix(v.Doc.Source, "\n\n") {
							sep = ""
						} else if !strings.HasSuffix(v.Doc.Source, "\n") {
							sep = "\n\n"
						}
						nextSrc := v.Doc.Source + sep + nextText
						v.OnChange(nextSrc)
						return nextSrc
					},
					nil,
				)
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
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Elevated.Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Key("lab-tail-box").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated.Alpha(0.45)), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(float32(tok.Spacing4))).Children(func() {
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Icon(lucide.PenLine()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(tok.Accent))
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
								*draft = next
								return ""
							},
							func(curText string) {
								commitLabDraft(curText)
							},
						)
						if strings.TrimSpace(*draft) != "" {
							ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
								if components.Button("写入实验记录", components.ButtonSecondary).Clicked() {
									commitLabDraft(*draft)
								}
							})
						}
					})
				}
			}
		})
	}

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if showSidenotes {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Key("unified-doc-split").Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(float32(tok.Spacing24))).Children(func() {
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
	c := ui.Current()
	if fnDoc == nil || len(fnDoc.Entries) == 0 {
		v.railHoveredFNID = ""
		return
	}
	v.railHoveredFNID = ""
	rail := ui.Box().Key("sidenote-rail").Style(style.Width(width), style.NoShrink(true))
	cursorY := float32(0)

	rail.Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, fn := range fnDoc.Entries {
			fn := fn
			collapsed := v.footnoteCollapsed[fn.ID]
			isEditing := editable && v.editingFootnoteID == fn.ID
			noteBox := ui.Box().Key("sn:" + fn.ID).Style(style.Width(style.Fill))
			topY := v.footnoteAnchorY[fn.ID]
			if topY < cursorY {
				topY = cursorY
			}
			// TODO(mygo 1.0): .Right is an attribute now: put s.Right(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Absolute is an attribute now: put s.Absolute(…) in the element's Style, given a signal or a function of the state
			noteBox.Absolute().Top(topY).Left(0).Right(0)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			hovered := noteBox.Hovered()
			if hovered {
				v.railHoveredFNID = fn.ID
			}
			isActive := isEditing || hovered || v.pillHoveredFNID == fn.ID || v.openFootnotePopoverID == fn.ID
			hairCol := tok.Border.Alpha(0.75)
			numCol := tok.TextMuted
			txtCol := tok.TextMuted
			if isActive {
				hairCol = tok.Accent
				numCol = tok.Accent
				txtCol = tok.Text
			}

			noteBox.Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Stretch), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(hairCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(2), style.Radius(float32(tok.PillRadius)), style.Background(hairCol), style.NoShrink(true))
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
						if collapsed && !isEditing {
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							cBtn := ui.ButtonBase().Key("sn-expand:"+fn.ID).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4)*0.4, float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius))).
								Label(fmt.Sprintf("展开批注 %d", fn.Number))
							// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
							if cBtn.Hovered() {
								// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
								cBtn.Background(tok.Text.Alpha(0.04))
							}
							cBtn.Children(func() {
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(numCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(strconv.Itoa(fn.Number)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(numCol), style.FontFeatures("tnum"), style.NoShrink(true))
									prev := firstNonEmpty(singleLineFootnotePreview(fn.Body), "待填写…")
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(txtCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(prev).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(txtCol), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Icon(lucide.ChevronRight()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(tok.TextMuted), style.NoShrink(true))
								})
							})
							// TODO(mygo 1.0): this handler changes v.footnoteCollapsed[fn.ID], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
							cBtn.OnClick(func() {
								v.footnoteCollapsed[fn.ID] = false
							})
							return
						}

						if isEditing {
							draft := v.ensureFootnoteDraft(fn.ID, fn.Body)
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(strconv.Itoa(fn.Number)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.NoShrink(true))
								ui.Spacer()
								// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
								colBtn := components.IconButton(c.Key("sn-col-ed:"+fn.ID), lucide.ChevronUp(), "折叠批注", components.IconButtonCompact)
								if colBtn.Clicked() {
									v.commitFootnoteBody(fn.ID, *draft)
									v.editingFootnoteID = ""
									v.footnoteCollapsed[fn.ID] = true
								}
								delBtn := components.IconButton(c.Key("sn-del-ed:"+fn.ID), lucide.Trash(), "删除批注", components.IconButtonCompact)
								if delBtn.Clicked() {
									v.deleteFootnoteByID(fn.ID)
								}
							})
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(tok.Accent.Alpha(0.06)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ti := ui.TextInputBase(draft).
								Placeholder("输入注意事项…").Style(style.Width(style.Fill), style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Accent.Alpha(0.06))).Multiline(true)

							if v.footnoteFocusPending == fn.ID {
								ti.AutoFocus()
								v.footnoteFocusPending = ""
							}
							// TODO(mygo 1.0): an element's shortcuts are .OnShortcut(mods, key, fn) in 1.0, or .OnKey(func(ev ui.KeyEvent) bool { … }) returning whether it took the key; window-wide, ui.Shortcut(mods, key, fn)
							// TODO(mygo 1.0): FocusLeft() is gone: run the code in .OnFocusLeave(func() { … })
							if ti.Shortcut(0, ui.KeyEscape) {
								if v.footnoteDrafts != nil {
									delete(v.footnoteDrafts, fn.ID)
								}
								v.editingFootnoteID = ""
							} else if ti.Shortcut(ui.Cmd, ui.KeyEnter) || ti.FocusLeft() {
								v.commitFootnoteBody(fn.ID, *draft)
								v.editingFootnoteID = ""
							}
							return
						}

						// Expanded quiet Tufte note (default state): number + soft-wrap body + hover-only fold/delete micro-icons
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(float32(tok.Spacing4))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(numCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(strconv.Itoa(fn.Number)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(numCol), style.FontFeatures("tnum"), style.NoShrink(true))
							bodyTxt := firstNonEmpty(strings.TrimSpace(fn.Body), "点击补充注意事项…")
							if editable {
								// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								edBtn := ui.ButtonBase().Key("sn-body:"+fn.ID).Style(style.Grow(1), style.MinWidth(0), style.Padding(0, float32(tok.Spacing4)*0.5), style.Radius(float32(tok.ControlRadius))).
									Label(fmt.Sprintf("编辑批注 %d", fn.Number))
								// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
								if edBtn.Hovered() {
									// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
									edBtn.Background(tok.Text.Alpha(0.035))
								}
								edBtn.Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(txtCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(bodyTxt).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(txtCol))
								})
								// TODO(mygo 1.0): this handler changes v.editingFootnoteID, v.footnoteFocusPending, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
								edBtn.OnClick(func() {
									if v.footnoteDrafts != nil {
										delete(v.footnoteDrafts, fn.ID)
									}
									v.ensureFootnoteDraft(fn.ID, fn.Body)
									v.editingFootnoteID = fn.ID
									v.footnoteFocusPending = fn.ID
								})
							} else {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(txtCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(bodyTxt).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(txtCol), style.Grow(1), style.MinWidth(0))
							}
							if hovered {
								ui.Row().Style(style.Align(style.Center), style.NoShrink(true)).Children(func() {
									colBtn := components.IconButton(c.Key("sn-col:"+fn.ID), lucide.ChevronUp(), "折叠", components.IconButtonCompact)
									colBtn.KeepFocus()
									if colBtn.Clicked() {
										v.footnoteCollapsed[fn.ID] = true
									}
									if editable {
										delBtn := components.IconButton(c.Key("sn-del:"+fn.ID), lucide.Trash(), "删除", components.IconButtonCompact)
										delBtn.KeepFocus()
										if delBtn.Clicked() {
											v.deleteFootnoteByID(fn.ID)
										}
									}
								})
							}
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
		// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
		rail.MinHeight(cursorY + float32(tok.Spacing8))
	}
}

func (v *View) renderFootnotePopoverContent(tok theme.Tokens, fn FootnoteEntry, editable bool) {
	c := ui.Current()
	// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 6.2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("fn-pop:"+fn.ID).Style(style.Width(float32(tok.Spacing48)*6.2), style.Padding(float32(tok.Spacing12)), style.Gap(float32(tok.Spacing8))).Children(func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("批注 %d", fn.Number).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
			ui.Spacer()
			if editable {
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				delBtn := components.IconButton(c.Key("fnp-del:"+fn.ID), lucide.Trash(), "删除批注", components.IconButtonCompact)
				if delBtn.Clicked() {
					v.deleteFootnoteByID(fn.ID)
				}
			}
			closeBtn := components.IconButton(c.Key("fnp-cls:"+fn.ID), lucide.X(), "收起气泡", components.IconButtonCompact)
			if closeBtn.Clicked() {
				if editable && v.footnoteDrafts != nil {
					if d, ok := v.footnoteDrafts[fn.ID]; ok && d != nil {
						v.commitFootnoteBody(fn.ID, *d)
					}
				}
				v.openFootnotePopoverID = ""
				v.editingFootnoteID = ""
			}
		})
		if editable {
			draft := v.ensureFootnoteDraft(fn.ID, fn.Body)
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ti := ui.TextInputBase(draft).
				Placeholder("记录操作注意事项或踩坑提醒…").Style(style.Width(style.Fill), style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.Padding(float32(tok.Spacing8), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border)).Multiline(true)

			if v.footnoteFocusPending == fn.ID {
				ti.AutoFocus()
				v.footnoteFocusPending = ""
			}
			// TODO(mygo 1.0): FocusLeft() is gone: run the code in .OnFocusLeave(func() { … })
			// TODO(mygo 1.0): an element's shortcuts are .OnShortcut(mods, key, fn) in 1.0, or .OnKey(func(ev ui.KeyEvent) bool { … }) returning whether it took the key; window-wide, ui.Shortcut(mods, key, fn)
			if ti.FocusLeft() || ti.Shortcut(ui.Cmd, ui.KeyEnter) {
				v.commitFootnoteBody(fn.ID, *draft)
				if ti.Shortcut(ui.Cmd, ui.KeyEnter) {
					v.openFootnotePopoverID = ""
					v.editingFootnoteID = ""
				}
			}
		} else {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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

func (v *View) codeBlock(block *markdown.CodeBlockView) {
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
		v.moduleError(err)
		return
	}
	v.renderRegisteredModule(registry, module.Kind, module.Schema, module.ID, module.Data)
}

// renderRegisteredModule checks the surface declared for this mode and then
// renders the module through the registered implementation.
func (v *View) renderUnifiedExperimentPurpose(moduleID string, data map[string]any) {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	obj := strings.TrimSpace(textValue(data, "objective"))
	unit := strings.TrimSpace(textValue(data, "experimental_unit"))
	editable := v.Mode == ModeDesign && !v.ReadOnly && v.Can(PermDocumentEdit)
	if !editable && obj == "" && unit == "" {
		return
	}
	// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Text.Alpha(0.025)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("live-exp-obj:"+moduleID).Style(style.Width(style.Fill), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Text.Alpha(0.025)), style.Overflow(style.Clip)).Children(func() {
		// TODO(mygo 1.0): .Background(tok.Accent.Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(2), style.Height(style.Fill), style.Background(tok.Accent.Alpha(0.5)))
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Wrap(true), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("实验目的").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.SingleLine(true), style.NoShrink(true))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if editable {
				buf := v.ensureWidgetDraft("exp_obj:"+moduleID, obj)
				// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3)).Children(func() {
					ti := BorderlessTextInput(tok, buf, float32(tok.TextBody), false, "一句话说明本实验要验证的科学问题或目标…")
					// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
					if ti.Submitted() || (!ti.Focused() && strings.TrimSpace(*buf) != obj) {
						v.emitAnyModuleEdit(moduleID, map[string]any{"objective": strings.TrimSpace(*buf)})
					}
				})
			} else if obj != "" {
				// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3)).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(obj).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text))
				})
			}
			if unit != "" {
				components.Badge(unit)
			}
		})
	})
}

func (v *View) renderUnifiedAssayBar(moduleID string, data map[string]any) {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	title := strings.TrimSpace(textValue(data, "title"))
	endpoint := strings.TrimSpace(textValue(data, "endpoint"))
	unit := strings.TrimSpace(textValue(data, "unit"))
	tps := stringList(data, "timepoints")
	editable := v.Mode == ModeDesign && !v.ReadOnly && v.Can(PermDocumentEdit)

	// Skip empty default assay boilerplate when no endpoint/unit/custom title is set.
	if title == "主检测流程" && endpoint == "" && unit == "" {
		return
	}

	// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("live-assay:"+moduleID).Style(style.Width(style.Fill), style.Wrap(true), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
		components.Badge("检测指标")
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if editable {
			tBuf := v.ensureWidgetDraft("assay_title:"+moduleID, title)
			eBuf := v.ensureWidgetDraft("assay_ep:"+moduleID, endpoint)
			uBuf := v.ensureWidgetDraft("assay_unit:"+moduleID, unit)
			// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3)).Children(func() {
				ti := BorderlessTextInput(tok, tBuf, float32(tok.TextData), true, "检测名称（如 CCK-8 活力）…")
				// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
				if ti.Submitted() || (!ti.Focused() && strings.TrimSpace(*tBuf) != title) {
					v.emitAnyModuleEdit(moduleID, map[string]any{"title": strings.TrimSpace(*tBuf)})
				}
			})
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("终点:").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
			// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 2.4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(float32(tok.Spacing48) * 2.4)).Children(func() {
				ei := BorderlessTextInput(tok, eBuf, float32(tok.TextData), false, "OD450")
				// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
				if ei.Submitted() || (!ei.Focused() && strings.TrimSpace(*eBuf) != endpoint) {
					v.emitAnyModuleEdit(moduleID, map[string]any{"endpoint": strings.TrimSpace(*eBuf)})
				}
			})
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("单位:").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
			// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(float32(tok.Spacing48) * 1.5)).Children(func() {
				uiIn := BorderlessTextInput(tok, uBuf, float32(tok.TextData), false, "AU")
				// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
				if uiIn.Submitted() || (!uiIn.Focused() && strings.TrimSpace(*uBuf) != unit) {
					v.emitAnyModuleEdit(moduleID, map[string]any{"unit": strings.TrimSpace(*uBuf)})
				}
			})
		} else {
			summary := strings.Join(nonEmpty([]string{title, endpoint, unit}), " · ")
			if summary != "" {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(summary).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
			}
		}
		if len(tps) > 0 {
			components.Badge("时间点 " + strings.Join(tps, " / "))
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
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
	t := c.Theme()
	tok := theme.GetTokens(t)
	reason := "该模块未声明此视图的渲染能力"
	if key != "" {
		reason = fmt.Sprintf("渲染能力 %q 未被实现", key)
	}
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Warning.Alpha(.08)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Warning.Alpha(.08)), style.BorderWidth(1), style.BorderColor(tok.Warning)).Children(func() {
		// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("%s@%d · %s", kind, schema, reason).
			Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Warning))
	})
}

func (v *View) moduleError(err error) {
	c := ui.Current()
	t := c.Theme()
	tok := theme.GetTokens(t)
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Danger.Alpha(.08)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Danger.Alpha(.08)), style.BorderWidth(1), style.BorderColor(tok.Danger)).Children(func() {
		// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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

func (v *View) plate(p *Plate) {
	c := ui.Current()
	t := c.Theme()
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

	excludedSet := map[string]bool{}
	for _, ew := range p.ExcludedWells {
		excludedSet[strings.ToUpper(strings.TrimSpace(ew))] = true
	}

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
		if excludedSet[strings.ToUpper(well)] && roleVal == "" {
			roleVal = "blank"
		}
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

	title := p.Title
	if strings.TrimSpace(title) == "" {
		if p.Topology == "dish" {
			title = fmt.Sprintf("培养皿分区（%d 区）", geometry.Rows*geometry.Columns)
		} else if p.Topology == "rack_1d" {
			title = fmt.Sprintf("%d 位样本架 / 泳道", geometry.Rows*geometry.Columns)
		} else {
			title = fmt.Sprintf("%d 孔板", p.Format)
		}
	}
	editable := v.Mode == ModeDesign && !v.ReadOnly && v.Can(PermDocumentEdit)
	ownerStepID := v.ownerStepForPlate(p.ID)
	selected := v.plateSelections[p.ID]
	idxMap := plateGroupPaletteMap(v.Doc, p)
	lblMap := PlateGroupLabelMap(v.Doc)

	plateIcon := lucide.Grid2x2()
	totalWells := p.Format
	if geometry.Rows*geometry.Columns > 0 && p.Topology != "" && p.Topology != "grid_2d" {
		totalWells = geometry.Rows * geometry.Columns
	}
	meta := fmt.Sprintf("%d 孔板 · 已排 %d 孔", p.Format, len(p.WellGroups()))
	switch p.Topology {
	case "rack_1d":
		plateIcon = lucide.Rows3()
		meta = fmt.Sprintf("%d 联管 / 泳道 · 已排 %d 位", geometry.Rows*geometry.Columns, len(p.WellGroups()))
	case "dish":
		plateIcon = lucide.CircleDot()
		meta = fmt.Sprintf("%d 区培养皿 · 已排 %d 区", geometry.Rows*geometry.Columns, len(p.WellGroups()))
	}
	if v.UnifiedLive {
		meta = fmt.Sprintf("%d/%d", len(wells), totalWells)
	}
	if p.Timepoint != "" {
		meta += " · " + p.Timepoint
	}

	newLayerOpen := v.ensureWidgetBool("pl_new_layer_open:" + p.ID)
	renderNewLayerPopover := func(anchor ui.Element) {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		components.Popover(c.Key("pl-new-layer:"+p.ID), anchor, newLayerOpen, func(panel ui.Element) {
			panel.Width(float32(tok.Spacing48) * 5).Padding(float32(tok.Spacing12)).Gap(float32(tok.Spacing8)).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("新建维度图层").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
				lBuf := v.ensureWidgetDraft("pl_new_layer_name:"+p.ID, "")
				tb := components.TextBox(lBuf, components.TextBoxOptions{}).Placeholder("图层名（如 药物浓度、时间点）")
				commitLayer := func() {
					ln := strings.TrimSpace(*lBuf)
					if ln != "" {
						nextLayers := copyNestedFactorMap(p.Layers)
						if nextLayers[ln] == nil {
							nextLayers[ln] = map[string]string{}
						}
						v.emitAnyModuleEdit(p.ID, map[string]any{"layers": nextLayers})
						v.plateColorBy[p.ID] = "factor"
						v.plateFactorKey[p.ID] = ln
						*lBuf = ""
						*newLayerOpen = false
					}
				}
				if tb.Submitted() {
					commitLayer()
				}
				if components.Button("创建图层", components.ButtonPrimary).Clicked() {
					commitLayer()
				}
			})
		})
	}

	renderPlateBody := func() {
		if v.UnifiedLive && (len(layerNames) > 0 || *newLayerOpen) {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("图层").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				layerTrack := ui.Row().Style(style.Wrap(true), style.Padding(float32(tok.Spacing4)*0.5), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Canvas), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Align(style.Center), style.Gap(float32(tok.Spacing4)*0.5))
				theme.ApplyRecessedWell(layerTrack, tok)
				layerTrack.Children(func() {
					renderLayerPill := func(key, label string, active bool, onClick func()) {
						fgCol := tok.TextMuted
						if active {
							fgCol = tok.Accent
						}
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(tok.InnerControlRadius(tok.Spacing4 / 2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						btn := ui.ButtonBase().Key("pl-lpill:"+p.ID+":"+key).
							Style(style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)), style.Radius(tok.InnerControlRadius(tok.Spacing4/2))).
							Label(label)
						if active {
							// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							btn.Background(tok.AccentSoftBg).Border(1, tok.Accent)
						} else {
							hoverBg := style.Transparent
							// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
							if btn.Hovered() {
								hoverBg = tok.Text.Alpha(0.04)
							}
							// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
							btn.Background(btn.AnimateColor("lpbg", hoverBg, theme.MotionMicroFade)).
								Border(1, style.Transparent)
						}
						fg := btn.AnimateColor("lpfg", fgCol, theme.MotionSnappy)
						theme.ApplyTactilePress(btn)
						btn.Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(fg), style.SingleLine(true))
						})
						btn.OnClick(func() {
							onClick()
						})
					}
					renderLayerPill("__group__", "分组", colorBy == "group", func() {
						v.plateColorBy[p.ID] = "group"
					})
					for _, lName := range layerNames {
						lName := lName
						renderLayerPill(lName, lName, colorBy == "factor" && factorKey == lName, func() {
							v.plateColorBy[p.ID] = "factor"
							v.plateFactorKey[p.ID] = lName
						})
					}
				})
				if editable {
					addLayerBtn := components.IconButton(lucide.Plus(), "新建孔板图层", components.IconButtonCompact)
					if addLayerBtn.Clicked() {
						*newLayerOpen = !*newLayerOpen
					}
					renderNewLayerPopover(addLayerBtn)
				}
			})
		}

		plateGridBox := ui.Column().Key("plate-grid:" + p.ID).Style(style.Width(style.Fill))
		if v.ExpandedPlate != p.ID {
			// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
			plateGridBox.Transition(theme.HeroFlyTransition(plateHeroMatch{PlateID: p.ID}))
		}
		plateGridBox.Children(func() {
			plateui.View(plateui.Props{
				Wells: wells, Rows: geometry.Rows, Cols: geometry.Columns,
				Topology: p.Topology, Roles: p.Roles, Interactive: editable || (v.LabMode && !v.ReadOnly),
				SelectedIDs: selected,
				OnSelect: func(ids []string) {
					v.plateSelections[p.ID] = ids
				},
				ColorBy: colorBy, FactorKey: factorKey, GroupIndex: idxMap, GroupLabels: lblMap, ExcludedIDs: excludedSet, Zoom: v.PlateZoom, State: st,
			})
		})
		asterContextMenu(plateGridBox, func(m *asterMenu) {
			if editable {
				if m.Item("清空选区标注").Disabled(len(selected) == 0).Chosen() {
					_ = v.assign(selected, "")
					v.plateSelections[p.ID] = nil
				}
				if m.Item("复制选区标注").Disabled(len(selected) == 0).Chosen() {
					v.copyPlateWellAnnotations(p, selected)
				}
				if m.Item("粘贴标注到选区").Disabled(len(selected) == 0 || len(sharedWellClipboard) == 0).Chosen() {
					v.pastePlateWellAnnotations(p, ownerStepID, selected)
				}
				m.Separator()
				if m.Item("反选孔位").Chosen() {
					v.plateSelections[p.ID] = invertPlateSelection(geometry, selected)
				}
				if m.Item("选中最外圈边缘孔").Chosen() {
					v.plateSelections[p.ID] = edgePlateWells(geometry)
				}
				if m.Item("标记 / 取消异常孔").Disabled(len(selected) == 0).Chosen() {
					v.togglePlateExcludedWells(p, selected)
				}
				m.Separator()
				// Deterministic sequential plate layout actions (row-major / col-major / optional edge-blank)
				hasEdgeBlank := false
				for _, rv := range p.Roles {
					if strings.EqualFold(rv, "blank") {
						hasEdgeBlank = true
						break
					}
				}
				applyRelayout := func(dir PlateLayoutDirection, edgeBlank bool) {
					nextGroups, nextRoles, _, relErr := RelayoutExistingPlate(v.Doc, p, dir, edgeBlank)
					if relErr != nil {
						v.PlateSampleError = relErr.Error()
						return
					}
					v.PlateSampleError = ""
					gMap := map[string]any{}
					for gid, ws := range nextGroups {
						arr := make([]any, len(ws))
						for i, w := range ws {
							arr[i] = w
						}
						gMap[gid] = arr
					}
					rMap := map[string]any{}
					for w, rv := range nextRoles {
						rMap[w] = rv
					}
					v.emitAnyModuleEdit(p.ID, map[string]any{"groups": gMap, "roles": rMap})
				}
				if m.Item("自动顺排：按行横排").Disabled(len(p.Groups) == 0).Chosen() {
					applyRelayout(LayoutRowMajor, hasEdgeBlank)
				}
				if m.Item("自动顺排：按列竖排 (8 道排枪)").Disabled(len(p.Groups) == 0).Chosen() {
					applyRelayout(LayoutColMajor, hasEdgeBlank)
				}
				edgeItemLbl := "自动排版：外周留空防蒸发 (PBS)"
				if hasEdgeBlank {
					edgeItemLbl = "自动排版：取消外周留空 (紧凑满排)"
				}
				if m.Item(edgeItemLbl).Disabled(len(p.Groups) == 0).Chosen() {
					applyRelayout(LayoutRowMajor, !hasEdgeBlank)
				}
				m.Separator()
			} else if v.LabMode && !v.ReadOnly {
				if m.Item("标记 / 取消异常孔").Disabled(len(selected) == 0).Chosen() {
					v.togglePlateExcludedWells(p, selected)
				}
				if v.OnAttachPhotoToWell != nil && m.Item("为所选孔关联照片…").Disabled(len(selected) == 0).Chosen() {
					v.OnAttachPhotoToWell(p.ID, append([]string(nil), selected...))
				}
				m.Separator()
			}
			v.buildComponentShareMenu(m, "plate", 1, map[string]any{"id": p.ID, "title": p.Title})
		})

		if editable {
			if len(selected) > 0 {
				v.renderPlateFloatingBar(p, ownerStepID, selected, func(next []string) {
					v.plateSelections[p.ID] = next
				}, false, 1, nil)
			}
		} else if v.LabMode && !v.ReadOnly && len(selected) > 0 {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("实验模式已选 %d 孔（设计布局已锁）", len(selected)).
					Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum")).
					ContentTransition(theme.NumericRoll(false))
				if components.Button("标记 / 取消异常孔", components.ButtonOutline).Clicked() {
					v.togglePlateExcludedWells(p, selected)
				}
				ui.Spacer()
				if components.Button("清除选择", components.ButtonGhost).Clicked() {
					v.plateSelections[p.ID] = nil
				}
			})
		}
		// Bidirectional relation strip: show images linked to selected well(s) in both Edit & Lab modes
		if len(selected) > 0 {
			v.renderPlateWellRelationsStrip(tok, p, selected, !v.ReadOnly)
		}
		_ = dark
	}
	renderUnifiedModuleShell(v, plateIcon, p.ID, title, meta, editable, func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if editable && (p.Topology == "" || p.Topology == "grid_2d") {
			fmtStr := strconv.Itoa(p.Format)
			fSel := components.Select(c.Key("plate-fmt:"+p.ID), &fmtStr)
			StyleSelectQuiet(tok, fSel)
			fSel.Trigger.Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("%d 孔", p.Format).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
			})
			fSel.Popup(func(panel ui.Element) {
				for _, opt := range []int{4, 6, 12, 24, 48, 96, 384} {
					opt := opt
					optStr := strconv.Itoa(opt)
					fSel.Item(optStr).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Textf("%d 孔板", opt).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.FontFeatures("tnum"))
					})
				}
			})
			if fSel.Trigger.Changed() {
				if nextFmt, err := strconv.Atoi(fmtStr); err == nil && nextFmt != p.Format {
					patch := map[string]any{"format": nextFmt}
					// Refresh auto-generated default title like "96 孔板布局" -> "12 孔板布局"
					if p.Title == fmt.Sprintf("%d 孔板布局", p.Format) || p.Title == fmt.Sprintf("%d 孔板", p.Format) {
						patch["title"] = fmt.Sprintf("%d 孔板布局", nextFmt)
					}
					v.plateSelections[p.ID] = nil
					v.emitAnyModuleEdit(p.ID, patch)
				}
			}
		}
		if editable && v.UnifiedLive && len(layerNames) == 0 && !*newLayerOpen {
			hdrLayerBtn := components.IconButton(lucide.Layers(), "新建孔板图层", components.IconButtonCompact)
			components.Tooltip(hdrLayerBtn, "新建维度图层")
			if hdrLayerBtn.Clicked() {
				*newLayerOpen = true
			}
			renderNewLayerPopover(hdrLayerBtn)
		}
		if v.ReadOnly {
			components.Badge("只读视图")
		}
		if components.IconButton(lucide.Maximize2(), "放大孔板", components.IconButtonCompact).Clicked() {
			v.ExpandedPlate = p.ID
			v.ExpandedWells = append([]string(nil), selected...)
			v.PlateZoom = 1
		}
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
		return nil
	}
	if v.Doc != nil && v.Can(PermDocumentEdit) {
		if _, err := v.Doc.UpdateModule(plateID, props); err != nil {
			return err
		}
		if v.OnChange != nil {
			v.OnChange(v.Doc.Source)
		}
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
	v.labBlankNotes = nil
	v.widgetTextDrafts = nil
	v.widgetBoolDrafts = nil
	v.moduleDrafts = nil
	v.moduleDraftBool = nil
	v.calcScratch = nil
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
	t := c.Theme()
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
		v.ExpandedPlate = ""
		v.ExpandedWells = nil
	}
	wells := map[string]plateui.WellState{}
	for well, group := range plate.WellGroups() {
		wells[well] = plateui.WellState{
			Group:     group,
			SampleID:  plate.Samples[well],
			Replicate: plate.Replicates[well],
			Role:      plate.Roles[well],
			Factors:   plate.WellFactors(well),
		}
	}
	idxMap := plateGroupPaletteMap(v.Doc, plate)
	lblMap := PlateGroupLabelMap(v.Doc)

	ui.Overlay(func() {
		scrimCol := theme.DarkTokens().Canvas.Alpha(0.62)
		// TODO(mygo 1.0): .Background(scrimCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		backdrop := ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Background(scrimCol)).Modal()
		backdrop.OnClick(func() {
			closeOverlay()
		})
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		layer := ui.Column().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Align(style.Center), style.Justify(style.Center), style.Padding(float32(tok.Spacing24))).Modal()
		layer.OverlayShortcut(0, ui.KeyEscape, func() {
			closeOverlay()
		})
		layer.Children(func() {
			// TODO(mygo 1.0): .MaxWidth(float32(tok.Spacing48) * 20) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
			ui.Column().Key("plate-modal-col:"+plate.ID).Style(style.MaxWidth(float32(tok.Spacing48)*20), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Transition(theme.HeroFlyTransition(plateHeroMatch{PlateID: plate.ID})).Children(func() {
				// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.DialogRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Shadow(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Radius(float32(tok.DialogRadius)), style.Shadow(style.BoxShadow{X: 0, Y: float32(tok.Spacing12), Blur: float32(tok.Spacing32), Spread: 0, Color: theme.DarkTokens().Canvas.Alpha(0.45)}), style.Padding(float32(tok.Spacing16), float32(tok.Spacing16))).Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
						plateTitle := plate.Title
						if strings.TrimSpace(plateTitle) == "" {
							if plate.Topology == "dish" {
								plateTitle = fmt.Sprintf("培养皿分区（%d 区）", geometry.Rows*geometry.Columns)
							} else {
								plateTitle = fmt.Sprintf("%d 孔板", plate.Format)
							}
						}
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Gap(float32(tok.Spacing4) * 0.5)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(plateTitle).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
								meta := fmt.Sprintf("%d 孔板 · 已排 %d 孔", plate.Format, len(plate.WellGroups()))
								if plate.Topology == "rack_1d" {
									meta = fmt.Sprintf("%d 联管 / 泳道 · 已排 %d 位", geometry.Rows*geometry.Columns, len(plate.WellGroups()))
								}
								if len(v.ExpandedWells) > 0 {
									meta += fmt.Sprintf(" · 当前已选 %d 孔", len(v.ExpandedWells))
								}
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(meta).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum")).
									ContentTransition(theme.NumericRoll(false))
							})
							ui.Spacer()
						})
						overlayZoom := zoom * 1.2
						if geometry.Rows*geometry.Columns > 96 {
							overlayZoom = zoom
						}
						// TODO(mygo 1.0): .MaxWidth(float32(tok.Spacing48) * 19) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.ScrollView().Style(style.Overflow(style.ScrollBoth), style.MaxWidth(float32(tok.Spacing48)*19), style.MaxHeight(580)).Children(func() {
							plateui.View(plateui.Props{
								Wells: wells, Rows: geometry.Rows, Cols: geometry.Columns,
								Topology: plate.Topology, Roles: plate.Roles,
								Interactive: canEdit,
								SelectedIDs: v.ExpandedWells,
								OnSelect: func(ids []string) {
									if canEdit {
										v.ExpandedWells = ids
									}
								},
								ColorBy: colorBy, FactorKey: factorKey, GroupIndex: idxMap, GroupLabels: lblMap,
								Zoom: overlayZoom, State: &v.overlayPlateState,
							})
						})
					})
				})

				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if canEdit {
					v.renderPlateFloatingBar(plate, ownerStepID, v.ExpandedWells, func(next []string) {
						v.ExpandedWells = next
					}, true, zoom, closeOverlay)
				} else {
					ui.Row().Style(style.Justify(style.Center)).Children(func() {
						if components.Button("关闭放大视图", components.ButtonSecondary).Clicked() {
							closeOverlay()
						}
					})
				}
			})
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
		return theme.LightTokens().Text
	}
	return theme.DarkTokens().Text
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
	// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1)), style.Padding(t.Space(3)), style.Radius(t.Space(1.5)), style.Background(style.Palette.
		Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border)).Children(func() {
		tok := theme.GetTokens(t)
		// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(spec.Descriptor.Title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(style.Palette.Text))
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, input := range spec.Descriptor.Inputs {
			if input.Name == "kind" || input.Name == "id" || input.Name == "schema" {
				continue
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
				// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1)), style.Padding(t.Space(1), 0)).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(genericPortLabel(input.Name)).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(style.Palette.TextMuted))
					switch input.Type {
					case "string", "reference", "artifact":
						if input.Type == "artifact" {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("结构化列表（在步骤工作台或源码中编辑）").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(style.Palette.TextMuted))
						} else {
							ui.TextInput(draft[input.Name]).Label(input.Name).Style(style.Width(style.Fill))
						}
					case "enum":
						ui.Select(draft[input.Name], input.Values)
					case "bool", "boolean":
						if bools[input.Name] == nil {
							b := false
							bools[input.Name] = &b
						}
						ui.Checkbox(bools[input.Name], "")
					case "int", "integer", "number", "decimal":
						kb := ui.KeyboardDecimal
						if input.Type == "int" || input.Type == "integer" {
							kb = ui.KeyboardNumber
						}
						ui.DecimalInput(draft[input.Name], "", "", "1").Keyboard(kb)
					case "quantity":
						// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2)), style.Align(style.Center)).Children(func() {
							ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
								ui.DecimalInput(draft[input.Name], "", "", "1").Label(input.Name).Keyboard(ui.KeyboardDecimal)
							})
							// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Width(float32(tok.Spacing48)*1.8), style.NoShrink(true)).Children(func() {
								ui.TextInput(draft[input.Name+"__unit"]).Label(input.Name + " unit").Style(style.Width(style.Fill))
							})
						})
					case "string[]":
						lists := v.moduleLists[moduleID]
						if lists == nil {
							lists = map[string][]string{}
							v.moduleLists[moduleID] = lists
						}
						items := lists[input.Name]
						// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
							remove := -1
							for i := range items {
								i := i
								// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(1)), style.Align(style.Center)).Children(func() {
									ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
										// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep items[i] in a *ui.Signal and pass it
										ui.TextInput(&items[i]).Label(fmt.Sprintf("%s[%d]", input.Name, i)).Style(style.Width(style.Fill))
									})
									// TODO(mygo 1.0): this handler changes remove, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
									ui.Button("删除").OnClick(func() {
										remove = i
									})
								})
							}
							if remove >= 0 {
								items = append(items[:remove], items[remove+1:]...)
							}
							// TODO(mygo 1.0): this handler changes items, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
							ui.Button("+ 添加一项").OnClick(func() {
								items = append(items, "")
							})
							lists[input.Name] = items
						})
					}
				})
				continue
			}
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(1)), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(genericPortLabel(input.Name)).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(style.Palette.TextMuted), style.Width(172))
				switch input.Type {
				case "string", "reference", "artifact":
					if input.Type == "artifact" {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("结构化列表（在步骤工作台或源码中编辑）").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(style.Palette.TextMuted))
					} else {
						ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
							ui.TextInput(draft[input.Name]).Label(input.Name).Style(style.Width(style.Fill))
						})
					}
				case "enum":
					ui.Select(draft[input.Name], input.Values)
				case "bool", "boolean":
					if bools[input.Name] == nil {
						b := false
						bools[input.Name] = &b
					}
					ui.Checkbox(bools[input.Name], "")
				case "int", "integer", "number", "decimal":
					ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						kb := ui.KeyboardDecimal
						if input.Type == "int" || input.Type == "integer" {
							kb = ui.KeyboardNumber
						}
						ui.DecimalInput(draft[input.Name], "", "", "1").Keyboard(kb)
					})
				case "quantity":
					ui.DecimalInput(draft[input.Name], "", "", "1").Label(input.Name).Keyboard(ui.KeyboardDecimal)
					ui.Box().Style(style.Width(96)).Children(func() {
						ui.TextInput(draft[input.Name+"__unit"]).Label(input.Name + " unit").Style(style.Width(style.Fill))
					})
				case "string[]":
					lists := v.moduleLists[moduleID]
					if lists == nil {
						lists = map[string][]string{}
						v.moduleLists[moduleID] = lists
					}
					items := lists[input.Name]
					ui.Column().Style(style.Gap(4), style.Grow(1)).Children(func() {
						remove := -1
						for i := range items {
							i := i
							ui.Row().Style(style.Width(style.Fill), style.Gap(4), style.Align(style.Center)).Children(func() {
								// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep items[i] in a *ui.Signal and pass it
								ui.TextInput(&items[i]).Label(input.Name)
								if components.IconButton(lucide.Trash(), "删除 "+input.Name, components.IconButtonCompact).Clicked() {
									remove = i
								}
							})
						}
						if remove >= 0 {
							items = append(items[:remove], items[remove+1:]...)
						}
						if components.Button("+ 添加", components.ButtonGhost).Clicked() {
							items = append(items, "")
						}
						lists[input.Name] = items
					})
				case "list", "object", "table", "object-list", "well-map", "geometry":
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("结构化列表（在步骤工作台或源码中编辑）").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(style.Palette.TextMuted))
				default:
					ui.TextInput(draft[input.Name])
				}
				if input.Description != "" {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("· "+input.Description).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(style.Palette.TextMuted))
				}
			})
		}
		if canEdit {
			btn := components.Button("保存", components.ButtonSecondary)
			if btn.Clicked() && v.OnUpdateModule != nil {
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
			}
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
	// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1)), style.Padding(t.Space(2)), style.Radius(t.Space(1)), style.Background(style.Palette.
		Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border)).Children(func() {
		// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(spec.Title).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(style.Palette.Text))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(fields) == 0 {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("暂无可预览的参数").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(style.Palette.TextMuted))
			return
		}
		limit := len(fields)
		if density == DensityCompact && limit > 3 {
			limit = 3
		}
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, input := range fields[:limit] {
			value := summaryFieldValue(data[input.Name])
			if value == "" {
				continue
			}
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(1)), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(input.Name).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(style.Palette.TextMuted), style.Width(112))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(value).Style(style.FontSize(float32(tok.TextData)), style.TextColor(style.Palette.Text))
			})
			if density == DensityFull && input.Description != "" {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(input.Description).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(style.Palette.TextMuted))
			}
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if limit < len(fields) {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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

func (v *View) emitAnyModuleEdit(moduleID string, props map[string]any) {
	if v.StepID != "" && v.OnUpdateStepBlock != nil {
		v.OnUpdateStepBlock(v.StepID, moduleID, props)
		return
	}
	if v.OnUpdateModule != nil {
		v.OnUpdateModule(moduleID, props)
		return
	}
	if v.Doc == nil || !v.Can(PermDocumentEdit) {
		return
	}
	source, err := v.Doc.UpdateModule(moduleID, props)
	if err != nil {
		return
	}
	if v.OnChange != nil {
		v.OnChange(source)
	}
}

func (v *View) emitModuleDirectiveEdit(moduleID, dirKey, dirVal string, props map[string]any) {
	if v.StepID != "" && v.OnUpdateStepBlock != nil {
		if len(props) > 0 {
			v.OnUpdateStepBlock(v.StepID, moduleID, props)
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
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Gap(float32(tok.Spacing4)), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if icon != nil {
				// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(icon).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(fg))
			}
			components.Text(label).SingleLine().TextColor(fg)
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
	seg          DocSegment
	isStepHeader bool
	stepNode     *StepNode
	stableKey    string
}

// expandSegmentsForStepContainers splits SegmentProse slices at heading-step headers and
// step-exit boundaries (`## 讨论` / `---`) purely for visual container grouping so every
// STEP and Sub-step renders inside ONE continuous indented layout container with unbroken
// guide rails across mixed prose + embedded components.
func expandSegmentsForStepContainers(source string, segs []DocSegment, stepTree *StepTree, activeByteOffset int) []visualFlowSeg {
	hasHeadingSteps := false
	if stepTree != nil {
		for _, sn := range stepTree.Flat {
			if sn.SourceKind == "heading" {
				hasHeadingSteps = true
				break
			}
		}
	}
	if !hasHeadingSteps {
		out := make([]visualFlowSeg, len(segs))
		for i, s := range segs {
			out[i] = visualFlowSeg{seg: s}
		}
		return out
	}

	var out []visualFlowSeg
	chunkCounts := map[string]int{}
	nextProseKey := func(startOff int) string {
		ownerKey := "root"
		if ow := StepOwnerAtOffset(stepTree, startOff); ow != nil {
			ownerKey = ow.ID
		}
		chunkCounts[ownerKey]++
		return fmt.Sprintf("prose-flow:%s:%d", ownerKey, chunkCounts[ownerKey])
	}

	for _, seg := range segs {
		if seg.Kind != SegmentProse {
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
			if strings.TrimSpace(txt) == "" && curStart != seg.Start {
				return
			}
			out = append(out, visualFlowSeg{
				seg: DocSegment{
					Kind:  SegmentProse,
					Index: seg.Index,
					Start: curStart,
					End:   end,
					Text:  txt,
				},
				stableKey: nextProseKey(curStart),
			})
		}

		for _, rawLine := range lines {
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
					// Exit any open step scope cleanly BEFORE the plain heading or `---` divider
					if StepOwnerAtOffset(stepTree, curStart) != nil {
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
		// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
		topSafe, rightSafe, bottomSafe, leftSafe := c.SafeArea()
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		_, winH := c.Size()
		if winH <= 0 {
			winH = 844
		}
		maxCardH := max(float32(tok.Spacing48)*3.8, winH-topSafe-bottomSafe-float32(tok.Spacing32))

		// TODO(mygo 1.0): .Background(tok.Scrim) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		scrim := ui.Box().Key("mb-fn-composer-scrim").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.Scrim)).
			Transition(theme.MobileOverlayFadeTransition())
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if scrim.Clicked() || scrim.OverlayShortcut(0, ui.KeyEscape) {
			v.CloseMobileFootnoteSheet(true)
			return
		}

		// Minimalist Linear/Apple-Notes keyboard-docked floating composer card strictly above safeBottom (IME).
		// TODO(mygo 1.0): .Left(leftSafe + float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Right(rightSafe + float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Right(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Bottom(bottomSafe + float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Bottom(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .MaxHeight(maxCardH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.DialogRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Shadow(tok.ShadowColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		card := ui.Column().Key("fn-mobile-sheet:"+fn.ID).Style(style.Position(style.Absolute), style.Left(leftSafe+float32(tok.Spacing12)), style.Right(rightSafe+float32(tok.Spacing12)), style.Bottom(bottomSafe+float32(tok.Spacing8)), style.MaxHeight(maxCardH), style.Radius(float32(tok.DialogRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 28, Spread: 0, Color: tok.ShadowColor}), style.Overflow(style.Clip)).Transition(theme.MobileComposerCardTransition())

		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		card.Clicked()
		card.Children(func() {
			// Single ultra-clean top bar: Cancel | Title | Delete + Save (zero boxed buttons)
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing16)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .MinHeight(float32(tok.Spacing32) + float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				cancelBtn := ui.ButtonBase().Key("fn-ms-done:"+fn.ID).
					Style(style.MinHeight(float32(tok.Spacing32)+float32(tok.Spacing4)), style.Padding(0, float32(tok.Spacing4)), style.Align(style.Center), style.Justify(style.Center)).Label("关闭批注编辑器")
				cancelBtn.Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("取消").Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.TextMuted), style.SingleLine(true))
				})
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
				if cancelBtn.Clicked() {
					v.CloseMobileFootnoteSheet(true)
					mygo.Haptics.Light()
					return
				}

				ui.Spacer()
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("批注 %d", fn.Number).
					Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true))
				ui.Spacer()

				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if editable {
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					delBtn := ui.ButtonBase().Key("fn-ms-del:"+fn.ID).
						Size(float32(tok.Spacing32)+float32(tok.Spacing4), float32(tok.Spacing32)+float32(tok.Spacing4)).
						Style(style.Radius(float32(tok.ControlRadius)), style.Align(style.Center), style.Justify(style.Center)).Label("删除批注")
					delBtn.Children(func() {
						// TODO(mygo 1.0): .TextColor(tok.DangerText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(lucide.Trash()).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(tok.DangerText))
					})
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
					if delBtn.Clicked() {
						v.deleteFootnoteByID(fn.ID)
						v.CloseMobileFootnoteSheet(false)
						mygo.Haptics.Warning()
						return
					}

					draft := v.ensureFootnoteDraft(fn.ID, fn.Body)
					// TODO(mygo 1.0): .MinHeight(float32(tok.Spacing32) + float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					saveBtn := ui.ButtonBase().Key("fn-ms-save:"+fn.ID).
						Style(style.MinHeight(float32(tok.Spacing32)+float32(tok.Spacing4)), style.Padding(0, float32(tok.Spacing4)), style.Align(style.Center), style.Justify(style.Center)).Label("保存批注")
					saveBtn.Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("保存").Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.SingleLine(true))
					})
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
					if saveBtn.Clicked() {
						v.commitFootnoteBody(fn.ID, *draft)
						v.CloseMobileFootnoteSheet(false)
						mygo.Haptics.Success()
						return
					}
				}
			})

			// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if editable {
				draft := v.ensureFootnoteDraft(fn.ID, fn.Body)
				// TODO(mygo 1.0): .MinHeight(float32(tok.Spacing48) * 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .MaxHeight(max(float32(tok.Spacing48)*2.5, maxCardH-float32(tok.Spacing48)-float32(tok.Spacing16))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ti := ui.TextAreaBase(draft).
					Placeholder("输入操作注意事项、试剂配制提示或踩坑提醒…").Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)*2), style.MaxHeight(max(float32(tok.Spacing48)*2.5, maxCardH-float32(tok.Spacing48)-float32(tok.Spacing16))), style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Background(tok.Surface))

				if v.footnoteFocusPending == fn.ID {
					ti.AutoFocus()
					v.footnoteFocusPending = ""
				}
				// TODO(mygo 1.0): an element's shortcuts are .OnShortcut(mods, key, fn) in 1.0, or .OnKey(func(ev ui.KeyEvent) bool { … }) returning whether it took the key; window-wide, ui.Shortcut(mods, key, fn)
				if ti.Shortcut(ui.Cmd, ui.KeyEnter) {
					v.commitFootnoteBody(fn.ID, *draft)
					v.CloseMobileFootnoteSheet(false)
					mygo.Haptics.Success()
					return
				}
			} else {
				ui.ScrollView().Key("fn-ms-ro:"+fn.ID).Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
