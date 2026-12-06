package main

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/astercmd"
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
	sh.OnSelectOutlineStep = func(stepID string) {
		a.designSelected = stepID
		a.scrollToStepID = stepID
		if tab := sh.ActiveTab(); tab != nil && tab.Kind == shell.TabFile && tab.FilePath != "" {
			a.setDocSelectedStep(tab.FilePath, stepID)
		}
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

func TestV1HomeIntegrationSplitPaneABWritebackIsolation(t *testing.T) {
	vRoot := t.TempDir()
	a, sh := newWiredV1HomeIntegrationApp(t, vRoot)

	srcA := "---\nasterml: \"2.1\"\ntitle: 实验 A\nscheduled_date: \"2026-12-07\"\nstage: planned\n---\n\n```asterlab\nkind: step\nid: step-1\nschema: 1\ntitle: 01 细胞接种\n```\n\n```asterlab\nkind: step\nid: step-2\nschema: 1\ntitle: 02 加药排板\n```\n"
	srcB := "---\nasterml: \"2.1\"\ntitle: 实验 B\nscheduled_date: \"2026-12-07\"\nstage: planned\n---\n\n```asterlab\nkind: step\nid: step-1\nschema: 1\ntitle: 01 B步骤一\n```\n\n```asterlab\nkind: step\nid: step-2\nschema: 1\ntitle: 02 B步骤二\n```\n"
	expA, err := a.vault.CreateExperiment("ProjA", "实验 A", "2026-12-07", srcA)
	if err != nil {
		t.Fatalf("CreateExperiment A: %v", err)
	}
	expB, err := a.vault.CreateExperiment("ProjB", "实验 B", "2026-12-07", srcB)
	if err != nil {
		t.Fatalf("CreateExperiment B: %v", err)
	}
	a.refreshVaultTreeAndCalendar()

	// Open A in pane 1, split pane right to open B in pane 2.
	a.openVaultFileInActivePane(expA.RelPath, expA.Title)
	pane1 := sh.ActivePane()
	if pane1 == nil {
		t.Fatal("expected pane 1")
	}
	tabAID := pane1.ActiveTabID
	sh.SplitPaneWithTab(pane1.ID, shell.WorkspaceTab{
		Kind:     shell.TabFile,
		FilePath: expB.RelPath,
		Title:    expB.Title,
		Mode:     shell.ModeEdit,
	}, "right")
	if sh.RootPane == nil || sh.RootPane.First == nil || sh.RootPane.Second == nil {
		t.Fatalf("expected split panes, got %+v", sh.RootPane)
	}
	pane1ID := sh.RootPane.First.ID
	pane2ID := sh.RootPane.Second.ID
	tabBID := sh.RootPane.Second.ActiveTabID

	// Select step-1 in B first, then switch back to A and select step-2 in A.
	docAInit, err := a.docStore.Open(expA.RelPath)
	if err != nil {
		t.Fatalf("open A: %v", err)
	}
	var stepA1, stepA2 string
	for _, m := range docAInit.Parsed.Modules {
		if m.Kind == "step" {
			if strings.HasPrefix(m.ID, "step-1") {
				stepA1 = m.ID
			} else if strings.HasPrefix(m.ID, "step-2") {
				stepA2 = m.ID
			}
		}
	}
	docBInit, err := a.docStore.Open(expB.RelPath)
	if err != nil {
		t.Fatalf("open B: %v", err)
	}
	var stepB1 string
	for _, m := range docBInit.Parsed.Modules {
		if m.Kind == "step" && strings.HasPrefix(m.ID, "step-1") {
			stepB1 = m.ID
			break
		}
	}
	if stepA1 == "" || stepA2 == "" || stepB1 == "" {
		t.Fatalf("expected instantiated step IDs, got A=(%q,%q) B=%q", stepA1, stepA2, stepB1)
	}
	origBBytes, err := os.ReadFile(a.vault.AbsPath(expB.RelPath))
	if err != nil {
		t.Fatalf("read orig B: %v", err)
	}

	sh.OnSelectOutlineStep(stepB1)
	sh.SwitchTabInPane(pane1ID, tabAID, true)
	sh.OnSelectOutlineStep(stepA2)

	// Launch plate tool from A step 2.
	sh.OpenWorkbench("plate", "plate-96")
	if a.tools.WritebackTarget.DocumentPath != expA.RelPath || a.tools.WritebackTarget.StepID != stepA2 {
		t.Fatalf("expected WritebackTarget bound to A %q, got %+v", stepA2, a.tools.WritebackTarget)
	}
	if a.tools.WritebackTarget.ExpectedDocHash == "" {
		t.Fatalf("expected ExpectedDocHash captured on bind, got %+v", a.tools.WritebackTarget)
	}
	wbTab := sh.ActiveTab()
	if wbTab == nil || wbTab.Kind != shell.TabWorkbench {
		t.Fatalf("expected TabWorkbench active, got %+v", wbTab)
	}

	// Switch to B in pane 2 and mutate B's step selection (a.designSelected = stepB1).
	sh.SwitchTabInPane(pane2ID, tabBID, true)
	sh.OnSelectOutlineStep(stepB1)

	// Return to the tool tab (must NOT overwrite bound target with B / stepB1).
	sh.SwitchTab(wbTab.ID, true)
	if a.tools.WritebackTarget.DocumentPath != expA.RelPath || a.tools.WritebackTarget.StepID != stepA2 {
		t.Fatalf("returning to tool overwrote target! got %+v", a.tools.WritebackTarget)
	}

	// Annotate wells and commit writeback.
	a.tools.SelectPlateWells([]string{"A1", "A2"})
	if err := a.tools.AnnotateSelectedWells("处理组A"); err != nil {
		t.Fatalf("AnnotateSelectedWells: %v", err)
	}
	if _, err := a.tools.PreparePlateWriteback(); err != nil {
		t.Fatalf("PreparePlateWriteback: %v", err)
	}
	if err := a.tools.ConfirmWriteback(); err != nil {
		t.Fatalf("ConfirmWriteback: %v", err)
	}

	// Verify plate written ONLY to A step-2, while A step-1 and B remain untouched.
	afterA, err := os.ReadFile(a.vault.AbsPath(expA.RelPath))
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	docA, err := asterdoc.Parse(string(afterA))
	if err != nil {
		t.Fatalf("parse A: %v", err)
	}
	step1Plates, step2Plates := 0, 0
	for _, m := range docA.Modules {
		if m.Kind != "step" {
			continue
		}
		rawBlocks, _ := m.Data["blocks"].([]any)
		for _, rb := range rawBlocks {
			if bm, ok := rb.(map[string]any); ok && bm["kind"] == "plate" {
				if m.ID == stepA1 {
					step1Plates++
				} else if m.ID == stepA2 {
					step2Plates++
				}
			}
		}
	}
	if step1Plates != 0 || step2Plates != 1 {
		t.Fatalf("expected plate ONLY in A %q (step1=%d, step2=%d):\n%s", stepA2, step1Plates, step2Plates, string(afterA))
	}
	afterB, err := os.ReadFile(a.vault.AbsPath(expB.RelPath))
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if string(afterB) != string(origBBytes) {
		t.Fatalf("expected B to remain untouched, got:\n%s", string(afterB))
	}
}

func TestV1HomeIntegrationVaultSwitchWritebackIsolation(t *testing.T) {
	vRoot1 := t.TempDir()
	vRoot2 := t.TempDir()
	a, sh := newWiredV1HomeIntegrationApp(t, vRoot1)

	srcA := "---\nasterml: \"2.1\"\ntitle: Vault1 实验\nscheduled_date: \"2026-12-07\"\nstage: planned\n---\n\n```asterlab\nkind: step\nid: step-2\nschema: 1\ntitle: 02 步骤\n```\n"
	expA, err := a.vault.CreateExperiment("Proj1", "Vault1 实验", "2026-12-07", srcA)
	if err != nil {
		t.Fatalf("CreateExperiment: %v", err)
	}
	a.refreshVaultTreeAndCalendar()
	origV1, err := os.ReadFile(a.vault.AbsPath(expA.RelPath))
	if err != nil {
		t.Fatalf("read orig vault1 file: %v", err)
	}
	ldV1, err := a.docStore.Open(expA.RelPath)
	if err != nil {
		t.Fatalf("open vault1 doc: %v", err)
	}
	stepV1 := ldV1.Parsed.Modules[0].ID

	a.openVaultIntentInActivePane(shell.OpenExperimentIntent{
		FilePath: expA.RelPath,
		Title:    expA.Title,
		StepID:   stepV1,
		Mode:     shell.OpenModeEdit,
	})
	sh.OpenWorkbench("plate", "plate-96")
	a.tools.SelectPlateWells([]string{"B1"})
	if err := a.tools.AnnotateSelectedWells("Vault1组"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.tools.PreparePlateWriteback(); err != nil {
		t.Fatal(err)
	}
	if !a.tools.HasExplicitWritebackTarget() || a.tools.PendingWriteback == nil || !a.tools.WritebackConfirmOpen {
		t.Fatalf("expected bound target and pending writeback before vault switch")
	}

	// Switch to Vault 2 -> must wipe WritebackTarget, PendingWriteback, and step selection.
	if err := a.switchVaultRootErr(vRoot2); err != nil {
		t.Fatalf("switchVaultRootErr(vRoot2): %v", err)
	}
	if a.tools.HasExplicitWritebackTarget() || a.tools.PendingWriteback != nil || a.tools.WritebackConfirmOpen {
		t.Fatalf("expected WritebackTarget & PendingWriteback cleared on vault switch, target=%+v pending=%+v", a.tools.WritebackTarget, a.tools.PendingWriteback)
	}
	if a.designSelected != "" || a.writebackBoundFromTab {
		t.Fatalf("expected designSelected & writebackBoundFromTab cleared, got sel=%q bound=%v", a.designSelected, a.writebackBoundFromTab)
	}
	if err := a.tools.ConfirmWriteback(); err == nil {
		t.Fatal("expected ConfirmWriteback after vault switch to fail with no pending writeback")
	}
	afterV1, err := os.ReadFile(vRoot1 + "/" + expA.RelPath)
	if err != nil {
		t.Fatalf("read vault1 file: %v", err)
	}
	if string(afterV1) != string(origV1) {
		t.Fatalf("vault1 file should remain untouched after vault switch, got:\n%s", string(afterV1))
	}
}

func TestV1HomeIntegrationTargetFileClosedHandling(t *testing.T) {
	vRoot := t.TempDir()
	a, sh := newWiredV1HomeIntegrationApp(t, vRoot)

	srcA := "---\nasterml: \"2.1\"\ntitle: 将被关闭的实验\nscheduled_date: \"2026-12-07\"\nstage: planned\n---\n\n```asterlab\nkind: step\nid: step-1\nschema: 1\ntitle: 01 步骤\n```\n"
	expA, err := a.vault.CreateExperiment("ProjA", "将被关闭的实验", "2026-12-07", srcA)
	if err != nil {
		t.Fatalf("CreateExperiment: %v", err)
	}
	a.refreshVaultTreeAndCalendar()
	origA, err := os.ReadFile(a.vault.AbsPath(expA.RelPath))
	if err != nil {
		t.Fatal(err)
	}

	a.openVaultFileInActivePane(expA.RelPath, expA.Title)
	pane := sh.ActivePane()
	if pane == nil {
		t.Fatal("expected active pane")
	}
	tabAID := pane.ActiveTabID
	sh.OpenWorkbench("plate", "plate-96")
	if !a.tools.HasExplicitWritebackTarget() || a.tools.WritebackTarget.DocumentPath != expA.RelPath {
		t.Fatalf("expected WritebackTarget bound to %q, got %+v", expA.RelPath, a.tools.WritebackTarget)
	}
	wbTab := sh.ActiveTab()
	if _, err := a.tools.PreparePlateWriteback(); err != nil {
		t.Fatal(err)
	}

	// Close A's tab while Workbench is open -> clears tab-bound WritebackTarget and PendingWriteback,
	// and must NOT re-bind to the closed file A.
	sh.CloseTab(tabAID)
	if a.tools.HasExplicitWritebackTarget() || a.tools.PendingWriteback != nil {
		t.Fatalf("expected WritebackTarget & PendingWriteback cleared when target file closed, got target=%+v pending=%+v", a.tools.WritebackTarget, a.tools.PendingWriteback)
	}

	// Re-focusing Workbench and trying to prepare+confirm writeback must refuse silent write without target doc.
	sh.SwitchTab(wbTab.ID, true)
	if a.tools.HasExplicitWritebackTarget() {
		t.Fatalf("must not re-bind closed file %q, got %+v", expA.RelPath, a.tools.WritebackTarget)
	}
	if _, err := a.tools.PreparePlateWriteback(); err != nil {
		t.Fatal(err)
	}
	if err := a.tools.ConfirmWriteback(); err == nil {
		t.Fatal("expected ConfirmWriteback without open target doc to fail cleanly")
	}
	afterA, err := os.ReadFile(a.vault.AbsPath(expA.RelPath))
	if err != nil {
		t.Fatal(err)
	}
	if string(afterA) != string(origA) {
		t.Fatalf("closed target file must not be modified, got:\n%s", string(afterA))
	}
}

func TestV1HomeIntegrationTargetStepDeletedAndAnchorMissingRejection(t *testing.T) {
	vRoot := t.TempDir()
	a, _ := newWiredV1HomeIntegrationApp(t, vRoot)

	src := `---
asterml: "2.1"
title: 锚点与步骤校验实验
scheduled_date: "2026-12-07"
stage: planned
---

` + "```asterlab" + `
kind: step
id: step-1
schema: 1
title: 01 配液步骤
blocks:
  - kind: prose
    id: blk-first
    schema: 1
    body: 第一段说明
  - kind: param_table
    id: blk-second
    schema: 1
    title: 原参数表
    rows:
      - key: temp
        label: 温度
        value: 37
        unit: Cel
` + "```" + `

` + "```asterlab" + `
kind: step
id: step-2
schema: 1
title: 02 孵育步骤
blocks:
  - kind: timer
    id: blk-other-step
    schema: 1
    title: 孵育计时
    mode: countdown
    duration:
      value: 10
      unit: min
` + "```" + `
`
	exp, err := a.vault.CreateExperiment("ProjA", "锚点与步骤校验实验", "2026-12-07", src)
	if err != nil {
		t.Fatalf("CreateExperiment: %v", err)
	}
	a.refreshVaultTreeAndCalendar()
	ldInit, err := a.docStore.Open(exp.RelPath)
	if err != nil {
		t.Fatalf("open exp: %v", err)
	}
	if ldInit.Parsed == nil {
		t.Fatalf("parse exp: %v", ldInit.ParseErr)
	}
	var step1ID, step2ID, blkFirstID, blkSecondID, blkOtherID string
	for _, m := range ldInit.Parsed.Modules {
		if m.Kind != "step" {
			continue
		}
		if strings.HasPrefix(m.ID, "step-1") {
			step1ID = m.ID
		} else if strings.HasPrefix(m.ID, "step-2") {
			step2ID = m.ID
		}
		if rawBlocks, ok := m.Data["blocks"].([]any); ok {
			for _, rb := range rawBlocks {
				if bm, ok := rb.(map[string]any); ok {
					bid, _ := bm["id"].(string)
					switch {
					case strings.HasPrefix(bid, "blk-first"):
						blkFirstID = bid
					case strings.HasPrefix(bid, "blk-second"):
						blkSecondID = bid
					case strings.HasPrefix(bid, "blk-other-step"):
						blkOtherID = bid
					}
				}
			}
		}
	}
	if step1ID == "" || step2ID == "" || blkFirstID == "" || blkSecondID == "" || blkOtherID == "" {
		t.Fatalf("missing instantiated IDs: steps=(%q,%q) blks=(%q,%q,%q)", step1ID, step2ID, blkFirstID, blkSecondID, blkOtherID)
	}

	calcBlock := map[string]any{
		"kind":  "calculator",
		"id":    "blk-inserted-calc",
		"title": "锚点插入计算器",
		"mode":  "dilution",
		"stock": map[string]any{"value": 100.0, "unit": "mg/mL"},
		"target": map[string]any{
			"value": 10.0,
			"unit":  "mg/mL",
		},
		"final_volume": map[string]any{"value": 500.0, "unit": "uL"},
	}

	// 1. Deleted/missing target step must be rejected cleanly and retain PendingWriteback.
	a.tools.SetWritebackTarget(tools.ToolWritebackTarget{
		DocumentPath: exp.RelPath,
		StepID:       "step-deleted-999",
		Mode:         tools.WritebackModeInsert,
	})
	if _, err := a.tools.PrepareBenchBlockWriteback("锚点插入计算器", calcBlock); err != nil {
		t.Fatal(err)
	}
	if err := a.tools.ConfirmWriteback(); err == nil {
		t.Fatal("expected deleted step rejection")
	}
	if a.tools.PendingWriteback == nil {
		t.Fatal("expected PendingWriteback retained on step-deleted rejection")
	}

	// 2. Specified AnchorID missing in insert mode must fail cleanly (never blindly append!).
	a.tools.SetWritebackTarget(tools.ToolWritebackTarget{
		DocumentPath: exp.RelPath,
		StepID:       step1ID,
		AnchorID:     "missing-anchor-xyz",
		Mode:         tools.WritebackModeInsert,
	})
	if _, err := a.tools.PrepareBenchBlockWriteback("锚点插入计算器", calcBlock); err != nil {
		t.Fatal(err)
	}
	if err := a.tools.ConfirmWriteback(); err == nil {
		t.Fatal("expected missing AnchorID rejection in insert mode")
	}
	if a.tools.PendingWriteback == nil {
		t.Fatal("expected PendingWriteback retained on AnchorID-missing rejection")
	}

	// 3. AnchorID belonging to step-2 while StepID is step-1 must fail cleanly.
	a.tools.SetWritebackTarget(tools.ToolWritebackTarget{
		DocumentPath: exp.RelPath,
		StepID:       step1ID,
		AnchorID:     blkOtherID,
		Mode:         tools.WritebackModeInsert,
	})
	if _, err := a.tools.PrepareBenchBlockWriteback("锚点插入计算器", calcBlock); err != nil {
		t.Fatal(err)
	}
	if err := a.tools.ConfirmWriteback(); err == nil {
		t.Fatal("expected cross-step AnchorID rejection")
	}

	// 4. Valid AnchorID (blk-first in step-1) inserts immediately AFTER blk-first (before blk-second).
	a.tools.SetWritebackTarget(tools.ToolWritebackTarget{
		DocumentPath: exp.RelPath,
		StepID:       step1ID,
		AnchorID:     blkFirstID,
		Mode:         tools.WritebackModeInsert,
	})
	if _, err := a.tools.PrepareBenchBlockWriteback("锚点插入计算器", calcBlock); err != nil {
		t.Fatal(err)
	}
	if err := a.tools.ConfirmWriteback(); err != nil {
		t.Fatalf("valid AnchorID insert failed: %v", err)
	}
	afterBytes, err := os.ReadFile(a.vault.AbsPath(exp.RelPath))
	if err != nil {
		t.Fatal(err)
	}
	parsedDoc, err := asterdoc.Parse(string(afterBytes))
	if err != nil {
		t.Fatal(err)
	}
	var step1IDs []string
	for _, m := range parsedDoc.Modules {
		if m.Kind == "step" && m.ID == step1ID {
			if rawBlocks, ok := m.Data["blocks"].([]any); ok {
				for _, rb := range rawBlocks {
					if bm, ok := rb.(map[string]any); ok {
						step1IDs = append(step1IDs, bm["id"].(string))
					}
				}
			}
		}
	}
	if len(step1IDs) != 3 || step1IDs[0] != blkFirstID || step1IDs[1] != "blk-inserted-calc" || step1IDs[2] != blkSecondID {
		t.Fatalf("expected blk-inserted-calc immediately after %q, got order=%v", blkFirstID, step1IDs)
	}

	// 5. Update mode verifies Kind, Schema, and owning StepID match.
	liveHash := astercmd.DocumentHash(string(afterBytes))
	// 5a. Kind mismatch (blk-second is param_table, payload is calculator)
	a.tools.SetWritebackTarget(tools.ToolWritebackTarget{
		DocumentPath:    exp.RelPath,
		StepID:          step1ID,
		AnchorID:        blkSecondID,
		Mode:            tools.WritebackModeUpdate,
		ExpectedDocHash: liveHash,
		TargetKind:      "param_table",
		TargetSchema:    1,
	})
	if _, err := a.tools.PrepareBenchBlockWriteback("错类型更新", calcBlock); err != nil {
		t.Fatal(err)
	}
	if err := a.tools.ConfirmWriteback(); err == nil {
		t.Fatal("expected Kind mismatch rejection in update mode")
	}

	// 5b. Schema mismatch (TargetSchema=2 vs actual v1)
	calcV2 := map[string]any{
		"kind":   "calculator",
		"id":     "blk-inserted-calc",
		"schema": 2,
		"title":  "错版本更新",
	}
	a.tools.SetWritebackTarget(tools.ToolWritebackTarget{
		DocumentPath:    exp.RelPath,
		StepID:          step1ID,
		AnchorID:        "blk-inserted-calc",
		Mode:            tools.WritebackModeUpdate,
		ExpectedDocHash: liveHash,
		TargetKind:      "calculator",
		TargetSchema:    2,
	})
	if _, err := a.tools.PrepareBenchBlockWriteback("错版本更新", calcV2); err != nil {
		t.Fatal(err)
	}
	if err := a.tools.ConfirmWriteback(); err == nil {
		t.Fatal("expected Schema mismatch rejection in update mode")
	}

	// 5c. Owning StepID mismatch (blk-inserted-calc belongs to step-1, not step-2)
	a.tools.SetWritebackTarget(tools.ToolWritebackTarget{
		DocumentPath:    exp.RelPath,
		StepID:          step2ID,
		AnchorID:        "blk-inserted-calc",
		Mode:            tools.WritebackModeUpdate,
		ExpectedDocHash: liveHash,
		TargetKind:      "calculator",
		TargetSchema:    1,
	})
	if _, err := a.tools.PrepareBenchBlockWriteback("错步骤更新", calcBlock); err != nil {
		t.Fatal(err)
	}
	if err := a.tools.ConfirmWriteback(); err == nil {
		t.Fatal("expected owning StepID mismatch rejection in update mode")
	}
}

func TestV1HomeIntegrationConcurrentHashAndPlateGroupConflictRejection(t *testing.T) {
	vRoot := t.TempDir()
	a, sh := newWiredV1HomeIntegrationApp(t, vRoot)

	src := `---
asterml: "2.1"
title: 并发与分组冲突测试
scheduled_date: "2026-12-07"
stage: planned
---

` + "```asterlab" + `
kind: group_table
id: groups-main
schema: 1
title: 实验分组
rows:
  - id: grp-ctrl
    name: 对照组 (PBS)
    role: control
` + "```" + `

` + "```asterlab" + `
kind: step
id: step-1
schema: 1
title: 01 排板步骤
blocks:
  - kind: plate
    id: plate-target
    schema: 1
    title: 原孔板
    format: 96
    groups:
      grp-ctrl: ["A1"]
` + "```" + `
`
	exp, err := a.vault.CreateExperiment("ProjA", "并发与分组冲突测试", "2026-12-07", src)
	if err != nil {
		t.Fatalf("CreateExperiment: %v", err)
	}
	a.refreshVaultTreeAndCalendar()
	origBytes, err := os.ReadFile(a.vault.AbsPath(exp.RelPath))
	if err != nil {
		t.Fatal(err)
	}
	ldExp, err := a.docStore.Open(exp.RelPath)
	if err != nil {
		t.Fatal(err)
	}
	var targetStepID, targetPlateID string
	for _, m := range ldExp.Parsed.Modules {
		if m.Kind == "step" && strings.HasPrefix(m.ID, "step-1") {
			targetStepID = m.ID
			if rawBlocks, ok := m.Data["blocks"].([]any); ok {
				for _, rb := range rawBlocks {
					if bm, ok := rb.(map[string]any); ok && bm["kind"] == "plate" {
						targetPlateID, _ = bm["id"].(string)
					}
				}
			}
		}
	}
	if targetStepID == "" || targetPlateID == "" {
		t.Fatalf("expected instantiated step/plate IDs, got step=%q plate=%q", targetStepID, targetPlateID)
	}

	// 1. Concurrent modification (ExpectedDocHash mismatch) in update mode.
	origHash := astercmd.DocumentHash(string(origBytes))
	sh.OpenWorkbench("plate", "plate-96")
	a.tools.SelectPlateWells([]string{"A1", "A2"})
	if err := a.tools.AnnotateSelectedWells("新增给药组"); err != nil {
		t.Fatal(err)
	}
	a.tools.SetWritebackTarget(tools.ToolWritebackTarget{
		DocumentPath:    exp.RelPath,
		StepID:          targetStepID,
		AnchorID:        targetPlateID,
		Mode:            tools.WritebackModeUpdate,
		ExpectedDocHash: origHash,
		TargetKind:      "plate",
		TargetSchema:    1,
	})
	if _, err := a.tools.PreparePlateWriteback(); err != nil {
		t.Fatal(err)
	}

	// Simulate concurrent external edit on disk before ConfirmWriteback.
	concurrentSrc := strings.Replace(string(origBytes), "原孔板", "被并发编辑的孔板", 1)
	if err := os.WriteFile(a.vault.AbsPath(exp.RelPath), []byte(concurrentSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	err = a.tools.ConfirmWriteback()
	if err == nil {
		t.Fatal("expected ExpectedDocHash mismatch rejection")
	}
	if !strings.Contains(err.Error(), "重新加载") && !strings.Contains(err.Error(), "并发") {
		t.Fatalf("expected explicit reload/conflict error message, got: %v", err)
	}
	if a.tools.PendingWriteback == nil || !a.tools.WritebackConfirmOpen {
		t.Fatal("expected PendingWriteback retained on concurrent hash mismatch")
	}

	// Reloading target hash resolves the stale hash and allows retry to succeed.
	if !a.tools.ReloadWritebackTargetHash() {
		t.Fatal("expected ReloadWritebackTargetHash to refresh live hash")
	}
	if err := a.tools.ConfirmWriteback(); err != nil {
		t.Fatalf("ConfirmWriteback retry after reload failed: %v", err)
	}

	// 2. Plate group conflict guard: source plate group ID matches target group ID ("grp-ctrl")
	//    with conflicting scientific name or role -> must refuse silent merge!
	conflictDocSrc := `---
asterml: "2.1"
title: 冲突孔板目标
scheduled_date: "2026-12-07"
stage: planned
---

` + "```asterlab" + `
kind: group_table
id: groups-conflict
schema: 1
title: 实验分组
rows:
  - id: grp-ctrl
    name: 对照组 (PBS)
    role: control
` + "```" + `

` + "```asterlab" + `
kind: step
id: step-1
schema: 1
title: 01 排板
` + "```" + `
`
	expConflict, err := a.vault.CreateExperiment("ProjA", "冲突孔板目标", "2026-12-07", conflictDocSrc)
	if err != nil {
		t.Fatalf("CreateExperiment conflict: %v", err)
	}
	a.refreshVaultTreeAndCalendar()
	origConflictBytes, err := os.ReadFile(a.vault.AbsPath(expConflict.RelPath))
	if err != nil {
		t.Fatal(err)
	}
	ldConflict, err := a.docStore.Open(expConflict.RelPath)
	if err != nil {
		t.Fatal(err)
	}
	var conflictStepID string
	for _, m := range ldConflict.Parsed.Modules {
		if m.Kind == "step" {
			conflictStepID = m.ID
			break
		}
	}

	conflictPlateSource := "```asterlab\nkind: group\nid: grp-ctrl\nschema: 1\nname: 实验给药组\nrole: treatment\n```\n\n```asterlab\nkind: plate\nid: plate-studio\nschema: 1\ntitle: 冲突测试孔板\nformat: 96\ngroups:\n  grp-ctrl:\n    - A1\n    - A2\n```\n"
	err = a.writebackToTarget(tools.ToolWritebackTarget{
		DocumentPath: expConflict.RelPath,
		StepID:       conflictStepID,
		Mode:         tools.WritebackModeInsert,
	}, tools.WritebackPreview{
		PayloadKind: tools.WritebackPayloadPlate,
		PlateSource: conflictPlateSource,
		PlateID:     "plate-studio",
	})
	if err == nil {
		t.Fatal("expected plate group conflict error when grp-ctrl name/role differs")
	}
	if !strings.Contains(err.Error(), "grp-ctrl") || !strings.Contains(err.Error(), "冲突") {
		t.Fatalf("expected explicit group conflict message mentioning grp-ctrl, got: %v", err)
	}

	// Also verify same name + conflicting role is rejected.
	roleConflictPlateSource := "```asterlab\nkind: group\nid: grp-ctrl\nschema: 1\nname: 对照组 (PBS)\nrole: treatment\n```\n\n```asterlab\nkind: plate\nid: plate-studio\nschema: 1\ntitle: 角色冲突测试孔板\nformat: 96\ngroups:\n  grp-ctrl:\n    - A1\n```\n"
	err = a.writebackToTarget(tools.ToolWritebackTarget{
		DocumentPath: expConflict.RelPath,
		StepID:       conflictStepID,
		Mode:         tools.WritebackModeInsert,
	}, tools.WritebackPreview{
		PayloadKind: tools.WritebackPayloadPlate,
		PlateSource: roleConflictPlateSource,
		PlateID:     "plate-studio",
	})
	if err == nil {
		t.Fatal("expected plate group role conflict error")
	}

	// Verify target document remained completely untouched after both rejected attempts.
	afterConflict, err := os.ReadFile(a.vault.AbsPath(expConflict.RelPath))
	if err != nil {
		t.Fatal(err)
	}
	if string(afterConflict) != string(origConflictBytes) {
		t.Fatalf("expected target doc untouched on group conflict rejection, got:\n%s", string(afterConflict))
	}
}
