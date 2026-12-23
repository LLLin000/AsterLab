package asterdoc

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/labio"
)

func build8x12Grid(valFn func(r, c int) string) [][]string {
	grid := make([][]string, 8)
	for r := 0; r < 8; r++ {
		row := make([]string, 12)
		for c := 0; c < 12; c++ {
			row[c] = valFn(r, c)
		}
		grid[r] = row
	}
	return grid
}

func TestSprint2RawDataParse8x12MatrixVariants(t *testing.T) {
	grid := build8x12Grid(func(r, c int) string {
		if r == 2 && c == 5 { // C6
			return "0.312"
		}
		return fmt.Sprintf("%.3f", 0.1+float64(r)*0.05+float64(c)*0.01)
	})

	// 1. Bare 8×12 TSV
	var tsvBare strings.Builder
	for r := 0; r < 8; r++ {
		tsvBare.WriteString(strings.Join(grid[r], "\t") + "\n")
	}

	// 2. Bare 8×12 CSV
	var csvBare strings.Builder
	for r := 0; r < 8; r++ {
		csvBare.WriteString(strings.Join(grid[r], ",") + "\n")
	}

	// 3. Labeled 8×12 TSV with SpectraMax preamble + corner header 1..12 + row labels A..H
	var tsvLabeled strings.Builder
	tsvLabeled.WriteString("Instrument\tSpectraMax i3x\n")
	tsvLabeled.WriteString("OD450\t1\t2\t3\t4\t5\t6\t7\t8\t9\t10\t11\t12\n")
	for r := 0; r < 8; r++ {
		tsvLabeled.WriteString(fmt.Sprintf("%c\t%s\n", 'A'+r, strings.Join(grid[r], "\t")))
	}

	// 4. Column-header-only 8×12 CSV (1..12 header, no A..H row labels)
	var csvHdrOnly strings.Builder
	csvHdrOnly.WriteString("1,2,3,4,5,6,7,8,9,10,11,12\n")
	for r := 0; r < 8; r++ {
		csvHdrOnly.WriteString(strings.Join(grid[r], ",") + "\n")
	}

	cases := []struct {
		name string
		data string
	}{
		{"bare_tsv", tsvBare.String()},
		{"bare_csv", csvBare.String()},
		{"labeled_spectramax_tsv", tsvLabeled.String()},
		{"header_only_csv", csvHdrOnly.String()},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := labio.ParsePlateReaderMatrix8x12([]byte(tc.data))
			if err != nil {
				t.Fatalf("ParsePlateReaderMatrix8x12(%s): %v", tc.name, err)
			}
			if res.Format != 96 || res.Rows != 8 || res.Cols != 12 || len(res.Ordered) != 96 {
				t.Fatalf("unexpected dimensions: format=%d rows=%d cols=%d ordered=%d", res.Format, res.Rows, res.Cols, len(res.Ordered))
			}
			c6 := res.Wells["C6"]
			if c6.Raw != "0.312" || c6.Value == nil || math.Abs(*c6.Value-0.312) > 1e-6 {
				t.Fatalf("C6 mismatch: %+v", c6)
			}
			a1 := res.Wells["A1"]
			if a1.Value == nil || math.Abs(*a1.Value-0.100) > 1e-6 {
				t.Fatalf("A1 mismatch: %+v", a1)
			}
			h12 := res.Wells["H12"]
			if h12.Value == nil || math.Abs(*h12.Value-0.560) > 1e-6 {
				t.Fatalf("H12 mismatch: %+v", h12)
			}
		})
	}
}

