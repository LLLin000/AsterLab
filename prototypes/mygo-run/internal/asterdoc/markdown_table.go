package asterdoc

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

type gfmTableAlign uint8

const (
	gfmAlignLeft gfmTableAlign = iota
	gfmAlignCenter
	gfmAlignRight
)

// gfmTableBlock represents one parsed GitHub Flavored Markdown pipe table slice
// within a Markdown prose string, retaining exact byte offsets [Start, End).
type gfmTableBlock struct {
	Start   int
	End     int
	Raw     string
	Headers []string
	Aligns  []gfmTableAlign
	Rows    [][]string
}

type proseOrTableChunk struct {
	IsTable bool
	Start   int
	End     int
	Text    string
	Table   *gfmTableBlock
}

var (
	reGFMDelimiterCell = regexp.MustCompile(`^:?-{1,}:?$`)
	reGFMInlineBold    = regexp.MustCompile(`\*\*([^*\r\n]+?)\*\*`)
	reGFMInlineCode    = regexp.MustCompile("`([^`\r\n]+?)`")
	reGFMInlineStrike  = regexp.MustCompile(`~~([^~\r\n]+?)~~`)
	reStepTagOpenLine  = regexp.MustCompile(`(?i)^[ \t]*<step(?:[ \t]+[^>\r\n]*)?[ \t]*>[ \t]*$`)
	reStepTagCloseLine = regexp.MustCompile(`(?i)^[ \t]*</step>[ \t]*$`)
	reStepTagSingleLn  = regexp.MustCompile(`(?i)^([ \t]*<step(?:[ \t]+[^>\r\n]*)?[ \t]*>)(.*?)(</step>[ \t]*)$`)
)

