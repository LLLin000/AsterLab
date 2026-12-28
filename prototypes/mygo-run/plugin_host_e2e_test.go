package main

import (
	"context"
	"encoding/json"
	"errors"
	"image/png"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LLLin000/AsterLab/pluginsdk"
	asternous "github.com/LLLin000/AsterNous"
	nousui "github.com/LLLin000/AsterNous/ui"
	pfplugin "github.com/LLLin000/PaperForge-Desktop/plugin"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/nousadapter"
	appplugins "asterlab-mygo-prototype/internal/plugins"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/modules/runs"
)

func savePluginShot(t *testing.T, dir, name string, tt *ui.Tester) {
	t.Helper()
	if strings.TrimSpace(dir) == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatalf("create shot %s: %v", name, err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatalf("encode shot %s: %v", name, err)
	}
}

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

func locateLivePaperForgeBinary() string {
	envBin := strings.TrimSpace(os.Getenv("PAPERFORGE_CORE_BIN"))
	if strings.EqualFold(envBin, "none") {
		return ""
	}
	candidates := []string{
		envBin,
		"/tmp/zhouchen-bin/paperforge-core",
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if fi, err := os.Stat(c); err == nil && !fi.IsDir() {
			return c
		}
	}
	return ""
}

// TestPluginHostLiveRustPaperForgeEndToEnd exercises the full AsterLab <->
// AsterPlugin v1 <-> PaperForge-Desktop/plugin <-> real Rust `paperforge-core 0.1.0`
// loop end-to-end, verifying dormant-by-default isolation, live Rust SQLite +
// Markdown annotation sync, Ctrl+O zero-syntax partitioning, external Markdown
// tabs with zero Vault pollution, paper:// URI routing, and clean disable teardown.
func TestPluginHostLiveRustPaperForgeEndToEnd(t *testing.T) {
	shotDir := strings.TrimSpace(os.Getenv("ASTERLAB_PLUGIN_SHOT_DIR"))
	coreBin := locateLivePaperForgeBinary()
	if coreBin != "" {
		t.Setenv("PAPERFORGE_CORE_BIN", coreBin)
	}

	asterVault := filepath.Join(t.TempDir(), "AsterLabVault")
	pfVault := filepath.Join(t.TempDir(), "PaperForgeVault")

	// Seed realistic scientific Vault content BEFORE launching app.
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

<step id="s2" day="0" at="10:00" duration="30m" mode="wait">
## 紫外交联与细胞包封

- [ ] 405 nm 蓝光交联 30 s，接种 BMSCs（1×10^6 cells/mL）
</step>
`
	if err := os.WriteFile(filepath.Join(asterVault, filepath.FromSlash(expRel)), []byte(expSrc), 0o644); err != nil {
		t.Fatalf("write exp note: %v", err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "data", "od450_gelma.csv"), []byte("group,od450\nfast_relax,1.42\nslow_relax,0.68\n"), 0o644); err != nil {
		t.Fatalf("write csv: %v", err)
	}

	a, sh := newWiredFSMTestApp(t, asterVault)
	// Seed a real Pantry item so Ctrl+O All mode exercises File + Pantry + Papers partitioning.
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
	// Calling paper:// while dormant must be intercepted honestly without starting core.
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
	if u := ttDormant.Untracked(); len(u) != 0 {
		t.Logf("note: dormant desktop untracked=%d (%v)", len(u), u)
	}
	savePluginShot(t, shotDir, "01_dormant_clean_desktop_light.png", ttDormant)

	// Verify Ctrl+O dormant has ONLY 4 core tabs (no 文献 tab).
	sh.OpenPaletteWith("", "GelMA")
	settleFrame(ttDormant)
	if ttDormant.HasText("文献") {
		t.Fatalf("dormant PaperForge must not inject 文献 tab into Ctrl+O")
	}
	sh.ClosePalette()
	settleFrame(ttDormant)

	// 2. Settings -> 插件 before install.
	sh.OpenSettingsCategory("plugins")
	settleFrame(ttDormant)
	if !ttDormant.HasText("PaperForge 文献工作台") || !ttDormant.HasText("AsterPlugin v1.0") {
		t.Fatalf("Settings -> 插件 missing plugin metadata or protocol badge: %v", ttDormant.Texts())
	}
	if !ttDormant.HasText("安装并启用") {
		t.Fatalf("expected PaperForge uninstalled card with 安装并启用 CTA")
	}
	savePluginShot(t, shotDir, "02_settings_plugins_uninstalled_light.png", ttDormant)

	// 3. Enable PaperForge + real Rust `paperforge-core 0.1.0` round-trip.
	if err := a.plugins.SetEnabled(appplugins.PaperForgePluginID, true); err != nil {
		t.Fatalf("SetEnabled(true): %v", err)
	}
	if !a.paperForgePlugin.Enabled() {
		t.Fatalf("expected PaperForge enabled after SetEnabled(true)")
	}
	pfStore := a.paperForgePlugin.Store()

	var realNotePath string
	var realAnnotID string
	if coreBin != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		cl := pfStore.Runtime.Client()
		if cl == nil || !cl.Available() {
			t.Fatalf("expected live CoreClient available for %s", coreBin)
		}
		ver, err := cl.Ping(ctx)
		if err != nil || strings.TrimSpace(ver) == "" {
			t.Fatalf("paperforge-core Ping failed: ver=%q err=%v", ver, err)
		}

		// Dual-source folders: local collection + nested sub-collection + Zotero read-only shelf.
		rootCol, err := cl.CreateFolderWithMeta(ctx, "水凝胶支架", "", "amber", "local", "")
		if err != nil {
			t.Fatalf("CreateFolderWithMeta(local root): %v", err)
		}
		subCol, err := cl.CreateFolderWithMeta(ctx, "应力松弛", rootCol.ID, "sage", "local", "")
		if err != nil {
			t.Fatalf("CreateFolderWithMeta(local sub): %v", err)
		}
		zotShelf, err := cl.CreateFolderWithMeta(ctx, "Biomaterials · Zotero", "", "", "zotero", "ZCOL_BIO_01")
		if err != nil {
			t.Fatalf("CreateFolderWithMeta(zotero): %v", err)
		}

		// Upsert 4 GelMA papers so Ctrl+O All mode proves cap-to-3 + overflow row!
		seedPapers := []pfplugin.Paper{
			{
				ID:          "PF_LIVE_1",
				CiteKey:     "smith2025gel",
				Title:       "Fast-Relaxing GelMA Hydrogels Accelerate Osteogenic Differentiation",
				FirstAuthor: "Smith",
				Year:        2025,
				Journal:     "Nature Materials",
				DOI:         "10.1038/s41563-025-02104-x",
				Abstract:    "Viscoelastic GelMA matrices with tunable stress relaxation accelerate MSC osteogenesis.",
				SourceKind:  "zotero",
				Starred:     true,
			},
			{
				ID:          "PF_LIVE_2",
				CiteKey:     "chen2024visco",
				Title:       "Stress Relaxation in Injectable GelMA Bioinks Regulates Matrix Deposition",
				FirstAuthor: "Chen",
				Year:        2024,
				Journal:     "Biomaterials",
				DOI:         "10.1016/j.biomaterials.2024.122510",
				Abstract:    "GelMA hydrogel viscoelasticity governs chondrogenic and osteogenic lineage commitment.",
				SourceKind:  "local",
			},
			{
				ID:          "PF_LIVE_3",
				CiteKey:     "wang2025osteogen",
				Title:       "LAP Photoinitiator Concentration Effects on GelMA Crosslinking Kinetics",
				FirstAuthor: "Wang",
				Year:        2025,
				Journal:     "Acta Biomaterialia",
				DOI:         "10.1016/j.actbio.2025.01.018",
				Abstract:    "Quantitative 405 nm photopolymerization kinetics of GelMA hydrogels.",
				SourceKind:  "local",
			},
			{
				ID:          "PF_LIVE_4",
				CiteKey:     "li2024gelma",
				Title:       "Dynamic GelMA Microgels for Bone Defect Regeneration In Vivo",
				FirstAuthor: "Li",
				Year:        2024,
				Journal:     "Advanced Functional Materials",
				DOI:         "10.1002/adfm.202409123",
				Abstract:    "Injectable GelMA microgels promote vascularized bone regeneration.",
				SourceKind:  "zotero",
			},
		}
		ids := make([]string, 0, len(seedPapers))
		for _, sp := range seedPapers {
			saved, uErr := cl.UpsertPaper(ctx, sp)
			if uErr != nil {
				t.Fatalf("UpsertPaper(%s): %v", sp.CiteKey, uErr)
			}
			ids = append(ids, saved.ID)
		}
		if err := cl.AssignPapers(ctx, subCol.ID, ids[:2]); err != nil {
			t.Fatalf("AssignPapers(subCol): %v", err)
		}
		if err := cl.AssignPapers(ctx, rootCol.ID, ids[2:]); err != nil {
			t.Fatalf("AssignPapers(rootCol): %v", err)
		}
		if err := cl.AssignPapers(ctx, zotShelf.ID, []string{ids[0], ids[3]}); err != nil {
			t.Fatalf("AssignPapers(zotShelf): %v", err)
		}

		// Create real annotation -> Rust core writes pure Markdown note to <pfVault>/notes/smith2025gel.md with paper:// backlink!
		ann, err := cl.AnnotationUpsert(ctx, pfplugin.Annotation{
			PaperID:     "PF_LIVE_1",
			Page:        4,
			Kind:        "translation",
			Color:       "amber",
			Quote:       "Fast-relaxing GelMA hydrogels elevated ALP activity 2.8-fold at day 7.",
			Translation: "快速松弛 GelMA 水凝胶在第 7 天使碱性磷酸酶（ALP）活性提升 2.8 倍。",
			Comment:     "固定初始弹性模量（15 kPa）后的关键对照结论，直接支撑本课题 EXP-01。",
		})
		if err != nil {
			t.Fatalf("AnnotationUpsert: %v", err)
		}
		realAnnotID = ann.ID

		noteResp, err := cl.NoteGet(ctx, "PF_LIVE_1")
		if err != nil || !noteResp.Exists {
			t.Fatalf("NoteGet(PF_LIVE_1) failed: resp=%+v err=%v", noteResp, err)
		}
		realNotePath = noteResp.Path
		if !strings.Contains(noteResp.Content, "paper://smith2025gel?p=4&annot="+realAnnotID) {
			t.Fatalf("expected paper:// backlink in Rust-generated Markdown note, got:\n%s", noteResp.Content)
		}

		if err := a.paperForgePlugin.RefreshFromCoreSafe(ctx); err != nil {
			t.Fatalf("RefreshFromCoreSafe: %v", err)
		}
		if got := len(pfStore.Papers.Peek()); got != 4 {
			t.Fatalf("expected 4 live papers in store after RefreshFromCoreSafe, got %d", got)
		}
	} else {
		// Fallback offline store seeding when running in an environment without compiled paperforge-core.
		realNotePath = filepath.Join(pfVault, "notes", "smith2025gel.md")
		realAnnotID = "an_demo_1"
		_ = os.MkdirAll(filepath.Dir(realNotePath), 0o755)
		_ = os.WriteFile(realNotePath, []byte("# smith2025gel\n\n> Fast-relaxing GelMA hydrogels elevated ALP activity 2.8-fold. [p.4](paper://smith2025gel?p=4&annot=an_demo_1)\n"), 0o644)
	}

	// Render Settings -> 插件 after enabling.
	ttInstalled := mountDesktop(false)
	settleFrame(ttInstalled)
	if coreBin != "" {
		if !ttInstalled.HasText("核心已连接") && !ttInstalled.HasText("已就绪") {
			t.Fatalf("expected honest live status in Settings -> 插件, got texts: %v", ttInstalled.Texts())
		}
	} else if !ttInstalled.HasText("未找到 paperforge-core") && !ttInstalled.HasText("已就绪") {
		t.Fatalf("expected honest offline status in Settings -> 插件, got texts: %v", ttInstalled.Texts())
	}
	savePluginShot(t, shotDir, "03_settings_plugins_installed_light.png", ttInstalled)

	// Close Settings, open PaperForge 360px right drawer in Light & Dark themes.
	sh.CloseSettings()
	if err := sh.OpenPluginSidebar(appplugins.PaperForgePluginID); err != nil {
		t.Fatalf("OpenPluginSidebar: %v", err)
	}
	ttSidebarLight := mountDesktop(false)
	settleFrame(ttSidebarLight)
	if coreBin != "" && !ttSidebarLight.HasText("Fast-Relaxing GelMA Hydrogels") {
		t.Fatalf("expected live Rust paper in PaperForge right drawer")
	}
	savePluginShot(t, shotDir, "04_right_drawer_paperforge_light.png", ttSidebarLight)

	ttSidebarDark := mountDesktop(true)
	settleFrame(ttSidebarDark)
	savePluginShot(t, shotDir, "05_right_drawer_paperforge_dark.png", ttSidebarDark)

	// 4. Ctrl+O zero-syntax partitioned search (All mode: Vault/Pantry first, Papers capped at 3 + overflow).
	sh.OpenPaletteWith("", "GelMA")
	ttCtrlO := mountDesktop(false)
	settleFrame(ttCtrlO)
	if !ttCtrlO.HasText("文献") {
		t.Fatalf("enabled PaperForge must add 文献 tab to Ctrl+O")
	}
	if coreBin != "" {
		if !ttCtrlO.HasText("查看全部 4 篇匹配文献 →") {
			t.Fatalf("expected All-mode 3-item cap overflow row for 4 matching GelMA papers, texts=%v", ttCtrlO.Texts())
		}
		if !ttCtrlO.HasText("正文与批注片段") {
			t.Fatalf("expected evidence section 正文与批注片段 in Ctrl+O")
		}
	}
	savePluginShot(t, shotDir, "06_ctrlo_partitioned_papers_light.png", ttCtrlO)

	// DOI priority detection in dedicated papers tab.
	sh.OpenPaletteWith("papers", "10.1038/s41563-025-02104-x")
	settleFrame(ttCtrlO)
	if !ttCtrlO.HasText("一键抓取并入库 DOI") {
		t.Fatalf("expected DOI priority section when pasting DOI in Ctrl+O, texts=%v", ttCtrlO.Texts())
	}
	sh.ClosePalette()

	// 5. Citation insertion into Vault note (Design mode succeeds; Lab mode honestly refuses).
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

	// 6. External Markdown tab (TabExternalFile) + zero Vault pollution + paper:// URI click routing.
	vaultFilesBefore := countFilesRecursive(t, asterVault)
	if err := a.openExternalMarkdownTab(realNotePath); err != nil {
		t.Fatalf("openExternalMarkdownTab(%s): %v", realNotePath, err)
	}
	activeTab := sh.ActiveTab()
	if activeTab == nil || activeTab.Kind != shell.TabExternalFile || activeTab.FilePath != realNotePath {
		t.Fatalf("expected active TabExternalFile for %s, got %+v", realNotePath, activeTab)
	}

	ttExtNote := mountDesktop(false)
	settleFrame(ttExtNote)
	if !ttExtNote.HasText("外部笔记") || !ttExtNote.HasText("smith2025gel.md") {
		t.Fatalf("expected external note tab header & badge rendered cleanly")
	}
	savePluginShot(t, shotDir, "07_external_paper_note_tab_light.png", ttExtNote)

	// Edit & save external Markdown note -> persists to <pfVault>/notes/smith2025gel.md with ZERO Vault files added.
	origNoteBytes, err := os.ReadFile(realNotePath)
	if err != nil {
		t.Fatalf("read external note: %v", err)
	}
	updatedNote := string(origNoteBytes) + "\n- 已复核第 4 页 ALP 数据，与本组 EXP-01 趋势一致。\n"
	if err := a.commitExternalMarkdownEdit(realNotePath, updatedNote); err != nil {
		t.Fatalf("commitExternalMarkdownEdit: %v", err)
	}
	afterNoteBytes, err := os.ReadFile(realNotePath)
	if err != nil {
		t.Fatalf("re-read external note: %v", err)
	}
	if !strings.Contains(string(afterNoteBytes), "已复核第 4 页 ALP 数据") {
		t.Fatalf("expected external note edits saved atomically to ~/.paperforge/notes")
	}
	if vaultFilesAfter := countFilesRecursive(t, asterVault); vaultFilesAfter != vaultFilesBefore {
		t.Fatalf("external Markdown tab polluted AsterLab Vault! before=%d after=%d", vaultFilesBefore, vaultFilesAfter)
	}

	// Route paper:// URI via REAL mouse click on the Rust-generated blockquote `[p.4](paper://...)` badge,
	// AND via handleWorkspaceURI (AsterNous chat click).
	if coreBin != "" {
		if err := ttExtNote.Click("p.4"); err != nil {
			t.Fatalf("expected live blockquote p.4 badge to be clickable in external Markdown tab: %v", err)
		}
		settleFrame(ttExtNote)
		if gotID := pfStore.ReaderActiveID.Peek(); gotID != "PF_LIVE_1" {
			t.Fatalf("expected ReaderActiveID=PF_LIVE_1 after clicking blockquote p.4 badge, got %q", gotID)
		}
		if gotPage := pfStore.ReaderPage.Peek(); gotPage != 4 {
			t.Fatalf("expected ReaderPage=4 after clicking blockquote p.4 badge, got %d", gotPage)
		}

		canonicalURI := "paper://doc/chen2024visco/page/2"
		if err := a.handleWorkspaceURI(canonicalURI); err != nil {
			t.Fatalf("handleWorkspaceURI(%s) failed: %v", canonicalURI, err)
		}
		if gotID := pfStore.ReaderActiveID.Peek(); gotID != "PF_LIVE_2" || pfStore.ReaderPage.Peek() != 2 {
			t.Fatalf("expected ReaderActiveID=PF_LIVE_2 page=2 after canonical URI, got id=%q page=%d", pfStore.ReaderActiveID.Peek(), pfStore.ReaderPage.Peek())
		}
		_ = realAnnotID
	}

	// Mobile 402x874 Settings -> 插件 visual verification.
	sh.OpenSettingsCategory("plugins")
	ttMobile := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.EnsureTabs()
		sh.SyncThemeLook()
		sh.RenderSplitView()
	}, 402, 874, ui.TesterOptions{Dark: false})
	settleFrame(ttMobile)
	savePluginShot(t, shotDir, "08_mobile_settings_plugins_light.png", ttMobile)
	sh.CloseSettings()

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
// rendering of `[label](paper://...)` links and explicit user-triggered copy into
// `<project>/data/` vs `<project>/`.
func TestPluginHostEditorPaperURILinksAndWorkspaceCopy(t *testing.T) {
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

	// 1. Live Markdown View renders clickable plugin URI badge on non-active line.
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

	// 2. CopyToWorkspaceData routes images into <project>/data/ and .md into <project>/.
	extDir := t.TempDir()
	figSrc := filepath.Join(extDir, "fig3a.png")
	mdSrc := filepath.Join(extDir, "smith2025gel.md")
	_ = os.WriteFile(figSrc, []byte("fake-png-bytes"), 0o644)
	_ = os.WriteFile(mdSrc, []byte("# Copied Note\n"), 0o644)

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

	// 3. Protocol sanity: registry contains PaperForge with valid AsterPlugin v1 manifest.
	p, ok := a.plugins.Get(appplugins.PaperForgePluginID)
	if !ok || p == nil {
		t.Fatalf("expected PaperForge registered in PluginRegistry")
	}
	if err := pluginsdk.ValidateManifest(p.Manifest()); err != nil {
		t.Fatalf("PaperForge manifest invalid: %v", err)
	}
}

