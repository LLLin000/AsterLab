// Package shell is the AsterLab natively drawn desktop frame: an Obsidian-grade
// peer split-pane workspace built on Onevra's sidebar shell with Ribbon + File Tree,
// Back/Forward history, drag-to-split TabGroups, companion drawer, and Ctrl+O/K palette.
package shell

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/LLLin000/AsterUI/tokens"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"asterlab-mygo-prototype/internal/nlengine"
	"asterlab-mygo-prototype/internal/nousadapter"
	"asterlab-mygo-prototype/internal/schedule"
	"asterlab-mygo-prototype/internal/syncengine"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"
	"asterlab-mygo-prototype/modules/runs"
	"github.com/LLLin000/AsterLab/pluginsdk"
	asternous "github.com/LLLin000/AsterNous"
	nousui "github.com/LLLin000/AsterNous/ui"
)

type Page int

const (
	Project Page = iota
	Design
	Protocol
	Run
	Notebook
	Tools
)

func (p Page) ShortLabel() string {
	switch p {
	case Tools:
		return "储藏室"
	case Design, Protocol, Run, Notebook:
		return "实验"
	}
	return "日程"
}

func (s *Shell) PageName() string {
	switch s.Page {
	case Tools:
		return "tools"
	case Design, Protocol, Run, Notebook:
		return "design"
	}
	return "project"
}

func (p Page) Label() string {
	switch p {
	case Tools:
		return "储藏室"
	case Design, Protocol, Run, Notebook:
		return "实验文档"
	}
	return "实验日程"
}

type ExperimentStage string

const (
	StageDraft      ExperimentStage = "draft"
	StageReady      ExperimentStage = "ready"
	StageInProgress ExperimentStage = "in_progress"
	StageCompleted  ExperimentStage = "completed"
)

// CalendarDayStep describes one step projected onto a day for Day View
// parallel swimlanes and direct duration/time manipulation.
type CalendarDayStep struct {
	StepID           string
	Title            string
	DateYMD          string // projected date for this step
	DayOffset        int
	AtHHMM           string // explicit or cascaded HH:MM (empty if unscheduled time)
	StartMin         int    // minutes from midnight (0..1440), -1 if untimed
	HasDuration      bool   // NEVER fabricate duration when false!
	DurationMin      int    // >0 only when HasDuration == true
	DurationInferred bool   // true when inferred live from step prose via step-time-kb
	HandsOnSec       int    // active bench seconds (wait NEVER included)
	WaitSec          int    // incubation/wait seconds
	Overnight        bool   // true for overnight wait steps
	FollowupHint     string // e.g. "1d" follow-up offset (not duration)
	ActionKind       string // "hands_on" (default) or "wait"
	Status           string // "todo" / "in_progress" / "done"
}

type ExperimentItem struct {
	ID            string
	DesignID      string
	ActiveRunID   string
	FilePath      string
	Folder        string
	Title         string
	Date          string // YYYY-MM-DD
	Stage         ExperimentStage
	Summary       string
	GapHint       string
	StartHour     float32
	DurationMin   int
	FileName      string
	ResumeStepID  string
	StepID        string
	StepTitle     string
	IsDerivedStep bool
	ForecastLabel string
	ActionKind    string
	DayBadge      string
	SpanDays      int
	Duration      string // e.g. "14d", "4h"
	EndDateYMD    string // max(date + duration, maxStepDate)
	StartTimeSet  bool   // true ONLY when explicit start_time or step at is set
	DaySteps      []CalendarDayStep
}

type DesignItem struct{ ID, Title, Meta string }
type RecentRun struct{ ID, Title, Meta string }

const (
	SyncImagePolicyPreviewOnly    = string(syncengine.PolicyPreviewOnly)
	SyncImagePolicyThreshold      = "threshold"
	SyncImagePolicyAlwaysOriginal = string(syncengine.PolicyAlwaysOriginal)
)

const (
	SyncProviderLAN      = "lan"
	SyncProviderWebDAV   = "webdav"
	SyncProviderOneDrive = "onedrive"
	SyncProviderGDrive   = "gdrive"
)

// NormalizeSyncProvider maps empty/unknown sync provider strings to canonical keys.
func NormalizeSyncProvider(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case SyncProviderLAN:
		return SyncProviderLAN
	case SyncProviderOneDrive:
		return SyncProviderOneDrive
	case SyncProviderGDrive, "google_drive", "google":
		return SyncProviderGDrive
	default:
		return SyncProviderWebDAV
	}
}

// LANPeerView describes one paired LAN peer device shown in Settings → 同步.
type LANPeerView struct {
	DeviceID   string
	DeviceName string
	PairedAt   string
	LastSyncAt string
}

// LANAdapterOption describes one local IPv4 network interface offered in the LAN host adapter switcher.
type LANAdapterOption struct {
	Name      string
	IP        string
	Preferred bool
}

// SyncSettings holds LAN direct sync and WebDAV / OneDrive / Google Drive connection
// parameters, tamper alerts, and the dual-track scientific image download policy.
type SyncSettings struct {
	Provider             string // "lan" | "webdav" | "onedrive" | "gdrive"
	Enabled              bool
	Endpoint             string
	Username             string
	Password             string
	RemotePath           string
	AutoIntervalMin      int
	ImagePolicy          string // "preview_only" | "threshold" | "always_original"
	ImageThresholdMB     int    // 1 | 2 | 5 | 10
	WiFiOnlyOriginals    bool
	OAuthClientID        string
	OAuthAuthorized      bool
	OAuthAccountHint     string
	OAuthUserCode        string
	OAuthVerifyURL       string
	OAuthPending         bool
	LANHostRunning       bool
	LANHostAddr          string
	LANPreferredIP       string
	LANAdapterCandidates []LANAdapterOption
	LANPairingCode       string
	LANPairingURI        string
	LANPairingQRMatrix   [][]bool
	LANPairingExpiresAt  string
	LANTLSFingerprint    string
	LANPeerTarget        string
	LANPeerCode          string
	LANConnectedHost     string
	LANPairedPeers       []LANPeerView
	TamperAlertCount     int
	TamperAlertSummary   string
	CloudBetaExpanded    bool
}

// PaletteCageItem is a lightweight vivarium cage entry indexed by Ctrl+O / Ctrl+K.
type PaletteCageItem struct {
	ID       string
	Code     string
	Species  string
	Strain   string
	Count    int
	Location string
	Project  string
}

// ExternalReagentPreview holds a decoupled reagent metadata preview returned by
// host-side on-demand external lookup for display inside Ctrl+O Quick Switcher.
type ExternalReagentPreview struct {
	Name                string
	Vendor              string
	CatalogNo           string
	CAS                 string
	RRID                string
	MolecularFormula    string
	MolecularWeight     string
	StorageTemp         string
	LightSensitive      bool
	PackQty             float64
	PackUnit            string
	VolumeNote          string
	ShelfLifeDays       int
	OpenedShelfLifeDays int
	ProductURL          string
	SDSURL              string
	Notes               string
	ItemType            string // "" | "reagent" | "biosample"
	SampleKind          string // "" | "细胞株" | "质粒" | "菌株" | "组织"
	AdapterName         string // e.g. "CST 专精适配", "Addgene 直连", "Cellosaurus API", "碧云天 · 本地粘贴解析"
	AdapterTier         string // "api" | "direct" | "paste"
	SourceLabel         string
	Sources             map[string]string // "api" | "jsonld" | "kb_model" | "url_rule"
	FromCache           bool
	NeedsTextPaste      bool
	Notice              string
}

// NormalizeImagePolicy maps syncengine.DownloadPolicyMode or UI policy values into canonical UI keys.
func NormalizeImagePolicy(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case SyncImagePolicyPreviewOnly:
		return SyncImagePolicyPreviewOnly
	case SyncImagePolicyAlwaysOriginal:
		return SyncImagePolicyAlwaysOriginal
	case SyncImagePolicyThreshold, string(syncengine.PolicyThresholdBytes), "":
		return SyncImagePolicyThreshold
	default:
		return SyncImagePolicyThreshold
	}
}

// IsNutstore reports whether Endpoint points to Nutstore (jianguoyun.com), which triggers auto-throttling.
func (cfg SyncSettings) IsNutstore() bool {
	return strings.Contains(strings.ToLower(strings.TrimSpace(cfg.Endpoint)), "jianguoyun.com")
}

// ToDownloadPolicy converts UI SyncSettings into the syncengine.DownloadPolicy contract.
func (cfg SyncSettings) ToDownloadPolicy(isMobile bool) syncengine.DownloadPolicy {
	var mode syncengine.DownloadPolicyMode
	switch NormalizeImagePolicy(cfg.ImagePolicy) {
	case SyncImagePolicyPreviewOnly:
		mode = syncengine.PolicyPreviewOnly
	case SyncImagePolicyAlwaysOriginal:
		mode = syncengine.PolicyAlwaysOriginal
	default:
		mode = syncengine.PolicyThresholdBytes
	}
	mb := cfg.ImageThresholdMB
	switch mb {
	case 1, 2, 5, 10:
	default:
		mb = 2
	}
	return syncengine.DownloadPolicy{
		Mode:                 mode,
		ThresholdBytes:       int64(mb) << 20,
		WiFiOnlyForOriginals: cfg.WiFiOnlyOriginals,
		IsMobile:             isMobile,
	}
}

// SyncStateSummary exposes live WebDAV sync telemetry and local originals cache footprint.
type SyncStateSummary struct {
	Status                string // "" | "idle" | "syncing" | "synced" | "error" | "conflict"
	LastSyncText          string
	PendingCount          int
	LocalOriginalsCacheMB float64
	ErrorText             string
}

// SyncConflictItem describes one preserved `.sync-conflict-*` copy awaiting user resolution.
type SyncConflictItem struct {
	RelPath           string
	ConflictPath      string
	DetectedAt        string
	Title             string
	LocalDeviceLabel  string
	LocalModTime      string
	LocalSizeBytes    int64
	LocalPreview      string
	RemoteDeviceLabel string
	RemoteModTime     string
	RemoteSizeBytes   int64
	RemotePreview     string
}

// DiagnosticItem renders one graded scientific or structural diagnostic in the companion drawer.
type DiagnosticItem struct {
	Code         string
	Severity     string // "blocking" | "needs_confirmation" | "advisory"
	Path         string
	Message      string
	NextAction   string
	PantryItemID string
}

