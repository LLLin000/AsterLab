// Package blockui renders design blocks as reusable, data-bound modules. The
// same module serves Design (planned values, editable) and Run (recorded
// values, read-only), so both surfaces read and write one information source:
// the blocks.Instance stored in the design.
package blockui

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/LLLin000/asterui/components"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/blocks"
	"asterlab-mygo-prototype/internal/uikit/kit"
	plateui "asterlab-mygo-prototype/internal/uikit/plate"
)

// Mode selects what a module shows. Design edits the instance's planned values;
// Run renders the values a frozen design carries, without offering edits.
type Mode uint8

const (
	// Design edits the planned values on the design's own block instance.
	Design Mode = iota
	// Run shows the frozen plan and leaves execution records to the Run
	// surface's validated readout batches; it never edits the plan.
	Run
	// Review compares the frozen plan with recorded results, read-only.
	Review
)

// ModeLabel names a mode for a module's status strip.
func ModeLabel(m Mode) string {
	switch m {
	case Run:
		return "冻结计划"
	case Review:
		return "对照"
	}
	return "计划"
}

// View renders one block instance as a module card and reports whether the
// user changed its props this frame. Callers own persistence.
func View(inst *blocks.Instance, mode Mode) bool {
	c := ui.Current()
	if inst == nil {
		return false
	}
	switch inst.Type {
	case blocks.TypeNote:
		return note(inst, mode)
	case blocks.TypeDilutionCalculator:
		return dilution(inst, mode)
	case blocks.TypePlate96:
		return plateModule(inst, mode)
	case blocks.TypeParameterTable:
		return parameters(inst, mode)
	case blocks.TypeChecklist:
		return checklist(inst, mode)
	case blocks.TypeMeasurementTable:
		return measurements(inst, mode)
	case blocks.TypeNestedWorkflow:
		card("嵌套工作流", nil, func() {
			ui.Text("嵌套工作流模块尚未有原生视图。").Style(s.TextColor(s.Palette.TextMuted), s.FontSize(c.Theme().Rem(.85)))
		})
	}
	return false
}

// Title names a module in lists and its card header.
func Title(inst blocks.Instance) string { return TypeTitle(inst.Type) }

// TypeTitle names a module type before an instance exists.
func TypeTitle(t blocks.BlockType) string {
	switch t {
	case blocks.TypeNote:
		return "备注"
	case blocks.TypeDilutionCalculator:
		return "稀释计算器"
	case blocks.TypePlate96:
		return "96 孔板"
	case blocks.TypeParameterTable:
		return "参数表"
	case blocks.TypeChecklist:
		return "检查清单"
	case blocks.TypeMeasurementTable:
		return "读数表"
	case blocks.TypeNestedWorkflow:
		return "嵌套工作流"
	}
	return string(t)
}

// Addable lists the module types a design step can add today.
func Addable() []blocks.BlockType {
	return []blocks.BlockType{
		blocks.TypeNote, blocks.TypeDilutionCalculator, blocks.TypePlate96,
		blocks.TypeParameterTable, blocks.TypeChecklist,
	}
}

// NewDefinition builds a valid definition with empty defaults for a type.
func NewDefinition(t blocks.BlockType) blocks.Definition {
	def := blocks.Definition{ID: "module-" + string(t), Version: 1, Type: t}
	switch t {
	case blocks.TypeNote:
		def.Props = blocks.NoteProps{}
	case blocks.TypeDilutionCalculator:
		def.Props = blocks.DilutionProps{Input: blocks.DilutionInput{StockConc: 1, FinalConc: 1, FinalVol: 1}, Valid: true}
	case blocks.TypePlate96:
		def.Props = blocks.NewPlate().Props
	case blocks.TypeParameterTable:
		def.Props = blocks.ParameterTableProps{Rows: []blocks.ParamRow{}}
	case blocks.TypeChecklist:
		def.Props = blocks.ChecklistProps{Items: []blocks.ChecklistItem{}}
	case blocks.TypeMeasurementTable:
		def.Props = blocks.MeasurementTableProps{Columns: []string{}, Rows: []blocks.MeasurementRow{}}
	default:
		def.Props = blocks.NestedWorkflowProps{}
	}
	return def
}

