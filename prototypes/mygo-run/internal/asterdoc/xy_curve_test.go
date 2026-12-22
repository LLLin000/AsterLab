package asterdoc

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func TestExtractXYCurveMultiY(t *testing.T) {
	cols := []map[string]any{
		{"key": "vol_ml", "label": "洗脱体积", "unit": "mL", "value_kind": "number"},
		{"key": "mau_280", "label": "A280", "unit": "mAU", "value_kind": "number"},
		{"key": "pct_b", "label": "Buffer B", "unit": "%", "value_kind": "number"},
	}
	// Deliberately out-of-order X values to confirm monotonic sort
	rows := []map[string]any{
		{"vol_ml": 20.0, "mau_280": 12.0, "pct_b": 40.0},
		{"vol_ml": 5.0, "mau_280": 4.0, "pct_b": 5.0},
		{"vol_ml": 12.5, "mau_280": 145.0, "pct_b": 22.0},
		{"vol_ml": 10.0, "mau_280": "ND", "pct_b": 15.0},
	}

	cfg := parseXYCurveConfig(nil)
	got := extractXYCurveSeries(cols, rows, cfg)
	if !got.HasValidCurve {
		t.Fatalf("expected valid curve, got %+v", got)
	}
	if got.XColKey != "vol_ml" {
		t.Fatalf("default XColKey=%q, want vol_ml", got.XColKey)
	}
	if len(got.Series) != 2 {
		t.Fatalf("len(Series)=%d, want 2", len(got.Series))
	}
	if got.Series[0].Name != "A280" || len(got.Series[0].Points) != 3 {
		t.Fatalf("series[0]=%+v, want A280 with 3 finite points", got.Series[0])
	}
	if got.Series[0].Points[0].X != 5.0 || got.Series[0].Points[1].X != 12.5 || got.Series[0].Points[2].X != 20.0 {
		t.Fatalf("A280 points not sorted ascending by X: %+v", got.Series[0].Points)
	}
	if got.Series[1].Name != "Buffer B" || len(got.Series[1].Points) != 4 {
		t.Fatalf("series[1]=%+v, want Buffer B with 4 points", got.Series[1])
	}
	if got.YUnit != "" {
		t.Fatalf("mixed Y units should produce empty shared YUnit, got %q", got.YUnit)
	}
	if got.TotalPoints != 7 {
		t.Fatalf("TotalPoints=%d, want 7", got.TotalPoints)
	}
}

func TestExtractXYCurveGroupBy(t *testing.T) {
	cols := []map[string]any{
		{"key": "group", "label": "分组", "value_kind": "categorical"},
		{"key": "day", "label": "时间", "unit": "d", "value_kind": "number"},
		{"key": "volume_mm3", "label": "瘤体积", "unit": "mm3", "value_kind": "number"},
	}
	rows := []map[string]any{
		{"group": "Vehicle", "day": 0.0, "volume_mm3": 100.0},
		{"group": "Drug A", "day": 0.0, "volume_mm3": 102.0},
		{"group": "Vehicle", "day": 7.0, "volume_mm3": 320.0},
		{"group": "Drug A", "day": 7.0, "volume_mm3": 140.0},
		{"group": "Vehicle", "day": 14.0, "volume_mm3": 680.0},
		{"group": "Drug A", "day": 14.0, "volume_mm3": 185.0},
	}

	got := extractXYCurveSeries(cols, rows, parseXYCurveConfig(nil))
	if !got.HasValidCurve {
		t.Fatalf("expected valid curve")
	}
	if got.Config.GroupCol != "group" {
		t.Fatalf("auto GroupCol=%q, want group", got.Config.GroupCol)
	}
	if len(got.Series) != 2 {
		t.Fatalf("len(Series)=%d, want 2", len(got.Series))
	}
	if got.Series[0].Name != "Vehicle" || len(got.Series[0].Points) != 3 {
		t.Fatalf("series[0]=%+v, want Vehicle(3)", got.Series[0])
	}
	if got.Series[1].Name != "Drug A" || len(got.Series[1].Points) != 3 {
		t.Fatalf("series[1]=%+v, want Drug A(3)", got.Series[1])
	}
}

