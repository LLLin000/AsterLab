package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	nousui "github.com/LLLin000/AsterNous/ui"
	"github.com/egoist/mygo/ui/editor"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/tools"
	"asterlab-mygo-prototype/internal/uikit/kit"
)

func TestSyncContinuity_ThreeSegmentLiveViewsAndEditorsKeySync(t *testing.T) {
	vRoot := filepath.Join(t.TempDir(), "ThreeSegSync")
	a, sh := newWiredFSMTestApp(t, vRoot)
	sh.OnNousInsertAsterML = a.insertNousAsterML

	srcA := "---\ntitle: ExpA\nscheduled_date: \"2026-12-27\"\nstage: planned\n---\n\n# ExpA\nInitial A\n"
	srcB := "---\ntitle: ExpB\nscheduled_date: \"2026-12-27\"\nstage: planned\n---\n\n# ExpB\nInitial B\n"
	entA, err := a.vault.CreateExperiment("Proj", "ExpA", "2026-12-27", srcA)
	if err != nil {
		t.Fatalf("CreateExperiment A: %v", err)
	}
	entB, err := a.vault.CreateExperiment("Proj", "ExpB", "2026-12-27", srcB)
	if err != nil {
		t.Fatalf("CreateExperiment B: %v", err)
	}

	ldA, err := a.docStore.Open(entA.RelPath)
	if err != nil {
		t.Fatalf("Open A: %v", err)
	}
	ldB, err := a.docStore.Open(entB.RelPath)
	if err != nil {
		t.Fatalf("Open B: %v", err)
	}

	// Verify 3-segment pipe key extraction and matching helpers.
	kA1 := "pane-1|tab-1|" + entA.RelPath
	kA2 := "pane-2|tab-2|" + entA.RelPath
	kB1 := "pane-2|tab-3|" + entB.RelPath
	if got, ok := extractRelPathFromPipeKey(kB1); !ok || got != entB.RelPath {
		t.Fatalf("extractRelPathFromPipeKey(%q) = (%q, %v), want (%q, true)", kB1, got, ok, entB.RelPath)
	}
	if !pipeKeyMatchesRelPath(kA1, entA.RelPath) || pipeKeyMatchesRelPath(kB1, entA.RelPath) {
		t.Fatalf("pipeKeyMatchesRelPath mismatch for %q / %q", kA1, kB1)
	}

	vA1 := &asterdoc.View{Doc: ldA.Parsed}
	vA2 := &asterdoc.View{Doc: ldA.Parsed}
	vB1 := &asterdoc.View{Doc: ldB.Parsed}
	a.liveViews = map[string]*asterdoc.View{
		kA1: vA1,
		kA2: vA2,
		kB1: vB1,
	}
	a.liveEditors = map[string]*editor.State{
		kA1: {Buffer: editor.NewBuffer(ldA.Source)},
		kB1: {Buffer: editor.NewBuffer(ldB.Source)},
	}
	a.liveEditorSynced = map[string]string{
		kA1: ldA.Source,
		kB1: ldB.Source,
	}

	// 1. commitDocumentEdit must fan out to ALL open 3-segment liveViews, sync 3-segment liveEditors, and bump DataRevision.
	revBefore := sh.DataRevision
	nextA := strings.Replace(ldA.Source, "Initial A", "Committed A v2", 1)
	if err := a.commitDocumentEdit(entA.RelPath, nextA, false); err != nil {
		t.Fatalf("commitDocumentEdit A: %v", err)
	}
	if sh.DataRevision <= revBefore {
		t.Fatalf("expected DataRevision bumped by commitDocumentEdit: before=%d after=%d", revBefore, sh.DataRevision)
	}
	if vA1.Doc == nil || !strings.Contains(vA1.Doc.Source, "Committed A v2") {
		t.Fatalf("expected pane-1 liveView refreshed, got %+v", vA1.Doc)
	}
	if vA2.Doc == nil || !strings.Contains(vA2.Doc.Source, "Committed A v2") {
		t.Fatalf("expected pane-2 sibling liveView refreshed, got %+v", vA2.Doc)
	}
	if got := a.liveEditors[kA1].Buffer.String(); !strings.Contains(got, "Committed A v2") {
		t.Fatalf("expected 3-segment liveEditor buffer synced, got %q", got)
	}
	if got := a.liveEditorSynced[kA1]; !strings.Contains(got, "Committed A v2") {
		t.Fatalf("expected 3-segment liveEditorSynced updated, got %q", got)
	}

	// 2. External disk mutation on sibling split-pane file B must be detected via 3-segment LastIndexByte extraction.
	extB := strings.Replace(ldB.Source, "Initial B", "External Disk B v3", 1)
	if err := os.WriteFile(a.vault.AbsPath(entB.RelPath), []byte(extB), 0o644); err != nil {
		t.Fatalf("write extB: %v", err)
	}
	future := time.Now().Add(3 * time.Second)
	_ = os.Chtimes(a.vault.AbsPath(entB.RelPath), future, future)

	a.refreshOtherOpenLiveViews(entA.RelPath)
	if !strings.Contains(ldB.Source, "External Disk B v3") {
		t.Fatalf("expected refreshOtherOpenLiveViews to extract 3-segment path and reload B, got %q", ldB.Source)
	}
	if vB1.Doc == nil || !strings.Contains(vB1.Doc.Source, "External Disk B v3") {
		t.Fatalf("expected vB1 liveView refreshed after external disk mutation")
	}
	if _, stale := a.liveEditorSynced[kB1]; stale {
		t.Fatalf("expected 3-segment liveEditorSynced[%q] cleared on resetLiveDraftCachesForFile", kB1)
	}

	// 3. External mutation refresh helper also handles 3-segment keys when relHint is empty.
	extB2 := strings.Replace(extB, "External Disk B v3", "External Disk B v4", 1)
	if err := os.WriteFile(a.vault.AbsPath(entB.RelPath), []byte(extB2), 0o644); err != nil {
		t.Fatalf("write extB2: %v", err)
	}
	future2 := future.Add(3 * time.Second)
	_ = os.Chtimes(a.vault.AbsPath(entB.RelPath), future2, future2)
	a.refreshLiveDocViewsAfterExternalMutation("")
	if !strings.Contains(ldB.Source, "External Disk B v4") || vB1.Doc == nil || !strings.Contains(vB1.Doc.Source, "External Disk B v4") {
		t.Fatalf("expected refreshLiveDocViewsAfterExternalMutation to refresh 3-segment key %q", kB1)
	}

	// 4. commitNousInsertSource must clear 3-segment draft caches and refresh open liveViews.
	a.liveEditorSynced[kA1] = "stale-cache"
	insertedA := nextA + "\n## AI Added Section\n"
	if err := a.commitNousInsertSource(entA.RelPath, insertedA); err != nil {
		t.Fatalf("commitNousInsertSource: %v", err)
	}
	if _, stale := a.liveEditorSynced[kA1]; stale {
		t.Fatalf("expected commitNousInsertSource to clear 3-segment liveEditorSynced[%q]", kA1)
	}
	if vA1.Doc == nil || !strings.Contains(vA1.Doc.Source, "AI Added Section") {
		t.Fatalf("expected commitNousInsertSource to sync open liveView")
	}

	// 5. AlwaysAskEdit opening approval modal must return ErrInsertPendingApproval so OnInsertAsterMLChecked returns false.
	a.openVaultFileInActivePane(entA.RelPath, entA.Title)
	sh.SetActiveTabMode(shell.ModeEdit)
	if err := nousui.SaveSettingsFile(vRoot, nousui.SettingsState{AlwaysAskEdit: true}); err != nil {
		t.Fatalf("SaveSettingsFile: %v", err)
	}
	err = a.insertNousAsterML("## Pending Approval Block")
	if !errors.Is(err, shell.ErrInsertPendingApproval) {
		t.Fatalf("expected ErrInsertPendingApproval when AlwaysAskEdit opens modal, got %v", err)
	}
	if a.pendingNousInsert == nil || !a.pendingNousInsert.Open {
		t.Fatalf("expected pendingNousInsert modal open")
	}
	// Pushing ErrInsertPendingApproval message with Danger tone (as asternous.go does) must normalize to ToastInfo.
	sh.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: err.Error()})
	items := sh.Toasts.Items()
	if len(items) == 0 || items[len(items)-1].Tone != kit.ToastInfo {
		t.Fatalf("expected pending approval toast tone normalized to ToastInfo, got %+v", items)
	}
}

