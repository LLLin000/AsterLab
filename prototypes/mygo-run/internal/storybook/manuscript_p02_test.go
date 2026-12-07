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

func TestP02SemanticCompositionDeterminism(t *testing.T) {
	presets := buildP02Presets()
	if len(presets) != 4 {
		t.Fatalf("expected 4 presets, got %d", len(presets))
	}
	for _, p := range presets {
		bands := composeP02Bands(p)
		if len(bands) == 0 {
			t.Fatalf("preset %s produced 0 composed bands", p.id)
		}
		hasDesign := false
		hasAligned := false
		for _, b := range bands {
			if b.kind == p02BandDesignIndex {
				hasDesign = true
			}
			if b.kind == p02BandAlignedResults {
				hasAligned = true
			}
		}
		if p.alignAxis == "" && (hasDesign || hasAligned) {
			t.Fatalf("preset %s has no alignAxis yet emitted DesignIndex/AlignedResults", p.id)
		}
		if p.alignAxis != "" && (!hasDesign || !hasAligned) {
			t.Fatalf("preset %s has alignAxis=%q yet missing DesignIndex (%v) or AlignedResults (%v)", p.id, p.alignAxis, hasDesign, hasAligned)
		}
	}
}

func TestManuscriptP02AllPresetsAndModesRender(t *testing.T) {
	sec := buildManuscriptP02Section()
	tok := theme.LightTokens()

	for _, preset := range []string{"biofilm", "cck8", "western_blot", "pbs_sop"} {
		t.Run(preset+"_desktop", func(t *testing.T) {
			t.Setenv("ASTERLAB_P02_PRESET", preset)
			t.Setenv("ASTERLAB_P02_FOCUS", "")
			tt := ui.NewTester(func() {
				c := ui.Current()
				c.SetTheme(theme.LightTheme())
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing16)), s.Background(tok.Canvas)).Children(func() {
					sec.Render(tok)
				})
			}, 1360, 1850)
			tt.Frame()
			if len(tt.Texts()) == 0 {
				t.Fatalf("preset %s rendered empty texts", preset)
			}
		})
	}

	t.Run("biofilm_focused", func(t *testing.T) {
		t.Setenv("ASTERLAB_P02_PRESET", "biofilm")
		t.Setenv("ASTERLAB_P02_FOCUS", "vl")
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing16)), s.Background(tok.Canvas)).Children(func() {
				sec.Render(tok)
			})
		}, 1360, 1850)
		tt.Frame()
		if !tt.HasText("清除聚焦") {
			t.Fatalf("expected '清除聚焦' when focus is active")
		}
	})

	t.Run("biofilm_dark", func(t *testing.T) {
		t.Setenv("ASTERLAB_P02_PRESET", "biofilm")
		t.Setenv("ASTERLAB_P02_FOCUS", "")
		darkTok := theme.DarkTokens()
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.DarkTheme())
			// TODO(mygo 1.0): .Padding(float32(darkTok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(darkTok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(s.Fill), s.Padding(float32(darkTok.Spacing16)), s.Background(darkTok.Canvas)).Children(func() {
				sec.Render(darkTok)
			})
		}, 1360, 1850)
		tt.Frame()
		if !tt.HasText("Biofilm assay") {
			t.Fatalf("dark biofilm missing title")
		}
	})

	for _, mode := range []string{"read", "execute"} {
		t.Run("mobile_"+mode, func(t *testing.T) {
			t.Setenv("ASTERLAB_P02_PRESET", "biofilm")
			t.Setenv("ASTERLAB_P02_MODE", mode)
			tt := ui.NewTester(func() {
				c := ui.Current()
				c.SetTheme(theme.LightTheme())
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing8)), s.Background(tok.Canvas)).Children(func() {
					sec.Render(tok)
				})
			}, 402, 1600)
			tt.Frame()
			if mode == "execute" && !tt.HasText("下一步骤") {
				t.Fatalf("mobile execute mode missing '下一步骤'")
			}
		})
	}
}

func TestExportManuscriptP02Screenshots(t *testing.T) {
	outDir := os.Getenv("ASTERLAB_EXPORT_P02_SHOTS")
	if outDir == "" {
		t.Skip("set ASTERLAB_EXPORT_P02_SHOTS=<dir> to export PNGs")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outDir, err)
	}

	sec := buildManuscriptP02Section()
	jobs := []struct {
		file   string
		preset string
		focus  string
		mode   string
		dark   bool
		w, h   int
	}{
		{"p02_biofilm_light.png", "biofilm", "", "read", false, 1360, 1600},
		{"p02_biofilm_focused.png", "biofilm", "vl", "read", false, 1360, 1600},
		{"p02_biofilm_dark.png", "biofilm", "", "read", true, 1360, 1600},
		{"p02_cck8_light.png", "cck8", "", "read", false, 1360, 1300},
		{"p02_wb_light.png", "western_blot", "", "read", false, 1360, 1250},
		{"p02_pbs_light.png", "pbs_sop", "", "read", false, 1360, 900},
		{"p02_mobile_read.png", "biofilm", "", "read", false, 402, 1950},
		{"p02_mobile_execute.png", "biofilm", "", "execute", false, 402, 874},
	}

	for _, j := range jobs {
		t.Run(j.file, func(t *testing.T) {
			t.Setenv("ASTERLAB_P02_PRESET", j.preset)
			t.Setenv("ASTERLAB_P02_FOCUS", j.focus)
			t.Setenv("ASTERLAB_P02_MODE", j.mode)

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
