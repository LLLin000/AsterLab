package storybook

import (
	"fmt"
	"math"
	"os"
	"strconv"

	"github.com/LLLin000/AsterUI/icons/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/manuscript"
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

func renderNativeTrackSlider(tok theme.Tokens, fillCol s.Color, key, label, unit string, val *ui.Signal[float64], lo, hi, step float64) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text(label).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
			ui.Spacer()
			ui.Textf("%.0f %s", val, unit).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.FontFeatures("tnum"))
		})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			decBtn := ui.ButtonBase().Key(key+"-dec").
				Style(s.Padding(0, float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle)).Label("-")
			decBtn.Children(func() {
				ui.Text("−").Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
			})
			decBtn.OnClick(func() {
				next := val.Peek() - step
				if next < lo {
					next = lo
				}
				val.Set(next)
			})

			track := ui.Box().Key(key+"-trk").Style(s.Grow(1), s.MinWidth(0), s.Height(float32(tok.Spacing24)))
			track.Draw(func(p *ui.Painter, r ui.Rect) {
				frac := float32((val.Peek() - lo) / (hi - lo))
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
			ui.Effect(func() {
				val.Get()
				track.Repaint()
			})
			var dragging bool
			var lastX float32
			track.OnPointer(func(ev ui.PointerEvent) {
				switch ev.Kind {
				case ui.PointerPress:
					if ev.Button == 0 {
						dragging = true
						lastX = ev.X
					}
				case ui.PointerMove:
					if !dragging {
						return
					}
					dx := ev.X - lastX
					lastX = ev.X
					b := track.LayoutBounds()
					if b.W > 0 {
						delta := float64(dx/b.W) * (hi - lo)
						next := val.Peek() + delta
						if next < lo {
							next = lo
						}
						if next > hi {
							next = hi
						}
						val.Set(math.Round(next))
					}
				case ui.PointerRelease, ui.PointerCancel:
					dragging = false
				}
			})

			incBtn := ui.ButtonBase().Key(key+"-inc").
				Style(s.Padding(0, float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle)).Label("+")
			incBtn.Children(func() {
				ui.Text("+").Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
			})
			incBtn.OnClick(func() {
				next := val.Peek() + step
				if next > hi {
					next = hi
				}
				val.Set(next)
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
		Render: func(c *ui.Context, tok theme.Tokens) {
			initPipette := parseEnvFloat("ASTERLAB_ASTERVIZ_PIPETTE_UL", 65)
			initStockX := parseEnvFloat("ASTERLAB_ASTERVIZ_STOCK_X", 10)
			initStockML := parseEnvFloat("ASTERLAB_ASTERVIZ_STOCK_ML", 80)
			initTotalML := parseEnvFloat("ASTERLAB_ASTERVIZ_TOTAL_ML", 500)

			pipetteUL := ui.NewSignal(initPipette)
			vesselKind := ui.NewSignal(labsticker.VesselFalcon15)
			stockX := ui.NewSignal(initStockX)
			stockML := ui.NewSignal(initStockML)
			totalML := ui.NewSignal(initTotalML)
			applied := ui.NewSignal(false)
			msState := buildStorybookManuscriptState()

			winSize := c.Size()
			isMobileFn := func() bool {
				vw := winSize.Get().Width
				return vw > 0 && vw < 680
			}

			maxW := float32(tok.Spacing48) * 20 // 960px
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center)).Children(func() {
				ui.DynamicOn(isMobileFn, func(mobile bool) {
					var rootCol ui.Element
					if mobile {
						rootCol = ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing16)))
					} else {
						rootCol = ui.Column().Style(s.Width(s.Fill), s.MaxWidth(maxW), s.Gap(float32(tok.Spacing24)))
					}
					rootCol.Children(func() {
						renderAsterVizV01Pipette(tok, mobile, pipetteUL, vesselKind)
						renderAsterVizV02Dilution(tok, mobile, stockX, stockML, totalML, applied, initStockX, initStockML, initTotalML)
						renderAsterVizNativeChartShowcase(tok, mobile)
						renderAsterVizDiffViewShowcase(tok, mobile)
						renderAsterVizMarkdownStreamShowcase(tok, mobile)
						renderAsterVizManuscriptProductionShowcase(tok, mobile, msState)
					})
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

func renderAsterVizV01Pipette(tok theme.Tokens, mobile bool, pipetteUL *ui.Signal[float64], vesselKind *ui.Signal[labsticker.VesselID]) {
	fluidCol := labsticker.LiquidPBS.Mid
	activeBtnStyle := s.Of(s.Background(labsticker.LiquidPBS.Mid.Alpha(0.14)), s.BorderWidth(1), s.BorderColor(labsticker.LiquidPBS.Mid.Alpha(0.45)))
	idleBtnStyle := s.Background(tok.Elevated)

	card := ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing24)), s.Background(tok.Surface), s.Radius(float32(tok.PanelRadius)), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle), s.Gap(float32(tok.Spacing16)))
	card.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text("V0.1 · BioArt 分层移液器与动态容器").Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
				ui.Text("既有 labsticker SVG 拆解为玻璃底壳 + ClipPath 实时液面 + 玻璃高光前景；可上下拖动右侧容器液面").
					Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			})
			ui.Box().Style(s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)), s.Radius(float32(tok.PillRadius)), s.Background(labsticker.LiquidPBS.Mid.Alpha(0.14)), s.BorderWidth(1), s.BorderColor(labsticker.LiquidPBS.Mid.Alpha(0.35))).Children(func() {
				ui.Textf("%.0f µL", pipetteUL).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(labsticker.LiquidStockBlue.Mid), s.FontFeatures("tnum"))
			})
		})

		renderContent := func() {
			canvasW := float32(tok.Spacing48) * 6
			if mobile {
				canvasW = float32(tok.Spacing48) * 5
			}
			canvasH := float32(tok.Spacing48) * 4

			sceneRow := ui.Row().Style(s.Width(canvasW), s.Height(canvasH), s.Padding(float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Canvas), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle), s.Align(s.Center), s.Justify(s.SpaceEvenly), s.Gap(float32(tok.Spacing8)))
			sceneRow.Children(func() {
				// BioArt Layered P100 Pipette
				pipEl := ui.Box().Key("av-pip-draw").Style(s.Width(float32(tok.Spacing48)*2+float32(tok.Spacing24)), s.Height(canvasH-float32(tok.Spacing16)))
				pipEl.Draw(func(p *ui.Painter, r ui.Rect) {
					frac := float32((pipetteUL.Peek() - 10) / 90.0)
					labsticker.DrawDynamicPipette(p, r, frac, labsticker.LiquidPBS)
				})
				ui.Effect(func() {
					pipetteUL.Get()
					pipEl.Repaint()
				})

				// BioArt Layered Vessel (Falcon / GL45 / Erlenmeyer) with HitTest
				tubeEl := ui.Box().Key("av-tube-draw").Style(s.Width(float32(tok.Spacing48)*2+float32(tok.Spacing24)), s.Height(canvasH-float32(tok.Spacing16)))
				tubeEl.HitTest(func(x, y float32, r ui.Rect) bool {
					return labsticker.VesselHitTest(vesselKind.Peek(), x, y, r)
				})
				tubeEl.Draw(func(p *ui.Painter, r ui.Rect) {
					frac := float32(pipetteUL.Peek() / 100.0)
					labsticker.DrawDynamicVessel(p, r, vesselKind.Peek(), labsticker.DynamicLiquidOpts{
						FillFrac: frac,
						Palette:  labsticker.LiquidPBS,
					})
				})
				ui.Effect(func() {
					pipetteUL.Get()
					vesselKind.Get()
					tubeEl.Repaint()
				})
				var tubeDragging bool
				var tubeLastY float32
				tubeEl.OnPointer(func(ev ui.PointerEvent) {
					switch ev.Kind {
					case ui.PointerPress:
						if ev.Button == 0 {
							tubeDragging = true
							tubeLastY = ev.Y
						}
					case ui.PointerMove:
						if !tubeDragging {
							return
						}
						dy := ev.Y - tubeLastY
						tubeLastY = ev.Y
						next := pipetteUL.Peek() - float64(dy)*0.8
						if next < 10 {
							next = 10
						}
						if next > 100 {
							next = 100
						}
						pipetteUL.Set(math.Round(next))
					case ui.PointerRelease, ui.PointerCancel:
						tubeDragging = false
					}
				})
			})

			// Right: Vessel Switcher + Native Slider + Presets
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(float32(tok.Spacing12))).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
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
						vb := ui.ButtonBase().Key("av-vk:"+string(opt.id)).
							Style(s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.Dynamic(func() s.Attr {
								if vesselKind.Get() == opt.id {
									return activeBtnStyle
								}
								return idleBtnStyle
							})).Label(opt.lbl)
						vb.Children(func() {
							ui.Text(opt.lbl).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(func() s.Color {
								if vesselKind.Get() == opt.id {
									return labsticker.LiquidStockBlue.Mid
								}
								return tok.TextMuted
							}))
						})
						vb.OnClick(func() {
							vesselKind.Set(opt.id)
						})
					}
				})

				renderNativeTrackSlider(tok, fluidCol, "av-v01", "移液体积", "µL", pipetteUL, 10, 100, 5)

				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(func() {
					for _, preset := range []float64{20, 65, 100} {
						preset := preset
						b := ui.ButtonBase().Key(fmt.Sprintf("av-pre-%.0f", preset)).
							Style(s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Dynamic(func() s.Attr {
								if math.Abs(pipetteUL.Get()-preset) < 0.5 {
									return activeBtnStyle
								}
								return idleBtnStyle
							})).Label(fmt.Sprintf("%.0f µL", preset))
						b.Children(func() {
							ui.Textf("%.0f µL", preset).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(func() s.Color {
								if math.Abs(pipetteUL.Get()-preset) < 0.5 {
									return labsticker.LiquidStockBlue.Mid
								}
								return tok.TextMuted
							}), s.FontFeatures("tnum"))
						})
						b.OnClick(func() {
							pipetteUL.Set(preset)
						})
					}
				})
				ui.Text("注：直接复用 labsticker BioArt SVG 图层资产；液面高度随参数实时变化，非物理移液器校准模型。").
					Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			})
		}

		if mobile {
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(renderContent)
		} else {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing24))).Children(renderContent)
		}
	})
}