// card is the module frame shared by every type: a muted heading, an optional
// trailing status, then the body, all on one bordered surface.
func card(title string, trailing func(), body func()) {
	c := ui.Current()
	t := c.Theme()
	ui.Column().Style(s.Width(s.Fill), s.Radius(float32(14)), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(t.Space(2.5), t.Space(3), t.Space(1), t.Space(3)), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
			ui.Text(title).Style(s.FontSize(t.Rem(.75)), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			ui.Spacer()
			if trailing != nil {
				trailing()
			}
		})
		ui.Column().Style(s.Width(s.Fill), s.Padding(0, t.Space(3), t.Space(3), t.Space(3)), s.Gap(t.Space(2))).Children(body)
	})
}

// row places a label and description above its control, matching the inspector.
func row(label, desc string, control func()) {
	c := ui.Current()
	t := c.Theme()
	ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1.5))).Children(func() {
		ui.Column().Style(s.Gap(t.Space(.5))).Children(func() {
			ui.Text(label).Style(s.FontSize(t.Rem(.82)), s.FontWeight(500))
			if desc != "" {
				ui.Text(desc).Style(s.FontSize(t.Rem(.72)), s.TextColor(s.Palette.TextMuted))
			}
		})
		control()
	})
}

// write stores props on the instance, reporting whether anything changed.
func write(inst *blocks.Instance, props any) bool {
	raw, err := json.Marshal(props)
	if err != nil {
		return false
	}
	if string(raw) == string(inst.RawProps) {
		return false
	}
	inst.RawProps = raw
	return true
}

func note(inst *blocks.Instance, mode Mode) bool {
	c := ui.Current()
	t := c.Theme()
	var p blocks.NoteProps
	if inst.DecodeProps(&p) != nil {
		return false
	}
	card(Title(*inst), nil, func() {
		if mode != Design {
			if p.Title == "" && p.Text == "" {
				ui.Text("未记录内容").Style(s.TextColor(s.Palette.TextMuted), s.FontSize(t.Rem(.85)))
				return
			}
			if p.Title != "" {
				ui.Text(p.Title).Style(s.FontWeight(500))
			}
			ui.Text(p.Text).Style(s.TextColor(s.Palette.TextMuted))
			return
		}
		titleSig := ui.NewSignal(p.Title)
		textSig := ui.NewSignal(p.Text)
		ui.Box().Key("note-title").Children(func() {
			components.TextBox(titleSig, components.TextBoxOptions{
				Label:       "备注标题",
				Placeholder: "标题",
			}).OnChange(func() {
				p.Title = titleSig.Peek()
				write(inst, p)
			}).Style(s.Width(s.Fill))
		})
		ui.Box().Key("note-text").Children(func() {
			components.TextArea(textSig).
				Placeholder("记录这一步的目的、条件或注意事项").
				Lines(3, 6).
				OnChange(func() {
					p.Text = textSig.Peek()
					write(inst, p)
				}).
				Label("备注内容").
				Style(s.Width(s.Fill))
		})
	})
	return false
}

