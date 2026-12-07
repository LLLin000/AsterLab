package shell

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"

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
	ui.Divider()
	curPath := strings.TrimSpace(s.VaultPathInput)
	curName := filepath.Base(curPath)
	if curName == "" || curName == "." || curName == string(filepath.Separator) {
		curName = "实验库"
	}
	if s.IsTempSandboxVault {
		curName = "临时体验库"
	}

	// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	rowBtn := ui.ButtonBase().Key("vault-switcher-footer").
		Label("切换实验库 "+curName).
		Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing8)), style.Justify(style.Start)).
		OnClick(func() {
			s.openVaultLauncher()
		})
	targetBg := style.Transparent
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if rowBtn.Hovered() {
		targetBg = tok.Elevated
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	rowBtn.Background(rowBtn.AnimateColor("vsf-bg", targetBg, theme.MotionSnappy))
	rowBtn.Children(func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			iconCol := tok.TextMuted
			if s.IsTempSandboxVault {
				iconCol = tok.Warning
			}
			// TODO(mygo 1.0): .TextColor(iconCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(lucide.Database()).Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(style.TextColor(iconCol), style.NoShrink(true))
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					components.Text(curName).FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.Text).
						SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
					if s.IsTempSandboxVault {
						components.Badge("临时", components.BadgeOptions{Tone: components.BadgeWarning})
					}
				})
				if curPath != "" {
					components.Text(curPath).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).
						SingleLine().Ellipsis("…").MinWidth(0)
				}
			})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(lucide.ChevronsUpDown()).Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(style.TextColor(tok.TextMuted), style.NoShrink(true))
		})
	})

	tip := "点击切换 / 新建本地实验库"
	if curPath != "" {
		tip = "当前实验库：" + curPath + "（点击切换或新建）"
	}
	components.Tooltip(rowBtn, tip)

	kit.ContextMenu(rowBtn, func(m *kit.Menu) {
		if m.Item("切换 / 管理本地实验库…").Chosen() {
			s.openVaultLauncher()
		}
		if s.OnRevealInExplorer != nil && m.Item("在资源管理器中打开当前库目录").Chosen() {
			s.OnRevealInExplorer("")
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
	c := ui.Current()
	if s.VaultLauncherOpen {
		if strings.TrimSpace(s.VaultLauncherName) == "" {
			s.VaultLauncherName = "AsterLab"
		}
		if strings.TrimSpace(s.VaultLauncherParent) == "" {
			s.VaultLauncherParent = defaultSuggestedVaultParent()
		}
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if s.IsMobileLayout() {
		if !s.VaultLauncherOpen {
			return
		}
		tok := theme.GetTokens(c.Theme())
		ui.Overlay(func() {
			s.renderMobileVaultLauncherPage(tok)
		})
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !s.VaultLauncherOpen {
		ui.Box().Key("vault-launcher-dlg-host").Children(func() {
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			components.Dialog(c.Key("vault-launcher-dlg"), &s.VaultLauncherOpen, components.DialogOptions{
				Label: "管理本地实验库",
			}, nil)
		})
		return
	}

	tok := theme.GetTokens(c.Theme())
	open := s.VaultLauncherOpen
	ui.Box().Key("vault-launcher-dlg-host").Children(func() {
		components.Dialog(c.Key("vault-launcher-dlg"), &open, components.DialogOptions{
			Label: "选择或新建本地实验库",
		}, func(panel ui.Element) {
			panel.Width(float32(tok.Spacing48) * 14.5).Padding(0).Gap(0).Clip().
				Transition(theme.ModalDialogTransition())
			kit.ApplyElevation(panel, tok, kit.ElevationModal)

			ui.Row().Style(style.Width(style.Fill), style.Gap(0)).Children(func() {
				// Left Pane: Brand + Recent Vaults list
				// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 5.2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(float32(tok.Spacing48)*5.2), style.Height(style.Fill), style.Padding(float32(tok.Spacing16)), style.Gap(float32(tok.Spacing12)), style.Background(tok.Elevated)).Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(theme.LogoParsedSmall()).Size(float32(tok.Spacing24), float32(tok.Spacing24)).Style(style.TextColor(tok.Accent))
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
							components.Text("AsterLab").FontSize(float32(tok.TextSection)).Bold().TextColor(tok.Text)
							components.Text("本地优先实验工作台").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
						})
					})

					ui.Divider()
					components.Text("最近打开的实验库").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted)

					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if len(s.RecentVaults) == 0 {
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(tok.InnerDialogRadius(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(tok.InnerDialogRadius(tok.Spacing8)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(float32(tok.Spacing8))).Children(func() {
							components.Text("还没有记录的实验库").FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text)
							components.Text("所有 .asterml 实验文档、图片与 .asterlab/pantry.jsonl 储藏室台账都直接保存在你选定的本地文件夹里，方便用网盘或 Git 备份同步。").
								FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
						})
					} else {
						// TODO(mygo 1.0): .MaxHeight(float32(tok.Spacing48) * 7) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.ScrollView().Key("vault-recent-scroll").Style(style.Width(style.Fill), style.MaxHeight(float32(tok.Spacing48)*7)).Children(func() {
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
								for _, rv := range s.RecentVaults {
									rv := rv
									bg := tok.Surface
									bdr := tok.BorderSubtle
									if rv.Active {
										bg = tok.SelectedRow
										bdr = tok.Border
									}
									// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Radius(tok.InnerDialogRadius(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Border(bdr) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Key("rv-"+rv.Path).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8)), style.Radius(tok.InnerDialogRadius(tok.Spacing8)), style.Background(bg), style.BorderWidth(1), style.BorderColor(bdr), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
										pick := ui.ButtonBase().Key("rv-open-"+rv.Path).Label("打开 "+rv.Name).
											Style(style.Grow(1), style.MinWidth(0), style.Justify(style.Start)).OnClick(func() {
											if s.switchVaultFromLauncher(rv.Path) {
												open = false
											}
										})
										pick.Children(func() {
											ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
												// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
													components.Text(rv.Name).FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text).
														SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
													if rv.Active {
														components.Badge("当前", components.BadgeOptions{Tone: components.BadgeAccent})
													} else if rv.Sandbox {
														components.Badge("临时", components.BadgeOptions{Tone: components.BadgeWarning})
													}
												})
												components.Text(rv.Path).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).
													SingleLine().Ellipsis("…").MinWidth(0)
											})
										})
										if !rv.Active && s.OnRemoveRecentVault != nil {
											if components.IconButton(c.Key("rv-rm-"+rv.Path), lucide.X(), "从列表移除", components.IconButtonCompact).Clicked() {
												s.OnRemoveRecentVault(rv.Path)
											}
										}
									})
								}
							})
						})
					}

					ui.Spacer()
					if s.VaultPathInput != "" {
						components.Text("当前路径：" + s.VaultPathInput).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).
							SingleLine().Ellipsis("…")
					}
				})

				// TODO(mygo 1.0): .Background(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(1), style.Height(style.Fill), style.Background(tok.Border))

				// Right Pane: 3 Clear Actions (Create New / Open Existing / Quick Sandbox)
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Padding(float32(tok.Spacing16)), style.Gap(float32(tok.Spacing12))).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
						components.Text("选择你的实验库目录").FontSize(float32(tok.TextSection)).Bold().TextColor(tok.Text)
						ui.Spacer()
						if components.IconButton(c.Key("vault-launcher-x"), lucide.X(), "关闭", components.IconButtonCompact).Clicked() {
							open = false
							if s.OnDismissVaultLauncher != nil {
								s.OnDismissVaultLauncher()
							}
						}
					})

					// 1. Create New Vault Card
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(tok.InnerPanelRadius(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(tok.InnerPanelRadius(tok.Spacing4)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Icon(lucide.FolderPlus()).Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(style.TextColor(tok.Accent))
							components.Text("新建本地实验库").FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text)
							components.Badge("推荐", components.BadgeOptions{Tone: components.BadgeAccent})
						})
						components.Text("在你指定的磁盘目录创建一个全新的独立实验库文件夹，自动初始化模板、试剂储藏室与 AI 协作规则。").
							FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)

						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
							// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 2.8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Width(float32(tok.Spacing48)*2.8), style.Gap(float32(tok.Spacing4))).Children(func() {
								components.Text("实验库名称").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
								components.TextBox(c.Key("vl-name"), &s.VaultLauncherName, components.TextBoxOptions{}).
									Placeholder("AsterLab")
							})
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
								components.Text("存放位置").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
									ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
										components.TextBox(c.Key("vl-parent"), &s.VaultLauncherParent, components.TextBoxOptions{}).
											Placeholder(`例如 D:\ 或文档目录`)
									})
									if s.OnPickVaultPath != nil && components.Button(c.Key("vl-browse"), "浏览…", components.ButtonSecondary).Clicked() {
										if picked := strings.TrimSpace(s.OnPickVaultPath()); picked != "" {
											s.VaultLauncherParent = picked
										}
									}
								})
							})
						})

						previewPath := filepath.Join(strings.TrimSpace(s.VaultLauncherParent), strings.TrimSpace(s.VaultLauncherName))
						if strings.TrimSpace(s.VaultLauncherParent) != "" && strings.TrimSpace(s.VaultLauncherName) != "" {
							components.Text("将创建目录：" + previewPath).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).
								SingleLine().Ellipsis("…")
						}

						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							components.Checkbox(c.Key("vl-seed-demo"), &s.VaultLauncherSeedDemo, "放入新手指南与示范实验 (CCK-8 / CFU)")
							ui.Spacer()
							if components.Button(c.Key("vl-create"), "创建并打开", components.ButtonPrimary).Clicked() {
								name := strings.TrimSpace(s.VaultLauncherName)
								parent := strings.TrimSpace(s.VaultLauncherParent)
								if name == "" || parent == "" {
									s.VaultLauncherErr = "请先填写实验库名称和存放位置"
								} else if s.OnCreateVault != nil {
									if err := s.OnCreateVault(filepath.Join(parent, name), s.VaultLauncherSeedDemo); err != nil {
										s.VaultLauncherErr = err.Error()
									} else {
										s.VaultLauncherErr = ""
										open = false
									}
								}
							}
						})
					})

					// 2. Open Existing Folder Card
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(tok.InnerPanelRadius(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(tok.InnerPanelRadius(tok.Spacing4)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(lucide.FolderOpen()).Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(style.TextColor(tok.TextMuted))
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
							components.Text("打开电脑已有文件夹作为实验库").FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text)
							components.Text("直接打开已有的 .asterml 实验库、OneDrive/坚果云同步文件夹或 Git 仓库。").
								FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
						})
						if s.OnPickVaultPath != nil && components.Button(c.Key("vl-open-existing"), "选择文件夹…", components.ButtonSecondary).Clicked() {
							if picked := strings.TrimSpace(s.OnPickVaultPath()); picked != "" {
								if s.switchVaultFromLauncher(picked) {
									open = false
								}
							}
						}
					})

					// 3. Quick Sandbox Fallback
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(tok.InnerDialogRadius(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(tok.InnerDialogRadius(tok.Spacing8)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						components.Text("只想先看看功能？可进入内置临时体验库，随时在左下角迁移到正式文件夹。").
							FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).Grow(1).MinWidth(0)
						if components.Button(c.Key("vl-sandbox"), "进入临时体验库", components.ButtonGhost).Clicked() {
							if s.OnOpenSandboxVault != nil {
								s.OnOpenSandboxVault()
							}
							open = false
						}
					})

					if s.VaultLauncherErr != "" {
						components.Text(s.VaultLauncherErr).FontSize(float32(tok.TextMeta)).TextColor(tok.Danger)
					}
				})
			})
		})
	})
	wasOpen := s.VaultLauncherOpen
	s.VaultLauncherOpen = open
	if wasOpen && !open && s.VaultLauncherErr == "" && s.OnDismissVaultLauncher != nil {
		s.OnDismissVaultLauncher()
	}
}

