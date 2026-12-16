package shell

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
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

		ui.Watch(openSig.Get, func(isOpen, prev bool) {
			if prev && !isOpen && s.VaultLauncherErr == "" && s.OnDismissVaultLauncher != nil {
				s.OnDismissVaultLauncher()
			}
		})

		ui.Box().Key("vault-launcher-dlg-host").Children(func() {
			components.Dialog(openSig, func(panel ui.Element) {
				panel.Key("vault-launcher-dlg").Label("选择或新建本地实验库").Style(
					style.Width(float32(tok.Spacing48)*14.5),
					style.Padding(0),
					style.Gap(0),
					style.Overflow(style.Clip),
					theme.ModalDialogTransition(),
				)
				kit.ApplyElevation(panel, tok, kit.ElevationModal)
				panel.Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Gap(0)).Children(func() {
						// Left Pane: Brand + Recent Vaults list
						ui.Column().Style(style.Width(float32(tok.Spacing48)*5.2), style.Height(style.Fill), style.Padding(float32(tok.Spacing16)), style.Gap(float32(tok.Spacing12)), style.Background(tok.Elevated)).Children(func() {
							ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
								ui.Icon(theme.LogoParsedSmall()).Style(style.Width(float32(tok.Spacing24)), style.Height(float32(tok.Spacing24)), style.TextColor(tok.Accent))
								ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
									ui.Text("AsterLab").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
									ui.Text("本地优先实验工作台").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								})
							})

							ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
							ui.Text("最近打开的实验库").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))

							if len(s.RecentVaults) == 0 {
								ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(tok.InnerDialogRadius(tok.Spacing8)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(float32(tok.Spacing8))).Children(func() {
									ui.Text("还没有记录的实验库").Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
									ui.Text("所有 .asterml 实验文档、图片与 .asterlab/pantry.jsonl 储藏室台账都直接保存在你选定的本地文件夹里，方便用网盘或 Git 备份同步。").
										Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								})
							} else {
								ui.ScrollView().Key("vault-recent-scroll").Style(style.Width(style.Fill), style.MaxHeight(float32(tok.Spacing48)*7)).Children(func() {
									ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
										for _, rv := range s.RecentVaults {
											rv := rv
											bg := tok.Surface
											bdr := tok.BorderSubtle
											if rv.Active {
												bg = tok.SelectedRow
												bdr = tok.Border
											}
											ui.Row().Key("rv-"+rv.Path).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8)), style.Radius(tok.InnerDialogRadius(tok.Spacing8)), style.Background(bg), style.BorderWidth(1), style.BorderColor(bdr), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
												pick := ui.ButtonBase().Key("rv-open-"+rv.Path).Label("打开 "+rv.Name).
													Style(style.Grow(1), style.MinWidth(0), style.Justify(style.Start)).OnClick(func() {
													if s.switchVaultFromLauncher(rv.Path) {
														s.VaultLauncherOpen = false
														openSig.Set(false)
													}
													s.Invalidate()
												})
												pick.Children(func() {
													ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
														ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
															ui.Text(rv.Name).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text),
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
								ui.Text("当前路径：" + s.VaultPathInput).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted),
									style.SingleLine(true), style.Ellipsis("…"))
							}
						})

						ui.Box().Style(style.Width(1), style.Height(style.Fill), style.Background(tok.Border))

						// Right Pane: 3 Clear Actions (Create New / Open Existing / Quick Sandbox)
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Padding(float32(tok.Spacing16)), style.Gap(float32(tok.Spacing12))).Children(func() {
							ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
								ui.Text("选择你的实验库目录").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
								ui.Spacer()
								components.IconButton(lucide.X(), "关闭", components.ButtonGhost).Key("vault-launcher-x").OnClick(func() {
									s.VaultLauncherOpen = false
									openSig.Set(false)
									if s.OnDismissVaultLauncher != nil {
										s.OnDismissVaultLauncher()
									}
									s.Invalidate()
								})
							})

							// 1. Create New Vault Card
							ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(tok.InnerPanelRadius(tok.Spacing4)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(float32(tok.Spacing8))).Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
									ui.Icon(lucide.FolderPlus()).Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.TextColor(tok.Accent))
									ui.Text("新建本地实验库").Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
									kit.Badge("推荐", components.BadgeAccent)
								})
								ui.Text("在你指定的磁盘目录创建一个全新的独立实验库文件夹，自动初始化模板、试剂储藏室与 AI 协作规则。").
									Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))

								ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
									ui.Column().Style(style.Width(float32(tok.Spacing48)*2.8), style.Gap(float32(tok.Spacing4))).Children(func() {
										ui.Text("实验库名称").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
										components.TextBox(nameSig).Placeholder("AsterLab").Key("vl-name")
									})
									ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
										ui.Text("存放位置").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
										ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
											ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
												components.TextBox(parentSig).Placeholder(`例如 D:\ 或文档目录`).Key("vl-parent")
											})
											if s.OnPickVaultPath != nil {
												components.Button("浏览…", components.ButtonSecondary).Key("vl-browse").OnClick(func() {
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
										return "将创建目录：" + filepath.Join(strings.TrimSpace(parentSig.Get()), strings.TrimSpace(nameSig.Get()))
									}).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
								})

								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
									components.Checkbox(seedSig, "放入新手指南与示范实验 (CCK-8 / CFU)").Key("vl-seed-demo")
									ui.Spacer()
									components.Button("创建并打开", components.ButtonPrimary).Key("vl-create").OnClick(func() {
										name := strings.TrimSpace(nameSig.Peek())
										parent := strings.TrimSpace(parentSig.Peek())
										if name == "" || parent == "" {
											s.VaultLauncherErr = "请先填写实验库名称和存放位置"
										} else if s.OnCreateVault != nil {
											if err := s.OnCreateVault(filepath.Join(parent, name), seedSig.Peek()); err != nil {
												s.VaultLauncherErr = err.Error()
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

							// 2. Open Existing Folder Card
							ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(tok.InnerPanelRadius(tok.Spacing4)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
								ui.Icon(lucide.FolderOpen()).Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.TextColor(tok.TextMuted))
								ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
									ui.Text("打开电脑已有文件夹作为实验库").Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
									ui.Text("直接打开已有的 .asterml 实验库、OneDrive/坚果云同步文件夹或 Git 仓库。").
										Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								})
								if s.OnPickVaultPath != nil {
									components.Button("选择文件夹…", components.ButtonSecondary).Key("vl-open-existing").OnClick(func() {
										if picked := strings.TrimSpace(s.OnPickVaultPath()); picked != "" {
											if s.switchVaultFromLauncher(picked) {
												s.VaultLauncherOpen = false
												openSig.Set(false)
											}
											s.Invalidate()
										}
									})
								}
							})

							// 3. Quick Sandbox Fallback
							ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(tok.InnerDialogRadius(tok.Spacing8)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
								ui.Text("只想先看看功能？可进入内置临时体验库，随时在左下角迁移到正式文件夹。").
									Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0))
								components.Button("进入临时体验库", components.ButtonGhost).Key("vl-sandbox").OnClick(func() {
									if s.OnOpenSandboxVault != nil {
										s.OnOpenSandboxVault()
									}
									s.VaultLauncherOpen = false
									openSig.Set(false)
									s.Invalidate()
								})
							})

							if s.VaultLauncherErr != "" {
								ui.Text(s.VaultLauncherErr).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Danger))
							}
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
	dismissLauncher := func() {
		s.VaultLauncherOpen = false
		openSig.Set(false)
		if s.OnDismissVaultLauncher != nil {
			s.OnDismissVaultLauncher()
		}
		s.Invalidate()
	}
	s.renderMobileSwipeBackContainer("mb-vl-root", tok, dismissLauncher, func() {
		ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe), style.MinHeight(t.Space(12)+topSafe), style.Align(style.Center), style.Gap(t.Space(2)), style.Background(tok.Surface)).Children(func() {
			ui.Icon(theme.LogoParsedSmall()).Style(style.Width(float32(tok.Spacing24)), style.Height(float32(tok.Spacing24)), style.TextColor(tok.Accent))
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
				ui.Text("选择你的实验库目录").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
				ui.Text("AsterLab · 本地优先实验工作台").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
			})
			components.Button("完成", components.ButtonGhost).Key("mb-vl-close").Label("关闭").Style(style.Shrink(0)).OnClick(dismissLauncher)
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

		ui.ScrollView().Key("mb-vl-scroll").Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(4), t.Space(4)+rightSafe, t.Space(8)+bottomSafe, t.Space(4)+leftSafe), style.Gap(t.Space(3))).Children(func() {
				// 1. Create New Vault Card (single column, full width)
				ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(3)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Accent.Alpha(0.45)), style.Gap(t.Space(2))).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
						kit.IconBox(tok, lucide.FolderPlus(), tok.Accent)
						ui.Text("新建本地实验库").Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
						kit.Badge("推荐", components.BadgeAccent)
					})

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
								return "将创建目录：" + filepath.Join(strings.TrimSpace(parentSig.Get()), strings.TrimSpace(nameSig.Get()))
							}).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
						})
					}

					components.Checkbox(seedSig, "放入新手指南与示范实验 (CCK-8 / CFU)").Key("mb-vl-seed-demo")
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
						} else if s.OnCreateVault != nil {
							if err := s.OnCreateVault(filepath.Join(parent, name), seedSig.Peek()); err != nil {
								s.VaultLauncherErr = err.Error()
							} else {
								s.VaultLauncherErr = ""
								s.VaultLauncherOpen = false
								openSig.Set(false)
							}
						}
						s.Invalidate()
					})
				})

				// 2. Recent Vaults Grouped List (single container + hairline dividers, zero box-in-box)
				ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
					ui.Text("最近打开的实验库").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted), style.Padding(0, t.Space(1)))
					if len(s.RecentVaults) == 0 {
						ui.Text("暂无其他实验库").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Padding(0, t.Space(1)))
					} else {
						rvCard := ui.Column().Style(style.Width(style.Fill), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(0), style.Overflow(style.Clip))
						kit.ApplyElevation(rvCard, tok, kit.ElevationCard)
						rvCard.Children(func() {
							for i, rv := range s.RecentVaults {
								rv := rv
								if i > 0 {
									ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
								}
								bg := tok.Surface
								if rv.Active {
									bg = tok.SelectedRow
								}
								ui.Row().Key("mb-rv-"+rv.Path).Style(style.Width(style.Fill), style.Padding(t.Space(3)), style.Background(bg), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
									pick := ui.ButtonBase().Key("mb-rv-open-"+rv.Path).Label("打开 "+rv.Name).
										Style(style.Grow(1), style.MinWidth(0), style.Justify(style.Start)).OnClick(func() {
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

				// 3. Existing directory, Cloud Sync & Sandbox fallback
				otherCard := ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(3)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(0), style.Gap(t.Space(2)))
				kit.ApplyElevation(otherCard, tok, kit.ElevationCard)
				otherCard.Children(func() {
					ui.Text("其他入口").Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
					if s.OnPickVaultPath != nil {
						components.Button("打开已有文件夹…", components.ButtonSecondary).Key("mb-vl-open-existing").Style(style.Width(style.Fill)).OnClick(func() {
							if picked := strings.TrimSpace(s.OnPickVaultPath()); picked != "" {
								if s.switchVaultFromLauncher(picked) {
									s.VaultLauncherOpen = false
									openSig.Set(false)
								}
							} else {
								s.VaultLauncherErr = "未选择文件夹；可直接新建本机实验库或连接云端同步"
							}
							s.Invalidate()
						})
					}
					components.Button("连接云端同步库", components.ButtonOutline).Key("mb-vl-cloud-sync").Style(style.Width(style.Fill)).OnClick(func() {
						s.VaultLauncherOpen = false
						openSig.Set(false)
						s.SettingsView.Category = "sync"
						s.mobileExtra().mobileSettingsDetail = true
						s.VaultSettingsOpen = true
						s.Invalidate()
					})
					components.Button("进入临时体验库", components.ButtonGhost).Key("mb-vl-sandbox").Style(style.Width(style.Fill)).OnClick(func() {
						if s.OnOpenSandboxVault != nil {
							s.OnOpenSandboxVault()
						}
						s.VaultLauncherOpen = false
						openSig.Set(false)
						s.Invalidate()
					})
				})

				if s.VaultLauncherErr != "" {
					kit.InlineBanner(tok, lucide.CircleAlert(), kit.BannerDanger, s.VaultLauncherErr, "", nil)
				}
			})
		})
	})
}
