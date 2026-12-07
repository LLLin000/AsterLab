package shell

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"
)

func (s *Shell) refreshGlobalSearch() {
	q := strings.TrimSpace(s.GlobalSearchQuery)
	s.GlobalSearchLastQuery = s.GlobalSearchQuery
	s.GlobalSearchCursor = 0
	if q == "" {
		s.GlobalSearchHits = nil
		return
	}
	if s.OnGlobalSearch != nil {
		s.GlobalSearchHits = s.OnGlobalSearch(q)
		return
	}
	lq := strings.ToLower(q)
	var hits []vault.SearchHit
	for _, exp := range s.resolvedExperiments() {
		if strings.Contains(strings.ToLower(exp.Title+" "+exp.Summary+" "+exp.FilePath), lq) {
			hits = append(hits, vault.SearchHit{
				RelPath: exp.FilePath,
				Title:   exp.Title,
				Folder:  exp.Folder,
				Snippet: firstNonEmptyStr(exp.Summary, string(exp.Stage)),
				Date:    exp.Date,
				Status:  string(exp.Stage),
			})
		}
	}
	s.GlobalSearchHits = hits
}

func (s *Shell) openGlobalSearchHit(hit vault.SearchHit) {
	q := strings.TrimSpace(s.GlobalSearchQuery)
	if s.OnOpenSearchHit != nil {
		s.OnOpenSearchHit(hit.RelPath, q)
		return
	}
	for _, exp := range s.resolvedExperiments() {
		if exp.FilePath == hit.RelPath {
			s.openExperiment(exp)
			return
		}
	}
}

