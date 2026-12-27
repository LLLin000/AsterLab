package tools

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"asterlab-mygo-prototype/internal/theme"
	"github.com/LLLin000/AsterCore/scimath"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/geo"
)

// MasterMixComponent describes one single-reaction component row in the PCR MasterMix calculator.
type MasterMixComponent struct {
	Name       string
	PerWellUL  string
	IsTemplate bool
}

// BenchCalcState holds inputs for the 4-in-1 wet-lab bench calculator.
type BenchCalcState struct {
	Mode int // 0=摩尔配母液, 1=带单位稀释, 2=细胞计数铺板, 3=PCR 预混液

	// Mode 0: Molar stock prep (m = C * V * MW)
	SoluteName string
	MolarConc  string
	MolarUnit  string // M, mM, uM
	MolVol     string
	MolVolUnit string // mL, uL
	MolWeight  string // g/mol

	// Mode 1: Unit-aware C1*V1 = C2*V2 dilution
	DilName      string
	DilStockVal  string
	DilStockUnit string // M, mM, uM, nM, mg/mL, ug/mL, ng/mL
	DilFinalVal  string
	DilFinalUnit string
	DilFinalVol  string
	DilVolUnit   string // mL, uL

	// Mode 2: Cell seeding density calculator
	CellName      string
	CellStock     string // e.g. "120"
	CellStockUnit string // "×10⁴/mL", "×10⁶/mL"
	CellsPerWell  string // e.g. "5000"
	WellCount     string // e.g. "24"
	VolPerWellUL  string // e.g. "500"
	CellExcessPct string // e.g. "15"

	// Mode 3: PCR MasterMix scaling
	MMTitle      string
	MMReactions  string
	MMExcessPct  string
	MMComponents []MasterMixComponent
}

func defaultBenchCalcState() BenchCalcState {
	return BenchCalcState{
		Mode:          0,
		SoluteName:    "万古霉素母液",
		MolarConc:     "10",
		MolarUnit:     "mM",
		MolVol:        "5",
		MolVolUnit:    "mL",
		MolWeight:     "1449.25",
		DilName:       "VEGF 刺激工作液",
		DilStockVal:   "100",
		DilStockUnit:  "ug/mL",
		DilFinalVal:   "50",
		DilFinalUnit:  "ng/mL",
		DilFinalVol:   "4",
		DilVolUnit:    "mL",
		CellName:      "HUVEC 原代细胞",
		CellStock:     "120",
		CellStockUnit: "×10⁴/mL",
		CellsPerWell:  "15000",
		WellCount:     "12",
		VolPerWellUL:  "500",
		CellExcessPct: "15",
		MMTitle:       "RT-qPCR SYBR 预混体系 (20 µL)",
		MMReactions:   "24",
		MMExcessPct:   "15",
		MMComponents: []MasterMixComponent{
			{Name: "2× SYBR Green Premix", PerWellUL: "10"},
			{Name: "正向引物 (10 µM)", PerWellUL: "0.8"},
			{Name: "反向引物 (10 µM)", PerWellUL: "0.8"},
			{Name: "无核酸酶水", PerWellUL: "6.4"},
			{Name: "cDNA 模板（每孔单独加）", PerWellUL: "2.0", IsTemplate: true},
		},
	}
}

func (w *Workspace) ensureBenchCalcInit() {
	if w.BenchCalc.MolarUnit == "" {
		w.BenchCalc = defaultBenchCalcState()
	}
}

// ComputeMolarStock calculates solute mass in mg from target molarity, volume and MW.
// Delegates stoichiometry and unit conversions directly to AsterCore/scimath.
func ComputeMolarStock(concVal float64, concUnit string, volVal float64, volUnit string, mw float64) (massMg float64, volML float64, warn string, err error) {
	dC, _, okC := scimath.DimensionOf(concUnit)
	dV, _, okV := scimath.DimensionOf(volUnit)
	if !okC || dC != scimath.DimMolarConc || !okV || dV != scimath.DimVolume || concVal <= 0 || volVal <= 0 || mw <= 0 {
		return 0, 0, "", fmt.Errorf("请输入大于 0 的目标浓度、配制体积与分子量 (MW)")
	}
	concMM, okCConv, _ := scimath.Convert(concVal, concUnit, "mM")
	volML, okVConv, _ := scimath.Convert(volVal, volUnit, "mL")
	if !okCConv || !okVConv {
		return 0, 0, "", fmt.Errorf("请输入大于 0 的目标浓度、配制体积与分子量 (MW)")
	}
	res := scimath.ComputeMolarity(scimath.MolarityInput{
		Mode:       "mass_from_molarity",
		MWGPerMol:  mw,
		MolarityMM: concMM,
		VolumeML:   volML,
	})
	if !res.Valid {
		return 0, 0, "", fmt.Errorf("%s", res.Error)
	}
	massMg = res.MassMG
	if massMg < 1.0 && massMg > 0 {
		factor := 2.0 / massMg
		suggestedVol := volML * factor
		warn = fmt.Sprintf("称量量不足 1 mg 易受分析天平误差影响：建议称取 2.00 mg 溶于 %.2f mL 配成 %.4g× 浓缩母液后再稀释", suggestedVol, factor)
	}
	return massMg, volML, warn, nil
}

