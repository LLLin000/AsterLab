// Package shell is the AsterLab natively drawn desktop frame: an Obsidian-grade
// peer split-pane workspace built on Onevra's sidebar shell with Ribbon + File Tree,
// Back/Forward history, drag-to-split TabGroups, companion drawer, and Ctrl+O/K palette.
package shell

import (
	"fmt"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"
	"github.com/oneo-me/onevra/source/shells/sidebar"

	"asterlab-mygo-prototype/internal/schedule"
	"asterlab-mygo-prototype/internal/syncengine"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"
	"asterlab-mygo-prototype/modules/runs"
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
}

type DesignItem struct{ ID, Title, Meta string }
type RecentRun struct{ ID, Title, Meta string }

const (
	SyncImagePolicyPreviewOnly    = string(syncengine.PolicyPreviewOnly)
	SyncImagePolicyThreshold      = "threshold"
	SyncImagePolicyAlwaysOriginal = string(syncengine.PolicyAlwaysOriginal)
)

const (
	SyncProviderWebDAV   = "webdav"
	SyncProviderOneDrive = "onedrive"
	SyncProviderGDrive   = "gdrive"
)

// NormalizeSyncProvider maps empty/unknown sync provider strings to canonical keys.
func NormalizeSyncProvider(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case SyncProviderOneDrive:
		return SyncProviderOneDrive
	case SyncProviderGDrive, "google_drive", "google":
		return SyncProviderGDrive
	default:
		return SyncProviderWebDAV
	}
}

// SyncSettings holds WebDAV / OneDrive / Google Drive connection parameters and the
// dual-track scientific image download policy.
type SyncSettings struct {
	Provider          string // "webdav" | "onedrive" | "gdrive"
	Enabled           bool
	Endpoint          string
	Username          string
	Password          string
	RemotePath        string
	AutoIntervalMin   int
	ImagePolicy       string // "preview_only" | "threshold" | "always_original"
	ImageThresholdMB  int    // 1 | 2 | 5 | 10
	WiFiOnlyOriginals bool
	OAuthClientID     string
	OAuthAuthorized   bool
	OAuthAccountHint  string
	OAuthUserCode     string
	OAuthVerifyURL    string
	OAuthPending      bool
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
	RelPath      string
	ConflictPath string
	DetectedAt   string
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
	CalendarMode              int    // 0 = Month Grid, 1 = Week Time Grid
	CalendarCursor            string // YYYY-MM-DD (month / week anchor)
	CalendarEvents            []schedule.Event
	CalendarDomainFilter      schedule.Filter
	calFilterInited           bool
	OnOpenScheduleEvent       func(ev schedule.Event)
	OnToggleScheduleEventDone func(ev schedule.Event)
	OnCreateReagentForDate    func(dateYMD string)
	OnCreateAnimalForDate     func(dateYMD string)
	OnOpenLabGallery          func()
	DayPopoverOpen            bool
	DayPopoverDate            string
	calAnimDir                int
	lastDayClickYMD           string
	lastDayClickAt            time.Time
	weekHoverOn               bool
	weekHoverX                float32
	weekHoverY                float32
	weekHoverDay              int
	weekHoverMins             int
	weekHoverSnapped          bool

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
	Content                  func(*ui.Context)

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
	RightOpen        bool
	RightTab         int
	RightCalc        RightCalcState
	BenchTimer       BenchTimerState
	PantryItems      []QuickPantryItem
	OutlineSteps     []OutlineItem
	OutlineOnlySteps bool
	PaletteOpen      bool
	PaletteMode      string // "" (all) | "files" (Ctrl+O files+pantry) | "commands" (Ctrl+P/K actions)
	PaletteQuery     string
	PaletteCursor    int
	PaletteCommands  []PaletteCommand

	// Vault tree & file lifecycle callbacks
	VaultTree             *vault.TreeNode
	VaultFiles            []vault.FileEntry
	VaultFolders          []string
	FolderTemplates       map[string]string
	OnSetFolderTemplate   func(folderRel, templateRel string)
	SelectedTreePath      string
	CreateTargetFolder    string
	CreateTargetTemplate  string
	VaultSettingsOpen     bool
	Layers                kit.LayerStack
	Commands              *kit.CommandRegistry
	Toasts                *kit.ToastQueue
	RenderPantryInspector func(c *ui.Context, tok theme.Tokens)
	SettingsView          components.SettingsState
	AboutMonochromeLogo   bool
	ThemeSource           string // system | light | dark
	TextScale             float32
	Density               string // comfortable | compact
	ReduceMotion          bool
	DefaultOpenMode       string // edit | read
	DefaultProjectDir     string
	DefaultPlateFormat    int
	DefaultExcessPct      int
	AutoArchiveAssets     bool
	Hotkeys               map[string]string
	HotkeyFilter          string
	ThemePreset           string // aurora | zinc | warm
	LiquidGlass           bool
	themeLookInited       bool
	ForceMobilePreview    bool
	MobileDrawer          string // "" | "tree" | "outline"
	MobilePullAction      string // palette | new_exp | calc | tree
	MobileAutoHideDock    bool
	MobileEditToolbar     bool
	MobileTabSwitcherOpen bool
	MobileMenuSheetOpen   bool
	MobileKeyboardOpen    bool
	MobileDockForceNav    bool
	MobileDockHidden      bool
	MobileDrawerProgress  float32
	MobileSwipeKind       string
	MobilePullOffset      float32
	mobileLastDrawerKind  string
	mobilePrefsInited     bool
	mobileScrollStates    map[string]*ui.ScrollState
	mobileLastScrollY     map[string]float32
	VaultPathInput        string
	HideAssetsInTree      bool
	TrashItems            []vault.TrashItem
	VaultLauncherOpen     bool
	VaultLauncherName     string
	VaultLauncherParent   string
	VaultLauncherSeedDemo bool
	VaultLauncherErr      string
	IsTempSandboxVault    bool
	RecentVaults          []RecentVaultEntry
	folderOpen            map[string]bool
	renamingRelPath       string
	renameDraft           string
	newFolderDialogOpen   bool
	newFolderParent       string
	newFolderName         string

	// Status Bar & Companion Diagnostics / Search fed by host
	StatusSaveLabel        string
	StatusMetaLabel        string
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
	CurrentSnapshots       []vault.SnapshotMeta
	OnRestoreSnapshot      func(relPath, snapshotID string)

	OnActivateTab            func(WorkspaceTab)
	OnSelectOutlineStep      func(stepID string)
	OnLocatePantry           func(itemID string)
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
	OnPickVaultPath          func() string
	OnSwitchVaultPath        func(newPath string)
	OnSwitchVaultPathErr     func(newPath string) error
	OnCreateVault            func(targetPath string, seedDemo bool) error
	OnOpenSandboxVault       func()
	OnDismissVaultLauncher   func()
	OnRemoveRecentVault      func(vaultPath string)
	OnToggleHideAssets       func(hide bool)
	SyncSettings             SyncSettings
	SyncState                SyncStateSummary
	SyncConflicts            []SyncConflictItem
	syncPrefsInited          bool
	syncPasswordVisible      bool
	OnSaveSyncSettings       func()
	OnTestSyncConnection     func()
	OnTriggerSyncNow         func()
	OnStartCloudOAuth        func(provider string)
	OnDisconnectCloudOAuth   func(provider string)
	OnClearOriginalsCache    func()
	OnResolveSyncConflict    func(relPath, conflictPath, choice string)
	OnVaultBackupZip         func()
	OnVaultRestoreZip        func()
	OnSettingsChanged        func()
	OnUndo                   func()
	OnRedo                   func()
	OnMobileDocToolbarAction func(tab WorkspaceTab, action string)
	RenderTabContent         func(*ui.Context, *PaneNode, WorkspaceTab)
	RenderPantryContent      func(*ui.Context)
	RenderSecondaryContent   func(*ui.Context, WorkspaceTab)
	RenderOverlays           func(*ui.Context)
	ExternalModalOpen        bool
	IsExternalModalOpen      func() bool

	window    *sidebar.Shell
	mobileWin *mygo.Window
}

