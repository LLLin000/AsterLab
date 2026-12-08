package asterviz

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func TestGroupMatrixProjectionProvider(t *testing.T) {
	p := GroupMatrixProvider{}
	modes := p.SupportedModes()
	if len(modes) != 4 {
		t.Fatalf("expected 4 modes, got %v", modes)
	}

	m := DefaultBiofilmGroupMatrix()
	for _, mode := range modes {
		spec, err := p.BuildScene(ProjectionContext{
			Mode:         mode,
			Precision:    PrecisionProportional,
			ReduceMotion: true,
		}, ScientificObject{
			Kind:    "group_matrix",
			ID:      m.MatrixID,
			Title:   m.Title,
			Payload: &m,
		})
		if err != nil {
			t.Fatalf("BuildScene(%s) error: %v", mode, err)
		}
		if len(spec.Nodes) != 4 {
			t.Fatalf("expected 4 factorial nodes, got %d", len(spec.Nodes))
		}
	}

	// Non-neutral synergy assumption must be rejected
	bad := DefaultBiofilmGroupMatrix()
	bad.Cells[3].Label = "协同增效组"
	if _, err := p.BuildScene(ProjectionContext{Mode: ModeOperate}, ScientificObject{
		Kind:    "group_matrix",
		ID:      bad.MatrixID,
		Payload: &bad,
	}); err == nil {
		t.Fatalf("expected non-neutral synergy label to fail validation")
	}
}

func TestGroupMatrixHoverFocusDimming(t *testing.T) {
	m := DefaultBiofilmGroupMatrix()

	// Default: nothing highlighted or dimmed
	for _, c := range m.Cells {
		hl, dim := m.CellVisualState(c.ID)
		if hl || dim {
			t.Fatalf("default state for %s: hl=%v dim=%v, want false/false", c.ID, hl, dim)
		}
	}

	// Focus on combo cell: combo highlighted, all others dimmed
	m.FocusedCellID = "combo"
	for _, c := range m.Cells {
		hl, dim := m.CellVisualState(c.ID)
		if c.ID == "combo" && (!hl || dim) {
			t.Fatalf("expected combo highlighted and not dimmed")
		}
		if c.ID != "combo" && (hl || !dim) {
			t.Fatalf("expected %s dimmed when combo focused", c.ID)
		}
	}

	// Clear focus, hover Factor A (Van+): van and combo highlighted, ctrl and lys dimmed
	m.FocusedCellID = ""
	m.HoveredFactor = "A"
	for _, c := range m.Cells {
		hl, dim := m.CellVisualState(c.ID)
		if c.FactorA && (!hl || dim) {
			t.Fatalf("expected FactorA+ cell %s highlighted", c.ID)
		}
		if !c.FactorA && (hl || !dim) {
			t.Fatalf("expected FactorA- cell %s dimmed", c.ID)
		}
	}
}

func TestGroupMatrixHeadlessRenders(t *testing.T) {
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
					RenderGroupMatrix(c, tok, GroupMatrixOpts{
						InitialMode:  ModeOperate,
						InitialModel: DefaultBiofilmGroupMatrix(),
					})
				})
			}, tc.w, tc.h)
			tt.Frame()

			for _, want := range []string{"对照组", "Van 单药组", "Lys 单药组", "联合处理组", "n = 3 独立重复"} {
				if !tt.HasText(want) {
					t.Fatalf("%s missing %q", tc.name, want)
				}
			}
		})
	}
}
