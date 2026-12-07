package shell

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"
	"github.com/oneo-me/onevra/source/shells/sidebar"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"
)

type fileDragPayload struct {
	RelPath string
	Title   string
	IsDir   bool
	Date    string
}

// renderLeftRibbonAndTree draws the 40px Obsidian-style icon Ribbon on the far left
// alongside the Vault Project File Tree inside the left sidebar slot.
func (s *Shell) navigation() {
	c := ui.Current()
	s.EnsureTabs()
	tok := theme.GetTokens(c.Theme())
	var inset float32
	if s.window != nil {
		inset = sidebar.HeaderHeight()
	}

	// TODO(mygo 1.0): .Padding(inset) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(inset, 0, 0, 0), style.Gap(0)).Children(func() {
		// 1. 40px Compact Ribbon Bar
		s.renderRibbon(tok)
		// TODO(mygo 1.0): .Background(tok.Border.Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(1), style.Height(style.Fill), style.Background(tok.Border.Alpha(0.45)))
		// 2. Vault Project File Tree
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill)).Children(func() {
			s.renderFileTreePane(tok)
		})
	})
}

func (s *Shell) renderRibbon(tok theme.Tokens) {
	c := ui.Current()
	activeTab := s.ActiveTab()
	homeActive := activeTab != nil && activeTab.Kind == TabHome
	calActive := activeTab != nil && activeTab.Kind == TabCalendar
	pantryActive := activeTab != nil && isWorkbenchTabKind(activeTab.Kind)

	ribbonBg := tok.Elevated.Alpha(0.75)
	// TODO(mygo 1.0): c.Vibrancy() returns a ui.Reader[bool] in 1.0: read it with Get in a binding to follow it
	if c.Vibrancy() {
		ribbonBg = tok.Text.Alpha(0.025)
	}
	// TODO(mygo 1.0): .Width(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(ribbonBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(float32(tok.Spacing48)), style.Height(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing4)), style.Gap(float32(tok.Spacing8)), style.Align(style.Center), style.Background(ribbonBg)).Children(func() {
		// AsterLab Brand Mark (optical small variant) -> opens About card
		brandBtn := components.IconButton(theme.LogoParsedSmall(), "关于 AsterLab", components.IconButtonPlain)
		brandBtn.TextColor(tok.Accent)
		if s.VaultSettingsOpen && s.SettingsView.Category == "about" {
			brandBtn.Background(tok.AccentSoftBg)
		}
		if brandBtn.Clicked() {
			s.SettingsView.Category = "about"
			s.VaultSettingsOpen = true
		}
		// TODO(mygo 1.0): .Width(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Border.Alpha(0.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(float32(tok.Spacing24)), style.Height(1), style.Background(tok.Border.Alpha(0.7)))

		// Home Hub
		homeBtn := components.IconButton(lucide.House(), "主页", components.IconButtonPlain)
		if homeActive {
			homeBtn.Background(tok.AccentSoftBg)
		}
		if homeBtn.Clicked() {
			s.OpenHomeTab()
		}

		// Focus / open file tree (UI-19: never collapse sidebar when already showing file tree;
		// hiding the sidebar belongs strictly to the top-left collapse button / Ctrl+B).
		treeBtn := components.IconButton(lucide.FolderTree(), "实验文件树", components.IconButtonPlain)
		if s.window != nil && s.window.LeftExpanded() {
			treeBtn.Background(tok.AccentSoftBg)
		}
		if treeBtn.Clicked() && s.window != nil && !s.window.LeftExpanded() {
			s.window.SetLeftExpanded(true)
		}

		// Calendar Home
		calBtn := components.IconButton(lucide.CalendarDays(), "实验日程 (Ctrl+1)", components.IconButtonPlain)
		if calActive {
			calBtn.Background(tok.AccentSoftBg)
		}
		if calBtn.Clicked() {
			s.OpenCalendarTab()
		}

		// Storage Pantry
		pantryBtn := components.IconButton(lucide.Package(), "储藏室", components.IconButtonPlain)
		if pantryActive {
			pantryBtn.Background(tok.AccentSoftBg)
		}
		if pantryBtn.Clicked() {
			s.OpenPantryTab()
		}

		// Quick Search / Switcher (Ctrl+O / Ctrl+K)
		searchBtn := components.IconButton(lucide.Search(), "快速打开与命令 (Ctrl+K)", components.IconButtonPlain)
		if searchBtn.Clicked() {
			s.PaletteOpen = true
			s.PaletteCursor = 0
		}

		ui.Spacer()

		// Vault Settings
		setBtn := components.IconButton(lucide.Settings(), "设置 (Ctrl+,)", components.IconButtonPlain)
		if s.VaultSettingsOpen {
			setBtn.Background(tok.AccentSoftBg)
		}
		if setBtn.Clicked() {
			s.VaultSettingsOpen = true
		}
	})
}

