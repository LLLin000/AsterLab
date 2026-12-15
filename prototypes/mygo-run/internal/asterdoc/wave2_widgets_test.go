package asterdoc

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"

	coreanalysis "github.com/LLLin000/AsterCore/analysis"
	corescimath "github.com/LLLin000/AsterCore/scimath"
	"github.com/LLLin000/AsterCore/vizui"
)

func TestWave2PresetsValidateAndRoundTrip(t *testing.T) {
	blank := "---\ntitle: W2\n---\n\n正文\n"
	doc, err := Parse(blank)
	if err != nil {
		t.Fatal(err)
	}
	for _, preset := range []string{"serial_dilution", "standard_curve", "dose_response"} {
		blk := DefaultCalculatorPreset(doc, "s1", preset)
		if blk["kind"] != "calculator" {
			t.Fatalf("preset %s kind=%v", preset, blk["kind"])
		}
		if err := specValidator("calculator")(blk); err != nil {
			t.Fatalf("preset %s spec validation: %v", preset, err)
		}
		res := EvalCalculatorWithActuals(doc, blk, nil)
		if res.Err != nil {
			t.Fatalf("preset %s eval: %v", preset, res.Err)
		}
		if preset == "serial_dilution" {
			if len(res.Rows) == 0 {
				t.Fatalf("preset %s produced no rows", preset)
			}
		} else {
			inM, _ := blk["inputs"].(map[string]any)
			if pts, _ := inM["points"].([]any); len(pts) != 0 {
				t.Fatalf("preset %s must start empty without fabricated points, got %d", preset, len(pts))
			}
			if arms, _ := inM["arms"].([]any); len(arms) != 0 {
				t.Fatalf("preset %s must start empty without fabricated arms, got %d", preset, len(arms))
			}
		}
		next, _, ierr := InsertTopLevelModuleInSource(blank, -1, blk)
		if ierr != nil {
			t.Fatalf("insert preset %s: %v", preset, ierr)
		}
		parsed, perr := Parse(next)
		if perr != nil {
			t.Fatalf("preset %s round-trip parse: %v\n%s", preset, perr, next)
		}
		found := false
		for _, m := range parsed.Modules {
			if m.Kind == "calculator" && textValue(m.Data, "mode") == preset {
				found = true
			}
		}
		if !found {
			t.Fatalf("preset %s not found after round-trip: %+v", preset, parsed.Modules)
		}
	}
}

func TestWave2LegacySerialDilutionPreserved(t *testing.T) {
	if wave2SerialHasTopConc(map[string]any{"mode": "serial_dilution", "dilution_factor": 2.0}) {
		t.Fatal("legacy top-level serial_dilution must not route to wave2")
	}
	src := "```asterlab\nkind: calculator\nid: cal-sd\nschema: 1\nmode: serial_dilution\ndilution_factor: 2\nsteps_count: 3\nstock: {value: 100, unit: ug/mL}\nvolume_per_unit: {value: 100, unit: uL}\n```\n"
	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	res := EvalCalculatorWithActuals(doc, doc.Modules[0].Data, nil)
	if res.Err != nil {
		t.Fatal(res.Err)
	}
	if len(res.Rows) != 3 {
		t.Fatalf("legacy rows=%+v", res.Rows)
	}
	data := map[string]any{
		"mode": "serial_dilution",
		"inputs": map[string]any{
			"top_conc": 100.0, "conc_unit": "µM", "dilution_factor": 10.0,
			"steps_count": 4, "step_volume_ul": 10.0, "dead_volume_ul": 0.0, "include_zero": true,
		},
	}
	if !wave2SerialHasTopConc(data) {
		t.Fatal("wave2 serial_dilution with inputs.top_conc must route to wave2")
	}
	res2 := EvalCalculatorWithActuals(doc, data, nil)
	if res2.Err != nil {
		t.Fatal(res2.Err)
	}
	warn := false
	for _, r := range res2.Rows {
		if strings.Contains(r.Note, "微体积警报") {
			warn = true
		}
	}
	if !warn {
		t.Fatalf("expected micro-pipette warning rows, got %+v", res2.Rows)
	}
	sd := corescimath.ComputeSerialDilution(corescimath.SerialDilutionInput{TopConc: 100, DilutionFactor: 10, Steps: 4, IncludeZero: true, TargetStepVolumeUL: 10, DeadVolumeUL: 0, Replicates: 1})
	if !sd.Valid || len(sd.Warnings) == 0 {
		t.Fatalf("scimath serial dilution = %+v", sd)
	}
}

