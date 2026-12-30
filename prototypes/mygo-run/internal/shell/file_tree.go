package shell

import (
	"strings"
	"sync"
	"time"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/nousadapter"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"
)

type folderDeleteState struct {
	open        bool
	relPath     string
	displayName string
}

var (
	folderDeleteMu     sync.Mutex
	folderDeleteStates = map[*Shell]*folderDeleteState{}
)

func getFolderDeleteState(s *Shell) *folderDeleteState {
	folderDeleteMu.Lock()
	defer folderDeleteMu.Unlock()
	st, ok := folderDeleteStates[s]
	if !ok {
		st = &folderDeleteState{}
		folderDeleteStates[s] = st
	}
	return st
}

func clearFolderDeleteState(s *Shell) {
	folderDeleteMu.Lock()
	defer folderDeleteMu.Unlock()
	delete(folderDeleteStates, s)
}

func (s *Shell) isPathSealed(relPath string) bool {
	if s == nil || s.IsDocumentSealed == nil {
		return false
	}
	norm := normalizeVaultRel(relPath)
	if norm == "" {
		return false
	}
	return s.IsDocumentSealed(norm)
}

func (s *Shell) treeNodeContainsSealed(node *vault.TreeNode) bool {
	if s == nil || s.IsDocumentSealed == nil || node == nil {
		return false
	}
	if !node.IsDir {
		return s.isPathSealed(node.RelPath)
	}
	for _, ch := range node.Children {
		if s.treeNodeContainsSealed(ch) {
			return true
		}
	}
	return false
}

func (s *Shell) requestDeleteFolder(relPath, displayName string) {
	if node := s.findTreeNodeByRelPath(relPath); node != nil && s.treeNodeContainsSealed(node) {
		s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "目录内含已电子签章封存文件，禁止删除"})
		s.Invalidate()
		return
	}
	st := getFolderDeleteState(s)
	st.relPath = relPath
	st.displayName = firstNonEmptyStr(displayName, relPath)
	st.open = true
	if s.pool != nil {
		s.pool.Bool("vault-delete-folder-open", &st.open).Set(true)
	}
	s.Invalidate()
}

func (s *Shell) cancelPendingDeleteFolder() {
	st := getFolderDeleteState(s)
	st.open = false
	if s.pool != nil {
		s.pool.Bool("vault-delete-folder-open", &st.open).Set(false)
	}
	clearFolderDeleteState(s)
	s.Invalidate()
}

func (s *Shell) confirmPendingDeleteFolder() {
	st := getFolderDeleteState(s)
	rel := st.relPath
	st.open = false
	if s.pool != nil {
		s.pool.Bool("vault-delete-folder-open", &st.open).Set(false)
	}
	clearFolderDeleteState(s)
	if rel != "" && s.OnVaultDelete != nil {
		if node := s.findTreeNodeByRelPath(rel); node != nil && s.treeNodeContainsSealed(node) {
			s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "目录内含已电子签章封存文件，禁止删除"})
			s.Invalidate()
			return
		}
		s.OnVaultDelete(rel)
	}
	s.Invalidate()
}

// effectiveTemplateFolder returns the normalized vault-relative template folder
// (defaulting to vault.TemplatesDirName = "templates").
func (s *Shell) effectiveTemplateFolder() string {
	raw := ""
	if s != nil {
		raw = s.TemplateFolder
	}
	norm := strings.Trim(strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/"), "/")
	if norm == "" || norm == "." {
		return vault.TemplatesDirName
	}
	return norm
}

func (s *Shell) isTemplateFolderRel(rel string) bool {
	norm := strings.Trim(strings.ReplaceAll(strings.TrimSpace(rel), "\\", "/"), "/")
	return norm != "" && norm == s.effectiveTemplateFolder()
}

func (s *Shell) isTemplateRelPath(rel string) bool {
	norm := strings.Trim(strings.ReplaceAll(strings.TrimSpace(rel), "\\", "/"), "/")
	tf := s.effectiveTemplateFolder()
	return norm == tf || strings.HasPrefix(norm, tf+"/")
}

// treeFolderDisplayName returns the localized label for system vault folders
// so both visible text and accessible button labels stay in Chinese.
func treeFolderDisplayName(node *vault.TreeNode) string {
	if node == nil {
		return ""
	}
	if node.IsSystem {
		switch strings.ToLower(node.Name) {
		case "templates":
			return "实验模板"
		case "assets":
			return "图片与附件"
		}
	}
	return node.Name
}

// isSyncConflictNode reports whether node is a raw sync conflict duplicate file
// that should stay hidden from the file tree (conflicts are resolved via modal dialog).
func isSyncConflictNode(node *vault.TreeNode) bool {
	return node != nil && !node.IsDir && strings.Contains(strings.ToLower(node.Name), ".sync-conflict-")
}

// isHiddenTreeNode enforces strict hiding of dotfiles, `.asterlab/`, `.asterphoto.json`,
// and sync conflict files in the left file tree.
func isHiddenTreeNode(node *vault.TreeNode) bool {
	if node == nil {
		return true
	}
	if isSyncConflictNode(node) {
		return true
	}
	return vault.IsHiddenVaultFileName(node.Name)
}

func effectiveNodeFileKind(node *vault.TreeNode) string {
	if node == nil {
		return ""
	}
	if node.FileKind != "" {
		return node.FileKind
	}
	if node.Entry != nil && node.Entry.FileKind != "" {
		return node.Entry.FileKind
	}
	if k := vault.ClassifyFileKind(node.RelPath); k != "" {
		return k
	}
	return vault.ClassifyFileKind(node.Name)
}

func iconForTreeNode(node *vault.TreeNode) *ui.SVG {
	if node == nil {
		return lucide.FileText()
	}
	entry := node.Entry
	kind := effectiveNodeFileKind(node)
	switch kind {
	case vault.FileKindData:
		return lucide.Table()
	case vault.FileKindImage:
		return lucide.Image()
	case vault.FileKindDoc:
		return lucide.FileText()
	default:
		if entry != nil && entry.IsTemplate {
			return lucide.FileText()
		}
		if entry != nil && (entry.HasSteps || strings.TrimSpace(entry.Date) != "") {
			return lucide.FlaskConical()
		}
		return lucide.FileText()
	}
}

func (s *Shell) iconForFilePath(relPath string) *ui.SVG {
	kind := vault.ClassifyFileKind(relPath)
	switch kind {
	case vault.FileKindData:
		return lucide.Table()
	case vault.FileKindImage:
		return lucide.Image()
	case vault.FileKindDoc:
		return lucide.FileText()
	}
	if s != nil {
		for i := range s.VaultFiles {
			if s.VaultFiles[i].RelPath == relPath {
				if s.VaultFiles[i].IsTemplate {
					return lucide.FileText()
				}
				if s.VaultFiles[i].HasSteps || strings.TrimSpace(s.VaultFiles[i].Date) != "" {
					return lucide.FlaskConical()
				}
				return lucide.FileText()
			}
		}
	}
	return lucide.FileText()
}

func (s *Shell) isPinnedNote(relPath string) bool {
	if s == nil {
		return false
	}
	norm := strings.Trim(strings.ReplaceAll(strings.TrimSpace(relPath), "\\", "/"), "/")
	if norm == "" {
		return false
	}
	for _, p := range s.PinnedNotes {
		if strings.Trim(strings.ReplaceAll(strings.TrimSpace(p), "\\", "/"), "/") == norm {
			return true
		}
	}
	return false
}

func (s *Shell) togglePinnedNote(relPath string) {
	if s == nil {
		return
	}
	norm := strings.Trim(strings.ReplaceAll(strings.TrimSpace(relPath), "\\", "/"), "/")
	if norm == "" {
		return
	}
	if s.OnTogglePinFile != nil {
		s.OnTogglePinFile(norm)
		return
	}
	// Standalone fallback for headless shell tests without host callback.
	kept := make([]string, 0, len(s.PinnedNotes))
	removed := false
	for _, p := range s.PinnedNotes {
		pn := strings.Trim(strings.ReplaceAll(strings.TrimSpace(p), "\\", "/"), "/")
		if pn == norm {
			removed = true
			continue
		}
		if pn != "" {
			kept = append(kept, pn)
		}
	}
	if !removed {
		kept = append(kept, norm)
	}
	s.PinnedNotes = kept
}

func (s *Shell) findTreeLeafNode(relPath string) *vault.TreeNode {
	node := s.findTreeNode(relPath)
	if node == nil || node.IsDir {
		return nil
	}
	return node
}

func (s *Shell) findTreeNode(relPath string) *vault.TreeNode {
	if s == nil || s.VaultTree == nil {
		return nil
	}
	norm := strings.Trim(strings.ReplaceAll(strings.TrimSpace(relPath), "\\", "/"), "/")
	if norm == "" {
		return nil
	}
	var walk func(nodes []*vault.TreeNode) *vault.TreeNode
	walk = func(nodes []*vault.TreeNode) *vault.TreeNode {
		for _, n := range nodes {
			if n == nil || isHiddenTreeNode(n) {
				continue
			}
			if strings.Trim(strings.ReplaceAll(strings.TrimSpace(n.RelPath), "\\", "/"), "/") == norm {
				return n
			}
			if n.IsDir {
				if found := walk(n.Children); found != nil {
					return found
				}
			}
		}
		return nil
	}
	return walk(s.VaultTree.Children)
}

func (s *Shell) selectedTreeFolder() string {
	sel := strings.Trim(strings.ReplaceAll(strings.TrimSpace(s.SelectedTreePath), "\\", "/"), "/")
	if sel == "" {
		return ""
	}
	var walk func(nodes []*vault.TreeNode) (found bool, folder string)
	walk = func(nodes []*vault.TreeNode) (bool, string) {
		for _, n := range nodes {
			if n == nil {
				continue
			}
			norm := strings.Trim(strings.ReplaceAll(strings.TrimSpace(n.RelPath), "\\", "/"), "/")
			if norm == sel {
				if n.IsDir {
					if n.IsSystem {
						return true, ""
					}
					return true, norm
				}
				if idx := strings.LastIndexByte(norm, '/'); idx >= 0 {
					parent := norm[:idx]
					first := strings.ToLower(strings.SplitN(parent, "/", 2)[0])
					if s.isTemplateRelPath(parent) || first == vault.AssetsDirName {
						return true, ""
					}
					return true, parent
				}
				return true, ""
			}
			if n.IsDir {
				if ok, dir := walk(n.Children); ok {
					return true, dir
				}
			}
		}
		return false, ""
	}
	if s.VaultTree != nil {
		if ok, dir := walk(s.VaultTree.Children); ok {
			return dir
		}
	}
	first := strings.ToLower(strings.SplitN(sel, "/", 2)[0])
	if s.isTemplateRelPath(sel) || first == vault.AssetsDirName {
		return ""
	}
	if vault.ClassifyFileKind(sel) != "" {
		if idx := strings.LastIndexByte(sel, '/'); idx >= 0 {
			return sel[:idx]
		}
		return ""
	}
	return sel
}

type fileDragPayload struct {
	RelPath string
	Title   string
	IsDir   bool
	Date    string
}

// RenderNavigation renders the left icon ribbon and vault file tree.
func (s *Shell) RenderNavigation() { s.navigation() }

// renderLeftRibbonAndTree draws the 40px Obsidian-style icon Ribbon on the far left
// alongside the Vault Project File Tree inside the left sidebar slot.
func (s *Shell) navigation() {
	s.withHost(func() {
		c := ui.Current()
		s.EnsureTabs()
		tok := peekTokens(c)
		var inset float32
		if !s.inSplitViewRoot && c != nil {
			if tb := c.TitleBar().Peek(); tb.Left > 0 {
				inset = max(tb.Bottom, tb.Height)
			}
		}

		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(inset, 0, 0, 0), style.Gap(0), style.Background(tok.RailBackground)).Children(func() {
			// 1. 40px Compact Ribbon Bar (quiet & borderless on desk canvas)
			s.renderRibbon(tok)
			// 2. Vault Project File Tree
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill), style.Background(tok.Surface)).Children(func() {
				s.renderFileTreePane(tok)
			})
		})
	})
}