func (s *Shell) renderGlobalSearchModal() {
	c := ui.Current()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !s.GlobalSearchOpen {
		ui.Box().Key("global-search-dlg").Children(func() {
			components.Dialog(&s.GlobalSearchOpen, components.DialogOptions{Label: "Vault 全局全文搜索"}, nil)
		})
		return
	}
	if s.GlobalSearchQuery != s.GlobalSearchLastQuery {
		s.refreshGlobalSearch()
	}
	tok := theme.GetTokens(c.Theme())
	hits := s.GlobalSearchHits
	if len(hits) == 0 {
		s.GlobalSearchCursor = 0
	} else {
		if s.GlobalSearchCursor < 0 {
			s.GlobalSearchCursor = 0
		}
		if s.GlobalSearchCursor >= len(hits) {
			s.GlobalSearchCursor = len(hits) - 1
		}
	}
	if s.IsMobileLayout() {
		s.renderMobileGlobalSearchPage(tok, hits)
		return
	}
	open := s.GlobalSearchOpen

	ui.Box().Key("global-search-dlg").Children(func() {
		components.Dialog(&open, components.DialogOptions{Label: "Vault 全局全文搜索"}, func(panel ui.Element) {
			panel.Width(float32(tok.Spacing48) * 12.5).Padding(float32(tok.Spacing16)).Gap(float32(tok.Spacing8)).
				MaxHeight(float32(tok.Spacing48) * 12.0).
				Transition(theme.QuickPaletteTransition())
			kit.ApplyElevation(panel, tok, kit.ElevationModal)
			panel.Children(func() {
				if len(hits) > 0 {
					if panel.Shortcut(0, ui.KeyDown) {
						s.GlobalSearchCursor = (s.GlobalSearchCursor + 1) % len(hits)
					}
					if panel.Shortcut(0, ui.KeyUp) {
						s.GlobalSearchCursor = (s.GlobalSearchCursor - 1 + len(hits)) % len(hits)
					}
					if panel.Shortcut(0, ui.KeyEnter) {
						s.openGlobalSearchHit(hits[s.GlobalSearchCursor])
						open = false
						return
					}
				}
				if panel.Shortcut(0, ui.KeyEscape) {
					open = false
					return
				}

				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(lucide.FileSearch()).Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(style.TextColor(tok.Accent))
					// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep s.GlobalSearchQuery in a *ui.Signal and pass it
					// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					inp := ui.TextInputBase(&s.GlobalSearchQuery).
						Placeholder("全文检索所有 .asterml 实验步骤、分组、试剂编号或笔记片段…").Style(style.Width(style.Fill), style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing4)), style.Grow(1), style.MinWidth(0))
					inp.AutoFocus()
					if strings.TrimSpace(s.GlobalSearchQuery) != "" {
						components.Text(fmt.Sprintf("%d 条命中", len(hits))).
							FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).FontFeatures("tnum")
					}
				})

				ui.Divider()

				if strings.TrimSpace(s.GlobalSearchQuery) == "" {
					kit.EmptyStateCard(tok, kit.EmptyStateProps{
						Icon:      lucide.FileSearch(),
						Title:     "输入关键词跨 Vault 全文检索",
						Hint:      "支持搜索步骤标题、孔板配方、Pantry 编号与实验笔记；选中后直接打开并高亮匹配行。",
						Shortcuts: []string{"Ctrl", "Shift", "F"},
					})
					return
				}

				if len(hits) == 0 {
					kit.EmptyStateCard(tok, kit.EmptyStateProps{
						Icon:        lucide.FileSearch(),
						Title:       "未找到包含该关键词的实验文档",
						Hint:        "尝试更换试剂名、细胞系名称或实验日期。",
						ActionLabel: "清空搜索",
						Shortcuts:   []string{"Esc"},
						OnAction: func() {
							s.GlobalSearchQuery = ""
							s.refreshGlobalSearch()
						},
					})
					return
				}

				// TODO(mygo 1.0): .MaxHeight(float32(tok.Spacing48) * 9.0) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.ScrollView().Style(style.Width(style.Fill), style.MaxHeight(float32(tok.Spacing48)*9.0)).Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
						// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						for i, hit := range hits {
							hit := hit
							selected := i == s.GlobalSearchCursor
							targetBg := style.Transparent
							if selected {
								targetBg = tok.SelectedRow
							}
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(tok.InnerDialogRadius(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							row := ui.ButtonBase().Key(fmt.Sprintf("gsearch-%d-%d-%s", i, hit.LineNum, hit.RelPath)).
								Label(firstNonEmptyStr(hit.Title, hit.RelPath)).
								Style(style.Width(style.Fill), style.Justify(style.Start), style.Padding(float32(tok.Spacing8), float32(tok.Spacing8)), style.Radius(tok.InnerDialogRadius(tok.Spacing8)))
							// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
							if row.Hovered() && !selected {
								targetBg = tok.GhostHover
							}
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
							row.Background(row.AnimateColor("gs-bg", targetBg, theme.MotionSnappy))
							theme.ApplyTactilePress(row)
							row.Children(func() {
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
									// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Icon(lucide.FileText()).Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(style.TextColor(tok.Accent))
									// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
										// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
											hitTitle := kit.MiddleTruncate(firstNonEmptyStr(hit.Title, hit.RelPath), 32)
											components.Text(hitTitle).
												FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text).SingleLine().Ellipsis("…")
											if hit.Date != "" {
												components.Text(hit.Date).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).FontFeatures("tnum")
											}
										})
										snip := hit.Snippet
										if hit.LineNum > 0 {
											snip = fmt.Sprintf("L%d: %s", hit.LineNum, snip)
										}
										components.Text(snip).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).SingleLine().Ellipsis("…")
									})
								})
							})
							// TODO(mygo 1.0): this handler changes open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
							row.OnClick(func() {
								s.openGlobalSearchHit(hit)
								open = false
							})
						}
					})
				})
				ui.Divider()
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					kit.ShortcutKeycaps(tok, "↑↓")
					components.Text("移动").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).SingleLine()
					kit.ShortcutKeycaps(tok, "Enter")
					components.Text("打开").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).SingleLine()
					ui.Spacer()
					kit.ShortcutKeycaps(tok, "Ctrl", "Shift", "F")
					components.Text("搜索").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).SingleLine()
					kit.ShortcutKeycaps(tok, "Esc")
					components.Text("关闭").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).SingleLine()
				})
			})
		})
	})
	s.GlobalSearchOpen = open
}