type tabDragPayload struct {
	PaneID string
	TabID  string
	Tab    WorkspaceTab
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// Shell owns AsterLab's window-level Obsidian workspace state.
type Shell struct {
	Project     string
	Projects    []string
	Designs     []DesignItem
	RecentRuns  []RecentRun
	Experiments []ExperimentItem
	Selected    string
	Page        Page
	Loading     bool
	Error       string

	ActiveTimers   []runs.ActiveTimer
	TimersExpanded bool
	OnTimerSelect  func(runID string)
	OnSelect       func(string)
	OnProject      func(string)
	OnRunSelect    func(string)
	OnPage         func(Page)
	OnSidebar      func(bool)

	Query                     string
	SelectedDate              string
	TodayDate                 string
	CurrentHour               float32
	CalendarMode              int    // 0 = Month Grid, 1 = Week Time Grid, 2 = Day Parallel Swimlanes
	CalendarCursor            string // YYYY-MM-DD (month / week / day anchor)
	CalendarEvents            []schedule.Event
	CalendarDomainFilter      schedule.Filter
	calFilterInited           bool
	OnOpenScheduleEvent       func(ev schedule.Event)
	OnToggleScheduleEventDone func(ev schedule.Event)
	OnCreateReagentForDate    func(dateYMD string)
	OnCreateAnimalForDate     func(dateYMD string)
	OnOpenLabGallery          func()
	// 3-Zoom Calendar & Day View direct manipulation hooks:
	OnCalendarSetStartTime       func(relPath, dateYMD, startHHMM string)
	OnCalendarStepUpdateDuration func(relPath, stepID string, durationMin int)
	OnCalendarStepUpdateAt       func(relPath, stepID, atHHMM string)
	OnCalendarStepToggleMode     func(relPath, stepID, nextMode string)
	OnCalendarOpenStep           func(relPath, stepID string)
	DayPopoverOpen               bool
	DayPopoverDate               string
	calAnimDir                   int
	lastDayClickYMD              string
	lastDayClickAt               time.Time
	weekHoverOn                  bool
	weekHoverX                   float32
	weekHoverY                   float32
	weekHoverDay                 int
	weekHoverMins                int
	weekHoverSnapped             bool
	weekUntimedDrag              weekUntimedDragState
	weekAxisBounds               ui.Rect
	weekAxisRepaint              func()
	dayDrag                      dayStepDragState
	dayAxisBounds                ui.Rect
	dayAxisRepaint               func()
	dayUntimedDrag               dayUntimedDragState

	ShowAllRuns              bool
	OnContinue               func()
	OnCreate                 func()
	OnCreateForDate          func(dateYMD string)
	OnCreateForDateTime      func(dateYMD, startTimeHHMM string)
	OnOpenTemplatePicker     func(dateYMD string)
	OnOpenExperiment         func(ExperimentItem)
	OnOpenIntent             func(OpenExperimentIntent)
	OnPreviewReschedule      func(relPath, newDateYMD, newStartHHMM string) string
	OnRescheduleExperiment   func(relPath, newDateYMD, newStartHHMM string)
	OnQuickStartRun          func(designID string)
	TodayAgenda              vault.TodayAgendaProjection
	TodayAgendaOpen          bool
	HomeDate                 string
	HomePins                 []HomePinItem
	HomeAgendaForDate        func(targetDate, now time.Time) vault.DayAgendaProjection
	OnOpenHomePin            func(pin HomePinItem)
	OnRemoveHomePin          func(pinID string)
	OnPinToHome              func(kind, target, subTarget, label string)
	OnCreateBlank            func()
	OnOpenWorkbench          func(toolID, subTarget string)
	ActiveWorkbenchTool      string
	ActiveWorkbenchSubTarget string
	rescheduleOpen           bool
	rescheduleRelPath        string
	rescheduleTitle          string
	rescheduleDate           string
	rescheduleTime           string
	OnInspectDesign          func(designID string)
	OnImport                 func()
	// Quick-action hooks surfaced in Ctrl+P Command Palette.
	OnOpenKRTModal    func()                    // open editable Key Resources Table (KRT) modal
	OnExportActiveDoc func(format string) error // export active document as md|html|pdf|docx|krt
	OnQuickLANSync    func()                    // open/trigger LAN sync and pairing QR
	OnQuickNewReagent func()                    // quick-add new reagent
	OnUnifiedImport   func()                    // unified import router by file extension
	Content           func()

	// Peer split-tree state
	RootPane     *PaneNode
	ActivePaneID string
	Tabs         []WorkspaceTab
	ActiveTabID  string
	History      []NavEntry
	HistoryIdx   int
	SplitOpen    bool
	SplitPct     float32
	SecondaryTab *WorkspaceTab
	paneSeq      uint64
	tabSeq       uint64
	middleHeld   map[string]bool

	// Right companion drawer (Outline + Calc/Timers, collapsed by default)
	RightOpen                bool
	RightTab                 int
	RightCalendarMode        int    // 0 = Day (default), 1 = Week, 2 = Month
	RightCalendarDateYMD     string // YYYY-MM-DD focused in live right-sidebar calendar
	rightCalAnchorRel        string
	rightCalAnchorDate       string
	LiveDocSchedule          *LiveDocCalendarSnapshot
	rightCalRevSig           *ui.Signal[uint64]
	rightCalDrag             rightCalResizeDrag
	ActiveRightPluginID      string
	PluginRegistry           *pluginsdk.Registry
	selectedSettingsPluginID string
	pluginSettingsUIRev      int
	pluginSettingsUISig      *ui.Signal[int]
	pluginPermExpanded       map[string]bool
	pluginRevSig             *ui.Signal[uint64]
	pluginUnsub              func()
	lastPluginThemeKey       string
	RightCalc                RightCalcState
	BenchTimer               BenchTimerState
	PantryItems              []QuickPantryItem
	OutlineSteps             []OutlineItem
	OutlineOnlySteps         bool
	PaletteOpen              bool
	PaletteMode              string // "" (Ctrl+O all) | "files" | "pantry" | "vivarium" | "commands" (Ctrl+P/K) | "templates" | "export" | "theme"
	PaletteQuery             string
	PaletteCursor            int
	PaletteCommands          []PaletteCommand
	DataRevision             uint64 // monotonic counter bumped on any vault/pantry/vivarium/calendar mutation

	// On-demand external reagent lookup callbacks (Ctrl+O Quick Switcher & Settings).
	ExternalLookupOffline       bool
	OnClassifyReagentQuery      func(query string) bool // pure local 0ms check (catalog#/CAS/RRID/URL)
	OnLookupExternalReagent     func(query string, done func(ExternalReagentPreview, error))
	OnPrefillNewReagent         func(p ExternalReagentPreview) // open add-reagent modal prefilled
	OnInsertReagentRef          func(p ExternalReagentPreview) // insert @reagent into active experiment
	OnExternalLookupModeChanged func(offline bool)
	extLookupLoading            bool
	extLookupQuery              string
	extLookupErr                string
	extLookupPreview            *ExternalReagentPreview
	extLookupSeq                uint64

	// Vault tree & file lifecycle callbacks
	VaultTree                 *vault.TreeNode
	VaultFiles                []vault.FileEntry
	VaultFolders              []string
	TemplateFolder            string
	OnSetTemplateFolder       func(folderRel string)
	OnInsertTemplate          func(templateRelPath string)
	OnSeedDefaultTemplates    func()
	PaletteCages              []PaletteCageItem
	OnOpenVivariumCage        func(cageID string)
	FolderTemplates           map[string]string
	OnSetFolderTemplate       func(folderRel, templateRel string)
	SelectedTreePath          string
	CreateTargetFolder        string
	CreateTargetTemplate      string
	VaultSettingsOpen         bool
	Layers                    kit.LayerStack
	Commands                  *kit.CommandRegistry
	Toasts                    *kit.ToastQueue
	RenderPantryInspector     func(tok theme.Tokens)
	SettingsView              SettingsState
	AboutMonochromeLogo       bool
	ThemeSource               string // system | light | dark
	TextScale                 float32
	Density                   string // comfortable | compact
	ReduceMotion              bool
	DefaultOpenMode           string // edit | read
	DefaultProjectDir         string
	DefaultPlateFormat        int
	DefaultExcessPct          int
	AutoArchiveAssets         bool
	Hotkeys                   map[string]string
	HotkeyFilter              string
	hotkeyConflictSpecID      string
	hotkeyConflictAcc         string
	hotkeyConflictOtherID     string
	hotkeyConflictOtherAction string
	ThemePreset               string // paper | warm | amber | zinc | darkroom
	lastLightPreset           string
	LiquidGlass               bool
	themeLookInited           bool
	tabScrollGen              map[string]int
	tabScrollApplied          map[string]string
	openShellMenus            int
	ForceMobilePreview        bool
	MobileDrawer              string // "" | "tree" | "outline"
	MobilePullAction          string // palette | new_exp | calc | tree
	MobileAutoHideDock        bool
	MobileEditToolbar         bool
	MobileTabSwitcherOpen     bool
	MobileMenuSheetOpen       bool
	MobileNousSheetOpen       bool
	MobileMaterialsOpen       bool
	MobileKeyboardOpen        bool
	MobileDockForceNav        bool
	MobileDockHidden          bool
	MobileDrawerProgress      float32
	MobileSwipeKind           string
	MobilePullOffset          float32
	mobileLastDrawerKind      string
	mobilePrefsInited         bool
	mobileScrollStates        map[string]*ui.ScrollState
	mobileLastScrollY         map[string]float32
	VaultPathInput            string
	HideAssetsInTree          bool
	TrashItems                []vault.TrashItem
	VaultLauncherOpen         bool
	VaultLauncherName         string
	VaultLauncherParent       string
	VaultLauncherSeedDemo     bool
	VaultLauncherErr          string
	IsTempSandboxVault        bool
	RecentVaults              []RecentVaultEntry
	folderOpen                map[string]bool
	renamingRelPath           string
	renameDraft               string
	renameSelectedRel         string
	newFolderDialogOpen       bool
	newFolderParent           string
	newFolderName             string

	// Status Bar & Companion Diagnostics / Search fed by host
	StatusSaveLabel        string
	StatusMetaLabel        string
	statusMetaSig          *ui.Signal[string]
	StatusWarnLabel        string
	AppVersion             string
	BuildCommit            string
	UpdateStatus           string // "" | "checking" | "up_to_date" | "available" | "downloading" | "restarting" | "error"
	UpdateLatestVersion    string
	UpdateNotes            string
	UpdateDownloadURL      string
	UpdateErr              string
	UpdateIncludePre       bool
	UpdateAutoCheck        bool
	OnCheckUpdate          func()
	OnInstallUpdate        func()
	OnOpenUpdatePage       func()
	CrashNotice            string
	OnDismissCrashNotice   func()
	FeedbackOpen           bool
	FeedbackMode           bool
	FeedbackCategory       string
	FeedbackText           string
	FeedbackIncludeLogs    bool
	FeedbackStatus         string
	OnExportDiagBundle     func()
	OnCopyFeedbackReport   func()
	OnSubmitFeedback       func()
	OnStartFeedbackPick    func()
	OnOpenFeedbackQueue    func()
	WelcomeOpen            bool
	OnOnboardingChoice     func(choice string)
	TourOpen               bool
	TourStep               int
	tourAutoOpenedRight    bool
	OnOpenUserGuide        func()
	inSplitViewRoot        bool
	GlobalSearchOpen       bool
	GlobalSearchQuery      string
	GlobalSearchLastQuery  string
	GlobalSearchCursor     int
	GlobalSearchHits       []vault.SearchHit
	OnGlobalSearch         func(string) []vault.SearchHit
	OnOpenSearchHit        func(relPath, query string)
	VaultTimers            []vault.VaultTimerEntry
	CurrentDocRelPath      string
	CurrentBacklinks       []vault.LinkRef
	CurrentDiagnostics     []DiagnosticItem
	CurrentDocSuggestions  []DocSuggestionItem
	CurrentRelatedDocs     []RelatedDocItem
	CurrentMatchedReagents []MatchedReagentItem
	OnApplyDocSuggestion   func(DocSuggestionItem)
	drawerExpandAllSugs    bool
	drawerOutlineCollapsed bool
	drawerLinksToggled     bool
	drawerLinksExpanded    bool
	CurrentSnapshots       []vault.SnapshotMeta
	OnRestoreSnapshot      func(relPath, snapshotID string)

	OnActivateTab            func(WorkspaceTab)
	OnSelectOutlineStep      func(stepID string)
	OnLocatePantry           func(itemID string)
	OnDeductPantryItem       func(itemID string)
	OnVaultCreateFile        func(folderRel, dateYMD string)
	OnVaultCreateFolder      func(parentRel, name string)
	OnVaultRename            func(relPath, newName string)
	OnVaultMove              func(srcRel, destFolderRel string)
	OnVaultDuplicate         func(relPath, targetDate string)
	OnVaultSaveTemplate      func(relPath string)
	OnVaultDelete            func(relPath string)
	OnVaultRestoreTrash      func(trashName string)
	OnSetExperimentDate      func(relPath, dateYMD string)
	OnRevealInExplorer       func(relPath string)
	PinnedNotes              []string
	TreeFilterQuery          string
	VaultTagsByPath          map[string][]string
	OnTogglePinFile          func(relPath string)
	OnRefreshVault           func()
	OnCloseOtherTabs         func(paneID, keepTabID string)
	OnSendFileToNous         func(relPath string)
	OnOpenSystemFile         func(relPath string)
	OnOpenImageFile          func(relPath string)
	OnBacklinksForFile       func(relPath string) []vault.LinkRef
	OnPickVaultPath          func() string
	OnSwitchVaultPath        func(newPath string)
	OnSwitchVaultPathErr     func(newPath string) error
	OnCreateVault            func(targetPath string, seedDemo bool) error
	OnOpenSandboxVault       func()
	OnDismissVaultLauncher   func()
	OnRemoveRecentVault      func(vaultPath string)
	OnToggleHideAssets       func(hide bool)
	WatchIngestEnabled       bool
	WatchIngestDir           string
	WatchIngestStatus        string
	OnPickWatchDir           func() string
	OnSaveWatchIngest        func(enabled bool, dir string)
	OnScanWatchDirNow        func()
	SyncSettings             SyncSettings
	SyncState                SyncStateSummary
	SyncConflicts            []SyncConflictItem
	SyncConflictModalOpen    bool
	SyncConflictActiveIdx    int
	SyncAlertModalOpen       bool
	SyncAlertTitle           string
	SyncAlertMessage         string
	SyncAlertBullets         []string
	SyncAlertDetail          string
	SyncAlertKind            string // "tamper" | "revoked" | "error"
	SyncAlertCanRepair       bool
	SyncAlertCanRetry        bool
	syncAlertDetailExpanded  bool
	syncPrefsInited          bool
	syncPasswordVisible      bool
	cloudBetaUserSet         bool
	lanConnectOtherExpanded  bool
	lanQRCache               *lanQRCanvasCache
	OnSaveSyncSettings       func()
	OnTestSyncConnection     func()
	OnTriggerSyncNow         func()
	OnStartCloudOAuth        func(provider string)
	OnDisconnectCloudOAuth   func(provider string)
	OnClearOriginalsCache    func()
	OnResolveSyncConflict    func(relPath, conflictPath, choice string)
	OnToggleLANHost          func(enable bool)
	OnRefreshLANPairing      func()
	OnSelectLANAdapter       func(ip string)
	OnPairLANHost            func(target, code string)
	OnRevokeLANPeer          func(deviceID string)
	OnDisconnectLANPeer      func()
	OnSyncLANNow             func()
	OnVaultBackupZip         func()
	OnVaultRestoreZip        func()
	OnSettingsChanged        func()
	OnUndo                   func()
	OnRedo                   func()
	OnMobileDocToolbarAction func(tab WorkspaceTab, action string)
	// AsterNous live-document hooks (optional; nil falls back to reading the
	// active tab's file from VaultPathInput, not dirty, no reload callback).
	NousDocSource           func() string
	NousDocDirty            func() bool
	IsFileDirty             func(relPath string) bool
	IsDocumentSealed        func(relPath string) bool
	NousActiveSelection     func() string
	OnNousCommitted         func(newSource string)
	OnNousInsertAsterML     func(asterml string) error
	OnPickNousAttachments   func() ([]string, error)
	OnExportNousMarkdown    func(markdown string) (string, error)
	IsKRTModalOpen          func() bool
	nousMgr                 *nousui.SessionManager
	nousStore               *nousui.ChatStore
	nousCtrl                *nousadapter.LiveController
	nousAdvisor             *nlengine.SemanticAdvisor
	nousOpen                *ui.Signal[bool]
	nousDockedSettings      *ui.Signal[bool]
	nousStaticOrb           bool
	lastScientificPageCtx   asternous.ActivePageContext
	lastSyncedVaultTree     *vault.TreeNode
	previewMetaByPath       map[string]string
	RenderTabContent        func(*PaneNode, WorkspaceTab)
	RenderOutlineFooter     func(tok theme.Tokens)
	RenderMobileMaterials   func(tok theme.Tokens)
	MobileMaterialsCount    func() int
	RenderPantryContent     func()
	RenderGalleryContent    func()
	RenderSecondaryContent  func(WorkspaceTab)
	RenderOverlays          func()
	RenderPrepPad           func(tok theme.Tokens)
	PrepPadRenderP1         func(tok theme.Tokens, boundRelPath string) bool
	RenderRecoverySnapshots func(relPath string)
	ExternalModalOpen       bool
	IsExternalModalOpen     func() bool
	PrepPadOpen             bool
	PrepPadPage             int // 0 = P.1 备料, 1 = P.2 速算
	PrepPadPinned           bool
	PrepPadScratch          string
	PrepPadBoundRelPath     string
	OnTogglePrepPad         func(open bool)

	prepPadEl              ui.Element
	prepPadPrevFocusEl     ui.Element
	prepPadNeedFocus       bool
	prepPadScratchFocused  bool
	prepPadScratchComposing bool
	hostCtx                *ui.Context
	host                  *kit.ViewHost
	pool                  *kit.SignalPool
	hostActive            bool
	cachedThemeKey        string
	cachedTheme           *ui.Theme
	leftCollapsed         bool
	narrowAutoCollapsed   bool
	narrowUserExpandedAtW float32
	leftSidebarW          *ui.Signal[float32]
	rightDrawerW          *ui.Signal[float32]
	rightNousW            *ui.Signal[float32]
	hotkeySigs            map[string]*ui.Signal[ui.KeyShortcut]
	reschedDT             *ui.Signal[time.Time]
	reschedSyncKey        string
	splitRatios           map[string]*ui.Signal[float32]
	tabScrolls            map[string]*ui.ScrollState
	menuStates            map[string]*shellMenuState
	actionLastAt          map[string]time.Time
	fallbackFocusEl       ui.Element
	csvPreviewLimit       map[string]int
	csvPreviewCache       map[string]csvPreviewCacheEntry
	window                *kit.SidebarShell
	desktopWin            *mygo.Window
	mobileWin             *mygo.Window
}

// allowAction enforces a minimum cooldown window for rapid UI actions (e.g. accidental double-clicks
// on New Note / New Folder toolbar buttons) while remaining instant on first click.
func (s *Shell) allowAction(action string, cooldown time.Duration) bool {
	if s == nil || action == "" || cooldown <= 0 {
		return true
	}
	now := time.Now()
	if s.actionLastAt == nil {
		s.actionLastAt = make(map[string]time.Time, 8)
	}
	if prev, ok := s.actionLastAt[action]; ok && now.Sub(prev) < cooldown {
		return false
	}
	s.actionLastAt[action] = now
	return true
}

// ErrInsertPendingApproval is returned by OnNousInsertAsterML when AlwaysAskEdit
// opens the interactive approval modal instead of immediately mutating the document,
// so OnInsertAsterMLChecked returns false and does not prematurely mark the block inserted.
var ErrInsertPendingApproval = errors.New("已生成写入预览，请在确认弹窗中批准")

// BumpDataRevision increments the monotonic revision counter observed by caches
// such as Quick Switcher, Calendar, and companion drawers.
func (s *Shell) BumpDataRevision() {
	if s == nil {
		return
	}
	s.DataRevision++
}

// CanToggleNoteMode reports whether tab can toggle between ModeEdit and ModeLab.
// Non-note preview files (CSV/PDF/images), templates, and sealed experiments are guarded.
func (s *Shell) CanToggleNoteMode(tab *WorkspaceTab) bool {
	if s == nil || tab == nil || tab.Kind != TabFile {
		return false
	}
	if !vault.IsNoteFileName(tab.FilePath) {
		return false
	}
	if s.isTemplateRelPath(tab.FilePath) {
		return false
	}
	if s.IsDocumentSealed != nil && s.IsDocumentSealed(tab.FilePath) {
		return false
	}
	return true
}

// ToggleActiveNoteMode toggles ModeEdit <-> ModeLab on the active tab when allowed.
func (s *Shell) ToggleActiveNoteMode() bool {
	t := s.ActiveTab()
	if !s.CanToggleNoteMode(t) {
		return false
	}
	if t.Mode == ModeEdit {
		s.SetActiveTabMode(ModeLab)
	} else {
		s.SetActiveTabMode(ModeEdit)
	}
	return true
}

// AnyModalOpen reports whether any shell or host modal/dialog/popover currently covers the canvas,
// so underlying hover-tracking widgets (e.g. week-grid timeline) stay frozen behind overlays.
func (s *Shell) AnyModalOpen() bool {
	if s.ExternalModalOpen || (s.IsExternalModalOpen != nil && s.IsExternalModalOpen()) {
		return true
	}
	if s.hasOpenNousOverlay() {
		return true
	}
	if s.weekAllDayPopoverOpen() {
		return true
	}
	if s.layerArbiter().HasBlockingCanvas() {
		return true
	}
	return s.VaultSettingsOpen || s.PaletteOpen || s.MobileMenuSheetOpen ||
		s.MobileNousSheetOpen || s.MobileMaterialsOpen || s.DayPopoverOpen || s.VaultLauncherOpen ||
		s.newFolderDialogOpen || s.isDeleteFolderDialogOpen() || s.FeedbackOpen || s.WelcomeOpen || s.GlobalSearchOpen
}

// NewWindow creates the AsterLab window with Ribbon + File Tree on the left
// and the slim companion drawer (collapsed by default) on the right.
// On native iOS / Android, it mounts a chromeless mobile window without desktop sidebar chrome.
func (s *Shell) NewWindow() *kit.SidebarShell {
	s.EnsureTabs()
	if runtime.GOOS == "ios" || runtime.GOOS == "android" {
		s.window = nil
		s.desktopWin = nil
		s.mobileWin = mygo.NewWindow(mygo.WindowOptions{
			Title:   "AsterLab",
			Content: ui.View(s.mobileRootView),
		})
		return nil
	}
	mobilePreviewEnv := strings.ToLower(strings.TrimSpace(os.Getenv("ASTERLAB_MOBILE_PREVIEW")))
	if mobilePreviewEnv != "" && mobilePreviewEnv != "0" && mobilePreviewEnv != "false" {
		s.ForceMobilePreview = true
		if s.TextScale <= 0 {
			// Pin mobile preview to exact 1.00x (matching Obsidian iPhone proportions) so Windows
			// desktop accessibility TextScaleFactor (e.g. 120%) never inflates phone preview captures.
			s.TextScale = 1.0
		}
		clientW, clientH := 402, 874
		lookPart := mobilePreviewEnv
		sizePart := ""
		if idx := strings.Index(mobilePreviewEnv, ":"); idx >= 0 {
			lookPart = strings.TrimSpace(mobilePreviewEnv[:idx])
			sizePart = strings.TrimSpace(mobilePreviewEnv[idx+1:])
		} else if strings.Contains(mobilePreviewEnv, "x") {
			sizePart = mobilePreviewEnv
			lookPart = "ios"
		}
		switch lookPart {
		case "android", "material":
			mobile.SetLook(mobile.Material)
			clientW, clientH = 412, 915
		default:
			mobile.SetLook(mobile.Cupertino)
		}
		if parts := strings.Split(sizePart, "x"); len(parts) == 2 {
			if pw, err1 := strconv.Atoi(strings.TrimSpace(parts[0])); err1 == nil && pw >= 320 && pw <= 670 {
				if ph, err2 := strconv.Atoi(strings.TrimSpace(parts[1])); err2 == nil && ph >= 560 && ph <= 1200 {
					clientW, clientH = pw, ph
				}
			}
		}
		// Compensate for Win32 window frame chrome (~16x39 DIPs) so contentBounds matches target phone DIPs.
		winW, winH := clientW, clientH
		if runtime.GOOS == "windows" {
			winW += 16
			winH += 39
		}
		s.desktopWin = mygo.NewWindow(mygo.WindowOptions{
			Title:           fmt.Sprintf("AsterLab Mobile (%dx%d)", clientW, clientH),
			StateKey:        fmt.Sprintf("mobile-preview-%dx%d", clientW, clientH),
			BackgroundColor: "light-dark(#f9fafc, #11151d)",
			Width:           winW,
			Height:          winH,
			MinWidth:        360,
			MinHeight:       640,
			Content: ui.View(func() {
				s.EnsureTabs()
				s.SyncThemeLook()
				s.RenderSplitView()
			}),
		})
		return nil
	}
	s.window = kit.NewSidebarShell(kit.SidebarShellOptions{
		Title:        "AsterLab",
		SidebarWidth: 260,
		MinWidth:     900,
		MinHeight:    600,
		Theme:        theme.Window,
		SidebarContent: func() {
			s.withHost(func() {
				tok := s.SyncThemeLook()
				ui.Column().Style(
					style.Width(style.Fill), style.Height(style.Fill),
					style.Background(tok.SidebarBackground),
					style.BorderWidth(0, 1, 0, 0), style.BorderColor(tok.HairlineDivider),
				).Children(func() {
					ui.Box().Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0)).Children(func() {
						s.navigation()
					})
					ui.Box().Style(style.Padding(float32(tok.Spacing8))).Children(func() {
						s.navigationFooter()
					})
				})
			})
		},
		Content: func() {
			s.withHost(func() {
				tok := s.SyncThemeLook()
				ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					ui.Column().Style(style.Grow(1), style.Height(style.Fill), style.MinWidth(0)).Children(func() {
						if s.leafCount() > 1 {
							ui.Box().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8))).Children(func() {
								s.topChromeBar()
							})
						}
						ui.Box().Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0)).Children(func() {
							s.page()
						})
					})
					if s.RightOpen {
						s.renderDesktopRightDrawer(tok, s.desktopRightDrawerWidth(tok, 0))
					}
					s.renderDesktopRightRail(tok)
				})
			})
		},
	})
	s.desktopWin = mygo.NewWindow(mygo.WindowOptions{
		Title:           "AsterLab",
		StateKey:        "main",
		BackgroundColor: "light-dark(#f9fafc, #11151d)",
		TitleBarStyle:   mygo.TitleBarHidden,
		Width:           1480,
		Height:          920,
		MinWidth:        900,
		MinHeight:       600,
		Content: ui.View(func() {
			s.EnsureTabs()
			s.SyncThemeLook()
			s.RenderSplitView()
		}),
	})
	return s.window
}

func (s *Shell) ensureUI() (*kit.ViewHost, *kit.SignalPool) {
	if s.pool == nil {
		s.pool = kit.NewSignalPool()
	}
	if s.host == nil {
		s.host = &kit.ViewHost{}
	}
	return s.host, s.pool
}

func (s *Shell) signalPool() *kit.SignalPool {
	_, pool := s.ensureUI()
	return pool
}

func (s *Shell) withHost(fn func()) {
	if c := ui.Current(); c != nil {
		if s.hostCtx != c {
			s.hostCtx = c
			ui.Watch(c.SafeArea().Get, func(_, _ ui.Insets) {
				s.Invalidate()
			})
			ui.Watch(c.Size().Get, func(_, _ ui.Size) {
				s.Invalidate()
			})
		}
	}
	if s.hostActive {
		fn()
		return
	}
	host, _ := s.ensureUI()
	host.Render(func() {
		s.hostActive = true
		defer func() { s.hostActive = false }()
		fn()
	})
}

func (s *Shell) scrollStateFor(key string) *ui.ScrollState {
	if s.tabScrolls == nil {
		s.tabScrolls = map[string]*ui.ScrollState{}
	}
	if st, ok := s.tabScrolls[key]; ok {
		return st
	}
	st := ui.NewScrollState()
	s.tabScrolls[key] = st
	return st
}

func (s *Shell) splitRatioSignal(node *PaneNode) *ui.Signal[float32] {
	if s.splitRatios == nil {
		s.splitRatios = map[string]*ui.Signal[float32]{}
	}
	sig, ok := s.splitRatios[node.ID]
	if !ok || sig.Peek() != node.Ratio {
		sig = ui.NewSignal(node.Ratio)
		s.splitRatios[node.ID] = sig
		ui.Effect(func() {
			node.Ratio = sig.Get()
		})
	}
	return sig
}

