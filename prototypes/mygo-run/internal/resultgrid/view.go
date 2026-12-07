package resultgrid

import (
	"fmt"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// View renders the grid, keeping all draft and selection state in Grid.
func View(g *Grid, opts Options) {
	c := ui.Current()
	if g == nil {
		return
	}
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
			// TODO(mygo 1.0): this handler changes g.Error, g.State, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.Button("粘贴").OnClick(func() {
				// TODO(mygo 1.0): c.ReadClipboard is gone: c.Clipboard().Text() (Data for other formats)
				if _, err := g.PasteTSV(c.ReadClipboard()); err != nil {
					g.Error = err.Error()
					g.State = StateError
				}
			})
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if g.Preview != nil {
			ui.Row().Style(style.Gap(8)).Children(func() {
				message := fmt.Sprintf("Paste preview: %d × %d, %d overwrite(s)", g.Preview.Rows, g.Preview.Columns, g.Preview.Overwrites)
				ui.Text(message)
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if g.ConfirmOverwrite {
					ui.Button("Confirm overwrite").OnClick(func() {
						_ = g.ConfirmPasteOverwrite()
					})
				} else if ui.Button("Apply paste").Clicked() {
					_ = g.CommitPaste()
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
							commit := func() {
								raw := *g.input(rr, cc)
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
							e := ui.TextInput(g.input(rr, cc)).Placeholder("—").OnSubmit(commit).OnPaste(func(text string) bool {
								if _, err := g.PasteTSV(text); err != nil {
									g.Error = err.Error()
									g.State = StateError
									return false
								}
								return true
							}).Style(style.Width(width), style.Padding(6))

							// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
							if e.Changed() {
								commit()
							}
							e.OnClick(func() { g.SetSelection(Selection{rr, cc, rr, cc}) })
							selected := rr >= min(g.Selection.StartRow, g.Selection.EndRow) && rr <= max(g.Selection.StartRow, g.Selection.EndRow) && cc >= min(g.Selection.StartColumn, g.Selection.EndColumn) && cc <= max(g.Selection.StartColumn, g.Selection.EndColumn)
							if selected {
								// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
								e.Background(style.Palette.Accent)
							}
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
	// TODO(mygo 1.0): c.OnShortcut is gone: ui.Shortcut(mods, key, fn), for as long as the component is shown; for the keys while the focus is inside an element, el.OnShortcut(mods, key, fn)
	c.OnShortcut(ui.Cmd, ui.KeyC, func() {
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
	c.OnShortcut(ui.Cmd, ui.KeyV, func() {
		_, err := g.PasteTSV(c.ReadClipboard())
		if err != nil {
			g.Error = err.Error()
			g.State = StateError
		}
	})
	c.OnShortcut(ui.Cmd, ui.KeyZ, func() { g.Undo() })
	c.OnShortcut(ui.Cmd, ui.KeyY, func() { g.Redo() })
	c.OnShortcut(0, ui.KeyTab, func() { g.MoveSelection("tab", false) })
	c.OnShortcut(0, ui.KeyEnter, func() { g.MoveSelection("enter", false) })
	c.OnShortcut(0, ui.KeyLeft, func() { g.MoveSelection("left", false) })
	c.OnShortcut(0, ui.KeyRight, func() { g.MoveSelection("right", false) })
	c.OnShortcut(0, ui.KeyUp, func() { g.MoveSelection("up", false) })
	c.OnShortcut(0, ui.KeyDown, func() { g.MoveSelection("down", false) })
	c.OnShortcut(ui.Shift, ui.KeyLeft, func() { g.MoveSelection("left", true) })
	c.OnShortcut(ui.Shift, ui.KeyRight, func() { g.MoveSelection("right", true) })
	c.OnShortcut(ui.Shift, ui.KeyUp, func() { g.MoveSelection("up", true) })
	c.OnShortcut(ui.Shift, ui.KeyDown, func() { g.MoveSelection("down", true) })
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
