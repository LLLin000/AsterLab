package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/tools"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
	"asterlab-mygo-prototype/internal/vault"
)

func newSprint5TestApp(t *testing.T) (*app, string) {
	t.Helper()
	root := t.TempDir()
	sh := &shell.Shell{}
	a := &app{shell: sh}
	a.tools = a.newToolsWorkspace()
	if err := a.initVaultWorkspace(root); err != nil {
		t.Fatalf("initVaultWorkspace: %v", err)
	}
	a.wireHomeAndWorkbenchCallbacks()
	return a, root
}

func TestSprint5ZeroModalNewExperiment(t *testing.T) {
	a, root := newSprint5TestApp(t)

	// 1. OnVaultCreateFile in target folder creates & opens blank file immediately, no modal.
	a.shell.OnVaultCreateFile("肿瘤项目", "")
	if a.newExpOpen {
		t.Fatalf("expected zero-modal creation, got a.newExpOpen=true")
	}
	tab := a.shell.ActiveTab()
	if tab == nil || tab.Kind != shell.TabFile || tab.Mode != shell.ModeEdit {
		t.Fatalf("expected active Edit tab for new blank experiment, got %+v", tab)
	}
	if tab.FilePath != "肿瘤项目/未命名实验.md" {
		t.Fatalf("expected 肿瘤项目/未命名实验.md, got %q", tab.FilePath)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(tab.FilePath))); err != nil {
		t.Fatalf("created file missing on disk: %v", err)
	}
	if a.shell.SelectedTreePath != tab.FilePath {
		t.Fatalf("expected SelectedTreePath=%q, got %q", tab.FilePath, a.shell.SelectedTreePath)
	}

	// 2. Second call in same folder picks unique name 未命名实验 2.md.
	a.shell.OnVaultCreateFile("肿瘤项目", "")
	if a.newExpOpen {
		t.Fatalf("expected zero-modal on second creation")
	}
	tab2 := a.shell.ActiveTab()
	if tab2 == nil || tab2.FilePath != "肿瘤项目/未命名实验 2.md" {
		t.Fatalf("expected unique name 肿瘤项目/未命名实验 2.md, got %+v", tab2)
	}

	// 3. OnCreate opens blank file directly with no modal.
	a.shell.OnCreate()
	if a.newExpOpen {
		t.Fatalf("expected zero-modal on OnCreate")
	}
	tab3 := a.shell.ActiveTab()
	if tab3 == nil || tab3.FilePath != "未命名实验.md" {
		t.Fatalf("expected root 未命名实验.md from OnCreate, got %+v", tab3)
	}

	// 4. OnCreateForDate pre-fills scheduled_date directly, zero modal.
	a.shell.OnCreateForDate("2026-12-25")
	if a.newExpOpen {
		t.Fatalf("expected zero-modal on OnCreateForDate")
	}
	tab4 := a.shell.ActiveTab()
	if tab4 == nil || tab4.Kind != shell.TabFile {
		t.Fatalf("expected active tab from OnCreateForDate")
	}
	raw4, err := os.ReadFile(a.vault.AbsPath(tab4.FilePath))
	if err != nil {
		t.Fatalf("read date doc: %v", err)
	}
	fm4, _, ok := asterdoc.ScanFrontmatter(string(raw4))
	if !ok || asterdoc.NormalizeDateYMD(fm4.ScheduledDate) != "2026-12-25" {
		t.Fatalf("expected scheduled_date=2026-12-25, got ok=%v fm=%+v raw=%q", ok, fm4, string(raw4))
	}

	// 5. OnCreateForDateTime pre-fills scheduled_date + start_time directly, zero modal.
	a.shell.OnCreateForDateTime("2026-12-26", "14:30")
	if a.newExpOpen {
		t.Fatalf("expected zero-modal on OnCreateForDateTime")
	}
	tab5 := a.shell.ActiveTab()
	if tab5 == nil || tab5.Kind != shell.TabFile {
		t.Fatalf("expected active tab from OnCreateForDateTime")
	}
	raw5, err := os.ReadFile(a.vault.AbsPath(tab5.FilePath))
	if err != nil {
		t.Fatalf("read datetime doc: %v", err)
	}
	fm5, _, ok := asterdoc.ScanFrontmatter(string(raw5))
	if !ok || asterdoc.NormalizeDateYMD(fm5.ScheduledDate) != "2026-12-26" || asterdoc.NormalizeStartTimeHHMM(fm5.StartTime) != "14:30" {
		t.Fatalf("expected date=2026-12-26 start_time=14:30, got ok=%v fm=%+v raw=%q", ok, fm5, string(raw5))
	}
}