func (s *Shell) renderRibbon(tok theme.Tokens) {
	activeTab := s.ActiveTab()
	homeActive := activeTab != nil && activeTab.Kind == TabHome
	calActive := activeTab != nil && activeTab.Kind == TabCalendar
	pantryActive := activeTab != nil && isWorkbenchTabKind(activeTab.Kind)
	galleryActive := activeTab != nil && activeTab.Kind == TabGallery

	renderRailItem := func(key string, icon *ui.SVG, label string, active bool, iconCol style.Color, onClick func()) {
		slot := ui.Box().Key("rail-slot-"+key).Style(style.Align(style.Center), style.Justify(style.Center))
		slot.Children(func() {
			if active {
				ui.Box().IgnoreInput(true).Style(
					style.Position(style.Absolute),
					style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.AccentSoftBg),
					theme.LiquidLens("rail-active-lens"),
				)
			}
			btn := components.IconButton(icon, label, components.ButtonGhost)
			btn.Style(style.TextColor(iconCol))
			btn.OnClick(onClick)
		})
	}

	ribbonW := float32(tok.Spacing32) + float32(tok.Spacing8)
	ui.Column().Style(style.Width(ribbonW), style.Height(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing4)), style.Gap(float32(tok.Spacing8)), style.Align(style.Center), style.Background(tok.RailBackground), style.NoShrink(true)).Children(func() {
		// Home Hub
		homeCol := tok.TextMuted
		if homeActive {
			homeCol = tok.Accent
		}
		renderRailItem("home", lucide.House(), "主页", homeActive, homeCol, func() {
			s.OpenHomeTab()
		})

		// Focus / open file tree (UI-19: never collapse sidebar when already showing file tree;
		// hiding the sidebar belongs strictly to the top-left collapse button / Ctrl+B).
		// Keep active view pill exclusive to the active tab destination (Home/Calendar/Pantry);
		// FolderTree shows a subtle icon tint when expanded instead of competing for the active pill.
		treeActive := s.LeftExpanded() && !homeActive && !calActive && !pantryActive && !galleryActive
		treeCol := tok.TextMuted
		if treeActive {
			treeCol = tok.Accent
		} else if s.LeftExpanded() {
			treeCol = tok.Text
		}
		renderRailItem("tree", lucide.FolderTree(), "实验文件树", treeActive, treeCol, func() {
			if !s.LeftExpanded() {
				s.SetLeftExpanded(true)
				return
			}
			if cur := s.ActiveTab(); cur != nil && cur.Kind == TabFile {
				return
			}
			if pane := s.ActivePane(); pane != nil {
				for _, t := range pane.Tabs {
					if t.Kind == TabFile {
						s.SwitchTabInPane(pane.ID, t.ID, true)
						return
					}
				}
			}
			s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "请先新建或打开一份实验笔记"})
			s.Invalidate()
		})

		// Calendar Home
		calCol := tok.TextMuted
		if calActive {
			calCol = tok.Accent
		}
		renderRailItem("cal", lucide.CalendarDays(), "实验日程 (Ctrl+1)", calActive, calCol, func() {
			s.OpenCalendarTab()
		})

		// Storage Pantry
		pantryCol := tok.TextMuted
		if pantryActive {
			pantryCol = tok.Accent
		}
		renderRailItem("pantry", lucide.Package(), "储藏室", pantryActive, pantryCol, func() {
			s.OpenPantryTab()
		})

		// Lab Gallery (monochrome ribbon entry matching rail spec)
		galleryCol := tok.TextMuted
		if galleryActive {
			galleryCol = tok.Accent
		}
		renderRailItem("gallery", lucide.Images(), "科研图库", galleryActive, galleryCol, func() {
			if s.PeekMobileLayout() && s.OnOpenLabGallery != nil {
				s.OnOpenLabGallery()
				return
			}
			s.OpenGalleryTab()
		})

		// Quick Switcher (Ctrl+O)
		renderRailItem("search", lucide.Search(), "快速跳转 (Ctrl+O)", false, tok.TextMuted, func() {
			s.openPalette("")
		})

		ui.Spacer()

		// Vault Settings
		setCol := tok.TextMuted
		if s.VaultSettingsOpen {
			setCol = tok.Accent
		}
		renderRailItem("settings", lucide.Settings(), "设置 (Ctrl+,)", s.VaultSettingsOpen, setCol, func() {
			s.VaultSettingsOpen = true
			s.Invalidate()
		})
	})
}

