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

// centerSearchSnippet trims raw text to at most maxRunes Unicode runes while centering
// the window around the first case-insensitive occurrence of query so matched keywords
// stay visible instead of being clipped at the trailing edge.
func centerSearchSnippet(raw, query string, maxRunes int) string {
	s := strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
	if maxRunes <= 0 {
		return s
	}
	prefix := ""
	if strings.HasPrefix(s, "语义相近 · ") {
		prefix = "语义相近 · "
		s = strings.TrimPrefix(s, prefix)
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return prefix + s
	}
	q := strings.ToLower(strings.TrimSpace(query))
	qRunes := []rune(q)
	lowerRunes := []rune(strings.ToLower(s))
	matchIdx := -1
	if len(qRunes) > 0 && len(qRunes) <= len(lowerRunes) {
		for i := 0; i <= len(lowerRunes)-len(qRunes); i++ {
			ok := true
			for j := range qRunes {
				if lowerRunes[i+j] != qRunes[j] {
					ok = false
					break
				}
			}
			if ok {
				matchIdx = i
				break
			}
		}
	}
	if matchIdx < 0 {
		if fStart, fLen, ok := vault.FindFoldedRuneSpan(s, query); ok {
			matchIdx = fStart
			qRunes = make([]rune, fLen)
		}
	}
	if matchIdx < 0 {
		return prefix + string(runes[:maxRunes]) + "…"
	}
	start := matchIdx - (maxRunes-len(qRunes))/2
	if start < 0 {
		start = 0
	}
	end := start + maxRunes
	if end > len(runes) {
		end = len(runes)
		start = max(0, end-maxRunes)
	}
	out := string(runes[start:end])
	if start > 0 {
		out = "…" + out
	}
	if end < len(runes) {
		out += "…"
	}
	return prefix + out
}

// isRelevantSemanticHit applies a strict relevance floor to semantic fallback hits so
// unrelated/gibberish queries cleanly return zero results instead of noisy suggestions.
func isRelevantSemanticHit(h vault.SearchHit, query string) bool {
	lowTitle := strings.ToLower(h.Title)
	if strings.Contains(lowTitle, "空白实验") || strings.Contains(lowTitle, "未命名实验") {
		return false
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return false
	}
	bodySnip := strings.TrimPrefix(h.Snippet, "语义相近 · ")
	rawHay := h.Title + " " + h.Folder + " " + h.RelPath + " " + bodySnip
	hay := strings.ToLower(rawHay)
	foldHay := vault.FoldSearchText(rawHay)
	foldQ := vault.FoldSearchText(q)
	if strings.Contains(hay, q) || (foldQ != "" && strings.Contains(foldHay, foldQ)) {
		return true
	}
	// Multi-term queries require >= 60% of terms to appear in the hit text.
	if fields := strings.Fields(q); len(fields) > 1 {
		matched := 0
		for _, f := range fields {
			ff := vault.FoldSearchText(f)
			if len([]rune(f)) >= 2 && (strings.Contains(hay, f) || (ff != "" && strings.Contains(foldHay, ff))) {
				matched++
			}
		}
		return float64(matched)/float64(len(fields)) >= 0.6
	}
	qRunes := []rune(foldQ)
	if len(qRunes) == 0 {
		qRunes = []rune(q)
	}
	if len(qRunes) < 3 {
		return false
	}
	// Single-token non-substring semantic hits require >= 72% unique rune-bigram recall.
	seen := make(map[string]struct{}, len(qRunes)-1)
	total, matched := 0, 0
	for i := 0; i+1 < len(qRunes); i++ {
		bg := string(qRunes[i : i+2])
		if _, dup := seen[bg]; dup {
			continue
		}
		seen[bg] = struct{}{}
		total++
		if strings.Contains(hay, bg) || strings.Contains(foldHay, bg) {
			matched++
		}
	}
	if total == 0 {
		return false
	}
	if total >= 3 && matched < 2 {
		return false
	}
	return float64(matched)/float64(total) >= 0.72
}

