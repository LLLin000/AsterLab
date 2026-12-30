package shell

import (
	"fmt"
	"runtime"
	"strings"
	"time"

	nousui "github.com/LLLin000/AsterNous/ui"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/craft"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/LLLin000/AsterUI/motion"
	"github.com/LLLin000/AsterUI/tokens"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/search"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
)

// CloseSettings closes the desktop or mobile Settings dialog cleanly.
func (s *Shell) CloseSettings() {
	if s == nil {
		return
	}
	s.VaultSettingsOpen = false
	s.setSelectedSettingsPluginID("")
	if s.pool != nil {
		s.pool.Bool("vault-settings-open", &s.VaultSettingsOpen).Set(false)
	}
	extra := s.mobileExtra()
	extra.mobileSettingsLastOpen = false
	extra.mobileSettingsDetail = false
	if s.nousDockedSettings != nil {
		s.nousDockedSettings.Set(false)
	}
	arb := s.layerArbiter()
	arb.Register(LayerSpec{ID: ModelHubLoginLayerID}, false)
	arb.Register(LayerSpec{ID: ModelHubModelLayerID}, false)
	arb.Register(LayerSpec{ID: SettingsLayerID}, false)
	s.Invalidate()
}

// SettingsState holds presentation state for the settings dialog/page.
type SettingsState struct {
	Category string
	Query    string
}

type settingsCategory struct {
	ID          string
	Title       string
	Section     string
	Description string
	Icon        *ui.SVG
	Placeholder func()
	Groups      []settingsGroup
}

type settingsGroup struct {
	ID      string
	Title   string
	Items   []settingsItem
	Actions func()
}

type settingsItem struct {
	ID                 string
	Title              string
	Description        string
	Keywords           []string
	Build              func()
	DescriptionContent func()
	Stacked            bool
	Content            func()
}

type settingsOptions struct {
	Narrow            bool
	Title             string
	SearchPlaceholder string
	CategoryLabel     string
	ResultsTitle      string
	EmptyText         string
	Close             func()
}

type settingsResult struct{ Category, Group, Item int }

func searchSettings(categories []settingsCategory, query string) []settingsResult {
	pq := search.ParseSearchQuery(query)
	var results []settingsResult
	for ci, category := range categories {
		if category.Placeholder != nil {
			continue
		}
		for gi, group := range category.Groups {
			for ii, item := range group.Items {
				if len(pq.Terms) == 0 {
					results = append(results, settingsResult{ci, gi, ii})
					continue
				}
				haystack := strings.Join([]string{
					category.Title, category.Section, category.Description,
					group.Title, item.Title, item.Description,
					strings.Join(item.Keywords, " "),
				}, " ")
				if _, ok := search.FuzzyMatchPrepared(search.GetPreparedFuzzyText(haystack), pq); ok {
					results = append(results, settingsResult{ci, gi, ii})
				}
			}
		}
	}
	return results
}

func settingsSelect[T comparable](sh *Shell, key string, cur T, opts []components.SelectOption[T], width float32, onChange func(T)) {
	var sig *ui.Signal[T]
	if sh != nil {
		st := sh.mobileExtra()
		mobileExtraMu.Lock()
		if st.selectSigs == nil {
			st.selectSigs = map[string]any{}
		}
		if existing, ok := st.selectSigs[key].(*ui.Signal[T]); ok && existing != nil && existing.Peek() == cur {
			sig = existing
		} else {
			sig = ui.NewSignal(cur)
			st.selectSigs[key] = sig
		}
		mobileExtraMu.Unlock()
	} else {
		sig = ui.NewSignal(cur)
	}
	// Always bind a fresh Watch in the current DynamicOn owner on every render so
	// dropdowns never go dead after the first rebuild; skip initial / no-op fires.
	ui.Watch(sig.Get, func(v, prev T) {
		if v == prev || v == cur {
			return
		}
		if onChange != nil {
			onChange(v)
		}
	})
	sel := components.Select(sig, opts)
	if width > 0 {
		sel.Style(style.MinWidth(width), style.NoShrink(true))
	} else {
		sel.Style(style.NoShrink(true))
	}
}

func settingsSwitch(pool *kit.SignalPool, key string, ptr *bool, label string, onChange func()) {
	sig := pool.Bool(key, ptr)
	components.Switch(sig, "").Label(label).OnChange(func() {
		if ptr != nil {
			*ptr = sig.Peek()
		}
		if onChange != nil {
			onChange()
		}
	})
}

func (s *Shell) renderSettingsPanel(tok theme.Tokens, state *SettingsState, categories []settingsCategory, opts settingsOptions) {
	c := ui.Current()
	t := peekTheme(c)
	pool := s.signalPool()
	if state.Category == "" {
		for _, cat := range categories {
			if cat.Placeholder == nil {
				state.Category = cat.ID
				break
			}
		}
	}
	catSig := pool.String("settings-category", &state.Category)
	qSig := pool.String("settings-query", &state.Query)

	selectedIndex := func(catID string) int {
		for i, cat := range categories {
			if cat.ID == catID && cat.Placeholder == nil {
				return i
			}
		}
		for i, cat := range categories {
			if cat.Placeholder == nil {
				return i
			}
		}
		return -1
	}

	ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0), style.Gap(0)).Children(func() {
		if !opts.Narrow {
			ui.Column().Style(
				style.Width(t.Space(50)),
				style.Height(style.Fill),
				style.NoShrink(true),
				style.Background(tok.SidebarBackground.Alpha(0.86)),
				style.BorderWidth(0, 1, 0, 0),
				style.BorderColor(tok.HairlineDivider),
			).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.MinHeight(t.Space(10)), style.NoShrink(true), style.Align(style.Center), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12))).Children(func() {
					ui.Text(opts.Title).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
				})
				ui.Column().Style(style.Width(style.Fill), style.Padding(0, float32(tok.Spacing8), float32(tok.Spacing8), float32(tok.Spacing8))).Children(func() {
					components.TextBox(qSig, components.TextBoxOptions{
						Placeholder: opts.SearchPlaceholder,
						Label:       opts.Title,
					}).Key("settings-search-box").Style(style.Width(style.Fill), style.MinWidth(0))
				})
				ui.ScrollView().Key("settings-nav-scroll").Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Padding(0, float32(tok.Spacing8), float32(tok.Spacing12), float32(tok.Spacing8)), style.Gap(float32(tok.Spacing4))).Children(func() {
						lastSec := "\x00"
						for _, cat := range categories {
							cat := cat
							if cat.Placeholder != nil {
								cat.Placeholder()
								continue
							}
							if cat.Section != "" && cat.Section != lastSec {
								lastSec = cat.Section
								ui.Text(cat.Section).Style(
									style.FontSize(float32(tok.TextMeta)),
									style.FontWeight(style.Medium),
									style.TextColor(tok.TextMuted),
									style.Padding(float32(tok.Spacing8), float32(tok.Spacing8), float32(tok.Spacing4), float32(tok.Spacing8)),
								)
							}
							row := ui.ButtonBase().Key("settings-nav-"+cat.ID).Label(cat.Title).KeepFocus().
								Style(
									style.Width(style.Fill),
									style.MinHeight(float32(tok.Spacing32)),
									style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
									style.Radius(float32(tok.ControlRadius)),
									style.Dynamic(func() style.Attr {
										if catSig.Get() == cat.ID {
											return style.Of(
												style.Background(tok.SelectedRow),
												style.Hover(style.Background(tok.SelectedRow)),
											)
										}
										return style.Of(
											style.Background(style.Transparent),
											style.Hover(style.Background(tok.GhostHover)),
										)
									}),
									style.Align(style.Center),
									style.Justify(style.Start),
									style.Gap(float32(tok.Spacing8)),
								).
								OnClick(func() {
									state.Category = cat.ID
									if cat.ID == "plugins" {
										s.setSelectedSettingsPluginID("")
									}
									// Update category signal BEFORE clearing search query so the content
									// panel never flashes the previously selected category for one frame.
									catSig.Set(cat.ID)
									if state.Query != "" || qSig.Peek() != "" {
										state.Query = ""
										qSig.Set("")
									}
								})
							row.Children(func() {
								if cat.Icon != nil {
									ui.Icon(cat.Icon).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
								}
								ui.Text(cat.Title).Style(
									style.FontSize(float32(tok.TextData)),
									style.Dynamic(func() style.Attr {
										if catSig.Get() == cat.ID {
											return style.FontWeight(style.Semibold)
										}
										return style.FontWeight(style.Medium)
									}),
									style.TextColor(tok.Text),
									style.SingleLine(true),
									style.Ellipsis("…"),
								)
							})
						}
					})
				})
			})
		}

		contentBg := tok.Canvas
		if !opts.Narrow {
			contentBg = tok.Canvas.Alpha(0.92)
		}
		ui.Column().Style(style.Grow(1), style.Height(style.Fill), style.MinWidth(0), style.Background(contentBg)).Children(func() {
			if opts.Narrow {
				ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(3), t.Space(4)), style.Gap(float32(tok.Spacing8)), style.Background(tok.Surface), style.BorderWidth(0, 0, 1, 0), style.BorderColor(tok.HairlineDivider)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						var catOpts []components.SelectOption[string]
						for _, cat := range categories {
							if cat.Placeholder == nil {
								catOpts = append(catOpts, components.SelectOption[string]{Value: cat.ID, Label: cat.Title})
							}
						}
						components.Select(catSig, catOpts, opts.CategoryLabel).Style(style.Grow(1), style.MinWidth(0))
						if opts.Close != nil {
							components.IconButton(lucide.X(), "关闭设置", components.ButtonGhost).Key("settings-close-btn").OnClick(opts.Close)
						}
					})
					components.TextBox(qSig, components.TextBoxOptions{Placeholder: opts.SearchPlaceholder}).Key("settings-search-narrow").Style(style.Width(style.Fill))
				})
			}

			type settingsBodyKey struct {
				cat string
				q   string
			}
			ui.DynamicOn(func() settingsBodyKey {
				return settingsBodyKey{
					cat: catSig.Get(),
					q:   qSig.Get(),
				}
			}, func(bk settingsBodyKey) {
				q := bk.q
				curCat := bk.cat
				state.Query = q
				state.Category = curCat
				searching := strings.TrimSpace(q) != ""
				selIdx := selectedIndex(curCat)

				headingTitle := opts.ResultsTitle
				if !searching && selIdx >= 0 && selIdx < len(categories) {
					headingTitle = categories[selIdx].Title
				}
				if !opts.Narrow {
					ui.Row().Style(style.Width(style.Fill), style.MinHeight(t.Space(10)), style.NoShrink(true), style.Align(style.Center), style.Padding(float32(tok.Spacing8), float32(tok.Spacing16)), style.Background(style.Transparent), style.BorderWidth(0, 0, 1, 0), style.BorderColor(tok.HairlineDivider)).Children(func() {
						ui.Text(headingTitle).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
						if opts.Close != nil {
							components.IconButton(lucide.X(), "关闭设置", components.ButtonGhost).Key("settings-close-btn").OnClick(opts.Close)
						}
					})
				}

				results := searchSettings(categories, q)
				type groupedSet struct {
					catIdx int
					grpIdx int
					items  []int
				}
				var grouped []groupedSet
				for _, res := range results {
					if !searching && res.Category != selIdx {
						continue
					}
					if n := len(grouped); n > 0 && grouped[n-1].catIdx == res.Category && grouped[n-1].grpIdx == res.Group {
						grouped[n-1].items = append(grouped[n-1].items, res.Item)
					} else {
						grouped = append(grouped, groupedSet{catIdx: res.Category, grpIdx: res.Group, items: []int{res.Item}})
					}
				}

				if !searching && selIdx >= 0 && selIdx < len(categories) && categories[selIdx].ID == "asternous" {
					ui.Box().Key("settings-body-asternous").Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
						nousui.RenderSettings(s.ensureNousStore(), opts.Narrow, s.saveNousSettings)
					})
					return
				}
				if !searching && selIdx >= 0 && selIdx < len(categories) && categories[selIdx].ID == "plugins" {
					ui.Box().Key("settings-body-plugins").Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
						s.renderPluginsSettingsBody(tok, opts.Narrow)
					})
					return
				}

				scrollPadV := float32(tok.Spacing12)
				scrollPadH := float32(tok.Spacing16)
				scrollGap := float32(tok.Spacing12)
				itemPadV := float32(tok.Spacing8)
				itemPadH := float32(tok.Spacing12)
				itemGap := float32(tok.Spacing4)
				itemRowGap := float32(tok.Spacing12)
				itemTitleSize := float32(tok.TextData)
				catHeadingSize := float32(tok.TextBody)
				if opts.Narrow {
					scrollPadV = t.Space(4)
					scrollPadH = t.Space(5)
					scrollGap = float32(tok.Spacing16)
					itemPadV = float32(tok.Spacing12)
					itemPadH = float32(tok.Spacing16)
					itemGap = float32(tok.Spacing8)
					itemRowGap = float32(tok.Spacing16)
					itemTitleSize = float32(tok.TextBody)
					catHeadingSize = float32(tok.TextSection)
				}

				bodyKey := "search"
				if !searching && selIdx >= 0 && selIdx < len(categories) {
					bodyKey = categories[selIdx].ID
				}
				ui.ScrollView().Key("settings-body-scroll:" + bodyKey).Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Padding(scrollPadV, scrollPadH, max(t.Space(8), float32(tok.Spacing32)), scrollPadH), style.Gap(scrollGap)).Children(func() {
						lastCat := -1
						for _, g := range grouped {
							cat := categories[g.catIdx]
							grp := cat.Groups[g.grpIdx]
							if searching && lastCat != g.catIdx {
								ui.Text(cat.Title).Style(style.FontSize(catHeadingSize), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
							}
							lastCat = g.catIdx

							groupHeaderTitle := grp.Title
							if grp.Actions != nil {
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.Padding(t.Space(1), float32(tok.Spacing4), 0, float32(tok.Spacing4))).Children(func() {
									ui.Text(grp.Title).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0))
									grp.Actions()
								})
								groupHeaderTitle = ""
							}

							itemsCopy := g.items
							components.SettingsGroup(groupHeaderTitle, func() {
								for _, itemIdx := range itemsCopy {
									it := grp.Items[itemIdx]
									rowBox := ui.Column().Key("set-it-"+cat.ID+"-"+grp.ID+"-"+it.ID).Style(
										style.Width(style.Fill),
										style.Padding(itemPadV, itemPadH),
										style.Gap(itemGap),
									)
									rowBox.Children(func() {
										if it.Content != nil {
											it.Content()
											return
										}
										if it.Stacked || opts.Narrow {
											if it.Title != "" || it.Description != "" || it.DescriptionContent != nil {
												ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
													if it.Title != "" {
														ui.Text(it.Title).Style(style.FontSize(itemTitleSize), style.FontWeight(style.Medium), style.TextColor(tok.Text))
													}
													if it.DescriptionContent != nil {
														ui.RichText(it.DescriptionContent).Style(style.Width(style.Fill), style.TextColor(tok.TextMuted), style.FontSize(float32(tok.TextMeta)), style.Wrap(true))
													} else if it.Description != "" {
														ui.Text(it.Description).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
													}
												})
											}
											if it.Build != nil {
												it.Build()
											}
											return
										}
										ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(itemRowGap)).Children(func() {
											ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
												if it.Title != "" {
													ui.Text(it.Title).Style(style.FontSize(itemTitleSize), style.FontWeight(style.Medium), style.TextColor(tok.Text))
												}
												if it.DescriptionContent != nil {
													ui.RichText(it.DescriptionContent).Style(style.Width(style.Fill), style.TextColor(tok.TextMuted), style.FontSize(float32(tok.TextMeta)), style.Wrap(true))
												} else if it.Description != "" {
													ui.Text(it.Description).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
												}
											})
											if it.Build != nil {
												ui.Box().Style(style.NoShrink(true)).Children(func() {
													it.Build()
												})
											}
										})
									})
								}
							})
						}
						if len(grouped) == 0 {
							kit.EmptyStateCard(tok, kit.EmptyStateProps{
								Icon:        lucide.Search(),
								Title:       opts.EmptyText,
								Hint:        "尝试更换关键词或清空搜索词查看全部设置。",
								ActionLabel: "清空搜索",
								OnAction: func() {
									state.Query = ""
									qSig.Set("")
									s.Invalidate()
								},
							})
						}
					})
				})
			})
		})
	})
}

type hotkeySpec struct {
	ID      string
	Action  string
	Group   string
	Default string
}

