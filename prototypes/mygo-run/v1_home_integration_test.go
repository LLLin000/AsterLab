package main

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/tools"
	"asterlab-mygo-prototype/internal/vault"
)

func newWiredV1HomeIntegrationApp(t *testing.T, vRoot string) (*app, *shell.Shell) {
	t.Helper()
	today := time.Now().Format("2006-01-02")
	sh := &shell.Shell{
		TodayDate:          today,
		SelectedDate:       today,
		HomeDate:           today,
		DefaultPlateFormat: 96,
		DefaultExcessPct:   10,
	}
	a := &app{shell: sh}
	a.installCrashGuard()
	a.tools = a.newToolsWorkspace()
	a.wireHomeAndWorkbenchCallbacks()
	sh.OnOpenExperiment = func(item shell.ExperimentItem) {
		if item.FilePath != "" {
			a.openVaultFileInActivePane(item.FilePath, item.Title)
		}
	}
	sh.OnOpenIntent = func(intent shell.OpenExperimentIntent) {
		a.openVaultIntentInActivePane(intent)
	}
	sh.OnVaultRename = func(relPath, newName string) {
		if a.vault == nil {
			return
		}
		newRel, err := a.vault.Rename(relPath, newName)
		if err != nil {
			t.Fatalf("vault.Rename(%q, %q): %v", relPath, newName, err)
		}
		if a.docStore != nil {
			a.docStore.RenameKey(relPath, newRel)
		}
		sh.SyncFileRename(relPath, newRel, newName)
		a.refreshVaultTreeAndCalendar()
		a.saveVaultWorkspace()
	}
	sh.OnVaultMove = func(srcRel, destFolderRel string) {
		a.moveVaultFile(srcRel, destFolderRel)
	}
	sh.OnVaultDelete = func(relPath string) {
		a.deleteVaultFile(relPath)
	}
	sh.OnVaultRestoreTrash = func(trashName string) {
		a.restoreVaultTrash(trashName)
	}
	sh.OnSettingsChanged = func() {
		a.saveVaultSettingsFromShell()
	}
	sh.RenderTabContent = func(c *ui.Context, pane *shell.PaneNode, tab shell.WorkspaceTab) {
		a.renderVaultTabContent(c, pane, tab)
	}
	sh.RenderPantryContent = func(c *ui.Context) {
		a.renderStandalonePantry(c)
	}
	if err := a.initVaultWorkspace(vRoot); err != nil {
		t.Fatalf("initVaultWorkspace(%s): %v", vRoot, err)
	}
	sh.EnsureTabs()
	return a, sh
}