func dilution(inst *blocks.Instance, mode Mode) bool {
	c := ui.Current()
	t := c.Theme()
	var p blocks.DilutionProps
	if inst.DecodeProps(&p) != nil {
		return false
	}
	stock, final, volume := p.Input.StockConc, p.Input.FinalConc, p.Input.FinalVol
	if p.Input.StockConc <= 0 {
		stock = 0
	}
	card(Title(*inst), func() {
		if mode == Design {
			ui.Text("只计算，不写入计划值").Style(s.TextColor(s.Palette.TextMuted), s.FontSize(t.Rem(.72)))
		}
	}, func() {
		if mode != Design {
			ui.Text(fmt.Sprintf("母液 %g → 目标 %g · 终体积 %g µL",
				p.Input.StockConc, p.Input.FinalConc, p.Input.FinalVol)).Style(s.TextColor(s.Palette.TextMuted))
			ui.Text(fmt.Sprintf("需取母液 %.1f µL · 稀释液 %.1f µL",
				p.Result.StockVol, p.Result.DiluentVol)).Style(s.FontFeatures("tnum"))
			return
		}
		stockSig := ui.NewSignal(stock)
		finalSig := ui.NewSignal(final)
		volSig := ui.NewSignal(volume)
		host := &kit.ViewHost{}
		row("母液浓度", "与目标浓度同一单位", func() {
			components.NumberInput(stockSig, 0, 1e6, 0.1).Label("母液浓度").Style(s.Width(s.Fill))
		})
		row("目标浓度", "与母液浓度同一单位", func() {
			components.NumberInput(finalSig, 0, 1e6, 0.1).Label("目标浓度").Style(s.Width(s.Fill))
		})
		row("终体积", "单位 µL", func() {
			components.NumberInput(volSig, 0, 1e6, 1).Label("终体积").Style(s.Width(s.Fill))
		})
		first := true
		ui.Effect(func() {
			next := blocks.DilutionInput{
				StockConc: stockSig.Get(),
				FinalConc: finalSig.Get(),
				FinalVol:  volSig.Get(),
			}
			if first {
				first = false
				return
			}
			if next == p.Input {
				return
			}
			p.Input = next
			if res, err := blocks.CalculateDilution(p.Input); err == nil {
				p.Result, p.Valid, p.Error = res, true, ""
			} else {
				p.Valid, p.Error = false, err.Error()
			}
			write(inst, p)
			host.Invalidate()
		})
		host.Render(func() {
			if p.Valid {
				ui.Divider()
				ui.Row().Style(s.Width(s.Fill)).Children(func() {
					ui.Text("需取母液").Style(s.TextColor(s.Palette.TextMuted))
					ui.Spacer()
					ui.Text(fmt.Sprintf("%.1f µL", p.Result.StockVol)).Style(s.FontFeatures("tnum"))
				})
				ui.Row().Style(s.Width(s.Fill)).Children(func() {
					ui.Text("稀释液").Style(s.TextColor(s.Palette.TextMuted))
					ui.Spacer()
					ui.Text(fmt.Sprintf("%.1f µL", p.Result.DiluentVol)).Style(s.FontFeatures("tnum"))
				})
			} else if p.Error != "" {
				ui.Text(p.Error).Style(s.TextColor(s.Palette.Danger), s.FontSize(t.Rem(.8)))
			}
		})
	})
	return false
}

func plateModule(inst *blocks.Instance, mode Mode) bool {
	c := ui.Current()
	var p blocks.Plate96Props
	if inst.DecodeProps(&p) != nil {
		return false
	}
	if p.Rows == 0 {
		p.Rows = 8
	}
	if p.Cols == 0 {
		p.Cols = 12
	}
	wells := make(map[string]plateui.WellState, len(p.Selected))
	for _, idx := range p.Selected {
		wells[wellID(idx, p.Cols)] = plateui.WellState{
			Group: p.Groups[idx], SampleID: p.Labels[idx],
		}
	}
	selected := make([]string, 0, len(p.Selected))
	for _, idx := range p.Selected {
		selected = append(selected, wellID(idx, p.Cols))
	}
	sort.Strings(selected)
	countSig := ui.NewSignal(fmt.Sprintf("%d 孔", len(p.Selected)))
	card(Title(*inst), func() {
		ui.Text(countSig).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(c.Theme().Rem(.75)), s.FontFeatures("tnum"))
	}, func() {
		ui.Box().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			plateui.View(plateui.Props{
				Wells:       wells,
				SelectedIDs: selected,
				Interactive: mode == Design,
				OnSelect: func(ids []string) {
					next := make([]int, 0, len(ids))
					for _, id := range ids {
						if idx, ok := wellIndex(id, p.Cols); ok {
							next = append(next, idx)
						}
					}
					sort.Ints(next)
					p.Selected = next
					countSig.Set(fmt.Sprintf("%d 孔", len(p.Selected)))
					write(inst, p)
				},
			})
		})
		if mode == Design {
			ui.Text("选择孔位只记录在本模块；计划组别与样本仍由检测的孔位映射维护。").
				Style(s.TextColor(s.Palette.TextMuted), s.FontSize(c.Theme().Rem(.72)))
		}
	})
	return false
}

