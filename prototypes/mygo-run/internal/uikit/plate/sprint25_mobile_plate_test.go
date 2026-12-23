package plate

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func settleSprint25Anim(tt *ui.Tester) {
	for range 80 {
		tt.Advance(16 * time.Millisecond)
	}
	tt.Frame()
}

func TestSprint25MobileZoomedPlateDefaultsToPanAndNeverClips401(t *testing.T) {
	st := &InteractionState{
		MobileSheetOpen: true,
	}
	var selected []string
	wells := map[string]WellState{}
	for r := 1; r <= 6; r++ {
		for c := 1; c <= 10; c++ {
			id := wellID(r, c)
			wells[id] = WellState{Group: "g-dox", SampleID: fmt.Sprintf("S-%s", id)}
		}
	}
	labels := map[string]string{"g-dox": "给药组"}

	var rev *ui.Signal[int]
	tt := ui.NewTester(func() {
		rev = ui.NewSignal(0)
		ui.DynamicOn(rev.Get, func(int) {
			View(Props{
				Rows:        8,
				Cols:        12,
				Interactive: true,
				Wells:       wells,
				SelectedIDs: selected,
				GroupLabels: labels,
				State:       st,
				OnSelect: func(ids []string) {
					selected = ids
					rev.Update(func(n int) int { return n + 1 })
				},
			})
		})
	}, 401, 874)
	tt.SetInsets(44, 0, 34, 0)
	tt.Frame()
	settleSprint25Anim(tt)

	// 1. Verify explicit 平移 | 框选 toggle pill is visible and defaults to 平移 (TouchModeTap).
	if st.TouchMode != TouchModeTap {
		t.Fatalf("expected default TouchModeTap (平移), got %v", st.TouchMode)
	}
	for _, want := range []string{"平移", "框选", "点选", "涂抹框选", "按行·按列快选"} {
		if !tt.HasText(want) {
			t.Fatalf("401x874 mobile sheet missing %q in %v", want, tt.Texts())
		}
	}

	// 2. Zoom in so single-finger horizontal drag can pan across columns.
	if err := tt.Click("放大孔板"); err != nil {
		t.Fatalf("click 放大孔板: %v", err)
	}
	settleSprint25Anim(tt)
	if err := tt.Click("放大孔板"); err != nil {
		t.Fatalf("click 放大孔板 2nd time: %v", err)
	}
	settleSprint25Anim(tt)
	if st.EnsureZoom().Peek().Scale <= 1.01 {
		t.Fatalf("expected zoom scale > 1.01 after zooming in, got %v", st.EnsureZoom().Peek().Scale)
	}

	// 3. Single-finger horizontal drag in default 平移 mode MUST pan & NOT marquee-select wells.
	rE6, okE6 := tt.Find("孔 E6")
	if !okE6 {
		t.Fatalf("expected well E6 inside zoomed sheet viewport")
	}
	zBefore := st.EnsureZoom().Peek()
	startX := rE6.X + rE6.W/2
	startY := rE6.Y + rE6.H/2
	tt.FingerDown(ui.Point{X: startX, Y: startY})
	tt.FingerMove(ui.Point{X: startX - 50, Y: startY})
	tt.FingerMove(ui.Point{X: startX - 110, Y: startY})
	tt.FingerUp(ui.Point{X: startX - 110, Y: startY})
	settleSprint25Anim(tt)
	zAfter := st.EnsureZoom().Peek()

	if len(selected) != 0 {
		t.Fatalf("horizontal drag in 平移 mode accidentally selected %d wells: %v", len(selected), selected)
	}
	if zAfter.X == zBefore.X && st.panMaxX > 1 {
		t.Fatalf("expected horizontal drag in 平移 mode to pan X (before=%v after=%v maxX=%v)", zBefore.X, zAfter.X, st.panMaxX)
	}

	// 4. Tap still selects a single well in 平移 mode (find a well currently visible in viewport).
	targetWell := "E6"
	if _, ok := tt.Find("孔 E6"); !ok {
		targetWell = "E7"
		for _, cand := range []string{"E7", "E8", "D6", "D7", "F6", "F7"} {
			if _, okC := tt.Find("孔 " + cand); okC {
				targetWell = cand
				break
			}
		}
	}
	if err := tt.Click("孔 " + targetWell); err != nil {
		t.Fatalf("tap %s in 平移 mode: %v", targetWell, err)
	}
	settleSprint25Anim(tt)
	if len(selected) != 1 || selected[0] != targetWell {
		t.Fatalf("tap %s in 平移 mode got selected=%v, want [%s]", targetWell, selected, targetWell)
	}

	// 5. Switch to 框选 mode -> horizontal drag enables multi-well brush marquee selection.
	if err := tt.Click("框选"); err != nil {
		t.Fatalf("click 框选: %v", err)
	}
	settleSprint25Anim(tt)
	if st.TouchMode != TouchModeBrush {
		t.Fatalf("expected TouchModeBrush after clicking 框选, got %v", st.TouchMode)
	}
	// Reset zoom before brush test so C2..C5 are guaranteed centered and visible inside viewport.
	if err := tt.Click("重置"); err != nil {
		t.Fatalf("click 重置: %v", err)
	}
	settleSprint25Anim(tt)
	rC2, okC2 := tt.Find("孔 C2")
	rC5, okC5 := tt.Find("孔 C5")
	if !okC2 || !okC5 {
		t.Fatalf("expected C2 and C5 rects after reset: okC2=%v okC5=%v", okC2, okC5)
	}
	tt.FingerDown(ui.Point{X: rC2.X + rC2.W/2, Y: rC2.Y + rC2.H/2})
	tt.FingerMove(ui.Point{X: rC5.X + rC5.W/2, Y: rC5.Y + rC5.H/2})
	tt.FingerUp(ui.Point{X: rC5.X + rC5.W/2, Y: rC5.Y + rC5.H/2})
	settleSprint25Anim(tt)
	if len(selected) < 3 {
		t.Fatalf("expected marquee drag in 框选 mode to select multiple wells, got %v (rC2=%+v rC5=%+v)", selected, rC2, rC5)
	}

	// 6. Verify ZERO right-edge overflow past 401px on every toolbar/action button.
	checkLabels := []string{
		"完成", "重置", "平移", "框选", "逐孔防呆打卡",
		"点选", "涂抹框选", "按行·按列快选",
	}
	for _, lbl := range checkLabels {
		r, ok := tt.Find(lbl)
		if !ok {
			t.Fatalf("control %q not found on 401px viewport", lbl)
		}
		if r.X < -0.5 || r.X+r.W > 401.5 {
			t.Fatalf("control %q overflows 401px mobile viewport: rect=%+v (right=%.1f)", lbl, r, r.X+r.W)
		}
	}
}