// ComputeUnitDilution solves C1*V1 = C2*V2 cleanly across mismatched molar or mass-concentration units.
// Delegates unit conversion and dilution math directly to AsterCore/scimath.
func ComputeUnitDilution(c1 float64, c1Unit string, c2 float64, c2Unit string, v2 float64, v2Unit string) (v1Out float64, dilOut float64, unitOut string, err error) {
	if c1 <= 0 || c2 <= 0 || v2 <= 0 {
		return 0, 0, "", fmt.Errorf("浓度与终体积必须大于 0")
	}
	dV, _, okV := scimath.DimensionOf(v2Unit)
	if !okV || dV != scimath.DimVolume {
		return 0, 0, "", fmt.Errorf("不支持的体积单位 %s", v2Unit)
	}
	d1, _, ok1 := scimath.DimensionOf(c1Unit)
	d2, _, ok2 := scimath.DimensionOf(c2Unit)
	sameMolar := ok1 && ok2 && d1 == scimath.DimMolarConc && d2 == scimath.DimMolarConc
	sameMass := ok1 && ok2 && d1 == scimath.DimMassConc && d2 == scimath.DimMassConc
	if !sameMolar && !sameMass {
		return 0, 0, "", fmt.Errorf("母液单位 (%s) 与终浓度单位 (%s) 维度不一致，请同选摩尔浓度或同选质量浓度", c1Unit, c2Unit)
	}
	c2InC1, convErr := scimath.ConvertConcWithMW(c2, c2Unit, c1Unit, 0)
	if convErr != nil {
		return 0, 0, "", convErr
	}
	if c2InC1/c1 > 1.0+1e-9 {
		return 0, 0, "", fmt.Errorf("目标终浓度不能高于母液浓度")
	}
	ratioDenom := c1 / c2InC1
	if ratioDenom < 1.0 {
		ratioDenom = 1.0
	}
	v2UL, _, _ := scimath.Convert(v2, v2Unit, "uL")
	rd := scimath.ComputeRatioDilution(scimath.RatioDilutionInput{
		RatioDenom:        ratioDenom,
		VolumePerTargetUL: v2UL,
		TargetCount:       1,
		OveragePct:        0,
	})
	if !rd.Valid {
		return 0, 0, "", fmt.Errorf("%s", rd.ErrorMsg)
	}
	v1Out, _, _ = scimath.Convert(rd.StockVolumeUL, "uL", v2Unit)
	dilOut, _, _ = scimath.Convert(rd.DiluentVolumeUL, "uL", v2Unit)
	if dilOut < 0 {
		dilOut = 0
	}
	return v1Out, dilOut, v2Unit, nil
}

