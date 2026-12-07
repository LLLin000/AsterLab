package plate

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

// LaneState is one 1D container position: a tube-rack slot or an
// animal-number sequence entry (Core canonical form Lane<N>). Status names
// share the 2D plate palette (recorded/missing/excluded/invalid) so the strip
// never invents its own state colours (UX-P3, UX-DESIGN).
type LaneState struct {
	Position string
	SampleID string
	Group    string
	Status   string
	HasValue bool
}

// RackProps renders a 1D lane strip instead of a 2D matrix. Position labels
// are coordinates and stay visible under the blind mask; only group
// treatment identity is hidden (UX-P2, UX-P4).
type RackProps struct {
	Lanes       []LaneState
	Blind       bool
	Selected    string
	OnSelect    func(position string)
	Interactive bool
}

// LanePosition returns the Core canonical 1D coordinate for a zero-based
// slot: Lane1, Lane2, … (BE-09: Lane<N>/L<N>/Tube<N> ≡ A<N>, stored Lane<N>).
func LanePosition(i int) string {
	return "Lane" + strconv.Itoa(i+1)
}

// laneFill maps a lane status to the shared 2D plate palette: recorded tints
// accent, excluded warns, invalid dangers, missing stays canvas.
func laneFill(lane LaneState, t *ui.Theme, tokens theme.Tokens) s.Color {
	switch lane.Status {
	case "excluded":
		return tokens.WarningBg
	case "invalid":
		return tokens.DangerBg
	default:
		if lane.HasValue {
			return tokens.Accent.Alpha(.10)
		}
		return tokens.Canvas
	}
}

// Rack renders the tube-rack / animal-number sequence as a wrapped strip of
// lane chips (UX-P4: a sequence reads as a sequence, not a plate matrix).
// Click selects one lane; clicking it again clears it.
func Rack(props RackProps) {
	c := ui.Current()
	th := c.Theme()
	t := theme.GetTokens(th)
	recorded := 0
	for _, lane := range props.Lanes {
		if lane.HasValue {
			recorded++
		}
	}
	// TODO(mygo 1.0): .Gap(float32(t.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(t.Spacing8))).Children(func() {
		// TODO(mygo 1.0): .Gap(float32(t.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(t.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(t.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("%d 管架", len(props.Lanes)).Style(s.FontSize(float32(t.TextMeta)), s.FontWeight(600), s.TextColor(s.Palette.Text), s.FontFeatures("tnum")).ContentTransition(theme.NumericRoll(false))
			// TODO(mygo 1.0): .FontSize(float32(t.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("已记录 %d · 缺失 %d", recorded, len(props.Lanes)-recorded).
				Style(s.FontSize(float32(t.TextMeta)), s.TextColor(s.Palette.TextMuted), s.FontFeatures("tnum")).ContentTransition(theme.NumericRoll(false))
			ui.Spacer()
			if props.Blind {
				// TODO(mygo 1.0): .FontSize(float32(t.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("已设盲 · 分组已隐藏").Style(s.FontSize(float32(t.TextMeta)), s.TextColor(s.Palette.TextMuted))
			}
		})
		// TODO(mygo 1.0): .Gap(float32(t.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(float32(t.Spacing8))).Children(func() {
			for _, lane := range props.Lanes {
				lane := lane
				selected := props.Selected == lane.Position && lane.Position != ""
				border := t.Border
				if selected {
					border = t.Accent
				}
				// TODO(mygo 1.0): .Background(laneFill(lane, th, t)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				chip := ui.ButtonBase().Style(s.Padding(6, 10), s.Radius(6), s.Background(laneFill(lane, th, t)), s.BorderWidth(1), s.BorderColor(border))
				if !lane.HasValue {
					theme.ApplyRecessedWell(chip, t)
				}
				chip.Children(func() {
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text(lane.Position).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(s.Palette.Text), s.FontFeatures("tnum"))
						label := lane.SampleID
						if label == "" {
							label = "未分配"
						}
						ui.Text(label).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
						if !props.Blind && lane.Group != "" {
							ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
								// TODO(mygo 1.0): .Background(GroupColor(lane.Group, th.Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Size(8, 8).Style(s.Radius(4), s.Background(GroupColor(lane.Group, th.Dark)))
								ui.Text(lane.Group).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
							})
						}
					})
				})
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if chip.Clicked() && props.Interactive && lane.Position != "" {
					next := lane.Position
					if props.Selected == lane.Position && props.OnSelect != nil {
						next = ""
					}
					if props.OnSelect != nil {
						props.OnSelect(next)
					}
				}
			}
		})
		// TODO(mygo 1.0): .FontSize(float32(t.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("%d 个位置 · 单击选择", len(props.Lanes)).Style(s.FontSize(float32(t.TextMeta)), s.TextColor(s.Palette.TextMuted), s.FontFeatures("tnum")).ContentTransition(theme.NumericRoll(false))
	})
}
