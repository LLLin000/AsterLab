package asterdoc

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

const sample = "# L929\n\n说明文字。\n\n```asterlab\nkind: assay\nid: cck8\nschema: 1\ntitle: CCK-8\n```\n\n```asterlab\nkind: group\nid: control\nschema: 1\nname: Control\nrole: control\n```\n\n```asterlab\nkind: group\nid: material\nschema: 1\nname: Material\nrole: treatment\n```\n\n```asterlab\nkind: plate\nid: plate-cck8-d3\nschema: 1\nformat: 96\nassay: cck8\ngroups:\n  control: [A1, A2, A3]\n  material: [B1, B2, B3]\n```\n\n尾注。\n"

func TestParseRoundTripsProseAndPlate(t *testing.T) {
	doc, err := Parse(sample)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Modules) != 4 {
		t.Fatalf("modules = %+v", doc.Modules)
	}
	plate, ok := doc.PlateByID("plate-cck8-d3")
	if !ok || plate == nil {
		t.Fatalf("plate missing: %+v", doc.Modules)
	}
	if plate.ID != "plate-cck8-d3" || len(plate.Groups["control"]) != 3 {
		t.Fatalf("plate = %+v", plate)
	}
	if doc.Source != sample {
		t.Fatal("parse must not rewrite the source")
	}
}