func TestSyncContinuity_FolderRenameMoveDeleteAndHistoryContinuity(t *testing.T) {
	vRoot := filepath.Join(t.TempDir(), "FolderRenameDelete")
	a, sh := newWiredFSMTestApp(t, vRoot)

	if _, err := a.vault.CreateFolder("", "ProjOld"); err != nil {
		t.Fatalf("CreateFolder ProjOld: %v", err)
	}
	if _, err := a.vault.CreateFolder("", "Ref"); err != nil {
		t.Fatalf("CreateFolder Ref: %v", err)
	}

	childSrc := "---\ntitle: WesternBlot\nscheduled_date: \"2026-12-27\"\nstage: planned\n---\n\n# WesternBlot\nOriginal body\n"
	childEnt, err := a.vault.CreateExperiment("ProjOld", "WesternBlot", "2026-12-27", childSrc)
	if err != nil {
		t.Fatalf("CreateExperiment child: %v", err)
	}
	childStem := strings.TrimSuffix(childEnt.RelPath, filepath.Ext(childEnt.RelPath))
	refSrc := "---\ntitle: IndexRef\nscheduled_date: \"2026-12-27\"\nstage: planned\n---\n\nSee [[" + childStem + "]]\n"
	refEnt, err := a.vault.CreateExperiment("Ref", "IndexRef", "2026-12-27", refSrc)
	if err != nil {
		t.Fatalf("CreateExperiment ref: %v", err)
	}

	a.openVaultFileInActivePane(refEnt.RelPath, "IndexRef")
	a.openVaultFileInActivePane(childEnt.RelPath, "WesternBlot")
	sh.CurrentDocRelPath = childEnt.RelPath
	sh.SelectedTreePath = childEnt.RelPath

	// Load both into docStore, dirty the child buffer before folder rename, and populate 3-segment liveEditors.
	childLD, err := a.docStore.Open(childEnt.RelPath)
	if err != nil {
		t.Fatalf("Open child: %v", err)
	}
	refLD, err := a.docStore.Open(refEnt.RelPath)
	if err != nil {
		t.Fatalf("Open ref: %v", err)
	}
	childLD.ApplySourceDraft(strings.Replace(childLD.Source, "Original body", "Unsaved dirty edit before folder rename", 1))
	if !childLD.IsDirty() {
		t.Fatalf("expected childLD dirty before rename")
	}

	oldEdKey := "pane-1|tab-2|" + childEnt.RelPath
	a.liveEditors = map[string]*editor.State{oldEdKey: {Buffer: editor.NewBuffer(childLD.Source)}}
	a.liveEditorSynced = map[string]string{oldEdKey: childLD.Source}
	a.labGallery = &labGalleryState{dirty: false}
	a.filePreviewCache = map[string]cachedFilePreview{childEnt.RelPath: {}}

	revBefore := sh.DataRevision
	a.renameVaultPath("ProjOld", "ProjNew")

	newChildRel := "ProjNew/" + filepath.Base(childEnt.RelPath)
	newEdKey := "pane-1|tab-2|" + newChildRel

	// 1. Folder rename kept child tab alive with new FilePath and preserved child tab title (not folder name!).
	activeTab := sh.ActiveTab()
	if activeTab == nil || activeTab.FilePath != newChildRel {
		t.Fatalf("expected active child tab path=%q after folder rename, got %+v", newChildRel, activeTab)
	}
	if activeTab.Title != "WesternBlot" {
		t.Fatalf("expected child tab title preserved as %q after folder rename, got %q", "WesternBlot", activeTab.Title)
	}
	// 2. Navigation history, CurrentDocRelPath, and SelectedTreePath migrated to ProjNew/...
	foundHistoryNew := false
	for _, h := range sh.History {
		if strings.HasPrefix(h.FilePath, "ProjOld/") {
			t.Fatalf("stale ProjOld path remained in history after folder rename: %+v", sh.History)
		}
		if h.FilePath == newChildRel {
			foundHistoryNew = true
		}
	}
	if !foundHistoryNew {
		t.Fatalf("expected migrated history entry %q, got %+v", newChildRel, sh.History)
	}
	if sh.CurrentDocRelPath != newChildRel {
		t.Fatalf("expected CurrentDocRelPath=%q, got %q", newChildRel, sh.CurrentDocRelPath)
	}
	if sh.SelectedTreePath != newChildRel {
		t.Fatalf("expected SelectedTreePath=%q, got %q", newChildRel, sh.SelectedTreePath)
	}
	// 3. Dirty edits were flushed before folder rename and survived at the new disk path.
	diskChild, err := os.ReadFile(a.vault.AbsPath(newChildRel))
	if err != nil || !strings.Contains(string(diskChild), "Unsaved dirty edit before folder rename") {
		t.Fatalf("expected flushed dirty edit preserved at %q, err=%v", newChildRel, err)
	}
	// 4. 3-segment liveEditors / liveEditorSynced keys migrated under ProjNew.
	if _, ok := a.liveEditors[newEdKey]; !ok {
		t.Fatalf("expected 3-segment liveEditor key migrated to %q, got %v", newEdKey, a.liveEditors)
	}
	if _, ok := a.liveEditorSynced[newEdKey]; !ok {
		t.Fatalf("expected 3-segment liveEditorSynced key migrated to %q, got %v", newEdKey, a.liveEditorSynced)
	}
	// 5. Other open doc (Ref/IndexRef) reloaded rewritten [[wikilink]] from disk.
	if !strings.Contains(refLD.Source, "ProjNew/") {
		t.Fatalf("expected open referencing doc to reload rewritten wikilink to ProjNew/, got:\n%s", refLD.Source)
	}
	// 6. Gallery dirty, preview cache cleared, DataRevision bumped.
	if !a.labGallery.dirty || a.filePreviewCache != nil || sh.DataRevision <= revBefore {
		t.Fatalf("expected gallery dirty, preview cache nil, DataRevision bumped")
	}

	// 7. File rename reloads updated frontmatter title into open LiveDocument.
	a.renameVaultPath(newChildRel, "WesternBlotV2")
	renamedRel := "ProjNew/WesternBlotV2" + filepath.Ext(newChildRel)
	renamedLD, err := a.docStore.Open(renamedRel)
	if err != nil {
		t.Fatalf("Open renamed doc: %v", err)
	}
	if !strings.Contains(renamedLD.Source, "title: WesternBlotV2") {
		t.Fatalf("expected renamed doc frontmatter title reloaded from disk, got:\n%s", renamedLD.Source)
	}

	// 8. Folder delete prunes child tabs, History, CurrentDocRelPath, SelectedTreePath, PinnedNotes, and 3-segment caches.
	a.vault.Config.PinnedNotes = []string{renamedRel, refEnt.RelPath}
	_ = a.vault.SaveConfig()
	a.labGallery.dirty = false
	a.deleteVaultFile("ProjNew")

	for _, tab := range sh.ActivePane().Tabs {
		if tab.Kind == shell.TabFile && strings.HasPrefix(tab.FilePath, "ProjNew/") {
			t.Fatalf("expected child tab under deleted folder closed, still found %+v", tab)
		}
	}
	for _, h := range sh.History {
		if strings.HasPrefix(h.FilePath, "ProjNew/") {
			t.Fatalf("expected deleted folder child pruned from History, got %+v", sh.History)
		}
	}
	if strings.HasPrefix(sh.CurrentDocRelPath, "ProjNew/") {
		t.Fatalf("expected CurrentDocRelPath cleared for deleted folder, got %q", sh.CurrentDocRelPath)
	}
	if strings.HasPrefix(sh.SelectedTreePath, "ProjNew/") || sh.SelectedTreePath == "ProjNew" {
		t.Fatalf("expected SelectedTreePath cleared for deleted folder, got %q", sh.SelectedTreePath)
	}
	for _, pin := range a.vault.Config.PinnedNotes {
		if strings.HasPrefix(pin, "ProjNew/") {
			t.Fatalf("expected deleted folder child pruned from PinnedNotes, got %v", a.vault.Config.PinnedNotes)
		}
	}
	if !a.labGallery.dirty {
		t.Fatalf("expected labGallery marked dirty after deleteVaultFile")
	}

	// 9. PruneMissingFileTabs must still prune stale History and CurrentDocRelPath even when tabs are already closed.
	sh.History = append(sh.History, shell.NavEntry{PaneID: sh.ActivePaneID, TabID: "ghost-tab", FilePath: "Ghost/gone.md", Mode: shell.ModeEdit})
	sh.HistoryIdx = len(sh.History) - 1
	sh.CurrentDocRelPath = "Ghost/gone.md"
	if !sh.PruneMissingFileTabs(func(rel string) bool { return rel == refEnt.RelPath }) {
		t.Fatalf("expected PruneMissingFileTabs to prune stale History and CurrentDocRelPath even with 0 stale open tabs")
	}
	if sh.CurrentDocRelPath != "" {
		t.Fatalf("expected stale CurrentDocRelPath cleared, got %q", sh.CurrentDocRelPath)
	}
	for _, h := range sh.History {
		if h.FilePath == "Ghost/gone.md" {
			t.Fatalf("expected Ghost/gone.md pruned from History")
		}
	}

	// 10. Failed rename pushes a restrained error toast via PushToast.
	toastsBefore := 0
	if sh.Toasts != nil {
		toastsBefore = sh.Toasts.Len()
	}
	a.renameVaultPath("DoesNotExist/nope.md", "NewName")
	if sh.Toasts == nil || sh.Toasts.Len() <= toastsBefore {
		t.Fatalf("expected error toast pushed on rename failure")
	}
}

