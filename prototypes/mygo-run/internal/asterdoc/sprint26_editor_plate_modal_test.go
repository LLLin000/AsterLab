package asterdoc

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	plateui "asterlab-mygo-prototype/internal/uikit/plate"
)

func TestSprint26EditorExpandedPlateOverlayExcludedAndCount(t *testing.T) {
	roles := map[string]string{}
	samples := map[string]string{}
	for _, w := range plateui.OuterRingWellIDs(8, 12) {
		roles[w] = "edge_pbs"
		samples[w] = "PBS"
	}
	excluded := []string{"b2", "c3", "D4", "E5", "F6"}

	p := &Plate{
		ID:            "plate-96-r3",
		Format:        96,
		Rows:          8,
		Columns:       12,
		Topology:      "grid_2d",
		Title:         "96 孔外圈防蒸发测试板",
		Roles:         roles,
		Samples:       samples,
		ExcludedWells: excluded,
	}

	exclSet := plateExcludedSet(p)
	if len(exclSet) != 5 {
		t.Fatalf("expected 5 excluded wells, got %d (%v)", len(exclSet), exclSet)
	}
	for _, w := range []string{"B2", "C3", "D4", "E5", "F6"} {
		if !exclSet[w] {
			t.Fatalf("expected %s in plateExcludedSet, got %v", w, exclSet)
		}
	}

	if got := plateAssignedCount(p); got != 36 {
		t.Fatalf("expected plateAssignedCount=36 (outer-ring edge_pbs), got %d", got)
	}

	doc := &Document{
		Modules: []Module{{
			ID:    p.ID,
			Kind:  "plate",
			Plate: p,
			Data:  map[string]any{"id": p.ID, "format": 96},
		}},
	}
	v := &View{
		Registry:      BuiltinRegistry(),
		Doc:           doc,
		UnifiedLive:   true,
		ExpandedPlate: p.ID,
		Allowed:       map[string]bool{PermDocumentEdit: true},
	}

	tt := ui.NewTesterWith(func() {
		v.plateOverlay()
	}, 1280, 820, ui.TesterOptions{Dark: true})
	defer tt.Close()
	tt.Frame()

	if !tt.HasText("已排 36 孔") {
		t.Fatalf("expected desktop expanded plate modal header to show '已排 36 孔' (not '已排 0 孔')")
	}
	if tt.HasText("已排 0 孔") {
		t.Fatalf("desktop expanded plate modal must NOT contradict bottom bar with '已排 0 孔'")
	}
	withExclImg := tt.Image()

	// Compare rendered pixels against the exact same plate with ExcludedWells cleared:
	// passing ExcludedIDs to plateui.View must draw the ⊘ overlays (danger circle + slash).
	pNoExcl := *p
	pNoExcl.ExcludedWells = nil
	vNoExcl := &View{
		Registry:      BuiltinRegistry(),
		Doc:           &Document{Modules: []Module{{ID: p.ID, Kind: "plate", Plate: &pNoExcl, Data: map[string]any{"id": p.ID, "format": 96}}}},
		UnifiedLive:   true,
		ExpandedPlate: p.ID,
		Allowed:       map[string]bool{PermDocumentEdit: true},
	}
	ttNoExcl := ui.NewTesterWith(func() {
		vNoExcl.plateOverlay()
	}, 1280, 820, ui.TesterOptions{Dark: true})
	defer ttNoExcl.Close()
	ttNoExcl.Frame()
	noExclImg := ttNoExcl.Image()

	b := withExclImg.Bounds()
	diffPixels := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if withExclImg.RGBAAt(x, y) != noExclImg.RGBAAt(x, y) {
				diffPixels++
			}
		}
	}
	if diffPixels < 100 {
		t.Fatalf("expected desktop expanded plate modal pixels to change when ExcludedWells has 5 '⊘' wells, got diffPixels=%d", diffPixels)
	}
}

