package asterviz

import (
	"fmt"
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

// AbstractCalcKind selects the abstract scientific visualization structure for Calculator.
type AbstractCalcKind string

const (
	CalcSingleDilution AbstractCalcKind = "single_dilution"
	CalcMultiComponent AbstractCalcKind = "multi_component"
	CalcSerialDilution AbstractCalcKind = "serial_dilution"
)

// ConcPresetOption represents a pre-computed concentration selector pill (e.g. 5× / 10× / 20×).
type ConcPresetOption struct {
	Label    string
	Selected bool
	OnSelect func()
}

// RatioSegment represents one pre-computed proportional segment of a stacked ratio bar.
type RatioSegment struct {
	ID             string
	Label          string
	VolumeText     string
	PctText        string
	Fraction       float64 // Pre-computed in [0, 1]
	IsStock        bool
	IsMicroZoom    bool   // True when micro-volume (< 2%) merits a hairline zoomed inset
	ZoomDetailText string // Pre-computed inset label (e.g. "65 µL / 15 mL = 0.43%")
}

// ComponentFlowItem represents one pre-computed input stream for Multi-Component convergence.
type ComponentFlowItem struct {
	ID           string
	Name         string
	StockText    string
	TransferText string
	PctText      string
	Fraction     float64 // Pre-computed in [0, 1]
	IsMicro      bool
}

// SerialStepItem represents one pre-computed step in a log-shaded serial dilution ladder.
type SerialStepItem struct {
	StepIndex    int
	Label        string
	ConcText     string
	TransferText string // e.g. "→ 100 µL" to next step
	TotalVolText string
	ShadeNorm    float64 // Pre-computed log-normalized intensity in [0, 1]
}

// AbstractCalcViewData holds ONLY pre-computed display data for RenderAbstractCalculator.
// RenderAbstractCalculator never evaluates formulas or computes dilutions on its own.
type AbstractCalcViewData struct {
	CategoryLabel       string // e.g. "PREPARATION / CALCULATION"
	Title               string
	FormulaSummary      string
	TargetVolumeText    string // Pre-computed, rendered with tnum
	TargetConcText      string
	Kind                AbstractCalcKind
	Density             DensityLevel
	ConcPresets         []ConcPresetOption
	Segments            []RatioSegment
	Components          []ComponentFlowItem
	LadderSteps         []SerialStepItem
	ContainerCandidates []ContainerCandidate
	Disclaimer          string
}

// RenderAbstractCalculator renders publication-grade abstract Calculator visuals
// consuming ONLY pre-computed AbstractCalcViewData across 4 density levels.
func RenderAbstractCalculator(c *ui.Context, tok theme.Tokens, state AbstractCalcViewData) {
	density := state.Density
	if !IsValidDensity(density) {
		density = DensityOperate
	}

	if density == DensityMicro {
		renderAbstractCalcMicro(tok, state)
		return
	}

	winSize := c.Size()
	vw := winSize.Peek().Width
	mobile := vw > 0 && vw < 680

	pad := float32(tok.Spacing16)
	gap := float32(tok.Spacing12)
	if density == DensityCompact || mobile {
		pad = float32(tok.Spacing12)
		gap = float32(tok.Spacing8)
	} else if density == DensityOperate {
		pad = float32(tok.Spacing24)
		gap = float32(tok.Spacing16)
	}

	cat := strings.TrimSpace(state.CategoryLabel)
	if cat == "" {
		cat = "PREPARATION / CALCULATION"
	}
	title := strings.TrimSpace(state.Title)
	if title == "" {
		title = "工作液配制"
	}

	card := ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(pad),
		s.Background(tok.Surface),
		s.Radius(float32(tok.PanelRadius)),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Gap(gap),
	)
	card.Children(func() {
		renderEditorialHeader(tok, cat, title, state, density, mobile)

		if len(state.ConcPresets) > 0 && (density == DensityBody || density == DensityOperate) {
			renderConcPresetPills(tok, state.ConcPresets)
		}

		// Hairline divider between header and primary visual
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))

		switch state.Kind {
		case CalcMultiComponent:
			renderMultiComponentAbstract(tok, state, density, mobile)
		case CalcSerialDilution:
			renderSerialDilutionAbstract(tok, state, density, mobile)
		default:
			renderSingleDilutionRatioBar(tok, state, density)
		}

		if len(state.ContainerCandidates) > 0 && density != DensityCompact {
			renderContainerCandidateStrip(tok, state.ContainerCandidates, state.Disclaimer, density)
		}
	})
}

