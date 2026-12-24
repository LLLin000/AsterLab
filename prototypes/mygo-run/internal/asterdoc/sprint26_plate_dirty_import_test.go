package asterdoc

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/labio"
	"asterlab-mygo-prototype/internal/theme"
	plateui "asterlab-mygo-prototype/internal/uikit/plate"
)

func TestSprint26PlateFormatSwitchPrunesAndRecomputesPBS(t *testing.T) {
	p := &Plate{
		ID:       "pl-fmt",
		Title:    "96 孔板布局",
		Format:   96,
		Rows:     8,
		Columns:  12,
		Topology: "plate",
		Groups: map[string][]string{
			"g-ctrl": {"B2", "B3", "E8", "F10"},
			"g-drug": {"C4", "G11", "H11"},
		},
		Samples: map[string]string{
			"B2":  "Ctrl-1",
			"B3":  "Ctrl-2",
			"E8":  "Out-1",
			"F10": "Out-2",
			"C4":  "Drug-1",
			"G11": "Out-3",
			"H11": "Out-4",
		},
		Replicates: map[string]int{
			"B2":  1,
			"B3":  2,
			"E8":  1,
			"F10": 2,
			"C4":  1,
			"G11": 1,
			"H11": 2,
		},
		Factors: map[string]map[string]string{
			"剂量": {
				"B2":  "0 uM",
				"E8":  "10 uM",
				"G11": "100 uM",
			},
		},
		Layers: map[string]map[string]string{
			"浓度梯度": {
				"B2":  "100 nM",
				"H12": "0.1 nM",
			},
		},
		ExcludedWells: []string{"B2", "E8", "F10", "G11", "H12"},
		PinnedWells:   []string{"B2", "F10"},
		Roles:         map[string]string{},
	}
	// Apply 36 outer-ring PBS wells on 96-well plate.
	pbsPatch, ring96 := ApplyOuterRingPBS(p, true)
	if len(ring96) != 36 {
		t.Fatalf("expected 36 perimeter wells on 96-well plate, got %d", len(ring96))
	}
	p.Roles = pbsPatch["roles"].(map[string]string)
	p.Layers = pbsPatch["layers"].(map[string]map[string]string)
	p.Groups = pbsPatch["groups"].(map[string][]string)
	if !HasOuterRingPBS(p) {
		t.Fatal("expected HasOuterRingPBS=true on 96-well plate")
	}

	// Switch 96 -> 24 (4×6).
	if _, err := ApplyPlateFormatSwitch(p, 24); err != nil {
		t.Fatalf("ApplyPlateFormatSwitch(24): %v", err)
	}
	if p.Format != 24 || p.Rows != 4 || p.Columns != 6 {
		t.Fatalf("unexpected 24-well dims: format=%d rows=%d cols=%d", p.Format, p.Rows, p.Columns)
	}
	// Verify every well across all maps/lists is strictly inside 4×6.
	checkInBounds := func(label, w string) {
		if !ValidPlateWell(w, "plate", p.Rows, p.Columns) {
			t.Fatalf("%s retained out-of-bounds well %q after switch to 24-well (4×6)", label, w)
		}
	}
	for gid, ws := range p.Groups {
		for _, w := range ws {
			checkInBounds("groups["+gid+"]", w)
		}
	}
	for w := range p.Samples {
		checkInBounds("samples", w)
	}
	for w := range p.Replicates {
		checkInBounds("replicates", w)
	}
	for w := range p.Roles {
		checkInBounds("roles", w)
	}
	for dim, fm := range p.Factors {
		for w := range fm {
			checkInBounds("factors["+dim+"]", w)
		}
	}
	for lName, lm := range p.Layers {
		for w := range lm {
			checkInBounds("layers["+lName+"]", w)
		}
	}
	for _, w := range p.ExcludedWells {
		checkInBounds("excluded_wells", w)
	}
	for _, w := range p.PinnedWells {
		checkInBounds("pinned_wells", w)
	}
	if len(p.ExcludedWells) != 1 || p.ExcludedWells[0] != "B2" {
		t.Fatalf("expected only in-bounds excluded well [B2], got %v", p.ExcludedWells)
	}
	if !HasOuterRingPBS(p) {
		t.Fatal("expected outer-ring PBS recomputed and active on 24-well plate")
	}
	pbs24 := 0
	for _, r := range p.Roles {
		if r == "edge_pbs" {
			pbs24++
		}
	}
	if pbs24 != 16 {
		t.Fatalf("expected exactly 16 perimeter PBS wells on 24-well plate, got %d", pbs24)
	}
	uiWells := map[string]plateui.WellState{}
	for w, g := range p.WellGroups() {
		uiWells[w] = plateui.WellState{Group: g, SampleID: p.Samples[w]}
	}
	assigned, pbsCount := plateui.CountAssignedWellsIncludingPBS(uiWells, p.Roles, p.Rows, p.Columns, false)
	if assigned > 24 || pbsCount != 16 {
		t.Fatalf("24-well count mismatch: assigned=%d/24 pbs=%d", assigned, pbsCount)
	}

	// Switch 24 -> 384 (16×24) and verify 76 perimeter PBS wells with NO stale interior PBS markers.
	if _, err := ApplyPlateFormatSwitch(p, 384); err != nil {
		t.Fatalf("ApplyPlateFormatSwitch(384): %v", err)
	}
	if p.Format != 384 || p.Rows != 16 || p.Columns != 24 {
		t.Fatalf("unexpected 384-well dims: format=%d rows=%d cols=%d", p.Format, p.Rows, p.Columns)
	}
	if !HasOuterRingPBS(p) {
		t.Fatal("expected outer-ring PBS recomputed and active on 384-well plate")
	}
	pbs384 := 0
	for w, r := range p.Roles {
		if r == "edge_pbs" {
			if !plateui.IsOuterRingWell(w, 16, 24) {
				t.Fatalf("stale interior well %q kept edge_pbs after switch to 384-well", w)
			}
			pbs384++
		}
	}
	if pbs384 != 76 {
		t.Fatalf("expected exactly 76 perimeter PBS wells on 384-well plate, got %d", pbs384)
	}
}

