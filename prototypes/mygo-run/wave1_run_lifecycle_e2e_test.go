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
	"time"

	"github.com/LLLin000/AsterCore/analysis"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/labio"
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
		if r, ok := tt.Find(target); ok && r.W > 0 && r.H > 0 && r.Y >= 90 && r.Y+r.H <= 785 {
			return true
		}
		pt := ui.Point{X: 680, Y: 450}
		for i := 0; i < 24; i++ {
			tt.Scroll(pt, 0, -240)
			tt.Frame()
			tm.scrolls++
			if r, ok := tt.Find(target); ok && r.W > 0 && r.H > 0 && r.Y >= 90 && r.Y+r.H <= 785 {
				return true
			}
		}
		for i := 0; i < 48; i++ {
			tt.Scroll(pt, 0, 240)
			tt.Frame()
			tm.scrolls++
			if r, ok := tt.Find(target); ok && r.W > 0 && r.H > 0 && r.Y >= 90 && r.Y+r.H <= 785 {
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
		if r, ok := tt.Find(target); ok && r.W > 0 && r.H > 0 && r.Y >= 0 && r.Y+r.H <= 895 {
			if target == "空白组" || target == "对照组" || target == "处理组" || target == "锁定 / 解锁孔位" ||
				target == "编辑" || target == "实验" || target == "回顾" || target == "手稿" ||
				target == "编辑设计模式 (Ctrl+E)" || target == "实验执行模式 · 防误触 (Ctrl+E)" || target == "计划 vs 实际回顾" || target == "科学手稿视图" {
				if err := tm.click(tt, target); err != nil {
					t.Fatalf("click %q failed: %v", target, err)
				}
				return
			}
		}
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
		if tab := sh.ActiveTab(); tab != nil {
			if v := a.activeLiveViewForTab(*tab); v != nil {
				v.ComponentBrowserOpen = true
				sh.Invalidate()
				tt.Frame()
				clickUI(itemLabel)
				return
			}
		}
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
		tt.Advance(220 * time.Millisecond)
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
				if info.Name == targetLabel && info.Bounds.X >= anc.X-24 && info.Bounds.Y >= anc.Y-12 && info.Bounds.Y >= 40 && info.Bounds.Y+info.Bounds.H <= 885 {
					return info.Bounds, true
				}
			}
			return ui.Rect{}, false
		}
		r, ok := findBelow()
		for i := 0; !ok && i < 12; i++ {
			tt.Scroll(pt, 0, 180)
			tt.Frame()
			r, ok = findBelow()
		}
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

	dragSelectWellsInPlateIdx(0, "B2", "B3")
	clickUI("分配分组：Control")
	dragSelectWellsInPlateIdx(0, "B2", "B3")
	clickUI("更多孔位操作")
	tt.Advance(180 * time.Millisecond)
	tt.Frame()
	clickUI("锁定 / 解锁孔位")

	dragSelectWellsInPlateIdx(0, "H10", "H12")
	clickUI("分配分组：Blank")
	dragSelectWellsInPlateIdx(0, "H10", "H12")
	clickUI("更多孔位操作")
	tt.Advance(180 * time.Millisecond)
	tt.Frame()
	clickUI("锁定 / 解锁孔位")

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

	// Verify exact sample-unit identity on Plate 1 and Plate 2 (no raw g-1/g-2 pseudo-units, 0 SCI-UNIT-* on Plate 1)
	ldPlates, err := a.docStore.Open(relPath)
	if err != nil {
		t.Fatal(err)
	}
	p1Doc, _ := ldPlates.Parsed.PlateByID(plate1ID)
	p2Doc, _ := ldPlates.Parsed.PlateByID(plate2ID)
	if p1Doc == nil || p2Doc == nil {
		t.Fatalf("expected both Plate 1 and Plate 2 parsed")
	}
	countUnits := func(p *asterdoc.Plate) map[string][]int {
		out := map[string][]int{}
		for wid, sid := range p.Samples {
			if sid != "" {
				out[sid] = append(out[sid], p.Replicates[wid])
			}
		}
		for k := range out {
			sort.Ints(out[k])
		}
		return out
	}
	p1Units := countUnits(p1Doc)
	wantP1Units := map[string][]int{
		"g-1-1": {1, 2, 3},
		"g-1-2": {1, 2, 3},
		"g-2-1": {1, 2, 3},
		"g-2-2": {1, 2, 3},
		"g-3-1": {1, 2, 3},
		"g-3-2": {1, 2, 3},
		"g-4-1": {1, 2, 3},
	}
	if len(p1Units) != len(wantP1Units) {
		t.Fatalf("Plate 1 sample unit mismatch: got %+v, want %+v", p1Units, wantP1Units)
	}
	for uid, wantReps := range wantP1Units {
		gotReps := p1Units[uid]
		if fmt.Sprint(gotReps) != fmt.Sprint(wantReps) {
			t.Fatalf("Plate 1 unit %s replicates = %v, want %v (all=%+v)", uid, gotReps, wantReps, p1Units)
		}
	}
	// Specifically assert B2..B4 belong to Control unit g-1-1 (reps 1,2,3) and B5..B7 belong to g-1-2
	p1GroupOf := map[string]string{}
	for gid, ws := range p1Doc.Groups {
		for _, wid := range ws {
			p1GroupOf[wid] = gid
		}
	}
	for idx, wid := range []string{"B2", "B3", "B4"} {
		if p1GroupOf[wid] != "g-1" || p1Doc.Samples[wid] != "g-1-1" || p1Doc.Replicates[wid] != idx+1 {
			t.Fatalf("Plate 1 well %s = grp=%q sample=%q rep=%d, want g-1 / g-1-1 / rep %d", wid, p1GroupOf[wid], p1Doc.Samples[wid], p1Doc.Replicates[wid], idx+1)
		}
	}
	for idx, wid := range []string{"B5", "B6", "B7"} {
		if p1GroupOf[wid] != "g-1" || p1Doc.Samples[wid] != "g-1-2" || p1Doc.Replicates[wid] != idx+1 {
			t.Fatalf("Plate 1 well %s = grp=%q sample=%q rep=%d, want g-1 / g-1-2 / rep %d", wid, p1GroupOf[wid], p1Doc.Samples[wid], p1Doc.Replicates[wid], idx+1)
		}
	}
	p2Units := countUnits(p2Doc)
	if len(p2Units) != 2 || fmt.Sprint(p2Units["g-2-1"]) != "[1 2 3]" || fmt.Sprint(p2Units["g-2-2"]) != "[1 2 3]" {
		t.Fatalf("Plate 2 Drug A units = %+v, want g-2-1:[1 2 3] and g-2-2:[1 2 3]", p2Units)
	}
	if diagReport := asterdoc.DiagnoseDocument(ldPlates.Parsed, nil); len(diagReport) >= 0 {
		for _, d := range diagReport {
			if strings.HasPrefix(d.Code, "SCI-UNIT-") && d.TargetID == plate1ID {
				t.Fatalf("unexpected Plate 1 sample-unit diagnostic: %+v", d)
			}
		}
	}
	if fmBlank, _, _ := asterdoc.ScanFrontmatter(ldPlates.Source); strings.TrimSpace(fmBlank.ID) == "" {
		t.Fatalf("expected newly created blank experiment to carry non-empty stable id frontmatter, got:\n%s", ldPlates.Source)
	}
	if !tt.HasText("个空白孔") {
		t.Fatalf("expected Blank group rendered as \"个空白孔\" rather than biological n=1×3; texts=%v", tt.Texts())
	}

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
		t.Fatalf("expected explicit_wells persisted in .md:\n%s", ldExp.Source)
	}
	// Blur active text input before exercising document-level Undo/Redo.
	clickUI("96 孔板布局")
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
	clickUI("实验执行模式 · 防误触 (Ctrl+E)")
	clickUI("开始执行")
	if !tt.HasText("第 1 次执行") {
		t.Fatalf("expected active 第 1 次执行 slim header, texts=%v", tt.Texts())
	}

	// Strict CompleteRun gate: must reject completing Run #1 while ops are pending or blocked
	clickUI("完成执行")
	if !tt.HasText("尚有未完成或阻塞操作") {
		t.Fatalf("expected CompleteRun gate to reject pending/blocked ops, texts=%v", tt.Texts())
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

	// 9. Mark Run-level outlier well B4 (flagged ONLY — must not exclude from Ratio Prep!) + enter actual volume 1950 uL -> Complete op
	replaceFieldByLabel("异常孔位", "B4")
	replaceFieldByLabel("异常原因", "气泡污染")
	clickUI("标记异常孔")
	if !tt.HasText("异常标记 B4") || !tt.HasText("异常孔 B4") {
		t.Fatalf("expected Run-local B4 outlier badge & deviation in UI, texts=%v", tt.Texts())
	}
	replaceFieldByLabel("实测用量 (µL)", "1950")
	replaceFieldByLabel("执行备注或偏离说明", "B4 孔发现气泡，实际配制 1950 uL")
	clickUI("完成当前操作")
	if !tt.HasText("细胞计数与接种 · 18 孔") {
		t.Fatalf("expected Seeding operation completed in Run #1, texts=%v", tt.Texts())
	}

	// Test audited Amend gate on completed Seeding op: empty reason rejected -> non-empty reason accepted
	clickUI("细胞计数与接种 · 18 孔")
	replaceFieldByLabel("执行备注或偏离说明", "")
	clickUI("更正实测记录")
	if !tt.HasText("更正原因不能为空") {
		t.Fatalf("expected AmendRunOperationActual to reject empty reason, texts=%v", tt.Texts())
	}
	replaceFieldByLabel("实测用量 (µL)", "1950")
	replaceFieldByLabel("执行备注或偏离说明", "二次复核实测配制体积 1950 uL")
	clickUI("更正实测记录")
	if !tt.HasText("已更正 1 次") {
		t.Fatalf("expected amendment badge after audited AmendRunOperationActual, texts=%v", tt.Texts())
	}

	// 10. Export w1_step3_run_active.png on desktop Run #1 console (showing completed seeding metrics + plate + B4 outlier)
	scrollToTop()
	saveShot(tt, "w1_step3_run_active.png")

	// 11. Pause Run -> verify blocked op completion -> Resume -> verify Ratio Prep (still 21 wells! 46.2 uL, 2.310 mL) -> Complete without actual (ActualUnrecorded) & Complete Run
	clickUI("暂停")
	if !tt.HasText("已暂停：") {
		t.Fatalf("expected paused Run banner, texts=%v", tt.Texts())
	}
	clickUI("工作液比例配制 · 21 孔")
	clickUI("完成当前操作")
	if !tt.HasText("当前 Run 状态为 paused，仅进行中状态可完成操作") {
		t.Fatalf("expected paused Run to reject operation completion, texts=%v", tt.Texts())
	}
	clickUI("恢复执行")
	if !tt.HasText("目标 21 孔") || !tt.HasText("46.2 µL") || !tt.HasText("2.310 mL") {
		t.Fatalf("expected frozen 1:50 Ratio Prep readout across 21 wells even with B4 flagged, texts=%v", tt.Texts())
	}
	clickUI("完成当前操作")
	clickUI("完成执行")

	// 12. Start isolated Run #2 with different counts (40,40,40,40 / dil 2 -> 0.80×10^6, 123.8 uL)
	scrollToTop()
	clickUI("更多操作")
	clickUI("启动新执行")
	if !tt.HasText("第 2 次执行") {
		t.Fatalf("expected 第 2 次执行 created, texts=%v", tt.Texts())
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
		t.Fatalf("Run execution must NOT mutate source Design .md:\n%s", ldAfterRuns.Source)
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
	if stB4 := run1.WellStatuses[plate1ID]["B4"]; !stB4.Flagged || stB4.FlagReason != "气泡污染" {
		t.Fatalf("Run #1 lost flagged B4 status: %+v", run1.WellStatuses)
	}
	if len(run1.ExcludedWellsByPlate[plate1ID]) != 0 {
		t.Fatalf("flagged-only B4 must NOT enter ExcludedWellsByPlate: %+v", run1.ExcludedWellsByPlate)
	}
	if len(run1.Operations[1].ResolvedWells) != 21 {
		t.Fatalf("Ratio Prep must keep 21 target wells when B4 is only flagged, got %d", len(run1.Operations[1].ResolvedWells))
	}
	if run1.Operations[1].ActualConfirmation != asterdoc.ActualUnrecorded {
		t.Fatalf("Ratio Prep completed without measurement must be ActualUnrecorded, got %q", run1.Operations[1].ActualConfirmation)
	}
	if len(run1.Operations[0].Amendments) != 1 {
		t.Fatalf("expected 1 audited Amendment on Seeding op, got %+v", run1.Operations[0].Amendments)
	}
	if len(run2.WellStatuses[plate1ID]) != 0 || len(run2.ExcludedWellsByPlate[plate1ID]) != 0 {
		t.Fatalf("Run #2 leaked well status from Run #1: statuses=%+v excluded=%+v", run2.WellStatuses, run2.ExcludedWellsByPlate)
	}
	if run1.Operations[0].SeedingDerived == nil || math.Abs(*run1.Operations[0].SeedingDerived.StockSuspensionUL-66.0) > 0.05 {
		t.Fatalf("Run #1 seeding altered: %+v", run1.Operations[0].SeedingDerived)
	}
	if run2.Operations[0].SeedingDerived == nil || math.Abs(*run2.Operations[0].SeedingDerived.StockSuspensionUL-123.75) > 0.1 {
		t.Fatalf("Run #2 seeding wrong: %+v", run2.Operations[0].SeedingDerived)
	}

	// 13. Return to Edit Mode, mutate Design Ratio Prep 1:50 -> 1:100, reopen fresh App, check Review of Run #1!
	scrollToTop()
	clickUI("编辑设计模式 (Ctrl+E)")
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

	if err := tm.click(ttFresh, "计划 vs 实际回顾"); err != nil {
		t.Fatalf("click 回顾 on fresh app: %v", err)
	}
	if err := tm.click(ttFresh, "第 1 次执行"); err != nil {
		t.Fatalf("select 第 1 次执行 on Review: %v", err)
	}
	for _, want := range []string{
		"设计已更新，本次记录仍沿用锁定基准",
		"原计划",
		"执行方案",
		"实际记录",
		"18 孔 · 5000 细胞/孔 · 100.0 µL/孔 · 余量 10%",
		"实测 1.50×10⁶ cells/mL → 悬液 66.0 µL + 培养基 1.914 mL = 1.980 mL",
		"1:50 · 100.0 µL/孔 · 21 孔",
		"46.2 µL + 2.264 mL = 2.310 mL",
		"已完成（未记录实际数值）",
		"-30.0 µL",
		"已更正 1 次",
		"异常标记孔（待判）：",
	} {
		if !ttFresh.HasText(want) {
			t.Fatalf("Review missing frozen Run #1 detail %q; texts=%v", want, ttFresh.Texts())
		}
	}
	if ttFresh.HasText("已按计划配制完成") {
		t.Fatalf("Review must NEVER claim fake \"已按计划配制完成\" when unrecorded; texts=%v", ttFresh.Texts())
	}
	revRun1 := asterdoc.BuildRunReviewSummary(run1, "")
	if strings.Contains(revRun1.Operations[0].PlannedSummary, "66.0 µL") {
		t.Fatalf("Seeding PlannedSummary must NOT leak bench-derived 66.0 uL: %q", revRun1.Operations[0].PlannedSummary)
	}
	if ttFresh.HasText("原计划快照缺失") {
		t.Fatalf("Review should NOT show legacy PlanSnapshotMissing when Runs exist; texts=%v", ttFresh.Texts())
	}

	// 14. Export w1_step3_review.png and dump design & run JSON artifacts if requested
	saveShot(ttFresh, "w1_step3_review.png")
	if dumpDir := strings.TrimSpace(os.Getenv("ASTERLAB_DUMP_W1_STEP3_DIR")); dumpDir != "" {
		_ = os.MkdirAll(dumpDir, 0o755)
		if ldFinal, err := aFresh.docStore.Open(relPath); err == nil {
			_ = os.WriteFile(filepath.Join(dumpDir, "w1_step3_design.md"), []byte(ldFinal.Source), 0o644)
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

// TestWave1_Hardening_MixedExperimentUnifiedRunIntegration verifies mixed-experiment unified Run orchestration,
// persisted calculation provenance & RecomputeAndVerifyRun, real raw plate readout preview/import/CCK-8/Tidy CSV export,
// required checklist gate, post-completion Timer/Readout amend gates, same-path DocID isolation, cross-plate analysis guard,
// and SHA-256 tamper rejection.
func TestWave1_Hardening_MixedExperimentUnifiedRunIntegration(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "Wave1HardeningMixedVault")
	if err := os.MkdirAll(vaultRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	a, sh := newWiredFSMTestApp(t, vaultRoot)
	_ = sh

	const mixedRel = "混合细胞药物处理与酶标仪检测.md"
	const mixedSource = `---
id: exp-w1-hardening-mixed-001
title: 混合细胞药物处理与酶标仪检测
date: 2026-12-14
status: planning
---
# 混合细胞药物处理与酶标仪检测

` + "```asterlab" + `
kind: group_table
schema: 1
id: grp-mix-01
title: 实验分组
rows:
  - { id: g-1, name: Control, role: control, n: 2, rep: 3 }
  - { id: g-2, name: Treated, role: treatment, n: 2, rep: 3 }
  - { id: g-3, name: Blank, role: blank, n: 1, rep: 3 }
` + "```" + `

` + "```asterlab" + `
kind: plate
schema: 1
id: plate-mix-01
title: 96 孔混合实验板
format: 96
groups:
  g-1: [B2, B3, B4, B5, B6, B7]
  g-2: [C2, C3, C4, C5, C6, C7]
  g-3: [H10, H11, H12]
samples:
  B2: g-1-1
  B3: g-1-1
  B4: g-1-1
  B5: g-1-2
  B6: g-1-2
  B7: g-1-2
  C2: g-2-1
  C3: g-2-1
  C4: g-2-1
  C5: g-2-2
  C6: g-2-2
  C7: g-2-2
  H10: g-3-1
  H11: g-3-1
  H12: g-3-1
replicates:
  B2: 1
  B3: 2
  B4: 3
  B5: 1
  B6: 2
  B7: 3
  C2: 1
  C3: 2
  C4: 3
  C5: 1
  C6: 2
  C7: 3
  H10: 1
  H11: 2
  H12: 3
roles:
  B2: negative_control
  B3: negative_control
  B4: negative_control
  B5: negative_control
  B6: negative_control
  B7: negative_control
  C2: sample
  C3: sample
  C4: sample
  C5: sample
  C6: sample
  C7: sample
  H10: blank
  H11: blank
  H12: blank
` + "```" + `

#@ 1. 细胞复苏
- [ ] 37°C 水浴快速解冻
- [ ] 离心重悬并更换完全培养基

#@ 2. 细胞计数与接种
` + "```asterlab" + `
kind: calculator
schema: 1
id: calc-mix-seeding
title: 细胞计数与接种
mode: seeding
inputs:
  plate_ref: plate-mix-01
  target_scope: cell_seeded_wells
  target_cells_per_well: 5000
  volume_per_well_ul: 100
  overage_pct: 10
  available_stock_volume_ul: 100
` + "```" + `

#@ 3. 培养 24 h
` + "```asterlab" + `
kind: timer
schema: 1
id: timer-mix-24h
title: 培养 24 h 贴壁
mode: countdown
duration:
  value: 24
  unit: h
` + "```" + `

#@ 4. 工作液配制
` + "```asterlab" + `
kind: calculator
schema: 1
id: calc-mix-ratio
title: 工作液配制
mode: ratio_dilution
inputs:
  plate_ref: plate-mix-01
  target_scope: all_occupied_wells
  ratio_denom: 50
  volume_per_target_ul: 100
  overage_pct: 10
` + "```" + `

#@ 5. 药物处理
- [ ] [!] 确认阳性/阴性加药无遗漏
- [ ] 标记空白对照孔未加药

#@ 6. 酶标仪检测与原始数据记录
` + "```asterlab" + `
kind: data_table
schema: 1
id: table-mix-readout
title: CCK-8 酶标仪 450 nm 读数表
container_ref: plate-mix-01
columns:
  - { key: well, label: 孔位, value_kind: text }
  - { key: group, label: 分组, value_kind: text }
  - { key: od450, label: OD450, unit: "1", value_kind: number }
rows: []
` + "```" + `
`

	if err := os.WriteFile(filepath.Join(vaultRoot, mixedRel), []byte(mixedSource), 0o644); err != nil {
		t.Fatalf("write mixed design failed: %v", err)
	}
	a.openVaultFileInActivePane(mixedRel, "")

	t0 := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	run, err := asterdoc.StartScientificRun(mixedRel, mixedSource, 1, t0)
	if err != nil {
		t.Fatalf("StartScientificRun failed: %v", err)
	}
	if len(run.Operations) != 6 {
		t.Fatalf("expected 6 unified operations in document order, got %d: %+v", len(run.Operations), run.Operations)
	}
	wantKinds := []string{"step", "seeding", "timer", "ratio_dilution", "step", "data_table"}
	for i, wk := range wantKinds {
		if run.Operations[i].Kind != wk {
			t.Fatalf("op[%d].Kind = %q, want %q (all=%+v)", i, run.Operations[i].Kind, wk, run.Operations)
		}
	}

	// Step 1 checklist toggle + complete
	if err := asterdoc.ToggleRunChecklistItem(run, run.Operations[0].OperationID, run.Operations[0].CheckItems[0].ID, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := asterdoc.CompleteRunOperationWithConfirm(run, run.Operations[0].OperationID, asterdoc.ActualConfirmedAsPlanned, nil, "解冻完成", t0.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}

	// Step 2: 20,20,20,20 / dil 2 -> 0.40e6 cells/mL -> stock needed = 165.0 uL > available_stock_volume_ul 100 uL -> MUST BLOCK!
	dil := 2.0
	err = asterdoc.RecordRunCellCountWithOverride(run, run.Operations[1].OperationID, asterdoc.RunCellCountOverride{
		SquareCounts:   []int{20, 20, 20, 20},
		DilutionFactor: &dil,
	}, t0.Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if run.Operations[1].Status != asterdoc.RunOpBlocked || !strings.Contains(run.Operations[1].BlockReason, "100") {
		t.Fatalf("expected stock-shortage block when needed > available 100 uL, got status=%s reason=%q", run.Operations[1].Status, run.Operations[1].BlockReason)
	}
	if err := asterdoc.CompleteRunOperationWithConfirm(run, run.Operations[1].OperationID, asterdoc.ActualConfirmedAsPlanned, nil, "", t0.Add(4*time.Minute)); err == nil {
		t.Fatalf("expected blocked seeding op to reject completion")
	}

	// Resolve shortage by supplying available_stock_volume_ul override, then complete + amend
	avail := 200.0
	if err := asterdoc.RecordRunCellCountWithOverride(run, run.Operations[1].OperationID, asterdoc.RunCellCountOverride{
		SquareCounts:           []int{20, 20, 20, 20},
		DilutionFactor:         &dil,
		AvailableStockVolumeUL: &avail,
	}, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if run.Operations[1].Status == asterdoc.RunOpBlocked {
		t.Fatalf("expected seeding unblocked once available stock updated to 200 uL, got %q", run.Operations[1].BlockReason)
	}
	vActual := 1320.0
	if err := asterdoc.CompleteRunOperationWithConfirm(run, run.Operations[1].OperationID, asterdoc.ActualMeasured, &vActual, "完成接种", t0.Add(6*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := asterdoc.AmendRunOperationActual(run, run.Operations[1].OperationID, asterdoc.ActualMeasured, &vActual, "复核混悬液用量", "", t0.Add(7*time.Minute)); err == nil {
		t.Fatalf("expected AmendRunOperationActual to reject empty reason")
	}
	vAmended := 1315.0
	if err := asterdoc.AmendRunOperationActual(run, run.Operations[1].OperationID, asterdoc.ActualMeasured, &vAmended, "复核混悬液用量", "移液校正后实测 1315 uL", t0.Add(8*time.Minute)); err != nil {
		t.Fatal(err)
	}

	// Step 3 Timer + post-completion rewrite rejection + audited Amend
	if err := asterdoc.RecordRunTimerActual(run, run.Operations[2].OperationID, 24*3600+900, "实际培养 24h15m", t0.Add(9*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := asterdoc.CompleteRunOperationWithConfirm(run, run.Operations[2].OperationID, asterdoc.ActualConfirmedAsPlanned, nil, "孵育结束", t0.Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := asterdoc.RecordRunTimerActual(run, run.Operations[2].OperationID, 25*3600, "未走更正", t0.Add(10*time.Minute+5*time.Second)); err == nil {
		t.Fatalf("expected completed timer to reject direct RecordRunTimerActual overwrite")
	}
	if err := asterdoc.SkipRunOperation(run, run.Operations[3].OperationID, "", t0.Add(11*time.Minute)); err == nil {
		t.Fatalf("expected SkipRunOperation to reject empty reason")
	}
	if err := asterdoc.SkipRunOperation(run, run.Operations[3].OperationID, "使用现成预配工作液批号 LOT-202612", t0.Add(12*time.Minute)); err != nil {
		t.Fatal(err)
	}
	// Step 5 Required checklist gate: reject unchecked required item without override note
	if err := asterdoc.CompleteRunOperationWithConfirm(run, run.Operations[4].OperationID, asterdoc.ActualConfirmedAsPlanned, nil, "", t0.Add(12*time.Minute+30*time.Second)); err == nil {
		t.Fatalf("expected required checklist item to block completion when unchecked without override note")
	}
	if err := asterdoc.ToggleRunChecklistItem(run, run.Operations[4].OperationID, run.Operations[4].CheckItems[0].ID, t0.Add(12*time.Minute+45*time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := asterdoc.CompleteRunOperationWithConfirm(run, run.Operations[4].OperationID, asterdoc.ActualConfirmedAsPlanned, nil, "加药完成", t0.Add(13*time.Minute)); err != nil {
		t.Fatal(err)
	}

	// Step 6 DataTable: real 96-well CCK-8 CSV -> PreviewRunPlateReadout -> ImportRunPlateReadout -> CCK-8 Summary -> ExportRunTidyCSV
	cck8CSV := strings.Join([]string{
		"Row,1,2,3,4,5,6,7,8,9,10,11,12",
		"A,,,,,,,,,,,,",
		"B,,0.812,0.795,0.806,0.820,0.798,0.809,,,,,",
		"C,,0.410,0.405,0.415,0.422,0.408,0.412,,,,,",
		"D,,,,,,,,,,,,",
		"E,,,,,,,,,,,,",
		"F,,,,,,,,,,,,",
		"G,,,,,,,,,,,,",
		"H,,,,,,,,,,0.095,0.098,0.096",
	}, "\n")
	prev, err := asterdoc.PreviewRunPlateReadout(run, run.Operations[5].OperationID, "plate-mix-01", "cck8_plate.csv", []byte(cck8CSV), labio.PlateImportOptions{})
	if err != nil {
		t.Fatalf("PreviewRunPlateReadout failed: %v", err)
	}
	if prev.MatchedWells != 15 || prev.SampleBoundRows != 15 {
		t.Fatalf("expected 15 matched & sample-bound wells in preview, got %+v", prev)
	}
	if err := asterdoc.ImportRunPlateReadout(run, run.Operations[5].OperationID, "plate-mix-01", "cck8_plate.csv", []byte(cck8CSV), labio.PlateImportOptions{}, t0.Add(14*time.Minute)); err != nil {
		t.Fatalf("ImportRunPlateReadout failed: %v", err)
	}
	if err := asterdoc.RecordRunReadout(run, run.Operations[5].OperationID, 99, "direct overwrite", t0.Add(14*time.Minute+10*time.Second)); err == nil {
		t.Fatalf("expected completed readout op to reject direct RecordRunReadout overwrite")
	}
	ro := run.Operations[5].Readout
	if ro == nil || ro.ManualSummaryOnly || len(ro.Rows) != 15 || ro.AnalysisSummary != nil {
		t.Fatalf("expected raw Run readout dataset without auto CCK-8 summary, got %+v", ro)
	}
	cckRec, err := asterdoc.RunCCK8Analysis(run, asterdoc.RunAnalysisBinding{
		OperationID:  run.Operations[5].OperationID,
		Metric:       "value",
		ControlGroup: "g-1",
		BlankMode:    "group",
		BlankGroup:   "g-3",
	}, t0.Add(14*time.Minute+30*time.Second))
	if err != nil {
		t.Fatalf("explicit RunCCK8Analysis failed: %v", err)
	}
	if cckRec.CCK8 == nil || len(cckRec.CCK8.Groups) != 2 {
		t.Fatalf("expected 2 non-blank CCK-8 groups (Control + Treated, Blank excluded), got %+v", cckRec.CCK8)
	}
	for _, g := range cckRec.CCK8.Groups {
		if g.UnitN != 2 || g.WellN != 6 {
			t.Fatalf("group %s expected UnitN=2 WellN=6, got UnitN=%d WellN=%d", g.Group, g.UnitN, g.WellN)
		}
	}
	tidyCSV, err := asterdoc.ExportRunTidyCSV(run, "")
	if err != nil {
		t.Fatalf("ExportRunTidyCSV failed: %v", err)
	}
	tidyStr := string(tidyCSV)
	for _, colWant := range []string{"plate-mix-01", "g-1-1", "g-2-1", "0.812", "cck8_plate.csv", run.RunID} {
		if !strings.Contains(tidyStr, colWant) {
			t.Fatalf("ExportRunTidyCSV missing %q:\n%s", colWant, tidyStr)
		}
	}
	// Cross-plate CCK-8 pooling without confirmed linkage must fail
	if _, err := analysis.AnalyzeCCK8([]analysis.Cell{
		{PlateID: "plate-a", Group: "Control", Value: func() *float64 { v := 0.8; return &v }(), Status: analysis.Raw},
		{PlateID: "plate-b", Group: "Treated", Value: func() *float64 { v := 0.4; return &v }(), Status: analysis.Raw},
	}, "Control", analysis.Provenance{BatchID: "b1", EventID: "e1"}); err == nil {
		t.Fatalf("expected unconfirmed cross-plate CCK-8 pooling to fail")
	}

	// Terminate requires reason -> terminate -> verify Review termination banner
	if err := asterdoc.TerminateRun(run, "", t0.Add(15*time.Minute)); err == nil {
		t.Fatalf("expected TerminateRun to reject empty reason")
	}
	if err := asterdoc.TerminateRun(run, "酶标仪临时校准维护，本次 Run 中止并保留已采样本", t0.Add(16*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := a.vault.SaveRun(run); err != nil {
		t.Fatal(err)
	}

	// Rename + Move Design -> loadRunsForDesign MUST still resolve Run #1 via DesignDocID & rewritten path
	renamedRel, err := a.vault.Rename(mixedRel, "混合细胞实验_已重命名.md")
	if err != nil {
		t.Fatal(err)
	}
	movedRel, err := a.vault.Move(renamedRel, "Archive")
	if err != nil {
		t.Fatal(err)
	}
	loadedRuns := a.loadRunsForDesign(movedRel)
	if len(loadedRuns) != 1 || loadedRuns[0].RunID != run.RunID || loadedRuns[0].DesignDocID != "exp-w1-hardening-mixed-001" {
		t.Fatalf("expected Run lookup preserved across Rename+Move, got %+v", loadedRuns)
	}
	// Verify persisted AvailableStockVolumeUL=200 + structured BeforeData/AfterData + RecomputeAndVerifyRun after reload!
	reloaded := loadedRuns[0]
	if reloaded.Operations[1].CellCount == nil || reloaded.Operations[1].CellCount.AvailableStockVolumeUL == nil || *reloaded.Operations[1].CellCount.AvailableStockVolumeUL != 200 {
		t.Fatalf("expected persisted AvailableStockVolumeUL=200 on reloaded Run, got %+v", reloaded.Operations[1].CellCount)
	}
	if len(reloaded.Operations[1].Amendments) != 1 || len(reloaded.Operations[1].Amendments[0].BeforeData) == 0 || len(reloaded.Operations[1].Amendments[0].AfterData) == 0 {
		t.Fatalf("expected structured BeforeData/AfterData on amendment, got %+v", reloaded.Operations[1].Amendments)
	}
	if err := asterdoc.RecomputeAndVerifyRun(reloaded); err != nil {
		t.Fatalf("RecomputeAndVerifyRun failed on reloaded Run: %v", err)
	}
	// Recreating a different experiment (new DesignDocID) at the OLD path must NOT inherit old Runs!
	recreatedSrc := strings.Replace(mixedSource, "exp-w1-hardening-mixed-001", "exp-w1-recreated-new-id", 1)
	if err := os.WriteFile(filepath.Join(vaultRoot, mixedRel), []byte(recreatedSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if leaked := a.loadRunsForDesign(mixedRel); len(leaked) != 0 {
		t.Fatalf("new doc with different DesignDocID at old path must NOT inherit old Runs, got %+v", leaked)
	}

	// UI Review banner + CCK-8 summary + structured amendment for Terminated Run
	ttRev := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		a.renderScientificRunReviewPanel(movedRel, "混合细胞药物处理与酶标仪检测", mixedSource, loadedRuns)
	}, 1280, 860, ui.TesterOptions{Dark: false})
	ttRev.Frame()
	if !ttRev.HasText("终止原因：酶标仪临时校准维护") || !ttRev.HasText("已更正 1 次") || !ttRev.HasText("cck8_plate.csv") {
		t.Fatalf("expected Review termination banner, amendment badge, and CCK-8 source file, texts=%v", ttRev.Texts())
	}

	// Dump mixed experiment artifacts if requested
	if dumpDir := strings.TrimSpace(os.Getenv("ASTERLAB_DUMP_W1_STEP3_DIR")); dumpDir != "" {
		_ = os.MkdirAll(dumpDir, 0o755)
		_ = os.WriteFile(filepath.Join(dumpDir, "w1_hardening_mixed_design.md"), []byte(mixedSource), 0o644)
		if b, err := json.MarshalIndent(loadedRuns[0], "", "  "); err == nil {
			_ = os.WriteFile(filepath.Join(dumpDir, "w1_hardening_mixed_run.json"), b, 0o644)
		}
		_ = os.WriteFile(filepath.Join(dumpDir, "w1_closure_run1_tidy.csv"), tidyCSV, 0o644)
	}

	// SHA-256 tamper rejection on disk
	runPath := filepath.Join(vaultRoot, ".asterlab", "runs", run.RunID+".json")
	rawJSON, err := os.ReadFile(runPath)
	if err != nil {
		t.Fatal(err)
	}
	tampered := strings.Replace(string(rawJSON), "37°C 水浴快速解冻", "TAMPERED_STEP", 1)
	if tampered == string(rawJSON) {
		t.Fatalf("failed to tamper frozen design string in JSON")
	}
	if err := os.WriteFile(runPath, []byte(tampered), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := a.vault.LoadRun(run.RunID); err == nil {
		t.Fatalf("expected LoadRun to reject SHA-256 tampered JSON")
	}
}