var defaultHotkeySpecs = []hotkeySpec{
	{ID: "cmd.quick_switcher", Action: "快速跳转", Group: "导航", Default: "Ctrl+O"},
	{ID: "cmd.palette", Action: "命令面板", Group: "导航", Default: "Ctrl+P / Ctrl+K"},
	{ID: "nav.global_search", Action: "全库搜索", Group: "导航", Default: "Ctrl+Shift+F"},
	{ID: "vault.new_exp", Action: "新建实验", Group: "导航", Default: "Ctrl+N"},
	{ID: "nav.calendar", Action: "实验日程主页", Group: "导航", Default: "Ctrl+1"},
	{ID: "nav.back", Action: "后退", Group: "导航", Default: "Alt+←"},
	{ID: "nav.forward", Action: "前进", Group: "导航", Default: "Alt+→"},
	{ID: "nav.left_sidebar", Action: "切换左侧栏", Group: "工作区", Default: "Ctrl+B"},
	{ID: "nav.right_drawer", Action: "切换右侧栏", Group: "工作区", Default: "Ctrl+Shift+R"},
	{ID: "pane.split_right", Action: "向右分屏", Group: "工作区", Default: "Ctrl+\\"},
	{ID: "tab.close", Action: "关闭标签页", Group: "工作区", Default: "Ctrl+W"},
	{ID: "doc.toggle_mode", Action: "切换编辑 / 阅读", Group: "编辑器", Default: "Ctrl+E"},
	{ID: "doc.materials_steno", Action: "打开 / 收起备料速记本", Group: "编辑器", Default: "Alt+M"},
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
	s.SyncThemeLook()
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
		if _, exists := s.Hotkeys[spec.ID]; !exists {
			s.Hotkeys[spec.ID] = spec.Default
		} else if strings.TrimSpace(s.Hotkeys[spec.ID]) == "" {
			s.Hotkeys[spec.ID] = "none"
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
// Returns "" when explicitly unbound ("none").
func (s *Shell) HotkeyDisplay(id string) string {
	s.ensureSettingsDefaults()
	v := strings.TrimSpace(s.Hotkeys[id])
	if strings.EqualFold(v, "none") {
		return ""
	}
	if v != "" {
		return v
	}
	return ""
}

func (s *Shell) renderObsidianSettingsDialog() {
	c := ui.Current()
	type settingsDlgKey struct {
		open    bool
		mobile  bool
		narrow  bool
		dark    bool
		preset  string
		glass   bool
		density string
	}
	calcSize := func(t *ui.Theme, sz ui.Size) (width, height float32, narrow bool) {
		w, h := sz.Width, sz.Height
		if w <= 0 {
			w = 1080
		}
		if h <= 0 {
			h = 720
		}
		var inset float32 = 20
		if s.window != nil {
			inset = kit.SidebarHeaderHeight()
		}
		width = min(max(t.Space(215), float32(1040)), w*0.84, max(0, w-2*inset))
		height = min(max(t.Space(170), float32(760)), h*0.84)
		narrow = width < t.Space(170)
		return width, height, narrow
	}
	ui.DynamicOn(func() settingsDlgKey {
		t := c.Theme()
		tk := theme.GetTokens(t)
		mobile := s.IsMobileLayout()
		_, _, narrow := calcSize(t, c.Size().Get())
		return settingsDlgKey{
			open:    s.VaultSettingsOpen,
			mobile:  mobile,
			narrow:  narrow || mobile,
			dark:    tk.Dark,
			preset:  tk.Preset,
			glass:   tk.LiquidGlass,
			density: tk.Density,
		}
	}, func(dk settingsDlgKey) {
		t := peekTheme(c)
		tok := theme.GetTokens(t)
		if dk.mobile {
			extra := s.mobileExtra()
			if !dk.open {
				extra.mobileSettingsLastOpen = false
				extra.mobileSettingsDetail = false
				return
			}
			s.ensureSettingsDefaults()
			if !extra.mobileSettingsLastOpen {
				extra.mobileSettingsLastOpen = true
				extra.mobileSettingsDetail = strings.TrimSpace(s.SettingsView.Category) != ""
			}
			s.renderMobileSettingsPage(tok, extra)
			return
		}
		if !dk.open {
			s.layerArbiter().Register(LayerSpec{ID: SettingsLayerID}, false)
			return
		}
		s.ensureSettingsDefaults()
		s.layerArbiter().CaptureFocus(SettingsLayerID, FocusAnchor{Element: s.fallbackFocusEl})
		s.layerArbiter().Register(LayerSpec{
			ID:            SettingsLayerID,
			Tier:          TierModalMain,
			BlocksTooltip: true,
			BlocksCanvas:  true,
			OnDismiss: func() bool {
				s.handleSettingsEscape()
				return true
			},
		}, true)
		openSig := s.signalPool().Bool("vault-settings-open", &s.VaultSettingsOpen)
		panelW := func() float32 {
			w, _, _ := calcSize(c.Theme(), c.Size().Get())
			return w
		}
		panelH := func() float32 {
			_, h, _ := calcSize(c.Theme(), c.Size().Get())
			return h
		}
		ui.Box().Key("obsidian-settings-dlg").Children(func() {
			components.Dialog(openSig, func(panel ui.Element) {
				panel.Label("设置").Style(
					style.Width(panelW),
					style.MaxWidth(panelW),
					style.Height(panelH),
					style.MaxHeight(panelH),
					style.Padding(0),
					style.Gap(0),
					style.Overflow(style.Clip),
					theme.LiquidDialogTransition(),
				)
				panel.OnShortcut(0, ui.KeyEscape, func() {
					s.handleSettingsEscape()
				})
				if !dk.narrow {
					theme.ApplyPanelGlass(panel, tok, 0.35)
					panel.Style(
						style.Radius(float32(tok.DialogRadius)),
						style.BorderWidth(1),
						style.BorderColor(tok.Line1),
						style.Shadow(
							style.BoxShadow{Y: 1, Color: tok.SpecularRim, Inset: true},
							style.BoxShadow{Y: 12, Blur: 32, Color: tok.ShadowColor.Alpha(0.65)},
						),
					)
				} else {
					kit.ApplyElevation(panel, tok, kit.ElevationModal)
				}
				panel.Children(func() {
					s.renderSettingsPanel(tok, &s.SettingsView, s.obsidianSettingsCategories(), settingsOptions{
						Narrow:            dk.narrow,
						Title:             "设置",
						SearchPlaceholder: "搜索设置…",
						CategoryLabel:     "设置",
						ResultsTitle:      "搜索结果",
						EmptyText:         "无匹配项",
						Close: func() {
							s.VaultSettingsOpen = false
							openSig.Set(false)
							s.Invalidate()
						},
					})
				})
			})
		})
	})
}

func (s *Shell) renderMobileSettingsPage(tok theme.Tokens, extra *mobileExtraState) {
	c := ui.Current()
	ui.Overlay(func() {
		t := peekTheme(c)
		sa := c.SafeArea().Peek()
		topSafe, rightSafe, bottomSafe, leftSafe := sa.Top, sa.Right, sa.Bottom, sa.Left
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
		qSig := s.signalPool().String("settings-query", &s.SettingsView.Query)
		s.renderMobileSwipeBackContainer("mb-settings-root", tok, rootSwipe, func() {
			stack := ui.Box().Key("mb-settings-stack").Style(style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Clip))
			stack.Children(func() {
				// Level 1: Obsidian Mobile Grouped Settings Home (recedes left with iOS parallax when sub-page pushes in).
				parentBox := ui.Column().Key("mb-settings-parent").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.Canvas))
				theme.ApplyParentParallaxRecede(parentBox, subPageOpen)
				if subPageOpen {
					parentBox.IgnoreInput(true).AccessHidden(true)
				}
				parentBox.Children(func() {
					ui.Row().Style(
						style.Width(style.Fill),
						style.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe),
						style.MinHeight(t.Space(12)+topSafe),
						style.Align(style.Center),
						style.Gap(t.Space(2)),
						style.Background(tok.Surface),
					).Children(func() {
						ui.Box().Style(style.Width(float32(tok.Spacing48)+float32(tok.Spacing16)), style.NoShrink(true))
						ui.Text("设置").Style(
							style.Grow(1),
							style.MinWidth(0),
							style.TextAlign(style.Center),
							style.FontSize(float32(tok.TextSection)),
							style.FontWeight(style.Semibold),
							style.TextColor(tok.Text),
							style.SingleLine(true),
							style.Ellipsis("…"),
						)
						ui.Row().Style(style.Width(float32(tok.Spacing48)+float32(tok.Spacing16)), style.Justify(style.End), style.NoShrink(true)).Children(func() {
							ui.ButtonBase().Key("mb-set-close").Label("关闭设置").Style(
								motion.TactilePress(),
								style.MinHeight(44),
								style.Padding(0, float32(tok.Spacing8)),
								style.Radius(float32(tok.ControlRadius)),
								style.Align(style.Center),
								style.Justify(style.End),
								style.Hover(style.Background(tok.GhostHover)),
								style.Pressed(style.Background(tok.GhostActive)),
							).OnClick(func() {
								onRootBack()
								s.Invalidate()
							}).Children(func() {
								ui.Text("完成").Style(
									style.FontSize(float32(tok.TextBody)),
									style.FontWeight(style.Semibold),
									style.TextColor(tok.InfoText),
									style.SingleLine(true),
								)
							})
						})
					})

					ui.Box().Style(style.Width(style.Fill), style.Padding(t.Space(1), t.Space(4)+rightSafe, t.Space(3), t.Space(4)+leftSafe), style.Background(tok.Surface)).Children(func() {
						searchRow := ui.Row().Style(style.Width(style.Fill), style.MinHeight(float32(tok.InputHeight)), style.Padding(t.Space(1), t.Space(3)), style.Radius(float32(tok.ControlRadius)), style.BorderWidth(0), style.Align(style.Center), style.Gap(t.Space(2)))
						theme.ApplyRecessedWell(searchRow, tok)
						searchRow.Children(func() {
							ui.Icon(lucide.Search()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
							inp := ui.TextInputBase(qSig)
							inp.Placeholder("搜索设置…")
							inp.OnChange(func() {
								s.SettingsView.Query = qSig.Peek()
								s.Invalidate()
							})
							inp.Key("mb-set-search").Style(style.Grow(1), style.MinWidth(0), style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.PlaceholderColor(tok.TextPlaceholder))
							ui.Show(func() bool { return strings.TrimSpace(qSig.Get()) != "" }, func() {
								components.IconButton(lucide.X(), "清空搜索", components.ButtonGhost).Key("mb-set-search-clear").OnClick(func() {
									s.SettingsView.Query = ""
									qSig.Set("")
									s.Invalidate()
								})
							})
						})
					})
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

					ui.ScrollView().Key("mb-set-home-scroll").Scrollbars(false).Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
						ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(4), t.Space(4)+rightSafe, max(float32(112), s.MobileBottomReserve()+float32(tok.Spacing48))+bottomSafe, t.Space(4)+leftSafe), style.Gap(t.Space(5))).Children(func() {
							var workspaceCats, systemCats []settingsCategory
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

							renderGroup := func(groupTitle string, list []settingsCategory) {
								if len(list) == 0 {
									return
								}
								ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
									ui.Text(groupTitle).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted), style.Padding(0, t.Space(1)))
									grpCard := ui.Column().Style(
										style.Width(style.Fill),
										style.Radius(float32(tok.PanelRadius)),
										style.Background(tok.Surface),
										style.Shadow(style.BoxShadow{Y: 1, Blur: 3, Color: tok.ShadowAmbient}),
										style.Overflow(style.Clip),
									)
									if tok.Dark {
										theme.ApplyTopLitBorder(grpCard, tok, 1)
									}
									grpCard.Children(func() {
										for i, cat := range list {
											cat := cat
											if i > 0 {
												ui.Row().Style(style.Width(style.Fill), style.Padding(0, 0, 0, float32(tok.Spacing48)+float32(tok.Spacing8))).Children(func() {
													ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
												})
											}
											row := ui.ButtonBase().Key("mb-set-cat-"+cat.ID).Label(cat.Title).
												Style(
													motion.TactileRowPress(),
													style.Width(style.Fill),
													style.MinHeight(float32(tok.Spacing48)+t.Space(1)),
													style.Padding(t.Space(3), t.Space(4)),
													style.Background(tok.Surface),
													style.Hover(style.Background(tok.GhostHover)),
													style.Pressed(style.Background(tok.GhostActive)),
													style.Justify(style.Start),
												).
												OnClick(func() {
													mygo.Haptics.Selection()
													s.SettingsView.Category = cat.ID
													s.SettingsView.Query = ""
													extra.mobileSettingsDetail = true
													s.Invalidate()
												})
											row.Children(func() {
												ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(3))).Children(func() {
													if cat.Icon != nil {
														kit.IconBox(tok, cat.Icon, tok.Accent)
													}
													ui.Text(cat.Title).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
													if hint := s.mobileSettingsCategoryHint(cat.ID); hint != "" {
														ui.Text(hint).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
													}
													ui.Icon(lucide.ChevronRight()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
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
				if subPageOpen {
					s.renderMobileSwipeBackContainer("mb-settings-detail", tok, onDetailBack, func() {
						ui.Row().Style(
							style.Width(style.Fill),
							style.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(2), t.Space(3)+leftSafe),
							style.MinHeight(t.Space(12)+topSafe),
							style.Align(style.Center),
							style.Gap(t.Space(2)),
							style.Background(tok.Surface),
						).Children(func() {
							ui.Row().Style(style.Width(float32(tok.Spacing48)+float32(tok.Spacing32)), style.Justify(style.Start), style.NoShrink(true)).Children(func() {
								backBtn := ui.ButtonBase().Key("mb-set-back").Label("返回设置").
									Style(
										motion.TactilePress(),
										style.Padding(t.Space(1), t.Space(1)),
										style.Radius(float32(tok.ControlRadius)),
										style.Background(style.Transparent),
										style.MinHeight(44),
										style.Align(style.Center),
										style.Justify(style.Start),
										style.Hover(style.Background(tok.GhostHover)),
									).
									OnClick(func() {
										mygo.Haptics.Selection()
										onDetailBack()
										s.Invalidate()
									})
								backBtn.Children(func() {
									ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
										ui.Icon(lucide.ChevronLeft()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.InfoText))
										ui.Text("设置").Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.InfoText), style.SingleLine(true))
									})
								})
							})

							ui.Text(pageTitle).Style(
								style.Grow(1),
								style.MinWidth(0),
								style.TextAlign(style.Center),
								style.FontSize(float32(tok.TextSection)),
								style.FontWeight(style.Semibold),
								style.TextColor(tok.Text),
								style.SingleLine(true),
								style.Ellipsis("…"),
							)

							ui.Row().Style(style.Width(float32(tok.Spacing48)+float32(tok.Spacing32)), style.Justify(style.End), style.NoShrink(true)).Children(func() {
								ui.ButtonBase().Key("mb-set-detail-close").Label("关闭设置").Style(
									motion.TactilePress(),
									style.MinHeight(44),
									style.Padding(0, float32(tok.Spacing8)),
									style.Radius(float32(tok.ControlRadius)),
									style.Align(style.Center),
									style.Justify(style.End),
									style.Hover(style.Background(tok.GhostHover)),
									style.Pressed(style.Background(tok.GhostActive)),
								).OnClick(func() {
									onRootBack()
									s.Invalidate()
								}).Children(func() {
									ui.Text("完成").Style(
										style.FontSize(float32(tok.TextBody)),
										style.FontWeight(style.Semibold),
										style.TextColor(tok.InfoText),
										style.SingleLine(true),
									)
								})
							})
						})

						if searching {
							ui.Box().Style(style.Width(style.Fill), style.Padding(t.Space(1), t.Space(4)+rightSafe, t.Space(3), t.Space(4)+leftSafe), style.Background(tok.Surface)).Children(func() {
								searchRow := ui.Row().Style(style.Width(style.Fill), style.MinHeight(float32(tok.InputHeight)), style.Padding(t.Space(1), t.Space(3)), style.Radius(float32(tok.ControlRadius)), style.BorderWidth(0), style.Align(style.Center), style.Gap(t.Space(2)))
								theme.ApplyRecessedWell(searchRow, tok)
								searchRow.Children(func() {
									ui.Icon(lucide.Search()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
									inp := ui.TextInputBase(qSig)
									inp.Placeholder("搜索设置…")
									inp.OnChange(func() {
										s.SettingsView.Query = qSig.Peek()
										s.Invalidate()
									})
									inp.Key("mb-set-search-detail").Style(style.Grow(1), style.MinWidth(0), style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.PlaceholderColor(tok.TextPlaceholder))
									ui.Show(func() bool { return strings.TrimSpace(qSig.Get()) != "" }, func() {
										components.IconButton(lucide.X(), "清空搜索", components.ButtonGhost).Key("mb-set-search-detail-clear").OnClick(func() {
											s.SettingsView.Query = ""
											qSig.Set("")
											s.Invalidate()
										})
									})
								})
							})
						}
						ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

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
		if s.SyncSettings.TamperAlertCount > 0 {
			return "完整性告警"
		}
		if s.SyncSettings.LANHostRunning {
			return "局域网主机"
		}
		if strings.TrimSpace(s.SyncSettings.LANConnectedHost) != "" {
			if strings.TrimSpace(s.SyncState.LastSyncText) != "" {
				return s.SyncState.LastSyncText
			}
			return "局域网已配对"
		}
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
		case SyncProviderWebDAV:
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
	cats []settingsCategory,
	selected int,
	searching bool,
	topSafe, rightSafe, bottomSafe, leftSafe float32,
) {
	c := ui.Current()
	t := peekTheme(c)
	_ = topSafe
	results := searchSettings(cats, s.SettingsView.Query)
	scrollKey := "mb-set-scroll-search"
	if !searching && selected >= 0 && selected < len(cats) {
		scrollKey = "mb-set-scroll-" + cats[selected].ID
	}

	type groupedSet struct {
		catIdx int
		grpIdx int
		items  []int
	}
	var grouped []groupedSet
	for _, res := range results {
		if !searching && res.Category != selected {
			continue
		}
		if n := len(grouped); n > 0 && grouped[n-1].catIdx == res.Category && grouped[n-1].grpIdx == res.Group {
			grouped[n-1].items = append(grouped[n-1].items, res.Item)
		} else {
			grouped = append(grouped, groupedSet{catIdx: res.Category, grpIdx: res.Group, items: []int{res.Item}})
		}
	}

	if !searching && selected >= 0 && selected < len(cats) && cats[selected].ID == "asternous" {
		ui.Box().Key("mb-set-asternous").Style(
			style.Width(style.Fill),
			style.Grow(1),
			style.Basis(0),
			style.MinHeight(0),
			style.Padding(0, rightSafe, bottomSafe, leftSafe),
		).Children(func() {
			nousui.RenderSettings(s.ensureNousStore(), true, s.saveNousSettings)
		})
		return
	}
	if !searching && selected >= 0 && selected < len(cats) && cats[selected].ID == "plugins" {
		ui.Box().Key("mb-set-plugins").Style(
			style.Width(style.Fill),
			style.Grow(1),
			style.Basis(0),
			style.MinHeight(0),
			style.Padding(0, rightSafe, bottomSafe, leftSafe),
		).Children(func() {
			s.renderPluginsSettingsBody(tok, true)
		})
		return
	}

	ui.ScrollView().Key(scrollKey).Scrollbars(false).Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(4), t.Space(4)+rightSafe, max(float32(112), s.MobileBottomReserve()+float32(tok.Spacing48))+bottomSafe, t.Space(4)+leftSafe), style.Gap(t.Space(4))).Children(func() {
			lastCat := -1
			for _, g := range grouped {
				cat := cats[g.catIdx]
				grp := cat.Groups[g.grpIdx]
				if searching && lastCat != g.catIdx {
					ui.Text(cat.Title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
				}
				lastCat = g.catIdx

				if grp.Title != "" || grp.Actions != nil {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2)), style.Padding(0, float32(tok.Spacing4))).Children(func() {
						ui.Text(grp.Title).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0))
						if grp.Actions != nil {
							grp.Actions()
						}
					})
				}

				if len(g.items) == 1 && grp.Items[g.items[0]].ID == "mobile-toolbar-customize" {
					it := grp.Items[g.items[0]]
					ui.Column().Key("mb-set-it-"+cat.ID+"-"+grp.ID+"-"+it.ID).Style(style.Width(style.Fill)).Children(func() {
						if it.Content != nil {
							it.Content()
						}
					})
					continue
				}

				// One inset-grouped Surface card per settingsGroup with 16px-inset hairline dividers
				grpCard := ui.Column().Key("mb-set-grp-"+cat.ID+"-"+grp.ID).Style(
					style.Width(style.Fill),
					style.Radius(float32(tok.PanelRadius)),
					style.Background(tok.Surface),
					style.Shadow(style.BoxShadow{Y: 1, Blur: 3, Color: tok.ShadowAmbient}),
					style.Overflow(style.Clip),
				)
				if tok.Dark {
					theme.ApplyTopLitBorder(grpCard, tok, 1)
				}
				itemsCopy := g.items
				grpCard.Children(func() {
					for i, itemIdx := range itemsCopy {
						it := grp.Items[itemIdx]
						if i > 0 {
							ui.Row().Style(style.Width(style.Fill), style.Padding(0, 0, 0, float32(tok.Spacing16))).Children(func() {
								ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
							})
						}
						rowBox := ui.Column().Key("mb-set-it-" + cat.ID + "-" + grp.ID + "-" + it.ID).Style(style.Width(style.Fill))
						rowBox.Children(func() {
							if it.Content != nil {
								ui.Box().Style(style.Width(style.Fill), style.Padding(t.Space(3), t.Space(4))).Children(it.Content)
								return
							}
							if it.Stacked {
								ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(3), t.Space(4)), style.Gap(t.Space(2))).Children(func() {
									if it.Title != "" || it.Description != "" || it.DescriptionContent != nil {
										ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
											if it.Title != "" {
												ui.Text(it.Title).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Medium), style.TextColor(tok.Text))
											}
											switch {
											case it.DescriptionContent != nil:
												ui.RichText(func() {
													it.DescriptionContent()
												}).Style(style.Width(style.Fill), style.TextColor(tok.TextMuted), style.FontSize(float32(tok.TextMeta)), style.Wrap(true))
											case it.Description != "":
												ui.Text(it.Description).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
											}
										})
									}
									if it.Build != nil {
										it.Build()
									}
								})
								return
							}
							// Horizontal iOS row: [ Title + Description (Grow 1) | Trailing Control ]
							ui.Row().Style(
								style.Width(style.Fill),
								style.MinHeight(float32(tok.Spacing48)),
								style.Padding(t.Space(3), t.Space(4)),
								style.Align(style.Center),
								style.Justify(style.SpaceBetween),
								style.Gap(t.Space(3)),
							).Children(func() {
								ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
									if it.Title != "" {
										ui.Text(it.Title).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Medium), style.TextColor(tok.Text))
									}
									switch {
									case it.DescriptionContent != nil:
										ui.RichText(func() {
											it.DescriptionContent()
										}).Style(style.Width(style.Fill), style.TextColor(tok.TextMuted), style.FontSize(float32(tok.TextMeta)), style.Wrap(true))
									case it.Description != "":
										ui.Text(it.Description).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
									}
								})
								if it.Build != nil {
									ui.Box().Style(style.NoShrink(true)).Children(func() {
										it.Build()
									})
								}
							})
						})
					}
				})
			}
			if len(grouped) == 0 {
				kit.EmptyStateCard(tok, kit.EmptyStateProps{
					Icon:        lucide.Search(),
					Title:       "无匹配设置项",
					Hint:        "尝试更换关键词或清空搜索词查看全部设置。",
					ActionLabel: "清空搜索",
					OnAction: func() {
						s.SettingsView.Query = ""
						s.Invalidate()
					},
				})
			}
		})
	})
}

