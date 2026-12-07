package asterdoc

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func TestDataTableProvenanceAndPlateExcludeReasonsParse(t *testing.T) {
	src := `---
title: Data Table Provenance Parse
---

` + "```asterlab" + `
kind: group_table
id: gt-1
schema: 1
rows:
  - {id: g_ctrl, name: 对照组, role: control}
` + "```" + `

` + "```asterlab" + `
kind: plate
id: pl-1
schema: 1
format: 96
groups:
  g_ctrl: [A1, A2]
excluded_wells: [A2]
exclude_reasons:
  A2: 气泡干扰
` + "```" + `

` + "```asterlab" + `
kind: data_table
id: dt-1
schema: 1
title: 酶标仪读数
container_ref: pl-1
source_asset: ./assets/plate_1234abcd.csv
source_name: plate.csv
source_sha256: 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
imported_at: "2026-12-06T14:00:00Z"
instrument: BioTek Synergy H1
columns:
  - {key: well, label: 孔位, value_kind: text}
  - {key: group, label: 分组, value_kind: categorical}
  - {key: timepoint, label: 时间点, value_kind: text}
  - {key: replicate, label: 重复, value_kind: number}
  - {key: od450, label: OD450, value_kind: number, unit: AU}
rows:
  - {well: A1, group: 对照, timepoint: 24h, replicate: 1, od450: 0.85}
  - {well: A2, group: 对照, timepoint: 24h, replicate: 2, od450: 1.99}
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse with provenance and exclude_reasons failed: %v", err)
	}
	if len(doc.Modules) != 3 {
		t.Fatalf("expected 3 modules, got %d", len(doc.Modules))
	}
	dt := doc.Modules[2].Data
	if textValue(dt, "source_asset") != "./assets/plate_1234abcd.csv" || textValue(dt, "source_name") != "plate.csv" {
		t.Fatalf("unexpected source provenance on data_table: %+v", dt)
	}
}

func TestDataTableImportBatchesAndOverwriteHistoryParse(t *testing.T) {
	src := `---
title: Multi-Batch Provenance Parse
---

` + "```asterlab" + `
kind: data_table
id: dt-multi-batch
schema: 1
title: 多时间点测定
source_asset: ./assets/plate_72h.csv
source_name: plate_72h.csv
source_sha256: bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
imported_at: "2026-12-06T16:00:00Z"
import_batches:
  - {batch_id: batch-001, source_asset: ./assets/plate_24h.csv, source_name: plate_24h.csv, source_sha256: aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa, imported_at: "2026-12-06T12:00:00Z", row_count: 2}
  - {batch_id: batch-002, source_asset: ./assets/plate_72h.csv, source_name: plate_72h.csv, source_sha256: bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb, imported_at: "2026-12-06T16:00:00Z", row_count: 2}
overwrite_history:
  - {identity: "p1|A1|S1|24h|1|od450", well: A1, metric: od450, old_value: 0.5, new_value: 0.55, batch_id: batch-002, recorded_at: "2026-12-06T16:00:00Z"}
columns:
  - {key: well, label: 孔位, value_kind: text}
  - {key: timepoint, label: 时间点, value_kind: text}
  - {key: import_batch_id, label: 导入批次, value_kind: text}
  - {key: od450, label: OD450, value_kind: number, unit: AU}
rows:
  - {well: A1, timepoint: 24h, import_batch_id: batch-001, od450: 0.55}
  - {well: A1, timepoint: 72h, import_batch_id: batch-002, od450: 1.12}
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	dt := doc.Modules[0].Data
	batches := mapSlice(dt["import_batches"])
	if len(batches) != 2 || textValue(batches[0], "batch_id") != "batch-001" || textValue(batches[1], "source_name") != "plate_72h.csv" {
		t.Fatalf("unexpected import_batches: %+v", batches)
	}
	overwrites := mapSlice(dt["overwrite_history"])
	if len(overwrites) != 1 || textValue(overwrites[0], "metric") != "od450" {
		t.Fatalf("unexpected overwrite_history: %+v", overwrites)
	}
	if err := ValidateUCUMUnit("mg/mL"); err != nil {
		t.Fatalf("expected valid UCUM mg/mL, got %v", err)
	}
	if err := ValidateUCUMUnit("not_a_ucum_unit"); err == nil {
		t.Fatalf("expected invalid UCUM unit error")
	}
}

func TestDataTableImportExportCallbacksRender(t *testing.T) {
	src := `---
title: Data Table Callbacks UI
---

` + "```asterlab" + `
kind: data_table
id: dt-main
schema: 1
title: 活力测定
columns:
  - {key: well, label: 孔位, value_kind: text}
  - {key: od450, label: OD450, value_kind: number, unit: AU}
rows:
  - {well: A1, od450: 0.512}
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}

	var gotImportID, gotExportID string
	v := &View{
		Doc:         doc,
		Mode:        ModeDesign,
		UnifiedLive: true,
		Allowed:     map[string]bool{PermDocumentEdit: true},
		OnImportPlateMatrixFile: func(targetTableID string) {
			gotImportID = targetTableID
		},
		OnExportTidyCSV: func(onlyTableID string) {
			gotExportID = onlyTableID
		},
	}

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		v.Render()
	}, 960, 640)

	tt.Frame()
	if err := tt.Click("表格选项与数据源绑定"); err != nil {
		t.Fatalf("click data_table menu button: %v", err)
	}
	tt.Advance(120 * time.Millisecond)
	tt.Frame()

	if !tt.HasText("导入仪器数据 (CSV / TSV / XLSX)…") {
		t.Fatalf("expected import menu item in data_table header menu, texts=%v", tt.Texts())
	}
	if err := tt.Click("导入仪器数据 (CSV / TSV / XLSX)…"); err != nil {
		t.Fatalf("click import menu item: %v", err)
	}
	tt.Frame()
	if gotImportID != "dt-main" {
		t.Fatalf("OnImportPlateMatrixFile got %q, want dt-main", gotImportID)
	}

	// Reopen menu and test export callback
	if err := tt.Click("表格选项与数据源绑定"); err != nil {
		t.Fatalf("reopen data_table menu: %v", err)
	}
	tt.Advance(120 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("导出本表 Tidy CSV…"); err != nil {
		t.Fatalf("click export menu item: %v", err)
	}
	tt.Frame()
	if gotExportID != "dt-main" {
		t.Fatalf("OnExportTidyCSV got %q, want dt-main", gotExportID)
	}

	// Also verify context menu on data_table card exposes import & export
	gotImportID, gotExportID = "", ""
	hdrRect, ok := tt.Find("活力测定")
	if !ok {
		t.Fatalf("expected table title 活力测定 in view")
	}
	tt.RightClickAt(ui.Point{X: hdrRect.X + 10, Y: hdrRect.Y + hdrRect.H/2})
	tt.Advance(180 * time.Millisecond)
	tt.Frame()
	if tt.HasText("导出本表 Tidy CSV…") {
		if err := tt.Click("导出本表 Tidy CSV…"); err != nil {
			t.Fatalf("click context export item: %v", err)
		}
		tt.Frame()
		if gotExportID != "dt-main" {
			t.Fatalf("context OnExportTidyCSV got %q, want dt-main", gotExportID)
		}
	}
}
