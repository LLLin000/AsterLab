package asterviz

import (
	"fmt"
	"math"
	"strings"

	"github.com/LLLin000/AsterUI/geo"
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

	cat := strings.TrimSpace(state.CategoryLabel)
	if cat == "" {
		cat = "PREPARATION / CALCULATION"
	}
	title := strings.TrimSpace(state.Title)
	if title == "" {
		title = "工作液配制"
	}

	host := ui.Column().Style(s.Width(s.Fill))
	isMobile := containerNarrow(c, host)
	host.Children(func() {
		ui.DynamicOn(isMobile, func(mobile bool) {
			pad := float32(tok.Spacing16)
			gap := float32(tok.Spacing12)
			if density == DensityCompact || mobile {
				pad = float32(tok.Spacing12)
				gap = float32(tok.Spacing8)
			} else if density == DensityOperate {
				pad = float32(tok.Spacing24)
				gap = float32(tok.Spacing16)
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
					renderMultiComponentAbstract(c, tok, state, density, mobile)
				case CalcSerialDilution:
					renderSerialDilutionAbstract(c, tok, state, density, mobile)
				default:
					renderSingleDilutionRatioBar(c, tok, state, density)
				}

				if len(state.ContainerCandidates) > 0 && density != DensityCompact {
					renderContainerCandidateStrip(tok, state.ContainerCandidates, state.Disclaimer, density)
				}
			})
		})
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
		geo.StatusGlyph(
			tok.Tokens,
			geo.StatusActive,
			geo.WithStatusSize(12),
			geo.WithStatusProgress(1.0),
			geo.WithStatusColor(toStyleColor(EditorialSteelBlue)),
			geo.WithStatusLabel("计算摘要"),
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
				s.Radius(float32(tok.ControlRadius)),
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

func toRatioSegmentSpecs(segments []RatioSegment) []RatioSegmentSpec {
	specs := make([]RatioSegmentSpec, 0, len(segments))
	for i, seg := range segments {
		tone := RatioToneNeutral
		if seg.IsStock {
			if i%2 == 1 {
				tone = RatioToneAccent
			} else {
				tone = RatioTonePrimary
			}
		}
		specs = append(specs, RatioSegmentSpec{
			ID:             seg.ID,
			Label:          seg.Label,
			ValueText:      seg.VolumeText,
			PctText:        seg.PctText,
			Fraction:       seg.Fraction,
			Tone:           tone,
			IsMicroZoom:    seg.IsMicroZoom,
			ZoomDetailText: seg.ZoomDetailText,
		})
	}
	return specs
}

func renderSingleDilutionRatioBar(c *ui.Context, tok theme.Tokens, state AbstractCalcViewData, density DensityLevel) {
	barH := float32(tok.Spacing24)
	if density == DensityOperate {
		barH = float32(tok.Spacing32)
	} else if density == DensityCompact {
		barH = float32(tok.Spacing16)
	}

	RenderStackedRatioBar(c, tok, RatioBarSpec{
		Segments:      toRatioSegmentSpecs(state.Segments),
		BarHeight:     barH,
		ShowLegend:    true,
		ShowMicroZoom: true,
	})
}

func renderMultiComponentAbstract(c *ui.Context, tok theme.Tokens, state AbstractCalcViewData, density DensityLevel, mobile bool) {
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
	RenderStackedRatioBar(c, tok, RatioBarSpec{
		Segments:      toRatioSegmentSpecs(state.Segments),
		BarHeight:     barH,
		ShowLegend:    false,
		ShowMicroZoom: false,
	})
}

func renderSerialDilutionAbstract(c *ui.Context, tok theme.Tokens, state AbstractCalcViewData, density DensityLevel, mobile bool) {
	if len(state.LadderSteps) == 0 {
		return
	}
	nodes := make([]LadderNodeSpec, 0, len(state.LadderSteps))
	for _, step := range state.LadderSteps {
		nodes = append(nodes, LadderNodeSpec{
			StepIndex:      step.StepIndex,
			Label:          step.Label,
			PrimaryText:    step.ConcText,
			SecondaryText:  step.TotalVolText,
			TransitionText: step.TransferText,
			IntensityNorm:  step.ShadeNorm,
		})
	}
	RenderConcentrationLadder(c, tok, nodes, LadderSpec{
		Density: density,
		Wrap:    mobile,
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
				meterCol := tok.TextMuted.Alpha(0.75)
				if i == 0 {
					badgeBg = toStyleColor(EditorialSteelBlue).Alpha(0.14)
					meterCol = toStyleColor(EditorialSteelBlue)
				}
				if cnd.FillFraction > 0.90 {
					meterCol = tok.Warning
				}
				ui.Row().Style(
					s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					s.Radius(float32(tok.ControlRadius)),
					s.Background(badgeBg),
					s.BorderWidth(1),
					s.BorderColor(tok.BorderSubtle),
					s.Align(s.Center),
					s.Gap(float32(tok.Spacing8)),
				).Children(func() {
					ui.Text(cnd.Name).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontWeight(s.Semibold),
						s.TextColor(tok.Text),
					)
					geo.DensityMeter(
						tok.Tokens,
						float32(cnd.FillFraction),
						geo.WithDensityWidth(28),
						geo.WithDensityHeight(5),
						geo.WithDensityColor(meterCol),
						geo.WithDensityLabel(cnd.Name+" 装液率"),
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
