package asterdoc

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func TestSprint6PlateKeyboardFlow(t *testing.T) {
	pl := &Plate{
		ID:     "pl-s6",
		Format: 96,
		Rows:   8,
		Columns: 12,
		Groups: map[string][]string{},
	}
	st := &PlateKeyState{}
	groups := []string{"g-ctrl", "g-treat"}

	// First arrow initializes focus on A1; subsequent arrows move A1 -> A2 -> B2.
	if mut := ApplyPlateKeyAction(pl, st, "right", false, groups); mut {
		t.Fatalf("arrow navigation should not mutate plate data")
	}
	if got := strings.Join(st.SelectedWells, ","); got != "A1" {
		t.Fatalf("initial arrow selected %q, want A1", got)
	}
	ApplyPlateKeyAction(pl, st, "right", false, groups)
	if got := strings.Join(st.SelectedWells, ","); got != "A2" {
		t.Fatalf("after right selected %q, want A2", got)
	}
	ApplyPlateKeyAction(pl, st, "down", false, groups)
	if got := strings.Join(st.SelectedWells, ","); got != "B2" {
		t.Fatalf("after down selected %q, want B2", got)
	}

	// Shift+Arrow extends rectangular selection from anchor B2 to C4 (2x3 = 6 wells).
	ApplyPlateKeyAction(pl, st, "right", true, groups)
	ApplyPlateKeyAction(pl, st, "right", true, groups)
	ApplyPlateKeyAction(pl, st, "down", true, groups)
	wantRect := "B2,B3,B4,C2,C3,C4"
	if got := strings.Join(st.SelectedWells, ","); got != wantRect {
		t.Fatalf("Shift+Arrow rect = %q, want %q", got, wantRect)
	}

	// Digit '1' assigns rectangle to first group ("g-ctrl").
	if mut := ApplyPlateKeyAction(pl, st, "1", false, groups); !mut {
		t.Fatalf("digit '1' should mutate plate groups")
	}
	if got := strings.Join(pl.Groups["g-ctrl"], ","); got != wantRect {
		t.Fatalf("g-ctrl = %q, want %q", got, wantRect)
	}

	// Move to A1 (single well) and assign digit '2' -> "g-treat".
	ApplyPlateKeyAction(pl, st, "up", false, groups)
	ApplyPlateKeyAction(pl, st, "left", false, groups)
	ApplyPlateKeyAction(pl, st, "left", false, groups)
	ApplyPlateKeyAction(pl, st, "left", false, groups)
	ApplyPlateKeyAction(pl, st, "left", false, groups) // clamped at col 0
	if got := strings.Join(st.SelectedWells, ","); got != "B1" {
		t.Fatalf("clamped left expected B1, got %q", got)
	}
	if mut := ApplyPlateKeyAction(pl, st, "2", false, groups); !mut {
		t.Fatalf("digit '2' should mutate plate groups")
	}
	if got := strings.Join(pl.Groups["g-treat"], ","); got != "B1" {
		t.Fatalf("g-treat = %q, want B1", got)
	}

	// Space toggles excluded state on selected well(s).
	if mut := ApplyPlateKeyAction(pl, st, "space", false, groups); !mut {
		t.Fatalf("space should mutate excluded_wells")
	}
	if got := strings.Join(pl.ExcludedWells, ","); got != "B1" {
		t.Fatalf("excluded_wells after space = %q, want B1", got)
	}
	if mut := ApplyPlateKeyAction(pl, st, "space", false, groups); !mut {
		t.Fatalf("second space should un-exclude B1")
	}
	if len(pl.ExcludedWells) != 0 {
		t.Fatalf("expected excluded_wells empty after second space, got %v", pl.ExcludedWells)
	}

	// Verify 384-well clamp boundaries as well.
	pl384 := &Plate{ID: "pl-384", Format: 384, Rows: 16, Columns: 24}
	st384 := &PlateKeyState{Active: true, CursorRow: 15, CursorCol: 23, SelectedWells: []string{"P24"}}
	ApplyPlateKeyAction(pl384, st384, "down", false, groups)
	ApplyPlateKeyAction(pl384, st384, "right", false, groups)
	if got := strings.Join(st384.SelectedWells, ","); got != "P24" {
		t.Fatalf("384-well clamp failed: got %q, want P24", got)
	}
}

