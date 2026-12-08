package storybook

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/manuscript"
	"asterlab-mygo-prototype/internal/theme"
)

func TestSCCDiagnosticDetectionAndCleanParity(t *testing.T) {
	// 1. Raw Biofilm fixture: heuristic/role issues emit Advisory/NeedsConfirmation, ZERO false Blocking.
	docRawBF, err := asterdoc.Parse(SCCBiofilmDiagnosticFixture)
	if err != nil {
		t.Fatalf("Parse SCCBiofilmDiagnosticFixture: %v", err)
	}
	diagsBF := asterdoc.DiagnoseDocument(docRawBF, nil)
	assertHasDiag := func(name string, diags []asterdoc.ScientificDiagnostic, code string, sev asterdoc.DiagnosticSeverity) {
		t.Helper()
		for _, d := range diags {
			if d.Code == code && d.Severity == sev {
				return
			}
		}
		t.Fatalf("%s missing diagnostic (%s, %s), got: %+v", name, code, sev, diags)
	}
	for _, d := range diagsBF {
		if d.Severity == asterdoc.SeverityBlocking {
			t.Fatalf("BiofilmRaw must NOT emit Blocking without 100%% physical impossibility, got %+v", d)
		}
		if d.Code == "SCI-02" {
			t.Fatalf("prose mention of CLSM/玻底皿 must NOT emit SCI-02, got %+v", d)
		}
	}
	assertHasDiag("BiofilmRaw", diagsBF, "SCI-01", asterdoc.SeverityAdvisory)
	assertHasDiag("BiofilmRaw", diagsBF, "SCI-01", asterdoc.SeverityNeedsConfirmation)
	assertHasDiag("BiofilmRaw", diagsBF, "SCI-03", asterdoc.SeverityNeedsConfirmation)
	assertHasDiag("BiofilmRaw", diagsBF, "SCI-04", asterdoc.SeverityAdvisory)

	// 2. Raw WB fixture: non-blocking hints stay Advisory.
	docRawWB, err := asterdoc.Parse(SCCWesternBlotDiagnosticFixture)
	if err != nil {
		t.Fatalf("Parse SCCWesternBlotDiagnosticFixture: %v", err)
	}
	diagsWB := asterdoc.DiagnoseDocument(docRawWB, nil)
	for _, d := range diagsWB {
		if d.Severity == asterdoc.SeverityBlocking {
			t.Fatalf("WBRaw must NOT emit Blocking, got %+v", d)
		}
	}
	assertHasDiag("WBRaw", diagsWB, "SCI-01", asterdoc.SeverityAdvisory)
	assertHasDiag("WBRaw", diagsWB, "SCI-05", asterdoc.SeverityAdvisory)
	assertHasDiag("WBRaw", diagsWB, "SCI-06", asterdoc.SeverityAdvisory)

	// 3. Clean schema-reference Biofilm & WB fixtures must have 0 Blocking and 0 NeedsConfirmation.
	for _, tc := range []struct {
		name string
		src  string
	}{
		{"BiofilmClean", SCCBiofilmCleanFixture},
		{"WBClean", SCCWesternBlotCleanFixture},
	} {
		doc, err := asterdoc.Parse(tc.src)
		if err != nil {
			t.Fatalf("Parse %s: %v", tc.name, err)
		}
		diags := asterdoc.DiagnoseDocument(doc, nil)
		for _, d := range diags {
			if d.Severity == asterdoc.SeverityBlocking || d.Severity == asterdoc.SeverityNeedsConfirmation {
				t.Fatalf("%s unexpected blocking/confirmation diagnostic: %+v", tc.name, d)
			}
		}
	}
}

