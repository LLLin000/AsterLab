package main

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/labio"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
)

func TestDataFidelitySevenStepImportLifecycle(t *testing.T) {
	// Case A: >= 2 plates MUST NEVER silently bind first plate; explicit selection & provenance archive required.
	multiPlateSrc := `---
title: Multi-Plate Import Test
scheduled_date: 2026-12-06
stage: planned
---

` + "```asterlab" + `
kind: group_table
id: gt-multi
schema: 1
rows:
  - {id: g_ctrl, name: 对照组, role: control}
  - {id: g_trt, name: 给药组, role: treatment}
` + "```" + `

` + "```asterlab" + `
kind: plate
id: plate-a
schema: 1
title: 孔板 A
format: 96
groups:
  g_ctrl: [A1]
` + "```" + `

` + "```asterlab" + `
kind: plate
id: plate-b
schema: 1
title: 孔板 B
format: 96
groups:
  g_trt: [A1]
` + "```" + `
`
	aMulti, tabMulti := newM123TestApp(t, multiPlateSrc)
	csvBytes := []byte("Well,Group,Timepoint,Replicate,OD450\nA1,Treatment,24h,1,0.888\nB1,Treatment,24h,2,OVRFLW\n")
	sum := sha256.Sum256(csvBytes)
	wantSHA := hex.EncodeToString(sum[:])

	// importPlateMatrixBytesIntoDoc must refuse silent binding when >= 2 plates exist
	if _, err := aMulti.importPlateMatrixBytesIntoDoc(tabMulti.FilePath, csvBytes, "biotek_run1.csv"); err == nil {
		t.Fatalf("expected error when >= 2 plates exist without explicit selection")
	}

	draft, err := aMulti.preparePlateImportDraft(tabMulti.FilePath, csvBytes, "biotek_run1.csv", "", false)
	if err != nil {
		t.Fatalf("preparePlateImportDraft failed: %v", err)
	}
	if draft.SelectedPlate != "" {
		t.Fatalf("expected empty SelectedPlate when >=2 plates exist, got %q", draft.SelectedPlate)
	}
	if draft.Preview.RowCount != 2 || draft.Preview.WellCount != 2 || draft.Preview.OverflowCount != 1 {
		t.Fatalf("unexpected preview: %+v", draft.Preview)
	}
	if !draft.Preview.HasGroup || !draft.Preview.HasTimepoint || !draft.Preview.HasReplicate {
		t.Fatalf("expected metadata preview flags true: %+v", draft.Preview)
	}

	// Attempting commit without plate selection fails and retains draft
	if _, err := aMulti.commitPlateImportDraft(nil, draft); err == nil {
		t.Fatalf("expected commit without plate selection to fail")
	}
	if draft.ErrorMsg == "" {
		t.Fatalf("expected draft.ErrorMsg populated on validation failure")
	}

	// Explicit selection of 2nd plate (draft.Plates[1].ID) + invalid UCUM unit fails validation & retains draft, then valid unit retries & succeeds
	wantPlateID := draft.Plates[1].ID
	draft.SelectedPlate = wantPlateID
	draft.MetricName = "OD450"
	draft.MetricUnit = "not_a_ucum_unit"
	if _, err := aMulti.commitPlateImportDraft(nil, draft); err == nil {
		t.Fatalf("expected commit with invalid UCUM unit to fail")
	}
	if draft.ErrorMsg == "" {
		t.Fatalf("expected draft.ErrorMsg retained after validation failure")
	}

	draft.MetricUnit = "AU"
	if _, err := aMulti.commitPlateImportDraft(nil, draft); err != nil {
		t.Fatalf("retry commit failed: %v", err)
	}

	ldMulti, err := aMulti.docStore.Open(tabMulti.FilePath)
	if err != nil {
		t.Fatal(err)
	}
	var dtData map[string]any
	for _, m := range ldMulti.Parsed.Modules {
		if m.Kind == "data_table" {
			dtData = m.Data
		}
	}
	if dtData == nil {
		t.Fatalf("expected created data_table")
	}
	if stringField(dtData, "container_ref") != wantPlateID {
		t.Fatalf("expected container_ref=%s, got %q", wantPlateID, stringField(dtData, "container_ref"))
	}
	srcAsset := stringField(dtData, "source_asset")
	if !strings.HasPrefix(srcAsset, "./assets/") || !strings.HasSuffix(srcAsset, ".csv") {
		t.Fatalf("expected archived ./assets/*.csv source_asset, got %q", srcAsset)
	}
	if stringField(dtData, "source_name") != "biotek_run1.csv" || stringField(dtData, "source_sha256") != wantSHA || stringField(dtData, "imported_at") == "" {
		t.Fatalf("missing provenance fields on data_table: %+v", dtData)
	}
	archivedBytes, err := os.ReadFile(aMulti.vault.AbsPath(strings.TrimPrefix(srcAsset, "./")))
	if err != nil || string(archivedBytes) != string(csvBytes) {
		t.Fatalf("archived raw file mismatch: err=%v", err)
	}

	// Verify metadata columns (group, timepoint, replicate) were declared on data_table.columns
	colKeys := map[string]bool{}
	if cols, ok := dtData["columns"].([]any); ok {
		for _, rc := range cols {
			if cm, ok := rc.(map[string]any); ok {
				colKeys[stringField(cm, "key")] = true
			}
		}
	}
	for _, wantCol := range []string{"well", "group", "timepoint", "replicate", "od450"} {
		if !colKeys[wantCol] {
			t.Fatalf("expected declared column %q in data_table.columns, got %v", wantCol, colKeys)
		}
	}

	// Case B: 0 plates -> independent table (no container_ref)
	noPlateSrc := "---\ntitle: Independent Table\nstage: planned\n---\n\n# 独立数据\n"
	aZero, tabZero := newM123TestApp(t, noPlateSrc)
	if _, err := aZero.importPlateMatrixBytesIntoDoc(tabZero.FilePath, csvBytes, "indep.csv"); err != nil {
		t.Fatalf("0-plate import failed: %v", err)
	}
	ldZero, _ := aZero.docStore.Open(tabZero.FilePath)
	for _, m := range ldZero.Parsed.Modules {
		if m.Kind == "data_table" && stringField(m.Data, "container_ref") != "" {
			t.Fatalf("expected 0-plate import to have empty container_ref, got %q", stringField(m.Data, "container_ref"))
		}
	}

	// Case C: 1 plate + existing planned data_table -> fills existing table in LabMode & pins plan_snapshot!
	plannedSrc := `---
title: Planned Fill Test
scheduled_date: 2026-12-06
stage: planned
---

` + "```asterlab" + `
kind: group_table
id: gt-plan
schema: 1
rows:
  - {id: g_ctrl, name: 对照组, role: control}
` + "```" + `

` + "```asterlab" + `
kind: plate
id: plate-1
schema: 1
format: 96
groups:
  g_ctrl: [A1, A2]
` + "```" + `

` + "```asterlab" + `
kind: data_table
id: dt-plan
schema: 1
title: 计划读数表
container_ref: plate-1
columns:
  - {key: well, label: 孔位, value_kind: text}
  - {key: sample_id, label: 样本, value_kind: text}
  - {key: od450, label: OD450, value_kind: number, unit: AU}
rows:
  - {well: A1, sample_id: Ctrl-S1}
` + "```" + `
`
	aPlan, tabPlan := newM123TestApp(t, plannedSrc)
	// Switch tab to ModeLab to verify ADR-0003 boundary + plan_snapshot pinning
	aPlan.shell.ActiveTab().Mode = shell.ModeLab

	// Creating a new table in ModeLab must be blocked by ModeLab boundary
	badCreateDraft, err := aPlan.preparePlateImportDraft(tabPlan.FilePath, csvBytes, "run_lab.csv", "", true)
	if err != nil {
		t.Fatal(err)
	}
	badCreateDraft.TargetMode = plateImportModeCreate
	if _, err := aPlan.commitPlateImportDraft(nil, badCreateDraft); err == nil {
		t.Fatalf("expected creating new data_table in ModeLab to be blocked")
	}

	// Filling existing planned data_table in ModeLab pins plan_snapshot, promotes stage, preserves sample_id & adds metadata cols
	fillDraft, err := aPlan.preparePlateImportDraft(tabPlan.FilePath, csvBytes, "run_lab.csv", "", true)
	if err != nil {
		t.Fatal(err)
	}
	if fillDraft.TargetMode != plateImportModeFill || fillDraft.TargetTableID != fillDraft.ExistingTables[0].ID || fillDraft.SelectedPlate != fillDraft.Plates[0].ID {
		t.Fatalf("unexpected default fill draft: mode=%s table=%s plate=%s", fillDraft.TargetMode, fillDraft.TargetTableID, fillDraft.SelectedPlate)
	}
	if _, err := aPlan.commitPlateImportDraft(nil, fillDraft); err != nil {
		t.Fatalf("fill existing planned table in ModeLab failed: %v", err)
	}
	ldPlan, _ := aPlan.docStore.Open(tabPlan.FilePath)
	fmPlan, _, _ := asterdoc.ScanFrontmatter(ldPlan.Source)
	if fmPlan.PlanSnapshot == "" || fmPlan.Stage != "in_progress" {
		t.Fatalf("expected plan_snapshot pinned and stage=in_progress after LabMode fill, got %+v", fmPlan)
	}
	dtCount := 0
	var filledDT map[string]any
	for _, m := range ldPlan.Parsed.Modules {
		if m.Kind == "data_table" {
			dtCount++
			filledDT = m.Data
		}
	}
	if dtCount != 1 {
		t.Fatalf("expected existing planned table to be filled in-place (count=1), got %d", dtCount)
	}
	rows, _ := filledDT["rows"].([]any)
	if len(rows) != 2 {
		t.Fatalf("expected 2 merged rows (A1 filled + B1 appended), got %d", len(rows))
	}
	r0 := rows[0].(map[string]any)
	if stringField(r0, "well") != "A1" || stringField(r0, "sample_id") != "Ctrl-S1" || stringField(r0, "group") != "Treatment" {
		t.Fatalf("planned row A1 lost metadata or failed merge: %+v", r0)
	}
	if v, ok := asFloat(r0["od450"]); !ok || v != 0.888 {
		t.Fatalf("planned row A1 missing filled od450=0.888: %+v", r0)
	}
}