func (s *Shell) mobileRootView() {
	c := ui.Current()
	c.SetTheme(theme.Window())
	s.page()
}

func (s *Shell) Invalidate() {
	if s.host != nil {
		s.host.Invalidate()
	}
	if s.desktopWin != nil {
		s.desktopWin.Invalidate()
	}
	if s.mobileWin != nil {
		s.mobileWin.Invalidate()
	}
}

// MyGoWindow returns the underlying native mygo.Window when mounted (nil in headless tests).
func (s *Shell) MyGoWindow() *mygo.Window {
	if s.desktopWin != nil {
		return s.desktopWin
	}
	return s.mobileWin
}

// LeftExpanded reports whether the left navigation sidebar is currently visible.
func (s *Shell) LeftExpanded() bool {
	return !s.leftCollapsed
}

// LeftSidebarWidth returns the current desktop left chrome width (fixed 40px ribbon
// plus the resizable file-tree width when expanded).
func (s *Shell) LeftSidebarWidth() float32 {
	if s == nil {
		return 0
	}
	const ribbonW = float32(40)
	if !s.LeftExpanded() {
		return ribbonW
	}
	if s.leftSidebarW != nil {
		if w := s.leftSidebarW.Peek(); w > 0 {
			return ribbonW + w
		}
	}
	return ribbonW + 260
}

// RightDrawerWidth returns the current desktop right drawer width (0 when closed).
func (s *Shell) RightDrawerWidth() float32 {
	if s == nil || !s.RightOpen {
		return 0
	}
	if s.RightTab == 3 || s.RightTab == RightTabPlugin {
		if s.rightNousW != nil {
			if w := s.rightNousW.Peek(); w > 0 {
				return w
			}
		}
		return 360
	}
	if s.rightDrawerW != nil {
		if w := s.rightDrawerW.Peek(); w > 0 {
			return w
		}
	}
	return 300
}

// InSplitViewRoot reports whether the current render is inside Shell.RenderSplitView chrome.
func (s *Shell) InSplitViewRoot() bool {
	return s != nil && s.inSplitViewRoot
}

// HorizontalSplitPaneCount returns the number of side-by-side leaf panes in the split tree.
func (s *Shell) HorizontalSplitPaneCount() int {
	if s == nil || s.RootPane == nil {
		return 1
	}
	var count func(n *PaneNode) int
	count = func(n *PaneNode) int {
		if n == nil {
			return 0
		}
		if n.First == nil && n.Second == nil {
			return 1
		}
		l := count(n.First)
		r := count(n.Second)
		if n.Vertical {
			if r > l {
				return r
			}
			return l
		}
		return l + r
	}
	if c := count(s.RootPane); c > 1 {
		return c
	}
	return 1
}

// SetLeftExpanded updates whether the left navigation sidebar is expanded.
func (s *Shell) SetLeftExpanded(expanded bool) {
	s.leftCollapsed = !expanded
	winW := s.currentDesktopWindowWidth()
	if expanded {
		s.narrowAutoCollapsed = false
		if winW > 0 && winW < 1040 {
			s.narrowUserExpandedAtW = winW
		}
		s.autoCollapseOppositeForNarrowDesktop(false)
	} else {
		s.narrowAutoCollapsed = false
		s.narrowUserExpandedAtW = 0
	}
	s.Invalidate()
}

// syncNarrowAutoCollapse gracefully collapses the left sidebar when a desktop window
// shrinks below 1020px while viewing a document tab, and restores it above 1040px.
func (s *Shell) syncNarrowAutoCollapse() {
	if s.PeekMobileLayout() {
		return
	}
	winW := s.currentDesktopWindowWidth()
	if winW <= 0 {
		return
	}
	if winW >= 1040 {
		s.narrowUserExpandedAtW = 0
		if s.narrowAutoCollapsed {
			s.narrowAutoCollapsed = false
			s.leftCollapsed = false
		}
		return
	}
	if winW < 1020 {
		tab := s.ActiveTab()
		if tab != nil && tab.Kind == TabFile && !s.leftCollapsed && s.narrowUserExpandedAtW == 0 {
			s.leftCollapsed = true
			s.narrowAutoCollapsed = true
		}
	}
}

func (s *Shell) activeUIContext() *ui.Context {
	if c := currentUIContext(); c != nil {
		return c
	}
	return s.hostCtx
}

func (s *Shell) currentDesktopWindowWidth() float32 {
	if c := s.activeUIContext(); c != nil {
		return c.Size().Peek().Width
	}
	return 0
}

// autoCollapseOppositeForNarrowDesktop prevents both sidebars from crushing the center
// document canvas when viewport width is narrower than 1040 DIP.
func (s *Shell) autoCollapseOppositeForNarrowDesktop(openingRight bool) {
	winW := s.currentDesktopWindowWidth()
	if winW <= 0 || winW >= 1040 {
		return
	}
	if openingRight && !s.leftCollapsed {
		s.leftCollapsed = true
	} else if !openingRight && s.RightOpen {
		s.RightOpen = false
	}
}

// topChromeBar draws the clean Obsidian window chrome bar:
// Back/Forward arrows + Search (Ctrl+K/O) + Companion Drawer toggle.
// Each peer split pane draws its own interactive tab bar cleanly right above its surface.
func (s *Shell) topChromeBar() {
	c := ui.Current()
	s.EnsureTabs()
	s.syncTourRightDrawer()
	tok := peekTokens(c)
	if s.leafCount() == 1 {
		if leaf := s.firstLeaf(s.RootPane); leaf != nil {
			s.renderPaneTabBar(tok, leaf)
			return
		}
	}

	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
		backBtn := components.IconButton(lucide.ArrowLeft(), "后退 (Alt+←)", components.ButtonGhost)
		backBtn.Disabled(!s.CanBack())
		backBtn.OnClick(func() {
			s.GoBack()
			s.Invalidate()
		})
		fwdBtn := components.IconButton(lucide.ArrowRight(), "前进 (Alt+→)", components.ButtonGhost)
		fwdBtn.Disabled(!s.CanForward())
		fwdBtn.OnClick(func() {
			s.GoForward()
			s.Invalidate()
		})

		ui.Spacer()

		if s.Loading {
			ui.Text("加载中…").Style(style.TextColor(tok.TextMuted), style.FontSize(float32(tok.TextMeta)), style.Shrink(0))
		}
		if s.Error != "" {
			ui.Text(s.Error).Style(
				style.TextColor(tok.Danger), style.FontSize(float32(tok.TextMeta)),
				style.SingleLine(true), style.Ellipsis("…"), style.MaxWidth(float32(tok.Spacing48)*5),
			)
		}

		rdBtn := components.IconButton(lucide.PanelRight(), "大纲与速算抽屉", components.ButtonGhost)
		if s.RightOpen {
			rdBtn.Style(style.Background(tok.AccentSoftBg))
		}
		rdBtn.OnClick(func() {
			s.ToggleRightDrawer()
		})
	})
}

func (s *Shell) navigationHeader() {
	ui.Spacer()
}

// UserNoteCount returns the number of user scientific notes/experiments in the Vault,
// strictly excluding `templates/` and non-note polyglot assets (CSV, PNG, PDF, etc.).
func (s *Shell) UserNoteCount() int {
	if s == nil {
		return 0
	}
	if len(s.VaultFiles) > 0 || s.VaultTree != nil {
		n := 0
		for _, f := range s.VaultFiles {
			if f.IsTemplate || f.IsAsset || !vault.IsNoteFileName(f.RelPath) {
				continue
			}
			n++
		}
		return n
	}
	n := 0
	for _, e := range s.Experiments {
		if !e.IsDerivedStep {
			n++
		}
	}
	return n
}

func (s *Shell) navigationFooter() {
	c := ui.Current()
	tok := peekTokens(c)
	label := fmt.Sprintf("AsterLab · %d 份笔记", s.UserNoteCount())
	ui.Text(label).Style(
		style.TextColor(tok.TextMuted), style.FontSize(float32(tok.TextMeta)),
		style.SingleLine(true), style.Ellipsis("…"),
	)
}

// PostUI runs fn on the UI thread when invoked from a background goroutine,
// falling back to direct execution on the UI thread or in headless tests.
func (s *Shell) PostUI(fn func()) {
	if fn == nil {
		return
	}
	if s == nil {
		fn()
		return
	}
	if cur := currentUIContext(); cur != nil {
		fn()
		return
	}
	if s.hostCtx != nil {
		s.hostCtx.Post(fn)
		return
	}
	fn()
}

func (s *Shell) handleGlobalShortcuts() {
	c := ui.Current()
	ui.Shortcut(0, ui.KeyEscape, func() {
		if s.dismissActiveNousOverlay() {
			s.Invalidate()
			return
		}
		if id, ok := s.UnwindTopOnEsc(s.prepPadScratchComposing); ok && id != "" {
			s.Invalidate()
			return
		}
	})
	s.bindHotkey("nav.left_sidebar", func() {
		s.SetLeftExpanded(!s.LeftExpanded())
	}, parsedHotkey{ui.Cmd, ui.KeyB})

	togglePalette := func(mode string) {
		sameFamily := (isPaletteSwitcherMode(mode) && isPaletteSwitcherMode(s.PaletteMode)) ||
			(isPaletteCommandMode(mode) && isPaletteCommandMode(s.PaletteMode))
		if s.PaletteOpen && sameFamily {
			s.closePalette()
		} else {
			s.openPalette(mode)
		}
	}
	// Obsidian-style split shortcuts without duplicate/conflicting bindings:
	// cmd.quick_switcher (Ctrl+O) -> Quick Switcher (全部 | 文件 | 试剂库 | 动物房, zero commands)
	// cmd.palette (Ctrl+P / Ctrl+K) -> Pure Command Palette (no tab bar)
	boundPaletteKeys := map[parsedHotkey]bool{}
	bindPaletteShortcut := func(hk parsedHotkey, mode string) {
		if boundPaletteKeys[hk] {
			return
		}
		boundPaletteKeys[hk] = true
		ui.Shortcut(hk.mods, hk.key, func() {
			togglePalette(mode)
		})
	}
	quickSwitcherUnbound := false
	var quickSwitcherKeys []parsedHotkey
	if s.Hotkeys != nil {
		if raw, explicit := s.Hotkeys["cmd.quick_switcher"]; explicit {
			if isUnboundHotkeySpec(raw) {
				quickSwitcherUnbound = true
			} else {
				quickSwitcherKeys = parseHotkeySpec(raw)
			}
		}
	}
	if !quickSwitcherUnbound {
		if len(quickSwitcherKeys) == 0 {
			quickSwitcherKeys = []parsedHotkey{{ui.Cmd, ui.KeyO}}
		}
		for _, hk := range quickSwitcherKeys {
			bindPaletteShortcut(hk, "")
		}
	}
	paletteUnbound := false
	paletteExplicit := false
	if s.Hotkeys != nil {
		if raw, explicit := s.Hotkeys["cmd.palette"]; explicit {
			paletteExplicit = true
			if isUnboundHotkeySpec(raw) {
				paletteUnbound = true
			}
		}
	}
	if !paletteUnbound {
		spec := s.HotkeyDisplay("cmd.palette")
		parsed := parseHotkeySpec(spec)
		if len(parsed) == 0 {
			parsed = []parsedHotkey{{ui.Cmd, ui.KeyP}}
		}
		for _, hk := range parsed {
			bindPaletteShortcut(hk, "commands")
		}
		if !paletteExplicit || strings.EqualFold(strings.TrimSpace(spec), "Ctrl+O / Ctrl+P") {
			bindPaletteShortcut(parsedHotkey{ui.Cmd, ui.KeyK}, "commands")
		}
	}

	s.bindHotkey("nav.global_search", func() {
		s.GlobalSearchOpen = !s.GlobalSearchOpen
		if s.GlobalSearchOpen {
			s.PaletteOpen = false
			s.GlobalSearchQuery = ""
			s.GlobalSearchLastQuery = ""
			s.GlobalSearchHits = nil
			s.GlobalSearchCursor = 0
			s.signalPool().String("global-search-query", &s.GlobalSearchQuery).Set("")
			s.refreshGlobalSearch()
		}
		s.Invalidate()
	}, parsedHotkey{ui.Cmd | ui.Shift, ui.KeyF})

	ui.Shortcut(ui.Cmd, ui.KeyTab, func() {
		s.CycleTabInActivePane(1)
	})
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyTab, func() {
		s.CycleTabInActivePane(-1)
	})

	s.bindHotkey("vault.new_exp", func() {
		if s.OnVaultCreateFile != nil {
			s.OnVaultCreateFile("", "")
			return
		}
		s.triggerCreateBlankExperiment()
	}, parsedHotkey{ui.Cmd, ui.KeyN})

	s.bindHotkey("tree.rename", func() {
		s.triggerTreeRenameShortcut()
	}, parsedHotkey{0, ui.KeyF2})

	s.bindHotkey("nav.right_drawer", func() {
		s.ToggleRightDrawer()
	}, parsedHotkey{ui.Cmd | ui.Shift, ui.KeyR})

	s.bindHotkey("nav.back", func() {
		s.GoBack()
	}, parsedHotkey{ui.Alt, ui.KeyLeft})
	ui.Shortcut(0, ui.KeyBack, func() {
		s.GoBack()
		s.Invalidate()
	})

	s.bindHotkey("nav.forward", func() {
		s.GoForward()
	}, parsedHotkey{ui.Alt, ui.KeyRight})
	ui.Shortcut(0, ui.KeyForward, func() {
		s.GoForward()
		s.Invalidate()
	})

	s.bindHotkey("tab.close", func() {
		if t := s.ActiveTab(); t != nil && !t.Pinned {
			s.CloseTabInPane(s.ActivePaneID, t.ID)
		}
	}, parsedHotkey{ui.Cmd, ui.KeyW})

	s.bindHotkey("pane.split_right", func() {
		if t := s.ActiveTab(); t != nil {
			cp := *t
			cp.ID = ""
			s.SplitPaneWithTab(s.ActivePaneID, cp, "right")
		}
	}, parsedHotkey{ui.Cmd, ui.KeyBackslash})

	s.bindHotkey("doc.toggle_mode", func() {
		if !s.AnyModalOpen() {
			s.ToggleActiveNoteMode()
		}
	}, parsedHotkey{ui.Cmd, ui.KeyE})

	s.bindHotkey("doc.materials_steno", func() {
		s.TogglePrepPad()
	}, parsedHotkey{ui.Alt, ui.KeyM})

	// Let native text editors (Source mode & focused text inputs) handle their own Cmd+Z / Cmd+Y
	// instead of hijacking and resetting the cursor position.
	canRouteUndo := func() bool {
		if t := s.ActiveTab(); t != nil && t.Kind == TabFile && t.Mode == ModeSource {
			return false
		}
		return c == nil || !c.FocusTakesText()
	}
	s.bindHotkey("doc.undo", func() {
		if canRouteUndo() && s.OnUndo != nil {
			s.OnUndo()
		}
	}, parsedHotkey{ui.Cmd, ui.KeyZ})
	s.bindHotkey("doc.redo", func() {
		if canRouteUndo() && s.OnRedo != nil {
			s.OnRedo()
		}
	}, parsedHotkey{ui.Cmd, ui.KeyY})
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ, func() {
		if canRouteUndo() && s.OnRedo != nil {
			s.OnRedo()
			s.Invalidate()
		}
	})

	s.bindHotkey("nav.calendar", func() {
		s.OpenCalendarTab()
	}, parsedHotkey{ui.Cmd, ui.Key1})

	s.bindHotkey("app.settings", func() {
		s.VaultSettingsOpen = !s.VaultSettingsOpen
	}, parsedHotkey{ui.Cmd, ui.KeyComma})

	ui.Shortcut(ui.Cmd, ui.KeyEqual, func() {
		s.StepUIScale(0.10)
	})
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyEqual, func() {
		s.StepUIScale(0.10)
	})
	ui.Shortcut(ui.Cmd, ui.KeyMinus, func() {
		s.StepUIScale(-0.10)
	})
	ui.Shortcut(ui.Cmd, ui.Key0, func() {
		s.TextScale = 0
		if ctx := s.activeUIContext(); ctx != nil {
			ctx.SetZoom(1.0)
		}
		s.SyncThemeLook()
		s.notifySettingsChanged()
		s.Invalidate()
	})
}

// StepUIScale adjusts the unified font+icon UI zoom by delta (clamped to [0.85, 1.50])
// using MyGo's native GPU vector zoom (c.SetZoom) and persists the choice into Vault settings.
func (s *Shell) StepUIScale(delta float32) {
	base := s.TextScale
	if base <= 0 {
		if ctx := s.activeUIContext(); ctx != nil && ctx.Zoom() > 0 {
			base = ctx.Zoom()
		} else {
			base = theme.EffectiveScale()
		}
	}
	next := float32(int((base+delta)*100+0.5)) / 100.0
	if next < 0.85 {
		next = 0.85
	}
	if next > 1.50 {
		next = 1.50
	}
	s.TextScale = next
	if ctx := s.activeUIContext(); ctx != nil {
		ctx.SetZoom(next)
	}
	s.SyncThemeLook()
	s.notifySettingsChanged()
	s.Invalidate()
}

// SetInitialThemeLook loads persisted appearance settings without letting first-frame
// defaults overwrite an explicitly saved LiquidGlass=false preference.
func (s *Shell) SetInitialThemeLook(preset string, liquidGlass bool) {
	if preset == "" || preset == "aurora" || preset == "obsidian" {
		preset = theme.PresetPaper
	}
	s.ThemePreset = preset
	s.LiquidGlass = liquidGlass
	s.themeLookInited = true
	theme.SetActiveLook(s.ThemePreset, s.LiquidGlass)
}

func currentUIContext() (c *ui.Context) {
	defer func() {
		if recover() != nil {
			c = nil
		}
	}()
	return ui.Current()
}

func peekTheme(c *ui.Context) *ui.Theme {
	if c == nil {
		return nil
	}
	return ui.Untrack(c.Theme)
}

func peekTokens(c *ui.Context) theme.Tokens {
	return theme.GetTokens(peekTheme(c))
}

type edgeFadeState struct{ left, right bool }

type pageLookKey struct {
	mobile  bool
	dark    bool
	preset  string
	glass   bool
	density string
}

func (s *Shell) currentPageLookKey(c *ui.Context) pageLookKey {
	tk := theme.GetTokens(c.Theme())
	return pageLookKey{
		mobile:  s.IsMobileLayout(),
		dark:    tk.Dark,
		preset:  tk.Preset,
		glass:   tk.LiquidGlass,
		density: tk.Density,
	}
}

func isValidLightPreset(preset string) bool {
	switch preset {
	case theme.PresetPaper, theme.PresetWarm, theme.PresetAmber, theme.PresetZinc:
		return true
	default:
		return false
	}
}

func (s *Shell) rememberLightPreset(preset string) {
	if s == nil {
		return
	}
	if isValidLightPreset(preset) {
		s.lastLightPreset = preset
	}
}

func (s *Shell) fallbackLightPreset() string {
	if s != nil && isValidLightPreset(s.lastLightPreset) {
		return s.lastLightPreset
	}
	return theme.PresetPaper
}

func (s *Shell) setNativeThemeSourceSafe(src mygo.ThemeSource) {
	if s != nil && (s.window != nil || s.desktopWin != nil || s.mobileWin != nil) {
		mygo.Theme.SetSource(src)
	}
}

