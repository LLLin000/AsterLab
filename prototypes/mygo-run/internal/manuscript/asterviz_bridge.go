package manuscript

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	coreviz "github.com/LLLin000/AsterCore/asterviz"
	"github.com/LLLin000/AsterCore/asterviz/ir"
	corevizrt "github.com/LLLin000/AsterCore/asterviz/runtime"
	"github.com/LLLin000/AsterCore/docengine"
	"github.com/LLLin000/AsterCore/vizui"
	"github.com/LLLin000/AsterCore/vizui/asterviz_atoms"
	"github.com/LLLin000/AsterUI/geo"
	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/asterviz"
	"asterlab-mygo-prototype/internal/theme"
)

// InstallAsterVizBridge wires SEH-01/SEH-04 authoritative calculator projections
// (asterdoc.BuildCalcProjectionData -> asterviz.ResolveProjection -> asterviz.RenderAbstractCalculator)
// and live compiled ir.DocumentIR rendering (asterviz.RenderDynamicDocumentIR)
// across all 4 semantic density levels into reg.
func InstallAsterVizBridge(reg *ProjectionRegistry, st *State) {
	if reg == nil {
		return
	}
	reg.Register(ProjectionEntry{
		Capability: ProjectionCapability{
			Kind:            "calculator",
			Label:           "配液计算",
			SupportsMicro:   true,
			SupportsCompact: true,
			SupportsBody:    true,
			SupportsOperate: true,
		},
		RenderMicro: func(ctx ProjectionContext, mod ModuleRef) {
			renderCalculatorBridgeWithDensity(ctx, st, mod, asterviz.DensityMicro)
		},
		RenderCompact: func(ctx ProjectionContext, mod ModuleRef) {
			renderCalculatorBridgeWithDensity(ctx, st, mod, asterviz.DensityCompact)
		},
		RenderBody: func(ctx ProjectionContext, mod ModuleRef) {
			renderCalculatorBridgeWithDensity(ctx, st, mod, asterviz.DensityBody)
		},
		RenderOperate: func(ctx ProjectionContext, mod ModuleRef) {
			renderCalculatorBridgeOperate(ctx, st, mod)
		},
	})
	for _, kind := range []string{"asterviz", "document_ir"} {
		k := kind
		reg.Register(ProjectionEntry{
			Capability: ProjectionCapability{
				Kind:            k,
				Label:           "动态视图",
				SupportsMicro:   true,
				SupportsCompact: true,
				SupportsBody:    true,
				SupportsOperate: true,
			},
			RenderMicro: func(ctx ProjectionContext, mod ModuleRef) {
				renderDocumentIRBridge(ctx, mod, asterviz.DensityMicro)
			},
			RenderCompact: func(ctx ProjectionContext, mod ModuleRef) {
				renderDocumentIRBridge(ctx, mod, asterviz.DensityCompact)
			},
			RenderBody: func(ctx ProjectionContext, mod ModuleRef) {
				renderDocumentIRBridge(ctx, mod, asterviz.DensityBody)
			},
			RenderOperate: func(ctx ProjectionContext, mod ModuleRef) {
				renderDocumentIRBridge(ctx, mod, asterviz.DensityOperate)
			},
		})
	}
}

