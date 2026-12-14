package main

import (
	"encoding/json"
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
)

// TestWave1_Step3_FullRunLifecycleUIOnlyE2E enforces a strict 100% UI-only end-to-end
// Wave 1 Step 3 journey across Design -> explicit_wells -> Mobile/StatusBar checks ->
// ModeLab ScientificRun #1 (blocked pre-count guard -> live cell counts -> B4 outlier ->
// pause/resume guard -> complete) -> isolated Run #2 -> Design mutation -> fresh App reload ->
// ModeReview frozen Plan-vs-Actual delta verification.
func TestWave1_Step3_FullRunLifecycleUIOnlyE2E(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "Wave1Step3Vault")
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
	defer tm.flush("Wave1Step3RunLifecycleUIOnlyE2E")

	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 1360, 900, ui.TesterOptions{Dark: false})
	tt.Frame()

	scrollToTarget := func(target string) bool {
		t.Helper()
		if r, ok := tt.Find(target); ok && r.W > 0 && r.H > 0 && r.Y >= 40 && r.Y+r.H <= 850 {
			return true
		}
		pt := ui.Point{X: 680, Y: 450}
		for i := 0; i < 24; i++ {
			tt.Scroll(pt, 0, -240)
			tt.Frame()
			tm.scrolls++
			if r, ok := tt.Find(target); ok && r.W > 0 && r.H > 0 && r.Y >= 40 && r.Y+r.H <= 850 {
				return true
			}
		}
		for i := 0; i < 48; i++ {
			tt.Scroll(pt, 0, 240)
			tt.Frame()
			tm.scrolls++
			if r, ok := tt.Find(target); ok && r.W > 0 && r.H > 0 && r.Y >= 40 && r.Y+r.H <= 850 {
				return true
			}
		}
		return false
	}

	scrollToTop := func() {
		pt := ui.Point{X: 680, Y: 450}
		for i := 0; i < 28; i++ {
			tt.Scroll(pt, 0, 260)
			tt.Frame()
		}
	}

	clickUI := func(target string) {
		t.Helper()
		if !scrollToTarget(target) {
			t.Fatalf("UI target %q not visible after scroll; texts=%v", target, tt.Texts())
		}
		if err := tm.click(tt, target); err != nil {
			t.Fatalf("click %q failed: %v", target, err)
		}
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
	}

	replaceFieldByLabel := func(roleName, text string) {
		t.Helper()
		pt := ui.Point{X: 680, Y: 450}
		findField := func() (ui.Rect, bool) {
			for _, info := range tt.AccessAll() {
				if info.Offscreen || info.Role != ui.RoleTextField {
					continue
				}
				if info.Name == roleName && info.Bounds.W > 0 && info.Bounds.H > 0 && info.Bounds.Y >= 40 && info.Bounds.Y+info.Bounds.H <= 850 {
					return info.Bounds, true
				}
			}
			return ui.Rect{}, false
		}
		r, ok := findField()
		for i := 0; !ok && i < 24; i++ {
			tt.Scroll(pt, 0, -240)
			tt.Frame()
			r, ok = findField()
		}
		for i := 0; !ok && i < 48; i++ {
			tt.Scroll(pt, 0, 240)
			tt.Frame()
			r, ok = findField()
		}
		if !ok {
			t.Fatalf("text field %q not visible after scroll; texts=%v", roleName, tt.Texts())
		}
		tt.ClickAt(ui.Point{X: r.X + r.W*0.5, Y: r.Y + r.H*0.5})
		tt.Frame()
		tm.keyPress(tt, ui.Ctrl, ui.KeyA, "selectAll:"+roleName)
		tm.keyPress(tt, 0, ui.KeyBackspace, "clear:"+roleName)
		if text != "" {
			tm.typeText(tt, text)
		}
	}

	insertFromComponentBrowser := func(itemLabel string) {
		t.Helper()
		clickUI("组件图库浏览")
		clickUI(itemLabel)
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
		tt.Drag(ui.Point{X: rA.X + rA.W*0.5, Y: rA.Y + rA.H*0.5}, ui.Point{X: rB.X + rB.W*0.5, Y: rB.Y + rB.H*0.5})
		tt.Frame()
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
				if info.Name == targetLabel && info.Bounds.X >= anc.X-24 && info.Bounds.Y >= anc.Y-12 && info.Bounds.Y >= 40 && info.Bounds.Y+info.Bounds.H <= 850 {
					return info.Bounds, true
				}
			}
			return ui.Rect{}, false
		}
		r, ok := findBelow()
		for i := 0; !ok && i < 12; i++ {
			tt.Scroll(pt, 0, -180)
			tt.Frame()
			r, ok = findBelow()
		}
		if !ok {
			t.Fatalf("target %q not found below %q; texts=%v", targetLabel, anchorText, tt.Texts())
		}
		tt.ClickAt(ui.Point{X: r.X + r.W*0.5, Y: r.Y + r.H*0.5})
		tt.Frame()
	}

	// 1. Build Plate 1 + Groups + 5 Pinned Wells + Auto-fill (21 wells: 18 cell-seeded + 3 blank)
	insertFromComponentBrowser("插入 96 孔板设计")
	ld1, err := a.docStore.Open(relPath)
	if err != nil || len(ld1.Parsed.Modules) != 1 {
		t.Fatalf("expected 1 plate after browser insert, err=%v", err)
	}
	plate1ID := ld1.Parsed.Modules[0].ID
	if ld1.Parsed.Modules[0].Plate != nil && ld1.Parsed.Modules[0].Plate.Format != 96 {
		clickUI(fmt.Sprintf("%d 孔", ld1.Parsed.Modules[0].Plate.Format))
		clickUI("96 孔板")
	}

	insertFromComponentBrowser("插入 实验分组")
	wantedGroups := []struct{ name, role, n, rep string }{
		{"Control", "对照组", "2", "3"},
		{"Drug A", "", "2", "3"},
		{"Drug B", "", "2", "3"},
		{"Blank", "空白组", "1", "3"},
	}
	for i, gs := range wantedGroups {
		clickUI("+ 添加组")
		replaceInputText(fmt.Sprintf("组别 %d 名称", i+1), gs.name, true)
		if gs.role != "" {
			clickUI(fmt.Sprintf("组别 %d 角色", i+1))
			clickUI(gs.role)
		}
		replaceInputText(fmt.Sprintf("组别 %d n", i+1), gs.n, true)
		replaceInputText(fmt.Sprintf("组别 %d 复孔", i+1), gs.rep, true)
	}

	dragSelectWellsInPlateIdx(0, "B2", "B3")
	clickUI("分配分组：Control")
	dragSelectWellsInPlateIdx(0, "B2", "B3")
	clickUI("锁定/解锁")

	dragSelectWellsInPlateIdx(0, "H10", "H12")
	clickUI("分配分组：Blank")
	dragSelectWellsInPlateIdx(0, "H10", "H12")
	clickUI("锁定/解锁")

	clickUI("复用实验分组排布")
	if !scrollToTarget("确认应用") {
		t.Fatalf("expected LayoutDiffPreview confirm button")
	}
	clickUI("确认应用")

	// 2. Insert Plate 2 (6 wells), Step, Checklist, Pre-count Seeding calc (Plate 1, 含细胞孔 = 18 wells),
	//    and Ratio Prep calc (Plate 1, 1:50).
	insertFromComponentBrowser("插入 96 孔板设计")
	ldP2, _ := a.docStore.Open(relPath)
	var plate2ID string
	for _, m := range ldP2.Parsed.Modules {
		if m.Kind == "plate" && m.ID != plate1ID {
			plate2ID = m.ID
			break
		}
	}
	if p2Mod, _ := ldP2.Parsed.PlateByID(plate2ID); p2Mod != nil && p2Mod.Format != 96 {
		clickBelowAnchor(plate1ID, fmt.Sprintf("%d 孔", p2Mod.Format))
		clickUI("96 孔板")
	}
	dragSelectWellsInPlateIdx(1, "B2", "B7")
	clickUI("分配分组：Drug A")

	insertFromComponentBrowser("插入 实验步骤节")
	insertFromComponentBrowser("插入 操作检查清单")

	insertFromComponentBrowser("插入 细胞计数与接种")
	clickBelowAnchor("细胞计数与接种", "96 孔板布局 (21孔)")
	clickBelowAnchor("细胞计数与接种", "含细胞孔")
	if !tt.HasText("99,000") || !tt.HasText("1.980 mL") {
		t.Fatalf("expected Plate 1 18-well pre-count seeding target (99,000 / 1.980 mL), texts=%v", tt.Texts())
	}

	insertFromComponentBrowser("插入 实验步骤节")
	insertFromComponentBrowser("插入 操作检查清单")
	insertFromComponentBrowser("插入 比例工作液配制")
	clickBelowAnchor("工作液比例配制", "96 孔板布局 (21孔)")
	clickBelowAnchor("工作液比例配制", "全部占用孔")
	replaceInputText("50", "50", false)
	if !tt.HasText("46.2 µL") || !tt.HasText("2.310 mL") {
		t.Fatalf("expected 1:50 ratio outputs (46.2 uL / 2.310 mL), texts=%v", tt.Texts())
	}

	// 3. Verify UI editing + persistence + Undo/Redo for `explicit_wells` ("手动孔位" -> "B2,B3,B4")
	clickBelowAnchor("工作液比例配制", "手动孔位")
	replaceInputText("如 B2, B3, C4", "B2,B3,B4", false)
	if !tt.HasText("6.6 µL") || !tt.HasText("330.0 µL") {
		t.Fatalf("expected 3-well explicit outputs (6.6 uL / 330.0 uL) for 1:50, texts=%v", tt.Texts())
	}
	ldExp, _ := a.docStore.Open(relPath)
	if !strings.Contains(ldExp.Source, "explicit_wells:") || !strings.Contains(ldExp.Source, "B4") {
		t.Fatalf("expected explicit_wells persisted in .asterml:\n%s", ldExp.Source)
	}
	clickUI("STEP 1")
	tm.keyPress(tt, ui.Cmd, ui.KeyZ, "undo-explicit-wells")
	tm.keyPress(tt, ui.Cmd, ui.KeyY, "redo-explicit-wells")
	ldExpRedo, _ := a.docStore.Open(relPath)
	if !strings.Contains(ldExpRedo.Source, "explicit_wells:") {
		t.Fatalf("expected Redo to restore explicit_wells:\n%s", ldExpRedo.Source)
	}
	// Restore Ratio Prep scope to "全部占用孔" (21 wells) for Run #1.
	clickBelowAnchor("工作液比例配制", "全部占用孔")
	if !tt.HasText("46.2 µL") || !tt.HasText("2.310 mL") {
		t.Fatalf("expected restored 21-well ratio outputs, texts=%v", tt.Texts())
	}

	// 4. Verify desktop bottom status bar no longer shows "0 步骤 · 0 模块"
	tt.Frame()
	if sh.StatusMetaSignal().Peek() == "" || strings.HasPrefix(sh.StatusMetaSignal().Peek(), "0 步骤") {
		t.Fatalf("expected non-zero status bar step/module count, got %q", sh.StatusMetaSignal().Peek())
	}
	if !tt.HasText("2 步骤 · 5 模块") {
		t.Fatalf("expected desktop status bar text \"2 步骤 · 5 模块\", got %q / texts=%v", sh.StatusMetaSignal().Peek(), tt.Texts())
	}

	// 5. Mobile 402x874 check on a dedicated tester (so it never overwrites desktop sh.hostCtx)
	a.saveVaultWorkspace()
	aMob, shMob := newWiredFSMTestApp(t, vaultRoot)
	if tMob := shMob.ActiveTab(); tMob == nil || tMob.FilePath != relPath {
		aMob.openVaultFileInActivePane(relPath, "")
	}
	ttMob := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		shMob.RenderSplitView()
	}, 402, 874, ui.TesterOptions{Dark: false})
	ttMob.Frame()
	if !ttMob.HasText("96 孔板") || ttMob.HasText("96 孔...") {
		t.Fatalf("expected untruncated 96 孔板 header on mobile, texts=%v", ttMob.Texts())
	}
	if ttMob.HasText("已锁定 5 个孔位") {
		t.Fatalf("expected redundant mobile lock prompt omitted inside plate card, texts=%v", ttMob.Texts())
	}
	outShots := strings.TrimSpace(os.Getenv("ASTERLAB_EXPORT_W1_SHOTS"))
	saveShot := func(tester *ui.Tester, filename string) {
		if outShots == "" {
			return
		}
		_ = os.MkdirAll(outShots, 0o755)
		if f, err := os.Create(filepath.Join(outShots, filename)); err == nil {
			_ = png.Encode(f, tester.Image())
			_ = f.Close()
		}
	}
	saveShot(ttMob, "w1_step3_mobile_fixed.png")

	// 6. Switch to Lab Mode ("实验") & Start Run #1 (pre-count Seeding must allow Run creation!)
	scrollToTop()
	clickUI("实验")
	clickUI("启动新 Run")
	if !tt.HasText("Run #1") || !tt.HasText("快照锁定") {
		t.Fatalf("expected active Run #1 header and frozen snapshot badge, texts=%v", tt.Texts())
	}

	// 7. Blocked Seeding op MUST reject completion before bench cell count entry
	clickUI("完成当前操作")
	if !tt.HasText("当前操作前置条件未满足：待录入实测细胞计数后可执行") {
		t.Fatalf("expected blocked seeding rejection before count entry, texts=%v", tt.Texts())
	}

	// 8. Record Run #1 cell count purely via UI inputs (75,76,74,75 / 3,2,3,2 / dil 2)
	replaceFieldByLabel("4 大格活细胞数", "75,76,74,75")
	replaceFieldByLabel("4 大格死细胞数", "3,2,3,2")
	replaceFieldByLabel("稀释倍数", "2")
	clickUI("录入并计算")
	if !tt.HasText("1.50×10⁶ cells/mL") || !tt.HasText("66.0 µL") || !tt.HasText("1.914 mL") || !tt.HasText("1.980 mL") || !tt.HasText("目标 18 孔") {
		t.Fatalf("expected deterministic Run #1 seeding calculations, texts=%v", tt.Texts())
	}

	// 9. Mark Run-level outlier well B4 + enter actual volume 1950 uL + deviation note -> Complete op
	replaceFieldByLabel("异常孔位", "B4")
	replaceFieldByLabel("异常原因", "气泡污染")
	clickUI("标记异常孔")
	if !tt.HasText("异常孔 B4") {
		t.Fatalf("expected Run-local B4 outlier recorded in UI, texts=%v", tt.Texts())
	}
	replaceFieldByLabel("实测用量 (µL)", "1950")
	replaceFieldByLabel("执行备注或偏离说明", "B4 孔发现气泡，实际配制 1950 uL")
	clickUI("完成当前操作")
	if !tt.HasText("✓ 细胞计数与接种 (18 孔)") {
		t.Fatalf("expected Seeding operation completed in Run #1, texts=%v", tt.Texts())
	}

	// 10. Export w1_step3_run_active.png on desktop Run #1 console (showing completed seeding metrics + plate + B4 outlier)
	clickUI("✓ 细胞计数与接种 (18 孔)")
	scrollToTop()
	saveShot(tt, "w1_step3_run_active.png")

	// 11. Pause Run -> verify blocked op completion -> Resume -> verify Ratio Prep (1:50, 46.2 uL, 2.310 mL) -> Complete op & Complete Run
	clickUI("暂停 Run")
	if !tt.HasText("Run 已暂停") {
		t.Fatalf("expected paused Run banner, texts=%v", tt.Texts())
	}
	clickUI("○ 工作液比例配制 (21 孔)")
	clickUI("完成当前操作")
	if !tt.HasText("当前 Run 状态为 paused，仅进行中状态可完成操作") {
		t.Fatalf("expected paused Run to reject operation completion, texts=%v", tt.Texts())
	}
	clickUI("恢复 Run")
	if !tt.HasText("46.2 µL") || !tt.HasText("2.310 mL") {
		t.Fatalf("expected frozen 1:50 Ratio Prep readout (46.2 uL / 2.310 mL), texts=%v", tt.Texts())
	}
	clickUI("完成当前操作")
	clickUI("完成 Run")

	// 12. Start isolated Run #2 with different counts (40,40,40,40 / dil 2 -> 0.80×10^6, 123.8 uL)
	scrollToTop()
	clickUI("启动新 Run")
	if !tt.HasText("Run #2") {
		t.Fatalf("expected Run #2 created, texts=%v", tt.Texts())
	}
	replaceFieldByLabel("4 大格活细胞数", "40,40,40,40")
	replaceFieldByLabel("稀释倍数", "2")
	clickUI("录入并计算")
	if !tt.HasText("0.80×10⁶ cells/mL") || !tt.HasText("123.8 µL") {
		t.Fatalf("expected Run #2 seeding outputs (0.80e6 / 123.8 uL), texts=%v", tt.Texts())
	}

	// Verify Design invariance & Run #1 vs Run #2 isolation on disk
	ldAfterRuns, err := a.docStore.Open(relPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ldAfterRuns.Source, "square_counts: []") || strings.Contains(ldAfterRuns.Source, "excluded_wells:") || strings.Contains(ldAfterRuns.Source, "气泡污染") {
		t.Fatalf("Run execution must NOT mutate source Design .asterml:\n%s", ldAfterRuns.Source)
	}
	allRuns, err := a.vault.ListRunsForDesign(relPath)
	if err != nil || len(allRuns) != 2 {
		t.Fatalf("expected 2 persisted Runs, got %d err=%v", len(allRuns), err)
	}
	var run1, run2 *asterdoc.ScientificRun
	for _, r := range allRuns {
		switch r.RunNumber {
		case 1:
			run1 = r
		case 2:
			run2 = r
		}
	}
	if run1 == nil || run2 == nil {
		t.Fatalf("expected both Run #1 and Run #2, got %+v", allRuns)
	}
	if len(run1.ExcludedWellsByPlate[plate1ID]) != 1 || run1.ExcludedWellsByPlate[plate1ID][0] != "B4" {
		t.Fatalf("Run #1 lost B4 outlier: %+v", run1.ExcludedWellsByPlate)
	}
	if len(run2.ExcludedWellsByPlate[plate1ID]) != 0 {
		t.Fatalf("Run #2 leaked outlier from Run #1: %+v", run2.ExcludedWellsByPlate)
	}
	if run1.Operations[0].SeedingDerived == nil || math.Abs(*run1.Operations[0].SeedingDerived.StockSuspensionUL-66.0) > 0.05 {
		t.Fatalf("Run #1 seeding altered: %+v", run1.Operations[0].SeedingDerived)
	}
	if run2.Operations[0].SeedingDerived == nil || math.Abs(*run2.Operations[0].SeedingDerived.StockSuspensionUL-123.75) > 0.1 {
		t.Fatalf("Run #2 seeding wrong: %+v", run2.Operations[0].SeedingDerived)
	}

	// 13. Return to Edit Mode, mutate Design Ratio Prep 1:50 -> 1:100, reopen fresh App, check Review of Run #1!
	scrollToTop()
	clickUI("编辑")
	if !scrollToTarget("稀释比例 1 :") {
		t.Fatalf("稀释比例 1 : label not visible in Edit mode; texts=%v", tt.Texts())
	}
	ratLblR, _ := tt.Find("稀释比例 1 :")
	var ratBox ui.Rect
	for _, info := range tt.AccessAll() {
		if info.Offscreen || info.Role != ui.RoleTextField {
			continue
		}
		b := info.Bounds
		if b.X >= ratLblR.X+ratLblR.W-4 && b.Y >= ratLblR.Y-16 && b.Y <= ratLblR.Y+ratLblR.H+16 {
			ratBox = b
			break
		}
	}
	if ratBox.W <= 0 {
		t.Fatalf("failed to find ratio denom text field next to 稀释比例 1 :")
	}
	tt.ClickAt(ui.Point{X: ratBox.X + ratBox.W*0.5, Y: ratBox.Y + ratBox.H*0.5})
	tt.Frame()
	tm.keyPress(tt, ui.Ctrl, ui.KeyA, "selectAll:ratio")
	tm.keyPress(tt, 0, ui.KeyBackspace, "clear:ratio")
	tm.typeText(tt, "100")
	if !tt.HasText("23.1 µL") {
		t.Fatalf("expected updated Design 1:100 ratio output (23.1 uL), texts=%v", tt.Texts())
	}
	a.saveVaultWorkspace()

	// Fresh App & Tester from disk
	aFresh, shFresh := newWiredFSMTestApp(t, vaultRoot)
	tabFresh := shFresh.ActiveTab()
	if tabFresh == nil || tabFresh.FilePath != relPath {
		aFresh.openVaultFileInActivePane(relPath, "")
	}
	ttFresh := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		shFresh.RenderSplitView()
	}, 1360, 900, ui.TesterOptions{Dark: false})
	ttFresh.Frame()

	if err := tm.click(ttFresh, "回顾"); err != nil {
		t.Fatalf("click 回顾 on fresh app: %v", err)
	}
	if err := tm.click(ttFresh, "Run #1"); err != nil {
		t.Fatalf("select Run #1 on Review: %v", err)
	}
	for _, want := range []string{
		"设计已更新，历史 Run 保持冻结快照不变",
		"1:50 · 46.2 µL + 2.264 mL = 2.310 mL",
		"悬液 66.0 µL + 培养基 1.914 mL = 1.980 mL",
		"-30.0 µL",
		"异常孔：B4",
	} {
		if !ttFresh.HasText(want) {
			t.Fatalf("Review missing frozen Run #1 detail %q; texts=%v", want, ttFresh.Texts())
		}
	}
	if ttFresh.HasText("原计划快照缺失") {
		t.Fatalf("Review should NOT show legacy PlanSnapshotMissing when Runs exist; texts=%v", ttFresh.Texts())
	}

	// 14. Export w1_step3_review.png and dump design & run JSON artifacts if requested
	saveShot(ttFresh, "w1_step3_review.png")
	if dumpDir := strings.TrimSpace(os.Getenv("ASTERLAB_DUMP_W1_STEP3_DIR")); dumpDir != "" {
		_ = os.MkdirAll(dumpDir, 0o755)
		if ldFinal, err := aFresh.docStore.Open(relPath); err == nil {
			_ = os.WriteFile(filepath.Join(dumpDir, "w1_step3_design.asterml"), []byte(ldFinal.Source), 0o644)
		}
		if b1, err := json.MarshalIndent(run1, "", "  "); err == nil {
			_ = os.WriteFile(filepath.Join(dumpDir, "w1_step3_run1.json"), b1, 0o644)
		}
		if b2, err := json.MarshalIndent(run2, "", "  "); err == nil {
			_ = os.WriteFile(filepath.Join(dumpDir, "w1_step3_run2.json"), b2, 0o644)
		}
	}
	_ = shell.ModeReview
}
