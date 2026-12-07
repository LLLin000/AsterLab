package plate

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func TestPlateRecessedWellsAndNumericRollCounters(t *testing.T) {
	wells := map[string]WellState{
		"A1": {Group: "g-ctrl", SampleID: "Ctrl-1", Replicate: 1},
		"A2": {Group: "g-ctrl", SampleID: "Ctrl-2", Replicate: 2},
		"B1": {Group: "g-drug", SampleID: "Drug-1", Replicate: 1},
	}
	labels := map[string]string{
		"g-ctrl": "对照组",
		"g-drug": "给药组",
	}
	idxMap := map[string]int{"g-ctrl": 0, "g-drug": 1}
	selected := []string{"A1"}
	st := &InteractionState{}

	var rev *ui.Signal[int]
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.DarkTheme())
		rev = ui.NewSignal(0)
		ui.DynamicOn(rev.Get, func(int) {
			View(Props{
				Rows:        3,
				Cols:        4,
				Interactive: true,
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
	}, 640, 480)
	tt.Frame()
	if !tt.HasText("3 / 12 孔已分配") {
		t.Fatalf("expected initial 3 / 12 count, texts=%v", tt.Texts())
	}

	// Add an assigned well and trigger NumericRoll transition frames.
	wells["B2"] = WellState{Group: "g-drug", SampleID: "Drug-2", Replicate: 2}
	rev.Update(func(n int) int { return n + 1 })
	for range 8 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if !tt.HasText("4 / 12 孔已分配") {
		t.Fatalf("expected updated 4 / 12 count after NumericRoll, texts=%v", tt.Texts())
	}

	// Verify mobile compact summary card & recessed touch mode selector + 1D rack at 402x874.
	var touchSt InteractionState
	mob := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.DarkTheme())
		tok := theme.GetTokens(c.Theme())
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing12)), s.Gap(float32(tok.Spacing12))).Children(func() {
			View(Props{
				Rows:          8,
				Cols:          12,
				Interactive:   true,
				MobileCompact: true,
				Wells:         wells,
				SelectedIDs:   []string{"A1", "A2"},
				GroupIndex:    idxMap,
				GroupLabels:   labels,
			})
			RenderTouchModeSelector(&touchSt, func() {})
			Rack(RackProps{
				Interactive: true,
				Lanes: []LaneState{
					{Position: LanePosition(0), SampleID: "Ctrl-1", Group: "g-ctrl", HasValue: true},
					{Position: LanePosition(1)},
				},
			})
		})
	}, 402, 874)
	mob.Frame()
	for _, want := range []string{"已排 4 / 96 孔", "已选 2 孔", "点选", "涂抹框选", "2 管架", "已记录 1 · 缺失 1"} {
		if !mob.HasText(want) {
			t.Fatalf("missing %q in mobile plate/rack craft view, texts=%v", want, mob.Texts())
		}
	}
	for _, info := range mob.AccessAll() {
		if info.Offscreen || info.Bounds.W <= 0 || info.Bounds.H <= 0 {
			continue
		}
		if info.Bounds.X < -1.5 || info.Bounds.X+info.Bounds.W > 403.0 {
			t.Fatalf("mobile plate/rack craft overflow: name=%q bounds=%+v", info.Name, info.Bounds)
		}
	}
}

func TestPlateWellGlyphFitsCircleSuppressesTruncatedGroupText(t *testing.T) {
	props := Props{
		GroupLabels: map[string]string{
			"g-ctrl": "对照组",
			"g-low":  "低剂量组",
			"g-wt":   "WT",
		},
	}
	for _, grp := range []string{"g-ctrl", "g-low"} {
		w := WellState{Group: grp}
		if got := wellGlyphAdaptive(props, w, "", 40); got != "" {
			t.Fatalf("expected long CJK group %q to suppress glyph at 40px circle, got %q", grp, got)
		}
	}
	// Short ASCII label "WT" and blank role "B" and replicate "#1" must fit cleanly.
	if got := wellGlyphAdaptive(props, WellState{Group: "g-wt"}, "", 40); got != "WT" {
		t.Fatalf("expected short ASCII label WT to fit 40px well, got %q", got)
	}
	if got := wellGlyphAdaptive(props, WellState{Group: "g-ctrl"}, "blank", 40); got != "B" {
		t.Fatalf("expected blank role 'B' to always render, got %q", got)
	}
	if got := wellGlyphAdaptive(Props{ColorBy: "replicate"}, WellState{Replicate: 1}, "", 40); got != "#1" {
		t.Fatalf("expected replicate '#1' to always render, got %q", got)
	}
	// Verify scaled font (1.2x -> 14.4*0.86 = 12.38px) rejects 3-4 CJK chars cleanly.
	if wellGlyphFitsCircle("对照组", 14.4*0.86, 40) {
		t.Fatalf("expected 对照组 not to fit 40px circle at 1.2x scale")
	}
}
