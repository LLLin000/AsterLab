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

func TestComputeGroupStatsAndOutliers(t *testing.T) {
	ds := DefaultDataTableDataset()
	if err := ValidateDataTableDataset(ds); err != nil {
		t.Fatalf("DefaultDataTableDataset invalid: %v", err)
	}

	// Group 1 ("10 µM") has 0.96 as a clear 1.5*IQR outlier among ~0.65-0.70.
	st := ComputeGroupStats(ds.Groups[1])
	if st.N != 6 {
		t.Fatalf("N = %d, want 6", st.N)
	}
	if len(st.OutlierIdx) != 1 || st.OutlierIdx[0] != 5 {
		t.Fatalf("OutlierIdx = %v, want [5]", st.OutlierIdx)
	}
	if math.Abs(st.Mean-0.72) > 0.01 || st.SD <= 0 {
		t.Fatalf("unexpected Mean/SD: %+v", st)
	}

	// Explicit outlier override
	custom := DataGroupSample{
		GroupID:  "g",
		Label:    "Custom",
		Values:   []float64{1, 2, 3, 4},
		Outliers: []int{0, 99}, // out-of-range index 99 ignored
	}
	stCustom := ComputeGroupStats(custom)
	if len(stCustom.OutlierIdx) != 1 || stCustom.OutlierIdx[0] != 0 {
		t.Fatalf("explicit OutlierIdx = %v, want [0]", stCustom.OutlierIdx)
	}
}

func TestDataVizProvider(t *testing.T) {
	p := DataVizProvider{}
	modes := p.SupportedModes()
	if len(modes) != 4 {
		t.Fatalf("expected 4 modes, got %v", modes)
	}

	ds := DefaultDataTableDataset()
	for _, m := range modes {
		spec, err := p.BuildScene(ProjectionContext{
			Mode:         m,
			Precision:    PrecisionProportional,
			ReduceMotion: true,
		}, ScientificObject{
			Kind:    "data_table",
			ID:      "cck8-test",
			Payload: ds,
		})
		if err != nil {
			t.Fatalf("BuildScene(%s) error: %v", m, err)
		}
		if spec.SummaryNote == "" {
			t.Fatalf("BuildScene(%s) returned empty SummaryNote", m)
		}
		if spec.Grammar.AnimationDurationMs() != 0 {
			t.Fatalf("expected ReduceMotion 0ms duration")
		}
	}

	// Invalid dataset returns error
	if _, err := p.BuildScene(ProjectionContext{Mode: ModeOperate}, ScientificObject{
		Kind:    "data_table",
		Payload: DataTableDataset{},
	}); err == nil {
		t.Fatalf("expected error for empty DataTableDataset")
	}
}

func TestDataVizHeadlessRenders(t *testing.T) {
	cases := []struct {
		name string
		mode ProjectionMode
		dark bool
		w, h float32
	}{
		{"desktop_light_operate", ModeOperate, false, 1360, 900},
		{"desktop_dark_operate", ModeOperate, true, 1360, 900},
		{"desktop_light_table", ModeTable, false, 1360, 900},
		{"mobile_light_operate", ModeOperate, false, 402, 874},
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
					RenderDataViz(c, tok, DataVizViewOpts{
						InitialMode: tc.mode,
						Dataset:     DefaultDataTableDataset(),
					})
				})
			}, tc.w, tc.h)
			tt.Frame()

			for _, want := range []string{"Control", "10 µM", "50 µM"} {
				if !tt.HasText(want) {
					t.Fatalf("%s missing %q", tc.name, want)
				}
			}
		})
	}
}

func TestExportDataVizAndTimelineScreenshots(t *testing.T) {
	outDir := os.Getenv("ASTERLAB_EXPORT_ASTERVIZ_SHOTS")
	if outDir == "" {
		t.Skip("set ASTERLAB_EXPORT_ASTERVIZ_SHOTS=<dir> to export PNGs")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outDir, err)
	}

	jobs := []struct {
		file     string
		dark     bool
		w, h     float32
		showData bool
		showTime bool
	}{
		{"av_08_09_desktop_light_1360x900.png", false, 1360, 900, true, true},
		{"av_08_09_desktop_dark_1360x900.png", true, 1360, 900, true, true},
		{"av_08_mobile_402x874.png", false, 402, 874, true, false},
		{"av_09_mobile_402x874.png", false, 402, 874, false, true},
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
				gap := float32(tok.Spacing16)
				if j.w < 680 {
					pad = float32(tok.Spacing8)
					gap = float32(tok.Spacing8)
				}
				ui.Column().Style(s.Width(s.Fill), s.Padding(pad), s.Background(tok.Canvas), s.Gap(gap)).Children(func() {
					if j.showData {
						RenderDataViz(c, tok, DataVizViewOpts{
							InitialMode: ModeOperate,
							Dataset:     DefaultDataTableDataset(),
						})
					}
					if j.showTime {
						RenderTimeline(c, tok, TimelineViewOpts{
							InitialMode: ModeOperate,
							InitialPlan: DefaultTimelinePlan(),
						})
					}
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

func TestDataVizContainerAwareAndThresholdLogScale(t *testing.T) {
	lloq := 0.25
	uloq := 1.20
	ds := DefaultDataTableDataset()
	ds.LLOQ = &lloq
	ds.ULOQ = &uloq
	ds.LogY = true

	tok := theme.LightTokens()
	th := theme.LightTheme()
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(th)
		// Place inside a narrow 420dp container inside a wide 1280dp window to verify el.Size() reactivity.
		ui.Box().Style(s.Width(420), s.Height(s.Fill)).Children(func() {
			RenderDataViz(c, tok, DataVizViewOpts{
				InitialMode: ModeOperate,
				Dataset:     ds,
			})
		})
	}, 1280, 900)
	tt.Frame()
	tt.Frame()

	if !tt.HasText("定量阈值 LLOQ 0.25 · ULOQ 1.20 OD") {
		t.Fatalf("expected LLOQ/ULOQ threshold label, texts=%v", tt.Texts())
	}
}
