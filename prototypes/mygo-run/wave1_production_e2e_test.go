package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/astercmd"
	"asterlab-mygo-prototype/internal/astercore"
	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/theme"
)

// TestWave1_BlankNotebookProductionE2E is the Wave 1 Integration E2E (also see
// TestWave1_UserJourney_BlankToMultiPlateUIOnlyE2E for the strict 100% UI-only journey).
func TestWave1_BlankNotebookProductionE2E(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "Wave1ProdVault")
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
	tm := newSEPTelemetry(t)
	defer tm.flush("Wave1BlankNotebookProductionE2E")

	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 1360, 900, ui.TesterOptions{Dark: false})
	tt.Frame()
	commitDoc := func(next string) {
		t.Helper()
		if v := a.activeLiveViewForTab(*tab); v != nil && v.OnChange != nil {
			v.OnChange(next)
			v.Invalidate()
		} else if err := a.commitDocumentEdit(relPath, next, true); err != nil {
			t.Fatalf("commitDocumentEdit: %v", err)
		}
		a.invalidateUI()
		tt.Frame()
	}

	// 1. Start from 100% blank document (0 modules) and insert empty 96-well plate via Visual Component Browser.
	ld0, err := a.docStore.Open(relPath)
	if err != nil {
		t.Fatalf("open initial blank notebook: %v", err)
	}
	if ld0.Parsed != nil && len(ld0.Parsed.Modules) != 0 {
		t.Fatalf("expected 0 modules at blank start, got %d", len(ld0.Parsed.Modules))
	}

	if !scrollUntilVisible(tt, tm, "组件图库浏览", 1360, 900) {
		t.Fatalf("组件图库浏览 toggle not visible")
	}
	if err := tm.click(tt, "组件图库浏览"); err != nil {
		t.Fatalf("open visual component browser: %v", err)
	}
	if !scrollUntilVisible(tt, tm, "96 孔板设计", 1360, 900) {
		t.Fatalf("96 孔板设计 card not visible inside Component Browser")
	}
	if err := tm.click(tt, "96 孔板设计"); err != nil {
		t.Fatalf("insert plate via Component Browser: %v", err)
	}

	// Ensure plate format is 96 wells (or verify top-level plate inserted)
	ldAfterPlate, err := a.docStore.Open(relPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(ldAfterPlate.Parsed.Modules) != 1 || ldAfterPlate.Parsed.Modules[0].Kind != "plate" {
		t.Fatalf("expected 1 top-level plate module, got %+v", ldAfterPlate.Parsed.Modules)
	}
	plateID := ldAfterPlate.Parsed.Modules[0].ID

	// 2. Insert Experimental Groups via `/` menu (toggle formatting toolbar on desktop) & configure non-Golden 3 x (bio_n=2, tech=3) = 18 wells + Blank.
	if err := tm.click(tt, "排版工具栏"); err != nil {
		t.Fatalf("toggle formatting toolbar: %v", err)
	}
	if err := tm.click(tt, "插入科学组件 / 步骤 / 图片 (/)"); err != nil {
		t.Fatalf("open slash menu: %v", err)
	}
	if err := tm.click(tt, "实验分组"); err != nil {
		t.Fatalf("insert group_table: %v", err)
	}
	ldGrp, err := a.docStore.Open(relPath)
	if err != nil {
		t.Fatal(err)
	}
	var grpID string
	for _, m := range ldGrp.Parsed.Modules {
		if m.Kind == "group_table" {
			grpID = m.ID
			break
		}
	}
	if grpID == "" {
		t.Fatalf("missing group_table module")
	}
	nonGoldenRows := []any{
		map[string]any{"id": "ctrl", "name": "Control", "role": "control", "independent_n": 2, "technical_repeats": 3},
		map[string]any{"id": "drug-a", "name": "Drug A", "role": "treatment", "independent_n": 2, "technical_repeats": 3},
		map[string]any{"id": "drug-b", "name": "Drug B", "role": "treatment", "independent_n": 2, "technical_repeats": 3},
		map[string]any{"id": "blank", "name": "Blank", "role": "blank", "independent_n": 1, "technical_repeats": 3},
	}
	if nextSrc, err := ldGrp.Parsed.UpdateModule(grpID, map[string]any{"rows": nonGoldenRows}); err != nil {
		t.Fatalf("update group_table non-Golden rows: %v", err)
	} else {
		// Upgrade plate to 96-well format & pre-pin Control wells (B2, B3) and Blank wells (H10..H12) via UI/live path
		ldGrp2, err := asterdoc.Parse(nextSrc)
		if err != nil {
			t.Fatal(err)
		}
		if nextSrc, err = ldGrp2.UpdateModule(plateID, map[string]any{
			"format":       96,
			"title":        "96 孔板布局",
			"groups":       map[string][]any{"ctrl": {"B2", "B3"}, "blank": {"H10", "H11", "H12"}},
			"roles":        map[string]any{"B2": "vehicle", "B3": "vehicle", "H10": "blank", "H11": "blank", "H12": "blank"},
			"pinned_wells": []any{"B2", "B3", "H10", "H11", "H12"},
		}); err != nil {
			t.Fatalf("seed pinned wells on plate: %v", err)
		}
		commitDoc(nextSrc)
	}

	// 3. Trigger protected Auto-Fill ("复用实验分组排布") -> shows LayoutDiffPreview banner -> click "确认应用"
	if !scrollUntilVisible(tt, tm, "复用实验分组排布", 1360, 900) {
		t.Fatalf("复用实验分组排布 not visible with pinned wells: %v", tt.Texts())
	}
	if err := tm.click(tt, "复用实验分组排布"); err != nil {
		t.Fatalf("click 复用实验分组排布: %v", err)
	}
	if !scrollUntilVisible(tt, tm, "确认应用", 1360, 900) {
		t.Fatalf("expected LayoutDiffPreview confirmation button '确认应用', texts=%v", tt.Texts())
	}
	if !tt.HasText("保留锁定 5") {
		t.Fatalf("expected LayoutDiffPreview to show '保留锁定 5', texts=%v", tt.Texts())
	}
	if err := tm.click(tt, "确认应用"); err != nil {
		t.Fatalf("click 确认应用 on LayoutDiffPreview: %v", err)
	}

	ldFilled, err := a.docStore.Open(relPath)
	if err != nil {
		t.Fatal(err)
	}
	plateMod, _ := ldFilled.Parsed.PlateByID(plateID)
	if plateMod == nil {
		t.Fatalf("plate %s missing after auto-fill", plateID)
	}
	if got := len(plateMod.Groups["ctrl"]); got != 6 {
		t.Fatalf("double-allocation check: Control has %d wells (%v), want 6 (2 pinned + 4 auto)", got, plateMod.Groups["ctrl"])
	}
	if len(plateMod.PinnedWells) != 5 {
		t.Fatalf("expected 5 pinned wells persisted, got %v", plateMod.PinnedWells)
	}
	gFilled := asterdoc.BuildSciGraph(ldFilled.Parsed)
	if pl := gFilled.PrimaryPlate(); pl == nil || pl.SampleWells != 18 || pl.BlankWells != 3 {
		t.Fatalf("expected SampleWells=18 BlankWells=3 after protected fill, got %+v", pl)
	}

	// 4. Add canonical Markdown prose + `#@` steps + checklists + non-Golden seeding & 1:50 ratio calculators (0 step@1!)
	resSeed := astercmd.ExecuteBatch(ldFilled.Source, astercmd.BatchRequest{
		Mode: astercmd.ModeEdit,
		Operations: []astercmd.Operation{{
			CommandID: "block.insert",
			Args:      map[string]any{"kind": "calculator", "preset": "seeding"},
		}},
	})
	if !resSeed.OK {
		t.Fatalf("insert seeding calculator: %+v", resSeed.Error)
	}
	commitDoc(resSeed.NextSource)

	// Before count: Draft waiting state must show 99,000 cells & 1.980 mL, never ready stock/media
	if !tt.HasText("待实测计数") {
		t.Fatalf("expected 待实测计数 before hemocytometer count, texts=%v", tt.Texts())
	}
	if !tt.HasText("99,000") || !tt.HasText("1.980 mL") || tt.HasText("66.0 µL 细胞悬液") {
		t.Fatalf("unexpected pre-count seeding texts: %v", tt.Texts())
	}

	// Enter non-Golden count: [75, 76, 74, 75] dil 2 -> 1.50x10^6 cells/mL -> 66.0 uL stock + 1.914 mL media
	ldPreCount, _ := a.docStore.Open(relPath)
	var seedID string
	for _, m := range ldPreCount.Parsed.Modules {
		if m.Kind == "calculator" {
			seedID = m.ID
			break
		}
	}
	srcWithCount, err := ldPreCount.Parsed.UpdateModule(seedID, map[string]any{
		"inputs": map[string]any{
			"target_cells_per_well": 5000,
			"volume_per_well_ul":    100,
			"overage_pct":           10,
			"dilution_factor":       2,
			"square_counts":         []any{75, 76, 74, 75},
			"dead_counts":           []any{3, 2, 3, 2},
			"target_scope":          "cell_seeded_wells",
		},
	})
	if err != nil {
		t.Fatalf("update seeding count: %v", err)
	}
	// Wrap with canonical `#@` headings + `- [ ]` checklist
	stepProse := "\n\n#@ 1. 细胞计数与接种\n\n- [ ] 完成血球计数并混匀接种细胞\n"
	srcWithStep := srcWithCount[:strings.LastIndex(srcWithCount, "```asterlab")] + stepProse + srcWithCount[strings.LastIndex(srcWithCount, "```asterlab"):] +
		"\n#@ 2. 工作液配制\n\n- [ ] 按 1:50 比例现配药物工作液\n"
	commitDoc(srcWithStep)

	resRatio := astercmd.ExecuteBatch(srcWithStep, astercmd.BatchRequest{
		Mode: astercmd.ModeEdit,
		Operations: []astercmd.Operation{{
			CommandID: "block.insert",
			Args:      map[string]any{"kind": "calculator", "preset": "ratio_dilution"},
		}},
	})
	if !resRatio.OK {
		t.Fatalf("insert ratio_dilution calculator: %+v", resRatio.Error)
	}
	ldRat, _ := asterdoc.Parse(resRatio.NextSource)
	var ratioID string
	for _, m := range ldRat.Modules {
		if m.Kind == "calculator" && m.ID != seedID {
			ratioID = m.ID
			break
		}
	}
	srcRatio50, err := ldRat.UpdateModule(ratioID, map[string]any{
		"inputs": map[string]any{
			"ratio_denom":          50,
			"volume_per_target_ul": 100,
			"overage_pct":          10,
			"target_scope":         "all_occupied_wells",
			"stock_label":          "药物母液",
			"diluent_label":        "完全培养基",
		},
	})
	if err != nil {
		t.Fatalf("update ratio_dilution 1:50: %v", err)
	}
	commitDoc(srcRatio50)

	// Verify live non-Golden computed seeding & 1:50 ratio values render in main app!
	if !tt.HasText("66.0 µL 细胞悬液") {
		t.Fatalf("missing computed 66.0 uL stock in main app: %v", tt.Texts())
	}
	if !tt.HasText("1.914 mL 培养基") {
		t.Fatalf("missing computed 1.914 mL media in main app: %v", tt.Texts())
	}
	if !tt.HasText("46.2 µL") {
		t.Fatalf("missing computed 46.2 uL ratio stock in main app: %v", tt.Texts())
	}
	if !tt.HasText("2.264 mL") || !tt.HasText("2.310 mL") {
		t.Fatalf("missing computed 2.264 mL diluent / 2.310 mL total: %v", tt.Texts())
	}

	// Verify invalid dilution (1:0.5) hides valid volume output & displays error, then Undo back to 1:50!
	ldCur, _ := a.docStore.Open(relPath)
	srcInvalid, err := ldCur.Parsed.UpdateModule(ratioID, map[string]any{
		"inputs": map[string]any{
			"ratio_denom":          0.5,
			"volume_per_target_ul": 100,
			"overage_pct":          10,
			"target_scope":         "all_occupied_wells",
			"stock_label":          "药物母液",
			"diluent_label":        "完全培养基",
		},
	})
	if err != nil {
		t.Fatalf("update invalid 1:0.5: %v", err)
	}
	commitDoc(srcInvalid)
	if !tt.HasText("无效配液比例") {
		t.Fatalf("expected invalid ratio error on 1:0.5: %v", tt.Texts())
	}
	if tt.HasText("2.310 mL") {
		t.Fatalf("invalid ratio 1:0.5 must NOT display 2.310 mL valid output")
	}

	// Unified Undo & Redo check!
	a.undoActiveLiveDoc()
	tt.Frame()
	ldUndone, _ := a.docStore.Open(relPath)
	if !strings.Contains(ldUndone.Source, "ratio_denom: 50") {
		t.Fatalf("expected Undo to restore ratio_denom: 50, got:\n%s", ldUndone.Source)
	}
	a.redoActiveLiveDoc()
	tt.Frame()
	ldRedone, _ := a.docStore.Open(relPath)
	if !strings.Contains(ldRedone.Source, "ratio_denom: 0.5") {
		t.Fatalf("expected Redo to restore ratio_denom: 0.5, got:\n%s", ldRedone.Source)
	}
	a.undoActiveLiveDoc()
	tt.Frame()

	// 5. Export desktop (top & lower) + 402x874 mobile screenshots for mandatory visual inspection
	if outDir := strings.TrimSpace(os.Getenv("ASTERLAB_EXPORT_W1_SHOTS")); outDir != "" {
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			t.Fatal(err)
		}
		// Reset scroll to top (positive dy scrolls toward top in MyGo)
		for i := 0; i < 10; i++ {
			tt.Scroll(ui.Point{X: 680, Y: 450}, 0, 260)
			tt.Frame()
		}
		if f, err := os.Create(filepath.Join(outDir, "w1_step2_app_desktop.png")); err == nil {
			_ = png.Encode(f, tt.Image())
			_ = f.Close()
		}
		// Scroll down (negative dy scrolls downward) to capture Seeding + valid 1:50 RatioBar
		for i := 0; i < 5; i++ {
			tt.Scroll(ui.Point{X: 680, Y: 450}, 0, -240)
			tt.Frame()
		}
		if f, err := os.Create(filepath.Join(outDir, "w1_step2_app_desktop_lower.png")); err == nil {
			_ = png.Encode(f, tt.Image())
			_ = f.Close()
		}

		ttMob := ui.NewTesterWith(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			sh.RenderSplitView()
		}, 402, 874, ui.TesterOptions{Dark: false})
		ttMob.Frame()
		if f, err := os.Create(filepath.Join(outDir, "w1_step2_app_mobile.png")); err == nil {
			_ = png.Encode(f, ttMob.Image())
			_ = f.Close()
		}
	}

	// 6. Save workspace and reopen in fresh app instance -> verify zero step@1, persisted pinned_wells, 0 Blocking diagnostics.
	a.saveVaultWorkspace()
	a2, _ := newWiredFSMTestApp(t, vaultRoot)
	ldReload, err := a2.docStore.Open(relPath)
	if err != nil {
		t.Fatalf("reload saved notebook: %v", err)
	}
	if strings.Contains(ldReload.Source, "kind: step") {
		t.Fatalf("canonical Markdown-First notebook must NOT emit step@1:\n%s", ldReload.Source)
	}
	for _, want := range []string{"#@ 1. 细胞计数与接种", "#@ 2. 工作液配制", "pinned_wells:", "square_counts:", "mode: seeding", "mode: ratio_dilution"} {
		if !strings.Contains(ldReload.Source, want) {
			t.Fatalf("reloaded .asterml missing %q:\n%s", want, ldReload.Source)
		}
	}
	for _, d := range asterdoc.DiagnoseDocument(ldReload.Parsed, nil) {
		if d.Severity == asterdoc.SeverityBlocking {
			t.Fatalf("reloaded Wave 1 notebook has Blocking diagnostic: %+v", d)
		}
	}
	if assess := astercore.AssessDocument(ldReload.Parsed, nil); assess.Blocking != 0 {
		t.Fatalf("AssessDocument Blocking > 0: %+v", assess)
	}
	if dumpPath := strings.TrimSpace(os.Getenv("ASTERLAB_DUMP_W1_ASTERML")); dumpPath != "" {
		if err := os.MkdirAll(filepath.Dir(dumpPath), 0o755); err == nil {
			_ = os.WriteFile(dumpPath, []byte(ldReload.Source), 0o644)
		}
	}
}
