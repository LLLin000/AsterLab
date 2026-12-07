package resultgrid

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	plateui "asterlab-mygo-prototype/internal/uikit/plate"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// PlateView renders a grid as a well plate instead of a spreadsheet. The grid
// stays the only data source; selection and the pending edit live in Grid.
//
// The layout follows the plate-map pattern used by Benchling and Labii: row and
// column headers around a square well matrix, a single selected well with a
// numeric editor, a status legend, and recorded/missing counts in the header.
func PlateView(g *Grid) {
	if g == nil || g.Rows() == 0 || g.Columns() == 0 {
		return
	}
	host, pool := g.ensureUI()
	host.Render(func() {
		renderPlateView(g, pool)
	})
}

func renderPlateView(g *Grid, pool *kit.SignalPool) {
	c := ui.Current()
	if g == nil || g.Rows() == 0 || g.Columns() == 0 {
		return
	}
	t := c.Theme()
	tokens := theme.GetTokens(t)
	rows, cols := g.Rows(), g.Columns()

	field := Field{Key: "value", Label: "读数"}
	if len(g.Schema.Fields) > 0 {
		field = g.Schema.Fields[0]
	}
	recorded, missing, excluded, invalid := 0, 0, 0, 0
	sum := 0.0
	for _, cell := range g.Cells {
		switch {
		case cell.Status == "excluded":
			excluded++
		case cell.Value == nil:
			missing++
		default:
			if cell.Status == "invalid" {
				invalid++
			}
			recorded++
			sum += *cell.Value
		}
	}
	mean := 0.0
	if recorded > 0 {
		mean = sum / float64(recorded)
	}

	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
			ui.Column().Style(style.Gap(1)).Children(func() {
				// TODO(mygo 1.0): .FontSize(t.Rem(.95)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(plateLabel(rows, cols)).Style(style.FontSize(t.Rem(.95)), style.FontWeight(style.Bold), style.TextColor(style.Palette.Text))
				// TODO(mygo 1.0): .FontSize(t.Rem(.72)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("%s · %s (%s)", g.Schema.ID, field.Label, field.Unit).
					Style(style.FontSize(t.Rem(.72)), style.TextColor(style.Palette.TextMuted))
			})
			ui.Spacer()
			countChip(fmt.Sprintf("已记录 %d", recorded), tokens.SuccessBg, tokens.SuccessText, t)
			countChip(fmt.Sprintf("缺失 %d", missing), tokens.NeutralBg, tokens.NeutralText, t)
			if excluded > 0 {
				countChip(fmt.Sprintf("排除 %d", excluded), tokens.WarningBg, tokens.WarningText, t)
			}
			if invalid > 0 {
				countChip(fmt.Sprintf("无效 %d", invalid), tokens.DangerBg, tokens.DangerText, t)
			}
			if recorded > 0 {
				// TODO(mygo 1.0): .FontSize(t.Rem(.72)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("均值 %.3g", mean).Style(style.FontSize(t.Rem(.72)), style.TextColor(style.Palette.
					TextMuted), style.FontFeatures("tnum"))
			}
			ui.Button("粘贴").OnClick(func() {
				pasteClipboard(g)
			})
		})

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if g.Preview != nil {
			// TODO(mygo 1.0): .Background(tokens.WarningBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Padding(6, 10), style.Radius(6), style.Background(tokens.WarningBg), style.Align(style.Center), style.Gap(t.Space(1.5))).Children(func() {
				// TODO(mygo 1.0): .FontSize(t.Rem(.74)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tokens.WarningText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("粘贴预览：%d × %d，覆盖 %d 个孔位",
					g.Preview.Rows, g.Preview.Columns, g.Preview.Overwrites).
					Style(style.FontSize(t.Rem(.74)), style.TextColor(tokens.WarningText))
				ui.Spacer()
				label := "应用粘贴"
				if g.ConfirmOverwrite {
					label = "确认覆盖"
				}
				ui.Button(label).OnClick(func() {
					var err error
					if g.ConfirmOverwrite {
						err = g.ConfirmPasteOverwrite()
					} else {
						err = g.CommitPaste()
					}
					if err != nil {
						setGridError(g, err)
					}
					g.invalidate()
				})
				ui.Button("取消").OnClick(func() {
					g.Preview, g.ConfirmOverwrite = nil, false
					g.invalidate()
				})
			})
		}

		legendRow(g, t, tokens)

		// UX-P4, UX-P3, UX-DESIGN: a 1D container (tube rack, animal-number
		// sequence) reads as a lane strip, not a plate matrix. The strip
		// shares the 2D status palette and the same Grid data source.
		if rows == 1 || cols == 1 {
			drawRack(g, t, tokens)
		} else {
			drawPlate(g, t, tokens)
		}

		selectedEditor(g, pool, t, tokens, field)
	})
}