func parameters(inst *blocks.Instance, mode Mode) bool {
	c := ui.Current()
	t := c.Theme()
	var p blocks.ParameterTableProps
	if inst.DecodeProps(&p) != nil {
		return false
	}
	countSig := ui.NewSignal(fmt.Sprintf("%d 项", len(p.Rows)))
	host := &kit.ViewHost{}
	pool := kit.NewSignalPool()
	card(Title(*inst), func() {
		ui.Text(countSig).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(t.Rem(.75)), s.FontFeatures("tnum"))
	}, func() {
		host.Render(func() {
			if len(p.Rows) == 0 {
				ui.Text("尚无参数").Style(s.TextColor(s.Palette.TextMuted), s.FontSize(t.Rem(.85)))
			}
			for i := range p.Rows {
				i := i
				ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
					ui.Box().Key(fmt.Sprintf("key-%d", i)).Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						if mode != Design {
							ui.Text(labelOr(p.Rows[i].Key, "未命名参数"))
							return
						}
						keySig := pool.String(fmt.Sprintf("key-%d", i), &p.Rows[i].Key)
						components.TextBox(keySig, components.TextBoxOptions{
							Label:       "参数名",
							Placeholder: "参数名",
						}).OnChange(func() {
							p.Rows[i].Key = keySig.Peek()
							write(inst, p)
						}).Style(s.Width(s.Fill))
					})
					ui.Box().Key(fmt.Sprintf("value-%d", i)).Style(s.Width(90), s.NoShrink(true)).Children(func() {
						if mode != Design {
							ui.Text(p.Rows[i].Value).Style(s.FontFeatures("tnum"))
							return
						}
						valSig := pool.String(fmt.Sprintf("value-%d", i), &p.Rows[i].Value)
						components.TextBox(valSig, components.TextBoxOptions{
							Label:       "值",
							Placeholder: "值",
						}).OnChange(func() {
							p.Rows[i].Value = valSig.Peek()
							write(inst, p)
						}).Style(s.Width(s.Fill))
					})
					ui.Box().Key(fmt.Sprintf("unit-%d", i)).Style(s.Width(64), s.NoShrink(true)).Children(func() {
						if mode != Design {
							ui.Text(p.Rows[i].Unit).Style(s.TextColor(s.Palette.TextMuted))
							return
						}
						unitSig := pool.String(fmt.Sprintf("unit-%d", i), &p.Rows[i].Unit)
						components.TextBox(unitSig, components.TextBoxOptions{
							Label:       "单位",
							Placeholder: "单位",
						}).OnChange(func() {
							p.Rows[i].Unit = unitSig.Peek()
							write(inst, p)
						}).Style(s.Width(s.Fill))
					})
				})
			}
			if mode == Design {
				ui.Row().Children(func() {
					components.Button("添加参数", components.ButtonGhost).OnClick(func() {
						p.Rows = append(p.Rows, blocks.ParamRow{})
						write(inst, p)
						countSig.Set(fmt.Sprintf("%d 项", len(p.Rows)))
						host.Invalidate()
					})
					ui.Spacer()
				})
			} else {
				ui.Text("执行完成状态记录在运行事件中，不写回冻结计划。").
					Style(s.TextColor(s.Palette.TextMuted), s.FontSize(t.Rem(.72)))
			}
		})
	})
	return false
}

