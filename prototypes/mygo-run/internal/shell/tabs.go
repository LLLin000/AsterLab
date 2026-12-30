package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/reagent"
	"asterlab-mygo-prototype/internal/vault"
)

// ViewMode distinguishes the 3 unified document modes inside a file tab.
type ViewMode uint8

const (
	ModeEdit ViewMode = iota
	ModeLab
	ModeSource
	ModeReview
	ModeManuscript
	// ModeRead is a compatibility alias for ModeLab (anti-accidental-edit lab execution mode).
	ModeRead = ModeLab
)

// TabKind distinguishes Obsidian workspace tab surfaces.
type TabKind uint8

const (
	TabCalendar TabKind = iota // 0 (preserved for workspace.json compatibility)
	TabFile                    // 1
	TabPantry                  // 2
	TabHome                    // 3 (global singleton, pinned, non-closable)
	TabWorkbench               // 4 (global singleton, compatible alias with TabPantry)
	TabGallery                 // 5 (global singleton, closable)
	TabChat                    // 6 (expanded AsterNous session tab, closable)
	TabExternalFile            // 7 (closable external absolute .md file, e.g. ~/.paperforge/notes/<citekey>.md)
	// Legacy aliases preserved for backward test/caller compatibility.
	TabExperiment = TabFile
	TabTools      = TabPantry
)

func isWorkbenchTabKind(k TabKind) bool {
	return k == TabPantry || k == TabWorkbench
}

// HomePinItem represents a pinned local shortcut entry rendered in Home's right column.
type HomePinItem struct {
	ID        string
	Kind      string // "file" | "folder" | "box" | "tool"
	Target    string
	SubTarget string
	Label     string
	Status    string // "" | "trashed" | "missing"
}

// WorkspaceTab represents one open workspace tab inside a PaneNode leaf.
type WorkspaceTab struct {
	ID        string          `json:"id"`
	Kind      TabKind         `json:"kind"`
	Title     string          `json:"title"`
	FilePath  string          `json:"filePath,omitempty"` // vault-relative `.md` path
	SessionID string          `json:"sessionId,omitempty"`
	DesignID  string          `json:"designId,omitempty"`
	RunID     string          `json:"runId,omitempty"`
	Mode      ViewMode        `json:"mode,omitempty"`
	Stage     Page            `json:"stage,omitempty"`
	StageLock ExperimentStage `json:"stageLock,omitempty"`
	Pinned    bool            `json:"pinned,omitempty"`
}

// PaneNode is a recursive peer split-tree node: either a SplitBranch (First/Second)
// or a leaf TabGroup (Tabs + ActiveTabID). Every leaf pane is completely equal.
type PaneNode struct {
	ID          string         `json:"id"`
	Vertical    bool           `json:"vertical,omitempty"` // false = left/right, true = top/bottom
	Ratio       float32        `json:"ratio,omitempty"`    // percent (10..90), default 50
	First       *PaneNode      `json:"first,omitempty"`
	Second      *PaneNode      `json:"second,omitempty"`
	Tabs        []WorkspaceTab `json:"tabs,omitempty"`
	ActiveTabID string         `json:"activeTabId,omitempty"`
}

func (n *PaneNode) isLeaf() bool {
	return n != nil && n.First == nil && n.Second == nil
}

// NavEntry records one navigation step in the Back/Forward history stack.
type NavEntry struct {
	PaneID   string
	TabID    string
	FilePath string
	Mode     ViewMode
}

// QuickPantryItem is a lightweight projection of a pantry reagent for Quick Switcher,
// Home Dashboard, Right Drawer, and Palette, carrying unified multi-dimensional flags.
type QuickPantryItem struct {
	ID            string
	Name          string
	Location      string
	Status        string // primary severity: exhausted | expired | near_expiry | low | in_stock | unopened | opened
	IsDepleted    bool
	IsExpired     bool
	IsNearExpiry  bool
	IsLowStock    bool
	DaysRemaining *int
	ExpiresOn     string
	LotNumber     string
	CatalogNumber string
}

// HealthFlags evaluates the single authoritative reagent.HealthFlags for this item,
// combining explicit multi-dimensional booleans with reagent.EvaluateHealth.
func (p QuickPantryItem) HealthFlags(now time.Time) reagent.HealthFlags {
	h := reagent.EvaluateHealth(reagent.LifecycleInput{
		ID:            p.ID,
		Name:          p.Name,
		Location:      p.Location,
		ExpiresOn:     p.ExpiresOn,
		Status:        p.Status,
		Exhausted:     p.IsDepleted,
		DaysRemaining: p.DaysRemaining,
	}, now)
	if p.IsDepleted || h.Depleted {
		h.Depleted = true
		h.Expired = false
		h.ExpiringSoon = false
		h.LowStock = false
		h.PrimaryStatus = "exhausted"
		return h
	}
	if p.IsExpired {
		h.Expired = true
		h.ExpiringSoon = false
	} else if p.IsNearExpiry && !h.Expired {
		h.ExpiringSoon = true
	}
	if p.IsLowStock {
		h.LowStock = true
	}
	switch {
	case h.Depleted:
		h.PrimaryStatus = "exhausted"
	case h.Expired:
		h.PrimaryStatus = "expired"
	case h.ExpiringSoon:
		h.PrimaryStatus = "near_expiry"
	case h.LowStock:
		h.PrimaryStatus = "low"
	default:
		h.PrimaryStatus = "in_stock"
	}
	return h
}

// OutlineItem represents one chapter heading or executable step inside the focused document.
type OutlineItem struct {
	ID        string
	Title     string
	IsStep    bool
	Number    string
	Depth     int
	StepDepth int
	Meta      string
	Active    bool
}

// DocSuggestionItem represents a quiet sentence-to-component structuring candidate inside the active doc.
type DocSuggestionItem struct {
	Line         int
	ByteOffset   int
	Kind         string
	KindLabel    string
	Summary      string
	OriginalLine string
	YAML         string
}

// RelatedDocItem represents a semantically related sibling experiment recalled from the local Vault.
type RelatedDocItem struct {
	RelPath string
	Title   string
	Date    string
	Folder  string
	Score   float32
	Reason  string
}

// MatchedReagentItem links a reagent name mentioned in the active document to live Pantry inventory status.
type MatchedReagentItem struct {
	ID        string
	Name      string
	Location  string
	Status    string // unopened|opened|near_expiry|expired|exhausted
	ExpiresOn string
}

// PaletteCommand represents a host-registered quick action inside Ctrl+P Command Palette.
type PaletteCommand struct {
	ID            string
	Title         string
	Subtitle      string
	Shortcut      string
	Group         string // "" | "export" | "import" (auto-grouped into sub-views)
	OnlyInFileTab bool   // true: only shown when the active tab is TabFile
	OnRun         func()
}

// RightCalcState stores live wet-lab quick calculator inputs inside the companion drawer.
// Dilution and Molar modes keep completely independent numeric & unit fields so fast
// switching between tabs never mutates or morphs values across modes (UI-03).
type RightCalcState struct {
	Initialized bool
	Mode        int // 0 = C1V1 稀释, 1 = 摩尔称量
	// Dilution mode inputs
	Stock      string
	StockUnit  string
	Target     string
	TargetUnit string
	FinalVol   string
	VolUnit    string
	// Molar weighing mode inputs (isolated from Dilution)
	MolarTarget     string
	MolarTargetUnit string
	MolarVol        string
	MolarVolUnit    string
	MolarMass       string // g/mol
}

// BenchTimerStep describes one segmented phase (hands_on vs incubation/wait) of a timer plan.
type BenchTimerStep struct {
	Title       string `json:"title"`
	DurationSec int    `json:"duration_sec"`
	Mode        string `json:"mode,omitempty"`
	Temp        string `json:"temp,omitempty"`
}

// BenchTimerState stores the companion drawer's lightweight standalone bench countdown timer.
type BenchTimerState struct {
	Initialized   bool
	ID            string
	Title         string
	PresetMin     int
	CustomMin     string
	TotalSec      int
	RemainingSec  int
	BaseRemSec    int
	Running       bool
	StartedAt     time.Time
	Steps         []BenchTimerStep
	ActiveStepIdx int
	tickQueued    bool
}

// WorkspacePersistState serializes the Obsidian pane tree and sidebar visibility into `.asterlab/workspace.json`.
type WorkspacePersistState struct {
	RootPane            *PaneNode `json:"rootPane,omitempty"`
	ActivePaneID        string    `json:"activePaneId,omitempty"`
	LeftCollapsed       bool      `json:"leftCollapsed,omitempty"`
	RightOpen           bool      `json:"rightOpen,omitempty"`
	RightTab            int       `json:"rightTab,omitempty"`
	ActiveRightPluginID string    `json:"activeRightPluginId,omitempty"`
	CalendarMode        int       `json:"calendarMode,omitempty"`
}

const (
	homeTabID      = "home"
	calendarTabID  = "calendar"
	pantryTabID    = "pantry"
	galleryTabID   = "gallery"
	workbenchTabID = pantryTabID
	defaultPaneID  = "pane-root"
)

func fileTabID(paneID, filePath string) string {
	return fmt.Sprintf("file:%s:%s", paneID, filePath)
}

func experimentTabID(exp ExperimentItem) string {
	if p := strings.TrimSpace(exp.FilePath); p != "" {
		return "file:" + p
	}
	if id := strings.TrimSpace(exp.DesignID); id != "" {
		return "exp:" + id
	}
	if id := strings.TrimSpace(exp.ActiveRunID); id != "" {
		return "exp-run:" + id
	}
	if id := strings.TrimSpace(exp.ID); id != "" {
		return "exp:" + id
	}
	return "exp:untitled"
}

