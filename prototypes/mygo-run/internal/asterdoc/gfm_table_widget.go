package asterdoc

import (
	"fmt"
	"slices"
	"strings"

	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"asterlab-mygo-prototype/internal/theme"
)

// GFMTableCallbacks bridges inline GFM table edits back to the host Markdown editor.
type GFMTableCallbacks struct {
	// OnCommit is invoked atomically whenever a cell edit or structural mutation
	// produces updated pure-Markdown table text to write back into the document.
	OnCommit func(sess *GFMTableSession, serializedMD string)
	// OnExitAbove is invoked when ArrowUp leaves the header row (BOF-safe).
	OnExitAbove func(sess *GFMTableSession)
	// OnExitBelow is invoked when Ctrl/Cmd+Enter or ArrowDown leaves the last row (EOF-safe).
	OnExitBelow func(sess *GFMTableSession)
	// OnEditSource switches this table into raw Markdown source editing.
	OnEditSource func(sess *GFMTableSession)
	// OnToast posts a calm non-blocking toast notice (falls back to ui.Current().AddToast).
	OnToast func(title string, kind string)
}

// GFMTableBlockOptions configures one interactive GFM table editor.Block instance.
type GFMTableBlockOptions struct {
	Ordinal       int
	Line          int
	Dark          bool
	ReadOnly      bool
	MobileCompact bool
	RightClear    float32
	SessionSig    *ui.Signal[*GFMTableSession]
	ScrollState   *ui.ScrollState
	DragSelSig    *ui.Signal[[3]int] // optional [active(0/1), selLo, selHi] from outer live_markdown drag-selection freeze
	Callbacks     GFMTableCallbacks
}

// NewGFMTableBlock constructs a MyGo editor.Block for a GFM table with a strictly
// stable positional Key (`gfm-blk:<ordinal>:<dark>`) and reactive Signal subscription,
// preventing MyGo SetBlocks from destroying the block element or dropping focus/IME
// while typing, hopping cells, adding rows/columns, or sorting.
func NewGFMTableBlock(tok theme.Tokens, opts GFMTableBlockOptions) editor.Block {
	estH := float32(tok.Spacing48) * 2
	if opts.SessionSig != nil {
		if sess := opts.SessionSig.Peek(); sess != nil && sess.Table != nil {
			h := float32(tok.Spacing32) * float32(len(sess.Table.Rows)+2)
			if h > estH {
				estH = h
			}
		}
	}
	return editor.Block{
		Line:        opts.Line,
		Above:       false,
		Height:      estH,
		Interactive: true,
		Label:       "Markdown 表格",
		Key:         GFMTableBlockKey(opts.Ordinal, opts.Dark),
		Content: func(e ui.Element, _ editor.Block) {
			RenderGFMTableEditor(e, tok, opts)
		},
	}
}

// gfmTableController coordinates in-place single-cell editing without firing
// SessionSig on every keystroke so TextInput focus and Chinese IME survive intact.
type gfmTableController struct {
	opts          GFMTableBlockOptions
	liveDraft     string
	liveDirty     bool
	transitioning bool
}

func (ctrl *gfmTableController) session() *GFMTableSession {
	if ctrl == nil || ctrl.opts.SessionSig == nil {
		return nil
	}
	return ctrl.opts.SessionSig.Peek()
}

func (ctrl *gfmTableController) toast(title, kind string) {
	if ctrl != nil && ctrl.opts.Callbacks.OnToast != nil {
		ctrl.opts.Callbacks.OnToast(title, kind)
		return
	}
	if c := ui.Current(); c != nil {
		c.AddToast(ui.Toast{Title: title, Type: kind})
	}
}

// flushDraftIfDirty applies any unsaved draft text into a cloned session and notifies
// OnCommit. Returns (updatedSession, changed).
func (ctrl *gfmTableController) flushDraftIfDirty(base *GFMTableSession) (*GFMTableSession, bool) {
	if base == nil || !base.IsEditing() || !ctrl.liveDirty {
		return base, false
	}
	orig := base.CellValue(base.ActiveRow, base.ActiveCol)
	if ctrl.liveDraft == orig {
		ctrl.liveDirty = false
		base.DraftDirty = false
		return base, false
	}
	updatedTbl, err := ApplyGFMTableMutation(base.Table, TableMutation{
		Kind:  MutSetCell,
		Row:   base.ActiveRow,
		Col:   base.ActiveCol,
		Value: ctrl.liveDraft,
	})
	if err != nil {
		return base, false
	}
	next := base.Clone()
	next.Table = updatedTbl
	next.Draft = ctrl.liveDraft
	next.DraftDirty = false
	next.Rev++
	ctrl.liveDirty = false
	if ctrl.opts.Callbacks.OnCommit != nil {
		ctrl.opts.Callbacks.OnCommit(next, updatedTbl.Raw)
	}
	return next, true
}

