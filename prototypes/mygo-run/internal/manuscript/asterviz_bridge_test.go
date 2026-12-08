package manuscript

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/theme"
)

func TestFocusControllerCanonicalSciEdges(t *testing.T) {
	doc, err := asterdoc.Parse(biofilmAsterML)
	if err != nil {
		t.Fatalf("parse biofilmAsterML: %v", err)
	}
	graph := asterdoc.BuildSciGraph(doc)
	st := NewState(doc, graph)

	wantEdges := asterdoc.BuildSciEdges(doc, graph)
	if len(st.Focus.Edges) != len(wantEdges) || len(st.Focus.Edges) == 0 {
		t.Fatalf("FocusController.Edges len = %d, want %d (>0)", len(st.Focus.Edges), len(wantEdges))
	}

	// RelatedObjects delegates to canonical asterdoc.RelatedObjects across all 4 tiers.
	hamaRel := st.Focus.RelatedObjects("hama")
	if len(hamaRel) == 0 {
		t.Fatalf("expected RelatedObjects for group 'hama' to be non-empty")
	}

	// ExclusionScope redline: SharedCondition NEVER propagates exclusion across physical containers.
	scope := st.Focus.ExclusionScope("plate-cv:B2")
	if len(scope) != 1 || scope[0] != "plate-cv:B2" {
		t.Fatalf("ExclusionScope(plate-cv:B2) = %v, want [plate-cv:B2] (must not leak across SharedCondition)", scope)
	}
	if st.Focus.CanPropagateExclusion(EdgeSharedCondition) {
		t.Fatalf("CanPropagateExclusion(EdgeSharedCondition) must be false")
	}
	if !st.Focus.CanPropagateExclusion(EdgeExactObjectRef) {
		t.Fatalf("CanPropagateExclusion(EdgeExactObjectRef) must be true")
	}

	// Focus on "hama" keeps connected objects undimmed while dimming unrelated groups.
	st.Focus.ToggleFocus("hama")
	if st.Focus.IsDimmed("hama") {
		t.Fatalf("active group 'hama' should not be dimmed")
	}
	if !st.Focus.IsDimmed("van") {
		t.Fatalf("unrelated group 'van' should be dimmed when 'hama' is focused")
	}
	for _, e := range hamaRel {
		peer := e.ToID
		if peer == "hama" {
			peer = e.FromID
		}
		if st.Focus.IsDimmed(peer) {
			t.Fatalf("canonical related object %q should remain highlighted when 'hama' is focused", peer)
		}
	}
}

func TestAV10CalculatorBridgeBodyAndOperate(t *testing.T) {
	doc, err := asterdoc.Parse(biofilmAsterML)
	if err != nil {
		t.Fatalf("parse biofilmAsterML: %v", err)
	}
	graph := asterdoc.BuildSciGraph(doc)
	st := NewState(doc, graph)
	st.Focus.ScrollOffset.Set(280)

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		View(st)
	}, 1360, 900)
	tt.Frame()

	// ModeBody should render the compact Transfer BioArt projection + formula rows.
	if !tt.HasText("母液 50.0 mL") {
		t.Fatalf("expected compact Transfer summary in ModeBody")
	}
	if !tt.HasText("各组工作液配方") || !tt.HasText("空白凝胶浸提液") {
		t.Fatalf("expected calculator title and formula rows in ModeBody")
	}

	// Open controlled Operate overlay for calc-dil.
	st.Focus.OpenOperate("calc-dil")
	tt.Frame()

	if !tt.HasText("OPERATE · 各组工作液配方") {
		t.Fatalf("expected OPERATE overlay header when Operate is open")
	}
	if !tt.HasText("应用到方案") || !tt.HasText("稀释响应曲线") {
		t.Fatalf("expected asterviz.RenderCalculatorVerticalSlice controls inside Operate overlay")
	}

	// Preview 100 mL preset: Draft changes, Saved (st.CalcParams) MUST NOT mutate before Apply.
	if err := tt.Click("100 mL"); err != nil {
		t.Fatalf("failed to click 100 mL preset: %v", err)
	}
	tt.Frame()
	if _, committed := st.CalcParams["calc-dil"]; committed {
		t.Fatalf("Preview must not commit to st.CalcParams before Apply")
	}

	// Click Apply ("应用到方案") -> validates via SciMath and commits to st.CalcParams.
	if err := tt.Click("应用到方案"); err != nil {
		t.Fatalf("failed to click 应用到方案: %v", err)
	}
	tt.Frame()

	committed, ok := st.CalcParams["calc-dil"]
	if !ok || committed.StockVolML != 100 {
		t.Fatalf("expected committed StockVolML=100 after Apply, got %+v (ok=%v)", committed, ok)
	}

	// Close Operate overlay and verify scroll position is preserved and ModeBody updated.
	if err := tt.Click("完成"); err != nil {
		t.Fatalf("failed to click 完成: %v", err)
	}
	tt.Frame()

	if st.Focus.OperateModule.Peek() != "" {
		t.Fatalf("expected OperateModule cleared after closing overlay")
	}
	if st.Focus.ScrollOffset.Peek() != 280 {
		t.Fatalf("ScrollOffset mutated by Operate transaction: got %v, want 280", st.Focus.ScrollOffset.Peek())
	}
	if !tt.HasText("母液 100.0 mL") {
		t.Fatalf("expected ModeBody summary to reflect committed 100.0 mL")
	}
}

func TestExportAV10BridgeScreenshots(t *testing.T) {
	outDir := os.Getenv("ASTERLAB_EXPORT_MS_BRIDGE_SHOTS")
	if outDir == "" {
		t.Skip("set ASTERLAB_EXPORT_MS_BRIDGE_SHOTS=<dir> to export PNGs")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outDir, err)
	}

	doc, err := asterdoc.Parse(biofilmAsterML)
	if err != nil {
		t.Fatalf("parse biofilmAsterML: %v", err)
	}
	graph := asterdoc.BuildSciGraph(doc)

	jobs := []struct {
		file    string
		operate bool
		w, h    float32
	}{
		{"av10_bridge_desktop_1360x900.png", true, 1360, 900},
		{"av10_bridge_mobile_402x874.png", true, 402, 874},
	}

	for _, j := range jobs {
		t.Run(j.file, func(t *testing.T) {
			st := NewState(doc, graph)
			if j.operate {
				st.Focus.OpenOperate("calc-dil")
			}
			tt := ui.NewTester(func() {
				c := ui.Current()
				c.SetTheme(theme.LightTheme())
				View(st)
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