func TestWave2StandardCurveModelsAndFlags(t *testing.T) {
	pts := []coreanalysis.StandardPoint{
		{Concentration: 0, Signal: 0.05}, {Concentration: 25, Signal: 0.12},
		{Concentration: 125, Signal: 0.45}, {Concentration: 250, Signal: 0.85},
		{Concentration: 500, Signal: 1.65}, {Concentration: 1000, Signal: 3.20},
	}
	for _, model := range []coreanalysis.StandardCurveModel{"ols", "wls_1_x", "wls_1_x2", "4pl"} {
		fit := coreanalysis.FitStandardCurve(pts, model)
		if model == "4pl" {
			continue
		}
		if !fit.Converged {
			t.Fatalf("model %s not converged: %s", model, fit.ErrorMsg)
		}
	}
	fit := coreanalysis.FitStandardCurve(pts, coreanalysis.StandardCurveOLS)
	unks := coreanalysis.BackCalculateUnknowns(fit, []coreanalysis.UnknownSampleInput{
		{SampleID: "U1", Signal: 0.80, DilutionFactor: 1},
		{SampleID: "U2", Signal: 0.02, DilutionFactor: 1},
		{SampleID: "U3", Signal: 5.0, DilutionFactor: 1},
	})
	wantFlags := []string{"ok", "\x3cLLOQ", ">ULOQ"}
	for i, u := range unks {
		if u.RangeFlag != wantFlags[i] {
			t.Fatalf("unknown %d flag=%q want %q conc=%v fit LLOQ=%v ULOQ=%v", i, u.RangeFlag, wantFlags[i], u.UndilutedConc, fit.LLOQ, fit.ULOQ)
		}
	}
	for _, alias := range []string{"wls_1x", "wls_1x2", "wls_1_x", "wls_1_x2", "4pl"} {
		data := map[string]any{"kind": "calculator", "id": "c1", "schema": 1, "mode": "standard_curve", "inputs": map[string]any{"model": alias}}
		if err := specValidator("calculator")(data); err != nil {
			t.Fatalf("alias %s rejected: %v", alias, err)
		}
	}
	bad := map[string]any{"kind": "calculator", "id": "c2", "schema": 1, "mode": "standard_curve", "inputs": map[string]any{"model": "nope"}}
	if err := specValidator("calculator")(bad); err == nil {
		t.Fatal("unknown standard_curve model must be rejected")
	}
}

func TestWave2DoseResponseConvergedVsFlat(t *testing.T) {
	mkArm := func(ys map[float64][]float64) []coreanalysis.DosePoint {
		var out []coreanalysis.DosePoint
		for d, vs := range ys {
			for _, y := range vs {
				out = append(out, coreanalysis.DosePoint{Dose: d, Response: y})
			}
		}
		return out
	}
	good := coreanalysis.AnalyzeDoseResponse(mkArm(map[float64][]float64{
		0.1: {98, 96}, 1: {88, 85}, 10: {55, 52}, 100: {18, 15}, 1000: {6, 5},
	}), "Drug A")
	if !good.Converged || good.IC50 == nil {
		t.Fatalf("sigmoidal dose response must converge with IC50: %+v err=%s", good, good.ConvergenceError)
	}
	flat := coreanalysis.AnalyzeDoseResponse(mkArm(map[float64][]float64{
		0.1: {50, 50}, 1: {50, 50}, 10: {50, 50}, 100: {50, 50}, 1000: {50, 50},
	}), "Flat")
	if flat.Converged || flat.IC50 != nil {
		t.Fatalf("flat dose response must not converge: %+v", flat)
	}
	data := map[string]any{
		"kind": "calculator", "id": "c3", "schema": 1,
		"mode": "dose_response",
		"inputs": map[string]any{
			"curve_mode": "bogus",
			"arms":       []any{map[string]any{"group_name": "A"}},
		},
	}
	if err := specValidator("calculator")(data); err == nil {
		t.Fatal("bogus curve_mode must be rejected")
	}
}

func TestWave2ComponentBrowserAllItems(t *testing.T) {
	cb := vizui.NewAllComponentBrowserState(func(string) {})
	titles := map[string]bool{}
	for _, it := range cb.Items {
		titles[it.Title] = true
	}
	for _, want := range []string{"96 孔板设计", "实验分组", "细胞计数与接种", "比例工作液配制", "实验步骤节", "操作检查清单", "四状态孔板热图", "系列稀释梯度", "标准曲线", "剂量反应 / 动力学", "数据表"} {
		if !titles[want] {
			t.Fatalf("component browser missing %q, items=%+v", want, cb.Items)
		}
	}
}