func (s *Shell) renderMobileVaultLauncherPage(tok theme.Tokens) {
	c := ui.Current()
	ui.Overlay(func() {
		t := c.Theme()
		// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
		topSafe, rightSafe, bottomSafe, leftSafe := c.SafeArea()
		isNativeMobileOS := runtime.GOOS == "ios" || runtime.GOOS == "android"
		dismissLauncher := func() {
			s.VaultLauncherOpen = false
			if s.OnDismissVaultLauncher != nil {
				s.OnDismissVaultLauncher()
			}
		}
		s.renderMobileSwipeBackContainer("mb-vl-root", tok, dismissLauncher, func() {
			// TODO(mygo 1.0): .Padding(t.Space(2) + topSafe) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .MinHeight(t.Space(12) + topSafe) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe), style.MinHeight(t.Space(12)+topSafe), style.Align(style.Center), style.Gap(t.Space(2)), style.Background(tok.Surface)).Children(func() {
				// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(theme.LogoParsedSmall()).Size(float32(tok.Spacing24), float32(tok.Spacing24)).Style(style.TextColor(tok.Accent))
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
					components.Text("选择你的实验库目录").FontSize(float32(tok.TextSection)).Bold().TextColor(tok.Text).SingleLine().Ellipsis("…")
					components.Text("AsterLab · 本地优先实验工作台").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).SingleLine()
				})
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				if components.Button(c.Key("mb-vl-close"), "完成", components.ButtonGhost).Label("关闭").Shrink(0).Clicked() {
					dismissLauncher()
				}
			})
			// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

			ui.ScrollView().Key("mb-vl-scroll").Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
				// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(4), t.Space(4)+rightSafe, t.Space(8)+bottomSafe, t.Space(4)+leftSafe), style.Gap(t.Space(3))).Children(func() {
					// 1. Create New Vault Card (single column, full width)
					// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Accent.Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(3)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Accent.Alpha(0.45)), style.Gap(t.Space(2))).Children(func() {
						// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
							kit.IconBox(tok, lucide.FolderPlus(), tok.Accent)
							components.Text("新建本地实验库").FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text).Grow(1).MinWidth(0)
							components.Badge("推荐", components.BadgeOptions{Tone: components.BadgeAccent})
						})

						// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
							components.Text("实验库名称").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
							components.TextBox(c.Key("mb-vl-name"), &s.VaultLauncherName, components.TextBoxOptions{}).
								Placeholder("AsterLab").FillWidth()
						})

						if !isNativeMobileOS {
							// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
								components.Text("存放位置").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
								// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2)), style.Align(style.Center)).Children(func() {
									ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
										components.TextBox(c.Key("mb-vl-parent"), &s.VaultLauncherParent, components.TextBoxOptions{}).
											Placeholder("Documents 目录").FillWidth()
									})
									if s.OnPickVaultPath != nil && components.Button(c.Key("mb-vl-browse"), "浏览…", components.ButtonSecondary).Shrink(0).Clicked() {
										if picked := strings.TrimSpace(s.OnPickVaultPath()); picked != "" {
											s.VaultLauncherParent = picked
										}
									}
								})
							})
						} else {
							dispName := strings.TrimSpace(s.VaultLauncherName)
							if dispName == "" {
								dispName = "AsterLab"
							}
							components.Text("存放位置：本机文档 / " + dispName).
								FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).SingleLine().Ellipsis("…")
						}

						previewPath := filepath.Join(strings.TrimSpace(s.VaultLauncherParent), strings.TrimSpace(s.VaultLauncherName))
						if !isNativeMobileOS && strings.TrimSpace(s.VaultLauncherParent) != "" && strings.TrimSpace(s.VaultLauncherName) != "" {
							components.Text("将创建目录：" + previewPath).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).
								SingleLine().Ellipsis("…")
						}

						components.Checkbox(c.Key("mb-vl-seed-demo"), &s.VaultLauncherSeedDemo, "放入新手指南与示范实验 (CCK-8 / CFU)")
						if components.Button(c.Key("mb-vl-create"), "创建并打开", components.ButtonPrimary).FillWidth().Clicked() {
							name := strings.TrimSpace(s.VaultLauncherName)
							parent := strings.TrimSpace(s.VaultLauncherParent)
							if parent == "" {
								parent = defaultSuggestedVaultParent()
								s.VaultLauncherParent = parent
							}
							if name == "" || parent == "" {
								s.VaultLauncherErr = "请先填写实验库名称和存放位置"
							} else if s.OnCreateVault != nil {
								if err := s.OnCreateVault(filepath.Join(parent, name), s.VaultLauncherSeedDemo); err != nil {
									s.VaultLauncherErr = err.Error()
								} else {
									s.VaultLauncherErr = ""
									s.VaultLauncherOpen = false
								}
							}
						}
					})

					// 2. Recent Vaults Grouped List (single container + hairline dividers, zero box-in-box)
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
						components.Text("最近打开的实验库").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted).
							Padding(0, t.Space(1))
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if len(s.RecentVaults) == 0 {
							components.Text("暂无其他实验库").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).
								Padding(0, t.Space(1))
						} else {
							// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Width(style.Fill), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Overflow(style.Clip)).Children(func() {
								for i, rv := range s.RecentVaults {
									rv := rv
									if i > 0 {
										// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
									}
									bg := tok.Surface
									if rv.Active {
										bg = tok.SelectedRow
									}
									// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Key("mb-rv-"+rv.Path).Style(style.Width(style.Fill), style.Padding(t.Space(3)), style.Background(bg), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
										pick := ui.ButtonBase().Key("mb-rv-open-"+rv.Path).Label("打开 "+rv.Name).
											Style(style.Grow(1), style.MinWidth(0), style.Justify(style.Start)).OnClick(func() {
											if s.switchVaultFromLauncher(rv.Path) {
												s.VaultLauncherOpen = false
											}
										})
										pick.Children(func() {
											ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
												// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
													components.Text(rv.Name).FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text).
														SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
													if rv.Active {
														components.Badge("当前", components.BadgeOptions{Tone: components.BadgeAccent})
													} else if rv.Sandbox {
														components.Badge("临时", components.BadgeOptions{Tone: components.BadgeWarning})
													}
												})
												components.Text(rv.Path).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).
													SingleLine().Ellipsis("…").MinWidth(0)
											})
										})
										if !rv.Active && s.OnRemoveRecentVault != nil {
											if components.IconButton(c.Key("mb-rv-rm-"+rv.Path), lucide.X(), "从列表移除", components.IconButtonCompact).Clicked() {
												s.OnRemoveRecentVault(rv.Path)
											}
										}
									})
								}
							})
						}
					})

					// 3. Existing directory, Cloud Sync & Sandbox fallback
					// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(3)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(t.Space(2))).Children(func() {
						components.Text("其他入口").FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text)
						if s.OnPickVaultPath != nil && components.Button(c.Key("mb-vl-open-existing"), "打开已有文件夹…", components.ButtonSecondary).FillWidth().Clicked() {
							if picked := strings.TrimSpace(s.OnPickVaultPath()); picked != "" {
								if s.switchVaultFromLauncher(picked) {
									s.VaultLauncherOpen = false
								}
							} else {
								s.VaultLauncherErr = "未选择文件夹；可直接新建本机实验库或连接云端同步"
							}
						}
						if components.Button(c.Key("mb-vl-cloud-sync"), "连接云端同步库", components.ButtonOutline).FillWidth().Clicked() {
							s.VaultLauncherOpen = false
							s.SettingsView.Category = "sync"
							s.mobileExtra().mobileSettingsDetail = true
							s.VaultSettingsOpen = true
						}
						if components.Button(c.Key("mb-vl-sandbox"), "进入临时体验库", components.ButtonGhost).FillWidth().Clicked() {
							if s.OnOpenSandboxVault != nil {
								s.OnOpenSandboxVault()
							}
							s.VaultLauncherOpen = false
						}
					})

					if s.VaultLauncherErr != "" {
						kit.InlineBanner(tok, lucide.CircleAlert(), kit.BannerDanger, s.VaultLauncherErr, "", nil)
					}
				})
			})
		})
	})
}