// SyncThemeLook ensures Shell's ThemePreset ("paper" | "warm" | "amber" | "zinc" | "darkroom"),
// LiquidGlass, TextScale, and ReduceMotion are synced to package theme and installed on c.
// Switching to Light mode (or system mode resolving to Light) automatically falls back from
// dark-only PresetDarkroom to the last light preset (or PresetPaper) so polarity never sticks.
func (s *Shell) SyncThemeLook() theme.Tokens {
	c := currentUIContext()
	if !s.themeLookInited {
		s.themeLookInited = true
		if s.ThemePreset == "" || s.ThemePreset == "aurora" || s.ThemePreset == "obsidian" {
			s.ThemePreset = theme.PresetPaper
		}
		if !s.LiquidGlass {
			s.LiquidGlass = true
		}
	}
	if s.ThemePreset == "" || s.ThemePreset == "aurora" || s.ThemePreset == "obsidian" {
		s.ThemePreset = theme.PresetPaper
	}
	s.rememberLightPreset(s.ThemePreset)
	if s.ThemeSource == "light" && s.ThemePreset == theme.PresetDarkroom {
		s.ThemePreset = s.fallbackLightPreset()
		s.cachedTheme = nil
		s.cachedThemeKey = ""
	}
	theme.SetActiveLook(s.ThemePreset, s.LiquidGlass)
	theme.SetActiveDensity(s.Density)
	if c != nil {
		if s.TextScale > 0 {
			z := s.TextScale
			if z < 0.85 {
				z = 0.85
			}
			if z > 1.50 {
				z = 1.50
			}
			if ui.Untrack(c.Zoom) != z {
				c.SetZoom(z)
			}
			// Native GPU vector zoom handles user scale cleanly without double-scaling tokens.
			theme.SetAccessibilityPrefs(1.0, s.ReduceMotion)
		} else {
			if ui.Untrack(c.Zoom) != 1.0 {
				c.SetZoom(1.0)
			}
			theme.SetAccessibilityPrefs(0, s.ReduceMotion)
		}
		cur := peekTheme(c)
		dark := cur != nil && cur.Dark
		isSystem := s.ThemeSource != "dark" && s.ThemeSource != "light"
		switch s.ThemeSource {
		case "dark":
			dark = true
		case "light":
			dark = false
		}
		if isSystem && s.ThemePreset == theme.PresetDarkroom {
			// Probe true OS polarity via SetThemes(lightFallback, darkroom) so Light OS never stays stuck in OLED black.
			fallback := s.fallbackLightPreset()
			c.SetThemes(
				theme.PaletteFor(fallback, false, s.LiquidGlass),
				theme.PaletteFor(theme.PresetDarkroom, true, s.LiquidGlass),
			)
			cur = peekTheme(c)
			dark = cur != nil && cur.Dark
			if !dark {
				s.ThemePreset = fallback
				theme.SetActiveLook(s.ThemePreset, s.LiquidGlass)
				tokens.ApplyThemes(c)
				cur = peekTheme(c)
				s.cachedTheme = nil
				s.cachedThemeKey = ""
			}
		} else if s.ThemePreset == theme.PresetDarkroom {
			dark = true
		}
		prefs := ui.Untrack(c.Preferences)
		key := fmt.Sprintf("%s|%s|%v|%s|%.3f|%v|%v|%.3f|%v",
			s.ThemeSource, s.ThemePreset, s.LiquidGlass, s.Density, s.TextScale, s.ReduceMotion,
			dark, prefs.TextScale, prefs.HighContrast)
		if s.cachedTheme == nil || s.cachedThemeKey != key {
			if !isSystem {
				s.cachedTheme = theme.PaletteFor(s.ThemePreset, dark, s.LiquidGlass)
				c.SetTheme(s.cachedTheme)
			} else if s.ThemePreset == theme.PresetDarkroom {
				c.SetThemes(
					theme.PaletteFor(s.fallbackLightPreset(), false, s.LiquidGlass),
					theme.PaletteFor(theme.PresetDarkroom, true, s.LiquidGlass),
				)
				s.cachedTheme = peekTheme(c)
			} else {
				tokens.ApplyThemes(c)
				s.cachedTheme = peekTheme(c)
			}
			cur = peekTheme(c)
			s.cachedThemeKey = fmt.Sprintf("%s|%s|%v|%s|%.3f|%v|%v|%.3f|%v",
				s.ThemeSource, s.ThemePreset, s.LiquidGlass, s.Density, s.TextScale, s.ReduceMotion,
				cur != nil && cur.Dark, prefs.TextScale, prefs.HighContrast)
		} else if cur != s.cachedTheme && s.cachedTheme != nil {
			c.SetTheme(s.cachedTheme)
			cur = peekTheme(c)
		}
		tok := theme.GetTokens(cur)
		c.Root().Style(style.Background(func() style.Color {
			return theme.GetTokens(c.Theme()).Canvas
		}))
		if s.PluginRegistry != nil {
			ptKey := fmt.Sprintf("%v|%s", tok.Dark, s.ThemePreset)
			if s.lastPluginThemeKey != ptKey {
				s.lastPluginThemeKey = ptKey
				s.PluginRegistry.NotifyThemeChanged(s.currentPluginThemeInfo(tok))
			}
		}
		return tok
	}
	if c == nil {
		if s.hostCtx != nil {
			z := float32(1.0)
			if s.TextScale > 0 {
				z = s.TextScale
				if z < 0.85 {
					z = 0.85
				}
				if z > 1.50 {
					z = 1.50
				}
			}
			if s.hostCtx.Zoom() != z {
				s.hostCtx.SetZoom(z)
			}
		}
		theme.SetAccessibilityPrefs(s.TextScale, s.ReduceMotion)
		return theme.LightTokens()
	}
	return theme.LightTokens()
}

func (s *Shell) page() {
	s.withHost(s.renderPage)
}

func (s *Shell) renderPage() {
	c := ui.Current()
	s.EnsureTabs()
	if s.VaultTree != nil {
		if s.lastSyncedVaultTree == nil {
			s.lastSyncedVaultTree = s.VaultTree
		} else if s.lastSyncedVaultTree != s.VaultTree {
			s.lastSyncedVaultTree = s.VaultTree
			if c != nil {
				c.Post(func() {
					if s.SyncTabsWithVaultFiles() {
						s.Invalidate()
					}
				})
			}
		}
	}
	s.SyncThemeLook()
	s.ensureCommandRegistry()
	s.registerShellOverlays()
	s.registerPrepPadLayer()
	s.handleGlobalShortcuts()

	inSplit := s.inSplitViewRoot
	ui.DynamicOn(func() pageLookKey {
		return s.currentPageLookKey(c)
	}, func(pk pageLookKey) {
		t := peekTheme(c)
		tok := theme.GetTokens(t)
		if pk.mobile {
			s.renderMobileWorkbench(tok)
			return
		}

		rootCol := ui.Column().Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.Background(func() style.Color {
				if c.Vibrancy().Get() {
					return style.Transparent
				}
				return tok.RailBackground
			}),
		)
		rootCol.Children(func() {
			s.renderCrashOrWatchdogBanner(tok)
			s.timerStrip()
			if s.Error != "" {
				ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(1), t.Space(2)), style.Gap(t.Space(.5)), style.Background(tok.Surface)).Children(func() {
					ui.Text("未保存 · "+s.Error).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Danger))
					ui.Text("检查目标目录权限后，返回当前操作并重试保存。").Style(style.TextColor(tok.TextMuted), style.FontSize(float32(tok.TextMeta)))
				})
			}
			ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
				s.renderPaneNode(tok, s.RootPane)
			})
			s.renderDesktopStatusBar(tok)
		})

		s.renderCommandPalette()
		s.renderGlobalSearchModal()
		s.renderVaultDialogs()
		s.renderSyncModals(tok)
		s.renderFeedbackDialog()
		s.renderWelcomeDialog()
		if !inSplit {
			s.renderSpotlightTour(tok)
			s.renderNousRootOverlays()
			s.renderShellPrepPad(tok)
		}
		if s.RenderOverlays != nil {
			s.RenderOverlays()
		}
		var extraRight float32
		if s.RightOpen {
			if rw := s.RightDrawerWidth(); rw > 0 {
				extraRight = rw + float32(tok.Spacing8)
			}
		}
		components.SyncTooltipSuppression(s.hasTooltipBlockingOverlay())
		components.ToastsWithRightInset(extraRight)
	})
}

func (s *Shell) hasTooltipBlockingOverlay() bool {
	if s == nil {
		return false
	}
	return s.openShellMenus > 0 || s.Layers.HasOpen() || s.layerArbiter().HasBlockingTooltip() ||
		s.VaultSettingsOpen || s.PaletteOpen || s.GlobalSearchOpen ||
		s.VaultLauncherOpen || s.FeedbackOpen || s.WelcomeOpen || s.TourOpen || s.DayPopoverOpen ||
		s.newFolderDialogOpen || s.isDeleteFolderDialogOpen() ||
		s.MobileMenuSheetOpen || s.MobileTabSwitcherOpen || s.MobileNousSheetOpen || s.MobileMaterialsOpen
}

// PrepPadLayerID is the canonical LayerStackArbiter identifier for the shell-level floating PrepPad.
const PrepPadLayerID = "prep-pad"

// TierPrepPad aliases the canonical FE-2026-010 / XC-2026-010 floating tool tier.
const TierPrepPad = TierFloatingTool

// SetPrepPadPrevFocus records the element that held focus before Alt+M opened the PrepPad.
func (s *Shell) SetPrepPadPrevFocus(el ui.Element) {
	if s == nil {
		return
	}
	s.prepPadPrevFocusEl = el
}

// CapturePrepPadFocus records an explicit FocusAnchor to restore when the PrepPad closes.
func (s *Shell) CapturePrepPadFocus(anchor FocusAnchor) {
	if s == nil {
		return
	}
	s.layerArbiter().CaptureFocus(PrepPadLayerID, anchor)
}

// PrepPadIsOpen reports whether the shell-level floating PrepPad is currently visible.
func (s *Shell) PrepPadIsOpen() bool {
	return s != nil && s.PrepPadOpen
}

// PrepPadActivePage returns the remembered active page index (0 = P.1 备料, 1 = P.2 速算).
func (s *Shell) PrepPadActivePage() int {
	if s == nil || s.PrepPadPage <= 0 {
		return 0
	}
	return 1
}

// SetPrepPadPage switches the floating PrepPad between P.1 备料 (0) and P.2 速算 (1).
func (s *Shell) SetPrepPadPage(page int) {
	if s == nil {
		return
	}
	if page <= 0 {
		page = 0
	} else {
		page = 1
	}
	if s.PrepPadPage == page {
		return
	}
	s.PrepPadPage = page
	if page == 0 {
		s.prepPadScratchFocused = false
		s.prepPadScratchComposing = false
	}
	s.Invalidate()
}

// SetPrepPadScratchFocused updates whether the P.2 scratchpad input currently holds focus.
func (s *Shell) SetPrepPadScratchFocused(focused bool) {
	if s == nil {
		return
	}
	s.prepPadScratchFocused = focused
	if !focused {
		s.prepPadScratchComposing = false
	}
}

// SetPrepPadOpen opens or closes the shell-level floating PrepPad while remembering
// the active page (P.1 备料 / P.2 速算) across toggles and workspace tab switches.
func (s *Shell) SetPrepPadOpen(open bool) {
	if s == nil || s.PrepPadOpen == open {
		return
	}
	c := kit.SafeCurrentContext()
	if open {
		// Remember bound experiment path if opening on a file tab without an explicit pin.
		if !s.PrepPadPinned {
			if tab := s.ActiveTab(); tab != nil && tab.Kind == TabFile && tab.FilePath != "" {
				s.PrepPadBoundRelPath = tab.FilePath
			}
		}
		anchor := FocusAnchor{Element: s.prepPadPrevFocusEl}
		if !anchor.Element.Valid() && s.fallbackFocusEl.Valid() {
			anchor.Element = s.fallbackFocusEl
		}
		if tab := s.ActiveTab(); tab != nil && tab.Kind == TabFile {
			anchor.EditorTabID = tab.ID
		}
		s.PrepPadOpen = true
		s.prepPadNeedFocus = true
		s.layerArbiter().CaptureFocus(PrepPadLayerID, anchor)
		s.registerPrepPadLayer()
		if s.OnTogglePrepPad != nil {
			s.OnTogglePrepPad(true)
		}
	} else {
		s.PrepPadOpen = false
		s.prepPadNeedFocus = false
		s.prepPadScratchFocused = false
		s.prepPadScratchComposing = false
		s.registerPrepPadLayer()
		s.layerArbiter().RestoreFocusFor(PrepPadLayerID, c)
		s.prepPadPrevFocusEl = ui.Element{}
		if s.OnTogglePrepPad != nil {
			s.OnTogglePrepPad(false)
		}
	}
	if c != nil {
		components.SyncTooltipSuppression(s.hasTooltipBlockingOverlay())
	}
	s.Invalidate()
}

// TogglePrepPad toggles the shell-level floating PrepPad (bound to Alt+M / doc.materials_steno).
func (s *Shell) TogglePrepPad() {
	if s == nil {
		return
	}
	s.SetPrepPadOpen(!s.PrepPadOpen)
}

func (s *Shell) dismissPrepPadOnEsc() bool {
	if s == nil || !s.PrepPadOpen {
		return false
	}
	if s.prepPadScratchFocused {
		s.prepPadScratchFocused = false
		s.prepPadScratchComposing = false
		s.prepPadNeedFocus = true
		s.Invalidate()
		return true
	}
	if s.PrepPadPage > 0 {
		s.PrepPadPage = 0
		s.prepPadNeedFocus = true
		s.Invalidate()
		return true
	}
	s.SetPrepPadOpen(false)
	return true
}

func (s *Shell) registerPrepPadLayer() {
	if s == nil {
		return
	}
	s.layerArbiter().Register(LayerSpec{
		ID:            PrepPadLayerID,
		Tier:          TierPrepPad,
		BlocksTooltip: true,
		BlocksCanvas:  false,
		StillOpen:     func() bool { return s.PrepPadOpen },
		OnDismiss:     s.dismissPrepPadOnEsc,
	}, s.PrepPadOpen)
}

func (s *Shell) renderShellPrepPad(tok theme.Tokens) {
	if s == nil || !s.PrepPadOpen {
		return
	}
	if s.RenderPrepPad != nil {
		s.RenderPrepPad(tok)
		return
	}
	if !s.PrepPadPinned {
		if tab := s.ActiveTab(); tab != nil && tab.Kind == TabFile && tab.FilePath != "" {
			s.PrepPadBoundRelPath = tab.FilePath
		}
	}

	// Keep the floating paper elevated distinctly in dark/darkroom modes so it never merges with dark canvas.
	paperBg := tok.Surface
	borderCol := tok.Line2
	holeBg := tok.RecessedWell
	wireCol := tok.TextMuted.Alpha(0.72)
	if tok.Dark {
		paperBg = tok.Elevated.Mix(tok.Text, 0.08)
		borderCol = tok.BorderStrong
		holeBg = tok.Canvas
		wireCol = tok.TextMuted.Mix(tok.Text, 0.35)
	}

	rightInset := float32(tok.Spacing16)
	if s.RightOpen {
		if rw := s.RightDrawerWidth(); rw > 0 {
			rightInset = rw + float32(tok.Spacing16)
		}
	}
	topOffset := float32(64)
	if c := ui.Current(); c != nil {
		if wh := c.Size().Peek().Height; wh > 0 {
			if t := wh * 0.15; t > topOffset {
				topOffset = t
			}
		}
	}

	scratchSig := s.signalPool().String("shell-preppad-scratch", &s.PrepPadScratch)
	padEl := ui.Column().Key("shell-prep-pad").
		Focusable().
		TabStop(false).
		Style(
			style.Position(style.Absolute),
			style.Right(rightInset),
			style.Top(topOffset),
			style.Width(style.Percent(34)),
			style.MinWidth(296),
			style.MaxWidth(332),
			style.MinHeight(208),
			style.MaxHeight(460),
			style.ZIndex(50),
			style.Radius(float32(tok.DialogRadius)),
			style.Background(paperBg),
			style.BorderWidth(1),
			style.BorderColor(borderCol),
			style.Overflow(style.Clip),
			style.Shadow(
				style.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: 0, Color: tok.ShadowColor.Alpha(0.85)},
				style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: 0, Color: tok.ShadowColor.Alpha(0.55)},
			),
			style.Enter(style.Opacity(0), style.X(float32(tok.Spacing24))),
			style.Exit(style.Opacity(0), style.X(float32(tok.Spacing24))),
			ui.Animate(&ui.Transition{Animation: theme.MotionDrawer, Colors: true, Opacity: true, Pose: true}),
		)
	s.prepPadEl = padEl
	padEl.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Key == ui.KeyTab && (ev.Mods == 0 || ev.Mods == ui.Shift) {
			if s.PrepPadPage == 0 {
				s.SetPrepPadPage(1)
			} else {
				s.SetPrepPadPage(0)
			}
			return true
		}
		if ev.Key == ui.KeyEscape && ev.Mods == 0 {
			if s.prepPadScratchComposing {
				return false
			}
			_, ok := s.UnwindTopOnEsc(false)
			return ok
		}
		return false
	})
	if s.prepPadNeedFocus {
		s.prepPadNeedFocus = false
		if c := ui.Current(); c != nil {
			c.Post(func() {
				if s.prepPadEl.Valid() {
					s.prepPadEl.Focus(ui.FocusOptions{PreventScroll: true})
				}
			})
		}
	}

	titleText := "备料速记本"
	pageTag := "P.1/2"
	flipLabel := "速算页 ›"
	if s.PrepPadActivePage() == 1 {
		titleText = "配液速算页"
		pageTag = "P.2/2"
		flipLabel = "‹ 备料页"
	}

	padEl.Children(func() {
		// 1px architectural top specular rim.
		ui.Box().Style(
			style.Position(style.Absolute),
			style.Top(0),
			style.Left(0),
			style.Right(0),
			style.Height(1),
			style.Background(tok.SpecularRimTop),
			style.ZIndex(2),
		)
		// Twin-ring architectural binding bar.
		ui.Row().Style(
			style.Width(style.Fill),
			style.Height(float32(tok.Spacing20)),
			style.Padding(0, float32(tok.Spacing20)),
			style.Align(style.End),
			style.Justify(style.SpaceBetween),
			style.NoShrink(true),
		).Children(func() {
			for i := 0; i < 9; i++ {
				ui.Box().Style(
					style.Width(float32(tok.Spacing12)),
					style.Height(float32(tok.Spacing20)),
					style.Align(style.Center),
					style.Justify(style.End),
					style.Padding(0, 0, float32(tok.Spacing4), 0),
				).Children(func() {
					ui.Box().Style(
						style.Width(6),
						style.Height(6),
						style.Radius(float32(tok.PillRadius)),
						style.Background(holeBg),
						style.BorderWidth(1),
						style.BorderColor(tok.Line1),
					)
					ui.Box().Style(
						style.Position(style.Absolute),
						style.Top(0),
						style.Left(5),
						style.Width(2),
						style.Height(float32(tok.Spacing12)),
						style.Radius(float32(tok.PillRadius)),
						style.Background(wireCol),
					)
				})
			}
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

		// Header row.
		ui.Row().Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
			style.Align(style.Center),
			style.Justify(style.SpaceBetween),
			style.Gap(float32(tok.Spacing8)),
			style.NoShrink(true),
		).Children(func() {
			ui.Row().Style(style.Align(style.Baseline), style.Gap(float32(tok.Spacing8)), style.Grow(1), style.MinWidth(0)).Children(func() {
				ui.Text(titleText).Style(
					style.FontSize(float32(tok.TextData)),
					style.FontWeight(style.Semibold),
					style.TextColor(tok.Text),
					style.SingleLine(true),
				)
				ui.Text(pageTag).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.TextMuted),
					style.FontFeatures("tnum"),
					style.SingleLine(true),
				)
			})
			ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)), style.NoShrink(true)).Children(func() {
				pinLabel := "钉选此实验"
				pinBg := style.Transparent
				pinColor := tok.TextMuted
				if s.PrepPadPinned {
					pinLabel = "已钉选"
					pinBg = tok.AccentSoftBg
					pinColor = tok.Accent
				}
				pinBtn := ui.ButtonBase().Key("shell-preppad-pin").Label(pinLabel).Style(
					style.Width(float32(tok.Spacing24)),
					style.Height(float32(tok.Spacing24)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(pinBg),
					style.BorderWidth(0),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Hover(style.Background(tok.GhostHover)),
				)
				pinBtn.Children(func() {
					ui.Icon(lucide.Pin()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(pinColor))
				})
				pinBtn.OnClick(func() {
					s.PrepPadPinned = !s.PrepPadPinned
					s.Invalidate()
				})

				flipBtn := ui.ButtonBase().Key("shell-preppad-flip").Label(flipLabel).Style(
					style.MinHeight(float32(tok.Spacing24)),
					style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.GhostHover.Alpha(0.5)),
					style.BorderWidth(1),
					style.BorderColor(tok.Line1),
					style.Align(style.Center),
					style.Hover(style.Background(tok.GhostHover)),
				)
				flipBtn.Children(func() {
					ui.Text(flipLabel).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.FontWeight(style.Medium),
						style.TextColor(tok.Text),
						style.SingleLine(true),
					)
				})
				flipBtn.OnClick(func() {
					if s.PrepPadActivePage() == 0 {
						s.SetPrepPadPage(1)
					} else {
						s.SetPrepPadPage(0)
					}
				})

				closeBtn := ui.ButtonBase().Key("shell-preppad-close").Label("关闭速记本").Style(
					style.Width(float32(tok.Spacing24)),
					style.Height(float32(tok.Spacing24)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(style.Transparent),
					style.BorderWidth(0),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Hover(style.Background(tok.GhostHover)),
				)
				closeBtn.Children(func() {
					ui.Icon(lucide.X()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
				})
				closeBtn.OnClick(func() {
					s.SetPrepPadOpen(false)
				})
			})
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

		if s.PrepPadActivePage() == 0 {
			if s.PrepPadRenderP1 != nil && s.PrepPadRenderP1(tok, s.PrepPadBoundRelPath) {
				// Live document materials checklist rendered by host.
			} else {
				ui.Column().Key("shell-preppad-p1").Style(
					style.Width(style.Fill),
					style.Grow(1),
					style.Padding(float32(tok.Spacing16), float32(tok.Spacing12)),
					style.Gap(float32(tok.Spacing12)),
				).Children(func() {
					boundText := "跨视图常驻 · Alt+M 随时呼出"
					if strings.TrimSpace(s.PrepPadBoundRelPath) != "" {
						boundText = "当前关联：" + s.PrepPadBoundRelPath
					}
					ui.Text(boundText).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.LineHeight(1.45),
					)
					ui.Text("打开实验笔记可汇总材料清单与盒位；切换至储藏室或日历时本窗口保持常驻。").Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.LineHeight(1.5),
					)
					gotoScratch := ui.ButtonBase().Key("shell-preppad-goto-p2").Label("打开速算页").Style(
						style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(style.Transparent),
						style.BorderWidth(1),
						style.BorderColor(tok.Line2),
						style.AlignSelf(style.Start),
						style.Hover(style.Background(tok.GhostHover)),
					)
					gotoScratch.Children(func() {
						ui.Text("打开速算页 →").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.SingleLine(true))
					})
					gotoScratch.OnClick(func() {
						s.SetPrepPadPage(1)
					})
				})
			}
		} else {
			ui.Column().Key("shell-preppad-p2").Style(
				style.Width(style.Fill),
				style.Grow(1),
				style.Padding(float32(tok.Spacing12)),
				style.Gap(float32(tok.Spacing8)),
			).Children(func() {
				ui.Text("临时草稿速算（不写入正文）").Style(
					style.FontSize(float32(tok.TextMeta)),
					style.FontWeight(style.Medium),
					style.TextColor(tok.TextMuted),
					style.SingleLine(true),
				)
				rawTI := ui.TextInputBase(scratchSig)
				ti := rawTI.
					Key("shell-preppad-scratch-input").
					Placeholder("如 50 mM Tris-HCl 100 mL").
					Label("临时草稿速算输入")
				ti.Style(
					style.Width(style.Fill),
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.Text),
					style.Background(tok.RecessedWell),
					style.BorderWidth(1),
					style.BorderColor(tok.Line1),
					style.Focused(style.BorderColor(tok.Line3)),
					style.Radius(float32(tok.ControlRadius)),
					style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				)
				ti.OnFocus(func(foc bool) {
					s.SetPrepPadScratchFocused(foc)
				})
				ti.OnKey(func(ev ui.KeyEvent) bool {
					composing := ui.Untrack(rawTI.Composing)
					s.prepPadScratchComposing = composing
					if ev.Key == ui.KeyEscape && ev.Mods == 0 {
						if composing {
							return false
						}
						s.prepPadScratchFocused = false
						s.prepPadNeedFocus = true
						s.Invalidate()
						return true
					}
					return false
				})
				ti.OnChange(func() {
					s.PrepPadScratch = scratchSig.Peek()
				})
			})
		}

		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
		ui.Row().Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
			style.Align(style.Center),
			style.Justify(style.SpaceBetween),
			style.NoShrink(true),
		).Children(func() {
			hint := "Tab 翻页 · Alt+M / Esc 关"
			if s.PrepPadActivePage() == 1 {
				hint = "Esc 返回备料页 · Alt+M 关"
			}
			ui.Text(hint).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
		})
	})
}