// BuildAbstractCalcViewData compiles authoritative asterdoc.CalcProjectionData into
// asterviz.ProjectionDecision and asterviz.AbstractCalcViewData without any hardcoded defaults.
func BuildAbstractCalcViewData(
	doc *asterdoc.Document,
	mod ModuleRef,
	requestedDensity asterviz.DensityLevel,
	viewportWidth float32,
	prefs asterviz.UserProjectionPrefs,
) (asterviz.AbstractCalcViewData, asterviz.ProjectionDecision, asterdoc.CalcProjectionData) {
	rawMod := mod.Module
	if rawMod == nil || mod.Data != nil {
		rawMod = &asterdoc.Module{
			ID:   mod.ID,
			Kind: "calculator",
			Data: mod.Data,
		}
	}
	calcData := asterdoc.BuildCalcProjectionData(doc, rawMod, nil)

	req := asterviz.ProjectionRequest{
		ObjectID:         mod.ID,
		ModuleKind:       "calculator",
		Structure:        mapCalcStructure(calcData.Structure),
		ViewportWidth:    viewportWidth,
		ComponentCount:   len(calcData.Components),
		SeriesSteps:      len(calcData.Steps),
		RequestedDensity: requestedDensity,
		VolumeML:         calcData.TargetVolumeML,
		Operation:        asterviz.OpMix,
	}
	decision := asterviz.ResolveProjection(req, prefs)

	title := strings.TrimSpace(mod.Title)
	if title == "" {
		title = strings.TrimSpace(calcData.Title)
	}
	if title == "" {
		title = "配液计算"
	}

	viewData := asterviz.AbstractCalcViewData{
		CategoryLabel:       "配液计算",
		Title:               title,
		FormulaSummary:      calcData.Summary,
		Density:             decision.Density,
		ContainerCandidates: decision.ContainerCandidates,
		Disclaimer:          asterviz.ContainerAdvisorDisclaimer,
	}
	if calcData.TargetVolumeML > 0 {
		viewData.TargetVolumeText = formatVolumeML(calcData.TargetVolumeML)
	}
	if calcData.TargetConcX > 0 {
		viewData.TargetConcText = fmt.Sprintf("终浓度 %s", formatConcFromModule(mod.Data, calcData.TargetConcX))
	}

	switch calcData.Structure {
	case asterdoc.CalcStructureDilution:
		viewData.Kind = asterviz.CalcSingleDilution
		viewData.Segments = buildDilutionSegments(calcData)

	case asterdoc.CalcStructureMultiComponent, asterdoc.CalcStructureMultiGroup:
		viewData.Kind = asterviz.CalcMultiComponent
		viewData.Components, viewData.Segments = buildMultiComponentItems(calcData)

	case asterdoc.CalcStructureSerialDilution:
		viewData.Kind = asterviz.CalcSerialDilution
		viewData.LadderSteps = buildSerialLadderSteps(calcData)

	case asterdoc.CalcStructureFormulaTable:
		populateFormulaTableViewData(calcData, &viewData, &decision)

	default:
		populateScalarViewData(calcData, &viewData, &decision)
	}

	return viewData, decision, calcData
}

func mapCalcStructure(s asterdoc.CalcStructureKind) asterviz.ScientificStructureKind {
	switch s {
	case asterdoc.CalcStructureDilution:
		return asterviz.StructSingleDilution
	case asterdoc.CalcStructureMultiComponent:
		return asterviz.StructMultiComponent
	case asterdoc.CalcStructureSerialDilution:
		return asterviz.StructSerialDilution
	case asterdoc.CalcStructureMultiGroup:
		return asterviz.StructAlignedMatrix
	case asterdoc.CalcStructureStandardCurve:
		return asterviz.StructStandardCurve
	case asterdoc.CalcStructureFormulaTable:
		return asterviz.StructFormulaTable
	default:
		return asterviz.StructScalarReadout
	}
}

func buildDilutionSegments(calcData asterdoc.CalcProjectionData) []asterviz.RatioSegment {
	totalText := formatVolumeML(calcData.TargetVolumeML)
	segs := make([]asterviz.RatioSegment, 0, len(calcData.Components))
	for i, comp := range calcData.Components {
		volText := formatRowAmountUnit(comp.VolumeML, "mL")
		if len(calcData.Rows) > i {
			volText = formatRowAmountUnit(calcData.Rows[i].Amount, calcData.Rows[i].Unit)
		}
		frac := comp.Ratio
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
		pctText := fmt.Sprintf("%.1f%%", frac*100)
		isMicro := frac > 0 && frac < 0.02
		zoomDetail := ""
		if isMicro && totalText != "" {
			zoomDetail = fmt.Sprintf("%s / %s = %.2f%%", volText, totalText, frac*100)
		}
		segs = append(segs, asterviz.RatioSegment{
			ID:             fmt.Sprintf("seg-%d", i),
			Label:          comp.Label,
			VolumeText:     volText,
			PctText:        pctText,
			Fraction:       frac,
			IsStock:        i == 0,
			IsMicroZoom:    isMicro,
			ZoomDetailText: zoomDetail,
		})
	}
	return segs
}