func TestUpdatePlateReplacesOnlyTheFenceBody(t *testing.T) {
	doc, err := Parse(sample)
	if err != nil {
		t.Fatal(err)
	}
	source, err := doc.UpdatePlate("plate-cck8-d3", map[string][]string{
		"control":  {"A1", "A2"},
		"material": {"B1", "C1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !contains(source, "# L929") || !contains(source, "尾注。") {
		t.Fatalf("prose was not preserved:\n%s", source)
	}
	next, err := Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	plate, ok := next.PlateByID("plate-cck8-d3")
	if !ok {
		t.Fatal("updated plate missing")
	}
	if got := plate.WellGroups(); got["A1"] != "control" || got["C1"] != "material" {
		t.Fatalf("wells = %+v", got)
	}
}

func TestRejectsDuplicateWellAndUnknownKind(t *testing.T) {
	duplicate := "```asterlab\nkind: plate\nid: p\nschema: 1\nformat: 96\ngroups:\n  a: [A1]\n  b: [A1]\n```\n"
	if _, err := Parse(duplicate); err == nil {
		t.Fatal("duplicate well accepted")
	}
	legacyPlate := "```asterlab\nkind: plate96\nid: p-legacy\nschema: 1\nformat: 96\ngroups: {}\n```\n"
	if _, err := Parse(legacyPlate); err == nil {
		t.Fatal("removed plate96 module kind accepted")
	}
	unknown := "```asterlab\nkind: calculator\nid: c\nschema: 1\n```\n"
	if _, err := Parse(unknown); err == nil {
		t.Fatal("unknown module kind accepted")
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func TestViewRendersNativePlateAndAssignRewritesSource(t *testing.T) {
	doc, err := Parse(sample)
	if err != nil {
		t.Fatal(err)
	}
	var changed string
	v := &View{Doc: doc, Allowed: map[string]bool{PermDocumentEdit: true},
		OnChange: func(source string) { changed = source }}
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		v.Render()
	}, 1000, 900)
	tt.Frame()
	if !tt.HasText("96 孔板") || !tt.HasText("已排 6 孔") || tt.HasText("plate-cck8-d3") {
		t.Fatalf("plate module did not render clean subtitle: %q", tt.Texts())
	}
	if err := v.Assign([]string{"A1"}, "material"); err != nil {
		t.Fatal(err)
	}
	if changed == "" {
		t.Fatal("assign did not report a new source")
	}
	next, err := Parse(changed)
	if err != nil {
		t.Fatal(err)
	}
	plate, _ := next.PlateByID("plate-cck8-d3")
	if plate.WellGroups()["A1"] != "material" {
		t.Fatalf("A1 was not moved: %+v", plate.WellGroups())
	}
}

func TestRegistryManifestDescribesInputsOutputsAndPermissions(t *testing.T) {
	descriptors := BuiltinRegistry().Descriptors()
	if len(descriptors) != 21 {
		t.Fatalf("expected 21 module kinds, got %d", len(descriptors))
	}
	var plate *Descriptor
	for i := range descriptors {
		if descriptors[i].Kind == "plate" {
			plate = &descriptors[i]
		}
		if descriptors[i].Kind == "plate96" {
			t.Fatal("duplicate plate96 module is still registered")
		}
	}
	if plate == nil {
		t.Fatal("plate descriptor missing")
	}
	inputs := map[string]bool{}
	for _, in := range plate.Inputs {
		inputs[in.Name] = true
	}
	if !inputs["groups"] || !inputs["id"] || !inputs["format"] || !inputs["samples"] || !inputs["replicates"] {
		t.Fatalf("plate inputs = %+v", plate.Inputs)
	}
	if len(plate.Actions) == 0 || plate.Actions[0].Permission != PermDocumentEdit {
		t.Fatalf("plate actions = %+v", plate.Actions)
	}
	manifest, err := BuiltinRegistry().ManifestJSON()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(manifest), "\"permission\": \"document.edit\"") {
		t.Fatalf("manifest lacks permissions:\n%s", manifest)
	}
}

func TestCustomModuleCanBeRegisteredAndParsed(t *testing.T) {
	registry := NewRegistry()
	err := registry.Register(ModuleSpec{
		Descriptor: Descriptor{Kind: "counter", Schema: 1, Title: "计数器",
			Inputs: []Port{{Name: "value", Type: "int"}}},
		Validate: func(data map[string]any) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	source := "```asterlab\nkind: counter\nid: c1\nschema: 1\nvalue: 3\n```\n"
	if _, err := Parse(source); err == nil {
		t.Fatal("built-in registry accepted an unknown module")
	}
	doc, err := ParseWith(source, registry)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Modules) != 1 || doc.Modules[0].Kind != "counter" {
		t.Fatalf("modules = %+v", doc.Modules)
	}
}

func TestEditRequiresExplicitPermission(t *testing.T) {
	doc, err := Parse(sample)
	if err != nil {
		t.Fatal(err)
	}
	v := &View{Doc: doc}
	if err := v.Assign([]string{"A1"}, "material"); err == nil {
		t.Fatal("assign succeeded without document.edit")
	}
}

func TestPlateZoomOverlaySelectsWellsAndReportsAssignment(t *testing.T) {
	doc, err := Parse(sample)
	if err != nil {
		t.Fatal(err)
	}
	var assigned []string
	v := &View{
		Doc: doc, Allowed: map[string]bool{PermDocumentEdit: true},
		OnAssignWells: func(moduleID, group string, wells []string) {
			assigned = append([]string(nil), wells...)
		},
	}
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		v.Render()
	}, 1200, 900)
	tt.Frame()
	if err := tt.Click("放大孔板"); err != nil {
		t.Fatal(err)
	}
	settleFigureFrames(tt, 450)
	if !tt.HasText("重置缩放") || !tt.HasText("关闭放大孔板") {
		t.Fatalf("zoom overlay missing floating toolbar: %q", tt.Texts())
	}
	if err := tt.Click("孔 A1"); err != nil {
		t.Fatalf("click A1: %v", err)
	}
	tt.Frame()
	if !tt.HasText("1 孔") {
		t.Fatalf("selection missing: %q", tt.Texts())
	}
	if err := tt.Click("归入分组 Control"); err != nil {
		t.Fatalf("assign: %v", err)
	}
	if len(assigned) != 1 || assigned[0] != "A1" {
		t.Fatalf("assigned = %+v", assigned)
	}
	if err := tt.Click("选择第 1 列"); err != nil {
		t.Fatalf("column selection: %v", err)
	}
	tt.Frame()
	if !tt.HasText("8 孔") {
		t.Fatalf("column selection count missing: %q", tt.Texts())
	}
	if err := tt.Click("选择第 A 行"); err != nil {
		t.Fatalf("row selection: %v", err)
	}
	tt.Frame()
	if !tt.HasText("12 孔") {
		t.Fatalf("row selection count missing: %q", tt.Texts())
	}
	// Drag from A1 to A3: the grid's marquee selects the intersected cells.
	center := func(well string) (float32, float32) {
		rect, ok := tt.Find("孔 " + well)
		if !ok {
			t.Fatalf("well %s not found", well)
		}
		return rect.X + rect.W/2, rect.Y + rect.H/2
	}
	ax, ay := center("A1")
	cx, cy := center("A3")
	tt.Press(ui.Point{X: ax, Y: ay}, 0)
	tt.Frame()
	tt.MoveTo(ui.Point{X: cx, Y: cy})
	tt.Frame()
	tt.Release(ui.Point{X: cx, Y: cy})
	tt.Frame()
	if !tt.HasText("已选 3 孔") || len(v.ExpandedWells) != 3 ||
		!containsString(v.ExpandedWells, "A1") ||
		!containsString(v.ExpandedWells, "A2") ||
		!containsString(v.ExpandedWells, "A3") {
		t.Fatalf("marquee selected %v; want A1, A2, A3", v.ExpandedWells)
	}
}
func TestPlate384OverlayMarqueeUsesRows(t *testing.T) {
	source := strings.Replace(sample, "format: 96", "format: 384", 1)
	doc, err := Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	v := &View{Doc: doc, Allowed: map[string]bool{PermDocumentEdit: true}}
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		v.Render()
	}, 1200, 900)
	tt.Frame()
	if err := tt.Click("放大孔板"); err != nil {
		t.Fatal(err)
	}
	settleFigureFrames(tt, 450)
	center := func(well string) (float32, float32) {
		rect, ok := tt.Find("孔 " + well)
		if !ok {
			t.Fatalf("well %s not found", well)
		}
		return rect.X + rect.W/2, rect.Y + rect.H/2
	}
	ax, ay := center("A1")
	cx, cy := center("C1")
	tt.Press(ui.Point{X: ax, Y: ay}, 0)
	tt.Frame()
	tt.MoveTo(ui.Point{X: cx, Y: cy})
	tt.Frame()
	tt.Release(ui.Point{X: cx, Y: cy})
	tt.Frame()
	if !tt.HasText("已选 3 孔") || len(v.ExpandedWells) != 3 ||
		!containsString(v.ExpandedWells, "A1") ||
		!containsString(v.ExpandedWells, "B1") ||
		!containsString(v.ExpandedWells, "C1") {
		t.Fatalf("vertical marquee selected %v; want A1, B1, C1", v.ExpandedWells)
	}
}