// --- V0.2: Reactive PBS Dilution Simulator + ui/chart Curve ---

func renderAsterVizV02Dilution(tok theme.Tokens, mobile bool, stockX, stockML, totalML *ui.Signal[float64], applied *ui.Signal[bool], initX, initSML, initTML float64) {
	fluidCol := labsticker.LiquidStockBlue.Mid
	activeBtnStyle := s.Of(s.Background(labsticker.LiquidPBS.Mid.Alpha(0.14)), s.BorderWidth(1), s.BorderColor(labsticker.LiquidPBS.Mid.Alpha(0.45)))
	idleBtnStyle := s.Background(tok.Elevated)
	curState := func() astervizDilutionState {
		return computeDilutionState(stockX.Get(), stockML.Get(), totalML.Get())
	}

	card := ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing24)), s.Background(tok.Surface), s.Radius(float32(tok.PanelRadius)), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle), s.Gap(float32(tok.Spacing16)))
	card.Children(func() {
		// Top Preview vs Applied Safety Banner
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text("V0.2 · PBS 配液模拟（Reactive C₁V₁ = C₂V₂）").Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
				ui.Text(func() string {
					if applied.Get() {
						return "已确认写回计划方案（仍不影响已锁定的历史实测记录）"
					}
					return "预览态 · 拖动仅实时模拟，未写回实验方案"
				}).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(func() s.Color {
					if applied.Get() {
						return tok.Success
					}
					return tok.TextMuted
				}))
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				rst := ui.ButtonBase().Key("av-rst").
					Style(s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Elevated)).Label("重置")
				rst.Children(func() {
					ui.Text("重置").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				})
				rst.OnClick(func() {
					stockX.Set(initX)
					stockML.Set(initSML)
					totalML.Set(initTML)
					applied.Set(false)
				})

				app := ui.ButtonBase().Key("av-apply").
					Style(s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Accent)).Label("应用到方案")
				app.Children(func() {
					ui.Text("应用到方案").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.AccentText))
				})
				app.OnClick(func() {
					applied.Set(true)
				})
			})
		})

		// Controls Strip: Stock Concentration + Sliders
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing12))).Children(func() {
			ui.Text("母液浓度").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
			for _, sx := range []float64{5, 10, 20} {
				sx := sx
				b := ui.ButtonBase().Key(fmt.Sprintf("av-sx-%.0f", sx)).
					Style(s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Dynamic(func() s.Attr {
						if math.Abs(stockX.Get()-sx) < 0.1 {
							return activeBtnStyle
						}
						return idleBtnStyle
					})).Label(fmt.Sprintf("%.0f×", sx))
				b.Children(func() {
					ui.Textf("%.0f×", sx).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(func() s.Color {
						if math.Abs(stockX.Get()-sx) < 0.1 {
							return labsticker.LiquidStockBlue.Mid
						}
						return tok.TextMuted
					}), s.FontFeatures("tnum"))
				})
				b.OnClick(func() {
					stockX.Set(sx)
					applied.Set(false)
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
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(sliders)
		} else {
			ui.Row().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing24))).Children(sliders)
		}

		// BioArt Layered Vector Scene: GL45 Stock Bottle -> Stream -> Media500 Working Bottle
		sceneH := float32(tok.Spacing48)*4 + float32(tok.Spacing24)
		sceneBox := ui.Box().Key("av-v02-scene").Style(s.Width(s.Fill), s.Height(sceneH), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Canvas), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle))
		sceneBox.Draw(func(p *ui.Painter, r ui.Rect) {
			st := curState()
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
			p.Text(p.ShapeText(fmt.Sprintf("母液 %.0f×", st.StockX), s.FontSize(float32(tok.TextMeta)), 0), stockR.X+stockR.W*0.24, r.Y+float32(tok.Spacing8), tok.TextMuted)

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
			p.Text(p.ShapeText(fmt.Sprintf("→ %.0f mL", st.StockML), s.FontSize(float32(tok.TextMeta)), 0), (x0+x1)*0.5-24, y0-16, labsticker.LiquidStockBlue.Mid)

			// 3. Working Solution Square Media Bottle (two-tier stock + PBS solvent)
			labsticker.DrawDynamicVessel(p, workR, labsticker.VesselMediaBottle500, labsticker.DynamicLiquidOpts{
				FillFrac:     float32(st.TotalRatio),
				BaseTierFrac: float32(st.StockRatio),
				Palette:      labsticker.LiquidPBS,
				BasePalette:  labsticker.LiquidStockBlue,
			})
			p.Text(p.ShapeText(fmt.Sprintf("工作液 (%.0f mL)", st.TotalML), s.FontSize(float32(tok.TextMeta)), 0), workR.X+workR.W*0.18, r.Y+float32(tok.Spacing8), tok.TextMuted)
		})
		ui.Effect(func() {
			stockX.Get()
			stockML.Get()
			totalML.Get()
			sceneBox.Repaint()
		})
		var sceneDragging bool
		var sceneLastY float32
		sceneBox.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button == 0 {
					sceneDragging = true
					sceneLastY = ev.Y
				}
			case ui.PointerMove:
				if !sceneDragging {
					return
				}
				dy := ev.Y - sceneLastY
				sceneLastY = ev.Y
				next := totalML.Peek() - float64(dy)*3.0
				if next < 100 {
					next = 100
				}
				if next > 1000 {
					next = 1000
				}
				totalML.Set(math.Round(next))
				applied.Set(false)
			case ui.PointerRelease, ui.PointerCancel:
				sceneDragging = false
			}
		})

		// 3 Tabular KPI Metrics
		kpis := func() {
			makeKPI := func(lbl string, valFn func() string, accent bool, badgeFn func() string) {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Padding(float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Canvas), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle), s.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
						ui.Text(lbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						ui.Spacer()
						if badgeFn != nil {
							ui.Show(func() bool { return badgeFn() != "" }, func() {
								ui.Text(badgeFn).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.Success))
							})
						}
					})
					col := tok.Text
					if accent {
						col = labsticker.LiquidStockBlue.Mid
					}
					ui.Text(valFn).Style(s.FontSize(float32(tok.TextPage)), s.FontWeight(s.Bold), s.TextColor(col), s.FontFeatures("tnum"))
				})
			}
			makeKPI("母液用量", func() string { return fmt.Sprintf("%.0f mL", curState().StockML) }, false, nil)
			makeKPI("补液体积", func() string { return fmt.Sprintf("%.0f mL", curState().SolventML) }, false, nil)
			makeKPI("最终浓度", func() string { return fmt.Sprintf("%.2f×", curState().FinalX) }, true, func() string {
				if curState().IsTarget1X {
					return "1.00× 达标"
				}
				return ""
			})
		}
		if mobile {
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(kpis)
		} else {
			ui.Row().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(kpis)
		}

		// Native ui/chart Dilution Curve (matched aquatic blue palette)
		ui.Dynamic(func() {
			st := curState()
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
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
						chart.RuleY(targetY, 1).Style(s.Background(tok.Success.Alpha(0.75)))
					}
					curX := float32(st.StockML / 250.0)
					curY := float32(st.FinalX / maxY)
					if curX >= 0 && curX <= 1 && curY >= 0 && curY <= 1 {
						chart.Point(curX, curY, float32(tok.Spacing8)+float32(tok.Spacing4), float32(tok.Spacing8)+float32(tok.Spacing4)).
							Style(s.Radius(float32(tok.PillRadius)), s.Background(labsticker.LiquidStockBlue.Mid), s.BorderWidth(2), s.BorderColor(tok.Surface))
					}
				}).Style(s.Height(chartH), s.Width(s.Fill))
			})
		})

		ui.Text("注：颜色深浅用于区分母液与稀释液构成，不代表实际溶液颜色。拖动液面或滑块即可观察实时联动。").
			Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
	})
}