func TestSCCInteractionAndTaskTelemetry(t *testing.T) {
	// Biofilm Clean Craft + Telemetry
	docBF, err := asterdoc.Parse(SCCBiofilmCleanFixture)
	if err != nil {
		t.Fatalf("Parse SCCBiofilmCleanFixture: %v", err)
	}
	graphBF := asterdoc.BuildSciGraph(docBF)
	stBF := manuscript.NewState(docBF, graphBF)

	// Verify factor matrix + Row E Van+Lys + dish topology + replicate caption + sequential letters.
	if len(stBF.Composed.FactorCols) != 3 {
		t.Fatalf("expected 3 factor columns [HAMA Van Lys], got %v", stBF.Composed.FactorCols)
	}
	hasRowE := false
	hasDish := false
	seenLetters := map[string]bool{}
	for _, p := range stBF.Composed.AlignedPanels {
		prefix := strings.SplitN(p.Label, " · ", 2)[0]
		if seenLetters[prefix] {
			t.Fatalf("duplicate aligned panel letter prefix %q in panels %+v", prefix, stBF.Composed.AlignedPanels)
		}
		seenLetters[prefix] = true
		if p.Kind == "plate_glyphs" && p.Topology == "dish" {
			hasDish = true
		}
		if p.Kind == "plate_glyphs" && p.Topology == "plate" {
			if p.PlateRows < 5 {
				t.Fatalf("plate_glyphs PlateRows = %d, want >= 5 to include Row E (Van+Lys)", p.PlateRows)
			}
			for _, c := range p.Cells {
				if c.AxisID == "vl" && c.PlateRow == 4 {
					hasRowE = true
				}
			}
		}
	}
	if !hasRowE || !hasDish {
		t.Fatalf("expected Row E Van+Lys (%v) and structured CLSM dish panel (%v)", hasRowE, hasDish)
	}

	ttBF := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		manuscript.View(stBF)
	}, 1360, 880)
	ttBF.Frame()

	for _, forbidden := range []string{"**4.32", "FORMULA / COMPOSITION", "PREPARATION / CALCULATION", "OPERATE ·", "SharedCondition"} {
		if ttBF.HasText(forbidden) {
			t.Fatalf("forbidden string %q rendered in Biofilm clean manuscript", forbidden)
		}
	}
	if !ttBF.HasText("实验因素矩阵") || !ttBF.HasText("4.32 mL") {
		t.Fatalf("expected factor matrix and bold 4.32 mL in Biofilm clean render")
	}

	// Telemetry 1: Click-to-focus Van+Lys (1 click) + ContextLens zero-reflow + SharedCondition safety.
	clicks := 0
	bBefore, okB := ttBF.Find("Biofilm assay（双支路规范对照）")
	if !okB {
		t.Fatalf("Biofilm title not found")
	}
	if err := ttBF.Click("Van + Lys"); err != nil {
		t.Fatalf("click Van + Lys focus: %v", err)
	}
	clicks++
	ttBF.Frame()
	bAfter, _ := ttBF.Find("Biofilm assay（双支路规范对照）")
	if bBefore.X != bAfter.X || bBefore.W != bAfter.W {
		t.Fatalf("Focus caused layout reflow: before=(%v,%v) after=(%v,%v)", bBefore.X, bBefore.W, bAfter.X, bAfter.W)
	}
	if stBF.Focus.Focus.Peek() != "vl" {
		t.Fatalf("expected Focus=vl after click, got %q", stBF.Focus.Focus.Peek())
	}
	if stBF.Focus.CanPropagateExclusion(manuscript.EdgeSharedCondition) {
		t.Fatalf("SharedCondition MUST NOT propagate outlier exclusion")
	}
	if ttBF.HasText("SharedCondition") {
		t.Fatalf("ContextLens must not expose SharedCondition internal token")
	}

	// Telemetry 2: Controlled Preview -> Validate -> Apply / Cancel
	stBF.SetCalcDraft("calc-bf", map[string]any{
		"stock":  map[string]any{"value": 10.0, "unit": "ug/mL"},
		"target": map[string]any{"value": 50.0, "unit": "ug/mL"},
	})
	if err := stBF.CommitCalcDraft("calc-bf"); err == nil {
		t.Fatalf("expected ValidateCalcDraft to block target (50) > stock (10)")
	}
	stBF.CancelCalcDraft("calc-bf")
	if len(stBF.CalcDrafts["calc-bf"]) != 0 || stBF.WriteError.Peek() != "" {
		t.Fatalf("CancelCalcDraft did not revert cleanly")
	}

	// Telemetry 3: Mobile Execute (402x874) keeps safety redline visible ABOVE collapsible background.
	stBF.MobileMode.Set("execute")
	ttMob := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		manuscript.View(stBF)
	}, 402, 874)
	ttMob.Frame()
	if !ttMob.HasText("下一步骤") || !ttMob.HasText("展开背景说明") {
		t.Fatalf("expected mobile execute controls and collapsed background toggle")
	}
	if err := ttMob.Click("下一步骤"); err != nil {
		t.Fatalf("mobile next step: %v", err)
	}
	clicks++
	ttMob.Frame()
	if !ttMob.HasText("安全红线") {
		t.Fatalf("mobile execute step 2 must keep safety redline unhidden before expanding background prose")
	}

	// Western Blot Clean: single observation caption + rack_1d lanes + zero g-wb leak + discrete frames.
	docWB, err := asterdoc.Parse(SCCWesternBlotCleanFixture)
	if err != nil {
		t.Fatalf("Parse SCCWesternBlotCleanFixture: %v", err)
	}
	stWB := manuscript.NewState(docWB, asterdoc.BuildSciGraph(docWB))
	ttWB := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		manuscript.View(stWB)
	}, 1360, 880)
	ttWB.Frame()
	if ttWB.HasText("g-wb") {
		t.Fatalf("WB clean render must not leak raw internal group ID g-wb")
	}
	if !ttWB.HasText("单次观测值（未提供重复散点）") {
		t.Fatalf("WB clean render must explicitly annotate single-observation data without fake error bars")
	}
	if !ttWB.HasText("WB_20261206_L1.tif") {
		t.Fatalf("WB clean render must preserve discrete source-attributed band image provenance")
	}

	t.Logf("Telemetry summary: clicks=%d, focusSuccess=true, rowEVisible=%v, sharedDish=%v, mobileRedlineVisible=true, validationBlockedBadStock=true",
		clicks, hasRowE, hasDish)
}

