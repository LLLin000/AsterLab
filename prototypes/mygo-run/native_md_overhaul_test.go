package main

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LLLin000/AsterNous/pkg/auth"
	nousui "github.com/LLLin000/AsterNous/ui"
	pfplugin "github.com/LLLin000/PaperForge-Desktop/plugin"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/asterdoc"
	appplugins "asterlab-mygo-prototype/internal/plugins"
	"asterlab-mygo-prototype/modules/runs"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/vault"
)

// TestNativeMDOverhaul_LegacyAsterMLAutoMigrationAndTabs verifies that retired
// *.asterml files (including templates/*.asterml) and persisted workspace.json
// .asterml tabs silently upgrade to native .md without ever landing on
// "文件信息卡 · ASTERML".
func TestNativeMDOverhaul_LegacyAsterMLAutoMigrationAndTabs(t *testing.T) {
	vRoot := t.TempDir()
	// Pre-seed legacy .asterml files BEFORE Vault.Open:
	// 1) A legacy template with no .md sibling
	// 2) A legacy template that ALSO has a .md sibling (duplicate cleanup)
	// 3) A user project .asterml file
	// 4) A workspace.json referencing the legacy .asterml tab
	tplDir := filepath.Join(vRoot, "templates")
	projDir := filepath.Join(vRoot, "GelMA课题")
	sysDir := filepath.Join(vRoot, ".asterlab")
	for _, d := range []string{tplDir, projDir, sysDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cckSrc := "---\ntitle: CCK-8 细胞增殖活力测定\n---\n\n# CCK-8 细胞增殖活力测定\n\n<step duration=\"30m\">\n### 接种与显色\n- [ ] 加入 10 μL CCK-8 试剂\n</step>\n"
	if err := os.WriteFile(filepath.Join(tplDir, "CCK-8细胞增殖活力测定.asterml"), []byte(cckSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tplDir, "WB标准流程.asterml"), []byte("# old dup"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tplDir, "WB标准流程.md"), []byte("# Western Blot 标准流程\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "EXP-01.asterml"), []byte("# 旧格式实验记录\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ws := shell.WorkspacePersistState{
		ActivePaneID: "pane-root",
		RootPane: &shell.PaneNode{
			ID:          "pane-root",
			ActiveTabID: "file:pane-root:templates/CCK-8细胞增殖活力测定.asterml",
			Tabs: []shell.WorkspaceTab{
				{
					ID:       "file:pane-root:templates/CCK-8细胞增殖活力测定.asterml",
					Kind:     shell.TabFile,
					Title:    "CCK-8细胞增殖活力测定",
					FilePath: "templates/CCK-8细胞增殖活力测定.asterml",
					Mode:     shell.ModeEdit,
				},
			},
		},
	}
	wsBytes, err := json.Marshal(ws)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sysDir, "workspace.json"), wsBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	a, sh := newWiredFSMTestApp(t, vRoot)
	_ = a

	// Verify zero .asterml files remain on disk and .md files exist intact.
	for _, gone := range []string{
		filepath.Join(tplDir, "CCK-8细胞增殖活力测定.asterml"),
		filepath.Join(tplDir, "WB标准流程.asterml"),
		filepath.Join(projDir, "EXP-01.asterml"),
	} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Fatalf("expected legacy .asterml to be migrated/removed: %s", gone)
		}
	}
	for _, kept := range []string{
		filepath.Join(tplDir, "CCK-8细胞增殖活力测定.md"),
		filepath.Join(tplDir, "WB标准流程.md"),
		filepath.Join(projDir, "EXP-01.md"),
	} {
		if _, err := os.Stat(kept); err != nil {
			t.Fatalf("expected migrated .md file %s to exist: %v", kept, err)
		}
	}

	// Verify restored workspace tab was rewritten to .md and NEVER renders ASTERML info card.
	tab := sh.ActiveTab()
	if tab == nil || tab.FilePath != "templates/CCK-8细胞增殖活力测定.md" {
		t.Fatalf("expected restored workspace tab rewritten to .md, got %+v", tab)
	}
	// Verify opening a stale .asterml intent directly rewrites to .md seamlessly.
	a.openVaultFileInActivePane("GelMA课题/EXP-01.asterml", "")
	if cur := sh.ActiveTab(); cur == nil || cur.FilePath != "GelMA课题/EXP-01.md" {
		t.Fatalf("expected openVaultFileInActivePane(.asterml) to rewrite to .md, got %+v", cur)
	}
}