func TestExtractXYCurveLog10FiltersNonPositive(t *testing.T) {
	cols := []map[string]any{
		{"key": "conc", "label": "浓度", "unit": "nM", "value_kind": "number"},
		{"key": "viab", "label": "活力", "unit": "%", "value_kind": "number"},
	}
	rows := []map[string]any{
		{"conc": 0.0, "viab": 100.0},
		{"conc": -1.0, "viab": 98.0},
		{"conc": 1.0, "viab": 95.0},
		{"conc": 10.0, "viab": 62.0},
		{"conc": 100.0, "viab": 0.0},
		{"conc": 1000.0, "viab": 12.0},
		{"conc": math.NaN(), "viab": 50.0},
		{"conc": 50.0, "viab": "ND"},
	}

	cfg := parseXYCurveConfig(map[string]any{
		"x_col":   "conc",
		"y_cols":  []any{"viab"},
		"x_scale": "log10",
		"y_scale": "log10",
		"ref_lines": []any{
			map[string]any{"axis": "y", "value": 50.0, "label": "IC50 线"},
		},
	})
	got := extractXYCurveSeries(cols, rows, cfg)
	if !got.HasValidCurve {
		t.Fatalf("expected valid curve after filtering non-positive values")
	}
	if got.AllXPositive {
		t.Fatalf("expected AllXPositive=false")
	}
	if got.AllYPositive {
		t.Fatalf("expected AllYPositive=false")
	}
	// Skipped: conc=0, conc=-1, viab=0 => 3 non-positive points skipped (NaN & "ND" skipped as non-numeric)
	if got.SkippedNonPos != 3 {
		t.Fatalf("SkippedNonPos=%d, want 3", got.SkippedNonPos)
	}
	if got.TotalPoints != 3 {
		t.Fatalf("TotalPoints=%d, want 3 (conc=1,10,1000)", got.TotalPoints)
	}
	p0 := got.Series[0].Points[0]
	if math.Abs(p0.PlotX-0.0) > 1e-9 || math.Abs(p0.PlotY-math.Log10(95.0)) > 1e-9 {
		t.Fatalf("unexpected log10 point[0]: %+v", p0)
	}
}

func TestExtractXYCurvePreservesCVLoopOrder(t *testing.T) {
	cols := []map[string]any{
		{"key": "e_v", "label": "电位", "unit": "V", "value_kind": "number"},
		{"key": "j_ma", "label": "电流密度", "unit": "mA/cm2", "value_kind": "number"},
	}
	rows := []map[string]any{
		{"e_v": 0.0, "j_ma": 0.1},
		{"e_v": 0.4, "j_ma": 2.2},
		{"e_v": 0.8, "j_ma": 5.0},
		{"e_v": 0.4, "j_ma": -1.1},
		{"e_v": 0.0, "j_ma": -0.2},
	}

	got := extractXYCurveSeries(cols, rows, parseXYCurveConfig(nil))
	if !got.HasValidCurve || len(got.Series) != 1 || len(got.Series[0].Points) != 5 {
		t.Fatalf("unexpected CV series: %+v", got.Series)
	}
	wantX := []float64{0.0, 0.4, 0.8, 0.4, 0.0}
	for i, wx := range wantX {
		if got.Series[0].Points[i].X != wx {
			t.Fatalf("point[%d].X=%v, want %v (CV loop order must be preserved)", i, got.Series[0].Points[i].X, wx)
		}
	}
}

func TestExtractXYCurveEmptyAndSparseGuard(t *testing.T) {
	cols := []map[string]any{
		{"key": "x", "label": "X", "value_kind": "number"},
		{"key": "y", "label": "Y", "value_kind": "number"},
	}
	if got := extractXYCurveSeries(cols, nil, parseXYCurveConfig(nil)); got.HasValidCurve || got.TotalPoints != 0 {
		t.Fatalf("empty rows should not form a valid curve: %+v", got)
	}
	sparseRows := []map[string]any{
		{"x": 1.0, "y": 2.5},
		{"x": 2.0, "y": "ND"},
		{"x": "", "y": 4.0},
	}
	if got := extractXYCurveSeries(cols, sparseRows, parseXYCurveConfig(nil)); got.HasValidCurve || got.TotalPoints != 1 {
		t.Fatalf("single valid point should not form a valid curve: %+v", got)
	}
}