func TestSprint2RawDataExcludedWellPreservedAndExported(t *testing.T) {
	src := strings.Join([]string{
		"```asterlab",
		"kind: group_table",
		"id: gt-s2",
		"schema: 1",
		"rows:",
		"  - id: g-ctrl",
		"    name: Vehicle 对照",
		"    role: control",
		"  - id: g-drug",
		"    name: Dox 0.32 uM",
		"    role: treatment",
		"```",
		"",
		"```asterlab",
		"kind: plate",
		"id: pl-s2",
		"schema: 1",
		"format: 96",
		"groups:",
		"  g-ctrl: [C4, C5]",
		"  g-drug: [C6, C7]",
		"excluded_wells: [C6]",
		"```",
		"",
		"```asterlab",
		"kind: data_table",
		"id: dt-s2",
		"schema: 1",
		"title: OD450 原始读数",
		"layout: matrix",
		"container_ref: pl-s2",
		"columns:",
		"  - {key: well, label: 孔位, value_kind: text}",
		"  - {key: group, label: 分组, value_kind: text}",
		"  - {key: od450, label: OD450, value_kind: number, unit: AU}",
		"rows:",
		"  - {well: C4, group: Vehicle 对照, od450: 1.310}",
		"  - {well: C5, group: Vehicle 对照, od450: 1.298}",
		"  - {well: C6, group: Dox 0.32 uM, od450: 0.312}",
		"  - {well: C7, group: Dox 0.32 uM, od450: 1.118}",
		"```",
	}, "\n")

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	v := &View{
		Doc:         doc,
		Mode:        ModeRun,
		UnifiedLive: true,
		ReadOnly:    false,
		OnChange:    func(string) {},
	}
	pl, _ := v.findPlate("pl-s2")
	dtMod := findModuleByID(doc, "dt-s2")
	cols := mapSlice(dtMod.Data["columns"])
	rows := mapSlice(dtMod.Data["rows"])

	// 1. Re-import 8×12 matrix TSV: excluded well C6 (0.312) MUST be preserved intact, never skipped!
	grid := build8x12Grid(func(r, c int) string {
		if r == 2 && c == 5 {
			return "0.312"
		}
		if r == 2 && c == 6 {
			return "1.118"
		}
		return "0.042"
	})
	var tsv strings.Builder
	tsv.WriteString("\t1\t2\t3\t4\t5\t6\t7\t8\t9\t10\t11\t12\n")
	for r := 0; r < 8; r++ {
		tsv.WriteString(fmt.Sprintf("%c\t%s\n", 'A'+r, strings.Join(grid[r], "\t")))
	}
	filled, err := v.ImportPlateReader8x12Raw("dt-s2", pl, cols, rows, "od450", []byte(tsv.String()))
	if err != nil {
		t.Fatalf("ImportPlateReader8x12Raw: %v", err)
	}
	if filled != 96 {
		t.Fatalf("expected all 96 wells imported (including excluded C6), got %d", filled)
	}

	// Reload parsed rows after import and verify C6 kept both raw reading 0.312 AND group association!
	dtMod = findModuleByID(v.Doc, "dt-s2")
	updatedRows := mapSlice(dtMod.Data["rows"])
	foundC6 := false
	for _, rm := range updatedRows {
		if textValue(rm, "well") == "C6" {
			foundC6 = true
			if textValue(rm, "group") != "Dox 0.32 uM" {
				t.Fatalf("C6 lost group association: %+v", rm)
			}
			val, ok := numericValue(rm["od450"])
			if !ok || math.Abs(val-0.312) > 1e-6 {
				t.Fatalf("C6 lost raw value 0.312: %+v", rm)
			}
		}
	}
	if !foundC6 {
		t.Fatalf("C6 row missing after 8×12 import")
	}

	// 2. Render matrix view & confirm crisp danger strikethrough badge "0.312 ⊘"
	tt := ui.NewTester(func() {
		v.Render()
	}, 1280, 900)
	tt.Frame()
	joined := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(joined, "0.312 ⊘") {
		t.Fatalf("data_table matrix missing preserved excluded badge '0.312 ⊘':\n%s", joined)
	}
	if !strings.Contains(joined, "↓ 粘贴/导入 8×12") || !strings.Contains(joined, "↗ 导出 .pzfx / .xlsx / .csv") {
		t.Fatalf("data_table toolbar missing Sprint 2 import/export controls:\n%s", joined)
	}

	// 3. Export raw-only .pzfx (Prism) — verify C6 is emitted with Excluded="1" and raw value 0.312
	pzfxBytes, ext, err := v.ExportDataTableRaw("dt-s2", pl, cols, rows, "od450", "pzfx")
	if err != nil || ext != "pzfx" {
		t.Fatalf("ExportDataTableRaw(pzfx): ext=%q err=%v", ext, err)
	}
	pzfxStr := string(pzfxBytes)
	if !strings.Contains(pzfxStr, `<d Excluded="1">0.312</d>`) {
		t.Fatalf("expected Prism XML <d Excluded=\"1\">0.312</d>, got:\n%s", pzfxStr)
	}
	parsedPZFX, err := labio.ImportPZFX(pzfxBytes)
	if err != nil {
		t.Fatalf("ImportPZFX round-trip failed: %v", err)
	}
	sawExclC6 := false
	for _, yc := range parsedPZFX.Tables[0].YColumns {
		if yc.Title == "Dox 0.32 uM" {
			for _, d := range yc.Subcolumns[0] {
				if d.Excluded && d.Value != nil && math.Abs(*d.Value-0.312) < 1e-6 {
					sawExclC6 = true
				}
			}
		}
	}
	if !sawExclC6 {
		t.Fatalf("Prism .pzfx round-trip did not preserve excluded 0.312 under group 'Dox 0.32 uM'")
	}

	// 4. Export raw-only .csv — verify C6 row has excluded=true and value=0.312
	csvBytes, ext, err := v.ExportDataTableRaw("dt-s2", pl, cols, rows, "od450", "csv")
	if err != nil || ext != "csv" {
		t.Fatalf("ExportDataTableRaw(csv): ext=%q err=%v", ext, err)
	}
	csvClean := bytes.TrimPrefix(csvBytes, []byte{0xef, 0xbb, 0xbf})
	recs, err := csv.NewReader(bytes.NewReader(csvClean)).ReadAll()
	if err != nil {
		t.Fatalf("parse exported csv: %v", err)
	}
	wellIdx, valIdx, exclIdx := -1, -1, -1
	for i, h := range recs[0] {
		switch h {
		case "well":
			wellIdx = i
		case "value":
			valIdx = i
		case "excluded":
			exclIdx = i
		}
	}
	if wellIdx < 0 || valIdx < 0 || exclIdx < 0 {
		t.Fatalf("exported CSV missing required headers: %v", recs[0])
	}
	sawCSVC6 := false
	for _, rec := range recs[1:] {
		if rec[wellIdx] == "C6" {
			sawCSVC6 = true
			if rec[valIdx] != "0.312" || rec[exclIdx] != "true" {
				t.Fatalf("CSV C6 expected value=0.312 excluded=true, got value=%q excluded=%q", rec[valIdx], rec[exclIdx])
			}
		}
	}
	if !sawCSVC6 {
		t.Fatalf("CSV missing C6 row")
	}

	// 5. Export raw-only .xlsx — verify two-sheet workbook with 0.312 ⊘ in matrix sheet
	xlsxBytes, ext, err := v.ExportDataTableRaw("dt-s2", pl, cols, rows, "od450", "xlsx")
	if err != nil || ext != "xlsx" {
		t.Fatalf("ExportDataTableRaw(xlsx): ext=%q err=%v", ext, err)
	}
	mtxSheet, err := labio.ParseTabularData(xlsxBytes, labio.TabularOptions{Format: "xlsx", SheetName: "Plate 8x12"})
	if err != nil {
		t.Fatalf("ParseTabularData(Plate 8x12): %v", err)
	}
	if mtxSheet.Rows[3][6] != "0.312 ⊘" {
		t.Fatalf("XLSX Plate 8x12 C6 expected '0.312 ⊘', got %q (row=%v)", mtxSheet.Rows[3][6], mtxSheet.Rows[3])
	}
}

