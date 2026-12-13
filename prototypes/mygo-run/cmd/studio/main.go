// Command studio previews the workflow card in isolation: every state of every
// step kind, drawn with the same AsterUI materials the Designer uses.
package main

import (
	"log"

	"github.com/LLLin000/AsterUI/components"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/workflownode"
)

type studio struct {
	dark *ui.Signal[bool]
}

var fixtures = []workflownode.NodeProps{
	{ID: "fixture-material", Kind: workflownode.KindMaterial, Order: "01", Title: "示例材料节点", Params: []workflownode.ParamItem{{Key: "样本", Val: "示例值"}}},
	{ID: "fixture-operation", Kind: workflownode.KindOperation, Order: "02", Title: "示例操作节点", Params: []workflownode.ParamItem{{Key: "参数", Val: "示例值"}}},
	{ID: "fixture-instrument", Kind: workflownode.KindInstrument, Order: "03", Title: "示例仪器节点"},
}

var states = []workflownode.NodeState{
	workflownode.StateDefault, workflownode.StateHover, workflownode.StateSelected,
	workflownode.StateError, workflownode.StateDisabled,
}

func (st *studio) View() {
	c := ui.Current()
	if st.dark == nil {
		st.dark = ui.NewSignal(false)
	}
	ui.Effect(func() {
		c.SetTheme(theme.Palette(st.dark.Get()))
	})
	ui.DynamicOn(st.dark.Get, func(dark bool) {
		t := theme.Palette(dark)
		ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Column().Style(style.Padding(t.Space(6)), style.Gap(t.Space(5)), style.Background(style.Palette.Background)).Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(t.Space(3))).Children(func() {
					ui.Text("WorkflowNode").Style(style.FontSize(t.Rem(1.4)), style.FontWeight(600))
					ui.Text("AsterUI 卡片 · 五种状态").Style(style.TextColor(style.Palette.TextMuted))
					ui.Spacer()
					label := "深色"
					if dark {
						label = "浅色"
					}
					components.Button(label, components.ButtonSecondary).OnClick(func() {
						st.dark.Update(func(v bool) bool { return !v })
					})
				})
				ui.Text("以下均为隔离的展示 fixture，不是生产实验数据。").
					Style(style.TextColor(style.Palette.TextMuted), style.FontSize(t.Rem(.85)))
				for _, state := range states {
					ui.Column().Style(style.Gap(t.Space(2))).Children(func() {
						ui.Text(labelFor(state)).Style(style.FontSize(t.Rem(.78)), style.TextColor(style.Palette.TextMuted))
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