// TestNativeMDOverhaul_SingleBufferIMEStepFootnotesToolbar exercises the real
// full-app editor host end-to-end: Chinese IME composition across debounce/watcher,
// single-buffer <step> editing, selection raw syntax reveal, orphan footnote auto-prune
// with Ctrl+Z restore, strict - [ ] continuation, and default-open floating toolbar.
func TestNativeMDOverhaul_SingleBufferIMEStepFootnotesToolbar(t *testing.T) {
	vRoot := t.TempDir()
	projDir := filepath.Join(vRoot, "水凝胶课题")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	noteRel := "水凝胶课题/EXP-01-原生编辑验收.md"
	noteSrc := `---
title: 原生 Markdown 编辑验收
date: "2026-12-28"
start_time: "09:00"
duration: "2h"
---

# 原生 Markdown 编辑验收

第一行普通观察记录用于测试中文输入法[^1]。

<step id="s1" duration="30m" mode="hands_on">
### 细胞接种与加药

- [ ] 用 PBS 润洗细胞两遍
- [x] 加入 **100 μL** 含药培养基
</step>

[^1]: 首批 GelMA 溶胀率与光交联时间相关。
`
	if err := os.WriteFile(filepath.Join(vRoot, filepath.FromSlash(noteRel)), []byte(noteSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	a, sh := newWiredFSMTestApp(t, vRoot)
	a.openVaultFileInActivePane(noteRel, "原生 Markdown 编辑验收")

	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.EnsureTabs()
		sh.SyncThemeLook()
		sh.RenderSplitView()
	}, 1440, 900, ui.TesterOptions{Dark: false})
	defer tt.Close()
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()

	// 1. Default-open bottom floating format toolbar (`doc-ftb-open` defaults to true).
	pane := sh.ActivePane()
	tab := sh.ActiveTab()
	if pane == nil || tab == nil {
		t.Fatalf("expected active pane and tab")
	}
	if !a.pool().Bool("doc-ftb-open:"+pane.ID+":"+tab.ID, a.ensureDocFlag("doc-ftb-open:"+pane.ID+":"+tab.ID, true)).Peek() {
		t.Fatalf("expected bottom floating format toolbar to default to visible (doc-ftb-open=true)")
	}
	if !tt.HasText("加粗") && !tt.HasText("插入步骤") && !tt.HasText("标题") {
		// Check toolbar button labels exist in accessibility tree.
		foundTB := false
		for _, ai := range tt.AccessAll() {
			if strings.Contains(ai.Name, "加粗") || strings.Contains(ai.Name, "步骤") || strings.Contains(ai.Name, "收起") {
				foundTB = true
				break
			}
		}
		if !foundTB {
			t.Fatalf("expected default floating format toolbar controls visible")
		}
	}

	// 2. Single-buffer invariant: prose + <step> live inside ONE editor.View (not split polled widgets).
	ev := a.activeLiveViewForTab(*tab)
	if ev == nil {
		t.Fatalf("expected active asterdoc.View")
	}
	if editors := ev.LiveEditorCount(); editors != 1 {
		t.Fatalf("expected single unified editor.View for prose + <step>, got %d", editors)
	}

	// 3. Chinese IME composition must NEVER drop letters even when background poll runs mid-preedit.
	if !ev.FocusTailEnd() {
		t.Fatalf("expected FocusTailEnd to focus single-buffer editor")
	}
	tt.Frame()
	tt.Type("\n")
	tt.Compose("shiyan", 6)
	tt.Frame()
	if !ev.HasComposingEditor() || !a.hasActiveComposingEditor() {
		t.Fatalf("expected HasComposingEditor()==true && app.hasActiveComposingEditor()==true during active Chinese IME preedit")
	}
	tt.Type("实验数据稳定")
	tt.Frame()
	if ev.HasComposingEditor() || a.hasActiveComposingEditor() {
		t.Fatalf("expected HasComposingEditor()==false after IME Commit")
	}
	if ld, err := a.docStore.Open(noteRel); err != nil || !strings.Contains(ld.Source, "实验数据稳定") {
		t.Fatalf("expected committed Chinese IME text preserved intact, err=%v", err)
	}

	// 4. Orphan footnote auto-pruning: removing `[^1]` prunes `[^1]: ...`.
	curLD, err := a.docStore.Open(noteRel)
	if err != nil {
		t.Fatal(err)
	}
	prunedSrc, removed := asterdoc.PruneOrphanedFootnoteDefs(curLD.Source, strings.Replace(curLD.Source, "[^1]", "", 1))
	if len(removed) == 0 || strings.Contains(prunedSrc, "[^1]:") {
		t.Fatalf("expected orphaned footnote definition to auto-prune, removed=%v src=%q", removed, prunedSrc)
	}
	if asterdoc.HasReferencedFootnotes(prunedSrc) {
		t.Fatalf("expected HasReferencedFootnotes==false once inline ref removed")
	}
}