func buildMultiComponentItems(calcData asterdoc.CalcProjectionData) ([]asterviz.ComponentFlowItem, []asterviz.RatioSegment) {
	comps := make([]asterviz.ComponentFlowItem, 0, len(calcData.Components))
	segs := make([]asterviz.RatioSegment, 0, len(calcData.Components))
	for i, part := range calcData.Components {
		volText := formatRowAmountUnit(part.VolumeML, "mL")
		if part.Unit != "" && part.VolumeML == 0 {
			volText = part.Note
		} else if part.VolumeML > 0 && part.VolumeML < 0.5 {
			volText = fmt.Sprintf("%s µL", formatCompactFloat(part.VolumeML*1000))
		}
		frac := part.Ratio
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
		pctText := fmt.Sprintf("%.1f%%", frac*100)
		comps = append(comps, asterviz.ComponentFlowItem{
			ID:           fmt.Sprintf("comp-%d", i),
			Name:         part.Label,
			StockText:    part.Note,
			TransferText: volText,
			PctText:      pctText,
			Fraction:     frac,
			IsMicro:      frac > 0 && frac < 0.02,
		})
		if frac > 0 {
			segs = append(segs, asterviz.RatioSegment{
				ID:         fmt.Sprintf("mseg-%d", i),
				Label:      part.Label,
				VolumeText: volText,
				PctText:    pctText,
				Fraction:   frac,
				IsStock:    i > 0,
			})
		}
	}
	return comps, segs
}

func buildSerialLadderSteps(calcData asterdoc.CalcProjectionData) []asterviz.SerialStepItem {
	n := len(calcData.Steps)
	steps := make([]asterviz.SerialStepItem, 0, n)
	for i, st := range calcData.Steps {
		norm := 0.5
		if n > 1 {
			norm = 1.0 - float64(i)/float64(n-1)*0.85
		}
		steps = append(steps, asterviz.SerialStepItem{
			StepIndex:    i + 1,
			Label:        st.StepLabel,
			ConcText:     st.ConcText,
			TransferText: "→ " + st.TransferText,
			TotalVolText: st.TotalText,
			ShadeNorm:    norm,
		})
	}
	return steps
}

func populateFormulaTableViewData(
	calcData asterdoc.CalcProjectionData,
	viewData *asterviz.AbstractCalcViewData,
	decision *asterviz.ProjectionDecision,
) {
	// Formula tables can mix heterogeneous rows (e.g. Biofilm vol_hama=4.32 mL group total
	// alongside per-group stock aliquots vol_van=21.6 uL and vol_lys=43.2 uL).
	// Never sum row volumes into a phantom total or fabricate a conservation ratio bar.
	viewData.CategoryLabel = "配方构成"
	viewData.Kind = asterviz.CalcSingleDilution
	viewData.TargetVolumeText = ""
	viewData.Segments = nil
	viewData.ContainerCandidates = nil
	decision.ContainerCandidates = nil

	if len(calcData.Rows) > 0 {
		parts := make([]string, 0, len(calcData.Rows))
		for _, r := range calcData.Rows {
			parts = append(parts, formatRowAmountUnit(r.Amount, r.Unit))
		}
		if viewData.FormulaSummary == "" {
			viewData.FormulaSummary = strings.Join(parts, " · ")
		}
	}
}

func populateScalarViewData(
	calcData asterdoc.CalcProjectionData,
	viewData *asterviz.AbstractCalcViewData,
	decision *asterviz.ProjectionDecision,
) {
	viewData.Kind = asterviz.CalcSingleDilution
	viewData.Segments = nil
	viewData.ContainerCandidates = nil
	decision.ContainerCandidates = nil

	if len(calcData.Rows) == 1 && viewData.TargetVolumeText == "" {
		r0 := calcData.Rows[0]
		viewData.TargetVolumeText = formatRowAmountUnit(r0.Amount, r0.Unit)
	}
	if viewData.FormulaSummary == "" && len(calcData.Rows) > 0 {
		parts := make([]string, 0, len(calcData.Rows))
		for _, r := range calcData.Rows {
			parts = append(parts, fmt.Sprintf("%s %s", r.Label, formatRowAmountUnit(r.Amount, r.Unit)))
		}
		viewData.FormulaSummary = strings.Join(parts, " · ")
	}
}

func shouldRenderFormulaTable(calcData asterdoc.CalcProjectionData, viewData asterviz.AbstractCalcViewData) bool {
	if calcData.Structure == asterdoc.CalcStructureFormulaTable {
		return true
	}
	return len(viewData.Segments) == 0 && len(viewData.Components) == 0 && len(viewData.LadderSteps) == 0 && len(calcData.Rows) > 0
}