func checklist(inst *blocks.Instance, mode Mode) bool {
	c := ui.Current()
	t := c.Theme()
	var p blocks.ChecklistProps
	if inst.DecodeProps(&p) != nil {
		return false
	}
	summaryText := func() string {
		done := 0
		for _, item := range p.Items {
			if item.Checked {
				done++
			}
		}
		return fmt.Sprintf("%d/%d", done, len(p.Items))
	}
	doneSig := ui.NewSignal(summaryText())
	host := &kit.ViewHost{}
	pool := kit.NewSignalPool()
	card(Title(*inst), func() {
		ui.Text(doneSig).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(t.Rem(.75)), s.FontFeatures("tnum"))
	}, func() {
		host.Render(func() {
			if len(p.Items) == 0 {
				ui.Text("尚无检查项").Style(s.TextColor(s.Palette.TextMuted), s.FontSize(t.Rem(.85)))
			}
			for i := range p.Items {
				i := i
				ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
					ui.Box().Key(fmt.Sprintf("check-%d", i)).Style(s.NoShrink(true)).Children(func() {
						checkedSig := pool.Bool(fmt.Sprintf("check-%d", i), &p.Items[i].Checked)
						components.Checkbox(checkedSig, "")
						ui.Watch(checkedSig.Get, func(cur, _ bool) {
							p.Items[i].Checked = cur
							if write(inst, p) {
								doneSig.Set(summaryText())
							}
						})
					})
					ui.Box().Key(fmt.Sprintf("text-%d", i)).Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						if mode != Design {
							ui.Text(labelOr(p.Items[i].Text, "未命名检查项"))
							return
						}
						textSig := pool.String(fmt.Sprintf("text-%d", i), &p.Items[i].Text)
						components.TextBox(textSig, components.TextBoxOptions{
							Label:       "检查项",
							Placeholder: "检查项",
						}).OnChange(func() {
							p.Items[i].Text = textSig.Peek()
							write(inst, p)
						}).Style(s.Width(s.Fill))
					})
				})
			}
			if mode == Design {
				ui.Row().Children(func() {
					components.Button("添加检查项", components.ButtonGhost).OnClick(func() {
						p.Items = append(p.Items, blocks.ChecklistItem{ID: fmt.Sprintf("check-%d", len(p.Items)+1)})
						write(inst, p)
						doneSig.Set(summaryText())
						host.Invalidate()
					})
					ui.Spacer()
				})
			} else {
				ui.Text("执行完成状态记录在运行事件中，不写回冻结计划。").
					Style(s.TextColor(s.Palette.TextMuted), s.FontSize(t.Rem(.72)))
			}
		})
	})
	return false
}

func measurements(inst *blocks.Instance, mode Mode) bool {
	c := ui.Current()
	t := c.Theme()
	var p blocks.MeasurementTableProps
	if inst.DecodeProps(&p) != nil {
		return false
	}
	card(Title(*inst), func() {
		ui.Text(fmt.Sprintf("%d 行", len(p.Rows))).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(t.Rem(.75)), s.FontFeatures("tnum"))
	}, func() {
		if len(p.Rows) == 0 {
			ui.Text("尚无读数").Style(s.TextColor(s.Palette.TextMuted), s.FontSize(t.Rem(.85)))
		}
		for _, r := range p.Rows {
			ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
				ui.Text(r.SampleID).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
				ui.Text(fmt.Sprintf("%g %s", r.Value, r.Unit)).Style(s.FontFeatures("tnum"))
			})
		}
		if mode == Design {
			ui.Text("执行读数属于 Run；设计里只保留计划值。").
				Style(s.TextColor(s.Palette.TextMuted), s.FontSize(t.Rem(.72)))
		}
		if mode == Review && len(p.Rows) > 0 {
			ui.Divider()
			ui.Text(summary(p.Rows)).Style(s.FontFeatures("tnum"))
		}
	})
	return false
}

// summary reports the recorded count and the mean and sample standard
// deviation across every recorded row, labelled so it cannot be read as a
// per-group result.
func summary(rows []blocks.MeasurementRow) string {
	n := float64(len(rows))
	var sum float64
	for _, r := range rows {
		sum += r.Value
	}
	mean := sum / n
	var sq float64
	for _, r := range rows {
		d := r.Value - mean
		sq += d * d
	}
	sd := 0.0
	if n > 1 {
		sd = math.Sqrt(sq / (n - 1))
	}
	return fmt.Sprintf("全部读数 %d 条 · 均值 %.3f · SD %.3f", len(rows), mean, sd)
}

func labelOr(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

var rowLabels = [8]string{"A", "B", "C", "D", "E", "F", "G", "H"}

func wellID(idx, cols int) string {
	row, col := idx/cols, idx%cols
	if row < 0 || row >= len(rowLabels) || col < 0 || col >= cols {
		return ""
	}
	return fmt.Sprintf("%s%d", rowLabels[row], col+1)
}

func wellIndex(id string, cols int) (int, bool) {
	if id == "" {
		return 0, false
	}
	row := strings.IndexByte(strings.Join(rowLabels[:], ""), id[0])
	col, err := strconv.Atoi(id[1:])
	if row < 0 || err != nil || col < 1 || col > cols {
		return 0, false
	}
	return row*cols + col - 1, true
}