// --- V0.3: MyGo 1.0 Native ui/chart 90/10 Paper Showcase (AV-08 / AV-09) ---

func renderAsterVizNativeChartShowcase(tok theme.Tokens, mobile bool) {
	card := ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing24)),
		s.Background(tok.Surface),
		s.Radius(float32(tok.PanelRadius)),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Gap(float32(tok.Spacing16)),
	)
	card.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text("V0.3 · MyGo 1.0 原生 ui/chart 90/10 科研图表（AV-08 / AV-09）").
					Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
				ui.Text("复用 chart.NewBand / NewLinear / Plot / Rect / CurveMonotone，零自建坐标轴与刻度取整").
					Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			})
			ui.Box().Style(
				s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
				s.Radius(float32(tok.PillRadius)),
				s.Background(tok.Elevated),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
			).Children(func() {
				ui.Text("ui/chart · 90/10 Paper").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
			})
		})

		chartH := float32(tok.Spacing48)*3 + float32(tok.Spacing24)

		renderDoseBar := func() {
			ui.Column().Style(
				s.Grow(1), s.MinWidth(0),
				s.Padding(float32(tok.Spacing16)),
				s.Background(tok.Canvas),
				s.Radius(tok.InnerPanelRadius(tok.Spacing8)),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
				s.Gap(float32(tok.Spacing8)),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
					ui.Text("AV-08 · CCK-8 细胞活力分组柱图").Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
					ui.Spacer()
					ui.Text("50% IC50 基准线").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Warning), s.FontFeatures("tnum"))
				})
				labels := []string{"Ctrl", "1 µM", "10 µM", "50 µM"}
				vals := []float64{100, 84, 48, 19}
				bandPadInner, bandPadOuter := float32(0.32), float32(0.16)
				x := chart.NewBand(labels...).Padding(bandPadInner, bandPadOuter)
				y := chart.NewLinear(0, 120).Nice(4)
				chart.Plot(chart.Axes{
					Left:   y.Ticks(4),
					Bottom: x.Ticks(),
					Gap:    float32(tok.Spacing8),
				}, func(area ui.Element) {
					area.Draw(func(p *ui.Painter, r ui.Rect) {
						for _, tk := range y.Ticks(4) {
							py := chart.Y(r, tk.At)
							p.Line(r.X, py, r.X+r.W, py, 1, tok.BorderSubtle)
						}
					})
					for i, v := range vals {
						col := labsticker.LiquidStockBlue.Mid
						if i == 0 {
							col = tok.TextMuted.Alpha(0.55)
						} else if i == 3 {
							col = tok.Accent
						}
						chart.Rect(x.Band(i), y.Span(0, v)).Style(
							s.Background(col),
							s.Radius(float32(tok.ControlRadius)),
						)
					}
					chart.RuleY(y.At(50), 1).Style(s.Background(tok.Warning.Alpha(0.85)))
				}).Style(s.Width(s.Fill), s.Height(chartH))
			})
		}

		renderTimeSeries := func() {
			ui.Column().Style(
				s.Grow(1), s.MinWidth(0),
				s.Padding(float32(tok.Spacing16)),
				s.Background(tok.Canvas),
				s.Radius(tok.InnerPanelRadius(tok.Spacing8)),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
				s.Gap(float32(tok.Spacing8)),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
					ui.Text("AV-09 · 72h 细胞汇合度时间轴").Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
					ui.Spacer()
					ui.Text("Vehicle vs Drug A").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				})
				x := chart.NewLinear(0, 72)
				y := chart.NewLinear(0, 100)
				hours := []float64{0, 12, 24, 36, 48, 60, 72}
				veh := []float64{18, 28, 44, 61, 76, 88, 94}
				drug := []float64{18, 24, 31, 35, 38, 40, 41}
				xs := make([]float32, len(hours))
				ysVeh := make([]float32, len(hours))
				ysDrug := make([]float32, len(hours))
				ysZero := make([]float32, len(hours))
				for i := range hours {
					xs[i] = x.At(hours[i])
					ysVeh[i] = y.At(veh[i])
					ysDrug[i] = y.At(drug[i])
				}
				chart.Plot(chart.Axes{
					Left:   y.Ticks(4),
					Bottom: x.Ticks(4),
					Gap:    float32(tok.Spacing8),
				}, func(area ui.Element) {
					area.Draw(func(p *ui.Painter, r ui.Rect) {
						for _, tk := range y.Ticks(4) {
							py := chart.Y(r, tk.At)
							p.Line(r.X, py, r.X+r.W, py, 1, tok.BorderSubtle)
						}
						p.StrokePath(chart.Line(r, xs, ysVeh, chart.CurveMonotone), 1.5, tok.TextMuted.Alpha(0.75))
						p.FillPath(chart.Area(r, xs, ysZero, ysDrug, chart.CurveMonotone), labsticker.LiquidPBS.Mid.Alpha(0.14))
						p.StrokePath(chart.Line(r, xs, ysDrug, chart.CurveMonotone), 2, labsticker.LiquidStockBlue.Mid)
					})
					ptSize := float32(tok.Spacing8)
					for i := range hours {
						chart.Point(xs[i], ysDrug[i], ptSize, ptSize).Style(
							s.Radius(float32(tok.PillRadius)),
							s.Background(labsticker.LiquidStockBlue.Mid),
							s.BorderWidth(1),
							s.BorderColor(tok.Surface),
						)
					}
				}).Style(s.Width(s.Fill), s.Height(chartH))
			})
		}

		if mobile {
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
				renderDoseBar()
				renderTimeSeries()
			})
		} else {
			ui.Row().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing16))).Children(func() {
				renderDoseBar()
				renderTimeSeries()
			})
		}
	})
}

