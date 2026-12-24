package shell

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
)

type paletteEntryKind uint8

const (
	paletteExperiment paletteEntryKind = iota
	paletteTemplate
	paletteCage
	palettePantry
	paletteAction
)

type paletteEntry struct {
	kind     paletteEntryKind
	key      string
	title    string
	subtitle string
	keywords string
	shortcut string
	icon     *ui.SVG
	tplPath  string
	cageID   string
	pantryID string
	exp      *ExperimentItem
	runAct   func()
}

func (e paletteEntry) toCommandItem() command.Item {
	kw := e.subtitle
	if e.keywords != "" {
		kw = strings.TrimSpace(kw + " " + e.keywords)
	}
	return command.Item{
		ID:       e.key,
		Title:    e.title,
		Detail:   e.subtitle,
		Keywords: kw,
	}
}

type paletteListRow struct {
	isHeader bool
	header   string
	entry    paletteEntry
	entryIdx int
	key      string
}

func buildPaletteListRows(entries []paletteEntry) []paletteListRow {
	rows := make([]paletteListRow, 0, len(entries)+3)
	var lastKind paletteEntryKind = 255
	for i, entry := range entries {
		if entry.kind != lastKind {
			lastKind = entry.kind
			rows = append(rows, paletteListRow{
				isHeader: true,
				header:   paletteGroupLabel(entry.kind),
				key:      fmt.Sprintf("hdr-%d", entry.kind),
			})
		}
		rows = append(rows, paletteListRow{
			entry:    entry,
			entryIdx: i,
			key:      entry.key,
		})
	}
	return rows
}

func paletteRowIndexForCursor(rows []paletteListRow, cursor int) int {
	for i, r := range rows {
		if !r.isHeader && r.entryIdx == cursor {
			return i
		}
	}
	return -1
}

