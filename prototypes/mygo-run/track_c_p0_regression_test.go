package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/crashguard"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
	"github.com/egoist/mygo/ui"
)

func TestP04MoveVaultFilePreventsZombieDuplicateOnBlurAndRestart(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "P04MoveVault")
	a, sh := newWiredFSMTestApp(t, vaultRoot)

	initialSrc := "---\nasterml: \"2.1\"\ntitle: wb\nscheduled_date: \"2026-12-23\"\nstage: planned\n---\n\n#@ 制胶\n- [ ] 配制 10% 分离胶\n"
	entry, err := a.vault.CreateExperiment("", "wb", "2026-12-23", initialSrc)
	if err != nil {
		t.Fatalf("CreateExperiment: %v", err)
	}
	oldRel := entry.RelPath
	a.openVaultFileInActivePane(oldRel, "wb")

	oldLD, err := a.docStore.Open(oldRel)
	if err != nil {
		t.Fatalf("Open oldRel: %v", err)
	}

	// Populate title/date/sync drafts & emergency draft as happens during active editing.
	titleDraft := "3天 Western Blot 蛋白检测"
	dateDraft := "2026-12-24"
	syncTitle := "v:wb"
	syncDate := "v:2026-12-23"
	a.liveTitleDrafts = map[string]*string{oldRel: &titleDraft}
	a.liveDateDrafts = map[string]*string{oldRel: &dateDraft}
	a.docFindQueries = map[string]*string{
		"hdr-sync-title:" + oldRel: &syncTitle,
		"hdr-sync-date:" + oldRel:  &syncDate,
	}
	a.liveEditorSynced = map[string]string{oldRel: oldLD.Source}
	a.docSelectedStep = map[string]string{oldRel: "step-1"}
	a.liveViews = map[string]*asterdoc.View{"pane-1|tab-1|" + oldRel: {}}
	a.stageEmergencyDraft(oldRel, initialSrc+"\n<!-- unsaved edit before move -->\n", 10)

	// Perform a successful edit via commitDocumentEdit — must clear emergency draft.
	editedSrc := strings.Replace(initialSrc, "配制 10% 分离胶", "配制 12% 分离胶", 1)
	if err := a.commitDocumentEdit(oldRel, editedSrc, false); err != nil {
		t.Fatalf("commitDocumentEdit: %v", err)
	}
	if rem, _ := crashguard.ListEmergencyDrafts(a.vault.Root); len(rem) != 0 {
		t.Fatalf("expected commitDocumentEdit to clear emergency draft after successful save, got %d", len(rem))
	}

	// Simulate an emergency draft still lingering right before moving (e.g. from raw editor draft).
	a.stageEmergencyDraft(oldRel, editedSrc+"\n<!-- lingering draft -->\n", 5)

	if _, err := a.vault.CreateFolder("", "WB蛋白检测"); err != nil {
		t.Fatalf("CreateFolder: %v", err)
	}
	a.moveVaultFile(oldRel, "WB蛋白检测")
	newRel := "WB蛋白检测/" + filepath.Base(oldRel)

	// Verify file moved cleanly and ALL in-memory maps migrated away from oldRel.
	if _, err := os.Stat(a.vault.AbsPath(oldRel)); !os.IsNotExist(err) {
		t.Fatalf("expected old root path %q removed immediately after move", oldRel)
	}
	if _, err := os.Stat(a.vault.AbsPath(newRel)); err != nil {
		t.Fatalf("expected moved file at %q: %v", newRel, err)
	}
	if _, ok := a.liveTitleDrafts[oldRel]; ok {
		t.Fatalf("stale liveTitleDrafts[%q] was not removed", oldRel)
	}
	if a.liveTitleDrafts[newRel] != &titleDraft {
		t.Fatalf("expected liveTitleDrafts migrated to %q", newRel)
	}
	if _, ok := a.liveDateDrafts[oldRel]; ok {
		t.Fatalf("stale liveDateDrafts[%q] was not removed", oldRel)
	}
	if a.liveDateDrafts[newRel] != &dateDraft {
		t.Fatalf("expected liveDateDrafts migrated to %q", newRel)
	}
	if _, ok := a.docFindQueries["hdr-sync-title:"+oldRel]; ok {
		t.Fatalf("stale hdr-sync-title key for %q was not migrated", oldRel)
	}
	if a.docFindQueries["hdr-sync-title:"+newRel] != &syncTitle {
		t.Fatalf("expected hdr-sync-title migrated to %q", newRel)
	}
	if len(a.liveViews) != 0 {
		t.Fatalf("expected stale liveViews evicted after move, got %+v", a.liveViews)
	}
	if tab := sh.ActiveTab(); tab == nil || tab.FilePath != newRel {
		t.Fatalf("expected active tab migrated to %q, got %+v", newRel, tab)
	}

	// Simulate blur/autosave on OLD LiveDocument pointer — must write to newRel, NOT oldRel!
	afterMoveEdit := strings.Replace(editedSrc, "配制 12% 分离胶", "配制 12% 分离胶（转移后更新）", 1)
	if err := oldLD.ApplyEdit(afterMoveEdit); err != nil {
		t.Fatalf("oldLD.ApplyEdit after move: %v", err)
	}
	if _, err := os.Stat(a.vault.AbsPath(oldRel)); !os.IsNotExist(err) {
		t.Fatalf("oldLD.ApplyEdit resurrected zombie duplicate at %q", oldRel)
	}
	diskNew, err := os.ReadFile(a.vault.AbsPath(newRel))
	if err != nil || !strings.Contains(string(diskNew), "转移后更新") {
		t.Fatalf("expected moved file %q to receive oldLD blur save, err=%v", newRel, err)
	}

	// Simulate stale closure calling commitDocumentEdit(oldRel, ...) — must fail cleanly and NOT resurrect oldRel!
	if err := a.commitDocumentEdit(oldRel, initialSrc, false); err == nil {
		t.Fatalf("expected commitDocumentEdit on moved oldRel to fail")
	}
	if _, err := os.Stat(a.vault.AbsPath(oldRel)); !os.IsNotExist(err) {
		t.Fatalf("stale commitDocumentEdit resurrected zombie duplicate at %q", oldRel)
	}

	// Simulate app restart emergency draft recovery — must NOT resurrect oldRel!
	recovered, err := a.checkAndRecoverEmergencyDrafts()
	if err != nil || len(recovered) != 0 {
		t.Fatalf("expected 0 recovered drafts after move, got (%d, %v)", len(recovered), err)
	}
	if _, err := os.Stat(a.vault.AbsPath(oldRel)); !os.IsNotExist(err) {
		t.Fatalf("restart recovery resurrected zombie duplicate at %q", oldRel)
	}

	// Also verify deleteVaultFile clears emergency draft so deleted file cannot resurrect on restart.
	a.stageEmergencyDraft(newRel, afterMoveEdit+"\n<!-- deleted draft -->\n", 1)
	a.deleteVaultFile(newRel)
	if recovered, _ := a.checkAndRecoverEmergencyDrafts(); len(recovered) != 0 {
		t.Fatalf("expected 0 recovered drafts after delete, got %d", len(recovered))
	}
	if _, err := os.Stat(a.vault.AbsPath(newRel)); !os.IsNotExist(err) {
		t.Fatalf("restart recovery resurrected deleted file at %q", newRel)
	}
}