// --- V0.4: MyGo 1.0 Native ui/editor.DiffView Protocol Version Diff Showcase ---

func renderAsterVizDiffViewShowcase(tok theme.Tokens, mobile bool) {
	oldYAML := "step_id: wash-and-incubate\nincubation_min: 30\ntemp_c: 37.0\nbuffer: PBS 1x\nnotes: standard protocol"
	newYAML := "step_id: wash-and-incubate\nincubation_min: 45\ntemp_c: 37.5\nwash_cycles: 3\nbuffer: PBS 1x\nnotes: extended incubation for primary Ab"

	layout := editor.DiffSplit
	if mobile {
		layout = editor.DiffUnified
	}
	diffState := &editor.DiffState{
		Old:          editor.NewBuffer(oldYAML),
		New:          editor.NewBuffer(newYAML),
		Layout:       layout,
		Inline:       editor.DiffInlineWordAlt,
		Indicators:   editor.DiffBars,
		ContextLines: 2,
		FitContent:   true,
		Wrap:         true,
		NoScrollbars: true,
	}

	card := ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing24)),
		s.Background(tok.Surface),
		s.Radius(float32(tok.PanelRadius)),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Gap(float32(tok.Spacing12)),
	)
	card.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text("V0.4 · MyGo 1.0 原生 ui/editor.DiffView（协议版本对比）").
					Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
				ui.Text("词级 DiffInlineWordAlt 高亮与 DiffBars 变更条，供实验笔记 / Protocol 修订审阅复用").
					Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			})
			ui.Box().Style(
				s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
				s.Radius(float32(tok.PillRadius)),
				s.Background(tok.Elevated),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
			).Children(func() {
				ui.Text("ui/editor.DiffView").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
			})
		})

		ui.Box().Style(
			s.Width(s.Fill),
			s.Radius(tok.InnerPanelRadius(tok.Spacing8)),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
			s.Background(tok.Canvas),
			s.Padding(float32(tok.Spacing8)),
			s.Overflow(styleClip),
		).Children(func() {
			editor.DiffView(diffState).Style(s.Width(s.Fill))
		})
	})
}

