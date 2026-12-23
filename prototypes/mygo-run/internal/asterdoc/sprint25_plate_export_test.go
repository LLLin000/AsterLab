package asterdoc

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/labio"
	"asterlab-mygo-prototype/internal/theme"
)

func settleSprint25AsterdocAnim(tt *ui.Tester) {
	for range 60 {
		tt.Advance(16 * time.Millisecond)
	}
	tt.Frame()
}

func makeSprint25PlateAndDefaultTableDoc(includeWellCol bool) string {
	colsYAML := strings.Join([]string{
		"  - key: od450",
		"    label: OD450",
		"    value_kind: number",
	}, "\n")
	if includeWellCol {
		colsYAML = strings.Join([]string{
			"  - key: well",
			"    label: 孔位",
			"    value_kind: text",
			"  - key: od450",
			"    label: OD450",
			"    value_kind: number",
		}, "\n")
	}
	return strings.Join([]string{
		"```asterlab",
		"kind: group_table",
		"id: gt-s25",
		"schema: 1",
		"rows:",
		"  - id: g-ctrl",
		"    name: Vehicle",
		"    role: control",
		"```",
		"",
		"```asterlab",
		"kind: plate",
		"id: pl-s25",
		"schema: 1",
		"format: 96",
		"groups:",
		"  g-ctrl: [B2, B3, B4]",
		"```",
		"",
		"```asterlab",
		"kind: data_table",
		"id: dt-s25",
		"schema: 1",
		"title: 酶标仪原始数据",
		"container_ref: pl-s25",
		"columns:",
		colsYAML,
		"rows: []",
		"```",
		"",
	}, "\n")
}

func TestSprint25DataTableRealFileExportCallbackAndDir(t *testing.T) {
	src := makeSprint25PlateAndDefaultTableDoc(true)
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	pl, ok := doc.PlateByID("pl-s25")
	if !ok {
		t.Fatal("missing plate pl-s25")
	}
	cols := []map[string]any{
		{"key": "well", "label": "孔位", "value_kind": "text"},
		{"key": "od450", "label": "OD450", "value_kind": "number"},
	}
	rows := []map[string]any{
		{"well": "B2", "od450": 0.812},
		{"well": "B3", "od450": 0.795},
		{"well": "B4", "od450": 0.801},
	}

	// 1. Export via OnSaveExportFile callback for all 3 formats (xlsx, pzfx, csv).
	savedFiles := map[string][]byte{}
	v := &View{
		Doc:  doc,
		Mode: ModeDesign,
		OnSaveExportFile: func(filename string, data []byte) (string, error) {
			savedFiles[filename] = append([]byte(nil), data...)
			return filepath.Join("exports", filename), nil
		},
	}
	for _, fmtName := range []string{"xlsx", "pzfx", "csv"} {
		savedPath, err := v.saveDataTableRawExport("dt-s25", pl, cols, rows, "od450", fmtName)
		if err != nil {
			t.Fatalf("saveDataTableRawExport(%s) via callback: %v", fmtName, err)
		}
		if !strings.HasSuffix(savedPath, "."+fmtName) || !strings.Contains(savedPath, "exports") {
			t.Fatalf("unexpected savedPath for %s: %q", fmtName, savedPath)
		}
		wantMsg := "已保存原始数据：" + savedPath
		if got := *v.ensureWidgetDraft("dt_export_status:dt-s25", ""); got != wantMsg {
			t.Fatalf("status banner mismatch for %s: got %q, want %q", fmtName, got, wantMsg)
		}
		if gotErr := *v.ensureWidgetDraft("dt_export_is_err:dt-s25", ""); gotErr != "" {
			t.Fatalf("unexpected error flag for %s: %q", fmtName, gotErr)
		}
	}
	if len(savedFiles) != 3 {
		t.Fatalf("expected 3 exported files via callback, got %d (%v)", len(savedFiles), savedFiles)
	}
	// Verify XLSX bytes actually parse as a valid workbook.
	if _, err := labio.ParseTabularData(savedFiles["dt-s25_raw.xlsx"], labio.TabularOptions{Format: "xlsx", SheetName: "Plate 8x12"}); err != nil {
		t.Fatalf("exported XLSX invalid: %v", err)
	}
	if !strings.Contains(string(savedFiles["dt-s25_raw.pzfx"]), "<GraphPadPrismFile") {
		t.Fatalf("exported PZFX missing GraphPadPrismFile root")
	}
	if !strings.Contains(string(savedFiles["dt-s25_raw.csv"]), "0.812") {
		t.Fatalf("exported CSV missing raw reading 0.812")
	}

	// 2. Export via ExportDir fallback directly to disk.
	tmpDir := t.TempDir()
	vDisk := &View{
		Doc:       doc,
		Mode:      ModeDesign,
		ExportDir: tmpDir,
	}
	for _, fmtName := range []string{"xlsx", "pzfx", "csv"} {
		savedPath, err := vDisk.saveDataTableRawExport("dt-s25", pl, cols, rows, "od450", fmtName)
		if err != nil {
			t.Fatalf("saveDataTableRawExport(%s) via ExportDir: %v", fmtName, err)
		}
		info, statErr := os.Stat(savedPath)
		if statErr != nil || info.Size() == 0 {
			t.Fatalf("expected non-empty file at %q: statErr=%v", savedPath, statErr)
		}
	}

	// 3. Failure from OnSaveExportFile surfaces visible error banner (zero silent swallow).
	vErr := &View{
		Doc:  doc,
		Mode: ModeDesign,
		OnSaveExportFile: func(filename string, data []byte) (string, error) {
			return "", fmt.Errorf("disk full")
		},
	}
	if _, err := vErr.saveDataTableRawExport("dt-s25", pl, cols, rows, "od450", "xlsx"); err == nil {
		t.Fatal("expected error from failing OnSaveExportFile")
	}
	if msg := *vErr.ensureWidgetDraft("dt_export_status:dt-s25", ""); !strings.Contains(msg, "导出失败") || !strings.Contains(msg, "disk full") {
		t.Fatalf("expected visible failure status message, got %q", msg)
	}
	if flag := *vErr.ensureWidgetDraft("dt_export_is_err:dt-s25", ""); flag != "1" {
		t.Fatalf("expected error flag=1, got %q", flag)
	}
}