func TestSprint6DataTableUniqueGuardAndFillDown(t *testing.T) {
	cols := []map[string]any{
		{"key": "sample_id", "label": "样本 ID", "value_kind": "text"},
		{"key": "i7_index", "label": "i7 Barcode", "value_kind": "text", "unique": true},
		{"key": "note", "label": "备注", "value_kind": "text"},
	}
	rows := []map[string]any{
		{"sample_id": "S1", "i7_index": "ATGCGA", "note": "文库A"},
		{"sample_id": "S2", "i7_index": "", "note": ""},
		{"sample_id": "S3", "i7_index": " atgcga ", "note": ""},
		{"sample_id": "S4", "i7_index": "TTGACC", "note": ""},
	}

	dupMap := computeDataTableUniqueDuplicates(cols, rows)
	// Row 2 (index 2, 3rd row) collides with row 0 (index 0, 1st row); empty cell ignored; TTGACC unique.
	if firstRow, ok := lookupUniqueDuplicate(dupMap, "i7_index", 2); !ok || firstRow != 0 {
		t.Fatalf("expected row 2 collision with row 0, got ok=%v firstRow=%d", ok, firstRow)
	}
	if _, ok := lookupUniqueDuplicate(dupMap, "i7_index", 1); ok {
		t.Fatalf("empty unique cell should not be flagged as duplicate")
	}
	if _, ok := lookupUniqueDuplicate(dupMap, "i7_index", 3); ok {
		t.Fatalf("distinct barcode TTGACC should not be flagged as duplicate")
	}

	// Render unified data_table and confirm conflict warning glyph appears.
	colsAny := make([]any, len(cols))
	for i, c := range cols {
		colsAny[i] = c
	}
	rowsAny := make([]any, len(rows))
	for i, r := range rows {
		rowsAny[i] = r
	}
	dtData := map[string]any{
		"kind":    "data_table",
		"id":      "dt-s6-uniq",
		"title":   "NGS Index 校验表",
		"columns": colsAny,
		"rows":    rowsAny,
	}
	v := &View{
		Doc:         &Document{Modules: []Module{{Kind: "data_table", ID: "dt-s6-uniq", Data: dtData}}},
		Mode:        ModeDesign,
		UnifiedLive: true,
	}
	tt := ui.NewTesterWith(func() {
		v.renderDataTable(dtData)
	}, 960, 480, ui.TesterOptions{})
	if !tt.HasText("⚠") {
		t.Fatalf("expected duplicate warning indicator ⚠ rendered for colliding NGS Index barcode")
	}

	// Ctrl+D Fill-Down helper copies cell from row above.
	if val, ok := fillDownCellValue(rows, 1, "note"); !ok || val != "文库A" {
		t.Fatalf("fillDownCellValue row 1 note = (%q, %v), want (文库A, true)", val, ok)
	}
	if _, ok := fillDownCellValue(rows, 0, "note"); ok {
		t.Fatalf("fillDownCellValue row 0 should return ok=false")
	}
}