func TestSprint26ParsePlateReaderMatrixTolerantDirtyAndPartial(t *testing.T) {
	dirty4x6 := strings.Join([]string{
		"",
		"Instrument\tSpectraMax i3x",
		"Wavelength\t450 nm",
		"",
		"\t1\t2\t3\t4\t5\t6",
		"A\t1.23e-4\t0.512\tOVRFLW\t0.498\t0.601\tNaN",
		"B\t0.321\tN/A\t0.415\t0.512\tERR\t0.620",
		"",
		"C\t0.210\t0.220\t0.230\t#VALUE!\t0.250\t0.260",
		"D\t0.111\t0.112\t****\t0.114\t0.115\t0.116",
		"~End",
	}, "\n")

	prev, err := labio.ParsePlateReaderMatrixTolerant([]byte(dirty4x6), 8, 12)
	if err != nil {
		t.Fatalf("ParsePlateReaderMatrixTolerant failed: %v", err)
	}
	if prev.Rows != 4 || prev.Cols != 6 {
		t.Fatalf("expected 4×6 sub-matrix, got %d×%d", prev.Rows, prev.Cols)
	}
	if !prev.IsPartial || !prev.NeedsConfirm {
		t.Fatalf("expected IsPartial=true NeedsConfirm=true, got partial=%v confirm=%v", prev.IsPartial, prev.NeedsConfirm)
	}
	if prev.ValidCount != 18 || prev.AbnormalCount != 6 {
		t.Fatalf("expected valid=18 abnormal=6, got valid=%d abnormal=%d (tokens=%v)", prev.ValidCount, prev.AbnormalCount, prev.AbnormalTokens)
	}
	var sawSci bool
	for _, cell := range prev.Cells {
		if cell.Value != nil && (math.IsNaN(*cell.Value) || math.IsInf(*cell.Value, 0)) {
			t.Fatalf("cell %s emitted non-finite float %v", cell.Coord, *cell.Value)
		}
		if cell.Coord == "A1" {
			if cell.Value == nil || math.Abs(*cell.Value-1.23e-4) > 1e-10 {
				t.Fatalf("A1 scientific notation parse mismatch: %+v", cell)
			}
			sawSci = true
		}
		if cell.Coord == "A3" && (!cell.Abnormal || cell.Value != nil || cell.Raw != "OVRFLW") {
			t.Fatalf("A3 OVRFLW mismatch: %+v", cell)
		}
		if cell.Coord == "A6" && (!cell.Abnormal || cell.Value != nil || cell.Raw != "NaN") {
			t.Fatalf("A6 NaN mismatch: %+v", cell)
		}
		if cell.Coord == "B2" && (!cell.Abnormal || cell.Value != nil || cell.Raw != "N/A") {
			t.Fatalf("B2 N/A mismatch: %+v", cell)
		}
	}
	if !sawSci {
		t.Fatal("missing cell A1 with scientific notation 1.23e-4")
	}

	// Clean full 8×12 matrix requires NO confirmation.
	var fullBuf strings.Builder
	for r := 0; r < 8; r++ {
		row := make([]string, 12)
		for c := 0; c < 12; c++ {
			row[c] = fmt.Sprintf("%.3f", 0.2+float64(r)*0.05+float64(c)*0.01)
		}
		fullBuf.WriteString(strings.Join(row, ",") + "\n")
	}
	cleanPrev, err := labio.ParsePlateReaderMatrixTolerant([]byte(fullBuf.String()), 8, 12)
	if err != nil {
		t.Fatalf("clean 8×12 tolerant parse failed: %v", err)
	}
	if cleanPrev.IsPartial || cleanPrev.NeedsConfirm || cleanPrev.ValidCount != 96 || cleanPrev.AbnormalCount != 0 {
		t.Fatalf("clean 8×12 should commit directly: %+v", cleanPrev)
	}
}

