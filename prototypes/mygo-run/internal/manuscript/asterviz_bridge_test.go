package manuscript

import (
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	coreviz "github.com/LLLin000/AsterCore/asterviz"
	"github.com/LLLin000/AsterCore/asterviz/ir"
	"github.com/LLLin000/AsterCore/vizui"
	"github.com/LLLin000/AsterCore/vizui/asterviz_atoms"
	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/asterviz"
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

	var committedMod string
	var committedProps map[string]any
	st.OnUpdateModule = func(moduleID string, props map[string]any) error {
		committedMod = moduleID
		committedProps = props
		return nil
	}

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		View(st)
	}, 1360, 900)
	tt.Frame()

	// ModeBody should render the authoritative Biofilm 4.32 mL / 21.6 µL / 43.2 µL formula table verbatim,
	// with ZERO hardcoded 500 mL PBS bottle and ZERO fabricated 4.38 mL summation!
	if tt.HasText("500 mL") || tt.HasText("10× PBS") {
		t.Fatalf("must NOT render hardcoded 500 mL PBS bottle in ModeBody")
	}
	if tt.HasText("4.38") || tt.HasText("4.38 mL") {
		t.Fatalf("must NOT fabricate 4.38 mL sum across heterogeneous formula rows")
	}
	if !tt.HasText("各组工作液配方") || !tt.HasText("空白凝胶浸提液") || !tt.HasText("4.32 mL") ||
		(!tt.HasText("21.6 μL") && !tt.HasText("21.6 µL")) ||
		(!tt.HasText("43.2 μL") && !tt.HasText("43.2 µL")) {
		t.Fatalf("expected authoritative Biofilm calculator title and verbatim 4.32 mL / 21.6 μL / 43.2 μL rows in ModeBody, texts=%q", tt.Texts())
	}

	vd, _, cd := BuildAbstractCalcViewData(doc, ModuleRef{
		ID:     "calc-dil",
		Kind:   "calculator",
		Title:  "各组工作液配方",
		Module: findModuleInDoc(doc, "calc-dil"),
	}, asterviz.DensityBody, 1360, st.ProjectionPrefs)
	if cd.Structure != asterdoc.CalcStructureFormulaTable || vd.TargetVolumeText != "" || len(vd.Segments) != 0 || len(vd.ContainerCandidates) != 0 {
		t.Fatalf("expected CalcStructureFormulaTable to avoid summing/ratio-bar, got struct=%q targetVol=%q segs=%d cands=%d",
			cd.Structure, vd.TargetVolumeText, len(vd.Segments), len(vd.ContainerCandidates))
	}

	// Open controlled Operate overlay for calc-dil.
	st.Focus.OpenOperate("calc-dil")
	tt.Frame()

	if tt.HasText("4.38") || tt.HasText("4.38 mL") {
		t.Fatalf("must NOT fabricate 4.38 mL sum inside Operate overlay")
	}
	if !tt.HasText("参数与操作 · 各组工作液配方") {
		t.Fatalf("expected 参数与操作 overlay header when Operate is open")
	}
	if !tt.HasText("应用到方案") || !tt.HasText("配液规模") {
		t.Fatalf("expected authoritative Operate controls inside Operate overlay")
	}

	// Preview 2× scale: Draft changes, OnUpdateModule MUST NOT be called before Apply.
	if err := tt.Click("2× 倍增"); err != nil {
		t.Fatalf("failed to click 2× 倍增 preset: %v", err)
	}
	tt.Frame()
	if committedMod != "" {
		t.Fatalf("Preview must not call OnUpdateModule before Apply")
	}
	if len(st.CalcDrafts["calc-dil"]) == 0 {
		t.Fatalf("expected preview draft stored in st.CalcDrafts[calc-dil]")
	}
	if !tt.HasText("8.64 mL") {
		t.Fatalf("expected live preview to show 8.64 mL after 2× scale")
	}

	// Click Apply ("应用到方案") -> invokes OnUpdateModule and clears draft.
	if err := tt.Click("应用到方案"); err != nil {
		t.Fatalf("failed to click 应用到方案: %v", err)
	}
	tt.Frame()

	if committedMod != "calc-dil" || len(committedProps) == 0 {
		t.Fatalf("expected OnUpdateModule called for calc-dil, got (%q, %v)", committedMod, committedProps)
	}
	if len(st.CalcDrafts["calc-dil"]) != 0 {
		t.Fatalf("expected CalcDrafts cleared after successful Apply")
	}

	// Close Operate overlay and verify scroll position is preserved.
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
}

