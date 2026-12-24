package shell

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/vault"
)

func TestSprint4SearchSnippetCenteredAndRejectsGibberish(t *testing.T) {
	raw := "实验记录开头包含大量背景说明、缓冲液配制参数、对照孔排布以及温湿度信息，直到句尾才记录到目标现象：气泡偏离并导致读数波动需要复核。"
	snip := centerSearchSnippet(raw, "气泡偏离", 36)
	if !strings.Contains(snip, "气泡偏离") {
		t.Fatalf("expected centered snippet to keep matched keyword, got %q", snip)
	}
	if !strings.HasPrefix(snip, "…") {
		t.Fatalf("expected leading ellipsis when match is near end, got %q", snip)
	}

	sh := &Shell{
		GlobalSearchQuery: "LOT-MK8821ERK2-Thr202气泡偏离",
		OnGlobalSearch: func(q string) []vault.SearchHit {
			return []vault.SearchHit{
				{RelPath: "a.asterml", Title: "2026-12-20 HUVEC 实验记录", Snippet: "语义相近 · LOT-AB4821 细胞培养出现气泡偏离"},
				{RelPath: "b.asterml", Title: "CCK-8 药物敏感性测定", Snippet: "语义相近 · OD450 吸光度读数"},
			}
		},
	}
	sh.refreshGlobalSearch()
	if len(sh.GlobalSearchHits) != 0 {
		t.Fatalf("expected gibberish query to reject noisy semantic fallbacks, got %+v", sh.GlobalSearchHits)
	}

	// Genuine substring semantic hit still survives when no exact hit exists.
	sh.GlobalSearchQuery = "VEGF"
	sh.OnGlobalSearch = func(q string) []vault.SearchHit {
		return []vault.SearchHit{
			{RelPath: "v.asterml", Title: "血管成管方案", Snippet: "语义相近 · 含 VEGF 梯度诱导"},
		}
	}
	sh.refreshGlobalSearch()
	if len(sh.GlobalSearchHits) != 1 || sh.GlobalSearchHits[0].RelPath != "v.asterml" {
		t.Fatalf("expected genuine semantic hit to remain, got %+v", sh.GlobalSearchHits)
	}
}

func TestSprint4PaletteReagentLotAndFilenameDisambiguation(t *testing.T) {
	sh := &Shell{
		PaletteMode:  "pantry",
		PaletteQuery: "LOT-AB4821",
		PantryItems: []QuickPantryItem{
			{
				ID:            "p-1",
				Name:          "ERK2 兔单抗",
				Location:      "-20°C 冰箱 · A2",
				Status:        "opened",
				LotNumber:     "LOT-AB4821",
				CatalogNumber: "CAT-9910",
			},
			{
				ID:            "p-2",
				Name:          "PBS 缓冲液",
				Location:      "常温架 · B1",
				Status:        "unopened",
				LotNumber:     "LOT-PBS001",
				CatalogNumber: "CAT-1002",
			},
		},
	}
	entries := sh.buildPaletteEntries()
	if len(entries) != 1 || entries[0].pantryID != "p-1" {
		t.Fatalf("expected LOT-AB4821 to match only p-1, got %+v", entries)
	}

	sh.PaletteQuery = "CAT-9910"
	entries = sh.buildPaletteEntries()
	if len(entries) != 1 || entries[0].pantryID != "p-1" {
		t.Fatalf("expected catalog number CAT-9910 to match p-1, got %+v", entries)
	}

	// Duplicate experiment titles in the same folder include disambiguating filenames.
	sh.PaletteMode = "files"
	sh.PaletteQuery = "HUVEC 测定"
	sh.Experiments = []ExperimentItem{
		{ID: "e1", Folder: "Fig4", Title: "HUVEC 测定", FilePath: "Fig4/huvec.asterml", FileName: "huvec.asterml", Date: "2026-12-20", Stage: StageDraft},
		{ID: "e2", Folder: "Fig4", Title: "HUVEC 测定", FilePath: "Fig4/huvec 2.asterml", FileName: "huvec 2.asterml", Date: "2026-12-20", Stage: StageDraft},
	}
	entries = sh.buildPaletteEntries()
	if len(entries) < 2 {
		t.Fatalf("expected both duplicate experiments, got %+v", entries)
	}
	if !strings.Contains(entries[0].subtitle, "huvec.asterml") && !strings.Contains(entries[1].subtitle, "huvec.asterml") {
		t.Fatalf("expected huvec.asterml disambiguator in subtitles, got %q / %q", entries[0].subtitle, entries[1].subtitle)
	}
	if !strings.Contains(entries[0].subtitle, "huvec 2.asterml") && !strings.Contains(entries[1].subtitle, "huvec 2.asterml") {
		t.Fatalf("expected huvec 2.asterml disambiguator in subtitles, got %q / %q", entries[0].subtitle, entries[1].subtitle)
	}
}