func TestPlateFormatsUseEditableOverlay(t *testing.T) {
	for _, tc := range []struct {
		format int
		well   string
	}{
		{6, "B3"},
		{12, "C4"},
		{24, "D6"},
		{48, "F8"},
		{96, "H12"},
		{384, "P24"},
	} {
		tc := tc
		t.Run(strconv.Itoa(tc.format), func(t *testing.T) {
			source := strings.Replace(sample, "format: 96", "format: "+strconv.Itoa(tc.format), 1)
			doc, err := Parse(source)
			if err != nil {
				t.Fatal(err)
			}
			var gotModule, gotGroup string
			var gotWells []string
			v := &View{
				Doc:     doc,
				Allowed: map[string]bool{PermDocumentEdit: true},
				OnAssignWells: func(moduleID, group string, wells []string) {
					gotModule, gotGroup = moduleID, group
					gotWells = append([]string(nil), wells...)
				},
			}
			tt := ui.NewTester(func() {
				c := ui.Current()
				c.SetTheme(theme.LightTheme())
				v.Render()
			}, 1200, 900)
			tt.Frame()
			if err := tt.Click("放大孔板"); err != nil {
				t.Fatalf("%d-well overlay: %v", tc.format, err)
			}
			tt.Frame()
			if err := tt.Click("孔 " + tc.well); err != nil {
				t.Fatalf("%d-well %s selection: %v", tc.format, tc.well, err)
			}
			tt.Frame()
			if !tt.HasText("1 孔") {
				t.Fatalf("%d-well selection missing: %q", tc.format, tt.Texts())
			}
			if err := tt.Click("归入分组 Control"); err != nil {
				t.Fatalf("%d-well assignment: %v", tc.format, err)
			}
			if gotModule != "plate-cck8-d3" || gotGroup != "control" ||
				len(gotWells) != 1 || gotWells[0] != tc.well {
				t.Fatalf("%d-well assignment = %s/%s/%v", tc.format, gotModule, gotGroup, gotWells)
			}
		})
	}
}

