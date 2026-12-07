// Package workflownode draws one step of an experiment design as an Onevra
// card: the same soft surface, hairline border, 14-point corners and type
// scale as every other card in AsterLab.
package workflownode

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"
)

type NodeKind string

const (
	KindMaterial   NodeKind = "material"
	KindOperation  NodeKind = "operation"
	KindInstrument NodeKind = "instrument"
)

type NodeState string

const (
	StateDefault  NodeState = "default"
	StateHover    NodeState = "hover"
	StateSelected NodeState = "selected"
	StateError    NodeState = "error"
	StateDisabled NodeState = "disabled"
)

type ParamItem struct {
	Key string
	Val string
}

type NodeProps struct {
	ID        string
	Kind      NodeKind
	Order     string
	Tag       string
	Title     string
	Params    []ParamItem
	State     NodeState
	ErrorText string
	// Composite and ChildCount mark a step that contains a ProtocolBlock
	// definition. The card remains read-only for that definition.
	Composite   bool
	ChildCount  int
	Instruction string
	ParamStatus string
}

const (
	// CardWidth and CardHeight are the card's unscaled size in DIPs. The
	// canvas positions nodes by these, so it must know them before layout.
	CardWidth  float32 = 224
	CardHeight float32 = 128
)

// View builds the card at the given canvas scale. The caller positions it; the
// card owns only its face and its click.
func View(props NodeProps, scale float32, onClick func()) ui.Element {
	c := ui.Current()
	if scale <= 0 {
		scale = 1
	}
	t := c.Theme()
	border := s.Palette.Border
	tagColor := s.Palette.TextMuted
	iconColor := s.Palette.Text
	switch props.State {
	case StateHover:
		border = t.Border.Mix(t.Text, .35)
	case StateSelected:
		border, tagColor, iconColor = s.Palette.Accent, s.Palette.Accent, s.Palette.Accent
	case StateError:
		border, tagColor = s.Palette.Danger, s.Palette.Danger
	case StateDisabled:
		tagColor, iconColor = s.Palette.TextMuted, s.Palette.TextMuted
	}
	radius := float32(14) * scale
	card := ui.Box().Size(CardWidth*scale, CardHeight*scale).Children(func() {
		// TODO(mygo 1.0): .Padding(t.Space(3) * scale) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(1.5) * scale) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Shadow(t.Space(.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(t.Space(3)*scale, t.Space(3)*scale), s.Gap(t.Space(1.5)*scale), s.Radius(radius), s.Background(s.Palette.
			Surface), s.BorderWidth(1.5), s.BorderColor(border), s.Shadow(s.BoxShadow{X: 0, Y: t.Space(.5), Blur: t.Space(3), Spread: 0, Color: s.RGBA(0, 0, 0, .05)})).
			Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center)).Children(func() {
					components.Text(tagText(props)).FontSize(t.Rem(.76) * scale).
						TextColor(tagColor).SingleLine()
					ui.Spacer()
					components.Text(orderText(props)).FontSize(t.Rem(.76) * scale).
						TextColor(s.Palette.TextMuted).Shrink(0)
				})
				// TODO(mygo 1.0): .Gap(t.Space(2) * scale) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Gap(t.Space(2)*scale), s.Align(s.Center)).Children(func() {
					iconTile(props.Kind, scale, border, iconColor)
					// TODO(mygo 1.0): .Gap(t.Space(.5) * scale) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(.5)*scale)).Children(func() {
						components.Text(props.Title).FontSize(t.Rem(.95) * scale).
							FontWeight(500).SingleLine().Ellipsis("…")
						if props.Instruction != "" {
							components.Text(props.Instruction).FontSize(t.Rem(.68) * scale).
								TextColor(s.Palette.TextMuted).SingleLine().Ellipsis("…")
						}
					})
				})
				ui.Divider()
				params(props, scale)
			})
	})
	if props.State != StateDisabled && onClick != nil {
		card.OnClick(onClick)
	}
	return card
}

// iconTile is the small rounded tile before the title, matching Onevra's
// leading slots.
func iconTile(kind NodeKind, scale float32, border, color s.Color) {
	c := ui.Current()
	t := c.Theme()
	size := t.Space(7) * scale
	// TODO(mygo 1.0): .Radius(t.Space(2) * scale) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Size(size, size).Style(s.NoShrink(true), s.Radius(t.Space(2)*scale), s.Background(s.Palette.
		Background), s.BorderWidth(1), s.BorderColor(border), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		components.Icon(kindIcon(kind)).Size(size*.55, size*.55).Shrink(0).TextColor(color)
	})
}

// params lists up to two recorded parameters, the same muted key and plain
// value pairing the inspector uses.
func params(props NodeProps, scale float32) {
	c := ui.Current()
	t := c.Theme()
	if props.ErrorText != "" {
		components.Text("⚠ " + props.ErrorText).FontSize(t.Rem(.78) * scale).
			TextColor(s.Palette.Danger).SingleLine().Ellipsis("…")
		return
	}
	if len(props.Params) == 0 {
		label, color := "未填写参数", s.Palette.TextMuted
		if props.ParamStatus != "" {
			label = props.ParamStatus
			if strings.Contains(label, "未解析") {
				color = s.Palette.Warning
			}
		}
		components.Text(label).FontSize(t.Rem(.78) * scale).TextColor(color)
		return
	}
	for i, param := range props.Params {
		if i == 2 {
			break
		}
		// TODO(mygo 1.0): .Gap(t.Space(2) * scale) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(t.Space(2)*scale)).Children(func() {
			components.Text(param.Key).FontSize(t.Rem(.78) * scale).
				TextColor(s.Palette.TextMuted).SingleLine()
			ui.Spacer()
			components.Text(param.Val).FontSize(t.Rem(.78) * scale).
				SingleLine().Ellipsis("…").Shrink(0)
		})
	}
}

func tagText(props NodeProps) string {
	if props.Tag != "" {
		return props.Tag
	}
	if props.Composite {
		return fmt.Sprintf("子流程 · %d 步", props.ChildCount)
	}
	return defaultKindTag(props.Kind)
}

func orderText(props NodeProps) string {
	if props.Order != "" {
		return props.Order
	}
	return "01"
}

func defaultKindTag(k NodeKind) string {
	switch k {
	case KindMaterial:
		return "材料 · 样本"
	case KindInstrument:
		return "分析仪器"
	default:
		return "操作步骤"
	}
}

func kindIcon(k NodeKind) *ui.SVG {
	switch k {
	case KindMaterial:
		return lucide.FlaskConical()
	case KindInstrument:
		return lucide.Microscope()
	}
	return lucide.Pipette()
}