func TestSprint6FormulaErrorTooltipAndNgULToNM(t *testing.T) {
	// Division by zero
	_, errDiv0 := EvalFormula("a / b", map[string]float64{"a": 10, "b": 0})
	if errDiv0 == nil {
		t.Fatalf("expected division by zero error")
	}
	if got := formatFormulaErrorReason(errDiv0); !strings.Contains(got, "除数为 0") {
		t.Fatalf("div0 Chinese reason = %q, want substring '除数为 0'", got)
	}

	// Missing variable / unknown column
	_, errVar := EvalFormula("unknown_col + 1", map[string]float64{"a": 1})
	if errVar == nil {
		t.Fatalf("expected missing variable error")
	}
	if got := formatFormulaErrorReason(errVar); !strings.Contains(got, "未知列名") || !strings.Contains(got, "unknown_col") {
		t.Fatalf("missing var Chinese reason = %q, want '未知列名 unknown_col'", got)
	}

	// Syntax error
	_, errSyn := EvalFormula("(a + b", map[string]float64{"a": 1, "b": 2})
	if errSyn == nil {
		t.Fatalf("expected syntax error")
	}
	if got := formatFormulaErrorReason(errSyn); !strings.Contains(got, "语法错误") {
		t.Fatalf("syntax Chinese reason = %q, want substring '语法错误'", got)
	}

	// ng/µL -> nM preset: 200 ng/µL @ 450 bp ≈ 673.4007 nM
	nm, err := EvalNgULToNM(200, 450)
	if err != nil {
		t.Fatalf("EvalNgULToNM failed: %v", err)
	}
	wantNM := (200.0 * 1e6) / (660.0 * 450.0)
	if math.Abs(nm-wantNM) > 1e-6 || math.Abs(nm-673.4) > 0.01 {
		t.Fatalf("EvalNgULToNM(200, 450) = %.6f, want %.6f (~673.4 nM)", nm, wantNM)
	}
}

func TestSprint6XYCurveDualYAxisAndEventLines(t *testing.T) {
	cols := []map[string]any{
		{"key": "time_h", "label": "发酵时间", "unit": "h", "value_kind": "number"},
		{"key": "od600", "label": "OD600", "unit": "AU", "value_kind": "number"},
		{"key": "do_pct", "label": "溶氧 DO", "unit": "%", "value_kind": "number"},
	}
	rows := []map[string]any{
		{"time_h": 0.0, "od600": 0.12, "do_pct": 98.0},
		{"time_h": 2.0, "od600": 0.48, "do_pct": 82.0},
		{"time_h": 4.0, "od600": 1.15, "do_pct": 54.0},
		{"time_h": 6.0, "od600": 2.40, "do_pct": 31.0},
		{"time_h": 8.0, "od600": 3.65, "do_pct": 28.0},
		{"time_h": 10.0, "od600": 4.10, "do_pct": 42.0},
	}
	curveCfg := map[string]any{
		"x_col":    "time_h",
		"y_cols":   []string{"od600", "do_pct"},
		"y2_label": "溶氧 DO",
		"series": []any{
			map[string]any{"col": "od600", "axis": "y"},
			map[string]any{"col": "do_pct", "axis": "y2"},
		},
		"events": []any{
			map[string]any{"x": 4.0, "label": "IPTG 诱导"},
		},
	}

	parsed := parseXYCurveConfig(curveCfg)
	curve := extractXYCurveSeries(cols, rows, parsed)
	if !curve.HasValidCurve {
		t.Fatalf("expected valid dual-Y curve")
	}
	if !curve.HasY2 {
		t.Fatalf("expected curve.HasY2=true for do_pct axis=y2")
	}
	if curve.Y2Label != "溶氧 DO" {
		t.Fatalf("curve.Y2Label = %q, want 溶氧 DO", curve.Y2Label)
	}
	if curve.MaxY >= 10 || curve.MaxY2 <= 50 {
		t.Fatalf("expected independent Y1 (OD600 ~0.1-4.1) and Y2 (DO%% ~28-98) scales, got Y=[%.2f,%.2f] Y2=[%.2f,%.2f]",
			curve.MinY, curve.MaxY, curve.MinY2, curve.MaxY2)
	}
	if len(curve.Config.Events) != 1 || curve.Config.Events[0].Label != "IPTG 诱导" {
		t.Fatalf("expected event line 'IPTG 诱导', got %+v", curve.Config.Events)
	}

	// Render full data_table in xy_curve mode and export screenshot.
	colsAny := make([]any, len(cols))
	for i, c := range cols {
		colsAny[i] = c
	}
	rowsAny := make([]any, len(rows))
	for i, r := range rows {
		rowsAny[i] = r
	}
	dtData := map[string]any{
		"kind":         "data_table",
		"id":           "dt-s6-dual-y",
		"title":        "大肠杆菌发酵 OD600 与溶氧 DO 双轴监测",
		"layout":       "xy_curve",
		"columns":      colsAny,
		"rows":         rowsAny,
		"curve_config": curveCfg,
	}
	v := &View{
		Doc:         &Document{Modules: []Module{{Kind: "data_table", ID: "dt-s6-dual-y", Data: dtData}}},
		Mode:        ModeDesign,
		UnifiedLive: true,
	}
	tt := ui.NewTesterWith(func() {
		v.renderDataTable(dtData)
	}, 960, 420, ui.TesterOptions{})

	if !tt.HasText("OD600") || !tt.HasText("溶氧 DO") {
		t.Fatalf("expected both Y1 (OD600) and Y2 (溶氧 DO) legend labels rendered")
	}
	if tt.HasText("录入至少 2 行有效数值后自动呈现 XY 曲线") {
		t.Fatalf("expected dual-Y curve rendered, got empty state")
	}
	img := tt.Image()
	if img == nil {
		t.Fatalf("expected rendered screenshot image")
	}
	outPath := `C:\Users\Lin\.gemini\antigravity-cli\brain\042e8fc5-a5d2-4389-90fc-0ae4530de957\sprint6-shots\sprint6_xy_curve_dual_y_events.png`
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		t.Fatalf("mkdir sprint6-shots: %v", err)
	}
	f, err := os.Create(outPath)
	if err != nil {
		t.Fatalf("create screenshot: %v", err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode screenshot: %v", err)
	}
}