// parseGFMPipeRow splits a Markdown table row into trimmed cell texts,
// honoring escaped pipes `\|` and optional leading/trailing outer pipes.
func parseGFMPipeRow(line string) ([]string, bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || !strings.Contains(trimmed, "|") {
		return nil, false
	}
	// Strip outer pipes if present (avoid stripping an escaped trailing `\|`).
	if strings.HasPrefix(trimmed, "|") {
		trimmed = trimmed[1:]
	}
	if strings.HasSuffix(trimmed, "|") && !strings.HasSuffix(trimmed, `\|`) {
		trimmed = trimmed[:len(trimmed)-1]
	}
	var cells []string
	var cur strings.Builder
	escaped := false
	for i := 0; i < len(trimmed); i++ {
		ch := trimmed[i]
		if escaped {
			cur.WriteByte(ch)
			escaped = false
			continue
		}
		if ch == '\\' && i+1 < len(trimmed) && trimmed[i+1] == '|' {
			escaped = true
			continue
		}
		if ch == '|' {
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteByte(ch)
	}
	cells = append(cells, strings.TrimSpace(cur.String()))
	if len(cells) < 2 {
		return nil, false
	}
	return cells, true
}

func parseGFMDelimiterRow(line string) ([]gfmTableAlign, bool) {
	cells, ok := parseGFMPipeRow(line)
	if !ok || len(cells) < 2 {
		return nil, false
	}
	aligns := make([]gfmTableAlign, len(cells))
	for i, raw := range cells {
		c := strings.TrimSpace(raw)
		if !reGFMDelimiterCell.MatchString(c) {
			return nil, false
		}
		left := strings.HasPrefix(c, ":")
		right := strings.HasSuffix(c, ":")
		switch {
		case left && right:
			aligns[i] = gfmAlignCenter
		case right:
			aligns[i] = gfmAlignRight
		default:
			aligns[i] = gfmAlignLeft
		}
	}
	return aligns, true
}

// hasGFMPipeTable quickly detects whether text contains at least one valid GFM
// pipe table outside fenced code blocks.
func hasGFMPipeTable(text string) bool {
	if !strings.Contains(text, "|") || !strings.Contains(text, "-") {
		return false
	}
	chunks := splitProseAroundGFMTables(text)
	for _, ch := range chunks {
		if ch.IsTable {
			return true
		}
	}
	return false
}

// splitProseAroundGFMTables partitions Markdown prose into alternating plain-prose
// slices and parsed GFM pipe tables while strictly respecting fenced code blocks
// and keeping exact byte offsets into text.
func splitProseAroundGFMTables(text string) []proseOrTableChunk {
	if text == "" {
		return nil
	}
	lines := strings.SplitAfter(text, "\n")
	starts := make([]int, len(lines))
	ends := make([]int, len(lines))
	off := 0
	for i, rl := range lines {
		starts[i] = off
		off += len(rl)
		ends[i] = off
	}

	var out []proseOrTableChunk
	proseStart := 0
	inFence := false
	fenceTicks := 0

	flushProse := func(end int) {
		if end <= proseStart {
			return
		}
		out = append(out, proseOrTableChunk{
			IsTable: false,
			Start:   proseStart,
			End:     end,
			Text:    text[proseStart:end],
		})
	}

	for i := 0; i < len(lines); {
		lineText := strings.TrimRight(lines[i], "\r\n")
		trimmed := strings.TrimSpace(lineText)

		if !inFence {
			if tk := countLeadingBackticks(trimmed); tk >= 3 {
				inFence = true
				fenceTicks = tk
				i++
				continue
			}
		} else {
			if isClosingBacktickFence(trimmed, fenceTicks) {
				inFence = false
				fenceTicks = 0
			}
			i++
			continue
		}

		// Detect GFM header row + delimiter row pair.
		if i+1 < len(lines) {
			headers, okH := parseGFMPipeRow(lineText)
			nextText := strings.TrimRight(lines[i+1], "\r\n")
			aligns, okD := parseGFMDelimiterRow(nextText)
			if okH && okD && len(headers) == len(aligns) {
				colCount := len(headers)
				rows := make([][]string, 0, 4)
				j := i + 2
				for j < len(lines) {
					rLine := strings.TrimRight(lines[j], "\r\n")
					rTrim := strings.TrimSpace(rLine)
					if rTrim == "" ||
						countLeadingBackticks(rTrim) >= 3 ||
						rePlainHeadingLine.MatchString(rLine) ||
						reThematicBreakLine.MatchString(rLine) ||
						reStepTagOpenLine.MatchString(rLine) ||
						reStepTagCloseLine.MatchString(rLine) ||
						reStepTagSingleLn.MatchString(rLine) {
						break
					}
					cells, okR := parseGFMPipeRow(rLine)
					if !okR {
						break
					}
					normRow := make([]string, colCount)
					for c := 0; c < colCount && c < len(cells); c++ {
						normRow[c] = cells[c]
					}
					rows = append(rows, normRow)
					j++
				}

				tblStart := starts[i]
				tblEnd := ends[j-1]
				// Keep trailing newline out of table span if followed by more prose so round-trip edits stay clean.
				if tblEnd > tblStart && text[tblEnd-1] == '\n' {
					tblEnd--
					if tblEnd > tblStart && text[tblEnd-1] == '\r' {
						tblEnd--
					}
				}
				flushProse(tblStart)
				out = append(out, proseOrTableChunk{
					IsTable: true,
					Start:   tblStart,
					End:     tblEnd,
					Text:    text[tblStart:tblEnd],
					Table: &gfmTableBlock{
						Start:   tblStart,
						End:     tblEnd,
						Raw:     text[tblStart:tblEnd],
						Headers: headers,
						Aligns:  aligns,
						Rows:    rows,
					},
				})
				proseStart = ends[j-1]
				i = j
				continue
			}
		}
		i++
	}
	flushProse(len(text))
	return out
}

// formatGFMCellText cleans inline Markdown formatting and inline `$...$` LaTeX inside a
// table cell so scientific values (e.g. `$T_{\text{gel}} \approx 31\text{–}33\ ^\circ\text{C}$`)
// render cleanly without raw `$` or `**` markers.
func formatGFMCellText(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "—"
	}
	s = strings.ReplaceAll(s, "<br>", "\n")
	s = strings.ReplaceAll(s, "<br/>", "\n")
	s = strings.ReplaceAll(s, "<br />", "\n")
	s = reGFMInlineBold.ReplaceAllString(s, "$1")
	s = reGFMInlineStrike.ReplaceAllString(s, "$1")
	s = reGFMInlineCode.ReplaceAllString(s, "$1")
	s = reMDInlineMath.ReplaceAllStringFunc(s, func(match string) string {
		if len(match) < 2 {
			return match
		}
		inner := match[1 : len(match)-1]
		if !looksLikeInlineLatex(inner) {
			return match
		}
		pretty := formatLatexInlinePretty(inner)
		if pretty == "" {
			return match
		}
		return pretty
	})
	return FormatDisplayText(s)
}

