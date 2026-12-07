package shell

import (
	"fmt"
	"strings"

	"github.com/LLLin000/asterui/components"
	"github.com/LLLin000/asterui/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
)

type paletteEntryKind uint8

const (
	paletteExperiment paletteEntryKind = iota
	palettePantry
	paletteAction
)

type paletteEntry struct {
	kind     paletteEntryKind
	key      string
	title    string
	subtitle string
	shortcut string
	pantryID string
	exp      *ExperimentItem
	runAct   func()
}

func (s *Shell) renderCommandPalette() {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	openSig := s.signalPool().Bool("palette-open", &s.PaletteOpen)
	qSig := s.signalPool().String("palette-query", &s.PaletteQuery)
	modeSig := s.signalPool().String("palette-mode", &s.PaletteMode)
	cursorSig := ui.NewSignal(s.PaletteCursor)

	clampCursor := func(n int) int {
		if n <= 0 {
			s.PaletteCursor = 0
			return 0
		}
		cur := s.PaletteCursor
		if cur < 0 {
			cur = 0
		}
		if cur >= n {
			cur = n - 1
		}
		s.PaletteCursor = cur
		return cur
	}

	if s.IsMobileLayout() {
		if !s.PaletteOpen {
			return
		}
		ui.Overlay(func() {
			s.renderMobileCommandPalettePage(tok, openSig, qSig, modeSig)
		})
		return
	}

	ui.Box().Key("command-palette-dlg").Children(func() {
		components.Dialog(openSig, func(panel ui.Element) {
			panel.Label("命令面板").Style(
				style.Width(float32(tok.Spacing48)*11.5),
				style.Padding(float32(tok.Spacing16)),
				style.Gap(float32(tok.Spacing8)),
				style.MaxHeight(float32(tok.Spacing48)*11.5),
				theme.QuickPaletteTransition(),
			)
			kit.ApplyElevation(panel, tok, kit.ElevationModal)
			panel.OnShortcut(0, ui.KeyDown, func() {
				entries := s.buildPaletteEntries()
				if len(entries) == 0 {
					return
				}
				s.PaletteCursor = (s.PaletteCursor + 1) % len(entries)
				cursorSig.Set(s.PaletteCursor)
			})
			panel.OnShortcut(0, ui.KeyUp, func() {
				entries := s.buildPaletteEntries()
				if len(entries) == 0 {
					return
				}
				s.PaletteCursor = (s.PaletteCursor - 1 + len(entries)) % len(entries)
				cursorSig.Set(s.PaletteCursor)
			})
			panel.OnShortcut(0, ui.KeyEnter, func() {
				entries := s.buildPaletteEntries()
				if len(entries) == 0 {
					return
				}
				chosen := entries[clampCursor(len(entries))]
				s.executePaletteEntry(chosen, false)
				openSig.Set(false)
			})
			panel.OnShortcut(ui.Cmd, ui.KeyEnter, func() {
				entries := s.buildPaletteEntries()
				if len(entries) == 0 {
					return
				}
				chosen := entries[clampCursor(len(entries))]
				s.executePaletteEntry(chosen, true)
				openSig.Set(false)
			})

			panel.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Icon(lucide.Search()).Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.TextColor(tok.Accent))
					ph := "搜索实验 (.asterml)、试剂/样本或快捷命令…"
					if s.PaletteMode == "files" {
						ph = "快速切换：搜索实验文档 (.asterml) 或储藏室试剂 / 样本…"
					} else if s.PaletteMode == "commands" {
						ph = "命令面板：输入操作名称（如 新建、模板、冻存盒、导出、切库）…"
					}
					inp := ui.TextInputBase(qSig)
					inp.Placeholder(ph).Style(style.Width(style.Fill), style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing4)), style.Grow(1), style.MinWidth(0))
					// UI-15: Handle Enter / Up / Down directly on the focused TextInput so pressing Enter
					// always executes the highlighted command or file immediately!
					inp.OnTextKey(func(k ui.TextKey) bool {
						entries := s.buildPaletteEntries()
						if len(entries) == 0 {
							return false
						}
						switch k.Key {
						case ui.KeyDown:
							s.PaletteCursor = (s.PaletteCursor + 1) % len(entries)
							cursorSig.Set(s.PaletteCursor)
							return true
						case ui.KeyUp:
							s.PaletteCursor = (s.PaletteCursor - 1 + len(entries)) % len(entries)
							cursorSig.Set(s.PaletteCursor)
							return true
						case ui.KeyEnter:
							chosen := entries[clampCursor(len(entries))]
							s.executePaletteEntry(chosen, k.Mods&ui.Cmd != 0)
							openSig.Set(false)
							return true
						}
						return false
					})
					inp.AutoFocus()

					// Compact mode switcher track (Obsidian Ctrl+O vs Ctrl+P separation — UI-14)
					modeTrack := ui.Row().Style(style.Align(style.Center), style.Padding(float32(tok.Spacing4)*0.5), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(2), style.NoShrink(true))
					theme.ApplyRecessedWell(modeTrack, tok)
					modeTrack.Children(func() {
						for _, m := range []struct{ key, lbl string }{
							{"", "全部"},
							{"files", "文件/储藏室"},
							{"commands", "命令"},
						} {
							m := m
							chip := ui.ButtonBase().Key("pal-mode-"+m.key).Label(m.lbl).
								Style(
									style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
									style.Radius(tok.InnerControlRadius(tok.Spacing4/2)),
									style.Background(func() style.Color {
										if modeSig.Get() == m.key {
											return tok.Surface
										}
										return style.Transparent
									}),
									style.When(func() bool { return modeSig.Get() == m.key }, style.BorderWidth(1), style.BorderColor(tok.BorderSubtle)),
									style.NoShrink(true),
								).OnClick(func() {
								s.PaletteMode = m.key
								modeSig.Set(m.key)
								s.PaletteCursor = 0
								cursorSig.Set(0)
							})
							chip.Children(func() {
								ui.Text(m.lbl).Style(
									style.FontSize(float32(tok.TextMeta)),
									style.TextColor(func() style.Color {
										if modeSig.Get() == m.key {
											return tok.Text
										}
										return tok.TextMuted
									}),
									style.When(func() bool { return modeSig.Get() == m.key }, style.FontWeight(style.Bold)),
									style.SingleLine(true),
								)
							})
						}
					})
				})

				ui.Divider()

				ui.Dynamic(func() {
					s.PaletteQuery = qSig.Get()
					s.PaletteMode = modeSig.Get()
					entries := s.buildPaletteEntries()
					clampCursor(len(entries))

					if len(entries) == 0 {
						kit.EmptyStateCard(tok, kit.EmptyStateProps{
							Icon:        lucide.Search(),
							Title:       "未找到匹配实验、试剂或命令",
							Hint:        "尝试输入实验名称、试剂位置或直接清空搜索。",
							ActionLabel: "清空搜索",
							Shortcuts:   []string{"Ctrl", "K"},
							OnAction: func() {
								s.PaletteQuery = ""
								qSig.Set("")
								s.PaletteCursor = 0
								cursorSig.Set(0)
							},
						})
						return
					}

					ui.Box().Style(style.Width(style.Fill), style.MaxHeight(float32(tok.Spacing48)*9.0), style.Overflow(style.Clip)).Children(func() {
						ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
							ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
								var lastKind paletteEntryKind = 255
								for i, entry := range entries {
									i := i
									entry := entry
									if entry.kind != lastKind {
										lastKind = entry.kind
										ui.Text(paletteGroupLabel(entry.kind)).
											Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.Padding(float32(tok.Spacing4), float32(tok.Spacing4)))
									}
									palRow := ui.Row().Key("pal-"+entry.key).Style(
										style.Width(style.Fill),
										style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
										style.Radius(tok.InnerDialogRadius(tok.Spacing8)),
										style.Align(style.Center),
										style.Gap(float32(tok.Spacing8)),
										style.Background(func() style.Color {
											if i == cursorSig.Get() {
												return tok.SelectedRow
											}
											return style.Transparent
										}),
										style.When(func() bool { return i != cursorSig.Get() }, style.Hover(style.Background(tok.GhostHover))),
										ui.Animate(&ui.Transition{Animation: theme.MotionSnappy, Colors: true}),
									)
									palRow.Children(func() {
										rowBtn := ui.ButtonBase().Style(style.Grow(1), style.MinWidth(0), style.Justify(style.Start)).Label(entry.title)
										theme.ApplyTactilePress(rowBtn)
										rowBtn.Children(func() {
											ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
												ui.Icon(paletteEntryIcon(entry)).Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.TextColor(tok.Accent))
												ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
													ui.Text(entry.title).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
													if entry.subtitle != "" {
														ui.Text(entry.subtitle).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
													}
												})
												if entry.shortcut != "" {
													renderPaletteShortcutKeycaps(tok, entry.shortcut)
												}
											})
										})
										rowBtn.OnClick(func() {
											s.executePaletteEntry(entry, false)
											openSig.Set(false)
										})
										if entry.kind == paletteExperiment && entry.exp != nil {
											components.IconButton(lucide.Columns2(), "在分屏中打开", components.ButtonGhost).OnClick(func() {
												s.executePaletteEntry(entry, true)
												openSig.Set(false)
											})
										}
									})
								}
							})
						})
					})
				})

				ui.Divider()
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					kit.ShortcutKeycaps(tok, "↑↓")
					ui.Text("移动").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
					kit.ShortcutKeycaps(tok, "Enter")
					ui.Text("打开").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
					kit.ShortcutKeycaps(tok, "Ctrl", "Enter")
					ui.Text("分屏").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
					ui.Spacer()
					kit.ShortcutKeycaps(tok, "Esc")
					ui.Text("关闭").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
				})
			})
		})
	})
}

