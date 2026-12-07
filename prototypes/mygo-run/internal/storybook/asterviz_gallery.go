package storybook

import (
	"fmt"
	"math"
	"os"
	"strconv"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	"github.com/oneo-me/onevra/source/icons/lucide"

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

func renderNativeTrackSlider(c *ui.Context, tok theme.Tokens, fillCol ui.Color, key, label, unit string, val *float64, lo, hi, step float64) {
	ui.Column(c).FillWidth().Gap(float32(tok.Spacing4)).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted)
			ui.Spacer(c)
			ui.Text(c, fmt.Sprintf("%.0f %s", *val, unit)).FontSize(float32(tok.TextData)).Bold().TextColor(tok.Text).FontFeatures("tnum")
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
			decBtn := ui.ButtonBase(c.Key(key+"-dec")).
				Padding(0, float32(tok.Spacing8)).Radius(float32(tok.ControlRadius)).
				Background(tok.Elevated).Border(1, tok.BorderSubtle).Label("-")
			decBtn.Children(func() {
				ui.Text(c, "−").FontSize(float32(tok.TextData)).Bold().TextColor(tok.TextMuted)
			})
			if decBtn.Clicked() {
				next := *val - step
				if next < lo {
					next = lo
				}
				*val = next
			}

			track := ui.Box(c.Key(key+"-trk")).Grow(1).MinWidth(0).Height(float32(tok.Spacing24))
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
				p.Stroke(thumbRect, fillCol, thumbR, 2)
			})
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

			incBtn := ui.ButtonBase(c.Key(key+"-inc")).
				Padding(0, float32(tok.Spacing8)).Radius(float32(tok.ControlRadius)).
				Background(tok.Elevated).Border(1, tok.BorderSubtle).Label("+")
			incBtn.Children(func() {
				ui.Text(c, "+").FontSize(float32(tok.TextData)).Bold().TextColor(tok.TextMuted)
			})
			if incBtn.Clicked() {
				next := *val + step
				if next > hi {
					next = hi
				}
				*val = next
			}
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

			pipetteUL := ui.Local(c.Root(), "av-pipette-ul", func() float64 { return initPipette })
			vesselKind := ui.Local(c.Root(), "av-vessel-kind", func() labsticker.VesselID { return labsticker.VesselFalcon15 })
			stockX := ui.Local(c.Root(), "av-stock-x", func() float64 { return initStockX })
			stockML := ui.Local(c.Root(), "av-stock-ml", func() float64 { return initStockML })
			totalML := ui.Local(c.Root(), "av-total-ml", func() float64 { return initTotalML })
			applied := ui.Local(c.Root(), "av-applied", func() bool { return false })

			vw, _ := c.Size()
			mobile := vw > 0 && vw < 680

			maxW := float32(tok.Spacing48) * 20 // 960px
			ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
				var rootCol ui.Element
				if mobile {
					rootCol = ui.Column(c).FillWidth().Gap(float32(tok.Spacing16))
				} else {
					rootCol = ui.Column(c).FillWidth().MaxWidth(maxW).Gap(float32(tok.Spacing24))
				}
				rootCol.Children(func() {
					renderAsterVizV01Pipette(c, tok, mobile, pipetteUL, vesselKind)
					renderAsterVizV02Dilution(c, tok, mobile, stockX, stockML, totalML, applied, initStockX, initStockML, initTotalML)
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

func renderAsterVizV01Pipette(c *ui.Context, tok theme.Tokens, mobile bool, pipetteUL *float64, vesselKind *labsticker.VesselID) {
	fluidCol := labsticker.LiquidPBS.Mid

	card := ui.Column(c).FillWidth().Padding(float32(tok.Spacing24)).
		Background(tok.Surface).Radius(float32(tok.PanelRadius)).Border(1, tok.BorderSubtle).
		Gap(float32(tok.Spacing16))
	card.Children(func() {
		ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				ui.Text(c, "V0.1 · BioArt 分层移液器与动态容器").FontSize(float32(tok.TextSection)).Bold().TextColor(tok.Text)
				ui.Text(c, "既有 labsticker SVG 拆解为玻璃底壳 + ClipPath 实时液面 + 玻璃高光前景；可上下拖动右侧容器液面").
					FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
			})
			ui.Box(c).Padding(float32(tok.Spacing4), float32(tok.Spacing12)).
				Radius(float32(tok.PillRadius)).Background(labsticker.LiquidPBS.Mid.Alpha(0.14)).
				Border(1, labsticker.LiquidPBS.Mid.Alpha(0.35)).Children(func() {
				ui.Text(c, fmt.Sprintf("%.0f µL", *pipetteUL)).FontSize(float32(tok.TextBody)).Bold().
					TextColor(labsticker.LiquidStockBlue.Mid).FontFeatures("tnum")
			})
		})

		renderContent := func() {
			canvasW := float32(tok.Spacing48) * 6
			if mobile {
				canvasW = float32(tok.Spacing48) * 5
			}
			canvasH := float32(tok.Spacing48) * 4

			sceneRow := ui.Row(c).Width(canvasW).Height(canvasH).
				Padding(float32(tok.Spacing8)).Radius(float32(tok.ControlRadius)).
				Background(tok.Canvas).Border(1, tok.BorderSubtle).
				AlignItems(ui.Center).Justify(ui.SpaceEvenly).Gap(float32(tok.Spacing8))
			sceneRow.Children(func() {
				// BioArt Layered P100 Pipette
				pipEl := ui.Box(c.Key("av-pip-draw")).Width(float32(tok.Spacing48)*2 + float32(tok.Spacing24)).
					Height(canvasH - float32(tok.Spacing16))
				pipEl.Draw(func(p *ui.Painter, r ui.Rect) {
					frac := float32((*pipetteUL - 10) / 90.0)
					labsticker.DrawDynamicPipette(p, r, frac, labsticker.LiquidPBS)
				})

				// BioArt Layered Vessel (Falcon / GL45 / Erlenmeyer) with HitTest
				tubeEl := ui.Box(c.Key("av-tube-draw")).Width(float32(tok.Spacing48)*2 + float32(tok.Spacing24)).
					Height(canvasH - float32(tok.Spacing16))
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
			ui.Column(c).Grow(1).MinWidth(0).Gap(float32(tok.Spacing12)).Children(func() {
				ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
					ui.Text(c, "容器部件").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted)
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
						vb := ui.ButtonBase(c.Key("av-vk:"+string(opt.id))).
							Padding(float32(tok.Spacing4), float32(tok.Spacing8)).
							Radius(float32(tok.ControlRadius)).Label(opt.lbl)
						if act {
							vb.Background(labsticker.LiquidPBS.Mid.Alpha(0.14)).Border(1, labsticker.LiquidPBS.Mid.Alpha(0.45))
						} else {
							vb.Background(tok.Elevated)
						}
						vb.Children(func() {
							col := tok.TextMuted
							if act {
								col = labsticker.LiquidStockBlue.Mid
							}
							ui.Text(c, opt.lbl).FontSize(float32(tok.TextMeta)).Bold().TextColor(col)
						})
						if vb.Clicked() {
							*vesselKind = opt.id
						}
					}
				})

				renderNativeTrackSlider(c, tok, fluidCol, "av-v01", "移液体积", "µL", pipetteUL, 10, 100, 5)

				ui.Row(c).FillWidth().Wrap().Gap(float32(tok.Spacing8)).Children(func() {
					for _, preset := range []float64{20, 65, 100} {
						preset := preset
						act := math.Abs(*pipetteUL-preset) < 0.5
						b := ui.ButtonBase(c.Key(fmt.Sprintf("av-pre-%.0f", preset))).
							Padding(float32(tok.Spacing4), float32(tok.Spacing12)).
							Radius(float32(tok.ControlRadius)).Label(fmt.Sprintf("%.0f µL", preset))
						if act {
							b.Background(labsticker.LiquidPBS.Mid.Alpha(0.14)).Border(1, labsticker.LiquidPBS.Mid.Alpha(0.45))
						} else {
							b.Background(tok.Elevated)
						}
						b.Children(func() {
							col := tok.TextMuted
							if act {
								col = labsticker.LiquidStockBlue.Mid
							}
							ui.Text(c, fmt.Sprintf("%.0f µL", preset)).FontSize(float32(tok.TextMeta)).Bold().TextColor(col).FontFeatures("tnum")
						})
						if b.Clicked() {
							*pipetteUL = preset
						}
					}
				})
				ui.Text(c, "注：直接复用 labsticker BioArt SVG 图层资产；液面高度随参数实时变化，非物理移液器校准模型。").
					FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
			})
		}

		if mobile {
			ui.Column(c).FillWidth().Gap(float32(tok.Spacing12)).Children(renderContent)
		} else {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(float32(tok.Spacing24)).Children(renderContent)
		}
	})
}