func TestPlateGridLayoutKeepsCanvasAndScalesWells(t *testing.T) {
	formats := []int{6, 12, 24, 48, 96, 384}
	var viewportW, viewportH, previousCell float32
	for i, format := range formats {
		geometry, ok := geometryFor(format)
		if !ok {
			t.Fatalf("%d-well geometry is unavailable", format)
		}
		width, height, cell := plateGridLayout(geometry, 1)
		if i == 0 {
			viewportW, viewportH = width, height
		} else if width != viewportW || height != viewportH {
			t.Fatalf("%d-well viewport = %gx%g; want %gx%g",
				format, width, height, viewportW, viewportH)
		}
		if i > 0 && cell >= previousCell {
			t.Fatalf("%d-well cell = %g; want smaller than %g",
				format, cell, previousCell)
		}
		gridW := plateGridLabelWidth + plateGridGap +
			float32(geometry.Columns)*cell +
			float32(geometry.Columns-1)*plateGridGap
		gridH := plateGridHeaderHeight + plateGridGap +
			float32(geometry.Rows)*cell +
			float32(geometry.Rows-1)*plateGridGap
		if gridW > width+0.01 || gridH > height+0.01 {
			t.Fatalf("%d-well grid %gx%g exceeds viewport %gx%g",
				format, gridW, gridH, width, height)
		}
		previousCell = cell
	}
}

func TestHUVECTubeExperimentParses(t *testing.T) {
	raw, err := os.ReadFile("testdata/huvec-tube.asterml")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := Parse(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Modules) != 9 {
		t.Fatalf("modules = %d", len(doc.Modules))
	}
	plate, ok := doc.PlateByID("plate-huvec")
	if !ok || plate.Format != 12 || len(plate.Groups) != 3 {
		t.Fatalf("plate = %+v", plate)
	}
}

func TestWellsInRectUsesGeometry(t *testing.T) {
	g, _ := geometryFor(12)
	all := WellsInRect(g, 24, 4, ui.Rect{X: 0, Y: 0, W: 3 * 28, H: 1 * 28})
	if len(all) != 3 || all[0] != "A1" || all[2] != "A3" {
		t.Fatalf("row selection = %+v", all)
	}
	none := WellsInRect(g, 24, 4, ui.Rect{X: -10, Y: -10, W: 5, H: 5})
	if len(none) != 0 {
		t.Fatalf("outside selection = %+v", none)
	}
}

const calculatorDilutionDoc = "```asterlab\nkind: calculator\nid: dilution-01\nschema: 1\ntitle: Dilution\nmode: dilution\nstock:\n  value: 20\n  unit: mg/mL\ntarget:\n  value: 2\n  unit: mg/mL\nfinal_volume:\n  value: 5\n  unit: mL\n```\n"

func TestCalculatorValidatesAndDerivesDilutionVolumes(t *testing.T) {
	doc, err := Parse(calculatorDilutionDoc)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Modules) != 1 || doc.Modules[0].Kind != "calculator" {
		t.Fatalf("modules = %+v", doc.Modules)
	}
	result := EvalCalculator(doc, doc.Modules[0].Data)
	if result.Err != nil {
		t.Fatal(result.Err)
	}
	if len(result.Rows) < 2 || result.Rows[0].Amount != 0.5 || result.Rows[1].Amount != 4.5 || result.Rows[0].Unit != "mL" {
		t.Fatalf("result = %+v", result)
	}
}

