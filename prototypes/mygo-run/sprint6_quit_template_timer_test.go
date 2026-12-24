package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/vault"
	"asterlab-mygo-prototype/modules/runs"
)

func TestSprint6QuitFlushesSourceDraftAndDebouncedLiveDoc(t *testing.T) {
	root := t.TempDir()
	v, err := vault.Open(root)
	if err != nil {
		t.Fatalf("vault.Open: %v", err)
	}
	ds := vault.NewDocStore(v)
	idx := vault.NewVaultIndex(v)

	srcRel := "exp_source.asterml"
	debounceRel := "exp_debounce.asterml"
	initial := "---\nasterml: \"2.0\"\ntitle: Initial\nstage: planned\n---\n\nInitial body\n"
	if err := os.WriteFile(v.AbsPath(srcRel), []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(v.AbsPath(debounceRel), []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}

	// Case 1: composite pane|tab|relPath key in liveEditors (unsynced raw source edit).
	compositeKey := "p1|t1|" + srcRel
	editedSource := "---\nasterml: \"2.0\"\ntitle: SavedOnQuit\nstage: planned\n---\n\nUnsaved source edit\n"
	// Case 2: debounced LiveDocument edit (300ms timer not yet fired).
	ldDebounce, err := ds.Open(debounceRel)
	if err != nil {
		t.Fatal(err)
	}
	debouncedSource := "---\nasterml: \"2.0\"\ntitle: DebouncedQuit\nstage: planned\n---\n\nDebounced draft body\n"
	ldDebounce.ApplySourceDraft(debouncedSource)
	if !ldDebounce.Dirty {
		t.Fatalf("expected debounced LiveDocument to be dirty before flush")
	}

	a := &app{
		vault:      v,
		vaultIndex: idx,
		docStore:   ds,
		liveEditors: map[string]*editor.State{
			compositeKey: {Buffer: editor.NewBuffer(editedSource)},
		},
		liveEditorSynced: map[string]string{
			compositeKey: initial,
		},
	}

	a.flushStateOnQuit()

	gotSrc, err := os.ReadFile(v.AbsPath(srcRel))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gotSrc), "Unsaved source edit") {
		t.Fatalf("composite liveEditor draft lost on quit, disk=%q", string(gotSrc))
	}
	gotDebounce, err := os.ReadFile(v.AbsPath(debounceRel))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gotDebounce), "Debounced draft body") {
		t.Fatalf("debounced LiveDocument draft lost on quit, disk=%q", string(gotDebounce))
	}
}