func (s *Shell) renderFileTreePane(tok theme.Tokens) {
	// Clean desktop header toolbar with proportional standard icons
	ui.Row().Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing32)), style.Padding(0, float32(tok.Spacing8)), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Text("实验库").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted),
			style.SingleLine(true), style.NoShrink(true))
		ui.Spacer()
		components.IconButton(lucide.FilePlus(), "新建笔记 (Ctrl+N)", components.ButtonGhost).OnClick(func() {
			if !s.allowAction("new-note", 350*time.Millisecond) {
				return
			}
			s.triggerVaultNewFile(s.selectedTreeFolder())
		})
		components.IconButton(lucide.FolderPlus(), "新建项目文件夹", components.ButtonGhost).OnClick(func() {
			if !s.allowAction("new-folder", 350*time.Millisecond) {
				return
			}
			s.startNewFolderPrompt("")
		})
		components.IconButton(lucide.RefreshCw(), "刷新文件树", components.ButtonGhost).Key("tree-refresh-btn").OnClick(func() {
			if s.OnRefreshVault != nil {
				s.OnRefreshVault()
			}
			s.SyncTabsWithVaultFiles()
			s.Invalidate()
		})
		collapseIcon, collapseLabel := s.collapseAllFolderButtonMeta(true)
		components.IconButton(collapseIcon, collapseLabel, components.ButtonGhost).OnClick(func() {
			s.toggleAllVaultFolders()
			s.Invalidate()
		})
	})

	// Compact single-line quick filter box (filename / Pinyin / #tag / ext:csv).
	// Keep filter updates strictly reactive (never calling s.Invalidate()) so the
	// TextBox stays mounted across IME composition and zero Untracked warnings fire.
	filterSig := s.signalPool().String("tree-filter-query", &s.TreeFilterQuery)
	ui.Watch(filterSig.Get, func(cur, _ string) {
		s.TreeFilterQuery = cur
	})
	ui.Row().Key("tree-filter-row").Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
		style.Align(style.Center),
		style.Gap(float32(tok.Spacing4)),
	).Children(func() {
		tb := components.TextBox(filterSig, components.TextBoxOptions{
			Placeholder: "筛选文件 · 拼音 · ext:csv",
		})
		tb.Key("tree-filter-input").Style(style.Grow(1), style.MinWidth(0))
		ui.Show(func() bool { return strings.TrimSpace(filterSig.Get()) != "" }, func() {
			components.IconButton(lucide.X(), "清除筛选", components.ButtonGhost).Key("tree-filter-clear").Style(style.NoShrink(true)).OnClick(func() {
				s.TreeFilterQuery = ""
				s.TagsCapsule.ActiveTag = ""
				s.TagsCapsule.bumpRev()
				filterSig.Set("")
			})
		})
	})

	if len(s.VaultTagsByPath) > 0 {
		ui.Column().Key("tree-tags-capsule-row").Style(
			style.Width(style.Fill),
			style.Padding(0, float32(tok.Spacing8), float32(tok.Spacing4), float32(tok.Spacing8)),
			style.Align(style.Start),
			style.Gap(float32(tok.Spacing4)),
		).Children(func() {
			s.RenderTagsCapsule(tok, &s.TagsCapsule, func(tag string) {
				if tag == "" {
					s.TreeFilterQuery = ""
					filterSig.Set("")
					return
				}
				q := "#" + tag
				s.TreeFilterQuery = q
				filterSig.Set(q)
			})
		})
	}

	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
	s.renderFileTreeScrollBody(tok)
	s.renderVaultSwitcherFooter(tok)
}

// defaultFolderOpen reports whether a directory should start expanded on first view.
// Top-level project folders start expanded; assets/ and project data/ subfolders
// (matching IsDataDir or default "data") start collapsed so multi-project vaults stay scannable.
func defaultFolderOpen(node *vault.TreeNode) bool {
	if node == nil {
		return false
	}
	if node.Name == vault.AssetsDirName || node.IsDataDir {
		return false
	}
	if strings.Contains(node.RelPath, "/") && strings.EqualFold(node.Name, vault.DefaultDataDir) {
		return false
	}
	return true
}

func (s *Shell) collectVaultFolderNodes() []*vault.TreeNode {
	var out []*vault.TreeNode
	var walk func(nodes []*vault.TreeNode)
	walk = func(nodes []*vault.TreeNode) {
		for _, n := range nodes {
			if n == nil || !n.IsDir {
				continue
			}
			if s.HideAssetsInTree && n.Name == vault.AssetsDirName {
				continue
			}
			out = append(out, n)
			walk(n.Children)
		}
	}
	if s.VaultTree != nil {
		walk(s.VaultTree.Children)
	}
	return out
}

func (s *Shell) anyVaultFolderOpen() bool {
	if s.folderOpen == nil {
		s.folderOpen = map[string]bool{}
	}
	nodes := s.collectVaultFolderNodes()
	if len(nodes) == 0 {
		for _, open := range s.folderOpen {
			if open {
				return true
			}
		}
		return false
	}
	for _, n := range nodes {
		open, seen := s.folderOpen[n.RelPath]
		if !seen {
			open = defaultFolderOpen(n)
		}
		if open {
			return true
		}
	}
	return false
}

func (s *Shell) collapseAllFolderButtonMeta(desktop bool) (*ui.SVG, string) {
	if s.anyVaultFolderOpen() {
		if desktop {
			return lucide.ChevronsDownUp(), "折叠全部文件夹"
		}
		return lucide.ChevronsDownUp(), "折叠全部"
	}
	if desktop {
		return lucide.ChevronsUpDown(), "展开全部文件夹"
	}
	return lucide.ChevronsUpDown(), "展开全部"
}

func (s *Shell) toggleAllVaultFolders() {
	if s.folderOpen == nil {
		s.folderOpen = map[string]bool{}
	}
	nextOpen := !s.anyVaultFolderOpen()
	for k := range s.folderOpen {
		s.folderOpen[k] = nextOpen
	}
	for _, n := range s.collectVaultFolderNodes() {
		s.folderOpen[n.RelPath] = nextOpen
	}
}

func (s *Shell) openTreeLeafNode(node *vault.TreeNode, displayName string) {
	if node == nil {
		return
	}
	s.SelectedTreePath = node.RelPath
	kind := effectiveNodeFileKind(node)
	switch kind {
	case vault.FileKindImage:
		if s.OnOpenImageFile != nil {
			s.OnOpenImageFile(node.RelPath)
		} else if node.AbsPath != "" {
			_ = s.OpenNousMediaLightbox(node.AbsPath)
		} else if s.OnRevealInExplorer != nil {
			s.OnRevealInExplorer(node.RelPath)
		}
	case vault.FileKindData, vault.FileKindDoc:
		s.OpenFileInPane(s.ActivePaneID, node.RelPath, displayName, s.DefaultFileOpenMode(), false)
	default:
		title := displayName
		if node.Entry != nil && strings.TrimSpace(node.Entry.Title) != "" {
			title = node.Entry.Title
		}
		if s.PeekMobileLayout() {
			s.openFileFromMobileSurface(node.RelPath, title)
		} else {
			s.OpenFileInPane(s.ActivePaneID, node.RelPath, title, s.DefaultFileOpenMode(), false)
		}
	}
}

func (s *Shell) renderPinnedNotesSection(tok theme.Tokens, query string) {
	if len(s.PinnedNotes) == 0 {
		return
	}
	type pinnedRow struct {
		rel   string
		title string
		node  *vault.TreeNode
	}
	var rows []pinnedRow
	seen := map[string]bool{}
	trimmedQuery := strings.TrimSpace(query)
	for _, rawRel := range s.PinnedNotes {
		rel := strings.Trim(strings.ReplaceAll(strings.TrimSpace(rawRel), "\\", "/"), "/")
		if rel == "" || seen[rel] {
			continue
		}
		node := s.findTreeNode(rel)
		if node == nil {
			continue
		}
		if trimmedQuery != "" {
			if node.IsDir {
				if !matchesTreeFolderName(node, trimmedQuery) && !s.treeNodeHasFilterMatch(node, trimmedQuery) {
					continue
				}
			} else if !MatchesTreeFilter(node, trimmedQuery, s.tagsForRelPath(rel)) {
				continue
			}
		}
		seen[rel] = true
		disp := node.Name
		if node.IsDir {
			disp = treeFolderDisplayName(node)
		} else if node.Entry != nil && !node.Entry.IsAsset && !node.Entry.IsTemplate {
			if t := strings.TrimSpace(node.Entry.Title); t != "" {
				disp = t
			}
		}
		rows = append(rows, pinnedRow{rel: rel, title: disp, node: node})
	}
	if len(rows) == 0 {
		return
	}
	activeTab := s.ActiveTab()
	ui.Column().Key("tree-pinned-section").Style(
		style.Width(style.Fill),
		style.Gap(float32(tok.Spacing4)*0.5),
		style.Padding(float32(tok.Spacing4), 0),
	).Children(func() {
		ui.Row().Style(
			style.Width(style.Fill),
			style.Padding(0, float32(tok.Spacing8)),
			style.Align(style.Center),
			style.Gap(float32(tok.Spacing4)),
		).Children(func() {
			ui.Icon(lucide.Pin()).Style(
				style.Width(float32(tok.IconSm)),
				style.Height(float32(tok.IconSm)),
				style.TextColor(tok.TextMuted),
				style.NoShrink(true),
			)
			ui.Text("置顶 / 常用").Style(
				style.FontSize(float32(tok.TextMeta)),
				style.FontWeight(style.Semibold),
				style.TextColor(tok.TextMuted),
				style.SingleLine(true),
			)
		})
		for _, pr := range rows {
			pr := pr
			selected := s.isTreeRowSelected(pr.rel, pr.node.IsDir, activeTab)
			bg := style.Transparent
			if selected {
				bg = tok.SelectedRow
			}
			row := ui.ButtonBase().Key("tree-pin:"+pr.rel).Label(pr.title).Style(
				style.Width(style.Fill),
				style.MinWidth(0),
				style.Height(float32(tok.RowHeight)),
				style.Justify(style.Start),
				style.Radius(float32(tok.ControlRadius)),
				style.Padding(0, float32(tok.Spacing8)),
				style.Background(bg),
				style.When(!selected, style.Hover(style.Background(tok.GhostHover))),
			).AccessSelected(selected)
			theme.ApplyTactilePress(row)
			row.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					icoCol := tok.TextMuted
					if selected {
						icoCol = tok.Text
					}
					var ico *ui.SVG
					if pr.node.IsDir {
						ico = lucide.Folder()
						if s.isTemplateFolderRel(pr.rel) {
							ico = lucide.BookOpen()
						} else if pr.node.IsDataDir {
							ico = lucide.Database()
						}
					} else {
						ico = iconForTreeNode(pr.node)
					}
					ui.Icon(ico).Style(
						style.Width(float32(tok.IconMd)),
						style.Height(float32(tok.IconMd)),
						style.TextColor(icoCol),
						style.NoShrink(true),
					)
					ui.Text(pr.title).Style(
						style.FontSize(float32(tok.TextData)),
						style.TextColor(tok.Text),
						style.SingleLine(true),
						style.Ellipsis("…"),
						style.Grow(1),
						style.MinWidth(0),
					).TooltipTruncated()
				})
			})
			row.OnClick(func() {
				if pr.node.IsDir {
					s.SelectAndExpandFolder(pr.rel)
				} else {
					s.openTreeLeafNode(pr.node, pr.title)
				}
				s.Invalidate()
			})
			kit.ContextMenu(row, tok, func(m *kit.Menu) {
				if pr.node.IsDir {
					m.Item("展开并定位").OnClick(func() {
						s.SelectAndExpandFolder(pr.rel)
						s.Invalidate()
					})
				} else {
					m.Item("打开").OnClick(func() {
						s.openTreeLeafNode(pr.node, pr.title)
						s.Invalidate()
					})
				}
				m.Item("取消置顶").OnClick(func() {
					s.togglePinnedNote(pr.rel)
					s.Invalidate()
				})
			})
		}
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
	})
}