func (s *Shell) obsidianSettingsCategories() []settingsCategory {
	c := ui.Current()
	tok := peekTokens(c)
	isMobile := s.PeekMobileLayout()
	isMobileOS := runtime.GOOS == "ios" || runtime.GOOS == "android"

	setNativeThemeSource := func(src mygo.ThemeSource) {
		if s.window != nil || s.desktopWin != nil || s.mobileWin != nil {
			mygo.Theme.SetSource(src)
		}
	}

	applyThemeChoice := func(choice string) {
		s.ThemeSource = choice
		s.cachedTheme = nil
		s.cachedThemeKey = ""
		switch choice {
		case "light":
			if s.ThemePreset == theme.PresetDarkroom {
				s.ThemePreset = s.fallbackLightPreset()
			}
			s.SyncThemeLook()
			setNativeThemeSource(mygo.ThemeLight)
			if c != nil {
				c.SetTheme(theme.PaletteFor(s.ThemePreset, false, s.LiquidGlass))
			}
		case "dark":
			s.SyncThemeLook()
			setNativeThemeSource(mygo.ThemeDark)
			if c != nil {
				c.SetTheme(theme.PaletteFor(s.ThemePreset, true, s.LiquidGlass))
			}
		default:
			setNativeThemeSource(mygo.ThemeSystem)
			if c != nil && s.ThemePreset == theme.PresetDarkroom {
				c.SetThemes(
					theme.PaletteFor(s.fallbackLightPreset(), false, s.LiquidGlass),
					theme.PaletteFor(theme.PresetDarkroom, true, s.LiquidGlass),
				)
				if !peekTheme(c).Dark {
					s.ThemePreset = s.fallbackLightPreset()
				}
			}
			s.SyncThemeLook()
			if c != nil {
				tokens.ApplyThemes(c)
			}
		}
		s.notifySettingsChanged()
		s.Invalidate()
	}

	vaultCat := settingsCategory{
		ID:      "vault",
		Title:   "文件与库",
		Section: "工作区",
		Icon:    lucide.FolderOpen(),
		Groups: []settingsGroup{
			{
				ID:    "vault-location",
				Title: "实验库",
				Items: []settingsItem{
					{
						ID:       "vault-path",
						Title:    "当前库路径",
						Keywords: []string{"vault", "path", "目录", "路径", "切换"},
						Stacked:  true,
						Build: func() {
							pool := s.signalPool()
							vpSig := pool.String("vault-path-input", &s.VaultPathInput)
							if s.PeekMobileLayout() {
								t := peekTheme(ui.Current())
								ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
									components.TextBox(vpSig, components.TextBoxOptions{Placeholder: "选择本地实验库目录"}).Style(style.Width(style.Fill))
									ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(t.Space(2)), style.Align(style.Center)).Children(func() {
										if s.OnPickVaultPath != nil {
											components.Button("浏览…", components.ButtonOutline).OnClick(func() {
												if picked := strings.TrimSpace(s.OnPickVaultPath()); picked != "" {
													s.VaultPathInput = picked
													vpSig.Set(picked)
													if s.OnSwitchVaultPath != nil {
														s.OnSwitchVaultPath(picked)
													}
													s.Invalidate()
												}
											})
										}
										components.Button("切换 / 新建实验库", components.ButtonOutline).OnClick(func() {
											s.VaultSettingsOpen = false
											s.openVaultLauncher()
											s.Invalidate()
										})
									})
								})
								return
							}
							ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
								ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
									components.TextBox(vpSig, components.TextBoxOptions{Placeholder: "选择本地实验库目录"}).Style(style.Width(style.Fill))
								})
								if s.OnPickVaultPath != nil {
									components.Button("浏览…", components.ButtonOutline).OnClick(func() {
										if picked := strings.TrimSpace(s.OnPickVaultPath()); picked != "" {
											s.VaultPathInput = picked
											vpSig.Set(picked)
											if s.OnSwitchVaultPath != nil {
												s.OnSwitchVaultPath(picked)
											}
											s.Invalidate()
										}
									})
								}
								if s.OnSwitchVaultPath != nil {
									components.Button("切换", components.ButtonSecondary).OnClick(func() {
										s.OnSwitchVaultPath(strings.TrimSpace(s.VaultPathInput))
										s.VaultSettingsOpen = false
										s.Invalidate()
									})
								}
								if s.OnRevealInExplorer != nil {
									components.Button("打开目录", components.ButtonOutline).OnClick(func() {
										s.OnRevealInExplorer("")
									})
								}
							})
						},
					},
					{
						ID:       "hide-assets",
						Title:    "隐藏 assets 文件夹",
						Keywords: []string{"assets", "隐藏", "附件", "树"},
						Build: func() {
							settingsSwitch(s.signalPool(), "hide-assets", &s.HideAssetsInTree, "隐藏 assets", func() {
								if s.OnToggleHideAssets != nil {
									s.OnToggleHideAssets(s.HideAssetsInTree)
								}
								s.notifySettingsChanged()
								s.Invalidate()
							})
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
							settingsSwitch(s.signalPool(), "auto-archive-assets", &s.AutoArchiveAssets, "自动存至 assets", func() {
								s.notifySettingsChanged()
								s.Invalidate()
							})
						},
					},
					{
						ID:       "default-proj",
						Title:    "新建笔记默认位置",
						Keywords: []string{"project", "folder", "默认", "新建", "项目", "笔记", "实验"},
						Build: func() {
							c := ui.Current()
							choices := append([]string{"", "/"}, s.VaultFolders...)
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
							opts := make([]components.SelectOption[string], len(choices))
							for i, ch := range choices {
								opts[i] = components.SelectOption[string]{Value: ch, Label: labelFor(ch)}
							}
							w := peekTheme(c).Space(32)
							settingsSelect(s, "default-project-dir", s.DefaultProjectDir, opts, w, func(v string) {
								s.DefaultProjectDir = v
								s.notifySettingsChanged()
								s.Invalidate()
							})
						},
					},
					{
						ID:       "template-folder",
						Title:    "模板文件夹位置",
						Keywords: []string{"template", "folder", "模板", "文件夹", "位置"},
						Stacked:  true,
						Build: func() {
							if strings.TrimSpace(s.TemplateFolder) == "" {
								s.TemplateFolder = "templates"
							}
							tplSig := s.signalPool().String("vault-template-folder", &s.TemplateFolder)
							ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
								ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
									components.TextBox(tplSig, components.TextBoxOptions{
										Label:       "模板文件夹位置",
										Placeholder: "templates",
									}).Key("settings-template-folder-input").Style(style.Width(style.Fill)).OnChange(func() {
										val := strings.TrimSpace(tplSig.Peek())
										if val == "" {
											val = "templates"
										}
										s.TemplateFolder = val
										if s.OnSetTemplateFolder != nil {
											s.OnSetTemplateFolder(val)
										}
										s.notifySettingsChanged()
									})
								})
								if s.OnSeedDefaultTemplates != nil {
									components.Button("导入常用模板", components.ButtonGhost).Key("settings-seed-templates-btn").OnClick(func() {
										s.OnSeedDefaultTemplates()
										s.Invalidate()
									})
								}
							})
						},
					},
				},
			},
			{
				ID:    "vault-watch-ingest",
				Title: "仪器数据自动导入",
				Items: []settingsItem{
					{
						ID:       "watch-ingest-enabled",
						Title:    "启用仪器目录监听",
						Keywords: []string{"watch", "ingest", "instrument", "csv", "xlsx", "仪器", "监听", "自动导入"},
						Build: func() {
							settingsSwitch(s.signalPool(), "watch-ingest-enabled", &s.WatchIngestEnabled, "启用仪器目录监听", func() {
								if s.OnSaveWatchIngest != nil {
									s.OnSaveWatchIngest(s.WatchIngestEnabled, strings.TrimSpace(s.WatchIngestDir))
								}
								s.notifySettingsChanged()
								s.Invalidate()
							})
						},
					},
					{
						ID:       "watch-ingest-dir",
						Title:    "仪器导出监听目录",
						Keywords: []string{"watch", "folder", "dir", "path", "仪器目录", "导出目录"},
						Stacked:     true,
						Build: func() {
							wdSig := s.signalPool().String("watch-ingest-dir", &s.WatchIngestDir)
							ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
									ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
										components.TextBox(wdSig, components.TextBoxOptions{
											Placeholder: "例如：D:\\InstrumentExports\\BioTek",
										}).Style(style.Width(style.Fill)).OnChange(func() {
											s.WatchIngestDir = wdSig.Peek()
											if s.OnSaveWatchIngest != nil {
												s.OnSaveWatchIngest(s.WatchIngestEnabled, strings.TrimSpace(s.WatchIngestDir))
											}
										})
									})
									if !isMobile && s.OnPickWatchDir != nil {
										components.Button("浏览…", components.ButtonOutline).OnClick(func() {
											if picked := strings.TrimSpace(s.OnPickWatchDir()); picked != "" {
												s.WatchIngestDir = picked
												wdSig.Set(picked)
												if s.OnSaveWatchIngest != nil {
													s.OnSaveWatchIngest(s.WatchIngestEnabled, picked)
												}
												s.Invalidate()
											}
										})
									}
									if s.OnScanWatchDirNow != nil {
										components.Button("立即扫描", components.ButtonSecondary).OnClick(func() {
											if s.OnSaveWatchIngest != nil {
												s.OnSaveWatchIngest(s.WatchIngestEnabled, strings.TrimSpace(s.WatchIngestDir))
											}
											s.OnScanWatchDirNow()
											s.Invalidate()
										})
									}
								})
								if strings.TrimSpace(s.WatchIngestStatus) != "" {
									ui.Text(s.WatchIngestStatus).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								}
							})
						},
					},
				},
			},
			{
				ID:    "vault-trash",
				Title: "文件恢复",
				Items: []settingsItem{
					{
						ID:       "trash-restore-list",
						Title:    "回收站",
						Keywords: []string{"trash", "restore", "回收站", "恢复", "删除"},
						Stacked:  len(s.TrashItems) > 0,
						Build: func() {
							if len(s.TrashItems) == 0 {
								ui.Text("空").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.NoShrink(true))
								return
							}
							ui.Column().Style(style.Width(style.Fill)).Children(func() {
								limit := len(s.TrashItems)
								if limit > 8 {
									limit = 8
								}
								for i := 0; i < limit; i++ {
									it := s.TrashItems[i]
									if i > 0 {
										ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
									}
									ui.Row().Key("trash-it-"+it.TrashName).Style(style.Width(style.Fill), style.Align(style.Center), style.Padding(float32(tok.Spacing8), 0), style.Gap(float32(tok.Spacing8))).Children(func() {
										ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
											ui.Text(it.OrigRel).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
											ui.Text(it.DeletedAt.Local().Format("2006-01-02 15:04")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
										})
										components.Button("还原", components.ButtonSecondary).OnClick(func() {
											if s.OnVaultRestoreTrash != nil {
												s.OnVaultRestoreTrash(it.TrashName)
											}
										})
									})
								}
							})
						},
					},
					{
						ID:       "snapshot-recovery-list",
						Title:    "历史版本快照",
						Keywords: []string{"snapshot", "recovery", "history", "文件恢复", "快照", "历史版本", "恢复"},
						Stacked:  (s.RenderRecoverySnapshots != nil && s.CurrentDocRelPath != "") || len(s.CurrentSnapshots) > 0,
						Build: func() {
							if s.CurrentDocRelPath == "" {
								ui.Text("需打开实验").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.NoShrink(true))
								return
							}
							if s.RenderRecoverySnapshots != nil {
								s.RenderRecoverySnapshots(s.CurrentDocRelPath)
								return
							}
							if len(s.CurrentSnapshots) == 0 {
								ui.Text("暂无快照").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.NoShrink(true))
								return
							}
							ui.Column().Style(style.Width(style.Fill)).Children(func() {
								limit := len(s.CurrentSnapshots)
								if limit > 8 {
									limit = 8
								}
								for i := 0; i < limit; i++ {
									sn := s.CurrentSnapshots[i]
									if i > 0 {
										ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
									}
									ui.Row().Key("snap-"+sn.ID).Style(style.Width(style.Fill), style.Align(style.Center), style.Padding(float32(tok.Spacing8), 0), style.Gap(float32(tok.Spacing8))).Children(func() {
										ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
											ui.Text(sn.CreatedAt.Local().Format("2006-01-02 15:04:05")).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.FontFeatures("tnum"))
											ui.Text(fmt.Sprintf("%d B · %s", sn.Size, sn.RelPath)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.FontFeatures("tnum"))
										})
										components.Button("恢复此版本", components.ButtonSecondary).OnClick(func() {
											if s.OnRestoreSnapshot != nil {
												s.OnRestoreSnapshot(s.CurrentDocRelPath, sn.ID)
											}
										})
									})
								}
							})
						},
					},
					{
						ID:       "vault-backup-zip",
						Title:    "整库备份与恢复",
						Keywords: []string{"backup", "restore", "zip", "备份", "恢复", "整库", "导出"},
						Stacked:     true,
						Build: func() {
							ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
								components.Button("导出整库 .zip 备份", components.ButtonSecondary).OnClick(func() {
									if s.OnVaultBackupZip != nil {
										s.OnVaultBackupZip()
									}
								})
								components.Button("从 .zip 恢复整库", components.ButtonOutline).OnClick(func() {
									if s.OnVaultRestoreZip != nil {
										s.OnVaultRestoreZip()
									}
								})
							})
						},
					},
				},
			},
		},
	}

	var mobileItems []settingsItem
	if !isMobileOS {
		mobileItems = append(mobileItems, settingsItem{
			ID:       "mobile-preview",
			Title:    "移动端单栏预览",
			Keywords: []string{"mobile", "android", "ios", "touch", "移动端", "自适应"},
			Build: func() {
				settingsSwitch(s.signalPool(), "mobile-preview", &s.ForceMobilePreview, "移动预览模式", func() {
					s.MobileDrawer = ""
					s.MobileTabSwitcherOpen = false
					s.Invalidate()
				})
			},
		})
	}
	if s.ForceMobilePreview || isMobile {
		mobileItems = append(mobileItems,
			settingsItem{
				ID:       "mobile-pull-action",
				Title:    "顶部下拉快捷动作",
				Keywords: []string{"pull", "quick action", "下拉", "快捷手势", "命令面板"},
				Build: func() {
					opts := []components.SelectOption[string]{
						{Value: "palette", Label: "命令面板"},
						{Value: "new_exp", Label: "新建实验"},
						{Value: "calc", Label: "速算与计时"},
						{Value: "tree", Label: "实验库"},
					}
					settingsSelect(s, "mobile-pull-action", s.MobilePullAction, opts, peekTheme(c).Space(32), func(v string) {
						s.MobilePullAction = v
						mygo.Haptics.Selection()
						s.notifySettingsChanged()
						s.Invalidate()
					})
				},
			},
			settingsItem{
				ID:       "mobile-autohide-dock",
				Title:    "滚动时自动收起底栏",
				Keywords: []string{"autohide", "dock", "scroll", "悬浮", "底栏"},
				Build: func() {
					settingsSwitch(s.signalPool(), "mobile-autohide-dock", &s.MobileAutoHideDock, "自动隐藏底栏", func() {
						if !s.MobileAutoHideDock {
							s.MobileDockHidden = false
						}
						s.notifySettingsChanged()
						s.Invalidate()
					})
				},
			},
			settingsItem{
				ID:       "mobile-edit-toolbar",
				Title:    "编辑态显示底部工具条",
				Keywords: []string{"toolbar", "edit", "mobile", "工具栏", "编辑"},
				Build: func() {
					settingsSwitch(s.signalPool(), "mobile-edit-toolbar", &s.MobileEditToolbar, "移动编辑工具条", func() {
						s.MobileDockForceNav = false
						s.notifySettingsChanged()
						s.Invalidate()
					})
				},
			},
			settingsItem{
				ID:       "mobile-toolbar-customize",
				Title:    "自定义移动端编辑工具栏",
				Keywords: []string{"toolbar", "customize", "order", "visible", "工具栏", "排序", "显隐", "移动端"},
				Stacked:  true,
				Build: func() {
					specs := s.MobileToolbarOrderedSpecs()
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Text(fmt.Sprintf("共 %d 项", len(specs))).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.Grow(1), style.MinWidth(0))
							components.Button("恢复默认工具栏", components.ButtonGhost).OnClick(func() {
								mygo.Haptics.Selection()
								s.ResetMobileToolbarConfig()
								s.Invalidate()
							})
						})
						ui.Column().Style(style.Width(style.Fill)).Children(func() {
							isMobile := s.PeekMobileLayout()
							for idx, spec := range specs {
								idx := idx
								spec := spec
								vis := s.IsMobileToolbarActionVisible(spec.ID)
								if idx > 0 {
									ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
								}
								ui.Row().Key("mb-tb-cfg-"+spec.ID).Style(style.Width(style.Fill), style.Align(style.Center), style.Padding(float32(tok.Spacing8), 0), style.Gap(float32(tok.Spacing8))).Children(func() {
									kit.IconBox(tok, spec.Icon, tok.Text)
									if isMobile {
										ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
											ui.Text(spec.Label).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
											ui.Text(spec.Group).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
										})
									} else {
										ui.Text(spec.Label).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
										ui.Text(spec.Group).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.NoShrink(true))
									}
									components.IconButton(lucide.ChevronUp(), "上移 "+spec.Label, components.ButtonGhost).
										Key("mb-tb-up-" + spec.ID).
										Disabled(idx == 0).
										OnClick(func() {
											mygo.Haptics.Selection()
											s.MoveMobileToolbarAction(spec.ID, -1)
											s.Invalidate()
										})
									components.IconButton(lucide.ChevronDown(), "下移 "+spec.Label, components.ButtonGhost).
										Key("mb-tb-dn-" + spec.ID).
										Disabled(idx == len(specs)-1).
										OnClick(func() {
											mygo.Haptics.Selection()
											s.MoveMobileToolbarAction(spec.ID, 1)
											s.Invalidate()
										})
									visSig := s.boolSignal("mb-tb-vis-"+spec.ID, vis, nil)
									components.Switch(visSig, "").Key("mb-tb-vis-" + spec.ID).Label("显示 " + spec.Label).OnChange(func() {
										mygo.Haptics.Selection()
										s.SetMobileToolbarActionVisible(spec.ID, visSig.Peek())
										s.Invalidate()
									})
								})
							}
						})
					})
				},
			},
		)
	}

	appearanceCat := settingsCategory{
		ID:      "appearance",
		Title:   "外观",
		Section: "工作区",
		Icon:    lucide.Palette(),
		Groups: []settingsGroup{
			{
				ID:    "theme-group",
				Title: "界面风格",
				Items: []settingsItem{
					{
						ID:       "theme-mode",
						Title:    "外观模式",
						Keywords: []string{"theme", "dark", "light", "system", "主题", "深色", "浅色"},
						Build: func() {
							c := ui.Current()
							opts := []components.SelectOption[string]{
								{Value: "system", Label: "跟随系统"},
								{Value: "light", Label: "浅色"},
								{Value: "dark", Label: "深色"},
							}
							settingsSelect(s, "theme-mode", s.ThemeSource, opts, peekTheme(c).Space(32), func(v string) {
								applyThemeChoice(v)
							})
						},
					},
					{
						ID:       "theme-preset",
						Title:    "配色方案",
						Keywords: []string{"preset", "paper", "warm", "amber", "zinc", "darkroom", "night", "配色", "主题", "外观", "默认", "暖纸", "柔暖", "冷灰", "纯黑", "深色", "浅色"},
						Stacked:  true,
						Build: func() {
							c := ui.Current()
							switch s.ThemePreset {
							case theme.PresetPaper, theme.PresetWarm, theme.PresetAmber, theme.PresetZinc, theme.PresetDarkroom:
							default:
								s.ThemePreset = theme.PresetPaper
							}
							type presetSpec struct {
								Value     string
								Label     string
								LightDesc string
								DarkDesc  string
							}
							presets := []presetSpec{
								{theme.PresetPaper, "默认", "浅色白纸", "深色"},
								{theme.PresetWarm, "暖纸", "米白暖纸", "深暖灰"},
								{theme.PresetAmber, "柔暖", "柔和灰暖", "深灰暖"},
								{theme.PresetZinc, "冷灰", "浅冷灰", "深冷灰"},
								{theme.PresetDarkroom, "纯黑", "纯黑背景", "纯黑背景"},
							}
							renderPresetTile := func(pr presetSpec) {
								disabled := pr.Value == theme.PresetDarkroom && !tok.Dark
								active := !disabled && s.ThemePreset == pr.Value
								pt := theme.TokensFor(pr.Value, tok.Dark, tok.LiquidGlass)
								desc := pr.LightDesc
								if tok.Dark {
									desc = pr.DarkDesc
								} else if disabled {
									desc = "纯黑背景（深色可用）"
								}
								bg := tok.Surface
								borderCol := tok.BorderSubtle
								var borderW float32 = 1
								if active {
									bg = tok.SelectedRow
									borderCol = tok.Accent
								}
								tileAttrs := []style.Attr{
									style.Width(style.Fill),
									style.MinWidth(0),
									style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
									style.Radius(float32(tok.ControlRadius)),
									style.Background(bg),
									style.BorderWidth(borderW),
									style.BorderColor(borderCol),
									style.Justify(style.Start),
									style.Align(style.Center),
									style.When(!active && !disabled, style.Hover(style.Background(tok.GhostHover))),
									ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
								}
								if disabled {
									tileAttrs = append(tileAttrs, style.Opacity(0.45))
								}
								tile := ui.ButtonBase().Key("set-preset-"+pr.Value).
									Role(ui.RoleRadio).
									Label(pr.Label).
									Checked(active).
									Disabled(disabled).
									Style(tileAttrs...).
									OnClick(func() {
										if disabled {
											return
										}
										if s.ThemePreset != pr.Value {
											if pr.Value != theme.PresetDarkroom {
												s.rememberLightPreset(pr.Value)
											}
											s.ThemePreset = pr.Value
											s.cachedTheme = nil
											s.cachedThemeKey = ""
											s.SyncThemeLook()
											if c != nil {
												switch {
												case pr.Value == theme.PresetDarkroom:
													c.SetTheme(theme.PaletteFor(pr.Value, true, s.LiquidGlass))
												case s.ThemeSource == "light":
													c.SetTheme(theme.PaletteFor(pr.Value, false, s.LiquidGlass))
												case s.ThemeSource == "dark":
													c.SetTheme(theme.PaletteFor(pr.Value, true, s.LiquidGlass))
												default:
													setNativeThemeSource(mygo.ThemeSystem)
													tokens.ApplyThemes(c)
												}
											}
											s.notifySettingsChanged()
											s.Invalidate()
										}
									})
								if disabled {
									components.Tooltip(tile, "切换到深色模式后可使用纯黑配色")
								}
								theme.ApplyTactilePress(tile)
								kit.ApplyFocusRing(tile, tok)
								tile.Children(func() {
									ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
										// 2-swatch geometric preview (Surface + Accent from preset tokens)
										ui.Box().Style(
											style.Width(float32(tok.Spacing24)+float32(tok.Spacing4)),
											style.Height(float32(tok.Spacing16)),
											style.Radius(float32(tok.ControlRadius)*0.5),
											style.BorderWidth(1),
											style.BorderColor(tok.Line2),
											style.Overflow(style.Clip),
											style.NoShrink(true),
										).Children(func() {
											ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(0)).Children(func() {
												ui.Box().Style(style.Grow(3), style.Height(style.Fill), style.Background(pt.Surface))
												ui.Box().Style(style.Grow(2), style.Height(style.Fill), style.Background(pt.Accent))
											})
										})
										ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
											fw := style.Medium
											if active {
												fw = style.Semibold
											}
											ui.Text(pr.Label).Style(
												style.FontSize(float32(tok.TextData)),
												style.FontWeight(fw),
												style.TextColor(tok.Text),
												style.SingleLine(true),
												style.Ellipsis("…"),
											)
											ui.Text(desc).Style(
												style.FontSize(float32(tok.TextMeta)),
												style.TextColor(tok.TextMuted),
												style.SingleLine(true),
												style.Ellipsis("…"),
											)
										})
										if active {
											geo.StatusGlyph(tok.Tokens, geo.StatusDone,
												geo.WithStatusSize(12),
												geo.WithStatusColor(tok.Accent),
												geo.WithStatusLabel("已选中"),
											)
										}
									})
								})
							}
							ui.Column().Role(ui.RoleRadioGroup).Label("配色方案").Style(
								style.Width(style.Fill),
								style.Gap(float32(tok.Spacing8)),
							).Children(func() {
								ui.Box().Style(
									style.Width(style.Fill),
									style.Columns(style.Repeat(2, style.Fr(1))),
									style.Gap(float32(tok.Spacing8)),
								).Children(func() {
									for _, pr := range presets[:4] {
										renderPresetTile(pr)
									}
								})
								for _, pr := range presets[4:] {
									renderPresetTile(pr)
								}
							})
						},
					},
					{
						ID:       "liquid-glass",
						Title:    "液态玻璃",
						Keywords: []string{"glass", "liquid", "blur", "液态玻璃", "毛玻璃"},
						Build: func() {
							settingsSwitch(s.signalPool(), "liquid-glass", &s.LiquidGlass, "液态玻璃", func() {
								s.SyncThemeLook()
								s.notifySettingsChanged()
								s.Invalidate()
							})
						},
					},
					{
						ID:    "text-scale",
						Title: "界面缩放",
						Description: func() string {
							if isMobile {
								return ""
							}
							return "Ctrl+= / Ctrl+- / Ctrl+0"
						}(),
						Keywords: []string{"font", "scale", "zoom", "字号", "图标", "缩放"},
						Build: func() {
							c := ui.Current()
							scaleStr := fmt.Sprintf("%.2f", s.TextScale)
							if s.TextScale <= 0 {
								scaleStr = "0.00"
							}
							opts := []components.SelectOption[string]{
								{Value: "0.00", Label: "跟随系统"},
								{Value: "0.90", Label: "90%"},
								{Value: "1.00", Label: "100%"},
								{Value: "1.10", Label: "110%"},
								{Value: "1.15", Label: "115%"},
								{Value: "1.25", Label: "125%"},
								{Value: "1.35", Label: "135%"},
								{Value: "1.50", Label: "150%"},
							}
							settingsSelect(s, "text-scale", scaleStr, opts, peekTheme(c).Space(32), func(v string) {
								switch v {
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
								s.Invalidate()
							})
						},
					},
					{
						ID:       "ui-density",
						Title:    "界面密度",
						Keywords: []string{"density", "compact", "comfortable", "密度", "紧凑", "标准", "舒适"},
						Stacked:  true,
						Build: func() {
							s.Density = theme.NormalizeDensity(s.Density)
							type densitySpec struct {
								Value     string
								Label     string
								MeterFrac float32
							}
							densities := []densitySpec{
								{theme.DensityCompact, "紧凑", 1.0},
								{theme.DensityDefault, "标准", 0.66},
								{theme.DensityComfortable, "舒适", 0.34},
							}
							ui.Box().Role(ui.RoleRadioGroup).Label("界面密度").Style(
								style.Width(style.Fill),
								style.Columns(style.Repeat(3, style.Fr(1))),
								style.Gap(float32(tok.Spacing8)),
							).Children(func() {
								for _, d := range densities {
									d := d
									active := s.Density == d.Value
									bg := tok.Surface
									borderCol := tok.BorderSubtle
									meterCol := tok.TextMuted.Alpha(0.75)
									fg := tok.TextMuted
									fw := style.Medium
									if active {
										bg = tok.SelectedRow
										borderCol = tok.Accent
										meterCol = tok.Accent
										fg = tok.Text
										fw = style.Semibold
									}
									btn := ui.ButtonBase().Key("set-density-"+d.Value).
										Role(ui.RoleRadio).
										Label(d.Label).
										Checked(active).
										Style(
											style.Width(style.Fill),
											style.MinWidth(0),
											style.Padding(float32(tok.Spacing8), float32(tok.Spacing8)),
											style.Radius(float32(tok.ControlRadius)),
											style.Background(bg),
											style.BorderWidth(1),
											style.BorderColor(borderCol),
											style.Align(style.Center),
											style.Justify(style.Center),
											style.When(!active, style.Hover(style.Background(tok.GhostHover))),
											ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
										).
										OnClick(func() {
											if s.Density != d.Value {
												s.Density = d.Value
												s.SyncThemeLook()
												s.notifySettingsChanged()
												s.Invalidate()
											}
										})
									theme.ApplyTactilePress(btn)
									kit.ApplyFocusRing(btn, tok)
									btn.Children(func() {
										ui.Row().Style(style.Align(style.Center), style.Justify(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
											geo.DensityMeter(tok.Tokens, d.MeterFrac,
												geo.WithDensityStyle(geo.DensityDiscrete),
												geo.WithDensityBars(3),
												geo.WithDensityWidth(24),
												geo.WithDensityHeight(6),
												geo.WithDensityColor(meterCol),
												geo.WithDensityLabel(d.Label),
											)
											ui.Text(d.Label).Style(
												style.FontSize(float32(tok.TextData)),
												style.FontWeight(fw),
												style.TextColor(fg),
												style.SingleLine(true),
											)
										})
									})
								}
							})
						},
					},
					{
						ID:       "reduce-motion",
						Title:    "减弱动效",
						Keywords: []string{"motion", "animation", "reduce", "动效", "无障碍"},
						Build: func() {
							settingsSwitch(s.signalPool(), "reduce-motion", &s.ReduceMotion, "减弱动效", func() {
								s.SyncThemeLook()
								s.notifySettingsChanged()
								s.Invalidate()
							})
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

	editorCat := settingsCategory{
		ID:      "editor",
		Title:   "编辑器",
		Section: "工作区",
		Icon:    lucide.SlidersHorizontal(),
		Groups: []settingsGroup{
			{
				ID:    "doc-defaults",
				Title: "实验默认",
				Items: []settingsItem{
					{
						ID:       "default-open-mode",
						Title:    "默认打开视图",
						Keywords: []string{"mode", "edit", "read", "编辑", "阅读", "默认"},
						Build: func() {
							// Avoid components.Tabs inside Settings Dialog (Onevra Tabs.Draw panics on Dialog Exit transition).
							// Keep Shrink(0) on container and buttons so right-hand segmented pills never clip text (FB-103901).
							modeTrack := ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Padding(float32(tok.Spacing4)*0.5), style.Radius(float32(tok.ControlRadius)), style.BorderWidth(0), style.Gap(2))
							theme.ApplyRecessedWell(modeTrack, tok)
							modeTrack.Children(func() {
								pillShadow := style.Shadow(style.BoxShadow{Y: 1, Blur: 2, Color: tok.ShadowAmbient})
								if tok.Dark {
									pillShadow = style.Shadow(
										style.BoxShadow{Y: 1, Color: tok.SpecularRimTop, Inset: true},
										style.BoxShadow{Y: 1, Blur: 2, Color: tok.ShadowAmbient},
									)
								}
								for _, item := range []struct{ key, lbl string }{{"edit", "编辑态"}, {"read", "阅读态"}} {
									item := item
									active := s.DefaultOpenMode == item.key || (s.DefaultOpenMode == "" && item.key == "edit")
									fg := tok.TextMuted
									if active {
										fg = tok.Text
									}
									btnAttrs := []style.Attr{
										style.NoShrink(true),
										style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
										style.Radius(tok.InnerControlRadius(tok.Spacing4 / 2)),
										style.BorderWidth(0),
										style.Background(style.Transparent),
										ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
									}
									if !active {
										btnAttrs = append(btnAttrs, style.Hover(style.Background(tok.GhostHover)))
									}
									btn := ui.ButtonBase().Key("set-open-mode-"+item.key).Label(item.lbl).Style(btnAttrs...)
									theme.ApplyTactilePress(btn)
									btn.OnClick(func() {
										if item.key != s.DefaultOpenMode {
											s.DefaultOpenMode = item.key
											s.notifySettingsChanged()
											s.Invalidate()
										}
									})
									btn.Children(func() {
										ui.Box().IgnoreInput(true).Style(
											style.Position(style.Absolute),
											style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
										).Children(func() {
											if active {
												ui.Box().IgnoreInput(true).Style(
													style.Position(style.Absolute),
													style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
													style.Radius(tok.InnerControlRadius(tok.Spacing4/2)),
													style.Background(tok.Surface),
													style.BorderWidth(0),
													pillShadow,
													theme.SharedPillTransition("set-open-mode-pill"),
												)
											}
										})
										fw := style.Medium
										if active {
											fw = style.Semibold
										}
										ui.Text(item.lbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(fw), style.TextColor(fg), style.SingleLine(true))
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
							raw := []int{6, 12, 24, 48, 96, 384}
							opts := make([]components.SelectOption[int], len(raw))
							for i, opt := range raw {
								opts[i] = components.SelectOption[int]{Value: opt, Label: fmt.Sprintf("%d 孔板", opt)}
							}
							settingsSelect(s, "default-plate-format", s.DefaultPlateFormat, opts, peekTheme(c).Space(28), func(v int) {
								s.DefaultPlateFormat = v
								s.notifySettingsChanged()
								s.Invalidate()
							})
						},
					},
					{
						ID:       "default-excess",
						Title:    "配液计算默认余量",
						Keywords: []string{"excess", "calculator", "余量", "配液"},
						Build: func() {
							c := ui.Current()
							raw := []int{10, 15, 20}
							opts := make([]components.SelectOption[int], len(raw))
							for i, opt := range raw {
								opts[i] = components.SelectOption[int]{Value: opt, Label: fmt.Sprintf("+%d%%", opt)}
							}
							settingsSelect(s, "default-excess", s.DefaultExcessPct, opts, peekTheme(c).Space(28), func(v int) {
								s.DefaultExcessPct = v
								s.notifySettingsChanged()
								s.Invalidate()
							})
						},
					},
				},
			},
		},
	}

	hotkeyGroupOrder := []string{"导航", "工作区", "编辑器", "文件树", "系统"}
	groupedSpecs := map[string][]hotkeySpec{}
	for _, spec := range defaultHotkeySpecs {
		groupedSpecs[spec.Group] = append(groupedSpecs[spec.Group], spec)
	}
	var hotkeyGroups []settingsGroup
	for gi, gName := range hotkeyGroupOrder {
		specs := groupedSpecs[gName]
		if len(specs) == 0 {
			continue
		}
		var actions func()
		if gi == 0 {
			actions = func() {
				components.Button("恢复默认", components.ButtonGhost).OnClick(func() {
					for _, spec := range defaultHotkeySpecs {
						s.Hotkeys[spec.ID] = spec.Default
					}
					s.hotkeySigs = nil
					s.hotkeyConflictSpecID = ""
					s.hotkeyConflictAcc = ""
					s.hotkeyConflictOtherID = ""
					s.hotkeyConflictOtherAction = ""
					s.notifySettingsChanged()
					s.Invalidate()
				})
			}
		}
		items := make([]settingsItem, 0, len(specs))
		for _, spec := range specs {
			spec := spec
			items = append(items, settingsItem{
				ID:       "hk-" + spec.ID,
				Title:    spec.Action,
				Keywords: []string{"hotkey", "shortcut", spec.Action, spec.Group, spec.Default},
				Build: func() {
					c := ui.Current()
					cur := s.HotkeyDisplay(spec.ID)
					curKS := parsePrimaryKeyShortcut(cur)
					unrenderable := cur != "" && !curKS.IsZero() && strings.TrimSpace(curKS.String()) == ""
					if s.hotkeySigs == nil {
						s.hotkeySigs = map[string]*ui.Signal[ui.KeyShortcut]{}
					}
					ksSig, ok := s.hotkeySigs[spec.ID]
					if !ok {
						if unrenderable {
							ksSig = ui.NewSignal(ui.KeyShortcut{})
						} else {
							ksSig = ui.NewSignal(curKS)
						}
						s.hotkeySigs[spec.ID] = ksSig
					}
					// Avoid mutating ksSig during render (MyGo OwnedWrites, FE-2026-021 G-021-1);
					// hotkey reset/overwrite callbacks clear s.hotkeySigs directly.
					findConflict := func(acc string) (string, string) {
						want := strings.ToLower(strings.TrimSpace(acc))
						if want == "" {
							return "", ""
						}
						wantKS := parsePrimaryKeyShortcut(acc)
						for _, other := range defaultHotkeySpecs {
							if other.ID == spec.ID {
								continue
							}
							otherCur := s.HotkeyDisplay(other.ID)
							if otherCur == "" {
								continue
							}
							for _, part := range strings.Split(otherCur, "/") {
								p := strings.TrimSpace(part)
								if strings.EqualFold(p, want) {
									return other.ID, other.Action
								}
								if !wantKS.IsZero() {
									if pks := parsePrimaryKeyShortcut(p); !pks.IsZero() && pks == wantKS {
										return other.ID, other.Action
									}
								}
							}
						}
						return "", ""
					}
					onRecordChange := func() {
						next := ksSig.Peek()
						if next.IsZero() {
							s.Hotkeys[spec.ID] = "none"
							if s.hotkeyConflictSpecID == spec.ID {
								s.hotkeyConflictSpecID = ""
								s.hotkeyConflictAcc = ""
								s.hotkeyConflictOtherID = ""
								s.hotkeyConflictOtherAction = ""
							}
							s.notifySettingsChanged()
							s.Invalidate()
							return
						}
						acc := strings.TrimSpace(formatKeyShortcutAccelerator(next))
						if acc == "" {
							return
						}
						if conflictID, conflictAction := findConflict(acc); conflictID != "" {
							s.hotkeyConflictSpecID = spec.ID
							s.hotkeyConflictAcc = acc
							s.hotkeyConflictOtherID = conflictID
							s.hotkeyConflictOtherAction = conflictAction
							s.Invalidate()
							return
						}
						s.Hotkeys[spec.ID] = acc
						if s.hotkeyConflictSpecID == spec.ID {
							s.hotkeyConflictSpecID = ""
							s.hotkeyConflictAcc = ""
							s.hotkeyConflictOtherID = ""
							s.hotkeyConflictOtherAction = ""
						}
						s.notifySettingsChanged()
						s.Invalidate()
					}
					renderControl := func(fill bool) {
						ui.Column().Style(style.Align(style.End), style.Gap(float32(tok.Spacing4))).Children(func() {
							if fill {
								ui.Box().Style(style.Width(style.Fill)).Children(func() {
									ph := "未绑定"
									if unrenderable {
										ph = cur
									}
									rec := components.ShortcutRecorder(ksSig).Label(spec.Action).Placeholder(ph)
									rec.Style(style.Width(style.Fill))
									rec.OnChange(onRecordChange)
								})
							} else if unrenderable {
								// MyGo's keyName omits KeyBackslash (e.g. Ctrl+\), so render the explicit keycap + unbind button.
								ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
									ui.Box().Key("hk-keycap-"+spec.ID).Style(
										style.MinWidth(peekTheme(c).Space(24)),
										style.MinHeight(float32(tok.InputHeight)),
										style.Padding(0, float32(tok.Spacing12)),
										style.Radius(float32(tok.ControlRadius)),
										style.Background(tok.Surface),
										style.BorderWidth(1),
										style.BorderColor(tok.BorderSubtle),
										style.Align(style.Center),
										style.Justify(style.Center),
									).Children(func() {
										ui.Text(cur).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.SingleLine(true))
									})
									components.IconButton(lucide.X(), "清除快捷键 "+spec.Action, components.ButtonGhost).Key("hk-clear-"+spec.ID).OnClick(func() {
										s.Hotkeys[spec.ID] = "none"
										ksSig.Set(ui.KeyShortcut{})
										s.notifySettingsChanged()
										s.Invalidate()
									})
								})
							} else {
								ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
									ui.Box().Style(style.Width(peekTheme(c).Space(36))).Children(func() {
										ph := "未绑定"
										rec := components.ShortcutRecorder(ksSig).Label(spec.Action).Placeholder(ph)
										rec.Style(style.Width(style.Fill))
										rec.OnChange(onRecordChange)
									})
								})
							}
							if s.hotkeyConflictSpecID == spec.ID && s.hotkeyConflictOtherID != "" {
								ui.Row().Key("hk-conflict-"+spec.ID).Style(
									style.Align(style.Center),
									style.Gap(float32(tok.Spacing8)),
									style.Wrap(true),
								).Children(func() {
									ui.Text(fmt.Sprintf("与「%s」冲突", s.hotkeyConflictOtherAction)).Style(
										style.FontSize(float32(tok.TextMeta)),
										style.TextColor(tok.TextMuted),
									)
									components.Button("覆盖", components.ButtonSecondary).Key("hk-conflict-overwrite-"+spec.ID).OnClick(func() {
										s.Hotkeys[s.hotkeyConflictOtherID] = "none"
										s.Hotkeys[spec.ID] = s.hotkeyConflictAcc
										s.hotkeySigs = nil
										s.hotkeyConflictSpecID = ""
										s.hotkeyConflictAcc = ""
										s.hotkeyConflictOtherID = ""
										s.hotkeyConflictOtherAction = ""
										s.notifySettingsChanged()
										s.Invalidate()
									})
									components.Button("取消", components.ButtonGhost).Key("hk-conflict-cancel-"+spec.ID).OnClick(func() {
										ksSig.Set(curKS)
										s.hotkeyConflictSpecID = ""
										s.hotkeyConflictAcc = ""
										s.hotkeyConflictOtherID = ""
										s.hotkeyConflictOtherAction = ""
										s.Invalidate()
									})
								})
							}
						})
					}
					if s.PeekMobileLayout() {
						renderControl(true)
						return
					}
					renderControl(false)
				},
			})
		}
		hotkeyGroups = append(hotkeyGroups, settingsGroup{
			ID:      "hotkeys-" + gName,
			Title:   gName,
			Actions: actions,
			Items:   items,
		})
	}
	hotkeysCat := settingsCategory{
		ID:      "hotkeys",
		Title:   "快捷键",
		Section: "交互",
		Icon:    lucide.Keyboard(),
		Groups:  hotkeyGroups,
	}

	aboutAppItems := []settingsItem{
		{
			ID:       "update-status",
			Title:    "当前版本",
			Keywords: []string{"update", "version", "release", "升级", "更新", "版本"},
			Stacked:  true,
			Build: func() {
				curVer := firstNonEmptyStr(s.AppVersion, "0.1.0-dev")
				commitStr := strings.TrimSpace(s.BuildCommit)
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Row().Style(style.Wrap(true), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
						verLabel := "v" + strings.TrimPrefix(curVer, "v")
						if commitStr != "" && commitStr != "dev" {
							verLabel += " (" + commitStr + ")"
						}
						ui.Text(verLabel).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true))
						switch s.UpdateStatus {
						case "checking":
							ui.Text("正在检查更新…").Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted))
						case "up_to_date":
							ui.Text("已是最新版本").Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Success))
						case "available":
							ui.Text("发现新版本 "+s.UpdateLatestVersion).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Medium), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
						case "downloading":
							ui.Text("正在下载更新…").Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Accent))
						case "restarting":
							ui.Text("正在重启…").Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Accent))
						case "error":
							if s.UpdateErr != "" {
								ui.Text(s.UpdateErr).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Danger))
							}
						}
					})
					ui.Row().Style(style.Wrap(true), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
						chkBtn := components.Button("检查更新", components.ButtonSecondary)
						if s.UpdateStatus == "checking" || s.UpdateStatus == "downloading" || s.UpdateStatus == "restarting" {
							chkBtn.Disabled(true)
						}
						chkBtn.OnClick(func() {
							if s.OnCheckUpdate != nil {
								s.OnCheckUpdate()
							}
						})
						if !isMobileOS && s.UpdateStatus == "available" && s.OnInstallUpdate != nil {
							components.Button("立即更新并重启", components.ButtonPrimary).OnClick(func() {
								s.OnInstallUpdate()
							})
						}
						if s.UpdateDownloadURL != "" && s.OnOpenUpdatePage != nil {
							components.Button("发布说明", components.ButtonGhost).OnClick(func() {
								s.OnOpenUpdatePage()
							})
						}
					})
					if strings.TrimSpace(s.UpdateNotes) != "" && s.UpdateStatus == "available" {
						ui.Box().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated)).Children(func() {
							ui.Text(s.UpdateNotes).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						})
					}
				})
			},
		},
	}
	if !isMobileOS {
		aboutAppItems = append(aboutAppItems,
			settingsItem{
				ID:       "update-auto-check",
				Title:    "启动时检查更新",
				Keywords: []string{"auto update", "自动检查"},
				Build: func() {
					settingsSwitch(s.signalPool(), "update-auto-check", &s.UpdateAutoCheck, "自动检查", func() {
						s.notifySettingsChanged()
					})
				},
			},
			settingsItem{
				ID:       "update-prerelease",
				Title:    "接收预发布版本",
				Keywords: []string{"prerelease", "beta", "rc", "预发布"},
				Build: func() {
					settingsSwitch(s.signalPool(), "update-prerelease", &s.UpdateIncludePre, "预发布", func() {
						s.notifySettingsChanged()
					})
				},
			},
		)
	}

	aboutCat := settingsCategory{
		ID:      "about",
		Title:   "关于",
		Section: "系统",
		Icon:    theme.LogoParsedSmall(),
		Groups: []settingsGroup{
			{
				ID:    "app-update",
				Title: "软件版本与更新",
				Items: aboutAppItems,
			},
			{
				ID:    "diag-feedback",
				Title: "诊断与反馈",
				Items: []settingsItem{
					{
						ID:    "feedback-mode",
						Title: "截图批注反馈",
						Description: func() string {
							if isMobile {
								return ""
							}
							return "Ctrl+Shift+D"
						}(),
						Keywords: []string{"feedback", "beta", "反馈模式", "截图标注", "红框"},
						Build: func() {
							settingsSwitch(s.signalPool(), "feedback-mode", &s.FeedbackMode, "反馈模式", func() {
								s.notifySettingsChanged()
								s.Invalidate()
							})
						},
					},
					{
						ID:       "diag-actions",
						Title:    "诊断日志与问题反馈",
						Keywords: []string{"feedback", "bug", "log", "crash", "diagnostic", "反馈", "日志", "诊断"},
						Build: func() {
							ui.Row().Style(style.Wrap(true), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
								components.Button("导出诊断包 (.zip)", components.ButtonSecondary).OnClick(func() {
									if s.OnExportDiagBundle != nil {
										s.OnExportDiagBundle()
									}
								})
								components.Button("反馈问题 / 建议", components.ButtonPrimary).OnClick(func() {
									s.FeedbackOpen = true
									s.Invalidate()
								})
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
							ui.Text(fmt.Sprintf("%d 实验 · %d 模板 · %d 附件", expCnt, tplCnt, assetCnt)).
								Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
						},
					},
				},
			},
		},
	}

	syncCat := s.buildSyncSettingsCategory(tok)

	asternousCat := settingsCategory{
		ID:          "asternous",
		Title:       "AsterNous AI",
		Section:     "AI",
		Description: "科研助手模型与会话设置",
		Icon:        lucide.Sparkles(),
		Groups: []settingsGroup{
			{
				ID:    "asternous-settings",
				Title: "AsterNous",
				Items: []settingsItem{
					{
						ID:          "asternous-panel",
						Title:       "AsterNous AI 助手",
						Description: "模型、凭据与会话轨迹设置",
						Keywords:    []string{"asternous", "ai", "assistant", "model", "模型", "助手"},
						Stacked:     true,
						Content: func() {
							ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
								nousui.RenderSettings(s.ensureNousStore(), isMobile, s.saveNousSettings)
							})
						},
					},
				},
			},
		},
	}

	pluginsCat := s.buildPluginsSettingsCategory(tok)

	cats := []settingsCategory{
		vaultCat,
		syncCat,
		appearanceCat,
		editorCat,
		asternousCat,
		pluginsCat,
	}
	if !isMobile {
		cats = append(cats, hotkeysCat)
	}
	cats = append(cats, aboutCat)
	return cats
}

