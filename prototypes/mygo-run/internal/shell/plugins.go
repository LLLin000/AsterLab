package shell

import (
	"context"
	"fmt"
	"runtime"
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

func pluginPlatformShortcut(key string) string {
	if runtime.GOOS == "darwin" {
		return "⌘" + key
	}
	return "Ctrl+" + key
}

func (s *Shell) ensurePluginSettingsUISig() *ui.Signal[int] {
	if s.pluginSettingsUISig == nil {
		s.pluginSettingsUISig = ui.NewSignal(s.pluginSettingsUIRev)
	}
	return s.pluginSettingsUISig
}

func (s *Shell) bumpPluginSettingsUI() {
	if s == nil {
		return
	}
	s.pluginSettingsUIRev++
	s.ensurePluginSettingsUISig().Set(s.pluginSettingsUIRev)
	s.Invalidate()
}

func (s *Shell) setSelectedSettingsPluginID(id string) {
	if s == nil {
		return
	}
	s.selectedSettingsPluginID = id
	s.signalPool().String("settings-plugin-selected", &s.selectedSettingsPluginID).Set(id)
	s.bumpPluginSettingsUI()
}

func (s *Shell) renderPluginsSettingsBody(tok theme.Tokens, isMobile bool) {
	revSig := s.ensurePluginRevSig()
	selSig := s.signalPool().String("settings-plugin-selected", &s.selectedSettingsPluginID)
	uiRevSig := s.ensurePluginSettingsUISig()
	ui.Column().Key("settings-plugins-root").Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.MinHeight(0),
		style.Overflow(style.Clip),
	).Children(func() {
		ui.Dynamic(func() {
			_ = revSig.Get()
			selID := selSig.Get()
			_ = uiRevSig.Get()
			if s.PluginRegistry == nil {
				s.renderPluginsEmptyState(tok)
				return
			}
			list := s.PluginRegistry.Plugins()
			if len(list) == 0 {
				s.renderPluginsEmptyState(tok)
				return
			}

			padH := float32(tok.Spacing24)
			if isMobile {
				padH = float32(tok.Spacing12)
			}

			// Level 1: Plugin List when no plugin is drilled into.
			var selected pluginsdk.Plugin
			if selID != "" {
				for _, p := range list {
					if p.Manifest().ID == selID {
						selected = p
						break
					}
				}
				if selected == nil {
					s.selectedSettingsPluginID = ""
				}
			}
			if selected == nil {
				s.renderPluginsListView(tok, list, padH, isMobile)
				return
			}

			// Level 2: Plugin Detail with explicit `← 返回插件列表` navigation.
			s.renderPluginDetailView(tok, selected, padH, isMobile)
		})
	})
}