// AnyModalOpen reports whether any shell or host modal/dialog/popover currently covers the canvas,
// so underlying hover-tracking widgets (e.g. week-grid timeline) stay frozen behind overlays.
func (s *Shell) AnyModalOpen() bool {
	if s.ExternalModalOpen || (s.IsExternalModalOpen != nil && s.IsExternalModalOpen()) {
		return true
	}
	return s.VaultSettingsOpen || s.PaletteOpen || s.MobileMenuSheetOpen ||
		s.DayPopoverOpen || s.VaultLauncherOpen ||
		s.newFolderDialogOpen || s.FeedbackOpen || s.WelcomeOpen || s.GlobalSearchOpen
}

// NewWindow creates the AsterLab window with Ribbon + File Tree on the left
// and the slim companion drawer (collapsed by default) on the right.
// On native iOS / Android, it mounts a chromeless mobile window without desktop sidebar chrome.
func (s *Shell) NewWindow() *sidebar.Shell {
	s.EnsureTabs()
	if runtime.GOOS == "ios" || runtime.GOOS == "android" {
		s.window = nil
		s.mobileWin = mygo.NewWindow(mygo.WindowOptions{
			Title:   "AsterLab",
			Content: ui.View(s.mobileRootView),
		})
		return nil
	}
	s.window = sidebar.NewShell(sidebar.ShellOptions{
		Title:          "AsterLab",
		Width:          1380,
		Height:         880,
		MinWidth:       900,
		MinHeight:      600,
		StateKey:       "asterlab-desk",
		Theme:          theme.Window,
		LeftWidth:      284,
		LeftMinWidth:   220,
		LeftMaxWidth:   400,
		Left:           s.navigation,
		Content:        s.page,
		ContentTitle:   s.topChromeBar,
		LeftHeader:     s.navigationHeader,
		LeftToolbar:    s.navigationFooter,
		Right:          s.rightDrawer,
		RightHeader:    s.rightDrawerHeader,
		RightWidth:     380,
		RightMinWidth:  300,
		RightMaxWidth:  560,
		RightCollapsed: !s.RightOpen,
	})
	return s.window
}

func (s *Shell) mobileRootView() {
	c := ui.Current()
	c.SetTheme(theme.Window())
	s.page()
	components.Toasts(components.ToastOptions{})
}

func (s *Shell) Invalidate() {
	if s.window != nil {
		// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
		s.window.Window().Invalidate()
	} else if s.mobileWin != nil {
		s.mobileWin.Invalidate()
	}
}

// MyGoWindow returns the underlying native mygo.Window when mounted (nil in headless tests).
func (s *Shell) MyGoWindow() *mygo.Window {
	if s.window != nil {
		return s.window.Window()
	}
	return s.mobileWin
}

// LeftExpanded reports whether the left navigation sidebar is currently visible.
func (s *Shell) LeftExpanded() bool {
	if s.window == nil {
		return true
	}
	return s.window.LeftExpanded()
}

// topChromeBar draws the clean Obsidian window chrome bar:
// Back/Forward arrows + Search (Ctrl+K/O) + Companion Drawer toggle.
// Each peer split pane draws its own interactive tab bar cleanly right above its surface.
func (s *Shell) topChromeBar() {
	c := ui.Current()
	s.EnsureTabs()
	s.syncTourRightDrawer()
	tok := theme.GetTokens(c.Theme())
	if s.leafCount() == 1 {
		if leaf := s.firstLeaf(s.RootPane); leaf != nil {
			s.renderPaneTabBar(tok, leaf)
			return
		}
	}
	if s.window != nil {
		s.RightOpen = s.window.RightExpanded()
	}

	// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
		backBtn := components.IconButton(lucide.ArrowLeft(), "后退 (Alt+←)", components.IconButtonPlain)
		backBtn.Disabled(!s.CanBack())
		if backBtn.Clicked() {
			s.GoBack()
		}
		fwdBtn := components.IconButton(lucide.ArrowRight(), "前进 (Alt+→)", components.IconButtonPlain)
		fwdBtn.Disabled(!s.CanForward())
		if fwdBtn.Clicked() {
			s.GoForward()
		}

		ui.Spacer()

		if s.Loading {
			components.Text("加载中…").TextColor(tok.TextMuted).FontSize(float32(tok.TextMeta)).Shrink(0)
		}
		if s.Error != "" {
			components.Text(s.Error).TextColor(tok.Danger).FontSize(float32(tok.TextMeta)).
				SingleLine().Ellipsis("…").MaxWidth(float32(tok.Spacing48) * 5)
		}

		cmdBtn := components.IconButton(lucide.Search(), "快速打开 (Ctrl+O)", components.IconButtonPlain)
		components.Tooltip(cmdBtn, "快速打开 (Ctrl+O)")
		if cmdBtn.Clicked() {
			s.PaletteOpen = true
			s.PaletteCursor = 0
		}
		if s.window == nil {
			rdBtn := components.IconButton(lucide.PanelRight(), "大纲与速算抽屉", components.IconButtonPlain)
			if s.RightOpen {
				rdBtn.Background(tok.AccentSoftBg)
			}
			if rdBtn.Clicked() {
				s.ToggleRightDrawer()
			}
		}
	})
}

func (s *Shell) navigationHeader() {
	ui.Spacer()
}

func (s *Shell) navigationFooter() {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	label := fmt.Sprintf("AsterLab · %d 份实验", len(s.VaultFiles))
	if len(s.VaultFiles) == 0 && len(s.Experiments) > 0 {
		label = fmt.Sprintf("AsterLab · %d 份实验", len(s.Experiments))
	}
	components.Text(label).TextColor(tok.TextMuted).FontSize(float32(tok.TextMeta)).
		SingleLine().Ellipsis("…")
}