func TestResolveDomainLabelPrecedence(t *testing.T) {
	// Explicit *_label always wins
	if got := resolveDomainLabel(map[string]any{"endpoint": "viability", "endpoint_label": "自定义活力终点"}, "endpoint_label", "endpoint", assayEndpointLabel); got != "自定义活力终点" {
		t.Fatalf("explicit endpoint_label got %q", got)
	}
	// Human-readable CJK/spaced strings bypass legacy fallback
	if got := resolveDomainLabel(map[string]any{"role": "钙钛矿前驱体"}, "role_label", "role", materialRoleLabel); got != "钙钛矿前驱体" {
		t.Fatalf("CJK role got %q", got)
	}
	if got := resolveDomainLabel(map[string]any{"class": "Glove Box (Ar)"}, "class_label", "class", instrumentClassLabel); got != "Glove Box (Ar)" {
		t.Fatalf("spaced class got %q", got)
	}
	// Legacy snake_case codes still fall back cleanly
	if got := resolveDomainLabel(map[string]any{"endpoint": "viability"}, "endpoint_label", "endpoint", assayEndpointLabel); got != "细胞活力" {
		t.Fatalf("legacy endpoint fallback got %q", got)
	}
	if got := resolveDomainLabel(map[string]any{"role": "cell_line"}, "role_label", "role", materialRoleLabel); got != "细胞系" {
		t.Fatalf("legacy role fallback got %q", got)
	}
	if got := resolveDomainLabel(map[string]any{"class": "plate_reader"}, "class_label", "class", instrumentClassLabel); got != "酶标仪" {
		t.Fatalf("legacy class fallback got %q", got)
	}
}

func TestXYCurveHeadlessRenderSmoke(t *testing.T) {
	src := "```asterlab\n" +
		"kind: assay\n" +
		"id: as-1\n" +
		"schema: 1\n" +
		"title: 电化学析氧测试\n" +
		"endpoint: eta10_mv\n" +
		"endpoint_label: 析氧过电位 (η10)\n" +
		"unit: mV\n" +
		"```\n\n" +
		"```asterlab\n" +
		"kind: data_table\n" +
		"id: dt-lsv\n" +
		"schema: 1\n" +
		"title: LSV 极化曲线\n" +
		"layout: xy_curve\n" +
		"columns:\n" +
		"  - {key: potential_v, label: 电位, unit: V, value_kind: number}\n" +
		"  - {key: j_cat, label: NiFe-LDH, unit: mA/cm2, value_kind: number}\n" +
		"  - {key: j_ref, label: RuO2, unit: mA/cm2, value_kind: number}\n" +
		"rows:\n" +
		"  - {potential_v: 1.2, j_cat: 0.5, j_ref: 0.8}\n" +
		"  - {potential_v: 1.4, j_cat: 4.2, j_ref: 3.1}\n" +
		"  - {potential_v: 1.5, j_cat: 12.8, j_ref: 8.6}\n" +
		"curve_config:\n" +
		"  x_col: potential_v\n" +
		"  y_cols: [j_cat, j_ref]\n" +
		"  ref_lines:\n" +
		"    - {axis: y, value: 10, label: 10 mA/cm2}\n" +
		"```\n\n" +
		"```asterlab\n" +
		"kind: data_table\n" +
		"id: dt-sparse\n" +
		"schema: 1\n" +
		"title: 稀疏数据表\n" +
		"layout: xy_curve\n" +
		"columns:\n" +
		"  - {key: x, label: X, value_kind: number}\n" +
		"  - {key: y, label: Y, value_kind: number}\n" +
		"rows:\n" +
		"  - {x: 1, y: 2}\n" +
		"```\n"

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	v := &View{
		Doc:         doc,
		Mode:        ModeRun,
		UnifiedLive: true,
		ReadOnly:    true,
	}
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		v.Render()
	}, 1024, 768)
	tt.Frame()

	for _, want := range []string{"析氧过电位 (η10)", "表格", "曲线", "NiFe-LDH", "RuO2", "录入至少 2 行有效数值后自动呈现 XY 曲线"} {
		if !tt.HasText(want) {
			t.Fatalf("expected text %q in rendered view; got texts=%v", want, tt.Texts())
		}
	}

	// Also smoke-test legacy (non-UnifiedLive) mode
	vLegacy := &View{
		Doc:         doc,
		Mode:        ModeRun,
		UnifiedLive: false,
		ReadOnly:    true,
	}
	ttLegacy := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		vLegacy.Render()
	}, 1024, 768)
	ttLegacy.Frame()
	if !ttLegacy.HasText("曲线") || !ttLegacy.HasText("NiFe-LDH") {
		t.Fatalf("legacy render missing expected curve elements; got texts=%v", ttLegacy.Texts())
	}
}
