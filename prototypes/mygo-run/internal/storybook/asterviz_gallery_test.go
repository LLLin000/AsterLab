package storybook

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
)

func TestAsterVizDilutionMathAndClamping(t *testing.T) {
	st := computeDilutionState(10, 80, 500)
	if math.Abs(st.SolventML-420) > 1e-6 {
		t.Fatalf("solvent = %v, want 420", st.SolventML)
	}
	if math.Abs(st.FinalX-1.60) > 1e-6 {
		t.Fatalf("finalX = %v, want 1.60", st.FinalX)
	}
	if st.IsTarget1X {
		t.Fatalf("expected IsTarget1X=false at 1.60x")
	}

	target := computeDilutionState(10, 50, 500)
	if !target.IsTarget1X {
		t.Fatalf("expected IsTarget1X=true at 10x 50mL/500mL (got %.3f)", target.FinalX)
	}

	clamped := computeDilutionState(10, 200, 100)
	if clamped.StockML != 100 || clamped.SolventML != 0 || clamped.ClampedNote == "" {
		t.Fatalf("expected clamping when stockML > totalML, got %+v", clamped)
	}
}

func TestAsterVizPathHitTestGeometry(t *testing.T) {
	r := ui.Rect{X: 0, Y: 0, W: 200, H: 200}
	if !labsticker.VesselHitTest(labsticker.VesselFalcon15, 100, 110, r) {
		t.Fatalf("expected center of Falcon15 vessel to be inside hit mask")
	}
	if labsticker.VesselHitTest(labsticker.VesselFalcon15, 8, 8, r) {
		t.Fatalf("expected outer top-left corner (8, 8) to be outside Falcon15 hit mask")
	}
}

func TestAsterVizGalleryRendersLightDarkMobile(t *testing.T) {
	sec := buildAsterVizGallerySection()

	t.Run("desktop_light", func(t *testing.T) {
		tok := theme.LightTokens()
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing16)), s.Background(tok.Canvas)).Children(func() {
				sec.Render(tok)
			})
		}, 1360, 1450)
		tt.Frame()
		for _, want := range []string{"65 µL", "80 mL", "420 mL", "1.60×"} {
			if !tt.HasText(want) {
				t.Fatalf("desktop_light missing %q", want)
			}
		}
	})

	t.Run("desktop_dark", func(t *testing.T) {
		tok := theme.DarkTokens()
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.DarkTheme())
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing16)), s.Background(tok.Canvas)).Children(func() {
				sec.Render(tok)
			})
		}, 1360, 1450)
		tt.Frame()
		if !tt.HasText("1.60×") {
			t.Fatalf("desktop_dark missing 1.60×")
		}
	})

	t.Run("mobile_light", func(t *testing.T) {
		tok := theme.LightTokens()
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing8)), s.Background(tok.Canvas)).Children(func() {
				sec.Render(tok)
			})
		}, 402, 1650)
		tt.Frame()
		if !tt.HasText("80 mL") || !tt.HasText("420 mL") {
			t.Fatalf("mobile_light missing dilution KPIs")
		}
	})
}

func TestExportAsterVizScreenshots(t *testing.T) {
	outDir := os.Getenv("ASTERLAB_EXPORT_ASTERVIZ_SHOTS")
	if outDir == "" {
		t.Skip("set ASTERLAB_EXPORT_ASTERVIZ_SHOTS=<dir> to export PNGs")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outDir, err)
	}

	sec := buildAsterVizGallerySection()
	jobs := []struct {
		file    string
		stockX  string
		stockML string
		totalML string
		dark    bool
		w, h    int
	}{
		{"asterviz_v01_v02_light.png", "10", "80", "500", false, 1360, 1320},
		{"asterviz_v01_v02_dark.png", "10", "80", "500", true, 1360, 1320},
		{"asterviz_1x_target_light.png", "10", "50", "500", false, 1360, 1320},
		{"asterviz_mobile_light.png", "10", "80", "500", false, 402, 1680},
	}

	for _, j := range jobs {
		t.Run(j.file, func(t *testing.T) {
			t.Setenv("ASTERLAB_ASTERVIZ_STOCK_X", j.stockX)
			t.Setenv("ASTERLAB_ASTERVIZ_STOCK_ML", j.stockML)
			t.Setenv("ASTERLAB_ASTERVIZ_TOTAL_ML", j.totalML)
			t.Setenv("ASTERLAB_ASTERVIZ_PIPETTE_UL", "65")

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
				// TODO(mygo 1.0): .Padding(pad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(s.Width(s.Fill), s.Padding(pad), s.Background(tok.Canvas)).Children(func() {
					sec.Render(tok)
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