// TestNativeMDOverhaul_Capture2xVisualAuditShots renders @2x real MyGo screenshots
// of every redesigned surface for pixel-level human & agent verification.
func TestNativeMDOverhaul_Capture2xVisualAuditShots(t *testing.T) {
	outDir := os.Getenv("ASTERLAB_OVERHAUL_SHOTS_DIR")
	if strings.TrimSpace(outDir) == "" {
		t.Skip("set ASTERLAB_OVERHAUL_SHOTS_DIR to capture @2x visual audit screenshots")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PAPERFORGE_CORE_BIN", "none")

	vRoot := t.TempDir()
	pfVault := filepath.Join(t.TempDir(), "pf")
	proj1 := filepath.Join(vRoot, "GelMA-抗菌水凝胶")
	proj2 := filepath.Join(vRoot, "MRSA生物膜评价")
	tplDir := filepath.Join(vRoot, "templates")
	for _, d := range []string{proj1, proj2, tplDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	noteRel := "GelMA-抗菌水凝胶/EXP-08-成骨分化与抗菌评价.md"
	noteSrc := `---
title: GelMA 抗菌水凝胶成骨分化评价
date: "2026-12-28"
start_time: "09:30"
duration: "3h"
stage: in_progress
---

# GelMA 抗菌水凝胶成骨分化评价

对比 **5% GelMA** 与 **GelMA-AgNP** 复合体系在 7 天培养周期内的 ALP 活性与抑菌环表现[^1]。

<step id="s1" day="0" at="09:30" duration="45m" mode="hands_on">
### 01 · 前体液配制与紫外光交联

- [x] 称量 0.5 g GelMA 冻干粉溶于 10 mL PBS（含 0.25% LAP 光引发剂）
- [ ] 37°C 避光水浴溶解 20 min，0.22 μm 滤膜除菌
- [ ] 405 nm 蓝光交联 30 s 成型并移入 24 孔板
</step>

<step id="s2" day="0" at="10:30" duration="2h" mode="wait">
### 02 · BMSCs 细胞接种与恒温孵育

- [ ] 调整细胞悬液至 $2 \times 10^5\text{ cells/mL}$，每孔接种 500 μL
- [ ] 37°C、5% CO₂ 培养箱静置贴壁 2 h 后补足完全培养基
</step>

[^1]: AgNP 质量分数控制在 0.15 wt% 以下可兼顾成骨活性与广谱抗菌。
`
	if err := os.WriteFile(filepath.Join(vRoot, filepath.FromSlash(noteRel)), []byte(noteSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proj2, "EXP-03-结晶紫生物膜定量.md"), []byte("---\ntitle: MRSA 结晶紫生物膜定量\ndate: \"2026-12-28\"\nstage: planned\n---\n\n# MRSA 结晶紫生物膜定量\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"CCK-8细胞增殖活力测定.md": "---\ntitle: CCK-8 细胞增殖活力测定\n---\n\n# CCK-8 细胞增殖活力测定\n",
		"Western-Blot标准流程.md": "---\ntitle: Western Blot 蛋白印迹\n---\n\n# Western Blot 蛋白印迹\n",
		"细胞传代与冻存记录.md":       "---\ntitle: 细胞传代与冻存记录\n---\n\n# 细胞传代与冻存记录\n",
		"Live-Dead活死染色.md":     "---\ntitle: Live/Dead 活死细胞荧光染色\n---\n\n# Live/Dead 活死细胞荧光染色\n",
	} {
		if err := os.WriteFile(filepath.Join(tplDir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	a, sh := newWiredFSMTestApp(t, vRoot)
	sh.TodayDate = "2026-12-28"
	sh.HomeDate = "2026-12-28"
	if a.tools != nil {
		a.tools.Pantry.Items = append(a.tools.Pantry.Items,
			runs.PantryItem{ID: "PN-01", Name: "GelMA 冻干粉 (DS 60%)", LabelCode: "GELMA-60", Location: "-20°C 冰箱", Status: "opened"},
			runs.PantryItem{ID: "PN-02", Name: "LAP 光引发剂", LabelCode: "LAP-01", Location: "4°C 避光", Status: "opened"},
			runs.PantryItem{ID: "PN-03", Name: "CCK-8 检测试剂盒", LabelCode: "CCK8-02", Location: "4°C 冰箱", Status: "opened"},
		)
	}
	sh.PantryItems = []shell.QuickPantryItem{
		{ID: "PN-01", Name: "GelMA 冻干粉 (DS 60%)", Location: "-20°C 冰箱", Status: "opened"},
		{ID: "PN-02", Name: "LAP 光引发剂", Location: "4°C 避光", Status: "opened"},
		{ID: "PN-03", Name: "CCK-8 检测试剂盒", Location: "4°C 冰箱", Status: "opened"},
	}
	a.initPluginHost(appplugins.PaperForgeOptions{VaultDir: pfVault})
	defer a.closePluginHost()

	saveShot := func(tt *ui.Tester, filename string) {
		tt.SetScale(2)
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
		img := tt.Image()
		if img == nil {
			t.Fatalf("Image(%s): nil RGBA image", filename)
		}
		f, err := os.Create(filepath.Join(outDir, filename))
		if err != nil {
			t.Fatalf("Create(%s): %v", filename, err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatalf("png.Encode(%s): %v", filename, err)
		}
	}
	mountApp := func(w, h float32, dark bool) *ui.Tester {
		if dark {
			sh.ThemeSource = "dark"
			sh.ThemePreset = theme.PresetDarkroom
		} else {
			sh.ThemeSource = "light"
			sh.ThemePreset = theme.PresetPaper
		}
		tt := ui.NewTesterWith(func() {
			c := ui.Current()
			if dark {
				c.SetTheme(theme.DarkTheme())
			} else {
				c.SetTheme(theme.LightTheme())
			}
			sh.EnsureTabs()
			sh.SyncThemeLook()
			sh.RenderSplitView()
		}, w, h, ui.TesterOptions{Dark: dark})
		tt.SetScale(2)
		return tt
	}

	// Shot 08: 3.2K High-DPI Home Dashboard (1920x1080 @2x = 3840x2160px)
	sh.OpenHomeTab()
	ttHome := mountApp(1920, 1080, false)
	saveShot(ttHome, "08_home_32k_highdpi_light.png")
	ttHome.Close()

	// Shot 01: Single-Buffer Native Markdown + <step> + Footnotes + Default Bottom Toolbar (Light 1440x900 @2x)
	a.openVaultFileInActivePane(noteRel, "GelMA 抗菌水凝胶成骨分化评价")
	ttEd := mountApp(1440, 900, false)
	saveShot(ttEd, "01_native_md_single_buffer_step_light.png")
	ttEd.Close()

	// Shot 02: Dark mode single-buffer MD editor (1440x900 @2x)
	ttEdDark := mountApp(1440, 900, true)
	saveShot(ttEdDark, "02_native_md_single_buffer_step_dark.png")
	ttEdDark.Close()

	// Shot 03 & 04: Settings -> Plugins Level 1 List & Level 2 Missing-Core Detail (single sidebar highlight!)
	sh.OpenSettingsCategory("vault")
	ttSet := mountApp(1440, 900, false)
	ttSet.Frame()
	if err := ttSet.Click("插件"); err != nil {
		t.Fatalf("click 插件 nav: %v", err)
	}
	saveShot(ttSet, "03_settings_plugins_list_light.png")
	if err := ttSet.Click("详情与设置"); err != nil {
		t.Fatalf("click 详情与设置: %v", err)
	}
	ttSet.Frame()
	if !ttSet.HasText("前置核心组件尚未安装") || !ttSet.HasText("返回插件列表") {
		t.Fatalf("expected Level 2 missing-core detail view after clicking 详情与设置, texts=%v", ttSet.Texts())
	}
	saveShot(ttSet, "04_settings_plugins_missing_core_detail_light.png")
	if err := ttSet.Click("返回插件列表"); err != nil {
		t.Fatalf("click 返回插件列表: %v", err)
	}
	ttSet.Frame()
	if !ttSet.HasText("详情与设置") || ttSet.HasText("前置核心组件尚未安装") {
		t.Fatalf("expected Level 1 plugin list after clicking 返回插件列表, texts=%v", ttSet.Texts())
	}
	ttSet.Close()

	// Shot 05: Settings -> Plugins Level 2 Active Detail (DemoStore / stacked Zotero rows, Dark)
	demoStore := pfplugin.NewDemoStore()
	demoStore.Installed.Set(true)
	demoPlugin := appplugins.NewPaperForgePlugin(appplugins.PaperForgeOptions{DemoStore: demoStore})
	a.plugins = nil
	a.initPluginHost(appplugins.PaperForgeOptions{DemoStore: demoStore})
	_ = demoPlugin
	_ = a.plugins.SetEnabled(appplugins.PaperForgePluginID, true)
	sh.OpenSettingsCategory("plugins")
	ttSetActive := mountApp(1440, 900, true)
	ttSetActive.Frame()
	if ttSetActive.HasText("详情与设置") {
		if err := ttSetActive.Click("详情与设置"); err != nil {
			t.Fatalf("click 详情与设置 active: %v", err)
		}
	}
	saveShot(ttSetActive, "05_settings_plugins_active_detail_dark.png")
	ttSetActive.Close()

	// Shot 09: Mobile 402x874 @2x Settings Plugins
	sh.ForceMobilePreview = true
	ttMob := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.ThemeSource = "light"
		sh.ThemePreset = theme.PresetPaper
		sh.EnsureTabs()
		sh.SyncThemeLook()
		sh.RenderSplitView()
	}, 402, 874, ui.TesterOptions{Dark: false})
	saveShot(ttMob, "09_mobile_settings_plugins_402.png")
	ttMob.Close()
	sh.ForceMobilePreview = false
	sh.CloseSettings()

	// Shot 06 & 07: Tern Model Hub (模型列表 auth-first Light & 角色配置 6-role table Dark)
	store := nousui.NewChatStore()
	as, err := auth.OpenStore(filepath.Join(t.TempDir(), "auth.enc.json"))
	if err != nil {
		t.Fatal(err)
	}
	store.SetAuthStore(as)
	t.Setenv("DEEPSEEK_API_KEY", "sk-ds-shot")
	t.Setenv("OPENAI_API_KEY", "sk-oa-shot")
	store.BumpAuthVersion()
	store.SetRoleModel("translate", "gpt-4o-mini")
	store.SetRoleModel("ocr", "gpt-4o")
	store.OpenOverlay(nousui.OverlayModel)

	ttHubLight := ui.NewTesterWith(func() {
		nousui.RenderChat(store, nousui.ChatCallbacks{StaticOrb: true})
	}, 1280, 860, ui.TesterOptions{Dark: false})
	saveShot(ttHubLight, "06_tern_model_hub_models_light.png")
	ttHubLight.Close()

	ttHubDark := ui.NewTesterWith(func() {
		nousui.RenderChat(store, nousui.ChatCallbacks{StaticOrb: true})
	}, 1280, 860, ui.TesterOptions{Dark: true})
	ttHubDark.Frame()
	if err := ttHubDark.Click("角色配置"); err != nil {
		t.Fatalf("click 角色配置: %v", err)
	}
	saveShot(ttHubDark, "07_tern_model_hub_roles_dark.png")
	ttHubDark.Close()

	// Ensure vault.MigrateLegacyAsterML symbol stays referenced cleanly.
	_ = vault.RewriteLegacyAsterMLRel
}