type gfmTableColMetrics struct {
	Widths   []float32
	Mins     []float32
	SumWidth float32
	SumMin   float32
}

func computeGFMTableColMetrics(tok theme.Tokens, tbl *gfmTableBlock) gfmTableColMetrics {
	cols := len(tbl.Headers)
	if cols == 0 {
		return gfmTableColMetrics{}
	}
	const (
		minColW    float32 = 64
		maxColW    float32 = 220
		minWrapCap float32 = 136
	)
	padX := float32(tok.Spacing12)
	metaSz := float32(tok.TextMeta)
	dataSz := float32(tok.TextData)

	widths := make([]float32, cols)
	mins := make([]float32, cols)

	measure := func(col int, text string, sz float32) {
		disp := formatGFMCellText(text)
		nat := measureInlineTextSpanWidth(disp, sz, false)
		if nat > maxColW {
			nat = maxColW
		}
		if w := nat + 2*padX + 4; w > widths[col] {
			widths[col] = w
		}
		minTok := float32(0)
		for _, f := range strings.Fields(disp) {
			fw := measureInlineTextSpanWidth(f, sz, false)
			if fw > minTok {
				minTok = fw
			}
		}
		if minTok > minWrapCap {
			minTok = minWrapCap
		}
		if mw := minTok + 2*padX + 4; mw > mins[col] {
			mins[col] = mw
		}
	}

	for c, h := range tbl.Headers {
		widths[c] = minColW + 2*padX
		mins[c] = minColW + 2*padX
		measure(c, h, metaSz)
	}
	for _, row := range tbl.Rows {
		for c := 0; c < cols && c < len(row); c++ {
			measure(c, row[c], dataSz)
		}
	}

	var sumW, sumM float32
	for c := 0; c < cols; c++ {
		if mins[c] > widths[c] {
			mins[c] = widths[c]
		}
		if math.IsNaN(float64(widths[c])) {
			widths[c] = minColW + 2*padX
		}
		if math.IsNaN(float64(mins[c])) {
			mins[c] = minColW + 2*padX
		}
		sumW += widths[c]
		sumM += mins[c]
	}
	return gfmTableColMetrics{
		Widths:   widths,
		Mins:     mins,
		SumWidth: sumW,
		SumMin:   sumM,
	}
}

const gfmTableFadeScrimWidth float32 = 20