func (s *Shell) renderCommandPalette() {
	c := ui.Current()
	tok := peekTokens(c)
	openSig := s.signalPool().Bool("palette-open", &s.PaletteOpen)
	qSig := s.signalPool().String("palette-query", &s.PaletteQuery)
	modeSig := s.signalPool().String("palette-mode", &s.PaletteMode)
	cursorSig := ui.NewSignal(s.PaletteCursor)
	tplRefreshSig := ui.NewSignal(0)
	initKey := ""
	if initEntries := s.buildPaletteEntries(); len(initEntries) > 0 {
		cur := s.PaletteCursor
		if cur < 0 || cur >= len(initEntries) {
			cur = 0
		}
		initKey = initEntries[cur].key
	}
	chosenKeySig := ui.NewSignal(initKey)
	shownRowsMemo := ui.NewMemoFunc(func() []paletteListRow {
		_ = tplRefreshSig.Get()
		s.PaletteQuery = qSig.Get()
		s.PaletteMode = modeSig.Get()
		_, rows := s.buildPaletteEntriesAndRows()
		return rows
	}, nil)
	var palList *ui.ListElement[paletteListRow, string]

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

	syncSelection := func(entries []paletteEntry, rows []paletteListRow, scroll bool) {
		if len(entries) == 0 {
			s.PaletteCursor = 0
			cursorSig.Set(0)
			chosenKeySig.Set("")
			return
		}
		cur := clampCursor(len(entries))
		cursorSig.Set(cur)
		chosenKeySig.Set(entries[cur].key)
		if scroll && palList != nil {
			if rIdx := paletteRowIndexForCursor(rows, cur); rIdx >= 0 {
				palList.ScrollTo(rIdx, 0)
			}
		}
	}

	stepCursor := func(delta int) {
		entries, rows := s.buildPaletteEntriesAndRows()
		if len(entries) == 0 {
			return
		}
		n := len(entries)
		next := (s.PaletteCursor + delta) % n
		if next < 0 {
			next += n
		}
		s.PaletteCursor = next
		syncSelection(entries, rows, true)
	}

	if s.PeekMobileLayout() {
		if !s.PaletteOpen {
			return
		}
		ui.Overlay(func() {
			s.renderMobileCommandPalettePage(tok, openSig, qSig, modeSig)
		})
		return
	}

	sz := c.Size().Peek()
	panelW := float32(tok.Spacing48) * 13
	if sz.Width > 0 && sz.Width-48 < panelW {
		panelW = max(float32(320), sz.Width-48)
	}
	panelH := float32(tok.Spacing48) * 11.5
	if sz.Height > 0 && sz.Height-48 < panelH {
		panelH = max(float32(320), sz.Height-48)
	}

	ui.Box().Key("command-palette-dlg").Children(func() {
		components.Dialog(openSig, func(panel ui.Element) {
			panel.Label("命令面板").Style(
				style.Width(panelW),
				style.MaxWidth(panelW),
				style.Padding(float32(tok.Spacing16)),
				style.Gap(float32(tok.Spacing8)),
				style.MaxHeight(panelH),
				theme.LiquidDialogTransition(),
			)
			kit.ApplyElevation(panel, tok, kit.ElevationModal)
			panel.OnShortcut(0, ui.KeyDown, func() { stepCursor(1) })
			panel.OnShortcut(0, ui.KeyUp, func() { stepCursor(-1) })
			panel.OnShortcut(0, ui.KeyPageDown, func() { stepCursor(8) })
			panel.OnShortcut(0, ui.KeyPageUp, func() { stepCursor(-8) })
			syncPaletteSignals := func() {
				openSig.Set(s.PaletteOpen)
				if s.PaletteOpen {
					modeSig.Set(s.PaletteMode)
					qSig.Set(s.PaletteQuery)
					cursorSig.Set(s.PaletteCursor)
				}
			}
			panel.OnShortcut(0, ui.KeyEnter, func() {
				entries := s.buildPaletteEntries()
				if len(entries) == 0 {
					return
				}
				chosen := entries[clampCursor(len(entries))]
				s.executePaletteEntry(chosen, false)
				syncPaletteSignals()
			})
			panel.OnShortcut(ui.Cmd, ui.KeyEnter, func() {
				entries := s.buildPaletteEntries()
				if len(entries) == 0 {
					return
				}
				chosen := entries[clampCursor(len(entries))]
				s.executePaletteEntry(chosen, true)
				syncPaletteSignals()
			})
			panel.OnShortcut(ui.Cmd|ui.Shift, ui.KeyF, func() {
				s.PaletteOpen = false
				openSig.Set(false)
				s.GlobalSearchOpen = true
				s.refreshGlobalSearch()
				s.Invalidate()
			})

			var inp *ui.TextInputElement
			panel.Children(func() {
				searchWell := ui.Row().Style(
					style.Width(style.Fill),
					style.MinHeight(float32(tok.InputHeight)+float32(tok.Spacing4)),
					style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
					style.Radius(float32(tok.ControlRadius)),
					style.Align(style.Center),
					style.Gap(float32(tok.Spacing8)),
				)
				theme.ApplyRecessedWell(searchWell, tok)
				searchWell.Children(func() {
					ui.Icon(lucide.Search()).Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.TextColor(tok.TextMuted), style.NoShrink(true))
					ph := "搜索实验、试剂、笼卡或命令…"
					if s.PaletteMode == "files" {
						ph = "快速切换：搜索实验文档、笼卡或储藏室试剂…"
					} else if s.PaletteMode == "commands" {
						ph = "输入操作名称（如 插入模板、新建、冻存盒、导出、切库）…"
					} else if s.PaletteMode == "templates" {
						ph = "搜索 " + s.effectiveTemplateFolder() + "/ 中的任意模板并插入当前实验…"
					}
					inp = ui.TextInputBase(qSig)
					inp.Label("命令面板").Role(ui.RoleComboBox)
					inp.AutoComplete(ui.AutoCompleteList).HasPopup(ui.PopupListBox)
					inp.Placeholder(ph).Style(style.Width(style.Fill), style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.PlaceholderColor(tok.TextPlaceholder), style.Padding(float32(tok.Spacing4)*0.5, 0), style.Grow(1), style.MinWidth(0))
					// UI-15: Handle Enter / Up / Down / PageUp / PageDown directly on the focused TextInput
					inp.OnTextKey(func(k ui.TextKey) bool {
						entries := s.buildPaletteEntries()
						if len(entries) == 0 {
							return false
						}
						switch k.Key {
						case ui.KeyDown:
							stepCursor(1)
							return true
						case ui.KeyUp:
							stepCursor(-1)
							return true
						case ui.KeyPageDown:
							stepCursor(8)
							return true
						case ui.KeyPageUp:
							stepCursor(-8)
							return true
						case ui.KeyEnter:
							chosen := entries[clampCursor(len(entries))]
							s.executePaletteEntry(chosen, k.Mods&ui.Cmd != 0)
							syncPaletteSignals()
							return true
						}
						return false
					})
					inp.AutoFocus()
				})

				// Compact borderless mode switcher track (Obsidian Ctrl+O vs Ctrl+P separation — UI-14)
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
					modeTrack := ui.Row().Style(style.Align(style.Center), style.Padding(float32(tok.Spacing4)*0.5), style.Radius(float32(tok.ControlRadius)), style.BorderWidth(0), style.Gap(2), style.NoShrink(true))
					theme.ApplyRecessedWell(modeTrack, tok)
					modeTrack.Children(func() {
						pillShadow := style.Shadow(style.BoxShadow{Y: 1, Blur: 2, Color: tok.ShadowAmbient})
						if tok.Dark {
							pillShadow = style.Shadow(
								style.BoxShadow{Y: 1, Color: tok.SpecularRimTop, Inset: true},
								style.BoxShadow{Y: 1, Blur: 2, Color: tok.ShadowAmbient},
							)
						}
						for _, m := range []struct{ key, lbl string }{
							{"", "全部"},
							{"files", "文件/储藏室"},
							{"templates", "模板"},
							{"commands", "命令"},
						} {
							m := m
							isSel := func() bool { return modeSig.Get() == m.key }
							chip := ui.ButtonBase().Key("pal-mode-"+m.key).Label(m.lbl).
								Style(
									style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
									style.Radius(tok.InnerControlRadius(tok.Spacing4/2)),
									style.BorderWidth(0),
									style.Background(style.Transparent),
									style.When(func() bool { return !isSel() }, style.Hover(style.Background(tok.GhostHover))),
									ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
									style.NoShrink(true),
								).OnClick(func() {
								s.PaletteMode = m.key
								modeSig.Set(m.key)
								s.PaletteCursor = 0
								cursorSig.Set(0)
							})
							theme.ApplyTactilePress(chip)
							chip.Children(func() {
								ui.Box().IgnoreInput(true).Style(
									style.Position(style.Absolute),
									style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
								).Children(func() {
									ui.Show(isSel, func() {
										ui.Box().IgnoreInput(true).Style(
											style.Position(style.Absolute),
											style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
											style.Radius(tok.InnerControlRadius(tok.Spacing4/2)),
											style.Background(tok.Surface),
											style.BorderWidth(0),
											pillShadow,
											theme.SharedPillTransition("pal-mode-pill"),
										)
									})
								})
								ui.Text(m.lbl).Style(
									style.FontSize(float32(tok.TextMeta)),
									style.TextColor(func() style.Color {
										if isSel() {
											return tok.Text
										}
										return tok.TextMuted
									}),
									style.When(isSel, style.FontWeight(style.Medium)),
									style.SingleLine(true),
								)
							})
						}
					})
				})

				ui.Divider()

				// Sync selection whenever query or mode changes
				ui.Watch(func() string { return qSig.Get() + "\x00" + modeSig.Get() }, func(_, _ string) {
					rows := shownRowsMemo.Get()
					var entries []paletteEntry
					for _, r := range rows {
						if !r.isHeader {
							entries = append(entries, r.entry)
						}
					}
					syncSelection(entries, rows, false)
				})

				ui.Show(func() bool { return len(shownRowsMemo.Get()) == 0 }, func() {
					if modeSig.Get() == "templates" && strings.TrimSpace(qSig.Get()) == "" {
						actionLbl := ""
						var onAct func()
						if s.OnSeedDefaultTemplates != nil {
							actionLbl = "导入常用实验模板"
							onAct = func() {
								s.OnSeedDefaultTemplates()
								tplRefreshSig.Set(tplRefreshSig.Get() + 1)
								s.Invalidate()
							}
						}
						kit.EmptyStateCard(tok, kit.EmptyStateProps{
							Icon:        lucide.FileCode(),
							Title:       "模板文件夹暂无模板",
							Hint:        "将任意 .asterml 放入 " + s.effectiveTemplateFolder() + "/ 即可作为模板插入当前实验。",
							ActionLabel: actionLbl,
							OnAction:    onAct,
						})
						return
					}
					emptyTitle := "未找到匹配实验、试剂或命令"
					emptyHint := "尝试输入实验名称、试剂位置或直接清空搜索。"
					if modeSig.Get() == "templates" {
						emptyTitle = "未找到匹配模板"
						emptyHint = "尝试其他关键词或清空搜索。"
					}
					kit.EmptyStateCard(tok, kit.EmptyStateProps{
						Icon:        lucide.Search(),
						Title:       emptyTitle,
						Hint:        emptyHint,
						ActionLabel: "清空搜索",
						Shortcuts:   []string{"Ctrl", "K"},
						OnAction: func() {
							s.PaletteQuery = ""
							qSig.Set("")
							s.PaletteCursor = 0
							cursorSig.Set(0)
						},
					})
				})

				rowH := float32(tok.Spacing32) + float32(tok.Spacing4)
				listMaxH := rowH * 9.0
				ui.Show(func() bool { return len(shownRowsMemo.Get()) > 0 }, func() {
					palList = ui.List(shownRowsMemo, func(r paletteListRow) string { return r.key }, func(r paletteListRow, row ui.ListRow) {
						if r.isHeader {
							row.Element().Disabled(true).Style(
								style.Width(style.Fill),
								style.Padding(float32(tok.Spacing8), float32(tok.Spacing8), float32(tok.Spacing4), float32(tok.Spacing8)),
								style.Align(style.Start),
								style.Justify(style.Center),
							)
							ui.Text(r.header).Style(
								style.FontSize(float32(tok.TextMeta)),
								style.FontWeight(style.Medium),
								style.TextColor(tok.TextMuted),
								style.SingleLine(true),
							)
							return
						}

						entry := r.entry
						row.Element().OnClick(func() {
							s.executePaletteEntry(entry, false)
							syncPaletteSignals()
						})
						if entry.subtitle != "" {
							row.Element().Description(entry.subtitle)
						}
						ui.Effect(func() {
							if row.Selected() && inp != nil {
								inp.ActiveDescendant(row.Element())
							}
						})
						row.Element().Style(
							style.Width(style.Fill),
							style.Direction(style.Horizontal),
							style.Align(style.Center),
							style.Gap(float32(tok.Spacing8)),
							style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
							style.Radius(tok.InnerDialogRadius(tok.Spacing8)),
							style.Background(func() style.Color {
								if row.Selected() {
									return tok.SelectedRow
								}
								return style.Transparent
							}),
							style.When(func() bool { return !row.Selected() }, style.Hover(style.Background(tok.GhostHover))),
							style.Checked(style.Background(tok.SelectedRow), style.TextColor(tok.Text)),
							ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
						)

						ui.Box().Style(
							style.Width(float32(tok.IconBoxSize)),
							style.Height(float32(tok.IconBoxSize)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(func() style.Color {
								if row.Selected() {
									return tok.InfoBg
								}
								return tok.Elevated
							}),
							style.BorderWidth(1),
							style.BorderColor(func() style.Color {
								if row.Selected() {
									return tok.InfoText.Alpha(0.28)
								}
								return tok.BorderSubtle
							}),
							style.Align(style.Center),
							style.Justify(style.Center),
							style.NoShrink(true),
						).Children(func() {
							ui.Icon(paletteEntryIcon(entry)).Style(
								style.Width(float32(tok.IconSm)),
								style.Height(float32(tok.IconSm)),
								style.TextColor(func() style.Color {
									if row.Selected() {
										return tok.InfoText
									}
									return tok.TextMuted
								}),
							)
						})
						ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
							ui.Text(entry.title).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
							if entry.subtitle != "" {
								ui.Text(entry.subtitle).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
							}
						})
						if entry.shortcut != "" {
							renderPaletteShortcutKeycaps(tok, entry.shortcut)
						}
						if entry.kind == paletteExperiment && entry.exp != nil {
							components.IconButton(lucide.Columns2(), "在分屏中打开", components.ButtonGhost).OnClick(func() {
								s.executePaletteEntry(entry, true)
								openSig.Set(false)
							})
						}
					}).
						Select(chosenKeySig).
						RowHeight(rowH).
						RowLabel(func(r paletteListRow) string {
							if r.isHeader {
								return r.header
							}
							return r.entry.title
						})
					palList.KeepFocus()
					palList.Label("命令面板").Style(style.Width(style.Fill), style.Height(listMaxH), style.MinHeight(0), style.Padding(0))
					if inp != nil {
						inp.Controls(palList.Element)
					}
				})
			})
		})
	})
}