func normalizeVaultRel(p string) string {
	return strings.Trim(strings.ReplaceAll(strings.TrimSpace(p), "\\", "/"), "/")
}

func parentVaultFolder(rel string) string {
	norm := normalizeVaultRel(rel)
	if norm == "" {
		return ""
	}
	idx := strings.LastIndexByte(norm, '/')
	if idx < 0 {
		return ""
	}
	return norm[:idx]
}

func canDropVaultItem(dragged fileDragPayload, targetFolder string) bool {
	src := normalizeVaultRel(dragged.RelPath)
	dst := normalizeVaultRel(targetFolder)
	if src == "" || src == dst {
		return false
	}
	if dragged.IsDir && dst != "" && strings.HasPrefix(dst, src+"/") {
		return false
	}
	if parentVaultFolder(src) == dst {
		return false
	}
	return true
}

func (s *Shell) visibleTreeNodes(filterQuery string) []*vault.TreeNode {
	if s.VaultTree == nil {
		return nil
	}
	q := strings.TrimSpace(filterQuery)
	var out []*vault.TreeNode
	var walk func(nodes []*vault.TreeNode)
	walk = func(nodes []*vault.TreeNode) {
		for _, node := range nodes {
			if node == nil || isHiddenTreeNode(node) {
				continue
			}
			if q != "" && !s.treeNodeHasFilterMatch(node, q) {
				continue
			}
			out = append(out, node)
			if node.IsDir {
				open := q != ""
				if !open {
					if v, seen := s.folderOpen[node.RelPath]; seen {
						open = v
					} else {
						open = defaultFolderOpen(node)
					}
				}
				if open {
					walk(node.Children)
				}
			}
		}
	}
	walk(s.VaultTree.Children)
	return out
}

func (s *Shell) stepTreeSelection(delta int, filterQuery string) bool {
	if s.renamingRelPath != "" {
		return false
	}
	nodes := s.visibleTreeNodes(filterQuery)
	if len(nodes) == 0 {
		return false
	}
	cur := -1
	for i, n := range nodes {
		if n.RelPath == s.SelectedTreePath {
			cur = i
			break
		}
	}
	var next int
	if cur < 0 {
		if delta >= 0 {
			next = 0
		} else {
			next = len(nodes) - 1
		}
	} else {
		next = cur + delta
		if next < 0 {
			next = 0
		}
		if next >= len(nodes) {
			next = len(nodes) - 1
		}
	}
	s.SelectedTreePath = nodes[next].RelPath
	s.Invalidate()
	return true
}

func (s *Shell) activateSelectedTreeNode(filterQuery string) bool {
	if s.renamingRelPath != "" {
		return false
	}
	nodes := s.visibleTreeNodes(filterQuery)
	for _, node := range nodes {
		if node.RelPath != s.SelectedTreePath {
			continue
		}
		if node.IsDir {
			if s.folderOpen == nil {
				s.folderOpen = map[string]bool{}
			}
			open, seen := s.folderOpen[node.RelPath]
			if !seen {
				open = defaultFolderOpen(node)
			}
			s.folderOpen[node.RelPath] = !open
			s.Invalidate()
			return true
		}
		disp := node.Name
		if node.Entry != nil && !node.Entry.IsAsset && !node.Entry.IsTemplate {
			if t := strings.TrimSpace(node.Entry.Title); t != "" {
				disp = t
			}
		}
		s.openTreeLeafNode(node, disp)
		s.Invalidate()
		return true
	}
	return false
}

func (s *Shell) renderFileTreeScrollBody(tok theme.Tokens) {
	if s.folderOpen == nil {
		s.folderOpen = map[string]bool{}
	}
	filterSig := s.signalPool().String("tree-filter-query", &s.TreeFilterQuery)

	dragOver := ui.NewSignal(false)
	scrollWrap := ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))
	var scrollArea ui.Element
	scrollWrap.Children(func() {
		scrollArea = ui.ScrollView().Style(
			style.Width(style.Fill), style.Height(style.Fill),
			style.BorderWidth(func() float32 {
				if dragOver.Get() {
					return 1
				}
				return 0
			}),
			style.BorderColor(tok.Accent),
		)
		scrollArea.Children(func() {
			ui.DynamicOn(filterSig.Get, func(rawQ string) {
				filterQuery := strings.TrimSpace(rawQ)
				ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4)), style.Gap(float32(tok.Spacing4))).Children(func() {
					if s.VaultTree == nil || len(s.VaultTree.Children) == 0 {
						ui.Column().Style(
							style.Width(style.Fill),
							style.Padding(float32(tok.Spacing12), float32(tok.Spacing8)),
							style.Align(style.Start),
							style.Gap(float32(tok.Spacing8)),
						).Children(func() {
							ui.Text("暂无实验文件").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							btn := ui.ButtonBase().Key("tree-empty-new-exp").Label("新建笔记").Style(
								style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
								style.Radius(float32(tok.ControlRadius)),
								style.Background(tok.Elevated),
								style.BorderWidth(1),
								style.BorderColor(tok.BorderSubtle),
								style.Hover(style.Background(tok.GhostHover)),
							)
							theme.ApplyTactilePress(btn)
							btn.Children(func() {
								ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
									ui.Icon(lucide.Plus()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
									ui.Text("新建笔记").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Medium), style.TextColor(tok.Text))
								})
							})
							btn.OnClick(func() {
								if !s.allowAction("new-note", 350*time.Millisecond) {
									return
								}
								s.triggerVaultNewFile("")
								s.Invalidate()
							})
						})
						return
					}

					s.renderPinnedNotesSection(tok, filterQuery)

					matchedAny := false
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
						for _, node := range s.VaultTree.Children {
							if filterQuery != "" && !s.treeNodeHasFilterMatch(node, filterQuery) {
								continue
							}
							matchedAny = true
							s.renderTreeNode(tok, node, 0)
						}
					})
					if filterQuery != "" && !matchedAny {
						ui.Box().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing8))).Children(func() {
							ui.Text("未找到匹配文件").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						})
					}
				})
			})
		})
		theme.ApplyScrollEdgeGlass(
			ui.Box().IgnoreInput(true).Style(
				style.Position(style.Absolute),
				style.Top(0), style.Left(0), style.Right(0),
				style.Height(float32(tok.Spacing16)),
			),
			tok, theme.ScrollEdgeTopSoft,
		)
	})

	scrollArea.OnShortcut(0, ui.KeyDown, func() {
		s.stepTreeSelection(1, strings.TrimSpace(filterSig.Peek()))
	})
	scrollArea.OnShortcut(0, ui.KeyUp, func() {
		s.stepTreeSelection(-1, strings.TrimSpace(filterSig.Peek()))
	})
	scrollArea.OnShortcut(0, ui.KeyEnter, func() {
		s.activateSelectedTreeNode(strings.TrimSpace(filterSig.Peek()))
	})

	// Drop onto empty root tree area moves item to Vault root ""
	scrollArea.OnDragOver(func(dragged fileDragPayload, over bool) {
		dragOver.Set(over && !s.isPathSealed(dragged.RelPath) && canDropVaultItem(dragged, ""))
	})
	scrollArea.OnDrop(func(dragged fileDragPayload, _ ui.Point) {
		dragOver.Set(false)
		if s.isPathSealed(dragged.RelPath) {
			s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "已电子签章封存，禁止移动"})
			s.Invalidate()
			return
		}
		if canDropVaultItem(dragged, "") && s.OnVaultMove != nil {
			s.OnVaultMove(dragged.RelPath, "")
			s.Invalidate()
		}
	})

	// Context menu on file tree background
	kit.ContextMenu(scrollArea, tok, func(m *kit.Menu) {
		m.Item("新建笔记").Shortcut("Ctrl+N").OnClick(func() {
			s.triggerVaultNewFile("")
			s.Invalidate()
		})
		m.Item("从模板新建…").OnClick(func() {
			if s.OnOpenTemplatePicker != nil {
				s.OnOpenTemplatePicker(s.ensureSelectedDate())
				s.Invalidate()
			}
		})
		m.Item("新建项目文件夹").OnClick(func() {
			s.startNewFolderPrompt("")
			s.Invalidate()
		})
		m.Separator()
		m.Item("刷新文件树").OnClick(func() {
			if s.OnRefreshVault != nil {
				s.OnRefreshVault()
			}
			s.SyncTabsWithVaultFiles()
			s.Invalidate()
		})
		m.Item("在资源管理器中显示").Disabled(s.OnRevealInExplorer == nil).OnClick(func() {
			if s.OnRevealInExplorer != nil {
				s.OnRevealInExplorer("")
			}
		})
	})
}

