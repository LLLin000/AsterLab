package shell

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LLLin000/AsterLab/pluginsdk"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/craft"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
)

// RightTabPlugin is the right-drawer tab index reserved for enabled
// pluginsdk.SidebarProvider panels (selected by Shell.ActiveRightPluginID).
const RightTabPlugin = 5

type paletteTabSpec struct {
	key string
	lbl string
}

// SetPluginRegistry binds AsterLab's AsterPlugin v1 Registry to the Shell and
// wires reactive updates so enabling/disabling plugins immediately refreshes
// the right rail, Settings -> 插件, and Ctrl+O / Ctrl+P palettes.
func (s *Shell) SetPluginRegistry(reg *pluginsdk.Registry) {
	if s == nil {
		return
	}
	if s.pluginUnsub != nil {
		s.pluginUnsub()
		s.pluginUnsub = nil
	}
	s.PluginRegistry = reg
	revSig := s.ensurePluginRevSig()
	if reg != nil {
		revSig.Set(reg.Revision())
		s.pluginUnsub = reg.OnChange(func() {
			s.syncPluginRegistryChange()
		})
	} else {
		revSig.Set(0)
	}
	s.DataRevision++
	s.Invalidate()
}

func (s *Shell) ensurePluginRevSig() *ui.Signal[uint64] {
	if s.pluginRevSig == nil {
		var cur uint64
		if s.PluginRegistry != nil {
			cur = s.PluginRegistry.Revision()
		}
		s.pluginRevSig = ui.NewSignal(cur)
	}
	return s.pluginRevSig
}

func (s *Shell) syncPluginRegistryChange() {
	if s == nil {
		return
	}
	apply := func() {
		var rev uint64
		if s.PluginRegistry != nil {
			rev = s.PluginRegistry.Revision()
		}
		s.ensurePluginRevSig().Set(rev)
		s.DataRevision++
		// If the active right-drawer plugin was just disabled, cleanly close or fall back.
		if s.RightTab == RightTabPlugin {
			if _, ok := s.activePluginSidebar(); !ok {
				s.RightTab = 0
				s.RightOpen = false
				s.ActiveRightPluginID = ""
			}
		}
		// If Ctrl+O is currently sitting on a disabled plugin's tab, fall back to All.
		if s.PaletteOpen && !s.isPaletteSwitcherMode(s.PaletteMode) && !isPaletteCommandMode(s.PaletteMode) {
			s.PaletteMode = ""
			s.signalPool().String("palette-mode", &s.PaletteMode).Set("")
		}
		s.Invalidate()
	}
	s.postNousUI(apply)
}

// EnsureNousModelSettingsLoaded ensures lightweight AsterNous settings and
// saved API keys are hydrated outside a render pass without starting the full
// LiveController runtime.
func (s *Shell) EnsureNousModelSettingsLoaded() {
	if s == nil {
		return
	}
	if s.ActiveNousStore() != nil {
		return
	}
	if kit.SafeCurrentContext() != nil {
		return
	}
	st := s.ensureNousStoreRef()
	hydrateNousSecrets(st)
}

// ResolveModelRole resolves a named AI model role (e.g. "ocr", "translate", "fast")
// against AsterNous's configured model registry and credentials using pure Peek reads.
func (s *Shell) ResolveModelRole(role string) string {
	if s == nil {
		return ""
	}
	st := s.ActiveNousStore()
	if st == nil {
		if kit.SafeCurrentContext() != nil {
			return ""
		}
		st = s.ensureNousStoreRef()
		hydrateNousSecrets(st)
	}
	if st == nil {
		return ""
	}
	return st.ResolveModelRole(role)
}

// TranslateViaModelRole performs a lightweight academic translation using
// AsterNous's configured translate/fast model. Safe to call from background goroutines.
func (s *Shell) TranslateViaModelRole(ctx context.Context, text string) (string, error) {
	if s == nil {
		return "", fmt.Errorf("未配置翻译模型")
	}
	st := s.ActiveNousStore()
	if st == nil {
		st = s.ensureNousStoreRef()
		hydrateNousSecrets(st)
	}
	if st == nil {
		return "", fmt.Errorf("未配置翻译模型")
	}
	return st.TranslateText(ctx, text)
}