// renderFormulaCompositionTable renders authoritative formula/composition rows as a crisp
// 90/10 monochrome paper three-line table without fabricating totals or ratio bars.
func renderFormulaCompositionTable(tok theme.Tokens, title string, calcData asterdoc.CalcProjectionData, density asterviz.DensityLevel) {
	pad := float32(tok.Spacing16)
	gap := float32(tok.Spacing12)
	if density == asterviz.DensityCompact {
		pad = float32(tok.Spacing12)
		gap = float32(tok.Spacing8)
	} else if density == asterviz.DensityOperate {
		pad = float32(tok.Spacing24)
		gap = float32(tok.Spacing12)
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(pad),
		s.Background(tok.Surface),
		s.Radius(float32(tok.PanelRadius)),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Gap(gap),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing12))).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("配方构成").Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontWeight(s.Semibold),
					s.TextColor(tok.TextMuted),
				)
				ui.Text(title).Style(
					s.FontSize(float32(tok.TextSection)),
					s.FontWeight(s.Bold),
					s.TextColor(tok.Text),
				)
				if calcData.Summary != "" && density != asterviz.DensityCompact {
					ui.Text(calcData.Summary).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontFeatures("tnum"),
						s.TextColor(tok.TextMuted),
					)
				}
			})
			if len(calcData.Rows) > 0 {
				ui.Text(fmt.Sprintf("%d 项", len(calcData.Rows))).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.TextMuted),
				)
			}
		})

		if len(calcData.Rows) == 0 {
			return
		}

		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderStrong))
			if density != asterviz.DensityCompact {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(float32(tok.Spacing4), 0)).Children(func() {
					ui.Text("组分 / 参数").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted), s.Grow(1), s.MinWidth(0))
					ui.Text("用量").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted))
				})
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
			}
			for _, r := range calcData.Rows {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.Padding(float32(tok.Spacing4), 0)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text(r.Label).Style(s.FontSize(float32(tok.TextData)), s.TextColor(tok.Text))
						if density != asterviz.DensityCompact && r.Note != "" && r.Note != "参数" {
							ui.Text(r.Note).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						}
					})
					ui.Text(formatRowAmountUnit(r.Amount, r.Unit)).Style(
						s.FontSize(float32(tok.TextData)),
						s.FontWeight(s.Bold),
						s.TextColor(tok.Text),
						s.FontFeatures("tnum"),
						s.NoShrink(true),
					)
				})
			}
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderStrong))
		})
	})
}

func formatVolumeML(ml float64) string {
	if ml <= 0 {
		return "0 mL"
	}
	if ml < 0.5 {
		return fmt.Sprintf("%s µL", formatCompactFloat(ml*1000))
	}
	return fmt.Sprintf("%s mL", formatCompactFloat(ml))
}

func formatRowAmountUnit(val float64, unit string) string {
	u := asterdoc.DisplayUnit(unit)
	if u == "" {
		return formatCompactFloat(val)
	}
	return strings.TrimSpace(formatCompactFloat(val) + " " + u)
}

func formatCompactFloat(v float64) string {
	if math.Abs(v-math.Round(v)) < 1e-6 {
		return fmt.Sprintf("%.0f", math.Round(v))
	}
	s := strconv.FormatFloat(v, 'f', 2, 64)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	return s
}

func formatConcFromModule(data map[string]any, val float64) string {
	if data != nil {
		if tm, ok := data["target"].(map[string]any); ok {
			if u, ok := tm["unit"].(string); ok && strings.TrimSpace(u) != "" {
				return fmt.Sprintf("%s %s", formatCompactFloat(val), asterdoc.DisplayUnit(u))
			}
		}
	}
	return fmt.Sprintf("%s×", formatCompactFloat(val))
}

func previewModuleWithDraft(st *State, mod ModuleRef) ModuleRef {
	if st == nil || mod.ID == "" || len(st.CalcDrafts) == 0 {
		return mod
	}
	draft, ok := st.CalcDrafts[mod.ID]
	if !ok || len(draft) == 0 {
		return mod
	}
	merged := make(map[string]any, len(mod.Data)+len(draft))
	for k, v := range mod.Data {
		merged[k] = v
	}
	for k, v := range draft {
		merged[k] = v
	}
	cp := mod
	cp.Data = merged
	cp.Module = &asterdoc.Module{
		ID:   mod.ID,
		Kind: "calculator",
		Data: merged,
	}
	return cp
}

