package asterviz

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func sampleSingleDilutionViewData(density DensityLevel) AbstractCalcViewData {
	cands := AdviseContainers(ContainerRequest{VolumeML: 500, Operation: OpMix})
	return AbstractCalcViewData{
		CategoryLabel:    "PREPARATION / CALCULATION",
		Title:            "1× PBS 工作液配制",
		FormulaSummary:   "10× × 50.0 mL + ddH₂O 450.0 mL = 1.00× × 500 mL",
		TargetVolumeText: "500.0 mL",
		TargetConcText:   "终浓度 1.00×",
		Kind:             CalcSingleDilution,
		Density:          density,
		ConcPresets: []ConcPresetOption{
			{Label: "5×", Selected: false},
			{Label: "10×", Selected: true},
			{Label: "20×", Selected: false},
		},
		Segments: []RatioSegment{
			{
				ID:         "stock",
				Label:      "10× PBS 母液",
				VolumeText: "50.0 mL",
				PctText:    "10.0%",
				Fraction:   0.10,
				IsStock:    true,
			},
			{
				ID:         "solvent",
				Label:      "ddH₂O 补液",
				VolumeText: "450.0 mL",
				PctText:    "90.0%",
				Fraction:   0.90,
				IsStock:    false,
			},
			{
				ID:             "micro",
				Label:          "微量助剂",
				VolumeText:     "65 µL",
				PctText:        "0.43%",
				Fraction:       0.0043,
				IsStock:        true,
				IsMicroZoom:    true,
				ZoomDetailText: "65 µL / 15 mL = 0.43%",
			},
		},
		ContainerCandidates: cands,
		Disclaimer:          ContainerAdvisorDisclaimer,
	}
}

func sampleMultiComponentViewData(density DensityLevel) AbstractCalcViewData {
	cands := AdviseContainers(ContainerRequest{VolumeML: 10, Operation: OpMix})
	return AbstractCalcViewData{
		CategoryLabel:    "PREPARATION / CALCULATION",
		Title:            "多组分转染体系（汇流配液）",
		FormulaSummary:   "3 组分按比例汇入 10.0 mL 体系",
		TargetVolumeText: "10.0 mL",
		TargetConcText:   "1× 终体系",
		Kind:             CalcMultiComponent,
		Density:          density,
		Components: []ComponentFlowItem{
			{ID: "c1", Name: "DMEM 基础液", StockText: "1×", TransferText: "8.80 mL", PctText: "88.0%", Fraction: 0.88},
			{ID: "c2", Name: "FBS 血清", StockText: "100%", TransferText: "1.00 mL", PctText: "10.0%", Fraction: 0.10},
			{ID: "c3", Name: "双抗 P/S", StockText: "100×", TransferText: "200 µL", PctText: "2.0%", Fraction: 0.02, IsMicro: true},
		},
		Segments: []RatioSegment{
			{ID: "s1", Label: "DMEM", VolumeText: "8.80 mL", PctText: "88.0%", Fraction: 0.88, IsStock: false},
			{ID: "s2", Label: "FBS", VolumeText: "1.00 mL", PctText: "10.0%", Fraction: 0.10, IsStock: true},
			{ID: "s3", Label: "P/S", VolumeText: "200 µL", PctText: "2.0%", Fraction: 0.02, IsStock: true},
		},
		ContainerCandidates: cands,
		Disclaimer:          ContainerAdvisorDisclaimer,
	}
}

func sampleSerialDilutionViewData(density DensityLevel) AbstractCalcViewData {
	return AbstractCalcViewData{
		CategoryLabel:    "PREPARATION / CALCULATION",
		Title:            "梯度倍比稀释（1:10 阶梯）",
		FormulaSummary:   "4 步梯度 · 100 µL → 900 µL 转移",
		TargetVolumeText: "1.00 mL / 管",
		TargetConcText:   "10⁰ → 10⁻³",
		Kind:             CalcSerialDilution,
		Density:          density,
		LadderSteps: []SerialStepItem{
			{StepIndex: 1, Label: "S1 原液", ConcText: "10⁰ (100%)", TransferText: "→ 100 µL", TotalVolText: "1.00 mL", ShadeNorm: 0.95},
			{StepIndex: 2, Label: "S2", ConcText: "10⁻¹", TransferText: "→ 100 µL", TotalVolText: "1.00 mL", ShadeNorm: 0.65},
			{StepIndex: 3, Label: "S3", ConcText: "10⁻²", TransferText: "→ 100 µL", TotalVolText: "1.00 mL", ShadeNorm: 0.35},
			{StepIndex: 4, Label: "S4", ConcText: "10⁻³", TotalVolText: "1.00 mL", ShadeNorm: 0.10},
		},
	}
}