func renderPaletteShortcutKeycaps(tok theme.Tokens, chord string) {
	chord = formatHotkeySpecDisplay(chord)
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
	t := peekTheme(c)
	insets := c.SafeArea().Peek()
	topSafe, rightSafe, bottomSafe, leftSafe := insets.Top, insets.Right, insets.Bottom, insets.Left
	s.renderMobileSwipeBackContainer("mb-pal-root", tok, func() {
		s.PaletteOpen = false
		openSig.Set(false)
		s.Invalidate()
	}, func() {
		// Sticky Full-Screen Header: Search box + Cancel + Scope selector row
		ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(3), t.Space(4)+leftSafe), style.Gap(t.Space(2)), style.Background(tok.Surface)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
				searchWell := ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Padding(t.Space(2), t.Space(3)), style.Radius(float32(tok.ControlRadius)), style.BorderWidth(0), style.Align(style.Center), style.Gap(t.Space(2)))
				theme.ApplyRecessedWell(searchWell, tok)
				searchWell.Children(func() {
					ui.Icon(lucide.Search()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.TextMuted))
					inp := ui.TextInputBase(qSig)
					mbPH := "搜索实验、试剂、笼卡或快捷命令…"
					if modeSig.Get() == "templates" {
						mbPH = "搜索 " + s.effectiveTemplateFolder() + "/ 中的模板…"
					}
					inp.Placeholder(mbPH).Style(style.Grow(1), style.MinWidth(0), style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.PlaceholderColor(tok.TextPlaceholder))
					inp.AutoFocus()
				})
				components.Button("取消", components.ButtonGhost).Style(style.Shrink(0)).OnClick(func() {
					s.PaletteOpen = false
					openSig.Set(false)
					s.Invalidate()
				})
			})

			modeTrack := ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Padding(t.Space(1)/2), style.Radius(float32(tok.ControlRadius)), style.BorderWidth(0), style.Gap(t.Space(1)))
			theme.ApplyRecessedWell(modeTrack, tok)
			modeTrack.Children(func() {
				pillShadow := style.Shadow(style.BoxShadow{Y: 1, Blur: 2, Color: tok.ShadowAmbient})
				if tok.Dark {
					pillShadow = style.Shadow(
						style.BoxShadow{Y: 1, Color: tok.SpecularRimTop, Inset: true},
						style.BoxShadow{Y: 1, Blur: 2, Color: tok.ShadowAmbient},
					)
				}
				for _, m := range []struct{ key, lbl string }{
					{"", "全部"},
					{"files", "文件/储藏室"},
					{"templates", "模板"},
					{"commands", "命令"},
				} {
					m := m
					isSel := func() bool { return modeSig.Get() == m.key }
					chip := ui.ButtonBase().Key("mb-pal-mode-"+m.key).Label(m.lbl).
						Style(
							style.Grow(1),
							style.Basis(0),
							style.Padding(t.Space(1), t.Space(2)),
							style.Radius(tok.InnerControlRadius(tok.Spacing4/2)),
							style.BorderWidth(0),
							style.Background(style.Transparent),
							style.When(func() bool { return !isSel() }, style.Hover(style.Background(tok.GhostHover))),
							ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
							style.Align(style.Center),
							style.Justify(style.Center),
						).
						OnClick(func() {
							s.PaletteMode = m.key
							modeSig.Set(m.key)
							s.PaletteCursor = 0
						})
					theme.ApplyTactilePress(chip)
					chip.Children(func() {
						ui.Box().IgnoreInput(true).Style(
							style.Position(style.Absolute),
							style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
						).Children(func() {
							ui.Show(isSel, func() {
								ui.Box().IgnoreInput(true).Style(
									style.Position(style.Absolute),
									style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
									style.Radius(tok.InnerControlRadius(tok.Spacing4/2)),
									style.Background(tok.Surface),
									style.BorderWidth(0),
									pillShadow,
									theme.SharedPillTransition("mb-pal-mode-pill"),
								)
							})
						})
						ui.Text(m.lbl).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.TextColor(func() style.Color {
								if isSel() {
									return tok.Text
								}
								return tok.TextMuted
							}),
							style.When(isSel, style.FontWeight(style.Medium)),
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
						if modeSig.Get() == "templates" && strings.TrimSpace(qSig.Get()) == "" {
							actionLbl := ""
							var onAct func()
							if s.OnSeedDefaultTemplates != nil {
								actionLbl = "导入常用实验模板"
								onAct = func() {
									s.OnSeedDefaultTemplates()
									s.Invalidate()
								}
							}
							kit.EmptyStateCard(tok, kit.EmptyStateProps{
								Icon:        lucide.FileCode(),
								Title:       "模板文件夹暂无模板",
								Hint:        "将任意 .asterml 放入 " + s.effectiveTemplateFolder() + "/ 即可作为模板。",
								ActionLabel: actionLbl,
								OnAction:    onAct,
							})
							return
						}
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

			ui.ScrollView().Key("mb-pal-scroll").Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(2), t.Space(4)+rightSafe, max(float32(112), s.MobileBottomReserve()+float32(tok.Spacing48))+bottomSafe, t.Space(4)+leftSafe), style.Gap(t.Space(1))).Children(func() {
					var lastKind paletteEntryKind = 255
					for _, entry := range entries {
						entry := entry
						if entry.kind != lastKind {
							lastKind = entry.kind
							ui.Text(paletteGroupLabel(entry.kind)).
								Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted), style.Padding(t.Space(2), t.Space(1), t.Space(1), t.Space(1)))
						}
						rowBtn := ui.ButtonBase().Key("mb-pal-"+entry.key).Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)), style.Padding(t.Space(2), t.Space(3)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Surface), style.BorderWidth(0), style.Hover(style.Background(tok.GhostHover)), ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}), style.Justify(style.Start)).Label(entry.title).
							OnClick(func() {
								s.executePaletteEntry(entry, false)
								openSig.Set(s.PaletteOpen)
								if s.PaletteOpen {
									modeSig.Set(s.PaletteMode)
									qSig.Set(s.PaletteQuery)
								}
							})
						theme.ApplyTactilePress(rowBtn)
						rowBtn.Children(func() {
							ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(3))).Children(func() {
								ui.Box().Style(
									style.Width(float32(tok.IconBoxSize)),
									style.Height(float32(tok.IconBoxSize)),
									style.Radius(float32(tok.ControlRadius)),
									style.Background(tok.Elevated),
									style.BorderWidth(1),
									style.BorderColor(tok.BorderSubtle),
									style.Align(style.Center),
									style.Justify(style.Center),
									style.NoShrink(true),
								).Children(func() {
									ui.Icon(paletteEntryIcon(entry)).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
								})
								ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
									ui.Text(entry.title).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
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
	case paletteTemplate:
		return "实验模板"
	case paletteCage:
		return "动物房笼卡"
	case palettePantry:
		return "储藏室试剂"
	default:
		return "快捷命令"
	}
}