func (s *Shell) handleGlobalShortcuts() {
	c := ui.Current()
	if s.matchHotkey("nav.left_sidebar", parsedHotkey{ui.Cmd, ui.KeyB}) && s.window != nil {
		s.window.SetLeftExpanded(!s.window.LeftExpanded())
	}
	// UI-14: Obsidian-style split shortcuts:
	// Ctrl+O -> Quick Switcher (files + pantry two-group lookup)
	// Ctrl+P / Ctrl+K -> Command Palette (workspace & tool actions)
	// TODO(mygo 1.0):  (left as it is: the if has an init, an else, or leaves the function)
	// TODO(mygo 1.0): c.Shortcut(mods, key) is gone: use ui.Shortcut(mods, key, func() { … })
	// TODO(mygo 1.0): c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })
	if c.Shortcut(ui.Cmd, ui.KeyO) {
		if s.PaletteOpen && s.PaletteMode == "files" {
			s.PaletteOpen = false
		} else {
			s.PaletteMode = "files"
			s.PaletteOpen = true
			s.PaletteCursor = 0
		}
	} else if s.matchHotkey("cmd.palette", parsedHotkey{ui.Cmd, ui.KeyK}) || c.Shortcut(ui.Cmd, ui.KeyP) {
		if s.PaletteOpen && s.PaletteMode == "commands" {
			s.PaletteOpen = false
		} else {
			s.PaletteMode = "commands"
			s.PaletteOpen = true
			s.PaletteCursor = 0
		}
	}
	if s.matchHotkey("nav.global_search", parsedHotkey{ui.Cmd | ui.Shift, ui.KeyF}) {
		s.GlobalSearchOpen = !s.GlobalSearchOpen
		if s.GlobalSearchOpen {
			s.refreshGlobalSearch()
		}
	}
	if s.matchHotkey("vault.new_exp", parsedHotkey{ui.Cmd, ui.KeyN}) {
		s.triggerCreateBlankExperiment()
	}
	if s.matchHotkey("nav.right_drawer", parsedHotkey{ui.Cmd | ui.Shift, ui.KeyR}) {
		s.ToggleRightDrawer()
	}
	if s.matchHotkey("nav.back", parsedHotkey{ui.Alt, ui.KeyLeft}) || c.Shortcut(0, ui.KeyBack) {
		s.GoBack()
	}
	if s.matchHotkey("nav.forward", parsedHotkey{ui.Alt, ui.KeyRight}) || c.Shortcut(0, ui.KeyForward) {
		s.GoForward()
	}
	if s.matchHotkey("tab.close", parsedHotkey{ui.Cmd, ui.KeyW}) {
		if t := s.ActiveTab(); t != nil && !t.Pinned {
			s.CloseTabInPane(s.ActivePaneID, t.ID)
		}
	}
	if s.matchHotkey("pane.split_right", parsedHotkey{ui.Cmd, ui.KeyBackslash}) {
		if t := s.ActiveTab(); t != nil {
			cp := *t
			cp.ID = ""
			s.SplitPaneWithTab(s.ActivePaneID, cp, "right")
		}
	}
	if s.matchHotkey("doc.toggle_mode", parsedHotkey{ui.Cmd, ui.KeyE}) {
		if t := s.ActiveTab(); t != nil && t.Kind == TabFile {
			if t.Mode == ModeEdit {
				s.SetActiveTabMode(ModeLab)
			} else {
				s.SetActiveTabMode(ModeEdit)
			}
		}
	}
	// Let native text editors (Source mode & focused text inputs) handle their own Cmd+Z / Cmd+Y
	// instead of hijacking and resetting the cursor position.
	activeIsSource := false
	if t := s.ActiveTab(); t != nil && t.Kind == TabFile && t.Mode == ModeSource {
		activeIsSource = true
	}
	if !activeIsSource && !c.FocusTakesText() {
		if s.matchHotkey("doc.undo", parsedHotkey{ui.Cmd, ui.KeyZ}) && s.OnUndo != nil {
			s.OnUndo()
		}
		if (s.matchHotkey("doc.redo", parsedHotkey{ui.Cmd, ui.KeyY}) || c.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ)) && s.OnRedo != nil {
			s.OnRedo()
		}
	}
	if s.matchHotkey("nav.calendar", parsedHotkey{ui.Cmd, ui.Key1}) {
		s.OpenCalendarTab()
	}
	if s.matchHotkey("app.settings", parsedHotkey{ui.Cmd, ui.KeyComma}) {
		s.VaultSettingsOpen = !s.VaultSettingsOpen
	}
	if c.Shortcut(ui.Cmd, ui.KeyEqual) || c.Shortcut(ui.Cmd|ui.Shift, ui.KeyEqual) {
		s.StepUIScale(0.10)
	}
	ui.Shortcut(ui.Cmd, ui.KeyMinus, func() {
		s.StepUIScale(-0.10)
	})
	// TODO(mygo 1.0): this handler changes s.TextScale, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	ui.Shortcut(ui.Cmd, ui.Key0, func() {
		s.TextScale = 0
		s.SyncThemeLook()
		s.notifySettingsChanged()
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
	})
}