func defaultStageForExperiment(exp ExperimentItem) Page {
	return Design
}

func normalizeExperimentStage(p Page) Page {
	return Design
}

// EnsureTabs guarantees RootPane exists with a global pinned non-closable Home tab
// and keeps flat mirror fields synced. New vaults default to TabHome.
func (s *Shell) EnsureTabs() {
	if s == nil {
		return
	}
	if s.SplitPct <= 0 {
		s.SplitPct = 50
	}
	if s.RootPane == nil {
		initialTabs := []WorkspaceTab{{
			ID:     homeTabID,
			Kind:   TabHome,
			Title:  "主页",
			Pinned: true,
		}}
		activeID := homeTabID
		if len(s.Tabs) > 0 {
			initialTabs = nil
			hasHome := false
			forceLab := s.shouldForceMobileLabMode()
			for _, t := range s.Tabs {
				if t.Kind == TabHome {
					t.ID = homeTabID
					t.Pinned = true
					if strings.TrimSpace(t.Title) == "" {
						t.Title = "主页"
					}
					hasHome = true
				} else if t.Kind == TabFile && forceLab && t.Mode == ModeEdit {
					t.Mode = ModeLab
				}
				initialTabs = append(initialTabs, t)
			}
			if !hasHome {
				initialTabs = append([]WorkspaceTab{{
					ID:     homeTabID,
					Kind:   TabHome,
					Title:  "主页",
					Pinned: true,
				}}, initialTabs...)
			}
			if s.ActiveTabID != "" {
				activeID = s.ActiveTabID
			}
		}
		s.RootPane = &PaneNode{
			ID:          defaultPaneID,
			Ratio:       50,
			Tabs:        initialTabs,
			ActiveTabID: activeID,
		}
		s.ActivePaneID = defaultPaneID
	}
	s.sanitizePaneTree()
	if s.findPane(s.ActivePaneID) == nil {
		if first := s.firstLeaf(s.RootPane); first != nil {
			s.ActivePaneID = first.ID
		}
	}
	// Guarantee global singleton pinned TabHome exists in the first leaf pane without stealing focus.
	if s.findTabInTree(homeTabID) == nil {
		if leaf := s.firstLeaf(s.RootPane); leaf != nil {
			home := WorkspaceTab{ID: homeTabID, Kind: TabHome, Title: "主页", Pinned: true}
			leaf.Tabs = append([]WorkspaceTab{home}, leaf.Tabs...)
			if leaf.ActiveTabID == "" {
				leaf.ActiveTabID = homeTabID
			}
		}
	}
	s.syncLegacyMirror()
	if len(s.History) == 0 {
		if t := s.ActiveTab(); t != nil {
			s.History = []NavEntry{{PaneID: s.ActivePaneID, TabID: t.ID, FilePath: t.FilePath, Mode: t.Mode}}
			s.HistoryIdx = 0
		}
	}
}

func (s *Shell) shouldForceMobileLabMode() bool {
	if s == nil || s.DefaultOpenMode == "edit" {
		return false
	}
	return s.PeekMobileLayout() || runtime.GOOS == "ios" || runtime.GOOS == "android"
}

// DefaultFileOpenMode returns the user's configured default mode for newly opened `.md` tabs.
// On mobile viewports/OSes without an explicit override, documents default to ModeLab
// (anti-accidental-touch browsing & execution mode).
func (s *Shell) DefaultFileOpenMode() ViewMode {
	if s != nil {
		switch s.DefaultOpenMode {
		case "read":
			return ModeRead
		case "edit":
			return ModeEdit
		}
		if s.shouldForceMobileLabMode() {
			return ModeLab
		}
	}
	return ModeEdit
}

func parseTrailingSeq(id string) uint64 {
	idx := strings.LastIndexByte(id, '-')
	if idx < 0 || idx+1 >= len(id) {
		return 0
	}
	n, err := strconv.ParseUint(id[idx+1:], 10, 64)
	if err != nil {
		return 0
	}
	return n
}

func findAnyPaneNodeRec(n *PaneNode, id string) *PaneNode {
	if n == nil {
		return nil
	}
	if n.ID == id {
		return n
	}
	if l := findAnyPaneNodeRec(n.First, id); l != nil {
		return l
	}
	return findAnyPaneNodeRec(n.Second, id)
}

func (s *Shell) nextPaneID() string {
	for {
		s.paneSeq++
		id := fmt.Sprintf("pane-%d", s.paneSeq)
		if findAnyPaneNodeRec(s.RootPane, id) == nil {
			return id
		}
	}
}

func (s *Shell) nextTabID(prefix string) string {
	if prefix == "" {
		prefix = "tab"
	}
	for {
		s.tabSeq++
		id := fmt.Sprintf("%s-%d", prefix, s.tabSeq)
		if s.findTabInTree(id) == nil {
			return id
		}
	}
}

// sanitizePaneTree enforces strict global uniqueness of all pane IDs and tab IDs across
// RootPane, advances paneSeq/tabSeq past any restored numeric suffixes, deduplicates
// singleton tabs (calendar/pantry), and repairs dangling ActiveTabID references.
// Returns true if any structural corruption or duplicate ID was repaired.
func (s *Shell) sanitizePaneTree() bool {
	if s == nil || s.RootPane == nil {
		return false
	}
	repaired := false

	// Pass 1: advance sequence counters past every existing numeric suffix in the tree.
	var scanSeq func(n *PaneNode)
	scanSeq = func(n *PaneNode) {
		if n == nil {
			return
		}
		if seq := parseTrailingSeq(n.ID); seq > s.paneSeq {
			s.paneSeq = seq
		}
		if n.isLeaf() {
			for _, t := range n.Tabs {
				if seq := parseTrailingSeq(t.ID); seq > s.tabSeq {
					s.tabSeq = seq
				}
			}
			return
		}
		scanSeq(n.First)
		scanSeq(n.Second)
	}
	scanSeq(s.RootPane)

	// Pass 2: deduplicate pane IDs, tab IDs, and singleton tabs (home/calendar/workbench-pantry).
	seenPanes := map[string]bool{}
	seenTabs := map[string]bool{}
	seenHome := false
	seenCalendar := false
	seenWorkbench := false

	var visit func(n *PaneNode)
	visit = func(n *PaneNode) {
		if n == nil {
			return
		}
		if strings.TrimSpace(n.ID) == "" || seenPanes[n.ID] {
			oldID := n.ID
			for {
				s.paneSeq++
				cand := fmt.Sprintf("pane-%d", s.paneSeq)
				if !seenPanes[cand] {
					n.ID = cand
					break
				}
			}
			if s.ActivePaneID == oldID && oldID != "" && !seenPanes[oldID] {
				s.ActivePaneID = n.ID
			}
			repaired = true
		}
		seenPanes[n.ID] = true

		if n.isLeaf() {
			cleaned := make([]WorkspaceTab, 0, len(n.Tabs))
			activeValid := false
			for _, tab := range n.Tabs {
				if tab.Kind == TabHome {
					if seenHome {
						repaired = true
						continue
					}
					seenHome = true
					wasActive := n.ActiveTabID == tab.ID && !activeValid
					if tab.ID != homeTabID {
						tab.ID = homeTabID
						if wasActive {
							n.ActiveTabID = homeTabID
						}
						repaired = true
					}
					if !tab.Pinned {
						tab.Pinned = true
						repaired = true
					}
					if strings.TrimSpace(tab.Title) == "" {
						tab.Title = "主页"
					}
				} else if tab.Kind == TabCalendar {
					if seenCalendar {
						repaired = true
						continue
					}
					seenCalendar = true
					wasActive := n.ActiveTabID == tab.ID && !activeValid
					if tab.ID != calendarTabID {
						tab.ID = calendarTabID
						if wasActive {
							n.ActiveTabID = calendarTabID
						}
						repaired = true
					}
				} else if isWorkbenchTabKind(tab.Kind) {
					if seenWorkbench {
						repaired = true
						continue
					}
					seenWorkbench = true
					wasActive := n.ActiveTabID == tab.ID && !activeValid
					if tab.ID != pantryTabID {
						tab.ID = pantryTabID
						if wasActive {
							n.ActiveTabID = pantryTabID
						}
						repaired = true
					}
				} else {
					if strings.TrimSpace(tab.ID) == "" || seenTabs[tab.ID] {
						wasActive := n.ActiveTabID == tab.ID && !activeValid
						for {
							s.tabSeq++
							cand := fmt.Sprintf("file-%d", s.tabSeq)
							if !seenTabs[cand] {
								tab.ID = cand
								break
							}
						}
						if wasActive {
							n.ActiveTabID = tab.ID
						}
						repaired = true
					}
				}
				seenTabs[tab.ID] = true
				if tab.ID == n.ActiveTabID {
					activeValid = true
				}
				cleaned = append(cleaned, tab)
			}
			n.Tabs = cleaned
			if !activeValid && len(n.Tabs) > 0 {
				n.ActiveTabID = n.Tabs[0].ID
				repaired = true
			}
			return
		}
		visit(n.First)
		visit(n.Second)
	}
	visit(s.RootPane)
	return repaired
}