func TestSprint26EditorCyclicTimerSwitchClearsStalePhases(t *testing.T) {
	src := `---
asterml: "2.1"
title: "计时模式切换清理测试"
stage: planned
---

#@ 洗膜与过夜孵育 {day_offset=0}
先做三轮洗膜，再切换为过夜窗口。
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	tree := ParseStepTree(src, doc)
	if tree == nil || len(tree.Roots) != 1 {
		t.Fatalf("expected 1 step, got %+v", tree)
	}
	stepID := tree.Roots[0].ID

	latestSrc := src
	vEdit := &View{
		Doc:     doc,
		Allowed: map[string]bool{PermDocumentEdit: true},
		OnChange: func(next string) {
			latestSrc = next
		},
		OnUpdateModule: func(moduleID string, patch map[string]any) {
			if next, uErr := doc.UpdateModule(moduleID, patch); uErr == nil {
				latestSrc = next
				if parsed, pErr := Parse(next); pErr == nil {
					doc = parsed
				}
			}
		},
	}

	t0 := time.Date(2026, 12, 23, 20, 0, 0, 0, time.Local)
	tmID, err := vEdit.ApplyStepCyclicTimer(stepID, "3×10m", t0)
	if err != nil {
		t.Fatalf("ApplyStepCyclicTimer(3×10m) failed: %v", err)
	}
	reloadedCycle, err := Parse(latestSrc)
	if err != nil {
		t.Fatalf("re-parse after 3×10m failed: %v", err)
	}
	doc = reloadedCycle
	vEdit.Doc = reloadedCycle

	// Create a sibling Lab view simulating split-screen ModeEdit + ModeLab.
	vLab := &View{Doc: reloadedCycle, LabMode: true}
	treeCycle := ParseStepTree(latestSrc, reloadedCycle)
	ctLabBefore := vLab.ensureStepCyclicTimer(treeCycle.Roots[0])
	if ctLabBefore == nil || ctLabBefore.TotalCycles != 3 {
		t.Fatalf("expected Lab view to sync initial 3×10m cycle timer, got %+v", ctLabBefore)
	}

	// Switch from cycle (3×10m) -> window (过夜→09:00).
	if _, err := vEdit.ApplyStepCyclicTimer(stepID, "过夜→09:00", t0); err != nil {
		t.Fatalf("ApplyStepCyclicTimer(过夜→09:00) failed: %v", err)
	}
	reloadedWin, err := Parse(latestSrc)
	if err != nil {
		t.Fatalf("re-parse after 过夜→09:00 failed: %v\nsource:\n%s", err, latestSrc)
	}
	mod := findModuleByID(reloadedWin, tmID)
	if mod == nil {
		t.Fatalf("timer module %q missing after mode switch", tmID)
	}
	if mode := textValue(mod.Data, "mode"); mode != "window" {
		t.Fatalf("expected mode='window', got %q (data=%v)", mode, mod.Data)
	}
	if rounds := int(numOrZero(mod.Data["rounds"])); rounds != 1 {
		t.Fatalf("expected rounds=1 after switching to window, got %d", rounds)
	}
	if phases := mapSlice(mod.Data["phases"]); len(phases) != 0 {
		t.Fatalf("expected stale phases cleared after switching to window, got %v", phases)
	}
	if sw := textValue(mod.Data, "schedule_window"); sw != "overnight:09:00" {
		t.Fatalf("expected schedule_window='overnight:09:00', got %q", sw)
	}

	// Confirm sibling Lab view picks up the canonical window state immediately (no stale cache drift).
	vLab.Doc = reloadedWin
	treeWin := ParseStepTree(latestSrc, reloadedWin)
	ctLabAfter := vLab.ensureStepCyclicTimer(treeWin.Roots[0])
	if ctLabAfter == nil || ctLabAfter.OvernightTargetHHMM != "09:00" || ctLabAfter.TotalCycles != 1 {
		t.Fatalf("expected split-screen Lab view to sync window state without stale cycle cache, got %+v", ctLabAfter)
	}
}

func TestSprint26EditorDayOffsetTargetDatePreview(t *testing.T) {
	if got := FormatStepDayTargetPreview("2026-12-28", 0, 4); got != "D0 · 2026-12-28 → D4 · 2027-01-01" {
		t.Fatalf("unexpected cross-year D0->D4 preview: %q", got)
	}
	if got := FormatStepDayTargetPreview("2026-12-28", 3, 4); got != "D3 · 2026-12-31 → D4 · 2027-01-01" {
		t.Fatalf("unexpected cross-year D3->D4 preview: %q", got)
	}
	if got := FormatStepDayTargetPreview("", 0, 4); got != "" {
		t.Fatalf("expected empty preview for empty date, got %q", got)
	}
	if got := FormatStepDayTargetPreview("not-a-date", 0, 4); got != "" {
		t.Fatalf("expected empty preview for invalid date, got %q", got)
	}
}

func TestSprint26EditorSlashStepClickAndInStepBody(t *testing.T) {
	// 1. Typing /step on an empty line inside an existing step body must trigger slash completion.
	stepBody := "将细胞接种到 96 孔板并放置培养箱。\n/step"
	startOff, query, ok := ShouldTriggerSlashAt(stepBody, len(stepBody))
	if !ok || query != "step" {
		t.Fatalf("expected /step inside existing step body to trigger slash completion, got ok=%v start=%d q=%q", ok, startOff, query)
	}

	// 2. Mouse PointerPress on 新建实验步骤 slash item must execute before editor blur destroys popup.
	src := `---
asterml: "2.1"
title: "斜杠菜单点击测试"
stage: planned
---

#@ 步骤 1
已有步骤内容。
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	var executed []SlashCommandItem
	latestSrc := src
	v := &View{
		Registry:    BuiltinRegistry(),
		Doc:         doc,
		UnifiedLive: true,
		Allowed:     map[string]bool{PermDocumentEdit: true},
		SlashItems:  []SlashCommandItem{DefaultStepSlashItem()},
		OnChange: func(next string) {
			latestSrc = next
			if p, pErr := Parse(next); pErr == nil {
				doc = p
			}
		},
		OnExecuteSlash: func(item SlashCommandItem, stepID string, insertOffset int) {
			executed = append(executed, item)
			if next, _, insErr := InsertNewHeadingStepInSource(latestSrc, insertOffset, ""); insErr == nil {
				latestSrc = next
			}
		},
	}

	st := &editor.State{
		Buffer: editor.NewBuffer("/step"),
		SoftWrap: true,
	}
	st.Select(len("/step"), len("/step"))
	st.RenderCompletions = func(panel ui.Element, m *editor.CompletionMenu) {
		v.renderStyledCompletionMenu(panel, m)
	}

	tt := ui.NewTesterWith(func() {
		editor.View(st).Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 960, 640, ui.TesterOptions{})
	defer tt.Close()

	st.ShowCompletions(0, v.buildSlashCompletions())
	tt.Frame()

	if !tt.HasText("新建实验步骤") {
		t.Fatalf("expected slash menu to display '新建实验步骤'")
	}
	// Click the completion item row by label (simulating mouse click PointerPress + blur + PointerRelease).
	if err := tt.Click("新建实验步骤"); err != nil {
		t.Fatalf("failed to click '新建实验步骤' slash item: %v", err)
	}
	tt.Frame()

	cleaned, chosen, slashPos, matched := extractSlashSentinel(st.Buffer.String(), v.effectiveSlashItems())
	if !matched || chosen.CommandID != "step.create" {
		t.Fatalf("expected clicking '新建实验步骤' to insert step.create sentinel, got matched=%v chosen=%+v buf=%q", matched, chosen, st.Buffer.String())
	}
	if v.OnExecuteSlash != nil {
		v.OnExecuteSlash(chosen, "", slashPos)
	}
	_ = cleaned
	if len(executed) != 1 || executed[0].CommandID != "step.create" {
		t.Fatalf("expected OnExecuteSlash called once with step.create, got %+v", executed)
	}
	if !strings.Contains(latestSrc, "#@ 步骤 2") {
		t.Fatalf("expected '#@ 步骤 2' inserted into source, got:\n%s", latestSrc)
	}
	// Also verify standalone fallback when doc has 0 steps inserts '#@ 步骤 1'.
	emptyDocSrc := "---\nasterml: \"2.1\"\ntitle: \"空文档\"\nstage: planned\n---\n"
	nextFirst, n1, err := InsertNewHeadingStepInSource(emptyDocSrc, -1, "")
	if err != nil || n1 != 1 || !strings.Contains(nextFirst, "#@ 步骤 1") {
		t.Fatalf("expected '#@ 步骤 1' for empty doc, got n=%d err=%v src:\n%s", n1, err, nextFirst)
	}
	_ = fmt.Sprintf("")
}