func TestExportSCCStorybookScreenshots(t *testing.T) {
	outDir := strings.TrimSpace(os.Getenv("ASTERLAB_EXPORT_SCC_SHOTS"))
	if outDir == "" {
		t.Skip("set ASTERLAB_EXPORT_SCC_SHOTS=<dir> to export SCC Storybook PNGs")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	tok := theme.LightTokens()

	exportShot := func(filename string, w, h int, renderFn func(*ui.Context)) {
		t.Helper()
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			renderFn(c)
		}, float32(w), float32(h))
		tt.Frame()
		img := tt.Image()
		f, err := os.Create(filepath.Join(outDir, filename))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}

	renderManuscriptWithDiag := func(src, panelTitle, focusID string, mobileExec bool) func(*ui.Context) {
		doc, err := asterdoc.Parse(src)
		if err != nil {
			t.Fatalf("parse %s: %v", panelTitle, err)
		}
		graph := asterdoc.BuildSciGraph(doc)
		diags := asterdoc.DiagnoseDocument(doc, graph)
		st := manuscript.NewState(doc, graph)
		if focusID != "" {
			st.Focus.Focus.Set(focusID)
		}
		if mobileExec {
			st.MobileMode.Set("execute")
			st.ExecStepIdx.Set(len(st.Composed.Steps) - 1)
		}
		return func(c *ui.Context) {
			if mobileExec {
				manuscript.View(st)
				return
			}
			ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(tok.Canvas)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing16)), s.Gap(float32(tok.Spacing16))).Children(func() {
					RenderSCCDiagnosticPanel(tok, panelTitle, diags)
					manuscript.View(st)
				})
			})
		}
	}

	// Render full-content screenshots + exact viewport screenshots (1360x880, 900x600, 402x874).
	exportShot("01_biofilm_clean_1360x880.png", 1360, 880, renderManuscriptWithDiag(SCCBiofilmCleanFixture, "Biofilm 规范对照 · 诊断面板", "vl", false))
	exportShot("02_biofilm_diag_1360x880.png", 1360, 880, renderManuscriptWithDiag(SCCBiofilmDiagnosticFixture, "Biofilm 原始矛盾 · SCI-01~04 检出", "", false))
	exportShot("03_wb_clean_1360x880.png", 1360, 880, renderManuscriptWithDiag(SCCWesternBlotCleanFixture, "Western Blot 规范泳道 · 诊断面板", "lps", false))
	exportShot("04_wb_diag_1360x880.png", 1360, 880, renderManuscriptWithDiag(SCCWesternBlotDiagnosticFixture, "Western Blot 原始稿 · SCI-01/05/06 检出", "", false))
	exportShot("05_biofilm_clean_900x600.png", 900, 600, renderManuscriptWithDiag(SCCBiofilmCleanFixture, "Biofilm 紧凑视口 (900×600)", "", false))
	exportShot("06_wb_clean_900x600.png", 900, 600, renderManuscriptWithDiag(SCCWesternBlotCleanFixture, "WB 紧凑视口 (900×600)", "", false))
	exportShot("07_biofilm_mobile_exec_402x874.png", 402, 874, renderManuscriptWithDiag(SCCBiofilmCleanFixture, "", "", true))
	exportShot("08_wb_mobile_exec_402x874.png", 402, 874, renderManuscriptWithDiag(SCCWesternBlotCleanFixture, "", "", true))

	// Also export full-scroll tall manuscript inspection PNGs for Biofilm & WB aligned result panels.
	renderManuscriptFull := func(src, focusID string) func(*ui.Context) {
		doc, err := asterdoc.Parse(src)
		if err != nil {
			t.Fatalf("parse full: %v", err)
		}
		graph := asterdoc.BuildSciGraph(doc)
		st := manuscript.NewState(doc, graph)
		if focusID != "" {
			st.Focus.Focus.Set(focusID)
		}
		return func(c *ui.Context) {
			manuscript.View(st)
		}
	}
	exportShot("09_biofilm_full_1360x1900.png", 1360, 1900, renderManuscriptFull(SCCBiofilmCleanFixture, "vl"))
	exportShot("10_wb_full_1360x1700.png", 1360, 1700, renderManuscriptFull(SCCWesternBlotCleanFixture, "lps"))
	fmt.Printf("Exported 10 SCC Storybook PNGs to %s\n", outDir)
}