func TestSprint26WidgetTablesDirtyMatrixPreviewConfirmAndFitToggle(t *testing.T) {
	src := strings.Join([]string{
		"```asterlab",
		"kind: group_table",
		"id: gt-s26",
		"schema: 1",
		"rows:",
		"  - id: g-ctrl",
		"    name: Vehicle",
		"    role: control",
		"```",
		"",
		"```asterlab",
		"kind: plate",
		"id: pl-s26",
		"schema: 1",
		"format: 96",
		"groups:",
		"  g-ctrl: [A1, A2, A3, B1]",
		"```",
		"",
		"```asterlab",
		"kind: data_table",
		"id: dt-s26",
		"schema: 1",
		"title: 原始读数",
		"layout: matrix",
		"container_ref: pl-s26",
		"columns:",
		"  - {key: well, label: 孔位, value_kind: text}",
		"  - {key: od450, label: OD450, value_kind: number, unit: AU}",
		"rows: []",
		"```",
	}, "\n")

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	v := &View{
		Doc:         doc,
		Mode:        ModeDesign,
		UnifiedLive: true,
		ReadOnly:    false,
		Allowed:     map[string]bool{PermDocumentEdit: true},
		OnChange:    func(string) {},
	}
	pl, _ := v.findPlate("pl-s26")
	dtMod := findModuleByID(doc, "dt-s26")
	cols := mapSlice(dtMod.Data["columns"])
	rows := mapSlice(dtMod.Data["rows"])

	dirty := strings.Join([]string{
		"1.23e-4,0.45,OVRFLW,0.52",
		"NaN,0.61,N/A,0.72",
	}, "\n")
	prev, committed, err := v.ImportPlateReaderTolerant("dt-s26", pl, cols, rows, "od450", []byte(dirty))
	if err != nil {
		t.Fatalf("ImportPlateReaderTolerant: %v", err)
	}
	if prev == nil || !prev.NeedsConfirm || committed != 0 {
		t.Fatalf("expected staged preview without immediate commit, got prev=%+v committed=%d", prev, committed)
	}

	// Render and verify 1-line inline confirmation bar + desktop 1-12 fit toggle.
	tt := ui.NewTester(func() {
		v.Render()
	}, 1364, 900)
	tt.Frame()
	joined := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"识别到 5 个有效读数 + 3 个溢出异常孔", "确认写入原始数据", "取消", "1–12 一屏适配"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected %q in rendered data_table view:\n%s", want, joined)
		}
	}

	// Toggle 1-12 fit-to-screen density button.
	if err := tt.Click("1–12 一屏适配"); err != nil {
		t.Fatalf("click 1–12 一屏适配: %v", err)
	}
	tt.Frame()
	if !*v.ensureWidgetBool("dt_mat_fit:dt-s26") {
		t.Fatal("expected dt_mat_fit:dt-s26=true after clicking toggle")
	}

	// Confirm dirty matrix write via inline preview button.
	if err := tt.Click("确认写入原始数据"); err != nil {
		t.Fatalf("click 确认写入原始数据: %v", err)
	}
	tt.Frame()

	if v.getPendingDirtyMatrix("dt-s26") != nil {
		t.Fatal("expected pending dirty matrix preview cleared after confirmation")
	}
	reloadedDT := findModuleByID(v.Doc, "dt-s26")
	newRows := mapSlice(reloadedDT.Data["rows"])
	foundA1, foundA3, foundB1, foundB3 := false, false, false, false
	for _, rm := range newRows {
		switch textValue(rm, "well") {
		case "A1":
			val, ok := numericValue(rm["od450"])
			if !ok || math.Abs(val-1.23e-4) > 1e-10 {
				t.Fatalf("A1 raw float mismatch: %+v", rm)
			}
			foundA1 = true
		case "A3":
			if textValue(rm, "od450") != "OVRFLW" {
				t.Fatalf("A3 must keep raw token 'OVRFLW', got %+v", rm)
			}
			foundA3 = true
		case "B1":
			if textValue(rm, "od450") != "NaN" {
				t.Fatalf("B1 must keep raw token 'NaN' as text, got %+v", rm)
			}
			foundB1 = true
		case "B3":
			if textValue(rm, "od450") != "N/A" {
				t.Fatalf("B3 must keep raw token 'N/A' as text, got %+v", rm)
			}
			foundB3 = true
		}
	}
	if !foundA1 || !foundA3 || !foundB1 || !foundB3 {
		t.Fatalf("missing expected imported rows: A1=%v A3=%v B1=%v B3=%v status=%q errFlag=%q sampleErr=%q len=%d src=%s", foundA1, foundA3, foundB1, foundB3, *v.ensureWidgetDraft("dt_export_status:dt-s26", ""), *v.ensureWidgetDraft("dt_export_is_err:dt-s26", ""), v.PlateSampleError, len(newRows), v.Doc.Source)
	}
	reloadedPL, ok := v.Doc.PlateByID("pl-s26")
	if !ok {
		t.Fatal("missing plate pl-s26 after commit")
	}
	excl := map[string]bool{}
	for _, w := range reloadedPL.ExcludedWells {
		excl[w] = true
	}
	for _, wantExcl := range []string{"A3", "B1", "B3"} {
		if !excl[wantExcl] {
			t.Fatalf("expected abnormal well %q flagged in plate excluded_wells, got %v", wantExcl, reloadedPL.ExcludedWells)
		}
	}
}