func renderAbstractCalcMicro(tok theme.Tokens, state AbstractCalcViewData) {
	title := strings.TrimSpace(state.Title)
	if title == "" {
		title = "配液"
	}
	summary := strings.TrimSpace(state.FormulaSummary)
	if summary == "" {
		summary = state.TargetVolumeText
	}
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
		s.Background(tok.Surface),
		s.Radius(float32(tok.ControlRadius)),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Align(s.Center),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		ui.Box().Style(
			s.Width(float32(tok.Spacing8)),
			s.Height(float32(tok.Spacing8)),
			s.Radius(float32(tok.PillRadius)),
			s.Background(toStyleColor(EditorialSteelBlue)),
		)
		ui.Text(title).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontWeight(s.Semibold),
			s.TextColor(tok.Text),
		)
		ui.Spacer()
		if state.TargetConcText != "" {
			ui.Text(state.TargetConcText).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.TextMuted),
			)
		}
		ui.Text(summary).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontFeatures("tnum"),
			s.FontWeight(s.Semibold),
			s.TextColor(tok.Text),
		)
	})
}

func renderEditorialHeader(tok theme.Tokens, cat, title string, state AbstractCalcViewData, density DensityLevel, mobile bool) {
	steelAccent := toStyleColor(EditorialSteelDeep)
	if tok.Dark {
		steelAccent = toStyleColor(EditorialSteelLight)
	}

	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Wrap(mobile),
		s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Text(cat).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontWeight(s.Semibold),
				s.TextColor(steelAccent),
			)
			ui.Text(title).Style(
				s.FontSize(float32(tok.TextSection)),
				s.FontWeight(s.Bold),
				s.TextColor(tok.Text),
			)
			if state.FormulaSummary != "" && density != DensityCompact {
				ui.Text(state.FormulaSummary).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.TextMuted),
				)
			}
		})

		if state.TargetVolumeText != "" || state.TargetConcText != "" {
			ui.Column().Style(s.Align(s.End), s.Gap(float32(tok.Spacing4))).Children(func() {
				if state.TargetVolumeText != "" {
					ui.Text(state.TargetVolumeText).Style(
						s.FontSize(float32(tok.TextPage)),
						s.FontWeight(s.Bold),
						s.FontFeatures("tnum"),
						s.TextColor(tok.Text),
					)
				}
				if state.TargetConcText != "" {
					ui.Text(state.TargetConcText).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontFeatures("tnum"),
						s.TextColor(tok.TextMuted),
					)
				}
			})
		}
	})
}

func renderConcPresetPills(tok theme.Tokens, presets []ConcPresetOption) {
	steelMid := toStyleColor(EditorialSteelBlue)
	steelDeep := toStyleColor(EditorialSteelDeep)
	if tok.Dark {
		steelDeep = toStyleColor(EditorialSteelLight)
	}

	ui.Row().Style(
		s.Width(s.Fill),
		s.Wrap(true),
		s.Align(s.Center),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		ui.Text("母液倍率").Style(
			s.FontSize(float32(tok.TextMeta)),
			s.TextColor(tok.TextMuted),
		)
		for _, opt := range presets {
			o := opt
			bg := tok.Elevated
			bd := tok.BorderSubtle
			fg := tok.TextMuted
			if o.Selected {
				bg = steelMid.Alpha(0.16)
				bd = steelMid
				fg = steelDeep
			}
			btn := ui.ButtonBase().Style(
				s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
				s.Radius(float32(tok.PillRadius)),
				s.Background(bg),
				s.BorderWidth(1),
				s.BorderColor(bd),
			)
			if o.OnSelect != nil {
				btn.OnClick(o.OnSelect)
			}
			btn.Children(func() {
				ui.Text(o.Label).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontWeight(s.Semibold),
					s.FontFeatures("tnum"),
					s.TextColor(fg),
				)
			})
		}
	})
}

