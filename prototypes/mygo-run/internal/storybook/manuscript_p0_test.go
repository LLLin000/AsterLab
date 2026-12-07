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

func TestManuscriptP0AllVariantsRender(t *testing.T) {
	sec := buildManuscriptP0Section()
	tok := theme.LightTokens()

	for _, variant := range []string{"card", "cornell", "linear", "manuscript"} {
		t.Run(variant+"_desktop", func(t *testing.T) {
			t.Setenv("ASTERLAB_MANUSCRIPT_VARIANT", variant)
			tt := ui.NewTester(func() {
				c := ui.Current()
				c.SetTheme(theme.LightTheme())
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing16)), s.Background(tok.Canvas)).Children(func() {
					sec.Render(tok)
				})
			}, 1360, 1600)
			tt.Frame()

			for _, want := range []string{"Biofilm assay", "Fig. 1", "Table 1", "Fig. 2", "HAMA", "Van + Lys"} {
				if !tt.HasText(want) {
					t.Fatalf("variant %s missing expected text %q", variant, want)
				}
			}
		})
	}

	t.Run("manuscript_mobile", func(t *testing.T) {
		t.Setenv("ASTERLAB_MANUSCRIPT_VARIANT", "manuscript")
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing8)), s.Background(tok.Canvas)).Children(func() {
				sec.Render(tok)
			})
		}, 402, 1400)
		tt.Frame()
		if !tt.HasText("Biofilm assay") || !tt.HasText("Fig. 2") {
			t.Fatalf("mobile manuscript missing expected text")
		}
	})

	t.Run("manuscript_dark", func(t *testing.T) {
		t.Setenv("ASTERLAB_MANUSCRIPT_VARIANT", "manuscript")
		darkTok := theme.DarkTokens()
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.DarkTheme())
			// TODO(mygo 1.0): .Padding(float32(darkTok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(darkTok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(s.Fill), s.Padding(float32(darkTok.Spacing16)), s.Background(darkTok.Canvas)).Children(func() {
				sec.Render(darkTok)
			})
		}, 1360, 1600)
		tt.Frame()
		if !tt.HasText("Biofilm assay") || !tt.HasText("Table 1") {
			t.Fatalf("dark manuscript missing expected text")
		}
	})
}

func TestExportManuscriptP0Screenshots(t *testing.T) {
	outDir := os.Getenv("ASTERLAB_EXPORT_MANUSCRIPT_SHOTS")
	if outDir == "" {
		t.Skip("set ASTERLAB_EXPORT_MANUSCRIPT_SHOTS=<dir> to export PNGs")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outDir, err)
	}

	sec := buildManuscriptP0Section()
	jobs := []struct {
		file    string
		variant string
		dark    bool
		w, h    int
	}{
		{"p0_card_light.png", "card", false, 1360, 1550},
		{"p0_cornell_light.png", "cornell", false, 1360, 1900},
		{"p0_linear_light.png", "linear", false, 1360, 2150},
		{"p0_manuscript_light.png", "manuscript", false, 1360, 1850},
		{"p0_manuscript_dark.png", "manuscript", true, 1360, 1850},
		{"p0_manuscript_mobile.png", "manuscript", false, 402, 2400},
	}

	for _, j := range jobs {
		t.Run(j.file, func(t *testing.T) {
			t.Setenv("ASTERLAB_MANUSCRIPT_VARIANT", j.variant)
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