func TestCalculatorRejectsUnknownUnitAndConcentration(t *testing.T) {
	for name, source := range map[string]string{
		"unknown unit":         strings.Replace(calculatorDilutionDoc, "unit: mg/mL", "unit: mg/ml", 1),
		"wrong dimension":      strings.Replace(calculatorDilutionDoc, "unit: mL", "unit: h", 1),
		"target exceeds stock": strings.Replace(calculatorDilutionDoc, "value: 2\n  unit: mg/mL", "value: 30\n  unit: mg/mL", 1),
	} {
		if _, err := Parse(source); err == nil {
			t.Fatalf("%s was accepted", name)
		}
	}
}

const instrumentDoc = "```asterlab\nkind: instrument_profile\nid: instrument-reader\nschema: 1\nclass: plate_reader\nmodel: Synergy H1\ncapabilities:\n  - name: absorbance\n    wavelength: 450 nm\n  - name: fluorescence\nsource: built_in\n```\n"

func TestInstrumentProfileDeclaresCapabilitiesWithoutHardware(t *testing.T) {
	doc, err := Parse(instrumentDoc)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Modules) != 1 || doc.Modules[0].Kind != "instrument_profile" {
		t.Fatalf("modules = %+v", doc.Modules)
	}
	if _, err := Parse(strings.Replace(instrumentDoc, "capabilities:\n  - name: absorbance\n    wavelength: 450 nm\n  - name: fluorescence\n", "", 1)); err == nil {
		t.Fatal("instrument profile without capabilities was accepted")
	}
}

func TestTypedReferenceReportsTargetKind(t *testing.T) {
	source := "```asterlab\nkind: assay\nid: assay-1\nschema: 1\ntitle: A\ngroup_refs: [missing-group]\n```\n"
	_, err := Parse(source)
	if err == nil || !strings.Contains(err.Error(), "field \"group_refs\" references missing group") {
		t.Fatalf("error = %v", err)
	}
}

func TestManifestDeclaresFoundationAndReferenceModules(t *testing.T) {
	manifest, err := BuiltinRegistry().ManifestJSON()
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		FoundationVersion int          `json:"foundationVersion"`
		SDKVersion        string       `json:"sdkVersion"`
		Modules           []Descriptor `json:"modules"`
	}
	if err := json.Unmarshal(manifest, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.FoundationVersion != 1 || decoded.SDKVersion != "2.0.0" || len(decoded.Modules) != 21 {
		t.Fatalf("manifest header/modules = %+v (len=%d)", decoded, len(decoded.Modules))
	}
	for _, module := range decoded.Modules {
		if module.SDK == "" || module.Category == "" || module.Renderers == nil || module.Provenance == nil {
			t.Fatalf("module %s lacks SDK metadata", module.Kind)
		}
	}
	text := string(manifest)
	for _, want := range []string{"\"sdk\": \"2.0.0\"", "\"category\": \"measurement\"", "calculator.v2", "instrument_profile", "\"renderers\""} {
		if !strings.Contains(text, want) {
			t.Fatalf("manifest lacks %s:\n%s", want, text)
		}
	}
}

func TestFoundationSchemaIsShippedAndHasCoreDefinitions(t *testing.T) {
	var schema struct {
		Schema string                     `json:"$schema"`
		Defs   map[string]json.RawMessage `json:"$defs"`
	}
	if err := json.Unmarshal(FoundationSchema(), &schema); err != nil {
		t.Fatal(err)
	}
	if schema.Schema != "https://json-schema.org/draft/2020-12/schema" {
		t.Fatalf("schema dialect = %q", schema.Schema)
	}
	for _, name := range []string{"quantity", "reference", "artifact", "moduleManifest", "diagnostic", "templateManifest"} {
		if _, ok := schema.Defs[name]; !ok {
			t.Fatalf("schema lacks $defs.%s", name)
		}
	}
}

