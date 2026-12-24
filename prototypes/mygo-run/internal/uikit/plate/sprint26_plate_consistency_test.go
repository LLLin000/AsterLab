package plate

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func settleSprint26Anim(tt *ui.Tester) {
	for range 40 {
		tt.Advance(16 * time.Millisecond)
	}
	tt.Frame()
}

func TestSprint26CountAssignedWellsIncludingPBSAndNoOverflow(t *testing.T) {
	// Simulate stale 96-well outer-ring PBS roles (36 keys) leftover on a 24-well (4×6) grid.
	staleRoles := map[string]string{}
	for _, id := range OuterRingWellIDs(8, 12) {
		staleRoles[id] = "edge_pbs"
	}
	if len(staleRoles) != 36 {
		t.Fatalf("expected 36 stale 96-well perimeter roles, got %d", len(staleRoles))
	}
	wells := map[string]WellState{
		"B2":  {Group: "g-ctrl", SampleID: "S1"},
		"B3":  {Group: "g-drug", SampleID: "S2"},
		"H12": {Group: "g-stale", SampleID: "OUT"}, // out of bounds for 4×6
	}

	assigned, pbs := CountAssignedWellsIncludingPBS(wells, staleRoles, 4, 6, true)
	if assigned > 24 {
		t.Fatalf("assigned count overflowed 24-well plate: %d/24", assigned)
	}
	if pbs != 16 {
		t.Fatalf("expected 16 perimeter PBS wells on 4×6 plate, got %d", pbs)
	}
	if assigned != 18 { // 16 perimeter PBS + B2 + B3 (H12 ignored)
		t.Fatalf("expected assigned=18 (16 PBS + 2 inner), got %d", assigned)
	}

	// Verify 96-well compact summary card renders "36 孔 PBS 外圈封闭" at most ONCE.
	tt := ui.NewTester(func() {
		View(Props{
			Rows:            8,
			Cols:            12,
			Interactive:     true,
			MobileCompact:   true,
			CompactEmbedded: true,
			Wells:           map[string]WellState{},
			Roles:           staleRoles,
		})
	}, 401, 874)
	tt.Frame()
	joined := strings.Join(tt.Texts(), "\n")
	cnt := strings.Count(joined, "36 孔 PBS 外圈封闭")
	if cnt != 1 {
		t.Fatalf("expected '36 孔 PBS 外圈封闭' to render exactly ONCE, got %d times in:\n%s", cnt, joined)
	}

	// Verify non-embedded compact summary card also renders it exactly ONCE.
	ttFull := ui.NewTester(func() {
		View(Props{
			Rows:          8,
			Cols:          12,
			Interactive:   true,
			MobileCompact: true,
			Wells:         map[string]WellState{},
			Roles:         staleRoles,
		})
	}, 401, 874)
	ttFull.Frame()
	joinedFull := strings.Join(ttFull.Texts(), "\n")
	cntFull := strings.Count(joinedFull, "36 孔 PBS 外圈封闭")
	if cntFull != 1 {
		t.Fatalf("expected non-embedded card to render '36 孔 PBS 外圈封闭' exactly ONCE, got %d times in:\n%s", cntFull, joinedFull)
	}

	// Verify 384-well compact summary card with excluded wells renders cleanly with zero panic.
	excl384 := map[string]bool{"B2": true, "C5": true, "P24": true}
	tt384 := ui.NewTester(func() {
		View(Props{
			Rows:          16,
			Cols:          24,
			Interactive:   true,
			MobileCompact: true,
			Wells: map[string]WellState{
				"B2": {Group: "g-a"},
			},
			ExcludedIDs: excl384,
		})
	}, 401, 874)
	tt384.Frame()
}

