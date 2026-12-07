package shell

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"
	"github.com/oneo-me/onevra/source/shells/sidebar"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
)

type hotkeySpec struct {
	ID      string
	Action  string
	Group   string
	Default string
}

var defaultHotkeySpecs = []hotkeySpec{
	{ID: "cmd.palette", Action: "打开命令面板 / 快速切换实验", Group: "导航", Default: "Ctrl+K / Ctrl+O"},
	{ID: "nav.global_search", Action: "全局全文搜索 Vault", Group: "导航", Default: "Ctrl+Shift+F"},
	{ID: "vault.new_exp", Action: "新建实验", Group: "导航", Default: "Ctrl+N"},
	{ID: "nav.calendar", Action: "实验日程主页", Group: "导航", Default: "Ctrl+1"},
	{ID: "nav.back", Action: "后退", Group: "导航", Default: "Alt+←"},
	{ID: "nav.forward", Action: "前进", Group: "导航", Default: "Alt+→"},
	{ID: "nav.left_sidebar", Action: "切换左侧栏", Group: "工作区", Default: "Ctrl+B"},
	{ID: "nav.right_drawer", Action: "切换右侧栏", Group: "工作区", Default: "Ctrl+Shift+R"},
	{ID: "pane.split_right", Action: "向右分屏", Group: "工作区", Default: "Ctrl+\\"},
	{ID: "tab.close", Action: "关闭标签页", Group: "工作区", Default: "Ctrl+W"},
	{ID: "doc.toggle_mode", Action: "切换编辑 / 阅读", Group: "编辑器", Default: "Ctrl+E"},
	{ID: "doc.undo", Action: "撤销", Group: "编辑器", Default: "Ctrl+Z"},
	{ID: "doc.redo", Action: "重做", Group: "编辑器", Default: "Ctrl+Y"},
	{ID: "tree.rename", Action: "重命名", Group: "文件树", Default: "F2"},
	{ID: "tree.delete", Action: "移入回收站", Group: "文件树", Default: "Del"},
	{ID: "app.settings", Action: "打开设置", Group: "系统", Default: "Ctrl+,"},
}

func (s *Shell) ensureSettingsDefaults() {
	if s.ThemeSource == "" {
		s.ThemeSource = "system"
	}
	s.SyncThemeLook(nil)
	if s.Density == "" {
		s.Density = theme.DensityDefault
	}
	if s.DefaultOpenMode == "" {
		s.DefaultOpenMode = "edit"
	}
	if s.DefaultPlateFormat == 0 {
		s.DefaultPlateFormat = 96
	}
	if s.DefaultExcessPct == 0 {
		s.DefaultExcessPct = 10
	}
	s.ensureSyncDefaults()
	s.EnsureMobileDefaults()
	if s.Hotkeys == nil {
		s.Hotkeys = map[string]string{}
	}
	for _, spec := range defaultHotkeySpecs {
		if strings.TrimSpace(s.Hotkeys[spec.ID]) == "" {
			s.Hotkeys[spec.ID] = spec.Default
		}
	}
}

func (s *Shell) ensureSyncDefaults() {
	s.SyncSettings.Provider = NormalizeSyncProvider(s.SyncSettings.Provider)
	if !s.syncPrefsInited {
		s.syncPrefsInited = true
		if s.SyncSettings.ImagePolicy == "" && s.SyncSettings.ImageThresholdMB == 0 && s.SyncSettings.Endpoint == "" && !s.SyncSettings.Enabled {
			s.SyncSettings.WiFiOnlyOriginals = true
		}
		if s.SyncSettings.AutoIntervalMin == 0 && s.SyncSettings.Endpoint == "" && !s.SyncSettings.Enabled {
			s.SyncSettings.AutoIntervalMin = 5
		}
		if strings.TrimSpace(s.SyncSettings.RemotePath) == "" {
			s.SyncSettings.RemotePath = "/AsterLab"
		}
	}
	s.SyncSettings.ImagePolicy = NormalizeImagePolicy(s.SyncSettings.ImagePolicy)
	switch s.SyncSettings.ImageThresholdMB {
	case 1, 2, 5, 10:
	default:
		s.SyncSettings.ImageThresholdMB = 2
	}
}

func (s *Shell) saveSyncSettings() {
	s.ensureSyncDefaults()
	s.notifySettingsChanged()
	if s.OnSaveSyncSettings != nil {
		s.OnSaveSyncSettings()
	}
}

func (s *Shell) notifySettingsChanged() {
	if s.OnSettingsChanged != nil {
		s.OnSettingsChanged()
	}
}

// HotkeyDisplay returns the active shortcut badge text for a command ID.
func (s *Shell) HotkeyDisplay(id string) string {
	s.ensureSettingsDefaults()
	if v := strings.TrimSpace(s.Hotkeys[id]); v != "" {
		return v
	}
	for _, spec := range defaultHotkeySpecs {
		if spec.ID == id {
			return spec.Default
		}
	}
	return ""
}

func (s *Shell) renderObsidianSettingsDialog() {
	c := ui.Current()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if s.IsMobileLayout() {
		extra := s.mobileExtra()
		if !s.VaultSettingsOpen {
			extra.mobileSettingsLastOpen = false
			extra.mobileSettingsDetail = false
			return
		}
		s.ensureSettingsDefaults()
		if !extra.mobileSettingsLastOpen {
			extra.mobileSettingsLastOpen = true
			extra.mobileSettingsDetail = strings.TrimSpace(s.SettingsView.Category) != ""
		}
		tok := theme.GetTokens(c.Theme())
		ui.Overlay(func() {
			s.renderMobileSettingsPage(tok, extra)
		})
		return
	}
	if !s.VaultSettingsOpen {
		return
	}
	s.ensureSettingsDefaults()
	t := c.Theme()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, h := c.Size()
	if w <= 0 {
		w = 1080
	}
	if h <= 0 {
		h = 720
	}
	var inset float32 = 20
	if s.window != nil {
		inset = sidebar.HeaderHeight()
	}
	width := min(t.Space(205), w*0.9, max(0, w-2*inset))
	height := min(t.Space(175), h*0.86)
	narrow := width < t.Space(170) || s.IsMobileLayout()

	open := s.VaultSettingsOpen
	tok := theme.GetTokens(t)
	ui.Box().Key("obsidian-settings-dlg").Children(func() {
		components.Dialog(&open, components.DialogOptions{Label: "设置", Inset: inset}, func(panel ui.Element) {
			panel.Width(width).Height(height).Padding(0).Gap(0).Clip().
				Transition(theme.ModalDialogTransition())
			kit.ApplyElevation(panel, tok, kit.ElevationModal)
			components.Settings(&s.SettingsView, s.obsidianSettingsCategories(), components.SettingsOptions{
				Narrow:            narrow,
				Title:             "设置",
				SearchPlaceholder: "搜索设置…",
				CategoryLabel:     "设置",
				ResultsTitle:      "搜索结果",
				EmptyText:         "无匹配项",
				Close: func() {
					open = false
				},
			})
		})
	})
	s.VaultSettingsOpen = open
}