func (ctrl *gfmTableController) commitAndSet(next *GFMTableSession, emitCommit bool) {
	if next == nil || ctrl.opts.SessionSig == nil {
		return
	}
	if emitCommit && next.Table != nil && ctrl.opts.Callbacks.OnCommit != nil {
		ctrl.opts.Callbacks.OnCommit(next, next.Table.Raw)
	}
	ctrl.transitioning = true
	ctrl.opts.SessionSig.Set(next)
	ctrl.transitioning = false
}

func (ctrl *gfmTableController) activateCell(row, col int) {
	cur := ctrl.session()
	if cur == nil || cur.ReadOnly || cur.Table == nil {
		return
	}
	cols := len(cur.Table.Headers)
	if cols == 0 || col < 0 || col >= cols || row < GFMRowHeader || row >= len(cur.Table.Rows) {
		return
	}
	if cur.ActiveRow == row && cur.ActiveCol == col {
		return
	}
	base, _ := ctrl.flushDraftIfDirty(cur)
	next := base.Clone()
	next.ActiveRow = row
	next.ActiveCol = col
	next.Draft = next.CellValue(row, col)
	next.DraftDirty = false
	next.Rev++
	ctrl.liveDraft = next.Draft
	ctrl.liveDirty = false
	ctrl.commitAndSet(next, false)
}

func (ctrl *gfmTableController) deactivate(commitDraft bool) {
	cur := ctrl.session()
	if cur == nil || !cur.IsEditing() {
		return
	}
	base := cur
	if commitDraft {
		base, _ = ctrl.flushDraftIfDirty(cur)
	}
	next := base.Clone()
	next.ActiveRow = GFMRowInactive
	next.ActiveCol = -1
	next.Draft = ""
	next.DraftDirty = false
	next.Rev++
	ctrl.liveDraft = ""
	ctrl.liveDirty = false
	ctrl.commitAndSet(next, false)
}

func (ctrl *gfmTableController) applyMutation(mut TableMutation, nextRow, nextCol int, activateAfter bool) {
	cur := ctrl.session()
	if cur == nil || cur.ReadOnly || cur.Table == nil {
		return
	}
	base, _ := ctrl.flushDraftIfDirty(cur)
	updatedTbl, err := ApplyGFMTableMutation(base.Table, mut)
	if err != nil {
		return
	}
	next := base.Clone()
	next.Table = updatedTbl
	next.CloseLine = next.OpenLine + 1 + len(updatedTbl.Rows)
	if mut.Kind == MutSortCol {
		next.SortCol = mut.Col
		next.SortAsc = mut.Ascending
	}
	if activateAfter {
		next.ActiveRow = nextRow
		next.ActiveCol = nextCol
		next.ClampActive()
		if next.IsEditing() {
			next.Draft = next.CellValue(next.ActiveRow, next.ActiveCol)
		} else {
			next.Draft = ""
		}
		next.DraftDirty = false
		ctrl.liveDraft = next.Draft
		ctrl.liveDirty = false
	} else {
		next.ClampActive()
		if next.IsEditing() {
			next.Draft = next.CellValue(next.ActiveRow, next.ActiveCol)
			ctrl.liveDraft = next.Draft
		} else {
			next.Draft = ""
			ctrl.liveDraft = ""
		}
		next.DraftDirty = false
		ctrl.liveDirty = false
	}
	next.Rev++
	ctrl.commitAndSet(next, true)
}

func (ctrl *gfmTableController) toggleSortColumn(col int) {
	cur := ctrl.session()
	if cur == nil || cur.ReadOnly || cur.Table == nil || col < 0 || col >= len(cur.Table.Headers) {
		return
	}
	asc := true
	if cur.SortCol == col {
		asc = !cur.SortAsc
	}
	ctrl.applyMutation(TableMutation{
		Kind:      MutSortCol,
		Col:       col,
		Ascending: asc,
	}, cur.ActiveRow, cur.ActiveCol, cur.IsEditing())
}

