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

	// Explicit selection of 2nd plate (draft.Plates[1].ID) + SciGraph conflict check + invalid UCUM unit fails validation & retains draft, then valid unit retries & succeeds
	wantPlateID := draft.Plates[1].ID
	draft.SelectedPlate = wantPlateID
	draft.ColumnMappings[0].TargetLabel = "OD450"
	draft.ColumnMappings[0].Unit = "not_a_ucum_unit"
	if _, err := aMulti.commitPlateImportDraft(nil, draft); err == nil {
		t.Fatalf("expected commit with invalid UCUM unit to fail")
	}
	if draft.ErrorMsg == "" {
		t.Fatalf("expected draft.ErrorMsg retained after validation failure")
	}

	// Valid UCUM unit still requires resolving SciGraph conflict (plate-b A1=给药组 vs CSV A1=Treatment)
	draft.ColumnMappings[0].Unit = "AU"
	if _, err := aMulti.commitPlateImportDraft(nil, draft); err == nil {
		t.Fatalf("expected commit with unresolved SciGraph group conflict to fail")
	}
	draft.ConflictResolution = "use_imported"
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

	// Filling existing planned data_table in ModeLab requires conflict resolution (plate-1 A1=对照组 vs CSV A1=Treatment),
	// pins plan_snapshot, promotes stage, preserves sample_id & NEVER emits Group: Treatment, Role: control!
	fillDraft, err := aPlan.preparePlateImportDraft(tabPlan.FilePath, csvBytes, "run_lab.csv", "", true)
	if err != nil {
		t.Fatal(err)
	}
	if fillDraft.TargetMode != plateImportModeFill || fillDraft.TargetTableID != fillDraft.ExistingTables[0].ID || fillDraft.SelectedPlate != fillDraft.Plates[0].ID {
		t.Fatalf("unexpected default fill draft: mode=%s table=%s plate=%s", fillDraft.TargetMode, fillDraft.TargetTableID, fillDraft.SelectedPlate)
	}
	if len(fillDraft.Conflicts) == 0 {
		t.Fatalf("expected SciGraph conflict detected on A1 (对照组 vs Treatment)")
	}
	if _, err := aPlan.commitPlateImportDraft(nil, fillDraft); err == nil {
		t.Fatalf("expected commit without ConflictResolution to fail")
	}
	fillDraft.ConflictResolution = "use_plan"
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
	if stringField(r0, "well") != "A1" || stringField(r0, "sample_id") != "Ctrl-S1" || stringField(r0, "group") != "对照组" || stringField(r0, "role") != "control" {
		t.Fatalf("planned row A1 lost metadata or failed use_plan merge: %+v", r0)
	}
	if v, ok := asFloat(r0["od450"]); !ok || v != 0.888 {
		t.Fatalf("planned row A1 missing filled od450=0.888: %+v", r0)
	}
	// Verify TidyObservations NEVER emits Group: Treatment, Role: control
	planObs := buildTidyObservationsFromDoc(ldPlan.Parsed, "Planned Fill Test", "")
	for _, o := range planObs {
		if strings.EqualFold(o.Group, "Treatment") && strings.EqualFold(o.Role, "control") {
			t.Fatalf("forbidden Group: Treatment, Role: control emitted: %+v", o)
		}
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

	// Check zero vs missing vs overflow + anti-pseudoreplication (no experimental_unit / independent_n -> BioReplicate stays 0)
	if o, ok := findObs("dt-1", "A2", "OD450"); !ok || o.ValueStatus != "zero" || o.Missing || o.Value != 0 || o.BioReplicate != 0 || o.TechReplicate != 2 || o.ReplicateKind != "technical" {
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
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		a.renderVaultTabContent(a.shell.ActivePane(), tab)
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

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		a.renderVaultTabContent(a.shell.ActivePane(), tab)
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

func TestP001MeasurementIdentityBlankFillOverwriteHistoryDuplicateAndOptimisticLock(t *testing.T) {
	src := `---
title: P0-01 Measurement Identity
scheduled_date: 2026-12-06
stage: planned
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
id: plate-1
schema: 1
format: 96
groups:
  g_ctrl: [A1, A2]
samples:
  A1: S1
  A2: S2
` + "```" + `

` + "```asterlab" + `
kind: data_table
id: dt-main
schema: 1
title: 孔板读数
container_ref: plate-1
columns:
  - {key: well, label: 孔位, value_kind: text}
  - {key: sample_id, label: 样本, value_kind: text}
  - {key: timepoint, label: 时间点, value_kind: text}
  - {key: replicate, label: 重复, value_kind: number}
  - {key: od450, label: OD450, value_kind: number, unit: AU}
  - {key: od600, label: OD600, value_kind: number, unit: AU}
rows:
  - {well: A1, sample_id: S1, timepoint: 24h, replicate: 1, od450: 0.50}
` + "```" + `
`
	a, tab := newM123TestApp(t, src)
	ld0, err := a.docStore.Open(tab.FilePath)
	if err != nil {
		t.Fatal(err)
	}
	if ld0.Parsed == nil {
		t.Fatalf("ld0.Parsed is nil, ParseErr=%v\nSource:\n%s", ld0.ParseErr, ld0.Source)
	}
	dtID := ""
	for _, m := range ld0.Parsed.Modules {
		if m.Kind == "data_table" {
			dtID = m.ID
			break
		}
	}
	if dtID == "" {
		t.Fatal("missing instantiated data_table")
	}

	// 1. Fill blank metric cell (od600) on exact composite identity without touching od450
	csvOD600 := []byte("Well,Sample_ID,Timepoint,Replicate,OD600\nA1,S1,24h,1,0.04\n")
	d1, err := a.preparePlateImportDraft(tab.FilePath, csvOD600, "od600_24h.csv", dtID, false)
	if err != nil {
		t.Fatal(err)
	}
	if d1.FillBlankCount != 1 || len(d1.OverwriteConflicts) != 0 {
		t.Fatalf("expected FillBlankCount=1 and 0 overwrite conflicts, got fill=%d conflicts=%+v", d1.FillBlankCount, d1.OverwriteConflicts)
	}
	if _, err := a.commitPlateImportDraft(nil, d1); err != nil {
		t.Fatalf("blank-cell fill failed: %v", err)
	}

	// 2. Duplicate re-import (same SHA-256) MUST be rejected unless AllowDuplicateImport
	dDup, err := a.preparePlateImportDraft(tab.FilePath, csvOD600, "od600_24h.csv", dtID, false)
	if err != nil {
		t.Fatal(err)
	}
	if dDup.DuplicateBatchID == "" {
		t.Fatalf("expected DuplicateBatchID populated for duplicate SHA-256")
	}
	if _, err := a.commitPlateImportDraft(nil, dDup); err == nil {
		t.Fatalf("expected duplicate re-import to be rejected without confirmation")
	}

	// 3. Overwrite existing non-empty reading MUST fail without AllowOverwriteExisting, then succeed with AllowOverwriteExisting & record overwrite_history
	csvCorrection := []byte("Well,Sample_ID,Timepoint,Replicate,OD450\nA1,S1,24h,1,0.62\n")
	dOv, err := a.preparePlateImportDraft(tab.FilePath, csvCorrection, "od450_corrected.csv", dtID, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(dOv.OverwriteConflicts) != 1 {
		t.Fatalf("expected 1 overwrite conflict, got %+v", dOv.OverwriteConflicts)
	}
	if _, err := a.commitPlateImportDraft(nil, dOv); err == nil {
		t.Fatalf("expected overwrite without AllowOverwriteExisting to fail")
	}
	dOv.AllowOverwriteExisting = true
	if _, err := a.commitPlateImportDraft(nil, dOv); err != nil {
		t.Fatalf("explicit confirmed overwrite failed: %v", err)
	}
	ldAfterOv, _ := a.docStore.Open(tab.FilePath)
	var dtAfterOv map[string]any
	for _, m := range ldAfterOv.Parsed.Modules {
		if m.Kind == "data_table" {
			dtAfterOv = m.Data
		}
	}
	owHist, _ := dtAfterOv["overwrite_history"].([]any)
	if len(owHist) != 1 {
		t.Fatalf("expected 1 entry in overwrite_history, got %+v", dtAfterOv["overwrite_history"])
	}
	ow0 := owHist[0].(map[string]any)
	if stringField(ow0, "metric") != "od450" || fmtFloat(ow0["old_value"]) != "0.5" || fmtFloat(ow0["new_value"]) != "0.62" {
		t.Fatalf("unexpected overwrite_history entry: %+v", ow0)
	}

	// 4. Appending new timepoint (48h) and re-measurement (replicate 2) append cleanly
	csvNextTP := []byte("Well,Sample_ID,Timepoint,Replicate,OD450\nA1,S1,48h,1,0.91\nA1,S1,24h,2,0.64\n")
	dAppend, err := a.preparePlateImportDraft(tab.FilePath, csvNextTP, "od450_48h_rep2.csv", dtID, false)
	if err != nil {
		t.Fatal(err)
	}
	if dAppend.AppendedTimepointCount != 1 || dAppend.RemeasurementCount != 1 {
		t.Fatalf("expected AppendedTimepointCount=1 and RemeasurementCount=1, got tp=%d remeas=%d", dAppend.AppendedTimepointCount, dAppend.RemeasurementCount)
	}

	// 5. Optimistic concurrency check: mutate document after preview -> commit must reject & retain draft
	ldCur, _ := a.docStore.Open(tab.FilePath)
	if err := ldCur.ApplyEdit(ldCur.Source + "\n<!-- concurrent edit -->\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.commitPlateImportDraft(nil, dAppend); err == nil {
		t.Fatalf("expected concurrent modification to reject commit")
	}
	if !dAppend.DocChangedConcurrently || dAppend.ErrorMsg == "" {
		t.Fatalf("expected DocChangedConcurrently=true and ErrorMsg set, got %+v", dAppend)
	}
}

func fmtFloat(v any) string {
	if f, ok := asFloat(v); ok {
		return strings.TrimRight(strings.TrimRight(asterdoc.FormatSciStat(f), "0"), ".")
	}
	return ""
}

func TestP002PerColumnMappingAndNoSilentFirstNumericColumn(t *testing.T) {
	// 1. Multi-metric CSV with independent UCUM units in headers
	multiCSV := []byte("Well,Group,Timepoint,OD450 [AU],Protein [mg/mL],LDH [U/mL]\nA1,Ctrl,24h,0.45,1.8,52.0\n")
	a, tab := newM123TestApp(t, "---\ntitle: Multi Metric Import\nstage: planned\n---\n\n# 多指标\n")
	draft, err := a.preparePlateImportDraft(tab.FilePath, multiCSV, "multimetric.csv", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(draft.ColumnMappings) != 3 {
		t.Fatalf("expected 3 ColumnMappings, got %+v", draft.ColumnMappings)
	}
	if draft.ColumnMappings[0].TargetKey != "od450" || draft.ColumnMappings[0].Unit != "AU" ||
		draft.ColumnMappings[1].TargetKey != "protein" || draft.ColumnMappings[1].Unit != "mg/mL" ||
		draft.ColumnMappings[2].TargetKey != "ldh" || draft.ColumnMappings[2].Unit != "U/mL" {
		t.Fatalf("unexpected auto-parsed ColumnMappings: %+v", draft.ColumnMappings)
	}
	if _, err := a.commitPlateImportDraft(nil, draft); err != nil {
		t.Fatal(err)
	}
	ld, _ := a.docStore.Open(tab.FilePath)
	var dt map[string]any
	for _, m := range ld.Parsed.Modules {
		if m.Kind == "data_table" {
			dt = m.Data
		}
	}
	unitByKey := map[string]string{}
	for _, rc := range dt["columns"].([]any) {
		cm := rc.(map[string]any)
		unitByKey[stringField(cm, "key")] = stringField(cm, "unit")
	}
	if unitByKey["od450"] != "AU" || unitByKey["protein"] != "mg/mL" || unitByKey["ldh"] != "U/mL" {
		t.Fatalf("per-column units not preserved: %+v", unitByKey)
	}

	// 2. Single-metric matrix import into existing table with 2+ numeric columns MUST NOT silently pick first numeric column
	multiColTableSrc := `---
title: Multi-Col Target Guard
stage: planned
---

` + "```asterlab" + `
kind: data_table
id: dt-two
schema: 1
title: 双指标表
columns:
  - {key: well, label: 孔位, value_kind: text}
  - {key: od450, label: OD450, value_kind: number, unit: AU}
  - {key: protein, label: Protein, value_kind: number, unit: mg/mL}
rows:
  - {well: A1, od450: 0.45}
` + "```" + `
`
	a2, tab2 := newM123TestApp(t, multiColTableSrc)
	ld2, _ := a2.docStore.Open(tab2.FilePath)
	dt2ID := ""
	for _, m := range ld2.Parsed.Modules {
		if m.Kind == "data_table" {
			dt2ID = m.ID
			break
		}
	}
	matrixCSV := []byte(",1,2\nA,1.10,1.20\nB,2.10,2.20\n")
	d2, err := a2.preparePlateImportDraft(tab2.FilePath, matrixCSV, "protein_matrix.csv", dt2ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if d2.ColumnMappings[0].TargetKey != "" {
		t.Fatalf("expected empty TargetKey when target table has >=2 numeric columns, got %q", d2.ColumnMappings[0].TargetKey)
	}
	if _, err := a2.commitPlateImportDraft(nil, d2); err == nil {
		t.Fatalf("expected commit without explicit target column selection to fail")
	}
	// Render dialog UI and verify per-column mapping controls appear
	d2.Open = true
	a2.setPlateImportDraft(d2)
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		a2.renderVaultTabContent(a2.shell.ActivePane(), tab2)
	}, 1100, 860)
	tt.Frame()
	if !tt.HasText("逐列指标与单位映射 (UCUM)") || !tt.HasText("请选择目标列") {
		t.Fatalf("expected per-column mapping controls in dialog, texts=%v", tt.Texts())
	}

	// Explicit selection of second column (protein) succeeds without touching od450
	d2.ColumnMappings[0].TargetKey = "protein"
	d2.ColumnMappings[0].TargetLabel = "Protein"
	d2.ColumnMappings[0].Unit = "mg/mL"
	if _, err := a2.commitPlateImportDraft(nil, d2); err != nil {
		t.Fatalf("explicit selection of protein column failed: %v", err)
	}
}

func TestP003SciGraphConflictDetectionAndResolution(t *testing.T) {
	src := `---
title: SciGraph Conflict Test
scheduled_date: 2026-12-06
stage: planned
---

` + "```asterlab" + `
kind: group_table
id: gt-1
schema: 1
rows:
  - {id: g_ctrl, name: Control, role: control}
  - {id: g_trt, name: Treatment, role: treatment}
` + "```" + `

` + "```asterlab" + `
kind: plate
id: plate-1
schema: 1
format: 96
timepoint: 24h
groups:
  g_ctrl: [A1]
samples:
  A1: Ctrl-Mouse-1
replicates:
  A1: 1
` + "```" + `
`
	conflictCSV := []byte("Well,Sample_ID,Group,Role,Timepoint,Tech_Replicate,OD450\nA1,Trt-Mouse-9,Treatment,treatment,48h,2,0.95\n")

	// 1. Unresolved conflicts MUST block commit; use_plan preserves Control/control
	a1, tab1 := newM123TestApp(t, src)
	d1, err := a1.preparePlateImportDraft(tab1.FilePath, conflictCSV, "conflict.csv", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(d1.Conflicts) < 5 {
		t.Fatalf("expected conflicts across group, sample_id, timepoint, replicate, role; got %+v", d1.Conflicts)
	}
	if _, err := a1.commitPlateImportDraft(nil, d1); err == nil {
		t.Fatalf("expected unresolved metadata conflicts to block commit")
	}
	d1.ConflictResolution = "use_plan"
	if _, err := a1.commitPlateImportDraft(nil, d1); err != nil {
		t.Fatalf("use_plan commit failed: %v", err)
	}
	ld1, _ := a1.docStore.Open(tab1.FilePath)
	obs1 := buildTidyObservationsFromDoc(ld1.Parsed, "ConflictTest", "")
	if len(obs1) != 1 || obs1[0].Group != "Control" || obs1[0].Role != "control" || obs1[0].SampleID != "Ctrl-Mouse-1" || obs1[0].Timepoint != "24h" {
		t.Fatalf("use_plan did not preserve planned metadata: %+v", obs1)
	}

	// 2. use_imported MUST update role to treatment and NEVER emit Group: Treatment, Role: control!
	a2, tab2 := newM123TestApp(t, src)
	d2, err := a2.preparePlateImportDraft(tab2.FilePath, conflictCSV, "conflict.csv", "", false)
	if err != nil {
		t.Fatal(err)
	}
	d2.ConflictResolution = "use_imported"
	if _, err := a2.commitPlateImportDraft(nil, d2); err != nil {
		t.Fatalf("use_imported commit failed: %v", err)
	}
	ld2, _ := a2.docStore.Open(tab2.FilePath)
	obs2 := buildTidyObservationsFromDoc(ld2.Parsed, "ConflictTest", "")
	if len(obs2) != 1 || obs2[0].Group != "Treatment" || obs2[0].Role != "treatment" {
		t.Fatalf("expected Group=Treatment, Role=treatment on use_imported, got %+v", obs2)
	}
	for _, o := range obs2 {
		if strings.EqualFold(o.Group, "Treatment") && strings.EqualFold(o.Role, "control") {
			t.Fatalf("forbidden Group: Treatment, Role: control emitted: %+v", o)
		}
	}
}

func TestP004AntiPseudoreplication(t *testing.T) {
	// Case 1: Distinct SampleIDs without explicit bio_replicate OR verified SciGraph experimental_unit+independent_n -> BioReplicate MUST be 0
	unverifiedSrc := `---
title: Unverified BioRep Test
stage: in_progress
---

` + "```asterlab" + `
kind: group_table
id: gt-1
schema: 1
rows:
  - {id: g_ctrl, name: Control, role: control}
` + "```" + `

` + "```asterlab" + `
kind: plate
id: plate-1
schema: 1
format: 96
groups:
  g_ctrl: [A1, A2]
samples:
  A1: Aliquot-A
  A2: Aliquot-B
replicates:
  A1: 1
  A2: 2
` + "```" + `

` + "```asterlab" + `
kind: data_table
id: dt-1
schema: 1
container_ref: plate-1
columns:
  - {key: well, label: 孔位, value_kind: text}
  - {key: od450, label: OD450, value_kind: number, unit: AU}
rows:
  - {well: A1, od450: 0.45}
  - {well: A2, od450: 0.48}
` + "```" + `

` + "```asterlab" + `
kind: data_table
id: dt-indep
schema: 1
columns:
  - {key: well, label: 孔位, value_kind: text}
  - {key: sample_id, label: 样本, value_kind: text}
  - {key: od450, label: OD450, value_kind: number, unit: AU}
rows:
  - {well: A1, sample_id: Sub-1, group: Control, od450: 0.51}
  - {well: A2, sample_id: Sub-2, group: Control, od450: 0.52}
` + "```" + `
`
	doc1, err := asterdoc.Parse(unverifiedSrc)
	if err != nil {
		t.Fatal(err)
	}
	obs1 := buildTidyObservationsFromDoc(doc1, "Unverified", "")
	for _, o := range obs1 {
		if o.BioReplicate != 0 {
			t.Fatalf("anti-pseudoreplication violated: BioReplicate=%d should be 0 when not declared/verified: %+v", o.BioReplicate, o)
		}
		if o.TableID == "dt-1" && (o.TechReplicate == 0 || o.ReplicateKind != "technical") {
			t.Fatalf("expected technical replicate classification on dt-1, got %+v", o)
		}
	}
	csv1, err := labio.ExportTidyCSV(obs1)
	if err != nil {
		t.Fatal(err)
	}
	recs1, err := csv.NewReader(strings.NewReader(string(csv1))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	hdr1 := map[string]int{}
	for i, h := range recs1[0] {
		hdr1[h] = i
	}
	for _, r := range recs1[1:] {
		if r[hdr1["bio_replicate"]] != "" {
			t.Fatalf("expected empty bio_replicate in Tidy CSV when unverified, got row=%v", r)
		}
	}

	// Case 2: Verified SciGraph experimental_unit + independent_n matching distinct biological units, OR explicit row bio_replicate -> BioReplicate populated
	verifiedSrc := `---
title: Verified BioRep Test
stage: in_progress
---

` + "```asterlab" + `
kind: experiment
id: exp-1
schema: 1
title: 动物分组验证
experimental_unit: mouse
` + "```" + `

` + "```asterlab" + `
kind: group_table
id: gt-1
schema: 1
rows:
  - {id: g_ctrl, name: Control, role: control, independent_n: 2}
` + "```" + `

` + "```asterlab" + `
kind: plate
id: plate-1
schema: 1
format: 96
groups:
  g_ctrl: [A1, A2, A3, A4]
samples:
  A1: Mouse-1
  A2: Mouse-1
  A3: Mouse-2
  A4: Mouse-2
replicates:
  A1: 1
  A2: 2
  A3: 1
  A4: 2
` + "```" + `

` + "```asterlab" + `
kind: data_table
id: dt-1
schema: 1
container_ref: plate-1
columns:
  - {key: well, label: 孔位, value_kind: text}
  - {key: od450, label: OD450, value_kind: number, unit: AU}
rows:
  - {well: A1, od450: 0.45}
  - {well: A3, od450: 0.49}
` + "```" + `
`
	doc2, err := asterdoc.Parse(verifiedSrc)
	if err != nil {
		t.Fatal(err)
	}
	obs2 := buildTidyObservationsFromDoc(doc2, "Verified", "")
	if len(obs2) != 2 || obs2[0].BioReplicate != 1 || obs2[1].BioReplicate != 2 || obs2[0].ReplicateKind != "biological_and_technical" {
		t.Fatalf("expected verified SciGraph BioReplicate 1 & 2, got %+v", obs2)
	}
}

func TestP005MultiBatchProvenancePreservation(t *testing.T) {
	src := `---
title: Multi-Batch Provenance Test
scheduled_date: 2026-12-06
stage: planned
---

` + "```asterlab" + `
kind: data_table
id: dt-ts
schema: 1
title: 时序酶标仪测定
columns:
  - {key: well, label: 孔位, value_kind: text}
  - {key: timepoint, label: 时间点, value_kind: text}
  - {key: od450, label: OD450, value_kind: number, unit: AU}
rows: []
` + "```" + `
`
	a, tab := newM123TestApp(t, src)
	ld0, err := a.docStore.Open(tab.FilePath)
	if err != nil {
		t.Fatal(err)
	}
	if ld0.Parsed == nil {
		t.Fatalf("ld0.Parsed is nil, ParseErr=%v\nSource:\n%s", ld0.ParseErr, ld0.Source)
	}
	dtTSID := ""
	for _, m := range ld0.Parsed.Modules {
		if m.Kind == "data_table" {
			dtTSID = m.ID
			break
		}
	}
	files := []struct {
		name string
		csv  string
		tp   string
	}{
		{"run_24h.csv", "Well,Timepoint,OD450\nA1,24h,0.40\n", "24h"},
		{"run_48h.csv", "Well,Timepoint,OD450\nA1,48h,0.75\n", "48h"},
		{"run_72h.csv", "Well,Timepoint,OD450\nA1,72h,1.10\n", "72h"},
	}
	for _, f := range files {
		d, err := a.preparePlateImportDraft(tab.FilePath, []byte(f.csv), f.name, dtTSID, false)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := a.commitPlateImportDraft(nil, d); err != nil {
			t.Fatalf("batch %s commit failed: %v", f.name, err)
		}
	}
	ld, _ := a.docStore.Open(tab.FilePath)
	var dt map[string]any
	for _, m := range ld.Parsed.Modules {
		if m.Kind == "data_table" {
			dt = m.Data
		}
	}
	batches, _ := dt["import_batches"].([]any)
	if len(batches) != 3 {
		t.Fatalf("expected 3 preserved import_batches, got %d (%+v)", len(batches), dt["import_batches"])
	}
	batchIDs := map[string]bool{}
	for i, bRaw := range batches {
		bm := bRaw.(map[string]any)
		bid := stringField(bm, "batch_id")
		if bid == "" || stringField(bm, "source_sha256") == "" || stringField(bm, "source_asset") == "" || stringField(bm, "imported_at") == "" {
			t.Fatalf("batch %d missing provenance fields: %+v", i, bm)
		}
		batchIDs[bid] = true
	}
	rows, _ := dt["rows"].([]any)
	if len(rows) != 3 {
		t.Fatalf("expected 3 timepoint rows, got %d", len(rows))
	}
	seenRowBatches := map[string]bool{}
	for _, rRaw := range rows {
		rm := rRaw.(map[string]any)
		bid := stringField(rm, "import_batch_id")
		if !batchIDs[bid] {
			t.Fatalf("row has unknown import_batch_id %q: %+v", bid, rm)
		}
		seenRowBatches[bid] = true
	}
	if len(seenRowBatches) != 3 {
		t.Fatalf("expected rows tagged with 3 distinct import_batch_ids, got %v", seenRowBatches)
	}
}

func TestP006ImportIntentPlanSnapshotDecoupledFromMode(t *testing.T) {
	plannedSrc := `---
title: ADR-0003 Intent Decoupling
scheduled_date: 2026-12-06
stage: planned
---

` + "```asterlab" + `
kind: data_table
id: dt-plan
schema: 1
title: 计划表
columns:
  - {key: well, label: 孔位, value_kind: text}
  - {key: od450, label: OD450, value_kind: number, unit: AU}
rows:
  - {well: A1}
` + "```" + `
`
	csvBytes := []byte("Well,OD450\nA1,0.777\n")

	// 1. Even in ModeEdit (isLabMode=false), committing ImportIntentActualReadings MUST freeze plan_snapshot & promote stage!
	aEdit, tabEdit := newM123TestApp(t, plannedSrc)
	ldEdit0, _ := aEdit.docStore.Open(tabEdit.FilePath)
	dtEditID := ""
	for _, m := range ldEdit0.Parsed.Modules {
		if m.Kind == "data_table" {
			dtEditID = m.ID
			break
		}
	}
	aEdit.shell.ActiveTab().Mode = shell.ModeEdit
	dActualInEdit, err := aEdit.preparePlateImportDraft(tabEdit.FilePath, csvBytes, "actual_in_edit.csv", dtEditID, false)
	if err != nil {
		t.Fatal(err)
	}
	if dActualInEdit.Intent != ImportIntentActualReadings {
		t.Fatalf("expected default Intent=ImportIntentActualReadings, got %q", dActualInEdit.Intent)
	}
	if _, err := aEdit.commitPlateImportDraft(nil, dActualInEdit); err != nil {
		t.Fatalf("actual_readings commit in ModeEdit failed: %v", err)
	}
	ldAfterActual, _ := aEdit.docStore.Open(tabEdit.FilePath)
	fmActual, _, _ := asterdoc.ScanFrontmatter(ldAfterActual.Source)
	if fmActual.PlanSnapshot == "" || fmActual.Stage != "in_progress" {
		t.Fatalf("expected plan_snapshot frozen & stage=in_progress when committing actual_readings in ModeEdit, got %+v", fmActual)
	}

	// 2. Committing ImportIntentPlannedStructure in ModeEdit does NOT freeze plan_snapshot
	aPlan, tabPlan := newM123TestApp(t, plannedSrc)
	ldPlan0, _ := aPlan.docStore.Open(tabPlan.FilePath)
	dtPlanID := ""
	for _, m := range ldPlan0.Parsed.Modules {
		if m.Kind == "data_table" {
			dtPlanID = m.ID
			break
		}
	}
	dPlanInEdit, err := aPlan.preparePlateImportDraft(tabPlan.FilePath, csvBytes, "plan_seed.csv", dtPlanID, false)
	if err != nil {
		t.Fatal(err)
	}
	dPlanInEdit.Intent = ImportIntentPlannedStructure
	if _, err := aPlan.commitPlateImportDraft(nil, dPlanInEdit); err != nil {
		t.Fatalf("planned_structure commit in ModeEdit failed: %v", err)
	}
	ldAfterPlan, _ := aPlan.docStore.Open(tabPlan.FilePath)
	fmPlan, _, _ := asterdoc.ScanFrontmatter(ldAfterPlan.Source)
	if fmPlan.PlanSnapshot != "" || fmPlan.Stage != "planned" {
		t.Fatalf("expected planned_structure in ModeEdit NOT to freeze plan_snapshot, got %+v", fmPlan)
	}

	// 3. Committing ImportIntentPlannedStructure in ModeLab MUST be rejected
	dPlanInLab, err := aPlan.preparePlateImportDraft(tabPlan.FilePath, csvBytes, "plan_in_lab.csv", dtPlanID, true)
	if err != nil {
		t.Fatal(err)
	}
	dPlanInLab.Intent = ImportIntentPlannedStructure
	if _, err := aPlan.commitPlateImportDraft(nil, dPlanInLab); err == nil {
		t.Fatalf("expected ImportIntentPlannedStructure in ModeLab to be rejected")
	}
}