func renderPaletteShortcutKeycaps(tok theme.Tokens, chord string) {
	chord = strings.TrimSpace(chord)
	if chord == "" {
		return
	}
	alts := strings.Split(chord, "/")
	ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)), style.NoShrink(true)).Children(func() {
		for ai, alt := range alts {
			alt = strings.TrimSpace(alt)
			if alt == "" {
				continue
			}
			if ai > 0 {
				ui.Text("/").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
			}
			parts := strings.Split(alt, "+")
			kit.ShortcutKeycaps(tok, parts...)
		}
	})
}

func (s *Shell) renderMobileCommandPalettePage(tok theme.Tokens, openSig *ui.Signal[bool], qSig, modeSig *ui.Signal[string]) {
	c := ui.Current()
	t := c.Theme()
	insets := c.SafeArea().Get()
	topSafe, rightSafe, bottomSafe, leftSafe := insets.Top, insets.Right, insets.Bottom, insets.Left
	s.renderMobileSwipeBackContainer("mb-pal-root", tok, func() {
		s.PaletteOpen = false
		openSig.Set(false)
		s.Invalidate()
	}, func() {
		// Sticky Full-Screen Header: Search box + Cancel + Scope selector row
		ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(3), t.Space(4)+leftSafe), style.Gap(t.Space(2)), style.Background(tok.Surface)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
				ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Padding(t.Space(2), t.Space(3)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
					ui.Icon(lucide.Search()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.Accent))
					inp := ui.TextInputBase(qSig)
					inp.Placeholder("搜索实验、试剂或快捷命令…").Style(style.Grow(1), style.MinWidth(0), style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text))
					inp.AutoFocus()
				})
				components.Button("取消", components.ButtonGhost).Style(style.Shrink(0)).OnClick(func() {
					s.PaletteOpen = false
					openSig.Set(false)
					s.Invalidate()
				})
			})

			modeTrack := ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Padding(t.Space(1)/2), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(t.Space(1)))
			theme.ApplyRecessedWell(modeTrack, tok)
			modeTrack.Children(func() {
				for _, m := range []struct{ key, lbl string }{
					{"", "全部"},
					{"files", "文件与储藏室"},
					{"commands", "命令"},
				} {
					m := m
					chip := ui.ButtonBase().Key("mb-pal-mode-"+m.key).Label(m.lbl).
						Style(
							style.Grow(1),
							style.Basis(0),
							style.Padding(t.Space(1), t.Space(2)),
							style.Radius(tok.InnerControlRadius(tok.Spacing4/2)),
							style.BorderWidth(1),
							style.Background(func() style.Color {
								if modeSig.Get() == m.key {
									return tok.Surface
								}
								return style.Transparent
							}),
							style.BorderColor(func() style.Color {
								if modeSig.Get() == m.key {
									return tok.BorderSubtle
								}
								return style.Transparent
							}),
							style.Align(style.Center),
							style.Justify(style.Center),
						).
						OnClick(func() {
							s.PaletteMode = m.key
							modeSig.Set(m.key)
							s.PaletteCursor = 0
						})
					chip.Children(func() {
						ui.Text(m.lbl).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.TextColor(func() style.Color {
								if modeSig.Get() == m.key {
									return tok.Accent
								}
								return tok.TextMuted
							}),
							style.When(func() bool { return modeSig.Get() == m.key }, style.FontWeight(style.Bold)),
							style.SingleLine(true),
						)
					})
				}
			})
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

		ui.Dynamic(func() {
			s.PaletteQuery = qSig.Get()
			s.PaletteMode = modeSig.Get()
			entries := s.buildPaletteEntries()

			if len(entries) == 0 {
				ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Padding(t.Space(4), t.Space(4)+rightSafe, t.Space(6)+bottomSafe, t.Space(4)+leftSafe)).
					Children(func() {
						kit.EmptyStateCard(tok, kit.EmptyStateProps{
							Icon:        lucide.Search(),
							Title:       "未找到匹配实验、试剂或命令",
							Hint:        "尝试输入实验名称、试剂位置或清空搜索词。",
							ActionLabel: "清空搜索",
							OnAction: func() {
								s.PaletteQuery = ""
								qSig.Set("")
								s.PaletteCursor = 0
							},
						})
					})
				return
			}

			ui.ScrollView().Key("mb-pal-scroll").Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(2), t.Space(4)+rightSafe, t.Space(8)+bottomSafe, t.Space(4)+leftSafe), style.Gap(t.Space(1))).Children(func() {
					var lastKind paletteEntryKind = 255
					for _, entry := range entries {
						entry := entry
						if entry.kind != lastKind {
							lastKind = entry.kind
							ui.Text(paletteGroupLabel(entry.kind)).
								Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.Padding(t.Space(2), t.Space(1), t.Space(1), t.Space(1)))
						}
						rowBtn := ui.ButtonBase().Key("mb-pal-"+entry.key).Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)), style.Padding(t.Space(2), t.Space(3)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Justify(style.Start)).Label(entry.title).
							OnClick(func() {
								s.executePaletteEntry(entry, false)
								openSig.Set(false)
							})
						theme.ApplyTactilePress(rowBtn)
						rowBtn.Children(func() {
							ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(3))).Children(func() {
								kit.IconBox(tok, paletteEntryIcon(entry), tok.Accent)
								ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
									ui.Text(entry.title).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
									if entry.subtitle != "" {
										ui.Text(entry.subtitle).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
									}
								})
							})
						})
					}
				})
			})
		})
	})
}