// OpenSettingsCategory opens AsterLab's Settings dialog directly on catID
// (e.g. "plugins", "asternous", "vault", "appearance").
func (s *Shell) OpenSettingsCategory(catID string) {
	if s == nil {
		return
	}
	cat := strings.TrimSpace(catID)
	if cat == "plugins" {
		s.EnsureNousModelSettingsLoaded()
	}
	if cat != "" {
		s.SettingsView.Category = cat
		s.SettingsView.Query = ""
		s.signalPool().String("settings-category", &s.SettingsView.Category).Set(cat)
		s.signalPool().String("settings-query", &s.SettingsView.Query).Set("")
	}
	s.VaultSettingsOpen = true
	s.signalPool().Bool("vault-settings-open", &s.VaultSettingsOpen).Set(true)
	if s.PeekMobileLayout() {
		extra := s.mobileExtra()
		extra.mobileSettingsLastOpen = true
		extra.mobileSettingsDetail = cat != ""
	}
	s.Invalidate()
}

// OpenPluginSidebar opens AsterLab's right drawer directly on pluginID's sidebar
// panel if pluginID is currently registered and enabled as a SidebarProvider.
func (s *Shell) OpenPluginSidebar(pluginID string) error {
	if s == nil || s.PluginRegistry == nil {
		return pluginsdk.ErrPluginNotFound
	}
	target := strings.TrimSpace(pluginID)
	enabled := s.PluginRegistry.EnabledSidebarProviders()
	for _, ent := range enabled {
		if ent.ID == target {
			s.ActiveRightPluginID = ent.ID
			s.RightTab = RightTabPlugin
			s.RightOpen = true
			if s.PeekMobileLayout() {
				s.MobileDrawer = "outline"
			} else {
				s.autoCollapseOppositeForNarrowDesktop(true)
			}
			s.Invalidate()
			return nil
		}
	}
	return pluginsdk.ErrPluginDisabled
}

// OpenPaletteWith opens AsterLab's Ctrl+O Quick Switcher or Ctrl+P Command Palette
// pre-selected on mode (e.g. "", "files", "pantry", "vivarium", "papers", "commands")
// and pre-filled with query.
func (s *Shell) OpenPaletteWith(mode, query string) {
	if s == nil {
		return
	}
	m := strings.TrimSpace(mode)
	if m != "" && !s.isPaletteSwitcherMode(m) && !isPaletteCommandMode(m) {
		m = ""
	}
	s.GlobalSearchOpen = false
	s.signalPool().Bool("global-search-open", &s.GlobalSearchOpen).Set(false)
	s.PaletteMode = m
	s.PaletteQuery = query
	s.PaletteCursor = 0
	s.signalPool().String("palette-mode", &s.PaletteMode).Set(m)
	s.signalPool().String("palette-query", &s.PaletteQuery).Set(query)
	s.resetExternalLookupState()
	s.PaletteOpen = true
	s.signalPool().Bool("palette-open", &s.PaletteOpen).Set(true)
	if kit.SafeCurrentContext() != nil {
		components.SyncTooltipSuppression(s.hasTooltipBlockingOverlay())
	}
	if s.PeekMobileLayout() {
		s.Invalidate()
	}
}

// ClosePalette closes the Ctrl+O Quick Switcher / Ctrl+P Command Palette cleanly.
func (s *Shell) ClosePalette() {
	if s == nil {
		return
	}
	s.closePalette()
}

func (s *Shell) activePluginSidebar() (pluginsdk.SidebarProviderEntry, bool) {
	if s == nil || s.PluginRegistry == nil {
		return pluginsdk.SidebarProviderEntry{}, false
	}
	enabled := s.PluginRegistry.EnabledSidebarProviders()
	if len(enabled) == 0 {
		return pluginsdk.SidebarProviderEntry{}, false
	}
	for _, ent := range enabled {
		if ent.ID == s.ActiveRightPluginID {
			return ent, true
		}
	}
	return enabled[0], true
}

func (s *Shell) currentPluginThemeInfo(tok theme.Tokens) pluginsdk.ThemeInfo {
	return pluginsdk.ThemeInfo{
		Dark:   tok.Dark,
		Preset: s.ThemePreset,
	}
}