func segmentColors(tok theme.Tokens, seg RatioSegment, idx int) (fill s.Color, textOnFill s.Color) {
	steelBlue := toStyleColor(EditorialSteelBlue)
	steelDeep := toStyleColor(EditorialSteelDeep)
	steelLight := toStyleColor(EditorialSteelLight)
	steelMist := toStyleColor(EditorialSteelMist)
	amber := toStyleColor(EditorialWarmAmber)

	if seg.IsStock {
		if idx%2 == 1 {
			return amber, tok.AccentText
		}
		if tok.Dark {
			return steelBlue, tok.Text
		}
		return steelDeep, tok.AccentText
	}
	if tok.Dark {
		return theme.MixColor(tok.Elevated, steelLight, 0.28), tok.Text
	}
	return steelMist, toStyleColor(EditorialSlateInk)
}

func renderSingleDilutionRatioBar(tok theme.Tokens, state AbstractCalcViewData, density DensityLevel) {
	barH := float32(tok.Spacing24)
	if density == DensityOperate {
		barH = float32(tok.Spacing32)
	} else if density == DensityCompact {
		barH = float32(tok.Spacing16)
	}

	renderProportionalRatioBar(tok, state.Segments, barH)

	// Exact tnum volume & percentage legend rows
	if len(state.Segments) > 0 {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(true),
			s.Gap(float32(tok.Spacing16)),
		).Children(func() {
			for i, seg := range state.Segments {
				swatch, _ := segmentColors(tok, seg, i)
				ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Box().Style(
						s.Width(float32(tok.Spacing8)),
						s.Height(float32(tok.Spacing8)),
						s.Radius(float32(tok.ControlRadius)),
						s.Background(swatch),
					)
					ui.Text(seg.Label).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontWeight(s.Semibold),
						s.TextColor(tok.Text),
					)
					ui.Text(seg.VolumeText).Style(
						s.FontSize(float32(tok.TextData)),
						s.FontFeatures("tnum"),
						s.TextColor(tok.Text),
					)
					if seg.PctText != "" {
						ui.Text(seg.PctText).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.FontFeatures("tnum"),
							s.TextColor(tok.TextMuted),
						)
					}
				})
			}
		})
	}

	// Hairline zoomed inset for micro-volumes (e.g. 0.43%)
	for _, seg := range state.Segments {
		if seg.IsMicroZoom && seg.ZoomDetailText != "" {
			renderMicroZoomInset(tok, seg)
		}
	}
}

func renderProportionalRatioBar(tok theme.Tokens, segments []RatioSegment, barH float32) {
	if len(segments) == 0 {
		return
	}
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(barH),
		s.Radius(float32(tok.ControlRadius)),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Background(tok.Elevated),
	).Children(func() {
		for i, seg := range segments {
			fill, _ := segmentColors(tok, seg, i)
			frac := seg.Fraction
			if frac < 0 {
				frac = 0
			}
			if frac > 1 {
				frac = 1
			}
			// Keep micro-volumes visible as a crisp hairline without distorting the main bar
			if frac > 0 && frac < 0.015 {
				ui.Box().Style(
					s.Width(2),
					s.Height(s.Fill),
					s.Background(fill),
				)
				continue
			}
			weight := float32(frac * 100.0)
			if weight <= 0 {
				continue
			}
			ui.Box().Style(
				s.Grow(weight),
				s.Height(s.Fill),
				s.Background(fill),
			)
		}
	})
}

