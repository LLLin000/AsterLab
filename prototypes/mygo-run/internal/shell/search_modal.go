package shell

import (
	"fmt"
	"strings"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
	tok := theme.GetTokens(c.Theme())
	openSig := s.signalPool().Bool("global-search-open", &s.GlobalSearchOpen)
	qSig := s.signalPool().String("global-search-query", &s.GlobalSearchQuery)

	if s.GlobalSearchOpen && s.GlobalSearchQuery != s.GlobalSearchLastQuery {
		s.refreshGlobalSearch()
	}

	if s.IsMobileLayout() {
		if s.GlobalSearchOpen {
			hits := s.GlobalSearchHits
			s.renderMobileGlobalSearchPage(tok, hits, openSig, qSig)
		}
		return
	}

	cursorSig := ui.NewSignal(s.GlobalSearchCursor)
	ui.Box().Key("global-search-dlg").Children(func() {
		components.Dialog(openSig, func(panel ui.Element) {
			panel.Label("Vault 全局全文搜索").Style(
				style.Width(float32(tok.Spacing48)*12.5),
				style.Padding(float32(tok.Spacing16)),
				style.Gap(float32(tok.Spacing8)),
				style.MaxHeight(float32(tok.Spacing48)*12.0),
				theme.QuickPaletteTransition(),
			)
			kit.ApplyElevation(panel, tok, kit.ElevationModal)
			panel.OnShortcut(0, ui.KeyDown, func() {
				hits := s.GlobalSearchHits
				if len(hits) == 0 {
					return
				}
				s.GlobalSearchCursor = (s.GlobalSearchCursor + 1) % len(hits)
				cursorSig.Set(s.GlobalSearchCursor)
			})
			panel.OnShortcut(0, ui.KeyUp, func() {
				hits := s.GlobalSearchHits
				if len(hits) == 0 {
					return
				}
				s.GlobalSearchCursor = (s.GlobalSearchCursor - 1 + len(hits)) % len(hits)
				cursorSig.Set(s.GlobalSearchCursor)
			})
			panel.OnShortcut(0, ui.KeyEnter, func() {
				hits := s.GlobalSearchHits
				if len(hits) == 0 {
					return
				}
				idx := s.GlobalSearchCursor
				if idx < 0 || idx >= len(hits) {
					idx = 0
				}
				s.openGlobalSearchHit(hits[idx])
				s.GlobalSearchOpen = false
				openSig.Set(false)
				s.Invalidate()
			})
			panel.OnShortcut(0, ui.KeyEscape, func() {
				s.GlobalSearchOpen = false
				openSig.Set(false)
				s.Invalidate()
			})

			panel.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Icon(lucide.FileSearch()).Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.TextColor(tok.Accent))
					inp := ui.TextInputBase(qSig)
					inp.Placeholder("全文检索所有 .asterml 实验步骤、分组、试剂编号或笔记片段…")
					inp.OnChange(func() {
						s.GlobalSearchQuery = qSig.Peek()
						s.refreshGlobalSearch()
					})
					inp.Style(style.Width(style.Fill), style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing4)), style.Grow(1), style.MinWidth(0))
					inp.AutoFocus()
					ui.Show(func() bool { return strings.TrimSpace(qSig.Get()) != "" }, func() {
						ui.Text(func() string {
							_ = qSig.Get()
							return fmt.Sprintf("%d 条命中", len(s.GlobalSearchHits))
						}).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
					})
				})

				ui.Divider()

				ui.Dynamic(func() {
					q := qSig.Get()
					s.GlobalSearchQuery = q
					if q != s.GlobalSearchLastQuery {
						s.refreshGlobalSearch()
					}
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

					if strings.TrimSpace(q) == "" {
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
								qSig.Set("")
								s.refreshGlobalSearch()
							},
						})
						return
					}

					ui.ScrollView().Style(style.Width(style.Fill), style.MaxHeight(float32(tok.Spacing48)*9.0)).Children(func() {
						ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
							for i, hit := range hits {
								i := i
								hit := hit
								row := ui.ButtonBase().Key(fmt.Sprintf("gsearch-%d-%d-%s", i, hit.LineNum, hit.RelPath)).
									Label(firstNonEmptyStr(hit.Title, hit.RelPath)).
									Style(
										style.Width(style.Fill),
										style.Justify(style.Start),
										style.Padding(float32(tok.Spacing8), float32(tok.Spacing8)),
										style.Radius(tok.InnerDialogRadius(tok.Spacing8)),
										style.Background(func() style.Color {
											if i == cursorSig.Get() {
												return tok.SelectedRow
											}
											return style.Transparent
										}),
										style.When(func() bool { return i != cursorSig.Get() }, style.Hover(style.Background(tok.GhostHover))),
										ui.Animate(&ui.Transition{Animation: theme.MotionSnappy, Colors: true}),
									)
								theme.ApplyTactilePress(row)
								row.Children(func() {
									ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
										ui.Icon(lucide.FileText()).Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.TextColor(tok.Accent))
										ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
											ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
												hitTitle := kit.MiddleTruncate(firstNonEmptyStr(hit.Title, hit.RelPath), 32)
												ui.Text(hitTitle).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
												if hit.Date != "" {
													ui.Text(hit.Date).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
												}
											})
											snip := hit.Snippet
											if hit.LineNum > 0 {
												snip = fmt.Sprintf("L%d: %s", hit.LineNum, snip)
											}
											ui.Text(snip).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
										})
									})
								})
								row.OnClick(func() {
									s.openGlobalSearchHit(hit)
									s.GlobalSearchOpen = false
									openSig.Set(false)
									s.Invalidate()
								})
							}
						})
					})
				})

				ui.Divider()
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					kit.ShortcutKeycaps(tok, "↑↓")
					ui.Text("移动").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
					kit.ShortcutKeycaps(tok, "Enter")
					ui.Text("打开").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
					ui.Spacer()
					kit.ShortcutKeycaps(tok, "Ctrl", "Shift", "F")
					ui.Text("搜索").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
					kit.ShortcutKeycaps(tok, "Esc")
					ui.Text("关闭").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
				})
			})
		})
	})
}

