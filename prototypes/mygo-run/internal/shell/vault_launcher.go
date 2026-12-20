package shell

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/LLLin000/AsterUI/motion"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"
)

// RecentVaultEntry represents one remembered local Vault directory shown in the
// Obsidian-style Vault Launcher & Switcher.
type RecentVaultEntry struct {
	Name    string
	Path    string
	Active  bool
	Sandbox bool
}

// renderVaultSwitcherFooter renders the Obsidian-style bottom-left Vault switcher bar
// at the foot of the file tree pane so users always know where their .asterml files
// and .asterlab/pantry.jsonl live and can switch or create Vaults in one click.
func (s *Shell) renderVaultSwitcherFooter(tok theme.Tokens) {
	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
	curPath := strings.TrimSpace(s.VaultPathInput)
	curName := filepath.Base(curPath)
	if curName == "" || curName == "." || curName == string(filepath.Separator) {
		curName = "实验库"
	}
	if s.IsTempSandboxVault {
		curName = "临时体验库"
	}

	rowBtn := ui.ButtonBase().Key("vault-switcher-footer").
		Label("切换实验库 "+curName).
		Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing8), float32(tok.Spacing8)),
			style.Justify(style.Start),
			style.Background(style.Transparent),
			style.Hover(style.Background(tok.Elevated)),
			ui.Animate(&ui.Transition{Animation: theme.MotionSnappy, Colors: true}),
		).
		OnClick(func() {
			s.openVaultLauncher()
		})
	rowBtn.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			iconCol := tok.TextMuted
			if s.IsTempSandboxVault {
				iconCol = tok.Warning
			}
			ui.Icon(lucide.Database()).Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.TextColor(iconCol), style.NoShrink(true))
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text(curName).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.Text),
						style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
					if s.IsTempSandboxVault {
						components.Badge("临时", components.BadgeWarning)
					}
				})
				if curPath != "" {
					ui.Text(curPath).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted),
						style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
				}
			})
			ui.Icon(lucide.ChevronsUpDown()).Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.TextColor(tok.TextMuted), style.NoShrink(true))
		})
	})

	tip := "点击切换 / 新建本地实验库"
	if curPath != "" {
		tip = "当前实验库：" + curPath + "（点击切换或新建）"
	}
	components.Tooltip(rowBtn, tip)

	kit.ContextMenu(rowBtn, tok, func(m *kit.Menu) {
		m.Item("切换 / 管理本地实验库…").OnClick(func() {
			s.openVaultLauncher()
		})
		if s.OnRevealInExplorer != nil {
			m.Item("在资源管理器中打开当前库目录").OnClick(func() {
				s.OnRevealInExplorer("")
			})
		}
	})
}

func (s *Shell) openVaultLauncher() {
	if strings.TrimSpace(s.VaultLauncherName) == "" {
		s.VaultLauncherName = "AsterLab"
	}
	if strings.TrimSpace(s.VaultLauncherParent) == "" {
		s.VaultLauncherParent = defaultSuggestedVaultParent()
	}
	s.VaultLauncherErr = ""
	s.VaultLauncherOpen = true
	s.Invalidate()
}