func TestSprint26GradientBrushExcludedOverlayDoesNotPanic(t *testing.T) {
	src := strings.Join([]string{
		"```asterlab",
		"kind: group_table",
		"id: gt-grad",
		"schema: 1",
		"rows:",
		"  - id: g-1",
		"    name: Drug",
		"    role: treatment",
		"```",
		"",
		"```asterlab",
		"kind: plate",
		"id: pl-grad",
		"schema: 1",
		"format: 96",
		"groups:",
		"  g-1: [B2, B3, B4]",
		"excluded_wells: [B3]",
		"```",
	}, "\n")
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	pl, _ := doc.PlateByID("pl-grad")
	geom, _ := geometryForPlate(pl.Format, pl.Topology, pl.Rows, pl.Columns)
	v := &View{
		Doc:               doc,
		Mode:              ModeDesign,
		plateGradientMode: map[string]bool{"pl-grad": true},
	}
	for _, dark := range []bool{false, true} {
		dark := dark
		tok := theme.GetTokens(theme.Palette(dark))
		tt := ui.NewTester(func() {
			ui.Current().SetTheme(theme.Palette(dark))
			v.renderPlateMatrixBrush(tok, pl, geom, map[string]bool{}, map[string]bool{"B3": true}, map[string]int{"g-1": 0}, map[string]string{"g-1": "Drug"}, dark)
		}, 1024, 720)
		tt.Frame()
	}
}
