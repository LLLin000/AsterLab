package resultgrid

import (
	"fmt"
	"strconv"
	"strings"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const rowHeaderColID = "__row_header__"

// View renders the grid using MyGo's native virtualized ui.Table with Frozen
// RowHeader labels, rectangular CellSelect, and spreadsheet-style TypeToEdit,
// while keeping all draft and selection state synced in Grid.
func View(g *Grid, opts Options) {
	if g == nil {
		return
	}
	host, pool := g.ensureUI()
	host.Render(func() {
		renderGridView(g, pool, opts)
	})
}

func cellStatusLabel(status string) string {
	switch status {
	case "raw":
		return "原始"
	case "derived":
		return "派生"
	case "missing", "":
		return "缺失"
	case "invalid":
		return "无效"
	case "undetected":
		return "未检出"
	default:
		return status
	}
}

func dataColID(col int) string {
	return fmt.Sprintf("col-%d", col)
}

func renderGridView(g *Grid, pool *kit.SignalPool, opts Options) {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())

	colWidth := float32(tok.Spacing48)*2 + float32(tok.Spacing16)
	if opts.FullWidth {
		colWidth = 0
	}

	cols := make([]ui.TableColumn, 0, len(g.Schema.ColumnLabels)+1)
	// NOTE: In mygo@v1.0.0-beta.14, combining Frozen:true with EditableText/TypeToEdit
	// causes tableWrap's Placer (flagVirtual) to short-circuit editable.go:rowEditHostOf,
	// preventing data cells from registering with the TypeToEdit host. Keep RowHeader+Fixed
	// here so spreadsheet CellSelect + TypeToEdit work reliably across all data columns.
	cols = append(cols, ui.TableColumn{
		ID:        rowHeaderColID,
		Title:     "#",
		Width:     float32(tok.Spacing48),
		Fixed:     true,
		RowHeader: true,
	})
	colIndexByID := make(map[string]int, len(g.Schema.ColumnLabels))
	for cIdx, label := range g.Schema.ColumnLabels {
		id := dataColID(cIdx)
		colIndexByID[id] = cIdx
		cols = append(cols, ui.TableColumn{
			ID:       id,
			Title:    label,
			Width:    colWidth,
			MinWidth: float32(tok.Spacing48) + float32(tok.Spacing24),
		})
	}

	rowIndices := make([]int, len(g.Schema.RowLabels))
	for i := range rowIndices {
		rowIndices[i] = i
	}

	selectedRows := ui.NewSet[int]()
	selectedCols := ui.NewSignal(ui.ColumnRange{})
	if g.Rows() > 0 && g.Columns() > 0 {
		rLo, rHi := min(g.Selection.StartRow, g.Selection.EndRow), max(g.Selection.StartRow, g.Selection.EndRow)
		for r := rLo; r <= rHi && r < g.Rows(); r++ {
			selectedRows.Add(r)
		}
		cLo, cHi := min(g.Selection.StartColumn, g.Selection.EndColumn), max(g.Selection.StartColumn, g.Selection.EndColumn)
		if cLo >= 0 && cHi < g.Columns() {
			selectedCols.Set(ui.ColumnRange{
				Anchor: dataColID(cLo),
				Cursor: dataColID(cHi),
			})
		}
	}

	// Keep Grid.Selection synchronized with native ui.Table CellSelect + SelectMany state.
	ui.Effect(func() {
		keys := selectedRows.Keys()
		cr := selectedCols.Get()
		if len(keys) == 0 || g.Columns() == 0 {
			return
		}
		minR, maxR := keys[0], keys[0]
		for _, k := range keys[1:] {
			if k < minR {
				minR = k
			}
			if k > maxR {
				maxR = k
			}
		}
		minC, maxC := 0, g.Columns()-1
		if !cr.All {
			cA, okA := colIndexByID[cr.Anchor]
			cC, okC := colIndexByID[cr.Cursor]
			switch {
			case okA && okC:
				minC, maxC = min(cA, cC), max(cA, cC)
			case okC:
				minC, maxC = cC, cC
			case okA:
				minC, maxC = cA, cA
			default:
				return
			}
		}
		g.SetSelection(Selection{
			StartRow:    minR,
			StartColumn: minC,
			EndRow:      maxR,
			EndColumn:   maxC,
		})
	})

	assaySig := ui.NewSignal(g.Schema.AssayID)
	errSig := ui.NewSignal(g.Error)
	stateSig := ui.NewSignal(string(g.State))
	hasPreviewSig := ui.NewSignal(g.Preview != nil)
	setErr := func(msg string) {
		g.Error = msg
		if msg != "" {
			g.State = StateError
		}
		errSig.Set(msg)
		stateSig.Set(string(g.State))
	}

	ui.Column().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Padding(float32(tok.Spacing8)),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			hdrTitle := "读数表"
			if len(g.Schema.Fields) > 0 && strings.TrimSpace(g.Schema.Fields[0].Label) != "" {
				hdrTitle = g.Schema.Fields[0].Label
			}
			ui.Text(hdrTitle).Style(
				style.FontSize(float32(tok.TextData)),
				style.FontWeight(style.Semibold),
				style.TextColor(tok.Text),
			)
			ui.Show(func() bool { return stateSig.Get() == string(StateDraft) }, func() {
				ui.Box().Style(style.Width(6), style.Height(6), style.Radius(float32(tok.PillRadius)), style.Background(tok.Warning), style.NoShrink(true))
			})
			ui.Show(func() bool { return stateSig.Get() == string(StateError) }, func() {
				ui.Box().Style(style.Width(6), style.Height(6), style.Radius(float32(tok.PillRadius)), style.Background(tok.Danger), style.NoShrink(true))
			})
			ui.Show(func() bool { return assaySig.Get() != "" }, func() {
				ui.Text(assaySig).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.TextMuted),
				)
			})
			ui.Show(func() bool { return errSig.Get() != "" }, func() {
				ui.Text(errSig).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.Danger),
				)
			})
			ui.Spacer()
			ui.Button("粘贴").OnClick(func() {
				if _, err := g.PasteTSV(c.Clipboard().Text()); err != nil {
					setErr(err.Error())
				} else {
					setErr("")
				}
				g.invalidate()
			})
		})

		ui.Show(hasPreviewSig, func() {
			if g.Preview == nil {
				return
			}
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				message := fmt.Sprintf("粘贴预览：%d × %d（覆盖 %d 格）", g.Preview.Rows, g.Preview.Columns, g.Preview.Overwrites)
				ui.Text(message).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
				if g.ConfirmOverwrite {
					ui.Button("确认覆盖").OnClick(func() {
						if err := g.ConfirmPasteOverwrite(); err != nil {
							setErr(err.Error())
							return
						}
						setErr("")
						g.invalidate()
					})
				} else {
					ui.Button("应用粘贴").OnClick(func() {
						if err := g.CommitPaste(); err != nil {
							setErr(err.Error())
							return
						}
						setErr("")
						g.invalidate()
					})
				}
			})
		})

		var tb *ui.TableElement[int, int]
		tb = ui.Table(rowIndices, func(r int) int { return r }, cols, func(rr int, col int) {
			if col == 0 {
				lbl := ""
				if rr >= 0 && rr < len(g.Schema.RowLabels) {
					lbl = g.Schema.RowLabels[rr]
				}
				ui.Text(lbl).Style(
					style.FontSize(float32(tok.TextData)),
					style.FontWeight(style.Bold),
					style.TextColor(tok.TextMuted),
					style.FontFeatures("tnum"),
					style.SingleLine(true),
				)
				return
			}
			cc := col - 1
			cell, _ := g.CellAt(rr, cc)
			cellSig := pool.String(fmt.Sprintf("cell:%d:%d", rr, cc), g.input(rr, cc))
			statusSig := ui.NewSignal(cellStatusLabel(cell.Status))
			commit := func() {
				raw := strings.TrimSpace(cellSig.Peek())
				*g.input(rr, cc) = raw
				curCell, _ := g.CellAt(rr, cc)
				if raw == "" {
					curCell.Value = nil
					curCell.Status = "missing"
					if err := g.SetCell(curCell); err != nil {
						setErr(err.Error())
						return
					}
					setErr("")
					statusSig.Set(cellStatusLabel(curCell.Status))
					return
				}
				v, err := strconv.ParseFloat(raw, 64)
				if err != nil {
					setErr("请输入有效数值")
					return
				}
				curCell.Value = &v
				curCell.Status = "raw"
				if err := g.SetCell(curCell); err != nil {
					setErr(err.Error())
					return
				}
				setErr("")
				statusSig.Set(cellStatusLabel(curCell.Status))
			}

			ui.Row().Style(
				style.Width(style.Fill),
				style.Align(style.Center),
				style.Gap(float32(tok.Spacing4)),
			).Children(func() {
				ed := ui.EditableText(cellSig).Style(
					style.Grow(1),
					style.MinWidth(0),
					style.FontSize(float32(tok.TextData)),
					style.FontFeatures("tnum"),
					style.TextColor(tok.Text),
				)
				// ui.EditableText fires OnChange only when editing commits (Enter/blur),
				// keeping partial drafts out of the table model. Update banners/status
				// reactively in place without destroying/rebuilding the entire ui.Table.
				ed.OnChange(commit)
				ui.Text(statusSig).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.TextMuted),
					style.SingleLine(true),
					style.NoShrink(true),
				)
			})
		}).
			SelectMany(selectedRows).
			CellSelect(selectedCols).
			CellsStyle(ui.CellsStyle{
				Cell:     tok.Accent.Alpha(0.18),
				CellText: tok.Text,
				Row:      tok.Accent.Alpha(0.06),
				Stripe:   tok.Elevated.Alpha(0.45),
			}).
			TypeToEdit().
			RowLabel(func(r int) string {
				if r >= 0 && r < len(g.Schema.RowLabels) {
					return g.Schema.RowLabels[r]
				}
				return ""
			}).
			OnActivate(func(int) {
				if tb != nil {
					tb.EditChosen()
				}
			})

		tb.Label(g.Schema.ID).Style(
			style.Width(style.Fill),
			style.Grow(1),
			style.MinHeight(0),
			style.Radius(float32(tok.ControlRadius)),
			style.Background(tok.Surface),
			style.BorderWidth(1),
			style.BorderColor(tok.BorderSubtle),
		)
	})

	ui.Shortcut(ui.Cmd, ui.KeyC, func() {
		var lines []string
		for r := min(g.Selection.StartRow, g.Selection.EndRow); r <= max(g.Selection.StartRow, g.Selection.EndRow); r++ {
			line := ""
			for col := min(g.Selection.StartColumn, g.Selection.EndColumn); col <= max(g.Selection.StartColumn, g.Selection.EndColumn); col++ {
				if col > min(g.Selection.StartColumn, g.Selection.EndColumn) {
					line += "\t"
				}
				cell, _ := g.CellAt(r, col)
				if cell.Value != nil {
					line += strconv.FormatFloat(*cell.Value, 'g', -1, 64)
				}
			}
			lines = append(lines, line)
		}
		c.WriteClipboard(stringsJoin(lines, "\n"))
	})
	ui.Shortcut(ui.Cmd, ui.KeyV, func() {
		_, err := g.PasteTSV(c.Clipboard().Text())
		if err != nil {
			setErr(err.Error())
		} else {
			setErr("")
		}
		g.invalidate()
	})
	ui.Shortcut(ui.Cmd, ui.KeyZ, func() {
		if g.Undo() {
			g.invalidate()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyY, func() {
		if g.Redo() {
			g.invalidate()
		}
	})
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func stringsJoin(s []string, sep string) string {
	out := ""
	for i, v := range s {
		if i > 0 {
			out += sep
		}
		out += v
	}
	return out
}