func renderTreeIndentGuides(tok theme.Tokens, depth int) {
	for d := 0; d < depth; d++ {
		ui.Row().Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.RowHeight)), style.Align(style.Center)).Children(func() {
			ui.Box().Style(style.Width(float32(tok.Spacing8)), style.Height(1))
			ui.Box().Style(style.Width(1), style.Height(style.Fill), style.Background(tok.HairlineDivider))
		})
	}
}

func (s *Shell) renderTreeNode(tok theme.Tokens, node *vault.TreeNode, depth int) {
	if node == nil || isHiddenTreeNode(node) {
		return
	}
	filterQuery := strings.TrimSpace(s.signalPool().String("tree-filter-query", &s.TreeFilterQuery).Peek())
	if filterQuery != "" && !s.treeNodeHasFilterMatch(node, filterQuery) {
		return
	}
	if node.IsDir {
		if _, seen := s.folderOpen[node.RelPath]; !seen {
			// Project folders start expanded; assets/ and data/ subfolders start collapsed.
			s.folderOpen[node.RelPath] = defaultFolderOpen(node)
		}
		open := s.folderOpen[node.RelPath]
		if filterQuery != "" {
			open = true
		}
		selected := s.SelectedTreePath == node.RelPath

		// Inline F2 rename mode for folder
		if s.renamingRelPath == node.RelPath {
			s.renderInlineTreeRename(tok, node.RelPath, node.Name)
			return
		}

		icon := lucide.Folder()
		if open {
			icon = lucide.FolderOpen()
		}
		isTplDir := s.isTemplateFolderRel(node.RelPath)
		if isTplDir {
			icon = lucide.BookOpen()
		} else if node.Name == vault.AssetsDirName {
			icon = lucide.Paperclip()
		} else if node.IsDataDir {
			icon = lucide.Database()
		}

		dispName := treeFolderDisplayName(node)
		targetBg := style.Transparent
		if selected {
			targetBg = tok.SelectedRow
		}
		dragOver := ui.NewSignal(false)
		row := ui.ButtonBase().Key("tree-dir:"+node.RelPath).Label(dispName).
			Style(
				style.Width(style.Fill), style.MinWidth(0), style.Height(float32(tok.RowHeight)),
				style.Justify(style.Start), style.Radius(float32(tok.ControlRadius)),
				style.Padding(0, float32(tok.Spacing8), 0, float32(tok.Spacing4)),
				style.TextColor(tok.Text),
				style.Background(targetBg),
				style.When(!selected, style.Hover(style.Background(tok.GhostHover))),
				style.BorderWidth(func() float32 {
					if dragOver.Get() {
						return 1
					}
					return 0
				}),
				style.BorderColor(tok.Accent),
				theme.LiquidSurfaceTransition(),
			).
			AccessSelected(selected)
		theme.ApplyTactilePress(row)
		row.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				renderTreeIndentGuides(tok, depth)
				chev := lucide.ChevronRight()
				if open {
					chev = lucide.ChevronDown()
				}
				ui.Box().Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
					ui.Icon(chev).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
				})
				icoCol := tok.TextMuted
				if selected {
					icoCol = tok.Text
				}
				ui.Icon(icon).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(icoCol)).ContentTransition(theme.IconMorph())
				folderWeight := style.Medium
				if selected {
					folderWeight = style.Semibold
				}
				ui.Text(dispName).Style(
					style.FontSize(float32(tok.TextData)), style.FontWeight(folderWeight), style.TextColor(tok.Text),
					style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0),
				).TooltipTruncated()
				if isTplDir && !strings.EqualFold(dispName, "实验模板") {
					ui.Text("模板").Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.NoShrink(true),
						style.SingleLine(true),
					)
				}
			})
		})
		row.OnClick(func() {
			s.SelectedTreePath = node.RelPath
			s.folderOpen[node.RelPath] = !s.folderOpen[node.RelPath]
			s.Invalidate()
		})
		row.OnKey(func(ev ui.KeyEvent) bool {
			if ev.Mods != 0 {
				return false
			}
			switch ev.Key {
			case ui.KeyDown:
				return s.stepTreeSelection(1, filterQuery)
			case ui.KeyUp:
				return s.stepTreeSelection(-1, filterQuery)
			case ui.KeyEnter:
				return s.activateSelectedTreeNode(filterQuery)
			}
			return false
		})
		dirHasSealed := s.treeNodeContainsSealed(node)
		row.OnShortcut(0, ui.KeyF2, func() {
			if s.SelectedTreePath == node.RelPath && !node.IsSystem {
				if dirHasSealed {
					s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "目录内含已电子签章封存文件，禁止重命名"})
					s.Invalidate()
					return
				}
				s.renamingRelPath = node.RelPath
				s.renameDraft = node.Name
				s.renameSelectedRel = ""
				s.Invalidate()
			}
		})
		row.OnShortcut(0, ui.KeyDelete, func() {
			if s.SelectedTreePath == node.RelPath && !node.IsSystem && s.OnVaultDelete != nil {
				if dirHasSealed {
					s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "目录内含已电子签章封存文件，禁止删除"})
					s.Invalidate()
					return
				}
				s.requestDeleteFolder(node.RelPath, dispName)
			}
		})

		// Drop a dragged file/folder into this folder to move it (forbid dropping into self or own descendant)
		row.OnDragOver(func(dragged fileDragPayload, over bool) {
			dragOver.Set(over && !s.isPathSealed(dragged.RelPath) && canDropVaultItem(dragged, node.RelPath))
		})
		row.OnDrop(func(dragged fileDragPayload, _ ui.Point) {
			dragOver.Set(false)
			if s.isPathSealed(dragged.RelPath) {
				s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "已电子签章封存，禁止移动"})
				s.Invalidate()
				return
			}
			if canDropVaultItem(dragged, node.RelPath) && s.OnVaultMove != nil {
				s.OnVaultMove(dragged.RelPath, node.RelPath)
				s.Invalidate()
			}
		})
		if !node.IsSystem && !dirHasSealed {
			row.Drag(fileDragPayload{RelPath: node.RelPath, Title: node.Name, IsDir: true})
		}

		kit.ContextMenu(row, tok, func(m *kit.Menu) {
			m.Item("在此文件夹新建笔记").OnClick(func() {
				s.triggerVaultNewFile(node.RelPath)
				s.Invalidate()
			})
			m.Item("从模板新建…").OnClick(func() {
				s.CreateTargetFolder = node.RelPath
				if s.OnOpenTemplatePicker != nil {
					s.OnOpenTemplatePicker(s.ensureSelectedDate())
				}
				s.Invalidate()
			})
			// UI-10: Obsidian-style per-folder default template binding
			if !node.IsSystem && s.OnSetFolderTemplate != nil {
				m.Submenu("绑定文件夹默认模板", func(sub *kit.Menu) {
					bound := ""
					if s.FolderTemplates != nil {
						bound = s.FolderTemplates[node.RelPath]
					}
					if bound != "" {
						sub.Item("清除默认模板（新建为空白）").OnClick(func() {
							s.OnSetFolderTemplate(node.RelPath, "")
							s.Invalidate()
						})
						sub.Separator()
					}
					foundTpl := false
					for _, f := range s.VaultFiles {
						if !f.IsTemplate {
							continue
						}
						foundTpl = true
						fRel := f.RelPath
						lbl := f.Title
						if lbl == "" {
							lbl = f.Name
						}
						if bound == fRel {
							lbl = "✓ " + lbl
						}
						sub.Item(lbl).OnClick(func() {
							s.OnSetFolderTemplate(node.RelPath, fRel)
							s.Invalidate()
						})
					}
					if !foundTpl {
						sub.Item("（在 " + s.effectiveTemplateFolder() + "/ 放入 .md 即可选用）").Disabled(true)
					}
				})
			}
			m.Item("新建子文件夹").OnClick(func() {
				s.startNewFolderPrompt(node.RelPath)
				s.Invalidate()
			})
			if !node.IsSystem {
				m.Item("发给 AsterNous 分析").OnClick(func() {
					s.triggerSendHandoffToNous(nousadapter.NousHandoffDir, node.RelPath, "", "file_tree")
				})
			}
			if node.Name != vault.AssetsDirName {
				if s.isPinnedNote(node.RelPath) {
					m.Item("取消置顶").OnClick(func() {
						s.togglePinnedNote(node.RelPath)
						s.Invalidate()
					})
				} else {
					m.Item("置顶到顶部").OnClick(func() {
						s.togglePinnedNote(node.RelPath)
						s.Invalidate()
					})
				}
				if pinned, ok := s.findHomePin(vault.PinKindFolder, node.RelPath); ok {
					pinID := pinned.ID
					m.Item("取消固定主页").OnClick(func() {
						if s.OnRemoveHomePin != nil {
							s.OnRemoveHomePin(pinID)
							s.Invalidate()
						}
					})
				} else if s.OnPinToHome != nil {
					m.Item("固定到主页").OnClick(func() {
						s.OnPinToHome(vault.PinKindFolder, node.RelPath, "", node.Name)
						s.Invalidate()
					})
				}
			}
			m.Separator()
			m.Item("重命名").Shortcut("F2").Disabled(node.IsSystem || dirHasSealed).OnClick(func() {
				if dirHasSealed {
					return
				}
				s.renamingRelPath = node.RelPath
				s.renameDraft = node.Name
				s.Invalidate()
			})
			m.Item("在资源管理器中显示").Disabled(s.OnRevealInExplorer == nil).OnClick(func() {
				if s.OnRevealInExplorer != nil {
					s.OnRevealInExplorer(node.RelPath)
				}
			})
			m.Item("删除").Shortcut("Del").Danger().Disabled(node.IsSystem || dirHasSealed || s.OnVaultDelete == nil).OnClick(func() {
				if !node.IsSystem && !dirHasSealed && s.OnVaultDelete != nil {
					s.requestDeleteFolder(node.RelPath, dispName)
				}
			})
		})
		if open && len(node.Children) > 0 {
			ui.Column().Key("tree-dir-body:"+node.RelPath).Style(
				style.Width(style.Fill), style.Gap(float32(tok.Spacing4)*0.25),
				theme.AccordionTransition(),
			).Children(func() {
				for _, ch := range node.Children {
					s.renderTreeNode(tok, ch, depth+1)
				}
			})
		}
		return
	}

	// File leaf node
	if s.renamingRelPath == node.RelPath {
		s.renderInlineTreeRename(tok, node.RelPath, node.Name)
		return
	}

	entry := node.Entry
	fileKind := effectiveNodeFileKind(node)
	isNote := fileKind == vault.FileKindNote
	isTemplate := entry != nil && entry.IsTemplate
	isAsset := !isNote || (entry != nil && entry.IsAsset)
	displayName := node.Name
	if entry != nil && !isAsset && !isTemplate {
		if t := strings.TrimSpace(entry.Title); t != "" {
			displayName = t
		}
	}
	activeTab := s.ActiveTab()
	selected := s.isTreeRowSelected(node.RelPath, false, activeTab)
	isSealed := s.isPathSealed(node.RelPath)

	icon := iconForTreeNode(node)

	parentDir := parentVaultFolder(node.RelPath)
	fileDragOver := ui.NewSignal(false)
	targetBg := style.Transparent
	if selected {
		targetBg = tok.SelectedRow
	}
	row := ui.ButtonBase().Key("tree-file:"+node.RelPath).Label(displayName).
		Style(
			style.Width(style.Fill), style.MinWidth(0), style.Height(float32(tok.RowHeight)),
			style.Justify(style.Start), style.Radius(float32(tok.ControlRadius)),
			style.Padding(0, float32(tok.Spacing8), 0, float32(tok.Spacing4)),
			style.TextColor(tok.Text),
			style.Background(targetBg),
			style.When(!selected, style.Hover(style.Background(tok.GhostHover))),
			style.BorderWidth(func() float32 {
				if fileDragOver.Get() {
					return 1
				}
				return 0
			}),
			style.BorderColor(tok.Accent),
			theme.LiquidSurfaceTransition(),
		).
		AccessSelected(selected)
	tip := node.Name
	if displayName != node.Name {
		tip = displayName + "\n" + node.Name
	}
	if entry != nil && !isTemplate && entry.Date != "" {
		tip += " · " + entry.Date
	}
	components.Tooltip(row, tip)
	theme.ApplyTactilePress(row)
	row.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
			renderTreeIndentGuides(tok, depth)
			// Reserve exact chevron slot so files align strictly with parent folder labels, deeper by depth
			ui.Box().Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.NoShrink(true))
			icoCol := tok.TextMuted
			if selected {
				icoCol = tok.Text
			}
			ui.Icon(icon).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(icoCol), style.NoShrink(true))
			nameEl := renderSinglePassFilename(displayName, isAsset, 0,
				style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text),
			)
			nameEl.Style(style.Grow(1), style.MinWidth(0))
			if isSealed {
				ui.Icon(lucide.Lock()).Style(
					style.Width(float32(tok.IconSm)),
					style.Height(float32(tok.IconSm)),
					style.TextColor(tok.TextMuted),
					style.NoShrink(true),
				)
			}
			if entry != nil && !isTemplate && !isAsset {
				status := strings.ToLower(strings.TrimSpace(entry.Status))
				todayYMD := s.resolvedToday().Format("2006-01-02")
				switch {
				case status == "in_progress" && entry.Date != "" && entry.Date < todayYMD:
					geo.StatusGlyph(tok.Tokens, geo.StatusOverdue, geo.WithStatusSize(10), geo.WithStatusLabel("已逾期"))
				case status == "in_progress":
					geo.StatusGlyph(tok.Tokens, geo.StatusActive, geo.WithStatusSize(10), geo.WithStatusProgress(0.5), geo.WithStatusLabel("进行中"))
				case status == "completed":
					geo.StatusGlyph(tok.Tokens, geo.StatusDone, geo.WithStatusSize(10), geo.WithStatusLabel("已完成"))
				}
			}
		})
	})

	row.OnClick(func() {
		s.openTreeLeafNode(node, displayName)
		s.Invalidate()
	})
	row.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Mods != 0 {
			return false
		}
		switch ev.Key {
		case ui.KeyDown:
			return s.stepTreeSelection(1, filterQuery)
		case ui.KeyUp:
			return s.stepTreeSelection(-1, filterQuery)
		case ui.KeyEnter:
			return s.activateSelectedTreeNode(filterQuery)
		}
		return false
	})
	row.OnShortcut(0, ui.KeyF2, func() {
		if s.isTreeRowSelected(node.RelPath, false, activeTab) {
			if isSealed {
				s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "已电子签章封存，禁止重命名"})
				s.Invalidate()
				return
			}
			s.renamingRelPath = node.RelPath
			s.renameDraft = node.Name
			s.renameSelectedRel = ""
			s.Invalidate()
		}
	})
	row.OnShortcut(0, ui.KeyDelete, func() {
		if s.isTreeRowSelected(node.RelPath, false, activeTab) && s.OnVaultDelete != nil {
			if isSealed {
				s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "已电子签章封存，禁止删除"})
				s.Invalidate()
				return
			}
			s.OnVaultDelete(node.RelPath)
			s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "已移入回收站"})
			s.Invalidate()
		}
	})

	// Drop onto a leaf file targets its parent folder rather than falling through to vault root.
	row.OnDragOver(func(dragged fileDragPayload, over bool) {
		fileDragOver.Set(over && !s.isPathSealed(dragged.RelPath) && canDropVaultItem(dragged, parentDir))
	})
	row.OnDrop(func(dragged fileDragPayload, _ ui.Point) {
		fileDragOver.Set(false)
		if s.isPathSealed(dragged.RelPath) {
			s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "已电子签章封存，禁止移动"})
			s.Invalidate()
			return
		}
		if canDropVaultItem(dragged, parentDir) && s.OnVaultMove != nil {
			s.OnVaultMove(dragged.RelPath, parentDir)
			s.Invalidate()
		}
	})

	dateVal := ""
	titleVal := node.Name
	if entry != nil {
		dateVal = entry.Date
		if strings.TrimSpace(entry.Title) != "" {
			titleVal = entry.Title
		}
	}
	if !isSealed {
		row.Drag(fileDragPayload{RelPath: node.RelPath, Title: titleVal, Date: dateVal})
	}

	c := ui.Current()
	kit.ContextMenu(row, tok, func(m *kit.Menu) {
		if entry != nil && !isAsset {
			m.Item("打开").OnClick(func() {
				s.openTreeLeafNode(node, displayName)
				s.Invalidate()
			})
			m.Item("在新标签页打开").OnClick(func() {
				openMode := s.DefaultFileOpenMode()
				if s.PeekMobileLayout() {
					openMode = s.mobileDefaultOpenModeForPath(entry.RelPath)
				}
				s.OpenFileInPane(s.ActivePaneID, entry.RelPath, entry.Title, openMode, true)
				s.Invalidate()
			})
			m.Item("向右分屏打开").OnClick(func() {
				openMode := s.DefaultFileOpenMode()
				if s.PeekMobileLayout() {
					openMode = s.mobileDefaultOpenModeForPath(entry.RelPath)
				}
				s.SplitPaneWithTab(s.ActivePaneID, WorkspaceTab{
					Kind: TabFile, Title: entry.Title, FilePath: entry.RelPath, Mode: openMode,
				}, "right")
				s.Invalidate()
			})
			m.Item("向下分屏打开").OnClick(func() {
				s.SplitPaneWithTab(s.ActivePaneID, WorkspaceTab{
					Kind: TabFile, Title: entry.Title, FilePath: entry.RelPath, Mode: s.DefaultFileOpenMode(),
				}, "down")
				s.Invalidate()
			})
			m.Separator()
			if isTemplate && s.OnInsertTemplate != nil {
				m.Item("插入到当前实验").OnClick(func() {
					s.OnInsertTemplate(entry.RelPath)
					s.Invalidate()
				})
			}
			if isTemplate && s.OnOpenTemplatePicker != nil {
				m.Item("以此模板新建实验").OnClick(func() {
					s.CreateTargetFolder = ""
					s.CreateTargetTemplate = entry.RelPath
					s.OnOpenTemplatePicker(s.ensureSelectedDate())
					s.Invalidate()
				})
			}
			m.Item("创建副本").Disabled(s.OnVaultDuplicate == nil).OnClick(func() {
				if s.OnVaultDuplicate != nil {
					s.OnVaultDuplicate(entry.RelPath, "")
					s.Invalidate()
				}
			})
			if !isTemplate {
				m.Item("另存为模板").Disabled(s.OnVaultSaveTemplate == nil).OnClick(func() {
					if s.OnVaultSaveTemplate != nil {
						s.OnVaultSaveTemplate(entry.RelPath)
						s.Invalidate()
					}
				})
			}
			if pinned, ok := s.findHomePin(vault.PinKindFile, entry.RelPath); ok {
				pinID := pinned.ID
				m.Item("取消固定主页").Disabled(s.OnRemoveHomePin == nil).OnClick(func() {
					if s.OnRemoveHomePin != nil {
						s.OnRemoveHomePin(pinID)
						s.Invalidate()
					}
				})
			} else if s.OnPinToHome != nil {
				m.Item("固定到主页").OnClick(func() {
					lbl := strings.TrimSpace(entry.Title)
					if lbl == "" {
						lbl = entry.Name
					}
					s.OnPinToHome(vault.PinKindFile, entry.RelPath, "", lbl)
					s.Invalidate()
				})
			}
		} else {
			m.Item("打开预览").OnClick(func() {
				s.openTreeLeafNode(node, displayName)
				s.Invalidate()
			})
			m.Item("用系统软件打开").OnClick(func() {
				s.triggerOpenSystemFile(node.RelPath)
			})
		}

		// Pin / Unpin to sidebar top section + Send to AsterNous on all files
		if s.isPinnedNote(node.RelPath) {
			m.Item("取消置顶").OnClick(func() {
				s.togglePinnedNote(node.RelPath)
				s.Invalidate()
			})
		} else {
			m.Item("置顶").OnClick(func() {
				s.togglePinnedNote(node.RelPath)
				s.Invalidate()
			})
		}
		m.Item("发给 AsterNous 分析").OnClick(func() {
			s.triggerSendHandoffToNous(nousadapter.NousHandoffFile, node.RelPath, "", "file_tree")
		})

		if len(s.VaultFolders) > 0 && s.OnVaultMove != nil && !isSealed {
			m.Submenu("移动至", func(sub *kit.Menu) {
				sub.Item("根目录 /").OnClick(func() {
					s.OnVaultMove(node.RelPath, "")
					s.Invalidate()
				})
				for _, dir := range s.VaultFolders {
					dir := dir
					sub.Item(dir).OnClick(func() {
						s.OnVaultMove(node.RelPath, dir)
						s.Invalidate()
					})
				}
			})
		}
		m.Separator()
		if isNote {
			if wiki := noteWikiLinkText(node.RelPath); wiki != "" {
				m.Item("复制双链 [[...]]").OnClick(func() {
					s.writeClipboard(c, wiki)
					s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "已复制双链"})
					s.Invalidate()
				})
			}
		}
		m.Item("复制相对路径").OnClick(func() {
			s.writeClipboard(c, node.RelPath)
			s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "已复制路径"})
			s.Invalidate()
		})
		m.Separator()
		m.Item("重命名").Shortcut("F2").Disabled(isSealed).OnClick(func() {
			if isSealed {
				return
			}
			s.renamingRelPath = node.RelPath
			s.renameDraft = node.Name
			s.renameSelectedRel = ""
			s.Invalidate()
		})
		m.Item("在资源管理器中显示").Disabled(s.OnRevealInExplorer == nil).OnClick(func() {
			if s.OnRevealInExplorer != nil {
				s.OnRevealInExplorer(node.RelPath)
			}
		})
		m.Item("删除").Shortcut("Del").Danger().Disabled(isSealed || s.OnVaultDelete == nil).OnClick(func() {
			if isSealed {
				return
			}
			if s.OnVaultDelete != nil {
				s.OnVaultDelete(node.RelPath)
				s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "已移入回收站"})
				s.Invalidate()
			}
		})
	})
}