func (s *Shell) renderMobileSettingsPage(tok theme.Tokens, extra *mobileExtraState) {
	c := ui.Current()
	ui.Overlay(func() {
		t := c.Theme()
		// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
		topSafe, rightSafe, bottomSafe, leftSafe := c.SafeArea()
		if s.SettingsView.Category == "hotkeys" {
			s.SettingsView.Category = ""
			extra.mobileSettingsDetail = false
		}
		cats := s.obsidianSettingsCategories()
		query := strings.TrimSpace(s.SettingsView.Query)
		searching := query != ""

		selected := -1
		for i, cat := range cats {
			if cat.ID == s.SettingsView.Category && cat.Placeholder == nil {
				selected = i
				break
			}
		}
		if selected < 0 && len(cats) > 0 && extra.mobileSettingsDetail {
			for i, cat := range cats {
				if cat.Placeholder == nil {
					selected = i
					s.SettingsView.Category = cat.ID
					break
				}
			}
		}

		pageTitle := "设置"
		if extra.mobileSettingsDetail && !searching && selected >= 0 && selected < len(cats) {
			pageTitle = cats[selected].Title
		}

		onRootBack := func() {
			s.VaultSettingsOpen = false
			extra.mobileSettingsLastOpen = false
			extra.mobileSettingsDetail = false
		}
		onDetailBack := func() {
			extra.mobileSettingsDetail = false
			s.SettingsView.Category = ""
			s.SettingsView.Query = ""
		}
		subPageOpen := extra.mobileSettingsDetail || searching

		var rootSwipe func()
		if !subPageOpen {
			rootSwipe = onRootBack
		}
		s.renderMobileSwipeBackContainer("mb-settings-root", tok, rootSwipe, func() {
			stack := ui.Box().Key("mb-settings-stack").Style(style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Clip))
			stack.Children(func() {
				// Level 1: Obsidian Mobile Grouped Settings Home (recedes left with iOS parallax when sub-page pushes in).
				// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				parentBox := ui.Column().Key("mb-settings-parent").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.Canvas))
				theme.ApplyParentParallaxRecede(parentBox, subPageOpen)
				if subPageOpen {
					parentBox.IgnoreInput(true).AccessHidden(true)
				}
				parentBox.Children(func() {
					// TODO(mygo 1.0): .Padding(t.Space(2) + topSafe) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .MinHeight(t.Space(12) + topSafe) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe), style.MinHeight(t.Space(12)+topSafe), style.Align(style.Center), style.Gap(t.Space(2)), style.Background(tok.Surface)).Children(func() {
						// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(lucide.Settings()).Size(float32(tok.IconMd), float32(tok.IconMd)).Style(style.TextColor(tok.Accent))
						components.Text("设置").FontSize(float32(tok.TextSection)).Bold().TextColor(tok.Text).
							Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
						// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
						doneBtn := components.Button(c.Key("mb-set-close"), "完成", components.ButtonGhost).Label("关闭设置").Shrink(0)
						if doneBtn.Clicked() {
							onRootBack()
						}
					})

					// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(2), t.Space(4)+rightSafe, t.Space(3), t.Space(4)+leftSafe), style.Background(tok.Surface)).Children(func() {
						components.TextBox(c.Key("mb-set-search"), &s.SettingsView.Query, components.TextBoxOptions{
							LeadingIcon: lucide.Search(),
						}).Placeholder("搜索设置…").FillWidth()
					})
					// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

					ui.ScrollView().Key("mb-set-home-scroll").Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
						// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(t.Space(5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(4), t.Space(4)+rightSafe, t.Space(8)+bottomSafe, t.Space(4)+leftSafe), style.Gap(t.Space(5))).Children(func() {
							var workspaceCats, systemCats []components.SettingsCategory
							for _, cat := range cats {
								if cat.Placeholder != nil {
									continue
								}
								if cat.ID == "about" {
									systemCats = append(systemCats, cat)
								} else {
									workspaceCats = append(workspaceCats, cat)
								}
							}

							renderGroup := func(groupTitle string, list []components.SettingsCategory) {
								if len(list) == 0 {
									return
								}
								// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
									components.Text(groupTitle).FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted).
										Padding(0, t.Space(1))
									// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Column().Style(style.Width(style.Fill), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Overflow(style.Clip)).Children(func() {
										for i, cat := range list {
											cat := cat
											if i > 0 {
												// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
											}
											// TODO(mygo 1.0): .MinHeight(float32(tok.Spacing48) + t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											row := ui.ButtonBase().Key("mb-set-cat-"+cat.ID).Label(cat.Title).
												Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)+t.Space(1)), style.Padding(t.Space(3), t.Space(4)), style.Background(tok.Surface), style.Justify(style.Start)).
												OnClick(func() {
													mygo.Haptics.Selection()
													s.SettingsView.Category = cat.ID
													s.SettingsView.Query = ""
													extra.mobileSettingsDetail = true
												})
											theme.ApplyTactilePress(row)
											row.Children(func() {
												// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(3))).Children(func() {
													if cat.Icon != nil {
														kit.IconBox(tok, cat.Icon, tok.Accent)
													}
													// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													ui.Text(cat.Title).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
													if hint := s.mobileSettingsCategoryHint(cat.ID); hint != "" {
														// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
														// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
														ui.Text(hint).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
													}
													// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													ui.Icon(lucide.ChevronRight()).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(tok.TextMuted))
												})
											})
										}
									})
								})
							}

							renderGroup("工作区", workspaceCats)
							renderGroup("系统", systemCats)
						})
					})
				})

				// Level 2: Pushed Sub-Page / Search Results (slides in from right over receding parent).
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if subPageOpen {
					s.renderMobileSwipeBackContainer("mb-settings-detail", tok, onDetailBack, func() {
						// TODO(mygo 1.0): .Padding(t.Space(2) + topSafe) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .MinHeight(t.Space(12) + topSafe) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe), style.MinHeight(t.Space(12)+topSafe), style.Align(style.Center), style.Gap(t.Space(2)), style.Background(tok.Surface)).Children(func() {
							// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .MinHeight(t.Space(9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							backBtn := ui.ButtonBase().Key("mb-set-back").Label("返回设置").
								Style(style.Padding(t.Space(1), t.Space(2)), style.Radius(float32(tok.ControlRadius)), style.Background(style.Transparent), style.MinHeight(t.Space(9)), style.Align(style.Center), style.Justify(style.Center)).
								OnClick(func() {
									mygo.Haptics.Selection()
									onDetailBack()
								})
							backBtn.Children(func() {
								// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
									// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Icon(lucide.ChevronLeft()).Size(float32(tok.IconMd), float32(tok.IconMd)).Style(style.TextColor(tok.Accent))
									// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text("设置").Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Accent), style.SingleLine(true))
								})
							})

							components.Text(pageTitle).FontSize(float32(tok.TextSection)).Bold().TextColor(tok.Text).
								Grow(1).MinWidth(0).SingleLine().Ellipsis("…")

							doneBtn := components.Button(c.Key("mb-set-detail-close"), "完成", components.ButtonGhost).Label("关闭设置").Shrink(0)
							if doneBtn.Clicked() {
								onRootBack()
							}
						})

						if searching {
							// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(2), t.Space(4)+rightSafe, t.Space(3), t.Space(4)+leftSafe), style.Background(tok.Surface)).Children(func() {
								components.TextBox(c.Key("mb-set-search-detail"), &s.SettingsView.Query, components.TextBoxOptions{
									LeadingIcon: lucide.Search(),
								}).Placeholder("搜索设置…").FillWidth()
							})
						}
						// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

						s.renderMobileSettingsResultsList(tok, cats, selected, searching, topSafe, rightSafe, bottomSafe, leftSafe)
					})
				}
			})
		})
	})
}