// resolveGFMTableLayout computes wrap-first, scroll-second per-column widths for availW:
//   - availW <= 0 (before first layout pass): uses natural Widths so overflowing tables
//     immediately establish horizontal scroll bounds on frame 1.
//   - SumWidth <= availW: expands columns proportionally to fill the table card cleanly.
//   - SumMin <= availW < SumWidth: shrinks columns proportionally toward Mins so all
//     columns wrap cleanly inside the viewport with zero clipping and zero scroll.
//   - SumMin > availW: preserves readable Mins and activates horizontal scrolling.
func resolveGFMTableLayout(metrics gfmTableColMetrics, availW float32) (colWidths []float32, totalW float32, overflows bool) {
	cols := len(metrics.Widths)
	if cols == 0 {
		return nil, 0, false
	}
	out := make([]float32, cols)
	if availW <= 0 {
		copy(out, metrics.Widths)
		return out, metrics.SumWidth, false
	}
	if metrics.SumWidth <= availW {
		if metrics.SumWidth <= 0 {
			each := availW / float32(cols)
			for i := range out {
				out[i] = each
			}
			return out, availW, false
		}
		scale := availW / metrics.SumWidth
		var acc float32
		for i := range out {
			if i == cols-1 {
				out[i] = availW - acc
			} else {
				out[i] = float32(math.Floor(float64(metrics.Widths[i] * scale)))
				acc += out[i]
			}
		}
		return out, availW, false
	}
	if metrics.SumMin <= availW {
		denom := metrics.SumWidth - metrics.SumMin
		ratio := float32(0)
		if denom > 0 {
			ratio = (availW - metrics.SumMin) / denom
		}
		var acc float32
		for i := range out {
			if i == cols-1 {
				out[i] = availW - acc
			} else {
				w := metrics.Mins[i] + ratio*(metrics.Widths[i]-metrics.Mins[i])
				out[i] = float32(math.Floor(float64(w)))
				acc += out[i]
			}
		}
		return out, availW, false
	}
	copy(out, metrics.Mins)
	return out, metrics.SumMin, true
}

// shouldShowGFMTableEdgeFades gates horizontal table edge fade cues strictly on real
// scroll state so Column 1 is never washed out at rest (scrollX <= 1) and the right-edge
// cue stays visible whenever off-screen columns remain to the right.
func shouldShowGFMTableEdgeFades(scrollX, maxX float32) (showLeft, showRight bool) {
	if math.IsNaN(float64(scrollX)) || math.IsNaN(float64(maxX)) || maxX <= 1 {
		return false, false
	}
	return scrollX > 1, scrollX < maxX-1
}

func paintGFMTableEdgeFade(p *ui.Painter, b ui.Rect, base style.Color, fromLeft bool) {
	if b.W <= 0 || b.H <= 0 {
		return
	}
	const steps = 10
	stepW := b.W / float32(steps)
	for i := 0; i < steps; i++ {
		t := float32(i+1) / float32(steps)
		if fromLeft {
			t = float32(steps-i) / float32(steps)
		}
		alpha := t * t * 0.90
		x := b.X + float32(i)*stepW
		w := stepW + 0.5
		if i == steps-1 {
			w = b.X + b.W - x
		}
		p.Fill(ui.Rect{X: x, Y: b.Y, W: w, H: b.H}, base.Alpha(alpha), 0)
	}
}

func (v *View) ensureGFMTableScroll(tableKey string) *ui.ScrollState {
	if v == nil {
		return ui.NewScrollState()
	}
	if v.gfmTableScrolls == nil {
		v.gfmTableScrolls = map[string]*ui.ScrollState{}
	}
	st := v.gfmTableScrolls[tableKey]
	if st == nil {
		st = ui.NewScrollState()
		v.gfmTableScrolls[tableKey] = st
	}
	return st
}

// formatGFMTableAsTSV serializes a parsed GFM pipe table into clean tab-separated
// values suitable for direct paste into Excel, GraphPad Prism, or Origin.
func formatGFMTableAsTSV(tbl *gfmTableBlock) string {
	if tbl == nil || len(tbl.Headers) == 0 {
		return ""
	}
	cleanCell := func(raw string) string {
		s := strings.TrimSpace(raw)
		if s == "" {
			return ""
		}
		s = formatGFMCellText(s)
		s = strings.ReplaceAll(s, "\t", " ")
		s = strings.ReplaceAll(s, "\r\n", " ")
		s = strings.ReplaceAll(s, "\n", " ")
		s = strings.ReplaceAll(s, "\r", " ")
		return strings.TrimSpace(s)
	}
	cols := len(tbl.Headers)
	lines := make([]string, 0, 1+len(tbl.Rows))
	hdrs := make([]string, cols)
	for i, h := range tbl.Headers {
		hdrs[i] = cleanCell(h)
	}
	lines = append(lines, strings.Join(hdrs, "\t"))
	for _, row := range tbl.Rows {
		cells := make([]string, cols)
		for i := 0; i < cols; i++ {
			if i < len(row) {
				cells[i] = cleanCell(row[i])
			}
		}
		lines = append(lines, strings.Join(cells, "\t"))
	}
	return strings.Join(lines, "\n")
}