// ComputeCellSeeding calculates suspension volume & extra medium for cell seeding across N wells.
// Delegates directly to scimath.ComputeCellSeeding.
func ComputeCellSeeding(stock float64, stockUnit string, cellsPerWell, wells, volPerWellUL, excessPct float64) (suspML float64, mediaML float64, totalML float64, err error) {
	if stock <= 0 || cellsPerWell <= 0 || wells <= 0 || volPerWellUL <= 0 || excessPct < 0 {
		return 0, 0, 0, fmt.Errorf("请输入合法的细胞密度、孔数、单孔体积与余量百分比")
	}
	cellsPerML := stock * 1e4
	if stockUnit == "×10⁶/mL" {
		cellsPerML = stock * 1e6
	}
	targetWells := int(math.Round(wells))
	cpw := cellsPerWell
	vpw := volPerWellUL
	if math.Abs(wells-float64(targetWells)) > 1e-9 || targetWells <= 0 {
		targetWells = 1
		cpw = cellsPerWell * wells
		vpw = volPerWellUL * wells
	}
	res := scimath.ComputeCellSeeding(scimath.CellSeedingInput{
		TargetCellsPerWell:    cpw,
		VolumePerWellUL:       vpw,
		TargetWellCount:       targetWells,
		OveragePct:            excessPct,
		ActualStockCellsPerML: &cellsPerML,
	})
	switch res.Readiness {
	case scimath.OpReadinessReady:
		if res.StockSuspensionUL != nil && res.MediaVolumeUL != nil {
			suspML = *res.StockSuspensionUL / 1000.0
			mediaML = *res.MediaVolumeUL / 1000.0
		}
		totalML = res.TotalSuspensionUL / 1000.0
		if mediaML < 0 {
			mediaML = 0
		}
		return suspML, mediaML, totalML, nil
	case scimath.OpReadinessInvalidTooDilute:
		stockML := 0.0
		if res.StockSuspensionUL != nil {
			stockML = *res.StockSuspensionUL / 1000.0
		}
		return 0, 0, 0, fmt.Errorf("所需细胞悬液 (%.2f mL) 超出总体系 (%.2f mL)，请离心重悬提高原悬液密度", stockML, res.TotalSuspensionUL/1000.0)
	default:
		return 0, 0, 0, fmt.Errorf("%s", res.ErrorMsg)
	}
}

// MasterMixRow summarizes one scaled reagent volume for PCR MasterMix prep.
type MasterMixRow struct {
	Name       string
	PerWellUL  float64
	TotalUL    float64
	IsTemplate bool
}

// ComputeMasterMix scales each per-reaction component by N * (1 + excessPct/100).
// Delegates directly to scimath.EvalMasterMix.
func ComputeMasterMix(reactions, excessPct float64, comps []MasterMixComponent) (rows []MasterMixRow, masterMixUL, singleReactionUL float64, err error) {
	if reactions <= 0 || excessPct < 0 {
		return nil, 0, 0, fmt.Errorf("反应孔数必须大于 0 且余量不能为负")
	}
	scComps := make([]scimath.MasterMixComponent, 0, len(comps))
	singleSum := 0.0
	for i, cp := range comps {
		name := strings.TrimSpace(cp.Name)
		v, pErr := strconv.ParseFloat(strings.TrimSpace(cp.PerWellUL), 64)
		if name == "" || pErr != nil || v <= 0 {
			continue
		}
		singleSum += v
		scComps = append(scComps, scimath.MasterMixComponent{
			ID:                   fmt.Sprintf("mm-%d", i),
			Name:                 name,
			Mode:                 scimath.MasterMixModeFixedVol,
			StepOrder:            i + 1,
			PerRxnUL:             v,
			ExcludeFromMasterMix: cp.IsTemplate,
		})
	}
	if len(scComps) == 0 {
		return nil, 0, 0, fmt.Errorf("请至少填妥一行有效体系组分及体积")
	}
	rxnCount := int(math.Round(reactions))
	ovPct := excessPct
	if math.Abs(reactions-float64(rxnCount)) > 1e-9 || rxnCount < 1 {
		scale := reactions * (1.0 + excessPct/100.0)
		rxnCount = 1
		if scale >= 1.0 {
			ovPct = (scale - 1.0) * 100.0
		} else {
			ovPct = 0
			for i := range scComps {
				scComps[i].PerRxnUL *= scale
			}
			singleSum *= scale
		}
	}
	plan := scimath.EvalMasterMix(scimath.MasterMixInput{
		ReactionCount: rxnCount,
		ReactionVolUL: singleSum,
		OveragePct:    ovPct,
		Components:    scComps,
	})
	if plan.BlockingErr != "" {
		return nil, 0, 0, fmt.Errorf("%s", plan.BlockingErr)
	}
	rows = make([]MasterMixRow, 0, len(plan.Rows))
	for _, r := range plan.Rows {
		rows = append(rows, MasterMixRow{
			Name:       r.Name,
			PerWellUL:  r.PerRxnUL,
			TotalUL:    r.TotalUL,
			IsTemplate: r.ExcludeFromMasterMix,
		})
	}
	return rows, plan.MasterMixTotalUL, plan.TotalRxnBudgetUL, nil
}

