package asterviz

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func TestPrecisionRedLines(t *testing.T) {
	// 1. 65 uL / 15 mL = 0.43% — never drawn half-full.
	frac, pct := ComputeFillFraction(65, 15000, PrecisionProportional)
	if math.Abs(frac-0.0043333333) > 1e-6 {
		t.Fatalf("65 uL / 15 mL frac = %v, want ~0.004333", frac)
	}
	if frac >= 0.05 {
		t.Fatalf("65 uL / 15 mL must never be inflated (got %v)", frac)
	}
	if pct != "0.43%" {
		t.Fatalf("pct = %q, want 0.43%%", pct)
	}

	// 2. Fixed 500 mL total volume keeps TotalFillFrac constant when only StockVolML changes.
	pLow := DefaultPBSDilutionParams()
	pLow.StockVolML = 25
	rLow, err := ComputeDilution(pLow)
	if err != nil {
		t.Fatalf("ComputeDilution(25mL) error: %v", err)
	}

	pHigh := DefaultPBSDilutionParams()
	pHigh.StockVolML = 100
	rHigh, err := ComputeDilution(pHigh)
	if err != nil {
		t.Fatalf("ComputeDilution(100mL) error: %v", err)
	}

	if math.Abs(rLow.TotalFillFrac-rHigh.TotalFillFrac) > 1e-9 {
		t.Fatalf("fixed 500 mL working bottle liquid level must remain constant: low=%v high=%v", rLow.TotalFillFrac, rHigh.TotalFillFrac)
	}
	if rHigh.StockTierFrac <= rLow.StockTierFrac {
		t.Fatalf("expected StockTierFrac to increase: low=%v high=%v", rLow.StockTierFrac, rHigh.StockTierFrac)
	}
	if math.Abs(rLow.FinalConcX-0.50) > 1e-6 || math.Abs(rHigh.FinalConcX-2.00) > 1e-6 {
		t.Fatalf("unexpected final concentrations: low=%v high=%v", rLow.FinalConcX, rHigh.FinalConcX)
	}

	// 3. Illustrative mode omits pseudo-precision graduation ticks.
	if ShouldShowTickMarks(PrecisionIllustrative) {
		t.Fatalf("expected Illustrative mode to suppress graduation ticks")
	}
	if !ShouldShowTickMarks(PrecisionProportional) || !ShouldShowTickMarks(PrecisionCalibrated) {
		t.Fatalf("expected Proportional and Calibrated modes to show graduation ticks")
	}
}

func TestTransactionFSM(t *testing.T) {
	initial := DefaultPBSDilutionParams() // 50 mL / 500 mL
	tx := NewTransaction(initial)
	if tx.State != TxIdle {
		t.Fatalf("initial state = %s, want idle", tx.State)
	}

	// Preview -> Cancel must not mutate Saved and must restore Draft.
	tx.BeginPreview(func(d *DilutionParams) {
		d.StockVolML = 100
	})
	if tx.State != TxPreview {
		t.Fatalf("state after BeginPreview = %s, want preview", tx.State)
	}
	if tx.Saved.StockVolML != 50 || tx.Draft.StockVolML != 100 {
		t.Fatalf("expected Saved=50, Draft=100; got Saved=%v Draft=%v", tx.Saved.StockVolML, tx.Draft.StockVolML)
	}
	tx.Cancel()
	if tx.State != TxIdle || tx.Draft.StockVolML != 50 || tx.Saved.StockVolML != 50 {
		t.Fatalf("Cancel did not restore Draft/Idle: state=%s draft=%v saved=%v", tx.State, tx.Draft.StockVolML, tx.Saved.StockVolML)
	}

	// Invalid input (stock > total, or incompatible scimath unit) -> Error preserving Draft & Saved.
	tx.BeginPreview(func(d *DilutionParams) {
		d.StockVolML = 600
	})
	if ok := tx.ValidateAndCommit(ValidateDilutionParams, nil); ok {
		t.Fatalf("expected validation failure when stock 600 > total 500")
	}
	if tx.State != TxError || tx.Err == nil {
		t.Fatalf("expected TxError with non-nil Err, got state=%s err=%v", tx.State, tx.Err)
	}
	if tx.Draft.StockVolML != 600 || tx.Saved.StockVolML != 50 {
		t.Fatalf("expected Error to preserve Draft=600 and Saved=50, got Draft=%v Saved=%v", tx.Draft.StockVolML, tx.Saved.StockVolML)
	}

	tx.BeginPreview(func(d *DilutionParams) {
		d.StockVolML = 50
		d.StockUnit = "mg" // wrong scimath dimension
	})
	if ok := tx.ValidateAndCommit(ValidateDilutionParams, nil); ok {
		t.Fatalf("expected scimath dimensional validation failure for mg")
	}
	if tx.State != TxError || tx.Draft.StockUnit != "mg" || tx.Saved.StockUnit != "mL" {
		t.Fatalf("expected Error preserving Draft unit mg and Saved unit mL")
	}

	// Preview -> Validate -> Commit
	tx.BeginPreview(func(d *DilutionParams) {
		d.StockVolML = 75
		d.StockUnit = "mL"
	})
	var committedVol float64
	ok := tx.ValidateAndCommit(ValidateDilutionParams, func(d DilutionParams) error {
		committedVol = d.StockVolML
		return nil
	})
	if !ok || tx.State != TxCommitted {
		t.Fatalf("expected TxCommitted, got ok=%v state=%s err=%v", ok, tx.State, tx.Err)
	}
	if tx.Saved.StockVolML != 75 || committedVol != 75 {
		t.Fatalf("expected Saved=75 and committedVol=75, got Saved=%v committed=%v", tx.Saved.StockVolML, committedVol)
	}
}