func paletteEntryIcon(e paletteEntry) *ui.SVG {
	if e.icon != nil {
		return e.icon
	}
	switch e.kind {
	case paletteExperiment:
		if e.exp != nil {
			return stageIcon(e.exp.Stage)
		}
		return lucide.FlaskConical()
	case paletteTemplate:
		return lucide.FileText()
	case paletteCage:
		return lucide.PawPrint()
	case palettePantry:
		return lucide.Package()
	default:
		return lucide.Terminal()
	}
}

func hostCommandIcon(cmd PaletteCommand) *ui.SVG {
	hay := strings.ToLower(cmd.ID + " " + cmd.Title)
	switch {
	case strings.Contains(hay, "pdf") || strings.Contains(hay, "导出"):
		return lucide.FileCode()
	case strings.Contains(hay, "new") || strings.Contains(hay, "新建"):
		return lucide.FilePlus()
	case strings.Contains(hay, "search") || strings.Contains(hay, "搜"):
		return lucide.Search()
	case strings.Contains(hay, "timer") || strings.Contains(hay, "计时"):
		return lucide.Timer()
	case strings.Contains(hay, "plate") || strings.Contains(hay, "孔板"):
		return lucide.Grid2x2()
	case strings.Contains(hay, "calc") || strings.Contains(hay, "配液"):
		return lucide.Calculator()
	case strings.Contains(hay, "split") || strings.Contains(hay, "分屏"):
		return lucide.Columns2()
	case strings.Contains(hay, "cal") || strings.Contains(hay, "日程"):
		return lucide.Calendar()
	case strings.Contains(hay, "set") || strings.Contains(hay, "设置"):
		return lucide.Settings()
	default:
		return lucide.Terminal()
	}
}