func (s *Shell) renderMobileGlobalSearchPage(tok theme.Tokens, hits []vault.SearchHit) {
	c := ui.Current()
	ui.Overlay(func() {
		t := c.Theme()
		// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
		topSafe, rightSafe, bottomSafe, leftSafe := c.SafeArea()
		s.renderMobileSwipeBackContainer("mb-gsearch-root", tok, func() {
			s.GlobalSearchOpen = false
		}, func() {
			// Top Obsidian Search Nav Bar: Search Field + Cancel
			// TODO(mygo 1.0): .Padding(t.Space(2) + topSafe) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .MinHeight(t.Space(12) + topSafe) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe), style.MinHeight(t.Space(12)+topSafe), style.Align(style.Center), style.Gap(t.Space(2)), style.Background(tok.Surface)).Children(func() {
				// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Padding(t.Space(1), t.Space(3)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(lucide.FileSearch()).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(tok.Accent), style.NoShrink(true))
					// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep s.GlobalSearchQuery in a *ui.Signal and pass it
					// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					inp := ui.TextInputBase(&s.GlobalSearchQuery).
						Placeholder("搜索全部实验步骤、配方或笔记…").Key("mb-gsearch-inp").
						Style(style.Grow(1), style.MinWidth(0), style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text))

					inp.AutoFocus()
					// TODO(mygo 1.0): an element's shortcuts are .OnShortcut(mods, key, fn) in 1.0, or .OnKey(func(ev ui.KeyEvent) bool { … }) returning whether it took the key; window-wide, ui.Shortcut(mods, key, fn)
					if len(hits) > 0 && inp.Shortcut(0, ui.KeyEnter) {
						s.openGlobalSearchHit(hits[0])
						s.GlobalSearchOpen = false
						return
					}
				})
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				if components.Button(c.Key("mb-gsearch-cancel"), "取消", components.ButtonGhost).Shrink(0).Clicked() {
					s.GlobalSearchOpen = false
				}
			})
			// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

			ui.ScrollView().Key("mb-gsearch-scroll").Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
				// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(3), t.Space(4)+rightSafe, t.Space(8)+bottomSafe, t.Space(4)+leftSafe), style.Gap(t.Space(3))).Children(func() {
					if strings.TrimSpace(s.GlobalSearchQuery) == "" {
						kit.EmptyStateCard(tok, kit.EmptyStateProps{
							Icon:  lucide.FileSearch(),
							Title: "全库全文检索",
							Hint:  "输入关键词搜索步骤标题、孔板配方、试剂编号或实验笔记。",
						})
						return
					}
					if len(hits) == 0 {
						kit.EmptyStateCard(tok, kit.EmptyStateProps{
							Icon:        lucide.FileSearch(),
							Title:       "未找到匹配文档",
							Hint:        "尝试更换试剂名、细胞系名称或实验日期。",
							ActionLabel: "清空搜索",
							OnAction: func() {
								s.GlobalSearchQuery = ""
								s.refreshGlobalSearch()
							},
						})
						return
					}
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("共 %d 条命中", len(hits)).
						Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
					// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Overflow(style.Clip)).Children(func() {
						for i, hit := range hits {
							hit := hit
							if i > 0 {
								// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
							}
							// TODO(mygo 1.0): .MinHeight(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							row := ui.ButtonBase().Key(fmt.Sprintf("mb-gs-%d-%d-%s", i, hit.LineNum, hit.RelPath)).
								Label(firstNonEmptyStr(hit.Title, hit.RelPath)).
								Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)), style.Padding(t.Space(2), t.Space(3)), style.Background(tok.Surface), style.Justify(style.Start)).
								OnClick(func() {
									s.openGlobalSearchHit(hit)
									s.GlobalSearchOpen = false
								})
							theme.ApplyTactilePress(row)
							row.Children(func() {
								// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
									kit.IconBox(tok, lucide.FileText(), tok.Accent)
									// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
										// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
											components.Text(kit.MiddleTruncate(firstNonEmptyStr(hit.Title, hit.RelPath), 28)).
												FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text).
												Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
											if hit.Date != "" {
												components.Text(hit.Date).
													FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).
													FontFeatures("tnum").Shrink(0)
											}
										})
										snip := hit.Snippet
										if hit.LineNum > 0 {
											snip = fmt.Sprintf("L%d: %s", hit.LineNum, snip)
										}
										components.Text(snip).
											FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).
											SingleLine().Ellipsis("…")
									})
								})
							})
						}
					})
				})
			})
		})
	})
}