func (ctrl *gfmTableController) handleKeyAction(act GFMTableKeyAction, curText string) bool {
	cur := ctrl.session()
	if cur == nil || !cur.IsEditing() || cur.Table == nil {
		return false
	}
	// Sync latest draft text before performing navigation or commit.
	orig := cur.CellValue(cur.ActiveRow, cur.ActiveCol)
	ctrl.liveDraft = curText
	ctrl.liveDirty = curText != orig
	cur.Draft = curText
	cur.DraftDirty = ctrl.liveDirty

	cols := len(cur.Table.Headers)
	rows := len(cur.Table.Rows)
	r, c := cur.ActiveRow, cur.ActiveCol

	switch act {
	case GFMKeyComposingSwallow:
		return true

	case GFMKeyNextCell:
		if c+1 < cols {
			ctrl.activateCell(r, c+1)
			return true
		}
		if r+1 < rows {
			ctrl.activateCell(r+1, 0)
			return true
		}
		// Last cell in the entire table -> auto-append a blank row and focus its first cell.
		ctrl.applyMutation(TableMutation{
			Kind: MutInsertRowBelow,
			Row:  rows - 1,
		}, rows, 0, true)
		return true

	case GFMKeyPrevCell:
		if c > 0 {
			ctrl.activateCell(r, c-1)
			return true
		}
		if r > GFMRowHeader {
			ctrl.activateCell(r-1, cols-1)
			return true
		}
		// Already at header col 0: flush draft and stay cleanly in place.
		if base, changed := ctrl.flushDraftIfDirty(cur); changed {
			ctrl.commitAndSet(base, false)
		}
		return true

	case GFMKeyRowDown:
		if r+1 < rows {
			ctrl.activateCell(r+1, c)
			return true
		}
		// Last row -> auto-append a blank row and focus same column.
		ctrl.applyMutation(TableMutation{
			Kind: MutInsertRowBelow,
			Row:  rows - 1,
		}, rows, c, true)
		return true

	case GFMKeyArrowUp:
		if r > GFMRowHeader {
			ctrl.activateCell(r-1, c)
			return true
		}
		// Header row ArrowUp -> exit cleanly above table (BOF-safe via callback).
		base, _ := ctrl.flushDraftIfDirty(cur)
		ctrl.deactivate(false)
		if ctrl.opts.Callbacks.OnExitAbove != nil {
			ctrl.opts.Callbacks.OnExitAbove(base)
		}
		return true

	case GFMKeyArrowDown:
		if r+1 < rows {
			ctrl.activateCell(r+1, c)
			return true
		}
		// Last row ArrowDown -> exit cleanly below table (EOF-safe via callback).
		base, _ := ctrl.flushDraftIfDirty(cur)
		ctrl.deactivate(false)
		if ctrl.opts.Callbacks.OnExitBelow != nil {
			ctrl.opts.Callbacks.OnExitBelow(base)
		}
		return true

	case GFMKeyExitBelow:
		base, _ := ctrl.flushDraftIfDirty(cur)
		ctrl.deactivate(false)
		if ctrl.opts.Callbacks.OnExitBelow != nil {
			ctrl.opts.Callbacks.OnExitBelow(base)
		}
		return true

	case GFMKeyEscape:
		ctrl.deactivate(true)
		return true

	case GFMKeyDelegateDocUndo:
		return false
	}
	return false
}

func (ctrl *gfmTableController) handlePasteTSV(raw string) bool {
	cur := ctrl.session()
	if cur == nil || cur.ReadOnly || !cur.IsEditing() {
		return false
	}
	if !strings.ContainsAny(raw, "\t\n\r") {
		return false
	}
	tsvRows, ok := ParseClipboardTSV(raw)
	if !ok || len(tsvRows) == 0 {
		return false
	}
	if len(tsvRows) == 1 && len(tsvRows[0]) <= 1 {
		return false
	}
	ctrl.applyMutation(TableMutation{
		Kind:    MutPasteTSVRegion,
		Row:     cur.ActiveRow,
		Col:     cur.ActiveCol,
		TSVRows: tsvRows,
	}, cur.ActiveRow, cur.ActiveCol, true)
	ctrl.toast(fmt.Sprintf("已粘贴 %d × %d 区域", len(tsvRows), len(tsvRows[0])), "success")
	return true
}