func (s *Shell) renderPluginSidebarBody(tok theme.Tokens) {
	ent, ok := s.activePluginSidebar()
	if !ok {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Grow(1),
			style.Padding(float32(tok.Spacing16)),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Text("插件当前未启用").Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted))
			components.Button("打开插件设置", components.ButtonOutline).OnClick(func() {
				s.OpenSettingsCategory("plugins")
			})
		})
		return
	}
	s.ActiveRightPluginID = ent.ID
	rctx := pluginsdk.RenderContext{
		Theme:     s.currentPluginThemeInfo(tok),
		IsMobile:  s.PeekMobileLayout(),
		PaneWidth: 360,
	}
	ui.Column().Key("rd-body-plugin-"+ent.ID).Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
		style.Overflow(style.Clip),
		theme.LiquidDrawerTransition(),
	).Children(func() {
		if err := s.PluginRegistry.SafeRenderSidebar(ent.ID, rctx); err != nil {
			s.renderPluginErrorCard(tok, ent.Manifest.Name, err)
		}
	})
}

func (s *Shell) renderPluginErrorCard(tok theme.Tokens, pluginName string, err error) {
	ui.Column().Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.Padding(float32(tok.Spacing16)),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		craft.IconBox(tok.Tokens, lucide.Puzzle(), tok.TextMuted)
		ui.Text(pluginName+" 视图渲染异常").Style(
			style.FontSize(float32(tok.TextBody)),
			style.FontWeight(style.Semibold),
			style.TextColor(tok.Text),
		)
		ui.Text("已自动隔离故障，不影响主工作区："+err.Error()).Style(
			style.FontSize(float32(tok.TextMeta)),
			style.TextColor(tok.TextMuted),
			style.Wrap(true),
		)
	})
}

func (s *Shell) buildPluginsSettingsCategory(tok theme.Tokens) settingsCategory {
	keywords := []string{"plugin", "extension", "marketplace", "插件", "扩展", "协议", "paperforge", "文献", "zotero", "pdf", "ocr"}
	if s.PluginRegistry != nil {
		for _, p := range s.PluginRegistry.Plugins() {
			m := p.Manifest()
			keywords = append(keywords, m.ID, m.Name, string(m.Category))
			if m.Contributions.Settings != nil {
				keywords = append(keywords, m.Contributions.Settings.Keywords...)
			}
		}
	}
	return settingsCategory{
		ID:          "plugins",
		Title:       "插件",
		Section:     "扩展",
		Description: "管理原生扩展与外部协议插件（AsterPlugin v1）",
		Icon:        lucide.Puzzle(),
		Groups: []settingsGroup{
			{
				ID:    "plugins-host",
				Title: "插件管理",
				Items: []settingsItem{
					{
						ID:          "plugins-panel",
						Title:       "已安装插件",
						Description: "按需启用，默认休眠零后台进程",
						Keywords:    keywords,
						Stacked:     true,
						Content: func() {
							s.renderPluginsSettingsBody(tok, s.PeekMobileLayout())
						},
					},
				},
			},
		},
	}
}

