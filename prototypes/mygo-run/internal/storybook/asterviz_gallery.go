package storybook

import (
	"fmt"
	"math"
	"os"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	"github.com/LLLin000/asterui/icons/lucide"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
)

// --- Pure Scientific Calculation Helper ---

type astervizDilutionState struct {
	StockX      float64
	StockML     float64
	TotalML     float64
	SolventML   float64
	FinalX      float64
	StockRatio  float64 // fraction of bottle capacity (1000 mL)
	TotalRatio  float64 // fraction of bottle capacity (1000 mL)
	IsTarget1X  bool
	ClampedNote string
}

func computeDilutionState(stockX, stockML, totalML float64) astervizDilutionState {
	if stockX < 1 {
		stockX = 1
	}
	if totalML < 100 {
		totalML = 100
	}
	if totalML > 1000 {
		totalML = 1000
	}
	clamped := ""
	if stockML < 5 {
		stockML = 5
	}
	if stockML > totalML {
		stockML = totalML
		clamped = "母液量已受限于目标总体积"
	}
	solventML := totalML - stockML
	finalX := stockX * stockML / totalML
	return astervizDilutionState{
		StockX:      stockX,
		StockML:     stockML,
		TotalML:     totalML,
		SolventML:   solventML,
		FinalX:      finalX,
		StockRatio:  stockML / 1000.0,
		TotalRatio:  totalML / 1000.0,
		IsTarget1X:  math.Abs(finalX-1.0) < 0.015,
		ClampedNote: clamped,
	}
}

// --- Native MyGo Draggable Slider (zero onevra/components dependency) ---

func renderNativeTrackSlider(tok theme.Tokens, fillCol s.Color, key, label, unit string, val *float64, lo, hi, step float64) {
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
			ui.Spacer()
			// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("%.0f %s", *val, unit).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.FontFeatures("tnum"))
		})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			decBtn := ui.ButtonBase().Key(key+"-dec").
				Style(s.Padding(0, float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle)).Label("-")
			decBtn.Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("−").Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
			})
			// TODO(mygo 1.0): this handler changes *val, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			decBtn.OnClick(func() {
				next := *val - step
				if next < lo {
					next = lo
				}
				*val = next
			})

			// TODO(mygo 1.0): .Height(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			track := ui.Box().Key(key+"-trk").Style(s.Grow(1), s.MinWidth(0), s.Height(float32(tok.Spacing24)))
			track.Draw(func(p *ui.Painter, r ui.Rect) {
				frac := float32((*val - lo) / (hi - lo))
				if frac < 0 {
					frac = 0
				}
				if frac > 1 {
					frac = 1
				}
				barH := float32(tok.Spacing4) + float32(tok.Spacing4)/2
				cy := r.Y + r.H*0.5
				bgRect := ui.Rect{X: r.X, Y: cy - barH*0.5, W: r.W, H: barH}
				p.Fill(bgRect, tok.BorderSubtle, barH*0.5)
				fillW := r.W * frac
				if fillW > 0 {
					p.Fill(ui.Rect{X: r.X, Y: cy - barH*0.5, W: fillW, H: barH}, fillCol, barH*0.5)
				}
				thumbR := float32(tok.Spacing8)
				tx := r.X + fillW
				if tx < r.X+thumbR {
					tx = r.X + thumbR
				}
				if tx > r.X+r.W-thumbR {
					tx = r.X + r.W - thumbR
				}
				thumbRect := ui.Rect{X: tx - thumbR, Y: cy - thumbR, W: thumbR * 2, H: thumbR * 2}
				p.Fill(thumbRect, tok.Surface, thumbR)
				p.Border(thumbRect, fillCol, 2, thumbR)
			})
			// TODO(mygo 1.0): Dragged is gone: .OnPointer gets the moves of a press on the element (Kind ui.PointerMove, X and Y in its box) wherever the pointer goes; .Draggable(offset, ui.DraggableOptions{…}) moves it with a *ui.Signal[ui.Point]
			if dx, _, ok := track.Dragged(); ok {
				b := track.Bounds()
				if b.W > 0 {
					delta := float64(dx/b.W) * (hi - lo)
					next := *val + delta
					if next < lo {
						next = lo
					}
					if next > hi {
						next = hi
					}
					*val = math.Round(next)
				}
			}

			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			incBtn := ui.ButtonBase().Key(key+"-inc").
				Style(s.Padding(0, float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle)).Label("+")
			incBtn.Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("+").Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
			})
			incBtn.OnClick(func() {
				next := *val + step
				if next > hi {
					next = hi
				}
				*val = next
			})
		})
	})
}

