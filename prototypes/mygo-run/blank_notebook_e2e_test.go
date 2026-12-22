package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/astercore"
	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
)

func TestBlankNotebookBiofilmE2E(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "BlankNotebookVault")
	if err := os.MkdirAll(vaultRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	a, sh := newWiredFSMTestApp(t, vaultRoot)
	a.createBlankExperiment("")
	tab := sh.ActiveTab()
	if tab == nil || tab.FilePath == "" {
		t.Fatalf("expected active tab opened after createBlankExperiment, got %+v", tab)
	}
	relPath := tab.FilePath
	if tab.Mode != shell.ModeEdit {
		t.Fatalf("expected ModeEdit on blank experiment open, got %q", tab.Mode)
	}

	tm := newSEPTelemetry(t)
	defer tm.flush("BlankNotebookBiofilmE2E")

	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 1360, 900, ui.TesterOptions{Dark: false})
	tt.Frame()

	// 1. Blank paper start: 0 modules + type freeform Biofilm note (mentioning CLSM) -> 0 diagnostics, Ready=true.
	ld0, err := a.docStore.Open(relPath)
	if err != nil {
		t.Fatalf("docStore.Open initial: %v", err)
	}
	if ld0.Parsed != nil && len(ld0.Parsed.Modules) != 0 {
		t.Fatalf("expected 0 modules on blank start, got %d", len(ld0.Parsed.Modules))
	}
	if err := tm.click(tt, "科学笔记正文"); err != nil {
		t.Fatalf("click live prose editor: %v", err)
	}
	tm.typeText(tt, "Biofilm 双支路自由笔记：设置 HAMA 与 Van 处理，后续使用 CLSM 观察生物膜。")

	ldFree, err := a.docStore.Open(relPath)
	if err != nil {
		t.Fatalf("docStore.Open freeform: %v", err)
	}
	if diags := asterdoc.DiagnoseDocument(ldFree.Parsed, nil); len(diags) != 0 {
		t.Fatalf("freeform Biofilm note must have 0 diagnostics (P7), got %+v", diags)
	}
	if assess := astercore.AssessDocument(ldFree.Parsed, nil); !assess.Ready || assess.Blocking != 0 || assess.Confirm != 0 {
		t.Fatalf("freeform Biofilm note must be Ready with 0 Blocking/Confirm (P6), got %+v", assess)
	}

	// Helper to insert a scientific module cleanly via unified toolbar `/` -> Slash palette (0 AI, 0 templates, 0 raw YAML).
	insertViaSlash := func(menuLabel string) {
		t.Helper()
		if err := tm.click(tt, "插入科学组件 / 步骤 / 图片 (/)"); err != nil {
			t.Fatalf("open slash menu: %v", err)
		}
		if err := tm.click(tt, menuLabel); err != nil {
			t.Fatalf("click slash menu item %q: %v", menuLabel, err)
		}
		tt.Frame()
	}

	// 2. Insert group_table via Slash, add 3 groups visually, and add a factor column (+ 因子列 -> "Van").
	insertViaSlash("实验分组")
	for gIdx := 0; gIdx < 3; gIdx++ {
		if !scrollUntilVisible(tt, tm, "+ 添加组", 1360, 900) {
			t.Fatalf("+ 添加组 not visible before adding group #%d", gIdx+1)
		}
		if err := tm.click(tt, "+ 添加组"); err != nil {
			t.Fatalf("click + 添加组 #%d: %v", gIdx+1, err)
		}
	}
	if !scrollUntilVisible(tt, tm, "+ 因子列", 1360, 900) {
		t.Fatalf("+ 因子列 not visible in group_table")
	}
	if err := tm.click(tt, "+ 因子列"); err != nil {
		t.Fatalf("click + 因子列: %v", err)
	}
	if err := tm.click(tt, "因子名（如 Van / 浓度）"); err != nil {
		t.Fatalf("focus factor column input: %v", err)
	}
	tm.typeText(tt, "Van")
	if err := tm.click(tt, "添加因子"); err != nil {
		t.Fatalf("click 添加因子: %v", err)
	}

	ldGrp, err := a.docStore.Open(relPath)
	if err != nil {
		t.Fatalf("open after group edits: %v", err)
	}
	if !strings.Contains(ldGrp.Source, "Van") {
		t.Fatalf("expected added factor column 'Van' persisted in source, got:\n%s", ldGrp.Source)
	}

	// 3. Insert 1st container (CV 96-well plate) & populate from declared groups in 1 click.
	insertViaSlash("孔板布局")
	if !scrollUntilVisible(tt, tm, "复用实验分组排布", 1360, 900) {
		t.Fatalf("复用实验分组排布 not visible on plate 1")
	}
	if err := tm.click(tt, "复用实验分组排布"); err != nil {
		t.Fatalf("click 复用实验分组排布 on plate 1: %v", err)
	}

	scrollAnyDir := func(target string) bool {
		pt := ui.Point{X: 680, Y: 450}
		if r, ok := tt.Find(target); ok && r.W > 0 && r.H > 0 && r.Y >= 40 && r.Y+r.H <= 785 {
			return true
		}
		// Scroll down first
		for step := 0; step < 12; step++ {
			tt.Scroll(pt, 0, -240)
			tt.Frame()
			tm.scrolls++
			if r, ok := tt.Find(target); ok && r.W > 0 && r.H > 0 && r.Y >= 40 && r.Y+r.H <= 785 {
				return true
			}
		}
		// Scroll back up in case element shrunk above the viewport
		for step := 0; step < 24; step++ {
			tt.Scroll(pt, 0, 240)
			tt.Frame()
			tm.scrolls++
			if r, ok := tt.Find(target); ok && r.W > 0 && r.H > 0 && r.Y >= 40 && r.Y+r.H <= 785 {
				return true
			}
		}
		return false
	}

	// 4. Insert 2nd container (CLSM dish), switch topology visually to "培养皿", and share groups across containers.
	insertViaSlash("孔板布局")
	if !scrollAnyDir("复用实验分组排布") {
		t.Fatalf("复用实验分组排布 not visible on plate 2 (dish candidate)")
	}
	// Scroll upward until the 2nd plate's header trigger ("孔板") is comfortably inside the viewport.
	var plate2TopoRect ui.Rect
	foundPlate2Topo := false
	for step := 0; step < 16; step++ {
		var matches []ui.AccessInfo
		for _, ai := range tt.AccessAll() {
			if ai.Name == "孔板" && !ai.Offscreen && ai.Bounds.W > 0 && ai.Bounds.H > 0 {
				matches = append(matches, ai)
			}
		}
		if len(matches) > 0 {
			last := matches[len(matches)-1]
			if last.Bounds.Y >= 90 && last.Bounds.Y+last.Bounds.H <= 760 {
				plate2TopoRect = last.Bounds
				foundPlate2Topo = true
				break
			}
		}
		tt.Scroll(ui.Point{X: 680, Y: 450}, 0, 200)
		tt.Frame()
		tm.scrolls++
	}
	if !foundPlate2Topo {
		if r, ok := tt.Find("孔板"); ok && r.W > 0 && r.H > 0 {
			plate2TopoRect = r
			foundPlate2Topo = true
		}
	}
	if !foundPlate2Topo {
		t.Fatalf("could not locate 2nd plate topology selector '孔板'")
	}
	tt.ClickAt(ui.Point{X: plate2TopoRect.X + plate2TopoRect.W*0.5, Y: plate2TopoRect.Y + plate2TopoRect.H*0.5})
	tt.Frame()
	tm.clicks++
	if err := tm.click(tt, "培养皿"); err != nil {
		t.Fatalf("select 培养皿 topology: %v", err)
	}
	if !scrollAnyDir("复用实验分组排布") {
		ldDbg, _ := a.docStore.Open(relPath)
		srcDbg := ""
		if ldDbg != nil {
			srcDbg = ldDbg.Source
		}
		t.Fatalf("复用实验分组排布 not visible after switching 2nd plate to dish (source=%s)", srcDbg)
	}
	if err := tm.click(tt, "复用实验分组排布"); err != nil {
		t.Fatalf("click 复用实验分组排布 on dish container: %v", err)
	}

	ldDual, err := a.docStore.Open(relPath)
	if err != nil {
		t.Fatalf("open after dual containers: %v", err)
	}
	graphDual := asterdoc.BuildSciGraph(ldDual.Parsed)
	if len(graphDual.Containers) < 2 {
		t.Fatalf("expected >= 2 containers after inserting plate + dish, got %d", len(graphDual.Containers))
	}
	hasDishTopo := false
	for _, c := range graphDual.Containers {
		if c.Topology == "dish" && c.TotalWells > 0 {
			hasDishTopo = true
		}
	}
	if !hasDishTopo {
		t.Fatalf("expected non-empty dish container in SciGraph, got %+v", graphDual.Containers)
	}
	hasSharedEdge := false
	for _, e := range asterdoc.BuildSciEdges(ldDual.Parsed, graphDual) {
		if e.Kind == asterdoc.EdgeSharedCondition {
			hasSharedEdge = true
			if e.PropagatesExclusion {
				t.Fatalf("EdgeSharedCondition MUST NOT propagate outlier exclusion")
			}
		}
	}
	if !hasSharedEdge {
		t.Fatalf("expected EdgeSharedCondition linking plate + dish containers")
	}

	// 5. Insert calculator via Slash, switch scenario to "组分配液（关联容器）", and add a component visually.
	insertViaSlash("计算器")
	if !scrollUntilVisible(tt, tm, "计算场景", 1360, 900) {
		t.Fatalf("计算场景 menu not visible on calculator")
	}
	if err := tm.click(tt, "计算场景"); err != nil {
		t.Fatalf("open 计算场景 menu: %v", err)
	}
	if err := tm.click(tt, "组分配液（关联容器）"); err != nil {
		t.Fatalf("select 组分配液（关联容器）: %v", err)
	}
	if !scrollUntilVisible(tt, tm, "+ 添加组分", 1360, 900) {
		t.Fatalf("+ 添加组分 button not visible in mastermix visual editor")
	}
	if err := tm.click(tt, "+ 添加组分"); err != nil {
		t.Fatalf("click + 添加组分: %v", err)
	}

	if outDir := strings.TrimSpace(os.Getenv("ASTERLAB_EXPORT_BLANK_E2E_SHOTS")); outDir != "" {
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if f, fErr := os.Create(filepath.Join(outDir, "edit_1360x900.png")); fErr == nil {
			_ = png.Encode(f, tt.Image())
			_ = f.Close()
		}
	}

	// 6. Switch to ModeLab -> verify plan safety & 0 blocking -> record in-situ observation.
	if err := tm.click(tt, "实验执行模式 · 防误触 (Ctrl+E)"); err != nil {
		t.Fatalf("switch to ModeLab: %v", err)
	}
	if !scrollAnyDir("实验空白补记区") {
		rLab, okLab := tt.Find("实验空白补记区")
		t.Fatalf("expected 实验空白补记区 in ModeLab (found=%v rect=%+v hasBadge=%v)", okLab, rLab, tt.HasText("实验模式 · 防误触"))
	}
	if err := tm.click(tt, "实验空白补记区"); err != nil {
		t.Fatalf("click 实验空白补记区: %v", err)
	}
	tm.typeText(tt, "Biofilm 双容器接种完成，CLSM 样品已独立编号。")
	if _, ok := tt.Find("写入实验记录"); ok {
		if err := tm.click(tt, "写入实验记录"); err != nil {
			t.Fatalf("click 写入实验记录: %v", err)
		}
	}

	// 7. Switch to ModeManuscript via More menu -> verify unified presentation & zero raw tokens.
	if err := tm.click(tt, "更多文档操作"); err != nil {
		t.Fatalf("open more menu for ModeManuscript: %v", err)
	}
	tt.Frame()
	if err := tm.click(tt, "出版 / 手稿预览"); err != nil {
		t.Fatalf("switch to ModeManuscript: %v", err)
	}
	if !tt.HasText("实验因素矩阵") || !tt.HasText("共享处理条件 · 独立物理容器") {
		t.Fatalf("expected factor matrix and multi-container comparison in ModeManuscript, texts=%q", tt.Texts())
	}
	if tt.HasText("FORMULA / COMPOSITION") || tt.HasText("OPERATE ·") {
		t.Fatalf("unexpected engineering strings in ModeManuscript")
	}
	if outDir := strings.TrimSpace(os.Getenv("ASTERLAB_EXPORT_BLANK_E2E_SHOTS")); outDir != "" {
		ttTall := ui.NewTesterWith(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			sh.RenderSplitView()
		}, 1360, 1400, ui.TesterOptions{Dark: false})
		ttTall.Frame()
		if f, fErr := os.Create(filepath.Join(outDir, "manuscript_1360x1400.png")); fErr == nil {
			_ = png.Encode(f, ttTall.Image())
			_ = f.Close()
		}
	}

	// 8. Reload vault in brand-new app instance and assert lossless persistence of all freeform & structured objects.
	a.saveVaultWorkspace()
	a2, _ := newWiredFSMTestApp(t, vaultRoot)
	ldReload, err := a2.docStore.Open(relPath)
	if err != nil {
		t.Fatalf("reload saved document in fresh app: %v", err)
	}
	src := ldReload.Source
	for _, want := range []string{
		"Biofilm 双支路自由笔记",
		"CLSM 样品已独立编号",
		"Van",
		"topology: dish",
		"mode: group_mastermix",
		"plate_ref:",
		"组分 3",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("reloaded source missing %q:\n%s", want, src)
		}
	}
	for _, d := range asterdoc.DiagnoseDocument(ldReload.Parsed, nil) {
		if d.Severity == asterdoc.SeverityBlocking {
			t.Fatalf("reloaded blank-created Biofilm notebook must have 0 Blocking issues, got %+v", d)
		}
	}
	if assess := astercore.AssessDocument(ldReload.Parsed, nil); assess.Blocking != 0 {
		t.Fatalf("AssessDocument on reloaded blank-created notebook has Blocking > 0: %+v", assess)
	}
}
