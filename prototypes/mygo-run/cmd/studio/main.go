// Command studio previews the workflow card in isolation: every state of every
// step kind, drawn with the same Onevra materials the Designer uses.
package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/workflownode"
)

type studio struct{ dark bool }

var fixtures = []workflownode.NodeProps{
	{ID: "fixture-material", Kind: workflownode.KindMaterial, Order: "01", Title: "示例材料节点", Params: []workflownode.ParamItem{{Key: "样本", Val: "示例值"}}},
	{ID: "fixture-operation", Kind: workflownode.KindOperation, Order: "02", Title: "示例操作节点", Params: []workflownode.ParamItem{{Key: "参数", Val: "示例值"}}},
	{ID: "fixture-instrument", Kind: workflownode.KindInstrument, Order: "03", Title: "示例仪器节点"},
}

var states = []workflownode.NodeState{
	workflownode.StateDefault, workflownode.StateHover, workflownode.StateSelected,
	workflownode.StateError, workflownode.StateDisabled,
}

func (s *studio) View() {
	c := ui.Current()
	c.SetTheme(theme.Palette(s.dark))
	t := c.Theme()
	ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		// TODO(mygo 1.0): .Padding(t.Space(6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Padding(t.Space(6)), style.Gap(t.Space(5)), style.Background(style.Palette.Background)).Children(func() {
			// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Align(style.Center), style.Gap(t.Space(3))).Children(func() {
				components.Text("WorkflowNode").FontSize(t.Rem(1.4)).FontWeight(600)
				components.Text("Onevra 卡片 · 五种状态").TextColor(style.Palette.TextMuted)
				ui.Spacer()
				label := "深色"
				if s.dark {
					label = "浅色"
				}
				if components.Button(label, components.ButtonSecondary).Clicked() {
					s.dark = !s.dark
				}
			})
			components.Text("以下均为隔离的展示 fixture，不是生产实验数据。").
				TextColor(style.Palette.TextMuted).FontSize(t.Rem(.85))
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, state := range states {
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Gap(t.Space(2))).Children(func() {
					components.Text(labelFor(state)).FontSize(t.Rem(.78)).TextColor(style.Palette.TextMuted)
					// TODO(mygo 1.0): .Gap(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Wrap(true), style.Gap(t.Space(4))).Children(func() {
						for _, fixture := range fixtures {
							props := fixture
							props.State = state
							workflownode.View(props, 1, nil)
						}
					})
				})
			}
		})
	})
}

func labelFor(state workflownode.NodeState) string {
	switch state {
	case workflownode.StateHover:
		return "悬停"
	case workflownode.StateSelected:
		return "已选择"
	case workflownode.StateError:
		return "错误"
	case workflownode.StateDisabled:
		return "不可用"
	}
	return "默认"
}

func main() {
	s := &studio{}
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:         "WorkflowNode Component Studio",
			Width:         1040,
			Height:        720,
			TitleBarStyle: mygo.TitleBarHidden,
			Content:       ui.View(s.View),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
