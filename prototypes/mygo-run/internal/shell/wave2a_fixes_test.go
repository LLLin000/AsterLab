package shell

import (
	"testing"

	"github.com/LLLin000/AsterUI/components"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/vault"
)

func TestSettingsSelectStaysLiveAcrossMultipleChanges(t *testing.T) {
	sh := &Shell{}
	val := "a"
	var seen []string
	opts := []components.SelectOption[string]{
		{Value: "a", Label: "选项 A"},
		{Value: "b", Label: "选项 B"},
		{Value: "c", Label: "选项 C"},
	}

	tt := render(func() {
		sh.withHost(func() {
			settingsSelect(sh, "multi-sel-test", val, opts, 120, func(v string) {
				seen = append(seen, v)
				val = v
				sh.Invalidate()
			})
		})
	}, 600, 300)
	tt.Frame()

	for _, next := range []string{"b", "c", "a"} {
		st := sh.mobileExtra()
		sig := st.selectSigs["multi-sel-test"].(*ui.Signal[string])
		sig.Set(next)
		tt.Frame()
		if val != next {
			t.Fatalf("after switching to %q, val=%q (seen=%v)", next, val, seen)
		}
	}
	if len(seen) != 3 || seen[0] != "b" || seen[1] != "c" || seen[2] != "a" {
		t.Fatalf("expected [b c a], got %v", seen)
	}
}

func TestGlobalSearchFiltersWeakSemanticFallbacks(t *testing.T) {
	sh := &Shell{
		GlobalSearchQuery: "HUVEC",
		OnGlobalSearch: func(q string) []vault.SearchHit {
			return []vault.SearchHit{
				{RelPath: "a.asterml", Title: "实测空白实验", Snippet: "语义相近 · 根目录 · 未排期"},
				{RelPath: "b.asterml", Title: "无关文档", Snippet: "语义相近 · 细胞培养"},
			}
		},
	}
	sh.refreshGlobalSearch()
	if len(sh.GlobalSearchHits) != 0 {
		t.Fatalf("expected weak semantic hits filtered out, got %+v", sh.GlobalSearchHits)
	}

	sh.OnGlobalSearch = func(q string) []vault.SearchHit {
		return []vault.SearchHit{
			{RelPath: "exact.asterml", Title: "HUVEC 管腔实验", Snippet: "接种 HUVEC 细胞"},
			{RelPath: "sem.asterml", Title: "HUVEC 相关对照", Snippet: "语义相近 · 内皮细胞"},
		}
	}
	sh.refreshGlobalSearch()
	if len(sh.GlobalSearchHits) != 1 || sh.GlobalSearchHits[0].RelPath != "exact.asterml" {
		t.Fatalf("expected only exact hit when exact matches exist, got %+v", sh.GlobalSearchHits)
	}
}

func TestPaletteCommandsIncludeOpenSettings(t *testing.T) {
	sh := &Shell{
		PaletteMode:  "commands",
		PaletteQuery: "设置",
	}
	entries := sh.buildPaletteEntries()
	found := false
	for _, e := range entries {
		if e.title == "打开设置" {
			found = true
			if e.shortcut != "Ctrl+," {
				t.Fatalf("expected Ctrl+, shortcut, got %q", e.shortcut)
			}
		}
	}
	if !found {
		t.Fatalf("expected 打开设置 when searching 设置 in commands mode, got %d entries", len(entries))
	}
}

func TestCycleTabInActivePaneWraps(t *testing.T) {
	sh := &Shell{}
	sh.EnsureTabs()
	sh.OpenCalendarTab()
	sh.OpenPantryTab()
	pane := sh.findPane(sh.ActivePaneID)
	if pane == nil || len(pane.Tabs) < 3 {
		t.Fatalf("expected >= 3 tabs")
	}
	start := pane.ActiveTabID
	sh.CycleTabInActivePane(1)
	if pane.ActiveTabID == start {
		t.Fatalf("expected CycleTabInActivePane(1) to advance tab")
	}
	sh.CycleTabInActivePane(-1)
	if pane.ActiveTabID != start {
		t.Fatalf("expected CycleTabInActivePane(-1) to wrap back to %q, got %q", start, pane.ActiveTabID)
	}
}

func TestSettingsRendersRecoverySnapshotHook(t *testing.T) {
	called := ""
	sh := &Shell{
		VaultSettingsOpen: true,
		SettingsView:      SettingsState{Category: "vault", Query: "历史版本快照"},
		CurrentDocRelPath: "demo/test.asterml",
		RenderRecoverySnapshots: func(relPath string) {
			called = relPath
			ui.Text("DIFF-VIEW-WIRED")
		},
	}
	tt := render(sh.RenderSplitView, 1280, 800)
	tt.Frame()
	if called != "demo/test.asterml" {
		t.Fatalf("expected RenderRecoverySnapshots called with demo/test.asterml, got %q", called)
	}
	if !tt.HasText("DIFF-VIEW-WIRED") {
		t.Fatalf("expected rendered recovery hook content")
	}
}

func TestNarrowWindowAutoCollapseAndRestore(t *testing.T) {
	sh := &Shell{}
	sh.EnsureTabs()
	sh.OpenFileInPane(sh.ActivePaneID, "exp/a.asterml", "A", ModeEdit, false)
	if sh.leftCollapsed {
		t.Fatal("expected left sidebar initially expanded")
	}
	tt := render(sh.RenderSplitView, 960, 700)
	tt.Frame()
	if !sh.leftCollapsed {
		t.Fatal("expected left sidebar auto-collapsed on 960px document tab")
	}

	ttWide := render(sh.RenderSplitView, 1280, 700)
	ttWide.Frame()
	if sh.leftCollapsed {
		t.Fatal("expected left sidebar restored on 1280px width")
	}
}

func TestApplyThemeChoiceFlipsDarkModeImmediately(t *testing.T) {
	sh := &Shell{
		VaultSettingsOpen: true,
		ThemeSource:       "light",
	}
	tt := render(sh.RenderSplitView, 1280, 800)
	tt.Frame()
	if sh.cachedTheme != nil && sh.cachedTheme.Dark {
		t.Fatal("expected initial light theme")
	}

	sh.ThemeSource = "dark"
	sh.Invalidate()
	tt.Frame()
	if sh.cachedTheme == nil || !sh.cachedTheme.Dark {
		t.Fatal("expected dark theme after switching ThemeSource to dark")
	}

	sh.ThemeSource = "light"
	sh.Invalidate()
	tt.Frame()
	if sh.cachedTheme == nil || sh.cachedTheme.Dark {
		t.Fatal("expected light theme after switching ThemeSource back to light")
	}
}