// StepUIScale adjusts the unified font+icon UI zoom by delta (clamped to [0.85, 1.50])
// and persists the choice into Vault settings (standard Ctrl+= / Ctrl+- desktop zoom).
func (s *Shell) StepUIScale(delta float32) {
	c := ui.Current()
	base := s.TextScale
	if base <= 0 {
		base = theme.EffectiveScale()
	}
	next := float32(int((base+delta)*100+0.5)) / 100.0
	if next < 0.85 {
		next = 0.85
	}
	if next > 1.50 {
		next = 1.50
	}
	s.TextScale = next
	s.SyncThemeLook()
	s.notifySettingsChanged()
	if c != nil {
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
	}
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

// SyncThemeLook ensures Shell's ThemePreset ("paper" | "zinc" | "warm"),
// LiquidGlass, TextScale, and ReduceMotion are synced to package theme and installed on c.
func (s *Shell) SyncThemeLook() theme.Tokens {
	c := ui.Current()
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
	theme.SetActiveLook(s.ThemePreset, s.LiquidGlass)
	theme.SetActiveDensity(s.Density)
	theme.SetAccessibilityPrefs(s.TextScale, s.ReduceMotion)
	if c != nil {
		c.SetTheme(theme.Window())
		tok := theme.GetTokens(c.Theme())
		// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		c.Root().Style(style.Background(tok.Canvas))
		return tok
	}
	return theme.LightTokens()
}

func (s *Shell) page() {
	c := ui.Current()
	s.EnsureTabs()
	tok := s.SyncThemeLook()
	s.ensureCommandRegistry()
	s.registerShellOverlays()
	if !s.Layers.HandleEscape() {
		s.handleGlobalShortcuts()
	}

	t := c.Theme()
	if s.IsMobileLayout() {
		s.renderMobileWorkbench(tok)
		return
	}
	var inset float32
	if s.window != nil {
		inset = sidebar.HeaderHeight()
	}

	// TODO(mygo 1.0): .Padding(inset) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	rootCol := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(inset, 0, 0, 0))
	// TODO(mygo 1.0): c.Vibrancy() returns a ui.Reader[bool] in 1.0: read it with Get in a binding to follow it
	if !c.Vibrancy() {
		theme.PaintCanvasBackground(rootCol, tok)
	}
	rootCol.Children(func() {
		s.renderCrashOrWatchdogBanner(tok)
		s.timerStrip()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if s.Error != "" {
			// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(1), t.Space(2)), style.Gap(t.Space(.5)), style.Background(style.Palette.
				Surface)).Children(func() {
				components.Text("未保存 · " + s.Error).FontSize(float32(tok.TextData)).TextColor(style.Palette.Danger)
				components.Text("检查目标目录权限后，返回当前操作并重试保存。").
					TextColor(style.Palette.TextMuted).FontSize(float32(tok.TextMeta))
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
	s.renderFeedbackDialog()
	s.renderWelcomeDialog()
	if !s.inSplitViewRoot {
		s.renderSpotlightTour(tok)
	}
	if s.RenderOverlays != nil {
		s.RenderOverlays()
	}
	if s.Toasts != nil {
		s.Toasts.Render(tok)
	}
}

func (s *Shell) renderDesktopStatusBar(tok theme.Tokens) {
	tab := s.ActiveTab()
	isFileTab := tab != nil && tab.Kind == TabFile
	saveLbl := "实时已保存"
	warnLbl := ""
	metaLbl := ""
	if isFileTab {
		saveLbl = firstNonEmptyStr(s.StatusSaveLabel, "实时已保存")
		warnLbl = s.StatusWarnLabel
		metaLbl = s.StatusMetaLabel
	}
	modeLbl := ""
	if tab != nil {
		switch tab.Kind {
		case TabHome:
			modeLbl = "主页"
		case TabCalendar:
			modeLbl = "实验日程"
		case TabPantry:
			modeLbl = "储藏室货架"
		case TabWorkbench:
			modeLbl = firstNonEmptyStr(tab.Title, "工作台")
		default:
			switch tab.Mode {
			case ModeLab:
				modeLbl = "实验模式（防误触）"
			case ModeSource:
				modeLbl = "源码模式"
			default:
				modeLbl = "编辑模式"
			}
		}
	}
	// TODO(mygo 1.0): .Background(tok.Border.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border.Alpha(0.55)))
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.SidebarBackground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("desktop-status-bar").Style(style.Width(style.Fill), style.Height(28), style.Padding(0, float32(tok.Spacing12)), style.Background(tok.SidebarBackground), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
			dotCol := tok.Success
			if warnLbl != "" {
				dotCol = tok.Warning
			}
			// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(dotCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Size(6, 6).Style(style.Radius(float32(tok.PillRadius)), style.Background(dotCol))
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(saveLbl).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
		})
		if warnLbl != "" {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("· "+warnLbl).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Warning), style.SingleLine(true))
		}
		if metaLbl != "" {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(metaLbl).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if isFileTab && s.CurrentDocRelPath != "" {
			blockingCnt, warnCnt := 0, 0
			for _, d := range s.CurrentDiagnostics {
				if d.Severity == "blocking" {
					blockingCnt++
				} else if d.Severity == "needs_confirmation" {
					warnCnt++
				}
			}
			alertCnt := blockingCnt + warnCnt
			sugCnt := len(s.CurrentDocSuggestions)
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			pill := ui.ButtonBase().Key("status-steward-pill").
				Style(style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius))).
				Label("方案体检与关联建议")
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if pill.Hovered() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				pill.Background(tok.Text.Alpha(0.05))
			}
			pill.Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					switch {
					case alertCnt > 0:
						dotCol := tok.Warning
						if blockingCnt > 0 {
							dotCol = tok.Danger
						}
						// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(dotCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Size(6, 6).Style(style.Radius(float32(tok.PillRadius)), style.Background(dotCol))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(dotCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Textf("%d 项提醒", alertCnt).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(dotCol), style.FontFeatures("tnum"), style.SingleLine(true))
					case sugCnt > 0:
						// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(lucide.Sparkles()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(tok.Accent))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Textf("%d 处可结构化", sugCnt).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true))
					default:
						// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.Success) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Size(6, 6).Style(style.Radius(float32(tok.PillRadius)), style.Background(tok.Success))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("方案就绪").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
					}
				})
			})
			components.Tooltip(pill, "查看方案体检、关联试剂与可结构化步骤")
			pill.OnClick(func() {
				s.SetRightDrawer(true, 2)
			})
		}
		ui.Spacer()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if s.UpdateStatus == "available" && s.UpdateLatestVersion != "" {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			updBtn := ui.ButtonBase().Style(style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius))).Label("发现新版本")
			updBtn.Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(lucide.CircleArrowUp()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(tok.Accent))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("新版本 "+s.UpdateLatestVersion).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent), style.SingleLine(true))
				})
			})
			// TODO(mygo 1.0): this handler changes s.SettingsView.Category, s.VaultSettingsOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			updBtn.OnClick(func() {
				s.SettingsView.Category = "about"
				s.VaultSettingsOpen = true
			})
		}
		timerTotal := len(s.ActiveTimers) + len(s.VaultTimers)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if timerTotal > 0 {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			btn := ui.ButtonBase().Style(style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius))).Label("查看计时器")
			btn.Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(lucide.Timer()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(tok.Accent))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("%d 个计时中", timerTotal).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true))
				})
			})
			btn.OnClick(func() {
				s.SetRightDrawer(true, 1)
			})
		}
		if modeLbl != "" {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(modeLbl).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
		}
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		guideBtn := ui.ButtonBase().Key("status-guide-btn").Style(style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius))).Label("新手指南与界面导览")
		guideBtn.Children(func() {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(lucide.BookOpen()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(tok.TextMuted))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("指南").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
			})
		})
		s.shellMenuButton(guideBtn, func(m *shellMenu) {
			if m.Item("1 分钟界面区域导览").Chosen() {
				s.StartTour()
			}
			if s.OnOpenUserGuide != nil && m.Item("打开「新手入门指南」互动文档").Chosen() {
				s.OnOpenUserGuide()
			}
		})
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		fbBtn := ui.ButtonBase().Style(style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius))).Label("反馈与诊断")
		fbBtn.Children(func() {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(lucide.LifeBuoy()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(tok.TextMuted))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("反馈").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
			})
		})
		// TODO(mygo 1.0): this handler changes s.FeedbackOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		fbBtn.OnClick(func() {
			s.FeedbackOpen = true
		})
		// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(s.HotkeyDisplay("cmd.palette")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
	})
}