type lanQRCanvasCache struct {
	key    string
	sizePx int
	canvas *ui.Canvas
}

func qrMatrixCacheKey(matrix [][]bool) string {
	if len(matrix) == 0 {
		return ""
	}
	var b strings.Builder
	b.Grow(len(matrix)*(len(matrix)+1) + 8)
	fmt.Fprintf(&b, "%dx", len(matrix))
	for _, row := range matrix {
		for _, cell := range row {
			if cell {
				b.WriteByte('1')
			} else {
				b.WriteByte('0')
			}
		}
		b.WriteByte('|')
	}
	return b.String()
}

func formatLANPairingCode(code string) string {
	digits := strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(digits) == 6 {
		return digits[:3] + " " + digits[3:]
	}
	if digits == "" {
		return "——— ———"
	}
	return digits
}

func shortLANFingerprint(fp string) string {
	clean := strings.TrimSpace(fp)
	clean = strings.TrimPrefix(clean, "SHA-256:")
	clean = strings.TrimPrefix(clean, "sha256:")
	clean = strings.TrimSpace(clean)
	if clean == "" {
		return ""
	}
	if len(clean) <= 16 {
		return "SHA-256: " + clean
	}
	return "SHA-256: " + clean[:8] + "…" + clean[len(clean)-6:]
}