func (s *Shell) renderFileTreePane(tok theme.Tokens) {
	// Clean desktop header toolbar with proportional standard icons
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
		components.Text("实验库").FontSize(float32(tok.TextData)).Bold().TextColor(tok.TextMuted).
			Grow(1).MinWidth(0)
		if components.IconButton(lucide.FilePlus(), "新建实验 (Ctrl+N)", components.IconButtonPlain).Clicked() {
			s.triggerVaultNewFile("")
		}
		if components.IconButton(lucide.FolderPlus(), "新建项目文件夹", components.IconButtonPlain).Clicked() {
			s.startNewFolderPrompt("")
		}
		collapseIcon, collapseLabel := s.collapseAllFolderButtonMeta(true)
		if components.IconButton(collapseIcon, collapseLabel, components.IconButtonPlain).Clicked() {
			s.toggleAllVaultFolders()
		}
	})
	ui.Divider()
	s.renderFileTreeScrollBody(tok)
	s.renderVaultSwitcherFooter(tok)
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
			open = n.Name != vault.AssetsDirName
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

func (s *Shell) renderFileTreeScrollBody(tok theme.Tokens) {
	if s.folderOpen == nil {
		s.folderOpen = map[string]bool{}
	}

	scrollArea := ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))
	scrollArea.Children(func() {
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4)), style.Gap(float32(tok.Spacing4))).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if s.VaultTree == nil || len(s.VaultTree.Children) == 0 {
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Gap(float32(tok.Spacing4))).Children(func() {
					components.Text("暂无实验文件").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
					if components.Button("新建实验", components.ButtonGhost).Clicked() {
						s.triggerVaultNewFile("")
					}
				})
				return
			}
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
				for _, node := range s.VaultTree.Children {
					s.renderTreeNode(tok, node, 0)
				}
			})
		})
	})

	// Drop onto empty root tree area moves item to Vault root ""
	// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if dragged, over := ui.DragOver[fileDragPayload](scrollArea); over && dragged.RelPath != "" {
		// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
		scrollArea.Border(1, tok.Accent)
	}
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if dragged, dropped := ui.Drop[fileDragPayload](scrollArea); dropped && dragged.RelPath != "" {
		if s.OnVaultMove != nil {
			s.OnVaultMove(dragged.RelPath, "")
		}
	}

	// Context menu on file tree background
	kit.ContextMenu(scrollArea, func(m *kit.Menu) {
		if m.Item("新建实验").Shortcut("Ctrl+N").Chosen() {
			s.triggerVaultNewFile("")
		}
		if m.Item("从模板新建…").Chosen() {
			if s.OnOpenTemplatePicker != nil {
				s.OnOpenTemplatePicker(s.ensureSelectedDate())
			}
		}
		if m.Item("新建项目文件夹").Chosen() {
			s.startNewFolderPrompt("")
		}
		m.Separator()
		if m.Item("在资源管理器中显示").Chosen() && s.OnRevealInExplorer != nil {
			s.OnRevealInExplorer("")
		}
	})
}

func renderTreeIndentGuides(tok theme.Tokens, depth int) {
	for d := 0; d < depth; d++ {
		// TODO(mygo 1.0): .Width(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Height(float32(tok.RowHeight)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.RowHeight)), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .Width(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(float32(tok.Spacing8)), style.Height(1))
			// TODO(mygo 1.0): .Background(tok.Border.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(1), style.Height(style.Fill), style.Background(tok.Border.Alpha(0.55)))
		})
	}
}