func TestSprint5CustomTemplateFolderPersistenceAndDiscovery(t *testing.T) {
	root := t.TempDir()
	v, err := vault.Open(root)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if got := v.TemplateFolder(); got != "templates" {
		t.Fatalf("expected default TemplateFolder=templates, got %q", got)
	}

	if err := v.SetTemplateFolder(` \SOP/模板库/ `); err != nil {
		t.Fatalf("SetTemplateFolder: %v", err)
	}
	if got := v.TemplateFolder(); got != "SOP/模板库" {
		t.Fatalf("expected normalized TemplateFolder=SOP/模板库, got %q", got)
	}

	// Verify persisted JSON inside .asterlab/config.json.
	cfgRaw, err := os.ReadFile(filepath.Join(root, vault.SystemDirName, vault.ConfigFileName))
	if err != nil {
		t.Fatalf("read config.json: %v", err)
	}
	var cfg vault.Config
	if err := json.Unmarshal(cfgRaw, &cfg); err != nil {
		t.Fatalf("unmarshal config.json: %v", err)
	}
	if cfg.TemplateFolder != "SOP/模板库" {
		t.Fatalf("expected config.json templateFolder=SOP/模板库, got %q", cfg.TemplateFolder)
	}

	// Drop ANY .asterml inside custom folder + nested subfolder.
	customA := filepath.Join(root, "SOP", "模板库", "流式细胞术.asterml")
	customB := filepath.Join(root, "SOP", "模板库", "分子", "PCR扩增.asterml")
	if err := os.MkdirAll(filepath.Dir(customB), 0o755); err != nil {
		t.Fatal(err)
	}
	docA := "---\nasterml: \"2.1\"\ntitle: 流式细胞术方案\nscheduled_date: \"2025-01-01\"\nstage: planned\n---\n\n正文\n"
	docB := "---\nasterml: \"2.1\"\ntitle: PCR 扩增\nstage: planned\n---\n\n正文\n"
	if err := os.WriteFile(customA, []byte(docA), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(customB, []byte(docB), 0o644); err != nil {
		t.Fatal(err)
	}

	// Re-open vault to prove config persistence + automatic template discovery.
	v2, err := vault.Open(root)
	if err != nil {
		t.Fatalf("re-Open: %v", err)
	}
	if got := v2.TemplateFolder(); got != "SOP/模板库" {
		t.Fatalf("reopened TemplateFolder mismatch: got %q", got)
	}
	tpls, err := v2.ListTemplates()
	if err != nil {
		t.Fatalf("ListTemplates: %v", err)
	}
	if len(tpls) != 2 {
		t.Fatalf("expected 2 discovered templates in custom folder, got %d: %+v", len(tpls), tpls)
	}
	for _, tpl := range tpls {
		if !tpl.IsTemplate || tpl.Date != "" {
			t.Fatalf("expected template entry with empty date, got %+v", tpl)
		}
	}

	// ProjectFolders must exclude the custom template folder.
	for _, pf := range v2.ProjectFolders() {
		if pf == "SOP/模板库" || strings.HasPrefix(pf, "SOP/模板库/") {
			t.Fatalf("custom template folder should not appear in ProjectFolders: %v", v2.ProjectFolders())
		}
	}

	// SaveAsTemplate respects custom TemplateFolder.
	exp, err := v2.CreateExperiment("实验A", "免疫荧光", "2026-11-20", docA)
	if err != nil {
		t.Fatal(err)
	}
	savedTpl, err := v2.SaveAsTemplate(exp.RelPath, "免疫荧光模板")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(savedTpl.RelPath, "SOP/模板库/") || !savedTpl.IsTemplate {
		t.Fatalf("expected SaveAsTemplate under SOP/模板库/, got %+v", savedTpl)
	}
}

func TestSprint5InsertTemplateIntoActiveDocAndSeedDefaults(t *testing.T) {
	a, root := newSprint5TestApp(t)

	// 1. Classic wet-lab seeds are valid AsterML and idempotent.
	added, err := a.seedDefaultTemplatesIntoFolder()
	if err != nil {
		t.Fatalf("seedDefaultTemplatesIntoFolder: %v", err)
	}
	if added != 4 {
		t.Fatalf("expected 4 classic templates seeded, got %d", added)
	}
	added2, err := a.seedDefaultTemplatesIntoFolder()
	if err != nil || added2 != 0 {
		t.Fatalf("expected idempotent re-seed added=0 err=nil, got %d %v", added2, err)
	}
	tpls, err := a.vault.ListTemplates()
	if err != nil || len(tpls) != 4 {
		t.Fatalf("expected 4 templates listed, got len=%d err=%v", len(tpls), err)
	}
	for _, tpl := range tpls {
		raw, rErr := os.ReadFile(tpl.AbsPath)
		if rErr != nil {
			t.Fatalf("read seeded template %s: %v", tpl.RelPath, rErr)
		}
		if _, pErr := asterdoc.Parse(string(raw)); pErr != nil {
			t.Fatalf("seeded template %s failed asterdoc.Parse: %v", tpl.RelPath, pErr)
		}
	}

	// 2. Create a dirty template with source id, plan_snapshot, completed stage, and placeholders.
	dirtyTplRel := "templates/脏模板测试.asterml"
	dirtyTpl := `---
asterml: "2.1"
id: exp-source-leak-123
plan_snapshot: deadbeefcafebabe
run_id: run-old-999
title: 测试方案模板
scheduled_date: "2024-05-05"
stage: completed
---

# {{title}}

执行日期：{{date}} 时间：{{time}}

` + "```asterlab" + `
kind: step
id: step-leak-1
schema: 1
title: 01 准备
status: completed
blocks:
  - kind: checklist
    id: chk-leak-1
    schema: 1
    items:
      - {id: i1, label: 核对试剂, checked: true}
` + "```" + `
`
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(dirtyTplRel)), []byte(dirtyTpl), 0o644); err != nil {
		t.Fatal(err)
	}
	a.refreshVaultTreeAndCalendar()

	todayYMD := time.Now().Format("2006-01-02")

	// Case A: No open .asterml tab -> auto-creates blank doc and fills cleanly.
	a.shell.ResetWorkspaceForVault()
	if err := a.insertTemplateIntoActiveDoc(dirtyTplRel); err != nil {
		t.Fatalf("insertTemplateIntoActiveDoc (no open tab): %v", err)
	}
	activeA := a.activeDocRelPath()
	if activeA == "" {
		t.Fatalf("expected blank experiment auto-created and opened")
	}
	rawA, _ := os.ReadFile(a.vault.AbsPath(activeA))
	srcA := string(rawA)
	for _, forbidden := range []string{"exp-source-leak-123", "deadbeefcafebabe", "run-old-999", "{{date}}", "{{time}}", "{{title}}", "2024-05-05"} {
		if strings.Contains(srcA, forbidden) {
			t.Fatalf("Case A leaked %q in inserted doc:\n%s", forbidden, srcA)
		}
	}
	if !strings.Contains(srcA, "执行日期："+todayYMD) {
		t.Fatalf("Case A missing substituted date %s:\n%s", todayYMD, srcA)
	}
	fmA, _, _ := asterdoc.ScanFrontmatter(srcA)
	if fmA.Stage == "completed" {
		t.Fatalf("Case A leaked completed stage from template")
	}
	if fmA.ScheduledDate != todayYMD {
		t.Fatalf("Case A expected scheduled_date=%s, got %q", todayYMD, fmA.ScheduledDate)
	}

	// Case B: Blank renamed doc keeps custom title and its own id:.
	customRel := "研究/自定义标题.asterml"
	if err := os.MkdirAll(filepath.Join(root, "研究"), 0o755); err != nil {
		t.Fatal(err)
	}
	customInit := "---\nasterml: \"2.1\"\nid: exp-my-own-id-777\ntitle: A549 药物筛选\nstage: planned\n---\n\n"
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(customRel)), []byte(customInit), 0o644); err != nil {
		t.Fatal(err)
	}
	a.refreshVaultTreeAndCalendar()
	a.openVaultFileInActivePane(customRel, "A549 药物筛选")
	if err := a.insertTemplateIntoActiveDoc(dirtyTplRel); err != nil {
		t.Fatalf("insertTemplateIntoActiveDoc (blank renamed): %v", err)
	}
	rawB, _ := os.ReadFile(a.vault.AbsPath(customRel))
	srcB := string(rawB)
	fmB, _, _ := asterdoc.ScanFrontmatter(srcB)
	if fmB.ID != "exp-my-own-id-777" {
		t.Fatalf("Case B did not preserve own doc id, got %q", fmB.ID)
	}
	if fmB.Title != "A549 药物筛选" || !strings.Contains(srcB, "# A549 药物筛选") {
		t.Fatalf("Case B did not keep custom title / substitute {{title}}:\n%s", srcB)
	}

	// Case C: Non-blank doc appends body cleanly without duplicating frontmatter, and is undoable.
	nonBlankRel := "研究/已有内容.asterml"
	nonBlankInit := "---\nasterml: \"2.1\"\nid: exp-existing-888\ntitle: 已有实验\nscheduled_date: \"2026-11-11\"\nstage: planned\n---\n\n原有记录段落\n"
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(nonBlankRel)), []byte(nonBlankInit), 0o644); err != nil {
		t.Fatal(err)
	}
	a.refreshVaultTreeAndCalendar()
	a.openVaultFileInActivePane(nonBlankRel, "已有实验")
	if err := a.insertTemplateIntoActiveDoc(dirtyTplRel); err != nil {
		t.Fatalf("insertTemplateIntoActiveDoc (non-blank): %v", err)
	}
	rawC, _ := os.ReadFile(a.vault.AbsPath(nonBlankRel))
	srcC := string(rawC)
	if strings.Count(srcC, "\n---\n") != 1 {
		t.Fatalf("Case C duplicated frontmatter separator:\n%s", srcC)
	}
	if !strings.Contains(srcC, "原有记录段落") || !strings.Contains(srcC, "# 已有实验") {
		t.Fatalf("Case C expected original content + appended template body:\n%s", srcC)
	}
	ldC, err := a.docStore.Open(nonBlankRel)
	if err != nil {
		t.Fatal(err)
	}
	if !ldC.Undo() {
		t.Fatalf("Case C expected insert to be undoable via Ctrl+Z")
	}
	if strings.Contains(ldC.Source, "执行日期：") {
		t.Fatalf("Case C Undo did not revert appended template:\n%s", ldC.Source)
	}
}