func TestSprint6TemplateFileOpensReadOnlyAndBlocksLabMode(t *testing.T) {
	root := t.TempDir()
	v, err := vault.Open(root)
	if err != nil {
		t.Fatalf("vault.Open: %v", err)
	}
	tplDir := v.AbsPath(v.TemplateFolder())
	if err := os.MkdirAll(tplDir, 0o755); err != nil {
		t.Fatal(err)
	}
	tplRel := filepath.ToSlash(filepath.Join(v.TemplateFolder(), "cck8-template.asterml"))
	tplSrc := "---\nasterml: \"2.0\"\ntitle: {{title}}\nscheduled_date: {{date}}\nstage: planned\n---\n\n# CCK-8 模板\n\n步骤正文\n"
	if err := os.WriteFile(v.AbsPath(tplRel), []byte(tplSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	ds := vault.NewDocStore(v)
	sh := &shell.Shell{}
	sh.EnsureTabs()
	sh.OpenFileInPane(sh.ActivePaneID, tplRel, "CCK-8 模板", shell.ModeLab, false)
	pane := sh.ActivePane()
	if pane == nil || len(pane.Tabs) == 0 {
		t.Fatalf("expected active pane with template tab")
	}
	tabIdx := len(pane.Tabs) - 1

	a := &app{
		vault:    v,
		docStore: ds,
		shell:    sh,
	}
	sh.RenderTabContent = a.renderVaultTabContent

	tt := ui.NewTester(sh.RenderSplitView, 1200, 800)
	tt.Frame()

	// Template must be coerced out of ModeLab into ModeEdit read-only preview.
	if pane.Tabs[tabIdx].Mode != shell.ModeEdit {
		t.Fatalf("expected template tab coerced to ModeEdit, got %v", pane.Tabs[tabIdx].Mode)
	}
	viewKey := pane.ID + "|" + pane.Tabs[tabIdx].ID + "|" + tplRel
	lv := a.liveViews[viewKey]
	if lv == nil || !lv.ReadOnly || lv.LabMode {
		t.Fatalf("expected template view read-only & non-lab, got %+v", lv)
	}
	for _, want := range []string{"模板预览", "基于此模板新建实验", "编辑母版"} {
		if !tt.HasText(want) {
			t.Fatalf("missing template guard text %q in %v", want, tt.Texts())
		}
	}

	// Unlock template editing via 编辑母版: editable, yet ModeLab remains blocked.
	if err := tt.Click("编辑母版"); err != nil {
		t.Fatalf("click 编辑母版: %v", err)
	}
	tt.Frame()
	if a.templateEditUnlocked == nil || !a.templateEditUnlocked[tplRel] {
		t.Fatalf("expected templateEditUnlocked[%q] = true", tplRel)
	}
	if lv.ReadOnly {
		t.Fatalf("expected unlocked template view to be editable")
	}
	if pane.Tabs[tabIdx].Mode == shell.ModeLab {
		t.Fatalf("unlocked template must never enter ModeLab")
	}
	// Attempting to force ModeLab back must still be coerced to ModeEdit.
	pane.Tabs[tabIdx].Mode = shell.ModeLab
	sh.Invalidate()
	tt.Frame()
	if pane.Tabs[tabIdx].Mode != shell.ModeEdit {
		t.Fatalf("expected ModeLab blocked even after unlock, got %v", pane.Tabs[tabIdx].Mode)
	}

	// Clicking 基于此模板新建实验 creates a new experiment outside templates/.
	if err := tt.Click("基于此模板新建实验"); err != nil {
		t.Fatalf("click 基于此模板新建实验: %v", err)
	}
	tt.Frame()
	active := sh.ActiveTab()
	if active == nil || active.FilePath == "" || a.isTemplateFileRel(active.FilePath) {
		t.Fatalf("expected new non-template experiment tab opened, got %+v", active)
	}
}

func TestSprint6GlobalMultiTimerDockDesktopAndMobile(t *testing.T) {
	remSoon := uint64(125) // 02:05
	remLater := uint64(900)
	selected := ""

	sh := &shell.Shell{
		OnTimerSelect: func(id string) {
			selected = id
		},
		ActiveTimers: []runs.ActiveTimer{
			{RunID: "vault:expA.asterml|s1", RunTitle: "37℃ 孵育", TimerID: "t1", ElapsedS: 10, RemainingS: &remSoon},
			{RunID: "vault:expB.asterml|s2", RunTitle: "离心等待", TimerID: "t2", ElapsedS: 20, RemainingS: &remLater},
		},
	}

	// Desktop 1200x800: status bar pill shows primary timer + MM:SS + +1 and fires OnTimerSelect.
	dt := ui.NewTester(sh.RenderSplitView, 1200, 800)
	dt.Frame()
	if !dt.HasText("02:05") || !dt.HasText("+1") {
		t.Fatalf("desktop status bar missing multi-timer dock pill (02:05 / +1): %v", dt.Texts())
	}
	if err := dt.Click("跳转到运行中实验"); err != nil {
		t.Fatalf("click desktop timer dock primary: %v", err)
	}
	dt.Frame()
	if selected != "vault:expA.asterml|s1" {
		t.Fatalf("desktop timer click selected %q, want vault:expA.asterml|s1", selected)
	}

	// Zero active timers: pill disappears completely.
	sh.ActiveTimers = nil
	sh.Invalidate()
	dt.Frame()
	if dt.HasText("02:05") || dt.HasText("37℃ 孵育") {
		t.Fatalf("expected timer dock hidden when 0 active timers: %v", dt.Texts())
	}

	// Mobile 402x874: mini floating capsule appears above bottom glass dock and fires OnTimerSelect.
	selected = ""
	sh.ForceMobilePreview = true
	sh.ActiveTimers = []runs.ActiveTimer{
		{RunID: "vault:expM.asterml|s3", RunTitle: "显色计时", TimerID: "t3", ElapsedS: 5, RemainingS: &remSoon},
		{RunID: "vault:expM2.asterml|s4", RunTitle: "封闭等待", TimerID: "t4", ElapsedS: 12, RemainingS: &remLater},
	}
	mt := ui.NewTester(sh.RenderSplitView, 402, 874)
	mt.Frame()
	if !mt.HasText("02:05") {
		t.Fatalf("mobile mini timer capsule missing 02:05: %v", mt.Texts())
	}
	if err := mt.Click("跳转到运行中计时器"); err != nil {
		t.Fatalf("click mobile mini timer capsule: %v", err)
	}
	mt.Frame()
	if selected != "vault:expM.asterml|s3" {
		t.Fatalf("mobile timer capsule click selected %q, want vault:expM.asterml|s3", selected)
	}

	// Verify pollTimers merges running vault timers (ignoring paused ones).
	now := time.Now()
	got := vaultTimersToActiveTimers([]vault.VaultTimerEntry{
		{RelPath: "a.asterml", DocTitle: "Exp A", StepID: "s1", TimerID: "t1", Title: "孵育", Status: "running", Mode: "countdown", PlannedSec: 600, ElapsedSec: 60},
		{RelPath: "b.asterml", DocTitle: "Exp B", StepID: "s2", TimerID: "t2", Title: "已暂停", Status: "paused", Mode: "countdown", PlannedSec: 600, ElapsedSec: 30},
	}, now)
	if len(got) != 1 || got[0].RunID != "vault:a.asterml|s1" || got[0].RemainingS == nil || *got[0].RemainingS != 540 {
		t.Fatalf("vaultTimersToActiveTimers unexpected result: %+v", got)
	}
}