func renderCalculatorBridgeWithDensity(ctx ProjectionContext, st *State, mod ModuleRef, requested asterviz.DensityLevel) {
	tok := ctx.Layout.Tokens
	if st != nil && st.CalcRevision != nil {
		_ = st.CalcRevision.Get()
	}

	effMod := previewModuleWithDraft(st, mod)
	if irDoc := ExtractModuleDocumentIR(effMod); irDoc != nil {
		RenderManuscriptDocumentIR(ctx, irDoc, nil, nil, densityToAtomDensity(requested), nil)
		return
	}
	var prefs asterviz.UserProjectionPrefs
	if st != nil {
		prefs = st.ProjectionPrefs
	}
	// When rendering in default Body mode, allow UserProjectionPrefs.DefaultDensity
	// to take effect unless a module-specific PinnedDensity is already set.
	reqDensity := requested
	if requested == asterviz.DensityBody && asterviz.IsValidDensity(prefs.DefaultDensity) {
		reqDensity = ""
	}

	viewData, decision, calcData := BuildAbstractCalcViewData(
		docOrNil(st),
		effMod,
		reqDensity,
		ctx.Layout.ViewportWidth,
		prefs,
	)

	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		if decision.Density == asterviz.DensityMicro {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					asterviz.RenderAbstractCalculator(ui.Current(), tok, viewData)
				})
				if st != nil && mod.ID != "" {
					exp := ui.ButtonBase().Key("ms-dens-expand:"+mod.ID).Style(
						s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						s.Radius(float32(tok.ControlRadius)),
						s.Background(tok.Elevated),
					).Label("展开")
					exp.Children(func() {
						ui.Text("展开").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Accent))
					})
					exp.OnClick(func() {
						st.SetModuleDensity(mod.ID, asterviz.DensityBody)
					})
				}
			})
			return
		}

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			renderDensitySwitcherRow(tok, st, mod.ID, decision.Density, false)
			ui.Spacer()
			renderOperateTrigger(ctx, mod, "调参")
		})

		if shouldRenderFormulaTable(calcData, viewData) {
			renderFormulaCompositionTable(tok, viewData.Title, calcData, decision.Density)
		} else {
			asterviz.RenderAbstractCalculator(ui.Current(), tok, viewData)
		}
	})
}

func renderDensitySwitcherRow(tok theme.Tokens, st *State, moduleID string, active asterviz.DensityLevel, includeOperate bool) {
	if st == nil || moduleID == "" {
		return
	}
	tiers := []struct {
		level asterviz.DensityLevel
		label string
	}{
		{asterviz.DensityMicro, "微缩"},
		{asterviz.DensityCompact, "紧凑"},
		{asterviz.DensityBody, "正文"},
	}
	if includeOperate {
		tiers = append(tiers, struct {
			level asterviz.DensityLevel
			label string
		}{asterviz.DensityOperate, "操作"})
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
		for _, tier := range tiers {
			t := tier
			isAct := active == t.level
			bg := tok.Elevated
			bd := tok.BorderSubtle
			fg := tok.TextMuted
			if isAct {
				bg = tok.AccentSoftBg
				bd = tok.Accent
				fg = tok.Accent
			}
			btn := ui.ButtonBase().Key("ms-dens:"+moduleID+":"+string(t.level)).Style(
				s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(bg),
				s.BorderWidth(1),
				s.BorderColor(bd),
			).Label(t.label)
			btn.Children(func() {
				ui.Text(t.label).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(fg))
			})
			btn.OnClick(func() {
				st.SetModuleDensity(moduleID, t.level)
			})
		}
	})
}