func (s *Shell) renderDesktopStatusBar(tok theme.Tokens) {
	tab := s.ActiveTab()
	isFileTab := tab != nil && tab.Kind == TabFile
	isPreviewTab := isFileTab && IsPreviewableAssetPath(tab.FilePath)
	saveLbl := "实时已保存"
	warnLbl := ""
	metaLbl := ""
	if isFileTab && !isPreviewTab {
		saveLbl = firstNonEmptyStr(s.StatusSaveLabel, "实时已保存")
		warnLbl = s.StatusWarnLabel
		metaLbl = s.StatusMetaLabel
	}
	ui.Row().Key("desktop-status-bar").Style(
		style.Width(style.Fill), style.MinHeight(26),
		style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing12), float32(tok.Spacing4), float32(tok.Spacing12)),
		style.Background(tok.RailBackground),
		style.Align(style.Center), style.Gap(float32(tok.Spacing12)),
	).Children(func() {
		if isPreviewTab {
			previewMeta := s.previewStatusMetaForPath(tab.FilePath)
			previewIcon := lucide.FileText()
			if vault.ClassifyFileKind(tab.FilePath) == vault.FileKindData {
				previewIcon = lucide.Table()
			} else if vault.ClassifyFileKind(tab.FilePath) == vault.FileKindImage {
				previewIcon = lucide.Image()
			}
			ui.Row().Key("status-preview-meta").Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Icon(previewIcon).Style(
					style.Width(float32(tok.IconSm)),
					style.Height(float32(tok.IconSm)),
					style.TextColor(tok.TextMuted),
					style.NoShrink(true),
				)
				ui.Text(previewMeta).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.TextMuted),
					style.FontFeatures("tnum"),
					style.SingleLine(true),
					style.NoShrink(true),
				)
			})
		} else {
			ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				statusState := geo.StatusDone
				if warnLbl != "" {
					statusState = geo.StatusBlocked
				}
				geo.StatusGlyph(tok.Tokens, statusState,
					geo.WithStatusSize(12),
					geo.WithStatusLabel(saveLbl),
				)
				ui.Text(saveLbl).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
			})
			if warnLbl != "" {
				ui.Text("· "+warnLbl).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Warning), style.SingleLine(true))
			}
			if isFileTab {
				metaSig := s.StatusMetaSignal()
				ui.Text(func() string {
					if v := metaSig.Get(); v != "" {
						return v
					}
					return s.StatusMetaLabel
				}).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
			} else if metaLbl != "" {
				ui.Text(metaLbl).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
			}
		}
		if isFileTab && !isPreviewTab && s.CurrentDocRelPath != "" {
			blockingCnt, warnCnt := 0, 0
			for _, d := range s.CurrentDiagnostics {
				if d.Severity == "blocking" {
					blockingCnt++
				} else if d.Severity == "needs_confirmation" {
					warnCnt++
				}
			}
			alertCnt := blockingCnt + warnCnt
			if alertCnt > 0 {
				pill := ui.ButtonBase().Key("status-steward-pill").
					Style(
						style.Padding(0, float32(tok.Spacing8)),
						style.Radius(float32(tok.ControlRadius)),
						style.Hover(style.Background(tok.GhostHover)),
						ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
					).
					Label("试剂库存提醒")
				theme.ApplyTactilePress(pill)
				pill.Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						if blockingCnt > 0 {
							ui.Box().Style(style.Width(6), style.Height(6), style.Radius(float32(tok.PillRadius)), style.Background(tok.Danger))
							ui.Textf("%d 阻断", blockingCnt).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Danger), style.FontFeatures("tnum"), style.SingleLine(true))
							if warnCnt > 0 {
								ui.Textf("· %d 待确认", warnCnt).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
							}
						} else {
							ui.Textf("%d 项待确认", warnCnt).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
						}
					})
				})
				components.Tooltip(pill, "查看关联试剂库存状态")
				pill.OnClick(func() {
					s.drawerLinksToggled = true
					s.drawerLinksExpanded = true
					s.SetRightDrawer(true, 0)
				})
			}
		}
		ui.Spacer()
		s.RenderSyncConflictStatusPill(tok)
		if s.UpdateStatus == "available" && s.UpdateLatestVersion != "" {
			updBtn := ui.ButtonBase().Style(style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius))).Label("发现新版本")
			updBtn.Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Icon(lucide.CircleArrowUp()).Style(style.Width(float32(tok.Spacing12)), style.Height(float32(tok.Spacing12)), style.TextColor(tok.Accent))
					ui.Text(s.UpdateLatestVersion).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true))
				})
			})
			components.Tooltip(updBtn, "发现新版本 "+s.UpdateLatestVersion)
			updBtn.OnClick(func() {
				s.SettingsView.Category = "about"
				s.VaultSettingsOpen = true
				s.Invalidate()
			})
		}
		if len(s.ActiveTimers) > 0 {
			s.renderDesktopTimerDockPill(tok)
		}
		if len(s.VaultTimers) > 0 {
			timerTotal := len(s.VaultTimers)
			btn := ui.ButtonBase().Key("status-vault-timer-pill").Style(style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius))).Label("查看计时器")
			btn.Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					geo.ProgressRing(tok.Tokens, 0.65,
						geo.WithProgressStyle(geo.StyleRing),
						geo.WithProgressSize(13),
						geo.WithProgressLabel("运行中计时器"),
					)
					ui.Textf("%d", timerTotal).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true))
				})
			})
			components.Tooltip(btn, fmt.Sprintf("%d 个计时中", timerTotal))
			btn.OnClick(func() {
				s.SetRightDrawer(true, 1)
			})
		}
		guideBtn := ui.ButtonBase().Key("status-guide-btn").Style(style.Padding(0, float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Hover(style.Background(tok.GhostHover)), style.NoShrink(true)).Label("新手指南与界面导览")
		guideBtn.Children(func() {
			ui.Icon(lucide.BookOpen()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
		})
		components.Tooltip(guideBtn, "新手指南与界面导览")
		s.shellMenuButton(guideBtn, func(m *shellMenu) {
			m.Item("1 分钟界面区域导览").OnClick(func() {
				s.StartTour()
			})
			if s.OnOpenUserGuide != nil {
				m.Item("打开「新手入门指南」互动文档").OnClick(func() {
					s.OnOpenUserGuide()
				})
			}
		})
		fbBtn := ui.ButtonBase().Style(style.Padding(0, float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Hover(style.Background(tok.GhostHover)), style.NoShrink(true)).Label("反馈与诊断")
		fbBtn.Children(func() {
			ui.Icon(lucide.LifeBuoy()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
		})
		components.Tooltip(fbBtn, "反馈与诊断")
		fbBtn.OnClick(func() {
			s.FeedbackOpen = true
			s.Invalidate()
		})
	})
}

func (s *Shell) renderPaneNode(tok theme.Tokens, node *PaneNode) {
	if node == nil {
		return
	}
	if node.isLeaf() {
		s.renderLeafPane(tok, node)
		return
	}
	if node.Ratio <= 0 || node.Ratio >= 100 {
		node.Ratio = 50
	}
	ratioSig := s.splitRatioSignal(node)
	first := func() { s.renderPaneNode(tok, node.First) }
	second := func() { s.renderPaneNode(tok, node.Second) }
	var sp *ui.SplitElement
	if node.Vertical {
		sp = ui.SplitVerticalPercent(ratioSig, first, second)
	} else {
		sp = ui.SplitPercent(ratioSig, first, second)
	}
	sp.Limits(ui.SplitLimits{
		FirstMin:  float32(tok.Spacing48) * 4.5,
		SecondMin: float32(tok.Spacing48) * 4.5,
	}).Key("split-"+node.ID).Label("工作区分屏分隔线").Style(style.Width(style.Fill), style.Height(style.Fill))
}

func applyFloatingIsland(el ui.Element, tok theme.Tokens) ui.Element {
	shadow := style.Shadow(
		style.BoxShadow{Y: 1, Color: tok.SpecularRimTop, Inset: true},
		style.BoxShadow{Y: 1, Blur: 3, Color: tok.ShadowAmbient},
		style.BoxShadow{Y: 8, Blur: 28, Color: tok.ShadowColor.Alpha(0.60)},
	)
	if tok.Dark {
		shadow = style.Shadow(
			style.BoxShadow{Y: 1, Color: tok.SpecularRimTop, Inset: true},
			style.BoxShadow{Y: 2, Blur: 8, Color: tok.ShadowAmbient},
			style.BoxShadow{Y: 14, Blur: 32, Color: tok.ShadowColor.Alpha(0.55)},
		)
	}
	return el.Style(
		style.Background(tok.Surface),
		style.BorderWidth(1),
		style.BorderColor(tok.Border),
		style.Radius(float32(tok.PanelRadius)),
		style.Overflow(style.Clip),
		shadow,
	)
}

func (s *Shell) renderLeafPane(tok theme.Tokens, pane *PaneNode) {
	if pane == nil {
		return
	}
	isFocusedPane := pane.ID == s.ActivePaneID
	multiPane := s.leafCount() > 1
	inlineInTitleBar := s.inSplitViewRoot && !multiPane

	pad := style.Padding(0, float32(tok.Spacing4), float32(tok.Spacing4), float32(tok.Spacing4))
	if inlineInTitleBar {
		pad = style.Padding(float32(tok.Spacing8), float32(tok.Spacing4), float32(tok.Spacing4), float32(tok.Spacing4))
	}

	container := ui.Column().Key("leaf-"+pane.ID).Style(
		style.Width(style.Fill), style.Height(style.Fill),
		style.MinWidth(0), style.MinHeight(0),
		pad,
		style.Background(tok.RailBackground),
		style.Overflow(style.Clip),
	)
	container.Children(func() {
		// 1. Per-Pane Borderless Tab Strip (skipped when hosted in unified Row 1 titlebar)
		if !inlineInTitleBar {
			s.renderPaneTabBar(tok, pane)
		}

		// 2. Floating Rounded Surface Island (matches Left Sidebar & Right Drawer islands)
		sheet := ui.Column().Key("leaf-sheet-"+pane.ID).Style(
			style.Width(style.Fill), style.Grow(1), style.MinHeight(0),
		)
		applyFloatingIsland(sheet, tok)
		if multiPane && isFocusedPane {
			sheet.Style(style.BorderColor(tok.BorderStrong))
		}

		// 3. Active Tab Content Surface + Edge Drag-to-Split Drop Zones
		var activeTab *WorkspaceTab
		for i := range pane.Tabs {
			if pane.Tabs[i].ID == pane.ActiveTabID {
				activeTab = &pane.Tabs[i]
				break
			}
		}
		if activeTab == nil && len(pane.Tabs) > 0 {
			pane.ActiveTabID = pane.Tabs[0].ID
			activeTab = &pane.Tabs[0]
		}

		hoverZone := ui.NewSignal("")
		sheet.Children(func() {
			bodyBox := ui.Box().Key("leaf-body-"+pane.ID).Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))
			bodyBox.Children(func() {
				if activeTab != nil {
					switch activeTab.Kind {
					case TabHome:
						s.homeView()
					case TabCalendar:
						s.calendarHomeView()
					case TabPantry, TabWorkbench:
						if s.RenderPantryContent != nil {
							s.RenderPantryContent()
						} else if s.Content != nil {
							s.Content()
						}
					case TabGallery:
						if s.RenderGalleryContent != nil {
							s.RenderGalleryContent()
						} else if s.OnOpenLabGallery != nil {
							s.OnOpenLabGallery()
						} else {
							s.renderEmptyTabFallback(tok, false)
						}
					case TabChat:
						s.renderWorkspaceChatTab(tok, *activeTab)
					default:
						if s.RenderTabContent != nil {
							s.RenderTabContent(pane, *activeTab)
						} else if s.Content != nil {
							s.Content()
						} else {
							s.renderEmptyTabFallback(tok, false)
						}
					}
				} else {
					s.renderEmptyTabFallback(tok, false)
				}
				// Render split drop-zone preview highlight when hovering drag
				ui.DynamicOn(hoverZone.Get, func(zone string) {
					if zone != "" {
						s.renderDropZoneOverlay(tok, pane.ID, zone)
					}
				})
			})
			bodyBox.OnDragMove(func(_ tabDragPayload, at ui.Point) {
				hoverZone.Set(detectDropZoneAt(bodyBox, at))
			})
			bodyBox.OnDragOver(func(_ tabDragPayload, over bool) {
				if !over {
					hoverZone.Set("")
				}
			})
			bodyBox.OnDrop(func(dragged tabDragPayload, at ui.Point) {
				zone := detectDropZoneAt(bodyBox, at)
				hoverZone.Set("")
				s.MoveOrSplitTab(dragged.PaneID, dragged.TabID, pane.ID, zone)
				s.Invalidate()
			})
			bodyBox.OnDragMove(func(dragged fileDragPayload, at ui.Point) {
				if !dragged.IsDir && dragged.RelPath != "" {
					hoverZone.Set(detectDropZoneAt(bodyBox, at))
				}
			})
			bodyBox.OnDragOver(func(_ fileDragPayload, over bool) {
				if !over {
					hoverZone.Set("")
				}
			})
			bodyBox.OnDrop(func(dragged fileDragPayload, at ui.Point) {
				zone := detectDropZoneAt(bodyBox, at)
				hoverZone.Set("")
				if !dragged.IsDir && dragged.RelPath != "" {
					if zone == "" || zone == "center" {
						s.OpenFileInPane(pane.ID, dragged.RelPath, dragged.Title, s.DefaultFileOpenMode(), false)
					} else {
						s.SplitPaneWithTab(pane.ID, WorkspaceTab{
							Kind: TabFile, Title: dragged.Title, FilePath: dragged.RelPath, Mode: s.DefaultFileOpenMode(),
						}, zone)
					}
					s.Invalidate()
				}
			})
		})
	})
	// Clicking or pressing inside an unfocused split pane activates it so shortcuts,
	// file-tree clicks, and the companion outline drawer target the pane the user focused.
	container.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && s.ActivePaneID != pane.ID {
			s.ActivePaneID = pane.ID
			s.syncLegacyMirror()
			s.Invalidate()
		}
	})
}

