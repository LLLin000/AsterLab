package resultgrid

import (
	"fmt"
	"strconv"

	"asterlab-mygo-prototype/internal/uikit/kit"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// View renders the grid, keeping all draft and selection state in Grid.
func View(g *Grid, opts Options) {
	if g == nil {
		return
	}
	host, pool := g.ensureUI()
	host.Render(func() {
		renderGridView(g, pool, opts)
	})
}

func renderGridView(g *Grid, pool *kit.SignalPool, opts Options) {
	c := ui.Current()
	width := float32(112)
	if opts.FullWidth {
		width = 0
	}
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(8), style.Gap(6)).Children(func() {
		ui.Row().Style(style.Gap(8)).Children(func() {
			ui.Textf("%s · %s", g.Schema.ID, g.State).Style(style.FontWeight(style.Bold))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if g.Schema.AssayID != "" {
				ui.Text(g.Schema.AssayID).Style(style.TextColor(style.Palette.TextMuted))
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if g.Error != "" {
				ui.Text(g.Error).Style(style.TextColor(style.Palette.Danger))
			}
			ui.Spacer()
			ui.Button("粘贴").OnClick(func() {
				if _, err := g.PasteTSV(c.Clipboard().Text()); err != nil {
					g.Error = err.Error()
					g.State = StateError
				}
				g.invalidate()
			})
		})
		if g.Preview != nil {
			ui.Row().Style(style.Gap(8)).Children(func() {
				message := fmt.Sprintf("Paste preview: %d × %d, %d overwrite(s)", g.Preview.Rows, g.Preview.Columns, g.Preview.Overwrites)
				ui.Text(message)
				if g.ConfirmOverwrite {
					ui.Button("Confirm overwrite").OnClick(func() {
						_ = g.ConfirmPasteOverwrite()
						g.invalidate()
					})
				} else {
					ui.Button("Apply paste").OnClick(func() {
						_ = g.CommitPaste()
						g.invalidate()
					})
				}
			})
		}
		ui.ScrollView().Style(style.Overflow(style.ScrollBoth), style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Column().Style(style.Gap(4)).Children(func() {
				ui.Row().Style(style.Gap(2)).Children(func() {
					ui.Text("").Style(style.Width(38))
					// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					for _, label := range g.Schema.ColumnLabels {
						ui.Text(label).Style(style.Width(width), style.Padding(6), style.Background(style.Palette.Surface), style.FontWeight(style.Bold))
					}
				})
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for r, label := range g.Schema.RowLabels {
					rr := r
					ui.Row().Style(style.Gap(2)).Children(func() {
						ui.Text(label).Style(style.Width(38), style.Padding(6), style.FontWeight(style.Bold))
						for col := range g.Schema.ColumnLabels {
							cc := col
							cell, _ := g.CellAt(rr, cc)
							cellSig := pool.String(fmt.Sprintf("cell:%d:%d", rr, cc), g.input(rr, cc))
							commit := func() {
								raw := cellSig.Peek()
								*g.input(rr, cc) = raw
								v, err := strconv.ParseFloat(raw, 64)
								if raw == "" {
									cell.Value = nil
									cell.Status = "missing"
									_ = g.SetCell(cell)
								} else if err != nil {
									g.Error = "Invalid numeric value"
									g.State = StateError
								} else {
									cell.Value = &v
									cell.Status = "raw"
									g.Error = ""
									_ = g.SetCell(cell)
								}
							}
							selected := rr >= min(g.Selection.StartRow, g.Selection.EndRow) && rr <= max(g.Selection.StartRow, g.Selection.EndRow) && cc >= min(g.Selection.StartColumn, g.Selection.EndColumn) && cc <= max(g.Selection.StartColumn, g.Selection.EndColumn)
							attrs := []style.Attr{style.Width(width), style.Padding(6)}
							if selected {
								attrs = append(attrs, style.Background(style.Palette.Accent))
							}
							e := ui.TextInput(cellSig).Placeholder("—").
								OnSubmit(func() {
									commit()
									g.invalidate()
								}).
								OnChange(func() {
									commit()
								}).
								OnPaste(func(text string) bool {
									if _, err := g.PasteTSV(text); err != nil {
										g.Error = err.Error()
										g.State = StateError
										g.invalidate()
										return false
									}
									g.invalidate()
									return true
								}).Style(attrs...)
							e.OnClick(func() {
								g.SetSelection(Selection{rr, cc, rr, cc})
								g.invalidate()
							})
							status := cell.Status
							switch status {
							case "raw":
								status = "原始"
							case "derived":
								status = "派生"
							case "missing", "":
								status = "缺失"
							case "invalid":
								status = "无效"
							case "undetected":
								status = "未检出"
							}
							ui.Text(status).Style(style.Width(width), style.FontSize(9), style.TextColor(style.Palette.TextMuted))
						}
					})
				}
			})
		})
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
			g.Error = err.Error()
			g.State = StateError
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
	ui.Shortcut(0, ui.KeyTab, func() { g.MoveSelection("tab", false); g.invalidate() })
	ui.Shortcut(0, ui.KeyEnter, func() { g.MoveSelection("enter", false); g.invalidate() })
	ui.Shortcut(0, ui.KeyLeft, func() { g.MoveSelection("left", false); g.invalidate() })
	ui.Shortcut(0, ui.KeyRight, func() { g.MoveSelection("right", false); g.invalidate() })
	ui.Shortcut(0, ui.KeyUp, func() { g.MoveSelection("up", false); g.invalidate() })
	ui.Shortcut(0, ui.KeyDown, func() { g.MoveSelection("down", false); g.invalidate() })
	ui.Shortcut(ui.Shift, ui.KeyLeft, func() { g.MoveSelection("left", true); g.invalidate() })
	ui.Shortcut(ui.Shift, ui.KeyRight, func() { g.MoveSelection("right", true); g.invalidate() })
	ui.Shortcut(ui.Shift, ui.KeyUp, func() { g.MoveSelection("up", true); g.invalidate() })
	ui.Shortcut(ui.Shift, ui.KeyDown, func() { g.MoveSelection("down", true); g.invalidate() })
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
