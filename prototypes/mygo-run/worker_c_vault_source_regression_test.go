package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui/editor"

	"asterlab-mygo-prototype/internal/shell"
)

func TestWorkerC_P01RefusesWritingMarkdownIntoReadOnlyNonMarkdownFiles(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "P01ReadOnlyVault")
	a, sh := newWiredFSMTestApp(t, vaultRoot)

	csvRel := "data/plate_readout.csv"
	csvAbs := filepath.Join(vaultRoot, csvRel)
	if err := os.MkdirAll(filepath.Dir(csvAbs), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	origCSV := "well,od450\nA1,0.421\nA2,0.435\n"
	if err := os.WriteFile(csvAbs, []byte(origCSV), 0o644); err != nil {
		t.Fatalf("WriteFile csv: %v", err)
	}

	tsvRel := "data/summary.tsv"
	if err := os.WriteFile(filepath.Join(vaultRoot, tsvRel), []byte("well\tval\nA1\t1.2\n"), 0o644); err != nil {
		t.Fatalf("WriteFile tsv: %v", err)
	}
	pngRel := "assets/microscopy.png"
	if err := os.MkdirAll(filepath.Join(vaultRoot, "assets"), 0o755); err != nil {
		t.Fatalf("MkdirAll assets: %v", err)
	}
	if err := os.WriteFile(filepath.Join(vaultRoot, pngRel), []byte{0x89, 'P', 'N', 'G'}, 0o644); err != nil {
		t.Fatalf("WriteFile png: %v", err)
	}

	for _, roPath := range []string{csvRel, tsvRel, pngRel, "reports/export.pdf"} {
		if err := a.commitDocumentEdit(roPath, "# hijacked markdown\n", false); err == nil || !strings.Contains(err.Error(), "当前为只读数据预览，无法插入 Markdown 内容") {
			t.Fatalf("commitDocumentEdit(%q) expected read-only refusal, got %v", roPath, err)
		}
		if err := a.commitNousInsertSource(roPath, "# nous insert\n"); err == nil || !strings.Contains(err.Error(), "当前为只读数据预览，无法插入 Markdown 内容") {
			t.Fatalf("commitNousInsertSource(%q) expected read-only refusal, got %v", roPath, err)
		}
	}

	// Verify CSV & PNG bytes on disk were completely untouched.
	afterCSV, err := os.ReadFile(csvAbs)
	if err != nil {
		t.Fatalf("ReadFile csv: %v", err)
	}
	if string(afterCSV) != origCSV {
		t.Fatalf("CSV file was mutated despite read-only guard! got:\n%s", string(afterCSV))
	}

	// Verify calm toast emitted.
	foundToast := false
	for _, ts := range sh.Toasts.Items() {
		if strings.Contains(ts.Message, "当前为只读数据预览，无法插入 Markdown 内容") {
			foundToast = true
			break
		}
	}
	if !foundToast {
		t.Fatalf("expected calm toast for read-only insert refusal, toasts=%+v", sh.Toasts.Items())
	}
}