func TestWave2DataTableQualifiersAndFilter(t *testing.T) {
	cols := []map[string]any{
		{"key": "sample_id", "label": "样本", "value_kind": "text"},
		{"key": "od", "label": "OD", "value_kind": "number"},
		{"key": "qual", "label": "状态", "value_kind": "categorical"},
	}
	v := &View{}
	cases := []struct {
		qual string
		key  string
		cat  string
	}{
		{"ok", "ok", "ok"},
		{"below_lod", "below_lod", "missing"},
		{"no_amplification", "no_amplification", "missing"},
		{"above_uloq", "above_uloq", "abnormal"},
		{"overflow", "overflow", "abnormal"},
		{"excluded", "excluded", "abnormal"},
		{"not_detected", "missing", "missing"},
	}
	for i, tc := range cases {
		pre := map[string]any{"sample_id": "S", "od": 1.0, "qual": tc.qual}
		q := v.dataTableRowQualifier("dt-x", i, pre, cols)
		if q.Key != tc.key || q.Category != tc.cat {
			t.Fatalf("qual %q => %+v want key=%s cat=%s", tc.qual, q, tc.key, tc.cat)
		}
		if tc.qual == "below_lod" && q.Label != "\x3cLOD" {
			t.Fatalf("below_lod label=%q", q.Label)
		}
		if tc.qual == "no_amplification" && q.Label != "未扩增" {
			t.Fatalf("no_amplification label=%q", q.Label)
		}
	}
	if !dtRowMatchesFilter("missing", "all") || !dtRowMatchesFilter("missing", "missing") || dtRowMatchesFilter("ok", "missing") || dtRowMatchesFilter("abnormal", "missing") {
		t.Fatal("dtRowMatchesFilter logic broken")
	}
	if err := validateReadoutFields(map[string]any{
		"schema_id": "s1", "endpoint": "od450", "value_kind": "numeric",
		"missing_reasons": []any{"no_amplification", "below_lod"},
		"source_kinds":    []any{"raw"},
	}); err != nil {
		t.Fatalf("readout no_amplification rejected: %v", err)
	}
}

func TestWave2DataTableParseAndFilterRender(t *testing.T) {
	src := "---\ntitle: W2表\n---\n\n" + "```asterlab\n" +
		"kind: data_table\nid: dt-w2\nschema: 1\ntitle: 定量读数\n" +
		"columns:\n  - {key: sample_id, label: 样本, value_kind: text}\n  - {key: od, label: OD, value_kind: number}\n  - {key: qual, label: 状态, value_kind: categorical}\n" +
		"rows:\n  - {sample_id: S-ok, od: 0.85, qual: ok}\n  - {sample_id: S-lod, od: 0.01, qual: below_lod}\n  - {sample_id: S-noamp, od: 0.0, qual: no_amplification}\n" +
		"```\n"
	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	v := &View{Doc: doc, Mode: ModeDesign, Allowed: map[string]bool{PermDocumentEdit: true}}
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		v.Render()
	}, 1100, 900)
	tt.Frame()
	text := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"全部", "正常", "缺失·\x3cLOD", "异常·排除", "未扩增", "\x3cLOD", "S-ok", "S-lod", "S-noamp"} {
		if !strings.Contains(text, want) {
			t.Fatalf("data_table render missing %q in:\n%s", want, text)
		}
	}
	*v.ensureWidgetDraft("dt:dt-w2:state_filter", "all") = "missing"
	v.invalidate()
	tt.Frame()
	text2 := strings.Join(tt.Texts(), "\n")
	if strings.Contains(text2, "S-ok") {
		t.Fatalf("missing filter must hide ok row, texts:\n%s", text2)
	}
	if !strings.Contains(text2, "S-lod") || !strings.Contains(text2, "S-noamp") {
		t.Fatalf("missing filter must keep below_lod/no_amplification rows, texts:\n%s", text2)
	}
}