func TestSprint25PBSBarrierRecognizesEdgePBSAndMiniSummary(t *testing.T) {
	roles := map[string]string{}
	ring := OuterRingWellIDs(8, 12)
	if len(ring) != 36 {
		t.Fatalf("expected 36 perimeter wells, got %d", len(ring))
	}
	for _, id := range ring {
		roles[id] = "edge_pbs"
	}
	// Verify canonical AsterCore role "edge_pbs" is recognized as PBS barrier.
	if !IsPBSBarrierWell(WellState{}, "edge_pbs") {
		t.Fatal("IsPBSBarrierWell must recognize canonical role 'edge_pbs'")
	}
	if !IsPBSBarrierWell(WellState{Factors: map[string]string{"防蒸发": "PBS"}}, "") {
		t.Fatal("IsPBSBarrierWell must recognize factor 防蒸发=PBS")
	}
	if !HasOuterRingPBS(map[string]WellState{}, roles, 8, 12) {
		t.Fatal("HasOuterRingPBS must return true when all 36 perimeter wells have role 'edge_pbs'")
	}

	// Verify compact mobile summary card shows non-zero PBS feedback even with 0 inner wells.
	tt := ui.NewTester(func() {
		View(Props{
			Rows:          8,
			Cols:          12,
			Interactive:   true,
			MobileCompact: true,
			Wells:         map[string]WellState{},
			Roles:         roles,
		})
	}, 401, 874)
	tt.Frame()
	joined := strings.Join(tt.Texts(), " | ")
	if !strings.Contains(joined, "36") || !strings.Contains(joined, "PBS") {
		t.Fatalf("compact mobile summary missing 36 PBS outer ring feedback: %s", joined)
	}

	// Verify geometric toolbar on 401px wraps with zero right-edge overflow (including ⊘ 标污染孔).
	stGeo := &InteractionState{}
	ttGeo := ui.NewTester(func() {
		tok := theme.GetTokens(theme.Palette(false))
		renderGeometricPlateToolbar(Props{
			Rows:                 8,
			Cols:                 12,
			Interactive:          true,
			ShowGeometricToolbar: true,
			DilutionFactor:       3.162,
			Wells:                map[string]WellState{},
			Roles:                roles,
			SelectedIDs:          []string{"B2", "B3"},
		}, 8, 12, stGeo, tok, false)
	}, 401, 200)
	ttGeo.Frame()
	for _, lbl := range []string{"外圈 PBS", "浓度梯稀释倍数", "标污染孔"} {
		r, ok := ttGeo.Find(lbl)
		if !ok {
			t.Fatalf("geometric toolbar control %q not found", lbl)
		}
		if r.X+r.W > 401.5 {
			t.Fatalf("geometric toolbar control %q clips past 401px: rect=%+v (right=%.1f)", lbl, r, r.X+r.W)
		}
	}
}