func TestManifestContractRejectsDerivedWithoutCalculator(t *testing.T) {
	module := specModule{Descriptor: Descriptor{
		Kind: "bad", Schema: 1, SDK: "2.0.0", Category: "measurement",
		Outputs: []Port{{Name: "x", Type: "quantity", Origin: "derived"}},
	}}
	if err := validateSpecModule(module, "2.0.0"); err == nil {
		t.Fatal("derived output without calculator was accepted")
	}
}

func TestStep1UsesStableModuleReferencesAndBlocks(t *testing.T) {
	source := "```asterlab\nkind: assay\nid: assay-1\nschema: 1\ntitle: Assay\n```\n```asterlab\nkind: calculator\nid: dilution-01\nschema: 1\ntitle: Dil\nmode: dilution\nstock: {value: 20, unit: mg/mL}\ntarget: {value: 2, unit: mg/mL}\nfinal_volume: {value: 5, unit: mL}\n```\n```asterlab\nkind: instrument_profile\nid: uv-1\nschema: 1\nclass: uv_curing\ncapabilities:\n  - name: 365 nm\nsource: built_in\n```\n```asterlab\nkind: step\nid: step-uv\nschema: 1\ntitle: UV cure\nassay: assay-1\nuses:\n  - ref: uv-1\n    role: instrument\n  - ref: dilution-01\n    role: calculator\nblocks:\n  - kind: prose\n    id: blk-1\n    schema: 1\n    body: Cure under 365 nm lamp.\n```\n"
	doc, err := Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Modules) != 4 || doc.Modules[3].Schema != 1 {
		t.Fatalf("modules = %+v", doc.Modules)
	}
	if _, err := Parse(strings.Replace(source, "ref: uv-1", "ref: missing", 1)); err == nil {
		t.Fatal("missing module use was accepted")
	}
	if _, err := Parse(strings.Replace(source, "role: calculator", "role: instrument", 1)); err == nil {
		t.Fatal("calculator module accepted instrument role")
	}
	if _, err := Parse(strings.Replace(source, "role: calculator", "role: acme:imaging", 1)); err == nil {
		t.Fatal("namespaced role without capability was accepted")
	}

	if _, err := Parse(strings.Replace(source, "    role: instrument", "    role: instrument\n  - ref: uv-1\n    role: instrument", 1)); err == nil {
		t.Fatal("duplicate module use was accepted")
	}
}

func TestStep1DeclaresExecutionSemantics(t *testing.T) {
	source := "```asterlab\nkind: assay\nid: assay-1\nschema: 1\ntitle: Assay\n```\n```asterlab\nkind: step\nid: step-run\nschema: 1\ntitle: Readout\nexecution: executable\nassay: assay-1\npath: cck8/readout\n```\n```asterlab\nkind: step\nid: step-group\nschema: 1\ntitle: Incubation\nexecution: organizational\n```\n"
	if _, err := Parse(source); err != nil {
		t.Fatalf("valid executable and organizational steps rejected: %v", err)
	}
	if _, err := Parse(strings.Replace(source, "execution: organizational", "execution: organizational\npath: cck8/incubation", 1)); err == nil {
		t.Fatal("organizational step accepted an execution path")
	}
}