func TestV1HomeIntegrationPreReleaseHygieneAndBlankExperiment(t *testing.T) {
	vRoot := t.TempDir()
	a, sh := newWiredV1HomeIntegrationApp(t, vRoot)

	// 1. Pre-Release Hygiene (§7 item 1): empty Vault starts with clean templates/ (no auto-seeded SOPs).
	entries, err := os.ReadDir(a.vault.TemplatesDir())
	if err != nil {
		t.Fatalf("ReadDir(templates): %v", err)
	}
	for _, ent := range entries {
		if !ent.IsDir() && strings.HasSuffix(strings.ToLower(ent.Name()), ".asterml") {
			t.Fatalf("expected clean personal templates/ on new vault, found auto-seeded %q", ent.Name())
		}
	}

	// Built-in 4 example protocols remain accessible as「参考示例」inside Workbench.
	sops := a.tools.Callbacks.ListSOPs()
	if len(sops) != 4 {
		t.Fatalf("expected 4 built-in example protocols in ListSOPs, got %d", len(sops))
	}

	// New Vault defaults to pinned TabHome in first position.
	if cur := sh.ActiveTab(); cur == nil || cur.Kind != shell.TabHome || !cur.Pinned {
		t.Fatalf("expected new vault to activate pinned TabHome, got %+v", cur)
	}

	// 2. Blank experiment creation (Home + 新建实验 / Ctrl+N):
	//    created_at ONLY, empty scheduled_date, zero Objective/Groups/Steps, never dumped into Today's agenda.
	if sh.OnCreateBlank == nil {
		t.Fatal("expected sh.OnCreateBlank to be wired")
	}
	sh.OnCreateBlank()

	cur := sh.ActiveTab()
	if cur == nil || cur.Kind != shell.TabFile || cur.FilePath == "" {
		t.Fatalf("expected OnCreateBlank to open created .asterml in TabFile, got %+v", cur)
	}
	rawBytes, err := os.ReadFile(a.vault.AbsPath(cur.FilePath))
	if err != nil {
		t.Fatalf("read blank experiment: %v", err)
	}
	raw := string(rawBytes)
	if !strings.Contains(raw, "created_at:") {
		t.Fatalf("expected created_at in blank experiment frontmatter, got:\n%s", raw)
	}
	if strings.Contains(raw, "scheduled_date:") {
		t.Fatalf("blank experiment must NOT write scheduled_date, got:\n%s", raw)
	}
	fm, _, hasFM := asterdoc.ScanFrontmatter(raw)
	if !hasFM || fm.ScheduledDate != "" {
		t.Fatalf("expected empty ScheduledDate on blank experiment, got %+v", fm)
	}
	doc, err := asterdoc.Parse(raw)
	if err != nil {
		t.Fatalf("parse blank experiment: %v", err)
	}
	if len(doc.Modules) != 0 {
		t.Fatalf("expected zero pre-filled Objective/Groups/Steps on blank experiment, got %d modules", len(doc.Modules))
	}

	// Must not appear in Today's DateActions or OverdueIncomplete.
	now := time.Now()
	ag := sh.HomeAgendaForDate(now, now)
	for _, e := range ag.DateActions {
		if e.RelPath == cur.FilePath {
			t.Fatalf("blank unscheduled experiment leaked into Today's DateActions: %+v", e)
		}
	}
	for _, e := range ag.OverdueIncomplete {
		if e.RelPath == cur.FilePath {
			t.Fatalf("blank unscheduled experiment leaked into OverdueIncomplete: %+v", e)
		}
	}
	foundUnscheduled := false
	for _, u := range ag.Unscheduled {
		if u.RelPath == cur.FilePath {
			foundUnscheduled = true
			break
		}
	}
	if !foundUnscheduled {
		t.Fatalf("expected blank experiment in Unscheduled bucket, got %+v", ag.Unscheduled)
	}

	// Ctrl+N via UI Tester also invokes OnCreateBlank cleanly.
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView(c)
	}, 1360, 880)
	tt.Frame()
	beforeFiles := len(sh.VaultFiles)
	tt.Key(ui.Cmd, ui.KeyN)
	tt.Frame()
	if len(sh.VaultFiles) != beforeFiles+1 {
		t.Fatalf("expected Ctrl+N to create second blank experiment (files %d -> %d)", beforeFiles, len(sh.VaultFiles))
	}
}