func (s *Shell) renderPaneNode(tok theme.Tokens, node *PaneNode) {
	c := ui.Current()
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
	orient := components.Horizontal
	if node.Vertical {
		orient = components.Vertical
	}
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	components.SplitPercent(c.Key("split-"+node.ID), &node.Ratio,
		func() { s.renderPaneNode(tok, node.First) },
		func() { s.renderPaneNode(tok, node.Second) },
		components.SplitOptions{
			Orientation: orient,
			FirstMin:    float32(tok.Spacing48) * 4.5,
			SecondMin:   float32(tok.Spacing48) * 4.5,
			Default:     50,
		},
	).Label("工作区分屏分隔线").Fill()
}

func (s *Shell) renderLeafPane(tok theme.Tokens, pane *PaneNode) {
	if pane == nil {
		return
	}
	isFocusedPane := pane.ID == s.ActivePaneID

	container := ui.Column().Key("leaf-"+pane.ID).Style(style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0), style.MinHeight(0), style.Overflow(style.Clip))
	theme.PaintCanvasBackground(container, tok)
	container.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if isFocusedPane && s.leafCount() > 1 {
			// TODO(mygo 1.0): .Background(tok.Accent.Alpha(.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(2), style.Background(tok.Accent.Alpha(.75)))
		}
		// 1. Per-Pane Obsidian Tab Bar (skipped when hosted inside native window ContentTitle in single-pane mode)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !(s.window != nil && s.leafCount() == 1) {
			s.renderPaneTabBar(tok, pane)
			// TODO(mygo 1.0): .Background(tok.Border.Alpha(.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border.Alpha(.55)))
		}

		// 2. Active Tab Content Surface + Edge Drag-to-Split Drop Zones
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

		bodyBox := ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))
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
				default:
					if s.RenderTabContent != nil {
						s.RenderTabContent(pane, *activeTab)
					} else if s.Content != nil {
						s.Content()
					}
				}
			}
			// Render split drop-zone preview highlight when hovering drag
			if zone := s.detectPaneDropZone(bodyBox, pane.ID); zone != "" {
				s.renderDropZoneOverlay(tok, pane.ID, zone)
			}
		})
		// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if dragged, dropped := ui.Drop[tabDragPayload](bodyBox); dropped {
			zone := detectDropZone(bodyBox)
			s.MoveOrSplitTab(dragged.PaneID, dragged.TabID, pane.ID, zone)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if dragged, dropped := ui.Drop[fileDragPayload](bodyBox); dropped && !dragged.IsDir && dragged.RelPath != "" {
			zone := detectDropZone(bodyBox)
			if zone == "" || zone == "center" {
				s.OpenFileInPane(pane.ID, dragged.RelPath, dragged.Title, s.DefaultFileOpenMode(), false)
			} else {
				s.SplitPaneWithTab(pane.ID, WorkspaceTab{
					Kind: TabFile, Title: dragged.Title, FilePath: dragged.RelPath, Mode: s.DefaultFileOpenMode(),
				}, zone)
			}
		}
	})
	// Clicking or interacting inside an unfocused split pane activates it so shortcuts,
	// file-tree clicks, and the companion outline drawer target the pane the user focused.
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if !isFocusedPane && (container.Pressed() || container.Clicked()) {
		s.ActivePaneID = pane.ID
		s.syncLegacyMirror()
		// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
		s.Invalidate()
	}
}