func renderCalculatorBridgeOperate(ctx ProjectionContext, st *State, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	if st != nil && st.CalcRevision != nil {
		_ = st.CalcRevision.Get()
	}

	effMod := previewModuleWithDraft(st, mod)
	if irDoc := ExtractModuleDocumentIR(effMod); irDoc != nil {
		RenderManuscriptDocumentIR(ctx, irDoc, nil, nil, asterviz_atoms.DensityWorkspace, nil)
		return
	}
	var prefs asterviz.UserProjectionPrefs
	if st != nil {
		prefs = st.ProjectionPrefs
	}

	viewData, _, calcData := BuildAbstractCalcViewData(
		docOrNil(st),
		effMod,
		asterviz.DensityOperate,
		ctx.Layout.ViewportWidth,
		prefs,
	)

	hasDraft := st != nil && len(st.CalcDrafts[mod.ID]) > 0

	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text("默认投影密度").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			pinned := asterviz.DensityBody
			if st != nil {
				if p, ok := st.ProjectionPrefs.PinnedDensity[mod.ID]; ok && asterviz.IsValidDensity(p) {
					pinned = p
				}
			}
			renderDensitySwitcherRow(tok, st, mod.ID, pinned, true)
		})

		if shouldRenderFormulaTable(calcData, viewData) {
			renderFormulaCompositionTable(tok, viewData.Title, calcData, asterviz.DensityOperate)
		} else {
			asterviz.RenderAbstractCalculator(ui.Current(), tok, viewData)
		}

		if st != nil && st.IsRunLocked {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Gap(float32(tok.Spacing8)),
				s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.Elevated),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
			).Children(func() {
				geo.StatusGlyph(tok.Tokens, geo.StatusLocked, geo.WithStatusSize(14), geo.WithStatusLabel("已锁定"))
				ui.Text("已锁定执行快照（plan_snapshot），仅支持只读预览，禁止修改方案参数。").Style(
					s.FontSize(float32(tok.TextMeta)),
					s.TextColor(tok.TextMuted),
				)
			})
		}

		// Authoritative parameter adjusters backed by the module's real fields.
		renderOperateAuthoritativeControls(tok, st, effMod, calcData)

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			if hasDraft {
				cancelBtn := ui.ButtonBase().Key("ms-calc-cancel:"+mod.ID).Style(
					s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					s.Radius(float32(tok.ControlRadius)),
					s.Background(tok.Elevated),
					s.BorderWidth(1),
					s.BorderColor(tok.BorderSubtle),
				).Label("取消预览")
				cancelBtn.Children(func() {
					ui.Text("取消预览").Style(s.FontSize(float32(tok.TextData)), s.TextColor(tok.Text))
				})
				cancelBtn.OnClick(func() {
					st.CancelCalcDraft(mod.ID)
				})
			}
			ui.Spacer()
			applyBtn := ui.ButtonBase().Key("ms-calc-apply:"+mod.ID).Style(
				s.Padding(float32(tok.Spacing8), float32(tok.Spacing16)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.Accent),
			).Label("应用到方案")
			applyBtn.Children(func() {
				ui.Text("应用到方案").Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.AccentText))
			})
			applyBtn.OnClick(func() {
				if st != nil {
					_ = st.CommitCalcDraft(mod.ID)
				}
			})
		})
	})
}

func renderOperateAuthoritativeControls(tok theme.Tokens, st *State, mod ModuleRef, calcData asterdoc.CalcProjectionData) {
	if st == nil || mod.Data == nil {
		return
	}
	mode, _ := mod.Data["mode"].(string)
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing12)),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.Elevated),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		ui.Text("参数调节（预览草稿，点击「应用到方案」写回文档）").Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontWeight(s.Semibold),
			s.TextColor(tok.TextMuted),
		)

		switch mode {
		case "dilution":
			curVol := calcData.TargetVolumeML
			if curVol <= 0 {
				curVol = 10
			}
			presets := []float64{5, 8, 10, 20, 50}
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("目标总体积").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				for _, pv := range presets {
					v := pv
					lbl := fmt.Sprintf("%s mL", formatCompactFloat(v))
					isSel := math.Abs(curVol-v) < 1e-4
					btn := ui.ButtonBase().Key("ms-dil-vol:"+mod.ID+":"+lbl).Style(
						s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						s.Radius(float32(tok.ControlRadius)),
						s.Background(func() s.Color {
							if isSel {
								return tok.AccentSoftBg
							}
							return tok.Surface
						}),
						s.BorderWidth(1),
						s.BorderColor(func() s.Color {
							if isSel {
								return tok.Accent
							}
							return tok.BorderSubtle
						}),
					).Label(lbl)
					btn.Children(func() {
						ui.Text(lbl).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.Text))
					})
					btn.OnClick(func() {
						st.SetCalcDraft(mod.ID, map[string]any{
							"final_volume": map[string]any{"value": v, "unit": "mL"},
						})
					})
				}
			})

		case "group_mastermix":
			curPerWell := 200.0
			curUnit := "uL"
			if vpu, ok := mod.Data["volume_per_unit"].(map[string]any); ok {
				if v, ok := asFloat(vpu["value"]); ok && v > 0 {
					curPerWell = v
				}
				if u, ok := vpu["unit"].(string); ok && u != "" {
					curUnit = u
				}
			}
			presets := []float64{100, 200, 500, 1000}
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("每孔体系").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				for _, pv := range presets {
					v := pv
					lbl := fmt.Sprintf("%s %s", formatCompactFloat(v), asterdoc.DisplayUnit(curUnit))
					isSel := math.Abs(curPerWell-v) < 1e-4
					btn := ui.ButtonBase().Key("ms-mm-vpu:"+mod.ID+":"+lbl).Style(
						s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						s.Radius(float32(tok.ControlRadius)),
						s.Background(func() s.Color {
							if isSel {
								return tok.AccentSoftBg
							}
							return tok.Surface
						}),
						s.BorderWidth(1),
						s.BorderColor(func() s.Color {
							if isSel {
								return tok.Accent
							}
							return tok.BorderSubtle
						}),
					).Label(lbl)
					btn.Children(func() {
						ui.Text(lbl).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.Text))
					})
					btn.OnClick(func() {
						st.SetCalcDraft(mod.ID, map[string]any{
							"volume_per_unit": map[string]any{"value": v, "unit": curUnit},
						})
					})
				}
			})

		default:
			// Formula rows (e.g. Biofilm 4.32 mL / 21.6 µL / 43.2 µL): scale factor presets.
			if rawRows, ok := mod.Data["rows"].([]any); ok && len(rawRows) > 0 {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text("配液规模").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					for _, scale := range []struct {
						mult  float64
						label string
					}{
						{0.5, "0.5× 减半"},
						{1.0, "1× 原方案"},
						{2.0, "2× 倍增"},
					} {
						sc := scale
						btn := ui.ButtonBase().Key("ms-scale:"+mod.ID+":"+sc.label).Style(
							s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
							s.Radius(float32(tok.ControlRadius)),
							s.Background(tok.Surface),
							s.BorderWidth(1),
							s.BorderColor(tok.BorderSubtle),
						).Label(sc.label)
						btn.Children(func() {
							ui.Text(sc.label).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.Text))
						})
						btn.OnClick(func() {
							if sc.mult == 1.0 {
								st.CancelCalcDraft(mod.ID)
								return
							}
							baseRows, _ := mod.Data["rows"].([]any)
							if origMod := findModuleInDoc(st.Doc, mod.ID); origMod != nil {
								if r2, ok := origMod.Data["rows"].([]any); ok {
									baseRows = r2
								}
							}
							scaled := make([]any, 0, len(baseRows))
							for _, item := range baseRows {
								rm, ok := item.(map[string]any)
								if !ok {
									continue
								}
								cp := make(map[string]any, len(rm))
								for k, v := range rm {
									cp[k] = v
								}
								if val, ok := asFloat(rm["value"]); ok {
									cp["value"] = math.Round(val*sc.mult*1000) / 1000
								}
								scaled = append(scaled, cp)
							}
							st.SetCalcDraft(mod.ID, map[string]any{"rows": scaled})
						})
					}
				})
			}
		}
	})
}

