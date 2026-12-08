package storybook

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
	"asterlab-mygo-prototype/internal/vault"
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
			ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing16)), s.Background(tok.Canvas)).Children(func() {
				sec.Render(c, tok)
			})
		}, 1360, 2600)
		tt.Frame()
		for _, want := range []string{"65 µL", "80 mL", "420 mL", "1.60×", "AV-08 · CCK-8 细胞活力分组柱图", "ui/editor.DiffView", "实验结果摘要（Agent 流式解读）"} {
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
			ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing16)), s.Background(tok.Canvas)).Children(func() {
				sec.Render(c, tok)
			})
		}, 1360, 2600)
		tt.Frame()
		for _, want := range []string{"1.60×", "ui/chart · 90/10 Paper", "ui/markdown.Stream"} {
			if !tt.HasText(want) {
				t.Fatalf("desktop_dark missing %q", want)
			}
		}
	})

	t.Run("mobile_light", func(t *testing.T) {
		tok := theme.LightTokens()
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing8)), s.Background(tok.Canvas)).Children(func() {
				sec.Render(c, tok)
			})
		}, 402, 3100)
		tt.Frame()
		for _, want := range []string{"80 mL", "420 mL", "AV-09 · 72h 细胞汇合度时间轴", "ui/markdown.Stream"} {
			if !tt.HasText(want) {
				t.Fatalf("mobile_light missing %q", want)
			}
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
				ui.Column().Style(s.Width(s.Fill), s.Padding(pad), s.Background(tok.Canvas)).Children(func() {
					sec.Render(c, tok)
				})
			}, float32(j.w), float32(j.h))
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

	t.Run("asterviz_stage3_native_light.png", func(t *testing.T) {
		tok := theme.LightTokens()
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing16)), s.Background(tok.Canvas), s.Gap(float32(tok.Spacing16))).Children(func() {
				renderAsterVizNativeChartShowcase(tok, false)
				renderAsterVizDiffViewShowcase(tok, false)
				renderAsterVizMarkdownStreamShowcase(tok, false)
			})
		}, 1280, 1280)
		tt.Frame()
		img := tt.Image()
		if img == nil {
			t.Fatalf("Image() returned nil")
		}
		dst := filepath.Join(outDir, "asterviz_stage3_native_light.png")
		f, err := os.Create(dst)
		if err != nil {
			t.Fatalf("create %s: %v", dst, err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatalf("encode %s: %v", dst, err)
		}
	})

	t.Run("file_tree_light_selection.png", func(t *testing.T) {
		root := t.TempDir()
		v, err := vault.Open(root)
		if err != nil {
			t.Fatal(err)
		}
		proj, err := v.CreateFolder("", "肿瘤耐药")
		if err != nil {
			t.Fatal(err)
		}
		src := "```asterlab\nkind: experiment\nid: e1\nschema: 1\ntitle: CCK8_Viability\nscheduled_date: 2026-12-08\n```\n"
		if _, err := v.CreateExperiment(proj, "CCK8_Viability", "2026-12-08", src); err != nil {
			t.Fatal(err)
		}
		if _, err := v.CreateExperiment(proj, "WB_Phospho_AKT", "2026-12-07", src); err != nil {
			t.Fatal(err)
		}
		tree, files, err := v.ScanTree()
		if err != nil {
			t.Fatal(err)
		}
		selectedPath := ""
		if len(files) > 0 {
			selectedPath = files[0].RelPath
		}
		sh := &shell.Shell{
			SelectedTreePath: selectedPath,
			VaultTree:        tree,
			VaultFiles:       files,
			VaultFolders:     v.ProjectFolders(),
		}
		tok := theme.LightTokens()
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(tok.Canvas)).Children(func() {
				sh.RenderNavigation()
			})
		}, 320, 540)
		tt.Frame()
		img := tt.Image()
		if img == nil {
			t.Fatalf("Image() returned nil")
		}
		dst := filepath.Join(outDir, "file_tree_light_selection.png")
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