func TestSceneRuntimeAndProjectionProvider(t *testing.T) {
	p := CalculatorProjectionProvider{}
	modes := p.SupportedModes()
	if len(modes) != 4 {
		t.Fatalf("expected 4 calculator modes, got %v", modes)
	}

	for _, m := range modes {
		spec, err := p.BuildScene(ProjectionContext{
			Mode:         m,
			Precision:    PrecisionProportional,
			ReduceMotion: true,
		}, ScientificObject{
			Kind:    "calculator",
			ID:      "test-pbs",
			Payload: DefaultPBSDilutionParams(),
		})
		if err != nil {
			t.Fatalf("BuildScene(%s) error: %v", m, err)
		}
		if spec.Grammar.AnimationDurationMs() != 0 || spec.Grammar.ShouldAnimatePaths() {
			t.Fatalf("expected ReduceMotion grammar to disable path animation and set 0ms duration")
		}
		if m == ModeTransfer || m == ModeOperate {
			rt := BuildSceneRuntime(spec, Rect{X: 0, Y: 0, W: 800, H: 240}, false)
			if rt.NodeBounds["working_500"].W <= rt.NodeBounds["aliquot_falcon15"].W {
				t.Fatalf("expected Primary working_500 to be wider than Context aliquot_falcon15")
			}
			for i := 0; i < len(rt.ResolvedAnnotations); i++ {
				for j := i + 1; j < len(rt.ResolvedAnnotations); j++ {
					if rectsOverlap(rt.ResolvedAnnotations[i].Rect, rt.ResolvedAnnotations[j].Rect) {
						t.Fatalf("annotations %d and %d overlap: %+v vs %+v", i, j, rt.ResolvedAnnotations[i].Rect, rt.ResolvedAnnotations[j].Rect)
					}
				}
			}
		}
	}
}

func TestAsterVizHeadlessRenders(t *testing.T) {
	cases := []struct {
		name         string
		mode         ProjectionMode
		dark         bool
		reduceMotion bool
		w, h         float32
	}{
		{"desktop_light_transfer", ModeTransfer, false, false, 1280, 680},
		{"desktop_dark_operate", ModeOperate, true, false, 1280, 820},
		{"desktop_reduce_motion", ModeTransfer, false, true, 1280, 680},
		{"mobile_light_operate", ModeOperate, false, false, 402, 874},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tok := theme.LightTokens()
			th := theme.LightTheme()
			if tc.dark {
				tok = theme.DarkTokens()
				th = theme.DarkTheme()
			}
			tt := ui.NewTester(func() {
				c := ui.Current()
				c.SetTheme(th)
				ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing16)), s.Background(tok.Canvas)).Children(func() {
					RenderCalculatorVerticalSlice(c, tok, CalculatorViewOpts{
						InitialMode:  tc.mode,
						InitialDraft: DefaultPBSDilutionParams(),
						Precision:    PrecisionProportional,
						ReduceMotion: tc.reduceMotion,
					})
				})
			}, tc.w, tc.h)
			tt.Frame()

			for _, want := range []string{"Inline", "Table", "Transfer", "Operate", "应用到方案"} {
				if !tt.HasText(want) {
					t.Fatalf("%s missing %q", tc.name, want)
				}
			}
		})
	}
}

func TestExportAsterVizVerticalScreenshots(t *testing.T) {
	outDir := os.Getenv("ASTERLAB_EXPORT_ASTERVIZ_SHOTS")
	if outDir == "" {
		t.Skip("set ASTERLAB_EXPORT_ASTERVIZ_SHOTS=<dir> to export PNGs")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outDir, err)
	}

	jobs := []struct {
		file         string
		mode         ProjectionMode
		dark         bool
		reduceMotion bool
		w, h         float32
	}{
		{"av_vertical_light_operate.png", ModeOperate, false, false, 1280, 820},
		{"av_vertical_dark_operate.png", ModeOperate, true, false, 1280, 820},
		{"av_vertical_mobile_402x874.png", ModeOperate, false, false, 402, 874},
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
				ui.Column().Style(s.Width(s.Fill), s.Padding(pad), s.Background(tok.Canvas)).Children(func() {
					RenderCalculatorVerticalSlice(c, tok, CalculatorViewOpts{
						InitialMode:  j.mode,
						InitialDraft: DefaultPBSDilutionParams(),
						Precision:    PrecisionProportional,
						ReduceMotion: j.reduceMotion,
					})
				})
			}, j.w, j.h)
			tt.Frame()

			img := tt.Image()
			if img == nil {
				t.Fatalf("Image() returned nil for %s", j.file)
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