// RenderGFMTableEditor renders the interactive in-place GFM table editor inside container e.
// It subscribes reactively to opts.SessionSig so edits never destroy the enclosing editor.Block.
func RenderGFMTableEditor(e ui.Element, tok theme.Tokens, opts GFMTableBlockOptions) {
	if !e.Valid() || opts.SessionSig == nil {
		return
	}
	scrollState := opts.ScrollState
	if scrollState == nil {
		scrollState = ui.NewScrollState()
	}
	ctrl := &gfmTableController{opts: opts}

	e.Style(
		style.Width(style.Fill),
		style.MinWidth(0),
		style.Padding(float32(tok.Spacing8), 0),
	)
	if opts.DragSelSig != nil {
		ui.Watch(opts.DragSelSig.Get, func(_, _ [3]int) {
			if e.Valid() {
				e.Repaint()
			}
		})
		e.DrawOver(func(p *ui.Painter, r ui.Rect) {
			sel := opts.DragSelSig.Peek() // [0]=active(0/1), [1]=selLo, [2]=selHi
			if sel[0] == 0 || sel[2] <= sel[1] {
				return
			}
			sess := opts.SessionSig.Peek()
			if sess == nil {
				return
			}
			if sel[2] > sess.ByteStart && sel[1] <= sess.ByteEnd {
				rad := float32(tok.ControlRadius)
				p.Fill(r, tok.Accent.Alpha(0.18), rad)
				p.Border(r, tok.Accent, 1.5, rad)
			}
		})
	}
	e.Children(func() {
		ui.Dynamic(func() {
			sess := opts.SessionSig.Get()
			if sess == nil || sess.Table == nil || len(sess.Table.Headers) == 0 {
				return
			}
			// Pull current theme tokens dynamically so Light/Dark switches repaint seamlessly.
			curTok := tok
			if c := ui.Current(); c != nil {
				curTok = theme.GetTokens(ui.Untrack(c.Theme))
			}
			renderGFMTableSessionView(curTok, opts, ctrl, sess, scrollState)
		})
	})
}