// ResetWorkspaceForVault clears all open tabs, split panes, navigation history, and
// document-scoped companion state when switching to a different Vault.
func (s *Shell) ResetWorkspaceForVault() {
	if s == nil {
		return
	}
	s.RootPane = nil
	s.ActivePaneID = ""
	s.Tabs = nil
	s.ActiveTabID = ""
	s.History = nil
	s.HistoryIdx = -1
	s.SplitOpen = false
	s.SecondaryTab = nil
	s.paneSeq = 0
	s.tabSeq = 0
	s.Selected = ""
	s.SelectedTreePath = ""
	s.CurrentDocRelPath = ""
	s.OutlineSteps = nil
	s.CurrentBacklinks = nil
	s.CurrentDiagnostics = nil
	s.CurrentDocSuggestions = nil
	s.CurrentRelatedDocs = nil
	s.CurrentMatchedReagents = nil
	s.drawerExpandAllSugs = false
	s.CurrentSnapshots = nil
	s.StatusSaveLabel = ""
	s.SetStatusMeta("")
	s.StatusWarnLabel = ""
	s.previewMetaByPath = nil
	s.lastSyncedVaultTree = nil
	s.DayPopoverOpen = false
	s.PaletteOpen = false
	s.GlobalSearchOpen = false
	s.HomeDate = ""
	s.HomePins = nil
	s.ActiveWorkbenchTool = ""
	s.ActiveWorkbenchSubTarget = ""
	s.Error = ""
	s.resetNousForVault()
	s.EnsureTabs()
}

func normalizeTabRelPath(p string) string {
	return strings.Trim(strings.ReplaceAll(strings.TrimSpace(p), "\\", "/"), "/")
}

func (s *Shell) isTabFileDirty(relPath string) bool {
	if s == nil {
		return false
	}
	norm := normalizeTabRelPath(relPath)
	if norm == "" {
		return false
	}
	if s.IsFileDirty != nil && s.IsFileDirty(norm) {
		return true
	}
	if s.NousDocDirty != nil && s.CurrentDocRelPath != "" && normalizeTabRelPath(s.CurrentDocRelPath) == norm {
		return s.NousDocDirty()
	}
	return false
}

func remapTabRelPathOrPrefix(path, oldRel, newRel string) (string, bool) {
	normPath := normalizeTabRelPath(path)
	normOld := normalizeTabRelPath(oldRel)
	normNew := normalizeTabRelPath(newRel)
	if normPath == "" || normOld == "" {
		return path, false
	}
	if normPath == normOld {
		return normNew, true
	}
	prefix := normOld + "/"
	if strings.HasPrefix(normPath, prefix) {
		if normNew == "" {
			return strings.TrimPrefix(normPath, prefix), true
		}
		return normNew + "/" + strings.TrimPrefix(normPath, prefix), true
	}
	return path, false
}

func tabRelPathMatchesOrUnder(path, target string) bool {
	normPath := normalizeTabRelPath(path)
	normTarget := normalizeTabRelPath(target)
	if normPath == "" || normTarget == "" {
		return false
	}
	return normPath == normTarget || strings.HasPrefix(normPath, normTarget+"/")
}

func (s *Shell) pruneHistoryForPredicate(drop func(filePath string) bool) bool {
	if s == nil || len(s.History) == 0 || drop == nil {
		return false
	}
	kept := make([]NavEntry, 0, len(s.History))
	newIdx := s.HistoryIdx
	removed := false
	for i, h := range s.History {
		if h.FilePath != "" && drop(h.FilePath) {
			removed = true
			if i <= s.HistoryIdx {
				newIdx--
			}
			continue
		}
		kept = append(kept, h)
	}
	if !removed {
		return false
	}
	s.History = kept
	if len(s.History) == 0 {
		s.HistoryIdx = -1
	} else {
		if newIdx < 0 {
			newIdx = 0
		}
		if newIdx >= len(s.History) {
			newIdx = len(s.History) - 1
		}
		s.HistoryIdx = newIdx
	}
	return true
}

// PruneMissingFileTabs removes any non-dirty TabFile (both .md notes and previewed
// .csv/.tsv/.pdf/asset files) referencing a file that no longer exists in the active Vault,
// collapsing empty split panes, cleaning stale navigation history, and guaranteeing a valid active tab.
// Returns true if any stale tab, navigation history entry, or active doc pointer was pruned.
func (s *Shell) PruneMissingFileTabs(exists func(relPath string) bool) bool {
	if s == nil || s.RootPane == nil || exists == nil {
		return false
	}
	isMissing := func(raw string) (string, bool) {
		norm := normalizeTabRelPath(raw)
		if norm == "" {
			return "", false
		}
		found := exists(norm)
		if !found && norm != raw {
			found = exists(raw)
		}
		return norm, !found && !s.isTabFileDirty(norm)
	}
	type stale struct{ paneID, tabID, normPath string }
	var toDrop []stale
	var visit func(n *PaneNode)
	visit = func(n *PaneNode) {
		if n == nil {
			return
		}
		if n.isLeaf() {
			for _, t := range n.Tabs {
				if t.Kind != TabFile {
					continue
				}
				norm := normalizeTabRelPath(t.FilePath)
				if norm == "" {
					toDrop = append(toDrop, stale{paneID: n.ID, tabID: t.ID})
					continue
				}
				if _, missing := isMissing(t.FilePath); missing {
					toDrop = append(toDrop, stale{paneID: n.ID, tabID: t.ID, normPath: norm})
				}
			}
			return
		}
		visit(n.First)
		visit(n.Second)
	}
	visit(s.RootPane)

	pruned := len(toDrop) > 0
	droppedPaths := make(map[string]bool, len(toDrop))
	for _, st := range toDrop {
		if st.normPath != "" {
			droppedPaths[st.normPath] = true
		}
		pane := s.findPane(st.paneID)
		if pane == nil {
			continue
		}
		for i := range pane.Tabs {
			if pane.Tabs[i].ID == st.tabID {
				pane.Tabs[i].Pinned = false
				break
			}
		}
		s.CloseTabInPane(st.paneID, st.tabID)
	}
	if s.pruneHistoryForPredicate(func(fp string) bool {
		hn := normalizeTabRelPath(fp)
		if hn == "" {
			return false
		}
		if droppedPaths[hn] {
			return true
		}
		_, missing := isMissing(fp)
		return missing
	}) {
		pruned = true
	}
	if s.CurrentDocRelPath != "" {
		curNorm := normalizeTabRelPath(s.CurrentDocRelPath)
		_, missing := isMissing(s.CurrentDocRelPath)
		if droppedPaths[curNorm] || missing {
			s.CurrentDocRelPath = ""
			pruned = true
		}
	}
	if !pruned {
		return false
	}
	s.EnsureTabs()
	return true
}