func TestWave2CalculatorUIRenders(t *testing.T) {
	doc, _ := Parse("---\ntitle: W2UI\n---\n")
	newView := func() *View {
		return &View{Doc: doc, Mode: ModeDesign, Allowed: map[string]bool{PermDocumentEdit: true}}
	}

	serialData := DefaultCalculatorPreset(doc, "s1", "serial_dilution")
	serialData["inputs"].(map[string]any)["step_volume_ul"] = 10.0
	serialData["inputs"].(map[string]any)["dilution_factor"] = 10.0
	serialData["inputs"].(map[string]any)["dead_volume_ul"] = 0.0
	serialData["inputs"].(map[string]any)["steps_count"] = 4
	v1 := newView()
	tt1 := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		v1.renderWave2SerialDilutionCalculator(tok, "m-serial", "连续梯度稀释", serialData)
	}, 1100, 900)
	tt1.Frame()
	if !tt1.HasText("连续梯度稀释") {
		t.Fatalf("serial block missing title: %v", tt1.Texts())
	}
	if !tt1.HasText("微体积警报 (\x3c 2 µL)") && !tt1.HasText("微体积警报") {
		t.Fatalf("serial block missing micro warning: %v", tt1.Texts())
	}

	emptyStd := DefaultCalculatorPreset(doc, "s1", "standard_curve")
	vEmptyStd := newView()
	ttEmptyStd := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		vEmptyStd.renderWave2StandardCurveCalculator(tok, "m-std-empty", "标准曲线拟合与反算", emptyStd)
	}, 1100, 900)
	ttEmptyStd.Frame()
	if !strings.Contains(strings.Join(ttEmptyStd.Texts(), "\n"), "尚未录入标准点或绑定 Run 读数") {
		t.Fatalf("empty standard_curve must render honest empty-state notice, got:\n%s", strings.Join(ttEmptyStd.Texts(), "\n"))
	}

	stdData := DefaultCalculatorPreset(doc, "s1", "standard_curve")
	stdIn := stdData["inputs"].(map[string]any)
	stdIn["points"] = []any{
		map[string]any{"x": 0.0, "y": 0.05},
		map[string]any{"x": 25.0, "y": 0.12},
		map[string]any{"x": 125.0, "y": 0.35},
		map[string]any{"x": 250.0, "y": 0.62},
		map[string]any{"x": 500.0, "y": 1.10},
		map[string]any{"x": 1000.0, "y": 1.98},
	}
	stdIn["unknowns"] = []any{
		map[string]any{"sample_id": "Lysate-A", "signal": 0.85, "dilution_factor": 10.0},
		map[string]any{"sample_id": "Lysate-Low", "signal": 0.06, "dilution_factor": 1.0},
		map[string]any{"sample_id": "Lysate-High", "signal": 2.40, "dilution_factor": 2.0},
	}
	v2 := newView()
	tt2 := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		v2.renderWave2StandardCurveCalculator(tok, "m-std", "标准曲线拟合与反算", stdData)
	}, 1100, 1000)
	tt2.Frame()
	joined2 := strings.Join(tt2.Texts(), "\n")
	if !strings.Contains(joined2, "\x3cLLOQ") || !strings.Contains(joined2, ">ULOQ") {
		t.Fatalf("standard curve missing LLOQ/ULOQ flags:\n%s", joined2)
	}

	emptyDose := DefaultCalculatorPreset(doc, "s1", "dose_response")
	vEmptyDose := newView()
	ttEmptyDose := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		vEmptyDose.renderWave2DoseResponseCalculator(tok, "m-dose-empty", "剂量响应 / IC50 曲线", emptyDose)
	}, 1100, 900)
	ttEmptyDose.Frame()
	if !strings.Contains(strings.Join(ttEmptyDose.Texts(), "\n"), "尚未录入剂量数据或绑定 Run 读数") {
		t.Fatalf("empty dose_response must render honest empty-state notice, got:\n%s", strings.Join(ttEmptyDose.Texts(), "\n"))
	}

	doseData := DefaultCalculatorPreset(doc, "s1", "dose_response")
	doseIn := doseData["inputs"].(map[string]any)
	doseIn["arms"] = []any{
		map[string]any{
			"group_name": "Drug A",
			"points": []any{
				map[string]any{"x": 0.1, "y": 96.0},
				map[string]any{"x": 1.0, "y": 82.0},
				map[string]any{"x": 10.0, "y": 51.0},
				map[string]any{"x": 100.0, "y": 14.0},
			},
		},
	}
	v3 := newView()
	tt3 := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		v3.renderWave2DoseResponseCalculator(tok, "m-dose", "剂量响应 / IC50 曲线", doseData)
	}, 1100, 1000)
	tt3.Frame()
	joined3 := strings.Join(tt3.Texts(), "\n")
	if !strings.Contains(joined3, "Drug A") {
		t.Fatalf("dose block missing Drug A:\n%s", joined3)
	}
}