// renderDesktopTitleBar draws Row 1 of the Obsidian x Tern 2-row window frame.
// It is the sole owner of native TitleBar insets (tb.Left / tb.Right / tb.Height)
// so Windows caption buttons never invade the tab bar or right companion drawer.
func (s *Shell) renderDesktopTitleBar(tok theme.Tokens) {
	c := ui.Current()
	baseBarH := float32(tok.Spacing32) + float32(tok.Spacing4)

	row := ui.Row().Key("desktop-title-bar").DragWindow().Style(
		style.Width(style.Fill),
		style.Background(tok.RailBackground),
		style.Align(style.Center),
		style.Gap(float32(tok.Spacing4)),
		style.NoShrink(true),
		style.Dynamic(func() style.Attr {
			var tb ui.TitleBar
			if c != nil {
				tb = c.TitleBar().Get()
			}
			barH := baseBarH
			if tb.Height > barH {
				barH = tb.Height
			}
			padL := float32(tok.Spacing8)
			if tb.Left > padL {
				padL = tb.Left
			}
			padR := float32(tok.Spacing8)
			if tb.Right > padR {
				padR = tb.Right
			}
			return style.Of(
				style.Height(barH),
				style.Padding(0, padR, 0, padL),
			)
		}),
	)

	row.Children(func() {
		// Compact brand mark button (opens About)
		brandBtn := components.IconButton(theme.LogoParsedSmall(), "关于 AsterLab", components.ButtonGhost).Key("titlebar-brand")
		brandBtn.Style(style.TextColor(tok.Accent), style.NoShrink(true))
		components.Tooltip(brandBtn, "关于 AsterLab")
		brandBtn.OnClick(func() {
			s.SettingsView.Category = "about"
			s.VaultSettingsOpen = true
			s.Invalidate()
		})

		// Left Sidebar Toggle (Ctrl+B)
		leftBtn := components.IconButton(lucide.PanelLeft(), "切换侧栏 (Ctrl+B)", components.ButtonGhost).Key("titlebar-left-toggle")
		leftBtn.Style(style.NoShrink(true))
		components.Tooltip(leftBtn, "切换侧栏 (Ctrl+B)")
		if !s.leftCollapsed {
			leftBtn.Style(style.Background(tok.AccentSoftBg), style.TextColor(tok.Accent))
		}
		leftBtn.OnClick(func() {
			s.SetLeftExpanded(!s.LeftExpanded())
		})

		// Back & Forward navigation history
		backBtn := components.IconButton(lucide.ArrowLeft(), "后退 (Alt+←)", components.ButtonGhost)
		backBtn.Style(style.NoShrink(true))
		backBtn.Disabled(!s.CanBack())
		backBtn.OnClick(func() {
			s.GoBack()
			s.Invalidate()
		})
		fwdBtn := components.IconButton(lucide.ArrowRight(), "前进 (Alt+→)", components.ButtonGhost)
		fwdBtn.Style(style.NoShrink(true))
		fwdBtn.Disabled(!s.CanForward())
		fwdBtn.OnClick(func() {
			s.GoForward()
			s.Invalidate()
		})

		if s.leafCount() == 1 {
			if leaf := s.firstLeaf(s.RootPane); leaf != nil {
				ui.Box().Style(
					style.Width(1),
					style.Height(float32(tok.Spacing16)),
					style.Background(tok.HairlineDivider),
					style.Margin(0, float32(tok.Spacing4)),
					style.NoShrink(true),
				)
				s.renderInlineTabStrip(tok, leaf)
				ui.Box().Key("tab-bar-blank-"+leaf.ID).
					DragWindow().
					Style(style.Grow(1), style.MinWidth(float32(tok.Spacing16)), style.Height(float32(tok.Spacing24)))
			} else {
				ui.Box().DragWindow().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing16)), style.Height(float32(tok.Spacing24)))
			}
		} else {
			ui.Box().DragWindow().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing16)), style.Height(float32(tok.Spacing24)))
		}

		// Right utility cluster (flush against tb.Right caption reserve)
		if s.Loading {
			ui.Text("加载中…").Style(style.TextColor(tok.TextMuted), style.FontSize(float32(tok.TextMeta)), style.Shrink(0))
		}
		if s.Error != "" {
			ui.Text(s.Error).Style(
				style.TextColor(tok.Danger), style.FontSize(float32(tok.TextMeta)),
				style.SingleLine(true), style.Ellipsis("…"), style.MaxWidth(float32(tok.Spacing48)*4),
			)
		}
		rdBtn := components.IconButton(lucide.PanelRight(), "大纲与速算抽屉", components.ButtonGhost)
		rdBtn.Style(style.NoShrink(true))
		components.Tooltip(rdBtn, "大纲与速算抽屉")
		if s.RightOpen {
			rdBtn.Style(style.Background(tok.AccentSoftBg), style.TextColor(tok.Accent))
		}
		rdBtn.OnClick(func() {
			s.ToggleRightDrawer()
		})
		ui.Show(func() bool {
			if c == nil {
				return false
			}
			tb := c.TitleBar().Get()
			return tb.Height > 0 && tb.Right == 0 && tb.Left == 0
		}, func() {
			maxBtn := components.IconButton(lucide.Maximize2(), "最大化窗口", components.ButtonGhost)
			maxBtn.Style(style.NoShrink(true))
			maxBtn.MaximizeButton()
		})
	})
}

func trimNoteExt(p string) string {
	lower := strings.ToLower(p)
	if strings.HasSuffix(lower, ".md") {
		return p[:len(p)-len(".md")]
	}
	return p
}

func noteWikiLinkText(relPath string) string {
	norm := strings.Trim(strings.ReplaceAll(strings.TrimSpace(relPath), "\\", "/"), "/")
	if norm == "" {
		return ""
	}
	base := filepath.Base(norm)
	stem := strings.TrimSpace(trimNoteExt(base))
	if stem == "" {
		return ""
	}
	return "[[" + stem + "]]"
}

func (s *Shell) writeClipboard(c *ui.Context, text string) {
	if cur := ui.Current(); cur != nil {
		cur.WriteClipboard(text)
		return
	}
	if c != nil {
		c.WriteClipboard(text)
		return
	}
	if s != nil && s.hostCtx != nil {
		s.hostCtx.WriteClipboard(text)
	}
}

// renderInlineTabStrip renders the horizontal tab scroll strip plus the trailing '+' button
// directly into the current Row (shared by the unified titlebar and split-pane tab bars).
func (s *Shell) renderInlineTabStrip(tok theme.Tokens, pane *PaneNode) {
	c := ui.Current()
	if s.middleHeld == nil {
		s.middleHeld = map[string]bool{}
	}
	tabScroll := ui.ScrollView().Key("tab-scroll-"+pane.ID).
		Scrollbars(false).
		Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Shrink(1), style.MinWidth(0))
	tabScrollSt := s.scrollStateFor("tab-scroll-" + pane.ID)
	tabScroll.TrackScroll(tabScrollSt)
	tabFade := ui.NewMemoFunc(func() edgeFadeState {
		x := tabScrollSt.X()
		maxX := tabScrollSt.MaxX()
		return edgeFadeState{left: x > 2, right: maxX > 2 && x < maxX-2}
	}, nil)
	ui.Effect(func() {
		f := tabFade.Get()
		theme.ApplyEdgeFadeX(tabScroll, tok, f.left, f.right)
	})
	tabScroll.Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
			for idx, tab := range pane.Tabs {
				idx, tab := idx, tab
				active := tab.ID == pane.ActiveTabID
				targetFg := tok.TextMuted
				if active {
					targetFg = tok.Text
				}
				pillAttrs := []style.Attr{
					style.Align(style.Center),
					style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					style.Radius(float32(tok.ControlRadius)),
					style.BorderWidth(0),
					style.Gap(float32(tok.Spacing4)),
					style.NoShrink(true),
					style.When(!active, style.Hover(style.Background(tok.GhostHover))),
					theme.LiquidSurfaceTransition(),
				}
				if active {
					// Paint the active capsule directly on pill (behind its own children)
					// instead of a cross-sibling LiquidLens Match box that slides over and
					// occludes earlier tabs (e.g. 储藏室) as a blank white capsule.
					pillAttrs = append(pillAttrs, style.Background(tok.Surface))
					if tok.Dark {
						pillAttrs = append(pillAttrs,
							style.Shadow(
								style.BoxShadow{Y: 1, Color: tok.SpecularRimTop, Inset: true},
								style.BoxShadow{Y: 1, Blur: 3, Color: tok.ShadowAmbient},
							),
						)
					} else {
						pillAttrs = append(pillAttrs,
							style.Shadow(style.BoxShadow{Y: 1, Blur: 3, Color: tok.ShadowAmbient}),
						)
					}
				} else {
					pillAttrs = append(pillAttrs, style.Background(style.Transparent))
				}
				pill := ui.Row().Key("ptab-" + pane.ID + "-" + tab.ID).Style(pillAttrs...)
				buildTabContextMenu := func(m *kit.Menu) {
					m.Item("关闭").Shortcut("Ctrl+W").Disabled(tab.Pinned || tab.Kind == TabHome).OnClick(func() {
						s.CloseTabInPane(pane.ID, tab.ID)
						s.Invalidate()
					})
					m.Item("关闭其他标签页").OnClick(func() {
						s.CloseOtherTabs(pane.ID, tab.ID)
						s.Invalidate()
					})
					hasClosableRight := false
					for i := range pane.Tabs {
						if pane.Tabs[i].ID == tab.ID {
							for _, rt := range pane.Tabs[i+1:] {
								if !rt.Pinned && rt.Kind != TabHome {
									hasClosableRight = true
									break
								}
							}
							break
						}
					}
					if hasClosableRight {
						m.Item("关闭右侧标签页").OnClick(func() {
							s.CloseTabsToRight(pane.ID, tab.ID)
							s.Invalidate()
						})
					}
					m.Separator()
					m.Item("向右分屏").Shortcut("Ctrl+\\").OnClick(func() {
						cp := tab
						cp.ID = ""
						s.SplitPaneWithTab(pane.ID, cp, "right")
						s.Invalidate()
					})
					m.Item("向下分屏").OnClick(func() {
						cp := tab
						cp.ID = ""
						s.SplitPaneWithTab(pane.ID, cp, "down")
						s.Invalidate()
					})
					if tab.Kind != TabHome {
						pinLbl := "固定标签页"
						if tab.Pinned {
							pinLbl = "取消固定"
						}
						m.Item(pinLbl).OnClick(func() {
							s.TogglePinTab(pane.ID, tab.ID)
							s.Invalidate()
						})
					}
					if tab.Kind == TabFile && tab.FilePath != "" {
						m.Separator()
						m.Item("发给 AsterNous 分析").OnClick(func() {
							s.triggerSendFileToNous(tab.FilePath)
						})
						m.Item("在文件树中定位").OnClick(func() {
							s.SelectedTreePath = tab.FilePath
							if !s.LeftExpanded() {
								s.SetLeftExpanded(true)
							} else {
								s.Invalidate()
							}
						})
						m.Item("复制相对路径").OnClick(func() {
							s.writeClipboard(c, tab.FilePath)
							s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "已复制路径"})
							s.Invalidate()
						})
						m.Item("在资源管理器中显示").Disabled(s.OnRevealInExplorer == nil).OnClick(func() {
							if s.OnRevealInExplorer != nil {
								s.OnRevealInExplorer(tab.FilePath)
							}
						})
					}
				}
				pill.Children(func() {
					selBtn := ui.ButtonBase().Style(style.Justify(style.Start), style.Align(style.Center)).Label("标签:" + tab.Title)
					if active && pane.ID == s.ActivePaneID {
						s.fallbackFocusEl = selBtn
					}
					theme.ApplyTactilePress(selBtn)
					components.Tooltip(selBtn, fmtTabTooltip(tab))
					selBtn.Children(func() {
						ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							var icon *ui.SVG
							switch tab.Kind {
							case TabHome:
								icon = lucide.House()
							case TabCalendar:
								icon = lucide.CalendarDays()
							case TabPantry:
								icon = lucide.Package()
							case TabWorkbench:
								icon = lucide.Wrench()
							case TabGallery:
								icon = lucide.Images()
							case TabChat:
								icon = lucide.Sparkles()
							default:
								icon = s.iconForFilePath(tab.FilePath)
							}
							icoCol := tok.TextMuted
							if active {
								icoCol = tok.InfoText
							}
							ui.Icon(icon).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(icoCol))
							if !(tab.Pinned && tab.Kind == TabCalendar && len(pane.Tabs) > 3) {
								tabMaxW := float32(tok.Spacing48) * 3.6
								if len(pane.Tabs) >= 4 {
									tabMaxW = float32(tok.Spacing48) * 2.8
								}
								tabWeight := style.Medium
								if active {
									tabWeight = style.Semibold
								}
								renderSinglePassFilename(tab.Title, tab.Kind == TabFile, tabMaxW,
									style.FontSize(float32(tok.TextData)), style.FontWeight(tabWeight), style.TextColor(targetFg),
								)
							}
							if tab.Pinned {
								ui.Icon(lucide.Pin()).Style(style.Width(float32(tok.IconSm)*0.85), style.Height(float32(tok.IconSm)*0.85), style.TextColor(tok.TextMuted))
							}
						})
					})
					selBtn.OnClick(func() {
						s.SwitchTabInPane(pane.ID, tab.ID, true)
						s.Invalidate()
					})
					kit.ContextMenu(selBtn, tok, buildTabContextMenu)
					if !tab.Pinned {
						selBtn.OnPointer(func(ev ui.PointerEvent) {
							if ev.Button != 2 {
								return
							}
							switch ev.Kind {
							case ui.PointerPress:
								s.middleHeld[tab.ID] = true
							case ui.PointerRelease:
								if s.middleHeld[tab.ID] {
									s.middleHeld[tab.ID] = false
									s.CloseTabInPane(pane.ID, tab.ID)
									s.Invalidate()
								}
							case ui.PointerCancel:
								s.middleHeld[tab.ID] = false
							}
						})
						clsBtn := components.IconButton(lucide.X(), "关闭 "+tab.Title, components.ButtonGhost).Style(style.NoShrink(true))
						clsBtn.OnClick(func() {
							s.CloseTabInPane(pane.ID, tab.ID)
							s.Invalidate()
						})
					}
				})

				if active {
					if token, pending := s.pendingTabScrollToken(pane.ID, tab.ID); pending {
						pill.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
						if c != nil {
							paneID := pane.ID
							c.Post(func() {
								if pill.Valid() {
									pill.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
									s.markTabScrollApplied(paneID, token)
								}
							})
						} else {
							s.markTabScrollApplied(pane.ID, token)
						}
					}
				}

				pill.Drag(tabDragPayload{PaneID: pane.ID, TabID: tab.ID, Tab: tab})
				pill.OnDrop(func(dragged tabDragPayload, _ ui.Point) {
					if dragged.PaneID == pane.ID && dragged.TabID != tab.ID {
						s.ReorderTabInPane(pane.ID, dragged.TabID, idx)
						s.Invalidate()
					}
				})

				kit.ContextMenu(pill, tok, buildTabContextMenu)
			}
		})
	})
	if ShouldShowTabOverflow(pane) {
		popSig := s.signalPool().Bool("tab-overflow-open:"+pane.ID, nil)
		ovBtn := components.IconButton(lucide.ChevronDown(), "全部打开的标签页", components.ButtonGhost)
		ovBtn.Key("tab-overflow-" + pane.ID).Style(style.NoShrink(true)).OnClick(func() {
			popSig.Set(!popSig.Peek())
		})
		components.Tooltip(ovBtn, fmt.Sprintf("全部标签页 (%d)", len(pane.Tabs)))
		components.Popover(ovBtn, popSig, func(panel ui.Element) {
			panel.Style(
				style.MinWidth(float32(tok.Spacing48)*4),
				style.MaxWidth(float32(tok.Spacing48)*6),
				style.MaxHeight(float32(tok.Spacing48)*7),
				style.Padding(float32(tok.Spacing4)),
				style.Gap(2),
			)
			panel.Children(func() {
				ui.ScrollView().Style(style.Width(style.Fill), style.MaxHeight(float32(tok.Spacing48)*6)).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
						for _, t := range OverflowTabsList(pane) {
							t := t
							isAct := t.ID == pane.ActiveTabID
							rowBg := style.Transparent
							if isAct {
								rowBg = tok.SelectedRow
							}
							row := ui.Row().Key("tab-ov-item:"+pane.ID+":"+t.ID).Style(
								style.Width(style.Fill),
								style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
								style.Radius(float32(tok.ControlRadius)),
								style.Background(rowBg),
								style.Hover(style.Background(tok.GhostHover)),
								style.Align(style.Center),
								style.Gap(float32(tok.Spacing8)),
							)
							row.OnClick(func() {
								popSig.Set(false)
								s.SwitchTabInPane(pane.ID, t.ID, true)
								s.Invalidate()
							})
							row.Children(func() {
								fw := style.Regular
								if isAct {
									fw = style.Semibold
								}
								ui.Text(t.Title).Style(
									style.FontSize(float32(tok.TextData)),
									style.FontWeight(fw),
									style.TextColor(tok.Text),
									style.SingleLine(true),
									style.Ellipsis("…"),
									style.Grow(1),
									style.MinWidth(0),
								)
								if !t.Pinned {
									components.IconButton(lucide.X(), "关闭 "+t.Title, components.ButtonGhost).
										Style(style.NoShrink(true)).
										OnClick(func() {
											s.CloseTabInPane(pane.ID, t.ID)
											s.Invalidate()
										})
								}
							})
						}
					})
				})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				closeOthersBtn := ui.ButtonBase().Key("tab-ov-close-others:"+pane.ID).Label("关闭其他标签页").Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					style.Radius(float32(tok.ControlRadius)),
					style.Justify(style.Start),
					style.Hover(style.Background(tok.GhostHover)),
				)
				closeOthersBtn.Children(func() {
					ui.Text("关闭其他标签页").Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
					)
				})
				closeOthersBtn.OnClick(func() {
					popSig.Set(false)
					s.CloseOtherTabs(pane.ID, pane.ActiveTabID)
					s.Invalidate()
				})
			})
		})
	}
	addBtn := components.IconButton(lucide.Plus(), "回到主页", components.ButtonGhost)
	addBtn.Style(style.NoShrink(true))
	addBtn.OnClick(func() {
		s.ActivePaneID = pane.ID
		s.OpenHomeTab()
		s.Invalidate()
	})
}