func renderGFMTableSessionView(
	tok theme.Tokens,
	opts GFMTableBlockOptions,
	ctrl *gfmTableController,
	sess *GFMTableSession,
	scrollState *ui.ScrollState,
) {
	tbl := sess.Table
	editable := !opts.ReadOnly && !sess.ReadOnly
	mobile := opts.MobileCompact
	metrics := computeGFMTableColMetrics(tok, tbl)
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

	// Outer wrapper carries Group() so desktop hover reveals Notion-style edge + bars.
	wrapper := ui.Column().
		Key(fmt.Sprintf("gfm-wrap:%d", opts.Ordinal)).
		Style(
			style.Width(style.Fill),
			style.MinWidth(0),
			style.Margin(float32(tok.Spacing4), opts.RightClear, float32(tok.Spacing4), 0),
			style.Gap(float32(tok.Spacing4)),
		).
		Group()

	wrapper.Children(func() {
		// Top row: [Table Card (Grow 1)] + [Notion Right '+' Column Bar (desktop editable only)]
		ui.Row().Style(
			style.Width(style.Fill),
			style.MinWidth(0),
			style.Align(style.Stretch),
			style.Gap(float32(tok.Spacing4)),
		).Children(func() {
			card := ui.Box().
				Key(fmt.Sprintf("gfm-card:%d", opts.Ordinal)).
				Style(
					style.Position(style.Relative),
					style.Grow(1),
					style.MinWidth(0),
					style.Radius(float32(tok.ControlRadius)),
					style.BorderWidth(1),
					style.BorderColor(tok.Line1),
					style.Background(tok.Surface),
					style.Overflow(style.Clip),
				)
			cardSize := card.Size()

			type resolvedLayoutState struct {
				cols      []float32
				totalW    float32
				overflows bool
			}
			resolvedLayout := ui.NewMemoFunc(func() resolvedLayoutState {
				availW := cardSize.Get().Width - 2
				cols, totalW, over := resolveGFMTableLayout(metrics, availW)
				return resolvedLayoutState{cols: cols, totalW: totalW, overflows: over}
			}, func(a, b resolvedLayoutState) bool {
				return a.totalW == b.totalW && a.overflows == b.overflows && slices.Equal(a.cols, b.cols)
			})

			card.Children(func() {
				ui.ScrollView().
					Key(fmt.Sprintf("gfm-scroll:%d", opts.Ordinal)).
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
								// Header row (Row = GFMRowHeader = -1)
								ui.Row().Role(ui.RoleRow).Style(
									style.Width(style.Fill),
									style.Align(style.Stretch),
									style.Background(tok.Fill2),
								).Children(func() {
									for cIdx, h := range tbl.Headers {
										cIdx, h := cIdx, h
										var al gfmTableAlign
										if cIdx < len(tbl.Aligns) {
											al = tbl.Aligns[cIdx]
										}
										isActive := editable && sess.ActiveRow == GFMRowHeader && sess.ActiveCol == cIdx
										cellAttrs := func() style.Attr {
											st := resolvedLayout.Get()
											cw := metrics.Widths[cIdx]
											if cIdx < len(st.cols) {
												cw = st.cols[cIdx]
											}
											attrs := style.Of(
												style.Width(cw),
												style.NoShrink(true),
												style.Padding(padY, padX),
												style.Align(style.Center),
												style.Justify(style.SpaceBetween),
												style.Gap(float32(tok.Spacing4)),
											)
											if isActive {
												attrs = style.Of(attrs,
													style.Background(tok.Accent.Alpha(0.06)),
													style.BorderWidth(1.5),
													style.BorderColor(tok.Accent),
												)
											} else if editable {
												attrs = style.Of(attrs,
													style.Cursor(style.CursorText),
													style.Hover(style.Background(tok.GhostHover)),
												)
											}
											return attrs
										}
										hdrCell := ui.Row().
											Key(fmt.Sprintf("gfm-hdr:%d:%d", opts.Ordinal, cIdx)).
											Role(ui.RoleColumnHeader).
											Style(style.Dynamic(cellAttrs)).
											Group()
										if editable && !isActive {
											hdrCell.KeepFocus().OnClick(func() {
												ctrl.activateCell(GFMRowHeader, cIdx)
											})
										}
										attachGFMCellContextMenu(hdrCell, ctrl, sess, GFMRowHeader, cIdx, editable)

										hdrCell.Children(func() {
											if isActive {
												renderGFMActiveCellInput(tok, opts, ctrl, sess, GFMRowHeader, cIdx, h, al, true)
											} else {
												ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
													ui.Text(formatGFMCellText(h)).Style(
														style.FontSize(float32(tok.TextMeta)),
														style.FontWeight(style.Semibold),
														style.TextColor(tok.Text),
														cellTextAlign(al),
													)
												})
											}
											// Header scientific sort affordance (always shown if sorted, subtle on hover otherwise).
											if editable && !isActive {
												isSorted := sess.SortCol == cIdx
												sortIcon := lucide.ArrowUpDown()
												iconColor := tok.TextMuted
												if isSorted {
													iconColor = tok.Accent
													if sess.SortAsc {
														sortIcon = lucide.ArrowUp()
													} else {
														sortIcon = lucide.ArrowDown()
													}
												}
												btnAttrs := []style.Attr{
													style.Width(float32(tok.Spacing20)),
													style.Height(float32(tok.Spacing20)),
													style.NoShrink(true),
													style.Align(style.Center),
													style.Justify(style.Center),
													style.Radius(float32(tok.ControlRadius)),
													style.Cursor(style.CursorPointer),
													style.Hover(style.Background(tok.Fill3)),
													ui.Animate(&ui.Transition{Animation: theme.MotionMicroFade, Colors: true, Opacity: true}),
												}
												if !isSorted {
													btnAttrs = append(btnAttrs,
														style.Opacity(0),
														style.GroupHover(style.Opacity(1)),
													)
												}
												sortBtn := ui.Box().
													Key(fmt.Sprintf("gfm-sort:%d:%d", opts.Ordinal, cIdx)).
													Label(fmt.Sprintf("按 %s 排序", strings.TrimSpace(h))).
													KeepFocus().
													Style(btnAttrs...).
													OnClick(func() {
														ctrl.toggleSortColumn(cIdx)
													})
												sortBtn.Children(func() {
													ui.Icon(sortIcon).Style(
														style.Width(float32(tok.Spacing12)),
														style.Height(float32(tok.Spacing12)),
														style.TextColor(iconColor),
													)
												})
											}
										})
									}
								})

								// Body rows (Row = 0..N-1)
								for rIdx, row := range tbl.Rows {
									rIdx, row := rIdx, row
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
											isActive := editable && sess.ActiveRow == rIdx && sess.ActiveCol == cIdx
											cellAttrs := func() style.Attr {
												st := resolvedLayout.Get()
												cw := metrics.Widths[cIdx]
												if cIdx < len(st.cols) {
													cw = st.cols[cIdx]
												}
												attrs := style.Of(
													style.Width(cw),
													style.NoShrink(true),
													style.Padding(padY, padX),
													style.Justify(style.Center),
												)
												if isActive {
													attrs = style.Of(attrs,
														style.Background(tok.Accent.Alpha(0.05)),
														style.BorderWidth(1.5),
														style.BorderColor(tok.Accent),
													)
												} else if editable {
													attrs = style.Of(attrs,
														style.Cursor(style.CursorText),
														style.Hover(style.Background(tok.GhostHover)),
													)
												}
												return attrs
											}
											cellEl := ui.Box().
												Key(fmt.Sprintf("gfm-cell:%d:%d:%d", opts.Ordinal, rIdx, cIdx)).
												Role(ui.RoleCell).
												Style(style.Dynamic(cellAttrs))
											if editable && !isActive {
												cellEl.KeepFocus().OnClick(func() {
													ctrl.activateCell(rIdx, cIdx)
												})
											}
											attachGFMCellContextMenu(cellEl, ctrl, sess, rIdx, cIdx, editable)

											cellEl.Children(func() {
												if isActive {
													renderGFMActiveCellInput(tok, opts, ctrl, sess, rIdx, cIdx, val, al, false)
												} else {
													ui.Text(formatGFMCellText(val)).Style(
														style.FontSize(float32(tok.TextData)),
														style.TextColor(tok.Text),
														style.FontFeatures("tnum"),
														cellTextAlign(al),
													)
												}
											})
										}
									})
								}
							})
					})

				// Left edge fade scrim strictly when overflowing AND scrolled right (X > 1).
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

				// Right edge fade scrim whenever off-screen columns remain to the right.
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
			})

			// Notion-style subtle right-edge '+' column bar (desktop hover reveal).
			if editable && !mobile {
				addColBar := ui.Box().
					Key(fmt.Sprintf("gfm-add-col:%d", opts.Ordinal)).
					Label("添加列").
					KeepFocus().
					Style(
						style.Width(float32(tok.Spacing20)),
						style.NoShrink(true),
						style.Align(style.Center),
						style.Justify(style.Center),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(tok.Fill1.Alpha(0.65)),
						style.Cursor(style.CursorPointer),
						style.Opacity(0),
						style.GroupHover(style.Opacity(1)),
						style.Hover(style.Background(tok.Fill2)),
						ui.Animate(&ui.Transition{Animation: theme.MotionMicroFade, Colors: true, Opacity: true}),
					).
					OnClick(func() {
						newColIdx := len(tbl.Headers)
						ctrl.applyMutation(TableMutation{
							Kind: MutInsertColRight,
							Col:  newColIdx - 1,
						}, GFMRowHeader, newColIdx, true)
					})
				addColBar.Children(func() {
					ui.Icon(lucide.Plus()).Style(
						style.Width(float32(tok.Spacing12)),
						style.Height(float32(tok.Spacing12)),
						style.TextColor(tok.TextMuted),
					)
				})
			}
		})

		// Notion-style subtle bottom-edge '+' row bar (desktop) OR compact micro-pills (mobile focused).
		if editable && !mobile {
			addRowBar := ui.Box().
				Key(fmt.Sprintf("gfm-add-row:%d", opts.Ordinal)).
				Label("添加行").
				KeepFocus().
				Style(
					style.Width(style.Fill),
					style.Height(float32(tok.Spacing20)),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.Fill1.Alpha(0.65)),
					style.Cursor(style.CursorPointer),
					style.Opacity(0),
					style.GroupHover(style.Opacity(1)),
					style.Hover(style.Background(tok.Fill2)),
					ui.Animate(&ui.Transition{Animation: theme.MotionMicroFade, Colors: true, Opacity: true}),
				).
				OnClick(func() {
					newRowIdx := len(tbl.Rows)
					ctrl.applyMutation(TableMutation{
						Kind: MutInsertRowBelow,
						Row:  newRowIdx - 1,
					}, newRowIdx, 0, true)
				})
			addRowBar.Children(func() {
				ui.Icon(lucide.Plus()).Style(
					style.Width(float32(tok.Spacing12)),
					style.Height(float32(tok.Spacing12)),
					style.TextColor(tok.TextMuted),
				)
			})
		} else if editable && mobile && sess.IsEditing() {
			// Mobile (<680dp): quiet bottom-right micro-pills only when this table is active.
			ui.Row().Style(
				style.Width(style.Fill),
				style.Justify(style.End),
				style.Align(style.Center),
				style.Gap(float32(tok.Spacing8)),
			).Children(func() {
				addRowPill := ui.Box().
					Key(fmt.Sprintf("gfm-mob-add-row:%d", opts.Ordinal)).
					Label("加行").
					KeepFocus().
					Style(
						style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
						style.Radius(float32(tok.PillRadius)),
						style.Background(tok.Fill2),
						style.Cursor(style.CursorPointer),
					).
					OnClick(func() {
						newRowIdx := len(tbl.Rows)
						ctrl.applyMutation(TableMutation{
							Kind: MutInsertRowBelow,
							Row:  newRowIdx - 1,
						}, newRowIdx, 0, true)
					})
				addRowPill.Children(func() {
					ui.Text("加行").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
				})

				addColPill := ui.Box().
					Key(fmt.Sprintf("gfm-mob-add-col:%d", opts.Ordinal)).
					Label("加列").
					KeepFocus().
					Style(
						style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
						style.Radius(float32(tok.PillRadius)),
						style.Background(tok.Fill2),
						style.Cursor(style.CursorPointer),
					).
					OnClick(func() {
						newColIdx := len(tbl.Headers)
						ctrl.applyMutation(TableMutation{
							Kind: MutInsertColRight,
							Col:  newColIdx - 1,
						}, GFMRowHeader, newColIdx, true)
					})
				addColPill.Children(func() {
					ui.Text("加列").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
				})
			})
		}
	})
}