const styleClip = s.Clip

// --- V0.5: MyGo 1.0 Native ui/markdown.Stream Showcase (2manuscript / Agent) ---

func renderAsterVizMarkdownStreamShowcase(tok theme.Tokens, _ bool) {
	sampleMD := `### 实验结果摘要（Agent 流式解读）

在 **Drug A (10 µM)** 处理 48 小时后，细胞活力降至 ` + "`48%`" + `（` + "`IC50 ≈ 8.4 µM`" + `），显著低于对照组（100%）。

| 组别 | 48h 汇合度 | 统计显著性 |
|---|---|---|
| Vehicle | 76% | baseline |
| Drug A | 38% | p < 0.01 |

> [!NOTE]
> 本段落由 MyGo 原生 ` + "`markdown.Stream`" + ` 增量解析渲染，支持 GFM 表格、公式与 Alerts。`

	streamDone := ui.NewSignal(true)
	mdTheme := &markdown.Theme{
		FontSize:            float32(tok.TextBody),
		Text:                tok.Text,
		Muted:               tok.TextMuted,
		Strong:              tok.Text,
		CodeBackground:      tok.Elevated,
		CodeBlockBackground: tok.Elevated,
		CodeBlockBorder:     tok.BorderSubtle,
		CodeBlockRadius:     float32(tok.ControlRadius),
		TableBorder:         tok.BorderSubtle,
		TableHeader:         tok.Elevated,
		Rule:                tok.BorderSubtle,
		QuoteBar:            tok.Accent,
	}

	card := ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing24)),
		s.Background(tok.Surface),
		s.Radius(float32(tok.PanelRadius)),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Gap(float32(tok.Spacing12)),
	)
	card.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text("V0.5 · MyGo 1.0 原生 ui/markdown.Stream（Agent / 2manuscript）").
					Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
				ui.Text("增量尾部解析、跨块选区与 90/10 纸面排版主题，供 Agent 流式对话与论文草稿复用").
					Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			})
			ui.Box().Style(
				s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
				s.Radius(float32(tok.PillRadius)),
				s.Background(tok.Elevated),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
			).Children(func() {
				ui.Text("ui/markdown.Stream").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
			})
		})

		ui.Box().Style(
			s.Width(s.Fill),
			s.Padding(float32(tok.Spacing16)),
			s.Radius(tok.InnerPanelRadius(tok.Spacing8)),
			s.Background(tok.Canvas),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
		).Children(func() {
			markdown.Stream(sampleMD, streamDone, &markdown.Options{
				Theme: mdTheme,
			})
		})
	})
}