func (s *Shell) isTreeRowSelected(rel string, isDir bool, activeTab *WorkspaceTab) bool {
	if rel == "" {
		return false
	}
	if s.SelectedTreePath != "" {
		return s.SelectedTreePath == rel
	}
	return !isDir && activeTab != nil && activeTab.Kind == TabFile && activeTab.FilePath == rel
}

func renamePreselectRuneLen(name string) int {
	if stem, _, ok := splitPreservedFilenameExt(name); ok {
		return len([]rune(stem))
	}
	return len([]rune(name))
}

func (s *Shell) findHomePin(kind, target string) (HomePinItem, bool) {
	normKind := strings.ToLower(strings.TrimSpace(kind))
	normTarget := strings.Trim(strings.ReplaceAll(strings.TrimSpace(target), "\\", "/"), "/")
	if normKind == "" || normTarget == "" {
		return HomePinItem{}, false
	}
	for _, p := range s.HomePins {
		if strings.ToLower(strings.TrimSpace(p.Kind)) != normKind {
			continue
		}
		pt := strings.Trim(strings.ReplaceAll(strings.TrimSpace(p.Target), "\\", "/"), "/")
		if pt == normTarget {
			return p, true
		}
	}
	return HomePinItem{}, false
}

// SelectAndExpandFolder selects relPath in the Vault file tree, expands it and
// all parent folders, and ensures the left sidebar is expanded.
func (s *Shell) SelectAndExpandFolder(relPath string) {
	norm := strings.Trim(strings.ReplaceAll(strings.TrimSpace(relPath), "\\", "/"), "/")
	if norm == "" {
		return
	}
	s.SelectedTreePath = norm
	if s.folderOpen == nil {
		s.folderOpen = map[string]bool{}
	}
	cur := ""
	for _, part := range strings.Split(norm, "/") {
		if part == "" {
			continue
		}
		if cur == "" {
			cur = part
		} else {
			cur += "/" + part
		}
		s.folderOpen[cur] = true
	}
	if !s.LeftExpanded() {
		s.SetLeftExpanded(true)
	}
}