func TestSprint4HotkeyBackslashAndUnbound(t *testing.T) {
	ks := parsePrimaryKeyShortcut(`Ctrl+\`)
	if ks.Mods != ui.Cmd || ks.Key != ui.KeyBackslash {
		t.Fatalf("unexpected parsed Ctrl+\\ shortcut: %+v", ks)
	}
	disp := formatKeyShortcutDisplay(ks)
	if disp == "" || !strings.Contains(disp, `\`) {
		t.Fatalf("expected Ctrl+\\ display to include backslash, got %q", disp)
	}
	acc := formatKeyShortcutAccelerator(ks)
	if rt := parsePrimaryKeyShortcut(acc); rt != ks {
		t.Fatalf("round-trip failed: acc=%q got=%+v want=%+v", acc, rt, ks)
	}
	if specDisp := formatHotkeySpecDisplay(`Ctrl+\`); !strings.Contains(specDisp, `\`) {
		t.Fatalf("expected formatHotkeySpecDisplay to keep backslash, got %q", specDisp)
	}

	for _, unbound := range []string{"", "   ", "none", "UNBOUND"} {
		if !isUnboundHotkeySpec(unbound) {
			t.Fatalf("expected %q to be treated as unbound", unbound)
		}
		if got := parseHotkeySpec(unbound); len(got) != 0 {
			t.Fatalf("expected parseHotkeySpec(%q) empty, got %+v", unbound, got)
		}
		if got := parsePrimaryKeyShortcut(unbound); !got.IsZero() {
			t.Fatalf("expected parsePrimaryKeyShortcut(%q) zero, got %+v", unbound, got)
		}
		if got := formatHotkeySpecDisplay(unbound); got != "" {
			t.Fatalf("expected formatHotkeySpecDisplay(%q) empty, got %q", unbound, got)
		}
		if hotkeysConflict(unbound, `Ctrl+\`) {
			t.Fatalf("unbound spec %q must not conflict", unbound)
		}
	}

	if !hotkeysConflict("Ctrl+K / Ctrl+O", "Ctrl+O") {
		t.Fatalf("expected Ctrl+K / Ctrl+O and Ctrl+O to conflict")
	}
	if hotkeysConflict(`Ctrl+\`, "Ctrl+K") {
		t.Fatalf("expected Ctrl+\\ and Ctrl+K not to conflict")
	}
}

func TestSprint4TourCopyAndAlignedHighlights(t *testing.T) {
	step1 := workbenchTourSteps[0]
	if !strings.Contains(step1.Summary, "最左侧") || strings.Contains(step1.Summary, "顶部") {
		t.Fatalf("expected Step 1 summary to say 最左侧 (not 顶部), got %q", step1.Summary)
	}
	step5Joined := strings.Join(workbenchTourSteps[4].Tips, " ")
	if strings.Contains(step5Joined, "「指南」") || !strings.Contains(step5Joined, "指南图标") {
		t.Fatalf("expected Step 5 copy to reference 指南图标, got %q", step5Joined)
	}

	geom := tourChromeGeom{
		WinW:         1280,
		WinH:         820,
		TitleBarH:    44,
		LeftRibbonW:  40,
		LeftSidebarW: 244,
		RightRailW:   36,
		RightDrawerW: 280,
		StatusBarH:   28,
		DocHeaderH:   44,
	}
	leftRect := tourHighlightRect("left", geom)
	if leftRect.Top < geom.TitleBarH {
		t.Fatalf("Step 1 highlight overlaps titlebar: top=%v titleBarH=%v", leftRect.Top, geom.TitleBarH)
	}
	topRect := tourHighlightRect("top", geom)
	if topRect.Top < geom.TitleBarH {
		t.Fatalf("Step 2 highlight sits on titlebar/tabbar: top=%v titleBarH=%v", topRect.Top, geom.TitleBarH)
	}
	centerRect := tourHighlightRect("center", geom)
	if centerRect.Top <= topRect.Top {
		t.Fatalf("Step 3 highlight should sit below document header: center.Top=%v top.Top=%v", centerRect.Top, topRect.Top)
	}
	rightRect := tourHighlightRect("right", geom)
	if rightRect.Top < geom.TitleBarH || rightRect.Left+rightRect.Width > geom.WinW {
		t.Fatalf("Step 5 highlight out of bounds: %+v", rightRect)
	}
}

func TestSprint4FileTreeLabelsConflictHideAndFolderDeleteConfirm(t *testing.T) {
	if got := treeFolderDisplayName(&vault.TreeNode{Name: "templates", IsDir: true, IsSystem: true}); got != "实验模板" {
		t.Fatalf("expected 实验模板, got %q", got)
	}
	if got := treeFolderDisplayName(&vault.TreeNode{Name: "assets", IsDir: true, IsSystem: true}); got != "图片与附件" {
		t.Fatalf("expected 图片与附件, got %q", got)
	}
	if !isSyncConflictNode(&vault.TreeNode{Name: "exp.sync-conflict-devB-20261224.asterml", IsDir: false}) {
		t.Fatalf("expected sync-conflict file to be hidden")
	}
	if isSyncConflictNode(&vault.TreeNode{Name: "exp.asterml", IsDir: false}) {
		t.Fatalf("normal .asterml file must not be hidden")
	}

	var deleted []string
	var createdIn []string
	sh := &Shell{
		SelectedTreePath: "Fig4",
		VaultTree: &vault.TreeNode{
			IsDir: true,
			Children: []*vault.TreeNode{
				{Name: "Fig4", RelPath: "Fig4", IsDir: true, Children: []*vault.TreeNode{
					{Name: "a.asterml", RelPath: "Fig4/a.asterml"},
					{Name: "a.sync-conflict-peer-1.asterml", RelPath: "Fig4/a.sync-conflict-peer-1.asterml"},
				}},
				{Name: "templates", RelPath: "templates", IsDir: true, IsSystem: true},
				{Name: "assets", RelPath: "assets", IsDir: true, IsSystem: true},
			},
		},
		OnVaultDelete:     func(rel string) { deleted = append(deleted, rel) },
		OnVaultCreateFile: func(folder, date string) { createdIn = append(createdIn, folder) },
	}
	defer clearFolderDeleteState(sh)

	// Accessible labels on rendered file tree use Chinese display names.
	tt := render(func() {
		sh.RenderNavigation()
		sh.renderVaultDialogs()
	}, 360, 640)
	if !tt.HasText("实验模板") || !tt.HasText("图片与附件") {
		t.Fatalf("expected localized folder labels in tree, got %v", tt.Texts())
	}
	if tt.HasText("a.sync-conflict-peer-1.asterml") {
		t.Fatalf("expected sync-conflict file hidden from tree, got %v", tt.Texts())
	}
	if got := sh.selectedTreeFolder(); got != "Fig4" {
		t.Fatalf("expected selectedTreeFolder()=Fig4, got %q", got)
	}
	sh.triggerVaultNewFile(sh.selectedTreeFolder())
	if sh.CreateTargetFolder != "Fig4" || len(createdIn) != 1 || createdIn[0] != "Fig4" || !sh.folderOpen["Fig4"] {
		t.Fatalf("expected new file to target & expand Fig4: target=%q createdIn=%v open=%v", sh.CreateTargetFolder, createdIn, sh.folderOpen["Fig4"])
	}

	// Folder delete waits for confirmation and renders neutral confirmation dialog.
	sh.requestDeleteFolder("Fig4", "Fig4")
	ttDlg := render(func() {
		sh.RenderNavigation()
		sh.renderVaultDialogs()
	}, 640, 640)
	if !ttDlg.HasText("移入回收站？") {
		t.Fatalf("expected delete confirmation dialog text, got %v", ttDlg.Texts())
	}
	if len(deleted) != 0 {
		t.Fatalf("expected no immediate delete before confirm, got %v", deleted)
	}
	sh.cancelPendingDeleteFolder()
	if len(deleted) != 0 {
		t.Fatalf("expected cancel not to delete, got %v", deleted)
	}
	sh.requestDeleteFolder("Fig4", "Fig4")
	sh.confirmPendingDeleteFolder()
	if len(deleted) != 1 || deleted[0] != "Fig4" {
		t.Fatalf("expected confirm to delete Fig4 once, got %v", deleted)
	}
}