func TestSyncContinuity_OpenPantryTabClearsVivariumSubTarget(t *testing.T) {
	sh := &shell.Shell{}
	sh.EnsureTabs()

	sh.OpenWorkbench(string(tools.ToolPantry), tools.SubTargetVivarium)
	if sh.ActiveWorkbenchSubTarget != tools.SubTargetVivarium {
		t.Fatalf("expected ActiveWorkbenchSubTarget=%q after OpenWorkbench(vivarium), got %q", tools.SubTargetVivarium, sh.ActiveWorkbenchSubTarget)
	}

	// Clicking a pantry:// link calls OpenPantryTab and must clear stale vivarium subtarget.
	sh.OpenPantryTab()
	if sh.ActiveWorkbenchSubTarget != "" {
		t.Fatalf("expected OpenPantryTab to clear ActiveWorkbenchSubTarget, got %q", sh.ActiveWorkbenchSubTarget)
	}
}

func TestSyncContinuity_DataRevisionBumpingPantrySyncAndVaultSwitchToast(t *testing.T) {
	vRoot := filepath.Join(t.TempDir(), "DataRevVault")
	a, sh := newWiredFSMTestApp(t, vRoot)
	a.tools = a.newToolsWorkspace()

	r0 := sh.DataRevision
	a.refreshVaultTreeAndCalendar()
	if sh.DataRevision <= r0 {
		t.Fatalf("expected refreshVaultTreeAndCalendar to bump DataRevision: %d -> %d", r0, sh.DataRevision)
	}

	r1 := sh.DataRevision
	a.syncPantrySnapshotToShell()
	if sh.DataRevision <= r1 {
		t.Fatalf("expected syncPantrySnapshotToShell to bump DataRevision: %d -> %d", r1, sh.DataRevision)
	}

	r2 := sh.DataRevision
	a.syncPaletteCagesToShell()
	if sh.DataRevision <= r2 {
		t.Fatalf("expected syncPaletteCagesToShell to bump DataRevision: %d -> %d", r2, sh.DataRevision)
	}

	r3 := sh.DataRevision
	a.syncCalendarEventsToShell()
	if sh.DataRevision <= r3 {
		t.Fatalf("expected syncCalendarEventsToShell to bump DataRevision: %d -> %d", r3, sh.DataRevision)
	}

	// saveVivarium & savePantryBoxes clear lastCompanionKey and bump DataRevision (no legacy syncShellOutlineAndPantry).
	a.lastCompanionKey = "cached-key"
	r4 := sh.DataRevision
	if err := a.saveVivarium([]tools.VivariumCage{{ID: "cage-1", CageCode: "C-01", Strain: "C57BL/6", MaleCount: 4}}); err != nil {
		t.Fatalf("saveVivarium: %v", err)
	}
	if a.lastCompanionKey != "" {
		t.Fatalf("expected saveVivarium to invalidate lastCompanionKey, got %q", a.lastCompanionKey)
	}
	if sh.DataRevision <= r4 {
		t.Fatalf("expected saveVivarium to bump DataRevision: %d -> %d", r4, sh.DataRevision)
	}

	// applyVaultDiskSignatures must NOT reset pantry/vivarium state while VivariumDialogOpen is true.
	a.tools.PantryLoaded = true
	a.tools.VivariumDialogOpen = true
	a.lastPantrySig = "old-sig"
	a.applyVaultDiskSignatures(a.lastVaultSig, "new-pantry-sig")
	if !a.tools.PantryLoaded {
		t.Fatalf("expected applyVaultDiskSignatures to guard ResetPantryState while VivariumDialogOpen is true")
	}

	// switchVaultRootErr must push toast via PushToast even when sh.Toasts starts nil.
	vRoot2 := filepath.Join(t.TempDir(), "VaultTwo")
	sh.Toasts = nil
	if err := a.switchVaultRootErr(vRoot2); err != nil {
		t.Fatalf("switchVaultRootErr: %v", err)
	}
	if sh.Toasts == nil || sh.Toasts.Len() == 0 {
		t.Fatalf("expected switchVaultRootErr to push toast via PushToast even when Toasts was nil")
	}
	lastMsg := sh.Toasts.Items()[sh.Toasts.Len()-1].Message
	if !strings.Contains(lastMsg, filepath.Base(vRoot2)) {
		t.Fatalf("expected vault-switch toast mentioning %q, got %q", filepath.Base(vRoot2), lastMsg)
	}
}