func TestTidyObservationsMultiMetricNoFallbackAndExcludedPreservation(t *testing.T) {
	src := `---
title: Multi-Metric Fidelity Experiment
scheduled_date: 2026-12-06
stage: in_progress
---

` + "```asterlab" + `
kind: group_table
id: gt-1
schema: 1
rows:
  - {id: g_ctrl, name: 对照组, role: control}
  - {id: g_trt, name: 处理组, role: treatment}
  - {id: g_blk, name: 空白组, role: blank}
` + "```" + `

` + "```asterlab" + `
kind: plate
id: plate-1
schema: 1
format: 96
timepoint: 24h
groups:
  g_ctrl: [A1, A2]
  g_trt: [B1, B2]
  g_blk: [H1]
samples:
  A1: Mouse-1
  A2: Mouse-1
  B1: Mouse-2
  B2: Mouse-2
replicates:
  A1: 1
  A2: 2
  B1: 1
  B2: 2
roles:
  H1: blank
excluded_wells: [B2]
exclude_reasons:
  B2: 气泡干扰
` + "```" + `

` + "```asterlab" + `
kind: plate
id: plate-2
schema: 1
format: 96
groups:
  g_trt: [A1]
samples:
  A1: Mouse-3
` + "```" + `

` + "```asterlab" + `
kind: data_table
id: dt-1
schema: 1
title: 双波长吸光度
container_ref: plate-1
columns:
  - {key: well, label: 孔位, value_kind: text}
  - {key: od450, label: OD450, value_kind: number, unit: AU}
  - {key: od600, label: OD600, value_kind: number, unit: AU}
  - {key: corr_od, label: 校正OD, value_kind: formula, formula: "od450 - od600", unit: AU}
rows:
  - {well: A1, od450: 0.85, od600: 0.05}
  - {well: A2, od450: 0}
  - {well: B1, od450: OVRFLW, od600: 0.06}
  - {well: B2, od450: 1.99, od600: 0.05}
` + "```" + `

` + "```asterlab" + `
kind: data_table
id: dt-indep
schema: 1
title: 独立蛋白定量表
columns:
  - {key: well, label: 孔位, value_kind: text}
  - {key: sample_id, label: 样本, value_kind: text}
  - {key: conc, label: 蛋白浓度, value_kind: number, unit: ug/mL}
rows:
  - {well: A1, sample_id: Indep-S1, group: 独立组, conc: 42.5}
` + "```" + `

` + "```asterlab" + `
kind: step
id: step-2
schema: 1
title: 第二孔板测定
blocks:
  - kind: data_table
    id: dt-plate2
    schema: 1
    title: 孔板2读数
    container_ref: plate-2
    columns:
      - {key: well, label: 孔位, value_kind: text}
      - {key: od450, label: OD450, value_kind: number, unit: AU}
    rows:
      - {well: A1, od450: 0.66}
` + "```" + `
`
	doc, err := asterdoc.Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// 1. All-table export
	allObs := buildTidyObservationsFromDoc(doc, "Exp1", "")
	// dt-1: 4 rows * 3 metrics = 12; dt-indep: 1 * 1 = 1; dt-plate2: 1 * 1 = 1 => 14 obs
	if len(allObs) != 14 {
		t.Fatalf("expected 14 total observations across 3 tables & all numeric/formula cols, got %d", len(allObs))
	}

	// Index helper for assertions
	findObs := func(tableID, well, metric string) (labio.TidyObservation, bool) {
		for _, o := range allObs {
			if o.TableID == tableID && o.Well == well && o.Metric == metric {
				return o, true
			}
		}
		return labio.TidyObservation{}, false
	}

	// Check multi-metric + derived formula on A1
	if o, ok := findObs("dt-1", "A1", "OD450"); !ok || o.Value != 0.85 || o.ValueStatus != "ok" || o.DataKind != "raw" || o.PlateID != "plate-1" || o.Unit != "AU" {
		t.Fatalf("dt-1 A1 OD450 mismatch: %+v (ok=%v)", o, ok)
	}
	if o, ok := findObs("dt-1", "A1", "OD600"); !ok || o.Value != 0.05 || o.ValueStatus != "ok" || o.DataKind != "raw" {
		t.Fatalf("dt-1 A1 OD600 mismatch: %+v (ok=%v)", o, ok)
	}
	if o, ok := findObs("dt-1", "A1", "校正OD"); !ok || o.Value < 0.799 || o.Value > 0.801 || o.DataKind != "derived" {
		t.Fatalf("dt-1 A1 校正OD derived mismatch: %+v (ok=%v)", o, ok)
	}

	// Check zero vs missing vs overflow
	if o, ok := findObs("dt-1", "A2", "OD450"); !ok || o.ValueStatus != "zero" || o.Missing || o.Value != 0 || o.BioReplicate != 1 || o.TechReplicate != 2 {
		t.Fatalf("dt-1 A2 zero/replicates mismatch: %+v (ok=%v)", o, ok)
	}
	if o, ok := findObs("dt-1", "A2", "OD600"); !ok || o.ValueStatus != "missing" || !o.Missing {
		t.Fatalf("dt-1 A2 OD600 missing mismatch: %+v (ok=%v)", o, ok)
	}
	if o, ok := findObs("dt-1", "B1", "OD450"); !ok || o.ValueStatus != "overflow" || !o.Missing || o.RawValue != "OVRFLW" {
		t.Fatalf("dt-1 B1 OD450 overflow mismatch: %+v (ok=%v)", o, ok)
	}

	// Check excluded well B2 is NEVER deleted and preserves raw reading + role + ExcludeReason
	if o, ok := findObs("dt-1", "B2", "OD450"); !ok || !o.Excluded || o.ExcludeReason != "气泡干扰" || o.Value != 1.99 || o.Role != "treatment" || o.Group != "处理组" {
		t.Fatalf("dt-1 B2 excluded well mismatch: %+v (ok=%v)", o, ok)
	}

	// Check independent table dt-indep NEVER silently falls back to plate-1!
	if o, ok := findObs("dt-indep", "A1", "蛋白浓度"); !ok || o.PlateID != "" || o.Group != "独立组" || o.SampleID != "Indep-S1" {
		t.Fatalf("dt-indep leaked plate-1 metadata: %+v (ok=%v)", o, ok)
	}

	// Check dt-plate2 binds plate-2 (Mouse-3), NOT plate-1 (Mouse-1)
	if o, ok := findObs("dt-plate2", "A1", "OD450"); !ok || o.PlateID != "plate-2" || o.SampleID != "Mouse-3" || o.Group != "处理组" {
		t.Fatalf("dt-plate2 binding mismatch: %+v (ok=%v)", o, ok)
	}

	// 2. Single-table scope export (`onlyTableID != ""`)
	onlyDT1 := buildTidyObservationsFromDoc(doc, "Exp1", "dt-1")
	if len(onlyDT1) != 12 {
		t.Fatalf("expected 12 rows for single-table dt-1 export, got %d", len(onlyDT1))
	}
	for _, o := range onlyDT1 {
		if o.TableID != "dt-1" {
			t.Fatalf("single-table filter leaked table %q", o.TableID)
		}
	}

	// 3. Verify exportDocumentTidyCSV separates single-table vs all-table output files
	a, tab := newM123TestApp(t, src)
	saved := map[string][]byte{}
	a.saveExportFileFn = func(defaultName, title string, data []byte) (string, error) {
		p := filepath.Join(t.TempDir(), defaultName)
		_ = os.WriteFile(p, data, 0o644)
		saved[defaultName] = data
		return p, nil
	}
	ld, _ := a.docStore.Open(tab.FilePath)
	indepTableID := ""
	for _, m := range ld.Parsed.Modules {
		if m.Kind == "data_table" && stringField(m.Data, "title") == "独立蛋白定量表" {
			indepTableID = m.ID
			break
		}
	}
	if indepTableID == "" {
		t.Fatalf("could not find 独立蛋白定量表 in instantiated doc")
	}
	if err := a.exportDocumentTidyCSV(nil, tab.FilePath, ld.Parsed, indepTableID); err != nil {
		t.Fatal(err)
	}
	if err := a.exportDocumentTidyCSV(nil, tab.FilePath, ld.Parsed, ""); err != nil {
		t.Fatal(err)
	}
	var singleCSV, allCSV []byte
	for k, v := range saved {
		if strings.Contains(k, indepTableID) {
			singleCSV = v
		} else {
			allCSV = v
		}
	}
	singleRecs, _ := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(singleCSV), "\xef\xbb\xbf"))).ReadAll()
	allRecs, _ := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(allCSV), "\xef\xbb\xbf"))).ReadAll()
	if len(singleRecs) != 2 || len(allRecs) != 15 {
		t.Fatalf("expected singleCSV=2 rows and allCSV=15 rows, got single=%d all=%d", len(singleRecs), len(allRecs))
	}

	// 4. Verify Review mode renders "导出报告 ▾" button cleanly
	tab.Mode = shell.ModeReview
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(theme.LightTheme())
		a.renderVaultTabContent(c, a.shell.ActivePane(), tab)
	}, 1100, 760)
	tt.Frame()
	if !tt.HasText("导出报告 ▾") {
		t.Fatalf("expected Review mode to render '导出报告 ▾' button, got texts=%v", tt.Texts())
	}
}