// renderGFMPipeTableWidget draws a calm, wrap-first / scroll-second styled Markdown table
// matching AsterLab's pure-paper design system (header tint, 1px hairlines, alternating
// soft stripes, proportional wrapping cells, horizontal ScrollView + thin visible scrollbar
// + subtle edge-fade cues when wider than viewport, and hover click-to-edit in Design mode).
func (v *View) renderGFMPipeTableWidget(tok theme.Tokens, tableKey string, tbl *gfmTableBlock, editable bool, onEdit func()) {
	if tbl == nil || len(tbl.Headers) == 0 {
		return
	}
	c := ui.Current()
	metrics := computeGFMTableColMetrics(tok, tbl)
	scrollState := v.ensureGFMTableScroll(tableKey)
	padX := float32(tok.Spacing12)
	padY := float32(tok.Spacing8) * 0.75

	cellTextAlign := func(a gfmTableAlign) style.Attr {
		switch a {
		case gfmAlignCenter:
			return style.TextAlign(style.Center)
		case gfmAlignRight:
			return style.TextAlign(style.End)
		default:
			return style.TextAlign(style.Start)
		}
	}

	rightClear := float32(0)
	if !v.MobileCompact && !v.ShowRightSidenotes {
		// Reserve clearance from the floating right-edge `• 材料` bookmark tab when the centered
		// 860px doc canvas comes within 48px of the right edge of the viewport.
		if v.ContainerWidth == 0 || (v.ContainerWidth-min(v.ContainerWidth, float32(860)))/2 < float32(tok.Spacing48) {
			rightClear = float32(tok.Spacing48)
		}
	}

	outer := ui.Box().Key("gfm-tbl:" + tableKey).Style(
		style.Position(style.Relative),
		style.Width(style.Fill),
		style.MinWidth(0),
		style.Margin(float32(tok.Spacing4), rightClear, float32(tok.Spacing4), 0),
		style.Radius(float32(tok.ControlRadius)),
		style.BorderWidth(1),
		style.BorderColor(tok.Line1),
		style.Background(tok.Surface),
		style.Overflow(style.Clip),
	).Group()
	asterContextMenu(outer, func(m *asterMenu) {
		m.Item("复制为 TSV（贴 Excel / Prism）").OnClick(func() {
			tsv := formatGFMTableAsTSV(tbl)
			if tsv == "" || c == nil {
				return
			}
			c.WriteClipboard(tsv)
			c.AddToast(ui.Toast{Title: "已复制为 TSV", Type: "success"})
		})
		m.Item("复制 Markdown").OnClick(func() {
			rawMD := strings.TrimSpace(tbl.Raw)
			if rawMD == "" || c == nil {
				return
			}
			c.WriteClipboard(rawMD)
			c.AddToast(ui.Toast{Title: "已复制 Markdown 表格", Type: "success"})
		})
	})
	outer.Selectable()
	outerSize := outer.Size()

	type resolvedTableState struct {
		cols      []float32
		totalW    float32
		overflows bool
	}
	resolvedLayout := ui.NewMemoFunc(func() resolvedTableState {
		availW := outerSize.Get().Width - 2
		cols, totalW, over := resolveGFMTableLayout(metrics, availW)
		return resolvedTableState{cols: cols, totalW: totalW, overflows: over}
	}, func(a, b resolvedTableState) bool {
		return a.totalW == b.totalW && a.overflows == b.overflows && slices.Equal(a.cols, b.cols)
	})

	outer.Children(func() {
		ui.ScrollView().
			Key("gfm-tbl-scroll:" + tableKey).
			TrackScroll(scrollState).
			ScrollbarAxes(true, false).
			KeepScrollbars(true).
			ScrollbarStyle(ui.ScrollbarStyle{
				TrackWidth: 8,
				ThumbWidth: 4,
				MinLength:  28,
				Thumb:      tok.Text.Alpha(0.30),
				Hover:      tok.Text.Alpha(0.48),
				Active:     tok.Text.Alpha(0.66),
			}).
			Style(
				style.Direction(style.Horizontal),
				style.Overflow(style.ScrollX),
				style.Width(style.Fill),
				style.MinWidth(0),
				style.AlignSelf(style.Stretch),
				style.Align(style.Start),
			).
			Children(func() {
				ui.Column().
					Role(ui.RoleTable).
					Style(style.Dynamic(func() style.Attr {
						st := resolvedLayout.Get()
						attrs := style.Of(style.Width(st.totalW), style.NoShrink(true))
						if st.overflows || scrollState.MaxX() > 1 {
							attrs = style.Of(attrs, style.Padding(0, 0, float32(tok.Spacing8), 0))
						}
						return attrs
					})).
					Children(func() {
						// Header row
						ui.Row().Role(ui.RoleRow).Style(
							style.Width(style.Fill),
							style.Align(style.Stretch),
							style.Background(tok.Fill2),
						).Children(func() {
							for cIdx, h := range tbl.Headers {
								cIdx := cIdx
								var al gfmTableAlign
								if cIdx < len(tbl.Aligns) {
									al = tbl.Aligns[cIdx]
								}
								ui.Box().Role(ui.RoleColumnHeader).Style(style.Dynamic(func() style.Attr {
									st := resolvedLayout.Get()
									cw := metrics.Widths[cIdx]
									if cIdx < len(st.cols) {
										cw = st.cols[cIdx]
									}
									return style.Of(
										style.Width(cw),
										style.NoShrink(true),
										style.Padding(padY, padX),
										style.Justify(style.Center),
									)
								})).Children(func() {
									ui.Text(formatGFMCellText(h)).Style(
										style.FontSize(float32(tok.TextMeta)),
										style.FontWeight(style.Semibold),
										style.TextColor(tok.Text),
										cellTextAlign(al),
									)
								})
							}
						})

						// Body rows
						for rIdx, row := range tbl.Rows {
							ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Line1))
							rowBg := style.Transparent
							if rIdx%2 == 1 {
								rowBg = tok.Fill1.Alpha(0.28)
							}
							ui.Row().Role(ui.RoleRow).Style(
								style.Width(style.Fill),
								style.Align(style.Stretch),
								style.Background(rowBg),
							).Children(func() {
								for cIdx := 0; cIdx < len(tbl.Headers); cIdx++ {
									cIdx := cIdx
									val := ""
									if cIdx < len(row) {
										val = row[cIdx]
									}
									var al gfmTableAlign
									if cIdx < len(tbl.Aligns) {
										al = tbl.Aligns[cIdx]
									}
									ui.Box().Role(ui.RoleCell).Style(style.Dynamic(func() style.Attr {
										st := resolvedLayout.Get()
										cw := metrics.Widths[cIdx]
										if cIdx < len(st.cols) {
											cw = st.cols[cIdx]
										}
										return style.Of(
											style.Width(cw),
											style.NoShrink(true),
											style.Padding(padY, padX),
											style.Justify(style.Start),
										)
									})).Children(func() {
										ui.Text(formatGFMCellText(val)).Style(
											style.FontSize(float32(tok.TextData)),
											style.TextColor(tok.Text),
											style.FontFeatures("tnum"),
											cellTextAlign(al),
										)
									})
								}
							})
						}
					})
			})

		// Subtle left-edge fade cue strictly when overflowing AND scrolled right (X > 1).
		ui.Show(func() bool {
			showLeft, _ := shouldShowGFMTableEdgeFades(scrollState.X(), scrollState.MaxX())
			return showLeft
		}, func() {
			ui.Box().
				IgnoreInput(true).
				AccessHidden(true).
				Style(
					style.Position(style.Absolute),
					style.Top(0),
					style.Bottom(0),
					style.Left(0),
					style.Width(gfmTableFadeScrimWidth),
				).
				Draw(func(p *ui.Painter, b ui.Rect) {
					showLeft, _ := shouldShowGFMTableEdgeFades(scrollState.X(), scrollState.MaxX())
					if !showLeft {
						return
					}
					paintGFMTableEdgeFade(p, b, tok.Surface, true)
				})
		})

		// Subtle right-edge fade cue whenever off-screen columns remain to the right.
		ui.Show(func() bool {
			_, showRight := shouldShowGFMTableEdgeFades(scrollState.X(), scrollState.MaxX())
			return showRight
		}, func() {
			ui.Box().
				IgnoreInput(true).
				AccessHidden(true).
				Style(
					style.Position(style.Absolute),
					style.Top(0),
					style.Bottom(0),
					style.Right(0),
					style.Width(gfmTableFadeScrimWidth),
				).
				Draw(func(p *ui.Painter, b ui.Rect) {
					_, showRight := shouldShowGFMTableEdgeFades(scrollState.X(), scrollState.MaxX())
					if !showRight {
						return
					}
					paintGFMTableEdgeFade(p, b, tok.Surface, false)
				})
		})

		if editable && onEdit != nil {
			editBtn := ui.ButtonBase().Key("gfm-tbl-edit:"+tableKey).
				Label("编辑表格").
				Style(
					style.Position(style.Absolute),
					style.Top(float32(tok.Spacing4)),
					style.Right(float32(tok.Spacing4)),
					style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.Surface.Alpha(0.92)),
					style.BorderWidth(1),
					style.BorderColor(tok.BorderSubtle),
					style.Opacity(0),
					style.GroupHover(style.Opacity(1)),
					style.Hover(style.Background(tok.Elevated)),
					ui.Animate(&ui.Transition{Animation: theme.MotionMicroFade, Colors: true, Opacity: true}),
				).
				OnClick(onEdit)
			editBtn.Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Icon(lucide.Pencil()).Style(style.Width(float32(tok.Spacing12)), style.Height(float32(tok.Spacing12)), style.TextColor(tok.TextMuted))
					ui.Text("编辑表格").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
				})
			})
		}

		ui.Show(func() bool {
			return resolvedLayout.Get().overflows || scrollState.MaxX() > 1
		}, func() {
			ui.Row().Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing12)),
				style.Background(tok.Fill1.Alpha(0.35)),
				style.Align(style.Center),
				style.Justify(style.End),
			).Children(func() {
				ui.Textf("← 左右滑动查看全部 %d 列 →", len(tbl.Headers)).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.TextMuted),
					style.FontFeatures("tnum"),
					style.SingleLine(true),
				)
			})
		})
	})
}