func (s *Shell) renderPaneTabBar(tok theme.Tokens, pane *PaneNode) {
	c := ui.Current()
	if s.middleHeld == nil {
		s.middleHeld = map[string]bool{}
	}
	if s.window != nil {
		s.RightOpen = s.window.RightExpanded()
	}
	isFirstPane := s.firstLeaf(s.RootPane) == pane
	isLastPane := s.lastLeaf(s.RootPane) == pane
	isFocusedPane := pane.ID == s.ActivePaneID
	multiPane := s.leafCount() > 1

	wrapCol := ui.Column().Style(style.Width(style.Fill))
	wrapCol.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if multiPane {
			accentBarCol := tok.BorderSubtle
			if isFocusedPane {
				accentBarCol = tok.Accent
			}
			// TODO(mygo 1.0): .Background(wrapCol.AnimateColor("pane-ind", accentBarCol, theme.MotionInstant)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
			ui.Box().Style(style.Width(style.Fill), style.Height(2), style.Background(wrapCol.AnimateColor("pane-ind", accentBarCol, theme.MotionInstant)))
		}

		// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		bar := ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Align(style.Center), style.Gap(float32(tok.Spacing4)))
		// Avoid double-glass vertical clip seams when hosted inside sidebar.Shell's native ContentTitle chrome
		if !(s.window != nil && s.leafCount() == 1) {
			if multiPane && !isFocusedPane {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				bar.Background(tok.Canvas)
			} else {
				theme.ApplyChromeGlass(bar, tok, false)
			}
		}
		bar.Children(func() {
			// Unified Obsidian Top Bar: compact Back/Forward history controls inline on the left of the tab strip
			if isFirstPane {
				backBtn := components.IconButton(lucide.ArrowLeft(), "后退 (Alt+←)", components.IconButtonPlain)
				backBtn.Disabled(!s.CanBack())
				if backBtn.Clicked() {
					s.GoBack()
				}
				fwdBtn := components.IconButton(lucide.ArrowRight(), "前进 (Alt+→)", components.IconButtonPlain)
				fwdBtn.Disabled(!s.CanForward())
				if fwdBtn.Clicked() {
					s.GoForward()
				}
			}

			tabScroll := ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Shrink(1), style.MinWidth(0)).Key("tab-scroll-" + pane.ID).ScrollSnap(style.SnapProximity)
			// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
			// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
			tabScrollSt := ui.Local(tabScroll, "tab-scroll-st", func() ui.ScrollState { return ui.ScrollState{} })
			tabScroll.TrackScroll(tabScrollSt)
			theme.ApplyEdgeFadeX(tabScroll, tok, tabScrollSt.X > 2, tabScrollSt.MaxX == 0 || tabScrollSt.X < tabScrollSt.MaxX-2)
			tabScroll.Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					for idx, tab := range pane.Tabs {
						idx, tab := idx, tab
						active := tab.ID == pane.ActiveTabID
						targetBg := style.Transparent
						targetFg := tok.TextMuted
						if active {
							if tok.LiquidGlass {
								targetBg = tok.Surface.Alpha(0.72)
							} else {
								targetBg = tok.Canvas
							}
							targetFg = tok.Text
						}
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.75) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						pill := ui.Row().Key("ptab-"+pane.ID+"-"+tab.ID).Style(style.Align(style.Center), style.Padding(float32(tok.Spacing4)*0.75, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Gap(float32(tok.Spacing4)), style.NoShrink(true), style.SnapAlign(style.Start))
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						if active && tok.LiquidGlass {
							// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
							pill.Border(1, tok.Border.Alpha(0.65)).Shadow(0, 1, 6, 0, tok.Text.Alpha(0.06))
						} else if !active && pill.Hovered() {
							targetBg = tok.Text.Alpha(0.05)
						}
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						pill.Background(pill.AnimateColor("ptab-bg", targetBg, theme.MotionInstant))
						fg := pill.AnimateColor("ptab-fg", targetFg, theme.MotionInstant)
						pill.Children(func() {
							selBtn := ui.ButtonBase().Style(style.Justify(style.Start), style.Align(style.Center)).Label("标签:" + tab.Title)
							theme.ApplyTactilePress(selBtn)
							components.Tooltip(selBtn, fmtTabTooltip(tab))
							selBtn.Children(func() {
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
									default:
										icon = lucide.FlaskConical()
									}
									icoCol := tok.TextMuted
									if active {
										icoCol = tok.Accent
									}
									// TODO(mygo 1.0): .TextColor(icoCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Icon(icon).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(icoCol))
									// Pinned calendar tab renders compactly when space is tight
									if !(tab.Pinned && tab.Kind == TabCalendar && len(pane.Tabs) > 3) {
										tabMaxW := float32(tok.Spacing48) * 3.6
										if len(pane.Tabs) >= 4 {
											tabMaxW = float32(tok.Spacing48) * 2.8
										}
										dispTitle := kit.MiddleTruncate(tab.Title, 24)
										components.Text(dispTitle).FontSize(float32(tok.TextData)).Bold().
											TextColor(fg).SingleLine().Ellipsis("…").MaxWidth(tabMaxW)
									}
									if tab.Pinned {
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Icon(lucide.Pin()).Size(float32(tok.IconSm)*0.85, float32(tok.IconSm)*0.85).Style(style.TextColor(tok.TextMuted))
									}
								})
							})
							selBtn.OnClick(func() {
								s.SwitchTabInPane(pane.ID, tab.ID, true)
							})
							// Middle-mouse click closes non-pinned tab cleanly
							if !tab.Pinned {
								// TODO(mygo 1.0): PressedButton is gone: read Button of .OnPointer's ui.PointerEvent
								if btn, pressed := selBtn.PressedButton(); pressed && btn == 2 {
									s.middleHeld[tab.ID] = true
								} else if s.middleHeld[tab.ID] {
									s.middleHeld[tab.ID] = false
									s.CloseTabInPane(pane.ID, tab.ID)
								}
								clsBtn := components.IconButton(lucide.X(), "关闭 "+tab.Title, components.IconButtonCompact)
								if clsBtn.Clicked() {
									s.CloseTabInPane(pane.ID, tab.ID)
								}
							}
						})

						// Drag tab to reorder or drop onto split edge
						pill.Drag(tabDragPayload{PaneID: pane.ID, TabID: tab.ID, Tab: tab})
						// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
						if dragged, dropped := ui.Drop[tabDragPayload](pill); dropped && dragged.PaneID == pane.ID && dragged.TabID != tab.ID {
							s.ReorderTabInPane(pane.ID, dragged.TabID, idx)
						}

						// Right-click tab context menu
						kit.ContextMenu(pill, func(m *kit.Menu) {
							if m.Item("关闭").Shortcut("Ctrl+W").Disabled(tab.Pinned || tab.Kind == TabHome).Chosen() {
								s.CloseTabInPane(pane.ID, tab.ID)
							}
							if m.Item("关闭其他标签页").Chosen() {
								s.CloseOtherTabs(pane.ID, tab.ID)
							}
							if m.Item("关闭右侧标签页").Chosen() {
								s.CloseTabsToRight(pane.ID, tab.ID)
							}
							m.Separator()
							if m.Item("向右分屏").Shortcut("Ctrl+\\").Chosen() {
								cp := tab
								cp.ID = ""
								s.SplitPaneWithTab(pane.ID, cp, "right")
							}
							if m.Item("向下分屏").Chosen() {
								cp := tab
								cp.ID = ""
								s.SplitPaneWithTab(pane.ID, cp, "down")
							}
							if tab.Kind != TabHome {
								pinLbl := "固定标签页"
								if tab.Pinned {
									pinLbl = "取消固定"
								}
								if m.Item(pinLbl).Chosen() {
									s.TogglePinTab(pane.ID, tab.ID)
								}
							}
							if tab.Kind == TabFile && tab.FilePath != "" {
								m.Separator()
								if m.Item("在文件树中定位").Chosen() {
									s.SelectedTreePath = tab.FilePath
									if s.window != nil && !s.window.LeftExpanded() {
										s.window.SetLeftExpanded(true)
									}
								}
								if m.Item("复制相对路径").Chosen() {
									c.WriteClipboard(tab.FilePath)
								}
								if s.OnRevealInExplorer != nil && m.Item("在资源管理器中显示").Chosen() {
									s.OnRevealInExplorer(tab.FilePath)
								}
							}
						})
					}
				})
			})
			// Keep trailing '+' button pinned immediately after the horizontal tab scroll
			// and focus global TabHome on click or blank tab-bar double-click.
			addBtn := components.IconButton(lucide.Plus(), "回到主页", components.IconButtonPlain)
			if addBtn.Clicked() {
				s.ActivePaneID = pane.ID
				s.OpenHomeTab()
			}
			// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Height(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			spacerArea := ui.Box().Key("tab-bar-blank-"+pane.ID).Style(style.Grow(1), style.MinWidth(float32(tok.Spacing16)), style.Height(float32(tok.Spacing24)))
			// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
			if spacerArea.DoubleClicked() {
				s.ActivePaneID = pane.ID
				s.OpenHomeTab()
			}

			// Unified Obsidian Top Bar: right-side compact Quick Open & Right Drawer toggle
			if isLastPane {
				if s.Loading {
					components.Text("加载中…").TextColor(tok.TextMuted).FontSize(float32(tok.TextMeta)).Shrink(0)
				}
				if s.Error != "" {
					components.Text(s.Error).TextColor(tok.Danger).FontSize(float32(tok.TextMeta)).
						SingleLine().Ellipsis("…").MaxWidth(float32(tok.Spacing48) * 4)
				}
				cmdBtn := components.IconButton(lucide.Search(), "快速打开 (Ctrl+O)", components.IconButtonPlain)
				components.Tooltip(cmdBtn, "快速打开 (Ctrl+O)")
				if cmdBtn.Clicked() {
					s.PaletteOpen = true
					s.PaletteCursor = 0
				}
				if s.window == nil {
					rdBtn := components.IconButton(lucide.PanelRight(), "大纲与速算抽屉", components.IconButtonPlain)
					components.Tooltip(rdBtn, "大纲与速算抽屉")
					if s.RightOpen {
						rdBtn.Background(tok.AccentSoftBg)
					}
					if rdBtn.Clicked() {
						s.ToggleRightDrawer()
					}
				}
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

func detectDropZone(box ui.Element) string {
	x, y, over := box.PointerPosition()
	if !over {
		return ""
	}
	r := box.Bounds()
	w, h := r.W, r.H
	if w <= 0 || h <= 0 {
		return "center"
	}
	rx, ry := x/w, y/h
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

func (s *Shell) detectPaneDropZone(box ui.Element, _ string) string {
	// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
	if _, over := ui.DragOver[tabDragPayload](box); over {
		return detectDropZone(box)
	}
	if dragged, over := ui.DragOver[fileDragPayload](box); over && !dragged.IsDir {
		return detectDropZone(box)
	}
	return ""
}

type splitPreviewMatch struct{ PaneID string }

func (s *Shell) renderDropZoneOverlay(tok theme.Tokens, paneID, zone string) {
	pad := float32(tok.Spacing8)
	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
	ov := ui.Box().Key("split-ov-"+paneID+"-"+zone).Style(style.Position(style.Absolute), style.Radius(float32(tok.PanelRadius)), style.Background(tok.AccentSoftBg), style.BorderWidth(2), style.BorderColor(tok.Accent)).
		Transition(theme.LiquidSplitTransition(splitPreviewMatch{PaneID: paneID}))
	switch zone {
	case "left":
		// TODO(mygo 1.0): .WidthPercent is an attribute now: put s.WidthPercent(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Bottom is an attribute now: put s.Bottom(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
		ov.Left(pad).Top(pad).Bottom(pad).WidthPercent(48)
	case "right":
		// TODO(mygo 1.0): .WidthPercent is an attribute now: put s.WidthPercent(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Bottom is an attribute now: put s.Bottom(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Right is an attribute now: put s.Right(…) in the element's Style, given a signal or a function of the state
		ov.Right(pad).Top(pad).Bottom(pad).WidthPercent(48)
	case "up":
		// TODO(mygo 1.0): .HeightPercent is an attribute now: put s.HeightPercent(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Right is an attribute now: put s.Right(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
		ov.Left(pad).Right(pad).Top(pad).HeightPercent(48)
	case "down":
		// TODO(mygo 1.0): .HeightPercent is an attribute now: put s.HeightPercent(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Bottom is an attribute now: put s.Bottom(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Right is an attribute now: put s.Right(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
		ov.Left(pad).Right(pad).Bottom(pad).HeightPercent(48)
	default:
		// TODO(mygo 1.0): .Bottom is an attribute now: put s.Bottom(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Right is an attribute now: put s.Right(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
		ov.Left(pad).Right(pad).Top(pad).Bottom(pad)
	}
}

// RenderSplitView renders the complete headless Obsidian frame (auto-switching to
// the responsive mobile shell when viewport < 680dp or ForceMobilePreview is set).
func (s *Shell) RenderSplitView() {
	c := ui.Current()
	s.EnsureTabs()
	tok := s.SyncThemeLook()
	if s.IsMobileLayout() {
		s.renderMobileWorkbench(tok)
		return
	}
	s.inSplitViewRoot = true
	defer func() { s.inSplitViewRoot = false }()
	s.syncTourRightDrawer()
	root := ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill))
	theme.PaintCanvasBackground(root, tok)
	root.Children(func() {
		// Responsive sidebar clamping on narrow viewports (< 1100 DIP) so the center
		// document editor always retains >= 460 DIP instead of clipping title/tables.
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		winW, _ := c.Size()
		leftW := float32(284)
		rightW := float32(tok.Spacing48) * 6.2
		if winW > 0 && winW < 1100 {
			leftW = 220
			if s.RightOpen {
				rightW = 220
			}
		}
		// Content/Sidebar panels stay crisp solid structural surfaces (no stacked glass-on-glass washout)
		// TODO(mygo 1.0): .Background(tok.RailBackground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.Border.Alpha(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		leftCol := ui.Column().Style(style.Width(leftW), style.Height(style.Fill), style.Background(tok.RailBackground), style.BorderWidth(1), style.BorderColor(tok.Border.Alpha(0.75)))
		leftCol.Children(func() {
			ui.Box().Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
				s.navigation()
			})
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Padding(float32(tok.Spacing8))).Children(func() {
				s.navigationFooter()
			})
		})
		ui.Column().Style(style.Grow(1), style.Height(style.Fill), style.MinWidth(0)).Children(func() {
			// Unified Obsidian-style 2-bar header: tabs + back/forward + quick-open live in ONE top tab bar
			ui.Box().Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0)).Children(func() {
				s.page()
			})
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if s.RightOpen {
			// TODO(mygo 1.0): .Width(rightW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.SidebarBackground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.Border.Alpha(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			rightCol := ui.Column().Style(style.Width(rightW), style.Height(style.Fill), style.Background(tok.SidebarBackground), style.BorderWidth(1), style.BorderColor(tok.Border.Alpha(0.75)))
			rightCol.Children(func() {
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Border.Alpha(0.65)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				hdrRow := ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.BorderWidth(1), style.BorderColor(tok.Border.Alpha(0.65)), style.Align(style.Center))
				theme.ApplyChromeGlass(hdrRow, tok, false)
				hdrRow.Children(func() {
					s.rightDrawerHeader()
					ui.Spacer()
					if components.IconButton(lucide.X(), "收起抽屉", components.IconButtonCompact).Clicked() {
						s.ToggleRightDrawer()
					}
				})
				ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
					s.rightDrawer()
				})
			})
		}
		s.renderSpotlightTour(tok)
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
	t := c.Theme()
	tok := theme.GetTokens(t)
	// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Padding(t.Space(1), t.Space(2)), style.Gap(t.Space(2)), style.Background(style.Palette.
		Surface)).Children(func() {
		components.Text("计时中").TextColor(style.Palette.TextMuted).FontSize(float32(tok.TextMeta))
		for _, timer := range shown {
			timer := timer
			label := timer.RunTitle + " · " + formatTimerClock(timer)
			if components.Button(label, components.ButtonGhost).Clicked() && s.OnTimerSelect != nil {
				s.OnTimerSelect(timer.RunID)
			}
		}
		if hidden > 0 {
			if components.Button(fmt.Sprintf("＋%d 更多", hidden), components.ButtonGhost).Clicked() {
				s.TimersExpanded = true
			}
		}
		if s.TimersExpanded && len(timers) > timerStripCompactN {
			if components.Button("收起", components.ButtonGhost).Clicked() {
				s.TimersExpanded = false
			}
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
	open            bool
	asSheet         bool
	focus, keyboard bool
	pointer         [2]float32
	lastItems       int
}

type shellMenu struct {
	c       *ui.Context
	st      *shellMenuState
	tok     theme.Tokens
	moved   bool
	asSheet bool
	pending *shellMenuItem
	divide  bool
	shown   bool
	items   []shellMenuRow
}

type shellMenuRow struct {
	e       ui.Element
	enabled bool
}

type shellMenuItem struct {
	m             *shellMenu
	label         string
	disabled      bool
	built, chosen bool
}

func (m *shellMenu) Item(label string) *shellMenuItem {
	m.flush()
	it := &shellMenuItem{m: m, label: label}
	m.pending = it
	return it
}

func (m *shellMenu) Separator() {
	m.flush()
	m.divide = true
}

func (it *shellMenuItem) Chosen() bool {
	it.m.flush()
	return it.chosen
}

func (m *shellMenu) dividing() {
	if m.divide && m.shown {
		// TODO(mygo 1.0): .Margin(float32(m.tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Margin(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(m.tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box(m.c).Style(style.Width(style.Fill), style.Height(1), style.Margin(float32(m.tok.Spacing4), float32(m.tok.Spacing8), float32(m.tok.Spacing4), float32(m.tok.Spacing8)), style.Background(m.tok.HairlineDivider), style.NoShrink(true))
	}
	m.divide = false
}

func (m *shellMenu) flush() {
	it := m.pending
	if it == nil || it.built {
		return
	}
	m.pending, it.built = nil, true
	m.dividing()
	m.shown = true
	c, tok := m.c, m.tok
	if m.asSheet {
		if len(m.items) > 0 {
			// TODO(mygo 1.0): .Background(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box(c).Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider), style.NoShrink(true))
		}
		rowH := float32(tok.Spacing48)
		// TODO(mygo 1.0): .MinHeight(rowH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(tok.InnerPanelRadius(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		b := ui.ButtonBase(c).Key(len(m.items)).Label(it.label).Disabled(it.disabled).
			Style(style.Width(style.Fill), style.MinWidth(0), style.MinHeight(rowH), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Radius(tok.InnerPanelRadius(tok.Spacing4)), style.Justify(style.Start), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).
			Role(ui.RoleMenuItem)
		m.items = append(m.items, shellMenuRow{e: b, enabled: !it.disabled})
		bg := tok.Surface
		fg := tok.Text
		if strings.Contains(it.label, "删除") || strings.Contains(it.label, "移入回收站") {
			fg = tok.DangerText
		}
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		if b.Pressed() && !it.disabled {
			bg = tok.GhostActive
		}
		// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(bg).TextColor(fg)
		b.Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(c, it.label).Style(style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"), style.FontSize(float32(tok.TextBody)))
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if m.st.open && !it.disabled && b.Clicked() {
			mygo.Haptics.Selection()
			it.chosen, m.st.open = true, false
		}
		return
	}

	// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(tok.InnerPanelRadius(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase(c).Key(len(m.items)).Label(it.label).Disabled(it.disabled).Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(tok.InnerPanelRadius(tok.Spacing4)), style.Justify(style.Start), style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.TextColor(tok.Text)).Role(ui.RoleMenuItem)
	m.items = append(m.items, shellMenuRow{e: b, enabled: !it.disabled})

	hoverBg := style.Transparent
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := b.Hovered()
	switch {
	case hovered && m.moved && !b.Focused():
		// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
		b.Focus()
		fallthrough
	case hovered, b.Focused():
		hoverBg = tok.GhostHover
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	b.Background(b.AnimateColor("sh-menu-bg", hoverBg, theme.MotionInstant))
	theme.ApplyTactilePress(b)
	b.Children(func() {
		// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(c, it.label).Style(style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"), style.FontSize(float32(tok.TextData)))
	})
	// TODO(mygo 1.0): this handler changes it.chosen, m.st.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		it.chosen, m.st.open = true, false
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
	// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
	st := ui.Local(button, "shell-menu-btn", func() shellMenuState { return shellMenuState{} })
	if st == nil {
		return
	}
	isMobile := s.IsMobileLayout()
	if button.Clicked() {
		open := !st.open
		*st = shellMenuState{open: open, asSheet: isMobile, focus: open, keyboard: button.FocusVisible(), lastItems: st.lastItems}
		if open && isMobile {
			mygo.Haptics.Medium()
		}
	}
	button.Role(ui.RoleMenuButton)
	if button.IsDisabled() && st.open {
		st.open = false
	}

	tok := theme.GetTokens(c.Theme())
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if st.asSheet {
		rowH := float32(tok.Spacing48)
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		_, winH := c.Size()
		if winH <= 0 {
			winH = 800
		}
		estCount := st.lastItems
		if estCount <= 0 {
			estCount = 5
		}
		needH := float32(estCount)*rowH + rowH + float32(tok.Spacing32) + float32(tok.Spacing24)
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
		bg := tok.Surface
		mobile.Sheet(&st.open, mobile.SheetOptions{
			Detents:    detents,
			Background: &bg,
			Label:      "操作菜单",
		}, func() {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing16), float32(tok.Spacing12), float32(tok.Spacing16)), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
					m := &shellMenu{c: c, st: st, tok: tok, asSheet: true}
					// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Background(tok.Surface), style.Gap(float32(tok.Spacing4))).Children(func() {
						build(m)
						m.flush()
					})
					st.lastItems = len(m.items)
				})
				// TODO(mygo 1.0): .Background(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				// TODO(mygo 1.0): .MinHeight(rowH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(tok.InnerPanelRadius(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				cancelBtn := ui.ButtonBase().Key("sh-sheet-cancel").Style(style.Width(style.Fill), style.MinHeight(rowH), style.Radius(tok.InnerPanelRadius(tok.Spacing4)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.HairlineDivider), style.Align(style.Center), style.Justify(style.Center)).Label("取消")
				// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
				if cancelBtn.Pressed() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					cancelBtn.Background(tok.GhostActive)
				}
				cancelBtn.Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("取消").Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Accent))
				})
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if st.open && cancelBtn.Clicked() {
					mygo.Haptics.Selection()
					st.open = false
				}
			})
		})
		return
	}

	if !st.open {
		return
	}
	// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep st.open in a *ui.Signal and pass it
	ui.PopoverBase(button, &st.open, func(panel ui.Element) {
		panel.Column().
			Role(ui.RoleMenu).Focusable().
			MinWidth(180).MaxWidth(360).
			Padding(float32(tok.Spacing4)).Gap(1).
			Margin(float32(tok.Spacing4), 0, 0, 0).
			TextColor(tok.Text).
			Transition(theme.AnchoredPopoverTransition())
		kit.ApplyElevation(panel, tok, kit.ElevationFloating)

		x, y, _ := panel.PointerPosition()
		moved := [2]float32{x, y} != st.pointer
		st.pointer = [2]float32{x, y}
		m := &shellMenu{c: c, st: st, tok: tok, moved: moved}
		panel.Children(func() {
			build(m)
			m.flush()
		})
		st.lastItems = len(m.items)
		switch {
		case !st.open:
		case panel.Shortcut(0, ui.KeyDown):
			m.move(1)
		case panel.Shortcut(0, ui.KeyUp):
			m.move(-1)
		case panel.Shortcut(0, ui.KeyHome):
			m.focusAt(0, 1)
		case panel.Shortcut(0, ui.KeyEnd):
			m.focusAt(len(m.items)-1, -1)
		case st.focus && st.keyboard:
			m.focusAt(0, 1)
		case st.focus:
			panel.Focus()
		}
		st.focus = false
	})
}