func plateLabel(rows, cols int) string {
	// A single row or column is a 1D container (tube rack, animal-number
	// sequence, Core Lane<N>), not a plate: it reads by tube count even
	// when the count matches a plate format (UX-P4). Standard labware
	// reads by well count; unknown 2D geometries keep raw dimensions.
	if (rows == 1 || cols == 1) && rows*cols > 1 {
		return fmt.Sprintf("%d 管架", rows*cols)
	}
	switch rows * cols {
	case 6, 12, 24, 48, 96, 384:
		return fmt.Sprintf("%d 孔板", rows*cols)
	}
	return fmt.Sprintf("%d × %d 孔板", rows, cols)
}

// drawRack renders a 1D grid through the shared tube-rack widget. Slot order
// is fill order along the single axis and positions are Core canonical
// Lane<N>; the selection maps back onto grid coordinates so the same editor
// below keeps working. Group treatment names follow the grid Blind flag.
func drawRack(g *Grid, t *ui.Theme, tokens theme.Tokens) {
	rows, cols := g.Rows(), g.Columns()
	n := rows * cols
	lanes := make([]plateui.LaneState, 0, n)
	for i := range n {
		r, col := 0, i
		if cols == 1 {
			r, col = i, 0
		}
		cell, _ := g.CellAt(r, col)
		status := cell.Status
		if status == "" {
			status = "missing"
		}
		lanes = append(lanes, plateui.LaneState{
			Position: plateui.LanePosition(i),
			SampleID: cell.SampleID,
			Group:    cell.Group,
			Status:   status,
			HasValue: cell.Value != nil,
		})
	}
	selected := ""
	if g.Selection.StartRow >= 0 && g.Selection.StartColumn >= 0 {
		i := g.Selection.StartRow*cols + g.Selection.StartColumn
		if i >= 0 && i < len(lanes) {
			selected = lanes[i].Position
		}
	}
	plateui.Rack(plateui.RackProps{
		Lanes:       lanes,
		Blind:       g.Blind,
		Selected:    selected,
		Interactive: true,
		OnSelect: func(position string) {
			for i, lane := range lanes {
				if lane.Position != position {
					continue
				}
				r, col := 0, i
				if cols == 1 {
					r, col = i, 0
				}
				if err := g.SelectCell(r, col); err != nil {
					setGridError(g, err)
				}
				g.invalidate()
				return
			}
		},
	})
}
func countChip(label string, bg, fg style.Color, t *ui.Theme) {
	ui.Row().Style(style.Padding(2, 7), style.Radius(5), style.Background(bg)).Children(func() {
		// TODO(mygo 1.0): .FontSize(t.Rem(.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(style.FontSize(t.Rem(.7)), style.FontWeight(style.Bold), style.TextColor(fg))
	})
}

func legendRow(g *Grid, t *ui.Theme, tokens theme.Tokens) {
	groups := map[string]int{}
	for _, cell := range g.Cells {
		if cell.Group != "" {
			groups[cell.Group]++
		}
	}
	names := make([]string, 0, len(groups))
	for name := range groups {
		names = append(names, name)
	}
	sort.Strings(names)

	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
		legendItem(tokens.Accent, "有读数", t)
		legendItem(tokens.Canvas, "缺失", t)
		legendItem(tokens.Warning, "排除", t)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if g.Blind {
			// Run blinding mask: group identity stays hidden, counts stay
			// visible through the recorded/missing chips above.
			// TODO(mygo 1.0): .Background(tokens.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(1), style.Height(12), style.Background(tokens.Border))
			// TODO(mygo 1.0): .FontSize(t.Rem(.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("已设盲 · 分组已隐藏").Style(style.FontSize(t.Rem(.7)), style.TextColor(t.TextMuted))
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(names) > 0 {
			// TODO(mygo 1.0): .Background(tokens.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(1), style.Height(12), style.Background(tokens.Border))
		}
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, name := range names {
			if i >= 5 {
				// TODO(mygo 1.0): .FontSize(t.Rem(.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("+%d 组", len(names)-i).Style(style.FontSize(t.Rem(.7)), style.TextColor(t.TextMuted))
				break
			}
			legendItem(plateui.GroupColor(name, t.Dark), fmt.Sprintf("%s %d", name, groups[name]), t)
		}
	})
}