func (s *Shell) renderTreeNode(tok theme.Tokens, node *vault.TreeNode, depth int) {
	if node == nil {
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if node.IsDir {
		if _, seen := s.folderOpen[node.RelPath]; !seen {
			// Project folders start expanded; assets/ starts collapsed at bottom.
			s.folderOpen[node.RelPath] = node.Name != vault.AssetsDirName
		}
		open := s.folderOpen[node.RelPath]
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
		if node.Name == vault.TemplatesDirName {
			icon = lucide.BookOpen()
		} else if node.Name == vault.AssetsDirName {
			icon = lucide.Paperclip()
		}

		// TODO(mygo 1.0): .Height(float32(tok.RowHeight)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius) + 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		row := ui.ButtonBase().Key("tree-dir:"+node.RelPath).Label(node.Name).
			Style(style.Width(style.Fill), style.MinWidth(0), style.Height(float32(tok.RowHeight)), style.Justify(style.Start), style.Radius(float32(tok.ControlRadius)+2), style.Padding(0, float32(tok.Spacing8), 0, float32(tok.Spacing4)), style.TextColor(tok.Text)).FocusRing(true).
			Selected(selected)
		targetBg := style.Transparent
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if selected {
			targetBg = tok.SelectedRow
		} else if row.Hovered() {
			targetBg = tok.Text.Alpha(0.04)
		}
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
		row.Background(row.AnimateColor("tree-dbg", targetBg, theme.MotionMicroFade))
		theme.ApplyTactilePress(row)
		row.Children(func() {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				renderTreeIndentGuides(tok, depth)
				chev := lucide.ChevronRight()
				if open {
					chev = lucide.ChevronDown()
				}
				ui.Box().Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(chev).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(tok.TextMuted))
				})
				icoCol := tok.TextMuted
				if selected {
					icoCol = tok.Text
				}
				// TODO(mygo 1.0): .TextColor(icoCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(icon).Size(float32(tok.IconMd), float32(tok.IconMd)).Style(style.TextColor(icoCol)).ContentTransition(theme.IconMorph())
				dispName := node.Name
				if node.IsSystem {
					switch strings.ToLower(node.Name) {
					case "templates":
						dispName = "实验模板"
					case "assets":
						dispName = "图片与附件"
					}
				}
				dispTrunc := kit.MiddleTruncate(dispName, 24)
				if dispTrunc != dispName {
					components.Tooltip(row, node.RelPath)
				}
				components.Text(dispTrunc).FontSize(float32(tok.TextData)).Bold().TextColor(tok.Text).
					SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
			})
		})
		// TODO(mygo 1.0): this handler changes s.folderOpen[node.RelPath], open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		row.OnClick(func() {
			s.SelectedTreePath = node.RelPath
			s.folderOpen[node.RelPath] = !open
			open = !open
		})
		// TODO(mygo 1.0): an element's shortcuts are .OnShortcut(mods, key, fn) in 1.0, or .OnKey(func(ev ui.KeyEvent) bool { … }) returning whether it took the key; window-wide, ui.Shortcut(mods, key, fn)
		if selected && row.Shortcut(0, ui.KeyF2) {
			s.renamingRelPath = node.RelPath
			s.renameDraft = node.Name
		}
		if selected && row.Shortcut(0, ui.KeyDelete) && !node.IsSystem {
			if s.OnVaultDelete != nil {
				s.OnVaultDelete(node.RelPath)
			}
		}

		// Drop a dragged file/folder into this folder to move it
		// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
		if dragged, over := ui.DragOver[fileDragPayload](row); over && dragged.RelPath != node.RelPath {
			// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
			row.Border(1, tok.Accent)
		}
		// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
		if dragged, dropped := ui.Drop[fileDragPayload](row); dropped && dragged.RelPath != node.RelPath {
			if s.OnVaultMove != nil {
				s.OnVaultMove(dragged.RelPath, node.RelPath)
			}
		}
		if !node.IsSystem {
			row.Drag(fileDragPayload{RelPath: node.RelPath, Title: node.Name, IsDir: true})
		}

		kit.ContextMenu(row, func(m *kit.Menu) {
			if m.Item("在此文件夹新建实验").Chosen() {
				s.triggerVaultNewFile(node.RelPath)
			}
			if m.Item("从模板新建…").Chosen() {
				s.CreateTargetFolder = node.RelPath
				if s.OnOpenTemplatePicker != nil {
					s.OnOpenTemplatePicker(s.ensureSelectedDate())
				}
			}
			// UI-10: Obsidian-style per-folder default template binding
			if !node.IsSystem && s.OnSetFolderTemplate != nil {
				m.Group("绑定文件夹默认模板", func(sub *kit.Menu) {
					bound := ""
					if s.FolderTemplates != nil {
						bound = s.FolderTemplates[node.RelPath]
					}
					if bound != "" {
						if sub.Item("清除默认模板（新建为空白）").Chosen() {
							s.OnSetFolderTemplate(node.RelPath, "")
						}
						sub.Separator()
					}
					foundTpl := false
					for _, f := range s.VaultFiles {
						if !f.IsTemplate {
							continue
						}
						foundTpl = true
						lbl := f.Title
						if lbl == "" {
							lbl = f.Name
						}
						if bound == f.RelPath {
							lbl = "✓ " + lbl
						}
						if sub.Item(lbl).Chosen() {
							s.OnSetFolderTemplate(node.RelPath, f.RelPath)
						}
					}
					if !foundTpl {
						sub.Item("（在 templates/ 放入 .asterml 即可选用）").Disabled(true)
					}
				})
			}
			if m.Item("新建子文件夹").Chosen() {
				s.startNewFolderPrompt(node.RelPath)
			}
			if node.Name != vault.AssetsDirName {
				if pinned, ok := s.findHomePin(vault.PinKindFolder, node.RelPath); ok {
					if m.Item("取消固定主页").Chosen() && s.OnRemoveHomePin != nil {
						s.OnRemoveHomePin(pinned.ID)
					}
				} else if s.OnPinToHome != nil {
					if m.Item("固定到主页").Chosen() {
						s.OnPinToHome(vault.PinKindFolder, node.RelPath, "", node.Name)
					}
				}
			}
			m.Separator()
			if m.Item("重命名").Shortcut("F2").Disabled(node.IsSystem).Chosen() {
				s.renamingRelPath = node.RelPath
				s.renameDraft = node.Name
			}
			if m.Item("在资源管理器中显示").Chosen() && s.OnRevealInExplorer != nil {
				s.OnRevealInExplorer(node.RelPath)
			}
			if m.Item("删除").Shortcut("Del").Disabled(node.IsSystem).Chosen() && s.OnVaultDelete != nil {
				s.OnVaultDelete(node.RelPath)
			}
		})
		if open && len(node.Children) > 0 {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.25) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
			ui.Column().Key("tree-dir-body:"+node.RelPath).Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)*0.25)).
				Transition(theme.AccordionTransition()).Children(func() {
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
	isTemplate := entry != nil && entry.IsTemplate
	isAsset := entry != nil && entry.IsAsset
	activeTab := s.ActiveTab()
	selected := s.SelectedTreePath == node.RelPath || (activeTab != nil && activeTab.Kind == TabFile && activeTab.FilePath == node.RelPath)

	icon := lucide.FlaskConical()
	if isTemplate {
		icon = lucide.FileText()
	} else if isAsset {
		icon = lucide.Image()
	}

	// Short date string right-aligned via custom leaf row inside TreeItem
	shortDate := ""
	if entry != nil && !isTemplate && len(entry.Date) >= 10 {
		shortDate = entry.Date[5:10]
	}

	// TODO(mygo 1.0): .Height(float32(tok.RowHeight)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius) + 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.ButtonBase().Key("tree-file:"+node.RelPath).Label(node.Name).
		Style(style.Width(style.Fill), style.MinWidth(0), style.Height(float32(tok.RowHeight)), style.Justify(style.Start), style.Radius(float32(tok.ControlRadius)+2), style.Padding(0, float32(tok.Spacing8), 0, float32(tok.Spacing4)), style.TextColor(tok.Text)).FocusRing(true).
		Selected(selected).
		Transition(theme.AccordionTransition())
	targetBg := style.Transparent
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if selected {
		targetBg = tok.SelectedRow
	} else if row.Hovered() {
		targetBg = tok.Text.Alpha(0.04)
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	row.Background(row.AnimateColor("tree-bg", targetBg, theme.MotionMicroFade))
	theme.ApplyTactilePress(row)
	row.Children(func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
			renderTreeIndentGuides(tok, depth)
			// Reserve exact chevron slot so files align strictly with parent folder labels, deeper by depth
			ui.Box().Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(style.NoShrink(true))
			icoCol := tok.TextMuted
			if selected {
				icoCol = tok.Text
			}
			// TODO(mygo 1.0): .TextColor(icoCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(icon).Size(float32(tok.IconMd), float32(tok.IconMd)).Style(style.TextColor(icoCol))
			dispFile := kit.MiddleTruncate(node.Name, 24)
			if dispFile != node.Name {
				components.Tooltip(row, node.Name)
			}
			components.Text(dispFile).FontSize(float32(tok.TextData)).TextColor(tok.Text).
				SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
			if shortDate != "" {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(shortDate).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.NoShrink(true))
			}
		})
	})

	// TODO(mygo 1.0): this handler changes s.SelectedTreePath, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	row.OnClick(func() {
		s.SelectedTreePath = node.RelPath
		if entry != nil && !isAsset {
			s.OpenFileInPane(s.ActivePaneID, entry.RelPath, entry.Title, s.DefaultFileOpenMode(), false)
		} else if isAsset && s.OnRevealInExplorer != nil {
			s.OnRevealInExplorer(node.RelPath)
		}
	})
	if selected && row.Shortcut(0, ui.KeyF2) {
		s.renamingRelPath = node.RelPath
		s.renameDraft = node.Name
	}
	if selected && row.Shortcut(0, ui.KeyDelete) && s.OnVaultDelete != nil {
		s.OnVaultDelete(node.RelPath)
	}

	if !isAsset {
		dateVal := ""
		titleVal := node.Name
		if entry != nil {
			dateVal = entry.Date
			titleVal = entry.Title
		}
		row.Drag(fileDragPayload{RelPath: node.RelPath, Title: titleVal, Date: dateVal})
	}

	kit.ContextMenu(row, func(m *kit.Menu) {
		if entry != nil && !isAsset {
			if m.Item("打开").Chosen() {
				s.OpenFileInPane(s.ActivePaneID, entry.RelPath, entry.Title, s.DefaultFileOpenMode(), false)
			}
			if m.Item("在新标签页打开").Chosen() {
				s.OpenFileInPane(s.ActivePaneID, entry.RelPath, entry.Title, s.DefaultFileOpenMode(), true)
			}
			if m.Item("向右分屏打开").Chosen() {
				s.SplitPaneWithTab(s.ActivePaneID, WorkspaceTab{
					Kind: TabFile, Title: entry.Title, FilePath: entry.RelPath, Mode: s.DefaultFileOpenMode(),
				}, "right")
			}
			if m.Item("向下分屏打开").Chosen() {
				s.SplitPaneWithTab(s.ActivePaneID, WorkspaceTab{
					Kind: TabFile, Title: entry.Title, FilePath: entry.RelPath, Mode: s.DefaultFileOpenMode(),
				}, "down")
			}
			m.Separator()
			if isTemplate && s.OnOpenTemplatePicker != nil && m.Item("以此模板新建实验").Chosen() {
				s.CreateTargetFolder = ""
				s.CreateTargetTemplate = entry.RelPath
				s.OnOpenTemplatePicker(s.ensureSelectedDate())
			}
			if m.Item("创建副本").Chosen() && s.OnVaultDuplicate != nil {
				s.OnVaultDuplicate(entry.RelPath, "")
			}
			if !isTemplate && m.Item("存为模板").Chosen() && s.OnVaultSaveTemplate != nil {
				s.OnVaultSaveTemplate(entry.RelPath)
			}
			if pinned, ok := s.findHomePin(vault.PinKindFile, entry.RelPath); ok {
				if m.Item("取消固定主页").Chosen() && s.OnRemoveHomePin != nil {
					s.OnRemoveHomePin(pinned.ID)
				}
			} else if s.OnPinToHome != nil {
				if m.Item("固定到主页").Chosen() {
					lbl := strings.TrimSpace(entry.Title)
					if lbl == "" {
						lbl = entry.Name
					}
					s.OnPinToHome(vault.PinKindFile, entry.RelPath, "", lbl)
				}
			}
			if len(s.VaultFolders) > 0 && s.OnVaultMove != nil {
				m.Group("移动至", func(sub *kit.Menu) {
					if sub.Item("根目录 /").Chosen() {
						s.OnVaultMove(entry.RelPath, "")
					}
					for _, dir := range s.VaultFolders {
						dir := dir
						if sub.Item(dir).Chosen() {
							s.OnVaultMove(entry.RelPath, dir)
						}
					}
				})
			}
			m.Separator()
		}
		if m.Item("重命名").Shortcut("F2").Chosen() {
			s.renamingRelPath = node.RelPath
			s.renameDraft = node.Name
		}
		if m.Item("在资源管理器中显示").Chosen() && s.OnRevealInExplorer != nil {
			s.OnRevealInExplorer(node.RelPath)
		}
		if m.Item("删除").Shortcut("Del").Chosen() && s.OnVaultDelete != nil {
			s.OnVaultDelete(node.RelPath)
		}
	})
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
	if s.window != nil && !s.window.LeftExpanded() {
		s.window.SetLeftExpanded(true)
	}
}