func renderMicroZoomInset(tok theme.Tokens, seg RatioSegment) {
	steelMid := toStyleColor(EditorialSteelBlue)
	steelDeep := toStyleColor(EditorialSteelDeep)
	if tok.Dark {
		steelDeep = toStyleColor(EditorialSteelLight)
	}

	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		s.Background(tok.Elevated),
		s.Radius(float32(tok.ControlRadius)),
		s.BorderWidth(1),
		s.BorderColor(steelMid.Alpha(0.45)),
		s.Align(s.Center),
		s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		// Hairline callout indicator
		ui.Box().Style(
			s.Width(2),
			s.Height(float32(tok.Spacing16)),
			s.Background(steelMid),
		)
		ui.Text("微量放大镜").Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontWeight(s.Semibold),
			s.TextColor(steelDeep),
		)
		ui.Text(seg.Label).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.TextColor(tok.Text),
		)
		ui.Spacer()
		ui.Text(seg.ZoomDetailText).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontFeatures("tnum"),
			s.FontWeight(s.Semibold),
			s.TextColor(tok.Text),
		)
	})
}

func renderMultiComponentAbstract(tok theme.Tokens, state AbstractCalcViewData, density DensityLevel, mobile bool) {
	steelMid := toStyleColor(EditorialSteelBlue)
	steelDeep := toStyleColor(EditorialSteelDeep)
	if tok.Dark {
		steelDeep = toStyleColor(EditorialSteelLight)
	}
	amber := toStyleColor(EditorialWarmAmber)

	// Top component pills
	if len(state.Components) > 0 {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(mobile),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			for i, comp := range state.Components {
				accent := steelMid
				if i%3 == 2 {
					accent = amber
				}
				ui.Column().Style(
					s.Grow(1),
					s.MinWidth(0),
					s.Padding(float32(tok.Spacing8)),
					s.Background(tok.Elevated),
					s.Radius(float32(tok.ControlRadius)),
					s.BorderWidth(1),
					s.BorderColor(tok.BorderSubtle),
					s.Gap(float32(tok.Spacing4)),
				).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Box().Style(
							s.Width(float32(tok.Spacing8)),
							s.Height(float32(tok.Spacing8)),
							s.Radius(float32(tok.PillRadius)),
							s.Background(accent),
						)
						ui.Text(comp.Name).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.FontWeight(s.Semibold),
							s.TextColor(tok.Text),
						)
					})
					if comp.StockText != "" && density != DensityCompact {
						ui.Text(comp.StockText).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.TextColor(tok.TextMuted),
						)
					}
					ui.Text(comp.TransferText).Style(
						s.FontSize(float32(tok.TextData)),
						s.FontFeatures("tnum"),
						s.FontWeight(s.Bold),
						s.TextColor(steelDeep),
					)
				})
			}
		})

		// Top convergence flow canvas (min visible stroke width >= 1.5px, labeled)
		if density != DensityCompact {
			flowH := float32(tok.Spacing48)
			comps := state.Components
			ui.Box().Style(s.Width(s.Fill), s.Height(flowH)).Draw(func(p *ui.Painter, r ui.Rect) {
				n := len(comps)
				if n == 0 || r.W <= 0 || r.H <= 0 {
					return
				}
				targetX := r.X + r.W*0.5
				targetY := r.Y + r.H - 2
				for i, comp := range comps {
					srcX := r.X + (float32(i)+0.5)*r.W/float32(n)
					srcY := r.Y + 2
					strokeW := float32(1.5 + math.Min(3.5, comp.Fraction*5.0))
					if strokeW < 1.5 {
						strokeW = 1.5
					}
					col := steelMid
					if i%3 == 2 {
						col = amber
					}
					path := (&ui.Path{}).
						MoveTo(srcX, srcY).
						CubeTo(srcX, r.Y+r.H*0.55, targetX, r.Y+r.H*0.45, targetX, targetY)
					p.StrokePath(path, strokeW, col)

					lbl := comp.PctText
					if lbl == "" {
						lbl = comp.TransferText
					}
					if lbl != "" {
						p.Text(p.ShapeText(lbl, s.FontSize(float32(tok.TextMeta)), 0), srcX+6, r.Y+r.H*0.28, tok.TextMuted)
					}
				}
			})
		}
	}

	// Bottom proportional ratio bar
	barH := float32(tok.Spacing24)
	if density == DensityCompact {
		barH = float32(tok.Spacing16)
	}
	renderProportionalRatioBar(tok, state.Segments, barH)
}