// findTreeNodeByRelPath locates a non-nil Vault tree node by normalized relative path.
func (s *Shell) findTreeNodeByRelPath(rel string) *vault.TreeNode {
	norm := normalizeVaultRel(rel)
	if norm == "" || s.VaultTree == nil {
		return nil
	}
	var walk func(nodes []*vault.TreeNode) *vault.TreeNode
	walk = func(nodes []*vault.TreeNode) *vault.TreeNode {
		for _, n := range nodes {
			if n == nil || isHiddenTreeNode(n) {
				continue
			}
			if normalizeVaultRel(n.RelPath) == norm {
				return n
			}
			if n.IsDir {
				if hit := walk(n.Children); hit != nil {
					return hit
				}
			}
		}
		return nil
	}
	return walk(s.VaultTree.Children)
}

// triggerTreeRenameShortcut handles global `tree.rename` (F2) on the selected tree
// item (or the active file tab when focus moved into the document editor).
func (s *Shell) triggerTreeRenameShortcut() bool {
	if s == nil || s.AnyModalOpen() || s.renamingRelPath != "" {
		return false
	}
	node := s.findTreeNodeByRelPath(s.SelectedTreePath)
	if node == nil || node.IsSystem {
		if tab := s.ActiveTab(); tab != nil && tab.Kind == TabFile && tab.FilePath != "" {
			node = s.findTreeNodeByRelPath(tab.FilePath)
		}
	}
	if node == nil || node.IsSystem {
		return false
	}
	if s.isPathSealed(node.RelPath) || s.treeNodeContainsSealed(node) {
		s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "已电子签章封存，禁止重命名"})
		s.Invalidate()
		return false
	}
	if parent := parentVaultFolder(node.RelPath); parent != "" {
		s.SelectAndExpandFolder(parent)
	} else if !s.LeftExpanded() {
		s.SetLeftExpanded(true)
	}
	s.SelectedTreePath = node.RelPath
	s.renamingRelPath = node.RelPath
	s.renameDraft = node.Name
	s.renameSelectedRel = ""
	s.Invalidate()
	return true
}

