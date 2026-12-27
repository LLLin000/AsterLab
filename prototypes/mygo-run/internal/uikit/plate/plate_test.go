package plate

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func TestTwelveWellGeometry(t *testing.T) {
	want := []string{"A1", "A2", "A3", "A4", "B1", "B2", "B3", "B4", "C1", "C2", "C3", "C4"}
	got := make([]string, 0, 12)
	for row := range 3 {
		for col := range 4 {
			got = append(got, wellID(row, col))
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("12-well geometry = %v, want %v", got, want)
	}

	tester := ui.NewTester(func() { View(Props{Rows: 3, Cols: 4}) }, 320, 240)
	tester.Frame()
	if !tester.HasText("0 / 12 孔已分配 · 悬停查看分组与样本明细") {
		t.Fatalf("12-well plate not rendered: %q", tester.Texts())
	}
}

func TestPlateGeometriesAndWellSelectionRoundTrip(t *testing.T) {
	formats := []struct {
		format, rows, cols int
	}{
		{4, 2, 2}, {6, 2, 3}, {12, 3, 4}, {24, 4, 6}, {48, 6, 8}, {96, 8, 12}, {384, 16, 24},
	}
	for _, format := range formats {
		t.Run(fmt.Sprint(format.format), func(t *testing.T) {
			ids := make([]string, 0, format.rows*format.cols)
			for row := range format.rows {
				for col := range format.cols {
					id := wellID(row, col)
					gotRow, gotCol, ok := wellPosition(id, format.rows, format.cols)
					if !ok || gotRow != row || gotCol != col {
						t.Fatalf("%s round trip = (%d,%d,%v), want (%d,%d,true)", id, gotRow, gotCol, ok, row, col)
					}
					ids = append(ids, id)
				}
			}
			if len(ids) != format.format {
				t.Fatalf("geometry generated %d wells, want %d", len(ids), format.format)
			}
			tester := ui.NewTester(func() {
				View(Props{Rows: format.rows, Cols: format.cols})
			}, 900, 600)
			tester.Frame()
			if !tester.HasText(fmt.Sprintf("0 / %d 孔已分配 · 悬停查看分组与样本明细", format.format)) {
				t.Fatalf("plate render for %d wells = %q", format.format, tester.Texts())
			}
		})
	}
	if _, _, ok := wellPosition("P25", 16, 24); ok {
		t.Fatal("accepted well outside 384-well geometry")
	}

	selected := map[string]bool{}
	selected = nextSelection(selected, "P24", false)
	if !selected["P24"] || len(selected) != 1 {
		t.Fatalf("select = %v", selected)
	}
	selected = nextSelection(selected, "A1", true)
	if len(selected) != 2 || !selected["P24"] || !selected["A1"] {
		t.Fatalf("additive select = %v", selected)
	}
	selected = nextSelection(selected, "P24", true)
	if len(selected) != 1 || !selected["A1"] {
		t.Fatalf("additive deselect = %v", selected)
	}
}

func TestAdaptiveMetricsAndInteractiveSelection(t *testing.T) {
	w4, _, _ := AdaptiveMetrics(2, 2, "plate", 1)
	w6, _, _ := AdaptiveMetrics(2, 3, "plate", 1)
	w12, _, _ := AdaptiveMetrics(3, 4, "plate", 1)
	w24, _, _ := AdaptiveMetrics(4, 6, "plate", 1)
	w48, _, _ := AdaptiveMetrics(6, 8, "plate", 1)
	w96, _, _ := AdaptiveMetrics(8, 12, "plate", 1)
	w384, _, _ := AdaptiveMetrics(16, 24, "plate", 1)
	if !(w4 > w6 && w6 > w12 && w12 > w24 && w24 > w48 && w48 > w96 && w96 > w384) {
		t.Fatalf("expected strictly decreasing adaptive widths, got %.1f > %.1f > %.1f > %.1f > %.1f > %.1f > %.1f", w4, w6, w12, w24, w48, w96, w384)
	}
	rw, rh, _ := AdaptiveMetrics(1, 8, "rack_1d", 1)
	if rh <= rw {
		t.Fatalf("rack_1d should render vertical capsule (CellH > CellW), got %gx%g", rw, rh)
	}

	var gotSelected []string
	st := &InteractionState{}
	tt := ui.NewTester(func() {
		View(Props{
			Rows: 3, Cols: 4, Interactive: true,
			SelectedIDs: gotSelected,
			OnSelect: func(ids []string) {
				gotSelected = ids
			},
			State: st,
		})
	}, 480, 360)
	tt.Frame()
	if err := tt.Click("选择第 B 行"); err != nil {
		t.Fatalf("row header click failed: %v", err)
	}
	tt.Frame()
	want := []string{"B1", "B2", "B3", "B4"}
	if !reflect.DeepEqual(gotSelected, want) {
		t.Fatalf("row selection = %v, want %v", gotSelected, want)
	}
}

func TestPlateHideLegendAndInteractiveHideFooter(t *testing.T) {
	wells := map[string]WellState{
		"A1": {Group: "g_ctrl", SampleID: "Ctrl-1", Replicate: 1},
		"A2": {Group: "g_treat", SampleID: "Treat-1", Replicate: 1},
	}
	idxMap := map[string]int{"g_ctrl": 0, "g_treat": 1}
	lblMap := map[string]string{"g_ctrl": "Control", "g_treat": "Treatment"}
	st := &InteractionState{}
	tt := ui.NewTester(func() {
		View(Props{
			Rows: 4, Cols: 6, Topology: "dish", Interactive: true,
			Wells: wells, ColorBy: "group", GroupIndex: idxMap, GroupLabels: lblMap,
			HideFooter: true, HideLegend: true, State: st,
		})
	}, 600, 480)
	tt.Frame()
	if tt.HasText("孔已分配") {
		t.Fatalf("expected bottom footer suppressed when HideFooter=true, got %q", tt.Texts())
	}
	if tt.HasText("Control (1)") || tt.HasText("Treatment (1)") {
		t.Fatalf("expected legend suppressed when HideLegend=true, got %q", tt.Texts())
	}
	if !tt.HasText("A") || !tt.HasText("1") {
		t.Fatalf("expected well coordinate labels preserved, got %q", tt.Texts())
	}
}

func TestPlateExtraLegendAsPalette(t *testing.T) {
	wells := map[string]WellState{
		"A1": {Group: "g_ctrl", SampleID: "Ctrl-1", Replicate: 1},
	}
	idxMap := map[string]int{"g_ctrl": 0, "g_empty": 1}
	lblMap := map[string]string{"g_ctrl": "Control", "g_empty": "DrugX"}
	extra := []LegendItem{
		{Label: "Control", Color: GroupColorIndexed("g_ctrl", idxMap, false), Count: 0},
		{Label: "DrugX", Color: GroupColorIndexed("g_empty", idxMap, false), Count: 0},
	}
	var clicked string
	st := &InteractionState{}
	tt := ui.NewTester(func() {
		View(Props{
			Rows: 3, Cols: 4, Interactive: true,
			Wells: wells, SelectedIDs: []string{"A2"},
			ColorBy: "group", GroupIndex: idxMap, GroupLabels: lblMap,
			ExtraLegend: extra,
			OnLegendClick: func(label string) {
				clicked = label
			},
			State: st,
		})
	}, 600, 400)
	tt.Frame()
	if !tt.HasText("Control (1)") {
		t.Fatalf("expected computed count 1 merged for Control, got %q", tt.Texts())
	}
	if !tt.HasText("DrugX (0)") {
		t.Fatalf("expected 0-well ExtraLegend group DrugX (0), got %q", tt.Texts())
	}
	if err := tt.Click("分配分组：DrugX"); err != nil {
		t.Fatalf("click clickable legend item DrugX: %v", err)
	}
	if clicked != "DrugX" {
		t.Fatalf("OnLegendClick = %q, want DrugX", clicked)
	}
}

func TestContrastInkForFillInDarkroomOLED(t *testing.T) {
	defer theme.SetActiveLook(theme.PresetPaper, true)
	theme.SetActiveLook(theme.PresetDarkroom, true)
	oledTok := theme.TokensFor(theme.PresetDarkroom, true, true)
	wantDarkInk := theme.TokensFor(theme.PresetPaper, false, false).Text
	wantLightInk := theme.TokensFor(theme.PresetPaper, true, false).Text

	// Bright yellow/light well fill must still receive true dark ink even when PresetDarkroom is active.
	if got := contrastInkForFill(style.Hex("#E3B354"), true, oledTok); got != wantDarkInk {
		t.Fatalf("bright fill under PresetDarkroom got %+v, want true dark ink %+v", got, wantDarkInk)
	}
	// Deep cobalt fill must receive crisp light ink.
	if got := contrastInkForFill(style.Hex("#1D4ED8"), true, oledTok); got != wantLightInk {
		t.Fatalf("dark fill under PresetDarkroom got %+v, want true light ink %+v", got, wantLightInk)
	}
}