func TestAbstractCalculatorHeadlessAllModesAndDensities(t *testing.T) {
	for _, dens := range AllDensityLevels() {
		t.Run("single_"+string(dens), func(t *testing.T) {
			tok := theme.LightTokens()
			th := theme.LightTheme()
			tt := ui.NewTester(func() {
				c := ui.Current()
				c.SetTheme(th)
				ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing16)), s.Background(tok.Canvas)).Children(func() {
					RenderAbstractCalculator(c, tok, sampleSingleDilutionViewData(dens))
				})
			}, 1200, 600)
			tt.Frame()
			if !tt.HasText("1× PBS 工作液配制") {
				t.Fatalf("missing title in density %q", dens)
			}
		})
	}

	t.Run("multi_component_and_serial", func(t *testing.T) {
		tok := theme.LightTokens()
		th := theme.LightTheme()
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(th)
			ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing16)), s.Gap(float32(tok.Spacing16)), s.Background(tok.Canvas)).Children(func() {
				RenderAbstractCalculator(c, tok, sampleMultiComponentViewData(DensityOperate))
				RenderAbstractCalculator(c, tok, sampleSerialDilutionViewData(DensityOperate))
			})
		}, 1280, 900)
		tt.Frame()
		for _, want := range []string{"多组分转染体系（汇流配液）", "梯度倍比稀释（1:10 阶梯）", "→ 100 µL"} {
			if !tt.HasText(want) {
				t.Fatalf("missing %q", want)
			}
		}
	})
}

func TestExportAbstractCalculatorScreenshots(t *testing.T) {
	outDir := os.Getenv("ASTERLAB_EXPORT_ABSTRACT_CALC_SHOTS")
	if outDir == "" {
		t.Skip("set ASTERLAB_EXPORT_ABSTRACT_CALC_SHOTS=<dir> to export PNGs")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outDir, err)
	}

	jobs := []struct {
		file string
		dark bool
		w, h float32
	}{
		{"abstract_calc_desktop_light.png", false, 1360, 900},
		{"abstract_calc_desktop_dark.png", true, 1360, 900},
		{"abstract_calc_mobile_402x874.png", false, 402, 874},
	}

	for _, j := range jobs {
		t.Run(j.file, func(t *testing.T) {
			tok := theme.LightTokens()
			th := theme.LightTheme()
			if j.dark {
				tok = theme.DarkTokens()
				th = theme.DarkTheme()
			}
			tt := ui.NewTester(func() {
				c := ui.Current()
				c.SetTheme(th)
				pad := float32(tok.Spacing16)
				if j.w < 680 {
					pad = float32(tok.Spacing8)
				}
				ui.Column().Style(
					s.Width(s.Fill),
					s.Padding(pad),
					s.Gap(float32(tok.Spacing12)),
					s.Background(tok.Canvas),
				).Children(func() {
					RenderAbstractCalculator(c, tok, sampleSingleDilutionViewData(DensityMicro))
					RenderAbstractCalculator(c, tok, sampleSingleDilutionViewData(DensityOperate))
					if j.w >= 680 {
						ui.Row().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
							ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
								RenderAbstractCalculator(c, tok, sampleMultiComponentViewData(DensityBody))
							})
							ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
								RenderAbstractCalculator(c, tok, sampleSerialDilutionViewData(DensityBody))
							})
						})
					} else {
						RenderAbstractCalculator(c, tok, sampleMultiComponentViewData(DensityBody))
						RenderAbstractCalculator(c, tok, sampleSerialDilutionViewData(DensityCompact))
					}
				})
			}, j.w, j.h)
			tt.Frame()

			img := tt.Image()
			if img == nil {
				t.Fatalf("nil image for %s", j.file)
			}
			dst := filepath.Join(outDir, j.file)
			f, err := os.Create(dst)
			if err != nil {
				t.Fatalf("create %s: %v", dst, err)
			}
			defer f.Close()
			if err := png.Encode(f, img); err != nil {
				t.Fatalf("encode %s: %v", dst, err)
			}
		})
	}
}