func formatScaledVolume(valML float64) string {
	if valML < 0.1 {
		return fmt.Sprintf("%.2f µL (%.4f mL)", valML*1000.0, valML)
	}
	return fmt.Sprintf("%.3f mL (%.1f µL)", valML, valML*1000.0)
}

func benchUnitSelect(w *Workspace, key string, ptr *string, opts []string, width float32, onChange func()) {
	sig := w.pool().String(key, ptr)
	selectOpts := make([]components.SelectOption[string], len(opts))
	for i, o := range opts {
		selectOpts[i] = components.SelectOption[string]{Value: o, Label: normalizeDisplayMicroUnits(o)}
	}
	ui.Watch(sig.Get, func(cur, _ string) {
		*ptr = cur
		if onChange != nil {
			onChange()
		}
	})
	ui.Box().Style(style.Width(width)).Children(func() {
		components.Select(sig, selectOpts).Style(style.Width(style.Fill))
	})
}

func dilutionView(w *Workspace, tok theme.Tokens) {
	w.ensureBenchCalcInit()
	st := &w.BenchCalc
	resRev := ui.NewSignal[uint64](0)
	bumpRes := func() {
		resRev.Update(func(n uint64) uint64 { return n + 1 })
	}

	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Text("实验台速算").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.NoShrink(true))
		ui.Spacer()
		modeSig := ui.NewSignal(st.Mode)
		ui.Watch(modeSig.Get, func(cur, _ int) {
			if cur != st.Mode {
				st.Mode = cur
				w.Invalidate()
			}
		})
		components.Tabs(modeSig, []string{"摩尔配母液", "单位稀释", "细胞铺板", "PCR 预混液"}, components.TabsSegmented)
	})
	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

	var insertBlock map[string]any
	idSuffix := fmt.Sprintf("bench-%d", time.Now().Unix()%100000)

	switch st.Mode {
	case 0:
		bindBenchTextBox := func(key string, sig *ui.Signal[string], dst *string, opts ...components.TextBoxOptions) {
			var opt components.TextBoxOptions
			if len(opts) > 0 {
				opt = opts[0]
			}
			el := components.TextBox(sig, opt)
			el.Key(key)
			guardTextInputIME(el)
			el.OnChange(func() {
				if ui.Untrack(el.Composing) {
					return
				}
				*dst = sig.Peek()
				bumpRes()
			})
		}
		soluteSig := w.pool().String("bc-solute", &st.SoluteName)
		mwSig := w.pool().String("bc-mw", &st.MolWeight)
		concSig := w.pool().String("bc-molar-conc", &st.MolarConc)
		volSig := w.pool().String("bc-molar-vol", &st.MolVol)
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("溶质 / 药物名称").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				bindBenchTextBox("bc-solute", soluteSig, &st.SoluteName, components.TextBoxOptions{Placeholder: "如 万古霉素"})
			})
			ui.Column().Style(style.Width(float32(tok.Spacing48)*2.5), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("分子量 MW (g/mol)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				bindBenchTextBox("bc-mw", mwSig, &st.MolWeight, components.TextBoxOptions{Placeholder: "如 1449.25"})
			})
		})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("目标母液摩尔浓度").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						bindBenchTextBox("bc-molar-conc", concSig, &st.MolarConc)
					})
					benchUnitSelect(w, "bc-molar-unit", &st.MolarUnit, []string{"M", "mM", "uM"}, float32(tok.Spacing48)*1.7, bumpRes)
				})
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("配制终体积").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						bindBenchTextBox("bc-molar-vol", volSig, &st.MolVol)
					})
					benchUnitSelect(w, "bc-molvol-unit", &st.MolVolUnit, []string{"mL", "uL"}, float32(tok.Spacing48)*1.7, bumpRes)
				})
			})
		})
		ui.DynamicOn(resRev.Get, func(uint64) {
			cVal, _ := strconv.ParseFloat(strings.TrimSpace(st.MolarConc), 64)
			vVal, _ := strconv.ParseFloat(strings.TrimSpace(st.MolVol), 64)
			mwVal, _ := strconv.ParseFloat(strings.TrimSpace(st.MolWeight), 64)
			massMg, volML, warn, err := ComputeMolarStock(cVal, st.MolarUnit, vVal, st.MolVolUnit, mwVal)
			renderBenchResultBox(tok, err, warn, func() {
				massStr := fmt.Sprintf("%.2f mg", massMg)
				if massMg >= 1000 {
					massStr = fmt.Sprintf("%.3f g (%.1f mg)", massMg/1000.0, massMg)
				} else if massMg < 1 {
					massStr = fmt.Sprintf("%.3f mg (%.1f µg)", massMg, massMg*1000.0)
				}
				ui.Textf("精确称取 %s → 溶于 %s %s 定容（m = C·V·MW）", massStr, st.MolVol, normalizeDisplayMicroUnits(st.MolVolUnit)).
					Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
				_ = volML
			}, "插入配液表到设计", func() {
				insertBlock = map[string]any{
					"kind": "param_table", "id": idSuffix + "-mol", "schema": 1,
					"title": strings.TrimSpace(st.SoluteName) + " 母液配制参数",
					"rows": []any{
						map[string]any{"key": "stock_conc", "label": "目标母液浓度", "value": cVal, "unit": st.MolarUnit},
						map[string]any{"key": "prep_vol", "label": "定容体积", "value": vVal, "unit": st.MolVolUnit},
						map[string]any{"key": "solute_mass", "label": "应称取溶质质量", "value": math.Round(massMg*1000) / 1000, "unit": "mg"},
					},
				}
				w.insertBlockToDesign(insertBlock)
				w.Invalidate()
			})
		})

	case 1:
		bindBenchTextBox := func(key string, sig *ui.Signal[string], dst *string, opts ...components.TextBoxOptions) {
			var opt components.TextBoxOptions
			if len(opts) > 0 {
				opt = opts[0]
			}
			el := components.TextBox(sig, opt)
			el.Key(key)
			guardTextInputIME(el)
			el.OnChange(func() {
				if ui.Untrack(el.Composing) {
					return
				}
				*dst = sig.Peek()
				bumpRes()
			})
		}
		dilNameSig := w.pool().String("bc-dil-name", &st.DilName)
		dilStockSig := w.pool().String("bc-dil-stock", &st.DilStockVal)
		dilFinalSig := w.pool().String("bc-dil-final", &st.DilFinalVal)
		dilVolSig := w.pool().String("bc-dil-vol", &st.DilFinalVol)
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*4), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("试剂 / 工作液名称").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				bindBenchTextBox("bc-dil-name", dilNameSig, &st.DilName)
			})
		})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("母液浓度 (C₁)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						bindBenchTextBox("bc-dil-stock", dilStockSig, &st.DilStockVal)
					})
					benchUnitSelect(w, "bc-dil-stock-u", &st.DilStockUnit, []string{"mg/mL", "ug/mL", "ng/mL", "M", "mM", "uM", "nM"}, float32(tok.Spacing48)*2.1, bumpRes)
				})
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("目标终浓度 (C₂)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						bindBenchTextBox("bc-dil-final", dilFinalSig, &st.DilFinalVal)
					})
					benchUnitSelect(w, "bc-dil-final-u", &st.DilFinalUnit, []string{"mg/mL", "ug/mL", "ng/mL", "M", "mM", "uM", "nM"}, float32(tok.Spacing48)*2.1, bumpRes)
				})
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("配制终体积 (V₂)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						bindBenchTextBox("bc-dil-vol", dilVolSig, &st.DilFinalVol)
					})
					benchUnitSelect(w, "bc-dil-vol-u", &st.DilVolUnit, []string{"mL", "uL"}, float32(tok.Spacing48)*1.6, bumpRes)
				})
			})
		})
		ui.DynamicOn(resRev.Get, func(uint64) {
			c1, _ := strconv.ParseFloat(strings.TrimSpace(st.DilStockVal), 64)
			c2, _ := strconv.ParseFloat(strings.TrimSpace(st.DilFinalVal), 64)
			v2, _ := strconv.ParseFloat(strings.TrimSpace(st.DilFinalVol), 64)
			v1, dilVol, vUnit, err := ComputeUnitDilution(c1, st.DilStockUnit, c2, st.DilFinalUnit, v2, st.DilVolUnit)
			var ratio *benchRatioSpec
			if err == nil && (v1+dilVol) > 0 {
				tot := v1 + dilVol
				ratio = &benchRatioSpec{
					segments: []geo.RatioSegment{
						{Fraction: float32(v1 / tot), Color: tok.Accent, Label: "母液"},
						{Fraction: float32(dilVol / tot), Color: tok.BorderStrong, Label: "稀释液"},
					},
					label: fmt.Sprintf("母液 %.1f%% · 稀释液 %.1f%%", (v1/tot)*100.0, (dilVol/tot)*100.0),
				}
			}
			renderBenchResultBoxWithRatio(tok, err, "", ratio, func() {
				v1UL := v1
				if vUnit == "mL" {
					v1UL = v1 * 1000.0
				}
				dispVUnit := normalizeDisplayMicroUnits(vUnit)
				ui.Textf("吸取母液：%.4g %s（%.2f µL） · 补加稀释液：%.4g %s", v1, dispVUnit, v1UL, dilVol, dispVUnit).
					Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
			}, "插入稀释计算器到设计", func() {
				w.insertBlockToDesign(map[string]any{
					"kind":         "calculator",
					"id":           idSuffix + "-dil",
					"schema":       1,
					"title":        firstNonEmptyBench(st.DilName, "工作液稀释配液"),
					"mode":         "dilution",
					"stock":        map[string]any{"value": c1, "unit": st.DilStockUnit},
					"target":       map[string]any{"value": c2, "unit": st.DilFinalUnit},
					"final_volume": map[string]any{"value": v2, "unit": st.DilVolUnit},
				})
				w.Invalidate()
			})
		})

	case 2:
		bindBenchTextBox := func(key string, sig *ui.Signal[string], dst *string, opts ...components.TextBoxOptions) {
			var opt components.TextBoxOptions
			if len(opts) > 0 {
				opt = opts[0]
			}
			el := components.TextBox(sig, opt)
			el.Key(key)
			guardTextInputIME(el)
			el.OnChange(func() {
				if ui.Untrack(el.Composing) {
					return
				}
				*dst = sig.Peek()
				bumpRes()
			})
		}
		cellNameSig := w.pool().String("bc-cell-name", &st.CellName)
		cellStockSig := w.pool().String("bc-cell-stock", &st.CellStock)
		cpwSig := w.pool().String("bc-cell-cpw", &st.CellsPerWell)
		wcSig := w.pool().String("bc-cell-wc", &st.WellCount)
		vpwSig := w.pool().String("bc-cell-vpw", &st.VolPerWellUL)
		exSig := w.pool().String("bc-cell-ex", &st.CellExcessPct)
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("细胞名称").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				bindBenchTextBox("bc-cell-name", cellNameSig, &st.CellName)
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("计数原始细胞密度").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						bindBenchTextBox("bc-cell-stock", cellStockSig, &st.CellStock)
					})
					benchUnitSelect(w, "bc-cell-stock-u", &st.CellStockUnit, []string{"×10⁴/mL", "×10⁶/mL"}, float32(tok.Spacing48)*2.1, bumpRes)
				})
			})
		})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*2.5), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("目标细胞数 / 孔").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				bindBenchTextBox("bc-cell-cpw", cpwSig, &st.CellsPerWell)
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*2), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("铺板孔数").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				bindBenchTextBox("bc-cell-wc", wcSig, &st.WellCount)
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*2.2), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("每孔体系 (µL)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				bindBenchTextBox("bc-cell-vpw", vpwSig, &st.VolPerWellUL)
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*2), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("移液余量 (%)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				bindBenchTextBox("bc-cell-ex", exSig, &st.CellExcessPct)
			})
		})
		ui.DynamicOn(resRev.Get, func(uint64) {
			cs, _ := strconv.ParseFloat(strings.TrimSpace(st.CellStock), 64)
			cpw, _ := strconv.ParseFloat(strings.TrimSpace(st.CellsPerWell), 64)
			wc, _ := strconv.ParseFloat(strings.TrimSpace(st.WellCount), 64)
			vpw, _ := strconv.ParseFloat(strings.TrimSpace(st.VolPerWellUL), 64)
			ex, _ := strconv.ParseFloat(strings.TrimSpace(st.CellExcessPct), 64)
			suspML, mediaML, totalML, err := ComputeCellSeeding(cs, st.CellStockUnit, cpw, wc, vpw, ex)
			var ratio *benchRatioSpec
			if err == nil && (suspML+mediaML) > 0 {
				tot := suspML + mediaML
				ratio = &benchRatioSpec{
					segments: []geo.RatioSegment{
						{Fraction: float32(suspML / tot), Color: tok.Accent, Label: "细胞悬液"},
						{Fraction: float32(mediaML / tot), Color: tok.BorderStrong, Label: "完全培养基"},
					},
					overfill: float32(ex / 100.0),
					label:    fmt.Sprintf("细胞悬液 %.1f%% · 培养基 %.1f%%", (suspML/tot)*100.0, (mediaML/tot)*100.0),
				}
			}
			renderBenchResultBoxWithRatio(tok, err, "", ratio, func() {
				ui.Textf("取原细胞悬液：%s  +  完全培养基：%.3f mL  =  总悬液 %.3f mL",
					formatScaledVolume(suspML), mediaML, totalML).
					Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
			}, "插入铺板配液参数到设计", func() {
				w.insertBlockToDesign(map[string]any{
					"kind": "param_table", "id": idSuffix + "-cells", "schema": 1,
					"title": firstNonEmptyBench(st.CellName, "细胞计数铺板方案"),
					"rows": []any{
						map[string]any{"key": "seeding_density", "label": "每孔接种密度", "value": cpw, "unit": "cells/well"},
						map[string]any{"key": "susp_vol", "label": "所需原细胞悬液", "value": math.Round(suspML*1000) / 1000, "unit": "mL"},
						map[string]any{"key": "media_vol", "label": "补加完全培养基", "value": math.Round(mediaML*1000) / 1000, "unit": "mL"},
					},
				})
				w.Invalidate()
			})
		})

	case 3:
		bindBenchTextBox := func(key string, sig *ui.Signal[string], dst *string, opts ...components.TextBoxOptions) {
			var opt components.TextBoxOptions
			if len(opts) > 0 {
				opt = opts[0]
			}
			el := components.TextBox(sig, opt)
			el.Key(key)
			guardTextInputIME(el)
			el.OnChange(func() {
				if ui.Untrack(el.Composing) {
					return
				}
				*dst = sig.Peek()
				bumpRes()
			})
		}
		mmTitleSig := w.pool().String("bc-mm-title", &st.MMTitle)
		mmReactSig := w.pool().String("bc-mm-react", &st.MMReactions)
		mmExSig := w.pool().String("bc-mm-excess", &st.MMExcessPct)
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3.5), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("预混液体系名称").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				bindBenchTextBox("bc-mm-title", mmTitleSig, &st.MMTitle)
			})
			ui.Column().Style(style.Width(float32(tok.Spacing48)*2), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("反应孔数 N").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				bindBenchTextBox("bc-mm-react", mmReactSig, &st.MMReactions)
			})
			ui.Column().Style(style.Width(float32(tok.Spacing48)*2), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("死体积余量 (%)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				bindBenchTextBox("bc-mm-excess", mmExSig, &st.MMExcessPct)
			})
		})
		for i := range st.MMComponents {
			i := i
			row := &st.MMComponents[i]
			rowNameSig := w.pool().String(fmt.Sprintf("bc-mm-name-%d", i), &row.Name)
			rowPerWellSig := w.pool().String(fmt.Sprintf("bc-mm-pw-%d", i), &row.PerWellUL)
			rowTplSig := w.pool().Bool(fmt.Sprintf("bc-mm-tpl-%d", i), &row.IsTemplate)
			ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
				ui.Box().Style(style.Grow(2), style.MinWidth(0)).Children(func() {
					bindBenchTextBox(fmt.Sprintf("bc-mm-name-%d", i), rowNameSig, &row.Name, components.TextBoxOptions{Placeholder: "组分名称"})
				})
				ui.Box().Style(style.Width(float32(tok.Spacing48) * 2.2)).Children(func() {
					bindBenchTextBox(fmt.Sprintf("bc-mm-pw-%d", i), rowPerWellSig, &row.PerWellUL, components.TextBoxOptions{Placeholder: "单孔 µL"})
				})
				components.Checkbox(rowTplSig, "单孔独加(不进Mix)").OnChange(func() {
					row.IsTemplate = rowTplSig.Peek()
					bumpRes()
				})
			})
		}
		components.Button("+ 增加组分行", components.ButtonGhost).OnClick(func() {
			st.MMComponents = append(st.MMComponents, MasterMixComponent{})
			w.Invalidate()
		})
		ui.DynamicOn(resRev.Get, func(uint64) {
			nVal, _ := strconv.ParseFloat(strings.TrimSpace(st.MMReactions), 64)
			exVal, _ := strconv.ParseFloat(strings.TrimSpace(st.MMExcessPct), 64)
			mmRows, mixTotal, singleTot, err := ComputeMasterMix(nVal, exVal, st.MMComponents)
			renderBenchResultBox(tok, err, "", func() {
				ui.Column().Style(style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Textf("MasterMix 总配制量：%.2f µL（单管 %.1f µL · 已含 %.0f%% 余量）", mixTotal, singleTot, exVal).
						Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
					for _, r := range mmRows {
						line := fmt.Sprintf("· %s：%.2f µL（每孔 %.2f µL）", r.Name, r.TotalUL, r.PerWellUL)
						if r.IsTemplate {
							line = fmt.Sprintf("· %s：每孔单独加入 %.2f µL（不预混）", r.Name, r.PerWellUL)
						}
						ui.Text(line).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.FontFeatures("tnum"))
					}
				})
			}, "插入 MasterMix 计算器到设计", func() {
				var comps []any
				for _, r := range mmRows {
					if !r.IsTemplate {
						comps = append(comps, map[string]any{
							"name":            r.Name,
							"volume_per_unit": map[string]any{"value": r.PerWellUL, "unit": "uL"},
						})
					}
				}
				w.insertBlockToDesign(map[string]any{
					"kind":            "calculator",
					"id":              idSuffix + "-mm",
					"schema":          1,
					"title":           firstNonEmptyBench(st.MMTitle, "PCR MasterMix 放大配液"),
					"mode":            "group_mastermix",
					"sample_count":    int(math.Round(nVal)),
					"volume_per_unit": map[string]any{"value": singleTot, "unit": "uL"},
					"excess_ratio":    exVal / 100.0,
					"components":      comps,
				})
				w.Invalidate()
			})
		})
	}
}