func TestWorkerC_P02AtomicFolderRenameNoGhostResurrectionAndPreservesCreatedAt(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "P02AtomicRenameVault")
	a, sh := newWiredFSMTestApp(t, vaultRoot)

	if _, err := a.vault.CreateFolder("", "CAR-T-SolidTumor"); err != nil {
		t.Fatalf("CreateFolder: %v", err)
	}
	initialSrc := strings.Join([]string{
		"---",
		`title: "CAR-T 杀伤评估"`,
		"created_at: 2026-01-15T08:30:00Z",
		"date: 2026-08-01",
		"stage: planned",
		"custom_pi: Dr. Lin",
		"---",
		"",
		"<step day=\"0\">",
		"### 细胞重悬",
		"",
		"- [ ] 预热培养基",
		"</step>",
		"",
	}, "\n")
	entry, err := a.vault.CreateExperiment("CAR-T-SolidTumor", "CAR-T-exp", "2026-08-01", initialSrc)
	if err != nil {
		t.Fatalf("CreateExperiment: %v", err)
	}
	oldRel := entry.RelPath // CAR-T-SolidTumor/CAR-T-exp.md
	a.openVaultFileInActivePane(oldRel, "CAR-T 杀伤评估")

	ld, err := a.docStore.Open(oldRel)
	if err != nil {
		t.Fatalf("Open oldRel: %v", err)
	}

	// Schedule a pending debounced draft edit on the open child doc right before folder rename.
	draftSrc := strings.Replace(initialSrc, "预热培养基", "预热无血清培养基", 1)
	ld.ApplySourceDraft(draftSrc)

	// Atomically rename folder CAR-T-SolidTumor -> CART-PD1KO while child note is open & dirty.
	a.renameVaultPath("CAR-T-SolidTumor", "CART-PD1KO")

	// Wait longer than the 500ms draft debounce window to guarantee NO background timer resurrects old folder.
	time.Sleep(650 * time.Millisecond)

	oldFolderAbs := filepath.Join(vaultRoot, "CAR-T-SolidTumor")
	if _, statErr := os.Stat(oldFolderAbs); !os.IsNotExist(statErr) {
		t.Fatalf("ghost directory %q was resurrected after folder rename!", oldFolderAbs)
	}
	newRel := "CART-PD1KO/" + filepath.Base(oldRel)
	newBytes, err := os.ReadFile(filepath.Join(vaultRoot, newRel))
	if err != nil {
		t.Fatalf("expected renamed child note at %q: %v", newRel, err)
	}
	if !strings.Contains(string(newBytes), "预热无血清培养基") {
		t.Fatalf("pending draft edit was lost during atomic folder rename:\n%s", string(newBytes))
	}
	if sh.CurrentDocRelPath != newRel {
		t.Fatalf("expected CurrentDocRelPath migrated to %q, got %q", newRel, sh.CurrentDocRelPath)
	}
	if tab := sh.ActiveTab(); tab == nil || tab.FilePath != newRel {
		t.Fatalf("expected shell active tab migrated to %q, got %+v", newRel, tab)
	}

	// Subsequent edits MUST persist cleanly to newRel and NEVER resurrect CAR-T-SolidTumor.
	nextEdit := strings.Replace(string(newBytes), "预热无血清培养基", "预热无血清培养基并加 IL-2", 1)
	if err := a.commitDocumentEdit(newRel, nextEdit, false); err != nil {
		t.Fatalf("subsequent commitDocumentEdit failed: %v", err)
	}
	if _, statErr := os.Stat(oldFolderAbs); !os.IsNotExist(statErr) {
		t.Fatalf("subsequent edit resurrected ghost directory %q!", oldFolderAbs)
	}
	persisted, _ := os.ReadFile(filepath.Join(vaultRoot, newRel))
	if !strings.Contains(string(persisted), "并加 IL-2") {
		t.Fatalf("subsequent edit did not persist to %q:\n%s", newRel, string(persisted))
	}

	// Migrated handle writes cleanly to newRel (NEVER resurrecting oldFolderAbs), and stale oldRel path is rejected.
	if err := ld.ApplyEdit(nextEdit); err != nil {
		t.Fatalf("migrated handle ApplyEdit failed: %v", err)
	}
	if err := a.commitDocumentEdit(oldRel, draftSrc, false); err == nil {
		t.Fatalf("expected commitDocumentEdit on stale renamed path %q to fail", oldRel)
	}
	if _, statErr := os.Stat(oldFolderAbs); !os.IsNotExist(statErr) {
		t.Fatalf("late write resurrected ghost directory %q!", oldFolderAbs)
	}

	// Rename the note itself and verify created_at & custom_pi are strictly preserved.
	a.renameVaultPath(newRel, "CAR-T-v2")
	renamedNoteRel := "CART-PD1KO/CAR-T-v2.md"
	renamedBytes, err := os.ReadFile(filepath.Join(vaultRoot, renamedNoteRel))
	if err != nil {
		t.Fatalf("expected renamed note at %q: %v", renamedNoteRel, err)
	}
	for _, want := range []string{"created_at: 2026-01-15T08:30:00Z", "custom_pi: Dr. Lin", "并加 IL-2"} {
		if !strings.Contains(string(renamedBytes), want) {
			t.Fatalf("renaming note stripped %q:\n%s", want, string(renamedBytes))
		}
	}
}

func TestWorkerC_P04SourceModeAutoCommitFlushOnLeaveAndNoStaleResurrection(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "P04SourceModeVault")
	a, sh := newWiredFSMTestApp(t, vaultRoot)

	initialSrc := "---\ntitle: \"源码测试\"\ndate: 2026-08-01\n---\n\n原始正文。\n"
	entry, err := a.vault.CreateExperiment("", "source-test", "2026-08-01", initialSrc)
	if err != nil {
		t.Fatalf("CreateExperiment: %v", err)
	}
	rel := entry.RelPath
	a.openVaultFileInActivePane(rel, "源码测试")
	pane := sh.ActivePane()
	tab := sh.ActiveTab()
	tab.Mode = shell.ModeSource

	srcKey := pane.ID + "|" + tab.ID + "|" + rel
	if a.liveEditors == nil {
		a.liveEditors = map[string]*editor.State{}
	}
	if a.liveEditorSynced == nil {
		a.liveEditorSynced = map[string]string{}
	}
	editedInSource := "---\ntitle: \"源码测试\"\ndate: 2026-08-01\n---\n\n在源码模式中追加的内容。\n"
	a.liveEditors[srcKey] = &editor.State{Buffer: editor.NewBuffer(editedInSource)}
	a.liveEditorSynced[srcKey] = initialSrc

	// Leaving Source Mode (返回编辑) calls flushSourceEditorForTab with clearEditor=true.
	if err := a.flushSourceEditorForTab(pane.ID, tab.ID, rel, true); err != nil {
		t.Fatalf("flushSourceEditorForTab failed: %v", err)
	}

	// 1. Source edit MUST be persisted to disk and LiveDocument immediately.
	onDisk, err := os.ReadFile(filepath.Join(vaultRoot, rel))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if !strings.Contains(string(onDisk), "在源码模式中追加的内容。") {
		t.Fatalf("Source Mode edit was NOT flushed on leave:\n%s", string(onDisk))
	}

	// 2. Detached source editor buffer MUST be cleared so re-entering Source Mode cannot resurrect stale text.
	if _, stillCached := a.liveEditors[srcKey]; stillCached {
		t.Fatalf("stale source editor buffer %q was not evicted on leaving Source Mode", srcKey)
	}
}