func (s *Shell) executePaletteEntry(entry paletteEntry, split bool) {
	switch entry.kind {
	case paletteExperiment:
		s.PaletteOpen = false
		if entry.exp != nil {
			if split {
				s.openExperimentInSplit(*entry.exp)
			} else {
				s.openExperiment(*entry.exp)
			}
		}
	case paletteTemplate:
		s.PaletteOpen = false
		if s.OnInsertTemplate != nil && entry.tplPath != "" {
			s.OnInsertTemplate(entry.tplPath)
		}
	case paletteCage:
		s.PaletteOpen = false
		if s.OnOpenVivariumCage != nil && entry.cageID != "" {
			s.OnOpenVivariumCage(entry.cageID)
			s.Invalidate()
			return
		}
		s.OpenWorkbench("pantry", "vivarium")
	case palettePantry:
		s.PaletteOpen = false
		if s.OnLocatePantry != nil && entry.pantryID != "" {
			s.OnLocatePantry(entry.pantryID)
			s.Invalidate()
			return
		}
		s.OpenPantryTab()
	case paletteAction:
		s.PaletteOpen = false
		if entry.runAct != nil {
			entry.runAct()
		}
	}
	s.Invalidate()
}

func paletteScoreEntry(e paletteEntry, terms [][]rune) (int, bool) {
	if len(terms) == 0 {
		return 0, true
	}
	lowSub := strings.ToLower(e.subtitle)
	lowKW := strings.ToLower(e.keywords)
	total := 0
	for _, q := range terms {
		lowQ := strings.ToLower(string(q))
		a, okA := paletteFuzzyScore(e.title, q)
		b, okB := paletteFuzzyScore(e.subtitle, q)
		c, okC := 0, false
		if e.keywords != "" {
			c, okC = paletteFuzzyScore(e.keywords, q)
			if okC && strings.Contains(lowKW, lowQ) {
				c += 400
			}
		}
		if okB && strings.Contains(lowSub, lowQ) {
			b += 250
		}
		if !okA && !okB && !okC {
			return 0, false
		}
		if okA {
			a += 500
		}
		best := -1 << 30
		if okA && a > best {
			best = a
		}
		if okB && b > best {
			best = b
		}
		if okC && c > best {
			best = c
		}
		total += best
	}
	return total, true
}

func paletteFuzzyScore(text string, query []rune) (int, bool) {
	if len(query) == 0 {
		return 0, true
	}
	best, found := 0, false
	var prev rune
	pos := 0
	for _, r := range text {
		if paletteFoldEqual(r, query[0]) && paletteWordStart(prev, r, pos) {
			if score, ok := paletteFuzzyFrom(text, query, pos); ok && (!found || score > best) {
				best, found = score, true
			}
		}
		prev, pos = r, pos+1
	}
	if found {
		return best, true
	}
	return paletteFuzzyFrom(text, query, 0)
}

func paletteWordStart(prev, r rune, pos int) bool {
	return pos == 0 || (!unicode.IsLetter(prev) && !unicode.IsDigit(prev)) || (unicode.IsLower(prev) && unicode.IsUpper(r))
}