func TestBuiltinModuleConformance(t *testing.T) {
	seen := map[string]bool{}
	kinds := map[string]bool{}
	for _, module := range BuiltinRegistry().Descriptors() {
		key := specKey(module.Kind, module.Schema)
		if seen[key] {
			t.Fatalf("duplicate module %s", key)
		}
		seen[key] = true
		kinds[module.Kind] = true
		if module.SDK == "" || module.Category == "" || module.Renderers == nil || module.Lifecycle == nil || module.Provenance == nil {
			t.Fatalf("%s lacks SDK contract metadata", key)
		}
		for _, port := range append(append([]Port{}, module.Inputs...), module.Outputs...) {
			if port.Type == "reference" || port.ItemType == "reference" {
				if port.Target == "" {
					t.Fatalf("%s port %s lacks reference target", key, port.Name)
				}
			}
			if port.Origin == "derived" && port.Calculator == "" {
				t.Fatalf("%s derived output %s lacks calculator", key, port.Name)
			}
		}
	}
	for _, kind := range []string{"plate", "calculator", "instrument_profile", "step", "prose", "group_table", "param_table", "figure", "data_table", "checklist", "timer", "attachment", "subflow"} {
		if !kinds[kind] {
			t.Fatalf("missing v2 module %s", kind)
		}
	}
	if !seen[specKey("step", 1)] {
		t.Fatal("step@1 module is not registered")
	}
}

func TestSubflowStarterEmptyAndInteractiveAddDelete(t *testing.T) {
	blk := defaultStarterBlock(nil, "step-1", "subflow")
	items, ok := blk["items"].([]any)
	if !ok || len(items) != 0 {
		t.Fatalf("subflow starter must start empty without boilerplate items, got %+v", blk["items"])
	}

	src := "```asterlab\nkind: subflow\nid: sf-test\nschema: 1\ntitle: 详细子步骤\nitems: []\n```\n"
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse empty subflow failed: %v", err)
	}
	v := &View{
		Doc:         doc,
		Mode:        ModeDesign,
		UnifiedLive: true,
		Allowed:     map[string]bool{PermDocumentEdit: true},
	}
	v.OnUpdateModule = func(id string, props map[string]any) {
		if _, err := doc.UpdateModule(id, props); err != nil {
			t.Fatalf("UpdateModule(%s): %v", id, err)
		}
	}
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		v.Render()
	}, 960, 640)
	tt.Frame()
	if !tt.HasText("暂无子步骤") {
		t.Fatalf("expected empty subflow hint, got: %q", tt.Texts())
	}

	*v.ensureWidgetDraft("sf:sf-test:new_title", "") = "现配无菌 PBS"
	*v.ensureWidgetDraft("sf:sf-test:new_note", "") = "现配"
	if err := tt.Click("添加子步"); err != nil {
		t.Fatalf("click 添加子步: %v", err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	rawItems, _ := doc.Modules[0].Data["items"].([]any)
	if len(rawItems) != 1 || textValue(rawItems[0].(map[string]any), "title") != "现配无菌 PBS" {
		t.Fatalf("expected 1 added subflow item, got %+v", doc.Modules[0].Data["items"])
	}

	// Verify even the last remaining subflow item can be deleted
	if err := tt.Click("删除子步骤"); err != nil {
		t.Fatalf("click 删除子步骤: %v", err)
	}
	tt.Frame()
	rawItems, _ = doc.Modules[0].Data["items"].([]any)
	if len(rawItems) != 0 {
		t.Fatalf("expected last subflow item to be deletable, got %+v", rawItems)
	}
}

func TestParamTableExtractionFromWetLabConditions(t *testing.T) {
	src := "---\ntitle: PCR 与离心条件提取\n---\n\n#@ 操作步骤\n- 待识别操作句\n"
	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	stepOff := len(src) - 2
	cases := []string{
		"12000 rpm 4°C 离心 10 min 收集沉淀",
		"37°C 5% CO₂ 培养箱孵育 24 h",
		"PCR 程序：95°C 变性 30 s，60°C 退火 30 s，共 35 个循环",
	}
	for _, sent := range cases {
		sugs := AnalyzeLabSentenceWithContext(doc, sent, stepOff, nil)
		if len(sugs) == 0 || sugs[0].Kind != "param_table" {
			t.Fatalf("expected param_table suggestion for %q, got %+v", sent, sugs)
		}
		if err := specValidator("param_table")(sugs[0].Modules[0]); err != nil {
			t.Fatalf("param_table module for %q failed spec validation: %v", sent, err)
		}
	}
}
