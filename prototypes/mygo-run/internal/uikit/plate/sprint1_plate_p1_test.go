package plate

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func settleSprint1Anim(tt *ui.Tester) {
	for range 80 {
		tt.Advance(16 * time.Millisecond)
	}
	tt.Frame()
}

func TestSprint1Mobile200PercentPanStickyLabelsAndTapSelection(t *testing.T) {
	st := &InteractionState{MobileSheetOpen: true}
	var selected []string
	wells := map[string]WellState{
		"A1":  {Group: "g-1", Factors: map[string]string{"conc": "12.5 uM"}},
		"A2":  {Group: "g-2", Factors: map[string]string{"conc": "0.78 uM"}},
		"H12": {Group: "g-2", Factors: map[string]string{"conc": "12.5"}},
	}
	labels := map[string]string{
		"g-1": "DMSO Vehicle 对照",
		"g-2": "10 uM Dox",
	}
	idxMap := map[string]int{"g-1": 0, "g-2": 1}

	var rev *ui.Signal[int]
	tt := ui.NewTester(func() {
		rev = ui.NewSignal(0)
		ui.DynamicOn(rev.Get, func(int) {
			View(Props{
				Rows:        8,
				Cols:        12,
				Interactive: true,
				ColorBy:     "factor",
				FactorKey:   "conc",
				Wells:       wells,
				SelectedIDs: selected,
				GroupIndex:  idxMap,
				GroupLabels: labels,
				State:       st,
				OnSelect: func(ids []string) {
					selected = ids
					rev.Update(func(n int) int { return n + 1 })
				},
			})
		})
	}, 402, 874)
	tt.SetInsets(44, 0, 34, 0)
	tt.Frame()
	settleSprint1Anim(tt)

	// Zoom to 200% (100% -> 150% -> 200%).
	for range 2 {
		if err := tt.Click("放大孔板"); err != nil {
			t.Fatalf("click 放大孔板: %v", err)
		}
		tt.Frame()
	}
	settleSprint1Anim(tt)
	if sc := st.EnsureZoom().Peek().Scale; math.Abs(float64(sc-2.0)) > 0.01 {
		t.Fatalf("expected 200%% zoom (scale=2.0), got %.2f", sc)
	}
	if !tt.HasText("200%") {
		t.Fatalf("expected 200%% label, texts=%v", tt.Texts())
	}

	// Single-finger horizontal drag starting directly on a visible well widget (D6) at 200% zoom
	// MUST pan the grid smoothly and NOT accidentally select D6.
	rD6, ok := tt.Find("孔 D6")
	if !ok {
		t.Fatalf("expected well D6 rendered at 200%% zoom, texts=%v", tt.Texts())
	}
	beforeZ := st.EnsureZoom().Peek()
	start := ui.Point{X: rD6.X + rD6.W/2, Y: rD6.Y + rD6.H/2}
	dragLeft := ui.Point{X: start.X - 90, Y: start.Y}
	tt.FingerDown(start)
	tt.FingerMove(ui.Point{X: start.X - 40, Y: start.Y})
	tt.FingerMove(dragLeft)
	tt.FingerUp(dragLeft)
	tt.Frame()

	afterZ := st.EnsureZoom().Peek()
	if afterZ.X >= beforeZ.X-40 {
		t.Fatalf("expected single-finger drag starting on well D6 (bounds=%+v) to pan zoomed plate horizontally: before=%+v after=%+v", rD6, beforeZ, afterZ)
	}
	if len(selected) != 0 {
		t.Fatalf("single-finger pan drag must NOT accidentally select well D6, selected=%v", selected)
	}

	// Sticky row labels (A..H) remain visible in their fixed left gutter after panning right toward Col 12.
	rRowA, okZB := findByNameOrKey(tt, "选择第 A 行")
	if !okZB {
		t.Fatalf("expected row label A present after pan, texts=%v", tt.Texts())
	}
	if rRowA.X > 48 {
		t.Fatalf("row label A drifted right instead of staying sticky on left: %+v", rRowA)
	}

	// Pan right back to Col 1/2 so A1/A2 are cleanly visible, verify readable concentrations & tap selection.
	pMid := ui.Point{X: 201, Y: start.Y}
	for range 2 {
		tt.FingerDown(pMid)
		tt.FingerMove(ui.Point{X: pMid.X + 80, Y: pMid.Y})
		tt.FingerMove(ui.Point{X: pMid.X + 160, Y: pMid.Y})
		tt.FingerUp(ui.Point{X: pMid.X + 160, Y: pMid.Y})
		tt.Frame()
	}
	selected = nil
	rA2, ok := tt.Find("孔 A2")
	if !ok {
		t.Fatalf("expected well A2 present")
	}
	tt.FingerDown(ui.Point{X: rA2.X + rA2.W/2, Y: rA2.Y + rA2.H/2})
	tt.FingerUp(ui.Point{X: rA2.X + rA2.W/2, Y: rA2.Y + rA2.H/2})
	tt.Frame()
	if !reflect.DeepEqual(selected, []string{"A2"}) {
		t.Fatalf("tap on well A2 (bounds=%+v) at 200%% zoom should select [A2], got %v", rA2, selected)
	}

	// Verify concentrations render cleanly without truncating into "12." or "0.7".
	texts := tt.Texts()
	if !hasExactText(texts, "12.5") && !hasExactText(texts, "12.5 uM") {
		t.Fatalf("expected readable concentration '12.5' at 200%% zoom, got texts=%v", texts)
	}
	if !hasExactText(texts, "0.78") && !hasExactText(texts, "0.78 uM") {
		t.Fatalf("expected readable concentration '0.78' at 200%% zoom, got texts=%v", texts)
	}
	for _, txt := range texts {
		if txt == "12." || txt == "0.7" {
			t.Fatalf("concentration text truncated at 200%% zoom: %q in %v", txt, texts)
		}
	}

	// Zoom further to 300% (both X and Y exceed viewport) and verify vertical pan + sticky column headers (1..12).
	for range 2 {
		if err := tt.Click("放大孔板"); err != nil {
			t.Fatalf("click 放大孔板 to 300%%: %v", err)
		}
		tt.Frame()
	}
	settleSprint1Anim(tt)
	before300 := st.EnsureZoom().Peek()
	rStart300, okS := tt.Find("孔 E4")
	if !okS {
		t.Fatalf("expected well E4 present at 300%% zoom")
	}
	p300 := ui.Point{X: rStart300.X + rStart300.W/2, Y: rStart300.Y + rStart300.H/2}
	tt.FingerDown(p300)
	tt.FingerMove(ui.Point{X: p300.X, Y: p300.Y - 40})
	tt.FingerMove(ui.Point{X: p300.X, Y: p300.Y - 80})
	tt.FingerUp(ui.Point{X: p300.X, Y: p300.Y - 80})
	tt.Frame()
	after300 := st.EnsureZoom().Peek()
	if st.panMaxY <= 10 || after300.Y >= before300.Y-10 {
		t.Fatalf("expected vertical single-finger pan at 300%% zoom: before=%+v after=%+v panMaxY=%.1f rStart300=%+v", before300, after300, st.panMaxY, rStart300)
	}
	rCol1, okC1 := findByNameOrKey(tt, "选择第 1 列")
	rRowH, okRH := findByNameOrKey(tt, "选择第 H 行")
	if !okC1 || !okRH {
		t.Fatalf("expected col 1 and row H labels present at 300%% zoom")
	}
	if rCol1.Y >= rRowH.Y {
		t.Fatalf("column header 1 drifted below row H after vertical pan: col1=%+v rowH=%+v", rCol1, rRowH)
	}
}