func findModuleInDoc(doc *asterdoc.Document, moduleID string) *asterdoc.Module {
	if doc == nil || moduleID == "" {
		return nil
	}
	for i := range doc.Modules {
		if doc.Modules[i].ID == moduleID {
			return &doc.Modules[i]
		}
	}
	return nil
}

func docOrNil(st *State) *asterdoc.Document {
	if st == nil {
		return nil
	}
	return st.Doc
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

// RenderSharedEditorialScene routes an AsterCore InteractiveScene through the shared
// AsterCore/vizui semantic projection dispatcher using AsterLab's active LayoutContext.
func RenderSharedEditorialScene(ctx ProjectionContext, st *vizui.SceneCardState, density coreviz.DensityLevel) bool {
	return vizui.RenderEditorialProjection(
		ctx.Layout.Tokens.Tokens,
		st,
		density,
		ctx.Layout.Mobile,
		vizui.ProjectionRenderOpts{EmbeddedInManuscript: true},
	)
}

// RenderSharedCoauthorSheet renders any declarative Composition Tree InteractiveScene
// in calm reading mode with in-place human co-authoring (0 LLM calls).
func RenderSharedCoauthorSheet(ctx ProjectionContext, st *vizui.SceneCardState) {
	vizui.RenderCoauthorSheet(
		ctx.Layout.Tokens.Tokens,
		st,
		ctx.Layout.Mobile,
		ctx.Layout.ViewportWidth,
	)
}

// RenderSharedEditorialTree renders any declarative Composition Tree InteractiveScene
// on a calm Layer 4 Editorial sheet using AsterLab's active LayoutContext.
func RenderSharedEditorialTree(ctx ProjectionContext, st *vizui.SceneCardState) {
	vizui.RenderEditorialTree(
		ctx.Layout.Tokens.Tokens,
		st,
		ctx.Layout.Mobile,
		ctx.Layout.ViewportWidth,
	)
}

// RenderSharedManuscriptStep renders a Layer 4 mixed-density Scientific Manuscript step
// via the shared AsterCore/vizui budget-driven Editorial renderer.
func RenderSharedManuscriptStep(
	ctx ProjectionContext,
	dilutionSt *vizui.SceneCardState,
	allocSt *vizui.SceneCardState,
	timeline coreviz.TimelineStripData,
) {
	vizui.RenderManuscriptStep(
		ctx.Layout.Tokens.Tokens,
		ctx.Layout.Mobile,
		ctx.Layout.ViewportWidth,
		dilutionSt,
		allocSt,
		timeline,
	)
}

// ExtractModuleDocumentIR decodes a compiled ir.DocumentIR attached to a Manuscript
// module via Data["ir"], Data["document_ir"], Data["ir_json"], or directly in Data.
func ExtractModuleDocumentIR(mod ModuleRef) *ir.DocumentIR {
	if len(mod.Data) == 0 && mod.Module != nil {
		mod.Data = mod.Module.Data
	}
	if len(mod.Data) == 0 {
		return nil
	}
	for _, key := range []string{"document_ir", "ir", "ir_json"} {
		raw, ok := mod.Data[key]
		if !ok || raw == nil {
			continue
		}
		if doc := coerceDocumentIR(raw); doc != nil {
			return doc
		}
	}
	if _, hasRoot := mod.Data["root"]; hasRoot {
		if _, hasNodes := mod.Data["nodes"]; hasNodes {
			return coerceDocumentIR(mod.Data)
		}
	}
	return nil
}

func coerceDocumentIR(raw any) *ir.DocumentIR {
	switch v := raw.(type) {
	case *ir.DocumentIR:
		if v != nil && v.Root != "" && len(v.Nodes) > 0 && v.Nodes[v.Root] != nil {
			return v
		}
	case ir.DocumentIR:
		if v.Root != "" && len(v.Nodes) > 0 && v.Nodes[v.Root] != nil {
			cp := v
			return &cp
		}
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" || trimmed[0] != '{' {
			return nil
		}
		var doc ir.DocumentIR
		if json.Unmarshal([]byte(trimmed), &doc) == nil && doc.Root != "" && len(doc.Nodes) > 0 && doc.Nodes[doc.Root] != nil {
			return &doc
		}
	case []byte:
		var doc ir.DocumentIR
		if json.Unmarshal(v, &doc) == nil && doc.Root != "" && len(doc.Nodes) > 0 && doc.Nodes[doc.Root] != nil {
			return &doc
		}
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return nil
		}
		var doc ir.DocumentIR
		if json.Unmarshal(b, &doc) == nil && doc.Root != "" && len(doc.Nodes) > 0 && doc.Nodes[doc.Root] != nil {
			return &doc
		}
	}
	return nil
}