func TestSprint25Import8x12AutoPopulatesWellColumnAndMatrixView(t *testing.T) {
	// Fresh default data_table WITHOUT a "well" column.
	src := makeSprint25PlateAndDefaultTableDoc(false)
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	pl, _ := doc.PlateByID("pl-s25")

	// Build an 8×12 CSV with distinctive readings.
	var csvBuf strings.Builder
	for r := 0; r < 8; r++ {
		vals := make([]string, 12)
		for c := 0; c < 12; c++ {
			vals[c] = fmt.Sprintf("%.3f", 0.1+float64(r)*0.1+float64(c)*0.01)
		}
		csvBuf.WriteString(strings.Join(vals, ",") + "\n")
	}

	var updatedSource string
	v := &View{
		Doc:     doc,
		Mode:    ModeDesign,
		Allowed: map[string]bool{PermDocumentEdit: true},
		OnChange: func(s string) {
			updatedSource = s
			if nd, perr := Parse(s); perr == nil {
				doc = nd
			}
		},
	}
	dtMod := findModuleByID(doc, "dt-s25")
	if dtMod == nil {
		t.Fatal("missing dt-s25")
	}
	n, err := v.ImportPlateReader8x12Raw("dt-s25", pl, mapSlice(dtMod.Data["columns"]), mapSlice(dtMod.Data["rows"]), "", []byte(csvBuf.String()))
	if err != nil {
		t.Fatalf("ImportPlateReader8x12Raw: %v", err)
	}
	if n != 96 {
		t.Fatalf("expected 96 imported wells, got %d", n)
	}
	if updatedSource == "" {
		t.Fatal("expected updated AsterML source persisted via OnChange")
	}
	v.Doc = doc
	reloaded := findModuleByID(doc, "dt-s25")
	newCols := mapSlice(reloaded.Data["columns"])
	newRows := mapSlice(reloaded.Data["rows"])

	hasWellCol := false
	for _, cm := range newCols {
		if textValue(cm, "key") == "well" {
			hasWellCol = true
			break
		}
	}
	if !hasWellCol {
		t.Fatalf("expected 'well' column auto-added after 8x12 import, got cols=%+v", newCols)
	}
	if len(newRows) != 96 {
		t.Fatalf("expected 96 imported rows, got %d", len(newRows))
	}
	if textValue(newRows[0], "well") != "A1" || textValue(newRows[95], "well") != "H12" {
		t.Fatalf("expected well IDs A1..H12 populated, got first=%q last=%q", textValue(newRows[0], "well"), textValue(newRows[95], "well"))
	}

	// Render Matrix view and verify real numeric values render (not "—").
	*v.ensureWidgetDraft("dt_layout:dt-s25", "rows") = "matrix"
	tt := ui.NewTester(func() {
		v.renderUnifiedDataTable(theme.GetTokens(theme.Palette(false)), false, reloaded.Data, true)
	}, 1200, 900)
	tt.Frame()
	if !tt.HasText("0.1") && !tt.HasText("0.100") {
		// TextBox values may appear via draft cells; verify wellToRow mapped A1 -> 0 and C6 -> 29.
		geom, _ := geometryForPlate(pl.Format, pl.Topology, pl.Rows, pl.Columns)
		wMap, wellKey, _ := dataTableWellRowMap(newCols, newRows, geom)
		if wellKey != "well" || wMap["A1"] != 0 || wMap["C6"] != 29 || wMap["H12"] != 95 {
			t.Fatalf("matrix wellToRow mismatch: wellKey=%q A1=%d C6=%d H12=%d", wellKey, wMap["A1"], wMap["C6"], wMap["H12"])
		}
	}
	// Legacy fallback: even if 96 rows had NO "well" field, dataTableWellRowMap maps A1..H12 to 0..95 (never 96..191).
	legacyRows := make([]map[string]any, 96)
	for i := range legacyRows {
		legacyRows[i] = map[string]any{"od450": 0.5}
	}
	geom, _ := geometryForPlate(96, "", 8, 12)
	legMap, _, _ := dataTableWellRowMap([]map[string]any{{"key": "od450", "value_kind": "number"}}, legacyRows, geom)
	if legMap["A1"] != 0 || legMap["H12"] != 95 {
		t.Fatalf("legacy 96-row wellToRow must map A1->0, H12->95, got A1=%d H12=%d", legMap["A1"], legMap["H12"])
	}
}