func TestV1HomeIntegrationPinsFileTreeContextMenuAndLifecycle(t *testing.T) {
	vRoot := t.TempDir()
	a, sh := newWiredV1HomeIntegrationApp(t, vRoot)

	// Seed a project folder, experiment file, and cryo box.
	if _, err := a.vault.CreateFolder("", "ProjA"); err != nil {
		t.Fatalf("CreateFolder: %v", err)
	}
	expSrc := "---\nasterml: \"2.1\"\ntitle: CCK8 药敏测定\nscheduled_date: \"2026-12-06\"\nstage: planned\n---\n\n```asterlab\nkind: step\nid: step-1\nschema: 1\ntitle: 01 加药孵育\n```\n"
	expEntry, err := a.vault.CreateExperiment("ProjA", "CCK8 药敏测定", "2026-12-06", expSrc)
	if err != nil {
		t.Fatalf("CreateExperiment: %v", err)
	}
	unpinnedEntry, err := a.vault.CreateExperiment("ProjA", "未固定实验", "2026-12-06", expSrc)
	if err != nil {
		t.Fatalf("CreateExperiment unpinned: %v", err)
	}
	_ = unpinnedEntry

	if err := a.savePantryBoxes([]tools.PantryBox{
		{ID: "box-cryo-1", Name: "-80°C 细胞冻存盒 A1", Kind: tools.BoxCryo9x9, ZoneKey: "-80", ShelfPos: "一层", Rows: 9, Cols: 9},
	}); err != nil {
		t.Fatalf("savePantryBoxes: %v", err)
	}
	a.tools.ResetPantryState()
	a.tools.EnsurePantryBoxesLoaded()
	a.refreshVaultTreeAndCalendar()

	// Pin file, folder, box, and tool.
	sh.OnPinToHome(vault.PinKindFile, expEntry.RelPath, "", expEntry.Title)
	sh.OnPinToHome(vault.PinKindFolder, "ProjA", "", "ProjA")
	boxPin, err := a.vault.AddHomePin(vault.HomePin{Kind: vault.PinKindBox, Target: "box-cryo-1"})
	if err != nil {
		t.Fatalf("AddHomePin box: %v", err)
	}
	toolPin, err := a.vault.AddHomePin(vault.HomePin{Kind: vault.PinKindTool, Target: "dilution", SubTarget: "mastermix"})
	if err != nil {
		t.Fatalf("AddHomePin tool: %v", err)
	}
	a.syncHomePinsToShell()

	if len(sh.HomePins) != 4 {
		t.Fatalf("expected 4 synced HomePins, got %d (%+v)", len(sh.HomePins), sh.HomePins)
	}

	// Verify file_tree context menu toggles "取消固定主页" vs "固定到主页".
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView(c)
	}, 1360, 880)
	tt.Frame()
	if !tt.HasText("CCK8 药敏测定") {
		t.Fatalf("expected pinned file label in Home/Tree")
	}
	if err := tt.RightClick("未固定实验"); err != nil {
		t.Fatalf("RightClick unpinned file: %v", err)
	}
	tt.Frame()
	if !tt.HasText("固定到主页") {
		t.Fatalf("expected '固定到主页' in context menu for unpinned file, texts=%v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	if err := tt.RightClick("CCK8 药敏测定"); err != nil {
		t.Fatalf("RightClick pinned file: %v", err)
	}
	tt.Frame()
	if !tt.HasText("取消固定主页") {
		t.Fatalf("expected '取消固定主页' in context menu for pinned file, texts=%v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// Theme / TextScale SaveConfig must NEVER wipe HomePins.
	sh.ThemeSource = "dark"
	sh.TextScale = 1.15
	sh.OnSettingsChanged()
	a.syncHomePinsToShell()
	if len(sh.HomePins) != 4 {
		t.Fatalf("expected HomePins preserved after SaveConfig, got %d", len(sh.HomePins))
	}

	// Open each pin kind via OnOpenHomePin.
	// 1) Folder pin -> selects and expands folder in tree.
	sh.OnOpenHomePin(sh.HomePins[1])
	if sh.SelectedTreePath != "ProjA" {
		t.Fatalf("expected folder pin to select ProjA, got %q", sh.SelectedTreePath)
	}
	// 2) File pin -> opens TabFile.
	sh.OnOpenHomePin(sh.HomePins[0])
	if cur := sh.ActiveTab(); cur == nil || cur.Kind != shell.TabFile || cur.FilePath != expEntry.RelPath {
		t.Fatalf("expected file pin to open TabFile %q, got %+v", expEntry.RelPath, cur)
	}
	// 3) Box pin -> opens TabWorkbench directly to Cryo Box.
	for _, hp := range sh.HomePins {
		if hp.ID == boxPin.ID {
			sh.OnOpenHomePin(hp)
			break
		}
	}
	if cur := sh.ActiveTab(); cur == nil || cur.Kind != shell.TabWorkbench {
		t.Fatalf("expected box pin to open TabWorkbench, got %+v", cur)
	}
	if a.tools.Active != tools.ToolPantry {
		t.Fatalf("expected ToolPantry active for box pin, got %v", a.tools.Active)
	}
	// 4) Tool pin -> opens TabWorkbench directly to dilution mastermix.
	for _, hp := range sh.HomePins {
		if hp.ID == toolPin.ID {
			sh.OnOpenHomePin(hp)
			break
		}
	}
	if a.tools.Active != tools.ToolDilution || a.tools.BenchCalc.Mode != 3 {
		t.Fatalf("expected ToolDilution mode=3 (mastermix), got active=%v mode=%d", a.tools.Active, a.tools.BenchCalc.Mode)
	}

	// Rename file -> HomePin target and live display label update automatically.
	sh.OnVaultRename(expEntry.RelPath, "CCK8 药敏复测")
	if sh.HomePins[0].Target != "ProjA/CCK8 药敏复测.asterml" || sh.HomePins[0].Label != "CCK8 药敏复测" {
		t.Fatalf("expected renamed pin sync, got %+v", sh.HomePins[0])
	}

	// Trash -> Status="trashed"; Restore -> Status="".
	sh.OnVaultDelete(sh.HomePins[0].Target)
	if sh.HomePins[0].Status != "trashed" {
		t.Fatalf("expected trashed pin status after delete, got %+v", sh.HomePins[0])
	}
	trashItems := a.vault.ListTrash()
	if len(trashItems) == 0 {
		t.Fatal("expected trash item after delete")
	}
	sh.OnVaultRestoreTrash(trashItems[0].TrashName)
	if sh.HomePins[0].Status != "" {
		t.Fatalf("expected active pin status after restore, got %+v", sh.HomePins[0])
	}

	// Remove pin via OnRemoveHomePin.
	removeID := sh.HomePins[0].ID
	sh.OnRemoveHomePin(removeID)
	if len(sh.HomePins) != 3 {
		t.Fatalf("expected 3 pins after OnRemoveHomePin, got %d", len(sh.HomePins))
	}
}

func TestV1HomeIntegrationWorkbenchRoutingDraftsAndWriteback(t *testing.T) {
	vRoot := t.TempDir()
	a, sh := newWiredV1HomeIntegrationApp(t, vRoot)

	expSrc := "---\nasterml: \"2.1\"\ntitle: 回写目标实验\nscheduled_date: \"2026-12-07\"\nstage: planned\n---\n\n```asterlab\nkind: step\nid: step-1\nschema: 1\ntitle: 01 配液与加样\n```\n"
	expEntry, err := a.vault.CreateExperiment("Assays", "回写目标实验", "2026-12-07", expSrc)
	if err != nil {
		t.Fatalf("CreateExperiment: %v", err)
	}
	a.refreshVaultTreeAndCalendar()

	// 1. Opening Workbench from Home clears any bound WritebackTarget and routes to each tool.
	sh.OpenHomeTab()
	sh.OpenWorkbench("plate", "plate-96")
	if cur := sh.ActiveTab(); cur == nil || cur.Kind != shell.TabWorkbench {
		t.Fatalf("expected TabWorkbench active, got %+v", cur)
	}
	if a.tools.Active != tools.ToolPlate || a.tools.HasExplicitWritebackTarget() {
		t.Fatalf("expected ToolPlate with cleared WritebackTarget from Home, active=%v target=%+v", a.tools.Active, a.tools.WritebackTarget)
	}

	// Mutate drafts across tools and verify drafts are preserved when switching tools/tabs.
	a.tools.BenchCalc.DilFinalVal = "77.5"
	a.tools.PantryName = "Draft Vancomycin"
	sh.OpenWorkbench("dilution", "molar")
	if a.tools.Active != tools.ToolDilution || a.tools.BenchCalc.Mode != 0 {
		t.Fatalf("expected ToolDilution mode=0, got active=%v mode=%d", a.tools.Active, a.tools.BenchCalc.Mode)
	}
	sh.OpenWorkbench("sop", "sop-rt-qpcr")
	if a.tools.Active != tools.ToolSOP || a.tools.ActiveSOPID != "sop-rt-qpcr" {
		t.Fatalf("expected ToolSOP sop-rt-qpcr, got active=%v sop=%q", a.tools.Active, a.tools.ActiveSOPID)
	}
	if a.tools.BenchCalc.DilFinalVal != "77.5" || a.tools.PantryName != "Draft Vancomycin" {
		t.Fatalf("drafts lost across tool switches: calc=%q pantry=%q", a.tools.BenchCalc.DilFinalVal, a.tools.PantryName)
	}

	// Render TabWorkbench on desktop and verify tools.View renders「参考示例」cleanly.
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView(c)
	}, 1360, 880)
	tt.Frame()
	if !tt.HasText("参考示例") || !tt.HasText("资料与工具") {
		t.Fatalf("expected TabWorkbench to render tools.View with 参考示例, texts=%v", tt.Texts())
	}

	// 2. Opening Workbench from an open experiment tab automatically sets WritebackTarget.
	a.openVaultFileInActivePane(expEntry.RelPath, expEntry.Title)
	sh.OpenWorkbench("dilution", "dilution")
	if !a.tools.HasExplicitWritebackTarget() || a.tools.WritebackTarget.DocumentPath != expEntry.RelPath {
		t.Fatalf("expected WritebackTarget bound to %q when launched from TabFile, got %+v", expEntry.RelPath, a.tools.WritebackTarget)
	}

	// Verify ListWritebackTargets enumerates vault .asterml files and steps.
	targets := a.tools.Callbacks.ListWritebackTargets()
	foundTarget := false
	stepID := ""
	for _, tgt := range targets {
		if tgt.RelPath == expEntry.RelPath && len(tgt.Steps) == 1 && strings.HasPrefix(tgt.Steps[0].ID, "step-1") {
			foundTarget = true
			stepID = tgt.Steps[0].ID
			break
		}
	}
	if !foundTarget {
		t.Fatalf("expected ListWritebackTargets to include %q with step-1*, got %+v", expEntry.RelPath, targets)
	}

	// 3. Failure retry: missing target returns error & preserves PendingWriteback; retrying with valid target commits via astercmd.
	calcBlock := map[string]any{
		"kind":  "calculator",
		"id":    "wb-calc-1",
		"title": "集成回写稀释计算",
		"mode":  "dilution",
		"stock": map[string]any{"value": 100.0, "unit": "mg/mL"},
		"target": map[string]any{
			"value": 10.0,
			"unit":  "mg/mL",
		},
		"final_volume": map[string]any{"value": 500.0, "unit": "uL"},
	}
	a.tools.SelectWritebackTargetDoc("missing/nonexistent.asterml", stepID, "", tools.WritebackModeInsert)
	if _, err := a.tools.PrepareBenchBlockWriteback("集成回写稀释计算", calcBlock); err != nil {
		t.Fatalf("PrepareBenchBlockWriteback: %v", err)
	}
	if err := a.tools.ConfirmWriteback(); err == nil {
		t.Fatal("expected ConfirmWriteback on missing file to fail")
	}
	if a.tools.PendingWriteback == nil {
		t.Fatal("expected PendingWriteback to be retained on failure for retry")
	}

	// Retry onto explicit DocumentPath + stepID while TabWorkbench remains active.
	a.tools.SelectWritebackTargetDoc(expEntry.RelPath, stepID, "", tools.WritebackModeInsert)
	if err := a.tools.ConfirmWriteback(); err != nil {
		t.Fatalf("ConfirmWriteback retry failed: %v", err)
	}
	if a.tools.PendingWriteback != nil {
		t.Fatal("expected PendingWriteback cleared after successful commit")
	}

	// Verify block was persisted into stepID on disk.
	afterBytes, err := os.ReadFile(a.vault.AbsPath(expEntry.RelPath))
	if err != nil {
		t.Fatalf("read written-back experiment: %v", err)
	}
	if !strings.Contains(string(afterBytes), "集成回写稀释计算") || !strings.Contains(string(afterBytes), "wb-calc-1") {
		t.Fatalf("expected written-back calculator block in .asterml on disk, got:\n%s", string(afterBytes))
	}

	// 4. Plate writeback commits plate + synced groups into explicit DocumentPath + stepID.
	sh.OpenWorkbench("plate", "plate-96")
	a.tools.SetWritebackTarget(tools.ToolWritebackTarget{
		DocumentPath: expEntry.RelPath,
		StepID:       stepID,
		Mode:         tools.WritebackModeInsert,
	})
	if _, err := a.tools.PreparePlateWriteback(); err != nil {
		t.Fatalf("PreparePlateWriteback: %v", err)
	}
	if err := a.tools.ConfirmWriteback(); err != nil {
		t.Fatalf("ConfirmWriteback plate failed: %v", err)
	}
	afterPlateBytes, err := os.ReadFile(a.vault.AbsPath(expEntry.RelPath))
	if err != nil {
		t.Fatalf("read experiment after plate writeback: %v", err)
	}
	parsedDoc, err := asterdoc.Parse(string(afterPlateBytes))
	if err != nil {
		t.Fatalf("parse experiment after plate writeback: %v", err)
	}
	hasPlate := false
	for _, m := range parsedDoc.Modules {
		if m.Kind == "step" && m.ID == stepID {
			if rawBlocks, ok := m.Data["blocks"].([]any); ok {
				for _, rb := range rawBlocks {
					if bm, ok := rb.(map[string]any); ok && bm["kind"] == "plate" {
						hasPlate = true
					}
				}
			}
		}
	}
	if !hasPlate {
		t.Fatalf("expected plate block inserted into %q, got:\n%s", stepID, string(afterPlateBytes))
	}
}