// --- Storybook Section Entry ---

func buildAsterVizGallerySection() kit.StorySection {
	return kit.StorySection{
		ID:       "asterviz-gallery",
		Group:    "动态可视化",
		NavTitle: "AsterViz V0.1/V0.2",
		Title:    "12. AsterViz · BioArt 分层动态科学可视化（V0.1 + V0.2）",
		Subtitle: "复用 labsticker BioArt SVG 资产拆解为 4 层动态部件（底壳 + ClipPath 60fps 液面 + 玻璃反光前景 + HitMask），零 onevra 组件依赖",
		Icon:     lucide.FlaskConical(),
		Render: func(tok theme.Tokens) {
			c := ui.Current()
			initPipette := parseEnvFloat("ASTERLAB_ASTERVIZ_PIPETTE_UL", 65)
			initStockX := parseEnvFloat("ASTERLAB_ASTERVIZ_STOCK_X", 10)
			initStockML := parseEnvFloat("ASTERLAB_ASTERVIZ_STOCK_ML", 80)
			initTotalML := parseEnvFloat("ASTERLAB_ASTERVIZ_TOTAL_ML", 500)

			// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
			pipetteUL := ui.Local(c.Root(), "av-pipette-ul", func() float64 { return initPipette })
			vesselKind := ui.Local(c.Root(), "av-vessel-kind", func() labsticker.VesselID { return labsticker.VesselFalcon15 })
			stockX := ui.Local(c.Root(), "av-stock-x", func() float64 { return initStockX })
			stockML := ui.Local(c.Root(), "av-stock-ml", func() float64 { return initStockML })
			totalML := ui.Local(c.Root(), "av-total-ml", func() float64 { return initTotalML })
			applied := ui.Local(c.Root(), "av-applied", func() bool { return false })

			// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
			vw, _ := c.Size()
			mobile := vw > 0 && vw < 680

			maxW := float32(tok.Spacing48) * 20 // 960px
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center)).Children(func() {
				var rootCol ui.Element
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if mobile {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					rootCol = ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing16)))
				} else {
					// TODO(mygo 1.0): .MaxWidth(maxW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					rootCol = ui.Column().Style(s.Width(s.Fill), s.MaxWidth(maxW), s.Gap(float32(tok.Spacing24)))
				}
				rootCol.Children(func() {
					renderAsterVizV01Pipette(tok, mobile, pipetteUL, vesselKind)
					renderAsterVizV02Dilution(tok, mobile, stockX, stockML, totalML, applied, initStockX, initStockML, initTotalML)
				})
			})
		},
	}
}

func parseEnvFloat(key string, fallback float64) float64 {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return fallback
	}
	return v
}

// --- V0.1: BioArt Layered Micropipette & Switchable Dynamic Vessels ---