type benchRatioSpec struct {
	segments []geo.RatioSegment
	overfill float32
	label    string
}

func renderBenchResultBox(tok theme.Tokens, err error, warn string, body func(), insertLabel string, onInsert func()) {
	renderBenchResultBoxWithRatio(tok, err, warn, nil, body, insertLabel, onInsert)
}

func renderBenchResultBoxWithRatio(tok theme.Tokens, err error, warn string, ratio *benchRatioSpec, body func(), insertLabel string, onInsert func()) {
	ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(float32(tok.Spacing8))).Children(func() {
		if err != nil {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				geo.StatusGlyph(tok.Tokens, geo.StatusDanger, geo.WithStatusSize(14), geo.WithStatusLabel("计算错误"))
				ui.Text(err.Error()).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.DangerText), style.Grow(1), style.MinWidth(0))
			})
			return
		}
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
			ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(body)
			components.Button(insertLabel, components.ButtonPrimary).OnClick(func() {
				if onInsert != nil {
					onInsert()
				}
			})
		})
		if ratio != nil && len(ratio.segments) > 0 {
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
				opts := []geo.RatioOption{geo.WithRatioHeight(6), geo.WithRatioLabel(ratio.label)}
				if ratio.overfill > 0 {
					opts = append(opts, geo.WithOverfill(ratio.overfill))
				}
				geo.RatioBar(tok.Tokens, ratio.segments, opts...)
				if ratio.label != "" {
					ui.Text(ratio.label).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
				}
			})
		}
		if warn != "" {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.WarningBg), style.BorderWidth(1), style.BorderColor(tok.Warning)).Children(func() {
				geo.StatusGlyph(tok.Tokens, geo.StatusOverdue, geo.WithStatusSize(14), geo.WithStatusColor(tok.WarningText), geo.WithStatusLabel("提示"))
				ui.Text(warn).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.WarningText), style.Grow(1), style.MinWidth(0))
			})
		}
	})
}

func (w *Workspace) insertBlockToDesign(block map[string]any) {
	if len(block) == 0 {
		return
	}
	if w.Callbacks.WritebackToTarget != nil || w.HasExplicitWritebackTarget() {
		summary, _ := block["title"].(string)
		_, _ = w.PrepareBenchBlockWriteback(summary, block)
		return
	}
	w.Error, w.Status = "", "已生成并插入当前实验设计步骤"
	if w.Callbacks.InsertAsterBlock != nil {
		w.Callbacks.InsertAsterBlock(block)
		return
	}
	w.handoff()
}

func firstNonEmptyBench(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