func TestSprint26MobileZoomLabelUpdatesReactively(t *testing.T) {
	st := &InteractionState{
		MobileSheetOpen: true,
	}
	wells := map[string]WellState{
		"B2": {Group: "g-ctrl", SampleID: "Ctrl"},
	}
	tt := ui.NewTester(func() {
		View(Props{
			Rows:        8,
			Cols:        12,
			Interactive: true,
			Wells:       wells,
			GroupLabels: map[string]string{"g-ctrl": "对照"},
			State:       st,
		})
	}, 401, 874)
	tt.SetInsets(44, 0, 34, 0)
	tt.Frame()
	settleSprint26Anim(tt)

	if !tt.HasText("100%") {
		t.Fatalf("expected initial zoom label '100%%', got %v", tt.Texts())
	}

	if err := tt.Click("放大孔板"); err != nil {
		t.Fatalf("click 放大孔板 #1: %v", err)
	}
	settleSprint26Anim(tt)
	if !tt.HasText("150%") {
		t.Fatalf("expected zoom label '150%%' after first +, got %v", tt.Texts())
	}

	if err := tt.Click("放大孔板"); err != nil {
		t.Fatalf("click 放大孔板 #2: %v", err)
	}
	settleSprint26Anim(tt)
	if !tt.HasText("200%") {
		t.Fatalf("expected zoom label '200%%' after second +, got %v", tt.Texts())
	}

	if err := tt.Click("缩小孔板"); err != nil {
		t.Fatalf("click 缩小孔板: %v", err)
	}
	settleSprint26Anim(tt)
	if !tt.HasText("150%") {
		t.Fatalf("expected zoom label '150%%' after -, got %v", tt.Texts())
	}

	if err := tt.Click("重置"); err != nil {
		t.Fatalf("click 重置: %v", err)
	}
	settleSprint26Anim(tt)
	if !tt.HasText("100%") {
		t.Fatalf("expected zoom label '100%%' after reset, got %v", tt.Texts())
	}

	// Verify no excess vertical gap between sticky col header '1' and row 'A' / well 'A1'.
	col1Rect, okCol := tt.Find("选择第 1 列")
	wellA1Rect, okA1 := tt.Find("孔 A1")
	if !okCol || !okA1 {
		t.Fatalf("expected col 1 and well A1 rects: okCol=%v okA1=%v", okCol, okA1)
	}
	gap := wellA1Rect.Y - (col1Rect.Y + col1Rect.H)
	if gap > 24 {
		t.Fatalf("excess vertical gap (%.1fpx) between col header strip and well A1 (col1=%+v A1=%+v)", gap, col1Rect, wellA1Rect)
	}
}

func TestSprint26EnsureSheetOpenNoRenderWriteAndDarkContrast(t *testing.T) {
	st := &InteractionState{MobileSheetOpen: false}
	sig1 := st.EnsureSheetOpen()
	if sig1.Peek() != false {
		t.Fatal("expected initial sheet signal false")
	}
	// Mutating MobileSheetOpen alone must NOT trigger a render-phase signal write in EnsureSheetOpen.
	st.MobileSheetOpen = true
	sig2 := st.EnsureSheetOpen()
	if sig2 != sig1 {
		t.Fatal("EnsureSheetOpen must return the same signal instance")
	}
	if sig2.Peek() != false {
		t.Fatal("EnsureSheetOpen must not call sig.Set() during render")
	}

	// Render dark-mode interactive plate with outer PBS ring + selected well B2.
	roles := map[string]string{}
	for _, id := range OuterRingWellIDs(8, 12) {
		roles[id] = "edge_pbs"
	}
	wells := map[string]WellState{
		"B2": {Group: "g-1", SampleID: "S1"},
		"B3": {Group: "g-1", SampleID: "S2"},
	}
	tt := ui.NewTester(func() {
		ui.Current().SetTheme(theme.Palette(true))
		View(Props{
			Rows:         8,
			Cols:         12,
			Interactive:  true,
			Wells:        wells,
			Roles:        roles,
			OuterRingPBS: true,
			SelectedIDs:  []string{"B2"},
			GroupLabels:  map[string]string{"g-1": "Treatment"},
		})
	}, 1024, 720)
	tt.Frame()
	if !tt.HasText(fmt.Sprintf("%d / %d 孔已分配 · %d 孔 PBS 外圈封闭", 38, 96, 36)) {
		t.Fatalf("expected unified dark-mode footer count '38 / 96 孔已分配 · 36 孔 PBS 外圈封闭', got %v", tt.Texts())
	}
}