func TestSprint1WellConcentrationNoMidDecimalTruncation(t *testing.T) {
	cases := []struct {
		raw   string
		cellW float32
	}{
		{"12.5", 47.6},
		{"0.78", 47.6},
		{"12.5 uM", 47.6},
		{"0.78 uM", 47.6},
		{"12.5", 42},
		{"0.78", 42},
		{"12.5", 52},
		{"0.78", 52},
	}
	for _, tc := range cases {
		props := Props{ColorBy: "factor", FactorKey: "conc"}
		got := wellGlyphAdaptive(props, WellState{Group: "g-1", Factors: map[string]string{"conc": tc.raw}}, "", tc.cellW)
		if strings.HasSuffix(got, ".") {
			t.Fatalf("wellGlyphAdaptive(%q, cellW=%.1f) produced dangling dot %q", tc.raw, tc.cellW, got)
		}
		if tc.raw == "12.5" && got != "12.5" {
			t.Fatalf("wellGlyphAdaptive(%q, cellW=%.1f) = %q, want 12.5", tc.raw, tc.cellW, got)
		}
		if tc.raw == "0.78" && got != "0.78" {
			t.Fatalf("wellGlyphAdaptive(%q, cellW=%.1f) = %q, want 0.78", tc.raw, tc.cellW, got)
		}
		if tc.raw == "12.5 uM" && got != "12.5" && got != "12.5 uM" {
			t.Fatalf("wellGlyphAdaptive(%q, cellW=%.1f) = %q, want 12.5 or 12.5 uM", tc.raw, tc.cellW, got)
		}
		if tc.raw == "0.78 uM" && got != "0.78" && got != "0.78 uM" {
			t.Fatalf("wellGlyphAdaptive(%q, cellW=%.1f) = %q, want 0.78 or 0.78 uM", tc.raw, tc.cellW, got)
		}
	}
}