// SyncTabsWithVaultFiles automatically closes any non-dirty TabFile whose FilePath no longer
// exists in VaultTree or VaultFiles (preserving template tabs when present in VaultTree or on disk).
// Safe no-op when neither VaultTree nor VaultFiles has been populated yet.
func (s *Shell) SyncTabsWithVaultFiles() bool {
	if s == nil || s.RootPane == nil {
		return false
	}
	if s.VaultTree == nil && len(s.VaultFiles) == 0 {
		return false
	}
	present := make(map[string]bool, len(s.VaultFiles)+16)
	var walk func(n *vault.TreeNode)
	walk = func(n *vault.TreeNode) {
		if n == nil || isHiddenTreeNode(n) {
			return
		}
		if !n.IsDir {
			if norm := normalizeTabRelPath(n.RelPath); norm != "" {
				present[norm] = true
			}
			return
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	if s.VaultTree != nil {
		for _, ch := range s.VaultTree.Children {
			walk(ch)
		}
	}
	for _, f := range s.VaultFiles {
		if norm := normalizeTabRelPath(f.RelPath); norm != "" {
			present[norm] = true
		}
	}
	vaultRoot := strings.TrimSpace(s.VaultPathInput)
	return s.PruneMissingFileTabs(func(relPath string) bool {
		norm := normalizeTabRelPath(relPath)
		if norm == "" {
			return false
		}
		if present[norm] {
			return true
		}
		if vaultRoot != "" && s.isTemplateRelPath(norm) {
			abs := filepath.Join(vaultRoot, filepath.FromSlash(norm))
			if info, err := os.Stat(abs); err == nil && !info.IsDir() {
				return true
			}
		}
		return false
	})
}

func (s *Shell) firstLeaf(n *PaneNode) *PaneNode {
	if n == nil {
		return nil
	}
	if n.isLeaf() {
		return n
	}
	if l := s.firstLeaf(n.First); l != nil {
		return l
	}
	return s.firstLeaf(n.Second)
}

func (s *Shell) findPane(id string) *PaneNode {
	if id == "" || s.RootPane == nil {
		return nil
	}
	return findPaneRec(s.RootPane, id)
}

func findPaneRec(n *PaneNode, id string) *PaneNode {
	if n == nil {
		return nil
	}
	if n.isLeaf() && n.ID == id {
		return n
	}
	if l := findPaneRec(n.First, id); l != nil {
		return l
	}
	return findPaneRec(n.Second, id)
}

func (s *Shell) findTabInTree(tabID string) *WorkspaceTab {
	return findTabRec(s.RootPane, tabID)
}

func findTabRec(n *PaneNode, tabID string) *WorkspaceTab {
	if n == nil {
		return nil
	}
	if n.isLeaf() {
		for i := range n.Tabs {
			if n.Tabs[i].ID == tabID {
				return &n.Tabs[i]
			}
		}
		return nil
	}
	if t := findTabRec(n.First, tabID); t != nil {
		return t
	}
	return findTabRec(n.Second, tabID)
}

func (s *Shell) leafCount() int {
	return countLeavesRec(s.RootPane)
}

func countLeavesRec(n *PaneNode) int {
	if n == nil {
		return 0
	}
	if n.isLeaf() {
		return 1
	}
	return countLeavesRec(n.First) + countLeavesRec(n.Second)
}

func (s *Shell) syncLegacyMirror() {
	pane := s.findPane(s.ActivePaneID)
	if pane == nil {
		pane = s.firstLeaf(s.RootPane)
	}
	if pane == nil {
		return
	}
	if pane.ActiveTabID == "" && len(pane.Tabs) > 0 {
		pane.ActiveTabID = pane.Tabs[0].ID
	}
	s.Tabs = pane.Tabs
	s.ActiveTabID = pane.ActiveTabID
	s.SplitOpen = s.leafCount() > 1
	if t := s.ActiveTab(); t != nil {
		switch t.Kind {
		case TabHome, TabCalendar, TabGallery, TabChat:
			s.Page = Project
		case TabPantry, TabWorkbench:
			s.Page = Tools
		default:
			s.Page = Design
			if t.FilePath != "" {
				s.Selected = t.FilePath
			} else if t.DesignID != "" {
				s.Selected = t.DesignID
			}
		}
	}
}

// ActivePane returns the focused leaf PaneNode.
func (s *Shell) ActivePane() *PaneNode {
	if s == nil {
		return nil
	}
	s.EnsureTabs()
	return s.findPane(s.ActivePaneID)
}

// ActiveTab returns the currently focused workspace tab.
func (s *Shell) ActiveTab() *WorkspaceTab {
	if s == nil || s.RootPane == nil {
		return nil
	}
	pane := s.findPane(s.ActivePaneID)
	if pane == nil {
		pane = s.firstLeaf(s.RootPane)
	}
	if pane == nil {
		return nil
	}
	for i := range pane.Tabs {
		if pane.Tabs[i].ID == pane.ActiveTabID {
			return &pane.Tabs[i]
		}
	}
	if len(pane.Tabs) > 0 {
		pane.ActiveTabID = pane.Tabs[0].ID
		return &pane.Tabs[0]
	}
	return nil
}

func (s *Shell) pushHistory(paneID, tabID, filePath string, mode ViewMode) {
	if tabID == "" {
		return
	}
	if len(s.History) > 0 && s.HistoryIdx >= 0 && s.HistoryIdx < len(s.History) {
		cur := s.History[s.HistoryIdx]
		if cur.PaneID == paneID && cur.TabID == tabID && cur.FilePath == filePath && cur.Mode == mode {
			return
		}
		s.History = append(s.History[:s.HistoryIdx+1], NavEntry{
			PaneID: paneID, TabID: tabID, FilePath: filePath, Mode: mode,
		})
	} else {
		s.History = []NavEntry{{PaneID: paneID, TabID: tabID, FilePath: filePath, Mode: mode}}
	}
	if len(s.History) > 48 {
		s.History = s.History[len(s.History)-48:]
	}
	s.HistoryIdx = len(s.History) - 1
}

func (s *Shell) isTreeFolderPath(relPath string) bool {
	norm := normalizeTabRelPath(relPath)
	if norm == "" || s.VaultTree == nil {
		return false
	}
	var walk func(n *vault.TreeNode) bool
	walk = func(n *vault.TreeNode) bool {
		if n == nil {
			return false
		}
		if n.IsDir && normalizeTabRelPath(n.RelPath) == norm {
			return true
		}
		for _, ch := range n.Children {
			if walk(ch) {
				return true
			}
		}
		return false
	}
	return walk(s.VaultTree)
}

func (s *Shell) markTabScrollDirty(paneID string) {
	if s == nil {
		return
	}
	if paneID == "" {
		paneID = s.ActivePaneID
	}
	if paneID == "" {
		return
	}
	if s.tabScrollGen == nil {
		s.tabScrollGen = map[string]int{}
	}
	s.tabScrollGen[paneID]++
}

func (s *Shell) pendingTabScrollToken(paneID, tabID string) (string, bool) {
	if s == nil || paneID == "" || tabID == "" {
		return "", false
	}
	gen := 0
	if s.tabScrollGen != nil {
		gen = s.tabScrollGen[paneID]
	}
	token := fmt.Sprintf("%d:%s", gen, tabID)
	if s.tabScrollApplied != nil && s.tabScrollApplied[paneID] == token {
		return "", false
	}
	return token, true
}

func (s *Shell) markTabScrollApplied(paneID, token string) {
	if s == nil || paneID == "" || token == "" {
		return
	}
	if s.tabScrollApplied == nil {
		s.tabScrollApplied = map[string]string{}
	}
	s.tabScrollApplied[paneID] = token
}

func (s *Shell) consumeTabScrollReveal(paneID, tabID string) bool {
	token, ok := s.pendingTabScrollToken(paneID, tabID)
	if !ok {
		return false
	}
	s.markTabScrollApplied(paneID, token)
	return true
}

func (s *Shell) notifyTabChange(tab WorkspaceTab) {
	s.syncLegacyMirror()
	s.markTabScrollDirty(s.ActivePaneID)
	if tab.Kind == TabFile && tab.FilePath != "" {
		s.SelectedTreePath = tab.FilePath
	} else if s.SelectedTreePath != "" && !s.isTreeFolderPath(s.SelectedTreePath) {
		s.SelectedTreePath = ""
	}
	if tab.Kind == TabChat && strings.TrimSpace(tab.SessionID) != "" && s.nousMgr != nil {
		s.nousMgr.MarkSessionRead(tab.SessionID)
	}
	if s.OnActivateTab != nil {
		s.OnActivateTab(tab)
	}
	s.SyncNousContext()
	s.Invalidate()
}

// SwitchTabInPane activates tabID inside paneID and sets focus to paneID.
func (s *Shell) SwitchTabInPane(paneID, tabID string, recordHistory bool) {
	s.EnsureTabs()
	pane := s.findPane(paneID)
	if pane == nil {
		return
	}
	for i := range pane.Tabs {
		if pane.Tabs[i].ID == tabID {
			if pane.Tabs[i].Kind == TabChat {
				if prev := s.ActiveTab(); prev != nil && prev.Kind != TabChat {
					_ = s.BuildActivePageContext()
				}
			}
			pane.ActiveTabID = tabID
			s.ActivePaneID = pane.ID
			if recordHistory {
				s.pushHistory(pane.ID, tabID, pane.Tabs[i].FilePath, pane.Tabs[i].Mode)
			}
			s.notifyTabChange(pane.Tabs[i])
			return
		}
	}
}

// CycleTabInActivePane switches to the next (delta > 0) or previous (delta < 0) tab
// in the active pane with wrap-around.
func (s *Shell) CycleTabInActivePane(delta int) {
	s.EnsureTabs()
	pane := s.findPane(s.ActivePaneID)
	if pane == nil || len(pane.Tabs) <= 1 {
		return
	}
	curIdx := 0
	for i, t := range pane.Tabs {
		if t.ID == pane.ActiveTabID {
			curIdx = i
			break
		}
	}
	n := len(pane.Tabs)
	nextIdx := ((curIdx + delta) % n + n) % n
	s.SwitchTabInPane(pane.ID, pane.Tabs[nextIdx].ID, true)
	s.Invalidate()
}

// SwitchTab activates tabID in the active pane (or wherever it lives).
func (s *Shell) SwitchTab(tabID string, recordHistory bool) {
	s.EnsureTabs()
	if pane := s.findPane(s.ActivePaneID); pane != nil {
		for _, t := range pane.Tabs {
			if t.ID == tabID {
				s.SwitchTabInPane(pane.ID, tabID, recordHistory)
				return
			}
		}
	}
	if pane := findPaneWithTab(s.RootPane, tabID); pane != nil {
		s.SwitchTabInPane(pane.ID, tabID, recordHistory)
	}
}

func findPaneWithTab(n *PaneNode, tabID string) *PaneNode {
	if n == nil {
		return nil
	}
	if n.isLeaf() {
		for _, t := range n.Tabs {
			if t.ID == tabID {
				return n
			}
		}
		return nil
	}
	if l := findPaneWithTab(n.First, tabID); l != nil {
		return l
	}
	return findPaneWithTab(n.Second, idOrEmpty(tabID))
}

func idOrEmpty(s string) string { return s }

// OpenHomeTab activates the global singleton Home tab in whichever pane holds it
// (or ensures it in the first leaf pane and focuses it).
func (s *Shell) OpenHomeTab() {
	s.EnsureTabs()
	if pane := findPaneWithTab(s.RootPane, homeTabID); pane != nil {
		s.SwitchTabInPane(pane.ID, homeTabID, true)
		return
	}
	leaf := s.firstLeaf(s.RootPane)
	if leaf == nil {
		return
	}
	home := WorkspaceTab{ID: homeTabID, Kind: TabHome, Title: "主页", Pinned: true}
	leaf.Tabs = append([]WorkspaceTab{home}, leaf.Tabs...)
	s.SwitchTabInPane(leaf.ID, homeTabID, true)
}

// OpenCalendarTab activates the global singleton closable Calendar tab in whichever pane holds it
// (or opens it in the active pane).
func (s *Shell) OpenCalendarTab() {
	s.EnsureTabs()
	if pane := findPaneWithTab(s.RootPane, calendarTabID); pane != nil {
		s.SwitchTabInPane(pane.ID, calendarTabID, true)
		return
	}
	pane := s.ActivePane()
	if pane == nil {
		return
	}
	cal := WorkspaceTab{ID: calendarTabID, Kind: TabCalendar, Title: "实验日程", Pinned: false}
	pane.Tabs = append(pane.Tabs, cal)
	s.SwitchTabInPane(pane.ID, calendarTabID, true)
}

func workbenchTabTitle(toolID string) string {
	switch strings.TrimSpace(toolID) {
	case "plate":
		return "孔板速排"
	case "dilution":
		return "配液计算"
	case "sop":
		return "参考示例"
	case "pantry":
		return "储藏室"
	default:
		return "工作台"
	}
}

// OpenWorkbench opens or focuses the global singleton TabWorkbench (compatible alias with TabPantry)
// and notifies the host via OnOpenWorkbench(toolID, subTarget).
func (s *Shell) OpenWorkbench(toolID, subTarget string) {
	s.EnsureTabs()
	s.ActiveWorkbenchTool = strings.TrimSpace(toolID)
	s.ActiveWorkbenchSubTarget = strings.TrimSpace(subTarget)
	if pane := findPaneWithTab(s.RootPane, pantryTabID); pane != nil {
		for i := range pane.Tabs {
			if pane.Tabs[i].ID == pantryTabID {
				if s.ActiveWorkbenchTool != "" {
					pane.Tabs[i].Title = workbenchTabTitle(s.ActiveWorkbenchTool)
				}
				break
			}
		}
		s.SwitchTabInPane(pane.ID, pantryTabID, true)
		if s.OnOpenWorkbench != nil {
			s.OnOpenWorkbench(s.ActiveWorkbenchTool, s.ActiveWorkbenchSubTarget)
		}
		return
	}
	pane := s.ActivePane()
	if pane == nil {
		return
	}
	wb := WorkspaceTab{
		ID:    pantryTabID,
		Kind:  TabWorkbench,
		Title: workbenchTabTitle(s.ActiveWorkbenchTool),
	}
	pane.Tabs = append(pane.Tabs, wb)
	s.SwitchTabInPane(pane.ID, pantryTabID, true)
	if s.OnOpenWorkbench != nil {
		s.OnOpenWorkbench(s.ActiveWorkbenchTool, s.ActiveWorkbenchSubTarget)
	}
}

// OpenPantryTab opens or focuses the Storage Pantry tab (compatible singleton with TabWorkbench).
func (s *Shell) OpenPantryTab() {
	s.EnsureTabs()
	s.ActiveWorkbenchSubTarget = ""
	if pane := findPaneWithTab(s.RootPane, pantryTabID); pane != nil {
		s.SwitchTabInPane(pane.ID, pantryTabID, true)
		return
	}
	pane := s.ActivePane()
	if pane == nil {
		return
	}
	pt := WorkspaceTab{ID: pantryTabID, Kind: TabPantry, Title: "储藏室"}
	pane.Tabs = append(pane.Tabs, pt)
	s.SwitchTabInPane(pane.ID, pantryTabID, true)
}

// OpenToolsTab aliases OpenPantryTab cleanly.
func (s *Shell) OpenToolsTab() {
	s.OpenPantryTab()
}

// OpenGalleryTab activates the global singleton closable Lab Gallery tab in whichever
// pane holds it (or opens it in the active pane).
func (s *Shell) OpenGalleryTab() {
	s.EnsureTabs()
	if pane := findPaneWithTab(s.RootPane, galleryTabID); pane != nil {
		s.SwitchTabInPane(pane.ID, galleryTabID, true)
		return
	}
	pane := s.ActivePane()
	if pane == nil {
		return
	}
	gt := WorkspaceTab{ID: galleryTabID, Kind: TabGallery, Title: "科研图库", Pinned: false}
	pane.Tabs = append(pane.Tabs, gt)
	s.SwitchTabInPane(pane.ID, galleryTabID, true)
}

func chatTabID(sessionID string) string {
	return "chat:" + strings.TrimSpace(sessionID)
}

// OpenChatTab opens or focuses a full-width main-workspace TabChat bound to the
// exact same ManagedSession in s.nousMgr without interrupting any active stream
// or pending approval.
func (s *Shell) OpenChatTab(sessionID string) {
	if s == nil {
		return
	}
	s.EnsureTabs()
	mgr := s.ensureNousMgr()
	sid := strings.TrimSpace(sessionID)
	if sid == "" && mgr != nil {
		sid = strings.TrimSpace(mgr.ActiveID.Peek())
	}
	if sid == "" {
		sid = "default"
	}
	title := "AsterNous 对话"
	if mgr != nil {
		ms := mgr.GetSession(sid)
		if ms == nil {
			ms = mgr.OpenOrActivateSession(sid)
		}
		mgr.MarkSessionRead(sid)
		if ms != nil && ms.Title != nil {
			if t := strings.TrimSpace(ms.Title.Peek()); t != "" {
				title = t
			}
		}
	}
	tid := chatTabID(sid)
	if pane := findPaneWithTab(s.RootPane, tid); pane != nil {
		for i := range pane.Tabs {
			if pane.Tabs[i].ID == tid {
				pane.Tabs[i].Title = title
				break
			}
		}
		s.SwitchTabInPane(pane.ID, tid, true)
		return
	}
	pane := s.ActivePane()
	if pane == nil {
		return
	}
	ct := WorkspaceTab{
		ID:        tid,
		Kind:      TabChat,
		Title:     title,
		SessionID: sid,
		Pinned:    false,
	}
	pane.Tabs = append(pane.Tabs, ct)
	s.SwitchTabInPane(pane.ID, tid, true)
}

func externalFileTabID(absPath string) string {
	return "ext:" + filepath.ToSlash(filepath.Clean(strings.TrimSpace(absPath)))
}

// OpenExternalFileTab opens or focuses a closable TabExternalFile bound to an
// absolute `.md` file outside the Vault (e.g. `~/.paperforge/notes/<citekey>.md`),
// keeping the user's Vault directory completely clean.
func (s *Shell) OpenExternalFileTab(absPath, title string) {
	if s == nil {
		return
	}
	clean := filepath.Clean(strings.TrimSpace(absPath))
	if clean == "" || clean == "." {
		return
	}
	s.EnsureTabs()
	tid := externalFileTabID(clean)
	lbl := strings.TrimSpace(title)
	if lbl == "" {
		lbl = filepath.Base(clean)
	}
	if pane := findPaneWithTab(s.RootPane, tid); pane != nil {
		for i := range pane.Tabs {
			if pane.Tabs[i].ID == tid {
				pane.Tabs[i].Title = lbl
				pane.Tabs[i].FilePath = clean
				break
			}
		}
		s.SwitchTabInPane(pane.ID, tid, true)
		return
	}
	pane := s.ActivePane()
	if pane == nil {
		return
	}
	et := WorkspaceTab{
		ID:       tid,
		Kind:     TabExternalFile,
		Title:    lbl,
		FilePath: clean,
		Mode:     ModeEdit,
		Pinned:   false,
	}
	pane.Tabs = append(pane.Tabs, et)
	s.SwitchTabInPane(pane.ID, tid, true)
}

// OpenFileInPane opens a vault `.md` file inside paneID (focusing an existing tab for that
// file in the same pane unless forceNewTab is true). Two different panes CAN open the same file!
func (s *Shell) OpenFileInPane(paneID, filePath, title string, mode ViewMode, forceNewTab bool) {
	s.EnsureTabs()
	pane := s.findPane(paneID)
	if pane == nil {
		pane = s.ActivePane()
	}
	if pane == nil {
		return
	}
	forceLab := s.shouldForceMobileLabMode()
	if forceLab && mode == ModeEdit {
		mode = ModeLab
	}
	if !forceNewTab {
		for i := range pane.Tabs {
			if pane.Tabs[i].Kind == TabFile && pane.Tabs[i].FilePath == filePath {
				if title != "" {
					pane.Tabs[i].Title = title
				}
				if forceLab && pane.Tabs[i].Mode == ModeEdit {
					pane.Tabs[i].Mode = ModeLab
				}
				s.SwitchTabInPane(pane.ID, pane.Tabs[i].ID, true)
				return
			}
		}
	}
	tab := WorkspaceTab{
		ID:       s.nextTabID("file"),
		Kind:     TabFile,
		Title:    firstNonEmptyStr(title, fileStem(filePath), "未命名实验"),
		FilePath: filePath,
		Mode:     mode,
	}
	pane.Tabs = append(pane.Tabs, tab)
	s.SwitchTabInPane(pane.ID, tab.ID, true)
}

// OpenExperimentTab opens or focuses an experiment in the active pane.
func (s *Shell) OpenExperimentTab(exp ExperimentItem, stage Page) {
	s.EnsureTabs()
	path := strings.TrimSpace(exp.FilePath)
	if path == "" {
		path = exp.DesignID
	}
	if s.PeekMobileLayout() || runtime.GOOS == "ios" || runtime.GOOS == "android" {
		s.openFileFromMobileSurface(path, firstNonEmptyStr(exp.Title, "未命名实验"))
	} else {
		s.OpenFileInPane(s.ActivePaneID, path, firstNonEmptyStr(exp.Title, "未命名实验"), s.DefaultFileOpenMode(), false)
	}
	if stage != Project {
		s.Page = stage
	}
}

// SetActiveTabMode switches Edit / Read / Source mode on the focused tab.
func (s *Shell) SetActiveTabMode(mode ViewMode) {
	s.EnsureTabs()
	pane := s.ActivePane()
	if pane == nil {
		return
	}
	for i := range pane.Tabs {
		if pane.Tabs[i].ID == pane.ActiveTabID && pane.Tabs[i].Kind == TabFile {
			prevMode := pane.Tabs[i].Mode
			pane.Tabs[i].Mode = mode
			if mode == ModeLab && prevMode != ModeLab && s.PeekMobileLayout() {
				s.MobileContentScrollState().ScrollTo(0, 0)
			}
			s.pushHistory(pane.ID, pane.Tabs[i].ID, pane.Tabs[i].FilePath, mode)
			s.notifyTabChange(pane.Tabs[i])
			return
		}
	}
}

// SetActiveExperimentStage keeps compatibility with Cmd+2 shortcut mapping.
func (s *Shell) SetActiveExperimentStage(_ Page) {
	s.SetActiveTabMode(ModeEdit)
}

// SplitPaneWithTab splits targetPaneID along direction ("right"|"left"|"down"|"up")
// and opens tabCopy inside the newly created sibling pane.
func (s *Shell) SplitPaneWithTab(targetPaneID string, tabCopy WorkspaceTab, direction string) {
	s.EnsureTabs()
	target := s.findPane(targetPaneID)
	if target == nil {
		target = s.ActivePane()
	}
	if target == nil {
		return
	}
	// Home, Calendar, Gallery, and Workbench/Pantry are singleton surfaces: splitting them moves the existing
	// tab into the new split pane instead of creating duplicate singleton tabs.
	if tabCopy.Kind == TabHome || tabCopy.Kind == TabCalendar || tabCopy.Kind == TabGallery || isWorkbenchTabKind(tabCopy.Kind) {
		singletonID := calendarTabID
		switch {
		case tabCopy.Kind == TabHome:
			singletonID = homeTabID
		case tabCopy.Kind == TabGallery:
			singletonID = galleryTabID
		case isWorkbenchTabKind(tabCopy.Kind):
			singletonID = pantryTabID
		}
		if src := findPaneWithTab(s.RootPane, singletonID); src != nil {
			if src.ID == target.ID && len(src.Tabs) <= 1 {
				return
			}
			s.MoveOrSplitTab(src.ID, singletonID, target.ID, direction)
			return
		}
		tabCopy.ID = singletonID
	}
	if tabCopy.Kind == TabFile && s.shouldForceMobileLabMode() && tabCopy.Mode == ModeEdit {
		tabCopy.Mode = ModeLab
	}
	s.splitPaneNode(target, tabCopy, direction, false)
}

func (s *Shell) splitPaneNode(target *PaneNode, tabCopy WorkspaceTab, direction string, preservePin bool) {
	if target == nil {
		return
	}
	switch {
	case tabCopy.Kind == TabHome:
		tabCopy.ID = homeTabID
		tabCopy.Pinned = true
	case tabCopy.Kind == TabCalendar:
		tabCopy.ID = calendarTabID
		if !preservePin {
			tabCopy.Pinned = false
		}
	case tabCopy.Kind == TabGallery:
		tabCopy.ID = galleryTabID
		if !preservePin {
			tabCopy.Pinned = false
		}
	case isWorkbenchTabKind(tabCopy.Kind):
		tabCopy.ID = pantryTabID
		if !preservePin {
			tabCopy.Pinned = false
		}
	default:
		if tabCopy.ID == "" || s.findTabInTree(tabCopy.ID) != nil {
			tabCopy.ID = s.nextTabID("split")
		}
		if !preservePin {
			tabCopy.Pinned = false
		}
	}
	newLeaf := &PaneNode{
		ID:          s.nextPaneID(),
		Ratio:       50,
		Tabs:        []WorkspaceTab{tabCopy},
		ActiveTabID: tabCopy.ID,
	}
	origLeaf := &PaneNode{
		ID:          target.ID,
		Ratio:       50,
		Tabs:        append([]WorkspaceTab(nil), target.Tabs...),
		ActiveTabID: target.ActiveTabID,
	}
	target.ID = s.nextPaneID()
	target.Tabs = nil
	target.ActiveTabID = ""
	target.Ratio = 50
	target.Vertical = direction == "down" || direction == "up"
	if direction == "left" || direction == "up" {
		target.First = newLeaf
		target.Second = origLeaf
	} else {
		target.First = origLeaf
		target.Second = newLeaf
	}
	s.ActivePaneID = newLeaf.ID
	s.pushHistory(newLeaf.ID, tabCopy.ID, tabCopy.FilePath, tabCopy.Mode)
	s.notifyTabChange(tabCopy)
}

// MoveOrSplitTab drags a tab from srcPaneID onto dstPaneID at zone ("center"|"right"|"left"|"down"|"up").
func (s *Shell) MoveOrSplitTab(srcPaneID, tabID, dstPaneID, zone string) {
	s.EnsureTabs()
	srcPane := s.findPane(srcPaneID)
	dstPane := s.findPane(dstPaneID)
	if srcPane == nil || dstPane == nil {
		return
	}
	idx := -1
	var moving WorkspaceTab
	for i := range srcPane.Tabs {
		if srcPane.Tabs[i].ID == tabID {
			idx = i
			moving = srcPane.Tabs[i]
			break
		}
	}
	if idx < 0 {
		return
	}
	if srcPane.ID == dstPane.ID && zone == "center" {
		s.SwitchTabInPane(dstPane.ID, tabID, true)
		return
	}
	if srcPane.ID == dstPane.ID && len(srcPane.Tabs) <= 1 {
		return
	}
	// Detach from source pane
	srcPane.Tabs = append(srcPane.Tabs[:idx], srcPane.Tabs[idx+1:]...)
	if srcPane.ActiveTabID == tabID {
		nextIdx := idx - 1
		if nextIdx < 0 {
			nextIdx = 0
		}
		if nextIdx < len(srcPane.Tabs) {
			srcPane.ActiveTabID = srcPane.Tabs[nextIdx].ID
		} else {
			srcPane.ActiveTabID = ""
		}
	}
	if zone == "center" || zone == "" {
		dstPane.Tabs = append(dstPane.Tabs, moving)
		dstPane.ActiveTabID = moving.ID
		s.ActivePaneID = dstPane.ID
		if len(srcPane.Tabs) == 0 {
			s.collapseEmptyPane(srcPane.ID)
		}
		s.notifyTabChange(moving)
		return
	}
	s.splitPaneNode(dstPane, moving, zone, true)
	if len(srcPane.Tabs) == 0 {
		s.collapseEmptyPane(srcPane.ID)
	}
	if s.findPane(s.ActivePaneID) == nil {
		if first := s.firstLeaf(s.RootPane); first != nil {
			s.ActivePaneID = first.ID
		}
	}
	s.notifyTabChange(moving)
}

// ReorderTabInPane moves a tab inside the same pane before/after targetIdx.
func (s *Shell) ReorderTabInPane(paneID, tabID string, targetIdx int) {
	pane := s.findPane(paneID)
	if pane == nil || targetIdx < 0 || targetIdx >= len(pane.Tabs) {
		return
	}
	from := -1
	for i := range pane.Tabs {
		if pane.Tabs[i].ID == tabID {
			from = i
			break
		}
	}
	if from < 0 || from == targetIdx {
		return
	}
	item := pane.Tabs[from]
	without := append([]WorkspaceTab{}, pane.Tabs[:from]...)
	without = append(without, pane.Tabs[from+1:]...)
	reordered := append([]WorkspaceTab{}, without[:targetIdx]...)
	reordered = append(reordered, item)
	reordered = append(reordered, without[targetIdx:]...)
	pane.Tabs = reordered
	if t := s.ActiveTab(); t != nil {
		s.notifyTabChange(*t)
		return
	}
	s.syncLegacyMirror()
}

// CloseTabInPane closes tabID in paneID and collapses empty split branches.
func (s *Shell) CloseTabInPane(paneID, tabID string) {
	s.EnsureTabs()
	pane := s.findPane(paneID)
	if pane == nil {
		return
	}
	idx := -1
	for i := range pane.Tabs {
		if pane.Tabs[i].ID == tabID {
			if pane.Tabs[i].Pinned || pane.Tabs[i].Kind == TabHome {
				return
			}
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	wasActive := pane.Tabs[idx].ID == pane.ActiveTabID
	pane.Tabs = append(pane.Tabs[:idx], pane.Tabs[idx+1:]...)
	if len(pane.Tabs) == 0 {
		if s.leafCount() > 1 {
			s.collapseEmptyPane(pane.ID)
			if first := s.firstLeaf(s.RootPane); first != nil {
				s.ActivePaneID = first.ID
				if t := s.ActiveTab(); t != nil {
					s.notifyTabChange(*t)
					return
				}
			}
		} else {
			// Ensure root never stays completely blank.
			home := WorkspaceTab{ID: homeTabID, Kind: TabHome, Title: "主页", Pinned: true}
			pane.Tabs = []WorkspaceTab{home}
			pane.ActiveTabID = homeTabID
			s.notifyTabChange(home)
			return
		}
	}
	if wasActive && len(pane.Tabs) > 0 {
		nextIdx := idx - 1
		if nextIdx < 0 {
			nextIdx = 0
		}
		pane.ActiveTabID = pane.Tabs[nextIdx].ID
		s.ActivePaneID = pane.ID
		s.notifyTabChange(pane.Tabs[nextIdx])
		return
	}
	if t := s.ActiveTab(); t != nil {
		s.notifyTabChange(*t)
		return
	}
	s.syncLegacyMirror()
}

// CloseTab closes tabID in whichever pane holds it.
func (s *Shell) CloseTab(tabID string) {
	if pane := findPaneWithTab(s.RootPane, tabID); pane != nil {
		s.CloseTabInPane(pane.ID, tabID)
	}
}

// CloseOtherTabs closes all non-pinned tabs in paneID except keepTabID.
func (s *Shell) CloseOtherTabs(paneID, keepTabID string) {
	pane := s.findPane(paneID)
	if pane == nil {
		return
	}
	kept := make([]WorkspaceTab, 0, len(pane.Tabs))
	for _, t := range pane.Tabs {
		if t.Pinned || t.Kind == TabHome || t.ID == keepTabID {
			kept = append(kept, t)
		}
	}
	pane.Tabs = kept
	pane.ActiveTabID = keepTabID
	s.SwitchTabInPane(paneID, keepTabID, false)
	if s.OnCloseOtherTabs != nil {
		s.OnCloseOtherTabs(paneID, keepTabID)
	}
}

// CloseTabsToRight closes all non-pinned tabs strictly to the right of tabID inside paneID.
func (s *Shell) CloseTabsToRight(paneID, tabID string) {
	pane := s.findPane(paneID)
	if pane == nil {
		return
	}
	pos := -1
	for i := range pane.Tabs {
		if pane.Tabs[i].ID == tabID {
			pos = i
			break
		}
	}
	if pos < 0 {
		return
	}
	kept := append([]WorkspaceTab(nil), pane.Tabs[:pos+1]...)
	for _, t := range pane.Tabs[pos+1:] {
		if t.Pinned || t.Kind == TabHome {
			kept = append(kept, t)
		}
	}
	pane.Tabs = kept
	hasActive := false
	for _, t := range pane.Tabs {
		if t.ID == pane.ActiveTabID {
			hasActive = true
			break
		}
	}
	if !hasActive && len(pane.Tabs) > 0 {
		pane.ActiveTabID = tabID
	}
	if t := s.ActiveTab(); t != nil {
		s.notifyTabChange(*t)
		return
	}
	s.syncLegacyMirror()
}

// TogglePinTab toggles Pinned on tabID (TabHome remains permanently pinned).
func (s *Shell) TogglePinTab(paneID, tabID string) {
	pane := s.findPane(paneID)
	if pane == nil {
		return
	}
	for i := range pane.Tabs {
		if pane.Tabs[i].ID == tabID {
			if pane.Tabs[i].Kind == TabHome {
				pane.Tabs[i].Pinned = true
				return
			}
			pane.Tabs[i].Pinned = !pane.Tabs[i].Pinned
			s.notifyTabChange(pane.Tabs[i])
			return
		}
	}
}

func (s *Shell) collapseEmptyPane(emptyPaneID string) {
	if s.RootPane == nil || s.RootPane.isLeaf() {
		return
	}
	var collapse func(parent **PaneNode) bool
	collapse = func(cur **PaneNode) bool {
		n := *cur
		if n == nil || n.isLeaf() {
			return false
		}
		if n.First != nil && n.First.isLeaf() && n.First.ID == emptyPaneID {
			*cur = n.Second
			return true
		}
		if n.Second != nil && n.Second.isLeaf() && n.Second.ID == emptyPaneID {
			*cur = n.First
			return true
		}
		return collapse(&n.First) || collapse(&n.Second)
	}
	collapse(&s.RootPane)
}

// OpenInSplit opens tab in a right split beside the currently active pane.
func (s *Shell) OpenInSplit(tab WorkspaceTab) {
	s.EnsureTabs()
	s.SplitPaneWithTab(s.ActivePaneID, tab, "right")
}

// ToggleSplit splits the active pane to the right (or closes the active split leaf if already split).
func (s *Shell) ToggleSplit() {
	s.EnsureTabs()
	if s.leafCount() > 1 {
		if ap := s.ActivePane(); ap != nil && len(ap.Tabs) == 1 && !ap.Tabs[0].Pinned {
			s.CloseTabInPane(ap.ID, ap.Tabs[0].ID)
			return
		}
	}
	if t := s.ActiveTab(); t != nil {
		cp := *t
		cp.ID = ""
		s.SplitPaneWithTab(s.ActivePaneID, cp, "right")
	}
}

// SyncFileRename updates all open tabs, navigation history, active document pointer,
// and tree selection referencing oldRel (or any descendant under folder oldRel+"/") to newRel.
func (s *Shell) SyncFileRename(oldRel, newRel, newTitle string) {
	if s == nil {
		return
	}
	oldNorm := normalizeTabRelPath(oldRel)
	newNorm := normalizeTabRelPath(newRel)
	if oldNorm == "" || newNorm == "" {
		return
	}
	var visit func(n *PaneNode)
	visit = func(n *PaneNode) {
		if n == nil {
			return
		}
		if n.isLeaf() {
			for i := range n.Tabs {
				if n.Tabs[i].Kind != TabFile {
					continue
				}
				origNorm := normalizeTabRelPath(n.Tabs[i].FilePath)
				if nk, ok := remapTabRelPathOrPrefix(n.Tabs[i].FilePath, oldNorm, newNorm); ok {
					n.Tabs[i].FilePath = nk
					if origNorm == oldNorm && newTitle != "" {
						n.Tabs[i].Title = newTitle
					}
				}
			}
			return
		}
		visit(n.First)
		visit(n.Second)
	}
	if s.RootPane != nil {
		visit(s.RootPane)
	}
	for i := range s.History {
		if nk, ok := remapTabRelPathOrPrefix(s.History[i].FilePath, oldNorm, newNorm); ok {
			s.History[i].FilePath = nk
		}
	}
	if nk, ok := remapTabRelPathOrPrefix(s.CurrentDocRelPath, oldNorm, newNorm); ok {
		s.CurrentDocRelPath = nk
	}
	if nk, ok := remapTabRelPathOrPrefix(s.SelectedTreePath, oldNorm, newNorm); ok {
		s.SelectedTreePath = nk
	}
	s.syncLegacyMirror()
	s.SyncNousContext()
}

// CloseTabsForFile closes any open tabs pointing to deleted filePath (or descendants when
// filePath is a folder) and prunes History, CurrentDocRelPath, and SelectedTreePath.
func (s *Shell) CloseTabsForFile(filePath string) {
	if s == nil {
		return
	}
	targetNorm := normalizeTabRelPath(filePath)
	if targetNorm == "" {
		return
	}
	type target struct{ paneID, tabID string }
	var toClose []target
	var visit func(n *PaneNode)
	visit = func(n *PaneNode) {
		if n == nil {
			return
		}
		if n.isLeaf() {
			for i := range n.Tabs {
				if n.Tabs[i].Kind == TabFile && tabRelPathMatchesOrUnder(n.Tabs[i].FilePath, targetNorm) {
					n.Tabs[i].Pinned = false
					toClose = append(toClose, target{n.ID, n.Tabs[i].ID})
				}
			}
			return
		}
		visit(n.First)
		visit(n.Second)
	}
	if s.RootPane != nil {
		visit(s.RootPane)
	}
	for _, tc := range toClose {
		s.CloseTabInPane(tc.paneID, tc.tabID)
	}
	s.pruneHistoryForPredicate(func(fp string) bool {
		return tabRelPathMatchesOrUnder(fp, targetNorm)
	})
	if tabRelPathMatchesOrUnder(s.CurrentDocRelPath, targetNorm) {
		s.CurrentDocRelPath = ""
		if cur := s.ActiveTab(); cur != nil && cur.Kind == TabFile && !tabRelPathMatchesOrUnder(cur.FilePath, targetNorm) {
			s.CurrentDocRelPath = cur.FilePath
		}
	}
	if tabRelPathMatchesOrUnder(s.SelectedTreePath, targetNorm) {
		s.SelectedTreePath = ""
	}
	s.EnsureTabs()
}

// CanBack reports whether navigating backwards in history is available.
func (s *Shell) CanBack() bool {
	return s != nil && s.HistoryIdx > 0 && s.HistoryIdx < len(s.History)
}

// CanForward reports whether navigating forwards in history is available.
func (s *Shell) CanForward() bool {
	return s != nil && s.HistoryIdx >= 0 && s.HistoryIdx+1 < len(s.History)
}

func (s *Shell) applyHistoryIndex(idx int) {
	if idx < 0 || idx >= len(s.History) {
		return
	}
	entry := s.History[idx]
	s.HistoryIdx = idx
	mode := entry.Mode
	if s.shouldForceMobileLabMode() && mode == ModeEdit {
		mode = ModeLab
	}
	if pane := findPaneWithTab(s.RootPane, entry.TabID); pane != nil {
		for i := range pane.Tabs {
			if pane.Tabs[i].ID == entry.TabID && pane.Tabs[i].Kind == TabFile {
				pane.Tabs[i].Mode = mode
			}
		}
		s.SwitchTabInPane(pane.ID, entry.TabID, false)
		return
	}
	if entry.FilePath != "" {
		s.OpenFileInPane(s.ActivePaneID, entry.FilePath, fileStem(entry.FilePath), mode, false)
	}
}

// GoBack steps backward through visited tabs and modes.
func (s *Shell) GoBack() {
	if s.CanBack() {
		s.applyHistoryIndex(s.HistoryIdx - 1)
	}
}

// GoForward steps forward through visited tabs and modes.
func (s *Shell) GoForward() {
	if s.CanForward() {
		s.applyHistoryIndex(s.HistoryIdx + 1)
	}
}

// ToggleRightDrawer opens or collapses the Right Companion Drawer.
func (s *Shell) ToggleRightDrawer() {
	s.RightOpen = !s.RightOpen
	if s.RightOpen {
		s.autoCollapseOppositeForNarrowDesktop(true)
	}
	s.Invalidate()
}

// SetRightDrawer opens the Right Companion Drawer on a specific tab
// (0 = 文档导览, 1 = 速算与计时, 3 = AsterNous AI, 4 = 模块详情, 5 = 插件侧边栏, 6 = 实时日程).
func (s *Shell) SetRightDrawer(open bool, toolTab int) {
	s.RightOpen = open
	if toolTab >= 0 && toolTab <= RightTabCalendar {
		s.RightTab = toolTab
	}
	if s.RightOpen {
		s.autoCollapseOppositeForNarrowDesktop(true)
	}
	s.Invalidate()
}

// ExportPersistState captures the pane tree and UI layout for `.asterlab/workspace.json`.
func (s *Shell) ExportPersistState() WorkspacePersistState {
	return WorkspacePersistState{
		RootPane:            s.RootPane,
		ActivePaneID:        s.ActivePaneID,
		LeftCollapsed:       !s.LeftExpanded(),
		RightOpen:           s.RightOpen,
		RightTab:            s.RightTab,
		ActiveRightPluginID: s.ActiveRightPluginID,
		CalendarMode:        s.CalendarMode,
	}
}

func findTabKindRec(n *PaneNode, kind TabKind) *WorkspaceTab {
	if n == nil {
		return nil
	}
	if n.isLeaf() {
		for i := range n.Tabs {
			if n.Tabs[i].Kind == kind {
				return &n.Tabs[i]
			}
		}
		return nil
	}
	if t := findTabKindRec(n.First, kind); t != nil {
		return t
	}
	return findTabKindRec(n.Second, kind)
}

func clearLegacyCalendarPinRec(n *PaneNode) {
	if n == nil {
		return
	}
	if n.isLeaf() {
		for i := range n.Tabs {
			if n.Tabs[i].Kind == TabCalendar {
				n.Tabs[i].Pinned = false
			}
		}
		return
	}
	clearLegacyCalendarPinRec(n.First)
	clearLegacyCalendarPinRec(n.Second)
}

func coerceTreeToLabMode(n *PaneNode) bool {
	if n == nil {
		return false
	}
	if n.isLeaf() {
		changed := false
		for i := range n.Tabs {
			if n.Tabs[i].Kind == TabFile && n.Tabs[i].Mode != ModeLab {
				n.Tabs[i].Mode = ModeLab
				changed = true
			}
		}
		return changed
	}
	l := coerceTreeToLabMode(n.First)
	r := coerceTreeToLabMode(n.Second)
	return l || r
}

// RestorePersistState restores a saved `.asterlab/workspace.json` safely,
// migrating legacy vaults by prepending pinned TabHome to the first leaf pane
// without changing restored ActiveTabID or split panes, repairing duplicate IDs,
// enforcing safe ModeLab on mobile devices for restored experiment documents,
// and advancing sequence counters. Returns true if any migration or repair occurred.
func (s *Shell) RestorePersistState(st WorkspacePersistState) bool {
	migratedHome := false
	if st.RootPane != nil {
		if findTabKindRec(st.RootPane, TabHome) == nil {
			clearLegacyCalendarPinRec(st.RootPane)
			migratedHome = true
		}
		s.RootPane = st.RootPane
		s.ActivePaneID = st.ActivePaneID
	}
	s.RightOpen = st.RightOpen
	s.ActiveRightPluginID = st.ActiveRightPluginID
	if st.RightTab >= 0 && st.RightTab <= RightTabCalendar {
		s.RightTab = st.RightTab
	}
	if s.RightTab == RightTabPlugin {
		if _, ok := s.activePluginSidebar(); !ok {
			s.RightTab = 0
			s.ActiveRightPluginID = ""
		}
	}
	if st.CalendarMode >= 0 && st.CalendarMode <= 2 {
		s.CalendarMode = st.CalendarMode
	}
	coercedMobile := false
	if s.PeekMobileLayout() && s.DefaultOpenMode != "edit" {
		coercedMobile = coerceTreeToLabMode(s.RootPane)
	}
	repaired := s.sanitizePaneTree()
	s.EnsureTabs()
	s.markTabScrollDirty(s.ActivePaneID)
	return repaired || migratedHome || coercedMobile
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func fileStem(relPath string) string {
	if relPath == "" {
		return ""
	}
	idx := strings.LastIndex(relPath, "/")
	base := relPath
	if idx >= 0 {
		base = relPath[idx+1:]
	}
	low := strings.ToLower(base)
	if strings.HasSuffix(low, ".md") {
		return base[:len(base)-len(".md")]
	}
	return base
}

// TabOverflowThreshold is the tab count above which desktop tab strips should show
// the overflow chevron dropdown button listing all open tabs.
const TabOverflowThreshold = 5

// ShouldShowTabOverflow reports whether pane has more than TabOverflowThreshold open tabs.
func ShouldShowTabOverflow(pane *PaneNode) bool {
	return pane != nil && pane.isLeaf() && len(pane.Tabs) > TabOverflowThreshold
}

// OverflowTabsList returns a shallow copy of all open tabs in pane for rendering the
// overflow chevron dropdown list.
func OverflowTabsList(pane *PaneNode) []WorkspaceTab {
	if pane == nil || !pane.isLeaf() || len(pane.Tabs) == 0 {
		return nil
	}
	out := make([]WorkspaceTab, len(pane.Tabs))
	copy(out, pane.Tabs)
	return out
}

func fmtTabTooltip(t WorkspaceTab) string {
	switch t.Kind {
	case TabHome:
		return "主页"
	case TabCalendar:
		return "实验日程 (Ctrl+1)"
	case TabPantry:
		return "储藏室"
	case TabWorkbench:
		return firstNonEmptyStr(t.Title, "工作台")
	case TabGallery:
		return "科研图库"
	case TabChat:
		return "AsterNous 对话 · " + firstNonEmptyStr(t.Title, "新对话")
	case TabExternalFile:
		if t.FilePath != "" {
			return "外部笔记 · " + t.FilePath
		}
		return firstNonEmptyStr(t.Title, "外部笔记")
	case TabFile:
		modeLabel := "编辑"
		switch t.Mode {
		case ModeLab:
			modeLabel = "实验模式"
		case ModeSource:
			modeLabel = "源码"
		case ModeReview:
			modeLabel = "回顾对照"
		case ModeManuscript:
			modeLabel = "手稿"
		}
		if t.FilePath != "" {
			return fmt.Sprintf("%s · %s", t.FilePath, modeLabel)
		}
		return t.Title
	default:
		return t.Title
	}
}

// splitPreservedFilenameExt splits name into (stem, ext) when name ends with a
// recognizable alphanumeric file extension (e.g. .csv, .png, .pdf, .md) while
// leaving scientific version/decimal strings (e.g. "v2.5", "p<0.05") intact.
func splitPreservedFilenameExt(name string) (stem, ext string, ok bool) {
	ext = filepath.Ext(name)
	if len(ext) < 2 || len(ext) > 8 || len(ext) >= len(name) {
		return name, "", false
	}
	hasLetter := false
	for i := 1; i < len(ext); i++ {
		ch := ext[i]
		isAlpha := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
		isDigit := ch >= '0' && ch <= '9'
		if !isAlpha && !isDigit {
			return name, "", false
		}
		if isAlpha {
			hasLetter = true
		}
	}
	if !hasLetter {
		return name, "", false
	}
	stem = name[:len(name)-len(ext)]
	if strings.TrimSpace(stem) == "" {
		return name, "", false
	}
	return stem, ext, true
}

// renderSinglePassFilename renders a single-line title or filename using one layout-level
// ellipsis pass (never pre-truncating with MiddleTruncate + Ellipsis, which caused "......").
// When preserveExt is true and name has a trailing file extension (.csv/.png/.md/...),
// the stem truncates with a single "…" while the extension stays pinned and identifiable.
func renderSinglePassFilename(name string, preserveExt bool, maxW float32, textAttrs ...style.Attr) ui.Element {
	if preserveExt && len([]rune(name)) > 16 {
		if stem, ext, ok := splitPreservedFilenameExt(name); ok {
			rowAttrs := []style.Attr{
				style.Align(style.Center),
				style.Gap(0),
				style.MinWidth(0),
				style.Shrink(1),
			}
			if maxW > 0 {
				rowAttrs = append(rowAttrs, style.MaxWidth(maxW))
			}
			stemAttrs := make([]style.Attr, 0, len(textAttrs)+4)
			stemAttrs = append(stemAttrs, textAttrs...)
			stemAttrs = append(stemAttrs, style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
			extAttrs := make([]style.Attr, 0, len(textAttrs)+2)
			extAttrs = append(extAttrs, textAttrs...)
			extAttrs = append(extAttrs, style.SingleLine(true), style.NoShrink(true))
			return ui.Row().Style(rowAttrs...).Children(func() {
				ui.Text(stem).Style(stemAttrs...)
				ui.Text(ext).Style(extAttrs...)
			})
		}
	}
	attrs := make([]style.Attr, 0, len(textAttrs)+5)
	attrs = append(attrs, textAttrs...)
	attrs = append(attrs, style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.Shrink(1))
	if maxW > 0 {
		attrs = append(attrs, style.MaxWidth(maxW))
	}
	return ui.Text(name).Style(attrs...)
}