// --- V0.2: Reactive PBS Dilution Simulator + ui/chart Curve ---

func renderAsterVizV02Dilution(c *ui.Context, tok theme.Tokens, mobile bool, stockX, stockML, totalML *float64, applied *bool, initX, initSML, initTML float64) {
	st := computeDilutionState(*stockX, *stockML, *totalML)
	fluidCol := labsticker.LiquidStockBlue.Mid

	card := ui.Column(c).FillWidth().Padding(float32(tok.Spacing24)).
		Background(tok.Surface).Radius(float32(tok.PanelRadius)).Border(1, tok.BorderSubtle).
		Gap(float32(tok.Spacing16))
	card.Children(func() {
		// Top Preview vs Applied Safety Banner
		ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				ui.Text(c, "V0.2 · PBS 配液模拟（Reactive C₁V₁ = C₂V₂）").FontSize(float32(tok.TextSection)).Bold().TextColor(tok.Text)
				stateMsg := "预览态 · 拖动仅实时模拟，未写回实验方案"
				stateCol := tok.TextMuted
				if *applied {
					stateMsg = "已确认写回计划方案（仍不影响已锁定的历史实测记录）"
					stateCol = tok.Success
				}
				ui.Text(c, stateMsg).FontSize(float32(tok.TextMeta)).TextColor(stateCol)
			})
			ui.Row(c).AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
				rst := ui.ButtonBase(c.Key("av-rst")).
					Padding(float32(tok.Spacing4), float32(tok.Spacing12)).
					Radius(float32(tok.ControlRadius)).Background(tok.Elevated).Label("重置")
				rst.Children(func() {
					ui.Text(c, "重置").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
				})
				if rst.Clicked() {
					*stockX = initX
					*stockML = initSML
					*totalML = initTML
					*applied = false
				}

				app := ui.ButtonBase(c.Key("av-apply")).
					Padding(float32(tok.Spacing4), float32(tok.Spacing12)).
					Radius(float32(tok.ControlRadius)).Background(tok.Accent).Label("应用到方案")
				app.Children(func() {
					ui.Text(c, "应用到方案").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.AccentText)
				})
				if app.Clicked() {
					*applied = true
				}
			})
		})

		// Controls Strip: Stock Concentration + Sliders
		ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(float32(tok.Spacing12)).Children(func() {
			ui.Text(c, "母液浓度").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted)
			for _, sx := range []float64{5, 10, 20} {
				sx := sx
				act := math.Abs(*stockX-sx) < 0.1
				b := ui.ButtonBase(c.Key(fmt.Sprintf("av-sx-%.0f", sx))).
					Padding(float32(tok.Spacing4), float32(tok.Spacing12)).
					Radius(float32(tok.ControlRadius)).Label(fmt.Sprintf("%.0f×", sx))
				if act {
					b.Background(labsticker.LiquidPBS.Mid.Alpha(0.14)).Border(1, labsticker.LiquidPBS.Mid.Alpha(0.45))
				} else {
					b.Background(tok.Elevated)
				}
				b.Children(func() {
					col := tok.TextMuted
					if act {
						col = labsticker.LiquidStockBlue.Mid
					}
					ui.Text(c, fmt.Sprintf("%.0f×", sx)).FontSize(float32(tok.TextMeta)).Bold().TextColor(col).FontFeatures("tnum")
				})
				if b.Clicked() {
					*stockX = sx
					*applied = false
				}
			}
		})

		sliders := func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				renderNativeTrackSlider(c, tok, fluidCol, "av-sml", "母液取用量", "mL", stockML, 10, 250, 5)
			})
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				renderNativeTrackSlider(c, tok, labsticker.LiquidPBS.Mid, "av-tml", "目标总体积", "mL", totalML, 100, 1000, 25)
			})
		}
		if mobile {
			ui.Column(c).FillWidth().Gap(float32(tok.Spacing12)).Children(sliders)
		} else {
			ui.Row(c).FillWidth().Gap(float32(tok.Spacing24)).Children(sliders)
		}

		// BioArt Layered Vector Scene: GL45 Stock Bottle -> Stream -> Media500 Working Bottle
		sceneH := float32(tok.Spacing48)*4 + float32(tok.Spacing24)
		sceneBox := ui.Box(c.Key("av-v02-scene")).FillWidth().Height(sceneH).
			Radius(float32(tok.ControlRadius)).Background(tok.Canvas).Border(1, tok.BorderSubtle)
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
				ui.Column(c).Grow(1).MinWidth(0).Padding(float32(tok.Spacing12)).
					Radius(float32(tok.ControlRadius)).Background(tok.Canvas).Border(1, tok.BorderSubtle).
					Gap(float32(tok.Spacing4)).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Text(c, lbl).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
						ui.Spacer(c)
						if badge != "" {
							ui.Text(c, badge).FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.Success)
						}
					})
					col := tok.Text
					if accent {
						col = labsticker.LiquidStockBlue.Mid
					}
					ui.Text(c, val).FontSize(float32(tok.TextPage)).Bold().TextColor(col).FontFeatures("tnum")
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
			ui.Column(c).FillWidth().Gap(float32(tok.Spacing8)).Children(kpis)
		} else {
			ui.Row(c).FillWidth().Gap(float32(tok.Spacing12)).Children(kpis)
		}

		// Native ui/chart Dilution Curve (matched aquatic blue palette)
		ui.Column(c).FillWidth().Gap(float32(tok.Spacing4)).Children(func() {
			ui.Text(c, fmt.Sprintf("实时稀释响应曲线（固定总体积 %.0f mL · 绿线为 1.00× 目标线）", st.TotalML)).
				FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted).FontFeatures("tnum")

			maxY := math.Max(3.0, math.Ceil(st.StockX*250.0/st.TotalML))
			xScale := chart.NewLinear(0, 250)
			yScale := chart.NewLinear(0, maxY)
			chartH := float32(tok.Spacing48)*3 + float32(tok.Spacing16)

			chart.Plot(c, chart.Axes{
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
					chart.RuleY(c, targetY, 1).Background(tok.Success.Alpha(0.75))
				}
				curX := float32(st.StockML / 250.0)
				curY := float32(st.FinalX / maxY)
				if curX >= 0 && curX <= 1 && curY >= 0 && curY <= 1 {
					chart.Point(c, curX, curY, float32(tok.Spacing8)+float32(tok.Spacing4), float32(tok.Spacing8)+float32(tok.Spacing4)).
						Radius(float32(tok.PillRadius)).Background(labsticker.LiquidStockBlue.Mid).Border(2, tok.Surface)
				}
			}).Height(chartH).FillWidth()
		})

		ui.Text(c, "注：颜色深浅用于区分母液与稀释液构成，不代表实际溶液颜色。拖动液面或滑块即可观察实时联动。").
			FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
	})
}
