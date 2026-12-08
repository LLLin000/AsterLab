package asterviz

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func TestPrimitivesNonCalculatorCellCompositionHeadlessRender(t *testing.T) {
	for _, dark := range []bool{false, true} {
		tok := theme.LightTokens()
		th := theme.LightTheme()
		name := "light"
		if dark {
			tok = theme.DarkTokens()
			th = theme.DarkTheme()
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			tt := ui.NewTester(func() {
				c := ui.Current()
				c.SetTheme(th)
				ui.Column().Style(
					s.Width(s.Fill),
					s.Padding(float32(tok.Spacing16)),
					s.Gap(float32(tok.Spacing12)),
					s.Background(tok.Canvas),
				).Children(func() {
					RenderStackedRatioBar(c, tok, RatioBarSpec{
						ShowLegend:     true,
						ShowMicroZoom:  true,
						MicroZoomTitle: "微量亚群放大",
						Segments: []RatioSegmentSpec{
							{
								ID:        "cd4",
								Label:     "CD4+ T 细胞",
								ValueText: "4.25×10⁵",
								PctText:   "42.5%",
								Fraction:  0.425,
							},
							{
								ID:        "cd8",
								Label:     "CD8+ T 细胞",
								ValueText: "2.80×10⁵",
								PctText:   "28.0%",
								Fraction:  0.280,
							},
							{
								ID:        "bcell",
								Label:     "B 细胞",
								ValueText: "2.87×10⁵",
								PctText:   "28.7%",
								Fraction:  0.287,
							},
							{
								ID:             "rare_pb",
								Label:          "浆母细胞",
								ValueText:      "8.0×10³",
								PctText:        "0.8%",
								Fraction:       0.008,
								Tone:           RatioToneAccent,
								IsMicroZoom:    true,
								ZoomDetailText: "8.0×10³ / 1.0×10⁶ = 0.80%",
							},
						},
					})
				})
			}, 960, 480)
			tt.Frame()

			for _, want := range []string{
				"CD4+ T 细胞",
				"42.5%",
				"CD8+ T 细胞",
				"浆母细胞",
				"微量亚群放大",
				"8.0×10³ / 1.0×10⁶ = 0.80%",
			} {
				if !tt.HasText(want) {
					t.Fatalf("missing %q in cell composition %s render", want, name)
				}
			}
		})
	}
}

func TestPrimitivesNonCalculatorTemperatureGradientLadderHeadlessRender(t *testing.T) {
	tok := theme.LightTokens()
	th := theme.LightTheme()

	nodes := []LadderNodeSpec{
		{
			StepIndex:      1,
			Label:          "预孵育",
			PrimaryText:    "37.0 °C",
			SecondaryText:  "15 min",
			TransitionText: "→ +18 °C",
			IntensityNorm:  0.15,
		},
		{
			StepIndex:      2,
			Label:          "退火",
			PrimaryText:    "55.0 °C",
			SecondaryText:  "30 s",
			TransitionText: "→ +17 °C",
			IntensityNorm:  0.50,
		},
		{
			StepIndex:      3,
			Label:          "延伸",
			PrimaryText:    "72.0 °C",
			SecondaryText:  "45 s",
			TransitionText: "→ +23 °C",
			IntensityNorm:  0.75,
		},
		{
			StepIndex:     4,
			Label:         "热变性",
			PrimaryText:   "95.0 °C",
			SecondaryText: "10 min",
			IntensityNorm: 1.00,
		},
	}

	t.Run("body_shows_secondary_text", func(t *testing.T) {
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(th)
			ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing16)), s.Background(tok.Canvas)).Children(func() {
				RenderConcentrationLadder(c, tok, nodes, LadderSpec{
					Density: DensityBody,
				})
			})
		}, 1024, 360)
		tt.Frame()

		for _, want := range []string{"预孵育", "37.0 °C", "15 min", "→ +18 °C", "热变性", "95.0 °C", "10 min"} {
			if !tt.HasText(want) {
				t.Fatalf("missing %q in temperature gradient ladder", want)
			}
		}
	})

	t.Run("compact_hides_secondary_text", func(t *testing.T) {
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(th)
			ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing12)), s.Background(tok.Canvas)).Children(func() {
				RenderConcentrationLadder(c, tok, nodes, LadderSpec{
					Density: DensityCompact,
					Wrap:    true,
				})
			})
		}, 402, 480)
		tt.Frame()

		if !tt.HasText("37.0 °C") || !tt.HasText("95.0 °C") {
			t.Fatalf("expected primary temperature readouts in compact mode")
		}
		if tt.HasText("15 min") {
			t.Fatalf("did not expect secondary duration text in compact mode")
		}
	})
}

func TestPrimitivesEmptyAndEdgeCases(t *testing.T) {
	tok := theme.LightTokens()
	th := theme.LightTheme()

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(th)
		ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing16)), s.Background(tok.Canvas)).Children(func() {
			RenderStackedRatioBar(c, tok, RatioBarSpec{})
			RenderMicroZoomInset(c, tok, MicroZoomItem{})
			RenderConcentrationLadder(c, tok, nil)
			// Clamped negative/over-1 intensity and custom color override
			custom := EditorialWarmAmber
			RenderConcentrationLadder(c, tok, []LadderNodeSpec{
				{Label: "Min", PrimaryText: "0%", IntensityNorm: -0.5},
				{Label: "Max", PrimaryText: "100%", IntensityNorm: 1.5},
			}, LadderSpec{HighColor: &custom})
		})
	}, 640, 320)
	tt.Frame()

	if !tt.HasText("Min") || !tt.HasText("Max") {
		t.Fatalf("expected clamped ladder nodes to render")
	}
}