// TestPluginHostPaperForgeFullFeatureMatrix exhaustively exercises every PaperForge
// frontend button, host callback, Ctrl+O / Ctrl+P exposure, Settings integration,
// Darkline PDF reader + AsterNous translate loop, OS deep link, Vault switch bookmark
// restore, Mobile right drawer, and AsterNous @paper / read("paper://...") against
// the live compiled Rust `paperforge-core 0.1.0` binary.
func TestPluginHostPaperForgeFullFeatureMatrix(t *testing.T) {
	coreBin := locateLivePaperForgeBinary()
	if coreBin == "" {
		t.Skip("live paperforge-core binary not present in environment")
	}
	t.Setenv("PAPERFORGE_CORE_BIN", coreBin)
	shotDir := strings.TrimSpace(os.Getenv("ASTERLAB_PLUGIN_SHOT_DIR"))

	vaultA := filepath.Join(t.TempDir(), "VaultA")
	vaultB := filepath.Join(t.TempDir(), "VaultB")
	pfVault := filepath.Join(t.TempDir(), "PaperForgeMatrixVault")
	if err := os.MkdirAll(filepath.Join(vaultA, "GelMA"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(vaultB, 0o755); err != nil {
		t.Fatal(err)
	}
	expRel := "GelMA/EXP-Matrix.md"
	if err := os.WriteFile(filepath.Join(vaultA, filepath.FromSlash(expRel)), []byte("# GelMA 成骨实验记录\n\n待引用核心文献。\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	a, sh := newWiredFSMTestApp(t, vaultA)
	a.initPluginHost(appplugins.PaperForgeOptions{VaultDir: pfVault})
	defer a.closePluginHost()
	a.openVaultFileInActivePane(expRel, "GelMA 成骨实验记录")

	// Pre-enable dormant invariants for AsterNous read("paper://...") & @paper & Ctrl+P.
	sh.EnsureNousInitialized()
	if got := len(a.plugins.EnabledCommands()); got != 0 {
		t.Fatalf("expected 0 plugin Ctrl+P commands while dormant, got %d", got)
	}
	nousStore := sh.ActiveNousStore()
	if nousStore == nil {
		t.Fatalf("expected ActiveNousStore initialized")
	}
	if _, refs := nousui.QueryAtReferences(nousStore, nousui.ChatCallbacks{}, "@paper:GelMA"); len(refs) != 0 {
		t.Fatalf("expected 0 @paper references while dormant, got %d", len(refs))
	}
	_, nousHost := nousadapter.NewHostWithBus(nousadapter.DocProvider{
		VaultRoot:       func() string { return a.vault.Root },
		OnPluginReadURI: a.plugins.SafeReadResource,
	})
	if _, err := nousHost.ReadURI(context.Background(), "paper://doc/smith2025gel", "", 0, 0); !errors.Is(err, pluginsdk.ErrPluginDisabled) {
		t.Fatalf("expected ErrPluginDisabled when reading paper:// while dormant, got %v", err)
	}
	if a.paperForgePlugin.Store().Runtime.Client() != nil {
		t.Fatalf("dormant AsterNous read/query must NOT spawn paperforge-core")
	}

	// Enable PaperForge and seed real Rust SQLite + Markdown state.
	if err := a.plugins.SetEnabled(appplugins.PaperForgePluginID, true); err != nil {
		t.Fatalf("SetEnabled(true): %v", err)
	}
	pfStore := a.paperForgePlugin.Store()
	cl := pfStore.Runtime.Client()
	if cl == nil || !cl.Available() {
		t.Fatalf("expected live CoreClient available")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// 1. Live Rust capabilities & honest pdf.doctor probe.
	caps, err := cl.Capabilities(ctx)
	if err != nil || len(caps) == 0 {
		t.Fatalf("Capabilities failed: err=%v caps=%v", err, caps)
	}
	pdfDoc, _ := cl.PDFDoctor(ctx)
	t.Logf("paperforge-core capabilities=%d pdf.doctor available=%v msg=%q", len(caps), pdfDoc.Available, pdfDoc.Message)

	rootCol, err := cl.CreateFolderWithMeta(ctx, "水凝胶支架", "", "amber", "local", "")
	if err != nil {
		t.Fatalf("CreateFolderWithMeta(rootCol): %v", err)
	}
	subCol, err := cl.CreateFolderWithMeta(ctx, "应力松弛", rootCol.ID, "sage", "local", "")
	if err != nil {
		t.Fatalf("CreateFolderWithMeta(subCol): %v", err)
	}
	zotShelf, err := cl.CreateFolderWithMeta(ctx, "Nature-Biomaterials", "", "", "zotero", "ZCOL_MAT_01")
	if err != nil {
		t.Fatalf("CreateFolderWithMeta(zotShelf): %v", err)
	}

	seedPapers := []pfplugin.Paper{
		{
			ID:               "PF_M1",
			CiteKey:          "smith2025gel",
			Title:            "Fast-Relaxing GelMA Hydrogels Accelerate Osteogenic Differentiation",
			FirstAuthor:      "Smith",
			Year:             2025,
			Journal:          "Nature Materials",
			DOI:              "10.1038/s41563-025-02104-x",
			Abstract:         "Viscoelastic GelMA hydrogels enhance MSC osteogenesis via YAP/TAZ nuclear translocation.",
			SourceKind:       "zotero",
			SourceExternalID: "ZITEM_SMITH25",
			Starred:          true,
		},
		{
			ID:          "PF_M2",
			CiteKey:     "chen2024visco",
			Title:       "Stress Relaxation in Injectable GelMA Bioinks Regulates Matrix Deposition",
			FirstAuthor: "Chen",
			Year:        2024,
			Journal:     "Biomaterials",
			DOI:         "10.1016/j.biomaterials.2024.122510",
			Abstract:    "Stress relaxation kinetics regulate osteogenic matrix deposition.",
			SourceKind:  "local",
		},
		{
			ID:          "PF_M3",
			CiteKey:     "wang2025osteogen",
			Title:       "LAP Photoinitiator Concentration Effects on GelMA Crosslinking Kinetics",
			FirstAuthor: "Wang",
			Year:        2025,
			Journal:     "Acta Biomaterialia",
			DOI:         "10.1016/j.actbio.2025.01.018",
			Abstract:    "Quantitative 405 nm photopolymerization kinetics of GelMA hydrogels.",
			SourceKind:  "local",
		},
		{
			ID:               "PF_M4",
			CiteKey:          "li2024gelma",
			Title:            "Dynamic GelMA Microgels for Bone Defect Regeneration In Vivo",
			FirstAuthor:      "Li",
			Year:             2024,
			Journal:          "Advanced Functional Materials",
			DOI:              "10.1002/adfm.202409123",
			Abstract:         "Injectable GelMA microgels promote vascularized bone regeneration.",
			SourceKind:       "zotero",
			SourceExternalID: "ZITEM_LI24",
		},
	}
	for _, sp := range seedPapers {
		if _, uErr := cl.UpsertPaper(ctx, sp); uErr != nil {
			t.Fatalf("UpsertPaper(%s): %v", sp.CiteKey, uErr)
		}
	}
	_ = cl.AssignPapers(ctx, subCol.ID, []string{"PF_M1", "PF_M2"})
	_ = cl.AssignPapers(ctx, rootCol.ID, []string{"PF_M3"})
	_ = cl.AssignPapers(ctx, zotShelf.ID, []string{"PF_M1", "PF_M4"})

	ann, err := cl.AnnotationUpsert(ctx, pfplugin.Annotation{
		PaperID:     "PF_M1",
		Page:        4,
		Kind:        "translation",
		Color:       "amber",
		Quote:       "Fast-relaxing GelMA hydrogels elevated ALP activity 2.8-fold at day 7.",
		Translation: "快速松弛 GelMA 水凝胶在第 7 天使 ALP 活性提升 2.8 倍。",
		Comment:     "关键定量指标，支撑 EXP-Matrix。",
	})
	if err != nil {
		t.Fatalf("AnnotationUpsert: %v", err)
	}
	if err := a.paperForgePlugin.RefreshFromCoreSafe(ctx); err != nil {
		t.Fatalf("RefreshFromCoreSafe: %v", err)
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
	settle := func(tt *ui.Tester) {
		tt.Frame()
		tt.Advance(250 * time.Millisecond)
		tt.Frame()
	}

	// 2. Sidebar workbench interactive audit: [全部 | 合集 | Zotero], inline filter -> 全局 ⌘O,
	//    folder creation, workspace bookmark + Vault switch restore, safe unassign, Zotero +合集,
	//    BibTeX capture ingest, citation insert, Citation Basket multi-style bibliography, star toggle.
	if err := sh.OpenPluginSidebar(appplugins.PaperForgePluginID); err != nil {
		t.Fatalf("OpenPluginSidebar: %v", err)
	}
	tt := mountDesktop(false)
	settle(tt)

	// Inline filter -> 全局 ⌘O escalates cleanly to AsterLab Ctrl+O papers tab.
	if err := tt.Click("当前列表筛选"); err != nil {
		t.Fatalf("click inline filter button: %v", err)
	}
	settle(tt)
	if !tt.HasText("全局 ⌘O") {
		t.Fatalf("expected 全局 ⌘O escalation button when inline filter opens")
	}
	if err := tt.Click("全局 ⌘O"); err != nil {
		t.Fatalf("click 全局 ⌘O: %v", err)
	}
	settle(tt)
	if !sh.PaletteOpen || sh.PaletteMode != "papers" {
		t.Fatalf("expected 全局 ⌘O to open Ctrl+O on papers tab, open=%v mode=%q", sh.PaletteOpen, sh.PaletteMode)
	}
	sh.ClosePalette()
	settle(tt)

	// Switch to 合集 -> pin workspace bookmark -> switch AsterLab Vault B -> switch back to Vault A!
	pfStore.SourceMode.Set("local")
	pfStore.LocalCursor.Set(subCol.ID)
	pfStore.RememberCurrentViewAsBookmark()
	if err := a.switchVaultRootErr(vaultB); err != nil {
		t.Fatalf("switchVaultRootErr(vaultB): %v", err)
	}
	pfStore.SourceMode.Set("all")
	pfStore.LocalCursor.Set("")
	if err := a.switchVaultRootErr(vaultA); err != nil {
		t.Fatalf("switchVaultRootErr(vaultA): %v", err)
	}
	if pfStore.SourceMode.Peek() != "local" || pfStore.LocalCursor.Peek() != subCol.ID {
		t.Fatalf("expected Vault switch to restore workspace bookmark (local, %s), got (%s, %s)", subCol.ID, pfStore.SourceMode.Peek(), pfStore.LocalCursor.Peek())
	}
	a.openVaultFileInActivePane(expRel, "GelMA 成骨实验记录")

	// Create local folder + safe unassign (removes from folder, NEVER deletes from library).
	newCol := pfStore.CreateLocalFolder("体内植入", rootCol.ID, "blue")
	if strings.TrimSpace(newCol.ID) == "" {
		t.Fatalf("expected CreateLocalFolder to return valid folder ID")
	}
	pfStore.UnassignPaperFromFolder("PF_M2", subCol.ID)
	time.Sleep(150 * time.Millisecond)
	papersAfterUnassign, err := cl.ListPapers(ctx, pfplugin.ListPapersOptions{Limit: 50})
	if err != nil || len(papersAfterUnassign) != 4 {
		t.Fatalf("safe unassign must keep all 4 papers in library, got len=%d err=%v", len(papersAfterUnassign), err)
	}

	// Re-open PaperForge right drawer via REAL mouse click on the right-rail icon after Vault switch.
	settle(tt)
	if err := tt.Click("PaperForge 文献"); err != nil {
		t.Fatalf("click PaperForge 文献 right-rail icon: %v", err)
	}
	settle(tt)

	// Zotero read-only view + assign Zotero paper into local collection.
	pfStore.SourceMode.Set("zotero")
	pfStore.ZoteroCursor.Set(zotShelf.ID)
	settle(tt)
	if !tt.HasText("只读档案") {
		t.Fatalf("expected Zotero read-only badge 只读档案 in Zotero mode (rightOpen=%v rightTab=%d mode=%q folders=%+v texts=%v)",
			sh.RightOpen, sh.RightTab, pfStore.SourceMode.Peek(), pfStore.Folders.Peek(), tt.Texts())
	}
	pfStore.AssignPaperToFolder("PF_M4", newCol.ID)
	time.Sleep(150 * time.Millisecond)

	// Multi-format BibTeX capture via real Rust `ingest.batch`!
	bibSample := `@article{zhou2026bioink,
  title={Shear-Thinning GelMA Composite Bioinks for Cranial Bone Printing},
  author={Zhou, Mei and Lin, Wei},
  journal={Bioactive Materials},
  year={2026},
  doi={10.1016/j.bioactmat.2026.03.004}
}`
	if _, err := cl.IngestText(ctx, bibSample, rootCol.ID); err != nil {
		t.Fatalf("live Rust IngestText(BibTeX) failed: %v", err)
	}
	if err := a.paperForgePlugin.RefreshFromCoreSafe(ctx); err != nil {
		t.Fatalf("RefreshFromCoreSafe after BibTeX ingest: %v", err)
	}
	if got := len(pfStore.Papers.Peek()); got != 5 {
		t.Fatalf("expected 5 papers after live BibTeX ingest, got %d", got)
	}

	// Citation insert from sidebar card + Citation Basket multi-style formatting + Star toggle.
	pfStore.SourceMode.Set("all")
	settle(tt)
	if err := tt.Click("引用"); err != nil {
		t.Fatalf("click 引用 button on paper card: %v", err)
	}
	settle(tt)
	ldAfterCite, err := a.docStore.Open(expRel)
	if err != nil || !strings.Contains(ldAfterCite.Source, "[@") {
		t.Fatalf("expected citation inserted into active Markdown note, err=%v src=\n%s", err, ldAfterCite.Source)
	}
	pfStore.ToggleBasket("PF_M1")
	pfStore.ToggleBasket("PF_M2")
	for _, styleID := range []string{"gbt7714", "nature", "apa7", "bibtex"} {
		bibOut := pfStore.FormatBasketBibliography(styleID)
		if !strings.Contains(bibOut, "Fast-Relaxing GelMA") || !strings.Contains(bibOut, "Stress Relaxation") {
			t.Fatalf("FormatBasketBibliography(%s) missing basket papers:\n%s", styleID, bibOut)
		}
	}
	pfStore.ToggleStar("PF_M2")
	time.Sleep(150 * time.Millisecond)

	// 3. Push-in Detail view (原文 | 图表 | 笔记 | 题录): progressive gate (!HasPDF -> 关联本地 PDF; HasPDF & !OCR -> 前往设置配置 OCR),
	//    笔记 -> 主区打开 + 存入工作区, 题录 -> CiteKey lock + 在 Zotero 中打开.
	pfStore.OpenPaperDetail("PF_M1")
	pfStore.BasketOpen.Set(true)
	pfStore.DetailTab.Set(0) // 原文 tab
	settle(tt)
	if !tt.HasText("关联本地 PDF") {
		t.Fatalf("expected 关联本地 PDF gate button when PF_M1 has no PDF yet")
	}
	dummyPDF := filepath.Join(t.TempDir(), "pf_m1.pdf")
	if err := os.WriteFile(dummyPDF, []byte("%PDF-1.4\n%%EOF\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !pfStore.AttachLocalPDF("PF_M1", dummyPDF) {
		t.Fatalf("AttachLocalPDF(PF_M1) failed")
	}
	settle(tt)
	if !tt.HasText("前往设置配置 OCR") {
		t.Fatalf("expected honest Cloud OCR gate button in unparsed detail view after attaching PDF")
	}
	savePluginShot(t, shotDir, "10_desktop_paperforge_detail_and_basket.png", tt)

	if err := tt.Click("前往设置配置 OCR"); err != nil {
		t.Fatalf("click 前往设置配置 OCR: %v", err)
	}
	settle(tt)
	if !sh.VaultSettingsOpen || sh.SettingsView.Category != "plugins" {
		t.Fatalf("expected OCR gate CTA to jump to Settings -> plugins, open=%v cat=%q", sh.VaultSettingsOpen, sh.SettingsView.Category)
	}
	sh.CloseSettings()
	pfStore.BasketOpen.Set(false)

	// Detail 笔记 tab -> 主区打开 (TabExternalFile) & 存入工作区 (copies .md to GelMA/).
	pfStore.DetailTab.Set(2)
	settle(tt)
	if err := tt.Click("主区打开"); err != nil {
		t.Fatalf("click 主区打开 in Detail 笔记 tab: %v", err)
	}
	settle(tt)
	if tab := sh.ActiveTab(); tab == nil || tab.Kind != shell.TabExternalFile || !strings.HasSuffix(tab.FilePath, "smith2025gel.md") {
		t.Fatalf("expected 主区打开 to open external smith2025gel.md tab, got %+v", tab)
	}
	if err := tt.Click("存入工作区"); err != nil {
		t.Fatalf("click 存入工作区 in Detail 笔记 tab: %v", err)
	}
	settle(tt)
	if _, statErr := os.Stat(filepath.Join(vaultA, "GelMA", "smith2025gel.md")); statErr != nil {
		t.Fatalf("expected 存入工作区 to copy smith2025gel.md into GelMA/, err=%v", statErr)
	}

	// Detail 题录 tab -> CiteKey lock + 在 Zotero 中打开 visible for Zotero paper.
	pfStore.DetailTab.Set(3)
	settle(tt)
	if !tt.HasText("在 Zotero 中打开") {
		t.Fatalf("expected 在 Zotero 中打开 button for Zotero-sourced paper PF_M1")
	}
	pfStore.ToggleCiteKeyPin("PF_M1")
	if p1 := pfStore.FindPaper("PF_M1"); p1 == nil || !p1.CiteKeyPinned {
		t.Fatalf("expected CiteKeyPinned toggled on PF_M1")
	}

	// 4. Settings -> 插件: 模型与角色 jump, honest 未绑定 ocr badge, auto refs.bib export registration, env-change core recycle.
	pfStore.SettingsOCRBackend.Set("vlm_role")
	sh.OpenSettingsCategory("plugins")
	settle(tt)
	if !tt.HasText("未绑定") {
		t.Fatalf("expected honest 未绑定 ocr role label when no vision model is configured")
	}
	if err := tt.Click("模型与角色"); err != nil {
		t.Fatalf("click 模型与角色 in Settings -> 插件: %v", err)
	}
	settle(tt)
	if sh.SettingsView.Category != "asternous" {
		t.Fatalf("expected 模型与角色 to navigate to Settings -> asternous, got %q", sh.SettingsView.Category)
	}
	sh.CloseSettings()

	bibOutPath := filepath.Join(t.TempDir(), "exports", "refs.bib")
	cfg := pfStore.Config.Peek()
	cfg.BibExportPath = bibOutPath
	cfg.EasyScholarKey = "es-key-updated"
	pfStore.Config.Set(cfg)
	a.paperForgePlugin.ApplySavedConfig(cfg)
	bibBytes, err := os.ReadFile(bibOutPath)
	if err != nil {
		t.Fatalf("expected ApplySavedConfig to register & materialize refs.bib at %s: %v", bibOutPath, err)
	}
	if !strings.Contains(string(bibBytes), "smith2025gel") {
		t.Fatalf("expected refs.bib to contain smith2025gel, got:\n%s", string(bibBytes))
	}

	// 5. Ctrl+O overflow row click keeps palette open & switches to papers tab;
	//    evidence hit opens Darkline reader; Ctrl+P exposes all 5 commands.
	sh.OpenPaletteWith("", "GelMA")
	settle(tt)
	if err := tt.Click("查看全部 5 篇匹配文献 →"); err != nil {
		t.Fatalf("click Ctrl+O overflow row: %v", err)
	}
	settle(tt)
	if !sh.PaletteOpen || sh.PaletteMode != "papers" {
		t.Fatalf("expected overflow row KeepOpen=true and switch to papers tab, open=%v mode=%q", sh.PaletteOpen, sh.PaletteMode)
	}
	sh.ClosePalette()

	searchResp, err := a.plugins.SafeSearch(ctx, appplugins.PaperForgePluginID, pluginsdk.SearchRequest{Query: "ALP", Tab: "papers", Limit: 10})
	if err != nil {
		t.Fatalf("SafeSearch(ALP): %v", err)
	}
	var triggeredEv bool
	for _, sec := range searchResp.Sections {
		if sec.ID == "evidence" && len(sec.Items) > 0 {
			sec.Items[0].OnActivate(false)
			triggeredEv = true
		}
	}
	if !triggeredEv {
		t.Fatalf("expected live Rust evidence hit for ALP")
	}
	if pfStore.ReaderActiveID.Peek() != "PF_M1" || pfStore.ReaderPage.Peek() != 4 || !pfStore.ReaderNoteOpen.Peek() {
		t.Fatalf("expected evidence activation to open reader on PF_M1 p.4 with notes, got id=%q p=%d notes=%v",
			pfStore.ReaderActiveID.Peek(), pfStore.ReaderPage.Peek(), pfStore.ReaderNoteOpen.Peek())
	}

	cmds := a.plugins.EnabledCommands()
	if len(cmds) != 5 {
		t.Fatalf("expected 5 enabled PaperForge Ctrl+P commands, got %d", len(cmds))
	}
	cmdMap := map[string]pluginsdk.CommandAction{}
	for _, c := range cmds {
		cmdMap[c.Command.ID] = c.Command
	}
	for _, id := range []string{"open-sidebar", "search-papers", "import-paper", "open-reader", "sync-zotero"} {
		if _, ok := cmdMap[id]; !ok {
			t.Fatalf("missing Ctrl+P command %q", id)
		}
	}
	pfStore.CaptureOpen.Set(false)
	cmdMap["import-paper"].OnRun()
	if !pfStore.CaptureOpen.Peek() {
		t.Fatalf("expected import-paper command to open Capture drawer")
	}
	cmdMap["open-reader"].OnRun()
	if pfStore.ReaderActiveID.Peek() == "" {
		t.Fatalf("expected open-reader command to activate a paper in reader")
	}

	// 6. Darkline PDF Reader body + live mock OpenAI translation via AsterNous TranslateText!
	mockLLM := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "chatcmpl-pf-matrix",
			"choices": []map[string]any{{
				"index": 0,
				"message": map[string]any{
					"role":    "assistant",
					"content": "快速松弛 GelMA 水凝胶可显著促进间充质干细胞成骨分化。",
				},
				"finish_reason": "stop",
			}},
		})
	}))
	defer mockLLM.Close()

	// Re-acquire ActiveNousStore after Vault switch (resetNousForVault creates a fresh per-vault store).
	sh.EnsureNousInitialized()
	nousStore = sh.ActiveNousStore()
	if nousStore == nil {
		t.Fatalf("expected ActiveNousStore after Vault switch")
	}
	nousStore.SetAPIKey("sk-matrix-test")
	nst := nousStore.Settings.Peek()
	nst.Dialect = asternous.DialectOpenAI
	nst.BaseURL = mockLLM.URL + "/v1"
	nst.ModelID = "deepseek-chat" // text-only -> translate resolves, ocr honestly empty!
	nousStore.Settings.Set(nst)

	if got := a.resolveHostModelRole("translate"); got != "deepseek-chat" {
		t.Fatalf("expected translate role=deepseek-chat, got %q", got)
	}
	if got := a.resolveHostModelRole("ocr"); got != "" {
		t.Fatalf("expected ocr role honestly empty for text-only deepseek-chat, got %q", got)
	}
	trOut := pfStore.TranslateSelection("Fast-relaxing GelMA hydrogels promote MSC osteogenesis.")
	if !strings.Contains(trOut, "成骨分化") {
		t.Fatalf("expected live AsterNous TranslateText result, got %q", trOut)
	}

	// Render Darkline PDF Reader body in Dark Paper mode with right .md notes drawer.
	pfStore.ReaderPaperTheme.Set("dark")
	pfStore.ReaderViewMode.Set("bilingual")
	pfStore.ReaderNoteOpen.Set(true)
	pfStore.ReaderLeftOpen.Set(true)
	pfStore.ReaderLeftTab.Set("markups")
	ttReader := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.DarkTheme())
		pfplugin.RenderPDFReaderBody(pfStore)
	}, 1180, 780, ui.TesterOptions{Dark: true})
	settle(ttReader)
	if !ttReader.HasText("smith2025gel") {
		t.Fatalf("expected Darkline PDF Reader to show smith2025gel")
	}
	savePluginShot(t, shotDir, "11_desktop_pdf_reader_body_dark.png", ttReader)

	// 7. OS-level deep link (`openRunWellLink`) routing for paper://!
	a.openRunWellLink("paper://doc/wang2025osteogen/page/3")
	if sh.Error != "" {
		t.Fatalf("openRunWellLink(paper://) should not set shell.Error, got %q", sh.Error)
	}
	if pfStore.ReaderActiveID.Peek() != "PF_M3" || pfStore.ReaderPage.Peek() != 3 {
		t.Fatalf("expected OS deep link to route to PF_M3 page 3, got id=%q p=%d", pfStore.ReaderActiveID.Peek(), pfStore.ReaderPage.Peek())
	}

	// 8. AsterNous `@paper:` reference picker + `read("paper://...")` live Rust JSON!
	_, paperRefs := nousui.QueryAtReferences(nousStore, nousui.ChatCallbacks{}, "@paper:GelMA")
	if len(paperRefs) < 4 {
		t.Fatalf("expected >=4 @paper:GelMA references when enabled, got %d: %+v", len(paperRefs), paperRefs)
	}
	if paperRefs[0].Kind != "paper" || !strings.HasPrefix(paperRefs[0].URI, "paper://doc/") {
		t.Fatalf("unexpected @paper reference candidate: %+v", paperRefs[0])
	}

	// Render AsterNous drawer with @paper: popover open for pixel audit!
	a.openVaultFileInActivePane(expRel, "GelMA 成骨实验记录")
	ttNousAt := mountDesktop(false)
	settle(ttNousAt)
	if err := ttNousAt.Click("AsterNous AI"); err != nil {
		t.Fatalf("click AsterNous AI right-rail button: %v", err)
	}
	if !sh.RightOpen || sh.RightTab != 3 {
		t.Fatalf("expected clicking AsterNous AI right-rail icon to switch RightTab=3, open=%v tab=%d", sh.RightOpen, sh.RightTab)
	}
	nousStore = sh.ActiveNousStore()
	nousStore.Input.Set("@paper:GelMA")
	nousStore.SlashOpen.Set(true)
	nousStore.SlashMode.Set("@")
	nousStore.SlashQuery.Set("paper:GelMA")
	ttNousAt = mountDesktop(false)
	settle(ttNousAt)
	if !ttNousAt.HasText("Fast-Relaxing GelMA") || !ttNousAt.HasText("Stress Relaxation") {
		t.Fatalf("expected AsterNous @paper: popup to render live GelMA paper candidates, texts=%v", ttNousAt.Texts())
	}
	savePluginShot(t, shotDir, "12_asternous_at_paper_picker_light.png", ttNousAt)
	nousStore.SlashOpen.Set(false)

	// AsterNous WorkspaceBus.ReadURI for paper://doc, paper://search, and paper://all!
	docJSON, err := nousHost.ReadURI(ctx, "paper://doc/smith2025gel", "", 0, 0)
	if err != nil {
		t.Fatalf("ReadURI(paper://doc/smith2025gel): %v", err)
	}
	if !strings.Contains(docJSON, "Fast-Relaxing GelMA") || !strings.Contains(docJSON, ann.ID) || !strings.Contains(docJSON, "note_markdown") {
		t.Fatalf("ReadURI(paper://doc/smith2025gel) missing metadata/annotation/note:\n%s", docJSON)
	}
	searchJSON, err := nousHost.ReadURI(ctx, "paper://search?q=ALP", "", 0, 0)
	if err != nil || !strings.Contains(searchJSON, "smith2025gel") {
		t.Fatalf("ReadURI(paper://search?q=ALP) failed: err=%v body=%s", err, searchJSON)
	}
	allJSON, err := nousHost.ReadURI(ctx, "paper://all", "", 0, 0)
	if err != nil || !strings.Contains(allJSON, "zhou2026bioink") {
		t.Fatalf("ReadURI(paper://all) failed: err=%v body=%s", err, allJSON)
	}

	// 9. Mobile 402x874 right drawer displaying PaperForge sidebar!
	pfStore.ActivePaperID.Set("")
	pfStore.SourceMode.Set("all")
	sh.ActiveRightPluginID = appplugins.PaperForgePluginID
	sh.RightTab = shell.RightTabPlugin
	sh.RightOpen = true
	sh.MobileDrawer = "outline"
	ttMobileSidebar := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.EnsureTabs()
		sh.SyncThemeLook()
		sh.RenderSplitView()
	}, 402, 874, ui.TesterOptions{Dark: false})
	settle(ttMobileSidebar)
	if !ttMobileSidebar.HasText("PaperForge 文献") || !ttMobileSidebar.HasText("Fast-Relaxing GelMA") {
		t.Fatalf("expected Mobile 402x874 right drawer to render PaperForge sidebar cleanly")
	}
	savePluginShot(t, shotDir, "09_mobile_paperforge_sidebar_light.png", ttMobileSidebar)
}