func legendItem(color style.Color, label string, t *ui.Theme) {
	ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .Border(t.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(8), style.Height(8), style.Radius(4), style.Background(color), style.BorderWidth(1), style.BorderColor(t.Border))
		// TODO(mygo 1.0): .FontSize(t.Rem(.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(style.FontSize(t.Rem(.7)), style.TextColor(t.TextMuted))
	})
}

func drawPlate(g *Grid, t *ui.Theme, tokens theme.Tokens) {
	c := ui.Current()
	rows, cols := g.Rows(), g.Columns()
	const (
		maxCell = float32(30)
		minCell = float32(18)
		gap     = float32(4)
		labelW  = float32(22)
		labelH  = float32(18)
		bottom  = float32(6)
	)
	windowW := c.Size().Peek().Width
	rail := float32(272)
	if windowW > 0 && windowW < 1200 {
		rail = 240
	}
	avail := windowW - 232 - rail - 74
	if windowW <= 0 || avail < 300 {
		avail = 470
	}
	cell := (avail - labelW - 8 - float32(cols-1)*gap) / float32(cols)
	if cell > maxCell {
		cell = maxCell
	}
	if cell < minCell {
		cell = minCell
	}
	plateW := labelW + float32(cols)*cell + float32(cols-1)*gap + 8
	height := labelH + float32(rows)*cell + float32(rows-1)*gap + bottom

	var hoverRow, hoverCol = -1, -1
	hitZone, hitRow, hitCol := "", 0, 0

	drawPlateText := func(p *ui.Painter, x, y float32, str string, sz float32, col style.Color) {
		p.Text(p.ShapeText(str, style.FontSize(sz), 0), x, y, col)
	}
	plate := ui.Box().Style(style.Width(plateW), style.Height(height)).Draw(func(p *ui.Painter, r ui.Rect) {
		x0 := r.X + labelW
		y0 := r.Y + labelH

		sel := g.Selection
		minRow, maxRow := minInt(sel.StartRow, sel.EndRow), maxInt(sel.StartRow, sel.EndRow)
		minCol, maxCol := minInt(sel.StartColumn, sel.EndColumn), maxInt(sel.StartColumn, sel.EndColumn)
		anchorRow, anchorCol := sel.StartRow, sel.StartColumn

		labelSize := t.Rem(.7)
		for col := 0; col < cols; col++ {
			x := x0 + float32(col)*(cell+gap)
			label := g.Schema.ColumnLabels[col]
			full := minRow == 0 && maxRow == rows-1 && col >= minCol && col <= maxCol
			color := t.TextMuted
			if full {
				color = t.Accent
				p.Fill(ui.Rect{X: x + 3, Y: r.Y + labelH - 4, W: cell - 6, H: 2}, t.Accent, 1)
			}
			drawPlateText(p, x+cell/2-textWidth(label, labelSize)/2, r.Y+labelH-7, label, labelSize, color)
		}
		for row := 0; row < rows; row++ {
			y := y0 + float32(row)*(cell+gap)
			label := g.Schema.RowLabels[row]
			full := minCol == 0 && maxCol == cols-1 && row >= minRow && row <= maxRow
			color := t.TextMuted
			if full {
				color = t.Accent
				p.Fill(ui.Rect{X: r.X + labelW - 5, Y: y + 3, W: 2, H: cell - 6}, t.Accent, 1)
			}
			drawPlateText(p, r.X+labelW-12, y+cell/2+labelSize*.36, label, labelSize, color)
		}

		for row := 0; row < rows; row++ {
			for col := 0; col < cols; col++ {
				cellData, _ := g.CellAt(row, col)
				x := x0 + float32(col)*(cell+gap)
				y := y0 + float32(row)*(cell+gap)
				wr := ui.Rect{X: x, Y: y, W: cell, H: cell}
				radius := cell / 2

				fill := tokens.Canvas
				stroke := t.Border
				switch {
				case cellData.Status == "excluded":
					fill = tokens.WarningBg
				case cellData.Status == "invalid":
					fill = tokens.DangerBg
				case cellData.Value != nil:
					fill = tokens.Accent.Alpha(.10)
				}
				inSelection := row >= minRow && row <= maxRow && col >= minCol && col <= maxCol
				if inSelection {
					fill = fill.Mix(tokens.Accent, .10)
				}
				if row == hoverRow && col == hoverCol {
					stroke = tokens.BorderStrong
				}
				p.Fill(wr, fill, radius)
				p.Border(wr, stroke, 1, radius)

				if cellData.Group != "" {
					dot := plateui.GroupColor(cellData.Group, t.Dark)
					if g.Blind {
						dot = t.Border
					}
					p.Fill(ui.Rect{X: x + 5, Y: y + 5, W: 4, H: 4}, dot, 2)
				}
				if cellData.Value != nil {
					value := formatWellValue(*cellData.Value)
					size := cell * .28
					if size < 8 {
						size = 8
					}
					if size > 12 {
						size = 12
					}
					drawPlateText(p, x+cell/2-textWidth(value, size)/2, y+cell/2+size*.36,
						value, size, t.Text)
				} else if cellData.Status == "excluded" {
					p.Line(x+cell*.32, y+cell*.68, x+cell*.68, y+cell*.32, 1.5, tokens.WarningText)
				} else {
					p.Fill(ui.Rect{X: x + cell/2 - 1.5, Y: y + cell/2 - 1.5, W: 3, H: 3},
						t.Border, 1.5)
				}
				if row == anchorRow && col == anchorCol {
					p.Border(wr, tokens.Accent, 2.5, radius)
					outer := ui.Rect{X: x - 2, Y: y - 2, W: cell + 4, H: cell + 4}
					p.Border(outer, tokens.Accent.Alpha(.28), 1, radius+2)
				}
			}
		}
	})
	plate.HitTest(func(x, y float32, r ui.Rect) bool {
		hoverRow, hoverCol = -1, -1
		hitZone, hitRow, hitCol = "", 0, 0
		gx := x - (r.X + labelW)
		gy := y - (r.Y + labelH)
		if y >= r.Y && y <= r.Y+labelH && gx >= 0 {
			col := int(gx / (cell + gap))
			if col >= 0 && col < cols && gx-float32(col)*(cell+gap) <= cell {
				hitZone, hitCol = "col", col
				return true
			}
		}
		if x >= r.X && x <= r.X+labelW && gy >= 0 {
			row := int(gy / (cell + gap))
			if row >= 0 && row < rows && gy-float32(row)*(cell+gap) <= cell {
				hitZone, hitRow = "row", row
				return true
			}
		}
		if gx < 0 || gy < 0 {
			return false
		}
		col := int(gx / (cell + gap))
		row := int(gy / (cell + gap))
		if col < 0 || col >= cols || row < 0 || row >= rows {
			return false
		}
		cx := gx - float32(col)*(cell+gap)
		cy := gy - float32(row)*(cell+gap)
		if cx > cell || cy > cell {
			return false
		}
		hitZone, hitRow, hitCol = "well", row, col
		hoverRow, hoverCol = row, col
		return true
	})
	plate.OnClick(func() {
		if err := g.CommitPendingEdit(); err != nil {
			setGridError(g, err)
			return
		}
		switch hitZone {
		case "col":
			g.SetSelection(Selection{StartRow: 0, StartColumn: hitCol, EndRow: rows - 1, EndColumn: hitCol})
			g.BeginEdit(0, hitCol)
			g.Error = ""
			g.invalidate()
		case "row":
			g.SetSelection(Selection{StartRow: hitRow, StartColumn: 0, EndRow: hitRow, EndColumn: cols - 1})
			g.BeginEdit(hitRow, 0)
			g.Error = ""
			g.invalidate()
		case "well":
			if ui.Current().Modifiers()&ui.Shift != 0 {
				g.SetSelection(Selection{
					StartRow: g.Selection.StartRow, StartColumn: g.Selection.StartColumn,
					EndRow: hitRow, EndColumn: hitCol,
				})
				g.BeginEdit(g.Selection.StartRow, g.Selection.StartColumn)
				g.Error = ""
				g.invalidate()
				return
			}
			if err := g.SelectCell(hitRow, hitCol); err != nil {
				setGridError(g, err)
			}
			g.invalidate()
		}
	})
	plate.Focusable()

	move := func(key string, extend bool) {
		if err := g.CommitPendingEdit(); err != nil {
			setGridError(g, err)
			g.invalidate()
			return
		}
		g.MoveSelection(key, extend)
		g.BeginEdit(g.Selection.StartRow, g.Selection.StartColumn)
		g.Error = ""
		g.invalidate()
	}
	ui.Shortcut(0, ui.KeyLeft, func() { move("left", false) })
	ui.Shortcut(0, ui.KeyRight, func() { move("right", false) })
	ui.Shortcut(0, ui.KeyUp, func() { move("up", false) })
	ui.Shortcut(0, ui.KeyDown, func() { move("down", false) })
	ui.Shortcut(ui.Shift, ui.KeyLeft, func() { move("left", true) })
	ui.Shortcut(ui.Shift, ui.KeyRight, func() { move("right", true) })
	ui.Shortcut(ui.Shift, ui.KeyUp, func() { move("up", true) })
	ui.Shortcut(ui.Shift, ui.KeyDown, func() { move("down", true) })
	ui.Shortcut(0, ui.KeyTab, func() { move("tab", false) })
	ui.Shortcut(0, ui.KeyEnter, func() { move("enter", false) })
	ui.Shortcut(ui.Cmd, ui.KeyC, func() { copySelection(g) })
	ui.Shortcut(ui.Cmd, ui.KeyV, func() { pasteClipboard(g) })
	ui.Shortcut(0, ui.KeyDelete, func() { clearSelection(g) })
	ui.Shortcut(0, ui.KeyBackspace, func() { clearSelection(g) })
	ui.Shortcut(ui.Cmd, ui.KeyZ, func() {
		if g.Undo() {
			g.BeginEdit(g.Selection.StartRow, g.Selection.StartColumn)
			g.invalidate()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyY, func() {
		if g.Redo() {
			g.BeginEdit(g.Selection.StartRow, g.Selection.StartColumn)
			g.invalidate()
		}
	})
}

func selectedEditor(g *Grid, pool *kit.SignalPool, t *ui.Theme, tokens theme.Tokens, field Field) {
	row, col := g.Selection.StartRow, g.Selection.StartColumn
	if !g.validCoord(row, col) {
		row, col = 0, 0
	}
	cell, _ := g.CellAt(row, col)
	draft, ok := g.BeginEdit(row, col)
	if !ok {
		return
	}
	well := ""
	if row < len(g.Schema.RowLabels) && col < len(g.Schema.ColumnLabels) {
		well = g.Schema.RowLabels[row] + g.Schema.ColumnLabels[col]
	}
	sample := cell.SampleID
	if sample == "" {
		sample = "未分配样本"
	}
	meta := cell.Group
	if meta == "" {
		meta = "未分组"
	}
	if g.Blind {
		// The Run blinding mask hides group identity wherever the plate
		// surfaces it, including the selected-well readout.
		meta = "已设盲"
	}
	if cell.Replicate > 0 {
		meta += fmt.Sprintf(" · 重复 %d", cell.Replicate)
	}

	// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tokens.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tokens.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2)), style.Radius(8), style.Background(tokens.Elevated), style.BorderWidth(1), style.BorderColor(tokens.Border), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
		// TODO(mygo 1.0): .FontSize(t.Rem(.92)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(well).Style(style.FontSize(t.Rem(.92)), style.FontWeight(style.Bold), style.TextColor(t.Text), style.Width(34))
		ui.Column().Style(style.Gap(1)).Children(func() {
			// TODO(mygo 1.0): .FontSize(t.Rem(.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(sample).Style(style.FontSize(t.Rem(.8)), style.TextColor(t.Text), style.SingleLine(true), style.Ellipsis("…"))
			// TODO(mygo 1.0): .FontSize(t.Rem(.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(meta).Style(style.FontSize(t.Rem(.7)), style.TextColor(t.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
		})
		ui.Spacer()
		// TODO(mygo 1.0): .FontSize(t.Rem(.72)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(field.Label).Style(style.FontSize(t.Rem(.72)), style.TextColor(t.TextMuted))
		draftSig := pool.String("editDraft:"+well, draft)
		focusSig := pool.String("focusInput", &g.FocusInput)
		input := ui.TextInput(draftSig).Placeholder("—").
			OnSubmit(func() {
				*draft = draftSig.Peek()
				if err := g.CommitEdit(); err != nil {
					setGridError(g, err)
					g.invalidate()
					return
				}
				g.MoveSelection("enter", false)
				g.BeginEdit(g.Selection.StartRow, g.Selection.StartColumn)
				g.Error = ""
				g.invalidate()
			}).Style(style.Width(104)).
			FocusBind(focusSig, well).
			OnChange(func() {
				*draft = draftSig.Peek()
				wasDirty := g.EditDirty()
				g.MarkEditDirty()
				g.FocusInput = well
				if !wasDirty {
					g.invalidate()
				}
			})

		if well == g.FocusInput {
			// Focus follows the selected well across a breakpoint rebuild (UX-03).
			input.AutoFocus()
		}
		if field.Unit != "" {
			// TODO(mygo 1.0): .FontSize(t.Rem(.72)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(field.Unit).Style(style.FontSize(t.Rem(.72)), style.TextColor(t.TextMuted))
		}
		statusPill(cell.Status, t, tokens)
	})

	msg := "点行/列标题选中整行整列 · Shift+单击扩展选区 · Ctrl+C 复制 · Ctrl+V 粘贴"
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if g.Error != "" {
		// TODO(mygo 1.0): .FontSize(t.Rem(.72)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(t.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(g.Error).Style(style.FontSize(t.Rem(.72)), style.TextColor(t.Danger))
	} else if g.EditDirty() {
		// TODO(mygo 1.0): .FontSize(t.Rem(.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(t.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("未提交：按 Enter 或点击其他孔位写入").Style(style.FontSize(t.Rem(.7)), style.TextColor(t.Warning))
	} else {
		// TODO(mygo 1.0): .FontSize(t.Rem(.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(msg).Style(style.FontSize(t.Rem(.7)), style.TextColor(t.TextMuted))
	}
}

