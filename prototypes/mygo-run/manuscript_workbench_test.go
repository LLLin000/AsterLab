package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/shell"
)

func TestManuscriptWorkbench(t *testing.T) {
	outDir := os.Getenv("ASTERLAB_VISUAL_DIR")
	if outDir == "" {
		outDir = t.TempDir()
	} else if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	huvecBytes, err := os.ReadFile("internal/asterdoc/testdata/huvec-tube.asterml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	huvecSrc := string(huvecBytes)

	vRoot := t.TempDir()
	sh := &shell.Shell{
		TodayDate:          "2026-12-08",
		SelectedDate:       "2026-12-08",
		DefaultPlateFormat: 96,
		DefaultExcessPct:   20,
	}
	a := &app{shell: sh}
	if err := a.initVaultWorkspace(vRoot); err != nil {
		t.Fatalf("initVaultWorkspace: %v", err)
	}
	sh.RenderTabContent = a.renderVaultTabContent
	sh.EnsureTabs()

	entry, err := a.vault.CreateExperiment("HUVEC", "HUVEC 成管实验", "2026-12-08", huvecSrc)
	if err != nil {
		t.Fatalf("CreateExperiment: %v", err)
	}
	a.refreshVaultTreeAndCalendar()

	sh.OpenFileInPane(sh.ActivePaneID, entry.RelPath, entry.Title, shell.ModeEdit, true)

	// 1. Desktop light (1360x900): open in Edit, click "手稿", verify manuscript.View renders, switch back to "编辑"
	renderVisualPNGSteps(t, outDir, "ms_workbench_desktop_light.png", 1360, 900, false, func() {
		sh.RenderSplitView()
	}, func(tt *ui.Tester) {
		tt.Frame()
		tab := sh.ActiveTab()
		if tab == nil || tab.Mode != shell.ModeEdit {
			t.Fatalf("expected initial ModeEdit, got %+v", tab)
		}

		if err := tt.Click("更多文档操作"); err != nil {
			t.Fatalf("open more menu for manuscript: %v", err)
		}
		tt.Frame()
		if err := tt.Click("出版 / 手稿预览"); err != nil {
			t.Fatalf("click 出版 / 手稿预览 menu item: %v", err)
		}
		tt.Frame()
		tt.Frame()

		tab = sh.ActiveTab()
		if tab == nil || tab.Mode != shell.ModeManuscript {
			t.Fatalf("expected ModeManuscript after clicking 手稿, got %+v", tab)
		}
		if !tt.HasText("按实验分组对齐") {
			t.Fatalf("expected manuscript.View design index header to render, texts=%q", tt.Texts())
		}
		if !tt.HasText("3% GelMA + VEGF") {
			t.Fatalf("expected manuscript.View to render design index group, texts=%q", tt.Texts())
		}
	})

	// 2. Verify switching back to "编辑" restores ModeEdit cleanly
	ttSwitch := ui.NewTesterWith(func() {
		sh.RenderSplitView()
	}, 1360, 900, ui.TesterOptions{Dark: false})
	ttSwitch.Frame()
	if err := ttSwitch.Click("返回编辑"); err != nil {
		t.Fatalf("click 返回编辑 button: %v", err)
	}
	ttSwitch.Frame()
	if tab := sh.ActiveTab(); tab == nil || tab.Mode != shell.ModeEdit {
		t.Fatalf("expected ModeEdit after clicking 编辑, got %+v", tab)
	}

	// 3. Verify per-tab manuscript state cache refreshes on source change
	pane := sh.ActivePane()
	tab := sh.ActiveTab()
	if pane == nil || tab == nil {
		t.Fatalf("missing active pane/tab")
	}
	viewKey := pane.ID + "|" + tab.ID + "|" + tab.FilePath
	ldBefore, err := a.docStore.Open(entry.RelPath)
	if err != nil {
		t.Fatalf("docStore.Open before: %v", err)
	}
	st1 := a.cachedManuscriptState(viewKey, ldBefore.Source, ldBefore.Parsed)
	st2 := a.cachedManuscriptState(viewKey, ldBefore.Source, ldBefore.Parsed)
	if st1 != st2 {
		t.Fatalf("expected cachedManuscriptState to return same *manuscript.State when source unchanged")
	}
	updatedSrc := strings.Replace(ldBefore.Source, "GelMA 浓度实验分组", "GelMA 浓度梯度分组（已更新）", 1)
	if err := a.commitDocumentEdit(entry.RelPath, updatedSrc, true); err != nil {
		t.Fatalf("commitDocumentEdit: %v", err)
	}
	ldAfter, err := a.docStore.Open(entry.RelPath)
	if err != nil {
		t.Fatalf("docStore.Open after: %v", err)
	}
	st3 := a.cachedManuscriptState(viewKey, ldAfter.Source, ldAfter.Parsed)
	if st3 == st1 {
		t.Fatalf("expected cachedManuscriptState to refresh *manuscript.State on source change")
	}

	// Restore original source before dark/mobile visual captures
	if err := a.commitDocumentEdit(entry.RelPath, huvecSrc, true); err != nil {
		t.Fatalf("restore commitDocumentEdit: %v", err)
	}

	// 4. Desktop dark (1360x900)
	sh.SetActiveTabMode(shell.ModeManuscript)
	renderVisualPNGSteps(t, outDir, "ms_workbench_desktop_dark.png", 1360, 900, true, func() {
		sh.RenderSplitView()
	}, func(tt *ui.Tester) {
		tt.Frame()
		if !tt.HasText("按实验分组对齐") {
			t.Fatalf("expected dark manuscript.View design index header to render")
		}
		if !tt.HasText("3% GelMA + VEGF") {
			t.Fatalf("expected dark manuscript.View to render design index group")
		}
	})

	// 5. Mobile (402x874)
	renderVisualPNGSteps(t, outDir, "ms_workbench_mobile_402x874.png", 402, 874, false, func() {
		sh.RenderSplitView()
	}, func(tt *ui.Tester) {
		tt.Frame()
		if !tt.HasText("按实验分组对齐") {
			t.Fatalf("expected mobile manuscript.View design index header to render, texts=%q", tt.Texts())
		}
		if !tt.HasText("3% GelMA + VEGF") {
			t.Fatalf("expected mobile manuscript.View to render design index group")
		}
	})

	_ = filepath.Clean(outDir)
}