func pantryQuickStatusBadge(st string) (string, components.BadgeVariant) {
	switch st {
	case "expired":
		return "已过期", components.BadgeDanger
	case "near_expiry":
		return "临期", components.BadgeWarning
	case "exhausted":
		return "已用尽", components.BadgeNeutral
	case "opened":
		return "已开封", components.BadgeAccent
	default:
		return "未开封", components.BadgeSuccess
	}
}

func paletteGroupLabel(k paletteEntryKind) string {
	switch k {
	case paletteExperiment:
		return "实验 (.asterml)"
	case palettePantry:
		return "储藏室试剂"
	default:
		return "快捷命令"
	}
}

func paletteEntryIcon(e paletteEntry) *ui.SVG {
	switch e.kind {
	case paletteExperiment:
		if e.exp != nil {
			return stageIcon(e.exp.Stage)
		}
		return lucide.FlaskConical()
	case palettePantry:
		return lucide.Package()
	default:
		return lucide.Command()
	}
}

func (s *Shell) executePaletteEntry(entry paletteEntry, split bool) {
	s.PaletteOpen = false
	switch entry.kind {
	case paletteExperiment:
		if entry.exp != nil {
			if split {
				s.openExperimentInSplit(*entry.exp)
			} else {
				s.openExperiment(*entry.exp)
			}
		}
	case palettePantry:
		if s.OnLocatePantry != nil && entry.pantryID != "" {
			s.OnLocatePantry(entry.pantryID)
			s.Invalidate()
			return
		}
		s.OpenPantryTab()
	case paletteAction:
		if entry.runAct != nil {
			entry.runAct()
		}
	}
	s.Invalidate()
}