func (s *Shell) renderInlineTreeRename(tok theme.Tokens, relPath, origName string) {
	pool := s.signalPool()
	renameSig := pool.String("tree-rename:"+relPath, &s.renameDraft)
	commitRename := func() {
		if s.renamingRelPath != relPath {
			return
		}
		next := strings.TrimSpace(s.renameDraft)
		s.renamingRelPath = ""
		s.renameSelectedRel = ""
		if s.isPathSealed(relPath) {
			s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "已电子签章封存，禁止重命名"})
			s.Invalidate()
			return
		}
		if next != "" && next != origName && s.OnVaultRename != nil {
			s.OnVaultRename(relPath, next)
		}
		s.Invalidate()
	}
	cancelRename := func() {
		if s.renamingRelPath != relPath {
			return
		}
		s.renamingRelPath = ""
		s.renameSelectedRel = ""
		s.Invalidate()
	}
	ui.Row().Key("rename-"+relPath).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8))).Children(func() {
		tb := components.TextBox(renameSig, components.TextBoxOptions{})
		tb.AutoFocus()
		selectStemOnce := func() {
			if s.renameSelectedRel != relPath {
				s.renameSelectedRel = relPath
				tb.SetTextSelection(0, renamePreselectRuneLen(s.renameDraft))
			}
		}
		selectStemOnce()
		tb.OnFocus(func(focused bool) {
			if focused {
				if s.renameSelectedRel != relPath {
					selectStemOnce()
				}
				return
			}
			commitRename()
		})
		tb.OnTextKey(func(k ui.TextKey) bool {
			if tb.Composing() {
				if k.Key == ui.KeyEnter || k.Key == ui.KeyEscape {
					return true
				}
				return false
			}
			if k.Key == ui.KeyEnter && k.Mods == 0 {
				commitRename()
				return true
			}
			if k.Key == ui.KeyEscape {
				cancelRename()
				return true
			}
			return false
		})
		tb.Style(style.Width(style.Fill))
	})
}

func (s *Shell) triggerVaultNewFile(folderRel string) {
	norm := strings.Trim(strings.ReplaceAll(strings.TrimSpace(folderRel), "\\", "/"), "/")
	s.CreateTargetFolder = norm
	if norm != "" {
		s.SelectAndExpandFolder(norm)
	}
	if s.OnVaultCreateFile != nil {
		s.OnVaultCreateFile(norm, "")
		return
	}
	s.triggerCreateBlankExperiment()
}

func (s *Shell) startNewFolderPrompt(parentRel string) {
	s.newFolderParent = parentRel
	s.newFolderName = ""
	s.newFolderDialogOpen = true
	s.Invalidate()
}

func (s *Shell) renderVaultDialogs() {
	c := ui.Current()
	tok := peekTokens(c)
	pool := s.signalPool()
	newFolderOpenSig := pool.Bool("vault-new-folder-open", &s.newFolderDialogOpen)
	newFolderNameSig := pool.String("vault-new-folder-name", &s.newFolderName)

	nfTitle := "新建项目文件夹"
	nfFieldLabel := "项目或课题名称"
	nfPlaceholder := "输入项目或课题名称"
	if parent := strings.Trim(strings.ReplaceAll(strings.TrimSpace(s.newFolderParent), "\\", "/"), "/"); parent != "" {
		nfTitle = "在「" + parent + "」下新建子文件夹"
		nfFieldLabel = "子文件夹名称"
		nfPlaceholder = "输入子文件夹名称"
	}

	nfNudge := s.nudgeAnim("vault-new-folder")
	closeNewFolder := func() {
		s.newFolderDialogOpen = false
		newFolderOpenSig.Set(false)
		s.Invalidate()
	}
	submit := func() {
		name := strings.TrimSpace(s.newFolderName)
		if name == "" {
			theme.TriggerNudge(nfNudge)
			mygo.Haptics.Error()
			s.Invalidate()
			return
		}
		if s.OnVaultCreateFolder != nil {
			s.OnVaultCreateFolder(s.newFolderParent, name)
			s.newFolderDialogOpen = false
			newFolderOpenSig.Set(false)
			s.Invalidate()
		}
	}

	if s.newFolderDialogOpen && s.PeekMobileLayout() {
		ui.Overlay(func() {
			t := peekTheme(c)
			sa := c.SafeArea().Peek()
			s.renderMobileSwipeBackContainer("mb-newfolder-root", tok, closeNewFolder, func() {
				ui.Row().Style(
					style.Width(style.Fill),
					style.Padding(t.Space(2)+sa.Top, t.Space(4)+sa.Right, t.Space(2), t.Space(4)+sa.Left),
					style.MinHeight(t.Space(12)+sa.Top),
					style.Align(style.Center),
					style.Gap(t.Space(2)),
					style.Background(tok.Surface),
				).Children(func() {
					components.Button("取消", components.ButtonGhost).Key("mb-nf-cancel").Style(style.MinHeight(t.Space(11)), style.Shrink(0)).OnClick(closeNewFolder)
					ui.Text(nfTitle).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
					components.Button("创建", components.ButtonPrimary).Key("mb-nf-create").Style(style.MinHeight(t.Space(11)), style.Shrink(0)).OnClick(func() {
						submit()
					})
				})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
				ui.Column().Style(
					style.Width(style.Fill),
					style.Padding(t.Space(4), t.Space(4)+sa.Right, t.Space(6)+sa.Bottom, t.Space(4)+sa.Left),
					style.Gap(t.Space(2)),
				).Children(func() {
					ui.Text(nfFieldLabel).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
					tb := components.TextBox(newFolderNameSig, components.TextBoxOptions{Placeholder: nfPlaceholder})
					tb.AutoFocus()
					tb.OnTextKey(func(k ui.TextKey) bool {
						if tb.Composing() {
							if k.Key == ui.KeyEnter || k.Key == ui.KeyEscape {
								return true
							}
							return false
						}
						if k.Key == ui.KeyEnter && k.Mods == 0 {
							submit()
							return true
						}
						if k.Key == ui.KeyEscape {
							closeNewFolder()
							return true
						}
						return false
					})
					tb.Style(style.Width(style.Fill), style.MinHeight(t.Space(11))).Key("mb-nf-input")
				})
			})
		})
	} else if !s.PeekMobileLayout() {
		ui.Watch(newFolderOpenSig.Get, func(open, prev bool) {
			if prev && !open {
				s.Invalidate()
			}
		})
		components.Dialog(newFolderOpenSig, func(panel ui.Element) {
			var tb *ui.TextInputElement
			closeIfNotComposing := func() {
				if tb != nil && tb.Composing() {
					return
				}
				closeNewFolder()
			}
			panel.OnShortcut(0, ui.KeyEscape, closeIfNotComposing)
			panel.OverlayShortcut(0, ui.KeyEscape, closeIfNotComposing)
			panel.Style(style.Width(float32(tok.Spacing48)*7.5), style.Gap(float32(tok.Spacing12)), theme.NudgePose(nfNudge), theme.LiquidDialogTransition()).Children(func() {
				ui.Text(nfTitle).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
				tb = components.TextBox(newFolderNameSig, components.TextBoxOptions{Placeholder: nfPlaceholder})
				tb.AutoFocus()
				tb.OnTextKey(func(k ui.TextKey) bool {
					if tb.Composing() {
						if k.Key == ui.KeyEnter || k.Key == ui.KeyEscape {
							return true
						}
						return false
					}
					if k.Key == ui.KeyEnter && k.Mods == 0 {
						submit()
						return true
					}
					if k.Key == ui.KeyEscape {
						closeNewFolder()
						return true
					}
					return false
				})
				tb.Style(style.Width(style.Fill))
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
					components.Button("取消", components.ButtonGhost).OnClick(closeNewFolder)
					components.Button("创建", components.ButtonPrimary).OnClick(func() {
						submit()
					})
				})
			})
		})
	}

	s.renderDeleteFolderDialog(tok)
	s.renderVaultLauncherDialog()
	if s.VaultSettingsOpen {
		s.renderObsidianSettingsDialog()
	}
}

func (s *Shell) renderDeleteFolderDialog(tok theme.Tokens) {
	st := getFolderDeleteState(s)
	openSig := s.signalPool().Bool("vault-delete-folder-open", &st.open)
	if !st.open {
		return
	}
	ui.Watch(openSig.Get, func(open, prev bool) {
		if prev && !open && st.open {
			s.cancelPendingDeleteFolder()
		}
	})
	components.Dialog(openSig, func(panel ui.Element) {
		panel.Label("移入回收站？").Style(
			style.Width(float32(tok.Spacing48)*8),
			style.Gap(float32(tok.Spacing12)),
			theme.LiquidDialogTransition(),
		).Children(func() {
			ui.Text("移入回收站？").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
			ui.Text("确认将文件夹「"+st.displayName+"」及其内容移入回收站？稍后可从回收站恢复。").Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.TextMuted))
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
				components.Button("取消", components.ButtonGhost).OnClick(func() {
					s.cancelPendingDeleteFolder()
				})
				components.Button("移入回收站", components.ButtonPrimary).OnClick(func() {
					s.confirmPendingDeleteFolder()
				})
			})
		})
	})
}
