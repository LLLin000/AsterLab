package storybook

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func TestAdaptivePlacementDeterminismAndStability(t *testing.T) {
	presets := buildAdaptivePresets()
	var biofilm adaptiveDocPreset
	for _, p := range presets {
		if p.id == "biofilm" {
			biofilm = p
			break
		}
	}
	if biofilm.id != "biofilm" || len(biofilm.steps) < 4 {
		t.Fatalf("expected biofilm preset with 4 steps, got %d", len(biofilm.steps))
	}

	s1 := biofilm.steps[0] // 2 short lines + 6 params -> below
	s3 := biofilm.steps[2] // warning + 2 long lines + 3 calcOuts -> margin

	if got := decideCompanionPlacement(s1, "D", ""); got != "below" {
		t.Fatalf("biofilm step 1 Mode D auto placement = %q, want %q", got, "below")
	}
	if got := decideCompanionPlacement(s3, "D", ""); got != "margin" {
		t.Fatalf("biofilm step 3 Mode D auto placement = %q, want %q", got, "margin")
	}
	if got := decideCompanionPlacement(s3, "A", ""); got != "below" {
		t.Fatalf("Mode A placement = %q, want %q", got, "below")
	}
	if got := decideCompanionPlacement(s1, "D", "margin"); got != "margin" {
		t.Fatalf("manual override margin failed, got %q", got)
	}
	if got := decideCompanionPlacement(s3, "D", "below"); got != "below" {
		t.Fatalf("manual override below failed, got %q", got)
	}
}

func TestAdaptiveNotebookAllPresetsRenderAndCompositeDedup(t *testing.T) {
	sec := buildCornellBiofilmSection()
	tok := theme.LightTokens()

	cases := []struct {
		variant string
		preset  string
		run     string
	}{
		{"A", "biofilm", "0"},
		{"D", "biofilm", "0"},
		{"D", "biofilm", "1"},
		{"D", "buffer", "0"},
		{"D", "animal", "0"},
		{"D", "microscopy", "0"},
		{"D", "materials", "0"},
	}

	for _, tc := range cases {
		t.Run(tc.variant+"_"+tc.preset+"_run"+tc.run, func(t *testing.T) {
			t.Setenv("ASTERLAB_CORNELL_VARIANT", tc.variant)
			t.Setenv("ASTERLAB_CORNELL_PRESET", tc.preset)
			t.Setenv("ASTERLAB_CORNELL_RUN", tc.run)

			tt := ui.NewTester(func() {
				c := ui.Current()
				c.SetTheme(theme.LightTheme())
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing16)), s.Background(tok.Canvas)).Children(func() {
					sec.Render(tok)
				})
			}, 1360, 1350)
			tt.Frame()

			if tc.preset == "biofilm" && tc.variant == "D" {
				if !tt.HasText("容器分配") {
					t.Fatalf("expected Composite header '容器分配', texts=%v", tt.Texts())
				}
				if tt.HasText("孔已分配") {
					t.Fatalf("expected zero duplicate '孔已分配' footer in Composite figure, texts=%v", tt.Texts())
				}
				if !tt.HasText("01 接种") {
					t.Fatalf("expected derived workflow path '01 接种', texts=%v", tt.Texts())
				}
			}
		})
	}
}

func TestExportAdaptiveRefinedScreenshots(t *testing.T) {
	outDir := os.Getenv("ASTERLAB_EXPORT_ADAPTIVE_SHOTS")
	if outDir == "" {
		t.Skip("set ASTERLAB_EXPORT_ADAPTIVE_SHOTS=<dir> to export PNGs")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outDir, err)
	}

	sec := buildCornellBiofilmSection()
	tok := theme.LightTokens()
	jobs := []struct {
		file    string
		variant string
		preset  string
		run     string
	}{
		{"refined_A_biofilm.png", "A", "biofilm", "0"},
		{"refined_D_biofilm.png", "D", "biofilm", "0"},
		{"refined_D_biofilm_run.png", "D", "biofilm", "1"},
		{"refined_D_buffer.png", "D", "buffer", "0"},
		{"refined_D_animal.png", "D", "animal", "0"},
		{"refined_D_microscopy.png", "D", "microscopy", "0"},
		{"refined_D_materials.png", "D", "materials", "0"},
	}

	for _, j := range jobs {
		t.Setenv("ASTERLAB_CORNELL_VARIANT", j.variant)
		t.Setenv("ASTERLAB_CORNELL_PRESET", j.preset)
		t.Setenv("ASTERLAB_CORNELL_RUN", j.run)

		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing16)), s.Background(tok.Canvas)).Children(func() {
				sec.Render(tok)
			})
		}, 1360, 1350)
		tt.Frame()

		dst := filepath.Join(outDir, j.file)
		f, err := os.Create(dst)
		if err != nil {
			t.Fatalf("create %s: %v", dst, err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			f.Close()
			t.Fatalf("encode %s: %v", dst, err)
		}
		f.Close()
	}
}