func TestDataFidelityImportDialogUI(t *testing.T) {
	multiSrc := `---
title: UI Import Dialog Test
scheduled_date: 2026-12-06
stage: planned
---

` + "```asterlab" + `
kind: group_table
id: gt-ui
schema: 1
rows:
  - {id: g_ctrl, name: 对照组, role: control}
` + "```" + `

` + "```asterlab" + `
kind: plate
id: pl-a
schema: 1
title: 孔板 A
format: 96
groups:
  g_ctrl: [A1]
` + "```" + `

` + "```asterlab" + `
kind: plate
id: pl-b
schema: 1
title: 孔板 B
format: 96
groups:
  g_ctrl: [A1]
` + "```" + `
`
	a, tab := newM123TestApp(t, multiSrc)
	csvBytes := []byte("Well,Group,Timepoint,Replicate,OD450\nA1,对照组,24h,1,0.45\n")
	draft, err := a.preparePlateImportDraft(tab.FilePath, csvBytes, "ui_plate.csv", "", false)
	if err != nil {
		t.Fatal(err)
	}
	draft.Open = true
	a.setPlateImportDraft(draft)

	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(theme.LightTheme())
		a.renderVaultTabContent(c, a.shell.ActivePane(), tab)
	}, 1100, 820)
	tt.Frame()

	if !tt.HasText("导入仪器数据并归档溯源") || !tt.HasText("请选择目标孔板（必选）") {
		t.Fatalf("expected 7-step import dialog with multi-plate prompt, got texts=%v", tt.Texts())
	}
	if err := tt.Click("确认导入"); err != nil {
		t.Fatalf("click confirm without plate: %v", err)
	}
	tt.Frame()
	if cur := a.currentPlateImportDraft(); cur == nil || !cur.Open || cur.ErrorMsg == "" {
		t.Fatalf("expected draft retained open with error on missing plate selection, got %+v", cur)
	}
	if !tt.HasText("重试导入") {
		t.Fatalf("expected '重试导入' button after failed commit, got texts=%v", tt.Texts())
	}

	// Select 2nd plate and retry
	draft.SelectedPlate = draft.Plates[1].ID
	if err := tt.Click("重试导入"); err != nil {
		t.Fatalf("click retry import: %v", err)
	}
	tt.Frame()
	if cur := a.currentPlateImportDraft(); cur != nil {
		t.Fatalf("expected draft cleared after successful retry, got %+v", cur)
	}
}
