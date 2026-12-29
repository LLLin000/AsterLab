package main

import (
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LLLin000/AsterLab/pluginsdk"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/asterdoc"
	appplugins "asterlab-mygo-prototype/internal/plugins"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/modules/runs"
)

func countFilesRecursive(t *testing.T, root string) int {
	t.Helper()
	n := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".asterlab") {
				return filepath.SkipDir
			}
			return nil
		}
		n++
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	return n
}

func writeValid1x1PNG(t *testing.T, path string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.SetRGBA(0, 0, color.RGBA{R: 40, G: 110, B: 180, A: 255})
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create png %s: %v", path, err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode png %s: %v", path, err)
	}
}

// TestPluginHostIsolationAndLifecycle verifies AsterLab's real AsterPlugin v1 host
// contract without any external binary or mock server:
//   - Dormant by default: 0 child processes, 0 sidebar icons, 0 Ctrl+O extra tabs.
//   - Disabled URI scheme (`paper://`) is intercepted honestly without spawning subprocesses.
//   - Settings -> 插件 renders uninstalled card -> enable/disable lifecycle works cleanly.
//   - Citation insertion succeeds in Design mode and honestly refuses in Lab mode.
//   - External Markdown tab edits persist outside the Vault with zero Vault pollution.
func TestPluginHostIsolationAndLifecycle(t *testing.T) {
	// Guarantee zero dependency on any developer-local paperforge-core binary.
	t.Setenv("PAPERFORGE_CORE_BIN", "none")

	asterVault := filepath.Join(t.TempDir(), "AsterLabVault")
	pfVault := filepath.Join(t.TempDir(), "PaperForgeVault")

	projDir := filepath.Join(asterVault, "GelMA-水凝胶")
	if err := os.MkdirAll(filepath.Join(projDir, "data"), 0o755); err != nil {
		t.Fatalf("mkdir proj: %v", err)
	}
	expRel := "GelMA-水凝胶/EXP-01-GelMA成骨分化.md"
	expSrc := `---
title: GelMA 水凝胶成骨分化测试
date: "2026-12-27"
start_time: "09:00"
duration: "3d"
stage: planned
---

# GelMA 水凝胶成骨分化测试

对比快速松弛与慢速松弛 GelMA 水凝胶在 7 天培养周期内的 ALP 活性与矿化表现。

<step id="s1" day="0" at="09:00" duration="45m" mode="hands_on">
## 配制 5% GelMA 前体液

- [ ] 称量 0.5 g GelMA 冻干粉溶于 10 mL PBS（含 0.25% LAP 光引发剂）
- [ ] 37°C 避光水浴溶解 20 min，0.22 µm 滤膜除菌
</step>
`
	if err := os.WriteFile(filepath.Join(asterVault, filepath.FromSlash(expRel)), []byte(expSrc), 0o644); err != nil {
		t.Fatalf("write exp note: %v", err)
	}

	a, sh := newWiredFSMTestApp(t, asterVault)
	if a.tools != nil {
		a.tools.Pantry.Items = append(a.tools.Pantry.Items, runs.PantryItem{
			ID:        "PN-GELMA-01",
			Name:      "GelMA 甲基丙烯酰化明胶 (DS 60%)",
			LabelCode: "GELMA-60",
			Location:  "-20°C 冰箱 A 层",
			Status:    "opened",
		})
		sh.PantryItems = append(sh.PantryItems, shell.QuickPantryItem{
			ID:       "PN-GELMA-01",
			Name:     "GelMA 甲基丙烯酰化明胶 (DS 60%)",
			Location: "-20°C 冰箱 A 层",
			Status:   "opened",
		})
	}
	a.initPluginHost(appplugins.PaperForgeOptions{VaultDir: pfVault})
	defer a.closePluginHost()
	a.openVaultFileInActivePane(expRel, "GelMA 水凝胶成骨分化测试")

	// 1. Dormant-by-default invariants: 0 processes, 0 sidebar icons, 0 Ctrl+O extra tabs.
	if a.paperForgePlugin.Enabled() {
		t.Fatalf("expected PaperForge plugin dormant by default")
	}
	if a.paperForgePlugin.Store().Runtime.Client() != nil {
		t.Fatalf("expected nil CoreClient when plugin is dormant (0 child processes)")
	}
	if got := len(a.plugins.EnabledSidebarProviders()); got != 0 {
		t.Fatalf("expected 0 enabled sidebar providers when dormant, got %d", got)
	}
	if got := len(a.plugins.EnabledSearchProviders()); got != 0 {
		t.Fatalf("expected 0 enabled search providers when dormant, got %d", got)
	}
	if !a.handlePluginURI("paper://smith2025gel?p=4") {
		t.Fatalf("expected registered-but-disabled paper:// URI to be handled with friendly toast")
	}
	if a.paperForgePlugin.Store().Runtime.Client() != nil {
		t.Fatalf("disabled paper:// click must NOT spawn paperforge-core")
	}

	mountDesktop := func(dark bool) *ui.Tester {
		if dark {
			sh.ThemeSource = "dark"
			sh.ThemePreset = theme.PresetDarkroom
		} else {
			sh.ThemeSource = "light"
			sh.ThemePreset = theme.PresetPaper
		}
		return ui.NewTesterWith(func() {
			c := ui.Current()
			if dark {
				c.SetTheme(theme.DarkTheme())
			} else {
				c.SetTheme(theme.LightTheme())
			}
			sh.EnsureTabs()
			sh.SyncThemeLook()
			sh.RenderSplitView()
		}, 1360, 860, ui.TesterOptions{Dark: dark})
	}
	settleFrame := func(tt *ui.Tester) {
		tt.Frame()
		tt.Advance(350 * time.Millisecond)
		tt.Frame()
	}

	ttDormant := mountDesktop(false)
	settleFrame(ttDormant)
	if ttDormant.HasText("PaperForge 文献") {
		t.Fatalf("dormant PaperForge must not surface in desktop shell chrome")
	}
	sh.OpenPaletteWith("", "GelMA")
	settleFrame(ttDormant)
	if ttDormant.HasText("文献") {
		t.Fatalf("dormant PaperForge must not inject 文献 tab into Ctrl+O")
	}
	sh.ClosePalette()
	settleFrame(ttDormant)

	// 2. Settings -> 插件 before core binary is installed: Level 1 list + Level 2 honest missing-core gate.
	sh.OpenSettingsCategory("plugins")
	settleFrame(ttDormant)
	if !ttDormant.HasText("PaperForge 文献工作台") || !ttDormant.HasText("AsterPlugin v1.0") {
		t.Fatalf("Settings -> 插件 missing plugin metadata or protocol badge: %v", ttDormant.Texts())
	}
	if !ttDormant.HasText("需先安装核心") || !ttDormant.HasText("详情与设置") {
		t.Fatalf("expected honest missing-core badge & detail CTA on Level 1 plugin list, got: %v", ttDormant.Texts())
	}
	if ttDormant.HasText("安装并启用") || ttDormant.HasText("打开侧边栏") {
		t.Fatalf("missing-core plugin must NOT show 安装并启用 or 打开侧边栏, got: %v", ttDormant.Texts())
	}
	// Attempting to enable when paperforge-core is absent must be honestly refused.
	if err := a.plugins.SetEnabled(appplugins.PaperForgePluginID, true); err == nil {
		t.Fatalf("expected SetEnabled(true) to refuse when paperforge-core is absent")
	}
	if a.paperForgePlugin.Enabled() {
		t.Fatalf("expected PaperForge to remain disabled when paperforge-core is absent")
	}
	// Drill into Level 2 detail and verify `返回插件列表` + missing-core card + back navigation.
	if err := ttDormant.Click("详情与设置"); err != nil {
		t.Fatalf("Click 详情与设置: %v", err)
	}
	settleFrame(ttDormant)
	if !ttDormant.HasText("返回插件列表") || !ttDormant.HasText("前置核心组件尚未安装") {
		t.Fatalf("expected Level 2 plugin detail with 返回插件列表 and missing-core card, got: %v", ttDormant.Texts())
	}
	if err := ttDormant.Click("返回插件列表"); err != nil {
		t.Fatalf("Click 返回插件列表: %v", err)
	}
	settleFrame(ttDormant)
	if !ttDormant.HasText("详情与设置") {
		t.Fatalf("expected 返回插件列表 to return to Level 1 plugin list, got: %v", ttDormant.Texts())
	}

	// 3. Provision a local paperforge-core binary stub -> enabling now succeeds cleanly.
	stubCore := filepath.Join(t.TempDir(), "paperforge-core")
	if err := os.WriteFile(stubCore, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("write stub core: %v", err)
	}
	t.Setenv("PAPERFORGE_CORE_BIN", stubCore)
	if err := a.plugins.SetEnabled(appplugins.PaperForgePluginID, true); err != nil {
		t.Fatalf("SetEnabled(true) with core binary present: %v", err)
	}
	if !a.paperForgePlugin.Enabled() {
		t.Fatalf("expected PaperForge enabled after SetEnabled(true)")
	}
	pfStore := a.paperForgePlugin.Store()

	ttInstalled := mountDesktop(false)
	settleFrame(ttInstalled)
	if !ttInstalled.HasText("已就绪") && !ttInstalled.HasText("核心已连接") {
		t.Fatalf("expected ready status in Settings -> 插件 once core binary is present, got texts: %v", ttInstalled.Texts())
	}

	sh.CloseSettings()
	if err := sh.OpenPluginSidebar(appplugins.PaperForgePluginID); err != nil {
		t.Fatalf("OpenPluginSidebar: %v", err)
	}
	ttSidebarLight := mountDesktop(false)
	settleFrame(ttSidebarLight)
	ttSidebarDark := mountDesktop(true)
	settleFrame(ttSidebarDark)

	// 4. Ctrl+O registers 文献 tab & DOI priority action when enabled.
	sh.OpenPaletteWith("", "GelMA")
	ttCtrlO := mountDesktop(false)
	settleFrame(ttCtrlO)
	if !ttCtrlO.HasText("文献") {
		t.Fatalf("enabled PaperForge must add 文献 tab to Ctrl+O")
	}
	sh.OpenPaletteWith("papers", "10.1038/s41563-025-02104-x")
	settleFrame(ttCtrlO)
	if !ttCtrlO.HasText("一键抓取并入库 DOI") {
		t.Fatalf("expected DOI priority section when pasting DOI in Ctrl+O, texts=%v", ttCtrlO.Texts())
	}
	sh.ClosePalette()

	// 5. Citation insertion into Vault note (Design mode succeeds; Lab mode refuses honestly).
	if err := a.insertTextIntoActiveEditor("[@smith2025gel]"); err != nil {
		t.Fatalf("insertTextIntoActiveEditor in Design mode failed: %v", err)
	}
	ldAfter, err := a.docStore.Open(expRel)
	if err != nil {
		t.Fatalf("re-open exp note: %v", err)
	}
	if !strings.Contains(ldAfter.Source, "[@smith2025gel]") {
		t.Fatalf("expected citation inserted into Vault Markdown note, got:\n%s", ldAfter.Source)
	}
	if tab := sh.ActiveTab(); tab != nil {
		tab.Mode = shell.ModeLab
		if err := a.insertTextIntoActiveEditor("[@chen2024visco]"); err == nil {
			t.Fatalf("expected honest error when inserting citation in LabMode")
		}
		tab.Mode = shell.ModeEdit
	}

	// 6. External Markdown tab edits persist outside Vault with ZERO Vault pollution.
	extNotePath := filepath.Join(pfVault, "notes", "smith2025gel.md")
	if err := os.MkdirAll(filepath.Dir(extNotePath), 0o755); err != nil {
		t.Fatalf("mkdir ext notes: %v", err)
	}
	if err := os.WriteFile(extNotePath, []byte("# smith2025gel\n\n> Fast-relaxing GelMA hydrogels elevated ALP activity 2.8-fold. [p.4](paper://smith2025gel?p=4&annot=a1)\n"), 0o644); err != nil {
		t.Fatalf("write ext note: %v", err)
	}

	vaultFilesBefore := countFilesRecursive(t, asterVault)
	if err := a.openExternalMarkdownTab(extNotePath); err != nil {
		t.Fatalf("openExternalMarkdownTab(%s): %v", extNotePath, err)
	}
	activeTab := sh.ActiveTab()
	if activeTab == nil || activeTab.Kind != shell.TabExternalFile || activeTab.FilePath != extNotePath {
		t.Fatalf("expected active TabExternalFile for %s, got %+v", extNotePath, activeTab)
	}
	ttExtNote := mountDesktop(false)
	settleFrame(ttExtNote)
	if !ttExtNote.HasText("外部笔记") || !ttExtNote.HasText("smith2025gel.md") {
		t.Fatalf("expected external note tab header & badge rendered cleanly")
	}

	origNoteBytes, err := os.ReadFile(extNotePath)
	if err != nil {
		t.Fatalf("read external note: %v", err)
	}
	updatedNote := string(origNoteBytes) + "\n- 已复核第 4 页 ALP 数据。\n"
	if err := a.commitExternalMarkdownEdit(extNotePath, updatedNote); err != nil {
		t.Fatalf("commitExternalMarkdownEdit: %v", err)
	}
	afterNoteBytes, err := os.ReadFile(extNotePath)
	if err != nil {
		t.Fatalf("re-read external note: %v", err)
	}
	if !strings.Contains(string(afterNoteBytes), "已复核第 4 页 ALP 数据") {
		t.Fatalf("expected external note edits saved atomically outside Vault")
	}
	if vaultFilesAfter := countFilesRecursive(t, asterVault); vaultFilesAfter != vaultFilesBefore {
		t.Fatalf("external Markdown tab polluted AsterLab Vault! before=%d after=%d", vaultFilesBefore, vaultFilesAfter)
	}

	// 7. Disable cleanup: stops child process cleanly and collapses right plugin tab.
	if err := a.plugins.SetEnabled(appplugins.PaperForgePluginID, false); err != nil {
		t.Fatalf("SetEnabled(false): %v", err)
	}
	ttAfterDisable := mountDesktop(false)
	settleFrame(ttAfterDisable)
	if a.paperForgePlugin.Enabled() {
		t.Fatalf("expected PaperForge disabled after SetEnabled(false)")
	}
	if cl := pfStore.Runtime.Client(); cl != nil && cl.Running() {
		t.Fatalf("expected paperforge-core child process stopped on disable")
	}
	if len(a.plugins.EnabledSidebarProviders()) != 0 {
		t.Fatalf("expected 0 enabled sidebar providers after disable")
	}
	if sh.RightTab == shell.RightTabPlugin {
		t.Fatalf("expected right drawer to fall back from RightTabPlugin after disable")
	}
}

