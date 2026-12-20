package asterviz

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
)

const narrowContainerBreakpoint = float32(680)

// containerNarrow returns a reactive narrow-layout predicate driven by el's own
// laid-out width via el.Size() (falling back to c.Size() on the initial pass
// before layout completes), so AsterViz charts & cards adapt cleanly inside
// narrow desktop split panes and drawers.
func containerNarrow(c *ui.Context, el ui.Element) func() bool {
	elSize := el.Size()
	return func() bool {
		if w := elSize.Get().Width; w > 0 {
			return w < narrowContainerBreakpoint
		}
		if c != nil {
			if vw := c.Size().Get().Width; vw > 0 {
				return vw < narrowContainerBreakpoint
			}
		}
		return false
	}
}

// toStyleColor converts a framework-independent asterviz.Color to mygo style.Color
// without using literal s.Hex/s.RGBA calls.
func toStyleColor(c Color) s.Color {
	col := s.RGB(c.R, c.G, c.B)
	if c.A < 255 {
		return col.Alpha(float32(c.A) / 255.0)
	}
	return col
}

func toLabLiquidPalette(p ReagentPalette) labsticker.LiquidPalette {
	return labsticker.LiquidPalette{
		Top:      toStyleColor(p.Top),
		Mid:      toStyleColor(p.Mid),
		Bottom:   toStyleColor(p.Bottom),
		Meniscus: toStyleColor(p.Meniscus),
		Stroke:   toStyleColor(p.Stroke),
	}
}

func toLabVesselID(partID string) labsticker.VesselID {
	return labsticker.VesselID(partID)
}

// CalculatorViewOpts configures the MyGo 1.0 native Calculator vertical slice widget.
type CalculatorViewOpts struct {
	InitialMode  ProjectionMode
	InitialDraft DilutionParams
	Precision    PrecisionMode
	ReduceMotion bool
	OnCommit     func(DilutionParams) error
}