func paletteFuzzyFrom(text string, query []rune, start int) (int, bool) {
	n := utf8.RuneCountInString(text)
	score, at, last, first := -n/4, 0, -2, -1
	var prev rune
	pos := 0
	for _, r := range text {
		if pos < start {
			prev, pos = r, pos+1
			continue
		}
		if paletteFoldEqual(r, query[at]) {
			if first < 0 {
				first = pos
			}
			score += 10 - pos
			if paletteWordStart(prev, r, pos) {
				score += 24
			}
			if pos == last+1 {
				score += 14
			}
			last = pos
			at++
			if at == len(query) {
				if first == 0 && last == len(query)-1 {
					score += 2000
					if n == len(query) {
						score += 2000
					}
				}
				return score, true
			}
		}
		prev, pos = r, pos+1
	}
	return 0, false
}

func paletteFoldEqual(a, b rune) bool {
	if a == b {
		return true
	}
	if a < utf8.RuneSelf && b < utf8.RuneSelf {
		if a >= 'A' && a <= 'Z' {
			a += 'a' - 'A'
		}
		if b >= 'A' && b <= 'Z' {
			b += 'a' - 'A'
		}
		return a == b
	}
	for r := unicode.SimpleFold(a); r != a; r = unicode.SimpleFold(r) {
		if r == b {
			return true
		}
	}
	return false
}

type scoredPaletteEntry struct {
	entry paletteEntry
	score int
}

func filterAndRankPaletteEntries(items []paletteEntry, terms [][]rune) []paletteEntry {
	if len(terms) == 0 {
		return items
	}
	matched := make([]scoredPaletteEntry, 0, len(items))
	for _, it := range items {
		if sc, ok := paletteScoreEntry(it, terms); ok {
			matched = append(matched, scoredPaletteEntry{entry: it, score: sc})
		}
	}
	slices.SortStableFunc(matched, func(a, b scoredPaletteEntry) int {
		return cmp.Compare(b.score, a.score)
	})
	out := make([]paletteEntry, len(matched))
	for i, m := range matched {
		out[i] = m.entry
	}
	return out
}

type paletteBaseCacheKey struct {
	mode           string
	expCount       int
	fileCount      int
	pantryCount    int
	cageCount      int
	cmdCount       int
	templateFolder string
	firstExpKey    string
	lastExpKey     string
	firstFileRel   string
	lastFileRel    string
	firstCmdID     string
	lastCmdID      string
}

type paletteBaseCache struct {
	key         paletteBaseCacheKey
	tpls        []paletteEntry
	exps        []paletteEntry
	cages       []paletteEntry
	pantry      []paletteEntry
	actions     []paletteEntry
	lastQuery   string
	lastValid   bool
	lastEntries []paletteEntry
	lastRows    []paletteListRow
}

const maxPaletteShellCaches = 8

type paletteShellCacheSlot struct {
	sh    *Shell
	cache paletteBaseCache
}

var (
	paletteCacheMu    sync.Mutex
	paletteCacheSlots []paletteShellCacheSlot
)

func (s *Shell) paletteCacheKey() paletteBaseCacheKey {
	expCount := len(s.Experiments)
	var firstExpKey, lastExpKey string
	if expCount > 0 {
		firstExpKey = s.Experiments[0].ID + "\x00" + s.Experiments[0].Title
		lastExpKey = s.Experiments[expCount-1].ID + "\x00" + s.Experiments[expCount-1].Title
	}
	fileCount := len(s.VaultFiles)
	var firstFileRel, lastFileRel string
	if fileCount > 0 {
		firstFileRel = s.VaultFiles[0].RelPath
		lastFileRel = s.VaultFiles[fileCount-1].RelPath
	}
	cmdCount := len(s.PaletteCommands)
	var firstCmdID, lastCmdID string
	if cmdCount > 0 {
		firstCmdID = s.PaletteCommands[0].ID
		lastCmdID = s.PaletteCommands[cmdCount-1].ID
	}
	return paletteBaseCacheKey{
		mode:           s.PaletteMode,
		expCount:       expCount,
		fileCount:      fileCount,
		pantryCount:    len(s.PantryItems),
		cageCount:      len(s.PaletteCages),
		cmdCount:       cmdCount,
		templateFolder: s.effectiveTemplateFolder(),
		firstExpKey:    firstExpKey,
		lastExpKey:     lastExpKey,
		firstFileRel:   firstFileRel,
		lastFileRel:    lastFileRel,
		firstCmdID:     firstCmdID,
		lastCmdID:      lastCmdID,
	}
}

func (s *Shell) buildPaletteEntries() []paletteEntry {
	entries, _ := s.buildPaletteEntriesAndRows()
	return entries
}