func statusPill(status string, t *ui.Theme, tokens theme.Tokens) {
	label, bg, fg := "缺失", tokens.NeutralBg, tokens.NeutralText
	switch status {
	case "raw":
		label, bg, fg = "原始", tokens.SuccessBg, tokens.SuccessText
	case "derived":
		label, bg, fg = "派生", tokens.Accent.Alpha(.12), t.Accent
	case "invalid":
		label, bg, fg = "无效", tokens.DangerBg, tokens.DangerText
	case "undetected":
		label, bg, fg = "未检出", tokens.WarningBg, tokens.WarningText
	case "excluded":
		label, bg, fg = "排除", tokens.WarningBg, tokens.WarningText
	}
	// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Padding(2, 7), style.Radius(5), style.Background(bg)).Children(func() {
		// TODO(mygo 1.0): .FontSize(t.Rem(.68)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(style.FontSize(t.Rem(.68)), style.FontWeight(style.Bold), style.TextColor(fg))
	})
}

func setGridError(g *Grid, err error) {
	if g == nil || err == nil {
		return
	}
	g.Error = err.Error()
	g.State = StateError
}

func pasteClipboard(g *Grid) {
	c := ui.Current()
	if err := g.CommitPendingEdit(); err != nil {
		setGridError(g, err)
		return
	}
	if _, err := g.PasteTSV(c.Clipboard().Text()); err != nil {
		setGridError(g, err)
	}
	g.invalidate()
}