func (s *Shell) refreshGlobalSearch() {
	q := strings.TrimSpace(s.GlobalSearchQuery)
	s.GlobalSearchLastQuery = s.GlobalSearchQuery
	s.GlobalSearchCursor = 0
	if q == "" {
		s.GlobalSearchHits = nil
		return
	}
	if s.OnGlobalSearch != nil {
		raw := s.OnGlobalSearch(q)
		var exact, semantic []vault.SearchHit
		for _, h := range raw {
			if strings.HasPrefix(h.Snippet, "语义相近 · ") {
				if isRelevantSemanticHit(h, q) {
					semantic = append(semantic, h)
				}
			} else {
				exact = append(exact, h)
			}
		}
		if len(exact) > 0 {
			s.GlobalSearchHits = exact
		} else {
			s.GlobalSearchHits = semantic
		}
		return
	}
	fields := strings.Fields(strings.ToLower(q))
	foldFields := make([]string, len(fields))
	for i, f := range fields {
		foldFields[i] = vault.FoldSearchText(f)
	}
	var hits []vault.SearchHit
	for _, exp := range s.resolvedExperiments() {
		rawHay := exp.Title + " " + exp.Summary + " " + exp.FilePath
		lowHay := strings.ToLower(rawHay)
		foldHay := vault.FoldSearchText(rawHay)
		allMatch := len(fields) > 0
		for i, f := range fields {
			ff := foldFields[i]
			if !strings.Contains(lowHay, f) && (ff == "" || !strings.Contains(foldHay, ff)) {
				allMatch = false
				break
			}
		}
		if allMatch {
			snip := firstNonEmptyStr(exp.Summary, StageLabel(exp.Stage))
			if snip != "" {
				snip = centerSearchSnippet(snip, q, 60)
			}
			hits = append(hits, vault.SearchHit{
				RelPath: exp.FilePath,
				Title:   exp.Title,
				Folder:  exp.Folder,
				Snippet: snip,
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

type searchResultRow struct {
	key      string
	isHeader bool
	title    string
	date     string
	hitIdx   int
	hit      vault.SearchHit
}

func buildSearchResultRows(hits []vault.SearchHit) []searchResultRow {
	if len(hits) == 0 {
		return nil
	}
	type docGroup struct {
		relPath string
		title   string
		date    string
		indices []int
	}
	var order []string
	groups := map[string]*docGroup{}
	for i, h := range hits {
		k := h.RelPath
		if k == "" {
			k = firstNonEmptyStr(h.Title, fmt.Sprintf("hit-%d", i))
		}
		g, ok := groups[k]
		if !ok {
			g = &docGroup{
				relPath: k,
				title:   firstNonEmptyStr(h.Title, h.RelPath),
				date:    h.Date,
			}
			groups[k] = g
			order = append(order, k)
		}
		g.indices = append(g.indices, i)
	}
	var rows []searchResultRow
	for _, k := range order {
		g := groups[k]
		rows = append(rows, searchResultRow{
			key:      "hdr:" + k,
			isHeader: true,
			title:    g.title,
			date:     g.date,
			hitIdx:   g.indices[0],
			hit:      hits[g.indices[0]],
		})
		for _, idx := range g.indices {
			h := hits[idx]
			rows = append(rows, searchResultRow{
				key:    fmt.Sprintf("hit:%d:%d:%s", idx, h.LineNum, h.RelPath),
				hitIdx: idx,
				hit:    h,
			})
		}
	}
	return rows
}

func searchRowIndexForCursor(rows []searchResultRow, cursor int) int {
	for i, r := range rows {
		if !r.isHeader && r.hitIdx == cursor {
			return i
		}
	}
	return -1
}

func (s *Shell) renderGlobalSearchModal() {
	c := ui.Current()
	tok := peekTokens(c)
	openSig := s.signalPool().Bool("global-search-open", &s.GlobalSearchOpen)
	qSig := s.signalPool().String("global-search-query", &s.GlobalSearchQuery)

	const globalSearchLayerID = "global-search-modal"
	arb := s.layerArbiter()
	closeGlobalSearch := func() {
		s.GlobalSearchOpen = false
		openSig.Set(false)
		arb.Register(LayerSpec{ID: globalSearchLayerID}, false)
		arb.RestoreFocusFor(globalSearchLayerID, c)
		s.Invalidate()
	}
	if s.GlobalSearchOpen {
		arb.CaptureFocus(globalSearchLayerID, FocusAnchor{Element: s.fallbackFocusEl})
	}
	arb.Register(LayerSpec{
		ID:            globalSearchLayerID,
		Tier:          TierModalMain,
		BlocksTooltip: true,
		BlocksCanvas:  true,
		OnDismiss: func() bool {
			closeGlobalSearch()
			return true
		},
	}, s.GlobalSearchOpen)

	if s.GlobalSearchOpen && s.GlobalSearchQuery != s.GlobalSearchLastQuery {
		s.refreshGlobalSearch()
	}

	if s.PeekMobileLayout() {
		if s.GlobalSearchOpen {
			hits := s.GlobalSearchHits
			s.renderMobileGlobalSearchPage(tok, hits, openSig, qSig)
		}
		return
	}

	initKey := ""
	if initHits := s.GlobalSearchHits; len(initHits) > 0 {
		initRows := buildSearchResultRows(initHits)
		cur := s.GlobalSearchCursor
		if cur < 0 {
			cur = 0
		}
		if cur >= len(initHits) {
			cur = len(initHits) - 1
		}
		if rIdx := searchRowIndexForCursor(initRows, cur); rIdx >= 0 {
			initKey = initRows[rIdx].key
		}
	}
	chosenKeySig := ui.NewSignal(initKey)
	shownRowsMemo := ui.NewMemoFunc(func() []searchResultRow {
		q := qSig.Get()
		s.GlobalSearchQuery = q
		if q != s.GlobalSearchLastQuery {
			s.refreshGlobalSearch()
		}
		return buildSearchResultRows(s.GlobalSearchHits)
	}, nil)
	var searchList *ui.ListElement[searchResultRow, string]

	syncCursor := func(rows []searchResultRow, scroll bool) {
		hits := s.GlobalSearchHits
		if len(hits) == 0 {
			s.GlobalSearchCursor = 0
			chosenKeySig.Set("")
			return
		}
		if s.GlobalSearchCursor < 0 {
			s.GlobalSearchCursor = 0
		}
		if s.GlobalSearchCursor >= len(hits) {
			s.GlobalSearchCursor = len(hits) - 1
		}
		if rIdx := searchRowIndexForCursor(rows, s.GlobalSearchCursor); rIdx >= 0 {
			chosenKeySig.Set(rows[rIdx].key)
			if scroll && searchList != nil {
				searchList.ScrollTo(rIdx, 0)
			}
		}
	}

	stepCursor := func(delta int) {
		hits := s.GlobalSearchHits
		if len(hits) == 0 {
			return
		}
		n := len(hits)
		var next int
		if delta > 1 {
			next = min(n-1, s.GlobalSearchCursor+delta)
		} else if delta < -1 {
			next = max(0, s.GlobalSearchCursor+delta)
		} else {
			next = (s.GlobalSearchCursor + delta) % n
			if next < 0 {
				next += n
			}
		}
		s.GlobalSearchCursor = next
		syncCursor(shownRowsMemo.Get(), true)
	}

	sz := c.Size().Peek()
	panelW := float32(640)
	if sz.Width > 0 && sz.Width-48 < panelW {
		panelW = max(float32(320), sz.Width-48)
	}
	panelH := float32(560)
	if sz.Height > 0 && sz.Height-48 < panelH {
		panelH = max(float32(320), sz.Height-48)
	}

	ui.Box().Key("global-search-dlg").Children(func() {
		components.Dialog(openSig, func(panel ui.Element) {
			panel.Label("全库搜索").Style(
				style.Width(panelW),
				style.MaxWidth(panelW),
				style.MaxHeight(panelH),
				style.Padding(float32(tok.Spacing16)),
				style.Gap(float32(tok.Spacing8)),
				theme.LiquidDialogTransition(),
			)
			kit.ApplyElevation(panel, tok, kit.ElevationModal)
			panel.OnShortcut(0, ui.KeyDown, func() { stepCursor(1) })
			panel.OnShortcut(0, ui.KeyUp, func() { stepCursor(-1) })
			panel.OnShortcut(0, ui.KeyPageDown, func() { stepCursor(8) })
			panel.OnShortcut(0, ui.KeyPageUp, func() { stepCursor(-8) })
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
				closeGlobalSearch()
			})
			panel.OnShortcut(0, ui.KeyEscape, func() {
				closeGlobalSearch()
			})
			switchToPalette := func(mode string) {
				s.GlobalSearchOpen = false
				openSig.Set(false)
				s.PaletteMode = mode
				s.PaletteQuery = ""
				s.PaletteCursor = 0
				s.PaletteOpen = true
				s.resetExternalLookupState()
				s.signalPool().String("palette-mode", &s.PaletteMode).Set(mode)
				s.signalPool().String("palette-query", &s.PaletteQuery).Set("")
				s.signalPool().Bool("palette-open", &s.PaletteOpen).Set(true)
				s.Invalidate()
			}
			panel.OnShortcut(ui.Cmd, ui.KeyK, func() { switchToPalette("commands") })
			panel.OnShortcut(ui.Cmd, ui.KeyP, func() { switchToPalette("commands") })
			panel.OnShortcut(ui.Cmd, ui.KeyO, func() { switchToPalette("") })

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
					ui.Icon(lucide.FileSearch()).Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.TextColor(tok.TextMuted), style.NoShrink(true))
					inp = ui.TextInputBase(qSig)
					inp.Label("全库搜索").Role(ui.RoleComboBox)
					inp.Placeholder("搜索实验步骤、配方、试剂或笔记…")
					inp.OnChange(func() {
						s.GlobalSearchQuery = qSig.Peek()
						s.refreshGlobalSearch()
						syncCursor(shownRowsMemo.Get(), false)
					})
					// Dual-layer CJK IME guard (FS-2026-018 G-018-5): never intercept keys while composing.
					inp.OnKey(func(_ ui.KeyEvent) bool {
						return inp.Composing()
					})
					inp.OnTextKey(func(k ui.TextKey) bool {
						if inp.Composing() {
							return false
						}
						hits := s.GlobalSearchHits
						if len(hits) == 0 {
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
							idx := s.GlobalSearchCursor
							if idx < 0 || idx >= len(hits) {
								idx = 0
							}
							s.openGlobalSearchHit(hits[idx])
							closeGlobalSearch()
							return true
						}
						return false
					})
					inp.Style(style.Width(style.Fill), style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.PlaceholderColor(tok.TextPlaceholder), style.Padding(float32(tok.Spacing4)*0.5, 0), style.Grow(1), style.MinWidth(0))
					inp.AutoFocus()
					ui.Show(func() bool { return strings.TrimSpace(qSig.Get()) != "" }, func() {
						ui.Text(func() string {
							_ = qSig.Get()
							return fmt.Sprintf("%d 条命中", len(s.GlobalSearchHits))
						}).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.NoShrink(true))
						components.IconButton(lucide.X(), "清空搜索", components.ButtonGhost).Key("global-search-clear").OnClick(func() {
							s.GlobalSearchQuery = ""
							qSig.Set("")
							s.refreshGlobalSearch()
							syncCursor(nil, false)
						})
					})
				})

				ui.Divider()

				ui.Watch(qSig.Get, func(_, _ string) {
					syncCursor(shownRowsMemo.Get(), false)
				})

				ui.Show(func() bool { return strings.TrimSpace(qSig.Get()) == "" }, func() {
					kit.EmptyStateCard(tok, kit.EmptyStateProps{
						Icon:      lucide.FileSearch(),
						Title:     "搜索全部实验",
						Hint:      "支持搜索步骤标题、孔板配方、试剂编号与实验笔记；选中后直接打开并定位。",
						Shortcuts: []string{"Ctrl", "Shift", "F"},
					})
				})

				ui.Show(func() bool { return strings.TrimSpace(qSig.Get()) != "" && len(shownRowsMemo.Get()) == 0 }, func() {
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
							syncCursor(nil, false)
						},
					})
				})

				rowH := float32(tok.RowHeight)
				listMaxH := min(float32(tok.Spacing48)*8.5, max(float32(180), panelH-156))
				ui.Show(func() bool { return strings.TrimSpace(qSig.Get()) != "" && len(shownRowsMemo.Get()) > 0 }, func() {
					searchList = ui.List(shownRowsMemo, func(r searchResultRow) string { return r.key }, func(r searchResultRow, row ui.ListRow) {
						if r.isHeader {
							firstHit := r.hit
							row.Element().OnClick(func() {
								s.openGlobalSearchHit(firstHit)
								closeGlobalSearch()
							})
							row.Element().Style(
								style.Width(style.Fill),
								style.Height(rowH),
								style.Direction(style.Horizontal),
								style.Padding(0, float32(tok.Spacing8)),
								style.Radius(tok.InnerDialogRadius(tok.Spacing8)),
								style.Hover(style.Background(tok.GhostHover)),
								style.Align(style.Center),
								style.Gap(float32(tok.Spacing8)),
							)
							ui.Icon(lucide.FileText()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.Accent), style.NoShrink(true))
							ui.Text(r.title).Style(
								style.FontSize(float32(tok.TextData)),
								style.FontWeight(style.Semibold),
								style.TextColor(tok.Text),
								style.SingleLine(true),
								style.Ellipsis("…"),
								style.Grow(1),
								style.MinWidth(0),
							)
							if r.date != "" {
								ui.Text(r.date).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.NoShrink(true))
							}
							return
						}

						hit := r.hit
						row.Element().OnClick(func() {
							s.openGlobalSearchHit(hit)
							closeGlobalSearch()
						})
						row.Element().Style(
							style.Width(style.Fill),
							style.Height(rowH),
							style.Direction(style.Horizontal),
							style.Align(style.Center),
							style.Gap(float32(tok.Spacing8)),
							style.Padding(0, float32(tok.Spacing12), 0, float32(tok.Spacing32)),
							style.Radius(tok.InnerDialogRadius(tok.Spacing8)),
							style.Background(func() style.Color {
								if row.Selected() {
									return tok.SelectedRow
								}
								return style.Transparent
							}),
							style.When(func() bool { return !row.Selected() }, style.Hover(style.Background(tok.GhostHover))),
							ui.Animate(&ui.Transition{Animation: theme.MotionSnappy, Colors: true}),
						)
						snip := hit.Snippet
						if snip == "" {
							snip = firstNonEmptyStr(hit.Title, hit.RelPath)
						} else {
							snip = centerSearchSnippet(snip, qSig.Peek(), 56)
						}
						ui.Text(snip).Style(
							style.FontSize(float32(tok.TextData)),
							style.TextColor(tok.Text),
							style.SingleLine(true),
							style.Ellipsis("…"),
							style.Grow(1),
							style.MinWidth(0),
						)
						if hit.LineNum > 0 {
							ui.Textf("第 %d 行", hit.LineNum).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.NoShrink(true))
						}
					}).
						Select(chosenKeySig).
						RowHeight(rowH).
						RowLabel(func(r searchResultRow) string {
							if r.isHeader {
								return r.title
							}
							return firstNonEmptyStr(r.hit.Snippet, r.hit.Title)
						})
					searchList.KeepFocus()
					searchList.Label("全库搜索结果").Style(style.Width(style.Fill), style.Height(listMaxH), style.MinHeight(0), style.Padding(0))
					if inp != nil {
						inp.Controls(searchList.Element)
					}
				})
			})
		})
	})
}