func TestSprint2PlateOpsOuterRingAndSerialDilution(t *testing.T) {
	pl := &Plate{
		ID:     "pl-96",
		Format: 96,
		Groups: map[string][]string{
			"g-1": {"B2", "B3", "B4", "B5"},
		},
		Samples: map[string]string{
			"B2": "S1",
		},
	}

	// Apply 1-click Outer Ring PBS seal
	patch, affected := ApplyOuterRingPBS(pl, true)
	if len(affected) != 36 {
		t.Fatalf("expected 36 PBS border wells, got %d", len(affected))
	}
	roles := patch["roles"].(map[string]string)
	if roles["A1"] != "edge_pbs" || roles["H12"] != "edge_pbs" || roles["B1"] != "edge_pbs" || roles["G12"] != "edge_pbs" {
		t.Fatalf("missing expected PBS border roles (edge_pbs), got A1=%q H12=%q", roles["A1"], roles["H12"])
	}
	if roles["B2"] != "" {
		t.Fatalf("inner well B2 should remain untouched, got role=%q", roles["B2"])
	}

	// Apply custom half-log serial dilution (30 uM ÷ 3.162)
	_, values, err := ApplySerialDilutionToPlate(pl, []string{"B2", "B3", "B4", "B5"}, 30, 3.162, "uM", "row", "/", "浓度梯度")
	if err != nil {
		t.Fatalf("ApplySerialDilutionToPlate: %v", err)
	}
	if values["B2"] != "30 uM" || values["B3"] != "9.4877 uM" || values["B4"] != "3.0005 uM" {
		t.Fatalf("unexpected half-log dilution values: %+v", values)
	}

	// Toggle excluded well preserving metadata
	nextExcl, added := ToggleExcludedWellsPatch(pl, []string{"C6"})
	if !added || len(nextExcl) != 1 || nextExcl[0] != "C6" {
		t.Fatalf("ToggleExcludedWellsPatch add failed: %v %v", nextExcl, added)
	}
	pl.ExcludedWells = nextExcl
	nextExcl2, added2 := ToggleExcludedWellsPatch(pl, []string{"C6"})
	if added2 || len(nextExcl2) != 0 {
		t.Fatalf("ToggleExcludedWellsPatch remove failed: %v %v", nextExcl2, added2)
	}
}
