// Package workflownode draws one step of an experiment design as an AsterUI
// card: the same soft surface, hairline border, 14-point corners and type
// scale as every other card in AsterLab.
package workflownode

import (
	"fmt"
	"strings"

	"github.com/LLLin000/AsterUI/icons/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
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
	tok := theme.GetTokens(t)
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
	card := ui.Box().Style(s.Width(CardWidth*scale), s.Height(CardHeight*scale)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(t.Space(3)*scale, t.Space(3)*scale), s.Gap(t.Space(1.5)*scale), s.Radius(radius), s.Background(s.Palette.
			Surface), s.BorderWidth(1.5), s.BorderColor(border), s.Shadow(s.BoxShadow{X: 0, Y: t.Space(.5), Blur: t.Space(3), Spread: 0, Color: tok.ShadowAmbient})).
			Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center)).Children(func() {
					ui.Text(tagText(props)).Style(s.FontSize(t.Rem(.76)*scale), s.TextColor(tagColor), s.SingleLine(true))
					ui.Spacer()
					ui.Text(orderText(props)).Style(s.FontSize(t.Rem(.76)*scale), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
				})
				ui.Row().Style(s.Gap(t.Space(2)*scale), s.Align(s.Center)).Children(func() {
					iconTile(props.Kind, scale, border, iconColor)
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(.5)*scale)).Children(func() {
						ui.Text(props.Title).Style(s.FontSize(t.Rem(.95)*scale), s.FontWeight(500), s.SingleLine(true), s.Ellipsis("…"))
						if props.Instruction != "" {
							ui.Text(props.Instruction).Style(s.FontSize(t.Rem(.68)*scale), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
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

// iconTile is the small rounded tile before the title, matching AsterUI's
// leading slots.
func iconTile(kind NodeKind, scale float32, border, color s.Color) {
	c := ui.Current()
	t := c.Theme()
	size := t.Space(7) * scale
	ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(t.Space(2)*scale), s.Background(s.Palette.
		Background), s.BorderWidth(1), s.BorderColor(border), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Icon(kindIcon(kind)).Style(s.Width(size*.55), s.Height(size*.55), s.NoShrink(true), s.TextColor(color))
	})
}

// params lists up to two recorded parameters, the same muted key and plain
// value pairing the inspector uses.
func params(props NodeProps, scale float32) {
	c := ui.Current()
	t := c.Theme()
	if props.ErrorText != "" {
		ui.Text("⚠ "+props.ErrorText).Style(s.FontSize(t.Rem(.78)*scale), s.TextColor(s.Palette.Danger), s.SingleLine(true), s.Ellipsis("…"))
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
		ui.Text(label).Style(s.FontSize(t.Rem(.78)*scale), s.TextColor(color))
		return
	}
	for i, param := range props.Params {
		if i == 2 {
			break
		}
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(t.Space(2)*scale)).Children(func() {
			ui.Text(param.Key).Style(s.FontSize(t.Rem(.78)*scale), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			ui.Spacer()
			ui.Text(param.Val).Style(s.FontSize(t.Rem(.78)*scale), s.SingleLine(true), s.Ellipsis("…"), s.NoShrink(true))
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