func (s *Shell) renderMobileGlobalSearchPage(tok theme.Tokens, _ []vault.SearchHit, openSig *ui.Signal[bool], qSig *ui.Signal[string]) {
	c := ui.Current()
	ui.Overlay(func() {
		t := peekTheme(c)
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
					inp.OnKey(func(_ ui.KeyEvent) bool {
						return inp.Composing()
					})
					inp.OnShortcut(0, ui.KeyEnter, func() {
						if inp.Composing() {
							return
						}
						hits := s.GlobalSearchHits
						if len(hits) == 0 {
							return
						}
						s.openGlobalSearchHit(hits[0])
						s.GlobalSearchOpen = false
						openSig.Set(false)
						s.Invalidate()
					})
					ui.Show(func() bool { return strings.TrimSpace(qSig.Get()) != "" }, func() {
						components.IconButton(lucide.X(), "清空搜索", components.ButtonGhost).Key("mb-gsearch-clear").OnClick(func() {
							s.GlobalSearchQuery = ""
							qSig.Set("")
							s.refreshGlobalSearch()
						})
					})
				})
				components.Button("取消", components.ButtonGhost).Key("mb-gsearch-cancel").Style(style.Shrink(0)).OnClick(func() {
					s.GlobalSearchOpen = false
					openSig.Set(false)
					s.Invalidate()
				})
			})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

			ui.ScrollView().Key("mb-gsearch-scroll").Scrollbars(false).Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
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
												ui.Text(firstNonEmptyStr(hit.Title, hit.RelPath)).
													Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
												if hit.Date != "" {
													ui.Text(hit.Date).
														Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.Shrink(0))
												}
											})
											snip := centerSearchSnippet(hit.Snippet, qSig.Peek(), 40)
											if hit.LineNum > 0 {
												snip = fmt.Sprintf("第 %d 行 · %s", hit.LineNum, snip)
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