func (s *Shell) buildPaletteEntriesAndRows() ([]paletteEntry, []paletteListRow) {
	rawQ := strings.TrimSpace(s.PaletteQuery)
	key := s.paletteCacheKey()

	paletteCacheMu.Lock()
	slotIdx := -1
	for i := range paletteCacheSlots {
		if paletteCacheSlots[i].sh == s {
			slotIdx = i
			break
		}
	}
	if slotIdx >= 0 {
		cached := &paletteCacheSlots[slotIdx].cache
		if cached.key == key && cached.lastValid && cached.lastQuery == rawQ {
			entries, rows := cached.lastEntries, cached.lastRows
			paletteCacheMu.Unlock()
			return entries, rows
		}
	}
	var base paletteBaseCache
	baseHit := false
	if slotIdx >= 0 && paletteCacheSlots[slotIdx].cache.key == key {
		base = paletteCacheSlots[slotIdx].cache
		baseHit = true
	}
	paletteCacheMu.Unlock()

	if !baseHit {
		base = paletteBaseCache{key: key}
		if s.PaletteMode == "templates" {
			var tpls []paletteEntry
			for _, f := range s.VaultFiles {
				if !f.IsTemplate || f.IsAsset {
					continue
				}
				title := strings.TrimSpace(f.Title)
				if title == "" {
					title = f.Name
				}
				kw := strings.TrimSpace(strings.Join([]string{f.Name, f.RelPath, f.Folder}, " "))
				tpls = append(tpls, paletteEntry{
					kind:     paletteTemplate,
					key:      "tpl-" + f.RelPath,
					title:    title,
					subtitle: f.RelPath,
					keywords: kw,
					icon:     lucide.FileText(),
					tplPath:  f.RelPath,
				})
			}
			base.tpls = tpls
		} else {
			includeFiles := s.PaletteMode != "commands"
			includeCommands := s.PaletteMode != "files"
			if includeFiles {
				// 1. Experiments (disambiguate duplicate titles in the same folder with filename)
				resolved := s.resolvedExperiments()
				dupCount := make(map[string]int, len(resolved))
				for _, exp := range resolved {
					dupKey := strings.ToLower(strings.TrimSpace(exp.Folder)) + "\x00" + strings.ToLower(strings.TrimSpace(exp.Title))
					dupCount[dupKey]++
				}
				var exps []paletteEntry
				for _, exp := range resolved {
					exp := exp
					sub := fmt.Sprintf("%s · %s", firstNonEmptyStr(exp.Date, s.resolvedToday().Format("2006-01-02")), StageLabel(exp.Stage))
					if exp.Summary != "" {
						sub += " · " + exp.Summary
					}
					fileName := strings.TrimSpace(exp.FileName)
					if fileName == "" && exp.FilePath != "" {
						norm := strings.ReplaceAll(exp.FilePath, "\\", "/")
						if idx := strings.LastIndexByte(norm, '/'); idx >= 0 {
							fileName = norm[idx+1:]
						} else {
							fileName = norm
						}
					}
					dupKey := strings.ToLower(strings.TrimSpace(exp.Folder)) + "\x00" + strings.ToLower(strings.TrimSpace(exp.Title))
					if dupCount[dupKey] > 1 && fileName != "" {
						sub += " · " + fileName
					}
					kw := strings.TrimSpace(strings.Join([]string{fileName, exp.FilePath, exp.Folder}, " "))
					exps = append(exps, paletteEntry{
						kind:     paletteExperiment,
						key:      "exp-" + exp.ID,
						title:    exp.Title,
						subtitle: sub,
						keywords: kw,
						exp:      &exp,
					})
				}
				base.exps = exps

				// 2b. Vivarium cages (index Code, Strain, Species, Project/IACUC, Location)
				var cages []paletteEntry
				for _, cg := range s.PaletteCages {
					title := strings.TrimSpace(cg.Code)
					if st := strings.TrimSpace(cg.Strain); st != "" {
						if title != "" {
							title += " · " + st
						} else {
							title = st
						}
					}
					if title == "" {
						title = cg.ID
					}
					var subParts []string
					if sp := strings.TrimSpace(cg.Species); sp != "" {
						subParts = append(subParts, sp)
					}
					if cg.Count > 0 {
						subParts = append(subParts, fmt.Sprintf("%d 只", cg.Count))
					}
					if loc := strings.TrimSpace(cg.Location); loc != "" {
						subParts = append(subParts, loc)
					}
					if proj := strings.TrimSpace(cg.Project); proj != "" {
						subParts = append(subParts, proj)
					}
					kw := strings.TrimSpace(strings.Join([]string{cg.ID, cg.Code, cg.Strain, cg.Species, cg.Project, cg.Location}, " "))
					cages = append(cages, paletteEntry{
						kind:     paletteCage,
						key:      "cage-" + cg.ID,
						title:    title,
						subtitle: strings.Join(subParts, " · "),
						keywords: kw,
						icon:     lucide.PawPrint(),
						cageID:   cg.ID,
					})
				}
				base.cages = cages

				// 3. Pantry reagents & biosamples (index Location, LotNumber, CatalogNumber)
				var pantry []paletteEntry
				for _, p := range s.PantryItems {
					stLabel, _ := pantryQuickStatusBadge(p.Status)
					sub := fmt.Sprintf("%s · %s", p.Location, stLabel)
					if p.ExpiresOn != "" {
						sub += " · 效期 " + p.ExpiresOn
					}
					if p.LotNumber != "" {
						sub += " · " + p.LotNumber
					}
					if p.CatalogNumber != "" {
						sub += " · " + p.CatalogNumber
					}
					kw := strings.TrimSpace(strings.Join([]string{p.LotNumber, p.CatalogNumber, p.Location, p.Name}, " "))
					pantry = append(pantry, paletteEntry{
						kind:     palettePantry,
						key:      "pan-" + p.ID,
						title:    p.Name,
						subtitle: sub,
						keywords: kw,
						pantryID: p.ID,
					})
				}
				base.pantry = pantry
			}
			if includeCommands {
				base.actions = s.buildPaletteActions()
			}
		}
	}

	var terms [][]rune
	if rawQ != "" {
		fields := strings.Fields(rawQ)
		terms = make([][]rune, len(fields))
		for i, f := range fields {
			terms[i] = []rune(f)
		}
	}
	var out []paletteEntry
	if s.PaletteMode == "templates" {
		out = filterAndRankPaletteEntries(base.tpls, terms)
	} else {
		if s.PaletteMode != "commands" {
			out = append(out, filterAndRankPaletteEntries(base.exps, terms)...)
			out = append(out, filterAndRankPaletteEntries(base.cages, terms)...)
			out = append(out, filterAndRankPaletteEntries(base.pantry, terms)...)
		}
		if s.PaletteMode != "files" {
			out = append(out, filterAndRankPaletteEntries(base.actions, terms)...)
		}
	}
	rows := buildPaletteListRows(out)

	base.lastQuery = rawQ
	base.lastValid = true
	base.lastEntries = out
	base.lastRows = rows

	paletteCacheMu.Lock()
	found := false
	for i := range paletteCacheSlots {
		if paletteCacheSlots[i].sh == s {
			paletteCacheSlots[i].cache = base
			found = true
			break
		}
	}
	if !found {
		if len(paletteCacheSlots) >= maxPaletteShellCaches {
			copy(paletteCacheSlots, paletteCacheSlots[1:])
			paletteCacheSlots[len(paletteCacheSlots)-1] = paletteShellCacheSlot{sh: s, cache: base}
		} else {
			paletteCacheSlots = append(paletteCacheSlots, paletteShellCacheSlot{sh: s, cache: base})
		}
	}
	paletteCacheMu.Unlock()
	return out, rows
}