func (s *Shell) isCloudBetaExpanded() bool {
	if s.cloudBetaUserSet || s.SyncSettings.CloudBetaExpanded {
		return s.SyncSettings.CloudBetaExpanded
	}
	if s.SyncSettings.LANHostRunning || strings.TrimSpace(s.SyncSettings.LANConnectedHost) != "" {
		return false
	}
	if s.SyncSettings.Enabled ||
		strings.TrimSpace(s.SyncSettings.Endpoint) != "" ||
		s.SyncSettings.OAuthAuthorized ||
		s.SyncSettings.OAuthPending ||
		strings.TrimSpace(s.SyncSettings.OAuthClientID) != "" {
		return true
	}
	prov := NormalizeSyncProvider(s.SyncSettings.Provider)
	return prov != SyncProviderLAN
}

func (s *Shell) renderLANPairingQRCode(tok theme.Tokens, matrix [][]bool, sizePx float32) {
	box := ui.Box().Key("sync-lan-qr-box").Style(
		style.Width(sizePx),
		style.Height(sizePx),
		style.NoShrink(true),
		style.Radius(float32(tok.PanelRadius)),
		style.Background(tok.DarkroomText),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
		style.Overflow(style.Clip),
		style.Align(style.Center),
		style.Justify(style.Center),
	)
	if len(matrix) == 0 {
		box.Children(func() {
			ui.Column().Style(style.Align(style.Center), style.Justify(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Icon(lucide.QrCode()).Style(style.Width(float32(tok.IconLg)), style.Height(float32(tok.IconLg)), style.TextColor(tok.DarkroomMuted))
				ui.Text("等待二维码").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.DarkroomMuted))
			})
		})
		return
	}
	rows := len(matrix)
	cols := rows
	for _, row := range matrix {
		if len(row) > cols {
			cols = len(row)
		}
	}
	const quietModules = 3
	totalModules := max(rows, cols) + quietModules*2
	bgColor := tok.DarkroomText
	fgColor := tok.DarkroomCanvas
	key := qrMatrixCacheKey(matrix)

	box.Children(func() {
		qrEl := ui.Box().Key("sync-lan-qr-canvas").Label("局域网配对二维码").Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
		)
		qrEl.Draw(func(p *ui.Painter, r ui.Rect) {
			if r.W <= 0 || r.H <= 0 || totalModules <= quietModules*2 {
				return
			}
			// Render QR modules onto a cached ui.Canvas sized to an exact integer multiple of totalModules
			// so edges remain razor-sharp across standard and HiDPI displays.
			targetDim := max(int(r.W), int(r.H))
			scale := max(1, targetDim/totalModules)
			cvDim := totalModules * scale
			needsDraw := s.lanQRCache == nil || s.lanQRCache.key != key || s.lanQRCache.sizePx != cvDim
			if needsDraw {
				cv := ui.NewCanvas(cvDim, cvDim)
				cv.Draw(p, func(cp *ui.Painter) {
					cp.Fill(ui.Rect{X: 0, Y: 0, W: float32(cvDim), H: float32(cvDim)}, bgColor, 0)
					mod := float32(scale)
					for ry, row := range matrix {
						for rx, dark := range row {
							if !dark {
								continue
							}
							cp.Fill(ui.Rect{
								X: float32(rx+quietModules) * mod,
								Y: float32(ry+quietModules) * mod,
								W: mod,
								H: mod,
							}, fgColor, 0)
						}
					}
				})
				s.lanQRCache = &lanQRCanvasCache{
					key:    key,
					sizePx: cvDim,
					canvas: cv,
				}
			}
			p.ImageRegion(s.lanQRCache.canvas.Bitmap().Pixelated(), ui.Rect{}, r)
		})
	})
}