func renderAsterVizV01Pipette(tok theme.Tokens, mobile bool, pipetteUL *float64, vesselKind *labsticker.VesselID) {
	fluidCol := labsticker.LiquidPBS.Mid

	// TODO(mygo 1.0): .Padding(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	card := ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing24)), s.Background(tok.Surface), s.Radius(float32(tok.PanelRadius)), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle), s.Gap(float32(tok.Spacing16)))
	card.Children(func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("V0.1 · BioArt 分层移液器与动态容器").Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("既有 labsticker SVG 拆解为玻璃底壳 + ClipPath 实时液面 + 玻璃高光前景；可上下拖动右侧容器液面").
					Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			})
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(labsticker.LiquidPBS.Mid.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(labsticker.LiquidPBS.Mid.Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)), s.Radius(float32(tok.PillRadius)), s.Background(labsticker.LiquidPBS.Mid.Alpha(0.14)), s.BorderWidth(1), s.BorderColor(labsticker.LiquidPBS.Mid.Alpha(0.35))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(labsticker.LiquidStockBlue.Mid) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("%.0f µL", *pipetteUL).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(labsticker.LiquidStockBlue.Mid), s.FontFeatures("tnum"))
			})
		})

		renderContent := func() {
			canvasW := float32(tok.Spacing48) * 6
			if mobile {
				canvasW = float32(tok.Spacing48) * 5
			}
			canvasH := float32(tok.Spacing48) * 4

			// TODO(mygo 1.0): .Width(canvasW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Height(canvasH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			sceneRow := ui.Row().Style(s.Width(canvasW), s.Height(canvasH), s.Padding(float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Canvas), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle), s.Align(s.Center), s.Justify(s.SpaceEvenly), s.Gap(float32(tok.Spacing8)))
			sceneRow.Children(func() {
				// BioArt Layered P100 Pipette
				// TODO(mygo 1.0): .Width(float32(tok.Spacing48)*2 + float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Height(canvasH - float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				pipEl := ui.Box().Key("av-pip-draw").Style(s.Width(float32(tok.Spacing48)*2+float32(tok.Spacing24)), s.Height(canvasH-float32(tok.Spacing16)))
				pipEl.Draw(func(p *ui.Painter, r ui.Rect) {
					frac := float32((*pipetteUL - 10) / 90.0)
					labsticker.DrawDynamicPipette(p, r, frac, labsticker.LiquidPBS)
				})

				// BioArt Layered Vessel (Falcon / GL45 / Erlenmeyer) with HitTest
				// TODO(mygo 1.0): .Width(float32(tok.Spacing48)*2 + float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Height(canvasH - float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				tubeEl := ui.Box().Key("av-tube-draw").Style(s.Width(float32(tok.Spacing48)*2+float32(tok.Spacing24)), s.Height(canvasH-float32(tok.Spacing16)))
				tubeEl.HitTest(func(x, y float32, r ui.Rect) bool {
					return labsticker.VesselHitTest(*vesselKind, x, y, r)
				})
				tubeEl.Draw(func(p *ui.Painter, r ui.Rect) {
					frac := float32(*pipetteUL / 100.0)
					labsticker.DrawDynamicVessel(p, r, *vesselKind, labsticker.DynamicLiquidOpts{
						FillFrac: frac,
						Palette:  labsticker.LiquidPBS,
					})
				})
				// TODO(mygo 1.0): Dragged is gone: .OnPointer gets the moves of a press on the element (Kind ui.PointerMove, X and Y in its box) wherever the pointer goes; .Draggable(offset, ui.DraggableOptions{…}) moves it with a *ui.Signal[ui.Point]
				if _, dy, ok := tubeEl.Dragged(); ok {
					next := *pipetteUL - float64(dy)*0.8
					if next < 10 {
						next = 10
					}
					if next > 100 {
						next = 100
					}
					*pipetteUL = math.Round(next)
				}
			})

			// Right: Vessel Switcher + Native Slider + Presets
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(float32(tok.Spacing12))).Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("容器部件").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
					for _, opt := range []struct {
						id  labsticker.VesselID
						lbl string
					}{
						{labsticker.VesselFalcon15, "15 mL Falcon"},
						{labsticker.VesselReagentGL45, "GL45 试剂瓶"},
						{labsticker.VesselErlenmeyer250, "250 mL 三角瓶"},
					} {
						opt := opt
						act := *vesselKind == opt.id
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						vb := ui.ButtonBase().Key("av-vk:"+string(opt.id)).
							Style(s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius))).Label(opt.lbl)
						if act {
							// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							vb.Background(labsticker.LiquidPBS.Mid.Alpha(0.14)).Border(1, labsticker.LiquidPBS.Mid.Alpha(0.45))
						} else {
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							vb.Background(tok.Elevated)
						}
						vb.Children(func() {
							col := tok.TextMuted
							if act {
								col = labsticker.LiquidStockBlue.Mid
							}
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(opt.lbl).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(col))
						})
						// TODO(mygo 1.0): this handler changes *vesselKind, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						vb.OnClick(func() {
							*vesselKind = opt.id
						})
					}
				})

				renderNativeTrackSlider(tok, fluidCol, "av-v01", "移液体积", "µL", pipetteUL, 10, 100, 5)

				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(func() {
					for _, preset := range []float64{20, 65, 100} {
						preset := preset
						act := math.Abs(*pipetteUL-preset) < 0.5
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						b := ui.ButtonBase().Key(fmt.Sprintf("av-pre-%.0f", preset)).
							Style(s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius))).Label(fmt.Sprintf("%.0f µL", preset))
						if act {
							// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							b.Background(labsticker.LiquidPBS.Mid.Alpha(0.14)).Border(1, labsticker.LiquidPBS.Mid.Alpha(0.45))
						} else {
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							b.Background(tok.Elevated)
						}
						b.Children(func() {
							col := tok.TextMuted
							if act {
								col = labsticker.LiquidStockBlue.Mid
							}
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Textf("%.0f µL", preset).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(col), s.FontFeatures("tnum"))
						})
						// TODO(mygo 1.0): this handler changes *pipetteUL, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						b.OnClick(func() {
							*pipetteUL = preset
						})
					}
				})
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("注：直接复用 labsticker BioArt SVG 图层资产；液面高度随参数实时变化，非物理移液器校准模型。").
					Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			})
		}

		if mobile {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(renderContent)
		} else {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing24))).Children(renderContent)
		}
	})
}