func (s *Shell) buildPaletteEntries() []paletteEntry {
	q := strings.ToLower(strings.TrimSpace(s.PaletteQuery))
	var out []paletteEntry
	includeFiles := s.PaletteMode != "commands"
	includeCommands := s.PaletteMode != "files"

	if includeFiles {
		// 1. Experiments
		for _, exp := range s.resolvedExperiments() {
			exp := exp
			sub := fmt.Sprintf("%s · %s", firstNonEmptyStr(exp.Date, s.resolvedToday().Format("2006-01-02")), StageLabel(exp.Stage))
			if exp.Summary != "" {
				sub += " · " + exp.Summary
			}
			if q != "" && !strings.Contains(strings.ToLower(exp.Title+" "+sub), q) {
				continue
			}
			out = append(out, paletteEntry{
				kind:     paletteExperiment,
				key:      "exp-" + exp.ID,
				title:    exp.Title,
				subtitle: sub,
				exp:      &exp,
			})
		}

		// 2. Pantry reagents & biosamples
		for _, p := range s.PantryItems {
			stLabel, _ := pantryQuickStatusBadge(p.Status)
			sub := fmt.Sprintf("%s · %s", p.Location, stLabel)
			if p.ExpiresOn != "" {
				sub += " · 效期 " + p.ExpiresOn
			}
			if q != "" && !strings.Contains(strings.ToLower(p.Name+" "+sub+" "+p.LotNumber), q) {
				continue
			}
			out = append(out, paletteEntry{
				kind:     palettePantry,
				key:      "pan-" + p.ID,
				title:    p.Name,
				subtitle: sub,
				pantryID: p.ID,
			})
		}
	}

	if !includeCommands {
		return out
	}

	// 3. Host context actions + Built-in workspace commands
	var actions []paletteEntry
	for _, cmd := range s.PaletteCommands {
		cmd := cmd
		actions = append(actions, paletteEntry{
			kind:     paletteAction,
			key:      "host-" + cmd.ID,
			title:    cmd.Title,
			subtitle: cmd.Subtitle,
			shortcut: cmd.Shortcut,
			runAct:   cmd.OnRun,
		})
	}
	actions = append(actions,
		paletteEntry{
			kind: paletteAction, key: "cmd-new", title: "新建实验",
			subtitle: "在当前项目与日期新建 .asterml 实验文档", shortcut: s.HotkeyDisplay("vault.new_exp"),
			runAct: func() { s.triggerCreateForDate(s.ensureSelectedDate()) },
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-apply-template", title: "从模板新建 / 套用模板…",
			subtitle: "选择 templates/ 文件夹中的任意实验模板新建文档",
			runAct: func() {
				if s.OnOpenTemplatePicker != nil {
					s.OnOpenTemplatePicker(s.ensureSelectedDate())
				}
			},
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-vault-launcher", title: "切换 / 管理本地实验库 (Vault)…",
			subtitle: "新建实验库、切换已有文件夹或管理最近打开的实验库",
			runAct:   func() { s.openVaultLauncher() },
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-global-search", title: "Vault 全局全文搜索",
			subtitle: "跨所有 .asterml 实验步骤、配方、试剂编号与笔记全文检索", shortcut: s.HotkeyDisplay("nav.global_search"),
			runAct: func() {
				s.GlobalSearchOpen = true
				s.refreshGlobalSearch()
			},
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-drawer-outline", title: "打开 / 收起右侧步骤大纲与速算抽屉",
			subtitle: "查看当前实验步骤大纲或使用稀释/摩尔速算器", shortcut: s.HotkeyDisplay("nav.right_drawer"),
			runAct: func() { s.ToggleRightDrawer() },
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-split", title: "向右分屏打开当前标签页",
			subtitle: "并排对照两份实验、同一实验的不同区域或储藏室", shortcut: s.HotkeyDisplay("pane.split_right"),
			runAct: func() { s.ToggleSplit() },
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-cal", title: "切换到实验日程",
			subtitle: "查看月/周实验安排与排期", shortcut: s.HotkeyDisplay("nav.calendar"),
			runAct: func() { s.OpenCalendarTab() },
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-pantry", title: "打开储藏室",
			subtitle: "管理冰箱货架、冻存盒孔位与试剂库存",
			runAct:   func() { s.OpenPantryTab() },
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-preset-paper", title: "切换配色：纯净白纸 (默认)",
			subtitle: "100% 纯净白纸底搭配无边框冷灰层次与克制主色",
			runAct:   func() { s.ThemePreset = theme.PresetPaper; s.notifySettingsChanged(); s.Invalidate() },
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-preset-zinc", title: "切换配色：冷银极简 (Cool Zinc)",
			subtitle: "无彩色中性冷灰底配纯白卡片，干净克制",
			runAct:   func() { s.ThemePreset = theme.PresetZinc; s.notifySettingsChanged(); s.Invalidate() },
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-preset-warm", title: "切换配色：经典暖润实验纸 (Warm Paper)",
			subtitle: "保留原始温润米白护眼纸面 (#f7f6f3)",
			runAct:   func() { s.ThemePreset = theme.PresetWarm; s.notifySettingsChanged(); s.Invalidate() },
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-toggle-glass", title: "切换 Liquid Glass 液态玻璃材质",
			subtitle: "在 MyGo 折射液态玻璃与经典平铺磨砂之间实时切换",
			runAct:   func() { s.LiquidGlass = !s.LiquidGlass; s.notifySettingsChanged(); s.Invalidate() },
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-check-update", title: "检查软件更新",
			subtitle: "查询 AsterLab 最新发布版本并下载更新",
			runAct: func() {
				s.SettingsView.Category = "about"
				s.VaultSettingsOpen = true
				if s.OnCheckUpdate != nil {
					s.OnCheckUpdate()
				}
			},
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-feedback-diag", title: "反馈问题 / 导出脱敏诊断包",
			subtitle: "收集脱敏运行日志、异常快照并在 GitHub 快速提交反馈",
			runAct: func() {
				s.FeedbackOpen = true
			},
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-welcome-guide", title: "打开首次使用引导 / 示范实验库",
			subtitle: "创建 CCK-8 示范实验与预置试剂，快速熟悉 AsterLab 结构",
			runAct: func() {
				s.WelcomeOpen = true
			},
		},
	)
	for _, b := range actions {
		if q != "" && !strings.Contains(strings.ToLower(b.title+" "+b.subtitle), q) {
			continue
		}
		out = append(out, b)
	}
	return out
}