func TestSyncContinuity_CtrlEGuardOnCSVTemplateAndSealedNotes(t *testing.T) {
	sealedPaths := map[string]bool{"Proj/sealed.md": true}
	sh := &shell.Shell{
		TemplateFolder:   "templates",
		IsDocumentSealed: func(rel string) bool { return sealedPaths[rel] },
	}
	sh.EnsureTabs()

	// 1. Non-note CSV preview file: Ctrl+E toggle MUST be a no-op.
	sh.OpenFileInPane(sh.ActivePaneID, "Proj/data/od450.csv", "od450.csv", shell.ModeEdit, false)
	if sh.CanToggleNoteMode(sh.ActiveTab()) {
		t.Fatalf("expected CanToggleNoteMode=false on CSV preview file")
	}
	if sh.ToggleActiveNoteMode() {
		t.Fatalf("expected Ctrl+E ToggleActiveNoteMode to be a no-op on CSV preview file")
	}
	if sh.ActiveTab().Mode != shell.ModeEdit {
		t.Fatalf("expected CSV tab mode unchanged, got %v", sh.ActiveTab().Mode)
	}

	// 2. Template file: Ctrl+E toggle MUST be a no-op.
	sh.OpenFileInPane(sh.ActivePaneID, "templates/cck8.md", "CCK-8 模板", shell.ModeEdit, false)
	if sh.CanToggleNoteMode(sh.ActiveTab()) || sh.ToggleActiveNoteMode() {
		t.Fatalf("expected Ctrl+E ToggleActiveNoteMode to be a no-op on template file")
	}
	if sh.ActiveTab().Mode != shell.ModeEdit {
		t.Fatalf("expected template tab mode unchanged, got %v", sh.ActiveTab().Mode)
	}

	// 3. Sealed experiment: Ctrl+E toggle MUST be a no-op.
	sh.OpenFileInPane(sh.ActivePaneID, "Proj/sealed.md", "Sealed Exp", shell.ModeEdit, false)
	if sh.CanToggleNoteMode(sh.ActiveTab()) || sh.ToggleActiveNoteMode() {
		t.Fatalf("expected Ctrl+E ToggleActiveNoteMode to be a no-op on sealed experiment")
	}
	if sh.ActiveTab().Mode != shell.ModeEdit {
		t.Fatalf("expected sealed tab mode unchanged, got %v", sh.ActiveTab().Mode)
	}

	// 4. Normal scientific note (.md): Ctrl+E toggles ModeEdit <-> ModeLab cleanly.
	sh.OpenFileInPane(sh.ActivePaneID, "Proj/normal.md", "Normal Exp", shell.ModeEdit, false)
	if !sh.CanToggleNoteMode(sh.ActiveTab()) || !sh.ToggleActiveNoteMode() {
		t.Fatalf("expected Ctrl+E ToggleActiveNoteMode to succeed on normal .md note")
	}
	if sh.ActiveTab().Mode != shell.ModeLab {
		t.Fatalf("expected normal .md note toggled to ModeLab, got %v", sh.ActiveTab().Mode)
	}
	if !sh.ToggleActiveNoteMode() || sh.ActiveTab().Mode != shell.ModeEdit {
		t.Fatalf("expected second toggle to return to ModeEdit, got %v", sh.ActiveTab().Mode)
	}
}

func TestSyncContinuity_RightDrawerToastInsetAndLayerDismiss(t *testing.T) {
	sh := &shell.Shell{}
	sh.EnsureTabs()

	// Closed right drawer -> 0 inset.
	if w := sh.RightDrawerWidth(); w != 0 {
		t.Fatalf("expected RightDrawerWidth=0 when closed, got %v", w)
	}
	// Open outline/inspector drawer -> non-zero inset.
	sh.RightOpen = true
	sh.RightTab = 0
	if w := sh.RightDrawerWidth(); w <= 0 {
		t.Fatalf("expected positive RightDrawerWidth when right drawer open, got %v", w)
	}
	// Open AsterNous drawer -> wider inset (360 default).
	sh.RightTab = 3
	if w := sh.RightDrawerWidth(); w < 300 {
		t.Fatalf("expected AsterNous right drawer width >= 300, got %v", w)
	}
}