func renderSerialDilutionAbstract(tok theme.Tokens, state AbstractCalcViewData, density DensityLevel, mobile bool) {
	steelMist := toStyleColor(EditorialSteelMist)
	steelDeep := toStyleColor(EditorialSteelDeep)
	if tok.Dark {
		steelMist = tok.Elevated
		steelDeep = toStyleColor(EditorialSteelBlue)
	}

	if len(state.LadderSteps) == 0 {
		return
	}

	ui.Row().Style(
		s.Width(s.Fill),
		s.Wrap(mobile),
		s.Align(s.Center),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		for i, step := range state.LadderSteps {
			shade := step.ShadeNorm
			if shade < 0 {
				shade = 0
			}
			if shade > 1 {
				shade = 1
			}
			bg := theme.MixColor(steelMist, steelDeep, float32(shade))
			fg := tok.Text
			if !tok.Dark && shade > 0.55 {
				fg = tok.AccentText
			}

			ui.Column().Style(
				s.Grow(1),
				s.MinWidth(0),
				s.Padding(float32(tok.Spacing8)),
				s.Background(bg),
				s.Radius(float32(tok.ControlRadius)),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
				s.Gap(float32(tok.Spacing4)),
			).Children(func() {
				ui.Text(step.Label).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontWeight(s.Semibold),
					s.TextColor(fg),
				)
				ui.Text(step.ConcText).Style(
					s.FontSize(float32(tok.TextData)),
					s.FontFeatures("tnum"),
					s.FontWeight(s.Bold),
					s.TextColor(fg),
				)
				if step.TotalVolText != "" && density != DensityCompact {
					ui.Text(step.TotalVolText).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontFeatures("tnum"),
						s.TextColor(fg),
					)
				}
			})

			// Transfer volume callout between ladder steps
			if i < len(state.LadderSteps)-1 && step.TransferText != "" {
				ui.Text(step.TransferText).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.FontWeight(s.Semibold),
					s.TextColor(tok.TextMuted),
				)
			}
		}
	})
}

func renderContainerCandidateStrip(tok theme.Tokens, cands []ContainerCandidate, disclaimer string, density DensityLevel) {
	if len(cands) == 0 {
		return
	}
	limit := len(cands)
	if density == DensityBody && limit > 2 {
		limit = 2
	} else if limit > 3 {
		limit = 3
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		s.Background(tok.Elevated),
		s.Radius(float32(tok.ControlRadius)),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Gap(float32(tok.Spacing4)),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(true),
			s.Align(s.Center),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Text("建议容器").Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontWeight(s.Semibold),
				s.TextColor(tok.TextMuted),
			)
			for i := 0; i < limit; i++ {
				cnd := cands[i]
				badgeBg := tok.Surface
				if i == 0 {
					badgeBg = toStyleColor(EditorialSteelBlue).Alpha(0.14)
				}
				ui.Row().Style(
					s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					s.Radius(float32(tok.PillRadius)),
					s.Background(badgeBg),
					s.BorderWidth(1),
					s.BorderColor(tok.BorderSubtle),
					s.Align(s.Center),
					s.Gap(float32(tok.Spacing4)),
				).Children(func() {
					ui.Text(cnd.Name).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontWeight(s.Semibold),
						s.TextColor(tok.Text),
					)
					ui.Text(fmt.Sprintf("%.0f%%", cnd.FillFraction*100)).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontFeatures("tnum"),
						s.TextColor(tok.TextMuted),
					)
				})
			}
		})

		disc := strings.TrimSpace(disclaimer)
		if disc == "" {
			disc = cands[0].Disclaimer
		}
		if disc != "" && density == DensityOperate {
			ui.Text(disc).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.TextColor(tok.TextMuted),
			)
		}
	})
}