func (s *Shell) buildPaletteActions() []paletteEntry {
	var actions []paletteEntry
	for _, cmd := range s.PaletteCommands {
		cmd := cmd
		actions = append(actions, paletteEntry{
			kind:     paletteAction,
			key:      "host-" + cmd.ID,
			title:    cmd.Title,
			subtitle: cmd.Subtitle,
			shortcut: cmd.Shortcut,
			icon:     hostCommandIcon(cmd),
			runAct:   cmd.OnRun,
		})
	}
	actions = append(actions,
		paletteEntry{
			kind: paletteAction, key: "cmd-insert-template", title: "插入模板…",
			subtitle: "从模板文件夹选择任意文件插入当前实验",
			icon:     lucide.FileCode(),
			runAct: func() {
				s.PaletteOpen = true
				s.PaletteMode = "templates"
				s.PaletteQuery = ""
				s.PaletteCursor = 0
			},
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-new", title: "新建实验",
			subtitle: "直接创建并打开空白实验文档", shortcut: s.HotkeyDisplay("vault.new_exp"),
			icon:   lucide.FilePlus(),
			runAct: func() { s.triggerCreateForDate(s.ensureSelectedDate()) },
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-vault-launcher", title: "切换实验库…",
			subtitle: "新建实验库、切换已有文件夹或管理最近打开的实验库",
			icon:     lucide.FolderOpen(),
			runAct:   func() { s.openVaultLauncher() },
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-settings", title: "打开设置",
			subtitle: "配置外观主题、界面密度、快捷键与更新", shortcut: "Ctrl+,",
			icon: lucide.Settings(),
			runAct: func() {
				s.VaultSettingsOpen = true
			},
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-global-search", title: "全库搜索",
			subtitle: "搜索全部实验步骤、配方、试剂编号与笔记", shortcut: s.HotkeyDisplay("nav.global_search"),
			icon: lucide.Search(),
			runAct: func() {
				s.GlobalSearchOpen = true
				s.refreshGlobalSearch()
			},
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-drawer-outline", title: "打开 / 收起右侧步骤大纲与速算抽屉",
			subtitle: "查看当前实验步骤大纲或使用稀释/摩尔速算器", shortcut: s.HotkeyDisplay("nav.right_drawer"),
			icon:   lucide.PanelRight(),
			runAct: func() { s.ToggleRightDrawer() },
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-split", title: "向右分屏打开当前标签页",
			subtitle: "并排对照两份实验、同一实验的不同区域或储藏室", shortcut: s.HotkeyDisplay("pane.split_right"),
			icon:   lucide.Columns2(),
			runAct: func() { s.ToggleSplit() },
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-cal", title: "切换到实验日程",
			subtitle: "查看月/周实验安排与排期", shortcut: s.HotkeyDisplay("nav.calendar"),
			icon:   lucide.Calendar(),
			runAct: func() { s.OpenCalendarTab() },
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-pantry", title: "打开储藏室",
			subtitle: "管理冰箱货架、冻存盒孔位与试剂库存",
			icon:     lucide.Box(),
			runAct:   func() { s.OpenPantryTab() },
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-preset-paper", title: "切换配色：纯净白纸 (默认)",
			subtitle: "100% 纯净白纸底搭配无边框冷灰层次与克制主色",
			icon:     lucide.Palette(),
			runAct:   func() { s.ThemePreset = theme.PresetPaper; s.notifySettingsChanged(); s.Invalidate() },
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-preset-zinc", title: "配色：冷银灰",
			subtitle: "无彩色中性冷灰底配纯白卡片，干净克制",
			icon:     lucide.Palette(),
			runAct:   func() { s.ThemePreset = theme.PresetZinc; s.notifySettingsChanged(); s.Invalidate() },
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-preset-warm", title: "配色：暖润纸面",
			subtitle: "温润米白护眼纸面，适合长时间实验记录",
			icon:     lucide.Palette(),
			runAct:   func() { s.ThemePreset = theme.PresetWarm; s.notifySettingsChanged(); s.Invalidate() },
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-toggle-glass", title: "切换液态玻璃效果",
			subtitle: "在折射液态玻璃与经典平铺表面之间实时切换",
			icon:     lucide.Layers(),
			runAct:   func() { s.LiquidGlass = !s.LiquidGlass; s.notifySettingsChanged(); s.Invalidate() },
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-check-update", title: "检查软件更新",
			subtitle: "查询 AsterLab 最新发布版本并下载更新",
			icon:     lucide.RefreshCw(),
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
			icon:     lucide.LifeBuoy(),
			runAct: func() {
				s.FeedbackOpen = true
			},
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-welcome-guide", title: "打开首次使用引导 / 示范实验库",
			subtitle: "创建 CCK-8 示范实验与预置试剂，快速熟悉 AsterLab 结构",
			icon:     lucide.BookOpen(),
			runAct: func() {
				s.WelcomeOpen = true
			},
		},
	)
	return actions
}