func defaultSuggestedVaultParent() string {
	if runtime.GOOS == "ios" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return filepath.Join(home, "Documents")
		}
	}
	if runtime.GOOS == "android" {
		if def := strings.TrimSpace(vault.DefaultVaultDir()); def != "" {
			return filepath.Dir(def)
		}
	}
	// Prefer D:\ on Windows if it exists and is writable so user data stays off C:\AppData
	if info, err := os.Stat(`D:\`); err == nil && info.IsDir() {
		return `D:\`
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		docs := filepath.Join(home, "Documents")
		if info, err := os.Stat(docs); err == nil && info.IsDir() {
			return docs
		}
		return home
	}
	return ""
}

func (s *Shell) switchVaultFromLauncher(targetPath string) bool {
	clean := strings.TrimSpace(targetPath)
	if clean == "" {
		s.VaultLauncherErr = "请先选择或填写有效的实验库路径"
		return false
	}
	if s.OnSwitchVaultPathErr != nil {
		if err := s.OnSwitchVaultPathErr(clean); err != nil {
			s.VaultLauncherErr = err.Error()
			return false
		}
		s.VaultLauncherErr = ""
		return true
	}
	if s.OnSwitchVaultPath != nil {
		s.OnSwitchVaultPath(clean)
		s.VaultLauncherErr = ""
		return true
	}
	return false
}

// renderVaultLauncherDialog renders the Obsidian-style Vault Launcher & Switcher modal.
// Always mounts its Dialog host cleanly across open/closed frames so exit transitions stay safe.
func (s *Shell) renderVaultLauncherDialog() {
	s.withHost(func() {
		c := ui.Current()
		tok := theme.GetTokens(c.Theme())
		if s.VaultLauncherOpen {
			if strings.TrimSpace(s.VaultLauncherName) == "" {
				s.VaultLauncherName = "AsterLab"
			}
			if strings.TrimSpace(s.VaultLauncherParent) == "" {
				s.VaultLauncherParent = defaultSuggestedVaultParent()
			}
		}
		openSig := s.signalPool().Bool("vault-launcher-open", &s.VaultLauncherOpen)
		nameSig := s.signalPool().String("vault-launcher-name", &s.VaultLauncherName)
		parentSig := s.signalPool().String("vault-launcher-parent", &s.VaultLauncherParent)
		seedSig := s.signalPool().Bool("vault-launcher-seed-demo", &s.VaultLauncherSeedDemo)

		if s.IsMobileLayout() {
			if s.VaultLauncherOpen {
				ui.Overlay(func() {
					s.renderMobileVaultLauncherPage(tok, openSig, nameSig, parentSig, seedSig)
				})
			}
			return
		}

		suppressDismiss := s.signalPool().Bool("vault-launcher-suppress-dismiss", nil)
		if s.VaultLauncherOpen {
			suppressDismiss.Set(false)
		}
		closeWithoutDismiss := func() {
			suppressDismiss.Set(true)
			s.VaultLauncherOpen = false
			openSig.Set(false)
		}

		ui.Watch(openSig.Get, func(isOpen, prev bool) {
			if prev && !isOpen {
				suppressed := suppressDismiss.Peek()
				suppressDismiss.Set(false)
				if !suppressed && s.VaultLauncherErr == "" && s.OnDismissVaultLauncher != nil {
					s.OnDismissVaultLauncher()
				}
			}
		})

		ui.Box().Key("vault-launcher-dlg-host").Children(func() {
			nudge := s.nudgeAnim("vl-desktop-create")
			sz := c.Size().Peek()
			panelW := float32(740)
			if sz.Width > 0 && sz.Width-48 < panelW {
				panelW = max(float32(320), sz.Width-48)
			}
			panelH := float32(540)
			if sz.Height > 0 && sz.Height-48 < panelH {
				panelH = max(float32(320), sz.Height-48)
			}

			components.Dialog(openSig, func(panel ui.Element) {
				panel.Key("vault-launcher-dlg").Label("打开或新建实验库").Style(
					style.Width(panelW),
					style.MaxWidth(panelW),
					style.Height(panelH),
					style.MaxHeight(panelH),
					style.Padding(0),
					style.Gap(0),
					style.Overflow(style.Clip),
					theme.ModalDialogTransition(),
				)
				kit.ApplyElevation(panel, tok, kit.ElevationModal)
				panel.Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0), style.Gap(0)).Children(func() {
						// Left Pane: borderless macOS SidebarBackground + Recent Vaults
						ui.Column().Style(
							style.Width(float32(tok.Spacing48)*5),
							style.Height(style.Fill),
							style.Padding(float32(tok.Spacing16)),
							style.Gap(float32(tok.Spacing12)),
							style.Background(tok.SidebarBackground),
						).Children(func() {
							ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
								ui.Icon(theme.LogoParsedSmall()).Style(style.Width(float32(tok.Spacing24)), style.Height(float32(tok.Spacing24)), style.TextColor(tok.Accent))
								ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
									ui.Text("AsterLab").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
									ui.Text("本地实验工作台").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								})
							})

							ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
							ui.Text("最近打开").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted))

							if len(s.RecentVaults) == 0 {
								ui.Column().Style(
									style.Width(style.Fill),
									style.Padding(float32(tok.Spacing12)),
									style.Radius(float32(tok.PanelRadius)),
									style.Background(tok.Surface),
									style.Gap(float32(tok.Spacing4)),
								).Children(func() {
									ui.Text("还没有记录的实验库").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
									ui.Text("实验记录、图片与试剂台账均保存在本地目录，可直接用网盘或 Git 备份。").
										Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								})
							} else {
								ui.ScrollView().Key("vault-recent-scroll").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
									ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
										for _, rv := range s.RecentVaults {
											rv := rv
											bg := style.Transparent
											if rv.Active {
												bg = tok.SelectedRow
											}
											ui.Row().Key("rv-"+rv.Path).Style(
												style.Width(style.Fill),
												style.Padding(float32(tok.Spacing8), float32(tok.Spacing8)),
												style.Radius(float32(tok.ControlRadius)),
												style.Background(bg),
												style.Hover(style.Background(tok.GhostHover)),
												motion.TactileRowPress(),
												style.Align(style.Center),
												style.Gap(float32(tok.Spacing4)),
											).Children(func() {
												pick := ui.ButtonBase().Key("rv-open-"+rv.Path).Label("打开 "+rv.Name).
													Style(style.Grow(1), style.MinWidth(0), style.Justify(style.Start)).OnClick(func() {
													if s.switchVaultFromLauncher(rv.Path) {
														closeWithoutDismiss()
													}
													s.Invalidate()
												})
												pick.Children(func() {
													ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
														ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
															ui.Text(rv.Name).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Medium), style.TextColor(tok.Text),
																style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
															if rv.Active {
																kit.Badge("当前", components.BadgeAccent)
															} else if rv.Sandbox {
																kit.Badge("临时", components.BadgeWarning)
															}
														})
														ui.Text(rv.Path).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted),
															style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
													})
												})
												if !rv.Active && s.OnRemoveRecentVault != nil {
													components.IconButton(lucide.X(), "从列表移除", components.ButtonGhost).Key("rv-rm-"+rv.Path).OnClick(func() {
														s.OnRemoveRecentVault(rv.Path)
														s.Invalidate()
													})
												}
											})
										}
									})
								})
							}

							ui.Spacer()
							if s.VaultPathInput != "" {
								ui.Text("当前：" + s.VaultPathInput).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted),
									style.SingleLine(true), style.Ellipsis("…"))
							}
						})

						ui.Box().Style(style.Width(1), style.Height(style.Fill), style.Background(tok.HairlineDivider))

						// Right Pane: Clean header + ScrollView with borderless Surface Create form & 2-row secondary list
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill), style.MinHeight(0), style.Background(tok.Canvas)).Children(func() {
							ui.Row().Style(
								style.Width(style.Fill),
								style.Padding(float32(tok.Spacing16), float32(tok.Spacing20), float32(tok.Spacing8), float32(tok.Spacing20)),
								style.Align(style.Center),
								style.NoShrink(true),
							).Children(func() {
								ui.Text("打开或新建实验库").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
								ui.Spacer()
								components.IconButton(lucide.X(), "关闭", components.ButtonGhost).Key("vault-launcher-x").OnClick(func() {
									s.VaultLauncherOpen = false
									openSig.Set(false)
									s.Invalidate()
								})
							})

							ui.ScrollView().Key("vault-launcher-right-scroll").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
								ui.Column().Style(
									style.Width(style.Fill),
									style.Padding(float32(tok.Spacing8), float32(tok.Spacing20), float32(tok.Spacing20), float32(tok.Spacing20)),
									style.Gap(float32(tok.Spacing12)),
								).Children(func() {
									// 1. Borderless Surface Create Form Card
									createCard := ui.Column().Style(
										style.Width(style.Fill),
										style.Padding(float32(tok.Spacing16)),
										style.Radius(float32(tok.PanelRadius)),
										style.Background(tok.Surface),
										style.Shadow(style.BoxShadow{Y: 1, Blur: 3, Color: tok.ShadowAmbient}),
										style.Gap(float32(tok.Spacing12)),
										theme.NudgePose(nudge),
									)
									if tok.Dark {
										theme.ApplyTopLitBorder(createCard, tok, 1)
									}
									createCard.Children(func() {
										ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
											ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
												kit.IconBox(tok, lucide.FolderPlus(), tok.Accent)
												ui.Text("新建本地实验库").Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
												kit.Badge("推荐", components.BadgeAccent)
											})
											ui.Text("在本地新建实验库，自动包含常用模板与试剂库。").
												Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
										})

										ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
											ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
												ui.Text("实验库名称").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
												components.TextBox(nameSig).Placeholder("AsterLab").Key("vl-name").Style(style.Width(style.Fill))
											})
											ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
												ui.Text("存放位置").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
												ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
													ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
														components.TextBox(parentSig).Placeholder(`例如 D:\ 或文档目录`).Key("vl-parent").Style(style.Width(style.Fill))
													})
													if s.OnPickVaultPath != nil {
														components.Button("浏览…", components.ButtonSecondary).Key("vl-browse").Style(style.NoShrink(true)).OnClick(func() {
															if picked := strings.TrimSpace(s.OnPickVaultPath()); picked != "" {
																s.VaultLauncherParent = picked
																parentSig.Set(picked)
															}
														})
													}
												})
											})
										})

										ui.Show(func() bool {
											return strings.TrimSpace(parentSig.Get()) != "" && strings.TrimSpace(nameSig.Get()) != ""
										}, func() {
											ui.Text(func() string {
												return "将在 " + filepath.Join(strings.TrimSpace(parentSig.Get()), strings.TrimSpace(nameSig.Get())) + " 创建"
											}).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
										})

										// Stacked footer: checkbox on its own row, Primary CTA right-aligned below
										ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing12))).Children(func() {
											components.Checkbox(seedSig, "包含示范实验与上手指南").Key("vl-seed-demo")
											ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
												components.Button("创建并打开", components.ButtonPrimary).Key("vl-create").OnClick(func() {
													name := strings.TrimSpace(nameSig.Peek())
													parent := strings.TrimSpace(parentSig.Peek())
													if name == "" || parent == "" {
														s.VaultLauncherErr = "请先填写实验库名称和存放位置"
														theme.TriggerNudge(nudge)
														mygo.Haptics.Error()
													} else if s.OnCreateVault != nil {
														if err := s.OnCreateVault(filepath.Join(parent, name), seedSig.Peek()); err != nil {
															s.VaultLauncherErr = err.Error()
															theme.TriggerNudge(nudge)
															mygo.Haptics.Error()
														} else {
															s.VaultLauncherErr = ""
															closeWithoutDismiss()
														}
													}
													s.Invalidate()
												})
											})
										})
									})

									// 2. Inset-grouped 2-row secondary list (full-row clickable, zero box-in-box)
									secCard := ui.Column().Style(
										style.Width(style.Fill),
										style.Radius(float32(tok.PanelRadius)),
										style.Background(tok.Surface),
										style.Shadow(style.BoxShadow{Y: 1, Blur: 3, Color: tok.ShadowAmbient}),
										style.Overflow(style.Clip),
									)
									if tok.Dark {
										theme.ApplyTopLitBorder(secCard, tok, 1)
									}
									secCard.Children(func() {
										openExistingBtn := ui.ButtonBase().Key("vl-open-existing").Label("打开已有文件夹").Style(
											motion.TactileRowPress(),
											style.Width(style.Fill),
											style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)),
											style.Justify(style.Start),
											style.Align(style.Center),
											style.Gap(float32(tok.Spacing12)),
											style.Hover(style.Background(tok.GhostHover)),
											style.Pressed(style.Background(tok.GhostActive)),
										).OnClick(func() {
											if s.OnPickVaultPath == nil {
												s.VaultLauncherErr = "请直接在上方填写实验库路径或选择最近记录"
												theme.TriggerNudge(nudge)
												mygo.Haptics.Error()
												s.Invalidate()
												return
											}
											if picked := strings.TrimSpace(s.OnPickVaultPath()); picked != "" {
												if s.switchVaultFromLauncher(picked) {
													closeWithoutDismiss()
												} else {
													theme.TriggerNudge(nudge)
													mygo.Haptics.Error()
												}
												s.Invalidate()
											}
										})
										openExistingBtn.Children(func() {
											kit.IconBox(tok, lucide.FolderOpen(), tok.TextMuted)
											ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
												ui.Text("打开已有文件夹…").Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Medium), style.TextColor(tok.Text))
												ui.Text("选择本地或网盘同步的实验库目录").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
											})
											ui.Icon(lucide.ChevronRight()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
										})

										ui.Row().Style(style.Width(style.Fill), style.Padding(0, 0, 0, float32(tok.Spacing16))).Children(func() {
											ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
										})

										sandboxBtn := ui.ButtonBase().Key("vl-sandbox").Label("进入临时体验库").Style(
											motion.TactileRowPress(),
											style.Width(style.Fill),
											style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)),
											style.Justify(style.Start),
											style.Align(style.Center),
											style.Gap(float32(tok.Spacing12)),
											style.Hover(style.Background(tok.GhostHover)),
											style.Pressed(style.Background(tok.GhostActive)),
										).OnClick(func() {
											if s.OnOpenSandboxVault != nil {
												s.OnOpenSandboxVault()
											}
											closeWithoutDismiss()
											s.Invalidate()
										})
										sandboxBtn.Children(func() {
											kit.IconBox(tok, lucide.Sparkles(), tok.TextMuted)
											ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
												ui.Text("进入临时体验库").Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Medium), style.TextColor(tok.Text))
												ui.Text("想先体验？进入临时库，随时可迁移。").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
											})
											ui.Icon(lucide.ChevronRight()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
										})
									})

									if s.VaultLauncherErr != "" {
										kit.InlineBanner(tok, lucide.CircleAlert(), kit.BannerDanger, s.VaultLauncherErr, "", nil)
									}
								})
							})
						})
					})
				})
			})
		})
	})
}

func (s *Shell) renderMobileVaultLauncherPage(tok theme.Tokens, openSig *ui.Signal[bool], nameSig, parentSig *ui.Signal[string], seedSig *ui.Signal[bool]) {
	c := ui.Current()
	t := c.Theme()
	insets := c.SafeArea().Peek()
	topSafe, rightSafe, bottomSafe, leftSafe := insets.Top, insets.Right, insets.Bottom, insets.Left
	isNativeMobileOS := runtime.GOOS == "ios" || runtime.GOOS == "android"
	nudge := s.nudgeAnim("vl-mobile-create")
	dismissLauncher := func() {
		s.VaultLauncherOpen = false
		openSig.Set(false)
		if s.OnDismissVaultLauncher != nil {
			s.OnDismissVaultLauncher()
		}
		s.Invalidate()
	}
	s.renderMobileSwipeBackContainer("mb-vl-root", tok, dismissLauncher, func() {
		// Symmetric 3-column iOS Nav Bar
		ui.Row().Style(
			style.Width(style.Fill),
			style.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe),
			style.MinHeight(t.Space(12)+topSafe),
			style.Align(style.Center),
			style.Gap(t.Space(2)),
			style.Background(tok.Surface),
		).Children(func() {
			ui.Row().Style(style.Width(float32(tok.Spacing48)+float32(tok.Spacing16)), style.Align(style.Center)).Children(func() {
				ui.Icon(theme.LogoParsedSmall()).Style(style.Width(float32(tok.Spacing20)), style.Height(float32(tok.Spacing20)), style.TextColor(tok.Accent))
			})
			ui.Text("选择实验库").Style(
				style.Grow(1),
				style.MinWidth(0),
				style.TextAlign(style.Center),
				style.FontSize(float32(tok.TextSection)),
				style.FontWeight(style.Semibold),
				style.TextColor(tok.Text),
				style.SingleLine(true),
				style.Ellipsis("…"),
			)
			ui.Row().Style(style.Width(float32(tok.Spacing48)+float32(tok.Spacing16)), style.Justify(style.End)).Children(func() {
				ui.ButtonBase().Key("mb-vl-close").Label("关闭").Style(
					motion.TactilePress(),
					style.MinHeight(44),
					style.Padding(0, float32(tok.Spacing8)),
					style.Radius(float32(tok.ControlRadius)),
					style.Align(style.Center),
					style.Justify(style.End),
					style.Hover(style.Background(tok.GhostHover)),
					style.Pressed(style.Background(tok.GhostActive)),
				).OnClick(dismissLauncher).Children(func() {
					ui.Text("完成").Style(
						style.FontSize(float32(tok.TextBody)),
						style.FontWeight(style.Semibold),
						style.TextColor(tok.InfoText),
						style.SingleLine(true),
					)
				})
			})
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

		ui.ScrollView().Key("mb-vl-scroll").Scrollbars(false).Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(4), t.Space(4)+rightSafe, t.Space(8)+bottomSafe, t.Space(4)+leftSafe), style.Gap(t.Space(4))).Children(func() {
				// 1. Create New Vault Card (borderless Surface inset-grouped card, zero harsh outline)
				ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
					ui.Text("新建实验库").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted), style.Padding(0, t.Space(1)))
					createCard := ui.Column().Style(
						style.Width(style.Fill),
						style.Radius(float32(tok.PanelRadius)),
						style.Background(tok.Surface),
						style.Shadow(style.BoxShadow{Y: 1, Blur: 3, Color: tok.ShadowAmbient}),
						style.Overflow(style.Clip),
						theme.NudgePose(nudge),
					)
					if tok.Dark {
						theme.ApplyTopLitBorder(createCard, tok, 1)
					}
					createCard.Children(func() {
						ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(4)), style.Gap(t.Space(3))).Children(func() {
							ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
								ui.Text("实验库名称").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								components.TextBox(nameSig).Placeholder("AsterLab").Key("mb-vl-name").Style(style.Width(style.Fill))
							})

							if !isNativeMobileOS {
								ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
									ui.Text("存放位置").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
									ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2)), style.Align(style.Center)).Children(func() {
										ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
											components.TextBox(parentSig).Placeholder("Documents 目录").Key("mb-vl-parent").Style(style.Width(style.Fill))
										})
										if s.OnPickVaultPath != nil {
											components.Button("浏览…", components.ButtonSecondary).Key("mb-vl-browse").Style(style.Shrink(0)).OnClick(func() {
												if picked := strings.TrimSpace(s.OnPickVaultPath()); picked != "" {
													s.VaultLauncherParent = picked
													parentSig.Set(picked)
												}
											})
										}
									})
								})
							} else {
								ui.Text(func() string {
									dispName := strings.TrimSpace(nameSig.Get())
									if dispName == "" {
										dispName = "AsterLab"
									}
									return "存放位置：本机文档 / " + dispName
								}).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
							}

							if !isNativeMobileOS {
								ui.Show(func() bool {
									return strings.TrimSpace(parentSig.Get()) != "" && strings.TrimSpace(nameSig.Get()) != ""
								}, func() {
									ui.Text(func() string {
										return "将在 " + filepath.Join(strings.TrimSpace(parentSig.Get()), strings.TrimSpace(nameSig.Get())) + " 创建"
									}).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
								})
							}
						})

						ui.Row().Style(style.Width(style.Fill), style.Padding(0, 0, 0, float32(tok.Spacing16))).Children(func() {
							ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
						})

						ui.Row().Style(
							style.Width(style.Fill),
							style.MinHeight(float32(tok.Spacing48)),
							style.Padding(t.Space(3), t.Space(4)),
							style.Align(style.Center),
							style.Justify(style.SpaceBetween),
							style.Gap(t.Space(3)),
						).Children(func() {
							ui.Text("包含示范实验").Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
							components.Switch(seedSig, "").Key("mb-vl-seed-demo")
						})

						ui.Row().Style(style.Width(style.Fill), style.Padding(0, 0, 0, float32(tok.Spacing16))).Children(func() {
							ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
						})

						ui.Box().Style(style.Width(style.Fill), style.Padding(t.Space(3), t.Space(4))).Children(func() {
							components.Button("创建并打开", components.ButtonPrimary).Key("mb-vl-create").Style(style.Width(style.Fill)).OnClick(func() {
								name := strings.TrimSpace(nameSig.Peek())
								parent := strings.TrimSpace(parentSig.Peek())
								if parent == "" {
									parent = defaultSuggestedVaultParent()
									s.VaultLauncherParent = parent
									parentSig.Set(parent)
								}
								if name == "" || parent == "" {
									s.VaultLauncherErr = "请先填写实验库名称和存放位置"
									theme.TriggerNudge(nudge)
									mygo.Haptics.Error()
								} else if s.OnCreateVault != nil {
									if err := s.OnCreateVault(filepath.Join(parent, name), seedSig.Peek()); err != nil {
										s.VaultLauncherErr = err.Error()
										theme.TriggerNudge(nudge)
										mygo.Haptics.Error()
									} else {
										s.VaultLauncherErr = ""
										s.VaultLauncherOpen = false
										openSig.Set(false)
									}
								}
								s.Invalidate()
							})
						})
					})
				})

				// 2. Recent Vaults Grouped List (borderless Surface inset-grouped card)
				ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
					ui.Text("最近打开").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted), style.Padding(0, t.Space(1)))
					if len(s.RecentVaults) == 0 {
						ui.Text("暂无其他实验库").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Padding(0, t.Space(1)))
					} else {
						rvCard := ui.Column().Style(
							style.Width(style.Fill),
							style.Radius(float32(tok.PanelRadius)),
							style.Background(tok.Surface),
							style.Shadow(style.BoxShadow{Y: 1, Blur: 3, Color: tok.ShadowAmbient}),
							style.Overflow(style.Clip),
						)
						if tok.Dark {
							theme.ApplyTopLitBorder(rvCard, tok, 1)
						}
						rvCard.Children(func() {
							for i, rv := range s.RecentVaults {
								rv := rv
								if i > 0 {
									ui.Row().Style(style.Width(style.Fill), style.Padding(0, 0, 0, float32(tok.Spacing16))).Children(func() {
										ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
									})
								}
								bg := tok.Surface
								if rv.Active {
									bg = tok.SelectedRow
								}
								ui.Row().Key("mb-rv-"+rv.Path).Style(
									style.Width(style.Fill),
									style.MinHeight(float32(tok.Spacing48)),
									style.Padding(t.Space(3), t.Space(4)),
									style.Background(bg),
									style.Align(style.Center),
									style.Gap(t.Space(2)),
								).Children(func() {
									pick := ui.ButtonBase().Key("mb-rv-open-"+rv.Path).Label("打开 "+rv.Name).
										Style(motion.TactileRowPress(), style.Grow(1), style.MinWidth(0), style.Justify(style.Start)).OnClick(func() {
										if s.switchVaultFromLauncher(rv.Path) {
											s.VaultLauncherOpen = false
											openSig.Set(false)
										}
										s.Invalidate()
									})
									pick.Children(func() {
										ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
											ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
												ui.Text(rv.Name).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Medium), style.TextColor(tok.Text),
													style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
												if rv.Active {
													kit.Badge("当前", components.BadgeAccent)
												} else if rv.Sandbox {
													kit.Badge("临时", components.BadgeWarning)
												}
											})
											ui.Text(rv.Path).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted),
												style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
										})
									})
									if !rv.Active && s.OnRemoveRecentVault != nil {
										components.IconButton(lucide.X(), "从列表移除", components.ButtonGhost).Key("mb-rv-rm-"+rv.Path).OnClick(func() {
											s.OnRemoveRecentVault(rv.Path)
											s.Invalidate()
										})
									}
								})
							}
						})
					}
				})

				// 3. Other Options (inset-grouped disclosure rows, zero nested ButtonOutline)
				ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
					ui.Text("其他方式").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted), style.Padding(0, t.Space(1)))
					otherCard := ui.Column().Style(
						style.Width(style.Fill),
						style.Radius(float32(tok.PanelRadius)),
						style.Background(tok.Surface),
						style.Shadow(style.BoxShadow{Y: 1, Blur: 3, Color: tok.ShadowAmbient}),
						style.Overflow(style.Clip),
					)
					if tok.Dark {
						theme.ApplyTopLitBorder(otherCard, tok, 1)
					}
					otherCard.Children(func() {
						disclosureRow := func(key, title string, icon *ui.SVG, onClick func()) {
							btn := ui.ButtonBase().Key(key).Label(title).Style(
								motion.TactileRowPress(),
								style.Width(style.Fill),
								style.MinHeight(float32(tok.Spacing48)),
								style.Padding(t.Space(3), t.Space(4)),
								style.Justify(style.Start),
								style.Align(style.Center),
								style.Gap(t.Space(3)),
								style.Hover(style.Background(tok.GhostHover)),
								style.Pressed(style.Background(tok.GhostActive)),
							).OnClick(onClick)
							btn.Children(func() {
								kit.IconBox(tok, icon, tok.TextMuted)
								ui.Text(title).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
								ui.Icon(lucide.ChevronRight()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
							})
						}
						hasFirst := false
						if s.OnPickVaultPath != nil {
							hasFirst = true
							disclosureRow("mb-vl-open-existing", "打开已有文件夹…", lucide.FolderOpen(), func() {
								if picked := strings.TrimSpace(s.OnPickVaultPath()); picked != "" {
									if s.switchVaultFromLauncher(picked) {
										s.VaultLauncherOpen = false
										openSig.Set(false)
									} else {
										theme.TriggerNudge(nudge)
										mygo.Haptics.Error()
									}
								} else {
									s.VaultLauncherErr = "未选择文件夹；可直接新建本机实验库或连接云端同步"
									theme.TriggerNudge(nudge)
									mygo.Haptics.Error()
								}
								s.Invalidate()
							})
						}
						if hasFirst {
							ui.Row().Style(style.Width(style.Fill), style.Padding(0, 0, 0, float32(tok.Spacing16))).Children(func() {
								ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
							})
						}
						disclosureRow("mb-vl-cloud-sync", "连接云端同步库", lucide.Cloud(), func() {
							s.VaultLauncherOpen = false
							openSig.Set(false)
							s.SettingsView.Category = "sync"
							s.mobileExtra().mobileSettingsDetail = true
							s.VaultSettingsOpen = true
							s.Invalidate()
						})
						ui.Row().Style(style.Width(style.Fill), style.Padding(0, 0, 0, float32(tok.Spacing16))).Children(func() {
							ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
						})
						disclosureRow("mb-vl-sandbox", "进入临时体验库", lucide.Sparkles(), func() {
							if s.OnOpenSandboxVault != nil {
								s.OnOpenSandboxVault()
							}
							s.VaultLauncherOpen = false
							openSig.Set(false)
							s.Invalidate()
						})
					})
				})

				if s.VaultLauncherErr != "" {
					kit.InlineBanner(tok, lucide.CircleAlert(), kit.BannerDanger, s.VaultLauncherErr, "", nil)
				}
			})
		})
	})
}