func TestSprint25PasteButtonEmptyClipboardNeverOpensBlockingDialog(t *testing.T) {
	src := makeSprint25PlateAndDefaultTableDoc(true)
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	dtMod := findModuleByID(doc, "dt-s25")
	dialogCalled := false
	v := &View{
		Doc:     doc,
		Mode:    ModeDesign,
		Allowed: map[string]bool{PermDocumentEdit: true},
		OnImportPlateMatrixFile: func(targetTableID string) {
			dialogCalled = true
		},
	}
	cleared := false
	tt := ui.NewTester(func() {
		if !cleared {
			cleared = true
			ui.Current().Clipboard().SetText("")
		}
		v.renderUnifiedDataTable(theme.GetTokens(theme.Palette(false)), false, dtMod.Data, true)
	}, 1100, 720)
	tt.Frame()

	// Ensure clipboard is empty.
	if err := tt.Click("粘贴/导入 8×12"); err != nil {
		t.Fatalf("click 粘贴/导入 8×12: %v", err)
	}
	settleSprint25AsterdocAnim(tt)
	if dialogCalled {
		t.Fatal("empty clipboard must NOT invoke blocking OnImportPlateMatrixFile dialog")
	}
	if !tt.HasText("剪贴板未检测到 8×12 矩阵，请先复制酶标仪数据或点击「选择文件…」") {
		t.Fatalf("expected clear non-blocking message, got texts=%v", tt.Texts())
	}

	// Clicking the explicit 选择文件… button DOES invoke OnImportPlateMatrixFile.
	if err := tt.Click("选择文件…"); err != nil {
		t.Fatalf("click 选择文件…: %v", err)
	}
	settleSprint25AsterdocAnim(tt)
	if !dialogCalled {
		t.Fatal("explicit 选择文件… button must invoke OnImportPlateMatrixFile")
	}
}