func (s *Shell) renderPaneTabBar(tok theme.Tokens, pane *PaneNode) {
	isFirstPane := s.firstLeaf(s.RootPane) == pane
	isLastPane := s.lastLeaf(s.RootPane) == pane
	isFocusedPane := pane.ID == s.ActivePaneID
	multiPane := s.leafCount() > 1
	showLocalChrome := !s.inSplitViewRoot

	wrapCol := ui.Column().Style(style.Width(style.Fill))
	wrapCol.Children(func() {
		if multiPane {
			accentBarCol := tok.HairlineDivider
			if isFocusedPane {
				accentBarCol = tok.Accent
			}
			ui.Box().Style(style.Width(style.Fill), style.Height(2), style.Radius(float32(tok.PillRadius)), style.Background(accentBarCol))
		}

		baseBarMinH := float32(tok.ButtonHeight) + float32(tok.Spacing8)
		bar := ui.Row().Style(
			style.Width(style.Fill),
			style.MinHeight(baseBarMinH),
			style.Padding(float32(tok.Spacing4), 0),
			style.Align(style.Center),
			style.Gap(float32(tok.Spacing4)),
		)
		bar.Children(func() {
			if showLocalChrome && isFirstPane {
				backBtn := components.IconButton(lucide.ArrowLeft(), "后退 (Alt+←)", components.ButtonGhost)
				backBtn.Disabled(!s.CanBack())
				backBtn.OnClick(func() {
					s.GoBack()
					s.Invalidate()
				})
				fwdBtn := components.IconButton(lucide.ArrowRight(), "前进 (Alt+→)", components.ButtonGhost)
				fwdBtn.Disabled(!s.CanForward())
				fwdBtn.OnClick(func() {
					s.GoForward()
					s.Invalidate()
				})
			}

			s.renderInlineTabStrip(tok, pane)

			spacerArea := ui.Box().Key("tab-bar-blank-"+pane.ID).
				Style(style.Grow(1), style.MinWidth(float32(tok.Spacing16)), style.Height(float32(tok.Spacing24)))
			_ = spacerArea

			if showLocalChrome && isLastPane {
				if s.Loading {
					ui.Text("加载中…").Style(style.TextColor(tok.TextMuted), style.FontSize(float32(tok.TextMeta)), style.Shrink(0))
				}
				if s.Error != "" {
					ui.Text(s.Error).Style(
						style.TextColor(tok.Danger), style.FontSize(float32(tok.TextMeta)),
						style.SingleLine(true), style.Ellipsis("…"), style.MaxWidth(float32(tok.Spacing48)*4),
					)
				}
				rdBtn := components.IconButton(lucide.PanelRight(), "大纲与速算抽屉", components.ButtonGhost)
				components.Tooltip(rdBtn, "大纲与速算抽屉")
				if s.RightOpen {
					rdBtn.Style(style.Background(tok.AccentSoftBg))
				}
				rdBtn.OnClick(func() {
					s.ToggleRightDrawer()
				})
			}
		})
	})
}

func (s *Shell) lastLeaf(n *PaneNode) *PaneNode {
	if n == nil {
		return nil
	}
	if n.isLeaf() {
		return n
	}
	if r := s.lastLeaf(n.Second); r != nil {
		return r
	}
	return s.lastLeaf(n.First)
}

func detectDropZoneAt(box ui.Element, at ui.Point) string {
	lx, ly, ok := box.WindowToLocal(at.X, at.Y)
	if !ok {
		return "center"
	}
	r := box.Bounds()
	w, h := r.W, r.H
	if w <= 0 || h <= 0 {
		return "center"
	}
	rx, ry := lx/w, ly/h
	switch {
	case rx < 0.25:
		return "left"
	case rx > 0.75:
		return "right"
	case ry < 0.25:
		return "up"
	case ry > 0.75:
		return "down"
	default:
		return "center"
	}
}

type splitPreviewMatch struct{ PaneID string }

func (s *Shell) renderDropZoneOverlay(tok theme.Tokens, paneID, zone string) {
	pad := float32(tok.Spacing8)
	attrs := []style.Attr{
		style.Position(style.Absolute),
		style.Radius(float32(tok.PanelRadius)),
		style.Background(tok.InfoBg),
		style.BorderWidth(1),
		style.BorderColor(tok.InfoText),
		theme.LiquidSplitTransition(splitPreviewMatch{PaneID: paneID}),
	}
	switch zone {
	case "left":
		attrs = append(attrs, style.Left(pad), style.Top(pad), style.Bottom(pad), style.Width(style.Percent(48)))
	case "right":
		attrs = append(attrs, style.Right(pad), style.Top(pad), style.Bottom(pad), style.Width(style.Percent(48)))
	case "up":
		attrs = append(attrs, style.Left(pad), style.Right(pad), style.Top(pad), style.Height(style.Percent(48)))
	case "down":
		attrs = append(attrs, style.Left(pad), style.Right(pad), style.Bottom(pad), style.Height(style.Percent(48)))
	default:
		attrs = append(attrs, style.Left(pad), style.Right(pad), style.Top(pad), style.Bottom(pad))
	}
	ui.Box().Key("split-ov-" + paneID + "-" + zone).Style(attrs...)
}

func (s *Shell) desktopRightDrawerWidth(_ theme.Tokens, winW float32) float32 {
	if s.RightTab == 3 || s.RightTab == RightTabPlugin || s.RightTab == RightTabCalendar {
		if winW > 0 && winW < 1100 {
			return 300
		}
		return 360
	}
	if winW > 0 && winW < 1100 {
		return 264
	}
	return 300
}

func (s *Shell) ensureLeftSidebarWidthSignal() *ui.Signal[float32] {
	if s.leftSidebarW == nil {
		s.leftSidebarW = ui.NewSignal(float32(260))
	}
	return s.leftSidebarW
}

func (s *Shell) ensureRightDrawerWidthSignal() (*ui.Signal[float32], float32) {
	if s.RightTab == 3 || s.RightTab == RightTabPlugin || s.RightTab == RightTabCalendar {
		if s.rightNousW == nil {
			s.rightNousW = ui.NewSignal(float32(360))
		}
		return s.rightNousW, 360
	}
	if s.rightDrawerW == nil {
		s.rightDrawerW = ui.NewSignal(float32(300))
	}
	return s.rightDrawerW, 300
}

func (s *Shell) renderDesktopRightDrawer(tok theme.Tokens, rightW float32) {
	c := ui.Current()
	wAttr := style.Width(style.Fill)
	if rightW > 0 {
		wAttr = style.Width(rightW)
	}
	rightWrap := ui.Column().Key("right-drawer-island-wrap").Style(
		wAttr, style.Height(style.Fill), style.MinWidth(0),
		style.Padding(float32(tok.Spacing8), float32(tok.Spacing4), float32(tok.Spacing8), float32(tok.Spacing4)),
		style.Background(tok.RailBackground),
	)
	rightWrap.Children(func() {
		rightCol := ui.Column().Key("right-drawer-island").Style(
			style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.MinHeight(0),
		)
		applyFloatingIsland(rightCol, tok)
		rightCol.Children(func() {
			hdrRow := ui.Row().Key("right-drawer-header").Style(
				style.Width(style.Fill),
				style.Height(float32(tok.Spacing32)),
				style.Padding(0, float32(tok.Spacing8), 0, float32(tok.Spacing12)),
				style.BorderWidth(0, 0, 1, 0), style.BorderColor(tok.BorderSubtle),
				style.Background(tok.Surface),
				style.Align(style.Center),
				style.Gap(float32(tok.Spacing4)),
				style.NoShrink(true),
			)
			hdrRow.Children(func() {
				s.rightDrawerHeader()
				if s.RightTab == 3 {
					s.renderNousSettingsToggleBtn(tok)
				}
				closeBtn := components.IconButton(lucide.X(), "收起抽屉", components.ButtonGhost).Key("right-drawer-close")
				closeBtn.Style(style.NoShrink(true))
				closeBtn.OnClick(func() {
					s.ToggleRightDrawer()
				})
			})
			bodyBox := ui.Column().Style(
				style.Width(style.Fill),
				style.Grow(1),
				style.MinHeight(0),
				style.Background(func() style.Color {
					if c != nil && c.Vibrancy().Get() {
						return style.Transparent
					}
					return tok.Surface
				}),
			)
			bodyBox.Children(func() {
				s.rightDrawerBodyOnly(tok)
			})
		})
	})
}

// RenderSplitView renders the complete headless Obsidian frame (auto-switching to
// the responsive mobile shell when viewport < 680dp or ForceMobilePreview is set).
func (s *Shell) RenderSplitView() {
	s.withHost(s.renderSplitView)
}

func (s *Shell) renderSplitView() {
	c := ui.Current()
	s.EnsureTabs()
	s.SyncThemeLook()
	ui.DynamicOn(func() pageLookKey {
		return s.currentPageLookKey(c)
	}, func(pk pageLookKey) {
		tok := peekTokens(c)
		if pk.mobile {
			s.renderMobileWorkbench(tok)
			return
		}
		s.syncNarrowAutoCollapse()
		s.inSplitViewRoot = true
		defer func() { s.inSplitViewRoot = false }()
		s.syncTourRightDrawer()
		leftSig := s.ensureLeftSidebarWidthSignal()
		rightSig, rightResetW := s.ensureRightDrawerWidthSignal()
		rightOpen := s.RightOpen

		root := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.RailBackground))
		root.Children(func() {
			// Row 1: Unified Full-Width Top Titlebar (sole owner of tb.Left / tb.Right / tb.Height)
			s.renderDesktopTitleBar(tok)

			// Row 2: Main Workbench Body (three floating rounded surface islands on quiet desk canvas)
			ui.Row().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Background(tok.RailBackground)).Children(func() {
				// Fixed 40px slim ribbon directly on the desk canvas (borderless)
				s.renderRibbon(tok)

				leftPane := func() {
					if s.leftCollapsed {
						return
					}
					leftWrap := ui.Column().Key("left-sidebar-island-wrap").Style(
						style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0),
						style.Padding(float32(tok.Spacing8), float32(tok.Spacing4), float32(tok.Spacing8), float32(tok.Spacing4)),
						style.Background(tok.RailBackground),
					)
					leftWrap.Children(func() {
						leftCol := ui.Column().Key("left-sidebar-island").Style(
							style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.MinHeight(0),
						)
						applyFloatingIsland(leftCol, tok)
						leftCol.Children(func() {
							ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0)).Children(func() {
								s.renderFileTreePane(tok)
							})
							ui.Box().Style(style.Padding(float32(tok.Spacing8))).Children(func() {
								s.navigationFooter()
							})
						})
					})
				}

				centerAndRightPane := func() {
					centerPane := func() {
						ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0)).Children(func() {
							ui.Box().Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0)).Children(func() {
								s.page()
							})
						})
					}
					rightPane := func() {
						if !rightOpen {
							return
						}
						s.renderDesktopRightDrawer(tok, 0)
					}
					rightLimits := func(room float32) ui.SplitLimits {
						const minCenter = float32(440)
						const minRight = float32(240)
						maxRight := float32(460)
						if room > 0 && room-minCenter < maxRight {
							maxRight = room - minCenter
						}
						if maxRight < minRight {
							maxRight = minRight
						}
						firstMin := minCenter
						if room > 0 && room-minRight < firstMin {
							firstMin = max(float32(40), room-minRight)
						}
						return ui.SplitLimits{
							FirstMin:  firstMin,
							SecondMin: minRight,
							SecondMax: maxRight,
						}
					}
					renderAccessibleHorizontalSplit(tok, accessibleSplitOpts{
						key:          "shell-right-split",
						dividerLabel: "右侧抽屉分隔线",
						size:         rightSig,
						second:       true,
						collapsed:    !rightOpen,
						resetW:       rightResetW,
						limits:       rightLimits,
						first:        centerPane,
						secondFn:     rightPane,
						attrs:        []style.Attr{style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0)},
					})
				}

				leftLimits := func(room float32) ui.SplitLimits {
					const minCenter = float32(440)
					const minLeft = float32(200)
					reserveRight := float32(0)
					if rightOpen {
						reserveRight = 240
					}
					minSecond := minCenter + reserveRight
					maxLeft := float32(360)
					if room > 0 && room-minSecond < maxLeft {
						maxLeft = room - minSecond
					}
					if maxLeft < minLeft {
						maxLeft = minLeft
					}
					secMin := minSecond
					if room > 0 && room-minLeft < secMin {
						secMin = max(float32(40), room-minLeft)
					}
					return ui.SplitLimits{
						FirstMin:  minLeft,
						FirstMax:  maxLeft,
						SecondMin: secMin,
					}
				}
				renderAccessibleHorizontalSplit(tok, accessibleSplitOpts{
					key:          "shell-left-split",
					dividerLabel: "左侧边栏分隔线",
					size:         leftSig,
					second:       false,
					collapsed:    s.leftCollapsed,
					resetW:       260,
					limits:       leftLimits,
					first:        leftPane,
					secondFn:     centerAndRightPane,
					attrs:        []style.Attr{style.Grow(1), style.Height(style.Fill), style.MinWidth(0)},
				})

				s.renderDesktopRightRail(tok)
			})

			s.renderFloatingAsterNous()
			s.renderSpotlightTour(tok)
			s.renderShellPrepPad(tok)
		})
	})
	s.renderNousRootOverlays()
}

type accessibleSplitOpts struct {
	key          string
	dividerLabel string
	size         *ui.Signal[float32]
	second       bool
	collapsed    bool
	resetW       float32
	limits       func(room float32) ui.SplitLimits
	first        func()
	secondFn     func()
	attrs        []style.Attr
}

func clampAccessibleSplitSize(v, room float32, second bool, limFn func(float32) ui.SplitLimits) (clamped, lo, hi float32) {
	const minPane = float32(40)
	const divW = float32(1)
	var l ui.SplitLimits
	if limFn != nil {
		l = limFn(room)
	}
	if second {
		l = ui.SplitLimits{
			FirstMin:  l.SecondMin,
			FirstMax:  l.SecondMax,
			SecondMin: l.FirstMin,
			SecondMax: l.FirstMax,
		}
	}
	firstMin := max(l.FirstMin, minPane)
	secondMin := max(l.SecondMin, minPane)
	lo = firstMin
	hi = v
	if l.FirstMax > 0 {
		hi = max(l.FirstMax, firstMin)
	}
	if room > 0 {
		avail := max(room-divW, 0)
		maxByRoom := max(avail-secondMin, firstMin)
		if l.FirstMax > 0 {
			hi = min(max(l.FirstMax, firstMin), maxByRoom)
		} else {
			hi = maxByRoom
		}
		if l.SecondMax > 0 {
			minBySecond := avail - max(l.SecondMax, secondMin)
			if minBySecond > lo {
				lo = minBySecond
			}
		}
	}
	if hi < lo {
		hi = lo
	}
	clamped = min(max(v, lo), hi)
	return clamped, lo, hi
}

// renderAccessibleHorizontalSplit renders a resizable horizontal split pane whose
// RoleSplitter divider handle carries an explicit, distinct accessible label (unlike
// ui.Split's hardcoded "Divider"), supporting pointer drag, double-click reset, and arrow keys.
func renderAccessibleHorizontalSplit(tok theme.Tokens, opts accessibleSplitOpts) {
	rowAttrs := make([]style.Attr, 0, len(opts.attrs)+3)
	rowAttrs = append(rowAttrs, style.Align(style.Stretch), style.MinWidth(0), style.MinHeight(0))
	rowAttrs = append(rowAttrs, opts.attrs...)
	row := ui.Row().Key(opts.key).Style(rowAttrs...)

	hovered := ui.NewSignal(false)
	dragging := ui.NewSignal(false)
	var dragStartX, dragStartSize float32

	curSize := func() float32 {
		room := row.Size().Get().Width
		v := opts.size.Get()
		clamped, _, _ := clampAccessibleSplitSize(v, room, opts.second, opts.limits)
		return clamped
	}
	curBounds := func() (clamped, lo, hi float32) {
		room := row.Size().Peek().Width
		v := opts.size.Peek()
		return clampAccessibleSplitSize(v, room, opts.second, opts.limits)
	}
	setClamped := func(next float32) {
		room := row.Size().Peek().Width
		clamped, _, _ := clampAccessibleSplitSize(next, room, opts.second, opts.limits)
		if opts.size.Peek() != clamped {
			opts.size.Set(clamped)
		}
	}

	row.Children(func() {
		// First pane
		firstAttrs := []style.Attr{style.Height(style.Fill), style.Overflow(style.Clip)}
		if !opts.second {
			firstAttrs = append(firstAttrs, style.Width(curSize), style.NoShrink(true))
		} else {
			firstAttrs = append(firstAttrs, style.Grow(1), style.MinWidth(0))
		}
		firstBox := ui.Box().Style(firstAttrs...)
		if !opts.second && opts.collapsed {
			firstBox.Hidden(true)
		}
		firstBox.Children(opts.first)

		// Accessible RoleSplitter divider handle
		if !opts.collapsed {
			div := ui.Box().
				Key(opts.key+"-divider").
				Focusable().
				Role(ui.RoleSplitter).
				Orientation(ui.Vertical).
				Label(opts.dividerLabel).
				Style(
					style.Width(1),
					style.Height(style.Fill),
					style.NoShrink(true),
					style.ZIndex(2),
					style.Cursor(style.CursorResizeEW),
					style.Background(func() style.Color {
						if hovered.Get() || dragging.Get() {
							return tok.Accent
						}
						return tok.BorderSubtle
					}),
				)
			_, initLo, initHi := curBounds()
			div.Range(float64(initLo), float64(initHi), func() float64 {
				return float64(curSize())
			})
			div.Children(func() {
				// Wider invisible drag grip centered over the 1px divider line
				// (use X(-3) transform offset since layout lengths cannot be negative in MyGo).
				grip := ui.Box().Style(
					style.Position(style.Absolute),
					style.Top(0),
					style.Bottom(0),
					style.Left(0),
					style.X(-3),
					style.Width(7),
					style.Cursor(style.CursorResizeEW),
				)
				grip.OnHover(func(in bool) { hovered.Set(in) })
				grip.OnPointer(func(ev ui.PointerEvent) {
					switch ev.Kind {
					case ui.PointerPress:
						if ev.Button != 0 {
							return
						}
						div.Focus()
						if ev.Clicks >= 2 && opts.resetW > 0 {
							setClamped(opts.resetW)
							return
						}
						dragStartX = ev.Window.X
						dragStartSize, _, _ = curBounds()
						dragging.Set(true)
					case ui.PointerMove:
						if !dragging.Peek() {
							return
						}
						dx := ev.Window.X - dragStartX
						if opts.second {
							dx = -dx
						}
						setClamped(dragStartSize + dx)
					case ui.PointerRelease, ui.PointerCancel:
						if dragging.Peek() {
							dragging.Set(false)
						}
					}
				})
			})
			div.OnKey(func(ev ui.KeyEvent) bool {
				if ev.Mods != 0 {
					return false
				}
				cur, lo, hi := curBounds()
				const step = float32(10)
				switch ev.Key {
				case ui.KeyLeft:
					if opts.second {
						setClamped(cur + step)
					} else {
						setClamped(cur - step)
					}
					return true
				case ui.KeyRight:
					if opts.second {
						setClamped(cur - step)
					} else {
						setClamped(cur + step)
					}
					return true
				case ui.KeyHome:
					setClamped(lo)
					return true
				case ui.KeyEnd:
					setClamped(hi)
					return true
				case ui.KeyEnter, ui.KeySpace:
					if opts.resetW > 0 {
						setClamped(opts.resetW)
						return true
					}
				}
				return false
			})
		}

		// Second pane
		secAttrs := []style.Attr{style.Height(style.Fill), style.Overflow(style.Clip)}
		if opts.second {
			secAttrs = append(secAttrs, style.Width(curSize), style.NoShrink(true))
		} else {
			secAttrs = append(secAttrs, style.Grow(1), style.MinWidth(0))
		}
		secBox := ui.Box().Style(secAttrs...)
		if opts.second && opts.collapsed {
			secBox.Hidden(true)
		}
		secBox.Children(opts.secondFn)
	})
}

const timerStripCompactN = 2

func orderedTimers(timers []runs.ActiveTimer) []runs.ActiveTimer {
	out := make([]runs.ActiveTimer, len(timers))
	copy(out, timers)
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := out[i].RemainingS, out[j].RemainingS
		if ri == nil || rj == nil {
			return rj == nil && ri != nil
		}
		return *ri < *rj
	})
	return out
}