func (s *Shell) renderInlineTreeRename(tok theme.Tokens, relPath, origName string) {
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("rename-"+relPath).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8))).Children(func() {
		tb := components.TextBox(&s.renameDraft, components.TextBoxOptions{}).FillWidth()
		tb.AutoFocus()
		tb.OnTextKey(func(k ui.TextKey) bool {
			if k.Key == ui.KeyEnter && k.Mods == 0 {
				next := strings.TrimSpace(s.renameDraft)
				s.renamingRelPath = ""
				if next != "" && next != origName && s.OnVaultRename != nil {
					s.OnVaultRename(relPath, next)
				}
				return true
			}
			if k.Key == ui.KeyEscape {
				s.renamingRelPath = ""
				return true
			}
			return false
		})
	})
}

func (s *Shell) triggerVaultNewFile(folderRel string) {
	if s.OnVaultCreateFile != nil {
		s.OnVaultCreateFile(folderRel, s.ensureSelectedDate())
		return
	}
	s.triggerCreateForDate(s.ensureSelectedDate())
}

func (s *Shell) startNewFolderPrompt(parentRel string) {
	s.newFolderParent = parentRel
	s.newFolderName = ""
	s.newFolderDialogOpen = true
}

func (s *Shell) renderVaultDialogs() {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if s.newFolderDialogOpen {
		submit := func() {
			name := strings.TrimSpace(s.newFolderName)
			if name != "" && s.OnVaultCreateFolder != nil {
				s.OnVaultCreateFolder(s.newFolderParent, name)
				s.newFolderDialogOpen = false
			}
		}
		if s.IsMobileLayout() {
			ui.Overlay(func() {
				t := c.Theme()
				// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
				topSafe, rightSafe, bottomSafe, leftSafe := c.SafeArea()
				s.renderMobileSwipeBackContainer("mb-newfolder-root", tok, func() {
					s.newFolderDialogOpen = false
				}, func() {
					// TODO(mygo 1.0): .Padding(t.Space(2) + topSafe) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .MinHeight(t.Space(12) + topSafe) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe), style.MinHeight(t.Space(12)+topSafe), style.Align(style.Center), style.Gap(t.Space(2)), style.Background(tok.Surface)).Children(func() {
						// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
						if components.Button(c.Key("mb-nf-cancel"), "取消", components.ButtonGhost).Shrink(0).Clicked() {
							s.newFolderDialogOpen = false
						}
						// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("新建项目文件夹").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
						if components.Button(c.Key("mb-nf-create"), "创建", components.ButtonPrimary).Shrink(0).Clicked() {
							submit()
						}
					})
					// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
					// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(4), t.Space(4)+rightSafe, t.Space(6)+bottomSafe, t.Space(4)+leftSafe), style.Gap(t.Space(2))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("项目或课题名称").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
						tb := components.TextBox(c.Key("mb-nf-input"), &s.newFolderName, components.TextBoxOptions{}).
							Placeholder("输入项目或课题名称").FillWidth()
						tb.AutoFocus()
						tb.OnTextKey(func(k ui.TextKey) bool {
							if k.Key == ui.KeyEnter && k.Mods == 0 {
								submit()
								return true
							}
							return false
						})
					})
				})
			})
			return
		}
		open := s.newFolderDialogOpen
		components.Dialog(&open, components.DialogOptions{Label: "新建项目文件夹"}, func(panel ui.Element) {
			panel.Width(float32(tok.Spacing48) * 7.5).Gap(float32(tok.Spacing12)).Children(func() {
				components.Text("新建项目文件夹").FontSize(float32(tok.TextSection)).Bold().TextColor(tok.Text)
				tb := components.TextBox(&s.newFolderName, components.TextBoxOptions{}).Placeholder("输入项目或课题名称").FillWidth()
				tb.AutoFocus()
				tb.OnTextKey(func(k ui.TextKey) bool {
					if k.Key == ui.KeyEnter && k.Mods == 0 {
						submit()
						return true
					}
					return false
				})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
					if components.Button("取消", components.ButtonGhost).Clicked() {
						open = false
					}
					if components.Button("创建", components.ButtonPrimary).Clicked() {
						submit()
					}
				})
			})
		})
		s.newFolderDialogOpen = open
	}

	s.renderVaultLauncherDialog()
	if s.VaultSettingsOpen {
		s.renderObsidianSettingsDialog()
	}
	_ = fmt.Sprintf
}