func TestSprint5CommandPaletteTemplatesAndCages(t *testing.T) {
	a, _ := newSprint5TestApp(t)

	// Hydrate a Vivarium cage into PaletteCages.
	a.tools.VivariumCages = []tools.VivariumCage{
		{
			ID:       "viv-cage-1",
			CageCode: "C-01",
			Species:  labsticker.AnimalMouseBlack,
			Strain:   "C57BL/6J",
			Room:     "SPF-201",
			RackPos:  "A2",
			IACUCNo:  "IACUC-2026-01",
			MaleCount: 4,
		},
	}
	a.refreshVaultTreeAndCalendar()
	if len(a.shell.PaletteCages) != 1 || a.shell.PaletteCages[0].Code != "C-01" {
		t.Fatalf("expected PaletteCages hydrated with C-01, got %+v", a.shell.PaletteCages)
	}

	var openedCageID string
	a.shell.OnOpenVivariumCage = func(cageID string) {
		openedCageID = cageID
	}

	// Render command palette in commands mode and verify "插入模板…" appears and switches to templates mode.
	a.shell.PaletteOpen = true
	a.shell.PaletteMode = "commands"
	a.shell.PaletteQuery = ""
	a.shell.PaletteCursor = 0

	tt := ui.NewTester(func() {
		ui.Current().SetTheme(theme.LightTheme())
		a.shell.RenderSplitView()
	}, 1280, 820)

	tt.Frame()
	if !tt.HasText("插入模板…") {
		t.Fatalf("expected 插入模板… command in Ctrl+P palette, got: %q", tt.Texts())
	}

	// Click 插入模板… -> keeps palette open and switches to templates mode.
	if err := tt.Click("插入模板…"); err != nil {
		t.Fatalf("click 插入模板…: %v", err)
	}
	tt.Frame()
	if !a.shell.PaletteOpen || a.shell.PaletteMode != "templates" {
		t.Fatalf("expected PaletteOpen=true mode=templates, got open=%v mode=%q", a.shell.PaletteOpen, a.shell.PaletteMode)
	}
	// Empty templates folder shows 1-click 导入常用实验模板 button.
	if !tt.HasText("导入常用实验模板") {
		t.Fatalf("expected 导入常用实验模板 empty state CTA, got: %q", tt.Texts())
	}
	if err := tt.Click("导入常用实验模板"); err != nil {
		t.Fatalf("click 导入常用实验模板: %v", err)
	}
	tt.Frame()
	if !tt.HasText("CCK-8 细胞活力测定") {
		t.Fatalf("expected seeded CCK-8 template visible immediately in palette, got: %q", tt.Texts())
	}

	// Verify clicking a template in templates mode inserts it into active doc and closes palette.
	var insertedTplPath string
	a.shell.OnInsertTemplate = func(rel string) {
		insertedTplPath = rel
		_ = a.insertTemplateIntoActiveDoc(rel)
	}
	if err := tt.Click("Western Blot 蛋白免疫印迹"); err != nil {
		t.Fatalf("click Western Blot template: %v", err)
	}
	tt.Frame()
	if a.shell.PaletteOpen {
		t.Fatalf("expected palette to close after selecting template")
	}
	if !strings.Contains(insertedTplPath, "Western Blot") {
		t.Fatalf("expected OnInsertTemplate called with Western Blot template, got %q", insertedTplPath)
	}
	if a.activeDocRelPath() == "" {
		t.Fatalf("expected active experiment auto-created and filled with Western Blot template")
	}

	// Verify template filtering using a clean tester bound to PaletteQuery="Western".
	filterSh := &shell.Shell{
		TemplateFolder: a.shell.TemplateFolder,
		VaultFiles:     a.shell.VaultFiles,
		PaletteOpen:    true,
		PaletteMode:    "templates",
		PaletteQuery:   "Western",
	}
	ttTplFilter := ui.NewTester(func() {
		ui.Current().SetTheme(theme.LightTheme())
		filterSh.RenderSplitView()
	}, 1280, 820)
	ttTplFilter.Frame()
	if !ttTplFilter.HasText("Western Blot 蛋白免疫印迹") || ttTplFilter.HasText("CCK-8 细胞活力测定") {
		t.Fatalf("expected templates filter 'Western' to show only Western Blot, got: %q", ttTplFilter.Texts())
	}

	// Test files mode cage indexing (C57BL/6J, C-01, IACUC-2026-01).
	for _, query := range []string{"C-01", "IACUC-2026-01", "C57BL/6J"} {
		cageSh := &shell.Shell{
			PaletteCages:       a.shell.PaletteCages,
			OnOpenVivariumCage: a.shell.OnOpenVivariumCage,
			PaletteOpen:        true,
			PaletteMode:        "",
			PaletteQuery:       query,
		}
		ttQ := ui.NewTester(func() {
			ui.Current().SetTheme(theme.LightTheme())
			cageSh.RenderSplitView()
		}, 1280, 820)
		ttQ.Frame()
		if !ttQ.HasText("C-01 · C57BL/6J") {
			t.Fatalf("expected cage C-01 · C57BL/6J for query %q, got: %q", query, ttQ.Texts())
		}
		if query == "C57BL/6J" {
			if err := ttQ.Click("C-01 · C57BL/6J"); err != nil {
				t.Fatalf("click cage: %v", err)
			}
			ttQ.Frame()
		}
	}
	if openedCageID != "viv-cage-1" {
		t.Fatalf("expected OnOpenVivariumCage(viv-cage-1), got %q", openedCageID)
	}
}

