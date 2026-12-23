package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/labio"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
	"github.com/egoist/mygo/ui"
)

func TestRunExportAndBlankRunClosure(t *testing.T) {
	t.Run("BlankProseRunUnblockedAndStageSynced", func(t *testing.T) {
		vaultRoot := filepath.Join(t.TempDir(), "BlankRunVault")
		a, sh := newWiredFSMTestApp(t, vaultRoot)
		a.createBlankExperiment("")
		tab := sh.ActiveTab()
		if tab == nil || tab.FilePath == "" {
			t.Fatal("expected active experiment tab")
		}
		relPath := tab.FilePath

		proseSrc := "---\nasterml: \"2.0\"\nid: exp-blank-prose-1\ntitle: 纯文本自由方案测试\nstage: planned\n---\n\n## 实验背景\n\n观察 HUVEC 在低血清条件下的贴壁形态。\n\n## 准备培养基与预温\n\n37℃ 水浴预温 15 分钟后轻柔换液。\n"
		if err := a.commitDocumentEdit(relPath, proseSrc, false); err != nil {
			t.Fatalf("commitDocumentEdit: %v", err)
		}

		// 1. First-Run start failure (empty source) must surface inline error in Lab Run strip (never silent).
		a.startNewRunForDesign(relPath, "   ")
		if got := strings.TrimSpace(a.runErrByDoc[relPath]); got == "" {
			t.Fatal("expected non-empty runErrByDoc on empty design start failure")
		}
		tab.Mode = shell.ModeLab
		ttErr := ui.NewTesterWith(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			sh.RenderSplitView()
		}, 1280, 860, ui.TesterOptions{Dark: false})
		ttErr.Frame()
		if !ttErr.HasText("实验设计正文为空") {
			t.Fatalf("expected first-Run start failure banner in ModeLab strip, got error=%q", a.runErrByDoc[relPath])
		}

		// 2. Start Run on prose/simple experiment with 0 structured operations.
		ld, err := a.docStore.Open(relPath)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		a.startNewRunForDesign(relPath, ld.Source)

		activeRun := a.activeRunForDesign(relPath)
		if activeRun == nil {
			t.Fatalf("expected activeRun after startNewRunForDesign, err=%q", a.runErrByDoc[relPath])
		}
		if len(activeRun.Operations) != 0 {
			t.Fatalf("expected 0 structured operations for prose experiment, got %d", len(activeRun.Operations))
		}

		// Verify frontmatter stage synced planned -> in_progress in LiveDocument and vaultIndex.
		ldAfterStart, err := a.docStore.Open(relPath)
		if err != nil {
			t.Fatalf("Open after start: %v", err)
		}
		fmStart, _, _ := asterdoc.ScanFrontmatter(ldAfterStart.Source)
		if fmStart.Stage != "in_progress" {
			t.Fatalf("expected frontmatter stage=in_progress after Run start, got %q", fmStart.Stage)
		}
		if a.vaultIndex != nil {
			if idxEntry, ok := a.vaultIndex.DocByRelPath(relPath); ok && idxEntry.Status != "in_progress" {
				t.Fatalf("expected vaultIndex status=in_progress, got %q", idxEntry.Status)
			}
		}

		// 3. Render ModeLab: Run header + inline observation composer + frozen protocol MUST render (no dead-end banner).
		tt := ui.NewTesterWith(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			sh.RenderSplitView()
		}, 1280, 860, ui.TesterOptions{Dark: false})
		tt.Frame()

		if tt.HasText("当前冻结设计中没有可追踪的计算或步骤操作") {
			t.Fatal("blank/prose Run must NOT hide the experiment behind the old dead-end banner")
		}
		for _, want := range []string{"第 1 次执行", "完成执行", "现场观察与执行记录", "实验背景", "低血清条件下的贴壁形态"} {
			if !tt.HasText(want) {
				t.Fatalf("expected ModeLab blank/prose Run UI to render %q", want)
			}
		}

		// 4. Annotate observation & complete Run -> stage syncs in_progress -> completed.
		if err := asterdoc.AppendRunDeviation(activeRun, "", "observation", "换液后细胞形态舒展良好，无漂浮死细胞", time.Now()); err != nil {
			t.Fatalf("AppendRunDeviation: %v", err)
		}
		if !a.saveUpdatedRun(relPath, activeRun) {
			t.Fatalf("saveUpdatedRun failed: %q", a.runErrByDoc[relPath])
		}
		if !a.completeRunAndSyncStage(relPath, activeRun) {
			t.Fatalf("completeRunAndSyncStage failed: %q", a.runErrByDoc[relPath])
		}
		if activeRun.Status != asterdoc.RunStatusCompleted {
			t.Fatalf("expected RunStatusCompleted, got %q", activeRun.Status)
		}
		ldAfterDone, err := a.docStore.Open(relPath)
		if err != nil {
			t.Fatalf("Open after complete: %v", err)
		}
		fmDone, _, _ := asterdoc.ScanFrontmatter(ldAfterDone.Source)
		if fmDone.Stage != "completed" {
			t.Fatalf("expected frontmatter stage=completed after CompleteRun, got %q", fmDone.Stage)
		}
	})

	t.Run("BuildRunExportSourceIncludesAllActuals", func(t *testing.T) {
		t0 := time.Date(2026, 12, 20, 9, 30, 0, 0, time.UTC)
		tDone := t0.Add(45 * time.Minute)
		actualVol := 125.5
		viabPct := 96.2
		stockUL := 180.0
		mediaUL := 820.0
		actualTimerSec := 1920
		valA1 := 0.884
		valB4 := 0.012

		frozenSrc := "---\nasterml: \"2.0\"\nid: exp-cck8-export\ntitle: CCK-8 细胞毒性实测\nstage: in_progress\n---\n\n## 实验步骤\n\n按方案接种 96 孔板并加入 CCK-8 显色。\n"
		run := &asterdoc.ScientificRun{
			RunID:              "run-export-001",
			RunNumber:          2,
			DesignRelPath:      "projects/cck8.asterml",
			DesignTitle:        "CCK-8 细胞毒性实测",
			DesignSnapshotSHA:  asterdoc.SourceSHA256Hex(frozenSrc),
			FrozenDesignSource: frozenSrc,
			Status:             asterdoc.RunStatusCompleted,
			StartedAt:          t0,
			CompletedAt:        &tDone,
			Operations: []asterdoc.RunOperationRecord{
				{
					OperationID:     "op-seed-1",
					Title:           "细胞计数与铺板",
					Kind:            "seeding",
					ContainerID:     "plate_1",
					PlannedVolumeUL: 120.0,
					ActualVolumeUL:  &actualVol,
					ActualNote:      "吹打混匀后稍多补液 5.5 µL",
					Status:          asterdoc.RunOpCompleted,
					CompletedAt:     &tDone,
					CellCount: &asterdoc.RunCellCountRecord{
						SquareCounts:     []int{76, 74, 78, 72},
						DeadCounts:       []int{3, 2, 3, 2},
						DilutionFactor:   2,
						ViableCellsPerML: 1.50e6,
						ViabilityPct:     &viabPct,
						RecordedAt:       t0.Add(10 * time.Minute),
					},
					SeedingDerived: &asterdoc.RunSeedingDerived{
						TargetWells:       24,
						TotalSuspensionUL: 1000,
						StockSuspensionUL: &stockUL,
						MediaVolumeUL:     &mediaUL,
					},
					Amendments: []asterdoc.RunAmendmentRecord{
						{
							ID:            "am-1",
							Field:         "cell_count",
							Reason:        "复核第 4 大格计数修正",
							BeforeSummary: "1.45×10⁶ cells/mL",
							AfterSummary:  "1.50×10⁶ cells/mL",
							AmendedAt:     t0.Add(12 * time.Minute),
						},
					},
				},
				{
					OperationID: "op-timer-1",
					Title:       "CCK-8 孵育计时",
					Kind:        "timer",
					Status:      asterdoc.RunOpCompleted,
					Timer: &asterdoc.RunTimerRecord{
						PlannedSec: 1800,
						ActualSec:  &actualTimerSec,
					},
				},
				{
					OperationID: "op-read-1",
					Title:       "酶标仪 OD450 读数",
					Kind:        "data_table",
					ContainerID: "plate_1",
					Status:      asterdoc.RunOpCompleted,
					Readout: &asterdoc.RunReadoutRecord{
						TableID:        "dt_1",
						TableTitle:     "OD450 实测表",
						SourceFileName: "od450_run2.xlsx",
						PlateID:        "plate_1",
						MetricColumns:  []string{"OD450"},
						RecordedRows:   2,
						Rows: []asterdoc.RunReadoutWellRow{
							{Well: "A1", Metric: "OD450", Value: &valA1},
							{Well: "B4", Metric: "OD450", Value: &valB4, Excluded: true, ExcludeReason: "移液枪头漏液产生气泡"},
						},
					},
				},
			},
			WellStatuses: map[string]map[string]asterdoc.RunWellStatusRecord{
				"plate_1": {
					"B4": {
						ContainerID:           "plate_1",
						WellID:                "B4",
						Flagged:               true,
						FlagReason:            "移液枪头漏液产生气泡",
						ExcludeFromAnalysis:   true,
						AnalysisExcludeReason: "移液异常排除",
						UpdatedAt:             t0.Add(30 * time.Minute),
					},
				},
			},
			Deviations: []asterdoc.RunDeviationRecord{
				{
					ID:         "dev-1",
					Kind:       "deviation",
					Content:    "培养箱门短暂开启导致温度回落至 36.4℃",
					RecordedAt: t0.Add(20 * time.Minute),
				},
			},
		}

		exportSrc := buildRunExportSource(run)
		for _, want := range []string{
			"执行实测与偏差报告（第 2 次执行）",
			"run-export-001",
			"125.5 µL",
			"1.50×10⁶ cells/mL",
			"76,74,78,72",
			"96.2%",
			"复核第 4 大格计数修正",
			"实测 32 分 0 秒",
			"od450_run2.xlsx",
			"A1(OD450)=0.884",
			"B4",
			"移液枪头漏液产生气泡",
			"培养箱门短暂开启导致温度回落至 36.4℃",
		} {
			if !strings.Contains(exportSrc, want) {
				t.Fatalf("buildRunExportSource missing %q:\n%s", want, exportSrc)
			}
		}

		// Must parse cleanly and flow into DOCX export without losing any Run execution data.
		parsed, err := asterdoc.Parse(exportSrc)
		if err != nil || parsed == nil {
			t.Fatalf("asterdoc.Parse(buildRunExportSource): err=%v", err)
		}
		docxDoc := buildDocxDocumentFromAsterDoc(parsed, "CCK-8 细胞毒性实测", "")
		if _, err := labio.ExportDocx(docxDoc); err != nil {
			t.Fatalf("ExportDocx on Run export doc failed: %v", err)
		}
		foundReportHeading := false
		for _, sec := range docxDoc.Sections {
			if strings.Contains(sec.Heading, "执行实测与偏差报告") {
				foundReportHeading = true
				break
			}
		}
		if !foundReportHeading {
			t.Fatalf("expected DOCX sections to contain 执行实测与偏差报告, got %+v", docxDoc.Sections)
		}

		// Human-readable Markdown export must strip raw ```asterlab YAML boilerplate and include Run summary.
		mdOut := buildHumanReadableMarkdown(parsed, "CCK-8 细胞毒性实测", run)
		if strings.Contains(mdOut, "```asterlab") || strings.Contains(mdOut, "schema:") {
			t.Fatalf("human-readable Markdown leaked raw asterlab YAML boilerplate:\n%s", mdOut)
		}
		if !strings.Contains(mdOut, "执行实测与偏差报告（第 2 次执行）") || !strings.Contains(mdOut, "125.5 µL") {
			t.Fatalf("human-readable Markdown missing Run report:\n%s", mdOut)
		}
	})

	t.Run("AsterBundleIncludesMatchingRuns", func(t *testing.T) {
		srcVault := t.TempDir()
		expRel := "projects/cck8_assay.asterml"
		otherRel := "projects/other_assay.asterml"
		for _, dir := range []string{
			filepath.Join(srcVault, "projects"),
			filepath.Join(srcVault, ".asterlab", "runs"),
		} {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		}

		expContent := "---\nasterml: \"2.0\"\nid: doc-cck8-bundle\ntitle: CCK-8 Bundle Test\n---\n\n## 方案\n\n测试导出包含 Run。\n"
		if err := os.WriteFile(filepath.Join(srcVault, filepath.FromSlash(expRel)), []byte(expContent), 0o644); err != nil {
			t.Fatal(err)
		}
		run1JSON := `{"runID":"run-match-1","runNumber":1,"designRelPath":"projects/cck8_assay.asterml","designDocId":"doc-cck8-bundle","status":"completed"}`
		runOtherJSON := `{"runID":"run-other-1","runNumber":1,"designRelPath":"` + otherRel + `","designDocId":"doc-other","status":"completed"}`
		if err := os.WriteFile(filepath.Join(srcVault, ".asterlab", "runs", "run-match-1.json"), []byte(run1JSON), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(srcVault, ".asterlab", "runs", "run-other-1.json"), []byte(runOtherJSON), 0o644); err != nil {
			t.Fatal(err)
		}

		bundleBytes, err := labio.ExportAsterBundle(srcVault, expRel, labio.AsterBundleOptions{Title: "CCK-8 Bundle"})
		if err != nil {
			t.Fatalf("ExportAsterBundle: %v", err)
		}

		dstVault := t.TempDir()
		res, err := labio.ImportAsterBundle(bundleBytes, dstVault)
		if err != nil {
			t.Fatalf("ImportAsterBundle: %v", err)
		}
		if len(res.RunFiles) != 1 || res.RunFiles[0] != ".asterlab/runs/run-match-1.json" {
			t.Fatalf("expected matching run in RunFiles, got %+v (imported=%+v)", res.RunFiles, res.ImportedFiles)
		}
		gotRun, err := os.ReadFile(filepath.Join(dstVault, ".asterlab", "runs", "run-match-1.json"))
		if err != nil || string(gotRun) != run1JSON {
			t.Fatalf("imported run content mismatch: err=%v got=%q", err, string(gotRun))
		}
		if _, err := os.Stat(filepath.Join(dstVault, ".asterlab", "runs", "run-other-1.json")); !os.IsNotExist(err) {
			t.Fatalf("unrelated run must NOT be included in bundle")
		}
	})

	t.Run("VisibleFindIgnoresYAMLBoilerplateAndOutlineHeadingJump", func(t *testing.T) {
		src := strings.Join([]string{
			"---",
			"asterml: \"2.0\"",
			"id: exp-find-1",
			"title: 细胞活力筛选",
			"stage: planned",
			"---",
			"",
			"## 实验目的",
			"",
			"评估化合物 X 对对照组和给药组的影响。",
			"",
			"```asterlab",
			"schema: 1",
			"id: grp_main",
			"kind: group_table",
			"title: 核心实验分组",
			"rows:",
			"  - id: g_ctrl",
			"    name: 对照组",
			"    role: control",
			"    condition: DMSO 0.1%",
			"  - id: g_drug",
			"    name: 给药组",
			"    role: treatment",
			"    condition: CompoundX 10 uM",
			"```",
			"",
			"## 数据记录",
			"",
			"对照组的 OD450 基线应高于 0.8。",
		}, "\n")

		for _, rawKey := range []string{"schema:", "kind:", "schema", "kind", "asterml", "group_table@1"} {
			if got := countVisibleFindMatches(src, nil, rawKey); got != 0 {
				t.Fatalf("countVisibleFindMatches(%q) = %d, want 0 (must ignore raw YAML boilerplate)", rawKey, got)
			}
		}
		if got := countVisibleFindMatches(src, nil, "核心实验分组"); got != 1 {
			t.Fatalf("countVisibleFindMatches(核心实验分组) = %d, want 1", got)
		}
		if got := countVisibleFindMatches(src, nil, "对照组"); got != 4 {
			t.Fatalf("countVisibleFindMatches(对照组) = %d, want 4 (2 in prose + name & role in group_table)", got)
		}
		if got := countVisibleFindMatches(src, nil, "DMSO"); got != 1 {
			t.Fatalf("countVisibleFindMatches(DMSO) = %d, want 1", got)
		}

		// Verify Outline plain-Markdown heading click switches smoothly to ModeEdit and sets selection.
		vaultRoot := filepath.Join(t.TempDir(), "OutlineJumpVault")
		a, sh := newWiredFSMTestApp(t, vaultRoot)
		a.createBlankExperiment("")
		tab := sh.ActiveTab()
		if err := a.commitDocumentEdit(tab.FilePath, src, false); err != nil {
			t.Fatalf("commitDocumentEdit: %v", err)
		}
		tab.Mode = shell.ModeReview
		if sh.OnSelectOutlineStep == nil {
			t.Fatal("expected sh.OnSelectOutlineStep to be wired")
		}
		sh.OnSelectOutlineStep("heading-2")
		if tab.Mode != shell.ModeEdit {
			t.Fatalf("expected plain-heading outline jump to switch from Review to ModeEdit, got %v", tab.Mode)
		}
		if a.designSelected != "heading-2" {
			t.Fatalf("expected a.designSelected=heading-2, got %q", a.designSelected)
		}
	})
}