// RenderCalculatorVerticalSlice renders the AV-01..AV-05 interactive PBS dilution
// vertical slice using pure-Go SceneSpec/SceneRuntime/Transaction + thin MyGo 1.0 renderer.
func RenderCalculatorVerticalSlice(c *ui.Context, tok theme.Tokens, opts CalculatorViewOpts) {
	if opts.InitialMode == "" {
		opts.InitialMode = ModeTransfer
	}
	if opts.Precision == "" {
		opts.Precision = PrecisionProportional
	}
	if opts.InitialDraft.TotalVolML <= 0 {
		opts.InitialDraft = DefaultPBSDilutionParams()
	}

	tx := NewTransaction(opts.InitialDraft)
	modeSig := ui.NewSignal(opts.InitialMode)
	tickSig := ui.NewSignal(0)
	stockInputSig := ui.NewSignal(fmt.Sprintf("%.0f", tx.Draft.StockVolML))
	pipInputSig := ui.NewSignal(fmt.Sprintf("%.0f", tx.Draft.PipetteUL))

	bump := func() {
		tickSig.Set(tickSig.Peek() + 1)
	}
	syncInputsFromDraft := func() {
		stockInputSig.Set(fmt.Sprintf("%.1f", tx.Draft.StockVolML))
		pipInputSig.Set(fmt.Sprintf("%.0f", tx.Draft.PipetteUL))
	}

	steelMid := toStyleColor(EditorialSteelBlue)
	steelDeep := toStyleColor(EditorialSteelDeep)
	if tok.Dark {
		steelDeep = toStyleColor(EditorialSteelLight)
	}
	steelMist := toStyleColor(EditorialSteelMist)

	activeBtnStyle := s.Of(
		s.Background(steelMid.Alpha(0.14)),
		s.BorderWidth(1),
		s.BorderColor(steelMid.Alpha(0.45)),
	)
	idleBtnStyle := s.Of(
		s.Background(tok.Elevated),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
	)

	provider := CalculatorProjectionProvider{}

	host := ui.Column().Style(s.Width(s.Fill))
	isMobile := containerNarrow(c, host)
	host.Children(func() {
		ui.DynamicOn(isMobile, func(mobile bool) {
			pad := float32(tok.Spacing24)
			gap := float32(tok.Spacing16)
			if mobile {
				pad = float32(tok.Spacing12)
				gap = float32(tok.Spacing12)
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
				// Header: Title + 4-mode Projection Switcher (Inline / Table / Transfer / Operate)
				headerTitle := func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text("AsterViz · PBS 配液与微量分装（AV-01 ~ AV-05）").
							Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
						ui.Text(func() string {
							_ = tickSig.Get()
							return tx.StatusText()
						}).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(func() s.Color {
							_ = tickSig.Get()
							switch tx.State {
							case TxCommitted:
								return tok.Success
							case TxError:
								return tok.Danger
							case TxPreview:
								return steelMid
							default:
								return tok.TextMuted
							}
						}))
					})
				}
				headerModes := func() {
					ui.Row().Style(s.Wrap(true), s.Gap(float32(tok.Spacing4))).Children(func() {
						modes := []struct {
							m   ProjectionMode
							lbl string
						}{
							{ModeInline, "Inline"},
							{ModeTable, "Table"},
							{ModeTransfer, "Transfer"},
							{ModeOperate, "Operate"},
						}
						for _, item := range modes {
							item := item
							btn := ui.ButtonBase().Key("av-mode-"+string(item.m)).
								Style(
									s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
									s.Radius(float32(tok.ControlRadius)),
									s.Dynamic(func() s.Attr {
										if modeSig.Get() == item.m {
											return activeBtnStyle
										}
										return idleBtnStyle
									}),
								).Label(item.lbl)
							btn.Children(func() {
								ui.Text(item.lbl).Style(
									s.FontSize(float32(tok.TextMeta)),
									s.FontWeight(s.Bold),
									s.TextColor(func() s.Color {
										if modeSig.Get() == item.m {
											return steelDeep
										}
										return tok.TextMuted
									}),
								)
							})
							btn.OnClick(func() {
								modeSig.Set(item.m)
							})
						}
					})
				}
				if mobile {
					ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
						headerTitle()
						headerModes()
					})
				} else {
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						headerTitle()
						headerModes()
					})
				}

				// Body switched by ProjectionMode
				ui.Dynamic(func() {
					mode := modeSig.Get()
					_ = tickSig.Get()

					// Build SceneSpec using pure-Go ProjectionProvider (falls back to Saved if Draft is invalid)
					pCtx := ProjectionContext{
						Mode:         mode,
						Precision:    opts.Precision,
						Dark:         tok.Dark,
						Mobile:       mobile,
						ReduceMotion: opts.ReduceMotion || theme.ReducedMotionEnabled(),
					}
					spec, buildErr := provider.BuildScene(pCtx, ScientificObject{
						Kind:    "calculator",
						ID:      "pbs-dilution",
						Title:   "PBS 工作液配液（C₁V₁ = C₂V₂）",
						Payload: tx.Draft,
					})
					if buildErr != nil {
						spec, _ = provider.BuildScene(pCtx, ScientificObject{
							Kind:    "calculator",
							ID:      "pbs-dilution",
							Title:   "PBS 工作液配液（C₁V₁ = C₂V₂）",
							Payload: tx.Saved,
						})
					}

					switch mode {
					case ModeInline:
						renderInlineProjection(tok, spec, steelMist, steelDeep)
					case ModeTable:
						res, err := ComputeDilution(tx.Draft)
						if err != nil {
							res, _ = ComputeDilution(tx.Saved)
						}
						renderTableProjection(tok, res, steelDeep)
					case ModeTransfer, ModeOperate:
						renderInteractiveSceneAndControls(
							tok, mobile, mode, spec, tx,
							stockInputSig, pipInputSig,
							activeBtnStyle, idleBtnStyle,
							steelMid, steelDeep,
							opts.OnCommit, bump, syncInputsFromDraft,
						)
					}
				})
			})
		})
	})
}

func renderInlineProjection(tok theme.Tokens, spec SceneSpec, pillBg, pillInk s.Color) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Wrap(true),
		s.Align(s.Center),
		s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		s.Radius(float32(tok.PillRadius)),
		s.Background(pillBg.Alpha(0.28)),
		s.BorderWidth(1),
		s.BorderColor(pillInk.Alpha(0.28)),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		ui.Text(spec.Title).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
		ui.Text("·").Style(s.FontSize(float32(tok.TextData)), s.TextColor(tok.TextMuted))
		ui.Text(spec.SummaryNote).Style(s.FontSize(float32(tok.TextData)), s.TextColor(pillInk), s.FontFeatures("tnum"))
	})
}