func (s *Shell) renderMobileGlobalSearchPage(tok theme.Tokens, _ []vault.SearchHit, openSig *ui.Signal[bool], qSig *ui.Signal[string]) {
	c := ui.Current()
	ui.Overlay(func() {
		t := c.Theme()
		insets := c.SafeArea().Peek()
		topSafe, rightSafe, bottomSafe, leftSafe := insets.Top, insets.Right, insets.Bottom, insets.Left
		s.renderMobileSwipeBackContainer("mb-gsearch-root", tok, func() {
			s.GlobalSearchOpen = false
			openSig.Set(false)
			s.Invalidate()
		}, func() {
			// Top Obsidian Search Nav Bar: Search Field + Cancel
			ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe), style.MinHeight(t.Space(12)+topSafe), style.Align(style.Center), style.Gap(t.Space(2)), style.Background(tok.Surface)).Children(func() {
				searchBox := ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Padding(t.Space(1), t.Space(3)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.RecessedWell), style.BorderWidth(0), style.Align(style.Center), style.Gap(t.Space(2)))
				theme.ApplyRecessedWell(searchBox, tok)
				searchBox.Children(func() {
					ui.Icon(lucide.FileSearch()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.Accent), style.NoShrink(true))
					inp := ui.TextInputBase(qSig)
					inp.Placeholder("搜索全部实验步骤、配方或笔记…")
					inp.OnChange(func() {
						s.GlobalSearchQuery = qSig.Peek()
						s.refreshGlobalSearch()
					})
					inp.Key("mb-gsearch-inp").Style(style.Grow(1), style.MinWidth(0), style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text))
					inp.AutoFocus()
					inp.OnShortcut(0, ui.KeyEnter, func() {
						hits := s.GlobalSearchHits
						if len(hits) == 0 {
							return
						}
						s.openGlobalSearchHit(hits[0])
						s.GlobalSearchOpen = false
						openSig.Set(false)
						s.Invalidate()
					})
				})
				components.Button("取消", components.ButtonGhost).Key("mb-gsearch-cancel").Style(style.Shrink(0)).OnClick(func() {
					s.GlobalSearchOpen = false
					openSig.Set(false)
					s.Invalidate()
				})
			})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

			ui.ScrollView().Key("mb-gsearch-scroll").Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(3), t.Space(4)+rightSafe, t.Space(8)+bottomSafe, t.Space(4)+leftSafe), style.Gap(t.Space(3))).Children(func() {
					ui.Dynamic(func() {
						q := qSig.Get()
						s.GlobalSearchQuery = q
						if q != s.GlobalSearchLastQuery {
							s.refreshGlobalSearch()
						}
						hits := s.GlobalSearchHits
						if strings.TrimSpace(q) == "" {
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
									qSig.Set("")
									s.refreshGlobalSearch()
								},
							})
							return
						}
						ui.Textf("共 %d 条命中", len(hits)).
							Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
						hitCard := ui.Column().Style(style.Width(style.Fill), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(0), style.Overflow(style.Clip))
						kit.ApplyElevation(hitCard, tok, kit.ElevationCard)
						hitCard.Children(func() {
							for i, hit := range hits {
								hit := hit
								if i > 0 {
									ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
								}
								row := ui.ButtonBase().Key(fmt.Sprintf("mb-gs-%d-%d-%s", i, hit.LineNum, hit.RelPath)).
									Label(firstNonEmptyStr(hit.Title, hit.RelPath)).
									Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)), style.Padding(t.Space(2), t.Space(3)), style.Background(tok.Surface), style.Justify(style.Start)).
									OnClick(func() {
										s.openGlobalSearchHit(hit)
										s.GlobalSearchOpen = false
										openSig.Set(false)
										s.Invalidate()
									})
								theme.ApplyTactilePress(row)
								row.Children(func() {
									ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
										kit.IconBox(tok, lucide.FileText(), tok.Accent)
										ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
											ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
												ui.Text(kit.MiddleTruncate(firstNonEmptyStr(hit.Title, hit.RelPath), 28)).
													Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
												if hit.Date != "" {
													ui.Text(hit.Date).
														Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.Shrink(0))
												}
											})
											snip := hit.Snippet
											if hit.LineNum > 0 {
												snip = fmt.Sprintf("L%d: %s", hit.LineNum, snip)
											}
											ui.Text(snip).
												Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
										})
									})
								})
							}
						})
					})
				})
			})
		})
	})
}