func (s *Shell) buildLANSyncSettingsGroup(tok theme.Tokens, isMobile bool) settingsGroup {
	c := ui.Current()
	t := peekTheme(c)
	qrSize := t.Space(36)
	btnMinH := float32(0)
	if isMobile {
		qrSize = t.Space(40)
		btnMinH = float32(tok.Spacing48)
	}

	styleTouch := func(el ui.Element) ui.Element {
		if btnMinH > 0 {
			el.Style(style.MinHeight(btnMinH), style.Padding(0, float32(tok.Spacing20)))
		}
		return el
	}

	var items []settingsItem

	if !isMobile || s.SyncSettings.LANHostRunning {
		hostRunningSig := s.signalPool().Bool("sync-lan-host-running", &s.SyncSettings.LANHostRunning)
		items = append(items, settingsItem{
			ID:       "sync-lan-host-toggle",
			Title:    "开启局域网主机（供手机扫码同步）",
			Keywords: []string{"lan", "host", "server", "主机", "局域网", "开启"},
			Build: func() {
				components.Switch(hostRunningSig, "").Label("开启局域网主机（供手机扫码同步）").OnChange(func() {
					next := hostRunningSig.Peek()
					s.SyncSettings.LANHostRunning = next
					if s.OnToggleLANHost != nil {
						s.OnToggleLANHost(next)
					}
					s.Invalidate()
				})
			},
		})
	}

	if s.SyncSettings.LANHostRunning {
		items = append(items, settingsItem{
			ID:       "sync-lan-pairing-panel",
			Keywords: []string{"qr", "code", "pair", "配对码", "二维码", "指纹", "高级连接信息"},
			Stacked:  true,
			Content: func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing12))).Children(func() {
					ui.Row().Key("sync-lan-pairing-row").Style(
						style.Width(style.Fill),
						style.Wrap(true),
						style.Align(style.Center),
						style.Gap(float32(tok.Spacing16)),
					).Children(func() {
						s.renderLANPairingQRCode(tok, s.SyncSettings.LANPairingQRMatrix, qrSize)
						ui.Column().Style(style.Grow(1), style.MinWidth(t.Space(40)), style.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Column().Style(style.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Text("6 位配对码").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								ui.Text(formatLANPairingCode(s.SyncSettings.LANPairingCode)).Key("sync-lan-pairing-code").Style(
									style.FontSize(float32(tok.TextPage)),
									style.FontWeight(style.Bold),
									style.TextColor(tok.Text),
									style.FontFeatures("tnum"),
								)
							})
							ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
								refBtn := components.Button("刷新", components.ButtonOutline).Key("sync-lan-refresh-btn").Label("刷新配对码").OnClick(func() {
									if s.OnRefreshLANPairing != nil {
										s.OnRefreshLANPairing()
									}
									s.Invalidate()
								})
								styleTouch(refBtn)
								if exp := strings.TrimSpace(s.SyncSettings.LANPairingExpiresAt); exp != "" {
									ui.Text("有效期至 "+exp).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
								}
							})
						})
					})

					hasAdv := strings.TrimSpace(s.SyncSettings.LANHostAddr) != "" ||
						len(s.SyncSettings.LANAdapterCandidates) > 1 ||
						shortLANFingerprint(s.SyncSettings.LANTLSFingerprint) != ""
					if hasAdv {
						extra := s.mobileExtra()
						advOpen := extra.lanAdvExpanded
						chev := lucide.ChevronRight()
						if advOpen {
							chev = lucide.ChevronDown()
						}
						ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
						ui.ButtonBase().Key("sync-lan-adv-toggle").Label("高级连接信息").Style(
							style.Width(style.Fill),
							style.MinHeight(float32(tok.Spacing32)),
							style.Radius(float32(tok.ControlRadius)),
							style.Align(style.Center),
							style.Justify(style.Start),
							style.Gap(float32(tok.Spacing4)),
							style.Hover(style.Background(tok.GhostHover)),
						).OnClick(func() {
							extra.lanAdvExpanded = !extra.lanAdvExpanded
							s.Invalidate()
						}).Children(func() {
							ui.Icon(chev).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
							ui.Text("高级连接信息").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted))
						})
						if advOpen {
							ui.Column().Key("sync-lan-adv-panel").Style(
								style.Width(style.Fill),
								style.Padding(float32(tok.Spacing4), 0, 0, float32(tok.Spacing20)),
								style.Gap(float32(tok.Spacing8)),
							).Children(func() {
								if addr := strings.TrimSpace(s.SyncSettings.LANHostAddr); addr != "" {
									ui.Row().Style(style.Align(style.Center), style.Wrap(true), style.Gap(float32(tok.Spacing4))).Children(func() {
										ui.Icon(lucide.Server()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
										ui.Text(addr).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
										copyBtn := components.Button("复制地址", components.ButtonGhost).Key("sync-lan-copy-addr").OnClick(func() {
											c.WriteClipboard(addr)
											s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "已复制主机地址"})
										})
										styleTouch(copyBtn)
									})
								}
								if len(s.SyncSettings.LANAdapterCandidates) > 1 {
									adapterOpts := make([]components.SelectOption[string], 0, len(s.SyncSettings.LANAdapterCandidates))
									curIP := strings.TrimSpace(s.SyncSettings.LANPreferredIP)
									for _, ad := range s.SyncSettings.LANAdapterCandidates {
										lbl := ad.IP
										if strings.TrimSpace(ad.Name) != "" {
											lbl = fmt.Sprintf("%s · %s", ad.Name, ad.IP)
										}
										if ad.Preferred {
											lbl += "（推荐）"
										}
										adapterOpts = append(adapterOpts, components.SelectOption[string]{Value: ad.IP, Label: lbl})
										if curIP == "" && ad.Preferred {
											curIP = ad.IP
										}
									}
									if curIP == "" {
										curIP = adapterOpts[0].Value
									}
									ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.Wrap(true)).Children(func() {
										ui.Text("网卡").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
										settingsSelect(s, "sync-lan-adapter", curIP, adapterOpts, t.Space(56), func(v string) {
											s.SyncSettings.LANPreferredIP = v
											if s.OnSelectLANAdapter != nil {
												s.OnSelectLANAdapter(v)
											}
											s.Invalidate()
										})
									})
								}
								if fp := shortLANFingerprint(s.SyncSettings.LANTLSFingerprint); fp != "" {
									ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
										ui.Icon(lucide.ShieldCheck()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
										ui.Text(fp).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
									})
								}
							})
						}
					}
				})
			},
		})

		if len(s.SyncSettings.LANPairedPeers) > 0 {
			items = append(items, settingsItem{
				ID:       "sync-lan-peers",
				Keywords: []string{"peer", "device", "trusted", "已信任设备", "移除"},
				Stacked:  true,
				Content: func() {
					ui.Column().Key("sync-lan-peers-list").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Text(fmt.Sprintf("已信任设备 · %d 台", len(s.SyncSettings.LANPairedPeers))).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.FontWeight(style.Semibold),
							style.TextColor(tok.TextMuted),
						)
						for idx, peer := range s.SyncSettings.LANPairedPeers {
							peer := peer
							if idx > 0 {
								ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
							}
							name := firstNonEmptyStr(peer.DeviceName, peer.DeviceID)
							var metaParts []string
							if v := formatLocalSettingsTimestamp(peer.PairedAt); v != "" {
								metaParts = append(metaParts, "配对 "+v)
							}
							if v := formatLocalSettingsTimestamp(peer.LastSyncAt); v != "" {
								metaParts = append(metaParts, "同步 "+v)
							}
							ui.Row().Key("sync-lan-peer-"+peer.DeviceID).Style(
								style.Width(style.Fill),
								style.MinHeight(float32(tok.Spacing48)),
								style.Align(style.Center),
								style.Gap(float32(tok.Spacing12)),
							).Children(func() {
								kit.IconBox(tok, lucide.Smartphone(), tok.TextMuted)
								ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
									ui.Text(name).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
									if len(metaParts) > 0 {
										ui.Text(strings.Join(metaParts, " · ")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
									}
								})
								rmBtn := components.Button("移除", components.ButtonGhost).Key("sync-lan-revoke-"+peer.DeviceID).Label("移除 "+name).OnClick(func() {
									if s.OnRevokeLANPeer != nil {
										s.OnRevokeLANPeer(peer.DeviceID)
									}
									s.Invalidate()
								})
								styleTouch(rmBtn)
							})
						}
					})
				},
			})
		}
	}

	connectedHost := strings.TrimSpace(s.SyncSettings.LANConnectedHost)
	showClientSection := isMobile || connectedHost != "" || s.lanConnectOtherExpanded

	if !isMobile && connectedHost == "" {
		items = append(items, settingsItem{
			ID:       "sync-lan-connect-toggle",
			Keywords: []string{"connect", "pair", "client", "连接其他桌面主机", "配对"},
			Stacked:  true,
			Content: func() {
				chev := lucide.ChevronRight()
				if s.lanConnectOtherExpanded {
					chev = lucide.ChevronDown()
				}
				ui.ButtonBase().Key("sync-lan-connect-toggle-btn").Label("连接其他桌面主机").Style(
					style.Width(style.Fill),
					style.MinHeight(float32(tok.RowHeight)),
					style.Radius(float32(tok.ControlRadius)),
					style.Align(style.Center),
					style.Justify(style.SpaceBetween),
					style.Gap(float32(tok.Spacing8)),
					style.Hover(style.Background(tok.GhostHover)),
				).OnClick(func() {
					s.lanConnectOtherExpanded = !s.lanConnectOtherExpanded
					s.Invalidate()
				}).Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.Grow(1), style.MinWidth(0)).Children(func() {
						kit.IconBox(tok, lucide.Link2(), tok.TextMuted)
						ui.Text("连接其他桌面主机").Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Medium), style.TextColor(tok.Text))
					})
					ui.Icon(chev).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
				})
			},
		})
	}

	if showClientSection {
		if connectedHost != "" {
			items = append(items, settingsItem{
				ID:       "sync-lan-connected",
				Keywords: []string{"connected", "lan", "已配对主机", "立即局域网同步", "解除配对"},
				Stacked:  true,
				Content: func() {
					ui.Column().Key("sync-lan-connected-panel").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing12))).Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
							kit.IconBox(tok, lucide.Laptop(), tok.Success)
							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Text("已配对主机 · "+connectedHost).Style(
									style.FontSize(float32(tok.TextBody)),
									style.FontWeight(style.Medium),
									style.TextColor(tok.Text),
									style.SingleLine(true),
									style.Ellipsis("…"),
								)
								if strings.TrimSpace(s.SyncState.LastSyncText) != "" {
									ui.Text("上次同步: "+s.SyncState.LastSyncText).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
								}
							})
							switch s.SyncState.Status {
							case "syncing":
								kit.Badge("同步中…", components.BadgeNeutral)
							case "error":
								kit.Badge("同步未完成", components.BadgeNeutral)
							case "conflict":
								kit.Badge("待处理", components.BadgeNeutral)
							case "synced":
								kit.Badge("已同步", components.BadgeNeutral)
							}
						})
						if strings.TrimSpace(s.SyncState.ErrorText) != "" && NormalizeSyncProvider(s.SyncSettings.Provider) == SyncProviderLAN {
							ui.Row().Key("sync-lan-error-row").Style(
								style.Width(style.Fill),
								style.Align(style.Center),
								style.Justify(style.SpaceBetween),
								style.Gap(float32(tok.Spacing8)),
								style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
								style.Radius(float32(tok.ControlRadius)),
								style.Background(tok.Elevated),
								style.BorderWidth(1),
								style.BorderColor(tok.HairlineDivider),
							).Children(func() {
								ui.Text("同步未完成，本地数据完好无损").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0))
								components.Button("查看详情", components.ButtonGhost).Key("sync-lan-error-detail").OnClick(func() {
									s.OpenSyncAlertModal("同步未完成", "本次局域网同步未能完成，本地数据完好无损。", nil, s.SyncState.ErrorText, "error", false, true)
								})
							})
						}
						ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							syncBtn := components.Button("立即局域网同步", components.ButtonPrimary).Key("sync-lan-sync-now").Label("执行立即局域网同步")
							if s.SyncState.Status == "syncing" {
								syncBtn.Disabled(true)
							}
							syncBtn.OnClick(func() {
								if s.OnSyncLANNow != nil {
									s.OnSyncLANNow()
								}
								s.Invalidate()
							})
							if isMobile {
								syncBtn.Style(style.Grow(1))
							}
							styleTouch(syncBtn)
							unpairBtn := components.Button("解除配对", components.ButtonOutline).Key("sync-lan-disconnect").Label("解除局域网配对").OnClick(func() {
								if s.OnDisconnectLANPeer != nil {
									s.OnDisconnectLANPeer()
								}
								s.Invalidate()
							})
							unpairBtn.Style(style.NoShrink(true))
							styleTouch(unpairBtn)
						})
					})
				},
			})
		} else {
			items = append(items, settingsItem{
				ID:       "sync-lan-pair-form",
				Title:    "配对桌面主机",
				Keywords: []string{"pair", "target", "code", "配对码", "主机地址", "扫码链接"},
				Stacked:  true,
				Build: func() {
					targetSig := s.signalPool().String("sync-lan-peer-target", &s.SyncSettings.LANPeerTarget)
					codeSig := s.signalPool().String("sync-lan-peer-code", &s.SyncSettings.LANPeerCode)
					ui.Column().Key("sync-lan-pair-form").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
						components.TextBox(targetSig, components.TextBoxOptions{
							Label:       "主机地址或扫码链接",
							Placeholder: "asterlab://pair?... 或 192.168.1.10:8443",
						}).Key("sync-lan-peer-target-input").Style(style.Width(style.Fill)).OnChange(func() {
							s.SyncSettings.LANPeerTarget = targetSig.Peek()
						})
						components.TextBox(codeSig, components.TextBoxOptions{
							Label:       "6 位配对码",
							Placeholder: "输入桌面端显示的 6 位配对码",
						}).Key("sync-lan-peer-code-input").Style(style.Width(style.Fill)).OnChange(func() {
							s.SyncSettings.LANPeerCode = codeSig.Peek()
						})
						if strings.TrimSpace(s.SyncState.ErrorText) != "" && NormalizeSyncProvider(s.SyncSettings.Provider) == SyncProviderLAN {
							ui.Text(s.SyncState.ErrorText).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						}
						ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							pairBtn := components.Button("配对并连接", components.ButtonPrimary).Key("sync-lan-pair-submit").Label("提交配对并连接").OnClick(func() {
								s.SyncSettings.LANPeerTarget = targetSig.Peek()
								s.SyncSettings.LANPeerCode = codeSig.Peek()
								if s.OnPairLANHost != nil {
									s.OnPairLANHost(strings.TrimSpace(s.SyncSettings.LANPeerTarget), strings.TrimSpace(s.SyncSettings.LANPeerCode))
								}
								s.Invalidate()
							})
							if isMobile {
								pairBtn.Style(style.Width(style.Fill))
							}
							styleTouch(pairBtn)
						})
					})
				},
			})
		}
	}

	return settingsGroup{
		ID:    "sync-lan",
		Title: "局域网直连同步",
		Actions: func() {
			kit.Badge("推荐", components.BadgeSuccess)
		},
		Items: items,
	}
}