func TestP05MobileRunDeviationPersistenceAndFeedback(t *testing.T) {
	t.Run("EmptyStepFallbackCardPersistsDeviation", func(t *testing.T) {
		t.Setenv("ASTERLAB_MOBILE_PREVIEW", "ios")
		vaultRoot := filepath.Join(t.TempDir(), "P05EmptyMobile")
		a, sh := newWiredFSMTestApp(t, vaultRoot)
		a.createBlankExperiment("")
		tab := sh.ActiveTab()
		relPath := tab.FilePath

		proseSrc := "---\nasterml: \"2.1\"\nid: exp-p05-empty\ntitle: 类器官巡检\nstage: planned\n---\n\n## 换液观察\n\n日常巡检记录。\n"
		if err := a.commitDocumentEdit(relPath, proseSrc, false); err != nil {
			t.Fatalf("commitDocumentEdit: %v", err)
		}
		ld, _ := a.docStore.Open(relPath)
		// Clear global per-path run-start cooldown left by the sibling subtest (both use 未命名实验.md).
		clearRunLifecycleActionCooldown("start:" + normalizeVaultRelPath(relPath))
		a.startNewRunForDesign(relPath, ld.Source)
		run := a.activeRunForDesign(relPath)
		if run == nil {
			t.Fatalf("expected active run, err=%q", a.runErrByDoc[relPath])
		}
		runNoteDraftByKey = map[string]string{}
		runDeviationFeedbackByKey = map[string]runDeviationFeedback{}

		tab.Mode = shell.ModeLab
		tt := ui.NewTesterWith(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			cur := a.activeRunForDesign(relPath)
			a.renderScientificRunConsole(relPath, ld.Source, cur, func(m shell.ViewMode) { tab.Mode = m })
		}, 402, 874, ui.TesterOptions{Dark: false})
		tt.Frame()

		// 1. Empty submit must render an inline error banner inside the card.
		tt.Click("记录偏离说明")
		tt.Frame()
		if !tt.HasText("请先输入偏离说明内容") {
			t.Fatalf("expected inline error banner on empty submit")
		}

		// 2. Type deviation text and tap submit button.
		inputSig := a.runInputSig("blank-run-note:"+run.RunID, "")
		inputSig.Set("B4孔真菌污染")
		tt.Frame()
		tt.Click("记录偏离说明")
		tt.Frame()

		// Verify persisted in .asterlab/runs/
		reloaded, err := a.vault.LoadRun(run.RunID)
		if err != nil {
			t.Fatalf("LoadRun: %v", err)
		}
		if len(reloaded.Deviations) != 1 {
			t.Fatalf("expected 1 persisted deviation, got %d (%+v)", len(reloaded.Deviations), reloaded.Deviations)
		}
		if reloaded.Deviations[0].Content != "B4孔真菌污染" || reloaded.Deviations[0].Kind != "deviation" {
			t.Fatalf("unexpected deviation record: %+v", reloaded.Deviations[0])
		}
		if got := inputSig.Peek(); got != "" {
			t.Fatalf("expected input cleared after successful deviation submit, got %q", got)
		}
		if !tt.HasText("已记录偏离") {
			t.Fatalf("expected inline confirmation banner after deviation submit")
		}
	})

	t.Run("ActiveStepPocketBenchPersistsDeviation", func(t *testing.T) {
		t.Setenv("ASTERLAB_MOBILE_PREVIEW", "ios")
		vaultRoot := filepath.Join(t.TempDir(), "P05ActiveMobile")
		a, sh := newWiredFSMTestApp(t, vaultRoot)
		a.createBlankExperiment("")
		tab := sh.ActiveTab()
		relPath := tab.FilePath

		stepSrc := "---\nasterml: \"2.1\"\nid: exp-p05-active\ntitle: 药筛加药\nstage: planned\n---\n\n#@ Day 4 换液检查\n- [ ] 检查各孔形态\n"
		if err := a.commitDocumentEdit(relPath, stepSrc, false); err != nil {
			t.Fatalf("commitDocumentEdit: %v", err)
		}
		ld, _ := a.docStore.Open(relPath)
		// Clear global per-path run-start cooldown left by the sibling subtest (both use 未命名实验.md).
		clearRunLifecycleActionCooldown("start:" + normalizeVaultRelPath(relPath))
		a.startNewRunForDesign(relPath, ld.Source)
		run := a.activeRunForDesign(relPath)
		if run == nil || len(run.Operations) == 0 {
			t.Fatalf("expected active run with operations, got %+v err=%q", run, a.runErrByDoc[relPath])
		}
		runNoteDraftByKey = map[string]string{}
		runDeviationFeedbackByKey = map[string]runDeviationFeedback{}

		opID := run.Operations[0].OperationID
		noteKey := "actual-note:" + run.RunID + ":" + opID
		tab.Mode = shell.ModeLab
		tt := ui.NewTesterWith(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			cur := a.activeRunForDesign(relPath)
			a.renderScientificRunConsole(relPath, ld.Source, cur, func(m shell.ViewMode) { tab.Mode = m })
		}, 402, 874, ui.TesterOptions{Dark: false})
		tt.Frame()

		inputSig := a.runInputSig(noteKey, "")
		inputSig.Set("B4孔真菌污染")
		tt.Frame()
		tt.Click("记录偏离")
		tt.Frame()

		reloaded, err := a.vault.LoadRun(run.RunID)
		if err != nil {
			t.Fatalf("LoadRun: %v", err)
		}
		if len(reloaded.Deviations) != 1 || reloaded.Deviations[0].Content != "B4孔真菌污染" {
			t.Fatalf("expected 1 persisted active-step deviation, got %+v", reloaded.Deviations)
		}
		if got := inputSig.Peek(); got != "" {
			t.Fatalf("expected active-step note input cleared after submit, got %q", got)
		}
		if !tt.HasText("已记录偏离") {
			t.Fatalf("expected inline confirmation banner after active-step deviation submit")
		}
	})
}