func (s *Shell) mobileSettingsCategoryHint(catID string) string {
	switch catID {
	case "vault", "files":
		p := strings.TrimRight(strings.TrimSpace(s.VaultPathInput), `/\`)
		if p == "" {
			return ""
		}
		if idx := strings.LastIndexAny(p, `/\`); idx >= 0 && idx+1 < len(p) {
			return p[idx+1:]
		}
		return p
	case "sync":
		prov := NormalizeSyncProvider(s.SyncSettings.Provider)
		if strings.TrimSpace(s.SyncState.LastSyncText) != "" && (strings.TrimSpace(s.SyncSettings.Endpoint) != "" || s.SyncSettings.OAuthAuthorized) {
			return s.SyncState.LastSyncText
		}
		switch prov {
		case SyncProviderOneDrive:
			if s.SyncSettings.OAuthAuthorized {
				return "OneDrive"
			}
		case SyncProviderGDrive:
			if s.SyncSettings.OAuthAuthorized {
				return "Google Drive"
			}
		default:
			if strings.TrimSpace(s.SyncSettings.Endpoint) != "" {
				return "WebDAV"
			}
		}
		return "未配置"
	case "appearance":
		switch s.ThemeSource {
		case "dark":
			return "深色"
		case "light":
			return "浅色"
		default:
			return "跟随系统"
		}
	case "about":
		return "AsterLab"
	default:
		return ""
	}
}

func (s *Shell) renderMobileSettingsResultsList(

	tok theme.Tokens,
	cats []components.SettingsCategory,
	selected int,
	searching bool,
	topSafe, rightSafe, bottomSafe, leftSafe float32,
) {
	c := ui.Current()
	t := c.Theme()
	_ = topSafe
	results := components.SearchSettings(cats, s.SettingsView.Query)
	scrollKey := "mb-set-scroll-search"
	if !searching && selected >= 0 && selected < len(cats) {
		scrollKey = "mb-set-scroll-" + cats[selected].ID
	}
	ui.ScrollView().Key(scrollKey).Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
		// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(3), t.Space(4)+rightSafe, t.Space(8)+bottomSafe, t.Space(4)+leftSafe), style.Gap(t.Space(3))).Children(func() {
			count, lastCat, lastGroup := 0, -1, -1
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, res := range results {
				if !searching && res.Category != selected {
					continue
				}
				cat := cats[res.Category]
				grp := cat.Groups[res.Group]
				it := grp.Items[res.Item]
				if lastCat != res.Category && searching {
					components.Text(cat.Title).FontSize(float32(tok.TextSection)).Bold().TextColor(tok.Text)
				}
				if (lastCat != res.Category || lastGroup != res.Group) && (grp.Title != "" || grp.Actions != nil) {
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2)), style.Padding(t.Space(1), 0, 0, 0)).Children(func() {
						components.Text(grp.Title).FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted).Grow(1).MinWidth(0)
						if grp.Actions != nil {
							grp.Actions()
						}
					})
				}
				lastCat, lastGroup = res.Category, res.Group
				count++
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				itemCard := ui.Column().Key("mb-set-it-"+cat.ID+"-"+grp.ID+"-"+it.ID).Style(style.Width(style.Fill), style.Gap(t.Space(2)))
				if it.ID != "mobile-toolbar-customize" {
					// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
					itemCard.Padding(t.Space(3)).Radius(float32(tok.PanelRadius)).
						Background(tok.Elevated).Border(1, tok.Border)
				}
				itemCard.Children(func() {
					if it.Content != nil {
						it.Content()
						return
					}
					if it.Title != "" || it.Description != "" || it.DescriptionContent != nil {
						// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
							if it.Title != "" {
								components.Text(it.Title).FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text)
							}
							switch {
							case it.DescriptionContent != nil:
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.RichText(func() {
									it.DescriptionContent()
								}).Style(style.Width(style.Fill), style.TextColor(tok.TextMuted), style.FontSize(float32(tok.TextMeta)), style.Wrap(true))
							case it.Description != "":
								components.Text(it.Description).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
							}
						})
					}
					if it.Build != nil {
						it.Build()
					}
				})
			}
			if count == 0 {
				kit.EmptyStateCard(tok, kit.EmptyStateProps{
					Icon:        lucide.Search(),
					Title:       "无匹配设置项",
					Hint:        "尝试更换关键词或清空搜索词查看全部设置。",
					ActionLabel: "清空搜索",
					OnAction: func() {
						s.SettingsView.Query = ""
					},
				})
			}
		})
	})
}

func (s *Shell) obsidianSettingsCategories() []components.SettingsCategory {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	isMobile := s.IsMobileLayout()
	isMobileOS := runtime.GOOS == "ios" || runtime.GOOS == "android"

	applyThemeChoice := func(choice string) {
		s.ThemeSource = choice
		if s.window != nil {
			switch choice {
			case "light":
				mygo.Theme.SetSource(mygo.ThemeLight)
			case "dark":
				mygo.Theme.SetSource(mygo.ThemeDark)
			default:
				mygo.Theme.SetSource(mygo.ThemeSystem)
			}
		}
		s.notifySettingsChanged()
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
	}

	vaultCat := components.SettingsCategory{
		ID:      "vault",
		Title:   "文件与库",
		Section: "工作区",
		Icon:    lucide.FolderOpen(),
		Groups: []components.SettingsGroup{
			{
				ID:    "vault-location",
				Title: "实验库",
				Items: []components.SettingsItem{
					{
						ID:       "vault-path",
						Title:    "当前库路径",
						Keywords: []string{"vault", "path", "目录", "路径", "切换"},
						Stacked:  true,
						Build: func() {
							c := ui.Current()
							// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
							if s.IsMobileLayout() {
								t := c.Theme()
								// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
									components.TextBox(&s.VaultPathInput, components.TextBoxOptions{}).
										Placeholder("选择本地实验库目录").FillWidth()
									// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(t.Space(2)), style.Align(style.Center)).Children(func() {
										if s.OnPickVaultPath != nil && components.Button("浏览…", components.ButtonOutline).Clicked() {
											if picked := strings.TrimSpace(s.OnPickVaultPath()); picked != "" {
												s.VaultPathInput = picked
												if s.OnSwitchVaultPath != nil {
													s.OnSwitchVaultPath(picked)
												}
											}
										}
										if components.Button("切换", components.ButtonSecondary).Clicked() && s.OnSwitchVaultPath != nil {
											s.OnSwitchVaultPath(strings.TrimSpace(s.VaultPathInput))
											s.VaultSettingsOpen = false
										}
										if components.Button("切换 / 新建实验库", components.ButtonOutline).Clicked() {
											s.VaultSettingsOpen = false
											s.openVaultLauncher()
										}
									})
								})
								return
							}
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
								ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
									components.TextBox(&s.VaultPathInput, components.TextBoxOptions{}).
										Placeholder("选择本地实验库目录")
								})
								if s.OnPickVaultPath != nil && components.Button("浏览…", components.ButtonOutline).Clicked() {
									if picked := strings.TrimSpace(s.OnPickVaultPath()); picked != "" {
										s.VaultPathInput = picked
										if s.OnSwitchVaultPath != nil {
											s.OnSwitchVaultPath(picked)
										}
									}
								}
								if components.Button("切换", components.ButtonSecondary).Clicked() && s.OnSwitchVaultPath != nil {
									s.OnSwitchVaultPath(strings.TrimSpace(s.VaultPathInput))
									s.VaultSettingsOpen = false
								}
								if s.OnRevealInExplorer != nil && components.Button("打开目录", components.ButtonOutline).Clicked() {
									s.OnRevealInExplorer("")
								}
							})
						},
					},
					{
						ID:       "hide-assets",
						Title:    "隐藏 assets 文件夹",
						Keywords: []string{"assets", "隐藏", "附件", "树"},
						Build: func() {
							if components.Switch(&s.HideAssetsInTree, "隐藏 assets", components.SwitchOptions{HideLabel: true}).Changed() {
								if s.OnToggleHideAssets != nil {
									s.OnToggleHideAssets(s.HideAssetsInTree)
								}
								s.notifySettingsChanged()
							}
						},
					},
					{
						ID: "auto-archive-assets",
						Title: func() string {
							if isMobile {
								return "拍照与插入图片自动存至 ./assets/"
							}
							return "粘贴或拖入图片自动存至 ./assets/"
						}(),
						Keywords: []string{"paste", "drag", "assets", "图片", "相对路径", "拍照"},
						Build: func() {
							if components.Switch(&s.AutoArchiveAssets, "自动存至 assets", components.SwitchOptions{HideLabel: true}).Changed() {
								s.notifySettingsChanged()
							}
						},
					},
					{
						ID:       "default-proj",
						Title:    "新建实验默认位置",
						Keywords: []string{"project", "folder", "默认", "新建", "项目"},
						Build: func() {
							c := ui.Current()
							choices := append([]string{"", "/"}, s.VaultFolders...)
							sel := components.Select(&s.DefaultProjectDir)
							labelFor := func(v string) string {
								switch v {
								case "":
									return "上次所在项目"
								case "/":
									return "库根目录"
								default:
									return v
								}
							}
							if s.IsMobileLayout() {
								sel.Trigger.FillWidth().Children(func() {
									components.Text(labelFor(s.DefaultProjectDir)).SingleLine().Ellipsis("…")
								})
							} else {
								sel.Trigger.MinWidth(c.Theme().Space(36)).Shrink(0).Children(func() {
									components.Text(labelFor(s.DefaultProjectDir)).SingleLine().Ellipsis("…")
								})
							}
							sel.Popup(func(panel ui.Element) {
								for _, ch := range choices {
									ch := ch
									sel.Item(ch).Children(func() {
										components.Text(labelFor(ch)).SingleLine()
									})
								}
							})
							if sel.Trigger.Changed() {
								s.notifySettingsChanged()
							}
						},
					},
				},
			},
			{
				ID:    "vault-trash",
				Title: "文件恢复",
				Items: []components.SettingsItem{
					{
						ID:       "trash-restore-list",
						Title:    "回收站",
						Keywords: []string{"trash", "restore", "回收站", "恢复", "删除"},
						Stacked:  len(s.TrashItems) > 0,
						Build: func() {
							if len(s.TrashItems) == 0 {
								components.Text("空").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).SingleLine().Shrink(0)
								return
							}
							isMobile := s.IsMobileLayout()
							rowPad := float32(tok.Spacing4)
							rowBg := tok.Elevated
							if isMobile {
								rowPad = float32(tok.Spacing8)
								rowBg = tok.Surface
							}
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
								limit := len(s.TrashItems)
								if limit > 8 {
									limit = 8
								}
								// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
								for i := 0; i < limit; i++ {
									it := s.TrashItems[i]
									// TODO(mygo 1.0): .Padding(rowPad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(rowBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Key("trash-it-"+it.TrashName).Style(style.Width(style.Fill), style.Align(style.Center), style.Padding(rowPad, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(rowBg), style.Gap(float32(tok.Spacing8))).Children(func() {
										ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
											components.Text(it.OrigRel).FontSize(float32(tok.TextBody)).TextColor(tok.Text).SingleLine().Ellipsis("…")
											components.Text(it.DeletedAt.Format("2006-01-02 15:04")).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).FontFeatures("tnum")
										})
										if components.Button("还原", components.ButtonSecondary).Clicked() && s.OnVaultRestoreTrash != nil {
											s.OnVaultRestoreTrash(it.TrashName)
										}
									})
								}
							})
						},
					},
					{
						ID:          "snapshot-recovery-list",
						Title:       "历史版本快照",
						Description: "自动保留最近 20 个本地快照",
						Keywords:    []string{"snapshot", "recovery", "history", "文件恢复", "快照", "历史版本", "恢复"},
						Stacked:     len(s.CurrentSnapshots) > 0,
						Build: func() {
							if s.CurrentDocRelPath == "" {
								components.Text("需打开实验").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).SingleLine().Shrink(0)
								return
							}
							if len(s.CurrentSnapshots) == 0 {
								components.Text("暂无快照").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).SingleLine().Shrink(0)
								return
							}
							isMobile := s.IsMobileLayout()
							rowPad := float32(tok.Spacing4)
							rowBg := tok.Elevated
							if isMobile {
								rowPad = float32(tok.Spacing8)
								rowBg = tok.Surface
							}
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
								limit := len(s.CurrentSnapshots)
								if limit > 8 {
									limit = 8
								}
								// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
								for i := 0; i < limit; i++ {
									sn := s.CurrentSnapshots[i]
									// TODO(mygo 1.0): .Padding(rowPad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(rowBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Key("snap-"+sn.ID).Style(style.Width(style.Fill), style.Align(style.Center), style.Padding(rowPad, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(rowBg), style.Gap(float32(tok.Spacing8))).Children(func() {
										ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
											components.Text(sn.CreatedAt.Format("2006-01-02 15:04:05")).FontSize(float32(tok.TextBody)).TextColor(tok.Text).FontFeatures("tnum")
											components.Text(fmt.Sprintf("%d B · %s", sn.Size, sn.RelPath)).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).SingleLine().Ellipsis("…").FontFeatures("tnum")
										})
										if components.Button("恢复此版本", components.ButtonSecondary).Clicked() && s.OnRestoreSnapshot != nil {
											s.OnRestoreSnapshot(s.CurrentDocRelPath, sn.ID)
										}
									})
								}
							})
						},
					},
					{
						ID:          "vault-backup-zip",
						Title:       "整库备份与恢复",
						Description: "导出包含全部实验、附件与库存台账的 .zip 备份，或从备份压缩包恢复整库",
						Keywords:    []string{"backup", "restore", "zip", "备份", "恢复", "整库", "导出"},
						Stacked:     true,
						Build: func() {
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
								if components.Button("导出整库 .zip 备份", components.ButtonSecondary).Clicked() && s.OnVaultBackupZip != nil {
									s.OnVaultBackupZip()
								}
								if components.Button("从 .zip 恢复整库", components.ButtonOutline).Clicked() && s.OnVaultRestoreZip != nil {
									s.OnVaultRestoreZip()
								}
							})
						},
					},
				},
			},
		},
	}

	var mobileItems []components.SettingsItem
	if !isMobileOS {
		mobileItems = append(mobileItems, components.SettingsItem{
			ID:       "mobile-preview",
			Title:    "移动端单栏预览",
			Keywords: []string{"mobile", "android", "ios", "touch", "移动端", "自适应"},
			Build: func() {
				if components.Switch(&s.ForceMobilePreview, "移动预览模式", components.SwitchOptions{HideLabel: true}).Changed() {
					s.MobileDrawer = ""
					s.MobileTabSwitcherOpen = false
				}
			},
		})
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if s.ForceMobilePreview || isMobile {
		mobileItems = append(mobileItems,
			components.SettingsItem{
				ID:       "mobile-pull-action",
				Title:    "顶部下拉快捷动作",
				Keywords: []string{"pull", "quick action", "下拉", "快捷手势", "命令面板"},
				Build: func() {
					labels := map[string]string{
						"palette": "命令面板",
						"new_exp": "新建实验",
						"calc":    "速算与计时",
						"tree":    "实验库",
					}
					sel := components.Select(&s.MobilePullAction)
					sel.Trigger.Children(func() {
						components.Text(firstNonEmptyStr(labels[s.MobilePullAction], "命令面板")).SingleLine()
					})
					sel.Popup(func(ui.Element) {
						for _, opt := range []string{"palette", "new_exp", "calc", "tree"} {
							opt := opt
							sel.Item(opt).Children(func() {
								components.Text(labels[opt]).SingleLine()
							})
						}
					})
					if sel.Trigger.Changed() {
						mygo.Haptics.Selection()
						s.notifySettingsChanged()
					}
				},
			},
			components.SettingsItem{
				ID:       "mobile-autohide-dock",
				Title:    "滚动时自动收起底栏",
				Keywords: []string{"autohide", "dock", "scroll", "悬浮", "底栏"},
				Build: func() {
					if components.Switch(&s.MobileAutoHideDock, "自动隐藏底栏", components.SwitchOptions{HideLabel: true}).Changed() {
						if !s.MobileAutoHideDock {
							s.MobileDockHidden = false
						}
						s.notifySettingsChanged()
					}
				},
			},
			components.SettingsItem{
				ID:       "mobile-edit-toolbar",
				Title:    "编辑态显示底部工具条",
				Keywords: []string{"toolbar", "edit", "mobile", "工具栏", "编辑"},
				Build: func() {
					if components.Switch(&s.MobileEditToolbar, "移动编辑工具条", components.SwitchOptions{HideLabel: true}).Changed() {
						s.MobileDockForceNav = false
						s.notifySettingsChanged()
					}
				},
			},
			components.SettingsItem{
				ID:       "mobile-toolbar-customize",
				Title:    "自定义移动端编辑工具栏",
				Keywords: []string{"toolbar", "customize", "order", "visible", "工具栏", "排序", "显隐", "移动端"},
				Stacked:  true,
				Build: func() {
					c := ui.Current()
					specs := s.MobileToolbarOrderedSpecs()
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							components.Text(fmt.Sprintf("共 %d 项", len(specs))).
								FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).FontFeatures("tnum").Grow(1).MinWidth(0)
							if components.Button("恢复默认工具栏", components.ButtonGhost).Clicked() {
								mygo.Haptics.Selection()
								s.ResetMobileToolbarConfig()
							}
						})
						// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Width(style.Fill), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Overflow(style.Clip)).Children(func() {
							isMobile := s.IsMobileLayout()
							// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
							for idx, spec := range specs {
								idx := idx
								spec := spec
								vis := s.IsMobileToolbarActionVisible(spec.ID)
								if idx > 0 {
									// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
								}
								// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Key("mb-tb-cfg-"+spec.ID).Style(style.Width(style.Fill), style.Align(style.Center), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Background(tok.Surface), style.Gap(float32(tok.Spacing8))).Children(func() {
									kit.IconBox(tok, spec.Icon, tok.Text)
									if isMobile {
										ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
											components.Text(spec.Label).FontSize(float32(tok.TextData)).Bold().TextColor(tok.Text).
												SingleLine().Ellipsis("…")
											components.Text(spec.Group).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).
												SingleLine()
										})
									} else {
										components.Text(spec.Label).FontSize(float32(tok.TextData)).TextColor(tok.Text).
											SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
										components.Badge(spec.Group, components.BadgeOptions{Tone: components.BadgeNeutral})
									}
									// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
									upBtn := components.IconButton(c.Key("mb-tb-up-"+spec.ID), lucide.ChevronUp(), "上移 "+spec.Label, components.IconButtonCompact).
										Disabled(idx == 0)
									if upBtn.Clicked() {
										mygo.Haptics.Selection()
										s.MoveMobileToolbarAction(spec.ID, -1)
									}
									dnBtn := components.IconButton(c.Key("mb-tb-dn-"+spec.ID), lucide.ChevronDown(), "下移 "+spec.Label, components.IconButtonCompact).
										Disabled(idx == len(specs)-1)
									if dnBtn.Clicked() {
										mygo.Haptics.Selection()
										s.MoveMobileToolbarAction(spec.ID, 1)
									}
									if components.Switch(c.Key("mb-tb-vis-"+spec.ID), &vis, "显示 "+spec.Label, components.SwitchOptions{HideLabel: true}).Changed() {
										mygo.Haptics.Selection()
										s.SetMobileToolbarActionVisible(spec.ID, vis)
									}
								})
							}
						})
					})
				},
			},
		)
	}

	appearanceCat := components.SettingsCategory{
		ID:      "appearance",
		Title:   "外观",
		Section: "工作区",
		Icon:    lucide.Palette(),
		Groups: []components.SettingsGroup{
			{
				ID:    "theme-group",
				Title: "界面风格",
				Items: []components.SettingsItem{
					{
						ID:       "theme-mode",
						Title:    "外观模式",
						Keywords: []string{"theme", "dark", "light", "system", "主题", "深色", "浅色"},
						Build: func() {
							c := ui.Current()
							options := []string{"system", "light", "dark"}
							names := map[string]string{"system": "跟随系统", "light": "浅色", "dark": "深色"}
							sel := components.Select(&s.ThemeSource)
							sel.Trigger.MinWidth(c.Theme().Space(32)).Shrink(0).Children(func() {
								components.Text(names[s.ThemeSource]).SingleLine()
							})
							sel.Popup(func(panel ui.Element) {
								for _, opt := range options {
									opt := opt
									sel.Item(opt).Children(func() {
										components.Text(names[opt]).SingleLine()
									})
								}
							})
							if sel.Trigger.Changed() {
								applyThemeChoice(s.ThemeSource)
							}
						},
					},
					{
						ID:       "theme-preset",
						Title:    "配色方案",
						Keywords: []string{"preset", "paper", "zinc", "warm", "配色", "画布", "冷灰", "纯白"},
						Build: func() {
							c := ui.Current()
							options := []string{theme.PresetPaper, theme.PresetZinc, theme.PresetWarm}
							names := map[string]string{
								theme.PresetPaper: "纯净白纸",
								theme.PresetZinc:  "冷银灰",
								theme.PresetWarm:  "暖润纸面",
							}
							if s.ThemePreset == "" || s.ThemePreset == "aurora" || s.ThemePreset == "obsidian" {
								s.ThemePreset = theme.PresetPaper
							}
							sel := components.Select(&s.ThemePreset)
							sel.Trigger.MinWidth(c.Theme().Space(32)).Shrink(0).Children(func() {
								components.Text(firstNonEmptyStr(names[s.ThemePreset], names[theme.PresetPaper])).SingleLine()
							})
							sel.Popup(func(panel ui.Element) {
								for _, opt := range options {
									opt := opt
									sel.Item(opt).Children(func() {
										components.Text(names[opt]).SingleLine()
									})
								}
							})
							if sel.Trigger.Changed() {
								s.SyncThemeLook()
								s.notifySettingsChanged()
								c.Invalidate()
							}
						},
					},
					{
						ID:       "liquid-glass",
						Title:    "液态玻璃",
						Keywords: []string{"glass", "liquid", "blur", "液态玻璃", "毛玻璃"},
						Build: func() {
							c := ui.Current()
							if components.Switch(&s.LiquidGlass, "液态玻璃", components.SwitchOptions{HideLabel: true}).Changed() {
								s.SyncThemeLook()
								s.notifySettingsChanged()
								c.Invalidate()
							}
						},
					},
					{
						ID:    "text-scale",
						Title: "界面缩放",
						Description: func() string {
							if isMobile {
								return "调整文字与控件显示比例"
							}
							return "快捷键 Ctrl+= / Ctrl+- / Ctrl+0"
						}(),
						Keywords: []string{"font", "scale", "zoom", "字号", "图标", "缩放"},
						Build: func() {
							c := ui.Current()
							scaleStr := fmt.Sprintf("%.2f", s.TextScale)
							if s.TextScale <= 0 {
								scaleStr = "0.00"
							}
							options := []string{"0.00", "0.90", "1.00", "1.10", "1.15", "1.25", "1.35", "1.50"}
							names := map[string]string{
								"0.00": "跟随系统",
								"0.90": "90%",
								"1.00": "100%",
								"1.10": "110%",
								"1.15": "115%",
								"1.25": "125%",
								"1.35": "135%",
								"1.50": "150%",
							}
							curLabel := names[scaleStr]
							if curLabel == "" {
								curLabel = fmt.Sprintf("%.0f%%", s.TextScale*100)
							}
							sel := components.Select(&scaleStr)
							sel.Trigger.MinWidth(c.Theme().Space(32)).Shrink(0).Children(func() {
								components.Text(curLabel).SingleLine()
							})
							sel.Popup(func(panel ui.Element) {
								for _, opt := range options {
									opt := opt
									sel.Item(opt).Children(func() {
										components.Text(names[opt]).SingleLine()
									})
								}
							})
							if sel.Trigger.Changed() {
								switch scaleStr {
								case "0.90":
									s.TextScale = 0.90
								case "1.00":
									s.TextScale = 1.00
								case "1.10":
									s.TextScale = 1.10
								case "1.15":
									s.TextScale = 1.15
								case "1.25":
									s.TextScale = 1.25
								case "1.35":
									s.TextScale = 1.35
								case "1.50":
									s.TextScale = 1.50
								default:
									s.TextScale = 0
								}
								s.SyncThemeLook()
								s.notifySettingsChanged()
								c.Invalidate()
							}
						},
					},
					{
						ID:       "ui-density",
						Title:    "界面密度",
						Keywords: []string{"density", "compact", "comfortable", "密度", "紧凑", "舒展"},
						Build: func() {
							c := ui.Current()
							s.Density = theme.NormalizeDensity(s.Density)
							options := []string{theme.DensityCompact, theme.DensityDefault, theme.DensityComfortable}
							names := map[string]string{
								theme.DensityCompact:     "紧凑",
								theme.DensityDefault:     "标准",
								theme.DensityComfortable: "舒展",
							}
							sel := components.Select(&s.Density)
							sel.Trigger.MinWidth(c.Theme().Space(32)).Shrink(0).Children(func() {
								components.Text(firstNonEmptyStr(names[s.Density], names[theme.DensityDefault])).SingleLine()
							})
							sel.Popup(func(panel ui.Element) {
								for _, opt := range options {
									opt := opt
									sel.Item(opt).Children(func() {
										components.Text(names[opt]).SingleLine()
									})
								}
							})
							if sel.Trigger.Changed() {
								s.SyncThemeLook()
								s.notifySettingsChanged()
								c.Invalidate()
							}
						},
					},
					{
						ID:       "reduce-motion",
						Title:    "减弱动效",
						Keywords: []string{"motion", "animation", "reduce", "动效", "无障碍"},
						Build: func() {
							c := ui.Current()
							if components.Switch(&s.ReduceMotion, "减弱动效", components.SwitchOptions{HideLabel: true}).Changed() {
								s.SyncThemeLook()
								s.notifySettingsChanged()
								c.Invalidate()
							}
						},
					},
				},
			},
			{
				ID:    "mobile-layout",
				Title: "紧凑与触控",
				Items: mobileItems,
			},
		},
	}

	editorCat := components.SettingsCategory{
		ID:      "editor",
		Title:   "编辑器",
		Section: "工作区",
		Icon:    lucide.SlidersHorizontal(),
		Groups: []components.SettingsGroup{
			{
				ID:    "doc-defaults",
				Title: "实验默认",
				Items: []components.SettingsItem{
					{
						ID:       "default-open-mode",
						Title:    "默认打开视图",
						Keywords: []string{"mode", "edit", "read", "编辑", "阅读", "默认"},
						Build: func() {
							// Avoid components.Tabs inside Settings Dialog (Onevra Tabs.Draw panics on Dialog Exit transition).
							// Keep Shrink(0) on container and buttons so right-hand segmented pills never clip text (FB-103901).
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							modeTrack := ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Padding(float32(tok.Spacing4)*0.5), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(2))
							theme.ApplyRecessedWell(modeTrack, tok)
							modeTrack.Children(func() {
								for _, item := range []struct{ key, lbl string }{{"edit", "编辑态"}, {"read", "阅读态"}} {
									item := item
									active := s.DefaultOpenMode == item.key || (s.DefaultOpenMode == "" && item.key == "edit")
									targetBg, fg := style.Transparent, tok.TextMuted
									if active {
										targetBg, fg = tok.Surface, tok.Text
									}
									// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Radius(tok.InnerControlRadius(tok.Spacing4 / 2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									btn := ui.ButtonBase().Key("set-open-mode-"+item.key).Label(item.lbl).
										Style(style.NoShrink(true), style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)), style.Radius(tok.InnerControlRadius(tok.Spacing4/2)))
									theme.ApplyTactilePress(btn)
									// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
									// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
									btn.Background(btn.AnimateColor("sombg", targetBg, theme.MotionMicroFade)).
										OnClick(func() {
											if item.key != s.DefaultOpenMode {
												s.DefaultOpenMode = item.key
												s.notifySettingsChanged()
											}
										})
									btn.Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										txt := ui.Text(item.lbl).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(fg), style.SingleLine(true))
										if active {
											// TODO(mygo 1.0): .Bold is an attribute now: put s.Bold(…) in the element's Style, given a signal or a function of the state
											txt.Bold()
										}
									})
								}
							})
						},
					},
					{
						ID:       "default-plate-format",
						Title:    "新孔板默认规格",
						Keywords: []string{"plate", "96", "384", "24", "孔板", "默认"},
						Build: func() {
							c := ui.Current()
							opts := []int{6, 12, 24, 48, 96, 384}
							sel := components.Select(&s.DefaultPlateFormat)
							sel.Trigger.MinWidth(c.Theme().Space(28)).Shrink(0).Children(func() {
								components.Text(fmt.Sprintf("%d 孔板", s.DefaultPlateFormat)).SingleLine()
							})
							sel.Popup(func(panel ui.Element) {
								for _, opt := range opts {
									opt := opt
									sel.Item(opt).Children(func() {
										components.Text(fmt.Sprintf("%d 孔板", opt)).SingleLine()
									})
								}
							})
							if sel.Trigger.Changed() {
								s.notifySettingsChanged()
							}
						},
					},
					{
						ID:       "default-excess",
						Title:    "配液计算默认余量",
						Keywords: []string{"excess", "calculator", "余量", "配液"},
						Build: func() {
							c := ui.Current()
							opts := []int{10, 15, 20}
							sel := components.Select(&s.DefaultExcessPct)
							sel.Trigger.MinWidth(c.Theme().Space(28)).Shrink(0).Children(func() {
								components.Text(fmt.Sprintf("+%d%%", s.DefaultExcessPct)).SingleLine()
							})
							sel.Popup(func(panel ui.Element) {
								for _, opt := range opts {
									opt := opt
									sel.Item(opt).Children(func() {
										components.Text(fmt.Sprintf("+%d%%", opt)).SingleLine()
									})
								}
							})
							if sel.Trigger.Changed() {
								s.notifySettingsChanged()
							}
						},
					},
				},
			},
		},
	}

	hotkeyGroups := []components.SettingsGroup{
		{
			ID:    "hotkeys-search",
			Title: "键位绑定",
			Actions: func() {
				if components.Button("恢复默认", components.ButtonGhost).Clicked() {
					for _, spec := range defaultHotkeySpecs {
						s.Hotkeys[spec.ID] = spec.Default
					}
					s.notifySettingsChanged()
				}
			},
			Items: func() []components.SettingsItem {
				var items []components.SettingsItem
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for _, spec := range defaultHotkeySpecs {
					spec := spec
					items = append(items, components.SettingsItem{
						ID:          "hk-" + spec.ID,
						Title:       spec.Action,
						Description: spec.Group,
						Keywords:    []string{"hotkey", "shortcut", spec.Action, spec.Group, spec.Default},
						Build: func() {
							c := ui.Current()
							cur := s.HotkeyDisplay(spec.ID)
							// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
							if s.IsMobileLayout() {
								ui.Box().Style(style.Width(style.Fill)).Children(func() {
									components.TextBox(&cur, components.TextBoxOptions{}).Placeholder(spec.Default).FillWidth()
								})
								if strings.TrimSpace(cur) != s.Hotkeys[spec.ID] && strings.TrimSpace(cur) != "" {
									s.Hotkeys[spec.ID] = strings.TrimSpace(cur)
									s.notifySettingsChanged()
								}
								return
							}
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
								// TODO(mygo 1.0): .Width(c.Theme().Space(32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(style.Width(c.Theme().Space(32))).Children(func() {
									components.TextBox(&cur, components.TextBoxOptions{}).Placeholder(spec.Default)
								})
								if strings.TrimSpace(cur) != s.Hotkeys[spec.ID] && strings.TrimSpace(cur) != "" {
									s.Hotkeys[spec.ID] = strings.TrimSpace(cur)
									s.notifySettingsChanged()
								}
							})
						},
					})
				}
				return items
			}(),
		},
	}
	hotkeysCat := components.SettingsCategory{
		ID:      "hotkeys",
		Title:   "快捷键",
		Section: "交互",
		Icon:    lucide.Keyboard(),
		Groups:  hotkeyGroups,
	}

	aboutAppItems := []components.SettingsItem{
		{
			ID:       "update-status",
			Title:    "当前版本",
			Keywords: []string{"update", "version", "release", "升级", "更新", "版本"},
			Stacked:  true,
			Build: func() {
				curVer := firstNonEmptyStr(s.AppVersion, "0.1.0-dev")
				commitStr := strings.TrimSpace(s.BuildCommit)
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Wrap(true), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
						verLabel := "v" + strings.TrimPrefix(curVer, "v")
						if commitStr != "" && commitStr != "dev" {
							verLabel += " (" + commitStr + ")"
						}
						components.Badge(verLabel)
						switch s.UpdateStatus {
						case "checking":
							components.Text("正在检查更新…").FontSize(float32(tok.TextData)).TextColor(tok.TextMuted)
						case "up_to_date":
							components.Text("已是最新版本").FontSize(float32(tok.TextData)).TextColor(tok.Success)
						case "available":
							components.Badge("发现新版本 " + s.UpdateLatestVersion)
						case "downloading":
							components.Text("正在下载更新…").FontSize(float32(tok.TextData)).TextColor(tok.Accent)
						case "restarting":
							components.Text("正在重启…").FontSize(float32(tok.TextData)).TextColor(tok.Accent)
						case "error":
							if s.UpdateErr != "" {
								components.Text(s.UpdateErr).FontSize(float32(tok.TextData)).TextColor(tok.Danger)
							}
						}
					})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Wrap(true), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
						chkBtn := components.Button("检查更新", components.ButtonSecondary)
						if s.UpdateStatus == "checking" || s.UpdateStatus == "downloading" || s.UpdateStatus == "restarting" {
							chkBtn.Disabled(true)
						}
						if chkBtn.Clicked() && s.OnCheckUpdate != nil {
							s.OnCheckUpdate()
						}
						if !isMobileOS && s.UpdateStatus == "available" && s.OnInstallUpdate != nil {
							if components.Button("立即更新并重启", components.ButtonPrimary).Clicked() {
								s.OnInstallUpdate()
							}
						}
						if s.UpdateDownloadURL != "" && s.OnOpenUpdatePage != nil {
							if components.Button("发布说明", components.ButtonGhost).Clicked() {
								s.OnOpenUpdatePage()
							}
						}
					})
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if strings.TrimSpace(s.UpdateNotes) != "" && s.UpdateStatus == "available" {
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated)).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(s.UpdateNotes).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						})
					}
				})
			},
		},
	}
	if !isMobileOS {
		aboutAppItems = append(aboutAppItems,
			components.SettingsItem{
				ID:       "update-auto-check",
				Title:    "启动时检查更新",
				Keywords: []string{"auto update", "自动检查"},
				Build: func() {
					if components.Switch(&s.UpdateAutoCheck, "自动检查", components.SwitchOptions{HideLabel: true}).Changed() {
						s.notifySettingsChanged()
					}
				},
			},
			components.SettingsItem{
				ID:       "update-prerelease",
				Title:    "接收预发布版本",
				Keywords: []string{"prerelease", "beta", "rc", "预发布"},
				Build: func() {
					if components.Switch(&s.UpdateIncludePre, "预发布", components.SwitchOptions{HideLabel: true}).Changed() {
						s.notifySettingsChanged()
					}
				},
			},
		)
	}

	aboutCat := components.SettingsCategory{
		ID:      "about",
		Title:   "关于",
		Section: "系统",
		Icon:    theme.LogoParsedSmall(),
		Groups: []components.SettingsGroup{
			{
				ID:    "app-update",
				Title: "软件版本与更新",
				Items: aboutAppItems,
			},
			{
				ID:    "diag-feedback",
				Title: "诊断与反馈",
				Items: []components.SettingsItem{
					{
						ID:    "feedback-mode",
						Title: "可视化截图标注反馈模式",
						Description: func() string {
							if isMobile {
								return "开启悬浮反馈条，随时框选截图批注并一键直传开发者"
							}
							return "开启右下角悬浮反馈条，随时红框截图批注并一键直传开发者（Ctrl+Shift+D）"
						}(),
						Keywords: []string{"feedback", "beta", "反馈模式", "截图标注", "红框"},
						Build: func() {
							if components.Switch(&s.FeedbackMode, "反馈模式", components.SwitchOptions{HideLabel: true}).Changed() {
								s.notifySettingsChanged()
							}
						},
					},
					{
						ID:          "diag-actions",
						Title:       "诊断日志与问题反馈",
						Description: "仅含脱敏日志，不含实验内容",
						Keywords:    []string{"feedback", "bug", "log", "crash", "diagnostic", "反馈", "日志", "诊断"},
						Build: func() {
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(style.Wrap(true), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
								if components.Button("导出诊断包 (.zip)", components.ButtonSecondary).Clicked() && s.OnExportDiagBundle != nil {
									s.OnExportDiagBundle()
								}
								if components.Button("反馈问题 / 建议", components.ButtonPrimary).Clicked() {
									s.FeedbackOpen = true
								}
							})
						},
					},
					{
						ID:       "stats-summary",
						Title:    "当前库统计",
						Keywords: []string{"stats", "count", "统计"},
						Build: func() {
							expCnt, tplCnt, assetCnt := 0, 0, 0
							for _, f := range s.VaultFiles {
								if f.IsTemplate {
									tplCnt++
								} else if f.IsAsset {
									assetCnt++
								} else {
									expCnt++
								}
							}
							components.Badge(fmt.Sprintf("%d 实验 · %d 模板 · %d 附件", expCnt, tplCnt, assetCnt))
						},
					},
				},
			},
		},
	}

	syncCat := s.buildSyncSettingsCategory(tok)

	cats := []components.SettingsCategory{
		vaultCat,
		syncCat,
		appearanceCat,
		editorCat,
	}
	if !isMobile {
		cats = append(cats, hotkeysCat)
	}
	cats = append(cats, aboutCat)
	return cats
}

func (s *Shell) buildSyncSettingsCategory(tok theme.Tokens) components.SettingsCategory {
	c := ui.Current()
	intervalLabels := map[int]string{
		0:  "仅手动",
		1:  "1 分钟",
		5:  "5 分钟",
		15: "15 分钟",
		30: "30 分钟",
	}
	intervalLabel := intervalLabels[s.SyncSettings.AutoIntervalMin]
	if intervalLabel == "" {
		intervalLabel = fmt.Sprintf("%d 分钟", s.SyncSettings.AutoIntervalMin)
	}

	policyMode := NormalizeImagePolicy(s.SyncSettings.ImagePolicy)
	renderPillChoice := func(keyID, label string, active bool, onClick func()) {
		bg := tok.Elevated
		fg := tok.TextMuted
		bd := tok.Border
		if active {
			bg = tok.AccentSoftBg
			fg = tok.Text
			bd = tok.BorderSelected
		}
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(bd) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		btn := ui.ButtonBase().Key(keyID).
			Label(label).
			Style(style.NoShrink(true), style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(bg), style.BorderWidth(1), style.BorderColor(bd))
		theme.ApplyTactilePress(btn)
		btn.Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			txt := ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(fg), style.SingleLine(true))
			if active {
				// TODO(mygo 1.0): .Bold is an attribute now: put s.Bold(…) in the element's Style, given a signal or a function of the state
				txt.Bold()
			}
		})
		btn.OnClick(func() {
			onClick()
		})
	}

	provider := NormalizeSyncProvider(s.SyncSettings.Provider)
	groupTitle := "WebDAV 多端同步"
	if provider == SyncProviderOneDrive {
		groupTitle = "OneDrive 云端同步"
	} else if provider == SyncProviderGDrive {
		groupTitle = "Google Drive 云端同步"
	}

	syncBackendItems := []components.SettingsItem{
		{
			ID:          "sync-provider",
			Title:       "同步后端",
			Description: "同一份清单增量协议支持 WebDAV（坚果云 / NAS）与 OneDrive / Google Drive 云盘",
			Keywords:    []string{"provider", "webdav", "onedrive", "google drive", "后端", "云盘", "网盘"},
			Stacked:     true,
			Build: func() {
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				provTrack := ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.AlignSelf(style.Start), style.Padding(float32(tok.Spacing4)*0.5), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(float32(tok.Spacing4)))
				theme.ApplyRecessedWell(provTrack, tok)
				provTrack.Children(func() {
					for _, opt := range []struct {
						key, lbl string
					}{
						{SyncProviderWebDAV, "WebDAV"},
						{SyncProviderOneDrive, "OneDrive"},
						{SyncProviderGDrive, "Google Drive"},
					} {
						opt := opt
						renderPillChoice("sync-prov-"+opt.key, opt.lbl, provider == opt.key, func() {
							s.SyncSettings.Provider = opt.key
							s.SyncSettings.OAuthPending = false
							s.SyncSettings.OAuthUserCode = ""
							s.saveSyncSettings()
						})
					}
				})
			},
		},
		{
			ID:          "sync-enabled",
			Title:       "启用多端同步",
			Description: "基于单文件清单索引增量同步，避免目录遍历触发限流",
			Keywords:    []string{"sync", "webdav", "同步", "启用", "多端"},
			Build: func() {
				if components.Switch(&s.SyncSettings.Enabled, "启用多端同步", components.SwitchOptions{HideLabel: true}).Changed() {
					s.saveSyncSettings()
				}
			},
		},
		{
			ID:       "sync-status-summary",
			Title:    "同步状态",
			Keywords: []string{"sync", "status", "状态", "同步", "待同步"},
			Stacked:  true,
			Build: func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						badgeText := "未启用"
						tone := components.BadgeNeutral
						switch {
						case len(s.SyncConflicts) > 0:
							badgeText = fmt.Sprintf("存在 %d 项冲突", len(s.SyncConflicts))
							tone = components.BadgeWarning
						case s.SyncState.Status == "error":
							badgeText = "同步异常"
							tone = components.BadgeDanger
						case s.SyncState.Status == "syncing":
							badgeText = "同步中…"
							tone = components.BadgeAccent
						case s.SyncState.Status == "synced":
							badgeText = "已同步"
							tone = components.BadgeSuccess
						case s.SyncSettings.Enabled:
							badgeText = "已就绪"
							tone = components.BadgeSuccess
						}
						kit.Badge(badgeText, components.BadgeOptions{Tone: tone})
						if strings.TrimSpace(s.SyncState.LastSyncText) != "" {
							components.Text("上次同步: " + s.SyncState.LastSyncText).
								FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).FontFeatures("tnum")
						}
						if s.SyncState.PendingCount > 0 {
							kit.Badge(fmt.Sprintf("待同步 %d 项", s.SyncState.PendingCount), components.BadgeOptions{Tone: components.BadgeWarning})
						}
					})
					if strings.TrimSpace(s.SyncState.ErrorText) != "" {
						kit.InlineBanner(tok, lucide.CircleAlert(), kit.BannerDanger, s.SyncState.ErrorText, "重试", func() {
							s.saveSyncSettings()
							if s.OnTriggerSyncNow != nil {
								s.OnTriggerSyncNow()
							}
						})
					}
				})
			},
		},
	}

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if provider == SyncProviderWebDAV {
		syncBackendItems = append(syncBackendItems,
			components.SettingsItem{
				ID:          "sync-endpoint",
				Title:       "服务器地址 (WebDAV)",
				Description: "支持坚果云、群晖 NAS、Nextcloud 与 Alist；识别坚果云后自动启用防限流保护",
				Keywords:    []string{"webdav", "url", "endpoint", "nutstore", "坚果云", "群晖", "nextcloud"},
				Stacked:     true,
				Build: func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
						prev := s.SyncSettings.Endpoint
						ui.Box().Key("sync-endpoint-box").Style(style.Width(style.Fill)).Children(func() {
							components.TextBox(&s.SyncSettings.Endpoint, components.TextBoxOptions{LeadingIcon: lucide.Cloud()}).
								Label("WebDAV 服务器地址").
								Placeholder("https://dav.jianguoyun.com/dav/")
						})
						if s.SyncSettings.Endpoint != prev {
							s.saveSyncSettings()
						}
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if s.SyncSettings.IsNutstore() {
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
								kit.Badge("坚果云自动限流保护 · 单线程并发", components.BadgeOptions{
									Tone: components.BadgeAccent,
									Icon: lucide.ShieldCheck(),
								})
							})
						}
					})
				},
			},
			components.SettingsItem{
				ID:       "sync-username",
				Title:    "用户名",
				Keywords: []string{"username", "account", "账号", "用户名"},
				Stacked:  true,
				Build: func() {
					prev := s.SyncSettings.Username
					ui.Box().Key("sync-username-box").Style(style.Width(style.Fill)).Children(func() {
						components.TextBox(&s.SyncSettings.Username, components.TextBoxOptions{}).
							Label("WebDAV 用户名").
							Placeholder("账号邮箱或用户名")
					})
					if s.SyncSettings.Username != prev {
						s.saveSyncSettings()
					}
				},
			},
			components.SettingsItem{
				ID:       "sync-password",
				Title:    "应用密码",
				Keywords: []string{"password", "secret", "token", "密码", "应用密码"},
				Stacked:  true,
				Build: func() {
					c := ui.Current()
					prev := s.SyncSettings.Password
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Box().Key("sync-password-box").Style(style.Grow(1), style.MinWidth(0)).Children(func() {
							tb := components.TextBox(&s.SyncSettings.Password, components.TextBoxOptions{LeadingIcon: lucide.Lock()}).
								Label("WebDAV 应用密码").
								Placeholder("输入 WebDAV 专用应用密码")
							if !s.syncPasswordVisible {
								tb.Password()
							}
						})
						eyeIcon := lucide.Eye()
						eyeLabel := "显示密码"
						if s.syncPasswordVisible {
							eyeIcon = lucide.EyeOff()
							eyeLabel = "隐藏密码"
						}
						// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
						if components.IconButton(c.Key("sync-password-eye"), eyeIcon, eyeLabel, components.IconButtonCompact).Clicked() {
							s.syncPasswordVisible = !s.syncPasswordVisible
						}
					})
					if s.SyncSettings.Password != prev {
						s.saveSyncSettings()
					}
				},
			},
		)
	} else {
		cloudLabel := "OneDrive"
		clientIDPlaceholder := "输入 Azure 应用 Client ID (Device Code 授权)"
		if provider == SyncProviderGDrive {
			cloudLabel = "Google Drive"
			clientIDPlaceholder = "输入 Google OAuth Desktop Client ID"
		}
		syncBackendItems = append(syncBackendItems,
			components.SettingsItem{
				ID:          "sync-oauth-client-id",
				Title:       cloudLabel + " OAuth Client ID",
				Description: "使用 RFC 8628 设备码免回调授权，仅访问应用隔离目录；Token 仅存本机系统钥匙串",
				Keywords:    []string{"oauth", "client", "onedrive", "google drive", "授权"},
				Stacked:     true,
				Build: func() {
					prev := s.SyncSettings.OAuthClientID
					ui.Box().Key("sync-oauth-cid-box").Style(style.Width(style.Fill)).Children(func() {
						components.TextBox(&s.SyncSettings.OAuthClientID, components.TextBoxOptions{LeadingIcon: lucide.KeyRound()}).
							Label(cloudLabel + " Client ID").
							Placeholder(clientIDPlaceholder)
					})
					if s.SyncSettings.OAuthClientID != prev {
						s.saveSyncSettings()
					}
				},
			},
			components.SettingsItem{
				ID:       "sync-oauth-auth",
				Title:    cloudLabel + " 账号授权",
				Keywords: []string{"auth", "login", "onedrive", "google drive", "登录", "授权"},
				Stacked:  true,
				Build: func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							if s.SyncSettings.OAuthAuthorized {
								lbl := "已授权 " + cloudLabel
								if strings.TrimSpace(s.SyncSettings.OAuthAccountHint) != "" {
									lbl += " · " + s.SyncSettings.OAuthAccountHint
								}
								kit.Badge(lbl, components.BadgeOptions{Tone: components.BadgeSuccess, Icon: lucide.ShieldCheck()})
							} else if s.SyncSettings.OAuthPending {
								kit.Badge("等待浏览器授权确认…", components.BadgeOptions{Tone: components.BadgeAccent})
							} else {
								kit.Badge("尚未授权", components.BadgeOptions{Tone: components.BadgeNeutral})
							}
						})
						if s.SyncSettings.OAuthPending && strings.TrimSpace(s.SyncSettings.OAuthUserCode) != "" {
							msg := fmt.Sprintf("请在浏览器打开 %s 并输入授权码：%s",
								firstNonEmptyStr(s.SyncSettings.OAuthVerifyURL, "验证页面"), s.SyncSettings.OAuthUserCode)
							kit.InlineBanner(tok, lucide.KeyRound(), kit.BannerInfo, msg, "", nil)
						}
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							if !s.SyncSettings.OAuthAuthorized {
								authBtn := components.Button("开始授权登录", components.ButtonPrimary)
								if s.SyncSettings.OAuthPending {
									authBtn.Disabled(true)
								}
								if authBtn.Clicked() {
									s.saveSyncSettings()
									if s.OnStartCloudOAuth != nil {
										s.OnStartCloudOAuth(provider)
									}
								}
							} else {
								if components.Button("重新授权", components.ButtonOutline).Clicked() {
									s.saveSyncSettings()
									if s.OnStartCloudOAuth != nil {
										s.OnStartCloudOAuth(provider)
									}
								}
								if components.Button("断开连接", components.ButtonGhost).Clicked() && s.OnDisconnectCloudOAuth != nil {
									s.OnDisconnectCloudOAuth(provider)
								}
							}
						})
					})
				},
			},
		)
	}

	syncBackendItems = append(syncBackendItems,
		components.SettingsItem{
			ID:       "sync-remote-path",
			Title:    "远端目录路径",
			Keywords: []string{"remote", "path", "目录", "远端"},
			Stacked:  true,
			Build: func() {
				prev := s.SyncSettings.RemotePath
				ui.Box().Key("sync-remote-path-box").Style(style.Width(style.Fill)).Children(func() {
					components.TextBox(&s.SyncSettings.RemotePath, components.TextBoxOptions{}).
						Label("远端同步目录").
						Placeholder("/AsterLab")
				})
				if s.SyncSettings.RemotePath != prev {
					s.saveSyncSettings()
				}
			},
		},
		components.SettingsItem{
			ID:       "sync-interval",
			Title:    "自动同步间隔",
			Keywords: []string{"interval", "auto", "同步间隔", "频率"},
			Build: func() {
				c := ui.Current()
				opts := []int{0, 1, 5, 15, 30}
				sel := components.Select(&s.SyncSettings.AutoIntervalMin)
				sel.Trigger.MinWidth(c.Theme().Space(32)).Shrink(0).Children(func() {
					components.Text(intervalLabel).SingleLine()
				})
				sel.Popup(func(ui.Element) {
					for _, opt := range opts {
						opt := opt
						sel.Item(opt).Children(func() {
							components.Text(intervalLabels[opt]).SingleLine()
						})
					}
				})
				if sel.Trigger.Changed() {
					s.saveSyncSettings()
				}
			},
		},
		components.SettingsItem{
			ID:       "sync-actions",
			Title:    "连接测试与手动同步",
			Keywords: []string{"test", "sync", "测试连接", "立即同步"},
			Stacked:  true,
			Build: func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					if components.Button("测试连接", components.ButtonOutline).Clicked() {
						s.saveSyncSettings()
						if s.OnTestSyncConnection != nil {
							s.OnTestSyncConnection()
						}
					}
					syncNowBtn := components.Button("立即同步", components.ButtonPrimary)
					if s.SyncState.Status == "syncing" {
						syncNowBtn.Disabled(true)
					}
					if syncNowBtn.Clicked() {
						s.saveSyncSettings()
						if s.OnTriggerSyncNow != nil {
							s.OnTriggerSyncNow()
						}
					}
					if components.Button("保存设置", components.ButtonSecondary).Clicked() {
						s.saveSyncSettings()
					}
				})
			},
		},
	)

	groups := []components.SettingsGroup{
		{
			ID:    "sync-webdav",
			Title: groupTitle,
			Items: syncBackendItems,
		},
		{
			ID:    "sync-image-policy",
			Title: "科学图像双轨同步策略",
			Items: []components.SettingsItem{
				{
					ID:       "sync-image-policy-banner",
					Title:    "科学原图零损原则",
					Keywords: []string{"image", "original", "preview", "科学原图", "预览图", "双轨"},
					Content: func() {
						kit.InlineBanner(tok, lucide.Images(), kit.BannerInfo, "上传端始终保留 100% 科学原图，手机端按阈值拉取预览图", "", nil)
					},
				},
				{
					ID:          "sync-image-policy-mode",
					Title:       "手机端图像拉取策略",
					Description: "控制远端高清显微/电泳原图同步到移动端时的本地拉取方式",
					Keywords:    []string{"preview_only", "threshold", "always_original", "仅同步预览图", "阈值内拉原图", "始终拉原图"},
					Stacked:     true,
					Build: func() {
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
								for _, opt := range []struct {
									key   string
									label string
								}{
									{SyncImagePolicyPreviewOnly, "仅同步预览图"},
									{SyncImagePolicyThreshold, "阈值内拉原图 (1/2/5/10 MB)"},
									{SyncImagePolicyAlwaysOriginal, "始终拉原图"},
								} {
									opt := opt
									renderPillChoice("sync-pol-"+opt.key, opt.label, policyMode == opt.key, func() {
										s.SyncSettings.ImagePolicy = opt.key
										s.saveSyncSettings()
									})
								}
							})
							// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
							if policyMode == SyncImagePolicyThreshold {
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
									components.Text("自动拉取原图阈值:").
										FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).Shrink(0)
									for _, mb := range []int{1, 2, 5, 10} {
										mb := mb
										lbl := fmt.Sprintf("%d MB", mb)
										renderPillChoice(fmt.Sprintf("sync-thresh-%d", mb), lbl, s.SyncSettings.ImageThresholdMB == mb, func() {
											s.SyncSettings.ImageThresholdMB = mb
											s.saveSyncSettings()
										})
									}
								})
							}
						})
					},
				},
				{
					ID:          "sync-wifi-only-originals",
					Title:       "仅 Wi-Fi 自动拉原图",
					Description: "蜂窝移动网络下仅拉取轻量预览图，避免流量消耗",
					Keywords:    []string{"wifi", "cellular", "流量", "原图"},
					Build: func() {
						if components.Switch(&s.SyncSettings.WiFiOnlyOriginals, "切换仅 Wi-Fi 自动拉原图", components.SwitchOptions{HideLabel: true}).Changed() {
							s.saveSyncSettings()
						}
					},
				},
				{
					ID:          "sync-originals-cache",
					Title:       "本地原图缓存空间",
					Description: "释放仅删除本机缓存的高清原图，远端与上传端 100% 原图不受影响",
					Keywords:    []string{"cache", "clear", "释放", "缓存", "原图"},
					Stacked:     true,
					Build: func() {
						label := fmt.Sprintf("本地原图缓存 %.1f MB · 一键释放", s.SyncState.LocalOriginalsCacheMB)
						if components.Button(label, components.ButtonSecondary).Clicked() && s.OnClearOriginalsCache != nil {
							s.OnClearOriginalsCache()
						}
					},
				},
			},
		},
	}

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(s.SyncConflicts) > 0 {
		conflictItems := make([]components.SettingsItem, 0, len(s.SyncConflicts))
		for idx, cf := range s.SyncConflicts {
			idx := idx
			cf := cf
			conflictItems = append(conflictItems, components.SettingsItem{
				ID:       fmt.Sprintf("sync-conflict-%d", idx),
				Title:    cf.RelPath,
				Keywords: []string{"conflict", "冲突", cf.RelPath, cf.ConflictPath},
				Stacked:  true,
				Build: func() {
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.WarningBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Key(fmt.Sprintf("sync-conflict-row-%d", idx)).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.WarningBg), style.BorderWidth(1), style.BorderColor(tok.Warning), style.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
							components.Text("冲突副本: " + cf.ConflictPath).
								FontSize(float32(tok.TextMeta)).TextColor(tok.WarningText).SingleLine().Ellipsis("…")
							if strings.TrimSpace(cf.DetectedAt) != "" {
								components.Text("检测时间: " + cf.DetectedAt).
									FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).FontFeatures("tnum")
							}
						})
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							if components.Button("保留本地", components.ButtonSecondary).Clicked() && s.OnResolveSyncConflict != nil {
								s.OnResolveSyncConflict(cf.RelPath, cf.ConflictPath, "keep_local")
							}
							if components.Button("采用远端", components.ButtonOutline).Clicked() && s.OnResolveSyncConflict != nil {
								s.OnResolveSyncConflict(cf.RelPath, cf.ConflictPath, "use_remote")
							}
							if components.Button("打开副本", components.ButtonGhost).Clicked() && s.OnResolveSyncConflict != nil {
								s.OnResolveSyncConflict(cf.RelPath, cf.ConflictPath, "open_copy")
							}
						})
					})
				},
			})
		}
		groups = append(groups, components.SettingsGroup{
			ID:    "sync-conflicts",
			Title: "冲突副本处理",
			Items: conflictItems,
		})
	}

	return components.SettingsCategory{
		ID:      "sync",
		Title:   "多端同步",
		Section: "工作区",
		Icon:    lucide.CloudSync(),
		Groups:  groups,
	}
}
