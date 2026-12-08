package manuscript

import (
	"fmt"
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/asterviz"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
)

// InstallAsterVizBridge wires AV-10 calculator Transfer (ModeBody) and Operate
// (ModeOperate via asterviz.RenderCalculatorVerticalSlice) projections into reg.
func InstallAsterVizBridge(reg *ProjectionRegistry, st *State) {
	if reg == nil {
		return
	}
	reg.Register(ProjectionEntry{
		Capability: ProjectionCapability{
			Kind:            "calculator",
			Label:           "配液计算",
			SupportsMicro:   true,
			SupportsBody:    true,
			SupportsOperate: true,
		},
		RenderMicro: renderCalculatorMicro,
		RenderBody: func(ctx ProjectionContext, mod ModuleRef) {
			renderCalculatorBridgeBody(ctx, st, mod)
		},
		RenderOperate: func(ctx ProjectionContext, mod ModuleRef) {
			renderCalculatorBridgeOperate(ctx, st, mod)
		},
	})
}

// ExtractDilutionParams resolves SciMath-validated DilutionParams for a calculator ModuleRef,
// preferring committed transaction state in saved before falling back to module data or defaults.
func ExtractDilutionParams(mod ModuleRef, saved map[string]asterviz.DilutionParams) asterviz.DilutionParams {
	if saved != nil && mod.ID != "" {
		if p, ok := saved[mod.ID]; ok {
			if err := asterviz.ValidateDilutionParams(p); err == nil {
				return p
			}
		}
	}
	p := asterviz.DefaultPBSDilutionParams()
	if mod.Data == nil {
		return p
	}

	cand := p
	if v, ok := asFloat(mod.Data["stock_conc_x"]); ok && v > 0 {
		cand.StockConcX = v
	}
	if v, ok := asFloat(mod.Data["stock_vol_ml"]); ok && v >= 0 {
		cand.StockVolML = v
	}
	if v, ok := asFloat(mod.Data["total_vol_ml"]); ok && v > 0 {
		cand.TotalVolML = v
	}
	if v, ok := asFloat(mod.Data["capacity_ml"]); ok && v > 0 {
		cand.CapacityML = v
	}
	if v, ok := asFloat(mod.Data["pipette_ul"]); ok && v >= 0 {
		cand.PipetteUL = v
	}
	if err := asterviz.ValidateDilutionParams(cand); err == nil {
		return cand
	}
	return p
}

func asFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return 0, false
		}
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}

func avToStyleColor(c asterviz.Color) s.Color {
	col := s.RGB(c.R, c.G, c.B)
	if c.A < 255 {
		return col.Alpha(float32(c.A) / 255.0)
	}
	return col
}

func avToLabPalette(p asterviz.ReagentPalette) labsticker.LiquidPalette {
	return labsticker.LiquidPalette{
		Top:      avToStyleColor(p.Top),
		Mid:      avToStyleColor(p.Mid),
		Bottom:   avToStyleColor(p.Bottom),
		Meniscus: avToStyleColor(p.Meniscus),
		Stroke:   avToStyleColor(p.Stroke),
	}
}