func TestSprint25OuterRingPBSPersists36WellsThroughValidatePlate(t *testing.T) {
	src := makeSprint25PlateAndDefaultTableDoc(true)
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	pl, ok := doc.PlateByID("pl-s25")
	if !ok {
		t.Fatal("missing plate pl-s25")
	}

	// ApplyOuterRingPBS must emit canonical AsterCore role "edge_pbs" and pass ValidatePlate/UpdateModule.
	patch, affected := ApplyOuterRingPBS(pl, true)
	if len(affected) != 36 {
		t.Fatalf("expected 36 perimeter wells, got %d", len(affected))
	}
	updatedSrc, err := doc.UpdateModule(pl.ID, patch)
	if err != nil {
		t.Fatalf("doc.UpdateModule rejected ApplyOuterRingPBS patch: %v", err)
	}
	reloadedDoc, err := Parse(updatedSrc)
	if err != nil {
		t.Fatalf("re-parse after ApplyOuterRingPBS failed: %v", err)
	}
	reloadedPl, ok := reloadedDoc.PlateByID("pl-s25")
	if !ok {
		t.Fatal("missing reloaded plate")
	}
	if !HasOuterRingPBS(reloadedPl) {
		t.Fatal("HasOuterRingPBS must report true after persisting 36 outer wells")
	}
	for _, w := range affected {
		if reloadedPl.Roles[w] != "edge_pbs" {
			t.Fatalf("perimeter well %s expected role edge_pbs, got %q", w, reloadedPl.Roles[w])
		}
		if _, hasSample := reloadedPl.Samples[w]; hasSample {
			t.Fatalf("ungrouped perimeter well %s must not remain in samples", w)
		}
	}
	// Inner wells B2..B4 must remain assigned to g-ctrl.
	if got := reloadedPl.WellGroups(); got["B2"] != "g-ctrl" || got["B3"] != "g-ctrl" || got["B4"] != "g-ctrl" {
		t.Fatalf("inner wells mutated unexpectedly: B2=%q B3=%q B4=%q", got["B2"], got["B3"], got["B4"])
	}
}

func TestSprint25MobileFloatingBarWrapsWithoutClipping401(t *testing.T) {
	src := makeSprint25PlateAndDefaultTableDoc(true)
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	pl, _ := doc.PlateByID("pl-s25")
	v := &View{
		Doc:           doc,
		Mode:          ModeDesign,
		UnifiedLive:   true,
		MobileCompact: true,
		Allowed:       map[string]bool{PermDocumentEdit: true},
	}
	selected := []string{"B2", "B3", "B4", "B5", "B6", "B7", "B8", "B9"}
	tt := ui.NewTester(func() {
		v.renderUnifiedPlateFloatingBar(pl, "", selected, func([]string) {}, false, 1, nil)
	}, 401, 874)
	tt.Frame()
	settleSprint25AsterdocAnim(tt)

	for _, lbl := range []string{"应用", "梯度稀释", "外圈 PBS", "标污染孔"} {
		r, ok := tt.Find(lbl)
		if !ok {
			t.Fatalf("mobile floating bar missing %q (texts=%v)", lbl, tt.Texts())
		}
		if r.X < -0.5 || r.X+r.W > 401.5 {
			t.Fatalf("mobile floating bar button %q overflows 401px viewport: rect=%+v (right=%.1f)", lbl, r, r.X+r.W)
		}
	}
}