// --- V0.2: Reactive PBS Dilution Simulator + ui/chart Curve ---

func renderAsterVizV02Dilution(tok theme.Tokens, mobile bool, stockX, stockML, totalML *float64, applied *bool, initX, initSML, initTML float64) {
	st := computeDilutionState(*stockX, *stockML, *totalML)
	fluidCol := labsticker.LiquidStockBlue.Mid

	// TODO(mygo 1.0): .Padding(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	card := ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing24)), s.Background(tok.Surface), s.Radius(float32(tok.PanelRadius)), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle), s.Gap(float32(tok.Spacing16)))
	card.Children(func() {
		// Top Preview vs Applied Safety Banner
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("V0.2 · PBS 配液模拟（Reactive C₁V₁ = C₂V₂）").Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
				stateMsg := "预览态 · 拖动仅实时模拟，未写回实验方案"
				stateCol := tok.TextMuted
				if *applied {
					stateMsg = "已确认写回计划方案（仍不影响已锁定的历史实测记录）"
					stateCol = tok.Success
				}
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(stateCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(stateMsg).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(stateCol))
			})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				rst := ui.ButtonBase().Key("av-rst").
					Style(s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Elevated)).Label("重置")
				rst.Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("重置").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				})
				// TODO(mygo 1.0): this handler changes *stockX, *stockML, *totalML, *applied, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				rst.OnClick(func() {
					*stockX = initX
					*stockML = initSML
					*totalML = initTML
					*applied = false
				})

				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				app := ui.ButtonBase().Key("av-apply").
					Style(s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Accent)).Label("应用到方案")
				app.Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.AccentText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("应用到方案").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.AccentText))
				})
				app.OnClick(func() {
					*applied = true
				})
			})
		})

		// Controls Strip: Stock Concentration + Sliders
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing12))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("母液浓度").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
			for _, sx := range []float64{5, 10, 20} {
				sx := sx
				act := math.Abs(*stockX-sx) < 0.1
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				b := ui.ButtonBase().Key(fmt.Sprintf("av-sx-%.0f", sx)).
					Style(s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius))).Label(fmt.Sprintf("%.0f×", sx))
				if act {
					// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					b.Background(labsticker.LiquidPBS.Mid.Alpha(0.14)).Border(1, labsticker.LiquidPBS.Mid.Alpha(0.45))
				} else {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					b.Background(tok.Elevated)
				}
				b.Children(func() {
					col := tok.TextMuted
					if act {
						col = labsticker.LiquidStockBlue.Mid
					}
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("%.0f×", sx).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(col), s.FontFeatures("tnum"))
				})
				b.OnClick(func() {
					*stockX = sx
					*applied = false
				})
			}
		})

		sliders := func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				renderNativeTrackSlider(tok, fluidCol, "av-sml", "母液取用量", "mL", stockML, 10, 250, 5)
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				renderNativeTrackSlider(tok, labsticker.LiquidPBS.Mid, "av-tml", "目标总体积", "mL", totalML, 100, 1000, 25)
			})
		}
		if mobile {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(sliders)
		} else {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing24))).Children(sliders)
		}

		// BioArt Layered Vector Scene: GL45 Stock Bottle -> Stream -> Media500 Working Bottle
		sceneH := float32(tok.Spacing48)*4 + float32(tok.Spacing24)
		// TODO(mygo 1.0): .Height(sceneH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		sceneBox := ui.Box().Key("av-v02-scene").Style(s.Width(s.Fill), s.Height(sceneH), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Canvas), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle))
		sceneBox.Draw(func(p *ui.Painter, r ui.Rect) {
			padTop := float32(tok.Spacing24)
			vH := r.H - padTop - float32(tok.Spacing8)
			vW := vH
			if vW > r.W*0.36 {
				vW = r.W * 0.36
			}
			stockR := ui.Rect{X: r.X + r.W*0.08, Y: r.Y + padTop, W: vW, H: vH}
			workR := ui.Rect{X: r.X + r.W*0.92 - vW, Y: r.Y + padTop, W: vW, H: vH}

			// 1. Mother Stock GL45 Bottle
			remFrac := float32(1.0 - (st.StockML/300.0)*0.65)
			if remFrac < 0.18 {
				remFrac = 0.18
			}
			labsticker.DrawDynamicVessel(p, stockR, labsticker.VesselReagentGL45, labsticker.DynamicLiquidOpts{
				FillFrac: remFrac,
				Palette:  labsticker.LiquidStockBlue,
			})
			p.Text(stockR.X+stockR.W*0.24, r.Y+float32(tok.Spacing8), fmt.Sprintf("母液 %.0f×", st.StockX), float32(tok.TextMeta), tok.TextMuted)

			// 2. Curved Aquatic Transfer Conduit using Path.Trim
			x0, y0 := stockR.X+stockR.W*0.62, stockR.Y+stockR.H*0.20
			x1, y1 := workR.X+workR.W*0.38, workR.Y+workR.H*0.20
			conduit := &ui.Path{}
			conduit.MoveTo(x0, y0).CubeTo(x0+r.W*0.12, y0-r.H*0.14, x1-r.W*0.12, y1-r.H*0.14, x1, y1)
			p.StrokePath(conduit, 2, tok.BorderSubtle)

			trimRatio := float32(st.StockML / 250.0)
			if trimRatio < 0.22 {
				trimRatio = 0.22
			}
			if trimRatio > 1.0 {
				trimRatio = 1.0
			}
			activeConduit := (&ui.Path{}).
				MoveTo(x0, y0).CubeTo(x0+r.W*0.12, y0-r.H*0.14, x1-r.W*0.12, y1-r.H*0.14, x1, y1).
				Trim(0, trimRatio)
			p.StrokePath(activeConduit, 3, labsticker.LiquidPBS.Mid)
			p.Text((x0+x1)*0.5-24, y0-16, fmt.Sprintf("→ %.0f mL", st.StockML), float32(tok.TextMeta), labsticker.LiquidStockBlue.Mid)

			// 3. Working Solution Square Media Bottle (two-tier stock + PBS solvent)
			labsticker.DrawDynamicVessel(p, workR, labsticker.VesselMediaBottle500, labsticker.DynamicLiquidOpts{
				FillFrac:     float32(st.TotalRatio),
				BaseTierFrac: float32(st.StockRatio),
				Palette:      labsticker.LiquidPBS,
				BasePalette:  labsticker.LiquidStockBlue,
			})
			p.Text(workR.X+workR.W*0.18, r.Y+float32(tok.Spacing8), fmt.Sprintf("工作液 (%.0f mL)", st.TotalML), float32(tok.TextMeta), tok.TextMuted)
		})
		// TODO(mygo 1.0): Dragged is gone: .OnPointer gets the moves of a press on the element (Kind ui.PointerMove, X and Y in its box) wherever the pointer goes; .Draggable(offset, ui.DraggableOptions{…}) moves it with a *ui.Signal[ui.Point]
		if _, dy, ok := sceneBox.Dragged(); ok {
			next := *totalML - float64(dy)*3.0
			if next < 100 {
				next = 100
			}
			if next > 1000 {
				next = 1000
			}
			*totalML = math.Round(next)
			*applied = false
		}

		// 3 Tabular KPI Metrics
		kpis := func() {
			makeKPI := func(lbl, val string, accent bool, badge string) {
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Padding(float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Canvas), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle), s.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(lbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						ui.Spacer()
						if badge != "" {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Success) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(badge).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.Success))
						}
					})
					col := tok.Text
					if accent {
						col = labsticker.LiquidStockBlue.Mid
					}
					// TODO(mygo 1.0): .FontSize(float32(tok.TextPage)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(val).Style(s.FontSize(float32(tok.TextPage)), s.FontWeight(s.Bold), s.TextColor(col), s.FontFeatures("tnum"))
				})
			}
			targetBadge := ""
			if st.IsTarget1X {
				targetBadge = "1.00× 达标"
			}
			makeKPI("母液用量", fmt.Sprintf("%.0f mL", st.StockML), false, "")
			makeKPI("补液体积", fmt.Sprintf("%.0f mL", st.SolventML), false, "")
			makeKPI("最终浓度", fmt.Sprintf("%.2f×", st.FinalX), true, targetBadge)
		}
		if mobile {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(kpis)
		} else {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(kpis)
		}

		// Native ui/chart Dilution Curve (matched aquatic blue palette)
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("实时稀释响应曲线（固定总体积 %.0f mL · 绿线为 1.00× 目标线）", st.TotalML).
				Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"))

			maxY := math.Max(3.0, math.Ceil(st.StockX*250.0/st.TotalML))
			xScale := chart.NewLinear(0, 250)
			yScale := chart.NewLinear(0, maxY)
			chartH := float32(tok.Spacing48)*3 + float32(tok.Spacing16)

			chart.Plot(chart.Axes{
				Left:   yScale.Ticks(4),
				Bottom: xScale.Ticks(5),
			}, func(area ui.Element) {
				xs := make([]float32, 26)
				ys := make([]float32, 26)
				lo := make([]float32, 26)
				for i := 0; i <= 25; i++ {
					vStock := float64(i * 10)
					cFinal := st.StockX * vStock / st.TotalML
					xs[i] = float32(vStock / 250.0)
					ys[i] = float32(cFinal / maxY)
					lo[i] = 0
				}
				area.Draw(func(p *ui.Painter, r ui.Rect) {
					p.FillPath(chart.Area(r, xs, lo, ys, chart.CurveLinear), labsticker.LiquidPBS.Mid.Alpha(0.18))
					p.StrokePath(chart.Line(r, xs, ys, chart.CurveLinear), 2, labsticker.LiquidStockBlue.Mid)
				})
				targetY := float32(1.0 / maxY)
				if targetY >= 0 && targetY <= 1 {
					chart.RuleY(targetY, 1).Background(tok.Success.Alpha(0.75))
				}
				curX := float32(st.StockML / 250.0)
				curY := float32(st.FinalX / maxY)
				if curX >= 0 && curX <= 1 && curY >= 0 && curY <= 1 {
					chart.Point(curX, curY, float32(tok.Spacing8)+float32(tok.Spacing4), float32(tok.Spacing8)+float32(tok.Spacing4)).
						Radius(float32(tok.PillRadius)).Background(labsticker.LiquidStockBlue.Mid).Border(2, tok.Surface)
				}
			}).Height(chartH).FillWidth()
		})

		// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("注：颜色深浅用于区分母液与稀释液构成，不代表实际溶液颜色。拖动液面或滑块即可观察实时联动。").
			Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
	})
}