func (s *Shell) renderPluginsSettingsBody(tok theme.Tokens, isMobile bool) {
	revSig := s.ensurePluginRevSig()
	ui.Column().Key("settings-plugins-root").Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.MinHeight(0),
		style.Overflow(style.Clip),
	).Children(func() {
		ui.Dynamic(func() {
			_ = revSig.Get()
			if s.PluginRegistry == nil {
				s.renderPluginsEmptyState(tok)
				return
			}
			list := s.PluginRegistry.Plugins()
			if len(list) == 0 {
				s.renderPluginsEmptyState(tok)
				return
			}

			// Resolve selected plugin cleanly.
			var selected pluginsdk.Plugin
			for _, p := range list {
				if p.Manifest().ID == s.selectedSettingsPluginID {
					selected = p
					break
				}
			}
			if selected == nil {
				selected = list[0]
				s.selectedSettingsPluginID = selected.Manifest().ID
			}
			m := selected.Manifest()
			enabled := selected.Enabled()
			health := s.PluginRegistry.SafeHealth(context.Background(), m.ID)

			padH := float32(tok.Spacing24)
			if isMobile {
				padH = float32(tok.Spacing12)
			}

			// Plugin selector strip when multiple plugins are registered.
			if len(list) > 1 {
				ui.Row().Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing12), padH, 0, padH),
					style.Gap(float32(tok.Spacing8)),
					style.Wrap(true),
					style.NoShrink(true),
				).Children(func() {
					for _, p := range list {
						pm := p.Manifest()
						isSel := pm.ID == m.ID
						bg := tok.RecessedWell
						fg := tok.TextMuted
						if isSel {
							bg = tok.SelectedRow
							fg = tok.Text
						}
						btn := ui.ButtonBase().Key("plugin-sel-"+pm.ID).Label(pm.Name).Style(
							style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
							style.Radius(float32(tok.PillRadius)),
							style.Background(bg),
							style.BorderWidth(1),
							style.BorderColor(tok.BorderSubtle),
							style.Align(style.Center),
							style.Gap(float32(tok.Spacing4)),
						).OnClick(func() {
							s.selectedSettingsPluginID = pm.ID
							s.Invalidate()
						})
						btn.Children(func() {
							ui.Text(pm.Name).Style(
								style.FontSize(float32(tok.TextMeta)),
								style.FontWeight(style.Medium),
								style.TextColor(fg),
							)
						})
					}
				})
			}

			// Compact calm plugin metadata & lifecycle header strip.
			ui.Column().Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing12), padH),
				style.Gap(float32(tok.Spacing8)),
				style.Background(tok.Surface),
				style.BorderWidth(0, 0, 1, 0),
				style.BorderColor(tok.HairlineDivider),
				style.NoShrink(true),
			).Children(func() {
				ui.Row().Style(
					style.Width(style.Fill),
					style.Align(style.Center),
					style.Justify(style.SpaceBetween),
					style.Gap(float32(tok.Spacing12)),
				).Children(func() {
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.Wrap(true)).Children(func() {
							ui.Text(m.Name).Style(
								style.FontSize(float32(tok.TextBody)),
								style.FontWeight(style.Semibold),
								style.TextColor(tok.Text),
							)
							ui.Text("v"+m.Version).Style(
								style.FontSize(float32(tok.TextMeta)),
								style.FontFeatures("tnum"),
								style.TextColor(tok.TextMuted),
							)
							ui.Text("AsterPlugin v"+m.ProtocolVersion).Style(
								style.FontSize(float32(tok.TextMeta)),
								style.TextColor(tok.TextMuted),
								style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
								style.Radius(float32(tok.PillRadius)),
								style.Background(tok.RecessedWell),
							)
						})
						ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.Wrap(true)).Children(func() {
							glyphState := geo.StatusPlanned
							if health.State == pluginsdk.HealthReady {
								glyphState = geo.StatusDone
							}
							ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
								geo.StatusGlyph(tok.Tokens, glyphState, geo.WithStatusSize(float32(tok.Spacing8)))
								ui.Text(health.Summary).Style(
									style.FontSize(float32(tok.TextMeta)),
									style.TextColor(tok.TextMuted),
								)
							})
							if len(m.Permissions) > 0 {
								if s.pluginPermExpanded == nil {
									s.pluginPermExpanded = map[string]bool{}
								}
								permOpen := s.pluginPermExpanded[m.ID]
								permBtn := ui.ButtonBase().Key("plugin-perms-btn-"+m.ID).Label("查看插件权限").Style(
									style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
									style.Radius(float32(tok.ControlRadius)),
									style.Background(tok.RecessedWell),
									style.Hover(style.Background(tok.GhostHover)),
								).OnClick(func() {
									s.pluginPermExpanded[m.ID] = !s.pluginPermExpanded[m.ID]
									s.Invalidate()
								})
								permBtn.Children(func() {
									lbl := fmt.Sprintf("权限 %d 项", len(m.Permissions))
									if permOpen {
										lbl += " ▾"
									} else {
										lbl += " ▸"
									}
									ui.Text(lbl).Style(
										style.FontSize(float32(tok.TextMeta)),
										style.TextColor(tok.TextMuted),
									)
								})
							}
						})
					})

					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.NoShrink(true)).Children(func() {
						if enabled {
							if _, isSidebar := selected.(pluginsdk.SidebarProvider); isSidebar {
								components.Button("打开侧边栏", components.ButtonOutline).OnClick(func() {
									s.CloseSettings()
									_ = s.OpenPluginSidebar(m.ID)
								})
							}
						}
						enSig := ui.NewSignal(enabled)
						components.Switch(enSig, "").Label("启用 " + m.Name).OnChange(func() {
							next := enSig.Peek()
							if err := s.PluginRegistry.SetEnabled(m.ID, next); err != nil {
								s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "切换插件状态失败：" + err.Error()})
							}
						})
					})
				})

				if s.pluginPermExpanded != nil && s.pluginPermExpanded[m.ID] {
					ui.Row().Style(
						style.Width(style.Fill),
						style.Wrap(true),
						style.Gap(float32(tok.Spacing4)),
						style.Padding(float32(tok.Spacing4), 0, 0, 0),
					).Children(func() {
						for _, perm := range m.Permissions {
							ui.Text(pluginPermissionLabel(perm)).Style(
								style.FontSize(float32(tok.TextMeta)),
								style.TextColor(tok.TextMuted),
								style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
								style.Radius(float32(tok.ControlRadius)),
								style.Background(tok.RecessedWell),
							)
						}
					})
				}
			})

			// Plugin-owned settings body inside bounded container (supports plugin's own ScrollView + sticky Save bar).
			if _, hasSettings := selected.(pluginsdk.SettingsProvider); hasSettings {
				rctx := pluginsdk.RenderContext{
					Theme:    s.currentPluginThemeInfo(tok),
					IsMobile: isMobile,
				}
				ui.Box().Key("plugin-settings-body-"+m.ID).Style(
					style.Width(style.Fill),
					style.Grow(1),
					style.Basis(0),
					style.MinHeight(0),
					style.Overflow(style.Clip),
				).Children(func() {
					if err := s.PluginRegistry.SafeRenderSettings(m.ID, rctx, s.syncPluginRegistryChange); err != nil {
						s.renderPluginErrorCard(tok, m.Name, err)
					}
				})
			} else if strings.TrimSpace(m.Description) != "" {
				ui.Column().Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing16), padH),
					style.Gap(float32(tok.Spacing8)),
				).Children(func() {
					ui.Text(m.Description).Style(
						style.FontSize(float32(tok.TextData)),
						style.TextColor(tok.TextMuted),
						style.Wrap(true),
					)
				})
			}
		})
	})
}