func (s *Shell) renderPluginsListView(tok theme.Tokens, list []pluginsdk.Plugin, padH float32, isMobile bool) {
	ui.ScrollView().Key("settings-plugins-list-scroll").Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.Basis(0),
		style.MinHeight(0),
	).Children(func() {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing16), padH, float32(tok.Spacing32), padH),
			style.Gap(float32(tok.Spacing12)),
		).Children(func() {
			ui.Row().Style(
				style.Width(style.Fill),
				style.Align(style.Center),
				style.Justify(style.SpaceBetween),
				style.Gap(float32(tok.Spacing8)),
			).Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text(fmt.Sprintf("已注册插件（%d）", len(list))).Style(
						style.FontSize(float32(tok.TextData)),
						style.FontWeight(style.Semibold),
						style.TextColor(tok.Text),
					)
					ui.Text("所有插件默认休眠、零后台进程，可按需启用并进入详情页配置。").Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.Wrap(true),
					)
				})
				components.Button("重新检测", components.ButtonGhost).Key("plugins-list-redetect").OnClick(func() {
					if s.PluginRegistry != nil {
						s.syncPluginRegistryChange()
					}
					s.bumpPluginSettingsUI()
					s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "已重新检测本地插件核心状态"})
				})
			})

			for _, p := range list {
				p := p
				pm := p.Manifest()
				enabled := p.Enabled()
				health := s.PluginRegistry.SafeHealth(context.Background(), pm.ID)
				missingCore := health.State == pluginsdk.HealthMissingBinary
				desc := strings.ReplaceAll(strings.TrimSpace(pm.Description), "⌘O", pluginPlatformShortcut("O"))
				desc = strings.ReplaceAll(desc, "Ctrl+O", pluginPlatformShortcut("O"))

				ui.Column().Key("plugin-list-card-"+pm.ID).Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing16)),
					style.Gap(float32(tok.Spacing12)),
					style.Radius(float32(tok.PanelRadius)),
					style.Background(tok.Surface),
					style.BorderWidth(1),
					style.BorderColor(tok.Border),
				).Children(func() {
					ui.Row().Style(
						style.Width(style.Fill),
						style.Align(style.Start),
						style.Justify(style.SpaceBetween),
						style.Gap(float32(tok.Spacing12)),
						style.Wrap(isMobile),
					).Children(func() {
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.Wrap(true)).Children(func() {
								ui.Text(pm.Name).Style(
									style.FontSize(float32(tok.TextBody)),
									style.FontWeight(style.Semibold),
									style.TextColor(tok.Text),
								)
								ui.Text("v"+pm.Version).Style(
									style.FontSize(float32(tok.TextMeta)),
									style.FontFeatures("tnum"),
									style.TextColor(tok.TextMuted),
								)
								ui.Text("AsterPlugin v"+pm.ProtocolVersion).Style(
									style.FontSize(float32(tok.TextMeta)),
									style.TextColor(tok.TextMuted),
									style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
									style.Radius(float32(tok.PillRadius)),
									style.Background(tok.RecessedWell),
								)
							})
							if desc != "" {
								ui.Text(desc).Style(
									style.FontSize(float32(tok.TextData)),
									style.TextColor(tok.TextMuted),
									style.Wrap(true),
								)
							}
							ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.Wrap(true)).Children(func() {
								glyphState := geo.StatusPlanned
								statusColor := tok.TextMuted
								if health.State == pluginsdk.HealthReady {
									glyphState = geo.StatusDone
								} else if missingCore {
									statusColor = tok.Warning
								}
								ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
									geo.StatusGlyph(tok.Tokens, glyphState, geo.WithStatusSize(float32(tok.Spacing8)))
									ui.Text(health.Summary).Style(
										style.FontSize(float32(tok.TextMeta)),
										style.TextColor(statusColor),
									)
								})
							})
						})

						ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.NoShrink(true), style.Wrap(true)).Children(func() {
							if enabled && !missingCore {
								if _, isSidebar := p.(pluginsdk.SidebarProvider); isSidebar {
									components.Button("打开侧边栏", components.ButtonOutline).Key("plugin-list-sidebar-"+pm.ID).OnClick(func() {
										s.CloseSettings()
										_ = s.OpenPluginSidebar(pm.ID)
									})
								}
							}
							if !missingCore {
								enSig := ui.NewSignal(enabled)
								components.Switch(enSig, "").Key("plugin-list-switch-"+pm.ID).Label("启用 " + pm.Name).OnChange(func() {
									next := enSig.Peek()
									if err := s.PluginRegistry.SetEnabled(pm.ID, next); err != nil {
										enSig.Set(p.Enabled())
										s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: err.Error()})
									}
								})
							} else if enabled {
								components.Button("停用", components.ButtonOutline).Key("plugin-list-disable-"+pm.ID).OnClick(func() {
									_ = s.PluginRegistry.SetEnabled(pm.ID, false)
								})
							} else {
								ui.Text("需先安装核心").Style(
									style.FontSize(float32(tok.TextMeta)),
									style.TextColor(tok.Warning),
									style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
									style.Radius(float32(tok.ControlRadius)),
									style.Background(tok.WarningBg),
								)
							}
							components.Button("详情与设置", components.ButtonOutline).Key("plugin-open-"+pm.ID).OnClick(func() {
								s.setSelectedSettingsPluginID(pm.ID)
							})
						})
					})
				})
			}
		})
	})
}