func renderTableProjection(tok theme.Tokens, res DilutionResult, steelDeep s.Color) {
	rows := []struct {
		name string
		val  string
		note string
	}{
		{"母液 (10× PBS)", fmt.Sprintf("%.1f mL", res.Params.StockVolML), fmt.Sprintf("浓度 %.0f×", res.Params.StockConcX)},
		{"补液 (ddH₂O)", fmt.Sprintf("%.1f mL", res.SolventML), "超纯水补足"},
		{"目标工作液", fmt.Sprintf("%.0f mL", res.Params.TotalVolML), fmt.Sprintf("终浓度 %.2f×", res.FinalConcX)},
		{"15 mL 分装管", fmt.Sprintf("%.0f µL", res.Params.PipetteUL), fmt.Sprintf("占 15 mL %s", res.PipettePctLabel)},
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.Canvas),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
	).Children(func() {
		for i, row := range rows {
			if i > 0 {
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text(row.name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
				ui.Text(row.val).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(steelDeep), s.FontFeatures("tnum"))
				ui.Text(row.note).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"))
			})
		}
	})
}

func renderInteractiveSceneAndControls(
	tok theme.Tokens,
	mobile bool,
	mode ProjectionMode,
	spec SceneSpec,
	tx *Transaction[DilutionParams],
	stockInputSig, pipInputSig *ui.Signal[string],
	activeBtnStyle, idleBtnStyle s.Attr,
	steelMid, steelDeep s.Color,
	onCommit func(DilutionParams) error,
	bump func(),
	syncInputsFromDraft func(),
) {
	// 1. Editorial BioArt Interactive Canvas (event-driven, 0 idle redraws)
	sceneH := float32(tok.Spacing48)*4 + float32(tok.Spacing24)
	if mobile {
		sceneH = float32(tok.Spacing48)*3 + float32(tok.Spacing32)
	}
	sceneBox := ui.Box().Key("av-calc-scene").Style(
		s.Width(s.Fill),
		s.Height(sceneH),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.Canvas),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
	)
	sceneBox.Draw(func(p *ui.Painter, r ui.Rect) {
		rt := BuildSceneRuntime(spec, Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}, mobile)

		// Draw BioArt Vessels via labsticker using pure-Go node bounds & Editorial palette
		for _, node := range rt.Spec.Nodes {
			nb, ok := rt.NodeBounds[node.ID]
			if !ok {
				continue
			}
			vr := ui.Rect{X: nb.X, Y: nb.Y, W: nb.W, H: nb.H}
			if node.Kind == NodeVessel {
				labsticker.DrawDynamicVessel(p, vr, toLabVesselID(node.PartID), labsticker.DynamicLiquidOpts{
					FillFrac:     float32(node.FillFrac),
					BaseTierFrac: float32(node.BaseTierFrac),
					Palette:      toLabLiquidPalette(node.Palette),
					BasePalette:  toLabLiquidPalette(node.BasePalette),
				})
				// Precision red line: if non-zero micro-volume (< 2%) in Proportional/Calibrated mode,
				// mark subtle meniscus dot at bottom tip instead of inflating liquid height.
				if node.FillFrac > 0 && node.FillFrac < 0.02 {
					if pt, ok := labsticker.VesselAnchor(vr, toLabVesselID(node.PartID), labsticker.AnchorBottom, float32(node.FillFrac)); ok {
						p.Fill(ui.Rect{X: pt.X - 3, Y: pt.Y - 6, W: 6, H: 4}, steelMid, 2)
					}
				}
			}

			// Node title above vessel
			p.Text(p.ShapeText(node.Label, s.FontSize(float32(tok.TextMeta)), 0), vr.X, r.Y+float32(tok.Spacing8), tok.TextMuted)
			// Primary value readout directly below hero vessel (replaces redundant KPI cards)
			if node.ValueLabel != "" {
				p.Text(p.ShapeText(node.ValueLabel, s.FontSize(float32(tok.TextData)), 0), vr.X, vr.Y+vr.H+float32(tok.Spacing4), steelDeep)
			} else if node.Sublabel != "" {
				p.Text(p.ShapeText(node.Sublabel, s.FontSize(float32(tok.TextMeta)), 0), vr.X, vr.Y+vr.H+float32(tok.Spacing4), tok.TextMuted)
			}
		}

		// Draw Anchor-to-Anchor Transfer Arcs (respecting ReduceMotion)
		for _, tr := range rt.Spec.Transfers {
			fromNB, ok1 := rt.NodeBounds[tr.FromNode]
			toNB, ok2 := rt.NodeBounds[tr.ToNode]
			if !ok1 || !ok2 {
				continue
			}
			fromPt, okA := labsticker.VesselAnchor(ui.Rect{X: fromNB.X, Y: fromNB.Y, W: fromNB.W, H: fromNB.H}, labsticker.VesselReagentGL45, tr.FromAnchor, 0.5)
			toPt, okB := labsticker.VesselAnchor(ui.Rect{X: toNB.X, Y: toNB.Y, W: toNB.W, H: toNB.H}, labsticker.VesselMediaBottle500, tr.ToAnchor, float32(tx.Draft.TotalVolML/500.0))
			if !okA || !okB {
				continue
			}
			x0, y0 := fromPt.X, fromPt.Y
			x1, y1 := toPt.X, toPt.Y
			arcH := r.H * 0.14
			fullPath := (&ui.Path{}).MoveTo(x0, y0).CubeTo(x0+r.W*0.10, y0-arcH, x1-r.W*0.10, y1-arcH, x1, y1)
			p.StrokePath(fullPath, 1.5, tok.BorderSubtle)

			trimEnd := float32(tr.Progress)
			if !rt.Spec.Grammar.ShouldAnimatePaths() {
				trimEnd = 1.0
			}
			if trimEnd > 0.05 {
				if trimEnd > 1.0 {
					trimEnd = 1.0
				}
				activePath := (&ui.Path{}).MoveTo(x0, y0).CubeTo(x0+r.W*0.10, y0-arcH, x1-r.W*0.10, y1-arcH, x1, y1).Trim(0, trimEnd)
				p.StrokePath(activePath, 2.5, toStyleColor(tr.Color))
			}
			p.Text(p.ShapeText(tr.Label, s.FontSize(float32(tok.TextMeta)), 0), (x0+x1)*0.5-24, y0-arcH*0.5-10, steelDeep)
		}

		// Draw Collision-Free In-Place Annotations
		for _, ann := range rt.ResolvedAnnotations {
			ar := ui.Rect{X: ann.Rect.X, Y: ann.Rect.Y, W: ann.Rect.W, H: ann.Rect.H}
			p.Fill(ar, tok.Surface.Alpha(0.92), float32(tok.ControlRadius))
			p.Border(ar, tok.BorderSubtle, 1, float32(tok.ControlRadius))
			annCol := toStyleColor(ann.Color)
			if tok.Dark {
				annCol = tok.Text
			}
			p.Text(p.ShapeText(ann.Text, s.FontSize(float32(tok.TextMeta)), 0), ar.X+float32(tok.Spacing8), ar.Y+float32(tok.Spacing4), annCol)
		}
	})

	// Direct-manipulation vertical drag on the hero vessel -> Preview only (never mutates Saved!)
	var dragging bool
	var lastY float32
	sceneBox.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button == 0 {
				dragging = true
				lastY = ev.Y
			}
		case ui.PointerMove:
			if !dragging {
				return
			}
			dy := ev.Y - lastY
			lastY = ev.Y
			tx.BeginPreview(func(d *DilutionParams) {
				next := d.StockVolML - float64(dy)*0.5
				if next < 0 {
					next = 0
				}
				if next > d.TotalVolML {
					next = d.TotalVolML
				}
				d.StockVolML = math.Round(next*2) / 2
			})
			syncInputsFromDraft()
			bump()
		case ui.PointerRelease, ui.PointerCancel:
			dragging = false
		}
	})

	// 2. Exact Numeric Input + Preset Pills + Transaction Action Bar (Cancel / Apply)
	controls := func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text("母液 (mL)").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
			inp := ui.TextInput(stockInputSig).Key("av-stock-input").Style(
				s.Width(float32(tok.Spacing48)+float32(tok.Spacing24)),
				s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.Elevated),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
				s.FontSize(float32(tok.TextData)),
				s.TextColor(tok.Text),
			)
			inp.OnChange(func() {
				v, err := strconv.ParseFloat(strings.TrimSpace(stockInputSig.Peek()), 64)
				if err != nil {
					return
				}
				tx.BeginPreview(func(d *DilutionParams) {
					d.StockVolML = v
				})
				bump()
			})

			for _, preset := range []float64{25, 50, 100} {
				preset := preset
				lbl := fmt.Sprintf("%.0f mL", preset)
				pb := ui.ButtonBase().Key(fmt.Sprintf("av-preset-%.0f", preset)).Style(
					s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					s.Radius(float32(tok.ControlRadius)),
					s.Dynamic(func() s.Attr {
						if math.Abs(tx.Draft.StockVolML-preset) < 0.1 {
							return activeBtnStyle
						}
						return idleBtnStyle
					}),
				).Label(lbl)
				pb.Children(func() {
					ui.Text(lbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Text), s.FontFeatures("tnum"))
				})
				pb.OnClick(func() {
					tx.BeginPreview(func(d *DilutionParams) {
						d.StockVolML = preset
					})
					syncInputsFromDraft()
					bump()
				})
			}
		})

		ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text("分装 (µL)").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
			pipInp := ui.TextInput(pipInputSig).Key("av-pip-input").Style(
				s.Width(float32(tok.Spacing48)+float32(tok.Spacing16)),
				s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.Elevated),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
				s.FontSize(float32(tok.TextData)),
				s.TextColor(tok.Text),
			)
			pipInp.OnChange(func() {
				v, err := strconv.ParseFloat(strings.TrimSpace(pipInputSig.Peek()), 64)
				if err != nil {
					return
				}
				tx.BeginPreview(func(d *DilutionParams) {
					d.PipetteUL = v
				})
				bump()
			})

			cancelBtn := ui.ButtonBase().Key("av-tx-cancel").Style(
				s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.Elevated),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
			).Label("取消")
			cancelBtn.Children(func() {
				ui.Text("取消").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			})
			cancelBtn.OnClick(func() {
				tx.Cancel()
				syncInputsFromDraft()
				bump()
			})

			applyBtn := ui.ButtonBase().Key("av-tx-apply").Style(
				s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.Accent),
			).Label("应用到方案")
			applyBtn.Children(func() {
				ui.Text("应用到方案").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.AccentText))
			})
			applyBtn.OnClick(func() {
				tx.ValidateAndCommit(ValidateDilutionParams, onCommit)
				bump()
			})
		})
	}

	if mobile {
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(controls)
	} else {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing12))).Children(controls)
	}

	// 3. Operate Mode: Analytical Dilution Curve via native ui/chart
	if mode == ModeOperate && len(spec.Curve) > 0 {
		maxY := math.Max(3.0, spec.Curve[len(spec.Curve)-1].Y)
		maxX := spec.Curve[len(spec.Curve)-1].X
		if maxX <= 0 {
			maxX = 200
		}
		xScale := chart.NewLinear(0, maxX)
		yScale := chart.NewLinear(0, maxY)
		chartH := float32(tok.Spacing48)*2 + float32(tok.Spacing24)

		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Textf("稀释响应曲线（固定总体积 %.0f mL · 1.00× 目标线）", tx.Draft.TotalVolML).
				Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"))

			chart.Plot(chart.Axes{
				Left:   yScale.Ticks(4),
				Bottom: xScale.Ticks(5),
			}, func(area ui.Element) {
				xs := make([]float32, len(spec.Curve))
				ys := make([]float32, len(spec.Curve))
				lo := make([]float32, len(spec.Curve))
				for i, pt := range spec.Curve {
					xs[i] = float32(pt.X / maxX)
					ys[i] = float32(pt.Y / maxY)
					lo[i] = 0
				}
				area.Draw(func(p *ui.Painter, r ui.Rect) {
					p.FillPath(chart.Area(r, xs, lo, ys, chart.CurveLinear), steelMid.Alpha(0.16))
					p.StrokePath(chart.Line(r, xs, ys, chart.CurveLinear), 2, steelDeep)
				})
				if spec.TargetLine != nil {
					target := *spec.TargetLine
					ty := float32(target / maxY)
					if ty >= 0 && ty <= 1 {
						chart.RuleY(ty, 1).Style(s.Background(tok.Success.Alpha(0.75)))
					}
					// Tolerance band classified via MyGo beta.14 chart.NewThreshold (±10% around target)
					tolThresh := chart.NewThreshold(target*0.9, target*1.1)
					for _, cutoff := range tolThresh.Cutoffs {
						cy := float32(cutoff / maxY)
						if cy >= 0 && cy <= 1 {
							chart.RuleY(cy, 1).Style(s.Background(tok.Warning.Alpha(0.35)))
						}
					}
				}
				curConc := tx.Draft.StockConcX * tx.Draft.StockVolML / tx.Draft.TotalVolML
				curX := float32(tx.Draft.StockVolML / maxX)
				curY := float32(curConc / maxY)
				ptCol := steelDeep
				if spec.TargetLine != nil && *spec.TargetLine > 0 {
					target := *spec.TargetLine
					tolThresh := chart.NewThreshold(target*0.9, target*1.1)
					if bucket, ok := tolThresh.Index(curConc); ok {
						switch bucket {
						case 0:
							ptCol = tok.Warning
						case 1:
							ptCol = tok.Success
						default:
							ptCol = tok.Danger
						}
					}
				}
				if curX >= 0 && curX <= 1 && curY >= 0 && curY <= 1 {
					chart.Point(curX, curY, float32(tok.Spacing8), float32(tok.Spacing8)).
						Style(s.Radius(float32(tok.PillRadius)), s.Background(ptCol), s.BorderWidth(2), s.BorderColor(tok.Surface))
				}
			}).Style(s.Height(chartH), s.Width(s.Fill))
		})
	}
}
