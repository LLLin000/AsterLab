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

func TestPlateSpaceProjectionProvider(t *testing.T) {
	p := PlateSpaceProvider{}
	modes := p.SupportedModes()
	if len(modes) != 4 {
		t.Fatalf("expected 4 modes, got %v", modes)
	}

	m := DefaultBiofilmPlateSpace()
	for _, layer := range AllPlateLayers() {
		m.ActiveLayer = layer
		for _, mode := range modes {
			spec, err := p.BuildScene(ProjectionContext{
				Mode:         mode,
				Precision:    PrecisionProportional,
				ReduceMotion: true,
			}, ScientificObject{
				Kind:    "plate",
				ID:      m.PlateID,
				Title:   m.Title,
				Payload: &m,
			})
			if err != nil {
				t.Fatalf("BuildScene(layer=%s, mode=%s) error: %v", layer, mode, err)
			}
			if spec.Grammar.AnimationDurationMs() != 0 || spec.Grammar.ShouldAnimatePaths() {
				t.Fatalf("expected ReduceMotion to disable animations")
			}
		}
	}
}

func TestPlateSpaceBioVsTechReplicates(t *testing.T) {
	m := DefaultBiofilmPlateSpace()
	summaries := m.GroupSummaries()
	if len(summaries) < 5 {
		t.Fatalf("expected 4 treatment groups + blank, got %d", len(summaries))
	}

	var ctrl, van PlateGroupSummary
	for _, gs := range summaries {
		switch gs.GroupID {
		case "ctrl":
			ctrl = gs
		case "van":
			van = gs
		}
	}

	if ctrl.BioUnits != 3 || ctrl.TotalTechWells != 12 || ctrl.ValidTechWells != 12 {
		t.Fatalf("ctrl unexpected counts: %+v", ctrl)
	}
	// Van has seeded outlier B6 excluded: still 3 bio units, 11/12 valid tech wells
	if van.BioUnits != 3 || van.TotalTechWells != 12 || van.ValidTechWells != 11 || van.ExcludedWells != 1 {
		t.Fatalf("van unexpected counts: %+v", van)
	}
	// Verify Mean is computed across the 3 biological unit means, not inflated by B6 (1.98)
	if math.Abs(van.Mean-0.96) > 0.05 {
		t.Fatalf("expected van Mean ~0.96 after B6 exclusion, got %.4f", van.Mean)
	}
}

func TestPlateSpaceOutlierIsolation(t *testing.T) {
	m := DefaultBiofilmPlateSpace()

	// Exclude A1 (ctrl, Bio-1, TechRep 1)
	if ok := m.ExcludeWell("A1", "边缘效应"); !ok {
		t.Fatalf("expected ExcludeWell(A1) to succeed")
	}
	if m.ExactObjectRef("A1") != "plate-cv-96:A1" {
		t.Fatalf("unexpected ExactObjectRef: %s", m.ExactObjectRef("A1"))
	}

	// Only A1 should be newly excluded; A2 (same Bio-1, same ctrl group) must stay valid
	if !m.WellByCoord("A1").Excluded {
		t.Fatalf("expected A1 to be excluded")
	}
	if m.WellByCoord("A2").Excluded || m.WellByCoord("B1").Excluded {
		t.Fatalf("outlier exclusion must NOT propagate to sibling wells in the same group")
	}

	// SharedCondition linked container (clsm-dish-ctrl) must NEVER be excluded
	for _, ref := range m.LinkedContainers {
		if ref.Excluded {
			t.Fatalf("SharedCondition container %s must NEVER be excluded", ref.ContainerID)
		}
	}

	// SharedCondition only propagates visual highlight during Hover/Focus
	m.FocusedGroupID = "ctrl"
	for _, ref := range m.LinkedContainers {
		hl := m.IsLinkedHighlighted(ref)
		if ref.GroupID == "ctrl" && !hl {
			t.Fatalf("expected SharedCondition container %s to highlight on ctrl focus", ref.ContainerID)
		}
		if ref.GroupID != "ctrl" && hl {
			t.Fatalf("expected non-ctrl container %s not to highlight on ctrl focus", ref.ContainerID)
		}
	}
}

func TestPlateSpaceHeadlessRenders(t *testing.T) {
	cases := []struct {
		name string
		dark bool
		w, h float32
	}{
		{"desktop_light", false, 1360, 900},
		{"desktop_dark", true, 1360, 900},
		{"mobile_402x874", false, 402, 874},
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
					RenderPlateSpace(c, tok, PlateSpaceOpts{
						InitialMode:  ModeOperate,
						InitialModel: DefaultBiofilmPlateSpace(),
					})
				})
			}, tc.w, tc.h)
			tt.Frame()

			for _, want := range []string{"Inline", "Table", "Transfer", "Operate", "分组", "样本", "单位", "读数", "质控"} {
				if !tt.HasText(want) {
					t.Fatalf("%s missing %q", tc.name, want)
				}
			}
		})
	}
}

func TestExportPlateAndGroupScreenshots(t *testing.T) {
	outDir := os.Getenv("ASTERLAB_EXPORT_ASTERVIZ_SHOTS")
	if outDir == "" {
		t.Skip("set ASTERLAB_EXPORT_ASTERVIZ_SHOTS=<dir> to export PNGs")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outDir, err)
	}

	jobs := []struct {
		file string
		dark bool
		w, h float32
	}{
		{"av_plate_group_light_1360x900.png", false, 1360, 900},
		{"av_plate_group_dark_1360x900.png", true, 1360, 900},
		{"av_plate_group_mobile_402x874.png", false, 402, 874},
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
				ui.Column().Style(s.Width(s.Fill), s.Padding(pad), s.Background(tok.Canvas), s.Gap(float32(tok.Spacing16))).Children(func() {
					RenderGroupMatrix(c, tok, GroupMatrixOpts{
						InitialMode:  ModeOperate,
						InitialModel: DefaultBiofilmGroupMatrix(),
					})
					RenderPlateSpace(c, tok, PlateSpaceOpts{
						InitialMode:  ModeOperate,
						InitialModel: DefaultBiofilmPlateSpace(),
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