func (s *Shell) renderPluginsEmptyState(tok theme.Tokens) {
	ui.Column().Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.Padding(float32(tok.Spacing24)),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		craft.IconBox(tok.Tokens, lucide.Puzzle(), tok.TextMuted)
		ui.Text("暂无已注册插件").Style(
			style.FontSize(float32(tok.TextBody)),
			style.FontWeight(style.Semibold),
			style.TextColor(tok.Text),
		)
		ui.Text("当前宿主支持 AsterPlugin v"+pluginsdk.ProtocolVersion+" 协议扩展。").Style(
			style.FontSize(float32(tok.TextMeta)),
			style.TextColor(tok.TextMuted),
		)
	})
}

func pluginPermissionLabel(p pluginsdk.Permission) string {
	switch p {
	case pluginsdk.PermWorkspaceRead:
		return "读取工作区标识"
	case pluginsdk.PermEditorInsert:
		return "在编辑器插入文本"
	case pluginsdk.PermExternalTabOpen:
		return "打开外部笔记标签页"
	case pluginsdk.PermWorkspaceImport:
		return "导入附件到工作区"
	case pluginsdk.PermSystemOpen:
		return "调用系统打开路径"
	case pluginsdk.PermModelRoleRead:
		return "读取模型角色绑定"
	case pluginsdk.PermModelTranslate:
		return "调用翻译模型"
	case pluginsdk.PermSearchContribute:
		return "扩展全局检索"
	case pluginsdk.PermCommandPalette:
		return "扩展命令面板"
	case pluginsdk.PermURIScheme:
		return "处理自定义链接"
	case pluginsdk.PermToast:
		return "发送轻提示"
	case pluginsdk.PermSubprocess:
		return "按需启动本地核心"
	case pluginsdk.PermSettingsNav:
		return "跳转设置分类"
	default:
		return string(p)
	}
}

// paletteSwitcherTabsList returns core Ctrl+O tabs plus any enabled SearchProvider tabs.
// When all plugins are dormant, this returns the exact 4 core tabs (zero extra pills).
func (s *Shell) paletteSwitcherTabsList() []paletteTabSpec {
	tabs := make([]paletteTabSpec, 0, len(paletteSwitcherTabs)+2)
	for _, t := range paletteSwitcherTabs {
		tabs = append(tabs, paletteTabSpec{key: t.key, lbl: t.lbl})
	}
	if s != nil && s.PluginRegistry != nil {
		for _, ent := range s.PluginRegistry.EnabledSearchProviders() {
			if strings.TrimSpace(ent.Tab.Key) == "" || strings.TrimSpace(ent.Tab.Label) == "" {
				continue
			}
			tabs = append(tabs, paletteTabSpec{key: ent.Tab.Key, lbl: ent.Tab.Label})
		}
	}
	return tabs
}