func copySelection(g *Grid) {
	c := ui.Current()
	sel := g.Selection
	minRow, maxRow := minInt(sel.StartRow, sel.EndRow), maxInt(sel.StartRow, sel.EndRow)
	minCol, maxCol := minInt(sel.StartColumn, sel.EndColumn), maxInt(sel.StartColumn, sel.EndColumn)
	lines := make([]string, 0, maxRow-minRow+1)
	for row := minRow; row <= maxRow; row++ {
		values := make([]string, 0, maxCol-minCol+1)
		for col := minCol; col <= maxCol; col++ {
			cell, _ := g.CellAt(row, col)
			if cell.Value == nil {
				values = append(values, "")
			} else {
				values = append(values, strconv.FormatFloat(*cell.Value, 'g', -1, 64))
			}
		}
		lines = append(lines, strings.Join(values, "\t"))
	}
	c.WriteClipboard(strings.Join(lines, "\n"))
}

func clearSelection(g *Grid) {
	for _, cell := range g.SelectedCells() {
		cell.Value, cell.Status = nil, "missing"
		_ = g.SetCell(cell)
	}
	g.BeginEdit(g.Selection.StartRow, g.Selection.StartColumn)
	g.invalidate()
}

func formatWellValue(v float64) string {
	av := math.Abs(v)
	switch {
	case av >= 100:
		return fmt.Sprintf("%.0f", v)
	case av >= 10:
		return fmt.Sprintf("%.1f", v)
	case av == 0:
		return "0"
	default:
		return fmt.Sprintf("%.2f", v)
	}
}

func textWidth(s string, size float32) float32 {
	return float32(len([]rune(s))) * size * .58
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