// --- V0.6: Production manuscript.View(st) Showcase on Real .md (SEH-07 / R08) ---

const storybookManuscriptFixture = `---
id: sb-huvec-manuscript
project: huvec
title: HUVEC 水凝胶体外成管测定
subtitle: 真实 .md 生产态 Manuscript 渲染（SEH-07）
---

# HUVEC 水凝胶体外成管测定

` + "```asterlab" + `
kind: group_table
id: gt-sb-huvec
schema: 1
title: 实验分组
rows:
  - id: g3
    name: 3% GelMA
    role: control
    condition: 低刚度基质
    technical_repeats: 4
  - id: g5
    name: 5% GelMA
    role: treatment
    condition: 中刚度基质
    technical_repeats: 4
  - id: g7
    name: 7% GelMA
    role: treatment
    condition: 高刚度基质
    technical_repeats: 4
` + "```" + `

` + "```asterlab" + `
kind: plate
id: plate-sb-huvec
schema: 1
title: 12 孔铺胶板
format: 12
topology: plate
rows: 3
columns: 4
groups:
  g3: [A1, A2, A3, A4]
  g5: [B1, B2, B3, B4]
  g7: [C1, C2, C3, C4]
` + "```" + `

<step day="0" duration="30m" mode="hands_on">
### 1. VEGF 因子稀释与铺胶混液

- [ ] 配制 50 ng/mL VEGF 工作液并按每孔 500 µL 铺胶
</step>

` + "```asterlab" + `
kind: calculator
id: blk-sb-vegf-dil
schema: 1
title: VEGF 因子稀释（100 µg/mL → 50 ng/mL）
mode: dilution
stock: {value: 100, unit: ug/mL}
target: {value: 50, unit: ng/mL}
final_volume: {value: 8, unit: mL}
` + "```" + `
`