func renderGFMActiveCellInput(
	tok theme.Tokens,
	opts GFMTableBlockOptions,
	ctrl *gfmTableController,
	sess *GFMTableSession,
	row, col int,
	initialVal string,
	align gfmTableAlign,
	isHeader bool,
) {
	draftSig := ui.NewSignal(initialVal)
	ctrl.liveDraft = initialVal
	ctrl.liveDirty = false

	fontSz := float32(tok.TextData)
	fontWt := style.Regular
	if isHeader {
		fontSz = float32(tok.TextMeta)
		fontWt = style.Semibold
	}
	textAlignAttr := style.TextAlign(style.Start)
	switch align {
	case gfmAlignCenter:
		textAlignAttr = style.TextAlign(style.Center)
	case gfmAlignRight:
		textAlignAttr = style.TextAlign(style.End)
	}

	ti := ui.TextInputBase(draftSig).
		Placeholder("")
	ti.Key(fmt.Sprintf("gfm-cell-inp:%d:%d:%d", opts.Ordinal, row, col)).
		Label(fmt.Sprintf("单元格 %d,%d", row+2, col+1)).
		Style(
			style.Width(style.Fill),
			style.MinWidth(0),
			style.Padding(0),
			style.Background(style.Transparent),
			style.FontSize(fontSz),
			style.FontWeight(fontWt),
			style.TextColor(tok.Text),
			style.FontFeatures("tnum"),
			textAlignAttr,
		).
		AutoFocus(ui.FocusOptions{PreventScroll: true})

	ti.OnChange(func() {
		nextVal := draftSig.Peek()
		ctrl.liveDraft = nextVal
		ctrl.liveDirty = nextVal != initialVal
		// Mirror draft state onto session in place without triggering SessionSig.Set,
		// keeping the mounted TextInput alive and preserving Chinese IME state.
		sess.Draft = nextVal
		sess.DraftDirty = ctrl.liveDirty
	})

	// Preempt raw leaked navigation/edit keys while Chinese IME composition is active
	// so candidate selection never jumps cells or commits half-composed Pinyin.
	ti.OnKey(func(ev ui.KeyEvent) bool {
		if !ui.Untrack(ti.Composing) {
			return false
		}
		if ev.Mods&(ui.Cmd|ui.Ctrl|ui.Alt) != 0 {
			return false
		}
		switch ev.Key {
		case ui.KeyBackspace, ui.KeyDelete, ui.KeyEnter, ui.KeyEscape, ui.KeyTab,
			ui.KeyUp, ui.KeyDown, ui.KeyLeft, ui.KeyRight,
			ui.KeyHome, ui.KeyEnd, ui.KeyPageUp, ui.KeyPageDown:
			return true
		}
		return false
	})

	ti.OnTextKey(func(k ui.TextKey) bool {
		composing := ui.Untrack(ti.Composing)
		act := ResolveGFMTableKey(sess, k.Key, k.Mods, composing)
		if act == GFMKeyInsertLineBreak {
			start, end := ti.TextSelection()
			ti.ReplaceText(start, end, "<br>")
			nextVal := draftSig.Peek()
			ctrl.liveDraft = nextVal
			ctrl.liveDirty = nextVal != initialVal
			sess.Draft = nextVal
			sess.DraftDirty = ctrl.liveDirty
			return true
		}
		if act == GFMKeyPassThrough || act == GFMKeyDelegateDocUndo {
			return false
		}
		return ctrl.handleKeyAction(act, k.Text())
	})

	ti.OnPaste(func(text string) bool {
		return ctrl.handlePasteTSV(text)
	})

	ti.OnFocus(func(focused bool) {
		if focused || ctrl.transitioning {
			return
		}
		// Only deactivate if this exact cell is still the active one.
		cur := ctrl.session()
		if cur != nil && cur.ActiveRow == row && cur.ActiveCol == col {
			ctrl.deactivate(true)
		}
	})
}