func (s *Shell) isPaletteSwitcherMode(mode string) bool {
	if isPaletteSwitcherMode(mode) {
		return true
	}
	if s == nil || s.PluginRegistry == nil {
		return false
	}
	for _, ent := range s.PluginRegistry.EnabledSearchProviders() {
		if ent.Tab.Key == mode {
			return true
		}
	}
	return false
}

func (s *Shell) cyclePaletteSwitcherMode(cur string, delta int) string {
	tabs := s.paletteSwitcherTabsList()
	if len(tabs) == 0 {
		return ""
	}
	idx := 0
	for i, tab := range tabs {
		if tab.key == cur {
			idx = i
			break
		}
	}
	n := len(tabs)
	next := (idx + delta) % n
	if next < 0 {
		next += n
	}
	return tabs[next].key
}

func (s *Shell) pluginPlaceholderForMode(mode string) string {
	if s == nil || s.PluginRegistry == nil {
		return ""
	}
	for _, ent := range s.PluginRegistry.EnabledSearchProviders() {
		if ent.Tab.Key == mode && strings.TrimSpace(ent.Tab.Placeholder) != "" {
			return ent.Tab.Placeholder
		}
	}
	return ""
}

// buildPluginPaletteEntries queries enabled SearchProvider plugins cleanly and
// enforces AllModeLimit (default 3) in `全部` tab so experiments always stay first.
func (s *Shell) buildPluginPaletteEntries(mode, rawQ string) []paletteEntry {
	if s == nil || s.PluginRegistry == nil {
		return nil
	}
	providers := s.PluginRegistry.EnabledSearchProviders()
	if len(providers) == 0 {
		return nil
	}

	isAllMode := mode == ""
	var out []paletteEntry
	for _, ent := range providers {
		if !isAllMode && ent.Tab.Key != mode {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		limit := 30
		if isAllMode {
			limit = 12
		}
		resp, err := s.PluginRegistry.SafeSearch(ctx, ent.ID, pluginsdk.SearchRequest{
			Query: rawQ,
			Tab:   mode,
			Limit: limit,
		})
		cancel()
		if err != nil {
			continue
		}

		// 1. Priority items (e.g. detected DOI fast capture).
		for _, it := range resp.PriorityItems {
			out = append(out, pluginResultToPaletteEntry(ent.ID, "快速识别", it))
		}

		// 2. Partitioned sections (e.g. "文献" capped to 3 in All tab, then "正文与批注片段").
		for _, sec := range resp.Sections {
			items := sec.Items
			capN := sec.AllLimit
			if capN <= 0 {
				capN = ent.Tab.AllModeLimit
			}
			if capN <= 0 {
				capN = 3
			}
			truncated := false
			if isAllMode && len(items) > capN {
				items = items[:capN]
				truncated = true
			}
			hdr := strings.TrimSpace(sec.Title)
			if hdr == "" {
				hdr = ent.Tab.Label
			}
			for _, it := range items {
				out = append(out, pluginResultToPaletteEntry(ent.ID, hdr, it))
			}
			if truncated && sec.OverflowRow != nil {
				out = append(out, pluginResultToPaletteEntry(ent.ID, hdr, *sec.OverflowRow))
			}
		}

		// 3. Footer items (e.g. online academic lookup).
		for _, it := range resp.FooterItems {
			out = append(out, pluginResultToPaletteEntry(ent.ID, "在线学术检索", it))
		}
	}
	return out
}

func pluginResultToPaletteEntry(pluginID, groupHeader string, it pluginsdk.SearchResultItem) paletteEntry {
	act := it.OnActivate
	return paletteEntry{
		kind:        palettePluginItem,
		key:         "plug-" + pluginID + "-" + it.ID,
		title:       it.Title,
		subtitle:    it.Subtitle,
		keywords:    it.Keywords,
		icon:        it.Icon,
		customGroup: groupHeader,
		customBadge: it.Badge,
		keepOpen:    it.KeepOpen,
		runActSplit: act,
	}
}