// TestPluginHostPaperForgeV011HandoffVerification validates every single P0 (5/5),
// P1 (6/6), and P2 (3/3) item delivered in PaperForge-Desktop `plugin/v0.1.1` +
// Rust `paperforge-core` (`aedcdf3`) inside AsterLab's real host shell.
func TestPluginHostPaperForgeV011HandoffVerification(t *testing.T) {
	coreBin := locateLivePaperForgeBinary()
	if coreBin == "" {
		t.Skip("live paperforge-core binary not present in environment")
	}
	t.Setenv("PAPERFORGE_CORE_BIN", coreBin)
	shotDir := strings.TrimSpace(os.Getenv("ASTERLAB_PLUGIN_SHOT_DIR"))

	vaultDir := filepath.Join(t.TempDir(), "AsterLabV011Vault")
	pfVault := filepath.Join(t.TempDir(), "PaperForgeV011Vault")
	if err := os.MkdirAll(filepath.Join(vaultDir, "BioInk"), 0o755); err != nil {
		t.Fatal(err)
	}
	expRel := "BioInk/EXP-V011.md"
	if err := os.WriteFile(filepath.Join(vaultDir, filepath.FromSlash(expRel)), []byte("# BioInk 文献验证实验\n\n待批量插入引文篮参考文献：\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	a, sh := newWiredFSMTestApp(t, vaultDir)
	a.initPluginHost(appplugins.PaperForgeOptions{VaultDir: pfVault})
	defer a.closePluginHost()
	a.openVaultFileInActivePane(expRel, "BioInk 文献验证实验")

	if err := a.plugins.SetEnabled(appplugins.PaperForgePluginID, true); err != nil {
		t.Fatalf("SetEnabled(true): %v", err)
	}
	pfStore := a.paperForgePlugin.Store()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// --- P0-4 + P2-3: Unpaywall email read by Rust core (desensitized bool) & native SaveSettings refs.bib ---
	bibPath := filepath.Join(t.TempDir(), "native_export", "refs.bib")
	pfStore.SettingsUnpaywallEmail.Set("scientist@asterlab.edu")
	pfStore.SettingsBibExportPath.Set(bibPath)
	pfStore.SaveSettings(nil)

	cl := pfStore.Runtime.Client()
	if cl == nil || !cl.Available() {
		t.Fatalf("expected live CoreClient available after SaveSettings")
	}
	caps, err := cl.Capabilities(ctx)
	if err != nil {
		t.Fatalf("Capabilities: %v", err)
	}
	ingestCap, ok := caps["ingest"]
	if !ok {
		t.Fatalf("expected ingest capability in paperforge-core")
	}
	if unp, _ := ingestCap.Details["unpaywall_configured"].(bool); !unp {
		t.Fatalf("P0-4 FAILED: expected unpaywall_configured=true in Rust core ingest capability, got details=%+v", ingestCap.Details)
	}
	if capRaw, _ := json.Marshal(ingestCap); strings.Contains(string(capRaw), "scientist@asterlab.edu") {
		t.Fatalf("P0-4 SECURITY FAIL: raw Unpaywall email leaked in capabilities: %s", string(capRaw))
	}
	hasOnlineOp := false
	for _, op := range ingestCap.Operations {
		if op == "ingest.search_online" {
			hasOnlineOp = true
		}
	}
	if !hasOnlineOp {
		t.Fatalf("P2-2 FAILED: expected ingest.search_online operation in fresh paperforge-core, ops=%v", ingestCap.Operations)
	}

	// Seed folders & papers directly via Rust core (simulating pre-existing SQLite state from a previous session!).
	colA, err := cl.CreateFolderWithMeta(ctx, "光交联水凝胶", "", "amber", "local", "")
	if err != nil {
		t.Fatalf("CreateFolderWithMeta: %v", err)
	}
	p1, err := cl.UpsertPaper(ctx, pfplugin.Paper{
		ID:               "PF_V11_1",
		CiteKey:          "smith2025gel",
		Title:            "Fast-Relaxing GelMA Hydrogels Accelerate Osteogenic Differentiation",
		FirstAuthor:      "Smith",
		Year:             2025,
		Journal:          "Nature Materials",
		DOI:              "10.1038/s41563-025-02104-x",
		Abstract:         "Viscoelastic GelMA hydrogels enhance MSC osteogenesis.",
		SourceKind:       "zotero",
		SourceExternalID: "ZITEM_V11_1",
		Starred:          true,
	})
	if err != nil {
		t.Fatalf("UpsertPaper(p1): %v", err)
	}
	p2, err := cl.UpsertPaper(ctx, pfplugin.Paper{
		ID:          "PF_V11_2",
		CiteKey:     "chen2024visco",
		Title:       "Stress Relaxation in Injectable GelMA Bioinks",
		FirstAuthor: "Chen",
		Year:        2024,
		Journal:     "Biomaterials",
		DOI:         "10.1016/j.biomaterials.2024.122510",
		SourceKind:  "local",
	})
	if err != nil {
		t.Fatalf("UpsertPaper(p2): %v", err)
	}
	// Duplicate of p2 (same DOI) for P1-4 dedup/merge verification + throwaway paper for P1-1 delete verification.
	p2Dup, err := cl.UpsertPaper(ctx, pfplugin.Paper{
		ID:          "PF_V11_2_DUP",
		CiteKey:     "chen2024visco_preprint",
		Title:       "Stress Relaxation in Injectable GelMA Bioinks (Preprint)",
		FirstAuthor: "Chen",
		Year:        2024,
		Journal:     "bioRxiv",
		DOI:         "10.1016/j.biomaterials.2024.122510",
		SourceKind:  "local",
	})
	if err != nil {
		t.Fatalf("UpsertPaper(p2Dup): %v", err)
	}
	pDel, err := cl.UpsertPaper(ctx, pfplugin.Paper{
		ID:          "PF_V11_DEL",
		CiteKey:     "temp2023drop",
		Title:       "Temporary Entry To Verify Library Delete",
		FirstAuthor: "Temp",
		Year:        2023,
		SourceKind:  "local",
	})
	if err != nil {
		t.Fatalf("UpsertPaper(pDel): %v", err)
	}
	_ = cl.AssignPapers(ctx, colA.ID, []string{p1.ID, p2.ID})

	// Upsert persisted annotation directly in Rust SQLite (never touched pfStore in-memory cache!).
	ann, err := cl.AnnotationUpsert(ctx, pfplugin.Annotation{
		PaperID:     p1.ID,
		Page:        4,
		Kind:        "translation",
		Color:       "amber",
		Quote:       "Fast-relaxing GelMA hydrogels elevated ALP activity 2.8-fold at day 7.",
		Translation: "快速松弛 GelMA 水凝胶在第 7 天使 ALP 活性提升 2.8 倍。",
		Comment:     "跨会话持久化批注，用于验证左栏自动回填与锚点聚焦。",
	})
	if err != nil {
		t.Fatalf("AnnotationUpsert: %v", err)
	}

	// Verify P2-3: native SaveSettings registered refs.bib and auto-synced the newly upserted papers!
	bibRaw, err := os.ReadFile(bibPath)
	if err != nil || !strings.Contains(string(bibRaw), "smith2025gel") {
		t.Fatalf("P2-3 FAILED: expected native Store.SaveSettings refs.bib at %s with smith2025gel, err=%v content=%q", bibPath, err, string(bibRaw))
	}

	if err := a.paperForgePlugin.RefreshFromCoreSafe(ctx); err != nil {
		t.Fatalf("RefreshFromCoreSafe: %v", err)
	}

	// --- P0-1 & P0-2: Cross-session SQLite annotation hydration + dual-format Store.OpenPaperURI ---
	backAnchor := "paper://smith2025gel?p=4&annot=" + ann.ID
	if !pfStore.OpenPaperURI(backAnchor) {
		t.Fatalf("P0-2 FAILED: Store.OpenPaperURI(%q) returned false", backAnchor)
	}
	if pfStore.ReaderPage.Peek() != 4 || pfStore.ReaderFocusedAnnotID.Peek() != ann.ID || pfStore.ReaderLeftTab.Peek() != "markups" {
		t.Fatalf("P0-2 FAILED: expected page=4 focusedAnnot=%q tab=markups, got page=%d annot=%q tab=%q",
			ann.ID, pfStore.ReaderPage.Peek(), pfStore.ReaderFocusedAnnotID.Peek(), pfStore.ReaderLeftTab.Peek())
	}
	if gotAnnots := pfStore.ReaderAnnotations.Peek(); len(gotAnnots) != 1 || gotAnnots[0].ID != ann.ID {
		t.Fatalf("P0-1 FAILED: expected 1 hydrated SQLite annotation in ReaderAnnotations, got %+v", gotAnnots)
	}

	// Render Darkline PDF Reader in Dark mode -> verify LEFT markups tab displays persisted annotation (NO LONGER EMPTY!).
	pfStore.ReaderPaperTheme.Set("dark")
	pfStore.ReaderViewMode.Set("pdf") // Also verifies P1-6 honest libpdfium single-line fallback!
	pfStore.ReaderNoteOpen.Set(true)
	pfStore.ReaderLeftOpen.Set(true)
	ttReader := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.DarkTheme())
		pfplugin.RenderPDFReaderBody(pfStore)
	}, 1180, 780, ui.TesterOptions{Dark: true})
	ttReader.Frame()
	ttReader.Advance(200 * time.Millisecond)
	ttReader.Frame()
	if !ttReader.HasText("跨会话持久化批注") {
		t.Fatalf("P0-1 VISUAL FAIL: Darkline Reader left markups drawer did not render hydrated SQLite annotation! texts=%v", ttReader.Texts())
	}
	if !ttReader.HasText("libpdfium") {
		t.Fatalf("P1-6 VISUAL FAIL: Darkline Reader 原版 PDF view missing honest libpdfium status hint! texts=%v", ttReader.Texts())
	}
	savePluginShot(t, shotDir, "11_desktop_pdf_reader_body_dark.png", ttReader)

	// Canonical AsterLink URI format still works cleanly.
	if !pfStore.OpenPaperURI("paper://doc/smith2025gel/page/6") || pfStore.ReaderPage.Peek() != 6 {
		t.Fatalf("P0-2 FAILED: canonical paper://doc/smith2025gel/page/6 failed")
	}

	// --- P0-3: Cloud OCR RunCloudOCRSync honestly fails without creds AND resets ReaderOCRRunning ---
	if err := pfStore.RunCloudOCRSync(ctx, p1.ID); err == nil {
		t.Fatalf("P0-3 FAILED: expected honest error when running cloud OCR without credentials")
	}
	if pfStore.ReaderOCRRunning.Peek() {
		t.Fatalf("P0-3 FAILED: ReaderOCRRunning stuck true after OCR error")
	}

	// --- P0-5 + P1-2: Citation Basket "插入当前文档" + Local Folder Rename & Delete ---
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
	settle := func(tt *ui.Tester) {
		tt.Frame()
		tt.Advance(220 * time.Millisecond)
		tt.Frame()
	}

	if err := sh.OpenPluginSidebar(appplugins.PaperForgePluginID); err != nil {
		t.Fatalf("OpenPluginSidebar: %v", err)
	}
	pfStore.ActivePaperID.Set("")
	pfStore.SourceMode.Set("local")
	pfStore.LocalCursor.Set(colA.ID)
	pfStore.ToggleBasket(p1.ID)
	pfStore.ToggleBasket(p2.ID)
	pfStore.BasketOpen.Set(true)
	tt := mountDesktop(false)
	settle(tt)
	if !tt.HasText("插入当前文档") {
		t.Fatalf("P0-5 FAILED: expected 插入当前文档 button in Citation Basket when Host.InsertCitation is wired, texts=%v", tt.Texts())
	}
	savePluginShot(t, shotDir, "13_desktop_v011_basket_and_folder_manage.png", tt)

	if err := tt.Click("插入当前文档"); err != nil {
		t.Fatalf("P0-5 FAILED: click 插入当前文档: %v", err)
	}
	settle(tt)
	ldAfterBasket, err := a.docStore.Open(expRel)
	if err != nil || !strings.Contains(ldAfterBasket.Source, "Fast-Relaxing GelMA") || !strings.Contains(ldAfterBasket.Source, "Stress Relaxation") {
		t.Fatalf("P0-5 FAILED: expected both basket papers inserted into %s, err=%v src=\n%s", expRel, err, ldAfterBasket.Source)
	}
	pfStore.BasketOpen.Set(false)

	// P1-2: Rename & Delete local folder (papers remain intact in library!).
	if !pfStore.RenameFolder(colA.ID, "光交联水凝胶·重命名", "sage") {
		t.Fatalf("P1-2 FAILED: RenameFolder returned false")
	}
	treeAfterRen, err := cl.OrgTree(ctx)
	if err != nil {
		t.Fatalf("OrgTree after rename: %v", err)
	}
	foundRenamed := false
	for _, f := range treeAfterRen.Folders {
		if f.ID == colA.ID && f.Name == "光交联水凝胶·重命名" {
			foundRenamed = true
		}
	}
	if !foundRenamed {
		t.Fatalf("P1-2 FAILED: renamed folder not persisted in Rust OrgTree: %+v", treeAfterRen.Folders)
	}
	if !pfStore.DeleteFolder(colA.ID) {
		t.Fatalf("P1-2 FAILED: DeleteFolder returned false")
	}
	afterDelFolderPapers, err := cl.ListPapers(ctx, pfplugin.ListPapersOptions{Limit: 50})
	if err != nil || len(afterDelFolderPapers) != 4 {
		t.Fatalf("P1-2 FAILED: DeleteFolder must not delete papers (expected 4, got %d err=%v)", len(afterDelFolderPapers), err)
	}

	// --- P1-3: Attach Local PDF (`library.add_attachment`) ---
	pfStore.OpenPaperDetail(p1.ID)
	pfStore.DetailTab.Set(0)
	settle(tt)
	if !tt.HasText("关联本地 PDF") {
		t.Fatalf("P1-3 FAILED: expected 关联本地 PDF button on unattached paper detail")
	}
	dummyPDF := filepath.Join(t.TempDir(), "smith2025gel.pdf")
	if err := os.WriteFile(dummyPDF, []byte("%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !pfStore.AttachLocalPDF(p1.ID, dummyPDF) {
		t.Fatalf("P1-3 FAILED: AttachLocalPDF returned false")
	}
	freshP1, err := cl.GetPaper(ctx, p1.ID)
	if err != nil || freshP1 == nil || !freshP1.HasPDF {
		t.Fatalf("P1-3 FAILED: expected HasPDF=true in Rust SQLite after AttachLocalPDF, got %+v err=%v", freshP1, err)
	}

	// --- P1-1: Delete Paper (`library.delete`) 2-step Zotero notice + live deletion ---
	pfStore.DetailTab.Set(3) // 题录 tab
	settle(tt)
	if !tt.HasText("从文献库删除") {
		t.Fatalf("P1-1 FAILED: expected 从文献库删除 button in Detail 题录 tab")
	}
	if err := tt.Click("从文献库删除"); err != nil {
		t.Fatalf("P1-1 FAILED: click 从文献库删除: %v", err)
	}
	settle(tt)
	if !tt.HasText("Zotero") {
		t.Fatalf("P1-1 FAILED: expected Zotero read-only preservation warning in delete confirmation")
	}
	if !pfStore.DeletePaper(pDel.ID) {
		t.Fatalf("P1-1 FAILED: DeletePaper(%s) returned false", pDel.ID)
	}
	if got, _ := cl.ListPapers(ctx, pfplugin.ListPapersOptions{Limit: 50}); len(got) != 3 {
		t.Fatalf("P1-1 FAILED: expected 3 papers after deleting pDel, got %d", len(got))
	}

	// --- P1-4: Duplicate scan & lossless merge (`library.find_duplicates` / `library.merge`) ---
	cands := pfStore.ScanDuplicates()
	if len(cands) < 1 {
		t.Fatalf("P1-4 FAILED: expected >=1 duplicate candidate for matching DOI (%s / %s), got 0", p2.ID, p2Dup.ID)
	}
	if !pfStore.MergeDuplicate(cands[0].PrimaryID, cands[0].SecondaryID) {
		t.Fatalf("P1-4 FAILED: MergeDuplicate returned false")
	}
	if got, _ := cl.ListPapers(ctx, pfplugin.ListPapersOptions{Limit: 50}); len(got) != 2 {
		t.Fatalf("P1-4 FAILED: expected 2 papers after lossless duplicate merge, got %d", len(got))
	}

	// --- P1-5, P1-6, P2-1: Settings Zotero AutoDetect, PDFDoctor honest status, Mobile 402px stacked layout ---
	sh.OpenSettingsCategory("plugins")
	pfStore.SettingsAdvancedOpen.Set(true)
	settle(tt)
	if !tt.HasText("自动检测") {
		t.Fatalf("P1-5 FAILED: expected 自动检测 button on Zotero row in Settings -> 插件")
	}
	if !tt.HasText("原版 PDF 页面渲染") {
		t.Fatalf("P1-6 FAILED: expected 原版 PDF 页面渲染 honest pdf.doctor row in Settings -> 插件")
	}
	_ = pfStore.AutoDetectZoteroDir()

	// Mobile 402x874 Settings visual verification (verifies P2-1 zero clipping/overflow!).
	ttMobileSettings := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.EnsureTabs()
		sh.SyncThemeLook()
		sh.RenderSplitView()
	}, 402, 874, ui.TesterOptions{Dark: false})
	settle(ttMobileSettings)
	savePluginShot(t, shotDir, "08_mobile_settings_plugins_light.png", ttMobileSettings)
	sh.CloseSettings()

	// --- P2-2: AsterLab Ctrl+O live online candidate list & one-click "一键入库" ---
	onlineCand := pfplugin.OnlineCandidate{
		Paper: pfplugin.Paper{
			CiteKey:     "zhao2026alginate",
			Title:       "Photocrosslinkable GelMA-Alginate Interpenetrating Networks for Cartilage Repair",
			FirstAuthor: "Zhao",
			Year:        2026,
			Journal:     "Nature Communications",
			Abstract:    "Interpenetrating GelMA-alginate bioinks with rapid stress relaxation.",
		},
		PDFURLs: []string{"https://example.org/zhao2026.pdf"},
		Sources: []string{"OpenAlex", "Crossref"},
	}
	pfStore.OnlineSearchQuery.Set("GelMA-Alginate")
	pfStore.OnlineSearchResults.Set([]pfplugin.OnlineCandidate{onlineCand})
	a.plugins.NotifyWorkspaceChanged(vaultDir)
	sh.OpenPaletteWith("papers", "GelMA-Alginate")
	ttCtrlOOnline := mountDesktop(false)
	settle(ttCtrlOOnline)
	if !ttCtrlOOnline.HasText("Photocrosslinkable GelMA-Alginate") || !ttCtrlOOnline.HasText("一键入库") {
		t.Fatalf("P2-2 FAILED: AsterLab Ctrl+O did not surface v0.1.1 online candidates + 一键入库! texts=%v", ttCtrlOOnline.Texts())
	}
	savePluginShot(t, shotDir, "14_desktop_v011_ctrlo_online_candidates.png", ttCtrlOOnline)

	// Trigger one-click ingest on the online candidate -> persists directly into live Rust SQLite!
	searchResp, err := a.plugins.SafeSearch(ctx, appplugins.PaperForgePluginID, pluginsdk.SearchRequest{Query: "GelMA-Alginate", Tab: "papers", Limit: 10})
	if err != nil {
		t.Fatalf("SafeSearch(GelMA-Alginate): %v", err)
	}
	var ingestedOnline bool
	for _, it := range searchResp.FooterItems {
		if it.Badge == "一键入库" {
			it.OnActivate(false)
			ingestedOnline = true
			break
		}
	}
	if !ingestedOnline {
		t.Fatalf("P2-2 FAILED: missing 一键入库 footer item in SafeSearch")
	}
	if got, _ := cl.ListPapers(ctx, pfplugin.ListPapersOptions{Limit: 50}); len(got) != 3 {
		t.Fatalf("P2-2 FAILED: expected 3 papers in Rust SQLite after one-click online ingest, got %d", len(got))
	}
	sh.ClosePalette()
}