func TestHUVECCalculatorBridgeAuthoritative(t *testing.T) {
	huvecSrc := `---
id: test-huvec-calc
title: HUVEC 成管测定
---
# HUVEC 成管测定

` + "```asterlab" + `
kind: group_table
id: gt-huvec
schema: 1
title: 实验分组
rows:
  - id: g3
    name: 3% GelMA
    role: control
    technical_repeats: 4
  - id: g5
    name: 5% GelMA
    role: treatment
    technical_repeats: 4
` + "```" + `

` + "```asterlab" + `
kind: plate
id: plate-huvec
schema: 1
title: 12 孔板
format: 12
rows: 3
columns: 4
groups:
  g3: [A1, A2, A3, A4]
  g5: [B1, B2, B3, B4]
` + "```" + `

#@ 1. 配液 {#prep}
- 配制 VEGF 与铺胶体系

` + "```asterlab" + `
kind: calculator
id: blk-huvec-vegf-dil
schema: 1
title: VEGF 因子稀释
mode: dilution
stock: {value: 100, unit: ug/mL}
target: {value: 50, unit: ng/mL}
final_volume: {value: 8, unit: mL}
` + "```" + `

#@ 2. 铺胶混液 {#mix}
- 分装 GelMA 混液

` + "```asterlab" + `
kind: calculator
id: blk-huvec-mix
schema: 1
title: 12 孔板铺胶反应体系分装
mode: group_mastermix
plate_ref: plate-huvec
volume_per_unit: {value: 500, unit: uL}
excess_ratio: 0.15
components:
  - name: GelMA 凝胶前驱液
    target_percent: 5
  - name: LAP 光引发剂
    stock_percent: 2.5
    target_percent: 0.25
` + "```" + `
`
	doc, err := asterdoc.Parse(huvecSrc)
	if err != nil {
		t.Fatalf("parse huvecSrc: %v", err)
	}
	st := NewState(doc, nil)

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		View(st)
	}, 1360, 900)
	tt.Frame()

	if tt.HasText("500 mL") || tt.HasText("10× PBS") {
		t.Fatalf("HUVEC calculator must NOT render hardcoded 500 mL PBS")
	}
	if !tt.HasText("VEGF 因子稀释") || !tt.HasText("8 mL") {
		t.Fatalf("expected authoritative VEGF 8 mL dilution in HUVEC manuscript")
	}
	if !tt.HasText("12 孔板铺胶反应体系分装") || !tt.HasText("GelMA 凝胶前驱液") {
		t.Fatalf("expected authoritative group_mastermix components in HUVEC manuscript")
	}
}

func TestDensityPersistenceAcrossEditsAndTabs(t *testing.T) {
	doc, err := asterdoc.Parse(biofilmAsterML)
	if err != nil {
		t.Fatalf("parse biofilmAsterML: %v", err)
	}
	st := NewState(doc, nil)
	st.SetModuleDensity("calc-dil", asterviz.DensityCompact)

	if got := st.ProjectionPrefs.PinnedDensity["calc-dil"]; got != asterviz.DensityCompact {
		t.Fatalf("expected PinnedDensity[calc-dil]=compact, got %q", got)
	}

	// Simulate parameter edit / tab rebuild restoring UserProjectionPrefs.
	cloned := st.CloneProjectionPrefs()
	st2 := NewState(doc, nil)
	st2.RestoreProjectionPrefs(cloned)

	if got := st2.ProjectionPrefs.PinnedDensity["calc-dil"]; got != asterviz.DensityCompact {
		t.Fatalf("expected restored PinnedDensity[calc-dil]=compact after edit/tab switch, got %q", got)
	}

	vd, dec, _ := BuildAbstractCalcViewData(doc, ModuleRef{
		ID:     "calc-dil",
		Kind:   "calculator",
		Title:  "各组工作液配方",
		Module: findModuleInDoc(doc, "calc-dil"),
	}, asterviz.DensityBody, 1360, st2.ProjectionPrefs)
	if dec.Density != asterviz.DensityCompact || vd.Density != asterviz.DensityCompact {
		t.Fatalf("expected ResolveProjection to honor persisted DensityCompact, got decision=%q viewData=%q", dec.Density, vd.Density)
	}
}