func TestSprint1MobileBottomGroupBarNoRightOverflow402x874(t *testing.T) {
	st := &InteractionState{MobileSheetOpen: true}
	wells := map[string]WellState{
		"A1": {Group: "g-1"},
		"B1": {Group: "g-2"},
		"C1": {Group: "g-3"},
	}
	labels := map[string]string{
		"g-1": "DMSO Vehicle 对照",
		"g-2": "10 uM Dox",
		"g-3": "空白对照组 PBS",
	}
	idxMap := map[string]int{"g-1": 0, "g-2": 1, "g-3": 2}

	tt := ui.NewTester(func() {
		View(Props{
			Rows:         8,
			Cols:         12,
			Interactive:  true,
			Wells:        wells,
			SelectedIDs:  []string{"A1", "A2"},
			GroupIndex:   idxMap,
			GroupLabels:  labels,
			State:        st,
			OnClearWells: func([]string) {},
			OnSelect:     func([]string) {},
		})
	}, 402, 874)
	tt.SetInsets(44, 0, 34, 0)
	tt.Frame()
	settleSprint1Anim(tt)

	for _, info := range tt.AccessAll() {
		if !strings.HasPrefix(info.Name, "归入分组 ") && info.Name != "清空所选" && info.Name != "取消选区" {
			continue
		}
		right := info.Bounds.X + info.Bounds.W
		if info.Bounds.X < -0.5 || right > 402.0 {
			t.Fatalf("mobile bottom bar overflow on 402px viewport: %q bounds=%+v (right=%.1f > 402.0)", info.Name, info.Bounds, right)
		}
	}
}