func (s *Shell) buildSyncSettingsCategory(tok theme.Tokens) settingsCategory {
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
	isMobile := s.PeekMobileLayout()
	provider := NormalizeSyncProvider(s.SyncSettings.Provider)
	cloudProvider := provider
	if cloudProvider == SyncProviderLAN {
		cloudProvider = SyncProviderWebDAV
	}
	provSig := s.strChoiceSignal("sync-provider-pill", cloudProvider, nil)
	polSig := s.strChoiceSignal("sync-policy-pill", policyMode, nil)
	threshSig := s.intSignal("sync-thresh-pill", s.SyncSettings.ImageThresholdMB, nil)

	groupTitle := "WebDAV 多端同步"
	if cloudProvider == SyncProviderOneDrive {
		groupTitle = "OneDrive 云端同步"
	} else if cloudProvider == SyncProviderGDrive {
		groupTitle = "Google Drive 云端同步"
	}

	hasStatusDetail := strings.TrimSpace(s.SyncState.LastSyncText) != "" || s.SyncState.PendingCount > 0 || strings.TrimSpace(s.SyncState.ErrorText) != ""

	syncBackendItems := []settingsItem{
		{
			ID:       "sync-provider",
			Title:    "同步后端",
			Keywords: []string{"provider", "webdav", "onedrive", "google drive", "后端", "云盘", "网盘"},
			Stacked:  true,
			Build: func() {
				shellSharedPill(tok, provSig, []craft.SharedPillOption[string]{
					{Value: SyncProviderWebDAV, Label: "WebDAV"},
					{Value: SyncProviderOneDrive, Label: "OneDrive"},
					{Value: SyncProviderGDrive, Label: "Google Drive"},
				}, craft.SharedPillOptions{
					MatchKey:  "sync-provider-pill",
					FillWidth: isMobile,
					Label:     "同步后端",
				}, func(v string) {
					if v != s.SyncSettings.Provider {
						s.SyncSettings.Provider = v
						s.SyncSettings.OAuthPending = false
						s.SyncSettings.OAuthUserCode = ""
						s.cloudBetaUserSet = true
						s.SyncSettings.CloudBetaExpanded = true
						s.saveSyncSettings()
						s.Invalidate()
					}
				})
			},
		},
		{
			ID:       "sync-enabled",
			Title:    "启用多端同步",
			Keywords: []string{"sync", "webdav", "同步", "启用", "多端"},
			Build: func() {
				settingsSwitch(s.signalPool(), "sync-enabled", &s.SyncSettings.Enabled, "启用多端同步", func() {
					s.saveSyncSettings()
					s.Invalidate()
				})
			},
		},
		{
			ID:       "sync-status-summary",
			Title:    "同步状态",
			Keywords: []string{"sync", "status", "状态", "同步", "待同步"},
			Stacked:  hasStatusDetail,
			Build: func() {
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
				if !hasStatusDetail {
					kit.Badge(badgeText, tone)
					return
				}
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						kit.Badge(badgeText, tone)
						if strings.TrimSpace(s.SyncState.LastSyncText) != "" {
							ui.Text("上次同步: "+s.SyncState.LastSyncText).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
						}
						if s.SyncState.PendingCount > 0 {
							kit.Badge(fmt.Sprintf("待同步 %d 项", s.SyncState.PendingCount), components.BadgeWarning)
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

	if cloudProvider == SyncProviderWebDAV {
		syncBackendItems = append(syncBackendItems,
			settingsItem{
				ID:       "sync-endpoint",
				Title:    "服务器地址 (WebDAV)",
				Keywords: []string{"webdav", "url", "endpoint", "nutstore", "坚果云", "群晖", "nextcloud"},
				Stacked:     true,
				Build: func() {
					epSig := s.signalPool().String("sync-endpoint", &s.SyncSettings.Endpoint)
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Box().Key("sync-endpoint-box").Style(style.Width(style.Fill)).Children(func() {
							components.TextBox(epSig, components.TextBoxOptions{
								Label:       "WebDAV 服务器地址",
								Placeholder: "https://dav.jianguoyun.com/dav/",
							}).Style(style.Width(style.Fill)).OnChange(func() {
								s.SyncSettings.Endpoint = epSig.Peek()
								s.saveSyncSettings()
							})
						})
						if s.SyncSettings.IsNutstore() {
							ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Icon(lucide.ShieldCheck()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.Accent), style.NoShrink(true))
								kit.Badge("坚果云自动限流保护 · 单线程并发", components.BadgeAccent)
							})
						}
					})
				},
			},
			settingsItem{
				ID:       "sync-username",
				Title:    "用户名",
				Keywords: []string{"username", "account", "账号", "用户名"},
				Stacked:  true,
				Build: func() {
					userSig := s.signalPool().String("sync-username", &s.SyncSettings.Username)
					ui.Box().Key("sync-username-box").Style(style.Width(style.Fill)).Children(func() {
						components.TextBox(userSig, components.TextBoxOptions{
							Label:       "WebDAV 用户名",
							Placeholder: "账号邮箱或用户名",
						}).Style(style.Width(style.Fill)).OnChange(func() {
							s.SyncSettings.Username = userSig.Peek()
							s.saveSyncSettings()
						})
					})
				},
			},
			settingsItem{
				ID:       "sync-password",
				Title:    "应用密码",
				Keywords: []string{"password", "secret", "token", "密码", "应用密码"},
				Stacked:  true,
				Build: func() {
					pwSig := s.signalPool().String("sync-password", &s.SyncSettings.Password)
					eyeIcon := lucide.Eye()
					eyeLabel := "显示密码"
					if s.syncPasswordVisible {
						eyeIcon = lucide.EyeOff()
						eyeLabel = "隐藏密码"
					}
					ui.Box().Key("sync-password-box").Style(style.Width(style.Fill)).Children(func() {
						components.TextBox(pwSig, components.TextBoxOptions{
							Label:       "WebDAV 应用密码",
							Placeholder: "输入 WebDAV 专用应用密码",
							Password:    !s.syncPasswordVisible,
						}).Style(
							style.Width(style.Fill),
							style.Padding(float32(tok.Spacing4), float32(tok.Spacing32)+float32(tok.Spacing8), float32(tok.Spacing4), float32(tok.Spacing12)),
						).OnChange(func() {
							s.SyncSettings.Password = pwSig.Peek()
							s.saveSyncSettings()
						})
						ui.Row().Style(
							style.Position(style.Absolute),
							style.Top(0),
							style.Bottom(0),
							style.Right(float32(tok.Spacing4)),
							style.Align(style.Center),
							style.Justify(style.Center),
						).Children(func() {
							components.IconButton(eyeIcon, eyeLabel, components.ButtonGhost).Key("sync-password-eye").OnClick(func() {
								s.syncPasswordVisible = !s.syncPasswordVisible
								s.Invalidate()
							})
						})
					})
				},
			},
		)
	} else {
		cloudLabel := "OneDrive"
		clientIDPlaceholder := "可选：填写自建 Azure 应用 Client ID"
		if cloudProvider == SyncProviderGDrive {
			cloudLabel = "Google Drive"
			clientIDPlaceholder = "可选：填写自建 Google OAuth Desktop Client ID"
		}
		hasClientID := strings.TrimSpace(s.SyncSettings.OAuthClientID) != ""
		syncBackendItems = append(syncBackendItems,
			settingsItem{
				ID:       "sync-oauth-auth",
				Title:    cloudLabel + " 账号授权",
				Keywords: []string{"auth", "login", "onedrive", "google drive", "oauth", "登录", "授权"},
				Stacked:  true,
				Build: func() {
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							if s.SyncSettings.OAuthAuthorized {
								lbl := "已授权 " + cloudLabel
								if strings.TrimSpace(s.SyncSettings.OAuthAccountHint) != "" {
									lbl += " · " + s.SyncSettings.OAuthAccountHint
								}
								ui.Icon(lucide.ShieldCheck()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.Success), style.NoShrink(true))
								kit.Badge(lbl, components.BadgeSuccess)
							} else if s.SyncSettings.OAuthPending {
								kit.Badge("等待浏览器授权确认…", components.BadgeAccent)
							} else if hasClientID {
								kit.Badge("应用凭据已配置 · 可开始授权", components.BadgeNeutral)
							} else {
								kit.Badge("待配置", components.BadgeNeutral)
							}
						})
						if !hasClientID && !s.SyncSettings.OAuthAuthorized {
							kit.InlineBanner(
								tok,
								lucide.Info(),
								kit.BannerInfo,
								"当前版本暂未内置此云盘授权，建议改用 WebDAV，或在下方填写自定义 Client ID。",
								"改用 WebDAV",
								func() {
									s.SyncSettings.Provider = SyncProviderWebDAV
									s.saveSyncSettings()
									s.Invalidate()
								},
							)
						}
						if s.SyncSettings.OAuthPending && strings.TrimSpace(s.SyncSettings.OAuthUserCode) != "" {
							msg := fmt.Sprintf("请在浏览器打开 %s 并输入授权码：%s",
								firstNonEmptyStr(s.SyncSettings.OAuthVerifyURL, "验证页面"), s.SyncSettings.OAuthUserCode)
							kit.InlineBanner(tok, lucide.KeyRound(), kit.BannerInfo, msg, "", nil)
						}
						ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							if !s.SyncSettings.OAuthAuthorized {
								authBtn := components.Button("开始授权登录", components.ButtonPrimary)
								if s.SyncSettings.OAuthPending || !hasClientID {
									authBtn.Disabled(true)
								}
								authBtn.OnClick(func() {
									s.saveSyncSettings()
									if s.OnStartCloudOAuth != nil {
										s.OnStartCloudOAuth(cloudProvider)
									}
									s.Invalidate()
								})
							} else {
								components.Button("重新授权", components.ButtonOutline).OnClick(func() {
									s.saveSyncSettings()
									if s.OnStartCloudOAuth != nil {
										s.OnStartCloudOAuth(cloudProvider)
									}
									s.Invalidate()
								})
								components.Button("断开连接", components.ButtonGhost).OnClick(func() {
									if s.OnDisconnectCloudOAuth != nil {
										s.OnDisconnectCloudOAuth(cloudProvider)
									}
									s.Invalidate()
								})
							}
						})
					})
				},
			},
			settingsItem{
				ID:          "sync-oauth-client-id",
				Title:       "自定义 " + cloudLabel + " Client ID（高级）",
				Description: "仅访问应用独立目录，授权凭据保存在本机钥匙串",
				Keywords:    []string{"oauth", "client", "onedrive", "google drive", "授权"},
				Stacked:     true,
				Build: func() {
					cidSig := s.signalPool().String("sync-oauth-cid", &s.SyncSettings.OAuthClientID)
					ui.Box().Key("sync-oauth-cid-box").Style(style.Width(style.Fill)).Children(func() {
						components.TextBox(cidSig, components.TextBoxOptions{
							Label:       cloudLabel + " Client ID",
							Placeholder: clientIDPlaceholder,
						}).Style(style.Width(style.Fill)).OnChange(func() {
							s.SyncSettings.OAuthClientID = cidSig.Peek()
							s.saveSyncSettings()
						})
					})
				},
			},
		)
	}

	syncBackendItems = append(syncBackendItems,
		settingsItem{
			ID:       "sync-remote-path",
			Title:    "远端目录路径",
			Keywords: []string{"remote", "path", "目录", "远端"},
			Stacked:  true,
			Build: func() {
				rpSig := s.signalPool().String("sync-remote-path", &s.SyncSettings.RemotePath)
				ui.Box().Key("sync-remote-path-box").Style(style.Width(style.Fill)).Children(func() {
					components.TextBox(rpSig, components.TextBoxOptions{
						Label:       "远端同步目录",
						Placeholder: "/AsterLab",
					}).Style(style.Width(style.Fill)).OnChange(func() {
						s.SyncSettings.RemotePath = rpSig.Peek()
						s.saveSyncSettings()
					})
				})
			},
		},
		settingsItem{
			ID:       "sync-interval",
			Title:    "自动同步间隔",
			Keywords: []string{"interval", "auto", "同步间隔", "频率"},
			Build: func() {
				opts := []components.SelectOption[int]{
					{Value: 0, Label: intervalLabels[0]},
					{Value: 1, Label: intervalLabels[1]},
					{Value: 5, Label: intervalLabels[5]},
					{Value: 15, Label: intervalLabels[15]},
					{Value: 30, Label: intervalLabels[30]},
				}
				settingsSelect(s, "sync-interval", s.SyncSettings.AutoIntervalMin, opts, peekTheme(c).Space(32), func(v int) {
					s.SyncSettings.AutoIntervalMin = v
					s.saveSyncSettings()
					s.Invalidate()
				})
			},
		},
		settingsItem{
			ID:       "sync-actions",
			Title:    "连接测试与手动同步",
			Keywords: []string{"test", "sync", "测试连接", "立即同步"},
			Stacked:  true,
			Build: func() {
				ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					components.Button("测试连接", components.ButtonOutline).OnClick(func() {
						s.saveSyncSettings()
						if s.OnTestSyncConnection != nil {
							s.OnTestSyncConnection()
						}
					})
					syncNowBtn := components.Button("立即同步", components.ButtonPrimary)
					if s.SyncState.Status == "syncing" {
						syncNowBtn.Disabled(true)
					}
					syncNowBtn.OnClick(func() {
						s.saveSyncSettings()
						if s.OnTriggerSyncNow != nil {
							s.OnTriggerSyncNow()
						}
					})
				})
			},
		},
	)

	cloudExpanded := s.isCloudBetaExpanded()
	searchingSync := strings.TrimSpace(s.SettingsView.Query) != ""

	var groups []settingsGroup
	if s.SyncSettings.TamperAlertCount > 0 {
		msg := strings.TrimSpace(s.SyncSettings.TamperAlertSummary)
		if msg == "" {
			msg = fmt.Sprintf("已拦截 %d 项异常写入，本地数据完好无损", s.SyncSettings.TamperAlertCount)
		}
		groups = append(groups, settingsGroup{
			ID: "sync-tamper-alert",
			Items: []settingsItem{
				{
					ID:       "sync-tamper-banner",
					Keywords: []string{"tamper", "alert", "integrity", "audit", "完整性", "篡改", "告警"},
					Stacked:  true,
					Content: func() {
						ui.Row().Key("sync-tamper-alert-row").Style(
							style.Width(style.Fill),
							style.Align(style.Center),
							style.Gap(float32(tok.Spacing12)),
						).Children(func() {
							kit.IconBox(tok, lucide.ShieldAlert(), tok.TextMuted)
							ui.Text(msg).Style(
								style.FontSize(float32(tok.TextData)),
								style.TextColor(tok.Text),
								style.Grow(1),
								style.MinWidth(0),
							)
							components.Button("查看详情", components.ButtonSecondary).Key("sync-tamper-detail-btn").OnClick(func() {
								s.OpenSyncAlertModal("同步安全拦截", msg, nil, s.SyncAlertDetail, "tamper", false, false)
							})
						})
					},
				},
			},
		})
	}

	groups = append(groups, s.buildLANSyncSettingsGroup(tok, isMobile))

	groups = append(groups, settingsGroup{
		ID: "sync-cloud-beta",
		Items: []settingsItem{
			{
				ID:       "sync-cloud-beta-toggle",
				Keywords: []string{"cloud", "beta", "webdav", "onedrive", "google drive", "云同步"},
				Stacked:  true,
				Content: func() {
					chev := lucide.ChevronRight()
					if cloudExpanded {
						chev = lucide.ChevronDown()
					}
					rowBtn := ui.ButtonBase().Key("sync-cloud-beta-header").Label("云同步").Style(
						style.Width(style.Fill),
						style.MinHeight(float32(tok.Spacing48)),
						style.Radius(float32(tok.ControlRadius)),
						style.Align(style.Center),
						style.Justify(style.SpaceBetween),
						style.Gap(float32(tok.Spacing12)),
						style.Hover(style.Background(tok.GhostHover)),
					).OnClick(func() {
						s.cloudBetaUserSet = true
						s.SyncSettings.CloudBetaExpanded = !cloudExpanded
						s.Invalidate()
					})
					rowBtn.Children(func() {
						ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing12)), style.Grow(1), style.MinWidth(0)).Children(func() {
							kit.IconBox(tok, lucide.Cloud(), tok.TextMuted)
							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.Wrap(true)).Children(func() {
									ui.Text("云同步").Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
									kit.Badge("Beta", components.BadgeNeutral)
								})
								ui.Text("WebDAV / OneDrive / Google Drive").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
							})
						})
						ui.Icon(chev).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
					})
				},
			},
		},
	})

	if cloudExpanded || searchingSync {
		groups = append(groups, settingsGroup{
			ID:    "sync-webdav",
			Title: groupTitle,
			Items: syncBackendItems,
		})
	}

	groups = append(groups, settingsGroup{
		ID:    "sync-image-policy",
		Title: "科学图像双轨同步策略",
		Items: []settingsItem{
				{
					ID:       "sync-image-policy-mode",
					Title:    "手机端图像拉取策略",
					Keywords: []string{"preview_only", "threshold", "always_original", "仅同步预览图", "阈值内拉原图", "按大小拉取原图", "始终拉原图"},
					Stacked:     true,
					Build: func() {
						ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
							shellSharedPill(tok, polSig, []craft.SharedPillOption[string]{
								{Value: SyncImagePolicyPreviewOnly, Label: "仅同步预览图"},
								{Value: SyncImagePolicyThreshold, Label: "按大小拉取原图"},
								{Value: SyncImagePolicyAlwaysOriginal, Label: "始终拉原图"},
							}, craft.SharedPillOptions{
								MatchKey:  "sync-policy-pill",
								FillWidth: isMobile,
								Compact:   true,
								Label:     "手机端图像拉取策略",
							}, func(v string) {
								if v != NormalizeImagePolicy(s.SyncSettings.ImagePolicy) {
									s.SyncSettings.ImagePolicy = v
									s.saveSyncSettings()
									s.Invalidate()
								}
							})
							if policyMode == SyncImagePolicyThreshold {
								ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
									ui.Text("自动拉取原图阈值").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
									shellSharedPill(tok, threshSig, []craft.SharedPillOption[int]{
										{Value: 1, Label: "1 MB"},
										{Value: 2, Label: "2 MB"},
										{Value: 5, Label: "5 MB"},
										{Value: 10, Label: "10 MB"},
									}, craft.SharedPillOptions{
										MatchKey:  "sync-thresh-pill",
										FillWidth: isMobile,
										Compact:   true,
										Label:     "自动拉取原图阈值",
									}, func(v int) {
										if v != s.SyncSettings.ImageThresholdMB {
											s.SyncSettings.ImageThresholdMB = v
											s.saveSyncSettings()
											s.Invalidate()
										}
									})
								})
							}
						})
					},
				},
				{
					ID:       "sync-wifi-only-originals",
					Title:    "仅 Wi-Fi 自动拉原图",
					Keywords: []string{"wifi", "cellular", "流量", "原图"},
					Build: func() {
						settingsSwitch(s.signalPool(), "sync-wifi-only", &s.SyncSettings.WiFiOnlyOriginals, "切换仅 Wi-Fi 自动拉原图", func() {
							s.saveSyncSettings()
						})
					},
				},
				{
					ID:       "sync-originals-cache",
					Title:    "本地原图缓存空间",
					Keywords: []string{"cache", "clear", "释放", "缓存", "原图"},
					Stacked:  true,
					Build: func() {
						label := fmt.Sprintf("本地原图缓存 %.1f MB · 一键释放", s.SyncState.LocalOriginalsCacheMB)
						btn := components.Button(label, components.ButtonSecondary).Key("sync-clear-originals-cache").Label("一键释放本地原图缓存").OnClick(func() {
							if s.OnClearOriginalsCache != nil {
								s.OnClearOriginalsCache()
							}
						})
						if isMobile {
							btn.Style(style.MinHeight(float32(tok.Spacing48)), style.Width(style.Fill))
						}
					},
				},
			},
		})

	extLookupVal := "manual"
	if s.ExternalLookupOffline {
		extLookupVal = "offline"
	}
	extLookupSig := s.strChoiceSignal("ext-lookup-mode-pill", extLookupVal, nil)
	groups = append(groups, settingsGroup{
		ID:    "privacy-network",
		Title: "隐私与网络",
		Items: []settingsItem{
			{
				ID:          "external-reagent-lookup",
				Title:       "外部试剂档案查询",
				Description: "仅在手动点击或按 Enter 确认后联网查询公开试剂档案",
				Keywords:    []string{"external", "reagent", "lookup", "offline", "privacy", "network", "外部", "试剂", "档案", "查询", "离线", "隐私", "网络", "外联"},
				Stacked:     true,
				Build: func() {
					shellSharedPill(tok, extLookupSig, []craft.SharedPillOption[string]{
						{Value: "manual", Label: "手动确认（推荐）"},
						{Value: "offline", Label: "离线模式（禁止外联）"},
					}, craft.SharedPillOptions{
						MatchKey:  "ext-lookup-mode-pill",
						FillWidth: isMobile,
						Compact:   true,
						Label:     "外部试剂档案查询",
					}, func(v string) {
						offline := v == "offline"
						if offline != s.ExternalLookupOffline {
							s.ExternalLookupOffline = offline
							if offline {
								s.resetExternalLookupState()
							}
							if s.OnExternalLookupModeChanged != nil {
								s.OnExternalLookupModeChanged(offline)
							}
							s.notifySettingsChanged()
							s.Invalidate()
						}
					})
				},
			},
		},
	})

	if len(s.SyncConflicts) > 0 {
		groups = append(groups, settingsGroup{
			ID: "sync-conflicts",
			Items: []settingsItem{
				{
					ID:       "sync-conflict-summary-row",
					Keywords: []string{"conflict", "冲突", "待处理"},
					Stacked:  true,
					Content: func() {
						ui.Row().Key("sync-conflicts-row").Style(
							style.Width(style.Fill),
							style.Align(style.Center),
							style.Gap(float32(tok.Spacing12)),
						).Children(func() {
							kit.IconBox(tok, lucide.GitCompareArrows(), tok.TextMuted)
							ui.Text(fmt.Sprintf("%d 份文档冲突待处理", len(s.SyncConflicts))).Style(
								style.FontSize(float32(tok.TextData)),
								style.TextColor(tok.Text),
								style.Grow(1),
								style.MinWidth(0),
								style.FontFeatures("tnum"),
							)
							components.Button("处理冲突", components.ButtonSecondary).Key("sync-conflicts-open-modal").OnClick(func() {
								s.OpenSyncConflictModal(0)
							})
						})
					},
				},
			},
		})
	}

	return settingsCategory{
		ID:      "sync",
		Title:   "多端同步",
		Section: "工作区",
		Icon:    lucide.CloudSync(),
		Groups:  groups,
	}
}

func formatLocalSettingsTimestamp(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if ts, err := time.Parse(layout, trimmed); err == nil {
			return ts.Local().Format("2006-01-02 15:04")
		}
	}
	return trimmed
}