func TestSprint6MentionHoverPreviewCards(t *testing.T) {
	md := "向培养基加入 [@DMSO](asterlab://pantry?code=RG-DMSO-01) 并记录 [@C-101](asterlab://vivarium?cage=C-101) 体重变化。"
	tok := theme.GetTokens(nil)
	var calledReagent, calledCage bool
	hooks := &liveCalloutHooks{
		lookupReagent: func(codeOrName string) (ReagentCapsuleInfo, bool) {
			calledReagent = true
			return ReagentCapsuleInfo{
				ID:           "rg-1",
				Name:         "DMSO (无水)",
				LabelCode:    "RG-DMSO-01",
				Location:     "-20°C 盒#1",
				BoxSlot:      "A1",
				RemainingQty: 45,
				InitialQty:   100,
				QtyUnit:      "mL",
			}, true
		},
		lookupCage: func(codeOrID string) (CageHoverInfo, bool) {
			calledCage = true
			return CageHoverInfo{
				Code:          "C-101",
				Species:       "小鼠",
				Strain:        "C57BL/6J",
				Count:         5,
				Location:      "SPF 房 2 架 B3",
				LatestWeightG: 23.8,
				WeightSpark:   []float64{21.2, 21.9, 22.6, 23.1, 23.8},
			}, true
		},
	}
	_, repls, _ := computeLivePreviewDecorationsFull(md, -1, false, nil, tok, nil, 0, true, nil, nil, hooks, nil, nil, nil, nil)
	if len(repls) < 2 {
		t.Fatalf("expected at least 2 mention replacements (@DMSO and @C-101), got %d", len(repls))
	}
	// Render replacement content for cage pills + verify pure-Markdown reagent semantic cue lookup.
	tt := ui.NewTesterWith(func() {
		ui.Row().Children(func() {
			for _, r := range repls {
				if r.Content != nil {
					host := ui.Box()
					r.Content(host, r)
				}
			}
		})
	}, 640, 120, ui.TesterOptions{})
	_ = tt
	cues := collectInlineSemanticCues(md, -1, false, nil, nil, hooks.lookupReagent, nil, 0)
	if len(cues) == 0 {
		t.Fatalf("expected inline semantic cue for @DMSO reagent link")
	}
	if !calledReagent || !calledCage {
		t.Fatalf("expected both reagent semantic-cue lookup and cage hover callback invoked (reagent=%v cage=%v)", calledReagent, calledCage)
	}
}