func renderCalculatorBridgeBody(ctx ProjectionContext, st *State, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	if st != nil && st.CalcRevision != nil {
		_ = st.CalcRevision.Get()
	}

	var saved map[string]asterviz.DilutionParams
	if st != nil {
		saved = st.CalcParams
	}
	params := ExtractDilutionParams(mod, saved)

	provider := asterviz.CalculatorProjectionProvider{}
	spec, err := provider.BuildScene(asterviz.ProjectionContext{
		Mode:         asterviz.ModeTransfer,
		Precision:    asterviz.PrecisionProportional,
		Dark:         ctx.Layout.Dark,
		Mobile:       ctx.Layout.Mobile,
		ReduceMotion: theme.ReducedMotionEnabled(),
	}, asterviz.ScientificObject{
		Kind:    "calculator",
		ID:      mod.ID,
		Title:   mod.Title,
		Payload: params,
	})

	steelMid := avToStyleColor(asterviz.EditorialSteelBlue)
	steelDeep := avToStyleColor(asterviz.EditorialSteelDeep)
	if tok.Dark {
		steelDeep = avToStyleColor(asterviz.EditorialSteelLight)
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text(mod.Title).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
			ui.Spacer()
			renderOperateTrigger(ctx, mod, "调参")
		})

		if err == nil {
			sceneH := float32(tok.Spacing48)*3 + float32(tok.Spacing16)
			if ctx.Layout.Mobile {
				sceneH = float32(tok.Spacing48)*2 + float32(tok.Spacing32)
			}
			sceneKey := "ms-av-transfer:" + mod.ID
			sceneBox := ui.Box().Key(sceneKey).Style(
				s.Width(s.Fill),
				s.Height(sceneH),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.Canvas),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
			)
			sceneBox.Draw(func(p *ui.Painter, r ui.Rect) {
				rt := asterviz.BuildSceneRuntime(spec, asterviz.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}, ctx.Layout.Mobile)
				for _, node := range rt.Spec.Nodes {
					nb, ok := rt.NodeBounds[node.ID]
					if !ok {
						continue
					}
					vr := ui.Rect{X: nb.X, Y: nb.Y, W: nb.W, H: nb.H}
					if node.Kind == asterviz.NodeVessel {
						labsticker.DrawDynamicVessel(p, vr, labsticker.VesselID(node.PartID), labsticker.DynamicLiquidOpts{
							FillFrac:     float32(node.FillFrac),
							BaseTierFrac: float32(node.BaseTierFrac),
							Palette:      avToLabPalette(node.Palette),
							BasePalette:  avToLabPalette(node.BasePalette),
						})
					}
					p.Text(p.ShapeText(node.Label, s.FontSize(float32(tok.TextMeta)), 0), vr.X, r.Y+float32(tok.Spacing4), tok.TextMuted)
					if node.ValueLabel != "" {
						p.Text(p.ShapeText(node.ValueLabel, s.FontSize(float32(tok.TextMeta)), 0), vr.X, vr.Y+vr.H+float32(tok.Spacing4), steelDeep)
					}
				}
				for _, tr := range rt.Spec.Transfers {
					fromNB, ok1 := rt.NodeBounds[tr.FromNode]
					toNB, ok2 := rt.NodeBounds[tr.ToNode]
					if !ok1 || !ok2 {
						continue
					}
					fromPt, okA := labsticker.VesselAnchor(ui.Rect{X: fromNB.X, Y: fromNB.Y, W: fromNB.W, H: fromNB.H}, labsticker.VesselReagentGL45, tr.FromAnchor, 0.5)
					toPt, okB := labsticker.VesselAnchor(ui.Rect{X: toNB.X, Y: toNB.Y, W: toNB.W, H: toNB.H}, labsticker.VesselMediaBottle500, tr.ToAnchor, float32(params.TotalVolML/500.0))
					if !okA || !okB {
						continue
					}
					x0, y0 := fromPt.X, fromPt.Y
					x1, y1 := toPt.X, toPt.Y
					arcH := r.H * 0.14
					arc := (&ui.Path{}).MoveTo(x0, y0).CubeTo(x0+r.W*0.10, y0-arcH, x1-r.W*0.10, y1-arcH, x1, y1)
					p.StrokePath(arc, 2, steelMid)
					p.Text(p.ShapeText(tr.Label, s.FontSize(float32(tok.TextMeta)), 0), (x0+x1)*0.5-float32(tok.Spacing24), y0-arcH*0.5-float32(tok.Spacing8), steelDeep)
				}
				for _, ann := range rt.ResolvedAnnotations {
					ar := ui.Rect{X: ann.Rect.X, Y: ann.Rect.Y, W: ann.Rect.W, H: ann.Rect.H}
					p.Fill(ar, tok.Surface.Alpha(0.92), float32(tok.ControlRadius))
					p.Border(ar, tok.BorderSubtle, 1, float32(tok.ControlRadius))
					annCol := avToStyleColor(ann.Color)
					if tok.Dark {
						annCol = tok.Text
					}
					p.Text(p.ShapeText(ann.Text, s.FontSize(float32(tok.TextMeta)), 0), ar.X+float32(tok.Spacing8), ar.Y+float32(tok.Spacing4), annCol)
				}
			})

			ui.Text(spec.SummaryNote).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.TextColor(steelDeep),
				s.FontFeatures("tnum"),
			)
		}

		// Preserve three-line formula rows from the AsterML calculator block if present.
		if rows, ok := mod.Data["rows"].([]any); ok && len(rows) > 0 {
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderStrong))
			for _, r := range rows {
				rm, ok := r.(map[string]any)
				if !ok {
					continue
				}
				lbl, _ := rm["label"].(string)
				expr, _ := rm["formula"].(string)
				if expr == "" {
					expr = fmt.Sprintf("%v", rm["value"])
				}
				unit, _ := rm["unit"].(string)
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(float32(tok.Spacing4), 0)).Children(func() {
					ui.Text(lbl).Style(s.FontSize(float32(tok.TextData)), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0))
					ui.Text(strings.TrimSpace(expr+" "+unit)).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.Accent), s.FontFeatures("tnum"))
				})
			}
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderStrong))
		}
	})
}

func renderCalculatorBridgeOperate(ctx ProjectionContext, st *State, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	var saved map[string]asterviz.DilutionParams
	if st != nil {
		saved = st.CalcParams
	}
	initial := ExtractDilutionParams(mod, saved)

	asterviz.RenderCalculatorVerticalSlice(ui.Current(), tok, asterviz.CalculatorViewOpts{
		InitialMode:  asterviz.ModeOperate,
		InitialDraft: initial,
		Precision:    asterviz.PrecisionProportional,
		ReduceMotion: theme.ReducedMotionEnabled(),
		OnCommit: func(committed asterviz.DilutionParams) error {
			if err := asterviz.ValidateDilutionParams(committed); err != nil {
				return err
			}
			if st != nil {
				if st.CalcParams == nil {
					st.CalcParams = map[string]asterviz.DilutionParams{}
				}
				if mod.ID != "" {
					st.CalcParams[mod.ID] = committed
				}
				if st.CalcRevision != nil {
					st.CalcRevision.Set(st.CalcRevision.Peek() + 1)
				}
			}
			return nil
		},
	})
}