func (s *Shell) renderPluginDetailView(tok theme.Tokens, selected pluginsdk.Plugin, padH float32, isMobile bool) {
	m := selected.Manifest()
	enabled := selected.Enabled()
	health := s.PluginRegistry.SafeHealth(context.Background(), m.ID)
	missingCore := health.State == pluginsdk.HealthMissingBinary

	// Detail header bar with explicit `← 返回插件列表` navigation.
	ui.Column().Key("plugin-detail-header-"+m.ID).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12), padH),
		style.Gap(float32(tok.Spacing8)),
		style.Background(tok.Surface),
		style.BorderWidth(0, 0, 1, 0),
		style.BorderColor(tok.HairlineDivider),
		style.NoShrink(true),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			backBtn := ui.ButtonBase().Key("plugin-back-to-list").Label("返回插件列表").Style(
				style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(style.Transparent),
				style.Hover(style.Background(tok.GhostHover)),
				style.Align(style.Center),
				style.Gap(float32(tok.Spacing4)),
			).OnClick(func() {
				s.setSelectedSettingsPluginID("")
			})
			backBtn.Children(func() {
				ui.Icon(lucide.ArrowLeft()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
				ui.Text("返回插件列表").Style(
					style.FontSize(float32(tok.TextData)),
					style.FontWeight(style.Medium),
					style.TextColor(tok.Text),
				)
			})
		})

		ui.Row().Style(
			style.Width(style.Fill),
			style.Align(style.Center),
			style.Justify(style.SpaceBetween),
			style.Gap(float32(tok.Spacing12)),
			style.Wrap(isMobile),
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
					statusCol := tok.TextMuted
					if health.State == pluginsdk.HealthReady {
						glyphState = geo.StatusDone
					} else if missingCore {
						statusCol = tok.Warning
					}
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						geo.StatusGlyph(tok.Tokens, glyphState, geo.WithStatusSize(float32(tok.Spacing8)))
						ui.Text(health.Summary).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.TextColor(statusCol),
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
							s.bumpPluginSettingsUI()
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
				if enabled && !missingCore {
					if _, isSidebar := selected.(pluginsdk.SidebarProvider); isSidebar {
						components.Button("打开侧边栏", components.ButtonOutline).Key("plugin-detail-sidebar-"+m.ID).OnClick(func() {
							s.CloseSettings()
							_ = s.OpenPluginSidebar(m.ID)
						})
					}
				}
				if !missingCore {
					enSig := ui.NewSignal(enabled)
					components.Switch(enSig, "").Key("plugin-detail-switch-"+m.ID).Label("启用 " + m.Name).OnChange(func() {
						next := enSig.Peek()
						if err := s.PluginRegistry.SetEnabled(m.ID, next); err != nil {
							enSig.Set(selected.Enabled())
							s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: err.Error()})
						}
					})
				} else if enabled {
					components.Button("停用插件", components.ButtonOutline).Key("plugin-detail-disable-"+m.ID).OnClick(func() {
						_ = s.PluginRegistry.SetEnabled(m.ID, false)
					})
				}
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

	// Honest Missing-Core Gate: never render a broken "安装并启用" CTA or squeezed Zotero rows
	// when the native core binary is absent.
	if missingCore {
		s.renderPluginMissingCoreCard(tok, m, health, padH)
		return
	}

	// Plugin-owned settings body inside bounded container.
	// Always pass stacked compact rows (IsMobile=true) inside the Settings modal right pane
	// so multi-control rows like "Zotero 数据目录" never collapse titles into vertical columns.
	if _, hasSettings := selected.(pluginsdk.SettingsProvider); hasSettings {
		rctx := pluginsdk.RenderContext{
			Theme:    s.currentPluginThemeInfo(tok),
			IsMobile: true,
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
}

func (s *Shell) renderPluginMissingCoreCard(tok theme.Tokens, m pluginsdk.Manifest, health pluginsdk.HealthStatus, padH float32) {
	binName := "paperforge-core"
	installPathHint := "~/.paperforge/bin/paperforge-core"
	if runtime.GOOS == "windows" {
		binName = "paperforge-core.exe"
		installPathHint = "%USERPROFILE%\\.paperforge\\bin\\paperforge-core.exe"
	}
	quickShortcut := pluginPlatformShortcut("O")
	ui.ScrollView().Key("plugin-missing-core-scroll-"+m.ID).Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.Basis(0),
		style.MinHeight(0),
	).Children(func() {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing20), padH, float32(tok.Spacing32), padH),
			style.Gap(float32(tok.Spacing16)),
		).Children(func() {
			ui.Column().Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing20)),
				style.Gap(float32(tok.Spacing12)),
				style.Radius(float32(tok.PanelRadius)),
				style.Background(tok.Surface),
				style.BorderWidth(1),
				style.BorderColor(tok.Border),
			).Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Icon(lucide.CircleAlert()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.Warning))
					ui.Text("前置核心组件尚未安装").Style(
						style.FontSize(float32(tok.TextBody)),
						style.FontWeight(style.Semibold),
						style.TextColor(tok.Text),
					)
				})
				ui.Text("当前系统未检测到本地 "+binName+" 核心进程，因此无法启用 "+m.Name+"。安装后即可使用文献库管理、Zotero 只读同步、独立 PDF 批注以及全局 "+quickShortcut+" 文献分区检索。").Style(
					style.FontSize(float32(tok.TextData)),
					style.TextColor(tok.TextMuted),
					style.Wrap(true),
				)
				if strings.TrimSpace(health.Detail) != "" {
					ui.Column().Style(
						style.Width(style.Fill),
						style.Padding(float32(tok.Spacing12)),
						style.Gap(float32(tok.Spacing4)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(tok.RecessedWell),
					).Children(func() {
						ui.Text("放置路径（二选一）").Style(
							style.FontSize(float32(tok.TextMeta)),
							style.FontWeight(style.Semibold),
							style.TextColor(tok.Text),
						)
						ui.Text("1. 将 "+binName+" 放入："+installPathHint).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.TextColor(tok.TextMuted),
							style.Wrap(true),
						)
						ui.Text("2. 或设置环境变量 PAPERFORGE_CORE_BIN 指向 "+binName+" 可执行文件路径。").Style(
							style.FontSize(float32(tok.TextMeta)),
							style.TextColor(tok.TextMuted),
							style.Wrap(true),
						)
					})
				}
				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.Wrap(true)).Children(func() {
					components.Button("重新检测核心", components.ButtonPrimary).Key("plugin-redetect-core-"+m.ID).OnClick(func() {
						if s.PluginRegistry != nil {
							s.syncPluginRegistryChange()
							s.bumpPluginSettingsUI()
							h := s.PluginRegistry.SafeHealth(context.Background(), m.ID)
							if h.State == pluginsdk.HealthMissingBinary {
								s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "仍未检测到 " + binName + "，请确认文件路径后重试"})
							} else {
								s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "已检测到 " + binName + "，现在可以启用插件"})
							}
						}
					})
					if m.Homepage != "" && s.OnOpenSystemFile != nil {
						components.Button("前往发布页下载", components.ButtonOutline).Key("plugin-download-core-"+m.ID).OnClick(func() {
							s.OnOpenSystemFile(m.Homepage + "/releases")
						})
					}
				})
			})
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