func densityToAtomDensity(d asterviz.DensityLevel) asterviz_atoms.Density {
	switch d {
	case asterviz.DensityMicro:
		return asterviz_atoms.DensityChip
	case asterviz.DensityCompact:
		return asterviz_atoms.DensityCompact
	case asterviz.DensityOperate:
		return asterviz_atoms.DensityWorkspace
	default:
		return asterviz_atoms.DensityBody
	}
}

func renderDocumentIRBridge(ctx ProjectionContext, mod ModuleRef, density asterviz.DensityLevel) {
	irDoc := ExtractModuleDocumentIR(mod)
	if irDoc == nil {
		return
	}
	RenderManuscriptDocumentIR(ctx, irDoc, nil, nil, densityToAtomDensity(density), nil)
}

// RenderManuscriptDocumentIR routes a compiled ir.DocumentIR live through
// asterviz.RenderDynamicDocumentIR using AsterLab's active LayoutContext so
// Manuscript and Chat share the exact same asterviz_atoms rendering engine.
func RenderManuscriptDocumentIR(
	ctx ProjectionContext,
	doc *ir.DocumentIR,
	rt *corevizrt.Runtime,
	eng *docengine.Engine,
	density asterviz_atoms.Density,
	l3Renderer asterviz.L3BlockRendererFunc,
	opts ...asterviz_atoms.RenderOption,
) ui.Element {
	if rt == nil && doc != nil {
		adapter := corevizrt.NewLiveDocAdapter(eng)
		if built, err := corevizrt.NewRuntime(doc, nil, adapter); err == nil {
			rt = built
		} else {
			rt = &corevizrt.Runtime{Doc: doc}
		}
	}
	return asterviz.RenderDynamicDocumentIR(
		doc,
		rt,
		eng,
		ctx.Layout.Tokens.Tokens,
		density,
		l3Renderer,
		opts...,
	)
}