// renderProseWithGFMTables renders a Markdown prose segment that contains one or more
// GFM pipe tables by alternating native live-Markdown prose editors and calm styled
// scrollable tables (with click-to-edit raw Markdown support in Design mode).
func (v *View) renderProseWithGFMTables(
	key string,
	a11yLabel string,
	norm string,
	docOffset int,
	readOnly bool,
	allowCheckToggle bool,
	placeholder string,
	stepID string,
	isTail bool,
	onCommit func(nextText string) (ownedSource string),
	onBlur func(curText string),
) {
	c := ui.Current()
	tok := theme.GetTokens(ui.Untrack(c.Theme))
	chunks := splitProseAroundGFMTables(norm)
	if len(chunks) == 0 {
		return
	}
	curFull := norm
	ui.Column().Key("gfm-prose-wrap:" + key).Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		for ci, ch := range chunks {
			ci, ch := ci, ch
			chunkKey := fmt.Sprintf("gfm-prose:%s:%d", key, ci)
			subCommit := func(nextChunk string) string {
				if onCommit == nil || ch.Start < 0 || ch.End > len(curFull) || ch.Start > ch.End {
					return ""
				}
				nextAll := curFull[:ch.Start] + nextChunk + curFull[ch.End:]
				delta := len(nextChunk) - (ch.End - ch.Start)
				ch.End += delta
				curFull = nextAll
				return onCommit(nextAll)
			}
			if !ch.IsTable {
				txt := strings.Trim(ch.Text, "\r\n")
				if strings.TrimSpace(txt) == "" && !(isTail && ci == len(chunks)-1 && !readOnly) {
					continue
				}
				trimStart := ch.Start
				for trimStart < ch.End && (norm[trimStart] == '\r' || norm[trimStart] == '\n') {
					trimStart++
				}
				trimEnd := ch.End
				for trimEnd > trimStart && (norm[trimEnd-1] == '\r' || norm[trimEnd-1] == '\n') {
					trimEnd--
				}
				subText := norm[trimStart:trimEnd]
				leadSep := norm[ch.Start:trimStart]
				trailSep := norm[trimEnd:ch.End]
				v.renderLiveMarkdownSegmentFull(
					chunkKey,
					a11yLabel,
					subText,
					docOffset+trimStart,
					readOnly,
					allowCheckToggle,
					placeholder,
					stepID,
					isTail && ci == len(chunks)-1,
					func(nextSub string) string {
						return subCommit(leadSep + nextSub + trailSep)
					},
					onBlur,
				)
				continue
			}

			tblKey := fmt.Sprintf("%s:tbl:%d", key, ci)
			if !readOnly && v.editingGFMTableKey == tblKey {
				ui.Column().Key("gfm-tbl-ed:"+tblKey).Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.Elevated.Alpha(0.5)),
					style.BorderWidth(1),
					style.BorderColor(tok.Border),
					style.Gap(float32(tok.Spacing4)),
				).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
						ui.Text("编辑 Markdown 表格").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted))
						doneBtn := ui.ButtonBase().Key("gfm-tbl-done:"+tblKey).Label("完成表格编辑").
							Style(style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg)).
							OnClick(func() {
								v.editingGFMTableKey = ""
								v.invalidate()
							})
						doneBtn.Children(func() {
							ui.Text("完成").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.Accent), style.SingleLine(true))
						})
					})
					v.renderLiveMarkdownSegmentFull(
						"gfm-raw:"+tblKey,
						"Markdown 表格源码",
						ch.Text,
						docOffset+ch.Start,
						false,
						false,
						"",
						stepID,
						false,
						subCommit,
						func(_ string) {
							if v.editingGFMTableKey == tblKey {
								v.editingGFMTableKey = ""
								v.invalidate()
							}
						},
					)
				})
				continue
			}

			v.renderGFMPipeTableWidget(tok, tblKey, ch.Table, !readOnly, func() {
				v.editingGFMTableKey = tblKey
				v.pendingFocusLiveKey = "gfm-raw:" + tblKey
				v.invalidate()
			})
		}
	})
}

var reStandaloneStepTitle = regexp.MustCompile(`(?i)^(?:步骤\s*[0-9一二三四五六七八九十百]+|step\s*[0-9]+)$`)

// titleHasLeadingStepNumber reports whether a step heading title already begins with
// an explicit step ordinal prefix such as "1. ", "1、", "1) ", "1）", "2.1 ", "01 ",
// "二、", "步骤 1", "步骤 1：", or "Step 1:" — never matching scientific quantities like
// "48 h 成熟生物膜", "37°C 孵育", "5% 脱脂奶粉", "100 mL PBS", or "24 小时培养".
func titleHasLeadingStepNumber(title string) bool {
	t := strings.TrimSpace(title)
	if t == "" {
		return false
	}
	if reStandaloneStepTitle.MatchString(t) {
		return true
	}
	return LeadingStepNumberPrefixLen(t) > 0
}