func TestMDDefaultsModernTemplatesAndOrphanTabPruneOnExternalDelete(t *testing.T) {
	a, root := newSprint5TestApp(t)

	// 1. All 4 built-in seeded templates are pure `.md` using paired `<step>` blocks
	//    with zero raw `{{title}}`/`{{date}}`/`{{time}}` placeholders and zero legacy `#@` / `kind: step`.
	added, err := a.seedDefaultTemplatesIntoFolder()
	if err != nil || added != 4 {
		t.Fatalf("seedDefaultTemplatesIntoFolder = (%d, %v), want (4, nil)", added, err)
	}
	tpls, err := a.vault.ListTemplates()
	if err != nil || len(tpls) != 4 {
		t.Fatalf("ListTemplates = (%d, %v), want 4", len(tpls), err)
	}
	for _, tpl := range tpls {
		if !strings.HasSuffix(tpl.RelPath, ".md") {
			t.Fatalf("expected seeded template %q to use .md extension", tpl.RelPath)
		}
		rawBytes, rErr := os.ReadFile(tpl.AbsPath)
		if rErr != nil {
			t.Fatal(rErr)
		}
		src := string(rawBytes)
		for _, forbidden := range []string{"{{title}}", "{{date}}", "{{time}}", "kind: step", "#@", "asterml:"} {
			if strings.Contains(src, forbidden) {
				t.Fatalf("seeded template %s leaked legacy token %q:\n%s", tpl.RelPath, forbidden, src)
			}
		}
		doc, pErr := asterdoc.Parse(src)
		if pErr != nil {
			t.Fatalf("seeded template %s failed Parse: %v", tpl.RelPath, pErr)
		}
		tree := asterdoc.ParseStepTree(src, doc)
		if len(tree.Roots) == 0 {
			t.Fatalf("seeded template %s expected >=1 paired <step> root", tpl.RelPath)
		}
	}

	// 2. Inserting a template into an active `.md` tab updates that `.md` tab directly
	//    instead of creating a duplicate tab.
	a.shell.OnVaultCreateFile("水凝胶", "")
	mdTab := a.shell.ActiveTab()
	if mdTab == nil || mdTab.FilePath != "水凝胶/未命名实验.md" {
		t.Fatalf("expected active .md tab 水凝胶/未命名实验.md, got %+v", mdTab)
	}
	if err := a.insertTemplateIntoActiveDoc("templates/CCK-8 细胞活力测定.md"); err != nil {
		t.Fatalf("insertTemplateIntoActiveDoc into .md tab: %v", err)
	}
	if got := a.activeDocRelPath(); got != "水凝胶/未命名实验.md" {
		t.Fatalf("expected template inserted into active .md tab, got active=%q", got)
	}

	// 3. confirmCreateVaultExperiment interpolates {{title}}/{{date}}/{{time}} on custom templates and outputs `.md`.
	customTplRel := "templates/自定义占位符模板.md"
	customTpl := "---\ntitle: {{title}}\nstage: planned\n---\n\n# {{title}}\n\n时间：{{date}} {{time}}\n"
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(customTplRel)), []byte(customTpl), 0o644); err != nil {
		t.Fatal(err)
	}
	a.refreshVaultTreeAndCalendar()
	a.openNewExperimentDialog("水凝胶", "2026-12-27")
	a.newExpTitle = "水凝胶流变测试"
	a.newExpTemplate = customTplRel
	a.confirmCreateVaultExperiment()
	createdTab := a.shell.ActiveTab()
	if createdTab == nil || createdTab.FilePath != "水凝胶/水凝胶流变测试.md" {
		t.Fatalf("expected created .md tab 水凝胶/水凝胶流变测试.md, got %+v", createdTab)
	}
	createdRaw, err := os.ReadFile(a.vault.AbsPath(createdTab.FilePath))
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"{{title}}", "{{date}}", "{{time}}"} {
		if strings.Contains(string(createdRaw), forbidden) {
			t.Fatalf("confirmCreateVaultExperiment leaked %q:\n%s", forbidden, string(createdRaw))
		}
	}
	if !strings.Contains(string(createdRaw), "# 水凝胶流变测试") || !strings.Contains(string(createdRaw), "2026-12-27") {
		t.Fatalf("expected interpolated title & date in created doc:\n%s", string(createdRaw))
	}

	// 4. External file deletion on disk + syncVaultDiskChangesNow immediately prunes the orphan open tab.
	a.syncVaultDiskChangesNow() // establish current signature
	if err := os.Remove(a.vault.AbsPath(createdTab.FilePath)); err != nil {
		t.Fatalf("external remove: %v", err)
	}
	if !a.syncVaultDiskChangesNow() {
		t.Fatalf("expected syncVaultDiskChangesNow to detect external file deletion")
	}
	if a.isFileOpenInAnyPane(createdTab.FilePath) {
		t.Fatalf("expected orphan tab %q pruned after external deletion", createdTab.FilePath)
	}

	// 5. Seeded AGENTS.md teaches pure .md + <step> + GFM pipe tables and removes obsolete syntax.
	guideRaw, err := os.ReadFile(filepath.Join(root, vault.AgentGuideFileName))
	if err != nil {
		t.Fatalf("read AGENTS.md: %v", err)
	}
	guide := string(guideRaw)
	for _, want := range []string{".md", "<step", "start_time", "duration", "GFM 管道表"} {
		if !strings.Contains(guide, want) {
			t.Errorf("vault AGENTS.md missing %q", want)
		}
	}
	for _, obsolete := range []string{"#@", "##@", "暂不支持 Markdown 管道表"} {
		if strings.Contains(guide, obsolete) {
			t.Errorf("vault AGENTS.md still contains obsolete %q", obsolete)
		}
	}
}