func TestRunLockIsolationAndErrorKeepsDraftOpen(t *testing.T) {
	doc, err := asterdoc.Parse(biofilmAsterML)
	if err != nil {
		t.Fatalf("parse biofilmAsterML: %v", err)
	}
	st := NewState(doc, nil)
	st.SetCalcDraft("calc-dil", map[string]any{"title": "修改后"})

	// 1. Run-locked state rejects writeback, preserves draft, and surfaces error.
	st.IsRunLocked = true
	if err := st.CommitCalcDraft("calc-dil"); err == nil {
		t.Fatalf("expected CommitCalcDraft to fail when IsRunLocked=true")
	}
	if len(st.CalcDrafts["calc-dil"]) == 0 {
		t.Fatalf("expected preview draft kept open on Run-lock error")
	}
	if !strings.Contains(st.WriteError.Peek(), "plan_snapshot") {
		t.Fatalf("expected WriteError to mention plan_snapshot, got %q", st.WriteError.Peek())
	}

	// 2. Callback error also keeps preview draft open and surfaces error.
	st.IsRunLocked = false
	st.OnUpdateModule = func(moduleID string, props map[string]any) error {
		return errors.New("simulated write failure")
	}
	if err := st.CommitCalcDraft("calc-dil"); err == nil {
		t.Fatalf("expected CommitCalcDraft to return callback error")
	}
	if len(st.CalcDrafts["calc-dil"]) == 0 {
		t.Fatalf("expected preview draft kept open on write error")
	}
	if st.WriteError.Peek() != "simulated write failure" {
		t.Fatalf("expected WriteError=%q, got %q", "simulated write failure", st.WriteError.Peek())
	}

	// 3. Tab/doc switch cancels pending uncommitted preview cleanly.
	st.CancelAllDrafts()
	if len(st.CalcDrafts) != 0 || st.WriteError.Peek() != "" {
		t.Fatalf("expected CancelAllDrafts to clear drafts and WriteError")
	}
}