func (s *Shell) timerStrip() {
	c := ui.Current()
	if len(s.ActiveTimers) == 0 {
		return
	}
	timers := orderedTimers(s.ActiveTimers)
	shown := timers
	hidden := 0
	if !s.TimersExpanded && len(timers) > timerStripCompactN {
		shown = timers[:timerStripCompactN]
		hidden = len(timers) - timerStripCompactN
	}
	t := peekTheme(c)
	tok := theme.GetTokens(t)
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Padding(t.Space(1), t.Space(2)), style.Gap(t.Space(2)), style.Background(tok.Surface)).Children(func() {
		ui.Text("计时中").Style(style.TextColor(tok.TextMuted), style.FontSize(float32(tok.TextMeta)))
		for _, timer := range shown {
			timer := timer
			label := timer.RunTitle + " · " + formatTimerClock(timer)
			components.Button(label, components.ButtonGhost).OnClick(func() {
				if s.OnTimerSelect != nil {
					s.OnTimerSelect(timer.RunID)
					s.Invalidate()
				}
			})
		}
		if hidden > 0 {
			components.Button(fmt.Sprintf("＋%d 更多", hidden), components.ButtonGhost).OnClick(func() {
				s.TimersExpanded = true
				s.Invalidate()
			})
		}
		if s.TimersExpanded && len(timers) > timerStripCompactN {
			components.Button("收起", components.ButtonGhost).OnClick(func() {
				s.TimersExpanded = false
				s.Invalidate()
			})
		}
	})
}

func compactTimerName(title string, maxRunes int) string {
	t := strings.TrimSpace(title)
	if t == "" {
		t = "计时中"
	}
	if maxRunes <= 0 {
		return t
	}
	runes := []rune(t)
	if len(runes) <= maxRunes {
		return t
	}
	return string(runes[:maxRunes-1]) + "…"
}

func formatCompactTimerMMSS(timer runs.ActiveTimer) string {
	total := timer.ElapsedS
	if timer.RemainingS != nil {
		total = *timer.RemainingS
	}
	h, m, sec := total/3600, (total%3600)/60, total%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, sec)
	}
	return fmt.Sprintf("%02d:%02d", m, sec)
}

func (s *Shell) renderDesktopTimerDockPill(tok theme.Tokens) {
	timers := orderedTimers(s.ActiveTimers)
	if len(timers) == 0 {
		return
	}
	primary := timers[0]
	bg := tok.Text
	fg := tok.Surface
	dot := tok.Surface
	if tok.Dark {
		bg = tok.Elevated
		fg = tok.Text
		dot = tok.Accent
	}
	pillAttrs := []style.Attr{
		style.Height(float32(tok.Spacing20)),
		style.Radius(float32(tok.PillRadius)),
		style.Background(bg),
		style.Align(style.Center),
		style.Padding(0, float32(tok.Spacing8)),
		style.Gap(float32(tok.Spacing4)),
		style.NoShrink(true),
	}
	if tok.Dark {
		pillAttrs = append(pillAttrs, style.BorderWidth(1), style.BorderColor(tok.Line2))
	}
	ui.Row().Key("status-timer-dock-pill").Style(pillAttrs...).Children(func() {
		jumpBtn := ui.ButtonBase().Key("status-timer-dock-primary").Style(
			style.Padding(0),
			style.Background(style.Transparent),
			style.BorderWidth(0),
			style.Align(style.Center),
			style.Gap(float32(tok.Spacing4)),
		).Label("跳转到运行中实验")
		jumpBtn.Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Box().Style(style.Width(6), style.Height(6), style.Radius(float32(tok.PillRadius)), style.Background(dot), style.NoShrink(true))
				ui.Text(compactTimerName(primary.RunTitle, 14)).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.FontWeight(style.Medium),
					style.TextColor(fg),
					style.SingleLine(true),
				)
				ui.Text(formatCompactTimerMMSS(primary)).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.FontWeight(style.Semibold),
					style.TextColor(fg),
					style.FontFeatures("tnum"),
					style.SingleLine(true),
				)
			})
		})
		components.Tooltip(jumpBtn, "点击跳转到运行中实验")
		jumpBtn.OnClick(func() {
			if s.OnTimerSelect != nil {
				s.OnTimerSelect(primary.RunID)
				s.Invalidate()
			}
		})

		if len(timers) > 1 {
			popSig := s.boolSignal("status-timer-dock-pop", false, nil)
			moreBtn := ui.ButtonBase().Key("status-timer-dock-more").Style(
				style.Padding(0, float32(tok.Spacing4)),
				style.Radius(float32(tok.PillRadius)),
				style.Background(fg.Alpha(0.16)),
				style.BorderWidth(0),
				style.Align(style.Center),
				style.Justify(style.Center),
			).Label("展开全部计时器")
			moreBtn.Children(func() {
				ui.Textf("+%d", len(timers)-1).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.FontWeight(style.Semibold),
					style.TextColor(fg),
					style.FontFeatures("tnum"),
					style.SingleLine(true),
				)
			})
			moreBtn.OnClick(func() {
				popSig.Set(!popSig.Peek())
			})
			components.Popover(moreBtn, popSig, func(panel ui.Element) {
				panel.Style(
					style.Width(280),
					style.Padding(float32(tok.Spacing8)),
					style.Gap(float32(tok.Spacing4)),
					style.Radius(float32(tok.PanelRadius)),
					style.Background(tok.Surface),
					style.BorderWidth(1),
					style.BorderColor(tok.Border),
				)
				panel.Children(func() {
					ui.Textf("进行中计时器（%d）", len(timers)).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.FontWeight(style.Semibold),
						style.TextColor(tok.TextMuted),
						style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					)
					for _, tm := range timers {
						tm := tm
						rowBtn := ui.ButtonBase().Key("status-timer-pop-"+tm.RunID+"-"+tm.TimerID).Style(
							style.Width(style.Fill),
							style.Padding(float32(tok.Spacing8)),
							style.Radius(float32(tok.ControlRadius)),
							style.Hover(style.Background(tok.GhostHover)),
							style.Align(style.Center),
							style.Gap(float32(tok.Spacing8)),
						).Label("跳转 " + tm.RunTitle)
						rowBtn.Children(func() {
							ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
								ui.Box().Style(style.Width(6), style.Height(6), style.Radius(float32(tok.PillRadius)), style.Background(tok.Accent), style.NoShrink(true))
								ui.Text(compactTimerName(tm.RunTitle, 20)).Style(
									style.FontSize(float32(tok.TextMeta)),
									style.TextColor(tok.Text),
									style.Grow(1),
									style.MinWidth(0),
									style.SingleLine(true),
									style.Ellipsis("…"),
								)
								ui.Text(formatCompactTimerMMSS(tm)).Style(
									style.FontSize(float32(tok.TextMeta)),
									style.FontWeight(style.Semibold),
									style.TextColor(tok.Accent),
									style.FontFeatures("tnum"),
									style.SingleLine(true),
									style.NoShrink(true),
								)
							})
						})
						rowBtn.OnClick(func() {
							popSig.Set(false)
							if s.OnTimerSelect != nil {
								s.OnTimerSelect(tm.RunID)
								s.Invalidate()
							}
						})
					}
				})
			})
		}
	})
}

func formatTimerClock(timer runs.ActiveTimer) string {
	if timer.RemainingS != nil {
		return "剩余 " + formatDuration(*timer.RemainingS)
	}
	return "已计时 " + formatDuration(timer.ElapsedS)
}

func formatDuration(total uint64) string {
	h, m, sec := total/3600, (total%3600)/60, total%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, sec)
	}
	return fmt.Sprintf("%d:%02d", m, sec)
}

func statusLabel(status string) string {
	switch status {
	case "in_progress":
		return "进行中"
	case "planned":
		return "计划中"
	case "completed":
		return "已完成"
	case "blocked":
		return "阻塞"
	case "cancelled":
		return "已取消"
	}
	return status
}

func (s *Shell) Quit() {
	if w := s.MyGoWindow(); w != nil {
		w.OnClosed(func() { mygo.App.Quit() })
	}
}

type shellMenuState struct {
	open *ui.Signal[bool]
}

type shellMenu struct {
	s       *Shell
	openSig *ui.Signal[bool]
	tok     theme.Tokens
	asSheet bool
	divide  bool
	shown   bool
	items   []shellMenuRow
}

type shellMenuRow struct {
	e       ui.Element
	enabled bool
}

type shellMenuItem struct {
	m        *shellMenu
	label    string
	disabled bool
	onClick  func()
	built    bool
}

func (m *shellMenu) Item(label string) *shellMenuItem {
	it := &shellMenuItem{m: m, label: label}
	m.buildItem(it)
	return it
}

func (m *shellMenu) Separator() {
	m.divide = true
}

func (it *shellMenuItem) Disabled(d bool) *shellMenuItem {
	it.disabled = d
	return it
}

func (it *shellMenuItem) OnClick(fn func()) *shellMenuItem {
	it.onClick = fn
	return it
}

func (m *shellMenu) dividing() {
	if m.divide && m.shown {
		ui.Box().Style(
			style.Width(style.Fill), style.Height(1),
			style.Margin(float32(m.tok.Spacing4), float32(m.tok.Spacing8), float32(m.tok.Spacing4), float32(m.tok.Spacing8)),
			style.Background(m.tok.HairlineDivider), style.NoShrink(true),
		)
	}
	m.divide = false
}

func (m *shellMenu) buildItem(it *shellMenuItem) {
	if it == nil || it.built {
		return
	}
	it.built = true
	m.dividing()
	m.shown = true
	tok := m.tok
	if m.asSheet {
		if len(m.items) > 0 {
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider), style.NoShrink(true))
		}
		rowH := float32(tok.Spacing48)
		fg := tok.Text
		if strings.Contains(it.label, "删除") || strings.Contains(it.label, "移入回收站") {
			fg = tok.DangerText
		}
		b := ui.ButtonBase().Key(len(m.items)).Label(it.label).
			Disabled(func() bool { return it.disabled }).
			Style(
				style.Width(style.Fill), style.MinWidth(0), style.MinHeight(rowH),
				style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)),
				style.Radius(tok.InnerPanelRadius(tok.Spacing4)),
				style.Justify(style.Start), style.Align(style.Center),
				style.Gap(float32(tok.Spacing12)),
				style.Background(tok.Surface), style.TextColor(fg),
				style.When(!it.disabled, style.Pressed(style.Background(tok.GhostActive))),
			).
			Role(ui.RoleMenuItem)
		m.items = append(m.items, shellMenuRow{e: b, enabled: !it.disabled})
		b.Children(func() {
			ui.Text(it.label).Style(style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"), style.FontSize(float32(tok.TextBody)))
		})
		b.OnClick(func() {
			if it.disabled {
				return
			}
			mygo.Haptics.Selection()
			m.openSig.Set(false)
			if it.onClick != nil {
				it.onClick()
			}
			m.s.Invalidate()
		})
		return
	}

	b := ui.ButtonBase().Key(len(m.items)).Label(it.label).
		Disabled(func() bool { return it.disabled }).
		Style(
			style.Width(style.Fill), style.MinWidth(0),
			style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
			style.Radius(tok.InnerPanelRadius(tok.Spacing4)),
			style.Justify(style.Start), style.Align(style.Center),
			style.Gap(float32(tok.Spacing8)), style.TextColor(tok.Text),
			style.Background(style.Transparent),
			style.When(!it.disabled, style.Hover(style.Background(tok.GhostHover))),
			style.Focused(style.Background(tok.GhostHover)),
			ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
		).
		Role(ui.RoleMenuItem)
	m.items = append(m.items, shellMenuRow{e: b, enabled: !it.disabled})
	theme.ApplyTactilePress(b)
	b.Children(func() {
		ui.Text(it.label).Style(style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"), style.FontSize(float32(tok.TextData)))
	})
	b.OnClick(func() {
		if it.disabled {
			return
		}
		m.openSig.Set(false)
		if it.onClick != nil {
			it.onClick()
		}
		m.s.Invalidate()
	})
}

func (m *shellMenu) move(step int) {
	at := -1
	for i, r := range m.items {
		if r.e.Focused() {
			at = i
		}
	}
	if at < 0 {
		if step > 0 {
			m.focusAt(0, 1)
		} else {
			m.focusAt(len(m.items)-1, -1)
		}
		return
	}
	n := len(m.items)
	for i := 1; i <= n; i++ {
		if r := m.items[((at+step*i)%n+n)%n]; r.enabled {
			r.e.Focus()
			return
		}
	}
}

func (m *shellMenu) focusAt(i, step int) {
	for ; i >= 0 && i < len(m.items); i += step {
		if m.items[i].enabled {
			m.items[i].e.Focus()
			return
		}
	}
}

// shellMenuButton attaches a kit-elevated desktop PopoverBase menu (ElevationFloating +
// AnchoredPopoverTransition) or a haptic mobile bottom Sheet (>=48dp rows).
func (s *Shell) shellMenuButton(button ui.Element, build func(m *shellMenu)) {
	c := ui.Current()
	if c == nil || build == nil {
		return
	}
	openSig := ui.NewSignal(false)
	menuCounted := false
	ui.Effect(func() {
		isOpen := openSig.Get()
		if isOpen && !menuCounted {
			menuCounted = true
			s.openShellMenus++
			components.SyncTooltipSuppression(s.hasTooltipBlockingOverlay())
		} else if !isOpen && menuCounted {
			menuCounted = false
			if s.openShellMenus > 0 {
				s.openShellMenus--
			}
			components.SyncTooltipSuppression(s.hasTooltipBlockingOverlay())
		}
	})
	ui.OnCleanup(func() {
		if menuCounted {
			menuCounted = false
			if s.openShellMenus > 0 {
				s.openShellMenus--
			}
			components.SyncTooltipSuppression(s.hasTooltipBlockingOverlay())
		}
	})
	isMobile := s.PeekMobileLayout()
	button.Role(ui.RoleMenuButton)
	button.OnClick(func() {
		next := !openSig.Peek()
		openSig.Set(next)
		if next && isMobile {
			mygo.Haptics.Medium()
		}
	})

	tok := peekTokens(c)
	if isMobile {
		rowH := float32(tok.Spacing48)
		winH := c.Size().Peek().Height
		if winH <= 0 {
			winH = 800
		}
		needH := 5*rowH + rowH + float32(tok.Spacing32) + float32(tok.Spacing24)
		detent := needH / winH
		if detent < 0.34 {
			detent = 0.34
		}
		if detent > 0.88 {
			detent = 0.88
		}
		detents := []float32{detent}
		if detent < 0.82 {
			detents = append(detents, 0.88)
		}
		mobile.Sheet(openSig, mobile.SheetOptions{
			Detents:    detents,
			Background: tok.Surface,
			Label:      "操作菜单",
		}, func() {
			ui.Column().Style(
				style.Width(style.Fill), style.Height(style.Fill),
				style.Padding(float32(tok.Spacing4), float32(tok.Spacing16), float32(tok.Spacing12), float32(tok.Spacing16)),
				style.Gap(float32(tok.Spacing8)),
			).Children(func() {
				ui.ScrollView().Key("sh-sheet-scroll").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
					m := &shellMenu{s: s, openSig: openSig, tok: tok, asSheet: true}
					ui.Column().Style(style.Width(style.Fill), style.Background(tok.Surface), style.Gap(float32(tok.Spacing4))).Children(func() {
						build(m)
					})
				})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				cancelBtn := ui.ButtonBase().Key("sh-sheet-cancel").Style(
					style.Width(style.Fill), style.MinHeight(rowH),
					style.Radius(tok.InnerPanelRadius(tok.Spacing4)),
					style.Background(tok.Elevated),
					style.BorderWidth(1), style.BorderColor(tok.HairlineDivider),
					style.Align(style.Center), style.Justify(style.Center),
					style.Pressed(style.Background(tok.GhostActive)),
				).Label("取消")
				cancelBtn.Children(func() {
					ui.Text("取消").Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Accent))
				})
				cancelBtn.OnClick(func() {
					mygo.Haptics.Selection()
					openSig.Set(false)
				})
			})
		})
		return
	}

	ui.PopoverBase(button, openSig, func(panel ui.Element) {
		panel.Role(ui.RoleMenu).Label("上下文菜单").Focusable().Style(
			style.Direction(style.Vertical),
			style.MinWidth(180), style.MaxWidth(360),
			style.Padding(float32(tok.Spacing4)), style.Gap(1),
			style.Margin(float32(tok.Spacing4), 0, 0, 0),
			style.TextColor(tok.Text),
			theme.AnchoredPopoverTransition(),
		)
		if tok.Dark {
			// Keep Dark & OLED menus fully opaque so underlying light body text never bleeds through.
			panel.Style(
				style.Background(tok.Surface),
				style.Radius(float32(tok.DialogRadius)),
				tokens.TopLitBorder(tok.Tokens, 1),
				style.Shadow(style.BoxShadow{Y: 10, Blur: 30, Color: tok.ShadowColor}),
			)
		} else {
			kit.ApplyElevation(panel, tok, kit.ElevationFloating)
		}

		m := &shellMenu{s: s, openSig: openSig, tok: tok}
		panel.Children(func() {
			build(m)
		})
		panel.OnShortcut(0, ui.KeyDown, func() { m.move(1) })
		panel.OnShortcut(0, ui.KeyUp, func() { m.move(-1) })
		panel.OnShortcut(0, ui.KeyHome, func() { m.focusAt(0, 1) })
		panel.OnShortcut(0, ui.KeyEnd, func() { m.focusAt(len(m.items)-1, -1) })
		if button.FocusVisible() {
			m.focusAt(0, 1)
		} else {
			panel.Focus()
		}
	})
}

// StatusMetaSignal returns the reactive signal backing the desktop bottom status bar metadata label.
func (s *Shell) StatusMetaSignal() *ui.Signal[string] {
	if s.statusMetaSig == nil {
		s.statusMetaSig = ui.NewSignal(s.StatusMetaLabel)
	}
	return s.statusMetaSig
}

// SetStatusMeta updates both StatusMetaLabel and its reactive desktop status bar signal.
// When called during an active UI render pass, the signal write is deferred via c.Post
// so MyGo does not emit a signal-write-during-render warning.
func (s *Shell) SetStatusMeta(label string) {
	if s == nil {
		return
	}
	s.StatusMetaLabel = label
	sig := s.StatusMetaSignal()
	if sig.Peek() == label {
		return
	}
	if c := kit.SafeCurrentContext(); c != nil {
		c.Post(func() {
			if sig.Peek() != s.StatusMetaLabel {
				sig.Set(s.StatusMetaLabel)
			}
		})
		return
	}
	sig.Set(label)
}

func (s *Shell) cachePreviewStatusMeta(relPath, meta string) {
	if s == nil {
		return
	}
	norm := normalizeTabRelPath(relPath)
	if norm == "" || strings.TrimSpace(meta) == "" {
		return
	}
	if s.previewMetaByPath == nil {
		s.previewMetaByPath = make(map[string]string, 8)
	}
	s.previewMetaByPath[norm] = meta
}

func (s *Shell) previewStatusMetaForPath(relPath string) string {
	norm := normalizeTabRelPath(relPath)
	if s != nil && norm != "" && s.previewMetaByPath != nil {
		if meta, ok := s.previewMetaByPath[norm]; ok && meta != "" {
			return meta
		}
	}
	if s != nil && norm != "" && strings.TrimSpace(s.VaultPathInput) != "" {
		abs := filepath.Join(strings.TrimSpace(s.VaultPathInput), filepath.FromSlash(norm))
		if _, err := os.Stat(abs); err == nil {
			data := LoadFilePreview(norm, abs, nil)
			meta := FormatPreviewStatusMeta(data)
			s.cachePreviewStatusMeta(norm, meta)
			return meta
		}
	}
	extBadge := strings.ToUpper(strings.TrimPrefix(filepath.Ext(norm), "."))
	if extBadge == "" {
		extBadge = "FILE"
	}
	return fmt.Sprintf("只读预览 · %s", extBadge)
}