func attachGFMCellContextMenu(target ui.Element, ctrl *gfmTableController, sess *GFMTableSession, row, col int, editable bool) {
	if !target.Valid() || sess == nil || sess.Table == nil {
		return
	}
	tbl := sess.Table
	c := ui.Current()
	asterContextMenu(target, func(m *asterMenu) {
		if editable {
			m.Submenu("行", func(sub *asterMenu) {
				targetRow := row
				if targetRow < 0 {
					targetRow = 0
				}
				sub.Item("上方插行").OnClick(func() {
					ctrl.applyMutation(TableMutation{Kind: MutInsertRowAbove, Row: targetRow}, targetRow, col, true)
				})
				sub.Item("下方插行").OnClick(func() {
					insertAt := row
					if insertAt < 0 {
						insertAt = -1
					}
					ctrl.applyMutation(TableMutation{Kind: MutInsertRowBelow, Row: insertAt}, insertAt+1, col, true)
				})
				if row > 0 {
					sub.Item("上移此行").OnClick(func() {
						ctrl.applyMutation(TableMutation{Kind: MutMoveRow, Row: row, TargetRow: row - 1}, row-1, col, true)
					})
				}
				if row >= 0 && row+1 < len(tbl.Rows) {
					sub.Item("下移此行").OnClick(func() {
						ctrl.applyMutation(TableMutation{Kind: MutMoveRow, Row: row, TargetRow: row + 1}, row+1, col, true)
					})
				}
				if row >= 0 && len(tbl.Rows) > 0 {
					sub.Separator()
					sub.Item("删除此行").OnClick(func() {
						nextR := row
						if nextR >= len(tbl.Rows)-1 {
							nextR = len(tbl.Rows) - 2
						}
						ctrl.applyMutation(TableMutation{Kind: MutDeleteRow, Row: row}, nextR, col, nextR >= GFMRowHeader)
					})
				}
			})

			m.Submenu("列", func(sub *asterMenu) {
				sub.Item("左侧插列").OnClick(func() {
					ctrl.applyMutation(TableMutation{Kind: MutInsertColLeft, Col: col}, row, col, true)
				})
				sub.Item("右侧插列").OnClick(func() {
					ctrl.applyMutation(TableMutation{Kind: MutInsertColRight, Col: col}, row, col+1, true)
				})
				if col > 0 {
					sub.Item("左移此列").OnClick(func() {
						ctrl.applyMutation(TableMutation{Kind: MutMoveCol, Col: col, TargetCol: col - 1}, row, col-1, true)
					})
				}
				if col+1 < len(tbl.Headers) {
					sub.Item("右移此列").OnClick(func() {
						ctrl.applyMutation(TableMutation{Kind: MutMoveCol, Col: col, TargetCol: col + 1}, row, col+1, true)
					})
				}
				sub.Separator()
				sub.Item("左对齐").OnClick(func() {
					ctrl.applyMutation(TableMutation{Kind: MutSetAlign, Col: col, Align: gfmAlignLeft}, row, col, sess.IsEditing())
				})
				sub.Item("居中对齐").OnClick(func() {
					ctrl.applyMutation(TableMutation{Kind: MutSetAlign, Col: col, Align: gfmAlignCenter}, row, col, sess.IsEditing())
				})
				sub.Item("右对齐").OnClick(func() {
					ctrl.applyMutation(TableMutation{Kind: MutSetAlign, Col: col, Align: gfmAlignRight}, row, col, sess.IsEditing())
				})
				sub.Separator()
				sub.Item("升序排序").OnClick(func() {
					ctrl.applyMutation(TableMutation{Kind: MutSortCol, Col: col, Ascending: true}, row, col, sess.IsEditing())
				})
				sub.Item("降序排序").OnClick(func() {
					ctrl.applyMutation(TableMutation{Kind: MutSortCol, Col: col, Ascending: false}, row, col, sess.IsEditing())
				})
				if len(tbl.Headers) > 1 {
					sub.Separator()
					sub.Item("删除此列").OnClick(func() {
						nextC := col
						if nextC >= len(tbl.Headers)-1 {
							nextC = len(tbl.Headers) - 2
						}
						ctrl.applyMutation(TableMutation{Kind: MutDeleteCol, Col: col}, row, nextC, sess.IsEditing())
					})
				}
			})
			m.Separator()
		}

		m.Item("复制 TSV").OnClick(func() {
			cur := ctrl.session()
			srcTbl := tbl
			if cur != nil && cur.Table != nil {
				srcTbl = cur.Table
			}
			tsv := FormatGFMTableAsTSV(srcTbl)
			if tsv == "" || c == nil {
				return
			}
			c.WriteClipboard(tsv)
			ctrl.toast("已复制 TSV", "success")
		})
		m.Item("复制 Markdown").OnClick(func() {
			cur := ctrl.session()
			srcTbl := tbl
			if cur != nil && cur.Table != nil {
				srcTbl = cur.Table
			}
			md := strings.TrimSpace(srcTbl.Raw)
			if md == "" {
				md = SerializeGFMTable(srcTbl)
			}
			if md == "" || c == nil {
				return
			}
			c.WriteClipboard(md)
			ctrl.toast("已复制表格源码", "success")
		})
		if editable && ctrl.opts.Callbacks.OnEditSource != nil {
			m.Item("编辑源码").OnClick(func() {
				cur := ctrl.session()
				base, _ := ctrl.flushDraftIfDirty(cur)
				ctrl.deactivate(false)
				ctrl.opts.Callbacks.OnEditSource(base)
			})
		}
	})
}
