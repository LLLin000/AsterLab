package main

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/astercore"
	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/theme"
)

// TestWave1_UserJourney_BlankToMultiPlateUIOnlyE2E enforces a strict 100% UI-only
// user journey from a blank notebook to a saved multi-plate experiment:
//   - ZERO doc.UpdateModule
//   - ZERO astercmd.ExecuteBatch
//   - ZERO raw Markdown string splicing
//   - ZERO pre-seeded wells
// Every mutation happens exclusively through visible UI controls (clicks, mouse drag-select,
// dropdown pickers, text inputs, block menus, and UI Undo/Redo hotkeys).
func TestWave1_UserJourney_BlankToMultiPlateUIOnlyE2E(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "Wave1UIJourneyVault")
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
	defer tm.flush("Wave1UserJourneyUIOnlyE2E")

	var actions []string
	recordAction := func(step string) {
		actions = append(actions, step)
	}

	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 1360, 900, ui.TesterOptions{Dark: false})
	tt.Frame()

	// Scroll helper searching both downward and upward until target is within the visible viewport.
	scrollToTarget := func(target string) bool {
		t.Helper()
		if r, ok := tt.Find(target); ok && r.W > 0 && r.H > 0 && r.Y >= 90 && r.Y+r.H <= 785 {
			return true
		}
		pt := ui.Point{X: 680, Y: 450}
		for i := 0; i < 20; i++ {
			tt.Scroll(pt, 0, -240)
			tt.Frame()
			tm.scrolls++
			if r, ok := tt.Find(target); ok && r.W > 0 && r.H > 0 && r.Y >= 90 && r.Y+r.H <= 785 {
				return true
			}
		}
		for i := 0; i < 40; i++ {
			tt.Scroll(pt, 0, 240)
			tt.Frame()
			tm.scrolls++
			if r, ok := tt.Find(target); ok && r.W > 0 && r.H > 0 && r.Y >= 90 && r.Y+r.H <= 785 {
				return true
			}
		}
		return false
	}

	clickUI := func(target string) {
		t.Helper()
		if r, ok := tt.Find(target); ok && r.W > 0 && r.H > 0 && r.Y >= 0 && r.Y+r.H <= 895 {
			if target == "空白组" || target == "对照组" || target == "处理组" || target == "锁定 / 解锁孔位" {
				if err := tm.click(tt, target); err != nil {
					t.Fatalf("click %q failed: %v", target, err)
				}
				recordAction("click:" + target)
				return
			}
		}
		if !scrollToTarget(target) {
			t.Fatalf("UI target %q not visible after scroll; texts=%v", target, tt.Texts())
		}
		if err := tm.click(tt, target); err != nil {
			t.Fatalf("click %q failed: %v", target, err)
		}
		recordAction("click:" + target)
	}

	replaceInputText := func(target, text string, pressEnter bool) {
		t.Helper()
		clickUI(target)
		tm.keyPress(tt, ui.Ctrl, ui.KeyA, "selectAll:"+target)
		tm.keyPress(tt, 0, ui.KeyBackspace, "clear:"+target)
		if text != "" {
			tm.typeText(tt, text)
		}
		if pressEnter {
			tm.keyPress(tt, 0, ui.KeyEnter, "submit:"+target)
		}
		recordAction(fmt.Sprintf("type:%s=%q", target, text))
	}

	replaceRectText := func(desc string, r ui.Rect, text string) {
		t.Helper()
		tt.ClickAt(ui.Point{X: r.X + r.W*0.5, Y: r.Y + r.H*0.5})
		tt.Frame()
		tm.keyPress(tt, ui.Ctrl, ui.KeyA, "selectAll:"+desc)
		tm.keyPress(tt, 0, ui.KeyBackspace, "clear:"+desc)
		if text != "" {
			tm.typeText(tt, text)
		}
		recordAction(fmt.Sprintf("type:%s=%q", desc, text))
	}

	insertFromComponentBrowser := func(itemLabel string) {
		t.Helper()
		clickUI("组件图库浏览")
		clickUI(itemLabel)
		recordAction("browser-insert:" + itemLabel)
	}

	plateGridRects := func() []ui.Rect {
		var out []ui.Rect
		for _, info := range tt.AccessAll() {
			if info.Name == "孔板网格" && info.Bounds.W > 40 && info.Bounds.H > 40 {
				out = append(out, info.Bounds)
			}
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Y < out[j].Y })
		return out
	}

	findWellRectInGrid := func(gridR ui.Rect, wellID string) (ui.Rect, bool) {
		wantName := "孔 " + wellID
		for _, info := range tt.AccessAll() {
			if info.Offscreen || info.Name != wantName {
				continue
			}
			b := info.Bounds
			if b.W <= 0 || b.H <= 0 {
				continue
			}
			cx := b.X + b.W*0.5
			cy := b.Y + b.H*0.5
			if cx >= gridR.X && cx <= gridR.X+gridR.W && cy >= gridR.Y && cy <= gridR.Y+gridR.H {
				return b, true
			}
		}
		return ui.Rect{}, false
	}

	dragSelectWellsInPlateIdx := func(plateIdx int, fromWell, toWell string) {
		t.Helper()
		pt := ui.Point{X: 680, Y: 450}
		findWellPair := func() (ui.Rect, ui.Rect, bool) {
			grids := plateGridRects()
			if len(grids) <= plateIdx {
				return ui.Rect{}, ui.Rect{}, false
			}
			g := grids[plateIdx]
			rA, okA := findWellRectInGrid(g, fromWell)
			rB, okB := findWellRectInGrid(g, toWell)
			if !okA || !okB {
				return ui.Rect{}, ui.Rect{}, false
			}
			if rA.Y < 45 || rB.Y+rB.H > 885 {
				return ui.Rect{}, ui.Rect{}, false
			}
			return rA, rB, true
		}
		rA, rB, ok := findWellPair()
		for i := 0; !ok && i < 20; i++ {
			tt.Scroll(pt, 0, -220)
			tt.Frame()
			rA, rB, ok = findWellPair()
		}
		for i := 0; !ok && i < 36; i++ {
			tt.Scroll(pt, 0, 220)
			tt.Frame()
			rA, rB, ok = findWellPair()
		}
		if !ok {
			t.Fatalf("wells %s..%s not visible in plate #%d", fromWell, toWell, plateIdx+1)
		}
		fromPt := ui.Point{X: rA.X + rA.W*0.5, Y: rA.Y + rA.H*0.5}
		toPt := ui.Point{X: rB.X + rB.W*0.5, Y: rB.Y + rB.H*0.5}
		tt.Drag(fromPt, toPt)
		tt.Frame()
		tt.Advance(220 * time.Millisecond)
		tt.Frame()
		recordAction(fmt.Sprintf("drag-wells:plate#%d:%s->%s", plateIdx+1, fromWell, toWell))
	}

	clickBelowAnchor := func(anchorText, targetLabel string) {
		t.Helper()
		if !scrollToTarget(anchorText) {
			t.Fatalf("anchor %q not visible", anchorText)
		}
		pt := ui.Point{X: 680, Y: 450}
		findBelow := func() (ui.Rect, bool) {
			anc, okA := tt.Find(anchorText)
			if !okA {
				return ui.Rect{}, false
			}
			for _, info := range tt.AccessAll() {
				if info.Offscreen || info.Bounds.W <= 0 || info.Bounds.H <= 0 {
					continue
				}
				if info.Name == targetLabel && info.Bounds.Y >= anc.Y-12 && info.Bounds.Y >= 40 && info.Bounds.Y+info.Bounds.H <= 890 {
					return info.Bounds, true
				}
			}
			return ui.Rect{}, false
		}
		r, ok := findBelow()
		for i := 0; !ok && i < 10; i++ {
			tt.Scroll(pt, 0, -180)
			tt.Frame()
			r, ok = findBelow()
		}
		if !ok {
			t.Fatalf("target %q not found below %q; texts=%v", targetLabel, anchorText, tt.Texts())
		}
		tt.ClickAt(ui.Point{X: r.X + r.W*0.5, Y: r.Y + r.H*0.5})
		tt.Frame()
		recordAction("click-below:" + anchorText + "->" + targetLabel)
	}

	// 1. Blank start: verify 0 modules.
	ld0, err := a.docStore.Open(relPath)
	if err != nil {
		t.Fatalf("open blank doc: %v", err)
	}
	if ld0.Parsed != nil && len(ld0.Parsed.Modules) != 0 {
		t.Fatalf("expected 0 modules on blank start, got %d", len(ld0.Parsed.Modules))
	}

	// 2. Insert Plate 1 via Visual Component Browser -> ensure 96-well format via UI dropdown if needed.
	insertFromComponentBrowser("插入 96 孔板设计")
	ld1, err := a.docStore.Open(relPath)
	if err != nil || len(ld1.Parsed.Modules) != 1 || ld1.Parsed.Modules[0].Kind != "plate" {
		t.Fatalf("expected 1 plate after browser insert, err=%v mods=%+v", err, ld1.Parsed.Modules)
	}
	plate1ID := ld1.Parsed.Modules[0].ID
	if ld1.Parsed.Modules[0].Plate != nil && ld1.Parsed.Modules[0].Plate.Format != 96 {
		clickUI(fmt.Sprintf("%d 孔", ld1.Parsed.Modules[0].Plate.Format))
		clickUI("96 孔板")
	}

	// 3. Insert Experimental Groups via Visual Component Browser (adjacent to Plate 1 -> pairs Figure+Aside!).
	insertFromComponentBrowser("插入 实验分组")
	ld2, err := a.docStore.Open(relPath)
	if err != nil {
		t.Fatal(err)
	}
	var grpID string
	for _, m := range ld2.Parsed.Modules {
		if m.Kind == "group_table" {
			grpID = m.ID
			break
		}
	}
	if grpID == "" {
		t.Fatalf("missing group_table module after browser insert")
	}

	// Verify 96-well Plate 1 + Group Table flow cleanly at full natural width (Tern intrinsic-height layout, no forced 2-col squish).
	grids := plateGridRects()
	rAddGrp, okAG := tt.Find("+ 添加组")
	if len(grids) == 0 || !okAG {
		t.Fatalf("expected plate grid (%d) and group table (%v) visible", len(grids), okAG)
	}
	if rAddGrp.Y <= grids[0].Y || grids[0].W < 600 {
		t.Fatalf("expected full-width vertical stacking of 96-well Plate 1 above Group Table (plate=%.1f..%.1f w=%.1f y=%.1f, grp y=%.1f)",
			grids[0].X, grids[0].X+grids[0].W, grids[0].W, grids[0].Y, rAddGrp.Y)
	}

	// 4. Configure 4 non-Golden groups purely via UI (+ 添加组, inline name, role select, n, rep):
	//    Control (control, 2x3), Drug A (treatment, 2x3), Drug B (treatment, 2x3), Blank (blank, 1x3).
	type grpSpec struct {
		name string
		role string
		n    string
		rep  string
	}
	wantedGroups := []grpSpec{
		{"Control", "对照组", "2", "3"},
		{"Drug A", "", "2", "3"},
		{"Drug B", "", "2", "3"},
		{"Blank", "空白组", "1", "3"},
	}
	for i, gs := range wantedGroups {
		clickUI("+ 添加组")
		if i == 0 && scrollToTarget("+ 复孔") {
			clickUI("+ 复孔")
		}
		replaceInputText(fmt.Sprintf("组别 %d 名称", i+1), gs.name, true)
		if gs.role != "" {
			clickUI(fmt.Sprintf("组别 %d 角色", i+1))
			clickUI(gs.role)
		}
		if gs.role != "空白组" {
			replaceInputText(fmt.Sprintf("组别 %d n", i+1), gs.n, true)
		}
		replaceInputText(fmt.Sprintf("组别 %d 复孔", i+1), gs.rep, true)
	}

	ldAfterGroups, _ := a.docStore.Open(relPath)
	gList := ldAfterGroups.Parsed.GroupList()
	if len(gList) != 4 {
		t.Fatalf("expected 4 groups configured via UI, got %d", len(gList))
	}
	ctrlID := gList[0].ID

	// 5. Mouse drag-select & pin Control (B2:B3) + Blank (H10:H12) purely through Plate 1 grid + floating bar!
	dragSelectWellsInPlateIdx(0, "B2", "B3")
	if !tt.HasText("已选 2 孔") {
		t.Fatalf("expected 2 selected wells (B2:B3) after drag, texts=%v", tt.Texts())
	}
	clickUI("分配分组：Control")
	dragSelectWellsInPlateIdx(0, "B2", "B3")
	clickUI("更多孔位操作")
	tt.Advance(180 * time.Millisecond)
	tt.Frame()
	clickUI("锁定 / 解锁孔位")

	dragSelectWellsInPlateIdx(0, "H10", "H12")
	if !tt.HasText("已选 3 孔") {
		t.Fatalf("expected 3 selected wells (H10:H12) after drag, texts=%v", tt.Texts())
	}
	clickUI("分配分组：Blank")
	dragSelectWellsInPlateIdx(0, "H10", "H12")
	clickUI("更多孔位操作")
	tt.Advance(180 * time.Millisecond)
	tt.Frame()
	clickUI("锁定 / 解锁孔位")

	// 6. Click "复用实验分组排布" -> verify LayoutDiffPreview banner ("保留锁定 5") -> click "确认应用".
	clickUI("复用实验分组排布")
	if !scrollToTarget("确认应用") || !tt.HasText("保留锁定 5") {
		t.Fatalf("expected LayoutDiffPreview banner with 保留锁定 5 & 确认应用, texts=%v", tt.Texts())
	}
	clickUI("确认应用")

	ldFilled1, _ := a.docStore.Open(relPath)
	p1Filled, _ := ldFilled1.Parsed.PlateByID(plate1ID)
	if p1Filled == nil || len(p1Filled.PinnedWells) != 5 || len(p1Filled.Groups[ctrlID]) != 6 || len(p1Filled.WellGroups()) != 21 {
		t.Fatalf("unexpected Plate 1 state after diff-confirmed auto-fill: %+v", p1Filled)
	}
	if p1Filled.Roles["H10"] != "blank" || p1Filled.Roles["B2"] != "vehicle" {
		t.Fatalf("pinned roles mismatch after auto-fill: %+v", p1Filled.Roles)
	}

	// Capture top desktop Figure+Aside screenshot (96-well Plate 1 + Groups)!
	if outDir := strings.TrimSpace(os.Getenv("ASTERLAB_EXPORT_W1_SHOTS")); outDir != "" {
		_ = os.MkdirAll(outDir, 0o755)
		pt := ui.Point{X: 680, Y: 450}
		for i := 0; i < 16; i++ {
			tt.Scroll(pt, 0, 260)
			tt.Frame()
		}
		if f, err := os.Create(filepath.Join(outDir, "w1_step21_desktop_top.png")); err == nil {
			_ = png.Encode(f, tt.Image())
			_ = f.Close()
		}
	}

	// 7. Insert Plate 2 via Component Browser & drag-select/assign 6 wells (B2:B7) to Drug A -> multi-plate state (21 vs 6 wells).
	insertFromComponentBrowser("插入 96 孔板设计")
	ldP2, _ := a.docStore.Open(relPath)
	var plate2ID string
	for _, m := range ldP2.Parsed.Modules {
		if m.Kind == "plate" && m.ID != plate1ID {
			plate2ID = m.ID
			break
		}
	}
	if plate2ID == "" {
		t.Fatalf("missing Plate 2 after browser insert")
	}
	if p2Mod, _ := ldP2.Parsed.PlateByID(plate2ID); p2Mod != nil && p2Mod.Format != 96 {
		clickBelowAnchor(plate1ID, fmt.Sprintf("%d 孔", p2Mod.Format))
		clickUI("96 孔板")
	}
	dragSelectWellsInPlateIdx(1, "B2", "B7")
	clickUI("分配分组：Drug A")
	ldP2Assigned, _ := a.docStore.Open(relPath)
	p2Mod, _ := ldP2Assigned.Parsed.PlateByID(plate2ID)
	if p2Mod == nil || len(p2Mod.WellGroups()) != 6 {
		t.Fatalf("expected 6 assigned wells on Plate 2, got %+v", p2Mod)
	}

	// 8. Insert Step & Checklist via Component Browser and assert Live Preview renders Step Pills (no raw `#@` or `- [ ]`).
	insertFromComponentBrowser("插入 实验步骤节")
	insertFromComponentBrowser("插入 操作检查清单")
	if !tt.HasText("STEP 1") || !tt.HasText("未完成") {
		t.Fatalf("expected STEP 1 pill and checklist checkbox (未完成) in Live Preview, texts=%v", tt.Texts())
	}
	for _, txt := range tt.Texts() {
		if txt == "待办清单 (- [ ])" {
			continue
		}
		if strings.Contains(txt, "#@ 1.") || strings.Contains(txt, "- [ ]") {
			t.Fatalf("raw markdown syntax leaked in Live Preview item %q:\n%v", txt, tt.Texts())
		}
	}

	// 9. Insert Cell Seeding calculator via Component Browser -> explicitly bind to Plate 1 + cell_seeded_wells (18 wells)
	//    -> type square_counts, dead_counts, dilution_factor via UI inputs.
	insertFromComponentBrowser("插入 细胞计数与接种")
	ldSeed, _ := a.docStore.Open(relPath)
	var seedID string
	for _, m := range ldSeed.Parsed.Modules {
		if m.Kind == "calculator" && fmt.Sprint(m.Data["mode"]) == "seeding" {
			seedID = m.ID
			break
		}
	}
	if seedID == "" {
		t.Fatalf("missing seeding calculator after browser insert")
	}
	// Explicitly select Plate 1 ("96 孔板布局 (21孔)") and ScopeCellSeededWells ("含细胞孔") inside Seeding card!
	clickBelowAnchor("细胞计数与接种", "96 孔板布局 (21孔)")
	clickBelowAnchor("细胞计数与接种", "含细胞孔")
	if !tt.HasText("99,000") || !tt.HasText("1.980 mL") {
		t.Fatalf("expected Plate 1 18-well pre-count seeding targets (99,000 cells / 1.980 mL), texts=%v", tt.Texts())
	}
	replaceInputText("如 75, 76, 74, 75", "75, 76, 74, 75", false)
	replaceInputText("留空为未测", "3, 2, 3, 2", false)
	// Locate the dilution factor input ("1") right next to "稀释倍数"
	if !scrollToTarget("稀释倍数") {
		t.Fatalf("稀释倍数 label not visible")
	}
	dilLblR, _ := tt.Find("稀释倍数")
	var dilBox ui.Rect
	for _, info := range tt.AccessAll() {
		if info.Offscreen || info.Role != ui.RoleTextField {
			continue
		}
		b := info.Bounds
		if b.X > dilLblR.X && b.Y >= dilLblR.Y-16 && b.Y <= dilLblR.Y+dilLblR.H+16 {
			dilBox = b
			break
		}
	}
	if dilBox.W <= 0 {
		t.Fatalf("failed to find dilution factor text field next to 稀释倍数")
	}
	replaceRectText("dilution_factor", dilBox, "2")
	if !tt.HasText("66.0 µL 细胞悬液") || !tt.HasText("1.914 mL 培养基") {
		t.Fatalf("expected UI-typed seeding calculation 66.0 uL stock + 1.914 mL media, texts=%v", tt.Texts())
	}

	// 10. Insert Step 2 + Checklist + Ratio Prep calculator -> bind explicitly to Plate 1 -> edit ratio 1:10 -> 1:50
	//     -> test switching container to Plate 2 (6 wells -> 13.2 uL) and back to Plate 1 (21 wells -> 46.2 uL).
	insertFromComponentBrowser("插入 实验步骤节")
	insertFromComponentBrowser("插入 操作检查清单")
	insertFromComponentBrowser("插入 比例工作液配制")
	ldRat, _ := a.docStore.Open(relPath)
	var ratioID string
	for _, m := range ldRat.Parsed.Modules {
		if m.Kind == "calculator" && fmt.Sprint(m.Data["mode"]) == "ratio_dilution" {
			ratioID = m.ID
			break
		}
	}
	if ratioID == "" {
		t.Fatalf("missing ratio_dilution calculator after browser insert")
	}
	clickBelowAnchor("工作液比例配制", "96 孔板布局 (21孔)")
	clickBelowAnchor("工作液比例配制", "全部占用孔")
	replaceInputText("50", "50", false)
	if !tt.HasText("46.2 µL") || !tt.HasText("2.264 mL") || !tt.HasText("2.310 mL") {
		t.Fatalf("expected 1:50 Plate 1 (21 wells) ratio outputs 46.2 uL / 2.264 mL / 2.310 mL, texts=%v", tt.Texts())
	}

	// Switch container picker to Plate 2 (6 wells) -> 660 uL total, 13.2 uL stock -> then switch back to Plate 1!
	clickBelowAnchor("工作液比例配制", "96 孔板布局 (6孔)")
	if !tt.HasText("13.2 µL") || !tt.HasText("660.0 µL") {
		t.Fatalf("expected Plate 2 (6 wells) ratio outputs 13.2 uL / 660.0 uL, texts=%v", tt.Texts())
	}
	clickBelowAnchor("工作液比例配制", "96 孔板布局 (21孔)")
	if !tt.HasText("46.2 µL") || !tt.HasText("2.310 mL") {
		t.Fatalf("expected restored Plate 1 ratio outputs 46.2 uL / 2.310 mL, texts=%v", tt.Texts())
	}

	// 11. Test block grip menu density switching (`micro` -> verify `# @density: micro` -> switch back to `medium`)
	clickUI("块操作菜单 · 工作液比例配制")
	clickUI("密度：Micro 行内")
	ldMicro, _ := a.docStore.Open(relPath)
	if !strings.Contains(ldMicro.Source, "# @density: micro") {
		t.Fatalf("expected persisted # @density: micro directive in source:\n%s", ldMicro.Source)
	}
	clickUI("块操作菜单 · 工作液比例配制")
	clickUI("密度：Medium 正文")

	// Export lower desktop & 402x874 mobile screenshots for mandatory visual inspection!
	if outDir := strings.TrimSpace(os.Getenv("ASTERLAB_EXPORT_W1_SHOTS")); outDir != "" {
		scrollToTarget("工作液比例配制")
		if f, err := os.Create(filepath.Join(outDir, "w1_step21_desktop_lower.png")); err == nil {
			_ = png.Encode(f, tt.Image())
			_ = f.Close()
		}

		ttMob := ui.NewTesterWith(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			sh.RenderSplitView()
		}, 402, 874, ui.TesterOptions{Dark: false})
		ttMob.Frame()
		if f, err := os.Create(filepath.Join(outDir, "w1_step21_mobile.png")); err == nil {
			_ = png.Encode(f, ttMob.Image())
			_ = f.Close()
		}
	}

	// 12. Real UI Undo & Redo via keyboard shortcut (after blurring active text input)
	clickUI("STEP 1")
	tm.keyPress(tt, ui.Cmd, ui.KeyZ, "ui-undo")
	ldUndo, _ := a.docStore.Open(relPath)
	if !strings.Contains(ldUndo.Source, "# @density: micro") {
		t.Fatalf("expected UI Undo to restore # @density: micro, got:\n%s", ldUndo.Source)
	}
	tm.keyPress(tt, ui.Cmd, ui.KeyY, "ui-redo")
	ldRedo, _ := a.docStore.Open(relPath)
	if strings.Contains(ldRedo.Source, "# @density: micro") {
		t.Fatalf("expected UI Redo to restore medium density, got:\n%s", ldRedo.Source)
	}

	// 13. Save workspace & reopen fresh App from disk -> verify full persistence & 0 Blocking diagnostics.
	a.saveVaultWorkspace()
	a2, _ := newWiredFSMTestApp(t, vaultRoot)
	ldReload, err := a2.docStore.Open(relPath)
	if err != nil {
		t.Fatalf("reload saved notebook: %v", err)
	}
	if strings.Contains(ldReload.Source, "kind: step") {
		t.Fatalf("canonical Markdown-first notebook must NOT emit step@1:\n%s", ldReload.Source)
	}
	for _, want := range []string{
		"pinned_wells:", "square_counts:", "mode: seeding", "mode: ratio_dilution",
		"plate_ref: " + plate1ID, "source_mode: bound",
	} {
		if !strings.Contains(ldReload.Source, want) {
			t.Fatalf("reloaded .asterml missing %q:\n%s", want, ldReload.Source)
		}
	}
	for _, d := range asterdoc.DiagnoseDocument(ldReload.Parsed, nil) {
		if d.Severity == asterdoc.SeverityBlocking {
			t.Fatalf("reloaded notebook has Blocking diagnostic: %+v", d)
		}
	}
	if assess := astercore.AssessDocument(ldReload.Parsed, nil); assess.Blocking != 0 {
		t.Fatalf("AssessDocument Blocking > 0: %+v", assess)
	}
	if dumpPath := strings.TrimSpace(os.Getenv("ASTERLAB_DUMP_W1_STEP21_ASTERML")); dumpPath != "" {
		if err := os.MkdirAll(filepath.Dir(dumpPath), 0o755); err == nil {
			_ = os.WriteFile(dumpPath, []byte(ldReload.Source), 0o644)
		}
	}
	t.Logf("[UI-ONLY TELEMETRY] %d UI actions recorded: %s", len(actions), strings.Join(actions, " -> "))
}