func TestOptimisticConcurrencyPatchConflictAndDraftPreservation(t *testing.T) {
	doc, err := asterdoc.Parse(biofilmAsterML)
	if err != nil {
		t.Fatalf("parse biofilmAsterML: %v", err)
	}
	st := NewState(doc, nil)
	if st.Revision != 1 || st.DocumentID != "exp-007" {
		t.Fatalf("expected initial Revision=1 and DocumentID=exp-007, got rev=%d id=%q", st.Revision, st.DocumentID)
	}

	backendRev := uint64(2) // Simulate concurrent edit advancing backend to rev 2
	backendOverwrite := false
	var lastCmd ModulePatchCommand
	st.OnPatchModule = func(cmd ModulePatchCommand) error {
		lastCmd = cmd
		if cmd.BaseRevision != backendRev {
			return ErrRevisionConflict
		}
		backendOverwrite = true
		backendRev++
		return nil
	}

	// Stage a preview draft including identity keys to verify patch-only filtering.
	st.SetCalcDraft("calc-dil", map[string]any{
		"id":     "stale-id-should-strip",
		"kind":   "calculator",
		"schema": 1,
		"title":  "调整后工作液配方",
	})

	// Stale BaseRevision (1 != 2) must fail with ErrRevisionConflict, not overwrite, and keep draft.
	err = st.CommitCalcDraft("calc-dil")
	if !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("expected ErrRevisionConflict, got %v", err)
	}
	if backendOverwrite {
		t.Fatalf("stale BaseRevision must NOT overwrite backend state")
	}
	if lastCmd.BaseRevision != 1 || lastCmd.ModuleID != "calc-dil" || lastCmd.DocumentID != "exp-007" {
		t.Fatalf("unexpected ModulePatchCommand metadata: %+v", lastCmd)
	}
	if _, hasID := lastCmd.Patches["id"]; hasID {
		t.Fatalf("ModulePatchCommand.Patches must strip whole-object identity keys")
	}
	if len(st.CalcDrafts["calc-dil"]) == 0 {
		t.Fatalf("expected preview draft kept open on ErrRevisionConflict")
	}
	if !strings.Contains(st.WriteError.Peek(), "冲突") {
		t.Fatalf("expected conflict banner message in WriteError, got %q", st.WriteError.Peek())
	}

	// Render Operate overlay and verify conflict banner is visibly surfaced while draft stays intact.
	st.Focus.OpenOperate("calc-dil")
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		View(st)
	}, 1360, 900)
	tt.Frame()
	if !tt.HasText("文档版本冲突") || !tt.HasText("取消预览") {
		t.Fatalf("expected visible conflict banner and preserved draft controls in Operate UI")
	}

	// Syncing st.Revision to backendRev allows patch commit to succeed.
	st.Revision = backendRev
	if err := st.CommitCalcDraft("calc-dil"); err != nil {
		t.Fatalf("expected CommitCalcDraft to succeed at matching revision, got %v", err)
	}
	if !backendOverwrite || st.Revision != 3 || len(st.CalcDrafts["calc-dil"]) != 0 || st.WriteError.Peek() != "" {
		t.Fatalf("unexpected post-commit state: overwrite=%v rev=%d drafts=%v err=%q",
			backendOverwrite, st.Revision, st.CalcDrafts, st.WriteError.Peek())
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
		dark    bool
		w, h    float32
	}{
		{"biofilm_body_desktop_light_1360x900.png", false, false, 1360, 900},
		{"biofilm_body_desktop_dark_1360x900.png", false, true, 1360, 900},
		{"biofilm_operate_desktop_light_1360x900.png", true, false, 1360, 900},
		{"biofilm_body_mobile_402x874.png", false, false, 402, 874},
		{"biofilm_operate_mobile_402x874.png", true, false, 402, 874},
	}

	for _, j := range jobs {
		t.Run(j.file, func(t *testing.T) {
			st := NewState(doc, graph)
			if j.operate {
				st.Focus.OpenOperate("calc-dil")
			}
			tt := ui.NewTester(func() {
				c := ui.Current()
				if j.dark {
					c.SetTheme(theme.DarkTheme())
				} else {
					c.SetTheme(theme.LightTheme())
				}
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

func TestManuscriptSharedVizUIBridge(t *testing.T) {
	tok := theme.LightTokens()
	ctx := ProjectionContext{
		Layout: NewLayoutContext(tok, false, 960),
	}

	scenes := []struct {
		name   string
		st     *vizui.SceneCardState
		expect string
	}{
		{"dilution", vizui.NewSceneCardState(coreviz.NewDilutionGalleryScene()), "1.92 mL"},
		{"multicomp", vizui.NewSceneCardState(coreviz.NewMultiComponentGalleryScene()), "5.00 mL"},
		{"ladder", vizui.NewSceneCardState(coreviz.NewDilutionLadderGalleryScene()), "100.0 μM"},
		{"allocation", vizui.NewSceneCardState(coreviz.NewAllocationGalleryScene()), "14 slides"},
		{"plate", vizui.NewSceneCardState(coreviz.NewPlateGalleryScene()), "16 / 96 wells"},
		{"curve", vizui.NewSceneCardState(coreviz.NewStandardCurveGalleryScene()), "BCA protein standard curve"},
	}

	for _, tc := range scenes {
		t.Run(tc.name, func(t *testing.T) {
			tt := ui.NewTester(func() {
				if !RenderSharedEditorialScene(ctx, tc.st, coreviz.DensityBody) {
					t.Fatalf("expected RenderSharedEditorialScene to handle %s", tc.name)
				}
			}, 960, 540)
			tt.Frame()
			if !tt.HasText(tc.expect) {
				t.Fatalf("%s: expected %q in rendered manuscript bridge, got %v", tc.name, tc.expect, tt.Texts())
			}
		})
	}

	t.Run("manuscript_step", func(t *testing.T) {
		dilSt := vizui.NewSceneCardState(coreviz.NewDilutionGalleryScene())
		allocSt := vizui.NewSceneCardState(coreviz.NewAllocationGalleryScene())
		tt := ui.NewTester(func() {
			RenderSharedManuscriptStep(ctx, dilSt, allocSt, coreviz.DefaultStainingTimeline())
		}, 960, 820)
		tt.Frame()
		if !tt.HasText("02 · 一抗孵育") || !tt.HasText("14 slides") || !tt.HasText("14.5 h total") {
			t.Fatalf("expected shared manuscript step readouts, got %v", tt.Texts())
		}
	})

	t.Run("shared_editorial_tree", func(t *testing.T) {
		sc := coreviz.NewMultiComponentGalleryScene()
		sc.Spec.Components = append(sc.Spec.Components, coreviz.ComponentDecl{
			ID:       "doc_sheet",
			Type:     "manuscript",
			Children: []string{"multi_root"},
		})
		sc.Spec.Root = "doc_sheet"
		st := vizui.NewSceneCardState(sc)
		tt := ui.NewTester(func() {
			RenderSharedEditorialTree(ctx, st)
		}, 960, 540)
		tt.Frame()
		if !tt.HasText("5.00 mL") || !tt.HasText("10× PBS Buffer") {
			t.Fatalf("expected shared editorial tree readouts, got %v", tt.Texts())
		}
	})

	t.Run("shared_coauthor_sheet", func(t *testing.T) {
		sc := coreviz.NewMultiComponentGalleryScene()
		sc.Spec.Components = append(sc.Spec.Components, coreviz.ComponentDecl{
			ID:       "doc_sheet",
			Type:     "manuscript",
			Children: []string{"multi_root"},
		})
		sc.Spec.Root = "doc_sheet"
		st := vizui.NewSceneCardState(sc)
		tt := ui.NewTester(func() {
			RenderSharedCoauthorSheet(ctx, st)
		}, 960, 540)
		tt.Frame()
		if err := tt.Click("Edit multi_root"); err != nil {
			t.Fatalf("click Edit multi_root: %v", err)
		}
		tt.Frame()
		if !tt.HasText("+ Note") || !tt.HasText("Done") {
			t.Fatalf("expected in-place coauthor toolbar in AsterLab manuscript, got %v", tt.Texts())
		}
	})
}

func TestManuscriptDocumentIRBridgeLive(t *testing.T) {
	irDoc := &ir.DocumentIR{
		SchemaVersion: ir.SchemaVersionV1,
		ID:            "ms-live-ir",
		Title:         "Manuscript Dynamic Panel",
		Root:          "root",
		StateDecls: []ir.StateDecl{
			{ID: "vol_ml", Type: ir.StateNumber, Value: 12.5, Unit: "mL"},
		},
		Nodes: map[string]*ir.ComponentInstance{
			"root": {
				ID:    "root",
				DefID: "card",
				Title: "Reagent Summary Card",
				SlotChildren: map[string][]string{
					"children": {"m_vol", "note"},
				},
			},
			"m_vol": {
				ID:       "m_vol",
				DefID:    "metric",
				Props:    map[string]any{"label": "Total Volume", "unit": "mL"},
				Bindings: map[string]string{"value": "$state.vol_ml"},
			},
			"note": {
				ID:    "note",
				DefID: "callout",
				Props: map[string]any{"title": "Preparation", "text": "Keep buffer chilled at 4 C."},
			},
		},
	}

	reg := NewDefaultRegistry()
	InstallAsterVizBridge(reg, nil)
	entry, ok := reg.Get("asterviz")
	if !ok {
		t.Fatal("expected asterviz entry registered in ProjectionRegistry")
	}

	mod := ModuleRef{
		ID:    "mod-ir-1",
		Kind:  "asterviz",
		Title: "Dynamic Summary",
		Data:  map[string]any{"document_ir": irDoc},
	}
	if ExtractModuleDocumentIR(mod) == nil {
		t.Fatal("ExtractModuleDocumentIR returned nil for Data[document_ir]")
	}

	for _, tc := range []struct {
		name string
		tok  theme.Tokens
	}{
		{"Light", theme.LightTokens()},
		{"Dark", theme.DarkTokens()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := ProjectionContext{
				Layout: LayoutContext{
					Tokens:        tc.tok,
					ViewportWidth: 960,
				},
			}
			ttBody := ui.NewTester(func() {
				entry.RenderBody(ctx, mod)
			}, 960, 480)
			ttBody.Frame()
			bodyText := strings.Join(ttBody.Texts(), "\n")
			if !strings.Contains(bodyText, "Reagent Summary Card") || !strings.Contains(bodyText, "12.5") || !strings.Contains(bodyText, "Keep buffer chilled at 4 C.") {
				t.Fatalf("unexpected Manuscript DocumentIR Body render:\n%s", bodyText)
			}

			// Verify calculator modules carrying compiled DocumentIR also route through asterviz_atoms.
			calcMod := ModuleRef{
				ID:    "calc-ir-1",
				Kind:  "calculator",
				Title: "IR Calc",
				Data:  map[string]any{"ir": irDoc},
			}
			calcEntry, ok := reg.Get("calculator")
			if !ok {
				t.Fatal("expected calculator entry registered")
			}
			ttCalc := ui.NewTester(func() {
				calcEntry.RenderCompact(ctx, calcMod)
			}, 960, 480)
			ttCalc.Frame()
			if !strings.Contains(strings.Join(ttCalc.Texts(), "\n"), "Reagent Summary Card") {
				t.Fatalf("expected calculator carrying DocumentIR to render via asterviz_atoms, got %v", ttCalc.Texts())
			}

			// Direct RenderManuscriptDocumentIR helper check.
			ttDirect := ui.NewTester(func() {
				RenderManuscriptDocumentIR(ctx, irDoc, nil, nil, asterviz_atoms.DensityWorkspace, nil)
			}, 960, 480)
			ttDirect.Frame()
			if !strings.Contains(strings.Join(ttDirect.Texts(), "\n"), "Total Volume") {
				t.Fatalf("expected direct RenderManuscriptDocumentIR output, got %v", ttDirect.Texts())
			}
		})
	}
}