// TestPluginHostEditorPaperURILinksAndWorkspaceCopy verifies Live Markdown preview
// rendering of `[label](paper://...)` links, workspace copy routing (`data/` vs project root),
// and AsterPlugin v1 manifest validation.
func TestPluginHostEditorPaperURILinksAndWorkspaceCopy(t *testing.T) {
	t.Setenv("PAPERFORGE_CORE_BIN", "none")

	asterVault := filepath.Join(t.TempDir(), "AsterCopyVault")
	if err := os.MkdirAll(filepath.Join(asterVault, "ExoGel"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	noteRel := "ExoGel/notes.md"
	noteSrc := "# ExoGel 文献记录\n\n关键结论见 [Smith 2025 · p.4](paper://smith2025gel?p=4&annot=a1)。\n"
	if err := os.WriteFile(filepath.Join(asterVault, filepath.FromSlash(noteRel)), []byte(noteSrc), 0o644); err != nil {
		t.Fatalf("write note: %v", err)
	}

	a, _ := newWiredFSMTestApp(t, asterVault)
	a.initPluginHost(appplugins.PaperForgeOptions{VaultDir: t.TempDir()})
	defer a.closePluginHost()
	a.openVaultFileInActivePane(noteRel, "ExoGel 文献记录")

	var clickedURI string
	doc, err := asterdoc.Parse(noteSrc)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	v := &asterdoc.View{
		Registry:    asterdoc.BuiltinRegistry(),
		Doc:         doc,
		UnifiedLive: true,
		Mode:        asterdoc.ModeDesign,
		BaseDir:     asterVault,
		OnOpenPluginURI: func(rawURI string) bool {
			clickedURI = rawURI
			return true
		},
	}
	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		v.Render()
	}, 720, 320, ui.TesterOptions{Dark: false})
	tt.Frame()
	if !tt.HasText("Smith 2025 · p.4") {
		t.Fatalf("expected clickable plugin URI badge text in Live Markdown Preview, texts=%v", tt.Texts())
	}
	if err := tt.Click("Smith 2025 · p.4"); err != nil {
		t.Fatalf("expected plugin URI badge to be clickable: %v", err)
	}
	tt.Frame()
	if clickedURI != "paper://smith2025gel?p=4&annot=a1" {
		t.Fatalf("expected clicked plugin URI paper://smith2025gel?p=4&annot=a1, got %q", clickedURI)
	}

	// CopyToWorkspaceData routes images into <project>/data/ and .md into <project>/.
	extDir := t.TempDir()
	figSrc := filepath.Join(extDir, "fig3a.png")
	mdSrc := filepath.Join(extDir, "smith2025gel.md")
	writeValid1x1PNG(t, figSrc)
	if err := os.WriteFile(mdSrc, []byte("# Copied Note\n"), 0o644); err != nil {
		t.Fatalf("write mdSrc: %v", err)
	}

	figRel, err := a.copyFileToWorkspaceData(figSrc, "fig3a.png")
	if err != nil {
		t.Fatalf("copyFileToWorkspaceData(png): %v", err)
	}
	if figRel != "ExoGel/data/fig3a.png" {
		t.Fatalf("expected figure copied to ExoGel/data/fig3a.png, got %q", figRel)
	}
	mdRel, err := a.copyFileToWorkspaceData(mdSrc, "smith2025gel.md")
	if err != nil {
		t.Fatalf("copyFileToWorkspaceData(md): %v", err)
	}
	if mdRel != "ExoGel/smith2025gel.md" {
		t.Fatalf("expected markdown copied to ExoGel/smith2025gel.md, got %q", mdRel)
	}

	p, ok := a.plugins.Get(appplugins.PaperForgePluginID)
	if !ok || p == nil {
		t.Fatalf("expected PaperForge registered in PluginRegistry")
	}
	if err := pluginsdk.ValidateManifest(p.Manifest()); err != nil {
		t.Fatalf("PaperForge manifest invalid: %v", err)
	}
}
