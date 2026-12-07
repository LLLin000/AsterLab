package blocks

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// View renders a read-only preview of an instance into the given context.
func View(inst Instance) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch inst.Type {
	case TypeNote:
		var p NoteProps
		_ = inst.DecodeProps(&p)
		ui.Column().Style(s.Gap(4)).Children(func() {
			if p.Title != "" {
				ui.Text(p.Title).Style(s.FontWeight(s.Bold))
			}
			ui.Text(p.Text)
		})
	case TypeParameterTable:
		var p ParameterTableProps
		_ = inst.DecodeProps(&p)
		ui.Column().Style(s.Gap(2)).Children(func() {
			for _, r := range p.Rows {
				ui.Textf("%s = %s %s", r.Key, r.Value, r.Unit)
			}
		})
	case TypeMeasurementTable:
		var p MeasurementTableProps
		_ = inst.DecodeProps(&p)
		ui.Column().Style(s.Gap(2)).Children(func() {
			for _, r := range p.Rows {
				ui.Textf("%s: %g %s", r.SampleID, r.Value, r.Unit)
			}
		})
	case TypePlate96:
		var p Plate96Props
		_ = inst.DecodeProps(&p)
		if p.Rows == 0 {
			p.Rows = 8
		}
		if p.Cols == 0 {
			p.Cols = 12
		}
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Textf("Plate %dx%d selected=%d", p.Rows, p.Cols, len(p.Selected))
			for i := range p.Rows {
				ui.Row().Style(s.Gap(2)).Children(func() {
					for j := range p.Cols {
						idx := i*p.Cols + j
						mark := "."
						if containsInt(p.Selected, idx) {
							mark = "X"
						}
						if lbl, ok := p.Labels[idx]; ok && lbl != "" {
							mark = lbl
						}
						ui.Text(mark)
					}
				})
			}
		})
	case TypePlate12:
		var p Plate12Props
		_ = inst.DecodeProps(&p)
		if p.Rows == 0 {
			p.Rows = 3
		}
		if p.Cols == 0 {
			p.Cols = 4
		}
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Textf("Plate %dx%d selected=%d", p.Rows, p.Cols, len(p.Selected))
			for i := range p.Rows {
				ui.Row().Style(s.Gap(2)).Children(func() {
					for j := range p.Cols {
						idx := i*p.Cols + j
						mark := "."
						if containsInt(p.Selected, idx) {
							mark = "X"
						}
						if lbl, ok := p.Labels[idx]; ok && lbl != "" {
							mark = lbl
						}
						ui.Text(mark)
					}
				})
			}
		})
	case TypeDilutionCalculator:
		var p DilutionProps
		_ = inst.DecodeProps(&p)
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Textf("stock=%g final=%g vol=%g", p.Input.StockConc, p.Input.FinalConc, p.Input.FinalVol)
			if p.Valid {
				ui.Textf("stockVol=%g diluent=%g", p.Result.StockVol, p.Result.DiluentVol)
			} else {
				ui.Text("invalid: " + p.Error)
			}
		})
	case TypeChecklist:
		var p ChecklistProps
		_ = inst.DecodeProps(&p)
		ui.Column().Style(s.Gap(2)).Children(func() {
			for _, it := range p.Items {
				mark := "[ ]"
				if it.Checked {
					mark = "[x]"
				}
				ui.Text(mark + " " + it.Text)
			}
		})
	case TypeNestedWorkflow:
		var p NestedWorkflowProps
		_ = inst.DecodeProps(&p)
		ui.Textf("workflow=%s step=%s", p.WorkflowID, p.StepRef)
	}
	_ = t
}

// Gallery renders all block types for a PNG snapshot.
func Gallery(insts []Instance) {
	ui.Column().Style(s.Gap(8), s.Padding(12)).Children(func() {
		ui.Text("Blocks Gallery").Style(s.FontWeight(s.Bold))
		for _, inst := range insts {
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Text(string(inst.Type)).Style(s.TextColor(s.Palette.TextMuted))
				View(inst)
			})
		}
	})
}

func containsInt(xs []int, v int) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}