func TestSprint1NoNestedMobileSheetOnExpandedZoom(t *testing.T) {
	wells := map[string]WellState{
		"A1": {Group: "g-1"},
		"A2": {Group: "g-2"},
	}
	labels := map[string]string{
		"g-1": "DMSO Vehicle 对照",
		"g-2": "10 uM Dox",
	}
	// Simulates view.go:3802 expanded overlay modal calling View(Zoom: 1.2) on 402x874 mobile viewport.
	tt := ui.NewTester(func() {
		View(Props{
			Rows:        8,
			Cols:        12,
			Interactive: true,
			Zoom:        1.2,
			Wells:       wells,
			GroupLabels: labels,
			State:       &InteractionState{},
		})
	}, 402, 874)
	tt.Frame()

	if tt.HasText("全屏排板 / 读数") {
		t.Fatalf("zoomed expanded plate must NOT render nested compact summary card / modal button, texts=%v", tt.Texts())
	}
	if _, ok := tt.Find("孔 A1"); !ok {
		t.Fatalf("zoomed expanded plate must render interactive wells directly, texts=%v", tt.Texts())
	}
	if _, ok := tt.Find("孔 H12"); !ok {
		t.Fatalf("zoomed expanded plate must render column 12 well H12, texts=%v", tt.Texts())
	}
}

func TestSprint1DesktopNarrowSplitPaneRendersAll12ColsWithoutClipping(t *testing.T) {
	wells := map[string]WellState{
		"A1":  {Group: "g-1"},
		"A11": {Group: "g-2"},
		"A12": {Group: "g-2"},
		"H12": {Group: "g-2"},
	}
	labels := map[string]string{
		"g-1": "DMSO Vehicle 对照",
		"g-2": "10 uM Dox",
	}
	// Interactive narrow desktop split-pane (520px wide, 700px tall — below desktop breakpoint only if <680?
	// Wait: test both >680px container narrowed by split-pane AND MobileCompact=false).
	for _, vpW := range []int{720, 520} {
		t.Run(fmt.Sprintf("interactive_%d", vpW), func(t *testing.T) {
			tt := ui.NewTester(func() {
				// Simulate a 420px center split-pane inside a wide desktop window.
				ui.Box().Key("narrow-center-pane").Children(func() {
					View(Props{
						Rows:        8,
						Cols:        12,
						Interactive: true,
						Zoom:        1.1,
						Wells:       wells,
						GroupLabels: labels,
						State:       &InteractionState{},
					})
				})
			}, float32(vpW), 700)
			tt.Frame()
			for _, col := range []int{1, 11, 12} {
				if _, ok := tt.Find(fmt.Sprintf("选择第 %d 列", col)); !ok {
					t.Fatalf("narrow split-pane %dpx missing column %d header", vpW, col)
				}
			}
		})
	}
	// Read-only 96-well plate inside narrow container renders inside a scroll container cleanly.
	ro := ui.NewTester(func() {
		View(Props{
			Rows:        8,
			Cols:        12,
			Interactive: false,
			Wells:       wells,
			GroupLabels: labels,
		})
	}, 720, 600)
	ro.Frame()
	if !ro.HasText("4 / 96 孔已分配 · 悬停查看分组与样本明细") {
		t.Fatalf("read-only 96-well plate footer missing: %v", ro.Texts())
	}
}

func TestSprint1ExcludedWellHoverUsesHumanLabel(t *testing.T) {
	props := Props{
		Wells:       map[string]WellState{"B2": {Group: "g-1"}},
		GroupLabels: map[string]string{"g-1": "DMSO Vehicle 对照"},
		ExcludedIDs: map[string]bool{"B2": true},
	}
	got := wellHoverSummary(props, "B2")
	if !strings.Contains(got, "已剔除孔") {
		t.Fatalf("expected excluded well hover summary to contain 已剔除孔, got %q", got)
	}
	if strings.Contains(got, "排除单元") {
		t.Fatalf("excluded well hover summary must NOT contain 排除单元, got %q", got)
	}
}

func findByNameOrKey(tt *ui.Tester, name string) (ui.Rect, bool) {
	return tt.Find(name)
}

func hasExactText(texts []string, want string) bool {
	for _, s := range texts {
		if s == want {
			return true
		}
	}
	return false
}