func buildStorybookManuscriptState() *manuscript.State {
	doc, err := asterdoc.Parse(storybookManuscriptFixture)
	if err != nil {
		return nil
	}
	return manuscript.NewState(doc, nil)
}

func renderAsterVizManuscriptProductionShowcase(tok theme.Tokens, _ bool, st *manuscript.State) {
	if st == nil {
		return
	}
	card := ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing24)),
		s.Background(tok.Surface),
		s.Radius(float32(tok.PanelRadius)),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Gap(float32(tok.Spacing12)),
	)
	card.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text("V0.6 · 生产态 manuscript.View(st) 实测画廊（SEH-07 / R08）").
					Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
				ui.Text("直接消费真实 .md 解析结果与 asterdoc.BuildCalcProjectionData，零独立 Demo 模型").
					Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			})
			ui.Box().Style(
				s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
				s.Radius(float32(tok.PillRadius)),
				s.Background(tok.Elevated),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
			).Children(func() {
				ui.Text("manuscript.View").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
			})
		})

		ui.Box().Style(
			s.Width(s.Fill),
			s.Height(float32(tok.Spacing48)*14),
			s.Radius(tok.InnerPanelRadius(tok.Spacing8)),
			s.Background(tok.Canvas),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
		).Children(func() {
			manuscript.View(st)
		})
	})
}
